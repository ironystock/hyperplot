package main

import (
	"html"
	"math"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/plot"
)

// The annotations page's endpoints, one test per mode it wires, and the
// claims its static cards make about rules, domains and formats.

func TestAnnotationsPage(t *testing.T) { testPage(t, &annotationsPage) }

// TestAnnotationsCourtHeat checks what the binned court card says: one
// cell per bin with shots and none for an empty bin, each in a step of
// the ramp; the court in g.hp-overlay, after the cells, with no g.hp-annot
// left under them; rows with no color key (slot 0); the ramp's steps in
// the legend; a foot the same pixels both ways; and the description.
func TestAnnotationsCourtHeat(t *testing.T) {
	svg := annotationsRender(t, annotationsCourtHeat)
	cells := annotationsCourtHeat(sample).Marks[0].(plot.Cells)
	counted := 0
	for _, v := range cells.Values {
		if !math.IsNaN(v) {
			counted++
		}
	}
	if len(cells.Values) != 100 || counted == 0 || counted == 100 {
		t.Fatalf("court heat: %d of %d bins with shots; want some empty", counted, len(cells.Values))
	}
	if n := strings.Count(svg, `class="hp-cell hp-q`); n != counted {
		t.Errorf("court heat: %d cells drawn, %d bins with shots", n, counted)
	}
	if got := cells.Thresholds; len(got) != 4 || got[0] != 5 || got[3] != 20 {
		t.Errorf("court heat: thresholds %v, want 5 to 20", got)
	}
	marks := strings.Index(svg, `<g class="hp-marks"`)
	overlay := strings.Index(svg, `<g class="hp-overlay"`)
	if marks < 0 || overlay < marks || strings.Contains(svg, `class="hp-annot"`) {
		t.Errorf("court heat: want the court in g.hp-overlay after g.hp-marks, and no g.hp-annot")
	}
	if n := strings.Count(svg[overlay:], `<path class="hp-shape hp-xa"`); n != 1 {
		t.Errorf("court heat: %d shape paths over the cells, want the court's one", n)
	}
	if n := strings.Count(svg, `[0,"shots",`); n != counted {
		t.Errorf("court heat: %d tooltip rows without a color key, want %d", n, counted)
	}
	if n := strings.Count(svg, `<rect class="hp-key hp-q`); n != 5 {
		t.Errorf("court heat: %d ramp keys in the legend, want 5", n)
	}
	m := regexp.MustCompile(`data-hp-plot="(\S+) (\S+) (\S+) (\S+)"`).FindStringSubmatch(svg)
	if m == nil {
		t.Fatal("court heat: no data-hp-plot")
	}
	var p [4]float64
	for i := range p {
		p[i], _ = strconv.ParseFloat(m[i+1], 64)
	}
	if kx, ky := (p[2]-p[0])/50, (p[3]-p[1])/47; math.Abs(kx-ky) >= 0.005 {
		t.Errorf("court heat: %.4f px per foot across, %.4f up; want them equal", kx, ky)
	}
	if d := annotationsDesc(svg); !strings.HasPrefix(d, "Heatmap") || !strings.Contains(d, "Drawn over a basketball half court.") {
		t.Errorf("court heat: description %q", d)
	}
}

