package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	d "github.com/bwmarrin/discordgo"
)

func binary(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

var silent = &d.MessageAllowedMentions{Parse: []d.AllowedMentionType{}}

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "broker" || os.Args[1] == "worker") {
		log.Fatal(serveSocket(os.Args[1] == "worker"))
	}
	if len(os.Args) == 3 && os.Args[1] == "admin" {
		result, err := adminCommand(os.Args[2], os.Stdin)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err = json.NewEncoder(os.Stdout).Encode(result); err != nil {
			log.Fatal(err)
		}
		return
	}
	data, e := os.ReadFile("config.json")
	if e != nil {
		log.Fatal(e)
	}
	settings, e := loadSettings(data)
	if e != nil {
		log.Fatal(e)
	}
	app := configuredApp()
	if len(os.Args) == 2 && os.Args[1] == "github-sync" {
		if err := app.sync(context.Background(), settings.State); err != nil {
			log.Fatal(err)
		}
		fmt.Println("GitHub 清單已更新")
		return
	}
	token := os.Getenv("DISCORD_TOKEN")
	if token == "" {
		log.Fatal("缺少 DISCORD_TOKEN")
	}
	s, e := d.New("Bot " + token)
	if e != nil {
		log.Fatal(e)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if len(os.Args) == 2 && os.Args[1] == "discord-sync" {
		if err := syncDirectory(ctx, s, settings.State); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Discord 清單已更新")
		return
	}
	store, e := openStore(settings.State)
	if e != nil {
		log.Fatal(e)
	}
	defer store.db.Close()
	// Only the Bot owns URL execution. Never replay interrupted changes on startup.
	if _, e = store.db.Exec("UPDATE url_plans SET state=CASE WHEN state='checking' THEN 'conflict' ELSE 'unknown' END WHERE state IN ('checking','applying','restoring')"); e != nil {
		log.Fatal(e)
	}
	programs := []string{binary("git"), binary("docker")}
	if os.Getenv("JARVIS_WORKER_SOCKET") != "" {
		if settings.legacy {
			log.Fatal("Worker 不接受本機信任模式")
		}
		programs = []string{binary("git")}
	}
	if settings.legacy {
		log.Print("v0.1 本機信任模式，無容器與路徑限制，僅限受信任角色")
		programs = []string{binary("git"), binary("codex"), binary("claude"), settings.Test[0]}
	}
	for _, p := range programs {
		if _, e = exec.LookPath(p); e != nil {
			log.Fatal(e)
		}
	}
	s.Identify.Intents = d.IntentsGuilds
	s.AddHandler(func(s *d.Session, i *d.InteractionCreate) {
		if i.Type == d.InteractionMessageComponent && strings.HasPrefix(i.MessageComponentData().CustomID, "jf12:") {
			reviewURL(ctx, s, i, settings, store)
			return
		}
		if i.Type == d.InteractionMessageComponent && strings.HasPrefix(i.MessageComponentData().CustomID, "jf9:") {
			handleReview(ctx, s, i, settings, store)
			return
		}
		if i.Type != d.InteractionApplicationCommand || !slices.Contains([]string{"task", "note", "memory", "flashmemory", "whoami", "site"}, i.ApplicationCommandData().Name) {
			return
		}
		reply := func(msg string) {
			_, err := s.InteractionResponseEdit(i.Interaction, &d.WebhookEdit{Content: &msg, AllowedMentions: silent})
			if err != nil {
				log.Print(err)
			}
		}
		err := s.InteractionRespond(i.Interaction, &d.InteractionResponse{Type: d.InteractionResponseDeferredChannelMessageWithSource, Data: &d.InteractionResponseData{Flags: d.MessageFlagsEphemeral}})
		if err != nil {
			log.Print(err)
			return
		}
		if i.Member == nil || i.Member.User == nil {
			reply("僅限伺服器成員")
			return
		}
		user := i.Member.User.ID
		if i.ApplicationCommandData().Name == "site" {
			panel, err := readSites(settings.State)
			if err != nil {
				reply("網站設定無法讀取")
				return
			}
			host := panel.resolve(i.GuildID, i.ChannelID, i.Member.Roles, user == settings.Owner)
			if host == "" || !store.canRead(panel.Projects[host]) {
				reply("請在已授權的網站主頻道使用 /site")
				return
			}
			if err = store.audit(user, i.ChannelID, "site:"+host); err != nil {
				reply("無法記錄操作")
				return
			}
			reply(siteSummary(ctx, host))
			return
		}
		ch, err := s.Channel(i.ChannelID)
		data := i.ApplicationCommandData()
		if err != nil || ch.GuildID != i.GuildID || (!ch.IsThread() && (data.Name != "task" || ch.Type != d.ChannelTypeGuildText)) {
			reply("請在專案討論串使用")
			return
		}
		parent := ch.ID
		if ch.IsThread() {
			parent = ch.ParentID
		}
		if data.Name == "task" {
			panel, e := readSites(settings.State)
			if e != nil {
				reply("無法確認專案綁定，請檢查 MCP 設定。")
				return
			}
			host, e := panel.taskHost(settings, i.GuildID, parent, user, i.Member.Roles)
			if e != nil {
				store.audit(user, ch.ID, "denied:task")
				reply(e.Error())
				return
			}
			if host != "" {
				if !store.canRead(panel.Projects[host]) {
					reply("此網站已停用，請聯絡管理員。")
					return
				}
				runSiteTask(ctx, i.Interaction, panel.Projects[host], s, store, ch, user, host, data, reply)
				return
			}
		}
		c, ok := settings.resolve(i.GuildID, parent, user, i.Member.Roles)
		if !ok {
			store.audit(user, ch.ID, "denied:"+data.Name)
			reply("未授權的伺服器、頻道或身分組")
			return
		}
		if err = store.audit(user, ch.ID, data.Name); err != nil {
			reply("無法記錄操作")
			return
		}
		projectKey := projectKey(i.GuildID, parent, c.Repo, c.RepositoryID)
		keys := []string{"global", "guild/" + i.GuildID, projectKey, projectKey + "/thread/" + ch.ID}
		flash := ch.ID + "/" + user
		if data.Name == "whoami" {
			if settings.legacy {
				reply("舊版信任模式，角色 " + c.Role.ID + " 可在本機執行，未限制檔案路徑。")
				return
			}
			reply(fmt.Sprintf("角色 %s｜可讀 %v｜可讀寫 %v｜保護 %v｜管理專案記憶 %t", c.Role.ID, c.Role.Read, c.Role.Write, c.Protected, c.Role.ManageMemory))
			return
		}
		if data.Name == "memory" || data.Name == "flashmemory" {
			msg, err := store.handleMemory(data, keys, flash, user, user == settings.Owner, c.Role.ManageMemory)
			if err != nil {
				reply("操作失敗：" + err.Error())
				return
			}
			if msg == "" {
				msg = "目前沒有記憶"
			}
			if len([]rune(msg)) > 900 {
				_, err = s.InteractionResponseEdit(i.Interaction, &d.WebhookEdit{Files: []*d.File{{Name: "memory.txt", Reader: strings.NewReader(msg)}}})
				if err != nil {
					log.Print(err)
				}
			} else {
				reply(msg)
			}
			return
		}
		if len(c.Role.Write) == 0 {
			reply("此角色沒有派工權限")
			return
		}
		if data.Name == "note" && len(data.Options) == 0 {
			reply("請輸入補充")
			return
		}
		if err = os.MkdirAll(c.State, 0700); err != nil {
			reply("無法建立專案狀態目錄")
			return
		}
		if i.ApplicationCommandData().Name == "note" {
			if err := addNote(filepath.Join(c.State, ch.ID), i.ApplicationCommandData().Options[0].StringValue(), user); err != nil {
				reply(err.Error())
				return
			}
			reply("已記下補充，第二位工具會在接手時讀取。")
			return
		}
		goal, first := "", "codex"
		for _, v := range i.ApplicationCommandData().Options {
			switch v.Name {
			case "goal":
				goal = v.StringValue()
			case "first":
				first = v.StringValue()
			}
		}
		if strings.TrimSpace(goal) == "" {
			reply("請填寫任務需求。")
			return
		}
		if secret.MatchString(goal) {
			reply("需求疑似含有憑證")
			return
		}
		if !settings.legacy {
			for _, key := range []string{"CODEX_API_KEY", "ANTHROPIC_API_KEY"} {
				if _, _, err := store.ai(key, false); err != nil {
					reply(err.Error() + "，本次未建立任務。")
					return
				}
			}
		}
		if !ch.IsThread() {
			ch, err = taskThread(s, ch, "開發任務")
			if err != nil {
				reply(threadError)
				return
			}
			keys[3] = projectKey + "/thread/" + ch.ID
			flash = ch.ID + "/" + user
			if store.audit(user, ch.ID, "task:git") != nil {
				reply("無法記錄操作")
				return
			}
		}
		c.Memory, err = store.snapshot(keys, flash)
		if err != nil {
			reply("無法載入記憶")
			return
		}
		editor := agentFunc(edit)
		if !settings.legacy {
			editor = restrictedEdit(c, store)
		}
		reply("已收到，執行結果會貼在 <#" + ch.ID + ">。")
		post := func(msg string) {
			_, err := s.ChannelMessageSendComplex(ch.ID, &d.MessageSend{Content: msg, AllowedMentions: silent})
			if err != nil {
				log.Print(err)
			}
		}
		report, err := pipeline(ctx, c, ch.ID, goal, first, editor, post)
		if warning := store.warning("CODEX_API_KEY", "ANTHROPIC_API_KEY"); warning != "" {
			post(warning)
		}
		if err != nil {
			log.Print(err)
			store.audit(user, ch.ID, "aborted")
			post(report + "\n任務中止。請查看主機日誌與任務目錄。")
			return
		}
		store.audit(user, ch.ID, "completed")
		root := filepath.Join(c.State, ch.ID)
		msg := &d.MessageSend{Content: report, AllowedMentions: silent}
		for _, name := range []string{"changes.patch", "tests.txt"} {
			f, err := os.Open(filepath.Join(root, name))
			if err != nil {
				log.Print(err)
				continue
			}
			defer f.Close()
			info, err := f.Stat()
			if err != nil {
				log.Print(err)
				continue
			}
			if info.Size() == 0 {
				msg.Content += "\n" + name + " 為空。"
				continue
			}
			if info.Size() > 4<<20 {
				msg.Content += "\n" + name + " 超過附件上限，完整檔案已保存在任務目錄。"
				continue
			}
			msg.Files = append(msg.Files, &d.File{Name: name, Reader: f})
		}
		if _, err = s.ChannelMessageSendComplex(ch.ID, msg); err != nil {
			log.Print(err)
			post(report + "\n附件傳送失敗，完整檔案已保存在任務目錄。")
		}
	})
	if e = s.Open(); e != nil {
		log.Fatal(e)
	}
	defer s.Close()
	go monitorDirectory(ctx, s, settings.State)
	go store.serveChannels(ctx, s, settings.State)
	if app.id != "" {
		go app.monitor(ctx, settings.State)
	}
	guilds := map[string]bool{}
	for _, p := range settings.Projects {
		guilds[p.Guild] = true
	}
	sites, err := readSites(settings.State)
	if err != nil {
		log.Print(err)
	} else {
		for _, p := range sites.Projects {
			if _, ok := guilds[p.Guild]; !ok {
				guilds[p.Guild] = false
			}
		}
	}
	for guild, gitEnabled := range guilds {
		if _, err := s.ApplicationCommandCreate(s.State.User.ID, guild, &d.ApplicationCommand{Name: "site", Description: "唯讀查詢此頻道綁定的網站商品、文章及分類"}); err != nil {
			log.Print("無法註冊 site 指令：", err)
		}
		_, e = s.ApplicationCommandCreate(s.State.User.ID, guild, &d.ApplicationCommand{Name: "task", Description: "依頻道規劃 Git 或 MCP 任務，支援網址預覽與核准", Options: []*d.ApplicationCommandOption{
			{Type: d.ApplicationCommandOptionString, Name: "goal", Description: "需求與驗收條件", Required: true},
			{Type: d.ApplicationCommandOptionString, Name: "first", Description: "僅 Git 專案適用，先執行的工具（預設 Codex）", Choices: []*d.ApplicationCommandOptionChoice{{Name: "Codex", Value: "codex"}, {Name: "Claude Code", Value: "claude"}}},
		}})
		if e != nil {
			log.Fatal(e)
		}
		if !gitEnabled {
			continue
		}
		for _, cmd := range memoryCommands() {
			if _, err := s.ApplicationCommandCreate(s.State.User.ID, guild, cmd); err != nil {
				log.Fatal(err)
			}
		}
		_, e = s.ApplicationCommandCreate(s.State.User.ID, guild, &d.ApplicationCommand{Name: "note", Description: "第一輪執行期間補充交接需求", Options: []*d.ApplicationCommandOption{{Type: d.ApplicationCommandOptionString, Name: "text", Description: "下一輪要處理的補充", Required: true}}})
		if e != nil {
			log.Fatal(e)
		}
	}
	fmt.Println("JARVIS Flow 已連線")
	<-ctx.Done()
}
