package plot

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"

	"github.com/ironystock/hyperplot/internal/textwidth"
)

// Puckdelta's type sizes: its 640 px render and its 366 px narrow twin.
var (
	pdWide   = TypeSizes{Tick: 16, AxisLabel: 15, RuleLabel: 16, DotLabel: 16, DirectLabel: 16, Legend: 16}
	pdNarrow = TypeSizes{Tick: 12, AxisLabel: 11, RuleLabel: 12, DotLabel: 11, DirectLabel: 12, Legend: 16}
)

// pdMin is Puckdelta's minimal repro of its flow chart (game 2026020447,
// WPG at UTA): two step lines of shot attempts, goals as labeled dots of
// radius goalR, and the period rules, with the lines' end dots of radius
// endR.
func pdMin(w, h float64, ts TypeSizes, goalR, endR float64) *Chart {
	return &Chart{
		ID: "repro", Width: w, Height: h, TypeSizes: ts, Legend: LegendHide,
		X: Axis{Label: "Game minutes", Domain: [2]float64{0, 65}, Ticks: 3, Format: func(v float64) string { return strconv.FormatFloat(math.Round(v*10)/10, 'g', -1, 64) }},
		Y: Axis{Label: "Shot attempts", Zero: true, Format: func(v float64) string { return strconv.Itoa(int(math.Round(v))) }},
		Marks: []Mark{
			Line{Name: "UTA attempts", X: Floats{0, 65}, Y: []float64{0, 74}, Curve: CurveStep, Slot: 1, EndRadius: endR},
			Line{Name: "WPG attempts", X: Floats{0, 65}, Y: []float64{0, 56}, Curve: CurveStep, Slot: 2, EndRadius: endR},
			Dot{
				Name: "UTA goals", X: Floats{9.8167, 18.9167, 35.4833, 36.95, 59.1833}, Y: []float64{14, 21, 42, 44, 69}, Slot: 3, Radius: goalR,
				Labels: []string{"Keller P1 10:11", "Trocheck P1 1:05", "Lee P2 4:31", "Keller P2 3:03", "Trocheck P3 0:49"},
			},
			Dot{
				Name: "WPG goals", X: Floats{4.0833, 23.8667, 24.2667, 44.6167, 46.3667}, Y: []float64{6, 22, 23, 44, 46}, Slot: 4, Radius: goalR,
				Labels: []string{"Lowry P1 15:55", "Lowry P2 16:08", "Barron P2 15:44", "Samberg P3 15:23", "Iafallo P3 13:38"},
			},
			RuleX{X: Floats{20, 40, 60}, Labels: []string{"P2", "P3", "OT"}},
		},
	}
}

// pdEndDot is Puckdelta's request #6 (plays 217 to 241 of the same game,
// wide): pdMin with X 0 to 60, cut at minute 38, after Keller's goal at
// 36.95. The WPG line ends there at 37 attempts, so its end dot (r 4.5)
// sits under the spot below-right of Keller's dot, the first free one of
// the near ring when end dots are no obstacles. (At 36.95 itself the end
// dot would end about 5 px short of that label: on Puckdelta's live chart
// the game had moved on past the goal.)
func pdEndDot() *Chart {
	c := pdMin(640, 280, pdWide, 6.5, 4.5)
	c.X.Domain = [2]float64{0, 60}
	c.Marks[0] = Line{Name: "UTA attempts", X: Floats{0, 38}, Y: []float64{0, 45}, Curve: CurveStep, Slot: 1, EndRadius: 4.5}
	c.Marks[1] = Line{Name: "WPG attempts", X: Floats{0, 38}, Y: []float64{0, 37}, Curve: CurveStep, Slot: 2, EndRadius: 4.5}
	uta, wpg := c.Marks[2].(Dot), c.Marks[3].(Dot)
	uta.X, uta.Y, uta.Labels = uta.X.(Floats)[:4], uta.Y[:4], uta.Labels[:4]
	wpg.X, wpg.Y, wpg.Labels = wpg.X.(Floats)[:3], wpg.Y[:3], wpg.Labels[:3]
	c.Marks[2], c.Marks[3] = uta, wpg
	return c
}

// pdFlow is Puckdelta's overlay flow repro (game 2024030415, FLA at EDM):
// the test golden at 480 × 160 with default type sizes, or the real OBS
// strip at 640 × 168 with its 16 px sizes and 10 px power-play bands.
func pdFlow(w, h float64, ts TypeSizes, ppH float64) *Chart {
	return &Chart{
		ID: "repro", Width: w, Height: h, TypeSizes: ts, Animate: true,
		Title: "Game flow: shot attempts, FLA at EDM",
		X: Axis{
			Label: "Game minutes", Domain: [2]float64{0, 60}, Ticks: 3,
			Format: func(v float64) string { return strconv.FormatFloat(math.Round(v*10)/10, 'g', -1, 64) },
		},
		Y: Axis{Label: "Shot attempts", Zero: true, Format: func(v float64) string { return strconv.Itoa(int(math.Round(v))) }},
		Marks: []Mark{
			Line{Name: "EDM attempts", X: Floats{0, 60}, Y: []float64{0, 56}, Curve: CurveStep, Slot: 1},
			Line{Name: "FLA attempts", X: Floats{0, 60}, Y: []float64{0, 51}, Curve: CurveStep, Slot: 2},
			Dot{
				Name: "EDM goals", Slot: 3, X: Floats{47.4, 56.78333333333333}, Y: []float64{42, 51},
				Labels: []string{"McDavid P3 12:36", "Perry P3 3:13"},
			},
			Dot{
				Name: "FLA goals", Slot: 4,
				X:      Floats{9.2, 18.1, 45.2, 48.166666666666664, 58.68333333333333},
				Y:      []float64{12, 25, 46, 47, 51},
				Labels: []string{"Marchand P1 10:48", "Bennett P1 1:54", "Marchand P3 14:48", "Reinhart P3 11:50", "Luostarinen P3 1:19"},
			},
			SpanX{Height: ppH, From: Floats{15.733333333333333, 23.283333333333335, 27.466666666666665}, To: Floats{17.733333333333334, 25.283333333333335, 29.466666666666665}},
			SpanX{Height: ppH, From: Floats{18.283333333333335, 39.666666666666664}, To: Floats{20.283333333333335, 41.666666666666664}},
			RuleX{X: Floats{20, 40}, Labels: []string{"P2", "P3"}},
		},
	}
}

// coincident returns a chart of n labeled dots on one point, mid-plot.
func coincident(n int) *Chart {
	xs, ys, labels := Floats{0, 100}, []float64{0, 100}, []string{"", ""}
	for i := range n {
		xs, ys, labels = append(xs, 50), append(ys, 50), append(labels, fmt.Sprintf("label %02d", i))
	}
	return &Chart{Legend: LegendHide, Marks: []Mark{Dot{X: xs, Y: ys, Labels: labels}}}
}

// placedBox returns the box of a placed dot label at size f.
func placedBox(l dotLabel, f float64) box {
	tw := textwidth.Width(l.text, f)
	x0 := l.x
	switch l.anchor {
	case "end":
		x0 -= tw
	case "middle":
		x0 -= tw / 2
	}
	return box{x0, l.y - f/2, x0 + tw, l.y + f/2}
}

// placed returns the chart's plan and its placed dot labels.
func placed(t *testing.T, c *Chart) (*plan, []dotLabel) {
	t.Helper()
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	labels, _ := p.placeDotLabels()
	return p, labels
}

