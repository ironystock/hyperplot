package plot

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ironystock/hyperplot/internal/textwidth"
)

func letters(n int) Categories {
	c := make(Categories, n)
	for i := range c {
		c[i] = string(rune('a' + i))
	}
	return c
}

func ones(n int) []float64 {
	y := make([]float64, n)
	for i := range y {
		y[i] = 1
	}
	return y
}

func TestPieValidation(t *testing.T) {
	ab := Pie{Name: "n", X: Categories{"a", "b"}, Y: []float64{1, 2}}
	with := func(f func(*Pie)) Chart {
		p := ab
		f(&p)
		return Chart{Marks: []Mark{p}}
	}
	six := Pie{Name: "n", X: letters(6), Y: ones(6)}
	line := Line{Name: "l", X: Floats{1}, Y: []float64{1}}
	const pre = `hyperplot: mark 0 (Pie "n"): `
	tests := []struct {
		name string
		c    Chart
		want string // "" for no error
	}{
		{"plain", with(func(*Pie) {}), ""},
		{"pointer", Chart{Marks: []Mark{&ab}}, ""},
		{"empty", Chart{Marks: []Mark{Pie{}}}, ""},
		{"empty with an Other", Chart{Marks: []Mark{Pie{Other: "z"}}}, ""},
		{"lengths", with(func(p *Pie) { p.Y = p.Y[:1] }), pre + "X has 2 values but Y has 1"},
		{"slot count", with(func(p *Pie) { p.Slots = []int{1} }), pre + "Slots has 1 values but X has 2"},
		{"slot range", with(func(p *Pie) { p.Slots = []int{0, 9} }), pre + "Slots[1] 9 is outside 1–8 (0 picks one)"},
		{"slot negative", with(func(p *Pie) { p.Slots = []int{-1, 0} }), pre + "Slots[0] -1 is outside 1–8 (0 picks one)"},
		{"slot twice", with(func(p *Pie) { p.Slots = []int{3, 3} }), pre + `categories "a" and "b" are both pinned to slot 3`},
		{"slots partly pinned", with(func(p *Pie) { p.Slots = []int{0, 1} }), ""},
		{"hole NaN", with(func(p *Pie) { p.Hole = nan }), pre + "Hole NaN is outside [0, 0.9]"},
		{"hole negative", with(func(p *Pie) { p.Hole = -0.1 }), pre + "Hole -0.1 is outside [0, 0.9]"},
		{"hole too big", with(func(p *Pie) { p.Hole = 0.91 }), pre + "Hole 0.91 is outside [0, 0.9]"},
		{"hole at the limit", with(func(p *Pie) { p.Hole = 0.9 }), ""},
		{"repeated category", with(func(p *Pie) { p.X = Categories{"a", "a"} }), pre + `category "a" appears more than once`},
		// Two names that differ only in bytes XML cannot carry read alike.
		{"category repeated once cleaned", with(func(p *Pie) { p.X = Categories{"a\xfe", "a\xff"} }), pre + "category \"a\ufffd\" appears more than once"},
		{"unknown Other", with(func(p *Pie) { p.Other = "z" }), pre + `Other "z" is not a category`},
		{"class", with(func(p *Pie) { p.Class = "hp-x" }), pre + `Class name "hp-x" is reserved (hp and hp-* are hyperplot's)`},
		{"too many", with(func(p *Pie) { p.X, p.Y = letters(7), ones(7) }), pre + "7 slices; at most 6, Other included, can be told apart around a ring (fold the rest into Other with Fold)"},
		{"at the cap", with(func(p *Pie) { p.X, p.Y = letters(6), ones(6) }), ""},
		{"no labels, too many", with(func(p *Pie) { p.X, p.Y, p.NoLabels = letters(4), ones(4), true }), pre + "NoLabels needs at most 3 slices, Other included; 4 would be told apart by color alone"},
		{"no labels", with(func(p *Pie) { p.NoLabels = true }), ""},
		{"negative and missing sizes", with(func(p *Pie) { p.Y = []float64{-1, nan} }), ""},
		{"huge sizes", with(func(p *Pie) { p.Y = []float64{1e300, 1e300} }), ""},
		{"with a line", Chart{Marks: []Mark{ab, line}}, `hyperplot: mark 1 (Line "l") cannot share a chart with mark 0 (Pie "n"): a Pie is drawn alone`},
		{"after a line", Chart{Marks: []Mark{line, &ab}}, `hyperplot: mark 1 (Pie "n") cannot share a chart with mark 0 (Line "l"): a Pie is drawn alone`},
		{"with a rule", Chart{Marks: []Mark{ab, RuleY{Y: 1}}}, `hyperplot: mark 1 (RuleY) cannot share a chart with mark 0 (Pie "n"): a Pie is drawn alone`},
		{"with bins", Chart{Marks: []Mark{ab, Bins{Name: "h", Edges: Floats{0, 1}, Y: []float64{1}}}}, `hyperplot: mark 1 (Bins "h") cannot share a chart with mark 0 (Pie "n"): a Pie is drawn alone`},
		{"after bins", Chart{Marks: []Mark{Bins{Name: "h", Edges: Floats{0, 1}, Y: []float64{1}}, ab}}, `hyperplot: mark 1 (Pie "n") cannot share a chart with mark 0 (Bins "h"): a Pie is drawn alone`},
		{"with symbols", Chart{Marks: []Mark{ab, Dot{Name: "d", X: Floats{1}, Y: []float64{1}, Symbol: "x"}}}, `hyperplot: mark 1 (Dot "d") cannot share a chart with mark 0 (Pie "n"): a Pie is drawn alone`},
		{"log axes", Chart{X: Axis{Log: true}, Y: Axis{Log: true}, Marks: []Mark{ab}}, ""},
		{"a log axis with Zero", Chart{Y: Axis{Log: true, Zero: true}, Marks: []Mark{ab}}, "hyperplot: Y axis: Log and Zero cannot both be set"},
		{"two pies", Chart{Marks: []Mark{ab, Pie{Name: "m"}}}, `hyperplot: mark 1 (Pie "m") cannot share a chart with mark 0 (Pie "n"): a Pie is drawn alone`},
		{"nil after a pie", Chart{Marks: []Mark{ab, nil}}, "hyperplot: mark 1 is nil"},
		{"too short", Chart{Height: 80, Marks: []Mark{six}}, pre + "Height 80 is too small for 6 slice labels; at least 84"},
		{"too short standalone", Chart{Height: 100, Standalone: true, Marks: []Mark{six}}, pre + "Height 100 is too small for 6 slice labels; at least 116"},
		{"short without labels", Chart{Height: 50, Marks: []Mark{Pie{Name: "n", X: ab.X, Y: ab.Y, NoLabels: true}}}, ""},
		{"huge type", Chart{TypeSizes: TypeSizes{DirectLabel: 96}, Marks: []Mark{Pie{Name: "n", X: letters(4), Y: ones(4)}}}, pre + "Height 320 is too small for 4 slice labels; at least 392"},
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
			if tt.name == "too many" && !errors.Is(err, ErrTooManySeries) {
				t.Errorf("%v is not ErrTooManySeries", err)
			}
		})
	}
}

