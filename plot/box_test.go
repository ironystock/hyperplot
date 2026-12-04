package plot

import (
	"bytes"
	"errors"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestBoxSummary checks R-7 quartiles and Tukey's fences against values
// worked out by hand (and by numpy.percentile, whose default is R-7).
// For n sorted values the quantile p lies at index h = (n−1)·p.
func TestBoxSummary(t *testing.T) {
	inf := math.Inf(1)
	tests := []struct {
		name                   string
		in                     []float64
		minMax                 bool
		low, q1, med, q3, high float64
		out                    []float64
		n                      int
	}{
		// n = 10: h = 2.25, 4.5, 6.75, so Q1 = 3 + 0.25, the median 5.5
		// and Q3 = 7 + 0.75; IQR 4.5, fences −3.5 and 14.5: 40 is beyond.
		{"fixture", []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 40}, false, 1, 3.25, 5.5, 7.75, 9, []float64{40}, 10},
		{"fixture, min-max", []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 40}, true, 1, 3.25, 5.5, 7.75, 40, nil, 10},
		// Unsorted, with missing values (NaN, ±Inf, beyond ±1e300), which
		// are ignored.
		{"unsorted and missing", []float64{40, nan, 9, 1, 8, 2, 7, inf, 3, 6, -inf, 4, 5, 2e300}, false, 1, 3.25, 5.5, 7.75, 9, []float64{40}, 10},
		// n = 9: h = 2, 4, 6 fall on samples.
		{"odd count", []float64{9, 8, 7, 6, 5, 4, 3, 2, 1}, false, 1, 3, 5, 7, 9, nil, 9},
		// n = 10: Q1 = 2 + 0.25, the median 4.5, Q3 = 6 + 0.75; IQR 4.5,
		// fences −4.5 and 13.5: an outlier on each side.
		{"outliers both sides", []float64{-50, 1, 2, 3, 4, 5, 6, 7, 8, 100}, false, 1, 2.25, 4.5, 6.75, 8, []float64{-50, 100}, 10},
		// n = 5: quartiles 2, 3, 4; IQR 2, fences −1 and 7. A sample on a
		// fence is inside it; past it, an outlier.
		{"on the fence", []float64{1, 2, 3, 4, 7}, false, 1, 2, 3, 4, 7, nil, 5},
		{"past the fence", []float64{1, 2, 3, 4, 7.5}, false, 1, 2, 3, 4, 4, []float64{7.5}, 5},
		// n = 4: Q1 = 0 + 0.75·100 = 75, the median and Q3 100; IQR 25,
		// fences 37.5 and 137.5. No sample lies between the lower fence and
		// Q1, so the whisker ends at Q1 rather than inside the box.
		{"whisker never inside the box", []float64{0, 100, 100, 100}, false, 75, 75, 100, 100, 100, []float64{0}, 4},
		// n = 2: h = 0.25, 0.5, 0.75; IQR 5, fences −5.5 and 14.5.
		{"two samples", []float64{12, 2}, false, 2, 4.5, 7, 9.5, 12, nil, 2},
		{"one sample", []float64{7}, false, 7, 7, 7, 7, 7, nil, 1},
		{"all equal", []float64{5, 5, 5, 5}, false, 5, 5, 5, 5, 5, nil, 4},
		{"negative", []float64{-4, -3, -2, -1}, false, -4, -3.25, -2.5, -1.75, -1, nil, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := slices.Clone(tt.in)
			b, _ := summarize(in, tt.minMax, nil)
			if !b.ok {
				t.Fatal("not drawn")
			}
			got := []float64{b.low, b.q1, b.med, b.q3, b.high}
			want := []float64{tt.low, tt.q1, tt.med, tt.q3, tt.high}
			if !slices.Equal(got, want) {
				t.Errorf("low, Q1, median, Q3, high = %v, want %v", got, want)
			}
			if !slices.Equal(b.out, tt.out) {
				t.Errorf("outliers %v, want %v", b.out, tt.out)
			}
			if b.n != tt.n {
				t.Errorf("n = %d, want %d", b.n, tt.n)
			}
			for i := range in {
				if !same(in[i], tt.in[i]) {
					t.Fatalf("samples modified: %v", in)
				}
			}
		})
	}
	for _, in := range [][]float64{nil, {}, {nan, math.Inf(-1), 1e301}} {
		if b, _ := summarize(in, false, nil); b.ok {
			t.Errorf("%v: drawn, want missing", in)
		}
	}
}