// findLabel returns the placed label with the given text.
func findLabel(labels []dotLabel, text string) (dotLabel, bool) {
	for _, l := range labels {
		if l.text == text {
			return l, true
		}
	}
	return dotLabel{}, false
}

// labelItem returns the placement item of the label with the given text
// (unplaced), for its candidate positions.
func labelItem(t *testing.T, p *plan, text string) dotLabelItem {
	t.Helper()
	for _, s := range p.series {
		for i, l := range s.labels {
			if l == text {
				return dotLabelItem{s: s, i: i, text: l, tw: textwidth.Width(l, p.fDot)}
			}
		}
	}
	t.Fatalf("no label %q", text)
	return dotLabelItem{}
}

// lineGrid returns the lines a label may cross (see addLineSegments), in
// a grid like placement's.
func lineGrid(p *plan) *segGrid {
	edge := p.clip + p.dotMax
	g := newSegGrid(newBoxGrid(box{p.l - edge, p.t - edge, p.r + edge, p.b + edge}, p.fDot))
	p.addLineSegments(g)
	return g
}

// circleBox returns the box of a drawn dot of radius r at (x, y).
func circleBox(x, y, r float64) box { return box{x - r, y - r, x + r, y + r} }

// TestDotLabelsAvoidEndDots checks that a dot label keeps clear of the
// dots other marks draw: a line's or an area's end dot at its radius, and
// a Line's Points dots. In each case the label's first choice, right of
// its dot, would cover that dot.
func TestDotLabelsAvoidEndDots(t *testing.T) {
	goal := Dot{Name: "Goals", X: Floats{50}, Y: []float64{50}, Labels: []string{"Keller"}}
	corners := Dot{Name: "Corners", X: Floats{0, 100}, Y: []float64{0, 100}}
	tests := []struct {
		name string
		m    Mark
	}{
		{"line end dot", Line{Name: "Shots", X: Floats{0, 52}, Y: []float64{40, 50}}},
		{"line EndRadius 9", Line{Name: "Shots", X: Floats{0, 53}, Y: []float64{40, 50}, EndRadius: 9}},
		{"area end dot", Area{Name: "Shots", X: Floats{0, 52}, Y: []float64{40, 50}}},
		{"Points dot", Line{Name: "Shots", X: Floats{0, 52}, Y: []float64{40, 50}, Points: true, PointRadius: 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Chart{Marks: []Mark{tt.m, goal, corners}}
			p, labels := placed(t, c)
			s := p.series[0]
			x, y, ok := p.endDot(s)
			r := s.endRad
			if s.points {
				i := lastValid(s.pyHi)
				x, y, ok, r = s.px[i], s.pyHi[i], true, s.dotRad
			}
			if !ok {
				t.Fatal("no end dot drawn")
			}
			obstacle := circleBox(x, y, r)
			item := labelItem(t, p, "Keller")
			first := item.positions(p.fDot, nearRing)[0]
			if !first.b.overlaps(obstacle) {
				t.Fatalf("the label's first choice %v misses the dot %v: the case tests nothing", first.b, obstacle)
			}
			l, ok := findLabel(labels, "Keller")
			if !ok {
				t.Fatal("the label was dropped")
			}
			if b := placedBox(l, p.fDot); b.overlaps(obstacle) {
				t.Errorf("label %v covers the dot %v", b, obstacle)
			}
			checkSVG(t, mustRender(t, c))
		})
	}
}

// TestDotLabelsAvoidEndDotsPuckdelta is Puckdelta's request #6: "Keller P2
// 3:03" (wide) used to go below-right of its dot, where the WPG line's
// end dot reached about 2 px into it. The near ring's right and above are
// taken by the P3 rule label, and its left and below by Lee's dot.
func TestDotLabelsAvoidEndDotsPuckdelta(t *testing.T) {
	c := pdEndDot()
	p, labels := placed(t, c)
	x, y, ok := p.endDot(p.series[1])
	if !ok {
		t.Fatal("no WPG end dot")
	}
	end := circleBox(x, y, 4.5)
	item := labelItem(t, p, "Keller P2 3:03")
	near := item.positions(p.fDot, nearRing)
	if !near[4].b.overlaps(end) {
		t.Fatalf("below-right %v misses the WPG end dot %v: the case tests nothing", near[4].b, end)
	}
	out := mustRender(t, c)
	checkSVG(t, out)
	rules, _ := drawnLabels(t, out, p.fRule, p.fDot)
	lee := p.series[2]
	leeDot := dotBox(lee.px[2], lee.pyHi[2], lee.dotR(2))
	for side := range 4 {
		taken := near[side].b.overlaps(leeDot)
		for _, r := range rules {
			taken = taken || near[side].b.overlaps(r.b)
		}
		if !taken {
			t.Fatalf("near side %d %v is free: the case tests nothing", side, near[side].b)
		}
	}
	l, ok := findLabel(labels, "Keller P2 3:03")
	if !ok {
		t.Fatal("Keller P2 3:03 was dropped")
	}
	b := placedBox(l, p.fDot)
	for i := range 2 {
		if x, y, ok := p.endDot(p.series[i]); ok && b.overlaps(circleBox(x, y, 4.5)) {
			t.Errorf("Keller P2 3:03 %v covers the end dot of %s", b, p.series[i].name)
		}
	}
	for _, r := range rules {
		if b.overlaps(r.b) {
			t.Errorf("Keller P2 3:03 %v covers rule label %q %v", b, r.text, r.b)
		}
	}
}

// TestDotLabelFarRings checks the far rings: labels on one point take the
// near ring's right, left, above and below (whose boxes block its
// diagonals), then above and below at twice and three times the offset;
// the ninth has no free position. Offsets are r + 3 beside the dot and
// r + 2 + f/2 above or below it, times the ring.
func TestDotLabelFarRings(t *testing.T) {
	p, labels := placed(t, coincident(9))
	r := p.series[0].dotR(2)
	gap, vgap := r+3, r+2+p.fDot/2
	x, y := p.series[0].px[2], p.series[0].pyHi[2]
	want := []struct {
		ring   uint8
		dx, dy float64 // in gaps and vgaps
		anchor string
	}{
		{1, 1, 0, "start"},
		{1, -1, 0, "end"},
		{1, 0, -1, "middle"},
		{1, 0, 1, "middle"},
		{2, 0, -2, "middle"},
		{2, 0, 2, "middle"},
		{3, 0, -3, "middle"},
		{3, 0, 3, "middle"},
	}
	if len(labels) != len(want) {
		t.Fatalf("placed %d labels, want %d", len(labels), len(want))
	}
	for i, w := range want {
		l := labels[i]
		wx, wy := x+w.dx*gap, y+w.dy*vgap
		if l.ring != w.ring || math.Abs(l.x-wx) > 1e-9 || math.Abs(l.y-wy) > 1e-9 || l.anchor != w.anchor {
			t.Errorf("label %d in ring %d at (%v, %v) %s, want ring %d at (%v, %v) %s", i, l.ring, l.x, l.y, l.anchor, w.ring, wx, wy, w.anchor)
		}
	}
	checkSVG(t, mustRender(t, coincident(9)))
}

