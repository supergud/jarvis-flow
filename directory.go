package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	d "github.com/bwmarrin/discordgo"
)

type discordDirectory struct {
	Updated string
	Guilds  map[string]guildOptions
}
type guildOptions struct {
	Name            string
	Channels, Roles map[string]string
	Categories      map[string]string
}

type directoryAPI interface {
	UserGuilds(int, string, string, bool, ...d.RequestOption) ([]*d.UserGuild, error)
	GuildChannels(string, ...d.RequestOption) ([]*d.Channel, error)
	GuildRoles(string, ...d.RequestOption) ([]*d.Role, error)
}

func fetchDirectory(ctx context.Context, api directoryAPI) (*discordDirectory, error) {
	result := &discordDirectory{Guilds: make(map[string]guildOptions)}
	after := ""
	for {
		guilds, err := api.UserGuilds(200, "", after, false, d.WithContext(ctx))
		if err != nil {
			return nil, err
		}
		for _, guild := range guilds {
			channels, err := api.GuildChannels(guild.ID, d.WithContext(ctx))
			if err != nil {
				return nil, err
			}
			roles, err := api.GuildRoles(guild.ID, d.WithContext(ctx))
			if err != nil {
				return nil, err
			}
			options := guildOptions{Name: guild.Name, Channels: map[string]string{}, Roles: map[string]string{}}
			for _, ch := range channels {
				switch ch.Type {
				case d.ChannelTypeGuildCategory:
					if options.Categories == nil {
						options.Categories = map[string]string{}
					}
					options.Categories[ch.ID] = ch.Name
				case d.ChannelTypeGuildText, d.ChannelTypeGuildNews, d.ChannelTypeGuildForum, d.ChannelTypeGuildMedia:
					options.Channels[ch.ID] = ch.Name
				}
			}
			for _, role := range roles {
				if role.ID != guild.ID && !role.Managed {
					options.Roles[role.ID] = role.Name
				}
			}
			result.Guilds[guild.ID] = options
		}
		if len(guilds) < 200 {
			break
		}
		next := guilds[len(guilds)-1].ID
		if next == after {
			return nil, fmt.Errorf("Discord 伺服器分頁未前進")
		}
		after = next
	}
	result.Updated = time.Now().UTC().Format(time.RFC3339)
	return result, nil
}

func directoryPath(state string) string { return filepath.Join(state, "discord-directory.json") }

var directoryLock sync.Mutex

func syncDirectory(ctx context.Context, api directoryAPI, state string) error {
	directoryLock.Lock()
	defer directoryLock.Unlock()
	snapshot, err := fetchDirectory(ctx, api)
	if err != nil {
		return err
	}
	return saveDirectory(state, directoryPath(state), snapshot)
}
func saveDirectory(state, target string, snapshot any) error {
	temp, err := os.CreateTemp(state, ".directory-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	err = json.NewEncoder(temp).Encode(snapshot)
	closed := temp.Close()
	if err != nil {
		return err
	}
	if closed != nil {
		return closed
	}
	return os.Rename(temp.Name(), target)
}
func monitorDirectory(ctx context.Context, api directoryAPI, state string) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		if err := syncDirectory(ctx, api, state); err != nil {
			log.Printf("Discord 清單同步失敗，沿用上次資料：%v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func readDirectory(state string) (*discordDirectory, error) {
	raw, err := os.ReadFile(directoryPath(state))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var dir discordDirectory
	if err = json.Unmarshal(raw, &dir); err != nil {
		return nil, err
	}
	return &dir, nil
}
func (dir *discordDirectory) validate(p Project) error {
	if dir == nil {
		return nil
	} // v0.4 installations without a first sync use manual IDs.
	guild, ok := dir.Guilds[p.Guild]
	if !ok {
		return fmt.Errorf("%s：請選擇 Bot 已加入的伺服器", p.Name)
	}
	if _, ok = guild.Channels[p.Channel]; !ok {
		return fmt.Errorf("%s：父頻道不屬於所選伺服器或已移除", p.Name)
	}
	for _, role := range p.Roles {
		if _, ok = guild.Roles[role.ID]; !ok {
			return fmt.Errorf("%s：身分組不屬於所選伺服器或不可授權", p.Name)
		}
	}
	return nil
}
