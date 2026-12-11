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
// where its own dot is the nearest dot to it: with a lone dot just above
// the fifth label's first far spot (above, ring 2), that spot reads as the
// lone dot's, and the label goes below instead.
func TestDotLabelFarRingsNearestDot(t *testing.T) {
	c := coincident(5)
	c.X.Domain, c.Y.Domain = [2]float64{0, 100}, [2]float64{0, 100}
	p, labels := placed(t, c)
	l := labels[4]
	if l.ring != 2 || l.anchor != "middle" || l.y >= p.series[0].pyHi[2] {
		t.Fatalf("the fifth label is at %+v: want ring 2 above", l)
	}
	// The lone dot sits 6 px above the label's box (its r 4.5 obstacle
	// clear of it), 1.5 px from it edge to edge, against 13.5 px for the
	// label's own dot.
	b := placedBox(l, p.fDot)
	py := b.y0 - 6
	ux := (p.r - p.l) / 100
	uy := (p.b - p.t) / 100
	lone := Dot{Name: "Lone", X: Floats{(l.x - p.l) / ux}, Y: []float64{(p.b - py) / uy}}
	c.Marks = append(c.Marks, lone)
	p, labels = placed(t, c)
	if got := p.series[1].pyHi[0]; math.Abs(got-py) > 1e-6 {
		t.Fatalf("lone dot at y %v, want %v", got, py)
	}
	if !p.labelFits(b) || b.overlaps(dotBox(p.series[1].px[0], py, dotRadius)) {
		t.Fatal("the lone dot covers the spot: the case tests nothing")
	}
	if len(labels) != 5 {
		t.Fatalf("placed %d labels, want 5", len(labels))
	}
	if l := labels[4]; l.ring != 2 || l.y <= p.series[0].pyHi[2] {
		t.Errorf("the fifth label is at %+v: want ring 2 below, the spot above being the lone dot's", l)
	}
	checkFarLabelsNearest(t, p, labels)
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

// nearestOf reports whether own is strictly the nearest of dots to b,
// edge to edge.
func nearestOf(dots []box, own, b box) bool {
	for _, o := range dots {
		if o != own && edgeDist(o, b) <= edgeDist(own, b) {
			return false
		}
	}
	return true
}

// checkFarLabelsNearest checks that the own dot of every label placed in a
// far ring is strictly the nearest drawn dot to it, edge to edge.
func checkFarLabelsNearest(t *testing.T, p *plan, labels []dotLabel) {
	t.Helper()
	var dots []box
	owners := map[string]box{}
	for _, s := range p.series {
		if s.kind == kindDot || s.kind == kindLine && s.points {
			for i := range s.px {
				if y := s.pyHi[i]; !math.IsNaN(y) && p.inPlot(s.px[i], y) {
					b := dotBox(s.px[i], y, s.dotR(i))
					dots = append(dots, b)
					if i < len(s.labels) {
						owners[s.labels[i]] = b
					}
				}
			}
		} else if x, y, ok := p.endDot(s); ok {
			dots = append(dots, dotBox(x, y, s.endRad))
		}
	}
	for _, l := range labels {
		if l.ring == nearRing {
			continue
		}
		b, own := placedBox(l, p.fDot), owners[l.text]
		for _, o := range dots {
			if o != own && edgeDist(o, b) <= edgeDist(own, b) {
				t.Errorf("far label %q %v is as near the dot %v as its own %v", l.text, b, o, own)
			}
		}
	}
}

// TestDotLabelFarRingsMoveNoLabel checks that the far rings move no label
// the near ring places: blanking every label placed in a far ring changes
// no near-ring label. It also checks that each far label is nearest its
// own dot, and that the charts use the far rings at all.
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
			checkFarLabelsNearest(t, p, labels)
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
// near ring, and a far ring keeps it (below-left, three times the near
// offset), clear of the rule label. On the 480 × 160 golden, Marchand's
// and Reinhart's free far spots are all nearer McDavid's or Marchand's
// dot than their own (Marchand's below-left spot in ring 3, the one that
// would be nearest, is taken by Bennett's label by 1.9 px), so both stay
// dropped, as before.
func TestDotLabelsPuckdeltaFlow(t *testing.T) {
	tests := []struct {
		name          string
		c             *Chart
		kept, dropped []string
	}{
		{
			"OBS strip 640", pdFlow(640, 168, pdWide, 10),
			[]string{"McDavid P3 12:36", "Marchand P1 10:48", "Bennett P1 1:54", "Marchand P3 14:48"},
			[]string{"Perry P3 3:13", "Reinhart P3 11:50", "Luostarinen P3 1:19"},
		},
		{
			"golden 480", pdFlow(480, 160, TypeSizes{}, 0),
			[]string{"McDavid P3 12:36", "Marchand P1 10:48", "Bennett P1 1:54"},
			[]string{"Perry P3 3:13", "Marchand P3 14:48", "Reinhart P3 11:50", "Luostarinen P3 1:19"},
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
			if m, ok := findLabel(labels, "Marchand P3 14:48"); ok && m.ring == nearRing {
				t.Errorf("Marchand P3 14:48 is in the near ring: %+v", m)
			}
		})
	}
}

// TestDotLabelsAvoidLines checks Dot.LabelsAvoidLines: with it set, the
// same labels are drawn as without it; every label of a Dot with it is
// clear of the lines (series lines, area edges, RuleX and RuleY lines)
// except those listed, which cross a line in every position that fits
// the plot and is free (of dots, rule labels and the other labels as
// drawn, and nearest its dot in a far ring).
func TestDotLabelsAvoidLines(t *testing.T) {
	narrow := func(avoid bool) *Chart {
		c := pdMin(366, 220, pdNarrow, 5.15, 2.6)
		for i, m := range c.Marks {
			if d, ok := m.(Dot); ok {
				d.LabelsAvoidLines = avoid
				c.Marks[i] = d
			}
		}
		return c
	}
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
	}{
		{"flow golden", avoidLinesGolden, nil},
		// Puckdelta's narrow twin: the lines run along the plot's bottom
		// and right edges, so the labels cross the period rules; "Trocheck
		// P3 0:49" sits 4 px left of the OT rule, 1.9 px too close to the
		// P3 rule for its label to fit between them.
		{"Puckdelta narrow", narrow, []string{
			"Trocheck P3 0:49", "Lowry P1 15:55", "Lowry P2 16:08", "Barron P2 15:44", "Iafallo P3 13:38",
		}},
		{"monotone line", under(Line{Name: "Load", X: Floats{0, 30, 50, 70, 100}, Y: []float64{20, 45, 51, 60, 90}, Curve: CurveMonotone}), nil},
		{"area edge", under(Area{Name: "Load", X: Floats{0, 30, 60, 100}, Y: []float64{20, 45, 52, 90}}), nil},
		{"RuleY", under(RuleY{Y: 49.5}), nil},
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
			var crossing []string
			for i, l := range set {
				if l != unset[i] {
					moved++
				}
				if !segs.clear(placedBox(l, p.fDot)) {
					crossing = append(crossing, l.text)
				}
			}
			if !slices.Equal(crossing, tt.cross) {
				t.Errorf("labels %q cross a line, want %q", crossing, tt.cross)
			}
			if moved == 0 {
				t.Error("no label moved: the case tests nothing")
			}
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
						if ring > nearRing && !nearestOf(dots, it.own(), c.b) {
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
