package plot

import "math"

// snapDots centers the points of each Dot (plain or bubble) whose y value
// lies on a drawn horizontal line (in a horizontal chart, a vertical one:
// swap x and y below) onto that line as it is drawn. Rules
// and the baseline are drawn on half pixels (see crisp), up to 1 px from
// where their value maps, so a dot at a rule's value would otherwise sit
// beside it. A point moves in y only: onto a RuleY inside the Y domain
// whose Y equals its y value, or onto the zero line (see baselineY) when
// its y value is 0 and the baseline is drawn (not X.NoLine).
//
// Values are compared exactly, never by pixel distance. No point moves in
// x, not even one at a RuleX's value: its x stays where its key maps,
// which the hover metadata promises (spec/spec.md §4.2). The baseline at
// the plot bottom (a chart without bars, areas or a waterfall, or whose Y
// domain leaves out 0), gridlines and ticks do not move dots; nor are a
// Line's Points or end dots moved, since the line itself passes through
// the exact position. Everything that reads a dot's position (the circle,
// its hover point in mode xy, dot labels and their obstacles) reads s.px
// and s.pyHi, so it runs once, after annotLayout and before anything
// reads them. The arrays are the plan's own, so the Chart is not touched.
// It keeps each move in s.snapY, so that a dot label is fitted to the
// plot where it would be around the mapped point (see dotLabelItem.fits)
// and moves with its dot rather than changing side when the snap takes a
// dot at the plot's edge half a pixel past it.
func (p *plan) snapDots() {
	var ys map[float64]float64 // y value → the drawn y of its line
	if p.zeroLine() && !p.c.X.NoLine {
		ys = map[float64]float64{0: p.baselineY()}
	}
	rules, rys := p.visibleRules()
	for i, r := range rules {
		if ys == nil {
			ys = make(map[float64]float64, len(rules))
		}
		ys[r.Y] = rys[i]
	}
	if ys == nil {
		return
	}
	for _, s := range p.series {
		if s.kind != kindDot {
			continue
		}
		for i := range s.pyHi {
			if math.IsNaN(s.pyHi[i]) {
				continue
			}
			y, ok := ys[s.hi[i]]
			if !ok || y == s.pyHi[i] {
				continue
			}
			if s.snapY == nil {
				s.snapY = make([]float64, len(s.pyHi))
			}
			s.snapY[i] = y - s.pyHi[i]
			s.pyHi[i] = y
		}
	}
}
