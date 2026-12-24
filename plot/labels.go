package plot

import (
	"math"
	"slices"
	"sort"
	"strconv"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/internal/textwidth"
)

// box is an axis-aligned rectangle used for label collision tests.
type box struct{ x0, y0, x1, y1 float64 }

func (a box) overlaps(b box) bool {
	return a.x0 < b.x1 && b.x0 < a.x1 && a.y0 < b.y1 && b.y0 < a.y1
}

// inPlot reports whether a point lies within the plot padded by clipPad,
// the clip rect's least overhang (see setClip).
func (p *plan) inPlot(x, y float64) bool {
	return x >= p.l-clipPad && x <= p.r+clipPad && y >= p.t-clipPad && y <= p.b+clipPad
}

func (p *plan) writeLabels(w *svg.Writer) {
	group := []svg.Attr{svg.A("class", "hp-labels"), svg.A("aria-hidden", "true")}
	if p.turn {
		// A target under a label keeps its native title (spec/spec.md §3.3).
		group = append(group, svg.A("pointer-events", "none"))
	}
	w.Open("g", group...)
	// End dots: every line (without Points) and area, on its last point.
	for _, s := range p.series {
		if x, y, ok := p.endDot(s); ok {
			w.Void("circle", dotAttrs(s.withCSS("hp-end hp-s"+strconv.Itoa(s.slot)), x, y, s.endRad)...)
		}
	}
	// The group holds several roles (and the "No data" message, at
	// FontSize), so each label carries its own size.
	direct := append([]svg.Attr{svg.A("dy", "0.32em")}, fontSize(p.fDirect, p.f)...)
	for _, d := range p.direct {
		s := d.s
		if math.IsNaN(s.pyHi[d.i]) {
			continue
		}
		w.Elem("text", d.text, mutedText("hp-label hp-direct", s.px[d.i]+s.directGap(), s.pyHi[d.i], direct...)...)
	}
	p.writeEndLabels(w)
	p.writeDotLabels(w)
	p.writeWaterfallLabels(w)
	p.writeAnnotLabels(w)
	if !p.hasData() && !p.c.NoEmptyText {
		// An empty frame looks broken; say why it is empty (unless the
		// page shows that its own way: the description still says it).
		w.Elem("text", "No data", mutedText("hp-label hp-empty", (p.l+p.r)/2, (p.t+p.b)/2,
			svg.A("dy", "0.32em"), svg.A("text-anchor", "middle"))...)
	}
	w.Close("g")
}

// endDot returns where the end dot of s is drawn: on the last valid point
// of a line without Points or of an area, when that point lies inside the
// clip-padded plot (see inPlot). ok is false when s draws no end dot.
// Drawing and dot-label placement both use it, so the obstacle an end dot
// makes is where the dot is drawn.
func (p *plan) endDot(s *series) (x, y float64, ok bool) {
	if s.kind != kindArea && (s.kind != kindLine || s.points) {
		return 0, 0, false
	}
	i := lastValid(s.pyHi)
	if i < 0 || !p.inPlot(s.px[i], s.pyHi[i]) {
		return 0, 0, false
	}
	return s.px[i], s.pyHi[i], true
}

// hasData reports whether any series has at least one valid value. A
// Bullet's targets and ranges count: they say something without a value.
func (p *plan) hasData() bool {
	for _, s := range p.series {
		if s.ranges != nil && len(s.y) > 0 || slices.ContainsFunc(s.target, valid) {
			return true
		}
		for _, y := range s.pyHi {
			if !math.IsNaN(y) {
				return true
			}
		}
	}
	return false
}

// dotLabel is a Dot label placed beside its point, in ring ring (see
// dotRing). class is its class attribute: hp-label hp-dot-label, then its
// point's own classes (Dot.Classes).
type dotLabel struct {
	text   string
	x, y   float64
	anchor string
	ring   uint8
	class  string
}

// writeDotLabels draws Dot labels beside their points.
func (p *plan) writeDotLabels(w *svg.Writer) {
	labels, _ := p.placeDotLabels()
	size := fontSize(p.fDot, p.f)
	for _, l := range labels {
		extra := append([]svg.Attr{svg.A("dy", "0.32em"), svg.A("text-anchor", l.anchor)}, size...)
		w.Elem("text", l.text, mutedText(l.class, l.x, l.y, extra...)...)
	}
}

