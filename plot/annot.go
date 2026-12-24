package plot

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/ironystock/hyperplot/internal/svg"
	"github.com/ironystock/hyperplot/internal/textwidth"
)

// This file draws the x annotations (RuleX, SpanX), y spans (SpanY) and
// shapes (Shape, whose figures are in shape.go): g.hp-annot, their labels
// and their sentences in the description (docs/design/new-marks.md §5.8).
// RuleY keeps its own id-less g.hp-rules (axes.go).

// annotKind is the kind of an annotation mark.
type annotKind int

const (
	annRuleX annotKind = iota
	annSpanX
	annSpanY
	annShape // has no id, so no wire name
)

// wire returns the kind's name in an annotation's id key.
func (k annotKind) wire() string {
	switch k {
	case annRuleX:
		return "rulex"
	case annSpanX:
		return "spanx"
	}
	return "spany"
}

// annot is a RuleX, SpanX, SpanY or Shape as the renderer sees it. Slices alias
// the caller's data, except where checkAnnot normalised them into copies,
// and are never written to.
type annot struct {
	mark int // index in Chart.Marks
	kind annotKind
	// x is RuleX's X; from and to are SpanX's From and To.
	x, from, to Values
	// yFrom and yTo are SpanY's From and To, and label its Label (or a
	// Shape's).
	yFrom, yTo float64
	label      string
	labels     []string // RuleX's and SpanX's Labels, or nil
	css        string   // Class, normalised by checkAnnot
	height     float64  // SpanX's Height, 0 for the full plot height
	figs       []Figure // a Shape's Figures
	fill       bool     // a Shape's Fill
	over       bool     // a Shape's Over: drawn in g.hp-overlay
}

// annotGap is the space between a rule (or a span's left edge) and its
// label.
const annotGap = 4

// annotItem is one drawn annotation element: a rule's line or a span's
// path, with its label, or a shape's path.
type annotItem struct {
	a  *annot
	id string // {id}-a-{key}; "" for a shape
	// x is a rule's x, on a half pixel, and x, x1 a SpanX's left and right
	// edges; in a horizontal chart they are y positions, and x, x1 a SpanY's
	// left and right edges.
	x, x1 float64
	top   float64 // a SpanY's top edge
	d     string  // a span's or a shape's path data
	in    bool    // inside the domain: labeled and described
	label string  // the full label, "" for none
	// v0 and v1 are the value (a rule) or the ends (a span) as the
	// description writes them.
	v0, v1 string
	// The label as drawn, when drawn: its text, position and anchor.
	text   string
	lx, ly float64
	anchor string
}

// annotDesc returns the mark's description for errors, "mark 3 (RuleX)".
func (a *annot) desc() string {
	kind := "RuleX"
	switch a.kind {
	case annSpanX:
		kind = "SpanX"
	case annSpanY:
		kind = "SpanY"
	case annShape:
		kind = "Shape"
	}
	return markDesc(a.mark, kind, "")
}

// valuesLen returns v.Len(), or 0 for nil.
func valuesLen(v Values) int {
	if v == nil {
		return 0
	}
	return v.Len()
}

// validTexts returns ss with every string made valid UTF-8 (see
// validText), or ss itself when all are valid. It never modifies ss.
func validTexts(ss []string) []string {
	var out []string
	for i, s := range ss {
		v := validText(s)
		if out == nil && v == s {
			continue
		}
		if out == nil {
			out = make([]string, len(ss))
			copy(out, ss[:i])
		}
		out[i] = v
	}
	if out == nil {
		return ss
	}
	return out
}

