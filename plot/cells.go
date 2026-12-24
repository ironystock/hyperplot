package plot

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
)

// This file holds the Cells mark (ADR 0008): its validation, its cells'
// steps, keys and geometry, and how it is drawn, read and described. The
// pure binning helpers it pairs with are in bin.go.

// Cells draws an even grid of square cells over a linear x and y, each
// colored by its value in steps of the sequential ramp: a binned heatmap
// of positions, such as shot counts or goal rates on a rink, beside
// [Dot] marks and [Shape] annotations. The caller bins (see [BinXY],
// [Ratio] and [NiceThresholds]); Cells draws.
//
// Cell i covers [X0+c·Size, X0+(c+1)·Size) × [Y0+r·Size, Y0+(r+1)·Size),
// with c = i % Cols and r = i / Cols: Values is row-major, its bottom row
// first. A cell whose value is missing (NaN, ±Inf or beyond ±1e300) is not
// drawn and has no tooltip or table row, so an empty bin shows the plot
// behind it. The automatic domains cover the whole grid, empty cells
// included, so a live chart's axes stay put as cells fill.
//
// Colors are stepped, never continuous: Thresholds splits the values into
// two to seven steps, and each step takes a class of the ramp
// ([Palette.Sequential]): a value v is in step i when Thresholds[i-2] ≤ v <
// Thresholds[i-1], below the first edge in step 1 and at or above the last
// in the top step. Pass the same thresholds to every frame of a live
// chart, so that a cell keeps its color while its value does. The legend
// shows one key per step, with its range, in place of an entry for the
// series. Without the stylesheet cells fall back to steps of opacity in
// the series' color.
//
// Cells are read in the scatter hover mode: the pointer and the keyboard
// reach each drawn cell at its center, and a cell reads as its heading
// (by default its x and y ranges, "65–70, 20–25") and its value. Beside
// dots, which the pointer and the keyboard reach as well, cells are hard
// to read that way: a chart with both is for display (an overlay on a
// stream), and one for reading shows cells or dots. A cell whose center
// is outside the x domain is drawn, clipped, and cannot be hovered.
//
// A chart holds at most one Cells, which shares it only with [Dot] marks
// and annotations, on Floats x values; list the Cells before the dots so
// that the dots paint over it, and pin a dot's Slot to keep its color
// (series take slots in mark order). Put lines that must show over the
// opaque cells (a rink's) in a [Shape] with Over. Values never make Render
// fail; the grid's shape does: Size must be finite and positive, Cols at
// least 1, Values a whole number of rows and at most 2,000 cells, and with
// a fixed X.Domain each domain edge inside the grid must lie on one of its
// grid lines, so that no cell straddles it.
type Cells struct {
	// Name identifies the series in tooltips, the data table and the
	// description.
	Name string
	// X0 and Y0 are the grid's lower-left corner, in data units.
	X0, Y0 float64
	// Size is the width and height of a cell, in data units.
	Size float64
	// Cols is the number of cells in a grid row.
	Cols int
	// Values holds one value per cell, row-major, bottom row first. Its
	// length is a multiple of Cols, at most 2,000.
	Values []float64
	// Thresholds holds the 1 to 6 edges between steps, finite and
	// strictly ascending; it is required. See [NiceThresholds].
	Thresholds []float64
	// Format writes a cell's value and the legend's step ranges. nil
	// writes a plain number, not through Chart.Y, whose units are the
	// grid's (feet on a rink).
	Format func(float64) string
	// Headings optionally heads each cell's tooltip and table row in place
	// of its x and y ranges. If set, it has one entry per cell; an empty
	// entry keeps the default.
	Headings []string
	// Texts optionally replaces each cell's value text in its tooltip,
	// title and table row, such as "25%; Goals 3; Shots 12". If set, it
	// has one entry per cell; an empty entry keeps the formatted value.
	Texts []string
	// Slot pins the series' color slot; see [Line]. The slot colors no
	// cell (the ramp does), but the cells' series takes one like any
	// series, and their tooltip rows show no color key.
	Slot int
	// Class adds CSS classes to the series group; see [Line].
	Class string
}

func (Cells) isMark() {}

// maxCells is the most cells a Cells grid may hold (W10's cap). A full
// rink in 5 ft cells is 40 × 17 = 680.
const maxCells = 2000

