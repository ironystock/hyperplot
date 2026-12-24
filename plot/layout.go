package plot

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/ironystock/hyperplot/internal/textwidth"
	"github.com/ironystock/hyperplot/scale"
)

const (
	standalonePad = 16  // margin around a standalone chart
	plotPadTop    = 8   // space between the header rows and the plot
	tickGap       = 8   // space between the plot and Y tick labels
	minLeft       = 24  // minimum left margin when Y labels show
	hiddenLeft    = 8   // left margin when Y labels are hidden
	minRight      = 12  // minimum right margin
	minLabelGap   = 6   // minimum space between X tick labels (at least the tick size)
	directOffset  = 8   // direct label distance from the last point
	clipPad       = 6   // the clip rect overhangs the plot so edge dots show
	maxPixel      = 1e6 // pixel coordinates are clamped to ±maxPixel
	keyGap        = 6   // space between a legend key and its name
	itemGap       = 16  // space between legend items
)

// tickLabel is one positioned tick label.
type tickLabel struct {
	v      float64 // position along the axis, in pixels
	text   string
	w      float64 // estimated width
	anchor string  // "start", "middle" or "end" (x labels only)
	i      int     // the category's index (band x labels only)
	// line2 is a wrapped band label's second line, under text, and w the
	// wider line's width; row is 1 for a staggered label drawn on the
	// second row (X.WrapLabels only).
	line2 string
	row   int
}

// extent returns the horizontal extent of an x tick label.
func (t tickLabel) extent() (float64, float64) {
	switch t.anchor {
	case "start":
		return t.v, t.v + t.w
	case "end":
		return t.v - t.w, t.v
	}
	return t.v - t.w/2, t.v + t.w/2
}

// directLabel is a series name drawn at the series' last point.
type directLabel struct {
	s    *series
	text string
	i    int // index of the last valid point
}

func clampPx(v float64) float64 { return math.Max(-maxPixel, math.Min(maxPixel, v)) }

// niceSafe returns s.Nice(count), or s itself if rounding the domain
// failed to produce finite bounds.
func niceSafe(s scale.Linear, count int) scale.Linear {
	n := s.Nice(count)
	if !valid(n.Domain[0]) || !valid(n.Domain[1]) || n.Domain[0] == n.Domain[1] {
		return s
	}
	return n
}

func tickCount(n int, length, per float64) int {
	if n <= 0 {
		n = max(2, int(math.Round(length/per)))
	}
	return min(n, maxTickCount)
}

func (p *plan) showTitle() bool { return p.c.Standalone || p.c.ShowTitle }