// checkAnnot validates an annotation mark on its own (its x kind against
// the chart's is checked once every data mark is known; see
// checkAnnotKinds) and normalises its Class, categories and labels.
func checkAnnot(a *annot) error {
	desc := a.desc()
	css, err := authorClass(a.css, "hyperplot: "+desc+": ")
	if err != nil {
		return err
	}
	a.css = css
	a.label = validText(a.label)
	a.labels = validTexts(a.labels)
	checkTimes := func(field string, v Values) error {
		if ts, ok := v.(Times); ok {
			for i, t := range ts {
				if !timeInRange(t) {
					return fmt.Errorf("hyperplot: %s: %s[%d] %s is outside years 1 to 9999 (UTC)", desc, field, i, t.UTC().Format(time.RFC3339Nano))
				}
			}
		}
		return nil
	}
	norm := func(v Values) Values {
		if cats, ok := v.(Categories); ok {
			return validCategories(cats)
		}
		return v
	}
	switch a.kind {
	case annRuleX:
		n := valuesLen(a.x)
		if a.labels != nil && len(a.labels) != n {
			return fmt.Errorf("hyperplot: %s: Labels has %d values but X has %d", desc, len(a.labels), n)
		}
		if err := checkTimes("X", a.x); err != nil {
			return err
		}
		a.x = norm(a.x)
	case annSpanX:
		if h := a.height; !(h >= 0) || math.IsInf(h, 1) { // also rejects NaN
			return fmt.Errorf("hyperplot: %s: Height %v must be finite and not negative", desc, h)
		}
		n, nt := valuesLen(a.from), valuesLen(a.to)
		if nt != n {
			return fmt.Errorf("hyperplot: %s: To has %d values but From has %d", desc, nt, n)
		}
		if n > 0 && a.from.kind() != a.to.kind() {
			return fmt.Errorf("hyperplot: %s: To holds %s, but From holds %s", desc, a.to.kind(), a.from.kind())
		}
		if a.labels != nil && len(a.labels) != n {
			return fmt.Errorf("hyperplot: %s: Labels has %d values but From has %d", desc, len(a.labels), n)
		}
		if err := checkTimes("From", a.from); err != nil {
			return err
		}
		if err := checkTimes("To", a.to); err != nil {
			return err
		}
		a.from, a.to = norm(a.from), norm(a.to)
	}
	return nil
}

// xValues returns the x values of a RuleX or SpanX (a SpanX's From), or
// nil.
func (a *annot) xValues() Values {
	switch a.kind {
	case annRuleX:
		return a.x
	case annSpanX:
		return a.from
	}
	return nil
}

// checkAnnotKinds checks that every RuleX and SpanX with values holds the
// chart's kind of x values. It runs after every data mark has set the
// chart's kind; a chart whose data marks have no x values draws no x
// annotations, so any kind is accepted there. A Shape needs a linear x
// axis: Floats x values, or none yet, where shapes are still drawn.
func (p *plan) checkAnnotKinds() error {
	if p.xk == xTime || p.xk == xBand {
		for _, a := range p.annots {
			if a.kind == annShape {
				return fmt.Errorf("hyperplot: %s: a Shape needs Floats x values, but the chart's x values are %s", a.desc(), p.xk)
			}
		}
	}
	if p.xk == xNone {
		return nil
	}
	for _, a := range p.annots {
		v := a.xValues()
		if valuesLen(v) == 0 || v.kind() == p.xk {
			continue
		}
		field := "X"
		if a.kind == annSpanX {
			field = "From"
		}
		return fmt.Errorf("hyperplot: %s: %s holds %s, but the chart's x values are %s", a.desc(), field, v.kind(), p.xk)
	}
	return nil
}

// annotFloat returns the i-th Floats value, -0 folded into 0, and whether
// it is valid.
func annotFloat(v Floats, i int) (float64, bool) {
	f := v[i]
	if f == 0 {
		f = 0
	}
	return f, valid(f)
}