// cellGrid is a Cells mark as the renderer sees it, beside its series:
// the grid, its values and thresholds (aliasing the caller's), and per
// cell the ramp class and the id key, both set by checkCells.
type cellGrid struct {
	x0, y0, size    float64
	cols, rows      int
	vals            []float64
	edges           []float64
	format          func(float64) string
	headings, texts []string
	// q is each cell's ramp class, 1 to 7, or 0 for a cell not drawn.
	q []int8
	// key is each drawn cell's id key (see cellKeys), "" for the others.
	key []string
}

// rampClasses maps the step of a value among n steps (n = 2 to 7) to its
// ramp class (spec/spec.md §3.3): the steps are spread over the seven
// classes so that their lightness stays far apart.
var rampClasses = [8][]int8{
	2: {2, 6},
	3: {1, 4, 7},
	4: {1, 3, 5, 7},
	5: {1, 2, 4, 6, 7},
	6: {1, 2, 3, 5, 6, 7},
	7: {1, 2, 3, 4, 5, 6, 7},
}

// rampOpacity is each ramp class's fill-opacity, the presentation
// fallback that keeps the steps apart without the stylesheet (whose
// .hp-qN rules fill them opaque from the ramp's tokens).
var rampOpacity = [8]string{1: "0.15", 2: "0.3", 3: "0.42", 4: "0.55", 5: "0.7", 6: "0.85", 7: "1"}

// edgeX returns the x of the grid line c, computed so that no platform
// fuses the multiply and add (spec/spec.md §3.3): every port finds the
// same edges and centers.
func (g *cellGrid) edgeX(c int) float64 { return g.x0 + float64(float64(c)*g.size) }

// edgeY returns the y of the grid line r; see edgeX.
func (g *cellGrid) edgeY(r int) float64 { return g.y0 + float64(float64(r)*g.size) }

// centerX returns the x of the center of the cells in column c.
func (g *cellGrid) centerX(c int) float64 { return g.x0 + float64((float64(c)+0.5)*g.size) }

// centerY returns the y of the center of the cells in row r.
func (g *cellGrid) centerY(r int) float64 { return g.y0 + float64((float64(r)+0.5)*g.size) }

// step returns the step of v among the thresholds, 1 for a value below the
// first edge up to len(edges)+1 for one at or above the last.
func (g *cellGrid) step(v float64) int {
	n := 1
	for _, t := range g.edges {
		if v >= t {
			n++
		}
	}
	return n
}

// class returns the ramp class of v.
func (g *cellGrid) class(v float64) int8 {
	return rampClasses[len(g.edges)+1][g.step(v)-1]
}

// checkCells validates a Cells mark's grid and sets the series' x and y
// to the centers of its cells, its ramp classes and its keys. Values
// themselves are never an error.
func (p *plan) checkCells(s *series, desc func() string) error {
	g := s.cells
	fail := func(format string, args ...any) error {
		return fmt.Errorf("hyperplot: %s: "+format, append([]any{desc()}, args...)...)
	}
	if !valid(g.x0) || !valid(g.y0) {
		return fail("X0 %v and Y0 %v must be finite and within ±1e300", g.x0, g.y0)
	}
	if !(g.size > 0) || !valid(g.size) {
		return fail("Size %v must be finite and positive", g.size)
	}
	if g.cols < 1 {
		return fail("Cols %d must be at least 1", g.cols)
	}
	n := len(g.vals)
	if n%g.cols != 0 {
		return fail("Values has %d values, not a whole number of rows of Cols %d", n, g.cols)
	}
	if n > maxCells {
		return fail("the grid has %d cells, more than %d", n, maxCells)
	}
	g.rows = n / g.cols
	if !valid(g.edgeX(g.cols)) || !valid(g.edgeY(g.rows)) {
		return fail("the grid's far edges (%v, %v) are beyond ±1e300", g.edgeX(g.cols), g.edgeY(g.rows))
	}
	if k := len(g.edges); k < 1 || k > 6 {
		return fail("Thresholds has %d edges; give 1 to 6", k)
	}
	for i, t := range g.edges {
		if !valid(t) || i > 0 && !(t > g.edges[i-1]) {
			return fail("Thresholds %v must be finite and strictly ascending", g.edges)
		}
	}
	if g.headings != nil && len(g.headings) != n {
		return fail("Headings has %d values but Values has %d", len(g.headings), n)
	}
	if g.texts != nil && len(g.texts) != n {
		return fail("Texts has %d values but Values has %d", len(g.texts), n)
	}
	g.headings, g.texts = validTexts(g.headings), validTexts(g.texts)
	// (A domain that Align gave the chart holds the whole of every grid that
	// has cells, and may end anywhere in one that waits for them.)
	if d := p.c.X.Domain; d[0] != d[1] && !p.c.X.aligned() {
		lo, hi := math.Min(d[0], d[1]), math.Max(d[0], d[1])
		for _, e := range []float64{lo, hi} {
			if e <= g.edgeX(0) || e >= g.edgeX(g.cols) {
				continue
			}
			c := math.Round((e - g.x0) / g.size)
			if math.Abs(g.edgeX(int(c))-e) > 1e-9*g.size {
				return fail("X.Domain edge %v cuts through a column of cells; start the grid or the domain on a grid line", e)
			}
		}
	}
	xs, ys := make(Floats, n), make([]float64, n)
	g.q = make([]int8, n)
	for i, v := range g.vals {
		c, r := i%g.cols, i/g.cols
		xs[i], ys[i] = g.centerX(c), g.centerY(r)
		if valid(v) {
			g.q[i] = g.class(v)
		}
	}
	s.x, s.y = xs, ys
	g.key = cellKeys(g)
	return nil
}

