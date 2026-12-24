package plot

import (
	"strconv"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/internal/textwidth"
)

// keyShape is the shape of a legend key.
type keyShape int

const (
	keySwatch keyShape = iota // a rounded square, for filled marks
	keyLine                   // a short stroke
	keyDot                    // a dot
	keyHollow                 // a square outline, for hollow marks (a waterfall's increases)
	keySymbol                 // the entry's symbol, for dots drawn as one (Dot.Symbol)
	keyTarget                 // a short thick upright line, for targets
	keyRange                  // a swatch of a range's shade, outlined
	keyNoData                 // a slashed square outline, for a cell without data
	keyIcon                   // the entry's icon, for Units
	keyNone                   // no key: a title of the entries after it
)

// width is the width of the key.
func (k keyShape) width() float64 {
	switch k {
	case keyLine:
		return 16
	case keyDot:
		return 8
	case keyTarget:
		return targetThick
	case keyNone:
		return -keyGap // the label starts where a key would
	}
	return 10
}

// legendEntry is what the legend shows for one item: the key's color,
// either a series slot or (when class is set) a class such as a ramp
// step's, its label in full and its key shape. Legends of things other
// than series reuse the layout and the markup through it.
type legendEntry struct {
	slot    int    // color slot 1–8, used when class is ""
	class   string // the key's color class, in place of the slot's
	opacity string // the key's fill-opacity, "" for none (a ramp step's fallback)
	extra   string // the series' author classes (Class), after the others
	label   string
	key     keyShape
	sym     *dotSymbol // the symbol of a keySymbol
	icon    Icon       // the icon of a keyIcon
}

// keyClass returns the class attribute of the entry's key.
func (e legendEntry) keyClass() string {
	cls := "hp-key hp-s" + strconv.Itoa(e.slot)
	if e.class != "" {
		cls = "hp-key " + e.class
	}
	if e.extra != "" {
		cls += " " + e.extra
	}
	return cls
}

// legendItem is one positioned legend entry.
type legendItem struct {
	legendEntry
	text string // the label, possibly truncated
	x, y float64
}

// keyShape returns the legend key of a series of kind k.
func (k seriesKind) keyShape() keyShape {
	switch k {
	case kindLine:
		return keyLine
	case kindDot, kindDumbbell:
		return keyDot
	}
	return keySwatch
}

// seriesLegend returns one legend entry per series, in series order, or
// for a waterfall chart or bullets the keys of its encoding. A Candle's entry is the
// keys of its encoding too, beside the entries of the lines that join it,
// and a Cells' entry its ramp keys, one per step, beside the dots'.
func (p *plan) seriesLegend() []legendEntry {
	if p.el != nil {
		return p.el.legend()
	}
	for _, s := range p.series {
		if s.kind == kindWaterfall {
			return s.waterfallLegend()
		}
		if s.kind == kindBullet {
			return s.bulletLegend()
		}
	}
	es := make([]legendEntry, 0, len(p.series)+1)
	for _, s := range p.series {
		switch s.kind {
		case kindCandle:
			es = append(es, s.candleLegend()...)
			continue
		case kindCells:
			es = append(es, s.cellLegend()...)
			continue
		}
		e := legendEntry{slot: s.slot, extra: s.css, label: s.label, key: s.kind.keyShape()}
		if s.sym != nil {
			e.key, e.sym = keySymbol, s.sym
		}
		if s.neutral {
			e.class = "hp-s" + strconv.Itoa(s.slot) + " hp-neutral"
		}
		es = append(es, e)
	}
	return es
}

// layoutLegend positions the entries in rows that wrap to the content
// width, starting at top, with labels truncated to maxName px, and
// returns the number of rows.
func (p *plan) layoutLegend(entries []legendEntry, top, maxName float64) int {
	f := p.fLegend
	x, row := p.cl, 0
	p.legend = make([]legendItem, 0, len(entries))
	for _, e := range entries {
		text := textwidth.Truncate(e.label, f, maxName)
		w := e.key.width() + keyGap + textwidth.Width(text, f)
		if x > p.cl && x+w > p.cr {
			row++
			x = p.cl
		}
		p.legend = append(p.legend, legendItem{legendEntry: e, text: text, x: x, y: top + float64(row)*(f+6) + (f+6)/2})
		x += w + itemGap
	}
	return row + 1
}

