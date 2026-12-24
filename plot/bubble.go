package plot

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/internal/textwidth"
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

// validSize reports whether a bubble or a slice of size v can be drawn:
// v is a valid number (see valid) and not negative. A point with any
// other size is missing, as a point with a missing y is.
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

// layoutAll lays the chart out. A chart with bubbles may be laid out
// twice (the pinned rule of docs/DESIGN.md, "Bubble padding"). The first
// layout is the usual one, without regard to bubbles: it gives the plot
// box, every drawn bubble's radius in it (held to a quarter of the plot's
// shorter side), the largest radius R, and each automatic linear domain
// as drawn, rounded to whole ticks. Every automatic y domain, and an
// automatic linear x domain, keeps those round ends when every bubble
// fits inside them (see bubbleFit); otherwise its ends move out just far
// enough for the bubbles near them, never across zero, and are not
// rounded again; its ticks keep the first layout's step, as the
// multiples of it inside the new domain (see stepTicks), so that every
// tick the first layout drew is among them, where a step chosen afresh
// for the wider, unround domain could leave a short plot with one tick
// or none. Those are thinned to every k-th multiple when they would
// crowd, keeping zero where it can and never fewer than two (see
// linearTicks): on y when they would sit closer than the tick font size,
// on x when their labels would (see thinSteps). An automatic time x
// domain is padded at each end by span·R/(P−2R) instead (see
// bubbleTimePad). When an axis changed, the chart is laid out again with
// every automatic linear domain pinned to its result (the round ends of
// one that fits included, so that the second layout's margins do not
// round it afresh, and its ticks chosen as usual); the final radii are
// those of the final plot box.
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
	var fitY, fitX [2]float64
	stepY, stepX := p.stepY, p.stepX // of a domain that Align fixed, or 0
	var padT xGap
	changed := false
	if d := p.c.Y.Domain; d[0] == d[1] {
		fitY, stepY, changed = p.fitBubblesY(R)
	}
	switch p.xk {
	case xLinear:
		if d := p.c.X.Domain; d[0] == d[1] {
			var moved bool
			fitX, stepX, moved = p.fitBubblesX(R)
			changed = changed || moved
		}
	case xTime:
		if d := p.c.X.TimeDomain; d[0].IsZero() || d[1].IsZero() {
			t0, t1 := p.timeDomain()
			padT = bubbleTimePad(gapBetween(t0, t1), R, p.r-p.l)
			changed = changed || padT != (xGap{})
		}
	}
	if !changed {
		return
	}
	*p = pre
	p.fitY, p.fitX, p.padT = fitY, fitX, padT
	p.stepY, p.stepX = stepY, stepX
	p.layout()
	p.bubbleRadii()
}

// bubbleX and bubbleY return a bubble's value on a numeric x axis (NaN for
// none) and on the y axis.
func bubbleX(s *series, i int) float64 {
	if x, ok := s.x.(Floats); ok {
		return x[i]
	}
	return math.NaN()
}

func bubbleY(s *series, i int) float64 { return s.hi[i] }

// fitBubblesY returns the Y domain that holds every bubble, the largest of
// radius r, of a chart that is laid out: the one it has, or with moved a
// wider one, with the tick step of the one it has (0 on a log axis).
func (p *plan) fitBubblesY(r float64) (fit [2]float64, step float64, moved bool) {
	if p.c.Y.Log {
		fit, moved = p.bubbleFitLog(p.y.Domain(), p.valueLen(), r, bubbleY)
		return fit, 0, moved
	}
	if fit, moved = p.bubbleFit(p.y.Domain(), p.valueLen(), r, true, bubbleY); moved {
		step = p.yLin.s.TickStep(p.yCount)
	}
	return fit, step, moved
}

// fitBubblesX is fitBubblesY for a linear or log x axis.
func (p *plan) fitBubblesX(r float64) (fit [2]float64, step float64, moved bool) {
	if p.c.X.Log {
		fit, moved = p.bubbleFitLog(p.x.lin.Domain(), p.r-p.l, r, bubbleX)
		return fit, 0, moved
	}
	if fit, moved = p.bubbleFit(p.x.lin.Domain(), p.r-p.l, r, true, bubbleX); moved {
		step = p.xLin.s.TickStep(p.x.count)
	}
	return fit, step, moved
}

