package plot

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/ironystock/hyperplot/internal/svg"
)

// elBands is an element mark that exists only in this package's tests. It
// takes the paths through the pipeline that a Pie does not: hit-only
// targets outside every series group, whose rows read every series, under
// marks that are no target, with a multi-series table and hp-anim. It is
// also the smallest example of what a new element mark provides.
type elBands struct {
	names []string
	cats  Categories
	vals  [][]float64 // per series, per category
	kys   []string    // per category; nil for rows without a ky
}

func (elBands) isMark() {}

func init() {
	markTypes = append(markTypes, viewAs(func(m elBands) markView {
		return markView{kind: "elBands", el: &elBandsView{elBands: m}}
	}))
}

type elBandsView struct {
	elBands
	bars [][]string // per series, set by layout
}

func (m *elBandsView) markName() string { return "" }

func (m *elBandsView) build(p *plan, _ []markView) (*elChart, error) {
	e := &elChart{desc: "Bands.", rowHead: []string{"Category"}}
	if m.kys != nil {
		e.rowHead = []string{"Group", "Category"}
	}
	m.bars = make([][]string, len(m.names))
	for i, n := range m.names {
		e.groups = append(e.groups, elGroup{name: n, id: n, slot: i + 1, draw: func(w *svg.Writer) {
			for j, d := range m.bars[i] {
				if d != "" {
					id := p.id + "-b-" + e.groups[i].key + "-" + e.rows[j].key
					w.Void("path", svg.A("id", id), svg.A("class", "hp-bar"), svg.A("d", d), svg.A("fill", "currentColor"))
				}
			}
		}})
		e.cols = append(e.cols, headCol{label: n})
	}
	for j, c := range m.cats {
		r := elRow{t: c, k: c, group: -1, class: "hp-hit", paint: []svg.Attr{svg.A("fill", "none"), svg.A("pointer-events", "all")}}
		if m.kys != nil {
			r.ky, r.heads = m.kys[j], [2]string{m.kys[j], c}
			r.t = m.kys[j] + ", " + c
		}
		for i, n := range m.names {
			v := missing
			if validSize(m.vals[i][j]) {
				v = formatValue(m.vals[i][j])
			}
			r.values = append(r.values, elValue{slot: i + 1, name: n, parts: []string{v}})
		}
		e.rows = append(e.rows, r)
	}
	return e, nil
}

func (m *elBandsView) layout(p *plan, e *elChart, top float64) {
	p.l, p.r, p.t, p.b = p.cl, p.cr, top, p.cb
	h := (p.b - p.t) / float64(max(len(m.cats), 1))
	rect := func(y, w, h float64) string {
		return new(svg.Path).M(p.l, y).H(p.l + w).V(y + h).H(p.l).Z().String()
	}
	for j := range e.rows {
		r := &e.rows[j]
		y := p.t + h*float64(j)
		r.d, r.x, r.y = rect(y, p.r-p.l, h), (p.l+p.r)/2, y+h/2
		for i := range m.names {
			d := ""
			if v := m.vals[i][j]; validSize(v) {
				bh := h / float64(len(m.names))
				d = rect(y+bh*float64(i), v, bh)
			}
			m.bars[i] = append(m.bars[i], d)
		}
	}
}

func (*elBandsView) decorate(*plan, *elChart, *svg.Writer, *svg.Writer) {}

func bandsChart() *Chart {
	return &Chart{ID: "b", Title: "Bands", Width: 200, Height: 120, Animate: true, Marks: []Mark{elBands{
		names: []string{"2025", "2026"}, cats: Categories{"a & b", "c"}, vals: [][]float64{{10, 20}, {30, nan}},
	}}}
}

