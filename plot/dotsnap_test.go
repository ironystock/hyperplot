package plot

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"testing"
	"time"
)

// TestSnapDots checks that a dot whose y is a RuleY's or the zero
// baseline's value is drawn centered in y on that line as drawn (on a
// half pixel, see crisp), that a dot at a RuleX's value is not moved in x
// (its x is where its key maps, spec/spec.md §4.2), and that other dots
// stay where their values map.
func TestSnapDots(t *testing.T) {
	t0 := time.Date(2026, 3, 3, 14, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return t0.Add(time.Duration(m) * time.Minute) }
	cats := Categories{"a", "b", "c"}
	tests := []struct {
		name string
		c    Chart
		// dots is the index of the Dot series in the plan; onY its points
		// that must sit on a horizontal line, the rest staying where they
		// map.
		dots  int
		onY   []int
		wantY func(p *plan) float64 // the line each moves onto
		// atRuleX holds the points at the value of the chart's first
		// RuleX, whose line is drawn beside them (else the case proves
		// nothing); they stay at their mapped x.
		atRuleX []int
	}{
		{
			// Puckdelta's goal markers: an Area with a rule at 0 and
			// dots at 0 (and one at 3, off every line).
			name: "Area, RuleY at 0", dots: 1, onY: []int{0, 2},
			c: Chart{Width: 300, Height: 137, Marks: []Mark{
				Area{Name: "flow", X: Floats{0, 10, 20, 30, 40}, Y: []float64{-1.3, 2.1, -0.4, 1.7, 3.2}},
				Dot{Name: "goals", X: Floats{7, 18, 33}, Y: []float64{0, 3, 0}},
				RuleY{Y: 0},
			}},
			wantY: func(p *plan) float64 { _, ys := p.visibleRules(); return ys[0] },
		},
		{
			name: "Bar, zero baseline", dots: 1, onY: []int{1},
			c: Chart{Width: 300, Height: 137, Marks: []Mark{
				Bar{Name: "net", X: cats, Y: []float64{3.3, -2.1, 1.7}},
				Dot{Name: "mark", X: cats, Y: []float64{2.2, 0, 1.1}},
			}},
			wantY: func(p *plan) float64 { return p.baselineY() },
		},
		{
			name: "Area, RuleY at 1.5", dots: 1, onY: []int{1},
			c: Chart{Width: 300, Height: 137, Marks: []Mark{
				Area{Name: "flow", X: Floats{0, 10, 20}, Y: []float64{1, 2.3, 3.7}},
				Dot{Name: "marks", X: Floats{3, 13, 17}, Y: []float64{1.4, 1.5, 1.6}},
				RuleY{Y: 1.5},
			}},
			wantY: func(p *plan) float64 { _, ys := p.visibleRules(); return ys[0] },
		},
		{
			name: "RuleX, linear x", dots: 0, atRuleX: []int{1},
			c: Chart{Width: 301, Height: 137, Marks: []Mark{
				Dot{Name: "shots", X: Floats{1.3, 7.7, 9.1}, Y: []float64{1, 2, 3}},
				RuleX{X: Floats{7.7}},
			}},
		},
		{
			name: "RuleX, time x", dots: 1, atRuleX: []int{2},
			c: Chart{Width: 301, Height: 137, Marks: []Mark{
				Line{Name: "rate", X: Times{at(0), at(7), at(13), at(29)}, Y: []float64{1, 3, 2, 4}},
				Dot{Name: "deploys", X: Times{at(3), at(11), at(17).In(time.FixedZone("x", 3600))}, Y: []float64{1, 2, 3}},
				RuleX{X: Times{at(17)}},
			}},
		},
		{
			name: "RuleX, categories", dots: 1, atRuleX: []int{1},
			c: Chart{Width: 301, Height: 137, Marks: []Mark{
				Bar{Name: "net", X: Categories{"a", "b", "c", "d", "e", "f", "g"}, Y: []float64{1, 2, 3, 4, 5, 6, 7}},
				Dot{Name: "mark", X: Categories{"a", "c"}, Y: []float64{2, 1}},
				RuleX{X: Categories{"c"}},
			}},
		},
		{
			// On a RuleX and a RuleY at once: only y moves.
			name: "RuleX and RuleY", dots: 0, onY: []int{1}, atRuleX: []int{1},
			c: Chart{Width: 301, Height: 137, Marks: []Mark{
				Dot{Name: "shots", X: Floats{1.3, 7.7, 9.1}, Y: []float64{1, 2.2, 3}},
				RuleX{X: Floats{7.7}},
				RuleY{Y: 2.2},
			}},
			wantY: func(p *plan) float64 { _, ys := p.visibleRules(); return ys[0] },
		},
		{
			name: "bubble on RuleY", dots: 0, onY: []int{1},
			c: Chart{Width: 300, Height: 137, Marks: []Mark{
				Dot{Name: "teams", X: Floats{1, 2, 3}, Y: []float64{1.1, 2.2, 3.3}, Size: []float64{1, 4, 9}},
				RuleY{Y: 2.2},
			}},
			wantY: func(p *plan) float64 { _, ys := p.visibleRules(); return ys[0] },
		},
		{
			// X.NoLine draws no baseline, so nothing moves onto it.
			name: "Bar, no baseline drawn", dots: 1,
			c: Chart{Width: 300, Height: 137, X: Axis{NoLine: true}, Marks: []Mark{
				Bar{Name: "net", X: cats, Y: []float64{3.3, -2.1, 1.7}},
				Dot{Name: "mark", X: cats, Y: []float64{2.2, 0, 1.1}},
			}},
		},
		{
			// Without bars, areas or a waterfall the baseline is the plot
			// bottom, which moves no dot, even one at the domain's end.
			name: "scatter, plot bottom", dots: 0,
			c: Chart{Width: 300, Height: 137, Marks: []Mark{
				Dot{Name: "pts", X: Floats{1, 2, 3}, Y: []float64{0, 1.3, 2.9}},
			}},
		},
		{
			name: "RuleY outside the Y domain", dots: 0,
			c: Chart{Width: 300, Height: 137, Y: Axis{Domain: [2]float64{0, 10}}, Marks: []Mark{
				Dot{Name: "pts", X: Floats{1, 2, 3}, Y: []float64{1.3, 11, 2.9}},
				RuleY{Y: 11},
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := tt.c
			p, err := newPlan(&c)
			if err != nil {
				t.Fatal(err)
			}
			s := p.series[tt.dots]
			if s.kind != kindDot {
				t.Fatalf("series %d is not a Dot", tt.dots)
			}
			ruleX := math.NaN() // the drawn x of the chart's first RuleX
			for _, it := range p.annItems {
				if it.a.kind == annRuleX {
					ruleX = it.x
					break
				}
			}
			moved := 0
			for i := range s.px {
				x0, y0 := p.xPixel(s, i), p.yPixel(s.hi[i])
				wy := y0
				if contains(tt.onY, i) {
					wy = tt.wantY(p)
				}
				if contains(tt.atRuleX, i) && (math.IsNaN(ruleX) || ruleX == x0) {
					t.Errorf("point %d at x %v: no RuleX drawn beside it (at %v), so the case proves nothing", i, x0, ruleX)
				}
				if wy != y0 {
					moved++
					if math.Abs(wy-y0) > 1 {
						t.Errorf("point %d moves from y %v to %v, over 1 px", i, y0, wy)
					}
				}
				if s.px[i] != x0 || s.pyHi[i] != wy {
					t.Errorf("point %d at (%v, %v), want (%v, %v)", i, s.px[i], s.pyHi[i], x0, wy)
				}
			}
			if moved != len(tt.onY) {
				t.Errorf("%d points moved, want %d (a test whose value already maps onto a half pixel proves nothing)", moved, len(tt.onY))
			}
			// The drawn circles and the hover points (mode xy) are the
			// snapped centers.
			out, err := c.Render()
			if err != nil {
				t.Fatal(err)
			}
			checkDrawnCenters(t, out, s)
			assertSpec(t, tt.name, out, nil)
			again, _ := c.Render()
			if !bytes.Equal(out, again) {
				t.Error("two renders differ")
			}
		})
	}
}

func contains(v []int, i int) bool {
	for _, x := range v {
		if x == i {
			return true
		}
	}
	return false
}

var circleRe = regexp.MustCompile(`<circle class="hp-dot[^"]*" cx="([^"]+)" cy="([^"]+)"`)

// checkDrawnCenters checks that the series' circles are drawn at its
// points' positions and, in mode xy, that the hover points are the same.
func checkDrawnCenters(t *testing.T, out []byte, s *series) {
	t.Helper()
	start := bytes.Index(out, []byte(`data-hp-series="`+s.name+`"`))
	if start < 0 {
		t.Fatalf("no series group %q", s.name)
	}
	g := out[start:]
	end := bytes.Index(g, []byte("</g>"))
	if end < 0 {
		t.Fatal("the series group is not closed")
	}
	g = g[:end]
	ms := circleRe.FindAllSubmatch(g, -1)
	var want [][2]float64
	for i := range s.px {
		if !math.IsNaN(s.pyHi[i]) {
			want = append(want, [2]float64{r2(s.px[i]), r2(s.pyHi[i])})
		}
	}
	if len(ms) != len(want) {
		t.Fatalf("%d circles, want %d", len(ms), len(want))
	}
	for i, m := range ms {
		cx, _ := strconv.ParseFloat(string(m[1]), 64)
		cy, _ := strconv.ParseFloat(string(m[2]), 64)
		if cx != want[i][0] || cy != want[i][1] {
			t.Errorf("circle %d at (%v, %v), want %v", i, cx, cy, want[i])
		}
	}
	_, meta, ok := bytes.Cut(out, []byte(`<metadata class="hp-tips">`))
	if ok {
		meta, _, ok = bytes.Cut(meta, []byte("</metadata>"))
	}
	if !ok {
		t.Fatal("no hover metadata")
	}
	var tips struct {
		Mode string       `json:"mode"`
		Pts  [][2]float64 `json:"pts"`
	}
	if err := json.Unmarshal(meta, &tips); err != nil {
		t.Fatal(err)
	}
	if tips.Mode != "xy" {
		return
	}
	for _, w := range want {
		found := false
		for _, pt := range tips.Pts {
			found = found || pt == w
		}
		if !found {
			t.Errorf("no hover point at the drawn center %v: %v", w, tips.Pts)
		}
	}
}

// TestSnapDotsLabels checks that a dot label is placed around its dot's
// snapped center, on the side it takes around the mapped point: here the
// first spot of the near ring, right of the dot on its line. A dot on a
// line at the bottom of the Y domain is moved half a pixel below the
// plot; its label still fits beside it (see dotLabelItem.fits).
func TestSnapDotsLabels(t *testing.T) {
	tests := []struct {
		name string
		c    Chart
		dots int // the Dot series' index in the plan
		i    int // the point with a label, which moves onto a line
	}{
		{
			name: "RuleY mid-plot", dots: 0, i: 1,
			c: Chart{Width: 300, Height: 137, Marks: []Mark{
				Dot{Name: "pts", X: Floats{1, 2, 3}, Y: []float64{1.1, 2.2, 3.3}, Labels: []string{"", "on the rule", ""}},
				RuleY{Y: 2.2},
			}},
		},
		{
			name: "Area, zero baseline at the plot bottom", dots: 1, i: 0,
			c: Chart{Width: 300, Height: 137, Marks: []Mark{
				Area{Name: "flow", X: Floats{0, 10}, Y: []float64{2, 5}},
				Dot{Name: "goal", X: Floats{4}, Y: []float64{0}, Labels: []string{"Goal"}},
			}},
		},
		{
			name: "Bar, zero baseline at the plot bottom", dots: 1, i: 0,
			c: Chart{Width: 300, Height: 137, Marks: []Mark{
				Bar{Name: "net", X: Categories{"a", "b", "c"}, Y: []float64{2, 5, 3}},
				Dot{Name: "mark", X: Categories{"b"}, Y: []float64{0}, Labels: []string{"Mark"}},
			}},
		},
		{
			name: "RuleY at the domain minimum", dots: 0, i: 1,
			c: Chart{Width: 300, Height: 137, Marks: []Mark{
				Dot{Name: "pts", X: Floats{1, 2, 3, 4}, Y: []float64{2, -2, 1.5, 0.3}, Labels: []string{"", "L2", "", ""}},
				RuleY{Y: -2},
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, labels := placed(t, &tt.c)
			s := p.series[tt.dots]
			if len(s.snapY) <= tt.i || s.snapY[tt.i] == 0 {
				t.Fatalf("the dot at (%v, %v) was not moved onto a line", s.px[tt.i], s.pyHi[tt.i])
			}
			if len(labels) != 1 {
				t.Fatalf("placed %d labels, want 1", len(labels))
			}
			l := labels[0]
			if want := s.px[tt.i] + s.dotRad + 3; l.x != want || l.y != s.pyHi[tt.i] || l.anchor != "start" || l.ring != nearRing {
				t.Errorf("label at (%v, %v) %s ring %d, want (%v, %v) start ring %d", l.x, l.y, l.anchor, l.ring, want, s.pyHi[tt.i], nearRing)
			}
		})
	}
}

// TestSnapDotsLinePoints checks that a Line's Points are not moved onto a
// rule: the line itself passes through the exact position.
func TestSnapDotsLinePoints(t *testing.T) {
	c := &Chart{Width: 300, Height: 137, Marks: []Mark{
		Line{Name: "rate", X: Floats{1, 2, 3}, Y: []float64{1.1, 2.2, 3.3}, Points: true},
		RuleY{Y: 2.2},
		RuleX{X: Floats{2}},
	}}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	s := p.series[0]
	if s.px[1] != p.xPixel(s, 1) || s.pyHi[1] != p.yPixel(2.2) {
		t.Errorf("the line's point moved to (%v, %v)", s.px[1], s.pyHi[1])
	}
}
