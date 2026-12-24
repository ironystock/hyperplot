package plot

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var stages = Categories{"Visit", "Sign up", "Trial", "Paid"}

func funnelChart(y ...float64) *Chart {
	return &Chart{ID: "f", Title: "Signups", Width: 480, Marks: []Mark{Funnel{Name: "People", X: stages[:len(y)], Y: y}}}
}

func TestFunnelValidation(t *testing.T) {
	ab := Funnel{Name: "n", X: Categories{"a", "b"}, Y: []float64{2, 1}}
	with := func(f func(*Funnel)) Chart {
		m := ab
		f(&m)
		return Chart{Marks: []Mark{m}}
	}
	line := Line{Name: "l", X: Floats{1}, Y: []float64{1}}
	const pre = `hyperplot: mark 0 (Funnel "n"): `
	for _, tt := range []struct {
		name string
		c    Chart
		want string // "" for no error
	}{
		{"plain", with(func(*Funnel) {}), ""},
		{"pointer", Chart{Marks: []Mark{&ab}}, ""},
		{"empty", Chart{Marks: []Mark{Funnel{}}}, ""},
		{"Horizontal says nothing new", Chart{Horizontal: true, Marks: []Mark{ab}}, ""},
		{"lengths", with(func(m *Funnel) { m.Y = m.Y[:1] }), pre + "X has 2 values but Y has 1"},
		{"slot", with(func(m *Funnel) { m.Slot = 9 }), pre + "Slot 9 is outside 1–8 (0 picks one)"},
		{"slot negative", with(func(m *Funnel) { m.Slot = -1 }), pre + "Slot -1 is outside 1–8 (0 picks one)"},
		{"pinned slot", with(func(m *Funnel) { m.Slot = 8 }), ""},
		{"repeated stage", with(func(m *Funnel) { m.X = Categories{"a", "a"} }), pre + `category "a" appears more than once`},
		{"repeated once cleaned", with(func(m *Funnel) { m.X = Categories{"a\xfe", "a\xff"} }), pre + "category \"a\ufffd\" appears more than once"},
		{"class", with(func(m *Funnel) { m.Class = "hp-x" }), pre + `Class name "hp-x" is reserved (hp and hp-* are hyperplot's)`},
		{"negative and missing", with(func(m *Funnel) { m.Y = []float64{-1, nan} }), ""},
		{"with a line", Chart{Marks: []Mark{ab, line}}, `hyperplot: mark 1 (Line "l") cannot share a chart with mark 0 (Funnel "n"): a Funnel is drawn alone`},
		{"after a line", Chart{Marks: []Mark{line, &ab}}, `hyperplot: mark 1 (Funnel "n") cannot share a chart with mark 0 (Line "l"): a Funnel is drawn alone`},
		{"with a rule", Chart{Marks: []Mark{ab, RuleY{Y: 1}}}, `hyperplot: mark 1 (RuleY) cannot share a chart with mark 0 (Funnel "n"): a Funnel is drawn alone`},
		{"two", Chart{Marks: []Mark{ab, Funnel{Name: "m"}}}, `hyperplot: mark 1 (Funnel "m") cannot share a chart with mark 0 (Funnel "n"): a Funnel is drawn alone`},
		{"with bars, Horizontal", Chart{Horizontal: true, Marks: []Mark{ab, Bar{Name: "b", X: ab.X, Y: ab.Y}}}, `hyperplot: mark 1 (Bar "b") cannot share a chart with mark 0 (Funnel "n"): a Funnel is drawn alone`},
		{"log Y", Chart{Y: Axis{Log: true}, Marks: []Mark{ab}}, pre + "a Funnel needs a linear Y axis; a log axis has no zero"},
		{"log X", Chart{X: Axis{Log: true}, Marks: []Mark{ab}}, ""},
		{"smallest", Chart{Width: 50, Height: 50, Marks: []Mark{ab}}, ""},
		{"Y.Hide", Chart{Y: Axis{Hide: true}, Marks: []Mark{ab}}, ""},
		{"X.Hide", Chart{X: Axis{Hide: true}, Marks: []Mark{ab}}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b, err := tt.c.Render()
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || err.Error() != tt.want) {
				t.Fatalf("error %v\nwant  %q", err, tt.want)
			}
			table, terr := tt.c.Table()
			if (terr == nil) != (err == nil) {
				t.Errorf("Table: %v, Render: %v", terr, err)
			}
			if err == nil {
				assertSpec(t, tt.name, b, []byte(table))
			}
		})
	}
}

