package plot

import (
	"bytes"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// binD matches a bin's path: square ends, M x0,base V end H x1 V base Z.
var binD = regexp.MustCompile(`^M([-\d.]+),([-\d.]+)V([-\d.]+)H([-\d.]+)V([-\d.]+)Z$`)

// binRect is a drawn bin: its id and the numbers of its path.
type binRect struct {
	id               string
	x0, x1, base, to float64
	title            string
}

// binRects returns the chart's drawn bins in document order, after
// checking the chart against the spec.
func binRects(t *testing.T, c *Chart) []binRect {
	t.Helper()
	out := mustRender(t, c)
	table, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	assertSpec(t, "bins", out, []byte(table))
	dom, err := parseDOM(out)
	if err != nil {
		t.Fatal(err)
	}
	var rects []binRect
	for _, n := range query(dom, "path.hp-bin") {
		m := binD.FindStringSubmatch(n.get("d"))
		if m == nil || !n.hasClass("hp-bar") {
			t.Fatalf("bin class %q d %q", n.get("class"), n.get("d"))
		}
		num := func(i int) float64 {
			v, err := strconv.ParseFloat(m[i], 64)
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
		if m[2] != m[5] {
			t.Errorf("bin d %q does not end on its base", n.get("d"))
		}
		rects = append(rects, binRect{n.get("id"), num(1), num(4), num(2), num(3), query(n, "title")[0].text()})
	}
	return rects
}

// evenTimes returns n+1 edges step apart from t0.
func evenTimes(n int, step time.Duration) Times {
	out := make(Times, n+1)
	for i := range out {
		out[i] = t0.Add(time.Duration(i) * step)
	}
	return out
}

func TestBinsErrors(t *testing.T) {
	bins := func(e Values, y ...float64) Mark { return Bins{Name: "b", Edges: e, Y: y} }
	ny := mustZone("America/New_York")
	midnight := func(d int) time.Time { return time.Date(2026, time.March, d, 0, 0, 0, 0, ny) }
	tests := []struct {
		name  string
		marks []Mark
		want  string
	}{
		{"count", []Mark{bins(Floats{0, 1, 2}, 1, 2, 3)}, `mark 0 (Bins "b"): Edges has 3 values; want 4 (one more than Y)`},
		{"edges without values", []Mark{bins(Floats{0, 1, 2})}, `mark 0 (Bins "b"): Edges has 3 values; want 1 (one more than Y)`},
		{"nil edges", []Mark{bins(nil, 1)}, `mark 0 (Bins "b"): Edges has 0 values; want 2 (one more than Y)`},
		{"repeated edge", []Mark{bins(Floats{0, 10, 20, 30, 30}, 1, 2, 3, 4)}, `mark 0 (Bins "b"): Edges must increase (edge 4, 30, is not above edge 3, 30)`},
		{"descending times", []Mark{bins(Times{t0, t0.Add(-time.Hour)}, 1)}, `mark 0 (Bins "b"): Edges must increase (edge 1, 2026-03-03T13:00:00Z, is not above edge 0, 2026-03-03T14:00:00Z)`},
		{"uneven", []Mark{bins(Floats{0, 10, 20, 30, 50}, 1, 2, 3, 4)}, `mark 0 (Bins "b"): Edges must be evenly spaced (interval 3 is 20 wide, interval 0 is 10)`},
		{"uneven times", []Mark{bins(Times{t0, t0.Add(time.Minute), t0.Add(3 * time.Minute)}, 1, 2)}, `mark 0 (Bins "b"): Edges must be evenly spaced (interval 1 is 2m0s wide, interval 0 is 1m0s)`},
		// A nanosecond is uneven: Times are compared exactly.
		{"uneven by 1 ns", []Mark{bins(Times{t0, t0.Add(time.Second), t0.Add(2*time.Second + 1)}, 1, 2)}, `interval 1 is 1.000000001s wide, interval 0 is 1s`},
		// The day New York's clocks go forward has 23 hours.
		{"midnights across DST", []Mark{bins(Times{midnight(7), midnight(8), midnight(9)}, 1, 2)}, `mark 0 (Bins "b"): Edges must be evenly spaced (interval 1 is 23h0m0s wide, interval 0 is 24h0m0s)`},
		{"categories", []Mark{bins(Categories{"a", "b"}, 1)}, `mark 0 (Bins "b"): Edges must be Floats or Times`},
		{"missing edge", []Mark{bins(Floats{0, nan, 2}, 1, 2)}, `mark 0 (Bins "b"): Edges[1] NaN must be finite and within ±1e300`},
		{"huge edge", []Mark{bins(Floats{0, 1e301}, 1)}, `mark 0 (Bins "b"): Edges[1] 1e+301 must be finite and within ±1e300`},
		{"too narrow", []Mark{bins(Floats{1, math.Nextafter(1, 2)}, 1)}, `mark 0 (Bins "b"): interval 0, from 1 to 1.0000000000000002, is too narrow to have a center`},
		{"year 10000", []Mark{bins(Times{t0, time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}, 1)}, `mark 0 (Bins "b"): Edges[1] 10000-01-01T00:00:00Z is outside years 1 to 9999 (UTC)`},
		{"other edges", []Mark{Bins{Name: "a", Edges: Floats{0, 1, 2}, Y: []float64{1, 2}}, bins(Floats{0, 1}, 1)}, `mark 1 (Bins "b"): Edges differ from mark 0's; Bins in one chart share their edges`},
		{"mixed kinds", []Mark{bins(Floats{0, 1}, 1), Line{X: Times{t0}, Y: []float64{1}}}, `mark 1 (Line) has Times x values but mark 0 (Bins "b") has Floats`},
		{"beside bars", []Mark{bins(nil), Bar{X: Categories{"a"}, Y: []float64{1}}}, `mark 1 (Bar) cannot share a chart with mark 0 (Bins "b"): Bins share a chart only with other Bins, lines, areas, dots and annotations`},
		{"beside a candle", []Mark{bins(Floats{0, 1}, 1), Candle{X: Floats{1}, Open: []float64{1}, High: []float64{1}, Low: []float64{1}, Close: []float64{1}}}, `cannot share a chart with`},
		{"class", []Mark{Bins{Class: "hp-x"}}, `is reserved`},
		{"slot", []Mark{Bins{Slot: 9}}, `Slot 9 is outside 1–8`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := (&Chart{Marks: tt.marks}).Render()
			if err == nil || !strings.Contains(err.Error(), tt.want) || !strings.HasPrefix(err.Error(), "hyperplot: ") {
				t.Errorf("error %v, want %q", err, tt.want)
			}
		})
	}
}

// TestBinsRender checks a histogram: one square-ended bar per interval
// from edge to edge less the gap, ided by its center, on an x domain that
// is not rounded; a missing value drawn as nothing, and zero as a bar of
// no height; and the rows, title, table and description.
func TestBinsRender(t *testing.T) {
	c := &Chart{
		ID: "h", Width: 440, X: Axis{Unit: " ms"}, Y: Axis{Hide: true},
		Marks: []Mark{Bins{Name: "Latency", Edges: Floats{0, 7, 14, 21, 28}, Y: []float64{4, nan, 0, 10}}},
	}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	rects := binRects(t, c)
	if len(rects) != 3 {
		t.Fatalf("%d bins drawn, want 3: %+v", len(rects), rects)
	}
	w := (p.r - p.l) / 4
	for i, want := range []struct {
		k     string
		n     float64
		title string
	}{{"3.5", 0, "Latency · 0–7 ms: 4"}, {"17.5", 2, "Latency · 14–21 ms: 0"}, {"24.5", 3, "Latency · 21–28 ms: 10"}} {
		r := rects[i]
		if r.id != "h-b-"+hash8("Latency")+"-"+hash8(want.k) || r.title != want.title {
			t.Errorf("bin %d: id %q title %q, want the key of %s and %q", i, r.id, r.title, want.k, want.title)
		}
		if x0, x1 := r2(p.l+want.n*w+0.5), r2(p.l+(want.n+1)*w-0.5); r.x0 != x0 || r.x1 != x1 {
			t.Errorf("bin %d spans %v–%v, want %v–%v", i, r.x0, r.x1, x0, x1)
		}
	}
	if rects[1].base != rects[1].to || rects[0].to >= rects[0].base {
		t.Errorf("a zero has no height and a count rises: %+v", rects)
	}
	s := string(mustRender(t, c))
	for _, w := range []string{
		`data-hp-x="linear 0 28"`, `data-hp-y="linear 0 10"`,
		`"mode":"x"`,
		`"rows":[{"t":"0–7 ms","k":"3.5","v":[[1,"Latency","4"]]},{"t":"7–14 ms","k":"10.5","v":[[1,"Latency","–"]]},{"t":"14–21 ms","k":"17.5","v":[[1,"Latency","0"]]},{"t":"21–28 ms","k":"24.5","v":[[1,"Latency","10"]]}]`,
		`>Histogram of Latency: 4 intervals from 0 to 28 ms. Y axis 0 to 10.</desc>`,
	} {
		if !strings.Contains(s, w) {
			t.Errorf("output lacks %s\n%s", w, s)
		}
	}
	table, _ := c.Table()
	want := [][]string{{"0–7 ms", "4"}, {"7–14 ms", missing}, {"14–21 ms", "0"}, {"21–28 ms", "10"}}
	if got := tableCells(string(table)); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("table %q, want %q", got, want)
	}
	// BarWidth and BarRadius do not apply.
	before := mustRender(t, c)
	c.BarWidth, c.BarRadius = 3, 9
	if !bytes.Equal(mustRender(t, c), before) {
		t.Error("BarWidth or BarRadius changed the bins")
	}
}

