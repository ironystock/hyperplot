package plot

import (
	"bytes"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ironystock/hyperplot/internal/svg"
)

// TestSymbolOutlines checks the table of symbols against what it says: each
// outline has the area of the circle, its centroid on the center, reach
// the distance to its farthest corner, and mid the middle of its height.
func TestSymbolOutlines(t *testing.T) {
	const eps = 2e-5
	want := []string{"square", "x", "triangle", "triangle-down", "diamond"}
	var names []string
	corners := map[int]string{}
	for _, y := range dotSymbols {
		names = append(names, y.name)
		// Paths with the same commands would tween into each other.
		if other := corners[len(y.pts)]; other != "" {
			t.Errorf("%s and %s both have %d corners", y.name, other, len(y.pts))
		}
		corners[len(y.pts)] = y.name
		var area, cx, cy, reach float64
		top, bottom := math.Inf(1), math.Inf(-1)
		for i, a := range y.pts {
			b := y.pts[(i+1)%len(y.pts)]
			cross := a[0]*b[1] - b[0]*a[1]
			area += cross / 2
			cx += (a[0] + b[0]) * cross / 6
			cy += (a[1] + b[1]) * cross / 6
			reach = math.Max(reach, math.Hypot(a[0], a[1]))
			top, bottom = math.Min(top, a[1]), math.Max(bottom, a[1])
		}
		if math.Abs(math.Abs(area)-math.Pi) > eps {
			t.Errorf("%s: area %v, want π", y.name, area)
		}
		if math.Abs(cx) > eps || math.Abs(cy) > eps {
			t.Errorf("%s: centroid (%v, %v), want the center", y.name, cx/area, cy/area)
		}
		if math.Abs(reach-y.reach) > eps {
			t.Errorf("%s: reach %v, corners reach %v", y.name, y.reach, reach)
		}
		if mid := (top + bottom) / 2; math.Abs(mid-y.mid) > eps {
			t.Errorf("%s: mid %v, want %v", y.name, y.mid, mid)
		}
	}
	if !slices.Equal(names, want) {
		t.Errorf("symbols %q, want %q", names, want)
	}
}

// symbolTags returns the hp-dot elements of a chart in document order, each
// as its symbol's name, or "circle".
func symbolTags(out []byte) []string {
	var tags []string
	for _, m := range regexp.MustCompile(`<(circle|path) class="hp-dot[^>]*>`).FindAllSubmatch(out, -1) {
		name := string(m[1])
		if s := regexp.MustCompile(` data-hp-symbol="([^"]*)"`).FindSubmatch(m[0]); s != nil {
			name = string(s[1])
		}
		tags = append(tags, name)
	}
	return tags
}

func TestDotSymbols(t *testing.T) {
	all := []string{"", "circle", "square", "x", "triangle", "triangle-down", "diamond"}
	x := Floats{1, 2, 3, 4, 5, 6, 7}
	y := []float64{1, 2, 3, 4, 5, 6, 7}
	for _, tt := range []struct {
		name  string
		m     Dot
		tags  []string // the points' elements
		group string   // the series' symbol, on its group and legend key
	}{
		{"none", Dot{}, []string{"circle", "circle", "circle", "circle", "circle", "circle", "circle"}, ""},
		{"symbols", Dot{Symbols: all}, []string{"circle", "circle", "square", "x", "triangle", "triangle-down", "diamond"}, ""},
		{"symbol", Dot{Symbol: "x"}, []string{"x", "x", "x", "x", "x", "x", "x"}, "x"},
		{"symbol circle", Dot{Symbol: "circle"}, []string{"circle", "circle", "circle", "circle", "circle", "circle", "circle"}, ""},
		// A point's own symbol goes before the series', a circle included.
		{"both", Dot{Symbol: "diamond", Symbols: all}, []string{"diamond", "circle", "square", "x", "triangle", "triangle-down", "diamond"}, "diamond"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := tt.m
			m.Name, m.X, m.Y = "a", x, y
			symbols := slices.Clone(m.Symbols)
			c := &Chart{ID: "c", Marks: []Mark{m, Dot{Name: "b", X: Floats{1}, Y: []float64{9}}}}
			out := mustRender(t, c)
			if !slices.Equal(m.Symbols, symbols) {
				t.Errorf("Render changed Symbols to %q", m.Symbols)
			}
			if got := symbolTags(out); !slices.Equal(got, append(slices.Clone(tt.tags), "circle")) {
				t.Errorf("dots %q, want %q", got, tt.tags)
			}
			group, key := `data-hp-series="a">`, `<circle class="hp-key hp-s1"`
			if tt.group != "" {
				group, key = `data-hp-series="a" data-hp-symbol="`+tt.group+`">`, `<path class="hp-key hp-s1"`
			}
			for _, want := range []string{group, key, `<circle class="hp-key hp-s2"`, `data-hp-series="b">`} {
				if !bytes.Contains(out, []byte(want)) {
					t.Errorf("no %s in\n%s", want, out)
				}
			}
			table, err := c.Table()
			if err != nil {
				t.Fatal(err)
			}
			if v := checkSpec(out, []byte(table)); len(v) > 0 {
				t.Errorf("spec violations: %v", v)
			}
			m.Symbol, m.Symbols = "", nil
			if plain, err := (&Chart{ID: "c", Marks: []Mark{m, c.Marks[1]}}).Table(); err != nil || plain != table {
				t.Errorf("symbols changed the table (%v)", err)
			}
		})
	}
}

