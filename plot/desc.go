package plot

import (
	"math"
	"strconv"
	"strings"
)

// chartType names the chart's form, such as "Line chart" or "Stacked bar
// chart", and "Horizontal bar chart" with Chart.Horizontal.
func (p *plan) chartType() string {
	s := p.uprightType()
	if p.turn && len(p.series) > 0 {
		s = "Horizontal " + strings.ToLower(s[:1]) + s[1:]
	}
	return s
}

func (p *plan) uprightType() string {
	if p.has(kindWaterfall) {
		return "Waterfall chart" // drawn alone (checkSharing)
	}
	if p.has(kindBullet) {
		return "Bullet chart" // drawn alone (checkSharing)
	}
	if p.has(kindDumbbell) {
		return "Dumbbell chart" // drawn only with other dumbbells (checkSharing)
	}
	if p.has(kindDiverging) {
		return "Diverging bar chart" // drawn only with other levels (checkSharing)
	}
	if p.slope() {
		return "Slope chart"
	}
	if p.has(kindBox) {
		return "Box plot" // drawn only with other boxes (checkSharing)
	}
	if p.has(kindCandle) {
		return "Candlestick chart" // drawn only with lines (checkSharing)
	}
	if p.has(kindCells) {
		if p.has(kindDot) { // the only marks cells share a chart with (checkSharing)
			return "Heatmap and scatter plot"
		}
		return "Heatmap"
	}
	if p.allBubbles() {
		return "Bubble chart"
	}
	var kinds []string
	if p.has(kindBins) {
		hist := "histogram"
		if p.c.Stack {
			hist = "stacked histogram"
		}
		if !p.has(kindArea, kindLine, kindDot) { // the only other marks it shares a chart with
			return strings.ToUpper(hist[:1]) + hist[1:]
		}
		kinds = append(kinds, hist)
	}
	if p.has(kindBar) {
		if p.c.Stack {
			kinds = append(kinds, "stacked bar")
		} else {
			kinds = append(kinds, "bar")
		}
	}
	if p.has(kindArea) {
		if p.c.Stack {
			kinds = append(kinds, "stacked area")
		} else {
			kinds = append(kinds, "area")
		}
	}
	if p.has(kindLine) {
		kinds = append(kinds, "line")
	}
	if p.has(kindDot) {
		if len(kinds) == 0 && p.xk != xBand {
			return "Scatter plot"
		}
		kinds = append(kinds, "dot")
	}
	if len(kinds) == 0 {
		return "Empty chart"
	}
	s := strings.Join(kinds, " and ") + " chart"
	return strings.ToUpper(s[:1]) + s[1:]
}

// description returns a brief factual summary of the chart: its type,
// series and axis ranges.
func (p *plan) description() string {
	if p.c.Description != "" {
		return p.c.Description
	}
	if p.el != nil {
		return p.el.desc
	}
	var b strings.Builder
	b.WriteString(p.chartType())
	if len(p.series) == 1 && p.series[0].kind == kindWaterfall {
		b.WriteString(p.describeWaterfall(p.series[0]))
		p.describeRules(&b)
		return b.String()
	}
	if len(p.series) == 1 && p.series[0].kind == kindBullet {
		b.WriteString(p.describeBullet(p.series[0]))
		p.describeRules(&b)
		return b.String()
	}
	own := ""
	switch {
	case p.has(kindDumbbell):
		own = p.describeDumbbells()
	case p.has(kindDiverging):
		own = p.describeDivergings()
	case p.slope():
		own = p.describeSlope()
	}
	if own != "" {
		b.WriteString(own)
		p.describeRules(&b)
		return b.String()
	}
	if p.has(kindBox) {
		b.WriteString(p.describeBoxes())
		p.describeRules(&b)
		return b.String()
	}
	bins, wholeX := "", false
	if p.hasData() {
		bins, wholeX = p.describeBins()
	}
	switch n := len(p.series); n {
	case 0:
		b.WriteString(".")
		return b.String()
	case 1:
		b.WriteString(" of " + p.series[0].label)
		if bins != "" { // a histogram alone: its intervals follow at once
			b.WriteString(": " + bins)
			bins = ""
		} else {
			b.WriteString(".")
		}
	default:
		b.WriteString(" with " + strconv.Itoa(n) + " series: ")
		for i, s := range p.series {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(s.label)
		}
		b.WriteString(".")
	}
	if p.hasData() {
		if bins != "" {
			b.WriteString(" " + bins)
		}
		if x := p.describeX(); x != "" && (!wholeX || p.c.X.Label != "") {
			b.WriteString(" " + x)
		}
		b.WriteString(" " + p.describeY())
		b.WriteString(p.describeDropped())
		if p.sized {
			b.WriteString(p.describeBubbles())
		}
	} else {
		// The plot says "No data" (unless NoEmptyText leaves that to the
		// page), and so does the description. Its axis ranges would be
		// fallbacks, except for x values that exist (a shape's, on an x
		// kind that describeX may have no words for).
		b.WriteString(" No data.")
		if p.hasX || p.xk == xBand && len(p.cats) > 0 {
			if x := p.describeX(); x != "" {
				b.WriteString(" " + x)
			}
		}
		b.WriteString(p.describeDropped())
	}
	for _, s := range p.series {
		switch s.kind {
		case kindCandle:
			b.WriteString(p.describeCandles(s))
		case kindCells:
			b.WriteString(p.describeCells(s))
		}
	}
	p.describeRules(&b)
	return b.String()
}

