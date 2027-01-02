package main

import (
	"context"
	"errors"
	"fmt"
	d "github.com/bwmarrin/discordgo"
	"strconv"
	"strings"
	"time"
)

type proposal struct {
	id                                 int64
	guild, parent, thread, host, actor string
	product                            int
	before, after, state, source       string
	created                            int64
}

func (p *proposal) save(st *Store) error {
	p.created = time.Now().Unix()
	r, e := st.db.Exec("INSERT INTO proposals(guild,parent,thread,host,actor,product,before_text,after_text,status,created,updated,source) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", p.guild, p.parent, p.thread, p.host, p.actor, p.product, p.before, p.after, p.state, p.created, p.created, p.source)
	if e != nil {
		return e
	}
	p.id, e = r.LastInsertId()
	return e
}
func (p *proposal) load(st *Store) error {
	return st.db.QueryRow("SELECT product,before_text,after_text,status,created,source FROM proposals WHERE id=? AND guild=? AND parent=? AND thread=? AND host=? AND actor=?", p.id, p.guild, p.parent, p.thread, p.host, p.actor).Scan(&p.product, &p.before, &p.after, &p.state, &p.created, &p.source)
}

var stale = errors.New("預覽已過期、已處理或權限不符。請查詢修改紀錄。")

func (p *proposal) transition(st *Store, to string) error {
	tx, e := st.db.Begin()
	if e != nil {
		return stale
	}
	defer tx.Rollback()
	r, e := tx.Exec("UPDATE proposals SET status=?,updated=unixepoch() WHERE id=? AND status=?", to, p.id, p.state)
	if e != nil {
		return stale
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return stale
	}
	if _, e = tx.Exec("INSERT INTO audit(actor,scope,action,item) VALUES(?,?,?,?)", p.actor, p.thread, "proposal:"+to, p.id); e != nil || tx.Commit() != nil {
		return stale
	}
	p.state = to
	return nil
}

func (p *proposal) act(ctx context.Context, st *Store, site shop, action string) error {
	if action == "cancel" && (p.state == "preview" || p.state == "pending") {
		return p.transition(st, "cancelled")
	}
	if action == "accept" && p.state == "preview" && time.Now().Unix()-p.created < 900 {
		return p.transition(st, "accepted")
	}
	from, to, working, done := p.before, p.after, "applying", "applied"
	switch {
	case action == "restore" && p.state == "applied":
		from, to, working, done = to, from, "restoring", "restored"
	case action == "approve" && p.state == "pending" && time.Now().Unix()-p.created < 900:
	default:
		return stale
	}
	if site.auth == "" || site.host != p.host {
		return shopError
	}
	if e := p.transition(st, working); e != nil {
		return e
	}
	current, e := site.product(ctx, p.product, nil)
	if e != nil || current.Short != from {
		p.transition(st, "conflict")
		return errors.New("目前版本與紀錄不符或無法讀取，已停止，未寫入。")
	}
	result, e := site.product(ctx, p.product, &to)
	if e != nil || result.Short != to {
		p.transition(st, "unknown")
		return errors.New("無法確認網站寫入結果，請人工核對，勿直接重試。")
	}
	if p.transition(st, done) != nil {
		return errors.New("網站已回覆成功，但紀錄更新失敗，請人工核對。")
	}
	return nil
}

var stateText = map[string]string{"preview": "唯讀預覽", "pending": "待核准寫入", "accepted": "已核准草稿，網站未修改", "cancelled": "已取消，網站未修改", "applied": "已更新網站", "restored": "已還原網站", "conflict": "版本或權限衝突", "unknown": "寫入結果待核對", "applying": "寫入中，逾時請人工核對", "restoring": "還原中，逾時請人工核對"}

