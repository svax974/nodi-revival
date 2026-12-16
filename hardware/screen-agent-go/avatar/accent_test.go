package avatar

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"
)

// withAccent loads the bundled pack with its accent section replaced by the
// given JSON ("" removes it).
func withAccent(t *testing.T, accent string) (*Pack, error) {
	t.Helper()
	fsys := packFS(t, "pole_position", func(files map[string]string) {
		var m map[string]json.RawMessage
		if err := json.Unmarshal([]byte(files["avatar.json"]), &m); err != nil {
			t.Fatal(err)
		}
		delete(m, "accent")
		if accent != "" {
			m["accent"] = json.RawMessage(accent)
		}
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		files["avatar.json"] = string(raw)
	})
	return Load(fsys, "pole_position")
}

func TestBundledAccentIsABlink(t *testing.T) {
	accent, ok := Default().Accent()
	if !ok || accent.Min != 3500*time.Millisecond || accent.Max != 7500*time.Millisecond {
		t.Fatalf("accent %+v, %v", accent, ok)
	}
	if len(accent.Frames) != 1 || accent.Frames[0].Duration != 120*time.Millisecond ||
		accent.Frames[0].Overrides["eyes"] != "serene" || len(accent.Frames[0].Overrides) != 1 {
		t.Fatalf("frames %+v", accent.Frames)
	}
	accent.Frames[0].Overrides["eyes"] = "mutated"
	again, _ := Default().Accent()
	if again.Frames[0].Overrides["eyes"] != "serene" {
		t.Fatal("Accent must return a copy")
	}
}

