package plot

import (
	"fmt"
	"math"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/internal/textwidth"
	"github.com/ironystock/hyperplot/scale"
)

const (
	// minSpokes and maxSpokes bound a radar's spokes: with fewer there is
	// no outline, and with more their labels and wedges are too close.
	minSpokes, maxSpokes = 3, 12
	// maxRadars is the most outlines that can lie over each other.
	maxRadars = 5
	// radarReach is how far the spokes' wedges reach past the rim, and
	// radarGap the distance from the rim to the spokes' labels.
	radarReach, radarGap = 8, 12
	// minRadarLabels is the least radius of a radar with spoke labels; a
	// chart with less room for them draws none.
	minRadarLabels = 24
)

// Radar draws one series as a closed outline over spokes, one per category,
// clockwise from 12 o'clock, with a dot at each value. Several Radars in a
// chart share the spokes, in the order in which the categories first appear
// across the marks, and one scale that runs from 0 at the center to a round
// number at the rim, or over [Chart].Y.Domain. Give a live chart a fixed
// Domain, such as {0, 100} for scores: a rim that moves makes every value
// look different.
//
// All spokes have that one scale, so the values must be comparable: the same
// unit, or scores. A radar shows the shape of a few items over 3 to about 8
// aspects. Put related aspects next to each other, since the shape depends
// on the order, and prefer bars when readers compare values.
//
// A chart takes 3 to 12 spokes (without any it says "No data") and at most
// 5 Radars ([ErrTooManySeries]); beyond 3 the palette's colors are hard to
// tell apart for a color-blind reader, so compare more in small multiples. A
// Radar shares a chart with other Radars alone. Values never make Render
// fail: NaN, ±Inf, values beyond ±1e300 and values below the center are
// missing, read as "no data", and the outline breaks there; a value past the
// rim of a fixed Domain is drawn on the rim, and its text stays exact.
//
// Of Chart.X a radar takes Label (the heading of the table's first column,
// "Category" by default), Hide (no labels at the spokes), CategoryFormat,
// KeepTick, WrapLabels and NoGrid (no spokes), and of Chart.Y Domain, Ticks
// (about how many rings), Format, Unit, Hide (no values at the rings) and
// NoGrid (no rings but the rim). Y.Log is an error. Stack, KeyOrder,
// DirectLabels, EqualScale, Bubble and the axes' other fields have no
// effect. Labels are cut, and left out where they would overlap, so that
// they never leave the chart.
type Radar struct {
	// Name is the series' name in the legend, tooltips and the table.
	Name string
	// X holds the spokes the series has values for, each at most once.
	X Categories
	// Y holds one value per element of X. NaN, and values below the
	// center, are missing.
	Y []float64
	// Slot pins the series to a categorical color; see [Line].
	Slot int
	// Fill washes the inside of the outline with a tenth of its color. It
	// is off by default: an area exaggerates differences, and washes hide
	// the outlines under them. The wash lets the pointer through, so a
	// click names a series only on its outline and dots.
	Fill bool
	// Class adds CSS classes to the series; see [Line].
	Class string
}

func (Radar) isMark() {}

// radar is a Radar as an elMark, the first of its chart. Its rows are the
// spokes, whose targets are the wedges around them, and its groups draw the
// outlines over them.
type radar struct {
	Radar
	all    []*radar
	series []catSeries

	// Set by layout.
	annulus          // to the wedges' reach
	rim      float64 // the radius of the rim
	lo, hi   float64 // the values at the center and the rim
	rings    []tickLabel
	labels   []spokeLabel
	fontTick float64
}

// spokeLabel is a placed label of a spoke, on one or two lines.
type spokeLabel struct {
	line1, line2 string
	anchor       string
	x, y         float64 // the middle of its height
	box          box
}

func (m *radar) markName() string { return m.Name }

