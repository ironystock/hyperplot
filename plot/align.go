package plot

import (
	"fmt"
	"math"
	"math/bits"
	"reflect"
	"slices"
	"strings"
	"time"
)

// This file is Align: small multiples (docs/DESIGN.md "Small multiples").
// It plans every chart as Render would, reads from the plans what each
// chart alone would draw, and writes what they are to share into copies of
// the charts, as fields a caller could set. The two things no field can say
// go into Axis.shared.

// Share selects the axes whose scales [Align] makes the same in every
// chart.
type Share int

const (
	// ShareXY shares both axes: the default, and the fairest comparison.
	ShareXY Share = iota
	// ShareX shares X alone: each chart fits its own Y domain, to compare
	// shapes. Say so on the page; a reader takes the heights for equal.
	ShareX
	// ShareY shares Y alone.
	ShareY
	// ShareNone shares no axis. The plots still line up, and a name still
	// has one color.
	ShareNone
)

const (
	// maxPanels is the most charts Align takes.
	maxPanels = 64
	// maxAlignPasses bounds Align's searches for domains that hold every
	// bubble and for margins that hold every label. Both only ever grow,
	// and settle in two or three passes. (Round plots have margins of their
	// own; see commonRound.)
	maxAlignPasses = 8
)

// Align returns copies of charts set to be read side by side, as small
// multiples: one panel per region, host or customer, instead of the ninth
// series ([ErrTooManySeries]). A page lays the panels out; each stays a
// chart of its own, with its own name, table, tooltips and gestures.
//
//	panels, err := plot.Align([]plot.Chart{eu, us, apac}, plot.ShareXY)
//
// What the copies share:
//
//   - Scales, of the axes share names. A numeric or time axis gets as its
//     Domain or TimeDomain the least that holds every chart's own: its data,
//     zero where a chart draws bars or areas, room for bubbles, and a domain
//     a chart fixes, rounded once. When the fixed domains hold all the rest,
//     theirs is used as it is. Categories get one X.Categories list, in
//     which each chart keeps its order as far as they agree; a category a
//     chart lacks keeps an empty place there.
//   - Colors. A series name has one slot in every chart: the one a chart
//     pins it to, or the lowest free one in order of appearance. A slice of
//     a [Pie] and a group of a [Treemap] are named the same way. The dots of
//     [Dumbbell] marks have one shape per name too.
//   - The place of the plot. MinMargins are the widest any chart needs, so
//     that the plots of charts of one Width and Height have one size and
//     position, and those of charts of other sizes start and end as far from
//     the edges. Charts on axes line up with each other, and so do treemaps.
//     Pies, gauges and radars line up each with those of their kind and of
//     their Width and Height: one of another size has nothing to line up
//     with them, and is drawn as large as it has room for.
//
// Axes are shared by their role, not by their place, so a chart with
// Horizontal shares its categories as X and its values as Y. Marks without
// axes share what they have of them:
//
//   - A [Heatmap] shares its columns as X, and its rows and Thresholds, and
//     so its colors, as Y.
//   - [Radar] marks share their spokes as X and the scale of their rings as
//     Y, with other radars only.
//   - [Units] share their categories as X, and what an icon stands for (the
//     largest Per any chart needs) as Y.
//   - A [Funnel] shares its stages as X. Its bars are fractions of its own
//     largest value, whatever share says.
//   - A [Pie], a [Treemap] and a [Gauge] have no axis to share: give gauges
//     one Min and Max yourself.
//
// Bubbles have one Bubble.Max unless share is ShareNone; give the charts one
// Bubble.Radius too.
//
// A chart without data takes part: it draws the shared axes, says "No data"
// and adds no values to the domains, though its marks still ask for zero, as
// bars do, or for zero in the middle, as [Diverging] does. A chart alone, or
// the only one of its kind, has nothing to share but its colors, and is
// otherwise drawn as it was.
//
// Give each chart an ID, and a Title that names its panel ("Spend, EU"),
// since both default to what the charts have in common. For a live page,
// align all charts of a figure on every render: when a shared domain moves,
// every panel has changed. Fix the domains (Domain, TimeDomain or
// Categories, the same in every chart) to update one panel alone.
//
// Align does not modify charts or their marks; the copies share the data
// columns with them. It returns an error for no charts or more than 64, a
// chart that cannot be rendered (naming it: "hyperplot: chart 2: …"), an
// unknown share, x values of different kinds or a log and a linear axis
// where the axis is shared, one name pinned to two slots or two to one,
// more than eight names in all (an [ErrTooManySeries]), Thresholds that
// differ between Heatmaps that share Y, and categories that contradict the
// order of a [Waterfall]'s or a [Funnel]'s steps.
func Align(charts []Chart, share Share) ([]Chart, error) {
	if n := len(charts); n < 1 || n > maxPanels {
		return nil, fmt.Errorf("hyperplot: Align takes 1 to %d charts, not %d", maxPanels, n)
	}
	if share < ShareXY || share > ShareNone {
		return nil, fmt.Errorf("hyperplot: unknown Share %d", share)
	}
	a := &aligner{
		out:   make([]Chart, len(charts)),
		plans: make([]*plan, len(charts)),
		x:     share == ShareXY || share == ShareX,
		y:     share == ShareXY || share == ShareY,
	}
	for i := range charts {
		a.out[i] = charts[i]
		a.out[i].Marks = slices.Clone(charts[i].Marks)
		p, err := preparePlan(&charts[i])
		if err != nil {
			return nil, chartError{i, err}
		}
		a.plans[i] = p
	}
	if err := a.slots(); err != nil {
		return nil, err
	}
	a.shapes()
	if len(charts) == 1 {
		return a.out, nil // nothing to share: it draws its own scales
	}
	if a.x {
		if err := a.xKinds(); err != nil {
			return nil, err
		}
		a.categories()
	}
	if err := a.domains(); err != nil {
		return nil, err
	}
	if a.y {
		a.radars()
		if err := a.heatmaps(); err != nil {
			return nil, err
		}
	}
	if err := a.lineUp(); err != nil {
		return nil, err
	}
	return a.out, nil
}

