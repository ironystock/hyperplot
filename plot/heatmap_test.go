package plot

import (
	"bytes"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/ironystock/hyperplot/internal/textwidth"
)

// grid returns a Heatmap of every cell of rows × cols, row by row, whose
// values f gives.
func grid(rows, cols Categories, f func(r, c int) float64) Heatmap {
	m := Heatmap{Name: "Latency"}
	for r, row := range rows {
		for c, col := range cols {
			m.X, m.Rows, m.Y = append(m.X, col), append(m.Rows, row), append(m.Y, f(r, c))
		}
	}
	return m
}

func TestHeatmapValidation(t *testing.T) {
	ab := Heatmap{Name: "n", X: Categories{"a", "b"}, Rows: Categories{"r", "r"}, Y: []float64{1, 2}}
	with := func(f func(*Heatmap)) Chart {
		m := ab
		f(&m)
		return Chart{Marks: []Mark{m}}
	}
	count := func(rows, cols int) Chart {
		return Chart{Marks: []Mark{grid(numbered(rows), numbered(cols), func(r, c int) float64 { return float64(r * c) })}}
	}
	line := Line{Name: "l", X: Floats{1}, Y: []float64{1}}
	const (
		pre   = `hyperplot: mark 0 (Heatmap "n"): `
		alone = ": a Heatmap is drawn alone"
	)
	tests := []struct {
		name string
		c    Chart
		want string // "" for no error
	}{
		{"plain", with(func(*Heatmap) {}), ""},
		{"pointer", Chart{Marks: []Mark{&ab}}, ""},
		{"empty", Chart{Marks: []Mark{Heatmap{}}}, ""},
		{"short X", with(func(m *Heatmap) { m.X = m.X[:1] }), pre + "X has 1 values but Y has 2"},
		{"no X", with(func(m *Heatmap) { m.X = nil }), pre + "X has 0 values but Y has 2"},
		{"long Rows", with(func(m *Heatmap) { m.Rows = Categories{"r", "r", "r"} }), pre + "Rows has 3 values but Y has 2"},
		{"six thresholds", with(func(m *Heatmap) { m.Thresholds = []float64{1, 2, 3, 4, 5, 6} }), ""},
		{"seven thresholds", with(func(m *Heatmap) { m.Thresholds = []float64{1, 2, 3, 4, 5, 6, 7} }), pre + "Thresholds has 7 edges; give 1 to 6"},
		{"descending thresholds", with(func(m *Heatmap) { m.Thresholds = []float64{2, 1} }), pre + "Thresholds [2 1] must be finite and strictly ascending"},
		{"equal thresholds", with(func(m *Heatmap) { m.Thresholds = []float64{1, 1} }), pre + "Thresholds [1 1] must be finite and strictly ascending"},
		{"NaN threshold", with(func(m *Heatmap) { m.Thresholds = []float64{nan} }), pre + "Thresholds [NaN] must be finite and strictly ascending"},
		// A name is text, not a format.
		{"percent signs", Chart{Marks: []Mark{Heatmap{Name: "CPU % %d", X: Categories{"a"}, Y: []float64{1, 2}}}}, `hyperplot: mark 0 (Heatmap "CPU % %d"): X has 1 values but Y has 2`},
		{"empty column", with(func(m *Heatmap) { m.X = Categories{"a", ""} }), pre + "X[1] is empty; each column needs a name"},
		{"empty row", with(func(m *Heatmap) { m.Rows = Categories{"", "r"} }), pre + "Rows[0] is empty; each row needs a name"},
		{"cell twice", with(func(m *Heatmap) { m.X = Categories{"a", "a"} }), pre + `the cell in row "r" and column "a" appears more than once`},
		{"cell twice once cleaned", with(func(m *Heatmap) { m.X = Categories{"a\xfe", "a\xff"} }), pre + "the cell in row \"r\" and column \"a\ufffd\" appears more than once"},
		{"one name for a row and a column", with(func(m *Heatmap) { m.Rows = Categories{"a", "a"} }), ""},
		{"at the cap", count(40, 50), ""},
		{"past the cap", count(3, 667), `hyperplot: mark 0 (Heatmap "Latency"): 3 rows by 667 columns are 2001 cells, more than 2000`},
		// The cap counts the grid, not the data: a sparse grid is as large.
		{"past the cap, sparse", Chart{Marks: []Mark{Heatmap{X: numbered(50), Rows: numbered(50), Y: ones(50)}}}, "hyperplot: mark 0 (Heatmap): 50 rows by 50 columns are 2500 cells, more than 2000"},
		{"missing values", with(func(m *Heatmap) { m.Y = []float64{nan, math.Inf(-1)} }), ""},
		{"huge values", with(func(m *Heatmap) { m.Y = []float64{-1e300, 1e300} }), ""},
		{"with a line", Chart{Marks: []Mark{ab, line}}, `hyperplot: mark 1 (Line "l") cannot share a chart with mark 0 (Heatmap "n")` + alone},
		{"after a line", Chart{Marks: []Mark{line, &ab}}, `hyperplot: mark 1 (Heatmap "n") cannot share a chart with mark 0 (Line "l")` + alone},
		{"two", Chart{Marks: []Mark{ab, ab}}, `hyperplot: mark 1 (Heatmap "n") cannot share a chart with mark 0 (Heatmap "n")` + alone},
		{"with a rule", Chart{Marks: []Mark{ab, RuleY{Y: 1}}}, `hyperplot: mark 1 (RuleY) cannot share a chart with mark 0 (Heatmap "n")` + alone},
		{"after a pie", Chart{Marks: []Mark{Pie{Name: "p"}, ab}}, `hyperplot: mark 1 (Heatmap "n") cannot share a chart with mark 0 (Pie "p"): a Pie is drawn alone`},
		{"unprintable format", Chart{Y: Axis{Format: func(float64) string { return "\x00\xfe<" }}, Marks: []Mark{Heatmap{X: ab.X, Rows: ab.Rows, Y: ab.Y, ShowValues: true}}}, ""},
		{"log axes", Chart{X: Axis{Log: true}, Y: Axis{Log: true}, Marks: []Mark{ab}}, ""},
		{"tiny", Chart{Width: 50, Height: 50, Marks: []Mark{ab}}, ""},
		{"huge type", Chart{TypeSizes: TypeSizes{DirectLabel: 96, Tick: 96}, Marks: []Mark{ab}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := tt.c.Render()
			switch {
			case tt.want == "" && err != nil:
				t.Fatalf("Render: %v", err)
			case tt.want != "" && (err == nil || err.Error() != tt.want):
				t.Fatalf("error %v\nwant  %q", err, tt.want)
			}
			table, terr := tt.c.Table()
			if (terr == nil) != (err == nil) {
				t.Errorf("Table: %v, Render: %v", terr, err)
			}
			if err == nil {
				assertSpec(t, tt.name, b, []byte(table))
			}
		})
	}
}