// TestAnnotationsCourt checks what the court card says: the shapes are
// two paths under the dots (one a wash), with no slot or legend entry;
// a foot spans the same pixels across and up, so the hoop is round; the
// plot narrowed about the center of the usual one; and the description
// names the court.
func TestAnnotationsCourt(t *testing.T) {
	court := annotationsRender(t, annotationsCourt)
	paths := regexp.MustCompile(`<path class="(hp-shape[^"]*)" d="([^"]*)"`).FindAllStringSubmatch(court, -1)
	if len(paths) != 2 || paths[0][1] != "hp-shape hp-shape-fill hp-xa" || paths[1][1] != "hp-shape hp-xa" {
		t.Fatalf("court: shape paths %v, want the key's wash, then the lines", paths)
	}
	if strings.Index(court, `class="hp-annot"`) > strings.Index(court, `class="hp-marks"`) {
		t.Error("court: the shapes are not under the dots")
	}
	if n := strings.Count(court, `class="hp-legend-item"`); n != 2 || strings.Contains(court, "hp-s3") {
		t.Errorf("court: %d legend entries, want made and missed only", n)
	}
	plotBox := func(body string) (l, top, r, b float64) {
		m := regexp.MustCompile(`data-hp-plot="(\S+) (\S+) (\S+) (\S+)"`).FindStringSubmatch(body)
		if m == nil {
			t.Fatal("no data-hp-plot")
		}
		v := make([]float64, 4)
		for i := range v {
			v[i], _ = strconv.ParseFloat(m[i+1], 64)
		}
		return v[0], v[1], v[2], v[3]
	}
	l, top, r, b := plotBox(court)
	if kx, ky := (r-l)/50, (b-top)/47; math.Abs(kx-ky) >= 0.005 {
		t.Errorf("court: %.4f px per foot across, %.4f up; want them equal", kx, ky)
	}
	free := annotationsCourt(sample)
	free.EqualScale = false
	body, err := free.Render()
	if err != nil {
		t.Fatal(err)
	}
	pl, pt, pr, pb := plotBox(string(body))
	if top != pt || b != pb || r-l >= pr-pl || math.Abs((l+r)/2-(pl+pr)/2) > 0.011 {
		t.Errorf("court: plot %v %v %v %v, want the usual %v %v %v %v narrowed about its center", l, top, r, b, pl, pt, pr, pb)
	}
	// The hoop: a circle drawn as two arcs whose radii agree.
	hoop := regexp.MustCompile(`A([0-9.]+),([0-9.]+),0,0,0,`).FindAllStringSubmatch(paths[1][2], -1)
	if len(hoop) == 0 {
		t.Fatal("court: no circle in the lines' path")
	}
	for _, a := range hoop {
		if a[1] != a[2] {
			t.Errorf("court: an arc with radii %s and %s, want a circle", a[1], a[2])
		}
	}
	if d := annotationsDesc(court); !strings.Contains(d, "Drawn over a basketball half court.") {
		t.Errorf("court: description %q", d)
	}
}

// annotationsRuleRE reads a drawn rule: x1, x2 and y1.
var annotationsRuleRE = regexp.MustCompile(`<line class="hp-rule" x1="([^"]+)" x2="([^"]+)" y1="([^"]+)"`)

// annotationsRules returns the drawn rules of a chart, each [x1, x2, y].
func annotationsRules(body string) [][]string {
	var rules [][]string
	for _, m := range annotationsRuleRE.FindAllStringSubmatch(body, -1) {
		rules = append(rules, m[1:])
	}
	return rules
}