func (p *plan) layout() {
	if p.turn {
		p.layoutTurned()
		return
	}
	c, ft, fa := p.c, p.fTick, p.fAxis
	if c.Standalone {
		p.pad = standalonePad
	}
	p.cl, p.cr, p.ct, p.cb = p.pad, p.w-p.pad, p.pad, p.h-p.pad
	cw := p.cr - p.cl

	// Bottom: X tick labels, X label.
	bottom := p.cb
	if c.X.Label != "" {
		bottom -= fa + 8
	}
	if !c.X.Hide {
		bottom -= ft + 10 + p.xRow2()
	} else {
		bottom -= 4
	}

	// Top: title row, legend rows, Y label row, padding.
	p.t = p.layoutHeader((bottom-p.ct)/2-plotPadTop) + plotPadTop
	least, below := p.upDown()
	p.lowerPlot(least)
	p.b = math.Max(math.Min(bottom, p.h-below), p.t+1)
	if p.eqInset > 0 {
		// EqualScale's y pass (see equalScale): the plot shorter by the
		// inset at each end, after the header kept its budget, and the
		// X axis rows moved up with its bottom. The plot keeps at least
		// 1 px of height, about the same middle.
		inset := math.Max(math.Min(p.eqInset, (p.b-p.t-1)/2), 0)
		p.t += inset
		p.b -= inset
	}
	p.xTickY = p.b + ft + 4
	if c.X.Label != "" {
		p.xLabelY = p.b + fa + 2
		if !c.X.Hide {
			p.xLabelY += ft + 10 + p.xRow2()
		}
	}

	// Y scale, which fixes the left margin.
	count := tickCount(c.Y.Ticks, p.b-p.t, 50)
	lo, hi, fixed := p.yDomain()
	var ticks []float64
	if c.Y.Log {
		ys := scale.NewLog(lo, hi, p.b, p.t)
		if !fixed {
			ys = niceLog(ys)
		}
		p.yLog = logAxis{ys}
		p.y = &p.yLog
		ticks, count = p.logYTicks(count, ft)
	} else {
		ys := scale.NewLinear(lo, hi, p.b, p.t)
		if !fixed {
			ys = niceSafe(ys, count)
		}
		p.yLin = linearAxis{ys}
		p.y = &p.yLin
		ticks = linearTicks(p.yLin, count, p.stepY, ft) // labels at least their height apart
	}
	p.yCount = count
	format := p.yTickFormat(ticks, count)
	left := float64(hiddenLeft)
	if !c.Y.Hide {
		var widest float64
		p.yTicks = make([]tickLabel, 0, len(ticks))
		for _, t := range ticks {
			s := format(t)
			w := textwidth.Width(s, ft)
			widest = math.Max(widest, w)
			p.yTicks = append(p.yTicks, tickLabel{v: p.y.Map(t), text: s, w: w})
		}
		left = math.Min(math.Max(widest+tickGap, minLeft), cw/2)
	} else {
		for _, t := range ticks {
			p.yTicks = append(p.yTicks, tickLabel{v: p.y.Map(t)})
		}
	}
	// EqualScale's y passes never let the left margin narrow (see
	// equalScale); eqMinLeft is 0 otherwise.
	left = math.Max(math.Max(left, p.eqMinLeft), p.margins.Left-p.cl)
	p.l = p.cl + left

	// Direct labels fix the right margin; they depend only on Y.
	right := math.Max(minRight, p.margins.Right-p.pad)
	if w := p.planDirectLabels(); w > 0 {
		right = math.Max(right, math.Min(w+14, cw/3))
	}

	// X scale. A first pass measures how far the last tick label spills
	// past the plot; the second reserves room for it.
	for pass := range 2 {
		p.r = math.Max(p.cr-right, p.l+1)
		p.setXScale()
		p.xTicks = p.xTickLabels()
		if pass > 0 || p.xk == xBand || len(p.xTicks) == 0 {
			break
		}
		last := p.xTicks[len(p.xTicks)-1]
		need := math.Min(last.v+last.w/2-p.r, cw/4)
		if need <= right {
			break
		}
		right = need
	}
	p.finishX()
}

// finishX finishes the x axis once the plot's left and right edges and
// the x scale and tick labels for them are set: the value formats,
// anchoring and thinning the tick labels, the X label, and every point's
// position. EqualScale's x pass (see equalScale) runs it again after
// narrowing the plot.
func (p *plan) finishX() {
	c, ft, fa := p.c, p.fTick, p.fAxis
	switch {
	case p.xk == xTime && c.X.TimeValueFormat != nil:
		p.x.timeFmt = c.X.TimeValueFormat
	case p.xk == xTime:
		// Full labels for tooltips and tables: at the ticks' precision,
		// or finer where the data needs it (30-second buckets under
		// minute ticks), so that no two rows read alike.
		p.x.timeFmt = p.x.tim.FormatterFor(p.x.count, p.dataTimes)
	case p.xk == xLinear && c.X.Format == nil:
		// Likewise for numbers: x values head tooltip and table rows.
		p.xNum = distinctFormat(p.distinctXs())
	}
	p.binHeadings()
	switch {
	case p.xStepped():
		// Spaced by thinSteps, at least two of them; thin would keep
		// one of two that crowd, and would not keep zero.
		p.xTicks = p.anchorTicks(p.xTicks)
	case p.xSpaced:
		// Spaced by wrapLabels, which checked each row; thin knows one
		// row only, and would undo a stagger.
		p.xTicks = p.anchorTicks(p.xTicks)
	case p.xk == xBand && p.catKeep != nil:
		p.xTicks, _ = thinKeep(p.anchorTicks(p.xTicks), p.catKeep, math.Max(minLabelGap, ft))
	default:
		p.xTicks = thin(p.anchorTicks(p.xTicks), math.Max(minLabelGap, ft))
	}
	if c.X.Hide {
		p.xTicks = nil
	}
	if c.X.Label != "" {
		p.xLabel = textwidth.Truncate(c.X.Label, fa, p.r-p.cl)
	}
	p.positions()
}

