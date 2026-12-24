package plot

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/ironystock/hyperplot/internal/svg"
)

// The tooltip payload is JSON with the shapes in docs/DESIGN.md. It is
// encoded by hand (see tipsjson.go) rather than with encoding/json, which
// spends most of its time in reflection on these small, fixed shapes;
// tests check the encoding against encoding/json byte for byte.

// tipEntry is one series' [slot, name, value] entry in a tooltip row, or
// [slot, name, value, key] in modes x and band (and in the rows of a
// horizontal chart, which are a band's) when key, the point key of
// the series' plotted point at the row's x (Bar.Keys, Waterfall.Keys,
// Dot.Keys), is not "" (spec/spec.md §3.5).
type tipEntry struct {
	slot        int
	name, value string
	key         string
}

// tipRow is one tooltip: a heading, the key of its x value
// (spec/spec.md §4.3), one entry per series (in modes x and band, less
// any Dot with OmitMissing that has no point there, and each with its
// point key, see entries) and, in mode xy, the point's key from Dot.Keys
// ("" for none: the row then has no "p"; its entry has no key).
type tipRow struct {
	t, k string
	v    []tipEntry
	p    string
	ky   string // the second key, mode el only; "" for none (no field)
}

// tipsAxis is the payload for modes "x" and "band".
type tipsAxis struct {
	mode        string
	xs          []float64
	bw          float64
	top, bottom float64
	rows        []tipRow
}

// tipsXY is the payload for mode "xy". ko is the keyboard order
// (Chart.KeyOrder) when it is "y" or "y-desc", and "" (no field) for left
// to right.
type tipsXY struct {
	ko   string
	pts  [][2]float64
	rows []tipRow
}

