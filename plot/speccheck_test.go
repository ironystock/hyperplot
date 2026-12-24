package plot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// This file checks the MUST requirements of spec/spec.md that hold for
// every chart, whatever its data: the root contract (§3.2), the required
// descendants and the no-transform rule (§3.3), the hover metadata (§3.5),
// text safety and no external references (§3.6), the table (§3.8),
// identity (§4.1), the geometry attributes (§4.2) and row keys (§4.3).
// TestConformance runs it on the fixtures, TestGoldensMeetSpec on every
// golden chart, and FuzzRender on every chart it renders, so the reference
// server meets the spec for arbitrary input, not only for the fixtures.

const svgNS = "http://www.w3.org/2000/svg"

var (
	chartIDRe = regexp.MustCompile(`^[A-Za-z0-9_:.-]+$`)
	viewBoxRe = regexp.MustCompile(`^0 0 (\S+) (\S+)$`)
	slotRe    = regexp.MustCompile(`^hp-s([0-9]+)$`)
	// symbolRe matches the d of a dot drawn as a symbol (§3.3), and
	// captures the numbers of its opening M{cx},{cy}H{cx}V{cy}. The
	// checker of spec/hpcheck/hpcheck.py builds the same expression.
	symbolRe = func() *regexp.Regexp {
		const ws, num = `[ \t\n]*`, `-?[0-9]+(?:\.[0-9]+)?`
		const sep = `(?:[ \t\n]*,[ \t\n]*|[ \t\n]+)`
		const pt = ws + num + sep + num + ws
		const corners = `M` + pt + `(?:L` + pt + `){2,}Z` + ws
		return regexp.MustCompile(`^` + ws + `M` + ws + `(` + num + `)` + sep + `(` + num + `)` + ws +
			`H` + ws + `(` + num + `)` + ws + `V` + ws + `(` + num + `)` + ws + `(?:` + corners + `)+$`)
	}()
)

// wireTipsPayload is the hover metadata, decoded loosely enough to report
// what is wrong with it.
type wireTipsPayload struct {
	Mode   string          `json:"mode"`
	Ko     json.RawMessage `json:"ko"`
	Xs     []float64       `json:"xs"`
	Bw     *float64        `json:"bw"`
	Top    *float64        `json:"top"`
	Bottom *float64        `json:"bottom"`
	Pts    [][]float64     `json:"pts"`
	Rows   []wireTipsRow   `json:"rows"`
	Cols   json.RawMessage `json:"cols"`
	// grid is cols, set by checkGrid when the rows are whole grid rows of
	// it, and 0 otherwise.
	grid int
}

type wireTipsRow struct {
	T  *string             `json:"t"`
	K  *string             `json:"k"`
	KY json.RawMessage     `json:"ky"`
	P  json.RawMessage     `json:"p"`
	V  [][]json.RawMessage `json:"v"`
	// band is set by checkEl for a row in mode el that is read as a band's
	// is: its target, a row band, lies outside every series group.
	band bool
}

// entryLen reports whether a row entry has the length of [slot, name,
// value] or [slot, name, value, key] (§3.5); checkTips checks the key.
func entryLen(e []json.RawMessage) bool { return len(e) == 3 || len(e) == 4 }

// specReport collects violations.
type specReport []string

func (r *specReport) addf(format string, args ...any) { *r = append(*r, fmt.Sprintf(format, args...)) }

// checkSpec checks a rendered chart, and its table when table is not nil,
// against the spec's universal MUSTs. It returns the violations.
func checkSpec(chart, table []byte) specReport {
	var r specReport
	if bytes.IndexByte(chart, '\r') >= 0 {
		r.addf("§3.1: the chart holds a raw CR byte")
	}
	root, err := parseDOM(chart)
	if err != nil {
		r.addf("§3.1: %v", err)
		return r
	}
	id := checkRoot(&r, root)
	checkSafety(&r, root, "chart")
	checkNoTransform(&r, root)

	// Identity (§4.1): unique ids, all in the chart's namespace.
	seen := map[string]bool{}
	root.walk(func(n *xnode) {
		v, ok := n.attr("id")
		if !ok {
			return
		}
		if seen[v] {
			r.addf("§4.1: duplicate id %q", v)
		}
		seen[v] = true
		if n != root && !strings.HasPrefix(v, id+"-") {
			r.addf("§4.1: id %q is not in the chart's {id}-* namespace", v)
		}
	})

	// Series groups (§3.3, §4.1).
	series := query(root, "g.hp-series")
	if len(series) > 8 {
		r.addf("§3.3: %d series groups, at most 8", len(series))
	}
	slots := map[int]bool{}
	// order holds the groups' slots in document order (the reference's
	// series order, unless a series is drawn in g.hp-marks.hp-above,
	// §3.3), when every group has exactly one, and names their
	// data-hp-series; see seriesOrder.
	var order []int
	var names []string
	seriesKeys := map[string]bool{}
	for _, g := range series {
		if g.parent == nil || g.parent.name != "g" || !g.parent.hasClass("hp-marks") {
			r.addf("§3.3: %s is not a child of g.hp-marks", g.path())
		}
		n, slot := 0, 0
		for _, c := range strings.Fields(g.get("class")) {
			if m := slotRe.FindStringSubmatch(c); m != nil {
				s, _ := strconv.Atoi(m[1])
				if s < 1 || s > 8 || slots[s] {
					r.addf("§3.3: %s has slot %d (1 to 8, unique)", g.path(), s)
				}
				slots[s] = true
				slot = s
				n++
			}
		}
		if n != 1 {
			r.addf("§3.3: %s has %d hp-sN classes, want 1", g.path(), n)
		}
		order = append(order, slot)
		names = append(names, g.get("data-hp-series"))
		key, ok := strings.CutPrefix(g.get("id"), id+"-s-")
		if !ok || key == "" {
			r.addf("§4.1: series group id %q is not %s-s-{key}", g.get("id"), id)
		}
		seriesKeys[key] = true
		for _, bar := range query(g, "path.hp-bar") {
			if !strings.HasPrefix(bar.get("id"), id+"-b-"+key+"-") {
				r.addf("§4.1: bar id %q is not %s-b-%s-{catKey}", bar.get("id"), id, key)
			}
		}
		// Boxes and candles are ided like bars, {id}-b-{seriesKey}-{xKey};
		// a box's median is {id}-m-{seriesKey}-{xKey} (§4.1, W3). The
		// xKey's derivation is RECOMMENDED, so only the form is checked.
		// Outliers (circle.hp-outlier) need no id.
		for _, el := range []struct{ sel, what string }{{"path.hp-box", "box"}, {"path.hp-candle", "candle"}} {
			for _, n := range query(g, el.sel) {
				if !strings.HasPrefix(n.get("id"), id+"-b-"+key+"-") {
					r.addf("§4.1: %s id %q is not %s-b-%s-{xKey}", el.what, n.get("id"), id, key)
				}
			}
		}
		for _, med := range query(g, "path.hp-median") {
			if !strings.HasPrefix(med.get("id"), id+"-m-"+key+"-") {
				r.addf("§4.1: median id %q is not %s-m-%s-{xKey}", med.get("id"), id, key)
			}
		}
		// Targets (a bullet's and a gauge's) are {id}-t-{seriesKey}-{xKey}.
		for _, n := range query(g, "path.hp-target") {
			if xk, ok := strings.CutPrefix(n.get("id"), id+"-t-"+key+"-"); !ok || xk == "" {
				r.addf("§4.1: target id %q is not %s-t-%s-{xKey}", n.get("id"), id, key)
			}
		}
	}
	// Connectors (a waterfall's links, a dumbbell chart's) have ids
	// {id}-l-{xKey}.
	links := query(root, "path.hp-link")
	for _, l := range links {
		if key, ok := strings.CutPrefix(l.get("id"), id+"-l-"); !ok || key == "" {
			r.addf("§4.1: link id %q is not %s-l-{xKey}", l.get("id"), id)
		}
	}
	checkDumbbellDots(&r, root, id, links)
	checkSymbolDots(&r, root)
	checkAnnotations(&r, root, id)
	checkRangeGroup(&r, root)
	for _, s := range []string{"circle.hp-focus", "path.hp-focus", "path.hp-halo", "rect.hp-brush", "[data-hp-active]"} {
		if len(query(root, s)) > 0 {
			r.addf("§3.3: the server emitted %s, which only the client writes", s)
		}
	}

	geo := checkGeometry(&r, root)
	tips := checkTips(&r, root, chart, geo, len(series), slots)
	checkBins(&r, root, series, geo, tips)
	if tips.Mode == "el" {
		checkEl(&r, root, id, tips, geo)
	} else {
		checkY(&r, root)
	}

	if table != nil {
		checkTable(&r, table, id, tips, order, names)
	}
	return r
}

// checkRoot checks the root element (§3.2, §3.3) and returns the chart id.
func checkRoot(r *specReport, root *xnode) string {
	if root.name != "svg" {
		r.addf("§3.1: root is <%s>, want <svg>", root.name)
	}
	id := root.get("id")
	if !chartIDRe.MatchString(id) {
		r.addf("§3.2: chart id %q has characters outside [A-Za-z0-9-_:.]", id)
	}
	want := map[string]string{
		"xmlns": svgNS, "role": "img", "tabindex": "0", "data-hp": "1",
		"aria-labelledby": id + "-title", "aria-describedby": id + "-desc",
	}
	for _, k := range []string{"xmlns", "role", "tabindex", "data-hp", "aria-labelledby", "aria-describedby"} {
		if v, ok := root.attr(k); !ok || v != want[k] {
			r.addf("§3.2: root %s = %q, want %q", k, v, want[k])
		}
	}
	if !root.hasClass("hp") {
		r.addf("§3.2: root class %q lacks hp", root.get("class"))
	}
	if m := viewBoxRe.FindStringSubmatch(root.get("viewBox")); m == nil {
		r.addf("§3.2: viewBox %q is not \"0 0 W H\"", root.get("viewBox"))
	} else {
		for _, s := range m[1:] {
			if v, err := strconv.ParseFloat(s, 64); err != nil || !(v > 0) || math.IsInf(v, 0) {
				r.addf("§3.2: viewBox size %q is not a positive number", s)
			}
		}
	}
	for _, a := range []string{"style", "transform"} {
		if _, ok := root.attr(a); ok {
			r.addf("§3.2: root carries %s", a)
		}
	}
	kids := root.elements()
	if len(kids) < 2 || kids[0].name != "title" || kids[0].get("id") != id+"-title" ||
		kids[1].name != "desc" || kids[1].get("id") != id+"-desc" {
		r.addf("§3.3: the first two children are not <title id=%q> and <desc id=%q>", id+"-title", id+"-desc")
	}
	return id
}