// TestBinsEmpty checks a Bins without intervals: nil or empty edges, or
// one edge, draw the empty chart, also beside a Bins or line with data.
func TestBinsEmpty(t *testing.T) {
	for _, e := range []Values{nil, Floats(nil), Floats{}, Times{}, Floats{3}, BinEdges(nil, 10), BinEdges([]float64{nan}, 10)} {
		c := &Chart{Marks: []Mark{Bins{Name: "b", Edges: e, Y: BinCounts(nil, nil)}}}
		if r := binRects(t, c); len(r) != 0 {
			t.Errorf("%#v: drew %v", e, r)
		}
		s := string(mustRender(t, c))
		if !strings.Contains(s, ">No data</text>") || !strings.Contains(s, ">Histogram of b. No data.</desc>") || !strings.Contains(s, `"rows":[]`) {
			t.Errorf("%#v: not the empty chart\n%s", e, s)
		}
		c.Marks = append(c.Marks, Bins{Name: "full", Edges: Floats{0, 1}, Y: []float64{2}}, Line{Name: "l", X: Floats{0.5}, Y: []float64{1}})
		if r := binRects(t, c); len(r) != 1 {
			t.Errorf("%#v beside data: drew %v", e, r)
		}
	}
	// Intervals whose values are all missing keep their axis and rows.
	c := &Chart{Marks: []Mark{Bins{Name: "b", Edges: Floats{0, 5, 10}, Y: []float64{nan, math.Inf(1)}}}}
	s := string(mustRender(t, c))
	for _, w := range []string{">No data</text>", `data-hp-x="linear 0 10"`, `"t":"0–5","k":"2.5","v":[[1,"b","–"]]`, `>Histogram of b. No data. X axis 0 to 10.</desc>`} {
		if !strings.Contains(s, w) {
			t.Errorf("all missing: output lacks %s\n%s", w, s)
		}
	}
}

