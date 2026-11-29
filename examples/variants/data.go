// The data helpers every page's cards draw with. The data is made up but
// deterministic: a static card's values are a pure function of a series
// name and an index, and a live card's a pure function of a series name
// and an instant, so -now and -utc make every run, recording and export
// show the same charts.
package main

import (
	"hash/fnv"
	"io"
	"math"
	"strconv"
	"time"

	"github.com/ironystock/hyperplot/plot"
)

// ---- Static data -------------------------------------------------------

// start is the first instant of every static time axis.
var start = time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)

// hours returns n hourly instants from start.
func hours(n int) plot.Times {
	ts := make(plot.Times, n)
	for i := range ts {
		ts[i] = start.Add(time.Duration(i) * time.Hour)
	}
	return ts
}

// wave returns n values around base: a slow swing of ±amp/2 plus up to
// ±amp/2 of noise, rounded to one decimal place.
func wave(series string, n int, base, amp float64) []float64 {
	ys := make([]float64, n)
	for i := range ys {
		swing := math.Sin(float64(i) / 4)
		ys[i] = round1(base + amp/2*swing + amp*(noise(series, int64(i))-0.5))
	}
	return ys
}

// ---- Live data ---------------------------------------------------------

// window returns the instants of a sliding window that ends at end,
// truncated to step: one per step over span, plus one step before the
// window, which is drawn clipped so the line reaches the left edge while
// it slides (spec/spec.md §4.4).
func window(end time.Time, span, step time.Duration) plot.Times {
	end = end.Truncate(step)
	n := int(span / step)
	ts := make(plot.Times, n+2)
	for i := range ts {
		ts[i] = end.Add(time.Duration(i-n-1) * step)
	}
	return ts
}

// liveWave returns the value of series at each instant: a slow swing
// plus noise, both functions of the instant's step bucket alone, so a
// value never changes once drawn and every frame agrees with every
// other.
func liveWave(series string, ts plot.Times, step time.Duration, base, amp float64,
) []float64 {
	phase := 6 * noise(series, -1) // each series swings on its own phase
	ys := make([]float64, len(ts))
	for i, t := range ts {
		b := t.Unix() / int64(step/time.Second)
		swing := math.Sin(float64(b)/7 + phase)
		ys[i] = math.Round(base + amp/2*swing + amp*(noise(series, b)-0.5))
	}
	return ys
}

// ---- Zoom --------------------------------------------------------------

// zoomTimes returns the time range a brush card draws: the whole of
// [lo, hi] when z has no time range, else z's range clipped to it and
// widened around its middle to at least least, so a brush of a few
// pixels still shows something.
func zoomTimes(z Zoom, lo, hi time.Time, least time.Duration) (t0, t1 time.Time) {
	t0, t1, ok := z.Times()
	if !ok || !t1.After(lo) || !t0.Before(hi) {
		return lo, hi
	}
	t0, t1 = later(t0, lo), earlier(t1, hi)
	if d := t1.Sub(t0); d < least {
		t0 = t0.Add(d/2 - least/2)
		t0 = earlier(later(t0, lo), hi.Add(-least))
		t1 = t0.Add(least)
	}
	return t0, t1
}

// between returns the index range of xs, sorted, that a chart of
// [t0, t1] draws: every instant inside, plus one on each side, drawn
// clipped so the line reaches both edges (spec/spec.md §4.4).
func between(xs plot.Times, t0, t1 time.Time) (i, j int) {
	for i < len(xs) && xs[i].Before(t0) {
		i++
	}
	j = i
	for j < len(xs) && !xs[j].After(t1) {
		j++
	}
	return max(i-1, 0), min(j+1, len(xs))
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// ---- Numbers -----------------------------------------------------------

// px writes a size for a title: 640, or 412.5.
func px(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// round1 rounds to one decimal place, so tooltips read 21.4, not
// 21.396254.
func round1(v float64) float64 { return math.Round(v*10) / 10 }

// noise is a deterministic number in [0, 1) for a series and an index or
// bucket: FNV-1a of both, finished with the splitmix64 mixer. (FNV-1a
// alone barely changes its high bits when only the last digit changes.)
func noise(series string, i int64) float64 {
	h := fnv.New64a()
	_, _ = io.WriteString(h, series+"/"+strconv.FormatInt(i, 10))
	x := h.Sum64()
	x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	x ^= x >> 31
	return float64(x>>11) / (1 << 53)
}
