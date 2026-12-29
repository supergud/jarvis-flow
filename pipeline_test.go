package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHandoff(t *testing.T) {
	for _, first := range []string{"codex", "claude"} {
		t.Run(first, func(t *testing.T) {
			ctx := context.Background()
			c := Config{Repo: t.TempDir(), State: t.TempDir(), Test: []string{binary("git"), "diff", "--exit-code"}}
			for _, args := range [][]string{{"init"}, {"-c", "user.name=test", "-c", "user.email=test@localhost", "commit", "--allow-empty", "-m", "start"}} {
				if _, e := git(ctx, c.Repo, args...); e != nil {
					t.Fatal(e)
				}
			}
			calls := 0
			fixture := func(ctx context.Context, dir, name, prompt string) error {
				path := filepath.Join(dir, "feature.txt")
				calls++
				if calls == 1 {
					if name != first {
						return fmt.Errorf("wrong order")
					}
					return os.WriteFile(path, []byte(name), 0600)
				}
				previous, e := os.ReadFile(path)
				if e != nil || string(previous) != first || name == first {
					return fmt.Errorf("handoff failed")
				}
				head, e := git(ctx, dir, "rev-parse", "HEAD")
				if e != nil || !strings.Contains(prompt, strings.TrimSpace(head)) {
					return fmt.Errorf("missing handoff commit")
				}
				return os.WriteFile(path, []byte(first+" and "+name+"\n"), 0600)
			}
			summary, e := pipeline(ctx, c, "123", "goal", first, fixture, func(string) {})
			if e != nil || !strings.Contains(summary, "測試通過") {
				t.Fatalf("%s %v", summary, e)
			}
			patch, e := os.ReadFile(filepath.Join(c.State, "123", "changes.patch"))
			if e != nil || !strings.Contains(string(patch), " and ") {
				t.Fatal("missing combined patch")
			}
			if _, e = pipeline(ctx, c, "123", "duplicate", first, fixture, func(string) {}); e == nil || calls != 2 {
				t.Fatal("duplicate task")
			}
			if _, e = os.Stat(filepath.Join(c.Repo, "feature.txt")); !os.IsNotExist(e) {
				t.Fatal("primary checkout changed")
			}
		})
	}
}
