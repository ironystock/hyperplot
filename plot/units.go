package plot

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
)

const (
	// maxIcons is the most icons a chart draws, and minPitch the least
	// distance between two: past either, each icon stands for more.
	maxIcons = 1000
	minPitch = 6
	// unitLines is how many full-size lines of icons a row of automatic
	// height has room for.
	unitLines = 2
)

// Icon is the shape a [Units] mark repeats.
type Icon int

const (
	// IconDot is a filled circle, the default.
	IconDot Icon = iota
	// IconSquare is a square with rounded corners.
	IconSquare
	// IconPerson is a head and shoulders.
	IconPerson
)

// Units draws each value as a row of icons, one per Per, for small counts
// over few categories: "37 of 52 seats". Each category is a row. Several
// Units in a chart are its series, whose icons follow one another in the
// row, and must agree on Per and Icon.
//
// A value is drawn as the nearest whole number of icons, and halves round
// up: with a Per of 10, 37 is four icons, and 4 is none. Tooltips, titles
// and the table give the value itself, never the rounded one; the
// description says when values were rounded, and the legend, unless each
// icon is 1, what one icon stands for: in Y.Format, or as a plain number
// where that rounds it to another (0.4 to "0"). No icon is ever cut to show a part.
//
// Icons stand in lines of tens, with a gap after every tenth, and shrink to
// fit. When the values need more than 1,000 icons, or icons less than 6 px
// apart, each icon stands for the next larger 1, 2 or 5 times a power of
// ten that fits, and the legend and the description say so. For values that
// large, bars are the better chart.
//
// Units share a chart with other Units alone, at most 8 ([ErrTooManySeries]).
// They are always horizontal, whatever [Chart.Horizontal] says, and without
// a Chart.Height the height follows from the number of categories. Values
// never make Render fail: NaN, ±Inf, values beyond ±1e300 and negative
// values are missing, drawn as nothing and read as "no data"; a zero is
// drawn as nothing and reads "0".
//
// Of Chart.X they take Label (the heading of the table's first column,
// "Category" by default), Hide, CategoryFormat, KeepTick and WrapLabels,
// and of Chart.Y Format and Unit. The axes' other fields (Log included),
// Stack, BarRadius, KeyOrder, DirectLabels, EqualScale and Bubble have no
// effect.
type Units struct {
	// Name is the series' name in the legend, tooltips and the table.
	Name string
	// X holds the categories the series has values for, each at most once.
	X Categories
	// Y holds one count per element of X. NaN and values below 0 are
	// missing.
	Y []float64
	// Per is what one icon stands for; 0 means 1.
	Per float64
	// Icon is the shape of the icons.
	Icon Icon
	// Slot pins the series to a categorical color; see [Line].
	Slot int
	// Class adds CSS classes to the series; see [Line].
	Class string
}

func (Units) isMark() {}

// units is a Units as an elMark, the first of its chart. Its rows are the
// categories, whose targets are the bands of a horizontal chart (see
// horizontal.go), and its groups draw the icons over them.
type units struct {
	Units
	series []catSeries
	asked  float64 // Per as the caller set it
	per    float64 // what one icon stands for (raised by layout)
	unitGrid
}

// unitGrid is how a row's icons stand.
type unitGrid struct {
	pitch float64 // from one icon to the next
	line  int     // icons per line
	lines int     // lines a row has room for
}

func (m *units) markName() string { return m.Name }