// linearTicks returns a linear axis's tick values for count ticks:
// a.Ticks(count), or, with step > 0 (an axis whose domain the bubbles
// extended; see layoutAll), the multiples of step inside its domain (see
// stepTicks), when there are any to write. With room > 0 (y: the tick
// font size; x: the labels' width, see thinSteps), those m multiples are
// thinned when neighbors would sit less than room px apart: every is the
// smallest whole number that puts every every-th one room px apart or
// more, but at most m − 1, and the ticks are the multiples of every·step
// (every every-th multiple in the phase of zero's index) when they are as
// many as every every-th multiple from the lowest can be, ⌈m/every⌉, or
// when zero is one of the m multiples and they are at least two (so that
// zero stays a tick); otherwise every every-th multiple from the lowest
// (at least two). The step held, a wider domain fits more of its
// multiples into the same plot, up to about twice as many, and a short
// or narrow plot would stack their labels.
func linearTicks(a linearAxis, count int, step, room float64) []float64 {
	if step > 0 {
		if d := a.Domain(); d[0] <= d[1] {
			if ts := stepTicks(d[0], d[1], step, 1); ts != nil {
				return stepEvery(a, ts, step, thinEvery(a, ts, room))
			}
		}
	}
	return a.Ticks(count)
}

// thinEvery returns linearTicks's every for ts, the m multiples of a step
// inside a's domain in ascending order: the smallest whole number that
// puts every every-th of them room px apart on a, but at most m − 1; 1
// when room is not over 0 or m is at most two.
func thinEvery(a linearAxis, ts []float64, room float64) int {
	every := 1
	if room > 0 && len(ts) > 2 {
		gap := math.Abs(a.Map(ts[1]) - a.Map(ts[0]))
		for float64(every)*gap < room && every < len(ts)-1 {
			every++
		}
	}
	return every
}

// stepEvery returns the ticks linearTicks draws of ts, the multiples of
// step inside a's domain, thinned to every every-th: the multiples of
// every·step when they number ⌈m/every⌉ or keep zero with another tick,
// otherwise every every-th multiple from the lowest; ts itself for every
// 1.
func stepEvery(a linearAxis, ts []float64, step float64, every int) []float64 {
	if every <= 1 {
		return ts
	}
	d := a.Domain()
	thin := stepTicks(d[0], d[1], step, every)
	zero := ts[0] <= 0 && ts[len(ts)-1] >= 0 // 0·step is one of ts
	if len(thin) == (len(ts)-1)/every+1 || zero && len(thin) >= 2 {
		return thin
	}
	low := make([]float64, 0, len(ts)/every+1)
	for i := 0; i < len(ts); i += every {
		low = append(low, ts[i])
	}
	return low
}

// xStepped reports whether the x ticks are an extended linear axis's:
// the multiples of the step it carries (stepX, see layoutAll) inside its
// domain, which thinSteps thins by width in place of thin.
func (p *plan) xStepped() bool {
	if p.xk != xLinear || !(p.stepX > 0) {
		return false
	}
	d := p.xLin.Domain()
	return stepTicks(d[0], d[1], p.stepX, 1) != nil
}

