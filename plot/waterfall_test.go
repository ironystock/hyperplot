package plot

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"testing"
)

// TestWaterfallErrors lists every error a Waterfall can cause. Each one
// starts with "hyperplot: " and names the mark by index, kind and name
// (markDesc).
func TestWaterfallErrors(t *testing.T) {
	steps := Categories{"a", "b", "c"}
	wf := Waterfall{Name: "w", X: steps, Y: []float64{1, 2, 3}}
	tests := []struct {
		name  string
		marks []Mark
		want  string
	}{
		{"length", []Mark{Waterfall{Name: "w", X: steps, Y: []float64{1}}}, `mark 0 (Waterfall "w"): X has 3 values but Y has 1`},
		{"nil X with Y", []Mark{Waterfall{Y: []float64{1}}}, "mark 0 (Waterfall): X has 0 values but Y has 1"},
		{"totals length", []Mark{Waterfall{Name: "w", X: steps, Y: []float64{1, 2, 3}, Totals: []bool{true}}}, `mark 0 (Waterfall "w"): Totals has 1 values but X has 3`},
		{"headings length", []Mark{Waterfall{Name: "w", X: steps, Y: []float64{1, 2, 3}, Headings: []string{"x", ""}}}, `mark 0 (Waterfall "w"): Headings has 2 values but Y has 3`},
		{"duplicate step", []Mark{Waterfall{Name: "w", X: Categories{"a", "a"}, Y: []float64{1, 2}}}, `mark 0 (Waterfall "w"): category "a" appears more than once`},
		{"slot", []Mark{Waterfall{Name: "w", X: steps, Y: []float64{1, 2, 3}, Slot: 9}}, `mark 0 (Waterfall "w"): Slot 9 is outside 1–8`},
		{"two waterfalls", []Mark{wf, Waterfall{Name: "v", X: steps, Y: []float64{1, 2, 3}}}, `mark 1 (Waterfall "v"): a chart holds at most one Waterfall`},
		{"line after", []Mark{wf, Line{Name: "p50", X: steps, Y: []float64{1, 2, 3}}}, `mark 1 (Line "p50") cannot share a chart with mark 0 (Waterfall "w"): a Waterfall shares a chart only with annotations`},
		{"bar before", []Mark{Bar{Name: "b", X: steps, Y: []float64{1, 2, 3}}, &wf}, `mark 1 (Waterfall "w") cannot share a chart with mark 0 (Bar "b")`},
		{"dot on another axis", []Mark{Dot{Name: "d", X: Floats{1}, Y: []float64{1}}, wf}, `mark 1 (Waterfall "w") has Categories x values but mark 0 (Dot "d") has Floats`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Chart{Marks: tt.marks}
			_, err := c.Render()
			if err == nil {
				t.Fatalf("Render succeeded, want %q", tt.want)
			}
			if !strings.HasPrefix(err.Error(), "hyperplot: mark ") || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q, want it to start with hyperplot: mark and contain %q", err, tt.want)
			}
			if _, terr := c.Table(); terr == nil || terr.Error() != err.Error() {
				t.Errorf("Table error %v, want Render's %v", terr, err)
			}
		})
	}
	// Annotations may join a waterfall, and so may an empty one.
	for _, marks := range [][]Mark{{RuleY{Y: 1}, wf}, {Waterfall{}}} {
		if _, err := (&Chart{Marks: marks}).Render(); err != nil {
			t.Errorf("%v: %v", marks, err)
		}
	}
}

// TestWaterfallEdges checks the running totals: changes float from the
// total before them, totals stand on zero (adding an opening balance),
// and a missing change or an overflowing total skips the step without
// moving the total. Chart.Stack is ignored.
func TestWaterfallEdges(t *testing.T) {
	inf := math.Inf(1)
	for _, stack := range []bool{false, true} {
		c := &Chart{Stack: stack, Marks: []Mark{Waterfall{
			X:      Categories{"open", "up", "down", "gap", "sub", "huge", "zero", "end"},
			Y:      []float64{100, 30, -20, nan, inf, 2e300, 0, 5},
			Totals: []bool{true, false, false, false, true, false, false, true},
		}}}
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		s := p.series[0]
		wantLo := []float64{0, 100, 130, nan, 0, nan, 110, 0}
		wantHi := []float64{100, 130, 110, nan, 110, nan, 110, 115}
		wantTotal := []float64{100, 130, 110, nan, 110, nan, 110, 115}
		for i := range s.y {
			if !same(s.lo[i], wantLo[i]) || !same(s.hi[i], wantHi[i]) || !same(s.total[i], wantTotal[i]) {
				t.Errorf("stack %v step %d: lo %v hi %v total %v, want %v %v %v", stack, i, s.lo[i], s.hi[i], s.total[i], wantLo[i], wantHi[i], wantTotal[i])
			}
		}
		if got := []string{s.stepClass(0), s.stepClass(1), s.stepClass(2), s.stepClass(6), s.stepClass(7)}; strings.Join(got, " ") != "hp-total hp-up hp-down hp-up hp-total" {
			t.Errorf("classes %v", got)
		}
	}
	// A step whose total would pass ±1e300 is skipped.
	p, err := newPlan(&Chart{Marks: []Mark{Waterfall{X: Categories{"a", "b", "c"}, Y: []float64{1e300, 1e300, -5}}}})
	if err != nil {
		t.Fatal(err)
	}
	if s := p.series[0]; !same(s.total[1], nan) || s.total[2] != 1e300-5 {
		t.Errorf("totals %v, want the second step skipped", s.total)
	}
}

