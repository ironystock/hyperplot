package plot

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The command sequences of a candle's path: the upper wick, the body
// (closed) and the lower wick; and of an OHLC bar: the wick, the open tick
// and the close tick. Each is the same for every candle, so CSS and the
// tween can interpolate "d".
var (
	candleCommands = regexp.MustCompile(`^M[^A-Z]+V[^A-Z]+M[^A-Z]+H[^A-Z]+V[^A-Z]+H[^A-Z]+ZM[^A-Z]+V[^A-Z]+$`)
	ohlcCommands   = regexp.MustCompile(`^M[^A-Z]+V[^A-Z]+M[^A-Z]+H[^A-Z]+M[^A-Z]+H[^A-Z]+$`)
)

// candleChart is the candle-time fixture's chart: a rising candle, a
// falling one, a doji and one with a missing open. Its automatic time
// domain reaches half the smallest gap between drawn candles (5 minutes)
// past the first and last x values: 13:55 to 14:35.
func candleChart() *Chart {
	return &Chart{
		ID: "cd", Title: "ACME", Width: 240, Height: 120,
		Marks: []Mark{Candle{
			Name: "ACME", X: minutes(4, 10),
			Open:  []float64{10, 11.5, 10.5, nan},
			High:  []float64{12, 12.5, 11, 11},
			Low:   []float64{9.5, 10, 10, 10},
			Close: []float64{11.5, 10.5, 10.5, 10.5},
		}},
	}
}

func candleTips(t *testing.T, c *Chart) wireTipsPayload {
	t.Helper()
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	var tips wireTipsPayload
	if err := json.Unmarshal(p.tipsJSON(nil), &tips); err != nil {
		t.Fatal(err)
	}
	return tips
}

