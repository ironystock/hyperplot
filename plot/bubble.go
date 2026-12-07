package plot

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/scale"
)

// Bubbles (wave W4, docs/design/new-marks.md §5.4): a Dot with Size draws
// each point as a circle whose area follows its size, on one scale shared
// by every sized Dot of the chart (Chart.Bubble).

const (
	defaultBubbleRadius = 20
	minBubbleRadius     = 1
	maxBubbleRadius     = 1000
	// bubbleOpacity is a bubble's fill opacity, so that overlapping
	// bubbles stay readable.
	bubbleOpacity = "0.55"
	// defaultSizeLabel names the size when Bubble.Label is empty.
	defaultSizeLabel = "Size"
)

// checkBubble validates Chart.Bubble and returns the radius of a bubble of
// size Max: Radius, or the default for 0. It checks the scale whether or
// not a Dot has Size.
func checkBubble(b BubbleScale) (float64, error) {
	if m := b.Max; m != 0 && !(m > 0 && !math.IsInf(m, 1)) { // also rejects NaN
		return 0, fmt.Errorf("hyperplot: Bubble.Max %v is not a positive finite number", m)
	}
	switch r := b.Radius; {
	case r == 0:
		return defaultBubbleRadius, nil
	case r >= minBubbleRadius && r <= maxBubbleRadius: // also rejects NaN
		return r, nil
	default:
		return 0, fmt.Errorf("hyperplot: Bubble.Radius %v is out of range (%d to %d)", r, minBubbleRadius, maxBubbleRadius)
	}
}

// sizeLabel returns the size's part label: Bubble.Label with invalid
// UTF-8 replaced and the characters XML 1.0 cannot carry dropped, as the
// markup drops them, so that the table's data-hp-part reads exactly the
// label the payload's values hold; "Size" when that leaves it empty, so a
// label never turns into the unlabelled part.
func sizeLabel(label string) string {
	label = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' || r >= 0x20 && r <= 0xD7FF || r >= 0xE000 && r <= 0xFFFD || r >= 0x10000 {
			return r
		}
		return -1
	}, validText(label))
	if label == "" {
		return defaultSizeLabel
	}
	return label
}

// missingSize reports whether point i of a Dot is a bubble whose size is
// missing (see validSize): false for a plain dot.
func (s *series) missingSize(i int) bool {
	return i < len(s.size) && !validSize(s.size[i]) // nil: no point is in range
}

// validSize reports whether a bubble of size v can be drawn: v is a valid
// number (see valid) and not negative. A point with any other size is
// missing, as a point with a missing y is.
func validSize(v float64) bool { return valid(v) && v >= 0 }

// bubbleMax returns the size drawn at the full radius: Bubble.Max, or when
// that is 0 the largest size drawn across every sized Dot (points outside
// a fixed x domain included, since they are drawn, clipped). It is 0 when
// every drawn size is 0, or nothing is drawn. It needs the edges
// (computeEdges), not the layout.
func (p *plan) bubbleMax() float64 {
	if m := p.c.Bubble.Max; m > 0 {
		return m
	}
	m := 0.0
	for _, s := range p.series {
		if s.size == nil {
			continue
		}
		for i, hi := range s.hi {
			if !math.IsNaN(hi) {
				m = math.Max(m, s.size[i]) // valid: a missing size makes hi NaN
			}
		}
	}
	return m
}

// bubbleCap returns the largest radius a bubble is drawn with: a quarter
// of the plot's shorter side.
func (p *plan) bubbleCap() float64 { return math.Min(p.r-p.l, p.b-p.t) / 4 }

// bubbleRadius returns the radius of a bubble of size v on the chart's
// scale in the current plot, and whether it was held to bubbleCap. With a
// largest size of 0 every radius is 0.
func (p *plan) bubbleRadius(v float64) (r float64, capped bool) {
	if p.bubMax <= 0 || v <= 0 { // v ≤ 0: a size of 0 (or −0) is r 0
		return 0, false
	}
	r = p.bubR * math.Sqrt(v/p.bubMax)
	if lim := p.bubbleCap(); r > lim {
		return lim, true
	}
	return r, false
}

