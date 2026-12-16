//go:build unix

package avatar

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// A FIFO named avatar.json would block a plain open forever, freezing the
// agent's main loop; it must be refused before any open.
func TestFIFOManifestIsRefusedWithoutBlocking(t *testing.T) {
	dir := t.TempDir()
	installNightDrive(t, dir)
	manifest := filepath.Join(dir, "night_drive", "avatar.json")
	if err := os.Remove(manifest); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(manifest, 0o600); err != nil {
		t.Skipf("mkfifo unavailable: %v", err)
	}
	_, err := lookupWithin(t, "night_drive", dir)
	requireUnsafe(t, err)
}

func TestFIFOPartIsRefusedWithoutBlocking(t *testing.T) {
	dir := t.TempDir()
	installNightDrive(t, dir)
	if err := syscall.Mkfifo(filepath.Join(dir, "night_drive", "extra.json"), 0o600); err != nil {
		t.Skipf("mkfifo unavailable: %v", err)
	}
	_, err := lookupWithin(t, "night_drive", dir)
	requireUnsafe(t, err)
}
