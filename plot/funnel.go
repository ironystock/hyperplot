package plot

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/internal/textwidth"
)

// funnelRadius is the corner radius of a Funnel's bars, and funnelGap the
// space between its plot and the value labels.
const funnelRadius, funnelGap = 2, 8

// funnelParts are the part labels of a stage's value.
var funnelParts = []string{"", "Conversion", "Overall"}

// Funnel draws the stages of a process, such as the steps of a signup, as
// centered horizontal bars from top to bottom, each as wide as its value,
// with the share of each stage that reached the next. They are bars and not
// trapezoids, so that width alone carries the value.
//
// Beside each bar stand its value and its conversion, the value divided by
// that of the last drawn stage before it ("1,200 · 40%"). Tooltips, the
// table and the native titles add the overall conversion, from the first
// drawn stage. Conversions have three significant digits, and pass 100%
// where a stage has more than the one before.
//
// A Funnel is drawn alone: any other mark or annotation in its chart is an
// error. It is always horizontal, whatever [Chart.Horizontal] says, and
// without a Chart.Height its height follows from the number of stages. Keep
// to at most 12 stages, in the order of the process. Values never make
// Render fail: NaN, ±Inf, values beyond ±1e300 and negative values are
// missing, drawn as nothing and read as "no data".
//
// A Funnel has a category axis and no value axis: it takes Label (the
// heading of the table's first column, "Stage" by default), Hide,
// CategoryFormat, KeepTick and WrapLabels of Chart.X, and Format, Unit and
// Label (which names the values when Name is empty) of Chart.Y. Stack,
// BarRadius, KeyOrder, DirectLabels, EqualScale, Bubble and the axes' other
// fields have no effect, except that Y.Log is an error: a log axis has no
// zero to draw a width from. An axis that is wrong in itself, such as one
// with Log and Zero, is still an error. Its labels use TypeSizes.Tick for
// the stages and DotLabel for the values.
type Funnel struct {
	// Name is what the values count, such as "Signups". It names the
	// values in tooltips and the table, and the funnel in the description.
	Name string
	// X holds the stages in order, each at most once.
	X Categories
	// Y holds one value per stage. NaN and values below 0 are missing.
	Y []float64
	// Slot pins the bars to a categorical color; see [Line].
	Slot int
	// Class adds CSS classes to the series; see [Line].
	Class string
}

func (Funnel) isMark() {}

// funnel is a Funnel as an elMark. Its rows are the stages, whose targets
// are the bands of a horizontal chart (see horizontal.go), and its one
// group draws the bars over them.
type funnel struct {
	Funnel
	max    float64  // the largest value
	bars   []string // per stage, its bar's path, "" for none (set by layout)
	values []string // per stage, its value label, "" for none
	labels []tickLabel
}

func (m *funnel) markName() string { return m.Name }

