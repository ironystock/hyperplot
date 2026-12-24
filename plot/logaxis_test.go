package plot

import (
	"bytes"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// logAxes are the three ways to put a chart on log axes.
var logAxes = []struct {
	name string
	x, y bool
}{{"x", true, false}, {"y", false, true}, {"both", true, true}}

// TestLogMarks draws every mark on a log x axis, a log y axis and both:
// each is either drawn, and meets the spec, or refused with an error that
// says why. A mark without axes, such as a Pie, is drawn as if Log were
// not set. No combination may be left out, new marks included: the kinds
// are counted against markTypes.
func TestLogMarks(t *testing.T) {
	fx, ys := Floats{1, 10, 100}, []float64{2, 30, 400}
	cats := Categories{"a", "b", "c"}
	line := Line{Name: "l", X: fx, Y: ys}
	const (
		noZero   = "need a linear Y axis; a log axis has no zero"
		noCats   = "hyperplot: X axis: Log needs Floats x values; mark 0 "
		shapeX   = `hyperplot: mark 1 (Shape): a Shape needs linear axes, but the X axis has Log`
		shapeY   = `hyperplot: mark 1 (Shape): a Shape needs linear axes, but the Y axis has Log`
		cellsXY  = "a log axis would not draw them even"
		evenBins = "bins need a linear X axis; a log axis would not draw them evenly wide"
	)
	cases := []struct {
		name  string
		marks []Mark
		stack bool
		x, y  string // the error on a log x and on a log y axis, "" for drawn
	}{
		{"Line", []Mark{line}, false, "", ""},
		{"Line, points, step", []Mark{Line{Name: "l", X: fx, Y: ys, Points: true, Curve: CurveStep}}, false, "", ""},
		{"Line, monotone, stacked", []Mark{Line{Name: "l", X: fx, Y: ys, Curve: CurveMonotone}}, true, "", ""},
		{"Line, times", []Mark{Line{Name: "l", X: minutes(3, 10), Y: ys}}, false, noCats + `(Line "l") has Times`, ""},
		{"Line, categories", []Mark{Line{Name: "l", X: cats, Y: ys}}, false, noCats + `(Line "l") has Categories`, ""},
		{"Line, no times yet", []Mark{Line{Name: "l", X: Times{}}}, false, noCats + `(Line "l") has Times`, ""},
		{"Area", []Mark{Area{Name: "a", X: fx, Y: ys}}, false, "", `hyperplot: mark 0 (Area "a"): areas ` + noZero},
		{"Area, Base", []Mark{Area{Name: "a", X: fx, Y: ys, Base: []float64{1, 1, 1}}}, false, "", `hyperplot: mark 0 (Area "a"): areas ` + noZero},
		{"Area, stacked", []Mark{Area{Name: "a", X: fx, Y: ys}, Area{Name: "b", X: fx, Y: ys}}, true, "", `hyperplot: mark 0 (Area "a"): areas ` + noZero},
		{"Bar", []Mark{Bar{Name: "b", X: cats, Y: ys}}, false, noCats + `(Bar "b") has Categories`, `hyperplot: mark 0 (Bar "b"): bars ` + noZero},
		{"Bar, stacked", []Mark{Bar{Name: "b", X: cats, Y: ys}, Bar{Name: "c", X: cats, Y: ys}}, true, noCats + `(Bar "b") has Categories`, `hyperplot: mark 0 (Bar "b"): bars ` + noZero},
		{"Dot", []Mark{Dot{Name: "d", X: fx, Y: ys, Labels: []string{"p", "", "r"}}}, false, "", ""},
		{"Dot, bubbles", []Mark{Dot{Name: "d", X: fx, Y: ys, Size: []float64{1, 20, 300}}}, false, "", ""},
		{"Dot, symbols", []Mark{Dot{Name: "d", X: fx, Y: ys, Symbol: "x", Symbols: []string{"", "circle", "triangle"}}}, false, "", ""},
		{"Waterfall", []Mark{Waterfall{Name: "w", X: cats, Y: ys}}, false, noCats + `(Waterfall "w") has Categories`, `hyperplot: mark 0 (Waterfall "w"): waterfalls ` + noZero},
		{"Box, samples", []Mark{Box{Name: "x", X: cats, Samples: [][]float64{ys, ys, ys}}}, false, noCats + `(Box "x") has Categories`, ""},
		{"Box, stats", []Mark{Box{Name: "x", X: cats[:1], Stats: []BoxStats{{1, 2, 3, 40, 500}}}}, false, noCats + `(Box "x") has Categories`, ""},
		{"Candle", []Mark{Candle{Name: "c", X: fx, Open: ys, High: []float64{3, 40, 500}, Low: []float64{1, 20, 300}, Close: ys}}, false, `hyperplot: mark 0 (Candle "c"): candles need a linear X axis; a log axis would not draw them evenly wide`, ""},
		{"Cells", []Mark{Cells{Name: "h", X0: 1, Y0: 1, Size: 1, Cols: 2, Values: []float64{1, 2, 3, 4}, Thresholds: []float64{2}}}, false, `hyperplot: mark 0 (Cells "h"): cells need a linear X axis; ` + cellsXY, `hyperplot: mark 0 (Cells "h"): cells need a linear Y axis; ` + cellsXY},
		{"Bins", []Mark{Bins{Name: "n", Edges: Floats{1, 2, 3, 4}, Y: ys}}, false, `hyperplot: mark 0 (Bins "n"): ` + evenBins, `hyperplot: mark 0 (Bins "n"): bins ` + noZero},
		{"Bins, stacked", []Mark{Bins{Name: "n", Edges: Floats{1, 2, 3, 4}, Y: ys}, Bins{Name: "m", Edges: Floats{1, 2, 3, 4}, Y: ys}}, true, `hyperplot: mark 0 (Bins "n"): ` + evenBins, `hyperplot: mark 0 (Bins "n"): bins ` + noZero},
		{"Bins, times", []Mark{Bins{Name: "n", Edges: minutes(4, 10), Y: ys}}, false, noCats + `(Bins "n") has Times`, `hyperplot: mark 0 (Bins "n"): bins ` + noZero},
		{"Bins, none yet", []Mark{Bins{Name: "n"}}, false, `hyperplot: mark 0 (Bins "n"): ` + evenBins, `hyperplot: mark 0 (Bins "n"): bins ` + noZero},
		{"Bins after a line", []Mark{line, Bins{Name: "n", Edges: Floats{1, 2, 3, 4}, Y: ys}}, false, `hyperplot: mark 1 (Bins "n"): ` + evenBins, `hyperplot: mark 1 (Bins "n"): bins ` + noZero},
		{"Bullet", []Mark{Bullet{Name: "b", X: cats, Y: ys, Target: ys}}, false, noCats + `(Bullet "b") has Categories`, `hyperplot: mark 0 (Bullet "b"): bullets ` + noZero},
		{"Dumbbell", []Mark{Dumbbell{Name: "a", X: cats, Y: ys}, Dumbbell{Name: "b", X: cats, Y: []float64{300, 20, -1}}}, false, noCats + `(Dumbbell "a") has Categories`, ""},
		{"Diverging", []Mark{Diverging{Name: "a", X: cats, Y: ys}, Diverging{Name: "b", X: cats, Y: ys}}, false, noCats + `(Diverging "a") has Categories`, `hyperplot: mark 0 (Diverging "a"): diverging bars ` + noZero},
		{"Line, end labels", []Mark{Line{Name: "l", X: cats, Y: ys, EndLabels: true}}, false, noCats + `(Line "l") has Categories`, ""},
		{"Gauge", []Mark{Gauge{Name: "g", Value: 2, Max: 3}}, false, "", ""},
		{"Pie", []Mark{Pie{Name: "p", X: cats, Y: ys}}, false, "", ""},
		{"Funnel", []Mark{Funnel{Name: "f", X: cats, Y: ys}}, false, "", `hyperplot: mark 0 (Funnel "f"): a Funnel needs a linear Y axis; a log axis has no zero`},
		{"Treemap", []Mark{Treemap{Name: "m", X: cats, Y: ys}}, false, "", ""},
		{"Heatmap", []Mark{Heatmap{Name: "h", X: cats, Rows: cats, Y: ys}}, false, "", ""},
		{"Radar", []Mark{Radar{Name: "r", X: cats, Y: ys}}, false, "", `hyperplot: mark 0 (Radar "r"): a Radar needs a linear Y axis; a log axis has no zero for the center`},
		{"Units", []Mark{Units{Name: "u", X: cats, Y: ys}}, false, "", ""},
		{"elBands", []Mark{elBands{names: []string{"2025"}, cats: cats, vals: [][]float64{ys}}}, false, "", ""},
		{"RuleY", []Mark{line, RuleY{Y: 20, Label: "SLO"}}, false, "", ""},
		{"RuleX", []Mark{line, RuleX{X: Floats{20}, Labels: []string{"knee"}}}, false, "", ""},
		{"SpanX", []Mark{line, SpanX{From: Floats{5}, To: Floats{50}}}, false, "", ""},
		{"SpanY", []Mark{line, SpanY{From: 5, To: 50, Label: "ok"}}, false, "", ""},
		{"Shape", []Mark{line, Shape{Label: "s", Figures: []Figure{ShapeRect(1, 2, 3, 4, 0)}}}, false, shapeX, shapeY},
	}
	covered := map[string]bool{}
	for _, tc := range cases {
		noAxes := false // an element mark, which ignores Log
		for _, m := range tc.marks {
			v, _ := markInfo(m)
			covered[v.kind] = true
			noAxes = noAxes || v.el != nil
		}
		for _, ax := range logAxes {
			t.Run(tc.name+"/"+ax.name, func(t *testing.T) {
				c := &Chart{ID: "l", Stack: tc.stack, X: Axis{Log: ax.x}, Y: Axis{Log: ax.y}, Marks: tc.marks}
				b, err := c.Render()
				// With both, either axis's error will do.
				var want []string
				if ax.x && tc.x != "" {
					want = append(want, tc.x)
				}
				if ax.y && tc.y != "" {
					want = append(want, tc.y)
				}
				if len(want) > 0 {
					if err == nil || !slices.Contains(want, err.Error()) {
						t.Fatalf("error %v, want one of %q", err, want)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				table, err := c.Table()
				if err != nil {
					t.Fatal(err)
				}
				assertSpec(t, tc.name, b, []byte(table))
				for _, a := range []struct {
					attr string
					on   bool
				}{{"data-hp-x", ax.x && !noAxes}, {"data-hp-y", ax.y && !noAxes}} {
					if got := strings.Contains(string(b), a.attr+`="log `); got != a.on {
						t.Errorf("%s is log: %v, want %v", a.attr, got, a.on)
					}
				}
			})
		}
	}
	if len(covered) != len(markTypes) {
		t.Errorf("this test draws %d kinds of mark of %d: add the new ones", len(covered), len(markTypes))
	}
}

func TestLogAxisErrors(t *testing.T) {
	line := []Mark{Line{Name: "p50", X: Floats{1, 2}, Y: []float64{1, 2}}}
	d := func(a, b float64) [2]float64 { return [2]float64{a, b} }
	for _, tc := range []struct {
		name string
		c    Chart
		want string // "" for none
	}{
		{"y from zero", Chart{Y: Axis{Log: true, Domain: d(0, 100)}}, "hyperplot: Y axis: a log scale needs a positive Domain, got [0, 100]"},
		{"x negative", Chart{X: Axis{Log: true, Domain: d(-1, 100)}}, "hyperplot: X axis: a log scale needs a positive Domain, got [-1, 100]"},
		{"y reversed to zero", Chart{Y: Axis{Log: true, Domain: d(100, 0)}}, "hyperplot: Y axis: a log scale needs a positive Domain, got [100, 0]"},
		{"y infinite", Chart{Y: Axis{Log: true, Domain: d(1, math.Inf(1))}}, "hyperplot: Y axis: a log scale needs a positive Domain, got [1, +Inf]"},
		{"y NaN", Chart{Y: Axis{Log: true, Domain: d(math.NaN(), 5)}}, "hyperplot: Y axis: a log scale needs a positive Domain, got [NaN, 5]"},
		{"y too narrow", Chart{Y: Axis{Log: true, Domain: d(1, 1.0000001)}}, "hyperplot: Y axis: the Domain [1, 1.0000001] is too narrow for a log scale"},
		{"y zero", Chart{Y: Axis{Log: true, Zero: true}}, "hyperplot: Y axis: Log and Zero cannot both be set"},
		{"x zero", Chart{X: Axis{Log: true, Zero: true}}, "hyperplot: X axis: Log and Zero cannot both be set"},
		{"equal scale x", Chart{EqualScale: true, X: Axis{Log: true, Domain: d(1, 10)}, Y: Axis{Domain: d(1, 10)}}, "hyperplot: EqualScale needs linear axes, but the X axis has Log"},
		{"equal scale y", Chart{EqualScale: true, X: Axis{Domain: d(1, 10)}, Y: Axis{Log: true, Domain: d(1, 10)}}, "hyperplot: EqualScale needs linear axes, but the Y axis has Log"},
		{"y positive", Chart{Y: Axis{Log: true, Domain: d(0.5, 100)}}, ""},
		{"y reversed", Chart{Y: Axis{Log: true, Domain: d(100, 0.5)}}, ""},
		{"y just wide enough", Chart{Y: Axis{Log: true, Domain: d(1, 1.000002)}}, ""},
		{"y equal ends are automatic", Chart{Y: Axis{Log: true, Domain: d(-3, -3)}}, ""},
		{"x zero, y log", Chart{X: Axis{Zero: true}, Y: Axis{Log: true}}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.c
			c.Marks = line
			b, err := c.Render()
			switch {
			case tc.want == "" && err != nil:
				t.Fatal(err)
			case tc.want == "":
				assertSpec(t, tc.name, b, nil)
			case err == nil || err.Error() != tc.want:
				t.Errorf("error %v, want %q", err, tc.want)
			}
		})
	}
}

// yTickTexts returns the text of the y tick labels.
func yTickTexts(p *plan) string {
	var out []string
	for _, tk := range p.yTicks {
		out = append(out, tk.text)
	}
	return strings.Join(out, " ")
}

func mustPlan(tb testing.TB, c *Chart) *plan {
	tb.Helper()
	p, err := newPlan(c)
	if err != nil {
		tb.Fatal(err)
	}
	return p
}

// TestLogDomain checks the automatic domain of a log axis and its ticks.
func TestLogDomain(t *testing.T) {
	for _, tc := range []struct {
		name   string
		ys     []float64
		domain [2]float64
		ticks  string
	}{
		{"three decades", []float64{1, 30, 900}, [2]float64{1, 1000}, "1 2 5 10 20 50 100 200 500 1K"},
		{"six decades", []float64{0.004, 1700}, [2]float64{0.002, 2000}, "0.01 0.1 1 10 100 1K"},
		{"within a decade", []float64{120, 480}, [2]float64{100, 500}, "100 150 200 250 300 350 400 450 500"},
		{"one value", []float64{30, 30}, [2]float64{5, 100}, "5 10 20 50 100"},
		{"values a millionth apart", []float64{30, 30.00001}, [2]float64{5, 100}, "5 10 20 50 100"},
		{"none", []float64{math.NaN(), math.NaN()}, [2]float64{1, 10}, "1 2 5 10"},
		{"all at or below zero", []float64{0, -4}, [2]float64{1, 10}, "1 2 5 10"},
		{"some at or below zero", []float64{0, 40}, [2]float64{10, 200}, "10 20 50 100 200"},
		{"the largest", []float64{1e300, 1e300}, [2]float64{2e299, 1e300}, ""},
		{"the smallest", []float64{5e-324, 5e-324}, [2]float64{5e-324, 2e-323}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := []float64{1, 2, 3}[:len(tc.ys)]
			c := &Chart{ID: "d", Y: Axis{Log: true}, Marks: []Mark{Line{Name: "v", X: Floats(x), Y: tc.ys}}}
			p := mustPlan(t, c)
			if got := p.y.Domain(); got != tc.domain {
				t.Errorf("domain %v, want %v", got, tc.domain)
			}
			if got := yTickTexts(p); tc.ticks != "" && got != tc.ticks {
				t.Errorf("ticks %q, want %q", got, tc.ticks)
			}
			assertSpec(t, tc.name, mustRender(t, c), nil)
			// The same column on x.
			c = &Chart{ID: "d", X: Axis{Log: true}, Marks: []Mark{Dot{Name: "v", X: Floats(tc.ys), Y: x}}}
			if got := mustPlan(t, c).x.lin.Domain(); got != tc.domain {
				t.Errorf("x domain %v, want %v", got, tc.domain)
			}
			assertSpec(t, tc.name+" on x", mustRender(t, c), nil)
		})
	}
}

// TestLogTicksApart checks that the y labels of a short log chart do not
// overlap: ticks crowd toward the top of a decade.
func TestLogTicksApart(t *testing.T) {
	for h := 90.0; h <= 400; h += 5 {
		for _, d := range [][2]float64{{100, 500}, {1, 9}, {1, 10}, {2, 14}, {9, 95}, {3350, 17350}, {0.0039, 0.05}, {1, 700}, {1, 1e5}, {4.62, 5.21}} {
			for _, n := range []int{0, 12} {
				c := &Chart{Height: h, Y: Axis{Log: true, Domain: d, Ticks: n}, Marks: []Mark{Line{X: Floats{1, 2}, Y: d[:]}}}
				p := mustPlan(t, c)
				for i := 1; i < len(p.yTicks); i++ {
					if gap := math.Abs(p.yTicks[i].v - p.yTicks[i-1].v); gap < p.fTick {
						t.Errorf("height %v, domain %v, Ticks %d: %q are %.1f px apart", h, d, n, yTickTexts(p), gap)
						break
					}
				}
			}
		}
	}
}

// TestLogDropped checks that values at or below zero are missing on a log
// axis (no point, "–" in a row that others share), are counted in the
// description when they would have been drawn otherwise, and leave the
// caller's columns alone.
func TestLogDropped(t *testing.T) {
	nan := math.NaN()
	for _, tc := range []struct {
		name   string
		x, y   bool
		xDom   [2]float64
		marks  []Mark
		points int // hover positions
		want   string
	}{
		{
			"line, y", false, true,
			[2]float64{},
			[]Mark{Line{Name: "a", X: Floats{1, 2, 3, 4}, Y: []float64{1, 0, 30, 900}}},
			3, " Y axis 1 to 1,000, log scale. 1 value at or below zero is not shown.",
		},
		{
			"missing values do not count", false, true,
			[2]float64{},
			[]Mark{Line{Name: "a", X: Floats{1, 2, nan, 4, 5}, Y: []float64{1, nan, 0, -2, 0}}},
			1, " 2 values at or below zero are not shown.",
		},
		{
			"x and y at once count once", true, true,
			[2]float64{},
			[]Mark{Dot{Name: "a", X: Floats{0, -1, 3, 4}, Y: []float64{0, 5, -3, 7}}},
			1, " 3 values at or below zero are not shown.",
		},
		{
			"outside a fixed x domain", false, true,
			[2]float64{2, 4},
			[]Mark{Line{Name: "a", X: Floats{1, 2, 3, 9}, Y: []float64{0, 5, 0, 0}}},
			1, " 1 value at or below zero is not shown.",
		},
		{
			"bubbles without a size do not count", false, true,
			[2]float64{},
			[]Mark{Dot{Name: "a", X: Floats{1, 2, 3}, Y: []float64{0, 0, 5}, Size: []float64{1, -1, 2}}},
			1, " 1 value at or below zero is not shown. Size, 2 (shown as area).",
		},
		{
			"areas on x", true, false,
			[2]float64{},
			[]Mark{Area{Name: "a", X: Floats{0, 10, 100}, Y: []float64{-1, 0, 5}}},
			2, " X axis 10 to 100, log scale. Y axis 0 to 5. 1 value at or below zero is not shown.",
		},
		{
			"nothing left", false, true,
			[2]float64{},
			[]Mark{Line{Name: "a", X: Floats{1, 2}, Y: []float64{0, -1}}},
			0, " No data. X axis 1 to 2. 2 values at or below zero are not shown.",
		},
		{
			"nothing left on x", true, false,
			[2]float64{},
			[]Mark{Line{Name: "a", X: Floats{0, -2}, Y: []float64{1, 1}}},
			0, " No data. 2 values at or below zero are not shown.",
		},
		{
			"candles", false, true,
			[2]float64{},
			[]Mark{Candle{
				Name: "c", X: Floats{1, 2, 3, 4}, Open: []float64{5, 5, 5, 5}, Close: []float64{6, 6, 6, 6},
				High: []float64{9, 9, 9, 1}, Low: []float64{2, 0, -3, 0},
			}},
			1, " 2 candles with a price at or below zero are not shown. 1 candle closed up (hollow) and 0 down (filled). 1 candle is out of order and not shown.",
		},
		{
			"samples", false, true,
			[2]float64{},
			[]Mark{Box{Name: "b", X: Categories{"a", "b"}, Samples: [][]float64{{0, 1, 2, 3, nan}, {-1, 0}}}},
			1, " 3 samples at or below zero are left out.",
		},
		{
			"summaries", false, true,
			[2]float64{},
			[]Mark{Box{Name: "b", X: Categories{"a", "b", "c"}, Stats: []BoxStats{{0, 1, 2, 3, 4}, {1, 2, 3, 4, 5}, {0, 4, 2, 3, 9}}}},
			1, " 1 summary with a value at or below zero is not shown. 1 summary is out of order and not shown.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &Chart{ID: "d", X: Axis{Log: tc.x, Domain: tc.xDom}, Y: Axis{Log: tc.y}, Marks: tc.marks}
			before := snapshot(tc.marks)
			p := mustPlan(t, c)
			if got := p.description(); !strings.Contains(got, tc.want) {
				t.Errorf("description %q, want %q in it", got, tc.want)
			}
			b := mustRender(t, c)
			table, err := c.Table()
			if err != nil {
				t.Fatal(err)
			}
			assertSpec(t, tc.name, b, []byte(table))
			got := 0
			for _, s := range p.series {
				for i, y := range s.pyHi {
					if !math.IsNaN(y) && p.xInDomain(s, i) {
						got++
					}
				}
			}
			if got != tc.points {
				t.Errorf("%d points drawn in the domain, want %d", got, tc.points)
			}
			if after := snapshot(tc.marks); after != before {
				t.Errorf("the marks changed:\n%s\nwas\n%s", after, before)
			}
		})
	}
	// Quartiles are those of the samples above zero.
	s := mustPlan(t, &Chart{Y: Axis{Log: true}, Marks: []Mark{
		Box{X: Categories{"a"}, Samples: [][]float64{{-5, 0, 1, 2, 3}}},
	}}).series[0]
	if b := s.box[0]; b.med != 2 || b.n != 3 || b.low != 1 {
		t.Errorf("box %+v, want the median 2 of 3 samples from 1", b)
	}
}

