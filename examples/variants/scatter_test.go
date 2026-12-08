package main

import (
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/plot"
)

// The scatter page's endpoints, one test per mode it wires.

func TestScatterPage(t *testing.T) { testPage(t, &scatterPage) }

// scatterLinearRE reads a linear x domain (spec/spec.md §4.2).
var scatterLinearRE = regexp.MustCompile(`data-hp-x="linear (\S+) (\S+)"`)

// scatterDotRE counts drawn dots.
var scatterDotRE = regexp.MustCompile(`<circle class="hp-dot"`)

// TestScatterXY checks that a chart of only dots hovers in mode xy, and
// that adding a line makes it mode x (spec/spec.md §3.5).
func TestScatterXY(t *testing.T) {
	for _, tt := range []struct {
		chart func(Frame) []byte
		mode  string
	}{
		{func(f Frame) []byte { return scatterRender(t, scatterTwoSeries(f).Render) }, `"mode":"xy"`},
		{func(f Frame) []byte { return scatterRender(t, scatterLabels(f).Render) }, `"mode":"xy"`},
		{func(f Frame) []byte { return scatterRender(t, scatterFit(f).Render) }, `"mode":"x"`},
	} {
		svg := string(tt.chart(sample))
		if !strings.Contains(svg, tt.mode) {
			t.Errorf("%.60s: not %s", svg, tt.mode)
		}
		checkMarkup(t, "scatter", svg, 1)
	}
	labels := string(scatterRender(t, scatterLabels(sample).Render))
	if n := strings.Count(labels, ` hp-dot-label"`); n < 5 {
		t.Errorf("scatter-labels draws %d labels, want most of its 7", n)
	}
}

// scatterBubbleRE reads a drawn bubble's radius and native title.
var scatterBubbleRE = regexp.MustCompile(`<circle class="hp-dot hp-bubble"[^>]* r="([^"]+)"[^>]*><title>([^<]+)</title>`)

// TestScatterBubbles checks the bubble cards: still mode xy, every point
// a bubble with its size in the title and the table's size column; and
// on the live card, whose Bubble.Max is fixed, a bubble keeps its radius
// from one frame to the next.
func TestScatterBubbles(t *testing.T) {
	chart := scatterBubbles(sample)
	svg := string(scatterRender(t, chart.Render))
	if !strings.Contains(svg, `"mode":"xy"`) {
		t.Error("scatter-bubbles: not mode xy")
	}
	if n := len(scatterBubbleRE.FindAllStringSubmatch(svg, -1)); n != 20 {
		t.Errorf("scatter-bubbles draws %d bubbles, want 20", n)
	}
	if !strings.Contains(svg, "; Nodes ") {
		t.Error("scatter-bubbles: no title reads the size")
	}
	checkMarkup(t, "scatter-bubbles", svg, 1)
	table, err := chart.Table()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(table), `<th scope="col" data-hp-part="Nodes">Nodes</th>`) {
		t.Error("scatter-bubbles: the table has no Nodes column")
	}

	radii := func(f Frame) map[string]string {
		c := scatterBubbleStream(f)
		for _, m := range c.Marks {
			for _, s := range m.(plot.Dot).Size {
				if s <= 0 || s > c.Bubble.Max {
					t.Errorf("size %v: want it in (0, Max], so every bubble shows unclamped", s)
				}
			}
		}
		svg := string(scatterRender(t, c.Render))
		if !strings.Contains(svg, `class="hp hp-anim"`) || !strings.Contains(svg, `"mode":"xy"`) {
			t.Error("scatter-bubble-stream: not animated, or not mode xy")
		}
		checkMarkup(t, "scatter-bubble-stream", svg, 1)
		r := map[string]string{}
		for _, m := range scatterBubbleRE.FindAllStringSubmatch(svg, -1) {
			r[m[2]] = m[1]
		}
		return r
	}
	a := radii(Frame{Now: epoch, Loc: time.UTC, Width: 500})
	b := radii(Frame{Now: epoch.Add(time.Second), Loc: time.UTC, Width: 500})
	shared := 0
	for title, r := range a {
		if rb, ok := b[title]; ok {
			shared++
			if rb != r {
				t.Errorf("%s: radius %s, then %s a second later", title, r, rb)
			}
		}
	}
	if shared < 20 {
		t.Errorf("frames a second apart share %d bubbles, want most of their %d", shared, len(a))
	}
}

