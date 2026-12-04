package main

import (
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// The candlestick page's endpoints, one test per mode it wires, as
// line_test.go does for the line page.

func TestCandlePage(t *testing.T) { testPage(t, &candlePage) }

// candleRE matches a drawn candle: its id, its classes and its path.
var candleRE = regexp.MustCompile(`<path id="([a-z-]+-b-[^"]*)" class="hp-candle((?: hp-ohlc)?) (hp-up|hp-down)" d="([^"]*)"`)

// candles returns a chart's candles by id, and how many are OHLC bars.
func candles(body string) (byID map[string]string, ohlc int) {
	byID = map[string]string{}
	for _, m := range candleRE.FindAllStringSubmatch(body, -1) {
		byID[m[1]] = m[3]
		if m[2] != "" {
			ohlc++
		}
	}
	return byID, ohlc
}

// ms is an instant as epoch milliseconds, as data-hp-x writes it.
func ms(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) }

// TestCandleModes checks the page shows every mode: candles over Times
// are a time axis, which the client slides and brushes (spec/spec.md
// §6.6, §6.8.3 rule 1), and the trading days a band axis.
func TestCandleModes(t *testing.T) {
	var p *pageSite
	for _, q := range mustSite(t).pages {
		if q.Page == &candlePage {
			p = q
		}
	}
	if p == nil {
		t.Fatal("the candle page is missing")
	}
	for _, c := range p.cards {
		want := "time"
		if c.ID == "candle-trading-days" {
			want = "band"
		}
		if c.XKind != want {
			t.Errorf("%s: x kind %q, want %s", c.ID, c.XKind, want)
		}
	}
	for _, m := range modes {
		if p.first(m) == nil {
			t.Errorf("no candle card shows %v", m)
		}
	}
	if len(p.Gaps) != 0 {
		t.Errorf("gaps %v: every mode has a card", p.Gaps)
	}
}

// TestCandleStatic checks what the static cards' notes claim: hollow
// rises and filled falls in a padded domain with an average beside them,
// trading days on a band axis, OHLC bars when narrow, and missing and
// impossible prices that draw nothing and read as no data.
func TestCandleStatic(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	chart := func(id string) string {
		body := get(t, h, "/candle/chart/"+id, htmxRequest).Body.String()
		checkMarkup(t, id, body, 1)
		return body
	}

	// Daily: 42 candles, none OHLC, rises hollow, the x domain half a
	// day past both ends, mode x, part columns and the average's column.
	daily := chart("candle-daily")
	byID, ohlc := candles(daily)
	xs := candleDays(42)
	if len(byID) != 42 || ohlc != 0 {
		t.Errorf("daily: %d candles, %d OHLC; want 42 candles", len(byID), ohlc)
	}
	if !regexp.MustCompile(`class="hp-candle hp-up" d="[^"]*" fill="none"`).MatchString(daily) ||
		!regexp.MustCompile(`class="hp-candle hp-down" d="[^"]*" fill="currentColor"`).MatchString(daily) {
		t.Error("daily: rises are not hollow, or falls not filled")
	}
	if d := xDomainRE.FindStringSubmatch(daily); len(d) < 3 ||
		d[1] != ms(xs[0].Add(-12*time.Hour)) || d[2] != ms(xs[41].Add(12*time.Hour)) {
		t.Errorf("daily: x domain %v, want half a day past the first and last candles", d)
	}
	for _, want := range []string{
		`"mode":"x"`, `<th scope="col" data-hp-part="Open">Open</th>`,
		`<th scope="col" data-hp-part="Change">Change</th><th scope="col">5-day average</th>`,
	} {
		if !strings.Contains(daily, want) {
			t.Errorf("daily: lacks %s", want)
		}
	}

	// Trading days: 20 bands, no weekend among them, and the stop rule.
	trading := chart("candle-trading-days")
	if byID, _ := candles(trading); len(byID) != 20 {
		t.Errorf("trading days: %d candles, want 20", len(byID))
	}
	for _, want := range []string{`data-hp-x="band"`, `"mode":"band"`, `"k":"Mar 2"`, `"k":"Mar 27"`, `class="hp-rule"`} {
		if !strings.Contains(trading, want) {
			t.Errorf("trading days: lacks %s", want)
		}
	}
	if strings.Contains(trading, `"k":"Mar 7"`) || strings.Contains(trading, `"k":"Mar 8"`) {
		t.Error("trading days: a weekend has a band")
	}

	// Narrow: every candle an OHLC bar.
	narrow := chart("candle-narrow")
	if byID, ohlc := candles(narrow); len(byID) != 182 || ohlc != 182 {
		t.Errorf("narrow: %d candles, %d OHLC; want all 182 OHLC", len(byID), ohlc)
	}

	// Missing: two days not drawn, their candle reading the missing form
	// beside the average, both rows' part cells missing, and the
	// impossible one counted.
	missing := chart("candle-missing")
	days := candleDays(14)
	if byID, _ := candles(missing); len(byID) != 12 {
		t.Errorf("missing: %d candles, want 12", len(byID))
	}
	cell := `<td><span aria-hidden="true">–</span><span class="hp-sr"> no data</span></td>`
	for _, d := range []int{5, 9} {
		day := days[d]
		key := day.Format(time.RFC3339)
		if !regexp.MustCompile(`"k":"` + key + `","v":\[\[1,"ACME","–"\],\[2,"3-day average","[0-9.]+"\]\]`).MatchString(missing) {
			t.Errorf("missing: %s does not read as no data beside the average", key)
		}
		row := `<th scope="row">` + day.Format("Jan 2, 2006") + `</th>` + strings.Repeat(cell, 5)
		if !strings.Contains(missing, row) {
			t.Errorf("missing: the row of %s lacks five missing part cells", key)
		}
	}
	if !strings.Contains(missing, "1 candle is out of order and not shown.") {
		t.Error("missing: the description does not count the impossible candle")
	}
}