// aligner is the state of one Align: the charts it returns, the plan of
// each chart as it was given (a chart on axes not laid out yet, see
// preparePlan), and which axes it shares.
type aligner struct {
	out   []Chart
	plans []*plan
	x, y  bool
}

// chartError is an error in chart i of those given to Align.
type chartError struct {
	i   int
	err error
}

func (e chartError) Error() string {
	return fmt.Sprintf("hyperplot: chart %d: %s", e.i, strings.TrimPrefix(e.err.Error(), "hyperplot: "))
}
func (e chartError) Unwrap() error { return e.err }

// sharedAxis is what an axis has from the charts Align aligned its chart
// with, beyond its public fields. The zero value is an axis of its own.
type sharedAxis struct {
	// kind is the kind of the x axis: a chart without x values of its own,
	// which would draw none, draws that one.
	kind xKind
	// sizes says that the charts draw Diverging bars on the y axis, whose
	// ticks give sizes, without a sign: a chart without series, which would
	// give values, does as they do.
	sizes bool
	// step is the tick step of a linear domain that bubbles extended, which
	// ends on no round number (see linearTicks); 0 for none. It is the step
	// of the domain of, and no other's: a caller may set the axis another.
	step float64
	// of is the domain Align gave the axis. It holds all that the chart
	// draws, so what an axis checks of a caller's domain holds for it.
	of [2]float64
}

// aligned reports whether the axis has a domain that Align gave it.
func (a *Axis) aligned() bool { return a.Domain == a.shared.of && a.Domain[0] != a.Domain[1] }

// sharedStep returns the tick step Align gave the axis with its Domain, or
// 0 for a domain that is not Align's.
func (a *Axis) sharedStep() float64 {
	if a.Domain != a.shared.of {
		return 0
	}
	return a.shared.step
}

// colorName is what a color stands for: a series' name and how many series
// of that name come before it in its chart, or for a series without a name
// its place among the series.
type colorName struct {
	name string
	n    int
}

func (c colorName) String() string {
	if c.name == "" {
		return fmt.Sprintf("series %d", c.n+1)
	}
	return fmt.Sprintf("%q", c.name)
}

// colorUse is one place where a chart uses a color.
type colorUse struct {
	colorName
	chart   int
	desc    string    // the mark, for errors
	pin     int       // the slot the caller pinned it to, 0 for none
	neutral bool      // drawn in neutral ink: it takes a slot after all others
	set     func(int) // pins it in the chart Align returns
}