// TestLogSymbols checks a dot drawn as a symbol on log axes: it stands
// where its circle would, and a point that a log axis leaves out takes its
// symbol with it, so that the others keep theirs.
func TestLogSymbols(t *testing.T) {
	dot := Dot{Name: "d", X: Floats{1, 10, 0, 100, 1000}, Y: []float64{2, 0, 5, 30, 400}}
	c := &Chart{ID: "s", X: Axis{Log: true}, Y: Axis{Log: true}, Marks: []Mark{dot}}
	circles := regexp.MustCompile(`<circle class="hp-dot" cx="([^"]+)" cy="([^"]+)"`).FindAllStringSubmatch(string(mustRender(t, c)), -1)
	dot.Symbols = []string{"x", "square", "triangle", "diamond", "triangle-down"}
	c.Marks = []Mark{dot}
	out := mustRender(t, c)
	table, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	assertSpec(t, "symbols", out, []byte(table))
	paths := regexp.MustCompile(`<path class="hp-dot" d="M([^,]+),([^H]+)H.*? data-hp-symbol="([^"]+)"`).FindAllStringSubmatch(string(out), -1)
	names := []string{"x", "diamond", "triangle-down"} // points 0, 3 and 4
	if len(circles) != len(names) || len(paths) != len(names) {
		t.Fatalf("%d circles and %d symbols, want %d of each", len(circles), len(paths), len(names))
	}
	for i, want := range names {
		if m := paths[i]; m[3] != want || m[1] != circles[i][1] || m[2] != circles[i][2] {
			t.Errorf("symbol %d is %q at %s,%s; want %q at %s,%s", i, m[3], m[1], m[2], want, circles[i][1], circles[i][2])
		}
	}
	if want := "2 values at or below zero are not shown."; !strings.Contains(string(out), want) {
		t.Errorf("no %q in the description", want)
	}
}