// TestFunnelReadings checks what each stage says, in its row, its bar's
// title and its label, and the description.
func TestFunnelReadings(t *testing.T) {
	for _, tt := range []struct {
		name   string
		y      []float64
		rows   []string // the rows' entry values
		labels []string
		desc   string
	}{
		{
			"plain",
			[]float64{12000, 4800, 1920, 310},
			[]string{"12,000", "4,800; Conversion 40%; Overall 40%", "1,920; Conversion 40%; Overall 16%", "310; Conversion 16.1%; Overall 2.58%"},
			[]string{"12,000", "4,800 · 40%", "1,920 · 40%", "310 · 16.1%"},
			"Funnel of People over 4 stages, from Visit (12,000) to Paid (310): 2.58% of the first stage.",
		},
		{
			"a missing stage is passed over",
			[]float64{100, nan, 50, 25},
			[]string{"100", "–", "50; Conversion 50%; Overall 50%", "25; Conversion 50%; Overall 25%"},
			[]string{"100", "50 · 50%", "25 · 50%"},
			"Funnel of People over 4 stages, from Visit (100) to Paid (25): 25% of the first stage. 1 stage with no data.",
		},
		{
			"the first is missing",
			[]float64{-5, 50, 60},
			[]string{"–", "50", "60; Conversion 120%; Overall 120%"},
			[]string{"50", "60 · 120%"},
			"Funnel of People over 3 stages, from Sign up (50) to Trial (60): 120% of the first stage. 1 stage with no data.",
		},
		{
			"a stage of zero",
			[]float64{10, 0, 5},
			[]string{"10", "0; Conversion 0%; Overall 0%", "5; Overall 50%"},
			[]string{"10", "0 · 0%", "5"},
			"Funnel of People over 3 stages, from Visit (10) to Trial (5): 50% of the first stage.",
		},
		{"one stage", []float64{7}, []string{"7"}, []string{"7"}, "Funnel of People over 1 stage, Visit (7)."},
		{"nothing yet", []float64{0, nan}, []string{"0", "–"}, nil, "Funnel of People over 2 stages. No data."},
		{"none", nil, nil, nil, "Funnel of People. No data."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root, tips, _ := bubbleDOM(t, funnelChart(tt.y...))
			if got := rowValues(t, tips); !slices.Equal(got, tt.rows) {
				t.Errorf("rows %q, want %q", got, tt.rows)
			}
			var labels []string
			for _, n := range query(root, "g.hp-labels > text") {
				if n.hasClass("hp-label") && !n.hasClass("hp-empty") {
					labels = append(labels, n.text())
				}
			}
			if !slices.Equal(labels, tt.labels) {
				t.Errorf("labels %q, want %q", labels, tt.labels)
			}
			if got := query(root, "desc")[0].text(); got != tt.desc {
				t.Errorf("description %q\nwant        %q", got, tt.desc)
			}
			if n := len(query(root, "path.hp-hit[data-hp-i]")); n != len(tt.y) {
				t.Errorf("%d targets for %d stages", n, len(tt.y))
			}
			empty := len(query(root, "text.hp-empty"))
			if want := strings.Contains(tt.desc, "No data."); (empty == 1) != want {
				t.Errorf("%d empty messages", empty)
			}
		})
	}
}

// TestFunnelLabelsWithoutValues checks that a Y.Format that writes nothing
// leaves the conversions alone in the labels, with no separator.
func TestFunnelLabelsWithoutValues(t *testing.T) {
	c := funnelChart(100, 40, 0, 10)
	c.Y.Format = func(float64) string { return "" }
	root, _, _ := bubbleDOM(t, c)
	var got []string
	for _, n := range query(root, "g.hp-labels > text") {
		got = append(got, n.text())
	}
	if want := []string{"40%", "0%"}; !slices.Equal(got, want) {
		t.Errorf("labels %q, want %q", got, want)
	}
}

