package face

import (
	"bytes"
	"crypto/sha256"
	"image"
	"testing"
	"time"
)

func TestExpressionsAndSpeechArt(t *testing.T) {
	seen := make(map[[32]byte]string)
	for i, expression := range art.Expressions {
		id := expression.ID
		for _, shape := range []polygon{brows[id], eyes[id], restMouths[id], art.Nose} {
			if len(shape) < 3 {
				t.Fatalf("%s has a missing part", id)
			}
		}
		rest := Render(nil, i, Rest)
		if rest.Bounds() != image.Rect(0, 0, 320, 240) {
			t.Fatalf("%s rendered at %v", id, rest.Bounds())
		}
		key := sha256.Sum256(rest.Pix)
		if old, duplicate := seen[key]; duplicate {
			t.Fatalf("%s has the same resting face as %s", id, old)
		}
		seen[key] = id
		for _, mouth := range []Mouth{Closed, Wide, Open, Rounded} {
			frame := image.NewRGBA(rest.Bounds())
			if Render(frame, i, mouth) != frame {
				t.Fatal("renderer replaced a compatible buffer")
			}
			mouthLine := 165 * frame.Stride
			if !bytes.Equal(frame.Pix[:mouthLine], rest.Pix[:mouthLine]) {
				t.Fatalf("%s / %s moved parts above the mouth", id, mouth)
			}
			if bytes.Equal(frame.Pix[mouthLine:], rest.Pix[mouthLine:]) {
				t.Fatalf("%s / %s did not move the mouth", id, mouth)
			}
		}
	}
}

func TestTimedMouthSequence(t *testing.T) {
	cues := []Cue{{Closed, 90 * time.Millisecond}, {Open, 140 * time.Millisecond}}
	for _, step := range []struct {
		elapsed int
		mouth   Mouth
		wait    int
	}{
		{-1, Closed, 90}, {0, Closed, 90}, {40, Closed, 50},
		{90, Open, 140}, {229, Open, 1}, {230, Rest, 0}, {1000, Rest, 0},
	} {
		mouth, wait := MouthAt(cues, time.Duration(step.elapsed)*time.Millisecond)
		if mouth != step.mouth || wait != time.Duration(step.wait)*time.Millisecond {
			t.Errorf("at %dms: got %s + %s, expected %s + %dms", step.elapsed, mouth, wait, step.mouth, step.wait)
		}
	}
}

func TestFaceUsesSolidPixelBlocks(t *testing.T) {
	for _, mouth := range []Mouth{Rest, Open} {
		frame := Render(nil, 0, mouth)
		for y := 0; y < Height; y++ {
			for x := 0; x < Width; x++ {
				pixel := frame.RGBAAt(x, y)
				if pixel != rgb(art.Background) && pixel != rgb(art.Foreground) {
					t.Fatalf("%s: blended color at (%d,%d)", mouth, x, y)
				}
				if pixel != frame.RGBAAt(x-x%4, y-y%4) {
					t.Fatalf("%s: partial 4×4 block at (%d,%d)", mouth, x, y)
				}
			}
		}
	}
}