// spanDrawn reports whether the i-th range of a SpanX on a linear or time
// axis has valid ends in order. Ranges on Categories are judged once the
// categories are known (see annotLayout).
func spanDrawn(a *annot, i int) bool {
	switch from := a.from.(type) {
	case Floats:
		f, ok0 := annotFloat(from, i)
		t, ok1 := annotFloat(a.to.(Floats), i)
		return ok0 && ok1 && t >= f
	case Times:
		return !a.to.(Times)[i].Before(from[i])
	}
	return false
}

// spanYDrawn reports whether a SpanY has valid ends in order.
func spanYDrawn(a *annot) bool {
	return valid(a.yFrom) && valid(a.yTo) && a.yTo >= a.yFrom
}

// annotExtents joins the annotations to the raw data extents, as rules
// join the y extent: RuleX values and SpanX ranges that are drawn join
// the x extent (Floats and Times; Categories have no extent), SpanY
// ranges the y extent, and the bounding box of every figure a Shape
// draws both (a Shape is only ever on a linear x axis, or none). The start
// of a range at or below zero does not join a log axis's extent.
func (p *plan) annotExtents() {
	joinF := func(v float64) {
		if p.c.X.Log && v <= 0 {
			return // the start of a SpanX: off a log axis
		}
		p.xMin, p.xMax = math.Min(p.xMin, v), math.Max(p.xMax, v)
		p.hasX = true
	}
	joinT := func(t time.Time) {
		if !p.hasX || t.Before(p.tMin) {
			p.tMin = t
		}
		if !p.hasX || t.After(p.tMax) {
			p.tMax = t
		}
		p.hasX = true
	}
	for _, a := range p.annots {
		if a.kind == annSpanY {
			if spanYDrawn(a) {
				if from := a.yFrom; !p.c.Y.Log || from > 0 {
					p.yLo = math.Min(p.yLo, from)
				} else {
					p.yLo = math.Min(p.yLo, a.yTo)
				}
				p.yHi = math.Max(p.yHi, a.yTo)
			}
			continue
		}
		if a.kind == annShape {
			for _, f := range a.figs {
				if !f.drawn() {
					continue
				}
				x0, y0, x1, y1 := f.extent()
				joinF(x0)
				joinF(x1)
				p.yLo, p.yHi = math.Min(p.yLo, y0), math.Max(p.yHi, y1)
			}
			continue
		}
		if p.xk == xNone || p.xk == xBand {
			continue
		}
		switch a.kind {
		case annRuleX:
			switch x := a.x.(type) {
			case Floats:
				for i := range x {
					if v, ok := annotFloat(x, i); ok {
						joinF(v)
					}
				}
			case Times:
				for _, t := range x {
					joinT(t)
				}
			}
		case annSpanX:
			for i := range valuesLen(a.from) {
				if !spanDrawn(a, i) {
					continue
				}
				switch from := a.from.(type) {
				case Floats:
					f, _ := annotFloat(from, i)
					t, _ := annotFloat(a.to.(Floats), i)
					joinF(f)
					joinF(t)
				case Times:
					joinT(from[i])
					joinT(a.to.(Times)[i])
				}
			}
		}
	}
}

// annotKey returns the key input of an x value (spec/spec.md §1.1): the
// number, the time value or the category.
func annotKey(v Values, i int) string {
	switch v := v.(type) {
	case Floats:
		f, _ := annotFloat(v, i)
		return wireNumber(f)
	case Times:
		return timeKey(v[i])
	case Categories:
		return v[i]
	}
	return ""
}

// annotText returns an x value as the description writes it.
func (p *plan) annotText(v Values, i int) string {
	switch v := v.(type) {
	case Floats:
		return p.xNumber(v[i])
	case Times:
		return p.x.timeFmt(v[i])
	case Categories:
		return v[i]
	}
	return ""
}

