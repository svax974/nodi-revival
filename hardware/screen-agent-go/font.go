package main

import (
	"image"
	"image/color"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

type faceKey struct {
	size int
	bold bool
}

var (
	regularFace *opentype.Font
	boldFace    *opentype.Font
	faceCache   = map[faceKey]font.Face{}
	faceMu      sync.Mutex
)

func init() {
	var err error
	regularFace, err = opentype.Parse(gomono.TTF)
	if err != nil {
		panic("parse embedded Go Mono: " + err.Error())
	}
	boldFace, err = opentype.Parse(gobold.TTF)
	if err != nil {
		panic("parse embedded Go Bold: " + err.Error())
	}
}

func faceFor(size int, bold bool) font.Face {
	key := faceKey{size: size, bold: bold}
	faceMu.Lock()
	defer faceMu.Unlock()
	if face, ok := faceCache[key]; ok {
		return face
	}
	source := regularFace
	if bold {
		source = boldFace
	}
	face, err := opentype.NewFace(source, &opentype.FaceOptions{
		Size:    float64(size),
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		panic("create face: " + err.Error())
	}
	faceCache[key] = face
	return face
}

func drawText(dst *image.RGBA, x, y int, value string, size int, col color.RGBA, bold bool) {
	face := faceFor(size, bold)
	drawer := font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(col),
		Face: face,
		Dot:  fixed.P(x, y+face.Metrics().Ascent.Ceil()),
	}
	drawer.DrawString(value)
}

func truncate(value string, length int) string {
	runes := []rune(value)
	if len(runes) <= length {
		return value
	}
	if length <= 1 {
		return ""
	}
	return string(runes[:length-1]) + "…"
}
