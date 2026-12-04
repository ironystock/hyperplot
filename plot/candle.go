package plot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ironystock/hyperplot/internal/svg"
)

const (
	// candleShare is the share of the smallest gap between plotted
	// candles that a body takes on a time or linear x axis.
	candleShare = 0.6
	// minCandleBody is the narrowest body drawn as a candlestick. Below
	// it a hollow body has no readable interior, so every candle of the
	// chart is drawn as an OHLC bar.
	minCandleBody = 5
	// ohlcTick is the length of an OHLC bar's open and close ticks.
	ohlcTick = 3
)

// candleWhy is why a candle is not drawn.
type candleWhy int

const (
	candleDrawn    candleWhy = iota
	candleNoData             // a missing price or x value
	candleDisorder           // a high below the open or close, or a low above them
)

// candleState says whether candle i of s can be drawn: every price valid
// and in order (Low ≤ min(Open, Close), High ≥ max(Open, Close)), and its
// x plottable. Prices out of order cannot be drawn and are missing
// (docs/design/new-marks.md §4.13); the description counts them.
func (s *series) candleState(i int) candleWhy {
	o, h, l, c := s.open[i], s.high[i], s.low[i], s.y[i]
	if _, ok := keyOf(s.x, i); !ok || !valid(o) || !valid(h) || !valid(l) || !valid(c) {
		return candleNoData
	}
	if h < math.Max(o, c) || l > math.Min(o, c) {
		return candleDisorder
	}
	return candleDrawn
}

// candleEdges fills a Candle's edges: from its low to its high where the
// candle is drawn, NaN elsewhere, so that the y domain is the extent of
// the lows and highs. Chart.Stack does not apply.
func candleEdges(s *series) {
	n := len(s.y)
	s.lo, s.hi = make([]float64, n), make([]float64, n)
	nan := math.NaN()
	for i := range n {
		s.lo[i], s.hi[i] = nan, nan
		if s.candleState(i) == candleDrawn {
			s.lo[i], s.hi[i] = s.low[i], s.high[i]
		}
	}
}

// checkCandle checks a Candle's input: one open, high, low and close per
// x value, and each x value at most once.
func (s *series) checkCandle(n int, desc func() string) error {
	if s.x == nil && (len(s.open) > 0 || len(s.high) > 0 || len(s.low) > 0 || len(s.y) > 0) {
		return fmt.Errorf("hyperplot: %s: X is nil but the prices have values", desc())
	}
	for _, f := range []struct {
		name string
		v    []float64
	}{{"Open", s.open}, {"High", s.high}, {"Low", s.low}, {"Close", s.y}} {
		if len(f.v) != n {
			return fmt.Errorf("hyperplot: %s: %s has %d values but X has %d", desc(), f.name, len(f.v), n)
		}
	}
	if cats, ok := s.x.(Categories); ok {
		seen := make(map[string]bool, len(cats))
		for _, c := range cats {
			if seen[c] {
				return fmt.Errorf("hyperplot: %s: category %q appears more than once", desc(), c)
			}
			seen[c] = true
		}
		return nil
	}
	seen := make(map[xkey]bool, n)
	for i := range n {
		k, ok := keyOf(s.x, i)
		if !ok {
			continue // a missing x value draws no candle
		}
		if seen[k] {
			kind := xLinear
			if _, ok := s.x.(Times); ok {
				kind = xTime
			}
			return fmt.Errorf("hyperplot: %s: x value %s appears more than once", desc(), k.rowKey(kind))
		}
		seen[k] = true
	}
	return nil
}

// Part labels of a candle's value (docs/design/new-marks.md §4.2).
var candleParts = []string{"Open", "High", "Low", "Close", "Change"}

// candleParts fills out (one entry per candleParts) with the parts of
// candle i: the four prices and the signed change from open to close.
// A candle that is not drawn has no parts.
func (p *plan) candleParts(s *series, i int, out []string) {
	if s.candleState(i) != candleDrawn {
		return
	}
	out[0], out[1], out[2], out[3] = p.yValue(s.open[i]), p.yValue(s.high[i]), p.yValue(s.low[i]), p.yValue(s.y[i])
	out[4] = p.signedValue(s.y[i] - s.open[i])
}