// xIn reports whether the closed range from[i] to to[i] of x values (a
// rule passes its values as both) meets the drawn x domain, judged on the
// values, not on pixels. Categories the chart has are always inside.
func (p *plan) xIn(from, to Values, i int) bool {
	switch from := from.(type) {
	case Floats:
		d := p.x.lin.Domain()
		lo, hi := math.Min(d[0], d[1]), math.Max(d[0], d[1])
		return from[i] <= hi && to.(Floats)[i] >= lo
	case Times:
		return msSince(p.x.ms[1], from[i]) <= 0 && msSince(p.x.ms[0], to.(Times)[i]) >= 0
	}
	return true
}

// annotLayout computes the drawn annotations: their elements, ids and
// labels, in mark order (spec/spec.md §4.1: keys "{type}:{from}[/{to}]:{label}"
// in one key set, assigned to drawn elements only). Shapes take no key:
// they have no id, and a shape that draws no figure has no item.
func (p *plan) annotLayout() {
	if p.turn {
		defer p.placeTurnedLabels() // a RuleY's too
	}
	if len(p.annots) == 0 {
		return
	}
	seen := make(map[string]bool)
	add := func(it annotItem, key string) {
		it.id = p.id + "-a-" + uniqueKey(it.a.kind.wire()+":"+key+":"+it.label, seen)
		p.annItems = append(p.annItems, it)
	}
	label := func(a *annot, i int) string {
		if a.labels == nil {
			return ""
		}
		return a.labels[i]
	}
	var fp svg.Path
	for _, a := range p.annots {
		switch a.kind {
		case annShape:
			if d := p.shapePath(a.figs); d != "" {
				p.annItems = append(p.annItems, annotItem{a: a, d: d, in: true})
			}
		case annRuleX:
			if p.xk == xNone {
				continue
			}
			for i := range valuesLen(a.x) {
				x, ok := p.annotX(a.x, i)
				if !ok {
					continue
				}
				edge := p.r
				if p.turn {
					edge = p.b
				}
				xr := crisp(x)
				if xr > edge && x <= edge {
					xr-- // on the plot's right edge: the half pixel inside it
				}
				add(annotItem{
					a: a, x: xr, in: p.xIn(a.x, a.x, i), label: label(a, i),
					v0: p.annotText(a.x, i),
				}, annotKey(a.x, i))
			}
		case annSpanX:
			if p.xk == xNone {
				continue
			}
			for i := range valuesLen(a.from) {
				x0, x1, ok := p.spanX(a, i)
				if !ok {
					continue
				}
				// A Height makes a band along the plot's floor (its left
				// edge in a horizontal chart), clamped to the plot's full
				// height.
				fp = svg.Path{}
				if p.turn {
					right := p.r
					if a.height > 0 {
						right = math.Min(p.r, p.l+a.height)
					}
					fp.M(p.l, x0).H(right).V(x1).H(p.l).Z()
				} else {
					top := p.t
					if a.height > 0 {
						top = math.Max(p.t, p.b-a.height)
					}
					fp.M(x0, top).H(x1).V(p.b).H(x0).Z()
				}
				add(annotItem{
					a: a, d: fp.String(), in: p.xIn(a.from, a.to, i), label: label(a, i),
					x: x0, x1: x1, v0: p.annotText(a.from, i), v1: p.annotText(a.to, i),
				}, annotKey(a.from, i)+"/"+annotKey(a.to, i))
			}
		case annSpanY:
			if !spanYDrawn(a) {
				continue
			}
			y0 := maxPixel
			if p.turn {
				y0 = -maxPixel
			}
			if !p.c.Y.Log || a.yFrom > 0 { // otherwise below everything
				y0 = clampPx(p.y.Map(a.yFrom))
			}
			y1 := clampPx(p.y.Map(a.yTo))
			fp = svg.Path{}
			if p.turn {
				y1 = math.Max(y1, y0+1) // at least 1 px wide
				fp.M(y0, p.t).H(y1).V(p.b).H(y0).Z()
			} else {
				y1 = math.Min(y1, y0-1) // at least 1 px high
				fp.M(p.l, y1).H(p.r).V(y0).H(p.l).Z()
			}
			d := p.y.Domain()
			lo, hi := math.Min(d[0], d[1]), math.Max(d[0], d[1])
			add(annotItem{
				a: a, d: fp.String(), in: a.yFrom <= hi && a.yTo >= lo, label: a.label,
				x: y0, x1: y1, top: y1, v0: p.valueAt(a.yFrom), v1: p.valueAt(a.yTo),
			}, wireNumber(a.yFrom)+"/"+wireNumber(a.yTo))
		}
	}
	if !p.turn {
		p.placeAnnotLabels()
	}
}

