package plot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
)

const (
	// boxStroke is the stroke width of a box's outline and whiskers. The
	// box is inset by half of it, so that its outer width is that of a
	// grouped bar.
	boxStroke = 1.5
	// outlierRadius is the radius of an outlier's circle.
	outlierRadius = 3
	// maxOutlierTitles is the number of outliers per box that get a
	// native title; the rest are drawn without one, so a box of a million
	// samples cannot write a million titles.
	maxOutlierTitles = 50
	// maxOutlierValues is the number of outlier values a box's reading
	// lists before "…".
	maxOutlierValues = 10
	// tukeyK is the reach of Tukey's fences, in interquartile ranges.
	tukeyK = 1.5
)

// boxSummary is one category's box: whisker ends, quartiles and median,
// the outliers in ascending order (Samples with Tukey's fences only) and
// the number of valid samples (0 for Stats). ok is false when the box is
// not drawn.
type boxSummary struct {
	low, q1, med, q3, high float64
	out                    []float64
	n                      int
	ok                     bool
}

// quantile7 returns the p-quantile of sorted (ascending, not empty) by R's
// type 7, the default of NumPy and d3: at index h = (n−1)·p, interpolated
// linearly between the values at ⌊h⌋ and ⌊h⌋+1 as v0 + (v1−v0)·(h−⌊h⌋),
// d3.quantile's arithmetic.
func quantile7(sorted []float64, p float64) float64 {
	n := len(sorted)
	h := float64(n-1) * p
	i := int(math.Floor(h))
	if i >= n-1 {
		return sorted[n-1]
	}
	v0, v1 := sorted[i], sorted[i+1]
	return v0 + (v1-v0)*(h-float64(i))
}

// summarize returns the box of samples: R-7 quartiles, and whiskers either
// to the extremes (minMax) or, by Tukey's rule, to the most extreme
// samples inside the fences Q1 − 1.5·IQR and Q3 + 1.5·IQR (inclusive),
// with the samples strictly beyond them as outliers. A whisker never ends
// inside the box: when no sample lies between a fence and its quartile,
// the whisker has zero length (matplotlib's rule). Missing values are
// ignored. buf is scratch space for the sorted copy (samples is never
// modified); summarize returns it for reuse.
func summarize(samples []float64, minMax bool, buf []float64) (boxSummary, []float64) {
	buf = buf[:0]
	for _, v := range samples {
		if valid(v) {
			buf = append(buf, v)
		}
	}
	n := len(buf)
	if n == 0 {
		return boxSummary{}, buf
	}
	slices.Sort(buf) // one sort per category
	b := boxSummary{
		q1: quantile7(buf, 0.25), med: quantile7(buf, 0.5), q3: quantile7(buf, 0.75),
		low: buf[0], high: buf[n-1], n: n, ok: true,
	}
	if minMax {
		return b, buf
	}
	iqr := b.q3 - b.q1
	loFence, hiFence := b.q1-tukeyK*iqr, b.q3+tukeyK*iqr
	lo, _ := slices.BinarySearch(buf, loFence) // first sample >= loFence
	hi := n
	for hi > lo && buf[hi-1] > hiFence { // samples beyond the upper fence are few
		hi--
	}
	if lo < n {
		b.low = math.Min(buf[lo], b.q1)
	}
	if hi > 0 {
		b.high = math.Max(buf[hi-1], b.q3)
	}
	if lo > 0 || hi < n {
		b.out = make([]float64, 0, lo+n-hi)
		b.out = append(append(b.out, buf[:lo]...), buf[hi:]...)
	}
	return b, buf
}

// statsSummary returns the box of a precomputed summary, and whether it
// was skipped for being out of order. One with a missing field is not
// drawn, but is no data rather than out of order.
func statsSummary(st BoxStats) (b boxSummary, disorder bool) {
	v := [5]float64{st.Low, st.Q1, st.Median, st.Q3, st.High}
	for _, x := range v {
		if !valid(x) {
			return boxSummary{}, false
		}
	}
	for i := 1; i < len(v); i++ {
		if v[i] < v[i-1] {
			return boxSummary{}, true
		}
	}
	return boxSummary{low: st.Low, q1: st.Q1, med: st.Median, q3: st.Q3, high: st.High, ok: true}, false
}

