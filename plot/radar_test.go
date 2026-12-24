package plot

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var aspects = Categories{"Speed", "Power", "Range", "Handling", "Comfort", "Price"}

// radarChart draws ys over the first spokes, as series named A, B and so on.
func radarChart(ys ...[]float64) *Chart {
	c := &Chart{ID: "r", Title: "Cars", Width: 480, Height: 360}
	for i, y := range ys {
		c.Marks = append(c.Marks, Radar{Name: string(rune('A' + i)), X: aspects[:len(y)], Y: y})
	}
	return c
}

func TestRadarValidation(t *testing.T) {
	abc := Radar{Name: "n", X: Categories{"a", "b", "c"}, Y: []float64{1, 2, 3}}
	with := func(f func(*Radar)) Chart {
		m := abc
		f(&m)
		return Chart{Marks: []Mark{m}}
	}
	over := func(n int) Chart {
		return Chart{Marks: []Mark{Radar{Name: "n", X: numbered(n), Y: ones(n)}}}
	}
	six := Chart{}
	for i := range 6 {
		six.Marks = append(six.Marks, Radar{Name: strconv.Itoa(i), X: abc.X, Y: abc.Y})
	}
	line := Line{Name: "l", X: Floats{1}, Y: []float64{1}}
	const pre = `hyperplot: mark 0 (Radar "n"): `
	for _, tt := range []struct {
		name string
		c    Chart
		want string // "" for no error
	}{
		{"three spokes", with(func(*Radar) {}), ""},
		{"pointer", Chart{Marks: []Mark{&abc}}, ""},
		{"twelve spokes", over(12), ""},
		{"none yet", Chart{Marks: []Mark{Radar{}}}, ""},
		{"none yet, two series", Chart{Marks: []Mark{Radar{Name: "a"}, Radar{Name: "b"}}}, ""},
		{"one spoke", over(1), "hyperplot: the chart has 1 spoke; a radar needs 3 to 12"},
		{"two spokes", over(2), "hyperplot: the chart has 2 spokes; a radar needs 3 to 12"},
		{"thirteen spokes", over(13), "hyperplot: the chart has 13 spokes; a radar needs 3 to 12"},
		{"three spokes of two series", Chart{Marks: []Mark{Radar{Name: "a", X: abc.X[:2], Y: ones(2)}, Radar{Name: "b", X: abc.X[1:], Y: ones(2)}}}, ""},
		{"six series", six, `hyperplot: mark 5 (Radar "5"): 6 Radar series; at most 5 outlines can be told apart, so use small multiples`},
		{"lengths", with(func(m *Radar) { m.Y = m.Y[:1] }), pre + "X has 3 values but Y has 1"},
		{"slot", with(func(m *Radar) { m.Slot = 9 }), pre + "Slot 9 is outside 1–8 (0 picks one)"},
		{"slot negative", with(func(m *Radar) { m.Slot = -1 }), pre + "Slot -1 is outside 1–8 (0 picks one)"},
		{"one slot twice", Chart{Marks: []Mark{Radar{Name: "a", Slot: 2, X: abc.X, Y: abc.Y}, Radar{Name: "b", Slot: 2}}}, `hyperplot: mark 0 (Radar "a") and mark 1 (Radar "b") are both pinned to Slot 2`},
		{"repeated spoke", with(func(m *Radar) { m.X = Categories{"a", "b", "a"} }), pre + `category "a" appears more than once`},
		{"repeated once cleaned", with(func(m *Radar) { m.X = Categories{"a\xfe", "a\xff", "b"} }), pre + "category \"a\ufffd\" appears more than once"},
		{"class", with(func(m *Radar) { m.Class = "hp-x" }), pre + `Class name "hp-x" is reserved (hp and hp-* are hyperplot's)`},
		{"with a line", Chart{Marks: []Mark{abc, line}}, `hyperplot: mark 1 (Line "l") cannot share a chart with mark 0 (Radar "n"): a Radar shares one only with other Radars`},
		{"after a line", Chart{Marks: []Mark{line, &abc}}, `hyperplot: mark 1 (Radar "n") cannot share a chart with mark 0 (Line "l"): a Radar shares one only with other Radars`},
		{"with a rule", Chart{Marks: []Mark{abc, RuleY{Y: 1}}}, `hyperplot: mark 1 (RuleY) cannot share a chart with mark 0 (Radar "n"): a Radar shares one only with other Radars`},
		{"with a pie", Chart{Marks: []Mark{abc, Pie{Name: "p"}}}, `hyperplot: mark 1 (Pie "p") cannot share a chart with mark 0 (Radar "n"): a Radar shares one only with other Radars`},
		{"Horizontal", Chart{Horizontal: true, Marks: []Mark{abc}}, pre + "a Horizontal chart cannot draw a Radar; it draws Bar, Box, Bullet, Diverging, Dot, Dumbbell, Funnel and Units"},
		{"log Y", Chart{Y: Axis{Log: true}, Marks: []Mark{abc}}, pre[:len(pre)-2] + ": a Radar needs a linear Y axis; a log axis has no zero for the center"},
		{"log X", Chart{X: Axis{Log: true}, Marks: []Mark{abc}}, ""},
		{"smallest", Chart{Width: 50, Height: 50, Marks: []Mark{abc}}, ""},
		{"hidden axes", Chart{X: Axis{Hide: true}, Y: Axis{Hide: true}, Marks: []Mark{abc}}, ""},
		{"no grid", Chart{X: Axis{NoGrid: true}, Y: Axis{NoGrid: true}, Marks: []Mark{abc}}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b, err := tt.c.Render()
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || err.Error() != tt.want) {
				t.Fatalf("error %v\nwant  %q", err, tt.want)
			}
			if tt.name == "six series" && !errors.Is(err, ErrTooManySeries) {
				t.Errorf("%v is not ErrTooManySeries", err)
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

// TestRadarReadings checks what spokes, dots, the table and the description
// say of missing, clamped, equal and zero values.
func TestRadarReadings(t *testing.T) {
	for _, tt := range []struct {
		name   string
		c      *Chart
		titles []string // the spokes', which are what the client announces
		dots   []string
		desc   string
	}{
		{
			"two series", radarChart([]float64{80, 55, 72}, []float64{65, 70, 88}),
			[]string{"Speed: A 80, B 65", "Power: A 55, B 70", "Range: A 72, B 88"},
			[]string{"A · Speed: 80", "A · Power: 55", "A · Range: 72", "B · Speed: 65", "B · Power: 70", "B · Range: 88"},
			"Radar chart with 2 series: A, B, over 3 spokes: Speed, Power, Range. Values 55 to 88, on one scale from 0 to 100 for every spoke.",
		},
		{
			"missing, below the center and not numbers", radarChart([]float64{8, nan, -1, 2, math.Inf(1), 1e301}),
			[]string{"Speed: A 8", "Power: A no data", "Range: A no data", "Handling: A 2", "Comfort: A no data", "Price: A no data"},
			[]string{"A · Speed: 8", "A · Handling: 2"},
			"Radar chart of A, over 6 spokes: Speed, Power, Range, Handling, Comfort, Price. Values 2 to 8, on one scale from 0 to 8 for every spoke. 4 values missing.",
		},
		{
			"a fixed domain", func() *Chart {
				c := radarChart([]float64{120, 10, 50, 20})
				c.Y = Axis{Domain: [2]float64{100, 20}, Unit: " pt"}
				return c
			}(),
			[]string{"Speed: A 120 pt", "Power: A no data", "Range: A 50 pt", "Handling: A 20 pt"},
			[]string{"A · Speed: 120 pt", "A · Range: 50 pt", "A · Handling: 20 pt"},
			"Radar chart of A, over 4 spokes: Speed, Power, Range, Handling. Values 20 to 120 pt, on one scale from 20 to 100 pt for every spoke. 1 value past the rim. 1 value missing.",
		},
		{
			"all zero", radarChart([]float64{0, 0, 0}),
			[]string{"Speed: A 0", "Power: A 0", "Range: A 0"},
			[]string{"A · Speed: 0", "A · Power: 0", "A · Range: 0"},
			"Radar chart of A, over 3 spokes: Speed, Power, Range. Every value is 0, on one scale from 0 to 1 for every spoke.",
		},
		{
			"spokes of one series only", &Chart{ID: "r", Width: 480, Marks: []Mark{
				Radar{X: Categories{"a", "b"}, Y: []float64{1, 2}},
				Radar{Name: "T", X: Categories{"c", "a"}, Y: []float64{3, 4}},
			}},
			[]string{"a: Series 1 1, T 4", "b: Series 1 2, T no data", "c: Series 1 no data, T 3"},
			[]string{"Series 1 · a: 1", "Series 1 · b: 2", "T · a: 4", "T · c: 3"},
			"Radar chart with 2 series: Series 1, T, over 3 spokes: a, b, c. Values 1 to 4, on one scale from 0 to 4 for every spoke. 2 values missing.",
		},
		{
			"nothing yet", radarChart([]float64{nan, nan, nan}),
			[]string{"Speed: A no data", "Power: A no data", "Range: A no data"},
			nil,
			"Radar chart of A, over 3 spokes: Speed, Power, Range. No data.",
		},
		{"no spokes", radarChart(nil), nil, nil, "Radar chart of A. No data."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root, _, table := bubbleDOM(t, tt.c)
			titles := func(sel string) (out []string) {
				for _, n := range query(root, sel) {
					out = append(out, n.text())
				}
				return out
			}
			if got := titles("path.hp-hit > title"); !slices.Equal(got, tt.titles) {
				t.Errorf("wedges %q\nwant   %q", got, tt.titles)
			}
			if got := titles("circle.hp-dot > title"); !slices.Equal(got, tt.dots) {
				t.Errorf("dots %q\nwant %q", got, tt.dots)
			}
			if got := query(root, "desc")[0].text(); got != tt.desc {
				t.Errorf("description %q\nwant        %q", got, tt.desc)
			}
			if got, want := len(query(table, "tbody > tr")), len(tt.titles); got != want {
				t.Errorf("%d table rows, want %d", got, want)
			}
			if got, want := len(query(root, "text.hp-empty")) == 1, strings.Contains(tt.desc, "No data."); got != want {
				t.Errorf("says No data: %v, want %v", got, want)
			}
		})
	}
}

// TestRadarOutline checks the outlines: closed and of one structure without
// missing values, so that a morph can interpolate them, and broken at the
// missing ones.
func TestRadarOutline(t *testing.T) {
	shape := func(d string) string {
		return strings.Map(func(r rune) rune {
			if strings.ContainsRune("MLZ", r) {
				return r
			}
			return -1
		}, d)
	}
	for _, tt := range []struct {
		name       string
		y          []float64
		line, wash string
	}{
		{"complete", []float64{1, 2, 3, 4, 5, 6}, "MLLLLLZ", "MLLLLLZ"},
		{"all equal", []float64{3, 3, 3, 3, 3, 3}, "MLLLLLZ", "MLLLLLZ"},
		{"all zero", []float64{0, 0, 0, 0, 0, 0}, "MLLLLLZ", "MLLLLLZ"},
		{"one missing", []float64{1, nan, 3, 4, 5, 6}, "MLLLL", "MLLLLLZ"},
		{"the first missing", []float64{nan, 2, 3, 4, 5, 6}, "MLLLL", "MLLLLLZ"},
		{"two runs", []float64{1, 2, nan, 4, 5, nan}, "MLML", "MLLZMLLZ"},
		{"a run and a point", []float64{1, nan, 3, nan, 5, 6}, "MLL", "MLLLZ"},
		{"points alone", []float64{1, nan, 3, nan, 5, nan}, "", ""},
		{"one value", []float64{nan, nan, 3, nan, nan, nan}, "", ""},
	} {
		c := radarChart(tt.y)
		m := c.Marks[0].(Radar)
		m.Fill = true
		c.Marks[0] = m
		root, _, _ := bubbleDOM(t, c)
		got := map[string]string{}
		for _, cls := range []string{"hp-radar", "hp-area"} {
			for _, n := range query(root, "g.hp-series > path."+cls) {
				got[cls] = shape(n.get("d"))
			}
		}
		if got["hp-radar"] != tt.line || got["hp-area"] != tt.wash {
			t.Errorf("%s: outline %q and wash %q, want %q and %q", tt.name, got["hp-radar"], got["hp-area"], tt.line, tt.wash)
		}
		dots := 0
		for _, y := range tt.y {
			if valid(y) {
				dots++
			}
		}
		if n := len(query(root, "circle.hp-dot")); n != dots {
			t.Errorf("%s: %d dots, want %d", tt.name, n, dots)
		}
		for _, n := range query(root, "path.hp-area") {
			if n.get("pointer-events") != "none" {
				t.Errorf("%s: the wash takes the pointer from the outlines under it", tt.name)
			}
		}
	}
}

// TestRadarGeometry checks that a value's distance from the center carries
// it, that the wedges meet and share the circle, and that the anchors lie
// on the rim, for every number of spokes.
func TestRadarGeometry(t *testing.T) {
	for n := minSpokes; n <= maxSpokes; n++ {
		y := make([]float64, n)
		for i := range y {
			y[i] = float64(i) * 100 / float64(n-1)
		}
		c := &Chart{ID: "r", Width: 480, Height: 360, Y: Axis{Domain: [2]float64{0, 100}}, Marks: []Mark{Radar{Name: "A", X: numbered(n), Y: y}}}
		root, tips, _ := bubbleDOM(t, c)
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		m := p.el.mark.(*radar)
		for i, d := range query(root, "circle.hp-dot") {
			x, _ := strconv.ParseFloat(d.get("cx"), 64)
			yy, _ := strconv.ParseFloat(d.get("cy"), 64)
			if got, want := math.Hypot(x-m.cx, yy-m.cy), m.rim*y[i]/100; math.Abs(got-want) > 0.02 {
				t.Errorf("%d spokes: value %g at radius %g, want %g", n, y[i], got, want)
			}
			if got := math.Hypot(tips.Pts[i][0]-m.cx, tips.Pts[i][1]-m.cy); math.Abs(got-m.rim) > 0.02 {
				t.Errorf("%d spokes: anchor %d at radius %g, the rim is %g", n, i, got, m.rim)
			}
		}
		// Each wedge starts where the one before it ends.
		wedges := query(root, "path.hp-hit")
		ends := func(d string) (start, end string) {
			_, d, _ = strings.Cut(d, "L")
			start, rest, _ := strings.Cut(d, "A")
			f := strings.Fields(strings.NewReplacer(",", " ", "Z", "").Replace(rest))
			return strings.ReplaceAll(start, ",", " "), strings.Join(f[len(f)-2:], " ")
		}
		for i := range wedges {
			_, end := ends(wedges[i].get("d"))
			start, _ := ends(wedges[(i+1)%n].get("d"))
			if start != end {
				t.Errorf("%d spokes: wedge %d ends at %s, the next starts at %s", n, i, end, start)
			}
		}
	}
}

// TestRadarLabels checks that no label leaves the chart, that none meets
// another, and that the radar keeps its size whatever the values are.
func TestRadarLabels(t *testing.T) {
	long := Categories{
		"Customer satisfaction with onboarding", "Time to first response", "Documentation",
		"Reliability under heavy load", "Price against the competition",
	}
	many := make(Categories, 12)
	for i := range many {
		many[i] = "A rather long name of spoke " + strconv.Itoa(i+1)
	}
	for _, x := range []Categories{long, many, aspects, aspects[:3]} {
		for _, w := range []float64{60, 160, 320, 375, 640} {
			for _, h := range []float64{60, 200, 300, 500} {
				for _, wrap := range []bool{false, true} {
					c := &Chart{Width: w, Height: h, X: Axis{WrapLabels: wrap}, Marks: []Mark{
						Radar{Name: "Us", X: x, Y: ones(len(x))}, Radar{Name: "Them", X: x, Y: ones(len(x))},
					}}
					assertSpec(t, "labels", mustRender(t, c), []byte(mustTable(t, c)))
					p, err := newPlan(c)
					if err != nil {
						t.Fatal(err)
					}
					m := p.el.mark.(*radar)
					for i, l := range m.labels {
						if b := l.box; b.x0+2 < p.cl-0.6 || b.x1-2 > p.cr+0.6 || b.y0+1 < 0 || b.y1-1 > h+0.6 {
							t.Errorf("%g×%g, %d spokes, wrap %v: %q leaves the chart: %v", w, h, len(x), wrap, l.line1, b)
						}
						for _, o := range m.labels[:i] {
							if l.box.overlaps(o.box) {
								t.Errorf("%g×%g, %d spokes, wrap %v: %q meets %q", w, h, len(x), wrap, l.line1, o.line1)
							}
						}
					}
					if w == 320 && h == 300 && len(x) < 12 {
						if len(m.labels) != len(x) {
							t.Errorf("wrap %v: %d of %d names on a phone", wrap, len(m.labels), len(x))
						}
						if m.rim < 60 {
							t.Errorf("wrap %v: long names leave a radar of radius %g on a phone", wrap, m.rim)
						}
					}
					c.Marks[0] = Radar{Name: "Us", X: x, Y: slices.Repeat([]float64{1e6}, len(x))}
					q, err := newPlan(c)
					if err != nil {
						t.Fatal(err)
					}
					if o := q.el.mark.(*radar); o.rim != m.rim || o.cx != m.cx || o.cy != m.cy {
						t.Errorf("%g×%g: the radar moved with its values", w, h)
					}
				}
			}
		}
	}
	// X.KeepTick keeps a name where not all fit.
	c := &Chart{Width: 220, Height: 160, X: Axis{KeepTick: func(s string) bool { return s == many[1] }}, Marks: []Mark{Radar{X: many, Y: ones(12)}}}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	if ls := p.el.mark.(*radar).labels; len(ls) == 0 || len(ls) == 12 || !strings.HasPrefix(ls[0].line1, "A") || ls[0].anchor != "start" {
		t.Errorf("labels %v: want some, the kept one among them", ls)
	}
}

// TestRadarOptions checks that each axis option does what the godoc says.
func TestRadarOptions(t *testing.T) {
	texts := func(c *Chart, sel string) (out []string) {
		root, _, _ := bubbleDOM(t, c)
		for _, n := range query(root, sel) {
			out = append(out, n.text())
		}
		return out
	}
	count := func(c *Chart, sel string) int { return len(texts(c, sel)) }
	c := radarChart([]float64{80, 55, 72, 90})
	if got := texts(c, "g.hp-axis-y > text"); !slices.Equal(got, []string{"20", "40", "60", "80", "100"}) {
		t.Errorf("ring values %q", got)
	}
	if r, s := count(c, "g.hp-grid > path"), count(c, "g.hp-grid > line.hp-spoke"); r != 5 || s != 4 {
		t.Errorf("%d rings and %d spokes, want 5 and 4", r, s)
	}
	c.Y = Axis{Ticks: 2, Format: func(v float64) string { return "<" + strconv.Itoa(int(v)) + ">" }}
	if got := texts(c, "g.hp-axis-y > text"); !slices.Equal(got, []string{"<50>", "<100>"}) {
		t.Errorf("ring values %q with Ticks 2 and a Format", got)
	}
	c.Y = Axis{Hide: true}
	c.X = Axis{NoGrid: true, CategoryFormat: func(s string) string { return s[:2] }}
	if n, s, x := count(c, "g.hp-axis-y > text"), count(c, "line.hp-spoke"), texts(c, "g.hp-axis-x > text"); n != 0 || s != 0 || !slices.Equal(x, []string{"Sp", "Po", "Ra", "Ha"}) {
		t.Errorf("%d ring values, %d spokes, names %q", n, s, x)
	}
	c.Y = Axis{NoGrid: true, Domain: [2]float64{50, 90}}
	c.X = Axis{Hide: true}
	if r, x := count(c, "g.hp-grid > path"), count(c, "g.hp-axis-x > text"); r != 1 || x != 0 {
		t.Errorf("%d rings and %d names, want the rim alone", r, x)
	}
	if got := texts(c, "g.hp-axis-y > text"); len(got) == 0 || got[0] != "50" {
		t.Errorf("ring values %q: want the center's, which is not 0", got)
	}
}

// TestRadarLiveData checks that no value makes a chart fail, and that the
// groups, targets and ids stay as the values change.
func TestRadarLiveData(t *testing.T) {
	ids := func(root *xnode) (out []string) {
		for _, n := range query(root, "[id]") {
			out = append(out, n.get("id"))
		}
		return out
	}
	var was []string
	for _, y := range [][]float64{
		{4, 3, 2, 1},
		{0, 0, 0, 0},
		{nan, nan, nan, nan},
		{1e300, 1e300, 5e-324, 1},
		{5e-324, 5e-324, 0, nan},
		{-1, math.Inf(1), 1e301, 2},
		{-3, -2, -1, -1e300},
	} {
		for _, d := range [][2]float64{{}, {0, 5}, {-1e300, 1e300}, {-2, -1}} {
			c := radarChart(y, []float64{1, 2, 3, 4})
			c.Y.Domain = d
			root, _, _ := bubbleDOM(t, c)
			if got := ids(root); was == nil {
				was = got
			} else if !slices.Equal(got, was) {
				t.Errorf("%v over %v: ids %q, were %q", y, d, got, was)
			}
		}
	}
}

// TestRadarColors backs what Radar's godoc says of colors: outlines cross,
// so every pair of series must be told apart, not neighbors alone. The first
// three slots pass in every shipped palette, and five do not.
func TestRadarColors(t *testing.T) {
	worst := func(n int) float64 {
		least := math.Inf(1)
		for _, pl := range palettes() {
			for _, sim := range cvdSims {
				for i := range n {
					for j := range i {
						least = math.Min(least, cvdDeltaE(sim, hexRGB(t, pl.p.Series[i]), hexRGB(t, pl.p.Series[j])))
					}
				}
			}
		}
		return least
	}
	for n := 2; n <= maxRadars; n++ {
		t.Logf("%d series: least difference of any two %.1f", n, worst(n))
	}
	if d := worst(3); d < cvdFloorDeltaE {
		t.Errorf("three series: ΔE00 %.1f, below %.1f", d, float64(cvdFloorDeltaE))
	}
	if d := worst(maxRadars); d >= cvdFloorDeltaE {
		t.Errorf("five series: ΔE00 %.1f, so the godoc's advice is out of date", d)
	}
}

func FuzzRadar(f *testing.F) {
	f.Add("Cars", "a", 1.0, 2.0, 3.0, uint8(6), uint16(0))
	f.Add("", "x", math.NaN(), math.Inf(1), -1.0, uint8(3), uint16(1))
	f.Add("<b>&\"", "\x00\r\n\x1f", 1e300, 5e-324, 0.0, uint8(12), uint16(2|8))
	f.Add("n", "日本 語 long name", 1e-9, 1.0, 1e9, uint8(9), uint16(3|16|32|256))
	f.Add("n", "x\xfe", 0.0, 0.0, 0.0, uint8(2), uint16(64|4))
	f.Fuzz(func(t *testing.T, name, cat string, a, b, c float64, n uint8, opt uint16) {
		vals := [5]float64{a, b, c, a / 7, b / 1000}
		ch := &Chart{
			Title: name, Standalone: opt&8 != 0, ShowTitle: opt&16 != 0,
			Width: 50 + float64(opt%700), Height: float64(opt >> 4 % 400),
			X: Axis{Label: cat, WrapLabels: opt&32 != 0}, Y: Axis{Unit: name, Ticks: int(opt >> 9 % 20)},
		}
		if ch.Height > 0 {
			ch.Height += 50
		}
		if opt&256 != 0 && valid(a) && valid(b) {
			ch.Y.Domain = [2]float64{a, b}
		}
		if opt&128 != 0 {
			ch.Y.Format = func(float64) string { return cat }
		}
		if opt&64 != 0 {
			ch.FontSize = 4 + float64(opt>>7%93)
		}
		same := *ch
		for s := range 1 + int(opt&3) {
			m := Radar{Name: strconv.Itoa(s) + name, Fill: opt&4 != 0}
			for i := range int(n % 14) {
				if (i+s)%7 == 6 {
					continue // a spoke this series lacks
				}
				m.X = append(m.X, cat+strconv.Itoa(i))
				m.Y = append(m.Y, vals[(i+s)%5])
			}
			ch.Marks = append(ch.Marks, m)
			m.Y = ones(len(m.Y))
			same.Marks = append(same.Marks, m)
		}
		fuzzRender(t, ch, &same)
	})
}

// TestRadarWithoutSpokes checks that a radar with nothing to draw writes no
// path: neither an outline nor its wash, whose data would be a lone Z.
func TestRadarWithoutSpokes(t *testing.T) {
	c := &Chart{ID: "c", Marks: []Mark{Radar{Name: "a", Fill: true}, Radar{Name: "b"}}}
	b, err := c.Render()
	if err != nil {
		t.Fatal(err)
	}
	root, err := parseDOM(b)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(query(root, "g.hp-series")); n != 2 {
		t.Errorf("%d series groups, want 2", n)
	}
	for _, p := range query(root, "g.hp-marks path") {
		t.Errorf("path.%s has d=%q", p.get("class"), p.get("d"))
	}
}