// slots pins every series name to one slot in all charts.
func (a *aligner) slots() error {
	var uses []colorUse
	for i := range a.out {
		uses = append(uses, colorUses(i, &a.out[i])...)
	}
	slices.SortStableFunc(uses, func(a, b colorUse) int {
		switch {
		case a.neutral == b.neutral:
			return 0
		case b.neutral:
			return -1
		}
		return 1
	})
	at := map[colorName]int{} // the index of each name in slots
	var slots []int
	var pinned []colorUse // the use that pinned it
	for _, u := range uses {
		k, ok := at[u.colorName]
		if !ok {
			k = len(slots)
			at[u.colorName] = k
			slots, pinned = append(slots, 0), append(pinned, colorUse{})
		}
		if u.pin == 0 || u.pin == slots[k] {
			continue
		}
		was := pinned[k]
		for j := range slots {
			if slots[j] == u.pin {
				was = pinned[j]
			}
		}
		if was.pin != 0 {
			return chartError{u.chart, fmt.Errorf("%s: slot %d, but chart %d pins %s to slot %d", u.desc, u.pin, was.chart, was.colorName, was.pin)}
		}
		slots[k], pinned[k] = u.pin, u
	}
	if n := len(slots); n > maxSeries {
		return countError{fmt.Sprintf("hyperplot: the charts have %d series names; at most %d can be told apart by color, so name each series for what it measures and say in Title what sets its chart apart", n, maxSeries)}
	}
	fillSlots(slots) // no two pins are the same
	for _, u := range uses {
		u.set(slots[at[u.colorName]])
	}
	return nil
}

// shapes gives the Dumbbells of one name one shape in all charts, as slots
// gives them one color: the Symbol the first chart that sets one has, or the
// first shape free in order of appearance. A chart that sets another keeps it,
// and one that has the shape for another name already picks its own.
func (a *aligner) shapes() {
	type use struct{ chart, mark, name int }
	var uses []use
	var names []string // the symbol of each name
	at := map[colorName]int{}
	taken := make([]map[string]bool, len(a.out))
	for i := range a.out {
		seen := map[string]int{}
		taken[i] = map[string]bool{}
		for k, mark := range a.out[i].Marks {
			m, ok := mark.(Dumbbell) // slots has replaced pointers
			if !ok {
				continue
			}
			c := colorName{name: validText(m.Name)}
			c.n = seen[c.name]
			seen[c.name]++
			j, ok := at[c]
			if !ok {
				j = len(names)
				at[c], names = j, append(names, "")
			}
			if names[j] == "" {
				names[j] = m.Symbol
			}
			if m.Symbol == "" {
				uses = append(uses, use{i, k, j})
			} else {
				taken[i][m.Symbol] = true
			}
		}
	}
	fillShapes(names)
	for _, u := range uses {
		if taken[u.chart][names[u.name]] {
			continue
		}
		taken[u.chart][names[u.name]] = true
		m := a.out[u.chart].Marks[u.mark].(Dumbbell)
		m.Symbol = names[u.name]
		a.out[u.chart].Marks[u.mark] = m
	}
}

// colorUses returns the colors of chart i, c, whose marks are valid and c's
// own to change.
func colorUses(i int, c *Chart) []colorUse {
	views, _ := viewMarks(c.Marks) // planned before: no error
	var out []colorUse
	seen := map[string]int{}
	add := func(u colorUse) {
		u.chart = i
		if u.name == "" {
			u.n = len(out)
		} else {
			u.n = seen[u.name]
			seen[u.name]++
		}
		out = append(out, u)
	}
	for k, v := range views {
		switch m := v.el.(type) {
		case *heatmap: // the ramp's colors, not a slot's
		case *pie:
			pins := make([]int, len(m.X))
			copy(pins, m.Slots)
			set := m.Pie
			set.Slots = make([]int, len(m.X))
			c.Marks[k] = set
			x, other := validCategories(m.X), validText(m.Other)
			for j, cat := range x {
				add(colorUse{
					colorName: colorName{name: cat}, desc: fmt.Sprintf("%s: category %q", v.desc(), cat),
					pin: pins[j], neutral: other != "" && cat == other,
					set: func(slot int) { set.Slots[j] = slot },
				})
			}
		default:
			if v.s == nil && v.el == nil {
				continue // an annotation
			}
			mark := reflect.Indirect(reflect.ValueOf(c.Marks[k]))
			name := v.name()
			if _, ok := m.(*gauge); ok && name == "" {
				name = c.Y.Label // which then names its series
			}
			add(colorUse{
				colorName: colorName{name: validText(name)}, desc: v.desc(),
				pin: int(mark.FieldByName("Slot").Int()), neutral: v.s != nil && v.s.neutral,
				set: func(slot int) {
					m := reflect.New(mark.Type()).Elem()
					m.Set(mark)
					m.FieldByName("Slot").SetInt(int64(slot))
					c.Marks[k] = m.Interface().(Mark)
				},
			})
		}
	}
	return out
}