func (m *funnel) build(p *plan, marks []markView) (*elChart, error) {
	if len(marks) > 1 {
		// Name the Funnel and the first other mark, the later one first.
		i := slices.IndexFunc(marks, func(v markView) bool { return v.el == elMark(m) })
		a, b := marks[max(i, 1)], marks[0]
		return nil, fmt.Errorf("hyperplot: %s cannot share a chart with %s: a Funnel is drawn alone", a.desc(), b.desc())
	}
	pre := "hyperplot: " + marks[0].desc() + ": "
	css, err := authorClass(m.Class, pre)
	if err != nil {
		return nil, err
	}
	if m.Slot < 0 || m.Slot > maxSeries {
		return nil, fmt.Errorf("%sSlot %d is outside 1–8 (0 picks one)", pre, m.Slot)
	}
	if len(m.X) != len(m.Y) {
		return nil, fmt.Errorf("%sX has %d values but Y has %d", pre, len(m.X), len(m.Y))
	}
	x := validCategories(m.X)
	seen := make(map[string]bool, len(x))
	for _, c := range x {
		if seen[c] {
			return nil, fmt.Errorf("%scategory %q appears more than once", pre, c)
		}
		seen[c] = true
	}
	if p.c.Y.Log {
		return nil, fmt.Errorf("%sa Funnel needs a linear Y axis; a log axis has no zero", pre)
	}
	list, err := p.c.catList()
	if err != nil {
		return nil, err
	}
	if list != nil {
		at := make(map[string]int, len(list))
		for i, c := range list {
			at[c] = i
		}
		if err := inOrder(x, at); err != nil {
			return nil, fmt.Errorf("%s%w", pre, err)
		}
		y := slices.Repeat([]float64{math.NaN()}, len(list))
		for i, c := range x {
			y[at[c]] = m.Y[i]
		}
		x, m.Y = list, y
	}
	p.cats = x
	p.tickOptions()

	name := validText(m.Name)
	g := elGroup{name: name, id: name, slot: max(m.Slot, 1), class: css}
	if name == "" { // as an unnamed series (spec/spec.md §4.1)
		g.name, g.id = "Series 1", "#0"
		name = validText(p.c.Y.Label)
	}
	e := &elChart{rowHead: []string{"Stage"}, cols: []headCol{{label: "Value", parts: funnelParts}}}
	if l := p.c.X.Label; l != "" {
		e.rowHead[0] = l
	}
	if name != "" {
		e.cols[0].label = name
	}
	g.draw = func(w *svg.Writer) { m.draw(p, e, w) }
	e.groups = []elGroup{g}
	e.axes = func(w *svg.Writer) {
		// No values run along the bottom: each stands beside its bar.
		w.Open("g", svg.A("class", "hp-axis hp-axis-x"), svg.A("aria-hidden", "true"))
		w.Close("g")
		p.writeRowAxis(w)
	}

	first, prev, last := -1, -1, -1 // drawn stages
	m.values = make([]string, len(x))
	for i, c := range x {
		v := elValue{slot: g.slot, name: name, parts: []string{"", "", ""}}
		if y := m.Y[i]; validSize(y) {
			m.max = math.Max(m.max, y)
			v.parts[0] = p.sizeText(y)
			m.values[i] = p.yNumber(y)
			if first < 0 {
				first = i
			} else {
				v.parts[1], v.parts[2] = conversion(y, m.Y[prev]), conversion(y, m.Y[first])
				if m.values[i] == "" { // Y.Format writes no value
					m.values[i] = v.parts[1]
				} else if v.parts[1] != "" {
					m.values[i] += " · " + v.parts[1]
				}
			}
			prev, last = i, i
		}
		e.rows = append(e.rows, elRow{t: c, k: c, values: []elValue{v}, group: -1, class: "hp-hit", paint: bandPaint})
	}
	e.empty = !(m.max > 0)
	e.autoHeight = plotPadTop + float64(float64(max(len(x), 1))*math.Max(math.Max(p.barW+rowPad, minRow), math.Max(p.rowTextHeight(), p.fDot+rowTextPad)))
	e.desc = m.describe(e, name, first, last)
	return e, nil
}

// conversion returns v as a percentage of from with three significant
// digits ("40%", "2.58%"), or "" when from is 0 or the percentage is no
// number that can be written.
func conversion(v, from float64) string {
	pct := v / from * 100
	if !(from > 0) || !valid(pct) {
		return ""
	}
	if pct > 0 {
		if e := 2 - int(math.Floor(math.Log10(pct))); e >= 0 && e <= 300 {
			p := math.Pow10(e)
			pct = math.Round(pct*p) / p
		} else if e < 0 {
			p := math.Pow10(-e)
			pct = float64(math.Round(pct/p) * p)
		}
	}
	return formatValue(pct) + "%"
}

// describe returns the chart's description: the number of stages, the first
// and the last with a value and how much of the first reached the last, and
// the number of stages without data.
func (m *funnel) describe(e *elChart, name string, first, last int) string {
	var b strings.Builder
	b.WriteString("Funnel")
	if name != "" {
		b.WriteString(" of " + name)
	}
	n := len(e.rows)
	if n > 0 {
		b.WriteString(" over " + plural(int64(n), "stage"))
	}
	if e.empty {
		b.WriteString(". No data.")
		return b.String()
	}
	stage := func(i int) string {
		s := e.rows[i].t
		if v := e.rows[i].values[0].parts[0]; v != "" {
			s += " (" + v + ")"
		}
		return s
	}
	if first == last {
		b.WriteString(", " + stage(first))
	} else {
		b.WriteString(", from " + stage(first) + " to " + stage(last))
		if c := conversion(m.Y[last], m.Y[first]); c != "" {
			b.WriteString(": " + c + " of the first stage")
		}
	}
	b.WriteString(".")
	bad := 0
	for _, y := range m.Y {
		if !validSize(y) {
			bad++
		}
	}
	if bad > 0 {
		b.WriteString(" " + plural(int64(bad), "stage") + " with no data.")
	}
	return b.String()
}

