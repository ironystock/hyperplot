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

var states = Categories{"Ohio", "Iowa", "Utah", "Texas", "Maine"}

// dumbbellChart draws every state a category can be in: a rise, a fall, two
// equal values, no first value and no second.
func dumbbellChart(horizontal bool) *Chart {
	return &Chart{
		ID: "db", Title: "Share with a degree", Width: 480, Height: 280, Animate: true, Horizontal: horizontal, Y: Axis{Unit: "%"},
		Marks: []Mark{
			Dumbbell{Name: "2020", X: states, Y: []float64{46, 58, 50, nan, 40}},
			Dumbbell{Name: "2025", X: states, Y: []float64{58, 47, 50, 55, nan}},
		},
	}
}

// chartErrors holds each chart to an error of Render and Table.
func chartErrors(t *testing.T, cases []struct {
	name  string
	marks []Mark
	want  string
},
) {
	t.Helper()
	for _, tc := range cases {
		c := &Chart{Marks: tc.marks}
		_, err := c.Render()
		if err == nil || err.Error() != "hyperplot: "+tc.want {
			t.Errorf("%s: error %v\nwant hyperplot: %s", tc.name, err, tc.want)
		}
		if _, terr := c.Table(); terr == nil || err == nil || terr.Error() != err.Error() {
			t.Errorf("%s: Table error %v, want Render's", tc.name, terr)
		}
	}
}

func TestDumbbellErrors(t *testing.T) {
	ys := []float64{1, 2, 3}
	a, b := Dumbbell{Name: "a", X: regions, Y: ys}, Dumbbell{Name: "b", X: regions, Y: ys}
	with := func(edit func(*Dumbbell)) []Mark {
		m := b
		edit(&m)
		return []Mark{a, m}
	}
	nine := make([]Mark, 9)
	for i := range nine {
		nine[i] = Dumbbell{Name: strconv.Itoa(i), X: regions, Y: ys}
	}
	const only = "a Dumbbell shares a chart only with other Dumbbell marks and annotations"
	chartErrors(t, []struct {
		name  string
		marks []Mark
		want  string
	}{
		{"one", []Mark{a}, `mark 0 (Dumbbell "a"): a dumbbell chart needs 2 or more Dumbbell marks`},
		{"one among annotations", []Mark{RuleY{Y: 1}, a}, `mark 1 (Dumbbell "a"): a dumbbell chart needs 2 or more Dumbbell marks`},
		{"nine", nine, `too many series; at most 8 can be told apart by color, so fold the rest into an "Other" series or use small multiples (the chart has 9)`},
		{"length", with(func(m *Dumbbell) { m.Y = m.Y[:1] }), `mark 1 (Dumbbell "b"): X has 3 values but Y has 1`},
		{"repeated category", with(func(m *Dumbbell) { m.X = Categories{"a", "b", "a"} }), `mark 1 (Dumbbell "b"): category "a" appears more than once`},
		{"other categories", with(func(m *Dumbbell) { m.X = Categories{"North", "South", "East"} }), `mark 1 (Dumbbell "b"): X differs from mark 0's; Dumbbell marks share their categories`},
		{"another order", with(func(m *Dumbbell) { m.X = Categories{"South", "North", "West"} }), `mark 1 (Dumbbell "b"): X differs from mark 0's; Dumbbell marks share their categories`},
		{"no categories", with(func(m *Dumbbell) { m.X, m.Y = nil, nil }), `mark 1 (Dumbbell "b"): X differs from mark 0's; Dumbbell marks share their categories`},
		{"slot", with(func(m *Dumbbell) { m.Slot = 9 }), `mark 1 (Dumbbell "b"): Slot 9 is outside 1–8 (0 picks one)`},
		{"class", with(func(m *Dumbbell) { m.Class = "hp-x" }), `mark 1 (Dumbbell "b"): Class name "hp-x" is reserved (hp and hp-* are hyperplot's)`},
		{"symbol", with(func(m *Dumbbell) { m.Symbol = "star" }), `mark 1 (Dumbbell "b"): Symbol "star" is not a symbol (circle, square, x, triangle, triangle-down, diamond)`},
		{"bars after", []Mark{a, b, hbar("c", 1, 2, 3)}, `mark 2 (Bar "c") cannot share a chart with mark 0 (Dumbbell "a"): ` + only},
		{"dots before", []Mark{hdot("c", 1, 2, 3), a, b}, `mark 1 (Dumbbell "a") cannot share a chart with mark 0 (Dot "c"): ` + only},
		{"a line", []Mark{a, b, Line{Name: "l", X: regions, Y: ys}}, `mark 2 (Line "l") cannot share a chart with mark 0 (Dumbbell "a"): ` + only},
		{"levels", []Mark{a, b, Diverging{Name: "d", X: regions, Y: ys}}, `mark 2 (Diverging "d") cannot share a chart with mark 0 (Dumbbell "a"): ` + only},
	})
	for _, marks := range [][]Mark{
		{a, &b, RuleY{Y: 1}, SpanX{From: Categories{"South"}, To: Categories{"South"}}, SpanY{From: 1, To: 2}},
		{Dumbbell{}, Dumbbell{Name: "b"}},
		nine[:8],
	} {
		if _, err := (&Chart{Marks: marks}).Render(); err != nil {
			t.Errorf("%v: %v", marks, err)
		}
	}
}