func (m *units) build(p *plan, marks []markView) (*elChart, error) {
	data := make([]catMark, len(marks))
	for i, v := range marks {
		u, ok := v.el.(*units)
		if !ok {
			j := 0
			for marks[j].el != elMark(m) {
				j++
			}
			return nil, shareError(marks, i, j, "Units share one only with other Units")
		}
		pre := "hyperplot: " + v.desc() + ": "
		if u.Icon < IconDot || u.Icon > IconPerson {
			return nil, fmt.Errorf("%sIcon %d is unknown", pre, int(u.Icon))
		}
		if u.asked = u.Per; u.Per == 0 {
			u.asked = 1
		}
		if !valid(u.asked) || u.asked < 0 {
			return nil, fmt.Errorf("%sPer %v is not a positive number (0 means 1)", pre, u.Per)
		}
		if u.asked != m.asked {
			return nil, fmt.Errorf("%sPer %v differs from the %v of %s; all icons of a chart stand for the same", pre, u.asked, m.asked, marks[0].desc())
		}
		if u.Icon != m.Icon {
			return nil, fmt.Errorf("%sIcon differs from that of %s; colors tell the series apart", pre, marks[0].desc())
		}
		data[i] = catMark{u.Name, u.X, u.Y, u.Slot, u.Class}
	}
	if n := len(marks); n > maxSeries {
		return nil, fmt.Errorf("%w (the chart has %d)", ErrTooManySeries, n)
	}
	ss, groups, cols, err := p.catSeries(marks, data)
	if err != nil {
		return nil, err
	}
	m.series, m.per = ss, m.asked
	e := &elChart{
		groups:  groups,
		rows:    p.catRows(ss, groups, validSize),
		rowHead: []string{"Category"},
		cols:    cols,
		empty:   true,
	}
	for _, s := range ss {
		for _, y := range s.y {
			e.empty = e.empty && !validSize(y)
		}
	}
	if l := p.c.X.Label; l != "" {
		e.rowHead[0] = l
	}
	for i := range e.groups {
		e.groups[i].legendKey, e.groups[i].icon = keyIcon, m.Icon
		e.groups[i].draw = func(w *svg.Writer) { m.draw(p, i, w) }
	}
	m.setPer(p, e, m.asked)
	e.axes = func(w *svg.Writer) {
		w.Open("g", svg.A("class", "hp-axis hp-axis-x"), svg.A("aria-hidden", "true"))
		w.Close("g")
		p.writeRowAxis(w)
	}
	// The rows' height follows from their number alone, so that a live chart
	// keeps it while its values change. (Its header grows when layout raises
	// Per and the key of an icon needs a legend row.)
	row := math.Max(float64(unitLines*fullPitch(p.f))+rowPad, math.Max(minRow, p.rowTextHeight()))
	e.autoHeight = plotPadTop + float64(float64(max(len(p.cats), 1))*row)
	return e, nil
}

// fullPitch is the distance between icons at their full size, for the font
// size f.
func fullPitch(f float64) float64 { return math.Round(1.25*f) + 3 }

// setPer makes one icon stand for per, and says so in the legend unless it
// is 1.
func (m *units) setPer(p *plan, e *elChart, per float64) {
	m.per = per
	e.keys = nil
	if per != 1 {
		e.keys = []legendEntry{{class: "hp-neutral", label: "= " + m.perText(p), key: keyIcon, icon: m.Icon}}
	}
}

// perText is what one icon stands for, in the Y format unless that is too
// coarse to say it.
func (m *units) perText(p *plan) string {
	s := p.yValue(m.per)
	if lo, hi := aroundStep(m.per); s == p.yValue(lo) || s == p.yValue(hi) {
		return formatValue(m.per) + p.yUnit // "0" for 0.4, or "2" for 2.5
	}
	return s
}

// aroundStep returns the numbers on either side of v that have one digit
// fewer: 2 and 3 for 2.5, and 0 and 10 for 2.
func aroundStep(v float64) (lo, hi float64) {
	digits, exp, _ := strings.Cut(strconv.FormatFloat(v, 'e', -1, 64), "e")
	e, _ := strconv.Atoi(exp)
	d := int(digits[0] - '0')
	if len(digits) == 1 {
		d, e = 0, e+1
	}
	// Parsed, as in nextStep; past the largest float it is +Inf, whose
	// text is no number's.
	at := func(d int) float64 {
		f, _ := strconv.ParseFloat(strconv.Itoa(d)+"e"+strconv.Itoa(e), 64)
		return f
	}
	return at(d), at(d + 1)
}

// icons returns how many icons y is drawn as: y/per rounded to the nearest
// whole number, halves up, where a quotient that is a half but for the last
// bits of a float is one (0.35/0.1). Everything that counts icons asks it.
func (m *units) icons(y float64) float64 {
	if !validSize(y) {
		return 0
	}
	q := y / m.per
	return math.Floor(float64(q*(1+1e-12)) + 0.5)
}

// need returns the icons of the chart and of its longest row.
func (m *units) need(rows int) (total, longest float64) {
	for i := range rows {
		n := 0.0
		for _, s := range m.series {
			n += m.icons(s.y[i])
		}
		total += n
		longest = math.Max(longest, n)
	}
	return total, longest
}