// TestPieLiveData checks that no value of the data can make a chart fail
// that rendered with other values, and that the pie keeps its place and
// its groups while they change.
func TestPieLiveData(t *testing.T) {
	plotAttr := ""
	for _, y := range [][]float64{
		{1, 2, 3, 4, 5, 6},
		{0, 0, 0, 0, 0, 0},
		{nan, nan, nan, nan, nan, nan},
		{1e300, 1e300, 1e300, 1e300, 1e300, 1e300},
		{5e-324, 0, 0, 0, 0, 0},
		{1, 1e-9, 1e-9, 1e-9, 1e-9, 1e-9},
		{-1, 5, math.Inf(1), 2, 2, 1e301},
		{1, 0, 0, 0, 0, 0},
		{0, 0, 0, 0, 0, 1},
		{1, 1, 1, 1, 1, 1},
		{1, 0, 1, 0, 1, 0},
	} {
		c := &Chart{ID: "p", Width: 200, Height: 110, Marks: []Mark{Pie{Name: "n", X: letters(6), Y: y, Other: "c"}}}
		root, tips, _ := bubbleDOM(t, c)
		if plotAttr == "" {
			plotAttr = root.get("data-hp-plot")
		} else if got := root.get("data-hp-plot"); got != plotAttr {
			t.Errorf("%v: data-hp-plot %q, was %q", y, got, plotAttr)
		}
		if n := len(query(root, "g.hp-series")); n != 6 {
			t.Errorf("%v: %d groups, want 6", y, n)
		}
		if len(tips.Rows) != 6 || *tips.Rows[5].K != "c" {
			t.Errorf("%v: rows %v, want 6 with Other last", y, tips.Rows)
		}
		if s := string(mustRender(t, c)); strings.Contains(s, "NaN") || strings.Contains(s, "Inf") || strings.Contains(s, "e+") {
			t.Errorf("%v: a number that is no coordinate in\n%s", y, s)
		}
	}
}

