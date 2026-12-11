package plot

import (
	"bytes"
	"math"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// checkTickChart renders c and checks that the chart is well-formed and
// that it and its table meet the spec (an axis whose CategoryFormat
// blanks some or all bands among them).
func checkTickChart(t *testing.T, c *Chart) {
	t.Helper()
	out := mustRender(t, c)
	checkSVG(t, out)
	table, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	assertSpec(t, t.Name(), out, []byte(table))
}

// stripXAxis returns svg without its g.hp-axis-x group.
func stripXAxis(tb testing.TB, svg string) string {
	tb.Helper()
	i := strings.Index(svg, `<g class="hp-axis hp-axis-x"`)
	if i < 0 {
		tb.Fatalf("no x axis in\n%s", svg)
	}
	j := strings.Index(svg[i:], "</g>")
	return svg[:i] + svg[i+j+len("</g>"):]
}

var tickText = regexp.MustCompile(`<text class="hp-tick"[^>]*>([^<]*)</text>`)

// xTickTexts returns the text of the x tick labels in svg.
func xTickTexts(tb testing.TB, svg string) []string {
	tb.Helper()
	i := strings.Index(svg, `<g class="hp-axis hp-axis-x"`)
	if i < 0 {
		tb.Fatalf("no x axis in\n%s", svg)
	}
	axis := svg[i : i+strings.Index(svg[i:], "</g>")]
	var out []string
	for _, m := range tickText.FindAllStringSubmatch(axis, -1) {
		out = append(out, m[1])
	}
	return out
}

func labelTexts(ts []tickLabel) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.text
	}
	return out
}

// checkXTicks asserts that p's x tick labels are in order, inside the
// content box, and clear of each other by the label gap.
func checkXTicks(t *testing.T, p *plan) {
	t.Helper()
	gap := math.Max(minLabelGap, p.fTick)
	for j, tk := range p.xTicks {
		x0, x1 := tk.extent()
		if x0 < p.cl-0.01 || x1 > p.cr+0.01 {
			t.Errorf("label %q spans [%v, %v], outside [%v, %v]", tk.text, x0, x1, p.cl, p.cr)
		}
		if j > 0 {
			if prev := p.xTicks[j-1]; prev.i >= tk.i || !clears(prev, tk, gap) {
				t.Errorf("labels %q and %q crowd or are out of order", prev.text, tk.text)
			}
		}
	}
}

// CategoryFormat changes the tick labels only: ids, row keys, titles,
// tooltips, the table and the description keep the full category.
func TestCategoryFormatKeepsTheKey(t *testing.T) {
	cats := Categories{"Backhand", "Deflection", "Wrap-around", "Wrist", "Slap"}
	short := func(c string) string {
		switch c {
		case "Backhand":
			return "Bkhd"
		case "Deflection":
			return "Defl"
		case "Wrist":
			return "" // no label
		}
		return strings.ToUpper(c)
	}
	five := []float64{3, 5, 2, 8, 4}
	tests := []struct {
		name  string
		marks []Mark
	}{
		{"bars", []Mark{
			Bar{Name: "goals", X: cats, Y: five},
			Bar{Name: "shots", X: cats, Y: []float64{9, 7, 6, 12, 10}},
			RuleX{X: Categories{"Deflection"}, Labels: []string{"Deflection rule"}},
		}},
		{"waterfall", []Mark{Waterfall{Name: "net", X: cats, Y: five, Totals: []bool{false, false, false, false, true}}}},
		{"box", []Mark{Box{Name: "speed", X: cats, Samples: [][]float64{{1, 2, 3}, {2, 3, 4}, {3, 4, 5}, {1, 5, 9}, {2, 2, 2}}}}},
		{"candle", []Mark{Candle{
			Name: "range", X: cats,
			Open: []float64{1, 2, 3, 4, 5}, High: []float64{6, 7, 8, 9, 10},
			Low: []float64{0, 1, 2, 3, 4}, Close: []float64{5, 4, 3, 6, 7},
		}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plain := &Chart{ID: "c", Title: "Shots", Width: 480, Height: 240, Marks: tt.marks}
			formatted := *plain
			formatted.X.CategoryFormat = short
			a, b := string(mustRender(t, plain)), string(mustRender(t, &formatted))
			checkSVG(t, []byte(b))
			if stripXAxis(t, a) != stripXAxis(t, b) {
				t.Errorf("CategoryFormat changed output outside the x axis:\n%s\n%s", a, b)
			}
			want := []string{"Bkhd", "Defl", "WRAP-AROUND", "SLAP"}
			if got := xTickTexts(t, b); !slices.Equal(got, want) {
				t.Errorf("tick labels %q, want %q", got, want)
			}
			// What stayed equal names the full categories: the tooltip
			// metadata (row keys and headings), the titles and the
			// description.
			rest := stripXAxis(t, b)
			_, tips, _ := strings.Cut(rest, `<metadata class="hp-tips"`)
			tips, _, _ = strings.Cut(tips, "</metadata>")
			_, desc, _ := strings.Cut(rest, "<desc")
			desc, _, _ = strings.Cut(desc, "</desc>")
			for _, c := range []string{"Backhand", "Wrist"} {
				if !strings.Contains(tips, `"`+c+`"`) {
					t.Errorf("tooltip metadata lacks %q:\n%s", c, tips)
				}
				if !regexp.MustCompile(`<title>[^<]*` + c).MatchString(rest) {
					t.Errorf("no <title> names %q", c)
				}
			}
			if !strings.Contains(desc, "Backhand") {
				t.Errorf("description %q lacks the first category", desc)
			}
			ta, err := plain.Table()
			if err != nil {
				t.Fatal(err)
			}
			tb, err := formatted.Table()
			if err != nil {
				t.Fatal(err)
			}
			if ta != tb {
				t.Errorf("CategoryFormat changed the table:\n%s\n%s", ta, tb)
			}
		})
	}
}

