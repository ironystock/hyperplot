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
	e := &elChart{desc: "Bands.", rowHead: "Category"}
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

var elMutations = []elMutation{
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