// legendLabels returns the texts of a chart's legend, in order.
func legendLabels(root *xnode) string {
	var s []string
	for _, n := range query(root, "text.hp-legend-label") {
		s = append(s, n.text())
	}
	return strings.Join(s, "|")
}

// TestHeatmapRows checks what the rows, titles, legend, table and
// description say of zero, negative, equal and missing values, and the
// steps they are in.
func TestHeatmapRows(t *testing.T) {
	for _, tt := range []struct {
		name   string
		c      *Chart
		rows   []string // ky|k class: reading
		table  []string // the texts of each table row's cells
		legend string
		desc   string
	}{
		{
			// The cells come in no order, and one of the grid's is not there.
			"thresholds", &Chart{Title: "T", Y: Axis{Unit: " ms"}, Marks: []Mark{Heatmap{
				Name: "p95", X: Categories{"am", "pm", "eve", "pm", "am"}, Rows: Categories{"Mon", "Mon", "Mon", "Tue", "Tue"},
				Y: []float64{0, 10, 20, nan, -5}, Thresholds: []float64{0, 10},
			}}},
			[]string{
				"Mon|am hp-q4: Mon, am: p95 0 ms", "Mon|pm hp-q7: Mon, pm: p95 10 ms", "Mon|eve hp-q7: Mon, eve: p95 20 ms",
				"Tue|am hp-q1: Tue, am: p95 −5 ms", "Tue|pm hp-nodata: Tue, pm: p95 no data", "Tue|eve hp-nodata: Tue, eve: p95 no data",
			},
			[]string{"|am|pm|eve", "Mon|0 ms|10 ms|20 ms", "Tue|−5 ms|– no data|– no data"},
			"p95|< 0 ms|0–10 ms|≥ 10 ms|No data",
			"Heatmap of p95: 2 rows (Mon to Tue) by 3 columns (am to eve). Values −5 ms to 20 ms in 3 steps. Highest: 20 ms at Mon, eve; 10 ms at Mon, pm; 0 ms at Mon, am. 2 cells have no data.",
		},
		{
			"five round steps", &Chart{Title: "T", Marks: []Mark{Heatmap{
				Name: "n", X: Categories{"1", "2", "3", "4", "5"}, Rows: Categories{"r", "r", "r", "r", "r"}, Y: []float64{0, 25, 50, 75, 99},
			}}},
			[]string{
				"r|1 hp-q1: r, 1: n 0", "r|2 hp-q2: r, 2: n 25", "r|3 hp-q4: r, 3: n 50", "r|4 hp-q6: r, 4: n 75", "r|5 hp-q7: r, 5: n 99",
			},
			[]string{"|1|2|3|4|5", "r|0|25|50|75|99"},
			"n|< 20|20–40|40–60|60–80|≥ 80",
			"Heatmap of n: 1 row (r) by 5 columns (1 to 5). Values 0 to 99 in 5 steps. Highest: 99 at r, 5; 75 at r, 4; 50 at r, 3.",
		},
		{
			// The steps of a fixed domain do not move with the data.
			"steps of a domain", &Chart{Title: "T", Y: Axis{Domain: [2]float64{0, 100}}, Marks: []Mark{Heatmap{
				Name: "n", X: Categories{"a", "b"}, Rows: Categories{"r", "r"}, Y: []float64{1, 2},
			}}},
			[]string{"r|a hp-q1: r, a: n 1", "r|b hp-q1: r, b: n 2"},
			[]string{"|a|b", "r|1|2"},
			"n|< 20|20–40|40–60|60–80|≥ 80",
			"Heatmap of n: 1 row (r) by 2 columns (a to b). Values 1 to 2 in 5 steps. Highest: 2 at r, b; 1 at r, a.",
		},
		{
			// As NiceThresholds has it: the one value, in the lowest step.
			"equal values", &Chart{Title: "T", Y: Axis{Label: "Errors"}, Marks: []Mark{Heatmap{
				X: Categories{"a", "a"}, Rows: Categories{"r", "s"}, Y: []float64{7, 7},
			}}},
			[]string{"r|a hp-q1: r, a: Errors 7", "s|a hp-q1: s, a: Errors 7"},
			[]string{"|a", "r|7", "s|7"},
			"Errors|< 8|8–10|10–12|12–14|≥ 14",
			"Heatmap of Errors: 2 rows (r to s) by 1 column (a). Values 7 to 7 in 5 steps. Highest: 7 at r, a; 7 at s, a.",
		},
		{
			"no value", &Chart{Title: "T", Marks: []Mark{Heatmap{X: Categories{"a"}, Rows: Categories{"r"}, Y: []float64{nan}}}},
			[]string{"r|a hp-nodata: r, a: no data"},
			[]string{"|a", "r|– no data"},
			"No data",
			"Heatmap: 1 row (r) by 1 column (a). No data.",
		},
		{
			"no cells", &Chart{Title: "T", Marks: []Mark{Heatmap{Name: "n"}}}, nil,
			[]string{"Row|n"},
			"n", "Heatmap of n. No data.",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root, tips, table := bubbleDOM(t, tt.c)
			var rows []string
			for i, r := range tips.Rows {
				ky, err := strconv.Unquote(string(r.KY))
				if err != nil {
					t.Fatal(err)
				}
				at := query(root, `[data-hp-i="`+strconv.Itoa(i)+`"]`)
				if len(at) != 1 {
					t.Fatalf("%d targets of row %d", len(at), i)
				}
				rows = append(rows, ky+"|"+*r.K+" "+strings.TrimPrefix(at[0].get("class"), "hp-cell ")+": "+rowReading(r))
			}
			if a, b := strings.Join(rows, "\n"), strings.Join(tt.rows, "\n"); a != b {
				t.Errorf("rows\n%s\nwant\n%s", a, b)
			}
			var cells []string
			for _, tr := range query(table, "tr") {
				var row []string
				for _, c := range tr.elements() {
					row = append(row, c.text())
				}
				cells = append(cells, strings.Join(row, "|"))
			}
			if a, b := strings.Join(cells, "\n"), strings.Join(tt.table, "\n"); a != b {
				t.Errorf("table\n%s\nwant\n%s", a, b)
			}
			if got := legendLabels(root); got != tt.legend {
				t.Errorf("legend %q, want %q", got, tt.legend)
			}
			if got := query(root, "desc")[0].text(); got != tt.desc {
				t.Errorf("description\n%s\nwant\n%s", got, tt.desc)
			}
		})
	}
}