func TestBinsOne(t *testing.T) {
	c := &Chart{ID: "o", Marks: []Mark{Bins{Name: "b", Edges: Floats{10, 20}, Y: []float64{3}}}}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	r := binRects(t, c)
	if len(r) != 1 || r[0].x0 != r2(p.l+0.5) || r[0].x1 != r2(p.r-0.5) {
		t.Errorf("one bin %+v, want it to fill %v–%v", r, p.l, p.r)
	}
	if s := string(mustRender(t, c)); !strings.Contains(s, ">Histogram of b: 1 interval from 10 to 20. Y axis 0 to 3.</desc>") {
		t.Errorf("description of one bin\n%s", s)
	}
	one := &Chart{Marks: []Mark{Bins{Name: "b", Edges: evenTimes(1, 24*time.Hour), Y: []float64{3}}}}
	if s := string(mustRender(t, one)); !strings.Contains(s, "1 interval of 1 day from Mar 3, 2026 2:00 PM to Mar 4, 2026 2:00 PM.") {
		t.Errorf("description of one time bin\n%s", s)
	}
}

// TestBinsNegative checks intervals below zero, whose headings join with
// "to", and values below zero, which hang from the baseline.
func TestBinsNegative(t *testing.T) {
	c := &Chart{ID: "n", X: Axis{Unit: " °C"}, Marks: []Mark{Bins{Name: "b", Edges: Floats{-20, -10, 0, 10}, Y: []float64{2, -3, 1}}}}
	r := binRects(t, c)
	if len(r) != 3 || r[0].title != "b · −20 to −10 °C: 2" || r[1].title != "b · −10 to 0 °C: −3" || r[2].title != "b · 0–10 °C: 1" {
		t.Errorf("titles %+v", r)
	}
	if r[1].to <= r[1].base || r[0].base != r[1].base || r[0].to >= r[0].base {
		t.Errorf("a negative value does not hang from the shared baseline: %+v", r)
	}
	if want := "n-b-" + hash8("b") + "-" + hash8("-15"); r[0].id != want {
		t.Errorf("id %q, want %q", r[0].id, want)
	}
	if s := string(mustRender(t, c)); !strings.Contains(s, "3 intervals from −20 to 10 °C. Y axis −3 to 2.") && !strings.Contains(s, "3 intervals from −20 to 10 °C. Y axis −4 to 2.") {
		t.Errorf("description\n%s", s)
	}
}

// TestBinsGrouped checks several Bins: side by side they split each
// interval evenly, 1 px apart, and the intervals are further apart; stacked, segments rise and fall from the ones
// before with a gap; and in narrow intervals no gap is left.
func TestBinsGrouped(t *testing.T) {
	e := Floats{0, 1, 2}
	c := &Chart{ID: "g", Marks: []Mark{
		Bins{Name: "a", Edges: e, Y: []float64{1, 2}},
		Bins{Name: "b", Edges: slices.Clone(e), Y: []float64{3, -4}},
		Bins{Name: "c", Edges: e, Y: []float64{nan, -1}},
	}}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	r := binRects(t, c) // a0 a1 b0 b1 c1
	w := (p.r-p.l)/2 - maxBinGroupGap - 2*binGap
	if len(r) != 5 || math.Abs(r[2].x0-r[0].x1-binGap) > 0.02 || r[0].x0 != r2(p.l+maxBinGroupGap/2) ||
		r[4].x1 != r2(p.r-maxBinGroupGap/2) || math.Abs(r[4].x1-r[4].x0-w/3) > 0.02 {
		t.Errorf("side by side: %+v, plot %v–%v", r, p.l, p.r)
	}
	c.Stack = true
	r = binRects(t, c)
	if p, err = newPlan(c); err != nil {
		t.Fatal(err)
	}
	if r[0].x0 != r[2].x0 || r[0].x1 != r[2].x1 || r[2].base != r2(r[0].to-barGap) {
		t.Errorf("stacked: b0 %+v does not stand on a0 %+v", r[2], r[0])
	}
	if r[4].base != r2(r[3].to+barGap) || r[4].to != r2(p.yPixel(-5)) {
		t.Errorf("stacked: c1 %+v does not hang from b1 %+v", r[4], r[3])
	}
	if s := string(mustRender(t, c)); !strings.Contains(s, ">Stacked histogram with 3 series: a, b, c. 2 intervals from 0 to 2. Y axis ") {
		t.Errorf("description\n%s", s)
	}
}