// TestCandleLive checks the stream card's box: it asks the live endpoint
// for the stream element at its width.
func TestCandleLive(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/candle", nil).Body.String()
	want := `<div id="candle-stream-body" class="chart box" hx-plot:autosize hx-get="/candle/live/candle-stream" hx-trigger="load, htmx:plot:resize" hx-swap="innerHTML">`
	if !strings.Contains(page, want) {
		t.Errorf("page lacks %s", want)
	}
	w := get(t, h, "/candle/live/candle-stream?hp-w=420", htmxRequest)
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.HasPrefix(body, `<div class="stream" hx-sse:connect="/candle/stream/candle-stream?hp-w=420" hx-swap="innerMorph">`) {
		t.Errorf("live: %d %.120s", w.Code, body)
	}
	checkMarkup(t, "live", body, 1)
}

// TestCandleStream checks the slide: one chart a frame, 420 wide and
// animated, whose 30-second window ends half a second past its id's
// second and moves on each frame; a candle keeps its id and direction
// from frame to frame, so the morph matches it and the slide moves it.
func TestCandleStream(t *testing.T) {
	srv := httptest.NewServer(tickingServer(t))
	defer srv.Close()
	res, cancel := openStream(t, srv, "/candle/stream/candle-stream?hp-w=420", nil)
	defer cancel()
	defer res.Body.Close()
	msgs := readMessages(t, res.Body, 3)
	var prev map[string]string
	prevEnd := int64(0)
	for i, m := range msgs {
		id, err := strconv.ParseInt(m.id, 10, 64)
		if err != nil {
			t.Fatalf("message %d: id %q", i, m.id)
		}
		if strings.Count(m.data, "<svg ") != 1 || !strings.Contains(m.data, ` id="candle-stream"`) ||
			!strings.Contains(m.data, `width="420"`) || !strings.Contains(m.data, `class="hp hp-anim"`) {
			t.Errorf("message %d is not one animated chart 420 wide: %.80q", i, m.data)
		}
		d := xDomainRE.FindStringSubmatch(m.data)
		if d == nil {
			t.Fatalf("message %d has no time domain", i)
		}
		start, _ := strconv.ParseInt(d[1], 10, 64)
		end, _ := strconv.ParseInt(d[2], 10, 64)
		if end-start != 30000 || end != id*1000+500 {
			t.Errorf("message %d: window %s to %s, want the 30 s ending half a second after %d", i, d[1], d[2], id)
		}
		if prevEnd != 0 && end <= prevEnd {
			t.Errorf("message %d: the window did not move on", i)
		}
		prevEnd = end
		byID, ohlc := candles(m.data)
		if len(byID) != 32 || ohlc != 0 {
			t.Errorf("message %d: %d candles (%d OHLC), want 30 and the 2 before, none OHLC", i, len(byID), ohlc)
		}
		kept := 0
		for cid, dir := range byID {
			if was, ok := prev[cid]; ok {
				kept++
				if was != dir {
					t.Errorf("message %d: candle %s turned from %s to %s", i, cid, was, dir)
				}
			}
		}
		if prev != nil && kept < 28 {
			t.Errorf("message %d: only %d candles kept their ids", i, kept)
		}
		prev = byID
		checkMarkup(t, "message", m.data, 1)
	}
}

