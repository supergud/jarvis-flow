package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	d "github.com/bwmarrin/discordgo"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type urlPlan struct {
	ID                                        int64
	Host, Guild, Parent, Thread, Actor, State string
	Revision                                  int
	Created                                   int64
	Token                                     string
	View                                      urlPreview
}

func (p *urlPlan) save(st *Store) error {
	p.Token = rand.Text()
	p.Created = time.Now().Unix()
	data, e := json.Marshal(p)
	if e != nil {
		return e
	}
	r, e := st.db.Exec("INSERT INTO url_plans(host,guild,parent,thread,actor,revision,created,state,snapshot) VALUES(?,?,?,?,?,?,?,?,?)", p.Host, p.Guild, p.Parent, p.Thread, p.Actor, p.Revision, p.Created, p.State, string(data))
	if e != nil {
		return e
	}
	p.ID, e = r.LastInsertId()
	return e
}
func loadURL(st *Store, b siteProject, thread string, id int64) (urlPlan, error) {
	var p urlPlan
	var data, state string
	e := st.db.QueryRow("SELECT id,state,snapshot FROM url_plans WHERE host=? AND guild=? AND parent=? AND thread=? AND (?=0 OR id=?) ORDER BY id DESC LIMIT 1", b.Host, b.Guild, b.Channel, thread, id, id).Scan(&id, &state, &data)
	if e != nil || json.Unmarshal([]byte(data), &p) != nil || p.Host != b.Host || len(p.View.Rows) == 0 {
		return p, stale
	}
	p.ID, p.State = id, state
	return p, nil
}
func (p *urlPlan) transition(st *Store, user, to string) error {
	tx, e := st.db.Begin()
	if e != nil {
		return stale
	}
	defer tx.Rollback()
	r, e := tx.Exec("UPDATE url_plans SET state=? WHERE id=? AND state=?", to, p.ID, p.State)
	if e != nil {
		return stale
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return stale
	}
	if _, e = tx.Exec("INSERT INTO audit(actor,scope,action,item) VALUES(?,?,?,?)", user, p.Thread, "urls:"+to, p.ID); e != nil || tx.Commit() != nil {
		return stale
	}
	p.State = to
	return nil
}

var errAdapter = errors.New("網站未確認變更。請核對外掛狀態，必要時執行還原。")

type urlAdapter struct {
	client *http.Client
	site   shop
}

