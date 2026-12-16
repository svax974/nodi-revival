package avatar

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"os"
	"testing"
)

// goldenFrame is the SHA-256 of the pixels the former face package rendered
// for an expression and mouth pose, with the ids it used then.
type goldenFrame struct {
	OldExpression string `json:"oldExpression"`
	OldMouth      string `json:"oldMouth"`
	Expression    string `json:"expression"`
	Viseme        string `json:"viseme"`
	SHA256        string `json:"sha256"`
}

func TestRenderReproducesTheFormerFaceByteForByte(t *testing.T) {
	raw, err := os.ReadFile("testdata/golden_face.json")
	if err != nil {
		t.Fatal(err)
	}
	var frames []goldenFrame
	if err := json.Unmarshal(raw, &frames); err != nil {
		t.Fatal(err)
	}
	if len(frames) != 30 {
		t.Fatalf("expected 6 expressions × 5 poses = 30 golden frames, got %d", len(frames))
	}
	pack := Default()
	for _, frame := range frames {
		index, ok := pack.ExpressionIndex(frame.Expression)
		if !ok {
			t.Fatalf("%s: unknown expression", frame.Expression)
		}
		sum := sha256.Sum256(pack.Render(nil, index, Viseme(frame.Viseme)).Pix)
		if got := hex.EncodeToString(sum[:]); got != frame.SHA256 {
			t.Errorf("%s/%s (was %s/%s): hash %s, expected %s",
				frame.Expression, frame.Viseme, frame.OldExpression, frame.OldMouth, got, frame.SHA256)
		}
	}
}

func TestEachExpressionHasADistinctRestFrame(t *testing.T) {
	pack := Default()
	seen := map[[32]byte]string{}
	for i, expression := range pack.Expressions() {
		rest := pack.Render(nil, i, Rest)
		if rest.Bounds() != image.Rect(0, 0, 320, 240) {
			t.Fatalf("%s rendered at %v", expression.ID, rest.Bounds())
		}
		key := sha256.Sum256(rest.Pix)
		if other, duplicate := seen[key]; duplicate {
			t.Fatalf("%s has the same resting face as %s", expression.ID, other)
		}
		seen[key] = expression.ID
	}
}

func TestSpeechOnlyMovesTheMouthZone(t *testing.T) {
	pack := Default()
	for i, expression := range pack.Expressions() {
		rest := pack.Render(nil, i, Rest)
		for _, v := range []Viseme{Closed, Wide, Round, Open} {
			frame := image.NewRGBA(rest.Bounds())
			if pack.Render(frame, i, v) != frame {
				t.Fatal("renderer replaced a compatible buffer")
			}
			mouthLine := pack.MouthTop() * frame.Stride
			if !bytes.Equal(frame.Pix[:mouthLine], rest.Pix[:mouthLine]) {
				t.Fatalf("%s / %s moved parts above the mouth", expression.ID, v)
			}
			if bytes.Equal(frame.Pix[mouthLine:], rest.Pix[mouthLine:]) {
				t.Fatalf("%s / %s did not move the mouth", expression.ID, v)
			}
		}
	}
}

func TestRenderUsesSolidPixelBlocksOfThePackColours(t *testing.T) {
	pack := Default()
	background := color.RGBA{0x23, 0x45, 0x71, 255}
	foreground := color.RGBA{0xF0, 0xFA, 0xED, 255}
	for _, v := range []Viseme{Rest, Open} {
		frame := pack.Render(nil, 0, v)
		for y := 0; y < Height; y++ {
			for x := 0; x < Width; x++ {
				pixel := frame.RGBAAt(x, y)
				if pixel != background && pixel != foreground {
					t.Fatalf("%s: blended colour at (%d,%d)", v, x, y)
				}
				if pixel != frame.RGBAAt(x-x%4, y-y%4) {
					t.Fatalf("%s: partial 4×4 block at (%d,%d)", v, x, y)
				}
			}
		}
	}
}

func TestOutOfRangeExpressionShowsTheDefault(t *testing.T) {
	pack := Default()
	want := pack.Render(nil, pack.DefaultExpression(), Rest).Pix
	for _, index := range []int{-1, 99} {
		if !bytes.Equal(pack.Render(nil, index, Rest).Pix, want) {
			t.Fatalf("index %d did not fall back to the default expression", index)
		}
	}
}

// A square canvas on the 4:3 screen: scaled 1.5×, centred, letterboxed with
// the theme background; an accent part is mirrored about the vertical axis.
func TestCanvasFitsCentredWithMirrorAndAccent(t *testing.T) {
	fsys := customPack("square_test", `{
		"schemaVersion": 1, "id": "square_test", "name": "Square", "license": "own", "kind": "vector",
		"theme": {"brightness": "dark", "background": "#010203", "surface": "#111111", "primary": "#22AA22",
			"secondary": "#2222AA", "onBackground": "#FFFFFF", "onSurface": "#EEEEEE"},
		"vector": {
			"canvas": {"width": 160, "height": 160},
			"colors": {"background": "#000040", "foreground": "#FFFFFF", "accent": "#FF0000"},
			"defaultExpression": "calm",
			"expressions": [{"id": "calm"}, {"id": "wink"}],
			"parts": [
				{"id": "bar", "file": "parts/bar.json", "mirror": true, "color": "accent"},
				{"id": "dot", "file": "parts/dot.json"}]}}`, map[string]string{
		"parts/bar.json": `{"default": [[10,10],[30,10],[30,30],[10,30]]}`,
		"parts/dot.json": `{"wink": [[70,70],[90,70],[90,90],[70,90]]}`,
	})
	pack := mustLoad(t, fsys, "square_test")
	if pack.ValidViseme(Closed) || !pack.ValidViseme(Rest) {
		t.Fatal("a pack without mouth part only has the rest pose")
	}
	calm := pack.Render(nil, 0, Rest)
	for _, probe := range []struct {
		name string
		x, y int
		want color.RGBA
	}{
		{"letterbox left", 10, 100, color.RGBA{1, 2, 3, 255}},
		{"letterbox right", 310, 100, color.RGBA{1, 2, 3, 255}},
		{"canvas background", 200, 200, color.RGBA{0, 0, 0x40, 255}},
		{"accent bar", 70, 30, color.RGBA{255, 0, 0, 255}},
		{"mirrored accent bar", 250, 30, color.RGBA{255, 0, 0, 255}},
		{"variant absent, nothing drawn", 160, 120, color.RGBA{0, 0, 0x40, 255}},
	} {
		if got := calm.RGBAAt(probe.x, probe.y); got != probe.want {
			t.Errorf("%s: got %v, expected %v", probe.name, got, probe.want)
		}
	}
	if got := pack.Render(nil, 1, Rest).RGBAAt(160, 120); got != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("wink variant: got %v", got)
	}
}
