package avatar

import (
	"image"
	"image/color"
	"image/draw"

	"golang.org/x/image/vector"
)

// curveDivisor is the 60² of the mouthCurve formula (standard, section 4).
const curveDivisor = 60 * 60

// Render draws a 320×240 frame and reuses dst when its bounds match. The
// canvas is fitted and centred on the screen; an out-of-range expression
// index shows the default expression.
func (p *Pack) Render(dst *image.RGBA, expression int, mouth Viseme) *image.RGBA {
	return p.RenderWith(dst, expression, mouth, nil)
}

// RenderWith is Render with per-part variant overrides (an accent frame). An
// override naming the variant the part already shows renders the same frame.
func (p *Pack) RenderWith(dst *image.RGBA, expression int, mouth Viseme, overrides Overrides) *image.RGBA {
	bounds := image.Rect(0, 0, Width, Height)
	if dst == nil || dst.Bounds() != bounds {
		dst = image.NewRGBA(bounds)
	}
	if expression < 0 || expression >= len(p.expressions) {
		expression = p.defaultExpression
	}
	fit := p.fit()
	fillRect(dst, bounds, p.letterbox)
	fillRect(dst, fit.screen, p.background)
	// Consecutive parts of one colour share a single coverage mask, so their
	// edges merge exactly as one drawing; a colour change starts a new layer.
	var shapes []outline
	var current color.RGBA
	for _, layer := range p.parts {
		c := p.foreground
		if layer.accent {
			c = p.accent
		}
		if c != current && len(shapes) != 0 {
			p.paint(dst, fit, shapes, current)
			shapes = nil
		}
		current = c
		shapes = append(shapes, p.shapes(layer, expression, mouth, overrides)...)
	}
	if len(shapes) != 0 {
		p.paint(dst, fit, shapes, current)
	}
	return dst
}

// outline is a polygon ready to rasterise: x already mirrored, curve to apply.
type outline struct {
	shape  Polygon
	mirror bool
	curve  int
}

// shapes lists the outlines a part contributes for an expression and pose.
// An override replaces the variant looked up for the part, "default" meaning
// the part's default polygon; for the mouth it names the expression whose
// resting mouth is drawn ("default" leaves it unchanged).
func (p *Pack) shapes(layer part, expression int, mouth Viseme, overrides Overrides) []outline {
	id := p.expressions[expression].ID
	if variant, ok := overrides[layer.id]; ok && (layer.mouth == nil || variant != "default") {
		id = variant
	}
	var shape Polygon
	curve := 0
	switch {
	case layer.mouth == nil:
		var ok bool
		if shape, ok = layer.variants[id]; !ok {
			shape = layer.variants["default"]
		}
	case mouth != Rest && len(layer.mouth.visemes[mouth]) != 0:
		shape, curve = layer.mouth.visemes[mouth], p.expressions[expression].MouthCurve
	default:
		shape = layer.mouth.rest[id]
	}
	if len(shape) == 0 {
		return nil
	}
	out := []outline{{shape, false, curve}}
	if layer.mirror {
		out = append(out, outline{shape, true, curve})
	}
	return out
}

// paint rasterises the outlines on the pixel grid and shows each lit cell as
// a solid block, so only the pack's colours reach the screen.
func (p *Pack) paint(dst *image.RGBA, fit fitting, shapes []outline, c color.RGBA) {
	g := p.pixelGrid
	cols, rows := (p.canvasW+g-1)/g, (p.canvasH+g-1)/g
	mask := image.NewAlpha(image.Rect(0, 0, cols, rows))
	r := vector.NewRasterizer(cols, rows)
	for _, o := range shapes {
		p.addPolygon(r, o)
	}
	r.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			if mask.AlphaAt(x, y).A >= 128 {
				fillRect(dst, fit.cell(x*g, y*g, min((x+1)*g, p.canvasW), min((y+1)*g, p.canvasH)), c)
			}
		}
	}
}

func (p *Pack) addPolygon(r *vector.Rasterizer, o outline) {
	g := float32(p.pixelGrid)
	for i, point := range o.shape {
		x, y := point[0], point[1]
		if o.mirror {
			x = p.canvasW - x
		}
		// The curve shapes the outer corners of a viseme and keeps its centre.
		offset := x - p.canvasW/2
		y += o.curve * offset * offset / curveDivisor
		if i == 0 {
			r.MoveTo(float32(x)/g, float32(y)/g)
		} else {
			r.LineTo(float32(x)/g, float32(y)/g)
		}
	}
	r.ClosePath()
}

// fitting maps canvas units to screen pixels: aspect-fit, centred.
type fitting struct {
	screen             image.Rectangle
	canvasW, canvasH   int
	fitW, fitH, ox, oy int
}

func (p *Pack) fit() fitting {
	f := fitting{canvasW: p.canvasW, canvasH: p.canvasH}
	if Width*p.canvasH <= Height*p.canvasW {
		f.fitW, f.fitH = Width, p.canvasH*Width/p.canvasW
	} else {
		f.fitW, f.fitH = p.canvasW*Height/p.canvasH, Height
	}
	f.ox, f.oy = (Width-f.fitW)/2, (Height-f.fitH)/2
	f.screen = image.Rect(f.ox, f.oy, f.ox+f.fitW, f.oy+f.fitH)
	return f
}

// cell converts a canvas rectangle to screen pixels.
func (f fitting) cell(x0, y0, x1, y1 int) image.Rectangle {
	return image.Rect(f.ox+x0*f.fitW/f.canvasW, f.oy+y0*f.fitH/f.canvasH,
		f.ox+x1*f.fitW/f.canvasW, f.oy+y1*f.fitH/f.canvasH)
}

func fillRect(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(dst, r, image.NewUniform(c), image.Point{}, draw.Src)
}
