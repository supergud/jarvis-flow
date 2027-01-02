package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"go.laravel.com/process"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func digest(file string) ([32]byte, error) {
	var sum [32]byte
	f, e := os.Open(file)
	if e != nil {
		return sum, e
	}
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	copy(sum[:], h.Sum(nil))
	return sum, e
}
func copyRegular(from, to string) error {
	info, e := os.Lstat(from)
	if e != nil {
		return e
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("不支援連結或特殊檔案")
	}
	if e = os.MkdirAll(filepath.Dir(to), 0700); e != nil {
		return e
	}
	src, e := os.Open(from)
	if e != nil {
		return e
	}
	defer src.Close()
	dest, e := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if e != nil {
		return e
	}
	_, e = io.Copy(dest, src)
	closed := dest.Close()
	if e != nil {
		return e
	}
	return closed
}

// The agent receives a filtered copy without the worktree's Git metadata.
// Validate the whole result before copying any change back.
func isolated(ctx context.Context, c Config, tree string, testing bool, run func(string) error) error {
	dir, e := os.MkdirTemp(filepath.Dir(tree), "sandbox-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	files, e := git(ctx, tree, "ls-files", "-z")
	if e != nil {
		return e
	}
	before := map[string][32]byte{}
	for _, name := range strings.Split(files, "\x00") {
		if name == "" || sensitive(name) || (!testing && !c.permits(name, false)) {
			continue
		}
		src := filepath.Join(tree, name)
		info, e := os.Lstat(src)
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if e = copyRegular(src, filepath.Join(dir, name)); e != nil {
			return e
		}
		if !testing {
			before[name], e = digest(src)
			if e != nil {
				return e
			}
		}
	}
	if e = run(dir); e != nil || testing {
		return e
	}
	var changed []string
	e = filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, file)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("拒絕連結或特殊檔案")
		}
		sum, err := digest(file)
		if err != nil {
			return err
		}
		prior, ok := before[name]
		delete(before, name)
		if ok && prior == sum {
			return nil
		}
		if !c.permits(name, true) {
			return fmt.Errorf("拒絕未授權修改 %q", name)
		}
		if !ok {
			// Reject attempts to replace an excluded file or traverse a symlink.
			for part := rel; part != "."; part = filepath.Dir(part) {
				st, err := os.Lstat(filepath.Join(tree, part))
				if os.IsNotExist(err) {
					continue
				}
				if err != nil || part == rel || !st.IsDir() {
					return fmt.Errorf("目標路徑衝突 %q", name)
				}
			}
		}
		changed = append(changed, name)
		return nil
	})
	if e != nil {
		return e
	}
	for name := range before {
		if !c.permits(name, true) {
			return fmt.Errorf("拒絕未授權刪除 %q", name)
		}
	}
	for _, name := range changed {
		if e = copyRegular(filepath.Join(dir, name), filepath.Join(tree, name)); e != nil {
			return e
		}
	}
	for name := range before {
		if e = os.Remove(filepath.Join(tree, name)); e != nil {
			return e
		}
	}
	return nil
}
func dockerArgs(dir, image string, testing bool) []string {
	args := []string{binary("docker"), "run", "--pull=never", "--rm", "-i", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--pids-limit=256", "--memory=2g", "--mount", "type=bind,source=" + dir + ",target=/workspace", "-w", "/workspace", "-e", "HOME=/home/agent", "--tmpfs", "/home/agent:rw,exec,nosuid,nodev,size=128m"}
	args = append(args, "--read-only", "--tmpfs", "/tmp:rw,nosuid,nodev,size=256m")
	if testing {
		args = append(args, "--network=none")
	}
	return append(args, image)
}

// systemd credentials live only in the service mount namespace. Keep environment
// support for local installations. Never pass secrets as Docker arguments.
func agentKey(name string) (string, error) {
	key := os.Getenv(name)
	if dir := os.Getenv("CREDENTIALS_DIRECTORY"); dir != "" {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err == nil {
			key = strings.TrimSpace(string(b))
		} else if !os.IsNotExist(err) {
			return "", fmt.Errorf("無法讀取 %s", name)
		}
	}
	if key == "" || strings.ContainsAny(key, "\r\n") {
		return "", fmt.Errorf("缺少或無效的 %s", name)
	}
	return key, nil
}

func restrictedEdit(c Config, stores ...*Store) agentFunc {
	return func(ctx context.Context, tree, name, prompt string) error {
		return isolated(ctx, c, tree, false, func(dir string) error {
			args := []string{}
			key := "CODEX_API_KEY"
			cli := []string{"codex", "exec", "--ephemeral", "--skip-git-repo-check", "--sandbox", "workspace-write", "-"}
			if name == "claude" {
				key = "ANTHROPIC_API_KEY"
				cli = []string{"claude", "-p", "--permission-mode", "acceptEdits", "--tools", "Read,Edit,Write,Glob,Grep"}
			}
			var value string
			var err error
			if len(stores) > 0 {
				value, _, err = stores[0].ai(key, true)
			} else {
				value, err = agentKey(key)
			}
			if err != nil {
				return err
			}
			// The shell consumes one line. The CLI receives only the remaining prompt.
			args = append(args, "sh", "-ec", `IFS= read -r `+key+`; export `+key+`; exec "$@"`, "jarvis")
			r, e := containerRun(ctx, dir, c.AgentImage, false, true, value+"\n"+prompt, append(args, cli...)...)
			if e != nil {
				return fmt.Errorf("%s 容器執行失敗", name)
			}
			if !r.Successful() {
				return fmt.Errorf("%s 容器退出碼 %d", name, r.ExitCode)
			}
			return nil
		})
	}
}
func runTests(ctx context.Context, c Config, tree string) (r *process.Result, err error) {
	if c.TestImage == "" {
		return command(ctx, tree, "", c.Test...)
	}
	err = isolated(ctx, c, tree, true, func(dir string) error {
		var e error
		r, e = containerRun(ctx, dir, c.TestImage, true, false, "", c.Test...)
		return e
	})
	return
}
