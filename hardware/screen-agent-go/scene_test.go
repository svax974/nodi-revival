package main

import (
	"bytes"
	"image"
	"testing"
	"time"

	"nodi/screen-agent-go/avatar"
)

type fakeDisplay struct {
	shows  int
	frames [][]byte
}

func (d *fakeDisplay) Show(img *image.RGBA) error {
	d.shows++
	d.frames = append(d.frames, append([]byte(nil), img.Pix...))
	return nil
}
func (d *fakeDisplay) Backlight(bool) error { return nil }
func (d *fakeDisplay) Close() error         { return nil }

func (d *fakeDisplay) last() []byte { return d.frames[len(d.frames)-1] }

type sceneFixture struct {
	ui      UI
	live    *liveFace
	scene   *faceScene
	display *fakeDisplay
	buf     *image.RGBA
	now     time.Time
	starts  int // accents started by run
}

func newSceneFixture() *sceneFixture {
	pack := avatar.Default()
	f := &sceneFixture{ui: newUI(t0), display: &fakeDisplay{}, now: t0}
	f.ui.Page = pageFace
	f.live = newLiveFace(pack)
	f.scene = newFaceScene(pack, f.live, earliest)
	return f
}

func (f *sceneFixture) show() bool {
	var drew bool
	f.buf, drew = f.scene.show(&f.ui, f.live.Pose(), f.now, f.display, f.buf)
	return drew
}

// run advances simulated time by step, firing the accent clock on its due
// instants like the event loop's timer does, and redraws after each event.
func (f *sceneFixture) run(d time.Duration, step time.Duration) {
	end := f.now.Add(d)
	for f.now.Before(end) {
		next := f.now.Add(step)
		if due := f.scene.accents.next; f.scene.accents.armed && due.Before(next) {
			next = due
		}
		f.now = next
		before := f.scene.accents.Frame()
		f.scene.advance(f.now)
		if before == 0 && f.scene.accents.Frame() != 0 {
			f.starts++
		}
		f.show()
	}
}

func TestRestingFaceIsNotRedrawnBetweenAccents(t *testing.T) {
	f := newSceneFixture()
	if !f.show() || f.show() || f.display.shows != 1 {
		t.Fatalf("the first frame is drawn once: %d shows", f.display.shows)
	}
	base := f.display.last()
	f.run(2*time.Minute, time.Second)
	if f.starts < 30 {
		t.Fatalf("only %d accents in two minutes", f.starts)
	}
	// One panel write when an accent starts and one when it ends, none in between.
	ends := f.starts
	if f.scene.accents.Frame() != 0 {
		ends--
	}
	if want := 1 + f.starts + ends; f.display.shows != want {
		t.Fatalf("%d panel writes for %d accents, expected %d: a resting face was redrawn", f.display.shows, f.starts, want)
	}
	if f.scene.accents.Frame() == 0 && !bytes.Equal(f.display.last(), base) {
		t.Fatal("after an accent the face must return to its resting frame")
	}
}

func TestAccentFrameIsTheBlinkAndItEnds(t *testing.T) {
	f := newSceneFixture()
	f.show()
	base := f.display.last()
	f.run(3500*time.Millisecond, time.Second) // earliest draw: the pause is the minimum, 3.5 s
	if f.scene.accents.Frame() != 1 {
		t.Fatalf("no blink at 3.5 s, frame %d", f.scene.accents.Frame())
	}
	pack := avatar.Default()
	blink := pack.RenderWith(nil, f.ui.Expression, avatar.Rest, avatar.Overrides{"eyes": "serene"}).Pix
	if !bytes.Equal(f.display.last(), blink) || bytes.Equal(blink, base) {
		t.Fatal("the accent frame must be the base face with serene eyes")
	}
	f.run(120*time.Millisecond, time.Second)
	if f.scene.accents.Frame() != 0 || !bytes.Equal(f.display.last(), base) {
		t.Fatal("the blink must end on the resting face")
	}
}

