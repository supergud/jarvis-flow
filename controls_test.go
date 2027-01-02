package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func setupVault(t *testing.T) {
	t.Helper()
	t.Setenv("JARVIS_MCP_DIR", t.TempDir())
	if e := os.WriteFile(filepath.Join(siteDir(), "vault.key"), make([]byte, 32), 0600); e != nil {
		t.Fatal(e)
	}
}
func configureAI(t *testing.T, s *Store) {
	setupVault(t)
	if e := s.saveControl(controlInput{Name: copyKey, Secret: "test-key-value", Policy: controlPolicy{Mode: "on", Model: "mock", Cost: 30, Limit: 100, Runs: 8}}, "web/1", nil, nil); e != nil {
		t.Fatal(e)
	}
}
func TestControls(t *testing.T) {
	s, _ := reviewStore(t)
	configureAI(t, s)
	v, b, e := s.control(copyKey)
	raw, _ := json.Marshal(v)
	if e != nil || !v.Stored || bytes.Contains(append(raw, b...), []byte("test-key-value")) {
		t.Fatal("key exposure")
	}
	if _, e = unlock("other", b); e == nil {
		t.Fatal("wrong purpose")
	}
	var wg sync.WaitGroup
	var n atomic.Int32
	for range 12 {
		wg.Go(func() {
			if _, _, e := s.ai(copyKey, true); e == nil {
				n.Add(1)
			}
		})
	}
	wg.Wait()
	if n.Load() != 3 {
		t.Fatal(n.Load())
	}
	if _, _, e = s.ai(copyKey, false); e != overBudget {
		t.Fatal("preflight")
	}
	change := controlInput{Name: copyKey, Revision: 1, Policy: v.Policy, Secret: "different-test-key"}
	if s.saveControl(change, "web/1", nil, nil) != nil || s.saveControl(change, "web/1", nil, nil) == nil {
		t.Fatal("revision")
	}
	if _, _, e = s.ai(copyKey, true); e != overBudget {
		t.Fatal("rotation reset spend")
	}
	change.Revision = 2
	change.Secret = ""
	change.Remove = true
	change.Policy.Mode = "off"
	if s.saveControl(change, "web/1", nil, nil) != nil {
		t.Fatal("remove")
	}
	if _, _, e = s.ai(copyKey, false); e == nil {
		t.Fatal("disabled")
	}
}
func TestSiteControls(t *testing.T) {
	s, _ := reviewStore(t)
	setupVault(t)
	b := siteProject{"shop.example.org", "g", "ch", "reader"}
	panel := &sitePanel{Sites: map[string]string{b.Host: "shop"}, Projects: map[string]siteProject{b.Host: b}}
	dir := &discordDirectory{Guilds: map[string]guildOptions{"g": {Roles: map[string]string{"publisher": "Publish"}}}}
	in := controlInput{Name: b.Host, Policy: controlPolicy{Mode: "write", Roles: []string{"publisher"}, Binding: b}}
	if !s.canRead(b) || s.publisher(b, true, nil) || s.saveControl(in, "web", panel, dir) == nil {
		t.Fatal("default")
	}
	in.Username = "editor"
	in.Secret = "test-only-password"
	if e := s.saveControl(in, "web", panel, dir); e != nil {
		t.Fatal(e)
	}
	if !s.publisher(b, false, []string{"publisher"}) || s.publisher(b, false, []string{"reader"}) || !s.publisher(b, true, nil) {
		t.Fatal("roles")
	}
	if site, e := s.siteShop(b); e != nil || site.auth == "" {
		t.Fatal("write")
	}
	other := b
	other.Channel = "changed"
	if s.canRead(other) || s.publisher(other, true, nil) {
		t.Fatal("binding")
	}
	in.Revision = 1
	in.Policy.Roles = []string{"g"}
	if s.saveControl(in, "web", panel, dir) == nil {
		t.Fatal("everyone")
	}
	in.Policy.Roles = nil
	in.Policy.Mode = "read"
	if s.saveControl(in, "web", panel, dir) != nil || s.publisher(b, true, nil) || !s.canRead(b) {
		t.Fatal("read")
	}
	in.Policy.Mode = "off"
	in.Revision++
	if s.saveControl(in, "web", panel, dir) != nil || s.canRead(b) {
		t.Fatal("off")
	}
}
