package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestURLWorkflow(t *testing.T) {
	st, _ := reviewStore(t)
	configureAI(t, st)
	b := siteProject{"shop.example.org", "g", "parent", "reader"}
	scope := planScope{st, b, 0}
	panel := &sitePanel{Sites: map[string]string{b.Host: "shop"}, Projects: map[string]siteProject{b.Host: b}}
	dir := &discordDirectory{Guilds: map[string]guildOptions{"g": {Roles: map[string]string{"publisher": "Publish"}}}}
	answer := `{"steps":["product_urls","check_pages","redirect_preview"]}`
	active, broken, changed := false, false, false
	calls := 0
	client := siteHTTP()
	client.Transport = directoryTransport(func(r *http.Request) (*http.Response, error) {
		res := &http.Response{StatusCode: 200, Header: http.Header{}}
		body := ""
		switch {
		case r.URL.Host == "api.openai.com":
			raw, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": answer}, "finish_reason": "stop"}}})
			body = string(raw)
		case r.URL.Host != b.Host:
			t.Fatal("wrong host")
		case r.Method == "POST":
			if r.Header.Get("Authorization") == "" || r.URL.Query().Get("rest_route") != "/jarvis-flow/v1/product-urls" {
				t.Fatal("unexpected write")
			}
			var m map[string]any
			json.NewDecoder(r.Body).Decode(&m)
			calls++
			active = m["action"] == "apply"
			raw, _ := json.Marshal(m)
			body = string(raw)
		case r.Header.Get("Authorization") != "":
			t.Fatal("public GET carried credential")
		case r.URL.Path == "/index.php":
			res.Header.Set("X-WP-Total", "1")
			body = `[{"id":57,"name":"=1","slug":"nuts","permalink":"https://shop.example.org/?product=nuts"}]`
			if changed {
				body = strings.ReplaceAll(body, "nuts", "other")
			}
		case r.URL.Path == "/" && active:
			res.StatusCode = 301
			res.Header.Set("Location", "https://shop.example.org/product/nuts/")
		case r.URL.Path == "/product/nuts/" && (!active || broken):
			body = `<body class="home blog">`
		default:
			body = `<link rel="canonical" href="` + r.URL.String() + `"><body class="postid-57">`
		}
		res.Body = io.NopCloser(strings.NewReader(body))
		return res, nil
	})
	prior := http.DefaultTransport
	http.DefaultTransport = client.Transport
	defer func() { http.DefaultTransport = prior }()
	ctx := t.Context()
	plan, e := scope.plan(ctx, "修正網址 SEO AIO GEO")
	if e != nil {
		t.Fatal(e)
	}
	answer = `{"steps":["publish"]}`
	if _, e = scope.plan(ctx, "網址"); e == nil {
		t.Fatal("unapproved tool")
	}
	v, _, e := scope.execute(ctx, plan, client)
	if e != nil || len(v.Rows) != 1 || !strings.Contains(string(v.csv()), "200 但為首頁") || !strings.Contains(string(v.csv()), "'=1") {
		t.Fatal(v, e)
	}
	p := urlPlan{Host: b.Host, Guild: b.Guild, Parent: b.Channel, Thread: "thread", Actor: "author", State: "preview", View: v}
	if e = p.save(st); e != nil {
		t.Fatal(e)
	}
	if _, e = loadURL(st, b, "elsewhere", p.ID); e == nil {
		t.Fatal("cross thread")
	}
	if p.act(ctx, st, b, "author", true, nil, "apply", client) == nil || calls > 0 {
		t.Fatal("read-only")
	}
	if p.act(ctx, st, b, "author", false, nil, "accept", client) != nil || calls > 0 {
		t.Fatal("draft")
	}
	input := controlInput{Name: b.Host, Username: "test", Secret: "test-app-password", Policy: controlPolicy{Mode: "write", Binding: b, Roles: []string{"publisher"}, URLWrites: true}}
	if e = st.saveControl(input, "web/1", panel, dir); e != nil {
		t.Fatal(e)
	}
	if scope.allowed("product_urls") {
		t.Fatal("policy revocation")
	}
	p.State = "pending"
	p.Revision = 1
	p.save(st)
	act := func(a string) error { return p.act(ctx, st, b, "reviewer", false, []string{"publisher"}, a, client) }
	p.Created -= int64(time.Hour.Seconds())
	if act("apply") == nil || calls != 0 {
		t.Fatal("expiry")
	}
	p, e = loadURL(st, b, "thread", p.ID)
	if e != nil {
		t.Fatal(e)
	}
	if p.act(ctx, st, b, "author", false, nil, "apply", client) == nil || calls != 0 {
		t.Fatal("wrong role")
	}
	replay := p
	if e = act("apply"); e != nil || !active || p.State != "applied" {
		t.Fatal(e, p.State)
	}
	if replay.act(ctx, st, b, "reviewer", true, nil, "apply", client) == nil || calls != 1 {
		t.Fatal("replay")
	}
	if e = act("restore"); e != nil || active || calls != 2 {
		t.Fatal("restore", e)
	}
	p.State = "pending"
	p.save(st)
	broken = true
	if e = act("apply"); e != nil || active || p.State != "rolled_back" || calls != 4 {
		t.Fatal("rollback", e, p.State)
	}
	p.State = "pending"
	p.save(st)
	changed = true
	if act("apply") == nil || calls != 4 {
		t.Fatal("stale inventory")
	}
}
