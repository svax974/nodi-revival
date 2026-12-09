package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"
)

var (
	colBackground = color.RGBA{0x08, 0x0b, 0x09, 0xff}
	colPanel      = color.RGBA{0x11, 0x16, 0x12, 0xff}
	colLine       = color.RGBA{0x2a, 0x35, 0x2d, 0xff}
	colText       = color.RGBA{0xee, 0xf7, 0xef, 0xff}
	colMuted      = color.RGBA{0x91, 0xa0, 0x92, 0xff}
	colGreen      = color.RGBA{0x58, 0xe0, 0x83, 0xff}
	colAmber      = color.RGBA{0xf2, 0xba, 0x54, 0xff}
	colRed        = color.RGBA{0xff, 0x6b, 0x5f, 0xff}
	colBar        = color.RGBA{0x1d, 0x28, 0x20, 0xff}
	colAlert      = color.RGBA{0x0d, 0x12, 0x0e, 0xff}
)

type LoraSummary struct {
	Phase        string `json:"phase"`
	Simulated    bool   `json:"simulated"`
	NodeCount    int    `json:"nodeCount"`
	MessageCount int    `json:"messageCount"`
}

type Payload struct {
	Lora        *LoraSummary `json:"lora"`
	GeneratedAt string       `json:"generatedAt"`
	Bitcoin     struct {
		Status   string  `json:"status"`
		Progress float64 `json:"progress"`
	} `json:"bitcoin"`
	Miner struct {
		Status     string  `json:"status"`
		HashRateKh float64 `json:"hashRateKh"`
		Message    string  `json:"message"`
	} `json:"miner"`
	Device struct {
		TemperatureC *float64 `json:"temperatureC"`
	} `json:"device"`
	Store struct {
		Core       int `json:"core"`
		Candidates int `json:"candidates"`
	} `json:"store"`
	Attention *struct {
		Level   string `json:"level"`
		Message string `json:"message"`
	} `json:"attention"`
}

func loraLabel(summary LoraSummary) (string, color.RGBA) {
	prefix := "LORA"
	if summary.Simulated {
		prefix = "LORA DEMO"
	}
	switch summary.Phase {
	case "ready":
		return fmt.Sprintf("%s %dN / %d MSG", prefix, summary.NodeCount, summary.MessageCount), colGreen
	case "syncing":
		return prefix + " SYNC", colAmber
	default:
		return prefix + " HORS LIGNE", colRed
	}
}

func statusColor(status string) color.RGBA {
	switch status {
	case "online", "running", "approved":
		return colGreen
	case "offline", "blocked", "thermal-stop", "rejected":
		return colRed
	default:
		return colAmber
	}
}

func fillRect(dst *image.RGBA, x0, y0, x1, y1 int, col color.RGBA) {
	draw.Draw(dst, image.Rect(x0, y0, x1, y1), image.NewUniform(col), image.Point{}, draw.Src)
}

func strokeRect(dst *image.RGBA, x0, y0, x1, y1 int, col color.RGBA) {
	fillRect(dst, x0, y0, x1, y0+1, col)
	fillRect(dst, x0, y1-1, x1, y1, col)
	fillRect(dst, x0, y0, x0+1, y1, col)
	fillRect(dst, x1-1, y0, x1, y1, col)
}

func panel(dst *image.RGBA, x0, y0, x1, y1 int) {
	fillRect(dst, x0, y0, x1, y1, colPanel)
	strokeRect(dst, x0, y0, x1, y1, colLine)
}

func metric(dst *image.RGBA, x, y int, label, value string, col color.RGBA) {
	drawText(dst, x, y, strings.ToUpper(label), 9, colMuted, true)
	// Long statuses such as "paused-sync" would collide with the next column.
	size := 14
	if len(value) > 9 {
		size = 11
	}
	drawText(dst, x, y+15, value, size, col, true)
}

func clamp(value, low, high float64) float64 {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

// Render draws the same layout as hardware/screen-agent/screen_agent.py.
func Render(payload Payload, dst *image.RGBA) *image.RGBA {
	if dst == nil || dst.Bounds().Dx() != 320 || dst.Bounds().Dy() != 240 {
		dst = image.NewRGBA(image.Rect(0, 0, 320, 240))
	}
	fillRect(dst, 0, 0, 320, 240, colBackground)

	drawText(dst, 12, 9, "NOD-I", 18, colGreen, true)
	label, ink := "COMMUNITY NODE", colMuted
	if payload.Lora != nil {
		label, ink = loraLabel(*payload.Lora)
	}
	drawText(dst, 79, 14, label, 10, ink, true)
	tempLabel := "--°C"
	tempColor := colGreen
	if payload.Device.TemperatureC != nil {
		temp := *payload.Device.TemperatureC
		tempLabel = fmt.Sprintf("%.0f°C", temp)
		if temp >= 75 {
			tempColor = colRed
		}
	}
	drawText(dst, 270, 12, tempLabel, 12, tempColor, true)

	panel(dst, 8, 39, 312, 112)
	drawText(dst, 18, 48, "BITCOIN NODE", 10, colMuted, true)
	nodeStatus := payload.Bitcoin.Status
	if nodeStatus == "" {
		nodeStatus = "offline"
	}
	drawText(dst, 208, 47, strings.ToUpper(nodeStatus), 11, statusColor(nodeStatus), true)
	drawText(dst, 18, 68, fmt.Sprintf("SYNC %05.2f%%", payload.Bitcoin.Progress), 19, colText, true)
	fillRect(dst, 18, 94, 302, 101, colBar)
	width := int(284 * clamp(payload.Bitcoin.Progress, 0, 100) / 100)
	if width > 0 {
		fillRect(dst, 18, 94, 18+width, 101, statusColor(nodeStatus))
	}

	panel(dst, 8, 120, 203, 191)
	minerStatus := payload.Miner.Status
	if minerStatus == "" {
		minerStatus = "offline"
	}
	metric(dst, 18, 130, "Loterie", strings.ToUpper(minerStatus), statusColor(minerStatus))
	metric(dst, 126, 130, "Hashrate", fmt.Sprintf("%.1fk", payload.Miner.HashRateKh), colText)
	drawText(dst, 18, 174, truncate(payload.Miner.Message, 29), 8, colMuted, false)

	panel(dst, 211, 120, 312, 191)
	metric(dst, 221, 130, "Store", fmt.Sprintf("%d vote(s)", payload.Store.Candidates), colAmber)
	drawText(dst, 221, 174, fmt.Sprintf("%d core", payload.Store.Core), 9, colMuted, false)

	alertColor := colGreen
	message := "Système nominal"
	icon := "✓"
	if payload.Attention != nil {
		message = payload.Attention.Message
		icon = "!"
		switch payload.Attention.Level {
		case "error":
			alertColor = colRed
		case "warning":
			alertColor = colAmber
		default:
			alertColor = colGreen
		}
	}
	fillRect(dst, 8, 201, 312, 232, colAlert)
	strokeRect(dst, 8, 201, 312, 232, alertColor)
	drawText(dst, 17, 208, icon, 12, alertColor, true)
	drawText(dst, 36, 209, truncate(message, 38), 10, colText, true)
	return dst
}