// TestPieArcs checks the paths of whole, half and tiny slices.
func TestPieArcs(t *testing.T) {
	path := func(hole float64, y ...float64) []string {
		c := &Chart{ID: "p", Width: 200, Height: 100, Legend: LegendHide, Marks: []Mark{Pie{X: letters(len(y)), Y: y, Hole: hole, NoLabels: true}}}
		root, err := parseDOM(mustRender(t, c))
		if err != nil {
			t.Fatal(err)
		}
		var ds []string
		for _, n := range query(root, "path.hp-slice") {
			ds = append(ds, n.get("d"))
		}
		return ds
	}
	for _, tt := range []struct {
		name string
		got  []string
		want []string
	}{
		{"whole", path(0, 1), []string{"M100,8A42,42,0,0,1,100,92A42,42,0,0,1,100,8Z"}},
		{"whole ring", path(0.5, 1), []string{"M100,8A42,42,0,0,1,100,92A42,42,0,0,1,100,8ZM100,29A21,21,0,0,0,100,71A21,21,0,0,0,100,29Z"}},
		{"halves", path(0, 1, 1), []string{"M100,50L100,8A42,42,0,0,1,100,92Z", "M100,50L100,92A42,42,0,0,1,100,8Z"}},
		{"three quarters", path(0, 3, 1), []string{"M100,50L100,8A42,42,0,1,1,58,50Z", "M100,50L58,50A42,42,0,0,1,100,8Z"}},
		{"ring quarters", path(0.5, 1, 3), []string{"M100,8A42,42,0,0,1,142,50L121,50A21,21,0,0,0,100,29Z", "M142,50A42,42,0,1,1,100,8L100,29A21,21,0,1,0,121,50Z"}},
		{"a zero slice", path(0, 1, 0), []string{"M100,8A42,42,0,0,1,100,92A42,42,0,0,1,100,8Z"}},
		// Under a hundredth of a unit of arc: its ends coincide.
		{"too thin", path(0, 1e9, 1), []string{"M100,8A42,42,0,0,1,100,92A42,42,0,0,1,100,8Z"}},
		// A sliver whose ends part on the rim but not on the hole's smaller
		// circle: the hole is cut out as a whole one.
		{"ring but a sliver", path(0.5, 1e5, 3), []string{"M100,8A42,42,0,1,1,99.99,8ZM100,29A21,21,0,0,0,100,71A21,21,0,0,0,100,29Z", "M99.99,8A42,42,0,0,1,100,8L100,29A21,21,0,0,0,100,29Z"}},
	} {
		if !slices.Equal(tt.got, tt.want) {
			t.Errorf("%s: %q\nwant %q", tt.name, tt.got, tt.want)
		}
	}
}

