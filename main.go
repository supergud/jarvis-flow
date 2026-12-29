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
	data, e := os.ReadFile("config.json")
	if e != nil {
		log.Fatal(e)
	}
	var c Config
	if e = json.Unmarshal(data, &c); e != nil {
		log.Fatal(e)
	}
	if !filepath.IsAbs(c.Repo) || !filepath.IsAbs(c.State) || len(c.Test) == 0 || c.Role == "" || c.Guild == "" || c.Channel == "" {
		log.Fatal("請完成 config.json 所有欄位")
	}
	rel, e := filepath.Rel(c.Repo, c.State)
	if e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		log.Fatal("State 必須位於 repo 外")
	}
	if e = os.MkdirAll(c.State, 0700); e != nil {
		log.Fatal(e)
	}
	for _, p := range []string{binary("git"), binary("codex"), binary("claude"), c.Test[0]} {
		if _, e = exec.LookPath(p); e != nil {
			log.Fatal(e)
		}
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
	s.Identify.Intents = d.IntentsGuilds
	s.AddHandler(func(s *d.Session, i *d.InteractionCreate) {
		if i.Type != d.InteractionApplicationCommand || !slices.Contains([]string{"task", "note"}, i.ApplicationCommandData().Name) {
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
		if i.GuildID != c.Guild || i.Member == nil || !slices.Contains(i.Member.Roles, c.Role) {
			reply("此操作需要專案角色。")
			return
		}
		ch, err := s.Channel(i.ChannelID)
		if err != nil || !ch.IsThread() || ch.ParentID != c.Channel {
			reply("請在指定專案頻道的討論串內使用。")
			return
		}
		if i.ApplicationCommandData().Name == "note" {
			if err := addNote(filepath.Join(c.State, ch.ID), i.ApplicationCommandData().Options[0].StringValue()); err != nil {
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
		reply("已收到，執行結果會貼在這個討論串。")
		post := func(msg string) {
			_, err := s.ChannelMessageSendComplex(ch.ID, &d.MessageSend{Content: msg, AllowedMentions: silent})
			if err != nil {
				log.Print(err)
			}
		}
		report, err := pipeline(ctx, c, ch.ID, goal, first, edit, post)
		if err != nil {
			log.Print(err)
			post(report + "\n任務中止。請查看主機日誌與任務目錄。")
			return
		}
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
	_, e = s.ApplicationCommandCreate(s.State.User.ID, c.Guild, &d.ApplicationCommand{Name: "task", Description: "在本串啟動雙代理開發任務", Options: []*d.ApplicationCommandOption{
		{Type: d.ApplicationCommandOptionString, Name: "goal", Description: "需求與驗收條件", Required: true},
		{Type: d.ApplicationCommandOptionString, Name: "first", Description: "先執行的工具（預設 Codex）", Choices: []*d.ApplicationCommandOptionChoice{{Name: "Codex", Value: "codex"}, {Name: "Claude Code", Value: "claude"}}},
	}})
	if e != nil {
		log.Fatal(e)
	}
	_, e = s.ApplicationCommandCreate(s.State.User.ID, c.Guild, &d.ApplicationCommand{Name: "note", Description: "第一輪執行期間補充交接需求", Options: []*d.ApplicationCommandOption{{Type: d.ApplicationCommandOptionString, Name: "text", Description: "下一輪要處理的補充", Required: true}}})
	if e != nil {
		log.Fatal(e)
	}
	fmt.Println("Discord Cortex 已連線")
	<-ctx.Done()
}
