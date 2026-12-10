package plot

import (
	"bytes"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

// annotDoc renders c and returns its DOM, failing tb on an error or a
// spec violation.
func annotDoc(tb testing.TB, c *Chart) (*xnode, []byte) {
	tb.Helper()
	b := mustRender(tb, c)
	if v := checkSpec(b, nil); len(v) > 0 {
		tb.Fatalf("spec violations: %v\n%s", v, b)
	}
	root, err := parseDOM(b)
	if err != nil {
		tb.Fatal(err)
	}
	return root, b
}

// spanEnds returns the left and right x of a span's path
// ("Mx0,tHx1VbHx0Z").
func spanEnds(tb testing.TB, d string) (float64, float64) {
	tb.Helper()
	f := strings.FieldsFunc(d, func(r rune) bool { return strings.ContainsRune("MHVZ, ", r) })
	if len(f) != 5 {
		tb.Fatalf("span path %q", d)
	}
	x0, err0 := strconv.ParseFloat(f[0], 64)
	x1, err1 := strconv.ParseFloat(f[2], 64)
	if err0 != nil || err1 != nil {
		tb.Fatalf("span path %q", d)
	}
	return x0, x1
}

// desc returns the chart's description.
func descOf(root *xnode) string { return query(root, "desc")[0].text() }

func TestAnnotErrors(t *testing.T) {
	line := Line{Name: "l", X: Floats{1, 2}, Y: []float64{1, 2}}
	ts := Times{t0, t0.Add(time.Minute)}
	tests := []struct {
		name  string
		marks []Mark
		want  string
	}{
		{"rule kind", []Mark{line, RuleX{X: ts}}, "hyperplot: mark 1 (RuleX): X holds Times, but the chart's x values are Floats"},
		{"rule before the data", []Mark{RuleX{X: ts}, line}, "hyperplot: mark 0 (RuleX): X holds Times, but the chart's x values are Floats"},
		{"rule labels", []Mark{line, RuleX{X: Floats{1, 2}, Labels: []string{"a"}}}, "hyperplot: mark 1 (RuleX): Labels has 1 values but X has 2"},
		{"rule labels without X", []Mark{line, RuleX{Labels: []string{"a"}}}, "hyperplot: mark 1 (RuleX): Labels has 1 values but X has 0"},
		{"rule time", []Mark{RuleX{X: Times{time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}}}, "hyperplot: mark 0 (RuleX): X[0] 10000-01-01T00:00:00Z is outside years 1 to 9999 (UTC)"},
		{"span to length", []Mark{line, SpanX{From: Floats{1, 2}, To: Floats{2}}}, "hyperplot: mark 1 (SpanX): To has 1 values but From has 2"},
		{"span to nil", []Mark{line, SpanX{From: Floats{1}}}, "hyperplot: mark 1 (SpanX): To has 0 values but From has 1"},
		{"span to kind", []Mark{line, SpanX{From: Floats{1}, To: ts[:1]}}, "hyperplot: mark 1 (SpanX): To holds Times, but From holds Floats"},
		{"span kind", []Mark{line, SpanX{From: ts, To: ts}}, "hyperplot: mark 1 (SpanX): From holds Times, but the chart's x values are Floats"},
		{"span labels", []Mark{line, SpanX{From: Floats{1}, To: Floats{2}, Labels: []string{"a", "b"}}}, "hyperplot: mark 1 (SpanX): Labels has 2 values but From has 1"},
		{"span time", []Mark{SpanX{From: ts[:1], To: Times{time.Date(0, 12, 31, 0, 0, 0, 0, time.UTC)}}}, "hyperplot: mark 0 (SpanX): To[0] 0000-12-31T00:00:00Z is outside years 1 to 9999 (UTC)"},
		{"rule class", []Mark{line, RuleX{Class: "period hp"}}, `hyperplot: mark 1 (RuleX): Class name "hp" is reserved (hp and hp-* are hyperplot's)`},
		{"span class", []Mark{SpanX{Class: "pp edm!"}}, `hyperplot: mark 0 (SpanX): Class "pp edm!" has an invalid name "edm!": use ASCII letters, digits, '-' and '_', starting with a letter`},
		{"span y class", []Mark{line, SpanY{Class: "z" + strings.Repeat("o", 64)}}, `hyperplot: mark 1 (SpanY): Class name "z` + strings.Repeat("o", 64) + `" is longer than 64 bytes`},
		{"span y class case", []Mark{SpanY{Class: "HP-Zone"}}, `hyperplot: mark 0 (SpanY): Class name "HP-Zone" is reserved`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := (&Chart{Marks: tt.marks}).Render()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %v, want %q", err, tt.want)
			}
		})
	}
	// Data never errors: reversed and missing ranges, unknown categories,
	// x annotations on a chart without x values, and any kind there.
	for name, marks := range map[string][]Mark{
		"reversed":      {line, SpanX{From: Floats{3}, To: Floats{1}}, SpanY{From: 2, To: 1}},
		"missing":       {line, RuleX{X: Floats{math.NaN()}}, SpanX{From: Floats{math.Inf(1)}, To: Floats{1}}, SpanY{From: math.NaN(), To: 1}},
		"unknown cat":   {Bar{X: Categories{"a"}, Y: []float64{1}}, RuleX{X: Categories{"z"}}, SpanX{From: Categories{"z"}, To: Categories{"a"}}},
		"no x values":   {RuleX{X: ts}, SpanX{From: Categories{"a"}, To: Categories{"b"}}, SpanY{From: 1, To: 2}},
		"empty":         {line, RuleX{}, SpanX{}, SpanY{}},
		"pointer marks": {line, &RuleX{X: Floats{1}}, &SpanX{From: Floats{1}, To: Floats{2}}, &SpanY{From: 1, To: 2}},
	} {
		if _, err := (&Chart{Marks: marks}).Render(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestAnnotClass checks that Class follows the hp-* classes on rules and
// spans only, that it changes nothing else (no id, no label), and that
// an empty Class or one of spaces is no Class at all.
func TestAnnotClass(t *testing.T) {
	chart := func(class string) *Chart {
		return &Chart{ID: "c", Width: 240, Height: 120, Marks: []Mark{
			Line{Name: "l", X: Floats{0, 10}, Y: []float64{1, 2}},
			RuleX{X: Floats{2, 8}, Labels: []string{"a", "b"}, Class: class},
			SpanX{From: Floats{3}, To: Floats{5}, Labels: []string{"wide label that does not fit"}, Class: class},
			SpanY{From: 1.2, To: 1.4, Label: "zone", Class: class},
		}}
	}
	none := mustRender(t, chart(""))
	for _, class := range []string{" ", "   "} {
		if got := mustRender(t, chart(class)); !bytes.Equal(got, none) {
			t.Errorf("Class %q changed the output", class)
		}
	}
	classed := mustRender(t, chart("  pd-x   y_2 "))
	if got := bytes.ReplaceAll(classed, []byte(" pd-x y_2"), nil); !bytes.Equal(got, none) {
		t.Errorf("Class changed more than the class attributes:\n%s\n%s", classed, none)
	}
	root, _ := annotDoc(t, chart("pd-x y_2"))
	for sel, n := range map[string]int{
		"g.hp-annot line.hp-rule.hp-rule-x.hp-xa.pd-x.y_2": 2,
		"g.hp-annot path.hp-span.hp-xa.pd-x.y_2":           1,
		"g.hp-annot path.hp-span.pd-x.y_2":                 2,
		"text.pd-x":                                        0,
		"text.hp-rule-label":                               3,
	} {
		if got := len(query(root, sel)); got != n {
			t.Errorf("%s: %d elements, want %d", sel, got, n)
		}
	}
	// The classes come after the hp-* ones.
	if got := query(root, "line.hp-rule-x")[0].get("class"); got != "hp-rule hp-rule-x hp-xa pd-x y_2" {
		t.Errorf("rule class %q", got)
	}
	if got := query(root, "path.hp-span")[1].get("class"); got != "hp-span pd-x y_2" {
		t.Errorf("SpanY class %q", got)
	}
}

// TestAnnotElements covers the drawing rules (docs/design/new-marks.md
// §5.8 and the W13 brief) on a linear axis with an explicit domain.
func TestAnnotElements(t *testing.T) {
	base := func(marks ...Mark) *Chart {
		return &Chart{
			ID: "g", Width: 240, Height: 120, X: Axis{Domain: [2]float64{0, 65}},
			Marks: append([]Mark{Line{Name: "Goals", X: Floats{0, 30, 65}, Y: []float64{0, 1, 2}, Curve: CurveStep}}, marks...),
		}
	}
	p, err := newPlan(base())
	if err != nil {
		t.Fatal(err)
	}
	xpx := func(v float64) float64 { return p.x.lin.Map(v) }
	tests := []struct {
		name  string
		chart *Chart
		check func(t *testing.T, root *xnode)
	}{
		{"overlap", base(SpanX{From: Floats{31}, To: Floats{33}}, SpanX{From: Floats{32.1}, To: Floats{34.1}}), func(t *testing.T, root *xnode) {
			t.Helper()
			spans := query(root, "path.hp-span")
			if len(spans) != 2 {
				t.Fatalf("%d spans, want 2", len(spans))
			}
			a0, a1 := spanEnds(t, spans[0].get("d"))
			b0, _ := spanEnds(t, spans[1].get("d"))
			if !(b0 < a1 && a0 < b0) {
				t.Errorf("spans [%v, %v] and from %v do not overlap", a0, a1, b0)
			}
		}},
		{"duplicate ranges", base(SpanX{From: Floats{1, 1}, To: Floats{2, 2}, Labels: []string{"pp", "pp"}}), func(t *testing.T, root *xnode) {
			t.Helper()
			spans := query(root, "path.hp-span")
			if len(spans) != 2 {
				t.Fatalf("%d spans, want 2", len(spans))
			}
			if a, b := spans[0].get("id"), spans[1].get("id"); a != "g-a-"+hash8("spanx:1/2:pp") || b != "g-a-"+hash8("spanx:1/2:pp#1") {
				t.Errorf("ids %q %q, want the key and its #1", a, b)
			}
		}},
		{"short spans", base(SpanX{From: Floats{46, 10, 20}, To: Floats{47.3, 10, 20.0001}}), func(t *testing.T, root *xnode) {
			t.Helper()
			spans := query(root, "path.hp-span")
			if len(spans) != 3 {
				t.Fatalf("%d spans, want 3", len(spans))
			}
			for i, want := range []float64{xpx(47.3) - xpx(46), 1, 1} {
				x0, x1 := spanEnds(t, spans[i].get("d"))
				if math.Abs(x1-x0-want) > 0.011 {
					t.Errorf("span %d is %v px wide, want %v", i, x1-x0, want)
				}
			}
		}},
		{"not drawn", base(
			SpanX{From: Floats{5, math.NaN(), 1, 2}, To: Floats{3, 4, math.Inf(1), 1e301}},
			RuleX{X: Floats{math.NaN(), math.Inf(-1)}},
			SpanY{From: 2, To: 1}, SpanY{From: math.NaN(), To: 1},
		), func(t *testing.T, root *xnode) {
			t.Helper()
			if n := len(query(root, "g.hp-annot *")); n != 0 {
				t.Errorf("%d annotation elements, want none", n)
			}
			if len(query(root, "g.hp-annot")) != 1 {
				t.Error("no g.hp-annot")
			}
		}},
		{"domain end", base(SpanX{From: Floats{60}, To: Floats{65}}), func(t *testing.T, root *xnode) {
			t.Helper()
			_, x1 := spanEnds(t, query(root, "path.hp-span")[0].get("d"))
			if x1 != math.Round(p.r*100)/100 {
				t.Errorf("span ends at %v, want the plot's right edge %v", x1, p.r)
			}
		}},
		{"outside the domain", base(RuleX{X: Floats{20, 70}, Labels: []string{"2nd", "far"}}, SpanX{From: Floats{66}, To: Floats{80}, Labels: []string{"later"}}), func(t *testing.T, root *xnode) {
			t.Helper()
			if n := len(query(root, "line.hp-rule-x")); n != 2 {
				t.Errorf("%d rules, want 2: one outside the domain, emitted and clipped", n)
			}
			if n := len(query(root, "path.hp-span")); n != 1 {
				t.Errorf("%d spans, want 1", n)
			}
			labels := query(root, "text.hp-rule-label")
			if len(labels) != 1 || labels[0].text() != "2nd" {
				t.Errorf("labels %v, want only 2nd", labels)
			}
			if d := descOf(root); !strings.Contains(d, "Marked: 2nd at 20.") || strings.Contains(d, "far") || strings.Contains(d, "Shaded") {
				t.Errorf("description %q", d)
			}
			x, _ := strconv.ParseFloat(query(root, "line.hp-rule-x")[1].get("x1"), 64)
			if x <= p.r {
				t.Errorf("rule at 70 drawn at %v, inside the plot", x)
			}
		}},
		{"far outside", base(RuleX{X: Floats{1e300}}, SpanX{From: Floats{-1e300}, To: Floats{1e300}}), func(t *testing.T, root *xnode) {
			t.Helper()
			if x := query(root, "line.hp-rule-x")[0].get("x1"); x != "1000000.5" {
				t.Errorf("rule at %s, want the clamp", x)
			}
			x0, x1 := spanEnds(t, query(root, "path.hp-span")[0].get("d"))
			if x0 != -1e6 || x1 != 1e6 {
				t.Errorf("span [%v, %v], want ±1e6", x0, x1)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, _ := annotDoc(t, tt.chart)
			tt.check(t, root)
		})
	}
}

// TestAnnotDomainEdge draws a rule exactly on the domain's end: on the
// half pixel inside the plot, its label flipped left.
func TestAnnotDomainEdge(t *testing.T) {
	c := &Chart{ID: "e", Width: 240, Height: 120, X: Axis{Domain: [2]float64{0, 60}}, Marks: []Mark{
		Line{Name: "l", X: Floats{0, 60}, Y: []float64{1, 2}},
		RuleX{X: Floats{60, 0}, Labels: []string{"OT", "Start"}},
	}}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	root, _ := annotDoc(t, c)
	rules := query(root, "line.hp-rule-x")
	x, _ := strconv.ParseFloat(rules[0].get("x1"), 64)
	if x > p.r || x < p.r-1 || math.Mod(x, 1) != 0.5 {
		t.Errorf("rule at %v, want the half pixel inside the plot's right edge %v", x, p.r)
	}
	labels := query(root, "text.hp-rule-label")
	if len(labels) != 2 {
		t.Fatalf("%d labels, want 2", len(labels))
	}
	if labels[0].text() != "OT" || labels[0].get("text-anchor") != "end" {
		t.Errorf("OT label %v anchored %q, want end", labels[0].text(), labels[0].get("text-anchor"))
	}
	if labels[1].text() != "Start" || labels[1].get("text-anchor") != "start" {
		t.Errorf("Start label anchored %q, want start", labels[1].get("text-anchor"))
	}
	if d := descOf(root); !strings.Contains(d, "Marked: OT at 60; Start at 0.") {
		t.Errorf("description %q", d)
	}
}

// TestAnnotCategories covers category x: a rule at its band's center, a
// span over whole bands, and a SpanY on stacked bars beside a RuleY,
// which stays as it was.
func TestAnnotCategories(t *testing.T) {
	cats := Categories{"Oct", "Nov", "Dec", "Jan"}
	bars := []Mark{
		Bar{Name: "W", X: cats, Y: []float64{10, 14, 9, 12}},
		Bar{Name: "L", X: cats, Y: []float64{5, 3, 8, 4}},
		RuleY{Y: 18, Label: "Par"},
	}
	plain := &Chart{ID: "s", Width: 320, Height: 160, Stack: true, Marks: bars}
	annotated := &Chart{ID: "s", Width: 320, Height: 160, Stack: true, Marks: append(append([]Mark{}, bars...),
		RuleX{X: Categories{"Nov", "Feb"}, Labels: []string{"Trade", "none"}},
		SpanX{From: Categories{"Dec", "Jan", "Oct"}, To: Categories{"Jan", "Dec", "Zzz"}, Class: "playoff"},
		SpanY{From: 0, To: 17, Label: "Wild card", Class: "wc"},
	)}
	p, err := newPlan(annotated)
	if err != nil {
		t.Fatal(err)
	}
	root, b := annotDoc(t, annotated)
	rules := query(root, "line.hp-rule-x")
	if len(rules) != 1 {
		t.Fatalf("%d rules, want 1 (Feb is not a category)", len(rules))
	}
	if x, want := rules[0].get("x1"), crisp(p.bandCenter(1)); x != strconv.FormatFloat(want, 'f', -1, 64) {
		t.Errorf("rule at %s, want the band center %v", x, want)
	}
	spans := query(root, "path.hp-span.hp-xa")
	if len(spans) != 1 {
		t.Fatalf("%d x spans, want 1 (Jan to Dec is reversed, Zzz unknown)", len(spans))
	}
	x0, x1 := spanEnds(t, spans[0].get("d"))
	if w0, w1 := p.x.band.MapIndex(2), p.x.band.MapIndex(3)+p.x.band.Bandwidth(); math.Abs(x0-w0) > 0.006 || math.Abs(x1-w1) > 0.006 {
		t.Errorf("span [%v, %v], want the bands [%v, %v]", x0, x1, w0, w1)
	}
	ys := query(root, "path.hp-span.wc")
	if len(ys) != 1 || ys[0].hasClass("hp-xa") {
		t.Fatalf("SpanY %v: want one, not hp-xa", ys)
	}
	if !strings.HasPrefix(ys[0].get("d"), "M"+strconv.FormatFloat(p.l, 'f', -1, 64)+",") {
		t.Errorf("SpanY %q does not start at the plot's left edge %v", ys[0].get("d"), p.l)
	}
	l := query(root, "g.hp-labels text.hp-rule-label")
	var texts []string
	for _, n := range l {
		texts = append(texts, n.text()+"/"+n.get("class"))
	}
	if strings.Join(texts, ",") != "Trade/hp-label hp-rule-label hp-xa,Wild card/hp-label hp-rule-label" {
		t.Errorf("labels %v", texts)
	}
	if d := descOf(root); !strings.HasSuffix(d, "Reference line Par at 18. Marked: Trade at Nov. Shaded: from Dec to Jan. Shaded on the y axis: Wild card from 0 to 17.") {
		t.Errorf("description %q", d)
	}
	// The bars and the RuleY are drawn exactly as without annotations:
	// SpanY lies inside the domain, so the y scale is the same.
	pb := mustRender(t, plain)
	for _, part := range []string{`<g class="hp-marks"`, `<g class="hp-rules"`} {
		cut := func(s []byte) []byte {
			i := bytes.Index(s, []byte(part))
			j := bytes.Index(s[i:], []byte("</g></g>"))
			if part == `<g class="hp-rules"` {
				j = bytes.Index(s[i:], []byte("</g>"))
			}
			return s[i : i+j]
		}
		if !bytes.Equal(cut(b), cut(pb)) {
			t.Errorf("%s changed:\n%s\n%s", part, cut(b), cut(pb))
		}
	}
}

// TestAnnotLabels checks the greedy placement: right of the rule, then
// flipped left, then dropped; span labels inside their range or dropped.
func TestAnnotLabels(t *testing.T) {
	c := &Chart{ID: "l", Width: 400, Height: 120, X: Axis{Domain: [2]float64{0, 100}}, Marks: []Mark{
		Line{Name: "l", X: Floats{0, 100}, Y: []float64{1, 2}},
		RuleX{X: Floats{50, 51, 52, 30}, Labels: []string{"first", "second", "third", ""}},
		SpanX{From: Floats{10, 70, 20}, To: Floats{25, 71, 22}, Labels: []string{"PP", "a long label", "x"}},
	}}
	root, _ := annotDoc(t, c)
	var got []string
	for _, n := range query(root, "text.hp-rule-label") {
		got = append(got, n.text()+":"+n.get("text-anchor"))
	}
	// "third" collides both ways; the 70 to 71 and 20 to 22 ranges (4
	// and 7 px) are too narrow for their labels and the gap.
	if want := "first:start,second:end,PP:start"; strings.Join(got, ",") != want {
		t.Errorf("labels %v, want %s", got, want)
	}
	// The description names every rule and range, labeled or not.
	if d := descOf(root); !strings.Contains(d, "Marked: first at 50; second at 51; third at 52; at 30. Shaded: PP from 10 to 25; a long label from 70 to 71; x from 20 to 22.") {
		t.Errorf("description %q", d)
	}
	// Labels are ided after their element.
	for _, n := range query(root, "text.hp-rule-label") {
		id := strings.TrimSuffix(n.get("id"), "-l")
		if id == n.get("id") || len(query(root, "g.hp-annot #"+id)) != 1 {
			t.Errorf("label id %q does not name an annotation", n.get("id"))
		}
	}
}

// TestAnnotDescriptionLimit names the first five of each kind.
func TestAnnotDescriptionLimit(t *testing.T) {
	x := Floats{1, 2, 3, 4, 5, 6, 7}
	c := &Chart{Marks: []Mark{
		Line{Name: "l", X: Floats{0, 10}, Y: []float64{1, 2}},
		RuleX{X: x},
		SpanX{From: x[:6], To: Floats{2, 3, 4, 5, 6, 7}},
		SpanY{From: 1, To: 2},
		SpanY{From: 1.5, To: 1.6, Label: "inner"},
	}}
	root, _ := annotDoc(t, c)
	want := " Marked: at 1; at 2; at 3; at 4; at 5; 2 more marks. Shaded: from 1 to 2; from 2 to 3; from 3 to 4; from 4 to 5; from 5 to 6; 1 more range. Shaded on the y axis: from 1 to 2; inner from 1.5 to 1.6."
	if d := descOf(root); !strings.HasSuffix(d, want) {
		t.Errorf("description %q\nwant suffix %q", d, want)
	}
}

// TestAnnotTime covers a sliding time window: rules and spans keep their
// unclamped positions (only the clip cuts them), the ones outside the
// window are not labeled or described, and a span across the window's
// start is described but its label, whose edge is outside, is dropped.
func TestAnnotTime(t *testing.T) {
	ts := minutes(7, 5) // 14:00 to 14:30
	c := &Chart{ID: "w", Width: 320, Height: 120, X: Axis{TimeDomain: [2]time.Time{ts[1], ts[6]}}, Marks: []Mark{
		Line{Name: "rps", X: ts, Y: []float64{3, 4, 5, 4, 6, 5, 4}},
		RuleX{X: Times{ts[0], ts[1], ts[3]}, Labels: []string{"gone", "leaving", "deploy"}},
		SpanX{From: Times{ts[0].Add(2 * time.Minute)}, To: Times{ts[2]}, Labels: []string{"maint"}},
	}}
	root, _ := annotDoc(t, c)
	if n := len(query(root, "line.hp-rule-x.hp-xa")); n != 3 {
		t.Errorf("%d rules, want 3", n)
	}
	var got []string
	for _, n := range query(root, "text.hp-rule-label.hp-xa") {
		got = append(got, n.text())
	}
	if strings.Join(got, ",") != "leaving,deploy" {
		t.Errorf("labels %v", got)
	}
	d := descOf(root)
	if !strings.Contains(d, "Marked: leaving at Mar 3, 2026 2:05 PM; deploy at Mar 3, 2026 2:15 PM. Shaded: maint from Mar 3, 2026 2:02 PM to Mar 3, 2026 2:10 PM.") {
		t.Errorf("description %q", d)
	}
	x0, _ := spanEnds(t, query(root, "path.hp-span")[0].get("d"))
	p, _ := newPlan(c)
	if x0 >= p.l {
		t.Errorf("span starts at %v, inside the plot from %v", x0, p.l)
	}
}

// TestAnnotNoXValues: a chart whose data marks have no x values draws no
// x annotations, but still its y spans, and an empty g.hp-annot when
// nothing is drawn.
func TestAnnotNoXValues(t *testing.T) {
	root, _ := annotDoc(t, &Chart{ID: "n", Marks: []Mark{RuleX{X: Floats{1}}, SpanY{From: 1, To: 2}}})
	if n := len(query(root, "line.hp-rule-x")); n != 0 {
		t.Errorf("%d rules on a chart without x values", n)
	}
	if n := len(query(root, "path.hp-span")); n != 1 {
		t.Errorf("%d y spans, want 1", n)
	}
	root, _ = annotDoc(t, &Chart{ID: "n", Marks: []Mark{Line{Name: "l"}, RuleX{X: Floats{1}}}})
	if g := query(root, "g.hp-annot"); len(g) != 1 || len(g[0].elements()) != 0 {
		t.Errorf("g.hp-annot %v, want one, empty", g)
	}
	// A chart without annotation marks has no g.hp-annot.
	root, _ = annotDoc(t, &Chart{ID: "n", Marks: []Mark{Line{Name: "l", X: Floats{1}, Y: []float64{1}}, RuleY{Y: 1}}})
	if g := query(root, "g.hp-annot"); len(g) != 0 {
		t.Error("g.hp-annot without annotations")
	}
}

// TestAnnotExtents checks that annotations join automatic domains and
// leave explicit ones alone.
func TestAnnotExtents(t *testing.T) {
	line := Line{Name: "l", X: Floats{10, 20}, Y: []float64{5, 6}}
	tests := []struct {
		name           string
		c              Chart
		x0, x1, y0, y1 float64
	}{
		{"rule joins x", Chart{Marks: []Mark{line, RuleX{X: Floats{50}}}}, 10, 50, 5, 6},
		{"span joins x", Chart{Marks: []Mark{line, SpanX{From: Floats{-5}, To: Floats{12}}}}, -5, 20, 5, 6},
		{"reversed span does not", Chart{Marks: []Mark{line, SpanX{From: Floats{80}, To: Floats{-80}}}}, 10, 20, 5, 6},
		{"span y joins y", Chart{Marks: []Mark{line, SpanY{From: 0, To: 9}}}, 10, 20, 0, 9},
		{"reversed span y does not", Chart{Marks: []Mark{line, SpanY{From: 9, To: 0}}}, 10, 20, 5, 6},
		{"explicit domain kept", Chart{X: Axis{Domain: [2]float64{0, 30}}, Marks: []Mark{line, RuleX{X: Floats{50}}}}, 10, 50, 5, 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := newPlan(&tt.c)
			if err != nil {
				t.Fatal(err)
			}
			if p.xMin != tt.x0 || p.xMax != tt.x1 || p.yLo != tt.y0 || p.yHi != tt.y1 {
				t.Errorf("extents x [%v, %v] y [%v, %v], want x [%v, %v] y [%v, %v]", p.xMin, p.xMax, p.yLo, p.yHi, tt.x0, tt.x1, tt.y0, tt.y1)
			}
			if d := tt.c.X.Domain; d[0] != d[1] {
				if got := p.x.lin.Domain(); got != d {
					t.Errorf("x domain %v, want %v as given", got, d)
				}
			}
		})
	}
	// Times join the time extent.
	ts := minutes(3, 10)
	p, err := newPlan(&Chart{Marks: []Mark{Line{X: ts, Y: []float64{1, 2, 3}}, RuleX{X: Times{t0.Add(-time.Hour)}}}})
	if err != nil {
		t.Fatal(err)
	}
	if !p.tMin.Equal(t0.Add(-time.Hour)) || !p.tMax.Equal(ts[2]) {
		t.Errorf("time extent [%v, %v]", p.tMin, p.tMax)
	}
}

// TestAnnotNoMutation renders charts whose annotations need normalising
// and checks that the Chart is left as it was.
func TestAnnotNoMutation(t *testing.T) {
	c := &Chart{Marks: []Mark{
		Bar{Name: "b", X: Categories{"a\xff", "b"}, Y: []float64{1, 2}},
		RuleX{X: Categories{"a\xff", "b"}, Labels: []string{"x\xfe", "y"}, Class: "  one  two "},
		&SpanX{From: Categories{"a\xff"}, To: Categories{"b"}, Labels: []string{"\xff"}, Class: " s"},
		SpanY{From: 1, To: 2, Label: "\xfe", Class: "z "},
	}}
	keep := cloneChart(c)
	for range 2 {
		if _, err := c.Render(); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Table(); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(c, keep) {
		t.Errorf("Render changed the chart:\n%#v\n%#v", c, keep)
	}
	root, _ := annotDoc(t, c)
	if n := len(query(root, "line.hp-rule-x")); n != 2 {
		t.Errorf("%d rules, want 2 (a\\xff matches the bar's a\\xff)", n)
	}
}

// cloneChart returns a deep copy of c's marks that DeepEqual compares
// with c.
func cloneChart(c *Chart) *Chart {
	cp := *c
	cp.Marks = make([]Mark, len(c.Marks))
	for i, m := range c.Marks {
		switch m := m.(type) {
		case Bar:
			m.X = append(Categories{}, m.X...)
			m.Y = append([]float64{}, m.Y...)
			cp.Marks[i] = m
		case RuleX:
			m.X = append(Categories{}, m.X.(Categories)...)
			m.Labels = append([]string{}, m.Labels...)
			cp.Marks[i] = m
		case *SpanX:
			s := *m
			s.From = append(Categories{}, m.From.(Categories)...)
			s.To = append(Categories{}, m.To.(Categories)...)
			s.Labels = append([]string{}, m.Labels...)
			cp.Marks[i] = &s
		default:
			cp.Marks[i] = m
		}
	}
	return &cp
}

// TestAnnotKeys pins the id keys: "{type}:{from}[/{to}]:{label}" with x
// keys in the spec's value forms, in one key set across the chart's
// annotations, assigned to drawn elements only.
func TestAnnotKeys(t *testing.T) {
	ts := Times{time.Date(2026, 3, 3, 14, 5, 0, 500e6, time.UTC)}
	c := &Chart{ID: "k", Marks: []Mark{
		Line{Name: "l", X: Times{t0, t0.Add(time.Hour)}, Y: []float64{1, 2}},
		RuleX{X: append(ts, ts[0]), Labels: []string{"d", "d"}},
		SpanX{From: Times{t0, t0}, To: Times{t0.Add(-time.Minute), t0.Add(time.Minute)}},
		SpanY{From: math.Copysign(0, -1), To: 2.5e-7, Label: "z"},
	}}
	root, _ := annotDoc(t, c)
	var ids []string
	for _, n := range query(root, "g.hp-annot *") {
		ids = append(ids, n.get("id"))
	}
	want := []string{
		"k-a-" + hash8("rulex:2026-03-03T14:05:00.5Z:d"),
		"k-a-" + hash8("rulex:2026-03-03T14:05:00.5Z:d#1"),
		"k-a-" + hash8("spanx:2026-03-03T14:00:00Z/2026-03-03T14:01:00Z:"),
		"k-a-" + hash8("spany:0/2.5e-7:z"),
	}
	if !reflect.DeepEqual(ids, want) {
		t.Errorf("ids %v, want %v", ids, want)
	}
	// −0 is keyed and described as 0.
	if d := query(root, "desc")[0].text(); strings.Contains(d, "–") || !strings.Contains(d, "Shaded on the y axis: z from 0 to ") {
		t.Errorf("description %q", d)
	}
}

// TestAnnotConcurrent renders one annotated chart from many goroutines
// (with -race) and requires identical bytes.
func TestAnnotConcurrent(t *testing.T) {
	c := &Chart{Marks: []Mark{
		Line{Name: "l", X: Floats{0, 10}, Y: []float64{1, 2}},
		RuleX{X: Floats{2, 3}, Labels: []string{"a", "b"}, Class: "r"},
		SpanX{From: Floats{4}, To: Floats{6}, Labels: []string{"s"}},
		SpanY{From: 1, To: 1.5, Label: "y"},
	}}
	want := mustRender(t, c)
	done := make(chan []byte)
	for range 8 {
		go func() {
			b, _ := c.Render()
			done <- b
		}()
	}
	for range 8 {
		if got := <-done; !bytes.Equal(got, want) {
			t.Error("concurrent renders differ")
		}
	}
}

// annotWithClass returns m with its Class set to class when m is a RuleX,
// SpanX, SpanY or Shape (see withClass for the data marks), and m
// otherwise.
func annotWithClass(m Mark, class string) Mark {
	switch m := m.(type) {
	case RuleX:
		m.Class = class
		return m
	case SpanX:
		m.Class = class
		return m
	case SpanY:
		m.Class = class
		return m
	case Shape:
		m.Class = class
		return m
	}
	return m
}