// TestElPipeline checks what the pipeline writes for a mark whose targets
// lie outside the series groups; checkSpec holds it to the spec's rules.
func TestElPipeline(t *testing.T) {
	root, tips, table := bubbleDOM(t, bandsChart())
	if !root.hasClass("hp-anim") {
		t.Error("an element chart that can animate lacks hp-anim")
	}
	marks := query(root, "g.hp-marks")[0].elements()
	var order []string
	for _, n := range marks {
		order = append(order, n.name+"."+n.get("class"))
	}
	if got, want := strings.Join(order, " "), "path.hp-hit path.hp-hit g.hp-series hp-s1 g.hp-series hp-s2"; got != want {
		t.Errorf("g.hp-marks holds %s, want %s", got, want)
	}
	if n := query(root, "g.hp-series path.hp-bar"); len(n) != 3 {
		t.Errorf("%d bars, want 3", len(n))
	}
	if got, want := query(marks[0], "title")[0].text(), "a & b: 2025 10, 2026 30"; got != want {
		t.Errorf("title %q, want %q", got, want)
	}
	if got, want := query(marks[1], "title")[0].text(), "c: 2025 20, 2026 no data"; got != want {
		t.Errorf("title %q, want %q", got, want)
	}
	if len(tips.Rows) != 2 || len(tips.Rows[0].V) != 2 {
		t.Errorf("rows %v", tips.Rows)
	}
	if got := query(table, "tbody > tr > td"); len(got) != 4 || got[3].text() != "– no data" {
		t.Errorf("table cells %v", got)
	}
	if v, ok := root.attr("data-hp-y"); ok {
		t.Errorf("data-hp-y %q in mode el", v)
	}
}

// TestSpecCheckElViolations breaks the rules of mode el one at a time:
// checkSpec must report each. TestCheckersAgree runs the same mutations
// through hpcheck.
func TestSpecCheckElViolations(t *testing.T) {
	for _, m := range elMutations {
		b, table := mutateEl(t, m)
		v := checkSpec(b, table)
		if m.want == "" {
			if len(v) > 0 {
				t.Errorf("%s: reported %q, want nothing", m.name, v)
			}
			continue
		}
		if !strings.Contains(strings.Join(v, "\n"), m.want) {
			t.Errorf("%s: reported %q, want %q", m.name, v, m.want)
		}
	}
}

// elMutation replaces from (which must occur) once, in the chart or, when
// table is set, in its table. want is part of the violation.
type elMutation struct {
	name     string
	chart    func() *Chart
	table    bool
	from, to string
	want     string
}

func mutateEl(t *testing.T, m elMutation) (chart, table []byte) {
	t.Helper()
	c := m.chart()
	b := string(mustRender(t, c))
	h, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	s := string(h)
	at := &b
	if m.table {
		at = &s
	}
	if !strings.Contains(*at, m.from) {
		t.Fatalf("%s: %q not in\n%s", m.name, m.from, *at)
	}
	*at = strings.Replace(*at, m.from, m.to, 1)
	return []byte(b), []byte(s)
}

func pieMutationChart() *Chart {
	return &Chart{ID: "p", Title: "P", Width: 240, Height: 160, Marks: []Mark{
		Pie{Name: "n", X: Categories{"a", "b", "z"}, Y: []float64{3, 1, 0}},
	}}
}

// textChart draws a pie whose names hold what XML cannot carry, so a title
// can only be compared with its row as XML writes it.
func textChart() *Chart {
	c := pieMutationChart()
	c.Marks = []Mark{Pie{Name: "n\x01", X: Categories{"a\x02", "b\r\n", "z"}, Y: []float64{3, 1, 0}}}
	return c
}

// rowsChart is a horizontal chart whose rows hold what only row bands may:
// two series, one of them left out of a row, and a point key.
func rowsChart() *Chart {
	x := Categories{"a & b", "c"}
	return &Chart{ID: "b", Title: "Rows", Width: 240, Horizontal: true, Marks: []Mark{
		Bar{Name: "2025", X: x, Y: []float64{10, 20}, Keys: []string{"k1", "k2"}},
		Dot{Name: "2026", X: x, Y: []float64{30, nan}, OmitMissing: true},
	}}
}

// treemapMutationChart draws two groups, whose rows have a ky; both have a
// leaf "a".
func treemapMutationChart() *Chart {
	return &Chart{ID: "m", Title: "M", Width: 240, Height: 160, Marks: []Mark{
		Treemap{Name: "g", X: Categories{"a", "b"}, Y: []float64{3, 1}},
		Treemap{Name: "h", X: Categories{"a"}, Y: []float64{4}},
	}}
}

func radarMutationChart() *Chart { return radarChart([]float64{3, 4, 5}, []float64{1, 2, 3}) }

// heatmapMutationChart draws a grid of two rows by two columns, one cell of
// which has no data.
func heatmapMutationChart() *Chart {
	return &Chart{ID: "h", Title: "H", Width: 240, Marks: []Mark{
		Heatmap{Name: "n", X: Categories{"a", "b", "a"}, Rows: Categories{"r", "r", "s"}, Y: []float64{1, 2, 3}},
	}}
}