// TestQuantile7 checks R-7 at the ends and between samples.
func TestQuantile7(t *testing.T) {
	s := []float64{10, 20, 30, 40, 50}
	for _, tt := range []struct{ p, want float64 }{
		{0, 10}, {0.1, 14}, {0.25, 20}, {0.5, 30}, {0.6, 34}, {0.75, 40}, {1, 50},
	} {
		if got := quantile7(s, tt.p); math.Abs(got-tt.want) > 1e-12 {
			t.Errorf("quantile7(%v) = %v, want %v", tt.p, got, tt.want)
		}
	}
	if got := quantile7([]float64{3}, 0.75); got != 3 {
		t.Errorf("one sample: %v", got)
	}
}

// TestBoxStatsSummary checks which precomputed summaries are drawn: all
// five fields valid and in order. One out of order is counted; one with a
// missing field is no data.
func TestBoxStatsSummary(t *testing.T) {
	for _, tt := range []struct {
		st           BoxStats
		ok, disorder bool
	}{
		{BoxStats{2, 4, 5, 7, 9}, true, false},
		{BoxStats{5, 5, 5, 5, 5}, true, false},
		{BoxStats{2, 4, 3, 7, 9}, false, true},
		{BoxStats{9, 7, 5, 4, 2}, false, true},
		{BoxStats{2, 4, nan, 7, 9}, false, false},
		{BoxStats{2, 4, 5, 7, 2e300}, false, false},
		{BoxStats{nan, nan, nan, nan, nan}, false, false},
	} {
		b, bad := statsSummary(tt.st)
		if b.ok != tt.ok || bad != tt.disorder {
			t.Errorf("%v: ok %v disorder %v, want %v %v", tt.st, b.ok, bad, tt.ok, tt.disorder)
		}
	}
}