// nextStep returns the least 1, 2 or 5 times a power of ten above v, or
// not below it with orEqual.
func nextStep(v float64, orEqual bool) float64 {
	e := int(math.Floor(math.Log10(v)))
	for k := e - 1; ; k++ {
		for _, d := range [3]string{"1", "2", "5"} {
			// Parsed, not multiplied, so that it is the float of its decimal.
			s, err := strconv.ParseFloat(d+"e"+strconv.Itoa(k), 64)
			if err == nil && (s > v || orEqual && s == v) {
				return s
			}
		}
	}
}

// gridFor returns the grid of the largest icons of which the longest row
// fits a box of w by h px, or false when none is at least minPitch apart.
// A row lower than minPitch has one line of icons as large as it is high.
func gridFor(longest, w, h, full float64) (unitGrid, bool) {
	least := math.Max(1, math.Min(minPitch, math.Floor(h)))
	g := unitGrid{}
	for pitch := math.Max(math.Min(full, math.Floor(h)), least); pitch >= least; pitch-- {
		// Lines are tens long, the same for every row, so that columns
		// compare; only a plot too narrow for ten has shorter ones.
		tens := math.Floor((w + pitch/2) / (10.5 * pitch))
		line := 10 * tens
		if tens < 1 {
			line = math.Max(1, math.Floor(w/pitch))
			if pitch > least {
				continue
			}
		}
		g = unitGrid{pitch: pitch, line: int(line), lines: int(math.Max(1, math.Floor(h/pitch)))}
		if float64(float64(g.lines)*line) >= longest {
			return g, true
		}
	}
	return g, false
}

// layout places the rows as those of any horizontal chart, then finds the
// icons' size, and while no size will do makes each stand for more. That
// changes the legend, which may take a row more from the plot, so it lays
// the header out again; an icon only ever comes to stand for more, so this
// ends.
func (m *units) layout(p *plan, e *elChart, top float64) {
	rows := len(e.rows)
	full := fullPitch(p.f)
	for {
		p.t = top + plotPadTop
		p.b = math.Max(p.cb, p.t+1)
		p.l, p.r = p.cl, p.cr
		p.holdBox()
		p.l = p.cl + p.layoutRows()
		p.r = math.Max(p.cr, p.l+1)
		p.holdBox()
		if rows == 0 {
			break
		}
		step := p.x.band.Step()
		h := step - math.Min(rowPad, step/4)
		per := m.per
		if total, _ := m.need(rows); total > maxIcons {
			// Straight to about the right step, however far it is.
			m.per = math.Max(m.per, nextStep(m.sum()/(100*maxIcons), true))
		}
		for {
			total, longest := m.need(rows)
			g, ok := gridFor(longest, p.r-p.l, h, full)
			m.unitGrid = g
			// One icon a row fits any row, however many rows there are.
			if longest <= 1 || ok && total <= maxIcons {
				break
			}
			m.per = nextStep(m.per, false)
		}
		if m.per == per {
			break
		}
		m.setPer(p, e, m.per)
		top = p.layoutElHeader(e)
	}
	for i := range e.rows {
		r := &e.rows[i]
		r.d = p.rowBand(i)
		r.x, r.y = p.l, p.bandCenter(i)
		n := 0
		for _, s := range m.series {
			n += int(m.icons(s.y[i]))
		}
		if n > 0 {
			x, _ := m.at(p, i, n, min(n, m.line)-1)
			r.x = math.Min(p.r, x+m.pitch-m.gap())
		}
	}
	e.desc = m.describe(p, e)
}

// sum returns the sum of the values drawn, which overflows no float64.
func (m *units) sum() float64 {
	t := 0.0
	for _, s := range m.series {
		for _, y := range s.y {
			if validSize(y) {
				t += y
			}
		}
	}
	return t
}

// gap is the space between two icons.
func (g unitGrid) gap() float64 {
	return math.Min(math.Max(1, math.Round(g.pitch/6)), g.pitch/3)
}

// at returns the left top corner of icon k of the n in row i, whose lines
// stand together in the middle of the row.
func (m *units) at(p *plan, i, n, k int) (x, y float64) {
	lines := (n + m.line - 1) / m.line
	col := k % m.line
	x = p.l + float64(float64(col)*m.pitch) + float64(float64(col/10)*m.pitch/2)
	y = p.bandCenter(i) + m.gap()/2 + float64((float64(k/m.line)-float64(lines)/2)*m.pitch)
	return x, y
}