// TestLogMissingRow checks what a value at or below zero reads as beside
// another series' value: a dash, never 0.
func TestLogMissingRow(t *testing.T) {
	c := &Chart{ID: "r", Y: Axis{Log: true}, Marks: []Mark{
		Line{Name: "a", X: Floats{1, 2}, Y: []float64{10, 0}},
		Line{Name: "b", X: Floats{1, 2}, Y: []float64{20, 25}},
	}}
	b := string(mustRender(t, c))
	if want := `"v":[[1,"a","–"],[2,"b","25"]]`; !strings.Contains(b, want) {
		t.Errorf("%s not in the metadata:\n%s", want, b)
	}
}

// TestLogAnnotations checks the rules and ranges at or below zero: a rule
// has no place there, and a range that starts there runs from the edge of
// the plot. Neither moves the domain, or is written as NaN.
func TestLogAnnotations(t *testing.T) {
	line := Line{Name: "a", X: Floats{1, 100}, Y: []float64{1, 100}}
	c := &Chart{ID: "a", X: Axis{Log: true}, Y: Axis{Log: true}, Marks: []Mark{
		line,
		RuleY{Y: 0, Label: "zero"},
		RuleY{Y: -3},
		RuleX{X: Floats{0, 10, -2}, Labels: []string{"none", "ten", "minus"}},
		SpanX{From: Floats{0, -4, 5}, To: Floats{4, -1, 20}},
		SpanY{From: -1, To: 5, Label: "low"},
		SpanY{From: -1, To: 0, Label: "gone"},
	}}
	p := mustPlan(t, c)
	if d := p.y.Domain(); d != [2]float64{1, 100} {
		t.Errorf("y domain %v, want [1 100]", d)
	}
	if d := p.x.lin.Domain(); d != [2]float64{1, 100} {
		t.Errorf("x domain %v, want [1 100]", d)
	}
	b := mustRender(t, c)
	assertSpec(t, "annotations", b, nil)
	if bytes.Contains(b, []byte("NaN")) {
		t.Errorf("NaN in the output:\n%s", b)
	}
	if n := bytes.Count(b, []byte(`class="hp-rule`)); n != 1 {
		t.Errorf("%d rules drawn, want 1", n)
	}
	if n := bytes.Count(b, []byte(`class="hp-span`)); n != 3 {
		t.Errorf("%d ranges drawn, want 3", n)
	}
	desc := p.description()
	for _, want := range []string{"Marked: ten at 10.", "0 to 4", "low from -1 to 5"} {
		if !strings.Contains(strings.ReplaceAll(desc, "−", "-"), want) {
			t.Errorf("description %q lacks %q", desc, want)
		}
	}
	for _, not := range []string{"zero", "none", "minus", "gone"} {
		if strings.Contains(desc, not) {
			t.Errorf("description %q mentions %q", desc, not)
		}
	}
	// Alone, a range widens the domain by the end the axis can place.
	p = mustPlan(t, &Chart{Y: Axis{Log: true}, Marks: []Mark{Line{X: Floats{1, 2}, Y: []float64{20, 30}}, SpanY{From: 0, To: 3000}}})
	if d := p.y.Domain(); d != [2]float64{20, 5000} {
		t.Errorf("y domain %v, want [20 5000]", d)
	}
}

