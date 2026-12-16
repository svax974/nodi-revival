package avatar

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
)

// buildVector validates the vector section against the pack files and
// assembles the renderable Pack.
func buildVector(fsys fs.FS, dir string, m manifest) (*Pack, error) {
	v := m.Vector
	pack := &Pack{id: m.ID, name: m.Name, version: m.Version, license: m.License, pixelGrid: 1, mouthTop: DefaultMouthTop}
	var err error
	if pack.letterbox, err = parseColor(m.Theme.Background); err != nil {
		return nil, fmt.Errorf("theme.background: %w", err)
	}
	if err = buildCanvas(pack, v); err != nil {
		return nil, err
	}
	if err = buildExpressions(pack, v); err != nil {
		return nil, err
	}
	if v.Speech != nil && v.Speech.MouthTop != nil {
		if *v.Speech.MouthTop < 0 {
			return nil, errors.New("speech.mouthTop must not be negative")
		}
		pack.mouthTop = *v.Speech.MouthTop
	}
	if err = buildParts(fsys, dir, pack, v); err != nil {
		return nil, err
	}
	if m.Accent != nil {
		if pack.accentAnim, err = buildAccent(m.Accent, pack); err != nil {
			return nil, err
		}
	}
	pack.reactions = reactions{states: map[string]string{}, moods: map[string]string{}}
	if m.Reactions != nil {
		pack.reactions = reactions{states: keepKnown(m.Reactions.States, stateNames), moods: keepKnown(m.Reactions.Moods, moodNames)}
	}
	return pack, nil
}

func buildCanvas(pack *Pack, v *vectorJSON) error {
	if v.Canvas == nil || v.Colors == nil {
		return errors.New("vector.canvas and vector.colors are required")
	}
	pack.canvasW, pack.canvasH = v.Canvas.Width, v.Canvas.Height
	for _, side := range []int{pack.canvasW, pack.canvasH} {
		if side < 16 || side > 4096 {
			return fmt.Errorf("vector.canvas side %d outside 16..4096", side)
		}
	}
	var err error
	if pack.background, err = parseColor(v.Colors.Background); err != nil {
		return fmt.Errorf("colors.background: %w", err)
	}
	if pack.foreground, err = parseColor(v.Colors.Foreground); err != nil {
		return fmt.Errorf("colors.foreground: %w", err)
	}
	if v.Colors.Accent != "" {
		if pack.accent, err = parseColor(v.Colors.Accent); err != nil {
			return fmt.Errorf("colors.accent: %w", err)
		}
	}
	if v.Render != nil && v.Render.PixelGrid != 0 {
		if v.Render.PixelGrid < 1 || v.Render.PixelGrid > 32 {
			return fmt.Errorf("render.pixelGrid %d outside 1..32", v.Render.PixelGrid)
		}
		pack.pixelGrid = v.Render.PixelGrid
	}
	return nil
}

func buildExpressions(pack *Pack, v *vectorJSON) error {
	if len(v.Expressions) < 1 || len(v.Expressions) > 32 {
		return fmt.Errorf("vector.expressions has %d entries, expected 1 to 32", len(v.Expressions))
	}
	seen := map[string]bool{}
	for _, e := range v.Expressions {
		switch {
		case !localIDPattern.MatchString(e.ID):
			return fmt.Errorf("invalid expression id %q", e.ID)
		case seen[e.ID]:
			return fmt.Errorf("duplicate expression id %q", e.ID)
		case e.MouthCurve < -64 || e.MouthCurve > 64:
			return fmt.Errorf("expression %s: mouthCurve %d outside -64..64", e.ID, e.MouthCurve)
		}
		seen[e.ID] = true
		pack.expressions = append(pack.expressions, Expression{ID: e.ID, MouthCurve: e.MouthCurve})
	}
	index, ok := pack.ExpressionIndex(v.DefaultExpression)
	if !ok {
		return fmt.Errorf("defaultExpression %q is not in vector.expressions", v.DefaultExpression)
	}
	pack.defaultExpression = index
	return nil
}