// bubbleRadii sets the radius of every drawn bubble for the current plot
// box, NaN for points that are not drawn, and returns the largest.
func (p *plan) bubbleRadii() float64 {
	largest := 0.0
	for _, s := range p.series {
		if s.size == nil {
			continue
		}
		s.rad = make([]float64, len(s.y))
		for i := range s.rad {
			s.rad[i] = math.NaN()
			if !math.IsNaN(s.pyHi[i]) {
				s.rad[i], _ = p.bubbleRadius(s.size[i])
				largest = math.Max(largest, s.rad[i])
			}
		}
	}
	return largest
}

// layoutAll lays the chart out. A chart with bubbles is laid out twice
// (the pinned padding of docs/DESIGN.md, "Bubble padding"): first with
// the unpadded automatic domains, to find the plot box and in it the
// largest bubble radius R (held to a quarter of the plot's shorter side);
// then, when R > 0, with each end of every automatic y domain and every
// automatic time or linear x domain moved out by span·R/(P−2R), where P
// is the plot's length along that axis. Rounding a linear domain to
// whole ticks follows, in the second pass, as for any automatic domain.
// The final radii are those of the final plot box.
func (p *plan) layoutAll() {
	if !p.sized {
		p.layout()
		return
	}
	pre := *p
	p.layout()
	R := p.bubbleRadii()
	if R <= 0 {
		return
	}
	var padY, padX float64
	var padT xGap
	if d := p.c.Y.Domain; d[0] == d[1] {
		lo, hi, _ := p.yDomain()
		padY = bubblePad(hi-lo, R, p.b-p.t)
	}
	switch p.xk {
	case xLinear:
		if d := p.c.X.Domain; d[0] == d[1] {
			lo, hi, _ := p.xDomain()
			padX = bubblePad(hi-lo, R, p.r-p.l)
		}
	case xTime:
		if d := p.c.X.TimeDomain; d[0].IsZero() || d[1].IsZero() {
			t0, t1 := p.timeDomain()
			padT = bubbleTimePad(gapBetween(t0, t1), R, p.r-p.l)
		}
	}
	if padY == 0 && padX == 0 && padT == (xGap{}) {
		return
	}
	*p = pre
	p.padY, p.padX, p.padT = padY, padX, padT
	p.layout()
	p.bubbleRadii()
}

// bubblePad returns how far each end of an automatic linear domain of
// width span moves out so that a bubble of radius r px fits inside a plot
// length px long: span·r/(length−2r), evaluated left to right in float64
// (the pinned formula's span·R/(P−2R)). length−2r is at least length/2,
// since r is at most a quarter of the plot's shorter side.
func bubblePad(span, r, length float64) float64 {
	pad := span * r / (length - 2*r)
	if !valid(pad) || pad < 0 {
		return 0
	}
	return pad
}

// bubbleTimePad is bubblePad on a time axis: the span is a duration, and
// the pad is span·r/(length−2r) rounded down to the nanosecond, computed
// exactly (the span may exceed a time.Duration; length−2r is a float64).
func bubbleTimePad(span xGap, r, length float64) xGap {
	const prec = 256
	ns := new(big.Int).Mul(big.NewInt(span.sec), big.NewInt(1e9))
	ns.Add(ns, big.NewInt(span.ns))
	v := new(big.Float).SetPrec(prec).SetInt(ns)
	v.Mul(v, new(big.Float).SetPrec(prec).SetFloat64(r))
	den := length - 2*r
	if !(den > 0) || math.IsInf(den, 0) {
		return xGap{}
	}
	v.Quo(v, new(big.Float).SetPrec(prec).SetFloat64(den))
	out, _ := v.Int(nil) // truncates toward zero: v ≥ 0, so rounds down
	sec, rem := new(big.Int).QuoRem(out, big.NewInt(1e9), new(big.Int))
	if !sec.IsInt64() {
		return xGap{}
	}
	return xGap{sec.Int64(), rem.Int64()}
}