// TestBoxErrors lists every error a Box can cause. Each one starts with
// "hyperplot: " and names the mark by index, kind and name (markDesc).
func TestBoxErrors(t *testing.T) {
	cats := Categories{"eu", "us"}
	smp := [][]float64{{1, 2}, {3}}
	bx := Box{Name: "b", X: cats, Samples: smp}
	tests := []struct {
		name  string
		marks []Mark
		want  string
	}{
		{"neither", []Mark{Box{Name: "b", X: cats}}, `mark 0 (Box "b"): set one of Samples and Stats`},
		{"both", []Mark{Box{Name: "b", X: cats, Samples: smp, Stats: []BoxStats{{}, {}}}}, `mark 0 (Box "b"): set one of Samples and Stats`},
		{"samples length", []Mark{Box{Name: "b", X: cats, Samples: smp[:1]}}, `mark 0 (Box "b"): Samples has 1 values but X has 2`},
		{"stats length", []Mark{Box{Name: "b", X: cats, Stats: []BoxStats{{}, {}, {}}}}, `mark 0 (Box "b"): Stats has 3 values but X has 2`},
		{"nil X with samples", []Mark{Box{Samples: smp}}, `mark 0 (Box): Samples has 2 values but X has 0`},
		{"duplicate category", []Mark{Box{Name: "b", X: Categories{"eu", "eu"}, Samples: smp}}, `mark 0 (Box "b"): category "eu" appears more than once`},
		{"slot", []Mark{Box{Name: "b", X: cats, Samples: smp, Slot: 9}}, `mark 0 (Box "b"): Slot 9 is outside 1–8`},
		{"line after", []Mark{bx, Line{Name: "p50", X: cats, Y: []float64{1, 2}}}, `mark 1 (Line "p50") cannot share a chart with mark 0 (Box "b"): a Box shares a chart only with other Box marks and annotations`},
		{"bar before", []Mark{Bar{Name: "r", X: cats, Y: []float64{1, 2}}, &bx}, `mark 1 (Box "b") cannot share a chart with mark 0 (Bar "r"): a Box shares`},
		{"dot between boxes", []Mark{bx, Dot{Name: "d", X: cats, Y: []float64{1, 2}}, Box{Name: "c", X: cats, Samples: smp}}, `mark 1 (Dot "d") cannot share a chart with mark 0 (Box "b")`},
		{"waterfall", []Mark{Waterfall{Name: "w", X: cats, Y: []float64{1, 2}}, bx}, `mark 1 (Box "b") cannot share a chart with mark 0 (Waterfall "w"): a Waterfall shares a chart only with annotations`},
		{"dot on another axis", []Mark{Dot{Name: "d", X: Floats{1}, Y: []float64{1}}, bx}, `mark 1 (Box "b") has Categories x values but mark 0 (Dot "d") has Floats`},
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
	// Annotations and other boxes (over any categories) may join a box,
	// and an empty Box needs neither Samples nor Stats.
	for _, marks := range [][]Mark{
		{RuleY{Y: 1}, bx, Box{Name: "c", X: Categories{"ap"}, Stats: []BoxStats{{1, 2, 3, 4, 5}}}},
		{Box{}},
		{Box{Name: "e", X: Categories{}, Samples: [][]float64{}}},
	} {
		if _, err := (&Chart{Marks: marks}).Render(); err != nil {
			t.Errorf("%v: %v", marks, err)
		}
	}
	nine := make([]Mark, 9)
	for i := range nine {
		nine[i] = Box{Name: strconv.Itoa(i), X: cats, Samples: smp}
	}
	if _, err := (&Chart{Marks: nine}).Render(); !errors.Is(err, ErrTooManySeries) {
		t.Errorf("nine boxes: %v, want ErrTooManySeries", err)
	}
}

// TestBoxParts checks a box's value in parts (docs/design/new-marks.md
// §4.2): the five numbers with the unit, the outliers as a count and up
// to ten values, n as a plain count; the five numbers alone from Stats;
// no outliers part under MinMax; "–" for a box that is not drawn.
func TestBoxParts(t *testing.T) {
	// n = 7: Q1 = 10 + 0.5·10, the median 30, Q3 = 40 + 0.5·10; IQR 30,
	// fences −30 and 90.
	two := []float64{10, 20, 30, 40, 50, -100, 300}
	c := &Chart{Y: Axis{Unit: " ms"}, Marks: []Mark{
		Box{Name: "t", X: Categories{"a", "b", "c", "d"}, Samples: [][]float64{{1, 2, 3, 4, 5, 6, 7, 8, 9, 40}, {2, 3, 4}, {nan}, two}},
		Box{Name: "m", X: Categories{"a", "b", "c", "d"}, Samples: [][]float64{{1, 2, 3, 4, 5, 6, 7, 8, 9, 40}, {2, 3, 4}, nil, {1}}, MinMax: true},
		Box{Name: "s", X: Categories{"a", "b", "c", "d"}, Stats: []BoxStats{{2, 4, 5, 7, 9}, {1, 1, 1, 1, 1}, {3, 2, 1, 0, -1}, {nan, 1, 2, 3, 4}}},
	}}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{
			"Low 1 ms; Q1 3.25 ms; Median 5.5 ms; Q3 7.75 ms; High 9 ms; Outliers 1 (40 ms); n 10",
			"Low 2 ms; Q1 2.5 ms; Median 3 ms; Q3 3.5 ms; High 4 ms; Outliers 0; n 3",
			"–",
			"Low 10 ms; Q1 15 ms; Median 30 ms; Q3 45 ms; High 50 ms; Outliers 2 (−100 ms, 300 ms); n 7",
		},
		{
			"Low 1 ms; Q1 3.25 ms; Median 5.5 ms; Q3 7.75 ms; High 40 ms; n 10",
			"Low 2 ms; Q1 2.5 ms; Median 3 ms; Q3 3.5 ms; High 4 ms; n 3",
			"–",
			"Low 1 ms; Q1 1 ms; Median 1 ms; Q3 1 ms; High 1 ms; n 1",
		},
		{"Low 2 ms; Q1 4 ms; Median 5 ms; Q3 7 ms; High 9 ms", "Low 1 ms; Q1 1 ms; Median 1 ms; Q3 1 ms; High 1 ms", "–", "–"},
	}
	for si, s := range p.series {
		for i := range want[si] {
			if got := p.pointValue(s, i); got != want[si][i] {
				t.Errorf("%s %d: %q, want %q", s.name, i, got, want[si][i])
			}
		}
	}
	if p.series[2].disorder != 1 {
		t.Errorf("disorder %d, want 1 (a missing field is no data, not disorder)", p.series[2].disorder)
	}
	// More than ten outliers: the first ten, then "…". With 40 samples of
	// 50, the quartiles are all 50, and so are both fences.
	out := make([]float64, 0, 52)
	for i := range 52 {
		if i < 12 {
			out = append(out, float64(1000+i))
		} else {
			out = append(out, 50)
		}
	}
	p, err = newPlan(&Chart{Marks: []Mark{Box{X: Categories{"x"}, Samples: [][]float64{out}}}})
	if err != nil {
		t.Fatal(err)
	}
	got := p.pointValue(p.series[0], 0)
	if got != "Low 50; Q1 50; Median 50; Q3 50; High 50; Outliers 12 (1,000, 1,001, 1,002, 1,003, 1,004, 1,005, 1,006, 1,007, 1,008, 1,009, …); n 52" {
		t.Errorf("many outliers: %q", got)
	}
}

