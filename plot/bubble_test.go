package plot

import (
	"bytes"
	"encoding/json"
	"math"
	"math/big"
	"strconv"
	"strings"
	"testing"
	"time"
)

// bubbleChart is the bubble-xy fixture's chart (spec/conformance): fixed
// domains, a fixed Max of 5000 at radius 16, a big bubble under a small
// one, a missing size and a size of 0.
func bubbleChart() *Chart {
	return &Chart{
		ID: "bx", Title: "Latency and load", Width: 240, Height: 120,
		X:      Axis{Domain: [2]float64{0, 10}},
		Y:      Axis{Domain: [2]float64{0, 100}},
		Bubble: BubbleScale{Max: 5000, Radius: 16, Label: "Requests"},
		Marks: []Mark{
			Dot{Name: "eu-west", X: Floats{2, 5, 8}, Y: []float64{40, 60, 30}, Size: []float64{5000, 1250, nan}},
			Dot{Name: "us-east", X: Floats{2.3, 7}, Y: []float64{42, 70}, Size: []float64{200, 0}},
		},
	}
}

// bubbleDOM renders c and its table, checks both against the spec, and
// returns the chart's DOM, its payload and the table's DOM.
func bubbleDOM(t *testing.T, c *Chart) (*xnode, wireTipsPayload, *xnode) {
	t.Helper()
	b := mustRender(t, c)
	table, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	assertSpec(t, c.ID, b, []byte(table))
	root, err := parseDOM(b)
	if err != nil {
		t.Fatal(err)
	}
	tdom, err := parseDOM([]byte(table))
	if err != nil {
		t.Fatal(err)
	}
	meta := query(root, "metadata.hp-tips")
	if len(meta) != 1 {
		t.Fatal("no payload")
	}
	var tips wireTipsPayload
	if err := json.Unmarshal([]byte(meta[0].text()), &tips); err != nil {
		t.Fatal(err)
	}
	return root, tips, tdom
}

// rowValues returns each payload row's first entry value.
func rowValues(t *testing.T, tips wireTipsPayload) []string {
	t.Helper()
	var out []string
	for _, r := range tips.Rows {
		var v string
		if len(r.V) == 0 || len(r.V[0]) != 3 || json.Unmarshal(r.V[0][2], &v) != nil {
			t.Fatalf("row %v has no value", r)
		}
		out = append(out, v)
	}
	return out
}

func TestBubbleValidation(t *testing.T) {
	dot := Dot{Name: "a", X: Floats{1, 2}, Y: []float64{1, 2}}
	sized := dot
	sized.Size = []float64{1, 2}
	tests := []struct {
		name string
		c    Chart
		want string // "" for no error
	}{
		{"size too short", Chart{Marks: []Mark{Dot{Name: "a", X: Floats{1, 2}, Y: []float64{1, 2}, Size: []float64{1}}}}, `hyperplot: mark 0 (Dot "a"): Size has 1 values but X has 2`},
		{"size too long", Chart{Marks: []Mark{RuleY{}, &Dot{X: Floats{1}, Y: []float64{1}, Size: []float64{1, 2}}}}, `hyperplot: mark 1 (Dot): Size has 2 values but X has 1`},
		{"size without x", Chart{Marks: []Mark{Dot{Size: []float64{1}}}}, `hyperplot: mark 0 (Dot): Size has 1 values but X has 0`},
		{"empty size", Chart{Marks: []Mark{Dot{Size: []float64{}}}}, ""},
		{"max -3", Chart{Bubble: BubbleScale{Max: -3}, Marks: []Mark{sized}}, "hyperplot: Bubble.Max -3 is not a positive finite number"},
		{"max -Inf", Chart{Bubble: BubbleScale{Max: math.Inf(-1)}}, "hyperplot: Bubble.Max -Inf is not a positive finite number"},
		{"max tiny", Chart{Bubble: BubbleScale{Max: 1e-300}, Marks: []Mark{sized}}, ""},
		{"max huge", Chart{Bubble: BubbleScale{Max: math.MaxFloat64}, Marks: []Mark{sized}}, ""},
		{"radius too big", Chart{Bubble: BubbleScale{Radius: 1000.01}, Marks: []Mark{sized}}, "hyperplot: Bubble.Radius 1000.01 is out of range (1 to 1000)"},
		{"radius negative", Chart{Bubble: BubbleScale{Radius: -20}}, "hyperplot: Bubble.Radius -20 is out of range (1 to 1000)"},
		{"radius +Inf", Chart{Bubble: BubbleScale{Radius: math.Inf(1)}}, "hyperplot: Bubble.Radius +Inf is out of range (1 to 1000)"},
		{"radius 1", Chart{Bubble: BubbleScale{Radius: 1}, Marks: []Mark{sized}}, ""},
		{"radius 1000", Chart{Bubble: BubbleScale{Radius: 1000}, Marks: []Mark{sized}}, ""},
		// A scale without a sized Dot is ignored, so a live chart keeps it
		// while its data is empty.
		{"scale without bubbles", Chart{Bubble: BubbleScale{Max: 10, Radius: 30, Label: "n"}, Marks: []Mark{dot}}, ""},
		{"scale without marks", Chart{Bubble: BubbleScale{Max: 10, Radius: 30, Label: "n"}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.c.Render()
			switch {
			case tt.want == "" && err != nil:
				t.Fatalf("Render: %v", err)
			case tt.want != "" && (err == nil || err.Error() != tt.want):
				t.Fatalf("error %v, want %q", err, tt.want)
			}
		})
	}
}

