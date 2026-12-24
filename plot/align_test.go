package plot

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestAlignOne checks that a chart aligned with none but itself is drawn as
// it was: what Align reads off a plan and writes into fields says the same.
func TestAlignOne(t *testing.T) {
	for _, gc := range goldenCases {
		c := gc.chart()
		want := string(mustRender(t, c))
		for share := ShareXY; share <= ShareNone; share++ {
			out, err := Align([]Chart{*c}, share)
			if err != nil {
				t.Errorf("%s, share %d: %v", gc.name, share, err)
				continue
			}
			if got := string(mustRender(t, &out[0])); got != want {
				t.Errorf("%s, share %d: drawn differently", gc.name, share)
			}
		}
	}
}

// aligned aligns charts, which must succeed, renders every copy and its
// table, holds them to the spec, and returns them parsed. Charts without an
// ID get p0, p1 and so on.
func aligned(t *testing.T, share Share, charts ...Chart) ([]Chart, []*xnode) {
	t.Helper()
	charts = slices.Clone(charts)
	for i := range charts {
		if charts[i].ID == "" {
			charts[i].ID = "p" + strconv.Itoa(i)
		}
	}
	out, err := Align(charts, share)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != len(charts) {
		t.Fatalf("%d charts from %d", len(out), len(charts))
	}
	docs := make([]*xnode, len(out))
	for i := range out {
		docs[i] = checkedDoc(t, &out[i])
	}
	return out, docs
}

// attrsOf returns an attribute of every root.
func attrsOf(docs []*xnode, name string) []string {
	out := make([]string, len(docs))
	for i, d := range docs {
		out[i] = d.get(name)
	}
	return out
}

// allSame fails unless every root has one value of each attribute, and
// returns the values.
func allSame(t *testing.T, docs []*xnode, names ...string) []string {
	t.Helper()
	var out []string
	for _, name := range names {
		vs := attrsOf(docs, name)
		if len(slices.Compact(slices.Clone(vs))) != 1 {
			t.Errorf("%s differs: %q", name, vs)
		}
		out = append(out, vs[0])
	}
	return out
}

const hpPlot, hpX, hpY = "data-hp-plot", "data-hp-x", "data-hp-y"

// slotsOf returns the slot class of every series of a chart by its name.
func slotsOf(doc *xnode) map[string]string {
	out := map[string]string{}
	for _, g := range query(doc, "g.hp-series") {
		out[g.get("data-hp-series")] = strings.Fields(g.get("class"))[1]
	}
	return out
}

func tickTexts(doc *xnode, axis string) []string {
	var out []string
	for _, n := range query(doc, ".hp-axis-"+axis+" text.hp-tick") {
		out = append(out, n.text())
	}
	return out
}

// TestAlignLines aligns three lines over time that differ in all that can
// differ: extents, the width of their labels, a title row, a direct label.
func TestAlignLines(t *testing.T) {
	a := Chart{Y: Axis{Label: "ms"}, Marks: []Mark{Line{Name: "p50", X: minutes(5, 5), Y: []float64{1, 2, 3, 2, 1}}}}
	b := Chart{ShowTitle: true, Title: "B", Marks: []Mark{
		Line{Name: "p95", X: minutes(9, 5), Y: []float64{1e6, 2e6, 3e6, 1, 1, 1, 1, 1, 12345678}},
		Line{Name: "p50", X: minutes(9, 5), Y: []float64{1, 2, 3, 4, 5, 6, 7, 8, 9}},
	}}
	c := Chart{X: Axis{Label: "Time"}, Marks: []Mark{Line{Name: "p95", X: minutes(2, 90), Y: []float64{5, -400}}}}
	in := []Chart{a, b, c}
	_, docs := aligned(t, ShareXY, in...)
	got := allSame(t, docs, hpPlot, hpX, hpY)
	if want := "time " + strconv.FormatInt(t0.UnixMilli(), 10) + " " + strconv.FormatInt(t0.Add(90*time.Minute).UnixMilli(), 10); got[1] != want {
		t.Errorf("x %q, want the union %q", got[1], want)
	}
	if got[2] != "linear -5000000 15000000" {
		t.Errorf("y %q", got[2])
	}
	for _, axis := range []string{"x", "y"} {
		if a, b := tickTexts(docs[0], axis), tickTexts(docs[2], axis); len(a) < 2 || !slices.Equal(a, b) {
			t.Errorf("%s ticks %q and %q", axis, a, b)
		}
	}
	// p50 comes first, so it has slot 1 in every chart, second in b.
	if s := slotsOf(docs[1]); s["p50"] != "hp-s1" || s["p95"] != "hp-s2" {
		t.Errorf("slots %v", s)
	}
	if s := slotsOf(docs[2]); s["p95"] != "hp-s2" {
		t.Errorf("slots %v", s)
	}

	_, docs = aligned(t, ShareX, in...)
	allSame(t, docs, hpPlot, hpX)
	if y := attrsOf(docs, hpY); y[0] != "linear 1 3" || y[2] != "linear -400 100" {
		t.Errorf("ShareX: y %q, want each chart's own", y)
	}
	_, docs = aligned(t, ShareY, in...)
	allSame(t, docs, hpPlot, hpY)
	if x := attrsOf(docs, hpX); x[0] == x[1] || x[1] == x[2] {
		t.Errorf("ShareY: x %q, want each chart's own", x)
	}
	_, docs = aligned(t, ShareNone, in...)
	allSame(t, docs, hpPlot)
	if s := slotsOf(docs[2]); s["p95"] != "hp-s2" {
		t.Errorf("ShareNone: slots %v", s)
	}
}

