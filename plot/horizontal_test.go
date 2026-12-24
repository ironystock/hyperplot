package plot

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ironystock/hyperplot/internal/textwidth"
)

var regions = Categories{"North", "South", "West"}

func hbar(name string, y ...float64) Bar { return Bar{Name: name, X: regions, Y: y} }

func hdot(name string, y ...float64) Dot { return Dot{Name: name, X: regions, Y: y} }

func hchart(marks ...Mark) *Chart {
	return &Chart{ID: "h", Title: "Revenue", Width: 480, Horizontal: true, Marks: marks}
}

// TestHorizontalMarks holds every kind of mark, with the options that
// change its meaning, to one of two outcomes with Chart.Horizontal: this
// error, or a chart that passes the spec's checks. Its table is that of the
// upright chart in mode band, but for its first heading.
func TestHorizontalMarks(t *testing.T) {
	ys := []float64{3, -1, nan}
	fx := Floats{1, 2, 3}
	sum := BoxStats{Low: 1, Q1: 2, Median: 3, Q3: 4, High: 9}
	no := func(i int, m, kind string) string {
		return fmt.Sprintf(`hyperplot: mark %d (%s): a Horizontal chart cannot draw %s; it draws Bar, Box, Bullet, Diverging, Dot, Dumbbell, Funnel and Units`, i, m, kind)
	}
	cats := func(i int, m string) string {
		return fmt.Sprintf(`hyperplot: mark %d (%s): a Horizontal chart needs Categories x values`, i, m)
	}
	bar := hbar("b", 1, 2, 3)
	cases := []struct {
		name  string
		marks []Mark
		stack bool
		want  string // the error, "" for drawn
	}{
		{"Line", []Mark{Line{Name: "l", X: regions, Y: ys}}, false, no(0, `Line "l"`, "a Line")},
		{"Line after a bar", []Mark{bar, Line{X: regions, Y: ys}}, false, no(1, "Line", "a Line")},
		{"Line, end labels", []Mark{Line{Name: "l", X: regions, Y: ys, EndLabels: true}}, false, no(0, `Line "l"`, "a Line")},
		{"Area", []Mark{Area{Name: "a", X: fx, Y: ys}}, false, no(0, `Area "a"`, "an Area")},
		{"Bins", []Mark{Bins{Name: "n", Edges: Floats{0, 1}, Y: []float64{1}}}, false, no(0, `Bins "n"`, "Bins")},
		{"Waterfall", []Mark{Waterfall{Name: "w", X: regions, Y: ys}}, false, no(0, `Waterfall "w"`, "a Waterfall")},
		{"Candle", []Mark{Candle{Name: "c", X: regions, Open: ys, High: ys, Low: ys, Close: ys}}, false, no(0, `Candle "c"`, "a Candle")},
		{"Cells", []Mark{Cells{Name: "h", Size: 1, Cols: 1}}, false, no(0, `Cells "h"`, "Cells")},
		{"Pie", []Mark{Pie{Name: "p", X: regions, Y: ys}}, false, no(0, `Pie "p"`, "a Pie")},
		{"Treemap", []Mark{Treemap{Name: "t", X: regions, Y: ys}}, false, no(0, `Treemap "t"`, "a Treemap")},
		{"Gauge", []Mark{Gauge{Name: "g", Max: 1}}, false, no(0, `Gauge "g"`, "a Gauge")},
		{"Heatmap", []Mark{Heatmap{Name: "h", X: regions, Rows: regions, Y: ys}}, false, no(0, `Heatmap "h"`, "a Heatmap")},
		{"Radar", []Mark{Radar{Name: "r", X: regions, Y: ys}}, false, no(0, `Radar "r"`, "a Radar")},
		{"elBands", []Mark{elBands{}}, false, no(0, "elBands", "a elBands")},
		{"Shape", []Mark{bar, Shape{Figures: []Figure{ShapeCircle(0, 0, 1)}}}, false, no(1, "Shape", "a Shape")},

		{"Dot, floats", []Mark{Dot{Name: "d", X: fx, Y: ys}}, false, cats(0, `Dot "d"`)},
		{"Dot, no times yet", []Mark{Dot{Name: "d", X: Times{}}}, false, cats(0, `Dot "d"`)},
		{"RuleX, floats", []Mark{bar, RuleX{X: fx}}, false, cats(1, "RuleX")},
		{"SpanX, times", []Mark{bar, SpanX{From: minutes(1, 1), To: minutes(1, 1)}}, false, cats(1, "SpanX")},
		{"bars and boxes", []Mark{bar, Box{Name: "x", X: regions, Stats: []BoxStats{sum, sum, sum}}}, false, `hyperplot: mark 1 (Box "x") cannot share a chart with mark 0 (Bar "b"): a Box shares a chart only with other Box marks and annotations`},

		{"none", nil, false, ""},
		{"Dot, no x yet", []Mark{Dot{Name: "d"}}, false, ""},
		{"Bar, empty", []Mark{Bar{Name: "b"}}, false, `hyperplot: mark 0 (Bar "b"): X must list at least one category`},
		{"Bar", []Mark{Bar{Name: "b", X: regions, Y: ys}}, false, ""},
		{"Bar, grouped", []Mark{bar, &Bar{Name: "c", X: regions, Y: ys}}, false, ""},
		{"Bar, stacked", []Mark{bar, Bar{Name: "c", X: regions, Y: ys}, Bar{Name: "d", X: regions, Y: ys}}, true, ""},
		{"Bar, keys and class", []Mark{Bar{Name: "b", X: regions, Y: ys, Keys: []string{"k1", "", "k3"}, Class: "team", Slot: 4}}, false, ""},
		{"Bar, other categories", []Mark{bar, Bar{Name: "c", X: Categories{"East", "North"}, Y: []float64{1, 2}}}, false, ""},
		{"Box, samples", []Mark{Box{Name: "x", X: regions, Samples: [][]float64{{1, 2, 3, 4, 90}, {1}, nil}}}, false, ""},
		{"Box, stats", []Mark{Box{Name: "x", X: regions, MinMax: true, Stats: []BoxStats{sum, {nan, nan, nan, nan, nan}, sum}}, Box{Name: "y", X: regions, Stats: []BoxStats{sum, sum, sum}}}, false, ""},
		{"Dot", []Mark{Dot{Name: "d", X: regions, Y: ys, Labels: []string{"p", "", "r"}, Radius: 6, LabelsAvoidLines: true}}, false, ""},
		{"Dot, bubbles", []Mark{Dot{Name: "d", X: regions, Y: []float64{1, 2, 3}, Size: []float64{1, 20, 300}}}, false, ""},
		{"Dot, symbols", []Mark{Dot{Name: "d", X: regions, Y: []float64{1, 2, 3}, Symbol: "x", Symbols: []string{"", "circle", "triangle"}}}, false, ""},
		{"Dot, omitted", []Mark{hdot("a", 1, 2, 3), Dot{Name: "d", X: regions, Y: ys, OmitMissing: true, Above: true}}, false, ""},
		{"Dot, repeated", []Mark{Dot{Name: "d", X: Categories{"North", "South", "North"}, Y: []float64{1, 2, 3}}}, false, ""},
		{"Dot, over bars", []Mark{bar, hdot("target", 2, 2, 2)}, false, ""},
		{"Dot, over boxes", []Mark{Box{Name: "x", X: regions, Stats: []BoxStats{sum, sum, sum}}, hdot("today", 2, 2, 2)}, false, `hyperplot: mark 1 (Dot "today") cannot share a chart with mark 0 (Box "x"): a Box shares a chart only with other Box marks and annotations`},
		{"Bullet", []Mark{Bullet{Name: "b", X: regions, Y: ys}}, false, ""},
		{"Bullet, targets", []Mark{Bullet{Name: "b", X: regions, Y: ys, Target: []float64{nan, 2, 2}}}, false, ""},
		{"Bullet, ranges", []Mark{Bullet{Name: "b", X: regions, Y: ys, Target: []float64{4, 2, nan}, Ranges: []Range{{-1, "low"}, {2, ""}, {5, "high"}}, Class: "team", Slot: 3}, RuleY{Y: 2, Label: "SLO"}}, false, ""},
		{"Dumbbell", []Mark{Dumbbell{Name: "a", X: regions, Y: ys}, Dumbbell{Name: "b", X: regions, Y: []float64{3, 2, 1}}}, false, ""},
		{"Dumbbell, three", []Mark{Dumbbell{Name: "a", X: regions, Y: ys}, Dumbbell{Name: "b", X: regions, Y: ys, Symbol: "x"}, &Dumbbell{Name: "c", X: regions, Y: ys}, RuleY{Y: 1, Label: "SLO"}}, true, ""},
		{"Diverging", []Mark{Diverging{Name: "a", X: regions, Y: ys}, Diverging{Name: "b", X: regions, Y: []float64{3, 2, 1}}}, false, ""},
		{"Diverging, neutral", []Mark{Diverging{Name: "a", X: regions, Y: ys}, &Diverging{Name: "n", X: regions, Y: ys, Neutral: true}, Diverging{Name: "b", X: regions, Y: ys}, RuleY{Y: -1, Label: "mean"}}, false, ""},
		{"RuleY", []Mark{bar, RuleY{Y: 2, Label: "SLO"}}, false, ""},
		{"RuleX", []Mark{bar, RuleX{X: Categories{"South"}, Labels: []string{"HQ"}}}, false, ""},
		{"SpanX", []Mark{bar, SpanX{From: Categories{"South"}, To: Categories{"West"}, Labels: []string{"new"}, Height: 12}}, false, ""},
		{"SpanY", []Mark{bar, SpanY{From: 1, To: 2, Label: "ok"}}, false, ""},
		{"Funnel", []Mark{Funnel{Name: "f", X: regions, Y: []float64{3, 2, 1}}}, false, ""},
		{"Units", []Mark{Units{Name: "u", X: regions, Y: ys}, Units{Name: "v", X: regions, Y: ys}}, false, ""},
	}
	covered := map[string]bool{}
	for _, tc := range cases {
		for _, m := range tc.marks {
			v, _ := markInfo(m)
			covered[v.kind] = true
		}
		t.Run(tc.name, func(t *testing.T) {
			c := hchart(tc.marks...)
			c.Stack = tc.stack
			_, err := c.Render()
			if tc.want != "" {
				if err == nil || err.Error() != tc.want {
					t.Fatalf("error %v\nwant  %s", err, tc.want)
				}
				if _, err := c.Table(); err == nil || err.Error() != tc.want {
					t.Errorf("Table: error %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			root, tips, _ := bubbleDOM(t, c)
			if tips.Mode != "el" {
				t.Errorf("mode %q, want el", tips.Mode)
			}
			for _, a := range []string{"data-hp-x", "data-hp-y"} {
				if v, ok := root.attr(a); ok {
					t.Errorf("%s=%q on a horizontal chart", a, v)
				}
			}
			if n := append(query(root, "line.hp-crosshair"), query(root, "rect.hp-band-hl")...); len(n) > 0 {
				t.Errorf("a horizontal chart holds %s", n[0].path())
			}
			if n := query(root, "[data-hp-i]"); len(n) != len(tips.Rows) {
				t.Errorf("%d row bands for %d rows", len(n), len(tips.Rows))
			}
			up := *c
			up.Horizontal = false
			if _, tips, _ := bubbleDOM(t, &up); tips.Mode != "band" && tips.Mode != "el" {
				return // dots alone, which an upright chart lists one by one
			}
			got, err := c.Table()
			if err != nil {
				t.Fatal(err)
			}
			want, err := up.Table()
			if err != nil {
				t.Fatal(err)
			}
			head := strings.NewReplacer(`<th scope="col">X</th>`, `<th scope="col">Category</th>`, `<th scope="col" rowspan="2">X</th>`, `<th scope="col" rowspan="2">Category</th>`)
			if want := head.Replace(string(want)); string(got) != want {
				t.Errorf("table\n%s\nwant the upright chart's\n%s", got, want)
			}
		})
	}
	if len(covered) != len(markTypes) {
		t.Errorf("this test draws %d kinds of mark of %d: add the new ones", len(covered), len(markTypes))
	}
}

// TestHorizontalOptions renders one chart under every option that could
// meet the exchanged axes. Those that are errors with categories stay so.
func TestHorizontalOptions(t *testing.T) {
	ps := []Mark{hdot("a", 1, 20, 300), hdot("b", 2, 30, 400)}
	for _, tc := range []struct {
		name string
		set  func(*Chart)
		want string // the error, "" for drawn
	}{
		{"plain", func(*Chart) {}, ""},
		{"Y.Log", func(c *Chart) { c.Y.Log = true }, ""},
		{"Y.Log, fixed", func(c *Chart) { c.Y.Log, c.Y.Domain = true, [2]float64{10, 100} }, ""},
		{"Y.Log, bars", func(c *Chart) { c.Y.Log = true; c.Marks = []Mark{hbar("b", 1, 2, 3)} }, `hyperplot: mark 0 (Bar "b"): bars need a linear Y axis; a log axis has no zero`},
		{"X.Log", func(c *Chart) { c.X.Log = true }, `hyperplot: X axis: Log needs Floats x values; mark 0 (Dot "a") has Categories`},
		{"EqualScale", func(c *Chart) {
			c.EqualScale, c.X.Domain, c.Y.Domain = true, [2]float64{0, 1}, [2]float64{0, 1}
		}, `hyperplot: EqualScale needs Floats x values, but the chart's x values are Categories`},
		{"Y.Domain", func(c *Chart) { c.Y.Domain = [2]float64{10, 50} }, ""},
		{"Y.Domain, reversed", func(c *Chart) { c.Y.Domain = [2]float64{50, 10} }, ""},
		{"Y.Hide", func(c *Chart) { c.Y.Hide = true }, ""},
		{"X.Hide", func(c *Chart) { c.X.Hide = true }, ""},
		{"NoGrid, NoLine", func(c *Chart) { c.Y.NoGrid, c.X.NoLine = true, true }, ""},
		{"labels", func(c *Chart) { c.X.Label, c.Y.Label = "Region", "Revenue"; c.Y.Unit = " USD" }, ""},
		{"CategoryFormat", func(c *Chart) { c.X.CategoryFormat = strings.ToUpper }, ""},
		{"KeepTick", func(c *Chart) { c.X.KeepTick = func(s string) bool { return s == "South" } }, ""},
		{"WrapLabels", func(c *Chart) { c.X.WrapLabels, c.Width = true, 60 }, ""},
		{"KeyOrder", func(c *Chart) { c.KeyOrder = "y" }, ""},
		{"Standalone", func(c *Chart) { c.Standalone = true }, ""},
		{"Animate", func(c *Chart) { c.Animate = true }, ""},
		{"NoEmptyText", func(c *Chart) { c.NoEmptyText, c.Marks = true, nil }, ""},
		{"direct labels", func(c *Chart) { c.DirectLabels = DirectLabelsHide }, ""},
		{"small", func(c *Chart) { c.Width, c.Height = 50, 50 }, ""},
		{"large type", func(c *Chart) { c.FontSize = 40 }, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := hchart(ps...)
			tc.set(c)
			_, err := c.Render()
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || err.Error() != tc.want) {
				t.Fatalf("error %v, want %q", err, tc.want)
			}
			if err == nil {
				bubbleDOM(t, c)
			}
		})
	}
}

// TestHorizontalUnset checks that a chart without Horizontal is unaffected
// by what Horizontal adds: the default height, and x values of any kind.
func TestHorizontalUnset(t *testing.T) {
	c := hchart(hbar("b", 1, 2, 3))
	c.Horizontal = false
	root, tips, _ := bubbleDOM(t, c)
	if got := root.get("height"); got != "320" || tips.Mode != "band" {
		t.Errorf("height %s and mode %s, want 320 and band", got, tips.Mode)
	}
}

// boxOf returns the extent of a path of M, H, V, A and Z commands, by the
// points it goes through.
func boxOf(t *testing.T, d string) (x0, y0, x1, y1 float64) {
	t.Helper()
	x0, y0, x1, y1 = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	x, y := 0.0, 0.0
	at := func() {
		x0, y0, x1, y1 = math.Min(x0, x), math.Min(y0, y), math.Max(x1, x), math.Max(y1, y)
	}
	var cmd byte
	var args []float64
	run := func() {
		switch cmd {
		case 'M':
			x, y = args[0], args[1]
		case 'H':
			x = args[0]
		case 'V':
			y = args[0]
		case 'A':
			x, y = args[5], args[6]
		}
		if cmd != 0 && cmd != 'Z' {
			at()
		}
	}
	for i := 0; i < len(d); {
		ch := d[i]
		switch {
		case strings.IndexByte("MHVAZ", ch) >= 0:
			run()
			cmd, args = ch, nil
			i++
		case ch == ' ' || ch == ',':
			i++
		default:
			j := i + 1
			for j < len(d) && strings.IndexByte("0123456789.e", d[j]) >= 0 {
				j++
			}
			v, err := strconv.ParseFloat(d[i:j], 64)
			if err != nil {
				t.Fatalf("path %q: %v", d, err)
			}
			args = append(args, v)
			i = j
		}
	}
	run()
	return x0, y0, x1, y1
}

// TestHorizontalBars checks where bars stand: over their row, from zero
// toward their value, side by side or stacked on each side of zero.
func TestHorizontalBars(t *testing.T) {
	c := hchart(hbar("a", 10, -10, nan), hbar("b", 20, -20, 5))
	bounds := func(root *xnode, slot int) [][4]float64 {
		var out [][4]float64
		for _, n := range query(root, "g.hp-s"+strconv.Itoa(slot)+" > path.hp-bar") {
			x0, y0, x1, y1 := boxOf(t, n.get("d"))
			out = append(out, [4]float64{x0, y0, x1, y1})
		}
		return out
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.03 }

	root, tips, _ := bubbleDOM(t, c)
	var plot [4]float64
	for i, f := range strings.Fields(root.get("data-hp-plot")) {
		plot[i], _ = strconv.ParseFloat(f, 64)
	}
	bands := query(root, "path.hp-hit")
	if len(bands) != 3 {
		t.Fatalf("%d row bands, want 3", len(bands))
	}
	y := plot[1]
	for i, n := range bands { // they tile the plot, but for its padding
		x0, y0, x1, y1 := boxOf(t, n.get("d"))
		if !near(x0, plot[0]) || !near(x1, plot[2]) || i > 0 && !near(y0, y) {
			t.Errorf("row band %d is %g–%g × %g–%g in the plot %v", i, x0, x1, y0, y1, plot)
		}
		if tips.Pts[i][1] < y0 || tips.Pts[i][1] > y1 {
			t.Errorf("anchor %v outside row band %d", tips.Pts[i], i)
		}
		y = y1
	}
	a, b := bounds(root, 1), bounds(root, 2)
	if len(a) != 2 || len(b) != 3 {
		t.Fatalf("%d and %d bars, want 2 and 3", len(a), len(b))
	}
	zero := a[0][0]
	if !near(a[1][2], zero) || !near(b[0][0], zero) || !near(b[1][2], zero) {
		t.Errorf("bars do not share the zero line: %v, %v", a, b)
	}
	if w := a[0][2] - a[0][0]; !near(b[0][2]-b[0][0], 2*w) || !near(a[1][2]-a[1][0], w) {
		t.Errorf("bar lengths do not follow the values: %v, %v", a, b)
	}
	if !(a[0][3] < b[0][1]) {
		t.Errorf("grouped bars overlap: %v, %v", a[0], b[0])
	}
	// The anchor is the end of the longer bar.
	if !near(tips.Pts[0][0], b[0][2]) || !near(tips.Pts[1][0], b[1][0]) {
		t.Errorf("anchors %v, want the ends of %v", tips.Pts, b)
	}

	c.Stack = true
	root, _, _ = bubbleDOM(t, c)
	a, b = bounds(root, 1), bounds(root, 2)
	if a[0][1] != b[0][1] || b[0][0] < a[0][2] || b[1][2] > a[1][0] {
		t.Errorf("stacked bars %v, %v: want b beyond a on each side of zero", a, b)
	}
}

// TestHorizontalKeys checks that a row's entries carry the point keys the
// upright chart's do, and that a series may stay out of a row.
func TestHorizontalKeys(t *testing.T) {
	c := hchart(
		Bar{Name: "a", X: regions, Y: []float64{1, 2, nan}, Keys: []string{"k1", "", "k3"}},
		Dot{Name: "b", X: regions, Y: []float64{1, nan, 3}, Keys: []string{"d1", "d2", "d3"}, OmitMissing: true},
	)
	root, tips, _ := bubbleDOM(t, c)
	up := *c
	up.Horizontal = false
	_, want, _ := bubbleDOM(t, &up)
	for i := range tips.Rows {
		if !reflect.DeepEqual(tips.Rows[i].V, want.Rows[i].V) || !reflect.DeepEqual(tips.Rows[i].T, want.Rows[i].T) || !reflect.DeepEqual(tips.Rows[i].K, want.Rows[i].K) {
			t.Errorf("row %d: %s, want the upright chart's %s", i, tips.Rows[i].V, want.Rows[i].V)
		}
	}
	if len(tips.Rows[1].V) != 1 || len(tips.Rows[0].V[0]) != 4 {
		t.Errorf("rows %v", tips.Rows)
	}
	if n := query(root, "[data-hp-key]"); len(n) != 3 {
		t.Errorf("%d keyed elements, want 3", len(n))
	}
	var titles []string
	for _, n := range query(root, "path.hp-hit > title") {
		titles = append(titles, n.text())
	}
	if want := []string{"North: a 1, b 1", "South: a 2", "West: a no data, b 3"}; !slices.Equal(titles, want) {
		t.Errorf("titles %q, want %q", titles, want)
	}
}

// TestHorizontalHeight checks the height a chart gets without one.
func TestHorizontalHeight(t *testing.T) {
	many := make(Categories, maxSize/32) // rows of 32 px fill the largest chart
	for i := range many {
		many[i] = "c" + strconv.Itoa(i)
	}
	height := func(c *Chart) float64 {
		root, _, _ := bubbleDOM(t, c)
		h, err := strconv.ParseFloat(root.get("height"), 64)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	one := hchart(Bar{Name: "a", X: regions[:1], Y: []float64{1}})
	base := height(one)
	for _, tc := range []struct {
		name string
		set  func(*Chart)
		want float64 // more than one's
	}{
		{"another row", func(c *Chart) { c.Marks = []Mark{Bar{Name: "a", X: regions[:2], Y: []float64{1, 2}}} }, 32},
		{"no rows yet", func(c *Chart) { c.Marks = []Mark{Dot{Name: "a"}} }, -8},
		{"wider bars", func(c *Chart) { c.BarWidth = 40 }, 16},
		{"stacked", func(c *Chart) {
			c.Stack, c.Legend = true, LegendHide
			c.Marks = append(c.Marks, Bar{Name: "b", X: regions[:1], Y: []float64{1}})
		}, 0},
		{"side by side", func(c *Chart) {
			c.Legend = LegendHide
			c.Marks = append(c.Marks, Bar{Name: "b", X: regions[:1], Y: []float64{1}})
		}, 24},
		{"dots", func(c *Chart) { c.Marks = []Mark{Dot{Name: "a", X: regions[:1], Y: []float64{1}}} }, -8},
		{"huge labels", func(c *Chart) { c.TypeSizes.Tick = 96 }, 84 + 70},
	} {
		c := *one
		tc.set(&c)
		if got := height(&c) - base; got != tc.want {
			t.Errorf("%s: %+g px, want %+g", tc.name, got, tc.want)
		}
	}
	if got := height(hchart(Bar{Name: "a", X: many, Y: make([]float64, len(many))})); got != maxSize {
		t.Errorf("%d categories: height %g, want %d", len(many), got, maxSize)
	}
	c := *one
	c.Height = 200
	if got := height(&c); got != 200 {
		t.Errorf("a Height of 200 gives %g", got)
	}
}

// TestHorizontalLabels checks the margin of names: as wide as they are up
// to a third of the chart, inside it whatever they are, on two lines with
// WrapLabels, and thinned when the rows are too low for them.
func TestHorizontalLabels(t *testing.T) {
	long := Categories{"North America and the Caribbean", "Oceania", "Middle East and North Africa"}
	y := []float64{1, 2, 3}
	read := func(c *Chart) (labels []*xnode, left float64) {
		root, _, _ := bubbleDOM(t, c)
		labels = query(root, "g.hp-axis-y > text")
		left, _ = strconv.ParseFloat(strings.Fields(root.get("data-hp-plot"))[0], 64)
		width := attrF(t, root, "width")
		if left > width/3+tickGap+0.01 {
			t.Errorf("the names take %g of %g px", left, width)
		}
		for _, n := range labels {
			lines := []string{n.text()}
			if sp := query(n, "tspan"); len(sp) > 0 {
				lines = []string{sp[0].text(), sp[1].text()}
			}
			for _, s := range lines {
				if x := attrF(t, n, "x") - textwidth.Width(s, 11); x < -0.01 {
					t.Errorf("%q starts at %g, outside the chart", s, x)
				}
			}
		}
		return labels, left
	}
	text := func(ns []*xnode) (out []string) {
		for _, n := range ns {
			out = append(out, n.text())
		}
		return out
	}

	c := hchart(Bar{Name: "a", X: long, Y: y})
	c.Width = 640
	if got, _ := read(c); !slices.Equal(text(got), long) {
		t.Errorf("labels %q at 640 px, want them whole", text(got))
	}
	c.Width = 350
	got, left := read(c)
	if s := text(got); len(s) != 3 || !strings.HasSuffix(s[0], "…") || s[1] != "Oceania" || !strings.HasSuffix(s[2], "…") {
		t.Errorf("labels %q at 350 px, want the long ones cut", s)
	}
	c.X.WrapLabels = true
	got, _ = read(c)
	if n := query(got[0], "tspan"); len(n) != 2 || n[0].text() != "North America" || n[1].text() != "and the Caribbean" {
		t.Errorf("wrapped label %q, want two lines of the whole name", text(got))
	}
	if s := text(got); s[1] != "Oceania" {
		t.Errorf("a short name became %q", s[1])
	}
	if left < 60 {
		t.Errorf("left margin %g px for long names", left)
	}

	short := hchart(Bar{Name: "a", X: Categories{"a", "b"}, Y: y[:2]})
	if _, l := read(short); l > 40 {
		t.Errorf("left margin %g px for one-letter names", l)
	}

	many := make(Categories, 40)
	for i := range many {
		many[i] = "c" + strconv.Itoa(i)
	}
	c = hchart(Bar{Name: "a", X: many, Y: make([]float64, 40)})
	c.Height = 200
	got, _ = read(c)
	if len(got) == 0 || len(got) >= 40 {
		t.Errorf("%d labels for 40 rows in 200 px", len(got))
	}
	for i := 1; i < len(got); i++ {
		if d := attrF(t, got[i], "y") - attrF(t, got[i-1], "y"); d < 11+rowLabelGap-0.01 {
			t.Errorf("labels %d and %d are %g px apart", i-1, i, d)
		}
	}
	c.X.KeepTick = func(s string) bool { return s == "c17" }
	if got, _ = read(c); !slices.Contains(text(got), "c17") {
		t.Errorf("KeepTick's c17 is not in %q", text(got))
	}
}

func attrF(t *testing.T, n *xnode, name string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(n.get(name), 64)
	if err != nil {
		t.Fatalf("%s: %s=%q", n.path(), name, n.get(name))
	}
	return v
}

// TestHorizontalAnnotations checks that rules and ranges turn with the
// axes, that their labels stay in the chart and clear of each other, and
// that a label without room is left to the description.
func TestHorizontalAnnotations(t *testing.T) {
	c := hchart(
		hbar("a", 10, 60, 100),
		RuleY{Y: 50, Label: "Target"}, RuleY{Y: 0, Label: "Zero"}, RuleY{Y: 1e6, Label: "off the axis"},
		SpanY{From: 80, To: 90, Label: "Typical"},
		RuleX{X: Categories{"South"}, Labels: []string{"HQ"}},
		SpanX{From: Categories{"North"}, To: Categories{"South"}, Labels: []string{"Old"}, Height: 10},
	)
	c.Y.Domain = [2]float64{0, 100}
	root, _, _ := bubbleDOM(t, c)
	plot := strings.Fields(root.get("data-hp-plot"))
	f := func(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }
	l, top, r, b := f(plot[0]), f(plot[1]), f(plot[2]), f(plot[3])

	rules := query(root, "line.hp-rule")
	if len(rules) < 2 {
		t.Fatalf("%d rules", len(rules))
	}
	mid := false
	for _, n := range rules {
		x1, x2, y1, y2 := attrF(t, n, "x1"), attrF(t, n, "x2"), attrF(t, n, "y1"), attrF(t, n, "y2")
		if x1 != x2 && y1 != y2 {
			t.Errorf("a slanted rule: %v", n)
		}
		mid = mid || x1 == x2 && math.Abs(x1-(l+r)/2) < 1 && y1 <= top+0.01 && y2 >= b-0.01
	}
	if !mid {
		t.Error("RuleY at the middle of the values is no vertical line through the plot")
	}
	var texts []string
	var boxes [][4]float64
	for _, n := range query(root, "text") {
		if !n.hasClass("hp-rule-label") {
			continue
		}
		s := n.text()
		texts = append(texts, s)
		x, y, w := attrF(t, n, "x"), attrF(t, n, "y"), textwidth.Width(s, 11)
		switch n.get("text-anchor") {
		case "middle":
			x -= w / 2
		case "end":
			x -= w
		}
		if x < -0.01 || x+w > c.Width+0.01 || y > b || y < 10 {
			t.Errorf("label %q at %g, %g leaves the chart", s, x, y)
		}
		for i, o := range boxes {
			if x < o[2] && o[0] < x+w && y-11 < o[3] && o[1] < y {
				t.Errorf("label %q overlaps %q", s, texts[i])
			}
		}
		boxes = append(boxes, [4]float64{x, y - 11, x + w, y})
	}
	slices.Sort(texts)
	if want := []string{"HQ", "Old", "Target", "Typical", "Zero"}; !slices.Equal(texts, want) {
		t.Errorf("labels %q, want %q", texts, want)
	}

	// Ten labels at one place: the ones without room are not drawn, and
	// the description names them all the same.
	c.Marks = c.Marks[:1]
	for i := range 10 {
		c.Marks = append(c.Marks, RuleY{Y: 50, Label: "limit " + strconv.Itoa(i)})
	}
	root, _, _ = bubbleDOM(t, c)
	if n := len(query(root, "text.hp-rule-label")); n < 1 || n > 3 {
		t.Errorf("%d labels for ten rules at one place", n)
	}
	if d := query(root, "desc")[0].text(); !strings.Contains(d, "limit 9") {
		t.Errorf("description %q does not name every rule", d)
	}
}

// TestHorizontalBox checks a box's parts along its row.
func TestHorizontalBox(t *testing.T) {
	c := hchart(Box{Name: "ms", X: regions[:1], Samples: [][]float64{{10, 20, 30, 40, 50, 200}}})
	root, tips, _ := bubbleDOM(t, c)
	out := query(root, "g.hp-series circle")
	if len(out) == 0 {
		t.Fatal("no outlier")
	}
	if y := attrF(t, out[0], "cy"); math.Abs(y-tips.Pts[0][1]) > 0.02 {
		t.Errorf("the outlier is at y %g, the row's middle %g", y, tips.Pts[0][1])
	}
	if x := attrF(t, out[0], "cx"); math.Abs(x-tips.Pts[0][0]) > 0.02 {
		t.Errorf("outlier at x %g, anchor %v", x, tips.Pts[0])
	}
}

// TestHorizontalDescription checks the generated description's sentences.
func TestHorizontalDescription(t *testing.T) {
	c := hchart(hbar("a", 1, 2, 3))
	c.X.Label, c.Y.Label, c.Y.Unit = "Region", "Revenue", " USD"
	root, _, _ := bubbleDOM(t, c)
	d := query(root, "desc")[0].text()
	for _, want := range []string{"Horizontal bar chart", "Categories (Region): 3, from North to West.", "Values (Revenue)"} {
		if !strings.Contains(d, want) {
			t.Errorf("description %q lacks %q", d, want)
		}
	}
	for _, no := range []string{"X axis", "Y axis", "X (", "Y ("} {
		if strings.Contains(d, no) {
			t.Errorf("description %q says %q", d, no)
		}
	}
}

// TestHorizontalKeepsInput checks that rendering changes neither the chart
// nor its slices.
func TestHorizontalKeepsInput(t *testing.T) {
	mk := func() *Chart {
		return hchart(
			Bar{Name: "a", X: Categories{"b", "a", "b\xfe"}, Y: []float64{3, nan, 1}, Keys: []string{"", "k", "l"}},
			SpanX{From: Categories{"a"}, To: Categories{"b"}, Labels: []string{"s"}},
		)
	}
	c := mk()
	mustRender(t, c)
	if got, want := fmt.Sprintf("%#v", c), fmt.Sprintf("%#v", mk()); got != want {
		t.Errorf("after Render\n%s\nwant\n%s", got, want)
	}
}

// FuzzHorizontal renders horizontal charts and funnels of arbitrary data
// and holds them to the wire spec, and against the upright chart: one
// renders exactly when the other does, with the same rows if those are a
// band's too.
func FuzzHorizontal(f *testing.F) {
	f.Add("p50", "Mon", 1.0, 2.0, 3.0, uint8(5), uint32(0))
	f.Add(`<script>"&'`, "", math.NaN(), math.Inf(1), math.Inf(-1), uint8(3), uint32(1))
	f.Add("", "\x00\xff", 0.0, 0.0, 0.0, uint8(1), uint32(2))
	f.Add("n", "日本", -1e300, 1e300, 5e-324, uint8(9), uint32(3|1<<2))
	f.Add("big", "c", -5.0, 0.0, 5.0, uint8(31), uint32(4|1<<3|1<<4|1<<5))
	f.Add("log", "a name in several words ", 1.0, 1e3, 1e7, uint8(6), uint32(2|1<<6|1<<7|1<<8))
	f.Add("sized", "x", 1.0, 40.0, 700.0, uint8(12), uint32(2|1<<9|1<<10|1<<11|1<<12))
	f.Add("funnel", "step ", 1200.0, 480.0, 31.0, uint8(4), uint32(3))
	f.Add("tiny", "c", 1.0, 2.0, 3.0, uint8(8), uint32(0|1<<13|1<<14|1<<16))
	f.Fuzz(func(t *testing.T, name, cat string, a, b, c float64, n uint8, opt uint32) {
		vals := [3]float64{a, b, c}
		at := func(i int) float64 { return vals[i%3] + float64(i/3) }
		on := func(bit int) bool { return opt&(1<<bit) != 0 }
		k, ns := int(n%32), 1+int(opt>>20%4)
		x, keys := make(Categories, k), make([]string, k)
		for i := range x {
			x[i], keys[i] = cat+strconv.Itoa(i), []string{name, "", cat}[i%3]
		}
		ch := &Chart{
			Title: name, Horizontal: true, Stack: on(2), ShowTitle: on(3), Standalone: on(4), Animate: on(5),
			X: Axis{Label: cat, WrapLabels: on(6), Hide: on(15)}, Y: Axis{Label: name, Unit: cat, Log: on(7), Hide: on(16)},
		}
		if on(13) {
			ch.Width, ch.Height = 50+float64(opt>>17%600), 50+float64(opt>>19%400)
		}
		if on(14) {
			ch.FontSize = 4 + float64(opt>>17%93)
		}
		funnel := false
		for s := range ns {
			y, sname := make([]float64, k), name+strconv.Itoa(s)
			for i := range y {
				y[i] = at(i + s)
			}
			switch opt % 4 {
			case 0:
				ch.Marks = append(ch.Marks, Bar{Name: sname, X: x, Y: y, Keys: keys})
			case 1:
				st := make([]BoxStats, k)
				for i := range st {
					v := at(i + s)
					st[i] = BoxStats{v, v + 1, v + 2, v + 3, at(i + s + 1)}
				}
				ch.Marks = append(ch.Marks, Box{Name: sname, X: x, Stats: st, MinMax: on(9)})
			case 2:
				d := Dot{Name: sname, X: x, Y: y, Keys: keys, OmitMissing: on(10), Above: on(11), Symbol: []string{"", "x", "diamond"}[s%3]}
				if on(9) {
					d.Size = slices.Clone(y)
				}
				if on(12) {
					d.Labels = keys
				}
				ch.Marks = append(ch.Marks, d)
			default:
				if s == 0 {
					funnel = true
					ch.Marks = append(ch.Marks, Funnel{Name: sname, X: x, Y: y})
				}
			}
		}
		if on(8) && !funnel {
			ch.Marks = append(ch.Marks, RuleY{Y: b, Label: name}, SpanY{From: a, To: c, Label: cat})
			if k > 1 {
				ch.Marks = append(ch.Marks, RuleX{X: x[:1], Labels: []string{name}}, SpanX{From: x[:1], To: x[1:2], Labels: []string{cat}, Height: 8})
			}
		}
		out, err := ch.Render()
		up := *ch
		up.Horizontal = false
		upOut, upErr := up.Render()
		if (err == nil) != (upErr == nil) {
			t.Fatalf("horizontal: %v, upright: %v", err, upErr)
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
		rows := func(b []byte) string {
			root, err := parseDOM(b)
			if err != nil {
				t.Fatal(err)
			}
			var tips wireTipsPayload
			if err := json.Unmarshal([]byte(query(root, "metadata.hp-tips")[0].text()), &tips); err != nil {
				t.Fatal(err)
			}
			s, err := json.Marshal(tips.Rows)
			if err != nil {
				t.Fatal(err)
			}
			if tips.Mode == "xy" {
				return ""
			}
			return string(s)
		}
		if got, want := rows(out), rows(upOut); want != "" && got != want {
			t.Fatalf("rows\n%s\nwant the upright chart's\n%s", got, want)
		}
	})
}

// TestHorizontalAnchorOutsideZero: with a domain that leaves out zero, a
// row's anchor is at the bar's end inside the plot, not at the edge the bar
// comes in from (spec §3.5.1).
func TestHorizontalAnchorOutsideZero(t *testing.T) {
	cats := Categories{"in", "past", "short", "none"}
	for _, tt := range []struct {
		name   string
		domain [2]float64
		marks  []Mark
		want   [4]float64 // as fractions of the plot's width
	}{
		{"above zero", [2]float64{50, 100}, []Mark{Bar{Name: "a", X: cats, Y: []float64{80, 130, 30, nan}}}, [4]float64{0.6, 1, 0, 0}},
		{"below zero", [2]float64{-100, -50}, []Mark{Bar{Name: "a", X: cats, Y: []float64{-80, -130, -30, nan}}}, [4]float64{0.4, 0, 1, 1}},
		{"two series", [2]float64{50, 100}, []Mark{
			Bar{Name: "a", X: cats, Y: []float64{60, 130, 30, nan}},
			Bar{Name: "b", X: cats, Y: []float64{90, 70, 55, nan}},
		}, [4]float64{0.8, 1, 0.1, 0}},
		{"bullet", [2]float64{50, 100}, []Mark{Bullet{Name: "a", X: cats, Y: []float64{60, 70, 30, nan}, Target: []float64{75, 60, 40, nan}}}, [4]float64{0.5, 0.4, 0, 0}},
		{"zero inside", [2]float64{-100, 100}, []Mark{Bar{Name: "a", X: cats, Y: []float64{80, 130, -30, nan}}}, [4]float64{0.9, 1, 0.35, 0.5}},
	} {
		c := &Chart{Horizontal: true, Width: 400, Height: 200, Y: Axis{Domain: tt.domain}, Marks: tt.marks}
		root, tips, _ := bubbleDOM(t, c)
		var l, r float64
		if _, err := fmt.Sscanf(root.get("data-hp-plot"), "%g %g %g", &l, new(float64), &r); err != nil {
			t.Fatal(err)
		}
		for i, want := range tt.want {
			if got := (tips.Pts[i][0] - l) / (r - l); math.Abs(got-want) > 1e-3 {
				t.Errorf("%s: %s is anchored at %.3f of the plot, want %g", tt.name, cats[i], got, want)
			}
		}
	}
}

// TestHorizontalRuleX: a RuleX lies on the half pixel of its row's center,
// also where the row is as far down as the plot's right edge is across.
func TestHorizontalRuleX(t *testing.T) {
	passed := 0 // charts with a row at that edge
	for h := 250.0; h <= 300; h += 0.25 {
		c := &Chart{ID: "h", Horizontal: true, Width: 240, Height: h, Marks: []Mark{
			hbar("a", 3, 1, 2), RuleX{X: regions},
		}}
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		root, _ := annotDoc(t, c)
		rules := query(root, "line.hp-rule-x")
		if len(rules) != len(regions) {
			t.Fatalf("%d rules, want %d", len(rules), len(regions))
		}
		for i, n := range rules {
			y := p.bandCenter(i)
			if crisp(y) > p.r && y <= p.r {
				passed++
			}
			if got, _ := strconv.ParseFloat(n.get("y1"), 64); got != crisp(y) {
				t.Errorf("height %g: the rule of row %d is at %g, want %g", h, i, got, crisp(y))
			}
		}
	}
	if passed == 0 {
		t.Error("no row was at the plot's right edge")
	}
}