// onAxes returns the indices of the charts that are drawn on axes.
func (a *aligner) onAxes() []int {
	var is []int
	for i, p := range a.plans {
		if p.el == nil {
			is = append(is, i)
		}
	}
	return is
}

// xKindOf returns the kind of a chart's x axis, by the types of its
// columns, and the mark that sets it; xNone for a chart that has none, or
// none yet.
func (p *plan) xKindOf() (xKind, string) {
	if p.el != nil {
		switch p.el.mark.(type) {
		case *funnel, *heatmap, *radar, *units:
			return xBand, p.el.marks[0].desc()
		}
		return xNone, ""
	}
	if len(p.c.X.Categories) > 0 {
		return xBand, "X.Categories"
	}
	for _, s := range p.series {
		if s.x != nil {
			return s.x.kind(), markDesc(s.mark, s.kind.String(), s.name)
		}
	}
	if p.xk != xNone { // Horizontal, or shared before
		return p.xk, "the chart"
	}
	for _, an := range p.annots {
		if v := an.xValues(); valuesLen(v) > 0 {
			return v.kind(), an.desc()
		}
	}
	return xNone, ""
}

// xKinds checks that the charts have one kind of x values, and gives it to
// those without any, once there is a chart that has.
func (a *aligner) xKinds() error {
	kind, first := xNone, 0
	drawn := false
	for i, p := range a.plans {
		drawn = drawn || p.xk != xNone || len(p.cats) > 0
		k, what := p.xKindOf()
		switch {
		case k == xNone:
		case kind == xNone:
			kind, first = k, i
		case k != kind:
			return chartError{i, fmt.Errorf("%s has %s x values, but chart %d has %s; charts that share X need one kind", what, k, first, kind)}
		}
	}
	if !drawn {
		return nil
	}
	for _, i := range a.onAxes() {
		a.out[i].X.shared.kind = kind
	}
	return nil
}

// categories gives the charts over categories one list of them.
func (a *aligner) categories() {
	var lists [][]string
	for _, p := range a.plans {
		lists = append(lists, p.cats)
	}
	all := mergeOrder(lists)
	if len(all) == 0 {
		return
	}
	for i, p := range a.plans {
		if k, _ := p.xKindOf(); k == xBand || k == xNone && p.el == nil {
			a.out[i].X.Categories = slices.Clone(all)
		}
	}
}

// mergeOrder returns the distinct strings of lists in one order, in which
// every list keeps its own, so that months stay in order when each list lacks
// some of them. Where two lists contradict each other, the earlier one wins.
func mergeOrder(lists [][]string) []string {
	all := insertOrder(lists)
	at := make(map[string]int, len(all))
	for i, s := range all {
		at[s] = i
	}
	kept := !slices.ContainsFunc(lists, func(list []string) bool {
		return !slices.IsSortedFunc(list, func(a, b string) int { return at[a] - at[b] })
	})
	if kept {
		return all
	}

	// before[i] is the set of strings that come before all[i], as bits, by
	// the lists read so far and what follows from them.
	words := (len(all) + 63) / 64
	before := make([][]uint64, len(all))
	for i := range before {
		before[i] = make([]uint64, words)
	}
	has := func(set []uint64, i int) bool { return set[i/64]>>(i%64)&1 != 0 }
	for _, list := range lists {
		for k := 1; k < len(list); k++ {
			a, b := at[list[k-1]], at[list[k]]
			if a == b || has(before[a], b) || has(before[b], a) {
				continue // an earlier list has them so, or the other way round
			}
			for i, set := range before {
				if i != b && !has(set, b) {
					continue
				}
				set[a/64] |= 1 << (a % 64)
				for w, more := range before[a] {
					set[w] |= more
				}
			}
		}
	}
	// Each string in turn, after those that come before it.
	placed := make([]uint64, words)
	out := make([]string, 0, len(all))
	var place func(i int)
	place = func(i int) {
		for w := range words {
			for before[i][w]&^placed[w] != 0 {
				place(64*w + bits.TrailingZeros64(before[i][w]&^placed[w]))
			}
		}
		placed[i/64] |= 1 << (i % 64)
		out = append(out, all[i])
	}
	for i := range all {
		if !has(placed, i) {
			place(i)
		}
	}
	return out
}

