package plot

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// bulletChart draws every state a bullet's category can be in: under, over
// and on its target, above the last range, without a value, and without a
// target.
func bulletChart(horizontal bool) *Chart {
	return &Chart{
		ID: "bu", Title: "Revenue", Width: 480, Height: 240, Animate: true, Horizontal: horizontal, Y: Axis{Unit: " K"},
		Marks: []Mark{Bullet{
			Name: "Revenue", X: Categories{"North", "South", "East", "West", "Online"},
			Y: []float64{270, 140, 330, nan, 225}, Target: []float64{250, 200, 225, 180, nan},
			Ranges: []Range{{150, "Poor"}, {225, "Satisfactory"}, {300, "Good"}},
		}},
	}
}

func TestBulletErrors(t *testing.T) {
	b := Bullet{Name: "b", X: regions, Y: []float64{1, 2, 3}}
	with := func(edit func(*Bullet)) []Mark {
		m := b
		edit(&m)
		return []Mark{m}
	}
	for _, tc := range []struct {
		name  string
		marks []Mark
		want  string
	}{
		{"length", with(func(m *Bullet) { m.Y = m.Y[:1] }), `mark 0 (Bullet "b"): X has 3 values but Y has 1`},
		{"nil X with Y", []Mark{Bullet{Y: []float64{1}}}, `mark 0 (Bullet): X has 0 values but Y has 1`},
		{"target length", with(func(m *Bullet) { m.Target = []float64{1, 2} }), `mark 0 (Bullet "b"): Target has 2 values but X has 3`},
		{"empty targets", with(func(m *Bullet) { m.Target = []float64{} }), `mark 0 (Bullet "b"): Target has 0 values but X has 3`},
		{"repeated category", with(func(m *Bullet) { m.X = Categories{"a", "b", "a"} }), `mark 0 (Bullet "b"): category "a" appears more than once`},
		{"slot", with(func(m *Bullet) { m.Slot = 9 }), `mark 0 (Bullet "b"): Slot 9 is outside 1–8 (0 picks one)`},
		{"class", with(func(m *Bullet) { m.Class = "hp-x" }), `mark 0 (Bullet "b"): Class name "hp-x" is reserved (hp and hp-* are hyperplot's)`},
		{"two bullets", []Mark{b, Bullet{Name: "c", X: regions, Y: b.Y}}, `mark 1 (Bullet "c"): a chart holds at most one Bullet; use small multiples`},
		{"dots after", []Mark{b, hdot("d", 1, 2, 3)}, `mark 1 (Dot "d") cannot share a chart with mark 0 (Bullet "b"): a Bullet shares a chart only with annotations`},
		{"bars before", []Mark{hbar("a", 1, 2, 3), &b}, `mark 1 (Bullet "b") cannot share a chart with mark 0 (Bar "a"): a Bullet shares a chart only with annotations`},
		{"a waterfall", []Mark{Waterfall{Name: "w", X: regions, Y: b.Y}, b}, `mark 1 (Bullet "b") cannot share a chart with mark 0 (Waterfall "w"): a Waterfall shares a chart only with annotations`},
		{"a gauge", []Mark{b, Gauge{Name: "g", Max: 1}}, `mark 1 (Gauge "g") cannot share a chart with mark 0 (Bullet "b"): a Gauge is drawn alone`},
	} {
		c := &Chart{Marks: tc.marks}
		_, err := c.Render()
		if err == nil || err.Error() != "hyperplot: "+tc.want {
			t.Errorf("%s: error %v\nwant hyperplot: %s", tc.name, err, tc.want)
		}
		if _, terr := c.Table(); terr == nil || err == nil || terr.Error() != err.Error() {
			t.Errorf("%s: Table error %v, want Render's", tc.name, terr)
		}
	}
	for _, marks := range [][]Mark{
		{RuleY{Y: 1}, b, SpanX{From: Categories{"South"}, To: Categories{"South"}}, SpanY{From: 1, To: 2}},
		{Bullet{}},
		{Bullet{Ranges: []Range{{1, ""}}}},
	} {
		if _, err := (&Chart{Marks: marks}).Render(); err != nil {
			t.Errorf("%v: %v", marks, err)
		}
	}
}

