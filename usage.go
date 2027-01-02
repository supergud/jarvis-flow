package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
)

type reservation struct {
	month string
	cost  int
}
type tokenUsage struct {
	Input   int64 `json:"prompt_tokens"`
	Output  int64 `json:"completion_tokens"`
	Details struct {
		Cached int64 `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}

func (s *Store) recordUsage(ticket reservation, model string, u tokenUsage) error {
	if u.Input < 0 || u.Output < 0 || u.Details.Cached < 0 || u.Details.Cached > u.Input {
		return badControl
	}
	var nano any
	if model == "gpt-4.1-mini" || model == "gpt-4.1-mini-2025-04-14" {
		nano = (u.Input-u.Details.Cached)*400 + u.Details.Cached*100 + u.Output*1600
	}
	_, e := s.db.Exec("INSERT INTO generation_usage(month,model,input,output,cached,nanousd) VALUES(?,?,?,?,?,?)", ticket.month, model, u.Input, u.Output, u.Details.Cached, nano)
	return e
}

func (s *Store) rejected(ticket reservation, r *http.Response) error {
	var response struct{ Error struct{ Type, Code string } }
	json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&response)
	message := "AI 請求被拒絕，請檢查模型、金鑰和使用權限。"
	switch r.StatusCode {
	case 429:
		if response.Error.Type == "insufficient_quota" || response.Error.Code == "credit_balance_exhausted" {
			message = "OpenAI API 額度不足，請確認組織餘額。"
		} else {
			message = "OpenAI 暫時限流，請稍後再試。"
		}
	case 400, 401, 403, 404, 422:
	default:
		return errors.New("AI 回應異常，費用未確認，保留本次預扣。")
	}
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	result, e := tx.Exec("UPDATE allowance SET runs=runs-1,cents=cents-? WHERE name=? AND month=? AND runs>0 AND cents>=?", ticket.cost, copyKey, ticket.month, ticket.cost)
	if e != nil {
		return e
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return errors.New(message + "預扣需人工核對。")
	}
	if _, e = tx.Exec("INSERT INTO audit(actor,scope,action) VALUES('bot',?,?)", copyKey, fmt.Sprintf("refund:%d:%d", r.StatusCode, ticket.cost)); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	return errors.New(message + "已退回本次預扣與次數。")
}

func (s *Store) warning(names ...string) string {
	for _, name := range names {
		v, _, err := s.control(name)
		if err != nil || v.Policy.Mode != "on" {
			continue
		}
		var used, cents int
		if s.db.QueryRow("SELECT runs,cents FROM allowance WHERE name=? AND month=?", name, monthUTC()).Scan(&used, &cents) == nil && (used*5 >= v.Policy.Runs*4 || cents*5 >= v.Policy.Limit*4) {
			return "\n⚠ " + name + " 本月預算或次數已達 80%，請檢查授權中心。"
		}
	}
	return ""
}

// Never echo upstream error bodies or follow redirects with credentials.
func (s *Store) probe(name string) error {
	if !slices.Contains(providers, name) {
		return badControl
	}
	v, b, e := s.control(name)
	if e != nil || !v.Stored {
		return unavailable
	}
	key, e := unlock(name, b)
	if e != nil {
		return unavailable
	}
	url := "https://api.openai.com/v1/models"
	if name == copyKey {
		if !modelName.MatchString(v.Policy.Model) {
			return badControl
		}
		url += "/" + v.Policy.Model
	}
	if name == "ANTHROPIC_API_KEY" {
		url = "https://api.anthropic.com/v1/models?limit=1"
	}
	req, e := http.NewRequestWithContext(context.Background(), "GET", url, nil)
	if e != nil {
		return badControl
	}
	if name == "ANTHROPIC_API_KEY" {
		req.Header.Set("x-api-key", key)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	res, e := siteHTTP().Do(req)
	if e != nil {
		return errors.New("無法連線至 API 服務")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("模型查詢失敗（HTTP %d），請確認金鑰與模型權限。", res.StatusCode)
	}
	return nil
}