// TestWaterfallParts checks the values in parts (docs/design/new-marks.md
// §4.2) in tooltips, native titles and the table, which all agree.
func TestWaterfallParts(t *testing.T) {
	c := &Chart{
		ID: "w", Y: Axis{Unit: " ms"},
		Marks: []Mark{Waterfall{
			Name: "Cash", X: Categories{"Open", "In", "Out", "Gap", "Close"},
			Y: []float64{100, 30, -20, nan, nan}, Totals: []bool{true, false, false, false, true},
		}},
	}
	out := string(mustRender(t, c))
	for _, want := range []string{
		`{"t":"Open","k":"Open","v":[[1,"Cash","Total 100 ms"]]}`,
		`{"t":"In","k":"In","v":[[1,"Cash","Change +30 ms; Total 130 ms"]]}`,
		`{"t":"Out","k":"Out","v":[[1,"Cash","Change −20 ms; Total 110 ms"]]}`,
		`{"t":"Gap","k":"Gap","v":[[1,"Cash","–"]]}`,
		`{"t":"Close","k":"Close","v":[[1,"Cash","Total 110 ms"]]}`,
		`<title>Cash · Out: Change −20 ms; Total 110 ms</title>`,
		`class="hp-bar hp-up"`, `class="hp-bar hp-down"`, `class="hp-bar hp-total"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("chart lacks %s", want)
		}
	}
	if n := strings.Count(out, `class="hp-link"`); n != 3 {
		t.Errorf("%d links, want 3 (the last across the skipped step)", n)
	}
	table, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<thead><tr><th scope="col">Step</th><th scope="col" data-hp-part="Change">Change</th><th scope="col" data-hp-part="Total">Total</th></tr></thead>`,
		`<th scope="row">In</th><td>+30 ms</td><td>130 ms</td>`,
		`<th scope="row">Gap</th><td>` + missingCell + `</td><td>` + missingCell + `</td>`,
		`<th scope="row">Close</th><td>` + missingCell + `</td><td>110 ms</td>`,
	} {
		if !strings.Contains(string(table), want) {
			t.Errorf("table lacks %s\n%s", want, table)
		}
	}
	assertSpec(t, "waterfall", []byte(out), []byte(table))
}

func TestJoinParts(t *testing.T) {
	tests := []struct {
		labels, values []string
		want           string
	}{
		{[]string{"Change", "Total"}, []string{"+12", "140"}, "Change +12; Total 140"},
		{[]string{"Change", "Total"}, []string{"", "140"}, "Total 140"},
		{[]string{"Change", "Total"}, []string{"", ""}, "–"},
		{[]string{"", "Share"}, []string{"$450K", "45%"}, "$450K; Share 45%"},
		{[]string{"", "Share"}, []string{"", "45%"}, "Share 45%"},
		{nil, nil, "–"},
	}
	for _, tt := range tests {
		if got := joinParts(tt.labels, tt.values); got != tt.want {
			t.Errorf("joinParts(%q, %q) = %q, want %q", tt.labels, tt.values, got, tt.want)
		}
		has := make([]bool, len(tt.values)) // the renderer writes an empty part as missing
		for i, v := range tt.values {
			has[i] = v != ""
		}
		if got := specJoin(tt.labels, tt.values, has); got != tt.want {
			t.Errorf("specJoin(%q, %q) = %q, want %q", tt.labels, tt.values, got, tt.want)
		}
	}
}

