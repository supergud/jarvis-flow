package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeDiscoveryOnly(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("JARVIS_MCP_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "shop.example.org.auth"), []byte("fake"), 0600); err != nil {
		t.Fatal(err)
	}
	prior := http.DefaultTransport
	defer func() { http.DefaultTransport = prior }()
	http.DefaultTransport = directoryTransport(func(r *http.Request) (*http.Response, error) {
		var req struct {
			Method string
			ID     any
			Params struct{ ProtocolVersion string }
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		if r.Header.Get("Authorization") != "Basic fake" {
			t.Error("missing auth")
		}
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": req.Params.ProtocolVersion, "serverInfo": map[string]string{"name": "test", "version": "1"}, "capabilities": map[string]any{"tools": map[string]any{}}}
		case "notifications/initialized":
			return &http.Response{Request: r, StatusCode: 202, Body: http.NoBody}, nil
		case "tools/list":
			result = map[string]any{"tools": []any{map[string]any{"name": "never_execute", "inputSchema": map[string]any{"type": "object"}}}}
		default:
			t.Errorf("unexpected method %s", req.Method)
		}
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "result": result, "id": req.ID})
		return &http.Response{Request: r, StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	})
	var report siteReport
	nativeReport(context.Background(), "shop.example.org", &report)
	if len(report.Tools) != 1 || report.Tools[0] != "never_execute" {
		t.Fatal(report)
	}
}

func TestSiteMCP(t *testing.T) {
	client := siteHTTP()
	calls := 0
	client.Transport = directoryTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Host != "shop.example.org" || r.Header.Get("Authorization") != "" || r.URL.Query().Get("rest_route") != siteTools[calls].Route {
			t.Errorf("unexpected request %v", r.URL)
		}
		calls++
		headers := http.Header{"X-Wp-Total": {"41"}}
		if calls == 2 {
			headers = nil
		}
		return &http.Response{StatusCode: 200, Header: headers, Body: io.NopCloser(strings.NewReader(`[{"name":"A &amp; B"}]`))}, nil
	})
	rep, e := publicReport(context.Background(), "shop.example.org", client)
	if e != nil || calls != 4 || rep.Lists[0].Names[0] != "A & B" || rep.Lists[0].Total != 41 || rep.Lists[1].Total != 1 {
		t.Fatal(rep, e, calls)
	}
	client.Transport = directoryTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://elsewhere.example/"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	if _, e = publicReport(context.Background(), "shop.example.org", client); e == nil {
		t.Fatal("redirect accepted")
	}
}
func TestSiteBinding(t *testing.T) {
	p := sitePanel{Sites: map[string]string{"shop.example.org": "Shop"}, Projects: map[string]siteProject{}}
	d := &discordDirectory{Guilds: map[string]guildOptions{"1": {Channels: map[string]string{"2": "shop"}, Roles: map[string]string{"3": "admin"}}}}
	b := siteProject{Host: "shop.example.org", Guild: "1", Channel: "2", Role: "3"}
	if p.bind(Settings{}, d, b) != nil || p.resolve("1", "2", []string{"3"}, false) != b.Host || p.resolve("1", "2", nil, false) != "" || p.resolve("9", "2", nil, true) != "" {
		t.Fatal("binding")
	}
	b.Host = "127.0.0.1"
	if p.bind(Settings{}, d, b) == nil {
		t.Fatal("unapproved domain")
	}
}
func TestSiteNativeAuth(t *testing.T) {
	calls := 0
	tr := wpTransport{"shop.example.org", "mock", directoryTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Authorization") != "Basic mock" {
			t.Error("missing credentials")
		}
		return &http.Response{StatusCode: 200}, nil
	})}
	for _, host := range []string{"evil.example.org", "shop.example.org"} {
		r, _ := http.NewRequest("POST", "https://"+host+"/index.php?rest_route=/mcp/mcp-adapter-default-server", nil)
		_, e := tr.RoundTrip(r)
		if (host == "shop.example.org") != (e == nil) || r.Header.Get("Authorization") != "" {
			t.Fatal("credential scope")
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}
