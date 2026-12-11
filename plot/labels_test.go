package plot

import (
	"html"
	"math"
	"regexp"
	"strconv"
	"testing"

	"github.com/ironystock/hyperplot/internal/textwidth"
)

// labelBox is a drawn text's box, read back from the markup.
type labelBox struct {
	text string
	b    box
}

// drawnLabels returns the boxes of the rule labels and the dot labels in
// out, as drawn: a rule label from fRule above its baseline to a fifth of
// fRule below it (descenders), a dot label fDot tall around its y (it is
// centered there by dy 0.32em).
func drawnLabels(t *testing.T, out []byte, fRule, fDot float64) (rules, dots []labelBox) {
	t.Helper()
	re := regexp.MustCompile(`<text[^>]* class="([^"]*)" x="([^"]+)" y="([^"]+)"[^>]*? text-anchor="([^"]+)"[^>]*>([^<]*)</text>`)
	num := func(s []byte) float64 {
		v, err := strconv.ParseFloat(string(s), 64)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, m := range re.FindAllSubmatch(out, -1) {
		class, x, y, anchor, text := string(m[1]), num(m[2]), num(m[3]), string(m[4]), html.UnescapeString(string(m[5]))
		var f float64
		var top, bottom float64
		rule := false
		switch {
		case regexp.MustCompile(`(^| )hp-rule-label( |$)`).MatchString(class):
			f, rule = fRule, true
			top, bottom = y-f, y+0.2*f
		case regexp.MustCompile(`(^| )hp-dot-label( |$)`).MatchString(class):
			f = fDot
			top, bottom = y-f/2, y+f/2
		default:
			continue
		}
		tw := textwidth.Width(text, f)
		x0 := x
		switch anchor {
		case "end":
			x0 = x - tw
		case "middle":
			x0 = x - tw/2
		}
		lb := labelBox{text, box{x0, top, x0 + tw, bottom}}
		if rule {
			rules = append(rules, lb)
		} else {
			dots = append(dots, lb)
		}
	}
	return rules, dots
}

// TestDotLabelsAvoidRuleLabels checks that a dot label keeps clear of the
// rule labels (RuleX, RuleY, SpanX and SpanY) as it does of dots: in each
// case the label's first choice, to the right of its dot and inside the
// plot, would cover a rule label, and the label is drawn elsewhere. The
// charts are Puckdelta's narrow twin (366 × 220 with its TypeSizes); the
// RuleX case is their goal "Trocheck P3 0:49" just before the third
// period's rule (synthetic data: the original chart was not kept).
func TestDotLabelsAvoidRuleLabels(t *testing.T) {
	narrow := func(marks ...Mark) *Chart {
		return &Chart{
			ID: "flow", Width: 366, Height: 220, Class: "pd-n",
			TypeSizes: TypeSizes{Tick: 12, AxisLabel: 11, RuleLabel: 12, DotLabel: 11},
			X:         Axis{Domain: [2]float64{0, 60}},
			Y:         Axis{Domain: [2]float64{0, 10}},
			Marks:     marks,
		}
	}
	goal := func(x, y float64, label string) Dot {
		return Dot{Name: "Goals", X: Floats{x}, Y: []float64{y}, Labels: []string{label}}
	}
	periods := RuleX{X: Floats{20, 40}, Labels: []string{"P2", "P3"}}
	tests := []struct {
		name string
		c    *Chart
	}{
		{"RuleX", narrow(periods, goal(38, 9, "Trocheck P3 0:49"))},
		{"RuleY", narrow(RuleY{Y: 5, Label: "League average"}, goal(54, 5.6, "Hart"))},
		{"SpanY", narrow(SpanY{From: 2, To: 5, Label: "Target"}, goal(53, 5.6, "Hart"))},
		{"SpanX", narrow(SpanX{From: Floats{40}, To: Floats{55}, Labels: []string{"Power play"}}, goal(38, 9, "Trocheck"))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := newPlan(tt.c)
			if err != nil {
				t.Fatal(err)
			}
			out := mustRender(t, tt.c)
			checkSVG(t, out)
			rules, dots := drawnLabels(t, out, p.fRule, p.fDot)
			if len(rules) == 0 {
				t.Fatal("no rule label drawn")
			}
			// The first choice, as placement would try it.
			s := p.series[len(p.series)-1]
			x, y, f := s.px[0], s.pyHi[0], p.fDot
			gap := s.dotR(0) + 3
			right := box{x + gap, y - f/2, x + gap + textwidth.Width(s.labels[0], f), y + f/2}
			if right.x0 < p.l || right.x1 > p.r || right.y0 < p.t-clipPad || right.y1 > p.b+clipPad {
				t.Fatalf("the label's first choice %v is outside the plot: the case tests nothing", right)
			}
			covers := false
			for _, r := range rules {
				covers = covers || right.overlaps(r.b)
			}
			if !covers {
				t.Fatalf("the label's first choice %v covers no rule label %v: the case tests nothing", right, rules)
			}
			if len(dots) != 1 {
				t.Fatalf("%d dot labels drawn, want 1", len(dots))
			}
			for _, r := range rules {
				if dots[0].b.overlaps(r.b) {
					t.Errorf("dot label %q %v covers rule label %q %v", dots[0].text, dots[0].b, r.text, r.b)
				}
			}
		})
	}
}

