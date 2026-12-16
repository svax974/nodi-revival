package avatar

import "time"

// Cue holds a mouth pose until Duration has elapsed.
type Cue struct {
	Viseme   Viseme
	Duration time.Duration
}

var demo = []Cue{
	{Closed, 90 * time.Millisecond}, {Open, 140 * time.Millisecond},
	{Wide, 100 * time.Millisecond}, {Closed, 80 * time.Millisecond},
	{Round, 160 * time.Millisecond}, {Rest, 105 * time.Millisecond},
	{Wide, 115 * time.Millisecond}, {Open, 140 * time.Millisecond},
	{Closed, 80 * time.Millisecond}, {Round, 125 * time.Millisecond},
	{Wide, 100 * time.Millisecond}, {Closed, 80 * time.Millisecond},
}

// VisemeAt returns the active pose and the time until its next transition. A
// zero wait means the sequence is over and the expression's resting mouth
// returns.
func VisemeAt(cues []Cue, elapsed time.Duration) (Viseme, time.Duration) {
	elapsed = max(elapsed, 0)
	for _, cue := range cues {
		if elapsed < cue.Duration {
			return cue.Viseme, cue.Duration - elapsed
		}
		elapsed -= cue.Duration
	}
	return Rest, 0
}

// DemoViseme follows the built-in speech demo played when the mouth is touched.
func DemoViseme(elapsed time.Duration) (Viseme, time.Duration) {
	return VisemeAt(demo, elapsed)
}
