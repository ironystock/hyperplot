package main

import (
	"html"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// The bar page's endpoints, one test per mode it wires, as line_test.go
// does for the line page.

func TestBarPage(t *testing.T) { testPage(t, &barPage) }

// TestBarBandAxis checks the band-axis card's claim on every card: each
// bar chart has a band x, which the client neither brushes nor slides
// (spec/spec.md §6.6, §6.8.3 rule 1), so the page wires neither, and the
// matrix gives the reasons.
func TestBarBandAxis(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	var p *pageSite
	for _, q := range mustSite(t).pages {
		if q.Page == &barPage {
			p = q
		}
	}
	if p == nil || p.Stub {
		t.Fatal("the bar page is missing or still a stub")
	}
	for _, c := range p.cards {
		if c.XKind != "band" {
			t.Errorf("%s: x kind %q, want band", c.ID, c.XKind)
		}
	}
	page := get(t, h, "/bar", nil).Body.String()
	for _, bad := range []string{"hx-plot:brush", "hx-sse:", "/bar/live/", "/bar/stream/"} {
		if strings.Contains(page, bad) {
			t.Errorf("/bar holds %q: bars have no brush and no slide", bad)
		}
	}
	for _, m := range []Mode{Slide, Brush} {
		if p.first(m) != nil || !strings.Contains(p.gap(m), "band axis") {
			t.Errorf("%v: card %v, gap %q; want no card and a band-axis gap", m, p.first(m), p.gap(m))
		}
	}
	for _, m := range modes {
		if m != Slide && m != Brush && p.first(m) == nil {
			t.Errorf("no bar card shows %v", m)
		}
	}
	// A brush sent anyway is not a zoom: the chart is the same.
	plain := get(t, h, "/bar/chart/bar-band-axis", htmxRequest).Body.String()
	brushed := get(t, h, query("/bar/chart/bar-band-axis", "hp-chart", "bar-band-axis",
		"hp-x0", "Tue", "hp-x1", "Thu"), htmxRequest).Body.String()
	if plain != brushed || strings.Contains(brushed, "<hx-partial") {
		t.Error("a brush on a band axis changed the chart")
	}
}

// TestBarStatic checks the static cards' claims: bars below zero, stacks
// that grow both ways from zero with only the outermost segments rounded,
// and long names shortened on the axis but whole in the tooltip and table.
func TestBarStatic(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	// The y domain reaches below zero for negatives and stacked outflows.
	yDomain := regexp.MustCompile(`data-hp-y="linear (-?[0-9.e+]+) (-?[0-9.e+]+)"`)
	for _, id := range []string{"bar-negative", "bar-stacked"} {
		body := get(t, h, "/bar/chart/"+id, htmxRequest).Body.String()
		checkMarkup(t, id, body, 1)
		if d := yDomain.FindStringSubmatch(body); len(d) < 3 || !strings.HasPrefix(d[1], "-") || strings.HasPrefix(d[2], "-") {
			t.Errorf("%s: y domain %v, want one across zero", id, d)
		}
	}
	// In a stack only the outermost segment has the 4 px rounded end: one
	// rounded bar per quarter up, one down.
	stacked := get(t, h, "/bar/chart/bar-stacked", htmxRequest).Body.String()
	bars := regexp.MustCompile(`<path id="bar-stacked-b-[^"]*" class="hp-bar" d="([^"]*)"`).FindAllStringSubmatch(stacked, -1)
	rounded := 0
	for _, b := range bars {
		if strings.Contains(b[1], "A4,4,") {
			rounded++
		}
	}
	if len(bars) != 16 || rounded != 8 {
		t.Errorf("stacked: %d bars, %d rounded; want 16 and 8", len(bars), rounded)
	}
	long := get(t, h, "/bar/chart/bar-long-names", htmxRequest).Body.String()
	ticks := regexp.MustCompile(`<g class="hp-axis hp-axis-x"(?s:.*?)</g>`).FindString(long)
	if n := strings.Count(ticks, "…</text>"); n < 4 || strings.Count(ticks, "<text") != 6 {
		t.Errorf("long names: %d of %d labels shortened, want most of 6 shortened, none dropped", n, strings.Count(ticks, "<text"))
	}
	for _, whole := range []string{`"t":"Integrations and the public API"`, `<th scope="row">Mobile apps on iOS and Android</th>`} {
		if !strings.Contains(long, whole) {
			t.Errorf("long names: lacks the whole name %s", whole)
		}
	}
}

// TestBarPoll checks polling with content tags: the page seeds the tag a
// poll in the same bucket gets, so the first poll is a 304; a poll that
// echoes the tag gets a bodiless 304; and after the data moves on, new
// heights under the same bar ids, so the morph changes them in place.
func TestBarPoll(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/bar", nil).Body.String()
	m := regexp.MustCompile(`<div id="bar-poll-body" class="chart" hx-get="/bar/chart/bar-poll" hx-trigger="every 2s" hx-swap="innerMorph" hx-ptag="([^"]*)">`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the page has no polling box with a seeded hx-ptag")
	}
	seed := html.UnescapeString(m[1])
	if w := get(t, h, "/bar/chart/bar-poll", poll(seed)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("first poll with the seeded tag: status %d, %d bytes; want a bodiless 304", w.Code, w.Body.Len())
	}
	first := get(t, h, "/bar/chart/bar-poll", poll(""))
	tag := first.Header().Get("HX-PTag")
	if first.Code != http.StatusOK || tag != seed {
		t.Fatalf("poll: %d, tag %q, want 200 and the seed %q", first.Code, tag, seed)
	}
	checkMarkup(t, "poll", first.Body.String(), 1)
	if !strings.Contains(first.Body.String(), `class="hp hp-anim"`) {
		t.Error("the polled chart is not animated: its heights would snap")
	}
	now = epoch.Add(9 * time.Second) // epoch is 14:20:30: the bucket runs to :40
	if w := get(t, h, "/bar/chart/bar-poll", poll(tag)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("same bucket: %d, %d bytes; want a bodiless 304", w.Code, w.Body.Len())
	}
	now = epoch.Add(10 * time.Second)
	next := get(t, h, "/bar/chart/bar-poll", poll(tag))
	if nt := next.Header().Get("HX-PTag"); next.Code != http.StatusOK || nt == tag || nt == "" {
		t.Fatalf("after the data moved on: %d, tag %q; want 200 and a new tag", next.Code, nt)
	}
	bar := regexp.MustCompile(`<path id="(bar-poll-b-[^"]*)" class="hp-bar" d="([^"]*)"`)
	a, b := bar.FindAllStringSubmatch(first.Body.String(), -1), bar.FindAllStringSubmatch(next.Body.String(), -1)
	if len(a) != 10 || len(a) != len(b) {
		t.Fatalf("%d bars, then %d; want 10 both times", len(a), len(b))
	}
	moved := 0
	for i := range a {
		if a[i][1] != b[i][1] {
			t.Errorf("bar %d: id %s became %s; the morph could not match it", i, a[i][1], b[i][1])
		}
		if a[i][2] != b[i][2] {
			moved++
		}
	}
	if moved == 0 {
		t.Error("no bar changed height in the next bucket")
	}
	if !strings.Contains(next.Body.String(), "Jobs by queue at 2:20:40 PM") {
		t.Error("the next bucket's chart does not name its time")
	}
}

// TestBarSelect checks the detail panel: a select of a service the chart
// has draws its hours, for the clicked class or both; anything else is no
// selection, and untrusted values are never echoed unescaped.
func TestBarSelect(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/bar", nil).Body.String()
	for _, want := range []string{
		`<div class="drill" hx-get="/bar/detail/bar-select" hx-trigger="htmx:plot:select"`,
		`hx-target="#bar-select-detail" hx-swap="innerMorph">`,
		`<section id="bar-select-detail" class="detail"`,
		`<p id="bar-select-detail-status" class="status" role="status">Nothing selected yet.</p>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	for _, tt := range []struct {
		params []string
		status string
		lines  int // series (data-hp-series) in the detail: one per class shown
	}{
		{[]string{"hp-chart", "bar-select", "hp-x", "checkout", "hp-series", "5xx"}, "Showing 5xx errors per hour, checkout.", 1},
		{[]string{"hp-chart", "bar-select", "hp-x", "accounts & login"}, "Showing Errors per hour, accounts & login.", 2}, // Enter sends no series
		{[]string{"hp-x", "cart", "hp-series", "<b>mars</b>"}, "Showing Errors per hour, cart.", 2},                       // unknown series: both
		{[]string{"hp-chart", "bar-select", "hp-x", "Checkout"}, "Nothing to show for that point.", 0},                    // keys match exactly
		{[]string{"hp-chart", "bar-select", "hp-x", "<script>alert(1)</script>"}, "Nothing to show for that point.", 0},
		{[]string{"hp-chart", "bar-single", "hp-x", "checkout"}, "Nothing selected yet.", 0}, // another chart's
		{nil, "Nothing selected yet.", 0}, // Close
	} {
		target := "/bar/detail/bar-select"
		if tt.params != nil {
			target = query(target, tt.params...)
		}
		w := get(t, h, target, htmxRequest)
		body := w.Body.String()
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status %d", target, w.Code)
		}
		if want := `<p id="bar-select-detail-status" class="status" role="status">` + html.EscapeString(tt.status) + `</p>`; !strings.HasPrefix(body, want) {
			t.Errorf("%s: %.140s, want %s", target, body, want)
		}
		if got := strings.Count(body, ` data-hp-series="`); got != tt.lines {
			t.Errorf("%s: %d series in the detail, want %d", target, got, tt.lines)
		}
		if strings.Contains(body, "<script>") || strings.Contains(body, "<b>mars") {
			t.Errorf("%s: echoes an untrusted value", target)
		}
		checkMarkup(t, target, body, min(tt.lines, 1))
	}
	// The detail's hours add up to the bar that was clicked.
	for ci, class := range barClasses {
		total := barSelect(sample).Marks[ci].(plot.Bar).Y[3]
		d := barSelectDetail(sample, hx.Selection{Chart: "bar-select", X: "accounts & login", Series: class})
		sum := 0.0
		for _, v := range d.Marks[0].(plot.Line).Y {
			sum += v
		}
		if sum != total {
			t.Errorf("%s: the detail's hours sum to %v, the bar is %v", class, sum, total)
		}
	}
}

