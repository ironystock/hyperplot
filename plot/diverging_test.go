package plot

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var questions = Categories{"Quick service", "Friendly staff", "Fair prices", "Would return"}

// divergingChart draws five levels, or four without the neutral one, over
// categories whose shares add up to 100, to less and to more, with a zero
// and a missing value.
func divergingChart(horizontal, neutral bool) *Chart {
	c := &Chart{ID: "dv", Title: "Survey", Width: 480, Height: 300, Animate: true, Horizontal: horizontal, Y: Axis{Unit: "%"}}
	for i, l := range []struct {
		name string
		y    []float64
	}{
		{"Strongly disagree", []float64{5, 2, 20, 8}},
		{"Disagree", []float64{12, 6, 28, 0}},
		{"Neutral", []float64{15, 20, 0, 12}},
		{"Agree", []float64{40, 42, 40, nan}},
		{"Strongly agree", []float64{28, 10, 32, 32}},
	} {
		if i != 2 || neutral {
			c.Marks = append(c.Marks, Diverging{Name: l.name, X: questions, Y: l.y, Neutral: i == 2})
		}
	}
	return c
}

func TestDivergingErrors(t *testing.T) {
	ys := []float64{1, 2, 3}
	lvl := func(name string) Diverging { return Diverging{Name: name, X: regions, Y: ys} }
	mid := lvl("n")
	mid.Neutral = true
	with := func(edit func(*Diverging)) []Mark {
		m := lvl("b")
		edit(&m)
		return []Mark{lvl("a"), m}
	}
	var nine []Mark
	for i := range 9 {
		m := lvl(strconv.Itoa(i))
		m.Neutral = i == 4
		nine = append(nine, m)
	}
	const only = "a Diverging shares a chart only with other Diverging marks and annotations"
	chartErrors(t, []struct {
		name  string
		marks []Mark
		want  string
	}{
		{"one", []Mark{lvl("a")}, `mark 0 (Diverging "a"): a diverging bar chart needs 2 or more Diverging marks`},
		{"one neutral", []Mark{mid}, `mark 0 (Diverging "n"): a diverging bar chart needs 2 or more Diverging marks`},
		{"nine", nine, `too many series; at most 8 can be told apart by color, so fold the rest into an "Other" series or use small multiples (the chart has 9)`},
		{"neutral first", []Mark{mid, lvl("a"), lvl("b")}, `mark 0 (Diverging "n"): Neutral is set on a mark that is not the middle one`},
		{"neutral last", []Mark{RuleY{Y: 1}, lvl("a"), lvl("b"), mid}, `mark 3 (Diverging "n"): Neutral is set on a mark that is not the middle one`},
		{"neutral twice", []Mark{lvl("a"), mid, mid}, `mark 2 (Diverging "n"): Neutral is set on a mark that is not the middle one`},
		{"neutral of an even count", []Mark{lvl("a"), mid}, `mark 1 (Diverging "n"): Neutral is set, but 2 Diverging marks have no middle one`},
		{"no neutral", []Mark{lvl("a"), lvl("b"), lvl("c")}, `mark 1 (Diverging "b"): 3 Diverging marks without a Neutral middle; an odd count needs one`},
		{"length", with(func(m *Diverging) { m.Y = m.Y[:1] }), `mark 1 (Diverging "b"): X has 3 values but Y has 1`},
		{"repeated category", with(func(m *Diverging) { m.X = Categories{"a", "b", "a"} }), `mark 1 (Diverging "b"): category "a" appears more than once`},
		{"other categories", with(func(m *Diverging) { m.X = Categories{"South", "North", "West"} }), `mark 1 (Diverging "b"): X differs from mark 0's; Diverging marks share their categories`},
		{"class", with(func(m *Diverging) { m.Class = "hp-x" }), `mark 1 (Diverging "b"): Class name "hp-x" is reserved (hp and hp-* are hyperplot's)`},
		{"one slot twice", with(func(m *Diverging) { m.Slot = 9 }), `mark 1 (Diverging "b"): Slot 9 is outside 1–8 (0 picks one)`},
		{"bars after", []Mark{lvl("a"), lvl("b"), hbar("c", 1, 2, 3)}, `mark 2 (Bar "c") cannot share a chart with mark 0 (Diverging "a"): ` + only},
		{"a line before", []Mark{Line{Name: "l", X: regions, Y: ys}, lvl("a"), lvl("b")}, `mark 1 (Diverging "a") cannot share a chart with mark 0 (Line "l"): ` + only},
	})
	// Two levels pinned to one slot are named in their order.
	a, b, c := lvl("a"), mid, lvl("c")
	a.Slot, b.Slot, c.Slot = 1, 3, 3
	if _, err := (&Chart{Marks: []Mark{a, b, c}}).Render(); err == nil || err.Error() != `hyperplot: mark 1 (Diverging "n") and mark 2 (Diverging "c") are both pinned to Slot 3` {
		t.Errorf("error %v", err)
	}
	for _, marks := range [][]Mark{
		{lvl("a"), mid, &c, RuleY{Y: 1}, SpanY{From: -1, To: 1}},
		{Diverging{}, Diverging{Name: "b"}},
	} {
		if _, err := (&Chart{Marks: marks}).Render(); err != nil {
			t.Errorf("%v: %v", marks, err)
		}
	}
}

