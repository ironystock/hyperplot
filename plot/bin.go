package plot

import "math"

// This file holds the pure binning helpers that feed [Cells]: they are
// deterministic, never panic and never modify their arguments, so a
// caller (or another language's port) gets the same bins from the same
// points.

// BinXY counts the points (xs[i], ys[i]) in each cell of the grid Cells
// draws with the same x0, y0, size and cols: cell i, row-major and bottom
// row first, covers [x0+c·size, x0+(c+1)·size) × [y0+r·size,
// y0+(r+1)·size), with c = i % cols and r = i / cols, its edges computed
// as Cells computes them. The last column and the last row are closed, so
// a point on the grid's right or top edge counts in them. Points with a
// missing coordinate (NaN, ±Inf or beyond ±1e300) or outside the grid are
// skipped, and xs and ys are paired up to the shorter of the two.
//
// A cell with no points is NaN, not 0, so that Cells leaves it empty (the
// plot shows through, and it has no tooltip or table row); a caller who
// wants empty cells drawn as zero replaces NaN with 0. BinXY returns nil
// when size is not finite and positive, x0 or y0 is missing, cols or rows
// is below 1, or the grid would hold more than 2,000 cells, the most
// Cells draws.
func BinXY(xs, ys []float64, x0, y0, size float64, cols, rows int) []float64 {
	if !(size > 0) || !valid(size) || !valid(x0) || !valid(y0) || cols < 1 || rows < 1 || cols > maxCells/rows {
		return nil
	}
	g := &cellGrid{x0: x0, y0: y0, size: size, cols: cols, rows: rows}
	if !valid(g.edgeX(cols)) || !valid(g.edgeY(rows)) {
		return nil
	}
	out := make([]float64, cols*rows)
	for i := range out {
		out[i] = math.NaN()
	}
	for i := range min(len(xs), len(ys)) {
		c := binIndex(xs[i], cols, g.edgeX)
		r := binIndex(ys[i], rows, g.edgeY)
		if c < 0 || r < 0 {
			continue
		}
		k := r*cols + c
		if math.IsNaN(out[k]) {
			out[k] = 0
		}
		out[k]++
	}
	return out
}

// binIndex returns the bin of v among n bins whose edges edge(0) to
// edge(n) ascend, the last bin closed, or -1 when v is missing or outside.
// The index is first estimated, then moved to the bin whose computed
// edges hold v, so that a value on an edge always lands where the edges
// drawn for it say.
func binIndex(v float64, n int, edge func(int) float64) int {
	lo, hi := edge(0), edge(n)
	if !valid(v) || v < lo || v > hi {
		return -1
	}
	if v == hi {
		return n - 1
	}
	i := int(math.Floor(float64(n) * ((v - lo) / (hi - lo))))
	i = max(0, min(i, n-1))
	for i > 0 && v < edge(i) {
		i--
	}
	for i < n-1 && v >= edge(i+1) {
		i++
	}
	return i
}

// Ratio returns num[i]/den[i] for each cell, a rate such as goals per
// shot, with one entry per entry of den. A cell is NaN, empty, where its
// denominator is missing (NaN, ±Inf or beyond ±1e300), zero, or below
// minDen, so that a cell of one goal from one shot does not read as the
// hottest. A NaN numerator over a valid denominator (as [BinXY] gives a
// cell with shots but no goals), or a missing num entry past its end,
// counts as 0: no goals from 12 shots is 0%, the lowest step, not an
// empty cell. A numerator of ±Inf, or a ratio beyond ±1e300, is NaN.
func Ratio(num, den []float64, minDen float64) []float64 {
	out := make([]float64, len(den))
	for i, d := range den {
		out[i] = math.NaN()
		if !valid(d) || d == 0 || d < minDen {
			continue
		}
		n := 0.0
		if i < len(num) && !math.IsNaN(num[i]) {
			n = num[i]
		}
		if r := n / d; valid(r) {
			out[i] = r
		}
	}
	return out
}

// niceMantissas are the step mantissas NiceThresholds picks from, times a
// power of ten: steps of 1, 2, 2.5 and 5.
var niceMantissas = [...]float64{10, 20, 25, 50, 100}

// NiceThresholds returns n-1 ascending, round edges that split the range
// of the valid values (NaN, ±Inf and those beyond ±1e300 are ignored)
// into n steps of equal width: a step of 1, 2, 2.5 or 5 times a power of
// ten, the first edge one step above a multiple of the step at or below
// the smallest value. Its result is valid as [Cells.Thresholds].
//
// Thresholds decide the colors, so a live chart should not recompute them
// for every frame, or a cell would change color while its value does not:
// run NiceThresholds once per period (a game, a season) over that period's
// values, or over a reference set, and pass its result to every frame.
//
// n must be 2 to 7, the steps the ramp has; NiceThresholds returns nil
// otherwise, when no value is valid, and when the values are too large
// for their spread to give n-1 distinct edges. A single distinct value v
// is spread over v to 2v (0 to 1 for zero).
func NiceThresholds(values []float64, n int) []float64 {
	if n < 2 || n > 7 {
		return nil
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range values {
		if valid(v) {
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
	}
	if lo > hi {
		return nil
	}
	if lo == hi {
		if lo == 0 {
			hi = 1
		} else {
			lo, hi = math.Min(lo, 2*lo), math.Max(lo, 2*lo)
		}
	}
	raw := (hi - lo) / float64(n)
	if !valid(raw) || raw == 0 {
		return nil
	}
	// step = m × 10^e, with m from niceMantissas: the smallest that is at
	// least raw and whose n steps from the base reach hi.
	e := int(math.Floor(math.Log10(raw))) - 1
	for range 4 {
		for _, m := range niceMantissas {
			step := m * math.Pow10(e)
			if step < raw {
				continue
			}
			k := math.Floor(lo / step)
			if (k+float64(n))*step < hi {
				continue
			}
			edges := make([]float64, n-1)
			for i := range edges {
				edges[i] = decimal((k+float64(i+1))*m, e)
			}
			for i, t := range edges {
				if !valid(t) || i > 0 && !(t > edges[i-1]) {
					return nil
				}
			}
			return edges
		}
		e++
	}
	return nil
}

// decimal returns the number n × 10^e, for an integer n, correctly
// rounded, so that an edge such as 0.3 prints as 0.3, not
// 0.30000000000000004.
func decimal(n float64, e int) float64 {
	if e >= 0 {
		return n * math.Pow10(e)
	}
	return n / math.Pow10(-e)
}
