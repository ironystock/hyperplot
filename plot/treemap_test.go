package plot

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/ironystock/hyperplot/internal/textwidth"
)

func TestTreemapValidation(t *testing.T) {
	ab := Treemap{Name: "n", X: Categories{"a", "b"}, Y: []float64{1, 2}}
	with := func(f func(*Treemap)) Chart {
		m := ab
		f(&m)
		return Chart{Marks: []Mark{m}}
	}
	groups := func(n int, m Treemap) Chart {
		var c Chart
		for i := range n {
			m.Name = "g" + strconv.Itoa(i)
			c.Marks = append(c.Marks, m)
		}
		return c
	}
	line := Line{Name: "l", X: Floats{1}, Y: []float64{1}}
	const (
		pre   = `hyperplot: mark 0 (Treemap "n"): `
		alone = ": a Treemap shares one only with other Treemaps"
	)
	tests := []struct {
		name string
		c    Chart
		want string // "" for no error
	}{
		{"plain", with(func(*Treemap) {}), ""},
		{"pointer", Chart{Marks: []Mark{&ab, &Treemap{Name: "m"}}}, ""},
		{"empty", Chart{Marks: []Mark{Treemap{}}}, ""},
		{"lengths", with(func(m *Treemap) { m.Y = m.Y[:1] }), pre + "X has 2 values but Y has 1"},
		{"slot range", with(func(m *Treemap) { m.Slot = 9 }), pre + "Slot 9 is outside 1–8 (0 picks one)"},
		{"slot negative", with(func(m *Treemap) { m.Slot = -1 }), pre + "Slot -1 is outside 1–8 (0 picks one)"},
		{"slot twice", Chart{Marks: []Mark{Treemap{Name: "a", Slot: 3}, Treemap{Name: "b"}, Treemap{Name: "c", Slot: 3}}}, `hyperplot: mark 0 (Treemap "a") and mark 2 (Treemap "c") are both pinned to Slot 3`},
		{"class", with(func(m *Treemap) { m.Class = "hp-x" }), pre + `Class name "hp-x" is reserved (hp and hp-* are hyperplot's)`},
		{"repeated leaf", with(func(m *Treemap) { m.X = Categories{"a", "a"} }), pre + `category "a" appears more than once`},
		{"leaf repeated once cleaned", with(func(m *Treemap) { m.X = Categories{"a\xfe", "a\xff"} }), pre + "category \"a\ufffd\" appears more than once"},
		{"one leaf name in two groups", Chart{Marks: []Mark{ab, Treemap{Name: "m", X: ab.X, Y: ab.Y}}}, ""},
		{"unnamed among several", Chart{Marks: []Mark{ab, Treemap{X: ab.X, Y: ab.Y}}}, "hyperplot: mark 1 (Treemap): a chart with several Treemap marks needs a Name on each"},
		{"one name twice", Chart{Marks: []Mark{ab, Treemap{Name: "m"}, ab}}, `hyperplot: mark 2 (Treemap "n"): mark 0 (Treemap "n") has the same Name; each group needs its own`},
		{"one name twice once cleaned", Chart{Marks: []Mark{Treemap{Name: "\xfe"}, Treemap{Name: "\xff"}}}, `hyperplot: mark 1 (Treemap "\xff"): mark 0 (Treemap "\xfe") has the same Name; each group needs its own`},
		{"eight groups", groups(8, ab), ""},
		{"nine groups", groups(9, ab), ErrTooManySeries.Error() + " (the chart has 9)"},
		{"at the cap", groups(5, Treemap{X: numbered(100), Y: ones(100)}), ""},
		{"too many leaves", groups(6, Treemap{X: numbered(84), Y: ones(84)}), "hyperplot: a treemap of 504 leaves; at most 500 can be drawn, so sum the smallest into one"},
		{"negative and missing sizes", with(func(m *Treemap) { m.Y = []float64{-1, nan} }), ""},
		{"huge sizes", with(func(m *Treemap) { m.Y = []float64{1e300, 1e300} }), ""},
		{"with a line", Chart{Marks: []Mark{ab, line}}, `hyperplot: mark 1 (Line "l") cannot share a chart with mark 0 (Treemap "n")` + alone},
		{"after a line", Chart{Marks: []Mark{line, &ab}}, `hyperplot: mark 1 (Treemap "n") cannot share a chart with mark 0 (Line "l")` + alone},
		{"two and a rule", Chart{Marks: []Mark{ab, Treemap{Name: "m"}, RuleY{Y: 1}}}, `hyperplot: mark 2 (RuleY) cannot share a chart with mark 0 (Treemap "n")` + alone},
		{"with a pie", Chart{Marks: []Mark{ab, Pie{Name: "p"}}}, `hyperplot: mark 1 (Pie "p") cannot share a chart with mark 0 (Treemap "n")` + alone},
		{"with a funnel", Chart{Marks: []Mark{ab, Funnel{Name: "f"}}}, `hyperplot: mark 1 (Funnel "f") cannot share a chart with mark 0 (Treemap "n")` + alone},
		{"after a funnel", Chart{Marks: []Mark{Funnel{Name: "f"}, ab}}, `hyperplot: mark 1 (Treemap "n") cannot share a chart with mark 0 (Funnel "f"): a Funnel is drawn alone`},
		{"after a pie", Chart{Marks: []Mark{Pie{Name: "p"}, ab}}, `hyperplot: mark 1 (Treemap "n") cannot share a chart with mark 0 (Pie "p"): a Pie is drawn alone`},
		{"log axes", Chart{X: Axis{Log: true}, Y: Axis{Log: true}, Marks: []Mark{ab}}, ""},
		{"tiny", Chart{Width: 50, Height: 50, Marks: []Mark{ab, Treemap{Name: "m", X: ab.X, Y: ab.Y}}}, ""},
		{"huge type", Chart{TypeSizes: TypeSizes{DirectLabel: 96}, Marks: []Mark{ab}}, ""},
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
			if tt.name == "nine groups" && !errors.Is(err, ErrTooManySeries) {
				t.Errorf("%v is not ErrTooManySeries", err)
			}
		})
	}
}