func TestCategoryFormat(t *testing.T) {
	shots := Categories{"Wrist", "Snap", "Slap", "Backhand", "Tip-in", "Deflection", "Wrap-around", "Bat"}
	// At 366 with Tick 12 the step is 41.1 px and the gap 12 px, so
	// "Bkhd" (28.4 px) beside "Tip-in" (31.2 px) would still collide.
	abbrev := map[string]string{"Backhand": "Bkhd", "Tip-in": "Tip", "Deflection": "Defl", "Wrap-around": "Wrap"}
	short := func(c string) string {
		if s, ok := abbrev[c]; ok {
			return s
		}
		return c
	}
	distances := Categories{"0–10 ft", "10–20 ft", "20–30 ft", "30–40 ft", "40–50 ft", "50–60 ft", "60–70 ft", "70–80 ft"}
	tests := []struct {
		name   string
		width  float64
		cats   Categories
		format func(string) string
		hide   bool
		want   []string // nil: only check spacing
	}{
		// At 366 the step less the gap is under 40 px, so the long
		// names thin the axis to every second band.
		{"nil thins", 366, shots, nil, false, []string{"Wrist", "Slap", "Tip-in", "Wrap-around"}},
		{"short names fit", 366, shots, short, false, []string{"Wrist", "Snap", "Slap", "Bkhd", "Tip", "Defl", "Wrap", "Bat"}},
		{"identity is nil", 366, shots, func(c string) string { return c }, false, []string{"Wrist", "Slap", "Tip-in", "Wrap-around"}},
		// Blank bands leave their room to their neighbors, which then fit whole.
		{"every other blank", 366, distances, func(c string) string {
			if strings.HasPrefix(c, "1") || strings.HasPrefix(c, "3") || strings.HasPrefix(c, "5") || strings.HasPrefix(c, "7") {
				return ""
			}
			return c
		}, false, []string{"0–10 ft", "20–30 ft", "40–50 ft", "60–70 ft"}},
		{"all blank", 366, shots, func(string) string { return "" }, false, []string{}},
		{"shared text", 366, Categories{"a", "b", "c"}, func(string) string { return "10:48" }, false, []string{"10:48", "10:48", "10:48"}},
		{"invalid UTF-8", 366, Categories{"a", "b"}, func(c string) string { return c + "\xff" }, false, []string{"a�", "b�"}},
		// Wide labels are still truncated to their band.
		{"truncated", 480, Categories{"a", "b", "c"}, func(c string) string { return strings.Repeat(c, 80) }, false, nil},
		{"hidden", 366, shots, short, true, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []string
			format := tt.format
			if format != nil {
				format = func(c string) string {
					calls = append(calls, c)
					return tt.format(c)
				}
			}
			c := &Chart{
				ID: "s", Width: tt.width, Height: 220, TypeSizes: TypeSizes{Tick: 12},
				X:     Axis{CategoryFormat: format, Hide: tt.hide},
				Marks: []Mark{Bar{X: tt.cats, Y: make([]float64, len(tt.cats))}},
			}
			p, err := newPlan(c)
			if err != nil {
				t.Fatal(err)
			}
			checkXTicks(t, p)
			got := labelTexts(p.xTicks)
			if tt.want != nil && !slices.Equal(got, tt.want) {
				t.Errorf("tick labels %q, want %q", got, tt.want)
			}
			if tt.want == nil {
				for _, l := range got {
					if !strings.HasSuffix(l, "…") {
						t.Errorf("label %q is not truncated", l)
					}
				}
			}
			switch {
			case format == nil:
			case tt.hide:
				if len(calls) != 0 {
					t.Errorf("CategoryFormat was called %d times with X.Hide", len(calls))
				}
			case !slices.Equal(calls, []string(tt.cats)):
				// Once per category, in order, though layout ran twice.
				t.Errorf("CategoryFormat called with %q, want %q", calls, tt.cats)
			}
			checkTickChart(t, c)
		})
	}
}