// layoutHeader lays out the rows above the plot (the visible title, the
// legend and the Y label) and returns their bottom edge. The rows may
// take at most budget px, so that a short or narrow chart with many
// series still has a plot (half of the height left after the X axis
// rows). Rows that do not fit are dropped whole, in this order: the
// legend (after trying shorter names), the Y label, the title. The
// tooltip and the data table still name every series.
func (p *plan) layoutHeader(budget float64) float64 {
	c, f := p.c, p.f
	cw := p.cr - p.cl
	legendRowH := p.fLegend + 6
	var titleH, yLabelH float64
	if p.showTitle() && c.Title != "" {
		titleH = math.Round(f*1.25) + 10
	}
	nSeries := len(p.series)
	label := c.Y.Label // the vertical axis's
	if p.turn {
		label = c.X.Label
	}
	if p.el != nil {
		nSeries = len(p.el.groups)
	} else if label != "" {
		yLabelH = p.fAxis + 6 // an element chart has no axis to label
	}
	switch c.Legend {
	case LegendShow:
		p.showLegend = nSeries > 0
	case LegendAuto:
		// The ramp keys of Cells and a Heatmap are the only key to their
		// colors, and a Bullet's and a Gauge's to their targets and ranges.
		p.showLegend = nSeries >= 2 || p.has(kindCells) || p.bulletKeyed() || p.el != nil && len(p.el.keys) > 0
	}
	maxName := math.Max(40, math.Min(200, cw-24))
	var entries []legendEntry
	if p.showLegend {
		entries = p.seriesLegend()
		fits := false
		for _, mn := range []float64{maxName, math.Min(maxName, 60)} {
			if titleH+yLabelH+float64(p.layoutLegend(entries, 0, mn))*legendRowH <= budget {
				fits, maxName = true, mn
				break
			}
		}
		p.showLegend = fits
		p.legend = nil
	}
	if titleH+yLabelH > budget {
		yLabelH = 0
	}
	if titleH > budget {
		titleH = 0
	}

	top := p.ct
	if titleH > 0 {
		p.titleSize = math.Round(f * 1.25)
		p.title = textwidth.Truncate(c.Title, p.titleSize, cw)
		p.titleY = top + p.titleSize
		top += titleH
	}
	if p.showLegend {
		top += float64(p.layoutLegend(entries, top, maxName)) * legendRowH
	}
	if yLabelH > 0 {
		p.yLabel = textwidth.Truncate(label, p.fAxis, cw)
		p.yLabelY = top + yLabelH/2
		top += yLabelH
	}
	return top
}

// dataTimes yields every time x value of every series: the edges of a
// Bins, not its centers, which no reader sees.
func (p *plan) dataTimes(yield func(time.Time) bool) {
	for _, s := range p.series {
		ts, _ := s.shownX().(Times)
		for _, t := range ts {
			if !yield(t) {
				return
			}
		}
	}
}

// shownX returns the x values that tooltips and tables write for s: its x,
// or the edges of a Bins.
func (s *series) shownX() Values {
	if s.edges != nil {
		return s.edges
	}
	return s.x
}

