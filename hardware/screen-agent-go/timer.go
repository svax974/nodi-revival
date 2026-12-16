package main

import "time"

// timerSlot is one reusable timer for the event loop: C is nil while stopped,
// so a select case on it never fires.
type timerSlot struct {
	timer *time.Timer
	C     <-chan time.Time
}

// SetAt arms the timer for the instant at; the zero time stops it.
func (s *timerSlot) SetAt(at, now time.Time) {
	if at.IsZero() {
		s.Stop()
		return
	}
	wait := max(at.Sub(now), 0)
	if s.timer == nil {
		s.timer = time.NewTimer(wait)
	} else {
		s.timer.Reset(wait)
	}
	s.C = s.timer.C
}

func (s *timerSlot) Stop() {
	if s.timer != nil {
		s.timer.Stop()
	}
	s.C = nil
}
