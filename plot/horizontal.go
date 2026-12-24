package plot

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/internal/textwidth"
	"github.com/ironystock/hyperplot/scale"
)

// This file is Chart.Horizontal: a chart over Categories with its axes
// exchanged (docs/DESIGN.md "Horizontal charts"). The categories run down
// the left and the values along the bottom, and the chart is read in hover
// mode el, with one row band per category as its target (spec/spec.md
// §3.5.1).
//
// It is a transposition of the one pipeline, not a second one. A plan
// keeps every position by its data role: s.px, p.x and p.xTicks are on the
// key axis (the categories), s.pyLo, s.pyHi, p.y and p.yTicks on the value
// axis. Horizontal (p.turn) only gives the key axis the plot's height and
// the value axis its width, so whatever reads positions as x and y on the
// screen goes through series.at, plan.xy or an axisPath.
//
// The rows of a Funnel (funnel.go) and of Units (units.go), element charts
// that are always horizontal, share the label column (layoutRows, writeRowAxis) and the
// row bands (rowBand, bandPaint).

const (
	// rowPad is the room a row of automatic height has beside its bars, and
	// rowTextPad beside its label.
	rowPad, rowTextPad = 8, 6
	// minRow is the least automatic height of a row, which is a pointer's
	// target: WCAG 2.2's least target size (2.5.8).
	minRow = 24
	// rowLabelGap is the least room between the labels of two rows.
	rowLabelGap = 2
	// topLabelGap is the room between the plot and the labels above it.
	topLabelGap = 5
)

// checkHorizontal checks that every mark of a chart with Horizontal can be
// drawn with the axes exchanged. It lists the marks that can, so that a new
// mark is refused until someone has worked out what the exchange means for
// it. It judges a column by its type, not by its values, so that a live
// chart does not fail on its first point.
func (c *Chart) checkHorizontal(views []markView) error {
	if !c.Horizontal {
		return nil
	}
	for _, v := range views {
		var x Values
		ok := true
		switch {
		case v.s != nil:
			x, ok = v.s.x, slices.Contains([]seriesKind{kindBar, kindBox, kindBullet, kindDiverging, kindDot, kindDumbbell}, v.s.kind)
		case v.el != nil:
			switch v.el.(type) {
			case *funnel, *units:
			default:
				ok = false
			}
		case v.ann != nil:
			x, ok = v.ann.xValues(), v.ann.kind != annShape
		}
		if !ok {
			kind := "a " + v.kind
			switch v.kind {
			case "Area":
				kind = "an Area"
			case "Bins", "Cells":
				kind = v.kind // plural
			}
			return fmt.Errorf("hyperplot: %s: a Horizontal chart cannot draw %s; it draws Bar, Box, Bullet, Diverging, Dot, Dumbbell, Funnel and Units", v.desc(), kind)
		}
		if x != nil && x.kind() != xBand {
			return fmt.Errorf("hyperplot: %s: a Horizontal chart needs Categories x values", v.desc())
		}
	}
	return nil
}

// at returns the position of point i of s on the screen.
func (s *series) at(i int) (x, y float64) {
	if s.turn {
		return s.pyHi[i], s.px[i]
	}
	return s.px[i], s.pyHi[i]
}

// xy returns the point at k on the key axis and v on the value axis.
func (p *plan) xy(k, v float64) (x, y float64) {
	if p.turn {
		return v, k
	}
	return k, v
}

// valueLen returns the length of the value axis.
func (p *plan) valueLen() float64 {
	if p.turn {
		return p.r - p.l
	}
	return p.b - p.t
}

// axisPath draws a path by the chart's axes: K moves along the key axis
// and V along the value axis, whichever way each runs.
type axisPath struct {
	svg.Path
	turn bool
}

func (a *axisPath) move(k, v float64) *axisPath {
	if a.turn {
		k, v = v, k
	}
	a.M(k, v)
	return a
}

func (a *axisPath) key(k float64) *axisPath {
	if a.turn {
		a.V(k)
	} else {
		a.H(k)
	}
	return a
}

func (a *axisPath) value(v float64) *axisPath {
	if a.turn {
		a.H(v)
	} else {
		a.V(v)
	}
	return a
}

func (a *axisPath) close() *axisPath {
	a.Z()
	return a
}

