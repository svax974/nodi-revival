package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"net/http"
	"os"
	"strings"
	"time"

	"nodi/screen-agent-go/avatar"
)

type Page int

const (
	pageBitcoin Page = iota
	pageMiner
	pageSettings
	pageFace
)

type Settings struct {
	SleepMinutes   int    `json:"sleepMinutes"`
	HomePage       string `json:"homePage"`
	MinerEnabled   bool   `json:"minerEnabled"`
	MinerAvailable bool   `json:"minerAvailable"`
	// Avatar is the pack id chosen in the cockpit; empty when the API does not
	// say (an older API) or says something that is not a pack id.
	Avatar string `json:"avatar"`
}
type Gesture struct {
	X0, Y0, X1, Y1 int
	Press          bool
	Cancel         bool
}
type UI struct {
	Page          Page
	Avatar        *avatar.Pack
	Expression    int
	SpeechStarted time.Time
	Settings      Settings
	Sleeping      bool
	SkipGesture   bool
	LastActivity  time.Time
	Ready         bool
	Saving        bool
	Error         string
}

var (
	sleepMinus  = image.Rect(164, 54, 206, 98)
	sleepPlus   = image.Rect(266, 54, 308, 98)
	homeBTC     = image.Rect(164, 106, 233, 151)
	homeMiner   = image.Rect(237, 106, 308, 151)
	minerToggle = image.Rect(164, 154, 308, 199)
)

func newUI(now time.Time) UI {
	u := UI{Settings: Settings{SleepMinutes: 5, HomePage: "bitcoin"}, LastActivity: now}
	u.useAvatar(avatar.Default())
	return u
}

