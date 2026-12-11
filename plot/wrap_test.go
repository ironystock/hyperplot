package plot

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/internal/textwidth"
)

// Puckdelta's presets: each chart renders at 640×280 and, for phones, at
// 366×220 with smaller text, with its real shot types and distances.
var (
	narrowSizes   = TypeSizes{Tick: 12, AxisLabel: 11, RuleLabel: 12, DotLabel: 11, DirectLabel: 12, Legend: 16}
	wideSizes     = TypeSizes{Tick: 16, AxisLabel: 15, RuleLabel: 16, DotLabel: 16, DirectLabel: 16, Legend: 16}
	shotTypes     = Categories{"Wrist", "Snap", "Slap", "Backhand", "Tip-in", "Deflected", "Wrap-around", "Poke"}
	shotDistances = Categories{"0–10 ft", "10–20 ft", "20–30 ft", "30–40 ft", "40–60 ft", "60+ ft"}
	distances8    = Categories{"0–10 ft", "10–20 ft", "20–30 ft", "30–40 ft", "40–50 ft", "50–60 ft", "60–70 ft", "70–80 ft"}
)

// puckChart returns a bar chart of cats at Puckdelta's narrow preset
// (width 366) or wide one (640), with the X label of its distance chart.
func puckChart(width float64, cats Categories, wrap bool) *Chart {
	c := &Chart{
		ID: "pd", Width: width, Height: 280, TypeSizes: wideSizes, Legend: LegendHide,
		X:     Axis{Label: "Distance from the net (ft)", WrapLabels: wrap},
		Marks: []Mark{Bar{Name: "Shots", X: cats, Y: make([]float64, len(cats))}},
	}
	if width < 500 {
		c.Height, c.TypeSizes = 220, narrowSizes
	}
	return c
}

// drawnTicks returns each x tick label as drawn: its lines joined by "/",
// after "^" when it is on the second row.
func drawnTicks(ts []tickLabel) []string {
	out := make([]string, len(ts))
	for j, t := range ts {
		s := t.text
		if t.line2 != "" {
			s += "/" + t.line2
		}
		if t.row == 1 {
			s = "^" + s
		}
		out[j] = s
	}
	return out
}

// crowdedTicks returns a description of the first two x tick labels that
// share a row (a wrapped label's second line takes the row under its
// first) and do not clear each other by gap, or of two out of order, or
// "".
func crowdedTicks(ts []tickLabel, gap float64) string {
	rows := func(t tickLabel) [2]bool {
		var r [2]bool
		r[t.row] = true
		if t.line2 != "" && t.row == 0 {
			r[1] = true
		}
		return r
	}
	for j := range ts {
		for k := j + 1; k < len(ts); k++ {
			a, b := ts[j], ts[k]
			if a.i >= b.i {
				return fmt.Sprintf("labels %q and %q are out of order", a.text, b.text)
			}
			ra, rb := rows(a), rows(b)
			if (ra[0] && rb[0] || ra[1] && rb[1]) && !clears(a, b, gap) {
				return fmt.Sprintf("labels %q and %q share a row and crowd", a.text, b.text)
			}
		}
	}
	return ""
}

// checkWrappedTicks asserts that p's x tick labels are inside the content
// box, clear each other by the label gap on each row, are spaced or one
// row only, and that their lowest line ends above the X label and the
// content box's bottom.
func checkWrappedTicks(t *testing.T, p *plan) {
	t.Helper()
	ft := p.fTick
	if msg := crowdedTicks(p.xTicks, math.Max(minLabelGap, ft)); msg != "" {
		t.Error(msg)
	}
	low := p.xTickY
	for _, tk := range p.xTicks {
		x0, x1 := tk.extent()
		if x0 < p.cl-0.01 || x1 > p.cr+0.01 {
			t.Errorf("label %q spans [%v, %v], outside [%v, %v]", tk.text, x0, x1, p.cl, p.cr)
		}
		for _, l := range []string{tk.text, tk.line2} {
			if w := textwidth.Width(l, ft); w > tk.w {
				t.Errorf("line %q is %v px wide, over its label's %v", l, w, tk.w)
			}
		}
		if tk.row == 1 && !p.xSpaced {
			t.Errorf("label %q is on the second row of labels that were not spaced", tk.text)
		}
		if tk.row == 1 || tk.line2 != "" {
			low = p.xTickY + ft + 2
		}
	}
	if low+0.25*ft > p.cb {
		t.Errorf("tick baseline %v runs past the content box's bottom %v", low, p.cb)
	}
	if p.xLabel != "" && low+0.25*ft > p.xLabelY-0.75*p.fAxis {
		t.Errorf("tick baseline %v runs into the X label at %v", low, p.xLabelY)
	}
}

