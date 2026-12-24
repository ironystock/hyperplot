package plot

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/scale"
)

// Bins draws one bar per interval of a numeric or time x axis: a
// histogram, or counts per time bucket. Bar i spans Edges[i] to Edges[i+1]
// and fills its interval less a 1 px gap (none where intervals are under
// 3 px wide), with square ends, so Chart.BarWidth and Chart.BarRadius do
// not apply. [BinEdges] and [BinCounts] make the edges and counts of a
// histogram from raw values.
//
// The edges must be evenly spaced, because the pointer reads the interval
// whose center is nearest, which is the interval under it only when all
// are equally wide; for calendar months or other uneven buckets, use
// [Bar] over Categories. Times are compared as instants, so a bucket of a
// day is 24 hours, and midnights in a zone that changes its clocks between
// them are not evenly spaced.
//
// Neither axis may have Log: a bar is a length from zero, and even
// intervals are not even on a log axis. Draw buckets that grow by a factor
// (1 to 10, 10 to 100) with a Bar over Categories too.
//
// Several Bins in one chart share their Edges and are drawn side by side
// within each interval, or stacked with Chart.Stack (positive values
// upward, negative values downward). Side by side they leave a wider gap
// between intervals, up to 8 px. They share a chart with [Line],
// [Area] and [Dot] marks on the same kind of x values, and annotations: a
// threshold, or a moving average. An interval's row and key are at its
// center, so a point at x = (Edges[i]+Edges[i+1])/2 (for Times, halfway)
// shares the row of interval i; a point at any other x has a row of its
// own, in which the Bins read the interval that holds that x.
//
// The y axis includes zero. The automatic x domain runs from the first
// edge to the last (and over the other marks), not rounded outward, so
// that the bars meet the plot's edges. Every interval whose center is in
// the x domain has a tooltip and table row headed by its range
// ("10–20 ms", or for whole days the first and last), one whose value is
// missing (NaN, ±Inf or beyond ±1e300) too, which reads "–"; one whose
// center is outside is drawn, clipped, without a row, and the pointer over
// what shows of it reads the interval beside it, so end a fixed X.Domain
// or X.TimeDomain on edges. In a live window the bucket leaving on the
// left is outside; end the window where the newest bucket ends, or that
// one has no row until half of it has passed.
type Bins struct {
	// Name identifies the series in the legend, tooltips and data table.
	Name string
	// Edges holds the ends of the intervals: Floats or Times, strictly
	// increasing, evenly spaced (Times exactly, Floats to one part in
	// 1e9) and one more than Y. It may be empty while Y is, for a live
	// chart with no data yet.
	Edges Values
	// Y holds one value per interval, usually a count. Zero draws
	// nothing and reads "0".
	Y []float64
	// Slot pins the series to a categorical color; see [Line].
	Slot int
	// Class adds CSS classes to the series; see [Line].
	Class string
}

func (Bins) isMark() {}

const (
	binGap = 1 // the gap between intervals, half of it on each side
	// Between intervals that hold several Bins side by side the gap is a
	// share of the interval, up to a limit, so that the bars of one
	// interval read as a group.
	binGroupGap    = 0.2
	maxBinGroupGap = 8
	// minGapBin is the narrowest interval, in pixels, that keeps binGap:
	// in narrower ones the gaps would take more than a third of the ink.
	minGapBin = 3
	// maxBinEdges caps the intervals BinEdges aims for.
	maxBinEdges = 10000
)

