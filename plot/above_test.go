package plot

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// withAbove returns a shallow copy of c with every Dot's Above set to
// above.
func withAbove(c *Chart, above bool) *Chart {
	out := *c
	out.Marks = slices.Clone(c.Marks)
	for i, m := range out.Marks {
		if d, ok := m.(Dot); ok {
			d.Above = above
			out.Marks[i] = d
		}
	}
	return &out
}

// hasAbove reports whether some Dot of c has Above.
func hasAbove(c *Chart) bool {
	return slices.ContainsFunc(c.Marks, func(m Mark) bool {
		d, ok := m.(Dot)
		return ok && d.Above
	})
}

// movedAbove returns flat, the output of c with no Dot drawn above, with
// the groups of the series whose above is set (as newPlan builds them
// for c) cut from g.hp-marks and put, in series order, in a
// g.hp-marks.hp-above straight before g.hp-labels: what Render must
// write for c. It returns flat unchanged when no series is drawn above.
// A Dot's group holds circles and their titles, never a g, so its first
// </g> closes it.
func movedAbove(t *testing.T, c *Chart, flat []byte) []byte {
	t.Helper()
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	var moved []byte
	out := flat
	for _, s := range p.series {
		if !s.above {
			continue
		}
		re := regexp.MustCompile(`(?s)<g id="` + regexp.QuoteMeta(p.id+"-s-"+s.key) + `" [^>]*>.*?</g>`)
		g := re.Find(out)
		if g == nil {
			t.Fatalf("no group of series %q in\n%s", s.label, out)
		}
		g = slices.Clone(g)
		moved = append(moved, g...)
		out = bytes.Replace(out, g, nil, 1)
	}
	if moved == nil {
		return flat
	}
	labels := []byte(`<g class="hp-labels"`)
	if bytes.Count(out, labels) != 1 {
		t.Fatalf("no single g.hp-labels in\n%s", out)
	}
	group := append([]byte(`<g class="hp-marks hp-above" clip-path="url(#`+p.id+`-clip)">`), moved...)
	group = append(group, "</g>"...)
	return bytes.Replace(out, labels, append(group, labels...), 1)
}

// TestDotAboveGoldens checks every golden chart with its Dots' Above
// false and true. False changes nothing (the goldens without Above are
// the output itself). True moves each Dot's series group, byte for byte,
// from g.hp-marks into g.hp-marks.hp-above straight before g.hp-labels,
// in series order, and changes no other byte: not the tooltip payload,
// the other groups, the axes, the clip or the ids. The table is
// unchanged, and the chart and its table stay within the spec.
func TestDotAboveGoldens(t *testing.T) {
	for _, tc := range goldenCases {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.chart()
			base := mustRender(t, c)
			flat := mustRender(t, withAbove(c, false))
			if !hasAbove(c) && !bytes.Equal(flat, base) {
				t.Fatalf("Above false changed the output:\n%s\n%s", base, flat)
			}
			on := withAbove(c, true)
			out, table := renderChecked(t, on)
			if tb := mustTable(t, withAbove(c, false)); table != tb {
				t.Errorf("Above changed the table:\n%s\n%s", tb, table)
			}
			if want := movedAbove(t, on, flat); !bytes.Equal(out, want) {
				t.Errorf("Above did more than move the Dots' groups:\n got %s\nwant %s", out, want)
			}
			if hasAbove(c) {
				if want := movedAbove(t, c, flat); !bytes.Equal(base, want) {
					t.Errorf("the golden's own Above did more than move its Dots' groups:\n got %s\nwant %s", base, want)
				}
			}
		})
	}
}

