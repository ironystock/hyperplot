package plot

import "math"

// seg is a straight piece of a drawn line, from (x0, y0) to (x1, y1) in
// pixels; the two ends are equal for an isolated point.
type seg struct{ x0, y0, x1, y1 float64 }

// lineReach is how far a line obstacle reaches from its center line: half
// a series line's 2 px stroke (a rule's 1 px stroke reaches less, so it
// is covered too).
const lineReach = 1

// maxCellSegs bounds the segments one segGrid cell records. A full cell
// counts as crossed by a line, so a query costs at most maxCellSegs tests
// per cell however densely lines pass through it.
const maxCellSegs = 64

// monotoneSteps is the number of straight segments a monotone curve's
// cubic piece is flattened into as a line obstacle.
const monotoneSteps = 8

// segGrid holds line segments in a uniform grid of square cells, the
// same as a boxGrid's, for Dot.LabelsAvoidLines. A segment is recorded in
// every cell it passes within lineReach of, not in every cell of its
// bounding box, so a long diagonal costs a line of cells rather than the
// whole grid. Segments reaching past the area are recorded in, and
// queried against, the edge cells.
type segGrid struct {
	area       box
	cell       float64
	cols, rows int
	cells      [][]seg
	// checks counts the segment tests clear has made, so tests can
	// assert that placement does bounded work per query.
	checks int
}

// newSegGrid returns an empty segment grid with the cells of g.
func newSegGrid(g *boxGrid) *segGrid {
	return &segGrid{area: g.area, cell: g.cell, cols: g.cols, rows: g.rows, cells: make([][]seg, g.cols*g.rows)}
}

// index returns the cell index along one axis for coordinate v, clamped
// to [0, n), as boxGrid.index does.
func (g *segGrid) index(v, origin float64, n int) int {
	i := math.Floor((v - origin) / g.cell)
	return int(math.Max(0, math.Min(float64(n-1), i)))
}

// add records s in the cells it passes within lineReach of. It walks the
// columns s spans; in each it takes the y range of the part of s inside
// that column, widened by lineReach on both axes (the edge columns reach
// outward without end). Segments that stay clear of the area are skipped:
// no label can meet them.
func (g *segGrid) add(s seg) {
	xlo, xhi := math.Min(s.x0, s.x1), math.Max(s.x0, s.x1)
	ylo, yhi := math.Min(s.y0, s.y1), math.Max(s.y0, s.y1)
	if !(xhi+lineReach >= g.area.x0 && xlo-lineReach <= g.area.x1 && yhi+lineReach >= g.area.y0 && ylo-lineReach <= g.area.y1) {
		return // also skips a segment with a NaN end
	}
	c0, c1 := g.index(xlo-lineReach, g.area.x0, g.cols), g.index(xhi+lineReach, g.area.x0, g.cols)
	for c := c0; c <= c1; c++ {
		lo, hi := xlo, xhi
		if c > 0 {
			lo = math.Max(lo, g.area.x0+float64(float64(c)*g.cell)-lineReach)
		}
		if c < g.cols-1 {
			hi = math.Min(hi, g.area.x0+float64(float64(c+1)*g.cell)+lineReach)
		}
		y0, y1 := ylo, yhi
		if s.x0 != s.x1 {
			a, b := s.yAt(lo), s.yAt(hi)
			y0, y1 = math.Min(a, b), math.Max(a, b)
		}
		r0, r1 := g.index(y0-lineReach, g.area.y0, g.rows), g.index(y1+lineReach, g.area.y0, g.rows)
		for r := r0; r <= r1; r++ {
			if i := r*g.cols + c; len(g.cells[i]) < maxCellSegs {
				g.cells[i] = append(g.cells[i], s)
			}
		}
	}
}

// yAt returns the y of the (non-vertical) segment's line at x.
func (s seg) yAt(x float64) float64 {
	return s.y0 + float64((x-s.x0)*((s.y1-s.y0)/(s.x1-s.x0)))
}

