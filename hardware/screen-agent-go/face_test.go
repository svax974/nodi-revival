package main

import (
	"testing"
	"time"

	"nodi/screen-agent-go/avatar"
	"nodi/screen-agent-go/avatarlink"
)

func update(state avatar.State, mood avatar.Mood, viseme avatar.Viseme) avatarlink.Update {
	u := avatarlink.Update{}
	if state != "" {
		u.State = &state
	}
	if mood != "" {
		u.Mood = &mood
	}
	if viseme != "" {
		u.Viseme = &viseme
	}
	return u
}

func expressionID(pack *avatar.Pack, index int) string { return pack.Expressions()[index].ID }

func TestLiveStateResolvesTheExpressionThroughThePack(t *testing.T) {
	pack := avatar.Default()
	for _, tc := range []struct {
		state avatar.State
		mood  avatar.Mood
		want  string
	}{
		{avatar.StateIdle, avatar.MoodNeutral, "neutral"},
		{avatar.StateThinking, avatar.MoodNeutral, "serene"},
		{avatar.StateThinking, "happy", "happy"},  // a mood beats the state...
		{avatar.StateError, "happy", "reference"}, // ...except the error state
		{avatar.StateSpeaking, "angry", "angry"},
		{avatar.StateListening, "focused", "annoyed"},
	} {
		live := newLiveFace(pack)
		ui := newUI(t0)
		live.Apply(&ui, update(tc.state, tc.mood, ""), t0)
		if got := expressionID(pack, ui.Expression); got != tc.want {
			t.Errorf("%s/%s: %s, expected %s", tc.state, tc.mood, got, tc.want)
		}
	}
}

func TestFirstMessageOpensTheFacePageAndTheNextOneOverridesTouch(t *testing.T) {
	live, ui := newLiveFace(avatar.Default()), newUI(t0)
	ui.Page = pageSettings
	var changes []bool
	live.onChange = func(l bool) { changes = append(changes, l) }

	live.Apply(&ui, update(avatar.StateIdle, "", ""), t0)
	if ui.Page != pageFace || !live.live || len(changes) != 1 || !changes[0] {
		t.Fatalf("page %d, live %v, changes %v", ui.Page, live.live, changes)
	}
	ui.Expression = ui.Avatar.NextExpression(ui.Expression) // a local touch
	ui.SpeechStarted = t0
	live.Apply(&ui, update("", "", ""), t0.Add(4*time.Second))
	if expressionID(ui.Avatar, ui.Expression) != "neutral" || !ui.SpeechStarted.IsZero() {
		t.Fatalf("the next message must override a touch: %s", expressionID(ui.Avatar, ui.Expression))
	}
	if len(changes) != 1 {
		t.Fatalf("a heartbeat is not a new live period: %v", changes)
	}
	ui.Page = pageMiner // the user swipes away: the heartbeat does not drag the display back
	live.Apply(&ui, update("", "", ""), t0.Add(8*time.Second))
	if ui.Page != pageMiner {
		t.Fatal("only the start of a live period opens the face")
	}
}

func TestMessageCountsAsTouchActivityAndWakesTheScreen(t *testing.T) {
	live, ui := newLiveFace(avatar.Default()), newUI(t0)
	ui.Sleeping = true
	later := t0.Add(time.Hour)
	if !live.Apply(&ui, update(avatar.StateIdle, "", ""), later) || ui.Sleeping || ui.LastActivity != later {
		t.Fatalf("sleeping %v, activity %v", ui.Sleeping, ui.LastActivity)
	}
	if live.Apply(&ui, update(avatar.StateIdle, "", ""), later.Add(time.Second)) {
		t.Fatal("an awake screen must not report a wake-up")
	}
}

func TestVisemeIsHonouredOnlyWhileSpeaking(t *testing.T) {
	live, ui := newLiveFace(avatar.Default()), newUI(t0)
	if live.Pose() != avatar.Rest {
		t.Fatal("not live: rest")
	}
	live.Apply(&ui, update(avatar.StateIdle, "", avatar.Open), t0)
	if live.Pose() != avatar.Rest {
		t.Fatal("a viseme while idle must be ignored")
	}
	live.Apply(&ui, update(avatar.StateSpeaking, "", ""), t0)
	if live.Pose() != avatar.Open {
		t.Fatalf("speaking keeps the last viseme: %s", live.Pose())
	}
	live.Apply(&ui, update("", "", avatar.Wide), t0)
	if live.Pose() != avatar.Wide {
		t.Fatalf("viseme %s", live.Pose())
	}
	live.Apply(&ui, update(avatar.StateThinking, "", ""), t0)
	if live.Pose() != avatar.Rest {
		t.Fatal("leaving speaking returns the mouth to rest")
	}
}

func TestLiveExpiresAfterTenQuietSecondsAndReturnsToThePageLeft(t *testing.T) {
	live, ui := newLiveFace(avatar.Default()), newUI(t0)
	ui.Page = pageMiner
	var changes []bool
	live.onChange = func(l bool) { changes = append(changes, l) }
	if !live.Deadline().IsZero() {
		t.Fatal("no deadline before any message")
	}
	live.Apply(&ui, update(avatar.StateSpeaking, "happy", avatar.Open), t0)
	live.Apply(&ui, update("", "", ""), t0.Add(6*time.Second)) // heartbeat
	if live.Deadline() != t0.Add(16*time.Second) {
		t.Fatalf("deadline %v", live.Deadline())
	}
	if live.Expire(&ui, t0.Add(15999*time.Millisecond)) || !live.live {
		t.Fatal("expired too early")
	}
	if !live.Expire(&ui, t0.Add(16*time.Second)) || live.live {
		t.Fatal("must expire exactly 10 s after the last message")
	}
	if ui.Page != pageMiner {
		t.Fatalf("page %d, expected the one left", ui.Page)
	}
	if live.Pose() != avatar.Rest || !live.Resting() || !live.Deadline().IsZero() {
		t.Fatal("expiry resets the live state")
	}
	if live.Expire(&ui, t0.Add(time.Minute)) || len(changes) != 2 || changes[0] != true || changes[1] != false {
		t.Fatalf("changes %v", changes)
	}
	live.Apply(&ui, update(avatar.StateIdle, "", ""), t0.Add(time.Minute))
	if live.state != avatar.StateIdle || live.mood != avatar.MoodNeutral || ui.Page != pageFace || live.saved != pageMiner {
		t.Fatal("a new live period starts from the initial state")
	}
}

func TestExpiryKeepsAPageTheUserChose(t *testing.T) {
	live, ui := newLiveFace(avatar.Default()), newUI(t0)
	live.Apply(&ui, update(avatar.StateIdle, "", ""), t0)
	ui.Page = pageSettings
	live.Expire(&ui, t0.Add(liveTimeout))
	if ui.Page != pageSettings {
		t.Fatal("expiry must not override the user's navigation")
	}
}

func TestRestingStates(t *testing.T) {
	live, ui := newLiveFace(avatar.Default()), newUI(t0)
	if !live.Resting() {
		t.Fatal("a face without link rests")
	}
	for state, want := range map[avatar.State]bool{
		avatar.StateIdle: true, avatar.StateListening: true,
		avatar.StateThinking: false, avatar.StateSpeaking: false, avatar.StateError: false,
	} {
		live.Apply(&ui, update(state, "", ""), t0)
		if live.Resting() != want {
			t.Errorf("%s: resting %v", state, live.Resting())
		}
	}
}