// TestDivergingSlots checks the slots of 2 to 8 levels, and with the color
// vision helper every pair of colors that can touch in a stack: they are
// neighboring slots, which the palettes keep apart. The neutral bar is grey.
func TestDivergingSlots(t *testing.T) {
	for _, tc := range []struct {
		n    int
		pins map[int]int
		want []int
	}{
		{2, nil, []int{1, 2}},
		{3, nil, []int{1, 3, 2}},
		{4, nil, []int{1, 2, 3, 4}},
		{5, nil, []int{1, 2, 5, 3, 4}},
		{6, nil, []int{1, 2, 3, 4, 5, 6}},
		{7, nil, []int{1, 2, 3, 7, 4, 5, 6}},
		{8, nil, []int{1, 2, 3, 4, 5, 6, 7, 8}},
		{5, map[int]int{0: 6}, []int{6, 1, 4, 2, 3}},
		{5, map[int]int{2: 1}, []int{2, 3, 1, 4, 5}},
	} {
		var marks []Mark
		for i := range tc.n {
			marks = append(marks, Diverging{Name: strconv.Itoa(i), X: regions, Y: []float64{1, 2, 3}, Slot: tc.pins[i], Neutral: tc.n%2 == 1 && i == tc.n/2})
		}
		p, err := newPlan(&Chart{Marks: marks})
		if err != nil {
			t.Fatal(err)
		}
		var got []int
		for _, s := range p.series {
			got = append(got, s.slot)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%d levels, pins %v: slots %v, want %v", tc.n, tc.pins, got, tc.want)
		}
		if tc.pins != nil {
			continue
		}
		seen := slices.Clone(got)
		if tc.n%2 == 1 {
			seen = slices.Delete(seen, tc.n/2, tc.n/2+1)
		}
		for _, pl := range palettes() {
			for i := 1; i < len(seen); i++ {
				a, b := hexRGB(t, pl.p.Series[seen[i-1]-1]), hexRGB(t, pl.p.Series[seen[i]-1])
				for _, sim := range cvdSims {
					if de := cvdDeltaE(sim, a, b); de < cvdFloorDeltaE {
						t.Errorf("%d levels, %s %s, %s: slots %d and %d touch with ΔE00 %.1f", tc.n, pl.theme, pl.mode, sim.name, seen[i-1], seen[i], de)
					}
				}
			}
		}
	}
	// The neutral ink shows on the surface in every palette.
	for _, pl := range palettes() {
		if c := contrastRatio(hexRGB(t, pl.p.TextMuted), hexRGB(t, pl.p.Surface)); c < 3 {
			t.Errorf("%s %s: neutral ink at %.2f:1", pl.theme, pl.mode, c)
		}
	}
}

