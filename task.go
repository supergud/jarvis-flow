package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	d "github.com/bwmarrin/discordgo"
)

// Empty host delegates to the Git role check. Never fall through on an invalid site binding.
func (p *sitePanel) taskHost(s Settings, guild, parent, user string, roles []string) (string, error) {
	found := false
	for _, b := range p.Projects {
		if b.Channel != parent {
			continue
		}
		if found || b.Guild != guild {
			return "", errors.New("網站頻道綁定衝突")
		}
		found = true
	}
	if !found {
		return "", nil
	}
	for _, pr := range s.Projects {
		if pr.Channel == parent {
			return "", errors.New("頻道同時綁定 Git 與 MCP，請先修正設定。")
		}
	}
	host := p.resolve(guild, parent, roles, user == s.Owner)
	if host == "" {
		return "", errors.New("網站未核准或缺少指定身分組。")
	}
	return host, nil
}

const threadError = "無法建立討論串，請確認 Bot 有建立公開討論串及在串內傳送訊息的權限。"

type threadStarter interface {
	ThreadStartComplex(string, *d.ThreadStart, ...d.RequestOption) (*d.Channel, error)
}

func taskThread(s threadStarter, ch *d.Channel, label string) (*d.Channel, error) {
	if ch.IsThread() {
		return ch, nil
	}
	return s.ThreadStartComplex(ch.ID, &d.ThreadStart{Name: label + " · " + time.Now().UTC().Format("0102-150405 UTC"), Type: d.ChannelTypeGuildPublicThread, AutoArchiveDuration: 1440}, d.WithRestRetries(0))
}

var siteGoal = regexp.MustCompile("^(?:請)?(?:幫我)?(?:查詢|查看|列出|顯示|統計|檢查|看一下|查)?(?:目前|網站|所有|全部|最新|公開|的)*(商品分類|產品分類|文章分類|商品|產品|文章|概況|摘要|總覽|分類)(?:清單|列表|數量|總數|有哪些|有幾個|有幾篇|有多少)?[？?。]?$")

func taskLabel(goal string) (string, bool) {
	m := siteGoal.FindStringSubmatch(strings.Join(strings.Fields(goal), ""))
	if m == nil {
		return "", false
	}
	label := strings.ReplaceAll(m[1], "產品", "商品")
	switch label {
	case "概況", "摘要", "總覽":
		return "", true
	case "分類":
		return "分類", true
	}
	return label, true
}

func runSiteTask(ctx context.Context, interaction *d.Interaction, binding siteProject, s *d.Session, store *Store, ch *d.Channel, user, host string, data d.ApplicationCommandInteractionData, reply func(string)) {
	goal := ""
	for _, opt := range data.Options {
		if opt.Name == "goal" {
			goal = opt.StringValue()
		}
	}
	label, ok := taskLabel(goal)
	if !safeEntry(goal) {
		reply("請輸入不含憑證的需求，最多 300 字。")
		return
	}
	if strings.TrimSpace(goal) == "網址紀錄" {
		p, e := loadURL(store, binding, ch.ID, 0)
		if e != nil {
			reply("請在有網址提案的討論串內查詢。")
			return
		}
		if sendURL(s, p) != nil {
			reply("無法重送提案。")
			return
		}
		reply("已重送本串最新網址提案。")
		return
	}
	if urlIntent.MatchString(goal) || (!ok && planningIntent.MatchString(goal) && !productGoal.MatchString(goal)) {
		runPlan(ctx, s, store, binding, ch, user, goal, reply)
		return
	}
	if !ok {
		label, ok = naturalQuery(goal)
	}
	if !ok {
		previewTask(ctx, interaction, binding, s, store, ch, user, host, goal, reply)
		return
	}
	title := label
	if title == "" {
		title = "網站概況"
	}
	if store.audit(user, ch.ID, "task:mcp:"+host+":"+title) != nil {
		reply("無法記錄操作")
		return
	}
	thread, err := taskThread(s, ch, "網站查詢 · "+title)
	if err != nil {
		reply(threadError)
		return
	}
	link := "<#" + thread.ID + ">"
	reply("正在查詢 " + host + "，結果會貼在 " + link + "。")
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	report, err := queryReport(ctx, host, siteHTTP(), label)
	status, msg := "failed", "網站查詢失敗，請稍後在串內重試 /task。"
	if err == nil {
		status, msg = "completed", siteResult(host, report)
	}
	_, err = s.ChannelMessageSendComplex(thread.ID, &d.MessageSend{Content: msg, AllowedMentions: silent, Flags: d.MessageFlagsSuppressEmbeds})
	if err != nil {
		status = "delivery_failed"
		reply("無法傳送結果到 " + link + "，請檢查串內發言權限。")
	}
	if store.audit(user, thread.ID, "task:mcp:"+status) != nil {
		reply("請檢查 " + link + "，本次結果未能寫入稽核紀錄。")
	}
}

func siteResult(host string, report *siteReport) string {
	msg := "**" + host + "** · MCP 唯讀查詢"
	for _, l := range report.Lists {
		msg += fmt.Sprintf("\n**%s** · 共 %d 筆", l.Label, l.Total)
		if l.Total > len(l.Names) {
			msg += fmt.Sprintf("（顯示前 %d 筆）", len(l.Names))
		}
		for _, name := range l.Names {
			r := []rune(strings.ReplaceAll(name, string(rune(96)), "ˋ"))
			msg += "\n• \u0060" + string(r[:min(len(r), 36)]) + "\u0060"
		}
	}
	return msg
}
