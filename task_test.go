package main

import (
	d "github.com/bwmarrin/discordgo"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestTaskRouting(t *testing.T) {
	host := "shop.example.org"
	p := sitePanel{Sites: map[string]string{host: "shop"}, Projects: map[string]siteProject{host: {host, "g", "web", "admin"}}}
	s := Settings{Owner: "owner", Projects: []Project{{Guild: "g", Channel: "git"}}}
	for _, tc := range []struct {
		guild, ch, user, role, want string
		denied                      bool
	}{
		{"g", "git", "u", "admin", "", false},
		{"g", "web", "u", "admin", host, false},
		{"g", "web", "owner", "", host, false},
		{"g", "web", "u", "other", "", true},
		{"other", "web", "owner", "admin", "", true},
	} {
		got, err := p.taskHost(s, tc.guild, tc.ch, tc.user, []string{tc.role})
		if got != tc.want || (err != nil) != tc.denied {
			t.Fatal(tc, got, err)
		}
	}
	s.Projects[0].Channel = "web"
	if _, e := p.taskHost(s, "g", "web", "owner", nil); e == nil {
		t.Fatal("ambiguous route")
	}
}

type fakeThreads struct{ calls int }

func (f *fakeThreads) ThreadStartComplex(id string, start *d.ThreadStart, _ ...d.RequestOption) (*d.Channel, error) {
	f.calls++
	return &d.Channel{ParentID: id, ID: "t", Type: start.Type}, nil
}
func TestTaskThreads(t *testing.T) {
	f := new(fakeThreads)
	thread, _ := taskThread(f, &d.Channel{ID: "parent"}, "商品")
	again, _ := taskThread(f, thread, "商品")
	if again != thread || thread.ParentID != "parent" || f.calls != 1 {
		t.Fatal(thread, again)
	}
}
func TestTaskQuery(t *testing.T) {
	for _, goal := range []string{"修改商品", "刪除文章", "查詢商品並更新價格", "https://example.org", ""} {
		if _, ok := taskLabel(goal); ok {
			t.Fatal(goal)
		}
	}
	label, ok := taskLabel("請幫我列出所有商品分類")
	if !ok || label != "商品分類" {
		t.Fatal(label)
	}
	client := siteHTTP()
	client.Transport = directoryTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Query().Get("rest_route") != "/wc/store/v1/products/categories" || r.Header.Get("Authorization") != "" {
			t.Error("wrong tool")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("[{\"name\":\"堅果\"}]"))}, nil
	})
	rep, e := queryReport(t.Context(), "shop.example.org", client, label)
	if e != nil || len(rep.Lists) != 1 || !strings.Contains(siteResult("shop.example.org", rep), "堅果") {
		t.Fatal(e, rep)
	}
}