func (p *plan) writeLegend(w *svg.Writer) {
	if !p.showLegend {
		return
	}
	w.Open("g", append([]svg.Attr{svg.A("class", "hp-legend"), svg.A("aria-hidden", "true")}, fontSize(p.fLegend, p.f)...)...)
	for i := range p.legend {
		it := &p.legend[i]
		cls := it.keyClass()
		w.Open("g", svg.A("class", "hp-legend-item"))
		if it.text != it.label {
			w.Elem("title", it.label)
		}
		kw := it.key.width()
		switch it.key {
		case keyLine:
			w.Void("line", svg.A("class", cls), svg.N("x1", it.x+1), svg.N("y1", it.y), svg.N("x2", it.x+kw-1), svg.N("y2", it.y),
				svg.A("stroke", "currentColor"), svg.A("stroke-width", "2"), svg.A("stroke-linecap", "round"))
		case keyDot:
			w.Void("circle", svg.A("class", cls), svg.N("cx", it.x+4), svg.N("cy", it.y), svg.A("r", "4"), svg.A("fill", "currentColor"))
		case keySymbol:
			// The area of the r 4 dot; a triangle is 0.4 px wider than kw on
			// each side.
			w.Void("path", svg.A("class", cls), svg.A("d", it.sym.keyPath(it.x+kw/2, it.y, dotRadius)),
				svg.A("fill", "currentColor"), svg.A("data-hp-symbol", it.sym.name))
		case keyIcon:
			var d svg.Path
			it.icon.outline(&d, it.x, it.y-5, 10)
			w.Void("path", svg.A("class", cls), svg.A("d", d.String()), svg.A("fill", "currentColor"))
		case keyTarget:
			w.Void("rect", svg.A("class", cls), svg.N("x", it.x), svg.N("y", it.y-6),
				svg.N("width", targetThick), svg.A("height", "12"), svg.A("fill", "currentColor"))
		case keyRange:
			// Outlined, since the shade alone may be about as light as the
			// surface.
			w.Void("rect", svg.A("class", cls), svg.N("x", it.x+0.5), svg.N("y", it.y-4.5), svg.A("width", "9"), svg.A("height", "9"),
				svg.A("fill", "currentColor"), svg.A("fill-opacity", it.opacity), svg.A("stroke", "currentColor"), svg.A("stroke-opacity", "0.7"))
		case keyNone:
		case keyNoData:
			w.Void("path", svg.A("class", cls), svg.A("d", new(svg.Path).M(it.x+0.5, it.y-4.5).H(it.x+9.5).V(it.y+4.5).H(it.x+0.5).Z().
				M(it.x+0.5, it.y+4.5).L(it.x+9.5, it.y-4.5).String()), svg.A("fill", "none"), svg.A("stroke", "currentColor"))
		case keyHollow:
			// Inset by half the stroke, so that its outer size is the swatch's.
			w.Void("rect", svg.A("class", cls), svg.N("x", it.x+upStroke/2), svg.N("y", it.y-5+upStroke/2),
				svg.N("width", 10-upStroke), svg.N("height", 10-upStroke), svg.A("rx", "1.5"),
				svg.A("fill", "none"), svg.A("stroke", "currentColor"), svg.A("stroke-width", "1.5"))
		default:
			attrs := []svg.Attr{
				svg.A("class", cls), svg.N("x", it.x), svg.N("y", it.y-5), svg.A("width", "10"), svg.A("height", "10"),
				svg.A("rx", "2"), svg.A("fill", "currentColor"),
			}
			if it.opacity != "" {
				attrs = append(attrs, svg.A("fill-opacity", it.opacity))
			}
			w.Void("rect", attrs...)
		}
		w.Elem("text", it.text, svg.A("class", "hp-legend-label"), svg.N("x", it.x+kw+keyGap), svg.N("y", it.y), svg.A("dy", "0.32em"),
			svg.A("fill", "currentColor"), svg.A("fill-opacity", "0.7"))
		w.Close("g")
	}
	w.Close("g")
}