// TestHeatmapWire checks the parts of the wire that only a grid has, and
// the keys behind its ids: a cell's is the hash of k, U+001F and ky, a table
// row's that of ky alone, so both stay while columns, rows or their order
// change.
func TestHeatmapWire(t *testing.T) {
	c := &Chart{ID: "h", Title: "T", Marks: []Mark{grid(Categories{"Mon", "Tue"}, Categories{"a", "b", "c"}, func(r, c int) float64 { return float64(r + c) })}}
	b := mustRender(t, c)
	for _, want := range []string{`{"mode":"el","cols":3,"pts":`, ` data-hp-x="band"`} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("the chart lacks %s", want)
		}
	}
	if bytes.Contains(b, []byte("data-hp-y")) {
		t.Error("a heatmap has a data-hp-y")
	}
	root, _, table := bubbleDOM(t, c)
	if got := query(root, `[data-hp-i="4"]`)[0].get("id"); got != "h-e-"+hash8("b\x1fTue") {
		t.Errorf("cell id %q", got)
	}
	if got := query(table, "tbody > tr")[1].get("id"); got != "h-r-"+hash8("Tue") {
		t.Errorf("table row id %q", got)
	}
	// The other marks in mode el have no cols, and no data-hp-x.
	for _, o := range []*Chart{pieMutationChart(), treemapMutationChart(), bandsChart()} {
		if b := mustRender(t, o); bytes.Contains(b, []byte(`"cols"`)) || bytes.Contains(b, []byte("data-hp-x")) {
			t.Errorf("%s has cols or data-hp-x", o.ID)
		}
	}
	// Joined keys that are one string still get ids of their own (bubbleDOM
	// reports an id used twice).
	bubbleDOM(t, &Chart{Title: "T", Marks: []Mark{Heatmap{X: Categories{"a\x1fb", "a"}, Rows: Categories{"c", "b\x1fc"}, Y: []float64{1, 2}}}})
}

