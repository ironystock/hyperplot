package plot

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/ironystock/hyperplot/scale"
)

// This file holds what Axis.Log needs beyond logAxis: which marks may be
// drawn on a log axis, the values it leaves out, and its automatic domain
// (docs/DESIGN.md "Log axes").

// minLogRatio is the narrowest log domain, as a ratio of its ends less
// one. A fixed domain must be wider, and values closer together than this
// count as one value (see logDomain): the difference of two logarithms
// keeps too few digits below it for a client to compute the same
// positions from the domain (spec/spec.md §4.2).
const minLogRatio = 1e-6

// checkLogDomain validates the Zero and Domain of an axis with Log.
func checkLogDomain(name string, a Axis) error {
	if a.Zero {
		return fmt.Errorf("hyperplot: %s axis: Log and Zero cannot both be set", name)
	}
	d := a.Domain
	if d[0] == d[1] {
		return nil // automatic
	}
	if !(valid(d[0]) && valid(d[1]) && d[0] > 0 && d[1] > 0) {
		return fmt.Errorf("hyperplot: %s axis: a log scale needs a positive Domain, got [%v, %v]", name, d[0], d[1])
	}
	if wideLog(math.Min(d[0], d[1]), math.Max(d[0], d[1])) {
		return nil
	}
	return fmt.Errorf("hyperplot: %s axis: the Domain [%v, %v] is too narrow for a log scale", name, d[0], d[1])
}

// wideLog reports whether lo to hi, both positive, is wide enough to be a
// log domain (see minLogRatio).
func wideLog(lo, hi float64) bool { return hi-lo > minLogRatio*lo }

// checkLog checks that every mark can be drawn on the axes that have Log.
// It lists the marks that can, so that a new mark is refused until someone
// has worked out what a log axis means for it:
//
//   - a log y axis takes lines, dots and bubbles, boxes and candles, whose
//     marks are positions. Bars, bins, areas and waterfalls are lengths
//     from zero, which a log axis does not have;
//   - a log x axis takes lines, areas (they fill along y) and dots, over
//     Floats. A candle's body is as wide as the smallest gap between x
//     values, which is no one width on a log axis, and the intervals of a
//     Bins are evenly wide, so that the pointer reads the one it is over;
//   - cells and shapes are drawn to scale, and a log axis would bend them;
//   - Chart.EqualScale compares units per pixel, which vary along a log
//     axis.
//
// A chart with an element mark never gets here (see planEl): a pie has no
// axes, so it ignores Log.
func (p *plan) checkLog() error {
	xLog, yLog := p.c.X.Log, p.c.Y.Log
	if !xLog && !yLog {
		return nil
	}
	if p.c.EqualScale {
		return fmt.Errorf("hyperplot: EqualScale needs linear axes, but the %s axis has Log", map[bool]string{true: "X", false: "Y"}[xLog])
	}
	for _, s := range p.series {
		desc := func() string { return markDesc(s.mark, s.kind.String(), s.name) }
		// Judged on the column's type, not on its values, so that a live
		// chart does not fail on its first point.
		if xLog && s.x != nil && s.x.kind() != xLinear {
			return fmt.Errorf("hyperplot: X axis: Log needs Floats x values; %s has %s", desc(), s.x.kind())
		}
		if yLog {
			switch s.kind {
			case kindLine, kindDot, kindBox, kindCandle, kindDumbbell:
			case kindBar:
				return fmt.Errorf("hyperplot: %s: bars need a linear Y axis; a log axis has no zero", desc())
			case kindArea:
				return fmt.Errorf("hyperplot: %s: areas need a linear Y axis; a log axis has no zero", desc())
			case kindWaterfall:
				return fmt.Errorf("hyperplot: %s: waterfalls need a linear Y axis; a log axis has no zero", desc())
			case kindBullet:
				return fmt.Errorf("hyperplot: %s: bullets need a linear Y axis; a log axis has no zero", desc())
			case kindDiverging:
				return fmt.Errorf("hyperplot: %s: diverging bars need a linear Y axis; a log axis has no zero", desc())
			case kindBins:
				return fmt.Errorf("hyperplot: %s: bins need a linear Y axis; a log axis has no zero", desc())
			case kindCells:
				return fmt.Errorf("hyperplot: %s: cells need a linear Y axis; a log axis would not draw them even", desc())
			default:
				return fmt.Errorf("hyperplot: %s: a %s needs a linear Y axis", desc(), s.kind)
			}
		}
		if xLog {
			switch s.kind {
			case kindLine, kindArea, kindDot:
			case kindCandle:
				return fmt.Errorf("hyperplot: %s: candles need a linear X axis; a log axis would not draw them evenly wide", desc())
			case kindBins:
				return fmt.Errorf("hyperplot: %s: bins need a linear X axis; a log axis would not draw them evenly wide", desc())
			case kindCells:
				return fmt.Errorf("hyperplot: %s: cells need a linear X axis; a log axis would not draw them even", desc())
			default:
				return fmt.Errorf("hyperplot: %s: a %s needs a linear X axis", desc(), s.kind)
			}
		}
	}
	for _, a := range p.annots {
		if a.kind == annShape {
			return fmt.Errorf("hyperplot: %s: a Shape needs linear axes, but the %s axis has Log", a.desc(), map[bool]string{true: "X", false: "Y"}[xLog])
		}
	}
	return nil
}