// boxCommands is the command sequence of every box path: the box, then
// each whisker and its cap.
var boxCommands = regexp.MustCompile(`^M[^A-Z]+V[^A-Z]+H[^A-Z]+V[^A-Z]+ZM[^A-Z]+V[^A-Z]+M[^A-Z]+H[^A-Z]+M[^A-Z]+V[^A-Z]+M[^A-Z]+H[^A-Z]+$`)

// TestBoxRender checks the markup of boxes: ids, classes and the
// presentation fallback, one command sequence for every box (a flat box
// of one sample included), medians, outliers with titles for the first 50
// per box, a y domain over whiskers and outliers without zero, and that
// Chart.Stack is ignored.
func TestBoxRender(t *testing.T) {
	// n = 361: Q1 1190, the median 1280, Q3 1370 fall on samples; IQR
	// 180, so the upper fence is 1640 and the 60 samples from 2000 are
	// beyond.
	var far []float64
	for v := 1100; v <= 1400; v++ {
		far = append(far, float64(v))
	}
	for i := range 60 {
		far = append(far, 2000+float64(i))
	}
	c := &Chart{ID: "bx", Marks: []Mark{
		Box{Name: "A", X: Categories{"one", "flat", "far", "none"}, Samples: [][]float64{{1100}, {1120, 1120, 1120}, far, {}}},
		Box{Name: "B", X: Categories{"one", "flat"}, Stats: []BoxStats{{1110, 1120, 1130, 1140, 1150}, {1150, 1140, 1130, 1120, 1110}}},
	}}
	out := mustRender(t, c)
	s := string(out)
	dom, err := parseDOM(out)
	if err != nil {
		t.Fatal(err)
	}
	boxes := query(dom, "path.hp-box")
	if len(boxes) != 4 {
		t.Fatalf("%d boxes, want 4 (one missing sample, one out of order)", len(boxes))
	}
	for _, b := range boxes {
		if !strings.HasPrefix(b.get("id"), "bx-b-") || !boxCommands.MatchString(b.get("d")) {
			t.Errorf("box id %q d %q", b.get("id"), b.get("d"))
		}
		for k, v := range map[string]string{"fill": "currentColor", "fill-opacity": "0.12", "stroke": "currentColor", "stroke-width": "1.5"} {
			if b.get(k) != v {
				t.Errorf("box %s=%q, want %q", k, b.get(k), v)
			}
		}
		if len(query(b, "title")) != 1 {
			t.Errorf("box %s has no title", b.get("id"))
		}
	}
	meds := query(dom, "path.hp-median")
	if len(meds) != 4 {
		t.Fatalf("%d medians, want 4", len(meds))
	}
	for i, m := range meds {
		if want := "bx-m-" + strings.TrimPrefix(boxes[i].get("id"), "bx-b-"); m.get("id") != want {
			t.Errorf("median id %q, want %q", m.get("id"), want)
		}
	}
	outs := query(dom, "circle.hp-outlier")
	if len(outs) != 60 {
		t.Fatalf("%d outliers, want 60", len(outs))
	}
	if n := len(query(dom, "circle.hp-outlier > title")); n != maxOutlierTitles {
		t.Errorf("%d outlier titles, want %d", n, maxOutlierTitles)
	}
	if !strings.Contains(s, "<title>A · far: outlier 2,000</title>") {
		t.Error("no outlier title")
	}
	// The one-sample box is flat, and so are its whiskers.
	flat := regexp.MustCompile(`<path id="bx-b-[0-9a-f-]+" class="hp-box" d="M[\d.]+,([\d.]+)V([\d.]+)`).FindStringSubmatch(s)
	if len(flat) != 3 || flat[1] != flat[2] {
		t.Errorf("one-sample box not flat: %v", flat)
	}
	// The y domain covers the outliers and does not reach down to zero.
	m := regexp.MustCompile(`data-hp-y="linear (\S+) (\S+)"`).FindStringSubmatch(s)
	if y0, _ := strconv.ParseFloat(m[1], 64); y0 <= 0 {
		t.Errorf("y domain %s reaches zero", m[0])
	}
	if y1, _ := strconv.ParseFloat(m[2], 64); y1 < 2059 {
		t.Errorf("y domain %s misses the outliers", m[0])
	}
	if !strings.Contains(s, "1 summary is out of order and not shown.") {
		t.Error("description does not count the summary out of order")
	}
	stacked := *c
	stacked.Stack = true
	if !bytes.Equal(mustRender(t, &stacked), out) {
		t.Error("Chart.Stack changed a box plot")
	}
	if v := checkSpec(out, nil); len(v) > 0 {
		t.Errorf("spec: %v", v)
	}
}