// thinSteps thins all, the ticks of a, an extended linear x axis or the
// value axis of a horizontal chart, of count ticks (every multiple of its
// step inside its domain), by linearTicks's rule, room being the
// widest of their labels (formatted by format, as all are drawn) plus the
// gap thin keeps between x labels, so that two neighbors centered on
// their ticks never come closer than that gap. An edge label anchored at
// its outer end instead (see anchorTicks) reaches up to half its width
// further in, so when thin would still drop any of the labels drawn, room
// grows by half the widest label, which clears them whenever more than
// two are drawn (only the first and the last can be anchored). Two may
// still crowd: at most m − 1, every k-th multiple leaves two, which are
// drawn (thin would keep one), so layout does not thin these labels
// again. When the labels drawn still overlap (two, an anchored edge
// label being the usual cause), the ticks are instead the rule's choice
// (stepEvery) for the smallest every from 1 to m − 1 whose labels clear
// each other by the gap, or failing that the one whose labels leave the
// most space between them (the smaller every on a tie), if that space
// is 0 or more; when every choice overlaps, the two are drawn as they
// are, never one alone. The plot's width is the current pass's (see
// layout), so the labels are thinned for the plot they are drawn in.
func (p *plan) thinSteps(a linearAxis, count int, step float64, all []float64, format func(float64) string) []float64 {
	f := p.fTick
	gap := math.Max(minLabelGap, f)
	var widest float64
	for _, t := range all {
		widest = math.Max(widest, textwidth.Width(format(t), f))
	}
	// space is the least distance between neighboring labels of ticks,
	// anchored as they are drawn (+Inf for fewer than two).
	space := func(ticks []float64) float64 {
		labels := make([]tickLabel, len(ticks))
		for i, t := range ticks {
			s := format(t)
			labels[i] = tickLabel{v: a.Map(t), text: s, w: textwidth.Width(s, f), anchor: "middle"}
		}
		p.anchorTicks(labels)
		least := math.Inf(1)
		for i := 1; i < len(labels); i++ {
			_, end := labels[i-1].extent()
			start, _ := labels[i].extent()
			least = math.Min(least, start-end)
		}
		return least
	}
	first := thinEvery(a, all, widest+gap)
	ticks := stepEvery(a, all, step, first)
	if space(ticks) >= gap {
		return ticks
	}
	ticks = linearTicks(a, count, step, 1.5*widest+gap)
	if space(ticks) >= 0 {
		return ticks
	}
	best, most := ticks, math.Inf(-1)
	for every := 1; every < len(all); every++ {
		ts := stepEvery(a, all, step, every)
		s := space(ts)
		if s >= gap {
			return ts
		}
		if s >= 0 && s > most {
			best, most = ts, s
		}
	}
	return best
}

// stepTicks returns the multiples of a tick step inside [lo, hi] in
// ascending order, computed as scale.Ticks computes them: i·step for a
// step of 1 or more, and i/k for a step below 1, k being 1/step rounded
// (a whole number for a tick step: 10, 5, 2, 100, ...), so that decimal
// ticks stay exact (0.3, not 0.30000000000000004) and each tick of the
// same step on a narrower domain is the same float64. The index bounds
// are rounded, then moved inside [lo, hi], as scale.Ticks does. With
// every > 1 it keeps only the ticks whose index i is a multiple of every
// (the multiples of every·step, the same float64s), zero among them when
// it is inside. It returns nil when there is none, or the indices are
// not finite or too many.
func stepTicks(lo, hi, step float64, every int) []float64 {
	if !(step > 0) || math.IsInf(step, 0) || !(lo <= hi) || every < 1 {
		return nil
	}
	var k, i1, i2 float64
	if step < 1 {
		k = math.Round(1 / step)
		i1, i2 = math.Round(lo*k), math.Round(hi*k)
		if i1/k < lo {
			i1++
		}
		if i2/k > hi {
			i2--
		}
	} else {
		i1, i2 = math.Round(lo/step), math.Round(hi/step)
		if i1*step < lo {
			i1++
		}
		if i2*step > hi {
			i2--
		}
	}
	const maxTicks = 100_000 // as scale.Ticks
	if !valid(i1) || !valid(i2) || i2 < i1 || i2-i1 > maxTicks {
		return nil
	}
	n := int(i2-i1) + 1
	ticks := make([]float64, 0, n/every+1)
	for i := range n {
		// Never −0: i1 may be (math.Round(−0.3)), but −0 + 0 is +0.
		v := i1 + float64(i)
		if math.Mod(v, float64(every)) != 0 {
			continue
		}
		if k > 0 {
			ticks = append(ticks, v/k)
		} else {
			ticks = append(ticks, v*step)
		}
	}
	if len(ticks) == 0 {
		return nil
	}
	return ticks
}