// clear reports whether the label box b keeps lineReach clear of every
// recorded segment and touches no full cell.
func (g *segGrid) clear(b box) bool {
	q := box{b.x0 - lineReach, b.y0 - lineReach, b.x1 + lineReach, b.y1 + lineReach}
	c0, c1 := g.index(q.x0, g.area.x0, g.cols), g.index(q.x1, g.area.x0, g.cols)
	r0, r1 := g.index(q.y0, g.area.y0, g.rows), g.index(q.y1, g.area.y0, g.rows)
	for r := r0; r <= r1; r++ {
		for c := c0; c <= c1; c++ {
			cell := g.cells[r*g.cols+c]
			if len(cell) >= maxCellSegs {
				return false
			}
			for _, s := range cell {
				g.checks++
				if s.crosses(q) {
					return false
				}
			}
		}
	}
	return true
}

// crosses reports whether s enters the box q (touching its edge does not
// count): its bounding box overlaps q, and q's corners do not all lie
// strictly on one side of its line. An isolated point (both ends equal)
// crosses q when it lies inside. The side products are rounded explicitly
// (ADR 0008), so that every platform agrees.
func (s seg) crosses(q box) bool {
	if math.Max(s.x0, s.x1) <= q.x0 || math.Min(s.x0, s.x1) >= q.x1 ||
		math.Max(s.y0, s.y1) <= q.y0 || math.Min(s.y0, s.y1) >= q.y1 {
		return false
	}
	dx, dy := s.x1-s.x0, s.y1-s.y0
	side := func(x, y float64) float64 { return float64(dx*(y-s.y0)) - float64(dy*(x-s.x0)) }
	a, b, c, d := side(q.x0, q.y0), side(q.x1, q.y0), side(q.x0, q.y1), side(q.x1, q.y1)
	if a > 0 && b > 0 && c > 0 && d > 0 || a < 0 && b < 0 && c < 0 && d < 0 {
		return false
	}
	return true
}

// addLineSegments records in g every line a label may cross: each Line's
// and each Area's stroked upper edge, rebuilt from its points as linePath
// draws it (straight pieces, step pairs, and monotone pieces flattened to
// monotoneSteps segments; an isolated point as a zero-length segment), in
// series and segment order; then each RuleX line and each drawn RuleY
// line. An Area's unstroked lower edge is not a line.
func (p *plan) addLineSegments(g *segGrid) {
	for _, s := range p.series {
		if s.kind != kindLine && s.kind != kindArea {
			continue
		}
		xs, ys := s.px, s.pyHi
		for _, r := range runs(len(xs), func(i int) bool { return !math.IsNaN(xs[i]) && !math.IsNaN(ys[i]) }) {
			pts := make([]pt, 0, r[1]-r[0])
			for i := r[0]; i < r[1]; i++ {
				pts = append(pts, pt{xs[i], ys[i]})
			}
			if len(pts) == 1 {
				g.add(seg{pts[0].x, pts[0].y, pts[0].x, pts[0].y})
				continue
			}
			from := pts[0]
			for _, q := range curvePieces(pts, s.curve) {
				if !q.cubic {
					g.add(seg{from.x, from.y, q.to.x, q.to.y})
					from = q.to
					continue
				}
				prev := from
				for k := 1; k <= monotoneSteps; k++ {
					next := q.to
					if k < monotoneSteps {
						next = cubicAt(from, q.c1, q.c2, q.to, float64(k)/monotoneSteps)
					}
					g.add(seg{prev.x, prev.y, next.x, next.y})
					prev = next
				}
				from = q.to
			}
		}
	}
	for i := range p.annItems {
		if it := &p.annItems[i]; it.a.kind == annRuleX {
			g.add(p.ruleSeg(it.x, !p.turn))
		}
	}
	_, ys := p.visibleRules()
	for _, y := range ys {
		g.add(p.ruleSeg(y, p.turn))
	}
}

// ruleSeg returns a rule line across the whole plot: at x = v when it is
// vertical, and at y = v otherwise.
func (p *plan) ruleSeg(v float64, vertical bool) seg {
	if vertical {
		return seg{v, p.t, v, p.b}
	}
	return seg{p.l, v, p.r, v}
}

// cubicAt returns the point at t of the cubic Bézier curve a, c1, c2, b,
// by de Casteljau's construction; lerp rounds each product explicitly
// (ADR 0008).
func cubicAt(a, c1, c2, b pt, t float64) pt {
	lerp := func(u, v pt) pt { return pt{u.x + float64(t*(v.x-u.x)), u.y + float64(t*(v.y-u.y))} }
	ab, bc, cd := lerp(a, c1), lerp(c1, c2), lerp(c2, b)
	abc, bcd := lerp(ab, bc), lerp(bc, cd)
	return lerp(abc, bcd)
}
