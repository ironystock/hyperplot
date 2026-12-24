package plot

import (
	"fmt"
	"math"
	"strings"
)

// Diverging is one level of a diverging stacked bar chart, such as one
// answer of a survey from "Strongly disagree" to "Strongly agree". Two to
// eight Diverging marks over the same categories, listed from the most
// negative level to the most positive, make the chart: the first half
// stacks below (left of) a center line, the second half above (right of)
// it, so that the balance of each category shows at a glance.
//
//	plot.Diverging{Name: "Disagree", X: questions, Y: disagree},
//	plot.Diverging{Name: "Neutral", X: questions, Y: neutral, Neutral: true},
//	plot.Diverging{Name: "Agree", X: questions, Y: agree},
//
// With an odd count the middle mark must set Neutral: it stands centered on
// the line, half on either side, in neutral ink. With an even count no mark
// may.
//
// Values are magnitudes, and are drawn as given: shares are not scaled to
// add up to 100. The value axis is labeled with magnitudes on both sides,
// and Y.Format is given magnitudes; it reaches as far on one side as on the
// other unless Y.Domain is set, so data on one side alone leaves the other
// empty. In the signed scale the axis, [RuleY] and Y.Domain use, the lower
// (left) side is negative.
//
// With [Chart.Horizontal] there is one row per category, the usual form for
// a survey, whose questions are long. Unpinned levels take color slots in
// order, the neutral one the slot after all others, so that levels that
// touch have colors chosen to be told apart; the order of the segments is
// that of the legend. Diverging marks share their chart only with one
// another and with annotations. Lengths need a zero, so Y.Log is an error.
// Chart.Stack does not apply.
//
// A single series with gains and losses needs none of this: a [Bar] draws
// values below zero downward from the baseline.
type Diverging struct {
	// Name is the level, as the legend, tooltips and data table show it.
	Name string
	// X holds the categories, each at most once, the same in every
	// Diverging of the chart and in the same order.
	X Categories
	// Y holds one magnitude per category; a missing value (NaN) or one
	// below 0 draws nothing.
	Y []float64
	// Slot pins the level to a categorical color; see [Line].
	Slot int
	// Neutral centers the level on the line; see above.
	Neutral bool
	// Class adds CSS classes to the series; see [Line].
	Class string
}

func (Diverging) isMark() {}

// checkDivergings checks the Diverging marks of a chart.
func (p *plan) checkDivergings(cannot func(s, other *series, why string) error) error {
	group, err := p.checkGroup(kindDiverging, "a Diverging shares a chart only with other Diverging marks and annotations", cannot)
	n := len(group)
	if err != nil || n == 0 || n > maxSeries { // the count's own error comes later
		return err
	}
	desc := func(s *series) string { return markDesc(s.mark, s.kind.String(), s.name) }
	if n == 1 {
		return fmt.Errorf("hyperplot: %s: a diverging bar chart needs 2 or more Diverging marks", desc(group[0]))
	}
	for i, s := range group {
		if s.neutral && (n%2 == 0 || i != n/2) {
			why := "Neutral is set on a mark that is not the middle one"
			if n%2 == 0 {
				why = fmt.Sprintf("Neutral is set, but %d Diverging marks have no middle one", n)
			}
			return fmt.Errorf("hyperplot: %s: %s", desc(s), why)
		}
	}
	if n%2 == 1 && !group[n/2].neutral {
		return fmt.Errorf("hyperplot: %s: %d Diverging marks without a Neutral middle; an odd count needs one", desc(group[n/2]), n)
	}
	return nil
}

