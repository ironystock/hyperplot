package plot

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/internal/textwidth"
)

// maxSlices is the most slices a Pie draws, Other included. Slices sit in
// a ring, so the last colored slice touches the first, a pair of slots the
// palettes do not validate; 6 is the largest count whose ring passes the
// color-vision floor in every palette. TestPieRing measures every ring
// and lists those below the floor under this cap (four slices without
// Other, three or five colored ones with it), which the labels tell apart.
const maxSlices = 6

// maxUnlabelled is the most slices, Other included, that NoLabels allows:
// up to here every ring passes the floor, so color tells slices apart.
const maxUnlabelled = 3

// maxHole is the largest Pie.Hole.
const maxHole = 0.9

const (
	sliceReach  = 8   // a label's distance from the rim, and a 0% slice's anchor's
	columnReach = 16  // the distance of a label column from the rim
	leaderGap   = 3   // between a leader and its label
	maxLabel    = 160 // the widest a label is drawn
)

// Pie draws the parts of a whole as slices of a circle, clockwise from 12
// o'clock in the order of X; Hole above 0 makes it a donut. Use it for
// about five parts at most, one of them clearly large or small; to
// compare totals, or many parts, use bars.
//
// Every slice is labeled beside the pie with its category and its share
// ("Compute 45%"). Labels that would collide move to a column on each
// side, joined to their slices by leader lines; none is dropped, so a
// chart too short for them is an error. Tooltips, the table and the
// native titles give each slice's value (Y.Format plus Y.Unit) and its
// share, and the table adds the total.
//
// A Pie is drawn alone: any other mark or annotation in its chart is an
// error. It has at most 6 slices, Other included ([ErrTooManySeries]),
// because more colors around a ring cannot be told apart: [Fold] sums the
// smallest parts into one. Sizes never make Render fail: NaN, ±Inf,
// values beyond ±1e300 and negative sizes are missing, drawn as nothing,
// read as "no data" and counted in the description.
//
// For a live pie, sort the parts once and keep that order (and set Slots
// when categories come and go), so that a slice keeps its place and color.
// Slices do not animate between frames, whatever [Chart.Animate] says: a
// CSS transition would pull their arcs off the circle.
//
// Slices are colored in order, so neighbors take neighboring slots, the
// pairs the palettes validate. Pin Slots in consecutive order to keep it
// so. A slice of 0% or with no data puts the slices beside it next to each
// other, in colors that may look alike with a color-vision deficiency;
// their labels tell them apart.
//
// A Pie has no axes: it ignores Stack, BarWidth, BarRadius, KeyOrder,
// DirectLabels, EqualScale, Bubble, every field of X except Label (the
// heading of the table's first column, "Category" by default) and every
// field of Y except Format, Unit and Label (which names the values when
// Name is empty), Log included. Its labels use TypeSizes.DirectLabel. An
// axis that is wrong in itself, such as one with Log and Zero, is still an
// error.
type Pie struct {
	// Name is what the sizes measure, such as "Spend". It names the
	// values in tooltips and the table, and the pie in the description.
	Name string
	// X holds one category per slice, each at most once.
	X Categories
	// Y holds the slices' sizes, in any unit: a slice's share is its part
	// of their sum. NaN and values below 0 are missing.
	Y []float64
	// Slots pins the color slot (1 to 8) of slices, one entry per category
	// of X; 0 picks the lowest free slot. nil pins none.
	Slots []int
	// Other names the category that stands for the rest (see [Fold]). It
	// is drawn last, in neutral ink. "" means none.
	Other string
	// Hole is the radius of the hole as a fraction of the pie's, from 0
	// (a pie) to 0.9 (a thin ring).
	Hole float64
	// NoLabels leaves out the labels beside the slices, for a pie of at
	// most 3 slices, Other included, whose legend shows: with more, color
	// alone would tell slices apart.
	NoLabels bool
	// Class adds CSS classes to every slice's series group, legend key and
	// tooltip key; see [Line.Class].
	Class string
}

