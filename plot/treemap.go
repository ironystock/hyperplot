package plot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/internal/textwidth"
)

// maxLeaves is the most leaves a chart's Treemap marks draw in all: past
// it, tiles are slivers and the markup is large (TestTreemapSize measures
// a chart at the cap).
const maxLeaves = 500

// minTile is the least width and height, in px, of a tile that is drawn. A
// smaller one could not be seen between its separators nor pointed at.
const minTile = 4

const (
	tilePadX  = 6 // between a tile's side and its label
	tilePadY  = 5 // between a tile's top and its label
	minLetter = 3 // the fewest letters a cut label keeps before its ellipsis
	// boldWidth is how much wider a group's name, or a gauge's value, which
	// are semibold, is than the regular text textwidth measures.
	boldWidth = 1.1
)

// Treemap draws each part of a whole as a rectangle whose area is its
// share of the total. Use it for many parts, or parts in groups, where a
// [Pie] would run out of angles; to compare sizes exactly, use bars.
//
// One Treemap is a flat treemap, of one color. Several make a grouped one:
// each mark is a group with a name, a color and a heavier border, and its
// area is its leaves' sum. There are two levels, groups and leaves, and no
// deeper ones.
//
//	hyperplot.Chart{
//		Marks: []hyperplot.Mark{
//			hyperplot.Treemap{Name: "Cloud", X: services, Y: spend},
//			hyperplot.Treemap{Name: "People", X: teams, Y: salaries},
//		},
//		Y: hyperplot.Axis{Label: "Spend", Unit: "$"},
//	}
//
// Groups are laid out in the order of the marks and leaves in the order of
// X, each in rows that keep the rectangles near square ("squarified"),
// without sorting. So a live chart that keeps its order keeps its layout
// from one frame to the next; pass groups and leaves sorted largest first
// for the squarest tiles.
//
// A tile is labeled with its name, and a group with its own at its top
// left, where they fit. Tooltips, the table and the native titles give
// each leaf's size (Y.Format plus Y.Unit), its share of the total and, in
// a grouped treemap, of its group; Y.Label names the sizes. A leaf whose
// tile would be under 4 px wide or high is not drawn; the keyboard and the
// table still reach it, and the description counts it.
//
// Treemaps share their chart with nothing but other Treemaps: any other
// mark or annotation is an error, as are more than 8 of them
// ([ErrTooManySeries]) and more than 500 leaves in all. Sizes never make
// Render fail: NaN, ±Inf, values beyond ±1e300 and negative sizes are
// missing, drawn as nothing, read as "no data" and counted in the
// description.
//
// With [Chart.Animate] tiles glide to their new places (their names, like
// all text, move at once). For a live grouped
// treemap keep every group's mark, an empty one too: whether a chart has
// groups is whether it has several marks, and a select names a leaf by its
// group as well (see [github.com/ironystock/hyperplot/hx.Selection]).
//
// A Treemap has no axes: it ignores Stack, BarWidth, BarRadius, KeyOrder,
// DirectLabels, EqualScale, Bubble, every field of X except Label (the
// heading of the leaves' names in the table, "Item" by default) and every
// field of Y except Format, Unit and Label, Log included. Its labels use
// TypeSizes.DirectLabel. An axis that is wrong in itself, such as one with
// Log and Zero, is still an error.
type Treemap struct {
	// Name is the group's name. It is required, and no two may be the
	// same, when the chart has several Treemaps; alone, it names the
	// values when Y.Label is empty.
	Name string
	// X holds the leaves' names, each at most once in a mark. Two groups
	// may each have a leaf of the same name.
	X Categories
	// Y holds the leaves' sizes, in any unit. NaN and values below 0 are
	// missing.
	Y []float64
	// Slot pins the color slot (1 to 8); 0 picks the lowest free slot.
	Slot int
	// Class adds CSS classes to the group's series group, legend key and
	// tooltip key; see [Line.Class].
	Class string
}

func (Treemap) isMark() {}

