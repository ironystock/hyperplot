package plot

import (
	"math"
	"slices"
	"strconv"

	"github.com/ironystock/hyperplot/internal/svg"
)

const (
	barGap    = 2 // gap between grouped bars and between stacked segments
	dotRadius = 4 // a dot's and an end dot's radius when the mark sets none
	// The range of Dot.Radius and EndRadius when set.
	minDotRadius = 0.5
	maxDotRadius = 100
	// ringReach is how far a dot's ring may reach past its radius and
	// still be whole on the plot's edge: half of a 4 px stroke.
	ringReach = 2
	// maxClip caps the clip rect's overhang. The one clip rect clips every
	// mark and annotation, so its overhang is how far a line, area, bar or
	// annotation outside a fixed domain may show past the plot; 12 px
	// keeps a dot up to r 10 whole with a 4 px ring and bounds that spill.
	maxClip = 12
	// binClip is the overhang of a chart with Bins and no plain dots. Bars
	// that fill the plot from edge to edge would show the bucket that has
	// left a sliding window as a sliver past the axis; 1 px keeps a 2 px
	// line and a crisp rule on the plot's edge whole.
	binClip = 1
)

// setClip sets p.dotMax, the farthest the plain dots (a Dot's without
// Size, and a Line's Points dots) reach from their centers, dotRadius when
// every one is smaller or there are none, and p.clip, the overhang of the
// plot's clip rect: max(clipPad, min(dotMax+ringReach, maxClip)), so that
// a plain dot reaching up to 10 px (a circle of r 10; see dotReach for a
// symbol) on the plot's edge stays whole with a ring up to 4 px wide; a
// larger one is cut at the edge, as a bubble is. It is clipPad, 6, for
// circles of r 4 or less. It follows the marks, not their data, so a live
// chart's clip rect stays put, except that a Dot with Symbols counts the
// widest symbol its points name, so its clip rect may grow or shrink by up
// to 6 px, all of it outside the plot, as a triangle comes and goes. Bubbles
// do not count (the plot's edge cuts them), nor do end dots, which are
// drawn in hp-labels, outside the clip.
// Beside a Bins, without plain dots, the overhang is binClip.
func (p *plan) setClip() {
	p.dotMax = dotRadius
	dots := false
	for _, s := range p.series {
		if s.kind == kindDot && s.size == nil || s.kind == kindLine && s.points || s.kind == kindDumbbell {
			p.dotMax = math.Max(p.dotMax, s.dotReach())
			dots = true
		}
	}
	p.clip = math.Max(clipPad, math.Min(p.dotMax+ringReach, maxClip))
	if p.has(kindBins) && !dots {
		p.clip = binClip
	}
}

func (s *series) class() string {
	cls := "hp-series hp-s" + strconv.Itoa(s.slot)
	if s.neutral {
		cls += " hp-neutral"
	}
	return s.withCSS(cls)
}

// withCSS returns the class attribute cls, of an element marked with the
// series' hp-s{slot}, followed by the series' author classes (Class).
func (s *series) withCSS(cls string) string {
	if s.css == "" {
		return cls
	}
	return cls + " " + s.css
}

// writeMarks writes g.hp-marks, the clipped data group, with every series
// group not drawn above (see writeAbove), in series order.
func (p *plan) writeMarks(w *svg.Writer) {
	w.Open("g", svg.A("class", "hp-marks"), svg.A("clip-path", "url(#"+p.id+"-clip)"))
	if p.turn {
		p.writeRowBands(w)
	}
	p.writeDumbbellLinks(w)
	p.writeSeries(w, false)
	w.Close("g")
}

// writeAbove writes g.hp-marks.hp-above (spec/spec.md §3.3), the second
// clipped data group, with the series drawn over the axes and rules
// (Dot.Above), in series order. render writes it after g.hp-rules and
// straight before g.hp-labels. It writes nothing when no series is drawn
// above.
func (p *plan) writeAbove(w *svg.Writer) {
	if !slices.ContainsFunc(p.series, func(s *series) bool { return s.above }) {
		return
	}
	w.Open("g", svg.A("class", "hp-marks hp-above"), svg.A("clip-path", "url(#"+p.id+"-clip)"))
	p.writeSeries(w, true)
	w.Close("g")
}