// checkBins checks a Bins' edges against its values and sets s.x to the
// centers of the intervals, by which rows, ids and matching across series
// go; s.edges keeps the intervals' ends, for the domain, headings and
// bars. A Bins without intervals keeps neither.
func (s *series) checkBins(desc func() string) error {
	n := valuesLen(s.edges)
	if _, ok := s.edges.(Categories); ok {
		return fmt.Errorf("hyperplot: %s: Edges must be Floats or Times", desc())
	}
	if len(s.y) == 0 && n <= 1 {
		s.edges = nil
		return nil
	}
	if n != len(s.y)+1 {
		return fmt.Errorf("hyperplot: %s: Edges has %d values; want %d (one more than Y)", desc(), n, len(s.y)+1)
	}
	notAbove := func(i int, edge, before string) error {
		return fmt.Errorf("hyperplot: %s: Edges must increase (edge %d, %s, is not above edge %d, %s)", desc(), i, edge, i-1, before)
	}
	uneven := func(i int, wide, first string) error {
		return fmt.Errorf("hyperplot: %s: Edges must be evenly spaced (interval %d is %s wide, interval 0 is %s)", desc(), i, wide, first)
	}
	switch e := s.edges.(type) {
	case Floats:
		for i, v := range e {
			if !valid(v) {
				return fmt.Errorf("hyperplot: %s: Edges[%d] %v must be finite and within ±1e300", desc(), i, v)
			}
			if i > 0 && !(v > e[i-1]) {
				return notAbove(i, wireNumber(v), wireNumber(e[i-1]))
			}
		}
		if i := unevenAt(e); i > 0 {
			return uneven(i, formatValue(e[i+1]-e[i]), formatValue(e[1]-e[0]))
		}
		mids := make(Floats, len(s.y))
		for i := range mids {
			mids[i] = (e[i] + e[i+1]) / 2
			if !(mids[i] > e[i] && mids[i] < e[i+1]) {
				return fmt.Errorf("hyperplot: %s: interval %d, from %s to %s, is too narrow to have a center", desc(), i, wireNumber(e[i]), wireNumber(e[i+1]))
			}
		}
		s.x = mids
	case Times:
		for i, t := range e {
			if !timeInRange(t) {
				return fmt.Errorf("hyperplot: %s: Edges[%d] %s is outside years 1 to 9999 (UTC)", desc(), i, timeKey(t))
			}
			if i > 0 && !t.After(e[i-1]) {
				return notAbove(i, timeKey(t), timeKey(e[i-1]))
			}
		}
		first := gapBetween(e[0], e[1])
		mids := make(Times, len(s.y))
		for i := range mids {
			if g := gapBetween(e[i], e[i+1]); g != first {
				return uneven(i, g.String(), first.String())
			}
			mids[i] = first.half().after(e[i])
		}
		s.x = mids
	}
	return nil
}

// unevenAt returns the first interval of the ascending edges e whose
// width is not that of interval 0, or 0 when they are evenly spaced: to
// within 1e-9 of the width, plus the rounding of the edges themselves (a
// few units in the last place of the largest), which exceeds that for
// narrow intervals far from zero, such as tenths near 1.7e9.
func unevenAt(e Floats) int {
	w := e[1] - e[0]
	tol := 1e-9*w + 0x1p-50*math.Max(math.Abs(e[0]), math.Abs(e[len(e)-1]))
	for i := 1; i+1 < len(e); i++ {
		if math.Abs(e[i+1]-e[i]-w) > tol {
			return i
		}
	}
	return 0
}

// String writes g like a time.Duration ("24h0m0s"), or in seconds beyond
// the 292 years one holds.
func (g xGap) String() string {
	if g.sec < math.MaxInt64/int64(time.Second) {
		return (time.Duration(g.sec)*time.Second + time.Duration(g.ns)).String()
	}
	return strconv.FormatInt(g.sec, 10) + "s"
}

// firstBins returns the chart's first Bins that has intervals, whose
// edges every other shares (see checkSharing), or nil.
func (p *plan) firstBins() *series {
	if !p.has(kindBins) {
		return nil
	}
	for _, s := range p.series {
		if s.kind == kindBins && s.edges != nil {
			return s
		}
	}
	return nil
}