// treemap is a Treemap as an elMark. The chart's first one builds and
// draws them all, and holds them in all.
type treemap struct {
	Treemap
	all   []*treemap
	x     Categories // X, with invalid UTF-8 replaced
	total float64    // the sum of the group's sizes

	first int // the row of the group's first leaf

	// The group's box and its leaves', empty ones for leaves of no size
	// (set by layout).
	at    box
	tiles []box
}

func (m *treemap) markName() string { return m.Name }

func (m *treemap) build(p *plan, marks []markView) (*elChart, error) {
	for _, v := range marks {
		t, ok := v.el.(*treemap)
		if !ok {
			// Name the Treemap and the other mark, the later one first.
			i := slices.IndexFunc(marks, func(v markView) bool { return v.el == elMark(m) })
			a, b := v, marks[i]
			if a.mark < b.mark {
				a, b = b, a
			}
			return nil, fmt.Errorf("hyperplot: %s cannot share a chart with %s: a Treemap shares one only with other Treemaps", a.desc(), b.desc())
		}
		m.all = append(m.all, t)
	}
	if n := len(m.all); n > maxSeries {
		return nil, fmt.Errorf("%w (the chart has %d)", ErrTooManySeries, n)
	}
	grouped := len(m.all) > 1
	names := map[string]int{}
	slots := make([]int, len(m.all))
	leaves, total := 0, 0.0
	groups := make([]elGroup, len(m.all))
	for i, g := range m.all {
		pre := "hyperplot: " + marks[i].desc() + ": "
		css, err := authorClass(g.Class, pre)
		if err != nil {
			return nil, err
		}
		name := validText(g.Name)
		if grouped {
			if name == "" {
				return nil, fmt.Errorf("%sa chart with several Treemap marks needs a Name on each", pre)
			}
			if j, ok := names[name]; ok {
				return nil, fmt.Errorf("%s%s has the same Name; each group needs its own", pre, marks[j].desc())
			}
			names[name] = i
		}
		g.x = validCategories(g.X)
		if len(g.x) != len(g.Y) {
			return nil, fmt.Errorf("%sX has %d values but Y has %d", pre, len(g.x), len(g.Y))
		}
		seen := make(map[string]bool, len(g.x))
		for _, c := range g.x {
			if seen[c] {
				return nil, fmt.Errorf("%scategory %q appears more than once", pre, c)
			}
			seen[c] = true
		}
		if slots[i] = g.Slot; g.Slot < 0 || g.Slot > maxSeries {
			return nil, fmt.Errorf("%sSlot %d is outside 1–8 (0 picks one)", pre, g.Slot)
		}
		for _, v := range g.Y {
			if validSize(v) {
				g.total += v // finite: at most maxLeaves values up to 1e300
			}
		}
		g.first = leaves
		leaves += len(g.x)
		total += g.total
		groups[i] = elGroup{name: name, id: name, class: css}
		if name == "" { // as an unnamed series (spec/spec.md §4.1)
			groups[i].name, groups[i].id = "Series 1", "#0"
		}
	}
	if leaves > maxLeaves {
		return nil, fmt.Errorf("hyperplot: a treemap of %d leaves; at most %d can be drawn, so sum the smallest into one", leaves, maxLeaves)
	}
	if a, b, ok := fillSlots(slots); !ok {
		return nil, fmt.Errorf("hyperplot: %s and %s are both pinned to Slot %d", marks[a].desc(), marks[b].desc(), slots[a])
	}

	value := validText(p.c.Y.Label)
	if value == "" && !grouped {
		value = validText(m.Name)
	}
	e := &elChart{
		groups:  groups,
		rows:    make([]elRow, 0, leaves),
		rowHead: []string{"Item"},
		cols:    []headCol{{label: "Value", parts: []string{"", "Share"}}},
		empty:   total == 0,
	}
	if l := p.c.X.Label; l != "" {
		e.rowHead[0] = l
	}
	if value != "" {
		e.cols[0].label = value
	}
	if total > 0 {
		e.foot = []string{p.totalText(total), "100%"}
	}
	if grouped {
		e.rowHead = []string{"Group", e.rowHead[0]}
		e.cols[0].parts = append(e.cols[0].parts, "Of group")
		if e.foot != nil {
			e.foot = append(e.foot, "")
		}
	}
	paint := []svg.Attr{
		svg.A("fill", "currentColor"), svg.A("fill-opacity", "0.3"),
		svg.A("stroke", "#fff"), svg.A("stroke-width", "1"),
	}
	for i, g := range m.all {
		gr := &e.groups[i]
		gr.slot = slots[i]
		if grouped {
			gr.over = g.border
		}
		for j, c := range g.x {
			parts := make([]string, len(e.cols[0].parts))
			if y := g.Y[j]; validSize(y) {
				parts[0] = p.sizeText(y)
				if total > 0 {
					parts[1] = shareText(y / total)
				}
				if grouped && g.total > 0 {
					parts[2] = shareText(y / g.total)
				}
			}
			r := elRow{t: c, k: c, group: i, class: "hp-tile", paint: paint, values: []elValue{{slot: gr.slot, name: value, parts: parts}}}
			if c == "" {
				r.t = "Item " + strconv.Itoa(j+1)
			}
			if grouped {
				r.ky, r.heads = gr.name, [2]string{gr.name, r.t}
				r.t = gr.name + ", " + r.t
			}
			e.rows = append(e.rows, r)
		}
	}
	return e, nil
}

