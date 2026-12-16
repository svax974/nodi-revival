package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"nodi/screen-agent-go/avatar"
)

func TestGesturesAndWake(t *testing.T) {
	now := time.Now()
	u := newUI(now)
	u.Ready = true
	u.gesture(Gesture{X0: 40, Y0: 120, X1: 250, Y1: 120}, now)
	if u.Page != 1 {
		t.Fatal("swipe did not advance")
	}
	u.gesture(Gesture{X0: 40, Y0: 120, X1: 250, Y1: 120}, now)
	if u.Page != 2 {
		t.Fatal("settings page missing")
	}
	if p := u.gesture(Gesture{X0: 280, Y0: 75, X1: 280, Y1: 75}, now); p["sleepMinutes"] != 6 {
		t.Fatalf("increment: %v", p)
	}
	if p := u.gesture(Gesture{X0: 220, Y0: 75, X1: 220, Y1: 75}, now); p != nil {
		t.Fatal("tapping the displayed value must not change it")
	}
	if p := u.gesture(Gesture{X0: 170, Y0: 75, X1: 270, Y1: 75}, now); p != nil {
		t.Fatal("a swipe must not change the setting")
	}
	if u.Page != pageFace {
		t.Fatal("a right swipe from settings must open the face")
	}
	u.gesture(Gesture{X0: 250, Y0: 75, X1: 40, Y1: 75}, now)
	if p := u.gesture(Gesture{X0: 280, Y0: 175, X1: 280, Y1: 175}, now); p != nil {
		t.Fatal("unavailable miner changed")
	}
	u.Settings.MinerAvailable = true
	if p := u.gesture(Gesture{X0: 280, Y0: 175, X1: 280, Y1: 175}, now); p["minerEnabled"] != true {
		t.Fatal("miner toggle missing")
	}
	u.Sleeping = true
	u.gesture(Gesture{Press: true}, now)
	if u.Sleeping {
		t.Fatal("press should wake immediately")
	}
	u.gesture(Gesture{X0: 250, Y0: 120, X1: 40, Y1: 120}, now)
	if u.Sleeping || u.Page != 2 {
		t.Fatal("wake gesture must not navigate")
	}
	if !u.shouldSleep(now.Add(5 * time.Minute)) {
		t.Fatal("inactivity should sleep")
	}
	u.Sleeping = true
	u.gesture(Gesture{Cancel: true}, now)
	if !u.Sleeping {
		t.Fatal("a cancelled event must not wake the display")
	}
	u.gesture(Gesture{Press: true}, now)
	u.gesture(Gesture{Cancel: true}, now)
	if u.SkipGesture {
		t.Fatal("a cancelled wake gesture must not consume the next tap")
	}
	u.Settings.SleepMinutes = 0
	if u.shouldSleep(now.Add(time.Hour)) {
		t.Fatal("zero must disable sleep")
	}
}
func TestSettingsClient(t *testing.T) {
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("secret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Error("authorization missing")
		}
		if r.Method == "PATCH" {
			var patch map[string]any
			if err := json.NewDecoder(r.Body).Decode(&patch); err != nil || patch["homePage"] != "miner" {
				t.Error("bad patch")
			}
		}
		json.NewEncoder(w).Encode(Settings{SleepMinutes: 5, HomePage: "bitcoin", MinerAvailable: true, Avatar: "night_drive"})
	}))
	defer server.Close()
	cfg := Config{SettingsURL: server.URL, SettingsTokenPath: token}
	if _, err := settingsRequest(server.Client(), cfg, map[string]any{"homePage": "miner"}); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsBoundsAndHome(t *testing.T) {
	now := time.Now()
	u := newUI(now)
	u.Ready = true
	u.Page = 2
	u.Settings.SleepMinutes = 0
	if p := u.gesture(Gesture{X0: 180, Y0: 75, X1: 180, Y1: 75}, now); p != nil {
		t.Fatal("sleep below zero")
	}
	u.Settings.SleepMinutes = 60
	if p := u.gesture(Gesture{X0: 280, Y0: 75, X1: 280, Y1: 75}, now); p != nil {
		t.Fatal("sleep above 60")
	}
	if p := u.gesture(Gesture{X0: 270, Y0: 125, X1: 270, Y1: 125}, now); p["homePage"] != "miner" {
		t.Fatal("home page selection")
	}
	if minerStatusLabel("paused-sync") != "PAUSE SYNC" {
		t.Fatal("missing paused status")
	}
	if img := RenderPage(Payload{}, u, nil); img.Bounds().Dx() != 320 {
		t.Fatal("settings page requires status payload")
	}
}

func TestFacePageGestures(t *testing.T) {
	now := time.Now()
	u := newUI(now)
	u.Page = pageSettings
	u.gesture(Gesture{X0: 40, Y0: 130, X1: 260, Y1: 130}, now)
	if u.Page != pageFace {
		t.Fatal("face page missing after settings")
	}
	u.gesture(Gesture{X0: 160, Y0: 80, X1: 160, Y1: 80}, now)
	if u.Expression != 1 || !u.SpeechStarted.IsZero() {
		t.Fatal("touching the face should only cycle expressions")
	}
	u.Sleeping = true
	u.gesture(Gesture{Press: true}, now)
	mouthTap := Gesture{X0: 160, Y0: 190, X1: 160, Y1: 190}
	u.gesture(mouthTap, now)
	if !u.SpeechStarted.IsZero() {
		t.Fatal("touching the mouth to wake must not start speech")
	}
	u.gesture(mouthTap, now)
	if u.SpeechStarted != now || u.Expression != 1 {
		t.Fatal("mouth tap should start speech using the selected expression")
	}
	u.gesture(Gesture{X0: 260, Y0: 190, X1: 40, Y1: 190}, now)
	if u.Page != pageSettings {
		t.Fatal("swiping the mouth should navigate back to settings")
	}
}

func TestFacePageFollowsTheSelectedAvatar(t *testing.T) {
	now := time.Now()
	u := newUI(now)
	if u.Avatar.ID() != avatar.DefaultID || u.Expression != u.Avatar.DefaultExpression() {
		t.Fatal("a new UI opens on the default avatar and its default expression")
	}
	u.Expression = 3
	u.useAvatar(avatar.Default())
	if u.Expression != u.Avatar.DefaultExpression() {
		t.Fatal("selecting an avatar must reopen on its default expression")
	}
	u.Page = pageFace
	frame := RenderPage(Payload{}, u, nil)
	if want := u.Avatar.Render(nil, u.Expression, avatar.Rest); !bytes.Equal(frame.Pix, want.Pix) {
		t.Fatal("the face page must draw the selected avatar")
	}
}
