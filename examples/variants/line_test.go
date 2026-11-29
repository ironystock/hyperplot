package main

import (
	"bufio"
	"context"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/hx"
)

// The line page's endpoints, one test per mode it wires: the model for
// the other pages' test files.

func TestLinePage(t *testing.T) { testPage(t, &linePage) }

// tickingServer moves one second on per clock read, so every stream tick
// is a new frame.
func tickingServer(t *testing.T) http.Handler {
	t.Helper()
	var n atomic.Int64
	return newServer(mustSite(t), func() time.Time {
		return epoch.Add(time.Duration(n.Add(1)) * time.Second)
	}, time.UTC, 5*time.Millisecond).routes()
}

type message struct{ id, retry, data string }

func openStream(t *testing.T, srv *httptest.Server, path string, header http.Header) (*http.Response, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("Accept", "text/event-stream")
	res, err := srv.Client().Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		cancel()
		t.Fatalf("Content-Type %q, want text/event-stream", ct)
	}
	return res, cancel
}

// readMessages parses n messages that carry data from an event stream.
func readMessages(t *testing.T, r io.Reader, n int) []message {
	t.Helper()
	var msgs []message
	var cur message
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for len(msgs) < n && sc.Scan() {
		line := sc.Text()
		field, value, _ := strings.Cut(line, ": ")
		switch {
		case line == "":
			if cur.data != "" {
				msgs = append(msgs, cur)
			}
			cur = message{}
		case field == "retry":
			cur.retry = value
		case field == "id":
			cur.id = value
		case field == "data":
			if cur.data != "" {
				cur.data += "\n"
			}
			cur.data += value
		}
	}
	if len(msgs) < n {
		t.Fatalf("got %d messages, want %d (scan error: %v)", len(msgs), n, sc.Err())
	}
	return msgs
}

var xDomainRE = regexp.MustCompile(`data-hp-x="time (\d+) (\d+)"`)

// TestLineStream reads frames as hx-sse would: each message is one whole
// chart with its table at the stream's width, with an id a second after
// the last, the first with retry:, and each frame's window a second on,
// which is what makes hx-plot.js slide (spec/spec.md §4.5, §6.8.3).
func TestLineStream(t *testing.T) {
	srv := httptest.NewServer(tickingServer(t))
	defer srv.Close()
	res, cancel := openStream(t, srv, "/line/stream/line-stream?hp-w=500", nil)
	defer cancel()
	defer res.Body.Close()
	msgs := readMessages(t, res.Body, 3)
	// hx-sse 4.0.2 applies retry only on a message that carries data.
	if msgs[0].retry != "2000" {
		t.Errorf("first message retry %q, want 2000", msgs[0].retry)
	}
	prev, prevEnd := int64(0), int64(0)
	for i, m := range msgs {
		id, err := strconv.ParseInt(m.id, 10, 64)
		if err != nil || id <= prev {
			t.Errorf("message %d: id %q, want a second after %d", i, m.id, prev)
		}
		prev = id
		if strings.Count(m.data, "<svg ") != 1 || !strings.Contains(m.data, ` id="line-stream"`) ||
			!strings.Contains(m.data, `id="line-stream-table"`) {
			t.Errorf("message %d is not one chart with its table: %.80q", i, m.data)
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
			t.Errorf("message %d: window %s to %s, want the minute ending at its id %d", i, d[1], d[2], id)
		}
		if prevEnd != 0 && end <= prevEnd {
			t.Errorf("message %d: the window did not move on", i)
		}
		prevEnd = end
		checkMarkup(t, "message", m.data, 1)
	}
}

func TestLineStreamStopsOnDisconnect(t *testing.T) {
	srv := httptest.NewServer(tickingServer(t))
	defer srv.Close()
	res, cancel := openStream(t, srv, "/line/stream/line-stream", nil)
	readMessages(t, res.Body, 2)
	cancel() // the tab closes
	_ = res.Body.Close()
	done := make(chan struct{})
	go func() {
		srv.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream handler is still running after the client disconnected")
	}
}