// barPathTurned is barPath for a horizontal bar: from the baseline x0 to
// the data end x1, with square corners at the baseline and corners of
// radius r at the data end, by the same commands for every bar.
func barPathTurned(y, height, x0, x1, r float64) string {
	right := x1 >= x0
	r = math.Max(0, math.Min(r, math.Min(height/2, math.Abs(x1-x0))))
	in := x1 - r // where the corners start
	if !right {
		in = x1 + r
	}
	return new(svg.Path).M(x0, y).H(in).A(r, r, 0, false, right, x1, y+r).
		V(y+height-r).A(r, r, 0, false, right, in, y+height).H(x0).Z().String()
}

// layoutTurned is layout for a horizontal chart.
func (p *plan) layoutTurned() {
	c, ft, fa := p.c, p.fTick, p.fAxis
	if c.Standalone {
		p.pad = standalonePad
	}
	p.cl, p.cr, p.ct = p.pad, p.w-p.pad, p.pad
	cw := p.cr - p.cl

	// Below the plot: the value ticks and the Y label.
	axis := 4.0
	if !c.Y.Hide {
		axis = ft + 10
	}
	p.xTickY = ft + 4 // from the plot's bottom, until that is known
	p.xLabelY = fa + 2
	if !c.Y.Hide {
		p.xLabelY += axis
	}
	if c.Y.Label != "" {
		axis += fa + 8
	}

	// Above it: the header rows (as in layout, with the X label as the
	// last) and a row for the labels of vertical lines and ranges, which
	// are too close to the first bar to stand inside the plot.
	row := 0.0
	if p.hasTopLabels() {
		row = p.fRule
	}
	budget := math.Inf(1)
	p.autoH = c.Height == 0
	if !p.autoH {
		budget = (p.h-p.pad-axis-p.ct)/2 - plotPadTop
		if row > budget {
			row = 0
		}
		budget -= row
	}
	p.t = p.layoutHeader(budget) + row + plotPadTop
	p.topRow = row > 0
	least, below := p.upDown()
	p.lowerPlot(least)
	below = math.Max(axis+p.pad, below)
	if p.autoH {
		p.h = autoHeight(p.t + float64(float64(max(len(p.cats), 1))*p.rowHeight()) + below)
	}
	p.cb = p.h - p.pad
	p.b = math.Max(p.h-below, p.t+1)
	p.xTickY += p.b
	p.xLabelY += p.b

	// The categories, whose labels fix the left margin.
	p.x = xScale{kind: xBand}
	p.l = math.Max(p.cl+p.layoutRows(), p.margins.Left)

	// The value scale. As on a horizontal x axis, a second pass reserves
	// room for a last tick label that spills past the plot.
	right := math.Max(minRight, p.margins.Right-p.pad)
	for pass := range 2 {
		p.r = math.Max(p.cr-right, p.l+1)
		p.yTicks = p.valueTicksTurned()
		if pass > 0 || len(p.yTicks) == 0 {
			break
		}
		last := p.yTicks[len(p.yTicks)-1]
		need := math.Min(last.v+last.w/2-p.r, cw/4)
		if need <= right {
			break
		}
		right = need
	}
	if c.Y.Label != "" {
		p.xLabel = textwidth.Truncate(c.Y.Label, fa, p.r-p.cl)
	}
	p.positions()
}

// autoHeight returns the height of a chart without one that needs h px.
func autoHeight(h float64) float64 {
	return math.Ceil(math.Min(math.Max(h, minSize), maxSize))
}

// rowHeight returns the height of one category's row in a horizontal chart
// without a Height: what its widest marks take side by side, at the size
// their options ask for, and never less than its label or minRow.
func (p *plan) rowHeight() float64 {
	bars, boxes, reach := 0, 0, 0.0
	for _, s := range p.series {
		switch {
		case s.kind == kindBullet, s.kind == kindBar && (!p.c.Stack || bars == 0), s.kind == kindDiverging && bars == 0:
			bars++
		case s.kind == kindBox:
			boxes++
		case s.kind == kindDot && s.size != nil:
			reach = math.Max(reach, p.bubR)
		case s.kind == kindDot, s.kind == kindDumbbell:
			reach = math.Max(reach, s.dotReach())
		}
	}
	marks := math.Max(float64(float64(max(bars, boxes))*p.barW), 2*reach)
	return math.Max(math.Max(marks+rowPad, p.rowTextHeight()), minRow)
}

