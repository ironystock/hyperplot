package plot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
)

// catSeries is one series of an element chart whose marks share their
// categories, as Radars share their spokes and Units their rows.
type catSeries struct {
	name string    // the mark's Name, "" for none
	y    []float64 // one value per category of the chart, NaN for none
}

// catMark is what such a mark was given: its own categories, and a value
// for each.
type catMark struct {
	name  string
	x     Categories
	y     []float64
	slot  int
	class string
}

// countError is the error of a chart with more of something than its
// mark can tell apart, an ErrTooManySeries with a message of its own.
type countError struct{ msg string }

func (e countError) Error() string { return e.msg }
func (countError) Unwrap() error   { return ErrTooManySeries }

// shareError is the error of a chart in which the mark at i and the mark at
// j cannot be drawn together, for the reason why. It names the later first.
func shareError(marks []markView, i, j int, why string) error {
	return fmt.Errorf("hyperplot: %s cannot share a chart with %s: %s", marks[max(i, j)].desc(), marks[min(i, j)].desc(), why)
}

// catSeries checks ms, which are the data of marks, and returns them as
// series over the chart's categories, X.Categories or those of the marks in
// the order in which they first appear, which become p.cats, with the group and the table column of each.
func (p *plan) catSeries(marks []markView, ms []catMark) ([]catSeries, []elGroup, []headCol, error) {
	idx := map[string]int{}
	list, err := p.c.catList()
	if err != nil {
		return nil, nil, nil, err
	}
	for i, c := range list {
		idx[c] = i
	}
	p.cats = append(p.cats, list...)
	xs := make([]Categories, len(ms))
	slots := make([]int, len(ms))
	groups := make([]elGroup, len(ms))
	cols := make([]headCol, len(ms))
	for i, m := range ms {
		pre := "hyperplot: " + marks[i].desc() + ": "
		css, err := authorClass(m.class, pre)
		if err != nil {
			return nil, nil, nil, err
		}
		if slots[i] = m.slot; m.slot < 0 || m.slot > maxSeries {
			return nil, nil, nil, fmt.Errorf("%sSlot %d is outside 1–8 (0 picks one)", pre, m.slot)
		}
		if len(m.x) != len(m.y) {
			return nil, nil, nil, fmt.Errorf("%sX has %d values but Y has %d", pre, len(m.x), len(m.y))
		}
		xs[i] = validCategories(m.x)
		seen := make(map[string]bool, len(xs[i]))
		for _, c := range xs[i] {
			if seen[c] {
				return nil, nil, nil, fmt.Errorf("%scategory %q appears more than once", pre, c)
			}
			seen[c] = true
			if _, ok := idx[c]; !ok && list == nil {
				idx[c] = len(p.cats)
				p.cats = append(p.cats, c)
			}
		}
		name := validText(m.name)
		groups[i] = elGroup{name: name, id: name, class: css}
		if name == "" { // as an unnamed series (spec/spec.md §4.1)
			groups[i].name, groups[i].id = "Series "+strconv.Itoa(i+1), "#"+strconv.Itoa(i)
		}
		cols[i] = headCol{label: groups[i].name}
	}
	if a, b, ok := fillSlots(slots); !ok {
		return nil, nil, nil, fmt.Errorf("hyperplot: %s and %s are both pinned to Slot %d", marks[a].desc(), marks[b].desc(), slots[a])
	}
	p.tickOptions()
	ss := make([]catSeries, len(ms))
	for i, m := range ms {
		groups[i].slot = slots[i]
		ss[i] = catSeries{name: m.name, y: slices.Repeat([]float64{math.NaN()}, len(p.cats))}
		for j, c := range xs[i] {
			if k, ok := idx[c]; ok {
				ss[i].y[k] = m.y[j]
			}
		}
	}
	return ss, groups, cols, nil
}

// catRows returns a row per category whose target, a class hp-hit, lies
// outside every group and so reads every series; drawn says which values
// are not missing.
func (p *plan) catRows(ss []catSeries, groups []elGroup, drawn func(float64) bool) []elRow {
	rows := make([]elRow, len(p.cats))
	for i, c := range p.cats {
		vs := make([]elValue, len(ss))
		for j, s := range ss {
			text := missing
			if drawn(s.y[i]) {
				text = p.yValue(s.y[i])
			}
			vs[j] = elValue{slot: groups[j].slot, name: groups[j].name, parts: []string{text}}
		}
		rows[i] = elRow{t: c, k: c, values: vs, group: -1, class: "hp-hit", paint: bandPaint}
	}
	return rows
}

// seriesPhrase names the series of a description: " of Women", " with 2
// series: Women, Men", or "" for one without a name.
func seriesPhrase(ss []catSeries, groups []elGroup) string {
	if len(groups) == 1 {
		if ss[0].name == "" {
			return ""
		}
		return " of " + groups[0].name
	}
	s := " with " + strconv.Itoa(len(groups)) + " series: "
	for i, g := range groups {
		if i > 0 {
			s += ", "
		}
		s += g.name
	}
	return s
}

// catTitle is the native title of what series j draws for row i.
func (p *plan) catTitle(i, j int) string {
	v := p.el.row(i).v[j]
	if v.value == missing {
		v.value = "no data"
	}
	return v.name + " · " + p.el.rows[i].t + ": " + v.value
}

// describeValues is what a description says of values from lo to hi.
func (p *plan) describeValues(lo, hi float64) string {
	if lo == hi {
		return " Every value is " + p.yValue(lo)
	}
	return " Values " + p.yNumber(lo) + " to " + p.yValue(hi)
}