// TestDotSymbolMarkup pins a symbol's element: the center first in d, the
// circle's fill and ring, the ring under the fill on an x alone, then the
// symbol's name and the key, and the point's title.
func TestDotSymbolMarkup(t *testing.T) {
	c := &Chart{ID: "c", Marks: []Mark{Dot{
		Name: "a", X: Floats{1, 2}, Y: []float64{1, 2}, Radius: 10,
		Symbols: []string{"x", "square"}, Classes: []string{"miss", ""}, Keys: []string{"k1", ""},
	}}}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	s := p.series[0]
	out := string(mustRender(t, c))
	n := func(v float64) string { return svg.Num(v) }
	for i, want := range []string{
		`" fill="currentColor" stroke="#fff" stroke-width="2" stroke-linejoin="round" paint-order="stroke" data-hp-symbol="x" data-hp-key="k1"><title>a · 1: 1</title></path>`,
		`" fill="currentColor" stroke="#fff" stroke-width="2" stroke-linejoin="round" data-hp-symbol="square"><title>a · 2: 2</title></path>`,
	} {
		class := []string{"hp-dot miss", "hp-dot"}[i]
		cx, cy := n(s.px[i]), n(s.pyHi[i])
		re := regexp.MustCompile(regexp.QuoteMeta(`<path class="`+class+`" d="M`+cx+`,`+cy+`H`+cx+`V`+cy+`M`) + `[-0-9.,L]+Z` + regexp.QuoteMeta(want))
		if !re.MatchString(out) {
			t.Errorf("point %d: no %s in\n%s", i, re, out)
		}
	}
	// A square of r 10: half side 8.86.
	if want := "M" + n(s.px[1]-8.86227) + "," + n(s.pyHi[1]-8.86227) + "L" + n(s.px[1]+8.86227) + "," + n(s.pyHi[1]-8.86227); !strings.Contains(out, want) {
		t.Errorf("no %s in\n%s", want, out)
	}
}

// TestDotSymbolsUnset checks that Symbols of empty or circle entries, and
// Symbol "circle", write what the zero values do, byte for byte, on every
// golden chart's dots.
func TestDotSymbolsUnset(t *testing.T) {
	n := 0
	for _, tc := range goldenCases {
		c := tc.chart()
		want := mustRender(t, c)
		for _, name := range []string{"", "circle"} {
			set := *c
			set.Marks = slices.Clone(c.Marks)
			for i, m := range set.Marks {
				if d, ok := m.(Dot); ok && d.Size == nil && d.Symbol == "" && d.Symbols == nil {
					d.Symbol, d.Symbols = name, slices.Repeat([]string{name}, len(d.Y))
					set.Marks[i] = d
					n++
				}
			}
			if got := mustRender(t, &set); !bytes.Equal(got, want) {
				t.Errorf("%s: symbols %q draw differently from none", tc.name, name)
			}
		}
	}
	if n == 0 {
		t.Error("no golden chart has dots")
	}
}