func TestWrapLabels(t *testing.T) {
	isEnd := func(c string) bool { return strings.HasPrefix(c, "End ") }
	tests := []struct {
		name   string
		width  float64
		cats   Categories
		format func(string) string
		keep   func(string) bool
		want   []string // drawnTicks; nil: only check spacing
		spaced bool
	}{
		// Puckdelta's shot types at 366: without the option the 8 bands
		// thin to 4 (TestWrapLabelsFixPuckdelta); one-word labels have no
		// break, so they stagger, every label whole.
		{
			"shot types, narrow", 366, shotTypes, nil, nil,
			[]string{"Wrist", "^Snap", "Slap", "^Backhand", "Tip-in", "^Deflected", "Wrap-around", "^Poke"},
			true,
		},
		// At 640 with Tick 16 they stagger too, rather than truncating
		// "Back…", "Defle…" and "Wrap…".
		{
			"shot types, wide", 640, shotTypes, nil, nil,
			[]string{"Wrist", "^Snap", "Slap", "^Backhand", "Tip-in", "^Deflected", "Wrap-around", "^Poke"},
			true,
		},
		// Up to nine types, with an extra from upstream.
		{
			"nine shot types, narrow", 366, append(slices.Clone(shotTypes), "Bat"), nil, nil,
			[]string{"Wrist", "^Snap", "Slap", "^Backhand", "Tip-in", "^Deflected", "Wrap-around", "^Poke", "Bat"},
			true,
		},
		{
			"nine shot types, wide", 640, append(slices.Clone(shotTypes), "Bat"), nil, nil,
			[]string{"Wrist", "^Snap", "Slap", "^Backhand", "Tip-in", "^Deflected", "Wrap-around", "^Poke", "Bat"},
			true,
		},
		// The wide distance labels fit whole at 640: one row, as today.
		{"shot distances, wide", 640, shotDistances, nil, nil, []string(shotDistances), true},
		// At 366 the middle ones are wider than their step less the gap
		// and wrap after the en dash; the ends fit and stay whole.
		{
			"shot distances, narrow", 366, shotDistances, nil, nil,
			[]string{"0–10 ft", "10–/20 ft", "20–/30 ft", "30–/40 ft", "40–/60 ft", "60+ ft"},
			true,
		},
		{
			"eight distances, narrow", 366, distances8, nil, nil,
			[]string{"0–/10 ft", "10–/20 ft", "20–/30 ft", "30–/40 ft", "40–/50 ft", "50–/60 ft", "60–/70 ft", "70–/80 ft"},
			true,
		},
		// The narrow twin's short distance labels fit whole.
		{
			"short distances, narrow", 366,
			Categories{"0–10", "10–20", "20–30", "30–40", "40–60", "60+"},
			nil, nil,
			[]string{"0–10", "10–20", "20–30", "30–40", "40–60", "60+"},
			true,
		},
		// CategoryFormat's text is what wraps: keys "d0" to "d7".
		{"formatted", 366, Categories{"d0", "d1", "d2", "d3", "d4", "d5", "d6", "d7"}, func(c string) string {
			return distances8[c[1]-'0']
		}, nil, []string{"0–/10 ft", "10–/20 ft", "20–/30 ft", "30–/40 ft", "40–/50 ft", "50–/60 ft", "60–/70 ft", "70–/80 ft"}, true},
		// A blank band leaves a gap on its row: the rows follow the band
		// index, not the order of drawn labels.
		{"blank band", 366, shotTypes, func(c string) string {
			if c == "Slap" {
				return ""
			}
			return c
		}, nil, []string{"Wrist", "^Snap", "^Backhand", "Tip-in", "^Deflected", "Wrap-around", "^Poke"}, true},
		// Words wrap at the space whose lines are the most even, and only
		// labels wider than their step less the gap wrap.
		{
			"words", 366,
			Categories{"New York Rangers", "Utah Mammoth", "Winnipeg Jets", "Dallas Stars"},
			nil, nil,
			[]string{"New York/Rangers", "Utah/Mammoth", "Winnipeg/Jets", "Dallas Stars"},
			true,
		},
		// Too many bands for either: the goals of a game, thinned as
		// without the option (wrapped, so they are narrower), the period
		// ends kept.
		{"thinned, kept", 366, game(), nil, isEnd, nil, false},
		// Two kept labels that collide there: the later wins, and the
		// other kept labels are still drawn.
		{"thinned, kept collide", 366, game(), nil, func(c string) bool { return isEnd(c) || c == "P3 01:01" }, nil, false},
		{"thinned", 366, game(), nil, nil, nil, false},
		// Long labels with no break and no room on either row are
		// truncated to their step, as without the option.
		{"truncated", 480, longNames(6), nil, nil, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := puckChart(tt.width, tt.cats, true)
			c.X.CategoryFormat, c.X.KeepTick = tt.format, tt.keep
			p, err := newPlan(c)
			if err != nil {
				t.Fatal(err)
			}
			checkWrappedTicks(t, p)
			got := drawnTicks(p.xTicks)
			if tt.want != nil && !slices.Equal(got, tt.want) {
				t.Errorf("tick labels %q, want %q", got, tt.want)
			}
			if p.xSpaced != tt.spaced {
				t.Errorf("spaced %v, want %v", p.xSpaced, tt.spaced)
			}
			for _, l := range got {
				if strings.Contains(l, "…") != (tt.name == "truncated") {
					t.Errorf("label %q: truncated or not as it should be", l)
				}
			}
			switch tt.name {
			case "thinned, kept":
				for _, end := range []string{"End/P1", "End/P2", "End/P3"} {
					if !slices.Contains(got, end) {
						t.Errorf("labels %q lack kept %q", got, end)
					}
				}
				fallthrough
			case "thinned, kept collide":
				if tt.name == "thinned, kept collide" {
					for _, k := range []string{"End/P1", "P3/01:01", "End/P3"} {
						if !slices.Contains(got, k) {
							t.Errorf("labels %q lack kept %q", got, k)
						}
					}
					if slices.Contains(got, "End/P2") {
						t.Errorf("labels %q draw End P2, which collides with the later P3 01:01", got)
					}
				}
				fallthrough
			case "thinned":
				if len(got) >= len(tt.cats) || len(got) < 2 {
					t.Errorf("%d labels for %d bands: %q", len(got), len(tt.cats), got)
				}
				if !strings.Contains(strings.Join(got, " "), "/") {
					t.Errorf("thinned labels %q are not wrapped", got)
				}
			}
			checkTickChart(t, c)
		})
	}
}