// numbered returns n distinct categories.
func numbered(n int) Categories {
	c := make(Categories, n)
	for i := range c {
		c[i] = "Leaf " + strconv.Itoa(i+1)
	}
	return c
}

// TestSquarify pins the layout, which other servers must match where a
// fixture looks: the example of the paper (its figure 4), the direction of
// a row in a square, and sizes of 0.
func TestSquarify(t *testing.T) {
	near := func(got, want []box) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			g, w := got[i], want[i]
			for _, d := range []float64{g.x0 - w.x0, g.y0 - w.y0, g.x1 - w.x1, g.y1 - w.y1} {
				if math.Abs(d) > 1e-9 {
					return false
				}
			}
		}
		return true
	}
	const third = 7.0 / 3
	for _, tt := range []struct {
		name  string
		sizes []float64
		r     box
		want  []box
	}{
		{"the paper's", []float64{6, 6, 4, 3, 2, 2, 1}, box{0, 0, 6, 4}, []box{
			{0, 0, 3, 2},
			{0, 2, 3, 4},
			{3, 0, 3 + 12.0/7, third},
			{3 + 12.0/7, 0, 6, third},
			{3, third, 4.2, 4},
			{4.2, third, 5.4, 4},
			{5.4, third, 6, 4},
		}},
		{"nothing", nil, box{0, 0, 6, 4}, nil},
		{"one", []float64{3}, box{1, 2, 6, 4}, []box{{1, 2, 6, 4}}},
		{"all zero", []float64{0, 0}, box{1, 2, 7, 4}, []box{{4, 3, 4, 3}, {4, 3, 4, 3}}},
		{"zeros around", []float64{0, 3, 0, 1, 0}, box{0, 0, 10, 4}, []box{
			{0, 0, 7.5, 0},
			{0, 0, 7.5, 4},
			{0, 4, 7.5, 4},
			{7.5, 0, 10, 4},
			{10, 0, 10, 4},
		}},
		{"no width", []float64{1, 1}, box{3, 0, 3, 4}, []box{{3, 0, 3, 4}, {3, 0, 3, 4}}},
		{"no height", []float64{1, 1}, box{0, 3, 4, 3}, []box{{0, 3, 4, 3}, {0, 3, 4, 3}}},
	} {
		if got := squarify(tt.sizes, tt.r); !near(got, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestSquarifyTies checks that a tie keeps the row open: two equal sizes
// in a square have a worst aspect ratio of 2 whether they share a column or
// not. Noise in the last digits, which a live total or another platform's
// rounding brings, must not change that.
func TestSquarifyTies(t *testing.T) {
	for _, y := range [][]float64{{1, 1}, {1, 1 + 1e-12}, {1 + 1e-12, 1}, {0.1 + 0.2, 0.3}, {0.3, 0.1 + 0.2}} {
		got := squarify(y, box{0, 0, 100, 100})
		if a := got[0].round(); a != (box{0, 0, 100, 50}) {
			t.Errorf("%v: the first box is %v, want the upper half", y, a)
		}
	}
	// A difference that shows does close it.
	if a := squarify([]float64{1.1, 1}, box{0, 0, 100, 100})[0]; a.y1 != 100 {
		t.Errorf("1.1 and 1: the first box is %v, want a full column", a)
	}
	// Equal sizes make a grid of equal tiles.
	for _, n := range []int{4, 9, 16, 25} {
		side := 120 / math.Sqrt(float64(n))
		for i, b := range squarify(ones(n), box{0, 0, 120, 120}) {
			if math.Abs(b.x1-b.x0-side) > 1e-9 || math.Abs(b.y1-b.y0-side) > 1e-9 {
				t.Errorf("%d equal sizes: tile %d is %v, want a square of %v", n, i, b, side)
			}
		}
	}
}

// TestSquarifyFills checks random layouts: every box has its share of the
// area, they stay inside, and they neither overlap nor leave gaps (their
// areas sum to the whole, and touching edges are the same value).
func TestSquarifyFills(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 9))
	for range 400 {
		at := box{8, 30.5, 8 + 40 + r.Float64()*900, 30.5 + 40 + r.Float64()*500}
		sizes := make([]float64, 1+r.IntN(60))
		total := 0.0
		for i := range sizes {
			switch r.IntN(6) {
			case 0: // stays 0
			case 1:
				sizes[i] = math.Exp(-20 * r.Float64()) // very uneven
			default:
				sizes[i] = r.Float64()
			}
			total += sizes[i]
		}
		if total == 0 {
			continue
		}
		whole := (at.x1 - at.x0) * (at.y1 - at.y0)
		boxes := squarify(sizes, at)
		sum := 0.0
		for i, b := range boxes {
			if b.x0 < at.x0 || b.y0 < at.y0 || b.x1 > at.x1 || b.y1 > at.y1 || b.x0 > b.x1 || b.y0 > b.y1 {
				t.Fatalf("%v: box %d is %v, outside %v", sizes, i, b, at)
			}
			area := (b.x1 - b.x0) * (b.y1 - b.y0)
			if want := whole * sizes[i] / total; math.Abs(area-want) > 1e-6*whole {
				t.Fatalf("%v: box %d has area %v, want %v", sizes, i, area, want)
			}
			sum += area
			for j := range i {
				if a := boxes[j]; math.Min(a.x1, b.x1)-math.Max(a.x0, b.x0) > 1e-9 && math.Min(a.y1, b.y1)-math.Max(a.y0, b.y0) > 1e-9 {
					t.Fatalf("%v: boxes %d %v and %d %v overlap", sizes, j, a, i, b)
				}
			}
		}
		if math.Abs(sum-whole) > 1e-6*whole {
			t.Fatalf("%v: the boxes cover %v of %v", sizes, sum, whole)
		}
	}
}