// game returns the categories of a game's timeline: each goal's period
// and time, with "End P1", "End P2" and "End P3" after each period's.
func game() Categories {
	var cats Categories
	goals := [][]string{{"03:12", "07:45", "11:02", "15:30", "18:59"}, {"02:10", "05:44", "09:09", "13:13"}, {"01:01", "04:40", "08:08", "12:21", "16:16", "19:40"}}
	for p, ts := range goals {
		n := string(rune('1' + p))
		for _, tm := range ts {
			cats = append(cats, "P"+n+" "+tm)
		}
		cats = append(cats, "End P"+n)
	}
	return cats
}

func TestKeepTick(t *testing.T) {
	cats := game()
	isEnd := func(c string) bool { return strings.HasPrefix(c, "End ") }
	ends := []string{"End P1", "End P2", "End P3"}
	tests := []struct {
		name   string
		width  float64
		cats   Categories
		keep   func(string) bool
		format func(string) string
		must   []string // labels that must be drawn
		want   []string // nil: no exact expectation
	}{
		{"period ends", 366, cats, isEnd, nil, ends, nil},
		{"period ends at 640", 640, cats, isEnd, nil, ends, nil},
		{"both ends of the axis", 366, cats, func(c string) bool { return c == cats[0] || c == cats[len(cats)-1] }, nil, []string{cats[0], "End P3"}, nil},
		// Every label kept: they collide, so the later wins: from the
		// last label leftwards, each that clears the last drawn.
		{"all kept", 366, cats, func(string) bool { return true }, nil, nil, []string{"P1 07:45", "End P1", "P2 13:13", "P3 08:08", "End P3"}},
		{"none kept", 366, cats, func(string) bool { return false }, nil, nil, labelsOf(t, 366, cats, nil, nil)},
		// Labels that fit are all drawn.
		{"all fit", 640, Categories{"a", "End P1", "b"}, isEnd, nil, nil, []string{"a", "End P1", "b"}},
		// KeepTick sees the key, not the label.
		{"matched by key", 366, cats, isEnd, func(c string) string {
			if isEnd(c) {
				return "■" + c[4:]
			}
			return c[3:]
		}, []string{"■P1", "■P2", "■P3"}, nil},
		// The second period's labels are all kept and collide: the last
		// wins.
		{"kept collide", 366, cats, func(c string) bool { return strings.HasPrefix(c, "P2 ") }, nil, []string{"P2 13:13"}, nil},
		{"blank kept band", 366, cats, isEnd, func(c string) string {
			if c == "End P2" {
				return ""
			}
			return c
		}, []string{"End P1", "End P3"}, nil},
		{"hidden", 366, cats, isEnd, nil, nil, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []string
			keep := func(c string) bool {
				calls = append(calls, c)
				return tt.keep(c)
			}
			c := &Chart{
				ID: "g", Width: tt.width, Height: 220, TypeSizes: TypeSizes{Tick: 12},
				X:     Axis{KeepTick: keep, CategoryFormat: tt.format, Hide: tt.name == "hidden"},
				Marks: []Mark{Bar{X: tt.cats, Y: make([]float64, len(tt.cats))}},
			}
			p, err := newPlan(c)
			if err != nil {
				t.Fatal(err)
			}
			checkXTicks(t, p)
			got := labelTexts(p.xTicks)
			for _, m := range tt.must {
				if !slices.Contains(got, m) {
					t.Errorf("labels %q lack kept %q", got, m)
				}
			}
			if tt.want != nil && !slices.Equal(got, tt.want) {
				t.Errorf("labels %q, want %q", got, tt.want)
			}
			if tt.want == nil && len(got) <= len(tt.must) {
				t.Errorf("labels %q: no unkept label drawn", got)
			}
			if c.X.Hide {
				if len(calls) != 0 {
					t.Errorf("KeepTick was called %d times with X.Hide", len(calls))
				}
			} else if !slices.Equal(calls, []string(tt.cats)) {
				t.Errorf("KeepTick called with %q, want each category once", calls)
			}
			checkTickChart(t, c)
		})
	}
}

