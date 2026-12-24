package plot

import (
	"html/template"
	"math"
	"strconv"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
)

// Table returns an accessible HTML <table class="hp-table"> holding the
// chart's data, the equivalent of the chart for screen readers, keyboard
// users and anyone who wants exact numbers. Its caption is the chart's
// title, and the x column is headed by X.Label ("Time", "Step" for a
// [Waterfall], "Category" for a [Pie], [Radar]s and [Units] and with Horizontal, "Stage" for a
// [Funnel], "Item" for a [Treemap], "Name" for a [Gauge], or "X" when it is empty). There is one row per x value and
// one column per series, with values formatted like the tooltips
// (Y.Format plus Y.Unit, or a Dot's ValueFormat, whose "" leaves the cell
// empty) and "–" for missing values; Dot labels, when
// present, fill the first column. A series whose values have parts (a
// Waterfall's change and running total, a [Box]'s quartiles, a
// [Candle]'s prices, a [Bullet]'s target and range, the change of the second
// of two [Dumbbell]s) has one column per part, headed with data-hp-part,
// whose cells join back to the tooltip's value. A chart of only dots (and
// [Cells]) lists one row per point instead, and one per drawn cell; when a
// [Dot] has Size, its Y column is two part columns, the y value and the
// size. A Pie lists one row per slice, its size and share, and the total
// in a <tfoot>, and a Treemap one per leaf, headed by its group too when
// there are several, with its share of the group. A
// [Heatmap] has a table of its own shape: one row per row of the grid, headed
// by its name, and one column per column of it. Points outside the x domain (the
// overscan point of a sliding window) have no row.
//
// The table's id is the chart's id plus "-table", and each body row has a
// stable id derived from its x value (spec/spec.md §4.1), so a morph swap
// keeps a reader's rows in place as rows come and go.
//
// Place it next to the chart, for example inside a <details> element, so
// that it stays reachable without hovering. It returns the same
// validation errors as [Chart.Render].
func (c *Chart) Table() (template.HTML, error) {
	if c == nil {
		return "", errNilChart
	}
	p, err := newPlan(c)
	if err != nil {
		return "", err
	}
	return template.HTML(p.table()), nil //nolint:gosec // every cell is escaped
}

type tableWriter struct{ b strings.Builder }

func (t *tableWriter) raw(s string) { t.b.WriteString(s) }

// row opens a body row with the given id.
func (t *tableWriter) row(id string) { t.b.WriteString(`<tr id="` + svg.Escape(id) + `">`) }

// missingCell is the content of a cell with no value: the visible dash,
// hidden from screen readers, which skip a bare en dash at their default
// punctuation level and would read the cell as blank, and "no data" for
// them in visually hidden text (the stylesheet's .hp-sr).
const missingCell = `<span aria-hidden="true">` + missing + `</span><span class="hp-sr"> no data</span>`

func (t *tableWriter) cell(tag, scope, text string) {
	t.b.WriteString("<" + tag)
	if scope != "" {
		t.b.WriteString(` scope="` + scope + `"`)
	}
	t.b.WriteString(">" + svg.Escape(text) + "</" + tag + ">")
}

// value writes a value cell, spelling out a missing value for screen
// readers. A label or a series name that is itself a dash goes through it
// too (dashText): a bare dash in a <td> reads as blank whoever wrote it.
func (t *tableWriter) value(text string) {
	if text == missing {
		t.b.WriteString("<td>" + missingCell + "</td>")
		return
	}
	t.cell("td", "", text)
}

func (p *plan) table() string {
	var t tableWriter
	t.raw(`<table class="hp-table" id="` + svg.Escape(p.id) + `-table">`)
	caption := p.c.Title
	if caption == "" {
		caption = "Chart data"
	}
	t.raw("<caption>" + svg.Escape(caption) + "</caption>")
	if p.el != nil {
		p.el.table(&t, p)
		t.raw("</table>")
		return t.b.String()
	}
	xHead := p.c.X.Label
	switch {
	case xHead != "":
	case p.xk == xTime:
		xHead = "Time"
	case p.has(kindWaterfall):
		xHead = "Step"
	case p.turn:
		xHead = "Category"
	default:
		xHead = "X"
	}
	if p.tipMode() == "xy" {
		p.pointTable(&t, xHead)
	} else {
		p.seriesTable(&t, xHead)
	}
	t.raw("</table>")
	return t.b.String()
}

// seriesTable writes one row per x value and one column per series.
func (p *plan) seriesTable(t *tableWriter, xHead string) {
	idx := p.pointIndex()
	type row struct {
		k        xkey
		head, id string
	}
	var rows []row
	if p.tipMode() == "band" || p.turn {
		// Band rows share their categories' keys, so a row and its bars
		// carry the same {catKey}. A line on a band axis (mode x) lists
		// only the categories with a value, like its metadata.
		for ci, cat := range p.cats {
			rows = append(rows, row{xkey{s: cat}, cat, p.catKey[ci]})
		}
	} else {
		cols := p.xColumns(idx)
		seen := make(map[string]bool, len(cols))
		for _, c := range cols {
			rows = append(rows, row{c.k, p.xValue(c.s, c.i), uniqueKey(c.k.rowKey(p.xk), seen)})
		}
	}
	hasLabels := false
	for _, s := range p.series {
		hasLabels = hasLabels || s.labels != nil
	}
	lead := []string{xHead}
	if hasLabels {
		lead = []string{"Label", xHead}
	}
	cols := make([]headCol, len(p.series))
	for i, s := range p.series {
		cols[i] = headCol{s.label, s.partLabels()}
	}
	t.head(lead, cols)
	t.raw("<tbody>")
	for _, r := range rows {
		t.row(p.id + "-r-" + r.id)
		if hasLabels {
			var labels []string
			for _, s := range p.series {
				if s.labels == nil {
					continue
				}
				for i := idx[s.index].at(r.k); i >= 0; i = idx[s.index].after(i) {
					if s.labels[i] != "" {
						labels = append(labels, s.labels[i])
					}
				}
			}
			t.value(dashText(strings.Join(labels, ", ")))
		}
		t.cell("th", "row", r.head)
		for si, e := range p.entries(idx, r.k, false) {
			s := p.series[si]
			if s.partLabels() == nil {
				t.value(e.value)
				continue
			}
			// One cell per part, which joins back to e.value (§3.8).
			for _, v := range p.partsAt(s, idx[s.index], idx[s.index].at(r.k)) {
				if v == "" {
					v = missing
				}
				t.value(v)
			}
		}
		t.raw("</tr>")
	}
	t.raw("</tbody>")
}

