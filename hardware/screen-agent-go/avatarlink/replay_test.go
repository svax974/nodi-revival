package avatarlink

import (
	"testing"
	"time"
)

func key(unix int64, b byte) replayKey {
	k := replayKey{unix: unix}
	k.signature[0] = b
	return k
}

func TestReplayGuardRefusesTheSamePairOnly(t *testing.T) {
	g := newReplayGuard()
	now := testNow
	u := now.UnixMilli()
	if !g.admit(key(u, 1), now) || g.admit(key(u, 1), now) {
		t.Fatal("a pair must be admitted once")
	}
	if !g.admit(key(u, 2), now) || !g.admit(key(u+1, 1), now) {
		t.Fatal("a different signature or time is a different pair")
	}
}

func TestReplayGuardIsBounded(t *testing.T) {
	g := newReplayGuard()
	now := testNow
	for i := 0; i < MaxReplayEntries; i++ {
		var k replayKey
		k.unix = now.UnixMilli()
		k.signature[0], k.signature[1] = byte(i), byte(i>>8)
		if !g.admit(k, now) {
			t.Fatalf("entry %d refused before the bound", i)
		}
	}
	if g.size() != MaxReplayEntries {
		t.Fatalf("size %d", g.size())
	}
	if g.admit(key(now.UnixMilli(), 0xff), now) {
		t.Fatal("a full set of live entries must fail closed")
	}
	if g.size() != MaxReplayEntries {
		t.Fatalf("size grew to %d", g.size())
	}
}

func TestReplayGuardPurgesWhatTheWindowNoLongerAccepts(t *testing.T) {
	g := newReplayGuard()
	now := testNow
	old := now.UnixMilli()
	for i := 0; i < MaxReplayEntries; i++ {
		var k replayKey
		k.unix = old
		k.signature[0], k.signature[1] = byte(i), byte(i>>8)
		g.admit(k, now)
	}
	later := now.Add(MaxSkew + time.Second) // every entry is now outside the window
	if !g.admit(key(later.UnixMilli(), 1), later) {
		t.Fatal("an expired entry must make room")
	}
	if g.size() != 1 {
		t.Fatalf("size %d after the purge, expected 1", g.size())
	}
}

func TestReplayGuardKeepsEntriesInsideTheWindow(t *testing.T) {
	g := newReplayGuard()
	now := testNow
	for i := 0; i < MaxReplayEntries; i++ {
		var k replayKey
		k.unix = now.UnixMilli()
		k.signature[0], k.signature[1] = byte(i), byte(i>>8)
		g.admit(k, now)
	}
	later := now.Add(MaxSkew) // the boundary is still accepted by the clock window
	if g.admit(key(later.UnixMilli(), 1), later) {
		t.Fatal("entries still inside the window must be kept")
	}
}

func TestWithinSkewNeverOverflows(t *testing.T) {
	now := testNow.UnixMilli()
	for unix, want := range map[int64]bool{
		now: true, now - 30000: true, now + 30000: true, now - 30001: false, now + 30001: false,
		0: false, -1: false, 1 << 62: false, -1 << 62: false,
		9223372036854775807: false, -9223372036854775808: false,
	} {
		if got := withinSkew(now, unix); got != want {
			t.Errorf("unix %d: %v, expected %v", unix, got, want)
		}
	}
	if withinSkew(9223372036854775807, -9223372036854775808) || withinSkew(-9223372036854775808, 9223372036854775807) {
		t.Error("extreme pairs must not wrap into the window")
	}
}