// labelsOf returns the x tick labels of a bar chart of cats.
func labelsOf(t *testing.T, width float64, cats Categories, keep func(string) bool, format func(string) string) []string {
	t.Helper()
	p, err := newPlan(&Chart{
		ID: "g", Width: width, Height: 220, TypeSizes: TypeSizes{Tick: 12},
		X:     Axis{KeepTick: keep, CategoryFormat: format},
		Marks: []Mark{Bar{X: cats, Y: make([]float64, len(cats))}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return labelTexts(p.xTicks)
}

// leadGame returns categories shaped like Puckdelta's lead chart in its
// request #7, on made-up keys (the request gives the geometry, not the
// categories): ten goals and four period ends, 14 bands, the last two
// ends adjacent. At 366 px with Tick 12 its bands are about 23.5 px
// apart, and v0.11.0 drew "P1" and "P3" of the kept ends, as reported.
func leadGame() Categories {
	return Categories{
		"WPG 15:55", "UTA 18:02", "End P1",
		"UTA 04:12", "WPG 09:30", "WPG 16:44", "End P2",
		"UTA 01:20", "WPG 03:03", "UTA 07:57", "WPG 11:11", "UTA 14:41", "End P3",
		"End OT",
	}
}

// leadFormat is a CategoryFormat for leadGame like Puckdelta's: a
// goal's time, or the period of a period end ("P1", …, "OT").
func leadFormat(c string) string {
	if p, ok := strings.CutPrefix(c, "End "); ok {
		return p
	}
	return c[4:]
}

func leadIsEnd(c string) bool { return strings.HasPrefix(c, "End ") }

// TestKeepTickPuckdelta is Puckdelta's request #7: of the four kept
// period ends only P3 and OT collide, so only P3 (the earlier) drops;
// P1 and P2, which collide with no kept label, are drawn.
func TestKeepTickPuckdelta(t *testing.T) {
	c := &Chart{
		ID: "lead", Width: 366, Height: 220, TypeSizes: TypeSizes{Tick: 12},
		X:     Axis{CategoryFormat: leadFormat, KeepTick: leadIsEnd},
		Marks: []Mark{Bar{X: leadGame(), Y: make([]float64, len(leadGame()))}},
	}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	checkXTicks(t, p)
	// The setting the request reports: P3 and OT about 23.5 px apart,
	// closer than their half widths and the gap.
	step := p.x.band.Step()
	if math.Abs(step-23.5) > 0.5 {
		t.Errorf("band step %v, want about 23.5", step)
	}
	// And P3 and OT are the only kept labels that collide.
	var ends []tickLabel
	for _, tk := range p.anchorTicks(p.xTickLabels()) {
		if p.catKeep[tk.i] {
			ends = append(ends, tk)
		}
	}
	gap := math.Max(minLabelGap, p.fTick)
	var pairs []string
	for i := range ends {
		for j := i + 1; j < len(ends); j++ {
			if !clears(ends[i], ends[j], gap) {
				pairs = append(pairs, ends[i].text+"-"+ends[j].text)
			}
		}
	}
	if !slices.Equal(pairs, []string{"P3-OT"}) {
		t.Errorf("kept labels colliding: %q, want only P3-OT", pairs)
	}
	got := labelTexts(p.xTicks)
	for _, m := range []string{"P1", "P2", "OT"} {
		if !slices.Contains(got, m) {
			t.Errorf("labels %q lack kept %q", got, m)
		}
	}
	if slices.Contains(got, "P3") {
		t.Errorf("labels %q draw P3, which collides with the later OT", got)
	}
	t.Logf("labels %q", got)
	checkTickChart(t, c)
}

// A KeepTick that keeps nothing, or keeps labels that fit anyway,
// changes no byte.
func TestKeepTickUnusedIsIdentical(t *testing.T) {
	for _, tc := range []struct {
		width float64
		cats  Categories
	}{{366, game()}, {640, Categories{"a", "End P1", "b"}}} {
		plain := &Chart{ID: "g", Width: tc.width, Marks: []Mark{Bar{X: tc.cats, Y: make([]float64, len(tc.cats))}}}
		kept := *plain
		kept.X.KeepTick = func(c string) bool { return tc.width > 400 && strings.HasPrefix(c, "End ") }
		if a, b := mustRender(t, plain), mustRender(t, &kept); !bytes.Equal(a, b) {
			t.Errorf("at %v: KeepTick changed the output:\n%s\n%s", tc.width, a, b)
		}
	}
}

// The truncate-or-thin trial asks whether every label fits, where
// KeepTick changes nothing: across widths, a chart truncates its labels
// with KeepTick set exactly when it does without, and where every band
// keeps a label (whole or truncated) the output is the same byte for
// byte. Where labels are thinned, every kept label that collides with no
// other kept label is drawn. (On narrower charts the 158 px long names
// are drawn past the chart's edge, kept or not, which checkXTicks
// rejects; see the Roadmap.)
func TestKeepTickTruncateTrial(t *testing.T) {
	keepEvery3 := func(cats Categories) func(string) bool {
		return func(c string) bool { return slices.Index(cats, c)%3 == 1 }
	}
	sets := []Categories{longNames(6), game(), leadGame(), shotTypes}
	var truncated, thinned int
	for _, cats := range sets {
		for width := 240.0; width <= 960; width += 20 {
			plain := &Chart{ID: "g", Width: width, Height: 220, TypeSizes: TypeSizes{Tick: 12}, Marks: []Mark{Bar{X: cats, Y: make([]float64, len(cats))}}}
			kept := *plain
			kept.X.KeepTick = keepEvery3(cats)
			a, b := mustRender(t, plain), mustRender(t, &kept)
			ta, tb := xTickTexts(t, string(a)), xTickTexts(t, string(b))
			cut := func(ts []string) bool { return strings.Contains(strings.Join(ts, " "), "…") && len(ts) == len(cats) }
			if cut(ta) != cut(tb) {
				t.Errorf("%d bands at %v: truncated %v without KeepTick, %v with", len(cats), width, cut(ta), cut(tb))
			}
			if cut(tb) {
				truncated++
			}
			if len(tb) < len(cats) {
				thinned++
			}
			if len(ta) == len(cats) && !bytes.Equal(a, b) {
				t.Errorf("%d bands at %v: every band labeled, but KeepTick changed the output:\n%q\n%q", len(cats), width, ta, tb)
			}
			p, err := newPlan(&kept)
			if err != nil {
				t.Fatal(err)
			}
			checkXTicks(t, p)
			if len(p.xTicks) == len(cats) {
				continue
			}
			// The kept labels as thinKeep sees them, and those that
			// collide with no other.
			var ks []tickLabel
			for _, tk := range p.anchorTicks(p.xTickLabels()) {
				if p.catKeep[tk.i] {
					ks = append(ks, tk)
				}
			}
			gap := math.Max(minLabelGap, p.fTick)
			for i, k := range ks {
				alone := true
				for j, o := range ks {
					if j < i && !clears(o, k, gap) || j > i && !clears(k, o, gap) {
						alone = false
					}
				}
				if alone && !slices.ContainsFunc(p.xTicks, func(d tickLabel) bool { return d.i == k.i }) {
					t.Errorf("%d bands at %v: kept %q collides with no kept label but is not drawn", len(cats), width, k.text)
				}
			}
		}
	}
	if truncated == 0 || thinned == 0 {
		t.Errorf("%d charts truncated and %d thinned: the sweep misses a case", truncated, thinned)
	}
}

// synthLabels returns n labels of width w, centered every 10 px.
func synthLabels(n int, w float64) []tickLabel {
	ts := make([]tickLabel, n)
	for i := range ts {
		ts[i] = tickLabel{v: float64(10 * i), text: string(rune('a' + i%26)), w: w, anchor: "middle", i: i}
	}
	return ts
}

func TestThinKeep(t *testing.T) {
	idx := func(ts []tickLabel) []int {
		out := make([]int, len(ts))
		for j, t := range ts {
			out[j] = t.i
		}
		return out
	}
	tests := []struct {
		name string
		n    int
		w    float64
		keep []int
		want []int
	}{
		// 15 px labels 10 px apart with a 6 px gap: every third fits.
		{"none kept is thin", 12, 15, nil, []int{0, 3, 6, 9}},
		// Labels before a kept one are thinned up to it, and those after
		// start from the first that clears it.
		{"one kept", 12, 15, []int{4}, []int{0, 4, 7, 10}},
		{"both ends kept", 12, 15, []int{0, 11}, []int{0, 3, 6, 11}},
		// Where kept labels collide the later wins (see TestKeepClear);
		// the kept labels this drops stay dropped, and no unkept label
		// is drawn in their place unless it clears its drawn neighbors.
		{"kept collide", 12, 15, []int{0, 1, 2, 3}, []int{0, 3, 6, 9}},
		{"two kept collide", 3, 15, []int{0, 2}, []int{2}},
		{"one kept pair collides", 12, 15, []int{0, 5, 6, 11}, []int{0, 3, 6, 11}},
		{"all kept", 12, 15, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}, []int{2, 5, 8, 11}},
		// A run with room for one label draws it.
		{"one between", 7, 15, []int{0, 6}, []int{0, 3, 6}},
		// A run with no room draws nothing.
		{"no room", 5, 15, []int{0, 3}, []int{0, 3}},
		{"all fit", 4, 3, []int{1}, []int{0, 1, 2, 3}},
		{"one label", 1, 15, []int{0}, []int{0}},
		{"no labels", 0, 15, nil, []int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := synthLabels(tt.n, tt.w)
			keep := make([]bool, tt.n)
			for _, i := range tt.keep {
				keep[i] = true
			}
			got, _ := thinKeep(slices.Clone(ts), keep, 6)
			if g := idx(got); !slices.Equal(g, tt.want) {
				t.Errorf("kept %v of %d: drew %v, want %v", tt.keep, tt.n, g, tt.want)
			}
			if tt.keep == nil {
				if g, w := idx(got), idx(thin(slices.Clone(ts), 6)); !slices.Equal(g, w) {
					t.Errorf("no keeps: drew %v, thin draws %v", g, w)
				}
			}
		})
	}
}

// TestKeepClear checks how kept labels that collide are resolved: the
// later wins, and a kept label that collides with no other is drawn.
func TestKeepClear(t *testing.T) {
	// 15 px labels 10 px apart with a 6 px gap: labels clear each other
	// three or more apart.
	tests := []struct {
		name string
		keep []int
		want []int
	}{
		{"no labels", nil, nil},
		{"one label", []int{4}, []int{4}},
		{"no collisions", []int{0, 3, 7, 11}, []int{0, 3, 7, 11}},
		// Puckdelta's P1, P2, P3 and OT: only the last two collide.
		{"one pair", []int{0, 4, 8, 9}, []int{0, 4, 9}},
		{"one pair first", []int{0, 1, 5, 9}, []int{1, 5, 9}},
		{"one pair last", []int{0, 4, 10, 11}, []int{0, 4, 11}},
		// 2 collides with 4, which collides with 6, but 2 clears 6.
		{"chain of 3", []int{2, 4, 6}, []int{2, 6}},
		{"chain of 3 among others", []int{0, 5, 7, 9}, []int{0, 5, 9}},
		// 9 loses to 11, so 7 is drawn, and 5 loses to it.
		{"chain of 4", []int{0, 5, 7, 9, 11}, []int{0, 7, 11}},
		{"all collide", []int{3, 4, 5}, []int{5}},
		{"every label", []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}, []int{2, 5, 8, 11}},
	}
	all := synthLabels(12, 15)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var kept []tickLabel
			for _, i := range tt.keep {
				kept = append(kept, all[i])
			}
			got, work := keepClear(kept, 6)
			idx := []int(nil)
			for _, l := range got {
				idx = append(idx, l.i)
			}
			if !slices.Equal(idx, tt.want) {
				t.Errorf("kept %v: drew %v, want %v", tt.keep, idx, tt.want)
			}
			if want := max(len(tt.keep)-1, 0); work != want {
				t.Errorf("kept %v: %d comparisons, want %d", tt.keep, work, want)
			}
		})
	}
}