// TestPieHoleStaysOpen checks that no arc of a slice over half a turn ends
// where it starts, however little is left for the others: a browser skips
// such an arc, which filled the hole.
func TestPieHoleStaysOpen(t *testing.T) {
	arc := regexp.MustCompile(`([-0-9.]+,[-0-9.]+)A[-0-9.]+,[-0-9.]+,0,[01],[01],([-0-9.]+,[-0-9.]+)`)
	for _, hole := range []float64{0.01, 0.1, 0.5, 0.9} {
		for e := 1.0; e < 9; e += 0.05 {
			c := &Chart{Marks: []Mark{Pie{X: letters(2), Y: []float64{math.Pow(10, e), 1}, Hole: hole}}}
			p, err := newPlan(c)
			if err != nil {
				t.Fatal(err)
			}
			d := p.el.rows[0].d
			ms := arc.FindAllStringSubmatch(d, -1)
			if len(ms) < 2 {
				t.Fatalf("hole %v, 1 in 1e%.2f: %d arcs in %s", hole, e, len(ms), d)
			}
			for _, m := range ms {
				if m[1] == m[2] {
					t.Errorf("hole %v, 1 in 1e%.2f: an arc ends where it starts in %s", hole, e, d)
				}
			}
		}
	}
}

// TestPieEntries checks what the rows, the table and the description say.
func TestPieEntries(t *testing.T) {
	c := &Chart{
		ID: "p", X: Axis{Label: "Party"},
		Y:     Axis{Label: "Votes", Unit: " k", Format: func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }},
		Marks: []Mark{Pie{X: Categories{"Rest", "A", "", "B"}, Y: []float64{1, 7, nan, 0.001}, Other: "Rest", Class: "party"}},
	}
	root, tips, table := bubbleDOM(t, c)
	if got, want := rowValues(t, tips), []string{"7.0 k; Share 87.5%", missing, "0.0 k; Share <0.1%", "1.0 k; Share 12.5%"}; !slices.Equal(got, want) {
		t.Errorf("values %q, want %q", got, want)
	}
	var names []string
	for _, g := range query(root, "g.hp-series") {
		names = append(names, g.get("class")+"|"+g.get("data-hp-series"))
	}
	if want := []string{"hp-series hp-s1 party|A", "hp-series hp-s2 party|Series 2", "hp-series hp-s3 party|B", "hp-series hp-s4 hp-neutral party|Rest"}; !slices.Equal(names, want) {
		t.Errorf("groups %q, want %q", names, want)
	}
	// A slice without a name is read by the one its label and legend show.
	if got := *tips.Rows[1].T; got != "Series 2" || *tips.Rows[1].K != "" {
		t.Errorf("unnamed slice: heading %q, key %q", got, *tips.Rows[1].K)
	}
	if got, want := query(root, "desc")[0].text(), "Pie chart of Votes with 4 slices: A 87.5% (7.0 k), Series 2, B <0.1% (0.0 k), Rest 12.5% (1.0 k). Total 8.0 k. 1 slice with no data."; got != want {
		t.Errorf("description %q\nwant        %q", got, want)
	}
	if got := query(table, "thead th")[0].text(); got != "Party" {
		t.Errorf("row heading %q, want Party", got)
	}
	var foot []string
	for _, n := range query(table, "tfoot > tr")[0].elements() {
		foot = append(foot, n.name+" "+n.text())
	}
	if want := []string{"th Total", "td 8.0 k", "td 100%"}; !slices.Equal(foot, want) {
		t.Errorf("total row %q, want %q", foot, want)
	}
}