// TestBulletReading holds the value, the target and the range of every
// state to one text, in the metadata, the native titles and the table, both
// ways up, and the ids and shapes behind them.
func TestBulletReading(t *testing.T) {
	want := []string{
		"270 K; Target 250 K; Range Good",
		"140 K; Target 200 K; Range Poor",
		"330 K; Target 225 K; Range above Good",
		"Target 180 K",
		"225 K; Range Satisfactory",
	}
	cells := [][]string{
		{"270 K", "250 K", "Good"},
		{"140 K", "200 K", "Poor"},
		{"330 K", "225 K", "above Good"},
		{"– no data", "180 K", "– no data"},
		{"225 K", "– no data", "Satisfactory"},
	}
	for _, horizontal := range []bool{false, true} {
		c := bulletChart(horizontal)
		root, tips, table := bubbleDOM(t, c)
		if mode := map[bool]string{false: "band", true: "el"}[horizontal]; tips.Mode != mode {
			t.Errorf("mode %q, want %q", tips.Mode, mode)
		}
		if got := rowValues(t, tips); !slices.Equal(got, want) {
			t.Errorf("values %q\nwant   %q", got, want)
		}
		titles := map[string]string{} // by id prefix and category
		for _, n := range query(root, "g.hp-series > path") {
			if len(n.get("id")) < 5 {
				t.Fatalf("a path without an id: %s", n.path())
			}
			titles[n.get("id")] = query(n, "title")[0].text()
		}
		key := hash8("Revenue") + "-"
		cats := []string{"North", "South", "East", "West", "Online"}
		n := 0
		for i, cat := range cats {
			title := "Revenue · " + cat + ": " + want[i]
			for _, id := range []string{"bu-b-" + key + hash8(cat), "bu-t-" + key + hash8(cat)} {
				if bar := strings.HasPrefix(id, "bu-b-"); bar && cat == "West" || !bar && cat == "Online" {
					if s, ok := titles[id]; ok {
						t.Errorf("%s is drawn, titled %q", id, s)
					}
					continue
				}
				n++
				if titles[id] != title {
					t.Errorf("%s: title %q, want %q", id, titles[id], title)
				}
			}
		}
		if n != len(titles) {
			t.Errorf("%d marks, want %d", len(titles), n)
		}
		var heads []string
		for _, th := range query(table, "thead th") {
			heads = append(heads, th.text()+"|"+th.get("data-hp-part"))
		}
		if w := []string{map[bool]string{false: "X|", true: "Category|"}[horizontal], "Revenue|", "Target|Target", "Range|Range"}; !slices.Equal(heads, w) {
			t.Errorf("table heads %q, want %q", heads, w)
		}
		for i, tr := range query(table, "tbody tr") {
			var got []string
			for _, td := range query(tr, "td") {
				got = append(got, td.text())
			}
			if !slices.Equal(got, cells[i]) {
				t.Errorf("table row %d %q, want %q", i, got, cells[i])
			}
		}
		groups := query(root, "g.hp-ranges")
		if len(groups) != 1 {
			t.Fatalf("%d g.hp-ranges", len(groups))
		}
		for i, r := range query(groups[0], "path.hp-range") {
			if n := strings.Count(r.get("d"), "M"); n != 5 || !r.hasClass("hp-range"+strconv.Itoa(i+1)) {
				t.Errorf("range %d %q has %d bands, want one per category", i+1, r.get("class"), n)
			}
		}
		if n := strings.Count(query(groups[0], "path.hp-range-edge")[0].get("d"), "M"); n != 15 {
			t.Errorf("%d ends of ranges, want 3 in each of 5 categories", n)
		}
	}
}

