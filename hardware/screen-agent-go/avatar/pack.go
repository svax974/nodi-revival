// Package avatar loads Avatar Pack v1 packs (docs/AVATAR_STANDARD.md) and
// renders their vector avatars on the 320×240 LCD.
package avatar

import "image/color"

// Screen size the renderer draws for: the NOD-I LCD.
const (
	Width  = 320
	Height = 240
)

// DefaultMouthTop is the touch-zone limit used when a pack declares no
// speech.mouthTop.
const DefaultMouthTop = 165

// Viseme is one of the five mouth poses, in increasing opening.
type Viseme string

const (
	Rest   Viseme = "rest"
	Closed Viseme = "closed"
	Wide   Viseme = "wide"
	Round  Viseme = "round"
	Open   Viseme = "open"
)

var speechVisemes = []Viseme{Closed, Wide, Round, Open}

// Polygon is a closed outline in canvas units.
type Polygon [][2]int

// Expression is one entry of the pack's expression cycle.
type Expression struct {
	ID         string
	MouthCurve int
}

// part is one layer of the avatar. An ordinary part maps variants to
// polygons; the mouth part holds the rest poses and the visemes.
type part struct {
	id       string
	variants map[string]Polygon
	mirror   bool
	accent   bool
	mouth    *mouthArt
}

type mouthArt struct {
	rest    map[string]Polygon
	visemes map[Viseme]Polygon
}

// Pack is a validated vector avatar.
type Pack struct {
	id, name, license string
	version           string
	canvasW, canvasH  int
	background        color.RGBA
	foreground        color.RGBA
	accent            color.RGBA
	letterbox         color.RGBA
	pixelGrid         int
	expressions       []Expression
	defaultExpression int
	parts             []part
	mouthTop          int
	reactions         reactions
	accentAnim        *Accent
}

type reactions struct {
	states map[string]string
	moods  map[string]string
}

// ID is the pack identifier, equal to its directory name.
func (p *Pack) ID() string { return p.id }

// Version is the pack's semantic version, empty when the manifest has none.
func (p *Pack) Version() string { return p.version }

// Name is the label a theme picker shows.
func (p *Pack) Name() string { return p.name }

// Expressions lists the expressions in cycling order.
func (p *Pack) Expressions() []Expression {
	return append([]Expression(nil), p.expressions...)
}

// DefaultExpression is the index of the expression shown when nothing else
// resolves.
func (p *Pack) DefaultExpression() int { return p.defaultExpression }

// ExpressionIndex returns the index of the expression with the given id.
func (p *Pack) ExpressionIndex(id string) (int, bool) {
	for i, expression := range p.expressions {
		if expression.ID == id {
			return i, true
		}
	}
	return 0, false
}

// NextExpression returns the index following i in the cycle.
func (p *Pack) NextExpression(i int) int {
	return (i + 1) % len(p.expressions)
}

// MouthTop is the canvas y above which nothing moves while the avatar speaks.
func (p *Pack) MouthTop() int { return p.mouthTop }

// ValidViseme reports whether the pack can draw the pose: rest always,
// the others only when its mouth part defines them.
func (p *Pack) ValidViseme(v Viseme) bool {
	if v == Rest {
		return true
	}
	for _, layer := range p.parts {
		if layer.mouth != nil {
			return len(layer.mouth.visemes[v]) != 0
		}
	}
	return false
}