func (m *radar) build(p *plan, marks []markView) (*elChart, error) {
	data := make([]catMark, len(marks))
	for i, v := range marks {
		r, ok := v.el.(*radar)
		if !ok {
			j := 0
			for marks[j].el != elMark(m) {
				j++
			}
			return nil, shareError(marks, i, j, "a Radar shares one only with other Radars")
		}
		m.all = append(m.all, r)
		data[i] = catMark{r.Name, r.X, r.Y, r.Slot, r.Class}
	}
	if n := len(marks); n > maxRadars {
		return nil, countError{fmt.Sprintf("hyperplot: %s: %d Radar series; at most %d outlines can be told apart, so use small multiples", marks[maxRadars].desc(), n, maxRadars)}
	}
	if p.c.Y.Log {
		return nil, fmt.Errorf("hyperplot: %s: a Radar needs a linear Y axis; a log axis has no zero for the center", marks[0].desc())
	}
	ss, groups, cols, err := p.catSeries(marks, data)
	if err != nil {
		return nil, err
	}
	if n := len(p.cats); n > 0 && (n < minSpokes || n > maxSpokes) {
		return nil, fmt.Errorf("hyperplot: the chart has %s; a radar needs %d to %d", plural(int64(n), "spoke"), minSpokes, maxSpokes)
	}
	m.series = ss

	// The scale's values, though not yet its rings, whose number depends on
	// the radius.
	m.lo = 0
	fixed := p.c.Y.Domain[0] != p.c.Y.Domain[1]
	if fixed {
		m.lo = math.Min(p.c.Y.Domain[0], p.c.Y.Domain[1])
		m.hi = math.Max(p.c.Y.Domain[0], p.c.Y.Domain[1])
	}
	seen := false
	for _, s := range ss {
		for _, y := range s.y {
			if m.drawn(y) {
				seen = true
				if !fixed {
					m.hi = math.Max(m.hi, y)
				}
			}
		}
	}
	if !(m.hi > m.lo) || !fixed && m.hi < 1e-290 { // all zero, or nothing
		m.hi = 1
	}

	e := &elChart{
		groups:  groups,
		rows:    p.catRows(ss, groups, m.drawn),
		rowHead: []string{"Category"},
		cols:    cols,
		empty:   !seen,
	}
	if l := p.c.X.Label; l != "" {
		e.rowHead[0] = l
	}
	for i := range e.groups {
		e.groups[i].legendKey = keyLine
		e.groups[i].draw = func(w *svg.Writer) { m.draw(p, i, w) }
	}
	e.axes = func(w *svg.Writer) { m.writeAxes(p, w) }
	return e, nil
}

// drawn reports whether y is a value of the chart, not a missing one.
func (m *radar) drawn(y float64) bool { return valid(y) && y >= m.lo }

