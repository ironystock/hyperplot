package plot

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// testHeat returns a heat map of shots on the rink: counts in 10 ft cells
// from BinXY over deterministic shots crowding the right-hand net, five
// steps from NiceThresholds, the shots themselves pinned to slot 1 over
// the cells, the ice under them and the rink's lines over them
// (Shape.Over).
func testHeat(id string) *Chart {
	var xs, ys []float64
	r := uint32(7)
	next := func(k uint32) float64 {
		r = r*1664525 + 1013904223
		return float64(r >> 16 % k)
	}
	for range 60 {
		// Nearer the net (89, 0) more often: x from 40 to 88, y within
		// ±(6 + a third of the distance from the net).
		x := 88 - next(49)
		w := 6 + (89-x)/3
		y := math.Round((next(201)/100-1)*w*2) / 2
		xs, ys = append(xs, x), append(ys, y)
	}
	for range 12 {
		xs, ys = append(xs, -90+next(60)), append(ys, next(71)-35)
	}
	counts := BinXY(xs, ys, -100, -45, 10, 20, 9)
	var marks []Mark
	var over []Mark
	for _, m := range testRink() {
		s := m.(Shape)
		if s.Class == "ice" {
			marks = append(marks, s)
			continue
		}
		s.Over = true
		over = append(over, s)
	}
	marks = append(marks,
		Cells{
			Name: "Shot count", X0: -100, Y0: -45, Size: 10, Cols: 20,
			Values: counts, Thresholds: NiceThresholds(counts, 5),
		},
		Dot{Name: "Shots", Slot: 1, X: Floats(xs), Y: ys, Radius: 2},
	)
	return &Chart{
		ID: id, Title: "Shots", EqualScale: true,
		X:     Axis{Domain: [2]float64{-100, 100}, Hide: true, NoLine: true},
		Y:     Axis{Domain: [2]float64{-42.5, 42.5}, Hide: true, NoGrid: true},
		Marks: append(marks, over...),
	}
}

// cellsChart returns a chart of the given Cells alone, 240 × 120, over a
// linear x from 0 to 20.
func cellsChart(c Cells, more ...Mark) *Chart {
	return &Chart{
		ID: "cl", Width: 240, Height: 120, X: Axis{Domain: [2]float64{0, 20}},
		Marks: append([]Mark{c}, more...),
	}
}

