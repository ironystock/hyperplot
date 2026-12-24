package plot

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var teams = Categories{"Engineering", "Design", "Operations"}

// unitsChart draws ys over the first teams, as series named A, B and so on.
func unitsChart(per float64, ys ...[]float64) *Chart {
	c := &Chart{ID: "u", Title: "Staff", Width: 480}
	for i, y := range ys {
		c.Marks = append(c.Marks, Units{Name: string(rune('A' + i)), X: teams[:len(y)], Y: y, Per: per})
	}
	return c
}

// fuzzRender renders c and same, a chart that differs only in its values,
// and checks that both fail or neither, that Table does as Render does, and
// that the output is well formed and meets the spec.
func fuzzRender(t *testing.T, c, same *Chart) {
	t.Helper()
	out, err := c.Render()
	if _, err2 := same.Render(); (err == nil) != (err2 == nil) {
		t.Fatalf("%v, but all ones: %v", err, err2)
	}
	if err != nil {
		return
	}
	table, err := c.Table()
	if err != nil {
		t.Fatalf("Table failed where Render succeeded: %v", err)
	}
	if _, err := parseSVG(out); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if v := checkSpec(out, []byte(table)); len(v) > 0 {
		t.Fatalf("spec violations:\n%s\n%s\n%s", strings.Join(v, "\n"), out, table)
	}
}

