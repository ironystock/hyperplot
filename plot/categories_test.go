package plot

import (
	"bytes"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var quarters = Categories{"Q1", "Q2", "Q3", "Q4"}

// catCharts are charts of every mark that a band axis takes, over Q1, Q2
// and Q3 in that order.
func catCharts() map[string]Chart {
	x := quarters[:3]
	a, b := []float64{4, 7, 5}, []float64{2, 3, 6}
	steps := []BoxStats{{1, 2, 3, 4, 5}, {2, 3, 4, 5, 6}, {3, 4, 5, 6, 7}}
	return map[string]Chart{
		"line":            {Marks: []Mark{Line{Name: "a", X: x, Y: a, Points: true}}},
		"area":            {Stack: true, Marks: []Mark{Area{Name: "a", X: x, Y: a}, Area{Name: "b", X: x, Y: b}}},
		"band area":       {Marks: []Mark{Area{Name: "a", X: x, Y: a, Base: b}}},
		"bars":            {Marks: []Mark{Bar{Name: "a", X: x, Y: a, Keys: []string{"k1", "k2", "k3"}}, Bar{Name: "b", X: x, Y: b}}},
		"horizontal bars": {Horizontal: true, Marks: []Mark{Bar{Name: "a", X: x, Y: a}}},
		"dots": {Marks: []Mark{Dot{
			Name: "a", X: x, Y: a, Size: b, Labels: []string{"one", "two", "three"}, Classes: []string{"c1", "c2", "c3"},
			ValueFormat: func(i int, _ float64) string { return "value " + strconv.Itoa(i+1) },
		}}},
		"box samples": {Marks: []Mark{Box{Name: "a", X: x, Samples: [][]float64{{1, 2}, {3, 4}, {5, 6}}}}},
		"box stats":   {Marks: []Mark{Box{Name: "a", X: x, Stats: steps}}},
		"candle":      {Marks: []Mark{Candle{Name: "a", X: x, Open: a, High: []float64{9, 9, 9}, Low: []float64{1, 1, 1}, Close: b}}},
		"bullet":      {Marks: []Mark{Bullet{Name: "a", X: x, Y: a, Target: b, Ranges: []Range{{To: 5}, {To: 9}}}}},
		"dumbbells":   {Marks: []Mark{Dumbbell{Name: "a", X: x, Y: a}, Dumbbell{Name: "b", X: x, Y: b}}},
		"diverging":   {Marks: []Mark{Diverging{Name: "a", X: x, Y: a}, Diverging{Name: "b", X: x, Y: b}}},
		"heatmap":     {Marks: []Mark{Heatmap{Name: "a", X: x, Rows: Categories{"r", "r", "s"}, Y: a}}},
		"units":       {Marks: []Mark{Units{Name: "a", X: x, Y: a}}},
		"radar":       {Marks: []Mark{Radar{Name: "a", X: x, Y: a}}},
		"waterfall":   {Marks: []Mark{Waterfall{Name: "a", X: x, Y: a}}},
		"funnel":      {Marks: []Mark{Funnel{Name: "a", X: x, Y: []float64{9, 7, 5}}}},
	}
}

// mapKeys returns the keys of m in order.
func mapKeys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// checkedDoc renders c and its table, holds them to the spec and parses the
// chart.
func checkedDoc(t *testing.T, c *Chart) *xnode {
	t.Helper()
	if c.ID == "" {
		c.ID = "c"
	}
	out := mustRender(t, c)
	assertSpec(t, c.Title, out, []byte(mustTable(t, c)))
	doc, err := parseDOM(out)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// TestCategoriesAsTheyAre checks that naming the categories a chart has, in
// the order it has them, changes no byte.
func TestCategoriesAsTheyAre(t *testing.T) {
	charts := catCharts()
	for _, name := range mapKeys(charts) {
		c := charts[name]
		want, table := mustRender(t, &c), mustTable(t, &c)
		c.X.Categories = quarters[:3]
		if got := mustRender(t, &c); !bytes.Equal(got, want) {
			t.Errorf("%s: another chart with its own categories:\n%s\nwant\n%s", name, got, want)
		}
		if got := mustTable(t, &c); got != table {
			t.Errorf("%s: another table: %s\nwant %s", name, got, table)
		}
	}
}

// TestCategoriesOrder checks that every mark is drawn over the categories
// of the list and no others, in its order, with the values its own.
func TestCategoriesOrder(t *testing.T) {
	charts := catCharts()
	for _, name := range mapKeys(charts) {
		if name == "waterfall" || name == "funnel" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			c := charts[name]
			c.ID = "c"
			_, plain, _ := bubbleDOM(t, &c)
			before := map[string]string{} // category (and row) to what its row says
			for i, r := range plain.Rows {
				before[*r.K+"/"+string(r.KY)] = entryTexts(t, plain)[i]
			}
			c.X.Categories = Categories{"Q3", "Q4", "Q1"} // no Q2, a new Q4, Q3 before Q1
			_, tips, table := bubbleDOM(t, &c)
			if !reflect.DeepEqual(mark0(c), mark0(catCharts()[name])) {
				t.Error("rendering changed the chart")
			}
			var ks []string
			for i, r := range tips.Rows {
				ks = append(ks, *r.K)
				says := entryTexts(t, tips)[i]
				switch want := before[*r.K+"/"+string(r.KY)]; {
				case *r.K == "Q4":
					if !strings.Contains(says, missing) {
						t.Errorf("Q4 reads %q, want no value", says)
					}
				case want != says:
					t.Errorf("%s reads %q, want %q as without the list", *r.K, says, want)
				}
			}
			want := []string{"Q3", "Q4", "Q1"}
			switch name {
			case "line", "area", "band area", "dots": // mode x: a row where there is a value
				want = []string{"Q3", "Q1"}
			case "heatmap": // two rows of the grid
				want = append(want, want...)
			}
			if !slices.Equal(ks, want) {
				t.Errorf("rows of %q, want %q", ks, want)
			}
			if rows := strings.Join(tableRows(table), "; "); strings.Contains(rows, "Q2") {
				t.Errorf("the table still has Q2: %s", rows)
			}
		})
	}
}