// TestBinsMany draws thousands of intervals: no gap, bars that meet, and
// unique ids (binRects runs the spec checks).
func TestBinsMany(t *testing.T) {
	const n = 3000
	e, y := make(Floats, n+1), make([]float64, n)
	for i := range e {
		e[i] = float64(i) * 0.1 // 0.30000000000000004 and the like are even enough
	}
	for i := range y {
		y[i] = float64(i % 7)
	}
	r := binRects(t, &Chart{Marks: []Mark{Bins{Edges: e, Y: y}}})
	if len(r) != n {
		t.Fatalf("%d bins", len(r))
	}
	for i := 1; i < n; i++ {
		if r[i].x0 != r[i-1].x1 {
			t.Fatalf("bin %d starts at %v, the one before ends at %v", i, r[i].x0, r[i-1].x1)
		}
	}
	// Tenths near 1.7e9: the edges' own rounding is over 1e-9 of 0.1.
	far := Floats{1.7e9, 1.7e9 + 0.1, 1.7e9 + 0.2, 1.7e9 + 0.3}
	if r := binRects(t, &Chart{Marks: []Mark{Bins{Edges: far, Y: []float64{1, 2, 3}}}}); len(r) != 3 {
		t.Errorf("far edges drew %+v", r)
	}
}

// TestBinsBesideMarks checks bins with a Line and a RuleX: a line's point
// at an interval's center shares its row, headed by the interval whichever
// mark comes first, one elsewhere has its own; the domain covers every
// mark; and the line may join on time.
func TestBinsBesideMarks(t *testing.T) {
	bins := Bins{Name: "n", Edges: Floats{0, 10, 20, 30}, Y: []float64{1, 5, 2}}
	line := Line{Name: "fit", X: Floats{5, 15, 25, 30}, Y: []float64{2, 4, 3, 1}}
	rule := RuleX{X: Floats{12}, Labels: []string{"p50"}}
	for _, marks := range [][]Mark{{bins, line, rule}, {line, rule, bins}} {
		c := &Chart{ID: "m", Marks: marks}
		r := binRects(t, c)
		if len(r) != 3 {
			t.Fatalf("%d bins", len(r))
		}
		s := string(mustRender(t, c))
		for _, w := range []string{
			`{"t":"0–10","k":"5",`, `{"t":"10–20","k":"15",`, `{"t":"20–30","k":"25",`, `{"t":"30","k":"30",`,
			`class="hp-rule hp-rule-x hp-xa"`, `>p50</text>`, `Marked: p50 at 12.`, `3 intervals from 0 to 30. Y axis 0 to 5.`,
		} {
			if !strings.Contains(s, w) {
				t.Errorf("output lacks %s\n%s", w, s)
			}
		}
		if n := strings.Count(s, `"k":`); n != 4 {
			t.Errorf("%d rows, want 4", n)
		}
	}
	// A line past the last edge widens the domain; the description then
	// gives the axis as well as the intervals.
	wide := &Chart{Marks: []Mark{bins, Line{Name: "l", X: Floats{33}, Y: []float64{1}}}}
	if s := string(mustRender(t, wide)); !strings.Contains(s, `data-hp-x="linear 0 33"`) || !strings.Contains(s, "Histogram and line chart with 2 series: n, l. 3 intervals from 0 to 30. X axis 0 to 33. Y axis 0 to 5.") {
		t.Errorf("wide domain\n%s", s)
	}
	labeled := &Chart{X: Axis{Label: "Latency"}, Marks: []Mark{bins}}
	if s := string(mustRender(t, labeled)); !strings.Contains(s, "3 intervals from 0 to 30. X axis Latency, 0 to 30. Y axis 0 to 5.") {
		t.Errorf("labeled axis\n%s", s)
	}
}

