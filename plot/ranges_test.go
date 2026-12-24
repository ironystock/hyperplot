package plot

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

// TestRangeErrors holds what checkRanges refuses, for both marks that take
// ranges, and what each says.
func TestRangeErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		rs   []Range
		want string // after the mark's description
	}{
		{"six", []Range{{1, ""}, {2, ""}, {3, ""}, {4, ""}, {5, ""}, {6, ""}}, "6 ranges; at most 5 can be told apart (3 is usual)"},
		{"out of order", []Range{{5, ""}, {4, ""}}, "range 2 ends at 4, not above range 1's 5"},
		{"no width", []Range{{4, ""}, {4, ""}, {5, ""}}, "range 2 ends at 4, not above range 1's 4"},
		{"NaN", []Range{{nan, ""}}, "range 1's To is not finite"},
		{"infinite", []Range{{1, ""}, {math.Inf(1), ""}}, "range 2's To is not finite"},
		{"beyond the limit", []Range{{2e300, ""}}, "range 1's To is not finite"},
	} {
		for _, m := range []struct {
			desc string
			mark Mark
		}{
			{`hyperplot: mark 0 (Bullet "b"): `, Bullet{Name: "b", X: regions, Y: []float64{1, 2, 3}, Ranges: tc.rs}},
			{`hyperplot: mark 0 (Gauge "g"): `, Gauge{Name: "g", Value: 1, Max: 10, Target: nan, Ranges: tc.rs}},
		} {
			_, err := (&Chart{Marks: []Mark{m.mark}}).Render()
			if err == nil || err.Error() != m.desc+tc.want {
				t.Errorf("%s: error %v\nwant %s", tc.name, err, m.desc+tc.want)
			}
		}
	}
}

// TestRangeText reads values in, on the ends of, between and outside
// ranges with and without labels: ranges touch, an end belongs to the range
// it ends, and a bound below zero keeps its minus out of the dash.
func TestRangeText(t *testing.T) {
	p := &plan{c: &Chart{}, yUnit: " K"}
	labeled := []Range{{150, "Poor"}, {225, ""}, {300, "Good"}}
	below := []Range{{-20, ""}, {-10, ""}, {0, ""}, {5, ""}}
	for _, tc := range []struct {
		rs   []Range
		v    float64
		from float64
		want string
	}{
		{labeled, -1e9, nan, "Poor"},
		{labeled, 150, nan, "Poor"},
		{labeled, 150.001, nan, "150–225 K"},
		{labeled, 225, nan, "150–225 K"},
		{labeled, 300, nan, "Good"},
		{labeled, 300.5, nan, "above Good"},
		{below, -20, nan, "up to −20 K"},
		{below, -20, -40, "−40 to −20 K"},
		{below, -15, nan, "−20 to −10 K"},
		{below, 0, nan, "−10 to 0 K"},
		{below, 1, nan, "0–5 K"},
		{below, 6, nan, "above 5 K"},
	} {
		if got := p.rangeText(tc.rs, rangeAt(tc.rs, tc.v), tc.from); got != tc.want {
			t.Errorf("%v from %v: %q, want %q", tc.v, tc.from, got, tc.want)
		}
	}
}