// segment is a drawn bar of a diverging chart: where it starts and ends
// along the value axis, in its values, positive on the positive side.
type segment struct{ lo, hi float64 }

// segmentsOf returns the segments of level i by category, from the plan.
func segmentsOf(t *testing.T, c *Chart) [][]segment {
	t.Helper()
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	var out [][]segment
	for _, s := range p.series {
		var row []segment
		for i := range s.lo {
			row = append(row, segment{s.lo[i], s.hi[i]})
		}
		out = append(out, row)
	}
	return out
}

// TestDivergingStacks checks where every level lies: outward from the
// neutral one on either side, unscaled, a missing value skipped.
func TestDivergingStacks(t *testing.T) {
	same := func(got, want [][]segment) bool { return fmt.Sprint(got) == fmt.Sprint(want) }
	n := segment{nan, nan}
	if got, want := segmentsOf(t, divergingChart(false, true)), [][]segment{
		{{-19.5, -24.5}, {-16, -18}, {-28, -48}, {-6, -14}},
		{{-7.5, -19.5}, {-10, -16}, {0, -28}, {-6, -6}},
		{{-7.5, 7.5}, {-10, 10}, {0, 0}, {-6, 6}},
		{{7.5, 47.5}, {10, 52}, {0, 40}, n},
		{{47.5, 75.5}, {52, 62}, {40, 72}, {6, 38}},
	}; !same(got, want) {
		t.Errorf("five levels\n%v\nwant\n%v", got, want)
	}
	if got, want := segmentsOf(t, divergingChart(true, false)), [][]segment{
		{{-12, -17}, {-6, -8}, {-28, -48}, {0, -8}},
		{{0, -12}, {0, -6}, {0, -28}, {0, 0}},
		{{0, 40}, {0, 42}, {0, 40}, n},
		{{40, 68}, {42, 52}, {40, 72}, {0, 32}},
	}; !same(got, want) {
		t.Errorf("four levels\n%v\nwant\n%v", got, want)
	}
	// Values that are missing, negative, infinite, or overflow the stack.
	c := &Chart{Marks: []Mark{
		Diverging{Name: "a", X: Categories{"p", "q"}, Y: []float64{math.Inf(1), 1e308}},
		Diverging{Name: "b", X: Categories{"p", "q"}, Y: []float64{-1, 1e308}},
		Diverging{Name: "n", X: Categories{"p", "q"}, Y: []float64{nan, 0}, Neutral: true},
		Diverging{Name: "c", X: Categories{"p", "q"}, Y: []float64{3, 0}},
		Diverging{Name: "d", X: Categories{"p", "q"}, Y: []float64{0, 2}},
	}}
	mustRender(t, c)
	got := segmentsOf(t, c)
	if !math.IsNaN(got[0][0].hi) || !math.IsNaN(got[1][0].hi) || !math.IsNaN(got[2][0].hi) || got[3][0] != (segment{0, 3}) || got[4][0] != (segment{3, 3}) {
		t.Errorf("odd values: %v", got)
	}
}