// labelCand is a position a dot label may take: the box it covers, and
// where its text is drawn and anchored.
type labelCand struct {
	b      box
	tx, ty float64
	anchor string
}

// Dot-label rings: ring 1 is the near ring every label tries; rings 2 and
// 3, the far rings, are tried only for labels ring 1 cannot place.
const (
	nearRing  = 1
	lastRing  = 3
	ringSides = 8
	// avoidRounds bounds the rounds of LabelsAvoidLines' pass.
	avoidRounds = 3
	// farMargin and farRatio are how much nearer its own dot a far label
	// must be than every other dot (see boxGrid.nearest): by farMargin px
	// or by farRatio of its own distance, whichever is more.
	farMargin = 4
	farRatio  = 0.25
)

// dotPlaceMode is the set of tests a dot label's position must pass, by
// pass of placeDotLabels, besides fitting the plot and being free. In a
// far ring every mode also asks for no rule line across the position from
// its dot and for its own dot clearly the nearest.
type dotPlaceMode uint8

const (
	// placeUsual, for passes 1 and 2, asks nothing more.
	placeUsual dotPlaceMode = iota
	// placeOffLines, for pass 3 (LabelsAvoidLines), asks that the position
	// cross no line and, in the near ring too, have no rule line across it
	// from its dot.
	placeOffLines
	// placeOffLinesAnySide, pass 3's fallback for a label on a line, asks
	// only that the position cross no line: in the near ring it may lie
	// across a rule line.
	placeOffLinesAnySide
)

// dotRing returns ring k of the positions a label tw wide at size f may
// take beside a dot of radius r at (x, y), in order of preference: right,
// left, above, below, then the diagonals below-right, below-left,
// above-right and above-left. Ring 1 sits r + 3 px beside the dot and
// r + 2 + f/2 px above or below it (to the label's center); ring k sits k
// times as far on both axes.
func dotRing(x, y, r, tw, f, k float64) [ringSides]labelCand {
	// The explicit conversions round each product, so no platform fuses
	// it into an addition (ADR 0008); ring 1's offsets are r + 3 and
	// r + 2 + f/2 exactly, as before the far rings.
	gap := float64(k * (r + 3))
	vgap := float64(k * (r + 2 + f/2)) // center offset above or below
	return [ringSides]labelCand{
		{box{x + gap, y - f/2, x + gap + tw, y + f/2}, x + gap, y, "start"},
		{box{x - gap - tw, y - f/2, x - gap, y + f/2}, x - gap, y, "end"},
		{box{x - tw/2, y - vgap - f/2, x + tw/2, y - vgap + f/2}, x, y - vgap, "middle"},
		{box{x - tw/2, y + vgap - f/2, x + tw/2, y + vgap + f/2}, x, y + vgap, "middle"},
		{box{x + gap, y + vgap - f/2, x + gap + tw, y + vgap + f/2}, x + gap, y + vgap, "start"},
		{box{x - gap - tw, y + vgap - f/2, x - gap, y + vgap + f/2}, x - gap, y + vgap, "end"},
		{box{x + gap, y - vgap - f/2, x + gap + tw, y - vgap + f/2}, x + gap, y - vgap, "start"},
		{box{x - gap - tw, y - vgap - f/2, x - gap, y - vgap + f/2}, x - gap, y - vgap, "end"},
	}
}

// labelFits reports whether a dot label's box stays inside the plot
// horizontally and within clipPad of it vertically, so that it never runs
// into the tick labels or the margins.
func (p *plan) labelFits(b box) bool {
	if b.x0 < p.l || b.x1 > p.r || b.y0 < p.t-clipPad || b.y1 > p.b+clipPad {
		return false
	}
	return true
}

// dotLabelItem is one Dot label being placed: its point, its text and,
// once placed, the ring and side of its position (ring 0 while it has
// none). It keeps indices rather than boxes, so that 50,000 labels cost
// little memory; the position is recomputed when needed.
type dotLabelItem struct {
	s          *series
	i          int
	text       string
	tw         float64
	ring, side uint8
}

// positions returns ring k of the item's positions (see dotRing).
func (it *dotLabelItem) positions(f float64, k uint8) [ringSides]labelCand {
	x, y := it.s.at(it.i)
	return dotRing(x, y, it.s.dotR(it.i), it.tw, f, float64(k))
}