// cellBox returns the rectangle a cell's path draws.
func cellBox(t *testing.T, d string) (b box) {
	t.Helper()
	b.x0, b.y0, b.x1, b.y1 = boxOf(t, d)
	return b
}

// TestHeatmapLayout checks that the cells tile the plot exactly, edge to
// edge, that each anchor is inside its cell, that a cell without data takes
// the pointer over its whole box, and that the outline of one lies over its
// neighbors.
func TestHeatmapLayout(t *testing.T) {
	for _, n := range [][2]int{{1, 1}, {1, 24}, {7, 24}, {31, 7}, {40, 50}} {
		for _, w := range []float64{60, 320, 777.7} {
			nr, nc := n[0], n[1]
			c := &Chart{Title: "T", Width: w, Marks: []Mark{grid(numbered(nr), numbered(nc), func(r, c int) float64 {
				if (r+c)%5 == 3 {
					return nan
				}
				return float64(r * c)
			})}}
			root, tips, _ := bubbleDOM(t, c)
			var plot box
			ps := strings.Fields(root.get("data-hp-plot"))
			for i, f := range []*float64{&plot.x0, &plot.y0, &plot.x1, &plot.y1} {
				v, err := strconv.ParseFloat(ps[i], 64)
				if err != nil {
					t.Fatal(err)
				}
				*f = v
			}
			cells := make([]box, nr*nc)
			last := false // whether a cell without data came
			for _, e := range query(root, "path.hp-cell") {
				i, err := strconv.Atoi(e.get("data-hp-i"))
				if err != nil {
					t.Fatal(err)
				}
				d, slash, _ := strings.Cut(e.get("d"), "Z")
				cells[i] = cellBox(t, d+"Z")
				nodata := e.hasClass("hp-nodata")
				if nodata != (slash != "") || nodata != (e.get("pointer-events") == "all") || last && !nodata {
					t.Fatalf("cell %d: class %q, d %q, pointer-events %q", i, e.get("class"), e.get("d"), e.get("pointer-events"))
				}
				last = nodata
			}
			for i, b := range cells {
				r, col := i/nc, i%nc
				left, top := plot.x0, plot.y0
				if col > 0 {
					left = cells[i-1].x1
				}
				if r > 0 {
					top = cells[i-nc].y1
				}
				if b.x0 != left || b.y0 != top || b.x1 <= b.x0 || b.y1 <= b.y0 ||
					col == nc-1 && b.x1 != plot.x1 || r == nr-1 && b.y1 != plot.y1 {
					t.Fatalf("%d × %d at %g: cell %d is %v in plot %v", nr, nc, w, i, b, plot)
				}
				if p := tips.Pts[i]; p[0] <= b.x0 || p[0] >= b.x1 || p[1] <= b.y0 || p[1] >= b.y1 {
					t.Fatalf("%d × %d at %g: anchor %v is not in cell %v", nr, nc, w, p, b)
				}
			}
			// Without a Height a row is a target of 24 px or more.
			if h := (plot.y1 - plot.y0) / float64(nr); h < 24-0.01 {
				t.Errorf("%d × %d at %g: rows of %.2f px", nr, nc, w, h)
			}
		}
	}
}