// TestDivergingReading holds every level's value to one text, in the
// metadata, the native titles and the table, both ways up, and the segments
// behind them to their ids, classes and sides.
func TestDivergingReading(t *testing.T) {
	want := []string{
		"5% | 12% | 15% | 40% | 28%", "2% | 6% | 20% | 42% | 10%", "20% | 28% | 0% | 40% | 32%", "8% | 0% | 12% | – | 32%",
	}
	names := []string{"Strongly disagree", "Disagree", "Neutral", "Agree", "Strongly agree"}
	for _, horizontal := range []bool{false, true} {
		root, tips, table := bubbleDOM(t, divergingChart(horizontal, true))
		if mode := map[bool]string{false: "band", true: "el"}[horizontal]; tips.Mode != mode {
			t.Errorf("mode %q, want %q", tips.Mode, mode)
		}
		if got := entryTexts(t, tips); !slices.Equal(got, want) {
			t.Errorf("values %q\nwant   %q", got, want)
		}
		var slots []string
		for _, e := range tips.Rows[0].V {
			slots = append(slots, string(e[0]))
		}
		// The neutral level keeps a slot of its own: a client finds its
		// group, and copies hp-neutral to the tooltip's key from there.
		if got := strings.Join(slots, " "); got != "1 2 5 3 4" {
			t.Errorf("slots %s", got)
		}
		head := map[bool]string{false: "X", true: "Category"}[horizontal]
		cells := []string{
			head + " | " + strings.Join(names, " | "),
			"Quick service | 5% | 12% | 15% | 40% | 28%", "Friendly staff | 2% | 6% | 20% | 42% | 10%",
			"Fair prices | 20% | 28% | 0% | 40% | 32%", "Would return | 8% | 0% | 12% | – no data | 32%",
		}
		if got := tableRows(table); !slices.Equal(got, cells) {
			t.Errorf("table %q\nwant  %q", got, cells)
		}
		if n := query(root, "g.hp-series.hp-neutral"); len(n) != 1 || n[0].get("class") != "hp-series hp-s5 hp-neutral" {
			t.Errorf("%d neutral groups", len(n))
		}
		if n := query(root, ".hp-legend .hp-key.hp-neutral.hp-s5"); len(n) != 1 {
			t.Errorf("%d neutral keys", len(n))
		}
		if n := query(root, ".hp-neutral"); len(n) != 2 {
			t.Errorf("%d neutral elements", len(n))
		}
		for k, name := range names {
			for i, cat := range questions {
				v := strings.Split(want[i], " | ")[k]
				n := query(root, "#dv-b-"+hash8(name)+"-"+hash8(cat))
				if v == missing || v == "0%" {
					continue // a zero may or may not draw a bar of no length
				}
				if len(n) != 1 {
					t.Fatalf("%d segments for %s · %s", len(n), name, cat)
				}
				if got := query(n[0], "title")[0].text(); got != name+" · "+cat+": "+v {
					t.Errorf("title %q", got)
				}
			}
		}
		// The tick labels are magnitudes, on both sides, and the domain is
		// the signed one.
		axis, attr := "y", "data-hp-y"
		if horizontal {
			axis, attr = "x", "" // a horizontal chart has no geometry attributes
		}
		var ticks []string
		for _, n := range query(root, "g.hp-axis-"+axis+" text.hp-tick") {
			ticks = append(ticks, n.text())
		}
		if len(ticks) < 3 || strings.ContainsAny(strings.Join(ticks, ""), "-−") || !slices.Contains(ticks, "0") {
			t.Errorf("ticks %q", ticks)
		}
		up, down := slices.Clone(ticks), slices.Clone(ticks)
		slices.Reverse(down)
		if !slices.Equal(up, down) {
			t.Errorf("the ticks %q are not the same on both sides", ticks)
		}
		if attr != "" && root.get(attr) != "linear -100 100" {
			t.Errorf("%s=%q", attr, root.get(attr))
		}
	}
}