// fits reports whether position b of the item fits the plot (see
// labelFits), tested where it would be around the dot's mapped point: a
// dot that snapDots moved onto a line (along the value axis only) takes its label with
// it, on the same side, even where the move takes it half a pixel past
// the plot's edge (a dot at 0 on the zero line at the plot bottom).
func (it *dotLabelItem) fits(p *plan, b box) bool {
	if s := it.s; s.snapY != nil {
		dx, dy := p.xy(0, s.snapY[it.i])
		b = box{b.x0 - dx, b.y0 - dy, b.x1 - dx, b.y1 - dy}
	}
	return p.labelFits(b)
}

// across reports whether a rule line lies across b from the item's dot (see
// ruleLines.across).
func (it *dotLabelItem) across(rules ruleLines, b box) bool {
	x, y := it.s.at(it.i)
	return rules.across(x, y, b)
}

// at returns the item's position; it must have one.
func (it *dotLabelItem) at(f float64) labelCand {
	return it.positions(f, it.ring)[it.side]
}

// reach returns the box that holds every position of the item, the
// boxes of the last ring's.
func (it *dotLabelItem) reach(f float64) box {
	ps := it.positions(f, lastRing)
	r := ps[0].b
	for _, c := range ps[1:] {
		r = box{math.Min(r.x0, c.b.x0), math.Min(r.y0, c.b.y0), math.Max(r.x1, c.b.x1), math.Max(r.y1, c.b.y1)}
	}
	return r
}

// own returns the obstacle of the item's dot (see dotBox).
func (it *dotLabelItem) own() box {
	x, y := it.s.at(it.i)
	return dotBox(x, y, it.s.dotR(it.i))
}

