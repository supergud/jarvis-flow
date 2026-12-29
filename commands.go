package main

import (
	"fmt"
	d "github.com/bwmarrin/discordgo"
	"strconv"
)

func option(name, desc string, required bool, choices ...string) *d.ApplicationCommandOption {
	o := &d.ApplicationCommandOption{Type: d.ApplicationCommandOptionString, Name: name, Description: desc, Required: required}
	for _, v := range choices {
		o.Choices = append(o.Choices, &d.ApplicationCommandOptionChoice{Name: v, Value: v})
	}
	return o
}
func memoryCommands() []*d.ApplicationCommand {
	return []*d.ApplicationCommand{
		{Name: "whoami", Description: "查看目前角色及檔案授權"},
		{Name: "memory", Description: "管理永久記憶", Options: []*d.ApplicationCommandOption{
			option("action", "操作", true, "list", "add", "remove", "history", "restore"),
			option("scope", "生效範圍", true, "global", "guild", "project", "thread"),
			option("text", "新增內容或要移除、還原的數字 ID", false)}},
		{Name: "flashmemory", Description: "下一次派工的個人暫存記憶", Options: []*d.ApplicationCommandOption{
			option("action", "操作", true, "list", "add", "clear"), option("text", "新增內容", false)}},
	}
}
func (s *Store) handleMemory(data d.ApplicationCommandInteractionData, keys []string, flash, user string, owner, manager bool) (string, error) {
	values := map[string]string{}
	for _, o := range data.Options {
		values[o.Name] = o.StringValue()
	}
	action, body := values["action"], values["text"]
	if data.Name == "flashmemory" {
		return s.temporary(flash, action, body)
	}
	index, ok := map[string]int{"global": 0, "guild": 1, "project": 2, "thread": 3}[values["scope"]]
	if !ok {
		return "", fmt.Errorf("未知範圍")
	}
	key := keys[index]
	if action == "list" {
		return s.list(key, false)
	}
	if !owner && (!manager || index < 2) {
		return "", fmt.Errorf("需要擁有者或相應的專案管理權限")
	}
	if action == "history" {
		return s.list(key, true)
	}
	id, _ := strconv.ParseInt(body, 10, 64)
	if e := s.change(key, user, action, body, id); e != nil {
		return "", e
	}
	return s.list(key, false)
}
