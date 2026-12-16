package avatar

import (
	"fmt"
	"slices"
	"time"
)

// Limits of the standard (section 5a).
const (
	minAccentGapMs   = 1500
	maxAccentGapMs   = 60000
	maxAccentFrames  = 8
	minFrameMs       = 30
	maxFrameMs       = 500
	maxAccentTotalMs = 1000
	minEffectMs      = 100
	maxEffectMs      = 1000
)

var accentEffects = []string{"ripple", "flare", "sweep"}

// JSON shape of the accent section. Pointers tell an absent field from a zero
// one, because some fields are forbidden on one kind of pack.
type accentJSON struct {
	EveryMs    []int              `json:"everyMs"`
	Effect     *string            `json:"effect"`
	DurationMs *int               `json:"durationMs"`
	Frames     *[]accentFrameJSON `json:"frames"`
}

type accentFrameJSON struct {
	Ms       int               `json:"ms"`
	Variants map[string]string `json:"variants"`
}

// Overrides replaces, for one drawing, the variant a part uses: part id →
// expression id or "default". A part absent from the map keeps the variant of
// the current expression.
type Overrides map[string]string

// AccentFrame is one step of an accent: the overrides shown for Duration.
type AccentFrame struct {
	Duration  time.Duration
	Overrides Overrides
}

// Accent is the brief animation a resting avatar plays now and then. The next
// one starts after a pause drawn at random in [Min, Max].
type Accent struct {
	Min, Max time.Duration
	Frames   []AccentFrame
}

// Accent returns a copy of the pack's accent, and false when it has none.
func (p *Pack) Accent() (Accent, bool) {
	if p.accentAnim == nil {
		return Accent{}, false
	}
	out := *p.accentAnim
	out.Frames = make([]AccentFrame, len(p.accentAnim.Frames))
	for i, frame := range p.accentAnim.Frames {
		out.Frames[i] = AccentFrame{frame.Duration, make(Overrides, len(frame.Overrides))}
		for part, variant := range frame.Overrides {
			out.Frames[i].Overrides[part] = variant
		}
	}
	return out, true
}

// checkEvery validates accent.everyMs and returns it as durations.
func checkEvery(every []int) (min, max time.Duration, err error) {
	if len(every) != 2 {
		return 0, 0, fmt.Errorf("accent.everyMs needs [min, max], got %d values", len(every))
	}
	for _, ms := range every {
		if ms < minAccentGapMs || ms > maxAccentGapMs {
			return 0, 0, fmt.Errorf("accent.everyMs value %d outside %d..%d", ms, minAccentGapMs, maxAccentGapMs)
		}
	}
	if every[0] > every[1] {
		return 0, 0, fmt.Errorf("accent.everyMs min %d is above max %d", every[0], every[1])
	}
	return time.Duration(every[0]) * time.Millisecond, time.Duration(every[1]) * time.Millisecond, nil
}

// checkProceduralAccent validates the accent of a procedural pack: a host-drawn
// effect and its duration, never frames. The NOD-I does not draw it.
func checkProceduralAccent(a *accentJSON) error {
	if _, _, err := checkEvery(a.EveryMs); err != nil {
		return err
	}
	switch {
	case a.Frames != nil:
		return fmt.Errorf("accent.frames is for vector packs; a procedural pack uses effect")
	case a.Effect == nil || !slices.Contains(accentEffects, *a.Effect):
		return fmt.Errorf("accent.effect must be one of %v", accentEffects)
	case a.DurationMs != nil && (*a.DurationMs < minEffectMs || *a.DurationMs > maxEffectMs):
		return fmt.Errorf("accent.durationMs %d outside %d..%d", *a.DurationMs, minEffectMs, maxEffectMs)
	}
	return nil
}

// buildAccent validates the accent of a vector pack against its parts and
// expressions. It must run after both are built.
func buildAccent(a *accentJSON, pack *Pack) (*Accent, error) {
	if a.Effect != nil || a.DurationMs != nil {
		return nil, fmt.Errorf("accent.effect and accent.durationMs are for procedural packs; a vector pack uses frames")
	}
	min, max, err := checkEvery(a.EveryMs)
	if err != nil {
		return nil, err
	}
	if a.Frames == nil || len(*a.Frames) < 1 || len(*a.Frames) > maxAccentFrames {
		return nil, fmt.Errorf("accent.frames needs 1 to %d entries", maxAccentFrames)
	}
	out := &Accent{Min: min, Max: max}
	total := 0
	for i, raw := range *a.Frames {
		if raw.Ms < minFrameMs || raw.Ms > maxFrameMs {
			return nil, fmt.Errorf("accent.frames[%d].ms %d outside %d..%d", i, raw.Ms, minFrameMs, maxFrameMs)
		}
		if total += raw.Ms; total > maxAccentTotalMs {
			return nil, fmt.Errorf("accent frames last more than %d ms in total", maxAccentTotalMs)
		}
		overrides, err := checkFrameVariants(raw.Variants, pack)
		if err != nil {
			return nil, fmt.Errorf("accent.frames[%d]: %w", i, err)
		}
		out.Frames = append(out.Frames, AccentFrame{time.Duration(raw.Ms) * time.Millisecond, overrides})
	}
	return out, nil
}

func checkFrameVariants(variants map[string]string, pack *Pack) (Overrides, error) {
	if len(variants) == 0 {
		return nil, fmt.Errorf("variants must name at least one part")
	}
	out := make(Overrides, len(variants))
	for partID, variant := range variants {
		if !pack.hasPart(partID) {
			return nil, fmt.Errorf("variants: unknown part %q", partID)
		}
		if _, ok := pack.ExpressionIndex(variant); !ok && variant != "default" {
			return nil, fmt.Errorf("variants.%s: %q is neither an expression nor default", partID, variant)
		}
		out[partID] = variant
	}
	return out, nil
}

func (p *Pack) hasPart(id string) bool {
	return slices.ContainsFunc(p.parts, func(layer part) bool { return layer.id == id })
}