// placeDotLabels places Dot labels beside their points, greedily in mark
// and point order, in up to three passes:
//
//  1. Each label takes the first position of the near ring (see dotRing)
//     that fits the plot (labelFits, tested around the mapped point of a
//     dot snapDots moved: see dotLabelItem.fits) and overlaps no dot (a
//     Dot's, a Line's Points or an end dot), no rule label (RuleX, RuleY,
//     SpanX or SpanY) and no label already placed.
//  2. Each label pass 1 could not place tries the far rings, 2 then 3, by
//     the same rules, and takes a far position only if no rule line lies
//     across it from its dot (see ruleLines.across) and its own dot is
//     clearly the nearest dot to it (see boxGrid.nearest), so that it
//     reads as that dot's label. Every label pass 1 placed was placed
//     before any far one, so the far rings move no label that pass 1
//     places. A label with no position left is dropped.
//  3. With Dot.LabelsAvoidLines, each placed label of that Dot that
//     crosses a line (see addLineSegments; the rule lines are lines too)
//     or has a rule line across it from its dot (a rule between the label
//     and its dot) moves to the first position, near ring first, that the
//     same rules allow (in a far ring, the nearest-dot test too), that
//     crosses no line and that, in every ring, has no rule line across it
//     from its dot. A label that crosses a line and finds no such
//     position takes the first near position that the same rules allow
//     and that crosses no line, even one across a rule line, since
//     keeping labels off the lines comes first. With none, a label stays
//     where it is: so a moved label lies across a rule line only if it
//     crossed a line and had no spot clear of both when it moved (room a
//     later move frees is not offered to it again). The pass repeats, up
//     to avoidRounds rounds, while a round moves a label, since a move
//     can free room for an earlier label. So the option moves labels but
//     never drops or adds one, and every label of a Dot without it stays
//     where it would be without the option.
//
// The labels come back in mark and point order. placeDotLabels also
// returns the collision grid it used (nil when no Dot has labels), whose
// checks count every comparison placement made, so tests can measure its
// work.
func (p *plan) placeDotLabels() ([]dotLabel, *boxGrid) {
	f := p.fDot
	// Every dot is an obstacle, so that no label covers another point
	// (its surface-colored ring may be touched). A label's own dot is
	// never hit: the gap clears it.
	hasLabels, avoid := false, false
	for _, s := range p.series {
		if s.kind == kindDot && s.drawn != nil {
			hasLabels, avoid = true, avoid || s.avoidLines
		}
	}
	if !hasLabels {
		return nil, nil
	}
	// Placed boxes live in a grid over the clip-padded plot, so each
	// collision test checks only nearby boxes: placement stays close to
	// linear in the number of dots, even for tens of thousands of labeled
	// dots on a large chart. Dot obstacles are centered on the nearest
	// whole pixel and grown by half a pixel, so each still covers its dot,
	// and dots within a pixel of each other are one obstacle; a cell also
	// holds a bounded number of boxes (see maxCellBoxes). Clustered dots
	// therefore cannot make each test scan the whole cluster.
	// The grid reaches past the clip rect by the largest plain dot's
	// reach (clipPad + dotRadius for circles of r 4 or less).
	edge := p.clip + p.dotMax
	placed := newBoxGrid(box{p.l - edge, p.t - edge, p.r + edge, p.b + edge}, f)
	seen := make(map[box]bool)
	nDots := 0
	for _, s := range p.series {
		if s.kind == kindDot || s.kind == kindLine && s.points {
			nDots += len(s.px)
		} else {
			nDots++
		}
	}
	dotList := make([]box, 0, nDots) // the dot obstacles, for the far rings
	addDot := func(x, y, r float64) {
		if b := dotBox(x, y, r); !seen[b] {
			seen[b] = true
			placed.add(b)
			dotList = append(dotList, b)
		}
	}
	// The dots drawn: a Dot's (plain or bubble) and a Line's Points dots,
	// and the end dot of a line without Points or of an area.
	for _, s := range p.series {
		if s.kind == kindDot || s.kind == kindLine && s.points {
			for i := range s.px {
				if x, y := s.at(i); !math.IsNaN(s.pyHi[i]) && p.inPlot(x, y) {
					addDot(x, y, s.dotR(i))
				}
			}
		} else if x, y, ok := p.endDot(s); ok {
			addDot(x, y, s.endRad)
		}
	}
	// Rule labels are drawn before dot labels and never move, so a dot
	// label keeps clear of them as it does of a dot.
	p.addRuleLabels(placed)
	for i := range p.ends {
		placed.add(p.endLabelBox(&p.ends[i]))
	}
	n := 0
	for _, s := range p.series {
		if s.kind == kindDot {
			n += len(s.drawn)
		}
	}
	items := make([]dotLabelItem, 0, n)
	maxW := math.Max(40, (p.r-p.l)/3)
	for _, s := range p.series {
		if s.kind != kindDot || s.drawn == nil {
			continue
		}
		for i, label := range s.drawn {
			x, y := s.at(i)
			if label == "" || math.IsNaN(s.pyHi[i]) || !p.inPlot(x, y) {
				continue
			}
			text := textwidth.Truncate(label, f, maxW)
			items = append(items, dotLabelItem{s: s, i: i, text: text, tw: textwidth.Width(text, f)})
		}
	}
	// The dots alone, for the nearest-dot rule of the far rings, go in a
	// grid of their own, built when a far position is first free.
	var dots *boxGrid
	var segs *segGrid
	rules := p.ruleLines()
	// try places it at the first position of ring k that fits the plot, is
	// free and passes the tests of mode (see dotPlaceMode): in a far ring,
	// always with no rule line across it from its dot and clearly nearest
	// its own dot. It reports whether it placed it.
	try := func(it *dotLabelItem, k uint8, mode dotPlaceMode) bool {
		lines := mode != placeUsual
		for side, c := range it.positions(f, k) {
			if !it.fits(p, c.b) || !placed.free(c.b) || lines && !segs.clear(c.b) {
				continue
			}
			if (k > nearRing || mode == placeOffLines) && it.across(rules, c.b) {
				continue
			}
			if k > nearRing {
				if dots == nil {
					dots = newBoxGrid(placed.area, f)
					for _, d := range dotList {
						dots.add(d)
					}
				}
				if !dots.nearest(it.own(), c.b) {
					continue
				}
			}
			placed.add(c.b)
			it.ring, it.side = k, uint8(side)
			return true
		}
		return false
	}
	// Pass 1: the near ring.
	pending := false
	for k := range items {
		pending = !try(&items[k], nearRing, placeUsual) || pending
	}
	// Pass 2: the far rings, for the labels pass 1 dropped.
	if pending {
		for k := range items {
			it := &items[k]
			for ring := uint8(nearRing + 1); ring <= lastRing && it.ring == 0; ring++ {
				try(it, ring, placeUsual)
			}
		}
	}
	// Pass 3: the labels that LabelsAvoidLines moves off the lines, and off
	// the far side of rule lines. A label only ever moves from across a
	// line, or across a rule line from its dot, to clear of the lines, so a
	// round that moves one can free room for one before it: the pass
	// repeats while a round moves a label, up to avoidRounds rounds, each
	// after the first trying only the labels that room is within reach of.
	if avoid {
		segs = newSegGrid(placed)
		p.addLineSegments(segs)
		var crossing []int
		for k := range items {
			it := &items[k]
			if it.ring == 0 || !it.s.avoidLines {
				continue
			}
			if b := it.at(f).b; !segs.clear(b) || it.across(rules, b) {
				crossing = append(crossing, k)
			}
		}
		// freed holds the boxes the last round's moves left: lines and
		// other labels never free room otherwise, so a later round tries
		// again only the labels that could reach one of them.
		var freed *boxGrid
		for round := 0; round < avoidRounds && len(crossing) > 0; round++ {
			var next *boxGrid
			left := crossing[:0]
			for _, k := range crossing {
				it := &items[k]
				if freed != nil && freed.free(it.reach(f)) {
					left = append(left, k)
					continue
				}
				at := it.at(f).b
				placed.remove(at)
				moved := false
				for r := uint8(nearRing); r <= lastRing && !moved; r++ {
					moved = try(it, r, placeOffLines)
				}
				// A label on a line with no spot clear of the rules still
				// gets off the line, beside its dot if it can, even across
				// a rule line: keeping labels off the lines comes first.
				// (Without rule lines the near ring has nothing new to
				// offer.)
				if !moved && rules.any() && !segs.clear(at) {
					moved = try(it, nearRing, placeOffLinesAnySide)
				}
				if moved {
					if next == nil {
						next = newBoxGrid(placed.area, f)
					}
					next.add(at)
				} else {
					placed.add(at)
					left = append(left, k)
				}
			}
			if freed != nil {
				placed.checks += freed.checks
			}
			if next == nil {
				break // nothing moved, so nothing more can
			}
			freed, crossing = next, left
		}
	}
	if dots != nil {
		placed.checks += dots.checks
	}
	if segs != nil {
		placed.checks += segs.checks
	}
	var out []dotLabel
	for k := range items {
		if it := &items[k]; it.ring != 0 {
			c := it.at(f)
			out = append(out, dotLabel{it.text, c.tx, c.ty, c.anchor, it.ring, it.s.pointCSS("hp-label hp-dot-label", it.i)})
		}
	}
	return out, placed
}