func TestDotSymbolErrors(t *testing.T) {
	x, y := Floats{1, 2}, []float64{1, math.NaN()}
	const names = "is not a symbol (circle, square, x, triangle, triangle-down, diamond)"
	for _, tt := range []struct {
		name string
		m    Mark
		want string // "" for no error
	}{
		{"known", Dot{X: x, Y: y, Symbol: "x", Symbols: []string{"", "triangle-down"}}, ""},
		{"empty mark", Dot{Symbol: "x"}, ""},
		{"unknown", Dot{Name: "a", X: x, Y: y, Symbol: "star"}, `hyperplot: mark 0 (Dot "a"): Symbol "star" ` + names},
		{"case", &Dot{Name: "a", X: x, Y: y, Symbol: "X"}, `hyperplot: mark 0 (Dot "a"): Symbol "X" ` + names},
		// A point that is not drawn is checked too.
		{"unknown point", Dot{X: x, Y: y, Symbols: []string{"", "Square"}}, `hyperplot: mark 0 (Dot): Symbols[1] "Square" ` + names},
		{"length", Dot{Name: "a", X: x, Y: y, Symbols: []string{"x"}}, `hyperplot: mark 0 (Dot "a"): Symbols has 1 values but Y has 2`},
		{"empty slice", Dot{Name: "a", X: x, Y: y, Symbols: []string{}}, `hyperplot: mark 0 (Dot "a"): Symbols has 0 values but Y has 2`},
		{"bubble", Dot{Name: "a", X: x, Y: y, Size: []float64{1, 2}, Symbol: "circle"}, `hyperplot: mark 0 (Dot "a"): Symbol and Symbols cannot be combined with Size (a bubble is a circle)`},
		{"bubble points", Dot{Name: "a", X: x, Y: y, Size: []float64{1, 2}, Symbols: []string{"", ""}}, `hyperplot: mark 0 (Dot "a"): Symbol and Symbols cannot be combined with Size (a bubble is a circle)`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := &Chart{Marks: []Mark{tt.m}}
			_, err := c.Render()
			_, tableErr := c.Table()
			for _, err := range []error{err, tableErr} {
				if tt.want == "" && err != nil || tt.want != "" && (err == nil || err.Error() != tt.want) {
					t.Errorf("error %v, want %q", err, tt.want)
				}
			}
		})
	}
}

// TestDotSymbolClip checks that the clip rect's overhang counts a symbol's
// reach, 1.555 r for a triangle, so that one on the plot's edge stays
// whole, up to the cap of 12, and that it follows the names, not the data.
func TestDotSymbolClip(t *testing.T) {
	x, y := Floats{0, 10}, []float64{0, 10}
	for _, tt := range []struct {
		name string
		m    Mark
		want float64
	}{
		{"circle", Dot{X: x, Y: y, Symbol: "circle"}, 6},
		{"small square", Dot{X: x, Y: y, Symbol: "square", Radius: 3}, 6},
		{"square", Dot{X: x, Y: y, Symbol: "square"}, 4*1.253314 + 2},
		{"triangle", Dot{X: x, Y: y, Symbol: "triangle"}, 4*1.55512 + 2},
		{"one triangle", Dot{X: x, Y: y, Symbols: []string{"", "triangle-down"}}, 4*1.55512 + 2},
		{"one triangle of no point", Dot{X: x, Y: []float64{0, math.NaN()}, Symbols: []string{"", "triangle"}}, 4*1.55512 + 2},
		{"capped", Dot{X: x, Y: y, Symbol: "triangle", Radius: 9}, 12},
	} {
		p, err := newPlan(&Chart{Marks: []Mark{tt.m}})
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(p.clip-tt.want) > 1e-9 {
			t.Errorf("%s: clip overhang %v, want %v", tt.name, p.clip, tt.want)
		}
	}
}