// refAttrs are the attributes that load something: href and xlink:href
// (parseDOM keeps only the local name of a prefixed attribute) and src.
// urlAttrs are the presentation attributes that take a url(...) paint
// server, clip, mask, filter or marker. spec/hpcheck/hpcheck.py checks the
// same lists, so the two checkers agree.
var (
	refAttrs = []string{"href", "src"}
	urlAttrs = []string{"clip-path", "fill", "stroke", "mask", "filter", "marker-start", "marker-mid", "marker-end"}
	// urlRe matches url(...) with its target double-quoted, single-quoted
	// or bare (Go's regexp has no backreferences, hence three groups).
	urlRe = regexp.MustCompile(`(?i)url\(\s*(?:"([^"]*)"|'([^']*)'|([^)]*?))\s*\)`)
)

// checkSafety checks §3.6: no script or foreignObject, no style or on*
// attributes and, in a chart, no references to external resources:
// href and src point at an id (#...), and url(...) at an id in the chart.
// A javascript: link counts as external.
func checkSafety(r *specReport, root *xnode, doc string) {
	ids := map[string]bool{}
	root.walk(func(n *xnode) {
		if v, ok := n.attr("id"); ok {
			ids[v] = true
		}
	})
	root.walk(func(n *xnode) {
		if n.name == "script" || n.name == "foreignObject" {
			r.addf("§3.6: %s holds <%s>", doc, n.name)
		}
		for _, a := range n.attrs {
			k, v := a.Name.Local, a.Value
			if k == "style" || strings.HasPrefix(strings.ToLower(k), "on") {
				r.addf("§3.6: %s carries the attribute %s", n.path(), k)
			}
			if doc != "chart" {
				continue
			}
			switch {
			case slices.Contains(refAttrs, k):
				if !strings.HasPrefix(strings.TrimSpace(v), "#") {
					r.addf("§3.6: %s %s=%q refers outside the chart", n.path(), k, v)
				}
			case slices.Contains(urlAttrs, k) && strings.Contains(strings.ToLower(v), "url("):
				refs := urlRe.FindAllStringSubmatch(v, -1)
				if len(refs) == 0 {
					r.addf("§3.6: %s %s=%q is not url(#id)", n.path(), k, v)
				}
				for _, m := range refs {
					ref := m[1] + m[2] + m[3] // only one group matched
					if id, ok := strings.CutPrefix(ref, "#"); !ok || !ids[id] {
						r.addf("§3.6: %s %s=%q does not point at an id in the chart", n.path(), k, v)
					}
				}
			}
		}
	})
}

// checkNoTransform checks the positions rule of §3.3.
func checkNoTransform(r *specReport, root *xnode) {
	check := func(n *xnode) {
		if _, ok := n.attr("transform"); ok {
			r.addf("§3.3: %s carries a transform attribute", n.path())
		}
	}
	check(root)
	for _, s := range []string{"g.hp-marks", "g.hp-annot", "g.hp-ranges", "g.hp-overlay", "g.hp-labels", "g.hp-axis-x", "g.hp-hover"} {
		for _, g := range query(root, s) {
			g.walk(func(n *xnode) {
				check(n)
				if n != g && (n.name == "svg" || n.name == "symbol" || n.name == "use") {
					r.addf("§3.3: %s holds <%s>", g.path(), n.name)
				}
			})
		}
	}
	for _, s := range []string{"rect.hp-band-hl", ".hp-xa"} {
		for _, n := range query(root, s) {
			check(n)
		}
	}
	// The slide moves an hp-xa element by its own position, so no
	// ancestor may offset it either (W13).
	for _, n := range query(root, ".hp-xa") {
		for a := n.parent; a != nil && a != root; a = a.parent {
			if _, ok := a.attr("transform"); ok {
				r.addf("§3.3: %s, an ancestor of the hp-xa element %s, carries a transform attribute", a.path(), n.path())
			}
		}
	}
}

// checkSymbolDots checks the d of every dot drawn as a symbol (§3.3): it
// opens M{cx},{cy}H{cx}V{cy}, by which a client finds the point's center,
// and goes on with closed outlines of absolute M, L and Z, whose corners
// give a client the symbol's reach.
func checkSymbolDots(r *specReport, root *xnode) {
	for _, n := range query(root, "path.hp-dot") {
		m := symbolRe.FindStringSubmatch(n.get("d"))
		if m == nil {
			r.addf("§3.3: %s d %q is not M{cx},{cy}H{cx}V{cy} and an outline of absolute M, L and Z", n.path(), n.get("d"))
			continue
		}
		var v [4]float64
		for i := range v {
			v[i], _ = strconv.ParseFloat(m[i+1], 64)
		}
		if v[2] != v[0] || v[3] != v[1] {
			r.addf("§3.3: %s d %q does not come back to its center in H and V", n.path(), n.get("d"))
		}
	}
}

// checkAnnotations checks the annotations (§3.3, §4.1, W13): g.hp-annot is a
// child of the root, before g.hp-marks, clipped by the plot's clip path;
// every vertical rule (line.hp-rule-x) and shaded range (path.hp-span)
// has an id {id}-a-{key}. Ids are unique like every id, and
// checkNoTransform covers g.hp-annot and the hp-xa elements.
func checkAnnotations(r *specReport, root *xnode, id string) {
	for _, g := range query(root, "g.hp-annot") {
		if g.parent != root {
			r.addf("§3.3: %s is not a child of the root", g.path())
		}
		if v := g.get("clip-path"); v != "url(#"+id+"-clip)" {
			r.addf("§3.3: %s clip-path = %q, want %q", g.path(), v, "url(#"+id+"-clip)")
		}
		if !before(root, g, "g.hp-marks") {
			r.addf("§3.3: %s does not come before g.hp-marks", g.path())
		}
	}
	for _, s := range []string{"line.hp-rule-x", "path.hp-span"} {
		for _, n := range query(root, s) {
			if key, ok := strings.CutPrefix(n.get("id"), id+"-a-"); !ok || key == "" {
				r.addf("§4.1: %s id %q is not %s-a-{key}", s, n.get("id"), id)
			}
		}
	}
	checkOverlay(r, root, id)
	checkAbove(r, root, id)
}

// checkRangeGroup checks g.hp-ranges (§3.3, a bullet's ranges): at most
// one, a child of the root after g.hp-annot and before rect.hp-band-hl and
// g.hp-marks, so that it paints over the grid and the annotations and under
// everything else. checkNoTransform covers its transforms.
func checkRangeGroup(r *specReport, root *xnode) {
	groups := query(root, "g.hp-ranges")
	if len(groups) > 1 {
		r.addf("§3.3: %d g.hp-ranges groups, at most 1", len(groups))
	}
	for _, g := range groups {
		if g.parent != root {
			r.addf("§3.3: %s is not a child of the root", g.path())
		}
		for _, a := range query(root, "g.hp-annot") {
			if before(root, g, "g.hp-annot") {
				r.addf("§3.3: %s comes before %s", g.path(), a.path())
			}
		}
		for _, s := range []string{"rect.hp-band-hl", "g.hp-marks"} {
			if !before(root, g, s) {
				r.addf("§3.3: %s does not come before %s", g.path(), s)
			}
		}
	}
}

// checkOverlay checks g.hp-overlay (§3.3, ADR 0008): a child of the root
// straight after the g.hp-marks without hp-above, carrying the plot's
// clip path, and holding only shapes (path.hp-shape). checkNoTransform
// covers its transforms.
func checkOverlay(r *specReport, root *xnode, id string) {
	for _, g := range query(root, "g.hp-overlay") {
		if g.parent != root {
			r.addf("§3.3: %s is not a child of the root", g.path())
		}
		if v := g.get("clip-path"); v != "url(#"+id+"-clip)" {
			r.addf("§3.3: %s clip-path = %q, want %q", g.path(), v, "url(#"+id+"-clip)")
		}
		var prev *xnode
		if g.parent != nil {
			for _, c := range g.parent.elements() {
				if c == g {
					break
				}
				prev = c
			}
		}
		if prev == nil || prev.name != "g" || !prev.hasClass("hp-marks") || prev.hasClass("hp-above") {
			r.addf("§3.3: %s does not come straight after g.hp-marks", g.path())
		}
		for _, c := range g.elements() {
			if c.name != "path" || !c.hasClass("hp-shape") {
				r.addf("§3.3: %s holds %s, not a path.hp-shape", g.path(), c.path())
			}
		}
	}
}

// checkAbove checks g.hp-marks.hp-above (§3.3, series over the axes and
// rules): at most one, a child of the root whose next element sibling is
// g.hp-labels, after a g.hp-marks without hp-above, carrying the plot's
// clip path, and holding only series groups (g.hp-series), which the
// series checks cover like those of the first g.hp-marks.
// checkNoTransform covers its transforms.
func checkAbove(r *specReport, root *xnode, id string) {
	above := query(root, "g.hp-marks.hp-above")
	if len(above) > 1 {
		r.addf("§3.3: %d g.hp-marks.hp-above groups, at most 1", len(above))
	}
	for _, g := range above {
		if g.parent != root {
			r.addf("§3.3: %s is not a child of the root", g.path())
		}
		if v := g.get("clip-path"); v != "url(#"+id+"-clip)" {
			r.addf("§3.3: %s clip-path = %q, want %q", g.path(), v, "url(#"+id+"-clip)")
		}
		first := false
		var next *xnode
		if g.parent != nil {
			kids := g.parent.elements()
			at := slices.Index(kids, g)
			for _, c := range kids[:at] {
				if c.name == "g" && c.hasClass("hp-marks") && !c.hasClass("hp-above") {
					first = true
				}
			}
			if at+1 < len(kids) {
				next = kids[at+1]
			}
		}
		if !first {
			r.addf("§3.3: %s does not come after a g.hp-marks without hp-above", g.path())
		}
		if next == nil || next.name != "g" || !next.hasClass("hp-labels") {
			r.addf("§3.3: %s does not come straight before g.hp-labels", g.path())
		}
		for _, c := range g.elements() {
			if c.name != "g" || !c.hasClass("hp-series") {
				r.addf("§3.3: %s holds %s, not a g.hp-series", g.path(), c.path())
			}
		}
	}
}

// wireGeometry is the parsed geometry attributes.
type wireGeometry struct {
	ok         bool
	l, t, r, b float64
	xKind      string // "", "time", "linear", "log", "band" or unknown
	x0, x1     float64
}

// canonicalNumber parses s, which must be in the spec's number form.
func canonicalNumber(r *specReport, attr, s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		r.addf("§4.2: %s holds %q, not a finite number", attr, s)
		return 0
	}
	if w := wireNumber(v); w != s {
		r.addf("§1.1: %s holds %q, whose number form is %q", attr, s, w)
	}
	return v
}

