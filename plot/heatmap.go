package plot

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/internal/textwidth"
	"github.com/ironystock/hyperplot/scale"
)

// cellPad is the least room, in px, on each side of a value printed in a
// cell (Heatmap.ShowValues): enough for three digits in each of 24 columns
// at the default width.
const cellPad = 1.5

// Heatmap draws a grid of cells over two sets of categories, one column per
// distinct X and one row per distinct Rows value, each cell colored by its
// value in steps of the sequential ramp: load by weekday and hour, say, or
// errors by service and region. For cells over two numeric axes use
// [Cells]; to compare single values exactly, use bars.
//
// The data are one entry per cell, in any order: entry i is the cell in
// column X[i] and row Rows[i], of value Y[i]. Columns and rows stand in the
// order in which they first appear.
//
//	plot.Chart{
//		Marks: []plot.Mark{
//			plot.Heatmap{Name: "Latency", X: hours, Rows: days, Y: p95},
//		},
//		Y: plot.Axis{Unit: " ms"},
//	}
//
// Colors are stepped, never continuous. Thresholds splits the values into
// steps as [Cells.Thresholds] does, and the legend gives the range of each.
// Without it there are five steps of equal, round width over the values
// (see [NiceThresholds]), or over Y.Domain when that is set. The first
// changes with the data, and with it the color of values that have not
// changed: give a live chart Thresholds or a Y.Domain.
//
// No value is told by color alone: the tooltip, the table and the native
// title of a cell give its value, and ShowValues prints the values in the
// cells.
// A cell that is missing from the data, or whose value is (NaN, ±Inf or
// beyond ±1e300), is drawn hollow with a slash, which no step looks like,
// and reads as "no data".
//
// The keyboard steps through the cells in all four directions, and
// [Chart.Table] writes a table of the same rows and columns. A click selects
// a cell by both: hp-x is its column and hp-y its row (see
// [github.com/ironystock/hyperplot/hx.Selection]).
//
// A Heatmap is drawn alone: any other mark or annotation is an error, as
// are a column or row without a name, a cell given twice and a grid of more
// than 2,000 cells. A chart without a Height gives each row at least 24 px,
// the least size of a target for a pointer; columns share the chart's width,
// and get as narrow as their number makes them.
//
// X formats and labels the columns: Label, Hide, CategoryFormat, KeepTick
// and WrapLabels (which wraps long row names too) apply. Of Y, Format and
// Unit write the values, Label names them when Name is empty, and Domain is
// used as said above; the rest is ignored, Log included, as are Stack,
// BarWidth, BarRadius, KeyOrder, DirectLabels, EqualScale and Bubble. An
// axis that is wrong in itself, such as one with Log and Zero, is still an
// error.
type Heatmap struct {
	// Name says what the values measure, in tooltips, the legend and the
	// description.
	Name string
	// X and Rows hold the column and the row of each value.
	X    Categories
	Rows Categories
	// Y holds the values, in any unit. NaN is missing.
	Y []float64
	// Thresholds optionally holds the 1 to 6 edges between the steps,
	// finite and strictly ascending: a value v is in step i when
	// Thresholds[i-2] ≤ v < Thresholds[i-1].
	Thresholds []float64
	// ShowValues prints each value (Y.Format, without Y.Unit) in its cell
	// when every one fits; a chart too narrow for one of them prints none,
	// so that no cell looks as if it had no value.
	ShowValues bool
}

func (Heatmap) isMark() {}

// heatmap is a Heatmap as an elMark. Its rows are the cells, in row-major
// order.
type heatmap struct {
	Heatmap
	cols, rows []string
	vals       []float64 // per cell, NaN for a missing one
	ramp       cellGrid  // the steps alone: edges, step and class
	rowTicks   []tickLabel
}

func (m *heatmap) markName() string { return m.Name }