// TestDotLabelFarRingsNearestDot checks that a far label is taken only
// where its own dot is clearly the nearest dot to it: with a lone dot
// above the fifth label's first far spot (above, ring 2), that spot is
// refused when the lone dot is nearer it, and also when it is farther but
// by less than the margin (4 px here, more than a quarter of the own
// dot's 13.5 px), and the label goes below instead; a lone dot farther by
// more than the margin leaves the spot to the label.
func TestDotLabelFarRingsNearestDot(t *testing.T) {
	c := coincident(5)
	c.X.Domain, c.Y.Domain = [2]float64{0, 100}, [2]float64{0, 100}
	p, labels := placed(t, c)
	l := labels[4]
	if l.ring != 2 || l.anchor != "middle" || l.y >= p.series[0].pyHi[2] {
		t.Fatalf("the fifth label is at %+v: want ring 2 above", l)
	}
	b := placedBox(l, p.fDot)
	own := dotBox(p.series[0].px[2], p.series[0].pyHi[2], dotRadius)
	dOwn := edgeDist(own, b)
	tests := []struct {
		name  string
		gap   float64 // from the lone dot's edge to the box, about
		lo    float64 // the least and most the gap may be, after rounding
		hi    float64
		above bool
	}{
		// 1.5 px against the label's own dot's 13.5.
		{"nearer", 1.5, 0, dOwn, false},
		// Farther than the own dot, as v0.12.0's strict test asked, but
		// by less than the margin.
		{"near tie", dOwn + 2, dOwn, dOwn + 4, false},
		{"clearly farther", dOwn + 6, dOwn + math.Max(4, dOwn/4), math.Inf(1), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The lone dot sits straight above the label's box, its r 4.5
			// obstacle tt.gap clear of it.
			py := b.y0 - tt.gap - (dotRadius + 0.5)
			ux := (p.r - p.l) / 100
			uy := (p.b - p.t) / 100
			c := coincident(5)
			c.X.Domain, c.Y.Domain = [2]float64{0, 100}, [2]float64{0, 100}
			c.Marks = append(c.Marks, Dot{Name: "Lone", X: Floats{(l.x - p.l) / ux}, Y: []float64{(p.b - py) / uy}})
			q, labels := placed(t, c)
			if got := q.series[1].pyHi[0]; math.Abs(got-py) > 1e-6 {
				t.Fatalf("lone dot at y %v, want %v", got, py)
			}
			lone := dotBox(q.series[1].px[0], py, dotRadius)
			if d := edgeDist(lone, b); d <= tt.lo || d >= tt.hi {
				t.Fatalf("the lone dot is %v from the spot, want between %v and %v (its own %v)", d, tt.lo, tt.hi, dOwn)
			}
			if !q.labelFits(b) || b.overlaps(lone) {
				t.Fatal("the lone dot covers the spot: the case tests nothing")
			}
			if len(labels) != 5 {
				t.Fatalf("placed %d labels, want 5", len(labels))
			}
			got := labels[4]
			if tt.above && got != l {
				t.Errorf("the fifth label is at %+v: want %+v, ring 2 above", got, l)
			}
			if !tt.above && (got.ring != 2 || got.y <= q.series[0].pyHi[2]) {
				t.Errorf("the fifth label is at %+v: want ring 2 below, the spot above not clearly its dot's", got)
			}
			checkFarLabels(t, q, labels)
		})
	}
}

// TestDotLabelFarRingsRules checks that a far label is taken only where no
// rule line lies across it from its dot, on labels on one point (see
// TestDotLabelFarRings: the fifth takes ring 2 above, the near ring being
// full). A RuleX or RuleY line through the far spot, or between it and
// the dot, refuses the spot; a line within 1 px of the dot's center (a
// rule at the dot's own value, drawn on the half pixel) runs through the
// dot, and refuses only the spots it crosses; a line beyond the spot, on
// the dot's side, refuses nothing. The near ring's labels never move, even
// where a rule crosses them, except with the dot: a RuleY at the dot's own
// value centers the dot on its line (see snapDots), and the labels follow.
// A RuleX at the dot's value moves nothing: the dot stays where its x
// maps, beside the line.
func TestDotLabelFarRingsRules(t *testing.T) {
	c := coincident(5)
	c.X.Domain, c.Y.Domain = [2]float64{0, 100}, [2]float64{0, 100}
	p, base := placed(t, c)
	x, y := p.series[0].px[2], p.series[0].pyHi[2]
	ux, uy := (p.r-p.l)/100, (p.b-p.t)/100
	// The data values of the pixels x+dx and y+dy.
	vx := func(dx float64) Floats { return Floats{(x + dx - p.l) / ux} }
	vy := func(dy float64) float64 { return (p.b - y - dy) / uy }
	vgap := dotRadius + 2 + p.fDot/2 // the near ring's offset above and below
	type spot struct {
		ring   uint8
		dx, dy int // the side: the sign of the label's offset from its dot
	}
	tests := []struct {
		name string
		rule Mark
		want spot
		// snapY: the rule is a RuleY at the dot's value, so the dot moves
		// onto its line.
		snapY bool
	}{
		{"none", nil, spot{2, 0, -1}, false},
		// Across the near label above (which stays), so between the far
		// spot above and the dot.
		{"RuleY between", RuleY{Y: vy(-vgap)}, spot{2, 0, 1}, false},
		{"RuleY through the spot", RuleY{Y: vy(-2 * vgap)}, spot{2, 0, 1}, false},
		{"RuleY beyond the spot", RuleY{Y: vy(-2*vgap - 10)}, spot{2, 0, -1}, false},
		{"RuleY through the dot", RuleY{Y: 50}, spot{2, 0, -1}, true},
		{"RuleY 2.5 px above the dot", RuleY{Y: vy(-2.5)}, spot{2, 0, 1}, false},
		{"RuleY 2.5 px below the dot", RuleY{Y: vy(2.5)}, spot{2, 0, -1}, false},
		// A RuleX through the dot (at its value, drawn beside its center:
		// the dot does not move in x) crosses the far spots above and
		// below it, which are centered on it.
		{"RuleX through the dot", RuleX{X: Floats{50}}, spot{2, 1, 1}, false},
		{"RuleX through the spot", RuleX{X: vx(-10)}, spot{2, 1, 1}, false},
		{"RuleX clear of the spot", RuleX{X: vx(-40)}, spot{2, 0, -1}, false},
	}
	sign := func(v float64) int {
		switch {
		case v > 1e-9:
			return 1
		case v < -1e-9:
			return -1
		}
		return 0
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := coincident(5)
			c.X.Domain, c.Y.Domain = [2]float64{0, 100}, [2]float64{0, 100}
			if tt.rule != nil {
				c.Marks = append(c.Marks, tt.rule)
			}
			q, labels := placed(t, c)
			wx, wy := x, y
			if tt.snapY {
				wy = crisp(y)
			}
			if q.series[0].px[2] != wx || q.series[0].pyHi[2] != wy {
				t.Fatalf("the dot is at (%v, %v), want (%v, %v)", q.series[0].px[2], q.series[0].pyHi[2], wx, wy)
			}
			if len(labels) != 5 {
				t.Fatalf("placed %d labels, want 5", len(labels))
			}
			near := slices.Clone(base[:4])
			for i := range near {
				near[i].x += wx - x
				near[i].y += wy - y
			}
			if !slices.Equal(labels[:4], near) {
				t.Errorf("near-ring labels %+v, want %+v", labels[:4], near)
			}
			l := labels[4]
			if got := (spot{l.ring, sign(l.x - wx), sign(l.y - wy)}); got != tt.want {
				t.Errorf("the fifth label is at %+v, %+v: want %+v", l, got, tt.want)
			}
			checkFarLabels(t, q, labels)
		})
	}
}