// describe returns the chart's description. Every reader hears what the
// rim and the center are, and what lies past them.
func (m *radar) describe(p *plan, e *elChart) string {
	var b strings.Builder
	b.WriteString("Radar chart" + seriesPhrase(m.series, e.groups))
	if n := len(p.cats); n > 0 {
		b.WriteString(", over " + plural(int64(n), "spoke") + ": " + strings.Join(p.cats, ", "))
	}
	b.WriteString(".")
	if e.empty {
		return b.String() + " No data."
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	bad, past := 0, 0
	for _, s := range m.series {
		for _, y := range s.y {
			if !m.drawn(y) {
				bad++
				continue
			}
			lo, hi = math.Min(lo, y), math.Max(hi, y)
			if y > m.hi {
				past++
			}
		}
	}
	b.WriteString(p.describeValues(lo, hi) + ", on one scale from " +
		p.yNumber(m.lo) + " to " + p.yValue(m.hi) + " for every spoke.")
	if past > 0 {
		b.WriteString(" " + plural(int64(past), "value") + " past the rim.")
	}
	if bad > 0 {
		b.WriteString(" " + plural(int64(bad), "value") + " missing.")
	}
	return b.String()
}

// turnOf returns the place of spoke i, in turns from 12 o'clock.
func (m *radar) turnOf(i int) float64 { return float64(i) / float64(len(m.series[0].y)) }

// radius returns how far from the center y is drawn.
func (m *radar) radius(y float64) float64 {
	return m.rim * math.Max(0, math.Min(1, (y-m.lo)/(m.hi-m.lo)))
}

func (m *radar) layout(p *plan, e *elChart, top float64) {
	n := len(e.rows)
	f := p.fTick
	top += 4
	w, h := p.cr-p.cl, math.Max(p.cb-top, 1)
	m.fontTick = f

	// The labels, in up to two lines, and the room they ask for beside the
	// spokes: no more than a quarter of the width each, so that long names
	// do not leave a small radar. Neither depends on the values, so that the
	// radar keeps its size while they change.
	names := make([]spokeLabel, n)
	for i, c := range p.cats {
		if p.catLabels != nil {
			c = p.catLabels[i]
		}
		if p.c.X.Hide {
			continue
		}
		names[i].line1 = c
		if p.c.X.WrapLabels && textwidth.Width(c, f) > w/4 {
			if a, b, ok := splitLabel(c, f); ok {
				names[i].line1, names[i].line2 = a, b
			}
		}
	}
	height := func(l spokeLabel) float64 {
		if l.line2 != "" {
			return f + (f + 2)
		}
		return f
	}
	width := func(l spokeLabel) float64 {
		return math.Max(textwidth.Width(l.line1, f), textwidth.Width(l.line2, f))
	}
	// reach returns how far a radar of radius r reaches from its center, up,
	// down and to either side, its labels having the width they ask for, and
	// whether there is room for that.
	reach := func(r float64, labels bool) (up, down, side float64, ok bool) {
		up, down, side = r+radarReach, r+radarReach, r+radarReach
		for i, l := range names {
			if !labels || l.line1 == "" {
				continue
			}
			dx, dy := turn(m.turnOf(i))
			lh := height(l)
			if v := float64(math.Abs(dy)*(r+radarGap+lh/2)) + lh/2; dy < 0 {
				up = math.Max(up, v)
			} else {
				down = math.Max(down, v+f/12) // a descender reaches below the box
			}
			if math.Abs(dx) > 1e-9 {
				side = math.Max(side, float64(math.Abs(dx)*(r+radarGap))+math.Min(width(l), w/4))
			}
		}
		return up, down, side, side <= w/2 && up+down <= h
	}
	fit := func(labels bool) float64 {
		lo, hi := 0, int(math.Min(w, h)/2)+1 // lo fits, or is the least; hi does not
		for hi-lo > 1 {
			mid := (lo + hi) / 2
			if _, _, _, ok := reach(float64(mid), labels); ok {
				lo = mid
			} else {
				hi = mid
			}
		}
		return float64(lo)
	}
	labeled := true
	m.rim = fit(true)
	if m.rim < minRadarLabels {
		labeled = false
		m.rim = math.Max(fit(false), 4)
	}
	up, down, _, _ := reach(m.rim, labeled)
	m.cx = math.Round((p.cl + p.cr) / 2)
	m.cy = math.Round(top + up + math.Max(h-up-down, 0)/2)
	m.ro = m.rim + radarReach
	o := roundPlot{r: m.ro, least: 4 + radarReach, ratio: 1, room: func(ro float64) box {
		up, down, side, _ := reach(ro-radarReach, labeled && ro-radarReach >= minRadarLabels)
		return box{p.cl + (side - ro), top + (up - ro), p.cr - (side - ro), p.cb - (down - ro)}
	}}
	cx, t, ro := p.holdRound(o, m.cx, m.cy-m.ro)
	m.cx, m.cy, m.ro, m.rim = cx, t+ro, ro, ro-radarReach
	labeled = labeled && m.rim >= minRadarLabels
	p.l, p.r, p.t, p.b = m.cx-m.ro, m.cx+m.ro, m.cy-m.ro, m.cy+m.ro

	m.scale(p)
	for i := range e.rows {
		r := &e.rows[i]
		half := 0.5 / float64(n)
		r.d = m.sector(m.turnOf(i)-half, m.turnOf(i)+half)
		r.x, r.y = m.at(m.turnOf(i), m.rim)
	}
	if labeled {
		m.placeLabels(p, names, width, height)
	} else {
		for i := range m.rings {
			m.rings[i].text = "" // no room for these either
		}
	}
	e.desc = m.describe(p, e)
}

// scale rounds the rim's value, unless the domain is fixed, and sets the
// rings, thinned to values that do not touch.
func (m *radar) scale(p *plan) {
	y := p.c.Y
	count := tickCount(y.Ticks, m.rim, 30)
	s := scale.NewLinear(m.lo, m.hi, 0, m.rim)
	if y.Domain[0] == y.Domain[1] {
		s = niceSafe(s, count)
		m.hi = s.Domain[1]
	}
	axis := linearAxis{s}
	ticks := axis.Ticks(count)
	format := y.Format
	if format == nil {
		format = axis.TickFormat(ticks, count)
	}
	for _, t := range ticks {
		if t < m.lo || t > m.hi || t == 0 && m.lo == 0 {
			continue // a 0 at the center says nothing
		}
		m.rings = append(m.rings, tickLabel{v: m.radius(t), w: p.fTick, anchor: "middle", text: format(t)})
	}
	m.rings = thin(m.rings, 2)
}

// placeLabels places the labels of the spokes outside the rim, each on the
// side of its spoke, cut to the room between it and the chart's edge. One
// that meets another is left out, X.KeepTick's last.
func (m *radar) placeLabels(p *plan, names []spokeLabel, width, height func(spokeLabel) float64) {
	f := p.fTick
	keep := func(i int) bool { return i < len(p.catKeep) && p.catKeep[i] }
	place := func(i int) {
		l := names[i]
		if l.line1 == "" {
			return
		}
		dx, dy := turn(m.turnOf(i))
		lh := height(l)
		x := m.cx + float64(dx*(m.rim+radarGap))
		l.y = m.cy + float64(dy*(m.rim+radarGap+lh/2))
		l.anchor = "middle"
		room := 2 * math.Min(m.cx-p.cl, p.cr-m.cx)
		switch {
		case dx > 1e-9:
			l.anchor, room = "start", p.cr-x
		case dx < -1e-9:
			l.anchor, room = "end", x-p.cl
		default:
			x = m.cx
		}
		l.x = x
		l.line1, l.line2 = textwidth.Truncate(l.line1, f, room), textwidth.Truncate(l.line2, f, room)
		lw := width(l)
		x0 := x - lw/2
		switch l.anchor {
		case "start":
			x0 = x
		case "end":
			x0 = x - lw
		}
		l.box = box{x0 - 2, l.y - lh/2 - 1, x0 + lw + 2, l.y + lh/2 + 1}
		for _, o := range m.labels {
			if l.box.overlaps(o.box) {
				return
			}
		}
		m.labels = append(m.labels, l)
	}
	for i := range names {
		if keep(i) {
			place(i)
		}
	}
	for i := range names {
		if !keep(i) {
			place(i)
		}
	}
}

// polygon returns the closed outline through the point at radius r of every
// spoke.
func (m *radar) polygon(r float64) string {
	var d svg.Path
	for i := range m.series[0].y {
		x, y := m.at(m.turnOf(i), r)
		if i == 0 {
			d.M(x, y)
		} else {
			d.L(x, y)
		}
	}
	return d.Z().String()
}

// outline returns the path through a series' values and, for its wash, the
// area inside. It is closed when no value is missing, by the same commands
// for any values, so that CSS can move its corners along the spokes; else
// it is one open line per run of neighboring spokes with values, and the
// wash goes from each to the center. A value between two missing ones is
// its dot alone, and without spokes there is nothing.
func (m *radar) outline(ys []float64) (line, wash string) {
	n := len(ys)
	if n == 0 {
		return "", ""
	}
	first := -1 // the spoke after a missing value
	for i := range ys {
		if !m.drawn(ys[(i+n-1)%n]) {
			first = i
			break
		}
	}
	var a, b svg.Path
	if first < 0 {
		for i, y := range ys {
			px, py := m.at(m.turnOf(i), m.radius(y))
			if i == 0 {
				a.M(px, py)
			} else {
				a.L(px, py)
			}
		}
		a.Z()
		return a.String(), a.String()
	}
	open := false
	for k := range ys {
		i := (first + k) % n
		if !m.drawn(ys[i]) {
			if open {
				b.Z()
			}
			open = false
			continue
		}
		px, py := m.at(m.turnOf(i), m.radius(ys[i]))
		switch {
		case open:
			a.L(px, py)
			b.L(px, py)
		case k+1 < n && m.drawn(ys[(i+1)%n]):
			open = true
			a.M(px, py)
			b.M(m.cx, m.cy).L(px, py)
		}
	}
	return a.String(), b.String()
}

// draw writes series j: its wash, its outline and its dots, over the
// wedges. The wash lets the pointer through, or the topmost would take
// every click inside it from the outlines and dots under it.
func (m *radar) draw(p *plan, j int, w *svg.Writer) {
	ys := m.series[j].y
	line, wash := m.outline(ys)
	if wash != "" && m.all[j].Fill {
		w.Void("path", svg.A("class", "hp-area"), svg.A("d", wash), svg.A("fill", "currentColor"),
			svg.A("fill-opacity", "0.1"), svg.A("pointer-events", "none"))
	}
	if line != "" {
		w.Void("path", svg.A("class", "hp-radar"), svg.A("d", line), svg.A("fill", "none"), svg.A("stroke", "currentColor"),
			svg.A("stroke-width", "2"), svg.A("stroke-linejoin", "round"), svg.A("stroke-linecap", "round"))
	}
	for i, y := range ys {
		if !m.drawn(y) {
			continue
		}
		cx, cy := m.at(m.turnOf(i), m.radius(y))
		w.Open("circle", dotAttrs("hp-dot", cx, cy, dotRadius)...)
		w.Elem("title", p.catTitle(i, j))
		w.Close("circle")
	}
}

// decorate draws the rings, which are polygons as the outlines are, and the
// spokes.
func (m *radar) decorate(p *plan, e *elChart, grid, _ *svg.Writer) {
	if len(e.rows) == 0 {
		return
	}
	ring := func(r float64) {
		grid.Void("path", svg.A("d", m.polygon(r)), svg.A("fill", "none"))
	}
	if !p.c.Y.NoGrid {
		for _, t := range m.rings {
			if t.v > 0 && t.v < m.rim {
				ring(t.v)
			}
		}
	}
	ring(m.rim)
	if p.c.X.NoGrid {
		return
	}
	for i := range e.rows {
		x, y := m.at(m.turnOf(i), m.rim)
		grid.Void("line", svg.A("class", "hp-spoke"), svg.N("x1", m.cx), svg.N("y1", m.cy), svg.N("x2", x), svg.N("y2", y))
	}
}

// writeAxes writes the spokes' names, and the rings' values beside the
// first spoke. They let the pointer through to the wedges.
func (m *radar) writeAxes(p *plan, w *svg.Writer) {
	group := func(class string) {
		w.Open("g", append([]svg.Attr{
			svg.A("class", "hp-axis "+class), svg.A("aria-hidden", "true"), svg.A("pointer-events", "none"),
		}, fontSize(m.fontTick, p.f)...)...)
	}
	dy := svg.A("dy", "0.32em")
	group("hp-axis-x")
	for _, l := range m.labels {
		anchor := svg.A("text-anchor", l.anchor)
		if l.line2 == "" {
			w.Elem("text", l.line1, mutedText("hp-tick", l.x, l.y, dy, anchor)...)
			continue
		}
		half := (m.fontTick + 2) / 2
		w.Open("text", mutedText("hp-tick", l.x, l.y, anchor)...)
		w.Elem("tspan", l.line1, svg.N("x", l.x), svg.N("y", l.y-half), dy)
		w.Elem("tspan", l.line2, svg.N("x", l.x), svg.N("y", l.y+half), dy)
		w.Close("text")
	}
	w.Close("g")
	group("hp-axis-y")
	if !p.c.Y.Hide && len(p.cats) > 0 {
		for _, t := range m.rings {
			if t.text != "" {
				w.Elem("text", t.text, mutedText("hp-tick hp-label", m.cx-6, m.cy-t.v, dy, svg.A("text-anchor", "end"))...)
			}
		}
	}
	w.Close("g")
}
