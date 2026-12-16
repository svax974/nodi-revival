package avatar

import "slices"

// State is what the companion is doing; Mood is how it feels. Both come from
// the host (standard, section 5).
type State string
type Mood string

const (
	StateIdle      State = "idle"
	StateListening State = "listening"
	StateThinking  State = "thinking"
	StateSpeaking  State = "speaking"
	StateError     State = "error"
)

const MoodNeutral Mood = "neutral"

// ResolveExpression returns the index of the expression the pack shows for a
// state and mood: the first of error state, mood, state, default that names an
// expression of the pack.
func ResolveExpression(p *Pack, state State, mood Mood) int {
	candidates := make([]string, 0, 3)
	if state == StateError {
		candidates = append(candidates, p.reactions.states[string(state)])
	}
	if mood != MoodNeutral {
		candidates = append(candidates, p.reactions.moods[string(mood)])
	}
	candidates = append(candidates, p.reactions.states[string(state)])
	for _, id := range candidates {
		if index, ok := p.ExpressionIndex(id); ok {
			return index
		}
	}
	return p.defaultExpression
}

// VisemeForAmplitude maps the level of the voice being played (0 to 1) to a
// mouth pose using the cut-offs of the standard; negative and NaN levels count
// as silence.
func VisemeForAmplitude(a float64) Viseme {
	switch {
	case !(a > 0.04):
		return Rest
	case a <= 0.18:
		return Closed
	case a <= 0.38:
		return Wide
	case a <= 0.62:
		return Round
	}
	return Open
}

// ParseState returns the state named s, and false when s is not one of the
// five states of the standard.
func ParseState(s string) (State, bool) {
	return State(s), slices.Contains(stateNames, s)
}

// ParseMood returns the mood named s: neutral or one of the seven others.
func ParseMood(s string) (Mood, bool) {
	return Mood(s), s == string(MoodNeutral) || slices.Contains(moodNames, s)
}

// ParseViseme returns the mouth pose named s, rest included.
func ParseViseme(s string) (Viseme, bool) {
	v := Viseme(s)
	return v, v == Rest || isViseme(v)
}