// TestRuleLinesAcross checks the far rings' rule test against boxes beside
// a dot at (100, 100), with RuleX lines at x 60.5 and 150.5, or a RuleY
// line at y 99.5, through the dot.
func TestRuleLinesAcross(t *testing.T) {
	rx := ruleLines{xs: []float64{60.5, 150.5}}
	ry := ruleLines{ys: []float64{99.5}}
	tests := []struct {
		name string
		r    ruleLines
		b    box
		want bool
	}{
		{"right, before the rule", rx, box{110, 94, 150, 106}, false},
		{"right, touching the rule", rx, box{110, 94, 150.5, 106}, false},
		{"right, through the rule", rx, box{110, 94, 151, 106}, true},
		{"right, past the rule", rx, box{160, 94, 200, 106}, true},
		{"left, before the rule", rx, box{70, 80, 90, 92}, false},
		{"left, past the rule", rx, box{20, 80, 60, 92}, true},
		{"above, through the dot's rule", ry, box{80, 70, 120, 100}, true},
		{"above, clear of the dot's rule", ry, box{80, 70, 120, 99.5}, false},
		{"below the dot's rule", ry, box{80, 101, 120, 113}, false},
		{"right, across the dot's rule", ry, box{110, 94, 150, 106}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.r.across(100, 100, tt.b); got != tt.want {
				t.Errorf("across(%v) = %v, want %v", tt.b, got, tt.want)
			}
		})
	}
	// A line 1 px from the dot's center runs through it; 1.5 px does not.
	for _, tt := range []struct {
		rx   float64
		want bool
	}{{99, false}, {101, false}, {98.5, true}, {101.5, true}} {
		r := ruleLines{xs: []float64{tt.rx}}
		right, left := box{110, 94, 150, 106}, box{50, 94, 90, 106}
		if got := r.across(100, 100, right) || r.across(100, 100, left); got != tt.want {
			t.Errorf("a rule at x %v: across one side %v, want %v", tt.rx, got, tt.want)
		}
	}
}

// obstacles returns what a dot label keeps clear of besides other labels:
// every drawn dot and rule label (taken), and the dots alone.
func obstacles(p *plan) (taken, dots []box) {
	for _, s := range p.series {
		if s.kind == kindDot || s.kind == kindLine && s.points {
			for i := range s.px {
				if y := s.pyHi[i]; !math.IsNaN(y) && p.inPlot(s.px[i], y) {
					dots = append(dots, dotBox(s.px[i], y, s.dotR(i)))
				}
			}
		} else if x, y, ok := p.endDot(s); ok {
			dots = append(dots, dotBox(x, y, s.endRad))
		}
	}
	g := newBoxGrid(box{p.l, p.t, p.r, p.b}, 1e9) // one cell
	p.addRuleLabels(g)
	return append(slices.Clone(dots), g.cells[0]...), dots
}

// ruleXY returns the x of every drawn RuleX line and the y of every drawn
// RuleY line, as drawn.
func ruleXY(p *plan) (xs, ys []float64) {
	for i := range p.annItems {
		if it := &p.annItems[i]; it.a.kind == annRuleX {
			xs = append(xs, it.x)
		}
	}
	_, ys = p.visibleRules()
	return xs, ys
}

// farWhy returns why the far rings refuse the position b for the label of
// the dot at (x, y) whose obstacle is own, among the drawn dots, or "" if
// they allow it: ruleWhy's reason, else nearWhy's.
func farWhy(p *plan, dots []box, x, y float64, own, b box) string {
	if why := ruleWhy(p, x, y, b); why != "" {
		return why
	}
	return nearWhy(dots, own, b)
}

// ruleWhy returns the first drawn rule line that lies across the box b
// from its dot at (x, y), or "" if none does. It tests every rule line by
// the rule as documented: no rule line passes through b or between b and
// the dot; a line within 1 px of the dot's center runs through the dot,
// so b may lie on either side of it, but not across it.
func ruleWhy(p *plan, x, y float64, b box) string {
	// across reports whether a line at v lies across the box from lo to hi
	// from a dot centered at c.
	across := func(c, v, lo, hi float64) bool {
		switch {
		case lo < v && v < hi:
			return true // through the box
		case c > v+1:
			return lo < v // the dot after the line, the box before it
		case c < v-1:
			return hi > v
		}
		return false // through the dot, the box on one side
	}
	rxs, rys := ruleXY(p)
	for _, rx := range rxs {
		if across(x, rx, b.x0, b.x1) {
			return fmt.Sprintf("across the rule x %v", rx)
		}
	}
	for _, ry := range rys {
		if across(y, ry, b.y0, b.y1) {
			return fmt.Sprintf("across the rule y %v", ry)
		}
	}
	return ""
}

// nearWhy returns the first of dots too near the box b for own's label,
// or "" if none is: every other dot must be farther from b than own,
// edge to edge, by at least 4 px or a quarter of own's distance,
// whichever is more.
func nearWhy(dots []box, own, b box) string {
	d := edgeDist(own, b)
	for _, o := range dots {
		if o != own && edgeDist(o, b) < d+math.Max(4, d/4) {
			return fmt.Sprintf("the dot %v is %v from it, its own %v", o, edgeDist(o, b), d)
		}
	}
	return ""
}

// checkFarLabels checks that every label placed in a far ring is in a
// position the far rings allow (see farWhy).
func checkFarLabels(t *testing.T, p *plan, labels []dotLabel) {
	t.Helper()
	_, dots := obstacles(p)
	for _, l := range labels {
		if l.ring == nearRing {
			continue
		}
		it := labelItem(t, p, l.text)
		b := placedBox(l, p.fDot)
		if why := farWhy(p, dots, it.s.px[it.i], it.s.pyHi[it.i], it.own(), b); why != "" {
			t.Errorf("far label %q %v: %s", l.text, b, why)
		}
	}
}

// TestDotLabelFarRingsMoveNoLabel checks that the far rings move no label
// the near ring places: blanking every label placed in a far ring changes
// no near-ring label. It also checks that each far label is in a position
// the far rings allow (see farWhy), and that the charts use the far rings
// at all.
func TestDotLabelFarRingsMoveNoLabel(t *testing.T) {
	scatter := func(seed uint64, n int) *Chart {
		rng := rand.New(rand.NewPCG(seed, 7))
		xs, ys, labels := make(Floats, n), make([]float64, n), make([]string, n)
		for i := range n {
			xs[i], ys[i], labels[i] = rng.Float64()*100, rng.Float64()*100, "point "+strconv.Itoa(i)
		}
		return &Chart{Width: 480, Height: 320, Marks: []Mark{Dot{X: xs, Y: ys, Labels: labels}}}
	}
	var scatterLabels *Chart
	for _, tc := range goldenCases {
		if tc.name == "scatter_labels" {
			scatterLabels = tc.chart()
		}
	}
	tests := []struct {
		name string
		c    *Chart
	}{
		{"Puckdelta flow 640", pdFlow(640, 168, pdWide, 10)},
		{"Puckdelta flow 480", pdFlow(480, 160, TypeSizes{}, 0)},
		{"Puckdelta narrow", pdMin(366, 220, pdNarrow, 5.15, 2.6)},
		{"Puckdelta wide", pdMin(640, 280, pdWide, 6.5, 4.5)},
		{"Puckdelta end dot", pdEndDot()},
		{"coincident", coincident(12)},
		{"scatter_labels golden", scatterLabels},
		{"scatter 60", scatter(1, 60)},
		{"scatter 200", scatter(2, 200)},
		{"scatter 400", scatter(3, 400)},
	}
	far := 0
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, labels := placed(t, tt.c)
			checkFarLabels(t, p, labels)
			blank := map[string]bool{}
			var near []dotLabel
			for _, l := range labels {
				if l.ring == nearRing {
					near = append(near, l)
				} else {
					blank[l.text] = true
				}
			}
			far += len(blank)
			c := *tt.c
			c.Marks = slices.Clone(c.Marks)
			for i, m := range c.Marks {
				if d, ok := m.(Dot); ok && d.Labels != nil {
					d.Labels = slices.Clone(d.Labels)
					for j, text := range d.Labels {
						if blank[text] {
							d.Labels[j] = ""
						}
					}
					c.Marks[i] = d
				}
			}
			_, again := placed(t, &c)
			var nearAgain []dotLabel
			for _, l := range again {
				if l.ring == nearRing {
					nearAgain = append(nearAgain, l)
				}
			}
			if !slices.Equal(near, nearAgain) {
				t.Errorf("near-ring labels changed without the %d far ones:\n%+v\n%+v", len(blank), near, nearAgain)
			}
			checkSVG(t, mustRender(t, tt.c))
		})
	}
	if far == 0 {
		t.Error("no chart placed a far label: the test checks nothing")
	}
}

