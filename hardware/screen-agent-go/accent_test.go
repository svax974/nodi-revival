package main

import (
	"testing"
	"time"

	"nodi/screen-agent-go/avatar"
)

var t0 = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

// testAccent waits 2 to 4 s, then shows two frames of 100 ms and 50 ms.
func testAccent() avatar.Accent {
	return avatar.Accent{
		Min: 2 * time.Second, Max: 4 * time.Second,
		Frames: []avatar.AccentFrame{
			{Duration: 100 * time.Millisecond, Overrides: avatar.Overrides{"eyes": "serene"}},
			{Duration: 50 * time.Millisecond, Overrides: avatar.Overrides{"eyes": "default"}},
		},
	}
}

func latest(n int64) int64   { return n - 1 }
func earliest(n int64) int64 { return 0 }

func TestAccentRunsItsFramesThenWaitsAgain(t *testing.T) {
	c := newAccentClock(testAccent(), latest)
	if next := c.Sync(t0, true, 0); next != t0.Add(4*time.Second) || c.Frame() != 0 || c.Overrides() != nil {
		t.Fatalf("armed for %v, frame %d", next, c.Frame())
	}
	start := t0.Add(4 * time.Second)
	if next := c.Advance(start); next != start.Add(100*time.Millisecond) || c.Frame() != 1 || c.Overrides()["eyes"] != "serene" {
		t.Fatalf("first frame: next %v, frame %d, %v", next, c.Frame(), c.Overrides())
	}
	if next := c.Advance(start.Add(100 * time.Millisecond)); next != start.Add(150*time.Millisecond) || c.Frame() != 2 || c.Overrides()["eyes"] != "default" {
		t.Fatalf("second frame: next %v, frame %d", next, c.Frame())
	}
	end := start.Add(150 * time.Millisecond)
	if next := c.Advance(end); next != end.Add(4*time.Second) || c.Frame() != 0 || c.Overrides() != nil {
		t.Fatalf("after the accent: next %v, frame %d", next, c.Frame())
	}
}

func TestAccentPauseIsDrawnInTheConfiguredRange(t *testing.T) {
	var asked []int64
	c := newAccentClock(testAccent(), func(n int64) int64 { asked = append(asked, n); return 0 })
	if next := c.Sync(t0, true, 0); next != t0.Add(2*time.Second) {
		t.Fatalf("lowest draw: %v", next)
	}
	if len(asked) != 1 || asked[0] != int64(2*time.Second)+1 {
		t.Fatalf("the draw must cover [0, max-min] inclusive: %v", asked)
	}
	c = newAccentClock(testAccent(), latest)
	if next := c.Sync(t0, true, 0); next != t0.Add(4*time.Second) {
		t.Fatalf("highest draw: %v", next)
	}
}

func TestAccentSyncIsIdempotentWhileNothingChanges(t *testing.T) {
	draws := 0
	c := newAccentClock(testAccent(), func(n int64) int64 { draws++; return n / 2 })
	first := c.Sync(t0, true, 3)
	for i := 1; i <= 20; i++ {
		if got := c.Sync(t0.Add(time.Duration(i)*100*time.Millisecond), true, 3); got != first {
			t.Fatalf("Sync moved the deadline from %v to %v", first, got)
		}
	}
	if draws != 1 {
		t.Fatalf("%d random draws for one pause", draws)
	}
}

func TestAccentIsCancelledByDisallowingAndRestartsFresh(t *testing.T) {
	c := newAccentClock(testAccent(), earliest)
	c.Sync(t0, true, 0)
	c.Advance(t0.Add(2 * time.Second))
	if c.Frame() != 1 {
		t.Fatal("accent did not start")
	}
	if next := c.Sync(t0.Add(2050*time.Millisecond), false, 0); !next.IsZero() || c.Frame() != 0 || c.Overrides() != nil {
		t.Fatalf("not allowed must stop the clock: %v, frame %d", next, c.Frame())
	}
	if got := c.Advance(t0.Add(time.Hour)); !got.IsZero() || c.Frame() != 0 {
		t.Fatal("a stopped clock must not run")
	}
	resume := t0.Add(10 * time.Second)
	if next := c.Sync(resume, true, 0); next != resume.Add(2*time.Second) {
		t.Fatalf("restart waits a whole pause: %v", next)
	}
}

func TestAccentIsCancelledByAnExpressionChange(t *testing.T) {
	c := newAccentClock(testAccent(), earliest)
	c.Sync(t0, true, 0)
	c.Advance(t0.Add(2 * time.Second))
	now := t0.Add(2020 * time.Millisecond)
	if next := c.Sync(now, true, 4); next != now.Add(2*time.Second) || c.Frame() != 0 {
		t.Fatalf("expression change: next %v, frame %d", next, c.Frame())
	}
}

func TestLateAdvanceCatchesUpWithoutLooping(t *testing.T) {
	c := newAccentClock(testAccent(), earliest)
	c.Sync(t0, true, 0)
	now := t0.Add(time.Minute)
	next := c.Advance(now)
	if !next.After(now) {
		t.Fatalf("next %v is not after now %v", next, now)
	}
}

func TestNilAccentClockDoesNothing(t *testing.T) {
	var c *accentClock
	if !c.Sync(t0, true, 0).IsZero() || !c.Advance(t0).IsZero() || c.Frame() != 0 || c.Overrides() != nil {
		t.Fatal("a pack without accent must stay still")
	}
}

func TestTimerSlot(t *testing.T) {
	var s timerSlot
	if s.C != nil {
		t.Fatal("a new slot must not fire")
	}
	s.SetAt(t0, t0.Add(time.Second)) // already due
	select {
	case <-s.C:
	case <-time.After(time.Second):
		t.Fatal("a past instant must fire at once")
	}
	s.SetAt(t0.Add(time.Hour), t0)
	select {
	case <-s.C:
		t.Fatal("fired early")
	case <-time.After(10 * time.Millisecond):
	}
	s.SetAt(time.Time{}, t0)
	if s.C != nil {
		t.Fatal("the zero time must stop the slot")
	}
	s.Stop()
}