func (Pie) isMark() {}

// Fold prepares categories for a [Pie] that would have too many slices:
// it keeps the keep largest parts, in their order in x, and sums the rest
// into the category other, which comes last. Set [Pie.Other] to the same
// name, and keep to at most 5.
//
// The result always ends with other, with size 0 when there was nothing to
// fold, so a live pie keeps its slices and colors as parts come and go.
// Of parts of equal size the earlier is kept. A part that is missing (see
// [Pie]) is kept only when there is room and adds nothing to the sum, and
// a category of x that is itself named other is always part of the rest.
// When x is empty, or x and y differ in length (an error Pie reports), Fold returns
// them as they are. It never modifies x or y.
func Fold(x Categories, y []float64, keep int, other string) (Categories, []float64) {
	if len(x) == 0 || len(x) != len(y) {
		return x, y
	}
	order := make([]int, 0, len(x))
	for i, c := range x {
		if c != other {
			order = append(order, i)
		}
	}
	size := func(i int) float64 {
		if !validSize(y[i]) {
			return -1 // after every size
		}
		return y[i]
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(size(b), size(a)) })
	kept := make([]bool, len(x))
	for _, i := range order[:max(0, min(keep, len(order)))] {
		kept[i] = true
	}
	fx, fy := make(Categories, 0, len(x)+1), make([]float64, 0, len(x)+1)
	rest := 0.0
	for i, c := range x {
		switch {
		case kept[i]:
			fx, fy = append(fx, c), append(fy, y[i])
		case validSize(y[i]):
			rest += y[i]
		}
	}
	return append(fx, other), append(fy, rest)
}

// sliceCountError is the error of a Pie over maxSlices, an ErrTooManySeries
// with a message of its own.
type sliceCountError struct{ msg string }

func (e sliceCountError) Error() string { return e.msg }
func (sliceCountError) Unwrap() error   { return ErrTooManySeries }

// pie is a Pie as an elMark. Its slices are the elChart's rows, one per
// group, in drawing order: X's, with Other last.
type pie struct {
	Pie
	slices []slice
	// left and right are the chart's sides, which bound the labels (set by
	// layout, like the rest).
	left, right float64
	cx, cy      float64
	ro, ri      float64 // the outer and inner radius
	top         float64 // the top of the room below the header
}

type slice struct {
	name     string
	share    string  // "45%", or "" when unknown
	from, to float64 // in turns, clockwise from 12 o'clock
}

func (m *pie) markName() string { return m.Name }