func buildParts(fsys fs.FS, dir string, pack *Pack, v *vectorJSON) error {
	if len(v.Parts) < 1 || len(v.Parts) > 32 {
		return fmt.Errorf("vector.parts has %d entries, expected 1 to 32", len(v.Parts))
	}
	seen := map[string]bool{}
	for _, spec := range v.Parts {
		switch {
		case !localIDPattern.MatchString(spec.ID):
			return fmt.Errorf("invalid part id %q", spec.ID)
		case seen[spec.ID]:
			return fmt.Errorf("duplicate part id %q", spec.ID)
		case spec.Color != "" && spec.Color != "foreground" && spec.Color != "accent":
			return fmt.Errorf("part %s: unknown color %q", spec.ID, spec.Color)
		case spec.Color == "accent" && v.Colors.Accent == "":
			return fmt.Errorf("part %s: accent colour used but colors.accent is missing", spec.ID)
		case spec.Role != "" && spec.Role != "mouth":
			return fmt.Errorf("part %s: unknown role %q", spec.ID, spec.Role)
		}
		seen[spec.ID] = true
		if err := checkRelPath(spec.File); err != nil {
			return fmt.Errorf("part %s: %w", spec.ID, err)
		}
		layer := part{id: spec.ID, mirror: spec.Mirror, accent: spec.Color == "accent"}
		raw, err := readLimited(fsys, path.Join(dir, spec.File), maxPartBytes)
		if err != nil {
			return fmt.Errorf("part %s: %w", spec.ID, err)
		}
		if spec.Role == "mouth" {
			if pack.hasMouth() {
				return errors.New("only one part may have role mouth")
			}
			layer.mouth, err = decodeMouth(raw, pack)
		} else {
			layer.variants, err = decodeVariants(raw, pack)
		}
		if err != nil {
			return fmt.Errorf("part %s: %w", spec.ID, err)
		}
		pack.parts = append(pack.parts, layer)
	}
	return nil
}

func (p *Pack) hasMouth() bool {
	for _, layer := range p.parts {
		if layer.mouth != nil {
			return true
		}
	}
	return false
}

// decodeVariants reads a variant→polygon map whose keys are expression ids
// or "default".
func decodeVariants(raw []byte, pack *Pack) (map[string]Polygon, error) {
	var file map[string]rawPolygon
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, err
	}
	return convertVariants(file, pack, func(key string) bool {
		_, ok := pack.ExpressionIndex(key)
		return ok || key == "default"
	})
}

func decodeMouth(raw []byte, pack *Pack) (*mouthArt, error) {
	var file mouthFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, err
	}
	rest, err := convertVariants(file.Rest, pack, func(key string) bool { _, ok := pack.ExpressionIndex(key); return ok })
	if err != nil {
		return nil, fmt.Errorf("rest: %w", err)
	}
	named, err := convertVariants(file.Visemes, pack, func(key string) bool { return key != string(Rest) && isViseme(Viseme(key)) })
	if err != nil {
		return nil, fmt.Errorf("visemes: %w", err)
	}
	art := &mouthArt{rest: rest, visemes: map[Viseme]Polygon{}}
	for _, v := range speechVisemes {
		shape, ok := named[string(v)]
		if !ok {
			return nil, fmt.Errorf("visemes: %s is missing", v)
		}
		art.visemes[v] = shape
	}
	return art, nil
}

func isViseme(v Viseme) bool {
	for _, known := range speechVisemes {
		if v == known {
			return true
		}
	}
	return false
}

func convertVariants(file map[string]rawPolygon, pack *Pack, knownKey func(string) bool) (map[string]Polygon, error) {
	out := make(map[string]Polygon, len(file))
	for key, raw := range file {
		if !knownKey(key) {
			return nil, fmt.Errorf("unknown variant %q", key)
		}
		shape := make(Polygon, len(raw))
		for i, point := range raw {
			if len(point) != 2 {
				return nil, fmt.Errorf("%s: vertex %d is not an [x, y] pair", key, i)
			}
			shape[i] = [2]int{point[0], point[1]}
		}
		if err := checkPolygon(shape, pack.canvasW, pack.canvasH); err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		out[key] = shape
	}
	return out, nil
}

// keepKnown copies the entries whose key the standard defines; other keys are
// ignored like any unknown field.
func keepKnown(in map[string]string, names []string) map[string]string {
	out := map[string]string{}
	for _, name := range names {
		if value, ok := in[name]; ok {
			out[name] = value
		}
	}
	return out
}