// TestLogPositions checks the drawn pixels against the logarithm.
func TestLogPositions(t *testing.T) {
	xs, ys := Floats{1, 10, 40, 1000}, []float64{0.01, 3, 100, 1}
	p := mustPlan(t, &Chart{X: Axis{Log: true}, Y: Axis{Log: true}, Marks: []Mark{Dot{X: xs, Y: ys}}})
	for i := range xs {
		wx := p.l + (p.r-p.l)*math.Log10(xs[i])/3
		wy := p.b - (p.b-p.t)*(math.Log10(ys[i])+2)/4
		if s := p.series[0]; math.Abs(s.px[i]-wx) > 1e-9 || math.Abs(s.pyHi[i]-wy) > 1e-9 {
			t.Errorf("point %d at (%v, %v), want (%v, %v)", i, s.px[i], s.pyHi[i], wx, wy)
		}
	}
}

// TestLogStackedAreas checks that areas stack on a log x axis as on a
// linear one: x only places them.
func TestLogStackedAreas(t *testing.T) {
	chart := func(log bool) *plan {
		x := Floats{1, 10, 100}
		return mustPlan(t, &Chart{Stack: true, X: Axis{Log: log}, Marks: []Mark{
			Area{Name: "a", X: x, Y: []float64{1, 2, 3}}, Area{Name: "b", X: x, Y: []float64{4, 5, 6}},
		}})
	}
	lin, log := chart(false), chart(true)
	for i := range lin.series {
		if !slices.Equal(lin.series[i].hi, log.series[i].hi) || !slices.Equal(lin.series[i].lo, log.series[i].lo) {
			t.Errorf("series %d stacks differently on a log axis", i)
		}
	}
}

