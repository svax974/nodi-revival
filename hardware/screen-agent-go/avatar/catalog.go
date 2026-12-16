package avatar

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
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

// ValidID reports whether id has the shape of a pack id.
func ValidID(id string) bool { return packIDPattern.MatchString(id) }

// Select returns the pack with the given id: the bundled one, the one in the
// directory avatarDir/<id>, or whichever has the higher version when both exist
// (docs/AVATAR_CATALOG.md section 6). Any failure is reported through warn and
// answered with the default pack, so the screen never goes without an avatar.
func Select(id, avatarDir string, warn func(format string, args ...any)) *Pack {
	if id == "" || (id == DefaultID && avatarDir == "") {
		return Default()
	}
	pack, err := Lookup(id, avatarDir)
	if err != nil {
		warn("avatar %q unavailable (%v), using %s", id, err, DefaultID)
		return Default()
	}
	return pack
}

// Lookup resolves an id like Select but reports failure instead of falling
// back. An error wrapping fs.ErrNotExist means no pack of that id exists
// anywhere; any other error means a pack exists and is invalid or not
// renderable. A bundled pack wins over an installed one of the same id unless
// the installed one has a strictly higher version; an invalid installed copy of
// a bundled id is ignored.
func Lookup(id, avatarDir string) (*Pack, error) {
	if !packIDPattern.MatchString(id) {
		return nil, errors.New("invalid pack id")
	}
	var bundledPack *Pack
	if id == DefaultID {
		bundledPack = Default()
	} else if _, err := fs.Stat(bundled, "packs/"+id); err == nil {
		bundledPack, err = Load(bundled, "packs/"+id)
		if err != nil {
			return nil, err
		}
	}
	if avatarDir == "" {
		if bundledPack == nil {
			return nil, fmt.Errorf("unknown pack and no avatarDir configured: %w", fs.ErrNotExist)
		}
		return bundledPack, nil
	}
	installed, err := loadInstalled(id, avatarDir)
	switch {
	case bundledPack == nil:
		return installed, err
	case err == nil && CompareVersions(installed.Version(), bundledPack.Version()) > 0:
		return installed, nil
	default:
		return bundledPack, nil
	}
}

func loadInstalled(id, avatarDir string) (*Pack, error) {
	if _, err := os.Stat(avatarDir); err != nil {
		return nil, fmt.Errorf("avatarDir: %w", err)
	}
	return Load(os.DirFS(avatarDir), id)
}

// CompareVersions orders two "major.minor.patch" versions; a missing or
// malformed version counts as 0.0.0. It returns -1, 0 or 1.
func CompareVersions(a, b string) int {
	left, right := parseVersion(a), parseVersion(b)
	for i := range left {
		if left[i] != right[i] {
			if left[i] < right[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func parseVersion(v string) [3]int {
	var out [3]int
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out
	}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return [3]int{}
		}
		out[i] = n
	}
	return out
}
