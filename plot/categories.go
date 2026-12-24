package plot

import (
	"fmt"
	"math"
	"slices"
)

// This file is Axis.Categories: a band axis with a list of categories of
// its own, in place of those its marks have in the order in which they
// first appear.

// catList returns X.Categories as the client sees them (see
// validCategories), nil when it is not set.
func (c *Chart) catList() (Categories, error) {
	list := validCategories(c.X.Categories)
	if len(list) == 0 {
		return nil, nil
	}
	if c.X.Log {
		return nil, fmt.Errorf("hyperplot: X.Categories cannot be combined with Log")
	}
	seen := make(map[string]bool, len(list))
	for _, v := range list {
		if seen[v] {
			return nil, fmt.Errorf("hyperplot: X.Categories lists %q more than once", v)
		}
		seen[v] = true
	}
	return list, nil
}

// checkCatList checks that a chart with the categories list draws only
// marks over Categories. It judges a column by its type, so that a live
// chart does not fail on its first point.
func (p *plan) checkCatList() error {
	for _, s := range p.series {
		k := xBand
		switch {
		case s.x != nil:
			k = s.x.kind()
		case s.kind == kindBins, s.kind == kindCells:
			k = xLinear
		}
		if k != xBand {
			return fmt.Errorf("hyperplot: X.Categories needs Categories x values; %s has %s", markDesc(s.mark, s.kind.String(), s.name), k)
		}
	}
	return nil
}

// useCatList makes list the categories of a chart on axes: every series
// keeps its points in them, in the order of the axis, and the rest of the
// pipeline never sees another category.
func (p *plan) useCatList(list Categories) error {
	at := make(map[string]int, len(list))
	for i, c := range list {
		at[c] = i
	}
	for _, s := range p.series {
		cats, _ := s.x.(Categories)
		switch s.kind {
		case kindWaterfall:
			// Each step starts where the one before it ended.
			if err := inOrder(cats, at); err != nil {
				return fmt.Errorf("hyperplot: %s: %w", markDesc(s.mark, s.kind.String(), s.name), err)
			}
			continue
		case kindDumbbell, kindDiverging:
			// One value per category of the chart, NaN for none: their
			// marks are read side by side, by position.
			y := slices.Repeat([]float64{math.NaN()}, len(list))
			for i, c := range cats {
				if j, ok := at[c]; ok {
					y[j] = s.y[i]
				}
			}
			s.x, s.y = list, y
			continue
		}
		var keep []int
		same, last := true, -1
		for i, c := range cats {
			j, ok := at[c]
			if ok {
				keep = append(keep, i)
			}
			same = same && ok && j >= last
			last = j
		}
		if same {
			continue
		}
		slices.SortStableFunc(keep, func(a, b int) int { return at[cats[a]] - at[cats[b]] })
		s.pick(keep)
	}
	return nil
}

// inOrder checks that every category of cats is listed, in the order of
// at, for a mark whose values follow from the ones before them.
func inOrder(cats Categories, at map[string]int) error {
	for i, c := range cats {
		j, ok := at[c]
		switch {
		case !ok:
			return fmt.Errorf("X.Categories leaves out %q; list every step, since each follows from the one before", c)
		case i > 0 && j < at[cats[i-1]]:
			return fmt.Errorf("X.Categories lists %q before %q; keep the order of the steps, since each follows from the one before", c, cats[i-1])
		}
	}
	return nil
}

// pickOf returns the elements of v at keep, or nil for a nil v.
func pickOf[T any](v []T, keep []int) []T {
	if v == nil {
		return nil
	}
	out := make([]T, len(keep))
	for i, k := range keep {
		out[i] = v[k]
	}
	return out
}

// pick makes s a series of its points at keep, in that order. It copies the
// columns, which are the caller's, and the functions that are given a
// point's index still get the caller's.
func (s *series) pick(keep []int) {
	s.x = Categories(pickOf(s.x.(Categories), keep))
	s.y = pickOf(s.y, keep)
	for _, col := range []*[]float64{&s.base, &s.open, &s.high, &s.low, &s.size, &s.target} {
		*col = pickOf(*col, keep)
	}
	for _, col := range []*[]string{&s.labels, &s.classes, &s.keys, &s.symNames, &s.headings} {
		*col = pickOf(*col, keep)
	}
	s.syms = pickOf(s.syms, keep)
	s.samples, s.stats = pickOf(s.samples, keep), pickOf(s.stats, keep)
	if f := s.labelFmt; f != nil {
		s.labelFmt = func(i int, label string) string { return f(keep[i], label) }
	}
	if f := s.valueFmt; f != nil {
		s.valueFmt = func(i int, y float64) string { return f(keep[i], y) }
	}
	if f := s.xFmt; f != nil {
		s.xFmt = func(i int, x string) string { return f(keep[i], x) }
	}
}