// binAt returns the interval of a Bins that holds the x key k, as BinCounts
// assigns values (from its first edge up to its second, the last interval
// closed), or -1 when none does or its value is missing.
func (s *series) binAt(k xkey) int {
	n := valuesLen(s.edges)
	// toEdge compares edge i with k; xkey leaves the other kind's fields 0.
	toEdge := func(i int) int {
		e, _ := keyOf(s.edges, i)
		return cmp.Or(cmp.Compare(e.t, k.t), cmp.Compare(e.n, k.n), cmp.Compare(e.f, k.f))
	}
	i := sort.Search(n, func(i int) bool { return toEdge(i) > 0 }) - 1
	if i == n-1 && toEdge(i) == 0 {
		i--
	}
	if i < 0 || i == n-1 || math.IsNaN(s.hi[i]) {
		return -1
	}
	return i
}

// sameEdges reports whether a and b hold the same edges.
func sameEdges(a, b Values) bool {
	switch a := a.(type) {
	case Floats:
		b, ok := b.(Floats)
		return ok && slices.Equal(a, b)
	case Times:
		b, ok := b.(Times)
		return ok && slices.EqualFunc(a, b, time.Time.Equal)
	}
	return false
}

// binEdges fills a Bins' edges in y: from zero to its value, or from the
// top of the segments below it in pos (the bottom of those above it in
// neg) when the chart stacks. pos and neg hold one running total per
// interval and are returned for the next Bins.
func binEdges(s *series, stack bool, pos, neg []float64) ([]float64, []float64) {
	n := len(s.y)
	s.lo, s.hi = make([]float64, n), make([]float64, n)
	if stack && pos == nil && n > 0 {
		pos, neg = make([]float64, n), make([]float64, n)
	}
	for i, y := range s.y {
		s.lo[i], s.hi[i] = math.NaN(), math.NaN()
		if !valid(y) {
			continue
		}
		if !stack {
			s.lo[i], s.hi[i] = 0, y
			continue
		}
		cum := pos
		if y < 0 {
			cum = neg
		}
		if hi := cum[i] + y; valid(hi) {
			s.lo[i], s.hi[i] = cum[i], hi
			cum[i] = hi
		}
	}
	return pos, neg
}

// binExtents widens the raw x extent to the ends of a Bins' intervals.
func (p *plan) binExtents(s *series) {
	switch e := s.edges.(type) {
	case Floats:
		p.xMin, p.xMax = math.Min(p.xMin, e[0]), math.Max(p.xMax, e[len(e)-1])
	case Times:
		if a := e[0]; !p.hasX || a.Before(p.tMin) {
			p.tMin = a
		}
		if b := e[len(e)-1]; !p.hasX || b.After(p.tMax) {
			p.tMax = b
		}
	}
	p.hasX = true
}

// binHeadings sets p.binHeads, the heading of each interval, once the x
// formats are chosen (see finishX).
func (p *plan) binHeadings() {
	p.binHeads = nil
	s := p.firstBins()
	if s == nil {
		return
	}
	p.binHeads = make([]string, len(s.y))
	days := p.c.X.TimeValueFormat == nil && p.wholeDays(s)
	for i := range p.binHeads {
		switch e := s.edges.(type) {
		case Floats:
			p.binHeads[i] = p.floatRange(e[i], e[i+1])
		case Times:
			if days {
				p.binHeads[i] = p.dayRange(e[i], e[i+1])
			} else {
				p.binHeads[i] = p.timeRange(e[i], e[i+1])
			}
		}
	}
}

// floatRange writes an interval of a linear axis with the unit once:
// "10–20 ms", or "−20 to −10 ms" from a negative number, whose minus
// would run into the dash.
func (p *plan) floatRange(a, b float64) string {
	sep := "–"
	if a < 0 {
		sep = " to "
	}
	return p.xPlain(a) + sep + p.xPlain(b) + p.xUnit
}

// timeRange writes an interval of a time axis: both ends as tooltips
// write a time, with what they share written once when hyperplot formats
// them (see joinTimes).
func (p *plan) timeRange(a, b time.Time) string {
	f := p.x.timeFmt
	from, to := f(a), f(b)
	if p.c.X.TimeValueFormat != nil {
		return dashed(from, to)
	}
	return joinTimes(from, to)
}

