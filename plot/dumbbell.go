package plot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
)

// dumbbellRadius is the radius of a Dumbbell's dots, a little larger than
// other dots, whose shapes need not be told apart at a glance.
const dumbbellRadius = 5

// dumbbellParts are the part labels of the second of two Dumbbell marks:
// its value, then the change from the first's.
var dumbbellParts = []string{"", "Change"}

// dumbbellShapes are the shapes Dumbbell marks without a Symbol take, each
// the first that no other mark of the chart has.
var dumbbellShapes = []string{"circle", "diamond", "square", "triangle", "triangle-down", "x"}

// Dumbbell is one series of a dumbbell chart, which compares two or more
// measurements of the same categories: a dot per category, and a line in
// each category from its lowest dot to its highest. The gap is what the eye
// reads, so a dumbbell shows a change or a spread better than two bars do.
// Two to eight Dumbbell marks over the same categories make the chart:
//
//	plot.Dumbbell{Name: "2020", X: states, Y: before},
//	plot.Dumbbell{Name: "2025", X: states, Y: after},
//
// With exactly two marks the second's values carry the change from the
// first ("58; Change +12") in tooltips, native titles, the keyboard reading
// and the data table, and the description counts the categories where it is
// higher, lower and equal. Each mark's dots have a shape of their own (see
// Symbol), so which end is which, and so the direction of a change, never
// rests on color. Dots at one value, or too close to tell apart, stand side
// by side.
//
// With [Chart.Horizontal] there is one row per category, which leaves room
// for long names. Values are positions, not lengths, so the Y axis need not
// include zero, and Y.Log is allowed. Dumbbell marks share their chart only
// with one another and with annotations. The connecting lines belong to no
// series. Chart.Stack and Chart.BarWidth do not apply.
type Dumbbell struct {
	// Name identifies the series in the legend, tooltips and data table.
	Name string
	// X holds the categories, each at most once, the same in every Dumbbell
	// of the chart and in the same order.
	X Categories
	// Y holds one value per category. A missing one (NaN) draws no dot, and
	// the category then has no change.
	Y []float64
	// Slot pins the series to a categorical color; see [Line].
	Slot int
	// Class adds CSS classes to the series; see [Line].
	Class string
	// Symbol is the shape of the dots, one of Dot.Symbol's names. "" picks
	// the first of circle, diamond, square, triangle, triangle-down and x
	// that no other mark of the chart has; a seventh and an eighth mark
	// start over. Give every mark "circle" to tell them apart by color
	// alone.
	Symbol string
}

func (Dumbbell) isMark() {}

// checkGroup checks the marks of kind k, which share a chart only with one
// another and with annotations, and must have the same categories. It
// returns them.
func (p *plan) checkGroup(k seriesKind, why string, cannot func(s, other *series, why string) error) ([]*series, error) {
	var group []*series
	for _, s := range p.series {
		if s.kind == k {
			group = append(group, s)
		}
	}
	if len(group) == 0 {
		return nil, nil
	}
	first := group[0]
	for _, s := range p.series {
		if s.kind != k {
			return nil, cannot(s, first, why)
		}
		a, _ := first.x.(Categories)
		if b, _ := s.x.(Categories); !slices.Equal(a, b) {
			return nil, fmt.Errorf("hyperplot: %s: X differs from mark %d's; %s marks share their categories",
				markDesc(s.mark, k.String(), s.name), first.mark, k)
		}
	}
	return group, nil
}