func (m *pie) build(p *plan, marks []markView) (*elChart, error) {
	if len(marks) > 1 {
		// Name the Pie and the first other mark, the later one first.
		i := slices.IndexFunc(marks, func(v markView) bool { return v.el == elMark(m) })
		a, b := marks[max(i, 1)], marks[0]
		return nil, fmt.Errorf("hyperplot: %s cannot share a chart with %s: a Pie is drawn alone", a.desc(), b.desc())
	}
	pre := "hyperplot: " + marks[0].desc() + ": "
	css, err := authorClass(m.Class, pre)
	if err != nil {
		return nil, err
	}
	x, n := validCategories(m.X), len(m.X)
	if n != len(m.Y) {
		return nil, fmt.Errorf("%sX has %d values but Y has %d", pre, n, len(m.Y))
	}
	if m.Slots != nil && len(m.Slots) != n {
		return nil, fmt.Errorf("%sSlots has %d values but X has %d", pre, len(m.Slots), n)
	}
	if !(m.Hole >= 0 && m.Hole <= maxHole) { // also rejects NaN
		return nil, fmt.Errorf("%sHole %v is outside [0, %v]", pre, m.Hole, maxHole)
	}
	seen := make(map[string]bool, n)
	for _, c := range x {
		if seen[c] {
			return nil, fmt.Errorf("%scategory %q appears more than once", pre, c)
		}
		seen[c] = true
	}
	other := validText(m.Other)
	if other != "" && n > 0 && !seen[other] {
		return nil, fmt.Errorf("%sOther %q is not a category", pre, other)
	}
	if n > maxSlices {
		return nil, sliceCountError{fmt.Sprintf("%s%d slices; at most %d, Other included, can be told apart around a ring (fold the rest into Other with Fold)", pre, n, maxSlices)}
	}
	if m.NoLabels && n > maxUnlabelled {
		return nil, fmt.Errorf("%sNoLabels needs at most %d slices, Other included; %d would be told apart by color alone", pre, maxUnlabelled, n)
	}

	// The drawing order: X's, with Other last.
	order := make([]int, 0, n)
	for i, c := range x {
		if other == "" || c != other {
			order = append(order, i)
		}
	}
	if len(order) < n {
		order = append(order, slices.Index(x, other))
	}
	slots := make([]int, n)
	if m.Slots != nil {
		for i, j := range order {
			if slots[i] = m.Slots[j]; slots[i] < 0 || slots[i] > maxSeries {
				return nil, fmt.Errorf("%sSlots[%d] %d is outside 1–8 (0 picks one)", pre, j, slots[i])
			}
		}
	}
	if a, b, ok := fillSlots(slots); !ok {
		return nil, fmt.Errorf("%scategories %q and %q are both pinned to slot %d", pre, x[order[a]], x[order[b]], slots[a])
	}

	name := validText(m.Name)
	if name == "" {
		name = validText(p.c.Y.Label)
	}
	e := &elChart{
		rowHead: []string{"Category"},
		cols:    []headCol{{label: "Value", parts: []string{"", "Share"}}},
		snaps:   true,
	}
	if l := p.c.X.Label; l != "" {
		e.rowHead[0] = l
	}
	if name != "" {
		e.cols[0].label = name
	}

	total := 0.0
	for _, i := range order {
		if validSize(m.Y[i]) {
			total += m.Y[i] // finite: at most maxSlices values up to 1e300
		}
	}
	paint := []svg.Attr{svg.A("fill", "currentColor"), svg.A("stroke", "#fff"), svg.A("stroke-width", "2")}
	sum, bad := 0.0, 0
	for g, i := range order {
		cat := x[i]
		gr := elGroup{name: cat, id: cat, slot: slots[g], class: css}
		if cat == "" { // as an unnamed series (spec/spec.md §4.1)
			gr.name, gr.id = "Series "+strconv.Itoa(g+1), "#"+strconv.Itoa(g)
		}
		if other != "" && cat == other {
			gr.class = strings.TrimSpace("hp-neutral " + css)
		}
		e.groups = append(e.groups, gr)

		s := slice{name: gr.name}
		v := elValue{slot: gr.slot, name: name, parts: []string{"", ""}}
		if total > 0 {
			s.from = sum / total
		}
		s.to = s.from
		if y := m.Y[i]; validSize(y) {
			v.parts[0] = p.sizeText(y)
			if total > 0 {
				sum += y
				s.to = sum / total // exactly 1 after the last: the same sum
				s.share = shareText(y / total)
				v.parts[1] = s.share
			}
		} else {
			bad++
		}
		m.slices = append(m.slices, s)
		e.rows = append(e.rows, elRow{t: gr.name, k: cat, values: []elValue{v}, group: g, class: "hp-slice", paint: paint})
	}
	e.empty = total == 0
	if total > 0 {
		e.foot = []string{p.totalText(total), "100%"}
	}
	if !m.NoLabels {
		e.minHeight = m.labelsHeight(p)
		if h := e.minHeight + 2*p.standalonePad(); p.h < h {
			return nil, fmt.Errorf("%sHeight %v is too small for %d slice labels; at least %v", pre, p.h, n, math.Ceil(h))
		}
	}
	e.desc = m.describe(e, name, bad)
	return e, nil
}

