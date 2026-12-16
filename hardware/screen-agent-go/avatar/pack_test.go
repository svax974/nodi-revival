package avatar

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBundledPackValidates(t *testing.T) {
	pack := mustLoad(t, bundled, "packs/pole_position")
	if pack.ID() != "pole_position" || pack.Name() != "Pole Position" {
		t.Fatalf("identity %q / %q", pack.ID(), pack.Name())
	}
	if Default() != Default() || Default().ID() != DefaultID {
		t.Fatal("Default must return one cached pole_position pack")
	}
}

func TestExpressionCycle(t *testing.T) {
	pack := Default()
	var ids []string
	for _, expression := range pack.Expressions() {
		ids = append(ids, expression.ID)
	}
	if got := strings.Join(ids, " "); got != "reference neutral happy annoyed angry serene" {
		t.Fatalf("expressions %s", got)
	}
	pack.Expressions()[0].ID = "mutated"
	if pack.Expressions()[0].ID != "reference" {
		t.Fatal("Expressions must return a copy")
	}
	if i, ok := pack.ExpressionIndex("happy"); !ok || i != 2 {
		t.Fatalf("happy at %d, %v", i, ok)
	}
	if _, ok := pack.ExpressionIndex("neutre"); ok {
		t.Fatal("old French ids must not resolve")
	}
	if pack.NextExpression(0) != 1 || pack.NextExpression(5) != 0 {
		t.Fatal("NextExpression must advance and wrap")
	}
	if pack.DefaultExpression() != 0 {
		t.Fatal("pole_position opens on reference")
	}
}

func TestMouthTopAndVisemes(t *testing.T) {
	if Default().MouthTop() != 165 {
		t.Fatalf("mouthTop %d", Default().MouthTop())
	}
	custom := packFS(t, "pole_position", func(files map[string]string) {
		replaceIn(t, files, "avatar.json", `"mouthTop": 165`, `"mouthTop": 120`)
	})
	if got := mustLoad(t, custom, "pole_position").MouthTop(); got != 120 {
		t.Fatalf("custom mouthTop %d", got)
	}
	none := packFS(t, "pole_position", func(files map[string]string) {
		replaceIn(t, files, "avatar.json", `"speech": {`, `"ignored": {`)
	})
	if got := mustLoad(t, none, "pole_position").MouthTop(); got != DefaultMouthTop {
		t.Fatalf("absent mouthTop gave %d, expected %d", got, DefaultMouthTop)
	}
	for _, v := range []Viseme{Rest, Closed, Wide, Round, Open} {
		if !Default().ValidViseme(v) {
			t.Fatalf("%s must be valid", v)
		}
	}
	if Default().ValidViseme("ouverte") {
		t.Fatal("unknown viseme accepted")
	}
}

func TestBrokenPacksAreRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		file, old, new string
		want           string
	}{
		"cross-reference":       {"avatar.json", `"defaultExpression": "reference"`, `"defaultExpression": "absent"`, "defaultExpression"},
		"schema version 2":      {"avatar.json", `"schemaVersion": 1`, `"schemaVersion": 2`, "schemaVersion"},
		"schema version unset":  {"avatar.json", `"schemaVersion": 1,`, ``, "schemaVersion"},
		"parent path":           {"avatar.json", `"file": "parts/nose.json"`, `"file": "../nose.json"`, "invalid path"},
		"absolute path":         {"avatar.json", `"file": "parts/nose.json"`, `"file": "/parts/nose.json"`, "invalid path"},
		"id mismatch":           {"avatar.json", `"id": "pole_position"`, `"id": "other_pack"`, "directory"},
		"bad id":                {"avatar.json", `"id": "pole_position"`, `"id": "Pole-Position"`, "invalid pack id"},
		"unknown kind":          {"avatar.json", `"kind": "vector"`, `"kind": "sprites"`, "not supported"},
		"missing license":       {"avatar.json", `"license": "Original`, `"licence": "Original`, "license"},
		"bad theme colour":      {"avatar.json", `"primary": "#FFD23F"`, `"primary": "yellow"`, "theme.primary"},
		"bad canvas colour":     {"avatar.json", `"foreground": "#F0FAED"`, `"foreground": "#F0FAE"`, "colors.foreground"},
		"accent without colour": {"avatar.json", `"file": "parts/nose.json"`, `"file": "parts/nose.json", "color": "accent"`, "accent"},
		"huge grid":             {"avatar.json", `"pixelGrid": 4`, `"pixelGrid": 64`, "pixelGrid"},
		"mouth curve range":     {"avatar.json", `"mouthCurve": 12`, `"mouthCurve": 99`, "mouthCurve"},
		"duplicate expression":  {"avatar.json", `"id": "serene"`, `"id": "angry"`, "duplicate"},
		"canvas too small":      {"avatar.json", `"width": 320`, `"width": 4`, "canvas"},
		"negative mouthTop":     {"avatar.json", `"mouthTop": 165`, `"mouthTop": -1`, "mouthTop"},
		"unknown variant":       {"parts/eyes.json", `"neutral":`, `"neutre":`, "unknown variant"},
		"vertex with 3 values":  {"parts/nose.json", `[[`, `[[1, 2, 3], [`, "[x, y]"},
		"vertex off canvas":     {"parts/nose.json", `[[116, 130]`, `[[116, 999]`, "outside"},
		"missing viseme":        {"parts/mouth.json", `"round":`, `"roundish":`, "unknown variant"},
	} {
		t.Run(name, func(t *testing.T) {
			fsys := packFS(t, "pole_position", func(files map[string]string) {
				replaceIn(t, files, tc.file, tc.old, tc.new)
			})
			_, err := Load(fsys, "pole_position")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected an error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestPolygonAndStructureLimits(t *testing.T) {
	few := packFS(t, "pole_position", func(files map[string]string) {
		files["parts/nose.json"] = `{"default": [[1, 2], [3, 4]]}`
	})
	if _, err := Load(few, "pole_position"); err == nil || !strings.Contains(err.Error(), "vertices") {
		t.Fatalf("two vertices accepted: %v", err)
	}
	many := packFS(t, "pole_position", func(files map[string]string) {
		files["parts/nose.json"] = `{"default": [` + strings.Repeat("[1, 2], ", 64) + `[3, 4]]}`
	})
	if _, err := Load(many, "pole_position"); err == nil || !strings.Contains(err.Error(), "vertices") {
		t.Fatalf("65 vertices accepted: %v", err)
	}
	huge := packFS(t, "pole_position", func(files map[string]string) {
		files["avatar.json"] += strings.Repeat(" ", maxManifestBytes)
	})
	if _, err := Load(huge, "pole_position"); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversized manifest accepted: %v", err)
	}
	bigPart := packFS(t, "pole_position", func(files map[string]string) {
		files["parts/nose.json"] += strings.Repeat(" ", maxPartBytes)
	})
	if _, err := Load(bigPart, "pole_position"); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversized part accepted: %v", err)
	}
	twoMouths := packFS(t, "pole_position", func(files map[string]string) {
		replaceIn(t, files, "avatar.json", `"id": "nose",
        "file": "parts/nose.json"`, `"id": "nose",
        "role": "mouth", "file": "parts/mouth.json"`)
	})
	if _, err := Load(twoMouths, "pole_position"); err == nil || !strings.Contains(err.Error(), "only one") {
		t.Fatalf("two mouth parts accepted: %v", err)
	}
}

func TestProceduralPackIsNotRenderable(t *testing.T) {
	fsys := customPack("orb_scanner", `{
		"schemaVersion": 1, "id": "orb_scanner", "name": "Orb", "license": "own", "kind": "procedural",
		"theme": {"brightness": "dark", "background": "#000000", "surface": "#111111", "primary": "#22AA22",
			"secondary": "#2222AA", "onBackground": "#FFFFFF", "onSurface": "#EEEEEE"},
		"procedural": {"painter": "orb"}}`, nil)
	_, err := Load(fsys, "orb_scanner")
	if !errors.Is(err, ErrNotRenderable) {
		t.Fatalf("expected ErrNotRenderable, got %v", err)
	}
	if !strings.Contains(err.Error(), "orb") {
		t.Fatalf("the painter should be named: %v", err)
	}
}

func TestSoundSlotsAreChecked(t *testing.T) {
	with := func(file string, size int) fs.FS {
		return packFS(t, "pole_position", func(files map[string]string) {
			replaceIn(t, files, "avatar.json", `"sounds": {}`, `"sounds": {"wake": "`+file+`"}`)
			files["sounds/wake.wav"] = strings.Repeat("x", size)
		})
	}
	if _, err := Load(with("sounds/wake.wav", 1000), "pole_position"); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		file string
		size int
		want string
	}{
		"too big":       {"sounds/wake.wav", maxSoundBytes + 1, "exceeds"},
		"missing":       {"sounds/none.wav", 10, "file does not exist"},
		"wrong format":  {"sounds/wake.mp3", 10, ".wav or .ogg"},
		"parent folder": {"../wake.wav", 10, "invalid path"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(with(tc.file, tc.size), "pole_position"); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
		})
	}
}