// TestWaterfallEdgeCases renders the edge cases of §5.1: empty, all
// missing, one step, a formatter that writes a dash, and the description.
func TestWaterfallEdgeCases(t *testing.T) {
	dash := func(float64) string { return "–" }
	tests := []struct {
		name string
		c    *Chart
		desc string
	}{
		{"empty", &Chart{ID: "e", Marks: []Mark{Waterfall{Name: "w"}}}, "Waterfall chart of w. No data."},
		{
			"all missing", &Chart{ID: "m", Marks: []Mark{Waterfall{X: Categories{"a", "b"}, Y: []float64{nan, nan}}}},
			"Waterfall chart of Series 1 over 2 steps, from a to b. No data.",
		},
		{
			// A subtotal of no data is not data: nothing is drawn.
			"all missing with totals", &Chart{ID: "mt", Marks: []Mark{Waterfall{
				Name: "w", X: Categories{"a", "b", "c"}, Y: []float64{nan, nan, nan}, Totals: []bool{true, false, true},
			}}},
			"Waterfall chart of w over 3 steps, from a to c. No data.",
		},
		{
			"one step", &Chart{ID: "o", Marks: []Mark{Waterfall{Name: "w", X: Categories{"a"}, Y: []float64{-4}}}},
			"Waterfall chart of w over 1 step, a. Running total −4; change −4. Y axis ",
		},
		{
			"only totals", &Chart{ID: "t", Marks: []Mark{Waterfall{Name: "w", X: Categories{"a", "b"}, Y: []float64{3, 4}, Totals: []bool{true, true}}}},
			"Waterfall chart of w over 2 steps, from a to b. Running total from 3 to 7. Y axis ",
		},
		{"dash formatter", &Chart{ID: "d", Y: Axis{Format: dash}, Marks: []Mark{Waterfall{Name: "w", X: Categories{"a", "b"}, Y: []float64{3, 4}}}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := mustRender(t, tt.c)
			table, err := tt.c.Table()
			if err != nil {
				t.Fatal(err)
			}
			assertSpec(t, tt.name, out, []byte(table))
			if tt.desc != "" && !bytes.Contains(out, []byte(">"+tt.desc)) {
				t.Errorf("description of\n%s\nwant %q", out, tt.desc)
			}
		})
	}
}

// TestWaterfallLabels checks that value labels are all or nothing: drawn
// at each bar's outer end when every one fits, and none when one does not.
func TestWaterfallLabels(t *testing.T) {
	c := &Chart{ID: "l", Width: 400, Height: 300, Y: Axis{Domain: [2]float64{-5, 15}}, Marks: []Mark{Waterfall{
		X: Categories{"a", "b", "c"}, Y: []float64{10, -4, nan}, Totals: []bool{false, false, true},
	}}}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	got := p.waterfallLabels(p.series[0])
	if len(got) != 3 || got[0].text != "+10" || got[1].text != "−4" || got[2].text != "6" {
		t.Fatalf("labels %+v", got)
	}
	s := p.series[0]
	if !(got[0].y < s.pyHi[0]) || !(got[1].y > s.pyHi[1]) || !(got[2].y < s.pyHi[2]) {
		t.Errorf("labels %+v are not outside their bars' ends", got)
	}
	// Narrow bands: one label that does not fit hides them all.
	c.Width = 60
	c.Marks = []Mark{Waterfall{X: Categories{"a", "b", "c"}, Y: []float64{10, -4, 123456}}}
	if p, err = newPlan(c); err != nil {
		t.Fatal(err)
	}
	if got := p.waterfallLabels(p.series[0]); got != nil {
		t.Errorf("labels %+v, want none", got)
	}
}

// TestWaterfallLegend checks that LegendShow explains the encoding with
// three keys, and that LegendAuto shows none for the single series.
func TestWaterfallLegend(t *testing.T) {
	marks := []Mark{Waterfall{Name: "w", X: Categories{"a", "b"}, Y: []float64{1, -1}, Slot: 4}}
	if out := mustRender(t, &Chart{ID: "a", Marks: marks}); bytes.Contains(out, []byte("hp-legend")) {
		t.Error("LegendAuto drew a legend")
	}
	out := string(mustRender(t, &Chart{ID: "s", Legend: LegendShow, Marks: marks}))
	for _, want := range []string{
		`<rect class="hp-key hp-s4 hp-up" x="0.75" y="`, `fill="none" stroke="currentColor" stroke-width="1.5"/>`,
		`<rect class="hp-key hp-s4 hp-down"`, `<rect class="hp-key hp-total"`,
		">Increase</text>", ">Decrease</text>", ">Total</text>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("legend lacks %s", want)
		}
	}
}