// wholeDays reports whether a Bins' intervals are each one or more whole
// days of the x axis's time zone: 24 hours, or a multiple, from midnight
// to midnight.
func (p *plan) wholeDays(s *series) bool {
	e, ok := s.edges.(Times)
	if !ok {
		return false
	}
	if g := gapBetween(e[0], e[1]); g.ns != 0 || g.sec%86400 != 0 {
		return false
	}
	loc := p.location()
	return !slices.ContainsFunc(e, func(t time.Time) bool {
		h, m, sec := t.In(loc).Clock()
		return h != 0 || m != 0 || sec != 0 || t.Nanosecond() != 0
	})
}

// dayRange writes an interval of whole days by its first and last day,
// not the midnight that ends it, so that a day reads "Mar 3, 2026" and a
// week "Mar 1, 2026 – Mar 7, 2026".
func (p *plan) dayRange(a, b time.Time) string {
	const layout = "Jan 2, 2006"
	loc := p.location()
	return dashed(a.In(loc).Format(layout), b.In(loc).AddDate(0, 0, -1).Format(layout))
}

// location returns the time zone of the x axis.
func (p *plan) location() *time.Location {
	if p.c.Location != nil {
		return p.c.Location
	}
	return time.UTC
}

// dashed joins the ends of a range with an en dash, spaced when either end
// holds a space, and writes ends that read alike once.
func dashed(from, to string) string {
	switch {
	case from == to:
		return from
	case strings.ContainsRune(from, ' ') || strings.ContainsRune(to, ' '):
		return from + " – " + to
	}
	return from + "–" + to
}

// joinTimes joins two times written "Jan 2, 2006 3:04 PM", perhaps with a
// zone, into a range. On one date the date is written once, and so is
// what follows the clock times when that is the same: "Mar 3, 2026
// 2:05–2:10 PM", but "Mar 3, 2026 11:55 AM – 12:00 PM".
func joinTimes(from, to string) string {
	const date = 3 // the words of "Jan 2, 2006"
	a, b := strings.Fields(from), strings.Fields(to)
	if len(a) <= date || len(b) <= date || !slices.Equal(a[:date], b[:date]) {
		return dashed(from, to)
	}
	day := strings.Join(a[:date], " ") + " "
	a, b = a[date:], b[date:]
	if slices.Equal(a[1:], b[1:]) {
		return day + a[0] + "–" + strings.Join(b, " ")
	}
	return day + dashed(strings.Join(a, " "), strings.Join(b, " "))
}

// binPixel maps edge i of a Bins to a pixel, not clamped.
func (p *plan) binPixel(s *series, i int) float64 {
	switch e := s.edges.(type) {
	case Floats:
		return p.x.lin.Map(e[i])
	case Times:
		return p.timeX(e[i])
	}
	return math.NaN()
}

// writeBins draws the bars of the Bins at position gi among n: each fills
// its interval less the gap, or its equal share of that when several Bins
// are drawn side by side. Bars meet exactly, since each edge is mapped
// once for both of its intervals.
func (p *plan) writeBins(w *svg.Writer, s *series, gi, n int) {
	if len(s.y) == 0 {
		return
	}
	if p.c.Stack {
		gi, n = 0, 1
	}
	// One gap for the whole chart: the intervals are equally wide.
	gap, inner := 0.0, 0.0
	if wide := p.binPixel(s, 1) - p.binPixel(s, 0); wide >= minGapBin {
		gap = binGap
		if n > 1 {
			gap = math.Max(gap, math.Min(wide*binGroupGap, maxBinGroupGap))
			if (wide-gap)/float64(n) >= minGapBin {
				inner = binGap
			}
		}
	}
	seen := make(map[string]bool, len(s.y))
	right := clampPx(p.binPixel(s, 0))
	for i := range s.y {
		left := right
		right = clampPx(p.binPixel(s, i+1))
		// Every interval takes its key, drawn or not, so that a bar's id
		// does not depend on which others are drawn (spec/spec.md §4.1).
		k, _ := keyOf(s.x, i)
		key := uniqueKey(k.rowKey(p.xk), seen)
		if math.IsNaN(s.pyHi[i]) {
			continue
		}
		x0, x1 := left+gap/2, math.Max(right-gap/2, left+gap/2)
		if n > 1 {
			each := (x1 - x0 + inner) / float64(n)
			x0 += each * float64(gi)
			x1 = x0 + each - inner
		}
		base, end := s.pyLo[i], s.pyHi[i]
		if p.c.Stack && s.lo[i] != 0 {
			base = stackGap(base, end)
		}
		var d svg.Path
		d.M(x0, base).V(end).H(x1).V(base).Z()
		w.Open("path", svg.A("id", p.id+"-b-"+s.key+"-"+key), svg.A("class", "hp-bar hp-bin"),
			svg.A("d", d.String()), svg.A("fill", "currentColor"))
		w.Elem("title", p.pointTitle(s, i))
		w.Close("path")
	}
}