func TestNoAccentOffTheFacePageOrWhileAsleep(t *testing.T) {
	f := newSceneFixture()
	f.show()
	f.ui.Sleeping = true
	f.scene.hide(&f.ui, f.now)
	shows := f.display.shows
	for i := 0; i < 600; i++ {
		f.now = f.now.Add(time.Second)
		f.scene.hide(&f.ui, f.now)
	}
	if f.scene.accents.armed || f.display.shows != shows || f.scene.accentTimer.C != nil {
		t.Fatal("a sleeping or hidden face must cost nothing: no timer, no frame")
	}
	f.ui.Sleeping = false
	f.show()
	if !f.scene.accents.armed {
		t.Fatal("accents resume when the face shows again")
	}
}

func TestAccentStopsWhileTheMouthDemoPlaysOrTheLinkIsBusy(t *testing.T) {
	f := newSceneFixture()
	f.show()
	f.run(3500*time.Millisecond, time.Second)
	if f.scene.accents.Frame() != 1 {
		t.Fatal("expected a running blink")
	}
	f.ui.SpeechStarted = f.now
	f.buf, _ = f.scene.show(&f.ui, avatar.Closed, f.now, f.display, f.buf)
	if f.scene.accents.Frame() != 0 || f.scene.accents.armed {
		t.Fatal("the speaking mouth cancels the accent at once")
	}
	want := avatar.Default().Render(nil, f.ui.Expression, avatar.Closed).Pix
	if !bytes.Equal(f.display.last(), want) {
		t.Fatal("the cancelled accent must not leak into the speech frame")
	}

	g := newSceneFixture()
	var ui = &g.ui
	g.live.Apply(ui, update(avatar.StateSpeaking, "", avatar.Wide), g.now)
	g.show()
	g.run(time.Minute, time.Second)
	if g.scene.accents.armed {
		t.Fatal("no accent while the linked state is speaking")
	}
	g.live.Apply(ui, update(avatar.StateIdle, "", ""), g.now)
	g.show()
	if !g.scene.accents.armed {
		t.Fatal("accents keep running while live and idle")
	}
}

func TestExpressionChangeCancelsTheRunningAccent(t *testing.T) {
	f := newSceneFixture()
	f.show()
	f.run(3500*time.Millisecond, time.Second)
	f.ui.Expression = f.ui.Avatar.NextExpression(f.ui.Expression)
	f.show()
	want := avatar.Default().Render(nil, f.ui.Expression, avatar.Rest).Pix
	if f.scene.accents.Frame() != 0 || !bytes.Equal(f.display.last(), want) {
		t.Fatal("a touch on the face must end the accent and show the new expression")
	}
}

func TestLiveVisemeIsDrawn(t *testing.T) {
	f := newSceneFixture()
	f.live.Apply(&f.ui, update(avatar.StateSpeaking, "", avatar.Open), f.now)
	f.show()
	want := avatar.Default().Render(nil, f.ui.Expression, avatar.Open).Pix
	if !bytes.Equal(f.display.last(), want) {
		t.Fatal("the linked viseme must reach the panel")
	}
	f.invalidateAndRedraw(t)
}

func (f *sceneFixture) invalidateAndRedraw(t *testing.T) {
	t.Helper()
	shows := f.display.shows
	f.scene.invalidate()
	if !f.show() || f.display.shows != shows+1 {
		t.Fatal("after a wake-up the face must be redrawn")
	}
}

func TestPackWithoutAccentStaysStill(t *testing.T) {
	f := newSceneFixture()
	f.scene = &faceScene{pack: avatar.Default(), live: f.live}
	f.show()
	f.now = f.now.Add(time.Hour)
	if f.show() || f.display.shows != 1 || f.scene.accentTimer.C != nil {
		t.Fatal("a pack without accent never redraws on its own")
	}
}