// entryTexts returns each payload row's entry values, joined by " | ".
func entryTexts(t *testing.T, tips wireTipsPayload) []string {
	t.Helper()
	var out []string
	for _, r := range tips.Rows {
		var vs []string
		for _, v := range r.V {
			vs = append(vs, strings.Trim(string(v[2]), `"`))
		}
		out = append(out, strings.Join(vs, " | "))
	}
	return out
}

// tableRows returns the texts of a data table's cells, row by row.
func tableRows(table *xnode) []string {
	var out []string
	for _, tr := range query(table, "tr") {
		var cells []string
		for _, c := range tr.elements() {
			cells = append(cells, c.text())
		}
		out = append(out, strings.Join(cells, " | "))
	}
	return out
}

// TestDumbbellReading holds the values and the change of every state to one
// text, in the metadata, the native titles and the table, both ways up, and
// the dots and lines behind them.
func TestDumbbellReading(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		root, tips, table := bubbleDOM(t, dumbbellChart(horizontal))
		if mode := map[bool]string{false: "band", true: "el"}[horizontal]; tips.Mode != mode {
			t.Errorf("mode %q, want %q", tips.Mode, mode)
		}
		want := []string{"46% | 58%; Change +12%", "58% | 47%; Change −11%", "50% | 50%; Change 0%", "– | 55%", "40% | –"}
		if got := entryTexts(t, tips); !slices.Equal(got, want) {
			t.Errorf("values %q\nwant   %q", got, want)
		}
		head := map[bool]string{false: "X", true: "Category"}[horizontal]
		cells := []string{
			head + " | 2020 | 2025 | Change", "Ohio | 46% | 58% | +12%", "Iowa | 58% | 47% | −11%", "Utah | 50% | 50% | 0%",
			"Texas | – no data | 55% | – no data", "Maine | 40% | – no data | – no data",
		}
		if got := tableRows(table); !slices.Equal(got, cells) {
			t.Errorf("table %q\nwant  %q", got, cells)
		}
		if th := query(table, "th[data-hp-part]"); len(th) != 2 || th[0].get("data-hp-part") != "" || th[1].get("data-hp-part") != "Change" {
			t.Errorf("%d part columns", len(th))
		}

		at := map[string][2]float64{} // the middle of each dot, by id
		for k, name := range []string{"2020", "2025"} {
			for i, cat := range states {
				id := "db-d-" + hash8(name) + "-" + hash8(cat)
				n := query(root, "#"+id)
				value, _, _ := strings.Cut(want[i], " | ")
				if k == 1 {
					_, value, _ = strings.Cut(want[i], " | ")
				}
				if value == missing {
					if len(n) != 0 {
						t.Errorf("%s · %s has a dot", name, cat)
					}
					continue
				}
				if len(n) != 1 {
					t.Fatalf("%d dots #%s", len(n), id)
				}
				if got := query(n[0], "title")[0].text(); got != name+" · "+cat+": "+value {
					t.Errorf("title %q", got)
				}
				if !n[0].hasClass("hp-dot") || !n[0].parent.hasClass("hp-s"+strconv.Itoa(k+1)) {
					t.Errorf("%s is not a dot of its series", n[0].path())
				}
				if tag := []string{"circle", "path"}[k]; n[0].name != tag {
					t.Errorf("a dot of %s is a %s", name, n[0].name)
				}
				at[id] = dotMiddle(n[0])
			}
		}
		links := query(root, "path.hp-link")
		if len(links) != 2 {
			t.Fatalf("%d links, want one for each category with two values that differ", len(links))
		}
		for _, l := range links {
			g := l.parent
			if g.get("aria-hidden") != "true" || g.get("pointer-events") != "none" || !g.parent.hasClass("hp-marks") || g.hasClass("hp-series") {
				t.Errorf("%s is in %s", l.path(), g.path())
			}
			ck := strings.TrimPrefix(l.get("id"), "db-l-")
			nums := numsIn(l.get("d"))
			ends := [][2]float64{at["db-d-"+hash8("2020")+"-"+ck], at["db-d-"+hash8("2025")+"-"+ck]}
			along, across := 1, 0 // of a point: the value, the band
			if horizontal {
				along, across = 0, 1
			}
			if len(nums) != 3 || math.Abs(nums[across]-ends[0][across]) > 0.02 ||
				math.Abs(math.Abs(nums[along]-nums[2])-math.Abs(ends[0][along]-ends[1][along])) > 0.02 {
				t.Errorf("link %q does not join %v", l.get("d"), ends)
			}
		}
		// The equal dots of Utah stand side by side, both to be seen.
		a, b := at["db-d-"+hash8("2020")+"-"+hash8("Utah")], at["db-d-"+hash8("2025")+"-"+hash8("Utah")]
		if d := math.Hypot(a[0]-b[0], a[1]-b[1]); d < 2*dumbbellRadius {
			t.Errorf("two equal dots stand %v px apart", d)
		}
		// Which end is which, and so the direction, does not rest on color:
		// the legend shows the shape of either.
		if n := len(query(root, ".hp-legend circle.hp-key")); n != 1 {
			t.Errorf("%d round keys", n)
		}
		if n := len(query(root, ".hp-legend path.hp-key")); n != 1 {
			t.Errorf("%d shaped keys", n)
		}
	}
}