// boxEdges fills a Box's summaries, its y (the medians, owned by the
// renderer, NaN where no box is drawn) and its edges: from the lowest to
// the highest whisker end or outlier, so that the y domain covers both.
// Chart.Stack does not apply.
func boxEdges(s *series) {
	n := 0
	if s.x != nil {
		n = s.x.Len()
	}
	nan := math.NaN()
	s.box = make([]boxSummary, n)
	s.y, s.lo, s.hi = make([]float64, n), make([]float64, n), make([]float64, n)
	s.disorder = 0
	var buf []float64
	for i := range n {
		var b boxSummary
		if s.stats != nil {
			var bad bool
			b, bad = statsSummary(s.stats[i])
			if bad {
				s.disorder++
			}
		} else {
			b, buf = summarize(s.samples[i], s.minMax, buf)
		}
		s.box[i] = b
		s.y[i], s.lo[i], s.hi[i] = nan, nan, nan
		if !b.ok {
			continue
		}
		s.y[i], s.lo[i], s.hi[i] = b.med, b.low, b.high
		if len(b.out) > 0 {
			s.lo[i] = math.Min(s.lo[i], b.out[0])
			s.hi[i] = math.Max(s.hi[i], b.out[len(b.out)-1])
		}
	}
}

// checkBox checks a Box's input: exactly one of Samples and Stats (an
// empty Box, with no categories, may set neither), one entry per
// category.
func (s *series) checkBox(n int, desc func() string) error {
	switch {
	case s.samples != nil && s.stats != nil, s.samples == nil && s.stats == nil && n > 0:
		return fmt.Errorf("hyperplot: %s: set one of Samples and Stats", desc())
	case s.samples != nil && len(s.samples) != n:
		return fmt.Errorf("hyperplot: %s: Samples has %d values but X has %d", desc(), len(s.samples), n)
	case s.stats != nil && len(s.stats) != n:
		return fmt.Errorf("hyperplot: %s: Stats has %d values but X has %d", desc(), len(s.stats), n)
	}
	return nil
}

// Part labels of a box's value (docs/design/new-marks.md §4.2), by what
// the series computes: Stats give the five numbers, Samples add the
// count, and Tukey's rule the outliers.
var (
	boxStatsParts  = []string{"Low", "Q1", "Median", "Q3", "High"}
	boxMinMaxParts = []string{"Low", "Q1", "Median", "Q3", "High", "n"}
	boxTukeyParts  = []string{"Low", "Q1", "Median", "Q3", "High", "Outliers", "n"}
)

// boxPartLabels returns the part labels of a Box series.
func (s *series) boxPartLabels() []string {
	switch {
	case s.stats != nil:
		return boxStatsParts
	case s.minMax:
		return boxMinMaxParts
	}
	return boxTukeyParts
}

// boxParts fills out (one entry per boxPartLabels) with the parts of box
// i: the five numbers as formatted values, the outliers as their count
// and up to maxOutlierValues values in parentheses ("2 (21, 40)", "0"
// for none), and the count of samples as a plain integer.
func (p *plan) boxParts(s *series, i int, out []string) {
	b := s.box[i]
	if !b.ok {
		return
	}
	for k, v := range [5]float64{b.low, b.q1, b.med, b.q3, b.high} {
		out[k] = p.yValue(v)
	}
	if s.stats != nil {
		return
	}
	if !s.minMax {
		var o strings.Builder
		o.WriteString(strconv.Itoa(len(b.out)))
		if len(b.out) > 0 {
			o.WriteString(" (")
			for k, v := range b.out[:min(len(b.out), maxOutlierValues)] {
				if k > 0 {
					o.WriteString(", ")
				}
				o.WriteString(p.yValue(v))
			}
			if len(b.out) > maxOutlierValues {
				o.WriteString(", …")
			}
			o.WriteString(")")
		}
		out[5] = o.String()
	}
	out[len(out)-1] = strconv.Itoa(b.n)
}