// TestLineStreamResume checks that a reconnect with Last-Event-ID does
// not send that second again.
func TestLineStreamResume(t *testing.T) {
	var n atomic.Int64
	s := newServer(mustSite(t), func() time.Time {
		if n.Add(1) <= 3 { // a few ticks within the known second, then the next
			return epoch
		}
		return epoch.Add(time.Second)
	}, time.UTC, 5*time.Millisecond)
	srv := httptest.NewServer(s.routes())
	defer srv.Close()
	known := strconv.FormatInt(epoch.Unix(), 10)
	res, cancel := openStream(t, srv, "/line/stream/line-stream", http.Header{hx.HeaderLastEventID: {known}})
	defer cancel()
	defer res.Body.Close()
	if got, want := readMessages(t, res.Body, 1)[0].id, strconv.FormatInt(epoch.Unix()+1, 10); got != want {
		t.Errorf("first message id %s, want %s (the second after %s)", got, want, known)
	}
}

// noFlush hides the recorder's Flush, so hx.NewStream cannot stream.
type noFlush struct{ http.ResponseWriter }

func TestLineStreamCannotStart(t *testing.T) {
	now := epoch
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/line/stream/line-stream", nil)
	w := httptest.NewRecorder()
	testServer(t, &now).ServeHTTP(noFlush{w}, r)
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("HX-Reswap") != "none" {
		t.Errorf("status %d, HX-Reswap %q; want 503 and none", w.Code, w.Header().Get("HX-Reswap"))
	}
}

