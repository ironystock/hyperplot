package plot

import (
	"math"
	"strconv"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
)

// This file is the pipeline of element charts: charts whose marks are not
// drawn on an x and a y axis (a Pie's slices), read in hover mode el
// (spec/spec.md §3.5.1). It shares the chart's sizes, header, legend,
// tooltip rows and table head with charts on axes, and nothing else, so a
// chart on axes never runs any of it: a horizontal chart, which is read in
// mode el too, keeps its axes and borrows only the payload, the reading and
// the target of a row (see horizontal.go).
//
// A new element mark plugs in with an entry in markTypes (build.go) whose
// markView has el set, and a type that implements elMark: build turns the
// mark's data into an elChart (series groups, rows in reading order, table
// columns), layout gives each row its anchor and its target's path, and
// decorate draws what is not data. The pipeline then writes the ids, the
// titles, data-hp-i, the metadata, the table, the legend and the root
// geometry, and the spec's rules on them hold by construction.

// elMark is a mark drawn without axes.
type elMark interface {
	// markName returns the mark's Name, as the caller set it.
	markName() string
	// build validates the chart's marks, of which this is the first
	// element mark, and returns the chart's elements, not yet placed. It
	// says which other marks may join it.
	build(p *plan, marks []markView) (*elChart, error)
	// layout places e in the content box p.cl to p.cr, below top and
	// above p.cb: it sets p.l, p.t, p.r and p.b, the box data-hp-plot
	// writes, which must hold every target and every anchor, and each
	// row's anchor and target.
	layout(p *plan, e *elChart, top float64)
	// decorate draws what the pipeline does not: guides into grid
	// (g.hp-grid, under the marks) and labels into labels (g.hp-labels,
	// over them).
	decorate(p *plan, e *elChart, grid, labels *svg.Writer)
}

// elChart is an element chart's content, as its mark built it.
type elChart struct {
	mark  elMark
	marks []markView // every mark of the chart, for its default id
	desc  string     // the description, unless the Chart has its own

	groups []elGroup // the series groups, at most maxSeries, in drawing order
	rows   []elRow   // the metadata and table rows, in reading and keyboard order

	// The table: the headings of the row headers (two when the rows have a
	// ky: the group's, then the item's), the value columns, which line up
	// with every row's values, and the cells of a total row, one per part
	// or plain column, "" for one a total does not apply to (nil for no
	// <tfoot>).
	rowHead []string
	cols    []headCol
	foot    []string

	// grid is the number of columns of a grid (a Heatmap's), 0 for none: the
	// rows are then its cells, whole grid rows of them in row-major order,
	// each grid row with a ky of its own. The keyboard steps through them
	// four ways, and the table is a matrix (spec/spec.md §3.5, §3.8).
	grid int
	// keys are the legend's entries after the groups', for what else the
	// chart draws (a target, ranges).
	keys []legendEntry
	// keysOnly leaves the groups out of the legend: a heatmap's one group
	// has no color of its own, and its keys (the steps) say it all.
	keysOnly bool

	// autoHeight is the height below the header of a chart without a Height;
	// 0 for a mark that takes the default height, as every chart does.
	autoHeight float64
	// below is the part of autoHeight that lies under the plot.
	below float64
	// minHeight is the least height below the header the mark can be drawn
	// in; the header drops rows (see layoutHeader) to leave it.
	minHeight float64
	// budget is what the header may take of the chart's height (see
	// layoutHeader), set by planEl.
	budget float64
	// snaps leaves hp-anim off the chart, whatever Chart.Animate says: its
	// drawn targets hold arcs, which neither CSS nor the tween companion can
	// interpolate (spec/spec.md §6.8.4).
	snaps bool
	// axes writes the axis groups (g.hp-axis), after g.hp-marks; nil for
	// none.
	axes func(w *svg.Writer)
	// empty reports that the chart has nothing to draw: it says "No data".
	empty bool
}

