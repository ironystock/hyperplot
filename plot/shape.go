package plot

import (
	"math"

	"github.com/ironystock/hyperplot/internal/svg"
)

// This file holds the Shape annotation's figures: their geometry in data
// units, their extents and their path data. annot.go draws them: under
// the data in g.hp-annot, or over it in g.hp-overlay (Shape.Over).

// Shape draws lines, arcs, circles and rounded rectangles in data units
// under the data: the markings of a rink, a court or a floor plan. Like
// [RuleX] it is an annotation, not a series: it takes no color slot and
// has no legend entry, tooltip, table column or id, and it is never
// focusable. Its figures join the automatic domains, as RuleX's values
// do; with [Chart.EqualScale] a circle stays round, and without it a
// circle becomes the ellipse the two axes imply.
//
// A Shape needs a linear x axis: the chart's data marks have Floats x
// values, or none yet. Its figures are drawn as one path
// (path.hp-shape.hp-xa in g.hp-annot, see spec/spec.md §3.3), under the
// marks and before every rule and shaded range, stroked in the axis ink,
// or filled with a faint wash when Fill is set. It is anchored to x, so
// it slides with a sliding window. Shapes have no ids: a live update
// matches them by position, so keep a chart's shapes the same from frame
// to frame. A figure with a missing coordinate (NaN, ±Inf or beyond
// ±1e300), or with a radius that is negative (or zero, for a circle or an
// arc), is not drawn, and a Shape none of whose figures is drawn writes
// nothing; data never makes Render fail.
type Shape struct {
	// Figures are the shape's lines, arcs, circles and rectangles, in
	// data units; see [Figure].
	Figures []Figure
	// Fill fills the figures with a faint wash (path.hp-shape-fill)
	// instead of stroking their outlines: a circle or rectangle fills its
	// inside, an arc the segment its chord cuts off, and a line nothing.
	Fill bool
	// Class adds CSS classes to the shape's path, under [Line]'s naming
	// rules, so that a page's own stylesheet can color each group of
	// figures (a rink's red and blue lines in two Shape marks); see
	// spec/spec.md §3.4 for the selectors that win.
	Class string
	// Label is a sentence the generated description adds when the shape
	// draws at least one figure, such as "Drawn over an NHL rink.", with
	// a full stop added when it ends without one. It is not drawn.
	Label string
	// Over draws the shape over the data instead of under it: in
	// g.hp-overlay, a group of its own straight after g.hp-marks, clipped
	// to the plot like g.hp-annot, so that a rink's lines stay visible
	// over opaque [Cells]. Over-shapes cross the dots too, so keep them
	// thin. Shapes with Over keep their mark order among themselves.
	Over bool
}

// Figure is one piece of a [Shape], in data units. Make one with
// [ShapeLine], [ShapeCircle], [ShapeArc] or [ShapeRect]; the zero Figure
// draws nothing.
type Figure struct {
	kind figureKind
	// A line's ends, a rectangle's corners, or (x0, y0) a circle's or an
	// arc's center.
	x0, y0, x1, y1 float64
	r              float64 // a radius, or a rectangle's corner radius
	from, to       float64 // an arc's angles in degrees
}

type figureKind uint8

const (
	figNone figureKind = iota
	figLine
	figCircle
	figArc
	figRect
)

// ShapeLine returns a straight line from (x0, y0) to (x1, y1).
func ShapeLine(x0, y0, x1, y1 float64) Figure {
	return Figure{kind: figLine, x0: x0, y0: y0, x1: x1, y1: y1}
}

// ShapeCircle returns a circle of radius r around (cx, cy). r must be
// positive.
func ShapeCircle(cx, cy, r float64) Figure {
	return Figure{kind: figCircle, x0: cx, y0: cy, r: r}
}

// ShapeArc returns an arc of the circle of radius r around (cx, cy),
// drawn counter-clockwise (as the chart shows it, with y growing upward)
// from the angle from to the angle to, in degrees: 0 points along +x and
// 90 along +y. to must be greater than from; a sweep of 360 or more draws
// the whole circle. r must be positive.
func ShapeArc(cx, cy, r, from, to float64) Figure {
	return Figure{kind: figArc, x0: cx, y0: cy, r: r, from: from, to: to}
}

// ShapeRect returns the rectangle with opposite corners (x0, y0) and
// (x1, y1), in either order, its corners rounded with radius r (0 for
// square corners). A radius larger than half a side is held to it.
func ShapeRect(x0, y0, x1, y1, r float64) Figure {
	return Figure{kind: figRect, x0: x0, y0: y0, x1: x1, y1: y1, r: r}
}

// drawn reports whether the figure is drawn: a known kind with valid
// coordinates and radius.
func (f Figure) drawn() bool {
	switch f.kind {
	case figLine:
		return valid(f.x0) && valid(f.y0) && valid(f.x1) && valid(f.y1)
	case figCircle:
		return valid(f.x0) && valid(f.y0) && valid(f.r) && f.r > 0
	case figArc:
		return valid(f.x0) && valid(f.y0) && valid(f.r) && f.r > 0 &&
			valid(f.from) && valid(f.to) && f.to > f.from
	case figRect:
		return valid(f.x0) && valid(f.y0) && valid(f.x1) && valid(f.y1) && valid(f.r) && f.r >= 0
	}
	return false
}

// fullTurn reports whether an arc sweeps the whole circle.
func (f Figure) fullTurn() bool { return f.to-f.from >= 360 }

