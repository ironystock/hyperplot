package plot

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
)

// targetThick is the thickness of a target mark, along the value axis.
const targetThick = 3

// bulletParts are the part labels of a bullet's value: the measure itself,
// then its target and its range, each only when the mark has any.
var bulletParts = []string{"", "Target", "Range"}

// Bullet compares one measure per category with a target, on a background
// of qualitative ranges such as poor, satisfactory and good: a thin bar
// from zero, with a short thick line across it at the target. Unlike a
// [Gauge] it puts many measures on one scale, in little room, and lengths
// are easier to compare than angles.
//
//	plot.Bullet{Name: "Revenue", X: regions, Y: revenue, Target: goals,
//		Ranges: []plot.Range{{150, "Poor"}, {225, "Satisfactory"}, {300, "Good"}}}
//
// With [Chart.Horizontal] the bars run to the right, one row per category,
// which leaves room for long names. The ranges and targets then turn with
// them.
//
// Tooltips, the table, the native titles and the keyboard reading say the
// value, its target and the range it falls in ("270 K; Target 250 K; Range
// Good"), so that shade alone never carries a range. A value above the
// last range reads "above Good".
//
// A chart holds at most one Bullet, and it shares its chart only with
// annotations: for measures on different scales, use one chart each. The
// Y domain covers zero, every value, every target and the last range. Bars
// need a zero, so Y.Log is an error. Data never makes Render fail: a
// missing value (NaN, ±Inf, beyond ±1e300) draws no bar, and still shows
// its category's ranges and target.
type Bullet struct {
	// Name is what the bars measure, such as "Revenue".
	Name string
	// X holds the categories, each at most once.
	X Categories
	// Y holds one value per category.
	Y []float64
	// Target optionally holds one target per category; a missing one (NaN)
	// draws none. nil means the chart has no targets.
	Target []float64
	// Ranges are the qualitative ranges behind every bar, from the start
	// of the axis up, at most 5; 3 is usual. The first covers everything
	// up to its To, values below zero included.
	Ranges []Range
	// Slot pins the bars to a categorical color; see [Line].
	Slot int
	// Class adds CSS classes to the series; see [Line].
	Class string
}

func (Bullet) isMark() {}

// checkBullet validates a Bullet, but for what every mark over categories
// is checked for.
func (s *series) checkBullet(n int, desc func() string) (err error) {
	if s.target != nil && len(s.target) != n {
		return fmt.Errorf("hyperplot: %s: Target has %d values but X has %d", desc(), len(s.target), n)
	}
	s.ranges, err = checkRanges(s.ranges, "hyperplot: "+desc()+": ")
	return err
}

// hasTarget reports whether point i of a Bullet has a target.
func (s *series) hasTarget(i int) bool { return i < len(s.target) && valid(s.target[i]) }

// bulletPartLabels returns the part labels of a Bullet's values: a column
// for targets and one for ranges only when the mark has them.
func (s *series) bulletPartLabels() []string {
	switch {
	case s.target != nil && s.ranges != nil:
		return bulletParts
	case s.target != nil:
		return bulletParts[:2]
	case s.ranges != nil:
		return []string{"", "Range"}
	}
	return nil // plain values
}

// bulletPartsAt fills out with the parts of point i of a Bullet. A point
// with a target and no value has the target alone.
func (p *plan) bulletPartsAt(s *series, i int, out []string) {
	if s.target != nil && s.hasTarget(i) {
		out[1] = p.partText(s.target[i])
	}
	if v := s.y[i]; valid(v) {
		out[0] = p.partText(v)
		if s.ranges != nil {
			out[len(out)-1] = p.rangeText(s.ranges, rangeAt(s.ranges, v), math.NaN())
		}
	}
}

// bulletExtents joins a Bullet's targets and ranges to the y extent.
func (p *plan) bulletExtents(s *series) {
	join := func(v float64) { p.yLo, p.yHi = math.Min(p.yLo, v), math.Max(p.yHi, v) }
	for i := range s.target {
		if s.hasTarget(i) {
			join(s.target[i])
		}
	}
	// Every end, not the last alone: ranges can end below zero.
	for _, r := range s.ranges {
		join(r.To)
	}
}

// bulletWidth returns the start and thickness of a Bullet's ranges in a
// band, relative to the band's start, and its bar's and its target's
// thickness, each centered on the ranges: a third and two thirds of them.
func (p *plan) bulletWidth() (offset, thick, bar, target float64) {
	offset, thick = p.groupGeometry(0, 1)
	bar = math.Max(math.Round(thick/3), math.Min(2, thick))
	target = math.Max(math.Round(thick*2/3), math.Min(4, thick))
	return offset, thick, bar, target
}

// rangeSpan returns where range i of a Bullet is drawn along the value
// axis, in px, cut to the plot, and whether any of it is.
func (p *plan) rangeSpan(s *series, i int) (from, to float64, ok bool) {
	d := p.y.Domain()
	lo, hi := math.Min(d[0], d[1]), math.Max(d[0], d[1])
	a, b := lo, math.Min(s.ranges[i].To, hi)
	if i > 0 {
		a = math.Max(lo, s.ranges[i-1].To)
	}
	return p.yPixel(a), p.yPixel(b), a < b
}