func TestShareText(t *testing.T) {
	for _, tt := range []struct {
		v    float64
		want string
	}{
		{0, "0%"},
		{1, "100%"},
		{0.45, "45%"},
		{0.125, "12.5%"},
		{1.0 / 3, "33.3%"},
		{1e-9, "<0.1%"},
		{0.0005, "0.1%"},
		{0.9995, ">99.9%"},
		{1 - 1e-9, ">99.9%"},
		{0.9994, "99.9%"},
	} {
		if got := shareText(tt.v); got != tt.want {
			t.Errorf("shareText(%v) = %q, want %q", tt.v, got, tt.want)
		}
	}
}

func TestFold(t *testing.T) {
	x := Categories{"a", "b", "c", "d"}
	tests := []struct {
		name  string
		x     Categories
		y     []float64
		keep  int
		wantX Categories
		wantY []float64
	}{
		{"largest, in order", x, []float64{1, 5, 2, 9}, 2, Categories{"b", "d", "rest"}, []float64{5, 9, 3}},
		{"nothing to fold", x, []float64{1, 5, 2, 9}, 4, Categories{"a", "b", "c", "d", "rest"}, []float64{1, 5, 2, 9, 0}},
		{"keep past the end", x[:1], []float64{1}, 9, Categories{"a", "rest"}, []float64{1, 0}},
		{"keep none", x, []float64{1, 5, 2, 9}, 0, Categories{"rest"}, []float64{17}},
		{"keep negative", x, []float64{1, 5, 2, 9}, -1, Categories{"rest"}, []float64{17}},
		{"ties keep the earlier", x, []float64{1, 1, 1, 1}, 2, Categories{"a", "b", "rest"}, []float64{1, 1, 2}},
		{"missing last", x, []float64{nan, 5, -2, 0}, 2, Categories{"b", "d", "rest"}, []float64{5, 0, 0}},
		{"missing kept in room", x[:2], []float64{nan, 5}, 2, Categories{"a", "b", "rest"}, []float64{nan, 5, 0}},
		{"already a rest", Categories{"rest", "b", "c"}, []float64{9, 1, 2}, 1, Categories{"c", "rest"}, []float64{2, 10}},
		{"empty", nil, nil, 3, nil, nil},
		{"lengths differ", x, []float64{1}, 3, x, []float64{1}},
	}
	for _, tt := range tests {
		inX, inY := slices.Clone(tt.x), slices.Clone(tt.y)
		gx, gy := Fold(tt.x, tt.y, tt.keep, "rest")
		same := func(a, b float64) bool { return a == b || a != a && b != b }
		if !slices.Equal(gx, tt.wantX) || !slices.EqualFunc(gy, tt.wantY, same) {
			t.Errorf("%s: %q %v, want %q %v", tt.name, gx, gy, tt.wantX, tt.wantY)
		}
		if !slices.Equal(inX, tt.x) || !slices.EqualFunc(inY, tt.y, same) {
			t.Errorf("%s: Fold changed its input", tt.name)
		}
	}
}