// oneRowHeader returns treemapMutationChart's table with one row header a
// row, its heading t, which the spec allows as well (§3.8).
func oneRowHeader(t *testing.T) []byte {
	t.Helper()
	h, err := treemapMutationChart().Table()
	if err != nil {
		t.Fatal(err)
	}
	return []byte(strings.NewReplacer(`<th scope="col">Group</th>`, "", `</th><th scope="row">`, ", ", ` colspan="2"`, "").Replace(string(h)))
}

func TestSpecCheckOneRowHeader(t *testing.T) {
	table := oneRowHeader(t)
	if !strings.Contains(string(table), `<th scope="row">g, b</th>`) {
		t.Fatalf("not one header a row:\n%s", table)
	}
	assertSpec(t, "one row header", mustRender(t, treemapMutationChart()), table)
}

// sparseBandsKY returns a chart of row bands whose rows have a ky, and list
// one of the two series each, with a table whose columns run the other way
// round than the series groups and whose head does not name them. Only the
// cells behind its two row headers tell which column is which.
func sparseBandsKY(t *testing.T) (chart, table []byte) {
	t.Helper()
	c := &Chart{ID: "b", Title: "Bands", Width: 200, Height: 120, Marks: []Mark{elBands{
		names: []string{"2025", "2026"}, cats: Categories{"a", "a"}, kys: []string{"g", "h"}, vals: [][]float64{{10, nan}, {nan, 30}},
	}}}
	h, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	assertSpec(t, "row bands with a ky", mustRender(t, c), []byte(h))
	replace := func(s string, pairs ...string) []byte {
		for i := 0; i < len(pairs); i += 2 {
			if !strings.Contains(s, pairs[i]) {
				t.Fatalf("%q not in\n%s", pairs[i], s)
			}
		}
		return []byte(strings.NewReplacer(pairs...).Replace(s))
	}
	const gone = `<td><span aria-hidden="true">–</span><span class="hp-sr"> no data</span></td>`
	return replace(string(mustRender(t, c)), `,[2,"2026","–"]`, ``, `[1,"2025","–"],`, ``, `, 2026 no data`, ``, `2025 no data, `, ``),
		replace(string(h), `>2025</th>`, `>second</th>`, `>2026</th>`, `>first</th>`,
			`<td>10</td>`+gone, gone+`<td>10</td>`, gone+`<td>30</td>`, `<td>30</td>`+gone)
}

// TestSpecCheckBandsKY holds the rules of row bands and of a ky to the same
// rows: a band's entries, under two row headers.
func TestSpecCheckBandsKY(t *testing.T) {
	chart, table := sparseBandsKY(t)
	assertSpec(t, "sparse row bands with a ky", chart, table)
	// A value in no column of its series is still reported.
	bad := strings.Replace(string(table), "<td>30</td>", "<td>31</td>", 1)
	if v := checkSpec(chart, []byte(bad)); !strings.Contains(strings.Join(v, "\n"), "but its metadata row") {
		t.Errorf("reported %q", v)
	}
}

// secondHead heads the second body row of treemapMutationChart's table.
const secondHead = `<th scope="row">g</th><th scope="row">b</th>`

