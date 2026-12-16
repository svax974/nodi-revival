package main

import (
	"time"

	"nodi/screen-agent-go/avatar"
)

// accentClock schedules the accents of a pack (docs/AVATAR_STANDARD.md, 5a). It
// is a pure state machine over an injected clock and random source: the event
// loop owns one timer set to Next(), so a resting face costs no frame and no
// ticker between accents.
type accentClock struct {
	accent     avatar.Accent
	random     func(n int64) int64 // uniform in [0, n)
	armed      bool
	expression int
	frame      int       // running frame, -1 while waiting
	next       time.Time // start of the next accent, or end of the running frame
}

// A nil *accentClock is a pack without accent: every method does nothing.
func newAccentClock(accent avatar.Accent, random func(n int64) int64) *accentClock {
	return &accentClock{accent: accent, random: random, frame: -1}
}

// Sync tells the clock whether an accent may run at now (face visible, awake,
// resting, state idle or listening) and which expression is shown. Not allowed
// or a changed expression cancels the running accent at once; the pause before
// the next one then restarts. It returns the instant of the next event, zero
// when the clock is stopped.
func (c *accentClock) Sync(now time.Time, allowed bool, expression int) time.Time {
	if c == nil {
		return time.Time{}
	}
	switch {
	case !allowed:
		c.armed, c.frame = false, -1
		return time.Time{}
	case !c.armed || expression != c.expression:
		c.expression = expression
		c.arm(now)
	}
	return c.next
}

// Advance runs every event due at now and returns the instant of the next one.
func (c *accentClock) Advance(now time.Time) time.Time {
	if c == nil || !c.armed {
		return time.Time{}
	}
	for c.armed && !now.Before(c.next) {
		if c.frame+1 < len(c.accent.Frames) {
			c.frame++
			c.next = c.next.Add(c.accent.Frames[c.frame].Duration)
		} else {
			c.arm(c.next)
		}
	}
	return c.next
}

func (c *accentClock) arm(from time.Time) {
	span := c.accent.Max - c.accent.Min
	c.armed, c.frame = true, -1
	c.next = from.Add(c.accent.Min + time.Duration(c.random(int64(span)+1)))
}

// Frame is 0 while no accent runs, else the 1-based number of the running
// frame; it keys the face cache so frames are drawn only while an accent runs.
func (c *accentClock) Frame() int {
	if c == nil {
		return 0
	}
	return c.frame + 1
}

// Overrides are the variants to draw now, nil while no accent runs.
func (c *accentClock) Overrides() avatar.Overrides {
	if c == nil || c.frame < 0 {
		return nil
	}
	return c.accent.Frames[c.frame].Overrides
}
