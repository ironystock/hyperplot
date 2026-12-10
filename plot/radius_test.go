package plot

import (
	"bytes"
	"math"
	"regexp"
	"strconv"
	"testing"

	"github.com/ironystock/hyperplot/internal/textwidth"
)

// TestDotRadiusValidation checks Dot.Radius, Line.PointRadius,
// Line.EndRadius and Area.EndRadius: 0 is the default, [0.5, 100] is
// accepted, and anything else (NaN and ±Inf included) is an error naming
// the mark and the field, also where the field has no effect (a bubble,
// EndRadius on a line with Points, PointRadius on one without).
func TestDotRadiusValidation(t *testing.T) {
	x, y := Floats{1, 2}, []float64{1, 2}
	tests := []struct {
		name string
		m    Mark
		want string // "" for no error
	}{
		{"dot 0", Dot{Name: "a", X: x, Y: y}, ""},
		{"dot 0.5", Dot{Name: "a", X: x, Y: y, Radius: 0.5}, ""},
		{"dot 6.5", Dot{Name: "a", X: x, Y: y, Radius: 6.5}, ""},
		{"dot 100", Dot{Name: "a", X: x, Y: y, Radius: 100}, ""},
		{"dot 0.49", Dot{Name: "a", X: x, Y: y, Radius: 0.49}, `hyperplot: mark 0 (Dot "a"): Radius 0.49 is out of range (0.5 to 100)`},
		{"dot 100.5", Dot{Name: "a", X: x, Y: y, Radius: 100.5}, `hyperplot: mark 0 (Dot "a"): Radius 100.5 is out of range (0.5 to 100)`},
		{"dot negative", &Dot{X: x, Y: y, Radius: -4}, `hyperplot: mark 0 (Dot): Radius -4 is out of range (0.5 to 100)`},
		{"dot NaN", Dot{Name: "a", X: x, Y: y, Radius: math.NaN()}, `hyperplot: mark 0 (Dot "a"): Radius NaN is out of range (0.5 to 100)`},
		{"dot +Inf", Dot{Name: "a", X: x, Y: y, Radius: math.Inf(1)}, `hyperplot: mark 0 (Dot "a"): Radius +Inf is out of range (0.5 to 100)`},
		{"bubble ignores but checks", Dot{Name: "b", X: x, Y: y, Size: []float64{1, 2}, Radius: 200}, `hyperplot: mark 0 (Dot "b"): Radius 200 is out of range (0.5 to 100)`},
		{"bubble with radius", Dot{Name: "b", X: x, Y: y, Size: []float64{1, 2}, Radius: 9}, ""},
		{"line 4.5", Line{Name: "l", X: x, Y: y, EndRadius: 4.5}, ""},
		{"line -Inf", Line{Name: "l", X: x, Y: y, EndRadius: math.Inf(-1)}, `hyperplot: mark 0 (Line "l"): EndRadius -Inf is out of range (0.5 to 100)`},
		{"line points checks", &Line{Name: "l", X: x, Y: y, Points: true, EndRadius: 101}, `hyperplot: mark 0 (Line "l"): EndRadius 101 is out of range (0.5 to 100)`},
		{"line points 6.5", Line{Name: "l", X: x, Y: y, Points: true, PointRadius: 6.5}, ""},
		{"line points 0.5", Line{Name: "l", X: x, Y: y, Points: true, PointRadius: 0.5}, ""},
		{"line points 0.4", Line{Name: "l", X: x, Y: y, Points: true, PointRadius: 0.4}, `hyperplot: mark 0 (Line "l"): PointRadius 0.4 is out of range (0.5 to 100)`},
		{"line points NaN", Line{Name: "l", X: x, Y: y, Points: true, PointRadius: math.NaN()}, `hyperplot: mark 0 (Line "l"): PointRadius NaN is out of range (0.5 to 100)`},
		{"line no points checks", &Line{X: x, Y: y, PointRadius: -1}, `hyperplot: mark 0 (Line): PointRadius -1 is out of range (0.5 to 100)`},
		{"area 9", Area{Name: "r", X: x, Y: y, EndRadius: 9}, ""},
		{"area 0.25", Area{Name: "r", X: x, Y: y, EndRadius: 0.25}, `hyperplot: mark 0 (Area "r"): EndRadius 0.25 is out of range (0.5 to 100)`},
		{"empty dot", Dot{Radius: 1000}, `hyperplot: mark 0 (Dot): Radius 1000 is out of range (0.5 to 100)`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := (&Chart{Marks: []Mark{tt.m}}).Render()
			switch {
			case tt.want == "" && err != nil:
				t.Fatalf("Render: %v", err)
			case tt.want != "" && (err == nil || err.Error() != tt.want):
				t.Fatalf("error %v, want %q", err, tt.want)
			}
		})
	}
	// The mark is named by its index among all marks.
	_, err := (&Chart{Marks: []Mark{RuleY{}, Line{X: x, Y: y}, Dot{Name: "g", X: x, Y: y, Radius: 0.1}}}).Render()
	if want := `hyperplot: mark 2 (Dot "g"): Radius 0.1 is out of range (0.5 to 100)`; err == nil || err.Error() != want {
		t.Errorf("error %v, want %q", err, want)
	}
}

