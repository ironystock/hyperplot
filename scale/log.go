package scale

import (
	"math"
	"strconv"
)

// Log is a continuous scale that maps a positive numeric domain onto a
// numeric range through base-10 logarithms, so that equal ratios span
// equal distances: for heavy-tailed data such as latency percentiles. A
// value at or below zero has no place on it. Construct one with [NewLog].
type Log struct {
	// Domain is the input interval [d0, d1]. Both ends must be positive;
	// d0 may be greater than d1.
	Domain [2]float64
	// Range is the output interval [r0, r1], usually pixels. For a
	// vertical axis this is typically [bottom, top] so larger values are
	// drawn higher.
	Range [2]float64
	// Clamp restricts Map's output to the Range.
	Clamp bool
}

// NewLog returns a Log scale mapping [d0, d1] onto [r0, r1].
func NewLog(d0, d1, r0, r1 float64) Log {
	return Log{Domain: [2]float64{d0, d1}, Range: [2]float64{r0, r1}}
}

// Map converts a domain value to a range value:
//
//	r0 + (log10 v − log10 d0) / (log10 d1 − log10 d0) · (r1 − r0)
//
// It returns NaN for a value at or below zero, and for every value when an
// end of the domain is not positive. A degenerate domain (d0 == d1) maps
// every positive value to the midpoint of the range.
func (s Log) Map(v float64) float64 {
	d0, d1 := s.Domain[0], s.Domain[1]
	r0, r1 := s.Range[0], s.Range[1]
	if !(v > 0 && d0 > 0 && d1 > 0) { // also rejects NaN
		return math.NaN()
	}
	if d0 == d1 {
		return (r0 + r1) / 2
	}
	l0 := log10(d0)
	t := (log10(v) - l0) / (log10(d1) - l0)
	if s.Clamp {
		t = math.Max(0, math.Min(1, t))
	}
	return r0 + float64(t*(r1-r0)) // no FMA; see Linear.Map
}

// Invert converts a range value back to a domain value. The ends of the
// range give the ends of the domain exactly.
func (s Log) Invert(px float64) float64 {
	d0, d1 := s.Domain[0], s.Domain[1]
	r0, r1 := s.Range[0], s.Range[1]
	if !(d0 > 0 && d1 > 0) {
		return math.NaN()
	}
	l0, l1 := log10(d0), log10(d1)
	if r0 == r1 {
		return math.Pow(10, (l0+l1)/2)
	}
	t := (px - r0) / (r1 - r0)
	if s.Clamp {
		t = math.Max(0, math.Min(1, t))
	}
	switch t {
	case 0:
		return d0
	case 1:
		return d1
	}
	return math.Pow(10, l0+float64(t*(l1-l0)))
}

// Nice returns a copy of the scale whose domain is extended outward to
// 1, 2 or 5 times a power of ten: 120 to 480 becomes 100 to 500. A domain
// with an end that is not positive and finite is returned as it is, and so
// is an end that has no such number beyond it in float64's range.
func (s Log) Nice() Log {
	d0, d1 := s.Domain[0], s.Domain[1]
	if !(d0 > 0 && d1 > 0) || !finite(d0) || !finite(d1) {
		return s
	}
	if d0 <= d1 {
		s.Domain = [2]float64{floor125(d0), ceil125(d1)}
	} else {
		s.Domain = [2]float64{ceil125(d0), floor125(d1)}
	}
	return s
}

// Ticks returns roughly count human-friendly values inside the domain, in
// its order:
//
//   - over less than a decade, the evenly spaced ticks of [Ticks];
//   - over one to three decades, 1, 2 and 5 times each power of ten, when
//     they number at most twice count;
//   - otherwise the powers of ten, every k-th of them for the smallest k
//     that leaves at most one and a half times count steps between them.
//
// Where the powers of ten would leave fewer than two ticks over a decade
// or more, it thins the 1, 2 and 5 multiples instead. It returns nil when
// count <= 0 or an end of the domain is not positive and finite.
func (s Log) Ticks(count int) []float64 {
	lo, hi := s.Domain[0], s.Domain[1]
	if count <= 0 || !(lo > 0 && hi > 0) || !finite(lo) || !finite(hi) {
		return nil
	}
	reverse := hi < lo
	if reverse {
		lo, hi = hi, lo
	}
	var ticks []float64
	switch d := log10(hi) - log10(lo); {
	case s.withinDecade():
		return Ticks(s.Domain[0], s.Domain[1], count)
	case d <= 3+decadeTolerance:
		ticks = multiples125(lo, hi)
		if len(ticks) <= 2*count {
			break
		}
		if p := powersOfTen(lo, hi, count); len(p) >= 2 {
			ticks = p
			break
		}
		// 20 to 500 holds one power of ten: every k-th multiple.
		k := min((len(ticks)+2*count-1)/(2*count), len(ticks)-1)
		thin := ticks[:0]
		for i := 0; i < len(ticks); i += k {
			thin = append(thin, ticks[i])
		}
		ticks = thin
	default:
		ticks = powersOfTen(lo, hi, count)
	}
	if reverse {
		for i, j := 0, len(ticks)-1; i < j; i, j = i+1, j-1 {
			ticks[i], ticks[j] = ticks[j], ticks[i]
		}
	}
	return ticks
}

