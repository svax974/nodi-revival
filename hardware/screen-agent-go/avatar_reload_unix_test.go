//go:build unix

package main

import (
	"fmt"
	"syscall"
	"testing"
	"time"

	"nodi/screen-agent-go/avatar"
)

// A FIFO named avatar.json must not block the main loop: the refresh returns
// promptly and the previous pack stays.
func TestTrackerKeepsThePackWhenTheManifestBecomesAFIFO(t *testing.T) {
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
	swapManifest(t, dir, func(manifest string) {
		if err := syscall.Mkfifo(manifest, 0o600); err != nil {
			t.Skipf("mkfifo unavailable: %v", err)
		}
	})
	done := make(chan bool, 1)
	go func() { _, changed := tracker.Refresh("night_drive"); done <- changed }()
	select {
	case changed := <-done:
		if changed || tracker.current != pack {
			t.Fatal("a FIFO manifest must leave the pack on screen untouched")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Refresh blocked on a FIFO")
	}
}