// divergingEdges fills the edges of the chart's Diverging levels, which
// share their categories: the neutral one from -n/2 to n/2, and the others
// outward from there. lo is a segment's inner end and hi its outer, below 0
// on the negative side. The outermost segment on each side is rounded.
func (p *plan) divergingEdges() {
	n := len(p.series)
	for _, s := range p.series {
		s.lo, s.hi, s.round = make([]float64, len(s.y)), make([]float64, len(s.y)), make([]bool, len(s.y))
		for i := range s.y {
			s.lo[i], s.hi[i] = math.NaN(), math.NaN()
		}
	}
	for i := range p.cats {
		start := 0.0
		if s := p.series[n/2]; s.neutral && valid(s.y[i]) && s.y[i] >= 0 {
			start = s.y[i] / 2
			s.lo[i], s.hi[i] = 0-start, start // 0-0 is 0, where -0 has a sign
		}
		// side stacks levels from the one next to the center outward.
		side := func(from, step int, sign float64) {
			at, outer := start, -1
			for k := from; k >= 0 && k < n; k += step {
				s := p.series[k]
				v := s.y[i]
				if !valid(v) || v < 0 || !valid(at+v) {
					continue
				}
				s.lo[i], s.hi[i] = 0+float64(sign*at), 0+float64(sign*(at+v))
				at += v
				if v > 0 {
					outer = k
				}
			}
			if outer >= 0 {
				p.series[outer].round[i] = true
			}
		}
		side(n/2-1, -1, -1)
		side(n-n/2, 1, 1)
	}
}

// divergingDomain makes a Y extent reach as far on one side of zero as on
// the other.
func divergingDomain(lo, hi float64) (float64, float64) {
	m := math.Max(math.Abs(lo), math.Abs(hi))
	if lo > hi || m == 0 { // no data, or all zeros
		m = 1
	}
	return -m, m
}

// yTickFormat returns the formatter of the Y axis's tick labels: Y.Format,
// or one for the ticks as they are spaced. The axis of Diverging marks is
// labeled with magnitudes on both sides, also in a chart that waits for its
// series beside others of them (see Align).
func (p *plan) yTickFormat(ticks []float64, count int) func(float64) string {
	format := p.c.Y.Format
	if format == nil {
		format = p.y.TickFormat(ticks, count)
	}
	if !p.has(kindDiverging) && !(len(p.series) == 0 && p.c.Y.shared.sizes) {
		return format
	}
	return func(v float64) string { return format(math.Abs(v)) }
}

// valueAt names a place on the Y axis, a rule's or an end of a range, for
// the description.
func (p *plan) valueAt(v float64) string {
	if p.has(kindDiverging) {
		return p.fromCenter(v)
	}
	return p.yValue(v)
}

// fromCenter says where v lies on the axis of Diverging marks, whose
// labels give no sign: "20% below the center line".
func (p *plan) fromCenter(v float64) string {
	side := "above"
	switch {
	case v == 0:
		return "the center line"
	case p.turn && v < 0:
		side = "left of"
	case p.turn:
		side = "right of"
	case v < 0:
		side = "below"
	}
	return p.yValue(math.Abs(v)) + " " + side + " the center line"
}

// describeDivergings returns the description of a diverging bar chart after
// its chart type.
func (p *plan) describeDivergings() string {
	var b strings.Builder
	n := len(p.series)
	fmt.Fprintf(&b, " of %d levels from %s to %s", n, p.series[0].label, p.series[n-1].label)
	if s := p.series[n/2]; s.neutral {
		b.WriteString(", " + s.label + " centered")
		if len(p.cats) > 0 {
			b.WriteString(",")
		}
	}
	b.WriteString(p.acrossCats("for") + ".")
	if !p.hasData() {
		b.WriteString(" No data.")
		return b.String()
	}
	bad := 0
	for _, s := range p.series {
		for _, v := range s.hi {
			if math.IsNaN(v) {
				bad++
			}
		}
	}
	if bad > 0 {
		b.WriteString(" " + plural(int64(bad), "value") + " missing.")
	}
	d := p.y.Domain()
	lo, hi := math.Min(d[0], d[1]), math.Max(d[0], d[1])
	b.WriteString(" " + axisRole("Values", p.c.Y.Label))
	if lo == -hi {
		b.WriteString(" up to " + p.yValue(hi) + " on either side of the center line.")
	} else {
		b.WriteString(" from " + p.fromCenter(lo) + " to " + p.fromCenter(hi) + ".")
	}
	return b.String()
}
