package plot

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
)

// dotSymbol is an outline a dot may be drawn as in place of a circle
// (Dot.Symbol, Dot.Symbols; spec/spec.md §3.3).
type dotSymbol struct {
	name string // the author's name for it, and its data-hp-symbol
	// pts holds the outline's corners, in drawing order, as offsets from
	// the dot's center for a dot of radius 1. The outline then has the
	// area of a circle of radius 1, π, and its centroid at the center. No
	// two symbols have as many corners, so that their paths' commands
	// differ and the stylesheet's transition of d (Chart.Animate) never
	// turns one symbol into another when a morph gives an element another
	// point: the diamond and the triangle-down list middles of edges too.
	pts [][2]float64
	// reach is the distance from the center to the farthest corner.
	reach float64
	// mid is the y offset of the middle of the outline's height from its
	// centroid, which a legend key is centered by.
	mid float64
	// ringOutside paints the stroke under the fill (paint-order), so that
	// the ring takes nothing from the symbol's own ink.
	ringOutside bool
}

// The offsets, worked out from the area: a square's half side is √π/2, a
// diamond's half diagonal √(π/2), an x's arm width √(π/5) (it is five
// squares of that side, turned by 45°, whose corners lie at multiples of
// √(π/10)), and a triangle's side √(4π/√3). They are written as decimals,
// not computed, so that every platform reads the same values.
const (
	symSquare   = 0.886227
	symDiamond  = 1.253314
	symX        = 0.560499
	symTriHalf  = 1.346774 // half the side
	symTriApex  = 1.55512  // centroid to apex, two thirds of the height
	symTriBase  = 0.77756  // centroid to base, one third
	symTriShift = (symTriApex - symTriBase) / 2
)

// dotSymbols lists the symbols by name. A circle is not one of them: it
// stays a circle.hp-dot.
var dotSymbols = []*dotSymbol{
	{
		name: "square", reach: symDiamond,
		pts: [][2]float64{{-symSquare, -symSquare}, {symSquare, -symSquare}, {symSquare, symSquare}, {-symSquare, symSquare}},
	},
	{
		// Its arms are thin, so a ring centered on its edge, as the other
		// dots have, would leave little of a small x: it goes outside.
		name: "x", reach: symDiamond, ringOutside: true,
		pts: [][2]float64{
			{-symX, -2 * symX},
			{0, -symX},
			{symX, -2 * symX},
			{2 * symX, -symX},
			{symX, 0},
			{2 * symX, symX},
			{symX, 2 * symX},
			{0, symX},
			{-symX, 2 * symX},
			{-2 * symX, symX},
			{-symX, 0},
			{-2 * symX, -symX},
		},
	},
	{
		name: "triangle", reach: symTriApex, mid: -symTriShift,
		pts: [][2]float64{{0, -symTriApex}, {symTriHalf, symTriBase}, {-symTriHalf, symTriBase}},
	},
	{
		name: "triangle-down", reach: symTriApex, mid: symTriShift,
		pts: [][2]float64{
			{0, symTriApex},
			{-symTriHalf / 2, symTriBase / 2},
			{-symTriHalf, -symTriBase},
			{0, -symTriBase},
			{symTriHalf, -symTriBase},
			{symTriHalf / 2, symTriBase / 2},
		},
	},
	{
		name: "diamond", reach: symDiamond,
		pts: [][2]float64{{0, -symDiamond}, {symDiamond, 0}, {0, symDiamond}, {-symDiamond, 0}, {-symDiamond / 2, -symDiamond / 2}},
	},
}

// findSymbol returns the symbol named name, nil for a circle ("circle"),
// and whether the name is known.
func findSymbol(name string) (*dotSymbol, bool) {
	for _, y := range dotSymbols {
		if y.name == name {
			return y, true
		}
	}
	return nil, name == "circle"
}

// symbolNames lists the names Dot.Symbol takes, for errors.
func symbolNames() string {
	names := []string{"circle"}
	for _, y := range dotSymbols {
		names = append(names, y.name)
	}
	return strings.Join(names, ", ")
}