// mark0 returns the first mark of c without its functions, which
// reflect.DeepEqual never finds equal.
func mark0(c Chart) Mark {
	if d, ok := c.Marks[0].(Dot); ok {
		d.ValueFormat = nil
		return d
	}
	return c.Marks[0]
}

func TestCategoriesErrors(t *testing.T) {
	charts := catCharts()
	line := Line{Name: "l", X: Floats{1, 2}, Y: []float64{1, 2}}
	for _, tt := range []struct {
		name string
		c    Chart
		list Categories
		want string // "" for no error
	}{
		{"twice", charts["bars"], Categories{"Q1", "Q1"}, `hyperplot: X.Categories lists "Q1" more than once`},
		{"twice as the client sees them", charts["bars"], Categories{"\xfe", "\xff"}, `hyperplot: X.Categories lists "�" more than once`},
		{"twice, units", charts["units"], Categories{"Q1", "Q1"}, `hyperplot: X.Categories lists "Q1" more than once`},
		{"twice, funnel", charts["funnel"], Categories{"Q1", "Q1"}, `hyperplot: X.Categories lists "Q1" more than once`},
		{"twice, heatmap", charts["heatmap"], Categories{"Q1", "Q1"}, `hyperplot: X.Categories lists "Q1" more than once`},
		{"numbers", Chart{Marks: []Mark{line}}, quarters, `hyperplot: X.Categories needs Categories x values; mark 0 (Line "l") has Floats`},
		{"no times yet", Chart{Marks: []Mark{Line{Name: "l", X: Times{}}}}, quarters, `hyperplot: X.Categories needs Categories x values; mark 0 (Line "l") has Times`},
		{"bins", Chart{Marks: []Mark{Bins{Name: "b"}}}, quarters, `hyperplot: X.Categories needs Categories x values; mark 0 (Bins "b") has Floats`},
		{"log", Chart{X: Axis{Log: true}}, quarters, `hyperplot: X.Categories cannot be combined with Log`},
		{"a rule at a time", Chart{Marks: []Mark{RuleX{X: Times{t0}}}}, quarters, `hyperplot: mark 0 (RuleX): X holds Times, but the chart's x values are Categories`},
		{"a shape", Chart{Marks: []Mark{Shape{}}}, quarters, `hyperplot: mark 0 (Shape): a Shape needs Floats x values, but the chart's x values are Categories`},
		{"a waterfall without a step", charts["waterfall"], Categories{"Q1", "Q3"}, `hyperplot: mark 0 (Waterfall "a"): X.Categories leaves out "Q2"; list every step, since each follows from the one before`},
		{"a waterfall in another order", charts["waterfall"], Categories{"Q1", "Q3", "Q2"}, `hyperplot: mark 0 (Waterfall "a"): X.Categories lists "Q3" before "Q2"; keep the order of the steps, since each follows from the one before`},
		{"a waterfall with a step more", charts["waterfall"], quarters, ""},
		{"a funnel without a stage", charts["funnel"], Categories{"Q1", "Q3"}, `hyperplot: mark 0 (Funnel "a"): X.Categories leaves out "Q2"; list every step, since each follows from the one before`},
		{"a funnel with a stage more", charts["funnel"], Categories{"Q1", "Q0", "Q2", "Q3"}, ""},
		{"no name for a column", charts["heatmap"], Categories{"Q1", ""}, `hyperplot: mark 0 (Heatmap "a"): X.Categories holds an empty name; each column needs one`},
		{"too few spokes", charts["radar"], Categories{"Q1", "Q2"}, `hyperplot: the chart has 2 spokes; a radar needs 3 to 12`},
		{"none of the bars'", charts["bars"], Categories{"x"}, ""},
		{"no marks", Chart{}, quarters, ""},
		{"no marks, horizontal", Chart{Horizontal: true}, quarters, ""},
		{"an empty heatmap", Chart{Marks: []Mark{Heatmap{}}}, quarters, ""},
		{"empty units", Chart{Marks: []Mark{Units{}}}, quarters, ""},
		{"an empty funnel", Chart{Marks: []Mark{Funnel{}}}, quarters, ""},
		{"empty dumbbells", Chart{Marks: []Mark{Dumbbell{}, Dumbbell{Name: "b"}}}, quarters, ""},
		{"a pie", Chart{Marks: []Mark{Pie{X: quarters, Y: []float64{1, 2, 3, 4}}}}, Categories{"x", "x"}, ""},
		{"an empty list", Chart{Marks: []Mark{line}}, Categories{}, ""},
	} {
		c := tt.c
		c.X.Categories = tt.list
		_, err := c.Render()
		if tt.want != "" {
			if err == nil || err.Error() != tt.want {
				t.Errorf("%s: error %v\nwant %s", tt.name, err, tt.want)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		checkedDoc(t, &c)
	}
}

// TestCategoriesDomain checks that a value whose category is not listed
// does not count toward the Y domain, that a chart waiting for its first
// point draws the axis, and that annotations follow the list.
func TestCategoriesDomain(t *testing.T) {
	c := Chart{Marks: []Mark{Bar{Name: "a", X: quarters, Y: []float64{1, 2, 900, 3}}, RuleX{X: Categories{"Q3", "Q4"}}}}
	c.X.Categories = Categories{"Q4", "Q1", "Q2"}
	doc := checkedDoc(t, &c)
	if _, _, y := geometry(t, mustRender(t, &c)); y != "linear 0 3" {
		t.Errorf("data-hp-y %q, want one without Q3's 900", y)
	}
	if n := len(query(doc, ".hp-rule-x")); n != 1 {
		t.Errorf("%d rules drawn, want Q4's alone", n)
	}
	empty := Chart{ID: "e", X: Axis{Categories: quarters}, Marks: []Mark{Line{Name: "a"}}}
	out := mustRender(t, &empty)
	if _, x, _ := geometry(t, out); x != "band" {
		t.Errorf("data-hp-x %q, want band before the first point", x)
	}
	if n := strings.Count(string(out), ">Q"); n != 4 {
		t.Errorf("%d category labels, want 4: %s", n, out)
	}
}

// TestCategoriesDescription checks that the description names the listed
// categories, and a time axis is not among them.
func TestCategoriesDescription(t *testing.T) {
	c := catCharts()["bars"]
	c.X.Categories = Categories{"Q4", "Q2", "Q1"}
	if d := description(t, &c); !strings.Contains(d, "3 categories from Q4 to Q1") {
		t.Errorf("description %q", d)
	}
}

// TestMinMargins checks that the plot of every kind of chart keeps the
// margins asked for, and that zero margins change no byte.
func TestMinMargins(t *testing.T) {
	charts := catCharts()
	charts["pie"] = Chart{Marks: []Mark{Pie{X: quarters, Y: []float64{1, 2, 3, 4}}}}
	charts["gauge"] = Chart{Marks: []Mark{Gauge{Value: 3, Max: 10}}}
	charts["treemap"] = Chart{Marks: []Mark{Treemap{X: quarters, Y: []float64{1, 2, 3, 4}}}}
	charts["time"] = Chart{Y: Axis{Label: "ms"}, X: Axis{Label: "Time"}, Marks: []Mark{Line{Name: "a", X: minutes(3, 5), Y: []float64{1, 2, 3}}}}
	charts["equal"] = Chart{EqualScale: true, X: Axis{Domain: [2]float64{0, 10}}, Y: Axis{Domain: [2]float64{0, 10}}}
	charts["standalone"] = Chart{Standalone: true, Title: "T", Marks: charts["bars"].Marks}
	charts["no labels"] = Chart{X: Axis{Hide: true}, Y: Axis{Hide: true}, Marks: charts["line"].Marks}
	for _, name := range mapKeys(charts) {
		t.Run(name, func(t *testing.T) {
			for _, m := range []Margins{{40, 90, 70, 80}, {0, 0, 0, 200}, {Top: 100}, {Right: 150}, {Bottom: 120}, {500, 500, 500, 500}, {16383, 0, 0, 16383}} {
				c := charts[name]
				before := mustPlan(t, &c)
				c.MinMargins = m
				checkedDoc(t, &c)
				p := mustPlan(t, &c)
				if !(p.l >= 0 && p.t >= 0 && p.r <= p.w && p.b <= p.h && p.r-p.l > 0.99 && p.b-p.t > 0.99) {
					t.Errorf("%v: plot %v %v %v %v in %v × %v", m, p.l, p.t, p.r, p.b, p.w, p.h)
				}
				if m.Left+m.Right > p.w-20 || !p.autoH && m.Top+m.Bottom > p.h-20 {
					continue // no room for them
				}
				if !p.autoH && p.h != before.h {
					t.Errorf("%v: the chart's height went from %v to %v", m, before.h, p.h)
				}
				const e = 0.01
				if p.l < m.Left-e || p.t < m.Top-e || p.w-p.r < m.Right-e || p.h-p.b < m.Bottom-e {
					t.Errorf("%v: margins %v %v %v %v", m, p.t, p.w-p.r, p.h-p.b, p.l)
				}
			}
		})
	}
	for _, bad := range []Margins{{Top: -1}, {Right: math.NaN()}, {Bottom: math.Inf(1)}, {Left: 16384}} {
		c := Chart{MinMargins: bad}
		if _, err := c.Render(); err == nil || !strings.HasPrefix(err.Error(), "hyperplot: MinMargins.") {
			t.Errorf("%v: error %v", bad, err)
		}
	}
	c := Chart{MinMargins: Margins{Left: 16384}}
	if _, err := c.Render(); err == nil || err.Error() != "hyperplot: MinMargins.Left 16384 is out of range [0, 16383]" {
		t.Errorf("error %v", err)
	}
}

// TestMinMarginsLabels checks that the labels beside the plot move with it:
// the Y label above it, the X label and the ticks under it.
func TestMinMarginsLabels(t *testing.T) {
	c := Chart{Title: "T", ShowTitle: true, X: Axis{Label: "Quarter"}, Y: Axis{Label: "Spend"}, Marks: catCharts()["bars"].Marks}
	for _, turned := range []bool{false, true} {
		c.Horizontal, c.Height = turned, 300
		c.MinMargins = Margins{}
		a := mustPlan(t, &c)
		c.MinMargins = Margins{Top: a.t + 30, Bottom: a.h - a.b + 20}
		b := mustPlan(t, &c)
		near := func(x, y float64) bool { return math.Abs(x-y) < 1e-9 }
		if !near(b.t, a.t+30) || !near(b.b, a.b-20) {
			t.Fatalf("plot %v to %v, was %v to %v", b.t, b.b, a.t, a.b)
		}
		if !near(b.yLabelY, a.yLabelY+30) || !near(b.xLabelY, a.xLabelY-20) || !near(b.xTickY, a.xTickY-20) || b.titleY != a.titleY {
			t.Errorf("horizontal %v: labels at %v %v %v, title %v; were %v %v %v, %v", turned, b.yLabelY, b.xLabelY, b.xTickY, b.titleY, a.yLabelY, a.xLabelY, a.xTickY, a.titleY)
		}
	}
}