// layout divides the content box among the groups, then each group's box
// among its leaves.
func (m *treemap) layout(p *plan, e *elChart, top float64) {
	p.l, p.r, p.t, p.b = p.cl, p.cr, top, p.cb
	p.holdBox()
	p.l, p.r, p.t, p.b = r2(p.l), r2(p.r), r2(p.t), r2(p.b)
	m.at = box{p.l, p.t, p.r, p.b}
	total := 0.0
	for _, g := range m.all {
		total += g.total
	}
	if len(m.all) > 1 {
		shares := make([]float64, len(m.all))
		for i, g := range m.all {
			if total > 0 {
				shares[i] = g.total / total
			}
		}
		for i, b := range squarify(shares, m.at) {
			m.all[i].at = b
		}
	}
	small := 0
	for _, g := range m.all {
		shares := make([]float64, len(g.Y))
		for j, y := range g.Y {
			if g.total > 0 && validSize(y) {
				shares[j] = y / g.total
			}
		}
		g.tiles = squarify(shares, g.at)
		g.at = g.at.round()
		for j := range g.tiles {
			g.tiles[j] = g.tiles[j].round()
			b, r := g.tiles[j], &e.rows[g.first+j]
			r.x, r.y = r2((b.x0+b.x1)/2), r2((b.y0+b.y1)/2)
			switch {
			case b.drawn():
				r.d = b.path()
			case validSize(g.Y[j]) && total > 0:
				small++
			}
		}
	}
	e.desc = m.describe(e, small)
}

// round returns b with its edges as they are written. Boxes that share an
// edge share it still.
func (b box) round() box { return box{r2(b.x0), r2(b.y0), r2(b.x1), r2(b.y1)} }

// drawn reports whether a tile of box b is large enough to draw.
func (b box) drawn() bool { return b.x1-b.x0 >= minTile && b.y1-b.y0 >= minTile }

// path returns b's outline. Every box has the same commands, so that CSS
// and the tween companion can interpolate between any two.
func (b box) path() string {
	return new(svg.Path).M(b.x0, b.y0).H(b.x1).V(b.y1).H(b.x0).Z().String()
}

// border writes the group's outline over its tiles, a wider gap between
// groups than between leaves. It is painted in the surface color, so the
// next group's repaints the edge they share.
func (m *treemap) border(w *svg.Writer) {
	if m.at.drawn() {
		w.Void("path", svg.A("class", "hp-group"), svg.A("d", m.at.path()), svg.A("fill", "none"),
			svg.A("stroke", "#fff"), svg.A("stroke-width", "3"), svg.A("pointer-events", "none"))
	}
}