// TestLineLive checks the stream card's box: the page draws the first
// frame with no stream, and the live endpoint answers with a stream
// element whose URL carries the box's width.
func TestLineLive(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/line", nil).Body.String()
	for _, want := range []string{
		`<div id="line-stream-body" class="chart box" hx-plot:autosize hx-get="/line/live/line-stream" hx-trigger="load, htmx:plot:resize" hx-swap="innerHTML">`,
		`<div class="stream"><svg`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	if strings.Contains(page, "hx-sse:connect") {
		t.Error("the page connects a stream itself; only the live endpoint's element may")
	}
	for _, tt := range []struct{ query, url, width string }{
		{"?hp-w=500", "/line/stream/line-stream?hp-w=500", `width="500"`},
		{"?hp-w=9999", "/line/stream/line-stream?hp-w=4096", `width="4096"`}, // clamped
		{"?hp-w=abc", "/line/stream/line-stream", `width="640"`},
		{"", "/line/stream/line-stream", `width="640"`},
	} {
		w := get(t, h, "/line/live/line-stream"+tt.query, htmxRequest)
		body := w.Body.String()
		if w.Code != http.StatusOK || !strings.HasPrefix(body, `<div class="stream" hx-sse:connect="`+tt.url+`" hx-swap="innerMorph">`) {
			t.Errorf("%s: %d %.120s", tt.query, w.Code, body)
		}
		if !strings.Contains(body, tt.width) {
			t.Errorf("%s: chart is not %s", tt.query, tt.width)
		}
		checkMarkup(t, "live"+tt.query, body, 1)
	}
}

// poll is a request as htmx and the ptag extension send it.
func poll(tag string) http.Header {
	h := http.Header{"Hx-Request": {"true"}, "Hx-Request-Type": {"partial"}}
	if tag != "" {
		h.Set("HX-PTag", tag)
	}
	return h
}

// TestLinePoll checks polling with content tags: the page seeds the tag
// a poll in the same bucket gets, so the first poll is a 304; a poll that
// echoes the tag, in every form hx-ptag may send it, gets a bodiless 304;
// and after the data moves on, the new chart and a new tag.
func TestLinePoll(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/line", nil).Body.String()
	m := regexp.MustCompile(`<div id="line-poll-body" class="chart" hx-get="/line/chart/line-poll" hx-trigger="every 2s" hx-swap="innerMorph" hx-ptag="([^"]*)">`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the page has no polling box with a seeded hx-ptag")
	}
	seed := html.UnescapeString(m[1])
	if w := get(t, h, "/line/chart/line-poll", poll(seed)); w.Code != http.StatusNotModified {
		t.Errorf("first poll with the seeded tag: status %d, want 304", w.Code)
	}

	first := get(t, h, "/line/chart/line-poll", poll(""))
	tag := first.Header().Get("HX-PTag")
	if first.Code != http.StatusOK || tag != seed {
		t.Fatalf("poll: %d, tag %q, want 200 and the seed %q", first.Code, tag, seed)
	}
	checkMarkup(t, "poll", first.Body.String(), 1)
	now = epoch.Add(9 * time.Second) // epoch is 14:20:30: the bucket runs to :40
	for _, sent := range []string{tag, strings.Trim(tag, `"`), `W/` + tag, "  " + tag + " "} {
		w := get(t, h, "/line/chart/line-poll", poll(sent))
		if w.Code != http.StatusNotModified || w.Body.Len() != 0 || w.Header().Get("HX-PTag") != tag {
			t.Errorf("HX-PTag %q: %d, %d bytes, tag %q; want a bodiless 304 with %q", sent, w.Code, w.Body.Len(), w.Header().Get("HX-PTag"), tag)
		}
	}
	if w := get(t, h, "/line/chart/line-poll", poll(`"hp-0000000000000000"`)); w.Code != http.StatusOK {
		t.Errorf("a foreign tag: status %d, want 200", w.Code)
	}
	now = epoch.Add(10 * time.Second)
	w := get(t, h, "/line/chart/line-poll", poll(tag))
	if next := w.Header().Get("HX-PTag"); w.Code != http.StatusOK || next == tag || next == "" {
		t.Errorf("after the data moved on: %d, tag %q; want 200 and a new tag", w.Code, next)
	}
}

// TestLineSelect checks the detail panel: a select of a point the chart
// has draws that hour, for the clicked region or all of them; anything
// else is no selection, and untrusted values are never echoed unescaped.
func TestLineSelect(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/line", nil).Body.String()
	for _, want := range []string{
		`<div class="drill" hx-get="/line/detail/line-select" hx-trigger="htmx:plot:select"`,
		`hx-target="#line-select-detail" hx-swap="innerMorph">`,
		`<section id="line-select-detail" class="detail"`,
		`<p id="line-select-detail-status" class="status" role="status">Nothing selected yet.</p>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	key := "2026-03-02T05:00:00Z" // the sixth hour of lineSelect
	for _, tt := range []struct {
		params []string
		status string
		bars   int // series groups (data-hp-series) in the detail: one per region shown
	}{
		{[]string{"hp-chart", "line-select", "hp-x", key, "hp-series", "eu-west"}, "Showing Requests by endpoint, Mar 2, 5 AM.", 1},
		{[]string{"hp-chart", "line-select", "hp-x", key}, "Showing Requests by endpoint, Mar 2, 5 AM.", 3},  // Enter sends no series
		{[]string{"hp-x", key, "hp-series", "<b>mars</b>"}, "Showing Requests by endpoint, Mar 2, 5 AM.", 3}, // unknown series: all
		{[]string{"hp-chart", "line-select", "hp-x", "2026-03-09T05:00:00Z"}, "Nothing to show for that point.", 0},
		{[]string{"hp-chart", "line-select", "hp-x", "<script>alert(1)</script>"}, "Nothing to show for that point.", 0},
		{[]string{"hp-chart", "line-brush", "hp-x", key}, "Nothing selected yet.", 0}, // another chart's
		{nil, "Nothing selected yet.", 0}, // Close
	} {
		target := "/line/detail/line-select"
		if tt.params != nil {
			target = query(target, tt.params...)
		}
		w := get(t, h, target, htmxRequest)
		body := w.Body.String()
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status %d", target, w.Code)
		}
		if want := `<p id="line-select-detail-status" class="status" role="status">` + html.EscapeString(tt.status) + `</p>`; !strings.HasPrefix(body, want) {
			t.Errorf("%s: %.140s, want %s", target, body, want)
		}
		if got := strings.Count(body, ` data-hp-series="`); got != tt.bars {
			t.Errorf("%s: %d series in the detail, want %d", target, got, tt.bars)
		}
		if strings.Contains(body, "<script>") || strings.Contains(body, "<b>mars") {
			t.Errorf("%s: echoes an untrusted value", target)
		}
		checkMarkup(t, target, body, min(tt.bars, 1))
	}
}

