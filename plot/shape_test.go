package plot

import (
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/internal/svg"
)

// testRink returns a hockey rink as Shape marks, one per author class, in
// feet with the origin at center ice: the tests' own preset (the
// shot-map recipe in examples/recipes/ has the one to copy). The goal
// lines are the chords of the boards at x = ±89.
func testRink() []Mark {
	goalY := 14.5 + math.Sqrt(28*28-17*17)
	board := ShapeRect(-100, -42.5, 100, 42.5, 28)
	var faceoff, dots []Figure
	for _, x := range []float64{-69, 69} {
		for _, y := range []float64{-22, 22} {
			faceoff = append(faceoff, ShapeCircle(x, y, 15))
			dots = append(dots, ShapeCircle(x, y, 1))
		}
	}
	for _, x := range []float64{-20, 20} {
		for _, y := range []float64{-22, 22} {
			dots = append(dots, ShapeCircle(x, y, 1))
		}
	}
	faceoff = append(faceoff, ShapeCircle(0, 0, 15))
	return []Mark{
		Shape{Figures: []Figure{board}, Fill: true, Class: "ice"},
		Shape{Figures: []Figure{board}, Class: "boards", Label: "Drawn over a hockey rink"},
		Shape{Figures: []Figure{ShapeLine(0, -42.5, 0, 42.5)}, Class: "red"},
		Shape{Figures: []Figure{ShapeLine(-25, -42.5, -25, 42.5), ShapeLine(25, -42.5, 25, 42.5)}, Class: "blue"},
		Shape{Figures: []Figure{ShapeLine(-89, -goalY, -89, goalY), ShapeLine(89, -goalY, 89, goalY)}, Class: "goal"},
		Shape{Figures: []Figure{ShapeArc(-89, 0, 6, -90, 90), ShapeArc(89, 0, 6, 90, 270)}, Class: "crease"},
		Shape{Figures: faceoff, Class: "faceoff"},
		Shape{Figures: dots, Class: "dot"},
	}
}

// testShots is a shot map's shots, in rink feet.
func testShots() Dot {
	return Dot{
		Name: "Shots", Slot: 1,
		X: Floats{-80, -72, -60, -45, 30, 55, 62, 70, 77, 84},
		Y: []float64{8, -15, 24, 2, -30, 10, -6, 18, -3, 1},
	}
}

// rinkChart returns a shot map over the rink, with EqualScale; half
// draws the right half only.
func rinkChart(id string, half bool) *Chart {
	x := Axis{Domain: [2]float64{-100, 100}, Hide: true, NoLine: true}
	if half {
		x.Domain = [2]float64{0, 100}
	}
	return &Chart{
		ID: id, Title: "Shots", EqualScale: true, Legend: LegendHide,
		X: x, Y: Axis{Domain: [2]float64{-42.5, 42.5}, Hide: true, NoGrid: true},
		Marks: append(testRink(), testShots()),
	}
}