// squarifyTie is how much worse, relatively, the worst aspect ratio of a
// row may get before the row closes: ratios closer than this are ties,
// which keep it open, so rounding noise (another platform's, or a live
// value's) cannot flip the layout of equal sizes.
const squarifyTie = 1e-9

// squarify divides r among sizes, which are 0 or more and finite, in their
// order, with the squarified layout of Bruls, Huizing and van Wijk: rows
// run along the shorter side of what is left (down its left, when it is
// square), each taking sizes while its worst aspect ratio does not get
// worse. A size of 0 joins the open row with an empty box and never closes
// it. When every size is 0, every box is r's center.
//
// Boxes that touch share an edge's exact value. The conversions to float64
// stop fused multiply-adds, which some platforms would use and which could
// decide a comparison another way.
func squarify(sizes []float64, r box) []box {
	out := make([]box, len(sizes))
	// rest[i] is the sum of sizes[i:].
	rest := make([]float64, len(sizes)+1)
	for i, v := range slices.Backward(sizes) {
		rest[i] = rest[i+1] + v
	}
	if rest[0] == 0 {
		cx, cy := (r.x0+r.x1)/2, (r.y0+r.y1)/2
		for i := range out {
			out[i] = box{cx, cy, cx, cy}
		}
		return out
	}
	for i := 0; i < len(sizes); {
		w, h := r.x1-r.x0, r.y1-r.y0
		down := w >= h // the row is a column at the left
		short, long := h, w
		if !down {
			short, long = w, h
		}
		// Take sizes[i:j], of sum sum, whose last size above 0 is last.
		j, last := i, i
		sum, least, most, worst := 0.0, math.Inf(1), 0.0, math.Inf(1)
		for ; j < len(sizes); j++ {
			v := sizes[j]
			if v == 0 {
				continue
			}
			s, lo, hi := sum+v, math.Min(least, v), math.Max(most, v)
			thick := float64(long*s) / rest[i]
			ratio := math.Max(float64(short*hi)/s/thick, thick/(float64(short*lo)/s))
			if !(ratio < math.Inf(1)) { // NaN too, of a side of 0
				ratio = math.Inf(1)
			}
			if sum > 0 && ratio > worst && ratio > float64(worst*(1+squarifyTie)) {
				break
			}
			sum, least, most, worst, last = s, lo, hi, ratio, j
		}
		// The row runs from start to end, and from r's near edge to far,
		// which for the last row is r's own.
		near, limit, start, end := r.x0, r.x1, r.y0, r.y1
		if !down {
			near, limit, start, end = r.y0, r.y1, r.x0, r.x1
		}
		far := limit
		if rest[last+1] > 0 {
			far = math.Min(near+float64(long*sum)/rest[i], limit)
		}
		from, done := start, 0.0
		for k := i; k < j; k++ {
			done += sizes[k]
			to := math.Min(start+float64(short*done)/sum, end)
			if k >= last {
				to = end
			}
			if down {
				out[k] = box{r.x0, from, far, to}
			} else {
				out[k] = box{from, r.y0, to, far}
			}
			from = to
		}
		if down {
			r.x0 = far
		} else {
			r.y0 = far
		}
		i = j
	}
	return out
}

