package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Local, one-shot management commands. The web process needs no bot token or Docker socket.
type adminRequest struct {
	Control                              controlInput
	Site                                 siteProject
	Guild, Parent, Name                  string
	Owner                                string
	Command, Actor, Scope, Body, Version string
	ID                                   int64
	Projects                             []Project
}
type memoryRow struct {
	ID          int64
	Scope, Body string
	Deleted     bool
}
type eventRow struct {
	At, Actor, Scope, Action string
}
type adminResult struct {
	Controls              map[string]controlView `json:",omitempty"`
	MCP                   *sitePanel             `json:",omitempty"`
	Channel               string                 `json:",omitempty"`
	GitHub                *githubCatalog         `json:",omitempty"`
	Directory             *discordDirectory      `json:",omitempty"`
	Projects              []Project
	Legacy                bool
	Version, Owner, State string
	Roots                 []string
	Scopes                map[string]string
	Entries               []memoryRow
	Events                []eventRow
}

func projectKey(guild, channel, repo string, remote ...int64) string {
	if len(remote) > 0 && remote[0] > 0 {
		repo = fmt.Sprintf("github:%d", remote[0])
	}
	return fmt.Sprintf("project/%s/%s/%x", guild, channel, sha256.Sum256([]byte(repo)))
}

func adminCommand(file string, input io.Reader) (adminResult, error) {
	var req adminRequest
	var out adminResult
	if e := json.NewDecoder(io.LimitReader(input, 2<<20)).Decode(&req); e != nil {
		return out, e
	}
	raw, e := os.ReadFile(file)
	if e != nil {
		return out, e
	}
	cfg, e := loadSettings(raw)
	if e != nil {
		return out, e
	}
	out.Version = fmt.Sprintf("%x", sha256.Sum256(raw))
	out.Legacy = cfg.legacy
	out.Roots = cfg.Roots
	out.Owner = cfg.Owner
	out.State = cfg.State
	out.Projects = cfg.Projects
	if strings.HasPrefix(req.Command, "control-") {
		return controlAdmin(req, cfg, out)
	}
	if strings.HasPrefix(req.Command, "mcp-") {
		return siteAdmin(req, cfg, out)
	}
	out.Scopes = map[string]string{"global": "全域"}
	for _, p := range cfg.Projects {
		out.Scopes["guild/"+p.Guild] = "伺服器 " + p.Guild
		out.Scopes[projectKey(p.Guild, p.Channel, p.Repo, p.RepositoryID)] = p.Name + " · " + p.Channel
	}
	commit := req.Command == "save-projects"
	if commit {
		if cfg.legacy {
			return out, fmt.Errorf("請先遷移本機信任設定")
		}
		req.Command = "validate"
	}
	if req.Command == "config" || req.Command == "validate" {
		out.GitHub, e = readGitHub(cfg.State)
		if e != nil {
			return out, e
		}
		out.Directory, e = readDirectory(cfg.State)
		if e != nil {
			return out, e
		}
	}
	if req.Command == "config" {
		return out, nil
	}
	if req.Command == "validate" {
		panel, err := readSites(cfg.State)
		if err != nil {
			return out, err
		}
		for _, pr := range req.Projects {
			for _, b := range panel.Projects {
				if pr.Channel == b.Channel {
					return out, fmt.Errorf("此頻道已綁定 MCP 網站")
				}
			}
		}
		if len(req.Projects) == 0 {
			return out, fmt.Errorf("請保留至少一個專案")
		}
		if out.Version != req.Version {
			return out, fmt.Errorf("設定已由其他人更新，請重新整理")
		}
		if cfg.legacy {
			cfg = Settings{Owner: req.Owner, State: cfg.State, Roots: cfg.Roots}
		}
		snowflake := regexp.MustCompile("^[1-9][0-9]{16,19}$")
		if !snowflake.MatchString(cfg.Owner) {
			return out, fmt.Errorf("請輸入有效的 Discord Owner ID")
		}
		for i := range req.Projects {
			p := &req.Projects[i]
			if e = out.GitHub.bind(p); e != nil {
				return out, e
			}
			if e = out.Directory.validate(*p); e != nil {
				return out, e
			}
			if !snowflake.MatchString(p.Guild) || !snowflake.MatchString(p.Channel) || len(p.Test) == 0 || strings.TrimSpace(p.Test[0]) == "" {
				return out, fmt.Errorf("請檢查伺服器、頻道 ID 與測試指令")
			}
			seen := map[string]bool{}
			for _, r := range p.Roles {
				if !snowflake.MatchString(r.ID) || seen[r.ID] {
					return out, fmt.Errorf("角色 ID 格式錯誤或重複")
				}
				seen[r.ID] = true
			}
		}
		cfg.Projects = req.Projects
		data, e := json.Marshal(cfg)
		if e != nil {
			return out, e
		}
		checked, e := loadSettings(data)
		if e != nil {
			return out, e
		}
		for _, p := range checked.Projects {
			if p.GitHub != "" {
				continue
			}
			if _, e = os.Stat(p.Repo + string(os.PathSeparator) + ".git"); e != nil {
				return out, fmt.Errorf("%s 必須指向 Git 專案根目錄", p.Name)
			}
		}
		out.Owner = cfg.Owner
		out.Projects = cfg.Projects
		if commit {
			for _, pr := range checked.Projects {
				if !allowedImage(pr.AgentImage, false) || !allowedImage(pr.TestImage, true) {
					return out, invalidJob
				}
			}
			if e = saveDirectory(filepath.Dir(file), file, cfg); e != nil {
				return out, e
			}
		}
		return out, nil
	}
	store, e := openStore(cfg.State)
	if e != nil {
		return out, e
	}
	defer store.db.Close()
	switch req.Command {
	case "create-channel":
		out.Channel, e = store.requestChannel(cfg.State, req)
		if e != nil {
			return out, e
		}
		out.Directory, e = readDirectory(cfg.State)
		return out, e
	case "events":
		rows, e := store.db.Query("SELECT at,actor,scope,action FROM audit ORDER BY rowid DESC LIMIT 150")
		if e != nil {
			return out, e
		}
		defer rows.Close()
		for rows.Next() {
			var row eventRow
			if e = rows.Scan(&row.At, &row.Actor, &row.Scope, &row.Action); e != nil {
				return out, e
			}
			out.Events = append(out.Events, row)
		}
		return out, rows.Err()
	case "memories":
		rows, e := store.db.Query("SELECT id,scope,body,deleted FROM memory ORDER BY id DESC")
		if e != nil {
			return out, e
		}
		defer rows.Close()
		for rows.Next() {
			var row memoryRow
			if e = rows.Scan(&row.ID, &row.Scope, &row.Body, &row.Deleted); e != nil {
				return out, e
			}
			out.Entries = append(out.Entries, row)
		}
		return out, rows.Err()
	case "add", "remove", "restore":
		if !strings.HasPrefix(req.Actor, "web/") {
			return out, fmt.Errorf("管理員身分無效")
		}
		if _, ok := out.Scopes[req.Scope]; !ok {
			prefix, thread, found := strings.Cut(req.Scope, "/thread/")
			if !found || !identifier.MatchString(thread) || !strings.HasPrefix(prefix, "project/") || out.Scopes[prefix] == "" {
				return out, fmt.Errorf("未知的記憶範圍")
			}
		}
		return out, store.change(req.Scope, req.Actor, req.Command, req.Body, req.ID)
	default:
		return out, fmt.Errorf("未知操作")
	}
}