// TestDivergingDomain checks what the value axis covers and how it is
// labeled: as much on either side, unless Y.Domain is set.
func TestDivergingDomain(t *testing.T) {
	two := func(a, b float64, more ...Mark) []Mark {
		return append([]Mark{Diverging{Name: "a", X: regions[:1], Y: []float64{a}}, Diverging{Name: "b", X: regions[:1], Y: []float64{b}}}, more...)
	}
	for _, tc := range []struct {
		name string
		c    Chart
		want string
	}{
		{"both sides", Chart{Marks: two(30, 50)}, "linear -60 60"},
		{"one side", Chart{Marks: two(0, 50)}, "linear -60 60"},
		{"one side missing", Chart{Marks: two(18, nan)}, "linear -20 20"},
		{"zeros", Chart{Marks: two(0, 0)}, "linear -1 1"},
		{"none", Chart{Marks: two(nan, nan)}, "linear -1 1"},
		{"a rule farther off", Chart{Marks: two(3, 5, RuleY{Y: -9})}, "linear -10 10"},
		{"fixed", Chart{Marks: two(30, 50), Y: Axis{Domain: [2]float64{-20, 100}}}, "linear -20 100"},
	} {
		tc.c.ID = "dd"
		root, _, _ := bubbleDOM(t, &tc.c)
		if got := root.get("data-hp-y"); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	// Y.Format is given magnitudes alone.
	c := divergingChart(false, true)
	c.Y.Format = func(v float64) string {
		if math.Signbit(v) {
			t.Errorf("Y.Format(%v)", v)
		}
		return formatValue(v)
	}
	mustRender(t, c)
}

// TestDivergingOneSided draws data on one side alone: the other stays
// empty, the center line stays in the middle.
func TestDivergingOneSided(t *testing.T) {
	c := divergingChart(false, true)
	for i := range 2 {
		m := c.Marks[i].(Diverging)
		m.Y = []float64{nan, nan, nan, nan}
		c.Marks[i] = m
	}
	bubbleDOM(t, c)
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	if mid := (p.t + p.b) / 2; math.Abs(p.y.Map(0)-mid) > 0.01 || math.Abs(p.baselineY()-mid) > 1 {
		t.Errorf("zero at %v, the baseline at %v, the middle at %v", p.y.Map(0), p.baselineY(), mid)
	}
}

// TestDivergingGeometry reads the drawn segments: those of one side follow
// one another outward, a gap apart, and only the outermost is rounded; the
// neutral one has square ends and stands evenly over the center.
func TestDivergingGeometry(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		c := divergingChart(horizontal, true)
		root, _, _ := bubbleDOM(t, c)
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		zero := p.y.Map(0)
		box := func(name string) (lo, hi float64, rounded bool) {
			d := query(root, "#dv-b-"+hash8(name)+"-"+hash8("Quick service"))[0].get("d")
			lo, hi = math.Inf(1), math.Inf(-1)
			for _, pt := range pathPoints(t, d) {
				v := pt[1]
				if horizontal {
					v = pt[0]
				}
				lo, hi = math.Min(lo, v), math.Max(hi, v)
			}
			return lo, hi, !strings.Contains(d, "A0,0,")
		}
		dir := -1.0 // upright, values grow upward
		if horizontal {
			dir = 1
		}
		px := func(v float64) float64 { return dir * (p.y.Map(v) - zero) }
		for _, s := range []struct {
			name    string
			in, out float64
			round   bool
		}{
			{"Strongly disagree", -19.5, -24.5, true},
			{"Disagree", -7.5, -19.5, false},
			{"Neutral", -7.5, 7.5, false},
			{"Agree", 7.5, 47.5, false},
			{"Strongly agree", 47.5, 75.5, true},
		} {
			lo, hi, round := box(s.name)
			a, b := dir*(lo-zero), dir*(hi-zero)
			if a > b {
				a, b = b, a
			}
			in, out := px(s.in), px(s.out)
			if in > out {
				in, out = out, in
			}
			// The inner end gives up the gap between segments.
			if math.Abs(a-in) > 2.1 || math.Abs(b-out) > 2.1 || math.Min(math.Abs(a-in), math.Abs(b-out)) > 0.02 {
				t.Errorf("horizontal %v: %s from %.2f to %.2f, want %.2f to %.2f", horizontal, s.name, a, b, in, out)
			}
			if round != s.round {
				t.Errorf("horizontal %v: %s rounded %v", horizontal, s.name, round)
			}
		}
	}
}