func (m *heatmap) build(p *plan, marks []markView) (*elChart, error) {
	if len(marks) > 1 {
		// Name the Heatmap and the first other mark, the later one first.
		i := slices.IndexFunc(marks, func(v markView) bool { return v.el == elMark(m) })
		a, b := marks[max(i, 1)], marks[0]
		return nil, fmt.Errorf("hyperplot: %s cannot share a chart with %s: a Heatmap is drawn alone", a.desc(), b.desc())
	}
	fail := func(format string, args ...any) error {
		return fmt.Errorf("hyperplot: %s: "+format, append([]any{marks[0].desc()}, args...)...)
	}
	n := len(m.Y)
	if len(m.X) != n {
		return nil, fail("X has %d values but Y has %d", len(m.X), n)
	}
	if len(m.Rows) != n {
		return nil, fail("Rows has %d values but Y has %d", len(m.Rows), n)
	}
	if len(m.Thresholds) > 6 {
		return nil, fail("Thresholds has %d edges; give 1 to 6", len(m.Thresholds))
	}
	for i, t := range m.Thresholds {
		if !valid(t) || i > 0 && !(t > m.Thresholds[i-1]) {
			return nil, fail("Thresholds %v must be finite and strictly ascending", m.Thresholds)
		}
	}

	x, rows := validCategories(m.X), validCategories(m.Rows)
	var colAt, rowAt map[string]int
	m.cols, colAt = distinct(x)
	m.rows, rowAt = distinct(rows)
	list, err := p.c.catList()
	if err != nil {
		return nil, err
	}
	if _, ok := colAt[""]; ok {
		return nil, fail("X[%d] is empty; each column needs a name", slices.Index(x, ""))
	}
	if _, ok := rowAt[""]; ok {
		return nil, fail("Rows[%d] is empty; each row needs a name", slices.Index(rows, ""))
	}
	if list != nil && len(m.rows) > 0 { // without a row there is no cell
		if m.cols, colAt = distinct(list); slices.Contains(list, "") {
			return nil, fail("X.Categories holds an empty name; each column needs one")
		}
	}
	nc := len(m.cols)
	if cells := nc * len(m.rows); cells > maxCells {
		return nil, fail("%d rows by %d columns are %d cells, more than %d", len(m.rows), nc, cells, maxCells)
	}
	m.vals = make([]float64, nc*len(m.rows))
	given := make([]bool, len(m.vals))
	for i := range m.vals {
		m.vals[i] = math.NaN()
	}
	for i, y := range m.Y {
		col, ok := colAt[x[i]]
		if !ok {
			continue // not in X.Categories
		}
		c := rowAt[rows[i]]*nc + col
		if given[c] {
			return nil, fail("the cell in row %q and column %q appears more than once", rows[i], x[i])
		}
		given[c] = true
		if valid(y) {
			m.vals[c] = y
		}
	}
	m.ramp.edges = m.edges(p.c.Y.Domain)
	p.xk, p.cats = xBand, m.cols
	p.tickOptions()

	name := validText(m.Name)
	g := elGroup{name: name, id: name, slot: 1}
	if name == "" { // as an unnamed series (spec/spec.md §4.1)
		g.name, g.id = "Series 1", "#0"
		name = validText(p.c.Y.Label)
	}
	e := &elChart{
		groups:  []elGroup{g},
		rowHead: []string{"Row"},
		cols:    []headCol{{label: "Value"}},
		grid:    nc,
		rows:    make([]elRow, len(m.vals)),
	}
	if name != "" {
		e.cols[0].label = name
	}
	hollow := []svg.Attr{svg.A("fill", "none"), svg.A("stroke", "currentColor"), svg.A("pointer-events", "all")}
	// Cells that all lack data are drawn as such, without a message over
	// them.
	e.empty = len(m.vals) == 0
	for i, v := range m.vals {
		col, row := m.cols[i%nc], m.rows[i/nc]
		r := &e.rows[i]
		*r = elRow{t: row + ", " + col, k: col, ky: row, class: "hp-cell hp-nodata", paint: hollow, over: true}
		text := missing
		if valid(v) {
			q := m.ramp.class(v)
			r.class, r.over = "hp-cell hp-q"+strconv.Itoa(int(q)), false
			r.paint = []svg.Attr{svg.A("fill", "currentColor"), svg.A("fill-opacity", rampOpacity[q])}
			if s := p.yNumber(v); s != missing {
				text = s + p.yUnit
			}
		}
		r.values = []elValue{{name: name, parts: []string{text}}}
	}
	e.keys = m.legend(p, e, name)
	e.keysOnly = len(e.keys) > 0
	e.below = m.axisHeight(p)
	e.autoHeight = plotPadTop + e.below +
		float64(float64(max(len(m.rows), 1))*math.Max(math.Max(minRow, p.rowTextHeight()), p.fDot+rowTextPad))
	e.desc = m.describe(p, name)
	e.axes = func(w *svg.Writer) {
		p.writeXAxis(w)
		p.writeRowLabels(w, m.rowTicks)
	}
	return e, nil
}