// elGroup is one series group: a named, colored part of the chart.
type elGroup struct {
	name  string // data-hp-series and the legend's label, never ""
	id    string // what the group's key is hashed from (spec/spec.md §4.1)
	slot  int
	class string // classes after hp-s{slot}: hp-neutral, then author classes
	// legendKey is the shape of the group's key in the legend, a swatch by
	// default, and icon the icon of a keyIcon.
	legendKey keyShape
	icon      Icon
	// draw writes the group's marks that are no row's target, under its
	// targets (a bar over the row band that is the target); nil for none.
	draw func(w *svg.Writer)
	// over writes marks over its targets that let the pointer through (a
	// treemap group's border); nil for none.
	over func(w *svg.Writer)
	key  string // set by planEl
}

// elRow is one metadata row, with its target when it has one.
type elRow struct {
	t, k string
	// ky is the row's second key and heads the texts of its two row
	// headers, which joined by ", " give t (spec/spec.md §3.8). Every row
	// of a chart has them, or none does ("").
	ky     string
	heads  [2]string
	values []elValue // one per value column
	x, y   float64   // the anchor

	// The row's target: the path that the pointer hits, in series group
	// group, or outside every group for -1 (a band across them all, whose
	// row then reads every series). d is "" for a row without a target (a
	// slice of 0%), which the keyboard, the table and, where it lies off
	// every target, its anchor reach.
	group    int
	d, class string
	paint    []svg.Attr // how the target is filled and stroked
	// over writes the target after those of its group that lack it, whose
	// strokes would cover its own where they touch.
	over bool

	key string // set by planEl
}

// id returns what the row's key is hashed from (spec/spec.md §4.1): k,
// and with ky, k, U+001F and ky.
func (r *elRow) id() string {
	if r.ky == "" {
		return r.k
	}
	return r.k + "\x1f" + r.ky
}

// elValue is what one row says in one value column: the entry's slot (0
// for none) and name, and its parts, or one plain value for a column
// without parts. A part with no value is "".
type elValue struct {
	slot  int
	name  string
	parts []string
}

// text returns the value of v in column c as the metadata writes it.
func (c headCol) text(v elValue) string {
	if c.parts != nil {
		return joinParts(c.parts, v.parts)
	}
	return v.parts[0]
}

// planEl plans a chart that has an element mark.
func (p *plan) planEl(marks []markView) error {
	var first elMark
	for _, v := range marks {
		if first == nil {
			first = v.el
		}
	}
	e, err := first.build(p, marks)
	if err != nil {
		return err
	}
	e.mark, e.marks = first, marks
	p.el = e
	if p.id == "" {
		p.id = defaultID(p.defaultIDKey())
	}
	seen := make(map[string]bool, len(e.groups))
	for i := range e.groups {
		e.groups[i].key = uniqueKey(e.groups[i].id, seen)
	}
	seen = make(map[string]bool, len(e.rows))
	for i := range e.rows {
		e.rows[i].key = uniqueKey(e.rows[i].id(), seen)
	}

	if p.c.Standalone {
		p.pad = standalonePad
	}
	p.cl, p.cr, p.ct, p.cb = p.pad, p.w-p.pad, p.pad, p.h-p.pad
	p.clip = clipPad
	h := p.cb - p.ct
	e.budget = h - math.Max(h/2, e.minHeight)
	p.autoH = p.c.Height == 0 && e.autoHeight > 0
	if p.autoH {
		e.budget = math.Inf(1)
	}
	e.mark.layout(p, e, p.layoutElHeader(e))
	return nil
}

// layoutElHeader lays out the header of e and returns its bottom edge. A
// chart of automatic height gets its height here. A mark whose layout
// changes its keys calls it again.
func (p *plan) layoutElHeader(e *elChart) float64 {
	top := p.layoutHeader(e.budget)
	if p.autoH {
		top = math.Max(top, p.margins.Top-plotPadTop)
		p.h = autoHeight(top + e.autoHeight + math.Max(p.pad, p.margins.Bottom-e.below))
		p.cb = p.h - p.pad
	}
	return top
}