// distinctXs returns every valid numeric x value of every series (the
// edges of a Bins), sorted and without duplicates.
func (p *plan) distinctXs() []float64 {
	var xs []float64
	for _, s := range p.series {
		fs, _ := s.shownX().(Floats)
		for _, v := range fs {
			if v == 0 {
				v = 0 // fold −0 into 0
			}
			if valid(v) {
				xs = append(xs, v)
			}
		}
	}
	slices.Sort(xs)
	return slices.Compact(xs)
}

// setXScale builds the x scale for the plot's current horizontal extent.
func (p *plan) setXScale() {
	c := p.c
	count := tickCount(c.X.Ticks, p.r-p.l, 90)
	p.x = xScale{kind: p.xk, count: count}
	switch p.xk {
	case xTime:
		t0, t1 := p.timeDomain()
		p.x.tim = scale.Time{Domain: [2]time.Time{t0, t1}, Range: [2]float64{p.l, p.r}, Location: c.Location}
		p.x.ms = timeWire(t0, t1)
	case xBand:
		l, r := p.planEndLabels()
		p.x.band = scale.NewBand(p.cats, l, r)
	default:
		lo, hi, fixed := p.xDomain()
		if c.X.Log {
			xs := scale.NewLog(lo, hi, p.l, p.r)
			if !fixed {
				xs = niceLog(xs)
			}
			p.xLog = logAxis{xs}
			p.x.lin = &p.xLog
			break
		}
		xs := scale.NewLinear(lo, hi, p.l, p.r)
		if !fixed {
			xs = niceSafe(xs, count)
			// A Candle's padding (see candlePad) widens the nice domain
			// only where it falls short: rounding the padded extent
			// instead would often add a whole tick step on each side.
			if p.xPad > 0 {
				d := xs.Domain
				if lo, hi := math.Min(d[0], p.xMin-p.xPad), math.Max(d[1], p.xMax+p.xPad); lo != d[0] || hi != d[1] {
					xs = scale.NewLinear(lo, hi, p.l, p.r)
				}
			}
		}
		p.xLin = linearAxis{xs}
		p.x.lin = &p.xLin
	}
}

// xTickLabels returns the x tick labels, centered on their ticks.
func (p *plan) xTickLabels() []tickLabel {
	c, f := p.c, p.fTick
	p.xSpaced = false
	var out []tickLabel
	add := func(x float64, s string) {
		out = append(out, tickLabel{v: x, text: s, w: textwidth.Width(s, f), anchor: "middle"})
	}
	switch p.xk {
	case xTime:
		format := c.X.TimeFormat
		if format == nil {
			format = p.x.tim.TickFormatFor(p.x.count)
		}
		for _, t := range p.x.tim.Ticks(p.x.count) {
			add(p.timeX(t), format(t))
		}
	case xBand:
		half := p.x.band.Bandwidth() / 2
		// A category's label is X.CategoryFormat's text when that is set,
		// and its "" draws none, so no trial below sees it.
		labels := func(maxW float64) []tickLabel {
			out = out[:0:0]
			for i, cat := range p.cats {
				if p.catLabels != nil {
					if cat = p.catLabels[i]; cat == "" {
						continue
					}
				}
				add(p.x.band.MapIndex(i)+half, textwidth.Truncate(cat, f, maxW))
				out[len(out)-1].i = i
			}
			return out
		}
		// Labels up to 160 px, thinned if they collide. But when
		// truncating each label to its band step (less the label gap)
		// lets every band keep a label, do that instead: one long
		// category then cannot hide its neighbors. Truncating and still
		// thinning would be the worst of both ("10:3…" on every other
		// band), so that never happens. Each trial asks only whether
		// every label fits (rowsClear: on one row here), which is when
		// thin and thinKeep both draw every label, so X.KeepTick cannot
		// change a trial; the whole labels returned last are thinned in
		// finishX, by thinKeep when KeepTick is set, as wrapLabels'
		// last resort is.
		gap := math.Max(minLabelGap, f)
		full := labels(160)
		if p.xRow2() > 0 {
			return p.wrapLabels(full, labels, gap)
		}
		if p.rowsClear(full, gap) {
			return full
		}
		if maxW := p.x.band.Step() - gap; maxW >= 40 {
			if short := labels(maxW); p.rowsClear(short, gap) {
				return short
			}
		}
		return full
	case xLinear:
		var ticks []float64
		if c.X.Log {
			ticks = p.x.lin.Ticks(p.x.count)
		} else {
			ticks = linearTicks(p.xLin, p.x.count, p.stepX, 0)
		}
		format := c.X.Format
		if format == nil {
			format = p.x.lin.TickFormat(ticks, p.x.count)
		}
		if p.xStepped() {
			// An extended axis: its multiples thinned here by width,
			// formatted as all of them are; other ticks are thinned in
			// layout.
			ticks = p.thinSteps(p.xLin, p.x.count, p.stepX, ticks, format)
		}
		for _, t := range ticks {
			add(p.x.lin.Map(t), format(t))
		}
	}
	return out
}