// TestLogBubblesFit checks that automatic log domains hold every bubble
// whole, that an end they move reads as three digits at most, and that a
// fixed domain stays as it is.
func TestLogBubblesFit(t *testing.T) {
	dot := Dot{Name: "d", X: Floats{1, 30, 1000}, Y: []float64{1, 50, 100}, Size: []float64{100, 20, 100}}
	c := &Chart{ID: "b", X: Axis{Log: true}, Y: Axis{Log: true}, Bubble: BubbleScale{Radius: 30}, Marks: []Mark{dot}}
	p := mustPlan(t, c)
	assertSpec(t, "bubbles", mustRender(t, c), nil)
	s := p.series[0]
	const eps = 1e-6
	for i, r := range s.rad {
		if s.px[i]-r < p.l-eps || s.px[i]+r > p.r+eps || s.pyHi[i]-r < p.t-eps || s.pyHi[i]+r > p.b+eps {
			t.Errorf("bubble %d (%v, %v) r %v leaves the plot [%v %v %v %v]", i, s.px[i], s.pyHi[i], r, p.l, p.t, p.r, p.b)
		}
	}
	short := regexp.MustCompile(`^\d(\.\d{1,2})?e[+-]\d+$`)
	for _, d := range [][2]float64{p.x.lin.Domain(), p.y.Domain()} {
		for _, v := range d {
			if txt := strconvE(v); !short.MatchString(txt) {
				t.Errorf("domain %v: %s has more than three digits", d, txt)
			}
		}
	}
	c.Y.Domain, c.X.Domain = [2]float64{1, 100}, [2]float64{1, 1000}
	p = mustPlan(t, c)
	if p.y.Domain() != c.Y.Domain || p.x.lin.Domain() != c.X.Domain {
		t.Errorf("fixed domains drawn as %v, %v", p.x.lin.Domain(), p.y.Domain())
	}
}

