package main

import (
	"context"
	"encoding/json"
	d "github.com/bwmarrin/discordgo"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettings(t *testing.T) {
	root := t.TempDir()
	conf := Settings{Owner: "owner", State: t.TempDir(), Roots: []string{root}, Projects: []Project{
		{Name: "one", Guild: "guild", Channel: "channel", Repo: root, AgentImage: "agent", TestImage: "test", Test: []string{"true"}, Roles: []Policy{{ID: "viewer"}, {ID: "dev", Write: []string{"src/**"}}}},
		{Name: "two", Guild: "other", Channel: "second", Repo: root, AgentImage: "agent", TestImage: "test", Test: []string{"true"}, Roles: []Policy{{ID: "team"}}},
	}}
	data, _ := json.Marshal(conf)
	s, e := loadSettings(data)
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := s.resolve("other", "channel", "me", []string{"dev"}); ok {
		t.Fatal("wrong guild")
	}
	if _, ok := s.resolve("guild", "channel", "me", []string{"team"}); ok {
		t.Fatal("wrong role")
	}
	if c, ok := s.resolve("other", "second", "me", []string{"team"}); !ok || len(c.Role.Write) != 0 {
		t.Fatal("viewer")
	}
	conf.Roots = []string{t.TempDir()}
	data, _ = json.Marshal(conf)
	if _, e = loadSettings(data); e == nil {
		t.Fatal("outside root")
	}
}
func TestMemory(t *testing.T) {
	dir := t.TempDir()
	s, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	keys := []string{"global", "guild/a", "project/a/b", "thread/123"}
	data := d.ApplicationCommandInteractionData{Name: "memory"}
	for _, v := range []string{"action", "scope", "text"} {
		data.Options = append(data.Options, &d.ApplicationCommandInteractionDataOption{Name: v, Type: d.ApplicationCommandOptionString})
	}
	data.Options[0].Value = "add"
	data.Options[1].Value = "project"
	data.Options[2].Value = "繁體中文"
	if _, e = s.handleMemory(data, keys, "x", "me", false, false); e == nil {
		t.Fatal("unauthorized")
	}
	if _, e = s.handleMemory(data, keys, "x", "me", false, true); e != nil {
		t.Fatal(e)
	}
	data.Options[1].Value = "global"
	if _, e = s.handleMemory(data, keys, "x", "me", false, true); e == nil {
		t.Fatal("global escalation")
	}
	if e = s.change(keys[2], "me", "add", "token=example", 0); e == nil {
		t.Fatal("secret")
	}
	if _, e = s.temporary("x", "add", "temporary"); e != nil {
		t.Fatal(e)
	}
	if v, e := s.snapshot(keys, "x"); e != nil || !strings.Contains(v, "temporary") {
		t.Fatal(v, e)
	}
	if v, e := s.snapshot([]string{"project/a/other"}, "y"); e != nil || v != "" {
		t.Fatal(v, e)
	}
	s.db.Close()
	s, e = openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.db.Close()
	if v, e := s.snapshot(keys, "x"); e != nil || !strings.Contains(v, "繁體中文") || strings.Contains(v, "temporary") {
		t.Fatal(v, e)
	}
	if e = s.change("other", "me", "remove", "", 1); e == nil {
		t.Fatal("cross-project removal")
	}
	for _, action := range []string{"remove", "restore"} {
		if e = s.change(keys[2], "me", action, "", 1); e != nil {
			t.Fatal(e)
		}
	}
	var count int
	if e = s.db.QueryRow("SELECT count(*) FROM audit").Scan(&count); e != nil || count != 3 {
		t.Fatal(count, e)
	}
}
func TestRestrictedWorkspace(t *testing.T) {
	ctx := context.Background()
	tree := filepath.Join(t.TempDir(), "tree")
	os.MkdirAll(filepath.Join(tree, "src"), 0700)
	for _, name := range []string{"src/code", "src/.env.local", "src/private", "readme", "hidden"} {
		if e := os.WriteFile(filepath.Join(tree, name), []byte("original"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	for _, args := range [][]string{{"init"}, {"add", "-A"}} {
		if _, e := git(ctx, tree, args...); e != nil {
			t.Fatal(e)
		}
	}
	c := Config{Role: Policy{Read: []string{"readme"}, Write: []string{"src/**"}}, Protected: []string{"src/private"}}
	for _, name := range []string{"src/../outside", "src/.git/config", "src/.ENV", "src/JARVIS.md", "src/private", "src/file:ads", "src/f.key", "src/file~1"} {
		if c.permits(name, true) {
			t.Fatal(name)
		}
	}
	e := isolated(ctx, c, tree, false, func(dir string) error {
		for _, name := range []string{"src/private", "hidden", "src/.env.local", ".git"} {
			if _, e := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(e) {
				t.Fatal(name)
			}
		}
		if e := os.WriteFile(filepath.Join(dir, "src/code"), []byte("bad"), 0600); e != nil {
			t.Fatal(e)
		}
		return os.Remove(filepath.Join(dir, "readme"))
	})
	if e == nil || !strings.Contains(e.Error(), "拒絕") {
		t.Fatal(e)
	}
	if v, _ := os.ReadFile(filepath.Join(tree, "src/code")); string(v) != "original" {
		t.Fatal("partial import")
	}
	e = isolated(ctx, c, tree, false, func(dir string) error { return os.WriteFile(filepath.Join(dir, "src/code"), []byte("good"), 0600) })
	if e != nil {
		t.Fatal(e)
	}
	if v, _ := os.ReadFile(filepath.Join(tree, "src/code")); string(v) != "good" {
		t.Fatal("no change")
	}
}
func TestDockerIsolation(t *testing.T) {
	if os.Getenv("JARVIS_DOCKER_TEST") != "1" {
		t.Skip("opt-in Docker test")
	}
	ctx := context.Background()
	tree := filepath.Join(t.TempDir(), "tree")
	os.Mkdir(tree, 0700)
	if _, e := git(ctx, tree, "init"); e != nil {
		t.Fatal(e)
	}
	c := Config{Role: Policy{Write: []string{"ok"}}, TestImage: "alpine:3.21", Test: []string{"sh", "-ec", "test -f ok && test ! -e .git && test -z \"$DISCORD_TOKEN\""}}
	e := isolated(ctx, c, tree, false, func(dir string) error {
		args := append(dockerArgs(dir, c.TestImage, false), "sh", "-ec", "test ! -e .git && echo pass > ok")
		r, e := command(ctx, dir, "", args...)
		if e != nil {
			return e
		}
		return r.EnsureSuccessful()
	})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = git(ctx, tree, "add", "ok"); e != nil {
		t.Fatal(e)
	}
	r, e := runTests(ctx, c, tree)
	if e != nil || !r.Successful() {
		t.Fatal(r, e)
	}
}