// TestDotLabelsPuckdeltaFlow checks Puckdelta's overlay flow chart. On the
// real OBS strip (640 × 168) the P3 rule label takes "Marchand P3 14:48"'s
// near ring. v0.12.0 kept it below-left at three times the near offset,
// but that spot lies across the P3 rule from its dot (x 428.5), mostly in
// P2, where it reads as a P2 goal's label: the far rings now refuse it,
// though it is free and clearly nearest its own dot, so Marchand is
// dropped again, with LabelsAvoidLines too. On the 480 × 160 golden,
// Marchand's and Reinhart's free far spots are all nearer McDavid's or
// Marchand's dot than their own (Marchand's below-left spot in ring 3,
// the one that would be nearest, is taken by Bennett's label by 1.9 px),
// so both stay dropped, as before.
func TestDotLabelsPuckdeltaFlow(t *testing.T) {
	const marchand = "Marchand P3 14:48"
	tests := []struct {
		name          string
		c             *Chart
		kept, dropped []string
	}{
		{
			"OBS strip 640", pdFlow(640, 168, pdWide, 10),
			[]string{"McDavid P3 12:36", "Marchand P1 10:48", "Bennett P1 1:54"},
			[]string{"Perry P3 3:13", marchand, "Reinhart P3 11:50", "Luostarinen P3 1:19"},
		},
		{
			"OBS strip 640, LabelsAvoidLines", avoiding(pdFlow(640, 168, pdWide, 10)),
			[]string{"McDavid P3 12:36", "Marchand P1 10:48", "Bennett P1 1:54"},
			[]string{"Perry P3 3:13", marchand, "Reinhart P3 11:50", "Luostarinen P3 1:19"},
		},
		{
			"golden 480", pdFlow(480, 160, TypeSizes{}, 0),
			[]string{"McDavid P3 12:36", "Marchand P1 10:48", "Bennett P1 1:54"},
			[]string{"Perry P3 3:13", marchand, "Reinhart P3 11:50", "Luostarinen P3 1:19"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, labels := placed(t, tt.c)
			var got []string
			for _, l := range labels {
				got = append(got, l.text)
			}
			slices.Sort(got)
			want := slices.Clone(tt.kept)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("labels %q, want %q (dropped %q)", got, want, tt.dropped)
			}
			out := mustRender(t, tt.c)
			checkSVG(t, out)
			rules, dots := drawnLabels(t, out, p.fRule, p.fDot)
			for _, d := range dots {
				for _, r := range rules {
					if d.b.overlaps(r.b) {
						t.Errorf("dot label %q %v covers rule label %q %v", d.text, d.b, r.text, r.b)
					}
				}
			}
			checkFarLabels(t, p, labels)
			if p.w != 640 {
				return
			}
			// v0.12.0's spot for Marchand: ring 3, below-left.
			it := labelItem(t, p, marchand)
			c := it.positions(p.fDot, 3)[5].b
			taken, all := obstacles(p)
			for _, l := range labels {
				taken = append(taken, placedBox(l, p.fDot))
			}
			if !p.labelFits(c) || slices.ContainsFunc(taken, c.overlaps) {
				t.Fatalf("%s's ring 3 below-left spot %v does not fit or is taken: the case tests nothing", marchand, c)
			}
			if why := nearWhy(all, it.own(), c); why != "" {
				t.Errorf("%s's spot %v: %s; want its own dot clearly nearest", marchand, c, why)
			}
			if why := ruleWhy(p, it.s.px[it.i], it.s.pyHi[it.i], c); why != "across the rule x 428.5" {
				t.Errorf("%s's spot %v: %q, want across the P3 rule", marchand, c, why)
			}
		})
	}
}

// avoiding returns c with LabelsAvoidLines set on every Dot.
func avoiding(c *Chart) *Chart {
	c.Marks = slices.Clone(c.Marks)
	for i, m := range c.Marks {
		if d, ok := m.(Dot); ok {
			d.LabelsAvoidLines = true
			c.Marks[i] = d
		}
	}
	return c
}

// besideRule returns, with LabelsAvoidLines set or not, a chart on axes
// from 0 to 100 of the labeled dot "Trocheck P1 1:05" at (x, 50) and the
// marks of more, which places them with at: the data values dx and dy
// pixels right of and below the dot, as the chart of the dot alone lays
// it out. (TestDotLabelsAvoidLinesRules checks that the marks leave the
// dot where it was.)
func besideRule(avoid bool, x float64, more func(at func(dx, dy float64) (float64, float64)) []Mark) *Chart {
	c := &Chart{
		Legend: LegendHide, X: Axis{Domain: [2]float64{0, 100}}, Y: Axis{Domain: [2]float64{0, 100}},
		Marks: []Mark{Dot{Name: "Goals", X: Floats{x}, Y: []float64{50}, Labels: []string{"Trocheck P1 1:05"}, LabelsAvoidLines: avoid}},
	}
	p, err := newPlan(c)
	if err != nil {
		panic(err) // a fixed, valid chart
	}
	px, py := p.series[0].px[0], p.series[0].pyHi[0]
	ux, uy := (p.r-p.l)/100, (p.b-p.t)/100
	c.Marks = append(c.Marks, more(func(dx, dy float64) (float64, float64) { return (px + dx - p.l) / ux, (p.b - py - dy) / uy })...)
	return c
}

// The charts below, of TestDotLabelsAvoidLinesRules, each have a RuleX
// line 5 px right of the labeled dot: between the dot (radius 4) and the
// boxes on its right (7 px from its center), clear of both.

// ruleClearFirst is Puckdelta's intermission-narrow case, where v0.12.1's
// LabelsAvoidLines moved "Trocheck P1 1:05" wholly past the P2 rule:
// other dots take the spots right and left of the dot, so its label goes
// above, across the rule line, and the first near position clear of the
// lines, below-right, lies past the rule.
func ruleClearFirst(avoid bool) *Chart {
	return besideRule(avoid, 50, func(at func(dx, dy float64) (float64, float64)) []Mark {
		rx, _ := at(5, 0)
		lx, y := at(-15, 0)
		r, _ := at(15, 0)
		return []Mark{Dot{Name: "Others", X: Floats{lx, r}, Y: []float64{y, y}}, RuleX{X: Floats{rx}}}
	})
}

