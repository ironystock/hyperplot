package plot

import (
	"fmt"
	"math"
)

// Margins are the distances from the edges of a chart to its plot, in
// pixels.
type Margins struct {
	Top, Right, Bottom, Left float64
}

// maxMargin is the largest value a field of Chart.MinMargins may have: two
// of them and a plot fit in the largest chart.
const maxMargin = maxSize/2 - 1

// planMargins validates Chart.MinMargins and returns it, its sides held to
// what leaves a chart w px wide a plot 1 px wide.
func (c *Chart) planMargins(w float64) (Margins, error) {
	m := c.MinMargins
	for _, f := range [4]struct {
		name string
		v    float64
	}{{"Top", m.Top}, {"Right", m.Right}, {"Bottom", m.Bottom}, {"Left", m.Left}} {
		if !(f.v >= 0 && f.v <= maxMargin) { // also rejects NaN
			return Margins{}, fmt.Errorf("hyperplot: MinMargins.%s %v is out of range [0, %d]", f.name, f.v, int(maxMargin))
		}
	}
	m.Left, m.Right = holdPair(m.Left, m.Right, w-1)
	return m, nil
}

// holdPair shrinks a and b in proportion until they take at most room.
func holdPair(a, b, room float64) (float64, float64) {
	if a+b <= room {
		return a, b
	}
	k := math.Max(room, 0) / (a + b)
	return float64(a * k), float64(b * k)
}

// upDown returns the least margins above and below the plot: MinMargins',
// held to what leaves the chart a plot 1 px high, or as they are in a chart
// whose height follows from them (autoH).
func (p *plan) upDown() (top, bottom float64) {
	if p.autoH {
		return p.margins.Top, p.margins.Bottom
	}
	return holdPair(p.margins.Top, p.margins.Bottom, p.h-1)
}

// lowerPlot moves the top of a plot with axes down to the least margin
// above it, with the label of the vertical axis, which stands beside it.
func (p *plan) lowerPlot(least float64) {
	if d := least - p.t; d > 0 {
		p.t += d
		p.yLabelY += d
	}
}

// holdBox moves the edges of the plot, l, t, r and b, in to the least
// margins, where they lie outside them. The plot keeps 1 px each way.
func (p *plan) holdBox() {
	if p.margins == (Margins{}) {
		return
	}
	top, bottom := p.upDown()
	p.l = math.Max(p.l, p.margins.Left)
	p.r = math.Max(math.Min(p.r, p.w-p.margins.Right), p.l+1)
	p.t = math.Max(p.t, top)
	p.b = math.Max(math.Min(p.b, p.h-bottom), p.t+1)
}

// holdRound holds a round plot, of radius r about cx with its top edge at t,
// to the least margins: where it lies outside them it returns the largest
// that fits, no larger than it was and no smaller than least, in the middle
// of the room they leave. ratio is the height of its box over its width: 1
// for a circle, half for the upper half of one.
func (p *plan) holdRound(cx, t, r, ratio, least float64) (float64, float64, float64) {
	if p.margins == (Margins{}) {
		return cx, t, r
	}
	top, bottom := p.upDown()
	x0, x1 := p.margins.Left, p.w-p.margins.Right
	y0, y1 := top, p.h-bottom
	if cx-r >= x0 && cx+r <= x1 && t >= y0 && t+float64(2*r*ratio) <= y1 {
		return cx, t, r
	}
	r = math.Max(math.Min(r, math.Min((x1-x0)/2, (y1-y0)/(2*ratio))), least)
	high := float64(2 * r * ratio)
	cx = math.Max(r, math.Min(p.w-r, (x0+x1)/2))
	t = math.Max(0, math.Min(p.h-high, (y0+y1-high)/2))
	return cx, t, r
}
