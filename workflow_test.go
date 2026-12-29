package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLegacy(t *testing.T) {
	data := []byte(`{"Repo":"REPO","State":"STATE","Guild":"g","Role":"dev","Channel":"c","Test":["git","status"]}`)
	config := strings.NewReplacer("REPO", filepath.ToSlash(t.TempDir()), "STATE", filepath.ToSlash(t.TempDir())).Replace(string(data))
	s, e := loadSettings([]byte(config))
	if e != nil || !s.legacy {
		t.Fatal(e)
	}
	if c, ok := s.resolve("g", "c", "me", []string{"dev"}); !ok || c.AgentImage != "" || len(c.Role.Write) == 0 {
		t.Fatal("legacy permissions")
	}
}

func TestTeamHandoff(t *testing.T) {
	if os.Getenv("JARVIS_DOCKER_TEST") != "1" {
		t.Skip("opt-in Docker integration")
	}
	ctx := context.Background()
	c := Config{Repo: t.TempDir(), State: t.TempDir(), TestImage: "alpine:3.21", AgentImage: "alpine:3.21", Test: []string{"sh", "-ec", "test $(cat feature) = claude"}, Actor: "creator", Role: Policy{Write: []string{"feature"}}, Memory: "shared rule"}
	if _, e := git(ctx, c.Repo, "init"); e != nil {
		t.Fatal(e)
	}
	if _, e := git(ctx, c.Repo, "-c", "user.name=fixture", "-c", "user.email=test@localhost", "commit", "--allow-empty", "-m", "start"); e != nil {
		t.Fatal(e)
	}
	fixture := func(ctx context.Context, dir, name, prompt string) error {
		if !strings.Contains(prompt, c.Memory) {
			t.Fatal("missing memory")
		}
		root := filepath.Dir(dir)
		if name == "codex" {
			if addNote(root, "blocked", "other") == nil {
				t.Fatal("note injection")
			}
			if e := addNote(root, "accepted", "creator"); e != nil {
				t.Fatal(e)
			}
		} else if !strings.Contains(prompt, "accepted") {
			t.Fatal("missing note")
		}
		return isolated(ctx, c, dir, false, func(scratch string) error {
			script := "echo codex > feature"
			if name == "claude" {
				script = "test $(cat feature) = codex && echo claude > feature"
			}
			args := append(dockerArgs(scratch, c.AgentImage, false), "sh", "-ec", script)
			result, e := command(ctx, scratch, "", args...)
			if e != nil {
				return e
			}
			return result.EnsureSuccessful()
		})
	}
	report, e := pipeline(ctx, c, "321", "test", "codex", fixture, func(string) {})
	if e != nil || !strings.Contains(report, "測試通過") {
		t.Fatal(report, e)
	}
	bad := func(ctx context.Context, dir, name, prompt string) error {
		return os.WriteFile(filepath.Join(dir, "blocked"), []byte("bad"), 0600)
	}
	if _, e = pipeline(ctx, c, "322", "test", "codex", bad, func(string) {}); e == nil || !strings.Contains(e.Error(), "越權") {
		t.Fatal(e)
	}
}
