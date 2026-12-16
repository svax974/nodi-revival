package avatar

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// installNightDrive writes a valid pack night_drive into dir.
func installNightDrive(t *testing.T, dir string) {
	t.Helper()
	writePack(t, dir, packFS(t, "night_drive", func(files map[string]string) {
		replaceIn(t, files, "avatar.json", `"id": "pole_position"`, `"id": "night_drive"`)
	}), "night_drive")
}

// lookupWithin fails the test instead of hanging when the loader blocks.
func lookupWithin(t *testing.T, id, dir string) (*Pack, error) {
	t.Helper()
	type result struct {
		pack *Pack
		err  error
	}
	done := make(chan result, 1)
	go func() { p, err := Lookup(id, dir); done <- result{p, err} }()
	select {
	case r := <-done:
		return r.pack, r.err
	case <-time.After(5 * time.Second):
		t.Fatal("Lookup blocked on a non-regular file")
		return nil, nil
	}
}

func requireUnsafe(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, ErrUnsafeEntry) || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected ErrUnsafeEntry (and not ErrNotExist, which would mean a removed pack): %v", err)
	}
}

func TestInstalledPackLoadsThroughTheConfinedReader(t *testing.T) {
	dir := t.TempDir()
	installNightDrive(t, dir)
	pack, err := lookupWithin(t, "night_drive", dir)
	if err != nil || pack.ID() != "night_drive" || pack.Version() != "1.0.0" {
		t.Fatalf("a normal pack must load: %v %v", pack, err)
	}
}

func TestSymlinkedManifestIsRefused(t *testing.T) {
	dir := t.TempDir()
	installNightDrive(t, dir)
	manifest := filepath.Join(dir, "night_drive", "avatar.json")
	real := filepath.Join(dir, "elsewhere.json")
	if err := os.Rename(manifest, real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, manifest); err != nil {
		t.Skipf("no symlinks on this platform: %v", err)
	}
	_, err := lookupWithin(t, "night_drive", dir)
	requireUnsafe(t, err)
}

func TestSymlinkedPackDirectoryIsRefused(t *testing.T) {
	dir := t.TempDir()
	installNightDrive(t, dir)
	if err := os.Rename(filepath.Join(dir, "night_drive"), filepath.Join(dir, "real_copy")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "real_copy"), filepath.Join(dir, "night_drive")); err != nil {
		t.Skipf("no symlinks on this platform: %v", err)
	}
	_, err := lookupWithin(t, "night_drive", dir)
	requireUnsafe(t, err)
}

func TestSymlinkedPackDirectoryOutsideTheRootIsRefused(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	installNightDrive(t, outside)
	if err := os.Symlink(filepath.Join(outside, "night_drive"), filepath.Join(dir, "night_drive")); err != nil {
		t.Skipf("no symlinks on this platform: %v", err)
	}
	_, err := lookupWithin(t, "night_drive", dir)
	requireUnsafe(t, err)
}

func TestSymlinkInsideAPackIsRefused(t *testing.T) {
	dir := t.TempDir()
	installNightDrive(t, dir)
	pack := filepath.Join(dir, "night_drive")
	part := filepath.Join("parts", "eyes.json")
	real := filepath.Join(dir, "elsewhere.json")
	if err := os.Rename(filepath.Join(pack, part), real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(pack, part)); err != nil {
		t.Skipf("no symlinks on this platform: %v", err)
	}
	_, err := lookupWithin(t, "night_drive", dir)
	requireUnsafe(t, err)
}

func TestUnsafeInstalledCopyOfABundledIdIsIgnored(t *testing.T) {
	dir := t.TempDir()
	real := t.TempDir()
	writePack(t, real, packFS(t, DefaultID, func(files map[string]string) {
		replaceIn(t, files, "avatar.json", `"version": "1.0.0"`, `"version": "9.0.0"`)
	}), DefaultID)
	if err := os.Symlink(filepath.Join(real, DefaultID), filepath.Join(dir, DefaultID)); err != nil {
		t.Skipf("no symlinks on this platform: %v", err)
	}
	if got, err := lookupWithin(t, DefaultID, dir); err != nil || got != Default() {
		t.Fatalf("a symlinked copy must never win over the bundled pack: %v %v", got, err)
	}
}

func TestRegularFSRefusesPathsOutsideAndUnsafeNames(t *testing.T) {
	dir := t.TempDir()
	root, err := openInstalled(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	fsys := regularFS{root}
	for _, name := range []string{"../x", "/etc/passwd", "a/../b", ""} {
		if _, err := fsys.Open(name); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Open(%q): %v, expected fs.ErrInvalid", name, err)
		}
	}
	if _, err := fsys.Stat("absent"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing entry must wrap fs.ErrNotExist: %v", err)
	}
}