// annotationsRender renders a chart func at sample.
func annotationsRender(t *testing.T, fn func(Frame) *plot.Chart) string {
	t.Helper()
	b, err := fn(sample).Render()
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// annotationsDesc returns a chart's description.
func annotationsDesc(body string) string {
	m := regexp.MustCompile(`<desc id="[^"]*">([^<]*)</desc>`).FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	return html.UnescapeString(m[1])
}

// annotationsTable returns a chart's table (the "View as table" markup).
func annotationsTable(t *testing.T, fn func(Frame) *plot.Chart) string {
	t.Helper()
	tb, err := fn(sample).Table()
	if err != nil {
		t.Fatal(err)
	}
	return string(tb)
}

// TestAnnotationsStatic checks what the static cards say: rules take no
// slot or legend entry and stretch a fitted y domain; one rule spans a
// band axis; a computed mean is in the description, not the table; a
// rule outside a fixed domain is not drawn; Format writes ticks, values
// and the description, and the rule's label matches.
func TestAnnotationsStatic(t *testing.T) {
	th := annotationsRender(t, annotationsThresholds)
	if n := len(annotationsRules(th)); n != 2 {
		t.Errorf("thresholds: %d rules drawn, want 2", n)
	}
	if n := strings.Count(th, ` data-hp-series="`); n != 1 {
		t.Errorf("thresholds: %d series; rules are not series", n)
	}
	// Three lines and two rules: three legend entries, slots 1 to 3.
	themes := annotationsRender(t, annotationsThemes)
	if n := strings.Count(themes, `class="hp-legend-item"`); n != 3 || len(annotationsRules(themes)) != 2 {
		t.Errorf("themes: %d legend entries and %d rules, want 3 and 2", n, len(annotationsRules(themes)))
	}
	if strings.Contains(themes, "hp-s4") {
		t.Error("themes: a rule took a color slot")
	}
	if !strings.Contains(th, `data-hp-y="linear 0 400"`) {
		t.Error("thresholds: the fitted y domain does not stretch to the 400 ms rule")
	}

	target := annotationsRender(t, annotationsTarget)
	if !strings.Contains(target, `data-hp-x="band"`) || len(annotationsRules(target)) != 1 ||
		!strings.Contains(target, `>target 40</text>`) {
		t.Error("target: want one labeled rule over a band axis")
	}

	avg := annotationsRender(t, annotationsAverage)
	ys := wave("egress", 48, 420, 160)
	var sum float64
	for _, v := range ys {
		sum += v
	}
	mean := strconv.FormatFloat(float64(int(sum/48+0.5)), 'f', -1, 64)
	if want := "Reference line mean " + mean + " Mbit/s at " + mean + " Mbit/s."; !strings.Contains(annotationsDesc(avg), want) {
		t.Errorf("average: description %q lacks %q", annotationsDesc(avg), want)
	}
	if tb := annotationsTable(t, annotationsAverage); strings.Contains(tb, "mean "+mean) || strings.Contains(tb, "Reference") {
		t.Error("average: the table lists the rule")
	}

	fixed := annotationsRender(t, annotationsFixedDomain)
	if rules := annotationsRules(fixed); len(rules) != 1 {
		t.Errorf("fixed domain: %d rules drawn, want 1 (110%% is outside the domain)", len(rules))
	}
	week := strconv.FormatInt(start.UnixMilli(), 10) + " " + strconv.FormatInt(start.AddDate(0, 0, 7).UnixMilli(), 10)
	if !strings.Contains(fixed, `data-hp-y="linear 0 100"`) || !strings.Contains(fixed, `data-hp-x="time `+week+`"`) {
		t.Error("fixed domain: y is not 0–100 or x not the week")
	}
	if d := annotationsDesc(fixed); strings.Contains(d, "never drawn") || !strings.Contains(d, "Reference line alert at 90%.") {
		t.Errorf("fixed domain: description %q", d)
	}

	formats := annotationsRender(t, annotationsFormats)
	for _, want := range []string{`>$10k</text>`, `>$40k</text>`, `>budget $40k</text>`, `"$42.25k"`} {
		if !strings.Contains(formats, want) {
			t.Errorf("formats: lacks %s", want)
		}
	}
	if tb := annotationsTable(t, annotationsFormats); !strings.Contains(tb, "$42.25k") {
		t.Error("formats: the table does not use Format")
	}
	if d := annotationsDesc(formats); !strings.Contains(d, "Reference line budget $40k at $40k.") {
		t.Errorf("formats: description %q", d)
	}
}

// TestAnnotationsStream reads frames as hx-sse would: the window moves a
// second a frame while y stays fixed, so the rule is drawn at the same
// place in every frame (spec/spec.md §6.8.3).
func TestAnnotationsStream(t *testing.T) {
	srv := httptest.NewServer(tickingServer(t))
	defer srv.Close()
	res, cancel := openStream(t, srv, "/annotations/stream/annotations-stream?hp-w=500", nil)
	defer cancel()
	defer res.Body.Close()
	msgs := readMessages(t, res.Body, 3)
	var rule []string
	prevEnd := int64(0)
	for i, m := range msgs {
		if !strings.Contains(m.data, ` id="annotations-stream"`) || !strings.Contains(m.data, `class="hp hp-anim"`) ||
			!strings.Contains(m.data, `width="500"`) || !strings.Contains(m.data, `data-hp-y="linear 0 100"`) {
			t.Errorf("message %d is not the animated chart, 500 wide, y fixed", i)
		}
		d := xDomainRE.FindStringSubmatch(m.data)
		if d == nil {
			t.Fatalf("message %d has no time domain", i)
		}
		end, _ := strconv.ParseInt(d[2], 10, 64)
		if end <= prevEnd {
			t.Errorf("message %d: the window did not move on", i)
		}
		prevEnd = end
		rules := annotationsRules(m.data)
		if len(rules) != 1 {
			t.Fatalf("message %d: %d rules", i, len(rules))
		}
		if len(rule) == 3 && rules[0][2] != rule[2] {
			t.Errorf("message %d: the rule moved from y %s to %s", i, rule[2], rules[0][2])
		}
		rule = rules[0]
		checkMarkup(t, "message", m.data, 1)
	}
}

// TestAnnotationsLiveInDomain checks that the live cards' data stays
// inside their fixed y domains for an hour of frames, so nothing is
// drawn clipped at the top.
func TestAnnotationsLiveInDomain(t *testing.T) {
	for s := range 3600 {
		f := Frame{Now: epoch.Add(time.Duration(s) * time.Second), Loc: time.UTC}
		for _, c := range []*plot.Chart{annotationsStream(f), annotationsPoll(f), annotationsReleases(f)} {
			var ys []float64
			switch m := c.Marks[0].(type) {
			case plot.Line:
				ys = m.Y
			case plot.Bar:
				ys = m.Y
			}
			for _, v := range ys {
				if d := c.Y.Domain; v < d[0] || v > d[1] {
					t.Fatalf("%s at %v: %v is outside %v", c.ID, f.Now, v, d)
				}
			}
		}
	}
}

// TestAnnotationsLive checks the stream card's box and its live endpoint.
func TestAnnotationsLive(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/annotations", nil).Body.String()
	want := `<div id="annotations-stream-body" class="chart box" hx-plot:autosize hx-get="/annotations/live/annotations-stream" hx-trigger="load, htmx:plot:resize" hx-swap="innerHTML">`
	if !strings.Contains(page, want) {
		t.Errorf("page lacks %s", want)
	}
	w := get(t, h, "/annotations/live/annotations-stream?hp-w=480", htmxRequest)
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.HasPrefix(body, `<div class="stream" hx-sse:connect="/annotations/stream/annotations-stream?hp-w=480" hx-swap="innerMorph">`) {
		t.Errorf("live: %d %.120s", w.Code, body)
	}
	checkMarkup(t, "live", body, 1)
}

// TestAnnotationsPoll checks the polled bars: the seeded tag is a 304, so
// is any poll in the same bucket; the next bucket has new bars and a new
// tag, with the capacity rule where it was.
func TestAnnotationsPoll(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/annotations", nil).Body.String()
	m := regexp.MustCompile(`<div id="annotations-poll-body" class="chart" hx-get="/annotations/chart/annotations-poll" hx-trigger="every 2s" hx-swap="innerMorph" hx-ptag="([^"]*)">`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the page has no polling box with a seeded hx-ptag")
	}
	seed := html.UnescapeString(m[1])
	if w := get(t, h, "/annotations/chart/annotations-poll", poll(seed)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("first poll with the seeded tag: %d, %d bytes; want a bodiless 304", w.Code, w.Body.Len())
	}
	first := get(t, h, "/annotations/chart/annotations-poll", poll("")).Body.String()
	now = epoch.Add(9 * time.Second)
	if w := get(t, h, "/annotations/chart/annotations-poll", poll(seed)); w.Code != http.StatusNotModified {
		t.Errorf("a poll in the same bucket: %d, want 304", w.Code)
	}
	now = epoch.Add(10 * time.Second)
	w := get(t, h, "/annotations/chart/annotations-poll", poll(seed))
	if next := w.Header().Get("HX-PTag"); w.Code != http.StatusOK || next == seed || next == "" {
		t.Fatalf("after the data moved on: %d, tag %q; want 200 and a new tag", w.Code, next)
	}
	next := w.Body.String()
	checkMarkup(t, "poll", next, 1)
	r0, r1 := annotationsRules(first), annotationsRules(next)
	if len(r0) != 1 || len(r1) != 1 || r0[0][2] != r1[0][2] {
		t.Errorf("the capacity rule moved: %v, then %v", r0, r1)
	}
	bars := regexp.MustCompile(`class="hp-bar"[^>]* d="([^"]*)"`)
	if a, b := bars.FindAllStringSubmatch(first, -1), bars.FindAllStringSubmatch(next, -1); len(a) != 5 || len(b) != 5 ||
		strings.Join(a[0], "") == strings.Join(b[0], "") && strings.Join(a[4], "") == strings.Join(b[4], "") {
		t.Errorf("the bars did not change between buckets: %d and %d bars", len(a), len(b))
	}
}

// TestAnnotationsSelect checks the detail panel: an hour of the chart
// draws its endpoints under the same budget rule; anything else is no
// selection, and untrusted values are never echoed.
func TestAnnotationsSelect(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/annotations", nil).Body.String()
	if want := `<div class="drill" hx-get="/annotations/detail/annotations-select" hx-trigger="htmx:plot:select"`; !strings.Contains(page, want) {
		t.Errorf("page lacks %s", want)
	}
	key := "2026-03-02T05:00:00Z"
	for _, tt := range []struct {
		params []string
		status string
		charts int
	}{
		{[]string{"hp-chart", "annotations-select", "hp-x", key, "hp-series", "errors"}, "Showing Error rate by endpoint, Mar 2, 5 AM.", 1},
		{[]string{"hp-chart", "annotations-select", "hp-x", key}, "Showing Error rate by endpoint, Mar 2, 5 AM.", 1},
		{[]string{"hp-chart", "annotations-select", "hp-x", "<svg onload=x>"}, "Nothing to show for that point.", 0},
		{[]string{"hp-chart", "annotations-brush", "hp-x", key}, "Nothing selected yet.", 0},
		{nil, "Nothing selected yet.", 0},
	} {
		target := "/annotations/detail/annotations-select"
		if tt.params != nil {
			target = query(target, tt.params...)
		}
		w := get(t, h, target, htmxRequest)
		body := w.Body.String()
		if want := `<p id="annotations-select-detail-status" class="status" role="status">` + html.EscapeString(tt.status) + `</p>`; w.Code != http.StatusOK || !strings.HasPrefix(body, want) {
			t.Errorf("%s: %d %.140s, want %s", target, w.Code, body, want)
		}
		if strings.Contains(body, "<svg onload") {
			t.Errorf("%s: echoes an untrusted value", target)
		}
		if got := len(annotationsRules(body)); got != tt.charts {
			t.Errorf("%s: %d rules in the detail, want %d", target, got, tt.charts)
		}
		checkMarkup(t, target, body, tt.charts)
	}
}

// TestAnnotationsBrush checks brush to zoom with the rules kept: every
// zoom draws both rules, since they count in the fitted y domain.
func TestAnnotationsBrush(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/annotations", nil).Body.String()
	if want := `<div class="zoom" hx-plot:brush hx-get="/annotations/chart/annotations-brush" hx-trigger="htmx:plot:brush"`; !strings.Contains(page, want) {
		t.Errorf("page lacks %s", want)
	}
	for _, tt := range []struct {
		params []string
		code   int
	}{
		{[]string{"hp-chart", "annotations-brush", "hp-x0", "2026-03-06T00:00:00Z", "hp-x1", "2026-03-06T08:00:00Z"}, 200},
		{[]string{"hp-x0", "2026-03-10T03:00:00Z", "hp-x1", "2026-03-10T03:00:00.001Z"}, 200}, // widened to six hours
		{nil, 200},
		{[]string{"hp-x0", "1", "hp-x1", "2"}, 204},
	} {
		target := "/annotations/chart/annotations-brush"
		if tt.params != nil {
			target = query(target, tt.params...)
		}
		w := get(t, h, target, htmxRequest)
		if w.Code != tt.code {
			t.Errorf("%s: status %d, want %d", target, w.Code, tt.code)
			continue
		}
		if tt.code != 200 {
			continue
		}
		body := w.Body.String()
		checkMarkup(t, target, body, 1)
		if n := len(annotationsRules(body)); n != 2 {
			t.Errorf("%s: %d rules drawn, want both", target, n)
		}
		if !strings.Contains(body, `data-hp-y="linear 0 400"`) {
			t.Errorf("%s: y does not reach the 400 ms rule", target)
		}
		if !strings.Contains(body, `<hx-partial hx-target="#annotations-brush-status" hx-swap="innerHTML">`) {
			t.Errorf("%s: no status partial", target)
		}
	}
}

// TestAnnotationsAutosize checks both sized cards: the rule spans the
// plot to its right edge at every width.
func TestAnnotationsAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct{ target, size, title string }{
		{"/annotations/chart/annotations-autosize?hp-w=500", `viewBox="0 0 500 260"`, "drawn 500 px wide"},
		{"/annotations/chart/annotations-autosize?hp-w=900", `viewBox="0 0 900 260"`, "drawn 900 px wide"},
		{"/annotations/chart/annotations-autosize-both?hp-w=420&hp-h=280", `viewBox="0 0 420 280"`, "drawn at 420 × 280 px"},
	} {
		body := get(t, h, tt.target, htmxRequest).Body.String()
		if !strings.Contains(body, tt.size) || !strings.Contains(body, tt.title) {
			t.Errorf("%s: not %s with %q", tt.target, tt.size, tt.title)
		}
		rules := annotationsRules(body)
		plotRight := regexp.MustCompile(`data-hp-plot="\S+ \S+ (\S+) `).FindStringSubmatch(body)
		if len(rules) != 1 || plotRight == nil || rules[0][1] != plotRight[1] {
			t.Errorf("%s: rule %v does not end at the plot's right edge %v", tt.target, rules, plotRight)
		}
		checkMarkup(t, tt.target, body, 1)
	}
}

