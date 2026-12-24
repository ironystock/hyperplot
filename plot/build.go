package plot

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ironystock/hyperplot/scale"
)

const (
	defaultWidth     = 640
	defaultHeight    = 320
	minSize          = 50
	maxSize          = 32768
	defaultFontSize  = 12
	minFontSize      = 4
	maxFontSize      = 96
	defaultBarWidth  = 24
	defaultBarRadius = 4
	maxBarRadius     = 96
	maxSeries        = 8
	maxTickCount     = 200
)

// plan holds everything computed from a Chart before any markup is
// written. Building it validates the chart; writing it cannot fail.
type plan struct {
	c    *Chart
	id   string
	css  string // Chart.Class, normalized by authorClass
	w, h float64
	f    float64
	barW float64
	barR float64 // a bar's corner radius (Chart.BarRadius), 0 for square
	pad  float64

	// The font size of each kind of text (Chart.TypeSizes, with zeros
	// resolved to f): tick labels, axis titles, rule and annotation
	// labels, dot and waterfall value labels, direct labels and legend
	// labels.
	fTick, fAxis, fRule, fDot, fDirect, fLegend float64

	series []*series
	rules  []RuleY
	xk     xKind
	turn   bool    // Chart.Horizontal, on a chart with axes (see horizontal.go)
	kinds  kindSet // the kinds of the series; see has

	// annots are the RuleX, SpanX, SpanY and Shape marks, in mark order, and
	// annItems the elements they draw (see annotLayout).
	annots   []*annot
	annItems []annotItem

	// el is the chart's elements when its marks are drawn without x and y
	// axes (a Pie), read in hover mode el (see el.go), and nil for a chart
	// on axes. A plan has series or el, never both.
	el *elChart

	// Categories of a band x axis: X.Categories, or those of the marks in
	// order of first appearance.
	cats   []string
	catIdx map[string]int
	catKey []string
	// The tick label of each category (X.CategoryFormat's, nil for the
	// category itself) and whether X.KeepTick keeps it (nil for none);
	// see tickOptions.
	catLabels []string
	catKeep   []bool

	// Raw data extents.
	xMin, xMax float64   // linear x
	tMin, tMax time.Time // time x
	hasX       bool
	yLo, yHi   float64
	// What the marks ask of the automatic domains (set by extents): that
	// they hold zero (Axis.Zero, bars), that the Y domain has zero in its
	// middle (Diverging), and that the x domain is the extent itself, not
	// rounded (Bins).
	zeroX, zeroY, centered, wholeX bool
	// The widening of an automatic x domain on each side for a Candle's
	// first and last bodies (see candlePad): xPad on a linear axis, tPad
	// on a time axis. Zero for none.
	xPad float64
	tPad xGap
	// Bubbles (see bubble.go): sized is whether any Dot has Size, bubR
	// the radius of a bubble of size bubMax (the scale's largest size; 0
	// when every size is 0), sizeLabel and sizeUnit the size's part label
	// and its unit as appended to each size. fitY and fitX are the
	// automatic y and linear x domains the bubbles fit in, drawn as they
	// are ([0 0] for none), stepY and stepX the tick steps of those the
	// bubbles extended, the first layout's (0 for none; see stepTicks), and
	// padT widens each end of an automatic time x domain so that the
	// largest bubble fits (zero for none); see layoutAll.
	sized        bool
	bubR, bubMax float64
	sizeLabel    string
	sizeUnit     string
	fitY, fitX   [2]float64
	stepY, stepX float64
	padT         xGap
	// EqualScale's y pass (see equalScale): eqInset shortens the plot at
	// its top and at its bottom, and eqMinLeft is the narrowest left
	// margin the layout may pick. Both 0 otherwise.
	eqInset, eqMinLeft float64
	// dotMax is the farthest the plain dots (a Dot's, a Line's Points)
	// reach from their centers, at least dotRadius, and clip the overhang of the plot's
	// clip rect (see setClip).
	dotMax, clip float64

	// Units as appended to each value, shortened (see maxUnit).
	xUnit, yUnit string
	// xNum formats linear x values when X.Format is nil; see
	// distinctFormat. nil means formatValue.
	xNum func(float64) string
	// binHeads is the heading of each interval of a Bins (see
	// binHeadings), nil without one.
	binHeads []string

	// Scales and ticks.
	x      xScale
	y      axisScale
	yCount int // the y axis's tick count (x's is x.count)
	yTicks []tickLabel
	xTicks []tickLabel
	// xSpaced reports that xTickLabels already spaced the x tick labels
	// (X.WrapLabels found labels that fit, perhaps on two rows), so
	// finishX anchors them and does not thin them.
	xSpaced bool

	// yLin and xLin hold the linear scales p.y and p.x.lin point at, so
	// that storing them in the interface allocates nothing beyond the
	// plan itself; yLog and xLog the scales of an axis with Axis.Log.
	yLin, xLin linearAxis
	yLog, xLog logAxis

	// margins is Chart.MinMargins, as planMargins returns it, and autoH
	// whether the chart's height follows from its rows, not from Height.
	margins Margins
	autoH   bool
	// frame holds the margins the first layout gave the plot, before
	// EqualScale shrank it, for Align.
	frame Margins
	// round is what the plot asks for when it is a round one, for Align.
	round roundPlot

	// Layout: content box (inside the standalone margin) and plot box.
	cl, cr, ct, cb float64
	l, r, t, b     float64

	title      string
	titleSize  float64
	titleY     float64
	legend     []legendItem
	showLegend bool
	yLabel     string
	yLabelY    float64
	xLabel     string
	xLabelY    float64
	xTickY     float64
	direct     []directLabel
	ends       []endLabel  // see planEndLabels
	spread     [][]float64 // of a dumbbell chart, per category and series; see spreadDots

	// Of a horizontal chart (see horizontal.go): whether the row for labels
	// above the plot is there, the placed label of each visible rule, and
	// the hover payload, once built.
	topRow   bool
	ruleText []placedText
	rowTips  *tipsEl
}

// xScale is the chart's x scale, of whichever kind the data needs.
type xScale struct {
	kind xKind
	lin  axisScale // linear or log x, and a chart without x values; nil otherwise
	tim  scale.Time
	band scale.Band
	// ms is the drawn time domain in epoch milliseconds, as data-hp-x
	// writes it (see timeWire); timeX maps through it. tim, over the
	// data's own domain inside it, places and formats the ticks.
	ms    [2]float64
	count int
	// timeFmt formats a time in full, for tooltips and tables.
	timeFmt func(time.Time) string
}

// newPlan plans c: everything Render writes and Table reads.
func newPlan(c *Chart) (*plan, error) {
	p, err := preparePlan(c)
	if err != nil {
		return nil, err
	}
	if p.el != nil {
		p.setFrame()
		return p, nil
	}
	var pre *plan
	if c.EqualScale {
		cp := *p
		pre = &cp
	}
	p.layoutAll()
	p.setFrame()
	if pre != nil {
		frame := p.frame
		p.equalScale(pre)
		p.frame = frame
	}
	p.annotLayout()
	p.snapDots()
	return p, nil
}