// annotX returns the pixel x of the i-th value of a RuleX: the value's
// position, or the center of its category's band, clamped to ±1e6 px. It
// reports false for a missing value or a category the chart does not
// have.
func (p *plan) annotX(v Values, i int) (float64, bool) {
	switch v := v.(type) {
	case Floats:
		f, ok := annotFloat(v, i)
		if !ok {
			return 0, false
		}
		if p.c.X.Log && f <= 0 {
			return -maxPixel, true // the start of a SpanX, left of everything
		}
		return clampPx(p.x.lin.Map(f)), true
	case Times:
		return clampPx(p.timeX(v[i])), true
	case Categories:
		ci, ok := p.catIdx[v[i]]
		if !ok {
			return 0, false
		}
		return p.bandCenter(ci), true
	}
	return 0, false
}

// spanX returns the left and right pixel edges of a SpanX's i-th range,
// at least 1 px apart, and whether it is drawn. On Categories the range
// covers whole bands, from the start of From's band to the end of To's.
func (p *plan) spanX(a *annot, i int) (x0, x1 float64, ok bool) {
	switch from := a.from.(type) {
	case Floats, Times:
		if !spanDrawn(a, i) {
			return 0, 0, false
		}
		x0, _ = p.annotX(from, i)
		x1, _ = p.annotX(a.to, i)
	case Categories:
		c0, ok0 := p.catIdx[from[i]]
		c1, ok1 := p.catIdx[a.to.(Categories)[i]]
		if !ok0 || !ok1 || c1 < c0 {
			return 0, 0, false
		}
		x0 = p.x.band.MapIndex(c0)
		x1 = p.x.band.MapIndex(c1) + p.x.band.Bandwidth()
	default:
		return 0, 0, false
	}
	return x0, x0 + math.Max(x1-x0, 1), true
}

// placeAnnotLabels places the labels of the drawn annotations inside the
// domain, in mark order. A RuleX label sits at the top of the plot to the
// right of its rule, or flipped to the left when that does not fit or
// overlaps a label already placed; a SpanX label sits at the top inside
// its range, from its left edge, or is dropped. A label that does not fit
// is not drawn. A SpanY label sits above the right end of the range's top
// edge, as RuleY's does, or below it where there is no room above.
func (p *plan) placeAnnotLabels() {
	f := p.fRule
	var placed *boxGrid
	maxW := math.Max(40, (p.r-p.l)/3)
	ly := p.t + f // the baseline of the top row
	fits := func(b box) bool {
		return b.x0 >= p.l && b.x1 <= p.r && placed.free(b)
	}
	for i := range p.annItems {
		it := &p.annItems[i]
		if !it.in || it.label == "" {
			continue
		}
		if it.a.kind == annSpanY {
			top := math.Max(it.top, p.t) // the range's top edge, inside the plot
			it.text, it.ly = p.ruleYLabel(it.label, top)
			it.lx, it.anchor = p.r, "end"
			continue
		}
		if placed == nil {
			placed = newBoxGrid(box{p.l, p.t, p.r, p.b}, f)
		}
		text := textwidth.Truncate(it.label, f, maxW)
		tw := textwidth.Width(text, f)
		x := it.x
		cands := []struct {
			b      box
			tx     float64
			anchor string
		}{{box{x + annotGap, p.t, x + annotGap + tw, p.t + f}, x + annotGap, "start"}}
		if it.a.kind == annRuleX {
			cands = append(cands, struct {
				b      box
				tx     float64
				anchor string
			}{box{x - annotGap - tw, p.t, x - annotGap, p.t + f}, x - annotGap, "end"})
		}
		for _, c := range cands {
			if !fits(c.b) {
				continue
			}
			if it.a.kind == annSpanX && c.b.x1 > it.x1 {
				break // does not fit inside the range
			}
			placed.add(c.b)
			it.text, it.lx, it.ly, it.anchor = text, c.tx, ly, c.anchor
			break
		}
	}
}