// TestBinsBesideSymbols checks dots drawn as symbols over a histogram: each
// shares the row of the interval it stands on, a symbol at another x has a
// row that reads the interval there, and the legend tells a swatch from a
// symbol.
func TestBinsBesideSymbols(t *testing.T) {
	c := &Chart{ID: "m", Marks: []Mark{
		Bins{Name: "n", Edges: Floats{0, 10, 20, 30}, Y: []float64{1, 5, 2}},
		Dot{Name: "goal", X: Floats{5, 12, 25}, Y: []float64{2, 4, 3}, Symbol: "x", Symbols: []string{"", "diamond", "circle"}, Keys: []string{"a", "b", "c"}},
	}}
	if n := len(binRects(t, c)); n != 3 { // the spec checks too
		t.Fatalf("%d bins, want 3", n)
	}
	out := mustRender(t, c)
	if got, want := symbolTags(out), []string{"x", "diamond", "circle"}; !slices.Equal(got, want) {
		t.Errorf("dots %q, want %q", got, want)
	}
	for _, w := range []string{
		`{"t":"0–10","k":"5","v":[[1,"n","1"],[2,"goal","2","a"]]}`,
		`{"t":"12","k":"12","v":[[1,"n","5"],[2,"goal","4","b"]]}`,
		`{"t":"20–30","k":"25","v":[[1,"n","2"],[2,"goal","3","c"]]}`,
		`data-hp-series="goal" data-hp-symbol="x"`,
		`<rect class="hp-key hp-s1"`, `<path class="hp-key hp-s2"`,
	} {
		if !bytes.Contains(out, []byte(w)) {
			t.Errorf("output lacks %s\n%s", w, out)
		}
	}
}

// TestBinsOffCenter checks the rows of a line's points away from the
// intervals' centers: the Bins read the interval that holds the x, on an
// edge the one it starts, as BinCounts counts, in the tooltip and the
// table; "–" is left for a missing value and for an x outside every
// interval.
func TestBinsOffCenter(t *testing.T) {
	// readings returns the first two values of each row, as "heading: a, b".
	readings := func(c *Chart) []string {
		t.Helper()
		binRects(t, c) // the spec checks: the table matches the rows
		p, err := newPlan(c)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range p.tipsX().rows {
			out = append(out, r.t+": "+r.v[0].value+", "+r.v[1].value)
		}
		return out
	}
	y := func(n int) []float64 { return make([]float64, n) }
	linear := &Chart{Marks: []Mark{
		Bins{Name: "n", Edges: Floats{0, 10, 20, 30}, Y: []float64{1, nan, 3}},
		Line{Name: "l", X: Floats{-2, 0, 9, 10, 20, 30, 31}, Y: y(7)},
	}}
	if got, want := readings(linear), []string{
		"−2: –, 0", "0: 1, 0", "0–10: 1, –", "9: 1, 0", "10: –, 0", "10–20: –, –", "20: 3, 0", "20–30: 3, –", "30: 3, 0", "31: –, 0",
	}; !slices.Equal(got, want) {
		t.Errorf("linear rows\n%q, want\n%q", got, want)
	}
	timed := &Chart{X: Axis{TimeValueFormat: func(t time.Time) string { return t.Format("4:05.0") }}, Marks: []Mark{
		Bins{Name: "n", Edges: evenTimes(2, time.Minute), Y: []float64{1, 2}},
		Line{Name: "l", X: Times{t0.Add(-1), t0, t0.Add(time.Minute - 1), t0.Add(time.Minute), t0.Add(2 * time.Minute), t0.Add(2*time.Minute + 1)}, Y: y(6)},
	}}
	if got, want := readings(timed), []string{
		"59:59.9: –, 0", "0:00.0: 1, 0", "0:00.0–1:00.0: 1, –", "0:59.9: 1, 0", "1:00.0: 2, 0", "1:00.0–2:00.0: 2, –", "2:00.0: 2, 0", "2:00.0: –, 0",
	}; !slices.Equal(got, want) {
		t.Errorf("time rows\n%q, want\n%q", got, want)
	}
}

// TestBinsClip checks the clip's overhang: 1 px beside Bins, so that the
// overscan bucket of a sliding window does not show past the axis, unless
// plain dots, which reach further, share the chart.
func TestBinsClip(t *testing.T) {
	bins := Bins{Edges: Floats{0, 10, 20}, Y: []float64{1, 2}}
	at := Floats{5, 15}
	for _, tt := range []struct {
		name  string
		marks []Mark
		want  float64
	}{
		{"alone", []Mark{bins}, 1},
		{"no data yet", []Mark{Bins{}}, 1},
		{"line and rule", []Mark{bins, Line{X: at, Y: []float64{1, 2}}, RuleX{X: Floats{20}}}, 1},
		{"dots", []Mark{bins, Dot{X: at, Y: []float64{1, 2}}}, clipPad},
		{"square dots", []Mark{bins, Dot{X: at, Y: []float64{1, 2}, Symbol: "square"}}, 4*1.253314 + ringReach},
		{"one triangle", []Mark{bins, Dot{X: at, Y: []float64{1, 2}, Symbols: []string{"", "triangle"}}}, 4*1.55512 + ringReach},
		{"bubbles", []Mark{bins, Dot{X: at, Y: []float64{1, 2}, Size: []float64{1, 2}}}, 1},
		{"line with points", []Mark{bins, Line{X: at, Y: []float64{1, 2}, Points: true, PointRadius: 9}}, 11},
		{"no bins", []Mark{Line{X: at, Y: []float64{1, 2}}}, clipPad},
	} {
		p, err := newPlan(&Chart{Marks: tt.marks})
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(p.clip-tt.want) > 1e-9 {
			t.Errorf("%s: overhang %v, want %v", tt.name, p.clip, tt.want)
		}
	}
}