// TestBulletParts leaves out the parts, and the columns, of what a Bullet
// does not have.
func TestBulletParts(t *testing.T) {
	y, target, rs := []float64{1, nan, 3}, []float64{2, 2, 2}, []Range{{2, "low"}}
	for _, tc := range []struct {
		name   string
		b      Bullet
		values []string
		heads  int
	}{
		{"value alone", Bullet{}, []string{"1", "–", "3"}, 2},
		{"targets", Bullet{Target: target}, []string{"1; Target 2", "Target 2", "3; Target 2"}, 3},
		{"no target yet", Bullet{Target: []float64{nan, math.Inf(1), -2e300}}, []string{"1", "–", "3"}, 3},
		{"ranges", Bullet{Ranges: rs}, []string{"1; Range low", "–", "3; Range above low"}, 3},
		{"empty ranges", Bullet{Ranges: []Range{}}, []string{"1", "–", "3"}, 2},
	} {
		tc.b.Name, tc.b.X, tc.b.Y = "b", regions, y
		for _, horizontal := range []bool{false, true} {
			root, tips, table := bubbleDOM(t, &Chart{ID: "p", Horizontal: horizontal, Marks: []Mark{tc.b}})
			if got := rowValues(t, tips); !slices.Equal(got, tc.values) {
				t.Errorf("%s: values %q, want %q", tc.name, got, tc.values)
			}
			if n := len(query(table, "thead th")); n != tc.heads {
				t.Errorf("%s: %d columns, want %d", tc.name, n, tc.heads)
			}
			if n, want := len(query(root, "g.hp-ranges")), len(tc.b.Ranges); n != want {
				t.Errorf("%s: %d groups of ranges", tc.name, n)
			}
		}
	}
	// A formatter that writes a dash leaves its part out, as everywhere.
	c := bulletChart(false)
	c.Y.Format = func(v float64) string {
		if v == 250 {
			return "–"
		}
		return formatValue(v)
	}
	c.Y.Unit = ""
	if _, tips, _ := bubbleDOM(t, c); rowValues(t, tips)[0] != "270; Range Good" {
		t.Errorf("value %q", rowValues(t, tips)[0])
	}
}

// TestBulletDomain checks what the value axis covers: zero, every value and
// target, a value-less category's too, and every range; and that a fixed
// domain cuts the ranges and leaves out the ends beyond it.
func TestBulletDomain(t *testing.T) {
	for _, tc := range []struct {
		name   string
		b      Bullet
		lo, hi float64
	}{
		{"ranges above the values", Bullet{Y: []float64{10, 20}, Ranges: []Range{{50, ""}, {100, ""}}}, 0, 100},
		{"a target above", Bullet{Y: []float64{10, nan}, Target: []float64{20, 60}}, 0, 60},
		{"all negative", Bullet{Y: []float64{-10, -20}, Target: []float64{-40, nan}}, -40, 0},
		{"ranges below zero", Bullet{Y: []float64{10, 20}, Ranges: []Range{{-30, ""}, {-10, ""}, {40, ""}}}, -30, 40},
		{"only targets", Bullet{Y: []float64{nan, nan}, Target: []float64{5, 10}}, 0, 10},
		{"only ranges", Bullet{Y: []float64{nan, nan}, Ranges: []Range{{8, ""}}}, 0, 8},
	} {
		tc.b.X = Categories{"a", "b"}
		p, err := newPlan(&Chart{Marks: []Mark{tc.b}})
		if err != nil {
			t.Fatal(err)
		}
		if lo, hi, fixed := p.yDomain(); lo != tc.lo || hi != tc.hi || fixed {
			t.Errorf("%s: domain %v to %v, want %v to %v", tc.name, lo, hi, tc.lo, tc.hi)
		}
	}
	b := bulletChart(false)
	for _, tc := range []struct {
		domain [2]float64
		bands  []int // drawn, per range
		edges  int   // per category
	}{
		{[2]float64{0, 200}, []int{5, 5, 0}, 1},
		{[2]float64{160, 220}, []int{0, 5, 0}, 0},
		{[2]float64{400, 500}, []int{0, 0, 0}, 0},
		{[2]float64{-100, 1000}, []int{5, 5, 5}, 3},
	} {
		b.Y.Domain = tc.domain
		root, _, _ := bubbleDOM(t, b)
		plot := strings.Fields(root.get("data-hp-plot"))
		top, _ := strconv.ParseFloat(plot[1], 64)
		bottom, _ := strconv.ParseFloat(plot[3], 64)
		for i, r := range query(root, "path.hp-range") {
			if n := strings.Count(r.get("d"), "M"); n != tc.bands[i] {
				t.Errorf("domain %v: range %d in %d categories, want %d", tc.domain, i+1, n, tc.bands[i])
			}
			for _, m := range regexp.MustCompile(`V([\d.]+)`).FindAllStringSubmatch(r.get("d"), -1) {
				if y, _ := strconv.ParseFloat(m[1], 64); y < top-0.01 || y > bottom+0.01 {
					t.Errorf("domain %v: range %d leaves the plot at %v", tc.domain, i+1, y)
				}
			}
		}
		if n := strings.Count(query(root, "path.hp-range-edge")[0].get("d"), "M"); n != 5*tc.edges {
			t.Errorf("domain %v: %d ends, want %d", tc.domain, n, 5*tc.edges)
		}
	}
}

