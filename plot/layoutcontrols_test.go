package plot

import (
	"bytes"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/internal/svg"
)

var num = svg.Num

// This file tests Chart.TypeSizes, Chart.BarRadius, Chart.DirectLabels
// and SpanX.Height.

// sizeCharts returns charts that draw every kind of text TypeSizes sizes:
// a line chart with a legend, axis labels, direct labels, a RuleY label,
// RuleX, SpanX and SpanY labels; a labeled scatter (a Dot series turns
// direct labels off, so it needs a chart of its own); and a waterfall
// with value labels and a RuleY label. want lists the classes each must
// draw, so that a comparison of them is not vacuous.
func sizeCharts() []struct {
	name  string
	chart func() *Chart
	want  []string
} {
	x := minutes(13, 5)
	return []struct {
		name  string
		chart func() *Chart
		want  []string
	}{
		{"lines", func() *Chart {
			return &Chart{
				ID: "sizes-lines", Title: "Latency",
				X: Axis{Label: "Time"},
				Y: Axis{Label: "Latency (ms)", Unit: " ms"},
				Marks: []Mark{
					Line{Name: "p50", X: x, Y: []float64{42, 45, 41, 48, 52, 61, 58, 55, 50, 47, 49, 46, 44}},
					Line{Name: "p90", X: x, Y: []float64{71, 76, 70, 82, 88, 97, 93, 90, 84, 80, 83, 79, 77}},
					Line{Name: "p99", X: x, Y: []float64{98, 110, 104, 121, 133, 152, 140, 131, 122, 117, 119, 115, 112}},
					RuleY{Y: 140, Label: "SLO"},
					RuleX{X: Times{x[3], x[9]}, Labels: []string{"Deploy", "Rollback"}},
					SpanX{From: Times{x[5]}, To: Times{x[7]}, Labels: []string{"Freeze"}},
					SpanY{From: 20, To: 30, Label: "Target"},
				},
			}
		}, []string{"hp-tick", "hp-xlabel", "hp-ylabel", "hp-legend-label", "hp-direct", "hp-rule-label", "hp-xa"}},
		{"dots", func() *Chart {
			return &Chart{
				ID: "sizes-dots", Title: "Bundle size", Legend: LegendShow,
				X: Axis{Label: "Size (kB)"},
				Y: Axis{Label: "Load (s)"},
				Marks: []Mark{
					Dot{
						Name: "Frameworks", X: Floats{14, 45, 34, 130, 4, 95}, Y: []float64{0.9, 2.1, 1.6, 3.4, 0.7, 2.8},
						Labels: []string{"htmx", "React", "Vue", "Angular", "Preact", "Ember"},
					},
					RuleY{Y: 3, Label: "Budget"},
				},
			}
		}, []string{"hp-tick", "hp-xlabel", "hp-ylabel", "hp-legend-label", "hp-dot-label", "hp-rule-label"}},
		{"waterfall", func() *Chart {
			return &Chart{
				ID: "sizes-waterfall", Title: "Cash flow", Legend: LegendShow,
				Y: Axis{Label: "USD", Domain: [2]float64{0, 200}},
				Marks: []Mark{
					Waterfall{
						Name: "Cash", X: Categories{"Opening", "Sales", "Costs", "Closing"},
						Y: []float64{100, 30, -20, math.NaN()}, Totals: []bool{true, false, false, true},
					},
					RuleY{Y: 60, Label: "Floor"},
				},
			}
		}, []string{"hp-tick", "hp-ylabel", "hp-legend-label", "hp-rule-label"}},
	}
}

var fontSizeAttr = regexp.MustCompile(` font-size="[^"]*"`)