// TestLineBrush checks brush to zoom: a brush in either order, as RFC
// 3339 or datetime-local, fixes the x domain to the range; a tiny brush
// is widened to six hours; one that does not parse, or another chart's,
// is a 204; Reset (no range) is the whole range. The status line rides
// along as an <hx-partial>.
func TestLineBrush(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/line", nil).Body.String()
	for _, want := range []string{
		`<div class="zoom" hx-plot:brush hx-get="/line/chart/line-brush" hx-trigger="htmx:plot:brush"`,
		`hx-target="#line-brush-body" hx-swap="innerMorph" hx-sync="replace">`,
		`<p id="line-brush-status" class="status" role="status">The whole range, Mar 2, 12:00 AM to Mar 15, 11:00 PM.`,
		`<button type="button" hx-get="/line/chart/line-brush" hx-target="#line-brush-body"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	ms := func(s string) string {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			panic(err)
		}
		return strconv.FormatInt(t.UnixMilli(), 10)
	}
	for _, tt := range []struct {
		params      []string
		code        int
		from, to    string // the drawn domain
		status      string
		zoomedRange bool
	}{
		{
			[]string{"hp-chart", "line-brush", "hp-x0", "2026-03-03T00:00:00Z", "hp-x1", "2026-03-04T00:00:00Z"},
			200,
			"2026-03-03T00:00:00Z", "2026-03-04T00:00:00Z", "Zoomed to Mar 3, 12:00 AM to Mar 4, 12:00 AM.", true,
		},
		{[]string{"hp-x0", "2026-03-04T00:00:00.000Z", "hp-x1", "2026-03-03T00:00:00Z"}, 200, // reversed, no hp-chart
			"2026-03-03T00:00:00Z", "2026-03-04T00:00:00Z", "Zoomed to Mar 3, 12:00 AM to Mar 4, 12:00 AM.", true},
		{[]string{"hp-chart", "line-brush", "hp-x0", "2026-03-03T00:00", "hp-x1", "2026-03-04T00:00"}, 200, // datetime-local
			"2026-03-03T00:00:00Z", "2026-03-04T00:00:00Z", "Zoomed to Mar 3, 12:00 AM to Mar 4, 12:00 AM.", true},
		{[]string{"hp-x0", "2026-03-03T12:00:00Z", "hp-x1", "2026-03-03T12:00:01Z"}, 200, // widened to six hours
			"2026-03-03T09:00:00.5Z", "2026-03-03T15:00:00.5Z", "", true},
		{[]string{"hp-x0", "2026-03-01T00:00:00Z", "hp-x1", "2026-03-02T06:00:00Z"}, 200, // clipped to the data
			"2026-03-02T00:00:00Z", "2026-03-02T06:00:00Z", "", true},
		{nil, 200, "2026-03-02T00:00:00Z", "2026-03-15T23:00:00Z", "The whole range, Mar 2, 12:00 AM to Mar 15, 11:00 PM. Drag across the chart to zoom in.", false},
		{[]string{"hp-x0", "junk", "hp-x1", "2026-03-04T00:00:00Z"}, 204, "", "", "", false},
		{[]string{"hp-x0", "1772546400000", "hp-x1", "1772547600000"}, 204, "", "", "", false}, // numbers on a time axis
		{[]string{"hp-x0", "2026-03-03T00:00:00Z", "hp-x1", "2026-03-03T00:00:00Z"}, 204, "", "", "", false},
		{[]string{"hp-chart", "line-select", "hp-x0", "2026-03-03T00:00:00Z", "hp-x1", "2026-03-04T00:00:00Z"}, 204, "", "", "", false},
	} {
		target := "/line/chart/line-brush"
		if tt.params != nil {
			target = query(target, tt.params...)
		}
		w := get(t, h, target, htmxRequest)
		if w.Code != tt.code {
			t.Errorf("%s: status %d, want %d", target, w.Code, tt.code)
			continue
		}
		if tt.code != 200 {
			if w.Body.Len() != 0 {
				t.Errorf("%s: a %d with a body", target, w.Code)
			}
			continue
		}
		body := w.Body.String()
		checkMarkup(t, target, body, 1)
		d := xDomainRE.FindStringSubmatch(body)
		if len(d) < 3 || d[1] != ms(tt.from) || d[2] != ms(tt.to) {
			t.Errorf("%s: domain %v, want %s to %s", target, d, tt.from, tt.to)
		}
		partial := regexp.MustCompile(`<hx-partial hx-target="#line-brush-status" hx-swap="innerHTML">([^<]*)</hx-partial>$`).FindStringSubmatch(body)
		if partial == nil {
			t.Errorf("%s: no status partial at the end", target)
			continue
		}
		if tt.status != "" && html.UnescapeString(partial[1]) != tt.status {
			t.Errorf("%s: status %q, want %q", target, html.UnescapeString(partial[1]), tt.status)
		}
		if strings.HasPrefix(partial[1], "Zoomed") != tt.zoomedRange {
			t.Errorf("%s: status %q", target, partial[1])
		}
	}
}

// TestLineAutosize checks both sized cards: the width card takes hp-w and
// keeps its height; the both card takes hp-w and hp-h; bad values give
// the default, and the both card's table sits under its box.
func TestLineAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/line", nil).Body.String()
	for _, want := range []string{
		`<div id="line-autosize-body" class="chart box" hx-plot:autosize hx-get="/line/chart/line-autosize" hx-trigger="load, htmx:plot:resize" hx-swap="innerMorph">`,
		`<div id="line-autosize-both-body" class="chart box box-both" hx-plot:autosize="both" hx-get="/line/chart/line-autosize-both" hx-trigger="load, htmx:plot:resize" hx-swap="innerMorph">`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	both := regexp.MustCompile(`(?s)<div id="line-autosize-both-body".*?</div>\s*<details class="table-view">`).FindString(page)
	if both == "" || strings.Count(both, "<details") != 1 {
		t.Error("the both card's table is not right under its box")
	}
	for _, tt := range []struct {
		target, size, title string
	}{
		{"/line/chart/line-autosize?hp-w=500&hp-h=999", `viewBox="0 0 500 260"`, "drawn 500 px wide"},
		{"/line/chart/line-autosize?hp-w=-3", `viewBox="0 0 640 260"`, "drawn 640 px wide"},
		{"/line/chart/line-autosize-both?hp-w=420&hp-h=280", `viewBox="0 0 420 280"`, "drawn at 420 × 280 px"},
		{"/line/chart/line-autosize-both?hp-w=1e9&hp-h=NaN", `viewBox="0 0 4096 300"`, "drawn at 4096 × 300 px"},
	} {
		body := get(t, h, tt.target, htmxRequest).Body.String()
		if !strings.Contains(body, tt.size) || !strings.Contains(body, tt.title) {
			t.Errorf("%s: not %s with %q", tt.target, tt.size, tt.title)
		}
		checkMarkup(t, tt.target, body, 1)
	}
	// A card without autosize ignores a reported size.
	if body := get(t, h, "/line/chart/line-gaps?hp-w=300", htmxRequest).Body.String(); !strings.Contains(body, `viewBox="0 0 640 320"`) {
		t.Error("line-gaps took hp-w")
	}
}

// TestLineThemes checks the themes card: links to this card in light,
// dark and Trace, with the current one marked.
func TestLineThemes(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct{ query, current string }{{"", ""}, {"?theme=dark", "Dark"}, {"?palette=trace", "Trace"}} {
		page := get(t, h, "/line"+tt.query, nil).Body.String()
		nav := regexp.MustCompile(`(?s)<nav class="card-themes".*?</nav>`).FindString(page)
		for _, want := range []string{
			`href="line?theme=light#ex-line-themes"`, `href="line?theme=dark#ex-line-themes"`, `href="line?palette=trace#ex-line-themes"`,
		} {
			if !strings.Contains(nav, want) {
				t.Errorf("%s: themes card lacks %s", tt.query, want)
			}
		}
		if got := regexp.MustCompile(`aria-current="true">([A-Za-z]+)<`).FindAllStringSubmatch(nav, -1); (tt.current == "") != (len(got) == 0) ||
			(len(got) > 0 && got[0][1] != tt.current) {
			t.Errorf("%s: current %v, want %q", tt.query, got, tt.current)
		}
	}
}