// TestBarAutosize checks both sized cards: the width card takes hp-w and
// keeps its height, and its month labels are whole, shortened or thinned
// by width; the both card takes hp-w and hp-h; bad values give the
// default.
func TestBarAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/bar", nil).Body.String()
	for _, want := range []string{
		`<div id="bar-autosize-body" class="chart box" hx-plot:autosize hx-get="/bar/chart/bar-autosize" hx-trigger="load, htmx:plot:resize" hx-swap="innerMorph">`,
		`<div id="bar-autosize-both-body" class="chart box box-both" hx-plot:autosize="both" hx-get="/bar/chart/bar-autosize-both" hx-trigger="load, htmx:plot:resize" hx-swap="innerMorph">`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	for _, tt := range []struct {
		target, size, title string
	}{
		{"/bar/chart/bar-autosize?hp-w=500&hp-h=999", `viewBox="0 0 500 260"`, "drawn 500 px wide"},
		{"/bar/chart/bar-autosize?hp-w=-3", `viewBox="0 0 640 260"`, "drawn 640 px wide"},
		{"/bar/chart/bar-autosize-both?hp-w=420&hp-h=280", `viewBox="0 0 420 280"`, "drawn at 420 × 280 px"},
		{"/bar/chart/bar-autosize-both?hp-w=1e9&hp-h=NaN", `viewBox="0 0 4096 300"`, "drawn at 4096 × 300 px"},
	} {
		body := get(t, h, tt.target, htmxRequest).Body.String()
		if !strings.Contains(body, tt.size) || !strings.Contains(body, tt.title) {
			t.Errorf("%s: not %s with %q", tt.target, tt.size, tt.title)
		}
		checkMarkup(t, tt.target, body, 1)
	}
	for _, tt := range []struct {
		width           string
		labels, shorter int // x labels drawn, and how many end in an ellipsis
	}{
		{"1100", 12, 0}, // whole
		{"700", 12, -1}, // shortened to their bands, none dropped
		{"400", -1, 0},  // thinned, none shortened
	} {
		body := get(t, h, "/bar/chart/bar-autosize?hp-w="+tt.width, htmxRequest).Body.String()
		ticks := regexp.MustCompile(`<g class="hp-axis hp-axis-x"(?s:.*?)</g>`).FindString(body)
		n, short := strings.Count(ticks, "<text"), strings.Count(ticks, "…</text>")
		switch {
		case tt.labels == 12 && n != 12,
			tt.labels == -1 && (n >= 12 || n == 0),
			tt.shorter == 0 && short != 0,
			tt.shorter == -1 && short == 0:
			t.Errorf("%s px: %d labels, %d shortened", tt.width, n, short)
		}
	}
}

// TestBarThemes checks the themes card: links to this card in light, dark
// and Trace, and four series in slots 1 to 4 with no color of their own.
func TestBarThemes(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/bar?theme=dark", nil).Body.String()
	nav := regexp.MustCompile(`(?s)<nav class="card-themes".*?</nav>`).FindString(page)
	for _, want := range []string{
		`href="bar?theme=light#ex-bar-themes"`, `href="bar?theme=dark#ex-bar-themes"`, `href="bar?palette=trace#ex-bar-themes"`,
		`aria-current="true">Dark<`,
	} {
		if !strings.Contains(nav, want) {
			t.Errorf("themes card lacks %s", want)
		}
	}
	body := get(t, h, "/bar/chart/bar-themes", htmxRequest).Body.String()
	for _, slot := range []string{"hp-s1", "hp-s2", "hp-s3", "hp-s4"} {
		if !strings.Contains(body, `class="hp-series `+slot+`"`) {
			t.Errorf("bar-themes has no series in %s", slot)
		}
	}
	if regexp.MustCompile(`(?:fill|stroke)="#`).MatchString(body) {
		t.Error("bar-themes picks a color itself")
	}
}