func checkGeometry(r *specReport, root *xnode) wireGeometry {
	var g wireGeometry
	plot := strings.Split(root.get("data-hp-plot"), " ")
	if len(plot) != 4 {
		r.addf("§4.2: data-hp-plot %q is not four numbers", root.get("data-hp-plot"))
		return g
	}
	g.l, g.t = canonicalNumber(r, "data-hp-plot", plot[0]), canonicalNumber(r, "data-hp-plot", plot[1])
	g.r, g.b = canonicalNumber(r, "data-hp-plot", plot[2]), canonicalNumber(r, "data-hp-plot", plot[3])
	if !(g.l < g.r && g.t < g.b) {
		r.addf("§4.2: data-hp-plot %q is empty", root.get("data-hp-plot"))
	}
	if x, ok := root.attr("data-hp-x"); ok {
		f := strings.Split(x, " ")
		g.xKind = f[0]
		switch g.xKind {
		case "time", "linear", "log":
			g.x0, g.x1 = checkDomainAttr(r, root, "data-hp-x", f)
		case "band":
			if len(f) != 1 {
				r.addf("§4.2: data-hp-x %q: band has no domain", x)
			}
		default:
			r.addf("§4.2: data-hp-x %q has an unknown kind", x)
		}
	}
	g.ok = true
	return g
}

// checkDomainAttr checks the "kind d0 d1" of a geometry attribute, split
// into f, and returns its domain.
func checkDomainAttr(r *specReport, root *xnode, attr string, f []string) (d0, d1 float64) {
	if len(f) != 3 {
		r.addf("§4.2: %s %q is not \"kind d0 d1\"", attr, root.get(attr))
		return 0, 0
	}
	d0, d1 = canonicalNumber(r, attr, f[1]), canonicalNumber(r, attr, f[2])
	if !(d0 < d1) {
		r.addf("§4.2: %s %q has d0 >= d1", attr, root.get(attr))
	}
	if f[0] == "log" && !(d0 > 0) {
		r.addf("§4.2: %s %q starts at or below zero", attr, root.get(attr))
	}
	return d0, d1
}

// checkY checks data-hp-y (§4.2), which every mode but el has.
func checkY(r *specReport, root *xnode) {
	y := strings.Split(root.get("data-hp-y"), " ")
	if y[0] != "linear" && y[0] != "log" {
		r.addf("§4.2: data-hp-y %q is not linear or log", root.get("data-hp-y"))
	}
	checkDomainAttr(r, root, "data-hp-y", y)
}