// TestBinsWindow checks a fixed time window: the bucket leaving it is
// drawn, and has a row only while its center is inside.
func TestBinsWindow(t *testing.T) {
	c := &Chart{ID: "w", Marks: []Mark{Bins{Name: "b", Edges: evenTimes(4, 5*time.Minute), Y: []float64{1, 2, 3, 4}}}}
	for _, tt := range []struct {
		from  time.Duration
		first string // the first row's heading
		rows  int
	}{
		{0, "Mar 3, 2026 2:00–2:05 PM", 4},
		{time.Minute, "Mar 3, 2026 2:00–2:05 PM", 3}, // the last bucket is not half in yet
		{3 * time.Minute, "Mar 3, 2026 2:05–2:10 PM", 3},
		{5 * time.Minute, "Mar 3, 2026 2:05–2:10 PM", 3}, // the overscan bucket
	} {
		c.X.TimeDomain = [2]time.Time{t0.Add(tt.from), t0.Add(tt.from + 15*time.Minute)}
		if tt.from == 0 {
			c.X.TimeDomain[1] = t0.Add(20 * time.Minute)
		}
		if r := binRects(t, c); len(r) != 4 {
			t.Errorf("from %v: %d bins drawn, want 4", tt.from, len(r))
		}
		s := string(mustRender(t, c))
		if n := strings.Count(s, `"k":`); n != tt.rows || !strings.Contains(s, `"rows":[{"t":"`+tt.first+`"`) {
			t.Errorf("from %v: %d rows, want %d from %q\n%s", tt.from, n, tt.rows, tt.first, s)
		}
	}
	// No interval's center in the window: bars without rows.
	c.X.TimeDomain = [2]time.Time{t0.Add(time.Second), t0.Add(2 * time.Second)}
	if s := string(mustRender(t, c)); !strings.Contains(s, `"rows":[]`) || !strings.Contains(s, "Histogram of b. X axis time from ") {
		t.Errorf("inside one bucket\n%s", s)
	}
}

// TestBinsDST checks time bins across clock changes: buckets are exact
// instants, so an hour skipped or repeated changes headings, never widths
// or keys, and every heading stays distinct.
func TestBinsDST(t *testing.T) {
	ny := mustZone("America/New_York")
	hours := func(from time.Time, n int, step time.Duration) *Chart {
		e, y := make(Times, n+1), make([]float64, n)
		for i := range e {
			e[i] = from.Add(time.Duration(i) * step)
		}
		for i := range y {
			y[i] = 1
		}
		return &Chart{ID: "d", Location: ny, Marks: []Mark{Bins{Name: "b", Edges: e, Y: y}}}
	}
	for _, tt := range []struct {
		name string
		c    *Chart
		want []string
	}{
		{"fall back by half hours", hours(time.Date(2026, 11, 1, 0, 30, 0, 0, ny), 5, 30*time.Minute), []string{
			"Nov 1, 2026 12:30 AM – 1:00 AM EDT", "Nov 1, 2026 1:00–1:30 AM EDT", "Nov 1, 2026 1:30 AM EDT – 1:00 AM EST",
			"Nov 1, 2026 1:00–1:30 AM EST", "Nov 1, 2026 1:30 AM EST – 2:00 AM",
		}},
		{"spring forward by hours", hours(time.Date(2026, 3, 8, 0, 0, 0, 0, ny), 3, time.Hour), []string{
			"Mar 8, 2026 12:00–1:00 AM", "Mar 8, 2026 1:00–3:00 AM", "Mar 8, 2026 3:00–4:00 AM",
		}},
		{"24 hours across the change", hours(time.Date(2026, 3, 7, 0, 0, 0, 0, ny), 3, 24*time.Hour), []string{
			"Mar 7, 2026 12:00 AM – Mar 8, 2026 12:00 AM", "Mar 8, 2026 12:00 AM – Mar 9, 2026 1:00 AM", "Mar 9, 2026 1:00 AM – Mar 10, 2026 1:00 AM",
		}},
		{"days without a change", hours(time.Date(2026, 5, 1, 0, 0, 0, 0, ny), 2, 24*time.Hour), []string{"May 1, 2026", "May 2, 2026"}},
		{"weeks", hours(time.Date(2026, 5, 1, 0, 0, 0, 0, ny), 2, 7*24*time.Hour), []string{"May 1, 2026 – May 7, 2026", "May 8, 2026 – May 14, 2026"}},
	} {
		p, err := newPlan(tt.c)
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		if !slices.Equal(p.binHeads, tt.want) {
			t.Errorf("%s: headings\n%q, want\n%q", tt.name, p.binHeads, tt.want)
		}
		r := binRects(t, tt.c)
		for i := range r {
			if math.Abs((r[i].x1-r[i].x0)-(r[0].x1-r[0].x0)) > 0.02 {
				t.Errorf("%s: bin %d is %v wide, bin 0 %v", tt.name, i, r[i].x1-r[i].x0, r[0].x1-r[0].x0)
			}
		}
	}
	// The keys are the centers in UTC, whatever the zone.
	s := string(mustRender(t, hours(time.Date(2026, 11, 1, 1, 0, 0, 0, ny), 2, time.Hour)))
	for _, w := range []string{`"k":"2026-11-01T05:30:00Z"`, `"k":"2026-11-01T06:30:00Z"`, "2 intervals of 1 hour from Nov 1, 2026 1:00 AM EDT to Nov 1, 2026 2:00 AM."} {
		if !strings.Contains(s, w) {
			t.Errorf("output lacks %s\n%s", w, s)
		}
	}
}