// rowTextHeight is the least height of a row of automatic height: room for
// its label, on two lines with X.WrapLabels, whether or not one wraps.
func (p *plan) rowTextHeight() float64 {
	if p.c.X.WrapLabels && !p.c.X.Hide {
		return p.fTick + (p.fTick + 2) + rowTextPad
	}
	return p.fTick + rowTextPad
}

// layoutRows gives p.cats their bands down the plot, from p.t to p.b, and
// sets p.xTicks to the rows' labels. It returns the width of the margin
// they need: the widest label, up to a third of the chart, where labels are
// cut (or, with X.WrapLabels, first split into two lines where the rows
// have room for them). Labels too close together are thinned as those of a
// horizontal axis are, X.KeepTick's last.
func (p *plan) layoutRows() float64 {
	p.x.band = scale.NewBand(p.cats, p.t, p.b)
	p.xTicks = nil
	if p.c.X.Hide {
		return hiddenLeft
	}
	var margin float64
	p.xTicks, margin = p.rowLabels(p.x.band, p.cats, p.catLabels, p.catKeep)
	return margin
}

// rowLabels returns the labels beside the rows of band, one per category,
// or its text in labels when that is not nil, and the margin they need;
// keep is as for thinKeep, nil for none. See layoutRows.
func (p *plan) rowLabels(band scale.Band, cats, labels []string, keep []bool) (ts []tickLabel, margin float64) {
	f := p.fTick
	maxW := math.Max((p.cr-p.cl)/3-tickGap, 0)
	twoLines := p.c.X.WrapLabels && band.Step() >= f+(f+2)+rowLabelGap
	widest := 0.0
	ts = make([]tickLabel, 0, len(cats))
	for i, text := range cats {
		if labels != nil {
			text = labels[i]
		}
		if text == "" {
			continue
		}
		// A label's extent along its axis (v, w) is its height.
		t := tickLabel{v: band.MapIndex(i) + band.Bandwidth()/2, w: f, anchor: "middle", i: i}
		w := textwidth.Width(text, f)
		if w > maxW && twoLines {
			if a, b, ok := splitLabel(text, f); ok {
				text, t.line2 = a, textwidth.Truncate(b, f, maxW)
				t.w += f + 2
				w = math.Max(textwidth.Width(a, f), textwidth.Width(t.line2, f))
			}
		}
		if w > maxW {
			text = textwidth.Truncate(text, f, maxW)
			w = math.Max(textwidth.Width(text, f), textwidth.Width(t.line2, f))
		}
		t.text = text
		widest = math.Max(widest, w)
		ts = append(ts, t)
	}
	if keep != nil {
		ts, _ = thinKeep(ts, keep, rowLabelGap)
	} else {
		ts = thin(ts, rowLabelGap)
	}
	return ts, math.Max(widest+tickGap, minLeft)
}

// valueTicksTurned sets the value scale of a horizontal chart for the
// plot's current width and returns its ticks, thinned to labels that fit.
func (p *plan) valueTicksTurned() []tickLabel {
	c, f := p.c, p.fTick
	count := tickCount(c.Y.Ticks, p.r-p.l, 90)
	p.yCount = count
	lo, hi, fixed := p.yDomain()
	var ticks []float64
	if c.Y.Log {
		ys := scale.NewLog(lo, hi, p.l, p.r)
		if !fixed {
			ys = niceLog(ys)
		}
		p.yLog = logAxis{ys}
		p.y = &p.yLog
		ticks = p.y.Ticks(count)
	} else {
		ys := scale.NewLinear(lo, hi, p.l, p.r)
		if !fixed {
			ys = niceSafe(ys, count)
		}
		p.yLin = linearAxis{ys}
		p.y = &p.yLin
		ticks = linearTicks(p.yLin, count, p.stepY, 0)
	}
	format := p.yTickFormat(ticks, count)
	stepped := false
	if !c.Y.Hide && p.stepY > 0 && !c.Y.Log {
		d := p.yLin.Domain()
		if stepped = stepTicks(d[0], d[1], p.stepY, 1) != nil; stepped {
			ticks = p.thinSteps(p.yLin, count, p.stepY, ticks, format)
		}
	}
	out := make([]tickLabel, len(ticks))
	for i, t := range ticks {
		out[i] = tickLabel{v: p.y.Map(t), anchor: "middle"}
		if !c.Y.Hide {
			out[i].text = format(t)
			out[i].w = textwidth.Width(out[i].text, f)
		}
	}
	if c.Y.Hide {
		return out // gridlines only
	}
	out = p.anchorTicks(out)
	if stepped {
		return out // spaced by thinSteps
	}
	return thin(out, math.Max(minLabelGap, f))
}