func TestRoundOut(t *testing.T) {
	for _, tc := range []struct{ v, down, up float64 }{
		{1234, 1230, 1240},
		{0.34567, 0.345, 0.346},
		{100, 100, 100},
		{0.001, 0.001, 0.001},
		{9999, 9990, 10000},
		{3e-5, 3e-5, 3e-5},
		{0, 0, 0},
		{5e-324, 5e-324, 5e-324},
	} {
		if d, u := roundOut(tc.v, false), roundOut(tc.v, true); d != tc.down || u != tc.up {
			t.Errorf("roundOut(%v) = %v, %v, want %v, %v", tc.v, d, u, tc.down, tc.up)
		}
	}
}

// logMutations break the log rules of spec/spec.md §4.2 in the log-y and
// log-x references: a positive ascending domain, and keys inside it that
// map through its logarithm. TestCheckersAgree gives them to hpcheck too.
var logMutations = map[string][]struct{ name, from, to string }{
	"log-y": {
		{"kind", `"log 1 1000"`, `"log2 1 1000"`},
		{"from zero", `"log 1 1000"`, `"log 0 1000"`},
		{"negative", `"log 1 1000"`, `"log -1 1000"`},
		{"reversed", `"log 1 1000"`, `"log 1000 1"`},
		{"no domain", `"log 1 1000"`, `"log"`},
	},
	"log-x": {
		{"from zero", `"log 1 1000"`, `"log 0 1000"`},
		{"reversed", `"log 1 1000"`, `"log 1000 1"`},
		{"number form", `"log 1 1000"`, `"log 1.0 1000"`},
		{"other domain", `"log 1 1000"`, `"log 1 2000"`},
		{"linear", `"log 1 1000"`, `"linear 1 1000"`},
		// hpcheck divided by zero here.
		{"equal logarithms", `"log 1 1000"`, `"log 1000 1000.0000000000001"`},
		{"a key past the domain", `"k":"1000"`, `"k":"1001"`},
		{"a key of zero", `"k":"1"`, `"k":"0"`},
		{"a negative key", `"k":"1"`, `"k":"-1"`},
		{"a key elsewhere", `"k":"10"`, `"k":"11"`},
		{"a key form", `"k":"10"`, `"k":"10.0"`},
	},
}