// TestBulletGeometry measures the drawing: the ranges touch from the start
// of the axis to the last end, the bar is a third of their width and the
// target two, all on one middle, however narrow the bands are; and a
// horizontal chart is the same turned.
func TestBulletGeometry(t *testing.T) {
	num := regexp.MustCompile(`-?[\d.]+`)
	// box returns the bounds of a rectangle M a,b V c H d V b Z, as (key
	// from, to, value from, to).
	box := func(d string, turn bool) (k0, k1, v0, v1 float64) {
		var v []float64
		for _, s := range num.FindAllString(d, -1) {
			f, _ := strconv.ParseFloat(s, 64)
			v = append(v, f)
		}
		if turn {
			return v[1], v[3], v[0], v[2]
		}
		return v[0], v[3], v[1], v[2]
	}
	for _, n := range []int{1, 5, 60, 400} {
		for _, turn := range []bool{false, true} {
			b := Bullet{Name: "b", X: numbered(n), Ranges: []Range{{40, ""}, {70, ""}, {90, ""}}}
			for i := range n {
				b.Y, b.Target = append(b.Y, float64(i%90)+5), append(b.Target, float64((i*7)%90)+3)
			}
			c := &Chart{ID: "g", Width: 640, Height: 320, Horizontal: turn, Marks: []Mark{b}}
			root, _, _ := bubbleDOM(t, c)
			ranges := query(root, "path.hp-range")
			end := math.NaN()
			var rk0, rk1 float64
			for i, r := range ranges {
				first, _, _ := strings.Cut(r.get("d"), "Z")
				k0, k1, v0, v1 := box(first, turn)
				if i > 0 && math.Abs(v0-end) > 0.011 {
					t.Errorf("%d, turned %v: range %d starts at %v, the one before ends at %v", n, turn, i+1, v0, end)
				}
				rk0, rk1, end = k0, k1, v1
			}
			bk0, bk1, _, _ := box(query(root, "path.hp-bar")[0].get("d"), turn)
			tk0, tk1, tv0, tv1 := box(query(root, "path.hp-target")[0].get("d"), turn)
			mid := (rk0 + rk1) / 2
			for what, m := range map[string]float64{"bar": (bk0 + bk1) / 2, "target": (tk0 + tk1) / 2} {
				if math.Abs(m-mid) > 0.011 {
					t.Errorf("%d, turned %v: the %s is centered on %v, the ranges on %v", n, turn, what, m, mid)
				}
			}
			wide := func(a, b float64) float64 { return math.Round(math.Abs(b-a)*100) / 100 }
			if w := wide(rk0, rk1); wide(bk0, bk1) > w || wide(tk0, tk1) > w+0.01 || wide(tk0, tk1) < wide(bk0, bk1) {
				t.Errorf("%d, turned %v: bar %v and target %v on ranges %v wide", n, turn, wide(bk0, bk1), wide(tk0, tk1), w)
			}
			if n <= 5 && (wide(rk0, rk1) != 24 || wide(bk0, bk1) != 8 || wide(tk0, tk1) != 16) {
				t.Errorf("%d, turned %v: ranges, bar and target are %v, %v and %v wide", n, turn, wide(rk0, rk1), wide(bk0, bk1), wide(tk0, tk1))
			}
			if wide(tv0, tv1) != targetThick {
				t.Errorf("a target %v thick", wide(tv0, tv1))
			}
		}
	}
}