// candleClass returns a candle's direction class: one that closes at or
// above its open is drawn hollow, one that closes below filled, so that
// direction never depends on hue (docs/design/new-marks.md §4.11).
func (s *series) candleClass(i int) string {
	if s.y[i] < s.open[i] {
		return "hp-down"
	}
	return "hp-up"
}

// xGap is a span of time held exactly, in whole seconds and nanoseconds
// (0 ≤ ns < 1e9): a time.Duration stops at about 292 years, and a time
// axis may span years 1 to 9999.
type xGap struct{ sec, ns int64 }

// gapBetween returns the span from a to b, b not before a.
func gapBetween(a, b time.Time) xGap {
	sec, ns := b.Unix()-a.Unix(), int64(b.Nanosecond()-a.Nanosecond())
	if ns < 0 {
		sec, ns = sec-1, ns+1e9
	}
	return xGap{sec, ns}
}

func (g xGap) less(h xGap) bool { return g.sec < h.sec || g.sec == h.sec && g.ns < h.ns }

// half returns half of g, rounded down to the nanosecond.
func (g xGap) half() xGap { return xGap{g.sec / 2, (g.sec%2*1e9 + g.ns) / 2} }

// Bounds of a widened time domain: the years a time x value may have.
var (
	minDomainTime = time.Date(1, time.January, 1, 0, 0, 0, 0, time.UTC)
	maxDomainTime = time.Date(9999, time.December, 31, 23, 59, 59, 999999999, time.UTC)
)

// before returns g before t, no earlier than year 1 (UTC).
func (g xGap) before(t time.Time) time.Time {
	if g == (xGap{}) {
		return t
	}
	u := time.Unix(t.Unix()-g.sec, int64(t.Nanosecond())-g.ns)
	if u.Before(minDomainTime) {
		u = minDomainTime
	}
	return u.In(t.Location())
}

// after returns g after t, no later than year 9999 (UTC).
func (g xGap) after(t time.Time) time.Time {
	if g == (xGap{}) {
		return t
	}
	u := time.Unix(t.Unix()+g.sec, int64(t.Nanosecond())+g.ns)
	if u.After(maxDomainTime) {
		u = maxDomainTime
	}
	return u.In(t.Location())
}

// candlePad returns how far an automatic x domain is widened on each
// side so that a Candle's first and last bodies are whole: half the
// smallest gap between the x values of its drawn candles, in data units
// on a linear axis (xPad) or exactly on a time axis (tPad). Bodies are
// 0.6 of that gap wide, so half of it holds half a body and some air.
//
// A time domain is the x values' extent (every series, every x value,
// drawn or not) widened by tPad on each side, within years 1 to 9999. A
// linear domain is first made nice as usual, then widened only where it
// does not already reach xPad past the extent (see setXScale), so that
// the rounding is not done twice. It is zero without a Candle, on
// Categories, or with fewer than two drawn candles: a single candle has
// no gap, and its domain is widened as any single value is. A fixed
// X.Domain or X.TimeDomain is used as given, so a live window that
// slides keeps exactly the span it asks for.
func (p *plan) candlePad() (xPad float64, tPad xGap) {
	for _, s := range p.series {
		if s.kind != kindCandle {
			continue
		}
		switch x := s.x.(type) {
		case Floats:
			var xs []float64
			for i, v := range x {
				if s.candleState(i) == candleDrawn {
					xs = append(xs, v)
				}
			}
			slices.Sort(xs)
			gap := math.Inf(1)
			for i := 1; i < len(xs); i++ {
				gap = math.Min(gap, xs[i]-xs[i-1]) // > 0: an x value appears once
			}
			if len(xs) > 1 {
				xPad = gap / 2
			}
		case Times:
			var ts []time.Time
			for i, t := range x {
				if s.candleState(i) == candleDrawn {
					ts = append(ts, t)
				}
			}
			slices.SortFunc(ts, time.Time.Compare)
			for i := 1; i < len(ts); i++ {
				if g := gapBetween(ts[i-1], ts[i]); i == 1 || g.less(tPad) {
					tPad = g
				}
			}
			tPad = tPad.half()
		}
		return xPad, tPad // a chart holds one Candle
	}
	return 0, xGap{}
}