// TestAnnotationsThemes checks the themes card's links.
func TestAnnotationsThemes(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/annotations?palette=trace", nil).Body.String()
	nav := regexp.MustCompile(`(?s)<nav class="card-themes".*?</nav>`).FindString(page)
	for _, want := range []string{
		`href="annotations?theme=light#ex-annotations-themes"`, `href="annotations?theme=dark#ex-annotations-themes"`,
		`href="annotations?palette=trace#ex-annotations-themes"`,
	} {
		if !strings.Contains(nav, want) {
			t.Errorf("themes card lacks %s", want)
		}
	}
}

// annotationsXARE reads a drawn x annotation: a RuleX line or a SpanX
// path, its id, its classes and its left x.
var annotationsXARE = regexp.MustCompile(`<(?:line|path) id="([^"]+)" class="(hp-rule hp-rule-x hp-xa|hp-span hp-xa)([^"]*)" (?:x1|d)="M?([-0-9.]+)`)

// annotationsXA returns a chart's x annotations: id to [kind, classes, x].
func annotationsXA(body string) map[string][3]string {
	out := map[string][3]string{}
	for _, m := range annotationsXARE.FindAllStringSubmatch(body, -1) {
		out[m[1]] = [3]string{m[2], strings.TrimSpace(m[3]), m[4]}
	}
	return out
}

