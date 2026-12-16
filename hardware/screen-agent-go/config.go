package main

import (
	"encoding/json"
	"fmt"
	"os"

	"nodi/screen-agent-go/avatar"
	"nodi/screen-agent-go/avatarlink"
)

// Config mirrors hardware/screen-agent/config.example.json so both agents can
// share the same /etc/nodi/screen.json.
type Config struct {
	localEmulator     bool
	avatarPinned      bool   // -avatar was given: the cockpit's choice does not apply
	APIURL            string `json:"apiUrl"`
	SettingsURL       string `json:"settingsUrl"`
	SettingsTokenPath string `json:"settingsTokenPath"`
	TouchDevice       string `json:"touchDevice"`
	Width             int    `json:"width"`
	Height            int    `json:"height"`
	Rotation          int    `json:"rotation"`
	SPIPort           int    `json:"spiPort"`
	SPIChipSelect     int    `json:"spiChipSelect"`
	DCPin             int    `json:"dcPin"`
	BacklightPin      int    `json:"backlightPin"`
	ResetPin          int    `json:"resetPin"`
	PollSeconds       int    `json:"pollSeconds"`
	Avatar            string `json:"avatar"`
	AvatarDir         string `json:"avatarDir"`
	// AvatarLink enables the signed LAN endpoint that drives the face page
	// (docs/AVATAR_LINK.md). Nil, the default, opens no socket.
	AvatarLink *avatarlink.Config `json:"avatarLink"`
}

func defaultConfig() Config {
	return Config{
		APIURL:            "http://127.0.0.1:8080/api/screen",
		SettingsURL:       "http://127.0.0.1:8788/api/settings",
		SettingsTokenPath: "/etc/nodi/screen-settings.token",
		Width:             320,
		Height:            240,
		Rotation:          0,
		SPIPort:           0,
		SPIChipSelect:     0,
		DCPin:             23,
		BacklightPin:      6,
		ResetPin:          24,
		PollSeconds:       15,
		Avatar:            avatar.DefaultID,
		AvatarDir:         "/var/lib/nodi/avatars",
	}
}

func LoadConfig(path string) (Config, error) {
	config := defaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		return config, err
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return config, fmt.Errorf("parse %s: %w", path, err)
	}
	if config.Width <= 0 || config.Height <= 0 {
		return config, fmt.Errorf("invalid dimensions %dx%d", config.Width, config.Height)
	}
	if config.Rotation != 0 && config.Rotation != 180 {
		return config, fmt.Errorf("rotation must be 0 or 180 for a %dx%d panel", config.Width, config.Height)
	}
	if config.PollSeconds < 5 {
		config.PollSeconds = 5
	}
	return config, nil
}
