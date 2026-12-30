package main

import (
	"context"
	"encoding/json"
	d "github.com/bwmarrin/discordgo"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestCreateDiscordChannel(t *testing.T) {
	state := t.TempDir()
	dir := discordDirectory{Guilds: map[string]guildOptions{"100": {Categories: map[string]string{"200": "team"}, Channels: map[string]string{}}}}
	if e := saveDirectory(state, directoryPath(state), dir); e != nil {
		t.Fatal(e)
	}
	s, e := d.New("Bot mock")
	if e != nil {
		t.Fatal(e)
	}
	posts := 0
	s.Client.Transport = directoryTransport(func(r *http.Request) (*http.Response, error) {
		body := `[{"id":"200","type":4,"name":"team"},{"id":"203","parent_id":"200","type":0,"name":"existing"}]`
		if r.Method == "POST" {
			posts++
			var ch d.GuildChannelCreateData
			if e := json.NewDecoder(r.Body).Decode(&ch); e != nil || ch.Name != "web-dev" || ch.ParentID != "200" || ch.Type != d.ChannelTypeGuildText {
				t.Error("bad channel request")
			}
			body = `{"id":"300","name":"web-dev","type":0}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	store, e := openStore(state)
	if e != nil {
		t.Fatal(e)
	}
	defer store.db.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go store.serveChannels(ctx, s, state)
	req := adminRequest{Actor: "web/1", Guild: "100", Parent: "200", Name: "web-dev"}
	id, e := store.requestChannel(state, req)
	if e != nil || id != "300" {
		t.Fatal(id, e)
	}
	snap, e := readDirectory(state)
	if e != nil || snap.Guilds["100"].Channels[id] != "web-dev" {
		t.Fatal("missing channel")
	}
	req.Name = "existing"
	if _, e = createChannel(ctx, s, state, req); e == nil {
		t.Fatal("duplicate created")
	}
	req.Parent = "999"
	if _, e = createChannel(ctx, s, state, req); e == nil || posts != 1 {
		t.Fatal("invalid category")
	}
}