func TestCandleErrors(t *testing.T) {
	ts := minutes(2, 10)
	cd := Candle{Name: "c", X: ts, Open: []float64{1, 2}, High: []float64{3, 4}, Low: []float64{0, 1}, Close: []float64{2, 3}}
	with := func(f func(*Candle)) Candle {
		c := cd
		f(&c)
		return c
	}
	two := []float64{1, 2}
	tests := []struct {
		name  string
		marks []Mark
		want  string
	}{
		{"open length", []Mark{with(func(c *Candle) { c.Open = c.Open[:1] })}, `mark 0 (Candle "c"): Open has 1 values but X has 2`},
		{"high length", []Mark{with(func(c *Candle) { c.High = append(c.High, 5) })}, `mark 0 (Candle "c"): High has 3 values but X has 2`},
		{"low length", []Mark{with(func(c *Candle) { c.Low = nil })}, `mark 0 (Candle "c"): Low has 0 values but X has 2`},
		{"close length", []Mark{with(func(c *Candle) { c.Close = c.Close[:1] })}, `mark 0 (Candle "c"): Close has 1 values but X has 2`},
		{"nil X with prices", []Mark{with(func(c *Candle) { c.X = nil })}, `mark 0 (Candle "c"): X is nil but the prices have values`},
		{"duplicate time", []Mark{with(func(c *Candle) { c.X = Times{t0, t0} })}, `mark 0 (Candle "c"): x value 2026-03-03T14:00:00Z appears more than once`},
		{"duplicate number", []Mark{with(func(c *Candle) { c.X = Floats{0, math.Copysign(0, -1)} })}, `mark 0 (Candle "c"): x value 0 appears more than once`},
		{"duplicate category", []Mark{with(func(c *Candle) { c.X = Categories{"Mon", "Mon"} })}, `mark 0 (Candle "c"): category "Mon" appears more than once`},
		{"time out of range", []Mark{with(func(c *Candle) { c.X = Times{t0, t0.AddDate(-3000, 0, 0)} })}, `mark 0 (Candle "c"): X[1] -0974-03-03T14:00:00Z is outside years 1 to 9999`},
		{"slot", []Mark{with(func(c *Candle) { c.Slot = 9 })}, `mark 0 (Candle "c"): Slot 9 is outside 1–8`},
		{"two candles", []Mark{cd, Line{Name: "ma", X: ts, Y: two}, &Candle{Name: "d", X: ts, Open: two, High: two, Low: two, Close: two}}, `mark 2 (Candle "d"): a chart holds at most one Candle; use small multiples`},
		{"bar", []Mark{Candle{Name: "c", X: Categories{"a"}, Open: []float64{1}, High: []float64{1}, Low: []float64{1}, Close: []float64{1}}, Bar{Name: "v", X: Categories{"a"}, Y: []float64{1}}}, `mark 1 (Bar "v") cannot share a chart with mark 0 (Candle "c"): a Candle shares a chart only with lines and annotations`},
		{"dot before", []Mark{Dot{Name: "d", X: ts, Y: two}, &cd}, `mark 1 (Candle "c") cannot share a chart with mark 0 (Dot "d"): a Candle shares`},
		{"area", []Mark{cd, Area{Name: "a", X: ts, Y: two}}, `mark 1 (Area "a") cannot share a chart with mark 0 (Candle "c")`},
		{"box", []Mark{Box{Name: "b", X: Categories{"a"}, Stats: []BoxStats{{1, 2, 3, 4, 5}}}, Candle{Name: "c", X: Categories{"a"}, Open: []float64{1}, High: []float64{1}, Low: []float64{1}, Close: []float64{1}}}, `mark 1 (Candle "c") cannot share a chart with mark 0 (Box "b"): a Box shares`},
		{"waterfall", []Mark{Candle{Name: "c", X: Categories{"a"}, Open: []float64{1}, High: []float64{1}, Low: []float64{1}, Close: []float64{1}}, Waterfall{Name: "w", X: Categories{"a"}, Y: []float64{1}}}, `mark 1 (Waterfall "w") cannot share a chart with mark 0 (Candle "c"): a Waterfall shares`},
		{"line on another axis", []Mark{cd, Line{Name: "ma", X: Floats{1, 2}, Y: two}}, `mark 1 (Line "ma") has Floats x values but mark 0 (Candle "c") has Times`},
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
	// Lines and rules may join a candle; an empty Candle is valid; two
	// missing numeric x values are not a repeat; and data never fails:
	// every price missing, out of order or huge.
	big := []float64{1e300, -1e300}
	for _, marks := range [][]Mark{
		{RuleY{Y: 1}, cd, Line{Name: "ma", X: ts, Y: two}, Line{Name: "ma2", X: ts, Y: two}},
		{Candle{}},
		{Candle{Name: "e", X: Times{}}},
		{Candle{X: Floats{nan, nan, 1}, Open: []float64{1, 1, 1}, High: []float64{1, 1, 1}, Low: []float64{1, 1, 1}, Close: []float64{1, 1, 1}}},
		{Candle{X: ts, Open: []float64{nan, 5}, High: []float64{nan, 1}, Low: []float64{nan, 9}, Close: []float64{nan, 5}}},
		{Candle{X: ts, Open: big, High: big, Low: big, Close: []float64{-1e300, 1e300}}},
	} {
		if _, err := (&Chart{Marks: marks}).Render(); err != nil {
			t.Errorf("%v: %v", marks, err)
		}
	}
	nine := []Mark{cd}
	for i := range 8 {
		nine = append(nine, Line{Name: strconv.Itoa(i), X: ts, Y: two})
	}
	if _, err := (&Chart{Marks: nine}).Render(); !errors.Is(err, ErrTooManySeries) {
		t.Errorf("a candle and eight lines: %v, want ErrTooManySeries", err)
	}
}

// TestCandleParts checks a candle's value in parts
// (docs/design/new-marks.md §4.2): the four prices with the unit and the
// signed change; "–" for a candle that is not drawn.
func TestCandleParts(t *testing.T) {
	big := 1e300
	tests := []struct {
		name             string
		o, h, l, c       float64
		want, class, why string
	}{
		{"up", 10.2, 12, 9.8, 11.5, "Open 10.2 $; High 12 $; Low 9.8 $; Close 11.5 $; Change +1.3 $", "hp-up", ""},
		{"down", 11.5, 12.5, 10, 10.5, "Open 11.5 $; High 12.5 $; Low 10 $; Close 10.5 $; Change −1 $", "hp-down", ""},
		{"doji", 10.5, 11, 10, 10.5, "Open 10.5 $; High 11 $; Low 10 $; Close 10.5 $; Change 0 $", "hp-up", ""},
		{"flat", 7, 7, 7, 7, "Open 7 $; High 7 $; Low 7 $; Close 7 $; Change 0 $", "hp-up", ""},
		{"negative prices", -3, -1, -4, -2, "Open −3 $; High −1 $; Low −4 $; Close −2 $; Change +1 $", "hp-up", ""},
		{"change beyond 1e300", -big, big, -big, big, "Open −1×10³⁰⁰ $; High 1×10³⁰⁰ $; Low −1×10³⁰⁰ $; Close 1×10³⁰⁰ $", "hp-up", "the change is missing"},
		{"open missing", nan, 12, 9, 11, missing, "", "no data"},
		{"close infinite", 10, 12, 9, math.Inf(1), missing, "", "no data"},
		{"high below close", 10, 11, 9, 11.5, missing, "", "out of order"},
		{"high below open", 12, 11, 9, 10, missing, "", "out of order"},
		{"low above open", 10, 12, 10.5, 11, missing, "", "out of order"},
		{"low above high", 10, 9, 11, 10, missing, "", "out of order"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Chart{ID: "c", Y: Axis{Unit: " $"}, Marks: []Mark{
				Candle{Name: "A", X: Floats{1}, Open: []float64{tt.o}, High: []float64{tt.h}, Low: []float64{tt.l}, Close: []float64{tt.c}},
			}}
			p, err := newPlan(c)
			if err != nil {
				t.Fatal(err)
			}
			if got := p.pointValue(p.series[0], 0); got != tt.want {
				t.Errorf("value %q, want %q", got, tt.want)
			}
			out := string(mustRender(t, c))
			if tt.class == "" {
				if strings.Contains(out, "hp-candle") {
					t.Errorf("a candle that is not drawn was drawn")
				}
				return
			}
			if !strings.Contains(out, `class="hp-candle `+tt.class+`"`) {
				t.Errorf("no %s candle", tt.class)
			}
		})
	}
}