// writeSeries writes the group of every series whose above is above, in
// series order. Bars, bins and boxes are grouped over every series,
// wherever each is drawn, so where a series is drawn moves none of them.
func (p *plan) writeSeries(w *svg.Writer, above bool) {
	barIndex, bars, boxIndex, boxes, binIndex, bins := 0, 0, 0, 0, 0, 0
	for _, s := range p.series {
		switch s.kind {
		case kindBar:
			bars++
		case kindBox:
			boxes++
		case kindBins:
			bins++
		}
	}
	for _, s := range p.series {
		gi := 0
		switch s.kind {
		case kindBar:
			gi = barIndex
			barIndex++
		case kindBox:
			gi = boxIndex
			boxIndex++
		case kindBins:
			gi = binIndex
			binIndex++
		}
		if s.above != above {
			continue
		}
		group := []svg.Attr{svg.A("id", p.id+"-s-"+s.key), svg.A("class", s.class()), svg.A("data-hp-series", s.label)}
		if s.sym != nil {
			group = append(group, svg.A("data-hp-symbol", s.sym.name))
		}
		w.Open("g", group...)
		switch s.kind {
		case kindLine:
			p.writeLine(w, s)
			if s.points {
				p.writeDots(w, s)
			}
		case kindArea:
			w.Void("path", svg.A("class", "hp-area"), svg.A("d", areaPath(s.px, s.pyLo, s.pyHi, s.curve)),
				svg.A("fill", "currentColor"), svg.A("fill-opacity", "0.1"))
			p.writeLine(w, s)
		case kindBar:
			p.writeBars(w, s, gi, bars)
		case kindDiverging:
			p.writeBars(w, s, 0, 1)
		case kindDumbbell:
			p.writeDumbbell(w, s)
		case kindDot:
			p.writeDots(w, s)
		case kindWaterfall:
			p.writeWaterfall(w, s)
		case kindBullet:
			p.writeBullet(w, s)
		case kindBox:
			p.writeBox(w, s, gi, boxes)
		case kindCandle:
			p.writeCandles(w, s)
		case kindCells:
			p.writeCells(w, s)
		case kindBins:
			p.writeBins(w, s, gi, bins)
		}
		w.Close("g")
	}
}

func (p *plan) writeLine(w *svg.Writer, s *series) {
	w.Void("path", svg.A("class", "hp-line"), svg.A("d", linePath(s.px, s.pyHi, s.curve)),
		svg.A("fill", "none"), svg.A("stroke", "currentColor"), svg.A("stroke-width", "2"),
		svg.A("stroke-linejoin", "round"), svg.A("stroke-linecap", "round"))
}

// pointTitle is the native-tooltip text of a point: "{series} · {x}: {y}",
// or "{series} · {label} · {x}: {y}" for a labeled Dot, with the value in
// parts where it has them ("Change +12; Total 140"), and a long
// series name shortened as in tooltips (see tipName). A plain Dot point
// whose ValueFormat returns "" shows no value: "{series} · {x}". A Dot
// point whose XFormat returns "" shows no x: "{series} · {label}: {y}",
// or "{series}: {y}" without a label.
func (p *plan) pointTitle(s *series, i int) string {
	t := tipName(s.label)
	if head := p.pointHead(s, i); head != "" || s.xFmt == nil {
		t += " · " + head
	}
	v := p.pointValue(s, i)
	if v == "" && s.valueFmt != nil {
		return t
	}
	return t + ": " + v
}

// pointHead is what heads point i of s in its own reading, its mode xy
// row and its native title: its x text (see pointX), after its Dot label
// when it has one ("Keller · 64 ft"). With Dot.XFormat, a point whose x
// text is "" is headed by its label alone, or by "" without one.
func (p *plan) pointHead(s *series, i int) string {
	x := p.pointX(s, i)
	label := ""
	if i < len(s.labels) {
		label = s.labels[i]
	}
	switch {
	case s.xFmt != nil && x == "":
		return label
	case label != "":
		return label + " · " + x
	}
	return x
}

// dotAttrs returns the attributes of a dot or an end dot of radius r.
func dotAttrs(class string, x, y, r float64) []svg.Attr {
	return []svg.Attr{
		svg.A("class", class), svg.N("cx", x), svg.N("cy", y), svg.N("r", r),
		svg.A("fill", "currentColor"), svg.A("stroke", "#fff"), svg.A("stroke-width", "2"),
	}
}

// symbolAttrs returns the attributes of a dot of radius r drawn as y: a
// circle's fill and ring, on the symbol's path.
func symbolAttrs(class string, y *dotSymbol, cx, cy, r float64) []svg.Attr {
	a := []svg.Attr{
		svg.A("class", class), svg.A("d", y.path(cx, cy, r)),
		svg.A("fill", "currentColor"), svg.A("stroke", "#fff"), svg.A("stroke-width", "2"),
		svg.A("stroke-linejoin", "round"),
	}
	if y.ringOutside {
		a = append(a, svg.A("paint-order", "stroke"))
	}
	return append(a, svg.A("data-hp-symbol", y.name))
}

