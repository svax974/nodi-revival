// Package face renders the LCD's geometric face and its mouth poses.
package face

import (
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"time"

	"golang.org/x/image/vector"
)

const (
	Width     = 320
	Height    = 240
	pixelSize = 4
)

type polygon [][2]int

type expression struct {
	ID          string `json:"id"`
	SpeechCurve int    `json:"speechCurve"`
}

type faceArt struct {
	Background  string       `json:"background"`
	Foreground  string       `json:"foreground"`
	Nose        polygon      `json:"nose"`
	Expressions []expression `json:"expressions"`
}

type Mouth string

const (
	Rest    Mouth = "repos"
	Closed  Mouth = "fermee"
	Wide    Mouth = "etiree"
	Open    Mouth = "ouverte"
	Rounded Mouth = "ronde"
)

//go:embed assets
var assets embed.FS

var (
	art          = load[faceArt]("assets/face.json")
	brows        = load[map[string]polygon]("assets/brows/shapes.json")
	eyes         = load[map[string]polygon]("assets/eyes/shapes.json")
	restMouths   = load[map[string]polygon]("assets/mouths/rest.json")
	speechMouths = load[map[Mouth]polygon]("assets/mouths/speech.json")
	background   = image.NewUniform(rgb(art.Background))
	foreground   = image.NewUniform(rgb(art.Foreground))
)

func load[T any](path string) T {
	var data T
	raw, err := assets.ReadFile(path)
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		panic(fmt.Errorf("%s: %w", path, err))
	}
	return data
}

func rgb(value string) color.RGBA {
	if len(value) != 7 || value[0] != '#' {
		panic(fmt.Errorf("invalid face color %q", value))
	}
	pixel, err := hex.DecodeString(value[1:])
	if err != nil {
		panic(err)
	}
	return color.RGBA{R: pixel[0], G: pixel[1], B: pixel[2], A: 255}
}

func ExpressionIndex(id string) (int, bool) {
	for i, expression := range art.Expressions {
		if expression.ID == id {
			return i, true
		}
	}
	return 0, false
}

func NextExpression(index int) int {
	return (index + 1) % len(art.Expressions)
}

func ValidMouth(mouth Mouth) bool {
	return mouth == Rest || len(speechMouths[mouth]) != 0
}

// Cue holds a mouth pose until Duration has elapsed.
type Cue struct {
	Mouth    Mouth
	Duration time.Duration
}

var demo = []Cue{
	{Closed, 90 * time.Millisecond}, {Open, 140 * time.Millisecond},
	{Wide, 100 * time.Millisecond}, {Closed, 80 * time.Millisecond},
	{Rounded, 160 * time.Millisecond}, {Rest, 105 * time.Millisecond},
	{Wide, 115 * time.Millisecond}, {Open, 140 * time.Millisecond},
	{Closed, 80 * time.Millisecond}, {Rounded, 125 * time.Millisecond},
	{Wide, 100 * time.Millisecond}, {Closed, 80 * time.Millisecond},
}

// MouthAt returns the active pose and time until its next transition. A zero
// wait means the sequence is over and the expression's resting mouth returns.
func MouthAt(cues []Cue, elapsed time.Duration) (Mouth, time.Duration) {
	elapsed = max(elapsed, 0)
	for _, cue := range cues {
		if elapsed < cue.Duration {
			return cue.Mouth, cue.Duration - elapsed
		}
		elapsed -= cue.Duration
	}
	return Rest, 0
}

func DemoMouth(elapsed time.Duration) (Mouth, time.Duration) {
	return MouthAt(demo, elapsed)
}

func addPolygon(r *vector.Rasterizer, shape polygon, mirror bool, curve int) {
	for i, point := range shape {
		x, y := point[0], point[1]
		if mirror {
			x = Width - x
		}
		// Shape the outer corners while keeping the center and phonetic pose.
		offset := x - Width/2
		y += curve * offset * offset / (60 * 60)
		px, py := float32(x)/pixelSize, float32(y)/pixelSize
		if i == 0 {
			r.MoveTo(px, py)
		} else {
			r.LineTo(px, py)
		}
	}
	r.ClosePath()
}

// Render draws a 320×240 frame and reuses dst when its bounds match.
func Render(dst *image.RGBA, index int, mouth Mouth) *image.RGBA {
	bounds := image.Rect(0, 0, Width, Height)
	if dst == nil || dst.Bounds() != bounds {
		dst = image.NewRGBA(bounds)
	}
	draw.Draw(dst, bounds, background, image.Point{}, draw.Src)
	expression := art.Expressions[index]
	mask := image.NewAlpha(image.Rect(0, 0, Width/pixelSize, Height/pixelSize))
	r := vector.NewRasterizer(mask.Bounds().Dx(), mask.Bounds().Dy())
	for _, shape := range []polygon{brows[expression.ID], eyes[expression.ID]} {
		addPolygon(r, shape, false, 0)
		addPolygon(r, shape, true, 0)
	}
	addPolygon(r, art.Nose, false, 0)
	if shape := speechMouths[mouth]; len(shape) != 0 {
		addPolygon(r, shape, false, expression.SpeechCurve)
	} else {
		addPolygon(r, restMouths[expression.ID], false, 0)
	}
	r.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	// Threshold each logical pixel before enlarging it to a solid LCD block.
	for y := 0; y < mask.Bounds().Dy(); y++ {
		for x := 0; x < mask.Bounds().Dx(); x++ {
			if mask.AlphaAt(x, y).A >= 128 {
				block := image.Rect(x*pixelSize, y*pixelSize, (x+1)*pixelSize, (y+1)*pixelSize)
				draw.Draw(dst, block, foreground, image.Point{}, draw.Src)
			}
		}
	}
	return dst
}
