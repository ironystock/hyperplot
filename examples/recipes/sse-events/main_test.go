package main

import (
	"bufio"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"net"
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

// epoch is a fixed instant, so every test sees the same data.
var epoch = time.Date(2026, 3, 3, 14, 20, 0, 0, time.UTC)

// fixedServer always shows at; steppingServer moves step on per clock
// read, so every stream tick is a new frame (the stream reads the clock
// once per tick).
func fixedServer(at time.Time) *server {
	return newServer(func() time.Time { return at }, time.UTC, 5*time.Millisecond)
}

func steppingServer(from time.Time, step time.Duration) *server {
	var n atomic.Int64
	return newServer(func() time.Time {
		return from.Add(time.Duration(n.Add(1)-1) * step)
	}, time.UTC, 5*time.Millisecond)
}

// firstCrossing returns the first crossing after from.
func firstCrossing(t *testing.T, from int64) crossing {
	t.Helper()
	for sec := from + 1; sec < from+3600; sec++ {
		if c, ok := crossingAt(sec); ok {
			return c
		}
	}
	t.Fatalf("no crossing within an hour of %d", from)
	return crossing{}
}

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	r.Header.Set("HX-Request", "true")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestPage(t *testing.T) {
	w := get(t, fixedServer(epoch).routes(), "/")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	if got := w.Header().Get("Content-Security-Policy"); got != contentSecurityPolicy {
		t.Errorf("CSP = %q", got)
	}
	body := w.Body.String()
	checkMarkup(t, body, 1)
	for _, want := range []string{
		// htmx 4.0.2 and hx-sse, pinned with SRI exactly as in examples/dashboard, not deferred.
		`<script src="https://cdn.jsdelivr.net/npm/htmx.org@4.0.2/dist/htmx.min.js" integrity="sha384-6NzMyCdh08UZ4b4M17SJJKQLdDijx4z2IqqKLKD0Q/PzCFQLpFuk3konY0WgqbTy" crossorigin="anonymous"></script>`,
		`<script src="https://cdn.jsdelivr.net/npm/htmx.org@4.0.2/dist/ext/hx-sse.min.js" integrity="sha384-5zdqOOgEI+w1bvDhFjUeS1VYpPKkc1DFc4+WnvUe849JkM4u0s7JSeGpLon7/sRU" crossorigin="anonymous"></script>`,
		`<script defer src="/static/hx-plot.js"></script>`,
		`hx-plot:autosize hx-get="/cards/queue"`,
		`hx-trigger="load, htmx:plot:resize" hx-swap="innerHTML"`,
		`id="queue"`,
		// The panel reacts to the named event from anywhere below body,
		// and re-reads the list whenever a stream opens: a new stream
		// has no Last-Event-ID, so it cannot replay what the panel missed.
		`<div id="alerts" class="alerts" hx-get="/alerts"`,
		`hx-trigger="` + alertEvent + ` from:body, htmx:sse:after:connection from:body"`,
		`hx-swap="innerMorph" aria-live="polite">`,
		`<p class="summary">`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	// The page opens no stream itself: "load" fetches the stream element
	// at the real width, so exactly one stream opens.
	if strings.Contains(body, "hx-sse:connect") {
		t.Error("page has an hx-sse:connect element")
	}
	// No hx-on (compiled with new Function, which the CSP blocks), no
	// inline script, and no trigger filter (also evaluated as code).
	for _, bad := range []string{"hx-on", "<script>", "from:body["} {
		if strings.Contains(body, bad) {
			t.Errorf("page has %q", bad)
		}
	}
	if strings.Contains(body, "hx-ptag") {
		t.Error("page loads hx-ptag, which it does not use")
	}
}

// TestCard checks the stream element: its URL carries the container's
// width, clamped like any hp-w (spec/spec.md §4.6).
func TestCard(t *testing.T) {
	h := fixedServer(epoch).routes()
	for _, tt := range []struct{ query, width string }{
		{"?hp-w=480", "480"},
		{"", "640"},
		{"?hp-w=abc", "640"},
		{"?hp-w=99999", "4096"},
	} {
		w := get(t, h, "/cards/queue"+tt.query)
		if w.Code != http.StatusOK {
			t.Errorf("%s: status %d", tt.query, w.Code)
			continue
		}
		body := w.Body.String()
		checkMarkup(t, body, 1)
		want := `<div class="stream" hx-sse:connect="/stream/queue?hp-w=` + tt.width + `" hx-swap="innerMorph">`
		if !strings.HasPrefix(body, want) {
			t.Errorf("%s: card starts %.120q, want %q", tt.query, body, want)
		}
		if !strings.Contains(body, `width="`+tt.width+`"`) {
			t.Errorf("%s: chart is not %s wide", tt.query, tt.width)
		}
	}
}

// TestNoFlapping checks the data over a day: crossings alternate up and
// down, and the depth stays on one side of the limit for at least ten
// seconds after each, so one crossing is one alert, not a burst.
func TestNoFlapping(t *testing.T) {
	start := epoch.Unix()
	var prev crossing
	n := 0
	for sec := start; sec < start+86400; sec++ {
		c, ok := crossingAt(sec)
		if !ok {
			continue
		}
		if n > 0 {
			if c.up == prev.up {
				t.Fatalf("crossings at %d and %d go the same way", prev.sec, c.sec)
			}
			if c.sec-prev.sec < 10 {
				t.Fatalf("crossings at %d and %d are %d s apart: the depth flaps", prev.sec, c.sec, c.sec-prev.sec)
			}
		}
		prev, n = c, n+1
	}
	// A wave of 2π·12 s crosses twice per period: about 2300 a day.
	if n < 2000 || n > 2700 {
		t.Errorf("%d crossings in a day, want about 2300", n)
	}
}

// TestCrossings pins the helpers to a brute-force scan and to the text an
// alert carries.
func TestCrossings(t *testing.T) {
	c := firstCrossing(t, epoch.Unix())
	if (depth(c.sec) > limit) != c.up || (depth(c.sec-1) > limit) == c.up {
		t.Errorf("crossing at %d: depth %v then %v, up %v", c.sec, depth(c.sec-1), depth(c.sec), c.up)
	}
	if got, ok := latestCrossing(c.sec-1, c.sec+1); !ok || got != c {
		t.Errorf("latestCrossing around %d = %v, %v", c.sec, got, ok)
	}
	if _, ok := latestCrossing(c.sec, c.sec); ok {
		t.Error("latestCrossing of an empty range found one")
	}
	if _, ok := latestCrossing(epoch.Unix(), c.sec-1); ok {
		t.Errorf("latestCrossing found one before the first, %d", c.sec)
	}
	clock := time.Unix(c.sec, 0).UTC().Format("15:04:05")
	want := regexp.MustCompile(`^(above|back below) 700 at ` + clock + ` \(\d+ jobs\)$`)
	if d := c.describe(time.UTC); !want.MatchString(d) {
		t.Errorf("describe = %q, want %s", d, want)
	}
	// The newest first, all within the history, never more than maxAlerts.
	now := time.Unix(c.sec, 0).Add(30 * time.Minute)
	cs := recentCrossings(now, maxAlerts)
	if len(cs) != maxAlerts {
		t.Fatalf("%d recent crossings, want %d", len(cs), maxAlerts)
	}
	for i, c := range cs {
		if c.sec > now.Unix() || c.sec <= now.Add(-history).Unix() || (i > 0 && c.sec >= cs[i-1].sec) {
			t.Errorf("crossing %d at %d is out of order or out of the history", i, c.sec)
		}
	}
	if latest, _ := latestCrossing(now.Add(-history).Unix(), now.Unix()); latest != cs[0] {
		t.Errorf("newest recent crossing %v, latestCrossing %v", cs[0], latest)
	}
}

// TestAlerts checks the panel's answer: the summary and a row per recent
// crossing, newest first, with stable ids for the morph and times in the
// page's zone.
func TestAlerts(t *testing.T) {
	c := firstCrossing(t, epoch.Unix())
	at := time.Unix(c.sec, 0).Add(2 * time.Second)
	w := get(t, fixedServer(at).routes(), "/alerts")
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("status %d, Cache-Control %q", w.Code, w.Header().Get("Cache-Control"))
	}
	body := w.Body.String()
	checkMarkup(t, body, 0)
	if strings.Contains(body, "<html") {
		t.Error("the panel's answer is a whole page")
	}
	clock := time.Unix(c.sec, 0).UTC().Format("15:04:05")
	side := "Below"
	if c.up {
		side = "Above"
	}
	if want := `<p class="summary">` + side + ` the limit since ` + clock + `.</p>`; !strings.HasPrefix(body, want) {
		t.Errorf("panel starts %.80q, want %q", body, want)
	}
	first := `<li id="crossing-` + strconv.FormatInt(c.sec, 10) + `" class="`
	if i := strings.Index(body, "<li "); i < 0 || !strings.HasPrefix(body[i:], first) {
		t.Errorf("first row is not the crossing at %d:\n%s", c.sec, body)
	}
	if !strings.Contains(body, `<time datetime="`+time.Unix(c.sec, 0).UTC().Format(time.RFC3339)+`">`+clock+`</time>`) {
		t.Errorf("no <time> for %s:\n%s", clock, body)
	}
	if n := strings.Count(body, "<li "); n != maxAlerts {
		t.Errorf("%d rows, want %d", n, maxAlerts)
	}
}

type message struct {
	event, data, retry string
	id                 string
	hasID              bool
}

// openStream connects to the stream as hx-sse does and returns the
// response; cancel ends the request.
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

// readMessages parses n messages that carry data from an event stream,
// with their event names and ids, as hx-sse does.
func readMessages(t *testing.T, r io.Reader, n int) []message {
	t.Helper()
	var msgs []message
	var cur message
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for len(msgs) < n && sc.Scan() {
		line := sc.Text()
		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch {
		case line == "":
			if cur.data != "" {
				msgs = append(msgs, cur)
			}
			cur = message{}
		case field == "event":
			cur.event = value
		case field == "retry":
			cur.retry = value
		case field == "id":
			cur.id, cur.hasID = value, true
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

// isFrame reports whether m is one chart at width, sent as a default
// message.
func isFrame(m message, width string) bool {
	return m.event == "" && strings.HasPrefix(m.data, "<svg ") && strings.Contains(m.data, ` id="queue"`) &&
		strings.Count(m.data, "<svg ") == 1 && strings.HasSuffix(m.data, "</svg>") &&
		strings.Contains(m.data, `width="`+width+`"`)
}

// TestStream reads a stream whose clock moves 7 s per tick, through
// several crossings. Every frame is a default message with the second as
// its id; an alert is a named event with no id and the latest crossing
// since the previous frame as its data, sent just before the frame that
// first shows it; the first frame of a new connection has no alert.
func TestStream(t *testing.T) {
	const step = 7 * time.Second
	srv := httptest.NewServer(steppingServer(epoch, step).routes())
	defer srv.Close()
	res, cancel := openStream(t, srv, "/stream/queue?hp-w=500", nil)
	defer cancel()
	defer res.Body.Close()
	if cc := res.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control %q", cc)
	}
	msgs := readMessages(t, res.Body, 40)
	// hx-sse 4.0.2 applies retry only on a message that carries data.
	if msgs[0].retry != "2000" {
		t.Errorf("first message retry %q, want 2000", msgs[0].retry)
	}
	if msgs[0].event != "" {
		t.Errorf("the first message is a %q event; a new connection starts with a frame", msgs[0].event)
	}
	frames, alerts := 0, 0
	prev := epoch.Unix() - int64(step/time.Second)
	var pending *message
	for i, m := range msgs {
		switch m.event {
		case "":
			sec := epoch.Unix() + int64(frames)*int64(step/time.Second)
			if !m.hasID || m.id != strconv.FormatInt(sec, 10) {
				t.Fatalf("frame %d: id %q, want %d", frames, m.id, sec)
			}
			if !isFrame(m, "500") {
				t.Errorf("message %d is not one 500-wide chart: %.80q", i, m.data)
			}
			checkMarkup(t, m.data, 1)
			c, crossed := latestCrossing(prev, sec)
			if frames == 0 {
				crossed = false // nothing came before the first frame
			}
			switch {
			case crossed && pending == nil:
				t.Errorf("frame %d: no alert for the crossing at %d", frames, c.sec)
			case !crossed && pending != nil:
				t.Errorf("frame %d: alert %q, but no crossing in (%d, %d]", frames, pending.data, prev, sec)
			case crossed && pending.data != c.describe(time.UTC):
				t.Errorf("frame %d: alert %q, want %q", frames, pending.data, c.describe(time.UTC))
			}
			pending, prev = nil, sec
			frames++
		case alertEvent:
			if m.hasID {
				t.Errorf("alert %q carries id %q; only frames have ids", m.data, m.id)
			}
			if pending != nil {
				t.Errorf("two alerts before one frame: %q, %q", pending.data, m.data)
			}
			pending = &msgs[i]
			alerts++
		default:
			t.Errorf("message %d is a %q event", i, m.event)
		}
	}
	// Frames clearly outnumber alerts: an alert means something happened.
	if alerts == 0 || alerts >= frames {
		t.Errorf("%d alerts in %d frames", alerts, frames)
	}
}

// TestStreamResume checks a reconnect with Last-Event-ID: a crossing the
// client missed while it was away comes as an alert before the first
// frame, which shows the next second; with no crossing, the first message
// is the frame; and the second the client already shows is not sent again.
func TestStreamResume(t *testing.T) {
	// The second crossing after epoch, so the ten seconds or more before
	// it (TestNoFlapping) hold no other.
	c := firstCrossing(t, firstCrossing(t, epoch.Unix()).sec)
	for _, tt := range []struct {
		name   string
		known  int64 // the client's Last-Event-ID
		now    int64 // the server's first clock read
		alert  bool
		header string // a Last-Event-ID that is not a second, if set
	}{
		{"missed a crossing", c.sec - 1, c.sec + 2, true, ""},
		{"missed it by a long way", c.sec - 5, c.sec, true, ""},
		{"saw the crossing", c.sec, c.sec + 1, false, ""},
		{"same second", c.sec - 5, c.sec - 5, false, ""},
		{"not a second", 0, c.sec + 2, false, "abc"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := steppingServer(time.Unix(tt.now, 0), time.Second)
			srv := httptest.NewServer(s.routes())
			defer srv.Close()
			id := strconv.FormatInt(tt.known, 10)
			if tt.header != "" {
				id = tt.header
			}
			res, cancel := openStream(t, srv, "/stream/queue", http.Header{hx.HeaderLastEventID: {id}})
			defer cancel()
			defer res.Body.Close()
			msgs := readMessages(t, res.Body, 2)
			first := msgs[0]
			if tt.alert {
				if first.event != alertEvent || first.data != c.describe(time.UTC) {
					t.Fatalf("first message %q %q, want the alert %q", first.event, first.data, c.describe(time.UTC))
				}
				// The pending retry: rides on the first message with data.
				if first.retry != "2000" {
					t.Errorf("alert retry %q, want 2000", first.retry)
				}
				first = msgs[1]
			} else if first.event != "" {
				t.Fatalf("first message is a %q event %q, want a frame", first.event, first.data)
			}
			want := tt.now
			if tt.now == tt.known && tt.header == "" {
				want = tt.now + 1 // the known second is skipped
			}
			if !isFrame(first, "640") || first.id != strconv.FormatInt(want, 10) {
				t.Errorf("first frame id %q (frame: %v), want %d", first.id, isFrame(first, "640"), want)
			}
		})
	}
}

// TestStreamStopsOnDisconnect proves that the handler returns once the
// client goes away: httptest.Server.Close waits for every running handler,
// so it returns only if the stream loop has ended (no goroutine left behind).
func TestStreamStopsOnDisconnect(t *testing.T) {
	srv := httptest.NewServer(steppingServer(epoch, time.Second).routes())
	defer srv.Close()
	res, cancel := openStream(t, srv, "/stream/queue", nil)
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

// noFlush hides the ResponseWriter's Flush, so a stream cannot start.
type noFlush struct{ http.ResponseWriter }

// TestStreamCannotStart checks the failure answer: 503, which makes a
// reconnecting hx-sse back off, with HX-Reswap: none, so htmx swaps no
// error body over the chart (spec/spec.md §4.5).
func TestStreamCannotStart(t *testing.T) {
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/stream/queue", nil)
	w := httptest.NewRecorder()
	fixedServer(epoch).routes().ServeHTTP(noFlush{w}, r)
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("HX-Reswap") != "none" {
		t.Errorf("status %d, HX-Reswap %q; want 503 and none", w.Code, w.Header().Get("HX-Reswap"))
	}
}

func TestAssets(t *testing.T) {
	h := fixedServer(epoch).routes()
	for path, ct := range map[string]string{
		"/static/hx-plot.js":  "text/javascript; charset=utf-8",
		"/static/hx-plot.css": "text/css; charset=utf-8",
		"/static/app.css":     "text/css; charset=utf-8",
	} {
		if w := get(t, h, path); w.Code != http.StatusOK || w.Header().Get("Content-Type") != ct {
			t.Errorf("%s: %d %q", path, w.Code, w.Header().Get("Content-Type"))
		}
	}
}

// TestRunEndsStreams checks that Ctrl-C (ctx canceled) shuts the server
// down even while a stream is open.
func TestRunEndsStreams(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0") // find a free port
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	ctx, cancel := context.WithCancel(t.Context())
	errc := make(chan error, 1)
	go func() { errc <- run(ctx, addr, steppingServer(epoch, time.Second).routes()) }()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/stream/queue", nil)
	if err != nil {
		t.Fatal(err)
	}
	var res *http.Response
	for i := 0; ; i++ {
		res, err = http.DefaultClient.Do(req)
		if err == nil {
			break
		}
		if i == 100 {
			cancel()
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	defer res.Body.Close()
	readMessages(t, res.Body, 1)
	cancel()
	select {
	case err := <-errc:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run did not return with a stream open")
	}
}

// forbidden matches a style attribute or an inline event handler in a tag.
var forbidden = regexp.MustCompile(`(?i)<[^>]*\s(style|on[a-z]+)\s*=`)

// checkMarkup asserts that body has at least minSVGs well-formed <svg>
// elements and no style or on* attributes.
func checkMarkup(t *testing.T, body string, minSVGs int) {
	t.Helper()
	n := 0
	for rest := body; ; n++ {
		i := strings.Index(rest, "<svg")
		if i < 0 {
			break
		}
		j := strings.Index(rest[i:], "</svg>")
		if j < 0 {
			t.Fatal("unterminated <svg>")
		}
		if err := wellFormed(rest[i : i+j+len("</svg>")]); err != nil {
			t.Errorf("svg #%d: %v", n+1, err)
		}
		rest = rest[i+j:]
	}
	if n < minSVGs {
		t.Errorf("%d <svg> elements, want at least %d", n, minSVGs)
	}
	if m := forbidden.FindString(body); m != "" {
		t.Errorf("forbidden attribute in %q", m)
	}
}

func wellFormed(s string) error {
	d := xml.NewDecoder(strings.NewReader(s))
	for {
		_, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// TestClock checks the -now, -speed and -utc flags: -now anchors the clock,
// which keeps running at -speed, and bad values name their flag.
func TestClock(t *testing.T) {
	wall := epoch
	tick := func() time.Time { return wall }
	for _, tt := range []struct {
		start string
		speed float64
		utc   bool
		want  time.Time      // the clock 2 s of wall time later
		loc   *time.Location // nil: an error that names the flag in bad
		bad   string
	}{
		{"", 1, false, epoch.Add(2 * time.Second), time.Local, ""},
		{"", 5, true, epoch.Add(10 * time.Second), time.UTC, ""},
		{"2026-03-03T09:00:00Z", 1, true, time.Date(2026, 3, 3, 9, 0, 2, 0, time.UTC), time.UTC, ""},
		{"2026-03-03T09:00:00.5+01:00", 30, false, time.Date(2026, 3, 3, 8, 1, 0, 5e8, time.UTC), time.Local, ""},
		{"2026-03-03T09:00:00", 1, false, time.Time{}, nil, "-now"}, // no zone
		{"yesterday", 1, false, time.Time{}, nil, "-now"},
		{"", 0, false, time.Time{}, nil, "-speed"},
		{"", -1, false, time.Time{}, nil, "-speed"},
		{"", 1001, false, time.Time{}, nil, "-speed"},
		{"", math.NaN(), false, time.Time{}, nil, "-speed"},
	} {
		wall = epoch
		now, loc, err := clock(tick, tt.start, tt.speed, tt.utc)
		if tt.loc == nil {
			if err == nil || !strings.HasPrefix(err.Error(), tt.bad+" ") {
				t.Errorf("clock(%q, %v): error %v, want one naming %s", tt.start, tt.speed, err, tt.bad)
			}
			continue
		}
		if err != nil {
			t.Errorf("clock(%q, %v): %v", tt.start, tt.speed, err)
			continue
		}
		wall = epoch.Add(2 * time.Second)
		if got := now(); !got.Equal(tt.want) || loc != tt.loc {
			t.Errorf("clock(%q, %v, %v) = %v in %v, want %v in %v", tt.start, tt.speed, tt.utc, got, loc, tt.want, tt.loc)
		}
	}
}

// TestUTCFlag checks that -utc draws the same page, alerts list included,
// whatever zone -now is written in.
func TestUTCFlag(t *testing.T) {
	page := func(start string) string {
		now, loc, err := clock(func() time.Time { return epoch }, start, 1, true)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		newServer(now, loc, time.Second).routes().ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		return w.Body.String()
	}
	want := page(epoch.Format(time.RFC3339))
	if !strings.Contains(want, "<li ") {
		t.Fatal("the page has no alerts to compare")
	}
	for _, zone := range []*time.Location{time.FixedZone("", 9*3600), time.FixedZone("", -5*3600)} {
		if start := epoch.In(zone).Format(time.RFC3339); page(start) != want {
			t.Errorf("-now %s -utc: the page differs from the one at %v", start, epoch)
		}
	}
}