// numsIn returns the numbers of a path's data.
func numsIn(d string) []float64 {
	var out []float64
	for _, s := range regexp.MustCompile(`-?(\d*\.)?\d+`).FindAllString(d, -1) {
		v, _ := strconv.ParseFloat(s, 64)
		out = append(out, v)
	}
	return out
}

// dotMiddle returns the middle of a dot of any shape.
func dotMiddle(n *xnode) [2]float64 {
	if n.name == "circle" {
		c := numsIn(n.get("cx") + " " + n.get("cy"))
		return [2]float64{c[0], c[1]}
	}
	c := numsIn(n.get("d")) // M{cx},{cy}H{cx}V{cy} comes first (spec.md §3.3)
	return [2]float64{c[0], c[1]}
}

// TestDumbbellShapes checks the shapes marks take: each its own, whatever
// some set for themselves, and from the first again once all six are taken.
func TestDumbbellShapes(t *testing.T) {
	for _, tc := range []struct{ set, want string }{
		{" ", "circle diamond"},
		{"x ", "x circle"},
		{" circle", "diamond circle"},
		{"circle circle", "circle circle"},
		{" diamond  ", "circle diamond square triangle"},
		{"       ", "circle diamond square triangle triangle-down x circle diamond"},
		{"square       ", "square circle diamond triangle triangle-down x circle diamond"},
	} {
		var marks []Mark
		for i, sym := range strings.Split(tc.set, " ") {
			marks = append(marks, Dumbbell{Name: strconv.Itoa(i), X: regions, Y: []float64{1, 2, 3}, Symbol: sym})
		}
		p, err := newPlan(&Chart{Marks: marks})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, s := range p.series {
			got = append(got, s.symName)
			if (s.sym == nil) != (s.symName == "circle") {
				t.Errorf("%q: the shape of %s", tc.set, s.symName)
			}
		}
		if strings.Join(got, " ") != tc.want {
			t.Errorf("%q: shapes %q, want %s", tc.set, got, tc.want)
		}
	}
}