// cellKeys returns each drawn cell's id key (spec/spec.md §4.1): in one
// key set per series, in row-major order, the hash of "{x}/{y}", its
// center in the number form. A center does not move as other cells empty
// or fill, so neither does a cell's id.
func cellKeys(g *cellGrid) []string {
	key := make([]string, len(g.q))
	seen := make(map[string]bool)
	for i, q := range g.q {
		if q == 0 {
			continue
		}
		c, r := i%g.cols, i/g.cols
		key[i] = uniqueKey(wireNumber(g.centerX(c))+"/"+wireNumber(g.centerY(r)), seen)
	}
	return key
}

// cellEdges fills a Cells series' edges: each drawn cell's center y as
// its hi, NaN for the others; lo is NaN throughout.
func cellEdges(s *series) {
	g := s.cells
	n := len(s.y)
	s.lo, s.hi = make([]float64, n), make([]float64, n)
	for i := range n {
		s.lo[i], s.hi[i] = math.NaN(), math.NaN()
		if g.q[i] != 0 {
			s.hi[i] = s.y[i]
		}
	}
}

// cellExtents joins the whole grid to the raw extents, empty cells
// included, so that automatic domains do not move as cells fill.
func (p *plan) cellExtents(s *series) {
	g := s.cells
	if len(g.vals) == 0 {
		return
	}
	p.xMin, p.xMax = math.Min(p.xMin, g.edgeX(0)), math.Max(p.xMax, g.edgeX(g.cols))
	p.yLo, p.yHi = math.Min(p.yLo, g.edgeY(0)), math.Max(p.yHi, g.edgeY(g.rows))
	p.hasX = true
}

// number formats a cell's value, or a threshold, with Cells.Format or
// as a plain number.
func (g *cellGrid) number(v float64) string {
	if g.format != nil {
		if s := g.format(v); s != "" {
			return validText(s)
		}
		return missing
	}
	return formatValue(v)
}

// cellValue returns cell i's value as tooltips, titles and the table read
// it: its Texts entry, or its formatted value.
func (p *plan) cellValue(s *series, i int) string {
	g := s.cells
	if i < len(g.texts) && g.texts[i] != "" {
		return dashText(g.texts[i])
	}
	if !valid(g.vals[i]) {
		return missing
	}
	return dashText(g.number(g.vals[i]))
}

// cellHeading returns cell i's heading: its Headings entry, or its x and
// y ranges through X.Format and Y.Format, "65–70, 20–25".
func (p *plan) cellHeading(s *series, i int) string {
	g := s.cells
	if i < len(g.headings) && g.headings[i] != "" {
		return g.headings[i]
	}
	c, r := i%g.cols, i/g.cols
	return p.xPlain(g.edgeX(c)) + "–" + p.xPlain(g.edgeX(c+1)) + p.xUnit + ", " +
		p.yNumber(g.edgeY(r)) + "–" + p.yNumber(g.edgeY(r+1)) + p.yUnit
}