// TestBubbleNilSizeUnchanged checks that a Dot without Size draws what it
// drew before W4, whatever Chart.Bubble says: the scale is ignored.
func TestBubbleNilSizeUnchanged(t *testing.T) {
	for _, gc := range goldenCases {
		c := gc.chart()
		hasDot, sized := false, false
		for _, m := range c.Marks {
			d, ok := m.(Dot)
			hasDot = hasDot || ok
			sized = sized || d.Size != nil
		}
		if !hasDot || sized {
			continue
		}
		want := mustRender(t, c)
		wantTable, _ := c.Table()
		c.Bubble = BubbleScale{Max: 7, Radius: 50, Label: "Weight", Unit: " kg", Format: func(float64) string { return "x" }}
		if got := mustRender(t, c); !bytes.Equal(got, want) {
			t.Errorf("%s: Chart.Bubble changed a chart without sized dots", gc.name)
		}
		if got, _ := c.Table(); got != wantTable {
			t.Errorf("%s: Chart.Bubble changed the table of a chart without sized dots", gc.name)
		}
		if bytes.Contains(want, []byte("hp-bubble")) {
			t.Errorf("%s: a plain dot is a bubble", gc.name)
		}
	}
}

// TestBubbleFixture pins the bubble-xy fixture: radii, data order, the
// missing size, the values with parts in the payload, the titles and the
// table's part columns.
func TestBubbleFixture(t *testing.T) {
	root, tips, tdom := bubbleDOM(t, bubbleChart())
	if tips.Mode != "xy" {
		t.Errorf("mode %q, want xy", tips.Mode)
	}
	circles := query(root, "g.hp-marks circle")
	var radii, titles []string
	for _, c := range circles {
		if !c.hasClass("hp-dot") || !c.hasClass("hp-bubble") || c.get("class") != "hp-dot hp-bubble" {
			t.Errorf("circle class %q", c.get("class"))
		}
		if c.get("fill-opacity") != "0.55" || c.get("stroke-width") != "1" || c.get("id") != "" {
			t.Errorf("circle %s: fill-opacity %q, stroke-width %q, id %q", c.path(), c.get("fill-opacity"), c.get("stroke-width"), c.get("id"))
		}
		radii = append(radii, c.get("r"))
		if ts := query(c, "circle > title"); len(ts) == 1 {
			titles = append(titles, ts[0].text())
		}
	}
	if got, want := strings.Join(radii, " "), "16 8 3.2 0"; got != want {
		t.Errorf("radii %s, want %s", got, want)
	}
	wantValues := []string{"40; Requests 5K", "60; Requests 1.25K", "42; Requests 200", "70; Requests 0"}
	if got := rowValues(t, tips); strings.Join(got, "|") != strings.Join(wantValues, "|") {
		t.Errorf("values %q, want %q", got, wantValues)
	}
	wantTitles := []string{"eu-west · 2: 40; Requests 5K", "eu-west · 5: 60; Requests 1.25K", "us-east · 2.3: 42; Requests 200", "us-east · 7: 70; Requests 0"}
	if strings.Join(titles, "|") != strings.Join(wantTitles, "|") {
		t.Errorf("titles %q, want %q", titles, wantTitles)
	}
	if len(tips.Pts) != 4 {
		t.Errorf("%d pts, want 4 (the missing size has none)", len(tips.Pts))
	}
	head := query(tdom, "thead > tr > th")
	var heads []string
	for _, h := range head {
		heads = append(heads, h.get("data-hp-part")+"="+h.text())
	}
	if got, want := strings.Join(heads, ","), "=Series,=X,=Y,Requests=Requests"; got != want {
		t.Errorf("head %s, want %s", got, want)
	}
	if n := len(query(tdom, "thead > tr > th[data-hp-part]")); n != 2 {
		t.Errorf("%d part columns, want 2", n)
	}
	rows := query(tdom, "tbody > tr")
	if len(rows) != 4 {
		t.Fatalf("%d table rows, want 4", len(rows))
	}
	if got := cellValues(rows[2].elements()); strings.Join(got, ",") != "us-east,42,200" {
		t.Errorf("row 2 cells %q", got)
	}
}