// TestPieLabels checks that no label overlaps another or leaves the
// chart, in the layouts that push them hardest.
func TestPieLabels(t *testing.T) {
	long := Categories{"Upstream connection refused", "b", "Certificate expired", "d", "e", "Something else entirely"}
	for i, y := range [][]float64{
		{1, 1, 1, 1, 1, 1}, {100, 1, 1, 1, 1, 1}, {1, 1, 1, 1, 1, 100}, {1, 1, 100, 1, 1, 1}, {50, 1, 1, 50, 1, 1}, {1, 0, 0, 0, 0, 0},
	} {
		for _, size := range [][2]float64{{640, 320}, {240, 120}, {160, 200}, {400, 84}} {
			for _, standalone := range []bool{false, true} {
				if standalone && size[1] < 100 {
					continue // no room for six labels inside the margin: an error
				}
				c := &Chart{ID: "p", Width: size[0], Height: size[1], Standalone: standalone, Marks: []Mark{Pie{X: long, Y: y}}}
				p, err := newPlan(c)
				if err != nil {
					t.Fatal(err)
				}
				m := p.el.mark.(*pie)
				var boxes []box
				for _, l := range m.placeLabels(p) {
					w, h := textwidth.Width(l.text, p.fDirect), p.fDirect/2
					b := box{l.x, l.y - h, l.x + w, l.y + h}
					if l.anchor == "end" {
						b.x0, b.x1 = l.x-w, l.x
					}
					if b.x0 < -0.5 || b.x1 > size[0]+0.5 || b.y0 < p.ct-1.5 || b.y1 > size[1]+0.5 {
						t.Errorf("data %d at %v: label %q at %v leaves the chart", i, size, l.text, b)
					}
					if slices.ContainsFunc(boxes, b.overlaps) {
						t.Errorf("data %d at %v: label %q overlaps another", i, size, l.text)
					}
					boxes = append(boxes, b)
				}
			}
		}
	}
}

// TestPieLabelsKeepNames checks that a chart as wide as a phone writes the
// names in full where they fit beside the slices: the labels, not the
// colors, tell four slices apart.
func TestPieLabelsKeepNames(t *testing.T) {
	for _, tt := range []struct {
		w, h float64
		x    Categories
		y    []float64
		want []string
	}{
		{292, 260, Categories{"Compute", "Storage", "Network", "Support"}, []float64{450, 280, 170, 100}, []string{"Compute 45%", "Storage 28%", "Network 17%", "Support 10%"}},
		{200, 200, letters(3), ones(3), []string{"a 33.3%", "b 33.3%", "c 33.3%"}},
	} {
		p, err := newPlan(&Chart{Width: tt.w, Height: tt.h, Marks: []Mark{Pie{X: tt.x, Y: tt.y}}})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range p.el.mark.(*pie).placeLabels(p) {
			got = append(got, l.text)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%v wide: labels %q, want %q", tt.w, got, tt.want)
		}
	}
}

// ring is a circle of n colored slices, in slots 1 to n, with Other or
// without.
type ring struct {
	n     int
	other bool
}

// failingRings lists the rings a Pie may draw (up to maxSlices) in which
// two touching slices fall below cvdFloorDeltaE in some palette, with the
// smallest difference measured, rounded down. Their labels tell those
// slices apart. Never add one to make a palette change pass.
var failingRings = map[ring]float64{
	{4, false}: 2.5,
	{3, true}:  4.9,
	{5, true}:  5.7,
}

// TestPieRing measures the two pairs a ring adds to the validated
// neighbors, the last colored slice beside the first or both beside Other,
// for every ring a Pie allows, and pins maxSlices and maxUnlabelled to
// what it finds. The log is the measured table.
func TestPieRing(t *testing.T) {
	var log strings.Builder
	worst := func(r ring) float64 {
		w, where := math.Inf(1), ""
		for _, pl := range palettes() {
			ink := hexRGB(t, pl.p.TextMuted) // hp-neutral
			pairs := [][2][3]float64{{hexRGB(t, pl.p.Series[r.n-1]), hexRGB(t, pl.p.Series[0])}}
			if r.other {
				pairs = [][2][3]float64{{hexRGB(t, pl.p.Series[r.n-1]), ink}, {ink, hexRGB(t, pl.p.Series[0])}}
			}
			for _, sim := range cvdSims {
				for _, p := range pairs {
					if de := cvdDeltaE(sim, p[0], p[1]); de < w {
						w, where = de, pl.theme+" "+pl.mode+", "+sim.name
					}
				}
			}
		}
		fmt.Fprintf(&log, "  %d slices, Other %-5v %5.2f (%s)\n", r.n, r.other, w, where)
		return w
	}
	for n := 1; n <= 8; n++ {
		for _, other := range []bool{false, true} {
			r, total := ring{n, other}, n
			if other {
				total++
			}
			if total < 2 {
				continue
			}
			w := worst(r)
			floor, known := failingRings[r]
			switch {
			case total > maxSlices:
				// Beyond the cap: measured for the log only.
			case known && w < floor:
				t.Errorf("%+v: ΔE00 %.2f, below its recorded %.1f", r, w, floor)
			case known && w >= cvdFloorDeltaE:
				t.Errorf("%+v passes the floor now (%.2f): take it out of failingRings", r, w)
			case !known && w < cvdFloorDeltaE:
				t.Errorf("%+v: ΔE00 %.2f, below cvdFloorDeltaE %.1f", r, w, float64(cvdFloorDeltaE))
			}
			if total <= maxUnlabelled && w < cvdFloorDeltaE {
				t.Errorf("%+v fails the floor, but NoLabels allows %d slices", r, maxUnlabelled)
			}
		}
	}
	t.Log("\n" + log.String())
}