// anchorTicks anchors labels that would overflow the content box at
// their outer edge instead of their center.
func (p *plan) anchorTicks(ts []tickLabel) []tickLabel {
	for i := range ts {
		t := &ts[i]
		switch {
		case t.v-t.w/2 < p.cl:
			t.anchor = "start"
		case t.v+t.w/2 > p.cr:
			t.anchor = "end"
		}
	}
	return ts
}

// xRow2 returns the height of the second row of x tick labels that
// X.WrapLabels reserves on a visible band axis (the tick size plus 2 px,
// whether or not anything wraps, so the plot does not move with the
// data), or 0.
func (p *plan) xRow2() float64 {
	if p.c.X.WrapLabels && p.xk == xBand && !p.c.X.Hide {
		return p.fTick + 2
	}
	return 0
}

// wrapLabels is xTickLabels' band cascade with X.WrapLabels set, given
// the whole labels (full), the labels truncated to a width, and the
// label gap. The first that fits wins: the whole labels on one row; the
// labels wider than the band step less the gap split into two lines
// (see splitLabel); the whole labels staggered, every odd band's on the
// second row; the labels truncated to the step less the gap, when that
// is at least 40 px. Each of those is marked spaced, so finishX does not
// thin it again. Otherwise it returns the wrapped labels, which finishX
// thins (by thin or thinKeep) as it thins the whole labels without
// WrapLabels.
func (p *plan) wrapLabels(full []tickLabel, labels func(float64) []tickLabel, gap float64) []tickLabel {
	f := p.fTick
	fits := func(ts []tickLabel) bool {
		if p.rowsClear(ts, gap) {
			p.xSpaced = true
			return true
		}
		return false
	}
	if fits(full) {
		return full
	}
	maxW := p.x.band.Step() - gap
	wrapped := slices.Clone(full)
	split := false
	for j := range wrapped {
		t := &wrapped[j]
		if t.w <= maxW {
			continue
		}
		text := p.cats[t.i]
		if p.catLabels != nil {
			text = p.catLabels[t.i]
		}
		if a, b, ok := splitLabel(text, f); ok {
			a, b = textwidth.Truncate(a, f, 160), textwidth.Truncate(b, f, 160)
			t.text, t.line2, t.w = a, b, math.Max(textwidth.Width(a, f), textwidth.Width(b, f))
			split = true
		}
	}
	if split && fits(wrapped) {
		return wrapped
	}
	staggered := slices.Clone(full)
	for j := range staggered {
		staggered[j].row = staggered[j].i % 2
	}
	if fits(staggered) {
		return staggered
	}
	if maxW >= 40 {
		if short := labels(maxW); fits(short) {
			return short
		}
	}
	return wrapped
}

// rowsClear reports whether every x tick label in ts, anchored as
// finishX anchors it, clears the label before it on its row by gap.
func (p *plan) rowsClear(ts []tickLabel, gap float64) bool {
	ts = p.anchorTicks(slices.Clone(ts))
	var last [2]*tickLabel
	for j := range ts {
		t := &ts[j]
		if l := last[t.row]; l != nil && !clears(*l, *t, gap) {
			return false
		}
		last[t.row] = t
	}
	return true
}