// TestRangeContrast measures what a bar or a gauge's arc stands on. The
// shades are washes of the text ink, so a bar on the darkest loses some of
// the contrast it has with the surface (WCAG 1.4.11 asks 3:1, which half
// of the default light palette's slots do not reach on the surface
// either), and neighboring shades differ by about 1.1:1, which nothing may
// rest on: the lines that end the ranges and the targets do reach 3:1 on
// every shade, and the legend and the reading name each range. The shades
// lie on the surface alone: a gauge's track stops where its ranges are
// (TestGaugeTrack).
func TestRangeContrast(t *testing.T) {
	for n, ops := range rangeOpacity {
		if len(ops) != n {
			t.Errorf("%d shades for %d ranges", len(ops), n)
		}
	}
	mix := func(over, under [3]float64, a float64) (c [3]float64) {
		for i := range c {
			c[i] = under[i]*(1-a) + over[i]*a
		}
		return c
	}
	// What slot 1 and the worst slot measure on the darkest shade, rounded
	// down. Slot 1 of the default theme, a bullet's usual color, reaches
	// 3:1 there; the Trace theme's in light does not. Never lower one to
	// make a palette or a shade pass.
	floors := map[string][2]float64{
		"default light": {3.08, 1.53}, "default dark": {3.46, 3.2}, "trace light": {2.31, 2.28}, "trace dark": {9.36, 2.11},
	}
	// The same against the outline in the surface color that a bullet's bar
	// has, and a gauge's arc does not: slot 1 reaches 3:1 in every palette.
	outlined := map[string][2]float64{
		"default light": {4.12, 2.04}, "default dark": {5.11, 4.74}, "trace light": {3.1, 3.05}, "trace dark": {13.65, 3.08},
	}
	for _, pl := range palettes() {
		name := pl.theme + " " + pl.mode
		surface, text, muted := hexRGB(t, pl.p.Surface), hexRGB(t, pl.p.Text), hexRGB(t, pl.p.TextMuted)
		for n := 1; n <= maxRanges; n++ {
			prev, last := [3]float64{}, 0.0
			for i, op := range rangeOpacity[n] {
				a, err := strconv.ParseFloat(op, 64)
				if err != nil || i > 0 && a >= last {
					t.Fatalf("%d ranges: opacity %q after %v", n, op, last)
				}
				shade := mix(text, surface, a)
				if i > 0 {
					if r := contrastRatio(prev, shade); r < 1.02 {
						t.Errorf("%s, %d ranges: shades %d and %d differ by %.3f:1", name, n, i, i+1, r)
					}
				}
				if r := contrastRatio(text, shade); r < 4.5 {
					t.Errorf("%s: a target on the shade %s has %.2f:1", name, op, r)
				}
				if r := contrastRatio(muted, shade); r < 3 {
					t.Errorf("%s: a range's end on the shade %s has %.2f:1", name, op, r)
				}
				prev, last = shade, a
			}
		}
		darkest := mix(text, surface, 0.14)
		least, first := math.Inf(1), 0.0
		edgeLeast, edgeFirst := math.Inf(1), contrastRatio(hexRGB(t, pl.p.Series[0]), surface)
		for i, s := range pl.p.Series {
			edgeLeast = math.Min(edgeLeast, contrastRatio(hexRGB(t, s), surface))
			r := contrastRatio(hexRGB(t, s), darkest)
			if i == 0 {
				first = r
			}
			least = math.Min(least, r)
		}
		neighbors := contrastRatio(mix(text, surface, 0.14), mix(text, surface, 0.09))
		t.Logf("%-13s bar on the darkest shade: slot 1 %.2f:1, least %.2f:1; shades of 3: %.2f, %.2f, %.2f to the surface",
			name, first, least, neighbors, contrastRatio(mix(text, surface, 0.09), mix(text, surface, 0.05)), contrastRatio(mix(text, surface, 0.05), surface))
		if first < floors[name][0] || least < floors[name][1] {
			t.Errorf("%s: slot 1 and the worst slot have %.2f:1 and %.2f:1 on the darkest shade, below the floors %v", name, first, least, floors[name])
		}
		t.Logf("%-13s bar on its outline: slot 1 %.2f:1, least %.2f:1", name, edgeFirst, edgeLeast)
		if edgeFirst < outlined[name][0] || edgeLeast < outlined[name][1] {
			t.Errorf("%s: slot 1 and the worst slot have %.2f:1 and %.2f:1 on the bar's outline, below the floors %v", name, edgeFirst, edgeLeast, outlined[name])
		}
	}
	css := DefaultTheme().CSS()
	for _, want := range []string{
		".hp-range,.hp-target,.hp-gauge-track{color:var(--hp-text)}",
		".hp-range-edge{stroke:var(--hp-text-muted);stroke-opacity:1}",
		".hp .hp-gauge-label{fill:var(--hp-text)}",
		".hp .hp-bullet{stroke:var(--hp-surface);stroke-width:2px;paint-order:stroke}",
		".hp .hp-bullet{stroke:Canvas}",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("the stylesheet lacks %s", want)
		}
	}
}
