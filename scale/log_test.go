package scale

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

func TestLogMapInvert(t *testing.T) {
	s := NewLog(1, 1000, 300, 0)
	for _, tt := range []struct{ v, px float64 }{{1, 300}, {10, 200}, {100, 100}, {1000, 0}, {10000, -100}, {0.1, 400}} {
		if got := s.Map(tt.v); got != tt.px {
			t.Errorf("Map(%v) = %v, want %v", tt.v, got, tt.px)
		}
		if got := s.Invert(tt.px); math.Abs(got-tt.v) > 1e-9*tt.v {
			t.Errorf("Invert(%v) = %v, want %v", tt.px, got, tt.v)
		}
	}
	// The ends of the domain are exact both ways, whatever they are.
	s = NewLog(0.3, 7e5, 24.5, 788.25)
	if a, b := s.Map(0.3), s.Map(7e5); a != 24.5 || b != 788.25 {
		t.Errorf("Map of the ends = %v, %v", a, b)
	}
	if a, b := s.Invert(24.5), s.Invert(788.25); a != 0.3 || b != 7e5 {
		t.Errorf("Invert of the ends = %v, %v", a, b)
	}
	for _, v := range []float64{0, -1, math.Inf(-1), math.NaN()} {
		if got := s.Map(v); !math.IsNaN(got) {
			t.Errorf("Map(%v) = %v, want NaN", v, got)
		}
	}
	for _, d := range [][2]float64{{0, 10}, {-1, 10}, {10, 0}, {0, 0}} {
		bad := NewLog(d[0], d[1], 0, 100)
		if got := bad.Map(5); !math.IsNaN(got) {
			t.Errorf("Map on %v = %v, want NaN", d, got)
		}
		if got := bad.Invert(5); !math.IsNaN(got) {
			t.Errorf("Invert on %v = %v, want NaN", d, got)
		}
		if got := bad.Ticks(5); got != nil {
			t.Errorf("Ticks on %v = %v, want none", d, got)
		}
		if got := bad.Nice().Domain; got != d {
			t.Errorf("Nice of %v = %v", d, got)
		}
	}
	if got := NewLog(5, 5, 0, 100).Map(7); got != 50 {
		t.Errorf("degenerate Map = %v, want 50", got)
	}
	if got := NewLog(1, 100, 7, 7).Invert(7); math.Abs(got-10) > 1e-12 {
		t.Errorf("empty range Invert = %v, want 10", got)
	}
	c := NewLog(1, 100, 0, 200)
	c.Clamp = true
	if a, b := c.Map(0.01), c.Map(1e9); a != 0 || b != 200 {
		t.Errorf("clamped Map = %v, %v", a, b)
	}
	if a, b := c.Invert(-50), c.Invert(500); a != 1 || b != 100 {
		t.Errorf("clamped Invert = %v, %v", a, b)
	}
}