// insertOrder returns the distinct strings of lists. The first list keeps its
// order; a string that is new in a later one goes straight after the one
// before it there, or, at the start of the list, before the next one known.
// A list may tell too late what comes first of two strings that the lists
// before it left open: mergeOrder puts that right.
func insertOrder(lists [][]string) []string {
	type node struct {
		s          string
		prev, next int
	}
	nodes := []node{{}} // a ring, from nodes[0]
	at := map[string]int{}
	insert := func(s string, after int) int {
		i := len(nodes)
		nodes = append(nodes, node{s, after, nodes[after].next})
		nodes[nodes[after].next].prev = i
		nodes[after].next = i
		at[s] = i
		return i
	}
	for _, list := range lists {
		last := nodes[0].prev // for a list with nothing known: the end
		if k := slices.IndexFunc(list, func(s string) bool { return at[s] != 0 }); k >= 0 {
			last = nodes[at[list[k]]].prev
		}
		for _, s := range list {
			if i := at[s]; i != 0 {
				last = i
			} else {
				last = insert(s, last)
			}
		}
	}
	var out []string
	for i := nodes[0].next; i != 0; i = nodes[i].next {
		out = append(out, nodes[i].s)
	}
	return out
}

// extent is a union of domains.
type extent struct{ lo, hi float64 }

func noExtent() extent { return extent{math.Inf(1), math.Inf(-1)} }

func (e *extent) add(lo, hi float64) {
	e.lo, e.hi = math.Min(e.lo, math.Min(lo, hi)), math.Max(e.hi, math.Max(lo, hi))
}

// domains gives the charts on axes one Y domain, one X domain and one
// largest bubble, each where it is shared. One alone keeps its own.
func (a *aligner) domains() error {
	is := a.onAxes()
	if len(is) < 2 {
		return nil
	}
	if a.x || a.y {
		most := 0.0
		for _, i := range is {
			if p := a.plans[i]; p.sized {
				most = math.Max(most, p.bubMax)
			}
		}
		for _, i := range is {
			if p := a.plans[i]; p.sized {
				p.bubMax = most
				a.out[i].Bubble.Max = most
			}
		}
	}
	for _, i := range is {
		for _, ax := range []struct {
			name   string
			shared bool
			a, b   bool
		}{
			{"X", a.x && a.out[i].X.shared.kind == xLinear, a.out[i].X.Log, a.out[is[0]].X.Log},
			{"Y", a.y, a.out[i].Y.Log, a.out[is[0]].Y.Log},
		} {
			if ax.shared && ax.a != ax.b {
				names := map[bool]string{false: "linear", true: "log"}
				return chartError{i, fmt.Errorf("the %s axis is %s, but chart %d's is %s; charts that share it need one scale", ax.name, names[ax.a], is[0], names[ax.b])}
			}
		}
	}

	// Each chart is planned again as if the data of all were its own.
	y, yFixed := noExtent(), noExtent()
	x, xFixed := noExtent(), noExtent()
	var t, tFixed timeExtent
	var zeroY, zeroX, centered, wholeX bool
	var xPad float64
	kind := xNone
	if a.x {
		kind = a.out[is[0]].X.shared.kind
	}
	for _, i := range is {
		p := a.plans[i]
		if d := p.c.Y.Domain; d[0] != d[1] {
			yFixed.add(d[0], d[1])
			y.add(d[0], d[1])
		} else {
			if p.yLo <= p.yHi {
				y.add(p.yLo, p.yHi)
			}
			zeroY, centered = zeroY || p.zeroY, centered || p.centered
		}
		switch d, td := p.c.X.Domain, p.c.X.TimeDomain; {
		case kind == xTime && !td[0].IsZero() && !td[1].IsZero():
			tFixed.add(td[0])
			tFixed.add(td[1])
			t.add(td[0])
			t.add(td[1])
		case kind == xTime && p.hasX:
			t.add(p.tPad.before(p.tMin))
			t.add(p.tPad.after(p.tMax))
		case kind == xLinear && d[0] != d[1]:
			xFixed.add(d[0], d[1])
			x.add(d[0], d[1])
		case kind == xLinear:
			if p.xMin <= p.xMax {
				x.add(p.xMin, p.xMax)
			}
			zeroX, wholeX = zeroX || p.zeroX, wholeX || p.wholeX
			xPad = math.Max(xPad, p.xPad)
		}
	}
	// A fixed domain that holds everything is the caller's choice.
	within := func(e, fixed extent, zero bool) bool {
		return fixed.lo < fixed.hi && e == fixed && (!zero || e.lo <= 0 && e.hi >= 0)
	}
	fixedY := a.y && within(y, yFixed, zeroY) && !centered
	fixedX := a.x && kind == xLinear && within(x, xFixed, zeroX)
	fixedT := a.x && kind == xTime && tFixed.ok && t.equal(tFixed)

	joint := make([]*plan, len(is))
	for k, i := range is {
		q := *a.plans[i]
		c := *q.c
		q.c = &c
		if a.y {
			q.yLo, q.yHi, q.zeroY, q.centered = y.lo, y.hi, zeroY, centered
			if c.Y.Domain = ([2]float64{}); fixedY {
				c.Y.Domain = [2]float64{y.lo, y.hi}
			}
		}
		if kind != xNone {
			q.xk = kind
			q.xMin, q.xMax, q.zeroX, q.wholeX, q.xPad = x.lo, x.hi, zeroX, wholeX, xPad
			q.tMin, q.tMax, q.hasX, q.tPad = t.lo, t.hi, x.lo <= x.hi || t.ok, xGap{}
			c.X.Domain, c.X.TimeDomain = [2]float64{}, [2]time.Time{}
			if fixedX {
				c.X.Domain = [2]float64{x.lo, x.hi}
			}
			if fixedT {
				c.X.TimeDomain = [2]time.Time{t.lo, t.hi}
			}
		}
		pre := q
		q.layoutAll()
		joint[k] = &pre
		a.keep(i, &q)
	}
	// The charts' own rounding differs where their plots do, and bubbles
	// that fit one domain may not fit another chart's. So the domain is the
	// union of what they draw, and again of what their bubbles need in that.
	for pass := 0; ; pass++ {
		a.unite(is)
		if pass == maxAlignPasses || !a.refit(is, joint, fixedY, fixedX) {
			break
		}
	}
	sizes := a.y && a.sizes(is)
	for _, i := range is {
		c := &a.out[i]
		if a.x {
			c.X.shared.of = c.X.Domain
		}
		if a.y {
			c.Y.shared.of, c.Y.shared.sizes = c.Y.Domain, sizes
		}
	}
	return nil
}

