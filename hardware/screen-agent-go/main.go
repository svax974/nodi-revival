package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"nodi/screen-agent-go/avatar"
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

func main() {
	configPath := flag.String("config", "config.example.json", "path to screen.json")
	fixture := flag.String("fixture", "", "read a JSON payload instead of the API")
	output := flag.String("output", "", "write a PNG instead of using the panel")
	once := flag.Bool("once", false, "render one frame and exit")
	faceID := flag.String("face", "", "avatar expression id for a single-frame render")
	mouthID := flag.String("mouth", string(avatar.Rest), "avatar viseme (rest, closed, wide, round, open) for a face render")
	avatarID := flag.String("avatar", "", "avatar pack id (default: config \"avatar\")")
	avatarDir := flag.String("avatar-dir", "", "directory of extra avatar packs (default: config \"avatarDir\")")
	emulate := flag.String("emulate", "", "serve a virtual LCD on this IPv4 loopback address")
	flag.Parse()

	mouth := avatar.Viseme(*mouthID)
	if *faceID == "" && mouth != avatar.Rest {
		log.Fatal("-mouth requires -face")
	}
	if *faceID != "" && *output == "" && !*once {
		log.Fatal("use -face with a valid expression and mouth pose, and -output or -once")
	}
	if *emulate != "" && (*once || *output != "") {
		log.Fatal("-emulate requires continuous display mode")
	}

	config, err := LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if *avatarID != "" {
		config.Avatar = *avatarID
	}
	if *avatarDir != "" {
		config.AvatarDir = *avatarDir
	}
	pack := avatar.Select(config.Avatar, config.AvatarDir, log.Printf)
	expression, validExpression := pack.ExpressionIndex(*faceID)
	if *faceID != "" && (!validExpression || !pack.ValidViseme(mouth)) {
		log.Fatal("use -face with a valid expression and mouth pose, and -output or -once")
	}

	gestures := make(chan Gesture, 16)
	var display screenOutput
	if *emulate != "" {
		config.localEmulator = true
		display, err = openEmulator(*emulate, gestures)
	} else if *output == "" {
		display, err = OpenDisplay(config)
	}
	if err != nil {
		log.Fatalf("display: %v", err)
	}
	if display != nil {
		defer display.Close()
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	client := &http.Client{Timeout: 3 * time.Second}
	settingsClient := &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	// Preview and one-shot operation never open touch.
	if *output != "" || *once {
		var img *image.RGBA
		if *faceID != "" {
			img = pack.Render(nil, expression, mouth)
		} else {
			payload, err := fetch(client, config.APIURL, *fixture)
			if err != nil {
				log.Fatalf("screen refresh failed: %v", err)
			}
			img = Render(payload, nil)
		}
		if *output != "" {
			if err := savePNG(*output, img); err != nil {
				log.Fatalf("png: %v", err)
			}
			return
		}
		if err := display.Show(img); err != nil {
			log.Fatalf("display: %v", err)
		}
		return
	}
	type statusResult struct {
		payload Payload
		err     error
	}
	type settingsResult struct {
		settings Settings
		err      error
		initial  bool
	}
	statusResults := make(chan statusResult, 1)
	settingsResults := make(chan settingsResult, 1)
	touchDone := make(chan error, 1)
	touchReady := make(chan struct{}, 1)
	touchActive := config.localEmulator
	touch := config.localEmulator || config.TouchDevice != ""
	if touch && !config.localEmulator {
		go readTouch(config.TouchDevice, config.Rotation, gestures, touchReady, touchDone)
	}
	ui := newUI(time.Now())
	ui.useAvatar(pack)
	var payload Payload
	var imageBuffer *image.RGBA
	havePayload, pending, initialized := false, false, false
	var lastFrame [32]byte
	haveFrame := false
	refreshStatus := func() {
		go func() { p, e := fetch(client, config.APIURL, *fixture); statusResults <- statusResult{p, e} }()
	}
	refreshSettings := func(patch map[string]any, initial bool) {
		pending = true
		go func() {
			s, e := settingsRequest(settingsClient, config, patch)
			settingsResults <- settingsResult{s, e, initial}
		}()
	}
	refreshStatus()
	if touch {
		refreshSettings(nil, true)
	}
	poll := time.NewTicker(time.Duration(config.PollSeconds) * time.Second)
	defer poll.Stop()
	clock := time.NewTicker(time.Second)
	defer clock.Stop()
	var mouthTimer *time.Timer
	var mouthTick <-chan time.Time
	defer func() {
		if mouthTimer != nil {
			mouthTimer.Stop()
		}
	}()
	type faceFrame struct {
		expression int
		mouth      avatar.Viseme
	}
	var lastFace faceFrame
	faceVisible := false
	draw := func() {
		if touch && ui.Page == pageFace && !ui.Sleeping {
			pose := avatar.Rest
			mouthTick = nil
			if !ui.SpeechStarted.IsZero() {
				var wait time.Duration
				pose, wait = avatar.DemoViseme(time.Since(ui.SpeechStarted))
				if wait > 0 {
					if mouthTimer == nil {
						mouthTimer = time.NewTimer(wait)
					} else {
						mouthTimer.Reset(wait)
					}
					mouthTick = mouthTimer.C
				} else {
					ui.SpeechStarted = time.Time{}
				}
			}
			frame := faceFrame{ui.Expression, pose}
			if faceVisible && frame == lastFace {
				return
			}
			imageBuffer = pack.Render(imageBuffer, frame.expression, frame.mouth)
			if err := display.Show(imageBuffer); err != nil {
				log.Printf("display: %v", err)
			} else {
				lastFace, faceVisible, haveFrame = frame, true, false
			}
			return
		}
		if mouthTick != nil {
			mouthTimer.Stop()
			mouthTick = nil
		}
		ui.SpeechStarted = time.Time{}
		faceVisible = false
		if ui.Sleeping || (!havePayload && (!touch || ui.Page != pageSettings)) {
			return
		}
		frameData, _ := json.Marshal(struct {
			Payload  [32]byte
			Page     Page
			Settings Settings
			Ready    bool
			Saving   bool
			Error    string
			Touch    bool
		}{stableKey(payload), ui.Page, ui.Settings, ui.Ready, ui.Saving, ui.Error, touch})
		key := sha256.Sum256(frameData)
		if haveFrame && key == lastFrame {
			return
		}
		if touch {
			imageBuffer = RenderPage(payload, ui, imageBuffer)
		} else {
			imageBuffer = Render(payload, imageBuffer)
		}
		if err := display.Show(imageBuffer); err != nil {
			log.Printf("display: %v", err)
		} else {
			lastFrame = key
			haveFrame = true
		}
	}
	for {
		select {
		case <-stop:
			return
		case <-poll.C:
			refreshStatus()
			if touch && !pending {
				refreshSettings(nil, !initialized)
			}
		case r := <-statusResults:
			if r.err != nil {
				log.Printf("screen refresh failed: %v", r.err)
			} else {
				payload = r.payload
				havePayload = true
				draw()
			}
		case r := <-settingsResults:
			pending = false
			ui.Saving = false
			if r.err != nil {
				ui.Error = "settings unavailable"
				log.Printf("settings refresh failed: %v", r.err)
			} else {
				ui.Settings = r.settings
				ui.Ready = true
				ui.Error = ""
				if r.initial && !initialized {
					if r.settings.HomePage == "miner" && ui.Page == pageBitcoin {
						ui.Page = pageMiner
					}
					initialized = true
				}
			}
			draw()
		case g := <-gestures:
			wasSleeping := ui.Sleeping
			patch := ui.gesture(g, time.Now())
			if wasSleeping && !ui.Sleeping {
				haveFrame = false
				faceVisible = false
				if err := display.Backlight(true); err != nil {
					log.Printf("backlight: %v", err)
				}
			}
			if patch != nil && !pending {
				ui.Saving = true
				refreshSettings(patch, false)
			}
			draw()
		case <-mouthTick:
			draw()
		case <-touchReady:
			touchActive = touch
		case err := <-touchDone:
			log.Printf("touch unavailable: %v", err)
			touch = false
			touchActive = false
			ui.Sleeping = false
			_ = display.Backlight(true)
			draw()
		case now := <-clock.C:
			if touchActive && ui.shouldSleep(now) {
				if err := display.Backlight(false); err == nil {
					ui.Sleeping = true
					draw()
				} else {
					log.Printf("backlight: %v", err)
					ui.LastActivity = now
				}
			}
		}
	}
}
