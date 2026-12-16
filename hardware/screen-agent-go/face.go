package main

import (
	"image"
	"log"
	"time"

	"nodi/screen-agent-go/avatar"
	"nodi/screen-agent-go/avatarlink"
)

// liveTimeout is how long the link stays "live" after its last valid message
// (docs/AVATAR_LINK.md, section 4).
const liveTimeout = 10 * time.Second

// faceFrame identifies what the face page shows. The cache of the last drawn
// frame compares these, so an unchanged face is never redrawn.
type faceFrame struct {
	expression int
	mouth      avatar.Viseme
	accent     int // 0, or the 1-based accent frame
}

// liveFace is the avatar state driven by the avatar link. All methods take the
// time explicitly so the live period can be tested with an injected clock.
type liveFace struct {
	pack     *avatar.Pack
	live     bool
	last     time.Time
	state    avatar.State
	mood     avatar.Mood
	viseme   avatar.Viseme
	saved    Page // page left when the link went live
	onChange func(live bool)
}

func newLiveFace(pack *avatar.Pack) *liveFace {
	return &liveFace{pack: pack, state: avatar.StateIdle, mood: avatar.MoodNeutral, viseme: avatar.Rest}
}

// Apply merges a message into the live state at now and shows it on ui: the
// expression resolved by the pack for state and mood overrides whatever a local
// touch chose, a running local speech demo stops, the message counts as touch
// activity and, when the link just went live, the Face page opens. It reports
// whether the screen was asleep (the caller switches the backlight on).
func (l *liveFace) Apply(ui *UI, u avatarlink.Update, now time.Time) (woke bool) {
	if u.State != nil {
		l.state = *u.State
	}
	if u.Mood != nil {
		l.mood = *u.Mood
	}
	if u.Viseme != nil {
		l.viseme = *u.Viseme
	}
	if !l.live {
		l.live, l.saved = true, ui.Page
		ui.Page = pageFace
		l.notify()
	}
	l.last = now
	ui.Expression = avatar.ResolveExpression(l.pack, l.state, l.mood)
	ui.SpeechStarted = time.Time{}
	ui.LastActivity = now
	woke, ui.Sleeping = ui.Sleeping, false
	return woke
}

// Expire ends the live period once the link has been quiet for liveTimeout and
// returns to the page it left, unless the user has since moved elsewhere. It
// reports whether the live period ended.
func (l *liveFace) Expire(ui *UI, now time.Time) bool {
	if !l.live || now.Sub(l.last) < liveTimeout {
		return false
	}
	l.live = false
	l.state, l.mood, l.viseme = avatar.StateIdle, avatar.MoodNeutral, avatar.Rest
	if ui.Page == pageFace {
		ui.Page = l.saved
	}
	l.notify()
	return true
}

// Deadline is when the live period ends if no message arrives, zero when not live.
func (l *liveFace) Deadline() time.Time {
	if !l.live {
		return time.Time{}
	}
	return l.last.Add(liveTimeout)
}

// Pose is the mouth the link asks for: the last viseme while the state is
// speaking, rest in every other state and when not live.
func (l *liveFace) Pose() avatar.Viseme {
	if l.live && l.state == avatar.StateSpeaking {
		return l.viseme
	}
	return avatar.Rest
}

// Resting reports whether the avatar may play an accent: always when not live,
// else only in the idle and listening states.
func (l *liveFace) Resting() bool {
	return !l.live || l.state == avatar.StateIdle || l.state == avatar.StateListening
}

func (l *liveFace) notify() {
	if l.onChange != nil {
		l.onChange(l.live)
	}
}

// faceScene draws the face page. It decides what is on screen (expression,
// mouth, accent frame), draws only when that changed, and owns the single
// accent timer, so a resting face costs no frame between accents.
type faceScene struct {
	pack        *avatar.Pack
	live        *liveFace
	accents     *accentClock // nil when the pack has no accent
	accentTimer timerSlot    // fires at the next accent event
	last        faceFrame
	visible     bool // last is what the panel shows
}

func newFaceScene(pack *avatar.Pack, live *liveFace, random func(n int64) int64) *faceScene {
	s := &faceScene{pack: pack, live: live}
	if accent, ok := pack.Accent(); ok {
		s.accents = newAccentClock(accent, random)
	}
	return s
}

// syncAccent lets an accent run only when the face is allowed to show one and
// the avatar rests: no local speech demo, link state idle or listening.
func (s *faceScene) syncAccent(ui *UI, allowed bool, now time.Time) {
	allowed = allowed && ui.SpeechStarted.IsZero() && s.live.Resting()
	s.accentTimer.SetAt(s.accents.Sync(now, allowed, ui.Expression), now)
}

// show draws the face with the given mouth pose unless it is already on the
// panel. It reports whether the panel was written.
func (s *faceScene) show(ui *UI, pose avatar.Viseme, now time.Time, display screenOutput, buf *image.RGBA) (*image.RGBA, bool) {
	s.syncAccent(ui, true, now)
	frame := faceFrame{ui.Expression, pose, s.accents.Frame()}
	if s.visible && frame == s.last {
		return buf, false
	}
	buf = s.pack.RenderWith(buf, frame.expression, frame.mouth, s.accents.Overrides())
	if err := display.Show(buf); err != nil {
		log.Printf("display: %v", err)
		return buf, false
	}
	s.last, s.visible = frame, true
	return buf, true
}

// hide stops the accents when the face leaves the screen (another page, sleep).
func (s *faceScene) hide(ui *UI, now time.Time) {
	s.syncAccent(ui, false, now)
	s.visible = false
}

// invalidate forgets what the panel shows, after a wake-up.
func (s *faceScene) invalidate() { s.visible = false }

// advance runs the accent events due at now.
func (s *faceScene) advance(now time.Time) { s.accents.Advance(now) }
