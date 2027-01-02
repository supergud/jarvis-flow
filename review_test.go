package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func reviewStore(t *testing.T) (*Store, *proposal) {
	t.Helper()
	st, e := openStore(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { st.db.Close() })
	p := &proposal{guild: "g", parent: "c", thread: "t", actor: "owner", host: "shop.example.org", product: 57, before: "<p>舊文</p>", after: "<p>新文</p>", state: "pending"}
	if e = p.save(st); e != nil {
		t.Fatal(e)
	}
	return st, p
}
func TestReviewFlow(t *testing.T) {
	st, p := reviewStore(t)
	ctx := t.Context()
	site := shop{p.host, "test"}
	current := p.before
	writes := 0
	original := http.DefaultTransport
	defer func() { http.DefaultTransport = original }()
	http.DefaultTransport = directoryTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != site.host || r.URL.Query().Get("rest_route") != "/wc/v3/products/57" || r.Header.Get("Authorization") != "Basic test" {
			t.Fatal(r.URL)
		}
		if r.Method == "PUT" {
			var m map[string]string
			if json.NewDecoder(r.Body).Decode(&m) != nil || len(m) != 1 || m["short_description"] == "" {
				t.Fatal(m)
			}
			current = m["short_description"]
			writes++
		} else if r.Method != "GET" {
			t.Fatal(r.Method)
		}
		raw, _ := json.Marshal(productCopy{57, "南瓜", current, "publish"})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	})
	other := *p
	other.actor = "intruder"
	if other.load(st) == nil {
		t.Fatal("actor")
	}
	other = *p
	other.thread = "elsewhere"
	if other.load(st) == nil {
		t.Fatal("scope")
	}
	duplicate := *p
	if p.act(ctx, st, site, "approve") != nil || writes != 1 || current != p.after {
		t.Fatal(p)
	}
	if duplicate.act(ctx, st, site, "approve") == nil || writes != 1 {
		t.Fatal("replay")
	}
	if duplicate.load(st) != nil || duplicate.state != "applied" || duplicate.act(ctx, st, site, "restore") != nil || current != p.before || writes != 2 {
		t.Fatal(duplicate)
	}
	current = "edited elsewhere"
	if p.save(st) != nil || p.act(ctx, st, site, "restore") == nil || writes != 2 || p.state != "conflict" {
		t.Fatal("conflict")
	}
}
func TestPreviewOnly(t *testing.T) {
	st, p := reviewStore(t)
	p.state = "preview"
	if p.save(st) != nil {
		t.Fatal()
	}
	if p.act(t.Context(), st, shop{p.host, "later"}, "approve") == nil {
		t.Fatal("escalated preview")
	}
	if p.act(t.Context(), st, shop{}, "accept") != nil || p.state != "accepted" {
		t.Fatal(p)
	}
	p.state = "pending"
	if p.save(st) != nil {
		t.Fatal()
	}
	p.created = time.Now().Unix() - 901
	if p.act(t.Context(), st, shop{p.host, "key"}, "approve") == nil {
		t.Fatal("expired")
	}
	if p.act(t.Context(), st, shop{}, "cancel") != nil || p.state != "cancelled" {
		t.Fatal(p)
	}
}
func TestCopyAI(t *testing.T) {
	for s, want := range map[string]string{"想知道目前有多少商品": "商品", "部落格發了幾篇文章": "文章", "店裡有哪些商品分類": "商品分類"} {
		if label, ok := naturalQuery(s); !ok || label != want {
			t.Fatal(s, label)
		}
	}
	p := productCopy{57, "南瓜子", "<p>原文</p>\n<p>聲明</p>", "publish"}
	st, _ := reviewStore(t)
	got, _, e := st.draft(t.Context(), p, "商品 #57 短描述改成「南瓜子脆片，適合泡茶時分享。」")
	if e != nil || got != "<p>南瓜子脆片，適合泡茶時分享。</p>\n<p>聲明</p>" {
		t.Fatal(got, e)
	}
	t.Setenv("CREDENTIALS_DIRECTORY", t.TempDir())
	configureAI(t, st)
	t.Setenv("JARVIS_COPY_MODEL", "mock")
	orig := http.DefaultTransport
	defer func() { http.DefaultTransport = orig }()
	http.DefaultTransport = directoryTransport(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "聲明") || r.URL.Host != "api.openai.com" || r.Header.Get("Authorization") != "Bearer test-key-value" {
			t.Fatal("data boundary")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"新版"},"finish_reason":"stop"}]}`))}, nil
	})
	got, _, e = st.draft(t.Context(), p, "幫商品 #57 改寫短描述")
	if e != nil || got != "<p>新版</p>\n<p>聲明</p>" {
		t.Fatal(got, e)
	}
}