func TestLogNice(t *testing.T) {
	for _, tt := range []struct{ in, want [2]float64 }{
		{[2]float64{120, 480}, [2]float64{100, 500}},
		{[2]float64{480, 120}, [2]float64{500, 100}},
		{[2]float64{1, 1000}, [2]float64{1, 1000}},
		{[2]float64{0.1, 0.3}, [2]float64{0.1, 0.5}},
		{[2]float64{0.00021, 6e7}, [2]float64{0.0002, 1e8}},
		{[2]float64{999.9999, 1000.0001}, [2]float64{500, 2000}},
		{[2]float64{42, 42}, [2]float64{20, 50}},
		{[2]float64{5e-324, 1}, [2]float64{5e-324, 1}},
		{[2]float64{1, math.MaxFloat64}, [2]float64{1, math.MaxFloat64}},
		{[2]float64{math.NaN(), 1}, [2]float64{math.NaN(), 1}},
	} {
		got := NewLog(tt.in[0], tt.in[1], 0, 1).Nice().Domain
		if fmt.Sprint(got) != fmt.Sprint(tt.want) {
			t.Errorf("Nice(%v) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestLogTicks(t *testing.T) {
	for _, tt := range []struct {
		d0, d1 float64
		count  int
		want   []float64
		labels string
	}{
		// Less than a decade: the linear ticks.
		{100, 500, 5, []float64{100, 200, 300, 400, 500}, "[100 200 300 400 500]"},
		{1200, 1800, 3, []float64{1200, 1400, 1600, 1800}, "[1,200 1,400 1,600 1,800]"},
		// One to three decades: 1, 2 and 5 per decade.
		{1, 10, 5, []float64{1, 2, 5, 10}, "[1 2 5 10]"},
		{1, 1000, 5, []float64{1, 2, 5, 10, 20, 50, 100, 200, 500, 1000}, "[1 2 5 10 20 50 100 200 500 1K]"},
		{0.002, 2, 5, []float64{0.002, 0.005, 0.01, 0.02, 0.05, 0.1, 0.2, 0.5, 1, 2}, "[0.002 0.005 0.01 0.02 0.05 0.1 0.2 0.5 1 2]"},
		{1000, 1, 5, []float64{1000, 500, 200, 100, 50, 20, 10, 5, 2, 1}, "[1K 500 200 100 50 20 10 5 2 1]"},
		// Too many for count: the powers of ten.
		{1, 1000, 4, []float64{1, 10, 100, 1000}, "[1 10 100 1K]"},
		// One power of ten only: the multiples, thinned.
		{20, 500, 2, []float64{20, 100, 500}, "[20 100 500]"},
		{20, 500, 1, []float64{20, 200}, "[20 200]"},
		// Beyond three decades: powers of ten, every k-th.
		{1, 1e4, 5, []float64{1, 10, 100, 1e3, 1e4}, "[1 10 100 1K 10K]"},
		{1, 1e6, 5, []float64{1, 10, 100, 1e3, 1e4, 1e5, 1e6}, "[1 10 100 1K 10K 100K 1M]"},
		{1, 1e6, 3, []float64{1, 100, 1e4, 1e6}, "[1 100 10K 1M]"},
		{10, 1e6, 3, []float64{100, 1e4, 1e6}, "[100 10K 1M]"},
		{1e-3, 1e3, 2, []float64{0.01, 1, 100}, "[0.01 1 100]"},
		{1e-6, 1e18, 3, []float64{1e-6, 1, 1e6, 1e12, 1e18}, "[1×10⁻⁶ 1 1M 1T 1×10¹⁸]"},
		{1e-300, 1e300, 1, []float64{1e-300, 1e100}, "[1×10⁻³⁰⁰ 1×10¹⁰⁰]"},
		{7, 7, 5, []float64{7}, "[7]"},
		{1, 1000, 0, nil, "[]"},
		{math.NaN(), 1000, 5, nil, "[]"},
		{1, math.Inf(1), 5, nil, "[]"},
	} {
		s := NewLog(tt.d0, tt.d1, 0, 1)
		got := s.Ticks(tt.count)
		if !slices.Equal(got, tt.want) {
			t.Errorf("Ticks(%d) on [%v, %v] = %v, want %v", tt.count, tt.d0, tt.d1, got, tt.want)
		}
		f := s.TickFormat(tt.count)
		labels := make([]string, len(got))
		for i, v := range got {
			labels[i] = f(v)
		}
		if fmt.Sprint(labels) != tt.labels {
			t.Errorf("labels on [%v, %v] = %v, want %v", tt.d0, tt.d1, labels, tt.labels)
		}
	}
	f := NewLog(1, 1000, 0, 1).TickFormat(5)
	for v, want := range map[float64]string{0: "0", 1234: "1.234K", 12.5: "12.5", -20: "−20", 2.5e-7: "2.5×10⁻⁷"} {
		if got := f(v); got != want {
			t.Errorf("format(%v) = %q, want %q", v, got, want)
		}
	}
}

// TestLog10Exact: the logarithm of every power of ten is its exponent, so
// a decade never shifts a tick by a rounding (math.Log10(0.1) is not −1).
func TestLog10Exact(t *testing.T) {
	for e := -307; e <= 308; e++ {
		if got := log10(decimal(1, e)); got != float64(e) {
			t.Errorf("log10(1e%d) = %v", e, got)
		}
	}
	// Subnormal numbers are not exact powers of ten, but their logarithms
	// are close, on every platform.
	for e := -323; e < -307; e++ {
		if got := log10(decimal(1, e)); math.Abs(got-float64(e)) > 0.01 {
			t.Errorf("log10(1e%d) = %v", e, got)
		}
	}
}

// FuzzLog checks Nice and Ticks over any positive domain: the nice domain
// is positive, finite and holds the original one; ticks are inside the
// domain, strictly ordered, few, labeled apart, and at least two over a
// decade or more; and Map keeps the ends exact and the order.
func FuzzLog(f *testing.F) {
	f.Add(120.0, 480.0, 5)
	f.Add(1.0, 1e6, 3)
	f.Add(5e-324, math.MaxFloat64, 1)
	f.Add(20.0, 500.0, 1)
	f.Add(1000.0, 0.1, 7)
	f.Fuzz(func(t *testing.T, d0, d1 float64, count int) {
		if !(d0 > 0 && d1 > 0) || !finite(d0) || !finite(d1) {
			return
		}
		count = 1 + int(uint(count)%200)
		s := NewLog(d0, d1, 300, 10)
		n := s.Nice()
		lo, hi := math.Min(d0, d1), math.Max(d0, d1)
		nlo, nhi := math.Min(n.Domain[0], n.Domain[1]), math.Max(n.Domain[0], n.Domain[1])
		if !(nlo > 0 && nlo <= lo && nhi >= hi) || !finite(nhi) {
			t.Fatalf("Nice(%v, %v) = %v", d0, d1, n.Domain)
		}
		if nlo < lo/2.6 || nhi/2.6 > hi {
			t.Fatalf("Nice(%v, %v) = %v reaches too far", d0, d1, n.Domain)
		}
		if again := n.Nice(); again.Domain != n.Domain {
			t.Fatalf("Nice(%v) = %v, not itself", n.Domain, again.Domain)
		}
		for _, s := range []Log{s, n} {
			if d := s.Domain; math.Abs(d[1]-d[0]) < 1e-9*math.Max(d[0], d[1]) {
				continue // float noise, where Ticks repeats values
			}
			if s.Map(s.Domain[0]) != 300 || s.Map(s.Domain[1]) != 10 {
				t.Fatalf("Map on %v does not reach its range", s.Domain)
			}
			ticks := s.Ticks(count)
			if len(ticks) > max(2*count+2, 4) {
				t.Fatalf("Ticks(%d) on %v: %d ticks", count, s.Domain, len(ticks))
			}
			if !s.withinDecade() && len(ticks) < 2 {
				t.Fatalf("Ticks(%d) on %v = %v", count, s.Domain, ticks)
			}
			format := s.TickFormat(count)
			for i, v := range ticks {
				if v < math.Min(s.Domain[0], s.Domain[1]) || v > math.Max(s.Domain[0], s.Domain[1]) {
					t.Fatalf("Ticks(%d) on %v: %v is outside", count, s.Domain, v)
				}
				if i == 0 {
					continue
				}
				if (v > ticks[i-1]) != (s.Domain[1] > s.Domain[0]) || v == ticks[i-1] {
					t.Fatalf("Ticks(%d) on %v out of order: %v", count, s.Domain, ticks)
				}
				if !s.withinDecade() && format(v) == format(ticks[i-1]) {
					t.Fatalf("Ticks(%d) on %v: %v and %v both read %q", count, s.Domain, ticks[i-1], v, format(v))
				}
			}
		}
	})
}
