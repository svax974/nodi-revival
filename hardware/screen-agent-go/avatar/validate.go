package avatar

import (
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"io"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Limits of the standard (sections 1, 4 and 7).
const (
	maxManifestBytes = 16 << 10
	maxPartBytes     = 64 << 10
	maxPackBytes     = 1 << 20
	maxSoundBytes    = 200 << 10
	minVertices      = 3
	maxVertices      = 64
)

// ErrNotRenderable marks a valid pack this host cannot draw (kind procedural).
var ErrNotRenderable = errors.New("not renderable on the NOD-I")

var (
	packIDPattern  = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)
	localIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	colorPattern   = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	pathPattern    = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)
	soundSlots     = []string{"wake", "ack", "thinking", "speakStart", "speakEnd", "error"}
	stateNames     = []string{"idle", "listening", "thinking", "speaking", "error"}
	moodNames      = []string{"serene", "focused", "happy", "annoyed", "sad", "angry", "unhappy"}
)

// Load reads and validates the pack stored in directory dir of fsys. The
// directory name must equal the pack id. A procedural pack that is otherwise
// valid yields an error wrapping ErrNotRenderable.
func Load(fsys fs.FS, dir string) (*Pack, error) {
	raw, err := readLimited(fsys, path.Join(dir, "avatar.json"), maxManifestBytes)
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("avatar.json: %w", err)
	}
	if err := checkIdentity(m, path.Base(dir)); err != nil {
		return nil, err
	}
	if err := checkAssets(fsys, dir, m); err != nil {
		return nil, err
	}
	switch m.Kind {
	case "procedural":
		if m.Procedural == nil || !packIDPattern.MatchString(m.Procedural.Painter) || m.Vector != nil || m.Reactions != nil {
			return nil, errors.New("kind procedural needs a painter and no vector or reactions")
		}
		if m.Accent != nil {
			if err := checkProceduralAccent(m.Accent); err != nil {
				return nil, err
			}
		}
		return nil, fmt.Errorf("pack %s: kind procedural (painter %s): %w", m.ID, m.Procedural.Painter, ErrNotRenderable)
	case "vector":
		if m.Vector == nil || m.Procedural != nil {
			return nil, errors.New("kind vector needs a vector section and no procedural one")
		}
	default:
		return nil, fmt.Errorf("kind %q is not supported", m.Kind)
	}
	pack, err := buildVector(fsys, dir, m)
	if err != nil {
		return nil, err
	}
	if err := checkPackSize(fsys, dir); err != nil {
		return nil, err
	}
	return pack, nil
}

func checkIdentity(m manifest, dirName string) error {
	switch {
	case m.SchemaVersion != 1:
		return fmt.Errorf("unsupported schemaVersion %d (only 1)", m.SchemaVersion)
	case !packIDPattern.MatchString(m.ID):
		return fmt.Errorf("invalid pack id %q", m.ID)
	case m.ID != dirName:
		return fmt.Errorf("pack id %q does not match its directory %q", m.ID, dirName)
	case m.Name == "" || utf8.RuneCountInString(m.Name) > 40:
		return errors.New("name must be 1 to 40 characters")
	case utf8.RuneCountInString(m.Description) > 300:
		return errors.New("description is longer than 300 characters")
	case m.License == "":
		return errors.New("license is required")
	case m.Theme == nil:
		return errors.New("theme is required")
	}
	return checkTheme(*m.Theme)
}

func checkTheme(t themeJSON) error {
	if t.Brightness != "dark" {
		return fmt.Errorf("theme.brightness %q must be dark", t.Brightness)
	}
	required := map[string]string{"background": t.Background, "surface": t.Surface, "primary": t.Primary,
		"secondary": t.Secondary, "onBackground": t.OnBackground, "onSurface": t.OnSurface}
	for name, value := range required {
		if !colorPattern.MatchString(value) {
			return fmt.Errorf("theme.%s %q is not a #RRGGBB colour", name, value)
		}
	}
	for name, value := range map[string]string{"onPrimary": t.OnPrimary, "onSecondary": t.OnSecondary} {
		if value != "" && !colorPattern.MatchString(value) {
			return fmt.Errorf("theme.%s %q is not a #RRGGBB colour", name, value)
		}
	}
	return nil
}

// checkAssets validates the preview and sound paths, and the sound files.
func checkAssets(fsys fs.FS, dir string, m manifest) error {
	if m.Preview != "" {
		if err := checkRelPath(m.Preview); err != nil {
			return fmt.Errorf("preview: %w", err)
		}
	}
	for _, slot := range soundSlots {
		file, ok := m.Sounds[slot]
		if !ok {
			continue
		}
		if err := checkRelPath(file); err != nil {
			return fmt.Errorf("sounds.%s: %w", slot, err)
		}
		if ext := path.Ext(file); ext != ".wav" && ext != ".ogg" {
			return fmt.Errorf("sounds.%s: %q is not a .wav or .ogg file", slot, file)
		}
		info, err := fs.Stat(fsys, path.Join(dir, file))
		if err != nil {
			return fmt.Errorf("sounds.%s: %w", slot, err)
		}
		if info.Size() > maxSoundBytes {
			return fmt.Errorf("sounds.%s: %d bytes exceeds %d", slot, info.Size(), maxSoundBytes)
		}
	}
	return nil
}

// checkRelPath enforces the manifest path rules: relative, "/" separators,
// no "..", and a path the fs package accepts.
func checkRelPath(p string) error {
	if !pathPattern.MatchString(p) || strings.HasPrefix(p, "/") || strings.Contains(p, "..") || !fs.ValidPath(p) {
		return fmt.Errorf("invalid path %q", p)
	}
	return nil
}

func checkPackSize(fsys fs.FS, dir string) error {
	total := int64(0)
	sounds := path.Join(dir, "sounds")
	err := fs.WalkDir(fsys, dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && name == sounds {
			return fs.SkipDir
		}
		if !entry.IsDir() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	if err != nil {
		return err
	}
	if total > maxPackBytes {
		return fmt.Errorf("pack is %d bytes without sounds, limit %d", total, maxPackBytes)
	}
	return nil
}

func readLimited(fsys fs.FS, name string, limit int64) ([]byte, error) {
	file, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("%s exceeds %d bytes", path.Base(name), limit)
	}
	return raw, nil
}

func parseColor(value string) (color.RGBA, error) {
	if !colorPattern.MatchString(value) {
		return color.RGBA{}, fmt.Errorf("%q is not a #RRGGBB colour", value)
	}
	n, _ := strconv.ParseUint(value[1:], 16, 32)
	return color.RGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}, nil
}

// checkPolygon enforces the polygon limits and keeps every vertex inside the
// canvas (section 4); the curve may bend a viseme mouth outside it afterwards.
func checkPolygon(shape Polygon, width, height int) error {
	if len(shape) < minVertices || len(shape) > maxVertices {
		return fmt.Errorf("polygon has %d vertices, expected %d to %d", len(shape), minVertices, maxVertices)
	}
	for _, point := range shape {
		if point[0] < 0 || point[0] > width || point[1] < 0 || point[1] > height {
			return fmt.Errorf("vertex (%d,%d) outside the %dx%d canvas", point[0], point[1], width, height)
		}
	}
	return nil
}