var elMutations = []elMutation{
	{"two row headers", treemapMutationChart, true, `<td>`, `<td>`, ""},
	{"three row headers", treemapMutationChart, true, secondHead, secondHead + `<th scope="row">x</th>`, "is not headed by one or two th[scope=row]"},
	{"one row header among rows of two", treemapMutationChart, true, secondHead, `<th scope="row">g, b</th>`, "has 1 row headers, the rows before it 2"},
	{"another group's header", treemapMutationChart, true, secondHead, `<th scope="row">h</th><th scope="row">b</th>`, `but its metadata row reads "g, b"`},
	{"row headers the other way round", treemapMutationChart, true, secondHead, `<th scope="row">b</th><th scope="row">g</th>`, "is headed"},
	{"two row headers without a ky", pieMutationChart, true, `<th scope="row">a</th>`, `<th scope="row">a</th><th scope="row">a</th>`, "is not headed by one th[scope=row]"},
	{"value under two row headers", treemapMutationChart, true, `<td>12.5%</td>`, `<td>12%</td>`, "but its metadata row"},
	{"a row without a ky", treemapMutationChart, false, `"k":"b","ky":"g"`, `"k":"b"`, "2 of 3 rows have a ky"},
	{"an empty ky", treemapMutationChart, false, `"k":"b","ky":"g"`, `"k":"b","ky":""`, "is not a non-empty string"},
	{"a null ky", treemapMutationChart, false, `"k":"b","ky":"g"`, `"k":"b","ky":null`, "is not a non-empty string"},
	{"a number as ky", treemapMutationChart, false, `"k":"b","ky":"g"`, `"k":"b","ky":3`, "is not a non-empty string"},
	{"k and ky twice", treemapMutationChart, false, `"k":"b","ky":"g"`, `"k":"a","ky":"g"`, "repeats"},
	{"a ky in mode x", func() *Chart {
		return &Chart{ID: "x", Title: "X", Marks: []Mark{Line{Name: "a", X: Floats{1}, Y: []float64{1}}}}
	}, false, `"k":"1"`, `"k":"1","ky":"g"`, "has a ky in mode x"},
	{"k twice without a ky", pieMutationChart, false, `"k":"b"`, `"k":"a"`, "repeats"},
	{"control characters", textChart, false, `data-hp="1"`, `data-hp="1"`, ""},
	{"y scale", pieMutationChart, false, `data-hp-plot=`, `data-hp-y="linear 0 1" data-hp-plot=`, "mode el with data-hp-y"},
	{"linear x scale", pieMutationChart, false, `data-hp-plot=`, `data-hp-x="linear 0 1" data-hp-plot=`, "mode el with data-hp-x kind"},
	{"band x scale", pieMutationChart, false, `data-hp-plot=`, `data-hp-x="band" data-hp-plot=`, ""},
	{"signed index", pieMutationChart, false, `data-hp-i="0"`, `data-hp-i="+0"`, "is not a decimal integer"},
	{"padded index", pieMutationChart, false, `data-hp-i="1"`, `data-hp-i="01"`, "is not a decimal integer"},
	{"Arabic digits", pieMutationChart, false, `data-hp-i="1"`, `data-hp-i="١"`, "is not a decimal integer"},
	{"index past the rows", pieMutationChart, false, `data-hp-i="1"`, `data-hp-i="3"`, "but there are 3 rows"},
	{"two targets", pieMutationChart, false, `data-hp-i="1"`, `data-hp-i="0"`, "row 0 has two targets"},
	{"target of another row", pieMutationChart, false, `data-hp-i="1"`, `data-hp-i="2"`, "but its row reads"},
	{"target outside g.hp-marks", pieMutationChart, false, `<g class="hp-grid"`, `<g data-hp-i="2" class="hp-grid"`, "outside g.hp-marks"},
	{"nested target", pieMutationChart, false, `class="hp-series hp-s1"`, `data-hp-i="2" class="hp-series hp-s1"`, "lies inside another target"},
	{"target id", pieMutationChart, false, `id="p-e-`, `id="p-x-`, "is not p-e-{rowKey}"},
	{"title differs", pieMutationChart, false, `<title>a: n 3; Share 75%`, `<title>a: n 3`, "but its row reads"},
	{"no title", pieMutationChart, false, `<title>a: n 3; Share 75%</title>`, ``, "no <title> as its first child"},
	{"title not first", pieMutationChart, false, `<title>a: n 3; Share 75%</title>`, `<desc>x</desc><title>a: n 3; Share 75%</title>`, "no <title> as its first child"},
	{"entry slot", pieMutationChart, false, `[[2,"n"`, `[[3,"n"`, "row 1 has slot 3"},
	{"point key", pieMutationChart, false, `"1; Share 25%"]`, `"1; Share 25%","k1"]`, "has a point key, but its target is no row band"},
	{"two entries", pieMutationChart, false, `[[2,"n","1; Share 25%"]]`, `[[2,"n","1; Share 25%"],[3,"m","1"]]`, "row 1 lists 2 series, want 1"},
	{"row without a key", pieMutationChart, false, `"k":"b",`, ``, "row 1 has no k"},
	{"anchor count", pieMutationChart, false, `"pts":[[`, `"pts":[[1,1],[`, "4 pts for 3 rows"},
	{"anchor outside", pieMutationChart, false, `"pts":[[`, `"pts":[[9`, "is outside data-hp-plot"},
	{"xs in mode el", pieMutationChart, false, `{"mode":"el",`, `{"mode":"el","xs":[1,2,3],`, "xs, bw, top or bottom in mode el"},
	{"table value", pieMutationChart, true, `<td>75%</td>`, `<td>74%</td>`, "but its metadata row"},
	{"table heading", pieMutationChart, true, `<th scope="row">a</th>`, `<th scope="row">b</th>`, "is headed"},
	{"unfilled target", bandsChart, false, ` pointer-events="all"`, ``, `no pointer-events="all"`},
	{"hit class alone", bandsChart, false, ` fill="none" pointer-events="all"`, ` fill="red"`, `no pointer-events="all"`},
	// The row of a row band is a band's: a series with no value there may be
	// left out, and an entry may carry its point key.
	{"one series of two", bandsChart, false, `,[2,"2026","30"]`, ``, "but its row reads"},
	{"point key in a row band", bandsChart, false, `[2,"2026","30"]`, `[2,"2026","30","k"]`, ""},
	{"empty point key", bandsChart, false, `[2,"2026","30"]`, `[2,"2026","30",""]`, "is not a non-empty string"},
	{"series out of order", bandsChart, false, `[1,"2025","10"],[2,"2026","30"]`, `[2,"2026","30"],[1,"2025","10"]`, "the other way round"},
	{"series twice", bandsChart, false, `[2,"2026","30"]`, `[1,"2026","30"]`, "lists slot 1 twice"},
	{"a sparse series listed", rowsChart, false, `[1,"2025","20","k2"]`, `[1,"2025","20","k2"],[2,"2026","–"]`, "but its row reads"},
	{"an empty row", rowsChart, false, `[1,"2025","20","k2"]`, ``, "but its row reads"},
	{"horizontal, x scale", rowsChart, false, `data-hp-plot=`, `data-hp-x="linear 0 1" data-hp-plot=`, "mode el with data-hp-x kind"},
	{"horizontal, table value", rowsChart, true, `<td>20</td>`, `<td>21</td>`, "but its metadata row"},
	{"row band after the groups", bandsChart, false, `<path id="b-e-`, `<g class="hp-series hp-s3" id="b-s-x"></g><path id="b-e-`, "does not come before them"},
	// A grid: cols, whole grid rows of two keys, and a table that is a
	// matrix. Without cols the rows are read one by one, and so is the table.
	{"a grid without cols", heatmapMutationChart, false, `"cols":2,`, ``, "2 table rows for 4 metadata rows"},
	{"cols of 1", heatmapMutationChart, false, `"cols":2,`, `"cols":1,`, "but its column begins with"},
	{"cols of another width", heatmapMutationChart, false, `"cols":2,`, `"cols":4,`, "but its grid row began with"},
	{"part of a grid row", heatmapMutationChart, false, `"cols":2,`, `"cols":3,`, "4 rows are not whole grid rows of 3"},
	{"cols of 0", heatmapMutationChart, false, `"cols":2,`, `"cols":0,`, "cols 0 is not an integer of 1 or more"},
	{"negative cols", heatmapMutationChart, false, `"cols":2,`, `"cols":-2,`, "cols -2 is not an integer of 1 or more"},
	{"cols not whole", heatmapMutationChart, false, `"cols":2,`, `"cols":2.5,`, "cols 2.5 is not an integer of 1 or more"},
	{"cols as text", heatmapMutationChart, false, `"cols":2,`, `"cols":"2",`, "is not an integer of 1 or more"},
	{"null cols", heatmapMutationChart, false, `"cols":2,`, `"cols":null,`, "is not an integer of 1 or more"},
	{"cols written as a decimal", heatmapMutationChart, false, `"cols":2,`, `"cols":2.0,`, ""},
	{"cols in mode x", func() *Chart {
		return &Chart{ID: "x", Title: "X", Marks: []Mark{Line{Name: "a", X: Floats{1}, Y: []float64{1}}}}
	}, false, `{"mode":"x",`, `{"mode":"x","cols":1,`, "cols in mode x"},
	{"a radar", radarMutationChart, false, `<path class="hp-radar"`, `<path class="hp-radar"`, ""},
	{"an outline with a fill", radarMutationChart, false, `Z" fill="none" stroke`, `Z" fill="currentColor" stroke`, `has fill "currentColor", want "none"`},
	{"an outline without fill=none", radarMutationChart, false, `Z" fill="none" stroke`, `Z" stroke`, `has fill "", want "none"`},
	{"a wedge the pointer misses", radarMutationChart, false, `fill="none" pointer-events="all"`, `fill="none"`, `has no pointer-events="all"`},

	{"a cell without a ky", heatmapMutationChart, false, `"k":"b","ky":"r"`, `"k":"b"`, "row 1 of a grid has no ky"},
	{"a cell of another row", heatmapMutationChart, false, `"k":"b","ky":"r"`, `"k":"b","ky":"q"`, "but its grid row began with"},
	{"a cell of another column", heatmapMutationChart, false, `"k":"b","ky":"s"`, `"k":"c","ky":"s"`, "but its column begins with"},
	{"a cell of two entries", heatmapMutationChart, false, `[[0,"n","2"]]`, `[[0,"n","2"],[0,"m","2"]]`, "of a grid lists 2 entries, want 1"},
	{"a cell of none", heatmapMutationChart, false, `[[0,"n","2"]]`, `[]`, "of a grid lists 0 entries, want 1"},
	{"a cell's value", heatmapMutationChart, true, `<td>2</td>`, `<td>3</td>`, "but its metadata rows"},
	{"two cells the other way round", heatmapMutationChart, true, `<td>1</td><td>2</td>`, `<td>2</td><td>1</td>`, "but its metadata rows"},
	{"a cell too few", heatmapMutationChart, true, `<td>1</td>`, ``, "but its metadata rows"},
	{"a head cell too few", heatmapMutationChart, true, `<th scope="col">b</th>`, ``, "cells for 2 columns and a corner"},
	{"a corner with a name", heatmapMutationChart, true, `<tr><td></td>`, `<tr><th scope="col">Day</th>`, ""},
	{"a head cell that is none", heatmapMutationChart, true, `<th scope="col">b</th>`, `<td>b</td>`, "head cell 2 of a grid's table is no th[scope=col]"},
	{"a grid row without a header", heatmapMutationChart, true, `<th scope="row">r</th>`, `<td>r</td>`, "is not headed by one th[scope=row]"},
	{"a grid row of two headers", heatmapMutationChart, true, `<th scope="row">r</th>`, `<th scope="row">r</th><th scope="row">r</th>`, "is not headed by one th[scope=row]"},
	{"a table row's id", heatmapMutationChart, true, `id="h-r-`, `id="h-c-`, "is not a unique h-r-{rowKey}"},
	{"a bare dash in a grid", heatmapMutationChart, true, `<span aria-hidden="true">–</span><span class="hp-sr"> no data</span>`, `–`, "writes a missing value as a bare dash"},
}