// candleLegend returns a Candle's legend: its encoding, as a waterfall's
// legend gives it, not its name, which the title and tooltips carry: a
// hollow key in the series color for a candle that closed up and a
// filled one for a candle that closed down. In the OHLC form the bars
// carry direction by their ticks; the keys still name the classes.
func (s *series) candleLegend() []legendEntry {
	slot := "hp-s" + strconv.Itoa(s.slot)
	return []legendEntry{
		{class: slot + " hp-up", extra: s.css, label: "Up", key: keyHollow},
		{class: slot + " hp-down", extra: s.css, label: "Down", key: keySwatch},
	}
}

// candleWidth returns the width of a Candle's bodies, and whether the
// chart draws its candles as OHLC bars instead: on Categories the bar
// thickness of one series in a band; on a time or linear axis 0.6 times
// the smallest gap between plotted candles (overscan candles included,
// so the width holds as a window slides), at most Chart.BarWidth; a
// single candle takes BarWidth. Bodies narrower than 5 px become OHLC
// bars, all of them.
//
// The gaps are measured in data units and scaled to pixels, not taken
// from the drawn positions, which are clamped: two candles far outside a
// fixed domain would otherwise share a clamped position and make every
// body zero wide.
func (p *plan) candleWidth(s *series) (w float64, ohlc bool) {
	if p.xk == xBand {
		_, w = p.groupGeometry(0, 1)
		return w, w < minCandleBody
	}
	var d0, d1 float64 // the x domain, in the units of at
	var at func(i int) float64
	switch x := s.x.(type) {
	case Times:
		d0, d1 = 0, p.x.ms[1]-p.x.ms[0]
		at = func(i int) float64 { return msSince(p.x.ms[0], x[i]) }
	case Floats:
		if p.x.lin != nil {
			d := p.x.lin.Domain()
			d0, d1 = d[0], d[1]
		}
		at = func(i int) float64 { return x[i] }
	}
	w = math.Min(p.barW, candleShare*(p.r-p.l))
	var xs []float64
	for i := range s.y {
		if at != nil && !math.IsNaN(s.pyHi[i]) {
			xs = append(xs, at(i))
		}
	}
	if span := math.Abs(d1 - d0); len(xs) > 1 && span > 0 {
		slices.Sort(xs)
		gap := math.Inf(1)
		for i := 1; i < len(xs); i++ {
			gap = math.Min(gap, xs[i]-xs[i-1])
		}
		// gap/span first: both may be beyond ±1e300, their ratio is not.
		w = math.Min(w, candleShare*(gap/span)*(p.r-p.l))
	}
	return w, w < minCandleBody
}

// candlePath returns a candlestick: the upper wick, the body and the lower
// wick, so that the wick never crosses a hollow body. A doji has a body of
// zero height. The commands are always the same, so that CSS and the
// tween can interpolate "d" between updates.
func candlePath(cx, w, yHigh, yLow, yOpen, yClose float64) string {
	top, bot := math.Min(yOpen, yClose), math.Max(yOpen, yClose)
	x0, x1 := cx-w/2, cx+w/2
	var d svg.Path
	d.M(cx, yHigh).V(top).
		M(x0, top).H(x1).V(bot).H(x0).Z().
		M(cx, bot).V(yLow)
	return d.String()
}

// ohlcPath returns an OHLC bar: the wick from high to low, a tick left at
// the open and a tick right at the close, which give the direction by
// position. The commands are always the same.
func ohlcPath(cx, yHigh, yLow, yOpen, yClose float64) string {
	var d svg.Path
	d.M(cx, yHigh).V(yLow).
		M(cx-ohlcTick, yOpen).H(cx).
		M(cx, yClose).H(cx + ohlcTick)
	return d.String()
}