// longNames returns n categories of one word each, too long for any band.
func longNames(n int) Categories {
	out := make(Categories, n)
	for i := range out {
		out[i] = strings.Repeat("Long", 10) + string(rune('A'+i))
	}
	return out
}

// TestWrapLabelsFixPuckdelta pins Puckdelta's symptoms without the option,
// which the cases of TestWrapLabels fix.
func TestWrapLabelsFixPuckdelta(t *testing.T) {
	for _, tc := range []struct {
		width float64
		cats  Categories
		want  []string
	}{
		{366, shotTypes, []string{"Wrist", "Slap", "Tip-in", "Wrap-around"}},
		{640, shotTypes, []string{"Wrist", "Snap", "Slap", "Back…", "Tip-in", "Defle…", "Wrap…", "Poke"}},
		{366, shotDistances, []string{"0–10 ft", "10–2…", "20–3…", "30–4…", "40–6…", "60+ ft"}},
		{366, distances8, []string{"0–10 ft", "20–30 ft", "40–50 ft", "60–70 ft"}},
	} {
		p, err := newPlan(puckChart(tc.width, tc.cats, false))
		if err != nil {
			t.Fatal(err)
		}
		if got := drawnTicks(p.xTicks); !slices.Equal(got, tc.want) {
			t.Errorf("at %v without WrapLabels: %q, want %q", tc.width, got, tc.want)
		}
	}
}