func TestCandleRender(t *testing.T) {
	out := mustRender(t, candleChart())
	dom, err := parseDOM(out)
	if err != nil {
		t.Fatal(err)
	}
	candles := query(dom, "path.hp-candle")
	if len(candles) != 3 {
		t.Fatalf("%d candles, want 3 (one has a missing open)", len(candles))
	}
	want := []struct{ id, class, fill string }{
		{"cd-b-4adf3eef-" + hash8("2026-03-03T14:00:00Z"), "hp-candle hp-up", "none"},
		{"cd-b-4adf3eef-" + hash8("2026-03-03T14:10:00Z"), "hp-candle hp-down", "currentColor"},
		{"cd-b-4adf3eef-" + hash8("2026-03-03T14:20:00Z"), "hp-candle hp-up", "none"},
	}
	for i, c := range candles {
		w := want[i]
		if c.get("id") != w.id || c.get("class") != w.class || c.get("fill") != w.fill ||
			c.get("stroke") != "currentColor" || c.get("stroke-width") != "1" {
			t.Errorf("candle %d: id %q class %q fill %q stroke %q width %q, want %+v",
				i, c.get("id"), c.get("class"), c.get("fill"), c.get("stroke"), c.get("stroke-width"), w)
		}
		if !candleCommands.MatchString(c.get("d")) {
			t.Errorf("candle %d: d %q", i, c.get("d"))
		}
		if len(query(c, "title")) != 1 {
			t.Errorf("candle %d has no title", i)
		}
	}
	// The rising candle: wick 12 → 11.5, body 11.5 → 10, wick 10 → 9.5, at
	// 14:00 (49.5 px) with a 24 px body; the doji's body has no height.
	if d := candles[0].get("d"); d != "M49.5,38V45.5M37.5,45.5H61.5V68H37.5ZM49.5,68V75.5" {
		t.Errorf("rising candle d %q", d)
	}
	if d := candles[2].get("d"); d != "M151.5,53V60.5M139.5,60.5H163.5V60.5H139.5ZM151.5,60.5V68" {
		t.Errorf("doji d %q", d)
	}
	s := string(out)
	for _, w := range []string{
		`data-hp-x="time 1772546100000 1772548500000"`,
		`data-hp-y="linear 8 14"`, // the lows' and highs' extent, made nice; no zero
		`<desc id="cd-desc">Candlestick chart of ACME. X axis time from Mar 3, 2026 1:55 PM to Mar 3, 2026 2:35 PM. Y axis 8 to 14. 2 candles closed up (hollow) and 1 down (filled).</desc>`,
		`<title>ACME · Mar 3, 2026 2:10 PM: Open 11.5; High 12.5; Low 10; Close 10.5; Change −1</title>`,
	} {
		if !strings.Contains(s, w) {
			t.Errorf("output lacks %s\n%s", w, s)
		}
	}
	if strings.Contains(s, "hp-band-hl") {
		t.Error("a candle on time x has a band highlight")
	}
	tips := candleTips(t, candleChart())
	if tips.Mode != "x" || len(tips.Xs) != 3 || len(tips.Rows) != 3 {
		t.Errorf("tips mode %q, %d xs, %d rows; want x, 3, 3", tips.Mode, len(tips.Xs), len(tips.Rows))
	}
	// Chart.Stack does not apply.
	stacked := candleChart()
	stacked.Stack = true
	if !bytes.Equal(mustRender(t, stacked), out) {
		t.Error("Stack changed a candle chart")
	}
}

// TestCandleModes checks the mode rule (spec/spec.md §3.5): a candle over
// Categories hovers by band, with the band highlight, and over Floats by
// x, like a line beside it.
func TestCandleModes(t *testing.T) {
	cats := &Chart{ID: "c", Marks: []Mark{
		Candle{Name: "A", X: Categories{"Mon", "Tue"}, Open: []float64{1, 3}, High: []float64{4, 4}, Low: []float64{0, 1}, Close: []float64{3, 1}},
		Line{Name: "ma", X: Categories{"Mon", "Tue"}, Y: []float64{2, 2}},
	}}
	if tips := candleTips(t, cats); tips.Mode != "band" || len(tips.Rows) != 2 {
		t.Errorf("categories: mode %q with %d rows, want band with 2", tips.Mode, len(tips.Rows))
	}
	out := string(mustRender(t, cats))
	for _, w := range []string{`class="hp-band-hl"`, `id="c-b-` + hash8("A") + `-` + hash8("Mon") + `"`, `data-hp-x="band"`} {
		if !strings.Contains(out, w) {
			t.Errorf("categories: output lacks %s", w)
		}
	}
	nums := &Chart{ID: "c", Marks: []Mark{
		Candle{Name: "A", X: Floats{2, 1}, Open: []float64{1, 3}, High: []float64{4, 4}, Low: []float64{0, 1}, Close: []float64{3, 1}},
	}}
	tips := candleTips(t, nums)
	if tips.Mode != "x" || len(tips.Rows) != 2 || *tips.Rows[0].K != "1" {
		t.Errorf("floats: mode %q, rows %d; want x with 2 in x order", tips.Mode, len(tips.Rows))
	}
	if !strings.Contains(string(mustRender(t, nums)), `id="c-b-`+hash8("A")+`-`+hash8("2")+`"`) {
		t.Error("floats: no candle id keyed by its row key")
	}
}

