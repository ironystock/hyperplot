package plot

import (
	"math"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/internal/textwidth"
)

// crisp places a 1px horizontal line on a half pixel so that it covers
// exactly one device pixel row at 1x.
func crisp(y float64) float64 { return math.Round(y) + 0.5 }

// baselineY returns the y of the baseline (in a horizontal chart the x): the zero line when the chart
// has bars, bins, areas, a waterfall, bullets or diverging bars and 0 is in the domain, and the plot
// bottom (the left edge) otherwise.
func (p *plan) baselineY() float64 {
	if p.zeroLine() {
		return crisp(p.y.Map(0))
	}
	if p.turn {
		return crisp(p.l)
	}
	return crisp(p.b)
}

// valueLine returns the ends of a line across the plot at v on the value
// axis: a horizontal line, and in a horizontal chart a vertical one.
func (p *plan) valueLine(v float64) []svg.Attr {
	if p.turn {
		return []svg.Attr{svg.N("x1", v), svg.N("x2", v), svg.N("y1", p.t), svg.N("y2", p.b)}
	}
	return []svg.Attr{svg.N("x1", p.l), svg.N("x2", p.r), svg.N("y1", v), svg.N("y2", v)}
}

// zeroKinds are the marks that grow from zero.
var zeroKinds = []seriesKind{kindBar, kindArea, kindWaterfall, kindBins, kindBullet, kindDiverging}

// zeroLine reports whether the baseline is the zero line (see baselineY).
func (p *plan) zeroLine() bool {
	if !p.has(zeroKinds...) {
		return false
	}
	d := p.y.Domain()
	lo, hi := math.Min(d[0], d[1]), math.Max(d[0], d[1])
	return lo <= 0 && hi >= 0
}

func (p *plan) writeGrid(w *svg.Writer) {
	w.Open("g", svg.A("class", "hp-grid"), svg.A("aria-hidden", "true"),
		svg.A("stroke", "currentColor"), svg.A("stroke-opacity", "0.12"))
	if !p.c.Y.NoGrid {
		base := p.baselineY()
		for _, t := range p.yTicks {
			v := crisp(t.v)
			if v == base {
				continue // the baseline is drawn on top, one step darker
			}
			w.Void("line", p.valueLine(v)...)
		}
	}
	w.Close("g")
	// The annotations come right after the grid (spec/spec.md §3.3),
	// under everything else.
	p.writeAnnot(w)
}

// fontSize returns the font-size attribute of text whose role draws it at
// size px inside an element that gives it inherited px, or nothing when
// the two are equal: with TypeSizes unset, no text carries one.
func fontSize(size, inherited float64) []svg.Attr {
	if size == inherited {
		return nil
	}
	return []svg.Attr{svg.N("font-size", size)}
}

// mutedText returns the attributes of secondary-ink text.
func mutedText(class string, x, y float64, extra ...svg.Attr) []svg.Attr {
	a := []svg.Attr{svg.A("class", class), svg.N("x", x), svg.N("y", y)}
	a = append(a, extra...)
	return append(a, svg.A("fill", "currentColor"), svg.A("fill-opacity", "0.7"))
}

// writeXAxis writes g.hp-axis-x: the baseline, and the labels below the
// plot, which in a horizontal chart are the value axis's.
func (p *plan) writeXAxis(w *svg.Writer) {
	w.Open("g", svg.A("class", "hp-axis hp-axis-x"), svg.A("aria-hidden", "true"))
	if !p.c.X.NoLine && p.el == nil { // cells need no line under them
		w.Void("line", append(append([]svg.Attr{svg.A("class", "hp-baseline")}, p.valueLine(p.baselineY())...),
			svg.A("stroke", "currentColor"), svg.A("stroke-opacity", "0.3"))...)
	}
	// The group holds two roles, so each text carries its own size.
	size := fontSize(p.fTick, p.f)
	// X.WrapLabels: a staggered label sits one line lower, on the
	// reserved second row, and a wrapped label's two lines are tspans of
	// one text, so a morph matches ticks by position as before (spec
	// §4.4) whether or not a label wraps.
	lineH := p.fTick + 2
	ticks := p.xTicks
	if p.turn {
		ticks = p.yTicks
		if p.c.Y.Hide {
			ticks = nil
		}
	}
	for _, t := range ticks {
		y := p.xTickY + float64(t.row)*lineH
		attrs := mutedText("hp-tick", t.v, y, append([]svg.Attr{svg.A("text-anchor", t.anchor)}, size...)...)
		if t.line2 == "" {
			w.Elem("text", t.text, attrs...)
			continue
		}
		w.Open("text", attrs...)
		w.Elem("tspan", t.text, svg.N("x", t.v), svg.N("y", y))
		w.Elem("tspan", t.line2, svg.N("x", t.v), svg.N("y", y+lineH))
		w.Close("text")
	}
	if p.xLabel != "" {
		extra := append([]svg.Attr{svg.A("text-anchor", "end")}, fontSize(p.fAxis, p.f)...)
		w.Elem("text", p.xLabel, mutedText("hp-axis-label hp-xlabel", p.r, p.xLabelY, extra...)...)
	}
	w.Close("g")
}

