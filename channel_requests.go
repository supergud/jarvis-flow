package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	d "github.com/bwmarrin/discordgo"
)

type channelAPI interface {
	GuildChannels(string, ...d.RequestOption) ([]*d.Channel, error)
	GuildChannelCreateComplex(string, d.GuildChannelCreateData, ...d.RequestOption) (*d.Channel, error)
}

var channelName = regexp.MustCompile(`^[\p{Ll}\p{Lo}\p{N}_-]{1,80}$`)

func validateChannel(state string, r adminRequest) (*discordDirectory, error) {
	directory, e := readDirectory(state)
	if e != nil || directory == nil {
		return nil, errors.New("請先同步 Discord")
	}
	guild, ok := directory.Guilds[r.Guild]
	if !ok || !strings.HasPrefix(r.Actor, "web/") || !channelName.MatchString(r.Name) {
		return nil, errors.New("請確認伺服器與頻道名稱")
	}
	if r.Parent != "" && guild.Categories[r.Parent] == "" {
		return nil, errors.New("無效的頻道分類")
	}
	return directory, nil
}
func (s *Store) requestChannel(state string, r adminRequest) (string, error) {
	if _, e := validateChannel(state, r); e != nil {
		return "", e
	}
	result, e := s.db.Exec("INSERT INTO channel_requests(actor,guild,parent,name,expires,status) VALUES(?,?,?,?,?,'pending')", r.Actor, r.Guild, r.Parent, r.Name, time.Now().Add(6*time.Second).Unix())
	if e != nil {
		return "", e
	}
	id, e := result.LastInsertId()
	if e != nil {
		return "", e
	}
	deadline := time.Now().Add(14 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
		var status, value string
		if e = s.db.QueryRow("SELECT status,coalesce(result,'') FROM channel_requests WHERE id=?", id).Scan(&status, &value); e != nil {
			return "", e
		}
		switch status {
		case "done":
			return value, nil
		case "failed":
			return "", errors.New(value)
		}
	}
	return "", errors.New("Bot 未及時回覆。請檢查 Bot 狀態和 Discord 清單後再試")
}
func createChannel(ctx context.Context, api channelAPI, state string, r adminRequest) (string, error) {
	directoryLock.Lock()
	defer directoryLock.Unlock()
	if ctx.Err() != nil {
		return "", errors.New("同步進行中，請稍後重試")
	}
	directory, e := validateChannel(state, r)
	if e != nil {
		return "", e
	}
	channels, e := api.GuildChannels(r.Guild, d.WithContext(ctx))
	if e != nil {
		return "", errors.New("讀取頻道失敗，請確認 Bot 可存取該伺服器")
	}
	foundParent := r.Parent == ""
	for _, ch := range channels {
		if ch.Type == d.ChannelTypeGuildCategory && ch.ID == r.Parent {
			foundParent = true
		}
		if ch.Type == d.ChannelTypeGuildText && ch.ParentID == r.Parent && strings.EqualFold(ch.Name, r.Name) {
			return "", errors.New("同一分類已有同名頻道，請重新同步並選擇現有頻道")
		}
	}
	if !foundParent {
		return "", errors.New("分類已移除，請重新同步")
	}
	channel, e := api.GuildChannelCreateComplex(r.Guild, d.GuildChannelCreateData{Name: r.Name, ParentID: r.Parent, Type: d.ChannelTypeGuildText}, d.WithContext(ctx), d.WithAuditLogReason("JARVIS Flow "+r.Actor), d.WithRetryOnRatelimit(false), d.WithRestRetries(0))
	if e != nil || channel == nil || channel.ID == "" {
		return "", errors.New("未能確認建立結果。請檢查 Discord 清單及 Bot 的管理頻道權限")
	}
	directory.Guilds[r.Guild].Channels[channel.ID] = channel.Name
	if e = saveDirectory(state, directoryPath(state), directory); e != nil {
		return "", fmt.Errorf("已建立 %s，請同步頻道清單", channel.ID)
	}
	return channel.ID, nil
}
func (s *Store) serveChannels(ctx context.Context, api channelAPI, state string) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		var id int64
		var r adminRequest
		e := s.db.QueryRowContext(ctx, `UPDATE channel_requests SET status='running'
 WHERE id=(SELECT id FROM channel_requests WHERE status='pending' AND expires>unixepoch() ORDER BY id LIMIT 1)
 RETURNING id,actor,guild,parent,name`).Scan(&id, &r.Actor, &r.Guild, &r.Parent, &r.Name)
		if errors.Is(e, sql.ErrNoRows) {
			continue
		}
		if e != nil {
			log.Print(e)
			continue
		}
		timeout, cancel := context.WithTimeout(ctx, 7*time.Second)
		value, e := createChannel(timeout, api, state, r)
		cancel()
		status := "done"
		if e != nil {
			status = "failed"
			value = e.Error()
		}
		if _, err := s.db.Exec("UPDATE channel_requests SET status=?,result=? WHERE id=?", status, value, id); err != nil {
			log.Print(err)
		}
		if err := s.audit(r.Actor, r.Guild, "create-channel:"+status); err != nil {
			log.Print(err)
		}
	}
}