// TestCandleWidth checks the width rule (docs/design/new-marks.md §5.3):
// the bar thickness on Categories; 0.6 of the smallest gap on time or
// linear x, at most BarWidth; and OHLC bars for every candle when the
// bodies would be narrower than 5 px.
func TestCandleWidth(t *testing.T) {
	ohlc := func(n int) Candle {
		c := Candle{Name: "A", X: make(Floats, n)}
		for i := range n {
			c.X.(Floats)[i] = float64(i)
			c.Open = append(c.Open, 2)
			c.High = append(c.High, 4)
			c.Low = append(c.Low, 1)
			c.Close = append(c.Close, float64(1+2*(i%2)))
		}
		return c
	}
	// width is the expected width for a plot pw px wide over an x span
	// of span (the nice x domain's width).
	tests := []struct {
		name  string
		c     *Chart
		width func(pw, span float64) float64
		ohlc  bool
	}{
		// Candles at 0, 1 and 10: the smallest gap is 1 of the domain.
		{
			"smallest gap", &Chart{Width: 220, Marks: []Mark{Candle{X: Floats{0, 1, 10}, Open: []float64{1, 1, 1}, High: []float64{1, 1, 1}, Low: []float64{1, 1, 1}, Close: []float64{1, 1, 1}}}},
			func(pw, span float64) float64 { return 0.6 * pw / span }, false,
		},
		{"bar width caps it", &Chart{Width: 640, BarWidth: 10, Marks: []Mark{ohlc(3)}}, func(float64, float64) float64 { return 10 }, false},
		{"one candle", &Chart{Marks: []Mark{ohlc(1)}}, func(float64, float64) float64 { return 24 }, false},
		{"one candle on a narrow chart", &Chart{Width: 50, Marks: []Mark{ohlc(1)}}, func(pw, _ float64) float64 { return 0.6 * pw }, false},
		{"narrow", &Chart{Width: 240, Marks: []Mark{ohlc(60)}}, func(pw, span float64) float64 { return 0.6 * pw / span }, true},
		{
			"categories", &Chart{Width: 640, Marks: []Mark{Candle{X: Categories{"a", "b"}, Open: []float64{1, 1}, High: []float64{1, 1}, Low: []float64{1, 1}, Close: []float64{1, 1}}}},
			func(float64, float64) float64 { return 24 }, false,
		},
		{
			"narrow categories", &Chart{Width: 50, Marks: []Mark{Candle{X: Categories{"a", "b", "c", "d"}, Open: []float64{1, 1, 1, 1}, High: []float64{1, 1, 1, 1}, Low: []float64{1, 1, 1, 1}, Close: []float64{1, 1, 1, 1}}}},
			func(pw, _ float64) float64 { return pw / 4 * 0.8 }, true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := newPlan(tt.c)
			if err != nil {
				t.Fatal(err)
			}
			span := 1.0
			if p.x.lin != nil {
				d := p.x.lin.Domain()
				span = d[1] - d[0]
			}
			want := tt.width(p.r-p.l, span)
			w, o := p.candleWidth(p.series[0])
			if math.Abs(w-want) > 1e-6 || o != tt.ohlc {
				t.Errorf("width %v ohlc %v, want %v %v (plot %v px, span %v)", w, o, want, tt.ohlc, p.r-p.l, span)
			}
			dom, err := parseDOM(mustRender(t, tt.c))
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range query(dom, "path.hp-candle") {
				switch {
				case tt.ohlc && (!c.hasClass("hp-ohlc") || !ohlcCommands.MatchString(c.get("d")) || c.get("fill") != "none" || c.get("stroke-width") != "1.5"):
					t.Errorf("OHLC bar %s class %q d %q", c.get("id"), c.get("class"), c.get("d"))
				case !tt.ohlc && (c.hasClass("hp-ohlc") || !candleCommands.MatchString(c.get("d"))):
					t.Errorf("candle %s class %q d %q", c.get("id"), c.get("class"), c.get("d"))
				}
			}
		})
	}
	// Old candles far before a fixed window are drawn (clipped) at a
	// clamped position; the two of them must not count as a zero gap.
	hist := ohlc(24)
	x := make(Times, 24)
	for i := range x {
		x[i] = t0.Add(time.Duration(i) * time.Hour)
	}
	x[0], x[1] = t0.AddDate(-100, 0, 0), t0.AddDate(-100, 0, 0).Add(time.Hour)
	hist.X = x
	p, err := newPlan(&Chart{Width: 640, X: Axis{TimeDomain: [2]time.Time{x[2], x[23]}}, Marks: []Mark{hist}})
	if err != nil {
		t.Fatal(err)
	}
	if w, o := p.candleWidth(p.series[0]); o || math.Abs(w-0.6*(p.r-p.l)/21) > 1e-6 {
		t.Errorf("history beyond the window: width %v ohlc %v, want %v", w, o, 0.6*(p.r-p.l)/21)
	}
	// An OHLC bar: the wick, a 3 px tick left at the open, a 3 px tick
	// right at the close.
	if d := ohlcPath(10, 1, 9, 3, 7); d != "M10,1V9M7,3H10M10,7H13" {
		t.Errorf("ohlcPath %q", d)
	}
}