func (p *plan) writeYAxis(w *svg.Writer) {
	if p.turn {
		p.writeRowAxis(w)
		return
	}
	w.Open("g", append([]svg.Attr{svg.A("class", "hp-axis hp-axis-y"), svg.A("aria-hidden", "true")}, fontSize(p.fTick, p.f)...)...)
	if !p.c.Y.Hide {
		for _, t := range p.yTicks {
			w.Elem("text", t.text, mutedText("hp-tick", p.l-tickGap, t.v, svg.A("dy", "0.32em"), svg.A("text-anchor", "end"))...)
		}
	}
	w.Close("g")
}

func (p *plan) writeYLabel(w *svg.Writer) {
	if p.yLabel == "" {
		return
	}
	extra := append([]svg.Attr{svg.A("dy", "0.32em")}, fontSize(p.fAxis, p.f)...)
	w.Elem("text", p.yLabel, mutedText("hp-axis-label hp-ylabel", p.cl, p.yLabelY, extra...)...)
}

// visibleRules returns the rules inside the Y domain, with their y (in a
// horizontal chart their x, which stays inside the plot's right edge).
func (p *plan) visibleRules() ([]RuleY, []float64) {
	d := p.y.Domain()
	lo, hi := math.Min(d[0], d[1]), math.Max(d[0], d[1])
	var rules []RuleY
	var ys []float64
	for _, r := range p.rules {
		if valid(r.Y) && r.Y >= lo && r.Y <= hi {
			rules = append(rules, r)
			y := crisp(p.y.Map(r.Y))
			if p.turn && y > p.r {
				y--
			}
			ys = append(ys, y)
		}
	}
	return rules, ys
}

func (p *plan) writeRules(w *svg.Writer) {
	rules, ys := p.visibleRules()
	if len(rules) == 0 {
		return
	}
	w.Open("g", append([]svg.Attr{svg.A("class", "hp-rules"), svg.A("aria-hidden", "true")}, fontSize(p.fRule, p.f)...)...)
	for i, r := range rules {
		y := ys[i]
		w.Void("line", append(append([]svg.Attr{svg.A("class", "hp-rule")}, p.valueLine(y)...),
			svg.A("stroke", "currentColor"), svg.A("stroke-opacity", "0.5"))...)
		if p.turn {
			if t := p.ruleText[i]; t.text != "" {
				w.Elem("text", t.text, mutedText("hp-rule-label", t.x, t.y, svg.A("text-anchor", t.anchor))...)
			}
			continue
		}
		if r.Label == "" {
			continue
		}
		text, ly := p.ruleYLabel(r.Label, y)
		w.Elem("text", text, mutedText("hp-rule-label", p.r, ly, svg.A("text-anchor", "end"))...)
	}
	w.Close("g")
}

// ruleYLabel returns the drawn text and baseline of a label at the right
// end of a horizontal line at y (a RuleY, or a SpanY's top edge), anchored
// at p.r with text-anchor end: above the line, or hanging below it where
// there is no room above. Drawing and dot-label placement both use it, so
// the obstacle a label makes is where the label is drawn.
func (p *plan) ruleYLabel(label string, y float64) (text string, ly float64) {
	f := p.fRule
	text = textwidth.Truncate(label, f, math.Max(40, (p.r-p.l)/2))
	ly = y - 5 // above the line, at its right end
	if ly-f < p.ct {
		ly = y + f + 3 // no room above: hang below
	}
	return text, ly
}