// dotBox returns the label obstacle of a dot of radius r at (x, y): a
// square centered on the nearest whole pixel and grown by half a pixel, so
// that it still covers the dot and dots within a pixel of each other make
// one obstacle.
func dotBox(x, y, r float64) box {
	r += 0.5
	cx, cy := math.Round(x), math.Round(y)
	return box{cx - r, cy - r, cx + r, cy + r}
}

// addRuleLabels adds to g the box of every drawn rule label: the RuleX,
// SpanX and SpanY labels placed at build time (see placeAnnotLabels), then
// the RuleY labels where writeRules draws them.
func (p *plan) addRuleLabels(g *boxGrid) {
	for i := range p.annItems {
		if it := &p.annItems[i]; it.text != "" {
			g.add(p.ruleLabelBox(it.text, it.lx, it.ly, it.anchor))
		}
	}
	rules, ys := p.visibleRules()
	for i, r := range rules {
		if p.turn {
			if t := p.ruleText[i]; t.text != "" {
				g.add(p.ruleLabelBox(t.text, t.x, t.y, t.anchor))
			}
		} else if r.Label != "" {
			text, ly := p.ruleYLabel(r.Label, ys[i])
			g.add(p.ruleLabelBox(text, p.r, ly, "end"))
		}
	}
}

// ruleLabelBox returns the box a rule label covers, drawn at the rule-label
// size with its baseline at (lx, ly) and the text-anchor anchor: from a
// font size above the baseline to a fifth of one below it, so that
// descenders count.
func (p *plan) ruleLabelBox(text string, lx, ly float64, anchor string) box {
	f := p.fRule
	tw := textwidth.Width(text, f)
	x0 := lx
	switch anchor {
	case "end":
		x0 = lx - tw
	case "middle":
		x0 = lx - tw/2
	}
	return box{x0, ly - f, x0 + tw, ly + 0.2*f}
}