// TestCandlePoll checks polling with content tags: the page seeds the
// tag a poll within the same candle gets; a poll that echoes it gets a
// bodiless 304; and the next candle moves the window on by one, every
// candle keeping its id and direction.
func TestCandlePoll(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/candle", nil).Body.String()
	m := regexp.MustCompile(`<div id="candle-poll-body" class="chart" hx-get="/candle/chart/candle-poll" hx-trigger="every 2s" hx-swap="innerMorph" hx-ptag="([^"]*)">`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the page has no polling box with a seeded hx-ptag")
	}
	seed := html.UnescapeString(m[1])
	if w := get(t, h, "/candle/chart/candle-poll", poll(seed)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("first poll with the seeded tag: status %d, %d bytes; want a bodiless 304", w.Code, w.Body.Len())
	}
	first := get(t, h, "/candle/chart/candle-poll", poll(""))
	tag := first.Header().Get("HX-PTag")
	if first.Code != http.StatusOK || tag != seed {
		t.Fatalf("poll: %d, tag %q, want 200 and the seed %q", first.Code, tag, seed)
	}
	checkMarkup(t, "poll", first.Body.String(), 1)
	now = epoch.Add(9 * time.Second) // epoch is 14:20:30: the candle runs to :40
	if w := get(t, h, "/candle/chart/candle-poll", poll(tag)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("same candle: %d, %d bytes; want a bodiless 304", w.Code, w.Body.Len())
	}
	now = epoch.Add(10 * time.Second)
	next := get(t, h, "/candle/chart/candle-poll", poll(tag))
	if nt := next.Header().Get("HX-PTag"); next.Code != http.StatusOK || nt == tag || nt == "" {
		t.Fatalf("after the next candle: %d, tag %q; want 200 and a new tag", next.Code, nt)
	}
	d0, d1 := xDomainRE.FindStringSubmatch(first.Body.String()), xDomainRE.FindStringSubmatch(next.Body.String())
	a, _ := strconv.ParseInt(d0[2], 10, 64)
	b, _ := strconv.ParseInt(d1[2], 10, 64)
	if b-a != 10000 || !strings.Contains(next.Body.String(), `class="hp hp-anim"`) {
		t.Errorf("the window moved from %d to %d, or the chart is not animated; want one candle on", a, b)
	}
	was, _ := candles(first.Body.String())
	is, _ := candles(next.Body.String())
	kept := 0
	for id, dir := range is {
		if w, ok := was[id]; ok {
			kept++
			if w != dir {
				t.Errorf("candle %s turned from %s to %s", id, w, dir)
			}
		}
	}
	if len(is) != 32 || kept != 31 {
		t.Errorf("%d candles, %d kept; want 32 and all but the new one", len(is), kept)
	}
	// A day of buckets of each live card stays inside the fixed y domain.
	for _, tt := range []struct {
		series string
		step   time.Duration
	}{{"stream", time.Second}, {"poll", 10 * time.Second}} {
		ts := make(plot.Times, int(24*time.Hour/tt.step))
		for i := range ts {
			ts[i] = epoch.Add(time.Duration(i) * tt.step)
		}
		_, high, low, _ := candleBuckets(tt.series, ts, tt.step)
		if lo, hi := slices.Min(low), slices.Max(high); lo < 92 || hi > 108 {
			t.Errorf("%s: prices from %v to %v, outside the 92 to 108 domain", tt.series, lo, hi)
		}
	}
}