// annotationsCount counts a chart's elements of each annotation kind.
func annotationsCount(body string) (rules, spans, labels int) {
	return strings.Count(body, `class="hp-rule hp-rule-x hp-xa`),
		strings.Count(body, `class="hp-span`),
		strings.Count(body, `class="hp-label hp-rule-label`)
}

// TestAnnotationsXStatic checks what the RuleX, SpanX and SpanY cards
// say: a label that fits neither side is left to the description; a
// short range is 1 px wide and a reversed one is not drawn; spans cover
// whole bands; SpanY sits under stacked bars; and the game card's
// classes are on its spans and rules, not their labels.
func TestAnnotationsXStatic(t *testing.T) {
	deploys := annotationsRender(t, annotationsDeploys)
	if r, _, l := annotationsCount(deploys); r != 4 || l != 3 {
		t.Errorf("deploys: %d rules and %d labels, want 4 and 3 (the rollback's dropped)", r, l)
	}
	if !strings.Contains(deploys, `text-anchor="end" fill="currentColor" fill-opacity="0.7">v2.6</text>`) {
		t.Error("deploys: v2.6's label is not flipped left at the edge")
	}
	if d := annotationsDesc(deploys); !strings.Contains(d, "rollback at Mar 2, 2026 2:25 PM") {
		t.Errorf("deploys: description %q does not name the rollback", d)
	}

	windows := annotationsRender(t, annotationsWindows)
	spans := regexp.MustCompile(`class="hp-span hp-xa" d="M([-0-9.]+),\S+?H([-0-9.]+)V`).FindAllStringSubmatch(windows, -1)
	if len(spans) != 3 {
		t.Fatalf("windows: %d spans, want 3 (the reversed one is not drawn)", len(spans))
	}
	x0, _ := strconv.ParseFloat(spans[2][1], 64)
	x1, _ := strconv.ParseFloat(spans[2][2], 64)
	if x1-x0 != 1 {
		t.Errorf("windows: the restart is %v px wide, want 1", x1-x0)
	}
	if d := annotationsDesc(windows); strings.Contains(d, "never drawn") || !strings.Contains(d, "restart from") {
		t.Errorf("windows: description %q", d)
	}

	bands := annotationsRender(t, annotationsBands)
	if r, s, _ := annotationsCount(bands); r != 1 || s != 1 || !strings.Contains(bands, `data-hp-x="band"`) {
		t.Errorf("bands: %d rules and %d spans, want one of each on a band axis", r, s)
	}
	if d := annotationsDesc(bands); !strings.Contains(d, "Marked: sale at Wed. Shaded: weekend from Sat to Sun.") {
		t.Errorf("bands: description %q", d)
	}

	zone := annotationsRender(t, annotationsTargetZone)
	if !strings.Contains(zone, `class="hp-span" d="`) || strings.Contains(zone, "hp-span hp-xa") ||
		len(annotationsRules(zone)) != 1 || strings.Index(zone, `class="hp-annot"`) > strings.Index(zone, `class="hp-marks"`) {
		t.Error("target zone: want a SpanY (not x-anchored) under the bars, beside one RuleY")
	}

	game := annotationsRender(t, annotationsGame)
	xa := annotationsXA(game)
	count := map[string]int{}
	for _, v := range xa {
		count[v[0]+" "+v[1]]++
	}
	want := map[string]int{
		"hp-rule hp-rule-x hp-xa period": 3, "hp-span hp-xa pp-edm": 3,
		"hp-span hp-xa pp-tor": 1, "hp-span hp-xa ": 1,
	}
	if len(count) != len(want) {
		t.Errorf("game: annotations %v, want %v", count, want)
	}
	for k, n := range want {
		if count[k] != n {
			t.Errorf("game: %d of %q, want %d", count[k], k, n)
		}
	}
	if _, _, l := annotationsCount(game); l != 3 {
		t.Errorf("game: %d labels, want the three periods'", l)
	}
	for _, label := range regexp.MustCompile(`<text [^>]*hp-rule-label[^>]*>`).FindAllString(game, -1) {
		if strings.Contains(label, "period") || strings.Contains(label, "pp-") {
			t.Errorf("game: a label carries an author class: %s", label)
		}
	}
	right := regexp.MustCompile(`data-hp-plot="\S+ \S+ (\S+) `).FindStringSubmatch(game)
	if !strings.Contains(game, `data-hp-x="linear 0 65"`) || right == nil || !strings.Contains(game, "H"+right[1]+"V") {
		t.Errorf("game: x is not 0–65, or overtime does not reach the plot's right edge %v", right)
	}
	for _, rule := range []string{
		".hp .hp-span.pp-edm { fill: var(--team-edm); fill-opacity: .15 }",
		".hp .hp-span.pp-tor { fill: var(--team-tor); fill-opacity: .15 }",
		".hp .hp-rule.period {",
	} {
		i, media := strings.Index(appCSS, rule), strings.Index(appCSS, "@media (forced-colors: none) {")
		if i < 0 || media < 0 || media > i {
			t.Errorf("app.css lacks %s inside @media (forced-colors: none)", rule)
		}
	}
}