func (a urlAdapter) send(ctx context.Context, p urlPlan, action string) error {
	if a.site.auth == "" || a.site.host != p.Host {
		return deniedTool
	}
	rows := map[string]string{}
	for _, r := range p.View.Rows {
		rows[strconv.Itoa(r.ID)] = r.Slug
	}
	raw, _ := json.Marshal(map[string]any{"token": p.Token, "action": action, "products": rows})
	r, e := http.NewRequestWithContext(ctx, "POST", "https://"+p.Host+"/index.php?rest_route=/jarvis-flow/v1/product-urls", bytes.NewReader(raw))
	if e != nil {
		return errAdapter
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Basic "+a.site.auth)
	res, e := a.client.Do(r)
	if e != nil {
		return errAdapter
	}
	defer res.Body.Close()
	var ack struct{ Token, Action string }
	if res.StatusCode == 401 || res.StatusCode == 403 || res.StatusCode == 404 || res.StatusCode == 409 {
		return errors.New("外掛未就緒、授權不足或已有其他網址規則。請核對網站狀態。")
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&ack) != nil || ack.Token != p.Token || ack.Action != action {
		return errAdapter
	}
	return nil
}
func (a urlAdapter) verify(ctx context.Context, p urlPlan) error {
	for _, r := range p.View.Rows {
		req, e := http.NewRequestWithContext(ctx, "GET", r.Old, nil)
		if e != nil {
			return errAdapter
		}
		res, e := a.client.Do(req)
		if e != nil {
			return errAdapter
		}
		res.Body.Close()
		loc, _ := url.PathUnescape(res.Header.Get("Location"))
		want, _ := url.PathUnescape(r.New)
		if res.StatusCode != 301 || loc != want {
			return errAdapter
		}
		if ok, _ := pageMatch(ctx, a.client, r.New, r.ID); !ok {
			return errAdapter
		}
	}
	return nil
}

func (p *urlPlan) act(ctx context.Context, st *Store, b siteProject, user string, owner bool, roles []string, action string, client *http.Client) error {
	if b.Host != p.Host || b.Guild != p.Guild || b.Channel != p.Parent || !st.canRead(b) {
		return deniedTool
	}
	if action == "cancel" && user == p.Actor && (p.State == "preview" || p.State == "pending") {
		return p.transition(st, user, "cancelled")
	}
	if action == "accept" && p.State == "preview" && user == p.Actor && time.Now().Unix()-p.Created < 900 {
		return p.transition(st, user, "accepted")
	}
	v, _, e := st.control(b.Host)
	if e != nil || !v.Policy.URLWrites || !st.publisher(b, owner, roles) {
		return deniedTool
	}
	site, e := st.siteShop(b)
	if e != nil || site.auth == "" {
		return deniedTool
	}
	a := urlAdapter{client, site}
	if action == "restore" && (p.State == "applied" || p.State == "unknown") {
		if e = p.transition(st, user, "restoring"); e != nil {
			return e
		}
		if e = a.send(ctx, *p, "restore"); e != nil {
			p.transition(st, user, "unknown")
			return e
		}
		return p.transition(st, user, "restored")
	}
	if action != "apply" || p.State != "pending" || time.Now().Unix()-p.Created >= int64(planTTL.Seconds()) || p.Revision != v.Revision {
		return stale
	}
	if e = p.transition(st, user, "checking"); e != nil {
		return e
	}
	fresh, e := inventory(ctx, client, p.Host)
	if e != nil || len(fresh.Rows) != len(p.View.Rows) {
		p.transition(st, user, "conflict")
		return errInventory
	}
	for i, r := range fresh.Rows {
		old := p.View.Rows[i]
		if r.ID != old.ID || r.Old != old.Old || r.Slug != old.Slug || r.New != old.New {
			p.transition(st, user, "conflict")
			return stale
		}
		if ok, _ := pageMatch(ctx, client, r.Old, r.ID); !ok {
			p.transition(st, user, "conflict")
			return errors.New("舊址與商品或 canonical 不符，未進行套用。")
		}
		if _, status := pageMatch(ctx, client, r.New, r.ID); status != "HTTP 404" && status != "200 但為首頁" {
			p.transition(st, user, "conflict")
			return errors.New("候選網址已有內容或無法驗證，未進行套用。")
		}
	}
	latest, _, e := st.control(b.Host)
	if e != nil || latest.Revision != p.Revision || !st.publisher(b, owner, roles) || ctx.Err() != nil {
		p.transition(st, user, "conflict")
		return deniedTool
	}
	if e = p.transition(st, user, "applying"); e != nil {
		return e
	}
	if e = a.send(ctx, *p, "apply"); e != nil {
		p.transition(st, user, "unknown")
		return e
	}
	if e = a.verify(ctx, *p); e != nil {
		recovery, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if a.send(recovery, *p, "restore") == nil {
			return p.transition(st, user, "rolled_back")
		}
		p.transition(st, user, "unknown")
		return errAdapter
	}
	return p.transition(st, user, "applied")
}

func (p urlPlan) card() (string, []d.MessageComponent) {
	label := map[string]string{"preview": "唯讀預覽，核准只保存提案", "pending": "等待發布者核准，將套用整批 301", "accepted": "已核准草稿，未發布", "cancelled": "已取消", "conflict": "版本衝突，請重新規劃", "applied": "已套用，逐筆檢查通過", "restored": "已移除本批網址規則", "rolled_back": "驗證未通過，已自動撤回", "unknown": "狀態不明，請核對後還原"}[p.State]
	if label == "" {
		label = p.State
	}
	last := p.View.Rows[len(p.View.Rows)-1]
	msg := fmt.Sprintf("**%s · 商品網址提案 #%d** ｜ %s\nAI 規劃 → MCP 盤點 %d 筆 → 抽查 %d 筆 → 301 對照表\n\n**商品 #%d**\n原址  `/?product=%s`\n候選  `/product/%s/`\n%s\n\n**SEO** 保留代稱，舊址 301 至新址，新頁使用自身 canonical。\n**AIO / GEO** 維持商品 ID 和名稱，讓可引用的商品網址一致。商品結構化資料及 Sitemap 仍需另驗。\n僅調整對照表中的商品路由，不改全站固定網址、價格或文案。需 WordPress 路由外掛。", p.Host, p.ID, label, len(p.View.Rows), p.View.Checked, last.ID, last.Slug, last.Slug, last.Check)
	var btn []d.MessageComponent
	add := func(a, name string, style d.ButtonStyle) {
		btn = append(btn, d.Button{CustomID: fmt.Sprintf("jf12:%s:%d", a, p.ID), Label: name, Style: style})
	}
	if p.State == "preview" || p.State == "pending" {
		msg += fmt.Sprintf("\n核准期限 <t:%d:R>", p.Created+900)
		if time.Now().Unix()-p.Created < 900 {
			if p.State == "preview" {
				add("accept", "核准草稿（不發布）", d.SuccessButton)
			} else {
				add("apply", "核准整批上線", d.DangerButton)
			}
			add("cancel", "取消", d.SecondaryButton)
		}
	} else if p.State == "applied" || p.State == "unknown" {
		add("restore", "還原本批網址", d.DangerButton)
	}
	if len(btn) == 0 {
		return msg, []d.MessageComponent{}
	}
	return msg, []d.MessageComponent{d.ActionsRow{Components: btn}}
}
func sendURL(s *d.Session, p urlPlan) error {
	msg, buttons := p.card()
	_, e := s.ChannelMessageSendComplex(p.Thread, &d.MessageSend{Content: msg, Components: buttons, AllowedMentions: silent, Files: []*d.File{{Name: fmt.Sprintf("urls-%d.csv", p.ID), Reader: bytes.NewReader(p.View.csv())}}})
	return e
}

func reviewURL(ctx context.Context, s *d.Session, i *d.InteractionCreate, cfg Settings, st *Store) {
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
	id, e := strconv.ParseInt(parts[2], 10, 64)
	if e != nil || id < 1 {
		return
	}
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
	lookup := user
	if parts[1] == "apply" || parts[1] == "restore" {
		lookup = cfg.Owner
	}
	host, e := panel.taskHost(cfg, i.GuildID, ch.ParentID, lookup, i.Member.Roles)
	if e != nil || host == "" {
		fail(deniedTool.Error())
		return
	}
	b := panel.Projects[host]
	p, e := loadURL(st, b, ch.ID, id)
	if e != nil {
		fail(stale.Error())
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()
	e = p.act(ctx, st, b, user, user == cfg.Owner, i.Member.Roles, parts[1], siteHTTP())
	if e != nil {
		fail(e.Error())
		if p.State != "unknown" && p.State != "conflict" {
			return
		}
	}
	msg, buttons := p.card()
	if _, e = s.InteractionResponseEdit(i.Interaction, &d.WebhookEdit{Content: &msg, Components: &buttons, AllowedMentions: silent}); e != nil {
		fail("請在此串使用 /task goal:網址紀錄")
	}
}
