package plot

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/internal/textwidth"
)

const (
	// leaderRoom is how much farther from their points the end labels of a
	// side stand when one of them has moved, for the line back to its point.
	leaderRoom = 14
	// leaderFrom is how far a label moves before it gets that line.
	leaderFrom = 2
)

// endLabel is a label at an end of a Line with EndLabels: the series' name
// and its value there.
type endLabel struct {
	s     *series
	i     int  // the point it stands beside
	left  bool // of its point
	text  string
	y     float64 // the label's middle
	gap   float64 // from the point's center to the label
	moved bool    // away from its point's y, with a line back to it
}

// endLabeled reports whether a line of the chart has EndLabels.
func (p *plan) endLabeled() bool {
	return slices.ContainsFunc(p.series, func(s *series) bool { return s.endLabels })
}

// slope reports whether the chart is a slope chart: lines over two
// categories, all with EndLabels.
func (p *plan) slope() bool {
	return len(p.series) > 0 && len(p.cats) == 2 &&
		!slices.ContainsFunc(p.series, func(s *series) bool { return s.kind != kindLine || !s.endLabels })
}

// endsOf returns the points of a line over categories that are the leftmost
// and the rightmost on the axis, -1 without a valid one.
func (p *plan) endsOf(s *series) (first, last int) {
	first, last = -1, -1
	cats, _ := s.x.(Categories)
	for i, c := range cats {
		if math.IsNaN(s.hi[i]) {
			continue
		}
		if first < 0 || p.catIdx[c] < p.catIdx[cats[first]] {
			first = i
		}
		if last < 0 || p.catIdx[c] >= p.catIdx[cats[last]] {
			last = i
		}
	}
	return first, last
}

// planEndLabels places the labels of every Line with EndLabels, for the
// plot's current box and Y scale, and returns the range left for the
// categories: the plot, less the room the labels need outside the first and
// last points. The labels stay inside the plot, so the tick labels beside
// it keep their place.
func (p *plan) planEndLabels() (l, r float64) {
	p.ends = nil
	if !p.endLabeled() {
		return p.l, p.r
	}
	f, width := p.fDirect, p.r-p.l
	var need [2]float64 // left, right
	for side := range need {
		left := side == 0
		var ls []endLabel
		gap := 0.0
		for _, s := range p.series {
			if !s.endLabels {
				continue
			}
			i, j := p.endsOf(s)
			if i < 0 {
				continue
			}
			if i == j {
				// One valid point has one label, on the side where it stands.
				if left != (len(p.cats) > 1 && p.catIdx[s.x.(Categories)[i]] == 0) {
					continue
				}
			} else if !left {
				i = j
			}
			y := p.y.Map(s.hi[i])
			if y < p.t-1 || y > p.b+1 {
				continue // outside a fixed domain: the point is not drawn either
			}
			gap = math.Max(gap, s.directGap())
			ls = append(ls, endLabel{s: s, i: i, left: left, y: y})
		}
		if spreadLabels(ls, p.t, p.b, f+2) {
			gap += leaderRoom
		}
		widest := 0.0
		for k := range ls {
			e := &ls[k]
			e.gap = gap
			e.text = endText(e.s.label, p.yValue(e.s.hi[e.i]), left, f, math.Max(width/3-gap, 0))
			widest = math.Max(widest, textwidth.Width(e.text, f))
		}
		if len(ls) > 0 {
			need[side] = math.Min(widest+gap, width/3)
		}
		p.ends = append(p.ends, ls...)
	}
	// The middle of the first band is half a step from the start of the
	// range (see scale.NewBand), room that the labels use before the range
	// gives way. With h the half step and n bands, 2nh is what is left of
	// the plot after each side gave up need − h, or nothing.
	n := float64(max(len(p.cats), 1))
	give := func(sum, sides float64) float64 { return (width - sum) / (2*n - sides) }
	h := give(0, 0)
	big, small := math.Max(need[0], need[1]), math.Min(need[0], need[1])
	if big > h {
		h = give(big, 1)
		if small > h && n > 1 {
			h = give(big+small, 2)
		}
	}
	return p.l + math.Max(need[0]-h, 0), p.r - math.Max(need[1]-h, 0)
}

// endText returns a label: the value next to the point, and the name, cut
// first, on its far side. A cut name keeps three letters or is left out.
func endText(name, value string, left bool, f, maxW float64) string {
	if s := textwidth.Truncate(name, f, math.Max(maxW-textwidth.Width(" "+value, f), 0)); s != name && utf8.RuneCountInString(s) < 4 {
		name = ""
	} else {
		name = s
	}
	switch {
	case name == "" || textwidth.Width(name+" "+value, f) > maxW:
		return textwidth.Truncate(value, f, maxW)
	case left:
		return name + " " + value
	}
	return value + " " + name
}