// TestFunnelLowRows checks that in a chart too low for every name no value
// stands beside a row without one, where it would be read as a neighbor's.
func TestFunnelLowRows(t *testing.T) {
	c := &Chart{ID: "f", Height: 70, Marks: []Mark{Funnel{Name: "n", X: Categories{"a", "b", "c", "d", ""}, Y: []float64{nan, 4, 3, 2, 1}}}}
	ys := func(sel string) (out []string) {
		root, _, _ := bubbleDOM(t, c)
		for _, n := range query(root, sel) {
			out = append(out, n.get("y"))
		}
		return out
	}
	names, values := ys("g.hp-axis-y > text"), ys("g.hp-labels > text")
	if len(names) != 2 || len(values) != 2 || values[0] != names[1] {
		t.Errorf("names at %q, values at %q: want a and c, and the values of c and the stage without a name", names, values)
	}
	c.X.Hide = true
	if got := ys("g.hp-labels > text"); len(got) != 2 {
		t.Errorf("values at %q without names, want every other one", got)
	}
}

// TestFunnelBars checks that bars are centered, that width alone carries
// the value, and that the labels stay in the chart.
func TestFunnelBars(t *testing.T) {
	c := funnelChart(200, 100, 0, 50)
	root, tips, _ := bubbleDOM(t, c)
	bars := query(root, "path.hp-funnel")
	if len(bars) != 4 {
		t.Fatalf("%d bars, want 4", len(bars))
	}
	pr, _ := strconv.ParseFloat(strings.Fields(root.get("data-hp-plot"))[2], 64)
	var full, height float64
	for i, n := range bars {
		x0, y0, x1, y1 := boxOf(t, n.get("d"))
		if i == 0 {
			full, height = x1-x0, y1-y0
			if math.Abs(x1-pr) > 0.02 {
				t.Errorf("the largest stage ends at %g, the plot at %g", x1, pr)
			}
		}
		if want := full * []float64{1, 0.5, 0, 0.25}[i]; math.Abs(x1-x0-want) > 0.03 {
			t.Errorf("bar %d is %g wide, want %g", i, x1-x0, want)
		}
		if math.Abs(y1-y0-height) > 0.03 {
			t.Errorf("bar %d is %g high, the first %g", i, y1-y0, height)
		}
		if math.Abs(x1-tips.Pts[i][0]) > 0.02 || math.Abs((y0+y1)/2-tips.Pts[i][1]) > 0.02 {
			t.Errorf("anchor %v, bar %d ends at %g, %g", tips.Pts[i], i, x1, (y0+y1)/2)
		}
	}
	if got, want := query(bars[1], "title")[0].text(), "People · Sign up: 100; Conversion 50%; Overall 50%"; got != want {
		t.Errorf("title %q, want %q", got, want)
	}

	// A chart too narrow for the values leaves them out.
	c.Width = 90
	root, _, _ = bubbleDOM(t, c)
	if n := query(root, "text.hp-label"); len(n) > 0 {
		t.Errorf("%q at 90 px", n[0].text())
	}
}

// TestFunnelLiveData checks that no value makes a chart fail, and that its
// size and its groups stay as the values change.
func TestFunnelLiveData(t *testing.T) {
	height := ""
	for _, y := range [][]float64{
		{4, 3, 2, 1},
		{0, 0, 0, 0},
		{nan, nan, nan, nan},
		{1e300, 1e300, 5e-324, 1},
		{5e-324, 1e300, 0, 1},
		{-1, math.Inf(1), 1e301, 2},
	} {
		root, _, _ := bubbleDOM(t, funnelChart(y...))
		if h := root.get("height"); height == "" {
			height = h
		} else if h != height {
			t.Errorf("%v: height %s, was %s", y, h, height)
		}
		if n := len(query(root, "g.hp-series")); n != 1 {
			t.Errorf("%v: %d groups", y, n)
		}
	}
}

func TestConversion(t *testing.T) {
	for _, tt := range []struct {
		v, from float64
		want    string
	}{
		{1, 3, "33.3%"},
		{2, 3, "66.7%"},
		{1, 1, "100%"},
		{999.6, 1000, "100%"},
		{31, 1200, "2.58%"},
		{1, 30000, "0.00333%"},
		{12345, 1000, "1,230%"},
		{0, 5, "0%"},
		{5, 0, ""},
		{0, 0, ""},
		{1e300, 5e-324, ""},
		{5e-324, 1e300, "0%"},
	} {
		if got := conversion(tt.v, tt.from); got != tt.want {
			t.Errorf("conversion(%g, %g) = %q, want %q", tt.v, tt.from, got, tt.want)
		}
	}
}
