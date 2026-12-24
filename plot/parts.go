package plot

import (
	"math"
	"strings"
)

// A value that holds several numbers at one x (a waterfall step's change
// and running total, a box's quartiles, a candle's prices, a bubble's y
// and size) is written as parts (docs/design/new-marks.md §4.2,
// spec/spec.md §3.5): "{label} {value}", or "{value}" alone for an
// unlabelled main value, which comes first, joined by "; " in a fixed
// order per mark. A part with no value is left out; a value whose parts
// are all missing is "–". The tooltip payload, the native titles and the
// table all read a point's parts through parts and joinParts, so the
// table's part columns always join back to the value in the metadata.

// partSep joins the parts of a value.
const partSep = "; "

// Part labels are presentation, like every formatted value: the
// reference writes these English words.
var waterfallParts = []string{"Change", "Total"}

// partLabels returns the labels of the parts of s's values, in order, or
// nil when its values are plain numbers. An empty label is the
// unlabelled main value.
func (s *series) partLabels() []string {
	switch s.kind {
	case kindWaterfall:
		return waterfallParts
	case kindBox:
		return s.boxPartLabels()
	case kindCandle:
		return candleParts
	case kindDot:
		return s.sizeParts // nil for plain dots
	case kindBullet:
		return s.bulletPartLabels() // nil without targets and ranges
	case kindDumbbell:
		if s.from != nil {
			return dumbbellParts
		}
	}
	return nil
}

// parts returns the parts of point i of s, one per label of partLabels,
// "" for a part with no value. i < 0 is a point with no data: every part
// is missing.
func (p *plan) parts(s *series, i int) []string {
	out := make([]string, len(s.partLabels()))
	if i < 0 || i >= len(s.y) {
		return out
	}
	switch s.kind {
	case kindBox:
		p.boxParts(s, i, out)
	case kindCandle:
		p.candleParts(s, i, out)
	case kindDot:
		// A bubble: its y value, then its size. A point that is not
		// plotted (a missing y, size or x) has no parts.
		// With Dot.ValueFormat its text is the y part, and "" leaves the
		// part out.
		if !math.IsNaN(s.hi[i]) {
			out[0], out[1] = p.yValue(s.y[i]), p.sizeValue(s.size[i])
			if s.valueFmt != nil {
				out[0] = s.fvals[i]
			}
		}
	case kindBullet:
		p.bulletPartsAt(s, i, out)
	case kindDumbbell:
		p.dumbbellPartsAt(s, i, out)
	case kindWaterfall:
		if !valid(s.total[i]) {
			return out // a skipped step
		}
		if i >= len(s.totals) || !s.totals[i] {
			out[0] = p.signedValue(s.y[i])
		}
		out[1] = p.yValue(s.total[i])
	}
	for k, v := range out {
		if v == missing {
			out[k] = "" // a formatter's dash is no value: the table writes it as missing
		}
	}
	return out
}

// partsAt returns the parts of a series' points at one x value, where i is
// the first of them in pi (see pointIdx) or -1 for none: parts(s, i) for a
// single point. Only bubbles can repeat an x value among marks with parts:
// then each part holds that part's values of every point, in data order,
// joined by ", " (parts with no value left out), so that the series'
// entry value (see entries) and its table cells join alike:
// "40, 42; Size 5,000, 200".
func (p *plan) partsAt(s *series, pi pointIdx, i int) []string {
	out := p.parts(s, i)
	if i < 0 || pi.after(i) < 0 {
		return out
	}
	vals := make([][]string, len(out))
	for k, v := range out {
		if v != "" {
			vals[k] = append(vals[k], v)
		}
	}
	for j := pi.after(i); j >= 0; j = pi.after(j) {
		for k, v := range p.parts(s, j) {
			if v != "" {
				vals[k] = append(vals[k], v)
			}
		}
	}
	for k := range out {
		out[k] = strings.Join(vals[k], ", ")
	}
	return out
}

// joinParts joins the values of parts under their labels: each part with
// a value as "{label} {value}" (or the value alone for an empty label),
// joined by "; ", and "–" when every part is missing.
func joinParts(labels, values []string) string {
	var b strings.Builder
	for i, v := range values {
		if v == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString(partSep)
		}
		if i < len(labels) && labels[i] != "" {
			b.WriteString(labels[i])
			b.WriteByte(' ')
		}
		b.WriteString(v)
	}
	if b.Len() == 0 {
		return missing
	}
	return b.String()
}

// pointValue returns the value of point i of s as tooltips, native titles
// and the table read it: its parts joined, or its y value, which for a
// plain Dot with ValueFormat is that text, "" included. A value in
// parts (a candle's five numbers, a box's summary) is formatted once per
// render and reused: the native title and the tooltip row both read it.
// The cache lives in the plan's series, never in the Chart, and the plan
// is formatted only after layout, so every read sees the same format.
func (p *plan) pointValue(s *series, i int) string {
	if s.kind == kindCells {
		return p.cellValue(s, i)
	}
	labels := s.partLabels()
	if labels == nil {
		if s.valueFmt != nil {
			return s.fvals[i] // plotted points only: entries, titles and rows read no others
		}
		return p.yValue(s.y[i])
	}
	if i < 0 || i >= len(s.y) {
		return missing // no point: every part is missing
	}
	if s.vals == nil {
		s.vals = make([]string, len(s.y))
	}
	if v := s.vals[i]; v != "" {
		return v
	}
	v := joinParts(labels, p.parts(s, i)) // never "": "–" when every part is missing
	s.vals[i] = v
	return v
}

// signedValue formats a change with its sign: "+12 ms" for an increase,
// as yValue for a decrease ("−30 ms", with the formatter's minus) or no
// change.
func (p *plan) signedValue(v float64) string {
	s := p.yValue(v)
	if v > 0 && s != missing && !strings.HasPrefix(s, "+") {
		return "+" + s
	}
	return s
}

// signedNumber is signedValue without the unit, for value labels.
func (p *plan) signedNumber(v float64) string {
	s := p.yNumber(v)
	if v > 0 && s != missing && !strings.HasPrefix(s, "+") {
		return "+" + s
	}
	return s
}