// setFrame notes the margins around the plot as the layout first drew them.
func (p *plan) setFrame() { p.frame = Margins{p.t, p.w - p.r, p.h - p.b, p.l} }

// preparePlan is newPlan up to the layout of a chart on axes: the checks,
// the series and their extents. An element chart it plans in full.
func preparePlan(c *Chart) (*plan, error) {
	p := &plan{c: c, xUnit: shorten(c.X.Unit, maxUnit), yUnit: shorten(c.Y.Unit, maxUnit)}
	var err error
	if p.w, err = dimension("Width", c.Width, defaultWidth); err != nil {
		return nil, err
	}
	if p.h, err = dimension("Height", c.Height, defaultHeight); err != nil {
		return nil, err
	}
	if p.margins, err = c.planMargins(p.w); err != nil {
		return nil, err
	}
	switch f := c.FontSize; {
	case f == 0:
		p.f = defaultFontSize
	case f >= minFontSize && f <= maxFontSize:
		p.f = f
	default:
		return nil, fmt.Errorf("hyperplot: FontSize %v is out of range [%d, %d]", f, minFontSize, maxFontSize)
	}
	if err := p.typeSizes(c.TypeSizes); err != nil {
		return nil, err
	}
	switch r := c.BarRadius; {
	case r == 0:
		p.barR = defaultBarRadius
	case r < 0 && !math.IsInf(r, -1):
		p.barR = 0 // SquareCorners
	case r > 0 && r <= maxBarRadius:
		p.barR = r
	default:
		return nil, fmt.Errorf("hyperplot: BarRadius %v is out of range: use 0 for the default, up to %d, or SquareCorners", r, maxBarRadius)
	}
	switch m := c.DirectLabels; m {
	case DirectLabelsAuto, DirectLabelsHide:
	default:
		return nil, fmt.Errorf("hyperplot: unknown DirectLabels %d", m)
	}
	switch o := c.KeyOrder; o {
	case "", "x", "y", "y-desc":
	default:
		return nil, fmt.Errorf("hyperplot: unknown KeyOrder %q: use \"\" or \"x\" (left to right), \"y\" or \"y-desc\"", o)
	}
	switch bw := c.BarWidth; {
	case bw == 0:
		p.barW = defaultBarWidth
	case bw > 0 && bw <= maxSize:
		p.barW = bw
	default:
		return nil, fmt.Errorf("hyperplot: BarWidth %v is out of range (0, %d]", bw, maxSize)
	}
	if p.bubR, err = checkBubble(c.Bubble); err != nil {
		return nil, err
	}
	p.sizeLabel, p.sizeUnit = sizeLabel(c.Bubble.Label), shorten(c.Bubble.Unit, maxUnit)
	if p.css, err = authorClass(c.Class, "hyperplot: "); err != nil {
		return nil, err
	}
	if p.id, err = chartID(c); err != nil {
		return nil, err
	}
	if err := checkDomain("X", c.X); err != nil {
		return nil, err
	}
	if err := checkDomain("Y", c.Y); err != nil {
		return nil, err
	}
	if d := c.X.TimeDomain; !d[0].IsZero() && !d[1].IsZero() && (!timeInRange(d[0]) || !timeInRange(d[1])) {
		return nil, fmt.Errorf("hyperplot: X.TimeDomain [%s, %s] is outside years 1 to 9999 (UTC)",
			d[0].UTC().Format(time.RFC3339Nano), d[1].UTC().Format(time.RFC3339Nano))
	}
	views, err := viewMarks(c.Marks)
	if err != nil {
		return nil, err
	}
	if err := c.checkHorizontal(views); err != nil {
		return nil, err
	}
	if slices.ContainsFunc(views, func(v markView) bool { return v.el != nil }) {
		if err := p.planEl(views); err != nil {
			return nil, err
		}
		return p, nil
	}
	p.turn = c.Horizontal
	if err := p.buildSeries(views); err != nil {
		return nil, err
	}
	if err := p.checkEqualScale(); err != nil {
		return nil, err
	}
	if err := p.checkLog(); err != nil {
		return nil, err
	}
	p.dropNonPositive()
	p.setClip()
	if p.id == "" {
		p.id = defaultID(p.defaultIDKey())
	}
	p.computeEdges()
	for _, s := range p.series {
		s.dotValueText()
	}
	p.extents()
	p.bubMax = p.bubbleMax()
	p.stepX, p.stepY = c.X.sharedStep(), c.Y.sharedStep()
	return p, nil
}

// typeSizes validates Chart.TypeSizes and sets the plan's role sizes:
// each field's own size, or FontSize for a zero field.
func (p *plan) typeSizes(ts TypeSizes) error {
	for _, r := range []struct {
		name string
		v    float64
		dst  *float64
	}{
		{"Tick", ts.Tick, &p.fTick},
		{"AxisLabel", ts.AxisLabel, &p.fAxis},
		{"RuleLabel", ts.RuleLabel, &p.fRule},
		{"DotLabel", ts.DotLabel, &p.fDot},
		{"DirectLabel", ts.DirectLabel, &p.fDirect},
		{"Legend", ts.Legend, &p.fLegend},
	} {
		switch v := r.v; {
		case v == 0:
			*r.dst = p.f
		case v >= minFontSize && v <= maxFontSize: // also rejects NaN
			*r.dst = v
		default:
			return fmt.Errorf("hyperplot: TypeSizes.%s %v is out of range [%d, %d]", r.name, v, minFontSize, maxFontSize)
		}
	}
	return nil
}

func dimension(name string, v, def float64) (float64, error) {
	if v == 0 {
		return def, nil
	}
	if !(v >= minSize && v <= maxSize) { // also rejects NaN
		return 0, fmt.Errorf("hyperplot: %s %v is out of range [%d, %d]", name, v, minSize, maxSize)
	}
	return v, nil
}

// chartID validates and returns ID, or "" when it is empty: the default
// id needs the series (see defaultIDKey).
func chartID(c *Chart) (string, error) {
	if c.ID == "" {
		return "", nil
	}
	for _, r := range c.ID {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			r == '-' || r == '_' || r == ':' || r == '.'
		if !ok {
			return "", fmt.Errorf("hyperplot: ID %q may contain only ASCII letters, digits, '-', '_', ':' and '.'", c.ID)
		}
	}
	return c.ID, nil
}

// defaultIDKey returns the text the default chart id is hashed from: the
// title, description, axis labels and the kind and name of every series.
// These identify a chart on a page but stay the same as its data, size
// or styling change, so live updates of a chart keep its id. Two charts
// that agree on all of them (untitled charts of unnamed series, or one
// chart rendered for two filters) still share an id, which is why
// Chart.ID tells callers to set an ID for those.
//
// The key holds text that users may choose (series names, categories in
// a title), so the id is not the 32-bit FNV-1a of the element keys, which
// can be inverted to give one chart another's id with a chosen name; see
// defaultID.
func (p *plan) defaultIDKey() string {
	c := p.c
	var b strings.Builder
	for _, s := range []string{c.Title, c.Description, c.X.Label, c.Y.Label} {
		b.WriteString(s)
		b.WriteByte(0)
	}
	for _, s := range p.series {
		b.WriteString(s.kind.String())
		b.WriteByte(':')
		b.WriteString(s.name)
		b.WriteByte(0)
	}
	if p.el != nil {
		for _, v := range p.el.marks {
			b.WriteString(v.kind)
			b.WriteByte(':')
			b.WriteString(validText(v.name()))
			b.WriteByte(0)
		}
	}
	return b.String()
}