// splitLabel splits a tick label into two lines at the break that makes
// the wider line shortest at font size f, the earliest of equals: after
// a run of spaces, which is dropped, or after an en dash "–", which ends
// the first line (spaces after it are dropped). A break that would leave
// a line empty is not one. It reports false for a label with no break.
// It measures each rune a few times at most, so a long label costs
// linear time.
func splitLabel(s string, f float64) (line1, line2 string, ok bool) {
	const dash = "–"
	total := textwidth.Width(s, f)
	best := math.Inf(1)
	var pre float64 // the width of s[:j]
	last := 0
	for j, r := range s {
		pre += textwidth.Width(s[last:j], f)
		last = j
		var end int // where the first line ends and the dropped text, if any, starts
		switch {
		case r == ' ' && j > 0 && s[j-1] != ' ':
			end = j
		case r == '–':
			end = j + len(dash)
		default:
			continue
		}
		rest := strings.TrimLeft(s[end:], " ") // the second line
		if end == 0 || rest == "" {
			continue
		}
		w1 := pre + textwidth.Width(s[j:end], f)
		w2 := total - pre - textwidth.Width(s[j:len(s)-len(rest)], f)
		// Widths are sums in different orders, so equal lines may differ
		// in their last bits: a later break must be shorter by more than
		// rounding to win.
		if w := math.Max(w1, w2); w < best-1e-9 {
			best, line1, line2, ok = w, s[:end], rest, true
		}
	}
	return line1, line2, ok
}

// thin keeps every k-th label, for the smallest k at which every two kept
// labels are at least gap apart.
func thin(ts []tickLabel, gap float64) []tickLabel {
	out, _ := thinWork(ts, gap)
	return out
}

// thinWork is thin, and also returns the number of label pairs it
// compared (see TestThinKeepWork).
func thinWork(ts []tickLabel, gap float64) ([]tickLabel, int) {
	n, work := len(ts), 0
	for k := 1; k < n; k++ {
		ok := true
		for i := k; i < n && ok; i += k {
			work++
			ok = clears(ts[i-k], ts[i], gap)
		}
		if ok {
			if k == 1 {
				return ts, work
			}
			out := make([]tickLabel, 0, n/k+1)
			for i := 0; i < n; i += k {
				out = append(out, ts[i])
			}
			return out, work
		}
	}
	if n > 0 {
		return ts[:1], work
	}
	return ts, work
}

// clears reports whether label b starts at least gap after label a ends.
func clears(a, b tickLabel, gap float64) bool {
	_, end := a.extent()
	start, _ := b.extent()
	return start-end >= gap
}

// thinKeep thins band x labels as thin does, except that it never drops
// a label for an unkept one: keep[t.i] reports whether X.KeepTick keeps
// label t. Labels that all fit are returned as they are. Otherwise the
// kept labels are drawn, except those keepClear drops where two of them
// collide; a kept label that drops is not drawn. Between two drawn kept
// labels, or a drawn kept label and an end of the axis, each run of
// unkept labels is thinned on its own: from the first that clears the
// kept label on its left by gap, it keeps every k-th label up to the
// last that clears the kept label on its right, for the smallest k at
// which those clear each other. With no label kept it is thin.
//
// It also returns the number of label pairs it compared (see
// TestThinKeepWork): keepClear compares each kept label once, and each
// k scans at most about n/k labels of a run of n before it fails, so a
// run costs O(n log n), as thin does.
func thinKeep(ts []tickLabel, keep []bool, gap float64) ([]tickLabel, int) {
	work := 0
	fits := true
	var kept []tickLabel
	for j, t := range ts {
		if keep[t.i] {
			kept = append(kept, t)
		}
		if j > 0 && fits {
			work++
			fits = clears(ts[j-1], t, gap)
		}
	}
	if fits {
		return ts, work
	}
	if len(kept) == 0 {
		out, w := thinWork(ts, gap)
		return out, work + w
	}
	var w int
	kept, w = keepClear(kept, gap)
	work += w

	out := make([]tickLabel, 0, len(kept)*2)
	var run []tickLabel // the unkept labels since the last drawn kept one
	next := 0           // the next drawn kept label
	for _, t := range ts {
		if next < len(kept) && t.i == kept[next].i {
			if next == 0 {
				out, work = thinRun(out, run, nil, &kept[next], gap, work)
			} else {
				out, work = thinRun(out, run, &kept[next-1], &kept[next], gap, work)
			}
			out = append(out, t)
			run = run[:0]
			next++
		} else if !keep[t.i] {
			run = append(run, t)
		}
	}
	out, work = thinRun(out, run, &kept[len(kept)-1], nil, gap, work)
	return out, work
}