// TestKeepClearRule checks keepClear's promises on random labels of
// mixed widths, against every pair: what it draws is in order and clear,
// the last kept label is drawn, and so is every kept label that
// collides with no other.
func TestKeepClearRule(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 11))
	for range 2000 {
		n := 1 + r.IntN(12)
		kept := make([]tickLabel, n)
		v := 0.0
		for i := range kept {
			v += 1 + r.Float64()*40
			kept[i] = tickLabel{v: v, w: 2 + r.Float64()*40, anchor: "middle", i: i}
		}
		in := slices.Clone(kept)
		got, _ := keepClear(kept, 6)
		alone := func(i int) bool {
			for j := range in {
				if j < i && !clears(in[j], in[i], 6) || j > i && !clears(in[i], in[j], 6) {
					return false
				}
			}
			return true
		}
		drawn := make([]bool, n)
		for j, l := range got {
			drawn[l.i] = true
			if j > 0 && (got[j-1].i >= l.i || !clears(got[j-1], l, 6)) {
				t.Fatalf("labels %v: drew %d after %d", in, l.i, got[j-1].i)
			}
		}
		if !drawn[n-1] {
			t.Fatalf("labels %v: the last is not drawn", in)
		}
		for i := range in {
			if alone(i) && !drawn[i] {
				t.Fatalf("labels %v: %d collides with none but is not drawn", in, i)
			}
		}
	}
}