// FuzzPie renders pies of arbitrary data and holds every one that renders
// to the wire spec; a size, however odd, must not decide whether it does.
func FuzzPie(f *testing.F) {
	f.Add("Spend", "a", 1.0, 2.0, 3.0, uint8(4), 0.0, uint16(0))
	f.Add("", "", math.NaN(), math.Inf(1), -1.0, uint8(6), 0.6, uint16(1))
	f.Add("<b>&\"", "\x00\r\n", 1e300, 5e-324, 0.0, uint8(3), 0.9, uint16(2|8))
	f.Add("n", "日本", 1e-9, 1.0, 1e9, uint8(5), 0.3, uint16(4|16|32))
	f.Add("n", "x\xfe", 0.0, 0.0, 0.0, uint8(1), 0.0, uint16(64))
	f.Fuzz(func(t *testing.T, name, cat string, a, b, c float64, n uint8, hole float64, opt uint16) {
		vals := [3]float64{a, b, c}
		k := int(n % 8)
		p := Pie{Name: name, Hole: hole, NoLabels: opt&1 != 0}
		for i := range k {
			p.X = append(p.X, cat+strconv.Itoa(i))
			p.Y = append(p.Y, vals[i%3])
		}
		if opt&2 != 0 && k > 0 {
			p.Other = p.X[0]
		}
		if opt&4 != 0 {
			p.X, p.Y = Fold(p.X, p.Y, int(opt>>8%5), name)
			p.Other = name
		}
		ch := &Chart{
			Title: name, Description: "", Marks: []Mark{p}, Standalone: opt&8 != 0, ShowTitle: opt&16 != 0,
			Width: 50 + float64(opt%700), Height: 50 + float64(opt>>4%400),
			X: Axis{Label: cat}, Y: Axis{Unit: name},
		}
		if opt&32 != 0 {
			ch.Y.Format = func(float64) string { return cat }
		}
		if opt&64 != 0 {
			ch.FontSize = 4 + float64(opt>>7%93)
		}
		out, err := ch.Render()
		// The same chart with other sizes fails or renders alike.
		q := p
		q.Y = ones(len(p.Y))
		same := *ch
		same.Marks = []Mark{q}
		if _, err2 := same.Render(); (err == nil) != (err2 == nil) {
			t.Fatalf("sizes %v: %v, but all ones: %v", p.Y, err, err2)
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

// TestPieEmptyInTallChart checks that a pie without slices keeps its rim
// inside a chart that is taller than wide.
func TestPieEmptyInTallChart(t *testing.T) {
	out, err := (&Chart{ID: "p", Width: 100, Height: 300, Marks: []Mark{Pie{}}}).Render()
	if err != nil {
		t.Fatal(err)
	}
	if want := `data-hp-plot="0 100 100 200"`; !strings.Contains(string(out), want) {
		t.Errorf("no %s in %s", want, out)
	}
}
