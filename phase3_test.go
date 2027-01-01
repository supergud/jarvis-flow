package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentCredentials(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CREDENTIALS_DIRECTORY", dir)
	t.Setenv("CODEX_API_KEY", "fallback")
	t.Setenv("ANTHROPIC_API_KEY", "")
	if _, err := agentKey("ANTHROPIC_API_KEY"); err == nil {
		t.Fatal("missing key accepted")
	}
	file := filepath.Join(dir, "CODEX_API_KEY")
	for _, s := range []string{"file-key\n", "bad\nkey", ""} {
		if err := os.WriteFile(file, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
		key, err := agentKey("CODEX_API_KEY")
		if s == "file-key\n" {
			if err != nil || key != "file-key" {
				t.Fatal("credential precedence")
			}
		} else if err == nil {
			t.Fatal("invalid key accepted")
		}
	}
}

// Opt in only on an isolated, disposable GitHub test repository.
func TestGitHubSandboxHandoff(t *testing.T) {
	mode := os.Getenv("JARVIS_HANDOFF_TEST")
	if mode != "fixture" && mode != "live" {
		t.Skip("requires a dedicated GitHub App test project")
	}
	raw, err := os.ReadFile("config.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := loadSettings(raw)
	if err != nil {
		t.Fatal(err)
	}
	var c Config
	for _, p := range s.Projects {
		if p.Name == "jarvis-test" && strings.HasSuffix(p.GitHub, "/jarvis-test") && p.Branch == "main" && len(p.Roles) > 0 {
			c, _ = s.resolve(p.Guild, p.Channel, "smoke", []string{p.Roles[0].ID})
		}
	}
	if c.GitHub == "" || len(c.Role.Write) != 1 || c.Role.Write[0] != "src/**" {
		t.Fatal("expected jarvis-test with src/** only")
	}
	c.State = t.TempDir()
	ctx := context.Background()
	editor := restrictedEdit(c)
	if mode == "fixture" {
		editor = func(ctx context.Context, tree, name, prompt string) error {
			return isolated(ctx, c, tree, false, func(dir string) error {
				script := "mkdir -p src; echo codex > src/handoff.txt"
				if name == "claude" {
					script = "grep -qx codex src/handoff.txt; echo claude >> src/handoff.txt"
				}
				script = "test ! -e .git; test ! -e /var/run/docker.sock; test -z \"$DISCORD_TOKEN$CODEX_API_KEY$ANTHROPIC_API_KEY$GITHUB_APP_PRIVATE_KEY_FILE\"; " + script
				r, e := command(ctx, dir, "", append(dockerArgs(dir, c.AgentImage, true), "sh", "-ec", script)...)
				if e != nil {
					return e
				}
				return r.EnsureSuccessful()
			})
		}
	}
	report, err := pipeline(ctx, c, "123", "Codex: create src/handoff.txt with exactly one line codex. Claude: verify the file contains codex and append a second line claude. Use lowercase and a final newline. Change nothing else.", "codex", editor, func(msg string) { t.Log(msg) })
	t.Log(mode, report)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(report, "測試通過") || strings.Contains(report, "無新增修改") {
		t.Fatal("expected two commits and passing tests")
	}
	patch, err := os.ReadFile(filepath.Join(c.State, "123", "changes.patch"))
	if err != nil || !strings.Contains(string(patch), "+codex\n+claude\n") {
		t.Fatal("missing combined diff")
	}
}