// pathPoints returns the points of a bar's path (M, L, H, V, and the ends
// of A and Q).
func pathPoints(t *testing.T, d string) [][2]float64 {
	t.Helper()
	var out [][2]float64
	x, y := 0.0, 0.0
	for _, m := range regexp.MustCompile(`([MLHVAQZ])([^MLHVAQZ]*)`).FindAllStringSubmatch(d, -1) {
		n := numsIn(m[2])
		switch m[1] {
		case "Z":
			continue
		case "H":
			x = n[0]
		case "V":
			y = n[0]
		default:
			x, y = n[len(n)-2], n[len(n)-1]
		}
		out = append(out, [2]float64{x, y})
	}
	return out
}

// TestDivergingDescription checks the description in every state.
func TestDivergingDescription(t *testing.T) {
	two := []Mark{Diverging{Name: "No", X: questions[:1], Y: []float64{40}}, Diverging{Name: "Yes", X: questions[:1], Y: []float64{50}}}
	five := func(horizontal bool, more ...Mark) Chart {
		c := *divergingChart(horizontal, true)
		c.Marks = append(c.Marks, more...)
		return c
	}
	fixed := five(true)
	fixed.Y.Domain = [2]float64{-20, 100}
	for _, tc := range []struct {
		c     Chart
		want  string
		empty bool
	}{
		{five(false), "Diverging bar chart of 5 levels from Strongly disagree to Strongly agree, Neutral centered, for 4 categories from Quick service to Would return. 1 value missing. Values up to 100% on either side of the center line.", false},
		{five(true, RuleY{Y: -20, Label: "Alarm"}, RuleY{Y: 0}, SpanY{From: -30, To: 20, Label: "Even"}, SpanY{From: 0, To: 100}), "Horizontal diverging bar chart of 5 levels from Strongly disagree to Strongly agree, Neutral centered, for 4 categories from Quick service to Would return. 1 value missing. Values up to 100% on either side of the center line. Reference line Alarm at 20% left of the center line. Reference line at the center line. Shaded on the value axis: Even from 30% left of the center line to 20% right of the center line; from the center line to 100% right of the center line.", false},
		{Chart{Marks: append(slices.Clone(two), SpanY{From: -30, To: -10}), Y: Axis{Unit: "%"}}, "Diverging bar chart of 2 levels from No to Yes for 1 category, Quick service. Values up to 60% on either side of the center line. Shaded on the y axis: from 30% below the center line to 10% below the center line.", false},
		{Chart{Marks: two, Y: Axis{Label: "Share", Unit: "%"}, X: Axis{Label: "Question"}}, "Diverging bar chart of 2 levels from No to Yes for 1 category (Question), Quick service. Values (Share) up to 60% on either side of the center line.", false},
		{fixed, "Horizontal diverging bar chart of 5 levels from Strongly disagree to Strongly agree, Neutral centered, for 4 categories from Quick service to Would return. 1 value missing. Values from 20% left of the center line to 100% right of the center line.", false},
		{Chart{Marks: []Mark{Diverging{Name: "No"}, Diverging{Name: "Yes"}}}, "Diverging bar chart of 2 levels from No to Yes. No data.", true},
		{Chart{Marks: []Mark{Diverging{Name: "No", X: regions, Y: []float64{nan, -1, nan}}, Diverging{Name: "Yes", X: regions, Y: []float64{nan, nan, nan}}}}, "Diverging bar chart of 2 levels from No to Yes for 3 categories from North to West. No data.", true},
	} {
		tc.c.ID = "d"
		root, _, _ := bubbleDOM(t, &tc.c)
		if got := query(root, "desc")[0].text(); got != tc.want {
			t.Errorf("%s\nwant %s", got, tc.want)
		}
		if n := len(query(root, "text.hp-empty")); n > 0 != tc.empty {
			t.Errorf("%s: %d messages of no data", tc.want, n)
		}
	}
}