// positive reports whether v is a value a log axis can place.
func positive(v float64) bool { return valid(v) && v > 0 }

// logDrop counts what a log axis leaves out of a series, for the
// description (see describeDropped). Only points that would have been
// drawn on a linear axis count.
type logDrop struct {
	x int   // points whose x is at or below zero
	y []int // the indices of points whose y alone is, or a price of a Candle
	// Of a Box: samples at or below zero, and summaries reaching there.
	samples, stats int
}

// dropNonPositive makes every value at or below zero on a log axis a
// missing value, before the edges, the extents and the layout look at
// it, so that all of them treat it as they treat any missing value. It
// writes to copies: the columns are the caller's.
func (p *plan) dropNonPositive() {
	if p.c.X.Log {
		for _, s := range p.series {
			s.dropX()
		}
		for _, a := range p.annots {
			a.dropX()
		}
	}
	if !p.c.Y.Log {
		return
	}
	nan := math.NaN()
	for _, s := range p.series {
		switch s.kind {
		case kindBox:
			s.dropBox()
			continue
		case kindCandle:
			s.dropCandles()
			continue
		}
		var ys []float64
		for i, y := range s.y {
			if !valid(y) || y > 0 {
				continue
			}
			if ys == nil {
				ys = slices.Clone(s.y)
			}
			ys[i] = nan
			if _, ok := keyOf(s.x, i); ok && !s.missingSize(i) {
				s.dropped.y = append(s.dropped.y, i)
			}
		}
		if ys != nil {
			s.y = ys
		}
	}
	for i := range p.rules {
		if !positive(p.rules[i].Y) {
			p.rules[i].Y = nan
		}
	}
	for _, a := range p.annots {
		if a.kind == annSpanY && !positive(a.yTo) {
			a.yFrom, a.yTo = nan, nan // wholly off the axis
		}
	}
}

// dropX makes the x values at or below zero of a series on a log x axis
// missing.
func (s *series) dropX() {
	x, ok := s.x.(Floats)
	if !ok {
		return
	}
	var xs Floats
	for i, v := range x {
		if !valid(v) || v > 0 {
			continue
		}
		if xs == nil {
			xs = slices.Clone(x)
		}
		xs[i] = math.NaN()
		if valid(s.y[i]) && !s.missingSize(i) && (i >= len(s.base) || valid(s.base[i])) {
			s.dropped.x++
		}
	}
	if xs != nil {
		s.x = xs
	}
}

// dropX makes the values at or below zero of a RuleX, and the ranges of a
// SpanX that end there, missing on a log x axis. A range that only starts
// there keeps its start: it is drawn from the plot's left edge (see
// annotX).
func (a *annot) dropX() {
	switch a.kind {
	case annRuleX:
		if x, ok := a.x.(Floats); ok {
			x = slices.Clone(x)
			for i, v := range x {
				if !positive(v) {
					x[i] = math.NaN()
				}
			}
			a.x = x
		}
	case annSpanX:
		if to, ok := a.to.(Floats); ok {
			to = slices.Clone(to)
			for i, v := range to {
				if !positive(v) {
					to[i] = math.NaN()
				}
			}
			a.to = to
		}
	}
}

// dropBox leaves the samples at or below zero out of a Box on a log y
// axis, so that its quartiles, whiskers and count are those of the rest,
// and the summaries that reach there out altogether.
func (s *series) dropBox() {
	if s.stats != nil {
		var stats []BoxStats
		for i, st := range s.stats {
			b, _ := statsSummary(st)
			if !b.ok || b.low > 0 {
				continue
			}
			if stats == nil {
				stats = slices.Clone(s.stats)
			}
			stats[i].Low = math.NaN()
			s.dropped.stats++
		}
		if stats != nil {
			s.stats = stats
		}
		return
	}
	var samples [][]float64
	for i, vs := range s.samples {
		n := 0
		for _, v := range vs {
			if valid(v) && v <= 0 {
				n++
			}
		}
		if n == 0 {
			continue
		}
		if samples == nil {
			samples = slices.Clone(s.samples)
		}
		kept := make([]float64, 0, len(vs)-n)
		for _, v := range vs {
			if positive(v) {
				kept = append(kept, v)
			}
		}
		samples[i] = kept
		s.dropped.samples += n
	}
	if samples != nil {
		s.samples = samples
	}
}

// dropCandles makes every candle with a price at or below zero missing on
// a log y axis. One whose prices are out of order stays that.
func (s *series) dropCandles() {
	var ys []float64
	for i := range s.y {
		if s.candleState(i) != candleDrawn || s.low[i] > 0 { // Low is the lowest
			continue
		}
		if ys == nil {
			ys = slices.Clone(s.y)
		}
		s.dropped.y = append(s.dropped.y, i)
		ys[i] = math.NaN()
	}
	if ys != nil {
		s.y = ys
	}
}