// The second row is kept whenever the option is set on a visible band
// axis, so the plot is the same height whatever the categories.
func TestWrapLabelsReserveARow(t *testing.T) {
	for _, width := range []float64{366, 640} {
		plain, err := newPlan(puckChart(width, Categories{"a", "b"}, false))
		if err != nil {
			t.Fatal(err)
		}
		row := plain.fTick + 2
		var plots [][4]float64
		for _, cats := range []Categories{{"a", "b"}, shotTypes, distances8} {
			p, err := newPlan(puckChart(width, cats, true))
			if err != nil {
				t.Fatal(err)
			}
			plots = append(plots, [4]float64{p.l, p.t, p.r, p.b})
			if p.b != plain.b-row || p.xTickY != plain.xTickY-row || p.xLabelY != plain.xLabelY {
				t.Errorf("at %v with %q: plot bottom %v, tick row %v, X label %v; want %v, %v, %v",
					width, cats, p.b, p.xTickY, p.xLabelY, plain.b-row, plain.xTickY-row, plain.xLabelY)
			}
		}
		for _, pl := range plots[1:] {
			if pl[1] != plots[0][1] || pl[3] != plots[0][3] {
				t.Errorf("at %v the plot moved with the categories: %v", width, plots)
			}
		}
	}
	// Labels that fit whole are drawn as without the option, a row higher
	// up the chart.
	a, b := puckChart(640, shotDistances, false), puckChart(640, shotDistances, true)
	pa, err := newPlan(a)
	if err != nil {
		t.Fatal(err)
	}
	pb, err := newPlan(b)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(pa.xTicks) != fmt.Sprint(pb.xTicks) {
		t.Errorf("labels that fit changed:\n%v\n%v", pa.xTicks, pb.xTicks)
	}
}

// Set where it does not apply (Y, a time or numeric X, a hidden X), the
// option changes no byte of any golden chart.
func TestWrapLabelsElsewhereIsIdentical(t *testing.T) {
	for _, gc := range goldenCases {
		t.Run(gc.name, func(t *testing.T) {
			want := mustRender(t, gc.chart())
			p, err := newPlan(gc.chart())
			if err != nil {
				t.Fatal(err)
			}
			variants := map[string]func(*Chart){
				"Y": func(c *Chart) { c.Y.WrapLabels = true },
			}
			if p.xk != xBand {
				variants["X"] = func(c *Chart) { c.X.WrapLabels = true }
			}
			for _, name := range []string{"X", "Y"} {
				set, ok := variants[name]
				if !ok {
					continue
				}
				c := gc.chart()
				set(c)
				if got := mustRender(t, c); !bytes.Equal(got, want) {
					t.Errorf("%s.WrapLabels changed the output", name)
				}
			}
			hidden, wrapped := gc.chart(), gc.chart()
			hidden.X.Hide, wrapped.X.Hide, wrapped.X.WrapLabels = true, true, true
			if a, b := mustRender(t, hidden), mustRender(t, wrapped); !bytes.Equal(a, b) {
				t.Error("X.WrapLabels changed the output with X.Hide")
			}
		})
	}
}