// TestSpecCheckParts makes sure the table checks of part columns (§3.8)
// are not vacuous: each mutation of a valid waterfall must be reported.
func TestSpecCheckParts(t *testing.T) {
	c := &Chart{ID: "w", Marks: []Mark{Waterfall{
		Name: "Cash", X: Categories{"Open", "In", "Gap", "Close"},
		Y: []float64{100, 30, nan, nan}, Totals: []bool{true, false, false, true},
	}}}
	good := mustRender(t, c)
	tb, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	table := string(tb)
	if v := checkSpec(good, []byte(table)); len(v) > 0 {
		t.Fatalf("valid waterfall reported: %v", v)
	}
	for _, m := range []struct{ name, from, to string }{
		{"part cell differs", `<td>+30</td>`, `<td>+31</td>`},
		{"part cell missing", `<td>+30</td>`, `<td>` + missingCell + `</td>`},
		{"part label differs", `data-hp-part="Change"`, `data-hp-part="Delta"`},
		{"part column without scope", `<th scope="col" data-hp-part="Total">`, `<th data-hp-part="Total">`},
		{"lost part column", `<th scope="col" data-hp-part="Total">`, `<th scope="col">`},
		{"extra cell", `<td>+30</td>`, `<td>+30</td><td>1</td>`},
		{"three head rows", `</thead>`, `<tr><th scope="col">x</th></tr><tr><th scope="col">y</th></tr></thead>`},
	} {
		if !strings.Contains(table, m.from) {
			t.Fatalf("%s: %q not in the table:\n%s", m.name, m.from, table)
		}
		if v := checkSpec(good, []byte(strings.Replace(table, m.from, m.to, 1))); len(v) == 0 {
			t.Errorf("%s: not reported", m.name)
		}
	}
	for _, m := range []struct{ name, from, to string }{
		{"dash inside a value", `"Change +30; Total 130"`, `"Change –; Total 130"`},
		{"value differs", `"Change +30; Total 130"`, `"Change +30; Total 131"`},
		{"link id", `id="w-l-`, `id="w-x-`},
	} {
		if !bytes.Contains(good, []byte(m.from)) {
			t.Fatalf("%s: %q not in the chart", m.name, m.from)
		}
		if v := checkSpec(bytes.Replace(good, []byte(m.from), []byte(m.to), 1), []byte(table)); len(v) == 0 {
			t.Errorf("%s: not reported", m.name)
		}
	}
	// One link's key emptied (only the first, so no id repeats).
	loc := regexp.MustCompile(`id="w-l-[0-9a-f]{8}"`).FindIndex(good)
	if loc == nil {
		t.Fatal("no link id in the chart")
	}
	bad := append(append(append([]byte(nil), good[:loc[0]]...), `id="w-l-"`...), good[loc[1]:]...)
	if v := checkSpec(bad, []byte(table)); !strings.Contains(strings.Join(v, "\n"), "link id") {
		t.Errorf("empty link key: not reported as a link id: %v", v)
	}
}

// TestPartsTableTwoSeries checks the two-row head that a table needs when
// more than one series has parts (§3.8), which no chart draws in this
// wave (a Waterfall is drawn alone): a plan of one waterfall is given a
// second, and the table it writes is checked against its own metadata.
func TestPartsTableTwoSeries(t *testing.T) {
	p, err := newPlan(&Chart{ID: "w", Marks: []Mark{Waterfall{
		Name: "A", X: Categories{"Open", "In", "Gap"}, Y: []float64{100, 30, nan}, Totals: []bool{true, false, false},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	b := *p.series[0]
	b.index, b.mark, b.slot, b.key, b.name, b.label = 1, 1, 2, "bkey", "B", "B"
	b.total = []float64{100, nan, nan}
	b.hi = []float64{100, nan, nan}
	p.series = append(p.series, &b)
	table := p.table()
	if !strings.Contains(table, `<thead><tr><th scope="col" rowspan="2">Step</th><th scope="colgroup" colspan="2">A</th><th scope="colgroup" colspan="2">B</th></tr>`+
		`<tr><th scope="col" data-hp-part="Change">Change</th><th scope="col" data-hp-part="Total">Total</th>`+
		`<th scope="col" data-hp-part="Change">Change</th><th scope="col" data-hp-part="Total">Total</th></tr></thead>`) {
		t.Fatalf("two-row head:\n%s", table)
	}
	var tips wireTipsPayload
	if err := json.Unmarshal(p.tipsJSON(nil), &tips); err != nil {
		t.Fatal(err)
	}
	check := func(table string) specReport {
		var r specReport
		checkTable(&r, []byte(table), "w", tips, []int{1, 2}, []string{"A", "B"})
		return r
	}
	if v := check(table); len(v) > 0 {
		t.Fatalf("valid two-series table reported: %v\n%s", v, table)
	}
	for _, m := range []struct{ name, from, to string }{
		{"colgroup too wide", `colspan="2">B`, `colspan="3">B`},
		{"colgroup too narrow", `colspan="2">A`, `colspan="1">A`},
		{"row heading spans one row", `rowspan="2">Step`, `>Step`},
		{"second-series part differs", `<td>100</td></tr>`, `<td>101</td></tr>`},
	} {
		if !strings.Contains(table, m.from) {
			t.Fatalf("%s: %q not in the table:\n%s", m.name, m.from, table)
		}
		if v := check(strings.Replace(table, m.from, m.to, 1)); len(v) == 0 {
			t.Errorf("%s: not reported", m.name)
		}
	}
}
