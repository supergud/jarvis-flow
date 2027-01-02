package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContainerBoundary(t *testing.T) {
	for _, n := range []string{"../escape", ".env", ".git/config", "private.key", "."} {
		if (fileset{n: []byte("x")}).write(t.TempDir()) == nil {
			t.Fatal(n)
		}
	}
	if allowedImage("other:untrusted", false) || allowedImage("alpine:3.21", false) {
		t.Fatal("untrusted image")
	}
	root := t.TempDir()
	if e := (fileset{"src/demo": []byte("ok")}).write(root); e != nil {
		t.Fatal(e)
	}
	snap, e := collectFiles(root)
	if e != nil || string(snap["src/demo"]) != "ok" {
		t.Fatal(e)
	}
	if os.Symlink(root, filepath.Join(root, "link")) == nil {
		if _, e := collectFiles(root); e == nil {
			t.Fatal("link")
		}
	}
}
func TestRefundAndUsage(t *testing.T) {
	s, _ := reviewStore(t)
	configureAI(t, s)
	prior := http.DefaultTransport
	defer func() { http.DefaultTransport = prior }()
	status := 429
	body := `{"error":{"code":"credit_balance_exhausted"}}`
	http.DefaultTransport = directoryTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	if _, e := s.generate(t.Context(), "shop", "old", "task"); e == nil || !strings.Contains(e.Error(), "已退回") {
		t.Fatal(e)
	}
	check := func(n int) {
		var count, cents int
		if e := s.db.QueryRow("SELECT runs,cents FROM allowance WHERE name=?", copyKey).Scan(&count, &cents); e != nil || count != n || cents != 30*n {
			t.Fatal(count, cents, e)
		}
	}
	check(0)
	status = 503
	s.generate(t.Context(), "shop", "old", "task")
	check(1)
	status = 200
	if s.probe(copyKey) != nil {
		t.Fatal("probe")
	}
	check(1)
	body = `{"choices":[{"message":{"content":"文案"},"finish_reason":"stop"}],"usage":{"prompt_tokens":25,"completion_tokens":5}}`
	if _, e := s.generate(t.Context(), "shop", "old", "task"); e != nil {
		t.Fatal(e)
	}
	check(2)
	if _, _, e := s.ai(copyKey, true); e != nil || s.warning(copyKey) == "" {
		t.Fatal("threshold")
	}
	if e := s.recordUsage(reservation{month: monthUTC()}, "gpt-4.1-mini", tokenUsage{Input: 10, Output: 10}); e != nil {
		t.Fatal(e)
	}
	var nano int
	if e := s.db.QueryRow("SELECT sum(nanousd) FROM generation_usage").Scan(&nano); e != nil || nano != 20000 {
		t.Fatal(e, nano)
	}
}