// TestHeatmapLabels checks the values printed in the cells: all of them, in
// their cells, or none; never one for a cell without data; and none without
// ShowValues.
func TestHeatmapLabels(t *testing.T) {
	rows, cols := Categories{"Mon", "Tue", "Wed"}, numbered(12)
	m := grid(rows, cols, func(r, c int) float64 { return []float64{0, -12, 1250, nan, 7.5}[(r+c)%5] })
	shown := 0
	for _, show := range []bool{false, true} {
		for w := 100.0; w <= 900; w += 50 {
			m.ShowValues = show
			c := &Chart{Title: "T", Width: w, Height: 200, Marks: []Mark{m}}
			root, _, _ := bubbleDOM(t, c)
			labels := query(root, "g.hp-labels > text.hp-cell-label")
			if len(labels) == 0 {
				if show && w > 700 {
					t.Errorf("no values printed at %g px", w)
				}
				continue
			}
			if !show {
				t.Fatal("values are printed without ShowValues")
			}
			shown++
			filled := query(root, "path.hp-cell[fill-opacity]")
			if len(labels) != len(filled) {
				t.Fatalf("at %g px: %d labels for %d cells with a value", w, len(labels), len(filled))
			}
			for i, l := range labels {
				b := cellBox(t, filled[i].get("d"))
				x, y := attrF(t, l, "x"), attrF(t, l, "y")
				if half := textwidth.Width(l.text(), defaultFontSize) / 2; x-half < b.x0 || x+half > b.x1 || y-6 < b.y0 || y+6 > b.y1 {
					t.Errorf("at %g px: %q at (%g, %g) is not inside %v", w, l.text(), x, y, b)
				}
				q := strings.TrimPrefix(filled[i].get("class"), "hp-cell ")
				if !l.hasClass(q) {
					t.Errorf("label %q has class %q in a cell of class %s", l.text(), l.get("class"), q)
				}
			}
		}
	}
	if shown < 3 {
		t.Errorf("values were printed at %d widths: the test checks too little", shown)
	}
	// Too low a row prints none either.
	m.ShowValues = true
	root, _, _ := bubbleDOM(t, &Chart{Title: "T", Width: 900, Height: 80, Marks: []Mark{m}})
	if n := len(query(root, "text.hp-cell-label")); n != 0 {
		t.Errorf("%d values in rows too low for them", n)
	}
}

