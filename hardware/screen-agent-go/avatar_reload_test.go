package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nodi/screen-agent-go/avatar"
	"nodi/screen-agent-go/avatarlink"
)

func TestReloadNeededOnlyWhenIDOrDirectoryChanged(t *testing.T) {
	base := avatarKey{"aurora", "dir:1"}
	for name, tc := range map[string]struct {
		wanted avatarKey
		reload bool
	}{
		"nothing changed":   {base, false},
		"another id":        {avatarKey{"night_drive", "dir:1"}, true},
		"new version":       {avatarKey{"aurora", "dir:2"}, true},
		"pack removed":      {avatarKey{"aurora", ""}, true},
		"installed after":   {avatarKey{"night_drive", "dir:3"}, true},
		"same empty stamps": {avatarKey{"aurora", "dir:1"}, false},
	} {
		if got := reloadNeeded(base, tc.wanted); got != tc.reload {
			t.Errorf("%s: reloadNeeded = %v, want %v", name, got, tc.reload)
		}
	}
}

func TestAvatarStampFollowsTheInstalledPack(t *testing.T) {
	dir := t.TempDir()
	if avatarStamp(dir, "aurora") != "" || avatarStamp("", "aurora") != "" || avatarStamp(dir, "../x") != "" {
		t.Fatal("no pack, no directory or an invalid id must give an empty stamp")
	}
	pack := filepath.Join(dir, "aurora")
	if err := os.Mkdir(pack, 0o755); err != nil {
		t.Fatal(err)
	}
	empty := avatarStamp(dir, "aurora")
	if empty == "" {
		t.Fatal("a directory without manifest still has a stamp")
	}
	manifest := filepath.Join(pack, "avatar.json")
	if err := os.WriteFile(manifest, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	first := avatarStamp(dir, "aurora")
	if first == empty {
		t.Fatal("adding the manifest must change the stamp")
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(manifest, later, later); err != nil {
		t.Fatal(err)
	}
	if avatarStamp(dir, "aurora") == first {
		t.Fatal("a new manifest modification time must change the stamp")
	}
}

// fakeLookup serves packs from a map; a missing id is "not found".
type fakeLookup struct {
	packs  map[string]*avatar.Pack
	errs   map[string]error
	stamps map[string]string
	calls  int
}

func (f *fakeLookup) lookup(id, _ string) (*avatar.Pack, error) {
	f.calls++
	if err, ok := f.errs[id]; ok {
		return nil, err
	}
	if pack, ok := f.packs[id]; ok {
		return pack, nil
	}
	return nil, fmt.Errorf("pack %s: %w", id, fs.ErrNotExist)
}
func (f *fakeLookup) stamp(_, id string) string { return f.stamps[id] }

func newTracker(f *fakeLookup, logs *[]string) *avatarTracker {
	tracker := newAvatarTracker("/avatars", "", avatar.Default(), func(format string, args ...any) {
		*logs = append(*logs, fmt.Sprintf(format, args...))
	})
	tracker.lookup, tracker.stamp = f.lookup, f.stamp
	tracker.shown = avatarKey{avatar.DefaultID, ""}
	return tracker
}

func TestTrackerSwitchesWhenTheChoiceOrThePackChanges(t *testing.T) {
	night := loadNightDrive(t)
	night2 := loadNightDrive(t)
	f := &fakeLookup{packs: map[string]*avatar.Pack{"pole_position": avatar.Default(), "night_drive": night}, stamps: map[string]string{"night_drive": "v1"}}
	var logs []string
	tracker := newTracker(f, &logs)

	if _, changed := tracker.Refresh(""); changed || f.calls != 0 {
		t.Fatalf("unchanged choice must not look anything up (calls %d)", f.calls)
	}
	if pack, changed := tracker.Refresh("night_drive"); !changed || pack != night {
		t.Fatal("a new choice must switch to its pack")
	}
	if _, changed := tracker.Refresh("night_drive"); changed {
		t.Fatal("the same choice and stamp must not switch again")
	}
	f.packs["night_drive"], f.stamps["night_drive"] = night2, "v2"
	if pack, changed := tracker.Refresh("night_drive"); !changed || pack != night2 {
		t.Fatal("a new version of the active pack must be picked up")
	}
	if pack, changed := tracker.Refresh("pole_position"); !changed || pack != avatar.Default() {
		t.Fatal("choosing the default must show it")
	}
	if len(logs) != 0 {
		t.Fatalf("no failure expected, logged %v", logs)
	}
}

func TestInvalidReplacementKeepsThePreviousPackAndLogsOnce(t *testing.T) {
	night := loadNightDrive(t)
	f := &fakeLookup{packs: map[string]*avatar.Pack{"night_drive": night}, stamps: map[string]string{"night_drive": "v1"}, errs: map[string]error{}}
	var logs []string
	tracker := newTracker(f, &logs)
	if _, changed := tracker.Refresh("night_drive"); !changed {
		t.Fatal("setup: night_drive must load")
	}

	// The pack on disk becomes invalid, then the cockpit asks for a broken one.
	f.errs["night_drive"], f.stamps["night_drive"] = errors.New("parts/eyes.json: unknown variant"), "v2"
	for i := 0; i < 3; i++ {
		if pack, changed := tracker.Refresh("night_drive"); changed || pack != nil {
			t.Fatal("an invalid replacement must keep the pack on screen")
		}
	}
	f.errs["broken"], f.stamps["broken"] = fmt.Errorf("pack broken: %w", avatar.ErrNotRenderable), "b1"
	if _, changed := tracker.Refresh("broken"); changed {
		t.Fatal("a pack that cannot be rendered must keep the current one")
	}
	if tracker.current != night {
		t.Fatal("the tracker must still hold the previous pack")
	}
	if len(logs) != 2 || !strings.Contains(logs[0], "keeping night_drive") || !strings.Contains(logs[1], `"broken"`) {
		t.Fatalf("each cause must be logged once: %v", logs)
	}
	// Fixing the pack (a new stamp) is picked up.
	delete(f.errs, "night_drive")
	f.stamps["night_drive"] = "v3"
	if pack, changed := tracker.Refresh("night_drive"); changed || pack != nil {
		t.Fatal("the same pack object must not trigger a switch")
	}
	if tracker.shown.stamp != "v3" {
		t.Fatal("the new stamp must be recorded")
	}
}

func TestRemovedPackFallsBackToTheDefault(t *testing.T) {
	night := loadNightDrive(t)
	f := &fakeLookup{packs: map[string]*avatar.Pack{"night_drive": night}, stamps: map[string]string{"night_drive": "v1"}}
	var logs []string
	tracker := newTracker(f, &logs)
	tracker.Refresh("night_drive")
	f.stamps["night_drive"] = ""
	delete(f.packs, "night_drive")
	if pack, changed := tracker.Refresh("night_drive"); !changed || pack != avatar.Default() {
		t.Fatal("a pack removed from the directory must give way to the default")
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "not available") {
		t.Fatalf("expected one log line, got %v", logs)
	}
}

func TestTrackerOnARealDirectoryKeepsTheOldPackWhenTheNewOneIsBroken(t *testing.T) {
	dir := t.TempDir()
	writeNightDrive(t, dir, "1.0.0")
	var logs []string
	tracker := newAvatarTracker(dir, "pole_position", avatar.Default(), func(format string, args ...any) {
		logs = append(logs, fmt.Sprintf(format, args...))
	})
	pack, changed := tracker.Refresh("night_drive")
	if !changed || pack.ID() != "night_drive" || pack.Version() != "1.0.0" {
		t.Fatalf("install not picked up: %v %v", pack, changed)
	}
	// Overwrite the manifest with something the validator refuses.
	manifest := filepath.Join(dir, "night_drive", "avatar.json")
	if err := os.WriteFile(manifest, []byte(`{"schemaVersion": 2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(manifest, later, later)
	if _, changed := tracker.Refresh("night_drive"); changed {
		t.Fatal("a broken replacement must not replace the pack on screen")
	}
	if tracker.current != pack || len(logs) != 1 {
		t.Fatalf("expected the old pack and one log line, got %v", logs)
	}
}

func TestSwitchAvatarReopensOnTheDefaultExpressionOrResolvesTheLinkState(t *testing.T) {
	ui := newUI(time.Now())
	live := newLiveFace(avatar.Default())
	night := loadNightDrive(t)
	ui.Expression = 3
	switchAvatar(&ui, live, night)
	if ui.Avatar != night || live.pack != night || ui.Expression != night.DefaultExpression() {
		t.Fatal("switching must update the UI and the live face")
	}
	mood := avatar.Mood("happy")
	live.Apply(&ui, avatarlink.Update{Mood: &mood}, time.Now())
	want := avatar.ResolveExpression(night, live.state, live.mood)
	switchAvatar(&ui, live, avatar.Default())
	if got := avatar.ResolveExpression(avatar.Default(), live.state, live.mood); ui.Expression != got {
		t.Fatalf("while live the expression follows the link: %d, want %d (was %d)", ui.Expression, got, want)
	}
}

// writeNightDrive copies the bundled pole_position pack into dir/night_drive
// with another id, name and version, like the catalogue install would.
func writeNightDrive(t *testing.T, dir, version string) {
	t.Helper()
	source := filepath.Join("avatar", "packs", "pole_position")
	target := filepath.Join(dir, "night_drive")
	err := filepath.WalkDir(source, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(source, name)
		if entry.IsDir() {
			return os.MkdirAll(filepath.Join(target, rel), 0o755)
		}
		raw, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if rel == "avatar.json" {
			text := strings.NewReplacer(`"id": "pole_position"`, `"id": "night_drive"`,
				`"name": "Pole Position"`, `"name": "Night Drive"`,
				`"version": "1.0.0"`, `"version": "`+version+`"`).Replace(string(raw))
			raw = []byte(text)
		}
		return os.WriteFile(filepath.Join(target, rel), raw, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func loadNightDrive(t *testing.T) *avatar.Pack {
	t.Helper()
	dir := t.TempDir()
	writeNightDrive(t, dir, "1.0.0")
	pack, err := avatar.Lookup("night_drive", dir)
	if err != nil {
		t.Fatal(err)
	}
	return pack
}

// swapManifest replaces night_drive's avatar.json with whatever replace makes
// of its path, and makes the change visible to the tracker's fingerprint.
func swapManifest(t *testing.T, dir string, replace func(manifest string)) {
	t.Helper()
	manifest := filepath.Join(dir, "night_drive", "avatar.json")
	if err := os.Remove(manifest); err != nil {
		t.Fatal(err)
	}
	replace(manifest)
	later := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(filepath.Join(dir, "night_drive"), later, later)
}

func TestTrackerKeepsThePackWhenTheManifestBecomesASymlink(t *testing.T) {
	dir := t.TempDir()
	writeNightDrive(t, dir, "1.0.0")
	var logs []string
	tracker := newAvatarTracker(dir, "pole_position", avatar.Default(), func(format string, args ...any) {
		logs = append(logs, fmt.Sprintf(format, args...))
	})
	pack, changed := tracker.Refresh("night_drive")
	if !changed {
		t.Fatal("install not picked up")
	}
	target := filepath.Join(t.TempDir(), "other.json")
	if err := os.WriteFile(target, []byte(`{"schemaVersion": 1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	swapManifest(t, dir, func(manifest string) {
		if err := os.Symlink(target, manifest); err != nil {
			t.Skipf("no symlinks: %v", err)
		}
	})
	if _, changed := tracker.Refresh("night_drive"); changed || tracker.current != pack {
		t.Fatal("a symlinked manifest must leave the pack on screen untouched")
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "not usable") {
		t.Fatalf("expected one log line, got %v", logs)
	}
}