// TestDotSymbolLabels checks that a label clears its dot's symbol: it sits
// 3 px past the symbol's reach, as past a circle's radius.
func TestDotSymbolLabels(t *testing.T) {
	gap := func(symbol string) float64 {
		t.Helper()
		out := mustRender(t, &Chart{Marks: []Mark{Dot{
			X: Floats{1, 2, 3}, Y: []float64{1, 2, 1}, Labels: []string{"", "Peak", ""}, Radius: 8, Symbol: symbol,
		}}})
		label := regexp.MustCompile(`<text class="hp-label hp-dot-label" x="([0-9.]+)" y="([0-9.]+)"`).FindSubmatch(out)
		if label == nil {
			t.Fatalf("%s: no label in\n%s", symbol, out)
		}
		ly, err := strconv.ParseFloat(string(label[2]), 64)
		if err != nil {
			t.Fatal(err)
		}
		p, err := newPlan(&Chart{Marks: []Mark{Dot{X: Floats{1, 2, 3}, Y: []float64{1, 2, 1}, Radius: 8, Symbol: symbol}}})
		if err != nil {
			t.Fatal(err)
		}
		lx, _ := strconv.ParseFloat(string(label[1]), 64)
		return math.Max(math.Abs(p.series[0].px[1]-lx), math.Abs(p.series[0].pyHi[1]-ly))
	}
	circle := gap("")
	for _, y := range dotSymbols {
		if got, want := gap(y.name)-circle, 8*(y.reach-1); math.Abs(got-want) > 0.02 {
			t.Errorf("%s: the label is %.2f px farther than a circle's, want %.2f", y.name, got, want)
		}
	}
}

// TestSymbolKeys checks the legend key, inside its entry's row and before
// its text, and that the stylesheet cuts the tooltip's key to each symbol.
func TestSymbolKeys(t *testing.T) {
	css := DefaultTheme().CSS()
	for _, y := range dotSymbols {
		out := mustRender(t, &Chart{Marks: []Mark{Dot{Name: "a", X: Floats{1}, Y: []float64{1}, Symbol: y.name}, Dot{Name: "b", X: Floats{1}, Y: []float64{2}}}})
		m := regexp.MustCompile(`<path class="hp-key hp-s1" d="([^"]*)" fill="currentColor" data-hp-symbol="` + y.name + `"/><text class="hp-legend-label" x="([^"]*)"`).FindSubmatch(out)
		if m == nil {
			t.Fatalf("%s: no legend key in\n%s", y.name, out)
		}
		text, _ := strconv.ParseFloat(string(m[2]), 64)
		for i, s := range regexp.MustCompile(`-?[0-9.]+`).FindAllString(string(m[1]), -1) {
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				t.Fatal(err)
			}
			if i%2 == 0 && (v < -0.5 || v > text-3) || i%2 == 1 && (v < 3 || v > 15) {
				t.Errorf("%s: legend key corner %v out of its place", y.name, v)
			}
		}
		rule := regexp.MustCompile(`\.hp-tip \.hp-key\[data-hp-symbol=` + y.name + `\]\{height:12px;clip-path:polygon\(([^)]*)\)\}`).FindStringSubmatch(css)
		if rule == nil {
			t.Fatalf("%s: no tooltip key rule", y.name)
		}
		if n := strings.Count(rule[1], ",") + 1; n != len(y.pts) {
			t.Errorf("%s: a polygon of %d corners, want %d", y.name, n, len(y.pts))
		}
		for _, s := range regexp.MustCompile(`-?[0-9.]+`).FindAllString(rule[1], -1) {
			if v, err := strconv.ParseFloat(s, 64); err != nil || v < 0 || v > 12 {
				t.Errorf("%s: polygon corner %s outside the 12 px key", y.name, s)
			}
		}
	}
}

// withSymbols returns c with symbols on the Dots that pick chooses: a
// symbol of the series and, on every other point, one of its own.
func withSymbols(c *Chart, n int, pick func(i int) bool) *Chart {
	names := []string{"", "circle", "square", "x", "triangle", "triangle-down", "diamond"}
	out := *c
	out.Marks = slices.Clone(c.Marks)
	for i, m := range out.Marks {
		d, ok := m.(Dot)
		if !ok || d.Size != nil || !pick(i) {
			continue
		}
		d.Symbol = names[(n+i)%len(names)]
		if n&8 == 0 {
			d.Symbols = make([]string, len(d.Y))
			for j := 0; j < len(d.Y); j += 2 {
				d.Symbols[j] = names[(n+i+j)%len(names)]
			}
		}
		out.Marks[i] = d
	}
	return &out
}