// writeCandles draws a Candle: per drawn candle one path, a candlestick or
// (when the bodies are too narrow) an OHLC bar, ided like a bar by the
// series and the x value's key (spec/spec.md §4.1). Presentation
// fallbacks: a rising candle hollow, a falling one filled, an OHLC bar
// stroked.
func (p *plan) writeCandles(w *svg.Writer, s *series) {
	width, ohlc := p.candleWidth(s)
	// On a time or linear axis the key set is the candle's x values in
	// data order (spec/spec.md §4.1), drawn or not, so that a candle's id
	// does not depend on which others are drawn.
	seen := map[string]bool{}
	for i := range s.y {
		var xk string
		if p.xk == xBand {
			cats, _ := s.x.(Categories) // always Categories on a band axis
			xk = p.catKey[p.catIdx[cats[i]]]
		} else if k, ok := keyOf(s.x, i); ok {
			xk = uniqueKey(k.rowKey(p.xk), seen)
		}
		if math.IsNaN(s.pyHi[i]) {
			continue
		}
		cx := s.px[i]
		yHigh, yLow, yOpen, yClose := s.pyHi[i], s.pyLo[i], p.yPixel(s.open[i]), p.yPixel(s.y[i])
		dir := s.candleClass(i)
		attrs := []svg.Attr{svg.A("id", p.id+"-b-"+s.key+"-"+xk)}
		switch {
		case ohlc:
			attrs = append(attrs, svg.A("class", "hp-candle hp-ohlc "+dir), svg.A("d", ohlcPath(cx, yHigh, yLow, yOpen, yClose)),
				svg.A("fill", "none"), svg.A("stroke", "currentColor"), svg.A("stroke-width", "1.5"))
		case dir == "hp-up":
			attrs = append(attrs, svg.A("class", "hp-candle "+dir), svg.A("d", candlePath(cx, width, yHigh, yLow, yOpen, yClose)),
				svg.A("fill", "none"), svg.A("stroke", "currentColor"), svg.A("stroke-width", "1"))
		default:
			attrs = append(attrs, svg.A("class", "hp-candle "+dir), svg.A("d", candlePath(cx, width, yHigh, yLow, yOpen, yClose)),
				svg.A("fill", "currentColor"), svg.A("stroke", "currentColor"), svg.A("stroke-width", "1"))
		}
		w.Open("path", attrs...)
		w.Elem("title", p.pointTitle(s, i))
		w.Close("path")
	}
}

// describeCandles returns the description's sentences about a Candle: how
// many candles in the x domain closed up and down, and how they are drawn,
// then how many were skipped for prices out of order.
func (p *plan) describeCandles(s *series) string {
	up, down, disorder := 0, 0, 0
	for i := range s.y {
		if _, ok := keyOf(s.x, i); !ok || !p.xInDomain(s, i) {
			continue
		}
		switch s.candleState(i) {
		case candleDisorder:
			disorder++
		case candleDrawn:
			if s.candleClass(i) == "hp-down" {
				down++
			} else {
				up++
			}
		}
	}
	var b strings.Builder
	if up+down > 0 {
		noun := " candles"
		if up == 1 {
			noun = " candle"
		}
		b.WriteString(" " + strconv.Itoa(up) + noun)
		if _, ohlc := p.candleWidth(s); ohlc {
			b.WriteString(" closed up and " + strconv.Itoa(down) + " down, drawn as OHLC bars.")
		} else {
			b.WriteString(" closed up (hollow) and " + strconv.Itoa(down) + " down (filled).")
		}
	}
	switch disorder {
	case 0:
	case 1:
		b.WriteString(" 1 candle is out of order and not shown.")
	default:
		b.WriteString(" " + strconv.Itoa(disorder) + " candles are out of order and not shown.")
	}
	return b.String()
}