// checkDumbbells checks the Dumbbell marks of a chart, ties the second of
// two to the first, and gives each mark without a Symbol its shape.
func (p *plan) checkDumbbells(cannot func(s, other *series, why string) error) error {
	group, err := p.checkGroup(kindDumbbell, "a Dumbbell shares a chart only with other Dumbbell marks and annotations", cannot)
	if err != nil || len(group) == 0 {
		return err
	}
	if len(group) == 1 {
		return fmt.Errorf("hyperplot: %s: a dumbbell chart needs 2 or more Dumbbell marks",
			markDesc(group[0].mark, group[0].kind.String(), group[0].name))
	}
	if len(group) == 2 {
		group[1].from = group[0]
	}
	names := make([]string, len(group))
	for i, s := range group {
		names[i] = s.symName
	}
	fillShapes(names)
	for i, s := range group {
		if s.symName == "" {
			s.symName = names[i]
			s.sym, _ = findSymbol(s.symName)
		}
	}
	return nil
}

// fillShapes gives each "" in names the first of dumbbellShapes that no
// other entry has, and starts over when there are more entries than shapes.
func fillShapes(names []string) {
	taken := make(map[string]bool, len(names))
	for _, n := range names {
		taken[n] = true
	}
	next := 0
	for i, n := range names {
		if n != "" {
			continue
		}
		for next < len(dumbbellShapes) && taken[dumbbellShapes[next]] {
			next++
		}
		if next == len(dumbbellShapes) {
			next, taken = 0, nil // more marks than shapes
		}
		names[i] = dumbbellShapes[next]
		next++
	}
}

// dumbbellPartsAt fills out with the parts of point i of the second of two
// Dumbbells.
func (p *plan) dumbbellPartsAt(s *series, i int, out []string) {
	if math.IsNaN(s.hi[i]) {
		return
	}
	out[0] = p.yValue(s.y[i])
	if from := s.from.y[i]; valid(from) {
		out[1] = p.signedValue(s.y[i] - from)
	}
}

// spreadDots returns how far along the key axis each series' dot of
// category i stands from the middle of its band: 0, but for dots whose
// middles are within a radius of one another, which stand side by side in
// mark order, as close as the band makes them. Drawn on one another, only
// the last would show.
func (p *plan) spreadDots(i int) []float64 {
	out := make([]float64, len(p.series))
	var drawn []int
	for k, s := range p.series {
		if !math.IsNaN(s.pyHi[i]) {
			drawn = append(drawn, k)
		}
	}
	at := func(k int) float64 { return p.series[k].pyHi[i] }
	slices.SortStableFunc(drawn, func(a, b int) int {
		switch {
		case at(a) < at(b):
			return -1
		case at(a) > at(b):
			return 1
		}
		return 0
	})
	for len(drawn) > 0 {
		n := 1
		for n < len(drawn) && at(drawn[n])-at(drawn[n-1]) < dumbbellRadius {
			n++
		}
		run := drawn[:n]
		drawn = drawn[n:]
		if n == 1 {
			continue
		}
		slices.Sort(run) // mark order
		step := math.Min(2*dumbbellRadius+ringReach, p.x.band.Step()/float64(n))
		for j, k := range run {
			out[k] = float64((float64(j) - float64(n-1)/2) * step)
		}
	}
	return out
}

// writeDumbbellLinks draws the line of every category that joins its lowest
// dot to its highest, in a group of its own under the series: it is of no
// one series, and it lets the pointer through to what lies under it. It
// works out p.spread, which the dots then read.
func (p *plan) writeDumbbellLinks(w *svg.Writer) {
	if !p.has(kindDumbbell) {
		return
	}
	w.Open("g", svg.A("aria-hidden", "true"), svg.A("pointer-events", "none"))
	p.spread = make([][]float64, len(p.cats))
	for ci := range p.cats {
		p.spread[ci] = p.spreadDots(ci)
		lo, hi := math.Inf(1), math.Inf(-1) // of pixels: hi may be the lower value
		for _, s := range p.series {
			if v := s.pyHi[ci]; !math.IsNaN(v) {
				lo, hi = math.Min(lo, v), math.Max(hi, v)
			}
		}
		if lo >= hi {
			continue // one dot, none, or all at one value
		}
		d := axisPath{turn: p.turn}
		d.move(p.bandCenter(ci), lo).value(hi)
		w.Void("path", svg.A("id", p.id+"-l-"+p.catKey[ci]), svg.A("class", "hp-link"), svg.A("d", d.String()),
			svg.A("fill", "none"), svg.A("stroke", "currentColor"), svg.A("stroke-width", "1"))
	}
	w.Close("g")
}