// writeAnnot writes g.hp-annot, after g.hp-grid: every drawn shape
// without Over, in mark order, then every drawn rule and span, clipped to
// the plot. Shapes come first so that they paint under the rules and
// ranges, and so that their positions, by which a morph matches these
// id-less paths, stay the same while rules and ranges come and go. It
// writes nothing for a chart without RuleX, SpanX, SpanY or Shape marks,
// or whose only annotations are shapes with Over (see writeOverlay).
func (p *plan) writeAnnot(w *svg.Writer) {
	under := false
	for _, a := range p.annots {
		under = under || !a.over
	}
	if !under {
		return
	}
	w.Open("g", svg.A("class", "hp-annot"), svg.A("clip-path", "url(#"+p.id+"-clip)"), svg.A("aria-hidden", "true"))
	p.writeShapes(w, false)
	for i := range p.annItems {
		it := &p.annItems[i]
		switch it.a.kind {
		case annRuleX:
			s := p.ruleSeg(it.x, !p.turn)
			w.Void("line", svg.A("id", it.id), svg.A("class", it.a.withCSS("hp-rule hp-rule-x"+p.onX())),
				svg.N("x1", s.x0), svg.N("x2", s.x1), svg.N("y1", s.y0), svg.N("y2", s.y1),
				svg.A("stroke", "currentColor"), svg.A("stroke-opacity", "0.5"))
		case annSpanX:
			w.Void("path", svg.A("id", it.id), svg.A("class", it.a.withCSS("hp-span"+p.onX())), svg.A("d", it.d),
				svg.A("fill", "currentColor"), svg.A("fill-opacity", "0.06"))
		case annSpanY:
			w.Void("path", svg.A("id", it.id), svg.A("class", it.a.withCSS("hp-span")), svg.A("d", it.d),
				svg.A("fill", "currentColor"), svg.A("fill-opacity", "0.06"))
		}
	}
	w.Close("g")
}

// onX is the class of an annotation at an x position, which the client moves
// when the window slides: none in a horizontal chart, whose categories have
// a y position and whose window never slides.
func (p *plan) onX() string {
	if p.turn {
		return ""
	}
	return " hp-xa"
}

// writeOverlay writes g.hp-overlay, straight after g.hp-marks: every
// drawn shape with Over, in mark order, clipped to the plot as
// g.hp-annot is, so that it paints over the data (a rink's lines over
// opaque cells) and under the axes, rules and labels. It is written
// whenever a Shape has Over, even when none of its figures is drawn, so
// that the group stays put from frame to frame, and never otherwise.
func (p *plan) writeOverlay(w *svg.Writer) {
	over := false
	for _, a := range p.annots {
		over = over || a.over
	}
	if !over {
		return
	}
	w.Open("g", svg.A("class", "hp-overlay"), svg.A("clip-path", "url(#"+p.id+"-clip)"), svg.A("aria-hidden", "true"))
	p.writeShapes(w, true)
	w.Close("g")
}

