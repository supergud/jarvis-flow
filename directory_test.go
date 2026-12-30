package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"

	d "github.com/bwmarrin/discordgo"
)

type directoryTransport func(*http.Request) (*http.Response, error)

func (f directoryTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDiscordDirectory(t *testing.T) {
	state := t.TempDir()
	s, err := d.New("Bot fake-test-token")
	if err != nil {
		t.Fatal(err)
	}
	fail := false
	s.Client.Transport = directoryTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bot fake-test-token" {
			t.Fatal("unexpected request")
		}
		var body string
		switch {
		case strings.HasSuffix(r.URL.Path, "/users/@me/guilds"):
			if r.URL.Query().Get("limit") != "200" {
				t.Fatal(r.URL)
			}
			body = `[{"id":"100","name":"Studio"}]`
		case strings.HasSuffix(r.URL.Path, "/guilds/100/channels"):
			body = `[{"id":"200","type":0,"name":"dev"},{"id":"201","type":15,"name":"forum"},{"id":"202","type":2,"name":"voice"},{"id":"203","type":11,"name":"thread"}]`
		case strings.HasSuffix(r.URL.Path, "/guilds/100/roles"):
			if fail {
				return nil, fmt.Errorf("unavailable")
			}
			body = `[{"id":"100","name":"@everyone"},{"id":"300","name":"Editors"},{"id":"301","managed":true,"name":"Bot"}]`
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	ctx := context.Background()
	if err = syncDirectory(ctx, s, state); err != nil {
		t.Fatal(err)
	}
	snapshot, err := readDirectory(state)
	if err != nil {
		t.Fatal(err)
	}
	want := guildOptions{Name: "Studio", Channels: map[string]string{"200": "dev", "201": "forum"}, Roles: map[string]string{"300": "Editors"}}
	if !reflect.DeepEqual(snapshot.Guilds["100"], want) {
		t.Fatal(snapshot)
	}
	valid := Project{Guild: "100", Channel: "200", Roles: []Policy{{ID: "300"}}}
	if err = snapshot.validate(valid); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"Guild", "Channel", "Role"} {
		p := valid
		switch field {
		case "Guild":
			p.Guild = "other"
		case "Channel":
			p.Channel = "other"
		case "Role":
			p.Roles = []Policy{{ID: "other"}}
		}
		if snapshot.validate(p) == nil {
			t.Fatal(field)
		}
	}
	fail = true
	if syncDirectory(ctx, s, state) == nil {
		t.Fatal("expected error")
	}
	data, err := os.ReadFile(directoryPath(state))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "fake-test-token") {
		t.Fatal("token in snapshot")
	}
	var still discordDirectory
	if json.Unmarshal(data, &still) != nil || !reflect.DeepEqual(*snapshot, still) {
		t.Fatal("last snapshot lost")
	}
}