// TestDotRadiusDefault checks that a radius of 4 set explicitly draws
// exactly what the default (0) draws, for dots with labels, end dots with
// direct labels and points, so the default output is byte for byte what it
// was.
func TestDotRadiusDefault(t *testing.T) {
	for _, tc := range goldenCases {
		zero := tc.chart()
		four := tc.chart()
		marks := make([]Mark, len(four.Marks))
		for i, m := range four.Marks {
			switch m := m.(type) {
			case Dot:
				if m.Radius == 0 {
					m.Radius = 4
				}
				marks[i] = m
			case Line:
				if m.EndRadius == 0 {
					m.EndRadius = 4
				}
				if m.PointRadius == 0 {
					m.PointRadius = 4
				}
				marks[i] = m
			case Area:
				if m.EndRadius == 0 {
					m.EndRadius = 4
				}
				marks[i] = m
			default:
				marks[i] = m
			}
		}
		four.Marks = marks
		a, err := zero.Render()
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		b, err := four.Render()
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("%s: radius 4 draws differently from the default", tc.name)
		}
	}
}

// TestDotRadiusClip checks the clip rect's overhang, max(6, min(R + 2,
// 12)) over the plain dots: an r 9 dot on the domain's edge, ring
// included, lies inside the clip rect, a dot past r 10 is cut at 12, a
// Line's Points dots count as plain dots, and end dots, bubbles, small
// dots and a PointRadius without Points leave the overhang at 6.
func TestDotRadiusClip(t *testing.T) {
	x, y := Floats{0, 10}, []float64{0, 10}
	edge := func(m ...Mark) *Chart {
		return &Chart{
			X: Axis{Domain: [2]float64{0, 10}}, Y: Axis{Domain: [2]float64{0, 10}},
			Marks: m,
		}
	}
	tests := []struct {
		name string
		c    *Chart
		clip float64
	}{
		{"default", edge(Dot{X: x, Y: y}), 6},
		{"small", edge(Dot{X: x, Y: y, Radius: 3}), 6},
		{"r 4.5", edge(Dot{X: x, Y: y, Radius: 4.5}), 6.5},
		{"r 9", edge(Dot{X: x, Y: y, Radius: 9}), 11},
		{"largest wins", edge(Dot{X: x, Y: y, Radius: 9}, Dot{X: x, Y: y, Radius: 6.5}), 11},
		{"r 10", edge(Dot{X: x, Y: y, Radius: 10}), 12},
		// Past r 10 the overhang is capped, and the dot is cut at the edge.
		{"r 30 capped", edge(Dot{X: x, Y: y, Radius: 30}), 12},
		{"r 100 capped", edge(Dot{X: x, Y: y, Radius: 100}, Dot{X: x, Y: y, Radius: 9}), 12},
		{"end dot", edge(Line{X: x, Y: y, EndRadius: 9}, Area{X: x, Y: y, EndRadius: 20}), 6},
		{"line points r 9", edge(Line{X: x, Y: y, Points: true, PointRadius: 9}), 11},
		{"line points beside dots", edge(Line{X: x, Y: y, Points: true, PointRadius: 7}, Dot{X: x, Y: y, Radius: 5}), 9},
		{"line points r 30 capped", edge(Line{X: x, Y: y, Points: true, PointRadius: 30}), 12},
		{"point radius without points", edge(Line{X: x, Y: y, PointRadius: 9}), 6},
		{"bubble", edge(Dot{X: x, Y: y, Radius: 9, Size: []float64{1, 2}}), 6},
		// The clip follows the marks, not the data: no points, same clip.
		{"no data", edge(Dot{Radius: 9}), 11},
	}
	rectRE := regexp.MustCompile(`<clipPath id="[^"]+"><rect x="([^"]+)" y="([^"]+)" width="([^"]+)" height="([^"]+)"/>`)
	dotRE := regexp.MustCompile(`<circle class="hp-dot" cx="([^"]+)" cy="([^"]+)" r="([^"]+)"`)
	num := func(s string) float64 {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := newPlan(tt.c)
			if err != nil {
				t.Fatal(err)
			}
			if p.clip != tt.clip {
				t.Errorf("clip overhang %v, want %v", p.clip, tt.clip)
			}
			out, err := tt.c.Render()
			if err != nil {
				t.Fatal(err)
			}
			m := rectRE.FindSubmatch(out)
			if m == nil {
				t.Fatal("no clip rect")
			}
			rx, ry, rw, rh := num(string(m[1])), num(string(m[2])), num(string(m[3])), num(string(m[4]))
			if want := p.l - tt.clip; math.Abs(rx-want) > 0.01 {
				t.Errorf("clip x %v, want %v", rx, want)
			}
			// Every plain dot up to r 10, its 2 px ring and up to a 4 px
			// one, is inside; larger ones are cut by the capped overhang.
			for _, d := range dotRE.FindAllSubmatch(out, -1) {
				cx, cy, r := num(string(d[1])), num(string(d[2])), num(string(d[3]))
				if r > maxClip-ringReach {
					continue
				}
				reach := r + ringReach
				if cx-reach < rx-0.01 || cx+reach > rx+rw+0.01 || cy-reach < ry-0.01 || cy+reach > ry+rh+0.01 {
					t.Errorf("dot r %v at (%v, %v) reaches past the clip rect %v %v %v %v", r, cx, cy, rx, ry, rw, rh)
				}
			}
		})
	}
}