// labelsHeight is the height the labels need when every one is in the
// same column. It depends on the number of slices and the font size alone,
// never on the data, so no value can make a chart fail.
func (m *pie) labelsHeight(p *plan) float64 {
	return float64(len(m.X)) * (p.fDirect + 2)
}

// standalonePad returns the margin around the chart's content: 0 unless
// it is Standalone.
func (p *plan) standalonePad() float64 {
	if p.c.Standalone {
		return standalonePad
	}
	return 0
}

// sizeText formats a size, or the sum of sizes, which may pass the limit
// of a single value.
func (p *plan) sizeText(v float64) string {
	s := formatValue(v)
	if f := p.c.Y.Format; f != nil {
		s = f(v)
	}
	if s == missing {
		return "" // a formatter's dash is no value (see plan.parts)
	}
	return s + p.yUnit
}

// totalText formats the sum of sizes for the table's foot.
func (p *plan) totalText(v float64) string {
	if s := p.sizeText(v); s != "" {
		return s
	}
	return missing
}

// shareText formats a share from 0 to 1 as a percentage with at most one
// decimal: "45%", "12.5%". A share that is not quite nothing or
// everything never reads as if it were: "<0.1%", ">99.9%".
func shareText(v float64) string {
	pct := math.Round(v*1000) / 10
	switch {
	case v > 0 && pct == 0:
		return "<0.1%"
	case v < 1 && pct == 100:
		return ">99.9%"
	}
	return formatValue(pct) + "%"
}

// describe returns the chart's description: its slices with their shares
// and values, the total, and the number of slices without data.
func (m *pie) describe(e *elChart, name string, bad int) string {
	var b strings.Builder
	b.WriteString("Pie chart")
	if m.Hole > 0 {
		b.Reset()
		b.WriteString("Donut chart")
	}
	if name != "" {
		b.WriteString(" of " + name)
	}
	n := len(m.slices)
	if n > 0 {
		b.WriteString(" with " + plural(int64(n), "slice"))
		for i, s := range m.slices {
			b.WriteString([]string{": ", ", "}[min(i, 1)] + s.name)
			if s.share != "" {
				b.WriteString(" " + s.share)
				if v := e.rows[i].values[0].parts[0]; v != "" {
					b.WriteString(" (" + v + ")")
				}
			}
		}
	}
	b.WriteString(".")
	switch {
	case e.empty:
		b.WriteString(" No data.")
	default:
		if e.foot[0] != missing {
			b.WriteString(" Total " + e.foot[0] + ".")
		}
		if bad > 0 {
			b.WriteString(" " + plural(int64(bad), "slice") + " with no data.")
		}
	}
	return b.String()
}

// turn returns the unit vector at t turns clockwise from 12 o'clock, in
// SVG's coordinates (y down). Quarter turns are exact, so that a half or a
// quarter pie has clean edges on every platform.
func turn(t float64) (dx, dy float64) {
	if q := t * 4; q == math.Trunc(q) {
		switch int(q) % 4 {
		case 0:
			return 0, -1
		case 1:
			return 1, 0
		case 2:
			return 0, 1
		}
		return -1, 0
	}
	s, c := math.Sincos(2 * math.Pi * t)
	return s, -c
}

// at returns the point at t turns and radius r, to the two decimals it is
// written with. (The conversions stop fused multiply-adds, which would
// round differently on some platforms.)
func (m *pie) at(t, r float64) (x, y float64) {
	dx, dy := turn(t)
	return r2(m.cx + float64(r*dx)), r2(m.cy + float64(r*dy))
}