// TestHeatmapNamesOnAPhone draws long names at a phone's width: the rows'
// names are cut, or wrapped, so that the grid keeps at least half of the
// chart, whole names stay in the rows and the table, and no two column
// labels overlap.
func TestHeatmapNamesOnAPhone(t *testing.T) {
	rows := Categories{"Payments and billing reconciliation service", "データベースのバックアップと復元", strings.Repeat("W", 200), "x"}
	cols := Categories{"North America (East)", "Europe, the Middle East and Africa", "Asia-Pacific", "South America", "Everywhere else, combined"}
	for _, wrap := range []bool{false, true} {
		c := &Chart{Title: "T", Width: 320, X: Axis{WrapLabels: wrap}, Marks: []Mark{grid(rows, cols, func(r, c int) float64 { return float64(r * c) })}}
		root, tips, table := bubbleDOM(t, c)
		var l, r float64
		if ps := strings.Fields(root.get("data-hp-plot")); true {
			l, _ = strconv.ParseFloat(ps[0], 64)
			r, _ = strconv.ParseFloat(ps[2], 64)
		}
		if r-l < 160 {
			t.Errorf("wrap %v: the grid is %.1f px wide of 320", wrap, r-l)
		}
		for _, n := range query(root, "g.hp-axis-y text.hp-tick") {
			// A label ends at its x; its lines are tspans when wrapped.
			lines := []string{n.text()}
			if ts := query(n, "tspan"); len(ts) > 0 {
				lines = lines[:0]
				for _, s := range ts {
					lines = append(lines, s.text())
				}
			}
			for _, s := range lines {
				if x := attrF(t, n, "x") - textwidth.Width(s, 12); x < -0.5 {
					t.Errorf("wrap %v: row label %q begins at %.1f", wrap, s, x)
				}
			}
		}
		if got := *tips.Rows[0].K; got != cols[0] {
			t.Errorf("k %q", got)
		}
		if got := query(table, `th[scope="row"]`)[2].text(); got != rows[2] {
			t.Errorf("the table names row 2 %q", got)
		}
		if got := query(table, "thead th")[1].text(); got != cols[1] {
			t.Errorf("the table names column 1 %q", got)
		}
	}
}

// TestHeatmapLiveData checks that no value decides whether a chart renders
// or how its cells lie, and that ids stay while a column comes and a row
// goes.
func TestHeatmapLiveData(t *testing.T) {
	rows, cols := numbered(3), numbered(4)
	paths := ""
	for _, v := range []float64{0, 1, -1, 1e300, -1e300, 5e-324, nan, math.Inf(1)} {
		r := rand.New(rand.NewPCG(1, 2))
		root, _, _ := bubbleDOM(t, &Chart{Title: "T", Width: 400, Height: 200, Marks: []Mark{grid(rows, cols, func(int, int) float64 {
			if r.IntN(2) == 0 {
				return v
			}
			return 3
		})}})
		var ds [12]string
		for _, e := range query(root, "path.hp-cell") {
			i, _ := strconv.Atoi(e.get("data-hp-i"))
			d, _, _ := strings.Cut(e.get("d"), "Z")
			ds[i] = e.get("id") + d
		}
		got := strings.Join(ds[:], "\n")
		// The height is fixed, so only the legend's rows can move the grid;
		// ids must not change at all.
		if paths == "" {
			paths = got
		}
		for i, p := range strings.Split(paths, "\n") {
			if a, b, _ := strings.Cut(ds[i], "M"); !strings.HasPrefix(p, a) {
				t.Fatalf("value %g: cell %d has id %s (%s), before %s", v, i, a, b, p)
			}
		}
	}
	ids := func(rows, cols Categories) map[string]bool {
		root, _, _ := bubbleDOM(t, &Chart{ID: "h", Title: "T", Marks: []Mark{grid(rows, cols, func(r, c int) float64 { return float64(r + c) })}})
		m := map[string]bool{}
		for _, e := range query(root, "path.hp-cell") {
			m[e.get("id")] = true
		}
		return m
	}
	before, after := ids(Categories{"a", "b", "c"}, cols), ids(Categories{"b", "c"}, append(Categories{"new"}, cols...))
	kept := 0
	for id := range after {
		if before[id] {
			kept++
		}
	}
	if kept != 8 {
		t.Errorf("%d of the 8 cells that stay keep their id", kept)
	}
}