// TestBulletUpdates checks what a live chart's swap finds: the same ids and
// path commands whatever the values, so that bars and targets move by a
// transition, and as many range paths whatever part of them is drawn.
func TestBulletUpdates(t *testing.T) {
	shape := regexp.MustCompile(`-?[\d.]+`)
	marks := func(c *Chart) map[string]string {
		root, _, _ := bubbleDOM(t, c)
		if !root.hasClass("hp-anim") {
			t.Error("no hp-anim")
		}
		out := map[string]string{}
		for _, n := range query(root, "g.hp-series > path") {
			out[n.get("id")] = shape.ReplaceAllString(n.get("d"), "0")
		}
		for i, n := range query(root, "g.hp-ranges > path") {
			out["range "+strconv.Itoa(i)] = shape.ReplaceAllString(n.get("d"), "0")
		}
		return out
	}
	for _, horizontal := range []bool{false, true} {
		a := bulletChart(horizontal)
		a.Marks = []Mark{Bullet{Name: "r", X: regions, Y: []float64{1, 2, 3}, Target: []float64{3, 3, 3}, Ranges: []Range{{2, ""}, {4, ""}}}}
		b := bulletChart(horizontal)
		b.Marks = []Mark{Bullet{Name: "r", X: regions, Y: []float64{900, -20, 0}, Target: []float64{-3, 0, 1e6}, Ranges: []Range{{2, ""}, {4000, ""}}}}
		if ma, mb := marks(a), marks(b); fmt.Sprint(ma) != fmt.Sprint(mb) {
			t.Errorf("horizontal %v:\n%v\n%v", horizontal, ma, mb)
		}
	}
}

// TestBulletDescription checks the description, with no value, no target
// and no category too, and that a chart that still shows targets or ranges
// does not say "No data" on them.
func TestBulletDescription(t *testing.T) {
	rs := []Range{{150, "Poor"}, {300, ""}}
	none := []float64{nan, nan, nan}
	for _, tc := range []struct {
		name       string
		b          Bullet
		horizontal bool
		want       string
		empty      bool // draws "No data"
	}{
		{"all", Bullet{Y: []float64{1, nan, 3}, Target: []float64{9, 9, 9}, Ranges: rs}, false, "Bullet chart of Revenue with targets and 2 ranges (Poor up to 150 K, up to 300 K). 1 value missing. X axis 3 categories from North to West. Y axis 0 to 300 K.", false},
		{"horizontal", Bullet{Y: []float64{1, 2, 3}, Target: []float64{9, 9, 9}}, true, "Horizontal bullet chart of Revenue with targets. Categories: 3, from North to West. Values 0 to 9 K.", false},
		{"ranges", Bullet{Y: []float64{1, 2, 3}, Ranges: rs[:1]}, false, "Bullet chart of Revenue with 1 range (Poor up to 150 K). X axis 3 categories from North to West. Y axis 0 to 200 K.", false},
		{"no values", Bullet{Y: none, Target: []float64{9, nan, nan}, Ranges: rs}, false, "Bullet chart of Revenue with targets and 2 ranges (Poor up to 150 K, up to 300 K). No data. X axis 3 categories from North to West. Y axis 0 to 300 K.", false},
		{"nothing", Bullet{Y: none, Target: none}, false, "Bullet chart of Revenue. No data. X axis 3 categories from North to West.", true},
	} {
		tc.b.Name, tc.b.X = "Revenue", regions
		c := &Chart{ID: "d", Horizontal: tc.horizontal, Y: Axis{Unit: " K"}, Marks: []Mark{tc.b}}
		root, _, _ := bubbleDOM(t, c)
		if got := query(root, "desc")[0].text(); got != tc.want {
			t.Errorf("%s: %s\nwant %s", tc.name, got, tc.want)
		}
		if n := len(query(root, "text.hp-empty")); n > 0 != tc.empty {
			t.Errorf("%s: %d messages of no data", tc.name, n)
		}
	}
	root, _, _ := bubbleDOM(t, &Chart{ID: "d", Marks: []Mark{Bullet{Name: "Revenue", Ranges: rs}}})
	if got := query(root, "desc")[0].text(); got != "Bullet chart of Revenue with 2 ranges (Poor up to 150, up to 300). No data." {
		t.Errorf("no categories: %s", got)
	}
	if len(query(root, "text.hp-empty")) != 1 {
		t.Error("a bullet chart without categories does not say that it is empty")
	}
}