// layout fits the pie between the labels. Its radius depends on the
// chart's size and on the categories' names, never on the sizes, so a live
// pie keeps its place as they change.
func (m *pie) layout(p *plan, e *elChart, top float64) {
	f := p.fDirect
	w, h := p.cr-p.cl, p.cb-top
	m.top, m.left, m.right = top, p.cl, p.cr
	m.cx, m.cy = math.Round((p.cl+p.cr)/2), math.Round((top+p.cb)/2)
	r := h/2 - sliceReach
	if m.NoLabels || len(m.slices) == 0 {
		r = math.Min(r, w/2-sliceReach)
	} else {
		r -= f // half a label above the rim, and room to breathe
		// The pie makes room for names only down to two fifths of the
		// width. (A name then has what its place leaves it: see label.)
		labelW := math.Min(maxLabel, math.Max(w/2-columnReach-math.Min(r, w/5), 40))
		shareW := textwidth.Width(" >99.9%", f) // the widest a share can be
		widest := 0.0
		for _, s := range m.slices {
			widest = math.Max(widest, shareW+textwidth.Width(textwidth.Truncate(s.name, f, math.Max(labelW-shareW, 0)), f))
		}
		r = math.Min(r, w/2-columnReach-widest)
	}
	m.ro = math.Max(math.Floor(r), 4)
	m.ri = r2(m.ro * m.Hole)
	reach := m.ro + sliceReach
	p.l, p.r, p.t, p.b = m.cx-reach, m.cx+reach, m.cy-reach, m.cy+reach
	for i, s := range m.slices {
		row := &e.rows[i]
		mid := (s.from + s.to) / 2
		if row.d = m.sector(s.from, s.to); row.d != "" {
			row.x, row.y = m.at(mid, (m.ro+m.ri)/2)
		} else {
			// Off every slice, so that the pointer can reach the row.
			row.x, row.y = m.at(mid, reach)
		}
	}
}

// label returns the text of a slice's label that runs from x to the right
// (side 1) or to the left (side -1): its name, cut only where the label
// would leave the chart or pass maxLabel, and its share.
func (m *pie) label(s slice, x, side, f float64) string {
	room := m.right - x
	if side < 0 {
		room = x - m.left
	}
	share := " " + s.share
	// (Half a unit more: the pie's center is rounded to a whole one.)
	room = math.Min(room+0.5, maxLabel) - textwidth.Width(share, f)
	return textwidth.Truncate(s.name, f, math.Max(room, 0)) + share
}

// sector returns the path of the slice from a to b turns, or "" when it is
// too thin to draw: its ends, as written, coincide.
func (m *pie) sector(a, b float64) string {
	x0, y0 := m.at(a, m.ro)
	x1, y1 := m.at(b, m.ro)
	var d svg.Path
	// An arc that ends where it starts is not drawn, so a whole circle is
	// two halves, and a donut's hole the same the other way round.
	hole := func() string {
		if m.ri > 0 {
			top, bottom := m.cy-m.ri, m.cy+m.ri
			d.M(m.cx, top).A(m.ri, m.ri, 0, false, false, m.cx, bottom).A(m.ri, m.ri, 0, false, false, m.cx, top).Z()
		}
		return d.String()
	}
	if x0 == x1 && y0 == y1 {
		if b-a < 0.5 {
			return ""
		}
		top, bottom := m.cy-m.ro, m.cy+m.ro
		d.M(m.cx, top).A(m.ro, m.ro, 0, false, true, m.cx, bottom).A(m.ro, m.ro, 0, false, true, m.cx, top).Z()
		return hole()
	}
	large := b-a > 0.5
	if m.ri == 0 {
		return d.M(m.cx, m.cy).L(x0, y0).A(m.ro, m.ro, 0, large, true, x1, y1).Z().String()
	}
	x2, y2 := m.at(b, m.ri)
	x3, y3 := m.at(a, m.ri)
	if large && x2 == x3 && y2 == y3 {
		// All but a sliver, whose ends coincide on the hole's smaller circle
		// though not on the rim.
		d.M(x0, y0).A(m.ro, m.ro, 0, large, true, x1, y1).Z()
		return hole()
	}
	return d.M(x0, y0).A(m.ro, m.ro, 0, large, true, x1, y1).
		L(x2, y2).A(m.ri, m.ri, 0, large, false, x3, y3).Z().String()
}