// writeRowAxis writes g.hp-axis-y of a horizontal chart: the rows' labels.
func (p *plan) writeRowAxis(w *svg.Writer) { p.writeRowLabels(w, p.xTicks) }

// writeRowLabels writes g.hp-axis-y with the labels ts of rows,
// right-aligned beside the plot. A label on two lines is two tspans, about
// the middle of its row.
func (p *plan) writeRowLabels(w *svg.Writer, ts []tickLabel) {
	w.Open("g", append([]svg.Attr{svg.A("class", "hp-axis hp-axis-y"), svg.A("aria-hidden", "true")}, fontSize(p.fTick, p.f)...)...)
	x := p.l - tickGap
	dy := svg.A("dy", "0.32em")
	for _, t := range ts {
		if t.line2 == "" {
			w.Elem("text", t.text, mutedText("hp-tick", x, t.v, dy, svg.A("text-anchor", "end"))...)
			continue
		}
		half := (p.fTick + 2) / 2
		w.Open("text", mutedText("hp-tick", x, t.v, svg.A("text-anchor", "end"))...)
		w.Elem("tspan", t.text, svg.N("x", x), svg.N("y", t.v-half), dy)
		w.Elem("tspan", t.line2, svg.N("x", x), svg.N("y", t.v+half), dy)
		w.Close("text")
	}
	w.Close("g")
}

// rowBand returns the path of the row band of category i: its band's step
// across the whole plot, so that the bands leave no gap between them.
func (p *plan) rowBand(i int) string {
	half := p.x.band.Step() / 2
	y := p.bandCenter(i)
	return new(svg.Path).M(p.l, y-half).H(p.r).V(y + half).H(p.l).Z().String()
}

// bandPaint is how a row band is painted: not at all, though the pointer
// hits it.
var bandPaint = []svg.Attr{svg.A("fill", "none"), svg.A("pointer-events", "all")}

// writeRowBands writes the targets of a horizontal chart, one per
// category, first in g.hp-marks: under the marks, which so keep their own
// native titles and name their series in a click.
func (p *plan) writeRowBands(w *svg.Writer) {
	rows := p.tipsRows().rows
	for i := range p.cats {
		p.writeTarget(w, p.catKey[i], i, "hp-hit", p.rowBand(i), bandPaint, rows[i])
	}
}

// tipsRows is the payload of a horizontal chart (mode el): a row per
// category, read as a band's, with its anchor in the middle of its band at
// the visible end of the mark that reaches farthest from the baseline, or at
// the baseline without one. Where the domain leaves out zero, the baseline
// is the edge of the plot that bars come in from. The titles of the row bands are read from it too,
// so it is built once.
func (p *plan) tipsRows() *tipsEl {
	if p.rowTips != nil {
		return p.rowTips
	}
	inside := func(x float64) float64 { return math.Max(p.l, math.Min(p.r, x)) }
	base := p.l
	if p.has(zeroKinds...) {
		base = inside(p.y.Map(0))
	}
	ends := make([]float64, len(p.cats))
	for i := range ends {
		ends[i] = base
	}
	for _, s := range p.series {
		cats, _ := s.x.(Categories)
		for i, c := range cats {
			target := math.NaN()
			if s.hasTarget(i) {
				target = p.yPixel(s.target[i])
			}
			for _, v := range [3]float64{s.pyLo[i], s.pyHi[i], target} {
				// The bar's other end may be far outside.
				v = inside(v)
				if e := &ends[p.catIdx[c]]; math.Abs(v-base) > math.Abs(*e-base) { // false for NaN
					*e = v
				}
			}
		}
	}
	t := &tipsEl{pts: make([][2]float64, len(p.cats)), rows: make([]tipRow, len(p.cats))}
	idx := p.pointIndex()
	for i, c := range p.cats {
		t.pts[i] = [2]float64{r2(ends[i]), r2(p.bandCenter(i))}
		t.rows[i] = tipRow{t: c, k: c, v: p.entries(idx, xkey{s: c}, true)}
	}
	p.rowTips = t
	return t
}