// outline appends y's closed outline to p, for a dot of radius r centered
// at (cx, cy). Each product is rounded explicitly, so that no platform
// fuses it into the addition (ADR 0008).
func (y *dotSymbol) outline(p *svg.Path, cx, cy, r float64) {
	for i, o := range y.pts {
		px, py := cx+float64(r*o[0]), cy+float64(r*o[1])
		if i == 0 {
			p.M(px, py)
		} else {
			p.L(px, py)
		}
	}
	p.Z()
}

// path returns the d of a dot of radius r drawn as y at (cx, cy):
// M{cx},{cy}H{cx}V{cy}, which draws nothing and by which a client finds
// the dot's center (spec/spec.md §3.3), then the outline.
func (y *dotSymbol) path(cx, cy, r float64) string {
	var p svg.Path
	p.M(cx, cy).H(cx).V(cy)
	y.outline(&p, cx, cy, r)
	return p.String()
}

// keyPath returns the d of a legend key drawn as y, with the area of a key
// of radius r and the middle of its box at (cx, cy).
func (y *dotSymbol) keyPath(cx, cy, r float64) string {
	var p svg.Path
	y.outline(&p, cx, cy-float64(r*y.mid), r)
	return p.String()
}

// polygon returns the arguments of a CSS polygon() that cuts out y with
// the area of a circle of radius r and the middle of its box at (cx, cy).
func (y *dotSymbol) polygon(cx, cy, r float64) string {
	var b strings.Builder
	for i, o := range y.pts {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(svg.Num(cx+float64(r*o[0])) + "px " + svg.Num(cy+float64(r*(o[1]-y.mid))) + "px")
	}
	return b.String()
}

// checkSymbols resolves Dot.Symbol and Dot.Symbols into sym and syms. An
// unknown name is an error, also for a point that is not drawn, and so are
// symbols on bubbles, which stay circles: their radius shows their size.
func (s *series) checkSymbols(desc func() string) error {
	if s.symName == "" && s.symNames == nil {
		return nil
	}
	if s.size != nil {
		return fmt.Errorf("hyperplot: %s: Symbol and Symbols cannot be combined with Size (a bubble is a circle)", desc())
	}
	if s.symNames != nil && len(s.symNames) != len(s.y) {
		return fmt.Errorf("hyperplot: %s: Symbols has %d values but Y has %d", desc(), len(s.symNames), len(s.y))
	}
	resolve := func(name, field string) (*dotSymbol, error) {
		y, ok := findSymbol(name)
		if !ok {
			return nil, fmt.Errorf("hyperplot: %s: %s %q is not a symbol (%s)", desc(), field, name, symbolNames())
		}
		return y, nil
	}
	var err error
	if s.symName != "" {
		if s.sym, err = resolve(s.symName, "Symbol"); err != nil {
			return err
		}
	}
	if s.symNames == nil {
		return nil
	}
	s.syms = make([]*dotSymbol, len(s.symNames))
	for i, name := range s.symNames {
		if s.syms[i] = s.sym; name != "" {
			if s.syms[i], err = resolve(name, "Symbols["+strconv.Itoa(i)+"]"); err != nil {
				return err
			}
		}
	}
	return nil
}

// symbol returns the symbol point i of a Dot is drawn as: its own
// (Dot.Symbols), else the series' (Dot.Symbol), or nil for a circle.
func (s *series) symbol(i int) *dotSymbol {
	if i < len(s.syms) {
		return s.syms[i]
	}
	return s.sym
}

// dotReach returns how far the widest of the mark's plain dots reaches
// from its center: dotRad, or more when it or any of its points, drawn or
// not, names a symbol.
func (s *series) dotReach() float64 {
	reach := 1.0
	if s.sym != nil {
		reach = s.sym.reach
	}
	for _, y := range s.syms {
		if y != nil {
			reach = math.Max(reach, y.reach)
		}
	}
	return float64(s.dotRad * reach)
}