// TestAlignDomains holds the shared Y domain to what each kind of chart asks
// of its own.
func TestAlignDomains(t *testing.T) {
	x := Floats{0, 1, 2}
	line := func(ys ...float64) Chart { return Chart{Marks: []Mark{Line{Name: "l", X: x, Y: ys}}} }
	fixed := func(lo, hi float64, ys ...float64) Chart {
		c := line(ys...)
		c.Y.Domain = [2]float64{lo, hi}
		return c
	}
	with := func(c Chart, f func(*Chart)) Chart { f(&c); return c }
	area := Chart{Marks: []Mark{Area{Name: "l", X: x, Y: []float64{20, 30, 40}}}}
	stacked := Chart{Stack: true, Marks: []Mark{Area{Name: "l", X: x, Y: []float64{20, 30, 40}}, Area{Name: "m", X: x, Y: []float64{20, 30, 60}}}}
	bubbles := Chart{Y: Axis{}, Marks: []Mark{Dot{Name: "l", X: x, Y: []float64{10, 14, 19.9}, Size: []float64{1, 4, 9}}}}
	log := func(c Chart) Chart { c.Y.Log = true; return c }
	for _, tt := range []struct {
		name   string
		charts []Chart
		x, y   string
	}{
		{"union, rounded once", []Chart{line(12, 13, 14), line(97, 55, 41)}, "linear 0 2", "linear 0 100"},
		{"an area brings zero", []Chart{line(52, 53, 54), area}, "linear 0 2", "linear 0 60"},
		{"after stacking", []Chart{line(1, 2, 3), stacked}, "linear 0 2", "linear 0 100"},
		{"Axis.Zero of one", []Chart{line(52, 53, 54), with(line(51, 52, 53), func(c *Chart) { c.Y.Zero = true })}, "linear 0 2", "linear 0 60"},
		{"a fixed domain that holds all", []Chart{line(12, 13, 14), fixed(3, 97, 1, 2, 3)}, "linear 0 2", "linear 3 97"},
		{"two fixed domains", []Chart{fixed(3, 50, 4, 5, 6), fixed(40, 97, 1, 2, 3)}, "linear 0 2", "linear 3 97"},
		{"a fixed domain that does not", []Chart{line(12, 13, 114), fixed(3, 97, 1, 2, 3)}, "linear 0 2", "linear 0 120"},
		{"a fixed domain, reversed", []Chart{line(12, 13, 14), fixed(97, 3, 1, 2, 3)}, "linear 0 2", "linear 3 97"},
		{"data outside a fixed domain", []Chart{line(12, 13, 14), fixed(3, 97, 1, 2, 3000)}, "linear 0 2", "linear 3 97"},
		{"all zeros", []Chart{{Marks: []Mark{Area{Name: "l", X: x, Y: []float64{0, 0, 0}}}}, area}, "linear 0 2", "linear 0 40"},
		{"nothing but zeros", []Chart{{Marks: []Mark{Area{Name: "l", X: x, Y: []float64{0, 0, 0}}}}, line(0, 0, 0)}, "linear 0 2", "linear 0 1"},
		{"one value each", []Chart{line(5, 5, 5), line(5, 5, 5)}, "linear 0 2", "linear 4.4 5.6"},
		{"a rule counts", []Chart{line(1, 2, 3), with(line(1, 2, 3), func(c *Chart) { c.Marks = append(c.Marks, RuleY{Y: 38}) })}, "linear 0 2", "linear 0 40"},
		{"log", []Chart{log(line(3, 40, 400)), log(line(0, 4000, 80000))}, "linear 0 2", "log 2 100000"},
		{"bins are not rounded", []Chart{{Marks: []Mark{Bins{Name: "l", Edges: Floats{0.5, 1.5, 2.5}, Y: []float64{3, 4}}}}, line(1, 2, 3)}, "linear 0 2.5", "linear 0 4"},
		{"missing values", []Chart{line(nan, 13, 14), line(math.Inf(1), 55, 1e301)}, "linear 0 2", "linear 10 60"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, docs := aligned(t, ShareXY, tt.charts...)
			got := allSame(t, docs, hpPlot, hpX, hpY)
			if got[1] != tt.x || got[2] != tt.y {
				t.Errorf("domains %q, %q; want %q, %q", got[1], got[2], tt.x, tt.y)
			}
		})
	}

	// Every bubble of every chart is whole, though the shared domain is wider
	// than the one its own chart fitted it in.
	far := with(bubbles, func(c *Chart) {
		c.Marks = []Mark{Dot{Name: "l", X: Floats{0, 90}, Y: []float64{0.1, 400}, Size: []float64{100, 3}}}
	})
	for _, isLog := range []bool{false, true} {
		b, f := bubbles, far
		b.Y.Log, f.Y.Log = isLog, isLog
		out, docs := aligned(t, ShareXY, b, f)
		allSame(t, docs, hpPlot, hpX, hpY)
		for i := range out {
			p := mustPlan(t, &out[i])
			for _, s := range p.series {
				for k, r := range s.rad {
					x, y := s.at(k)
					if !isLog && (s.y[k] < 1 || s.x.(Floats)[k] == 0) { // at zero, which a domain does not cross
						continue
					}
					if y-r < p.t-0.1 || y+r > p.b+0.1 {
						t.Errorf("log %v, chart %d: bubble %d of radius %v at %v is cut by the plot %v to %v (%v)", isLog, i, k, r, y, p.t, p.b, x)
					}
				}
			}
			if out[i].Bubble.Max != 100 {
				t.Errorf("Bubble.Max %v, want the largest of all", out[i].Bubble.Max)
			}
			if n := len(p.yTicks); n < 2 {
				t.Errorf("%d y ticks", n)
			}
		}
	}
}

// TestAlignThenAnotherDomain checks that a chart Align has returned takes
// another domain as any chart does: the tick step that came with bubbles'
// shared domain goes with that domain only.
func TestAlignThenAnotherDomain(t *testing.T) {
	bubbles := func(ys ...float64) Chart {
		return Chart{Marks: []Mark{Dot{Name: "l", X: Floats{0, 1, 2}, Y: ys, Size: []float64{1, 4, 9}}}}
	}
	out, _ := aligned(t, ShareXY, bubbles(100, 140, 199), bubbles(300, 140, 990))
	if out[0].Y.shared.step == 0 || out[0].X.shared.step == 0 {
		t.Fatal("the bubbles extended no domain")
	}
	for _, d := range [][2]float64{{0, 1e6}, {150, 260}, {0.5, 0.9}, {}} {
		c := out[0]
		c.X.Domain, c.Y.Domain = d, d
		own := c
		own.X.shared, own.Y.shared = sharedAxis{}, sharedAxis{}
		if got, want := mustRender(t, &c), mustRender(t, &own); !bytes.Equal(got, want) {
			doc, plain := checkedDoc(t, &c), checkedDoc(t, &own)
			t.Errorf("domain %v: ticks %q and %q, want %q and %q", d, tickTexts(doc, "x"), tickTexts(doc, "y"), tickTexts(plain, "x"), tickTexts(plain, "y"))
		}
	}
}

// TestAlignCategories checks the one list of categories, and that a chart
// keeps the places of those it lacks.
func TestAlignCategories(t *testing.T) {
	bars := func(cats ...string) Chart {
		c := Chart{ID: strings.Join(cats, "")}
		m := Bar{Name: "Spend", X: cats}
		for i := range cats {
			m.Y = append(m.Y, float64(10*i+10))
		}
		c.Marks = []Mark{m}
		return c
	}
	out, docs := aligned(t, ShareXY, bars("Jan", "Mar"), bars("Jan", "Feb", "Mar"), bars("Dec", "Jan"), bars("x"))
	want := Categories{"Dec", "Jan", "Feb", "Mar", "x"}
	for i := range out {
		if !slices.Equal(out[i].X.Categories, want) {
			t.Fatalf("chart %d: categories %q, want %q", i, out[i].X.Categories, want)
		}
	}
	allSame(t, docs, hpPlot, hpX, hpY)
	_, tips, table := bubbleDOM(t, &out[0])
	if got, want := entryTexts(t, tips), []string{"–", "10", "–", "20", "–"}; !slices.Equal(got, want) {
		t.Errorf("rows %q, want %q", got, want)
	}
	if got := tableRows(table); len(got) != 6 || got[1] != "Dec | – no data" || got[2] != "Jan | 10" {
		t.Errorf("table %q", got)
	}
	// The columns still belong to the caller, and no two charts share a list.
	out[0].X.Categories[0] = "changed"
	if out[1].X.Categories[0] != "Dec" {
		t.Error("two charts share one list of categories")
	}
	out, _ = aligned(t, ShareY, bars("Jan", "Mar"), bars("Feb"))
	if out[0].X.Categories != nil {
		t.Errorf("ShareY gave categories %q", out[0].X.Categories)
	}
}

func TestMergeOrder(t *testing.T) {
	for _, tt := range []struct{ lists, want string }{
		{"", ""},
		{"abc", "abc"},
		{"abc abc", "abc"},
		{"ac abc", "abc"},
		{"bc ab", "abc"},
		{"ab bc", "abc"},
		{"ab cd", "abcd"},
		{" ab", "ab"},
		{"abc xyb", "axybc"},
		{"abd cd", "abcd"},
		{"ab ba", "ab"},     // the first list's order stands
		{"abc cxa", "abcx"}, // x after c, as in its list
		{"d abcd ef", "abcdef"},
		{"c bc ac abc", "abc"}, // the last list tells a from b
		{"ad de abcf af abef", "abcdef"},
		{"c bc ac abc ba", "abc"}, // too late to tell otherwise
		{"cab bc ad da", "cadb"},
	} {
		var lists [][]string
		for _, l := range strings.Split(tt.lists, " ") {
			lists = append(lists, strings.Split(l, ""))
		}
		if got := strings.Join(mergeOrder(lists), ""); got != tt.want {
			t.Errorf("%q: %q, want %q", tt.lists, got, tt.want)
		}
	}

	// Lists that leave out some of one order keep it, all of them.
	rnd := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		lists := make([][]string, 2+rnd.IntN(5))
		for i := range lists {
			for c := range 70 { // more than a word of bits
				if rnd.IntN(9) == 0 {
					lists[i] = append(lists[i], strconv.Itoa(c))
				}
			}
		}
		at := map[string]int{}
		for i, s := range mergeOrder(lists) {
			at[s] = i
		}
		for _, l := range lists {
			if !slices.IsSortedFunc(l, func(a, b string) int { return at[a] - at[b] }) {
				t.Fatalf("%q: %q is out of order in %q", lists, l, mergeOrder(lists))
			}
		}
	}
}

// TestAlignSteps checks that waterfalls that each leave out some of one
// sequence of steps are aligned, though only the last tells it whole.
func TestAlignSteps(t *testing.T) {
	steps := func(cats ...string) Chart {
		return Chart{Marks: []Mark{Waterfall{Name: "Cash", X: cats, Y: make([]float64, len(cats))}}}
	}
	out, _ := aligned(t, ShareXY, steps("Refunds", "Tax"), steps("Sales", "Tax"), steps("Sales", "Refunds", "Tax"))
	if got := out[0].X.Categories; !slices.Equal(got, Categories{"Sales", "Refunds", "Tax"}) {
		t.Errorf("steps %q", got)
	}
}