func groupedTreemap() *Chart {
	return &Chart{
		ID: "tm", Title: "Spend", Width: 400, Height: 240,
		Marks: []Mark{
			Treemap{Name: "Cloud", X: Categories{"Compute", "Storage", "Other", "DNS"}, Y: []float64{450, 200, 50, 0.01}},
			Treemap{Name: "People", X: Categories{"Salaries", "Other"}, Y: []float64{240, nan}, Class: "people"},
		},
		Y: Axis{Label: "Spend", Unit: "K"},
	}
}

// TestTreemapRows checks what the rows, titles, table and description of a
// grouped and of a flat treemap say, and their order, which is the
// keyboard's: groups in mark order, leaves in X's.
func TestTreemapRows(t *testing.T) {
	for _, tt := range []struct {
		name  string
		c     *Chart
		rows  []string // ky|k: reading
		table []string // the text of the head's, body's and foot's cells
		desc  string
	}{
		{
			"grouped", groupedTreemap(),
			[]string{
				"Cloud|Compute: Cloud, Compute: Spend 450K; Share 47.9%; Of group 64.3%",
				"Cloud|Storage: Cloud, Storage: Spend 200K; Share 21.3%; Of group 28.6%",
				"Cloud|Other: Cloud, Other: Spend 50K; Share 5.3%; Of group 7.1%",
				"Cloud|DNS: Cloud, DNS: Spend 0.01K; Share <0.1%; Of group <0.1%",
				"People|Salaries: People, Salaries: Spend 240K; Share 25.5%; Of group 100%",
				"People|Other: People, Other: Spend no data",
			},
			[]string{
				"Group|Item|Spend|Share|Of group",
				"Cloud|Compute|450K|47.9%|64.3%", "Cloud|Storage|200K|21.3%|28.6%", "Cloud|Other|50K|5.3%|7.1%", "Cloud|DNS|0.01K|<0.1%|<0.1%",
				"People|Salaries|240K|25.5%|100%", "People|Other|– no data|– no data|– no data",
				"Total|940K|100%|",
			},
			"Treemap of Spend: 6 items in 2 groups: Cloud 74.5%, People 25.5%. Total 940K. 1 item is too small to draw; the table lists every item. 1 item with no data.",
		},
		{
			"flat", &Chart{Title: "T", X: Axis{Label: "Service"}, Marks: []Mark{Treemap{Name: "Cost", X: Categories{"a", "", "c"}, Y: []float64{1, 3, 0}}}},
			[]string{"|a: a: Cost 1; Share 25%", "|: Item 2: Cost 3; Share 75%", "|c: c: Cost 0; Share 0%"},
			[]string{"Service|Cost|Share", "a|1|25%", "Item 2|3|75%", "c|0|0%", "Total|4|100%"},
			"Treemap of Cost: 3 items, the largest Item 2 with 75%. Total 4. 1 item is too small to draw; the table lists every item.",
		},
		{
			"nothing", &Chart{Title: "T", Marks: []Mark{Treemap{Name: "g", X: Categories{"a"}, Y: []float64{0}}, Treemap{Name: "h", X: Categories{"a"}, Y: []float64{-1}}}},
			[]string{"g|a: g, a: 0", "h|a: h, a: no data"},
			[]string{"Group|Item|Value|Share|Of group", "g|a|0|– no data|– no data", "h|a|– no data|– no data|– no data"},
			"Treemap: 2 items in 2 groups: g, h. No data.",
		},
		{
			"no leaves", &Chart{Title: "T", Marks: []Mark{Treemap{Name: "g"}}}, nil,
			[]string{"Item|g|Share"},
			"Treemap. No data.",
		},
	} {
		root, tips, table := bubbleDOM(t, tt.c)
		var rows []string
		for _, r := range tips.Rows {
			ky := ""
			if r.KY != nil {
				ky, _ = strconv.Unquote(string(r.KY))
			}
			rows = append(rows, ky+"|"+*r.K+": "+rowReading(r))
		}
		if a, b := strings.Join(rows, "\n"), strings.Join(tt.rows, "\n"); a != b {
			t.Errorf("%s: rows\n%s\nwant\n%s", tt.name, a, b)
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
			t.Errorf("%s: table\n%s\nwant\n%s", tt.name, a, b)
		}
		if got := query(root, "desc")[0].text(); got != tt.desc {
			t.Errorf("%s: description\n%s\nwant\n%s", tt.name, got, tt.desc)
		}
	}
}