// sizes reports whether the charts at is that draw series all draw Diverging
// bars, or, aligned before, a chart without any draws an axis for them.
func (a *aligner) sizes(is []int) bool {
	some := false
	for _, i := range is {
		switch p := a.plans[i]; {
		case len(p.series) == 0:
			some = some || p.c.Y.shared.sizes
		case p.has(kindDiverging):
			some = true
		default:
			return false
		}
	}
	return some
}

// keep writes the domains q draws into chart i, for unite.
func (a *aligner) keep(i int, q *plan) {
	c := &a.out[i]
	if a.y {
		c.Y.Domain, c.Y.shared.step = ordered(q.y.Domain()), q.stepY
	}
	if !a.x {
		return
	}
	switch q.xk {
	case xLinear:
		c.X.Domain, c.X.shared.step = ordered(q.x.lin.Domain()), q.stepX
	case xTime:
		if q.hasX || !q.c.X.TimeDomain[0].IsZero() {
			t0, t1 := q.timeDomain()
			c.X.TimeDomain = [2]time.Time{t0, t1}
		}
	}
}

func ordered(d [2]float64) [2]float64 {
	return [2]float64{math.Min(d[0], d[1]), math.Max(d[0], d[1])}
}

// unite gives the charts at is the union of the domains keep wrote.
func (a *aligner) unite(is []int) {
	x, y := noExtent(), noExtent()
	var t timeExtent
	var stepX, stepY float64
	for _, i := range is {
		c := &a.out[i]
		x.add(c.X.Domain[0], c.X.Domain[1])
		y.add(c.Y.Domain[0], c.Y.Domain[1])
		stepX, stepY = math.Max(stepX, c.X.shared.step), math.Max(stepY, c.Y.shared.step)
		if d := c.X.TimeDomain; !d[0].IsZero() && !d[1].IsZero() {
			t.add(d[0])
			t.add(d[1])
		}
	}
	for _, i := range is {
		c := &a.out[i]
		if a.y {
			c.Y.Domain, c.Y.shared.step = [2]float64{y.lo, y.hi}, stepY
		}
		if !a.x {
			continue
		}
		switch c.X.shared.kind {
		case xLinear:
			c.X.Domain, c.X.shared.step = [2]float64{x.lo, x.hi}, stepX
		case xTime:
			if t.ok {
				c.X.TimeDomain = [2]time.Time{t.lo, t.hi}
			}
		}
	}
}

// timeExtent is a union of time domains.
type timeExtent struct {
	lo, hi time.Time
	ok     bool
}