func TestCellsValidation(t *testing.T) {
	ok := Cells{Name: "h", Size: 5, Cols: 2, Values: []float64{1, 2, 3, 4}, Thresholds: []float64{2}}
	with := func(f func(*Cells)) Cells {
		c := ok
		f(&c)
		return c
	}
	tests := []struct {
		name  string
		chart *Chart
		want  string // "" for no error
	}{
		{"valid", cellsChart(ok), ""},
		{"no values", cellsChart(with(func(c *Cells) { c.Values = nil })), ""},
		{"missing values", cellsChart(with(func(c *Cells) { c.Values = []float64{nan, math.Inf(1), math.Inf(-1), 2e300} })), ""},
		{"zero size", cellsChart(with(func(c *Cells) { c.Size = 0 })), `hyperplot: mark 0 (Cells "h"): Size 0 must be finite and positive`},
		{"negative size", cellsChart(with(func(c *Cells) { c.Size = -1 })), "Size -1 must be"},
		{"NaN size", cellsChart(with(func(c *Cells) { c.Size = nan })), "Size NaN must be"},
		{"infinite size", cellsChart(with(func(c *Cells) { c.Size = math.Inf(1) })), "Size +Inf must be"},
		{"missing corner", cellsChart(with(func(c *Cells) { c.X0 = nan })), "X0 NaN and Y0 0 must be finite"},
		{"far edge too far", cellsChart(with(func(c *Cells) { c.X0, c.Size = 0, 9e299 })), "far edges"},
		{"no columns", cellsChart(with(func(c *Cells) { c.Cols = 0 })), "Cols 0 must be at least 1"},
		{"part of a row", cellsChart(with(func(c *Cells) { c.Values = []float64{1, 2, 3} })), "Values has 3 values, not a whole number of rows of Cols 2"},
		{"too many cells", cellsChart(with(func(c *Cells) { c.Cols, c.Values = 50, make([]float64, 2050) })), "the grid has 2050 cells, more than 2000"},
		{"no thresholds", cellsChart(with(func(c *Cells) { c.Thresholds = nil })), "Thresholds has 0 edges; give 1 to 6"},
		{"seven thresholds", cellsChart(with(func(c *Cells) { c.Thresholds = []float64{1, 2, 3, 4, 5, 6, 7} })), "Thresholds has 7 edges"},
		{"thresholds out of order", cellsChart(with(func(c *Cells) { c.Thresholds = []float64{2, 1} })), "Thresholds [2 1] must be finite and strictly ascending"},
		{"repeated threshold", cellsChart(with(func(c *Cells) { c.Thresholds = []float64{1, 1} })), "strictly ascending"},
		{"NaN threshold", cellsChart(with(func(c *Cells) { c.Thresholds = []float64{nan} })), "strictly ascending"},
		{"headings", cellsChart(with(func(c *Cells) { c.Headings = []string{"a"} })), "Headings has 1 values but Values has 4"},
		{"texts", cellsChart(with(func(c *Cells) { c.Texts = []string{"a", "b", "c", "d", "e"} })), "Texts has 5 values but Values has 4"},
		{"bad class", cellsChart(with(func(c *Cells) { c.Class = "hp-x" })), "Class name \"hp-x\" is reserved"},
		{"slot", cellsChart(with(func(c *Cells) { c.Slot = 9 })), "Slot 9 is outside 1–8"},
		{
			"domain edge inside a column",
			cellsChart(with(func(c *Cells) { c.X0, c.Cols, c.Values = 2, 6, make([]float64, 6) })),
			"X.Domain edge 20 cuts through a column of cells",
		},
		{"domain edge on a grid line", cellsChart(with(func(c *Cells) { c.X0, c.Cols, c.Values = -5, 6, make([]float64, 6) })), ""},
		{"grid inside the domain", cellsChart(with(func(c *Cells) { c.X0 = 3 })), ""},
		{"with dots and annotations", cellsChart(ok, Dot{Name: "d", X: Floats{1}, Y: []float64{1}}, RuleX{X: Floats{2}},
			RuleY{Y: 1}, SpanX{From: Floats{1}, To: Floats{2}}, SpanY{From: 1, To: 2}, Shape{Figures: []Figure{ShapeLine(0, 0, 1, 1)}}), ""},
		{
			"with a line", cellsChart(ok, Line{Name: "l", X: Floats{1}, Y: []float64{1}}),
			`hyperplot: mark 1 (Line "l") cannot share a chart with mark 0 (Cells "h"): Cells share a chart only with dots and annotations`,
		},
		{
			"after an area", &Chart{X: Axis{Domain: [2]float64{0, 20}}, Marks: []Mark{Area{Name: "a", X: Floats{1}, Y: []float64{1}}, ok}},
			`hyperplot: mark 1 (Cells "h") cannot share a chart with mark 0 (Area "a")`,
		},
		{"two", cellsChart(ok, with(func(c *Cells) { c.Name = "g" })), `hyperplot: mark 1 (Cells "g"): a chart holds at most one Cells`},
		{"with time dots", cellsChart(ok, Dot{Name: "d", X: Times{t0}, Y: []float64{1}}), "all marks in a chart must use one kind"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.chart.Render()
			switch {
			case tt.want == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.want != "" && err == nil:
				t.Fatalf("no error, want %q", tt.want)
			case tt.want != "" && !strings.Contains(err.Error(), tt.want):
				t.Fatalf("error %q, want %q", err, tt.want)
			}
			if err != nil && !strings.HasPrefix(err.Error(), "hyperplot: ") {
				t.Errorf("error %q lacks the hyperplot: prefix", err)
			}
		})
	}
}

// TestCellsSteps checks the step of a value among the thresholds (an edge
// belongs to the step above it) and W10's table from steps to ramp
// classes, for every number of steps.
func TestCellsSteps(t *testing.T) {
	want := map[int][]int8{
		2: {2, 6}, 3: {1, 4, 7}, 4: {1, 3, 5, 7}, 5: {1, 2, 4, 6, 7}, 6: {1, 2, 3, 5, 6, 7}, 7: {1, 2, 3, 4, 5, 6, 7},
	}
	for n := 2; n <= 7; n++ {
		g := &cellGrid{}
		for i := 1; i < n; i++ {
			g.edges = append(g.edges, float64(10*i))
		}
		var got []int8
		for i := range n {
			// Just below an edge, then on it: the edge starts the next step.
			v := float64(10 * i)
			if i > 0 && g.step(math.Nextafter(v, 0)) != i {
				t.Errorf("%d steps: %v is in step %d, want %d", n, math.Nextafter(v, 0), g.step(math.Nextafter(v, 0)), i)
			}
			if s := g.step(v); s != i+1 {
				t.Errorf("%d steps: %v is in step %d, want %d", n, v, s, i+1)
			}
			got = append(got, g.class(v))
		}
		if g.step(-1e300) != 1 || g.step(1e300) != n {
			t.Errorf("%d steps: the ends are not in steps 1 and %d", n, n)
		}
		if !slices.Equal(got, want[n]) {
			t.Errorf("%d steps: classes %v, want %v", n, got, want[n])
		}
	}
}