// TestTreemapKeys checks the keys behind the ids: a tile's and its table
// row's are the hash of k, U+001F and ky when the chart has groups, and of
// k alone without; two rows whose joined keys are one string still get ids
// of their own.
func TestTreemapKeys(t *testing.T) {
	root, _, table := bubbleDOM(t, groupedTreemap())
	want := "tm-e-" + hash8("Compute\x1fCloud")
	if got := query(root, `[data-hp-i="0"]`)[0].get("id"); got != want {
		t.Errorf("tile id %q, want %q", got, want)
	}
	if got := query(table, "tbody > tr")[2].get("id"); got != "tm-r-"+hash8("Other\x1fCloud") {
		t.Errorf("table row id %q", got)
	}
	flat := &Chart{ID: "tm", Title: "T", Marks: []Mark{Treemap{X: Categories{"Compute"}, Y: []float64{1}}}}
	root, tips, _ := bubbleDOM(t, flat)
	if got := query(root, `[data-hp-i="0"]`)[0].get("id"); got != "tm-e-"+hash8("Compute") || tips.Rows[0].KY != nil {
		t.Errorf("flat tile id %q, ky %s", got, tips.Rows[0].KY)
	}
	if got := query(root, "g.hp-series")[0]; got.get("data-hp-series") != "Series 1" || got.get("id") != "tm-s-"+hash8("#0") {
		t.Errorf("unnamed group %q %q", got.get("data-hp-series"), got.get("id"))
	}
	// assertSpec, in bubbleDOM, reports an id used twice.
	bubbleDOM(t, &Chart{ID: "tm", Title: "T", Marks: []Mark{
		Treemap{Name: "c", X: Categories{"a\x1fb"}, Y: []float64{1}},
		Treemap{Name: "b\x1fc", X: Categories{"a"}, Y: []float64{1}},
	}})
}