// TestScatterRadius checks the two dot sizes card: every request is a
// dot of r 3 or 6.5, both sizes are drawn, the slow series carries its
// class for the page's ring rule, and the page has that rule.
func TestScatterRadius(t *testing.T) {
	svg := string(scatterRender(t, scatterRadius(sample).Render))
	small := strings.Count(svg, `r="3" fill="currentColor"`)
	large := strings.Count(svg, `r="6.5" fill="currentColor"`)
	if small == 0 || large == 0 || small+large != 40 {
		t.Errorf("scatter-radius draws %d dots of r 3 and %d of r 6.5, want both and 40 in all", small, large)
	}
	if !strings.Contains(svg, `class="hp-series hp-s2 slow"`) {
		t.Error("scatter-radius: the slow series has no slow class")
	}
	checkMarkup(t, "scatter-radius", svg, 1)
	if !strings.Contains(appCSS, ".hp .slow .hp-dot { stroke-width: 3px }") {
		t.Error("static/app.css has no ring rule for the slow dots")
	}
}

func scatterRender(t *testing.T, render func() ([]byte, error)) []byte {
	t.Helper()
	b, err := render()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestScatterStream reads frames as hx-sse would: each a whole chart of
// dots with its table, animated, at the stream's width, its window the
// minute ending at the message's id, a second on from the last.
func TestScatterStream(t *testing.T) {
	srv := httptest.NewServer(tickingServer(t))
	defer srv.Close()
	res, cancel := openStream(t, srv, "/scatter/stream/scatter-stream?hp-w=500", nil)
	defer cancel()
	defer res.Body.Close()
	prev := int64(0)
	for i, m := range readMessages(t, res.Body, 3) {
		id, err := strconv.ParseInt(m.id, 10, 64)
		if err != nil || id <= prev {
			t.Errorf("message %d: id %q, want a second after %d", i, m.id, prev)
		}
		prev = id
		if strings.Count(m.data, "<svg ") != 1 || !strings.Contains(m.data, ` id="scatter-stream"`) ||
			!strings.Contains(m.data, `id="scatter-stream-table"`) || !strings.Contains(m.data, `"mode":"xy"`) {
			t.Errorf("message %d is not one chart of dots with its table: %.80q", i, m.data)
		}
		if !strings.Contains(m.data, `width="500"`) || !strings.Contains(m.data, `class="hp hp-anim"`) {
			t.Errorf("message %d is not 500 wide and animated", i)
		}
		d := xDomainRE.FindStringSubmatch(m.data)
		if d == nil {
			t.Fatalf("message %d has no time domain", i)
		}
		end, _ := strconv.ParseInt(d[2], 10, 64)
		if start, _ := strconv.ParseInt(d[1], 10, 64); end-start != 60000 || end != id*1000 {
			t.Errorf("message %d: window %s to %s, want the minute ending at its id", i, d[1], d[2])
		}
		if scatterDotRE.FindAllStringIndex(m.data, -1) == nil {
			t.Errorf("message %d draws no dots", i)
		}
		checkMarkup(t, "message", m.data, 1)
	}
}

// TestScatterStreamData checks that a second's dots are a function of
// that second: two frames a second apart share every dot but the newest
// second's and the one that left the window.
func TestScatterStreamData(t *testing.T) {
	keys := func(f Frame) map[string]bool {
		m := map[string]bool{}
		for _, mark := range scatterStream(f).Marks {
			d := mark.(plot.Dot)
			for i, at := range d.X.(plot.Times) {
				m[d.Name+" "+at.Format(time.RFC3339Nano)+" "+strconv.FormatFloat(d.Y[i], 'f', -1, 64)] = true
			}
		}
		return m
	}
	a := keys(Frame{Now: epoch, Loc: time.UTC})
	b := keys(Frame{Now: epoch.Add(time.Second), Loc: time.UTC})
	if a2 := keys(Frame{Now: epoch.Add(300 * time.Millisecond), Loc: time.UTC}); len(a2) != len(a) {
		t.Error("the same second draws different dots")
	}
	shared := 0
	for k := range a {
		if b[k] {
			shared++
		}
	}
	if shared < len(a)-6 {
		t.Errorf("frames a second apart share %d of %d dots", shared, len(a))
	}
}

// TestScatterLive checks the stream card's box: the page draws the first
// frame with no stream, and the live endpoint answers with the stream
// element at the box's width.
func TestScatterLive(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/scatter", nil).Body.String()
	if want := `<div id="scatter-stream-body" class="chart box" hx-plot:autosize hx-get="/scatter/live/scatter-stream" hx-trigger="load, htmx:plot:resize" hx-swap="innerHTML">`; !strings.Contains(page, want) {
		t.Errorf("page lacks %s", want)
	}
	if strings.Contains(page, "hx-sse:connect") {
		t.Error("the page connects a stream itself; only the live endpoint's element may")
	}
	w := get(t, h, "/scatter/live/scatter-stream?hp-w=420", htmxRequest)
	if body := w.Body.String(); w.Code != http.StatusOK ||
		!strings.HasPrefix(body, `<div class="stream" hx-sse:connect="/scatter/stream/scatter-stream?hp-w=420" hx-swap="innerMorph">`) ||
		!strings.Contains(body, `width="420"`) {
		t.Errorf("live: %d %.160s", w.Code, body)
	}
	if w := get(t, h, "/scatter/live/scatter-poll", htmxRequest); w.Code != http.StatusNotFound {
		t.Errorf("a poll card's live endpoint: %d, want 404", w.Code)
	}
}

// TestScatterPoll checks polling with content tags: the seeded tag gets
// a 304; within the 10-second bucket every poll does; the next bucket
// moves the dots and the tag, and keeps the fixed domains.
func TestScatterPoll(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/scatter", nil).Body.String()
	m := regexp.MustCompile(`<div id="scatter-poll-body" class="chart" hx-get="/scatter/chart/scatter-poll" hx-trigger="every 2s" hx-swap="innerMorph" hx-ptag="([^"]*)">`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the page has no polling box with a seeded hx-ptag")
	}
	seed := html.UnescapeString(m[1])
	if w := get(t, h, "/scatter/chart/scatter-poll", poll(seed)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("first poll with the seeded tag: %d, %d bytes; want a bodiless 304", w.Code, w.Body.Len())
	}
	first := get(t, h, "/scatter/chart/scatter-poll", poll(""))
	if first.Code != http.StatusOK || first.Header().Get("HX-PTag") != seed {
		t.Fatalf("poll: %d, tag %q; want 200 and the seed", first.Code, first.Header().Get("HX-PTag"))
	}
	checkMarkup(t, "poll", first.Body.String(), 1)
	now = epoch.Add(9 * time.Second) // the bucket runs to :40
	if w := get(t, h, "/scatter/chart/scatter-poll", poll(seed)); w.Code != http.StatusNotModified {
		t.Errorf("same bucket: %d, want 304", w.Code)
	}
	now = epoch.Add(10 * time.Second)
	next := get(t, h, "/scatter/chart/scatter-poll", poll(seed))
	if tag := next.Header().Get("HX-PTag"); next.Code != http.StatusOK || tag == seed || tag == "" {
		t.Errorf("next bucket: %d, tag %q; want 200 and a new tag", next.Code, tag)
	}
	body := next.Body.String()
	if !strings.Contains(body, `data-hp-x="linear 0 100"`) || !strings.Contains(body, `class="hp hp-anim"`) {
		t.Error("the polled chart lost its fixed x domain or Animate")
	}
	if n := len(scatterDotRE.FindAllStringIndex(body, -1)); n != 30 {
		t.Errorf("%d dots, want 30 (the same count every bucket, so they move)", n)
	}
}

// TestScatterSelect selects every service: each opens its own panel,
// with or without hp-series; anything else is no selection, and
// untrusted values are never echoed.
func TestScatterSelect(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/scatter", nil).Body.String()
	for _, want := range []string{
		`<div class="drill" hx-get="/scatter/detail/scatter-select" hx-trigger="htmx:plot:select"`,
		`hx-target="#scatter-select-detail" hx-swap="innerMorph">`,
		`<section id="scatter-select-detail" class="detail"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	svg := string(scatterRender(t, scatterSelect(sample).Render))
	for _, s := range scatterServices {
		key := strconv.FormatFloat(s.rps, 'f', -1, 64)
		if !strings.Contains(svg, `"k":"`+key+`"`) {
			t.Errorf("the chart has no row keyed %s", key)
		}
		for _, series := range []string{s.tier, "", "<b>mars</b>"} {
			params := []string{"hp-chart", "scatter-select", "hp-x", key}
			if series != "" {
				params = append(params, "hp-series", series)
			}
			target := query("/scatter/detail/scatter-select", params...)
			body := get(t, h, target, htmxRequest).Body.String()
			want := `<p id="scatter-select-detail-status" class="status" role="status">Showing Error rate by hour, ` + s.name + `.</p>`
			if !strings.HasPrefix(body, want) || !strings.Contains(body, `id="scatter-select-panel"`) {
				t.Errorf("%s: %.140s", target, body)
			}
			if strings.Contains(body, "<b>mars") {
				t.Errorf("%s echoes hp-series", target)
			}
			checkMarkup(t, target, body, 1)
		}
	}
	for _, tt := range []struct {
		params []string
		status string
	}{
		{[]string{"hp-chart", "scatter-select", "hp-x", "421"}, "Nothing to show for that point."},
		{[]string{"hp-chart", "scatter-select", "hp-x", "+420"}, "Nothing to show for that point."},
		{[]string{"hp-chart", "scatter-select", "hp-x", "<script>alert(1)</script>"}, "Nothing to show for that point."},
		{[]string{"hp-chart", "scatter-brush", "hp-x", "420"}, "Nothing selected yet."},
		{nil, "Nothing selected yet."}, // Close
	} {
		target := "/scatter/detail/scatter-select"
		if tt.params != nil {
			target = query(target, tt.params...)
		}
		body := get(t, h, target, htmxRequest).Body.String()
		if want := `<p id="scatter-select-detail-status" class="status" role="status">` + tt.status + `</p>`; !strings.HasPrefix(body, want) {
			t.Errorf("%s: %.120s, want %s", target, body, want)
		}
		if strings.Contains(body, "<script>") || strings.Contains(body, "<svg") {
			t.Errorf("%s: a detail or an echo", target)
		}
	}
}

// TestScatterBrush checks brush to zoom on a linear x: a brush in either
// order fixes the x domain to the range and draws only the points inside
// it; a tiny one is widened to 10 KB, one past the data clipped; values
// that are not JSON numbers, equal ends, times and another chart's brush
// are a 204; Reset is the whole range.
func TestScatterBrush(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/scatter", nil).Body.String()
	for _, want := range []string{
		`<div class="zoom" hx-plot:brush hx-get="/scatter/chart/scatter-brush" hx-trigger="htmx:plot:brush"`,
		`<p id="scatter-brush-status" class="status" role="status">The whole range, 0 to 500. Drag across the chart to zoom in.</p>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	kb, _ := scatterCloud("brush", 400, 0, 500, 30, 0.9, 160)
	inside := func(x0, x1 float64) (n int) {
		for _, x := range kb {
			if x0 <= x && x <= x1 {
				n++
			}
		}
		return n
	}
	for _, tt := range []struct {
		x0, x1   string
		code     int
		from, to float64
		status   string
	}{
		{"100", "200", 200, 100, 200, "Zoomed to 100 to 200."},
		{"200", "100", 200, 100, 200, "Zoomed to 100 to 200."}, // reversed
		{"250", "251", 200, 245.5, 255.5, "Zoomed to 245.5 to 255.5."},
		{"-50", "50", 200, 0, 50, "Zoomed to 0 to 50."},
		{"495", "1e300", 200, 490, 500, "Zoomed to 490 to 500."},
		{"12.5", "3.75e2", 200, 12.5, 375, "Zoomed to 12.5 to 375."},
		{"", "", 200, 0, 500, "The whole range, 0 to 500. Drag across the chart to zoom in."}, // Reset
		{"+1", "200", 204, 0, 0, ""},
		{"1.", "200", 204, 0, 0, ""},
		{"inf", "200", 204, 0, 0, ""},
		{"1e999", "200", 204, 0, 0, ""},
		{"NaN", "200", 204, 0, 0, ""},
		{"100", "100", 204, 0, 0, ""},
		{"2026-03-03T00:00:00Z", "2026-03-04T00:00:00Z", 204, 0, 0, ""},
	} {
		target := "/scatter/chart/scatter-brush"
		if tt.x0 != "" {
			target = query(target, "hp-chart", "scatter-brush", "hp-x0", tt.x0, "hp-x1", tt.x1)
		}
		w := get(t, h, target, htmxRequest)
		if w.Code != tt.code {
			t.Errorf("%s: status %d, want %d", target, w.Code, tt.code)
			continue
		}
		if tt.code != http.StatusOK {
			if w.Body.Len() != 0 {
				t.Errorf("%s: a %d with a body", target, w.Code)
			}
			continue
		}
		body := w.Body.String()
		checkMarkup(t, target, body, 1)
		d := scatterLinearRE.FindStringSubmatch(body)
		from, _ := strconv.ParseFloat(d[1], 64)
		to, _ := strconv.ParseFloat(d[2], 64)
		if from != tt.from || to != tt.to {
			t.Errorf("%s: domain %s to %s, want %v to %v", target, d[1], d[2], tt.from, tt.to)
		}
		if got, want := strings.Count(body, `<tr id="scatter-brush-r-`), inside(tt.from, tt.to); got != want {
			t.Errorf("%s: %d table rows, want the %d points inside", target, got, want)
		}
		want := `<hx-partial hx-target="#scatter-brush-status" hx-swap="innerHTML">` + tt.status + `</hx-partial>`
		if !strings.HasSuffix(body, want) {
			t.Errorf("%s: no status partial %q at the end", target, tt.status)
		}
	}
	other := query("/scatter/chart/scatter-brush", "hp-chart", "scatter-poll", "hp-x0", "1", "hp-x1", "2")
	if w := get(t, h, other, htmxRequest); w.Code != http.StatusNoContent {
		t.Errorf("another chart's brush: %d, want 204", w.Code)
	}
}

// TestScatterAutosize checks both sized cards: the width card takes hp-w
// and keeps its height, the both card takes hp-w and hp-h.
func TestScatterAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/scatter", nil).Body.String()
	for _, want := range []string{
		`<div id="scatter-autosize-body" class="chart box" hx-plot:autosize hx-get="/scatter/chart/scatter-autosize" hx-trigger="load, htmx:plot:resize" hx-swap="innerMorph">`,
		`<div id="scatter-autosize-both-body" class="chart box box-both" hx-plot:autosize="both" hx-get="/scatter/chart/scatter-autosize-both" hx-trigger="load, htmx:plot:resize" hx-swap="innerMorph">`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	for _, tt := range []struct{ target, size, title string }{
		{"/scatter/chart/scatter-autosize?hp-w=500&hp-h=999", `viewBox="0 0 500 260"`, "drawn 500 px wide"},
		{"/scatter/chart/scatter-autosize", `viewBox="0 0 640 260"`, "drawn 640 px wide"},
		{"/scatter/chart/scatter-autosize-both?hp-w=420&hp-h=280", `viewBox="0 0 420 280"`, "drawn at 420 × 280 px"},
		{"/scatter/chart/scatter-autosize-both?hp-w=x&hp-h=0", `viewBox="0 0 640 300"`, "drawn at 640 × 300 px"},
	} {
		body := get(t, h, tt.target, htmxRequest).Body.String()
		if !strings.Contains(body, tt.size) || !strings.Contains(body, tt.title) {
			t.Errorf("%s: not %s with %q", tt.target, tt.size, tt.title)
		}
		checkMarkup(t, tt.target, body, 1)
	}
}

// TestScatterThemes checks the themes card: links to this card in
// light, dark and Trace, and four series in four slots.
func TestScatterThemes(t *testing.T) {
	now := epoch
	page := get(t, testServer(t, &now), "/scatter", nil).Body.String()
	nav := regexp.MustCompile(`(?s)<nav class="card-themes".*?</nav>`).FindString(page)
	for _, want := range []string{
		`href="scatter?theme=light#ex-scatter-themes"`, `href="scatter?theme=dark#ex-scatter-themes"`,
		`href="scatter?palette=trace#ex-scatter-themes"`,
	} {
		if !strings.Contains(nav, want) {
			t.Errorf("themes card lacks %s", want)
		}
	}
	svg := string(scatterRender(t, scatterThemes(sample).Render))
	for i := 1; i <= 4; i++ {
		if !strings.Contains(svg, `hp-series hp-s`+strconv.Itoa(i)+`"`) {
			t.Errorf("no series in slot %d", i)
		}
	}
}