func TestCandleDescription(t *testing.T) {
	ts := minutes(5, 10)
	c := Candle{
		Name: "ACME", X: ts,
		Open:  []float64{1, 3, 2, 2, nan},
		High:  []float64{4, 4, 3, 1, 3},
		Low:   []float64{0, 1, 1, 0, 1},
		Close: []float64{3, 1, 2, 3, 2},
	}
	tests := []struct {
		name string
		c    *Chart
		want string
	}{
		{"counts", &Chart{Marks: []Mark{c}}, "Candlestick chart of ACME. X axis time from Mar 3, 2026 1:55 PM to Mar 3, 2026 2:45 PM. Y axis 0 to 4. 2 candles closed up (hollow) and 1 down (filled). 1 candle is out of order and not shown."},
		{"with a line", &Chart{Marks: []Mark{c, Line{Name: "MA", X: ts, Y: []float64{2, 2, 2, 2, 2}}}}, "Candlestick chart with 2 series: ACME, MA. X axis time from Mar 3, 2026 1:55 PM to Mar 3, 2026 2:45 PM. Y axis 0 to 4. 2 candles closed up (hollow) and 1 down (filled). 1 candle is out of order and not shown."},
		{"narrow", &Chart{Width: 50, Marks: []Mark{c}}, "drawn as OHLC bars. 1 candle is out of order"},
		{"outside the domain", &Chart{X: Axis{TimeDomain: [2]time.Time{ts[1], ts[4]}}, Marks: []Mark{c}}, "1 candle closed up (hollow) and 1 down (filled). 1 candle is out of order"},
		{"no data", &Chart{Marks: []Mark{Candle{Name: "A", X: Categories{"a", "b"}, Open: []float64{1, nan}, High: []float64{0, 1}, Low: []float64{0, 1}, Close: []float64{1, 1}}}}, "Candlestick chart of A. No data. X axis 2 categories from a to b. 1 candle is out of order and not shown."},
		{"empty", &Chart{Marks: []Mark{Candle{Name: "A"}}}, "Candlestick chart of A. No data."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := newPlan(tt.c)
			if err != nil {
				t.Fatal(err)
			}
			if got := p.description(); !strings.Contains(got, tt.want) {
				t.Errorf("description %q, want it to contain %q", got, tt.want)
			}
		})
	}
}

// TestCandleEdgeCases renders the edge cases of docs/design/new-marks.md
// §5.3 and checks the spec on each: no data, one candle, irregular gaps,
// an overscan candle (drawn, clipped, with no row), and a missing value
// beside a line (no candle, "–").
func TestCandleEdgeCases(t *testing.T) {
	ts := minutes(4, 10)
	irregular := Times{ts[0], ts[1], ts[0].Add(72 * 60e9), ts[0].Add(73 * 60e9)}
	full := func(x Values, n int) Candle {
		c := Candle{Name: "A", X: x}
		for i := range n {
			c.Open = append(c.Open, float64(i))
			c.High = append(c.High, float64(i)+2)
			c.Low = append(c.Low, float64(i)-1)
			c.Close = append(c.Close, float64(i)+1)
		}
		return c
	}
	missingOpen := full(ts, 4)
	missingOpen.Open = []float64{0, nan, 2, 3}
	cases := map[string]*Chart{
		"empty":      {ID: "e", Marks: []Mark{Candle{}}},
		"all":        {ID: "a", Marks: []Mark{Candle{X: ts, Open: []float64{nan, nan, nan, nan}, High: make([]float64, 4), Low: make([]float64, 4), Close: make([]float64, 4)}}},
		"one":        {ID: "o", Marks: []Mark{full(ts[:1], 1)}},
		"irregular":  {ID: "i", Marks: []Mark{full(irregular, 4)}},
		"overscan":   {ID: "s", X: Axis{TimeDomain: [2]time.Time{ts[1], ts[3]}}, Marks: []Mark{full(ts, 4)}},
		"with lines": {ID: "l", Marks: []Mark{missingOpen, Line{Name: "MA", X: ts, Y: []float64{1, 2, 3, 4}}}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			out := mustRender(t, c)
			table, err := c.Table()
			if err != nil {
				t.Fatal(err)
			}
			if v := checkSpec(out, []byte(table)); len(v) > 0 {
				t.Fatalf("spec violations: %v\n%s\n%s", v, out, table)
			}
			s := string(out)
			switch name {
			case "empty", "all":
				if !strings.Contains(s, ">No data</text>") || strings.Contains(s, "hp-candle") {
					t.Errorf("want No data and no candle:\n%s", s)
				}
			case "irregular":
				// The one-minute gap sets every body's width: OHLC bars.
				if strings.Count(s, "hp-ohlc") != 4 {
					t.Errorf("want 4 OHLC bars:\n%s", s)
				}
			case "overscan":
				if n := strings.Count(s, `class="hp-candle`); n != 4 {
					t.Errorf("%d candles drawn, want 4 (one clipped)", n)
				}
				if n := len(candleTips(t, c).Rows); n != 3 {
					t.Errorf("%d rows, want 3: the overscan candle has none", n)
				}
			case "with lines":
				tips := candleTips(t, c)
				if len(tips.Rows) != 4 || string(tips.Rows[1].V[0][2]) != `"–"` {
					t.Errorf("rows %d, second candle %s; want 4 and \"–\"", len(tips.Rows), tips.Rows[1].V[0][2])
				}
				// Part columns for the candle, a plain column for the line.
				if !strings.Contains(string(table), `<th scope="col" data-hp-part="Change">Change</th><th scope="col">MA</th>`) {
					t.Errorf("table head:\n%s", table)
				}
			}
		})
	}
}

