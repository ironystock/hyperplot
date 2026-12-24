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

// roundPlot is what the plot of a Pie, a Gauge or a Radar asks of its chart.
type roundPlot struct {
	// r is the radius of its box, the largest the chart has room for, and
	// least the smallest there is, whatever the room.
	r, least float64
	// ratio is the height of the box over its width: 1 for a circle, half
	// for the upper half of one.
	ratio float64
	// room returns the part of the chart in which the box may stand when it
	// has radius r, what is written around it having its own: a smaller
	// radar's labels do not come in as far as its rim does.
	room func(r float64) box
}

// holdRound holds a round plot about cx with its top edge at t to the least
// margins, and returns both and its radius: where it lies outside them, the
// largest that fits, no larger than it was, in the middle of the room they
// leave. It keeps o for Align.
func (p *plan) holdRound(o roundPlot, cx, t float64) (float64, float64, float64) {
	p.round = o
	r, ratio, least := o.r, o.ratio, o.least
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

// roundRoom returns where the box of p's round plot, which is laid out, may
// stand when it has radius r: its room between the least margins, or, along
// an axis on which that does not hold the least box there is, where it is.
func (p *plan) roundRoom(r float64) box {
	b := p.round.room(r)
	top, bottom := p.upDown()
	b.x0, b.x1 = math.Max(b.x0, p.margins.Left), math.Min(b.x1, p.w-p.margins.Right)
	b.y0, b.y1 = math.Max(b.y0, top), math.Min(b.y1, p.h-bottom)
	if b.x1-b.x0 < 2*p.round.least {
		b.x0, b.x1 = p.l, p.r
	}
	if b.y1-b.y0 < 2*p.round.least*p.round.ratio {
		b.y0, b.y1 = p.t, p.b
	}
	return b
}

// commonRound returns the least margins that give the round plots of ps, of
// one kind in charts of one size, one box: the largest that every chart has
// room for, as near the middle of that as whole pixels go. Its radius and
// place are rounded to the two decimals data-hp-plot is written with, so
// that charts that have it already keep it.
func commonRound(ps []*plan) Margins {
	up := func(v float64) float64 { return math.Ceil(v*100-1e-6) / 100 }
	down := func(v float64) float64 { return math.Floor(v*100+1e-6) / 100 }
	p, least, ratio := ps[0], ps[0].round.least, ps[0].round.ratio
	r := math.Inf(1)
	for _, q := range ps {
		r = math.Min(r, (q.r-q.l)/2)
	}
	r = math.Max(down(r), least)
	var b box
	for { // r only falls, by a hundredth or more
		b = box{math.Inf(-1), math.Inf(-1), math.Inf(1), math.Inf(1)}
		for _, q := range ps {
			o := q.roundRoom(r)
			b = box{math.Max(b.x0, o.x0), math.Max(b.y0, o.y0), math.Min(b.x1, o.x1), math.Min(b.y1, o.y1)}
		}
		b = box{up(b.x0), up(b.y0), down(b.x1), down(b.y1)}
		fits := math.Max(down(math.Min(r, math.Min((b.x1-b.x0)/2, (b.y1-b.y0)/(2*ratio)))), least)
		if fits >= r {
			break
		}
		r = fits
	}
	// within returns the start of the box, size long, in lo to hi and in a
	// chart full px long, no farther from an edge than a margin may be.
	within := func(lo, hi, size, full float64) float64 {
		v := math.Max(lo, math.Min(hi-size, math.Round((lo+hi-size)/2)))
		v = math.Max(full-size-maxMargin, math.Min(maxMargin, v))
		return math.Max(0, math.Min(full-size, v))
	}
	wide, high := float64(2*r), float64(2*r*ratio)
	x, y := within(b.x0, b.x1, wide, p.w), within(b.y0, b.y1, high, p.h)
	return Margins{y, math.Max(p.w-(x+wide), 0), math.Max(p.h-(y+high), 0), x}
}