// TestBubbleScale checks the radii: the square root of size over the
// scale's largest size, automatic or fixed, the default radius, the clamp
// to a quarter of the plot's shorter side, missing and negative sizes,
// and all sizes zero.
func TestBubbleScale(t *testing.T) {
	x := Floats{1, 2, 3, 4}
	y := []float64{1, 2, 3, 4}
	tests := []struct {
		name   string
		scale  BubbleScale
		sizes  []float64
		width  float64
		radii  string // the drawn circles' r, in data order
		desc   string // a substring of the description
		absent string // not in the description
	}{
		{"automatic max", BubbleScale{}, []float64{100, 25, 0, 4}, 0, "20 10 0 4", "Size, 0 to 100 (shown as area).", "smaller"},
		{"fixed max", BubbleScale{Max: 400, Radius: 30}, []float64{100, 25, 0, 4}, 0, "15 7.5 0 3", "Size, 0 to 100 (shown as area).", "smaller"},
		{"label and unit", BubbleScale{Label: "Weight", Unit: " kg"}, []float64{100, 25, 0, 4}, 0, "20 10 0 4", "Size, Weight, 0 to 100 kg (shown as area).", "Every size"},
		{"format", BubbleScale{Format: func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }}, []float64{9, 4, 9, 4}, 0, "20 13.33 20 13.33", "Size, 4.0 to 9.0 (shown as area).", ""},
		{"missing sizes", BubbleScale{}, []float64{nan, -1, math.Inf(1), 4}, 0, "20", "Size, 4 (shown as area).", ""},
		{"huge size missing", BubbleScale{}, []float64{2e300, 1, 4, 1}, 0, "10 20 10", "Size, 1 to 4", ""},
		{"all zero", BubbleScale{}, []float64{0, 0, 0, 0}, 0, "0 0 0 0", "Size, 0 (shown as area). Every size is zero, so no bubble shows.", ""},
		{"all zero, fixed max", BubbleScale{Max: 1}, []float64{0, 0, 0, 0}, 0, "0 0 0 0", "Size, 0 (shown as area).", "Every size"},
		// The plot of a 50 px wide chart is under 50 px wide, so radii stop
		// at less than 12.5 px: 100, 50 and 25 are held, 0.01 is not.
		{"clamp", BubbleScale{Radius: 100}, []float64{1, 0.25, 0.0625, 1e-8}, 50, "", "3 bubbles are drawn smaller than their sizes, to fit the plot.", ""},
		// A size above a fixed Max draws beyond Radius, up to the clamp.
		{"clamp above max", BubbleScale{Max: 1, Radius: 20}, []float64{1, 4, 1000, 1}, 0, "", "1 bubble is drawn smaller than its size, to fit the plot.", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Chart{ID: "b", Width: tt.width, Bubble: tt.scale, Marks: []Mark{Dot{Name: "a", X: x, Y: y, Size: tt.sizes}}}
			root, tips, _ := bubbleDOM(t, c)
			p, err := newPlan(c)
			if err != nil {
				t.Fatal(err)
			}
			lim := p.bubbleCap()
			var radii []string
			for _, ci := range query(root, "circle.hp-bubble") {
				radii = append(radii, ci.get("r"))
				if r, _ := strconv.ParseFloat(ci.get("r"), 64); r > lim+0.005 {
					t.Errorf("r %v beyond the clamp %v", r, lim)
				}
			}
			if tt.radii != "" && strings.Join(radii, " ") != tt.radii {
				t.Errorf("radii %s, want %s", strings.Join(radii, " "), tt.radii)
			}
			if len(tips.Rows) != len(radii) {
				t.Errorf("%d rows for %d bubbles", len(tips.Rows), len(radii))
			}
			desc := query(root, "svg > desc")[0].text()
			if !strings.Contains(desc, tt.desc) {
				t.Errorf("description %q lacks %q", desc, tt.desc)
			}
			if tt.absent != "" && strings.Contains(desc, tt.absent) {
				t.Errorf("description %q holds %q", desc, tt.absent)
			}
			if !strings.HasPrefix(desc, "Bubble chart of a.") {
				t.Errorf("description %q", desc)
			}
		})
	}
}

