package main

import (
	"context"
	"encoding/json"
	"errors"
	"go.laravel.com/process"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

// systemd creates each socket with a different sole client UID (mode 0600).
func serveSocket(worker bool) error {
	if os.Getenv("LISTEN_FDS") != "1" {
		return errors.New("requires one systemd socket")
	}
	f := os.NewFile(3, "listener")
	l, e := net.FileListener(f)
	f.Close()
	if e != nil {
		return e
	}
	defer l.Close()
	// Serialize administration changes and bound concurrent container memory.
	for {
		c, e := l.Accept()
		if e != nil {
			return e
		}
		func() {
			defer c.Close()
			c.SetDeadline(time.Now().Add(20 * time.Second))
			if worker {
				var job sandboxJob
				if json.NewDecoder(io.LimitReader(c, 96<<20)).Decode(&job) != nil {
					return
				}
				c.SetDeadline(time.Now().Add(31 * time.Minute))
				res, e := executeJob(job)
				if e == nil {
					json.NewEncoder(c).Encode(res)
				}
				return
			}
			result, e := adminCommand("config.json", c)
			if e != nil {
				json.NewEncoder(c).Encode(map[string]string{"failure": e.Error()})
				return
			}
			json.NewEncoder(c).Encode(result)
		}()
	}
}

type fileset map[string][]byte
type sandboxJob struct {
	Image, Input         string
	Args                 []string
	Offline, ReturnFiles bool
	Files                fileset
}
type jobResult struct {
	Exit  int
	Files fileset
}

var invalidJob = errors.New("隔離工作資料無效或超過限制")

func (f fileset) check() error {
	size := 0
	for n, data := range f {
		size += len(n) + len(data)
		if !filepath.IsLocal(n) || filepath.ToSlash(filepath.Clean(n)) != n || n == "." || sensitive(filepath.ToSlash(n)) || size > 48<<20 || len(f) > 20000 {
			return invalidJob
		}
	}
	return nil
}
func collectFiles(root string) (fileset, error) {
	files := fileset{}
	var total int64
	e := filepath.Walk(root, func(path string, info os.FileInfo, e error) error {
		if e != nil {
			return invalidJob
		}
		if info.IsDir() {
			return nil
		}
		total += info.Size()
		if !info.Mode().IsRegular() || total > 48<<20 || len(files) >= 20000 {
			return invalidJob
		}
		n, e := filepath.Rel(root, path)
		if e != nil {
			return e
		}
		files[filepath.ToSlash(n)], e = os.ReadFile(path)
		return e
	})
	if e != nil {
		return nil, e
	}
	return files, files.check()
}
func (f fileset) write(root string) error {
	if e := f.check(); e != nil {
		return e
	}
	for n, data := range f {
		path := filepath.Join(root, n)
		if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			return e
		}
		if e := os.WriteFile(path, data, 0600); e != nil {
			return e
		}
	}
	return nil
}
func executeJob(j sandboxJob) (jobResult, error) {
	var out jobResult
	if !allowedImage(j.Image, j.Offline) || len(j.Args) == 0 {
		return out, invalidJob
	}
	dir, e := os.MkdirTemp("", "jf-")
	if e != nil {
		return out, e
	}
	defer os.RemoveAll(dir)
	if e = j.Files.write(dir); e != nil {
		return out, e
	}
	args := append(dockerArgs(dir, j.Image, j.Offline), j.Args...)
	r, e := command(context.Background(), dir, j.Input, args...)
	if e != nil {
		return out, e
	}
	out.Exit = r.ExitCode
	if out.Exit == 0 && j.ReturnFiles {
		out.Files, e = collectFiles(dir)
	}
	return out, e
}
func allowedImage(image string, offline bool) bool {
	return image == "jarvis-agents:phase3" || image == "jarvis-agents:local" || offline && image == "alpine:3.21"
}
func containerRun(ctx context.Context, dir, image string, offline, returnFiles bool, input string, args ...string) (*process.Result, error) {
	socket := os.Getenv("JARVIS_WORKER_SOCKET")
	if socket == "" {
		return command(ctx, dir, input, append(dockerArgs(dir, image, offline), args...)...)
	}
	if !allowedImage(image, offline) {
		return nil, invalidJob
	}
	files, e := collectFiles(dir)
	if e != nil {
		return nil, e
	}
	conn, e := net.DialTimeout("unix", socket, 5*time.Second)
	if e != nil {
		return nil, e
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	conn.SetDeadline(time.Now().Add(32 * time.Minute))
	if e = json.NewEncoder(conn).Encode(sandboxJob{image, input, args, offline, returnFiles, files}); e != nil {
		return nil, e
	}
	var reply jobResult
	if e = json.NewDecoder(io.LimitReader(conn, 96<<20)).Decode(&reply); e != nil {
		return nil, invalidJob
	}
	if returnFiles && reply.Exit == 0 {
		if reply.Files == nil || reply.Files.check() != nil {
			return nil, invalidJob
		}
		// Replace only the disposable snapshot. isolated() validates the diff before importing it.
		for path := range files {
			if e = os.Remove(filepath.Join(dir, path)); e != nil {
				return nil, e
			}
		}
		if e = reply.Files.write(dir); e != nil {
			return nil, e
		}
	}
	return &process.Result{ExitCode: reply.Exit}, nil
}
