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
	if err != nil || config.Avatar != avatar.DefaultID || config.AvatarDir != "/var/lib/nodi/avatars" {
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

func TestConfigAvatarLinkKey(t *testing.T) {
	dir := t.TempDir()
	write := func(content string) string {
		path := filepath.Join(dir, "screen.json")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	config, err := LoadConfig(write(`{}`))
	if err != nil || config.AvatarLink != nil {
		t.Fatalf("absent key must leave the link off: %+v, %v", config.AvatarLink, err)
	}
	config, err = LoadConfig(write(`{"avatarLink": {"listen": "192.168.1.20:8790", "secretPath": "/etc/nodi/avatar-link.secret"}}`))
	if err != nil || config.AvatarLink == nil || config.AvatarLink.Listen != "192.168.1.20:8790" ||
		config.AvatarLink.SecretPath != "/etc/nodi/avatar-link.secret" {
		t.Fatalf("explicit key: %+v, %v", config.AvatarLink, err)
	}
	config, err = LoadConfig("config.example.json")
	if err != nil || config.AvatarLink != nil {
		t.Fatalf("the shipped example must not enable the link: %+v, %v", config.AvatarLink, err)
	}
}