// TestCellsOutput checks the cells' markup: one path per drawn cell in
// row-major order, its class and fallback opacity, its id keyed by its
// center, its native title, and nothing for a missing value.
func TestCellsOutput(t *testing.T) {
	c := cellsChart(Cells{
		Name: "h", Size: 5, Cols: 2, Values: []float64{0, 7, nan, 3}, Thresholds: []float64{2, 5},
		Texts: []string{"", "seven", "", ""},
	})
	b := mustRender(t, c)
	cells := regexp.MustCompile(`<path id="cl-c-[0-9a-f]{8}-([0-9a-f]{8})" class="hp-cell (hp-q\d)" d="([^"]*)" fill="currentColor" fill-opacity="([^"]*)"><title>([^<]*)</title></path>`).FindAllStringSubmatch(string(b), -1)
	if len(cells) != 3 {
		t.Fatalf("want 3 cells, got %d:\n%s", len(cells), b)
	}
	for i, w := range []struct{ key, class, opacity, title string }{
		{hash8("2.5/2.5"), "hp-q1", "0.15", "h · 0–5, 0–5: 0"},
		{hash8("7.5/2.5"), "hp-q7", "1", "h · 5–10, 0–5: seven"},
		{hash8("7.5/7.5"), "hp-q4", "0.55", "h · 5–10, 5–10: 3"},
	} {
		got := cells[i]
		if got[1] != w.key || got[2] != w.class || got[4] != w.opacity || got[5] != w.title {
			t.Errorf("cell %d: key %s, %s, opacity %s, title %q; want %s, %s, %s, %q", i, got[1], got[2], got[4], got[5], w.key, w.class, w.opacity, w.title)
		}
		if !regexp.MustCompile(`^M[^A-Z]+H[^A-Z]+V[^A-Z]+H[^A-Z]+Z$`).MatchString(got[3]) {
			t.Errorf("cell %d: d %q is not M H V H Z", i, got[3])
		}
	}
	if v := checkSpec(b, nil); len(v) > 0 {
		t.Error(v)
	}
}

// TestCellIDsStable checks that a cell keeps its id while other cells
// empty or fill: the key is its center, not its place among drawn cells.
func TestCellIDsStable(t *testing.T) {
	ids := func(vals []float64) []string {
		b := mustRender(t, cellsChart(Cells{Name: "h", Size: 5, Cols: 2, Values: vals, Thresholds: []float64{2}}))
		return regexp.MustCompile(`id="(cl-c-[^"]*)"`).FindAllString(string(b), -1)
	}
	all := ids([]float64{1, 2, 3, 4})
	some := ids([]float64{nan, 2, nan, 4})
	if len(all) != 4 || len(some) != 2 || some[0] != all[1] || some[1] != all[3] {
		t.Errorf("ids changed as cells emptied:\n%v\n%v", all, some)
	}
}