// acrossRule is a label right of its dot, past the rule line but clear of
// it: across the rule, crossing no line.
func acrossRule(avoid bool) *Chart {
	return besideRule(avoid, 50, func(at func(dx, dy float64) (float64, float64)) []Mark {
		rx, _ := at(5, 0)
		return []Mark{RuleX{X: Floats{rx}}}
	})
}

// acrossRuleOnLine is a dot by the plot's left edge, so that only the
// positions on its right fit, all past the rule; its label, right of it,
// also crosses a series line through the dot.
func acrossRuleOnLine(avoid bool) *Chart {
	return besideRule(avoid, 2, func(at func(dx, dy float64) (float64, float64)) []Mark {
		rx, _ := at(5, 0)
		return []Mark{Line{Name: "Load", X: Floats{0, 100}, Y: []float64{50, 50}}, RuleX{X: Floats{rx}}}
	})
}

// spotOf returns the ring and side of the placed label l.
func spotOf(t *testing.T, p *plan, l dotLabel) (ring, side uint8) {
	t.Helper()
	it := labelItem(t, p, l.text)
	for side, c := range it.positions(p.fDot, l.ring) {
		if c.tx == l.x && c.ty == l.y && c.anchor == l.anchor {
			return l.ring, uint8(side)
		}
	}
	t.Fatalf("%+v is in no position of ring %d", l, l.ring)
	return 0, 0
}

// checkAvoidRules checks, by brute force over every rule line, dot and
// position, that LabelsAvoidLines leaves a label of a Dot with it across
// a rule line from its dot (see ruleWhy) only where it must: no position
// of such a label fits the plot, is free (of dots, rule labels and the
// other labels as drawn), crosses no line and has no rule line across it,
// with its own dot clearly the nearest in a far ring (see nearWhy); and if
// the option moved it (from where it is in unset, the labels placed
// without the option), it moved from a position that crossed a line to
// one in the near ring, the fallback that keeps it off the lines. It
// tests the final layout: a label that fell back is not tried again when
// a later move frees room, so a chart where a later move frees a position
// clear of both for it would fail the check without a placement bug.
func checkAvoidRules(t *testing.T, p *plan, unset, set []dotLabel) {
	t.Helper()
	segs := lineGrid(p)
	taken, dots := obstacles(p)
	for i, l := range set {
		it := labelItem(t, p, l.text)
		x, y := it.s.px[it.i], it.s.pyHi[it.i]
		why := ruleWhy(p, x, y, placedBox(l, p.fDot))
		if !it.s.avoidLines || why == "" {
			continue
		}
		if was := unset[i]; l != was {
			if l.ring != nearRing {
				t.Errorf("%q moved to ring %d, %s", l.text, l.ring, why)
			}
			if segs.clear(placedBox(was, p.fDot)) {
				t.Errorf("%q moved from %+v, clear of the lines, to %+v, %s", l.text, was, l, why)
			}
		}
		others := taken
		for _, o := range set {
			if o.text != l.text {
				others = append(others, placedBox(o, p.fDot))
			}
		}
		for ring := uint8(nearRing); ring <= lastRing; ring++ {
			for side, c := range it.positions(p.fDot, ring) {
				if !p.labelFits(c.b) || !segs.clear(c.b) || ruleWhy(p, x, y, c.b) != "" || slices.ContainsFunc(others, c.b.overlaps) {
					continue
				}
				if ring > nearRing && nearWhy(dots, it.own(), c.b) != "" {
					continue
				}
				t.Errorf("%q stays %s, but ring %d side %d %v is clear of the lines and rules, and free", l.text, why, ring, side, c.b)
			}
		}
	}
}

// TestDotLabelsAvoidLines checks Dot.LabelsAvoidLines: with it set, the
// same labels are drawn as without it; every label of a Dot with it is
// clear of the lines (series lines, area edges, RuleX and RuleY lines)
// except those listed, which cross a line in every position that fits
// the plot and is free (of dots, rule labels and the other labels as
// drawn) and, in a far ring, allowed by the rule-line and nearest-dot
// tests (see farWhy). Every far label obeys those two tests, and a label
// with it lies across a rule line only where checkAvoidRules allows.
func TestDotLabelsAvoidLines(t *testing.T) {
	pd := func(c func() *Chart) func(bool) *Chart {
		return func(avoid bool) *Chart {
			if avoid {
				return avoiding(c())
			}
			return c()
		}
	}
	narrow := pd(func() *Chart { return pdMin(366, 220, pdNarrow, 5.15, 2.6) })
	// One labeled dot just under a line: its right label would cross the
	// line (a monotone curve, an area's edge) or a RuleY line.
	under := func(m Mark) func(bool) *Chart {
		return func(avoid bool) *Chart {
			return &Chart{Marks: []Mark{m, Dot{
				Name: "Events", X: Floats{0, 40, 100}, Y: []float64{0, 49, 100},
				Labels: []string{"", "deploy", ""}, LabelsAvoidLines: avoid,
			}}}
		}
	}
	tests := []struct {
		name  string
		c     func(avoid bool) *Chart
		cross []string // labels that stay across a line
		far   []string // labels the option moves from the near ring to a far one
		still bool     // no label moves
	}{
		// "Guenther 2–1"'s free, line-clear far spots are about as near
		// "Connor 2–2"'s dot as its own, and Connor's lie across the P3
		// rule from its dot.
		{"flow golden", avoidLinesGolden, []string{"Guenther 2–1", "Connor 2–2"}, []string{"Ehlers 3–3"}, false},
		// Puckdelta's narrow twin: the lines run along the plot's bottom
		// and right edges, so the labels cross the period rules; "Trocheck
		// P3 0:49" sits 4 px left of the OT rule, 1.9 px too close to the
		// P3 rule for its label to fit between them.
		{"Puckdelta narrow", narrow, []string{
			"Trocheck P3 0:49", "Lowry P1 15:55", "Lowry P2 16:08", "Barron P2 15:44", "Iafallo P3 13:38",
		}, nil, false},
		// The minimal repro at Puckdelta's live size (640 × 168, 16 px,
		// r 4): v0.12.0 moved "Trocheck P1 1:05" off the lines to a far
		// spot 19.8 px from its dot and 21.4 px from "Keller P1 10:11"'s,
		// a near tie; now no label moves.
		{"Puckdelta 640 × 168", pd(func() *Chart { return pdMin(640, 168, pdWide, 4, 4) }), []string{"Trocheck P1 1:05", "Keller P2 3:03"}, nil, true},
		{"monotone line", under(Line{Name: "Load", X: Floats{0, 30, 50, 70, 100}, Y: []float64{20, 45, 51, 60, 90}, Curve: CurveMonotone}), nil, nil, false},
		{"area edge", under(Area{Name: "Load", X: Floats{0, 30, 60, 100}, Y: []float64{20, 45, 52, 90}}), nil, nil, false},
		{"RuleY", under(RuleY{Y: 49.5}), nil, nil, false},
		// The cases of TestDotLabelsAvoidLinesRules.
		{"rule clear first", ruleClearFirst, nil, nil, false},
		{"across a rule", acrossRule, nil, nil, false},
		{"across a rule, on a line", acrossRuleOnLine, nil, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, unset := placed(t, tt.c(false))
			p, set := placed(t, tt.c(true))
			text := func(ls []dotLabel) []string {
				var out []string
				for _, l := range ls {
					out = append(out, l.text)
				}
				return out
			}
			if !slices.Equal(text(unset), text(set)) {
				t.Fatalf("labels %q with LabelsAvoidLines, %q without", text(set), text(unset))
			}
			segs := lineGrid(p)
			moved := 0
			var crossing, far []string
			for i, l := range set {
				if l != unset[i] {
					moved++
				}
				if unset[i].ring == nearRing && l.ring != nearRing {
					far = append(far, l.text)
				}
				if !segs.clear(placedBox(l, p.fDot)) {
					crossing = append(crossing, l.text)
				}
			}
			if !slices.Equal(crossing, tt.cross) {
				t.Errorf("labels %q cross a line, want %q", crossing, tt.cross)
			}
			if !slices.Equal(far, tt.far) {
				t.Errorf("labels %q move to a far ring, want %q", far, tt.far)
			}
			if moved == 0 && !tt.still {
				t.Error("no label moved: the case tests nothing")
			}
			if moved != 0 && tt.still {
				t.Errorf("%d labels moved, want none", moved)
			}
			checkFarLabels(t, p, set)
			checkAvoidRules(t, p, unset, set)
			// What a crossing label could not move to: dots, rule labels
			// and the other labels as drawn.
			taken, dots := obstacles(p)
			for _, text := range tt.cross {
				others := taken
				for _, l := range set {
					if l.text != text {
						others = append(others, placedBox(l, p.fDot))
					}
				}
				it := labelItem(t, p, text)
				for ring := uint8(nearRing); ring <= lastRing; ring++ {
					for side, c := range it.positions(p.fDot, ring) {
						if !p.labelFits(c.b) || !segs.clear(c.b) || slices.ContainsFunc(others, c.b.overlaps) {
							continue
						}
						if ring > nearRing && farWhy(p, dots, it.s.px[it.i], it.s.pyHi[it.i], it.own(), c.b) != "" {
							continue
						}
						t.Errorf("%q stays across a line, but ring %d side %d %v is clear and free", text, ring, side, c.b)
					}
				}
			}
			checkSVG(t, mustRender(t, tt.c(true)))
		})
	}
}