// TestBubbleMixed checks sized and plain dots in one chart, and bubbles
// beside lines and bars: modes, legend, plain dots unchanged, the point
// table's missing size cells and the series table's part columns.
func TestBubbleMixed(t *testing.T) {
	x := Floats{1, 2, 3}
	t.Run("sized and plain dots", func(t *testing.T) {
		c := &Chart{ID: "m", Bubble: BubbleScale{Label: "n"}, Marks: []Mark{
			Dot{Name: "big", X: x, Y: []float64{1, 2, 3}, Size: []float64{9, 4, 1}},
			Dot{Name: "plain", X: x, Y: []float64{3, 2, nan}},
		}}
		root, tips, tdom := bubbleDOM(t, c)
		if tips.Mode != "xy" {
			t.Errorf("mode %q", tips.Mode)
		}
		plain := query(root, `g[data-hp-series="plain"] > circle`)
		if len(plain) != 2 || plain[0].get("class") != "hp-dot" || plain[0].get("r") != "4" {
			t.Errorf("plain dots %d, %v", len(plain), plain)
		}
		if got := rowValues(t, tips); strings.Join(got, "|") != "1; n 9|2; n 4|3; n 1|3|2" {
			t.Errorf("values %q", got)
		}
		rows := query(tdom, "tbody > tr")
		if len(rows) != 5 {
			t.Fatalf("%d rows", len(rows))
		}
		if got := cellValues(rows[3].elements()); strings.Join(got, ",") != "plain,3,–" {
			t.Errorf("plain row cells %q", got)
		}
		desc := query(root, "svg > desc")[0].text()
		if !strings.HasPrefix(desc, "Scatter plot with 2 series: big, plain.") || !strings.Contains(desc, "Size, n, 1 to 9 (shown as area).") {
			t.Errorf("description %q", desc)
		}
		if n := len(query(root, "g.hp-legend circle.hp-key")); n != 2 {
			t.Errorf("%d dot legend keys, want 2", n)
		}
	})
	t.Run("with a line", func(t *testing.T) {
		c := &Chart{ID: "l", Marks: []Mark{
			Line{Name: "trend", X: x, Y: []float64{1, 2, 3}},
			Dot{Name: "obs", X: Floats{1, 2, 2, 3}, Y: []float64{1, 2, 4, 3}, Size: []float64{4, 1, 9, -1}},
		}}
		root, tips, tdom := bubbleDOM(t, c)
		if tips.Mode != "x" {
			t.Errorf("mode %q", tips.Mode)
		}
		// Repeated bubbles at x 2 join part by part, as their cells do.
		var at2 string
		for _, r := range tips.Rows {
			if *r.K == "2" {
				_ = json.Unmarshal(r.V[1][2], &at2)
			}
		}
		if at2 != "2, 4; Size 1, 9" {
			t.Errorf("value at x 2 %q", at2)
		}
		if n := len(query(tdom, "thead th[data-hp-part]")); n != 2 {
			t.Errorf("%d part columns", n)
		}
		desc := query(root, "svg > desc")[0].text()
		if !strings.HasPrefix(desc, "Line and dot chart") || !strings.Contains(desc, "Size, 1 to 9 (shown as area).") {
			t.Errorf("description %q", desc)
		}
	})
	t.Run("with bars", func(t *testing.T) {
		cats := Categories{"a", "b"}
		c := &Chart{ID: "b", Marks: []Mark{
			Bar{Name: "total", X: cats, Y: []float64{3, 4}},
			Dot{Name: "obs", X: cats, Y: []float64{2, 5}, Size: []float64{1, 4}},
		}}
		_, tips, _ := bubbleDOM(t, c)
		if tips.Mode != "band" {
			t.Errorf("mode %q", tips.Mode)
		}
	})
}