// TestSpecCheckLog makes sure the log rules of the spec checks report what
// breaks them.
func TestSpecCheckLog(t *testing.T) {
	for name, muts := range logMutations {
		chart := readFile(t, "../spec/conformance/"+name+"/chart.svg")
		if v := checkSpec(chart, nil); len(v) > 0 {
			t.Fatalf("%s: valid chart reported: %v", name, v)
		}
		for _, m := range muts {
			bad := bytes.Replace(chart, []byte(m.from), []byte(m.to), 1)
			if bytes.Equal(bad, chart) {
				t.Fatalf("%s/%s: %q not in the chart", name, m.name, m.from)
			}
			if v := checkSpec(bad, nil); len(v) == 0 {
				t.Errorf("%s/%s: not reported", name, m.name)
			}
		}
	}
}

// FuzzRenderLog draws lines, dots, bubbles, areas, boxes, rules and ranges
// from any values on log axes: it must never fail or panic, and the output
// must meet the spec, whose checks map each row's key through the log
// domain.
func FuzzRenderLog(f *testing.F) {
	f.Add(1.0, 30.0, 900.0, uint16(0))
	f.Add(0.0, -4.0, 17.0, uint16(0x7ff))
	f.Add(5e-324, 1e300, 1.0, uint16(0x3ff))
	f.Add(1e300, 1e300, 1e300, uint16(0x1b))
	f.Add(1.0, 1.000001, 1.0000015, uint16(0x43))
	f.Add(math.NaN(), math.Inf(1), -1e300, uint16(0x23))
	f.Add(0.5, 30.0, 900.0, uint16(0x7803)) // symbols
	f.Fuzz(func(t *testing.T, a, b, c float64, flags uint16) {
		vals := [3]float64{a, b, c}
		at := func(i int) float64 { return vals[i%3] * float64(1+i/3) }
		n := int(flags >> 12)
		x, ys, zs := make(Floats, n), make([]float64, n), make([]float64, n)
		for i := range n {
			x[i], ys[i], zs[i] = at(i), at(i+1), at(i+2)
		}
		ch := &Chart{
			ID: "f", X: Axis{Log: flags&1 != 0}, Y: Axis{Log: flags&2 != 0}, Stack: flags&4 != 0,
			Width: 60 + float64(flags>>3&3)*200, Height: 50 + float64(flags>>5&3)*150,
		}
		dot := Dot{Name: "dot", X: x, Y: zs}
		if flags&128 != 0 {
			dot.Size = ys
		} else if flags&2048 != 0 {
			dot.Symbols = make([]string, n)
			for i := range n {
				dot.Symbols[i] = dotSymbols[i%len(dotSymbols)].name
			}
		}
		ch.Marks = []Mark{
			Line{Name: "line", X: x, Y: ys, Points: true},
			dot,
			RuleX{X: x},
			SpanX{From: x, To: Floats(ys)},
			SpanY{From: a, To: b},
			RuleY{Y: c},
		}
		if !ch.Y.Log {
			ch.Marks = append(ch.Marks, Area{Name: "area", X: x, Y: ys})
		}
		if !ch.X.Log && flags&256 != 0 {
			cats := make(Categories, n)
			samples := make([][]float64, n)
			for i := range n {
				cats[i], samples[i] = string(rune('a'+i)), []float64{at(i), at(i + 1), at(i + 2), at(i + 3)}
			}
			ch.Marks = []Mark{Box{Name: "box", X: cats, Samples: samples, MinMax: flags&512 != 0}, SpanY{From: a, To: b}}
		}
		if ch.Y.Log && flags&1024 != 0 && a > 0 && b > 0 && wideLog(math.Min(a, b), math.Max(a, b)) && valid(a) && valid(b) {
			ch.Y.Domain = [2]float64{a, b}
		}
		out, err := ch.Render()
		if err != nil {
			t.Fatal(err)
		}
		table, err := ch.Table()
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(out, []byte("NaN")) || bytes.Contains(out, []byte("Inf")) {
			t.Fatalf("NaN or Inf in the output:\n%s", out)
		}
		assertSpec(t, "fuzz", out, []byte(table))
	})
}

// TestSpecCheckLogSubnormal: the check maps a key through a domain that
// starts at a subnormal number as the renderer does, although math.Log10
// misreads such numbers on some platforms (amd64).
func TestSpecCheckLogSubnormal(t *testing.T) {
	c := &Chart{ID: "s", X: Axis{Log: true, Domain: [2]float64{4.392108776e-315, 500}}, Marks: []Mark{
		Dot{Name: "d", X: Floats{4.6e-284, 1}, Y: []float64{1, 2}},
	}}
	assertSpec(t, "subnormal", mustRender(t, c), nil)
}

// strconvE writes v in the shortest scientific form that reads back as v.
func strconvE(v float64) string { return strconv.FormatFloat(v, 'e', -1, 64) }

// snapshot writes the marks' columns, to compare before and after.
func snapshot(ms []Mark) string { return fmt.Sprintf("%#v", ms) }