// TestBinsTimeFormat checks a caller's formats, which are joined whole.
func TestBinsTimeFormat(t *testing.T) {
	c := &Chart{Marks: []Mark{Bins{Name: "b", Edges: evenTimes(2, time.Hour), Y: []float64{1, 2}}}}
	for _, tt := range []struct{ layout, want string }{
		{"15:04", "14:00–15:00"},
		{"Jan 2 15:04", "Mar 3 14:00 – Mar 3 15:00"},
		{"2006", "2026"},
	} {
		c.X.TimeValueFormat = func(t time.Time) string { return t.Format(tt.layout) }
		if s := string(mustRender(t, c)); !strings.Contains(s, `"rows":[{"t":"`+tt.want+`"`) {
			t.Errorf("layout %q: first heading is not %q\n%s", tt.layout, tt.want, s)
		}
	}
	f := &Chart{X: Axis{Format: func(v float64) string { return "$" + strconv.Itoa(int(v)) }}, Marks: []Mark{Bins{Name: "b", Edges: Floats{0, 5}, Y: []float64{1}}}}
	if s := string(mustRender(t, f)); !strings.Contains(s, `"t":"$0–$5"`) || !strings.Contains(s, "from $0 to $5.") {
		t.Errorf("X.Format\n%s", s)
	}
}

func TestGapWords(t *testing.T) {
	for _, tt := range []struct {
		d    time.Duration
		want string
	}{
		{5 * time.Minute, "5 minutes"},
		{time.Hour, "1 hour"},
		{90 * time.Second, "90 seconds"},
		{48 * time.Hour, "2 days"},
		{250 * time.Millisecond, "250 milliseconds"},
		{1500 * time.Millisecond, "1,500 milliseconds"},
		{time.Microsecond, "1 microsecond"},
		{1001, "1,001 nanoseconds"},
	} {
		if got := gapBetween(t0, t0.Add(tt.d)).words(); got != tt.want {
			t.Errorf("%v: %q, want %q", tt.d, got, tt.want)
		}
	}
	if got := (xGap{sec: 1 << 40}).String(); got != "1099511627776s" {
		t.Errorf("a long gap reads %q", got)
	}
}

// TestSpecCheckBins checks that the spec checks report broken bins.
func TestSpecCheckBins(t *testing.T) {
	c := &Chart{ID: "h", Marks: []Mark{Bins{Name: "b", Edges: Floats{0, 10, 20}, Y: []float64{1, 2}}}}
	good := mustRender(t, c)
	table, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	if v := checkSpec(good, []byte(table)); len(v) > 0 {
		t.Fatalf("valid chart reported: %v", v)
	}
	key := "h-b-" + hash8("b") + "-" + hash8("5")
	d := regexp.MustCompile(`(id="`+key+`" class="hp-bar hp-bin" d=")M[\d.]+,`).ReplaceAll(good, []byte("${1}M60,"))
	for _, m := range []struct {
		name string
		svg  []byte
		want string
	}{
		{"id", bytes.Replace(good, []byte(`id="h-b-`), []byte(`id="h-x-`), 1), "§4.1: bar id"},
		{"start key", bytes.Replace(good, []byte(`"k":"5"`), []byte(`"k":"0"`), 1), "§4.2"},
		{"class", bytes.Replace(good, []byte(`class="hp-bar hp-bin"`), []byte(`class="hp-bin"`), 1), "hp-bar"},
		{"off center", d, "center"},
		{"log axis", bytes.Replace(good, []byte(`data-hp-x="linear 0 20"`), []byte(`data-hp-x="log 1 20"`), 1), `§4.2: bins in mode "x" on a "log" x axis`},
	} {
		if bytes.Equal(m.svg, good) {
			t.Fatalf("%s: nothing replaced", m.name)
		}
		if v := strings.Join(checkSpec(m.svg, []byte(table)), "\n"); !strings.Contains(v, m.want) {
			t.Errorf("%s: reported %q, want %q", m.name, v, m.want)
		}
	}
}

