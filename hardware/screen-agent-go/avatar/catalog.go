package avatar

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
)

// DefaultID is the pack used when the configured one cannot be shown.
const DefaultID = "pole_position"

//go:embed packs standard
var bundled embed.FS

var defaultPack = sync.OnceValue(func() *Pack {
	pack, err := Load(bundled, "packs/"+DefaultID)
	if err != nil {
		panic(fmt.Errorf("bundled avatar %s: %w", DefaultID, err))
	}
	return pack
})

// Default returns the bundled pole_position pack.
func Default() *Pack { return defaultPack() }

// Select returns the pack with the given id: a bundled one, else the directory
// avatarDir/<id> when avatarDir is set. A bundled id cannot be overridden from
// the directory. Any failure is reported through warn and answered with the
// default pack, so the screen never goes without an avatar.
func Select(id, avatarDir string, warn func(format string, args ...any)) *Pack {
	if id == "" || id == DefaultID {
		return Default()
	}
	pack, err := find(id, avatarDir)
	if err != nil {
		warn("avatar %q unavailable (%v), using %s", id, err, DefaultID)
		return Default()
	}
	return pack
}

func find(id, avatarDir string) (*Pack, error) {
	if !packIDPattern.MatchString(id) {
		return nil, errors.New("invalid pack id")
	}
	if _, err := fs.Stat(bundled, "packs/"+id); err == nil {
		return Load(bundled, "packs/"+id)
	}
	if avatarDir == "" {
		return nil, errors.New("unknown pack and no avatarDir configured")
	}
	if _, err := os.Stat(avatarDir); err != nil {
		return nil, fmt.Errorf("avatarDir: %w", err)
	}
	return Load(os.DirFS(avatarDir), id)
}
