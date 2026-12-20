package plot

import (
	"math"
	"strconv"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/internal/textwidth"
)

// upStroke is the stroke width of a hollow (increase) bar. Hollow bars
// are inset by half of it, so that hollow and filled bars have one outer
// size.
const upStroke = 1.5

// stepClass returns the class of a waterfall step's bar: direction
// without hue (docs/design/new-marks.md §4.11). A total is neutral, a
// decrease filled and an increase (or no change) hollow.
func (s *series) stepClass(i int) string {
	switch {
	case i < len(s.totals) && s.totals[i]:
		return "hp-total"
	case s.y[i] < 0:
		return "hp-down"
	}
	return "hp-up"
}

// rectPath returns a rectangle from y0 to y1 between x0 and x1, always
// with the same commands, so that CSS can interpolate "d" between updates
// even when a step changes direction.
func rectPath(x0, x1, y0, y1 float64) string {
	var p svg.Path
	p.M(x0, y1).V(y0).H(x1).V(y1).Z()
	return p.String()
}

// writeWaterfall draws a Waterfall: the links between drawn steps at the
// running total, then one bar per drawn step.
func (p *plan) writeWaterfall(w *svg.Writer, s *series) {
	offset, thick := p.barGeometry(0, 1)
	cats, _ := s.x.(Categories) // always Categories: Waterfall.X is
	left := func(i int) float64 { return p.x.band.MapIndex(p.catIdx[cats[i]]) + offset }
	prev := -1
	for i := range cats {
		if math.IsNaN(s.pyHi[i]) {
			continue
		}
		if prev >= 0 {
			// The link leaves the previous drawn step at its running total,
			// across any skipped steps, which carry that total over.
			y := s.pyHi[prev]
			var path svg.Path
			path.M(left(prev)+thick, y).H(left(i))
			w.Void("path", svg.A("id", p.id+"-l-"+p.catKey[p.catIdx[cats[prev]]]), svg.A("class", "hp-link"),
				svg.A("d", path.String()), svg.A("fill", "none"), svg.A("stroke", "currentColor"), svg.A("stroke-width", "1"))
		}
		prev = i
	}
	for i, cat := range cats {
		if math.IsNaN(s.pyHi[i]) {
			continue
		}
		x0, x1 := left(i), left(i)+thick
		y0, y1 := math.Min(s.pyLo[i], s.pyHi[i]), math.Max(s.pyLo[i], s.pyHi[i])
		cls := s.stepClass(i)
		attrs := []svg.Attr{svg.A("id", p.id+"-b-"+s.key+"-"+p.catKey[p.catIdx[cat]]), svg.A("class", "hp-bar "+cls)}
		if cls == "hp-up" {
			dx, dy := math.Min(upStroke/2, (x1-x0)/2), math.Min(upStroke/2, (y1-y0)/2)
			attrs = append(attrs, svg.A("d", rectPath(x0+dx, x1-dx, y0+dy, y1-dy)),
				svg.A("fill", "none"), svg.A("stroke", "currentColor"), svg.A("stroke-width", "1.5"))
		} else {
			attrs = append(attrs, svg.A("d", rectPath(x0, x1, y0, y1)), svg.A("fill", "currentColor"))
		}
		if k := s.pointKey(i); k != "" {
			attrs = append(attrs, svg.A("data-hp-key", k))
		}
		w.Open("path", attrs...)
		w.Elem("title", p.pointTitle(s, i))
		w.Close("path")
	}
}

// valueLabel is a waterfall value label at a bar's outer end.
type valueLabel struct {
	text string
	x, y float64
}