// TestBoxGroupWidth checks that boxes over the same categories stand side
// by side like grouped bars, each at most Chart.BarWidth wide.
func TestBoxGroupWidth(t *testing.T) {
	cats := Categories{"a", "b"}
	smp := [][]float64{{1, 2, 3}, {2, 3, 4}}
	c := &Chart{Width: 400, BarWidth: 10, Marks: []Mark{Box{Name: "x", X: cats, Samples: smp}, Box{Name: "y", X: cats, Samples: smp}}}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	o0, w0 := p.groupGeometry(0, 2)
	o1, w1 := p.groupGeometry(1, 2)
	if w0 != 10 || w1 != 10 || o1-o0 != 10+barGap {
		t.Errorf("geometry %v %v %v %v", o0, w0, o1, w1)
	}
	out := string(mustRender(t, c))
	// The first box of the first category spans its slot, inset by half
	// the stroke.
	want := "d=\"M" + svgNum(p.x.band.MapIndex(0)+o0+boxStroke/2) + ","
	if !strings.Contains(out, want) {
		t.Errorf("no box starting %s in\n%s", want, out)
	}
}

func svgNum(v float64) string { return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) }

// TestBoxDescription checks the description of box plots.
func TestBoxDescription(t *testing.T) {
	cats := Categories{"eu", "ap", "us"}
	smp := [][]float64{{1, 2, 3, 4, 5, 6, 7, 8, 9, 40}, {1, 2, 3}, {5, 6, 7, 8, 90}}
	tests := []struct {
		name  string
		marks []Mark
		want  string
	}{
		{
			"one series",
			[]Mark{Box{Name: "Latency", X: cats, Samples: smp}},
			"Box plot of Latency over 3 categories, from eu to us. Y axis 0 to 100. Whiskers reach 1.5 interquartile ranges; 2 outliers.",
		},
		{
			"min-max",
			[]Mark{Box{Name: "Latency", X: cats[:1], Samples: smp[:1], MinMax: true}},
			"Box plot of Latency over 1 category, eu. Y axis 0 to 40. Whiskers reach the extremes.",
		},
		{
			"mixed",
			[]Mark{Box{Name: "A", X: cats[:2], Samples: smp[1:], MinMax: true}, Box{Name: "B", X: cats[:2], Samples: smp[1:]}},
			"Box plot with 2 series: A, B, over 2 categories, from eu to ap. Y axis 0 to 100. Whiskers reach 1.5 interquartile ranges (the extremes for A); 1 outlier.",
		},
		{
			"stats",
			[]Mark{Box{Name: "S", X: cats[:2], Stats: []BoxStats{{1, 2, 3, 4, 5}, {5, 4, 3, 2, 1}}}, RuleY{Y: 4, Label: "goal"}},
			"Box plot of S over 2 categories, from eu to ap. Y axis 1 to 5. 1 summary is out of order and not shown. Reference line goal at 4.",
		},
		{
			"no outliers",
			[]Mark{Box{Name: "A", X: cats[1:2], Samples: smp[1:2]}},
			"Box plot of A over 1 category, ap. Y axis 1 to 3. Whiskers reach 1.5 interquartile ranges; no outliers.",
		},
		{
			"no data",
			[]Mark{Box{Name: "A", X: cats[:2], Stats: []BoxStats{{3, 2, 1, 0, -1}, {nan, 1, 2, 3, 4}}}},
			"Box plot of A over 2 categories, from eu to ap. No data. 1 summary is out of order and not shown.",
		},
		{"empty", []Mark{Box{Name: "A"}}, "Box plot of A. No data."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := newPlan(&Chart{Marks: tt.marks})
			if err != nil {
				t.Fatal(err)
			}
			if got := p.description(); got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

// TestBoxEdgeCases renders the edge cases of §5.2 and checks each against
// the spec: no data, one category, n = 1, all equal, every value missing,
// huge values, and a fixed domain that clips the outliers.
func TestBoxEdgeCases(t *testing.T) {
	for name, c := range map[string]*Chart{
		"empty":      {Marks: []Mark{Box{Name: "a"}}},
		"all empty":  {Marks: []Mark{Box{Name: "a", X: Categories{"x", "y"}, Samples: [][]float64{nil, {nan}}}}},
		"one":        {Marks: []Mark{Box{Name: "a", X: Categories{"x"}, Samples: [][]float64{{3}}}}},
		"all equal":  {Marks: []Mark{Box{Name: "a", X: Categories{"x"}, Samples: [][]float64{{3, 3, 3}}}}},
		"huge":       {Marks: []Mark{Box{Name: "a", X: Categories{"x"}, Samples: [][]float64{{-1e300, 0, 1e300}}}}},
		"fixed y":    {Y: Axis{Domain: [2]float64{0, 10}}, Marks: []Mark{Box{Name: "a", X: Categories{"x"}, Samples: [][]float64{{1, 2, 3, 4, 5, 6, 7, 8, 9, 40}}}}},
		"tiny chart": {Width: 50, Height: 50, Marks: []Mark{Box{X: Categories{"x", "y"}, Samples: [][]float64{{1, 2}, {3, 4}}}}},
	} {
		t.Run(name, func(t *testing.T) {
			out := mustRender(t, c)
			table, err := c.Table()
			if err != nil {
				t.Fatal(err)
			}
			if v := checkSpec(out, []byte(table)); len(v) > 0 {
				t.Errorf("spec: %v\n%s", v, out)
			}
			if p, _ := newPlan(c); !p.hasData() && !bytes.Contains(out, []byte(">No data</text>")) {
				t.Error(`no "No data" label`)
			}
		})
	}
}

// TestSpecCheckBox makes sure checkSpec catches box and median ids
// outside their forms (§4.1, W3).
func TestSpecCheckBox(t *testing.T) {
	c := &Chart{ID: "bx", Marks: []Mark{Box{Name: "A", X: Categories{"eu"}, Samples: [][]float64{{1, 2, 3}}}}}
	good := mustRender(t, c)
	if v := checkSpec(good, nil); len(v) > 0 {
		t.Fatalf("valid chart reported: %v", v)
	}
	for _, m := range []struct{ name, from, to string }{
		{"box id", `id="bx-b-`, `id="bx-x-`},
		{"median id", `id="bx-m-`, `id="bx-x-`},
		{"median with a box id", `id="bx-m-`, `id="bx-q-`},
	} {
		if !bytes.Contains(good, []byte(m.from)) {
			t.Fatalf("%s: %q not in the chart", m.name, m.from)
		}
		if v := checkSpec(bytes.Replace(good, []byte(m.from), []byte(m.to), 1), nil); len(v) == 0 {
			t.Errorf("%s: not reported", m.name)
		}
	}
}
