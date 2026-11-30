package main

import (
	"html"
	"math"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// The waterfall page's endpoints, one test per mode it wires, as
// bar_test.go does for the bar page.

func TestWaterfallPage(t *testing.T) { testPage(t, &waterfallPage) }

// waterfallStepRE matches a drawn step: its id, its direction class and
// its path.
var waterfallStepRE = regexp.MustCompile(`<path id="([a-z-]+-b-[^"]*)" class="hp-bar (hp-up|hp-down|hp-total)" d="([^"]*)"`)

// TestWaterfallBandAxis checks every card's x is a band, which the client
// neither brushes nor slides (spec/spec.md §6.6, §6.8.3 rule 1), so the
// page wires neither and the matrix gives the reasons.
func TestWaterfallBandAxis(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	var p *pageSite
	for _, q := range mustSite(t).pages {
		if q.Page == &waterfallPage {
			p = q
		}
	}
	if p == nil {
		t.Fatal("the waterfall page is missing")
	}
	for _, c := range p.cards {
		if c.XKind != "band" {
			t.Errorf("%s: x kind %q, want band", c.ID, c.XKind)
		}
	}
	page := get(t, h, "/waterfall", nil).Body.String()
	for _, bad := range []string{"hx-plot:brush", "hx-sse:", "/waterfall/live/", "/waterfall/stream/"} {
		if strings.Contains(page, bad) {
			t.Errorf("/waterfall holds %q: waterfalls have no brush and no slide", bad)
		}
	}
	for _, m := range []Mode{Slide, Brush} {
		if p.first(m) != nil || !strings.Contains(p.gap(m), "band axis") {
			t.Errorf("%v: card %v, gap %q; want no card and a band-axis gap", m, p.first(m), p.gap(m))
		}
	}
	for _, m := range modes {
		if m != Slide && m != Brush && p.first(m) == nil {
			t.Errorf("no waterfall card shows %v", m)
		}
	}
	// A brush sent anyway is not a zoom: the chart is the same.
	plain := get(t, h, "/waterfall/chart/waterfall-cash-flow", htmxRequest).Body.String()
	brushed := get(t, h, query("/waterfall/chart/waterfall-cash-flow", "hp-chart", "waterfall-cash-flow",
		"hp-x0", "Sales", "hp-x1", "Payroll"), htmxRequest).Body.String()
	if plain != brushed || strings.Contains(brushed, "<hx-partial") {
		t.Error("a brush on a band axis changed the chart")
	}
}

// TestWaterfallStatic checks what the static cards' notes claim: the
// three directions and the links, a skipped step that draws nothing and
// reads as no data, subtotals with an empty Change cell, a total that
// crosses zero, the legend's three keys, and "No data".
func TestWaterfallStatic(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	chart := func(id string) string {
		body := get(t, h, "/waterfall/chart/"+id, htmxRequest).Body.String()
		checkMarkup(t, id, body, 1)
		return body
	}
	count := func(body string) map[string]int {
		n := map[string]int{}
		for _, m := range waterfallStepRE.FindAllStringSubmatch(body, -1) {
			n[m[2]]++
		}
		n["link"] = strings.Count(body, `class="hp-link"`)
		return n
	}

	// Cash flow: hollow rises, filled falls, totals, a link between each
	// pair of neighbors.
	cash := chart("waterfall-cash-flow")
	if n := count(cash); n["hp-up"] != 2 || n["hp-down"] != 2 || n["hp-total"] != 2 || n["link"] != 5 {
		t.Errorf("cash flow: %v, want 2 up, 2 down, 2 total and 5 links", n)
	}
	if !regexp.MustCompile(`class="hp-bar hp-up" d="[^"]*" fill="none" stroke="currentColor"`).MatchString(cash) {
		t.Error("cash flow: a rise is not drawn hollow")
	}
	if !strings.Contains(cash, `"v":[[1,"cash","Change +95k; Total 235k"]]`) {
		t.Error("cash flow: Sales does not read as a change and a total")
	}

	// A skipped step: no bar, its value the missing form, both its part
	// cells missing, and one link that spans its band.
	skipped := chart("waterfall-skipped")
	if n := count(skipped); n["hp-up"]+n["hp-down"]+n["hp-total"] != 4 || n["link"] != 3 {
		t.Errorf("skipped: %v, want 4 bars and 3 links", n)
	}
	for _, want := range []string{
		`{"t":"Grants","k":"Grants","v":[[1,"cash","–"]]}`,
		`<th scope="row">Grants</th>` + strings.Repeat(`<td><span aria-hidden="true">–</span><span class="hp-sr"> no data</span></td>`, 2),
		`<th scope="col" data-hp-part="Change">Change</th><th scope="col" data-hp-part="Total">Total</th>`,
	} {
		if !strings.Contains(skipped, want) {
			t.Errorf("skipped: lacks %s", want)
		}
	}

	// Subtotals: totals stand on zero, and a total step's Change cell is
	// missing.
	sub := chart("waterfall-subtotals")
	if n := count(sub); n["hp-total"] != 4 || n["hp-down"] != 5 {
		t.Errorf("subtotals: %v, want 4 totals and 5 falls", n)
	}
	for _, want := range []string{
		`<th scope="row">Gross profit</th><td><span aria-hidden="true">–</span><span class="hp-sr"> no data</span></td><td>290k</td>`,
		`<th scope="row">Net profit</th><td><span aria-hidden="true">–</span><span class="hp-sr"> no data</span></td><td>85k</td>`,
	} {
		if !strings.Contains(sub, want) {
			t.Errorf("subtotals: lacks %s", want)
		}
	}

	// Below zero: the y domain takes in zero and every running total.
	below := chart("waterfall-below-zero")
	d := regexp.MustCompile(`data-hp-y="linear (-?[0-9.e+]+) (-?[0-9.e+]+)"`).FindStringSubmatch(below)
	if len(d) < 3 || !strings.HasPrefix(d[1], "-") || strings.HasPrefix(d[2], "-") {
		t.Errorf("below zero: y domain %v, want one across zero", d)
	}

	// Legend: three keys, one per encoding, and the rule.
	legend := chart("waterfall-legend")
	for _, want := range []string{"hp-key hp-s1 hp-up", "hp-key hp-s1 hp-down", "hp-key hp-total", ">Increase<", ">Decrease<", ">Total<", `class="hp-rule"`} {
		if !strings.Contains(legend, want) {
			t.Errorf("legend: lacks %s", want)
		}
	}
	if strings.Contains(chart("waterfall-cash-flow"), "hp-legend") {
		t.Error("cash flow: a waterfall shows no legend unless asked")
	}

	if noData := chart("waterfall-no-data"); !strings.Contains(noData, "No data") || count(noData)["link"] != 0 {
		t.Error("no data: not drawn as No data")
	}
}

// TestWaterfallPoll checks polling with content tags: the page seeds the
// tag a poll in the same bucket gets; a poll that echoes the tag gets a
// bodiless 304; and after the data moves on, the steps keep their ids and
// directions, so the morph moves them in place.
func TestWaterfallPoll(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/waterfall", nil).Body.String()
	m := regexp.MustCompile(`<div id="waterfall-poll-body" class="chart" hx-get="/waterfall/chart/waterfall-poll" hx-trigger="every 2s" hx-swap="innerMorph" hx-ptag="([^"]*)">`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the page has no polling box with a seeded hx-ptag")
	}
	seed := html.UnescapeString(m[1])
	if w := get(t, h, "/waterfall/chart/waterfall-poll", poll(seed)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("first poll with the seeded tag: status %d, %d bytes; want a bodiless 304", w.Code, w.Body.Len())
	}
	first := get(t, h, "/waterfall/chart/waterfall-poll", poll(""))
	tag := first.Header().Get("HX-PTag")
	if first.Code != http.StatusOK || tag != seed {
		t.Fatalf("poll: %d, tag %q, want 200 and the seed %q", first.Code, tag, seed)
	}
	checkMarkup(t, "poll", first.Body.String(), 1)
	if !strings.Contains(first.Body.String(), `class="hp hp-anim"`) {
		t.Error("the polled chart is not animated: its bars would snap")
	}
	now = epoch.Add(9 * time.Second) // epoch is 14:20:30: the bucket runs to :40
	if w := get(t, h, "/waterfall/chart/waterfall-poll", poll(tag)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("same bucket: %d, %d bytes; want a bodiless 304", w.Code, w.Body.Len())
	}
	now = epoch.Add(10 * time.Second)
	next := get(t, h, "/waterfall/chart/waterfall-poll", poll(tag))
	if nt := next.Header().Get("HX-PTag"); next.Code != http.StatusOK || nt == tag || nt == "" {
		t.Fatalf("after the data moved on: %d, tag %q; want 200 and a new tag", next.Code, nt)
	}
	a := waterfallStepRE.FindAllStringSubmatch(first.Body.String(), -1)
	b := waterfallStepRE.FindAllStringSubmatch(next.Body.String(), -1)
	if len(a) != len(waterfallLedger) || len(a) != len(b) {
		t.Fatalf("%d steps, then %d; want %d both times", len(a), len(b), len(waterfallLedger))
	}
	moved := 0
	for i := range a {
		if a[i][1] != b[i][1] || a[i][2] != b[i][2] {
			t.Errorf("step %d: %s %s became %s %s; the morph could not match it", i, a[i][1], a[i][2], b[i][1], b[i][2])
		}
		if a[i][3] != b[i][3] {
			moved++
		}
	}
	if moved == 0 {
		t.Error("no step moved in the next bucket")
	}
	if !strings.Contains(next.Body.String(), "Cash at 2:20:40 PM") {
		t.Error("the next bucket's chart does not name its time")
	}
	// Every bucket of a day stays inside the fixed y domain, and keeps
	// each step's direction.
	for s := range 8640 {
		f := Frame{Now: epoch.Add(time.Duration(s) * 10 * time.Second), Loc: time.UTC}
		ys := waterfallPoll(f).Marks[0].(plot.Waterfall).Y
		total := 0.0
		for i, y := range ys[:len(ys)-1] {
			total += y
			up := i <= 2 // the opening balance, card sales and transfers
			if total < 0 || total > 250 || up != (y > 0) {
				t.Fatalf("%v: step %d changes by %v to %v", f.Now, i, y, total)
			}
		}
	}
}

// TestWaterfallSelect checks the detail panel: a select of a step the
// chart has draws its quarters, which add up to that step; anything else
// is no selection, and untrusted values are never echoed unescaped.
func TestWaterfallSelect(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/waterfall", nil).Body.String()
	for _, want := range []string{
		`<div class="drill" hx-get="/waterfall/detail/waterfall-select" hx-trigger="htmx:plot:select"`,
		`hx-target="#waterfall-select-detail" hx-swap="innerMorph">`,
		`<section id="waterfall-select-detail" class="detail"`,
		`<p id="waterfall-select-detail-status" class="status" role="status">Nothing selected yet.</p>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	for _, tt := range []struct {
		params []string
		status string
		bars   int // series (data-hp-series) in the detail
	}{
		{[]string{"hp-chart", "waterfall-select", "hp-x", "Price", "hp-series", "revenue"}, "Showing Price by quarter, thousands of dollars.", 1},
		{[]string{"hp-chart", "waterfall-select", "hp-x", "2026"}, "Showing 2026 by quarter, thousands of dollars.", 1}, // Enter sends no series
		{[]string{"hp-chart", "waterfall-select", "hp-x", "price"}, "Nothing to show for that point.", 0},               // keys match exactly
		{[]string{"hp-chart", "waterfall-select", "hp-x", "<script>alert(1)</script>"}, "Nothing to show for that point.", 0},
		{[]string{"hp-chart", "waterfall-cash-flow", "hp-x", "Price"}, "Nothing selected yet.", 0}, // another chart's
		{nil, "Nothing selected yet.", 0}, // Close
	} {
		target := "/waterfall/detail/waterfall-select"
		if tt.params != nil {
			target = query(target, tt.params...)
		}
		w := get(t, h, target, htmxRequest)
		body := w.Body.String()
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status %d", target, w.Code)
		}
		if want := `<p id="waterfall-select-detail-status" class="status" role="status">` + html.EscapeString(tt.status) + `</p>`; !strings.HasPrefix(body, want) {
			t.Errorf("%s: %.140s, want %s", target, body, want)
		}
		if got := strings.Count(body, ` data-hp-series="`); got != tt.bars {
			t.Errorf("%s: %d series in the detail, want %d", target, got, tt.bars)
		}
		if strings.Contains(body, "<script>") {
			t.Errorf("%s: echoes an untrusted value", target)
		}
		checkMarkup(t, target, body, min(tt.bars, 1))
	}
	// Each panel's quarters add up to its step: the change, or for a
	// total step the running total.
	ys := waterfallSelect(sample).Marks[0].(plot.Waterfall).Y
	total := 0.0
	for i, step := range waterfallBridge {
		want := ys[i]
		if math.IsNaN(want) {
			want = total // 2026, a subtotal
		} else {
			total += want
		}
		d := waterfallSelectPanel(sample, hx.Selection{Chart: "waterfall-select", X: step})
		sum := 0.0
		for _, v := range d.Marks[0].(plot.Bar).Y {
			sum += v
		}
		if sum != want {
			t.Errorf("%s: the quarters sum to %v, the step is %v", step, sum, want)
		}
	}
}