func (p *plan) writeDots(w *svg.Writer, s *series) {
	for i := range s.y {
		if math.IsNaN(s.pyHi[i]) {
			continue
		}
		cx, cy := s.at(i)
		var a []svg.Attr
		tag := "circle"
		if s.rad != nil {
			a = bubbleAttrs(s.pointCSS("hp-dot hp-bubble", i), cx, cy, s.rad[i])
		} else if y := s.symbol(i); y != nil {
			tag = "path"
			a = symbolAttrs(s.pointCSS("hp-dot", i), y, cx, cy, s.dotRad)
		} else {
			a = dotAttrs(s.pointCSS("hp-dot", i), cx, cy, s.dotRad)
		}
		if k := s.pointKey(i); k != "" {
			a = append(a, svg.A("data-hp-key", k))
		}
		w.Open(tag, a...)
		w.Elem("title", p.pointTitle(s, i))
		w.Close(tag)
	}
}

// pointCSS returns cls followed by point i's classes from Dot.Classes,
// when it has any.
func (s *series) pointCSS(cls string, i int) string {
	if i < len(s.classes) && s.classes[i] != "" {
		return cls + " " + s.classes[i]
	}
	return cls
}

// pointKey returns point i's key from Bar.Keys, Waterfall.Keys or
// Dot.Keys, or "" when it has none.
func (s *series) pointKey(i int) string {
	if i < len(s.keys) {
		return s.keys[i]
	}
	return ""
}

// barGeometry returns the left edge and thickness of the bars of the
// series at position gi among n bar series, relative to a band's start.
// Stacked bars share one position.
func (p *plan) barGeometry(gi, n int) (offset, thick float64) {
	if p.c.Stack {
		gi, n = 0, 1
	}
	return p.groupGeometry(gi, n)
}

// groupGeometry returns the left edge and thickness of the series at
// position gi among n side-by-side series (grouped bars, boxes), relative
// to a band's start: each at most Chart.BarWidth thick, 2 px apart.
func (p *plan) groupGeometry(gi, n int) (offset, thick float64) {
	bw := p.x.band.Bandwidth()
	if n <= 1 {
		thick = math.Min(p.barW, bw)
		return (bw - thick) / 2, thick
	}
	gap := float64(barGap)
	thick = (bw - gap*float64(n-1)) / float64(n)
	if thick < 1 {
		gap, thick = 0, bw/float64(n)
	}
	thick = math.Min(thick, p.barW)
	group := thick*float64(n) + gap*float64(n-1)
	return (bw-group)/2 + float64(gi)*(thick+gap), thick
}

// writeBars draws the bars of a Bar, or the segments of a Diverging.
func (p *plan) writeBars(w *svg.Writer, s *series, gi, n int) {
	offset, thick := p.barGeometry(gi, n)
	// Checked: a Bar's x is Categories, and its bars are placed by band.
	// Bars on a time or numeric x are Bins, drawn by writeBins.
	cats, ok := s.x.(Categories)
	if !ok {
		return
	}
	for i, cat := range cats {
		if math.IsNaN(s.pyHi[i]) {
			continue
		}
		ci := p.catIdx[cat]
		x := p.x.band.MapIndex(ci) + offset
		base, end := s.pyLo[i], s.pyHi[i]
		if (p.c.Stack || s.kind == kindDiverging) && s.lo[i] != 0 && !s.neutral {
			base = stackGap(base, end)
		}
		r := 0.0
		if s.round[i] {
			r = p.barR // Chart.BarRadius: 4 by default, 0 for SquareCorners
		}
		path := barPath
		if p.turn {
			path = barPathTurned
		}
		a := []svg.Attr{
			svg.A("id", p.id+"-b-"+s.key+"-"+p.catKey[ci]), svg.A("class", "hp-bar"),
			svg.A("d", path(x, thick, base, end, r)), svg.A("fill", "currentColor"),
		}
		if k := s.pointKey(i); k != "" {
			a = append(a, svg.A("data-hp-key", k))
		}
		w.Open("path", a...)
		w.Elem("title", p.pointTitle(s, i))
		w.Close("path")
	}
}

// stackGap moves the base of a stacked segment toward its end by the gap
// between segments, so that the surface shows above the segment below.
func stackGap(base, end float64) float64 {
	if end <= base {
		return math.Max(base-barGap, end)
	}
	return math.Min(base+barGap, end)
}

// barPath returns a bar from the baseline y0 to the data end y1, with
// square corners at the baseline and corners of radius r at the data end.
// The command structure is the same for every bar (a zero radius draws
// square corners), so CSS can interpolate "d" between updates.
func barPath(x, width, y0, y1, r float64) string {
	up := y1 <= y0
	r = math.Max(0, math.Min(r, math.Min(width/2, math.Abs(y1-y0))))
	var p svg.Path
	p.M(x, y0)
	if up {
		p.V(y1+r).A(r, r, 0, false, true, x+r, y1).H(x+width-r).A(r, r, 0, false, true, x+width, y1+r)
	} else {
		p.V(y1-r).A(r, r, 0, false, false, x+r, y1).H(x+width-r).A(r, r, 0, false, false, x+width, y1-r)
	}
	p.V(y0).Z()
	return p.String()
}
