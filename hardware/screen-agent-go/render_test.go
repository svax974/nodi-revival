package main

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"
)

func TestRenderSizeAndReuse(t *testing.T) {
	img := Render(Payload{}, nil)
	if img.Bounds().Dx() != 320 || img.Bounds().Dy() != 240 {
		t.Fatalf("unexpected size %v", img.Bounds())
	}
	again := Render(Payload{}, img)
	if again != img {
		t.Fatal("expected the buffer to be reused")
	}
}

func TestEncodeRGB565(t *testing.T) {
	display := &Display{width: 2, height: 1, pixels: make([]byte, 4)}
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.Pix[0], img.Pix[1], img.Pix[2], img.Pix[3] = 0xFF, 0x00, 0x00, 0xFF
	img.Pix[4], img.Pix[5], img.Pix[6], img.Pix[7] = 0x00, 0xFF, 0x00, 0xFF
	display.encode(img)
	want := []byte{0xF8, 0x00, 0x07, 0xE0}
	if !bytes.Equal(display.pixels, want) {
		t.Fatalf("got % X, want % X", display.pixels, want)
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("abcdef", 4); got != "abc…" {
		t.Fatalf("got %q", got)
	}
	if got := truncate("abc", 4); got != "abc" {
		t.Fatalf("got %q", got)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "screen.json")
	if err := os.WriteFile(path, []byte(`{"apiUrl":"http://example/api/screen"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.Width != 320 || config.Height != 240 || config.DCPin != 23 || config.PollSeconds != 15 {
		t.Fatalf("unexpected defaults: %+v", config)
	}
}

func TestLoadConfigRejectsBadRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "screen.json")
	if err := os.WriteFile(path, []byte(`{"rotation":90}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); err == nil {
		t.Fatal("expected rotation 90 to be rejected for a 320x240 panel")
	}
}
