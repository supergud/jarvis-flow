package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func siteAdmin(req adminRequest, cfg Settings, out adminResult) (adminResult, error) {
	panel, e := readSites(cfg.State)
	if e != nil {
		return out, e
	}
	out.MCP = panel
	out.Directory, e = readDirectory(cfg.State)
	if e != nil {
		return out, e
	}
	raw, _ := json.Marshal(panel.Projects)
	out.Version = fmt.Sprintf("%x", sha256.Sum256(raw))
	if req.Command == "mcp-list" {
		return out, nil
	}
	if req.Version != out.Version {
		return out, errors.New("MCP 設定已變更，請重新載入")
	}
	host := req.Site.Host
	previous := panel.Projects[host]
	switch req.Command {
	case "mcp-bind":
		if e = panel.bind(cfg, out.Directory, req.Site); e != nil {
			return out, e
		}
	case "mcp-remove":
		if _, ok := panel.Projects[host]; !ok {
			return out, errors.New("找不到網站綁定")
		}
		delete(panel.Projects, host)
	case "mcp-check":
		if panel.Sites[host] == "" || panel.Projects[host].Host != host {
			return out, errors.New("未核准的網站")
		}
		st, err := openStore(cfg.State)
		if err != nil {
			return out, err
		}
		defer st.db.Close()
		if !st.canRead(panel.Projects[host]) {
			return out, errors.New("此網站已停用")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		out.MCP.Report, e = publicReport(ctx, host, siteHTTP())
		if e != nil {
			return out, e
		}
		nativeReport(ctx, host, out.MCP.Report)
		return out, nil
	default:
		return out, errors.New("未知 MCP 操作")
	}
	// Never revive a previous publishing grant after an unbind or channel change.
	if previous.Host != "" && previous != panel.Projects[host] {
		st, err := openStore(cfg.State)
		if err != nil {
			return out, err
		}
		defer st.db.Close()
		if _, err = st.db.Exec("UPDATE controls SET revision=revision+1,policy=json_set(policy,'$.Mode','off','$.Roles',json('[]')) WHERE name=?", host); err != nil {
			return out, err
		}
	}
	return out, saveDirectory(cfg.State, filepath.Join(cfg.State, "mcp-projects.json"), panel.Projects)
}

func siteSummary(parent context.Context, host string) string {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	report, e := publicReport(ctx, host, siteHTTP())
	if e != nil {
		return "公開資料查詢失敗，請稍後再試。"
	}
	text := "**" + host + "** · MCP 公開資料（唯讀）"
	for _, l := range report.Lists {
		text += fmt.Sprintf("\n%s · %d", l.Label, l.Total)
		if len(l.Names) > 0 {
			text += "  " + strings.Join(l.Names[:min(3, len(l.Names))], "、")
		}
	}
	return text
}

type siteProject struct{ Host, Guild, Channel, Role string }
type sitePanel struct {
	Sites    map[string]string
	Projects map[string]siteProject
	Report   *siteReport
}
type siteReport struct {
	Updated, Native string
	Tools           []string
	Lists           []siteList
}
type siteList struct {
	Label string
	Total int
	Names []string
}

var siteDomain = regexp.MustCompile("^[a-z0-9][a-z0-9.-]*[.][a-z]{2,63}$")
var siteTools = []struct{ Key, Label, Route string }{
	{"products", "商品", "/wc/store/v1/products"},
	{"product_categories", "商品分類", "/wc/store/v1/products/categories"},
	{"posts", "文章", "/wp/v2/posts"},
	{"categories", "文章分類", "/wp/v2/categories"},
}

func siteDir() string {
	if v := os.Getenv("JARVIS_MCP_DIR"); v != "" {
		return v
	}
	return "/etc/jarvis-mcp"
}

func readSites(state string) (*sitePanel, error) {
	p := &sitePanel{Sites: map[string]string{}, Projects: map[string]siteProject{}}
	for _, f := range []struct {
		path string
		v    any
	}{{filepath.Join(siteDir(), "sites.json"), &p.Sites}, {filepath.Join(state, "mcp-projects.json"), &p.Projects}} {
		raw, e := os.ReadFile(f.path)
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil || json.Unmarshal(raw, f.v) != nil {
			return nil, errors.New("MCP 設定讀取失敗")
		}
	}
	if p.Sites == nil || p.Projects == nil {
		return nil, errors.New("MCP 設定不可為 null")
	}
	for host := range p.Sites {
		if !siteDomain.MatchString(host) || strings.Contains(host, "..") {
			return nil, errors.New("無效的網站主機名稱")
		}
	}
	return p, nil
}

func (p *sitePanel) bind(s Settings, dir *discordDirectory, b siteProject) error {
	if p.Sites[b.Host] == "" || dir == nil || b.Role == "" || b.Role == b.Guild {
		return errors.New("請選擇已核准的網站、伺服器與身分組")
	}
	if e := dir.validate(Project{Name: b.Host, Guild: b.Guild, Channel: b.Channel, Roles: []Policy{{ID: b.Role}}}); e != nil {
		return e
	}
	for _, pr := range s.Projects {
		if pr.Channel == b.Channel {
			return errors.New("此頻道已綁定 Git 專案")
		}
	}
	for host, row := range p.Projects {
		if host != b.Host && row.Channel == b.Channel {
			return errors.New("此頻道已綁定其他網站")
		}
	}
	p.Projects[b.Host] = b
	return nil
}
func (p *sitePanel) resolve(guild, channel string, roles []string, owner bool) string {
	for k, b := range p.Projects {
		if p.Sites[k] != "" && b.Host == k && b.Guild == guild && b.Channel == channel && (owner || slices.Contains(roles, b.Role)) {
			return k
		}
	}
	return ""
}

func siteHTTP() *http.Client {
	return &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func publicList(ctx context.Context, client *http.Client, host string, idx int) (siteList, error) {
	t := siteTools[idx]
	out := siteList{Label: t.Label, Names: []string{}}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://"+host+"/index.php?rest_route="+t.Route+"&per_page=5&_fields=id,name,title", nil)
	if err != nil {
		return out, err
	}
	r, err := client.Do(req)
	if err != nil {
		return out, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return out, fmt.Errorf("HTTP %d", r.StatusCode)
	}
	var rows []struct {
		Name  string
		Title struct{ Rendered string }
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil || json.Unmarshal(data, &rows) != nil || rows == nil || len(rows) > 5 {
		return out, errors.New("無效的公開清單")
	}
	n, err := strconv.Atoi(r.Header.Get("X-WP-Total"))
	// WooCommerce can omit pagination headers for a single short page.
	if r.Header.Get("X-WP-Total") == "" && len(rows) < 5 {
		n, err = len(rows), nil
	}
	if err != nil || n < len(rows) {
		return out, errors.New("缺少有效的網站總筆數")
	}
	out.Total = n
	for _, row := range rows {
		name := row.Name
		if name == "" {
			name = row.Title.Rendered
		}
		chars := []rune(strings.Join(strings.Fields(html.UnescapeString(name)), " "))
		out.Names = append(out.Names, string(chars[:min(len(chars), 80)]))
	}
	return out, nil
}

var mcpIdentity = &mcp.Implementation{Name: "jarvis-flow", Version: "0.10.0"}

func publicServer(host string, client *http.Client) *mcp.Server {
	server := mcp.NewServer(mcpIdentity, nil)
	for idx, t := range siteTools {
		mcp.AddTool(server, &mcp.Tool{Name: t.Key, Description: t.Label, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, siteList, error) {
			v, e := publicList(ctx, client, host, idx)
			return nil, v, e
		})
	}
	return server
}

func publicReport(ctx context.Context, host string, client *http.Client) (*siteReport, error) {
	return queryReport(ctx, host, client, "")
}

func queryReport(ctx context.Context, host string, client *http.Client, label string) (*siteReport, error) {
	a, b := mcp.NewInMemoryTransports()
	server, err := publicServer(host, client).Connect(ctx, a, nil)
	if err != nil {
		return nil, err
	}
	defer server.Close()
	session, err := mcp.NewClient(mcpIdentity, nil).Connect(ctx, b, nil)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != len(siteTools) {
		return nil, errors.New("唯讀工具清單異常")
	}
	report := &siteReport{Updated: time.Now().UTC().Format(time.RFC3339)}
	for _, t := range siteTools {
		if label != "" && label != t.Label && !(label == "分類" && strings.HasSuffix(t.Label, label)) {
			continue
		}
		result, e := session.CallTool(ctx, &mcp.CallToolParams{Name: t.Key, Arguments: struct{}{}})
		if e != nil || result.IsError {
			return nil, fmt.Errorf("%s 查詢失敗，請檢查網站 REST API", t.Label)
		}
		raw, e := json.Marshal(result.StructuredContent)
		var list siteList
		if e != nil || json.Unmarshal(raw, &list) != nil || list.Label != t.Label {
			return nil, errors.New("無效的 MCP 回應")
		}
		report.Lists = append(report.Lists, list)
	}
	return report, nil
}

// Only the approved site's native endpoint receives its own credential.
// Do not negotiate redirects, invoke remote tools or log server-provided errors.
type wpTransport struct {
	host, auth string
	base       http.RoundTripper
}

func (w wpTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || r.URL.Host != w.host || r.URL.Path != "/index.php" || r.URL.RawQuery != "rest_route=/mcp/mcp-adapter-default-server" || r.Method != "POST" {
		return nil, errors.New("不允許的原生 MCP 請求")
	}
	copy := r.Clone(r.Context())
	copy.Header.Set("Authorization", "Basic "+w.auth)
	return w.base.RoundTrip(copy)
}
func nativeReport(ctx context.Context, host string, report *siteReport) {
	key, e := os.ReadFile(filepath.Join(siteDir(), host+".auth"))
	if e != nil || len(key) == 0 {
		report.Native = "尚未設定應用程式密碼"
		return
	}
	client := siteHTTP()
	client.Transport = wpTransport{host, strings.TrimSpace(string(key)), http.DefaultTransport}
	tr := &mcp.StreamableClientTransport{Endpoint: "https://" + host + "/index.php?rest_route=/mcp/mcp-adapter-default-server", HTTPClient: client, DisableStandaloneSSE: true, MaxRetries: -1}
	session, e := mcp.NewClient(mcpIdentity, nil).Connect(ctx, tr, &mcp.ClientSessionOptions{ProtocolVersion: "2025-06-18"})
	if e != nil {
		report.Native = "初始化失敗，請確認網站授權及端點"
		return
	}
	defer session.Close()
	tools, e := session.ListTools(ctx, nil)
	if e != nil {
		report.Native = "已連線，但無法列出工具"
		return
	}
	report.Native = "已連線，僅列出工具"
	for _, tool := range tools.Tools {
		if len(report.Tools) < 50 && len(tool.Name) <= 128 {
			report.Tools = append(report.Tools, tool.Name)
		}
	}
}
