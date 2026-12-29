package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAdminBridge(t *testing.T) {
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	cfg := Settings{Repo: repo, State: t.TempDir(), Guild: "111111111111111111", Channel: "222222222222222222", Role: "333333333333333333", Test: []string{"git", "status"}}
	raw, _ := json.Marshal(map[string]any{"Repo": cfg.Repo, "State": cfg.State, "Guild": cfg.Guild, "Channel": cfg.Channel, "Role": cfg.Role, "Test": cfg.Test})
	file := filepath.Join(t.TempDir(), "config.json")
	if e := os.WriteFile(file, raw, 0600); e != nil {
		t.Fatal(e)
	}
	call := func(req adminRequest) (adminResult, error) {
		data, _ := json.Marshal(req)
		return adminCommand(file, bytes.NewReader(data))
	}
	settings, e := call(adminRequest{Command: "config"})
	if e != nil || !settings.Legacy {
		t.Fatal(settings, e)
	}
	project := settings.Projects[0]
	project.AgentImage = "agent"
	project.TestImage = "test"
	req := adminRequest{Command: "validate", Version: settings.Version, Owner: "444444444444444444", Projects: []Project{project}}
	if _, e = call(req); e != nil {
		t.Fatal(e)
	}
	req.Projects[0].Roles = append(project.Roles, project.Roles[0])
	if _, e = call(req); e == nil {
		t.Fatal("duplicate role accepted")
	}
	scope := projectKey(project.Guild, project.Channel, project.Repo)
	change := adminRequest{Command: "add", Actor: "web/1", Scope: scope, Body: "test rule"}
	if _, e = call(change); e != nil {
		t.Fatal(e)
	}
	change.Scope = "guild/unknown"
	if _, e = call(change); e == nil {
		t.Fatal("invalid guild")
	}
	store, e := openStore(cfg.State)
	if e != nil {
		t.Fatal(e)
	}
	defer store.db.Close()
	if text, e := store.list(scope, false); e != nil || text != "#1 test rule\n" {
		t.Fatal(text, e)
	}
}
