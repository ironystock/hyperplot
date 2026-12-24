package plot

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/internal/textwidth"
)

// gaugeParts are the part labels of a gauge's value: the value itself, its
// target, its range and the ends of its scale.
var gaugeParts = []string{"", "Target", "Range", "Scale"}

const (
	// gaugeFrom is where a gauge's scale starts, in turns clockwise from 12
	// o'clock; it runs over half a turn, to 3 o'clock.
	gaugeFrom = 0.75
	// gaugeReach is the room around the arc, for the target's line.
	gaugeReach = 3
)

// Gauge shows one value on a scale that runs over the top half of a
// circle, such as a load from 0% to 100%, with optional ranges and a
// target. Its value is written in the middle, over the name of the range
// it falls in.
//
//	plot.Gauge{Name: "CPU", Value: 72, Max: 100, Target: 80,
//		Ranges: []plot.Range{{50, "Low"}, {80, "Good"}, {100, "High"}}}
//
// Prefer a [Bullet] when several values stand side by side, when room is
// scarce, or when readers compare values: lengths on one scale are easier
// to compare than angles. A gauge suits one number that a reader watches.
//
// A Gauge is drawn alone: any other mark or annotation in its chart is an
// error. Tooltips, the table and the keyboard reading say the value, its
// target, its range and the scale ("72%; Target 80%; Range Good; Scale 0%
// to 100%"). A missing Value (NaN, ±Inf, beyond ±1e300) draws the scale
// alone and reads "no data". A Value outside the scale is drawn at the
// scale's end, written as it is, and with Ranges reads "above the scale"
// or "below the scale".
//
// A Gauge has no axes: it takes Format, Unit and Label (which names it
// when Name is empty) of Chart.Y, and no other field of an axis. Stack,
// BarWidth, BarRadius, KeyOrder, DirectLabels, EqualScale, Bubble and the
// axes' other fields have no effect. The text at the ends of the scale and
// under the value uses TypeSizes.Tick. A gauge does not animate: a new
// value is drawn at once.
type Gauge struct {
	// Name is what the gauge measures, such as "CPU".
	Name string
	// Value is the value shown. NaN means there is none.
	Value float64
	// Min and Max are the ends of the scale. Both must be finite, and Min
	// below Max.
	Min, Max float64
	// Ranges are the qualitative ranges of the scale, from Min up, at most
	// 5; 3 is usual. Each must end above Min and not above Max.
	Ranges []Range
	// Target is a value to compare with, marked by a line across the arc.
	// Like Value it is a number whose zero is a target of 0: set it to
	// math.NaN() for none. One outside the scale is not drawn, but read.
	Target float64
	// Slot pins the value's arc to a categorical color; see [Line].
	Slot int
	// Class adds CSS classes to the series; see [Line].
	Class string
}

func (Gauge) isMark() {}

// gauge is a Gauge as an elMark: one group and one row, whose target is
// the whole arc.
type gauge struct {
	Gauge
	ranges []Range
	rng    string // the text of the value's range, "" for none
	text   string // the value's text, "" for none

	// Set by layout: the arc, and the row of text under it.
	annulus
	textY       float64
	left, right float64
}

func (m *gauge) markName() string { return m.Name }

func (m *gauge) build(p *plan, marks []markView) (*elChart, error) {
	if len(marks) > 1 {
		// Name the Gauge and the first other mark, the later one first.
		i := slices.IndexFunc(marks, func(v markView) bool { return v.el == elMark(m) })
		a, b := marks[max(i, 1)], marks[0]
		return nil, fmt.Errorf("hyperplot: %s cannot share a chart with %s: a Gauge is drawn alone", a.desc(), b.desc())
	}
	pre := "hyperplot: " + marks[0].desc() + ": "
	css, err := authorClass(m.Class, pre)
	if err != nil {
		return nil, err
	}
	if m.Slot < 0 || m.Slot > maxSeries {
		return nil, fmt.Errorf("%sSlot %d is outside 1–8 (0 picks one)", pre, m.Slot)
	}
	if !valid(m.Min) || !valid(m.Max) {
		return nil, fmt.Errorf("%sMin and Max must be finite", pre)
	}
	if m.Min >= m.Max {
		return nil, fmt.Errorf("%sMin %v is not less than Max %v", pre, m.Min, m.Max)
	}
	if m.ranges, err = checkRanges(m.Ranges, pre); err != nil {
		return nil, err
	}
	for i, r := range m.ranges {
		if r.To <= m.Min || r.To > m.Max {
			return nil, fmt.Errorf("%srange %d ends at %v, outside the scale from %v to %v", pre, i+1, r.To, m.Min, m.Max)
		}
	}

	g := elGroup{name: validText(m.Name), slot: max(m.Slot, 1), class: css}
	if g.name == "" {
		g.name = validText(p.c.Y.Label)
	}
	g.id = g.name
	if g.name == "" { // as an unnamed series (spec/spec.md §4.1)
		g.name, g.id = "Series 1", "#0"
	}
	g.over = func(w *svg.Writer) { m.draw(p.id+"-t-"+hash8(g.id)+"-"+hash8(g.name), w) }
	parts := make([]string, len(gaugeParts))
	if valid(m.Value) {
		m.text = p.partText(m.Value)
		m.rng = m.rangeName(p)
		parts[0], parts[2], parts[3] = m.text, m.rng, m.scaleText(p)
		if valid(m.Target) {
			parts[1] = p.partText(m.Target)
		}
	}
	e := &elChart{
		rowHead: []string{"Name"},
		groups:  []elGroup{g},
		cols:    []headCol{{label: "Value"}},
		snaps:   true,
		empty:   !valid(m.Value),
		desc:    m.describe(p, g.name),
	}
	// A column, and a part, for the target and the range only when the
	// gauge has any.
	v := elValue{slot: g.slot}
	for i, l := range gaugeParts {
		if l == "Target" && !valid(m.Target) || l == "Range" && m.ranges == nil {
			continue
		}
		e.cols[0].parts = append(e.cols[0].parts, l)
		v.parts = append(v.parts, parts[i])
	}
	e.rows = []elRow{{t: g.name, k: g.name, values: []elValue{v}, class: "hp-hit", paint: bandPaint}}
	if m.targetDrawn() {
		e.keys = append(e.keys, targetKey)
	}
	e.keys = append(e.keys, rangeKeys(m.ranges)...)
	return e, nil
}