// plotGeometry returns a chart's plot box and the pixels per unit along
// x and y, read from its data-hp-plot, data-hp-x and data-hp-y, the
// configured X.Domain standing in where the chart has no data-hp-x.
func plotGeometry(t *testing.T, b []byte, c *Chart) (l, top, r, bot, kx, ky float64) {
	t.Helper()
	root, err := parseDOM(b)
	if err != nil {
		t.Fatal(err)
	}
	nums := func(s string, n int) []float64 {
		f := strings.Fields(s)
		if len(f) != n {
			t.Fatalf("%q: want %d fields", s, n)
		}
		out := make([]float64, n)
		for i, v := range f {
			if out[i], err = strconv.ParseFloat(v, 64); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}
	p := nums(root.get("data-hp-plot"), 4)
	y := nums(strings.TrimPrefix(root.get("data-hp-y"), "linear "), 2)
	x := []float64{math.Min(c.X.Domain[0], c.X.Domain[1]), math.Max(c.X.Domain[0], c.X.Domain[1])}
	if v, ok := root.attr("data-hp-x"); ok {
		x = nums(strings.TrimPrefix(v, "linear "), 2)
	}
	return p[0], p[1], p[2], p[3], (p[2] - p[0]) / (x[1] - x[0]), (p[3] - p[1]) / (y[1] - y[0])
}

func TestEqualScale(t *testing.T) {
	field := Floats{0, 5, 10, 15, 20}
	fieldY := []float64{0, 8, 2, 18, 11}
	tests := []struct {
		name  string
		chart func() *Chart
	}{
		{"y branch, full rink, axes hidden", func() *Chart { return rinkChart("eq", false) }},
		{"x branch, half rink, axes hidden", func() *Chart { return rinkChart("eq", true) }},
		{"y branch, labels", func() *Chart {
			c := rinkChart("eq", false)
			c.X.Hide, c.Y.Hide, c.X.Label, c.Y.Label = false, false, "Feet", "Feet"
			return c
		}},
		{"x branch, labels, title and legend", func() *Chart {
			c := rinkChart("eq", true)
			c.X.Hide, c.Y.Hide, c.X.Label, c.ShowTitle, c.Legend = false, false, "Feet", true, LegendShow
			return c
		}},
		{"x branch, tall domain", func() *Chart {
			return &Chart{
				ID: "eq", Width: 640, Height: 320, EqualScale: true,
				X: Axis{Domain: [2]float64{0, 10}}, Y: Axis{Domain: [2]float64{0, 100}},
				Marks: []Mark{Dot{X: Floats{1, 5, 9}, Y: []float64{10, 50, 90}}},
			}
		}},
		{"y branch, labels widen as the plot shrinks", func() *Chart {
			// Tall, so the plot shrinks to about a quarter of its
			// height; the shorter axis ticks every 5, not every 2, and
			// the long labels of 5 and 15 widen the left margin, which
			// narrows the plot, so the y pass repeats.
			return &Chart{
				ID: "eq", Width: 200, Height: 640, EqualScale: true,
				X: Axis{Domain: [2]float64{0, 20}},
				Y: Axis{Domain: [2]float64{0, 20}, Format: func(v float64) string {
					if v == 5 || v == 15 {
						return "a long five"
					}
					return strconv.FormatFloat(v, 'g', -1, 64)
				}},
				Marks: []Mark{Line{Name: "f", X: field, Y: fieldY}},
			}
		}},
		{"no x values yet", func() *Chart {
			c := rinkChart("eq", false)
			c.Marks = append(testRink(), Dot{Name: "Shots", X: Floats{}})
			return c
		}},
		{"shapes only", func() *Chart {
			c := rinkChart("eq", true)
			c.Marks = testRink()
			return c
		}},
		{"bubbles", func() *Chart {
			c := rinkChart("eq", false)
			d := testShots()
			d.Size = []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
			c.Marks = append(testRink(), d)
			c.Bubble = BubbleScale{Max: 10, Radius: 12}
			return c
		}},
		{"reversed domains", func() *Chart {
			c := rinkChart("eq", false)
			c.X.Domain = [2]float64{100, -100}
			c.Y.Domain = [2]float64{42.5, -42.5}
			return c
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.chart()
			got := mustRender(t, c)
			checkSVG(t, got)
			assertSpec(t, tc.name, got, nil)
			l, top, r, b, kx, ky := plotGeometry(t, got, c)
			if math.Abs(kx-ky) >= 0.005 {
				t.Errorf("px per unit: x %.4f, y %.4f; want them equal to 2 decimals", kx, ky)
			}
			// Shrink-only and centered: against the same chart without
			// EqualScale, the plot lies inside the usual one, centered on
			// the axis that shrank.
			plain := *c
			plain.EqualScale = false
			pl, pt, pr, pb, pkx, pky := plotGeometry(t, mustRender(t, &plain), &plain)
			const eps = 0.011
			if l < pl-eps || r > pr+eps || top < pt-eps || b > pb+eps {
				t.Errorf("plot %v %v %v %v is not inside the usual %v %v %v %v", l, top, r, b, pl, pt, pr, pb)
			}
			if pkx > pky && math.Abs((l+r)/2-(pl+pr)/2) > eps {
				t.Errorf("x branch: plot center %v, want %v", (l+r)/2, (pl+pr)/2)
			}
			if pky > pkx && math.Abs((top+b)/2-(pt+pb)/2) > eps {
				t.Errorf("y branch: plot middle %v, want %v", (top+b)/2, (pt+pb)/2)
			}
			// The x tick labels follow the plot's bottom.
			root, _ := parseDOM(got)
			for _, tk := range query(root, "g.hp-axis-x text.hp-tick") {
				if y, _ := strconv.ParseFloat(tk.get("y"), 64); math.Abs(y-(b+16)) > eps {
					t.Errorf("x tick label at y %v, want %v (the plot's bottom + 12 + 4)", y, b+16)
				}
			}
		})
	}
}

// TestEqualScaleRepeatsYPass checks the case where the y pass widens the
// Y tick labels: the plan's left margin ends wider than the first
// layout's, and the scales still agree.
func TestEqualScaleRepeatsYPass(t *testing.T) {
	c := &Chart{
		ID: "eq", Width: 200, Height: 640, EqualScale: true,
		X: Axis{Domain: [2]float64{0, 20}},
		Y: Axis{Domain: [2]float64{0, 20}, Format: func(v float64) string {
			if v == 5 || v == 15 {
				return "a long five"
			}
			return strconv.FormatFloat(v, 'g', -1, 64)
		}},
		Marks: []Mark{Line{Name: "f", X: Floats{0, 20}, Y: []float64{0, 20}}},
	}
	plain := *c
	plain.EqualScale = false
	p0, err := newPlan(&plain)
	if err != nil {
		t.Fatal(err)
	}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	if !(p.l-p.cl > p0.l-p0.cl) {
		t.Fatalf("left margin %v, want wider than the first layout's %v: the case no longer exercises a repeated y pass", p.l-p.cl, p0.l-p0.cl)
	}
	kx, ky := p.unitScales()
	if math.Abs(kx-ky) > 1e-6*ky {
		t.Errorf("px per unit: x %v, y %v", kx, ky)
	}
}

// TestEqualScaleFloor checks domains whose equal plot would be under
// 1 px along one axis: the plot stops at 1 px, about the middle of the
// usual one, and the output keeps the spec's MUSTs (a plot box that is
// not empty, §4.2), its scales left unequal.
func TestEqualScaleFloor(t *testing.T) {
	tests := []struct {
		name   string
		x, y   [2]float64
		wantW1 bool // the width floored, else the height
	}{
		{"tall domain, plot 1 px wide", [2]float64{0, 1}, [2]float64{0, 1e5}, true},
		{"tall domain, plot under 1 px wide", [2]float64{0, 1}, [2]float64{0, 1e3}, true},
		{"wide domain, plot 1 px high", [2]float64{0, 1000}, [2]float64{0, 1}, false},
		{"very wide domain", [2]float64{0, 1e9}, [2]float64{0, 1}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := &Chart{
				ID: "eq", Width: 640, Height: 320, EqualScale: true,
				X: Axis{Domain: tc.x}, Y: Axis{Domain: tc.y},
				Marks: []Mark{Dot{X: Floats{tc.x[1] / 2}, Y: []float64{tc.y[1] / 2}}},
			}
			got := mustRender(t, c)
			checkSVG(t, got)
			assertSpec(t, tc.name, got, nil)
			l, top, r, b, _, _ := plotGeometry(t, got, c)
			plain := *c
			plain.EqualScale = false
			pl, pt, pr, pb, _, _ := plotGeometry(t, mustRender(t, &plain), &plain)
			const eps = 0.011
			w, h := r-l, b-top
			if tc.wantW1 {
				if math.Abs(w-1) > eps || math.Abs(h-(pb-pt)) > eps {
					t.Errorf("plot %v by %v, want 1 by %v", w, h, pb-pt)
				}
				if math.Abs((l+r)/2-(pl+pr)/2) > eps {
					t.Errorf("plot center %v, want %v", (l+r)/2, (pl+pr)/2)
				}
			} else {
				if math.Abs(h-1) > eps || math.Abs(w-(pr-pl)) > eps {
					t.Errorf("plot %v by %v, want %v by 1", w, h, pr-pl)
				}
				if math.Abs((top+b)/2-(pt+pb)/2) > eps {
					t.Errorf("plot middle %v, want %v", (top+b)/2, (pt+pb)/2)
				}
			}
		})
	}
}

