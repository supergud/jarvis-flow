package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type urlRow struct {
	ID                   int
	Name, Slug, Old, New string
	Check                string
}
type urlPreview struct {
	Rows    []urlRow
	Checked int
}

var urlSlug = regexp.MustCompile(`^[\p{L}\p{M}\p{N}_（）-]{1,160}$`)
var errInventory = errors.New("網址盤點不完整、重複或非標準商品網址，已停止。僅支援 HTTPS 根目錄的 ?product=商品代稱。")

func inventory(ctx context.Context, client *http.Client, host string) (urlPreview, error) {
	var out urlPreview
	seen := map[string]bool{}
	last, total := 0, -1
	for page := 1; page <= 5; page++ {
		endpoint := fmt.Sprintf("https://%s/index.php?rest_route=/wc/store/v1/products&per_page=100&orderby=id&order=asc&_fields=id,name,slug,permalink&page=%d", host, page)
		req, e := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
		if e != nil {
			return out, errInventory
		}
		res, e := client.Do(req)
		if e != nil {
			return out, errInventory
		}
		data, e := io.ReadAll(io.LimitReader(res.Body, 2<<20))
		res.Body.Close()
		var products []struct {
			ID                    int
			Name, Slug, Permalink string
		}
		n, err := strconv.Atoi(res.Header.Get("X-WP-Total"))
		if e != nil || err != nil || n < 1 || n > 500 || total != -1 && total != n || res.StatusCode != 200 || json.Unmarshal(data, &products) != nil || len(products) == 0 || len(products) > 100 {
			return out, errInventory
		}
		total = n
		for _, p := range products {
			slug, e := url.PathUnescape(p.Slug)
			u, err := url.Parse(p.Permalink)
			if err != nil || e != nil || !urlSlug.MatchString(slug) || p.ID <= last || seen[strings.ToLower(slug)] || u.Scheme != "https" || u.Host != host || u.User != nil || u.Path != "/" || u.Fragment != "" || !strings.HasPrefix(u.RawQuery, "product=") || strings.Contains(u.RawQuery, "&") || u.Query().Get("product") != slug {
				return out, errInventory
			}
			last = p.ID
			seen[strings.ToLower(slug)] = true
			out.Rows = append(out.Rows, urlRow{ID: p.ID, Name: html.UnescapeString(p.Name), Slug: slug, Old: p.Permalink, New: "https://" + host + "/product/" + url.PathEscape(slug) + "/", Check: "未抽查"})
		}
		if len(out.Rows) == total {
			return out, nil
		}
	}
	return out, errInventory
}

var canonicalTag = regexp.MustCompile(`(?i)<link\s+[^>]*rel=["']canonical["'][^>]*>`)
var hrefTag = regexp.MustCompile(`(?i)href=["']([^"']+)["']`)
var bodyTag = regexp.MustCompile(`(?i)<body\s+[^>]*>`)
var productSchema = regexp.MustCompile(`(?i)"@type"\s*:\s*"Product"`)

func pageMatch(ctx context.Context, c *http.Client, target string, id int) (bool, string) {
	req, e := http.NewRequestWithContext(ctx, "GET", target, nil)
	if e != nil {
		return false, "網址錯誤"
	}
	r, e := c.Do(req)
	if e != nil {
		return false, "讀取失敗"
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return false, fmt.Sprintf("HTTP %d", r.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if e != nil {
		return false, "讀取失敗"
	}
	body := string(bodyTag.Find(b))
	if !regexp.MustCompile(fmt.Sprintf(`\bpostid-%d\b`, id)).MatchString(body) {
		if strings.Contains(body, "home ") {
			return false, "200 但為首頁"
		}
		return false, "200 但商品 ID 未確認"
	}
	tags := canonicalTag.FindAll(b, -1)
	if len(tags) == 1 {
		m := hrefTag.FindSubmatch(tags[0])
		want, _ := url.PathUnescape(target)
		if len(m) == 2 {
			got, _ := url.PathUnescape(html.UnescapeString(string(m[1])))
			if got == want {
				signal := "未偵測到 Product 標記"
				if productSchema.Match(b) {
					signal = "偵測到 Product 標記"
				}
				return true, "商品與 canonical 相符，" + signal
			}
		}
	}
	return false, "canonical 不符或缺少"
}
func (out *urlPreview) sample(ctx context.Context, client *http.Client) {
	for i := range out.Rows {
		if i != 0 && i != len(out.Rows)/2 && i != len(out.Rows)-1 {
			continue
		}
		row := &out.Rows[i]
		_, a := pageMatch(ctx, client, row.Old, row.ID)
		_, b := pageMatch(ctx, client, row.New, row.ID)
		row.Check = "原址 " + a + " / 候選 " + b
		out.Checked++
	}
}
func safeCSV(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s != "" && strings.ContainsAny(string([]rune(s)[0]), "=+-@＝＋－＠") {
		return "'" + s
	}
	return s
}
func (v urlPreview) csv() []byte {
	buf := bytes.NewBufferString("\xef\xbb\xbf")
	w := csv.NewWriter(buf)
	w.UseCRLF = true
	w.Write([]string{"商品 ID", "商品名稱", "原網址", "候選網址", "套用後轉址", "候選 canonical", "上線前抽查"})
	for _, r := range v.Rows {
		old, _ := url.PathUnescape(r.Old)
		next, _ := url.PathUnescape(r.New)
		w.Write([]string{strconv.Itoa(r.ID), safeCSV(r.Name), old, next, "301", next, r.Check})
	}
	w.Flush()
	return buf.Bytes()
}