func (e *timeExtent) add(t time.Time) {
	if !e.ok || t.Before(e.lo) {
		e.lo = t
	}
	if !e.ok || t.After(e.hi) {
		e.hi = t
	}
	e.ok = true
}

func (e timeExtent) equal(f timeExtent) bool { return e.lo.Equal(f.lo) && e.hi.Equal(f.hi) }

// refit widens the domains of the charts at is to hold their bubbles, and
// reports whether it had to: a bubble that zero cuts, which no domain makes
// whole, asks for nothing. joint are the plans domains laid out.
func (a *aligner) refit(is []int, joint []*plan, fixedY, fixedX bool) bool {
	widened := false
	for k, i := range is {
		if !joint[k].sized {
			continue
		}
		q := *joint[k]
		c := *q.c
		q.c = &c
		out := &a.out[i]
		if a.y {
			c.Y.Domain, q.stepY = out.Y.Domain, out.Y.shared.step
		}
		if a.x {
			c.X.Domain, c.X.TimeDomain, q.stepX = out.X.Domain, out.X.TimeDomain, out.X.shared.step
		}
		q.layout()
		r := q.bubbleRadii()
		if r <= 0 {
			continue
		}
		if a.y && !fixedY && (c.Y.Log || q.bubbleCut(q.y.Domain(), q.valueLen(), bubbleY)) {
			if fit, step, moved := q.fitBubblesY(r); moved {
				out.Y.Domain, widened = fit, true
				if out.Y.shared.step == 0 {
					out.Y.shared.step = step
				}
			}
		}
		if a.x && !fixedX && q.xk == xLinear && (c.X.Log || q.bubbleCut(q.x.lin.Domain(), q.r-q.l, bubbleX)) {
			if fit, step, moved := q.fitBubblesX(r); moved {
				out.X.Domain, widened = fit, true
				if out.X.shared.step == 0 {
					out.X.shared.step = step
				}
			}
		}
	}
	return widened
}

// radars gives the charts of Radars one scale for their rings.
func (a *aligner) radars() {
	all, fixed, values := noExtent(), noExtent(), noExtent()
	var is []int
	for i, p := range a.plans {
		if p.el == nil {
			continue
		}
		m, ok := p.el.mark.(*radar)
		if !ok {
			continue
		}
		is = append(is, i)
		d := p.c.Y.Domain
		if d[0] != d[1] {
			fixed.add(d[0], d[1])
		}
		if d[0] == d[1] && p.el.empty {
			continue
		}
		all.add(m.lo, m.hi)
		if d[0] == d[1] {
			values.add(0, 0)
			for _, s := range m.series {
				for _, y := range s.y {
					if m.drawn(y) {
						values.add(y, y)
					}
				}
			}
		}
	}
	if fixed.lo <= values.lo && fixed.hi >= values.hi && fixed.lo < fixed.hi {
		all = fixed
	}
	if all.lo > all.hi { // no data
		return
	}
	for _, i := range is {
		a.out[i].Y.Domain = [2]float64{all.lo, all.hi}
	}
}

// heatmaps gives the charts of a Heatmap one list of rows and one set of
// thresholds.
func (a *aligner) heatmaps() error {
	var is []int
	var lists [][]string
	var edges, vals []float64
	from := 0
	for i, p := range a.plans {
		if p.el == nil {
			continue
		}
		m, ok := p.el.mark.(*heatmap)
		if !ok {
			continue
		}
		is = append(is, i)
		lists = append(lists, m.rows)
		switch d := p.c.Y.Domain; {
		case len(m.Thresholds) == 0 && d[0] != d[1]:
			vals = append(vals, d[0], d[1])
		case len(m.Thresholds) == 0:
			vals = append(vals, m.vals...)
		case edges == nil:
			edges, from = m.Thresholds, i
		case !slices.Equal(edges, m.Thresholds):
			return chartError{i, fmt.Errorf("%s: Thresholds differ from chart %d's; charts that share Y color by one set", p.el.marks[0].desc(), from)}
		}
	}
	if edges == nil {
		edges = (&heatmap{vals: vals}).edges([2]float64{})
	}
	rows := mergeOrder(lists)
	for _, i := range is {
		p := a.plans[i]
		m := p.el.mark.(*heatmap)
		set := m.Heatmap
		set.Thresholds = slices.Clone(edges)
		if !slices.Equal(m.rows, rows) {
			// The whole grid, with NaN where the chart has no value: the
			// cells that a grid without them draws the same way.
			cols := a.out[i].X.Categories
			n := max(len(cols), len(m.cols))
			if n*len(rows) > maxCells {
				return chartError{i, fmt.Errorf("%s: with the rows and columns of the other charts, %d rows by %d columns are %d cells, more than %d", p.el.marks[0].desc(), len(rows), n, n*len(rows), maxCells)}
			}
			if len(m.cols) > 0 {
				cols = m.cols
			}
			at := make(map[string]int, len(m.rows))
			for r, name := range m.rows {
				at[name] = r
			}
			set.X, set.Rows, set.Y = nil, nil, nil
			for _, name := range rows {
				for c, col := range cols {
					y := math.NaN()
					if r, ok := at[name]; ok {
						y = m.vals[r*len(m.cols)+c]
					}
					set.X, set.Rows, set.Y = append(set.X, col), append(set.Rows, name), append(set.Y, y)
				}
			}
		}
		for k := range a.out[i].Marks { // a Heatmap is alone in its chart
			a.out[i].Marks[k] = set
		}
	}
	return nil
}