// TestDumbbellSpread checks which dots of a category stand aside, and that
// they stay in their band, in mark order, on either side of its middle.
func TestDumbbellSpread(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ys    []float64
		aside []bool
	}{
		{"apart", []float64{10, 50, 90}, []bool{false, false, false}},
		{"equal", []float64{50, 50, 90}, []bool{true, true, false}},
		{"near", []float64{90, 50.5, 50}, []bool{false, true, true}},
		{"in a row", []float64{50, 51, 52}, []bool{true, true, true}},
		{"one missing", []float64{50, nan, 90}, []bool{false, false, false}},
		{"equal but for one missing", []float64{50, nan, 50}, []bool{true, false, true}},
	} {
		for _, horizontal := range []bool{false, true} {
			c := &Chart{ID: "s", Width: 320, Height: 240, Horizontal: horizontal, Y: Axis{Domain: [2]float64{0, 100}}}
			for i, y := range tc.ys {
				c.Marks = append(c.Marks, Dumbbell{Name: strconv.Itoa(i), X: Categories{"a", "b"}, Y: []float64{y, float64(i * 30)}, Symbol: "circle"})
			}
			root, _, _ := bubbleDOM(t, c)
			p, err := newPlan(c)
			if err != nil {
				t.Fatal(err)
			}
			mid, last := p.bandCenter(0), math.Inf(-1)
			for i := range tc.ys {
				n := query(root, "#s-d-"+hash8(strconv.Itoa(i))+"-"+hash8("a"))
				if len(n) == 0 {
					continue
				}
				axis := "cx"
				if horizontal {
					axis = "cy"
				}
				off := numsIn(n[0].get(axis))[0] - mid
				if (math.Abs(off) > 0.02) != tc.aside[i] && len(n) == 1 {
					// The middle one of three stands on the middle.
					if tc.name != "in a row" || i != 1 {
						t.Errorf("%s, horizontal %v: dot %d stands %v from the middle", tc.name, horizontal, i, off)
					}
				}
				if tc.aside[i] {
					if off <= last {
						t.Errorf("%s: dot %d at %v is not after the one before, at %v", tc.name, i, off, last)
					}
					last = off
				}
				if math.Abs(off) > p.x.band.Step()/2 {
					t.Errorf("%s: dot %d leaves its band", tc.name, i)
				}
			}
		}
	}
}

// TestDumbbellChange writes the change with the sign, the unit and the
// format of the values, and with a third mark none.
func TestDumbbellChange(t *testing.T) {
	x := Categories{"a"}
	two := func(a, b float64) []Mark {
		return []Mark{Dumbbell{Name: "p", X: x, Y: []float64{a}}, Dumbbell{Name: "q", X: x, Y: []float64{b}}}
	}
	for _, tc := range []struct {
		name string
		c    Chart
		want string
	}{
		{"fractions", Chart{Marks: two(0.1, 0.3)}, "0.1 | 0.3; Change +0.2"},
		{"below zero", Chart{Marks: two(-5, -7.5), Y: Axis{Unit: " °C"}}, "−5 °C | −7.5 °C; Change −2.5 °C"},
		{"format", Chart{Marks: two(1, 3), Y: Axis{Format: func(v float64) string { return "$" + formatValue(v) }}}, "$1 | $3; Change +$2"},
		{"a dash", Chart{Marks: two(1, 3), Y: Axis{Format: func(v float64) string {
			if v == 2 {
				return missing
			}
			return formatValue(v)
		}}}, "1 | 3"},
		{"huge", Chart{Marks: two(-1.5e308, 1.5e308)}, "– | –"},
		{"three", Chart{Marks: append(two(1, 3), Dumbbell{Name: "r", X: x, Y: []float64{4}})}, "1 | 3 | 4"},
	} {
		tc.c.ID = "c"
		if _, tips, _ := bubbleDOM(t, &tc.c); entryTexts(t, tips)[0] != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, entryTexts(t, tips)[0], tc.want)
		}
	}
}