func TestBinEdges(t *testing.T) {
	tests := []struct {
		name   string
		values []float64
		n      int
		want   Floats
	}{
		{"none", nil, 10, nil},
		{"all missing", []float64{nan, math.Inf(1), 1e301}, 10, nil},
		{"round", []float64{3, 97, nan, 50}, 10, Floats{0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100}},
		{"on the edges", []float64{0, 100}, 5, Floats{0, 20, 40, 60, 80, 100}},
		{"negative", []float64{-25, 12}, 4, Floats{-30, -20, -10, 0, 10, 20}},
		{"tenths", []float64{0.1, 0.7}, 6, Floats{0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7}},
		{"one bin", []float64{1, 9}, 1, Floats{0, 10}},
		{"n below 1", []float64{1, 9}, -4, Floats{0, 10}},
		{"same value", []float64{42, 42}, 10, Floats{40, 50}},
		{"same value on an edge", []float64{100}, 10, Floats{100, 200}},
		{"same negative", []float64{-5}, 10, Floats{-5, -4}},
		{"same power of ten", []float64{1000}, 10, Floats{1000, 2000}},
		{"same large power of ten", []float64{1e15}, 10, Floats{1e15, 2e15}},
		{"same small power of ten", []float64{0.001}, 10, Floats{0.001, 0.002}},
		{"same negative power of ten", []float64{-1000}, 10, Floats{-1000, 0}},
		{"zeros", []float64{0, math.Copysign(0, -1)}, 10, Floats{0, 1}},
	}
	for _, tt := range tests {
		in := slices.Clone(tt.values)
		if got := BinEdges(tt.values, tt.n); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
		if !slices.EqualFunc(in, tt.values, same) {
			t.Errorf("%s: the values changed", tt.name)
		}
	}
	// Whatever the range, the edges make a valid Bins that counts every
	// value, with about n intervals where the numbers allow it.
	for _, r := range [][2]float64{{0, 1}, {-1, 1e-9}, {1.7e9, 1.7e9 + 1}, {1e15, 1e15 + 3}, {1, math.Nextafter(1, 2)}, {-1e300, 1e300}, {1e300, 1e300}, {5e-324, 1e-323}, {-3e-310, 7e-308}, {1e-300, 1e300}, {-0.7, -0.1}} {
		for _, n := range []int{1, 2, 7, 10, 30, 1000, 1 << 40} {
			vals := []float64{r[0], r[1], r[0]/2 + r[1]/2}
			e := BinEdges(vals, n)
			y := BinCounts(vals, e)
			sum := 0.0
			for _, v := range y {
				sum += v
			}
			if sum != 3 {
				t.Errorf("%v in %d: counted %v of 3 in %d intervals from %v to %v", r, n, sum, len(y), e[0], e[len(e)-1])
			}
			if _, err := (&Chart{Marks: []Mark{Bins{Edges: e[:min(len(e), 50)], Y: make([]float64, min(len(e), 50)-1)}}}).Render(); err != nil {
				t.Errorf("%v in %d: %v", r, n, err)
			}
			if r[1]-r[0] == 1 && n <= 1000 && (len(y) < (n+1)/2 || len(y) > 2*n+2) {
				t.Errorf("%v in %d: %d intervals", r, n, len(y))
			}
		}
	}
}

// TestBinCounts checks the interval of values on edges: half open, the
// last closed.
func TestBinCounts(t *testing.T) {
	e := Floats{0, 10, 20, 30}
	tests := []struct {
		name   string
		values []float64
		edges  Floats
		want   []float64
	}{
		{"on edges", []float64{0, 10, 20, 30}, e, []float64{1, 1, 2}},
		{"just below edges", []float64{math.Nextafter(10, 0), math.Nextafter(30, 0)}, e, []float64{1, 0, 1}},
		{"outside and missing", []float64{-1, 31, nan, math.Inf(1), math.Inf(-1), 5}, e, []float64{1, 0, 0}},
		{"no values", nil, e, []float64{0, 0, 0}},
		{"no edges", []float64{1}, nil, nil},
		{"one edge", []float64{1}, Floats{1}, nil},
		{"negative zero", []float64{math.Copysign(0, -1)}, e, []float64{1, 0, 0}},
		{"negative", []float64{-20, -10, -5}, Floats{-20, -10, 0}, []float64{1, 2}},
		// 0.1+0.2 is above 0.3, and counts where the edge drawn says.
		{"tenths", []float64{0.1 + 0.2, 0.3}, Floats{0.1, 0.2, 0.3, 0.4}, []float64{0, 0, 2}},
	}
	for _, tt := range tests {
		if got := BinCounts(tt.values, tt.edges); !slices.Equal(got, tt.want) || (got == nil) != (tt.want == nil) {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
	// Edges out of order count something, and never panic.
	for _, bad := range []Floats{{3, 2, 1}, {nan, nan}, {1, nan, 3}, {math.Inf(-1), math.Inf(1)}} {
		BinCounts([]float64{0, 1, 2, 3, 4}, bad)
	}
}