// writeDumbbell draws one Dumbbell's dots, each with an id, so that a swap
// moves it to its new value.
func (p *plan) writeDumbbell(w *svg.Writer, s *series) {
	for i := range s.y {
		if math.IsNaN(s.pyHi[i]) {
			continue
		}
		cx, cy := p.xy(s.px[i]+p.spread[i][s.index], s.pyHi[i])
		tag, a := "circle", dotAttrs("hp-dot", cx, cy, s.dotRad)
		if s.sym != nil {
			tag, a = "path", symbolAttrs("hp-dot", s.sym, cx, cy, s.dotRad)
		}
		w.Open(tag, append([]svg.Attr{svg.A("id", p.id+"-d-"+s.key+"-"+p.catKey[i])}, a...)...)
		w.Elem("title", p.pointTitle(s, i))
		w.Close(tag)
	}
}

// acrossCats returns " across 12 categories from Ohio to Utah", with word
// for "across", and the X label where there is one.
func (p *plan) acrossCats(word string) string {
	n := len(p.cats)
	if n == 0 {
		return ""
	}
	s := " " + word + " " + strconv.Itoa(n) + " categories"
	if n == 1 {
		s = " " + word + " 1 category"
	}
	if l := p.c.X.Label; l != "" {
		s += " (" + l + ")"
	}
	if n == 1 {
		return s + ", " + p.cats[0]
	}
	return s + " from " + p.cats[0] + " to " + p.cats[n-1]
}

// countList formats each count with its format and joins them, leaving out
// those of 0: "higher in 8, lower in 3, equal in 1".
func countList(formats [3]string, counts [3]int) string {
	var parts []string
	for i, n := range counts {
		if n > 0 {
			parts = append(parts, fmt.Sprintf(formats[i], n))
		}
	}
	return strings.Join(parts, ", ")
}

// compared returns the index countList has for a value that goes from a to
// z: 0 when it is higher, 1 when it is lower and 2 when it is the same.
func compared(a, z float64) int {
	switch {
	case z > a:
		return 0
	case z < a:
		return 1
	}
	return 2
}

// describeDumbbells returns the description of a dumbbell chart after its
// chart type: what it compares, how the second of two marks stands to the
// first, and how many categories lack a value.
func (p *plan) describeDumbbells() string {
	var b strings.Builder
	first, second := p.series[0], p.series[1]
	if len(p.series) == 2 {
		b.WriteString(" comparing " + first.label + " and " + second.label)
	} else {
		names := make([]string, len(p.series))
		for i, s := range p.series {
			names[i] = s.label
		}
		b.WriteString(" comparing " + strconv.Itoa(len(names)) + " series (" + strings.Join(names, ", ") + ")")
	}
	b.WriteString(p.acrossCats("across"))
	gaps, states := 0, [3]int{}
	for i := range p.cats {
		if slices.ContainsFunc(p.series, func(s *series) bool { return math.IsNaN(s.hi[i]) }) {
			gaps++
			continue
		}
		states[compared(first.hi[i], second.hi[i])]++
	}
	if list := countList([3]string{"higher in %d", "lower in %d", "equal in %d"}, states); len(p.series) == 2 && list != "" {
		b.WriteString(": " + second.label + " is " + list)
	}
	b.WriteString(".")
	if !p.hasData() {
		b.WriteString(" No data.")
	} else {
		switch {
		case gaps == 1:
			b.WriteString(" 1 category lacks a value.")
		case gaps > 1:
			b.WriteString(" " + strconv.Itoa(gaps) + " categories lack a value.")
		}
		b.WriteString(" " + p.describeY())
	}
	b.WriteString(p.describeDropped())
	return b.String()
}