// TestWaterfallAutosize checks both sized cards: the width card takes
// hp-w and keeps its height, and its month labels are whole, shortened or
// thinned by width; the both card takes hp-w and hp-h; bad values give
// the default.
func TestWaterfallAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/waterfall", nil).Body.String()
	for _, want := range []string{
		`<div id="waterfall-autosize-body" class="chart box" hx-plot:autosize hx-get="/waterfall/chart/waterfall-autosize" hx-trigger="load, htmx:plot:resize" hx-swap="innerMorph">`,
		`<div id="waterfall-autosize-both-body" class="chart box box-both" hx-plot:autosize="both" hx-get="/waterfall/chart/waterfall-autosize-both" hx-trigger="load, htmx:plot:resize" hx-swap="innerMorph">`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	for _, tt := range []struct {
		target, size, title string
	}{
		{"/waterfall/chart/waterfall-autosize?hp-w=500&hp-h=999", `viewBox="0 0 500 260"`, "drawn 500 px wide"},
		{"/waterfall/chart/waterfall-autosize?hp-w=-3", `viewBox="0 0 640 260"`, "drawn 640 px wide"},
		{"/waterfall/chart/waterfall-autosize-both?hp-w=420&hp-h=280", `viewBox="0 0 420 280"`, "drawn at 420 × 280 px"},
		{"/waterfall/chart/waterfall-autosize-both?hp-w=1e9&hp-h=NaN", `viewBox="0 0 4096 300"`, "drawn at 4096 × 300 px"},
	} {
		body := get(t, h, tt.target, htmxRequest).Body.String()
		if !strings.Contains(body, tt.size) || !strings.Contains(body, tt.title) {
			t.Errorf("%s: not %s with %q", tt.target, tt.size, tt.title)
		}
		checkMarkup(t, tt.target, body, 1)
	}
	steps := len(waterfallMonths)
	for _, tt := range []struct {
		width           string
		labels, shorter int // x labels drawn (-1: fewer than all), and shortened (-1: some)
	}{
		{"1400", steps, 0}, // whole
		{"800", steps, -1}, // shortened to their bands, none dropped
		{"360", -1, 0},     // thinned, none shortened
	} {
		body := get(t, h, "/waterfall/chart/waterfall-autosize?hp-w="+tt.width, htmxRequest).Body.String()
		ticks := regexp.MustCompile(`<g class="hp-axis hp-axis-x"(?s:.*?)</g>`).FindString(body)
		n, short := strings.Count(ticks, "<text"), strings.Count(ticks, "…</text>")
		switch {
		case tt.labels == steps && n != steps,
			tt.labels == -1 && (n >= steps || n == 0),
			tt.shorter == 0 && short != 0,
			tt.shorter == -1 && short == 0:
			t.Errorf("%s px: %d labels, %d shortened", tt.width, n, short)
		}
	}
}