func (m *pie) decorate(p *plan, e *elChart, grid, labels *svg.Writer) {
	if e.empty {
		// The rims the slices would have.
		grid.Void("circle", svg.N("cx", m.cx), svg.N("cy", m.cy), svg.N("r", m.ro), svg.A("fill", "none"))
		if m.ri > 0 {
			grid.Void("circle", svg.N("cx", m.cx), svg.N("cy", m.cy), svg.N("r", m.ri), svg.A("fill", "none"))
		}
		return
	}
	ls := m.placeLabels(p)
	for _, l := range ls {
		if l.leader != "" {
			labels.Void("path", svg.A("class", "hp-leader"), svg.A("d", l.leader),
				svg.A("fill", "none"), svg.A("stroke", "currentColor"), svg.A("stroke-opacity", "0.4"))
		}
	}
	size := fontSize(p.fDirect, p.f)
	for _, l := range ls {
		extra := append([]svg.Attr{svg.A("dy", "0.32em"), svg.A("text-anchor", l.anchor)}, size...)
		labels.Elem("text", l.text, mutedText("hp-label hp-slice-label", l.x, l.y, extra...)...)
	}
}

// sliceLabel is a placed label, with its leader line when it stands in a
// column.
type sliceLabel struct {
	text, anchor, leader string
	x, y                 float64
}

// placeLabels places the label of every slice that has a share: around the
// pie, each at its slice's middle, or, when any two would touch, all in a
// column on each side.
func (m *pie) placeLabels(p *plan) []sliceLabel {
	if m.NoLabels {
		return nil
	}
	f := p.fDirect
	type midLabel struct {
		sliceLabel
		s   slice
		mid float64
	}
	var ls []midLabel
	var boxes []box
	touch := false
	for _, s := range m.slices {
		if s.share == "" {
			continue
		}
		l := midLabel{s: s, mid: (s.from + s.to) / 2}
		l.x, l.y = m.at(l.mid, m.ro+sliceReach)
		side := 1.0
		l.anchor = "start"
		if l.mid > 0.5 {
			side, l.anchor = -1, "end"
		}
		l.text = m.label(s, l.x, side, f)
		w := textwidth.Width(l.text, f)
		b := box{l.x, l.y - f/2 - 1, l.x + w, l.y + f/2 + 1}
		if side < 0 {
			b.x0, b.x1 = l.x-w, l.x
		}
		touch = touch || slices.ContainsFunc(boxes, b.overlaps)
		boxes = append(boxes, b)
		ls = append(ls, l)
	}
	if touch {
		step := f + 2
		for _, side := range []float64{1, -1} {
			var col []*midLabel
			for i := range ls {
				if (ls[i].anchor == "start") == (side > 0) {
					col = append(col, &ls[i])
				}
			}
			slices.SortStableFunc(col, func(a, b *midLabel) int { return cmp.Compare(a.y, b.y) })
			// Down, each clear of the one above, then up from the bottom:
			// the column fits, as build checked.
			lo, hi := m.top+step/2, p.cb-step/2
			for _, l := range col {
				l.y = math.Max(l.y, lo)
				lo = l.y + step
			}
			for _, l := range slices.Backward(col) {
				l.y = r2(math.Min(l.y, hi))
				hi = l.y - step
			}
			for _, l := range col {
				l.x = m.cx + side*(m.ro+columnReach)
				l.text = m.label(l.s, l.x, side, f)
				x, y := m.at(l.mid, m.ro+2)
				l.leader = new(svg.Path).M(x, y).L(l.x-side*leaderGap, l.y).String()
			}
		}
	}
	out := make([]sliceLabel, len(ls))
	for i, l := range ls {
		out[i] = l.sliceLabel
	}
	return out
}
