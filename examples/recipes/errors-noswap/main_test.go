package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

// epoch is a fixed instant, so every test sees the same data.
var epoch = time.Date(2026, 3, 3, 14, 20, 0, 0, time.UTC)

func testServer(now *time.Time) *server {
	s := newServer(func() time.Time { return *now }, time.UTC)
	s.delay = 10 * time.Millisecond
	return s
}

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	r.Header.Set("HX-Request", "true") // as htmx sends a poll
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// captureLog sends the standard logger to a buffer for the rest of the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var b bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&b)
	t.Cleanup(func() { log.SetOutput(prev) })
	return &b
}

func TestPage(t *testing.T) {
	now := epoch
	w := get(t, testServer(&now).routes(), "/")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	if got := w.Header().Get("Content-Security-Policy"); got != contentSecurityPolicy {
		t.Errorf("CSP = %q", got)
	}
	body := w.Body.String()
	checkMarkup(t, body, 1)
	for _, want := range []string{
		`<meta name="htmx-config" content='{"noSwap":[204,304,"4xx","5xx"]}'>`,
		// htmx 4.0.2, pinned with SRI exactly as in examples/dashboard, not deferred.
		`<script src="https://cdn.jsdelivr.net/npm/htmx.org@4.0.2/dist/htmx.min.js" integrity="sha384-6NzMyCdh08UZ4b4M17SJJKQLdDijx4z2IqqKLKD0Q/PzCFQLpFuk3konY0WgqbTy" crossorigin="anonymous"></script>`,
		`<script defer src="/static/hx-plot.js"></script>`,
		`<script defer src="/static/status.js"></script>`,
		`hx-get="/charts/requests" hx-trigger="every 2s"`,
		`hx-include="#fail" hx-config='{"timeout":3000}' hx-swap="innerMorph"`,
		`id="requests-poll"`,
		`id="requests"`,
		`<form id="fail" class="modes" autocomplete="off">`,
		`<p id="status" class="status" role="status" data-state="ok">`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	for _, unwanted := range []string{"hx-sse", "hx-ptag", "hx-on"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("page has %s, which it does not use", unwanted)
		}
	}
	// One radio per mode, the healthy one checked, and nothing else checked.
	radios := regexp.MustCompile(`<input type="radio" name="fail" value="([^"]*)"( checked)?>`).FindAllStringSubmatch(body, -1)
	if len(radios) != len(modes) {
		t.Fatalf("%d radios, want %d", len(radios), len(modes))
	}
	for i, m := range radios {
		if m[1] != modes[i].Value || (m[2] != "") != (i == 0) {
			t.Errorf("radio %d: value %q checked %v", i, m[1], m[2] != "")
		}
	}
	// Every script is a file: the policy allows no inline script.
	if m := regexp.MustCompile(`<script(?:\s[^>]*)?>`).FindAllString(body, -1); len(m) != 3 {
		t.Errorf("%d script tags, want 3", len(m))
	} else {
		for _, tag := range m {
			if !strings.Contains(tag, ` src="`) {
				t.Errorf("inline script %s", tag)
			}
		}
	}
}

// TestPageIgnoresFail checks that the page itself always loads healthy:
// it is where the reader switches a failure off again.
func TestPageIgnoresFail(t *testing.T) {
	now := epoch
	h := testServer(&now).routes()
	want := get(t, h, "/").Body.String()
	for _, fail := range []string{"500", "503", "slow", "nonsense"} {
		w := get(t, h, "/?fail="+fail)
		if w.Code != http.StatusOK || w.Body.String() != want {
			t.Errorf("/?fail=%s: status %d, or a different page", fail, w.Code)
		}
	}
}