// TestSpecCheckCandle checks that the spec checker catches candle ids out
// of their form (§4.1, W3).
func TestSpecCheckCandle(t *testing.T) {
	c := candleChart()
	good := mustRender(t, c)
	table, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	if v := checkSpec(good, []byte(table)); len(v) > 0 {
		t.Fatalf("valid chart reported: %v", v)
	}
	for _, m := range []struct{ name, from, to string }{
		{"candle id", `id="cd-b-`, `id="cd-x-`},
		{"candle id of another series", `id="cd-b-4adf3eef-`, `id="cd-b-00000000-`},
		{"part differs", `Change −1"`, `Change −2"`},
	} {
		if !bytes.Contains(good, []byte(m.from)) {
			t.Fatalf("%s: %q not in the chart", m.name, m.from)
		}
		if v := checkSpec(bytes.Replace(good, []byte(m.from), []byte(m.to), 1), []byte(table)); len(v) == 0 {
			t.Errorf("%s: not reported", m.name)
		}
	}
}

// TestCandleStylesheetOrder checks that the candle rules follow hp-up and
// hp-down, so that a candle's 1 px outline and an OHLC bar's lack of fill
// win over them (same specificity, later wins).
func TestCandleStylesheetOrder(t *testing.T) {
	css := Stylesheet()
	up, down := strings.Index(css, ".hp-up{"), strings.Index(css, ".hp-down{")
	candle, ohlc := strings.Index(css, ".hp-candle{"), strings.Index(css, ".hp-ohlc{")
	if up < 0 || down < 0 || candle < up || ohlc < down || ohlc < candle {
		t.Errorf("rule order: .hp-up %d, .hp-down %d, .hp-candle %d, .hp-ohlc %d", up, down, candle, ohlc)
	}
}