// useAvatar selects the pack drawn on the face page, opening on its default
// expression.
func (u *UI) useAvatar(pack *avatar.Pack) {
	u.Avatar = pack
	u.Expression = pack.DefaultExpression()
}
func (u *UI) gesture(g Gesture, now time.Time) map[string]any {
	if g.Cancel {
		u.SkipGesture = false
		return nil
	}
	u.LastActivity = now
	if g.Press {
		if u.Sleeping {
			u.Sleeping = false
			u.SkipGesture = true
		}
		return nil
	}
	if u.Sleeping {
		u.Sleeping = false
		return nil
	}
	if u.SkipGesture {
		u.SkipGesture = false
		return nil
	}
	dx, dy := g.X1-g.X0, g.Y1-g.Y0
	if abs(dx) >= 50 && abs(dx) > abs(dy) {
		if dx > 0 && u.Page < pageFace {
			u.Page++
		}
		if dx < 0 && u.Page > pageBitcoin {
			u.Page--
		}
		return nil
	}
	if abs(dx) > 20 || abs(dy) > 20 {
		return nil
	}
	if u.Page == pageFace {
		mouthTop := u.Avatar.MouthTop()
		switch {
		case g.Y0 >= mouthTop && g.Y1 >= mouthTop:
			u.SpeechStarted = now
		case g.Y0 < mouthTop && g.Y1 < mouthTop:
			u.Expression = u.Avatar.NextExpression(u.Expression)
		}
		return nil
	}
	if u.Page != pageSettings || !u.Ready || u.Saving {
		return nil
	}
	tapped := func(rect image.Rectangle) bool {
		return image.Pt(g.X0, g.Y0).In(rect) && image.Pt(g.X1, g.Y1).In(rect)
	}
	switch {
	case tapped(sleepMinus) && u.Settings.SleepMinutes > 0:
		return map[string]any{"sleepMinutes": u.Settings.SleepMinutes - 1}
	case tapped(sleepPlus) && u.Settings.SleepMinutes < 60:
		return map[string]any{"sleepMinutes": u.Settings.SleepMinutes + 1}
	case tapped(homeBTC) && u.Settings.HomePage != "bitcoin":
		return map[string]any{"homePage": "bitcoin"}
	case tapped(homeMiner) && u.Settings.HomePage != "miner":
		return map[string]any{"homePage": "miner"}
	case tapped(minerToggle) && (u.Settings.MinerAvailable || u.Settings.MinerEnabled):
		return map[string]any{"minerEnabled": !u.Settings.MinerEnabled}
	}
	return nil
}
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
func (u *UI) shouldSleep(now time.Time) bool {
	return !u.Sleeping && u.Settings.SleepMinutes > 0 && now.Sub(u.LastActivity) >= time.Duration(u.Settings.SleepMinutes)*time.Minute
}
func settingsRequest(client *http.Client, config Config, patch map[string]any) (Settings, error) {
	var result Settings
	token, err := os.ReadFile(config.SettingsTokenPath)
	if err != nil {
		return result, fmt.Errorf("settings credential unavailable")
	}
	tokenText := strings.TrimSpace(string(token))
	if tokenText == "" {
		return result, fmt.Errorf("settings credential unavailable")
	}
	method := "GET"
	var body *bytes.Reader
	if patch != nil {
		method = "PATCH"
		data, _ := json.Marshal(patch)
		body = bytes.NewReader(data)
	} else {
		body = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, config.SettingsURL, body)
	if err != nil {
		return result, fmt.Errorf("invalid settings URL")
	}
	req.Header.Set("Authorization", "Bearer "+tokenText)
	if config.localEmulator {
		req.Header.Set("X-Nodi-Screen-Local", "1")
	}
	if patch != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		return result, fmt.Errorf("settings request failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return result, fmt.Errorf("settings HTTP %d", res.StatusCode)
	}
	if err = json.NewDecoder(res.Body).Decode(&result); err != nil {
		return result, fmt.Errorf("invalid settings response")
	}
	if result.SleepMinutes < 0 || result.SleepMinutes > 60 || (result.HomePage != "bitcoin" && result.HomePage != "miner") {
		return result, fmt.Errorf("invalid settings response")
	}
	if !avatar.ValidID(result.Avatar) {
		result.Avatar = ""
	}
	return result, nil
}
func RenderPage(p Payload, u UI, dst *image.RGBA) *image.RGBA {
	if u.Page == pageFace {
		return u.Avatar.Render(dst, u.Expression, avatar.Rest)
	}
	if u.Page == pageBitcoin {
		dst = Render(p, dst)
	} else {
		if dst == nil {
			dst = image.NewRGBA(image.Rect(0, 0, 320, 240))
		}
		fillRect(dst, 0, 0, 320, 240, colBackground)
		drawText(dst, 12, 10, "NOD-I", 18, colGreen, true)
		if u.Page == pageMiner {
			panel(dst, 8, 43, 312, 202)
			drawText(dst, 18, 53, "MINER LOTERIE", 14, colMuted, true)
			status := p.Miner.Status
			if status == "" {
				status = "offline"
			}
			drawText(dst, 18, 90, strings.ToUpper(status), 18, statusColor(status), true)
			drawText(dst, 18, 123, fmt.Sprintf("%.1f kH/s", p.Miner.HashRateKh), 17, colText, true)
			drawText(dst, 18, 163, truncate(p.Miner.Message, 38), 10, colMuted, false)
		} else {
			drawText(dst, 110, 15, "REGLAGES", 14, colText, true)
			panel(dst, 8, 48, 312, 103)
			panel(dst, 8, 106, 312, 151)
			panel(dst, 8, 154, 312, 199)
			drawText(dst, 16, 67, "VEILLE", 11, colText, true)
			sleep := fmt.Sprintf("%d min", u.Settings.SleepMinutes)
			if u.Settings.SleepMinutes == 0 {
				sleep = "jamais"
			}
			strokeRect(dst, sleepMinus.Min.X, sleepMinus.Min.Y, sleepMinus.Max.X, sleepMinus.Max.Y, colLine)
			strokeRect(dst, sleepPlus.Min.X, sleepPlus.Min.Y, sleepPlus.Max.X, sleepPlus.Max.Y, colLine)
			drawText(dst, 179, 68, "-", 14, colGreen, true)
			drawText(dst, 213, 68, sleep, 11, colText, true)
			drawText(dst, 281, 68, "+", 14, colGreen, true)
			drawText(dst, 16, 123, "ACCUEIL", 11, colText, true)
			drawText(dst, 169, 123, "BTC", 11, colText, u.Settings.HomePage == "bitcoin")
			drawText(dst, 241, 123, "MINER", 11, colText, u.Settings.HomePage == "miner")
			drawText(dst, 16, 171, "MINER", 11, colText, true)
			label := "INDISPONIBLE"
			if u.Settings.MinerAvailable || u.Settings.MinerEnabled {
				label = "ARRET"
				if u.Settings.MinerEnabled {
					label = "MARCHE"
				}
			}
			strokeRect(dst, 165, 160, 306, 193, colLine)
			drawText(dst, 174, 166, label, 11, colAmber, true)
			status := p.Miner.Status
			if status == "" {
				status = "offline"
			}
			drawText(dst, 174, 182, minerStatusLabel(status), 8, colMuted, false)
			if !u.Ready {
				drawText(dst, 12, 205, "REGLAGES INDISPONIBLES", 9, colRed, true)
			} else if u.Saving {
				drawText(dst, 12, 205, "ENREGISTREMENT...", 9, colMuted, true)
			} else if u.Error != "" {
				drawText(dst, 12, 205, "ERREUR REGLAGES", 9, colRed, true)
			}
		}
	}
	for i := pageBitcoin; i <= pageFace; i++ {
		c := colMuted
		if i == u.Page {
			c = colGreen
		}
		x := 139 + int(i)*12
		fillRect(dst, x, 232, x+6, 237, c)
	}
	return dst
}

func minerStatusLabel(status string) string {
	switch status {
	case "running":
		return "EN MARCHE"
	case "disabled":
		return "DESACTIVE"
	case "stopped":
		return "ARRETE"
	case "paused-sync":
		return "PAUSE SYNC"
	case "thermal-stop":
		return "ARRET THERMIQUE"
	case "blocked":
		return "CONFIG REQUISE"
	default:
		return "HORS LIGNE"
	}
}