func TestEqualScaleErrors(t *testing.T) {
	fixed := func(c Chart) *Chart {
		c.EqualScale = true
		if c.X.Domain == [2]float64{} {
			c.X.Domain = [2]float64{0, 1}
		}
		c.Y.Domain = [2]float64{0, 1}
		return &c
	}
	tests := []struct {
		name  string
		chart *Chart
		want  string
	}{
		{"no X.Domain", &Chart{EqualScale: true, Y: Axis{Domain: [2]float64{0, 1}}}, "hyperplot: EqualScale needs X.Domain and Y.Domain"},
		{"no Y.Domain", &Chart{EqualScale: true, X: Axis{Domain: [2]float64{0, 1}}}, "hyperplot: EqualScale needs X.Domain and Y.Domain"},
		{
			"time domain only", &Chart{EqualScale: true, X: Axis{TimeDomain: [2]time.Time{t0, t0.Add(time.Hour)}}, Y: Axis{Domain: [2]float64{0, 1}}},
			"hyperplot: EqualScale needs X.Domain and Y.Domain",
		},
		{
			"Times", fixed(Chart{Marks: []Mark{Line{X: minutes(2, 1), Y: []float64{0, 1}}}}),
			"hyperplot: EqualScale needs Floats x values, but the chart's x values are Times",
		},
		{
			"Categories", fixed(Chart{Marks: []Mark{Bar{X: Categories{"a"}, Y: []float64{1}}}}),
			"hyperplot: EqualScale needs Floats x values, but the chart's x values are Categories",
		},
		{
			"Shape on Times", &Chart{Marks: []Mark{Line{X: minutes(2, 1), Y: []float64{0, 1}}, Shape{Figures: []Figure{ShapeCircle(0, 0, 1)}}}},
			"hyperplot: mark 1 (Shape): a Shape needs Floats x values, but the chart's x values are Times",
		},
		{
			"Shape on Categories", &Chart{Marks: []Mark{Shape{}, Bar{X: Categories{"a"}, Y: []float64{1}}}},
			"hyperplot: mark 0 (Shape): a Shape needs Floats x values, but the chart's x values are Categories",
		},
		{"Shape class", &Chart{Marks: []Mark{Shape{Class: "hp-rink"}}}, "hyperplot: mark 0 (Shape): "},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.chart.Render()
			if err == nil || !strings.HasPrefix(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestXNoLine(t *testing.T) {
	line := Line{X: Floats{0, 1}, Y: []float64{0, 1}}
	for _, tc := range []struct {
		name string
		c    Chart
		want int
	}{
		{"default", Chart{Marks: []Mark{line}}, 1},
		{"X.NoLine", Chart{X: Axis{NoLine: true}, Marks: []Mark{line}}, 0},
		{"X.NoLine, ticks hidden", Chart{X: Axis{NoLine: true, Hide: true}, Marks: []Mark{line}}, 0},
		{"Y.NoLine is ignored", Chart{Y: Axis{NoLine: true}, Marks: []Mark{line}}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := mustRender(t, &tc.c)
			if n := strings.Count(string(got), `class="hp-baseline"`); n != tc.want {
				t.Errorf("%d hp-baseline, want %d", n, tc.want)
			}
		})
	}
}

// shapeD renders a 0–100 by 0–100 chart holding one Shape of figs and
// returns its path's d and class, or "" and "" with no path, with the
// functions mapping data to pixels as data-hp-plot implies.
func shapeD(t *testing.T, s Shape) (d, class string, px, py func(float64) float64, kx, ky float64) {
	t.Helper()
	c := &Chart{
		ID: "sh", X: Axis{Domain: [2]float64{0, 100}}, Y: Axis{Domain: [2]float64{0, 100}},
		Marks: []Mark{Dot{X: Floats{50}, Y: []float64{50}}, s},
	}
	got := mustRender(t, c)
	checkSVG(t, got)
	assertSpec(t, "shape", got, nil)
	l, top, r, b, kx, ky := plotGeometry(t, got, c)
	px = func(x float64) float64 { return l + x*(r-l)/100 }
	py = func(y float64) float64 { return b - y*(b-top)/100 }
	root, _ := parseDOM(got)
	paths := query(root, "g.hp-annot > path.hp-shape")
	switch len(paths) {
	case 0:
		return "", "", px, py, kx, ky
	case 1:
		return paths[0].get("d"), paths[0].get("class"), px, py, kx, ky
	}
	t.Fatalf("%d shape paths, want at most 1", len(paths))
	return "", "", px, py, kx, ky
}

func TestShapeFigures(t *testing.T) {
	n := svg.Num
	pt := func(x, y float64) string { return n(x) + "," + n(y) }
	arc := func(rx, ry float64, large, sweep string, x, y float64) string {
		return "A" + n(rx) + "," + n(ry) + ",0," + large + "," + sweep + "," + pt(x, y)
	}
	tests := []struct {
		name string
		fig  Figure
		want func(px, py func(float64) float64, kx, ky float64) string
	}{
		{"line", ShapeLine(10, 20, 30, 40), func(px, py func(float64) float64, _, _ float64) string {
			return "M" + pt(px(10), py(20)) + "L" + pt(px(30), py(40))
		}},
		{"circle", ShapeCircle(50, 50, 10), func(px, py func(float64) float64, kx, ky float64) string {
			rx, ry := 10*kx, 10*ky
			return "M" + pt(px(50)+rx, py(50)) + arc(rx, ry, "0", "0", px(50)-rx, py(50)) + arc(rx, ry, "0", "0", px(50)+rx, py(50)) + "Z"
		}},
		{"quarter arc, counter-clockwise from +x to +y", ShapeArc(50, 50, 10, 0, 90), func(px, py func(float64) float64, kx, ky float64) string {
			rx, ry := 10*kx, 10*ky
			return "M" + pt(px(50)+rx, py(50)) + arc(rx, ry, "0", "0", px(50), py(50)-ry)
		}},
		{"three-quarter arc", ShapeArc(50, 50, 10, 90, 360), func(px, py func(float64) float64, kx, ky float64) string {
			rx, ry := 10*kx, 10*ky
			return "M" + pt(px(50), py(50)-ry) + arc(rx, ry, "1", "0", px(50)+rx, py(50))
		}},
		{"full turn arc is a circle", ShapeArc(50, 50, 10, -30, 330), func(px, py func(float64) float64, kx, ky float64) string {
			rx, ry := 10*kx, 10*ky
			return "M" + pt(px(50)+rx, py(50)) + arc(rx, ry, "0", "0", px(50)-rx, py(50)) + arc(rx, ry, "0", "0", px(50)+rx, py(50)) + "Z"
		}},
		{"rounded rect, corners in either order", ShapeRect(80, 60, 20, 40, 5), func(px, py func(float64) float64, kx, ky float64) string {
			l, r, t, b := px(20), px(80), py(60), py(40)
			rx, ry := 5*kx, 5*ky
			return "M" + pt(l+rx, t) + "H" + n(r-rx) + arc(rx, ry, "0", "1", r, t+ry) +
				"V" + n(b-ry) + arc(rx, ry, "0", "1", r-rx, b) +
				"H" + n(l+rx) + arc(rx, ry, "0", "1", l, b-ry) +
				"V" + n(t+ry) + arc(rx, ry, "0", "1", l+rx, t) + "Z"
		}},
		{"rect radius held to half a side", ShapeRect(20, 40, 80, 44, 50), func(px, py func(float64) float64, kx, _ float64) string {
			l, r, t, b := px(20), px(80), py(44), py(40)
			rx, ry := math.Min(50*kx, (r-l)/2), (b-t)/2
			return "M" + pt(l+rx, t) + "H" + n(r-rx) + arc(rx, ry, "0", "1", r, t+ry) +
				"V" + n(b-ry) + arc(rx, ry, "0", "1", r-rx, b) +
				"H" + n(l+rx) + arc(rx, ry, "0", "1", l, b-ry) +
				"V" + n(t+ry) + arc(rx, ry, "0", "1", l+rx, t) + "Z"
		}},
		{"square rect", ShapeRect(20, 40, 80, 60, 0), func(px, py func(float64) float64, _, _ float64) string {
			l, r, t, b := px(20), px(80), py(60), py(40)
			return "M" + pt(l, t) + "H" + n(r) + arc(0, 0, "0", "1", r, t) +
				"V" + n(b) + arc(0, 0, "0", "1", r, b) +
				"H" + n(l) + arc(0, 0, "0", "1", l, b) +
				"V" + n(t) + arc(0, 0, "0", "1", l, t) + "Z"
		}},
		{"zero Figure", Figure{}, nil},
		{"missing coordinate", ShapeLine(math.NaN(), 0, 1, 1), nil},
		{"coordinate past 1e300", ShapeCircle(2e300, 0, 1), nil},
		{"zero radius", ShapeCircle(50, 50, 0), nil},
		{"negative radius", ShapeArc(50, 50, -1, 0, 90), nil},
		{"arc backwards", ShapeArc(50, 50, 10, 90, 0), nil},
		{"arc of no sweep", ShapeArc(50, 50, 10, 90, 90), nil},
		{"negative corner radius", ShapeRect(0, 0, 10, 10, -1), nil},
		{"infinite angle", ShapeArc(50, 50, 10, 0, math.Inf(1)), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d, _, px, py, kx, ky := shapeD(t, Shape{Figures: []Figure{tc.fig}})
			want := ""
			if tc.want != nil {
				want = tc.want(px, py, kx, ky)
			}
			if !samePath(d, want) {
				t.Errorf("d = %q\nwant %q (to 0.01, the plot box being rounded)", d, want)
			}
		})
	}
}

func TestShapeElement(t *testing.T) {
	figs := []Figure{ShapeLine(0, 0, 100, 100), {}, ShapeCircle(50, 50, 10)}
	tests := []struct {
		name  string
		shape Shape
		class string
		attrs map[string]string
	}{
		{
			"stroked",
			Shape{Figures: figs},
			"hp-shape hp-xa",
			map[string]string{"fill": "none", "stroke": "currentColor", "stroke-opacity": "0.3"},
		},
		{
			"filled, author classes",
			Shape{Figures: figs, Fill: true, Class: "  ice  rink "},
			"hp-shape hp-shape-fill hp-xa ice rink",
			map[string]string{"fill": "currentColor", "fill-opacity": "0.04"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := &Chart{
				ID: "sh", X: Axis{Domain: [2]float64{0, 100}}, Y: Axis{Domain: [2]float64{0, 100}},
				Marks: []Mark{Dot{X: Floats{50}, Y: []float64{50}}, tc.shape},
			}
			got := mustRender(t, c)
			root, err := parseDOM(got)
			if err != nil {
				t.Fatal(err)
			}
			paths := query(root, "g.hp-annot > path.hp-shape")
			if len(paths) != 1 {
				t.Fatalf("%d shape paths, want 1 for all the figures", len(paths))
			}
			el := paths[0]
			if v := el.get("class"); v != tc.class {
				t.Errorf("class %q, want %q", v, tc.class)
			}
			for k, v := range tc.attrs {
				if got := el.get(k); got != v {
					t.Errorf("%s = %q, want %q", k, got, v)
				}
			}
			if n := strings.Count(el.get("d"), "M"); n != 2 {
				t.Errorf("d %q has %d subpaths, want 2 (the zero Figure draws nothing)", el.get("d"), n)
			}
			// Inert: no id, no title, no data-hp-i, never focusable.
			for _, a := range []string{"id", "data-hp-i", "tabindex", "role"} {
				if _, ok := el.attr(a); ok {
					t.Errorf("the shape carries %s", a)
				}
			}
			if len(el.elements()) != 0 {
				t.Errorf("the shape has children (a <title>?)")
			}
			if n := len(query(root, "g.hp-annot title")); n != 0 {
				t.Errorf("%d <title> elements in g.hp-annot, want none", n)
			}
		})
	}
}

func TestShapeLayout(t *testing.T) {
	t.Run("drawn before rules and spans, which keep their ids", func(t *testing.T) {
		rule := RuleX{X: Floats{20}, Labels: []string{"a"}}
		span := SpanX{From: Floats{30}, To: Floats{40}}
		base := &Chart{ID: "o", Marks: []Mark{Line{X: Floats{0, 100}, Y: []float64{0, 1}}, rule, span}}
		with := &Chart{ID: "o", Marks: []Mark{
			Line{X: Floats{0, 100}, Y: []float64{0, 1}},
			rule,
			Shape{Figures: []Figure{ShapeLine(10, 0, 10, 1)}, Class: "a"},
			span,
			Shape{Figures: []Figure{ShapeCircle(50, 0.5, 5)}, Class: "b"},
		}}
		r0, _ := parseDOM(mustRender(t, base))
		r1, _ := parseDOM(mustRender(t, with))
		kids := query(r1, "g.hp-annot")[0].elements()
		var order []string
		for _, k := range kids {
			order = append(order, k.name+"."+strings.Fields(k.get("class"))[0]+"#"+k.get("id"))
		}
		ids := func(r *xnode) []string {
			var out []string
			for _, k := range query(r, "g.hp-annot")[0].elements() {
				if id := k.get("id"); id != "" {
					out = append(out, id)
				}
			}
			return out
		}
		want := []string{"path.hp-shape#", "path.hp-shape#", "line.hp-rule#" + ids(r0)[0], "path.hp-span#" + ids(r0)[1]}
		if strings.Join(order, " ") != strings.Join(want, " ") {
			t.Errorf("g.hp-annot holds %v, want %v", order, want)
		}
		if q := query(r1, "g.hp-annot > path.hp-shape"); len(q) == 2 && (!q[0].hasClass("a") || !q[1].hasClass("b")) {
			t.Error("shapes are not in mark order")
		}
	})
	t.Run("figures join the automatic domains", func(t *testing.T) {
		c := &Chart{ID: "o", Marks: []Mark{
			Line{X: Floats{0, 10}, Y: []float64{0, 10}},
			Shape{Figures: []Figure{ShapeCircle(0, 0, 50), ShapeArc(40, 0, 100, 0, 45), {}, ShapeLine(math.NaN(), 0, 1e6, 1e6)}},
		}}
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		if p.xMin != -50 || p.xMax != 140 || p.yLo != -50 || math.Abs(p.yHi-50*math.Sqrt2) > 1e-9 {
			t.Errorf("extents x [%v, %v], y [%v, %v]", p.xMin, p.xMax, p.yLo, p.yHi)
		}
	})
	t.Run("drawn on a chart with no x values yet", func(t *testing.T) {
		c := &Chart{
			ID: "o", X: Axis{Domain: [2]float64{0, 10}}, Y: Axis{Domain: [2]float64{0, 10}},
			Marks: []Mark{Dot{Name: "Shots", X: Floats{}}, Shape{Figures: []Figure{ShapeCircle(5, 5, 1)}}},
		}
		got := mustRender(t, c)
		assertSpec(t, "empty", got, nil)
		if !strings.Contains(string(got), `class="hp-shape hp-xa"`) {
			t.Error("no shape drawn")
		}
	})
	t.Run("a shape that draws nothing writes no path", func(t *testing.T) {
		c := &Chart{ID: "o", Marks: []Mark{Line{X: Floats{0, 1}, Y: []float64{0, 1}}, Shape{Figures: []Figure{{}}, Label: "Rink"}}}
		got := string(mustRender(t, c))
		if strings.Contains(got, "hp-shape") || strings.Contains(got, "Rink") {
			t.Errorf("a shape with no drawn figure was written or described:\n%s", got)
		}
		if !strings.Contains(got, `<g class="hp-annot"`) {
			t.Error("g.hp-annot is missing")
		}
	})
}

func TestShapeDescription(t *testing.T) {
	for _, tc := range []struct{ label, want string }{
		{"Drawn over a hockey rink", " Drawn over a hockey rink."},
		{"Drawn over a hockey rink.", " Drawn over a hockey rink."},
		{"  Is this a rink?  ", " Is this a rink?"},
		{"", ""},
		{"   ", ""},
	} {
		c := &Chart{ID: "o", Marks: []Mark{
			Line{Name: "f", X: Floats{0, 10}, Y: []float64{0, 10}},
			Shape{Figures: []Figure{ShapeCircle(5, 5, 1)}, Label: tc.label},
			RuleX{X: Floats{5}},
		}}
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		// The shape's sentence comes after the axes and before the
		// other annotations' sentences.
		want := "Line chart of f. X axis 0 to 10. Y axis 0 to 10." + tc.want + " Marked: at 5."
		if d := p.description(); d != want {
			t.Errorf("label %q: description %q, want %q", tc.label, d, want)
		}
	}
}

// samePath reports whether two path data strings have the same commands
// and flags and numbers within 0.011 of each other.
func samePath(a, b string) bool {
	split := func(s string) []string {
		return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' })
	}
	tok := func(s string) []string {
		var out []string
		for _, f := range split(s) {
			for f != "" {
				if c := f[0]; c >= 'A' && c <= 'Z' {
					out = append(out, f[:1])
					f = f[1:]
					continue
				}
				i := strings.IndexFunc(f, func(r rune) bool { return r >= 'A' && r <= 'Z' })
				if i < 0 {
					i = len(f)
				}
				out = append(out, f[:i])
				f = f[i:]
			}
		}
		return out
	}
	ta, tb := tok(a), tok(b)
	if len(ta) != len(tb) {
		return false
	}
	for i := range ta {
		x, errX := strconv.ParseFloat(ta[i], 64)
		y, errY := strconv.ParseFloat(tb[i], 64)
		if errX != nil || errY != nil {
			if ta[i] != tb[i] {
				return false
			}
			continue
		}
		if math.Abs(x-y) > 0.011 {
			return false
		}
	}
	return true
}