// TestCandlePadding checks decision (1) of ADR 0007's W3 review: an
// automatic time or linear x domain with a Candle is widened by half the
// smallest gap between drawn candles on each side, so the first and last
// bodies are whole; a fixed domain is used as given, and Categories are
// unaffected.
func TestCandlePadding(t *testing.T) {
	flat := func(x Values, n int) Candle {
		c := Candle{Name: "A", X: x}
		for range n {
			c.Open = append(c.Open, 2)
			c.High = append(c.High, 3)
			c.Low = append(c.Low, 1)
			c.Close = append(c.Close, 2.5)
		}
		return c
	}
	at := func(m ...float64) Times {
		out := make(Times, len(m))
		for i, v := range m {
			out[i] = t0.Add(time.Duration(v * float64(time.Minute)))
		}
		return out
	}
	gapMissing := flat(at(0, 1, 10, 20), 4)
	gapMissing.Open[1] = nan // not drawn: its 1-minute gap does not count
	oneDrawn := flat(at(0, 10, 20), 3)
	oneDrawn.Open[0], oneDrawn.Open[2] = nan, nan
	m := func(v float64) time.Time { return t0.Add(time.Duration(v * float64(time.Minute))) }
	timeTests := []struct {
		name   string
		c      *Chart
		d0, d1 time.Time // the time domain
	}{
		{"even gaps", candleChart(), m(-5), m(35)},
		{"irregular gaps", &Chart{Marks: []Mark{flat(at(0, 10, 12, 30), 4)}}, m(-1), m(31)},
		{"a gap beside a candle not drawn", &Chart{Marks: []Mark{gapMissing}}, m(-5), m(25)},
		{"unsorted", &Chart{Marks: []Mark{flat(at(30, 0, 10), 3)}}, m(-5), m(35)},
		{"with a line", &Chart{Marks: []Mark{Line{Name: "MA", X: minutes(4, 10), Y: []float64{1, 2, 3, 4}}, flat(at(0, 10, 20, 30), 4)}}, m(-5), m(35)},
		{"a line past the candles", &Chart{Marks: []Mark{flat(at(10, 20), 2), Line{Name: "MA", X: at(0, 40), Y: []float64{1, 2}}}}, m(-5), m(45)},
		{"one candle", &Chart{Marks: []Mark{flat(at(10), 1)}}, m(10), m(10)},
		{"one drawn candle", &Chart{Marks: []Mark{oneDrawn}}, m(0), m(20)},
		{"fixed domain", &Chart{X: Axis{TimeDomain: [2]time.Time{t0, m(30)}}, Marks: []Mark{flat(at(0, 10, 20, 30), 4)}}, m(0), m(30)},
		// 3 ns between the candles: half is 1.5 ns, rounded down to 1.
		{"half a nanosecond", &Chart{Marks: []Mark{flat(Times{t0, t0.Add(3)}, 2)}}, t0.Add(-1), t0.Add(4)},
	}
	for _, tt := range timeTests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := newPlan(tt.c)
			if err != nil {
				t.Fatal(err)
			}
			if d0, d1 := p.timeDomain(); !d0.Equal(tt.d0) || !d1.Equal(tt.d1) {
				t.Errorf("time domain %v to %v, want %v to %v", d0, d1, tt.d0, tt.d1)
			}
			if want := timeWire(tt.d0, tt.d1); p.x.ms != want {
				t.Errorf("data-hp-x %v, want %v", p.x.ms, want)
			}
			checkCandlesWhole(t, tt.c, tt.name != "fixed domain")
		})
	}
	// The padded ends never leave years 1 to 9999.
	edges := flat(Times{minDomainTime.Add(time.Hour), time.Date(5000, 1, 1, 0, 0, 0, 0, time.UTC), maxDomainTime.Add(-time.Hour)}, 3)
	p, err := newPlan(&Chart{Marks: []Mark{edges}})
	if err != nil {
		t.Fatal(err)
	}
	if want := timeWire(minDomainTime, maxDomainTime); p.x.ms != want {
		t.Errorf("years 1 to 9999: time domain %v, want %v", p.x.ms, want)
	}

	linearTests := []struct {
		name   string
		c      *Chart
		d0, d1 float64
	}{
		// The nice domain [0, 10] falls short of 0.5 past each end.
		{"short of the nice domain", &Chart{Width: 220, Marks: []Mark{flat(Floats{0, 1, 10}, 3)}}, -0.5, 10.5},
		// Half of the 2 gap fits inside the nice domain [0, 10].
		{"inside the nice domain", &Chart{Marks: []Mark{flat(Floats{1, 3, 9}, 3)}}, 0, 10},
		// The nice domain [0, 10] holds 1 before the first candle but not
		// 1 after the last.
		{"one side short", &Chart{Width: 220, Marks: []Mark{flat(Floats{1, 3, 10}, 3)}}, 0, 11},
		// Without nice rounding to spare, both ends move: [2, 10] to [1, 11].
		{"both sides short", &Chart{Marks: []Mark{flat(Floats{2, 4, 10}, 3)}}, 1, 11},
		// X.Zero reaches 0; the padding still widens the far end.
		{"zero", &Chart{X: Axis{Zero: true}, Marks: []Mark{flat(Floats{5, 6, 7}, 3)}}, 0, 7.5},
		{"fixed domain", &Chart{X: Axis{Domain: [2]float64{0, 10}}, Marks: []Mark{flat(Floats{0, 5, 10}, 3)}}, 0, 10},
		// No gap: the single value is widened by 10% as any single value.
		{"one candle", &Chart{Marks: []Mark{flat(Floats{4}, 1)}}, 3.6, 4.4},
		{"huge", &Chart{Marks: []Mark{flat(Floats{-1e300, 0, 1e300}, 3)}}, -1.5e300, 1.5e300},
	}
	for _, tt := range linearTests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := newPlan(tt.c)
			if err != nil {
				t.Fatal(err)
			}
			if d := p.x.lin.Domain(); d != [2]float64{tt.d0, tt.d1} {
				t.Errorf("linear domain %v, want [%v %v]", d, tt.d0, tt.d1)
			}
			checkCandlesWhole(t, tt.c, tt.name != "fixed domain")
		})
	}

	// Categories: a band axis, as without a candle.
	cats := &Chart{ID: "c", Marks: []Mark{flat(Categories{"a", "b", "c"}, 3)}}
	p, err = newPlan(cats)
	if err != nil {
		t.Fatal(err)
	}
	if x, tp := p.candlePad(); x != 0 || tp != (xGap{}) {
		t.Errorf("categories: pad %v %v, want none", x, tp)
	}
	bars := &Chart{ID: "c", Marks: []Mark{Bar{Name: "A", X: Categories{"a", "b", "c"}, Y: []float64{1, 2, 3}}}}
	pb, err := newPlan(bars)
	if err != nil {
		t.Fatal(err)
	}
	if p.x.band.MapIndex(0) != pb.x.band.MapIndex(0) || p.x.band.Bandwidth() != pb.x.band.Bandwidth() {
		t.Error("categories: a candle moved the bands")
	}
}

// checkCandlesWhole renders c and checks that every candle body lies
// inside the plot when whole is set.
func checkCandlesWhole(t *testing.T, c *Chart, whole bool) {
	t.Helper()
	out := mustRender(t, c)
	table, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	if v := checkSpec(out, []byte(table)); len(v) > 0 {
		t.Fatalf("spec violations: %v", v)
	}
	if !whole {
		return
	}
	dom, err := parseDOM(out)
	if err != nil {
		t.Fatal(err)
	}
	plot := strings.Fields(dom.get("data-hp-plot"))
	l, _ := strconv.ParseFloat(plot[0], 64)
	r, _ := strconv.ParseFloat(plot[2], 64)
	for _, cd := range query(dom, "path.hp-candle") {
		for _, f := range regexp.MustCompile(`[MH]([-0-9.e]+)`).FindAllStringSubmatch(cd.get("d"), -1) {
			if x, _ := strconv.ParseFloat(f[1], 64); x < l-0.01 || x > r+0.01 {
				t.Errorf("candle %s reaches x %v outside the plot [%v, %v]", cd.get("id"), x, l, r)
			}
		}
	}
}