// TestCellsHover checks the cells' metadata: mode xy, one row per drawn
// cell inside the x domain at its center, its key the center's x, its
// heading and value, and slot 0, beside the dots' own rows.
func TestCellsHover(t *testing.T) {
	c := &Chart{
		ID: "hv", Width: 240, Height: 120, X: Axis{Domain: [2]float64{0, 10}}, Y: Axis{Domain: [2]float64{0, 10}},
		Marks: []Mark{
			Cells{
				Name: "h", Size: 5, Cols: 3, Values: []float64{1, nan, 9, 4, 5, 6}, Thresholds: []float64{5},
				Headings: []string{"", "", "", "Mid", "", ""}, Format: func(v float64) string { return "n=" + formatValue(v) },
			},
			Dot{Name: "d", Slot: 1, X: Floats{3}, Y: []float64{3}},
		},
	}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	tips := p.tipsXY()
	want := []tipRow{
		{"0–5, 0–5", "2.5", []tipEntry{{0, "h", "n=1", ""}}, "", ""},
		{"Mid", "2.5", []tipEntry{{0, "h", "n=4", ""}}, "", ""},
		{"5–10, 5–10", "7.5", []tipEntry{{0, "h", "n=5", ""}}, "", ""},
		{"3", "3", []tipEntry{{1, "d", "3", ""}}, "", ""},
	}
	if len(tips.rows) != len(want) {
		t.Fatalf("rows %v, want %v", tips.rows, want)
	}
	for i, w := range want {
		g := tips.rows[i]
		if g.t != w.t || g.k != w.k || !slices.Equal(g.v, w.v) {
			t.Errorf("row %d: %v, want %v", i, g, w)
		}
	}
	// The first cell's center, (2.5, 2.5), on the plot.
	if pt, want := tips.pts[0], [2]float64{r2(p.x.lin.Map(2.5)), r2(p.y.Map(2.5))}; pt != want {
		t.Errorf("first point %v, want the cell's center %v", pt, want)
	}
	if p.tipMode() != "xy" {
		t.Errorf("mode %s, want xy", p.tipMode())
	}
}

// TestCellsLegend checks the ramp keys: one per step with its range, the
// step's class and fallback opacity, in place of a series entry, shown by
// LegendAuto even for one series and hidden by LegendHide.
func TestCellsLegend(t *testing.T) {
	cl := Cells{
		Name: "h", Size: 5, Cols: 2, Values: []float64{1, 2, 3, 4}, Thresholds: []float64{0.1, 0.2, 0.4},
		Format: func(v float64) string { return formatValue(v*100) + "%" },
	}
	b := mustRender(t, cellsChart(cl))
	keys := regexp.MustCompile(`<rect class="hp-key (hp-q\d)"[^>]* fill="currentColor" fill-opacity="([^"]*)"/><text class="hp-legend-label"[^>]*>([^<]*)</text>`).FindAllStringSubmatch(string(b), -1)
	want := [][3]string{{"hp-q1", "0.15", "&lt; 10%"}, {"hp-q3", "0.42", "10%–20%"}, {"hp-q5", "0.7", "20%–40%"}, {"hp-q7", "1", "≥ 40%"}}
	if len(keys) != len(want) {
		t.Fatalf("keys %v, want %v", keys, want)
	}
	for i, w := range want {
		if [3]string{keys[i][1], keys[i][2], keys[i][3]} != w {
			t.Errorf("key %d: %v, want %v", i, keys[i][1:], w)
		}
	}
	if strings.Contains(string(b), `hp-key hp-s`) {
		t.Error("the cells' series has a legend entry of its own")
	}
	hidden := cellsChart(cl)
	hidden.Legend = LegendHide
	if strings.Contains(string(mustRender(t, hidden)), "hp-legend") {
		t.Error("LegendHide drew the ramp keys")
	}
}

// TestCellsTableAndDescription checks the point table of a chart of cells
// alone (its heads, rows keyed by the cells' keys, no row outside the x
// domain) and the description's sentence.
func TestCellsTableAndDescription(t *testing.T) {
	c := cellsChart(Cells{Name: "Rate", X0: 10, Size: 5, Cols: 3, Values: []float64{4, nan, 9, 1, 7, 7}, Thresholds: []float64{5}})
	tb, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	s := string(tb)
	if !strings.Contains(s, `<thead><tr><th scope="col">Cell</th><th scope="col">Rate</th></tr></thead>`) {
		t.Errorf("table head:\n%s", s)
	}
	rows := regexp.MustCompile(`<tr id="cl-r-[0-9a-f]{8}-([0-9a-f]{8})"><th scope="row">([^<]*)</th><td>([^<]*)</td></tr>`).FindAllStringSubmatch(s, -1)
	want := [][3]string{{hash8("12.5/2.5"), "10–15, 0–5", "4"}, {hash8("12.5/7.5"), "10–15, 5–10", "1"}, {hash8("17.5/7.5"), "15–20, 5–10", "7"}}
	if len(rows) != len(want) {
		t.Fatalf("rows %v, want %v", rows, want)
	}
	for i, w := range want {
		if [3]string{rows[i][1], rows[i][2], rows[i][3]} != w {
			t.Errorf("row %d: %v, want %v", i, rows[i][1:], w)
		}
	}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	const desc = "Heatmap of Rate. X axis 0 to 20. Y axis 0 to 10. Cells of Rate: 3 cells of 5 by 5 over x 10 to 25 and y 0 to 10; " +
		"values 1 to 7 in 2 steps. Highest: 7 at 15–20, 5–10; 4 at 10–15, 0–5; 1 at 10–15, 5–10."
	if got := p.description(); got != desc {
		t.Errorf("description\n%q, want\n%q", got, desc)
	}
	b := mustRender(t, c)
	if v := checkSpec(b, []byte(tb)); len(v) > 0 {
		t.Error(v)
	}
	empty := cellsChart(Cells{Name: "Rate", Size: 5, Cols: 2, Values: []float64{nan, nan}, Thresholds: []float64{5}})
	if p, _ := newPlan(empty); !strings.HasSuffix(p.description(), "Cells of Rate: none with a value.") {
		t.Errorf("description of empty cells: %q", p.description())
	}
}