// describeRules appends a sentence for each visible reference line, then
// the sentences on the other annotations (describeAnnots).
func (p *plan) describeRules(b *strings.Builder) {
	rules, _ := p.visibleRules()
	for _, r := range rules {
		b.WriteString(" Reference line")
		if r.Label != "" {
			b.WriteString(" " + r.Label)
		}
		at := p.yValue(r.Y)
		if p.has(kindDiverging) {
			at = p.fromCenter(r.Y)
		}
		b.WriteString(" at " + at + ".")
	}
	p.describeAnnots(b)
}

func axisName(prefix, label string) string {
	if label == "" {
		return prefix
	}
	return prefix + " " + label + ","
}

func (p *plan) describeX() string {
	if p.turn {
		return p.describeTurned()
	}
	c := p.c
	switch p.xk {
	case xTime:
		t0, t1 := p.timeDomain()
		f := c.X.TimeValueFormat
		if f == nil {
			f = p.x.tim.Formatter(p.x.count)
		}
		if t0.Equal(t1) {
			return axisName("X axis", c.X.Label) + " time at " + f(t0) + "."
		}
		return axisName("X axis", c.X.Label) + " time from " + f(t0) + " to " + f(t1) + "."
	case xBand:
		n := len(p.cats)
		if n == 1 {
			return axisName("X axis", c.X.Label) + " 1 category: " + p.cats[0] + "."
		}
		return axisName("X axis", c.X.Label) + " " + strconv.Itoa(n) + " categories from " + p.cats[0] + " to " + p.cats[n-1] + "."
	case xLinear:
		d := p.x.lin.Domain()
		lo, hi := math.Min(d[0], d[1]), math.Max(d[0], d[1])
		lv, hv := p.xPlain(lo), p.xPlain(hi)
		if c.X.Format == nil && lv == hv && lo < hi {
			lv, hv = distinctPair(lo, hi)
		}
		return axisName("X axis", c.X.Label) + " " + lv + c.X.Unit + " to " + hv + c.X.Unit + logNote(c.X) + "."
	}
	return ""
}

// describeY names the Y range, with its end points written so that they
// differ when the domain does, and the unit in full.
func (p *plan) describeY() string {
	d := p.y.Domain()
	lo, hi := math.Min(d[0], d[1]), math.Max(d[0], d[1])
	lv, hv := p.yNumber(lo), p.yNumber(hi)
	if p.c.Y.Format == nil && lv == hv && lo < hi {
		lv, hv = distinctPair(lo, hi)
	}
	name := axisName("Y axis", p.c.Y.Label)
	if p.turn {
		name = axisRole("Values", p.c.Y.Label)
	}
	return name + " " + lv + " to " + hv + p.c.Y.Unit + logNote(p.c.Y) + "."
}

// logNote is what the range of an axis ends with: ", log scale" with
// Axis.Log, so that a reader knows that equal steps are equal ratios.
func logNote(a Axis) string {
	if a.Log {
		return ", log scale"
	}
	return ""
}
