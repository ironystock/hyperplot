package plot

import (
	"math"

	"github.com/ironystock/hyperplot/internal/svg"
)

// annulus is a circle's rim or an annulus, which Pie and Gauge draw arcs of.
type annulus struct {
	cx, cy float64
	ro, ri float64 // the outer and inner radius; ri is 0 for a disc
}

// turn returns the unit vector at t turns clockwise from 12 o'clock, in
// SVG's coordinates (y down). Quarter turns are exact, so that a half or a
// quarter pie has clean edges on every platform.
func turn(t float64) (dx, dy float64) {
	if q := t * 4; q == math.Trunc(q) {
		switch int(q) % 4 {
		case 0:
			return 0, -1
		case 1:
			return 1, 0
		case 2:
			return 0, 1
		}
		return -1, 0
	}
	s, c := math.Sincos(2 * math.Pi * t)
	return s, -c
}

// at returns the point at t turns and radius r, to the two decimals it is
// written with. (The conversions stop fused multiply-adds, which would
// round differently on some platforms.)
func (c annulus) at(t, r float64) (x, y float64) {
	dx, dy := turn(t)
	return r2(c.cx + float64(r*dx)), r2(c.cy + float64(r*dy))
}

// sector returns the path of the annulus from a to b turns, or "" when it is
// too thin to draw: its ends, as written, coincide. With ri 0 it is a slice
// from the center.
func (c annulus) sector(a, b float64) string {
	x0, y0 := c.at(a, c.ro)
	x1, y1 := c.at(b, c.ro)
	var d svg.Path
	// An arc that ends where it starts is not drawn, so a whole circle is
	// two halves, and a donut's hole the same the other way round.
	hole := func() string {
		if c.ri > 0 {
			top, bottom := c.cy-c.ri, c.cy+c.ri
			d.M(c.cx, top).A(c.ri, c.ri, 0, false, false, c.cx, bottom).A(c.ri, c.ri, 0, false, false, c.cx, top).Z()
		}
		return d.String()
	}
	if x0 == x1 && y0 == y1 {
		if b-a < 0.5 {
			return ""
		}
		top, bottom := c.cy-c.ro, c.cy+c.ro
		d.M(c.cx, top).A(c.ro, c.ro, 0, false, true, c.cx, bottom).A(c.ro, c.ro, 0, false, true, c.cx, top).Z()
		return hole()
	}
	large := b-a > 0.5
	if c.ri == 0 {
		return d.M(c.cx, c.cy).L(x0, y0).A(c.ro, c.ro, 0, large, true, x1, y1).Z().String()
	}
	x2, y2 := c.at(b, c.ri)
	x3, y3 := c.at(a, c.ri)
	if large && x2 == x3 && y2 == y3 {
		// All but a sliver, whose ends coincide on the hole's smaller circle
		// though not on the ric.
		d.M(x0, y0).A(c.ro, c.ro, 0, large, true, x1, y1).Z()
		return hole()
	}
	return d.M(x0, y0).A(c.ro, c.ro, 0, large, true, x1, y1).
		L(x2, y2).A(c.ri, c.ri, 0, large, false, x3, y3).Z().String()
}