// TestDotRadiusLabels checks that labels follow the radius: a dot label
// sits r + 3 from its dot, a direct label EndRadius + 4 from its line's
// last point, or PointRadius + 4 from it for a line with Points.
func TestDotRadiusLabels(t *testing.T) {
	for _, r := range []float64{3, 4, 6.5, 9} {
		c := &Chart{Marks: []Mark{Dot{X: Floats{0, 10}, Y: []float64{0, 10}, Labels: []string{"lo", ""}, Radius: r}}}
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		labels, _ := p.placeDotLabels()
		if len(labels) != 1 {
			t.Fatalf("r %v: %d labels, want 1", r, len(labels))
		}
		if got, want := labels[0].x-p.series[0].px[0], r+3; math.Abs(got-want) > 1e-9 || labels[0].anchor != "start" {
			t.Errorf("r %v: label %v px right (%s), want %v (start)", r, got, labels[0].anchor, want)
		}
	}
	direct := func(end float64, points bool, pointR float64) (gap, right float64) {
		c := &Chart{Marks: []Mark{
			Line{Name: "a much longer name", X: Floats{0, 10}, Y: []float64{0, 10}, EndRadius: end, Points: points, PointRadius: pointR},
			Line{Name: "b", X: Floats{0, 10}, Y: []float64{10, 0}},
		}}
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.direct) != 2 {
			t.Fatalf("EndRadius %v: %d direct labels, want 2", end, len(p.direct))
		}
		return p.series[0].directGap(), p.cr - p.r
	}
	_, right4 := direct(0, false, 0)
	for _, tt := range []struct {
		end    float64
		points bool
		pointR float64
		gap    float64
	}{
		{0, false, 0, 8},
		{4, false, 0, 8},
		{4.5, false, 0, 8.5},
		{9, false, 0, 13},
		{3, false, 0, 7},
		// With Points the last point is a point dot: EndRadius has no
		// effect, PointRadius moves the label.
		{9, true, 0, 8},
		{9, true, 4, 8},
		{0, true, 6.5, 10.5},
		{9, true, 3, 7},
		// Without Points PointRadius has no effect.
		{0, false, 9, 8},
	} {
		gap, right := direct(tt.end, tt.points, tt.pointR)
		if gap != tt.gap {
			t.Errorf("EndRadius %v (Points %v, PointRadius %v): direct label %v px right, want %v", tt.end, tt.points, tt.pointR, gap, tt.gap)
		}
		// The first label is the wider, so its gap widens the right margin.
		if want := right4 + (tt.gap - 8); math.Abs(right-want) > 1e-9 {
			t.Errorf("EndRadius %v (Points %v, PointRadius %v): right margin %v, want %v", tt.end, tt.points, tt.pointR, right, want)
		}
	}
}