// cosSinDeg returns the cosine and sine of a degrees, exact at multiples
// of 90 degrees, so that the points every arc of a rink ends on (and the
// output bytes) do not depend on how a platform rounds π/2.
func cosSinDeg(a float64) (float64, float64) {
	a = math.Mod(a, 360)
	if a < 0 {
		a += 360
	}
	switch a {
	case 0:
		return 1, 0
	case 90:
		return 0, 1
	case 180:
		return -1, 0
	case 270:
		return 0, -1
	}
	s, c := math.Sincos(a * math.Pi / 180)
	return c, s
}

// extent returns the figure's bounding box in data units, held to
// ±1e300 like every value hyperplot plots. The figure must be drawn.
func (f Figure) extent() (x0, y0, x1, y1 float64) {
	hold := func(v float64) float64 { return math.Max(-maxAbs, math.Min(maxAbs, v)) }
	switch f.kind {
	case figCircle:
		x0, y0, x1, y1 = f.x0-f.r, f.y0-f.r, f.x0+f.r, f.y0+f.r
	case figArc:
		if f.fullTurn() {
			x0, y0, x1, y1 = f.x0-f.r, f.y0-f.r, f.x0+f.r, f.y0+f.r
			break
		}
		// The two ends, and every quarter point (0, 90, 180 or 270
		// degrees, give or take whole turns) the arc passes: at most
		// four, since it sweeps less than a turn.
		x0, y0, x1, y1 = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		join := func(a float64) {
			c, s := cosSinDeg(a)
			x, y := f.x0+float64(f.r*c), f.y0+float64(f.r*s)
			x0, y0, x1, y1 = math.Min(x0, x), math.Min(y0, y), math.Max(x1, x), math.Max(y1, y)
		}
		join(f.from)
		join(f.to)
		first := math.Ceil(f.from/90) * 90
		for i := range 4 {
			q := first + float64(i)*90
			if q >= f.to {
				break
			}
			join(q)
		}
	default:
		x0, y0, x1, y1 = math.Min(f.x0, f.x1), math.Min(f.y0, f.y1), math.Max(f.x0, f.x1), math.Max(f.y0, f.y1)
	}
	return hold(x0), hold(y0), hold(x1), hold(y1)
}

// shapePath returns the path data of a Shape's drawn figures, one
// subpath each, in root viewBox units, or "" when none is drawn. Radii
// scale by the pixels per unit of each axis, so a circle is round only
// when the two agree (Chart.EqualScale).
func (p *plan) shapePath(figs []Figure) string {
	xd, yd := p.x.lin.Domain(), p.y.Domain()
	kx := math.Abs((p.r - p.l) / (xd[1] - xd[0]))
	ky := math.Abs((p.b - p.t) / (yd[1] - yd[0]))
	if !valid(kx) || !valid(ky) {
		return ""
	}
	px := func(x float64) float64 { return clampPx(p.x.lin.Map(x)) }
	py := func(y float64) float64 { return clampPx(p.y.Map(y)) }
	radius := func(r, k float64) float64 { return math.Min(float64(r*k), maxPixel) }
	var d svg.Path
	for _, f := range figs {
		if !f.drawn() {
			continue
		}
		switch f.kind {
		case figLine:
			d.M(px(f.x0), py(f.y0)).L(px(f.x1), py(f.y1))
		case figCircle:
			circlePath(&d, px(f.x0), py(f.y0), radius(f.r, kx), radius(f.r, ky))
		case figArc:
			cx, cy, rx, ry := px(f.x0), py(f.y0), radius(f.r, kx), radius(f.r, ky)
			if f.fullTurn() {
				circlePath(&d, cx, cy, rx, ry)
				continue
			}
			// y grows downward on screen, so an arc counter-clockwise in
			// data units is counter-clockwise on screen too: sweep 0.
			c0, s0 := cosSinDeg(f.from)
			c1, s1 := cosSinDeg(f.to)
			d.M(clampPx(cx+float64(rx*c0)), clampPx(cy-float64(ry*s0))).
				A(rx, ry, 0, f.to-f.from > 180, false, clampPx(cx+float64(rx*c1)), clampPx(cy-float64(ry*s1)))
		case figRect:
			l, r := px(f.x0), px(f.x1)
			t, b := py(f.y0), py(f.y1)
			if l > r {
				l, r = r, l
			}
			if t > b {
				t, b = b, t
			}
			rx := math.Min(radius(f.r, kx), (r-l)/2)
			ry := math.Min(radius(f.r, ky), (b-t)/2)
			// Clockwise from the top edge's left end; a zero radius
			// keeps the arcs, which then draw square corners.
			d.M(l+rx, t).H(r-rx).A(rx, ry, 0, false, true, r, t+ry).
				V(b-ry).A(rx, ry, 0, false, true, r-rx, b).
				H(l+rx).A(rx, ry, 0, false, true, l, b-ry).
				V(t+ry).A(rx, ry, 0, false, true, l+rx, t).Z()
		}
	}
	return d.String()
}

// circlePath appends a whole ellipse of radii rx and ry around (cx, cy):
// two half arcs, since one arc cannot end where it starts.
func circlePath(d *svg.Path, cx, cy, rx, ry float64) {
	d.M(cx+rx, cy).A(rx, ry, 0, false, false, cx-rx, cy).A(rx, ry, 0, false, false, cx+rx, cy).Z()
}
