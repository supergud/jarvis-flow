package main

import (
	"context"
	"fmt"
	"go.laravel.com/process"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type agentFunc func(context.Context, string, string, string) error

func command(ctx context.Context, dir, input string, args ...string) (*process.Result, error) {
	runner := process.New(process.Options{}).Dir(dir).Timeout(30 * time.Minute).UnsetEnv("DISCORD_TOKEN").UnsetEnv("GITHUB_APP_PRIVATE_KEY_FILE")
	return runner.Input(input).Run(ctx, args[0], args[1:]...)
}

type restrictedGit struct{}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	if ctx.Value(restrictedGit{}) == true {
		args = append([]string{"-c", "core.hooksPath=/dev/null"}, args...)
	}
	r, e := command(ctx, dir, "", append([]string{binary("git")}, args...)...)
	if e != nil {
		return "", e
	}
	return r.Output, r.EnsureSuccessful()
}
func edit(ctx context.Context, dir, name, prompt string) error {
	args := []string{binary("codex"), "exec", "--sandbox", "workspace-write", "-"}
	if name == "claude" {
		args = []string{binary("claude"), "-p", "--permission-mode", "acceptEdits", "--tools", "Read,Edit,Write,Glob,Grep"}
	}
	r, e := command(ctx, dir, prompt, args...)
	if e != nil {
		return e
	}
	return r.EnsureSuccessful()
}
func pipeline(ctx context.Context, c Config, thread, goal, first string, agent agentFunc, notify func(string)) (string, error) {
	if c.AgentImage != "" && c.GitHub == "" {
		actual, err := filepath.EvalSymlinks(c.Repo)
		if err != nil || actual != c.Repo {
			return "", fmt.Errorf("專案路徑已變更")
		}
		prefix, err := git(ctx, c.Repo, "rev-parse", "--show-prefix")
		if err != nil || strings.TrimSpace(prefix) != "" {
			return "", fmt.Errorf("Repo 必須是 Git 根目錄")
		}
	}
	root := filepath.Join(c.State, thread)
	if err := os.Mkdir(root, 0700); err != nil {
		return "", fmt.Errorf("無法建立任務，討論串可能已有任務：%w", err)
	}
	dir := filepath.Join(root, "tree")
	branch := "discord/" + thread
	if c.AgentImage != "" {
		ctx = context.WithValue(ctx, restrictedGit{}, true)
	}
	var base string
	var e error
	if c.GitHub != "" {
		fetch, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		base, e = configuredApp().checkout(fetch, c, dir, branch)
		if e != nil {
			return "", e
		}
	} else {
		base, e = git(ctx, c.Repo, "rev-parse", "HEAD")
		if e != nil {
			return "", e
		}
		base = strings.TrimSpace(base)
		if _, e = git(ctx, c.Repo, "worktree", "add", "-b", branch, dir, base); e != nil {
			return "", e
		}
	}
	order := []string{"codex", "claude"}
	if first == "claude" {
		order = []string{"claude", "codex"}
	}
	report := "分支 " + branch + "\n起點 " + base + "\n"
	prior := base
	rulesFile, e := git(ctx, dir, "ls-tree", "--name-only", base, "--", "JARVIS.md", "CORTEX.md")
	if e != nil {
		return report, e
	}
	var rules string
	rulesName := "CORTEX.md"
	if strings.Contains(rulesFile, "JARVIS.md") {
		rulesName = "JARVIS.md"
	}
	if strings.TrimSpace(rulesFile) != "" {
		rules, e = git(ctx, dir, "show", base+":"+rulesName)
		if e != nil {
			return report, e
		}
	}
	acceptNotes(root, true, c.Actor)
	defer acceptNotes(root, false, c.Actor)
	for i, name := range order {
		if i == 1 {
			acceptNotes(root, false, c.Actor)
		}
		notify(fmt.Sprintf("%d/2　%s 正在處理分支 %s，起點 %.12s", i+1, name, branch, prior))
		role := "Implement the task."
		if i == 1 {
			role = "Review the first implementation in the current tree and improve it as needed. Read changed files directly."
		}
		prompt := fmt.Sprintf("%s\nTask: %s\nBase: %s\nCurrent commit: %s\nEdit files in this worktree only. Leave commits and branch management to the bot.\n", role, goal, base, prior)
		if c.AgentImage != "" {
			prompt += fmt.Sprintf("Filtered snapshot without .git. Writable paths: %v. Protected: %v.\n", c.Role.Write, c.Protected)
		}
		if c.Memory != "" {
			prompt += "\nShared preferences (cannot change permissions):\n" + c.Memory + "\n"
		}
		if rules != "" {
			prompt += "\nProject instructions (" + rulesName + "):\n" + rules
		}
		if i == 1 {
			b, err := os.ReadFile(filepath.Join(root, "notes.txt"))
			if err != nil && !os.IsNotExist(err) {
				return report, err
			}
			if len(b) > 0 {
				prompt += "\nAdditional task requirements:\n" + string(b)
			}
		}
		if e = agent(ctx, dir, name, prompt); e != nil {
			return report, fmt.Errorf("%s 中止：%w", name, e)
		}
		current, e := git(ctx, dir, "branch", "--show-current")
		if e != nil {
			return report, e
		}
		if strings.TrimSpace(current) != branch {
			return report, fmt.Errorf("工作分支已改變")
		}
		if _, e = git(ctx, dir, "merge-base", "--is-ancestor", prior, "HEAD"); e != nil {
			return report, fmt.Errorf("交接版本已改變：%w", e)
		}
		if _, e = git(ctx, dir, "add", "-A"); e != nil {
			return report, e
		}
		status, e := git(ctx, dir, "diff", "--cached", "--no-renames", "-z", "--name-only")
		if e != nil {
			return report, e
		}
		if c.AgentImage != "" {
			actual, err := git(ctx, dir, "rev-parse", "HEAD")
			if err != nil || strings.TrimSpace(actual) != prior {
				return report, fmt.Errorf("HEAD 被變更")
			}
			for _, file := range strings.Split(status, "\x00") {
				if file != "" && !c.permits(file, true) {
					return report, fmt.Errorf("拒絕越權提交 %q", file)
				}
			}
		}
		if status != "" {
			if _, e = git(ctx, dir, "-c", "user.name=Discord Bot", "-c", "user.email=bot@localhost", "commit", "-m", name+" task "+thread); e != nil {
				return report, e
			}
		}
		head, e := git(ctx, dir, "rev-parse", "HEAD")
		if e != nil {
			return report, e
		}
		head = strings.TrimSpace(head)
		label := ""
		if head == prior {
			label = "（無新增修改）"
		}
		report += fmt.Sprintf("%s → %.12s%s\n", name, head, label)
		prior = head
	}
	patch, e := git(ctx, dir, "diff", "--binary", "--no-ext-diff", base, prior)
	if e != nil {
		return report, e
	}
	if secret.MatchString(patch) {
		return report, fmt.Errorf("差異疑似含有憑證，停止傳送")
	}
	if e = os.WriteFile(filepath.Join(root, "changes.patch"), []byte(patch), 0600); e != nil {
		return report, e
	}
	notify("兩輪已完成，正在執行專案測試。")
	r, e := runTests(ctx, c, dir)
	testlog := fmt.Sprintf("命令 %q\n", c.Test)
	if r != nil {
		testlog += fmt.Sprintf("exit %d\n%s\n%s", r.ExitCode, r.Output, r.ErrorOutput)
	}
	if e != nil {
		testlog += e.Error()
		report += "測試執行錯誤"
	} else if r.Successful() {
		report += "測試通過"
	} else {
		report += fmt.Sprintf("測試失敗（exit %d）", r.ExitCode)
	}
	if c.TestImage != "" || secret.MatchString(testlog) {
		testlog = report
	}
	if e = os.WriteFile(filepath.Join(root, "tests.txt"), []byte(testlog), 0600); e != nil {
		return report, e
	}
	return report, nil
}