func TestUnitsValidation(t *testing.T) {
	ab := Units{Name: "n", X: Categories{"a", "b"}, Y: []float64{2, 1}}
	with := func(f func(*Units)) Chart {
		m := ab
		f(&m)
		return Chart{Marks: []Mark{m}}
	}
	and := func(f func(*Units)) Chart {
		m := ab
		m.Name = "m"
		f(&m)
		return Chart{Marks: []Mark{ab, m}}
	}
	nine := Chart{}
	for i := range 9 {
		nine.Marks = append(nine.Marks, Units{Name: strconv.Itoa(i)})
	}
	line := Line{Name: "l", X: Floats{1}, Y: []float64{1}}
	const pre = `hyperplot: mark 0 (Units "n"): `
	const pre1 = `hyperplot: mark 1 (Units "m"): `
	for _, tt := range []struct {
		name string
		c    Chart
		want string // "" for no error
	}{
		{"plain", with(func(*Units) {}), ""},
		{"pointer", Chart{Marks: []Mark{&ab}}, ""},
		{"empty", Chart{Marks: []Mark{Units{}}}, ""},
		{"Horizontal says nothing new", Chart{Horizontal: true, Marks: []Mark{ab}}, ""},
		{"nine series", nine, ErrTooManySeries.Error() + " (the chart has 9)"},
		{"lengths", with(func(m *Units) { m.Y = m.Y[:1] }), pre + "X has 2 values but Y has 1"},
		{"slot", with(func(m *Units) { m.Slot = 9 }), pre + "Slot 9 is outside 1–8 (0 picks one)"},
		{"one slot twice", Chart{Marks: []Mark{Units{Name: "a", Slot: 2}, Units{Name: "b", Slot: 2}}}, `hyperplot: mark 0 (Units "a") and mark 1 (Units "b") are both pinned to Slot 2`},
		{"repeated category", with(func(m *Units) { m.X = Categories{"a", "a"} }), pre + `category "a" appears more than once`},
		{"class", with(func(m *Units) { m.Class = "hp-x" }), pre + `Class name "hp-x" is reserved (hp and hp-* are hyperplot's)`},
		{"negative Per", with(func(m *Units) { m.Per = -1 }), pre + "Per -1 is not a positive number (0 means 1)"},
		{"Per NaN", with(func(m *Units) { m.Per = nan }), pre + "Per NaN is not a positive number (0 means 1)"},
		{"Per infinite", with(func(m *Units) { m.Per = math.Inf(1) }), pre + "Per +Inf is not a positive number (0 means 1)"},
		{"least Per", with(func(m *Units) { m.Per = 5e-324 }), ""},
		{"most Per", with(func(m *Units) { m.Per = 1e300 }), ""},
		{"another Per", and(func(m *Units) { m.Per = 5 }), pre1 + `Per 5 differs from the 1 of mark 0 (Units "n"); all icons of a chart stand for the same`},
		{"1 is the default Per", and(func(m *Units) { m.Per = 1 }), ""},
		{"another Icon", and(func(m *Units) { m.Icon = IconPerson }), pre1 + `Icon differs from that of mark 0 (Units "n"); colors tell the series apart`},
		{"Icon below", with(func(m *Units) { m.Icon = -1 }), pre + "Icon -1 is unknown"},
		{"Icon above", with(func(m *Units) { m.Icon = IconPerson + 1 }), pre + "Icon 3 is unknown"},
		{"Icon far above", and(func(m *Units) { m.Icon = math.MaxInt }), pre1 + "Icon " + strconv.Itoa(math.MaxInt) + " is unknown"},
		{"with a line", Chart{Marks: []Mark{ab, line}}, `hyperplot: mark 1 (Line "l") cannot share a chart with mark 0 (Units "n"): Units share one only with other Units`},
		{"after a line", Chart{Marks: []Mark{line, &ab}}, `hyperplot: mark 1 (Units "n") cannot share a chart with mark 0 (Line "l"): Units share one only with other Units`},
		{"with a funnel", Chart{Marks: []Mark{ab, Funnel{Name: "f"}}}, `hyperplot: mark 1 (Funnel "f") cannot share a chart with mark 0 (Units "n"): Units share one only with other Units`},
		{"log axes", Chart{X: Axis{Log: true}, Y: Axis{Log: true}, Marks: []Mark{ab}}, ""},
		{"smallest", Chart{Width: 50, Height: 50, Marks: []Mark{ab}}, ""},
		{"X.Hide", Chart{X: Axis{Hide: true}, Marks: []Mark{ab}}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b, err := tt.c.Render()
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || err.Error() != tt.want) {
				t.Fatalf("error %v\nwant  %q", err, tt.want)
			}
			if tt.name == "nine series" && !errors.Is(err, ErrTooManySeries) {
				t.Errorf("%v is not ErrTooManySeries", err)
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

// iconsOf returns how many icons each path.hp-units of root draws, and its
// title.
func iconsOf(root *xnode) (counts []int, titles []string) {
	for _, n := range query(root, "g.hp-series > path.hp-units") {
		counts = append(counts, strings.Count(n.get("d"), "M"))
		titles = append(titles, query(n, "title")[0].text())
	}
	return counts, titles
}

// TestUnitsReadings checks that the icons, what the texts say and what the
// legend and the description say of an icon agree: values are written
// exactly, icons are their rounding, and a chart that rounds says so.
func TestUnitsReadings(t *testing.T) {
	for _, tt := range []struct {
		name   string
		c      *Chart
		icons  []int
		titles []string
		rows   []string // the row bands' titles, which the client announces
		legend string
		desc   string
	}{
		{
			"one to one", unitsChart(0, []float64{3, 0, 5}),
			[]int{3, 0, 5},
			[]string{"A · Engineering: 3", "A · Design: 0", "A · Operations: 5"},
			[]string{"Engineering: A 3", "Design: A 0", "Operations: A 5"},
			"", "Unit chart of A, over 3 categories from Engineering to Operations. Each icon is 1. Values 0 to 5.",
		},
		{
			"whole tens round nothing", unitsChart(10, []float64{30, 0, 50}),
			[]int{3, 0, 5},
			[]string{"A · Engineering: 30", "A · Design: 0", "A · Operations: 50"},
			[]string{"Engineering: A 30", "Design: A 0", "Operations: A 50"},
			"A|= 10", "Unit chart of A, over 3 categories from Engineering to Operations. Each icon is 10. Values 0 to 50.",
		},
		{
			"rounded", unitsChart(10, []float64{37, 52, 3}, []float64{35, 34.9, nan}),
			[]int{4, 5, 0, 4, 3, 0},
			[]string{"A · Engineering: 37", "A · Design: 52", "A · Operations: 3", "B · Engineering: 35", "B · Design: 34.9", "B · Operations: no data"},
			[]string{"Engineering: A 37, B 35", "Design: A 52, B 34.9", "Operations: A 3, B no data"},
			"A|B|= 10",
			"Unit chart with 2 series: A, B, over 3 categories from Engineering to Operations. Each icon is 10; counts are rounded to the nearest icon. Values 3 to 52. 1 value too small for an icon. 1 value missing.",
		},
		{
			"fractions without a half that is not one", unitsChart(0.1, []float64{0.35, 0.3, 0.05}),
			[]int{4, 3, 1},
			[]string{"A · Engineering: 0.35", "A · Design: 0.3", "A · Operations: 0.05"},
			[]string{"Engineering: A 0.35", "Design: A 0.3", "Operations: A 0.05"},
			"A|= 0.1", "Unit chart of A, over 3 categories from Engineering to Operations. Each icon is 0.1; counts are rounded to the nearest icon. Values 0.05 to 0.35.",
		},
		{
			"negative and not numbers", unitsChart(0, []float64{-3, math.Inf(1), 1e301}),
			[]int{0, 0, 0},
			[]string{"A · Engineering: no data", "A · Design: no data", "A · Operations: no data"},
			[]string{"Engineering: A no data", "Design: A no data", "Operations: A no data"},
			"", "Unit chart of A, over 3 categories from Engineering to Operations. No data.",
		},
		{
			"zeros are data", unitsChart(0, []float64{0}),
			[]int{0},
			[]string{"A · Engineering: 0"},
			[]string{"Engineering: A 0"},
			"", "Unit chart of A, over 1 category: Engineering. Each icon is 1. Every value is 0.",
		},
		{
			"huge", func() *Chart {
				c := unitsChart(0, []float64{3.7e6, 1.4e6, 1000})
				c.Y.Unit = " people"
				return c
			}(),
			[]int{185, 70, 0},
			[]string{"A · Engineering: 3.7M people", "A · Design: 1.4M people", "A · Operations: 1,000 people"},
			[]string{"Engineering: A 3.7M people", "Design: A 1.4M people", "Operations: A 1,000 people"},
			"A|= 20,000 people",
			"Unit chart of A, over 3 categories from Engineering to Operations. Each icon is 20,000 people, raised from 1 so that the icons fit; counts are rounded to the nearest icon. Values 1,000 to 3.7M people. 1 value too small for an icon.",
		},
		{"no rows", unitsChart(0, nil), nil, nil, nil, "", "Unit chart of A. No data."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root, _, _ := bubbleDOM(t, tt.c)
			icons, titles := iconsOf(root)
			if !slices.Equal(icons, tt.icons) {
				t.Errorf("icons %v, want %v", icons, tt.icons)
			}
			if !slices.Equal(titles, tt.titles) {
				t.Errorf("titles %q\nwant   %q", titles, tt.titles)
			}
			var rows []string
			for _, n := range query(root, "path.hp-hit > title") {
				rows = append(rows, n.text())
			}
			if !slices.Equal(rows, tt.rows) {
				t.Errorf("rows %q\nwant %q", rows, tt.rows)
			}
			if got := legendLabels(root); got != tt.legend {
				t.Errorf("legend %q, want %q", got, tt.legend)
			}
			if got := query(root, "desc")[0].text(); got != tt.desc {
				t.Errorf("description %q\nwant        %q", got, tt.desc)
			}
			if got, want := len(query(root, "text.hp-empty")) == 1, strings.Contains(tt.desc, "No data."); got != want {
				t.Errorf("says No data: %v, want %v", got, want)
			}
		})
	}
}

// TestUnitsPerText checks that a Y.Format too coarse for what one icon
// stands for does not make the legend and the description say something
// else, and that any other is kept.
func TestUnitsPerText(t *testing.T) {
	fixed := func(n int, by float64, unit string) func(float64) string {
		return func(v float64) string { return strconv.FormatFloat(v*by, 'f', n, 64) + unit }
	}
	for _, tt := range []struct {
		name   string
		per    float64
		format func(float64) string
		want   string
	}{
		{"no format", 0.4, nil, "0.4 kg"},
		{"rounded to 0", 0.4, fixed(0, 1, ""), "0.4 kg"},
		{"rounded up", 0.6, fixed(0, 1, ""), "0.6 kg"},
		{"rounded down", 2.5, fixed(0, 1, ""), "2.5 kg"},
		{"thousands of a hundred", 100, fixed(0, 1e-3, "K"), "100 kg"},
		{"thousands", 2000, fixed(0, 1e-3, "K"), "2K kg"},
		{"a digit that says it", 0.3, fixed(1, 1, ""), "0.3 kg"},
		{"whole numbers", 10, fixed(0, 1, ""), "10 kg"},
		{"percent", 0.05, fixed(0, 100, "%"), "5% kg"},
		{"percent of a third", 1.0 / 3, fixed(0, 100, "%"), "33% kg"},
		{"one text for all", 10, func(float64) string { return "x" }, "10 kg"},
		{"a dash", 10, func(float64) string { return "–" }, "10 kg"},
		{"most", 1e300, func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }, "1e+300 kg"},
	} {
		c := unitsChart(tt.per, []float64{tt.per})
		c.Y = Axis{Format: tt.format, Unit: " kg"}
		root, _, _ := bubbleDOM(t, c)
		if got := legendLabels(root); got != "A|= "+tt.want {
			t.Errorf("%s: legend %q, want %q", tt.name, got, "A|= "+tt.want)
		}
		if got := query(root, "desc")[0].text(); !strings.Contains(got, "Each icon is "+tt.want+".") {
			t.Errorf("%s: description %q lacks %q", tt.name, got, tt.want)
		}
	}
	// What a raised Per was raised from, too.
	c := unitsChart(0.4, []float64{4000})
	c.Y.Format = fixed(0, 1, "")
	root, _, _ := bubbleDOM(t, c)
	if got := query(root, "desc")[0].text(); !strings.Contains(got, "raised from 0.4 so that") {
		t.Errorf("description %q does not say what Per was raised from", got)
	}
}

// TestUnitsIcons checks each icon's outline: one closed subpath each, in
// the box it is given.
func TestUnitsIcons(t *testing.T) {
	for _, icon := range []Icon{IconDot, IconSquare, IconPerson} {
		c := unitsChart(0, []float64{3})
		m := c.Marks[0].(Units)
		m.Icon = icon
		c.Marks[0] = m
		root, _, _ := bubbleDOM(t, c)
		d := query(root, "path.hp-units")[0].get("d")
		if m, z := strings.Count(d, "M"), strings.Count(d, "Z"); m != 3 || z != 3 {
			t.Errorf("icon %d: %d subpaths, %d closed, want 3", icon, m, z)
		}
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		g := p.el.mark.(*units).unitGrid
		size := g.pitch - g.gap()
		first, _, _ := strings.Cut(d, "Z")
		// boxOf takes the ends of arcs, which for the dot leave out its top
		// and bottom.
		x0, y0, x1, y1 := boxOf(t, first+"Z")
		if x1-x0 > size+0.02 || y1-y0 > size+0.02 || x1-x0 < size/2 {
			t.Errorf("icon %d: %g × %g in a box of %g", icon, x1-x0, y1-y0, size)
		}
	}
}

// TestUnitsLayout checks that icons stand in the row they belong to and in
// the plot, no two in one place, at every size and count, that there are at
// most 1,000 of them, and that their number is what one icon stands for
// makes of the values.
func TestUnitsLayout(t *testing.T) {
	for _, per := range []float64{0, 5, 1e-9} {
		for _, top := range []float64{0, 1, 9, 10, 11, 40, 333, 2500, 1e6, 1e300} {
			for _, w := range []float64{50, 90, 320, 640} {
				for _, h := range []float64{0, 50, 120, 400} {
					c := unitsChart(per, []float64{top, top / 2, 1}, []float64{top / 3, 0, nan})
					c.Width, c.Height = w, h
					p, err := newPlan(c)
					if err != nil {
						t.Fatal(err)
					}
					m := p.el.mark.(*units)
					name := strconv.FormatFloat(top, 'g', -1, 64) + " per " + strconv.FormatFloat(per, 'g', -1, 64) + " in " + strconv.Itoa(int(w)) + "×" + strconv.Itoa(int(h))
					if m.per < m.asked {
						t.Errorf("%s: an icon came to stand for %g", name, m.per)
					}
					total, longest := m.need(3)
					if total > maxIcons {
						t.Errorf("%s: %g icons", name, total)
					}
					if float64(m.line*m.lines) < longest {
						t.Errorf("%s: %g icons in %d lines of %d", name, longest, m.lines, m.line)
					}
					if m.per != m.asked { // no smaller step would have done
						per := m.per
						m.per = prevStep(per)
						if m.per >= m.asked {
							n, l := m.need(3)
							step := p.x.band.Step()
							if _, ok := gridFor(l, p.r-p.l, step-math.Min(rowPad, step/4), fullPitch(p.f)); ok && n <= maxIcons {
								t.Errorf("%s: an icon stands for %g where %g would do", name, per, m.per)
							}
						}
						m.per = per
					}
					size := m.pitch - m.gap()
					half := p.x.band.Step() / 2
					for i := range p.cats {
						n := 0
						for _, s := range m.series {
							n += int(m.icons(s.y[i]))
						}
						seen := map[[2]float64]bool{}
						for k := range n {
							x, y := m.at(p, i, n, k)
							if at := [2]float64{r2(x), r2(y)}; seen[at] {
								t.Fatalf("%s: two icons at %v", name, at)
							} else {
								seen[at] = true
							}
							if x < p.l-0.01 || x+size > p.r+0.01 && m.line > 1 || y < p.bandCenter(i)-half-0.01 || y+size > p.bandCenter(i)+half+0.01 {
								t.Fatalf("%s: icon %d of row %d at %g, %g, size %g, leaves the row", name, k, i, x, y, size)
							}
						}
					}
					if c.Width == 320 && m.pitch < minPitch && h != 50 {
						t.Errorf("%s: icons %g px apart", name, m.pitch)
					}
				}
			}
		}
	}
}

// prevStep returns the largest 1, 2 or 5 times a power of ten below v.
func prevStep(v float64) float64 {
	s := nextStep(v/10, true)
	for {
		n := nextStep(s, false)
		if n >= v {
			return s
		}
		s = n
	}
}

func TestNextStep(t *testing.T) {
	for _, tt := range []struct{ v, above, from float64 }{
		{1, 2, 1},
		{2, 5, 2},
		{5, 10, 5},
		{0.1, 0.2, 0.1},
		{0.3, 0.5, 0.5},
		{7, 10, 10},
		{1000, 2000, 1000},
		{999.9999, 1000, 1000},
		{1e300, 2e300, 1e300},
	} {
		if got := nextStep(tt.v, false); got != tt.above {
			t.Errorf("above %g: %g, want %g", tt.v, got, tt.above)
		}
		if got := nextStep(tt.v, true); got != tt.from {
			t.Errorf("from %g: %g, want %g", tt.v, got, tt.from)
		}
	}
	if got := nextStep(5e-324, false); !(got > 5e-324) {
		t.Errorf("above the least float: %g", got)
	}
}

// TestUnitsManyRows checks a chart with more rows than icons fit: a row
// keeps its one icon rather than all of them vanishing.
func TestUnitsManyRows(t *testing.T) {
	c := &Chart{ID: "u", Marks: []Mark{Units{Name: "n", X: numbered(1200), Y: ones(1200)}}}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	if m := p.el.mark.(*units); m.per != 1 {
		t.Errorf("an icon stands for %g, so no row has one", m.per)
	}
}

// TestUnitsLiveData checks that no value makes a chart fail, and that its
// height, groups and paths stay in place as the values change.
func TestUnitsLiveData(t *testing.T) {
	was := ""
	for _, y := range [][]float64{
		{4, 3, 2},
		{0, 0, 0},
		{nan, nan, nan},
		{1e300, 1e300, 5e-324},
		{5e-324, 0, 1},
		{-1, math.Inf(1), 1e301},
	} {
		// Per is set, so the legend has its key throughout.
		root, tips, _ := bubbleDOM(t, unitsChart(2, y, []float64{1, 2, 30}))
		icons, _ := iconsOf(root)
		got := root.get("height") + " " + strconv.Itoa(len(icons)) + " " + strconv.Itoa(len(tips.Rows))
		for _, n := range query(root, "[id]") {
			got += " " + n.get("id")
		}
		if was == "" {
			was = got
		} else if got != was {
			t.Errorf("%v: %s\nwas %s", y, got, was)
		}
	}
}

// TestUnitsAutoHeight pins what the automatic height depends on: the number
// of rows, and the legend row that the key of a raised Per adds.
func TestUnitsAutoHeight(t *testing.T) {
	height := func(c *Chart) float64 {
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		return p.h
	}
	const legendRow = 18 // at the default font size
	low, high := []float64{9, 3, 1}, []float64{9000, 300, 1}
	base := height(unitsChart(0, low))
	if got := height(unitsChart(0, []float64{100, 100, 0})); got != base {
		t.Errorf("height %g with more icons, was %g", got, base)
	}
	if got := height(unitsChart(0, high)); got != base+legendRow {
		t.Errorf("height %g with the key of a raised Per, want %g", got, base+legendRow)
	}
	// With a legend in every frame, and room beside its keys, it stays.
	if a, b := height(unitsChart(2, low)), height(unitsChart(2, high)); a != b {
		t.Errorf("heights %g and %g where the legend is there throughout", a, b)
	}
	if a, b := height(unitsChart(0, low, low)), height(unitsChart(0, high, low)); a != b {
		t.Errorf("heights %g and %g with two series", a, b)
	}
}

// TestUnitsSize records what 1,000 icons weigh (docs/DESIGN.md quotes it).
func TestUnitsSize(t *testing.T) {
	for icon, limit := range []int{65_000, 150_000, 150_000} {
		c := unitsAtCap(Icon(icon))
		b := mustRender(t, c)
		assertSpec(t, "cap", b, []byte(mustTable(t, c)))
		t.Logf("1,000 of icon %d: %d bytes", icon, len(b))
		if len(b) > limit {
			t.Errorf("1,000 of icon %d: %d bytes, want at most %d", icon, len(b), limit)
		}
	}
}

// unitsAtCap draws 1,000 icons, in 2 series over 5 rows.
func unitsAtCap(icon Icon) *Chart {
	c := &Chart{Title: "Seats", Height: 500}
	for i := range 2 {
		c.Marks = append(c.Marks, Units{Name: "Series " + strconv.Itoa(i+1), X: numbered(5), Y: []float64{100, 100, 100, 100, 100}, Icon: icon})
	}
	return c
}

func FuzzUnits(f *testing.F) {
	f.Add("Staff", "a", 1.0, 2.0, 3.0, 0.0, uint8(4), uint16(0))
	f.Add("", "x", math.NaN(), math.Inf(1), -1.0, 10.0, uint8(3), uint16(1))
	f.Add("<b>&\"", "\x00\r\n\x1f", 1e300, 5e-324, 0.0, 5e-324, uint8(12), uint16(2|8))
	f.Add("n", "日本 語 long name", 1e-9, 1.0, 1e9, 1e300, uint8(40), uint16(3|16|32|256))
	f.Add("n", "x\xfe", 0.5, 2.5, 999.5, -1.0, uint8(2), uint16(64|4))
	f.Fuzz(func(t *testing.T, name, cat string, a, b, c, per float64, n uint8, opt uint16) {
		vals := [5]float64{a, b, c, a / 7, b / 1000}
		ch := &Chart{
			Title: name, Standalone: opt&8 != 0, ShowTitle: opt&16 != 0,
			Width: 50 + float64(opt%700), Height: float64(opt >> 4 % 400),
			X: Axis{Label: cat, WrapLabels: opt&32 != 0}, Y: Axis{Unit: name},
		}
		if ch.Height > 0 {
			ch.Height += 50
		}
		if opt&128 != 0 {
			ch.Y.Format = func(float64) string { return cat }
		}
		if opt&64 != 0 {
			ch.FontSize = 4 + float64(opt>>7%93)
		}
		same := *ch
		for s := range 1 + int(opt&3) {
			m := Units{Name: strconv.Itoa(s) + name, Per: per, Icon: Icon(opt >> 10 % 5)}
			for i := range int(n % 60) {
				if (i+s)%7 == 6 {
					continue // a category this series lacks
				}
				m.X = append(m.X, cat+strconv.Itoa(i))
				m.Y = append(m.Y, vals[(i+s)%5])
			}
			ch.Marks = append(ch.Marks, m)
			m.Y = ones(len(m.Y))
			same.Marks = append(same.Marks, m)
		}
		fuzzRender(t, ch, &same)
	})
}