// TickFormat returns a formatter for the values Ticks(count) returns. Over
// a decade or more each value takes its own compact form (1, 10, 1K,
// 10K), since no single suffix suits ticks of such different sizes: 0.001
// to 10K. Values from 1e15 up or under 1e-4 are in scientific notation.
// Over less than a decade it is [TickFormat] of the ticks.
func (s Log) TickFormat(count int) func(float64) string {
	if s.withinDecade() {
		return TickFormat(s.Ticks(count))
	}
	return func(v float64) string {
		a := math.Abs(v)
		switch {
		case a == 0 || !finite(v):
			return FormatNumber(v, 0)
		case a >= exponentAbove || a < exponentBelow:
			d, _ := fewestDecimals([]float64{v}, math.Pow10(int(math.Floor(log10(a)))), math.Inf(1))
			return FormatExponent(v, d)
		}
		div, _ := compactUnit(a)
		d, _ := fewestDecimals([]float64{v}, div, math.Inf(1))
		return FormatCompact(v, d)
	}
}

// decadeTolerance is how far, in decades, a domain may fall short of a
// whole number of them and still count as that many: 0.002 to 2 is three
// decades although its logarithms do not subtract to exactly 3.
const decadeTolerance = 1e-9

// withinDecade reports whether the domain spans less than a decade.
func (s Log) withinDecade() bool {
	return math.Abs(log10(s.Domain[1])-log10(s.Domain[0])) < 1-decadeTolerance
}

// log10 is math.Log10, exact at powers of ten (math.Log10(0.1) is not −1)
// and right for subnormal numbers, which the assembly math.Log of some
// platforms reads as about 1e-308.
func log10(v float64) float64 {
	var l float64
	if v < 1e-290 {
		l = math.Log10(v*1e100) - 100
	} else {
		l = math.Log10(v)
	}
	if r := math.Round(l); l != r && math.Abs(l-r) < 1e-9 && v == decimal(1, int(r)) {
		return r
	}
	return l
}

// decimal returns the float64 nearest m·10^e: 0 or +Inf where it is out of
// range. Multiplying by a power of ten would round twice.
func decimal(m, e int) float64 {
	v, _ := strconv.ParseFloat(strconv.Itoa(m)+"e"+strconv.Itoa(e), 64)
	return v
}

// floor125 returns the largest of 1, 2 and 5 times a power of ten at or
// below v, or v itself when float64 has none. v must be positive and
// finite.
func floor125(v float64) float64 {
	// One decade up first: a logarithm just below a whole number may round.
	for e := int(math.Floor(log10(v))) + 1; ; e-- {
		for _, m := range [3]int{5, 2, 1} {
			switch d := decimal(m, e); {
			case d == 0:
				return v
			case d <= v:
				return d
			}
		}
	}
}

// ceil125 returns the smallest of 1, 2 and 5 times a power of ten at or
// above v, or v itself when float64 has none. v must be positive and
// finite.
func ceil125(v float64) float64 {
	for e := int(math.Floor(log10(v))) - 1; ; e++ {
		for _, m := range [3]int{1, 2, 5} {
			switch d := decimal(m, e); {
			case math.IsInf(d, 1):
				return v
			case d >= v:
				return d
			}
		}
	}
}

// multiples125 returns 1, 2 and 5 times each power of ten inside
// [lo, hi], in ascending order.
func multiples125(lo, hi float64) []float64 {
	var out []float64
	for e := int(math.Floor(log10(lo))) - 1; e <= int(math.Floor(log10(hi)))+1; e++ {
		for _, m := range [3]int{1, 2, 5} {
			if d := decimal(m, e); d >= lo && d <= hi {
				out = append(out, d)
			}
		}
	}
	return out
}

// powersOfTen returns the powers of ten inside [lo, hi] in ascending
// order: all m of them when they are at most 1.5·count steps, otherwise
// those whose exponent is a multiple of k, the smallest whole number that
// leaves at most 1.5·count steps between the first and the last (but at
// most m − 1), or, when only one is, every k-th from the lowest. Exponents that are
// multiples of k keep the same ticks while the domain moves.
func powersOfTen(lo, hi float64, count int) []float64 {
	first, last := int(math.Floor(log10(lo)))-1, int(math.Floor(log10(hi)))+1
	for first <= last && decimal(1, first) < lo {
		first++
	}
	for last >= first && decimal(1, last) > hi {
		last--
	}
	m := last - first + 1
	if m <= 0 {
		return nil
	}
	k := max(1, min((2*(m-1)+3*count-1)/(3*count), m-1))
	start := first + floorMod(-first, k)
	if start+k > last {
		start = first
	}
	out := make([]float64, 0, m/k+1)
	for e := start; e <= last; e += k {
		out = append(out, decimal(1, e))
	}
	return out
}