func (p proposal) card() (string, []d.MessageComponent) {
	msg := fmt.Sprintf("**%s · 商品 #%d · 提案 %d**\n%s ｜ %s\n短描述首段（其餘內容保留）", p.host, p.product, p.id, p.source, stateText[p.state])
	for i, v := range []string{p.before, p.after} {
		part := intro.FindStringSubmatch(v)
		if part != nil {
			msg += "\n" + []string{"原文", "新版"}[i] + "\n\x60\x60\x60\n" + strings.ReplaceAll(part[1], "\x60", "ˋ") + "\n\x60\x60\x60"
		}
	}
	var buttons []d.MessageComponent
	add := func(action, label string, style d.ButtonStyle) {
		buttons = append(buttons, d.Button{CustomID: fmt.Sprintf("jf9:%s:%d", action, p.id), Label: label, Style: style})
	}
	switch p.state {
	case "preview", "pending":
		if time.Now().Unix()-p.created >= 900 {
			return msg + "\n已過期，請重新建立。", []d.MessageComponent{}
		}
		msg += "\n草稿限提案人核准，寫入限擁有者或發布身分組。有效時間 15 分鐘。"
		if p.state == "preview" {
			add("accept", "核准草稿（不發布）", d.SuccessButton)
		} else {
			add("approve", "核准並寫入網站", d.DangerButton)
		}
		add("cancel", "取消", d.SecondaryButton)
	case "applied":
		add("restore", "還原為上方原文", d.DangerButton)
	}
	if len(buttons) == 0 {
		return msg, []d.MessageComponent{}
	}
	return msg, []d.MessageComponent{d.ActionsRow{Components: buttons}}
}

func previewTask(ctx context.Context, interaction *d.Interaction, binding siteProject, s *d.Session, st *Store, ch *d.Channel, user, host, goal string, reply func(string)) {
	parent := ch.ID
	if ch.IsThread() {
		parent = ch.ParentID
	}
	p := proposal{guild: ch.GuildID, parent: parent, thread: ch.ID, actor: user, host: host, state: "preview"}
	if strings.HasPrefix(goal, "修改紀錄") {
		if !ch.IsThread() {
			reply("請在原討論串輸入「修改紀錄」。")
			return
		}
		arg := strings.TrimSpace(strings.TrimPrefix(goal, "修改紀錄"))
		if arg != "" {
			p.id, _ = strconv.ParseInt(arg, 10, 64)
			if p.load(st) != nil {
				reply("查無此提案。")
				return
			}
			msg, buttons := p.card()
			if _, e := s.InteractionResponseEdit(interaction, &d.WebhookEdit{Content: &msg, Components: &buttons, AllowedMentions: silent}); e != nil {
				reply("無法顯示提案")
			}
			return
		}
		rows, e := st.db.Query("SELECT id,product,status,created FROM proposals WHERE guild=? AND parent=? AND thread=? AND host=? AND actor=? ORDER BY id DESC LIMIT 10", p.guild, parent, p.thread, host, user)
		if e != nil {
			reply("無法讀取紀錄")
			return
		}
		defer rows.Close()
		msg := "本串最近十筆個人提案。輸入「修改紀錄 編號」查看內容。"
		for rows.Next() {
			if rows.Scan(&p.id, &p.product, &p.state, &p.created) == nil {
				msg += fmt.Sprintf("\n%d · 商品 #%d · %s · <t:%d:f>", p.id, p.product, stateText[p.state], p.created)
			}
		}
		reply(msg)
		return
	}
	m := productGoal.FindAllStringSubmatch(goal, -1)
	if len(m) != 1 || !copyField.MatchString(goal) || strings.Contains(goal, "所有") || strings.Contains(goal, "全部") {
		reply("可查詢商品、分類、文章、網站概況。單品預覽範例：商品 #57 短描述改成「新文案」。在原串查詢「修改紀錄」。")
		return
	}
	p.product, _ = strconv.Atoi(m[0][1])
	site, e := st.siteShop(binding)
	if e != nil {
		reply("網站授權無法使用")
		return
	}
	if site.auth != "" {
		p.state = "pending"
	}
	if st.audit(user, ch.ID, "preview:"+host) != nil {
		reply("無法記錄操作")
		return
	}
	item, e := site.product(ctx, p.product, nil)
	if e != nil {
		reply(e.Error())
		return
	}
	p.before = item.Short
	p.after, p.source, e = st.draft(ctx, item, goal)
	if e != nil {
		reply(e.Error())
		return
	}
	thread, e := taskThread(s, ch, fmt.Sprintf("文案預覽 · 商品 #%d", p.product))
	if e != nil {
		reply(threadError)
		return
	}
	p.thread = thread.ID
	if p.save(st) != nil {
		reply("無法保存提案")
		return
	}
	msg, buttons := p.card()
	if _, e = s.ChannelMessageSendComplex(thread.ID, &d.MessageSend{Content: msg, Components: buttons, AllowedMentions: silent}); e != nil {
		p.transition(st, "cancelled")
		reply("預覽傳送失敗，未修改網站。")
		return
	}
	reply("請在 <#" + thread.ID + "> 檢查原文與新版。" + st.warning(copyKey))
}

