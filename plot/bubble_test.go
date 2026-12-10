package plot

import (
	"bytes"
	"encoding/json"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/internal/textwidth"
	"github.com/ironystock/hyperplot/scale"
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

// TestBubblePadding pins how automatic domains make room for bubbles
// (docs/DESIGN.md, "Bubble padding"). The first layout gives each
// automatic linear domain as drawn, [n0, n1] (rounded to whole ticks),
// the plot length P along it and every bubble's radius r (R the
// largest). While every bubble fits inside [n0, n1] it is kept;
// otherwise each end moves out to the bubbles near it, by r·S/(P−2R)
// with S = n1 − n0, never across zero, and is not rounded again, its
// ticks the multiples of the first layout's step inside it.
// Categories and fixed domains are never changed, and a time axis is
// padded by span·R/(P−2R) at each end.
func TestBubblePadding(t *testing.T) {
	sizes := []float64{100, 1, 25}
	linear := func(mut func(*Chart)) *Chart {
		c := &Chart{ID: "p", Marks: []Mark{Dot{Name: "a", X: Floats{10, 20, 30}, Y: []float64{5, 6, 9}, Size: sizes}}}
		if mut != nil {
			mut(c)
		}
		return c
	}
	// services is the charttypes bubble tile without its old fixed y
	// domain.
	services := func(w, h float64, standalone bool, mut func(*Chart)) *Chart {
		c := &Chart{
			ID: "s", Title: "Services by CPU and latency", Width: w, Height: h, Standalone: standalone,
			X:      Axis{Ticks: 4, Unit: "%"},
			Y:      Axis{Ticks: 2, Unit: " ms"},
			Bubble: BubbleScale{Label: "Requests", Unit: "/min", Max: 50000, Radius: 14},
			Marks: []Mark{
				Dot{Name: "web", X: Floats{58, 34, 46, 24}, Y: []float64{180, 130, 270, 220}, Size: []float64{46000, 21000, 9000, 3500}},
				Dot{Name: "batch", X: Floats{72, 40, 64}, Y: []float64{300, 330, 230}, Size: []float64{28000, 12000, 5000}},
			},
		}
		if mut != nil {
			mut(c)
		}
		return c
	}
	zero := func(ticks int) func(*Chart) {
		return func(c *Chart) { c.Y.Zero, c.Y.Ticks = true, ticks }
	}
	// nearZero is an error rate (0.4 to 6 %) by CPU (2 to 97 %), the
	// largest bubble at the low end of both; sign -1 mirrors it below zero.
	nearZero := func(sign float64) *Chart {
		ys := []float64{0.4, 2.5, 4, 6}
		for i := range ys {
			ys[i] *= sign
		}
		return &Chart{
			ID: "z", Width: 320, Height: 160,
			X:      Axis{Unit: "%"},
			Y:      Axis{Unit: "%"},
			Bubble: BubbleScale{Radius: 20},
			Marks:  []Mark{Dot{Name: "a", X: Floats{2, 30, 55, 97}, Y: ys, Size: []float64{900, 300, 200, 100}}},
		}
	}
	// first lays the chart out as its first layout does: the same chart
	// with plain dots, a point with a missing size missing its y, whose
	// layout does not depend on the sizes.
	first := func(t *testing.T, c *Chart) *plan {
		t.Helper()
		plain := *c
		plain.Marks = nil
		for _, m := range c.Marks {
			if d, ok := m.(Dot); ok && d.Size != nil {
				d.Y = slices.Clone(d.Y)
				for i, v := range d.Size {
					if !validSize(v) {
						d.Y[i] = nan
					}
				}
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
	newp := func(t *testing.T, c *Chart) *plan {
		t.Helper()
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	// bubbles returns each drawn bubble's x (NaN off a linear axis), y and
	// radius in p0's plot box, by the bubble scale (Radius, or 20, at the
	// size Max, or the largest drawn size) held to a quarter of the plot's
	// shorter side, leaving out radius 0; and the largest radius.
	type bub struct{ x, y, r float64 }
	bubbles := func(c *Chart, p0 *plan) (out []bub, R float64) {
		r0 := c.Bubble.Radius
		if r0 == 0 {
			r0 = defaultBubbleRadius
		}
		drawn := func(d Dot, i int) (x float64, ok bool) {
			x = nan
			if xs, isF := d.X.(Floats); isF {
				x = xs[i]
				if !valid(x) {
					return x, false
				}
			}
			return x, valid(d.Y[i]) && validSize(d.Size[i])
		}
		most := c.Bubble.Max
		for _, m := range c.Marks {
			if d, ok := m.(Dot); ok && d.Size != nil && c.Bubble.Max == 0 {
				for i := range d.Y {
					if _, ok := drawn(d, i); ok {
						most = math.Max(most, d.Size[i])
					}
				}
			}
		}
		limit := math.Min(p0.r-p0.l, p0.b-p0.t) / 4
		for _, m := range c.Marks {
			d, ok := m.(Dot)
			if !ok || d.Size == nil || most <= 0 {
				continue
			}
			for i := range d.Y {
				x, ok := drawn(d, i)
				if !ok || d.Size[i] <= 0 {
					continue
				}
				r := math.Min(r0*math.Sqrt(d.Size[i]/most), limit)
				out = append(out, bub{x, d.Y[i], r})
				R = math.Max(R, r)
			}
		}
		return out, R
	}
	// fit is the rule on one axis: n the first layout's domain, P the
	// plot's length along the axis, value a bubble's value on it.
	fit := func(n [2]float64, P, R float64, bs []bub, value func(bub) float64) [2]float64 {
		n0, n1 := n[0], n[1]
		S := n1 - n0
		lo, hi, fits := n0, n1, true
		for _, b := range bs {
			v := value(b)
			if !valid(v) {
				continue
			}
			if v-b.r*S/P < n0 || v+b.r*S/P > n1 {
				fits = false
			}
			lo, hi = math.Min(lo, v-b.r*S/(P-2*R)), math.Max(hi, v+b.r*S/(P-2*R))
		}
		if fits {
			return n
		}
		if n0 >= 0 {
			lo = math.Max(lo, 0)
		}
		if n1 <= 0 {
			hi = math.Min(hi, 0)
		}
		return [2]float64{lo, hi}
	}
	// want returns the y and linear x domains the rule draws c with ([0 0]
	// for an x axis of another kind), and c's first layout.
	want := func(t *testing.T, c *Chart) (y, x [2]float64, p0 *plan) {
		t.Helper()
		p0 = first(t, c)
		bs, R := bubbles(c, p0)
		y = fit(p0.y.Domain(), p0.b-p0.t, R, bs, func(b bub) float64 { return b.y })
		if d := c.Y.Domain; d[0] != d[1] {
			y = d
		}
		if p0.xk == xLinear {
			x = fit(p0.x.lin.Domain(), p0.r-p0.l, R, bs, func(b bub) float64 { return b.x })
			if d := c.X.Domain; d[0] != d[1] {
				x = d
			}
		}
		return y, x, p0
	}
	// inside checks that every bubble lies inside the plot, its edge at
	// most 1 px past the plot's (the second layout's margins may move the
	// plot a little), except, when cut, on a side where the domain ends at
	// zero, which the plot's edge may cut.
	inside := func(t *testing.T, p *plan, cut bool) {
		t.Helper()
		yd := p.y.Domain()
		xd := [2]float64{nan, nan}
		if p.x.lin != nil {
			xd = p.x.lin.Domain()
		}
		skip := func(end float64) bool { return cut && end == 0 }
		for _, s := range p.series {
			for i, r := range s.rad {
				if math.IsNaN(r) || r == 0 {
					continue
				}
				x, y := s.px[i], s.pyHi[i]
				if !skip(xd[0]) && x-r < p.l-1 || !skip(xd[1]) && x+r > p.r+1 ||
					!skip(yd[1]) && y-r < p.t-1 || !skip(yd[0]) && y+r > p.b+1 {
					t.Errorf("bubble at (%v, %v) r %v leaves the plot %v %v %v %v", x, y, r, p.l, p.t, p.r, p.b)
				}
			}
		}
	}
	// ticks checks one axis's ticks against the first layout's: an axis
	// the bubbles extended keeps the first layout's step, so the multiples
	// of that step inside its domain include each of the first layout's
	// ticks bit for bit, and they are drawn thinned to every every-th of
	// them, every the smallest whole number that puts them room px apart
	// (see linearTicks; on x, room is the labels' width, see xRoom), the
	// same step sitting closer on a wider domain; a kept axis's ticks are
	// chosen as usual. a0 and a are the axis in the first and the final
	// layout.
	type axisTicks struct {
		lin    linearAxis
		count  int
		step   float64   // the carried step (stepY or stepX)
		room   float64   // the thinning's room (0 on a kept axis's x)
		px     []float64 // the labels' positions
		labels int       // the number of labels drawn
	}
	ticks := func(t *testing.T, axis string, a0, a axisTicks) {
		t.Helper()
		d0, d := a0.lin.Domain(), a.lin.Domain()
		first := a0.lin.Ticks(a0.count)
		if d == d0 {
			if a.step != 0 {
				t.Errorf("%s: kept domain %v carries step %v", axis, d, a.step)
			}
			return
		}
		want := a0.lin.s.TickStep(a0.count)
		if a.step != want {
			t.Fatalf("%s: step %v, want the first layout's %v", axis, a.step, want)
		}
		got := linearTicks(a.lin, a.count, a.step, 0)
		if len(got) < len(first) || a.labels < min(2, a0.labels) || a.room == 0 && a.labels < a0.labels {
			t.Errorf("%s: %d ticks %v (%d labels), first layout %d %v (%d labels)", axis, len(got), got, a.labels, len(first), first, a0.labels)
		}
		for _, f := range first {
			if !slices.ContainsFunc(got, func(g float64) bool { return math.Float64bits(g) == math.Float64bits(f) }) {
				t.Errorf("%s: first layout's tick %v missing from %v", axis, f, got)
			}
		}
		for i, g := range got {
			if g < d[0] || g > d[1] || g == 0 && math.Signbit(g) {
				t.Errorf("%s: tick %v outside %v (or −0)", axis, g, d)
			}
			if q := g / want; math.Abs(q-math.Round(q)) > 1e-9 {
				t.Errorf("%s: tick %v is not a multiple of %v", axis, g, want)
			}
			if i > 0 && math.Abs(g-got[i-1]-want) > want*1e-9 {
				t.Errorf("%s: ticks %v and %v are not one step %v apart", axis, got[i-1], g, want)
			}
		}
		if len(got) > 0 && (got[0]-want >= d[0] || got[len(got)-1]+want <= d[1]) {
			t.Errorf("%s: ticks %v leave out a multiple of %v inside %v", axis, got, want, d)
		}
		// The thinning: every is the smallest that puts every every-th
		// tick room apart, at most len(got) − 1, and drawn is each tick of
		// got whose index (its multiple of the step) is a multiple of
		// every, or, when those are fewer than every every-th tick from
		// the lowest and do not keep zero with another tick, those.
		drawn := linearTicks(a.lin, a.count, a.step, a.room)
		every := 1
		if len(got) > 2 {
			gap := math.Abs(a.lin.Map(got[1]) - a.lin.Map(got[0]))
			for float64(every)*gap < a.room && every < len(got)-1 {
				every++
			}
		}
		thinned := make([]float64, 0, len(got))
		for _, g := range got {
			if math.Mod(math.Round(g/want), float64(every)) == 0 {
				thinned = append(thinned, g)
			}
		}
		zero := len(got) > 0 && got[0] <= 0 && got[len(got)-1] >= 0
		if len(thinned) < (len(got)-1)/every+1 && (!zero || len(thinned) < 2) {
			thinned = thinned[:0]
			for i := 0; i < len(got); i += every {
				thinned = append(thinned, got[i])
			}
		}
		if !slices.EqualFunc(drawn, thinned, func(a, b float64) bool { return math.Float64bits(a) == math.Float64bits(b) }) {
			t.Errorf("%s: drawn ticks %v, want every %d-th of %v, %v", axis, drawn, every, got, thinned)
		}
		if len(got) >= 2 && len(drawn) < 2 {
			t.Errorf("%s: %d ticks drawn %v of %v", axis, len(drawn), drawn, got)
		}
		// More than two drawn: thinned or not, they are room px apart
		// (only the two-tick fallback may be closer).
		for i := 1; len(drawn) > 2 && i < len(drawn); i++ {
			if gap := math.Abs(a.lin.Map(drawn[i]) - a.lin.Map(drawn[i-1])); gap < a.room {
				t.Errorf("%s: ticks %v and %v %v px apart, room %v", axis, drawn[i-1], drawn[i], gap, a.room)
			}
		}
		if a.px != nil && len(a.px) != len(drawn) {
			t.Errorf("%s: %d labels drawn, want one per tick %v", axis, len(a.px), drawn)
		}
		for i := range a.px {
			if i < len(drawn) && a.px[i] != a.lin.Map(drawn[i]) {
				t.Errorf("%s: label %d at %v, want at tick %v (%v)", axis, i, a.px[i], drawn[i], a.lin.Map(drawn[i]))
			}
		}
	}
	yTicks := func(p *plan) axisTicks {
		px := make([]float64, len(p.yTicks))
		for i, l := range p.yTicks {
			px[i] = l.v
		}
		return axisTicks{p.yLin, p.yCount, p.stepY, p.fTick, px, len(p.yTicks)}
	}
	// xSpace is the least space between neighboring labels of an
	// extended x axis's ticks, anchored as they would be drawn (+Inf for
	// fewer than two), and xRoom the room its multiples are thinned to (0
	// for any other axis): the widest of their labels plus the gap thin
	// keeps between x labels; half the widest label more when thin would
	// drop any of the labels drawn at that room, an edge label anchored
	// at its outer end reaching that much further in (grown); and when
	// those labels still overlap, the room that gives the smallest every
	// (1 to m − 1) whose labels clear by the gap, or else the one whose
	// labels leave the most space, 0 or more (searched), as every·g, g
	// being the distance between neighboring multiples.
	type xThin struct {
		all             []float64
		format          func(float64) string
		gap             float64
		widest          float64
		grown, searched bool
	}
	xSpace := func(p *plan, x xThin, ticks []float64) float64 {
		ls := make([]tickLabel, len(ticks))
		for i, v := range ticks {
			ls[i] = tickLabel{v: p.xLin.Map(v), text: x.format(v), w: textwidth.Width(x.format(v), p.fTick), anchor: "middle"}
		}
		p.anchorTicks(ls)
		least := math.Inf(1)
		for i := 1; i < len(ls); i++ {
			_, end := ls[i-1].extent()
			start, _ := ls[i].extent()
			least = math.Min(least, start-end)
		}
		return least
	}
	xRoom := func(p *plan) (float64, xThin) {
		d := p.xLin.Domain()
		var x xThin
		x.all = stepTicks(d[0], d[1], p.stepX, 1)
		if p.xk != xLinear || p.stepX == 0 || x.all == nil {
			return 0, x
		}
		x.format = p.c.X.Format
		if x.format == nil {
			x.format = scale.TickFormat(x.all)
		}
		for _, v := range x.all {
			x.widest = math.Max(x.widest, textwidth.Width(x.format(v), p.fTick))
		}
		x.gap = math.Max(minLabelGap, p.fTick)
		room := x.widest + x.gap
		if xSpace(p, x, linearTicks(p.xLin, p.x.count, p.stepX, room)) >= x.gap {
			return room, x
		}
		x.grown, room = true, 1.5*x.widest+x.gap
		if len(x.all) < 2 || xSpace(p, x, linearTicks(p.xLin, p.x.count, p.stepX, room)) >= 0 {
			return room, x
		}
		x.searched = true
		g := math.Abs(p.xLin.Map(x.all[1]) - p.xLin.Map(x.all[0]))
		most := math.Inf(-1)
		for every := 1; every < len(x.all); every++ {
			s := xSpace(p, x, linearTicks(p.xLin, p.x.count, p.stepX, float64(every)*g))
			if s >= x.gap {
				return float64(every) * g, x
			}
			if s >= 0 && s > most {
				room, most = float64(every)*g, s
			}
		}
		return room, x
	}
	xTicks := func(p *plan) axisTicks {
		px := make([]float64, len(p.xTicks))
		for i, l := range p.xTicks {
			px[i] = l.v
		}
		room, _ := xRoom(p)
		return axisTicks{p.xLin, p.x.count, p.stepX, room, px, len(p.xTicks)}
	}
	stepRule := func(t *testing.T, p0, p *plan) {
		t.Helper()
		ticks(t, "y", yTicks(p0), yTicks(p))
		if p.xk != xLinear {
			return
		}
		ticks(t, "x", xTicks(p0), xTicks(p))
		// An extended x's labels, more than two, clear each other by the
		// gap thin keeps, as they are drawn (anchored at an end or not).
		if p.stepX > 0 && len(p.xTicks) > 2 && len(thin(slices.Clone(p.xTicks), math.Max(minLabelGap, p.fTick))) < len(p.xTicks) {
			t.Errorf("x labels %+v crowd", p.xTicks)
		}
		// Two that overlap as drawn are the lowest and the highest
		// multiple, and every choice of the rule would overlap too.
		if p.stepX > 0 && len(p.xTicks) == 2 {
			a, b := p.xTicks[0], p.xTicks[1]
			_, end := a.extent()
			if start, _ := b.extent(); end > start {
				_, x := xRoom(p)
				if len(x.all) < 2 || a.text != x.format(x.all[0]) || b.text != x.format(x.all[len(x.all)-1]) {
					t.Errorf("x labels %q and %q overlap and are not the lowest and the highest multiple", a.text, b.text)
				}
				for every := 1; every < len(x.all); every++ {
					if s := xSpace(p, x, stepEvery(p.xLin, x.all, p.stepX, every)); s >= 0 {
						t.Errorf("x labels %q and %q overlap, but every %d leaves %v px", a.text, b.text, every, s)
					}
				}
			}
		}
	}
	tests := []struct {
		name         string
		c            *Chart
		wantY, wantX [2]float64 // exact outcomes; [0 0]: the rule's only
		keep         bool       // both domains are the first layout's
		cut          bool       // a bubble may be cut at a zero end
	}{
		// The charttypes tile: its round domain holds every bubble.
		{name: "charttypes tile", c: services(320, 160, true, nil), wantY: [2]float64{0, 400}, keep: true},
		{name: "tile, Y.Zero", c: services(320, 160, true, zero(2)), wantY: [2]float64{0, 400}},
		{name: "82 px plot, Y.Zero", c: services(320, 130, false, zero(0)), wantY: [2]float64{0, 400}},
		// So short a plot does not hold them in its round domain.
		{name: "33 px plot", c: services(320, 120, true, zero(0))},
		{name: "640x320, Y.Zero", c: services(640, 320, false, zero(0)), wantY: [2]float64{0, 350}},
		{name: "bars 30 to 50 and bubbles", c: &Chart{
			ID: "b", Width: 320, Height: 160,
			Bubble: BubbleScale{Radius: 18},
			Marks: []Mark{
				Bar{Name: "reqs", X: Categories{"a", "b", "c", "d"}, Y: []float64{30, 45, 38, 50}},
				Dot{Name: "lat", X: Categories{"a", "b", "c", "d"}, Y: []float64{32, 41, 47, 35}, Size: []float64{10, 40, 20, 30}},
			},
		}, wantY: [2]float64{0, 60}},
		{name: "near zero", c: nearZero(1), cut: true},
		{name: "near zero, below it", c: nearZero(-1), cut: true},
		{name: "linear x and y", c: linear(nil)},
		// One point sits mid-domain after the one-point widening, so its
		// bubble fits.
		{name: "one point", c: &Chart{Marks: []Mark{Dot{X: Floats{5}, Y: []float64{50}, Size: []float64{3}}}}, keep: true},
		{name: "fixed x", c: linear(func(c *Chart) { c.X.Domain = [2]float64{0, 40} }), wantX: [2]float64{0, 40}},
		{name: "fixed y", c: linear(func(c *Chart) { c.Y.Domain = [2]float64{0, 10} }), wantY: [2]float64{0, 10}},
		{name: "both fixed", c: linear(func(c *Chart) { c.X.Domain, c.Y.Domain = [2]float64{0, 40}, [2]float64{0, 10} }), wantX: [2]float64{0, 40}, wantY: [2]float64{0, 10}},
		{name: "zero sizes", c: linear(func(c *Chart) { c.Marks[0] = Dot{X: Floats{1, 2}, Y: []float64{1, 2}, Size: []float64{0, 0}} }), keep: true},
		{name: "no bubble drawn", c: linear(func(c *Chart) { c.Marks[0] = Dot{X: Floats{1, 2}, Y: []float64{1, 2}, Size: []float64{nan, -1}} }), keep: true},
		{name: "categories", c: &Chart{Marks: []Mark{Dot{X: Categories{"a", "b", "c"}, Y: []float64{5, 6, 9}, Size: sizes}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wy, wx, p0 := want(t, tt.c)
			p := newp(t, tt.c)
			if d := p.y.Domain(); d != wy {
				t.Errorf("y domain %v, want %v (first layout %v)", d, wy, p0.y.Domain())
			}
			if tt.wantY != ([2]float64{}) && wy != tt.wantY {
				t.Errorf("the rule's y domain is %v, want %v", wy, tt.wantY)
			}
			switch p.xk {
			case xLinear:
				if d := p.x.lin.Domain(); d != wx {
					t.Errorf("x domain %v, want %v (first layout %v)", d, wx, p0.x.lin.Domain())
				}
				if tt.wantX != ([2]float64{}) && wx != tt.wantX {
					t.Errorf("the rule's x domain is %v, want %v", wx, tt.wantX)
				}
			case xBand:
				if p.fitX != ([2]float64{}) {
					t.Errorf("categories fitted to %v", p.fitX)
				}
			}
			if tt.keep && (p.y.Domain() != p0.y.Domain() || p.xk == xLinear && p.x.lin.Domain() != p0.x.lin.Domain()) {
				t.Errorf("domains y %v x %v, want the first layout's", p.y.Domain(), p.x.lin.Domain())
			}
			if p.padT != (xGap{}) {
				t.Errorf("time pad %v on a linear chart", p.padT)
			}
			inside(t, p, tt.cut)
			stepRule(t, p0, p)
		})
	}
	// The near-zero charts' largest bubble overhangs the low ends of both
	// round domains: each end held at zero stays there, and the plot's
	// edges cut the bubble.
	t.Run("never across zero", func(t *testing.T) {
		for _, sign := range []float64{1, -1} {
			p := newp(t, nearZero(sign))
			d := p.y.Domain()
			if sign > 0 && d[0] != 0 || sign < 0 && d[1] != 0 {
				t.Errorf("sign %v: y domain %v crosses zero", sign, d)
			}
			if x := p.x.lin.Domain(); x[0] != 0 {
				t.Errorf("sign %v: x domain %v crosses zero", sign, x)
			}
		}
	})
	// A bubble moving toward an edge: the round domain is kept while the
	// bubble fits inside it, then extended to it, at the fit test's
	// threshold; toward the zero end the domain never moves.
	t.Run("threshold", func(t *testing.T) {
		// Anchors of size 0 (radius 0) hold both first-layout domains at
		// 0 to 100.
		at := func(v float64) *Chart {
			return &Chart{ID: "w", Width: 400, Height: 240, Marks: []Mark{
				Dot{Name: "anchors", X: Floats{0, 100}, Y: []float64{0, 100}, Size: []float64{0, 0}},
				Dot{Name: "b", X: Floats{50}, Y: []float64{v}, Size: []float64{1}},
			}}
		}
		n := [2]float64{0, 100}
		var fitted, extended, clamped int
		for v := 0.0; v <= 100; v += 0.5 {
			c := at(v)
			wy, wx, p0 := want(t, c)
			if p0.y.Domain() != n || p0.x.lin.Domain() != n {
				t.Fatalf("v %v: first layout y %v x %v", v, p0.y.Domain(), p0.x.lin.Domain())
			}
			P, R := p0.b-p0.t, math.Min(defaultBubbleRadius, math.Min(p0.r-p0.l, p0.b-p0.t)/4)
			p := newp(t, c)
			d := p.y.Domain()
			cut := false
			switch {
			case v+R*100/P <= 100 && v-R*100/P >= 0:
				fitted++
				if d != n {
					t.Errorf("v %v fits, y domain %v", v, d)
				}
			case v > 50:
				extended++
				if hi := v + R*100/(P-2*R); d != [2]float64{0, hi} {
					t.Errorf("v %v: y domain %v, want 0 to %v", v, d, hi)
				}
			default:
				clamped++
				cut = true
				if d != n {
					t.Errorf("v %v: y domain %v, want it held at zero", v, d)
				}
			}
			if d != wy || p.x.lin.Domain() != wx || wx != n {
				t.Errorf("v %v: domains y %v x %v, want %v %v", v, d, p.x.lin.Domain(), wy, wx)
			}
			inside(t, p, cut)
			stepRule(t, p0, p)
		}
		if fitted == 0 || extended == 0 || clamped == 0 {
			t.Errorf("fitted %d, extended %d, held at zero %d: the sweep misses a case", fitted, extended, clamped)
		}
	})
	// Short and narrow plots whose extended domains once got a tick step
	// of their own, chosen afresh for the wider span, with no multiple of
	// it inside the domain but one (or none in the ports): each keeps the
	// first layout's step, and every tick label the first layout drew
	// unless the multiples would crowd the plot and are thinned.
	t.Run("ticks keep the first layout's step", func(t *testing.T) {
		dot := func(id string, w, h, radius, most float64, xs, ys, size []float64) *Chart {
			return &Chart{
				ID: id, Width: w, Height: h,
				Bubble: BubbleScale{Radius: radius, Max: most},
				Marks:  []Mark{Dot{Name: "a", X: Floats(xs), Y: ys, Size: size}},
			}
		}
		tests := []struct {
			name             string
			c                *Chart
			wantY, wantX     []string // the final layout's labels; nil: not checked
			extendY, extendX bool     // the bubbles extend the axis
			firstY, firstX   []string // the first layout's labels; nil: not checked
		}{
			// Go drew one y label ("0").
			{
				name: "m3", c: dot("m3", 320, 120, 40, 0, []float64{0, 100}, []float64{-55.9, 34.2}, []float64{1, 1}),
				firstY: []string{"−100", "0", "100"}, wantY: []string{"−100", "0", "100"}, extendY: true,
				wantX: []string{"0", "50", "100"}, extendX: true,
			},
			// The Node port drew no y label.
			{
				name: "m1", c: dot("m1", 320, 104, 24, 0, []float64{0, 100}, []float64{1469.4, 1484.7}, []float64{1, 1}),
				firstY: []string{"1,460", "1,480", "1,500"}, wantY: []string{"1,460", "1,480", "1,500"}, extendY: true, extendX: true,
			},
			// The Node and Python ports drew no x label.
			{
				name: "c1856", c: func() *Chart {
					c := dot("c1856", 200, 194, 60, 0,
						[]float64{65.517472092, 81.449176828, 69.6906767, 80.474657042, 74.582836601},
						[]float64{43.235, 70.927, 54.328, 14.026, 98.307},
						[]float64{100, 100, 66.544, 48.048, 15.257})
					c.Standalone = true
					return c
				}(),
				wantX: []string{"60", "80", "100"}, extendY: true, extendX: true,
			},
			// The Python port drew no x label; the step of 0.02 is a
			// decimal one, and y gains a tick below the first layout's.
			{
				name: "c1812", c: func() *Chart {
					c := dot("c1812", 220, 177, 40, 0, []float64{0.318164526, 0.336834775}, []float64{96.258, 92.027}, []float64{100, 100})
					c.Title = "Title"
					return c
				}(),
				firstY: []string{"92", "94", "96", "98"}, wantY: []string{"90", "92", "94", "96", "98"}, extendY: true,
				wantX: []string{"0.30", "0.32", "0.34"}, extendX: true,
			},
			// A decimal step below zero, with a tick count of 2.
			{
				name: "c2441", c: func() *Chart {
					c := dot("c2441", 320, 150, 30, 0, []float64{-0.214219, -0.174689, -0.219368}, []float64{10969.309661, 10876.125119, 10726.472762}, []float64{100, 100, 100})
					c.Title, c.X.Ticks, c.Y.Ticks = "Title", 2, 2
					return c
				}(),
				wantX: []string{"−0.22", "−0.20", "−0.18", "−0.16"}, extendX: true, extendY: true,
			},
			// The extended y domain crosses 10,000, so its labels switch to
			// the compact form; its ticks are still the first layout's and
			// two more.
			{
				name: "c708", c: dot("c708", 320, 146, 30, 50,
					[]float64{15.503437, 21.694499, 18.292979, 19.810131},
					[]float64{4954.191213, 7378.811781, 5146.791462, 2232.164404},
					[]float64{100, 100, 90.803, 100}),
				firstY: []string{"2,000", "4,000", "6,000", "8,000"}, wantY: []string{"0", "2K", "4K", "6K", "8K", "10K"}, extendY: true, extendX: true,
			},
			// x keeps its step, −10,350 to −10,200 by 50, but the same step
			// sits closer on the wider domain and its labels would crowd:
			// every other one is drawn, the multiples of 100, as many as
			// every other one from the lowest.
			{
				name: "c153", c: func() *Chart {
					c := dot("c153", 320, 153, 0, 50, []float64{-10318.602491, -10214.537723}, []float64{1284.559215, 1265.377528}, []float64{100, 100})
					c.Standalone = true
					return c
				}(),
				wantX: []string{"−10.30K", "−10.20K"}, extendX: true, extendY: true,
			},
			// A 36 px plot: y keeps its step of 20, but 20 to 120 by 20 put
			// the labels 7.2 px apart, stacked; they are thinned to the
			// multiples of 40, 14.4 px apart.
			{
				name: "c2276", c: func() *Chart {
					c := dot("c2276", 320, 124, 60, 0, []float64{-86.052152905, -67.752519039}, []float64{92.056, 49.278}, []float64{100, 100})
					c.Title, c.Standalone = "Title", true
					return c
				}(),
				firstY: []string{"40", "60", "80", "100"}, wantY: []string{"40", "80", "120"}, extendY: true,
			},
			// Three multiples of 0.05, 10.46 px apart: the multiples of
			// 0.1 would leave only 0, fewer than two, so every other one
			// from the lowest is drawn instead and 0 is not.
			{
				name: "c83", c: func() *Chart {
					c := dot("c83", 320, 120, 0, 50,
						[]float64{0.265979, 0.294459, 0.053635, 0.082166, -0.10974, 0.185583, -0.021852},
						[]float64{-0.016361, 0.02259, 0.017886, 0.000859, -0.035169, 0.008296, 0.009554},
						[]float64{58.332, 100, 80.559, 90.043, 100, 32.9, 10.513})
					c.Title, c.Standalone = "Title", true
					return c
				}(),
				firstY: []string{"−0.05", "0", "0.05"}, wantY: []string{"−0.05", "0.05"}, extendY: true,
			},
			// Five multiples of 0.02 crowd the plot: every other one from
			// the lowest would be −0.02, 0.02 and 0.06 and drop the first
			// layout's 0, so the multiples of 0.04 are drawn, 0 among them,
			// though they are one fewer.
			{
				name: "c146", c: func() *Chart {
					c := dot("c146", 320, 129, 10, 0, []float64{57.97942, 57.531806, 62.37214},
						[]float64{0.035573, 0.010089, -0.011452}, []float64{100, 100, 100})
					c.Title, c.Standalone = "Title", true
					return c
				}(),
				firstY: []string{"−0.02", "0", "0.02", "0.04"}, wantY: []string{"0", "0.04"}, extendY: true,
			},
			// The same with negative ticks: −6 to 2 by 2, every other one
			// in zero's phase, −4 and 0, not −6, −2 and 2.
			{
				name: "c1124", c: func() *Chart {
					c := dot("c1124", 320, 102, 24, 0, []float64{0.10899, 0.112537, 0.109423, 0.113751},
						[]float64{-3.456905, -1.78004, -0.700542, 0.141578}, []float64{100, 68.055, 47.938, 100})
					c.Standalone = true
					return c
				}(),
				firstY: []string{"−4", "−2", "0", "2"}, wantY: []string{"−4", "0"}, extendY: true,
			},
			// Narrow plots whose extended x Go thinned to one label by
			// width, every k-th from the first, though the first layout
			// drew two. x210: −0.005, 0 and 0.005 sit 19.4 px apart and
			// their labels need 38.5 + 12 px, so every other one (at most
			// m − 1 = 2); the multiples of 0.01 leave 0 alone, fewer than
			// two, so every other one from the lowest is drawn.
			{
				name: "x210", c: func() *Chart {
					c := dot("x210", 124, 120, 40, 50, []float64{0.004191, -0.002709}, []float64{-0.003119, 0.001059}, []float64{100, 100})
					c.Title = "Title"
					return c
				}(),
				firstX: []string{"−0.005", "0.005"}, wantX: []string{"−0.005", "0.005"}, extendX: true, extendY: true,
			},
			{
				name: "x302", c: func() *Chart {
					c := dot("x302", 110, 220, 0, 100,
						[]float64{730.380386, -163.88628, 950.208711, 668.423012, -95.312615, -73.603352},
						[]float64{-0.001989, -0.009926, -0.026212, -0.00624, -0.013952, -0.014986},
						[]float64{100, 100, 100, 77.338, 84.704, 38.494})
					c.Title = "Title"
					return c
				}(),
				firstX: []string{"−1,000", "1,000"}, wantX: []string{"−1,000", "1,000"}, extendX: true,
			},
			// −0.04, −0.02 and 0, 14.5 px apart: every other one, the
			// multiples of 0.04, keep 0.
			{
				name: "x1136", c: func() *Chart {
					c := dot("x1136", 130, 172, 60, 0,
						[]float64{-0.008025, -0.034392, -0.002197, -0.027636, -0.028564, -0.025867, -0.009059},
						[]float64{-0.000738, -0.000715, 0.000111, -0.001517, -0.001472, -5.7e-05, 0.000208},
						[]float64{80.21, 100, 100, 100, 68.152, 59.598, 100})
					c.Standalone = true
					return c
				}(),
				firstX: []string{"−0.04", "0"}, wantX: []string{"−0.04", "0"}, extendX: true,
			},
			// 0 to 8,000 by 2,000, 8.7 px apart, labels 31.2 + 12 px: every
			// 5th would do, but at most m − 1 = 4, the multiples of 8,000,
			// 0 among them.
			{
				name: "x943", c: func() *Chart {
					c := dot("x943", 133, 212, 40, 100,
						[]float64{5142.053161, 1111.880736, 945.770696, 1144.115379},
						[]float64{-0.000129, -0.00019, -0.000272, -0.000219}, []float64{100, 85.892, 100, 87.31})
					c.Title, c.Standalone = "Title", true
					return c
				}(),
				firstX: []string{"0", "6,000"}, wantX: []string{"0", "8,000"}, extendX: true,
			},
			// Sixteen multiples of 0.002, 3.5 px apart: every 15th, which
			// the multiples of 0.03 (−0.03 alone) cannot be, so the lowest
			// and the highest, −0.038 and −0.008; but −0.008, anchored at
			// its end, would overlap −0.038 by 5.4 px, so Go takes every
			// 13th from the lowest, the choice that leaves the most space
			// (10.5 px, none clearing by the 12 px gap).
			{
				name: "x78", c: func() *Chart {
					c := dot("x78", 110, 158, 0, 0, []float64{-0.030406, -0.015554, -0.019096},
						[]float64{-535.8949, -481.089216, -440.907531}, []float64{100, 100, 100})
					c.Title, c.X.Ticks = "Title", 8
					return c
				}(),
				firstX: []string{"−0.032", "−0.014"}, wantX: []string{"−0.038", "−0.012"}, extendX: true, extendY: true,
			},
			// The same, 15 multiples of 0.00005: −0.00040 and 0.00030
			// would overlap by 31 px; every 7th, the multiples of 0.00035,
			// keeps 0.
			{
				name: "x1509", c: func() *Chart {
					c := dot("x1509", 146, 211, 60, 50,
						[]float64{0.000147, -0.000219, -1.3e-05, -0.000202, -0.000204, 5e-05, -0.000142},
						[]float64{-1.527234, -1.621223, -0.873291, -1.2983, -2.263849, -1.396167, -0.482256},
						[]float64{100, 100, 88.256, 94.566, 100, 39.178, 100})
					c.Standalone, c.X.Ticks = true, 8
					return c
				}(),
				wantX: []string{"−0.00035", "0"}, extendX: true,
			},
			// A 28 px plot: −0.0015, −0.0010 and −0.0005, labels 49 px
			// wide. No two clear each other, so the lowest and the
			// highest are drawn, overlapping, not one alone.
			{
				name: "x399", c: func() *Chart {
					c := dot("x399", 124, 154, 40, 0, []float64{-0.001411, -0.000757, -0.001216},
						[]float64{0.000444, 0.000244, 0.001451}, []float64{100, 100, 100})
					c.Standalone, c.X.Ticks, c.Y.Ticks = true, 2, 8
					return c
				}(),
				wantX: []string{"−0.0015", "−0.0005"}, extendX: true, extendY: true,
			},
		}
		texts := func(ts []tickLabel) []string {
			out := make([]string, len(ts))
			for i, l := range ts {
				out[i] = l.text
			}
			return out
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				p0, p := first(t, tt.c), newp(t, tt.c)
				if got := p.y.Domain() != p0.y.Domain(); got != tt.extendY {
					t.Errorf("y extended %v, want %v (%v from %v)", got, tt.extendY, p.y.Domain(), p0.y.Domain())
				}
				if got := p.x.lin.Domain() != p0.x.lin.Domain(); got != tt.extendX {
					t.Errorf("x extended %v, want %v (%v from %v)", got, tt.extendX, p.x.lin.Domain(), p0.x.lin.Domain())
				}
				for _, c := range []struct {
					name      string
					got, want []string
				}{
					{"first y", texts(p0.yTicks), tt.firstY},
					{"y", texts(p.yTicks), tt.wantY},
					{"first x", texts(p0.xTicks), tt.firstX},
					{"x", texts(p.xTicks), tt.wantX},
				} {
					if c.want != nil && !slices.Equal(c.got, c.want) {
						t.Errorf("%s labels %q, want %q", c.name, c.got, c.want)
					}
				}
				// An extended y's labels sit the tick font size apart or more.
				for i := 1; tt.extendY && i < len(p.yTicks); i++ {
					if gap := p.yTicks[i-1].v - p.yTicks[i].v; gap < p.fTick {
						t.Errorf("y labels %q and %q %v px apart", p.yTicks[i-1].text, p.yTicks[i].text, gap)
					}
				}
				stepRule(t, p0, p)
				assertSpec(t, tt.c.ID, mustRender(t, tt.c), nil)
			})
		}
		// The narrow plots at every width from 110 to 199 px, with y labels
		// and without (a margin of 8 px, where edge x labels are anchored
		// at their ends): no extended x draws fewer than two labels, nor
		// more than two that crowd, nor two that overlap where a choice of
		// the rule would not (see stepRule).
		t.Run("narrow x", func(t *testing.T) {
			var extended, grown, searched int
			for _, tt := range tests {
				if !strings.HasPrefix(tt.name, "x") {
					continue
				}
				for _, hide := range []bool{false, true} {
					for w := 110.0; w < 200; w++ {
						c := *tt.c
						c.Width, c.Y.Hide = w, hide
						p0, p := first(t, &c), newp(t, &c)
						stepRule(t, p0, p)
						d := p.xLin.Domain()
						if p.xk != xLinear || p.stepX == 0 {
							continue
						}
						extended++
						if _, x := xRoom(p); x.grown {
							grown++
							if x.searched {
								searched++
							}
						}
						if m := len(stepTicks(d[0], d[1], p.stepX, 1)); m >= 2 && len(p.xTicks) < 2 {
							t.Errorf("%s at %v px (y hidden %v): %d x labels of %d multiples", tt.name, w, hide, len(p.xTicks), m)
						}
					}
				}
			}
			if extended == 0 || grown == 0 || searched == 0 {
				t.Errorf("%d extended x axes, %d with anchored labels that grew the room, %d whose two labels still overlapped: the sweep misses a case", extended, grown, searched)
			}
		})
	})
	t.Run("time x", func(t *testing.T) {
		c := &Chart{ID: "t", Marks: []Mark{Dot{Name: "a", X: minutes(3, 7), Y: []float64{5, 6, 9}, Size: sizes}}}
		p0 := first(t, c)
		R := math.Min(defaultBubbleRadius, math.Min(p0.r-p0.l, p0.b-p0.t)/4) // size 100 is the max
		t0d, t1d := p0.timeDomain()
		ns := new(big.Float).SetPrec(256).SetInt64(int64(t1d.Sub(t0d)))
		ns.Mul(ns, big.NewFloat(R))
		ns.Quo(ns, big.NewFloat((p0.r-p0.l)-2*R))
		pad, _ := ns.Int64()
		p := newp(t, c)
		if got := p.padT.sec*1e9 + p.padT.ns; got != pad || pad <= 0 {
			t.Errorf("time pad %d ns, want %d", got, pad)
		}
		d0, d1 := p.timeDomain()
		if !d0.Equal(t0d.Add(-time.Duration(pad))) || !d1.Equal(t1d.Add(time.Duration(pad))) {
			t.Errorf("time domain %v to %v", d0, d1)
		}
		// The y axis follows the linear rule, ticks and all.
		if wy, _, _ := want(t, c); p.y.Domain() != wy {
			t.Errorf("y domain %v, want %v", p.y.Domain(), wy)
		}
		stepRule(t, p0, p)
		inside(t, p, false)
	})
	t.Run("fixed time domain", func(t *testing.T) {
		x := minutes(3, 7)
		c := &Chart{X: Axis{TimeDomain: [2]time.Time{x[0], x[2]}}, Marks: []Mark{Dot{X: x, Y: []float64{1, 2, 3}, Size: sizes}}}
		p := newp(t, c)
		if p.padT != (xGap{}) {
			t.Errorf("time pad %v on a fixed time domain", p.padT)
		}
		if d0, d1 := p.timeDomain(); !d0.Equal(x[0]) || !d1.Equal(x[2]) {
			t.Errorf("fixed time domain drawn as %v to %v", d0, d1)
		}
		if wy, _, _ := want(t, c); p.y.Domain() != wy {
			t.Errorf("y domain %v, want %v", p.y.Domain(), wy)
		}
	})
}

// TestLinearTicksThin pins linearTicks's thinning of an extended axis on
// a plot length px long: k is the smallest that puts every k-th multiple
// room px apart, at most m − 1, and the ticks are the multiples of k·step
// when they are ⌈m/k⌉, or when 0 is one of the m multiples and they are
// at least two; otherwise every k-th from the lowest. The Python and Node
// ports test their thin_steps and thinSteps on the same table.
func TestLinearTicksThin(t *testing.T) {
	tests := []struct {
		lo, hi, step, length, room float64
		want                       []float64
	}{
		{20, 120, 20, 36, 12, []float64{40, 80, 120}},               // 7.2 px apart: every other one, as many as from 20
		{20, 120, 20, 100, 12, []float64{20, 40, 60, 80, 100, 120}}, // 20 px: all
		{-0.35, 0.95, 0.1, 50, 12, []float64{0, 0.4, 0.8}},          // 3.85 px: every 4th, one fewer than from −0.3, but 0 among them
		{25, 55, 10, 20, 12, []float64{30, 50}},                     // 6.7 px: the multiples of 20 leave one, no 0: from the lowest
		{0, 10, 5, 4, 12, []float64{0, 10}},                         // 2 px: at most every 2nd of three
		{-55.9, 34.2, 20, 50, 12, []float64{-40, 0}},                // 11.1 px: every 2nd, as many as from −40
		{-0.085169, 0.07259, 0.05, 30, 12, []float64{-0.05, 0.05}},  // the multiples of 0.1 leave only 0: from the lowest
		{-6.456905, 3.141578, 2, 30, 12, []float64{-4, 0}},          // −6, −2, 2 from the lowest would drop 0
		{-3, 5, 1, 24, 12, []float64{0, 4}},                         // every 4th: −3, 1, 5 from the lowest would drop 0
	}
	for _, tt := range tests {
		a := linearAxis{scale.Linear{Domain: [2]float64{tt.lo, tt.hi}, Range: [2]float64{tt.length, 0}}}
		got := linearTicks(a, 5, tt.step, tt.room)
		if !slices.EqualFunc(got, tt.want, func(a, b float64) bool { return math.Float64bits(a) == math.Float64bits(b) }) {
			t.Errorf("linearTicks(%v..%v, step %v, %v px) = %v, want %v", tt.lo, tt.hi, tt.step, tt.length, got, tt.want)
		}
		all := stepTicks(tt.lo, tt.hi, tt.step, 1)
		for _, g := range got {
			if !slices.ContainsFunc(all, func(v float64) bool { return math.Float64bits(v) == math.Float64bits(g) }) {
				t.Errorf("linearTicks(%v..%v): %v is not one of %v", tt.lo, tt.hi, g, all)
			}
		}
	}
}

// TestStepTicks pins stepTicks: on a domain, the multiples of the step
// scale.Ticks chooses for it are scale.Ticks's ticks, bit for bit (no
// float drift, no −0), and it writes none for a step or domain it cannot
// use.
func TestStepTicks(t *testing.T) {
	domains := [][2]float64{
		{0, 1},
		{0, 100},
		{-100, 100},
		{-55.9, 34.2},
		{1449.4, 1504.7},
		{0.3, 0.3501551854208742},
		{-0.2282087532793301, -0.16},
		{-0.8634987763140933, -0.7791672236859066},
		{-0.0194, -0.0186},
		{0.00118, 0.0012708593101936724},
		{-10350, -10195.564244614587},
		{123.456, 123.4567},
		{-3e-9, 7e-9},
		{1e15, 3.5e15},
		{-1e300, 1e300},
		{-0.3, 0.3},
		{-7, -7},
	}
	for _, d := range domains {
		for count := 1; count <= 12; count++ {
			for _, nice := range []bool{false, true} {
				lo, hi := d[0], d[1]
				if nice {
					n := scale.NewLinear(lo, hi, 0, 1).Nice(count).Domain
					lo, hi = n[0], n[1]
				}
				want := scale.Ticks(lo, hi, count)
				step := scale.TickStep(lo, hi, count)
				got := stepTicks(lo, hi, step, 1)
				if step == 0 {
					if got != nil {
						t.Errorf("[%v %v] count %d: step 0 gives %v", lo, hi, count, got)
					}
					continue
				}
				if !slices.EqualFunc(got, want, func(a, b float64) bool { return math.Float64bits(a) == math.Float64bits(b) }) {
					t.Errorf("[%v %v] count %d step %v: %v, want %v", lo, hi, count, step, got, want)
				}
			}
		}
	}
	for _, tt := range []struct{ lo, hi, step float64 }{
		{0, 1, 0},
		{0, 1, -1},
		{0, 1, nan},
		{0, 1, math.Inf(1)},
		{1, 0, 0.1},
		{nan, 1, 0.1},
		{0, math.Inf(1), 0.1},
		{0, 1e300, 1e-300},
		{0.31, 0.39, 0.1},
	} {
		if got := stepTicks(tt.lo, tt.hi, tt.step, 1); got != nil {
			t.Errorf("stepTicks(%v, %v, %v) = %v, want nil", tt.lo, tt.hi, tt.step, got)
		}
	}
	// A wider domain keeps every tick of a narrower one, bit for bit, and
	// gains the multiples of the step beyond them.
	n0, n1, count := 0.3, 0.34, 3
	step := scale.TickStep(n0, n1, count)
	got := stepTicks(0.2913, 0.3592, step, 1)
	want := []float64{0.3, 0.31, 0.32, 0.33, 0.34, 0.35}
	if !slices.Equal(got, want) {
		t.Errorf("wider domain: %v, want %v", got, want)
	}
	for _, w := range scale.Ticks(n0, n1, count) {
		if !slices.ContainsFunc(got, func(g float64) bool { return math.Float64bits(g) == math.Float64bits(w) }) {
			t.Errorf("wider domain %v lost tick %v", got, w)
		}
	}
	// every keeps the ticks whose index is a multiple of it, the same
	// float64s, zero among them when it is inside; with none left it
	// returns nil.
	for _, tt := range []struct {
		lo, hi, step float64
		every        int
		want         []float64
	}{
		{-0.35, 0.95, 0.1, 2, []float64{-0.2, 0, 0.2, 0.4, 0.6, 0.8}},
		{-0.35, 0.95, 0.1, 5, []float64{0, 0.5}},
		{20, 120, 20, 2, []float64{40, 80, 120}},
		{-55.9, 34.2, 20, 3, []float64{0}},
		{25, 55, 10, 2, []float64{40}},
		{25, 35, 10, 2, nil},
		{0, 1, 0.1, 0, nil},
	} {
		got := stepTicks(tt.lo, tt.hi, tt.step, tt.every)
		if !slices.Equal(got, tt.want) || got == nil != (tt.want == nil) {
			t.Errorf("stepTicks(%v, %v, %v, %d) = %v, want %v", tt.lo, tt.hi, tt.step, tt.every, got, tt.want)
		}
		all := stepTicks(tt.lo, tt.hi, tt.step, 1)
		for _, g := range got {
			if !slices.ContainsFunc(all, func(a float64) bool { return math.Float64bits(a) == math.Float64bits(g) }) {
				t.Errorf("stepTicks(%v, %v, %v, %d): %v is not one of every 1's %v", tt.lo, tt.hi, tt.step, tt.every, g, all)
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