// describeBins returns the description's words on the intervals in the x
// domain, "12 intervals from 0 to 120 ms." or "24 intervals of 5 minutes
// from … to ….", and whether they span the whole x axis, whose range then
// needs no words of its own.
func (p *plan) describeBins() (text string, whole bool) {
	s := p.firstBins()
	if s == nil {
		return "", false
	}
	first, last := -1, -1
	for i := range s.y {
		if p.xInDomain(s, i) {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return "", false
	}
	n := last - first + 1
	text = plural(int64(n), "interval")
	switch e := s.edges.(type) {
	case Floats:
		a, b := e[first], e[last+1]
		lo, hi := p.xPlain(a), p.xPlain(b)
		text += " from " + lo + " to " + hi + p.c.X.Unit + "."
		d := p.x.lin.Domain()
		whole = d[0] == a && d[1] == b
	case Times:
		a, b := e[first], e[last+1]
		text += " of " + gapBetween(e[0], e[1]).words() + " from " + p.x.timeFmt(a) + " to " + p.x.timeFmt(b) + "."
		t0, t1 := p.timeDomain()
		whole = t0.Equal(a) && t1.Equal(b)
	}
	return text, whole
}

// words writes g in its largest whole unit: "5 minutes", "1 day" (24
// hours), "90 seconds", "250 milliseconds".
func (g xGap) words() string {
	if g.ns == 0 {
		for _, u := range []struct {
			sec  int64
			name string
		}{{86400, "day"}, {3600, "hour"}, {60, "minute"}} {
			if g.sec%u.sec == 0 {
				return plural(g.sec/u.sec, u.name)
			}
		}
		return plural(g.sec, "second")
	}
	for _, u := range []struct {
		ns   int64
		name string
	}{{1e6, "millisecond"}, {1e3, "microsecond"}, {1, "nanosecond"}} {
		if g.ns%u.ns == 0 && g.sec < math.MaxInt64/int64(time.Second) {
			return plural(g.sec*(1e9/u.ns)+g.ns/u.ns, u.name)
		}
	}
	return g.String()
}

// plural writes n things: "1 interval", "1,200 intervals".
func plural(n int64, thing string) string {
	if n != 1 {
		thing += "s"
	}
	return scale.FormatNumber(float64(n), 0) + " " + thing
}

// BinEdges returns the edges of about n intervals that cover every valid
// value (NaN, ±Inf and those beyond ±1e300 are ignored), for [Bins] and
// [BinCounts]. The intervals are 1, 2 or 5 times a power of ten wide, and
// the edges are whole multiples of that width, so that they read as round
// numbers; there may therefore be fewer or more than n, by up to about
// half. They depend on the values' range: a live histogram whose
// intervals should stay put computes them once, over a reference range.
//
// n is taken as at least 1 and at most 10,000. Values that are all the
// same get the one interval that holds them, one power of ten wide (40 to
// 50 for 42), whatever n is. With no valid value BinEdges returns nil,
// which draws an empty chart. It does not modify values.
func BinEdges(values []float64, n int) Floats {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range values {
		if valid(v) {
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
	}
	if lo > hi {
		return nil
	}
	n = max(1, min(n, maxBinEdges))
	// The step is m × 10^e. A single value takes its own power of ten.
	mi, e := 0, 0
	if raw := (hi - lo) / float64(n); raw > 0 {
		e = exponent10(raw)
		// The nearest of 1, 2, 5 and 10 by ratio.
		for mi < 3 && raw/math.Pow10(e) > math.Sqrt(binSteps[mi]*binSteps[mi+1]) {
			mi++
		}
	} else if lo != 0 {
		e = exponent10(math.Abs(lo))
	}
	// Steps too fine for the values' magnitude give edges that repeat or
	// are uneven: take the next coarser one.
	for ; e <= 300; mi++ {
		if mi >= 3 {
			mi, e = 0, e+1
		}
		if edges := stepEdges(lo, hi, binSteps[mi], e); edges != nil {
			return edges
		}
	}
	return Floats{-maxAbs, 0, maxAbs} // the widest range there is
}

// exponent10 returns the whole power of ten at or below v > 0. The floor
// of math.Log10 is one too low at some powers of ten (1000, 1e15).
func exponent10(v float64) int {
	_, exp, _ := strings.Cut(strconv.FormatFloat(v, 'e', -1, 64), "e")
	e, _ := strconv.Atoi(exp)
	return e
}

// binSteps are the interval widths BinEdges picks from, times a power of
// ten.
var binSteps = [...]float64{1, 2, 5, 10}

// stepEdges returns the multiples of m × 10^e from the last at or below lo
// to the first at or above hi, at least two, or nil when they are not
// valid as Bins.Edges.
func stepEdges(lo, hi, m float64, e int) Floats {
	at := func(k float64) float64 { return decimal(k*m, e) }
	step := at(1)
	if !valid(step) || step == 0 {
		return nil
	}
	k0, k1 := math.Floor(lo/step), math.Ceil(hi/step)
	const exact = 1 << 52 // the integers k*m must stay exact
	if !(math.Abs(k0) < exact/m && math.Abs(k1) < exact/m) || k1-k0 > 8*maxBinEdges {
		return nil
	}
	// The division rounds: hold the edges themselves to the values.
	for at(k0) > lo {
		k0--
	}
	for at(k0+1) <= lo {
		k0++
	}
	k1 = math.Max(k1, k0+1)
	for at(k1) < hi {
		k1++
	}
	for k1 > k0+1 && at(k1-1) >= hi {
		k1--
	}
	edges := make(Floats, int(k1-k0)+1)
	for i := range edges {
		edges[i] = at(k0 + float64(i))
		if !valid(edges[i]) {
			return nil
		}
		if i > 0 {
			if a, b := edges[i-1], edges[i]; !((a+b)/2 > a && (a+b)/2 < b) {
				return nil
			}
		}
	}
	if unevenAt(edges) > 0 {
		return nil
	}
	return edges
}

// BinCounts counts the values in each interval between edges, for [Bins]:
// entry i counts those in [edges[i], edges[i+1]), the last interval
// closed, so that a value on an edge counts once, in the interval it
// starts, and one on the last edge in the last. Values that are missing
// (NaN, ±Inf or beyond ±1e300) or outside the edges are not counted. An
// empty interval is 0. The edges must ascend, as [BinEdges] returns them;
// with fewer than two there is no interval, and BinCounts returns nil. It
// modifies neither argument.
func BinCounts(values []float64, edges Floats) []float64 {
	if len(edges) < 2 {
		return nil
	}
	out := make([]float64, len(edges)-1)
	for _, v := range values {
		if !valid(v) {
			continue
		}
		i := sort.Search(len(edges), func(i int) bool { return edges[i] > v })
		switch {
		case i == 0:
		case i < len(edges):
			out[i-1]++
		case v == edges[i-1]:
			out[i-2]++
		}
	}
	return out
}
