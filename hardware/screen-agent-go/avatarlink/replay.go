package avatarlink

import (
	"sync"
	"time"
)

// MaxReplayEntries bounds the replay memory. At the protocol's rate limit with
// a synchronised clock a message stays remembered for MaxSkew, so the bound is
// not reached in normal use (RatePerSecond * 30 s = 900).
const MaxReplayEntries = 1024

// replayKey identifies one authenticated message: its time and its signature.
type replayKey struct {
	unix      int64
	signature [32]byte
}

// replayGuard refuses an already seen (time, signature) pair while that pair
// could still pass the clock window (docs/AVATAR_LINK.md, section 3). Only
// authenticated messages are recorded, so the set is filled by a holder of the
// secret alone.
type replayGuard struct {
	mu   sync.Mutex
	seen map[replayKey]struct{}
}

func newReplayGuard() *replayGuard {
	return &replayGuard{seen: make(map[replayKey]struct{})}
}

// admit records key and reports true the first time it is seen. It reports
// false for a replay and, failing closed, when the set is full of entries
// still inside the window.
func (g *replayGuard) admit(key replayKey, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, dup := g.seen[key]; dup {
		return false
	}
	if len(g.seen) >= MaxReplayEntries {
		g.purge(now.UnixMilli())
		if len(g.seen) >= MaxReplayEntries {
			return false
		}
	}
	g.seen[key] = struct{}{}
	return true
}

// forget removes key, for a message that was refused before being processed.
func (g *replayGuard) forget(key replayKey) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.seen, key)
}

// purge drops every pair the clock window no longer accepts: it could not
// authenticate again, so remembering it is pointless.
func (g *replayGuard) purge(nowUnix int64) {
	for key := range g.seen {
		if !withinSkew(nowUnix, key.unix) {
			delete(g.seen, key)
		}
	}
}

// size is the number of remembered pairs (tests).
func (g *replayGuard) size() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.seen)
}