// TestCandleSelect checks the detail panel: a select of a day the chart
// has draws its hours, which the day's candle summarizes; anything else
// is no selection, and untrusted values are never echoed unescaped.
func TestCandleSelect(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/candle", nil).Body.String()
	for _, want := range []string{
		`<div class="drill" hx-get="/candle/detail/candle-select" hx-trigger="htmx:plot:select"`,
		`hx-target="#candle-select-detail" hx-swap="innerMorph">`,
		`<p id="candle-select-detail-status" class="status" role="status">Nothing selected yet.</p>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	for _, tt := range []struct {
		params []string
		status string
		lines  int // series (data-hp-series) in the detail
	}{
		{[]string{"hp-chart", "candle-select", "hp-x", "2026-03-05T00:00:00Z", "hp-series", "ACME"}, "Showing ACME by the hour, Mar 5.", 1},
		{[]string{"hp-chart", "candle-select", "hp-x", "2026-03-05T00:00:00.000Z"}, "Showing ACME by the hour, Mar 5.", 1}, // Enter sends no series
		{[]string{"hp-chart", "candle-select", "hp-x", "2026-03-05T12:00:00Z"}, "Nothing to show for that point.", 0},      // not a day
		{[]string{"hp-chart", "candle-select", "hp-x", "2026-04-30T00:00:00Z"}, "Nothing to show for that point.", 0},      // not on the chart
		{[]string{"hp-chart", "candle-select", "hp-x", "<script>alert(1)</script>"}, "Nothing to show for that point.", 0},
		{[]string{"hp-chart", "candle-daily", "hp-x", "2026-03-05T00:00:00Z"}, "Nothing selected yet.", 0}, // another chart's
		{nil, "Nothing selected yet.", 0}, // Close
	} {
		target := "/candle/detail/candle-select"
		if tt.params != nil {
			target = query(target, tt.params...)
		}
		w := get(t, h, target, htmxRequest)
		body := w.Body.String()
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status %d", target, w.Code)
		}
		if want := `<p id="candle-select-detail-status" class="status" role="status">` + html.EscapeString(tt.status) + `</p>`; !strings.HasPrefix(body, want) {
			t.Errorf("%s: %.140s, want %s", target, body, want)
		}
		if got := strings.Count(body, ` data-hp-series="`); got != tt.lines {
			t.Errorf("%s: %d series in the detail, want %d", target, got, tt.lines)
		}
		if strings.Contains(body, "<script>") {
			t.Errorf("%s: echoes an untrusted value", target)
		}
		checkMarkup(t, target, body, min(tt.lines, 1))
	}
	// Each candle is its day's hours: first, highest, lowest, last.
	c := candleSelect(sample).Marks[0].(plot.Candle)
	for d, day := range candleSessions {
		hours := candleSelectPanel(sample, hx.Selection{Chart: "candle-select", X: day.Format(time.RFC3339)}).Marks[0].(plot.Line).Y
		if c.Open[d] != hours[0] || c.Close[d] != hours[len(hours)-1] ||
			c.High[d] != slices.Max(hours) || c.Low[d] != slices.Min(hours) {
			t.Errorf("day %d: the candle is not its hours", d)
		}
	}
}