// canonicalIndex matches a data-hp-i value: a decimal integer without a
// sign or leading zeros.
var canonicalIndex = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})$`)

// checkEl checks what mode el adds to §3.5 (checkTips has checked the
// payload's shape): no x or y scale (§4.2), and the targets of §3.5.1 with
// their rows' entries, ids (§4.1) and titles (§3.7). It marks the rows of
// row bands (wireTipsRow.band).
func checkEl(r *specReport, root *xnode, id string, tips wireTipsPayload, geo wireGeometry) {
	if geo.xKind != "" && geo.xKind != "band" {
		r.addf("§3.2: mode el with data-hp-x kind %q, want none or band", geo.xKind)
	}
	if v, ok := root.attr("data-hp-y"); ok {
		r.addf("§3.2: mode el with data-hp-y %q", v)
	}
	// holder returns the nearest element at or above n, below top, that ok
	// accepts, or nil.
	holder := func(n *xnode, ok func(*xnode) bool) *xnode {
		for ; n != nil; n = n.parent {
			if ok(n) {
				return n
			}
		}
		return nil
	}
	isTarget := func(n *xnode) bool { _, ok := n.attr("data-hp-i"); return ok }
	targets := map[int]*xnode{}
	for _, n := range query(root, "[data-hp-i]") {
		v := n.get("data-hp-i")
		if holder(n, func(a *xnode) bool { return a.name == "g" && a.hasClass("hp-marks") }) == nil {
			r.addf("§3.5.1: %s has data-hp-i outside g.hp-marks", n.path())
		}
		if holder(n.parent, isTarget) != nil {
			r.addf("§3.5.1: %s lies inside another target", n.path())
		}
		if !canonicalIndex.MatchString(v) {
			r.addf("§3.5.1: %s data-hp-i %q is not a decimal integer", n.path(), v)
			continue
		}
		i, _ := strconv.Atoi(v)
		if i >= len(tips.Rows) {
			r.addf("§3.5.1: %s is the target of row %d, but there are %d rows", n.path(), i, len(tips.Rows))
			continue
		}
		if targets[i] != nil {
			r.addf("§3.5.1: row %d has two targets", i)
		}
		targets[i] = n
		if (n.get("fill") == "none" || n.hasClass("hp-hit") || n.hasClass("hp-nodata")) && n.get("pointer-events") != "all" {
			r.addf(`§3.5.1: %s is not filled and has no pointer-events="all"`, n.path())
		}
		if key, ok := strings.CutPrefix(n.get("id"), id+"-e-"); (!ok || key == "") && !n.hasClass("hp-series") {
			r.addf("§4.1: target id %q is not %s-e-{rowKey}", n.get("id"), id)
		}
		want := xmlChars(rowReading(tips.Rows[i]))
		if k := n.elements(); len(k) == 0 || k[0].name != "title" {
			r.addf("§3.7: %s has no <title> as its first child", n.path())
		} else if got := k[0].text(); got != want {
			r.addf("§3.7: %s is titled %q, but its row reads %q", n.path(), got, want)
		}
	}
	// A radar's outlines lie over each other: a fill would take the click.
	for _, n := range query(root, "path.hp-radar") {
		if n.get("fill") != "none" {
			r.addf(`§3.5.1: %s has fill %q, want "none"`, n.path(), n.get("fill"))
		}
	}
	// grouped holds the elements after the first series group's start.
	grouped := map[*xnode]bool{}
	started := false
	root.walk(func(n *xnode) {
		started = started || n.name == "g" && n.hasClass("hp-series")
		grouped[n] = started
	})
	for i, row := range tips.Rows {
		n := targets[i]
		g := holder(n, func(a *xnode) bool { return a.name == "g" && a.hasClass("hp-series") })
		if n != nil && g == nil {
			// Its row holds a band's entries, which checkTips has checked.
			tips.Rows[i].band = true
			if grouped[n] {
				r.addf("§3.5.1: %s, a target outside every series group, does not come before them", n.path())
			}
			continue
		}
		for _, e := range row.V {
			if len(e) == 4 {
				r.addf("§3.5: row %d entry has a point key, but its target is no row band", i)
			}
		}
		if len(row.V) != 1 {
			r.addf("§3.5: row %d lists %d series, want 1", i, len(row.V))
			continue
		}
		slot := 0
		if g != nil && entryLen(row.V[0]) && json.Unmarshal(row.V[0][0], &slot) == nil && slot != 0 && !g.hasClass("hp-s"+strconv.Itoa(slot)) {
			r.addf("§3.5: row %d has slot %d, but its target lies in %s", i, slot, g.path())
		}
	}
}

// rowReading is a metadata row as a client announces it, which a target's
// title must hold (§3.7).
func rowReading(row wireTipsRow) string {
	var vals []string
	for _, e := range row.V {
		var name, val string
		if !entryLen(e) || json.Unmarshal(e[1], &name) != nil || json.Unmarshal(e[2], &val) != nil {
			continue // reported by checkTips
		}
		if val == "–" {
			val = "no data"
		}
		if name != "" && val != "" {
			val = " " + val
		}
		if val = name + val; val != "" {
			vals = append(vals, val)
		}
	}
	t := ""
	if row.T != nil {
		t = *row.T
	}
	if t != "" && len(vals) > 0 {
		t += ": "
	}
	return t + strings.Join(vals, ", ")
}

// checkTips checks §3.5 and §4.3 and returns the payload.
func checkTips(r *specReport, root *xnode, raw []byte, geo wireGeometry, nSeries int, slots map[int]bool) wireTipsPayload {
	var tips wireTipsPayload
	hovers := query(root, "g.hp-hover")
	if len(hovers) != 1 {
		r.addf("§3.3: %d g.hp-hover, want exactly 1", len(hovers))
		return tips
	}
	metas := query(hovers[0], "g.hp-hover > metadata.hp-tips")
	if len(metas) != 1 || len(query(root, "metadata.hp-tips")) != 1 {
		r.addf("§3.3: g.hp-hover holds %d metadata.hp-tips, want exactly 1", len(metas))
		return tips
	}
	// The raw text needs no XML escaping (§3.5).
	if start := bytes.Index(raw, []byte(`<metadata class="hp-tips">`)); start >= 0 {
		body := raw[start+len(`<metadata class="hp-tips">`):]
		if end := bytes.Index(body, []byte("</metadata>")); end >= 0 {
			if i := bytes.IndexAny(body[:end], "<>&\r"); i >= 0 {
				r.addf("§3.5: the raw metadata text holds %q", body[i])
			}
		}
	}
	dec := json.NewDecoder(strings.NewReader(metas[0].text()))
	if err := dec.Decode(&tips); err != nil {
		r.addf("§3.5: metadata is not the payload JSON: %v", err)
		return tips
	}
	// ko, the keyboard order, is "y" or "y-desc", and only in mode xy,
	// whose rows are points. (A JSON null unmarshals into a string
	// without an error, so the first byte is checked too.)
	if tips.Ko != nil {
		var ko string
		if tips.Mode != "xy" {
			r.addf("§3.5: ko in mode %s", tips.Mode)
		} else if tips.Ko[0] != '"' || json.Unmarshal(tips.Ko, &ko) != nil || ko != "y" && ko != "y-desc" {
			r.addf(`§3.5: ko %s is not "y" or "y-desc"`, tips.Ko)
		}
	}
	n := len(tips.Rows)
	checkGrid(r, &tips)
	switch tips.Mode {
	case "x", "band":
		if len(tips.Xs) != n {
			r.addf("§3.5: %d xs for %d rows", len(tips.Xs), n)
		}
		for i := 1; i < len(tips.Xs); i++ {
			if tips.Xs[i] < tips.Xs[i-1] {
				r.addf("§3.5: xs decrease at %d: %v", i, tips.Xs)
				break
			}
		}
		for _, x := range tips.Xs {
			if geo.ok && (x < geo.l-0.01 || x > geo.r+0.01) {
				r.addf("§3.5: x %v is outside the plot [%v, %v]", x, geo.l, geo.r)
			}
		}
		if tips.Bw == nil || *tips.Bw < 0 || tips.Mode == "x" && *tips.Bw != 0 {
			r.addf("§3.5: bw %v is wrong for mode %s", tips.Bw, tips.Mode)
		}
		if tips.Top == nil || tips.Bottom == nil || !(*tips.Top < *tips.Bottom) {
			r.addf("§3.5: top/bottom missing or empty")
		} else if geo.ok && (math.Abs(*tips.Top-geo.t) > 0.01 || math.Abs(*tips.Bottom-geo.b) > 0.01) {
			r.addf("§3.5: top/bottom %v/%v differ from the plot %v/%v", *tips.Top, *tips.Bottom, geo.t, geo.b)
		}
		if tips.Mode == "x" {
			if c := query(hovers[0], "g.hp-hover > line.hp-crosshair"); len(c) != 1 || c[0].get("visibility") != "hidden" {
				r.addf("§3.3: mode x needs exactly one hidden line.hp-crosshair in g.hp-hover")
			}
		} else {
			hl := query(root, "rect.hp-band-hl")
			if len(hl) != 1 || hl[0].get("visibility") != "hidden" {
				r.addf("§3.3: mode band needs exactly one hidden rect.hp-band-hl")
			} else if !before(root, hl[0], "g.hp-marks") {
				r.addf("§3.3: rect.hp-band-hl is not before g.hp-marks")
			}
			if geo.xKind != "band" && geo.xKind != "" {
				r.addf("§4.2: mode band with data-hp-x kind %q", geo.xKind)
			}
		}
	case "xy":
		if len(tips.Pts) != n {
			r.addf("§3.5: %d pts for %d rows", len(tips.Pts), n)
		}
		for _, p := range tips.Pts {
			if len(p) != 2 {
				r.addf("§3.5: point %v is not [x, y]", p)
			} else if geo.ok && (p[0] < geo.l-0.01 || p[0] > geo.r+0.01) {
				r.addf("§3.5: point x %v is outside the plot [%v, %v]", p[0], geo.l, geo.r)
			}
		}
	case "el":
		if len(tips.Pts) != n {
			r.addf("§3.5: %d pts for %d rows", len(tips.Pts), n)
		}
		for i, p := range tips.Pts {
			if len(p) != 2 {
				r.addf("§3.5: anchor %v is not [x, y]", p)
			} else if geo.ok && (p[0] < geo.l-0.01 || p[0] > geo.r+0.01 || p[1] < geo.t-0.01 || p[1] > geo.b+0.01) {
				r.addf("§3.5: the anchor %v of row %d is outside data-hp-plot", p, i)
			}
		}
		if len(tips.Xs) > 0 || tips.Bw != nil || tips.Top != nil || tips.Bottom != nil {
			r.addf("§3.5: xs, bw, top or bottom in mode el")
		}
	default:
		r.addf("§3.5: unknown mode %q", tips.Mode)
		return tips
	}
	if n > 0 && geo.xKind == "" && tips.Mode != "el" {
		r.addf("§4.2: %d rows but no data-hp-x", n)
	}
	keys := map[[2]string]bool{} // each k with its ky, "" for none
	withKY := 0
	// after records each pair of slots seen in one row, the first before
	// the second: entries keep series order, so no other row may list
	// the two the other way round.
	after := map[[2]int]bool{}
	for i, row := range tips.Rows {
		if row.T == nil {
			r.addf("§3.5: row %d has no t", i)
		}
		// p, a point's own key, is a string, and only in mode xy, whose
		// rows are points. (A JSON null unmarshals into a string without
		// an error, so the first byte is checked too.)
		if row.P != nil {
			var p string
			if tips.Mode != "xy" {
				r.addf("§3.5: row %d has a p in mode %s", i, tips.Mode)
			} else if row.P[0] != '"' || json.Unmarshal(row.P, &p) != nil {
				r.addf("§3.5: row %d p %s is not a string", i, row.P)
			}
		}
		// ky, the second key, is a non-empty string, only in mode el, whose
		// rows are then unique by k and ky.
		ky := ""
		if row.KY != nil {
			withKY++
			if tips.Mode != "el" {
				r.addf("§3.5: row %d has a ky in mode %s", i, tips.Mode)
			} else if row.KY[0] != '"' || json.Unmarshal(row.KY, &ky) != nil || ky == "" {
				r.addf("§3.5: row %d ky %s is not a non-empty string", i, row.KY)
			}
		}
		if row.K == nil {
			r.addf("§4.3: row %d has no k", i)
			continue
		}
		k := *row.K
		if tips.Mode != "xy" {
			if key := [2]string{k, ky}; !keys[key] {
				keys[key] = true
			} else if ky != "" {
				r.addf("§4.3: row key %q with ky %q repeats", k, ky)
			} else {
				r.addf("§4.3: row key %q repeats", k)
			}
		}
		checkKey(r, k, geo)
		// Mode xy lists the point's own series. Modes x and band list the
		// series in series order, each at most once: every series, or
		// fewer where a server leaves out one with no point at that x
		// (§3.5).
		if tips.Mode == "xy" && len(row.V) != 1 {
			r.addf("§3.5: row %d lists %d series, want 1", i, len(row.V))
		} else if tips.Mode != "xy" && len(row.V) > nSeries {
			r.addf("§3.5: row %d lists %d series, want at most %d", i, len(row.V), nSeries)
		}
		var seen []int
		for _, e := range row.V {
			var slot int
			var name, val string
			if !entryLen(e) || json.Unmarshal(e[0], &slot) != nil || json.Unmarshal(e[1], &name) != nil || json.Unmarshal(e[2], &val) != nil {
				r.addf("§3.5: row %d entry is not [slot, name, value] or [slot, name, value, key]", i)
				continue
			}
			// The 4th element, the entry's point key, is a non-empty
			// string, and only in modes x and band and in the rows of row
			// bands (§3.5; checkEl reports it in other rows of mode el).
			if len(e) == 4 {
				var key string
				if tips.Mode == "xy" {
					r.addf("§3.5: row %d entry has a point key in mode %s", i, tips.Mode)
				} else if len(e[3]) == 0 || e[3][0] != '"' || json.Unmarshal(e[3], &key) != nil || key == "" {
					r.addf("§3.5: row %d entry point key %s is not a non-empty string", i, e[3])
				}
			}
			if slot != 0 && !slots[slot] {
				r.addf("§3.5: row %d names slot %d, which no series group has", i, slot)
			}
			if tips.Mode == "xy" || slot == 0 {
				continue
			}
			if slices.Contains(seen, slot) {
				r.addf("§3.5: row %d lists slot %d twice", i, slot)
				continue
			}
			for _, s := range seen {
				if after[[2]int{slot, s}] {
					r.addf("§3.5: row %d lists slot %d before slot %d, another row the other way round", i, s, slot)
				}
				after[[2]int{s, slot}] = true
			}
			seen = append(seen, slot)
		}
		// §4.2: the geometry attributes describe the scales actually
		// used, so a key mapped through them lands where its row is drawn.
		drawn, has := 0.0, false
		switch {
		case tips.Mode == "x" && i < len(tips.Xs):
			drawn, has = tips.Xs[i], true
		case tips.Mode == "xy" && i < len(tips.Pts) && len(tips.Pts[i]) == 2:
			drawn, has = tips.Pts[i][0], true
		}
		if px, ok := keyX(k, geo); ok && has && math.Abs(px-drawn) > geometryTolerance {
			r.addf("§4.2: row %d key %q maps through data-hp-x to x %v but is drawn at %v", i, k, px, drawn)
		}
	}
	if withKY > 0 && withKY < n {
		r.addf("§3.5: %d of %d rows have a ky; every row has one, or none", withKY, n)
	}
	return tips
}

// checkGrid checks cols, the number of columns of a grid (§3.5): an integer
// of 1 or more, only in mode el, whose rows are then whole grid rows in
// row-major order, each cell naming its column by k and its grid row by ky.
// (Two grid rows with one ky, or two columns with one k, repeat a pair of
// keys, which checkTips reports.)
func checkGrid(r *specReport, tips *wireTipsPayload) {
	if tips.Cols == nil {
		return
	}
	if tips.Mode != "el" {
		r.addf("§3.5: cols in mode %s", tips.Mode)
		return
	}
	var cols float64
	if json.Unmarshal(tips.Cols, &cols) != nil || !(cols >= 1) || cols != math.Trunc(cols) || cols > 1<<31 {
		r.addf("§3.5: cols %s is not an integer of 1 or more", tips.Cols)
		return
	}
	w := int(cols)
	if n := len(tips.Rows); n%w != 0 {
		r.addf("§3.5: %d rows are not whole grid rows of %d", n, w)
		return
	}
	tips.grid = w
	for i, row := range tips.Rows {
		first := tips.Rows[i-i%w]
		if row.KY == nil {
			r.addf("§3.5: row %d of a grid has no ky", i)
		} else if first.KY != nil && !bytes.Equal(row.KY, first.KY) {
			r.addf("§3.5: row %d has ky %s, but its grid row began with %s", i, row.KY, first.KY)
		}
		if top := tips.Rows[i%w]; row.K != nil && top.K != nil && *row.K != *top.K {
			r.addf("§3.5: row %d has k %q, but its column begins with %q", i, *row.K, *top.K)
		}
		if len(row.V) != 1 {
			r.addf("§3.5: row %d of a grid lists %d entries, want 1", i, len(row.V))
		}
	}
}

// geometryTolerance is how far, in viewBox units, a key mapped through the
// geometry attributes may land from where its row is drawn: the
// coordinates and the plot are rounded to 2 decimals.
const geometryTolerance = 0.05

// keyX maps a row key through data-hp-x and data-hp-plot (§4.2) as a
// client would, but in extended precision, so the check measures the
// renderer and not its own rounding (on a log axis in float64, whose
// rounding is far below geometryTolerance over a domain wider than a
// millionth). ok is false for band axes, keys that do not parse, and a log
// domain narrower than that, which §4.2 only advises against and whose
// logarithms are too close to tell where a key lies.
func keyX(k string, geo wireGeometry) (x float64, ok bool) {
	if !geo.ok || !(geo.x0 < geo.x1) {
		return 0, false
	}
	const prec = 256
	v := new(big.Float).SetPrec(prec)
	switch geo.xKind {
	case "log":
		f, err := strconv.ParseFloat(k, 64)
		if err != nil || math.IsInf(f, 0) || !(f > 0 && geo.x0 > 0) || geo.x1-geo.x0 <= 1e-6*geo.x0 {
			return 0, false
		}
		// math.Log misreads subnormal numbers on some platforms.
		log := func(v float64) float64 {
			if v < 1e-290 {
				return math.Log10(v*1e100) - 100
			}
			return math.Log10(v)
		}
		l0 := log(geo.x0)
		return geo.l + (log(f)-l0)/(log(geo.x1)-l0)*(geo.r-geo.l), true
	case "time":
		t, err := time.Parse(time.RFC3339Nano, k)
		if err != nil {
			return 0, false
		}
		v.SetInt64(t.Unix())
		v.Mul(v, big.NewFloat(1000))
		ns := new(big.Float).SetPrec(prec).SetInt64(int64(t.Nanosecond()))
		v.Add(v, ns.Quo(ns, big.NewFloat(1e6)))
	case "linear":
		f, err := strconv.ParseFloat(k, 64)
		if err != nil || math.IsInf(f, 0) {
			return 0, false
		}
		v.SetFloat64(f)
	default:
		return 0, false
	}
	d0 := new(big.Float).SetPrec(prec).SetFloat64(geo.x0)
	span := new(big.Float).SetPrec(prec).SetFloat64(geo.x1)
	span.Sub(span, d0)
	v.Sub(v, d0)
	frac, _ := v.Quo(v, span).Float64()
	return geo.l + frac*(geo.r-geo.l), true
}

// checkKey checks a row key's form and that it lies in the x domain.
func checkKey(r *specReport, k string, geo wireGeometry) {
	switch geo.xKind {
	case "time":
		t, err := time.Parse(time.RFC3339Nano, k)
		if err != nil || timeKey(t) != k || t.Year() < 1 || t.Year() > 9999 {
			// Years 0 and 10000+ parse in Go but not in RFC 3339 parsers
			// such as hx.Selection.Time and Python's datetime.
			r.addf("§1.1: row key %q is not a time value", k)
			return
		}
		if ms := epochMS(t); ms < geo.x0 || ms > geo.x1 {
			r.addf("§3.5: row key %q is outside the x domain", k)
		}
	case "linear", "log": // a log domain is positive, so a key inside it is
		v, err := strconv.ParseFloat(k, 64)
		if err != nil || wireNumber(v) != k {
			r.addf("§1.1: row key %q is not in the number form", k)
			return
		}
		if v < geo.x0 || v > geo.x1 {
			r.addf("§3.5: row key %q is outside the x domain [%v, %v]", k, geo.x0, geo.x1)
		}
	}
}

// binPathRe matches a bin's path in the reference's form, a rectangle
// M x0,base V top H x1 V base Z, and takes its x0 and x1.
var binPathRe = regexp.MustCompile(`^M\s*(-?[\d.]+)[\s,]+-?[\d.]+\s*V\s*-?[\d.]+\s*H\s*(-?[\d.]+)\s*V\s*-?[\d.]+\s*Z$`)

// checkBins checks the bars over intervals of a time or linear axis
// (path.hp-bin, §3.3, §4.2, W14): each is an hp-bar, ided like one, on an
// x axis with a domain in mode x; and in a chart of one series, where a
// bar fills its interval, each bar whose center is inside the plot has a
// row there. Bars drawn side by side share an interval, so their centers
// say nothing, and a path in another form is not measured.
func checkBins(r *specReport, root *xnode, series []*xnode, geo wireGeometry, tips wireTipsPayload) {
	bins := query(root, "path.hp-bin")
	if len(bins) == 0 {
		return
	}
	if tips.Mode != "x" || geo.xKind != "time" && geo.xKind != "linear" {
		r.addf("§4.2: bins in mode %q on a %q x axis, want mode x on a time or linear one", tips.Mode, geo.xKind)
	}
	for _, n := range bins {
		if !n.hasClass("hp-bar") {
			r.addf("§3.3: %s is an hp-bin without hp-bar", n.path())
		}
		m := binPathRe.FindStringSubmatch(n.get("d"))
		if m == nil || len(series) != 1 {
			continue
		}
		x0, err0 := strconv.ParseFloat(m[1], 64)
		x1, err1 := strconv.ParseFloat(m[2], 64)
		if err0 != nil || err1 != nil || math.Max(math.Abs(x0), math.Abs(x1)) >= 1e6 {
			continue // 1e6: an end the reference clamped
		}
		c := (x0 + x1) / 2
		if c <= geo.l+geometryTolerance || c >= geo.r-geometryTolerance {
			continue
		}
		if !slices.ContainsFunc(tips.Xs, func(x float64) bool { return math.Abs(x-c) <= geometryTolerance }) {
			r.addf("§4.2: no row at the center %v of bin %s", c, n.get("id"))
		}
	}
}

// before reports whether n comes before the first match of sel in
// document order.
func before(root, n *xnode, sel string) bool {
	all := root.descendants()
	ni, si := -1, -1
	for i, e := range all {
		if e == n {
			ni = i
		}
		if si < 0 && len(query(e, sel)) > 0 && query(e, sel)[0] == e {
			si = i
		}
	}
	return ni >= 0 && (si < 0 || ni < si)
}

// checkTable checks §3.8 and the table ids of §4.1. order is the chart's
// series group slots in document order and names their data-hp-series
// (see seriesOrder).
func checkTable(r *specReport, b []byte, id string, tips wireTipsPayload, order []int, names []string) {
	if bytes.IndexByte(b, '\r') >= 0 {
		r.addf("§3.6: the table holds a raw CR byte")
	}
	root, err := parseDOM(b)
	if err != nil {
		r.addf("§3.8: table: %v", err)
		return
	}
	checkSafety(r, root, "table")
	if root.name != "table" || !root.hasClass("hp-table") || root.get("id") != id+"-table" {
		r.addf("§3.8: table root is %s, want table.hp-table#%s-table", root.path(), id)
	}
	if k := root.elements(); len(k) == 0 || k[0].name != "caption" {
		r.addf("§3.8: the table has no leading <caption>")
	}
	if len(query(root, `table > thead > tr > th[scope="col"]`)) == 0 {
		r.addf("§3.8: no thead row of th[scope=col]")
	}
	if tips.grid > 0 {
		checkMatrix(r, root, id, tips)
		checkMissingCells(r, root)
		return
	}
	// Part columns are read in every mode, as hpcheck does: a point table
	// (mode xy) has them when it holds bubbles (W4).
	cols := tableColumns(r, root)
	rows := query(root, "table > tbody > tr")
	if len(rows) != len(tips.Rows) {
		r.addf("§3.8: %d table rows for %d metadata rows", len(rows), len(tips.Rows))
	}
	if tips.Mode == "el" && !slices.ContainsFunc(tips.Rows, func(row wireTipsRow) bool { return row.band }) {
		order = nil // a row's values are its columns', in order
	} else {
		order = seriesOrder(r, tips, order, names, root, rows, cols)
	}
	ids := map[string]bool{}
	headers := 0 // the row headers of the first row with a ky
	for i, tr := range rows {
		rid := tr.get("id")
		if !strings.HasPrefix(rid, id+"-r-") || ids[rid] {
			r.addf("§4.1: table row id %q is not a unique %s-r-{rowKey}", rid, id)
		}
		ids[rid] = true
		if tips.Mode != "xy" {
			// A label column may come first (dot labels); the x label is
			// the row's one th[scope=row]. A row with a ky may have two,
			// if every row has.
			switch heads := query(tr, `tr > th[scope="row"]`); {
			case i < len(tips.Rows) && tips.Rows[i].KY != nil:
				switch {
				case len(heads) != 1 && len(heads) != 2:
					r.addf("§3.8: row %s is not headed by one or two th[scope=row]", rid)
				case headers == 0:
					headers = len(heads)
				case len(heads) != headers:
					r.addf("§3.8: row %s has %d row headers, the rows before it %d", rid, len(heads), headers)
				}
			case len(heads) != 1:
				r.addf("§3.8: row %s is not headed by one th[scope=row]", rid)
			}
		}
		if i < len(tips.Rows) {
			checkTableRow(r, tr, rid, tips.Mode, tips.Rows[i], cols, order)
		}
	}
	checkMissingCells(r, root)
}

// checkMissingCells checks the form of a missing value in a table (§3.8).
func checkMissingCells(r *specReport, root *xnode) {
	for _, tr := range query(root, "table > tbody > tr") {
		for _, td := range query(tr, "td") {
			if strings.TrimSpace(td.text()) == "–" {
				r.addf("§3.8: row %s writes a missing value as a bare dash", tr.get("id"))
			}
		}
	}
	for _, sr := range query(root, "td > span.hp-sr") {
		if sr.text() != " no data" {
			r.addf("§3.8: missing-value text %q", sr.text())
		}
	}
}

// checkMatrix checks the table of a grid (§3.8): one head row of a corner
// and a heading per column, and one body row per grid row, headed once,
// whose cells hold the values of its metadata rows. The headings' texts are
// the server's.
func checkMatrix(r *specReport, root *xnode, id string, tips wireTipsPayload) {
	w := tips.grid
	head := query(root, "table > thead > tr")
	if len(head) != 1 {
		r.addf("§3.8: the table of a grid has %d head rows, want 1", len(head))
	} else {
		cells := head[0].elements()
		if len(cells) != w+1 {
			r.addf("§3.8: the head of a grid's table has %d cells for %d columns and a corner", len(cells), w)
		}
		for i, c := range cells {
			if (c.name != "th" || c.get("scope") != "col") && (i > 0 || c.name != "td") {
				r.addf("§3.8: head cell %d of a grid's table is no th[scope=col]", i)
			}
		}
	}
	rows := query(root, "table > tbody > tr")
	if len(rows)*w != len(tips.Rows) {
		r.addf("§3.8: %d table rows for %d grid rows", len(rows), len(tips.Rows)/w)
	}
	ids := map[string]bool{}
	for i, tr := range rows {
		rid := tr.get("id")
		if !strings.HasPrefix(rid, id+"-r-") || ids[rid] {
			r.addf("§4.1: table row id %q is not a unique %s-r-{rowKey}", rid, id)
		}
		ids[rid] = true
		cells := tr.elements()
		if len(cells) == 0 || cells[0].name != "th" || cells[0].get("scope") != "row" || len(query(tr, "tr > th")) != 1 {
			r.addf("§3.8: row %s is not headed by one th[scope=row]", rid)
			continue
		}
		if (i+1)*w > len(tips.Rows) {
			continue
		}
		var values []string
		for _, row := range tips.Rows[i*w : (i+1)*w] {
			var v string
			if len(row.V) == 1 && entryLen(row.V[0]) && json.Unmarshal(row.V[0][2], &v) == nil {
				values = append(values, xmlChars(v))
			}
		}
		if got := cellValues(cells[1:]); !slices.Equal(got, values) {
			r.addf("§3.8: row %s holds %q, but its metadata rows %q", rid, got, values)
		}
	}
}

// checkTableRow checks a table row against the metadata row at the same
// position (§3.8): in modes x and band, its th[scope=row] is the row's
// heading t (in mode band, t or the category, its key k: a band's heading
// may be the server's words, §3.5) and the cells after it hold the row's
// values, one per series
// in series order (the column layout §3.8 recommends, which the reference
// follows), each entry's value in its series' column by slot and a series
// the row leaves out (§3.5) in the missing form (see placeValues), so a
// row holds a cell (or a group of part cells) per series; in a chart of
// only dots, whose columns are the server's
// choice, a cell holds the point's value, or, when the head has part
// columns (bubbles, W4), the row's part cells join to it. Its row header
// is not compared with the heading: the heading of a point is the
// server's words (§3.5), which need not carry the x value the table's
// x column keeps (Dot.XFormat). Since
// rows are compared in order, this also checks the order §3.8 requires.
// Text is compared as XML carries it: the controls §3.6 drops are dropped
// from the metadata's strings too. In mode el the rows of row bands are a
// band's; for others (order nil) the cells after the header hold the row's
// one value. A row with a ky may have two headers, whose texts joined by
// ", " are the row's heading.
func checkTableRow(r *specReport, tr *xnode, rid, mode string, row wireTipsRow, cols []tableColumn, order []int) {
	heading := ""
	if row.T != nil {
		heading = xmlChars(*row.T)
	}
	var values []string
	for _, e := range row.V {
		var v string
		if entryLen(e) && json.Unmarshal(e[2], &v) == nil {
			values = append(values, xmlChars(v))
		}
	}
	heads := query(tr, `tr > th[scope="row"]`)
	if mode == "xy" {
		if !hasParts(cols) {
			if len(values) == 1 && !slices.Contains(cellValues(tr.elements()), values[0]) {
				r.addf("§3.8: row %s does not hold its metadata value %q", rid, values[0])
			}
			return
		}
		// A point table with part columns (a bubble's y and size, W4): the
		// columns are the server's choice, but joining the row's part cells
		// MUST give its value, as in modes x and band.
		cells := tr.elements()
		if len(cells) != len(cols) {
			r.addf("§3.8: row %s has %d cells, but the head %d columns", rid, len(cells), len(cols))
			return
		}
		var partCells []*xnode
		var partCols []tableColumn
		for i, c := range cols {
			if c.part {
				partCells, partCols = append(partCells, cells[i]), append(partCols, c)
			}
		}
		if got := joinedValues(partCells, partCols); !slices.Equal(got, values) {
			r.addf("§3.8: row %s's part cells join to %q, but its metadata row holds %q", rid, got, values)
		}
		return
	}
	if len(heads) != 1 && (len(heads) != 2 || row.KY == nil) {
		return // reported by checkTable
	}
	head := heads[0].text()
	if len(heads) == 2 {
		head += ", " + heads[1].text()
	}
	// In mode band the heading may be the server's words for the band (a
	// waterfall step's heading, §3.5); the header then reads the category,
	// which is the row key k.
	if head != heading && (mode != "band" || row.K == nil || head != xmlChars(*row.K)) {
		r.addf("§3.8: row %s is headed %q, but its metadata row reads %q", rid, head, heading)
	}
	cells := tr.elements()
	at := slices.Index(cells, heads[len(heads)-1])
	got := cellValues(cells[at+1:])
	if hasParts(cols) {
		if len(cols) != len(cells) {
			r.addf("§3.8: row %s has %d cells, but the head %d columns", rid, len(cells), len(cols))
			return
		}
		got = joinedValues(cells[at+1:], cols[at+1:])
	}
	if want, ok := placeValues(row, order); ok {
		values = want
	}
	if !slices.Equal(got, values) {
		r.addf("§3.8: row %s holds %q, but its metadata row %q", rid, got, values)
	}
}

// rowCells returns the values a table row of modes x and band holds
// after its th[scope=row], one per column (a series' part cells joined),
// and false when it has neither one row header nor the two of a row with a
// ky, or its cells do not match a head with part columns (all reported by
// checkTable or checkTableRow).
func rowCells(tr *xnode, cols []tableColumn) ([]string, bool) {
	heads := query(tr, `tr > th[scope="row"]`)
	if len(heads) != 1 && len(heads) != 2 {
		return nil, false
	}
	cells := tr.elements()
	at := slices.Index(cells, heads[len(heads)-1])
	if !hasParts(cols) {
		return cellValues(cells[at+1:]), true
	}
	if len(cols) != len(cells) {
		return nil, false
	}
	return joinedValues(cells[at+1:], cols[at+1:]), true
}

// seriesOrder returns the slots of the chart's series in series order,
// one per table column (or group of part columns) in modes x and band.
// When the table head names every series once (each name of names, the
// groups' data-hp-series, distinct and the text of exactly one of the
// head's th[scope=colgroup] and non-part th[scope=col]; §3.8 recommends
// it), the head's order is the columns' order, and an order the rows
// contradict (§3.8: columns in series order) is reported. Otherwise,
// each row lists its series in series order (§3.5), so two slots in one
// row fix those two series' order, and a row listing every series fixes
// them all. The spec does not pin the series groups' document order, and
// with sparse series (§3.5) no row may relate two of them, so this is an
// order that keeps every row's pairs and puts each row's values in their
// columns (rows whose cells or entries cannot be placed aside),
// preferring order, the groups' slots in document order, where it may
// choose. The search is exact: whether the columns from p on can be
// filled depends only on which series are left, so each set of series
// is tried once. When no order fits the table, it is the first that
// keeps the rows' pairs, whose mismatches checkTableRow then reports;
// order itself in mode xy, when a slot repeats in order, or when the
// rows contradict one another (reported by checkTips). hpcheck's
// _series_order is the same.
func seriesOrder(r *specReport, tips wireTipsPayload, order []int, names []string, root *xnode, rows []*xnode, cols []tableColumn) []int {
	seen := map[int]bool{}
	for _, s := range order {
		seen[s] = true
	}
	if tips.Mode == "xy" || len(order) == 0 || len(seen) != len(order) {
		return order
	}
	type placedRow struct {
		cells []string
		vals  map[int]string // value by slot
	}
	before := map[[2]int]bool{}
	var placed []placedRow
	for i, row := range tips.Rows {
		var seq []int
		vals := map[int]string{}
		for _, e := range row.V {
			var slot int
			var v string
			if entryLen(e) && json.Unmarshal(e[0], &slot) == nil && json.Unmarshal(e[2], &v) == nil &&
				seen[slot] && !slices.Contains(seq, slot) {
				seq = append(seq, slot)
				vals[slot] = xmlChars(v)
			}
		}
		for j, a := range seq {
			for _, b := range seq[j+1:] {
				before[[2]int{a, b}] = true
			}
		}
		if i >= len(rows) || len(vals) != len(row.V) {
			continue
		}
		if got, ok := rowCells(rows[i], cols); ok && len(got) == len(order) {
			placed = append(placed, placedRow{got, vals})
		}
	}
	if head := headOrder(root, order, names); head != nil {
		for i, a := range head {
			for _, b := range head[:i] {
				if before[[2]int{a, b}] && !before[[2]int{b, a}] {
					r.addf("§3.8: the table head puts slot %d before slot %d, which the metadata rows list the other way round", b, a)
				}
			}
		}
		return head
	}
	// left always keeps order's order, so its text names the set.
	var walk func(done, left []int, fit bool, dead map[string]bool) []int
	walk = func(done, left []int, fit bool, dead map[string]bool) []int {
		if len(left) == 0 {
			return done
		}
		if dead[fmt.Sprint(left)] {
			return nil
		}
		p := len(done)
		for _, s := range left {
			if slices.ContainsFunc(left, func(t int) bool { return before[[2]int{t, s}] }) {
				continue
			}
			if fit && slices.ContainsFunc(placed, func(r placedRow) bool {
				want, ok := r.vals[s]
				if !ok {
					want = missing
				}
				return r.cells[p] != want
			}) {
				continue
			}
			rest := slices.DeleteFunc(slices.Clone(left), func(t int) bool { return t == s })
			if found := walk(append(slices.Clone(done), s), rest, fit, dead); found != nil {
				return found
			}
		}
		dead[fmt.Sprint(left)] = true
		return nil
	}
	if found := walk(nil, order, true, map[string]bool{}); found != nil {
		return found
	}
	if found := walk(nil, order, false, map[string]bool{}); found != nil {
		return found
	}
	return order
}

// checkDumbbellDots checks the ids of a dumbbell chart's dots,
// {id}-d-{seriesKey}-{xKey} (§3.3, §4.1). A link outside every series
// group, which joins the dots of several series, tells such a chart from
// one of plain dots, whose ids are the server's own, if any.
func checkDumbbellDots(r *specReport, root *xnode, id string, links []*xnode) {
	in := map[*xnode]bool{}
	for _, l := range query(root, "g.hp-series path.hp-link") {
		in[l] = true
	}
	if len(in) == len(links) {
		return
	}
	for _, g := range query(root, "g.hp-series") {
		pre := id + "-d-" + strings.TrimPrefix(g.get("id"), id+"-s-") + "-"
		for _, d := range query(g, ".hp-dot") {
			if xk, ok := strings.CutPrefix(d.get("id"), pre); !ok || xk == "" {
				r.addf("§4.1: dumbbell dot id %q is not %s{xKey}", d.get("id"), pre)
			}
		}
	}
}

// headOrder returns order sorted by where the table head names each
// series, or nil when it does not name every series exactly once:
// names[i], the data-hp-series of the group with slot order[i], must be
// distinct and each the text of exactly one head cell that heads a series
// (§3.8): a th[scope=colgroup], or a th[scope=col] that is not a part
// column. The corner, which heads the row headings, heads no series
// whatever its text. Other head cells (a label column's) match no name
// unless a series shares their text, and then the head does not pin the
// order. hpcheck's _head_order is the same.
func headOrder(root *xnode, order []int, names []string) []int {
	if len(names) != len(order) {
		return nil
	}
	var texts []string
	for _, th := range query(root, "table > thead > tr > th") {
		if tr := th.parent; tr.elements()[0] == th && tr.parent.elements()[0] == tr {
			continue // the corner
		}
		_, part := th.attr("data-hp-part")
		if s := th.get("scope"); s == "colgroup" || s == "col" && !part {
			texts = append(texts, th.text())
		}
	}
	at := make([]int, len(names))
	for i, n := range names {
		if slices.Index(names, n) != i {
			return nil
		}
		at[i] = -1
		for j, t := range texts {
			if t != n {
				continue
			}
			if at[i] >= 0 {
				return nil
			}
			at[i] = j
		}
		if at[i] < 0 {
			return nil
		}
	}
	idx := make([]int, len(order))
	for i := range idx {
		idx[i] = i
	}
	slices.SortFunc(idx, func(a, b int) int { return at[a] - at[b] })
	head := make([]int, len(order))
	for k, i := range idx {
		head[k] = order[i]
	}
	return head
}

// placeValues returns a metadata row's values in modes x and band put in
// their series' columns: the value of the entry with slot order[i] at i,
// and the missing form for each series the row leaves out (§3.5: a
// series with no point at that x MAY be left out; the table keeps its
// column, whose cell is then missing). Entries are placed by slot, never
// by position, so a table that pairs a short row with its columns by
// position fails (unless its head does not name the series and a series
// order the rows allow explains it: see seriesOrder). ok is false when an entry cannot be placed (slot 0, a
// slot no series has, a slot listed twice), and the row is then compared
// by position.
func placeValues(row wireTipsRow, order []int) (want []string, ok bool) {
	if len(order) == 0 {
		return nil, false
	}
	want = make([]string, len(order))
	placed := make([]bool, len(order))
	for i := range want {
		want[i] = missing
	}
	for _, e := range row.V {
		var slot int
		var v string
		if !entryLen(e) || json.Unmarshal(e[0], &slot) != nil || json.Unmarshal(e[2], &v) != nil {
			return nil, false
		}
		i := slices.Index(order, slot)
		if slot == 0 || i < 0 || placed[i] {
			return nil, false
		}
		want[i], placed[i] = xmlChars(v), true
	}
	return want, true
}

// tableColumn is one column of a table's head: a plain column, or a part
// column (§3.8) with its label and the group of part columns, one per
// series, it belongs to.
type tableColumn struct {
	part  bool
	label string
	group int
}

// hasParts reports whether any column is a part column.
func hasParts(cols []tableColumn) bool {
	return slices.ContainsFunc(cols, func(c tableColumn) bool { return c.part })
}

// tableColumns reads the columns of a table's head (§3.8), or returns nil
// when no head cell is a part column (th[data-hp-part]), whose rows are
// then compared cell for cell. With one head row, the part columns are one
// series' and are adjacent: more than one run of them needs the two-row
// head. With two, each th[scope=colgroup] of the first row heads the next
// colspan part columns of the second, and every other cell of the first
// row is a column of its own. hpcheck's _table_columns reads the head the
// same way (TestCheckersAgree).
func tableColumns(r *specReport, root *xnode) []tableColumn {
	heads := query(root, "table > thead > tr")
	if len(query(root, "table > thead > tr > th[data-hp-part]")) == 0 {
		return nil
	}
	partHead := func(th *xnode) {
		if th.name != "th" || th.get("scope") != "col" {
			r.addf("§3.8: part column %s is not th[scope=col]", th.path())
		}
	}
	var cols []tableColumn
	switch len(heads) {
	case 1:
		group, runs := 0, 0
		for _, c := range heads[0].elements() {
			label, part := c.attr("data-hp-part")
			if !part || len(cols) == 0 || !cols[len(cols)-1].part {
				group++
				if part {
					runs++
				}
			}
			if part {
				partHead(c)
			}
			cols = append(cols, tableColumn{part, label, group})
		}
		if runs > 1 {
			r.addf("§3.8: %d runs of part columns under a one-row head; more than one series with parts needs two rows", runs)
		}
		return cols
	case 2:
	default:
		r.addf("§3.8: the head has %d rows, at most 2", len(heads))
		return nil
	}
	second := heads[1].elements()
	next := 0
	for g, c := range heads[0].elements() {
		if c.get("scope") != "colgroup" {
			if _, part := c.attr("data-hp-part"); part {
				r.addf("§3.8: part column %s is in the first of two head rows", c.path())
			}
			if c.get("rowspan") != "2" {
				r.addf("§3.8: %s does not span both head rows", c.path())
			}
			cols = append(cols, tableColumn{group: g})
			continue
		}
		n, err := strconv.Atoi(c.get("colspan"))
		if err != nil || n < 1 || strconv.Itoa(n) != c.get("colspan") || next+n > len(second) {
			r.addf("§3.8: colgroup %s spans %q columns, but the second head row has %d left", c.path(), c.get("colspan"), len(second)-next)
			return nil
		}
		for _, p := range second[next : next+n] {
			label, part := p.attr("data-hp-part")
			if !part {
				r.addf("§3.8: %s under a colgroup is not a part column", p.path())
			}
			partHead(p)
			cols = append(cols, tableColumn{true, label, g})
		}
		next += n
	}
	if next != len(second) {
		r.addf("§3.8: the second head row has %d cells, but its colgroups span %d", len(second), next)
	}
	return cols
}

// joinedValues returns the value of each series in a body row's cells,
// mapped through cols: a plain cell's text, or a group of part cells
// joined as §3.5 joins parts (a missing part left out, all missing giving
// "–"). It never splits a value, so a value whose parts no cells can
// produce (one holding a part written as "–") does not match. Only a cell
// in the missing form is a missing part: an empty cell is an empty part.
func joinedValues(cells []*xnode, cols []tableColumn) []string {
	var out []string
	for i := 0; i < len(cells); {
		if !cols[i].part {
			out = append(out, cellValues(cells[i:i+1])...)
			i++
			continue
		}
		var labels, vals []string
		var has []bool
		for g := cols[i].group; i < len(cells) && cols[i].part && cols[i].group == g; i++ {
			got := cellValues(cells[i : i+1])
			if len(got) != 1 {
				continue // not a td
			}
			labels, vals, has = append(labels, cols[i].label), append(vals, got[0]), append(has, got[0] != missing)
		}
		out = append(out, specJoin(labels, vals, has))
	}
	return out
}

// specJoin joins parts by the rule of §3.5, written out apart from the
// renderer's joinParts so that the check does not share its bugs: each
// part with a value (has[i]) as "{label} {value}" (the value alone for an
// empty label), joined by "; ", and "–" when none has a value.
func specJoin(labels, vals []string, has []bool) string {
	var parts []string
	for i, v := range vals {
		switch {
		case !has[i]:
		case labels[i] == "":
			parts = append(parts, v)
		default:
			parts = append(parts, labels[i]+" "+v)
		}
	}
	if len(parts) == 0 {
		return "–"
	}
	return strings.Join(parts, "; ")
}

// cellValues returns the text of each td in cells, with the missing-value
// form (§3.8) read as the "–" that the metadata writes for it.
func cellValues(cells []*xnode) []string {
	var out []string
	for _, c := range cells {
		if c.name != "td" {
			continue
		}
		if len(query(c, "td > span.hp-sr")) > 0 {
			out = append(out, missing)
			continue
		}
		out = append(out, c.text())
	}
	return out
}

// xmlChars drops what XML 1.0 cannot carry, as the renderer does in
// markup (spec.md §3.6; Appendix B's _xml_chars).
func xmlChars(s string) string {
	return strings.Map(func(c rune) rune {
		if c == '\t' || c == '\n' || c == '\r' || c >= 0x20 && c <= 0xD7FF || c >= 0xE000 && c <= 0xFFFD || c >= 0x10000 {
			return c
		}
		return -1
	}, s)
}

// assertSpec fails tb with every violation of chart (and table).
func assertSpec(tb testing.TB, name string, chart, table []byte) {
	tb.Helper()
	for _, v := range checkSpec(chart, table) {
		tb.Errorf("%s: %s", name, v)
	}
}

// TestGoldensMeetSpec runs the universal spec checks on every golden
// chart and its table.
func TestGoldensMeetSpec(t *testing.T) {
	for _, gc := range goldenCases {
		t.Run(gc.name, func(t *testing.T) {
			c := gc.chart()
			table, err := c.Table()
			if err != nil {
				t.Fatal(err)
			}
			assertSpec(t, gc.name, mustRender(t, c), []byte(table))
			s := *c
			s.Standalone = true
			assertSpec(t, gc.name+" standalone", mustRender(t, &s), nil)
		})
	}
}

// TestSpecCheckCatchesViolations makes sure the checker is not vacuous:
// each mutation of a valid chart must be reported.
func TestSpecCheckCatchesViolations(t *testing.T) {
	c := &Chart{
		ID: "lt", Title: "Latency", Width: 240, Height: 120, Animate: true,
		Marks: []Mark{Line{Name: "p50", X: minutes(3, 10), Y: []float64{42, 45, 41}}},
	}
	good := mustRender(t, c)
	table, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	if v := checkSpec(good, []byte(table)); len(v) > 0 {
		t.Fatalf("valid chart reported: %v", v)
	}
	mutations := []struct{ name, from, to string }{
		{"raw CR", "<title id=\"lt-title\">Latency", "<title id=\"lt-title\">Lat\rency"},
		{"version", `data-hp="1"`, `data-hp=""`},
		{"transform on a tick", `<text class="hp-tick"`, `<text transform="rotate(-45)" class="hp-tick"`},
		{"rounded domain", `data-hp-y="linear 40 46"`, `data-hp-y="linear 40.0 46"`},
		{"reversed domain", `data-hp-y="linear 40 46"`, `data-hp-y="linear 46 40"`},
		{"missing key", `"k":"2026-03-03T14:10:00Z",`, ``},
		{"key outside domain", `"k":"2026-03-03T14:10:00Z"`, `"k":"2026-03-03T15:10:00Z"`},
		{"non-canonical key", `"k":"2026-03-03T14:10:00Z"`, `"k":"2026-03-03T14:10:00.000Z"`},
		{"foreign id", `id="lt-s-2e119f3a"`, `id="other"`},
		{"style", `<g class="hp-hover"`, `<g style="x" class="hp-hover"`},
		{"on* attribute", `<g class="hp-hover"`, `<g onclick="x()" class="hp-hover"`},
		{"focus ring", `<metadata`, `<circle class="hp-focus"/><metadata`},
		{"active mark", `<metadata`, `<circle data-hp-active=""/><metadata`},
	}
	for _, m := range mutations {
		if !bytes.Contains(good, []byte(m.from)) {
			t.Fatalf("%s: %q not in the chart:\n%s", m.name, m.from, good)
		}
		bad := bytes.Replace(good, []byte(m.from), []byte(m.to), 1)
		if v := checkSpec(bad, []byte(table)); len(v) == 0 {
			t.Errorf("%s: not reported", m.name)
		}
	}
	for _, m := range []struct{ name, from, to string }{
		{"table id", `id="lt-table"`, `id="x-table"`},
		{"row id", `id="lt-r-`, `id="lt-x-`},
		{"row count", `</tbody>`, `<tr id="lt-r-0"><th scope="row">x</th></tr></tbody>`},
		{"value differs", `<td>42</td>`, `<td>999</td>`},
		{"missing value", `<td>42</td>`, `<td>` + missingCell + `</td>`},
		{"heading differs", `<th scope="row">Mar 3, 2026 2:00 PM</th>`, `<th scope="row">bogus</th>`},
		{"extra cell", `<td>42</td>`, `<td>42</td><td>42</td>`},
	} {
		if !strings.Contains(string(table), m.from) {
			t.Fatalf("%s: %q not in the table:\n%s", m.name, m.from, table)
		}
		bad := strings.Replace(string(table), m.from, m.to, 1)
		if v := checkSpec(good, []byte(bad)); len(v) == 0 {
			t.Errorf("%s: not reported", m.name)
		}
	}
	// Rows out of the metadata's (axis) order.
	trs := regexp.MustCompile(`<tr id="lt-r-[^"]*">.*?</tr>`).FindAllString(string(table), -1)
	if len(trs) != 3 {
		t.Fatalf("want 3 body rows, got %d:\n%s", len(trs), table)
	}
	swapped := strings.Replace(string(table), trs[0]+trs[1], trs[1]+trs[0], 1)
	if swapped == string(table) {
		t.Fatal("rows not swapped")
	}
	if v := checkSpec(good, []byte(swapped)); len(v) == 0 {
		t.Error("swapped rows: not reported")
	}
	// The same for a chart of only dots, whose columns are the server's.
	d := &Chart{ID: "sc", Width: 240, Height: 120, Marks: []Mark{Dot{Name: "a", X: Floats{1, 2}, Y: []float64{3, 4}}}}
	dots := mustRender(t, d)
	dt, err := d.Table()
	if err != nil {
		t.Fatal(err)
	}
	if v := checkSpec(dots, []byte(dt)); len(v) > 0 {
		t.Fatalf("valid dot chart reported: %v", v)
	}
	// A point's row header is not compared with its heading, which is the
	// server's words (Dot.XFormat), so a header that differs passes.
	for _, m := range []struct {
		name, from, to string
		bad            bool
	}{
		{"dot value differs", `<td>3</td>`, `<td>5</td>`, true},
		{"dot heading differs", `<th scope="row">1</th>`, `<th scope="row">7</th>`, false},
	} {
		if !strings.Contains(string(dt), m.from) {
			t.Fatalf("%s: %q not in the table:\n%s", m.name, m.from, dt)
		}
		if v := checkSpec(dots, []byte(strings.Replace(string(dt), m.from, m.to, 1))); len(v) > 0 != m.bad {
			t.Errorf("%s: reported %v, want %v", m.name, v, m.bad)
		}
	}
	// Annotations (W13): g.hp-annot's place and clip, the -a- ids, and no
	// transform on it, in it, or above an hp-xa element.
	an := mustRender(t, &Chart{ID: "an", Width: 240, Height: 120, Marks: []Mark{
		Line{Name: "a", X: Floats{0, 10}, Y: []float64{1, 2}},
		RuleX{X: Floats{5}, Labels: []string{"mid"}},
		SpanX{From: Floats{2}, To: Floats{4}},
	}})
	if v := checkSpec(an, nil); len(v) > 0 {
		t.Fatalf("valid annotated chart reported: %v", v)
	}
	group := regexp.MustCompile(`<g class="hp-annot".*?</g>`).Find(an)
	if group == nil {
		t.Fatalf("no g.hp-annot:\n%s", an)
	}
	moved := bytes.Replace(an, group, nil, 1)
	moved = bytes.Replace(moved, []byte(`<g class="hp-axis hp-axis-x"`), append(slices.Clip(group), `<g class="hp-axis hp-axis-x"`...), 1)
	if v := checkSpec(moved, nil); len(v) == 0 {
		t.Error("g.hp-annot after g.hp-marks: not reported")
	}
	for _, m := range []struct{ name, from, to string }{
		{"transform on g.hp-annot", `<g class="hp-annot"`, `<g transform="translate(1)" class="hp-annot"`},
		{"transform in g.hp-annot", `<path id="an-a-`, `<path transform="scale(2)" id="an-a-`},
		{"no clip on g.hp-annot", `<g class="hp-annot" clip-path="url(#an-clip)"`, `<g class="hp-annot"`},
		{"rule id", `<line id="an-a-`, `<line id="an-b-`},
		{"span id", `<path id="an-a-`, `<path id="an-s-`},
		{
			"transform above an hp-xa element",
			`<g class="hp-axis hp-axis-y" aria-hidden="true">`,
			`<g class="hp-axis hp-axis-y" aria-hidden="true" transform="translate(1)"><line class="hp-xa" x1="1" x2="1" y1="0" y2="1"/>`,
		},
	} {
		if !bytes.Contains(an, []byte(m.from)) {
			t.Fatalf("%s: %q not in the chart:\n%s", m.name, m.from, an)
		}
		if v := checkSpec(bytes.Replace(an, []byte(m.from), []byte(m.to), 1), nil); len(v) == 0 {
			t.Errorf("%s: not reported", m.name)
		}
	}
	// The overlay (ADR 0008): g.hp-overlay straight after g.hp-marks, with
	// the plot's clip, holding only shapes, and no transform on it or in it.
	ov := mustRender(t, &Chart{ID: "ov", Width: 240, Height: 120, Marks: []Mark{
		Dot{Name: "a", X: Floats{0, 10}, Y: []float64{1, 2}},
		Shape{Figures: []Figure{ShapeLine(5, 1, 5, 2)}, Over: true},
	}})
	if v := checkSpec(ov, nil); len(v) > 0 {
		t.Fatalf("valid overlay chart reported: %v", v)
	}
	overlay := regexp.MustCompile(`<g class="hp-overlay".*?</g>`).Find(ov)
	if overlay == nil {
		t.Fatalf("no g.hp-overlay:\n%s", ov)
	}
	late := bytes.Replace(ov, overlay, nil, 1)
	late = bytes.Replace(late, []byte(`<g class="hp-hover"`), append(slices.Clip(overlay), `<g class="hp-hover"`...), 1)
	if v := checkSpec(late, nil); len(v) == 0 {
		t.Error("g.hp-overlay away from g.hp-marks: not reported")
	}
	// Inside g.hp-marks, as its last child: not a child of the root.
	inside := bytes.Replace(ov, append([]byte("</g>"), overlay...), append(slices.Clip(overlay), "</g>"...), 1)
	if bytes.Equal(inside, ov) {
		t.Fatal("g.hp-overlay not moved into g.hp-marks")
	}
	if v := checkSpec(inside, nil); len(v) == 0 {
		t.Error("g.hp-overlay inside g.hp-marks: not reported")
	}
	for _, m := range []struct{ name, from, to string }{
		{"transform on g.hp-overlay", `<g class="hp-overlay"`, `<g transform="translate(1)" class="hp-overlay"`},
		{"transform in g.hp-overlay", `<path class="hp-shape`, `<path transform="scale(2)" class="hp-shape`},
		{"no clip on g.hp-overlay", `<g class="hp-overlay" clip-path="url(#ov-clip)"`, `<g class="hp-overlay"`},
		{"not a shape in g.hp-overlay", `<path class="hp-shape`, `<circle r="1"/><path class="hp-shape`},
	} {
		if !bytes.Contains(ov, []byte(m.from)) {
			t.Fatalf("%s: %q not in the chart:\n%s", m.name, m.from, ov)
		}
		if v := checkSpec(bytes.Replace(ov, []byte(m.from), []byte(m.to), 1), nil); len(v) == 0 {
			t.Errorf("%s: not reported", m.name)
		}
	}
}