// spreadLabels moves the labels of one side apart, so that their middles
// are at least gap from one another and between top and bottom: once down
// and once up, in the order of their points, and of the marks where two
// points are level. Where there is no room for that they share what there
// is. It marks those that moved and reports whether any did.
func spreadLabels(ls []endLabel, top, bottom, gap float64) bool {
	if len(ls) == 0 {
		return false
	}
	order := make([]*endLabel, len(ls))
	for i := range ls {
		order[i] = &ls[i]
	}
	slices.SortStableFunc(order, func(a, b *endLabel) int {
		switch {
		case a.y < b.y:
			return -1
		case a.y > b.y:
			return 1
		}
		return 0
	})
	n := len(order)
	from := make([]float64, n)
	if n > 1 {
		gap = math.Min(gap, (bottom-top)/float64(n-1))
	}
	at := top
	for i, e := range order {
		from[i] = e.y
		e.y = math.Max(e.y, at)
		at = e.y + gap
	}
	at = bottom
	moved := false
	for i := n - 1; i >= 0; i-- {
		e := order[i]
		e.y = math.Min(e.y, at)
		at = e.y - gap
		e.moved = math.Abs(e.y-from[i]) > leaderFrom
		moved = moved || e.moved
	}
	return moved
}

// at returns where the label starts, or for one on the left ends.
func (e *endLabel) at() float64 {
	if e.left {
		return e.s.px[e.i] - e.gap
	}
	return e.s.px[e.i] + e.gap
}

// endLabelBox returns the box of e, which dot labels keep clear of.
func (p *plan) endLabelBox(e *endLabel) box {
	x, w := e.at(), textwidth.Width(e.text, p.fDirect)
	if e.left {
		x -= w
	}
	return box{x, e.y - p.fDirect/2, x + w, e.y + p.fDirect/2}
}

// writeEndLabels draws the end labels, and after them the lines of those
// that moved, so that a morph, which matches both by position, keeps each
// label its own.
func (p *plan) writeEndLabels(w *svg.Writer) {
	size := fontSize(p.fDirect, p.f)
	for i := range p.ends {
		e := &p.ends[i]
		anchor := "start"
		if e.left {
			anchor = "end"
		}
		extra := append([]svg.Attr{svg.A("dy", "0.32em"), svg.A("text-anchor", anchor)}, size...)
		w.Elem("text", e.text, mutedText("hp-label hp-end-label", e.at(), e.y, extra...)...)
	}
	for i := range p.ends {
		e := &p.ends[i]
		if !e.moved {
			continue
		}
		dir := 1.0
		if e.left {
			dir = -1
		}
		// From just outside the point to just short of the label.
		x := e.s.px[e.i] + float64(dir*(e.s.directGap()-2))
		w.Void("path", svg.A("class", "hp-leader"), svg.A("d", new(svg.Path).M(x, e.s.pyHi[e.i]).L(e.at()-float64(dir*3), e.y).String()),
			svg.A("fill", "none"), svg.A("stroke", "currentColor"), svg.A("stroke-opacity", "0.4"))
	}
}

// describeSlope returns the description of a slope chart after its chart
// type: its series, how many of them rose and fell, and how many lack an
// end.
func (p *plan) describeSlope() string {
	var b strings.Builder
	b.WriteString(" of ")
	if n := len(p.series); n == 1 {
		b.WriteString(p.series[0].label)
	} else {
		b.WriteString(strconv.Itoa(n) + " series")
	}
	b.WriteString(" from " + p.cats[0] + " to " + p.cats[1])
	var counts [3]int
	gaps := 0
	for _, s := range p.series {
		if i, j := p.endsOf(s); i == j {
			gaps++
		} else {
			counts[compared(s.hi[i], s.hi[j])]++
		}
	}
	if list := countList([3]string{"%d rose", "%d fell", "%d stayed the same"}, counts); list != "" {
		b.WriteString(": " + list)
	}
	b.WriteString(".")
	if !p.hasData() {
		b.WriteString(" No data.")
	} else {
		if gaps > 0 {
			verb := " lack"
			if gaps == 1 {
				verb = " lacks"
			}
			b.WriteString(" " + strconv.Itoa(gaps) + verb + " a value.")
		}
		b.WriteString(" " + p.describeY())
	}
	b.WriteString(p.describeDropped())
	return b.String()
}