// bubbleFit returns the automatic linear domain an axis is drawn with so
// that its bubbles fit, and whether it differs from n, the domain the
// first layout drew (rounded to whole ticks). plotLen (P) is the plot's
// length along the axis in that layout, rMax (R) the largest radius, zero
// whether the axis has a zero its domain must not cross (a log axis, whose
// values and domain come as logarithms, has none; see bubbleFitLog), and
// value a bubble's value on the axis (NaN for none). Each drawn bubble i
// of radius r_i > 0 at a finite value v_i takes part; with S = n1 − n0:
//
//   - when every one fits, v_i − r_i·S/P ≥ n0 and v_i + r_i·S/P ≤ n1, n
//     is kept;
//   - otherwise lo = min(n0, min v_i − r_i·S/(P−2R)) and hi = max(n1,
//     max v_i + r_i·S/(P−2R)), each evaluated left to right in float64
//     (r_i·S first), and the domain does not cross zero: lo is at least 0
//     when n0 ≥ 0, hi at most 0 when n1 ≤ 0, so a bubble at a zero edge is
//     cut by the plot's edge. It is not rounded again.
//
// P−2R is at least P/2, since R is at most a quarter of the plot's
// shorter side. A result with an end that is not valid (NaN, ±Inf or
// beyond ±1e300) keeps n. The returned domain is
// never empty, so that [0 0] means none (see yDomain).
func (p *plan) bubbleFit(n [2]float64, plotLen, rMax float64, zero bool, value func(s *series, i int) float64) ([2]float64, bool) {
	n0, n1 := n[0], n[1]
	S := n1 - n0
	inner := plotLen - 2*rMax // P−2R
	if !(S > 0) || math.IsInf(S, 0) || !(inner > 0) {
		return n, false
	}
	lo, hi := n0, n1
	fits := true
	for _, s := range p.series {
		if s.size == nil {
			continue
		}
		for i, r := range s.rad {
			v := value(s, i)
			if !(r > 0) || !valid(v) { // NaN r: not drawn
				continue
			}
			if v-r*S/plotLen < n0 || v+r*S/plotLen > n1 {
				fits = false
			}
			lo = math.Min(lo, v-r*S/inner)
			hi = math.Max(hi, v+r*S/inner)
		}
	}
	if fits {
		return n, false
	}
	if zero && n0 >= 0 {
		lo = math.Max(lo, 0)
	}
	if zero && n1 <= 0 {
		hi = math.Min(hi, 0)
	}
	if !valid(lo) || !valid(hi) || !(lo < hi) {
		return n, false
	}
	return [2]float64{lo, hi}, lo != n0 || hi != n1
}

// bubbleCut reports whether a bubble reaches past an end of n, the domain an
// linear axis is drawn with, that bubbleFit could move: past one at zero it
// stays cut in any domain. plotLen and value are bubbleFit's.
func (p *plan) bubbleCut(n [2]float64, plotLen float64, value func(s *series, i int) float64) bool {
	S := n[1] - n[0]
	for _, s := range p.series {
		for i, r := range s.rad {
			v := value(s, i)
			if !(r > 0) || !valid(v) {
				continue
			}
			if n[0] != 0 && v-r*S/plotLen < n[0] || n[1] != 0 && v+r*S/plotLen > n[1] {
				return true
			}
		}
	}
	return false
}

// bubbleTimePad pads an automatic time axis for a bubble of radius r px
// in a plot length px long: the span is a duration, and the pad on each
// end is span·r/(length−2r) rounded down to the nanosecond, computed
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
// bubble's radius, a translucent fill and a 1 px ring; class is
// "hp-dot hp-bubble" and the point's own classes (Dot.Classes). The
// series' Class stays on its group, as for every dot.
func bubbleAttrs(class string, x, y, r float64) []svg.Attr {
	return []svg.Attr{
		svg.A("class", class), svg.N("cx", x), svg.N("cy", y), svg.N("r", r),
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
