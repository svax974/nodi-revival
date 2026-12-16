package avatar

import (
	"testing"
	"time"
)

func TestTimedVisemeSequence(t *testing.T) {
	cues := []Cue{{Closed, 90 * time.Millisecond}, {Open, 140 * time.Millisecond}}
	for _, step := range []struct {
		elapsed int
		viseme  Viseme
		wait    int
	}{
		{-1, Closed, 90}, {0, Closed, 90}, {40, Closed, 50},
		{90, Open, 140}, {229, Open, 1}, {230, Rest, 0}, {1000, Rest, 0},
	} {
		viseme, wait := VisemeAt(cues, time.Duration(step.elapsed)*time.Millisecond)
		if viseme != step.viseme || wait != time.Duration(step.wait)*time.Millisecond {
			t.Errorf("at %dms: got %s + %s, expected %s + %dms", step.elapsed, viseme, wait, step.viseme, step.wait)
		}
	}
}

func TestDemoUsesEveryPoseThenRests(t *testing.T) {
	seen := map[Viseme]bool{}
	var total time.Duration
	for _, cue := range demo {
		seen[cue.Viseme] = true
		total += cue.Duration
	}
	for _, v := range []Viseme{Rest, Closed, Wide, Round, Open} {
		if !seen[v] || !Default().ValidViseme(v) {
			t.Fatalf("demo misses pose %s", v)
		}
	}
	if v, wait := DemoViseme(0); v != Closed || wait != 90*time.Millisecond {
		t.Fatalf("demo starts with %s + %s", v, wait)
	}
	if v, wait := DemoViseme(total); v != Rest || wait != 0 {
		t.Fatalf("demo ends with %s + %s", v, wait)
	}
}
