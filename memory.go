package main

import (
	"database/sql"
	"fmt"
	_ "modernc.org/sqlite"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

type Store struct {
	db    *sql.DB
	mu    sync.Mutex
	flash map[string][]string
}

func openStore(state string) (*Store, error) {
	db, e := sql.Open("sqlite", filepath.Join(state, "jarvis.sqlite"))
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`PRAGMA busy_timeout=5000;
 CREATE TABLE IF NOT EXISTS url_plans(id INTEGER PRIMARY KEY,host TEXT,guild TEXT,parent TEXT,thread TEXT,actor TEXT,revision INTEGER,created INTEGER,state TEXT,snapshot TEXT);
 CREATE TABLE IF NOT EXISTS generation_usage(month TEXT,model TEXT,input INTEGER,output INTEGER,cached INTEGER,nanousd INTEGER);
 CREATE TABLE IF NOT EXISTS controls(name TEXT PRIMARY KEY, revision INTEGER NOT NULL, policy TEXT NOT NULL, credential BLOB);
 CREATE TABLE IF NOT EXISTS allowance(name TEXT, month TEXT, runs INTEGER NOT NULL, cents INTEGER NOT NULL, PRIMARY KEY(name,month));
 CREATE TABLE IF NOT EXISTS proposals(id INTEGER PRIMARY KEY, guild TEXT, parent TEXT, thread TEXT, host TEXT, actor TEXT, product INTEGER, before_text TEXT, after_text TEXT, status TEXT, created INTEGER, updated INTEGER, source TEXT);
 CREATE INDEX IF NOT EXISTS proposal_scope ON proposals(thread,actor,id);
 CREATE TABLE IF NOT EXISTS channel_requests(id INTEGER PRIMARY KEY, actor TEXT, guild TEXT, parent TEXT, name TEXT, expires INTEGER, status TEXT, result TEXT);
 CREATE TABLE IF NOT EXISTS memory(id INTEGER PRIMARY KEY, scope TEXT, body TEXT, deleted INTEGER DEFAULT 0);
 CREATE TABLE IF NOT EXISTS audit(at TEXT DEFAULT CURRENT_TIMESTAMP, actor TEXT, scope TEXT, action TEXT, item INTEGER);`)
	if e != nil {
		db.Close()
		return nil, e
	}
	return &Store{db: db, flash: map[string][]string{}}, nil
}

var secret = regexp.MustCompile("(?i)(bearer[ ]+|sk-[a-z0-9_-]{10,}|gh[pousr]_|github_pat_|-----BEGIN .*PRIVATE KEY|[a-z0-9_-]{20,}\\.[a-z0-9_-]{6,}\\.[a-z0-9_-]{20,}|(password|token|secret|api[_-]?key|密碼)\\s*[:=])")

func safeEntry(v string) bool {
	return strings.TrimSpace(v) != "" && len([]rune(v)) <= 300 && !secret.MatchString(v)
}
func (s *Store) audit(actor, key, action string) error {
	_, e := s.db.Exec("INSERT INTO audit(actor,scope,action) VALUES(?,?,?)", actor, key, action)
	return e
}
func (s *Store) change(key, actor, action, body string, id int64) error {
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	switch action {
	case "add":
		if !safeEntry(body) {
			return fmt.Errorf("內容空白、超過 300 字或疑似含有憑證")
		}
		res, e := tx.Exec("INSERT INTO memory(scope,body) SELECT ?,? WHERE (SELECT COUNT(*) FROM memory WHERE scope=? AND deleted=0)<30", key, body, key)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return fmt.Errorf("已達 30 筆上限")
		}
		id, e = res.LastInsertId()
		if e != nil {
			return e
		}
	case "remove", "restore":
		deleted := action == "remove"
		res, e := tx.Exec("UPDATE memory SET deleted=? WHERE id=? AND scope=? AND deleted<>? AND (? OR (SELECT COUNT(*) FROM memory WHERE scope=? AND deleted=0)<30)", deleted, id, key, deleted, deleted, key)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return fmt.Errorf("找不到可變更的記憶或已達上限")
		}
	default:
		return fmt.Errorf("無效操作")
	}
	if _, e = tx.Exec("INSERT INTO audit(actor,scope,action,item) VALUES(?,?,?,?)", actor, key, action, id); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) list(key string, deleted bool) (string, error) {
	rows, e := s.db.Query("SELECT id,body FROM memory WHERE scope=? AND deleted=? ORDER BY id", key, deleted)
	if e != nil {
		return "", e
	}
	defer rows.Close()
	var out strings.Builder
	for rows.Next() {
		var id int64
		var body string
		if e = rows.Scan(&id, &body); e != nil {
			return "", e
		}
		fmt.Fprintf(&out, "#%d %s\n", id, body)
	}
	return out.String(), rows.Err()
}
func (s *Store) temporary(key, action, text string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch action {
	case "add":
		if !safeEntry(text) || len(s.flash[key]) >= 10 {
			return "", fmt.Errorf("內容無效或已達 10 筆上限")
		}
		s.flash[key] = append(s.flash[key], text)
	case "clear":
		delete(s.flash, key)
	case "list":
	default:
		return "", fmt.Errorf("無效操作")
	}
	return strings.Join(s.flash[key], "\n"), nil
}
func (s *Store) snapshot(keys []string, flash string) (string, error) {
	var out strings.Builder
	for _, key := range keys {
		text, e := s.list(key, false)
		if e != nil {
			return "", e
		}
		if text != "" {
			fmt.Fprintf(&out, "[%s]\n%s", key, text)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out.WriteString(strings.Join(s.flash[flash], "\n"))
	delete(s.flash, flash)
	return out.String(), nil
}