// TestTreemapLiveData checks that no value of the data can make a chart
// fail that rendered with others, that every anchor stays in the plot, and
// that groups keep their slots, keys and order while sizes change or run
// out.
func TestTreemapLiveData(t *testing.T) {
	x := numbered(6)
	groupsWere := ""
	for _, y := range [][]float64{
		{1, 2, 3, 4, 5, 6},
		{0, 0, 0, 0, 0, 0},
		{nan, nan, nan, nan, nan, nan},
		{1e300, 1e300, 1e300, 1e300, 1e300, 1e300},
		{5e-324, 0, 0, 0, 0, 0},
		{1, 1e-9, 1e-9, 1e-9, 1e-9, 1e-9},
		{1e300, 5e-324, 1, 1e-300, 0, 1e300},
		{-1, 5, math.Inf(1), 2, 2, 1e301},
		{0, 0, 0, 0, 0, 1},
		{0, 0, 0, 1, 0, 0},
	} {
		for _, size := range [][2]float64{{640, 320}, {50, 50}, {60, 900}, {900, 60}} {
			c := &Chart{ID: "p", Width: size[0], Height: size[1], Marks: []Mark{
				Treemap{Name: "a", X: x[:3], Y: y[:3]}, Treemap{Name: "b", X: x[3:], Y: y[3:]}, Treemap{Name: "c"},
			}}
			root, tips, _ := bubbleDOM(t, c)
			var gs []string
			for _, g := range query(root, "g.hp-series") {
				gs = append(gs, g.get("id")+" "+g.get("class"))
			}
			if got := strings.Join(gs, ", "); groupsWere == "" {
				groupsWere = got
			} else if got != groupsWere {
				t.Errorf("%v: groups %s, were %s", y, got, groupsWere)
			}
			if len(tips.Rows) != 6 || len(tips.Pts) != 6 {
				t.Errorf("%v: %d rows, %d anchors", y, len(tips.Rows), len(tips.Pts))
			}
			for _, n := range query(root, "path.hp-tile") {
				if b := tileBox(t, n); b.x1-b.x0 < minTile || b.y1-b.y0 < minTile {
					t.Errorf("%v at %v: a tile of %v", y, size, b)
				}
			}
		}
	}
}

// TestTreemapEmptyOutline checks that a treemap with nothing to draw
// outlines the whole box its tiles would fill, however many groups it has.
func TestTreemapEmptyOutline(t *testing.T) {
	x := Categories{"a"}
	for name, marks := range map[string][]Mark{
		"flat":      {Treemap{X: x, Y: []float64{0}}},
		"grouped":   {Treemap{Name: "g", X: x, Y: []float64{0}}, Treemap{Name: "h", X: x, Y: []float64{nan}}},
		"no leaves": {Treemap{Name: "g"}, Treemap{Name: "h"}, Treemap{Name: "i"}},
	} {
		root, _, _ := bubbleDOM(t, &Chart{ID: "p", Width: 300, Height: 200, Marks: marks})
		var x0, y0, x1, y1 float64
		if _, err := fmt.Sscan(root.get("data-hp-plot"), &x0, &y0, &x1, &y1); err != nil {
			t.Fatal(err)
		}
		lines := query(root, "g.hp-grid > path")
		if len(lines) != 1 {
			t.Fatalf("%s: %d outlines, want 1", name, len(lines))
		}
		if got, want := tileBox(t, lines[0]), (box{x0, y0, x1, y1}); got != want {
			t.Errorf("%s: outline %v, want the plot %v", name, got, want)
		}
	}
}