// legend returns one entry per series group, in the groups' order, then
// the chart's other keys; or, with keysOnly, those alone.
func (e *elChart) legend() []legendEntry {
	if e.keysOnly {
		return e.keys
	}
	es := make([]legendEntry, len(e.groups))
	for i, g := range e.groups {
		es[i] = legendEntry{slot: g.slot, extra: g.class, label: g.name, key: g.legendKey, icon: g.icon}
	}
	return append(es, e.keys...)
}

// row returns row i as the tooltip payload has it.
func (e *elChart) row(i int) tipRow {
	r := e.rows[i]
	v := make([]tipEntry, len(r.values))
	for j, x := range r.values {
		v[j] = tipEntry{slot: x.slot, name: tipName(x.name), value: e.cols[j].text(x)}
	}
	return tipRow{t: r.t, k: r.k, ky: r.ky, v: v}
}

// reading returns what a row says, as the client announces it and as a
// target's <title> must (spec/spec.md §3.7): "Compute: Spend $450K; Share
// 45%".
func (r tipRow) reading() string {
	var vs []string
	for _, e := range r.v {
		s := e.value
		if s == missing {
			s = "no data"
		}
		if e.name != "" && s != "" {
			s = e.name + " " + s
		} else {
			s = e.name + s
		}
		if s != "" {
			vs = append(vs, s)
		}
	}
	v := strings.Join(vs, ", ")
	if r.t != "" && v != "" {
		return r.t + ": " + v
	}
	return r.t + v
}

// tipsEl is the payload for mode "el".
type tipsEl struct {
	cols int // the columns of a grid, 0 for none
	pts  [][2]float64
	rows []tipRow
}

func (e *elChart) tips() tipsEl {
	t := tipsEl{cols: e.grid, pts: make([][2]float64, len(e.rows)), rows: make([]tipRow, len(e.rows))}
	for i := range e.rows {
		t.pts[i] = [2]float64{r2(e.rows[i].x), r2(e.rows[i].y)}
		t.rows[i] = e.row(i)
	}
	return t
}

// writeEl writes an element chart after its legend, in the order of
// spec/spec.md §3.3: the guides, the targets outside every group (under
// the marks, so that these keep their native titles), the series groups,
// the labels and the metadata.
func (p *plan) writeEl(w *svg.Writer) {
	e := p.el
	var grid, labels svg.Writer
	e.mark.decorate(p, e, &grid, &labels)
	w.Open("g", svg.A("class", "hp-grid"), svg.A("aria-hidden", "true"),
		svg.A("stroke", "currentColor"), svg.A("stroke-opacity", "0.12"))
	w.RawBytes(grid.Bytes())
	w.Close("g")

	w.Open("g", svg.A("class", "hp-marks"), svg.A("clip-path", "url(#"+p.id+"-clip)"))
	p.writeTargets(w, -1)
	for i, g := range e.groups {
		class := "hp-series hp-s" + strconv.Itoa(g.slot)
		if g.class != "" {
			class += " " + g.class
		}
		w.Open("g", svg.A("id", p.id+"-s-"+g.key), svg.A("class", class), svg.A("data-hp-series", g.name))
		if g.draw != nil {
			g.draw(w)
		}
		p.writeTargets(w, i)
		if g.over != nil {
			g.over(w)
		}
		w.Close("g")
	}
	w.Close("g")
	if e.axes != nil {
		e.axes(w)
	}

	// The labels let the pointer through, so that a target under one keeps
	// its native title (§3.3).
	w.Open("g", svg.A("class", "hp-labels"), svg.A("pointer-events", "none"), svg.A("aria-hidden", "true"))
	w.RawBytes(labels.Bytes())
	if e.empty && !p.c.NoEmptyText {
		w.Elem("text", "No data", mutedText("hp-label hp-empty", (p.l+p.r)/2, (p.t+p.b)/2,
			svg.A("dy", "0.32em"), svg.A("text-anchor", "middle"))...)
	}
	w.Close("g")

	w.Open("g", svg.A("class", "hp-hover"), svg.A("aria-hidden", "true"))
	w.Open("metadata", svg.A("class", "hp-tips"))
	w.RawBytes(e.tips().appendJSON(nil)) // escaped as writeHover says
	w.Close("metadata")
	w.Close("g")
}