func (m *gauge) scaleText(p *plan) string { return p.yValue(m.Min) + " to " + p.yValue(m.Max) }

// rangeName returns the text of the range the value falls in, or "" for a
// gauge without ranges.
func (m *gauge) rangeName(p *plan) string {
	switch {
	case m.ranges == nil:
		return ""
	case m.Value < m.Min:
		return "below the scale"
	case m.Value > m.Max:
		return "above the scale"
	}
	return p.rangeText(m.ranges, rangeAt(m.ranges, m.Value), m.Min)
}

// describe returns the chart's description: "Gauge: CPU 72% on a scale of
// 0% to 100%. Target 80%. Range: Good (50–80%)."
func (m *gauge) describe(p *plan, name string) string {
	var b strings.Builder
	b.WriteString("Gauge: " + name)
	if m.text != "" {
		b.WriteString(" " + m.text)
	}
	b.WriteString(" on a scale of " + m.scaleText(p) + ".")
	if !valid(m.Value) {
		b.WriteString(" No data.")
	}
	if valid(m.Target) {
		b.WriteString(" Target " + p.yValue(m.Target) + ".")
	}
	if m.rng != "" {
		b.WriteString(" Range: " + m.rng)
		if i := rangeAt(m.ranges, m.Value); m.Value >= m.Min && i < len(m.ranges) && m.ranges[i].Label != "" {
			from := m.Min
			if i > 0 {
				from = m.ranges[i-1].To
			}
			b.WriteString(" (" + p.boundsText(from, m.ranges[i].To) + ")")
		}
		b.WriteString(".")
	}
	return b.String()
}

// turnOf returns the place of v on the scale, in turns, no farther than its
// ends.
func (m *gauge) turnOf(v float64) float64 {
	t := (v - m.Min) / (m.Max - m.Min)
	return gaugeFrom + math.Max(0, math.Min(1, t))/2
}

// layout places the arc over a row of text. Its size depends on the
// chart's alone, so a live gauge keeps its place.
func (m *gauge) layout(p *plan, e *elChart, top float64) {
	row := p.fTick + 8
	w, h := p.cr-p.cl, p.cb-top
	r := math.Max(math.Floor(math.Min(h-row, w/2)-gaugeReach), 4)
	m.left, m.right = p.cl, p.cr
	m.cx = math.Round((p.cl + p.cr) / 2)
	m.cy = math.Round(top + (h-row-r+gaugeReach)/2 + r)
	room := box{p.cl + gaugeReach, top + gaugeReach, p.cr - gaugeReach, p.cb - row}
	o := roundPlot{r: r, least: 4, ratio: 0.5, room: func(float64) box { return room }}
	cx, t, r := p.holdRound(o, m.cx, m.cy-r)
	m.cx, m.cy = cx, t+r
	m.ro = r
	m.ri = r - math.Max(math.Round(r/4), 3)
	m.textY = m.cy + 4 + p.fTick/2
	p.l, p.r, p.t, p.b = m.cx-m.ro, m.cx+m.ro, m.cy-m.ro, m.cy
	at := m.Min
	if !e.empty {
		at = m.Value
	}
	e.rows[0].d = m.sector(gaugeFrom, gaugeFrom+0.5)
	e.rows[0].x, e.rows[0].y = m.at(m.turnOf(at), (m.ro+m.ri)/2)
}

// targetDrawn reports whether the target is on the scale.
func (m *gauge) targetDrawn() bool {
	return valid(m.Target) && m.Target >= m.Min && m.Target <= m.Max
}