// TestHeatmapSize records what a grid weighs, at the cap and as a week of
// hours (docs/DESIGN.md quotes both), and that the cap meets the spec.
func TestHeatmapSize(t *testing.T) {
	for _, tt := range []struct {
		c   *Chart
		max int
	}{{weekOfHours(), 60_000}, {heatmapAtCap(), 620_000}} {
		b := mustRender(t, tt.c)
		table := mustTable(t, tt.c)
		assertSpec(t, tt.c.Title, b, []byte(table))
		t.Logf("%s: %d bytes of SVG, %d of table", tt.c.Title, len(b), len(table))
		if len(b) > tt.max {
			t.Errorf("%s: %d bytes of SVG, want at most %d", tt.c.Title, len(b), tt.max)
		}
	}
}

// weekOfHours is a heatmap of 7 days by 24 hours.
func weekOfHours() *Chart {
	days := Categories{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	hours := make(Categories, 24)
	for h := range hours {
		hours[h] = strconv.Itoa(h/10) + strconv.Itoa(h%10)
	}
	return &Chart{Title: "A week of hours", Y: Axis{Unit: " ms"}, Marks: []Mark{grid(days, hours, func(r, c int) float64 {
		return math.Round(40 + 30*math.Sin(float64(c)/4) + 5*float64(r))
	})}}
}

// heatmapAtCap is a heatmap of 2,000 cells, 40 rows of 50.
func heatmapAtCap() *Chart {
	r := rand.New(rand.NewPCG(7, 8))
	return &Chart{Title: "At the cap", Width: 1000, Marks: []Mark{grid(numbered(40), numbered(50), func(int, int) float64 {
		return math.Round(1000*r.Float64()) / 10
	})}}
}

// FuzzHeatmap renders heatmaps of arbitrary data and holds every one that
// renders to the wire spec; a value, however odd, must not decide whether
// it does.
func FuzzHeatmap(f *testing.F) {
	f.Add("Latency", "a", 1.0, 2.0, 3.0, uint8(12), uint16(0))
	f.Add("", "x", math.NaN(), math.Inf(1), -1.0, uint8(6), uint16(1))
	f.Add("<b>&\"", "\x00\r\n\x1f", 1e300, 5e-324, 0.0, uint8(33), uint16(2|8))
	f.Add("n", "日本", 1e-9, 1.0, 1e9, uint8(250), uint16(3|16|32))
	f.Add("n", "x\xfe", 0.0, 0.0, 0.0, uint8(1), uint16(64|4))
	f.Fuzz(func(t *testing.T, name, cat string, a, b, c float64, n uint8, opt uint16) {
		vals := [5]float64{a, b, c, a / 7, b / 1000}
		ch := &Chart{
			Title: name, Standalone: opt&8 != 0, ShowTitle: opt&16 != 0,
			Width: 50 + float64(opt%700), Height: float64(opt >> 4 % 400),
			X: Axis{Label: cat, WrapLabels: opt&32 != 0}, Y: Axis{Unit: name, Label: cat},
		}
		if ch.Height > 0 {
			ch.Height += 50
		}
		m := Heatmap{Name: name, ShowValues: opt&4 != 0}
		w := 1 + int(opt&3)*5
		for i := range int(n) {
			if i%7 == 3 {
				continue // a cell that is not given
			}
			m.X = append(m.X, cat+strconv.Itoa(i%w))
			m.Rows = append(m.Rows, strconv.Itoa(i/w)+cat)
			m.Y = append(m.Y, vals[i%5])
		}
		if opt&128 != 0 {
			ch.Y.Format = func(float64) string { return cat }
		}
		if opt&64 != 0 {
			ch.FontSize = 4 + float64(opt>>7%93)
		}
		same := *ch
		ch.Marks = []Mark{m}
		m.Y = ones(len(m.Y))
		same.Marks = []Mark{m}
		out, err := ch.Render()
		if _, err2 := same.Render(); (err == nil) != (err2 == nil) {
			t.Fatalf("%v, but all ones: %v", err, err2)
		}
		if err != nil {
			return
		}
		table, err := ch.Table()
		if err != nil {
			t.Fatalf("Table failed where Render succeeded: %v", err)
		}
		if _, err := parseSVG(out); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if v := checkSpec(out, []byte(table)); len(v) > 0 {
			t.Fatalf("spec violations:\n%s\n%s\n%s", strings.Join(v, "\n"), out, table)
		}
	})
}