// symbolMutations are changes to the d of a dot drawn as a symbol, whose d
// is M{cx},{cy}H{cx}V{cy}M{x},{y}L{x},{y}…Z, and whether each breaks §3.3.
// The checker's Python tests have the same ones.
var symbolMutations = []struct {
	name     string
	re, with string
	bad      bool
}{
	{"the outline alone", `^M[^M]*`, "", true},
	{"the center alone", `^(M[^M]*).*`, "$1", true},
	{"the center elsewhere", `H`, "H1", true},
	{"the middle's y elsewhere", `V`, "V1", true},
	{"no V", `V[^M]*`, "", true},
	{"relative lines", `L`, "l", true},
	{"an open outline", `Z$`, "", true},
	{"a curve", `Z$`, "Q1,1,2,2Z", true},
	{"an exponent", `Z$`, "L1e1,2Z", true},
	{"two corners", `(M[^M]*M[^L]*L[^L]*).*`, "${1}Z", true},
	{"implicit lines", `L`, " ", true},
	{"spaces for commas", `,`, " ", false},
	{"spaces between commands", `([HVMLZ])`, " $1 ", false},
	{"two outlines", `$`, "M1,1L2,1L2,2Z", false},
}

// mutateSymbols applies m to the d of every path.hp-dot of chart.
func mutateSymbols(chart []byte, re, with string) []byte {
	d := regexp.MustCompile(`(<path class="hp-dot[^"]*" d=")([^"]*)`)
	return d.ReplaceAllFunc(chart, func(b []byte) []byte {
		m := d.FindSubmatch(b)
		return append(slices.Clip(m[1]), regexp.MustCompile(re).ReplaceAll(m[2], []byte(with))...)
	})
}