// logDomain returns the automatic domain of a log axis, before it is
// rounded, for the extent lo to hi of its values (lo > hi for none): 1 to
// 10 without values, and a decade around values too close together to
// span an axis (see minLogRatio).
func logDomain(lo, hi float64) (float64, float64) {
	if lo > hi {
		return 1, 10
	}
	if wideLog(lo, hi) {
		return lo, hi
	}
	const halfDecade = 3.1622776601683795 // √10
	return math.Max(lo/halfDecade, math.SmallestNonzeroFloat64), math.Min(hi*halfDecade, maxAbs)
}

// niceLog returns s.Nice(), keeping each end that rounding would take
// past the largest value plotted.
func niceLog(s scale.Log) scale.Log {
	n := s.Nice()
	for i := range n.Domain {
		if !positive(n.Domain[i]) {
			n.Domain[i] = s.Domain[i]
		}
	}
	return n
}

// logYTicks returns the ticks of the log y axis for count, or for the
// largest smaller count that puts their labels at least room px apart, and
// that count. The ticks of a log axis crowd toward the top of a decade, so
// the average spacing count stands for does not keep them apart on a short
// plot. When no count with two ticks or more does, it draws every k-th
// tick of the last one that has them.
func (p *plan) logYTicks(count int, room float64) ([]float64, int) {
	apart := func(ticks []float64) bool {
		for i := 1; i < len(ticks); i++ {
			if math.Abs(p.y.Map(ticks[i])-p.y.Map(ticks[i-1])) < room {
				return false
			}
		}
		return true
	}
	ticks := p.y.Ticks(count)
	for !apart(ticks) && count > 1 {
		fewer := p.y.Ticks(count - 1)
		if len(fewer) < 2 {
			break
		}
		ticks, count = fewer, count-1
	}
	for k, all := 2, ticks; !apart(ticks) && k < len(all); k++ {
		ticks = nil
		for i := 0; i < len(all); i += k {
			ticks = append(ticks, all[i])
		}
	}
	return ticks, count
}

// bubbleFitLog is bubbleFit on a log axis: the same rule in decades, so
// that a bubble's radius is the same distance wherever it lies. A log
// axis has no zero for the domain to stop at. An end it moves is then
// rounded outward to three significant digits, so that it reads well and
// does not hang on the last bit of a power.
func (p *plan) bubbleFitLog(n [2]float64, plotLen, rMax float64, value func(s *series, i int) float64) ([2]float64, bool) {
	l := [2]float64{math.Log10(n[0]), math.Log10(n[1])}
	fit, moved := p.bubbleFit(l, plotLen, rMax, false, func(s *series, i int) float64 { return math.Log10(value(s, i)) })
	if !moved {
		return n, false
	}
	d := n
	if fit[0] < l[0] {
		d[0] = math.Min(n[0], roundOut(math.Pow(10, fit[0]), false))
	}
	if fit[1] > l[1] {
		d[1] = math.Max(n[1], roundOut(math.Pow(10, fit[1]), true))
	}
	if !positive(d[0]) || !positive(d[1]) {
		return n, false
	}
	return d, d != n
}

// roundOut rounds v, positive, to three significant digits, up or down. It
// returns v itself where float64 has too few digits for that.
func roundOut(v float64, up bool) float64 {
	if !(v > 1e-300 && v <= maxAbs) {
		return v
	}
	e := int(math.Floor(math.Log10(v))) - 2
	m := math.Floor(v / math.Pow(10, float64(e)))
	at := func(m float64) float64 {
		f, _ := strconv.ParseFloat(strconv.FormatFloat(m, 'f', 0, 64)+"e"+strconv.Itoa(e), 64)
		return f
	}
	// The division may be off by its last bit: start one below or above.
	if up {
		for m--; at(m) < v; m++ {
			if m > 1e4 {
				return v
			}
		}
	} else {
		for m++; at(m) > v; m-- {
			if m < 1 {
				return v
			}
		}
	}
	return at(m)
}

// describeDropped returns the description's sentences on the values a log
// axis left out, each starting with a space, or "" for none. A point left
// out for its y is not counted when its x lies outside the x domain, as it
// would have had no row either; one left out for its x always is.
func (p *plan) describeDropped() string {
	points, candles, samples, stats := 0, 0, 0, 0
	for _, s := range p.series {
		n := s.dropped.x
		for _, i := range s.dropped.y {
			if p.xInDomain(s, i) {
				n++
			}
		}
		if s.kind == kindCandle {
			candles += n
		} else {
			points += n
		}
		samples += s.dropped.samples
		stats += s.dropped.stats
	}
	out := ""
	add := func(n int, one, many string) {
		switch n {
		case 0:
		case 1:
			out += " 1 " + one
		default:
			out += " " + strconv.Itoa(n) + " " + many
		}
	}
	add(points, "value at or below zero is not shown.", "values at or below zero are not shown.")
	add(candles, "candle with a price at or below zero is not shown.", "candles with a price at or below zero are not shown.")
	add(samples, "sample at or below zero is left out.", "samples at or below zero are left out.")
	add(stats, "summary with a value at or below zero is not shown.", "summaries with a value at or below zero are not shown.")
	return out
}