// TestDumbbellDescription checks the description in every state.
func TestDumbbellDescription(t *testing.T) {
	db := func(names string, ys ...[]float64) []Mark {
		var out []Mark
		for i, n := range strings.Fields(names) {
			out = append(out, Dumbbell{Name: n, X: states[:len(ys[i])], Y: ys[i]})
		}
		return out
	}
	for _, tc := range []struct {
		c     Chart
		want  string
		empty bool
	}{
		{Chart{Marks: dumbbellChart(false).Marks, Y: Axis{Unit: "%"}}, "Dumbbell chart comparing 2020 and 2025 across 5 categories from Ohio to Maine: 2025 is higher in 1, lower in 1, equal in 1. 2 categories lack a value. Y axis 40 to 60%.", false},
		{Chart{Horizontal: true, Marks: db("a b", []float64{1, 2}, []float64{2, 3}), X: Axis{Label: "State"}, Y: Axis{Label: "Share"}}, "Horizontal dumbbell chart comparing a and b across 2 categories (State) from Ohio to Iowa: b is higher in 2. Values (Share) 1 to 3.", false},
		{Chart{Marks: db("a b c", []float64{1, 2}, []float64{2, nan}, []float64{2, 3})}, "Dumbbell chart comparing 3 series (a, b, c) across 2 categories from Ohio to Iowa. 1 category lacks a value. Y axis 1 to 3.", false},
		{Chart{Marks: db("a b", []float64{1}, []float64{1})}, "Dumbbell chart comparing a and b across 1 category, Ohio: b is equal in 1. Y axis 0.9 to 1.1.", false},
		{Chart{Marks: db("a b", []float64{nan, nan}, []float64{nan, nan})}, "Dumbbell chart comparing a and b across 2 categories from Ohio to Iowa. No data.", true},
		{Chart{Marks: db("a b", nil, nil)}, "Dumbbell chart comparing a and b. No data.", true},
		{Chart{Marks: append(db("a b", []float64{1, 2}, []float64{2, 3}), RuleY{Y: 2, Label: "Goal"})}, "Dumbbell chart comparing a and b across 2 categories from Ohio to Iowa: b is higher in 2. Y axis 1 to 3. Reference line Goal at 2.", false},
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

// TestDumbbellUpdates checks what a live chart's swap finds: the same ids
// and path commands whatever the values, so that dots and lines move by a
// transition, also through a tie.
func TestDumbbellUpdates(t *testing.T) {
	marks := func(horizontal bool, a, b []float64) map[string]string {
		root, _, _ := bubbleDOM(t, &Chart{ID: "u", Animate: true, Horizontal: horizontal, Marks: []Mark{
			Dumbbell{Name: "a", X: regions, Y: a}, Dumbbell{Name: "b", X: regions, Y: b},
		}})
		out := map[string]string{}
		for _, n := range query(root, ".hp-dot") {
			out[n.get("id")] = n.name + regexp.MustCompile(`-?[\d.]+`).ReplaceAllString(n.get("d"), "0")
		}
		for _, n := range query(root, "path.hp-link") {
			out[n.get("id")] = regexp.MustCompile(`-?[\d.]+`).ReplaceAllString(n.get("d"), "0")
		}
		return out
	}
	for _, horizontal := range []bool{false, true} {
		rise := marks(horizontal, []float64{1, 2, 3}, []float64{4, 5, 6})
		fall := marks(horizontal, []float64{400, 500, 600}, []float64{-1, 0, 1})
		if fmt.Sprint(rise) != fmt.Sprint(fall) || len(rise) != 9 {
			t.Errorf("horizontal %v:\n%v\n%v", horizontal, rise, fall)
		}
		tie := marks(horizontal, []float64{1, 2, 3}, []float64{4, 2, 6})
		if len(tie) != 8 {
			t.Errorf("a tie leaves %d elements: %v", len(tie), tie)
		}
	}
}

// TestDumbbellPhone draws many categories with long names at a phone's
// width, both ways up: every dot is there and on the chart.
func TestDumbbellPhone(t *testing.T) {
	const n = 40
	x, a, b := make(Categories, n), make([]float64, n), make([]float64, n)
	for i := range n {
		x[i], a[i], b[i] = "Municipality of Saint Somewhere number "+strconv.Itoa(i+1), 40+float64(i%13), 40+float64(i%7)
	}
	for _, horizontal := range []bool{false, true} {
		c := &Chart{ID: "ph", Width: 320, Horizontal: horizontal, Marks: []Mark{
			Dumbbell{Name: "Before the reform of the statute", X: x, Y: a}, Dumbbell{Name: "After it", X: x, Y: b},
		}}
		root, tips, _ := bubbleDOM(t, c)
		if len(tips.Rows) != n || len(query(root, ".hp-dot")) != 2*n {
			t.Errorf("horizontal %v: %d rows, %d dots", horizontal, len(tips.Rows), len(query(root, ".hp-dot")))
		}
		vb := numsIn(root.get("viewBox"))
		if horizontal && vb[3] < n*minRow {
			t.Errorf("%v px for %d rows", vb[3], n)
		}
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		if horizontal && p.r-p.l < 160 {
			t.Errorf("the names leave the dots %v px", p.r-p.l)
		}
		for _, nd := range query(root, "circle.hp-dot") {
			if m := dotMiddle(nd); m[0] < 0 || m[0] > 320 || m[1] < 0 || m[1] > vb[3] {
				t.Errorf("a dot at %v", m)
			}
		}
		for _, it := range p.legend {
			if it.x < 0 || it.x > 320 {
				t.Errorf("legend entry %q at %v", it.text, it.x)
			}
		}
	}
}

// TestDumbbellLog draws dumbbells on a log axis: values are positions, so
// it is allowed, and one of 0 or below is missing.
func TestDumbbellLog(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		root, tips, _ := bubbleDOM(t, &Chart{ID: "lg", Horizontal: horizontal, Y: Axis{Log: true}, Marks: []Mark{
			Dumbbell{Name: "a", X: regions, Y: []float64{1, 10, 0}}, Dumbbell{Name: "b", X: regions, Y: []float64{1000, 100, 5}},
		}})
		if got := entryTexts(t, tips); !slices.Equal(got, []string{"1 | 1,000; Change +999", "10 | 100; Change +90", "– | 5"}) {
			t.Errorf("values %q", got)
		}
		l := query(root, "path.hp-link")
		if len(l) != 2 {
			t.Fatalf("%d links", len(l))
		}
		// Three decades against one.
		length := func(n *xnode) float64 {
			v, k := numsIn(n.get("d")), 1
			if horizontal {
				k = 0
			}
			return math.Abs(v[k] - v[2])
		}
		if r := length(l[0]) / length(l[1]); math.Abs(r-3) > 0.01 {
			t.Errorf("the links' lengths have the ratio %v, want 3", r)
		}
	}
}

// dumbbellCase is a dumbbell chart, and its table where that matters, or
// one with one rule broken.
type dumbbellCase struct {
	name     string
	b, table []byte
	want     string // part of the violation, "" for none
}

// dumbbellCases are the cases of TestDumbbellChecks, which the other
// checker judges too (see crossCorpus).
func dumbbellCases(t *testing.T) []dumbbellCase {
	t.Helper()
	upright, turned := mustRender(t, dumbbellChart(false)), mustRender(t, dumbbellChart(true))
	corner := dumbbellChart(false)
	corner.X.Label = "2025"
	table, err := corner.Table()
	if err != nil {
		t.Fatal(err)
	}
	swap := func(b []byte, from, to string) []byte {
		if !strings.Contains(string(b), from) {
			t.Fatalf("no %s", from)
		}
		return []byte(strings.Replace(string(b), from, to, 1))
	}
	dot := "db-d-" + hash8("2025") + "-" + hash8("Ohio")
	plain := mustRender(t, &Chart{ID: "db", Marks: []Mark{hdot("2025", 1, 2, 3)}})
	return []dumbbellCase{
		{"upright", upright, nil, ""},
		{"turned", turned, nil, ""},
		{"a corner named as a series", mustRender(t, corner), []byte(table), ""},
		{"no dot id", swap(upright, `id="`+dot+`"`, `data-x="1"`), nil, "dumbbell dot id"},
		{"a dot id as a bar's", swap(turned, dot, strings.Replace(dot, "-d-", "-b-", 1)), nil, "dumbbell dot id"},
		{"a dot id of the other series", swap(upright, dot, "db-d-"+hash8("2020")+"-x"), nil, "dumbbell dot id"},
		{"a dot id without a category", swap(upright, dot, "db-d-"+hash8("2025")+"-"), nil, "dumbbell dot id"},
		{"a dot id twice", swap(upright, dot, "db-d-"+hash8("2025")+"-"+hash8("Iowa")), nil, "id"},
		{"a link id", swap(upright, "db-l-", "db-k-"), nil, "link id"},
		{"plain dots with ids of their own", swap(plain, `<circle class="hp-dot"`, `<circle id="db-p-1" class="hp-dot"`), nil, ""},
	}
}

// TestDumbbellChecks breaks the rules on dumbbells one at a time.
func TestDumbbellChecks(t *testing.T) {
	for _, tc := range dumbbellCases(t) {
		v := checkSpec(tc.b, tc.table)
		if tc.want == "" && len(v) > 0 || tc.want != "" && !slices.ContainsFunc(v, func(s string) bool { return strings.Contains(s, tc.want) }) {
			t.Errorf("%s: reported %q, want %q", tc.name, v, tc.want)
		}
	}
}