// TestSpecCheckSymbols checks the d of dots drawn as symbols (§3.3) on the
// dot-symbols-xy reference.
func TestSpecCheckSymbols(t *testing.T) {
	good := readFile(t, "../spec/conformance/dot-symbols-xy/chart.svg")
	if v := checkSpec(good, nil); len(v) > 0 {
		t.Fatalf("the reference reported: %v", v)
	}
	for _, m := range symbolMutations {
		bad := mutateSymbols(good, m.re, m.with)
		if bytes.Equal(bad, good) {
			t.Fatalf("%s: nothing changed", m.name)
		}
		if v := checkSpec(bad, nil); len(v) > 0 != m.bad {
			t.Errorf("%s: reported %v, want %v", m.name, v, m.bad)
		}
	}
}

// TestSpecCheckExternalReferences checks the §3.6 rule that a chart
// refers to nothing outside itself, with the same cases as
// spec/hpcheck/test_hpcheck.py, so the Go and Python checkers agree. The
// references that stay inside the chart must pass.
func TestSpecCheckExternalReferences(t *testing.T) {
	c := &Chart{
		ID: "lt", Title: "Latency", Width: 240, Height: 120,
		Marks: []Mark{Line{Name: "p50", X: minutes(3, 10), Y: []float64{42, 45, 41}}},
	}
	good := mustRender(t, c)
	const hover = `<g class="hp-hover"`
	const clip = `clip-path="url(#lt-clip)"`
	tests := []struct {
		name, from, to string
		bad            bool
	}{
		{"javascript: link", hover, `<a href="javascript:x()"><text>x</text></a>` + hover, true},
		{"external image", hover, `<image href="https://x.example/i.png"/>` + hover, true},
		{"external use", hover, `<use xlink:href="https://x.example/s.svg#a"/>` + hover, true},
		{"relative src", hover, `<g src="i.png"/>` + hover, true},
		{"external paint", hover, `<g fill="url(https://x.example/f)" class="hp-hover"`, true},
		{"quoted external paint", hover, `<g fill="url('https://x.example/f')" class="hp-hover"`, true},
		{"url() to no id", clip, `clip-path="url(#lt-nope)"`, true},
		{"unclosed url()", clip, `clip-path="url(#lt-clip"`, true},
		{"second url() external", clip, `clip-path="url(#lt-clip) url(https://x.example/c)"`, true},
		{"use of an id", hover, `<use href="#lt-clip"/>` + hover, false},
		{"quoted url() to an id", clip, `clip-path="url(&quot;#lt-clip&quot;)"`, false},
		{"spaced URL() to an id", clip, `clip-path="URL( #lt-clip )"`, false},
		{"plain paint", hover, `<g fill="currentColor" class="hp-hover"`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !bytes.Contains(good, []byte(tt.from)) {
				t.Fatalf("%q not in the chart:\n%s", tt.from, good)
			}
			v := checkSpec(bytes.Replace(good, []byte(tt.from), []byte(tt.to), 1), nil)
			got := slices.ContainsFunc(v, func(m string) bool { return strings.HasPrefix(m, "§3.6:") })
			if got != tt.bad {
				t.Errorf("§3.6 reported = %v, want %v: %v", got, tt.bad, v)
			}
		})
	}
}

// TestTableRowsMatchMetadata pins two cases where the table listed rows
// that the metadata leaves out (spec.md §3.8: one row per metadata row):
// a line on a band axis with categories that have no value, and a
// scatter point with a missing y.
func TestTableRowsMatchMetadata(t *testing.T) {
	for _, c := range []*Chart{
		{ID: "lb", Marks: []Mark{Line{Name: "a", X: Categories{"p", "q", "r"}, Y: []float64{nan, 2, nan}}}},
		{ID: "sc", Marks: []Mark{Dot{Name: "a", X: Floats{1, 2, 3}, Y: []float64{1, nan, 3}}}},
	} {
		table, err := c.Table()
		if err != nil {
			t.Fatal(err)
		}
		assertSpec(t, c.ID, mustRender(t, c), []byte(table))
	}
}