// TestFailureModes is the recipe's server side: each mode's status,
// headers and body, and what it logs.
func TestFailureModes(t *testing.T) {
	now := epoch
	h := testServer(&now).routes()
	for _, tt := range []struct {
		fail       string
		code       int
		retryAfter string
		chart      bool   // the body is a whole chart
		body       string // else the plain-text body has this
		logged     string // "" for a mode that logs nothing
	}{
		{"", http.StatusOK, "", true, "", ""},
		{"503", http.StatusServiceUnavailable, "5", false, "down for maintenance", "503, fail=503"},
		{"429", http.StatusTooManyRequests, "5", false, "too many requests", "429, fail=429"},
		{"500", http.StatusInternalServerError, "", false, "the chart could not be drawn", "500: hyperplot: "},
		{"slow", http.StatusOK, "", true, "", ""},
		{"204", http.StatusNoContent, "", false, "", ""},
		{"<b>", http.StatusBadRequest, "", false, "unknown fail mode", `400, unknown fail="<b>"`},
	} {
		t.Run(tt.fail, func(t *testing.T) {
			logs := captureLog(t)
			w := get(t, h, "/charts/requests?fail="+strings.ReplaceAll(tt.fail, "<", "%3C"))
			if w.Code != tt.code {
				t.Fatalf("status %d, want %d", w.Code, tt.code)
			}
			if got := w.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control %q, want no-store", got)
			}
			if got := w.Header().Get("Retry-After"); got != tt.retryAfter {
				t.Errorf("Retry-After %q, want %q", got, tt.retryAfter)
			}
			body := w.Body.String()
			ct := w.Header().Get("Content-Type")
			switch {
			case tt.chart:
				if ct != "text/html; charset=utf-8" {
					t.Errorf("Content-Type %q", ct)
				}
				checkMarkup(t, body, 1)
			case tt.code == http.StatusNoContent:
				if body != "" {
					t.Errorf("204 with a %d-byte body", len(body))
				}
			default:
				// A failure is short plain text: never markup that could
				// be swapped, and never half a chart.
				if ct != "text/plain; charset=utf-8" {
					t.Errorf("Content-Type %q", ct)
				}
				if !strings.Contains(body, tt.body) || strings.Contains(body, "<") || len(body) > 120 {
					t.Errorf("body %q, want short plain text with %q", body, tt.body)
				}
			}
			if tt.logged == "" {
				if logs.Len() != 0 {
					t.Errorf("logged %q", logs)
				}
			} else if !strings.Contains(logs.String(), tt.logged) {
				t.Errorf("log %q lacks %q", logs, tt.logged)
			}
		})
	}
}

// TestRenderErrorStaysInLog checks that a render failure tells the client
// only that it failed: the error itself names the data, and goes to the log.
func TestRenderErrorStaysInLog(t *testing.T) {
	now := epoch
	s := testServer(&now)
	_, err := s.chart(true).Render()
	if err == nil || !strings.HasPrefix(err.Error(), "hyperplot: ") {
		t.Fatalf("the broken chart renders: %v", err)
	}
	logs := captureLog(t)
	w := get(t, s.routes(), "/charts/requests?fail=500")
	if strings.Contains(w.Body.String(), err.Error()) {
		t.Errorf("the body %q carries the render error", w.Body)
	}
	if !strings.Contains(logs.String(), err.Error()) {
		t.Errorf("the log %q lacks the render error %q", logs, err)
	}
}

// writes records whether a handler wrote anything at all.
type writes struct {
	header http.Header
	n      int // WriteHeader and Write calls
}

func (w *writes) Header() http.Header         { return w.header }
func (w *writes) WriteHeader(int)             { w.n++ }
func (w *writes) Write(b []byte) (int, error) { w.n++; return len(b), nil }