// TestCandleBrush checks the brush: the page wires it with a status
// line; a brushed range zooms the x domain and turns the OHLC bars back
// into candles; Reset draws the whole range; a brush that does not parse,
// or another chart's, is ignored.
func TestCandleBrush(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/candle", nil).Body.String()
	for _, want := range []string{
		`<div class="zoom" hx-plot:brush hx-get="/candle/chart/candle-brush" hx-trigger="htmx:plot:brush"`,
		`hx-target="#candle-brush-body" hx-swap="innerMorph" hx-sync="replace">`,
		`<p id="candle-brush-status" class="status" role="status">The whole range, Mar 1, 12:00 PM to Aug 30, 12:00 PM.`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	xs := candleDays(182)
	for _, tt := range []struct {
		params   []string
		code     int
		from, to time.Time // the drawn domain
		ohlc     bool
	}{
		{nil, 200, xs[0].Add(-12 * time.Hour), xs[181].Add(12 * time.Hour), true},
		{
			[]string{"hp-chart", "candle-brush", "hp-x0", "2026-04-01T00:00:00Z", "hp-x1", "2026-04-22T00:00:00Z"},
			200,
			time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 4, 22, 0, 0, 0, 0, time.UTC), false,
		},
		{[]string{"hp-x0", "2026-04-22T00:00:00Z", "hp-x1", "2026-04-01T00:00:00Z"}, 200, // reversed, no hp-chart
			time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 4, 22, 0, 0, 0, 0, time.UTC), false},
		{[]string{"hp-x0", "2026-04-01T00:00:00Z", "hp-x1", "2026-04-02T00:00:00Z"}, 200, // widened to a week
			time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC), time.Date(2026, 4, 5, 0, 0, 0, 0, time.UTC), false},
		{[]string{"hp-x0", "junk", "hp-x1", "2026-04-02T00:00:00Z"}, 204, time.Time{}, time.Time{}, false},
		{[]string{"hp-chart", "candle-daily", "hp-x0", "2026-04-01T00:00:00Z", "hp-x1", "2026-04-22T00:00:00Z"}, 204, time.Time{}, time.Time{}, false},
	} {
		target := "/candle/chart/candle-brush"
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
		if d := xDomainRE.FindStringSubmatch(body); len(d) < 3 || d[1] != ms(tt.from) || d[2] != ms(tt.to) {
			t.Errorf("%s: domain %v, want %v to %v", target, d, tt.from, tt.to)
		}
		byID, ohlc := candles(body)
		if (ohlc > 0) != tt.ohlc || (ohlc > 0 && ohlc != len(byID)) {
			t.Errorf("%s: %d of %d candles OHLC; want all or none (%v)", target, ohlc, len(byID), tt.ohlc)
		}
		zoomed := strings.Contains(body, `swap="innerHTML">Zoomed to `)
		if zoomed != (tt.params != nil) {
			t.Errorf("%s: the status line does not say whether it zoomed", target)
		}
	}
}