// TestDotAbove checks charts built for Above: per series, beside lines,
// areas and bars, whose grouping must not depend on where a Dot is
// drawn, every series above (the first g.hp-marks then empty), a Dot
// with no points, and Dots with labels, bubbles and author classes. Each
// output is the same chart without Above with the groups moved, and
// passes the spec checks.
func TestDotAbove(t *testing.T) {
	cats := Categories{"Mon", "Tue", "Wed"}
	for _, tc := range []struct {
		name  string
		chart *Chart
		// above lists the data-hp-series of g.hp-marks.hp-above's groups,
		// in order; nil when the chart has no such group.
		above []string
	}{
		{"one of two Dots", &Chart{ID: "c", Marks: []Mark{
			Line{Name: "Rate", X: Floats{1, 2, 3}, Y: []float64{1, 2, 3}},
			Dot{Name: "Low", X: Floats{1}, Y: []float64{1}},
			Dot{Name: "High", X: Floats{3}, Y: []float64{3}, Above: true, Class: "goal"},
		}}, []string{"High"}},
		{"Dots listed first", &Chart{ID: "c", Marks: []Mark{
			Dot{Name: "A", X: Floats{1}, Y: []float64{0}, Above: true},
			Dot{Name: "B", X: Floats{2}, Y: []float64{0}, Above: true, Labels: []string{"b"}},
			Area{Name: "Flow", X: Floats{0, 1, 2, 3}, Y: []float64{-1, 1, 2, -2}},
			RuleY{Y: 0, Label: "even"},
		}}, []string{"A", "B"}},
		{"a Dot between bars", &Chart{ID: "c", Marks: []Mark{
			Bar{Name: "Deploys", X: cats, Y: []float64{3, 4, 5}},
			Dot{Name: "Incidents", X: Categories{"Tue"}, Y: []float64{2}, Above: true},
			Bar{Name: "Rollbacks", X: cats, Y: []float64{1, 0, 2}},
		}}, []string{"Incidents"}},
		{"only Dots, all above", &Chart{ID: "c", Marks: []Mark{
			Dot{Name: "A", X: Floats{1, 2}, Y: []float64{1, 2}, Above: true},
			Dot{Name: "B", X: Floats{3}, Y: []float64{3}, Size: []float64{4}, Above: true},
		}}, []string{"A", "B"}},
		{"bubbles above, mode xy", &Chart{ID: "c", Marks: []Mark{
			Dot{Name: "A", X: Floats{1, 2}, Y: []float64{1, 2}},
			Dot{Name: "B", X: Floats{3}, Y: []float64{3}, Size: []float64{4}, Above: true},
		}}, []string{"B"}},
		{"an above Dot with no points", &Chart{ID: "c", Marks: []Mark{
			Line{Name: "Rate", X: Floats{1, 2}, Y: []float64{1, 2}},
			Dot{Name: "None", X: Floats{}, Y: []float64{}, Above: true},
		}}, []string{"None"}},
		{"no Dot above", &Chart{ID: "c", Marks: []Mark{
			Line{Name: "Rate", X: Floats{1, 2}, Y: []float64{1, 2}},
			Dot{Name: "Kept", X: Floats{1}, Y: []float64{1}},
		}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, table := renderChecked(t, tc.chart)
			flat := withAbove(tc.chart, false)
			if tb := mustTable(t, flat); tb != table {
				t.Errorf("Above changed the table:\n%s\n%s", tb, table)
			}
			if want := movedAbove(t, tc.chart, mustRender(t, flat)); !bytes.Equal(out, want) {
				t.Errorf("Above did more than move the Dots' groups:\n got %s\nwant %s", out, want)
			}
			root, err := parseDOM(out)
			if err != nil {
				t.Fatal(err)
			}
			groups := query(root, "g.hp-marks.hp-above")
			if tc.above == nil {
				if len(groups) != 0 {
					t.Errorf("%d g.hp-marks.hp-above, want none", len(groups))
				}
				return
			}
			if len(groups) != 1 {
				t.Fatalf("%d g.hp-marks.hp-above, want 1", len(groups))
			}
			var names []string
			for _, g := range groups[0].elements() {
				names = append(names, g.get("data-hp-series"))
			}
			if !slices.Equal(names, tc.above) {
				t.Errorf("g.hp-marks.hp-above holds %q, want %q", names, tc.above)
			}
		})
	}
}