// TestAlignEmpty checks that a chart waiting for data draws the shared axes,
// has no say in the domains and says that it is empty, for every x kind, and
// that charts that all wait are left as they are.
func TestAlignEmpty(t *testing.T) {
	x := map[string]Values{"linear": Floats{3, 9}, "time": minutes(2, 5), "band": Categories{"a", "b"}}
	for _, kind := range mapKeys(x) {
		full := Chart{Marks: []Mark{Line{Name: "a", X: x[kind], Y: []float64{100, 200}}}}
		for name, empty := range map[string]Chart{
			"no points":  {Marks: []Mark{Line{Name: "a"}}},
			"no marks":   {},
			"no values":  {Marks: []Mark{Line{Name: "a", X: x[kind], Y: []float64{nan, nan}}}},
			"only rules": {Marks: []Mark{RuleX{X: x[kind]}}},
		} {
			out, docs := aligned(t, ShareXY, full, empty, empty)
			got := allSame(t, docs, hpPlot, hpX, hpY)
			if !strings.HasPrefix(got[1], kind) || got[2] != "linear 100 200" {
				t.Errorf("%s, %s: domains %q", kind, name, got)
			}
			if a, b := tickTexts(docs[0], "x"), tickTexts(docs[1], "x"); len(a) == 0 || !slices.Equal(a, b) {
				t.Errorf("%s, %s: x ticks %q and %q", kind, name, a, b)
			}
			if n := len(query(docs[1], ".hp-empty")); n != 1 {
				t.Errorf("%s, %s: %d times No data", kind, name, n)
			}
			if d := description(t, &out[1]); !strings.Contains(d, "No data.") && !strings.HasPrefix(d, "Empty chart.") {
				t.Errorf("%s, %s: description %q", kind, name, d)
			}
			if rows := tableRowHeads(t, &out[1]); len(rows) != 0 {
				t.Errorf("%s, %s: table rows %q", kind, name, rows)
			}
		}
	}
	wait := Chart{Marks: []Mark{Line{Name: "a", X: Times{}}}}
	out, docs := aligned(t, ShareXY, wait, wait)
	if x := attrsOf(docs, hpX); x[0] != "" || !out[0].X.TimeDomain[0].IsZero() {
		t.Errorf("x %q before the first point of any chart", x)
	}
}

// TestAlignColors checks that a name keeps one color, whatever its place,
// its mark and its bytes.
func TestAlignColors(t *testing.T) {
	l := func(name string, slot int) Line { return Line{Name: name, X: Floats{1}, Y: []float64{1}, Slot: slot} }
	ab := Categories{"a", "b", "rest"}
	abc := []float64{3, 2, 1}
	chart := func(ms ...Mark) Chart { return Chart{Marks: ms} }
	div := func(name string, neutral bool) Diverging {
		return Diverging{Name: name, X: ab, Y: abc, Neutral: neutral}
	}
	for _, tt := range []struct {
		name   string
		charts []Chart
		want   []string // per chart, "name=slot" in drawing order
	}{
		{"by appearance", []Chart{chart(l("a", 0)), chart(l("b", 0), l("a", 0))}, []string{"a=1", "b=2 a=1"}},
		{"a pin in a later chart", []Chart{chart(l("a", 0), l("b", 0)), chart(l("a", 2))}, []string{"a=2 b=1", "a=2"}},
		{"one pin twice", []Chart{chart(l("a", 3)), chart(&Line{Name: "a", Slot: 3})}, []string{"a=3", "a=3"}},
		{"bytes the client sees alike", []Chart{chart(l("\xfe", 0)), chart(l("x", 0), l("\xff", 0))}, []string{"�=1", "x=2 �=1"}},
		{"markup", []Chart{chart(l(`"><script>`, 0)), chart(l("</g>", 0), l(`"><script>`, 0))}, []string{`"><script>=1`, `</g>=2 "><script>=1`}},
		{"no names", []Chart{chart(l("", 0)), chart(l("", 0), l("", 0))}, []string{"Series 1=1", "Series 1=1 Series 2=2"}},
		{"one name twice", []Chart{chart(l("a", 0), l("a", 0)), chart(l("b", 0), l("a", 0))}, []string{"a=1 a=2", "b=3 a=1"}},
		{"other marks", []Chart{chart(l("a", 0)), chart(Funnel{Name: "b", X: ab, Y: abc}), chart(Gauge{Name: "a", Max: 1}), chart(Heatmap{Name: "z"})}, []string{"a=1", "b=2", "a=1", "z=1"}},
		{"slices, and the rest last", []Chart{chart(Pie{X: ab, Y: abc, Other: "rest"}), chart(l("c", 0), l("b", 0))}, []string{"a=1 b=2 rest=4", "c=3 b=2"}},
		{"a pinned slice", []Chart{chart(Pie{X: ab, Y: abc, Slots: []int{0, 0, 1}}), chart(l("rest", 0))}, []string{"a=2 b=3 rest=1", "rest=1"}},
		{"groups of leaves", []Chart{chart(Treemap{Name: "b", X: ab, Y: abc}, Treemap{Name: "a", X: ab, Y: abc}), chart(l("a", 0))}, []string{"b=1 a=2", "a=2"}},
		{"the neutral level last", []Chart{chart(div("no", false), div("so so", true), div("yes", false)), chart(l("d", 0))}, []string{"no=1 so so=4 yes=2", "d=3"}},
	} {
		_, docs := aligned(t, ShareNone, tt.charts...)
		for i, d := range docs {
			var got []string
			for _, g := range query(d, "g.hp-series") {
				got = append(got, g.get("data-hp-series")+"="+strings.TrimPrefix(strings.Fields(g.get("class"))[1], "hp-s"))
			}
			if s := strings.Join(got, " "); s != tt.want[i] {
				t.Errorf("%s: chart %d has %q, want %q", tt.name, i, s, tt.want[i])
			}
		}
	}
}

// TestAlignShapes checks that a Dumbbell's name has one shape as it has one
// color, whatever its place in a chart and whether others are missing.
func TestAlignShapes(t *testing.T) {
	d := func(name, symbol string) Dumbbell {
		return Dumbbell{Name: name, X: Categories{"x"}, Y: []float64{1}, Symbol: symbol}
	}
	chart := func(ms ...Mark) Chart { return Chart{Marks: ms} }
	for _, tt := range []struct {
		name   string
		charts []Chart
		want   []string // per chart, "name=symbol" in mark order
	}{
		{"a chart lacks one", []Chart{chart(d("a", ""), d("b", ""), d("c", "")), chart(d("a", ""), d("c", ""))}, []string{"a=circle b=diamond c=square", "a=circle c=square"}},
		{"another order", []Chart{chart(d("a", ""), d("b", "")), chart(&Dumbbell{Name: "b"}, d("a", ""))}, []string{"a=circle b=diamond", "b=diamond a=circle"}},
		{"set in a later chart", []Chart{chart(d("a", ""), d("b", "")), chart(d("b", "circle"), d("a", ""))}, []string{"a=diamond b=circle", "b=circle a=diamond"}},
		{"set in both", []Chart{chart(d("a", "x"), d("b", "")), chart(d("a", "square"), d("b", ""))}, []string{"a=x b=circle", "a=square b=circle"}},
		{"color alone", []Chart{chart(d("a", "circle"), d("b", "circle")), chart(d("b", ""), d("a", ""))}, []string{"a=circle b=circle", "b=circle a="}},
		{"two names that ask for one", []Chart{chart(d("a", "x"), d("b", "")), chart(d("b", "x"), d("a", ""))}, []string{"a=x b=", "b=x a="}},
		{"more names than shapes", []Chart{
			chart(d("a", ""), d("b", ""), d("c", "")), chart(d("d", ""), d("e", ""), d("f", "")), chart(d("a", ""), d("g", "")),
		}, []string{"a=circle b=diamond c=square", "d=triangle e=triangle-down f=x", "a=circle g="}},
		{"no names", []Chart{chart(d("", ""), d("", "")), chart(d("", ""), d("", ""))}, []string{"=circle =diamond", "=circle =diamond"}},
	} {
		if b, ok := tt.charts[1].Marks[0].(*Dumbbell); ok {
			b.X, b.Y = Categories{"x"}, []float64{2}
		}
		out, _ := aligned(t, ShareNone, tt.charts...)
		for i := range out {
			var got []string
			for _, m := range out[i].Marks {
				got = append(got, m.(Dumbbell).Name+"="+m.(Dumbbell).Symbol)
			}
			// A chart's own shapes differ, unless it asks for one twice.
			own := map[string]bool{}
			for _, s := range mustPlan(t, &out[i]).series {
				if own[s.symName] && (i > 0 || tt.name != "color alone") {
					t.Errorf("%s: chart %d draws two series as a %s", tt.name, i, s.symName)
				}
				own[s.symName] = true
			}
			if s := strings.Join(got, " "); s != tt.want[i] {
				t.Errorf("%s: chart %d has %q, want %q", tt.name, i, s, tt.want[i])
			}
		}
	}
}