// distinct returns the distinct strings of s in the order in which they
// first appear, and the index of each.
func distinct(s []string) ([]string, map[string]int) {
	at := make(map[string]int)
	var out []string
	for _, v := range s {
		if _, ok := at[v]; !ok {
			at[v] = len(out)
			out = append(out, v)
		}
	}
	return out, at
}

// edges returns the thresholds between the steps: the caller's, or those of
// five steps over domain or, when that is not set, over the values. nil
// means that there is no value to color.
func (m *heatmap) edges(domain [2]float64) []float64 {
	if len(m.Thresholds) > 0 {
		return m.Thresholds
	}
	vs := m.vals
	if domain[0] != domain[1] {
		vs = domain[:]
	}
	if es := NiceThresholds(vs, 5); es != nil {
		return es
	}
	// No value, or values too large, for how close they are, to split five
	// ways: the largest in a step of its own.
	hi := math.Inf(-1)
	for _, v := range vs {
		if valid(v) {
			hi = math.Max(hi, v)
		}
	}
	if math.IsInf(hi, -1) {
		return nil
	}
	return []float64{hi}
}

// legend returns the legend's items: what the values measure, a key for
// each step with its range, and one for a cell without data when there is
// one.
func (m *heatmap) legend(p *plan, e *elChart, name string) []legendEntry {
	var es []legendEntry
	if name != "" {
		es = append(es, legendEntry{label: name, key: keyNone})
	}
	if m.ramp.edges != nil {
		es = append(es, rampLegend(m.ramp.edges, p.yNumber, p.yUnit)...)
	}
	if slices.ContainsFunc(e.rows, func(r elRow) bool { return r.over }) {
		es = append(es, legendEntry{class: "hp-nodata", label: "No data", key: keyNoData})
	}
	return es
}

// describe returns the chart's description: the grid, the range of the
// values and the number of steps, the highest cells, and the number of cells
// without data.
func (m *heatmap) describe(p *plan, name string) string {
	var b strings.Builder
	b.WriteString("Heatmap")
	if name != "" {
		b.WriteString(" of " + name)
	}
	side := func(names []string, one string) string {
		s := plural(int64(len(names)), one)
		if len(names) == 1 {
			return s + " (" + names[0] + ")"
		}
		return s + " (" + names[0] + " to " + names[len(names)-1] + ")"
	}
	if len(m.vals) > 0 {
		b.WriteString(": " + side(m.rows, "row") + " by " + side(m.cols, "column"))
	}
	b.WriteString(".")
	var in []int
	for i, v := range m.vals {
		if valid(v) {
			in = append(in, i)
		}
	}
	if len(in) == 0 {
		b.WriteString(" No data.")
		return b.String()
	}
	slices.SortStableFunc(in, func(a, c int) int { return cmp.Compare(m.vals[c], m.vals[a]) })
	hi, lo := p.yValue(m.vals[in[0]]), p.yValue(m.vals[in[len(in)-1]])
	b.WriteString(" Values " + lo + " to " + hi + " in " + strconv.Itoa(len(m.ramp.edges)+1) + " steps. Highest: ")
	for k, i := range in[:min(len(in), maxCellsNamed)] {
		if k > 0 {
			b.WriteString("; ")
		}
		b.WriteString(p.yValue(m.vals[i]) + " at " + m.rows[i/len(m.cols)] + ", " + m.cols[i%len(m.cols)])
	}
	b.WriteString(".")
	switch bad := len(m.vals) - len(in); bad {
	case 0:
	case 1:
		b.WriteString(" 1 cell has no data.")
	default:
		b.WriteString(" " + strconv.Itoa(bad) + " cells have no data.")
	}
	return b.String()
}

