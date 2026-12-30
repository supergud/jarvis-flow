package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type Policy struct {
	ID           string
	Read, Write  []string
	ManageMemory bool
}
type Project struct {
	GitHub, Branch                                    string
	RepositoryID                                      int64
	Name, Guild, Channel, Repo, AgentImage, TestImage string
	Test, Protected                                   []string
	Roles                                             []Policy
}
type Settings struct {
	Owner, State               string
	Roots                      []string
	Projects                   []Project
	Repo, Guild, Channel, Role string // v0.1
	Test                       []string
	legacy                     bool
}
type Config struct {
	GitHub, Branch                     string
	RepositoryID                       int64
	Repo, State, AgentImage, TestImage string
	Test, Protected                    []string
	Role                               Policy
	Memory                             string
	Actor                              string
}

var identifier = regexp.MustCompile("^[A-Za-z0-9_-]{1,64}$")

func inside(base, child string) bool {
	rel, e := filepath.Rel(base, child)
	return e == nil && filepath.IsLocal(rel)
}
func validRule(s string) bool {
	if s == "**" {
		return true
	}
	name := strings.TrimSuffix(s, "/**")
	return name != "." && name != "" && path.Clean(name) == name && !strings.HasPrefix(name, "/") && !strings.ContainsAny(name, "*?[]\\:") && !strings.HasPrefix(name, "../") && name != ".."
}
func matches(rules []string, name string) bool {
	for _, r := range rules {
		if r == "**" || r == name || strings.HasSuffix(r, "/**") && strings.HasPrefix(name, strings.TrimSuffix(r, "**")) {
			return true
		}
	}
	return false
}
func sensitive(name string) bool {
	for _, part := range strings.Split(strings.ToLower(name), "/") {
		if strings.HasPrefix(part, ".env") || strings.HasPrefix(part, ".git") || strings.HasSuffix(part, ".pem") || strings.HasSuffix(part, ".key") {
			return true
		}
		switch part {
		case ".ssh", ".aws", ".npmrc", ".claude", ".codex", "auth.json", "credentials.json", "id_rsa", "id_ed25519":
			return true
		}
	}
	return false
}
func (c Config) permits(name string, write bool) bool {
	if !validRule(name) || strings.Contains(name, "*") || sensitive(name) {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if strings.TrimRight(part, ". ") != part || strings.Contains(part, "~") {
			return false
		}
	}
	if matches(c.Protected, strings.ToLower(name)) {
		return false
	}
	if write {
		switch strings.ToLower(path.Base(name)) {
		case "jarvis.md", "cortex.md", "agents.md", "claude.md":
			return false
		}
		return matches(c.Role.Write, name)
	}
	return matches(c.Role.Read, name) || matches(c.Role.Write, name)
}
func loadSettings(data []byte) (Settings, error) {
	var s Settings
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if e := dec.Decode(&s); e != nil {
		return s, e
	}
	if !filepath.IsAbs(s.State) {
		return s, fmt.Errorf("State 必須是絕對路徑")
	}
	if !json.Valid(data) {
		return s, fmt.Errorf("無效的設定檔")
	}
	if s.Projects == nil {
		if len(s.Roots) > 0 {
			return s, fmt.Errorf("缺少專案，拒絕降級成舊模式")
		}
		if s.Role == "" || s.Repo == "" {
			return s, fmt.Errorf("缺少 Projects")
		}
		s.legacy = true
		s.Roots = []string{s.Repo}
		s.Projects = []Project{{Name: "legacy", Guild: s.Guild, Channel: s.Channel, Repo: s.Repo, Test: s.Test, Roles: []Policy{{ID: s.Role, Write: []string{"**"}, ManageMemory: true}}}}
	} else if s.Owner == "" || s.Roots == nil {
		return s, fmt.Errorf("需要 Owner 和 Roots，僅使用 GitHub 時 Roots 可設為 []")
	} else if s.Repo != "" || s.Guild != "" || s.Channel != "" || s.Role != "" || len(s.Test) > 0 {
		return s, fmt.Errorf("不可混用新舊設定")
	}
	if e := os.MkdirAll(s.State, 0700); e != nil {
		return s, e
	}
	state, e := filepath.EvalSymlinks(s.State)
	if e != nil {
		return s, e
	}
	s.State = state
	for i, r := range s.Roots {
		if !filepath.IsAbs(r) {
			return s, fmt.Errorf("Roots 必須是絕對路徑")
		}
		s.Roots[i], e = filepath.EvalSymlinks(r)
		if e != nil {
			return s, e
		}
	}
	seen := map[string]bool{}
	for i := range s.Projects {
		p := &s.Projects[i]
		if !identifier.MatchString(p.Name) || !identifier.MatchString(p.Guild) || !identifier.MatchString(p.Channel) || seen[p.Channel] || len(p.Test) == 0 || len(p.Roles) == 0 {
			return s, fmt.Errorf("無效或重複的專案設定 %q", p.Name)
		}
		seen[p.Channel] = true
		if p.GitHub != "" {
			if !validRepo(p.GitHub) || p.RepositoryID <= 0 || p.Branch == "" || p.Repo != "" || s.legacy {
				return s, fmt.Errorf("GitHub 綁定不完整")
			}
		} else {
			if !filepath.IsAbs(p.Repo) || p.Branch != "" || p.RepositoryID != 0 {
				return s, fmt.Errorf("請確認本機專案設定")
			}
			p.Repo, e = filepath.EvalSymlinks(p.Repo)
			if e != nil {
				return s, e
			}
			if inside(p.Repo, state) || inside(state, p.Repo) || !slices.ContainsFunc(s.Roots, func(r string) bool { return inside(r, p.Repo) }) {
				return s, fmt.Errorf("專案超出 Roots 或與 State 重疊")
			}
		}
		if !s.legacy && (p.AgentImage == "" || p.TestImage == "" || strings.HasPrefix(p.AgentImage, "-") || strings.HasPrefix(p.TestImage, "-")) {
			return s, fmt.Errorf("請設定容器映像")
		}
		for j, v := range p.Protected {
			if !validRule(v) {
				return s, fmt.Errorf("無效保護路徑")
			}
			p.Protected[j] = strings.ToLower(v)
		}
		for _, role := range p.Roles {
			if role.ID == "" || role.ID == p.Guild {
				return s, fmt.Errorf("不可授權 everyone")
			}
			for _, v := range slices.Concat(role.Read, role.Write) {
				if !validRule(v) {
					return s, fmt.Errorf("無效授權路徑 %q", v)
				}
			}
		}
	}
	return s, nil
}
func (s Settings) resolve(guild, channel, user string, roles []string) (Config, bool) {
	for _, p := range s.Projects {
		if p.Guild != guild || p.Channel != channel {
			continue
		}
		for _, role := range p.Roles {
			if !slices.Contains(roles, role.ID) {
				continue
			}
			state := filepath.Join(s.State, guild, p.Name, channel)
			if s.legacy {
				state = s.State
			}
			return Config{GitHub: p.GitHub, Branch: p.Branch, RepositoryID: p.RepositoryID, Repo: p.Repo, State: state, Test: p.Test, AgentImage: p.AgentImage, TestImage: p.TestImage, Protected: p.Protected, Role: role, Actor: user}, true
		}
	}
	return Config{}, false
}