// describe returns the chart's description: what it has, the groups with
// their shares (or the largest leaf of a flat treemap), the total, and the
// numbers of leaves too small to draw and without data.
func (m *treemap) describe(e *elChart, small int) string {
	var b strings.Builder
	b.WriteString("Treemap")
	if n := e.valueName(); n != "" {
		b.WriteString(" of " + n)
	}
	if len(e.rows) > 0 {
		b.WriteString(": " + plural(int64(len(e.rows)), "item"))
	}
	bad, largest := 0, -1
	total := 0.0
	for _, g := range m.all {
		total += g.total
	}
	for i, g := range m.all {
		if len(m.all) > 1 {
			if i == 0 {
				b.WriteString(" in " + plural(int64(len(m.all)), "group"))
			}
			b.WriteString([]string{": ", ", "}[min(i, 1)] + e.groups[i].name)
			if total > 0 {
				b.WriteString(" " + shareText(g.total/total))
			}
		}
		for j, y := range g.Y {
			switch {
			case !validSize(y):
				bad++
			case len(m.all) == 1 && (largest < 0 || y > m.Y[largest]):
				largest = j
			}
		}
	}
	if len(m.all) == 1 && total > 0 {
		b.WriteString(", the largest " + e.rows[largest].t + " with " + shareText(m.Y[largest]/total))
	}
	b.WriteString(".")
	if e.empty {
		b.WriteString(" No data.")
		return b.String()
	}
	if e.foot[0] != missing {
		b.WriteString(" Total " + e.foot[0] + ".")
	}
	if small > 0 {
		verb := " are"
		if small == 1 {
			verb = " is"
		}
		b.WriteString(" " + plural(int64(small), "item") + verb + " too small to draw; the table lists every item.")
	}
	if bad > 0 {
		b.WriteString(" " + plural(int64(bad), "item") + " with no data.")
	}
	return b.String()
}

// valueName is what the entries call the values, "" for nothing.
func (e *elChart) valueName() string {
	if len(e.rows) == 0 {
		return ""
	}
	return e.rows[0].values[0].name
}

// fitText returns s, cut to fit in room px where it must be, or "" when
// fewer than minLetter letters would be left before the ellipsis.
func fitText(s string, f, room float64) string {
	t := textwidth.Truncate(s, f, room)
	if t != s && utf8.RuneCountInString(t) <= minLetter {
		return ""
	}
	return t
}

func (m *treemap) decorate(p *plan, e *elChart, grid, labels *svg.Writer) {
	if e.empty {
		// The outline the tiles would fill (m.at is only the first group's).
		grid.Void("path", svg.A("d", box{p.l, p.t, p.r, p.b}.path()), svg.A("fill", "none"))
		return
	}
	f := p.fDirect
	size := fontSize(f, p.f)
	text := func(class, s string, x, y float64, extra ...svg.Attr) {
		a := append([]svg.Attr{svg.A("class", "hp-label "+class), svg.N("x", x), svg.N("y", y), svg.A("dy", "0.32em")}, size...)
		// In the text's full ink, not the secondary ink of other labels,
		// which is too faint on a tile (see TestTreemapLabelContrast).
		labels.Elem("text", s, append(append(a, extra...), svg.A("fill", "currentColor"))...)
	}
	for i, g := range m.all {
		// The group's name lies over its first tiles rather than in a strip
		// of its own, which would make its area more than its share.
		var head box
		if len(m.all) > 1 && g.at.y1-g.at.y0 >= f+2*tilePadY {
			if s := fitText(e.groups[i].name, f*boldWidth, g.at.x1-g.at.x0-2*tilePadX); s != "" {
				x, y := g.at.x0+tilePadX, g.at.y0+tilePadY
				head = box{x, y, x + textwidth.Width(s, f*boldWidth) + tilePadX, y + f + 2}
				text("hp-group-label", s, r2(x), r2(y+f/2), svg.A("font-weight", "600"))
			}
		}
		for j, b := range g.tiles {
			if !b.drawn() {
				continue
			}
			s := fitText(e.rows[g.first+j].leaf(), f, b.x1-b.x0-2*tilePadX)
			if s == "" {
				continue
			}
			x, y := b.x0+tilePadX, b.y0+tilePadY
			if (box{x, y, x + textwidth.Width(s, f), y + f}).overlaps(head) {
				y = head.y1
			}
			if y+f+tilePadY > b.y1 {
				continue
			}
			text("hp-tile-label", s, r2(x), r2(y+f/2))
		}
	}
}

// leaf returns the row's own name, without its group's.
func (r *elRow) leaf() string {
	if r.ky != "" {
		return r.heads[1]
	}
	return r.t
}