// keepClear returns the labels thinKeep draws of the kept labels kept
// (in axis order), where two of them may collide: the later label wins,
// as "OT" over "P3" where both do not fit. It scans from the last label
// to the first, drawing the last and then each label that clears, by
// gap, the one it drew before (the nearest drawn label on its right,
// and so every drawn label on its right). So the last kept label is
// always drawn, and so is every kept label that collides with no other
// kept label; of labels that collide in a chain, the last is drawn and
// then, leftwards, each that clears the last drawn. It overwrites kept,
// and also returns the number of label pairs it compared, one per label
// after the first.
func keepClear(kept []tickLabel, gap float64) ([]tickLabel, int) {
	if len(kept) < 2 {
		return kept, 0
	}
	d := len(kept) - 1 // kept[d:] are drawn
	for j := d - 1; j >= 0; j-- {
		if clears(kept[j], kept[d], gap) {
			d--
			kept[d] = kept[j]
		}
	}
	return kept[d:], len(kept) - 1
}

// thinRun appends to out the labels thinKeep draws of run, the unkept
// labels between the kept labels left and right (nil for an end of the
// axis), and adds the label pairs it compares to work.
func thinRun(out, run []tickLabel, left, right *tickLabel, gap float64, work int) ([]tickLabel, int) {
	o := 0 // the first label that clears left
	for ; left != nil && o < len(run); o++ {
		work++
		if clears(*left, run[o], gap) {
			break
		}
	}
	if o == len(run) {
		return out, work
	}
	if right != nil {
		work++
		if !clears(run[o], *right, gap) {
			return out, work
		}
	}
	for k := 1; ; k++ {
		end, ok := len(run), true // labels o, o+k, … before end are drawn
		for j := o + k; j < len(run); j += k {
			if right != nil {
				work++
				if !clears(run[j], *right, gap) {
					end = j
					break
				}
			}
			work++
			if !clears(run[j-k], run[j], gap) {
				ok = false
				break
			}
		}
		if ok {
			for j := o; j < end; j += k {
				out = append(out, run[j])
			}
			return out, work
		}
	}
}