// r2 rounds a coordinate to two decimals, like svg.Num.
func r2(v float64) float64 {
	v = math.Round(v*100) / 100
	if v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

// tipMode returns the hover mode (spec/spec.md §3.5): "band" for charts
// with bars, a waterfall, boxes, bullets, dumbbells, diverging bars or a candle over Categories, "xy" for
// charts with only dots and cells, "el" for marks drawn without scales (a
// Pie, a Funnel, Treemaps, a Gauge, a Heatmap, Radars, Units) and for a
// horizontal chart, whose rows run down it, and "x" otherwise (lines, areas, bins, and a candle over time or
// linear x).
func (p *plan) tipMode() string {
	if p.el != nil || p.turn {
		return "el"
	}
	if p.has(kindBar, kindWaterfall, kindBox, kindBullet, kindDumbbell, kindDiverging) || p.has(kindCandle) && p.xk == xBand {
		return "band"
	}
	if len(p.series) > 0 && !p.has(kindLine, kindArea, kindCandle, kindBins) {
		return "xy"
	}
	return "x"
}

func (p *plan) writeHover(w *svg.Writer) {
	w.Open("g", svg.A("class", "hp-hover"), svg.A("aria-hidden", "true"))
	if !p.turn { // mode el has no x to draw one at
		w.Void("line", svg.A("class", "hp-crosshair"), svg.A("visibility", "hidden"),
			svg.N("x1", p.l), svg.N("x2", p.l), svg.N("y1", p.t), svg.N("y2", p.b),
			svg.A("stroke", "currentColor"), svg.A("stroke-opacity", "0.4"))
	}
	w.Open("metadata", svg.A("class", "hp-tips"))
	// The JSON escapes <, > and &, and holds no other characters that
	// XML text must escape, so it can be written raw.
	w.RawBytes(p.tipsJSON(nil))
	w.Close("metadata")
	w.Close("g")
}

// tipsJSON appends the tooltip payload as JSON.
func (p *plan) tipsJSON(dst []byte) []byte {
	switch p.tipMode() {
	case "band":
		return p.tipsBand().appendJSON(dst)
	case "xy":
		return p.tipsXY().appendJSON(dst)
	case "el":
		return p.tipsRows().appendJSON(dst)
	}
	return p.tipsX().appendJSON(dst)
}

// entries returns one entry per series, with the value of its point at x
// key k, or "–" when a series has none there. A series with several
// points at k (a scatter of repeated observations) lists every value, in
// data order, joined by ", ", so tooltips and the table show all the data
// the chart draws; repeated bubbles join each part's values instead (see
// partsAt), and the values of a Dot with ValueFormat leave out each that
// is "" (all of them "" give ""). A labeled Dot's labels at k follow its series name
// ("deploys · v2.1 rollout"), so the tooltip and keyboard reading carry
// them in charts where the heading is the x value. With omit, a Dot with
// OmitMissing that has no plotted point at k has no entry, so the entries
// are a subsequence of the series, in series order, and no longer line up
// with p.series by index: the tooltip rows of modes x and band pass omit,
// and the table, which zips entries with series, does not. A Bins reads the
// interval that holds k, so that the row of a line's point away from an
// interval's center does not say "–" over a drawn bar.
//
// An entry's key is the point key of the series' plotted point at k (see
// pointKey), or, for several points at k, the one non-empty key they
// share: "" when none has a key or two keys differ. A series with no
// plotted point at k has none. The table ignores keys.
func (p *plan) entries(idx []pointIdx, k xkey, omit bool) []tipEntry {
	v := make([]tipEntry, 0, len(p.series))
	for _, s := range p.series {
		val, name, key := missing, tipName(s.label), ""
		i := idx[s.index].at(k)
		if i < 0 && s.edges != nil {
			i = s.binAt(k)
		}
		if i < 0 && omit && s.omitMissing {
			continue
		}
		if i >= 0 {
			val = p.pointValue(s, i)
			labels := s.pointLabels(i, nil)
			key = s.pointKey(i)
			keys := pointKeys{key: key}
			if j := idx[s.index].after(i); j >= 0 && s.partLabels() != nil {
				// Repeated bubbles: the parts of every point, part by
				// part, as the table's part cells hold them.
				val = joinParts(s.partLabels(), p.partsAt(s, idx[s.index], i))
				for ; j >= 0; j = idx[s.index].after(j) {
					labels = s.pointLabels(j, labels)
					keys.add(s.pointKey(j))
				}
				key = keys.shared()
			} else if j >= 0 {
				vals := []string{val}
				for ; j >= 0; j = idx[s.index].after(j) {
					vals = append(vals, p.pointValue(s, j))
					labels = s.pointLabels(j, labels)
					keys.add(s.pointKey(j))
				}
				key = keys.shared()
				if s.valueFmt != nil {
					// Points that show no value add none to the row.
					vals = slices.DeleteFunc(vals, func(v string) bool { return v == "" })
				}
				val = strings.Join(vals, ", ")
			}
			if len(labels) > 0 {
				name += " · " + strings.Join(labels, ", ")
			}
		}
		v = append(v, tipEntry{s.slot, name, val, key})
	}
	return v
}

// pointKeys merges the point keys of several points of one series at one
// x value: they share a key when every non-empty one is the same.
type pointKeys struct {
	key      string // the first non-empty key, or ""
	conflict bool   // two non-empty keys differ
}

// add merges the key of one more point.
func (pk *pointKeys) add(k string) {
	switch {
	case k == "" || k == pk.key:
	case pk.key == "":
		pk.key = k
	default:
		pk.conflict = true
	}
}

// shared returns the key the points share, or "" when two differ.
func (pk pointKeys) shared() string {
	if pk.conflict {
		return ""
	}
	return pk.key
}

// pointLabels appends point i's Dot label to dst when it has one.
func (s *series) pointLabels(i int, dst []string) []string {
	if i < len(s.labels) && s.labels[i] != "" {
		dst = append(dst, s.labels[i])
	}
	return dst
}

// maxTipName is the length in runes past which a series name is
// shortened where it repeats once per point (tooltip rows and the <title>
// of each bar and dot), so output grows with the number of points, not
// with points × name length. The legend, the table header and the
// description still carry the full name once.
const maxTipName = 100

// tipName returns name, shortened with an ellipsis to maxTipName runes.
func tipName(name string) string { return shorten(name, maxTipName) }

// pointIdx locates a series' plotted points by x key.
type pointIdx struct {
	first map[xkey]int // the first plotted point at each x key
	// next[i] is the next plotted point after i with the same x key, or
	// -1. It is nil when no key repeats, the usual case.
	next []int
}

// at returns the index of the first plotted point at k, or -1.
func (pi pointIdx) at(k xkey) int {
	if i, ok := pi.first[k]; ok {
		return i
	}
	return -1
}

// after returns the index of the next plotted point with the same x key
// as point i, or -1.
func (pi pointIdx) after(i int) int {
	if pi.next == nil {
		return -1
	}
	return pi.next[i]
}

// pointIndex indexes each series' plotted points by x key.
func (p *plan) pointIndex() []pointIdx {
	out := make([]pointIdx, len(p.series))
	for si, s := range p.series {
		m := make(map[xkey]int, len(s.y))
		var next []int
		var tail map[xkey]int // the last point seen at each repeated key
		for i := range s.y {
			if math.IsNaN(s.hi[i]) && !s.hasTarget(i) {
				continue // a Bullet's target reads without a value
			}
			k, ok := keyOf(s.x, i)
			if !ok {
				continue
			}
			first, dup := m[k]
			if !dup {
				m[k] = i
				continue
			}
			if next == nil {
				next = make([]int, len(s.y))
				for j := range next {
					next[j] = -1
				}
				tail = make(map[xkey]int)
			}
			prev, ok := tail[k]
			if !ok {
				prev = first
			}
			next[prev] = i
			tail[k] = i
		}
		out[si] = pointIdx{m, next}
	}
	return out
}

func (p *plan) tipsBand() tipsAxis {
	t := tipsAxis{
		mode: "band", xs: make([]float64, len(p.cats)), bw: r2(p.x.band.Step()),
		top: r2(p.t), bottom: r2(p.b), rows: make([]tipRow, len(p.cats)),
	}
	idx := p.pointIndex()
	heads := p.bandHeadings()
	for ci, cat := range p.cats {
		t.xs[ci] = r2(p.bandCenter(ci))
		head := cat
		if h := heads[cat]; h != "" {
			head = h
		}
		t.rows[ci] = tipRow{t: head, k: cat, v: p.entries(idx, xkey{s: cat}, true)}
	}
	return t
}

// bandHeadings returns the heading Waterfall.Headings gives each category
// that has one, or nil when no mark has headings. When several marks give
// a category a heading, the first non-empty one in mark order wins. A
// skipped step keeps its heading: its band still has a row.
func (p *plan) bandHeadings() map[string]string {
	var heads map[string]string
	for _, s := range p.series {
		if s.headings == nil {
			continue
		}
		cats, _ := s.x.(Categories) // a Waterfall's X is Categories
		for i, h := range s.headings {
			if h == "" || i >= len(cats) {
				continue
			}
			if heads == nil {
				heads = make(map[string]string)
			}
			if _, ok := heads[cats[i]]; !ok {
				heads[cats[i]] = h
			}
		}
	}
	return heads
}

// xcol is one distinct x value that has at least one plotted point, or
// the center of a Bins' interval.
type xcol struct {
	k  xkey
	s  *series // first series with a point here, for formatting x
	i  int     // that point's index in s
	px float64
}

// xColumns returns the distinct plotted x values in axis order. Points
// outside the x domain (the overscan point of a sliding window) are drawn,
// clipped, but have no column: the pointer, which has no horizontal bound
// in mode x, could otherwise land on data that is not visible
// (spec/spec.md §3.5). An interval of a Bins has a column even where every
// value is missing, so that the pointer over it does not read its
// neighbor's; its column is formatted by the Bins, so an interval's heading
// is its range, whatever other mark has a point at its center.
func (p *plan) xColumns(idx []pointIdx) []xcol {
	n := 0
	for _, s := range p.series {
		n = max(n, len(s.y)) // series usually share x values
	}
	cols := make([]xcol, 0, n)
	seen := make(map[xkey]bool, n)
	if s := p.firstBins(); s != nil {
		for i := range s.y {
			if p.xInDomain(s, i) {
				k, _ := keyOf(s.x, i)
				seen[k] = true
				cols = append(cols, xcol{k, s, i, s.px[i]})
			}
		}
	}
	for si, s := range p.series {
		for i := range s.y {
			if math.IsNaN(s.hi[i]) || !p.xInDomain(s, i) {
				continue
			}
			k, _ := keyOf(s.x, i)
			if !seen[k] && idx[si].at(k) == i {
				seen[k] = true
				cols = append(cols, xcol{k, s, i, s.px[i]})
			}
		}
	}
	slices.SortStableFunc(cols, func(a, b xcol) int {
		switch p.xk {
		case xTime:
			return cmp.Or(cmp.Compare(a.k.t, b.k.t), cmp.Compare(a.k.n, b.k.n))
		case xBand:
			return cmp.Compare(p.catIdx[a.k.s], p.catIdx[b.k.s])
		}
		return cmp.Compare(a.k.f, b.k.f)
	})
	return cols
}

func (p *plan) tipsX() tipsAxis {
	idx := p.pointIndex()
	cols := p.xColumns(idx)
	t := tipsAxis{mode: "x", xs: make([]float64, len(cols)), top: r2(p.t), bottom: r2(p.b), rows: make([]tipRow, len(cols))}
	for ci, c := range cols {
		t.xs[ci] = r2(c.px)
		t.rows[ci] = tipRow{t: p.xValue(c.s, c.i), k: c.k.rowKey(p.xk), v: p.entries(idx, c.k, true)}
	}
	return t
}

func (p *plan) tipsXY() tipsXY {
	var t tipsXY
	if o := p.c.KeyOrder; o != "x" {
		t.ko = o // "", "y" or "y-desc": newPlan checked it
	}
	for _, s := range p.series {
		for i := range s.y {
			k, ok := keyOf(s.x, i)
			if math.IsNaN(s.pyHi[i]) || !ok || !p.xInDomain(s, i) {
				continue
			}
			// A label heads the row, followed by the x value, which is
			// half of what a scatter point says (see pointHead).
			head := p.pointHead(s, i)
			// A cell's entry shows no color key (slot 0): the ramp, not
			// the slot, colors it (ADR 0008).
			slot := s.slot
			if s.kind == kindCells {
				slot = 0
			}
			t.pts = append(t.pts, [2]float64{r2(s.px[i]), r2(s.pyHi[i])})
			// The point's own key, which the client sends as hp-key.
			t.rows = append(t.rows, tipRow{t: head, k: k.rowKey(p.xk), v: []tipEntry{{slot, tipName(s.label), p.pointValue(s, i), ""}}, p: s.pointKey(i)})
		}
	}
	return t
}