// TestDotLabelDiagonals checks the diagonal candidates: a label whose four
// sides are taken (by dots, or the plot's edge) goes below-right, then
// below-left, above-right and above-left, in that order, a gap of r + 3
// beside its dot and r + 2 + f/2 above or below it; with all eight taken
// it is dropped.
func TestDotLabelDiagonals(t *testing.T) {
	// The labeled dot at (50, 50) and dots 3 units away on its four sides.
	sides := []struct{ x, y float64 }{{50, 50}, {53, 50}, {47, 50}, {50, 53}, {50, 47}}
	// Dots 3 units away on each diagonal, in candidate order (y grows
	// upward, so below is y 47).
	diags := []struct{ x, y float64 }{{53, 47}, {47, 47}, {53, 53}, {47, 53}}
	tests := []struct {
		name    string
		blocked int     // how many diagonals hold a dot
		dx, dy  float64 // the label's offset, in gaps and vgaps
		anchor  string
	}{
		{"below-right", 0, 1, 1, "start"},
		{"below-left", 1, -1, 1, "end"},
		{"above-right", 2, 1, -1, "start"},
		{"above-left", 3, -1, -1, "end"},
		{"none free", 4, 0, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var xs Floats
			var ys []float64
			for _, d := range sides {
				xs, ys = append(xs, d.x), append(ys, d.y)
			}
			for _, d := range diags[:tt.blocked] {
				xs, ys = append(xs, d.x), append(ys, d.y)
			}
			// Corners fix the domains.
			xs, ys = append(xs, 0, 100), append(ys, 0, 100)
			labels := make([]string, len(xs))
			labels[0] = "middle"
			c := &Chart{Marks: []Mark{Dot{X: xs, Y: ys, Labels: labels}}}
			p, err := newPlan(c)
			if err != nil {
				t.Fatal(err)
			}
			got, _ := p.placeDotLabels()
			if tt.anchor == "" {
				if len(got) != 0 {
					t.Fatalf("placed %+v, want none: every candidate is taken", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("placed %d labels, want 1", len(got))
			}
			s := p.series[0]
			r := s.dotR(0)
			gap, vgap := r+3, r+2+p.fDot/2
			wx, wy := s.px[0]+tt.dx*gap, s.pyHi[0]+tt.dy*vgap
			if l := got[0]; math.Abs(l.x-wx) > 1e-9 || math.Abs(l.y-wy) > 1e-9 || l.anchor != tt.anchor {
				t.Errorf("label at (%v, %v) %s, want (%v, %v) %s", l.x, l.y, l.anchor, wx, wy, tt.anchor)
			}
			checkSVG(t, mustRender(t, c))
		})
	}
}