func TestPackWithoutAccentStaysStill(t *testing.T) {
	pack, err := withAccent(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := pack.Accent(); ok {
		t.Fatal("a pack without accent must report none")
	}
}

func TestAccentValidation(t *testing.T) {
	const gap = `"everyMs": [2000, 4000]`
	frame := func(ms, variants string) string { return `{"ms": ` + ms + `, "variants": ` + variants + `}` }
	eyes := `{"eyes": "serene"}`
	valid := func(frames string) string { return `{` + gap + `, "frames": ` + frames + `}` }
	for name, tc := range map[string]struct{ accent, want string }{
		"gap below minimum":      {`{"everyMs": [1000, 4000], "frames": [` + frame("100", eyes) + `]}`, "everyMs"},
		"gap above maximum":      {`{"everyMs": [2000, 61000], "frames": [` + frame("100", eyes) + `]}`, "everyMs"},
		"min above max":          {`{"everyMs": [5000, 2000], "frames": [` + frame("100", eyes) + `]}`, "above max"},
		"one bound only":         {`{"everyMs": [2000], "frames": [` + frame("100", eyes) + `]}`, "everyMs"},
		"gap missing":            {`{"frames": [` + frame("100", eyes) + `]}`, "everyMs"},
		"no frames":              {`{` + gap + `}`, "frames"},
		"empty frames":           {valid(`[]`), "frames"},
		"nine frames":            {valid(`[` + strings.Repeat(frame("30", eyes)+",", 8) + frame("30", eyes) + `]`), "frames"},
		"frame too short":        {valid(`[` + frame("29", eyes) + `]`), "outside"},
		"frame too long":         {valid(`[` + frame("501", eyes) + `]`), "outside"},
		"total above a second":   {valid(`[` + frame("400", eyes) + `,` + frame("400", eyes) + `,` + frame("201", eyes) + `]`), "in total"},
		"unknown part":           {valid(`[` + frame("100", `{"ears": "serene"}`) + `]`), "unknown part"},
		"unknown variant":        {valid(`[` + frame("100", `{"eyes": "furious"}`) + `]`), "neither an expression"},
		"no part named":          {valid(`[` + frame("100", `{}`) + `]`), "at least one part"},
		"effect on a vector":     {`{` + gap + `, "effect": "ripple", "frames": [` + frame("100", eyes) + `]}`, "procedural"},
		"duration on a vector":   {`{` + gap + `, "durationMs": 700, "frames": [` + frame("100", eyes) + `]}`, "procedural"},
		"total of exactly 1000":  {valid(`[` + frame("500", eyes) + `,` + frame("500", eyes) + `]`), ""},
		"default is a variant":   {valid(`[` + frame("100", `{"eyes": "default", "mouth": "happy"}`) + `]`), ""},
		"eight frames of 30 ms":  {valid(`[` + strings.Repeat(frame("30", eyes)+",", 7) + frame("30", eyes) + `]`), ""},
		"bounds of the gap":      {`{"everyMs": [1500, 60000], "frames": [` + frame("30", eyes) + `]}`, ""},
		"identical min and max":  {`{"everyMs": [3000, 3000], "frames": [` + frame("30", eyes) + `]}`, ""},
		"frame of exactly 500ms": {valid(`[` + frame("500", eyes) + `]`), ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := withAccent(t, tc.accent)
			switch {
			case tc.want == "" && err != nil:
				t.Fatalf("valid accent refused: %v", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Fatalf("expected an error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func proceduralPack(accent string) (fs.FS, string) {
	manifest := `{"schemaVersion": 1, "id": "orb_test", "name": "Orb", "license": "own", "kind": "procedural",
		"theme": {"brightness": "dark", "background": "#010203", "surface": "#111111", "primary": "#22AA22",
			"secondary": "#2222AA", "onBackground": "#FFFFFF", "onSurface": "#EEEEEE"},
		"procedural": {"painter": "orb"}` + accent + `}`
	return customPack("orb_test", manifest, nil), "orb_test"
}

func TestProceduralAccentValidation(t *testing.T) {
	for name, tc := range map[string]struct{ accent, want string }{
		"valid effect":        {`, "accent": {"everyMs": [6000, 14000], "effect": "flare", "durationMs": 700}`, "not renderable"},
		"default duration":    {`, "accent": {"everyMs": [6000, 14000], "effect": "sweep"}`, "not renderable"},
		"no accent":           {``, "not renderable"},
		"unknown effect":      {`, "accent": {"everyMs": [6000, 14000], "effect": "spin"}`, "effect"},
		"missing effect":      {`, "accent": {"everyMs": [6000, 14000]}`, "effect"},
		"duration too short":  {`, "accent": {"everyMs": [6000, 14000], "effect": "ripple", "durationMs": 99}`, "durationMs"},
		"duration too long":   {`, "accent": {"everyMs": [6000, 14000], "effect": "ripple", "durationMs": 1001}`, "durationMs"},
		"frames on a painter": {`, "accent": {"everyMs": [6000, 14000], "effect": "ripple", "frames": [{"ms": 100, "variants": {"a": "b"}}]}`, "vector packs"},
		"gap out of range":    {`, "accent": {"everyMs": [100, 14000], "effect": "ripple"}`, "everyMs"},
	} {
		t.Run(name, func(t *testing.T) {
			fsys, id := proceduralPack(tc.accent)
			_, err := Load(fsys, id)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected an error containing %q, got %v", tc.want, err)
			}
			if tc.want == "not renderable" && !errors.Is(err, ErrNotRenderable) {
				t.Fatalf("a valid procedural pack must wrap ErrNotRenderable: %v", err)
			}
		})
	}
}

func TestRenderWithOverrides(t *testing.T) {
	pack := Default()
	neutral, _ := pack.ExpressionIndex("neutral")
	serene, _ := pack.ExpressionIndex("serene")
	base := pack.Render(nil, neutral, Rest)
	blink := Overrides{"eyes": "serene"}

	if !bytes.Equal(pack.RenderWith(nil, neutral, Rest, nil).Pix, base.Pix) {
		t.Fatal("no override must equal Render")
	}
	if !bytes.Equal(pack.RenderWith(nil, neutral, Rest, Overrides{}).Pix, base.Pix) {
		t.Fatal("an empty override must equal Render")
	}
	if !bytes.Equal(pack.RenderWith(nil, neutral, Rest, Overrides{"eyes": "neutral"}).Pix, base.Pix) {
		t.Fatal("an override equal to the current variant must render the identical frame")
	}
	if !bytes.Equal(pack.RenderWith(nil, serene, Rest, blink).Pix, pack.Render(nil, serene, Rest).Pix) {
		t.Fatal("blinking while already serene must change nothing")
	}
	blinked := pack.RenderWith(nil, neutral, Rest, blink)
	if bytes.Equal(blinked.Pix, base.Pix) {
		t.Fatal("the blink must change the frame")
	}
	// Only the eyes move: every row above the nose and below the eyes is as before.
	changed := 0
	for y := 0; y < Height; y++ {
		row := y * blinked.Stride
		if !bytes.Equal(blinked.Pix[row:row+Width*4], base.Pix[row:row+Width*4]) {
			changed++
		}
	}
	if changed == 0 || changed > Height/3 {
		t.Fatalf("the blink changed %d rows, expected only the eye band", changed)
	}
	if !bytes.Equal(pack.RenderWith(nil, neutral, Rest, Overrides{"mouth": "default"}).Pix, base.Pix) {
		t.Fatal("default on the mouth must leave it unchanged")
	}
	if bytes.Equal(pack.RenderWith(nil, neutral, Rest, Overrides{"mouth": "happy"}).Pix, base.Pix) {
		t.Fatal("a mouth override must pick that expression's resting mouth")
	}
	if !bytes.Equal(pack.RenderWith(nil, neutral, Rest, Overrides{"ears": "serene"}).Pix, base.Pix) {
		t.Fatal("an override naming no part must be ignored")
	}
}