// TestBubblePadding pins the padding of automatic domains (docs/DESIGN.md,
// "Bubble padding"): each end moves out by span·R/(P−2R), with P and R
// measured in a first layout of the unpadded domains, then the domain is
// made nice; categories and fixed domains are never padded.
func TestBubblePadding(t *testing.T) {
	sizes := []float64{100, 1, 25}
	linear := func(mut func(*Chart)) *Chart {
		c := &Chart{ID: "p", Marks: []Mark{Dot{Name: "a", X: Floats{10, 20, 30}, Y: []float64{5, 6, 9}, Size: sizes}}}
		if mut != nil {
			mut(c)
		}
		return c
	}
	// first lays out the chart's unpadded domains: the same chart with
	// plain dots, which has the same first layout.
	first := func(t *testing.T, c *Chart) *plan {
		t.Helper()
		plain := *c
		plain.Marks = nil
		for _, m := range c.Marks {
			if d, ok := m.(Dot); ok {
				d.Size = nil
				m = d
			}
			plain.Marks = append(plain.Marks, m)
		}
		p, err := newPlan(&plain)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	largest := func(p *plan, r float64) float64 {
		return math.Min(r, math.Min(p.r-p.l, p.b-p.t)/4) // size 100 is the max
	}
	t.Run("linear x and y", func(t *testing.T) {
		c := linear(nil)
		p0 := first(t, c)
		R := largest(p0, defaultBubbleRadius)
		ylo, yhi, _ := p0.yDomain()
		xlo, xhi, _ := p0.xDomain()
		wantY := (yhi - ylo) * R / ((p0.b - p0.t) - 2*R)
		wantX := (xhi - xlo) * R / ((p0.r - p0.l) - 2*R)
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		if p.padY != wantY || p.padX != wantX || p.padT != (xGap{}) {
			t.Errorf("pads y %v x %v t %v, want %v %v 0", p.padY, p.padX, p.padT, wantY, wantX)
		}
		if lo, hi, _ := p.yDomain(); lo != ylo-wantY || hi != yhi+wantY {
			t.Errorf("y domain %v to %v, want %v to %v", lo, hi, ylo-wantY, yhi+wantY)
		}
		// Rounding to whole ticks follows, and every bubble fits the plot
		// but for a pixel or two.
		if d := p.y.Domain(); d[0] > ylo-wantY || d[1] < yhi+wantY {
			t.Errorf("nice y domain %v does not hold the padded one", d)
		}
		checkBubblesFit(t, p)
	})
	t.Run("one point", func(t *testing.T) {
		c := &Chart{Marks: []Mark{Dot{X: Floats{5}, Y: []float64{50}, Size: []float64{3}}}}
		p0 := first(t, c)
		R := largest(p0, defaultBubbleRadius)
		ylo, yhi, _ := p0.yDomain() // the one-point widening: 45 to 55
		if ylo != 45 || yhi != 55 {
			t.Fatalf("one-point y domain %v to %v", ylo, yhi)
		}
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		if want := 10 * R / ((p0.b - p0.t) - 2*R); p.padY != want {
			t.Errorf("padY %v, want %v", p.padY, want)
		}
		checkBubblesFit(t, p)
	})
	t.Run("time x", func(t *testing.T) {
		c := &Chart{ID: "t", Marks: []Mark{Dot{Name: "a", X: minutes(3, 7), Y: []float64{5, 6, 9}, Size: sizes}}}
		p0 := first(t, c)
		R := largest(p0, defaultBubbleRadius)
		t0d, t1d := p0.timeDomain()
		ns := new(big.Float).SetPrec(256).SetInt64(int64(t1d.Sub(t0d)))
		ns.Mul(ns, big.NewFloat(R))
		ns.Quo(ns, big.NewFloat((p0.r-p0.l)-2*R))
		want, _ := ns.Int64()
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.padT.sec*1e9 + p.padT.ns; got != want || want <= 0 {
			t.Errorf("time pad %d ns, want %d", got, want)
		}
		d0, d1 := p.timeDomain()
		if !d0.Equal(t0d.Add(-time.Duration(want))) || !d1.Equal(t1d.Add(time.Duration(want))) {
			t.Errorf("time domain %v to %v", d0, d1)
		}
		checkBubblesFit(t, p)
	})
	t.Run("categories", func(t *testing.T) {
		c := &Chart{Marks: []Mark{Dot{X: Categories{"a", "b", "c"}, Y: []float64{5, 6, 9}, Size: sizes}}}
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		if p.padX != 0 || p.padT != (xGap{}) || p.padY == 0 {
			t.Errorf("pads x %v t %v y %v: want y only", p.padX, p.padT, p.padY)
		}
	})
	fixed := []struct {
		name         string
		mut          func(*Chart)
		wantX, wantY bool // padded
	}{
		{"fixed x", func(c *Chart) { c.X.Domain = [2]float64{0, 40} }, false, true},
		{"fixed y", func(c *Chart) { c.Y.Domain = [2]float64{0, 10} }, true, false},
		{"both fixed", func(c *Chart) { c.X.Domain, c.Y.Domain = [2]float64{0, 40}, [2]float64{0, 10} }, false, false},
		{"zero sizes", func(c *Chart) { c.Marks[0] = Dot{X: Floats{1, 2}, Y: []float64{1, 2}, Size: []float64{0, 0}} }, false, false},
		{"no bubble drawn", func(c *Chart) { c.Marks[0] = Dot{X: Floats{1, 2}, Y: []float64{1, 2}, Size: []float64{nan, -1}} }, false, false},
	}
	for _, tt := range fixed {
		t.Run(tt.name, func(t *testing.T) {
			c := linear(tt.mut)
			p, err := newPlan(c)
			if err != nil {
				t.Fatal(err)
			}
			if (p.padX > 0) != tt.wantX || (p.padY > 0) != tt.wantY {
				t.Errorf("pads x %v y %v, want padded x %v y %v", p.padX, p.padY, tt.wantX, tt.wantY)
			}
			if d := c.X.Domain; d[0] != d[1] && p.x.lin.Domain() != [2]float64{0, 40} {
				t.Errorf("fixed x domain drawn as %v", p.x.lin.Domain())
			}
			if d := c.Y.Domain; d[0] != d[1] && p.y.Domain() != [2]float64{0, 10} {
				t.Errorf("fixed y domain drawn as %v", p.y.Domain())
			}
		})
	}
	t.Run("fixed time domain", func(t *testing.T) {
		x := minutes(3, 7)
		c := &Chart{X: Axis{TimeDomain: [2]time.Time{x[0], x[2]}}, Marks: []Mark{Dot{X: x, Y: []float64{1, 2, 3}, Size: sizes}}}
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		if p.padT != (xGap{}) || p.padY == 0 {
			t.Errorf("pads t %v y %v", p.padT, p.padY)
		}
	})
}

// checkBubblesFit checks that every bubble lies inside the plot, give or
// take the 2 px the second layout may move it.
func checkBubblesFit(t *testing.T, p *plan) {
	t.Helper()
	for _, s := range p.series {
		for i, r := range s.rad {
			if math.IsNaN(r) {
				continue
			}
			x, y := s.px[i], s.pyHi[i]
			if x-r < p.l-2 || x+r > p.r+2 || y-r < p.t-2 || y+r > p.b+2 {
				t.Errorf("bubble at (%v, %v) r %v leaves the plot %v %v %v %v", x, y, r, p.l, p.t, p.r, p.b)
			}
		}
	}
}

// TestBubbleTimePad pins bubbleTimePad: the pad is rounded down to the
// nanosecond, exact beyond a time.Duration.
func TestBubbleTimePad(t *testing.T) {
	tests := []struct {
		span    xGap
		R, P    float64
		sec, ns int64
	}{
		{xGap{10, 0}, 10, 120, 1, 0},                                      // 10 s · 10 / 100
		{xGap{0, 7}, 1, 4, 0, 3},                                          // 7 ns / 2 = 3.5, rounded down
		{xGap{0, 0}, 10, 100, 0, 0},                                       // one instant: no pad
		{xGap{315537897599, 999999999}, 25, 100, 157768948799, 999999999}, // years 1 to 9999: half the span
	}
	for _, tt := range tests {
		if got := bubbleTimePad(tt.span, tt.R, tt.P); got != (xGap{tt.sec, tt.ns}) {
			t.Errorf("bubbleTimePad(%v, %v, %v) = %v, want %v", tt.span, tt.R, tt.P, got, xGap{tt.sec, tt.ns})
		}
	}
}

// TestBubbleLabels checks that dot labels clear their bubbles: a label
// sits r + 3 px from its point, and a big bubble keeps a neighbor's label
// off it.
func TestBubbleLabels(t *testing.T) {
	c := &Chart{
		ID: "lb", Width: 400, Height: 300, X: Axis{Domain: [2]float64{0, 100}}, Y: Axis{Domain: [2]float64{0, 100}},
		Bubble: BubbleScale{Max: 100, Radius: 40},
		Marks: []Mark{
			Dot{Name: "big", X: Floats{50}, Y: []float64{50}, Size: []float64{100}, Labels: []string{"Big"}},
			// Just left of the big bubble: a label to its right would sit on it.
			Dot{Name: "near", X: Floats{36}, Y: []float64{50}, Labels: []string{"Near"}},
		},
	}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	labels, _ := p.placeDotLabels()
	if len(labels) != 2 {
		t.Fatalf("%d labels, want 2", len(labels))
	}
	big, near := p.series[0], p.series[1]
	r := big.rad[0]
	if r != 40 {
		t.Fatalf("big radius %v", r)
	}
	if l := labels[0]; l.text != "Big" || l.anchor != "start" || l.x != big.px[0]+r+3 {
		t.Errorf("big's label %+v, want start at %v", l, big.px[0]+r+3)
	}
	if l := labels[1]; l.text != "Near" || l.anchor == "start" {
		t.Errorf("near's label %+v sits on the big bubble", l)
	}
	if near.rad != nil {
		t.Error("a plain dot has radii")
	}
	assertSpec(t, "labels", mustRender(t, c), nil)
}

// TestBubbleDataOrder checks that bubbles are drawn in data order within
// a series and series in mark order, and that a point with a missing y or
// x has no bubble and no row.
func TestBubbleDataOrder(t *testing.T) {
	c := &Chart{ID: "o", Marks: []Mark{
		Dot{Name: "a", X: Floats{1, nan, 3, 4}, Y: []float64{1, 2, nan, 4}, Size: []float64{9, 1, 1, 1}},
		Dot{Name: "b", X: Floats{2}, Y: []float64{2}, Size: []float64{4}},
	}}
	root, tips, tdom := bubbleDOM(t, c)
	var got []string
	for _, ci := range query(root, "circle.hp-bubble > title") {
		got = append(got, ci.text())
	}
	if want := "a · 1: 1; Size 9|a · 4: 4; Size 1|b · 2: 2; Size 4"; strings.Join(got, "|") != want {
		t.Errorf("titles %q, want %s", got, want)
	}
	if len(tips.Rows) != 3 || len(query(tdom, "tbody > tr")) != 3 {
		t.Errorf("%d rows", len(tips.Rows))
	}
}

// TestBubbleValueCache checks that a bubble's value is formatted once per
// render and that two renders of one Chart agree (the cache lives in the
// plan).
func TestBubbleValueCache(t *testing.T) {
	calls := 0
	c := bubbleChart()
	c.Bubble.Format = func(v float64) string { calls++; return strconv.FormatFloat(v, 'f', -1, 64) }
	a := mustRender(t, c)
	perRender := calls
	if b := mustRender(t, c); !bytes.Equal(a, b) {
		t.Error("two renders differ")
	}
	// Four bubbles, each read by its title and its row, plus the
	// description's two ends.
	if perRender > 4+2 {
		t.Errorf("Format called %d times for 4 bubbles", perRender)
	}
}

// TestBubbleExtremes renders bubbles at the edges of what hyperplot plots:
// data spanning ±1e300 (padded past it), times from year 1 to 9999 (the
// pad held to those years), a tiny and a huge fixed Max, and one point.
func TestBubbleExtremes(t *testing.T) {
	year := func(y int) time.Time { return time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC) }
	tests := []struct {
		name string
		c    *Chart
	}{
		{"±1e300", &Chart{Marks: []Mark{Dot{X: Floats{-1e300, 1e300}, Y: []float64{-1e300, 1e300}, Size: []float64{1, 4}}}}},
		{"years 1 to 9999", &Chart{Marks: []Mark{Dot{X: Times{year(1), year(9999)}, Y: []float64{1, 2}, Size: []float64{4, 1}}}}},
		{"tiny max", &Chart{Bubble: BubbleScale{Max: 1e-300}, Marks: []Mark{Dot{X: Floats{1, 2}, Y: []float64{1, 2}, Size: []float64{1e300, 0}}}}},
		{"huge max", &Chart{Bubble: BubbleScale{Max: math.MaxFloat64}, Marks: []Mark{Dot{X: Floats{1, 2}, Y: []float64{1, 2}, Size: []float64{1e300, 0}}}}},
		{"one point", &Chart{Marks: []Mark{Dot{X: Times{year(2026)}, Y: []float64{0}, Size: []float64{3}}}}},
		{"one point, zero y", &Chart{Y: Axis{Zero: true}, Marks: []Mark{Dot{X: Floats{0}, Y: []float64{0}, Size: []float64{3}}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.c.ID = "e"
			b := mustRender(t, tt.c)
			if s := string(b); strings.Contains(s, "NaN") || strings.Contains(s, "Inf") {
				t.Errorf("non-finite number in the output:\n%s", s)
			}
			table, err := tt.c.Table()
			if err != nil {
				t.Fatal(err)
			}
			assertSpec(t, tt.name, b, []byte(table))
		})
	}
}

// TestFormatSize pins the default size format: formatValue below 1,000,
// four significant digits with a suffix from 1,000.
func TestFormatSize(t *testing.T) {
	for _, tt := range []struct {
		v    float64
		want string
	}{
		{0, "0"},
		{math.Copysign(0, -1), "0"},
		{0.25, "0.25"},
		{12, "12"},
		{200, "200"},
		{999.4, "999.4"},
		{999.96, "1K"},
		{1000, "1K"},
		{1200, "1.2K"},
		{1250, "1.25K"},
		{4800, "4.8K"},
		{5000, "5K"},
		{12345, "12.35K"},
		{999_960, "1M"},
		{4.8e6, "4.8M"},
		{2.5e9, "2.5B"},
		{7e12, "7T"},
		{9.9994e14, "999.9T"},
		{9.9995e14, "1×10¹⁵"},
		{9.9996e14, "1×10¹⁵"},
		{1.234e15, "1.234×10¹⁵"},
		{1.0625e15, "1.062×10¹⁵"}, // an exact tie: half to even
		{5e21, "5×10²¹"},
		{3.14159e18, "3.142×10¹⁸"},
		{1.5e-5, "1.5×10⁻⁵"},
		{1e-4, "0.0001"},
		{9.9996e-5, "1×10⁻⁴"},
		{1.125e-5, "1.12×10⁻⁵"},
		{999.9499999999999, "1,000"}, // value form rounds up where the four digits did not
		{1.5e-9, "1.5×10⁻⁹"},
		{1.234e-7, "1.23×10⁻⁷"},
	} {
		if got := formatSize(tt.v); got != tt.want {
			t.Errorf("formatSize(%v) = %q, want %q", tt.v, got, tt.want)
		}
	}
}