// TestWaterfallThemes checks the themes card: links to this card in
// light, dark and Trace, all three encodings with their legend keys, and
// no color of its own.
func TestWaterfallThemes(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/waterfall?theme=dark", nil).Body.String()
	nav := regexp.MustCompile(`(?s)<nav class="card-themes".*?</nav>`).FindString(page)
	for _, want := range []string{
		`href="waterfall?theme=light#ex-waterfall-themes"`, `href="waterfall?theme=dark#ex-waterfall-themes"`,
		`href="waterfall?palette=trace#ex-waterfall-themes"`, `aria-current="true">Dark<`,
	} {
		if !strings.Contains(nav, want) {
			t.Errorf("themes card lacks %s", want)
		}
	}
	body := get(t, h, "/waterfall/chart/waterfall-themes", htmxRequest).Body.String()
	for _, want := range []string{`class="hp-series hp-s1"`, `class="hp-bar hp-up"`, `class="hp-bar hp-down"`, `class="hp-bar hp-total"`, "hp-key hp-total"} {
		if !strings.Contains(body, want) {
			t.Errorf("waterfall-themes lacks %s", want)
		}
	}
	if regexp.MustCompile(`(?:fill|stroke)="#`).MatchString(body) {
		t.Error("waterfall-themes picks a color itself")
	}
}