// TestAnnotationsReleasesSlide checks that the sliding card's rules and
// spans are anchored to their instants: an annotation keeps its id and
// its instant from one second to the next (the plot's right edge moves
// with the tick labels, so pixels alone would not show it), one that
// disappears had already left through the left edge, and one that
// appears enters at the right edge.
func TestAnnotationsReleasesSlide(t *testing.T) {
	geomRE := regexp.MustCompile(`data-hp-plot="(\S+) \S+ (\S+) \S+" data-hp-x="time (\d+) (\d+)"`)
	// instants returns each x annotation's instant in ms, and the
	// window's ends and the width of a pixel, in ms.
	instants := func(f Frame) (at map[string]float64, d0, d1, px float64) {
		b, err := annotationsReleases(f).Render()
		if err != nil {
			t.Fatal(err)
		}
		body := string(b)
		if strings.Contains(regexp.MustCompile(`(?s)<g class="hp-annot".*?</g>`).FindString(body), "transform") {
			t.Fatalf("at %v: a transform inside g.hp-annot", f.Now)
		}
		g := geomRE.FindStringSubmatch(body)
		if g == nil {
			t.Fatalf("at %v: no plot or time domain", f.Now)
		}
		var v [4]float64
		for k := range v {
			v[k], _ = strconv.ParseFloat(g[k+1], 64)
		}
		l, r, d0, d1 := v[0], v[1], v[2], v[3]
		px = (d1 - d0) / (r - l)
		at = map[string]float64{}
		for id, a := range annotationsXA(body) {
			x, _ := strconv.ParseFloat(a[2], 64)
			at[id] = d0 + (x-l)*px
		}
		return at, d0, d1, px
	}
	prev, prev0, _, _ := instants(sample)
	entered, left := 0, 0
	for s := 1; s <= 120; s++ {
		cur, d0, d1, px := instants(Frame{Now: sample.Now.Add(time.Duration(s) * time.Second), Loc: time.UTC})
		for id, ms := range cur {
			p, ok := prev[id]
			switch {
			case !ok:
				entered++
				if ms < d1-1000-2*px {
					t.Errorf("at +%ds: %s appeared at %v, not at the right edge %v", s, id, ms, d1)
				}
			case math.Abs(ms-p) > 2*px:
				t.Errorf("at +%ds: %s moved from %v to %v", s, id, p, ms)
			}
		}
		for id, ms := range prev {
			if _, ok := cur[id]; !ok {
				left++
				if ms > prev0+px {
					t.Errorf("at +%ds: %s vanished from inside the plot (%v, window from %v)", s, id, ms, prev0)
				}
			}
		}
		prev, prev0 = cur, d0
	}
	if entered == 0 || left == 0 {
		t.Errorf("in two minutes, %d annotations entered and %d left", entered, left)
	}
}