// TestOverlay checks g.hp-overlay: written straight after g.hp-marks when
// a Shape has Over (even one that draws nothing), holding those shapes
// only, while g.hp-annot keeps the others and is left out when every
// annotation is an over-shape.
func TestOverlay(t *testing.T) {
	dot := Dot{Name: "d", X: Floats{0, 10}, Y: []float64{0, 10}}
	line := ShapeLine(5, 0, 5, 10)
	tests := []struct {
		name           string
		marks          []Mark
		annot, overlay int // paths in each group, -1 for no group
	}{
		{"under only", []Mark{dot, Shape{Figures: []Figure{line}}}, 1, -1},
		{"over only", []Mark{dot, Shape{Figures: []Figure{line}, Over: true}}, -1, 1},
		{"both", []Mark{dot, Shape{Figures: []Figure{line}, Over: true}, Shape{Figures: []Figure{line}, Fill: true}}, 1, 1},
		{"over, nothing drawn", []Mark{dot, Shape{Figures: []Figure{ShapeCircle(1, 1, 0)}, Over: true}}, -1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := mustRender(t, &Chart{ID: "ov", Width: 240, Height: 120, Marks: tt.marks})
			count := func(class string) int {
				g := regexp.MustCompile(`<g class="` + class + `"[^>]*>(.*?)</g>`).FindSubmatch(b)
				if g == nil {
					return -1
				}
				return strings.Count(string(g[1]), "<path")
			}
			if n := count("hp-annot"); n != tt.annot {
				t.Errorf("g.hp-annot holds %d paths, want %d", n, tt.annot)
			}
			if n := count("hp-overlay"); n != tt.overlay {
				t.Errorf("g.hp-overlay holds %d paths, want %d", n, tt.overlay)
			}
			if tt.overlay >= 0 && !strings.Contains(string(b), `</g></g><g class="hp-overlay" clip-path="url(#ov-clip)" aria-hidden="true">`) {
				t.Errorf("g.hp-overlay is not straight after g.hp-marks:\n%s", b)
			}
			if v := checkSpec(b, nil); len(v) > 0 {
				t.Error(v)
			}
		})
	}
}

