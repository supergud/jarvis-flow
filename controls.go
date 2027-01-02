package main

import (
	"crypto/aes"
	"crypto/cipher"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const copyKey = "JARVIS_COPY_KEY"

var providers = []string{copyKey, "CODEX_API_KEY", "ANTHROPIC_API_KEY"}
var badControl = errors.New("授權設定無效或已更新，請重新載入並確認參數、憑證與身分組")
var unavailable = errors.New("AI 尚未啟用或無法讀取金鑰")
var overBudget = errors.New("本月 AI 預算或執行次數不足，已停止派工")

type controlPolicy struct {
	DisablePlanner, URLWrites bool
	Mode, Model               string
	Roles                     []string
	Limit, Cost, Runs         int
	Binding                   siteProject
}
type controlInput struct {
	Name, Secret, Username string
	Remove                 bool
	Revision               int
	Policy                 controlPolicy
}
type controlView struct {
	Revision, Spent, Used                        int
	InputTokens, OutputTokens, NanoUSD, Unpriced int64
	Policy                                       controlPolicy
	Stored                                       bool
}

func vault() (cipher.AEAD, error) {
	key, e := os.ReadFile(filepath.Join(siteDir(), "vault.key"))
	if e != nil || len(key) != 32 {
		return nil, errors.New("請先在主機設定 32 位元組的 vault.key")
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, badControl
	}
	return cipher.NewGCMWithRandomNonce(block)
}
func (s *Store) control(name string) (controlView, []byte, error) {
	var v controlView
	var raw string
	var b []byte
	e := s.db.QueryRow("SELECT revision,policy,credential FROM controls WHERE name=?", name).Scan(&v.Revision, &raw, &b)
	if e == sql.ErrNoRows {
		v.Policy.Mode = "read"
		if slices.Contains(providers, name) {
			v.Policy.Mode = "off"
		}
		return v, nil, nil
	}
	if e != nil || json.Unmarshal([]byte(raw), &v.Policy) != nil {
		return v, nil, badControl
	}
	v.Stored = len(b) > 0
	return v, b, nil
}
func unlock(name string, b []byte) (string, error) {
	a, e := vault()
	if e != nil {
		return "", e
	}
	raw, e := a.Open(nil, nil, b, []byte(name))
	if e != nil {
		return "", badControl
	}
	return string(raw), nil
}
func monthUTC() string { return time.Now().UTC().Format("2006-01") }

var modelName = regexp.MustCompile("^[a-zA-Z0-9._:-]{1,96}$")
var wpLogin = regexp.MustCompile("^[a-zA-Z0-9_.@-]{1,60}$")

func (s *Store) saveControl(in controlInput, actor string, panel *sitePanel, dir *discordDirectory) error {
	name, p := in.Name, in.Policy
	v, b, e := s.control(name)
	if e != nil || v.Revision != in.Revision || in.Remove && in.Secret != "" || len(in.Secret) > 1024 || strings.ContainsAny(in.Secret, "\r\n\x00") {
		return badControl
	}
	if in.Remove {
		b = nil
	}
	if slices.Contains(providers, name) {
		if p.Mode != "off" && p.Mode != "on" || p.Limit < 0 || p.Limit > 100000000 || p.Cost < 0 || p.Runs < 0 || p.Runs > 1000000 || p.Mode == "on" && (p.Cost < 1 || p.Cost > p.Limit || p.Runs < 1 || name == copyKey && !modelName.MatchString(p.Model)) {
			return badControl
		}
		if in.Secret != "" && (len(in.Secret) < 12 || strings.ContainsAny(in.Secret, " \t")) {
			return badControl
		}
		if name != copyKey {
			p.Model = ""
		}
		p.Binding = siteProject{}
		p.Roles = nil
	} else {
		binding, ok := panel.Projects[name]
		if !ok || binding.Host != name || panel.Sites[name] == "" || binding != p.Binding || !slices.Contains([]string{"off", "read", "write"}, p.Mode) {
			return badControl
		}
		if p.Mode != "write" || p.DisablePlanner {
			p.URLWrites = false
		}
		p.Limit, p.Cost, p.Runs, p.Model = 0, 0, 0, ""
		for _, id := range p.Roles {
			if dir == nil || id == "" || id == binding.Guild || dir.Guilds[binding.Guild].Roles[id] == "" {
				return badControl
			}
		}
		if in.Secret != "" {
			if !wpLogin.MatchString(in.Username) || len(strings.TrimSpace(in.Secret)) < 12 {
				return badControl
			}
			in.Secret = base64.StdEncoding.EncodeToString([]byte(in.Username + ":" + strings.ReplaceAll(in.Secret, " ", "")))
		}
	}
	if in.Secret != "" {
		a, e := vault()
		if e != nil {
			return e
		}
		b = a.Seal(nil, nil, []byte(in.Secret), []byte(name))
	}
	if p.Mode == "on" || p.Mode == "write" {
		if len(b) == 0 {
			return errors.New("啟用前請先儲存專用憑證")
		}
		if _, e = unlock(name, b); e != nil {
			return e
		}
	}
	raw, _ := json.Marshal(p)
	tx, e := s.db.Begin()
	if e != nil {
		return badControl
	}
	defer tx.Rollback()
	r, e := tx.Exec("INSERT INTO controls(name,revision,policy,credential) VALUES(?,1,?,?) ON CONFLICT(name) DO UPDATE SET revision=revision+1,policy=excluded.policy,credential=excluded.credential WHERE controls.revision=?", name, string(raw), b, in.Revision)
	if e != nil {
		return badControl
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return badControl
	}
	action := "control:" + p.Mode
	if in.Remove {
		action += ":removed"
	} else if in.Secret != "" {
		if v.Stored {
			action += ":rotated"
		} else {
			action += ":created"
		}
	}
	if _, e = tx.Exec("INSERT INTO audit(actor,scope,action) VALUES(?,?,?)", actor, name, action); e != nil {
		return badControl
	}
	return tx.Commit()
}
func controlAdmin(req adminRequest, cfg Settings, out adminResult) (adminResult, error) {
	panel, e := readSites(cfg.State)
	if e != nil {
		return out, e
	}
	out.MCP = panel
	out.Directory, e = readDirectory(cfg.State)
	if e != nil {
		return out, e
	}
	s, e := openStore(cfg.State)
	if e != nil {
		return out, e
	}
	defer s.db.Close()
	switch req.Command {
	case "control-save":
		if e = s.saveControl(req.Control, req.Actor, panel, out.Directory); e != nil {
			return out, e
		}
	case "control-probe":
		if e = s.probe(req.Control.Name); e != nil {
			return out, e
		}
		if e = s.audit(req.Actor, req.Control.Name, "api:probe"); e != nil {
			return out, e
		}
	case "control-list":
	default:
		return out, badControl
	}
	names := slices.Clone(providers)
	for name, b := range panel.Projects {
		if panel.Sites[name] != "" && b.Host == name {
			names = append(names, name)
		}
	}
	out.Controls = map[string]controlView{}
	for _, name := range names {
		v, _, e := s.control(name)
		if e != nil {
			return out, e
		}
		if b, ok := panel.Projects[name]; ok && v.Policy.Binding != b {
			mode := "off"
			if v.Revision == 0 {
				mode = "read"
			}
			v.Policy = controlPolicy{Mode: mode, Binding: b}
		}
		e = s.db.QueryRow("SELECT runs,cents FROM allowance WHERE name=? AND month=?", name, monthUTC()).Scan(&v.Used, &v.Spent)
		if e != nil && e != sql.ErrNoRows {
			return out, badControl
		}
		if name == copyKey {
			e = s.db.QueryRow("SELECT coalesce(sum(input),0),coalesce(sum(output),0),coalesce(sum(nanousd),0),count(*)-count(nanousd) FROM generation_usage WHERE month=?", monthUTC()).Scan(&v.InputTokens, &v.OutputTokens, &v.NanoUSD, &v.Unpriced)
			if e != nil {
				return out, badControl
			}
		}
		out.Controls[name] = v
	}
	return out, nil
}
func (s *Store) canRead(b siteProject) bool {
	v, _, e := s.control(b.Host)
	return e == nil && b.Host != "" && (v.Revision == 0 || v.Policy.Binding == b && (v.Policy.Mode == "read" || v.Policy.Mode == "write"))
}
func (s *Store) publisher(b siteProject, owner bool, roles []string) bool {
	v, _, e := s.control(b.Host)
	if e != nil || v.Policy.Binding != b || v.Policy.Mode != "write" || !v.Stored {
		return false
	}
	return owner || slices.ContainsFunc(v.Policy.Roles, func(role string) bool { return role != b.Guild && slices.Contains(roles, role) })
}
func (s *Store) siteShop(b siteProject) (shop, error) {
	v, key, e := s.control(b.Host)
	site := shop{host: b.Host}
	if e != nil || v.Revision > 0 && (v.Policy.Binding != b || v.Policy.Mode == "off") {
		return site, badControl
	}
	if v.Policy.Mode == "write" {
		site.auth, e = unlock(b.Host, key)
	}
	return site, e
}

func (s *Store) ai(name string, reserve bool) (string, string, error) {
	return s.authorizeAI(name, reserve, &reservation{})
}
func (s *Store) authorizeAI(name string, reserve bool, ticket *reservation) (string, string, error) {
	v, key, e := s.control(name)
	ticket.month, ticket.cost = monthUTC(), v.Policy.Cost
	if e != nil || !slices.Contains(providers, name) || v.Policy.Mode != "on" {
		return "", "", unavailable
	}
	value, e := unlock(name, key)
	if e != nil {
		return "", "", unavailable
	}
	p := v.Policy
	if p.Cost < 1 || p.Cost > p.Limit || p.Runs < 1 {
		return "", "", overBudget
	}
	if !reserve {
		var runs, cents int
		e = s.db.QueryRow("SELECT runs,cents FROM allowance WHERE name=? AND month=?", name, ticket.month).Scan(&runs, &cents)
		if e != nil && e != sql.ErrNoRows || runs >= p.Runs || cents+p.Cost > p.Limit {
			return "", "", overBudget
		}
	}
	if reserve {
		r, e := s.db.Exec(`INSERT INTO allowance(name,month,runs,cents)
SELECT ?,?,1,? WHERE EXISTS(SELECT 1 FROM controls WHERE name=? AND revision=?)
ON CONFLICT(name,month) DO UPDATE SET runs=runs+1,cents=cents+excluded.cents
WHERE runs<? AND cents+excluded.cents<=?`, name, ticket.month, p.Cost, name, v.Revision, p.Runs, p.Limit)
		if e != nil {
			return "", "", overBudget
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return "", "", overBudget
		}
	}
	return value, p.Model, nil
}