// tileBox reads a tile's box back from its path.
func tileBox(t *testing.T, n *xnode) box {
	t.Helper()
	var b box
	var back float64
	d := strings.NewReplacer("M", "", "H", " ", "V", " ", "Z", "", ",", " ").Replace(n.get("d"))
	if _, err := fmt.Sscan(d, &b.x0, &b.y0, &b.x1, &b.y1, &back); err != nil || back != b.x0 {
		t.Fatalf("path %q is not a rectangle: %v", n.get("d"), err)
	}
	return b
}

// TestTreemapLabels checks every label drawn against its tile: it stays
// inside, no two touch, a cut one keeps three letters, and only tiles
// without room go without. Long, hostile and wide names are cut or
// dropped, never spilled.
func TestTreemapLabels(t *testing.T) {
	names := Categories{
		"Compute", `<script>alert("x")</script> & 'more'`, strings.Repeat("W", 400), "データベースのバックアップ", "a",
		"\u202eright to left", "e\u0301\u0301\u0301", "line\r\nbreak\x00", "\U0001F600\U0001F600\U0001F600\U0001F600", "", "it", "DNS",
	}
	r := rand.New(rand.NewPCG(4, 2))
	drawn, cut := 0, 0
	for i := range 120 {
		f := []float64{0, 9, 20}[i%3]
		c := &Chart{ID: "t", Title: "T", Width: 80 + r.Float64()*700, Height: 60 + r.Float64()*400, TypeSizes: TypeSizes{DirectLabel: f}}
		if f == 0 {
			f = defaultFontSize
		}
		for g := range 1 + i%4 {
			m := Treemap{Name: names[(i+g)%len(names)] + strconv.Itoa(g), X: names}
			for range names {
				m.Y = append(m.Y, math.Exp(4*r.Float64()))
			}
			c.Marks = append(c.Marks, m)
		}
		root, _, _ := bubbleDOM(t, c)
		var tiles, boxes []box
		for _, n := range query(root, "path.hp-tile") {
			tiles = append(tiles, tileBox(t, n))
		}
		for _, g := range query(root, "path.hp-group") {
			tiles = append(tiles, tileBox(t, g)) // a group's name is inside its border
		}
		for _, n := range query(root, "g.hp-labels > text") {
			s, size := n.text(), f
			if n.hasClass("hp-group-label") {
				size *= boldWidth
			} else if !n.hasClass("hp-tile-label") {
				t.Fatalf("a label of class %q", n.get("class"))
			}
			x, err := strconv.ParseFloat(n.get("x"), 64)
			if err != nil {
				t.Fatal(err)
			}
			y, err := strconv.ParseFloat(n.get("y"), 64)
			if err != nil {
				t.Fatal(err)
			}
			b := box{x, y - f/2, x + textwidth.Width(s, size) - 0.01, y + f/2}
			inside := false
			for _, tl := range tiles {
				inside = inside || b.x0 >= tl.x0 && b.x1 <= tl.x1 && b.y0 >= tl.y0 && b.y1 <= tl.y1
			}
			if !inside {
				t.Fatalf("label %q at %v is inside no tile", s, b)
			}
			for _, o := range boxes {
				if b.overlaps(o) {
					t.Fatalf("label %q at %v touches the one at %v", s, b, o)
				}
			}
			boxes = append(boxes, b)
			drawn++
			if strings.HasSuffix(s, "…") {
				cut++
				if len([]rune(s)) < minLetter+1 {
					t.Errorf("label %q keeps fewer than %d letters", s, minLetter)
				}
			}
		}
	}
	if drawn < 500 || cut < 50 {
		t.Errorf("%d labels, %d cut: the test checks too little", drawn, cut)
	}
}

