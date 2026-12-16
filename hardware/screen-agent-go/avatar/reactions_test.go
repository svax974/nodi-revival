package avatar

import (
	"encoding/json"
	"io/fs"
	"math"
	"strings"
	"testing"
)

type conformance struct {
	AmplitudeToViseme []struct {
		Amplitude float64 `json:"amplitude"`
		Viseme    string  `json:"viseme"`
	} `json:"amplitudeToViseme"`
	ExpressionResolution map[string][]struct {
		State      string `json:"state"`
		Mood       string `json:"mood"`
		Expression string `json:"expression"`
	} `json:"expressionResolution"`
}

func loadConformance(t *testing.T) conformance {
	t.Helper()
	raw, err := fs.ReadFile(bundled, "standard/conformance.json")
	if err != nil {
		t.Fatal(err)
	}
	var c conformance
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestVisemeForAmplitudeMatchesConformance(t *testing.T) {
	vectors := loadConformance(t).AmplitudeToViseme
	if len(vectors) == 0 {
		t.Fatal("no amplitude vectors")
	}
	for _, v := range vectors {
		if got := VisemeForAmplitude(v.Amplitude); string(got) != v.Viseme {
			t.Errorf("amplitude %v: got %s, expected %s", v.Amplitude, got, v.Viseme)
		}
	}
	if VisemeForAmplitude(math.NaN()) != Rest || VisemeForAmplitude(math.Inf(1)) != Open {
		t.Fatal("NaN counts as silence, +Inf as fully open")
	}
}

func TestResolveExpressionMatchesConformance(t *testing.T) {
	cases := loadConformance(t).ExpressionResolution
	if len(cases) == 0 {
		t.Fatal("no resolution vectors")
	}
	for packID, vectors := range cases {
		pack := mustLoad(t, bundled, "packs/"+packID)
		for _, v := range vectors {
			index := ResolveExpression(pack, State(v.State), Mood(v.Mood))
			if got := pack.Expressions()[index].ID; got != v.Expression {
				t.Errorf("%s %s/%s: got %s, expected %s", packID, v.State, v.Mood, got, v.Expression)
			}
		}
	}
}

func TestResolveExpressionIgnoresUnknownNamesAndMissingReactions(t *testing.T) {
	pack := Default()
	if got := ResolveExpression(pack, "dancing", "euphoric"); got != pack.DefaultExpression() {
		t.Fatalf("unknown state and mood gave %d", got)
	}
	// A reaction naming an expression the pack lacks is skipped, next rule wins.
	broken := packFS(t, "pole_position", func(files map[string]string) {
		replaceIn(t, files, "avatar.json", `"happy": "happy"`, `"happy": "ecstatic"`)
	})
	p := mustLoad(t, broken, "pole_position")
	if got := p.Expressions()[ResolveExpression(p, StateThinking, "happy")].ID; got != "serene" {
		t.Fatalf("happy mood pointing nowhere should fall to the state reaction, got %s", got)
	}
	bare := packFS(t, "pole_position", func(files map[string]string) {
		i := strings.Index(files["avatar.json"], `"reactions"`)
		files["avatar.json"] = files["avatar.json"][:i] + `"sounds": {}}`
	})
	b := mustLoad(t, bare, "pole_position")
	if got := ResolveExpression(b, StateError, "angry"); got != b.DefaultExpression() {
		t.Fatalf("a pack without reactions shows its default, got %d", got)
	}
}

func TestParseVocabularies(t *testing.T) {
	for _, name := range []string{"idle", "listening", "thinking", "speaking", "error"} {
		if got, ok := ParseState(name); !ok || string(got) != name {
			t.Errorf("state %s: %q, %v", name, got, ok)
		}
	}
	for _, name := range []string{"neutral", "serene", "focused", "happy", "annoyed", "sad", "angry", "unhappy"} {
		if got, ok := ParseMood(name); !ok || string(got) != name {
			t.Errorf("mood %s: %q, %v", name, got, ok)
		}
	}
	for _, name := range []string{"rest", "closed", "wide", "round", "open"} {
		if got, ok := ParseViseme(name); !ok || string(got) != name {
			t.Errorf("viseme %s: %q, %v", name, got, ok)
		}
	}
	for _, name := range []string{"", "Idle", "dancing", "happy "} {
		if _, ok := ParseState(name); ok {
			t.Errorf("state %q accepted", name)
		}
	}
	for _, name := range []string{"", "Happy", "ecstatic", "idle"} {
		if _, ok := ParseMood(name); ok {
			t.Errorf("mood %q accepted", name)
		}
	}
	for _, name := range []string{"", "Open", "happy", "wide "} {
		if _, ok := ParseViseme(name); ok {
			t.Errorf("viseme %q accepted", name)
		}
	}
}
