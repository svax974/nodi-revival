package avatar

import (
	"errors"
	"io/fs"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0}, {"1.0.1", "1.0.0", 1}, {"1.0.0", "1.1.0", -1}, {"2.0.0", "1.9.9", 1},
		{"1.10.0", "1.9.0", 1}, {"", "0.0.0", 0}, {"", "1.0.0", -1}, {"garbage", "0.0.1", -1}, {"1.2", "1.2.0", -1},
	} {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestValidIDAndPackVersion(t *testing.T) {
	if !ValidID("night_drive") || ValidID("") || ValidID("../x") || ValidID("A") {
		t.Fatal("ValidID must follow the standard's id pattern")
	}
	if Default().Version() != "1.0.0" {
		t.Fatalf("bundled version %q", Default().Version())
	}
}

// installedDefault writes a pole_position copy with the given version into a
// fresh directory and returns it.
func installedDefault(t *testing.T, version string) string {
	t.Helper()
	dir := t.TempDir()
	fsys := packFS(t, DefaultID, func(files map[string]string) {
		replaceIn(t, files, "avatar.json", `"version": "1.0.0"`, `"version": "`+version+`"`)
	})
	writePack(t, dir, fsys, DefaultID)
	return dir
}

func TestLookupPrecedenceBetweenBundledAndInstalled(t *testing.T) {
	if got, err := Lookup(DefaultID, installedDefault(t, "1.1.0")); err != nil || got.Version() != "1.1.0" || got == Default() {
		t.Fatalf("a higher installed version must win: %v, %v", got, err)
	}
	for name, version := range map[string]string{"equal": "1.0.0", "lower": "0.9.0"} {
		if got, err := Lookup(DefaultID, installedDefault(t, version)); err != nil || got != Default() {
			t.Fatalf("%s installed version: the bundled pack must win (%v)", name, err)
		}
	}
	broken := t.TempDir()
	writePack(t, broken, packFS(t, DefaultID, func(files map[string]string) {
		replaceIn(t, files, "avatar.json", `"schemaVersion": 1`, `"schemaVersion": 2`)
	}), DefaultID)
	if got, err := Lookup(DefaultID, broken); err != nil || got != Default() {
		t.Fatalf("an invalid installed copy of a bundled id is ignored: %v", err)
	}
	if got, err := Lookup(DefaultID, ""); err != nil || got != Default() {
		t.Fatal("no directory: the bundled pack")
	}
}

func TestLookupDistinguishesMissingFromInvalid(t *testing.T) {
	dir := t.TempDir()
	if _, err := Lookup("nothing_here", dir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a missing pack must wrap fs.ErrNotExist: %v", err)
	}
	if _, err := Lookup("nothing_here", ""); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("no directory and unknown id: %v", err)
	}
	if _, err := Lookup("nothing_here", dir+"/missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a missing directory: %v", err)
	}
	if _, err := Lookup("../etc", dir); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("an invalid id is an error, not a missing pack: %v", err)
	}
	orb := customPack("orb_scanner", `{
		"schemaVersion": 1, "id": "orb_scanner", "name": "Orb", "license": "own", "kind": "procedural",
		"theme": {"brightness": "dark", "background": "#000000", "surface": "#111111", "primary": "#22AA22",
			"secondary": "#2222AA", "onBackground": "#FFFFFF", "onSurface": "#EEEEEE"},
		"procedural": {"painter": "orb"}}`, nil)
	writePack(t, dir, orb, "orb_scanner")
	if _, err := Lookup("orb_scanner", dir); !errors.Is(err, ErrNotRenderable) || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a procedural pack exists but is not renderable: %v", err)
	}
}
