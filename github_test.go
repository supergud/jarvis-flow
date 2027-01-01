package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicAndPrivateGitHubApp(t *testing.T) {
	state := t.TempDir()
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	keyFile := filepath.Join(state, "app.pem")
	if e = os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), 0600); e != nil {
		t.Fatal(e)
	}
	scoped := false
	api := directoryTransport(func(r *http.Request) (*http.Response, error) {
		body := ""
		auth := r.Header.Get("Authorization")
		if r.Method == "POST" {
			if r.URL.Path != "/app/installations/42/access_tokens" || strings.Count(auth, ".") != 2 {
				t.Fatal("expected signed app authentication")
			}
			var payload struct {
				IDs         []int64 `json:"repository_ids"`
				Permissions map[string]string
			}
			if e := json.NewDecoder(r.Body).Decode(&payload); e != nil || payload.Permissions["contents"] != "read" {
				t.Fatal(e)
			}
			scoped = len(payload.IDs) == 1 && payload.IDs[0] == 11
			body = `{"token":"mock-installation-token"}`
		} else {
			if auth != "Bearer mock-installation-token" {
				t.Fatal("wrong authorization")
			}
			switch r.URL.Path {
			case "/installation/repositories":
				body = `{"repositories":[{"id":11,"private":true,"full_name":"studio/site","default_branch":"main"},{"id":14,"private":false,"full_name":"studio/public"},{"id":15,"private":true,"archived":true,"full_name":"studio/old"}]}`
			case "/repos/studio/public/branches":
				body = `[{"name":"trunk"}]`
			case "/repos/studio/site/branches":
				body = `[{"name":"main"},{"name":"feature/map"}]`
			case "/repos/studio/site":
				body = `{"id":999,"private":true,"full_name":"studio/site"}`
			default:
				t.Fatal("unexpected API path", r.URL.Path)
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	app := githubApp{client: &http.Client{Transport: api}, id: "123", installation: "42", keyFile: keyFile}
	ctx := context.Background()
	if e = app.sync(ctx, state); e != nil {
		t.Fatal(e)
	}
	catalog, e := readGitHub(state)
	if e != nil || len(catalog.Repositories) != 2 {
		t.Fatal(e)
	}
	pub := Project{GitHub: "studio/public", Branch: "trunk"}
	if e = catalog.bind(&pub); e != nil || pub.RepositoryID != 14 || catalog.Repositories[pub.GitHub].Private {
		t.Fatal(pub, e)
	}
	for _, name := range []string{"studio/old", "studio/unlisted"} {
		if catalog.bind(&Project{GitHub: name, Branch: "main"}) == nil {
			t.Fatal(name)
		}
	}
	p := Project{GitHub: "studio/site", Branch: "feature/map"}
	if e = catalog.bind(&p); e != nil || p.RepositoryID != 11 {
		t.Fatal(p, e)
	}
	p.Branch = "missing"
	if catalog.bind(&p) == nil {
		t.Fatal("invalid branch accepted")
	}
	_, e = app.checkout(ctx, Config{GitHub: p.GitHub, RepositoryID: 11}, filepath.Join(state, "task"), "discord/1")
	if e == nil || !scoped || !strings.Contains(e.Error(), "授權已變更") {
		t.Fatal("replacement repository accepted", e)
	}
	data, e := os.ReadFile(githubPath(state))
	if e != nil || strings.Contains(string(data), "mock-installation-token") || strings.Contains(string(data), "PRIVATE KEY") {
		t.Fatal("unsafe snapshot")
	}
}

func TestSelectedBranch(t *testing.T) {
	ctx := context.Background()
	source := t.TempDir()
	for _, args := range [][]string{{"init", "-b", "main"}, {"-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--allow-empty", "-m", "first"}, {"checkout", "-b", "feature/map"}, {"-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--allow-empty", "-m", "feature"}, {"checkout", "main"}} {
		if _, e := git(ctx, source, args...); e != nil {
			t.Fatal(e)
		}
	}
	want, e := git(ctx, source, "rev-parse", "feature/map")
	if e != nil {
		t.Fatal(e)
	}
	tree := filepath.Join(t.TempDir(), "tree")
	got, e := fetchBranch(ctx, source, "fixture", tree, "feature/map", "discord/1")
	if e != nil || got != strings.TrimSpace(want) {
		t.Fatal(got, e)
	}
	current, e := git(ctx, tree, "branch", "--show-current")
	if e != nil || strings.TrimSpace(current) != "discord/1" {
		t.Fatal(current, e)
	}
	if _, e = fetchBranch(ctx, source, "fixture", filepath.Join(t.TempDir(), "missing"), "unknown", "discord/2"); e == nil {
		t.Fatal("unexpected fallback to main")
	}
}