// draw writes series j, one path per category: a subpath per icon, or an
// empty path where the value is none, so that a morph finds each path in
// its place.
func (m *units) draw(p *plan, j int, w *svg.Writer) {
	size := m.pitch - m.gap()
	for i := range p.cats {
		before, n, all := 0, 0, 0
		for k, s := range m.series {
			c := int(m.icons(s.y[i]))
			switch {
			case k < j:
				before += c
			case k == j:
				n = c
			}
			all += c
		}
		var d svg.Path
		for k := range n {
			x, y := m.at(p, i, all, before+k)
			m.Icon.outline(&d, x, y, size)
		}
		w.Open("path", svg.A("class", "hp-units"), svg.A("d", d.String()), svg.A("fill", "currentColor"))
		w.Elem("title", p.catTitle(i, j))
		w.Close("path")
	}
}

// outline appends the icon to d, in the box of size px at (x, y): one
// closed subpath, by the same commands at any size.
func (c Icon) outline(d *svg.Path, x, y, size float64) {
	at := func(u float64) float64 { return float64(u * size) }
	switch c {
	case IconSquare:
		r := at(0.15)
		d.M(x+r, y).H(x+size-r).A(r, r, 0, false, true, x+size, y+r).
			V(y+size-r).A(r, r, 0, false, true, x+size-r, y+size).
			H(x+r).A(r, r, 0, false, true, x, y+size-r).
			V(y+r).A(r, r, 0, false, true, x+r, y).Z()
	case IconPerson:
		// The head is a circle of radius 0.22 about (0.5, 0.22), open where
		// it meets a neck 0.2 wide; the shoulders' corners have radius 0.24.
		head, r, top := at(0.22), at(0.24), y+at(0.48)
		d.M(x+at(0.4), y+at(0.416)).A(head, head, 0, true, true, x+at(0.6), y+at(0.416)).
			V(top).H(x+at(0.88)-r).A(r, r, 0, false, true, x+at(0.88), top+r).
			V(y+size).H(x+at(0.12)).V(top+r).A(r, r, 0, false, true, x+at(0.12)+r, top).
			H(x + at(0.4)).Z()
	default:
		r, mid := size/2, y+size/2
		d.M(x, mid).A(r, r, 0, true, true, x+size, mid).A(r, r, 0, true, true, x, mid).Z()
	}
}

// describe returns the chart's description, which says what an icon stands
// for and that values are rounded to icons, where any is.
func (m *units) describe(p *plan, e *elChart) string {
	var b strings.Builder
	b.WriteString("Unit chart" + seriesPhrase(m.series, e.groups))
	if n := len(p.cats); n == 1 {
		b.WriteString(", over 1 category: " + p.cats[0])
	} else if n > 1 {
		b.WriteString(", over " + strconv.Itoa(n) + " categories from " + p.cats[0] + " to " + p.cats[n-1])
	}
	b.WriteString(".")
	if e.empty {
		return b.String() + " No data."
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	bad, small, rounded := 0, 0, false
	for _, s := range m.series {
		for _, y := range s.y {
			if !validSize(y) {
				bad++
				continue
			}
			lo, hi = math.Min(lo, y), math.Max(hi, y)
			n := m.icons(y)
			if math.Abs(float64(n*m.per)-y) > 1e-9*y {
				rounded = true
			}
			if n == 0 && y > 0 {
				small++
			}
		}
	}
	b.WriteString(" Each icon is " + m.perText(p))
	if m.per != m.asked {
		b.WriteString(", raised from " + strings.TrimSuffix((&units{per: m.asked}).perText(p), p.yUnit) + " so that the icons fit")
	}
	if rounded {
		b.WriteString("; counts are rounded to the nearest icon")
	}
	b.WriteString("." + p.describeValues(lo, hi) + ".")
	if small > 0 {
		b.WriteString(" " + plural(int64(small), "value") + " too small for an icon.")
	}
	if bad > 0 {
		b.WriteString(" " + plural(int64(bad), "value") + " missing.")
	}
	return b.String()
}

// decorate draws nothing: a unit chart has no guides and no labels but its
// rows'.
func (m *units) decorate(*plan, *elChart, *svg.Writer, *svg.Writer) {}