// TestTreemapLabelContrast measures the names on the tiles, in every slot
// of every palette, on the wash as the browser blends it: 4.5:1 for the
// ink they have. The secondary ink of other labels would fail, which is
// why these have a rule of their own.
func TestTreemapLabelContrast(t *testing.T) {
	const wash = 0.3
	chart := string(mustRender(t, groupedTreemap()))
	if n := strings.Count(chart, `fill-opacity="0.3"`); n != strings.Count(chart, "hp-tile\"") {
		t.Errorf("%d washes at 0.3 for %d tiles", n, strings.Count(chart, "hp-tile\""))
	}
	css := DefaultTheme().CSS()
	if !strings.Contains(css, ".hp .hp-tile-label,.hp .hp-group-label{fill:var(--hp-text);stroke:none}") ||
		strings.Contains(css, ".hp-tile{fill") {
		t.Error("the stylesheet does not ink the labels, or sets the tiles' fill")
	}
	mutedFails := 0
	for _, pl := range palettes() {
		bg, text, muted := hexRGB(t, pl.p.Surface), hexRGB(t, pl.p.Text), hexRGB(t, pl.p.TextMuted)
		for i, s := range pl.p.Series {
			c := hexRGB(t, s)
			var tile [3]float64
			for k := range tile {
				tile[k] = bg[k]*(1-wash) + c[k]*wash
			}
			if r := contrastRatio(text, tile); r < 4.5 {
				t.Errorf("%s %s, slot %d: a label has %.2f:1, want 4.5:1", pl.theme, pl.mode, i+1, r)
			}
			if contrastRatio(muted, tile) < 4.5 {
				mutedFails++
			}
		}
	}
	if mutedFails == 0 {
		t.Error("the secondary ink passes everywhere: the labels need no rule of their own")
	}
}

// TestTreemapSize records what a chart at the cap weighs (DESIGN.md quotes
// it) and that its many tiny tiles meet the spec.
func TestTreemapSize(t *testing.T) {
	c := treemapAtCap()
	b := mustRender(t, c)
	table, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	assertSpec(t, "cap", b, []byte(table))
	t.Logf("500 leaves in 8 groups: %d bytes of SVG, %d of table", len(b), len(table))
	if len(b) > 200_000 {
		t.Errorf("%d bytes of SVG", len(b))
	}
}

// treemapAtCap returns a chart of 500 leaves in 8 groups, of very uneven
// sizes.
func treemapAtCap() *Chart {
	r := rand.New(rand.NewPCG(5, 6))
	c := &Chart{Title: "At the cap", Width: 800, Height: 480, Y: Axis{Label: "Spend"}}
	left := maxLeaves
	for i := range maxSeries {
		n := left / (maxSeries - i)
		left -= n
		m := Treemap{Name: "Group " + strconv.Itoa(i+1), X: numbered(n)}
		for range n {
			m.Y = append(m.Y, math.Round(1000*math.Exp(5*r.Float64()))/1000)
		}
		c.Marks = append(c.Marks, m)
	}
	return c
}

// FuzzTreemap renders treemaps of arbitrary data and holds every one that
// renders to the wire spec; a size, however odd, must not decide whether
// it does.
func FuzzTreemap(f *testing.F) {
	f.Add("Cloud", "a", 1.0, 2.0, 3.0, uint8(4), uint16(0))
	f.Add("", "", math.NaN(), math.Inf(1), -1.0, uint8(6), uint16(1))
	f.Add("<b>&\"", "\x00\r\n\x1f", 1e300, 5e-324, 0.0, uint8(33), uint16(2|8))
	f.Add("n", "日本", 1e-9, 1.0, 1e9, uint8(250), uint16(3|16|32))
	f.Add("n", "x\xfe", 0.0, 0.0, 0.0, uint8(1), uint16(64))
	f.Fuzz(func(t *testing.T, name, cat string, a, b, c float64, n uint8, opt uint16) {
		vals := [5]float64{a, b, c, a / 7, b / 1000}
		ch := &Chart{
			Title: name, Standalone: opt&8 != 0, ShowTitle: opt&16 != 0,
			Width: 50 + float64(opt%700), Height: 50 + float64(opt>>4%400),
			X: Axis{Label: cat}, Y: Axis{Unit: name, Label: cat},
		}
		same := *ch
		for g := range 1 + int(opt&3) {
			m := Treemap{Name: name + strconv.Itoa(g)}
			for i := range int(n) {
				if i%(1+int(opt&3)) != g {
					continue
				}
				m.X = append(m.X, cat+strconv.Itoa(i/2))
				m.Y = append(m.Y, vals[i%5])
			}
			if opt&128 != 0 {
				m.Name = name
			}
			ch.Marks = append(ch.Marks, m)
			m.Y = ones(len(m.Y))
			same.Marks = append(same.Marks, m)
		}
		if opt&32 != 0 {
			ch.Y.Format = func(float64) string { return cat }
		}
		if opt&64 != 0 {
			ch.FontSize = 4 + float64(opt>>7%93)
			same.FontSize = ch.FontSize
		}
		out, err := ch.Render()
		// The same chart with other sizes fails or renders alike.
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