// TestCandleAutosize checks both sized cards: the width card takes hp-w
// and keeps its height, drawing candles when wide and OHLC bars when
// narrow; the both card takes hp-w and hp-h; bad values give the default.
func TestCandleAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/candle", nil).Body.String()
	for _, want := range []string{
		`<div id="candle-autosize-body" class="chart box" hx-plot:autosize hx-get="/candle/chart/candle-autosize" hx-trigger="load, htmx:plot:resize" hx-swap="innerMorph">`,
		`<div id="candle-autosize-both-body" class="chart box box-both" hx-plot:autosize="both" hx-get="/candle/chart/candle-autosize-both" hx-trigger="load, htmx:plot:resize" hx-swap="innerMorph">`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	for _, tt := range []struct {
		target, size, title string
		ohlc                bool
	}{
		{"/candle/chart/candle-autosize?hp-w=1000&hp-h=999", `viewBox="0 0 1000 260"`, "drawn 1000 px wide", false},
		{"/candle/chart/candle-autosize?hp-w=600", `viewBox="0 0 600 260"`, "drawn 600 px wide", false},
		{"/candle/chart/candle-autosize?hp-w=500", `viewBox="0 0 500 260"`, "drawn 500 px wide", true},
		{"/candle/chart/candle-autosize?hp-w=-3", `viewBox="0 0 640 260"`, "drawn 640 px wide", false},
		{"/candle/chart/candle-autosize-both?hp-w=420&hp-h=280", `viewBox="0 0 420 280"`, "drawn at 420 × 280 px", true},
		{"/candle/chart/candle-autosize-both?hp-w=1e9&hp-h=NaN", `viewBox="0 0 4096 300"`, "drawn at 4096 × 300 px", false},
	} {
		body := get(t, h, tt.target, htmxRequest).Body.String()
		if !strings.Contains(body, tt.size) || !strings.Contains(body, tt.title) {
			t.Errorf("%s: not %s with %q", tt.target, tt.size, tt.title)
		}
		byID, ohlc := candles(body)
		if len(byID) != 60 || (ohlc == 60) != tt.ohlc || (ohlc != 0 && ohlc != 60) {
			t.Errorf("%s: %d candles, %d OHLC; want 60, OHLC %v", tt.target, len(byID), ohlc, tt.ohlc)
		}
		checkMarkup(t, tt.target, body, 1)
	}
}

// TestCandleThemes checks the themes card: links to this card in light,
// dark and Trace, candles both ways in slot 1 and the averages in slots 2
// and 3, and no color of its own.
func TestCandleThemes(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/candle?theme=dark", nil).Body.String()
	nav := regexp.MustCompile(`(?s)<nav class="card-themes".*?</nav>`).FindString(page)
	for _, want := range []string{
		`href="candle?theme=light#ex-candle-themes"`, `href="candle?theme=dark#ex-candle-themes"`,
		`href="candle?palette=trace#ex-candle-themes"`, `aria-current="true">Dark<`,
	} {
		if !strings.Contains(nav, want) {
			t.Errorf("themes card lacks %s", want)
		}
	}
	body := get(t, h, "/candle/chart/candle-themes", htmxRequest).Body.String()
	for _, want := range []string{
		`class="hp-series hp-s1"`, `class="hp-series hp-s2"`, `class="hp-series hp-s3"`,
		`class="hp-candle hp-up"`, `class="hp-candle hp-down"`, `class="hp-legend"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("candle-themes lacks %s", want)
		}
	}
	// The averages' end dots keep a white ring as their presentation
	// fallback (plot draws it, not the card); nothing else names a color.
	rest := regexp.MustCompile(`<circle class="hp-end[^>]*>`).ReplaceAllString(body, "")
	if regexp.MustCompile(`(?:fill|stroke)="#`).MatchString(rest) {
		t.Error("candle-themes picks a color itself")
	}
}

// TestCandleData checks the data helpers' promises: every candle in
// order (low ≤ open, close ≤ high), each walk opening where it closed,
// and the average NaN until it has k closes.
func TestCandleData(t *testing.T) {
	open, high, low, closing := candleWalk("check", 500, 100, 3)
	ts := window(epoch, 500*time.Second, time.Second)
	bo, bh, bl, bc := candleBuckets("check", ts, time.Second)
	for _, c := range [][4][]float64{{open, high, low, closing}, {bo, bh, bl, bc}} {
		for i := range c[0] {
			o, hi, lo, cl := c[0][i], c[1][i], c[2][i], c[3][i]
			if lo > min(o, cl) || hi < max(o, cl) {
				t.Fatalf("candle %d out of order: %v %v %v %v", i, o, hi, lo, cl)
			}
			if i > 0 && o != c[3][i-1] {
				t.Fatalf("candle %d opens at %v, the last closed at %v", i, o, c[3][i-1])
			}
		}
	}
	avg := candleAverage([]float64{1, 2, 3, 4}, 3)
	if avg[1] == avg[1] || avg[2] != 2 || avg[3] != 3 { // NaN != NaN
		t.Errorf("average %v, want NaN, NaN, 2, 3", avg)
	}
}