// writeShapes writes the drawn shapes whose Over is over, in mark order.
func (p *plan) writeShapes(w *svg.Writer, over bool) {
	for i := range p.annItems {
		it := &p.annItems[i]
		if it.a.kind != annShape || it.a.over != over {
			continue
		}
		if it.a.fill {
			w.Void("path", svg.A("class", it.a.withCSS("hp-shape hp-shape-fill hp-xa")), svg.A("d", it.d),
				svg.A("fill", "currentColor"), svg.A("fill-opacity", "0.04"))
		} else {
			w.Void("path", svg.A("class", it.a.withCSS("hp-shape hp-xa")), svg.A("d", it.d),
				svg.A("fill", "none"), svg.A("stroke", "currentColor"), svg.A("stroke-opacity", "0.3"))
		}
	}
}

// withCSS returns the class attribute cls followed by the mark's author
// classes (Class).
func (a *annot) withCSS(cls string) string {
	if a.css == "" {
		return cls
	}
	return cls + " " + a.css
}

// writeAnnotLabels writes the placed annotation labels in g.hp-labels.
// RuleX and SpanX labels are anchored to x (hp-xa); a SpanY label is not.
// g.hp-labels holds several roles, so each label carries its own
// font-size when TypeSizes.RuleLabel sets one (the client's slide moves
// hp-xa labels but never reads their size).
func (p *plan) writeAnnotLabels(w *svg.Writer) {
	size := fontSize(p.fRule, p.f)
	for i := range p.annItems {
		it := &p.annItems[i]
		if it.text == "" {
			continue
		}
		class := "hp-label hp-rule-label"
		if it.a.kind != annSpanY {
			class += p.onX()
		}
		attrs := append([]svg.Attr{svg.A("id", it.id+"-l")},
			mutedText(class, it.lx, it.ly, append([]svg.Attr{svg.A("text-anchor", it.anchor)}, size...)...)...)
		w.Elem("text", it.text, attrs...)
	}
}

// maxDescribed is how many annotations of each kind the description
// names.
const maxDescribed = 5

// describeAnnots appends the description's sentences on the annotations
// inside the domain: "Marked: Deploy at 2:10 PM; at 2:40 PM; 2 more
// marks.", "Shaded: Maintenance from 2:30 PM to 2:45 PM." and "Shaded
// on the y axis: Target from 40 to 60.", each naming the first five.
// Before them come the Labels of the drawn shapes, in mark order, each a
// sentence of its own ("Drawn over an NHL rink.").
func (p *plan) describeAnnots(b *strings.Builder) {
	onY := " Shaded on the y axis: "
	if p.turn {
		onY = " Shaded on the value axis: "
	}
	for i := range p.annItems {
		it := &p.annItems[i]
		if it.a.kind != annShape {
			continue
		}
		s := strings.TrimSpace(it.a.label)
		if s == "" {
			continue
		}
		b.WriteString(" " + s)
		if !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, "!") && !strings.HasSuffix(s, "?") {
			b.WriteString(".")
		}
	}
	for _, k := range []struct {
		kind         annotKind
		lead         string
		single, many string
	}{
		{annRuleX, " Marked: ", "mark", "marks"},
		{annSpanX, " Shaded: ", "range", "ranges"},
		{annSpanY, onY, "range", "ranges"},
	} {
		n := 0
		for i := range p.annItems {
			it := &p.annItems[i]
			if it.a.kind != k.kind || !it.in {
				continue
			}
			n++
			if n > maxDescribed {
				continue
			}
			if n == 1 {
				b.WriteString(k.lead)
			} else {
				b.WriteString("; ")
			}
			if it.label != "" {
				b.WriteString(it.label + " ")
			}
			if k.kind == annRuleX {
				b.WriteString("at " + it.v0)
			} else {
				b.WriteString("from " + it.v0 + " to " + it.v1)
			}
		}
		if n == 0 {
			continue
		}
		if more := n - maxDescribed; more > 0 {
			noun := k.many
			if more == 1 {
				noun = k.single
			}
			b.WriteString("; " + strconv.Itoa(more) + " more " + noun)
		}
		b.WriteString(".")
	}
}