// TestCandleLegend checks decision (2): a candle series is keyed by its
// encoding, a hollow Up key and a filled Down key in its color, as a
// waterfall's legend is; lines beside it keep their own keys.
func TestCandleLegend(t *testing.T) {
	ts := minutes(3, 10)
	cd := Candle{Name: "ACME", X: ts, Open: []float64{1, 3, 2}, High: []float64{4, 4, 3}, Low: []float64{0, 1, 1}, Close: []float64{3, 1, 2}}
	ma := Line{Name: "MA", X: ts, Y: []float64{2, 2, 2}}
	legend := func(t *testing.T, c *Chart) []string {
		t.Helper()
		dom, err := parseDOM(mustRender(t, c))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, it := range query(dom, "g.hp-legend > g.hp-legend-item") {
			key := it.elements()[0]
			got = append(got, key.name+"."+strings.ReplaceAll(key.get("class"), " ", ".")+" fill="+key.get("fill")+" "+query(it, "text")[0].text())
		}
		return got
	}
	slot3 := cd
	slot3.Slot = 3
	narrow := Candle{Name: "N", X: minutes(60, 1)}
	for i := range 60 {
		narrow.Open = append(narrow.Open, 2)
		narrow.High = append(narrow.High, 4)
		narrow.Low = append(narrow.Low, 1)
		narrow.Close = append(narrow.Close, float64(1+2*(i%2)))
	}
	up, down := "rect.hp-key.hp-s1.hp-up fill=none Up", "rect.hp-key.hp-s1.hp-down fill=currentColor Down"
	tests := []struct {
		name string
		c    *Chart
		want []string
	}{
		{"alone, auto", &Chart{Marks: []Mark{cd}}, nil},
		{"alone, shown", &Chart{Legend: LegendShow, Marks: []Mark{cd}}, []string{up, down}},
		{"with an average, auto", &Chart{Marks: []Mark{cd, ma}}, []string{up, down, "line.hp-key.hp-s2 fill= MA"}},
		{"average first", &Chart{Legend: LegendShow, Marks: []Mark{ma, cd}}, []string{"line.hp-key.hp-s1 fill= MA", "rect.hp-key.hp-s2.hp-up fill=none Up", "rect.hp-key.hp-s2.hp-down fill=currentColor Down"}},
		{"slot", &Chart{Legend: LegendShow, Marks: []Mark{slot3}}, []string{"rect.hp-key.hp-s3.hp-up fill=none Up", "rect.hp-key.hp-s3.hp-down fill=currentColor Down"}},
		{"hidden", &Chart{Legend: LegendHide, Marks: []Mark{cd, ma}}, nil},
		{"OHLC bars", &Chart{Width: 240, Legend: LegendShow, Marks: []Mark{narrow}}, []string{up, down}},
		{"categories", &Chart{Legend: LegendShow, Marks: []Mark{Candle{Name: "A", X: Categories{"a"}, Open: []float64{1}, High: []float64{2}, Low: []float64{0}, Close: []float64{2}}}}, []string{up, down}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := legend(t, tt.c)
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("legend\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
	// The Up key is the waterfall's hollow key: inset by half its stroke.
	out := string(mustRender(t, &Chart{Legend: LegendShow, Marks: []Mark{cd}}))
	if !strings.Contains(out, `<rect class="hp-key hp-s1 hp-up" x="0.75" y="`) || !strings.Contains(out, `fill="none" stroke="currentColor" stroke-width="1.5"/>`) {
		t.Errorf("no hollow Up key:\n%s", out)
	}
}

// TestCandleValueCache checks decision (3): each candle's value is
// formatted once per render and reused by its native title and its
// tooltip row, and Render leaves the Chart as it was.
func TestCandleValueCache(t *testing.T) {
	c := candleChart()
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	s := p.series[0]
	first := p.pointValue(s, 1)
	if len(s.vals) != len(s.y) || s.vals[1] != first {
		t.Fatalf("value %q not cached: %q", first, s.vals)
	}
	s.vals[1] = "cached"
	if got := p.pointValue(s, 1); got != "cached" {
		t.Errorf("pointValue %q, want the cached value", got)
	}
	if got := p.pointValue(s, 3); got != missing {
		t.Errorf("candle not drawn: %q, want %q", got, missing)
	}
	if got := p.pointValue(s, -1); got != missing {
		t.Errorf("no point: %q, want %q", got, missing)
	}
	// Every native title ends with the value its tooltip row carries.
	out := mustRender(t, c)
	if !bytes.Equal(out, mustRender(t, c)) {
		t.Error("two renders differ")
	}
	dom, err := parseDOM(out)
	if err != nil {
		t.Fatal(err)
	}
	tips := candleTips(t, c)
	for i, cd := range query(dom, "path.hp-candle") {
		var v string
		if err := json.Unmarshal(tips.Rows[i].V[0][2], &v); err != nil {
			t.Fatal(err)
		}
		if title := query(cd, "title")[0].text(); !strings.HasSuffix(title, ": "+v) {
			t.Errorf("candle %d: title %q, row value %q", i, title, v)
		}
	}
}
