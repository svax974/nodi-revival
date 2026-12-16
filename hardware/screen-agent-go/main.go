package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"image"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"nodi/screen-agent-go/avatar"
)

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
		config.avatarPinned = true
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
	// The cockpit also chooses the avatar, so the settings are polled for the
	// face page opened by the link as well as for the touch pages.
	pollSettings := touch || config.AvatarLink != nil
	if touch && !config.localEmulator {
		go readTouch(config.TouchDevice, config.Rotation, gestures, touchReady, touchDone)
	}
	ui := newUI(time.Now())
	ui.useAvatar(pack)
	live := newLiveFace(pack)
	var linkLive atomic.Bool
	live.onChange = linkLive.Store
	linkUpdates, stopLink, linkUsePack := startAvatarLink(config, pack, linkLive.Load)
	defer stopLink()
	scene := newFaceScene(pack, live, rand.Int64N)
	defer func() { scene.accentTimer.Stop() }()
	avatars := newAvatarTracker(config.AvatarDir, config.Avatar, pack, log.Printf)
	wantedAvatar := config.Avatar // the cockpit's choice replaces it once known
	var liveTimer timerSlot
	defer liveTimer.Stop()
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
	if pollSettings {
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
	wake := func() {
		haveFrame = false
		scene.invalidate()
		if err := display.Backlight(true); err != nil {
			log.Printf("backlight: %v", err)
		}
	}
	// reloadAvatar switches the face to the cockpit's choice, or to the new
	// version of the pack, when either changed; see avatarTracker.Refresh.
	reloadAvatar := func() bool {
		next, changed := avatars.Refresh(wantedAvatar)
		if !changed {
			return false
		}
		log.Printf("avatar: showing %s %s", next.ID(), next.Version())
		switchAvatar(&ui, live, next)
		scene.accentTimer.Stop()
		scene = newFaceScene(next, live, rand.Int64N)
		linkUsePack(next)
		return true
	}
	draw := func() {
		if (touch || live.live) && ui.Page == pageFace && !ui.Sleeping {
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
			} else {
				pose = live.Pose()
			}
			var drew bool
			if imageBuffer, drew = scene.show(&ui, pose, time.Now(), display, imageBuffer); drew {
				haveFrame = false
			}
			return
		}
		scene.hide(&ui, time.Now())
		if mouthTick != nil {
			mouthTimer.Stop()
			mouthTick = nil
		}
		ui.SpeechStarted = time.Time{}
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
			if pollSettings && !pending {
				refreshSettings(nil, !initialized)
			}
			if reloadAvatar() {
				draw()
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
				if !config.avatarPinned && r.settings.Avatar != "" {
					wantedAvatar = r.settings.Avatar
					reloadAvatar()
				}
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
				wake()
			}
			if patch != nil && !pending {
				ui.Saving = true
				refreshSettings(patch, false)
			}
			draw()
		case <-mouthTick:
			draw()
		case update := <-linkUpdates:
			now := time.Now()
			if live.Apply(&ui, update, now) {
				wake()
			}
			liveTimer.SetAt(live.Deadline(), now)
			draw()
		case <-liveTimer.C:
			now := time.Now()
			live.Expire(&ui, now)
			liveTimer.SetAt(live.Deadline(), now)
			draw()
		case <-scene.accentTimer.C:
			scene.advance(time.Now())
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