// defaultID returns the default chart id for key: "hp-" and the first 16
// hex digits (64 bits) of its SHA-256, so that no one can find a name
// that gives their chart the id of another chart on the page, which
// would hand it that chart's accessible name, description and clip path.
// It cannot stop two charts that agree on every input (the same title and
// series names) from sharing an id; Chart.ID says to set one for those.
func defaultID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return "hp-" + hex.EncodeToString(sum[:8])
}

func checkDomain(name string, a Axis) error {
	d := a.Domain
	if a.Log {
		return checkLogDomain(name, a)
	}
	if d[0] != d[1] && !(valid(d[0]) && valid(d[1])) {
		return fmt.Errorf("hyperplot: %s.Domain %v must be finite and within ±1e300", name, d)
	}
	return nil
}

// hash8 returns the 8-hex-digit FNV-1a hash of s, the stable key used in
// element ids.
func hash8(s string) string {
	v := uint32(2166136261) // FNV-1a offset basis
	for i := range len(s) {
		v ^= uint32(s[i])
		v *= 16777619 // FNV prime
	}
	var b [8]byte
	const hex = "0123456789abcdef"
	for i := 7; i >= 0; i-- {
		b[i] = hex[v&0xf]
		v >>= 4
	}
	return string(b[:])
}

// uniqueKey returns hash8(s), rehashing with a counter on collision with
// a key in seen, and records the result in seen. Ids must be unique even
// when names repeat.
func uniqueKey(s string, seen map[string]bool) string {
	k := hash8(s)
	for n := 1; seen[k]; n++ {
		k = hash8(s + "#" + strconv.Itoa(n))
	}
	seen[k] = true
	return k
}

func markDesc(i int, kind string, name string) string {
	if name == "" {
		return fmt.Sprintf("mark %d (%s)", i, kind)
	}
	return fmt.Sprintf("mark %d (%s %q)", i, kind, name)
}

// markView is a mark as the renderer sees it: a data mark's series, an
// x annotation, y span or shape (ann), an element mark (el), or (when all
// three are nil) a RuleY.
type markView struct {
	mark int     // index in Chart.Marks (set by viewMarks)
	kind string  // the mark's type name, as errors and defaultIDKey write it
	s    *series // a data mark's series, with its name and x as the mark has them
	ann  *annot  // a RuleX, SpanX, SpanY or Shape, not yet validated
	el   elMark  // a mark drawn without axes, not yet validated
	rule RuleY
}

// name returns the mark's Name as the caller set it, or "" for an
// annotation.
func (v markView) name() string {
	switch {
	case v.s != nil:
		return v.s.name
	case v.el != nil:
		return v.el.markName()
	}
	return ""
}

// desc names the mark in errors: "mark 0 (Pie "Spend")".
func (v markView) desc() string { return markDesc(v.mark, v.kind, v.name()) }

// markTypes lists every kind of mark once, with how to view it. A pointer
// to a mark is viewed as the mark it points to (see viewAs), so the
// pointer forms need no entries of their own. A new mark is added here,
// and nowhere else in the dispatch from Mark to series.
var markTypes = []func(Mark) (markView, bool){
	viewAs(func(m Line) markView {
		return markView{s: &series{kind: kindLine, name: m.Name, x: m.X, y: m.Y, curve: m.Curve, slot: m.Slot, points: m.Points, css: m.Class, dotRad: m.PointRadius, endRad: m.EndRadius, endLabels: m.EndLabels}}
	}),
	viewAs(func(m Area) markView {
		return markView{s: &series{kind: kindArea, name: m.Name, x: m.X, y: m.Y, curve: m.Curve, slot: m.Slot, base: m.Base, css: m.Class, endRad: m.EndRadius}}
	}),
	viewAs(func(m Bar) markView {
		return markView{s: &series{kind: kindBar, name: m.Name, x: m.X, y: m.Y, slot: m.Slot, css: m.Class, keys: m.Keys}}
	}),
	viewAs(func(m Dot) markView {
		return markView{s: &series{kind: kindDot, name: m.Name, x: m.X, y: m.Y, slot: m.Slot, labels: m.Labels, labelFmt: m.LabelFormat, valueFmt: m.ValueFormat, xFmt: m.XFormat, omitMissing: m.OmitMissing, above: m.Above, size: m.Size, css: m.Class, dotRad: m.Radius, avoidLines: m.LabelsAvoidLines, classes: m.Classes, keys: m.Keys, symName: m.Symbol, symNames: m.Symbols}}
	}),
	viewAs(func(m Waterfall) markView {
		return markView{s: &series{kind: kindWaterfall, name: m.Name, x: m.X, y: m.Y, slot: m.Slot, totals: m.Totals, css: m.Class, keys: m.Keys, headings: m.Headings}}
	}),
	viewAs(func(m Box) markView {
		return markView{s: &series{kind: kindBox, name: m.Name, x: m.X, slot: m.Slot, samples: m.Samples, stats: m.Stats, minMax: m.MinMax, css: m.Class}}
	}),
	viewAs(func(m Candle) markView {
		return markView{s: &series{kind: kindCandle, name: m.Name, x: m.X, y: m.Close, slot: m.Slot, open: m.Open, high: m.High, low: m.Low, css: m.Class}}
	}),
	viewAs(func(m Bullet) markView {
		return markView{s: &series{kind: kindBullet, name: m.Name, x: m.X, y: m.Y, slot: m.Slot, target: m.Target, ranges: m.Ranges, css: m.Class}}
	}),
	viewAs(func(m Dumbbell) markView {
		return markView{s: &series{kind: kindDumbbell, name: m.Name, x: m.X, y: m.Y, slot: m.Slot, css: m.Class, symName: m.Symbol, dotRad: dumbbellRadius}}
	}),
	viewAs(func(m Diverging) markView {
		return markView{s: &series{kind: kindDiverging, name: m.Name, x: m.X, y: m.Y, slot: m.Slot, neutral: m.Neutral, css: m.Class}}
	}),
	viewAs(func(m Cells) markView {
		return markView{s: &series{kind: kindCells, name: m.Name, slot: m.Slot, css: m.Class, cells: &cellGrid{
			x0: m.X0, y0: m.Y0, size: m.Size, cols: m.Cols, vals: m.Values, edges: m.Thresholds,
			format: m.Format, headings: m.Headings, texts: m.Texts,
		}}}
	}),
	viewAs(func(m Bins) markView {
		return markView{s: &series{kind: kindBins, name: m.Name, y: m.Y, slot: m.Slot, css: m.Class, edges: m.Edges}}
	}),
	viewAs(func(m Pie) markView { return markView{kind: "Pie", el: &pie{Pie: m}} }),
	viewAs(func(m Funnel) markView { return markView{kind: "Funnel", el: &funnel{Funnel: m}} }),
	viewAs(func(m Treemap) markView { return markView{kind: "Treemap", el: &treemap{Treemap: m}} }),
	viewAs(func(m Gauge) markView { return markView{kind: "Gauge", el: &gauge{Gauge: m}} }),
	viewAs(func(m Heatmap) markView { return markView{kind: "Heatmap", el: &heatmap{Heatmap: m}} }),
	viewAs(func(m Radar) markView { return markView{kind: "Radar", el: &radar{Radar: m}} }),
	viewAs(func(m Units) markView { return markView{kind: "Units", el: &units{Units: m}} }),
	viewAs(func(m RuleY) markView { return markView{kind: "RuleY", rule: m} }),
	viewAs(func(m RuleX) markView {
		return markView{kind: "RuleX", ann: &annot{kind: annRuleX, x: m.X, labels: m.Labels, css: m.Class}}
	}),
	viewAs(func(m SpanX) markView {
		return markView{kind: "SpanX", ann: &annot{kind: annSpanX, from: m.From, to: m.To, labels: m.Labels, css: m.Class, height: m.Height}}
	}),
	viewAs(func(m SpanY) markView {
		return markView{kind: "SpanY", ann: &annot{kind: annSpanY, yFrom: m.From, yTo: m.To, label: m.Label, css: m.Class}}
	}),
	viewAs(func(m Shape) markView {
		return markView{kind: "Shape", ann: &annot{kind: annShape, figs: m.Figures, fill: m.Fill, over: m.Over, label: m.Label, css: m.Class}}
	}),
}