// line appends a line across the arc at v, reaching over it by reach.
func (m *gauge) line(d *svg.Path, v, reach float64) {
	x0, y0 := m.at(m.turnOf(v), m.ri-reach)
	x1, y1 := m.at(m.turnOf(v), m.ro+reach)
	d.M(x0, y0).L(x1, y1)
}

// draw writes what is seen of the arc over its target, which stays the one
// under the pointer: the scale, its ranges and the lines that end them, the
// value and the target, whose id is targetID.
func (m *gauge) draw(targetID string, w *svg.Writer) {
	path := func(class, d string, more ...svg.Attr) {
		if d == "" {
			return
		}
		var a []svg.Attr
		if class == "hp-target" {
			a = append(a, svg.A("id", targetID))
		}
		a = append(a, svg.A("class", class), svg.A("d", d), svg.A("pointer-events", "none"))
		w.Void("path", append(a, more...)...)
	}
	fill := svg.A("fill", "currentColor")
	// The track is what no range covers. Under a range it would darken the
	// shade, and the value's arc would stand off it less than a bullet's bar.
	start, track := m.Min, "0.1"
	if n := len(m.ranges); n > 0 {
		start, track = m.ranges[n-1].To, "0.04"
	}
	path("hp-gauge-track", m.sector(m.turnOf(start), gaugeFrom+0.5), fill, svg.A("fill-opacity", track))
	from := m.Min
	var edges svg.Path
	for i, r := range m.ranges {
		path(rangeClass(i), m.sector(m.turnOf(from), m.turnOf(r.To)), fill, svg.A("fill-opacity", rangeOpacity[len(m.ranges)][i]))
		m.line(&edges, r.To, 0)
		from = r.To
	}
	path("hp-range-edge", edges.String(), svg.A("fill", "none"), svg.A("stroke", "currentColor"), svg.A("stroke-opacity", "0.7"))
	if valid(m.Value) {
		mid, half := (m.ro+m.ri)/2, (m.ro-m.ri)/4
		arc := annulus{m.cx, m.cy, r2(mid + half), r2(mid - half)}
		path("hp-gauge-value", arc.sector(gaugeFrom, m.turnOf(m.Value)), fill)
	}
	if m.targetDrawn() {
		var d svg.Path
		m.line(&d, m.Target, 2)
		path("hp-target", d.String(), svg.A("fill", "none"), svg.A("stroke", "currentColor"), svg.N("stroke-width", targetThick))
	}
}

// decorate writes the value inside the arc, and under it the ends of the
// scale with the name of the value's range between them.
func (m *gauge) decorate(p *plan, _ *elChart, _, labels *svg.Writer) {
	f := p.fTick
	dy, middle := svg.A("dy", "0.32em"), svg.A("text-anchor", "middle")
	small := append([]svg.Attr{dy, middle}, fontSize(f, p.f)...)
	mid := (m.ro + m.ri) / 2
	room := (m.right-m.left)/2 - 2 // an end's label, when it has half the chart
	free := math.Inf(1)            // from the center to the nearer of the two
	for _, end := range []struct{ v, side float64 }{{m.Min, -1}, {m.Max, 1}} {
		text := p.partText(end.v)
		if text == "" {
			continue
		}
		text = textwidth.Truncate(text, f, room)
		half := textwidth.Width(text, f) / 2
		x := m.cx + end.side*math.Max(mid, half+1)
		x = math.Max(m.left+half, math.Min(m.right-half, x))
		labels.Elem("text", text, mutedText("hp-label", x, m.textY, small...)...)
		free = math.Min(free, math.Abs(x-m.cx)-half)
	}
	if m.rng != "" {
		if w := 2 * (math.Min(free, (m.right-m.left)/2) - 6); w >= 2*f {
			labels.Elem("text", textwidth.Truncate(m.rng, f, w), gaugeText(m.cx, m.textY, small...)...)
		}
	}
	if m.text == "" {
		return
	}
	// Twice the text size, or what fits in the hole, but never less than
	// the text size, and cut only where the chart ends.
	size := 2 * p.f
	hole := 2*math.Sqrt(math.Max(m.ri*m.ri-size*size, 0)) - 8
	if w := textwidth.Width(m.text, size*boldWidth); w > hole {
		size = math.Max(math.Floor(size*hole/w), p.f)
	}
	text := textwidth.Truncate(m.text, size*boldWidth, m.right-m.left)
	labels.Elem("text", text, gaugeText(m.cx, m.cy-math.Round(size*0.6), append([]svg.Attr{dy, middle, svg.A("font-weight", "600")}, fontSize(size, p.f)...)...)...)
}

// gaugeText returns the attributes of a gauge's text in full ink.
func gaugeText(x, y float64, extra ...svg.Attr) []svg.Attr {
	return append([]svg.Attr{svg.A("class", "hp-label hp-gauge-label"), svg.N("x", x), svg.N("y", y), svg.A("fill", "currentColor")}, extra...)
}