// TestTypeSizesGeometry checks that every measurement of a kind of text
// uses that kind's size: a chart with every TypeSizes role at 16 and
// FontSize 12 has the same geometry as the chart at FontSize 16 (every
// number and data-hp-* attribute; only the font-size attributes differ).
// The visible title, whose size derives from FontSize, is off.
func TestTypeSizesGeometry(t *testing.T) {
	sixteen := TypeSizes{Tick: 16, AxisLabel: 16, RuleLabel: 16, DotLabel: 16, DirectLabel: 16, Legend: 16}
	for _, tc := range sizeCharts() {
		t.Run(tc.name, func(t *testing.T) {
			roles := tc.chart()
			roles.FontSize, roles.TypeSizes = 12, sixteen
			base := tc.chart()
			base.FontSize = 16
			a, b := mustRender(t, roles), mustRender(t, base)
			pa := checkSVG(t, a)
			for _, cls := range tc.want {
				if pa.classes[cls] == 0 {
					t.Errorf("the chart draws no %s, so the comparison does not cover it", cls)
				}
			}
			if tc.name == "waterfall" && !strings.Contains(string(a), `class="hp-label" x=`) {
				t.Error("the waterfall draws no value labels")
			}
			// Deploy, Rollback (RuleX) and Freeze (SpanX), and SLO (RuleY)
			// and Target (SpanY).
			if n := bytes.Count(a, []byte(`hp-rule-label hp-xa`)); tc.name == "lines" && n != 3 {
				t.Errorf("the chart draws %d RuleX and SpanX labels, want 3", n)
			}
			if n := bytes.Count(a, []byte(`hp-rule-label"`)); tc.name == "lines" && n != 2 {
				t.Errorf("the chart draws %d RuleY and SpanY labels, want 2", n)
			}
			if n := bytes.Count(a, []byte(`font-size="16"`)); n < 3 {
				t.Errorf("the roles chart has %d font-size=\"16\" attributes, want several", n)
			}
			if !bytes.Contains(a, []byte(`font-size="12"`)) || bytes.Contains(b, []byte(`font-size="12"`)) {
				t.Error("the root font-size is not FontSize")
			}
			sa, sb := fontSizeAttr.ReplaceAll(a, nil), fontSizeAttr.ReplaceAll(b, nil)
			if !bytes.Equal(sa, sb) {
				t.Errorf("geometry differs:\nroles at 16:\n%s\nFontSize 16:\n%s", sa, sb)
			}
		})
	}
}

// TestTypeSizesNoCrossTalk checks that each role sizes only its own
// text: a role whose text a chart does not draw leaves its bytes as they
// were. (TestTypeSizesGeometry sets every role at once, so it could not
// tell a site that used another role's size.)
func TestTypeSizesNoCrossTalk(t *testing.T) {
	charts := sizeCharts()
	for _, tc := range []struct {
		chart int
		sizes TypeSizes
	}{
		{0, TypeSizes{DotLabel: 20}},    // lines: no dot or value labels
		{1, TypeSizes{DirectLabel: 20}}, // dots: no direct labels
		{2, TypeSizes{DirectLabel: 20}}, // waterfall: no direct labels
	} {
		def := mustRender(t, charts[tc.chart].chart())
		c := charts[tc.chart].chart()
		c.TypeSizes = tc.sizes
		if got := mustRender(t, c); !bytes.Equal(got, def) {
			t.Errorf("%s with %+v: output changed although the chart draws no such text:\n%s\nwant:\n%s",
				charts[tc.chart].name, tc.sizes, got, def)
		}
	}
}

// TestTypeSizesEqualToFontSize checks that roles set to FontSize render
// the same bytes as unset ones: no text carries a font-size of its own.
func TestTypeSizesEqualToFontSize(t *testing.T) {
	for _, tc := range sizeCharts() {
		t.Run(tc.name, func(t *testing.T) {
			def := mustRender(t, tc.chart())
			c := tc.chart()
			c.TypeSizes = TypeSizes{Tick: 12, AxisLabel: 12, RuleLabel: 12, DotLabel: 12, DirectLabel: 12, Legend: 12}
			if got := mustRender(t, c); !bytes.Equal(got, def) {
				t.Errorf("TypeSizes equal to FontSize changed the output:\n%s\nwant:\n%s", got, def)
			}
			if n := bytes.Count(def, []byte("font-size=")); n != 1 {
				t.Errorf("default output has %d font-size attributes, want 1 (the root's)", n)
			}
		})
	}
}

