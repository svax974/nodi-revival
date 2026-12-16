package avatarlink

import (
	"sync"
	"time"
)

// RatePerSecond is the message rate above which requests get 429.
const RatePerSecond = 30

// limiter is a token bucket refilled at RatePerSecond with a burst of one second.
type limiter struct {
	mu     sync.Mutex
	tokens float64
	last   time.Time
}

func newLimiter(now time.Time) *limiter {
	return &limiter{tokens: RatePerSecond, last: now}
}

func (l *limiter) allow(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if elapsed := now.Sub(l.last).Seconds(); elapsed > 0 {
		l.tokens = min(RatePerSecond, l.tokens+elapsed*RatePerSecond)
		l.last = now
	}
	if l.tokens < 1 {
		return false
	}
	l.tokens--
	return true
}