// TestBulletLegend checks when the legend shows by itself and what it
// names: targets, and ranges that have a label, while there are at most 3.
func TestBulletLegend(t *testing.T) {
	ys := []float64{1, 2, 3}
	for _, tc := range []struct {
		name string
		b    Bullet
		show LegendMode
		want string
	}{
		{"value alone", Bullet{}, LegendAuto, ""},
		{"asked for", Bullet{}, LegendShow, "b"},
		{"targets", Bullet{Target: ys, Class: "team"}, LegendAuto, "b Target"},
		{"three ranges", Bullet{Target: ys, Ranges: []Range{{1, "x"}, {2, ""}, {3, "z"}}}, LegendAuto, "b Target x z"},
		{"hidden", Bullet{Target: ys, Ranges: []Range{{1, "x"}}}, LegendHide, ""},
		{"four ranges", Bullet{Ranges: []Range{{1, "x"}, {2, "y"}, {3, "z"}, {4, "w"}}}, LegendAuto, ""},
		{"no labels", Bullet{Ranges: []Range{{1, ""}, {2, ""}}}, LegendAuto, ""},
	} {
		tc.b.Name, tc.b.X, tc.b.Y = "b", regions, ys
		root, _, _ := bubbleDOM(t, &Chart{ID: "l", Legend: tc.show, Marks: []Mark{tc.b}})
		var got []string
		for _, n := range query(root, "g.hp-legend text") {
			got = append(got, n.text())
		}
		if strings.Join(got, " ") != tc.want {
			t.Errorf("%s: legend %q, want %q", tc.name, got, tc.want)
		}
		for _, n := range query(root, ".hp-key") {
			if team := n.hasClass("team"); team != (tc.b.Class != "" && n.hasClass("hp-s1")) {
				t.Errorf("%s: key %q", tc.name, n.get("class"))
			}
		}
	}
}

// TestBulletPhone draws many categories with long names at a phone's
// width, both ways up: every one keeps its row, its bar and its target, and
// no mark or label leaves the chart.
func TestBulletPhone(t *testing.T) {
	const n = 40
	b := Bullet{Name: "Units sold through third parties", Ranges: []Range{{50, "Well below the plan of the year"}, {80, "Nearly there"}, {100, "On or above plan"}}}
	for i := range n {
		b.X = append(b.X, "Refurbished desk lamp, model "+strconv.Itoa(i+1))
		b.Y, b.Target = append(b.Y, float64(i*5%130)), append(b.Target, 60+float64(i%30))
	}
	for _, horizontal := range []bool{false, true} {
		c := &Chart{ID: "ph", Width: 320, Horizontal: horizontal, Marks: []Mark{b}}
		root, tips, _ := bubbleDOM(t, c)
		if len(tips.Rows) != n || len(query(root, "path.hp-bar")) != n || len(query(root, "path.hp-target")) != n {
			t.Errorf("horizontal %v: %d rows, %d bars, %d targets", horizontal, len(tips.Rows), len(query(root, "path.hp-bar")), len(query(root, "path.hp-target")))
		}
		vb := strings.Fields(root.get("viewBox"))
		h, _ := strconv.ParseFloat(vb[3], 64)
		if horizontal && h < n*minRow {
			t.Errorf("%v px for %d rows", h, n)
		}
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range p.legend {
			if it.x < 0 || it.x > 320 {
				t.Errorf("legend entry %q at %v", it.text, it.x)
			}
		}
		if horizontal && p.r-p.l < 320/2 {
			t.Errorf("the names leave the bars %v px", p.r-p.l)
		}
	}
}