// TestDotRadiusDirectFit checks that a direct label beside a large end dot
// still ends inside the chart, where the right margin's cap (a third of
// the chart) applies: its text is truncated by as much more as the end
// dot is larger than r 4, or, with no room even for "…", no direct
// labels are drawn. (At r 4 a chart narrower than about 130 px already
// lets a label pass the edge, since a label is never truncated below
// 40 px; that is not checked here.)
func TestDotRadiusDirectFit(t *testing.T) {
	for _, tt := range []struct {
		width, end float64
		none       bool // no direct labels
	}{
		{120, 16, false},
		{120, 30, true},
		{320, 9, false},
		{320, 30, false},
		{320, 100, true},
		{640, 30, false},
		{640, 100, false},
	} {
		c := &Chart{Width: tt.width, Height: 120, Marks: []Mark{
			Line{Name: "Revenue from subscriptions worldwide", X: Floats{0, 10}, Y: []float64{0, 10}, EndRadius: tt.end},
			Line{Name: "b", X: Floats{0, 10}, Y: []float64{10, 0}},
		}}
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(p.direct) == 0; got != tt.none {
			t.Errorf("width %v, EndRadius %v: %d direct labels, want none: %v", tt.width, tt.end, len(p.direct), tt.none)
		}
		for _, d := range p.direct {
			end := d.s.px[d.i] + d.s.directGap() + textwidth.Width(d.text, p.fDirect)
			if end > p.cr+1e-9 {
				t.Errorf("width %v, EndRadius %v: %q ends at %v, past the chart's edge %v", tt.width, tt.end, d.text, end, p.cr)
			}
		}
		if _, err := c.Render(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestDotRadiusMarkup checks what a radius changes in the markup: the r
// of plain dots, end dots and a Line's Points dots (PointRadius), while
// EndRadius on a line with Points, PointRadius on one without, bubbles
// and legend keys change nothing.
func TestDotRadiusMarkup(t *testing.T) {
	c := &Chart{
		Legend: LegendShow,
		Marks: []Mark{
			Line{Name: "l", X: Floats{0, 5, 10}, Y: []float64{1, 2, 3}, EndRadius: 7.25, PointRadius: 6},
			Line{Name: "p", X: Floats{0, 5, 10}, Y: []float64{3, 2, 1}, Points: true, EndRadius: 9},
			Dot{Name: "d", X: Floats{1, 2}, Y: []float64{2, 2}, Radius: 2.5},
			Line{Name: "q", X: Floats{0, 5, 10}, Y: []float64{2, 3, 2}, Points: true, PointRadius: 5.5, EndRadius: 9},
		},
	}
	out, err := c.Render()
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, tt := range []struct {
		re   string
		want int
	}{
		{`<circle class="hp-end hp-s1" cx="[^"]+" cy="[^"]+" r="7.25"`, 1},
		{`<circle class="hp-end hp-s2"`, 0},
		{`<circle class="hp-end hp-s4"`, 0},
		{`<circle class="hp-dot" cx="[^"]+" cy="[^"]+" r="4"`, 3},
		{`<circle class="hp-dot" cx="[^"]+" cy="[^"]+" r="2.5"`, 2},
		{`<circle class="hp-dot" cx="[^"]+" cy="[^"]+" r="5.5"`, 3},
		{`<circle class="hp-key[^"]*" cx="[^"]+" cy="[^"]+" r="4"`, 1},
		{`r="9"`, 0},
		{`r="6"`, 0},
	} {
		if n := len(regexp.MustCompile(tt.re).FindAllString(s, -1)); n != tt.want {
			t.Errorf("%s: %d matches, want %d", tt.re, n, tt.want)
		}
	}
}

// TestDotRadiusKeepsID checks that the radii are styling: a chart without
// an ID keeps its default id whatever Radius, PointRadius or EndRadius it
// sets.
func TestDotRadiusKeepsID(t *testing.T) {
	chart := func(r float64) *Chart {
		return &Chart{Title: "Flow", Marks: []Mark{
			Line{Name: "Shots", X: Floats{0, 5, 10}, Y: []float64{1, 2, 3}, Points: true, PointRadius: r},
			Line{Name: "Goals", X: Floats{0, 5, 10}, Y: []float64{0, 1, 1}, EndRadius: r},
			Dot{Name: "Saves", X: Floats{1, 2}, Y: []float64{2, 2}, Radius: r},
		}}
	}
	idRE := regexp.MustCompile(`^<svg [^>]*\bid="([^"]+)"`)
	want := idRE.FindSubmatch(mustRender(t, chart(0)))
	if want == nil {
		t.Fatal("no id on the svg")
	}
	for _, r := range []float64{3, 6.5, 9} {
		if got := idRE.FindSubmatch(mustRender(t, chart(r))); len(got) < 2 || !bytes.Equal(got[1], want[1]) {
			t.Errorf("radius %v: id %q, want %q", r, got, want[1])
		}
	}
}