// waterfallLabels returns the value labels of a waterfall: the signed
// change of each step, or the running total of a total step, at the
// bar's outer end (above an increase or a positive total, below a
// decrease or a negative one). They are all or nothing: none when any
// one is wider than its band step less 4 px or would leave the plot.
func (p *plan) waterfallLabels(s *series) []valueLabel {
	cats, _ := s.x.(Categories)
	step, f := p.x.band.Step(), p.fDot
	var out []valueLabel
	for i, cat := range cats {
		if math.IsNaN(s.pyHi[i]) {
			continue
		}
		var text string
		var up bool
		if i < len(s.totals) && s.totals[i] {
			text = p.yNumber(s.total[i])
			up = s.total[i] >= 0
		} else {
			text = p.signedNumber(s.y[i])
			up = s.y[i] >= 0
		}
		if textwidth.Width(text, f) > step-4 {
			return nil
		}
		top, bot := math.Min(s.pyLo[i], s.pyHi[i]), math.Max(s.pyLo[i], s.pyHi[i])
		off := 4 + f/2 // from the bar's end to the label's middle
		y := top - off
		if !up {
			y = bot + off
		}
		if y-f/2 < p.t || y+f/2 > p.b {
			return nil
		}
		out = append(out, valueLabel{text, p.bandCenter(p.catIdx[cat]), y})
	}
	return out
}

// writeWaterfallLabels draws the value labels of every waterfall.
func (p *plan) writeWaterfallLabels(w *svg.Writer) {
	for _, s := range p.series {
		if s.kind != kindWaterfall {
			continue
		}
		extra := append([]svg.Attr{svg.A("dy", "0.32em"), svg.A("text-anchor", "middle")}, fontSize(p.fDot, p.f)...)
		for _, l := range p.waterfallLabels(s) {
			w.Elem("text", l.text, mutedText("hp-label", l.x, l.y, extra...)...)
		}
	}
}

// waterfallLegend returns the legend of a waterfall chart: its encoding,
// not its series, which the title names. The Total key is neutral, so it
// carries neither the slot nor the series' author classes.
func (s *series) waterfallLegend() []legendEntry {
	slot := "hp-s" + strconv.Itoa(s.slot)
	return []legendEntry{
		{class: slot + " hp-up", extra: s.css, label: "Increase", key: keyHollow},
		{class: slot + " hp-down", extra: s.css, label: "Decrease", key: keySwatch},
		{class: "hp-total", label: "Total", key: keySwatch},
	}
}

// describeWaterfall returns the description of a waterfall chart, after
// its chart type: the series, its steps, and, with data, the range of its
// running total and of its changes.
func (p *plan) describeWaterfall(s *series) string {
	var b strings.Builder
	b.WriteString(" of " + s.label)
	switch n := len(p.cats); n {
	case 0:
	case 1:
		b.WriteString(" over 1 step, " + p.cats[0])
	default:
		b.WriteString(" over " + strconv.Itoa(n) + " steps, from " + p.cats[0] + " to " + p.cats[n-1])
	}
	b.WriteString(".")
	if !p.hasData() {
		b.WriteString(" No data.")
		return b.String()
	}
	tLo, tHi := math.Inf(1), math.Inf(-1)
	cLo, cHi := math.Inf(1), math.Inf(-1)
	for i, t := range s.total {
		if math.IsNaN(t) {
			continue
		}
		tLo, tHi = math.Min(tLo, t), math.Max(tHi, t)
		if i >= len(s.totals) || !s.totals[i] {
			cLo, cHi = math.Min(cLo, s.y[i]), math.Max(cHi, s.y[i])
		}
	}
	unit := p.c.Y.Unit
	b.WriteString(" Running total ")
	if tLo == tHi {
		b.WriteString(p.yNumber(tLo) + unit)
	} else {
		b.WriteString("from " + p.yNumber(tLo) + " to " + p.yNumber(tHi) + unit)
	}
	switch {
	case cLo > cHi: // only totals
	case cLo == cHi:
		b.WriteString("; change " + p.signedNumber(cLo) + unit)
	default:
		b.WriteString("; changes from " + p.signedNumber(cLo) + " to " + p.signedNumber(cHi) + unit)
	}
	b.WriteString(". " + p.describeY())
	return b.String()
}