// TestDOMOrderAbove checks where g.hp-marks.hp-above goes among the
// root's groups: after the axes and g.hp-rules, straight before
// g.hp-labels, with g.hp-overlay still straight after the first
// g.hp-marks; straight after g.hp-axis-y when no rule is drawn.
func TestDOMOrderAbove(t *testing.T) {
	cats := Categories{"a", "b"}
	for _, tc := range []struct {
		name  string
		marks []Mark
		want  []string
	}{
		{"a rule", []Mark{
			Bar{Name: "Bars", X: cats, Y: []float64{1, 2}},
			Dot{Name: "Dots", X: cats, Y: []float64{0, 1}, Above: true},
			RuleY{Y: 1, Label: "r"},
		}, []string{
			"hp-grid", "hp-marks", "hp-axis hp-axis-x", "hp-axis hp-axis-y", "hp-rules",
			"hp-marks hp-above", "hp-labels", "hp-hover",
		}},
		{"overlay", []Mark{
			Line{Name: "Line", X: Floats{0, 10}, Y: []float64{0, 10}},
			Dot{Name: "Dots", X: Floats{5}, Y: []float64{0}, Above: true},
			RuleY{Y: 0},
			Shape{Figures: []Figure{ShapeLine(5, 0, 5, 10)}, Over: true},
		}, []string{
			"hp-grid", "hp-marks", "hp-overlay", "hp-axis hp-axis-x", "hp-axis hp-axis-y", "hp-rules",
			"hp-marks hp-above", "hp-labels", "hp-hover",
		}},
		{"no rules", []Mark{
			Line{Name: "Line", X: Floats{0, 10}, Y: []float64{0, 10}},
			Dot{Name: "Dots", X: Floats{5}, Y: []float64{0}, Above: true},
		}, []string{
			"hp-grid", "hp-marks", "hp-axis hp-axis-x", "hp-axis hp-axis-y",
			"hp-marks hp-above", "hp-labels", "hp-hover",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, _ := renderChecked(t, &Chart{ID: "o", Marks: tc.marks})
			root, err := parseDOM(out)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, e := range root.elements() {
				if e.name == "g" && !e.hasClass("hp-legend") {
					got = append(got, e.get("class"))
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("root groups %q, want %q", got, tc.want)
			}
		})
	}
}

// TestSpecCheckAbove checks that the spec checks catch a
// g.hp-marks.hp-above out of its place or holding other things, and an
// overlay put after it. The mutations start from a chart that passes.
func TestSpecCheckAbove(t *testing.T) {
	c := &Chart{ID: "c", Marks: []Mark{
		Line{Name: "Line", X: Floats{0, 10}, Y: []float64{0, 10}},
		Dot{Name: "Dots", X: Floats{5}, Y: []float64{0}, Above: true},
		RuleY{Y: 0},
		Shape{Figures: []Figure{ShapeLine(5, 0, 5, 10)}, Over: true},
	}}
	out, table := renderChecked(t, c)
	s := string(out)
	open := `<g class="hp-marks hp-above" clip-path="url(#c-clip)">`
	group := regexp.MustCompile(`<g class="hp-marks hp-above"[^>]*>.*?</g></g>`).FindString(s)
	overlay := regexp.MustCompile(`<g class="hp-overlay"[^>]*>.*?</g>`).FindString(s)
	if !strings.Contains(s, open) || group == "" || overlay == "" {
		t.Fatalf("no above group or overlay in\n%s", s)
	}
	without := strings.Replace(s, group, "", 1)
	for _, tt := range []struct{ name, chart, want string }{
		{"no clip", strings.Replace(s, open, `<g class="hp-marks hp-above">`, 1), `clip-path = "", want "url(#c-clip)"`},
		{"another clip", strings.Replace(s, open, `<g class="hp-marks hp-above" clip-path="url(#d-clip)">`, 1), `want "url(#c-clip)"`},
		{"a transform", strings.Replace(s, open, `<g class="hp-marks hp-above" clip-path="url(#c-clip)" transform="translate(1 0)">`, 1), "carries a transform attribute"},
		{"wrapped in a g", strings.Replace(s, group, "<g>"+group+"</g>", 1), "is not a child of the root"},
		{"before the x axis", strings.Replace(without, `<g class="hp-axis hp-axis-x"`, group+`<g class="hp-axis hp-axis-x"`, 1), "does not come straight before g.hp-labels"},
		{"before the first g.hp-marks", strings.Replace(without, `<g class="hp-marks" `, group+`<g class="hp-marks" `, 1), "does not come after a g.hp-marks without hp-above"},
		{"a circle child", strings.Replace(s, open, open+`<circle cx="1" cy="1" r="1"/>`, 1), "not a g.hp-series"},
		{"two groups", strings.Replace(s, group, group+strings.Replace(group, `id="c-s-`, `id="c-t-`, 1), 1), "2 g.hp-marks.hp-above groups, at most 1"},
		{"overlay after it", strings.Replace(strings.Replace(s, overlay, "", 1), group, group+overlay, 1), "does not come straight after g.hp-marks"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.chart == s {
				t.Fatal("the mutation changed nothing")
			}
			v := checkSpec([]byte(tt.chart), []byte(table))
			if !slices.ContainsFunc(v, func(m string) bool { return strings.Contains(m, tt.want) }) {
				t.Errorf("violations %q, want %q", v, tt.want)
			}
		})
	}
}