// viewAs returns the markTypes entry of mark type T: it views a T, or a
// non-nil *T, with view, and reports false for anything else.
func viewAs[T Mark, P interface {
	*T
	Mark
}](view func(T) markView,
) func(Mark) (markView, bool) {
	return func(m Mark) (markView, bool) {
		var v T
		switch m := m.(type) {
		case P:
			if m == nil {
				return markView{}, false
			}
			v = *m
		case T:
			v = m
		default:
			return markView{}, false
		}
		mv := view(v)
		if mv.s != nil {
			mv.kind = mv.s.kind.String()
		}
		return mv, true
	}
}

// markInfo returns the view of m: its kind, and its series (whose name and
// x are the mark's own, not yet validated) or rule. It reports false for
// a nil mark or a nil pointer to one, and for a type with no markTypes
// entry (a caller's struct embedding a mark, or a new mark type nobody
// added there).
func markInfo(m Mark) (markView, bool) {
	for _, view := range markTypes {
		if v, ok := view(m); ok {
			return v, true
		}
	}
	return markView{}, false
}

// isNilMark reports whether m is nil or a nil pointer.
func isNilMark(m Mark) bool {
	if m == nil {
		return true
	}
	v := reflect.ValueOf(m)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

// viewMarks returns the view of every mark of a chart, in order.
func viewMarks(marks []Mark) ([]markView, error) {
	out := make([]markView, len(marks))
	for i, m := range marks {
		v, ok := markInfo(m)
		if !ok {
			if isNilMark(m) {
				return nil, fmt.Errorf("hyperplot: mark %d is nil", i)
			}
			return nil, fmt.Errorf("hyperplot: mark %d has unknown mark type %T", i, m)
		}
		v.mark = i
		out[i] = v
	}
	return out, nil
}

func (p *plan) buildSeries(views []markView) error {
	var firstX int // mark index that set p.xk
	for i, v := range views {
		if a := v.ann; a != nil {
			a.mark = i
			if err := checkAnnot(a); err != nil {
				return err
			}
			p.annots = append(p.annots, a)
			continue
		}
		s := v.s
		if s == nil {
			p.rules = append(p.rules, v.rule)
			continue
		}
		s.mark, s.index, s.turn = i, len(p.series), p.turn
		// Like categories, a name is keyed by the text the client sees
		// (data-hp-series, the JSON, hp-series in a select), so that its
		// id follows the spec's derivation (spec/spec.md §3.6, §4.1).
		s.name = validText(s.name)
		if cats, ok := s.x.(Categories); ok {
			s.x = validCategories(cats)
		}
		if err := p.checkSeries(s); err != nil {
			return err
		}
		if s.x != nil && s.x.Len() > 0 {
			if p.xk == xNone {
				p.xk, firstX = s.x.kind(), i
			} else if k := s.x.kind(); k != p.xk {
				return fmt.Errorf("hyperplot: %s has %s x values but %s has %s; all marks in a chart must use one kind",
					markDesc(i, s.kind.String(), s.name), k, views[firstX].desc(), p.xk)
			}
		}
		if s.size != nil {
			p.sized = true
			s.sizeParts = []string{"", p.sizeLabel}
		}
		p.series = append(p.series, s)
		p.kinds = p.kinds.with(s.kind)
	}
	list, err := p.c.catList()
	if err != nil {
		return err
	}
	if list != nil {
		if err := p.checkCatList(); err != nil {
			return err
		}
		p.xk = xBand
	} else if p.xk == xNone {
		p.xk = p.c.X.shared.kind // the axis of the charts it is aligned with
	}
	if err := p.checkAnnotKinds(); err != nil {
		return err
	}
	if p.turn {
		p.xk = xBand // without categories yet too: their axis is the vertical one
	}
	if err := p.checkSharing(); err != nil {
		return err
	}
	if n := len(p.series); n > maxSeries {
		return fmt.Errorf("%w (the chart has %d)", ErrTooManySeries, n)
	}
	if err := p.assignSlots(); err != nil {
		return err
	}
	seen := make(map[string]bool, len(p.series))
	for _, s := range p.series {
		if s.name == "" {
			s.key = uniqueKey("#"+strconv.Itoa(s.index), seen)
			s.label = "Series " + strconv.Itoa(s.index+1)
		} else {
			s.key = uniqueKey(s.name, seen)
			s.label = s.name
		}
	}
	if p.xk == xBand {
		p.catIdx = make(map[string]int)
		seenCat := make(map[string]bool)
		add := func(cats Categories) {
			for _, c := range cats {
				if _, ok := p.catIdx[c]; !ok {
					p.catIdx[c] = len(p.cats)
					p.cats = append(p.cats, c)
					p.catKey = append(p.catKey, uniqueKey(c, seenCat))
				}
			}
		}
		if list != nil {
			if err := p.useCatList(list); err != nil {
				return err
			}
			add(list)
		}
		for _, s := range p.series {
			cats, _ := s.x.(Categories)
			add(cats) // none but those of a list
		}
		p.tickOptions()
	}
	for _, s := range p.series {
		s.dotLabelText()
	}
	return nil
}

// dotLabelText sets a Dot's drawn label text: its Labels, or with
// Dot.LabelFormat the text that returns (through validText) for each
// label that is not "", called once per such label in point order, so
// that layout and placement never call it again. The Labels themselves
// are never written: tooltips, titles, the table and the description
// keep them.
func (s *series) dotLabelText() {
	if s.kind != kindDot || s.labels == nil {
		return
	}
	if s.labelFmt == nil {
		s.drawn = s.labels
		return
	}
	s.drawn = make([]string, len(s.labels))
	for i, l := range s.labels {
		if l != "" {
			s.drawn[i] = validText(s.labelFmt(i, l))
		}
	}
}

// dotValueText sets a Dot's value text with Dot.ValueFormat: the text it
// returns (through validText) for each plotted point, those whose edges
// (computeEdges) have a value, called once per such point in point order,
// after every check, so that tooltips, titles and the table read the
// cache and never call it again. Points outside the x domain are plotted
// (drawn, clipped, with a title), so they are formatted too.
func (s *series) dotValueText() {
	if s.kind != kindDot || s.valueFmt == nil {
		return
	}
	s.fvals = make([]string, len(s.y))
	for i, y := range s.y {
		if !math.IsNaN(s.hi[i]) {
			s.fvals[i] = dashText(validText(s.valueFmt(i, y)))
		}
	}
}

// dotXText sets a Dot's x text with Dot.XFormat: the text it returns
// (through validText) for each plotted point, given the x text p.xValue
// writes, called once per such point in point order, so that the mode xy
// rows and the titles read the cache. It runs when the chart is rendered,
// after layout (which sets the x formats xValue reads), and never for
// Table, which keeps the x text.
func (p *plan) dotXText(s *series) {
	if s.kind != kindDot || s.xFmt == nil {
		return
	}
	s.fxs = make([]string, len(s.y))
	for i := range s.y {
		if !math.IsNaN(s.hi[i]) {
			s.fxs[i] = validText(s.xFmt(i, p.xValue(s, i)))
		}
	}
}

// pointX returns the x text of point i of s where the point's own reading
// carries it (its mode xy heading and its native title): Dot.XFormat's
// text when it is set, "" included, and otherwise p.xValue's.
func (p *plan) pointX(s *series, i int) string {
	if s.xFmt != nil {
		return s.fxs[i] // plotted points only: rows and titles read no others
	}
	return p.xValue(s, i)
}

// tickOptions calls X.CategoryFormat and X.KeepTick once per category,
// in category order, so that layout, which may run more than once, never
// calls them again. Neither is called with X.Hide set.
func (p *plan) tickOptions() {
	x := p.c.X
	if x.Hide {
		return
	}
	if x.CategoryFormat != nil {
		p.catLabels = make([]string, len(p.cats))
		for i, c := range p.cats {
			p.catLabels[i] = validText(x.CategoryFormat(c))
		}
	}
	if x.KeepTick != nil {
		p.catKeep = make([]bool, len(p.cats))
		for i, c := range p.cats {
			p.catKeep[i] = x.KeepTick(c)
		}
	}
}

func (p *plan) checkSeries(s *series) error {
	desc := func() string { return markDesc(s.mark, s.kind.String(), s.name) }
	if s.curve < CurveLinear || s.curve > CurveStep {
		return fmt.Errorf("hyperplot: %s: unknown Curve %d", desc(), s.curve)
	}
	if s.slot < 0 || s.slot > maxSeries {
		return fmt.Errorf("hyperplot: %s: Slot %d is outside 1–8 (0 picks one)", desc(), s.slot)
	}
	css, err := authorClass(s.css, "hyperplot: "+desc()+": ")
	if err != nil {
		return err
	}
	s.css = css
	// A field the mark does not have is 0 here, so an error names one it
	// has: a Line's dotRad is its PointRadius.
	dotField := "Radius"
	if s.kind == kindLine {
		dotField = "PointRadius"
	}
	if s.dotRad, err = markRadius(s.dotRad, dotField, desc); err != nil {
		return err
	}
	if s.endRad, err = markRadius(s.endRad, "EndRadius", desc); err != nil {
		return err
	}
	n := 0
	if s.x != nil {
		n = s.x.Len()
	}
	switch s.kind {
	case kindBox:
		// A Box has no Y: its values are Samples or Stats.
		if err := s.checkBox(n, desc); err != nil {
			return err
		}
	case kindCandle:
		// A Candle's y is its Close, beside Open, High and Low.
		if err := s.checkCandle(n, desc); err != nil {
			return err
		}
	case kindCells:
		// Cells have a grid, whose cells' centers become x and y.
		if err := p.checkCells(s, desc); err != nil {
			return err
		}
	case kindBins:
		// Bins have edges, whose intervals' centers become x.
		if err := s.checkBins(desc); err != nil {
			return err
		}
	default:
		if s.x == nil && len(s.y) > 0 {
			return fmt.Errorf("hyperplot: %s: X is nil but Y has %d values", desc(), len(s.y))
		}
		if n != len(s.y) {
			return fmt.Errorf("hyperplot: %s: X has %d values but Y has %d", desc(), n, len(s.y))
		}
	}
	if s.base != nil && len(s.base) != len(s.y) {
		return fmt.Errorf("hyperplot: %s: Base has %d values but Y has %d", desc(), len(s.base), len(s.y))
	}
	if s.labels != nil && len(s.labels) != len(s.y) {
		return fmt.Errorf("hyperplot: %s: Labels has %d values but Y has %d", desc(), len(s.labels), len(s.y))
	}
	if s.classes != nil {
		if len(s.classes) != len(s.y) {
			return fmt.Errorf("hyperplot: %s: Classes has %d values but Y has %d", desc(), len(s.classes), len(s.y))
		}
		// A slice of the renderer's own: the mark's is the caller's.
		classes := make([]string, len(s.classes))
		for i, c := range s.classes {
			if classes[i], err = authorClasses(c, "hyperplot: "+desc()+": ", "Classes["+strconv.Itoa(i)+"]"); err != nil {
				return err
			}
		}
		s.classes = classes
	}
	if s.keys != nil && len(s.keys) != len(s.y) {
		return fmt.Errorf("hyperplot: %s: Keys has %d values but Y has %d", desc(), len(s.keys), len(s.y))
	}
	if err := s.checkSymbols(desc); err != nil {
		return err
	}
	if s.headings != nil && len(s.headings) != len(s.y) {
		return fmt.Errorf("hyperplot: %s: Headings has %d values but Y has %d", desc(), len(s.headings), len(s.y))
	}
	if s.size != nil && len(s.size) != n {
		return fmt.Errorf("hyperplot: %s: Size has %d values but X has %d", desc(), len(s.size), n)
	}
	if ts, ok := s.x.(Times); ok {
		for i, t := range ts {
			if !timeInRange(t) {
				return fmt.Errorf("hyperplot: %s: X[%d] %s is outside years 1 to 9999 (UTC)", desc(), i, t.UTC().Format(time.RFC3339Nano))
			}
		}
	}
	if s.totals != nil && len(s.totals) != n {
		return fmt.Errorf("hyperplot: %s: Totals has %d values but X has %d", desc(), len(s.totals), n)
	}
	if s.kind == kindBullet {
		if err := s.checkBullet(n, desc); err != nil {
			return err
		}
	}
	if s.endLabels && s.x != nil && s.x.kind() != xBand {
		// By the column's type, so that a live chart does not fail on its
		// first point.
		return fmt.Errorf("hyperplot: %s: EndLabels needs Categories x values", desc())
	}
	if slices.Contains([]seriesKind{kindBar, kindWaterfall, kindBox, kindBullet, kindDumbbell, kindDiverging}, s.kind) {
		cats, _ := s.x.(Categories)
		if len(cats) == 0 && s.kind == kindBar {
			return fmt.Errorf("hyperplot: %s: X must list at least one category", desc())
		}
		seen := make(map[string]bool, len(cats))
		for _, c := range cats {
			if seen[c] {
				return fmt.Errorf("hyperplot: %s: category %q appears more than once", desc(), c)
			}
			seen[c] = true
		}
	}
	return nil
}

// markRadius resolves a mark's dot radius (Dot.Radius, Line.PointRadius,
// Line.EndRadius or Area.EndRadius, named by field): dotRadius for 0,
// otherwise r itself, which must lie in [minDotRadius, maxDotRadius].
func markRadius(r float64, field string, desc func() string) (float64, error) {
	switch {
	case r == 0:
		return dotRadius, nil
	case r >= minDotRadius && r <= maxDotRadius: // also rejects NaN
		return r, nil
	}
	return 0, fmt.Errorf("hyperplot: %s: %s %v is out of range (%v to %v)", desc(), field, r, minDotRadius, maxDotRadius)
}

// checkSharing checks which marks share a chart (docs/design/new-marks.md
// §3.5): a Waterfall is the only data mark of its chart, so at most one,
// with annotations only, and so is a Bullet; a Box shares a chart only with other Box marks
// and annotations, and so do Dumbbell and Diverging marks, over the same
// categories; a chart holds at most one Candle, with lines and
// annotations only; a chart holds at most one Cells, with dots and
// annotations only (ADR 0008); a Bins shares a chart with other Bins on
// the same edges, lines, areas, dots and annotations. The later of two marks that cannot share is
// named first.
func (p *plan) checkSharing() error {
	first := func(k seriesKind) *series {
		for _, s := range p.series {
			if s.kind == k {
				return s
			}
		}
		return nil
	}
	cannot := func(s, other *series, why string) error {
		a, b := s, other
		if a.mark < b.mark {
			a, b = b, a
		}
		return fmt.Errorf("hyperplot: %s cannot share a chart with %s: %s",
			markDesc(a.mark, a.kind.String(), a.name), markDesc(b.mark, b.kind.String(), b.name), why)
	}
	if wf := first(kindWaterfall); wf != nil {
		for _, s := range p.series {
			if s == wf {
				continue
			}
			if s.kind == kindWaterfall {
				return fmt.Errorf("hyperplot: %s: a chart holds at most one Waterfall; use small multiples",
					markDesc(s.mark, s.kind.String(), s.name))
			}
			return cannot(s, wf, "a Waterfall shares a chart only with annotations")
		}
	}
	if bl := first(kindBullet); bl != nil {
		for _, s := range p.series {
			if s == bl {
				continue
			}
			if s.kind == kindBullet {
				return fmt.Errorf("hyperplot: %s: a chart holds at most one Bullet; use small multiples",
					markDesc(s.mark, s.kind.String(), s.name))
			}
			return cannot(s, bl, "a Bullet shares a chart only with annotations")
		}
	}
	if bx := first(kindBox); bx != nil {
		for _, s := range p.series {
			if s.kind != kindBox {
				return cannot(s, bx, "a Box shares a chart only with other Box marks and annotations")
			}
		}
	}
	if err := p.checkDumbbells(cannot); err != nil {
		return err
	}
	if err := p.checkDivergings(cannot); err != nil {
		return err
	}
	if cd := first(kindCandle); cd != nil {
		for _, s := range p.series {
			switch {
			case s == cd, s.kind == kindLine:
			case s.kind == kindCandle:
				return fmt.Errorf("hyperplot: %s: a chart holds at most one Candle; use small multiples",
					markDesc(s.mark, s.kind.String(), s.name))
			default:
				return cannot(s, cd, "a Candle shares a chart only with lines and annotations")
			}
		}
	}
	if cl := first(kindCells); cl != nil {
		for _, s := range p.series {
			switch {
			case s == cl, s.kind == kindDot:
			case s.kind == kindCells:
				return fmt.Errorf("hyperplot: %s: a chart holds at most one Cells; use small multiples",
					markDesc(s.mark, s.kind.String(), s.name))
			default:
				return cannot(s, cl, "Cells share a chart only with dots and annotations")
			}
		}
	}
	if bn := first(kindBins); bn != nil {
		drawn := p.firstBins()
		for _, s := range p.series {
			switch s.kind {
			case kindBins:
				if s.edges != nil && !sameEdges(s.edges, drawn.edges) {
					return fmt.Errorf("hyperplot: %s: Edges differ from mark %d's; Bins in one chart share their edges",
						markDesc(s.mark, s.kind.String(), s.name), drawn.mark)
				}
			case kindLine, kindArea, kindDot:
			default:
				return cannot(s, bn, "Bins share a chart only with other Bins, lines, areas, dots and annotations")
			}
		}
	}
	return nil
}

// timeInRange reports whether t falls in years 1 to 9999 in UTC: the
// years an RFC 3339 date-time can write, and those the hx parsers and
// Python's datetime read. Row keys and brush values outside them would
// not round-trip (spec/spec.md §1.1).
func timeInRange(t time.Time) bool {
	y := t.UTC().Year()
	return y >= 1 && y <= 9999
}

// validCategories returns cats with every byte that is not valid UTF-8
// replaced by U+FFFD, as the JSON metadata and the markup write it, so
// that categories are told apart (and keyed, spec/spec.md §4.3) by the
// text the client sees. It returns cats itself when all are valid and
// never modifies it.
func validCategories(cats Categories) Categories {
	var out Categories
	for i, c := range cats {
		if utf8.ValidString(c) {
			if out != nil {
				out[i] = c
			}
			continue
		}
		if out == nil {
			out = make(Categories, len(cats))
			copy(out, cats[:i])
		}
		out[i] = validText(c)
	}
	if out == nil {
		return cats
	}
	return out
}

// maxClassName is the longest author class name, in bytes.
const maxClassName = 64

// authorClass returns class (a mark's, a Sparkline's or the Chart's
// Class) normalized: split on ASCII spaces, empty names dropped, and the
// names rejoined with single spaces, in their order. "" means no class. Each name must be
// ASCII letters, digits, '-' and '_', starting with a letter, at most
// maxClassName bytes long, and neither "hp" nor begin "hp-" in any letter
// case (spec/spec.md §3.3, §9.1); the checks run in that order. An error
// starts with prefix, which names the mark ("hyperplot: " alone for the
// Chart's).
func authorClass(class, prefix string) (string, error) {
	return authorClasses(class, prefix, "Class")
}

// authorClasses is authorClass for the classes held in field, which the
// errors name after prefix: "Class", or "Classes[i]" for point i of a
// Dot's Classes.
func authorClasses(class, prefix, field string) (string, error) {
	if class == "" {
		return "", nil
	}
	names := make([]string, 0, 2)
	for _, n := range strings.Split(class, " ") {
		if n == "" {
			continue
		}
		if !className(n) {
			return "", fmt.Errorf("%s%s %q has an invalid name %q: use ASCII letters, digits, '-' and '_', starting with a letter", prefix, field, class, n)
		}
		if len(n) > maxClassName {
			return "", fmt.Errorf("%s%s name %q is longer than %d bytes", prefix, field, n, maxClassName)
		}
		if strings.EqualFold(n, "hp") || len(n) >= 3 && strings.EqualFold(n[:3], "hp-") {
			return "", fmt.Errorf("%s%s name %q is reserved (hp and hp-* are hyperplot's)", prefix, field, n)
		}
		names = append(names, n)
	}
	return strings.Join(names, " "), nil
}

// className reports whether n is an ASCII letter followed by ASCII
// letters, digits, '-' and '_'.
func className(n string) bool {
	for i := range len(n) {
		switch c := n[i]; {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case i > 0 && (c >= '0' && c <= '9' || c == '-' || c == '_'):
		default:
			return false
		}
	}
	return n != ""
}

// validText returns s with every byte that is not valid UTF-8 replaced by
// U+FFFD, as the markup and the JSON write it. It returns s itself when
// it is valid.
func validText(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for _, r := range s { // an invalid byte ranges as RuneError, width 1
		b.WriteRune(r)
	}
	return b.String()
}

// assignSlots validates pinned slots and gives every unpinned series the
// lowest free slot, in mark order, but for the neutral level of Diverging
// marks, which comes last: its slot is not seen, and the levels on either
// side of it, which touch where it is zero, then have neighboring slots.
func (p *plan) assignSlots() error {
	order := slices.Clone(p.series)
	slices.SortStableFunc(order, func(a, b *series) int {
		switch {
		case a.neutral == b.neutral:
			return 0
		case b.neutral:
			return -1
		}
		return 1
	})
	slots := make([]int, len(order))
	for i, s := range order {
		slots[i] = s.slot
		s.pinned = s.slot != 0
	}
	if a, b, ok := fillSlots(slots); !ok {
		o, s := order[a], order[b]
		if o.mark > s.mark {
			o, s = s, o
		}
		return fmt.Errorf("hyperplot: %s and %s are both pinned to Slot %d",
			markDesc(o.mark, o.kind.String(), o.name), markDesc(s.mark, s.kind.String(), s.name), s.slot)
	}
	for i, s := range order {
		s.slot = slots[i]
	}
	return nil
}

// fillSlots gives every 0 in slots, whose other values are pins from 1 to
// maxSeries, the lowest free slot, in order. It reports ok false, and
// changes nothing, when the entries a < b are pinned to one slot. slots
// holds at most maxSeries entries.
func fillSlots(slots []int) (a, b int, ok bool) {
	var owner [maxSeries + 1]int // 1 + the index that has the slot
	for i, s := range slots {
		if s == 0 {
			continue
		}
		if owner[s] != 0 {
			return owner[s] - 1, i, false
		}
		owner[s] = i + 1
	}
	next := 1
	for i, s := range slots {
		if s != 0 {
			continue
		}
		for owner[next] != 0 {
			next++
		}
		slots[i], owner[next] = next, i+1
	}
	return 0, 0, true
}

// xkey identifies an x value, for matching points across series.
type xkey struct {
	f float64 // Floats value
	t int64   // Times: Unix seconds
	n int32   // Times: nanoseconds
	s string  // Categories value
}

// keyOf returns the key of the i-th x value and whether it is plottable.
func keyOf(x Values, i int) (xkey, bool) {
	switch x := x.(type) {
	case Floats:
		v := x[i]
		if !valid(v) {
			return xkey{}, false
		}
		if v == 0 {
			v = 0 // fold -0 into 0
		}
		return xkey{f: v}, true
	case Times:
		return xkey{t: x[i].Unix(), n: int32(x[i].Nanosecond())}, true
	case Categories:
		return xkey{s: x[i]}, true
	}
	return xkey{}, false
}

// computeEdges fills each series' lo and hi edges in data units,
// stacking bars and areas when the chart stacks.
func (p *plan) computeEdges() {
	if p.has(kindDiverging) { // with annotations only
		p.divergingEdges()
		return
	}
	stack := p.c.Stack
	var areaCum map[xkey]float64
	var pos, neg map[string]float64
	var binPos, binNeg []float64 // per interval of the chart's Bins
	if stack {
		areaCum = make(map[xkey]float64)
		pos = make(map[string]float64)
		neg = make(map[string]float64)
	}
	nan := math.NaN()
	for _, s := range p.series {
		switch s.kind {
		case kindWaterfall:
			waterfallEdges(s)
			continue
		case kindBox:
			boxEdges(s)
			continue
		case kindCandle:
			candleEdges(s)
			continue
		case kindCells:
			cellEdges(s)
			continue
		case kindBins:
			binPos, binNeg = binEdges(s, stack, binPos, binNeg)
			continue
		}
		n := len(s.y)
		s.lo = make([]float64, n)
		s.hi = make([]float64, n)
		// A stacked area stacks on the earlier series only. Its own
		// totals are merged after its loop, so a repeated x within the
		// series (a vertical step, a duplicate timestamp) does not stack
		// on the series' own earlier point; the last value at an x wins.
		var own map[xkey]float64
		if stack && s.kind == kindArea {
			own = make(map[xkey]float64)
		}
		for i, y := range s.y {
			k, ok := keyOf(s.x, i)
			lo, hi := nan, nan
			if ok && valid(y) {
				switch s.kind {
				case kindLine, kindDumbbell:
					hi = y
				case kindDot:
					// A bubble with a missing or negative size is not
					// plotted, as a point with a missing y is not. Size
					// has one value per point (checkSeries).
					if !s.missingSize(i) {
						hi = y
					}
				case kindArea:
					switch {
					case stack:
						lo = areaCum[k]
						hi = lo + y
						if valid(hi) {
							own[k] = hi
						}
					case s.base != nil:
						if valid(s.base[i]) {
							lo, hi = s.base[i], y
						}
					default:
						lo, hi = 0, y
					}
				case kindBullet:
					lo, hi = 0, y
				case kindBar:
					switch {
					case stack && y >= 0:
						lo = pos[k.s]
						hi = lo + y
						if valid(hi) {
							pos[k.s] = hi
						}
					case stack:
						lo = neg[k.s]
						hi = lo + y
						if valid(hi) {
							neg[k.s] = hi
						}
					default:
						lo, hi = 0, y
					}
				}
			}
			if !valid(hi) || (s.kind == kindArea || s.kind == kindBar) && !valid(lo) {
				lo, hi = nan, nan
			}
			s.lo[i], s.hi[i] = lo, hi
		}
		maps.Copy(areaCum, own) // order-independent: the keys are distinct
	}
	// Round the data end of every bar, except inner stacked segments: only
	// the outermost segment in each direction keeps its rounded end.
	donePos := make(map[string]bool)
	doneNeg := make(map[string]bool)
	for si := len(p.series) - 1; si >= 0; si-- {
		s := p.series[si]
		if s.kind != kindBar {
			continue
		}
		s.round = make([]bool, len(s.y))
		// Checked: a Bar's x is Categories, and it stacks and rounds by
		// category. Bars on a time or numeric x are Bins, a kind of their
		// own, with square ends.
		cats, ok := s.x.(Categories)
		if !ok {
			continue
		}
		for i, c := range cats {
			if math.IsNaN(s.hi[i]) {
				continue
			}
			if !stack {
				s.round[i] = true
				continue
			}
			switch v := s.y[i]; {
			case v > 0 && !donePos[c]:
				s.round[i], donePos[c] = true, true
			case v < 0 && !doneNeg[c]:
				s.round[i], doneNeg[c] = true, true
			}
		}
	}
}

// waterfallEdges fills a Waterfall's edges and running totals. A change
// step spans from the total before it to the total after it; a total
// step spans from zero to the running total, after adding a valid Y (an
// opening balance). A step with a missing change, or whose total would
// pass ±1e300, is skipped: its edges and total are NaN and the running
// total carries over. Chart.Stack does not apply. When every Y is
// missing, nothing is drawn, totals included: a subtotal of no data is
// not data, so the chart says "No data" (plan §5.1).
func waterfallEdges(s *series) {
	n := len(s.y)
	s.lo, s.hi, s.total = make([]float64, n), make([]float64, n), make([]float64, n)
	nan := math.NaN()
	hasY := slices.ContainsFunc(s.y, valid)
	run := 0.0
	for i, y := range s.y {
		if !hasY {
			s.lo[i], s.hi[i], s.total[i] = nan, nan, nan
			continue
		}
		s.lo[i], s.hi[i], s.total[i] = nan, nan, nan
		isTotal := i < len(s.totals) && s.totals[i]
		next := run
		if valid(y) {
			next = run + y
		} else if !isTotal {
			continue
		}
		if !valid(next) {
			continue
		}
		prev := run
		run = next
		s.total[i] = run
		if isTotal {
			s.lo[i], s.hi[i] = 0, run
		} else {
			s.lo[i], s.hi[i] = prev, run
		}
	}
}

// extents computes the raw x and y data extents.
func (p *plan) extents() {
	p.xMin, p.xMax = math.Inf(1), math.Inf(-1)
	p.yLo, p.yHi = math.Inf(1), math.Inf(-1)
	for _, s := range p.series {
		if s.kind == kindCells {
			p.cellExtents(s)
			continue
		}
		if s.edges != nil {
			p.binExtents(s)
		}
		if s.kind == kindBullet {
			p.bulletExtents(s)
		}
		for i := range s.y {
			switch x := s.x.(type) {
			case Floats:
				if valid(x[i]) {
					p.xMin, p.xMax = math.Min(p.xMin, x[i]), math.Max(p.xMax, x[i])
					p.hasX = true
				}
			case Times:
				t := x[i]
				if !p.hasX || t.Before(p.tMin) {
					p.tMin = t
				}
				if !p.hasX || t.After(p.tMax) {
					p.tMax = t
				}
				p.hasX = true
			}
			if v := s.hi[i]; !math.IsNaN(v) {
				p.yLo, p.yHi = math.Min(p.yLo, v), math.Max(p.yHi, v)
			}
			if v := s.lo[i]; !math.IsNaN(v) {
				p.yLo, p.yHi = math.Min(p.yLo, v), math.Max(p.yHi, v)
			}
		}
	}
	for _, r := range p.rules {
		if valid(r.Y) {
			p.yLo, p.yHi = math.Min(p.yLo, r.Y), math.Max(p.yHi, r.Y)
		}
	}
	p.annotExtents()
	p.zeroX = p.c.X.Zero
	p.zeroY = p.c.Y.Zero || p.has(kindBar, kindArea, kindWaterfall, kindBins, kindBullet)
	p.centered = p.has(kindDiverging)
	p.wholeX = p.firstBins() != nil
	p.xPad, p.tPad = p.candlePad()
}

// yDomain returns the Y domain before Nice, and whether it is drawn as
// it is: a fixed Domain, or the domain the bubbles fit in (fitY, see
// layoutAll).
func (p *plan) yDomain() (lo, hi float64, fixed bool) {
	if d := p.c.Y.Domain; d[0] != d[1] {
		return math.Min(d[0], d[1]), math.Max(d[0], d[1]), true
	}
	if d := p.fitY; d[0] != d[1] {
		return d[0], d[1], true
	}
	lo, hi = p.yLo, p.yHi
	if p.c.Y.Log {
		lo, hi = logDomain(lo, hi)
		return lo, hi, false
	}
	if p.centered {
		lo, hi = divergingDomain(lo, hi)
		return lo, hi, false
	}
	if lo > hi { // no data
		lo, hi = 0, 1
	}
	if p.zeroY {
		lo, hi = math.Min(lo, 0), math.Max(hi, 0)
		if lo == 0 && hi == 0 {
			// All zeros: keep the baseline at the bottom.
			return 0, 1, false
		}
	}
	lo, hi = padDegenerate(lo, hi)
	return lo, hi, false
}

// xDomain returns the numeric X domain before Nice, and whether it is
// drawn as it is: a fixed Domain, the domain the bubbles fit in (fitX,
// see layoutAll), or that of a Bins, whose bars meet the plot's edges.
func (p *plan) xDomain() (lo, hi float64, fixed bool) {
	if d := p.c.X.Domain; d[0] != d[1] {
		return math.Min(d[0], d[1]), math.Max(d[0], d[1]), true
	}
	if d := p.fitX; d[0] != d[1] {
		return d[0], d[1], true
	}
	lo, hi = p.xMin, p.xMax
	if p.c.X.Log {
		lo, hi = logDomain(lo, hi)
		return lo, hi, false
	}
	if lo > hi {
		lo, hi = 0, 1
	}
	if p.zeroX {
		lo, hi = math.Min(lo, 0), math.Max(hi, 0)
	}
	lo, hi = padDegenerate(lo, hi)
	return lo, hi, p.wholeX
}

// padDegenerate widens an empty interval around its single value, so
// that a flat series is drawn mid-plot rather than on an edge.
// Spans narrower than 1e-12 of the values' magnitude (or than 1e-290
// absolutely) count as flat: they are float noise, and tick arithmetic on
// them underflows.
func padDegenerate(lo, hi float64) (float64, float64) {
	if span := hi - lo; span > 1e-290 && span > 1e-12*math.Max(math.Abs(lo), math.Abs(hi)) {
		return lo, hi
	}
	if pad := math.Abs(lo) * 0.1; pad > 0 && lo-pad != lo {
		return lo - pad, hi + pad
	}
	return lo - 1, hi + 1
}

// timeDomain returns the time X domain.
func (p *plan) timeDomain() (time.Time, time.Time) {
	if d := p.c.X.TimeDomain; !d[0].IsZero() && !d[1].IsZero() {
		if d[1].Before(d[0]) {
			return d[1], d[0]
		}
		return d[0], d[1]
	}
	if !p.hasX {
		t := time.Unix(0, 0)
		return t, t.Add(time.Hour)
	}
	// tPad (a Candle's) and padT (bubbles', see layoutAll) never both
	// apply: a Candle shares a chart with lines only.
	return p.padT.before(p.tPad.before(p.tMin)), p.padT.after(p.tPad.after(p.tMax))
}