// planDirectLabels decides whether to label series at their last points
// and returns the width of the widest label, or 0 for none; a label
// beside an end dot larger than r 4 counts as wider by the difference
// (see directGap), so the right margin keeps its room, and its text is
// truncated by the difference more, so that it still fits the margin's
// cap of a third of the chart; with no room left even for "…", no labels
// are drawn. Labels are
// drawn for 2–4 line and area series, all or nothing: if any two would
// sit within their font size plus 2 px of each other vertically, none
// are drawn. DirectLabelsHide draws none, and nor does a chart with a
// Line's EndLabels, which name the series already.
func (p *plan) planDirectLabels() float64 {
	n := len(p.series)
	if n < 2 || n > 4 || p.c.DirectLabels == DirectLabelsHide || p.endLabeled() {
		return 0
	}
	f := p.fDirect
	maxW := math.Max(40, (p.cr-p.cl)*0.25)
	ys := make([]float64, 0, n)
	labels := make([]directLabel, 0, n)
	var widest float64
	for _, s := range p.series {
		if s.kind != kindLine && s.kind != kindArea {
			return 0
		}
		last := lastPlotted(s)
		if last < 0 {
			return 0
		}
		y := p.y.Map(s.hi[last])
		if y < p.t-1 || y > p.b+1 || !p.xInDomain(s, last) {
			return 0 // outside a fixed domain
		}
		ys = append(ys, y)
		// A label beside a larger end dot needs as much more room, and the
		// right margin is capped at a third of the chart, so its text gets
		// that much less and still ends inside the chart.
		budget := maxW
		extra := s.directGap() - directOffset
		if extra > 0 {
			budget = math.Min(maxW, (p.cr-p.cl)/3-directOffset-extra)
			if budget < textwidth.Width("…", f) {
				return 0 // no room beside the end dot: no direct labels
			}
		}
		text := textwidth.Truncate(s.label, f, budget)
		widest = math.Max(widest, textwidth.Width(text, f)+extra)
		labels = append(labels, directLabel{s: s, text: text, i: last})
	}
	slices.Sort(ys)
	for i := 1; i < len(ys); i++ {
		if ys[i]-ys[i-1] < f+2 {
			return 0
		}
	}
	p.direct = labels
	return widest
}

// lastPlotted returns the index of the last point of s that has both a
// valid x and a valid y, or -1.
func lastPlotted(s *series) int {
	for i := len(s.hi) - 1; i >= 0; i-- {
		if math.IsNaN(s.hi[i]) {
			continue
		}
		if x, ok := s.x.(Floats); ok && !valid(x[i]) {
			continue
		}
		return i
	}
	return -1
}

// xInDomain reports whether the i-th x value of s lies inside the X
// domain. It needs no x scale, so the right margin can be chosen before
// the scale is built: an automatic domain holds every x by construction
// (rounding it outward and a Candle's padding only widen it), so only a fixed Domain or
// TimeDomain can leave a point outside.
func (p *plan) xInDomain(s *series, i int) bool {
	switch x := s.x.(type) {
	case Floats:
		lo, hi, _ := p.xDomain()
		return x[i] >= lo && x[i] <= hi
	case Times:
		t0, t1 := p.timeDomain()
		if t0.Equal(t1) { // drawn with a second on each side (timeWire)
			t0, t1 = t0.Add(-instantPad), t1.Add(instantPad)
		}
		return !x[i].Before(t0) && !x[i].After(t1)
	}
	return true
}

func lastValid(v []float64) int {
	for i := len(v) - 1; i >= 0; i-- {
		if !math.IsNaN(v[i]) {
			return i
		}
	}
	return -1
}

// xPixel maps the i-th x value of s to a pixel, or NaN if it is missing.
func (p *plan) xPixel(s *series, i int) float64 {
	switch x := s.x.(type) {
	case Floats:
		if !valid(x[i]) {
			return math.NaN()
		}
		return clampPx(p.x.lin.Map(x[i]))
	case Times:
		return clampPx(p.timeX(x[i]))
	case Categories:
		return p.bandCenter(p.catIdx[x[i]])
	}
	return math.NaN()
}

func (p *plan) bandCenter(i int) float64 {
	return p.x.band.MapIndex(i) + p.x.band.Bandwidth()/2
}

// yPixel maps a y value to a pixel, keeping NaN.
func (p *plan) yPixel(v float64) float64 {
	if math.IsNaN(v) {
		return v
	}
	return clampPx(p.y.Map(v))
}

// positions computes every point's pixel position.
func (p *plan) positions() {
	for _, s := range p.series {
		n := len(s.y)
		s.px = make([]float64, n)
		s.pyLo = make([]float64, n)
		s.pyHi = make([]float64, n)
		for i := range n {
			s.px[i] = p.xPixel(s, i)
			s.pyHi[i] = p.yPixel(s.hi[i])
			s.pyLo[i] = p.yPixel(s.lo[i])
			if math.IsNaN(s.px[i]) {
				s.pyHi[i], s.pyLo[i] = math.NaN(), math.NaN()
			}
		}
	}
}