// writeCells draws a Cells series' drawn cells in row-major order: each a
// rectangle path.hp-cell.hp-q{N} with its id and native title, filled in
// currentColor at its class's fallback opacity.
func (p *plan) writeCells(w *svg.Writer, s *series) {
	g := s.cells
	var d svg.Path
	for i, q := range g.q {
		if q == 0 {
			continue
		}
		c, r := i%g.cols, i/g.cols
		l, rt := clampPx(p.x.lin.Map(g.edgeX(c))), clampPx(p.x.lin.Map(g.edgeX(c+1)))
		b, t := clampPx(p.y.Map(g.edgeY(r))), clampPx(p.y.Map(g.edgeY(r+1)))
		d = svg.Path{}
		d.M(l, b).H(rt).V(t).H(l).Z()
		n := strconv.Itoa(int(q))
		w.Open("path", svg.A("id", p.id+"-c-"+s.key+"-"+g.key[i]), svg.A("class", "hp-cell hp-q"+n),
			svg.A("d", d.String()), svg.A("fill", "currentColor"), svg.A("fill-opacity", rampOpacity[q]))
		w.Elem("title", p.pointTitle(s, i))
		w.Close("path")
	}
}

// cellLegend returns the legend's ramp keys for a Cells series, one per
// step with its range: "< 10%", "10%–20%", "≥ 40%". They depend on the
// thresholds only, so the legend stays put while values change.
func (s *series) cellLegend() []legendEntry {
	return rampLegend(s.cells.edges, s.cells.number, "")
}

// rampLegend returns the ramp keys of the steps between edges, whose
// numbers number writes, each label ending in unit: "< 10 ms",
// "10–20 ms", "≥ 40 ms".
func rampLegend(edges []float64, number func(float64) string, unit string) []legendEntry {
	n := len(edges) + 1
	es := make([]legendEntry, n)
	for i := range n {
		var label string
		switch i {
		case 0:
			label = "< " + number(edges[0])
		case n - 1:
			label = "≥ " + number(edges[n-2])
		default:
			label = number(edges[i-1]) + "–" + number(edges[i])
		}
		q := rampClasses[n][i]
		es[i] = legendEntry{class: "hp-q" + strconv.Itoa(int(q)), opacity: rampOpacity[q], label: label + unit, key: keySwatch}
	}
	return es
}

// maxCellsNamed is how many of the highest cells the description names.
const maxCellsNamed = 3

// describeCells returns the description's sentences on a Cells series'
// cells inside the x domain: how many, the grid, the range of their
// values and the number of steps, and the highest three (ties in
// row-major order), so that a screen reader hears the hot spots without
// reading every row.
func (p *plan) describeCells(s *series) string {
	g := s.cells
	var in []int
	for i, q := range g.q {
		if q != 0 && p.xInDomain(s, i) {
			in = append(in, i)
		}
	}
	var b strings.Builder
	b.WriteString(" Cells of " + s.label + ": ")
	if len(in) == 0 {
		b.WriteString("none with a value.")
		return b.String()
	}
	count := strconv.Itoa(len(in)) + " cells"
	if len(in) == 1 {
		count = "1 cell"
	}
	size := formatValue(g.size)
	b.WriteString(count + " of " + size + " by " + size + " over x " + p.xNumber(g.edgeX(0)) + " to " + p.xNumber(g.edgeX(g.cols)) +
		" and y " + p.yValue(g.edgeY(0)) + " to " + p.yValue(g.edgeY(g.rows)))
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, i := range in {
		lo, hi = math.Min(lo, g.vals[i]), math.Max(hi, g.vals[i])
	}
	b.WriteString("; values " + g.number(lo) + " to " + g.number(hi) + " in " + strconv.Itoa(len(g.edges)+1) + " steps.")
	top := slices.Clone(in)
	slices.SortStableFunc(top, func(a, c int) int { return cmp.Compare(g.vals[c], g.vals[a]) })
	b.WriteString(" Highest: ")
	for k, i := range top[:min(len(top), maxCellsNamed)] {
		if k > 0 {
			b.WriteString("; ")
		}
		b.WriteString(g.number(g.vals[i]) + " at " + p.cellHeading(s, i))
	}
	b.WriteString(".")
	return b.String()
}
