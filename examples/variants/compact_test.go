package main

import (
	"html"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The compact page's endpoints, one test per mode it wires, and the
// tables, empty charts and untrusted text it is about.

func TestCompactPage(t *testing.T) { testPage(t, &compactPage) }

// compactRowRE reads a table's row ids (spec/spec.md §4.1).
var compactRowRE = regexp.MustCompile(`<tr id="(compact-live-table-r-[^"]+)"`)

// TestCompactLiveTable checks the live table: the seeded tag gets a
// 304; each 10-second bucket adds a row and keeps the earlier rows' ids,
// so a morph keeps the reader's place; a new ten minutes starts over.
// The server never opens the table, and app.css gives it the scroll box
// the client's follow needs (spec/spec.md §6.8.7).
func TestCompactLiveTable(t *testing.T) {
	now := epoch // 14:20:30: the period began at 14:20
	h := testServer(t, &now)
	page := get(t, h, "/compact", nil).Body.String()
	m := regexp.MustCompile(`<div id="compact-live-table-body" class="chart" hx-get="/compact/chart/compact-live-table" hx-trigger="every 2s" hx-swap="innerMorph" hx-ptag="([^"]*)">`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the page has no polling box with a seeded hx-ptag")
	}
	seed := html.UnescapeString(m[1])
	if w := get(t, h, "/compact/chart/compact-live-table", poll(seed)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("first poll with the seeded tag: %d, %d bytes; want a bodiless 304", w.Code, w.Body.Len())
	}
	rows := func() []string {
		t.Helper()
		w := get(t, h, "/compact/chart/compact-live-table", poll(""))
		body := w.Body.String()
		if w.Code != http.StatusOK || !strings.Contains(body, `<details class="table-view"><summary>View as table</summary>`) {
			t.Fatalf("poll: %d, %.80s", w.Code, body)
		}
		checkMarkup(t, "live table", body, 1)
		var ids []string
		for _, m := range compactRowRE.FindAllStringSubmatch(body, -1) {
			ids = append(ids, m[1])
		}
		return ids
	}
	first := rows()
	if len(first) != 4 { // 14:20:00, :10, :20, :30
		t.Fatalf("%d rows at 14:20:30, want 4", len(first))
	}
	now = epoch.Add(10 * time.Second)
	next := rows()
	if len(next) != 5 || strings.Join(next[:4], " ") != strings.Join(first, " ") {
		t.Errorf("a bucket later: rows %v, want the first four and one more", next)
	}
	now = time.Date(2026, 3, 3, 14, 30, 5, 0, time.UTC)
	if again := rows(); len(again) != 1 {
		t.Errorf("a new ten minutes: %d rows, want 1", len(again))
	}
	if strings.Contains(page, "<details open") || strings.Contains(page, `<details class="table-view" open`) {
		t.Error("the server opens a table; keep-open is the client's (spec/spec.md §6.8.7)")
	}
	if !strings.Contains(appCSS, "#compact-live-table-body .table-scroll { max-height: 12rem; overflow-y: auto }") {
		t.Error("app.css gives the live table no scroll box, so there is nothing to follow")
	}
}

// TestCompactLiveSparks checks the polled sparklines: a 304 for the seed
// and within the bucket, new sparklines and a new tag after it.
func TestCompactLiveSparks(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/compact", nil).Body.String()
	m := regexp.MustCompile(`<div id="compact-live-sparks-body" class="chart" hx-get="/compact/chart/compact-live-sparks" hx-trigger="every 2s" hx-swap="innerMorph" hx-ptag="([^"]*)">`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the page has no polling box with a seeded hx-ptag")
	}
	seed := html.UnescapeString(m[1])
	now = epoch.Add(9 * time.Second)
	if w := get(t, h, "/compact/chart/compact-live-sparks", poll(seed)); w.Code != http.StatusNotModified {
		t.Errorf("same bucket: %d, want 304", w.Code)
	}
	now = epoch.Add(10 * time.Second)
	w := get(t, h, "/compact/chart/compact-live-sparks", poll(seed))
	if tag := w.Header().Get("HX-PTag"); w.Code != http.StatusOK || tag == seed || tag == "" {
		t.Errorf("next bucket: %d, tag %q; want 200 and a new tag", w.Code, tag)
	}
	body := w.Body.String()
	if n := strings.Count(body, `<svg xmlns="http://www.w3.org/2000/svg" class="hp-spark"`); n != 3 {
		t.Errorf("%d sparklines, want 3", n)
	}
	if strings.Contains(body, `class="hp"`) {
		t.Error("a sparkline is drawn as a chart (spec/spec.md §6.4)")
	}
	checkMarkup(t, "live sparks", body, 3)
}

// TestCompactNoData checks the empty cases: a sparkline with no finite
// value is named "no data" and its Latest cell is a dash with no unit;
// the empty chart says No data and keeps its table, with no rows.
func TestCompactNoData(t *testing.T) {
	now := epoch
	page := get(t, testServer(t, &now), "/compact", nil).Body.String()
	for _, want := range []string{
		`aria-label="Offline sensor: no data"`,
		`aria-label="New sensor: no data"`,
		`<th scope="row">Offline sensor</th>`,
		`<td class="num">–</td>`,
		`<td class="num">19.5 °C</td>`,
		`hp-empty`,
		`<table class="hp-table" id="compact-empty-table"><caption>Errors today</caption>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	if strings.Contains(page, "– °C") {
		t.Error("a sparkline with no data shows its unit after the dash")
	}
	empty := regexp.MustCompile(`(?s)<table class="hp-table" id="compact-empty-table">.*?</table>`).FindString(page)
	if !strings.Contains(empty, "<tbody></tbody>") {
		t.Errorf("the empty chart's table has rows: %s", empty)
	}
}

// TestCompactUntrusted checks that names that look like markup reach the
// page only as text: escaped in the SVG, its metadata and the table.
func TestCompactUntrusted(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/compact", nil).Body.String()
	checkMarkup(t, "compact", page, 1)
	card := regexp.MustCompile(`(?s)<article class="card" id="ex-compact-untrusted".*?</article>`).FindString(page)
	figure, _, ok := strings.Cut(card, `<div class="card-code">`) // the code shows the source, escaped
	if !ok {
		t.Fatal("the page has no untrusted-text card with code")
	}
	for _, raw := range []string{"<script>", "<img", "<b>", "<i>", "</table></details>", "<votes>"} {
		if strings.Contains(figure, raw) {
			t.Errorf("the card's chart or table has a raw %s", raw)
		}
	}
	for _, want := range []string{
		`<th scope="row">&lt;script&gt;alert(1)&lt;/script&gt;</th>`,
		`<th scope="row">&lt;img src=x onerror=alert(1)&gt;</th>`,
		`<th scope="col">&lt;i&gt;this&lt;/i&gt; week</th>`,
		`<td>42 &lt;votes&gt;</td>`,
		`<caption>Votes by team, &lt;b&gt;&quot;live&quot;&lt;/b&gt; &amp; unfiltered</caption>`,
		`Ünïcödé ✓ 🙂`,
		"\x5cu003cscript\x5cu003e", // the hover metadata's JSON escape (spec/spec.md §3.5)
	} {
		if !strings.Contains(figure, want) {
			t.Errorf("the card lacks %s", want)
		}
	}
	if n := strings.Count(figure, "<table"); n != 1 {
		t.Errorf("%d tables in the card, want 1: a category closed the table", n)
	}
}

// TestCompactAutosize checks the sized sparklines: drawn at the box's
// width less the text columns, never under 60 px.
func TestCompactAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/compact", nil).Body.String()
	if want := `<div id="compact-autosize-body" class="chart box" hx-plot:autosize hx-get="/compact/chart/compact-autosize" hx-trigger="load, htmx:plot:resize" hx-swap="innerMorph">`; !strings.Contains(page, want) {
		t.Errorf("page lacks %s", want)
	}
	for _, tt := range []struct{ query, width string }{
		{"?hp-w=500", `width="200"`},
		{"?hp-w=320", `width="60"`},
		{"?hp-w=1e9", `width="3796"`}, // hp-w is clamped to 4096
		{"", `width="340"`},
	} {
		body := get(t, h, "/compact/chart/compact-autosize"+tt.query, htmxRequest).Body.String()
		if n := strings.Count(body, `class="hp-spark" viewBox="0 0 `); n != 2 || strings.Count(body, tt.width) != 2 {
			t.Errorf("%s: %d sparklines, want 2 with %s", tt.query, n, tt.width)
		}
		checkMarkup(t, "autosize"+tt.query, body, 2)
	}
	if want := `<div id="compact-autosize-both-body" class="chart box box-both" hx-plot:autosize="both" hx-get="/compact/chart/compact-autosize-both" hx-trigger="load, htmx:plot:resize" hx-swap="innerMorph">`; !strings.Contains(page, want) {
		t.Errorf("page lacks %s", want)
	}
	for _, tt := range []struct{ query, size string }{
		{"?hp-w=500&hp-h=300", `width="200" height="118"`},
		{"?hp-w=500&hp-h=60", `width="200" height="10"`},
		{"?hp-w=x", `width="340" height="118"`},
	} {
		body := get(t, h, "/compact/chart/compact-autosize-both"+tt.query, htmxRequest).Body.String()
		if strings.Count(body, tt.size) != 2 {
			t.Errorf("%s: sparklines are not %s", tt.query, tt.size)
		}
		checkMarkup(t, "autosize-both"+tt.query, body, 2)
	}
}