// A wrapped label is one text holding a tspan per line, each placed with
// x and y; a staggered label is one text a row lower.
func TestWrapLabelsMarkup(t *testing.T) {
	c := puckChart(366, shotDistances, true)
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	out := string(mustRender(t, c))
	tk := p.xTicks[1]
	x, y, y2 := svg.Num(tk.v), svg.Num(p.xTickY), svg.Num(p.xTickY+14)
	want := `<text class="hp-tick" x="` + x + `" y="` + y + `" text-anchor="middle" fill="currentColor" fill-opacity="0.7">` +
		`<tspan x="` + x + `" y="` + y + `">10–</tspan><tspan x="` + x + `" y="` + y2 + `">20 ft</tspan></text>`
	if !strings.Contains(out, want) {
		t.Errorf("output lacks\n%s\n%s", want, out)
	}
	// What a reader of the text content sees: the en dash stays.
	if texts := checkSVG(t, []byte(out)).texts; !slices.Contains(texts, "10–20 ft") {
		t.Errorf("no text reads %q: %q", "10–20 ft", texts)
	}

	c = puckChart(366, shotTypes, true)
	if p, err = newPlan(c); err != nil {
		t.Fatal(err)
	}
	out = string(mustRender(t, c))
	tk = p.xTicks[1]
	want = `<text class="hp-tick" x="` + svg.Num(tk.v) + `" y="` + svg.Num(p.xTickY+14) + `" text-anchor="middle" fill="currentColor" fill-opacity="0.7">Snap</text>`
	if !strings.Contains(out, want) {
		t.Errorf("output lacks\n%s\n%s", want, out)
	}
	if strings.Contains(out, "<tspan") {
		t.Error("staggered labels hold tspans")
	}
}

func TestWrapLabelsDeterministic(t *testing.T) {
	charts := []*Chart{puckChart(366, shotTypes, true), puckChart(366, distances8, true), puckChart(366, game(), true)}
	charts[2].X.KeepTick = func(c string) bool { return strings.HasPrefix(c, "End ") }
	for _, c := range charts {
		want := mustRender(t, c)
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if got, err := c.Render(); err != nil || !bytes.Equal(got, want) {
					t.Error("renders differ")
				}
			}()
		}
		wg.Wait()
	}
}

func TestSplitLabel(t *testing.T) {
	tests := []struct {
		in           string
		line1, line2 string // "" for no break
	}{
		{"10–20 ft", "10–", "20 ft"},
		{"0–10 ft", "0–", "10 ft"},
		{"60+ ft", "60+", "ft"},
		{"Wrap around", "Wrap", "around"},
		{"New York Rangers", "New York", "Rangers"},
		// Equal lines: the earliest break.
		{"a b c", "a", "b c"},
		// A run of spaces is one break, dropped whole; so are spaces
		// after a dash.
		{"Wrap   around", "Wrap", "around"},
		{"10–  20", "10–", "20"},
		// Hyphens and no-break spaces are not breaks (D2).
		{"Wrap-around", "", ""},
		{"Tip-in", "", ""},
		{"10 ft", "", ""},
		{"Backhand", "", ""},
		// No empty lines.
		{" lead", "", ""},
		{"trail ", "", ""},
		{"trail–", "", ""},
		{"trail– ", "", ""},
		{"–lead", "–", "lead"},
		{"", "", ""},
	}
	for _, tt := range tests {
		a, b, ok := splitLabel(tt.in, 12)
		if ok != (tt.line1 != "") || a != tt.line1 || b != tt.line2 {
			t.Errorf("splitLabel(%q) = %q, %q, %v; want %q, %q", tt.in, a, b, ok, tt.line1, tt.line2)
		}
	}
	// Ties go to the earliest break at every size, though the two
	// lines' widths are summed in different orders.
	for _, tt := range []struct{ in, line1, line2 string }{
		{"a b c", "a", "b c"},
		{"10 20 30", "10", "20 30"},
		{"ab cd ab", "ab", "cd ab"},
		{"0–1–2", "0–", "1–2"},
	} {
		for _, f := range []float64{4, 7.3, 11, 12, 13.37, 16, 23.9, 48, 96} {
			if a, b, _ := splitLabel(tt.in, f); a != tt.line1 || b != tt.line2 {
				t.Errorf("splitLabel(%q, %v) = %q, %q; want %q, %q", tt.in, f, a, b, tt.line1, tt.line2)
			}
		}
	}
	// A long label costs linear time: 100,000 words split in the middle.
	long := strings.Repeat("word ", 100_000) + "end"
	a, b, ok := splitLabel(long, 12)
	if !ok || math.Abs(float64(len(a)-len(b))) > 10 {
		t.Errorf("long label split into %d and %d bytes", len(a), len(b))
	}
}