// writeRanges writes g.hp-ranges, a Bullet's ranges, under the marks and
// under the band highlight: a path per range, whose shade every category
// shares, and one of the lines that end them. The lines keep neighbors
// apart where their shades alone would not.
func (p *plan) writeRanges(w *svg.Writer) {
	i := slices.IndexFunc(p.series, func(s *series) bool { return s.ranges != nil })
	if i < 0 {
		return
	}
	s := p.series[i]
	offset, thick, _, _ := p.bulletWidth()
	w.Open("g", svg.A("class", "hp-ranges"), svg.A("aria-hidden", "true"))
	edges := axisPath{turn: p.turn}
	for ri := range s.ranges {
		from, to, ok := p.rangeSpan(s, ri)
		d := axisPath{turn: p.turn}
		for ci := range p.cats {
			if k := p.x.band.MapIndex(ci) + offset; ok {
				d.move(k, from).value(to).key(k + thick).value(from).close()
			}
		}
		if ok && s.ranges[ri].To == p.yInDomain(s.ranges[ri].To) {
			v := crisp(to)
			if !p.turn && v > p.b || p.turn && v > p.r {
				v-- // inside the plot
			}
			for ci := range p.cats {
				k := p.x.band.MapIndex(ci) + offset
				edges.move(k, v).key(k + thick)
			}
		}
		// A range outside a fixed domain keeps its path, empty, so that a
		// morph, which matches these by position, keeps every range's.
		w.Void("path", svg.A("class", rangeClass(ri)), svg.A("d", d.String()),
			svg.A("fill", "currentColor"), svg.A("fill-opacity", rangeOpacity[len(s.ranges)][ri]))
	}
	w.Void("path", svg.A("class", "hp-range-edge"), svg.A("d", edges.String()),
		svg.A("fill", "none"), svg.A("stroke", "currentColor"), svg.A("stroke-opacity", "0.7"))
	w.Close("g")
}

// yInDomain returns v moved into the Y domain.
func (p *plan) yInDomain(v float64) float64 {
	d := p.y.Domain()
	return math.Max(math.Min(d[0], d[1]), math.Min(math.Max(d[0], d[1]), v))
}

// writeBullet draws a Bullet's bars and, over each, its target. Both are
// paths with an id, so that a swap moves them. A bar's ends are square: its
// end is the value, and a rounded one would blur it at this size.
func (p *plan) writeBullet(w *svg.Writer, s *series) {
	offset, thick, bar, target := p.bulletWidth()
	cats, _ := s.x.(Categories)
	rect := func(mid, across, from, to float64) string {
		d := axisPath{turn: p.turn}
		return d.move(mid-across/2, from).value(to).key(mid + across/2).value(from).close().String()
	}
	for i, cat := range cats {
		ci := p.catIdx[cat]
		mid := p.x.band.MapIndex(ci) + offset + thick/2
		id := s.key + "-" + p.catKey[ci]
		if !math.IsNaN(s.pyHi[i]) {
			w.Open("path", svg.A("id", p.id+"-b-"+id), svg.A("class", "hp-bar hp-bullet"),
				svg.A("d", rect(mid, bar, s.pyLo[i], s.pyHi[i])), svg.A("fill", "currentColor"))
			w.Elem("title", p.pointTitle(s, i))
			w.Close("path")
		}
		if s.hasTarget(i) {
			v := p.yPixel(s.target[i])
			w.Open("path", svg.A("id", p.id+"-t-"+id), svg.A("class", "hp-target"),
				svg.A("d", rect(mid, target, v-targetThick/2., v+targetThick/2.)), svg.A("fill", "currentColor"))
			w.Elem("title", p.pointTitle(s, i))
			w.Close("path")
		}
	}
}

// bulletLegend returns the keys of a Bullet: the measure, the targets and
// the ranges (see rangeKeys).
func (s *series) bulletLegend() []legendEntry {
	es := []legendEntry{{slot: s.slot, extra: s.css, label: s.label, key: keySwatch}}
	if s.target != nil {
		es = append(es, targetKey)
	}
	return append(es, rangeKeys(s.ranges)...)
}

// describeBullet returns what the description says of a Bullet after its
// chart type: the series, its targets and its ranges with their ends, and
// how many categories have no value.
func (p *plan) describeBullet(s *series) string {
	var b strings.Builder
	b.WriteString(" of " + s.label)
	targets, bad := 0, 0
	for i := range s.y {
		if s.hasTarget(i) {
			targets++
		}
		if !valid(s.y[i]) {
			bad++
		}
	}
	with := " with "
	if targets > 0 {
		b.WriteString(with + "targets")
		with = " and "
	}
	if s.ranges != nil {
		b.WriteString(with + p.describeRanges(s.ranges))
	}
	b.WriteString(".")
	switch {
	case bad == len(s.y):
		b.WriteString(" No data.")
	case bad > 0:
		b.WriteString(" " + plural(int64(bad), "value") + " missing.")
	}
	if len(p.cats) > 0 {
		b.WriteString(" " + p.describeX())
	}
	if p.hasData() {
		b.WriteString(" " + p.describeY())
	}
	return b.String()
}

// describeRanges lists ranges with their ends: "3 ranges (Poor up to 150 K,
// Satisfactory up to 225 K, Good up to 300 K)".
func (p *plan) describeRanges(rs []Range) string {
	parts := make([]string, len(rs))
	for i, r := range rs {
		parts[i] = strings.TrimLeft(r.Label+" up to "+p.yValue(r.To), " ")
	}
	return plural(int64(len(rs)), "range") + " (" + strings.Join(parts, ", ") + ")"
}

// bulletKeyed reports whether a chart's Bullet has keys that nothing else
// in the chart explains, for which the legend shows by itself.
func (p *plan) bulletKeyed() bool {
	return slices.ContainsFunc(p.series, func(s *series) bool {
		return s.kind == kindBullet && len(s.bulletLegend()) > 1
	})
}