// writeTargets writes the targets of group (-1: those outside every
// group), in row order, those with over last.
func (p *plan) writeTargets(w *svg.Writer, group int) {
	for _, over := range []bool{false, true} {
		for i := range p.el.rows {
			r := &p.el.rows[i]
			if r.group != group || r.d == "" || r.over != over {
				continue
			}
			p.writeTarget(w, r.key, i, r.class, r.d, r.paint, p.el.row(i))
		}
	}
}

// writeTarget writes the target of metadata row i, whose key gives its id:
// the path d, painted so, titled with what the row says.
func (p *plan) writeTarget(w *svg.Writer, key string, i int, class, d string, paint []svg.Attr, row tipRow) {
	w.Open("path", append([]svg.Attr{
		svg.A("id", p.id+"-e-"+key), svg.A("class", class),
		svg.A("data-hp-i", strconv.Itoa(i)), svg.A("d", d),
	}, paint...)...)
	w.Elem("title", row.reading())
	w.Close("path")
}

// table writes the rows as a flat table (spec/spec.md §3.8): one body row
// per metadata row, in the same order, and the totals in a <tfoot>. A row
// with a ky has two row headers. A grid is a matrix instead.
func (e *elChart) table(t *tableWriter, p *plan) {
	if e.grid > 0 {
		e.matrix(t, p)
		return
	}
	t.head(e.rowHead, e.cols)
	cell := func(v string) {
		if v == "" {
			v = missing
		}
		t.value(v)
	}
	t.raw("<tbody>")
	for i := range e.rows {
		r := &e.rows[i]
		t.row(p.id + "-r-" + r.key)
		if r.ky != "" {
			t.cell("th", "row", r.heads[0])
			t.cell("th", "row", r.heads[1])
		} else {
			t.cell("th", "row", r.t)
		}
		for j, v := range r.values {
			if e.cols[j].parts == nil {
				t.value(v.parts[0])
				continue
			}
			for _, part := range v.parts {
				cell(part)
			}
		}
		t.raw("</tr>")
	}
	t.raw("</tbody>")
	if e.foot != nil {
		t.raw("<tfoot><tr>")
		if n := len(e.rowHead); n > 1 {
			t.raw(`<th scope="row" colspan="` + strconv.Itoa(n) + `">Total</th>`)
		} else {
			t.cell("th", "row", "Total")
		}
		for _, v := range e.foot {
			if v == "" {
				t.raw("<td></td>")
				continue
			}
			t.value(v)
		}
		t.raw("</tr></tfoot>")
	}
}

// matrix writes the table of a grid (spec/spec.md §3.8): a head row of an
// empty corner and one heading per column, and one body row per grid row,
// headed by its ky, whose key gives its id. The corner is no heading: the
// chart has a label for its columns and none for its rows.
func (e *elChart) matrix(t *tableWriter, p *plan) {
	t.raw("<thead><tr><td></td>")
	for i := range e.grid {
		t.cell("th", "col", e.rows[i].k)
	}
	t.raw("</tr></thead><tbody>")
	seen := make(map[string]bool)
	for i := range e.rows {
		r := &e.rows[i]
		if i%e.grid == 0 {
			t.row(p.id + "-r-" + uniqueKey(r.ky, seen))
			t.cell("th", "row", r.ky)
		}
		t.value(e.cols[0].text(r.values[0]))
		if i%e.grid == e.grid-1 {
			t.raw("</tr>")
		}
	}
	t.raw("</tbody>")
}
