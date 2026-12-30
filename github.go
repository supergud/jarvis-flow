package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type githubApp struct {
	client                    *http.Client
	id, installation, keyFile string
}

func (a githubApp) monitor(ctx context.Context, state string) {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for {
		if err := a.sync(ctx, state); err != nil {
			log.Printf("GitHub 同步失敗：%v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func configuredApp() githubApp {
	return githubApp{client: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, id: os.Getenv("GITHUB_APP_ID"), installation: os.Getenv("GITHUB_INSTALLATION_ID"), keyFile: os.Getenv("GITHUB_APP_PRIVATE_KEY_FILE")}
}

type githubRepo struct {
	ID       int64
	FullName string `json:"full_name"`
	Default  string `json:"default_branch"`
	Private  bool
	Archived bool
	Branches []string
}
type githubCatalog struct {
	Updated      string
	Repositories map[string]githubRepo
}

var repoName = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9_.-]+$`)

func validRepo(name string) bool {
	return repoName.MatchString(name) && !strings.HasSuffix(name, "/.") && !strings.HasSuffix(name, "/..")
}
func (a githubApp) jwt() (string, error) {
	if a.id == "" || a.keyFile == "" {
		return "", errors.New("缺少 GitHub App 設定")
	}
	raw, e := os.ReadFile(a.keyFile)
	if e != nil {
		return "", errors.New("無法讀取 GitHub App 私鑰")
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return "", errors.New("無效的 PEM")
	}
	key, e := x509.ParsePKCS1PrivateKey(block.Bytes)
	if e != nil {
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		var ok bool
		key, ok = parsed.(*rsa.PrivateKey)
		if err != nil || !ok {
			return "", errors.New("需要 RSA 私鑰")
		}
	}
	now := time.Now().Unix()
	payload, _ := json.Marshal(map[string]any{"iat": now - 60, "exp": now + 540, "iss": a.id})
	encode := base64.RawURLEncoding.EncodeToString
	message := encode([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + encode(payload)
	digest := sha256.Sum256([]byte(message))
	signature, e := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if e != nil {
		return "", e
	}
	return message + "." + encode(signature), nil
}
func (a githubApp) request(ctx context.Context, endpoint, token string, body []byte, target any) error {
	method := "GET"
	if body != nil {
		method = "POST"
	}
	req, e := http.NewRequestWithContext(ctx, method, "https://api.github.com/"+endpoint, bytes.NewReader(body))
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	res, e := a.client.Do(req)
	if e != nil {
		return fmt.Errorf("GitHub 連線失敗：%w", e)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("GitHub HTTP %d，請檢查安裝授權及 API 額度", res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(target)
}
func (a githubApp) token(ctx context.Context, repoID int64) (string, error) {
	if id, e := strconv.ParseUint(a.installation, 10, 64); e != nil || id == 0 {
		return "", errors.New("請設定 GITHUB_INSTALLATION_ID")
	}
	jwt, e := a.jwt()
	if e != nil {
		return "", e
	}
	payload := map[string]any{"permissions": map[string]string{"contents": "read"}}
	if repoID > 0 {
		payload["repository_ids"] = []int64{repoID}
	}
	body, _ := json.Marshal(payload)
	var result struct{ Token string }
	if e = a.request(ctx, "app/installations/"+a.installation+"/access_tokens", jwt, body, &result); e != nil {
		return "", e
	}
	if result.Token == "" {
		return "", errors.New("未取得 GitHub 權杖")
	}
	return result.Token, nil
}

func (a githubApp) sync(ctx context.Context, state string) error {
	token, e := a.token(ctx, 0)
	if e != nil {
		return e
	}
	catalog := githubCatalog{Repositories: map[string]githubRepo{}}
	for page := 1; ; page++ {
		var result struct{ Repositories []githubRepo }
		if e = a.request(ctx, fmt.Sprintf("installation/repositories?per_page=100&page=%d", page), token, nil, &result); e != nil {
			return e
		}
		for _, repo := range result.Repositories {
			if !repo.Private || repo.Archived || !validRepo(repo.FullName) || repo.ID <= 0 {
				continue
			}
			for n := 1; ; n++ {
				var branches []struct{ Name string }
				if e = a.request(ctx, fmt.Sprintf("repos/%s/branches?per_page=100&page=%d", repo.FullName, n), token, nil, &branches); e != nil {
					return e
				}
				for _, branch := range branches {
					repo.Branches = append(repo.Branches, branch.Name)
				}
				if len(branches) < 100 {
					break
				}
			}
			catalog.Repositories[repo.FullName] = repo
		}
		if len(result.Repositories) < 100 {
			break
		}
	}
	catalog.Updated = time.Now().UTC().Format(time.RFC3339)
	return saveDirectory(state, githubPath(state), catalog)
}
func githubPath(state string) string { return filepath.Join(state, "github-directory.json") }
func readGitHub(state string) (*githubCatalog, error) {
	data, e := os.ReadFile(githubPath(state))
	if errors.Is(e, os.ErrNotExist) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	var c githubCatalog
	if e = json.Unmarshal(data, &c); e != nil {
		return nil, e
	}
	return &c, nil
}
func (catalog *githubCatalog) bind(p *Project) error {
	if p.GitHub == "" {
		return nil
	}
	if catalog == nil {
		return errors.New("請先同步 GitHub App")
	}
	repo, ok := catalog.Repositories[p.GitHub]
	if !ok || !repo.Private || repo.Archived || repo.ID <= 0 || !slices.Contains(repo.Branches, p.Branch) {
		return errors.New("請重新選擇已授權的私人儲存庫及分支")
	}
	p.RepositoryID = repo.ID
	p.Repo = ""
	return nil
}

// Fetch one exact ref into a task-specific repository. Credentials never enter .git/config or argv.
func (a githubApp) checkout(ctx context.Context, c Config, dir, branch string) (string, error) {
	token, e := a.token(ctx, c.RepositoryID)
	if e != nil {
		return "", e
	}
	var live githubRepo
	if e = a.request(ctx, "repos/"+c.GitHub, token, nil, &live); e != nil {
		return "", e
	}
	if live.ID != c.RepositoryID || !live.Private || live.Archived || !strings.EqualFold(live.FullName, c.GitHub) {
		return "", errors.New("GitHub 儲存庫授權已變更")
	}
	return fetchBranch(ctx, "https://github.com/"+c.GitHub+".git", token, dir, c.Branch, branch)
}
func fetchBranch(ctx context.Context, remote, token, dir, source, branch string) (string, error) {
	if e := os.Mkdir(dir, 0700); e != nil {
		return "", e
	}
	if _, e := git(ctx, dir, "init", "-q"); e != nil {
		return "", e
	}
	if _, e := git(ctx, dir, "check-ref-format", "refs/heads/"+source); e != nil {
		return "", errors.New("無效的分支名稱")
	}
	cmd := exec.CommandContext(ctx, binary("git"), "-c", "credential.helper=", "-c", "http.followRedirects=false", "--config-env=http.https://github.com/.extraheader=JARVIS_GIT_AUTH", "fetch", "--no-tags", "--depth=1", remote, "refs/heads/"+source)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "JARVIS_GIT_AUTH=Authorization: Basic "+base64.StdEncoding.EncodeToString([]byte("x-access-token:"+token)))
	if e := cmd.Run(); e != nil {
		return "", errors.New("無法取得指定 GitHub 分支，請確認分支與授權")
	}
	if _, e := git(ctx, dir, "checkout", "-q", "-b", branch, "FETCH_HEAD"); e != nil {
		return "", e
	}
	head, e := git(ctx, dir, "rev-parse", "HEAD")
	return strings.TrimSpace(head), e
}