// TestDivergingUpdates checks what a live chart's swap finds: the same ids
// and path commands while each side keeps its outermost level.
func TestDivergingUpdates(t *testing.T) {
	shape := func(horizontal bool, k float64) string {
		c := divergingChart(horizontal, true)
		for i, m := range c.Marks {
			d := m.(Diverging)
			d.Y = []float64{k + float64(i), 2 * k, 3 * k, 4 * k}
			c.Marks[i] = d
		}
		root, _, _ := bubbleDOM(t, c)
		var out []string
		for _, n := range query(root, "g.hp-series > path") {
			out = append(out, n.get("id")+" "+regexp.MustCompile(`-?[\d.]+`).ReplaceAllString(n.get("d"), "0"))
		}
		return strings.Join(out, "\n")
	}
	for _, horizontal := range []bool{false, true} {
		a, b := shape(horizontal, 1), shape(horizontal, 5000)
		if a != b || strings.Count(a, "\n") != 19 {
			t.Errorf("horizontal %v:\n%s\n%s", horizontal, a, b)
		}
	}
}

// TestDivergingPhone draws many questions with long names at a phone's
// width, turned: each has its row and leaves room for the bars.
func TestDivergingPhone(t *testing.T) {
	const n = 30
	x := make(Categories, n)
	for i := range x {
		x[i] = "I would recommend the service to a friend or a colleague, question " + strconv.Itoa(i+1)
	}
	c := &Chart{ID: "ph", Width: 320, Horizontal: true, Y: Axis{Unit: "%"}}
	for i, name := range []string{"Strongly disagree", "Disagree", "Neither agree nor disagree", "Agree", "Strongly agree"} {
		y := make([]float64, n)
		for k := range y {
			y[k] = float64(5 + (i*7+k*3)%30)
		}
		c.Marks = append(c.Marks, Diverging{Name: name, X: x, Y: y, Neutral: i == 2})
	}
	root, tips, _ := bubbleDOM(t, c)
	if len(tips.Rows) != n || len(query(root, "path.hp-bar")) != 5*n {
		t.Errorf("%d rows, %d segments", len(tips.Rows), len(query(root, "path.hp-bar")))
	}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	if p.r-p.l < 160 {
		t.Errorf("the questions leave the bars %v px", p.r-p.l)
	}
	for _, it := range p.legend {
		if it.x < 0 || it.x > 320 {
			t.Errorf("legend entry %q at %v", it.text, it.x)
		}
	}
	for _, n := range query(root, "path.hp-bar") {
		for _, pt := range pathPoints(t, n.get("d")) {
			if pt[0] < p.l-0.1 || pt[0] > p.r+0.1 {
				t.Fatalf("a segment reaches %v outside [%v, %v]", pt[0], p.l, p.r)
			}
		}
	}
}

// TestComparisonKeepsChart checks that rendering changes nothing the caller
// gave.
func TestComparisonKeepsChart(t *testing.T) {
	line := Line{Name: "a\xff", X: Categories{"p", "q\xff"}, Y: []float64{1, 2}, EndLabels: true}
	for _, mk := range []func() *Chart{
		func() *Chart { return dumbbellChart(true) },
		func() *Chart { return divergingChart(false, true) },
		func() *Chart { return &Chart{Marks: []Mark{line, &line}} },
	} {
		c, want := mk(), mk()
		mustRender(t, c)
		if _, err := c.Table(); err != nil {
			t.Fatal(err)
		}
		if got, want := fmt.Sprintf("%v", derefMarks(c)), fmt.Sprintf("%v", derefMarks(want)); got != want {
			t.Errorf("after Render\n%s\nwant\n%s", got, want)
		}
	}
}

// derefMarks returns c's marks as values, so that printing them shows
// their fields.
func derefMarks(c *Chart) []Mark {
	out := slices.Clone(c.Marks)
	for i, m := range out {
		if l, ok := m.(*Line); ok {
			out[i] = *l
		}
	}
	return out
}