// bubbleAttrs returns the attributes of a bubble: a dot's circle with the
// bubble's radius, a translucent fill and a 1 px ring. The series' Class
// stays on its group, as for every dot.
func bubbleAttrs(x, y, r float64) []svg.Attr {
	return []svg.Attr{
		svg.A("class", "hp-dot hp-bubble"), svg.N("cx", x), svg.N("cy", y), svg.N("r", r),
		svg.A("fill", "currentColor"), svg.A("fill-opacity", bubbleOpacity),
		svg.A("stroke", "#fff"), svg.A("stroke-width", "1"),
	}
}

// sizeNumber formats a size for the description, without a unit: with
// Bubble.Format, or formatValue, as the axis ranges are ("12 to 4,800").
func (p *plan) sizeNumber(v float64) string {
	if !valid(v) {
		return missing
	}
	if f := p.c.Bubble.Format; f != nil {
		return f(v)
	}
	return formatValue(v)
}

// sizeValue formats a size as its part reads in tooltips, native titles
// and the table: with Bubble.Format, or formatSize, then the size's unit,
// as yValue appends the y unit.
func (p *plan) sizeValue(v float64) string {
	if !valid(v) {
		return missing
	}
	if f := p.c.Bubble.Format; f != nil {
		return f(v) + p.sizeUnit
	}
	return formatSize(v) + p.sizeUnit
}

// formatSize is the compact format of a size: formatValue below 1,000
// ("0", "0.25", "200", "999.9"), and from 1,000 four significant digits
// with a K, M, B or T suffix, trailing zeros dropped ("1K", "1.25K", "5K",
// "12.35K", "4.8M"), as formatValue writes values from 100,000; the
// suffix follows the rounded value, so 999.96 is "1K". From 1e15 it is
// formatValue's scientific notation.
func formatSize(v float64) string {
	a := math.Abs(v)
	if math.IsNaN(a) || math.IsInf(a, 0) || a == 0 || a >= 1e15 {
		return formatValue(v)
	}
	p := math.Pow10(int(math.Floor(math.Log10(a))) - 3)
	r := math.Round(a/p) * p
	if r < 1000 || r >= 1e15 {
		return formatValue(v)
	}
	decimals := 3 - int(math.Floor(math.Log10(r)))%3
	s := scale.FormatCompact(math.Copysign(r, v), decimals)
	i := strings.LastIndexAny(s, "0123456789")
	return trimFraction(s[:i+1]) + s[i+1:]
}

// allBubbles reports whether every data mark is a Dot with Size.
func (p *plan) allBubbles() bool {
	for _, s := range p.series {
		if s.size == nil {
			return false
		}
	}
	return len(p.series) > 0
}

// describeBubbles returns the description's sentences about the bubbles
// with rows (drawn, inside the x domain): the range of their sizes ("Size,
// Requests, 12 to 4,800 (shown as area)."), then a note when every size is
// zero and one counting the bubbles held to a quarter of the plot.
func (p *plan) describeBubbles() string {
	lo, hi := math.Inf(1), math.Inf(-1)
	capped := 0
	for _, s := range p.series {
		if s.size == nil {
			continue
		}
		for i, v := range s.size {
			if math.IsNaN(s.pyHi[i]) || !p.xInDomain(s, i) {
				continue
			}
			lo, hi = math.Min(lo, v), math.Max(hi, v)
			if _, c := p.bubbleRadius(v); c {
				capped++
			}
		}
	}
	if lo > hi {
		return ""
	}
	var b strings.Builder
	b.WriteString(" Size, ")
	if l := p.sizeLabel; l != defaultSizeLabel {
		b.WriteString(l + ", ")
	}
	lv, hv := p.sizeNumber(lo), p.sizeNumber(hi)
	if p.c.Bubble.Format == nil && lv == hv && lo < hi {
		lv, hv = distinctPair(lo, hi)
	}
	if lo == hi {
		b.WriteString(lv)
	} else {
		b.WriteString(lv + " to " + hv)
	}
	b.WriteString(p.c.Bubble.Unit + " (shown as area).")
	if p.bubMax <= 0 {
		b.WriteString(" Every size is zero, so no bubble shows.")
	}
	switch capped {
	case 0:
	case 1:
		b.WriteString(" 1 bubble is drawn smaller than its size, to fit the plot.")
	default:
		b.WriteString(" " + strconv.Itoa(capped) + " bubbles are drawn smaller than their sizes, to fit the plot.")
	}
	return b.String()
}