// headCol is a value column of a table: its label and, when its values
// have parts (see parts.go), the parts' labels, one column each.
type headCol struct {
	label string
	parts []string
}

// head writes the head of a table: the lead columns (a series table's
// label and x columns), then one column per value column, or per part for
// one whose values have parts (spec/spec.md §3.8). A part column is headed
// <th scope="col" data-hp-part="{label}">. When more than one column has
// parts, the head is two rows: the lead and plain columns span both, and
// each column with parts heads its part columns with a colgroup cell.
func (t *tableWriter) head(lead []string, cols []headCol) {
	withParts := 0
	for _, c := range cols {
		if c.parts != nil {
			withParts++
		}
	}
	span := ""
	if withParts > 1 {
		span = ` rowspan="2"`
	}
	head := func(text string) {
		t.raw(`<th scope="col"` + span + ">" + svg.Escape(text) + "</th>")
	}
	partCells := func(c headCol) {
		for _, l := range c.parts {
			name := l
			if name == "" {
				name = c.label // the unlabelled part is the value itself
			}
			t.raw(`<th scope="col" data-hp-part="` + svg.Escape(l) + `">` + svg.Escape(name) + "</th>")
		}
	}
	t.raw("<thead><tr>")
	for _, l := range lead {
		head(l)
	}
	for _, c := range cols {
		switch {
		case c.parts == nil:
			head(c.label)
		case withParts > 1:
			t.raw(`<th scope="colgroup" colspan="` + strconv.Itoa(len(c.parts)) + `">` + svg.Escape(c.label) + "</th>")
		default:
			partCells(c)
		}
	}
	t.raw("</tr>")
	if withParts > 1 {
		t.raw("<tr>")
		for _, c := range cols {
			partCells(c)
		}
		t.raw("</tr>")
	}
	t.raw("</thead>")
}

// pointTable writes one row per point, for charts of only dots and cells.
// When any Dot has Size, the head stays one row and the Y column becomes
// one run of two part columns shared by every series (spec/spec.md §3.8):
// the y value, unlabelled, then the size under its label. A plain dot's
// size cell is missing, so each row's part cells join back to its value.
// A cell's row is headed by its heading and holds its value; in a chart
// of cells alone the columns are "Cell" and the series' name, and beside
// dots the value column is "Value".
func (p *plan) pointTable(t *tableWriter, xHead string) {
	hasLabels, multi := false, len(p.series) > 1
	for _, s := range p.series {
		hasLabels = hasLabels || s.labels != nil
	}
	yHead := p.c.Y.Label
	if yHead == "" {
		yHead = "Y"
	}
	if p.has(kindCells) {
		if multi {
			yHead = "Value"
		} else {
			xHead, yHead = "Cell", p.series[0].label
		}
	}
	t.raw("<thead><tr>")
	if hasLabels {
		t.cell("th", "col", "Label")
	}
	if multi {
		t.cell("th", "col", "Series")
	}
	t.cell("th", "col", xHead)
	if p.sized {
		t.raw(`<th scope="col" data-hp-part="">` + svg.Escape(yHead) + "</th>")
		t.raw(`<th scope="col" data-hp-part="` + svg.Escape(p.sizeLabel) + `">` + svg.Escape(p.sizeLabel) + "</th>")
	} else {
		t.cell("th", "col", yHead)
	}
	t.raw("</tr></thead><tbody>")
	for _, s := range p.series {
		// Row ids are {seriesKey}-{key}, with keys unique per series.
		seen := make(map[string]bool, len(s.y))
		for i := range s.y {
			k, ok := keyOf(s.x, i)
			if !ok || math.IsNaN(s.pyHi[i]) || !p.xInDomain(s, i) {
				continue // not plotted, so not in the metadata either
			}
			// A cell's row shares its cell's key (spec/spec.md §4.1).
			if s.kind == kindCells {
				t.row(p.id + "-r-" + s.key + "-" + s.cells.key[i])
			} else {
				t.row(p.id + "-r-" + s.key + "-" + uniqueKey(k.rowKey(p.xk), seen))
			}
			if hasLabels {
				label := ""
				if s.labels != nil {
					label = s.labels[i]
				}
				t.value(dashText(label))
			}
			if multi {
				t.value(dashText(s.label))
			}
			t.cell("th", "row", p.xValue(s, i))
			switch {
			case s.size != nil:
				for _, v := range p.parts(s, i) {
					if v == "" {
						v = missing
					}
					t.value(v)
				}
			case p.sized:
				t.value(p.pointValue(s, i))
				t.value(missing) // a plain dot or a cell has no size
			default:
				t.value(p.pointValue(s, i))
			}
			t.raw("</tr>")
		}
	}
	t.raw("</tbody>")
}