// dotR returns how far point i of a Dot reaches from its center: its
// bubble's radius, the mark's Radius for a circle, or the distance to a
// symbol's farthest corner, so that labels clear a bubble, a large dot or
// a triangle as they clear a dot of r 4 (W4).
func (s *series) dotR(i int) float64 {
	if s.rad != nil {
		return s.rad[i]
	}
	if y := s.symbol(i); y != nil {
		return float64(s.dotRad * y.reach)
	}
	return s.dotRad
}

// directGap returns how far right of its last point a series' direct
// label starts: directOffset beside an end dot of r 4, moved by as much as
// the series' end dot is larger or smaller, so that the gap between dot
// and label stays 4 px. A Line with Points has no end dot; its last point
// is a dot of PointRadius.
func (s *series) directGap() float64 {
	if s.points {
		return directOffset + (s.dotRad - dotRadius)
	}
	return directOffset + (s.endRad - dotRadius)
}

// boxGrid holds placed boxes in a uniform grid of square cells over an
// area. A box is recorded in every cell it touches, so a query scans only
// the cells its own box touches. Boxes reaching past the area are
// recorded in, and queried against, the edge cells. Answers are exact
// except that a full cell (maxCellBoxes) counts as occupied.
type boxGrid struct {
	area       box
	cell       float64
	cols, rows int
	cells      [][]box
	// checks counts the box comparisons free has made, so tests can
	// assert that placement does bounded work per query.
	checks int
}

// maxGridSide bounds a boxGrid's columns and rows, so that a huge chart
// costs at most 256 × 256 cell headers (1.5 MB).
const maxGridSide = 256

// maxCellBoxes bounds the boxes one cell records. A full cell counts as
// occupied, so a query costs at most maxCellBoxes comparisons per cell
// however densely dots cluster (80,000 dots in one cell made placement
// quadratic). At the default font size and up to 4096 px a cell is at
// most 16 px square, so 64 distinct dots touching it leave no room for a
// label anyway (placed labels never overlap, so they cannot fill a cell).
const maxCellBoxes = 64

// newBoxGrid returns an empty grid over area with cells of at least size
// px, grown as needed to keep within maxGridSide cells per side.
func newBoxGrid(area box, size float64) *boxGrid {
	w, h := math.Max(1, area.x1-area.x0), math.Max(1, area.y1-area.y0)
	cell := math.Max(math.Max(1, size), math.Max(w, h)/maxGridSide)
	g := &boxGrid{area: area, cell: cell}
	g.cols = max(1, min(maxGridSide, int(math.Ceil(w/cell))))
	g.rows = max(1, min(maxGridSide, int(math.Ceil(h/cell))))
	g.cells = make([][]box, g.cols*g.rows)
	return g
}

// index returns the cell index along one axis for coordinate v, clamped
// to [0, n).
func (g *boxGrid) index(v, origin float64, n int) int {
	i := math.Floor((v - origin) / g.cell)
	return int(math.Max(0, math.Min(float64(n-1), i)))
}

// span returns the range of cells that b touches.
func (g *boxGrid) span(b box) (c0, c1, r0, r1 int) {
	return g.index(b.x0, g.area.x0, g.cols), g.index(b.x1, g.area.x0, g.cols),
		g.index(b.y0, g.area.y0, g.rows), g.index(b.y1, g.area.y0, g.rows)
}

func (g *boxGrid) add(b box) {
	c0, c1, r0, r1 := g.span(b)
	for r := r0; r <= r1; r++ {
		for c := c0; c <= c1; c++ {
			// A full cell is occupied whatever else it would hold.
			if i := r*g.cols + c; len(g.cells[i]) < maxCellBoxes {
				g.cells[i] = append(g.cells[i], b)
			}
		}
	}
}

// free reports whether b overlaps no box in the grid and touches no full
// cell.
func (g *boxGrid) free(b box) bool {
	c0, c1, r0, r1 := g.span(b)
	for r := r0; r <= r1; r++ {
		for c := c0; c <= c1; c++ {
			cell := g.cells[r*g.cols+c]
			if len(cell) >= maxCellBoxes {
				return false
			}
			for _, o := range cell {
				g.checks++
				if b.overlaps(o) {
					return false
				}
			}
		}
	}
	return true
}

// remove takes b, added before, out of the grid. A full cell keeps it: it
// may hold boxes it did not record, so it stays full, and adding b again
// leaves the grid as it was.
func (g *boxGrid) remove(b box) {
	c0, c1, r0, r1 := g.span(b)
	for r := r0; r <= r1; r++ {
		for c := c0; c <= c1; c++ {
			i := r*g.cols + c
			cell := g.cells[i]
			if len(cell) >= maxCellBoxes {
				continue
			}
			for j, o := range cell {
				if o == b {
					g.cells[i] = append(cell[:j], cell[j+1:]...)
					break
				}
			}
		}
	}
}