// boxKind is a kind of plot: Align lines up those of one kind.
type boxKind struct {
	mark string // "" on axes, or with the rows and columns of one
	// w and h are the size of a chart with a round plot, which has nothing
	// to line up with in a chart of another size; 0 for the other kinds.
	w, h float64
}

func (k boxKind) round() bool { return k.w > 0 }

func (p *plan) boxKind() boxKind {
	if p.el != nil {
		switch p.el.mark.(type) {
		case *treemap:
			return boxKind{mark: "treemap"}
		case *pie:
			return boxKind{"pie", p.w, p.h}
		case *gauge:
			return boxKind{"gauge", p.w, p.h}
		case *radar:
			return boxKind{"radar", p.w, p.h}
		}
	}
	return boxKind{}
}

// lineUp gives the charts whose plots are of one kind the widest margins any
// of them needs, and Units one value per icon. Either may take room from a
// plot, and with it change the labels beside it, so it goes on until nothing
// grows. Round plots, which stand in the middle of the room they have, have
// more around them than they need: those get one box instead.
func (a *aligner) lineUp() error {
	for pass := 0; ; pass++ {
		margins, n := map[boxKind]Margins{}, map[boxKind]int{}
		per, nPer := 0.0, 0
		plans := make([]*plan, len(a.out))
		for i := range a.out {
			p, err := newPlan(&a.out[i])
			if err != nil {
				return chartError{i, err}
			}
			plans[i] = p
			if k := p.boxKind(); !k.round() {
				margins[k] = widest(margins[k], p.frame)
				n[k]++
			}
			if m, ok := p.unitsMark(); ok {
				per, nPer = math.Max(per, m.per), nPer+1
			}
		}
		if pass == 0 {
			a.lineUpRound(plans)
		}
		if pass == maxAlignPasses {
			return nil
		}
		done := true
		for i, p := range plans {
			if k := p.boxKind(); n[k] > 1 && a.out[i].MinMargins != margins[k] {
				a.out[i].MinMargins, done = margins[k], false
			}
			if m, ok := p.unitsMark(); ok && a.y && nPer > 1 && m.asked != per {
				done = false
				for k, v := range p.el.marks { // all of them Units
					u := v.el.(*units).Units
					u.Per = per
					a.out[i].Marks[k] = u
				}
			}
		}
		if done {
			return nil
		}
	}
}

// lineUpRound gives the round plots of one kind in charts of one size one
// box. plans are the charts' as they are.
func (a *aligner) lineUpRound(plans []*plan) {
	groups := map[boxKind][]*plan{}
	for _, p := range plans {
		if k := p.boxKind(); k.round() {
			groups[k] = append(groups[k], p)
		}
	}
	for i, p := range plans {
		if ps := groups[p.boxKind()]; len(ps) > 1 {
			a.out[i].MinMargins = commonRound(ps)
		}
	}
}

// unitsMark returns the first Units of a chart of them.
func (p *plan) unitsMark() (*units, bool) {
	if p.el == nil {
		return nil, false
	}
	m, ok := p.el.mark.(*units)
	return m, ok
}

// widest returns the larger of each side of a and b, b rounded up to the
// two decimals data-hp-plot is written with: every chart that is given it
// then has it exactly, whatever it needs itself.
func widest(a, b Margins) Margins {
	up := func(a, b float64) float64 {
		return math.Min(math.Max(a, math.Ceil(b*100-1e-6)/100), maxMargin)
	}
	return Margins{up(a.Top, b.Top), up(a.Right, b.Right), up(a.Bottom, b.Bottom), up(a.Left, b.Left)}
}