// axisHeight returns the height of the column labels and their title below
// the grid.
func (m *heatmap) axisHeight(p *plan) float64 {
	h := 4.0
	if !p.c.X.Hide {
		h = p.fTick + 10 + p.xRow2()
	}
	if p.c.X.Label != "" {
		h += p.fAxis + 8
	}
	return h
}

// layout places the rows' names left of the grid, as those of a horizontal
// chart, and the columns' below it, as those of a band axis. Cells that
// touch share the edge as it is written.
func (m *heatmap) layout(p *plan, e *elChart, top float64) {
	p.t = r2(top + plotPadTop)
	p.b = r2(math.Max(p.cb-m.axisHeight(p), p.t+1))
	p.l, p.r = p.cl, p.cr
	p.holdBox()
	p.t, p.b = r2(p.t), r2(p.b)
	p.xTickY = p.b + p.fTick + 4
	p.xLabelY = p.b + p.fAxis + 2
	if !p.c.X.Hide {
		p.xLabelY += p.fTick + 10 + p.xRow2()
	}
	rows := scale.NewBand(m.rows, p.t, p.b)
	ts, left := p.rowLabels(rows, m.rows, nil, nil)
	m.rowTicks = ts
	p.l, p.r = p.cl+left, p.cr
	p.holdBox()
	p.l, p.r = r2(p.l), r2(p.r)
	p.x = xScale{kind: xBand, band: scale.NewBand(m.cols, p.l, p.r)}
	p.xTicks = p.xTickLabels()
	p.finishX()

	nc, nr := len(m.cols), len(m.rows)
	edge := func(from, to float64, i, n int) float64 {
		return r2(from + float64((to-from)*float64(i))/float64(n))
	}
	for i := range e.rows {
		c, r := i%nc, i/nc
		b := box{edge(p.l, p.r, c, nc), edge(p.t, p.b, r, nr), edge(p.l, p.r, c+1, nc), edge(p.t, p.b, r+1, nr)}
		er := &e.rows[i]
		er.x, er.y = r2((b.x0+b.x1)/2), r2((b.y0+b.y1)/2)
		er.d = b.path()
		if er.over { // a slash through the outline
			er.d += new(svg.Path).M(b.x0, b.y1).L(b.x1, b.y0).String()
		}
	}
}

// cellInk is the presentation fallback of a value's ink on each ramp class,
// without the stylesheet (whose .hp-cell-label rules take the ink from
// tokens).
func cellInk(q int8) string {
	if q > 3 {
		return "#fff"
	}
	return "currentColor"
}

func (m *heatmap) decorate(p *plan, e *elChart, _, labels *svg.Writer) {
	if !m.ShowValues || len(e.rows) == 0 {
		return
	}
	f := p.fDot
	w, h := (p.r-p.l)/float64(len(m.cols)), (p.b-p.t)/float64(len(m.rows))
	texts := make([]string, len(m.vals))
	for i, v := range m.vals {
		if s := p.yNumber(v); s != missing {
			texts[i] = s
		}
		if f+2 > h || textwidth.Width(texts[i], f)+2*cellPad > w {
			return
		}
	}
	size := fontSize(f, p.f)
	for i, s := range texts {
		if s == "" {
			continue
		}
		q := m.ramp.class(m.vals[i])
		a := append([]svg.Attr{
			svg.A("class", "hp-label hp-cell-label hp-q"+strconv.Itoa(int(q))), svg.N("x", e.rows[i].x), svg.N("y", e.rows[i].y),
			svg.A("dy", "0.32em"), svg.A("text-anchor", "middle"),
		}, size...)
		labels.Elem("text", s, append(a, svg.A("fill", cellInk(q)))...)
	}
}
