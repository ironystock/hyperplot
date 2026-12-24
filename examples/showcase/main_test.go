package main

import (
	"encoding/xml"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/hx"
)

// epoch is 2 minutes 52 seconds into the flight that is on at eight in the
// evening: the booster has just gone quiet.
var epoch = time.Date(2026, 12, 24, 20, 3, 52, 0, time.UTC)

// newTestServer returns a server with a fixed clock in UTC and a fast SSE
// tick.
func newTestServer(t *testing.T) *server {
	t.Helper()
	s, err := newServer(log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return epoch }
	s.loc = time.UTC
	s.tick = 10 * time.Millisecond
	return s
}

// reply is a recorded response.
type reply struct {
	Status int
	Header http.Header
	Body   string
}

// get performs one GET request against h.
func get(t *testing.T, h http.Handler, target string, header http.Header) reply {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	for k, vs := range header {
		for _, v := range vs {
			r.Header.Add(k, v)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return reply{Status: w.Code, Header: w.Header(), Body: w.Body.String()}
}

// htmxHeader marks a request as coming from htmx, targeting an element.
func htmxHeader() http.Header {
	h := http.Header{}
	h.Set(hx.HeaderRequest, "true")
	h.Set(hx.HeaderRequestType, "partial")
	return h
}

// checkSVGs asserts that body holds at least minCount <svg> elements and
// that each one is well-formed XML.
func checkSVGs(t *testing.T, name, body string, minCount int) {
	t.Helper()
	n := 0
	for rest := body; ; {
		i := strings.Index(rest, "<svg")
		if i < 0 {
			break
		}
		j := strings.Index(rest[i:], "</svg>")
		if j < 0 {
			t.Fatalf("%s: unterminated <svg>", name)
		}
		if err := wellFormed(rest[i : i+j+len("</svg>")]); err != nil {
			t.Errorf("%s: svg #%d is not well-formed XML: %v", name, n+1, err)
		}
		rest = rest[i+j:]
		n++
	}
	if n < minCount {
		t.Errorf("%s: found %d <svg> elements, want at least %d", name, n, minCount)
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

// Inline styles and event handlers would break the page's CSP and leak
// script into markup. The patterns match attributes, not text.
var (
	styleAttr   = regexp.MustCompile(`<[^>]*\sstyle\s*=`)
	handlerAttr = regexp.MustCompile(`<[^>]*\son[a-z]+\s*=`)
	inlineCode  = regexp.MustCompile(`<script(\s[^>]*)?>\s*[^<\s]|<script>|<style[\s>]`)
)

// checkSafe asserts that body has no style attribute, no on* attribute and
// no inline <script> or <style>.
func checkSafe(t *testing.T, name, body string) {
	t.Helper()
	if m := styleAttr.FindString(body); m != "" {
		t.Errorf("%s: style attribute in %.80q", name, m)
	}
	if m := handlerAttr.FindString(body); m != "" {
		t.Errorf("%s: event handler attribute in %.80q", name, m)
	}
	if m := inlineCode.FindString(body); m != "" {
		t.Errorf("%s: inline script or style: %.80q", name, m)
	}
}

// from adds the address the browser shows to an htmx request's headers.
func from(h http.Header, address string) http.Header {
	h.Set("HX-Current-URL", "http://localhost:8080"+address)
	return h
}

func TestRoutes(t *testing.T) {
	h := newTestServer(t).routes()
	tests := []struct {
		name        string
		target      string
		header      http.Header
		contentType string
		svgs        int    // number of <svg> elements, each well-formed
		contains    string // a marker the body must contain
	}{
		{"index", "/", nil, "text/html", 2, `<a href="/launch">Launch night</a>`},
		{"launch", "/launch", nil, "text/html", 7, `<p class="count">T&#43;02:52</p>`},
		{"launch zoomed", "/launch?from=60&to=120", nil, "text/html", 7, `Back to live`},
		{"launch zoomed, as the form writes it", "/launch?from=T%2B01%3A00&to=2:00", nil, "text/html", 7, `value="T&#43;02:00"`},
		{"launch event", "/launch?event=maxq", nil, "text/html", 7, `<h2 id="story-name" tabindex="-1">Max Q</h2>`},
		{"flight", "/launch/flight", htmxHeader(), "text/html", 7, `hx-sse:connect="/launch/stream?hp-w=1200" hx-swap="innerMorph"`},
		{"light", "/light", nil, "text/html", 4, `<h2>Reykjavik, 2026</h2>`},
		{"light fragment", "/light?place=quito", htmxHeader(), "text/html", 4, `<h2>Quito, 2026</h2>`},
		{"light by night", "/light?edition=night", nil, "text/html", 4, `<html lang="en" data-theme="dark">`},
		{"index-plot.css", "/static/index-plot.css", nil, "text/css", 0, ".light{"},
		{"launch-plot.css", "/static/launch-plot.css", nil, "text/css", 0, ".hp-s1{"},
		{"light-plot.css", "/static/light-plot.css", nil, "text/css", 0, `.m371 [data-hp-i="371"]`},
		{"hx-plot.js", "/static/hx-plot.js", nil, "text/javascript", 0, "registerExtension"},
		{"hx-plot-brush.js", "/static/hx-plot-brush.js", nil, "text/javascript", 0, "brush"},
		{"hx-plot-marks.js", "/static/hx-plot-marks.js", nil, "text/javascript", 0, "hp-dot"},
		{"showcase.js", "/static/showcase.js", nil, "text/javascript", 0, "htmx:after:swap"},
		{"index.css", "/static/index.css", nil, "text/css", 0, "h2 a::after"},
		{"launch.css", "/static/launch.css", nil, "text/css", 0, ".count"},
		{"launch-charts.css", "/static/launch-charts.css", nil, "text/css", 0, ".hp .plan"},
		{"light.css", "/static/light.css", nil, "text/css", 0, "#choices"},
		{"light-charts.css", "/static/light-charts.css", nil, "text/css", 0, "#year .chosen"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := get(t, h, tt.target, tt.header)
			if res.Status != http.StatusOK {
				t.Fatalf("status %d, want 200\n%s", res.Status, res.Body)
			}
			if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, tt.contentType) {
				t.Errorf("Content-Type %q, want %s", ct, tt.contentType)
			}
			if res.Header.Get("Content-Security-Policy") != contentSecurityPolicy {
				t.Error("missing or wrong Content-Security-Policy")
			}
			if !strings.Contains(res.Body, tt.contains) {
				t.Errorf("body lacks %q", tt.contains)
			}
			if n := strings.Count(res.Body, "<svg"); n != tt.svgs && tt.contentType == "text/html" {
				t.Errorf("%d charts, want %d", n, tt.svgs)
			}
			checkSVGs(t, tt.name, res.Body, tt.svgs)
			if tt.contentType == "text/html" {
				checkSafe(t, tt.name, res.Body)
			}
		})
	}
	if res := get(t, h, "/nope", nil); res.Status != http.StatusNotFound {
		t.Errorf("/nope: status %d, want 404", res.Status)
	}
}

// TestStylesheetTag checks that a stylesheet is sent once: a browser that
// has it gets a bodiless 304.
func TestStylesheetTag(t *testing.T) {
	h := newTestServer(t).routes()
	tag := get(t, h, "/static/launch-plot.css", nil).Header.Get("ETag")
	res := get(t, h, "/static/launch-plot.css", http.Header{"If-None-Match": {tag}})
	if tag == "" || res.Status != http.StatusNotModified || res.Body != "" {
		t.Errorf("tag %q: status %d with %d bytes, want a bodiless 304", tag, res.Status, len(res.Body))
	}
}

// TestUniqueIDs checks that every id on a page is unique: morphs, labels
// and hx-target all rely on it.
func TestUniqueIDs(t *testing.T) {
	h := newTestServer(t).routes()
	idAttr := regexp.MustCompile(`\sid="([^"]+)"`)
	for _, target := range []string{"/", "/launch?event=maxq&from=60&to=120", "/light"} {
		seen := map[string]bool{}
		for _, m := range idAttr.FindAllStringSubmatch(get(t, h, target, nil).Body, -1) {
			if seen[m[1]] {
				t.Errorf("%s: id %q appears twice", target, m[1])
			}
			seen[m[1]] = true
		}
	}
}

// TestBadParams checks that no address breaks a page or is echoed as
// markup, and that numbers and dates out of range are held or ignored.
func TestBadParams(t *testing.T) {
	h := newTestServer(t).routes()
	evil := url.QueryEscape(`"><script>alert(1)</script>`)
	queries := map[string][]string{
		"/launch": {
			"from=" + evil + "&to=" + evil, "event=" + evil, "from=1e999&to=NaN", "from=99999999999999999999&to=1",
			"from=-99999&to=99999", "from=100&to=100", "from=640&to=700", "from=2:99&to=3:00", "from=1&to=2",
			"hp-chart=" + evil + "&hp-x=" + evil, "hp-key=" + evil + "&hp-x=1", "hp-x0=" + evil + "&hp-x1=" + evil,
			"hp-x0=0001-01-01T00:00:00Z&hp-x1=9999-12-31T23:59:59Z", "hp-x=9999-12-31T23:59:59Z",
			"hp-w=" + evil, "hp-w=1e308", "hp-w=-1", "hp-w=1",
		},
		"/light": {
			"place=" + evil, "lat=" + evil, "lat=NaN", "lat=Inf", "lat=1e999", "lat=-90.1", "lat=90", "lat=-90", "lat=-0",
			"date=" + evil, "date=2027-02-30", "date=0000-01-01", "date=9999-12-31", "date=2027-1-1", "date=1970-01-01",
			"date=2100-12-31", "year=" + evil, "year=-5", "year=99999999999999999999", "year=2100&date=1970-06-01",
			"with=" + evil, "with=quito&with=quito&with=lisbon&with=london&with=tokyo", "with=reykjavik",
			"was=" + evil, "was=+", "was=quito&place=lisbon", "was=quito+" + evil + "&place=&lat=" + evil,
			"edition=" + evil, "preview=" + evil,
			"hp-chart=year&hp-x=" + evil, "hp-chart=year&hp-x=1e300", "hp-chart=year&hp-x=0.5", "hp-chart=year&hp-x=13",
			"hp-chart=moon&hp-x=31&hp-y=Feb", "hp-chart=moon&hp-x=0&hp-y=Feb", "hp-chart=moon&hp-x=" + evil + "&hp-y=" + evil,
			"hp-chart=moon&hp-x=1&hp-y=1", "hp-chart=daylight&hp-x=Jan", "hp-w=" + evil, "hp-w=1e308", "hp-w=1",
		},
	}
	queries["/launch/flight"] = queries["/launch"]
	if res := get(t, h, "/light?place=quito", http.Header{"Hx-Request": {"true"}, "Hx-Current-Url": {"://%zz" + evil}}); res.Status != http.StatusOK {
		t.Errorf("a current address that is none: status %d", res.Status)
	}
	for path, qs := range queries {
		for _, q := range qs {
			headers := []http.Header{nil}
			if path == "/launch/flight" {
				headers = append(headers, from(htmxHeader(), "/launch?"+q))
			}
			for _, header := range headers {
				res := get(t, h, path+"?"+q, header)
				if res.Status >= 400 {
					t.Errorf("%s?%s: status %d", path, q, res.Status)
				}
				if strings.Contains(res.Body, "<script>alert") || strings.Contains(res.Header.Get("Location")+res.Header.Get("HX-Push-Url"), "alert") {
					t.Errorf("%s?%s: echoes markup", path, q)
				}
				if m := regexp.MustCompile(`NaN|[+-]?Inf\b|%!`).FindString(res.Body); m != "" {
					t.Errorf("%s?%s: the page says %s", path, q, m)
				}
				checkSafe(t, path+"?"+q, res.Body)
				checkSVGs(t, path+"?"+q, res.Body, 0)
			}
		}
	}
}

// TestDeterministic checks what a recording of the pages relies on: the
// same clock and the same request give the same bytes, from a new server
// too.
func TestDeterministic(t *testing.T) {
	a, b := newTestServer(t).routes(), newTestServer(t).routes()
	for _, tt := range []struct {
		target string
		header http.Header
	}{
		{"/", nil},
		{"/launch", nil},
		{"/launch/flight?from=60&to=200&hp-w=640", htmxHeader()},
		{"/light", nil},
		{"/light?place=tromso&date=2027-01-02&hp-w=640", htmxHeader()},
	} {
		first := get(t, a, tt.target, tt.header).Body
		if get(t, a, tt.target, tt.header).Body != first || get(t, b, tt.target, tt.header).Body != first {
			t.Errorf("%s: two requests at the same instant differ", tt.target)
		}
	}
}

func TestFastClock(t *testing.T) {
	wall := epoch
	tick := func() time.Time { return wall }
	start := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, tt := range []struct {
		start time.Time
		speed float64
		after time.Duration // wall time since the clock was made
		want  time.Time
	}{
		{epoch, 5, 2 * time.Second, epoch.Add(10 * time.Second)},
		{start, 1, 0, start},
		{start, 1, 2 * time.Second, start.Add(2 * time.Second)},
		{start, 30, 2 * time.Second, start.Add(time.Minute)},
		{start, 0.5, 2 * time.Second, start.Add(time.Second)},
	} {
		wall = epoch
		c := fastClock(tick, tt.start, tt.speed)
		wall = epoch.Add(tt.after)
		if got := c(); !got.Equal(tt.want) {
			t.Errorf("start %v, speed %v, after %v: %v, want %v", tt.start, tt.speed, tt.after, got, tt.want)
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

// TestUTCFlag checks that -utc makes "today" the date in UTC, whatever zone
// -now is written in.
func TestUTCFlag(t *testing.T) {
	now, loc, err := clock(func() time.Time { return epoch }, "2027-01-01T00:30:00+01:00", 1, true)
	if err != nil {
		t.Fatal(err)
	}
	s := newTestServer(t)
	s.now, s.loc = now, loc
	if today := s.today().Format(time.DateOnly); today != "2026-12-31" {
		t.Errorf("today is %s, want 2026-12-31", today)
	}
}