// TestThinKeepWork guards thinKeep against quadratic time, as
// TestDotLabelPlacementWork does label placement: the plot package caps
// no category count, so it counts the label pairs compared for 10,000
// labels rather than timing them.
func TestThinKeepWork(t *testing.T) {
	const n = 10_000
	every := func(k int) func(int) bool { return func(i int) bool { return i%k == 0 } }
	none := func(int) bool { return false }
	tests := []struct {
		name  string
		w     float64
		tail  int // how many labels at the end are tailW wide
		tailW float64
		keep  func(int) bool
	}{
		{"every 50th kept", 15, 0, 0, every(50)},
		{"all kept", 15, 0, 0, every(1)},
		{"one kept", 15, 0, 0, func(i int) bool { return i == n/2 }},
		{"kept neighbors collide", 15, 0, 0, func(i int) bool { return i%50 < 2 }},
		{"none kept", 15, 0, 0, none},
		// Labels that fit until the last, so a k that reaches it fails
		// only at the end of its run.
		{"wide last label", 3, 1, 20_000, none},
		{"wide last label, one kept", 3, 1, 20_000, func(i int) bool { return i == 1 }},
		// A wide tail: every k up to about 1,500 fails only there, so
		// scanning every label of the run for each k would make over 10
		// million comparisons.
		{"wide tail, one kept", 3, 1000, 30_000, func(i int) bool { return i == 1 }},
		{"wide labels", 400, 0, 0, every(50)},
	}
	bound := 4 * n * math.Log2(n)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := synthLabels(n, tt.w)
			for i := n - tt.tail; i < n; i++ {
				ts[i].w = tt.tailW
			}
			keep := make([]bool, n)
			for i := range keep {
				keep[i] = tt.keep(i)
			}
			got, work := thinKeep(ts, keep, 6)
			if len(got) == 0 {
				t.Fatal("no labels drawn")
			}
			if float64(work) > bound {
				t.Errorf("%d label comparisons for %d labels, over %.0f", work, n, bound)
			}
			t.Logf("%d label comparisons, %d labels drawn", work, len(got))
			for j := 1; j < len(got); j++ {
				if !clears(got[j-1], got[j], 6) {
					t.Fatalf("labels %d and %d crowd", got[j-1].i, got[j].i)
				}
			}
		})
	}
}
