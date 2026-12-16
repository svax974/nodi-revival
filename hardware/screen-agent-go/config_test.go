package main

import (
	"os"
	"path/filepath"
	"testing"

	"nodi/screen-agent-go/avatar"
)

func TestConfigAvatarKeys(t *testing.T) {
	dir := t.TempDir()
	write := func(content string) string {
		path := filepath.Join(dir, "screen.json")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	config, err := LoadConfig(write(`{}`))
	if err != nil || config.Avatar != avatar.DefaultID || config.AvatarDir != "" {
		t.Fatalf("defaults: %+v, %v", config, err)
	}
	config, err = LoadConfig(write(`{"avatar": "night_drive", "avatarDir": "/srv/avatars", "unknownKey": 1}`))
	if err != nil || config.Avatar != "night_drive" || config.AvatarDir != "/srv/avatars" {
		t.Fatalf("explicit keys: %+v, %v", config, err)
	}
	if _, err := LoadConfig("config.example.json"); err != nil {
		t.Fatalf("shipped example: %v", err)
	}
}