// nearest reports whether own, a dot's obstacle in a grid of dot obstacles
// (see dotBox), is clearly the nearest dot to the label box b, edge to
// edge: every other dot is farther from b than own is, by at least
// farMargin px or farRatio of own's distance, whichever is more, so that
// a label there reads as own's and not as a close neighbor's. A full cell
// within reach counts as holding a nearer dot.
func (g *boxGrid) nearest(own, b box) bool {
	d := edgeDist(own, b)
	// The product is rounded explicitly (ADR 0008), so that no platform
	// fuses it into the addition.
	need := d + math.Max(farMargin, float64(d*farRatio))
	// A dot nearer than need has its obstacle within need of b on both
	// axes.
	q := box{b.x0 - need, b.y0 - need, b.x1 + need, b.y1 + need}
	c0, c1, r0, r1 := g.span(q)
	for r := r0; r <= r1; r++ {
		for c := c0; c <= c1; c++ {
			cell := g.cells[r*g.cols+c]
			if len(cell) >= maxCellBoxes {
				return false
			}
			for _, o := range cell {
				g.checks++
				if o == own || o.x0 > q.x1 || o.x1 < q.x0 || o.y0 > q.y1 || o.y1 < q.y0 {
					continue
				}
				if edgeDist(o, b) < need {
					return false
				}
			}
		}
	}
	return true
}

// ruleLines holds the positions of the drawn rule lines, sorted: the x of
// each RuleX line and the y of each RuleY line inside the Y domain, as
// drawn (on half pixels, see crisp); in a horizontal chart the other way
// round.
type ruleLines struct{ xs, ys []float64 }

// ruleLines returns the chart's rule lines.
func (p *plan) ruleLines() ruleLines {
	var r ruleLines
	for i := range p.annItems {
		if it := &p.annItems[i]; it.a.kind == annRuleX {
			r.xs = append(r.xs, it.x)
		}
	}
	_, r.ys = p.visibleRules()
	if p.turn {
		r.xs, r.ys = r.ys, r.xs
	}
	sort.Float64s(r.xs)
	sort.Float64s(r.ys)
	return r
}

// any reports whether the chart draws a rule line.
func (r ruleLines) any() bool { return len(r.xs) > 0 || len(r.ys) > 0 }

// across reports whether a rule line lies across the label box b from its
// dot at (x, y), so that the label would read as the next period's or
// band's: whether a line passes through b, or between b and the dot. A
// line within lineReach of the dot's center (a rule at the dot's own
// value, drawn on the half pixel: a RuleY through a Dot's center, which
// snapDots moves onto it, or beside a Line's point, or a RuleX beside
// either) runs through the dot, which is then on
// both sides of it: b may lie on either side, but not across it. A line
// touching b's far edge, away from the dot, does not count, nor one
// touching b's edges on an axis where b spans the dot; one touching its
// near edge lies between b and the dot, and does.
func (r ruleLines) across(x, y float64, b box) bool {
	return within(r.xs, math.Min(b.x0, x+lineReach), math.Max(b.x1, x-lineReach)) ||
		within(r.ys, math.Min(b.y0, y+lineReach), math.Max(b.y1, y-lineReach))
}

// within reports whether a value of the sorted vs lies strictly between lo
// and hi.
func within(vs []float64, lo, hi float64) bool {
	i := sort.Search(len(vs), func(i int) bool { return vs[i] > lo })
	return i < len(vs) && vs[i] < hi
}

// edgeDist returns how far the dot whose obstacle is o (see dotBox) lies
// from the box b: from the obstacle's edge, as a circle, to the nearest
// point of b. The products are rounded explicitly (ADR 0008), so that a
// tie between two dots breaks alike on every platform.
func edgeDist(o, b box) float64 {
	cx, cy := (o.x0+o.x1)/2, (o.y0+o.y1)/2
	dx := math.Max(0, math.Max(b.x0-cx, cx-b.x1))
	dy := math.Max(0, math.Max(b.y0-cy, cy-b.y1))
	return math.Sqrt(float64(dx*dx)+float64(dy*dy)) - (o.x1-o.x0)/2
}