// TestTypeSizesAttributes checks where each role's font-size is written:
// once on a group that holds only that role's text (the y axis, the
// legend, the RuleY rules), on each text elsewhere, and never on a text
// whose role is at FontSize or on "No data".
func TestTypeSizesAttributes(t *testing.T) {
	c := sizeCharts()[0].chart()
	c.TypeSizes = TypeSizes{Tick: 16, AxisLabel: 15, RuleLabel: 14, DirectLabel: 13, Legend: 11}
	s := string(mustRender(t, c))
	for _, want := range []string{
		`<g class="hp-axis hp-axis-y" aria-hidden="true" font-size="16">`,
		`<g class="hp-legend" aria-hidden="true" font-size="11">`,
		`<g class="hp-rules" aria-hidden="true" font-size="14">`,
		`<g class="hp-axis hp-axis-x" aria-hidden="true">`,
		`<g class="hp-labels" aria-hidden="true">`,
		`<svg `, `font-size="12">`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("output lacks %s", want)
		}
	}
	// section returns the markup of the group that opens with open.
	section := func(open string) string {
		i := strings.Index(s, open)
		if i < 0 {
			t.Fatalf("output lacks %s", open)
		}
		depth, j := 0, i
		for {
			o, c := strings.Index(s[j+1:], "<g"), strings.Index(s[j+1:], "</g>")
			if o >= 0 && o < c {
				depth++
				j += 1 + o
				continue
			}
			j += 1 + c
			if depth == 0 {
				return s[i:j]
			}
			depth--
		}
	}
	texts := regexp.MustCompile(`<text [^>]*>`)
	sizeOf := regexp.MustCompile(` font-size="([^"]*)"`)
	check := func(where, sec, class, want string) {
		t.Helper()
		n := 0
		for _, tag := range texts.FindAllString(sec, -1) {
			if !strings.Contains(tag, class) {
				continue
			}
			n++
			got := ""
			if m := sizeOf.FindStringSubmatch(tag); m != nil {
				got = m[1]
			}
			if got != want {
				t.Errorf("%s: %s has font-size %q, want %q", where, tag, got, want)
			}
		}
		if n == 0 {
			t.Errorf("%s: no %s text", where, class)
		}
	}
	xAxis := section(`<g class="hp-axis hp-axis-x"`)
	check("x axis", xAxis, `class="hp-tick"`, "16")
	check("x axis", xAxis, "hp-xlabel", "15")
	check("y axis", section(`<g class="hp-axis hp-axis-y"`), `class="hp-tick"`, "") // inherited from the group
	check("legend", section(`<g class="hp-legend"`), "hp-legend-label", "")
	check("rules", section(`<g class="hp-rules"`), "hp-rule-label", "")
	labels := section(`<g class="hp-labels"`)
	check("labels", labels, "hp-direct", "13")
	check("labels", labels, "hp-rule-label hp-xa", "14")
	check("labels", labels, `hp-rule-label"`, "14") // SpanY
	check("root", s, "hp-ylabel", "15")

	empty := &Chart{ID: "e", TypeSizes: TypeSizes{Tick: 20, AxisLabel: 20, RuleLabel: 20, DotLabel: 20, DirectLabel: 20, Legend: 20}}
	out := string(mustRender(t, empty))
	if m := regexp.MustCompile(`<text class="hp-label hp-empty"[^>]*>`).FindString(out); m == "" || strings.Contains(m, "font-size") {
		t.Errorf("No data text %q: want it at FontSize, with no font-size of its own", m)
	}
}