func TestBinXY(t *testing.T) {
	tests := []struct {
		name       string
		xs, ys     []float64
		x0, y0, sz float64
		cols, rows int
		want       []float64 // nil for a nil result
	}{
		{"empty", nil, nil, 0, 0, 1, 2, 1, []float64{nan, nan}},
		{"one per cell", []float64{0.5, 1.5}, []float64{0.5, 0.5}, 0, 0, 1, 2, 1, []float64{1, 1}},
		{"edges go up", []float64{1, 1}, []float64{0, 1}, 0, 0, 1, 2, 2, []float64{nan, 1, nan, 1}},
		{"last column and row closed", []float64{2, 2, 0}, []float64{2, 0, 2}, 0, 0, 1, 2, 2, []float64{nan, 1, 1, 1}},
		{"outside and missing skipped", []float64{-0.1, 2.1, nan, math.Inf(1), 1}, []float64{0, 0, 0, 0, -1}, 0, 0, 1, 2, 1, []float64{nan, nan}},
		{"unpaired points ignored", []float64{0.5, 0.5, 0.5}, []float64{0.5}, 0, 0, 1, 1, 1, []float64{1}},
		{"negative corner", []float64{-100, -95, 99.9, 100}, []float64{-42.5, 0, 42.5, 47.5}, -100, -42.5, 5, 40, 18, nil},
		// The grid line 3 is 3 × 0.1 = 0.30000000000000004, as Cells draws
		// it, so 0.3 counts in the column below it.
		{"tenths follow the computed edges", []float64{0.1, 0.2, 0.3}, []float64{0, 0, 0}, 0, 0, 0.1, 4, 1, []float64{nan, 1, 2, nan}},
		{"zero size", []float64{1}, []float64{1}, 0, 0, 0, 1, 1, nil},
		{"NaN size", []float64{1}, []float64{1}, 0, 0, nan, 1, 1, nil},
		{"no columns", []float64{1}, []float64{1}, 0, 0, 1, 0, 1, nil},
		{"no rows", []float64{1}, []float64{1}, 0, 0, 1, 1, 0, nil},
		{"too many cells", nil, nil, 0, 0, 1, 50, 41, nil},
		{"missing corner", nil, nil, nan, 0, 1, 1, 1, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BinXY(tt.xs, tt.ys, tt.x0, tt.y0, tt.sz, tt.cols, tt.rows)
			if tt.name == "negative corner" {
				// Counted where Cells draws them: (-100, -42.5) in the
				// first cell, (-95, 0) on the second column's left edge,
				// (99.9, 42.5) and (100, 47.5) in the last column.
				if len(got) != 40*18 || got[0] != 1 || got[8*40+1] != 1 || got[17*40+39] != 2 {
					t.Errorf("got %v", got)
				}
				return
			}
			if tt.want == nil {
				if got != nil {
					t.Errorf("got %v, want nil", got)
				}
				return
			}
			if !slices.EqualFunc(got, tt.want, func(a, b float64) bool { return a == b || math.IsNaN(a) && math.IsNaN(b) }) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRatio(t *testing.T) {
	tests := []struct {
		name     string
		num, den []float64
		minDen   float64
		want     []float64
	}{
		{"rates", []float64{1, 3}, []float64{4, 12}, 0, []float64{0.25, 0.25}},
		{"no goals is zero", []float64{nan}, []float64{12}, 3, []float64{0}},
		{"below the minimum", []float64{1, 1}, []float64{1, 3}, 3, []float64{nan, 1.0 / 3}},
		{"no shots", []float64{nan, 1}, []float64{nan, 0}, 0, []float64{nan, nan}},
		{"short numerator", []float64{2}, []float64{4, 5}, 0, []float64{0.5, 0}},
		{"infinite numerator", []float64{math.Inf(1)}, []float64{4}, 0, []float64{nan}},
		{"infinite denominator", []float64{1}, []float64{math.Inf(1)}, 0, []float64{nan}},
		{"none", nil, nil, 0, []float64{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Ratio(tt.num, tt.den, tt.minDen)
			if !slices.EqualFunc(got, tt.want, func(a, b float64) bool { return a == b || math.IsNaN(a) && math.IsNaN(b) }) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNiceThresholds(t *testing.T) {
	tests := []struct {
		name   string
		values []float64
		n      int
		want   []float64
	}{
		{"rates", []float64{0, 0.37, 0.12, nan}, 5, []float64{0.1, 0.2, 0.3, 0.4}},
		{"counts", []float64{1, 47, 3}, 5, []float64{10, 20, 30, 40}},
		{"counts in fours", []float64{1, 9}, 4, []float64{2.5, 5, 7.5}},
		{"two steps", []float64{3, 17}, 2, []float64{10}},
		{"seven steps", []float64{0, 1}, 7, []float64{0.2, 0.4, 0.6, 0.8, 1, 1.2}},
		{"negative", []float64{-7, 3}, 5, []float64{-5, -2.5, 0, 2.5}},
		{"one value", []float64{3, 3}, 4, []float64{4, 5, 6}},
		{"zero only", []float64{0}, 2, []float64{0.5}},
		{"step reaches the top", []float64{0, 10}, 2, []float64{5}},
		{"no valid value", []float64{nan, math.Inf(1)}, 5, nil},
		{"one step", []float64{0, 1}, 1, nil},
		{"eight steps", []float64{0, 1}, 8, nil},
		{"edges beyond 1e300", []float64{1e300}, 2, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NiceThresholds(tt.values, tt.n)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			if got != nil {
				// A result is valid as Cells.Thresholds.
				c := cellsChart(Cells{Size: 1, Cols: 1, Values: []float64{1}, Thresholds: got})
				if _, err := c.Render(); err != nil {
					t.Errorf("not valid thresholds: %v", err)
				}
			}
		})
	}
}