func TestPackSizeLimit(t *testing.T) {
	fsys := packFS(t, "pole_position", func(files map[string]string) {
		for i := 0; i < 17; i++ {
			files["extra/blob"+string(rune('a'+i))+".bin"] = strings.Repeat("x", 64<<10)
		}
	})
	if _, err := Load(fsys, "pole_position"); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("oversized pack accepted: %v", err)
	}
	withSounds := packFS(t, "pole_position", func(files map[string]string) {
		for i := 0; i < 20; i++ {
			files["sounds/s"+string(rune('a'+i))+".wav"] = strings.Repeat("x", 100<<10)
		}
	})
	if _, err := Load(withSounds, "pole_position"); err != nil {
		t.Fatalf("sounds must not count towards the pack size: %v", err)
	}
}

// writePack copies an in-memory pack into dir/<id> on disk.
func writePack(t *testing.T, dir string, fsys fs.FS, id string) {
	t.Helper()
	err := fs.WalkDir(fsys, id, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(dir, filepath.FromSlash(name))
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSelectChoosesBundledAndDirectoryPacks(t *testing.T) {
	var warnings []string
	warn := func(format string, args ...any) { warnings = append(warnings, format) }
	dir := t.TempDir()
	renamed := packFS(t, "night_drive", func(files map[string]string) {
		replaceIn(t, files, "avatar.json", `"id": "pole_position"`, `"id": "night_drive"`)
		replaceIn(t, files, "avatar.json", `"name": "Pole Position"`, `"name": "Night Drive"`)
	})
	writePack(t, dir, renamed, "night_drive")

	if got := Select("night_drive", dir, warn); got.ID() != "night_drive" || got.Name() != "Night Drive" {
		t.Fatalf("directory pack not loaded: %s", got.ID())
	}
	if got := Select("", "", warn); got != Default() {
		t.Fatal("an empty id selects the default pack")
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	for name, id := range map[string]string{"unknown id": "nothing_here", "invalid id": "../etc"} {
		if got := Select(id, dir, warn); got != Default() {
			t.Fatalf("%s: fallback expected", name)
		}
	}
	if got := Select("nothing_here", "", warn); got != Default() {
		t.Fatal("no avatarDir: fallback expected")
	}
	if got := Select("night_drive", filepath.Join(dir, "missing"), warn); got != Default() {
		t.Fatal("missing avatarDir: fallback expected")
	}
	if len(warnings) != 4 {
		t.Fatalf("expected 4 warnings, got %d: %v", len(warnings), warnings)
	}
}

func TestSelectFallsBackOnInvalidAndProceduralPacks(t *testing.T) {
	var warnings []string
	warn := func(format string, args ...any) { warnings = append(warnings, format) }
	dir := t.TempDir()
	broken := packFS(t, "broken_one", func(files map[string]string) {
		replaceIn(t, files, "avatar.json", `"id": "pole_position"`, `"id": "broken_one"`)
		replaceIn(t, files, "avatar.json", `"schemaVersion": 1`, `"schemaVersion": 2`)
	})
	writePack(t, dir, broken, "broken_one")
	orb := customPack("orb_scanner", `{
		"schemaVersion": 1, "id": "orb_scanner", "name": "Orb", "license": "own", "kind": "procedural",
		"theme": {"brightness": "dark", "background": "#000000", "surface": "#111111", "primary": "#22AA22",
			"secondary": "#2222AA", "onBackground": "#FFFFFF", "onSurface": "#EEEEEE"},
		"procedural": {"painter": "orb"}}`, nil)
	writePack(t, dir, orb, "orb_scanner")
	for _, id := range []string{"broken_one", "orb_scanner"} {
		if Select(id, dir, warn) != Default() {
			t.Fatalf("%s: fallback expected", id)
		}
	}
	if len(warnings) != 2 {
		t.Fatalf("expected a warning per fallback, got %v", warnings)
	}
}