// TestDotLabelsAvoidLinesRules checks where LabelsAvoidLines puts a label
// near a rule line: a label across a line goes to a position clear of the
// lines and, in the near ring too, with no rule line across it from its
// dot, where v0.12.1 took the first near position clear of the lines,
// even past a rule; a label across a rule line alone moves too; and a
// label on a line with no position clear of both still gets off the line,
// to the first near position clear of the lines, though past the rule.
// Without the option each label stays where pass 1 put it.
func TestDotLabelsAvoidLinesRules(t *testing.T) {
	type spot struct{ ring, side uint8 }
	tests := []struct {
		name         string
		c            func(avoid bool) *Chart
		off, on, old spot // without the option, with it, and with v0.12.1's
		onAcross     bool // with the option, the label lies across the rule
	}{
		// Above, across the rule line, to below-left, not below-right.
		{"rule clear first", ruleClearFirst, spot{1, 2}, spot{1, 5}, spot{1, 4}, false},
		// Right, past the rule, to left; v0.12.1 left it.
		{"across a rule", acrossRule, spot{1, 0}, spot{1, 1}, spot{1, 0}, false},
		// Right, on the line and past the rule, to below-right.
		{"across a rule, on a line", acrossRuleOnLine, spot{1, 0}, spot{1, 4}, spot{1, 4}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			alone := *tt.c(false)
			alone.Marks = alone.Marks[:1]
			a, _ := placed(t, &alone)
			p, off := placed(t, tt.c(false))
			q, on := placed(t, tt.c(true))
			for _, r := range []*plan{p, q} {
				if r.series[0].px[0] != a.series[0].px[0] || r.series[0].pyHi[0] != a.series[0].pyHi[0] {
					t.Fatal("the other marks moved the dot: the rule is misplaced")
				}
			}
			if len(off) != 1 || len(on) != 1 {
				t.Fatalf("labels %+v without the option, %+v with it; want one", off, on)
			}
			it := labelItem(t, p, off[0].text)
			x, y := it.s.px[it.i], it.s.pyHi[it.i]
			segs := lineGrid(p)
			ob, nb := placedBox(off[0], p.fDot), placedBox(on[0], p.fDot)
			if r, s := spotOf(t, p, off[0]); (spot{r, s}) != tt.off {
				t.Errorf("without the option at %+v, want %+v", spot{r, s}, tt.off)
			}
			if ruleWhy(p, x, y, ob) == "" {
				t.Errorf("without the option %v is not across the rule: the case tests nothing", ob)
			}
			if r, s := spotOf(t, q, on[0]); (spot{r, s}) != tt.on {
				t.Errorf("with the option at %+v, want %+v", spot{r, s}, tt.on)
			}
			if !segs.clear(nb) {
				t.Errorf("with the option %v crosses a line", nb)
			}
			if got := ruleWhy(p, x, y, nb) != ""; got != tt.onAcross {
				t.Errorf("with the option %v across the rule: %v, want %v", nb, got, tt.onAcross)
			}
			// v0.12.1 moved only a label across a line, to the first near
			// position that fits, is free and crosses no line.
			old := tt.off
			if !segs.clear(ob) {
				taken, _ := obstacles(p)
				old = spot{}
				for side, c := range it.positions(p.fDot, nearRing) {
					if p.labelFits(c.b) && segs.clear(c.b) && !slices.ContainsFunc(taken, c.b.overlaps) {
						old = spot{nearRing, uint8(side)}
						break
					}
				}
			}
			if old != tt.old {
				t.Errorf("v0.12.1 would put it at %+v, want %+v", old, tt.old)
			}
		})
	}
}