// layout places the stages' names left of the plot, as those of any
// horizontal chart, and their values in a margin right of it that is as
// wide as the widest, so that no value is ever cut or in the way of a bar.
// A chart too narrow for them, whose values would take half of it, draws
// none, and a row whose name is left out for want of height draws no value
// either: it would seem to belong to the name above or below.
func (m *funnel) layout(p *plan, e *elChart, top float64) {
	p.t = top + plotPadTop
	p.b = math.Max(p.cb, p.t+1)
	p.l, p.r = p.cl, p.cr
	p.holdBox()
	p.l = p.cl + p.layoutRows()
	f := p.fDot
	widest := 0.0
	for _, v := range m.values {
		widest = math.Max(widest, textwidth.Width(v, f))
	}
	right := widest + funnelGap
	if right > (p.cr-p.cl)/2 {
		right, m.values = 0, nil
	}
	p.r = math.Max(p.cr-right, p.l+1)
	p.holdBox()

	unnamed := map[int]bool{} // the rows whose name was thinned
	for i, c := range p.cats {
		if p.catLabels != nil {
			c = p.catLabels[i]
		}
		if c != "" && !p.c.X.Hide {
			unnamed[i] = true
		}
	}
	for _, t := range p.xTicks {
		delete(unnamed, t.i)
	}

	offset, thick := p.groupGeometry(0, 1)
	mid := (p.l + p.r) / 2
	m.bars = make([]string, len(e.rows))
	for i := range e.rows {
		r := &e.rows[i]
		r.d, r.y = p.rowBand(i), p.bandCenter(i)
		r.x = mid
		if i < len(m.values) && m.values[i] != "" && !unnamed[i] {
			m.labels = append(m.labels, tickLabel{v: r.y, text: m.values[i], w: f, anchor: "middle"})
		}
		if y := m.Y[i]; validSize(y) && m.max > 0 {
			half := float64(y/m.max*(p.r-p.l)) / 2
			r.x = mid + half
			m.bars[i] = roundedBar(mid-half, p.x.band.MapIndex(i)+offset, mid+half, thick, funnelRadius)
		}
	}
	m.labels = thin(m.labels, rowLabelGap)
}

// roundedBar returns a bar from x0 to x1 below y, all of whose corners have
// the radius r, by the same commands for every bar.
func roundedBar(x0, y, x1, height, r float64) string {
	r = math.Max(0, math.Min(r, math.Min(height/2, (x1-x0)/2)))
	b := y + height
	return new(svg.Path).M(x0+r, y).H(x1-r).A(r, r, 0, false, true, x1, y+r).V(b-r).A(r, r, 0, false, true, x1-r, b).
		H(x0+r).A(r, r, 0, false, true, x0, b-r).V(y+r).A(r, r, 0, false, true, x0+r, y).Z().String()
}

// draw writes the bars, which lie over their stages' targets and are none
// themselves.
func (m *funnel) draw(p *plan, e *elChart, w *svg.Writer) {
	for i, d := range m.bars {
		if d == "" {
			continue
		}
		w.Open("path", svg.A("id", p.id+"-b-"+e.groups[0].key+"-"+e.rows[i].key), svg.A("class", "hp-bar hp-funnel"),
			svg.A("d", d), svg.A("fill", "currentColor"))
		row := e.row(i)
		w.Elem("title", tipName(e.groups[0].name)+" · "+row.t+": "+row.v[0].value)
		w.Close("path")
	}
}

func (m *funnel) decorate(p *plan, e *elChart, _, labels *svg.Writer) {
	if e.empty {
		return
	}
	extra := append([]svg.Attr{svg.A("dy", "0.32em")}, fontSize(p.fDot, p.f)...)
	for _, l := range m.labels {
		labels.Elem("text", l.text, mutedText("hp-label", p.r+funnelGap, l.v, extra...)...)
	}
}