// TestBulletKeepsChart checks that rendering changes nothing the caller
// gave, labels that are not UTF-8 included.
func TestBulletKeepsChart(t *testing.T) {
	b := Bullet{Name: "b", X: Categories{"a\xff"}, Y: []float64{1}, Target: []float64{nan}, Ranges: []Range{{1, "x\xff"}}}
	g := Gauge{Name: "g", Value: 1, Max: 2, Target: 1, Ranges: []Range{{1, "x\xff"}}}
	before := fmt.Sprintf("%#v %#v", b, g)
	for _, m := range []Mark{b, &g} {
		out, _, _ := bubbleDOM(t, &Chart{ID: "k", Marks: []Mark{m}})
		if !strings.Contains(query(out, "desc")[0].text(), "x\uFFFD") {
			t.Errorf("description %q", query(out, "desc")[0].text())
		}
	}
	if after := fmt.Sprintf("%#v %#v", b, g); after != before {
		t.Errorf("changed to %s\nfrom %s", after, before)
	}
}

// rangeCase is a chart with ranges, or with one rule on g.hp-ranges or on
// the ids of targets broken.
type rangeCase struct {
	name string
	b    []byte
	want string // part of the violation, "" for none
}

// TestRangeGroupChecks breaks the rules on g.hp-ranges and on the ids of
// targets one at a time.
func TestRangeGroupChecks(t *testing.T) {
	for _, tc := range rangeCases(t) {
		if err := xml.Unmarshal(tc.b, new(struct{})); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		v := checkSpec(tc.b, nil)
		if tc.want == "" && len(v) > 0 || tc.want != "" && !slices.ContainsFunc(v, func(s string) bool { return strings.Contains(s, tc.want) }) {
			t.Errorf("%s: reported %q, want %q", tc.name, v, tc.want)
		}
	}
}

// rangeCases are the cases of TestRangeGroupChecks, which the other checker
// judges too (see crossCorpus).
func rangeCases(t *testing.T) []rangeCase {
	t.Helper()
	c := bulletChart(false)
	c.Marks = append(c.Marks, SpanY{From: 1, To: 2})
	upright := mustRender(t, c)
	turned := mustRender(t, bulletChart(true))
	gauge := mustRender(t, &Chart{ID: "ga", Marks: []Mark{Gauge{Name: "g", Max: 2, Target: 1}}})
	group := regexp.MustCompile(`<g class="hp-ranges".*?</g>`)
	move := func(b []byte, before string) []byte {
		g := group.Find(b)
		out := bytes.Replace(b, g, nil, 1)
		if !bytes.Contains(out, []byte(before)) {
			t.Fatalf("no %s", before)
		}
		return bytes.Replace(out, []byte(before), append(slices.Clip(g), before...), 1)
	}
	swap := func(b []byte, from, to string) []byte {
		if !bytes.Contains(b, []byte(from)) {
			t.Fatalf("no %s", from)
		}
		return bytes.Replace(b, []byte(from), []byte(to), 1)
	}
	return []rangeCase{
		{"upright", upright, ""},
		{"turned", turned, ""},
		{"gauge", gauge, ""},
		{"before the annotations", move(upright, `<g class="hp-annot"`), "comes before"},
		{"after the highlight", move(upright, `<g class="hp-marks"`), "rect.hp-band-hl"},
		{"after the marks", move(turned, `<g class="hp-axis hp-axis-x"`), "g.hp-marks"},
		{"in the grid", move(turned, `<line x1=`), "not a child of the root"},
		{"twice", swap(turned, `<g class="hp-marks"`, `<g class="hp-ranges"></g><g class="hp-marks"`), "at most 1"},
		{"a transform", swap(upright, `<g class="hp-ranges"`, `<g transform="scale(2)" class="hp-ranges"`), "transform"},
		{"a transform inside", swap(upright, `<path class="hp-range `, `<path transform="scale(2)" class="hp-range `), "transform"},
		{"a target's id", swap(upright, `<path id="bu-t-`, `<path id="bu-b-`), "target id"},
		{"no id", swap(turned, `<path id="bu-t-`, `<path data-x="`), "target id"},
		{"a gauge's target", swap(gauge, `id="ga-t-`, `id="ga-e-`), "target id"},
	}
}