// TestReading checks the sentence of a row against the forms the client's
// announcement takes.
func TestReading(t *testing.T) {
	for i, tt := range []struct {
		row  tipRow
		want string
	}{
		{tipRow{t: "a", v: []tipEntry{{1, "n", "3", ""}}}, "a: n 3"},
		{tipRow{t: "a", v: []tipEntry{{1, "", "3", ""}}}, "a: 3"},
		{tipRow{t: "a", v: []tipEntry{{1, "n", "", ""}}}, "a: n"},
		{tipRow{t: "a", v: []tipEntry{{1, "n", missing, ""}, {2, "m", "4", ""}}}, "a: n no data, m 4"},
		{tipRow{t: "a", v: []tipEntry{{1, "", "", ""}}}, "a"},
		{tipRow{v: []tipEntry{{1, "n", "3", ""}}}, "n 3"},
		{tipRow{}, ""},
	} {
		if got := tt.row.reading(); got != tt.want {
			t.Errorf("%d: reading %q, want %q", i, got, tt.want)
		}
		// The checker builds the same sentence from the metadata.
		var row wireTipsRow
		b := tipsEl{pts: [][2]float64{{0, 0}}, rows: []tipRow{tt.row}}.appendJSON(nil)
		var p wireTipsPayload
		if err := json.Unmarshal(b, &p); err != nil {
			t.Fatalf("%d: %v in %s", i, err, b)
		}
		row = p.Rows[0]
		if got := rowReading(row); got != tt.want {
			t.Errorf("%d: the checker reads %q, want %q ("+strconv.Quote(string(b))+")", i, got, tt.want)
		}
	}
}
