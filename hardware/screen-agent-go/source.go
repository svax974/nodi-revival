package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
)

func fetch(client *http.Client, apiURL, fixture string) (Payload, error) {
	var payload Payload
	if fixture != "" {
		data, err := os.ReadFile(fixture)
		if err != nil {
			return payload, err
		}
		return payload, json.Unmarshal(data, &payload)
	}
	response, err := client.Get(apiURL)
	if err != nil {
		return payload, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return payload, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	return payload, json.NewDecoder(response.Body).Decode(&payload)
}

// stableKey ignores generatedAt so an unchanged screen does not redraw the
// panel (and rewrite the SPI bus) on every poll.
func stableKey(payload Payload) [32]byte {
	payload.GeneratedAt = ""
	data, _ := json.Marshal(payload)
	return sha256.Sum256(data)
}

func savePNG(path string, img *image.RGBA) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, img)
}

type screenOutput interface {
	Show(*image.RGBA) error
	Backlight(bool) error
	Close() error
}