// writeBox draws a Box: per drawn category, the box with its whiskers and
// caps as one path (always the same commands, so that CSS and the tween
// can interpolate "d"), the median, and the outliers.
func (p *plan) writeBox(w *svg.Writer, s *series, gi, n int) {
	offset, thick := p.groupGeometry(gi, n)
	// Checked: a Box's X is Categories by type, but keep the writer safe.
	cats, ok := s.x.(Categories)
	if !ok {
		return
	}
	for i, cat := range cats {
		b := s.box[i]
		if !b.ok {
			continue
		}
		ci := p.catIdx[cat]
		x0 := p.x.band.MapIndex(ci) + offset
		x1, cx := x0+thick, x0+thick/2
		dx := math.Min(boxStroke/2, thick/2)
		capW := thick / 4
		yLow, yQ1, yMed, yQ3, yHigh := p.yPixel(b.low), p.yPixel(b.q1), p.yPixel(b.med), p.yPixel(b.q3), p.yPixel(b.high)
		d := axisPath{turn: p.turn}
		d.move(x0+dx, yQ3).value(yQ1).key(x1-dx).value(yQ3).close().
			move(cx, yQ1).value(yLow).move(cx-capW, yLow).key(cx+capW).
			move(cx, yQ3).value(yHigh).move(cx-capW, yHigh).key(cx + capW)
		key := s.key + "-" + p.catKey[ci]
		w.Open("path", svg.A("id", p.id+"-b-"+key), svg.A("class", "hp-box"), svg.A("d", d.String()),
			svg.A("fill", "currentColor"), svg.A("fill-opacity", "0.12"), svg.A("stroke", "currentColor"), svg.A("stroke-width", "1.5"))
		w.Elem("title", p.pointTitle(s, i))
		w.Close("path")
		m := axisPath{turn: p.turn}
		m.move(x0+dx, yMed).key(x1 - dx)
		w.Void("path", svg.A("id", p.id+"-m-"+key), svg.A("class", "hp-median"), svg.A("d", m.String()),
			svg.A("fill", "none"), svg.A("stroke", "currentColor"), svg.A("stroke-width", "2"))
		for k, v := range b.out {
			ox, oy := p.xy(cx, p.yPixel(v))
			attrs := []svg.Attr{
				svg.A("class", "hp-outlier"), svg.N("cx", ox), svg.N("cy", oy), svg.A("r", strconv.Itoa(outlierRadius)),
				svg.A("fill", "none"), svg.A("stroke", "currentColor"), svg.A("stroke-width", "1.5"),
			}
			if k >= maxOutlierTitles {
				w.Void("circle", attrs...)
				continue
			}
			w.Open("circle", attrs...)
			w.Elem("title", tipName(s.label)+" · "+p.xValue(s, i)+": outlier "+p.yValue(v))
			w.Close("circle")
		}
	}
}

// describeBoxes returns the description of a box plot, after its chart
// type: the series, the categories, the y axis, how far the whiskers
// reach and how many outliers there are, and how many summaries were
// skipped for being out of order.
func (p *plan) describeBoxes() string {
	var b strings.Builder
	if len(p.series) == 1 {
		b.WriteString(" of " + p.series[0].label)
	} else {
		b.WriteString(" with " + strconv.Itoa(len(p.series)) + " series: ")
		for i, s := range p.series {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(s.label)
		}
		if len(p.cats) > 0 {
			b.WriteString(",")
		}
	}
	switch n := len(p.cats); n {
	case 0:
	case 1:
		b.WriteString(" over 1 category, " + p.cats[0])
	default:
		b.WriteString(" over " + strconv.Itoa(n) + " categories, from " + p.cats[0] + " to " + p.cats[n-1])
	}
	b.WriteString(".")
	disorder := 0
	for _, s := range p.series {
		disorder += s.disorder
	}
	if !p.hasData() {
		b.WriteString(" No data.")
	} else {
		b.WriteString(" " + p.describeY())
		b.WriteString(p.describeWhiskers())
	}
	b.WriteString(p.describeDropped())
	switch disorder {
	case 0:
	case 1:
		b.WriteString(" 1 summary is out of order and not shown.")
	default:
		b.WriteString(" " + strconv.Itoa(disorder) + " summaries are out of order and not shown.")
	}
	return b.String()
}

// describeWhiskers says how far the whiskers of the series drawn from
// samples reach, and how many outliers Tukey's rule found; nothing when
// every series gives Stats, whose whiskers are the caller's.
func (p *plan) describeWhiskers() string {
	var tukey, extremes []string
	outliers := 0
	for _, s := range p.series {
		switch {
		case s.stats != nil:
		case s.minMax:
			extremes = append(extremes, s.label)
		default:
			tukey = append(tukey, s.label)
			for _, bx := range s.box {
				outliers += len(bx.out)
			}
		}
	}
	if len(tukey) == 0 && len(extremes) == 0 {
		return ""
	}
	if len(tukey) == 0 {
		return " Whiskers reach the extremes."
	}
	s := " Whiskers reach 1.5 interquartile ranges"
	if len(extremes) > 0 {
		s += " (the extremes for " + strings.Join(extremes, ", ") + ")"
	}
	switch outliers {
	case 0:
		return s + "; no outliers."
	case 1:
		return s + "; 1 outlier."
	}
	return s + "; " + strconv.Itoa(outliers) + " outliers."
}