// hasTopLabels reports whether a horizontal chart names a RuleY or a SpanY,
// whose labels stand in a row above its plot. It asks the marks, not the
// domain, so that the row stays as the data changes.
func (p *plan) hasTopLabels() bool {
	return slices.ContainsFunc(p.rules, func(r RuleY) bool { return r.Label != "" }) ||
		slices.ContainsFunc(p.annots, func(a *annot) bool { return a.kind == annSpanY && a.label != "" })
}

// placedText is a label's text with its place.
type placedText struct {
	text, anchor string
	x, y         float64
}

// placeTurnedLabels places the labels of a horizontal chart's rules and
// ranges. Those of the vertical ones (RuleY, then SpanY) share the row
// above the plot: each centered over its line or range, or beside the line
// where that would leave the chart or meet a label already placed. Those of
// the horizontal ones (RuleX, SpanX) stand at the right end of the plot: a
// rule's above its line, or below it, and a range's inside its top edge. A
// label with no such place is not drawn; the description names it.
func (p *plan) placeTurnedLabels() {
	rules, xs := p.visibleRules()
	p.ruleText = make([]placedText, len(rules))
	if !slices.ContainsFunc(rules, func(r RuleY) bool { return r.Label != "" }) &&
		!slices.ContainsFunc(p.annItems, func(it annotItem) bool { return it.in && it.label != "" }) {
		return
	}
	f := p.fRule
	placed := newBoxGrid(box{p.cl, p.ct, p.cr, p.cb}, f)
	top := func(label string, x float64) placedText {
		text := textwidth.Truncate(label, f, math.Max(40, (p.r-p.l)/2))
		w := textwidth.Width(text, f)
		y := p.t - topLabelGap
		mid := math.Max(p.cl+w/2, math.Min(p.cr-w/2, x))
		for _, t := range []placedText{{text, "middle", mid, y}, {text, "start", x, y}, {text, "end", x, y}} {
			b := p.ruleLabelBox(t.text, t.x, t.y, t.anchor)
			if b.x0 < p.cl-0.01 || b.x1 > p.cr+0.01 || !placed.free(box{b.x0 - annotGap, b.y0, b.x1 + annotGap, b.y1}) {
				continue
			}
			placed.add(b)
			return t
		}
		return placedText{}
	}
	if p.topRow {
		for i, r := range rules {
			if r.Label != "" {
				p.ruleText[i] = top(r.Label, xs[i])
			}
		}
	}
	for i := range p.annItems {
		it := &p.annItems[i]
		if !it.in || it.label == "" {
			continue
		}
		if it.a.kind == annSpanY {
			if p.topRow {
				t := top(it.label, (math.Max(p.l, it.x)+math.Min(p.r, it.x1))/2)
				it.text, it.lx, it.ly, it.anchor = t.text, t.x, t.y, t.anchor
			}
			continue
		}
		text := textwidth.Truncate(it.label, f, math.Max(40, (p.r-p.l)/2))
		ys := []float64{it.x - topLabelGap, it.x + f + 3} // the baseline above the line, or below
		if it.a.kind == annSpanX {
			ys = []float64{it.x + f + 2}
		}
		for _, y := range ys {
			b := p.ruleLabelBox(text, p.r, y, "end")
			if b.y0 < p.t || b.y1 > p.b || it.a.kind == annSpanX && b.y1 > it.x1 || !placed.free(b) {
				continue
			}
			placed.add(b)
			it.text, it.lx, it.ly, it.anchor = text, p.r, y, "end"
			break
		}
	}
}

// describeTurned returns the description's sentence on the categories, and
// describeValues the one on the values: a horizontal chart has no axis a
// reader would call X or Y.
func (p *plan) describeTurned() string {
	n := len(p.cats)
	s := axisRole("Categories", p.c.X.Label) + ": " + strconv.Itoa(n) + ", "
	if n == 1 {
		return s + p.cats[0] + "."
	}
	return s + "from " + p.cats[0] + " to " + p.cats[n-1] + "."
}

// axisRole names what an axis of a horizontal chart shows, and its label:
// "Values (Revenue)".
func axisRole(role, label string) string {
	if label == "" {
		return role
	}
	return role + " (" + label + ")"
}