func handleReview(ctx context.Context, s *d.Session, i *d.InteractionCreate, cfg Settings, st *Store) {
	if i.Member == nil || i.Member.User == nil || i.Message == nil {
		return
	}
	if s.InteractionRespond(i.Interaction, &d.InteractionResponse{Type: d.InteractionResponseDeferredMessageUpdate}) != nil {
		return
	}
	fail := func(msg string) {
		s.FollowupMessageCreate(i.Interaction, true, &d.WebhookParams{Content: msg, Flags: d.MessageFlagsEphemeral, AllowedMentions: silent})
	}
	parts := strings.Split(i.MessageComponentData().CustomID, ":")
	if len(parts) != 3 {
		return
	}
	id, _ := strconv.ParseInt(parts[2], 10, 64)
	ch, e := s.Channel(i.ChannelID)
	if e != nil || !ch.IsThread() || ch.GuildID != i.GuildID {
		fail(stale.Error())
		return
	}
	panel, e := readSites(cfg.State)
	if e != nil {
		fail(stale.Error())
		return
	}
	user := i.Member.User.ID
	publishing := parts[1] == "approve" || parts[1] == "restore"
	lookup := user
	if publishing {
		lookup = cfg.Owner
	}
	host, e := panel.taskHost(cfg, i.GuildID, ch.ParentID, lookup, i.Member.Roles)
	binding := panel.Projects[host]
	if e != nil || host == "" || !st.canRead(binding) {
		fail(stale.Error())
		return
	}
	p := proposal{id: id, guild: i.GuildID, parent: ch.ParentID, thread: ch.ID, actor: user, host: host}
	site := shop{host: host}
	if publishing {
		if !st.publisher(binding, user == cfg.Owner, i.Member.Roles) {
			fail("缺少發布核准權限或網站為唯讀。")
			return
		}
		if st.db.QueryRow("SELECT actor FROM proposals WHERE id=? AND guild=? AND parent=? AND thread=? AND host=?", id, i.GuildID, ch.ParentID, ch.ID, host).Scan(&p.actor) != nil {
			fail(stale.Error())
			return
		}
		site, e = st.siteShop(binding)
		if e != nil || site.auth == "" || !st.publisher(binding, user == cfg.Owner, i.Member.Roles) {
			fail(stale.Error())
			return
		}
	}
	if p.load(st) != nil {
		fail(stale.Error())
		return
	}
	p.actor = user // Audit the actual reviewer; the stored proposal keeps its author.
	if e = p.act(ctx, st, site, parts[1]); e != nil {
		fail(e.Error())
		return
	}
	msg, buttons := p.card()
	if _, e = s.InteractionResponseEdit(i.Interaction, &d.WebhookEdit{Content: &msg, Components: &buttons, AllowedMentions: silent}); e != nil {
		fail("狀態已更新，請查看修改紀錄。")
	}
}