// TestAnnotationsIncidentsBrush zooms into an incident: every annotation
// is still written and the clip cuts it, but only those inside the zoom
// get labels and a place in the description; a span that crosses the
// zoom's left edge loses its label.
func TestAnnotationsIncidentsBrush(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct {
		x0, x1         string
		labels         int
		desc, notInDsc string
	}{
		{"2026-03-10T12:00:00Z", "2026-03-11T12:00:00Z", 2, "Marked: v3.2 at", "v3.1"},
		{"2026-03-10T22:00:00Z", "2026-03-11T10:00:00Z", 0, "Shaded: INC-118 from", "v3.2"},
	} {
		target := query("/annotations/chart/annotations-incidents", "hp-chart", "annotations-incidents", "hp-x0", tt.x0, "hp-x1", tt.x1)
		w := get(t, h, target, htmxRequest)
		body := w.Body.String()
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status %d", target, w.Code)
		}
		checkMarkup(t, target, body, 1)
		if r, s, l := annotationsCount(body); r != 4 || s != 3 || l != tt.labels {
			t.Errorf("%s: %d rules, %d spans, %d labels; want 4, 3 and %d", target, r, s, l, tt.labels)
		}
		if d := annotationsDesc(body); !strings.Contains(d, tt.desc) || strings.Contains(d, tt.notInDsc) {
			t.Errorf("%s: description %q, want %q and not %q", target, d, tt.desc, tt.notInDsc)
		}
	}
}
