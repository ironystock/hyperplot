package plot

import (
	"bytes"
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// embeddedLine is a Mark with no markTypes entry: a caller's struct that
// embeds a mark satisfies the interface but is not a mark Render draws.
type embeddedLine struct{ Line }

func TestRenderErrors(t *testing.T) {
	cats := Categories{"a", "b"}
	nine := make([]Mark, 9)
	for i := range nine {
		nine[i] = Line{X: Floats{1}, Y: []float64{1}}
	}
	tests := []struct {
		name  string
		chart Chart
		want  string // substring of the error
	}{
		{"length mismatch", Chart{Marks: []Mark{Line{Name: "p99", X: Floats{1, 2}, Y: []float64{1}}}}, `mark 0 (Line "p99"): X has 2 values but Y has 1`},
		{"nil X with Y", Chart{Marks: []Mark{Dot{Y: []float64{1}}}}, "mark 0 (Dot): X is nil but Y has 1 values"},
		{"base mismatch", Chart{Marks: []Mark{Area{X: Floats{1, 2}, Y: []float64{1, 2}, Base: []float64{0}}}}, "Base has 1 values"},
		{"labels mismatch", Chart{Marks: []Mark{Dot{X: Floats{1}, Y: []float64{1}, Labels: []string{"a", "b"}}}}, "Labels has 2 values"},
		{
			"mixed kinds",
			Chart{Marks: []Mark{Line{Name: "a", X: Floats{1}, Y: []float64{1}}, Line{Name: "b", X: Times{time.Unix(0, 0)}, Y: []float64{1}}}},
			`mark 1 (Line "b") has Times x values but mark 0 (Line "a") has Floats`,
		},
		{"empty bar", Chart{Marks: []Mark{Bar{Name: "b"}}}, "X must list at least one category"},
		{"duplicate category", Chart{Marks: []Mark{Bar{X: Categories{"a", "a"}, Y: []float64{1, 2}}}}, `category "a" appears more than once`},
		{"slot too high", Chart{Marks: []Mark{Line{X: cats, Y: []float64{1, 2}, Slot: 9}}}, "Slot 9 is outside 1–8"},
		{"slot negative", Chart{Marks: []Mark{Line{X: cats, Y: []float64{1, 2}, Slot: -1}}}, "Slot -1"},
		{"slot pinned twice", Chart{Marks: []Mark{Line{Name: "a", Slot: 3}, Line{Name: "b", Slot: 3}}}, `mark 0 (Line "a") and mark 1 (Line "b") are both pinned to Slot 3`},
		{"unknown curve", Chart{Marks: []Mark{Line{Curve: 7}}}, "unknown Curve 7"},
		{"too many series", Chart{Marks: nine}, "too many series"},
		{"too narrow", Chart{Width: 49}, "Width 49 is out of range"},
		{"negative height", Chart{Height: -10}, "Height -10 is out of range"},
		{"NaN width", Chart{Width: math.NaN()}, "Width NaN"},
		{"huge width", Chart{Width: 1e9}, "out of range"},
		{"font size", Chart{FontSize: 2}, "FontSize 2"},
		{"bar width", Chart{BarWidth: -1}, "BarWidth -1"},
		{"type size tick", Chart{TypeSizes: TypeSizes{Tick: 2}}, "hyperplot: TypeSizes.Tick 2 is out of range [4, 96]"},
		{"type size axis label", Chart{TypeSizes: TypeSizes{AxisLabel: 97}}, "TypeSizes.AxisLabel 97 is out of range"},
		{"type size rule label", Chart{TypeSizes: TypeSizes{RuleLabel: math.NaN()}}, "TypeSizes.RuleLabel NaN is out of range"},
		{"type size dot label", Chart{TypeSizes: TypeSizes{DotLabel: -12}}, "TypeSizes.DotLabel -12 is out of range"},
		{"type size direct label", Chart{TypeSizes: TypeSizes{DirectLabel: math.Inf(1)}}, "TypeSizes.DirectLabel +Inf is out of range"},
		{"type size legend", Chart{TypeSizes: TypeSizes{Legend: 3.99}}, "TypeSizes.Legend 3.99 is out of range"},
		{"type size checked with a valid font size", Chart{FontSize: 20, TypeSizes: TypeSizes{Tick: 16, Legend: 100}}, "TypeSizes.Legend 100"},
		{"bar radius NaN", Chart{BarRadius: math.NaN()}, "hyperplot: BarRadius NaN is out of range"},
		{"bar radius +Inf", Chart{BarRadius: math.Inf(1)}, "BarRadius +Inf is out of range"},
		{"bar radius -Inf", Chart{BarRadius: math.Inf(-1)}, "BarRadius -Inf is out of range"},
		{"bar radius too big", Chart{BarRadius: 96.5}, "BarRadius 96.5 is out of range"},
		{"direct labels unknown", Chart{DirectLabels: 2}, "hyperplot: unknown DirectLabels 2"},
		{"direct labels negative", Chart{DirectLabels: -1}, "unknown DirectLabels -1"},
		{"span height negative", Chart{Marks: []Mark{Line{}, SpanX{From: Floats{1}, To: Floats{2}, Height: -1}}}, "hyperplot: mark 1 (SpanX): Height -1 must be finite and not negative"},
		{"span height NaN", Chart{Marks: []Mark{&SpanX{Height: math.NaN()}}}, "mark 0 (SpanX): Height NaN must be finite"},
		{"span height Inf", Chart{Marks: []Mark{RuleY{}, SpanX{Height: math.Inf(1)}}}, "mark 1 (SpanX): Height +Inf must be finite"},
		{"bad id", Chart{ID: `x") onload="`}, "ID"},
		{"nil mark", Chart{Marks: []Mark{nil}}, "mark 0 is nil"},
		{"nil pointer mark", Chart{Marks: []Mark{(*Line)(nil)}}, "mark 0 is nil"},
		{"unknown mark type", Chart{Marks: []Mark{Line{}, embeddedLine{}}}, "mark 1 has unknown mark type plot.embeddedLine"},
		{"nil pointer to unknown type", Chart{Marks: []Mark{(*embeddedLine)(nil)}}, "mark 0 is nil"},
		{"non-finite domain", Chart{Y: Axis{Domain: [2]float64{0, math.Inf(1)}}}, "Y.Domain"},
		{
			"class character",
			Chart{Marks: []Mark{RuleY{Y: 1}, Line{Name: "Toronto", Class: "pd-team tor!"}}},
			`hyperplot: mark 1 (Line "Toronto"): Class "pd-team tor!" has an invalid name "tor!": use ASCII letters, digits, '-' and '_', starting with a letter`,
		},
		{
			"class hp-s3",
			Chart{Marks: []Mark{RuleY{Y: 1}, Line{Name: "Toronto", Class: "team-tor hp-s3"}}},
			`hyperplot: mark 1 (Line "Toronto"): Class name "hp-s3" is reserved (hp and hp-* are hyperplot's)`,
		},
		{"class HP-x", Chart{Marks: []Mark{Waterfall{Class: "HP-x"}}}, `mark 0 (Waterfall): Class name "HP-x" is reserved`},
		{
			"rule x kind",
			Chart{Marks: []Mark{Bar{X: cats, Y: []float64{1, 2}}, RuleY{Y: 1}, Line{X: cats, Y: []float64{1, 2}}, RuleX{X: Times{time.Unix(0, 0)}}}},
			"hyperplot: mark 3 (RuleX): X holds Times, but the chart's x values are Categories",
		},
		{"span labels", Chart{Marks: []Mark{Line{}, RuleY{}, RuleY{}, RuleY{}, SpanX{From: Floats{1, 2, 3}, To: Floats{2, 3, 4}, Labels: []string{"a", "b"}}}}, "hyperplot: mark 4 (SpanX): Labels has 2 values but From has 3"},
		{"span to", Chart{Marks: []Mark{Line{}, RuleY{}, RuleY{}, RuleY{}, SpanX{From: Floats{1, 2, 3}, To: Floats{2, 3}}}}, "hyperplot: mark 4 (SpanX): To has 2 values but From has 3"},
		{"span class", Chart{Marks: []Mark{SpanY{From: 1, To: 2, Class: "hp-band"}}}, `hyperplot: mark 0 (SpanY): Class name "hp-band" is reserved`},
		{"class hp", Chart{Marks: []Mark{&Candle{Name: "c", Class: "hp"}}}, `mark 0 (Candle "c"): Class name "hp" is reserved`},
		{
			"class too long",
			Chart{Marks: []Mark{Box{Name: "b", Class: "x" + strings.Repeat("y", 64)}}},
			`mark 0 (Box "b"): Class name "x` + strings.Repeat("y", 64) + `" is longer than 64 bytes`,
		},
		{"class on area", Chart{Marks: []Mark{Area{Class: "a b.c"}}}, `mark 0 (Area): Class "a b.c" has an invalid name "b.c"`},
		{"class on bar", Chart{Marks: []Mark{Bar{X: cats, Y: []float64{1, 2}, Class: "1st"}}}, `mark 0 (Bar): Class "1st" has an invalid name "1st"`},
		{"class on dot", Chart{Marks: []Mark{Dot{Class: "hp-x"}}}, `mark 0 (Dot): Class name "hp-x" is reserved`},
		// Bubbles (W4).
		{"size mismatch", Chart{Marks: []Mark{RuleY{}, Dot{Name: "eu", X: Floats{1, 2}, Y: []float64{1, 2}, Size: []float64{1}}}}, `hyperplot: mark 1 (Dot "eu"): Size has 1 values but X has 2`},
		{"bubble max negative", Chart{Bubble: BubbleScale{Max: -3}}, "hyperplot: Bubble.Max -3 is not a positive finite number"},
		{"bubble max NaN", Chart{Bubble: BubbleScale{Max: math.NaN()}}, "hyperplot: Bubble.Max NaN is not a positive finite number"},
		{"bubble max +Inf", Chart{Bubble: BubbleScale{Max: math.Inf(1)}}, "hyperplot: Bubble.Max +Inf is not a positive finite number"},
		{"bubble radius too big", Chart{Bubble: BubbleScale{Radius: 1000.5}}, "hyperplot: Bubble.Radius 1000.5 is out of range (1 to 1000)"},
		{"bubble radius too small", Chart{Bubble: BubbleScale{Radius: 0.5}}, "hyperplot: Bubble.Radius 0.5 is out of range (1 to 1000)"},
		{"bubble radius NaN", Chart{Bubble: BubbleScale{Radius: math.NaN()}}, "hyperplot: Bubble.Radius NaN is out of range (1 to 1000)"},
		{"bubble radius -Inf", Chart{Bubble: BubbleScale{Radius: math.Inf(-1)}}, "hyperplot: Bubble.Radius -Inf is out of range (1 to 1000)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.chart.Render()
			if err == nil {
				t.Fatalf("Render succeeded, want error containing %q", tt.want)
			}
			if !strings.HasPrefix(err.Error(), "hyperplot: ") {
				t.Errorf("error %q lacks the hyperplot: prefix", err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestErrTooManySeries(t *testing.T) {
	var marks []Mark
	for range 9 {
		marks = append(marks, Bar{X: Categories{"a"}, Y: []float64{1}})
	}
	_, err := (&Chart{Marks: marks}).Render()
	if !errors.Is(err, ErrTooManySeries) {
		t.Fatalf("err = %v, want ErrTooManySeries", err)
	}
	// Eight is fine.
	if _, err := (&Chart{Marks: marks[:8]}).Render(); err != nil {
		t.Fatal(err)
	}
}

func TestNilChart(t *testing.T) {
	var c *Chart
	if _, err := c.Render(); err == nil {
		t.Error("Render on nil *Chart succeeded")
	}
	if _, err := c.Table(); err == nil {
		t.Error("Table on nil *Chart succeeded")
	}
}

// TestEdgeCases renders inputs at the edges of the domain; each must give
// well-formed output without error.
func TestEdgeCases(t *testing.T) {
	inf := math.Inf(1)
	tests := []struct {
		name  string
		chart Chart
	}{
		{"zero chart", Chart{}},
		{"only a rule", Chart{Marks: []Mark{RuleY{Y: 5, Label: "x"}}}},
		{"empty line", Chart{Marks: []Mark{Line{Name: "empty"}}}},
		{"all NaN", Chart{Marks: []Mark{Line{X: Floats{1, 2, 3}, Y: []float64{nan, nan, nan}}}}},
		{"all NaN bars", Chart{Marks: []Mark{Bar{X: Categories{"a", "b"}, Y: []float64{nan, inf}}}}},
		{"single point", Chart{Marks: []Mark{Line{X: Floats{3}, Y: []float64{7}}}}},
		{"single time", Chart{Marks: []Mark{Line{X: Times{t0}, Y: []float64{7}}}}},
		{"single category", Chart{Marks: []Mark{Bar{X: Categories{"only"}, Y: []float64{7}}}}},
		{"flat line", Chart{Marks: []Mark{Line{X: Floats{1, 2, 3}, Y: []float64{5, 5, 5}}}}},
		{"all zero bars", Chart{Marks: []Mark{Bar{X: Categories{"a", "b"}, Y: []float64{0, 0}}}}},
		{"all negative", Chart{Marks: []Mark{Bar{X: Categories{"a", "b"}, Y: []float64{-3, -8}}}}},
		{"huge values", Chart{Marks: []Mark{Line{X: Floats{-1e300, 1e300}, Y: []float64{-1e300, 1e300}}}}},
		{"beyond range", Chart{Marks: []Mark{Line{X: Floats{1, 2, 3}, Y: []float64{math.MaxFloat64, -math.MaxFloat64, 1}}}}},
		{"tiny values", Chart{Marks: []Mark{Line{X: Floats{5e-324, 1e-323}, Y: []float64{5e-324, 1e-323}}}}},
		{"infinities", Chart{Marks: []Mark{Area{X: Floats{1, 2, 3}, Y: []float64{inf, -inf, 2}}}}},
		{"NaN x", Chart{Marks: []Mark{Dot{X: Floats{nan, 1}, Y: []float64{1, 2}}}}},
		{"zero time", Chart{Marks: []Mark{Line{X: Times{{}, t0}, Y: []float64{1, 2}}}}},
		{"duplicate names", Chart{Marks: []Mark{Line{Name: "a", X: Floats{1}, Y: []float64{1}}, Line{Name: "a", X: Floats{1}, Y: []float64{2}}}}},
		{"pointer marks", Chart{Marks: []Mark{&Line{X: Floats{1, 2}, Y: []float64{1, 2}}, &Area{X: Floats{1, 2}, Y: []float64{1, 2}}, &Dot{X: Floats{1}, Y: []float64{1}}, &RuleY{Y: 1}}}},
		{"min size", Chart{
			Width: 50, Height: 50, Title: "Tiny", ShowTitle: true, Y: Axis{Label: "y"}, X: Axis{Label: "x"},
			Marks: []Mark{Line{Name: "a", X: Floats{1, 2}, Y: []float64{1, 2}}, Line{Name: "b", X: Floats{1, 2}, Y: []float64{2, 1}}},
		}},
		{"hidden axes", Chart{X: Axis{Hide: true}, Y: Axis{Hide: true, NoGrid: true}, Marks: []Mark{Line{X: Floats{1, 2}, Y: []float64{1, 2}}}}},
		{"many categories", Chart{Marks: []Mark{Bar{X: manyCategories(300), Y: make([]float64, 300)}}}},
		{"unsorted x", Chart{Marks: []Mark{Line{Curve: CurveMonotone, X: Floats{3, 1, 2, 2}, Y: []float64{1, 2, 3, 4}}}}},
		{"reversed domain", Chart{Y: Axis{Domain: [2]float64{10, 0}}, Marks: []Mark{Bar{X: Categories{"a"}, Y: []float64{5}}}}},
		{"time domain", Chart{X: Axis{TimeDomain: [2]time.Time{t0.Add(time.Hour), t0}}, Marks: []Mark{Line{X: Times{t0}, Y: []float64{1}}}}},
		{"legend show one", Chart{Legend: LegendShow, Marks: []Mark{Dot{Name: "d", X: Floats{1}, Y: []float64{1}}}}},
		{"huge tick counts", Chart{X: Axis{Ticks: math.MaxInt32}, Y: Axis{Ticks: math.MaxInt32}, Marks: []Mark{Line{X: Floats{0, 1}, Y: []float64{0, 1}}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := mustRender(t, &tt.chart)
			p := checkSVG(t, b)
			if p.tips == nil {
				t.Error("no tooltip payload")
			}
			if bytes.Contains(b, []byte("NaN")) || bytes.Contains(b, []byte("Inf")) {
				t.Errorf("output contains a non-finite number:\n%s", b)
			}
			if _, err := tt.chart.Table(); err != nil {
				t.Errorf("Table: %v", err)
			}
		})
	}
}

func manyCategories(n int) Categories {
	out := make(Categories, n)
	for i := range out {
		out[i] = "category " + strconv.Itoa(i)
	}
	return out
}

func TestDuplicateNamesGetUniqueIDs(t *testing.T) {
	c := &Chart{ID: "c", Marks: []Mark{
		Bar{Name: "a", X: Categories{"x", "y"}, Y: []float64{1, 2}},
		Bar{Name: "a", X: Categories{"x", "y"}, Y: []float64{3, 4}},
		Bar{X: Categories{"x"}, Y: []float64{5}},
	}}
	p := checkSVG(t, mustRender(t, c)) // checkSVG fails on duplicate ids
	if n := p.classes["hp-bar"]; n != 5 {
		t.Errorf("got %d bars, want 5", n)
	}
}

func TestDefaultsAndRoot(t *testing.T) {
	c := &Chart{Title: "Latency", Marks: []Mark{Line{X: Floats{1, 2}, Y: []float64{1, 2}}}}
	b := string(mustRender(t, c))
	// Title, Description, X.Label, Y.Label, then kind:name per series.
	id := defaultID("Latency\x00\x00\x00\x00Line:\x00")
	for _, want := range []string{
		`<svg xmlns="http://www.w3.org/2000/svg" id="` + id + `" class="hp" viewBox="0 0 640 320" width="640" height="320" role="img"`,
		`aria-labelledby="` + id + `-title" aria-describedby="` + id + `-desc" tabindex="0" data-hp="1" data-hp-plot="`,
		`font-size="12"`,
		`<title id="` + id + `-title">Latency</title>`,
		`<clipPath id="` + id + `-clip">`,
		`clip-path="url(#` + id + `-clip)"`,
	} {
		if !strings.Contains(b, want) {
			t.Errorf("output lacks %s", want)
		}
	}
	if strings.Contains(b, "hp-legend") {
		t.Error("a single series should have no legend")
	}
	if strings.Contains(b, "hp-title") {
		t.Error("the title should be drawn only with ShowTitle or Standalone")
	}
	if hash8("") != "811c9dc5" {
		t.Errorf("hash8 is not FNV-1a: %s", hash8(""))
	}
}

func TestAnimateAndStandalone(t *testing.T) {
	c := &Chart{ID: "x", Title: "T", Animate: true, Standalone: true}
	b := string(mustRender(t, c))
	for _, want := range []string{`class="hp hp-anim"`, "<style>", `class="hp-bg"`, `class="hp-title"`, "--hp-series-1"} {
		if !strings.Contains(b, want) {
			t.Errorf("output lacks %s", want)
		}
	}
	custom := DefaultTheme()
	custom.Light.Series[0] = "#123456"
	c.Theme = &custom
	if b := string(mustRender(t, c)); !strings.Contains(b, "--hp-series-1:#123456") {
		t.Error("Standalone ignores Chart.Theme")
	}
}

func TestDOMOrder(t *testing.T) {
	c := &Chart{ID: "o", Title: "T", ShowTitle: true, Y: Axis{Label: "y"}, Marks: []Mark{
		Bar{Name: "a", X: Categories{"x"}, Y: []float64{1}},
		Bar{Name: "b", X: Categories{"x"}, Y: []float64{2}},
		RuleY{Y: 1, Label: "r"},
	}}
	b := string(mustRender(t, c))
	order := []string{
		`<title id=`, `<desc id=`, `class="hp-title"`, `<defs>`, `class="hp-legend"`, `hp-ylabel`,
		`class="hp-grid"`, `class="hp-band-hl"`, `class="hp-marks"`, `class="hp-axis hp-axis-x"`,
		`class="hp-axis hp-axis-y"`, `class="hp-rules"`, `class="hp-labels"`, `class="hp-hover"`,
		`class="hp-crosshair"`, `<metadata class="hp-tips">`,
	}
	last := -1
	for _, s := range order {
		i := strings.Index(b, s)
		if i < 0 {
			t.Fatalf("output lacks %s", s)
		}
		if i < last {
			t.Errorf("%s is out of order", s)
		}
		last = i
	}
	if !strings.Contains(b, `id="o-b-`+hash8("a")+`-`+hash8("x")+`"`) {
		t.Error("bar id is not {ID}-b-{key}-{catkey}")
	}
	if !strings.Contains(b, `id="o-s-`+hash8("b")+`" class="hp-series hp-s2" data-hp-series="b"`) {
		t.Error("series group is not {ID}-s-{key} with slot class and name")
	}
}

func TestEscaping(t *testing.T) {
	evil := `<script>alert("x")</script>&`
	c := &Chart{
		Title: evil, Description: evil, Standalone: true,
		X: Axis{Label: evil}, Y: Axis{Label: evil, Unit: evil},
		Marks: []Mark{
			Bar{Name: evil, X: Categories{evil, "b"}, Y: []float64{1, 2}},
			Line{Name: "\x00\xef\xbf\xbe" + evil, X: Categories{evil, "b"}, Y: []float64{1, 2}},
			RuleY{Y: 1, Label: evil},
		},
	}
	b := mustRender(t, c)
	checkSVG(t, b)
	if bytes.Contains(b, []byte("<script")) {
		t.Error("unescaped markup in output")
	}
	tbl, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(tbl), "<script") {
		t.Error("unescaped markup in table")
	}
}

func TestNoMutation(t *testing.T) {
	x := Floats{1, 2, 3}
	y := []float64{3, 1, 2}
	base := []float64{0, 0.5, 1}
	cats := Categories{"b", "a"}
	c := &Chart{
		Stack: true,
		Marks: []Mark{
			Area{Name: "a", X: x, Y: y, Base: base},
			Area{Name: "b", X: x, Y: y},
			Line{Name: "c", X: x, Y: y, Curve: CurveMonotone},
		},
	}
	bars := &Chart{Stack: true, Marks: []Mark{Bar{X: cats, Y: []float64{1, -1}}, Bar{X: cats, Y: []float64{2, -2}}}}
	wf := &Chart{Stack: true, Marks: []Mark{Waterfall{X: cats, Y: []float64{1, -2}, Totals: []bool{false, true}}}} // no NaN: DeepEqual
	// Samples out of order: a Box sorts a copy.
	boxes := &Chart{Stack: true, Marks: []Mark{
		Box{X: cats, Samples: [][]float64{{3, 1, 2, 40, 5, 4}, {9, 8}}},
		&Box{X: cats, Stats: []BoxStats{{5, 4, 3, 2, 1}, {1, 2, 3, 4, 5}}},
	}}
	// Candles out of x order, one falling and one out of order, with a
	// line, as values and as a pointer.
	candles := &Chart{Stack: true, Marks: []Mark{
		&Candle{X: x, Open: []float64{1, 3, 2}, High: []float64{4, 4, 1}, Low: []float64{0, 1, 0}, Close: []float64{2, 1, 3}},
		Line{X: Floats{3, 1, 2}, Y: y},
	}}
	catCandles := &Chart{Marks: []Mark{Candle{X: cats, Open: []float64{1, 3}, High: []float64{4, 4}, Low: []float64{0, 1}, Close: []float64{2, 1}}}}
	// Bubbles, sized and plain, padded on both axes, with a label each.
	bubbles := &Chart{Bubble: BubbleScale{Label: "n"}, Marks: []Mark{
		Dot{X: x, Y: y, Size: []float64{4, 1, 9}, Labels: []string{"a", "b", "c"}},
		&Dot{X: x, Y: y, Size: []float64{-1, 0, 2}},
		Dot{X: x, Y: y},
	}}
	for _, ch := range []*Chart{c, bars, wf, boxes, candles, catCandles, bubbles} {
		before := *ch
		marks := append([]Mark(nil), ch.Marks...)
		snapshot := func() []any {
			var out []any
			for _, m := range ch.Marks {
				out = append(out, deepCopyMark(m))
			}
			return out
		}
		want := snapshot()
		mustRender(t, ch)
		if _, err := ch.Table(); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(snapshot(), want) || !reflect.DeepEqual(ch.Marks, marks) || ch.Width != before.Width || ch.ID != before.ID {
			t.Error("Render mutated the chart")
		}
	}
}

func deepCopyMark(m Mark) any {
	cp := func(v []float64) []float64 { return append([]float64(nil), v...) }
	switch m := m.(type) {
	case Area:
		m.Y, m.Base = cp(m.Y), cp(m.Base)
		m.X = append(Floats(nil), m.X.(Floats)...)
		return m
	case Line:
		m.Y = cp(m.Y)
		return m
	case Bar:
		m.Y = cp(m.Y)
		m.X = append(Categories(nil), m.X...)
		return m
	case Waterfall:
		m.Y = cp(m.Y)
		m.X = append(Categories(nil), m.X...)
		m.Totals = append([]bool(nil), m.Totals...)
		return m
	case Box:
		m.X = append(Categories(nil), m.X...)
		var samples [][]float64
		for _, s := range m.Samples {
			samples = append(samples, cp(s))
		}
		m.Samples = samples
		m.Stats = append([]BoxStats(nil), m.Stats...)
		return m
	case *Box:
		return deepCopyMark(*m)
	case Candle:
		m.Open, m.High, m.Low, m.Close = cp(m.Open), cp(m.High), cp(m.Low), cp(m.Close)
		switch x := m.X.(type) {
		case Floats:
			m.X = append(Floats(nil), x...)
		case Categories:
			m.X = append(Categories(nil), x...)
		}
		return m
	case *Candle:
		return deepCopyMark(*m)
	case Dot:
		m.Y, m.Size = cp(m.Y), cp(m.Size)
		m.X = append(Floats(nil), m.X.(Floats)...)
		m.Labels = append([]string(nil), m.Labels...)
		return m
	case *Dot:
		return deepCopyMark(*m)
	}
	return m
}

func TestDeterministicAndConcurrent(t *testing.T) {
	c := goldenCases[1].chart()
	want := mustRender(t, c)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 10 {
				got, err := c.Render()
				if err != nil || !bytes.Equal(got, want) {
					t.Error("concurrent renders differ")
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestSlotAssignment(t *testing.T) {
	c := &Chart{Marks: []Mark{
		Line{Name: "a"},
		Line{Name: "b", Slot: 1},
		Line{Name: "c"},
		Line{Name: "d", Slot: 3},
		Line{Name: "e"},
	}}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	want := []int{2, 1, 4, 3, 5}
	for i, s := range p.series {
		if s.slot != want[i] {
			t.Errorf("series %s: slot %d, want %d", s.name, s.slot, want[i])
		}
	}
}

func TestStacking(t *testing.T) {
	c := &Chart{Stack: true, Marks: []Mark{
		Bar{Name: "a", X: Categories{"x", "y"}, Y: []float64{2, -1}},
		Bar{Name: "b", X: Categories{"y", "x"}, Y: []float64{-3, 5}},
		Bar{Name: "c", X: Categories{"x"}, Y: []float64{nan}},
		Area{Name: "d", X: Categories{"x", "y"}, Y: []float64{1, 1}},
		Area{Name: "e", X: Categories{"x", "y"}, Y: []float64{2, nan}},
	}}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	check := func(si int, lo, hi []float64) {
		t.Helper()
		s := p.series[si]
		for i := range lo {
			if !same(s.lo[i], lo[i]) || !same(s.hi[i], hi[i]) {
				t.Errorf("series %s point %d: [%v, %v], want [%v, %v]", s.name, i, s.lo[i], s.hi[i], lo[i], hi[i])
			}
		}
	}
	check(0, []float64{0, 0}, []float64{2, -1})
	check(1, []float64{-1, 2}, []float64{-4, 7})
	check(2, []float64{nan}, []float64{nan})
	check(3, []float64{0, 0}, []float64{1, 1})
	check(4, []float64{1, nan}, []float64{3, nan})
	// Only the outermost segment in each direction is rounded.
	if r := p.series[0].round; r[0] || r[1] {
		t.Errorf("series a round = %v, want [false false]", r)
	}
	if r := p.series[1].round; !r[0] || !r[1] {
		t.Errorf("series b round = %v, want [true true]", r)
	}
}

func same(a, b float64) bool { return a == b || math.IsNaN(a) && math.IsNaN(b) }

func TestYDomain(t *testing.T) {
	tests := []struct {
		name   string
		chart  Chart
		lo, hi float64
	}{
		{"line fits data", Chart{Marks: []Mark{Line{X: Floats{1, 2}, Y: []float64{42, 61}}}}, 40, 65},
		{"bars include zero", Chart{Marks: []Mark{Bar{X: Categories{"a", "b"}, Y: []float64{42, 61}}}}, 0, 70},
		{"Zero option", Chart{Y: Axis{Zero: true}, Marks: []Mark{Line{X: Floats{1, 2}, Y: []float64{42, 61}}}}, 0, 70},
		{"negative bars", Chart{Marks: []Mark{Bar{X: Categories{"a", "b"}, Y: []float64{-3, -8}}}}, -8, 0},
		{"rule extends", Chart{Marks: []Mark{Line{X: Floats{1, 2}, Y: []float64{1, 2}}, RuleY{Y: 10}}}, 0, 10},
		{"no data", Chart{}, 0, 1},
		{"flat", Chart{Marks: []Mark{Line{X: Floats{1, 2}, Y: []float64{5, 5}}}}, 4.4, 5.6},
		{"flat zero", Chart{Marks: []Mark{Line{X: Floats{1, 2}, Y: []float64{0, 0}}}}, -1, 1},
		{"fixed", Chart{Y: Axis{Domain: [2]float64{0, 33}}, Marks: []Mark{Line{X: Floats{1, 2}, Y: []float64{5, 500}}}}, 0, 33},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := newPlan(&tt.chart)
			if err != nil {
				t.Fatal(err)
			}
			if d := p.y.Domain(); d[0] != tt.lo || d[1] != tt.hi {
				t.Errorf("domain %v, want [%v %v]", d, tt.lo, tt.hi)
			}
		})
	}
}

func TestDirectLabels(t *testing.T) {
	x := Floats{1, 2}
	lines := func(ends ...float64) []Mark {
		var m []Mark
		for i, e := range ends {
			m = append(m, Line{Name: string(rune('a' + i)), X: x, Y: []float64{0, e}})
		}
		return m
	}
	tests := []struct {
		name  string
		marks []Mark
		want  int
	}{
		{"one series", lines(10), 0},
		{"two apart", lines(10, 90), 2},
		{"four apart", lines(10, 40, 70, 100), 4},
		{"five series", lines(10, 30, 50, 70, 90), 0},
		{"collision", lines(10, 90, 91), 0},
		{"with bars", append(lines(10, 90), Bar{X: Categories{}, Y: nil}), 0},
		{"missing last", append(lines(10), Line{Name: "z", X: x, Y: []float64{nan, nan}}), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Chart{Marks: tt.marks}
			p, err := newPlan(c)
			if err != nil {
				if tt.want == 0 {
					return // the bars case is invalid input; fine either way
				}
				t.Fatal(err)
			}
			if len(p.direct) != tt.want {
				t.Errorf("%d direct labels, want %d", len(p.direct), tt.want)
			}
			b := mustRender(t, c)
			if got := checkSVG(t, b).classes["hp-direct"]; got != tt.want {
				t.Errorf("%d hp-direct elements, want %d", got, tt.want)
			}
		})
	}
}

func TestTips(t *testing.T) {
	t.Run("x", func(t *testing.T) {
		c := &Chart{Marks: []Mark{
			Line{Name: "a", X: Floats{1, 2, 3}, Y: []float64{1, nan, 3}},
			Line{Name: "b", X: Floats{3, 4}, Y: []float64{5, 6}},
		}, Y: Axis{Unit: " ms"}}
		tips := checkSVG(t, mustRender(t, c)).tips
		if tips["mode"] != "x" || tips["bw"] != 0.0 {
			t.Fatalf("tips = %v", tips)
		}
		xs := tips["xs"].([]any)
		rows := tips["rows"].([]any)
		if len(xs) != 3 || len(rows) != 3 {
			t.Fatalf("xs %v rows %v, want 3 each (x=2 has no value)", xs, rows)
		}
		for i := 1; i < len(xs); i++ {
			if xs[i].(float64) <= xs[i-1].(float64) {
				t.Errorf("xs not ascending: %v", xs)
			}
		}
		row := rows[1].(map[string]any) // x = 3
		if row["t"] != "3" {
			t.Errorf("row t = %v, want 3", row["t"])
		}
		v := row["v"].([]any)
		if len(v) != 2 || v[0].([]any)[2] != "3 ms" || v[1].([]any)[2] != "5 ms" || v[1].([]any)[0] != 2.0 || v[1].([]any)[1] != "b" {
			t.Errorf("row v = %v", v)
		}
		if got := rows[0].(map[string]any)["v"].([]any)[1].([]any)[2]; got != missing {
			t.Errorf("missing value shown as %v, want %s", got, missing)
		}
	})
	t.Run("band", func(t *testing.T) {
		c := &Chart{Marks: []Mark{
			Bar{Name: "a", X: Categories{"p", "q"}, Y: []float64{1, 2}},
			Bar{Name: "b", X: Categories{"q", "r"}, Y: []float64{3, 4}},
		}}
		tips := checkSVG(t, mustRender(t, c)).tips
		if tips["mode"] != "band" || tips["bw"].(float64) <= 0 {
			t.Fatalf("tips = %v", tips)
		}
		if n := len(tips["xs"].([]any)); n != 3 {
			t.Errorf("%d xs, want 3", n)
		}
		r := tips["rows"].([]any)[2].(map[string]any)
		if r["t"] != "r" || r["v"].([]any)[0].([]any)[2] != missing || r["v"].([]any)[1].([]any)[2] != "4" {
			t.Errorf("row = %v", r)
		}
	})
	t.Run("xy", func(t *testing.T) {
		c := &Chart{Marks: []Mark{Dot{Name: "d", X: Floats{1, 2}, Y: []float64{3, 4}, Labels: []string{"first", ""}}}}
		tips := checkSVG(t, mustRender(t, c)).tips
		if tips["mode"] != "xy" || len(tips["pts"].([]any)) != 2 {
			t.Fatalf("tips = %v", tips)
		}
		rows := tips["rows"].([]any)
		// A label heads the row, but keeps the x value beside it.
		if rows[0].(map[string]any)["t"] != "first · 1" || rows[1].(map[string]any)["t"] != "2" {
			t.Errorf("rows = %v", rows)
		}
	})
	// A labeled Dot beside a line (mode x) or bars (mode band) carries its
	// label after the series name, so keyboard reading announces it.
	t.Run("labels in mixed charts", func(t *testing.T) {
		for _, tt := range []struct {
			name, mode string
			marks      []Mark
		}{
			{"x", "x", []Mark{
				Line{Name: "latency", X: Floats{1, 2, 3, 4, 5}, Y: []float64{10, 20, 30, 20, 10}},
				Dot{Name: "deploys", X: Floats{3, 3}, Y: []float64{30, 31}, Labels: []string{"v2.1 rollout", "hotfix"}},
			}},
			{"band", "band", []Mark{
				Bar{Name: "reqs", X: Categories{"a", "b"}, Y: []float64{1, 2}},
				Dot{Name: "evt", X: Categories{"b"}, Y: []float64{2}, Labels: []string{"incident"}},
			}},
		} {
			tips := checkSVG(t, mustRender(t, &Chart{Marks: tt.marks})).tips
			if tips["mode"] != tt.mode {
				t.Fatalf("%s: mode %v", tt.name, tips["mode"])
			}
			rows := tips["rows"].([]any)
			got := rows[len(rows)/2].(map[string]any)["v"].([]any)[1].([]any)
			want := map[string][2]string{"x": {"deploys · v2.1 rollout, hotfix", "30, 31"}, "band": {"evt · incident", "2"}}[tt.name]
			if got[1] != want[0] || got[2] != want[1] {
				t.Errorf("%s: entry %v, want name %q and value %q", tt.name, got, want[0], want[1])
			}
		}
	})
}

func TestXLabelsStayInBounds(t *testing.T) {
	cats := make(Categories, 60)
	for i := range cats {
		cats[i] = "Category number " + string(rune('A'+i%26)) + string(rune('a'+i/26))
	}
	c := &Chart{Width: 400, Marks: []Mark{Bar{X: cats, Y: make([]float64, len(cats))}}}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.xTicks) >= len(cats) || len(p.xTicks) == 0 {
		t.Fatalf("%d labels for %d categories: not thinned", len(p.xTicks), len(cats))
	}
	for i, tk := range p.xTicks {
		x0, x1 := tk.extent()
		if x0 < p.cl-0.01 || x1 > p.cr+0.01 {
			t.Errorf("label %q extends to [%v, %v], outside [%v, %v]", tk.text, x0, x1, p.cl, p.cr)
		}
		if i > 0 {
			_, prev := p.xTicks[i-1].extent()
			if x0-prev < p.f {
				t.Errorf("labels %d and %d are %v apart", i-1, i, x0-prev)
			}
		}
	}
}

func TestLegendWraps(t *testing.T) {
	var marks []Mark
	for i := range 8 {
		marks = append(marks, Line{Name: strings.Repeat("series ", i+1), X: Floats{1}, Y: []float64{1}})
	}
	p, err := newPlan(&Chart{Width: 300, Marks: marks})
	if err != nil {
		t.Fatal(err)
	}
	rows := map[float64]bool{}
	for _, it := range p.legend {
		rows[it.y] = true
		if it.x < p.cl || it.x > p.cr {
			t.Errorf("legend item %q at x=%v outside the chart", it.text, it.x)
		}
	}
	if len(rows) < 2 {
		t.Errorf("legend did not wrap: %d row(s)", len(rows))
	}
	if p.t <= float64(len(rows))*(p.f+6) {
		t.Errorf("plot top %v overlaps %d legend rows", p.t, len(rows))
	}
}

func TestLongNameTruncated(t *testing.T) {
	long := strings.Repeat("very long name ", 40)
	c := &Chart{Marks: []Mark{
		Line{Name: long, X: Floats{1, 2}, Y: []float64{1, 2}},
		Line{Name: "b", X: Floats{1, 2}, Y: []float64{9, 1}},
	}}
	p := checkSVG(t, mustRender(t, c))
	for _, s := range p.texts {
		if s == long {
			t.Error("long name drawn untruncated")
		}
	}
}

func TestWriteToHTMLComponent(t *testing.T) {
	c := goldenCases[0].chart()
	want := mustRender(t, c)
	var buf bytes.Buffer
	n, err := c.WriteTo(&buf)
	if err != nil || n != int64(len(want)) || !bytes.Equal(buf.Bytes(), want) {
		t.Errorf("WriteTo = %d, %v", n, err)
	}
	h, err := c.HTML()
	if err != nil || string(h) != string(want) {
		t.Errorf("HTML differs: %v", err)
	}
	buf.Reset()
	if err := c.Component().Render(context.Background(), &buf); err != nil || !bytes.Equal(buf.Bytes(), want) {
		t.Errorf("Component.Render: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Component().Render(ctx, &buf); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled context: err = %v", err)
	}
	bad := &Chart{Width: 1}
	if n, err := bad.WriteTo(&buf); err == nil || n != 0 {
		t.Errorf("WriteTo with invalid chart = %d, %v", n, err)
	}
	if _, err := bad.HTML(); err == nil {
		t.Error("HTML with invalid chart succeeded")
	}
}

func TestDescription(t *testing.T) {
	c := &Chart{
		Y: Axis{Label: "Latency", Unit: " ms"},
		Marks: []Mark{
			Line{Name: "p50", X: Times{t0, t0.Add(time.Hour)}, Y: []float64{10, 100}},
			Line{Name: "p99", X: Times{t0, t0.Add(time.Hour)}, Y: []float64{20, 110}},
			RuleY{Y: 50, Label: "SLO"},
		},
	}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	want := "Line chart with 2 series: p50, p99. X axis time from Mar 3, 2026 2:00 PM to Mar 3, 2026 3:00 PM. Y axis Latency, 0 to 120 ms. Reference line SLO at 50 ms."
	if got := p.description(); got != want {
		t.Errorf("description:\n got %s\nwant %s", got, want)
	}
	for _, tt := range []struct {
		marks []Mark
		stack bool
		want  string
	}{
		{nil, false, "Empty chart."},
		{[]Mark{Bar{X: Categories{"a", "b"}, Y: []float64{1, 2}}}, true, "Stacked bar chart of Series 1. X axis 2 categories from a to b."},
		{[]Mark{Dot{Name: "d", X: Floats{1, 2}, Y: []float64{1, 2}}}, false, "Scatter plot of d. X axis 1 to 2."},
		{[]Mark{Bar{X: Categories{"a"}, Y: []float64{1}}, Line{X: Categories{"a"}, Y: []float64{1}}}, false, "Bar and line chart with 2 series"},
	} {
		p, err := newPlan(&Chart{Marks: tt.marks, Stack: tt.stack})
		if err != nil {
			t.Fatal(err)
		}
		if got := p.description(); !strings.HasPrefix(got, tt.want) {
			t.Errorf("description %q, want prefix %q", got, tt.want)
		}
	}
	custom := &Chart{Description: "Custom."}
	if b := mustRender(t, custom); !bytes.Contains(b, []byte(">Custom.</desc>")) {
		t.Error("Description not used")
	}
}

// TestMarkInfo checks that every mark type listed here has a markTypes
// entry, that a pointer is viewed as the mark it points to, and that nil,
// nil pointers and a type with no entry are reported. The list is by
// hand, so a new mark type adds its cases here (see marks.go); one that
// is missing from markTypes fails Render with "unknown mark type".
func TestMarkInfo(t *testing.T) {
	x := Floats{1}
	tests := []struct {
		m          Mark
		ok         bool
		kind, name string
	}{
		{Line{Name: "l", X: x}, true, "Line", "l"},
		{&Line{Name: "l", X: x}, true, "Line", "l"},
		{(*Line)(nil), false, "", ""},
		{Area{Name: "a"}, true, "Area", "a"},
		{&Area{Name: "a"}, true, "Area", "a"},
		{(*Area)(nil), false, "", ""},
		{Bar{Name: "b"}, true, "Bar", "b"},
		{&Bar{Name: "b"}, true, "Bar", "b"},
		{(*Bar)(nil), false, "", ""},
		{Dot{Name: "\xff"}, true, "Dot", "\xff"}, // not yet validated
		{&Dot{Name: "d"}, true, "Dot", "d"},
		{(*Dot)(nil), false, "", ""},
		{Waterfall{Name: "w"}, true, "Waterfall", "w"},
		{&Waterfall{Name: "w"}, true, "Waterfall", "w"},
		{(*Waterfall)(nil), false, "", ""},
		{Box{Name: "b"}, true, "Box", "b"},
		{&Box{Name: "b"}, true, "Box", "b"},
		{(*Box)(nil), false, "", ""},
		{Candle{Name: "c"}, true, "Candle", "c"},
		{&Candle{Name: "c"}, true, "Candle", "c"},
		{(*Candle)(nil), false, "", ""},
		{Cells{Name: "h"}, true, "Cells", "h"},
		{&Cells{Name: "h"}, true, "Cells", "h"},
		{(*Cells)(nil), false, "", ""},
		{Bins{Name: "n"}, true, "Bins", "n"},
		{&Bins{Name: "n"}, true, "Bins", "n"},
		{(*Bins)(nil), false, "", ""},
		{Pie{Name: "p"}, true, "Pie", "p"},
		{&Pie{Name: "p"}, true, "Pie", "p"},
		{(*Pie)(nil), false, "", ""},
		{Funnel{Name: "f"}, true, "Funnel", "f"},
		{&Funnel{Name: "f"}, true, "Funnel", "f"},
		{(*Funnel)(nil), false, "", ""},
		{Treemap{Name: "m"}, true, "Treemap", "m"},
		{&Treemap{Name: "m"}, true, "Treemap", "m"},
		{(*Treemap)(nil), false, "", ""},
		{Bullet{Name: "b"}, true, "Bullet", "b"},
		{&Bullet{Name: "b"}, true, "Bullet", "b"},
		{(*Bullet)(nil), false, "", ""},
		{Dumbbell{Name: "d"}, true, "Dumbbell", "d"},
		{&Dumbbell{Name: "d"}, true, "Dumbbell", "d"},
		{(*Dumbbell)(nil), false, "", ""},
		{Diverging{Name: "v"}, true, "Diverging", "v"},
		{&Diverging{Name: "v"}, true, "Diverging", "v"},
		{(*Diverging)(nil), false, "", ""},
		{Gauge{Name: "g"}, true, "Gauge", "g"},
		{&Gauge{Name: "g"}, true, "Gauge", "g"},
		{(*Gauge)(nil), false, "", ""},
		{Heatmap{Name: "h"}, true, "Heatmap", "h"},
		{&Heatmap{Name: "h"}, true, "Heatmap", "h"},
		{(*Heatmap)(nil), false, "", ""},
		{Radar{Name: "r"}, true, "Radar", "r"},
		{&Radar{Name: "r"}, true, "Radar", "r"},
		{(*Radar)(nil), false, "", ""},
		{Units{Name: "u"}, true, "Units", "u"},
		{&Units{Name: "u"}, true, "Units", "u"},
		{(*Units)(nil), false, "", ""},
		{RuleY{Y: 2, Label: "r"}, true, "RuleY", ""},
		{&RuleY{Y: 2, Label: "r"}, true, "RuleY", ""},
		{(*RuleY)(nil), false, "", ""},
		{RuleX{X: x}, true, "RuleX", ""},
		{&RuleX{X: x}, true, "RuleX", ""},
		{(*RuleX)(nil), false, "", ""},
		{SpanX{From: x, To: x}, true, "SpanX", ""},
		{&SpanX{From: x, To: x}, true, "SpanX", ""},
		{(*SpanX)(nil), false, "", ""},
		{SpanY{From: 1, To: 2}, true, "SpanY", ""},
		{&SpanY{From: 1, To: 2}, true, "SpanY", ""},
		{(*SpanY)(nil), false, "", ""},
		{Shape{Figures: []Figure{ShapeCircle(0, 0, 1)}}, true, "Shape", ""},
		{&Shape{Label: "rink"}, true, "Shape", ""},
		{(*Shape)(nil), false, "", ""},
		{nil, false, "", ""},
		{embeddedLine{Line{Name: "e"}}, false, "", ""},
	}
	for i, tt := range tests {
		v, ok := markInfo(tt.m)
		if ok != tt.ok || v.kind != tt.kind || v.name() != tt.name {
			t.Errorf("%d: markInfo(%#v) = %q %q %v, want %q %q %v", i, tt.m, v.kind, v.name(), ok, tt.kind, tt.name, tt.ok)
		}
		if tt.kind == "RuleY" && (v.s != nil || v.rule != (RuleY{Y: 2, Label: "r"})) {
			t.Errorf("%d: rule view %+v", i, v)
		}
		ann := tt.kind == "RuleX" || tt.kind == "SpanX" || tt.kind == "SpanY" || tt.kind == "Shape"
		if ann && (v.s != nil || v.ann == nil) {
			t.Errorf("%d: annotation view %+v", i, v)
		}
		if slices.Contains([]string{"Pie", "Funnel", "Gauge", "Treemap", "Heatmap", "Radar", "Units"}, tt.kind) {
			if v.el == nil || v.s != nil || v.ann != nil {
				t.Errorf("%d: element view %+v", i, v)
			}
			continue
		}
		if tt.ok && tt.kind != "RuleY" && !ann && v.s.kind.String() != tt.kind {
			t.Errorf("%d: series kind %v, want %s", i, v.s.kind, tt.kind)
		}
	}
	if v, _ := markInfo(Line{X: x}); v.s.x == nil || v.s.x.Len() != 1 {
		t.Error("the series does not carry the mark's X")
	}
	// Every data mark carries its Class, not yet normalised.
	for _, m := range []Mark{
		Line{Class: " c"},
		Area{Class: " c"},
		Bar{Class: " c"},
		Dot{Class: " c"},
		Waterfall{Class: " c"},
		Box{Class: " c"},
		Candle{Class: " c"},
		&Candle{Class: " c"},
		Bins{Class: " c"},
		Bullet{Class: " c"},
		Dumbbell{Class: " c"},
		&Diverging{Class: " c"},
	} {
		if v, _ := markInfo(m); v.s == nil || v.s.css != " c" {
			t.Errorf("markInfo(%#v) does not carry the mark's Class", m)
		}
	}
	// So does every annotation but RuleY, which has none.
	for _, m := range []Mark{RuleX{Class: " c"}, SpanX{Class: " c"}, &SpanY{Class: " c"}, Shape{Class: " c"}} {
		if v, _ := markInfo(m); v.ann == nil || v.ann.css != " c" {
			t.Errorf("markInfo(%#v) does not carry the mark's Class", m)
		}
	}
}