// TestSlowClientGone checks the slow mode against a client that gives up
// (htmx's timeout aborts the fetch): the handler returns at once, logs
// why, and writes nothing.
func TestSlowClientGone(t *testing.T) {
	now := epoch
	s := testServer(&now)
	s.delay = time.Hour
	logs := captureLog(t)
	ctx, cancel := context.WithCancel(t.Context())
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/charts/requests?fail=slow", nil)
	w := &writes{header: http.Header{}}
	done := make(chan struct{})
	go func() {
		s.routes().ServeHTTP(w, r)
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the handler did not return when the client went away")
	}
	if w.n != 0 {
		t.Errorf("%d writes to a client that has gone", w.n)
	}
	if !strings.Contains(logs.String(), "the client gave up") {
		t.Errorf("log %q", logs)
	}
}

// TestSlowWaits checks that the slow mode waits for its delay before
// answering, on the wall clock.
func TestSlowWaits(t *testing.T) {
	now := epoch
	s := testServer(&now)
	s.delay = 50 * time.Millisecond
	start := time.Now()
	w := get(t, s.routes(), "/charts/requests?fail=slow")
	if d := time.Since(start); d < s.delay {
		t.Errorf("answered after %v, want at least %v", d, s.delay)
	}
	if w.Code != http.StatusOK {
		t.Errorf("status %d", w.Code)
	}
}

// TestDeterministic checks that the same instant gives the same bytes,
// and that the next bucket gives a new frame (spec/spec.md §4.4).
func TestDeterministic(t *testing.T) {
	now := epoch
	h := testServer(&now).routes()
	a := get(t, h, "/charts/requests").Body.String()
	if b := get(t, h, "/charts/requests").Body.String(); a != b {
		t.Error("two renders of the same instant differ")
	}
	now = epoch.Add(step)
	if c := get(t, h, "/charts/requests").Body.String(); c == a {
		t.Error("the next bucket renders the same chart")
	}
}

func TestAssets(t *testing.T) {
	now := epoch
	h := testServer(&now).routes()
	for path, ct := range map[string]string{
		"/static/hx-plot.js":  "text/javascript; charset=utf-8",
		"/static/status.js":   "text/javascript; charset=utf-8",
		"/static/hx-plot.css": "text/css; charset=utf-8",
		"/static/app.css":     "text/css; charset=utf-8",
	} {
		if w := get(t, h, path); w.Code != http.StatusOK || w.Header().Get("Content-Type") != ct {
			t.Errorf("%s: %d %q", path, w.Code, w.Header().Get("Content-Type"))
		}
	}
}

// TestStatusScript checks that status.js inserts text only with
// textContent and needs nothing the page's policy forbids.
func TestStatusScript(t *testing.T) {
	// The code without its line comments, which may name what it avoids.
	var code strings.Builder
	for line := range strings.Lines(statusJS) {
		if !strings.HasPrefix(strings.TrimSpace(line), "//") {
			code.WriteString(line)
		}
	}
	src := code.String()
	for _, bad := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "eval(", "new Function", "document.write", ".style"} {
		if strings.Contains(src, bad) {
			t.Errorf("status.js uses %s", bad)
		}
	}
	for _, want := range []string{"htmx:after:request", "htmx:error", "htmx:before:request", "textContent", "Retry-After", "'requests-poll'"} {
		if !strings.Contains(src, want) {
			t.Errorf("status.js lacks %s", want)
		}
	}
}

func TestRunStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := run(ctx, "127.0.0.1:0", http.NotFoundHandler()); err != nil {
		t.Fatal(err)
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

// TestUTCFlag checks that -utc draws the same page whatever zone -now is
// written in.
func TestUTCFlag(t *testing.T) {
	page := func(start string) string {
		now, loc, err := clock(func() time.Time { return epoch }, start, 1, true)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		newServer(now, loc).routes().ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		return w.Body.String()
	}
	want := page(epoch.Format(time.RFC3339))
	for _, zone := range []*time.Location{time.FixedZone("", 9*3600), time.FixedZone("", -5*3600)} {
		if start := epoch.In(zone).Format(time.RFC3339); page(start) != want {
			t.Errorf("-now %s -utc: the page differs from the one at %v", start, epoch)
		}
	}
}