// TestDotLabelsAvoidLinesRandom checks LabelsAvoidLines on random charts
// of labeled dots among a step line and RuleX and RuleY lines: the same
// labels are drawn as without it, every far label obeys the far rings'
// tests (see checkFarLabels), and a label lies across a rule line only
// where checkAvoidRules allows. The labels are unique, so that each can
// be found by its text (FuzzRender's inputs repeat them).
func TestDotLabelsAvoidLinesRandom(t *testing.T) {
	chart := func(seed uint64, avoid bool) *Chart {
		rng := rand.New(rand.NewPCG(seed, 11))
		c := &Chart{
			Width: float64(320 + rng.IntN(481)), Height: float64(160 + rng.IntN(241)), Legend: LegendHide,
			X: Axis{Domain: [2]float64{0, 60}}, Y: Axis{Domain: [2]float64{0, 100}},
		}
		if rng.IntN(2) == 0 {
			n := 10 + rng.IntN(40)
			xs, ys := make(Floats, n), make([]float64, n)
			for i := range n {
				xs[i], ys[i] = 60*float64(i)/float64(n-1), 100*float64(i)/float64(n-1)+rng.Float64()*10-5
			}
			c.Marks = append(c.Marks, Line{Name: "Attempts", X: xs, Y: ys, Curve: CurveStep})
		}
		k := 0
		for s := range 1 + rng.IntN(3) {
			n := 5 + rng.IntN(21)
			xs, ys, labels := make(Floats, n), make([]float64, n), make([]string, n)
			for i := range n {
				xs[i], ys[i], labels[i] = rng.Float64()*60, rng.Float64()*100, fmt.Sprintf("goal %d", k)
				k++
			}
			c.Marks = append(c.Marks, Dot{Name: fmt.Sprintf("Goals %d", s), X: xs, Y: ys, Labels: labels, LabelsAvoidLines: avoid})
		}
		var rx Floats
		for range rng.IntN(5) {
			rx = append(rx, 2+rng.Float64()*56)
		}
		if rx != nil {
			c.Marks = append(c.Marks, RuleX{X: rx})
		}
		for range rng.IntN(3) {
			c.Marks = append(c.Marks, RuleY{Y: 5 + rng.Float64()*90})
		}
		return c
	}
	moved, across, still := 0, 0, 0
	for seed := range uint64(300) {
		_, unset := placed(t, chart(seed, false))
		p, set := placed(t, chart(seed, true))
		if len(set) != len(unset) {
			t.Fatalf("seed %d: %d labels with LabelsAvoidLines, %d without", seed, len(set), len(unset))
		}
		for i, l := range set {
			if l.text != unset[i].text {
				t.Fatalf("seed %d: label %d is %q with LabelsAvoidLines, %q without", seed, i, l.text, unset[i].text)
			}
			if l != unset[i] {
				moved++
				it := labelItem(t, p, l.text)
				x, y := it.s.px[it.i], it.s.pyHi[it.i]
				if ruleWhy(p, x, y, placedBox(unset[i], p.fDot)) != "" {
					across++
				}
				if ruleWhy(p, x, y, placedBox(l, p.fDot)) != "" {
					still++
				}
			}
		}
		checkFarLabels(t, p, set)
		checkAvoidRules(t, p, unset, set)
		if t.Failed() {
			t.Fatalf("seed %d", seed)
		}
	}
	t.Logf("%d labels moved, %d of them from across a rule, %d to across one", moved, across, still)
	if across == 0 || still == 0 {
		t.Error("no label moved from across a rule, or none to across one: the test checks little")
	}
}

// avoidLinesGolden is the dot_labels_avoid_lines golden: a game's shot
// attempts as step lines, its goals as labeled dots on them, and the
// period rules, with LabelsAvoidLines set (or not).
func avoidLinesGolden(avoid bool) *Chart {
	return &Chart{
		ID: "flow", Title: "Shot attempts", Width: 480, Height: 240,
		X: Axis{Label: "Minute", Domain: [2]float64{0, 60}},
		Y: Axis{Label: "Attempts", Zero: true},
		Marks: []Mark{
			Line{Name: "Home", X: Floats{0, 4, 9, 13, 18, 22, 27, 31, 36, 41, 45, 50, 54, 58}, Y: []float64{0, 3, 6, 8, 12, 14, 17, 21, 24, 26, 30, 33, 35, 38}, Curve: CurveStep},
			Line{Name: "Away", X: Floats{0, 5, 10, 15, 19, 24, 28, 33, 38, 43, 47, 52, 56}, Y: []float64{0, 2, 5, 9, 11, 13, 16, 18, 22, 25, 27, 29, 32}, Curve: CurveStep},
			Dot{Name: "Home goals", X: Floats{9, 31, 45}, Y: []float64{6, 21, 30}, Labels: []string{"Keller 1–0", "Guenther 2–1", "Cooley 3–2"}, LabelsAvoidLines: avoid},
			Dot{Name: "Away goals", X: Floats{15, 38, 52}, Y: []float64{9, 22, 29}, Labels: []string{"Scheifele 1–1", "Connor 2–2", "Ehlers 3–3"}, LabelsAvoidLines: avoid},
			RuleX{X: Floats{20, 40}, Labels: []string{"P2", "P3"}},
		},
	}
}

// TestSegCrosses checks the segment and box test line obstacles use.
func TestSegCrosses(t *testing.T) {
	q := box{10, 10, 20, 20}
	tests := []struct {
		name string
		s    seg
		want bool
	}{
		{"through", seg{0, 15, 30, 15}, true},
		{"inside", seg{12, 12, 18, 18}, true},
		{"vertical", seg{15, 0, 15, 30}, true},
		{"diagonal", seg{0, 0, 30, 30}, true},
		{"past a corner", seg{0, 9, 12, 0}, false},
		{"near a corner, box overlapping", seg{5, 15, 15, 5}, true},
		{"diagonal past a corner, box overlapping", seg{8, 13, 13, 8}, true},
		{"diagonal missing a corner, box overlapping", seg{8, 11, 11, 8}, false},
		{"touching an edge", seg{20, 0, 20, 30}, false},
		{"above", seg{0, 5, 30, 5}, false},
		{"point inside", seg{15, 15, 15, 15}, true},
		{"point outside", seg{25, 15, 25, 15}, false},
		{"point on an edge", seg{10, 15, 10, 15}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.s.crosses(q); got != tt.want {
				t.Errorf("%v crosses %v: %v, want %v", tt.s, q, got, tt.want)
			}
			r := seg{tt.s.x1, tt.s.y1, tt.s.x0, tt.s.y0}
			if got := r.crosses(q); got != tt.want {
				t.Errorf("reversed %v crosses %v: %v, want %v", r, q, got, tt.want)
			}
		})
	}
}

// TestSegGridMatchesSegments checks the segment grid against testing every
// segment: random long and short segments, points and segments partly
// outside the area, against random boxes. It also checks that a long
// diagonal is recorded in a line of cells, not in its bounding box.
func TestSegGridMatchesSegments(t *testing.T) {
	area := box{0, 0, 400, 300}
	rng := rand.New(rand.NewPCG(5, 9))
	coord := func(lo, hi float64) float64 { return lo + rng.Float64()*(hi-lo) }
	for round := range 20 {
		g := newSegGrid(newBoxGrid(area, 12))
		var segs []seg
		for range 30 {
			var s seg
			switch rng.IntN(4) {
			case 0: // long
				s = seg{coord(-50, 450), coord(-50, 350), coord(-50, 450), coord(-50, 350)}
			case 1: // short
				x, y := coord(0, 400), coord(0, 300)
				s = seg{x, y, x + coord(-15, 15), y + coord(-15, 15)}
			case 2: // a point
				x, y := coord(0, 400), coord(0, 300)
				s = seg{x, y, x, y}
			default: // axis-aligned
				x, y := coord(0, 400), coord(0, 300)
				if rng.IntN(2) == 0 {
					s = seg{x, y, x + coord(-100, 100), y}
				} else {
					s = seg{x, y, x, y + coord(-100, 100)}
				}
			}
			segs = append(segs, s)
			g.add(s)
		}
		for range 500 {
			// Within the area, as every label placement tries is.
			w, h := coord(1, 80), coord(1, 20)
			x, y := coord(1, 399-w), coord(1, 299-h)
			b := box{x, y, x + w, y + h}
			want := true
			q := box{b.x0 - lineReach, b.y0 - lineReach, b.x1 + lineReach, b.y1 + lineReach}
			for _, s := range segs {
				want = want && !s.crosses(q)
			}
			if got := g.clear(b); got != want {
				t.Fatalf("round %d: clear(%v) = %v, want %v", round, b, got, want)
			}
		}
	}
	// A diagonal across the whole grid touches about a column's and a
	// row's worth of cells per step, not all cols × rows of them.
	g := newSegGrid(newBoxGrid(area, 4))
	g.add(seg{0, 0, 400, 300})
	cells := 0
	for _, c := range g.cells {
		cells += len(c)
	}
	if limit := 3 * (g.cols + g.rows); cells > limit {
		t.Errorf("a diagonal is in %d cells of %d × %d, want at most %d", cells, g.cols, g.rows, limit)
	}
}