// TestTypeSizesMakeRoom checks that larger role sizes take more room:
// larger ticks lower the plot's bottom and widen the left margin, a
// larger legend and axis label push the plot down.
func TestTypeSizesMakeRoom(t *testing.T) {
	plan := func(ts TypeSizes) *plan {
		c := sizeCharts()[0].chart()
		c.TypeSizes = ts
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	def := plan(TypeSizes{})
	tick := plan(TypeSizes{Tick: 20})
	if !(tick.b < def.b) || !(tick.l > def.l) || tick.xTickY-tick.b != 24 {
		t.Errorf("Tick 20: plot bottom %v (default %v), left %v (default %v), tick baseline %v below the plot",
			tick.b, def.b, tick.l, def.l, tick.xTickY-tick.b)
	}
	head := plan(TypeSizes{Legend: 20, AxisLabel: 20})
	if !(head.t > def.t) || !(head.b < def.b) {
		t.Errorf("Legend and AxisLabel 20: plot top %v (default %v), bottom %v (default %v)", head.t, def.t, head.b, def.b)
	}
	direct := plan(TypeSizes{DirectLabel: 20})
	if !(direct.r < def.r) || len(direct.direct) != 3 {
		t.Errorf("DirectLabel 20: plot right %v (default %v), %d labels", direct.r, def.r, len(direct.direct))
	}
	// Labels closer than their size plus 2 px are dropped, all of them.
	crowded := plan(TypeSizes{DirectLabel: 60})
	if len(crowded.direct) != 0 {
		t.Errorf("DirectLabel 60: %d direct labels, want none (they would collide)", len(crowded.direct))
	}
}

// TestBarRadius checks Chart.BarRadius: 0 is the default 4, a positive
// value sets the radius (clamped per bar to half its thickness and its
// length), and any negative value draws square corners with the same
// path commands.
func TestBarRadius(t *testing.T) {
	chart := func(r float64, stack bool) *Chart {
		q := Categories{"Q1", "Q2"}
		return &Chart{
			ID: "radius", BarRadius: r, Stack: stack, Y: Axis{Domain: [2]float64{0, 100}}, Width: 200, Height: 200,
			Marks: []Mark{
				Bar{Name: "a", X: q, Y: []float64{40, 1}},
				Bar{Name: "b", X: q, Y: []float64{30, 20}},
			},
		}
	}
	arcs := func(out []byte) []string {
		return regexp.MustCompile(`A[0-9.]+,[0-9.]+`).FindAllString(string(out), -1)
	}
	def := mustRender(t, chart(0, false))
	if got := mustRender(t, chart(defaultBarRadius, false)); !bytes.Equal(got, def) {
		t.Error("BarRadius 4 differs from the default")
	}
	for _, a := range arcs(def) {
		// Bar a's Q2 is 1 unit (under 2 px) long: its radius is clamped.
		if a != "A4,4" && !strings.HasPrefix(a, "A1.") && !strings.HasPrefix(a, "A0.") {
			t.Errorf("default arc %s", a)
		}
	}
	for _, r := range []float64{SquareCorners, -0.5, -100} {
		out := mustRender(t, chart(r, false))
		as := arcs(out)
		if len(as) != 8 {
			t.Fatalf("BarRadius %v: %d arcs, want 8 (square bars keep their arc commands)", r, len(as))
		}
		for _, a := range as {
			if a != "A0,0" {
				t.Errorf("BarRadius %v: arc %s, want A0,0", r, a)
			}
		}
	}
	six := arcs(mustRender(t, chart(6, false)))
	if six[0] != "A6,6" {
		t.Errorf("BarRadius 6: first arc %s, want A6,6", six[0])
	}
	// 96 is clamped to half of each bar's thickness, or its length.
	p, err := newPlan(chart(96, false))
	if err != nil {
		t.Fatal(err)
	}
	_, thick := p.barGeometry(0, 2)
	for _, a := range arcs(mustRender(t, chart(96, false))) {
		rx, err := strconv.ParseFloat(a[1:strings.Index(a, ",")], 64)
		if err != nil {
			t.Fatal(err)
		}
		if rx > thick/2+1e-9 {
			t.Errorf("BarRadius 96: arc %s exceeds half the bar's thickness %v", a, thick)
		}
	}
	// Inner stacked segments stay square whatever the radius.
	stacked := string(mustRender(t, chart(10, true)))
	if n := strings.Count(stacked, "A10,10"); n != 2*2 {
		t.Errorf("stacked with BarRadius 10: %d rounded arcs, want 4 (the top segment of each stack)", n)
	}
	if n := strings.Count(stacked, "A0,0"); n != 2*2 {
		t.Errorf("stacked with BarRadius 10: %d square arcs, want 4 (the inner segments)", n)
	}
}

// TestDirectLabelsHide checks DirectLabelsHide: no hp-direct text, a
// narrower right margin, and end dots and the legend still drawn.
func TestDirectLabelsHide(t *testing.T) {
	c := sizeCharts()[0].chart()
	auto := mustRender(t, c)
	pa, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	c.DirectLabels = DirectLabelsHide
	hide := mustRender(t, c)
	ph, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(auto, []byte("hp-direct")) {
		t.Fatal("the auto chart draws no direct labels")
	}
	if bytes.Contains(hide, []byte("hp-direct")) || len(ph.direct) != 0 {
		t.Error("DirectLabelsHide drew direct labels")
	}
	if !(ph.r > pa.r) {
		t.Errorf("plot right %v with DirectLabelsHide, %v without: want the margin narrower", ph.r, pa.r)
	}
	ca, ch := checkSVG(t, auto), checkSVG(t, hide)
	if ch.classes["hp-end"] != 3 || ca.classes["hp-end"] != 3 {
		t.Errorf("end dots: %d hidden, %d auto, want 3", ch.classes["hp-end"], ca.classes["hp-end"])
	}
	if ch.classes["hp-legend-item"] != 3 {
		t.Errorf("DirectLabelsHide: %d legend items, want 3", ch.classes["hp-legend-item"])
	}
	// The right margin falls back to the no-label value: the same as a
	// chart whose labels collide.
	one := &Chart{ID: "one", Marks: []Mark{Line{Name: "a", X: Floats{0, 100}, Y: []float64{1, 2}}}}
	p1, _ := newPlan(one)
	one.DirectLabels = DirectLabelsHide
	p2, _ := newPlan(one)
	if p1.r != p2.r || !bytes.Equal(mustRender(t, one), mustRender(t, &Chart{ID: "one", Marks: one.Marks})) {
		t.Error("DirectLabelsHide changed a chart that draws no direct labels")
	}
}

// TestSpanXHeight checks SpanX.Height: a band up from the plot's floor,
// the full height at 0 and when above the plot, and labels on the top
// row whatever the height.
func TestSpanXHeight(t *testing.T) {
	chart := func(h float64) *Chart {
		return &Chart{
			ID: "span", X: Axis{Domain: [2]float64{0, 60}},
			Marks: []Mark{
				Line{Name: "Shots", X: Floats{0, 30, 60}, Y: []float64{0, 5, 10}},
				SpanX{From: Floats{10}, To: Floats{20}, Labels: []string{"PP"}, Height: h},
			},
		}
	}
	p, err := newPlan(chart(10))
	if err != nil {
		t.Fatal(err)
	}
	it := p.annItems[0]
	want := "M" + num(it.x) + "," + num(p.b-10) + "H" + num(it.x1) + "V" + num(p.b) + "H" + num(it.x) + "Z"
	if it.d != want {
		t.Errorf("Height 10: d %q, want %q", it.d, want)
	}
	if it.ly != p.t+p.fRule || it.text != "PP" {
		t.Errorf("Height 10: label %q at y %v, want PP on the top row (%v)", it.text, it.ly, p.t+p.fRule)
	}
	full := mustRender(t, chart(0))
	for _, h := range []float64{1e6, math.MaxFloat64} {
		if got := mustRender(t, chart(h)); !bytes.Equal(got, full) {
			t.Errorf("Height %v differs from the full-height span", h)
		}
	}
	pf, _ := newPlan(chart(0))
	if d := pf.annItems[0].d; !strings.HasPrefix(d, "M"+num(pf.annItems[0].x)+","+num(pf.t)+"H") {
		t.Errorf("Height 0: d %q does not start at the plot top %v", d, pf.t)
	}
	if strings.Count(it.d, "M") != 1 || strings.Count(it.d, "H") != 2 || strings.Count(it.d, "V") != 1 {
		t.Errorf("Height 10: d %q changed the path's command structure", it.d)
	}
	// The id key holds no geometry: the span keeps its id.
	ids := func(c *Chart) string {
		return regexp.MustCompile(`id="span-a-[0-9a-f]+"`).FindString(string(mustRender(t, c)))
	}
	if ids(chart(10)) != ids(chart(0)) {
		t.Error("Height changed the span's id")
	}
	// SpanX on categories and times take a Height too.
	tc := &Chart{
		ID: "span-t",
		Marks: []Mark{
			Line{X: minutes(3, 10), Y: []float64{1, 2, 3}},
			SpanX{From: Times{t0}, To: Times{t0.Add(10 * time.Minute)}, Height: 5},
		},
	}
	pt, err := newPlan(tc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pt.annItems[0].d, ","+num(pt.b-5)+"H") {
		t.Errorf("time SpanX with Height 5: d %q", pt.annItems[0].d)
	}
}

// TestLayoutControlsNoMutation checks that the new options leave the
// Chart as it was.
func TestLayoutControlsNoMutation(t *testing.T) {
	c := sizeCharts()[0].chart()
	c.TypeSizes = TypeSizes{Tick: 16}
	c.BarRadius = SquareCorners
	c.DirectLabels = DirectLabelsHide
	c.Marks = append(c.Marks, SpanX{From: Times{t0}, To: Times{t0.Add(time.Minute)}, Height: 10})
	before := *c
	mustRender(t, c)
	if c.TypeSizes != before.TypeSizes || c.BarRadius != before.BarRadius || c.DirectLabels != before.DirectLabels {
		t.Error("Render changed the chart's options")
	}
}
