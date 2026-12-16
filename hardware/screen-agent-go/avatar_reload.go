package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"nodi/screen-agent-go/avatar"
)

// avatarKey identifies what the agent was asked to show and what the pack
// directory held when it looked: the id, and a fingerprint of avatarDir/<id>.
type avatarKey struct {
	id    string
	stamp string
}

// avatarStamp is a cheap fingerprint of the installed pack avatarDir/<id>: the
// modification time and size of its directory and manifest. The catalogue
// install renames a freshly extracted directory into place, so a new version
// changes it. It is empty when there is no such pack (or no avatarDir).
func avatarStamp(dir, id string) string {
	if dir == "" || !avatar.ValidID(id) {
		return ""
	}
	root, err := os.Stat(filepath.Join(dir, id))
	if err != nil {
		return ""
	}
	manifest, err := os.Stat(filepath.Join(dir, id, "avatar.json"))
	if err != nil {
		return fmt.Sprintf("dir:%d", root.ModTime().UnixNano())
	}
	return fmt.Sprintf("dir:%d manifest:%d:%d", root.ModTime().UnixNano(), manifest.ModTime().UnixNano(), manifest.Size())
}

// reloadNeeded is the whole decision: the pack is looked up again only when the
// requested id or the fingerprint of its directory differs from the last time.
func reloadNeeded(shown, wanted avatarKey) bool { return shown != wanted }

// avatarTracker keeps the pack the agent shows and replaces it when the
// cockpit's choice or the avatar directory changes, without a restart.
type avatarTracker struct {
	dir     string
	current *avatar.Pack
	shown   avatarKey
	logged  string // last failure, so each cause is logged once
	lookup  func(id, dir string) (*avatar.Pack, error)
	stamp   func(dir, id string) string
	logf    func(format string, args ...any)
}

// newAvatarTracker starts from the pack already selected at startup for id.
func newAvatarTracker(dir, id string, current *avatar.Pack, logf func(string, ...any)) *avatarTracker {
	t := &avatarTracker{dir: dir, current: current, lookup: avatar.Lookup, stamp: avatarStamp, logf: logf}
	t.shown = avatarKey{normalizeAvatarID(id), t.stamp(dir, normalizeAvatarID(id))}
	return t
}

func normalizeAvatarID(id string) string {
	if id == "" {
		return avatar.DefaultID
	}
	return id
}

// Refresh looks at the wanted id and the directory and returns the new pack
// when the screen must switch to it. It returns false when nothing changed.
//
// A pack that exists but is invalid or not renderable keeps the current one on
// screen; a pack that no longer exists anywhere (removed) falls back to the
// default. Either way a failure is retried only when the directory changes, and
// logged once per cause.
func (t *avatarTracker) Refresh(id string) (*avatar.Pack, bool) {
	id = normalizeAvatarID(id)
	wanted := avatarKey{id, t.stamp(t.dir, id)}
	if !reloadNeeded(t.shown, wanted) {
		return nil, false
	}
	t.shown = wanted
	pack, err := t.lookup(id, t.dir)
	if err == nil {
		t.logged = ""
		return t.use(pack)
	}
	cause := fmt.Sprintf("%s: %v", id, err)
	if cause != t.logged {
		t.logged = cause
		if errors.Is(err, fs.ErrNotExist) {
			t.logf("avatar %q is not available (%v), using %s", id, err, avatar.DefaultID)
		} else {
			t.logf("avatar %q is not usable (%v), keeping %s", id, err, t.current.ID())
		}
	}
	if errors.Is(err, fs.ErrNotExist) {
		return t.use(avatar.Default())
	}
	return nil, false
}

func (t *avatarTracker) use(pack *avatar.Pack) (*avatar.Pack, bool) {
	if pack == t.current {
		return nil, false
	}
	t.current = pack
	return pack, true
}

// switchAvatar puts pack on screen: the UI opens on its default expression and,
// while the avatar link drives the face, on the expression it resolves for the
// current state and mood.
func switchAvatar(ui *UI, live *liveFace, pack *avatar.Pack) {
	ui.useAvatar(pack)
	live.pack = pack
	if live.live {
		ui.Expression = avatar.ResolveExpression(pack, live.state, live.mood)
	}
}