func TestAlignErrors(t *testing.T) {
	x := Floats{1, 2}
	ys := []float64{1, 2}
	ab := Categories{"a", "b"}
	l := func(name string, slot int) Chart {
		return Chart{Marks: []Mark{Line{Name: name, X: x, Y: ys, Slot: slot}}}
	}
	of := func(ms ...Mark) Chart { return Chart{Marks: ms} }
	nine := make([]Chart, 9)
	for i := range nine {
		nine[i] = l(strconv.Itoa(i), 0)
	}
	log := l("a", 0)
	log.Y.Log = true
	logX := l("a", 0)
	logX.X.Log = true
	heat := func(edges []float64, rows ...string) Chart {
		return of(Heatmap{Name: "h", X: slices.Repeat(Categories{"c"}, len(rows)), Rows: rows, Y: make([]float64, len(rows)), Thresholds: edges})
	}
	tall := make([]string, 1500)
	for i := range tall {
		tall[i] = "r" + strconv.Itoa(i)
	}
	tall2 := slices.Clone(tall)
	for i := range tall2 {
		tall2[i] = "s" + strconv.Itoa(i)
	}
	for _, tt := range []struct {
		name   string
		charts []Chart
		share  Share
		want   string // "" for no error
	}{
		{"none", nil, ShareXY, "hyperplot: Align takes 1 to 64 charts, not 0"},
		{"65", make([]Chart, 65), ShareXY, "hyperplot: Align takes 1 to 64 charts, not 65"},
		{"64", make([]Chart, 64), ShareXY, ""},
		{"a share below", make([]Chart, 1), -1, "hyperplot: unknown Share -1"},
		{"a share above", make([]Chart, 1), 4, "hyperplot: unknown Share 4"},
		{"a chart's own error", []Chart{{}, {}, of(Line{Name: "p", X: x})}, ShareXY, `hyperplot: chart 2: mark 0 (Line "p"): X has 2 values but Y has 0`},
		{"a nil mark", []Chart{{}, of(nil)}, ShareXY, "hyperplot: chart 1: mark 0 is nil"},
		{"one name, two pins", []Chart{l("p95", 1), {}, l("p95", 3)}, ShareXY, `hyperplot: chart 2: mark 0 (Line "p95"): slot 3, but chart 0 pins "p95" to slot 1`},
		{"two names, one pin", []Chart{l("a", 1), l("b", 1)}, ShareNone, `hyperplot: chart 1: mark 0 (Line "b"): slot 1, but chart 0 pins "a" to slot 1`},
		{"two unnamed, two pins", []Chart{l("", 1), l("", 2)}, ShareNone, `hyperplot: chart 1: mark 0 (Line): slot 2, but chart 0 pins series 1 to slot 1`},
		{"a slice's pin", []Chart{l("b", 1), of(Pie{X: ab, Y: ys, Slots: []int{0, 2}})}, ShareNone, `hyperplot: chart 1: mark 0 (Pie): category "b": slot 2, but chart 0 pins "b" to slot 1`},
		{"nine names", nine, ShareXY, `hyperplot: the charts have 9 series names; at most 8 can be told apart by color, so name each series for what it measures and say in Title what sets its chart apart`},
		{"eight names", nine[:8], ShareXY, ""},
		{"kinds", []Chart{{}, l("a", 0), of(Bar{Name: "a", X: ab, Y: ys})}, ShareXY, `hyperplot: chart 2: mark 0 (Bar "a") has Categories x values, but chart 1 has Floats; charts that share X need one kind`},
		{"kinds without data", []Chart{of(Line{X: Times{}}), l("a", 0)}, ShareX, `hyperplot: chart 1: mark 0 (Line "a") has Floats x values, but chart 0 has Times; charts that share X need one kind`},
		{"kinds, a radar", []Chart{l("a", 0), of(Radar{X: Categories{"a", "b", "c"}, Y: []float64{1, 2, 3}})}, ShareX, `hyperplot: chart 1: mark 0 (Radar) has Categories x values, but chart 0 has Floats; charts that share X need one kind`},
		{"kinds, a rule", []Chart{l("a", 0), of(RuleX{X: minutes(1, 1)})}, ShareX, `hyperplot: chart 1: mark 0 (RuleX) has Times x values, but chart 0 has Floats; charts that share X need one kind`},
		{"kinds, a list", []Chart{l("a", 0), {X: Axis{Categories: ab}}}, ShareX, `hyperplot: chart 1: X.Categories has Categories x values, but chart 0 has Floats; charts that share X need one kind`},
		{"kinds not shared", []Chart{l("a", 0), of(Bar{Name: "a", X: ab, Y: ys})}, ShareY, ""},
		{"kinds beside a pie", []Chart{of(Pie{X: ab, Y: ys}), l("c", 0), of(Gauge{Max: 1, Name: "g"})}, ShareXY, ""},
		{"log and linear y", []Chart{l("a", 0), log}, ShareY, `hyperplot: chart 1: the Y axis is log, but chart 0's is linear; charts that share it need one scale`},
		{"log and linear x", []Chart{logX, l("a", 0)}, ShareXY, `hyperplot: chart 1: the X axis is linear, but chart 0's is log; charts that share it need one scale`},
		{"log and linear, not shared", []Chart{l("a", 0), log}, ShareX, ""},
		{"a waterfall in another order", []Chart{of(Waterfall{X: ab, Y: ys}), of(Waterfall{X: Categories{"b", "a"}, Y: ys})}, ShareXY, `hyperplot: chart 1: mark 0 (Waterfall): X.Categories lists "a" before "b"; keep the order of the steps, since each follows from the one before`},
		{"thresholds", []Chart{heat([]float64{1, 2}, "r"), heat(nil, "r"), heat([]float64{1, 3}, "r")}, ShareXY, `hyperplot: chart 2: mark 0 (Heatmap "h"): Thresholds differ from chart 0's; charts that share Y color by one set`},
		{"thresholds, not shared", []Chart{heat([]float64{1, 2}, "r"), heat([]float64{1, 3}, "r")}, ShareX, ""},
		{"too many cells together", []Chart{heat(nil, tall...), heat(nil, tall2...)}, ShareXY, `hyperplot: chart 0: mark 0 (Heatmap "h"): with the rows and columns of the other charts, 3000 rows by 1 columns are 3000 cells, more than 2000`},
		{"too many spokes together", []Chart{of(Radar{X: Categories{"1", "2", "3", "4", "5", "6", "7"}, Y: make([]float64, 7)}), of(Radar{X: Categories{"a", "b", "c", "d", "e", "f"}, Y: make([]float64, 6)})}, ShareX, `hyperplot: chart 0: the chart has 13 spokes; a radar needs 3 to 12`},
	} {
		out, err := Align(tt.charts, tt.share)
		if tt.want != "" {
			if err == nil || err.Error() != tt.want || out != nil {
				t.Errorf("%s: error %v\nwant %s", tt.name, err, tt.want)
			}
			if tt.name == "nine names" && !errors.Is(err, ErrTooManySeries) {
				t.Errorf("%s: not an ErrTooManySeries", tt.name)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
	tenBars := Chart{}
	for i := range 10 {
		tenBars.Marks = append(tenBars.Marks, Bar{Name: strconv.Itoa(i), X: ab, Y: ys})
	}
	if _, err := Align([]Chart{{}, tenBars}, ShareXY); !errors.Is(err, ErrTooManySeries) || !strings.HasPrefix(err.Error(), "hyperplot: chart 1: too many series") {
		t.Errorf("a chart's ErrTooManySeries became %v", err)
	}
}

// alignable are charts of every kind of mark, in pairs that differ in their
// data, their labels and their header rows.
func alignable() map[string][2]Chart {
	x, more := quarters[:3], Categories{"Q2", "Q3", "A quarter with a long name"}
	a, b := []float64{4, 7, 5}, []float64{2000, 3000, 6000}
	title := func(c Chart) Chart {
		c.Title, c.ShowTitle, c.Y.Label, c.Legend = "Panel", true, "Spend", LegendShow
		return c
	}
	of := func(ms ...Mark) Chart { return Chart{Marks: ms} }
	turned := func(c Chart) Chart { c.Horizontal = true; return c }
	return map[string][2]Chart{
		"line":            {of(Line{Name: "a", X: x, Y: a}), title(of(Line{Name: "a", X: more, Y: b}))},
		"bar":             {of(Bar{Name: "a", X: x, Y: a}), title(of(Bar{Name: "b", X: more, Y: b}))},
		"horizontal bar":  {turned(of(Bar{Name: "a", X: x, Y: a})), turned(title(of(Bar{Name: "b", X: more, Y: b}, RuleY{Y: 9, Label: "goal"})))},
		"dot":             {of(Dot{Name: "a", X: Floats(a), Y: a}), title(of(Dot{Name: "a", X: Floats(b), Y: b}))},
		"waterfall":       {of(Waterfall{Name: "a", X: x, Y: a}), title(of(Waterfall{Name: "a", X: x, Y: b}))},
		"box":             {of(Box{Name: "a", X: x[:1], Samples: [][]float64{a}}), title(of(Box{Name: "a", X: more[:1], Samples: [][]float64{b}}))},
		"candle":          {of(Candle{Name: "a", X: minutes(3, 5), Open: a, High: []float64{9, 9, 9}, Low: []float64{1, 1, 1}, Close: a}), title(of(Candle{Name: "a", X: minutes(2, 90), Open: a[:2], High: []float64{99, 99}, Low: []float64{1, 1}, Close: a[:2]}))},
		"bins":            {of(Bins{Name: "a", Edges: Floats{0, 1, 2, 3}, Y: a}), title(of(Bins{Name: "a", Edges: Floats{2, 4, 6, 8}, Y: b}))},
		"cells":           {of(Cells{Size: 1, Cols: 3, Values: a, Thresholds: []float64{5}}), title(of(Cells{X0: 5, Y0: 5, Size: 2, Cols: 1, Values: b, Thresholds: []float64{5}}))},
		"bullet":          {of(Bullet{Name: "a", X: x, Y: a, Target: a}), title(of(Bullet{Name: "a", X: more, Y: b, Ranges: []Range{{To: 9000, Label: "ok"}}}))},
		"dumbbell":        {of(Dumbbell{Name: "a", X: x, Y: a}, Dumbbell{Name: "b", X: x, Y: b}), title(of(Dumbbell{Name: "b", X: more, Y: a}, Dumbbell{Name: "a", X: more, Y: a}))},
		"diverging":       {of(Diverging{Name: "a", X: x, Y: a}, Diverging{Name: "b", X: x, Y: b}), title(of(Diverging{Name: "a", X: more, Y: b}, Diverging{Name: "b", X: more, Y: a}))},
		"horizontal dumb": {turned(of(Dumbbell{Name: "a", X: x, Y: a}, Dumbbell{Name: "b", X: x, Y: b})), turned(title(of(Dumbbell{Name: "b", X: more, Y: a}, Dumbbell{Name: "a", X: more, Y: a})))},
		"pie":             {of(Pie{X: x, Y: a}), title(of(Pie{X: more, Y: b, Hole: 0.6}))},
		"gauge":           {of(Gauge{Name: "a", Value: 3, Max: 10}), title(of(Gauge{Name: "a", Value: 3000, Max: 10000, Ranges: []Range{{To: 10, Label: "ok"}}}))},
		"treemap":         {of(Treemap{X: x, Y: a}), title(of(Treemap{X: more, Y: b}))},
		"funnel":          {of(Funnel{Name: "a", X: x, Y: []float64{9, 5, 1}}), title(of(Funnel{Name: "a", X: more, Y: []float64{90000, 5, 1}}))},
		"heatmap":         {of(Heatmap{Name: "a", X: x, Rows: Categories{"r", "r", "s"}, Y: a}), title(of(Heatmap{Name: "a", X: more, Rows: Categories{"s", "a long row name", "s"}, Y: b, ShowValues: true}))},
		"radar":           {of(Radar{Name: "a", X: x, Y: a}), title(of(Radar{Name: "a", X: more, Y: b}))},
		"units":           {of(Units{Name: "a", X: x, Y: a}), title(of(Units{Name: "a", X: more, Y: b}))},
	}
}

// TestAlignMarks aligns two charts of every kind of mark, one with a header
// and other labels than its partner, and holds what they share to be the
// same, their data to be their own, and the charts given to be untouched.
func TestAlignMarks(t *testing.T) {
	pairs, fresh := alignable(), alignable()
	for _, name := range mapKeys(pairs) {
		for share := ShareXY; share <= ShareNone; share++ {
			for _, height := range []float64{0, 260} {
				t.Run(fmt.Sprintf("%s/%d/%v", name, share, height), func(t *testing.T) {
					pair := pairs[name]
					pair[0].Height, pair[1].Height = height, height
					out, docs := aligned(t, share, pair[:]...)
					want := fresh[name]
					want[0].Height, want[1].Height = height, height
					if !reflect.DeepEqual(pair, want) {
						t.Error("Align changed its charts")
					}
					attrs := []string{hpPlot}
					if share == ShareXY {
						attrs = append(attrs, hpX, hpY)
					}
					rowsDiffer := height == 0 && (share == ShareY || share == ShareNone)
					if n := []int{len(mustPlan(t, &out[0]).cats), len(mustPlan(t, &out[1]).cats)}; n[0] == n[1] || !rowsDiffer {
						allSame(t, docs, attrs...)
					}
					// Aligned again, they stay as they are.
					again, err := Align(out, share)
					if err != nil {
						t.Fatal(err)
					}
					for i := range out {
						if !bytes.Equal(mustRender(t, &out[i]), mustRender(t, &again[i])) {
							t.Errorf("chart %d is drawn differently when aligned twice", i)
						}
					}
				})
			}
		}
	}
}

// TestAlignElements checks what marks without axes share: the scale of
// radars, the rows and the colors of heatmaps, and the icons of Units.
func TestAlignElements(t *testing.T) {
	pairs := alignable()
	r := pairs["radar"]
	out, _ := aligned(t, ShareXY, r[0], r[1], Chart{Marks: []Mark{Radar{Name: "a"}}})
	for i := range out {
		if out[i].Y.Domain != ([2]float64{0, 6000}) || len(out[i].X.Categories) != 4 {
			t.Errorf("radar %d: %v over %q", i, out[i].Y.Domain, out[i].X.Categories)
		}
	}
	r[0].Y.Domain = [2]float64{0, 7000}
	out, _ = aligned(t, ShareXY, r[0], r[1])
	if out[1].Y.Domain != ([2]float64{0, 7000}) {
		t.Errorf("radar: %v, want the fixed domain, which holds the rest", out[1].Y.Domain)
	}
	out, _ = aligned(t, ShareX, pairs["radar"][0], pairs["radar"][1])
	if out[0].Y.Domain != ([2]float64{}) {
		t.Errorf("ShareX fixed a radar's scale: %v", out[0].Y.Domain)
	}

	h := pairs["heatmap"]
	empty := Chart{Marks: []Mark{Heatmap{Name: "a"}}}
	out, docs := aligned(t, ShareXY, h[0], h[1], empty)
	for i, d := range docs {
		m := out[i].Marks[0].(Heatmap)
		if !slices.Equal(m.Thresholds, out[0].Marks[0].(Heatmap).Thresholds) || len(m.Thresholds) == 0 {
			t.Errorf("heatmap %d: thresholds %v", i, m.Thresholds)
		}
		if got := tickTexts(d, "y"); !slices.Equal(got, []string{"r", "a long row name", "s"}) && !slices.Equal(got, []string{"r", "s", "a long row name"}) {
			t.Errorf("heatmap %d: rows %q", i, got)
		}
		if n := len(query(d, ".hp-cell")); n != 12 {
			t.Errorf("heatmap %d: %d cells, want 3 rows by 4 columns", i, n)
		}
	}
	if n := len(query(docs[2], "path.hp-nodata")); n < 12 {
		t.Errorf("the empty heatmap has %d cells without data", n)
	}
	h[1].Y.Domain = [2]float64{0, 10000}
	out, _ = aligned(t, ShareY, h[0], h[1])
	if got := out[0].Marks[0].(Heatmap).Thresholds; !slices.Equal(got, []float64{2000, 4000, 6000, 8000}) {
		t.Errorf("heatmap: thresholds %v from a fixed domain", got)
	}

	u := pairs["units"]
	out, docs = aligned(t, ShareXY, u[0], u[1])
	if a, b := out[0].Marks[0].(Units).Per, out[1].Marks[0].(Units).Per; a != b || a < 10 {
		t.Errorf("units: Per %v and %v", a, b)
	}
	if n := len(query(docs[0], ".hp-legend-item")); n == 0 {
		t.Error("the first chart does not say what an icon stands for")
	}
	out, _ = aligned(t, ShareX, u[0], u[1])
	if a := out[0].Marks[0].(Units).Per; a != 0 {
		t.Errorf("units: Per %v where Y is not shared", a)
	}
}

// TestAlignOneUnits checks that the only Units of a figure keep their own
// Per, and say that they raised it.
func TestAlignOneUnits(t *testing.T) {
	x := Categories{"a", "b", "c"}
	c := Chart{Marks: []Mark{Units{Name: "u", X: x, Y: []float64{4000, 2000, 9000}, Per: 10}}}
	want := descOf(checkedDoc(t, &c))
	_, docs := aligned(t, ShareXY, Chart{Marks: []Mark{Pie{X: x, Y: []float64{1, 2, 3}}}}, c)
	if got := descOf(docs[1]); got != want || !strings.Contains(want, "raised from 10") {
		t.Errorf("described as %q, alone as %q", got, want)
	}
}

// TestAlignManyAndSmall aligns 64 charts of a phone's and of a thumbnail's
// size, each empty, sparse or full, and checks that their plots agree and
// are not lost.
func TestAlignManyAndSmall(t *testing.T) {
	for _, size := range [][2]float64{{640, 320}, {320, 160}, {120, 80}, {50, 50}} {
		charts := make([]Chart, 64)
		for i := range charts {
			x := minutes(i%7, 5)
			y := make([]float64, len(x))
			for k := range y {
				y[k] = float64(k * i * i)
			}
			charts[i] = Chart{Width: size[0], Height: size[1], Marks: []Mark{Line{Name: "Requests", X: x, Y: y}, Line{Name: "Errors", X: x, Y: y[:len(x)]}}}
		}
		out, docs := aligned(t, ShareXY, charts...)
		allSame(t, docs, hpPlot, hpX, hpY)
		p := mustPlan(t, &out[63])
		if p.r-p.l < size[0]/5 || p.b-p.t < size[1]/6 {
			t.Errorf("%v: a plot of %v by %v", size, p.r-p.l, p.b-p.t)
		}
	}
}

// TestAlignSizes checks charts of different sizes: they keep their sizes and
// line up by their margins.
func TestAlignSizes(t *testing.T) {
	pair := alignable()["line"]
	pair[0].Width, pair[1].Height = 300, 500
	out, _ := aligned(t, ShareXY, pair[:]...)
	a, b := mustPlan(t, &out[0]), mustPlan(t, &out[1])
	if a.w != 300 || b.h != 500 {
		t.Errorf("sizes %v and %v changed", a.w, b.h)
	}
	if d := widest(Margins{}, a.frame); d != widest(Margins{}, b.frame) {
		t.Errorf("margins %v and %v", a.frame, b.frame)
	}

	// Panels of every kind in four sizes settle: aligned again they stay.
	pairs := alignable()
	sizes := [][2]float64{{640, 320}, {320, 200}, {240, 140}, {200, 300}}
	for _, name := range mapKeys(pairs) {
		for share := ShareXY; share <= ShareNone; share++ {
			var charts []Chart
			for i, s := range sizes {
				for _, k := range []int{i % 2, 1 - i%2} {
					c := pairs[name][k]
					c.Width, c.Height = s[0], s[1]
					charts = append(charts, c)
				}
			}
			out, docs := aligned(t, share, charts...)
			again, err := Align(out, share)
			if err != nil {
				t.Fatal(err)
			}
			for i := range out {
				if i%2 == 1 {
					allSame(t, docs[i-1:i+1], hpPlot)
				}
				if !bytes.Equal(mustRender(t, &out[i]), mustRender(t, &again[i])) {
					t.Errorf("%s, share %d: chart %d is drawn differently when aligned twice", name, share, i)
				}
			}
		}
	}
}

// TestAlignRound checks that round plots of one size get one box, as large as
// every chart has room for, and lose nothing to charts of another size.
func TestAlignRound(t *testing.T) {
	gauge := func(c *Chart) { c.Marks = []Mark{Gauge{Name: "a", Value: 3, Max: 10}} }
	pie := func(c *Chart) {
		c.Marks = []Mark{Pie{X: Categories{"Search", "Direct", "A category with a long name"}, Y: []float64{5, 3, 2}}}
	}
	radar := func(c *Chart) {
		c.Marks = []Mark{Radar{X: Categories{"Speed", "Power", "Range", "Cost", "Comfort"}, Y: []float64{5, 3, 2, 4, 1}}}
	}
	size := func(w, h float64) Chart { return Chart{Width: w, Height: h} }
	titled := func(w, h float64) Chart { return Chart{Width: w, Height: h, Title: "Panel", ShowTitle: true} }
	in := func(m Margins) Chart { return Chart{Width: 320, Height: 200, MinMargins: m} }
	for _, tt := range []struct {
		name   string
		set    func(*Chart)
		charts []Chart
		want   []float64 // the width of each plot; 0 for that of the chart alone
	}{
		{"one large", gauge, []Chart{size(320, 200), size(240, 140), size(240, 140)}, []float64{0, 0, 0}},
		{"one large", pie, []Chart{size(320, 200), size(240, 140), size(240, 140)}, []float64{0, 0, 0}},
		{"one large", radar, []Chart{size(320, 200), size(240, 140), size(240, 140)}, []float64{0, 0, 0}},
		{"one tall", gauge, []Chart{size(320, 200), size(320, 400)}, []float64{0, 0}},
		// There is room below for the plot that a title pushes down.
		{"a title over room", gauge, []Chart{size(200, 200), titled(200, 200)}, []float64{194, 194}},
		{"a title over room", pie, []Chart{size(300, 300), titled(300, 300)}, []float64{0, 0}},
		{"a title over room", radar, []Chart{size(200, 300), titled(200, 300)}, []float64{0, 0}},
		{"two with their own margins", gauge, []Chart{in(Margins{Left: 100}), in(Margins{Right: 100})}, []float64{120, 120}},
		{"margins of one", gauge, []Chart{in(Margins{Left: 100}), size(320, 200)}, []float64{217, 217}},
		// The middle of the room is farther from the edge than a margin may be.
		{"the widest", gauge, []Chart{{Width: 32768, Height: 200, MinMargins: Margins{Left: 16000}}, size(32768, 200)}, []float64{0, 0}},
	} {
		alone := make([]float64, len(tt.charts))
		for i := range tt.charts {
			tt.set(&tt.charts[i])
			p := mustPlan(t, &tt.charts[i])
			alone[i] = p.r - p.l
		}
		out, docs := aligned(t, ShareXY, tt.charts...)
		at := map[boxKind]string{}
		for i := range out {
			p := mustPlan(t, &out[i])
			want := tt.want[i]
			if want == 0 {
				want = alone[i]
			}
			if got := p.r - p.l; math.Abs(got-want) > 0.02 {
				t.Errorf("%s: %s %d is %v px wide, want %v (alone %v)", tt.name, p.boxKind().mark, i, got, want, alone[i])
			}
			plot, k := docs[i].get(hpPlot), p.boxKind()
			if at[k] == "" {
				at[k] = plot
			}
			if at[k] != plot {
				t.Errorf("%s: %s %d has its plot at %q, one of its size at %q", tt.name, k.mark, i, plot, at[k])
			}
		}
	}
}

// TestAlignSigns checks that a chart waiting for its series beside Diverging
// charts writes their axis as they do, in sizes, and that no other does.
func TestAlignSigns(t *testing.T) {
	ab := Categories{"a", "b"}
	level := func(name string) Diverging { return Diverging{Name: name, X: ab, Y: []float64{80, 60}} }
	full := Chart{Marks: []Mark{level("no"), level("yes")}}
	turned := full
	turned.Horizontal = true
	line := Chart{Marks: []Mark{Line{Name: "no", X: ab, Y: []float64{-80, 80}}}}
	sizes := []string{"100", "50", "0", "50", "100"}
	values := []string{"−100", "−50", "0", "50", "100"}
	for _, tt := range []struct {
		name   string
		share  Share
		charts []Chart // the last waits
		want   []string
	}{
		{"no marks", ShareXY, []Chart{full, {}}, sizes},
		{"y alone", ShareY, []Chart{{}, full, {}}, sizes},
		{"horizontal", ShareXY, []Chart{turned, {Horizontal: true}}, nil}, // as its partner, whatever the ticks
		{"a rule", ShareXY, []Chart{full, {Marks: []Mark{RuleY{Y: -40}}}}, sizes},
		{"bars without values", ShareXY, []Chart{full, {Marks: []Mark{Bar{Name: "no", X: ab, Y: []float64{nan, nan}}}}}, values},
		{"beside values too", ShareXY, []Chart{full, line, {}}, values},
		{"y not shared", ShareX, []Chart{full, {Y: Axis{Domain: [2]float64{-100, 100}}}}, values},
	} {
		out, docs := aligned(t, tt.share, tt.charts...)
		again, err := Align(out, tt.share)
		if err != nil {
			t.Fatal(err)
		}
		last, axis := len(out)-1, "y"
		if out[0].Horizontal {
			axis = "x"
		}
		if tt.want == nil {
			tt.want = tickTexts(docs[0], axis)
			if slices.ContainsFunc(tt.want, func(s string) bool { return strings.HasPrefix(s, "−") }) || len(tt.want) < 2 {
				t.Errorf("%s: ticks %q", tt.name, tt.want)
			}
		}
		if got := tickTexts(docs[last], axis); !slices.Equal(got, tt.want) {
			t.Errorf("%s: ticks %q, want %q", tt.name, got, tt.want)
		}
		if !bytes.Equal(mustRender(t, &out[last]), mustRender(t, &again[last])) {
			t.Errorf("%s: drawn differently when aligned twice", tt.name)
		}
	}

	// In other company a chart takes the ticks of that.
	out, _ := aligned(t, ShareXY, full, Chart{})
	_, docs := aligned(t, ShareXY, line, out[1])
	if got := tickTexts(docs[1], "y"); !slices.Equal(got, values) {
		t.Errorf("beside a line after bars: ticks %q, want %q", got, values)
	}
}

// TestAlignBubblesAtZero checks bubbles that the zero end of a domain cuts:
// they widen their own chart's domain once and the figure's no further, and a
// chart that shares its axes with none is drawn as it was.
func TestAlignBubblesAtZero(t *testing.T) {
	bubbles := func(xs Floats, ys, sizes []float64) Chart {
		return Chart{Width: 120, Height: 90, Marks: []Mark{Dot{Name: "l", X: xs, Y: ys, Size: sizes}}}
	}
	charts := []Chart{
		bubbles(Floats{0, 5, 10}, []float64{0, 3, 9.9}, []float64{9, 4, 1}),
		bubbles(Floats{600, 1200, 2500}, []float64{7100, 3800, 500}, []float64{5, 4, 6}),
		bubbles(Floats{260, 70, 190}, []float64{590, 680, 410}, []float64{4, 5, 3}),
		bubbles(Floats{-9, -1}, []float64{-3, -0.1}, []float64{1, 9}),
		bubbles(Floats{10, 17}, []float64{72, 34}, []float64{1, 2}),
	}
	pie := Chart{Marks: []Mark{Pie{X: Categories{"a", "b"}, Y: []float64{1, 2}, Slots: []int{2, 3}}}}
	for i, c := range charts {
		c.ID = "c"
		want := mustRender(t, &c)
		for share := ShareXY; share <= ShareNone; share++ {
			for _, figure := range [][]Chart{{c}, {c, pie}} {
				out, _ := aligned(t, share, figure...)
				if got := mustRender(t, &out[0]); !bytes.Equal(got, want) {
					t.Errorf("chart %d of %d charts, share %d: drawn differently", i, len(figure), share)
				}
			}
		}
	}

	// A chart cut at zero that holds all the rest gives the figure its domain.
	alone, small := checkedDoc(t, &charts[0]), bubbles(Floats{4, 6}, []float64{4, 6}, []float64{1, 1})
	_, docs := aligned(t, ShareXY, charts[0], small)
	if got, want := attrsOf(docs, hpY), alone.get(hpY); got[0] != want || got[1] != want {
		t.Errorf("y %q, want %q, which holds every bubble that a domain can", got, want)
	}
}

// TestAlignEmptyCells checks that a grid that waits for its values takes any
// domain Align gives it, and that a caller's still has to fit it.
func TestAlignEmptyCells(t *testing.T) {
	grid := Cells{Name: "g", X0: -5, Y0: 5, Size: 5, Cols: 5, Thresholds: []float64{1}}
	dots := Dot{Name: "s", X: Floats{18, 18}, Y: []float64{3, 20}}
	alone := Chart{ID: "c", Width: 240, Height: 140, Marks: []Mark{grid, dots}}
	want := mustRender(t, &alone)
	fixed := Chart{X: Axis{Domain: [2]float64{0, 32}}, Marks: []Mark{Line{Name: "s", X: Floats{1, 2}, Y: []float64{1, 2}}}}
	for _, figure := range [][]Chart{{alone}, {alone, {Marks: []Mark{grid}}}, {alone, fixed}} {
		out, docs := aligned(t, ShareXY, figure...)
		if len(out) == 1 {
			if !bytes.Equal(mustRender(t, &out[0]), want) {
				t.Error("one chart is drawn differently")
			}
			continue
		}
		allSame(t, docs, hpX, hpY)
		if _, err := Align(out, ShareXY); err != nil {
			t.Errorf("aligned again: %v", err)
		}
		c := out[0]
		c.X.Domain = [2]float64{12, 32}
		if _, err := c.Render(); err == nil || !strings.Contains(err.Error(), "X.Domain edge 12 cuts through a column of cells") {
			t.Errorf("another domain: error %v", err)
		}
	}

	// Align's own domain may not cut through a grid that has values by now.
	out, _ := aligned(t, ShareXY, alone, fixed)
	g := grid
	g.X0, g.Values = 0, []float64{1, 2, 3, 4, 5}
	c := out[0]
	c.X.Domain = out[1].X.Domain
	c.Marks = []Mark{g}
	if _, err := c.Render(); err != nil {
		t.Errorf("a grid inside the domain: %v", err)
	}
	g.X0 = -2
	c.Marks = []Mark{g}
	if _, err := c.Render(); err == nil || !strings.Contains(err.Error(), "X.Domain edge 0 cuts through a column of cells") {
		t.Errorf("a grid with values: error %v", err)
	}
}

// TestAlignEqualScale checks that rinks aligned with one another keep equal
// units and one plot.
func TestAlignEqualScale(t *testing.T) {
	rink := func(label string, n int) Chart {
		c := Chart{EqualScale: true, Width: 400, Height: 400, Title: label, ShowTitle: n > 1, X: Axis{Domain: [2]float64{0, 100}}, Y: Axis{Domain: [2]float64{-42.5, 42.5}, Label: label}}
		c.Marks = []Mark{Dot{Name: "Shots", X: make(Floats, n), Y: make([]float64, n)}}
		return c
	}
	_, docs := aligned(t, ShareXY, rink("", 0), rink("Feet", 3), rink("", 1))
	allSame(t, docs, hpPlot, hpX, hpY)
}

// TestAlignConcurrent aligns and renders one set of charts, with marks held
// by pointer, from several goroutines (run with -race).
func TestAlignConcurrent(t *testing.T) {
	line := &Line{Name: "a", X: Floats{1, 2}, Y: []float64{1, 2}}
	pie := &Pie{X: Categories{"a", "b"}, Y: []float64{1, 2}, Slots: []int{0, 0}}
	charts := []Chart{{Marks: []Mark{line}}, {Marks: []Mark{&Line{Name: "b"}, line}}, {Marks: []Mark{pie}}}
	done := make(chan string)
	for range 4 {
		go func() {
			s := ""
			out, err := Align(charts, ShareXY)
			for i := range out {
				b, _ := out[i].Render()
				s += string(b)
			}
			done <- fmt.Sprint(s, err)
		}()
	}
	first := <-done
	for range 3 {
		if s := <-done; s != first {
			t.Error("two alignments of one set differ")
		}
	}
	if line.Slot != 0 || pie.Slots[0] != 0 {
		t.Error("Align wrote through a pointer")
	}
}

// plotKind is what charts have in common whose plots stand at one place.
type plotKind struct {
	mark  string
	autoH bool // as high as its rows are many
	w, h  float64
}

// FuzzAlign aligns two to five charts made from fuzzed names, categories
// and values, of kinds picked by mix, and checks that Align never panics,
// that every chart it returns renders, meets the spec and tells its own
// data, that the charts agree on what share says they share, and that
// aligning them again changes nothing. opt picks share, sizes, options of the
// axes, a list of categories and margins.
func FuzzAlign(f *testing.F) {
	f.Add("p50", "Mon", 1.0, 2.0, 3.0, uint32(0), uint32(0))
	f.Add(`<script>"&'`, "\x00\xff", math.NaN(), math.Inf(1), -1e300, uint32(0x12345), uint32(0xffff))
	f.Add("", "", 0.0, 0.0, 0.0, uint32(0x55555), uint32(0x1234))
	f.Add("a", "b", 1e300, -1e300, 5e-324, uint32(0x01234), uint32(0x4321))
	for k := range uint32(14) {
		f.Add("cat", "Q", 10.0, 250.0, -3.5, k*0x11111, 1<<26|0x0777*k)
		f.Add("n", "é", 3.0, 7.5, 1e6, k+(k+1)%14*16+(k+2)%14*256, 0x1357*k)
	}
	f.Fuzz(func(t *testing.T, name, cat string, a, b, c float64, mix, opt uint32) {
		vals, name0 := [3]float64{a, b, c}, name
		charts := make([]Chart, 2+int(opt%4))
		for i := range charts {
			at := func(k int) float64 { return vals[(k+i)%3] * float64(1+k/3) }
			n := int(opt>>(4+2*i)) % 6
			cats, xs, ts, ys := make(Categories, n), make(Floats, n), make(Times, n), make([]float64, n)
			for k := range n {
				cats[k] = cat + strconv.Itoa(k+i)
				xs[k], ys[k] = at(k+1), at(k)
				ts[k] = time.Unix(int64(math.Mod(at(k), 1e9)), 0)
			}
			other := name
			if i%2 == 1 {
				other = cat
			}
			ch := &charts[i]
			*ch = Chart{ID: "f" + strconv.Itoa(i), Title: name, ShowTitle: i == 1, Stack: opt&(1<<17) != 0, Y: Axis{Label: map[bool]string{true: cat}[i == 0]}}
			if opt&(1<<18) != 0 {
				ch.Width, ch.Height = 200, 120
			}
			if opt&(1<<26) != 0 {
				ch.Width, ch.Height = float64(180+90*(i%3)), float64(120+70*(i/2%2))
			}
			if opt&(1<<19) != 0 && i == 0 {
				ch.Y.Domain = [2]float64{b, c}
			}
			if opt&(1<<20) != 0 && i == 1 {
				ch.MinMargins = Margins{math.Mod(math.Abs(a), 400), 10, 20, math.Mod(math.Abs(b), 700)}
			}
			ch.Y.Log = opt&(1<<21) != 0
			ch.Horizontal = opt&(1<<22) != 0
			switch mix >> (4 * i) % 14 {
			case 0:
				ch.Marks = []Mark{Line{Name: name, X: xs, Y: ys}, Dot{Name: cat, X: xs, Y: ys, Size: ys}}
			case 1:
				ch.Marks = []Mark{Line{Name: name, X: ts, Y: ys}, Area{Name: cat, X: ts, Y: ys}}
			case 2:
				ch.Marks = []Mark{Dot{Name: name, X: ts, Y: ys, Size: ys}}
			case 3:
				ch.Marks = []Mark{Bar{Name: name, X: cats, Y: ys}, Bar{Name: cat, X: cats, Y: ys}, RuleX{X: cats}}
			case 4:
				ch.Marks = []Mark{Dumbbell{Name: name, X: cats, Y: ys}, Dumbbell{Name: cat, X: cats, Y: ys}}
			case 5:
				ch.Marks = []Mark{Diverging{Name: name, X: cats, Y: ys}, Diverging{Name: cat, X: cats, Y: ys, Neutral: true}, Diverging{X: cats, Y: ys}}
			case 6:
				ch.Marks = []Mark{Bullet{Name: other, X: cats, Y: ys, Target: ys}}
			case 7:
				ch.Marks = []Mark{Heatmap{Name: name, X: cats, Rows: slices.Repeat(Categories{other + "r"}, n), Y: ys}}
			case 8:
				ch.Marks = []Mark{Radar{Name: name, X: cats, Y: ys}, Radar{Name: cat, X: cats, Y: ys}}
			case 9:
				ch.Marks = []Mark{Units{Name: name, X: cats, Y: ys}}
			case 10:
				ch.Marks = []Mark{Funnel{Name: name, X: cats, Y: ys}}
			case 11:
				ch.Marks = []Mark{Pie{Name: name, X: cats, Y: ys}}
			case 12:
				ch.Marks = []Mark{Gauge{Name: other, Value: a, Min: 0, Max: 100}}
			default:
				ch.Marks = []Mark{Waterfall{Name: name, X: cats, Y: ys}}
			}
			if opt&(1<<23) != 0 && n > 1 {
				ch.X.Categories = Categories{cats[1], cat + "extra", cats[0]}
			}
		}
		share := Share(opt >> 24 % 4)
		out, err := Align(charts, share)
		if err != nil {
			if !strings.HasPrefix(err.Error(), "hyperplot: ") {
				t.Fatalf("error %q", err)
			}
			return
		}
		again, err := Align(out, share)
		if err != nil {
			t.Fatalf("aligned again: %v", err)
		}
		kinds := map[plotKind]string{} // the plot of the first chart of each kind
		slots := map[string]string{}
		y := ""
		for i := range out {
			b, err := out[i].Render()
			if err != nil {
				t.Fatalf("chart %d: %v", i, err)
			}
			table, err := out[i].Table()
			if err != nil {
				t.Fatalf("chart %d: %v", i, err)
			}
			if v := checkSpec(b, []byte(table)); len(v) > 0 {
				t.Fatalf("chart %d: %s\n%s", i, strings.Join(v, "\n"), b)
			}
			doc, err := parseDOM(b)
			if err != nil {
				t.Fatal(err)
			}
			if b2, err := again[i].Render(); err != nil || !bytes.Equal(b, b2) {
				t.Errorf("chart %d is drawn differently when aligned twice (%v)", i, err)
			}
			p := mustPlan(t, &out[i])
			if !p.autoH || share == ShareXY {
				k := plotKind{p.boxKind().mark, p.autoH, p.w, p.h}
				if plot := doc.get(hpPlot); kinds[k] == "" {
					kinds[k] = plot
				} else if kinds[k] != plot {
					t.Errorf("chart %d has its plot at %q, one before it at %q", i, plot, kinds[k])
				}
			}
			if v := doc.get(hpY); v != "" && p.el == nil && (share == ShareXY || share == ShareY) {
				if y == "" {
					y = v
				} else if y != v {
					t.Errorf("chart %d has the y scale %q, one before it %q", i, v, y)
				}
			}
			seen := map[string]bool{}
			for _, g := range query(doc, "g.hp-series") {
				name, slot := g.get("data-hp-series"), strings.Fields(g.get("class"))[1]
				if _, ramp := out[i].Marks[0].(Heatmap); ramp || seen[name] { // a ramp has no slot
					continue
				}
				seen[name] = true
				// (A name that XML cuts characters from can read as another.)
				if s, ok := slots[name]; ok && s != slot && !strings.HasPrefix(name, "Series ") && xmlChars(validText(name0+cat)) == validText(name0+cat) {
					t.Errorf("chart %d: %q has %s, one before it %s", i, name, slot, s)
				}
				slots[name] = slot
			}
		}
	})
}
