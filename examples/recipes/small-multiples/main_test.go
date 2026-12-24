package main

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/hx"
)

// epoch is a fixed instant, so every test sees the same data.
var epoch = time.Date(2026, 3, 3, 14, 20, 0, 0, time.UTC)

// zone is the charts' time zone in the tests: an hour ahead of UTC, so a
// datetime-local value read in the wrong zone shows.
var zone = time.FixedZone("UTC+1", 3600)

func testServer() http.Handler {
	return newServer(func() time.Time { return epoch }, zone).routes()
}

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	r.Header.Set("HX-Request", "true")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// brush is the query the extension sends for a brush from x0 to x1.
func brush(x0, x1 string) string {
	return "/panels?" + url.Values{"hp-chart": {"spend-us"}, "hp-x0": {x0}, "hp-x1": {x1}}.Encode()
}

// root is what the tests read of one panel's <svg>.
type root struct{ id, plot, x, y string }

var svgTag = regexp.MustCompile(`<svg [^>]*>`)

func attr(tag, name string) string {
	_, s, ok := strings.Cut(tag, " "+name+`="`)
	if !ok {
		return ""
	}
	v, _, _ := strings.Cut(s, `"`)
	return v
}

// panels returns the panels in body, and checks what makes them one figure:
// every region is there, in order, with the same plot and the same domains.
func panels(t *testing.T, body string) []root {
	t.Helper()
	var list []root
	for _, tag := range svgTag.FindAllString(body, -1) {
		list = append(list, root{attr(tag, "id"), attr(tag, "data-hp-plot"), attr(tag, "data-hp-x"), attr(tag, "data-hp-y")})
	}
	if len(list) != len(regions) {
		t.Fatalf("%d panels, want %d", len(list), len(regions))
	}
	for i, p := range list {
		if p.id != regions[i].ID {
			t.Errorf("panel %d is %s, want %s", i+1, p.id, regions[i].ID)
		}
		if p.plot == "" || p.plot != list[0].plot || p.x != list[0].x || p.y != list[0].y {
			t.Errorf("%s: plot %q, x %q, y %q; %s has %q, %q, %q", p.id, p.plot, p.x, p.y, list[0].id, list[0].plot, list[0].x, list[0].y)
		}
	}
	return list
}

// domain returns the x domain all the panels in body share.
func domain(t *testing.T, body string) (time.Time, time.Time) {
	t.Helper()
	f := strings.Fields(panels(t, body)[0].x)
	if len(f) != 3 || f[0] != "time" {
		t.Fatalf("x domain %q", f)
	}
	ms := func(s string) time.Time {
		n, _ := strconv.ParseInt(s, 10, 64)
		return time.UnixMilli(n).UTC()
	}
	return ms(f[1]), ms(f[2])
}

func at(hhmm string) time.Time {
	t, _ := time.Parse(time.RFC3339, "2026-03-03T"+hhmm+":00Z")
	return t
}

func TestPage(t *testing.T) {
	w := get(t, testServer(), "/")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	if got := w.Header().Get("Content-Security-Policy"); got != contentSecurityPolicy {
		t.Errorf("CSP = %q", got)
	}
	body := w.Body.String()
	checkMarkup(t, body, len(regions))
	for _, want := range []string{
		// htmx 4.0.2 and hx-ptag, pinned with SRI exactly as in examples/dashboard, not deferred.
		`<script src="https://cdn.jsdelivr.net/npm/htmx.org@4.0.2/dist/htmx.min.js" integrity="sha384-6NzMyCdh08UZ4b4M17SJJKQLdDijx4z2IqqKLKD0Q/PzCFQLpFuk3konY0WgqbTy" crossorigin="anonymous"></script>`,
		`<script src="https://cdn.jsdelivr.net/npm/htmx.org@4.0.2/dist/ext/hx-ptag.js" integrity="sha384-R20vL2ppRMMKzN1SVZdVpoeW1yH54eSH8rX3jz9NqpuWNqzwR5ngAqhCcKnK/b1s" crossorigin="anonymous"></script>`,
		`<script defer src="/static/hx-plot.js"></script>`,
		`<script defer src="/static/hx-plot-brush.js"></script>`,
		`hx-plot:brush hx-get="/panels" hx-trigger="htmx:plot:brush"`,
		`hx-target="#panels" hx-swap="outerMorph" hx-sync="replace"`,
		`<div id="panels" class="panels" hx-get="/panels" hx-trigger="every 5s"`,
		`hx-sync="closest .zoom:drop"`,
		`<figure class="multiples">`, "The 4 panels share both axes",
		`<li><span class="hp-key hp-s1" aria-hidden="true"></span>Compute</li>`,
		`<li><span class="hp-key hp-s3" aria-hidden="true"></span>Network</li>`,
		`name="hp-x0"`, `name="hp-x1"`, `role="status"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	if strings.Contains(body, "hx-sse") {
		t.Error("page loads hx-sse")
	}
	if from, to := domain(t, body); !from.Equal(epoch.Add(-live)) || !to.Equal(epoch) {
		t.Errorf("live domain %v to %v", from, to)
	}
	// Ids are unique over the panels, which stand on one page.
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(` id="([^"]*)"`).FindAllStringSubmatch(body, -1) {
		if seen[m[1]] {
			t.Errorf("id %q repeats", m[1])
		}
		seen[m[1]] = true
	}
}

// TestPanelsStandAlone: each panel has its own name, its place in the
// figure as its description, no legend, and its own table.
func TestPanelsStandAlone(t *testing.T) {
	body := get(t, testServer(), "/panels").Body.String()
	for i, r := range regions {
		for _, want := range []string{
			`<title id="` + r.ID + `-title">Spend, ` + r.Name + `</title>`,
			"Panel " + strconv.Itoa(i+1) + " of 4; the same time axis and the same spend axis in all 4 panels.",
			`<table class="hp-table" id="` + r.ID + `-table"><caption>Spend, ` + r.Name + `</caption>`,
			"<summary>View " + r.Name + " as table</summary>",
		} {
			if strings.Count(body, want) != 1 {
				t.Errorf("%s: %d of %s, want 1", r.Name, strings.Count(body, want), want)
			}
		}
	}
	if strings.Contains(body, "hp-legend") {
		t.Error("a panel draws a legend of its own")
	}
	// A color is a service's in every panel, and LATAM has no Network.
	for class, name := range map[string]string{"hp-s1": "Compute", "hp-s2": "Storage", "hp-s3": "Network"} {
		all := strings.Count(body, `data-hp-series="`+name+`"`)
		want := len(regions)
		if name == "Network" {
			want--
		}
		if got := strings.Count(body, `class="hp-series `+class+`" data-hp-series="`+name+`"`); got != want || all != want {
			t.Errorf("%s: %d series, %d of them %s; want %d", name, all, got, class, want)
		}
	}
}

// TestSharedDomainMoves: the US batch job moves the y axis of every panel,
// though the other regions' data goes on as before, and a poll before the
// next point is a 304.
func TestSharedDomainMoves(t *testing.T) {
	clock := at("14:15")
	h := newServer(func() time.Time { return clock }, zone).routes()
	poll := func(tag string) (*httptest.ResponseRecorder, string) {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/panels", nil)
		if tag != "" {
			r.Header.Set(hx.HeaderPTag, tag)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w, w.Header().Get(hx.HeaderPTag)
	}
	seen := map[string]bool{}
	for range 40 { // twenty minutes, in which the job at 14:25 starts
		w, tag := poll("")
		y := panels(t, w.Body.String())[0].y // the same in all of them, or panels fails
		seen[y] = true
		if again, _ := poll(tag); again.Code != http.StatusNotModified || again.Body.Len() != 0 {
			t.Fatalf("at %v: a poll with the same data is %d, %d bytes; want an empty 304", clock, again.Code, again.Body.Len())
		}
		clock = clock.Add(step(live))
		if w, _ := poll(tag); w.Code != http.StatusOK {
			t.Fatalf("at %v: a poll with a new point is %d", clock, w.Code)
		}
	}
	if len(seen) < 2 {
		t.Errorf("the shared y domain never moved: %v", seen)
	}
}

// TestGap: a range in which APAC has no data at all is still a figure of
// four panels on the same axes, with no line in that one.
func TestGap(t *testing.T) {
	body := get(t, testServer(), brush("2026-03-03T14:11:00Z", "2026-03-03T14:16:00Z")).Body.String()
	checkMarkup(t, body, len(regions))
	panels(t, body)
	_, apac, _ := strings.Cut(body, ` id="spend-apac"`)
	apac, _, _ = strings.Cut(apac, "</svg>")
	if strings.Contains(apac, ` d="`) || strings.Count(apac, `class="hp-tick"`) < 6 {
		t.Error("APAC in its gap: want ticks and no line")
	}
	if !strings.Contains(apac, "No data in this range.</desc>") ||
		strings.Count(body, `<h2>APAC <span class="note">No data in this range</span></h2>`) != 1 || strings.Count(body, `class="note"`) != 1 {
		t.Error("the page and APAC's description should say that it has no data, and no other panel")
	}
}

// TestBrushZooms: a brush of one panel zooms all of them. The answer is the
// whole polling element, whose hx-get keeps the range.
func TestBrushZooms(t *testing.T) {
	h := testServer()
	first := ""
	for _, r := range regions {
		q := url.Values{"hp-chart": {r.ID}, "hp-x0": {"2026-03-03T14:15:00Z"}, "hp-x1": {"2026-03-03T14:05:00Z"}}
		w := get(t, h, "/panels?"+q.Encode())
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status %d", r.ID, w.Code)
		}
		body := w.Body.String()
		if first == "" {
			first = body
		} else if body != first {
			t.Errorf("a brush of %s answers differently from one of %s", r.ID, regions[0].ID)
		}
		if got := w.Header().Get("HX-Push-Url"); got != "/?from=2026-03-03T14%3A05%3A00Z&to=2026-03-03T14%3A15%3A00Z" {
			t.Errorf("HX-Push-Url %q", got)
		}
		if got := w.Header().Get(hx.HeaderPTag); got != "" {
			t.Errorf("a zoom answer carries HX-PTag %q; only polls should", got)
		}
	}
	checkMarkup(t, first, len(regions))
	if want := `<div id="panels" class="panels" hx-get="/panels?from=2026-03-03T14%3A05%3A00Z&amp;to=2026-03-03T14%3A15%3A00Z"`; !strings.HasPrefix(first, want) {
		t.Errorf("answer starts %.160q, want the polling element %q", first, want)
	}
	if from, to := domain(t, first); !from.Equal(at("14:05")) || !to.Equal(at("14:15")) {
		t.Errorf("zoomed domain %v to %v", from, to)
	}
	for _, want := range []string{
		`<hx-partial hx-target="#zoom-bar" hx-swap="innerMorph">`,
		"Zoomed to 3:05:00 PM to 3:15:00 PM.", // in the charts' zone
		"Back to live",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("answer lacks %s", want)
		}
	}
	out := get(t, h, "/panels?zoom=out")
	if from, to := domain(t, out.Body.String()); !from.Equal(epoch.Add(-live)) || !to.Equal(epoch) || out.Header().Get("HX-Push-Url") != "/" {
		t.Errorf("Back to live: %v to %v, push %q", from, to, out.Header().Get("HX-Push-Url"))
	}
}

// TestBrushIgnored: a brush that does not parse, lies wholly outside the
// data or names a chart that is not a panel is ignored (spec/spec.md §5.3).
func TestBrushIgnored(t *testing.T) {
	h := testServer()
	for name, q := range map[string]url.Values{
		"not a time":    {"hp-chart": {"spend-eu"}, "hp-x0": {"abc"}, "hp-x1": {"2026-03-03T14:15:00Z"}},
		"markup":        {"hp-chart": {"spend-eu"}, "hp-x0": {"<script>"}, "hp-x1": {"2026-03-03T14:15:00Z"}},
		"outside":       {"hp-chart": {"spend-eu"}, "hp-x0": {"2026-03-01T00:00:00Z"}, "hp-x1": {"2026-03-01T01:00:00Z"}},
		"another chart": {"hp-chart": {"latency"}, "hp-x0": {"2026-03-03T14:05:00Z"}, "hp-x1": {"2026-03-03T14:15:00Z"}},
	} {
		w := get(t, h, "/panels?"+q.Encode())
		if w.Code != http.StatusNoContent || w.Body.Len() != 0 || w.Header().Get("HX-Push-Url") != "" {
			t.Errorf("%s: status %d, %d-byte body, push %q; want an empty 204", name, w.Code, w.Body.Len(), w.Header().Get("HX-Push-Url"))
		}
	}
}

// TestZoomedViews: the polls of a zoom keep its range, one that has aged
// out gets an empty 204, and the page shows the pushed URL, the no-script
// form, and the live view for junk, without echoing it.
func TestZoomedViews(t *testing.T) {
	clock := epoch
	h := newServer(func() time.Time { return clock }, zone).routes()
	const q = "?from=2026-03-03T14:05:00Z&to=2026-03-03T14:15:00Z"
	for _, target := range []string{"/panels" + q, "/" + q, "/?hp-x0=2026-03-03T15:15:00&hp-x1=2026-03-03T15:05:00"} {
		w := get(t, h, target)
		if from, to := domain(t, w.Body.String()); w.Code != http.StatusOK || !from.Equal(at("14:05")) || !to.Equal(at("14:15")) {
			t.Errorf("%s: status %d, domain %v to %v", target, w.Code, from, to)
		}
	}
	junk := get(t, h, "/?from=%3Cb%3E&hp-x0=x&hp-x1=y").Body.String()
	if from, _ := domain(t, junk); !from.Equal(epoch.Add(-live)) || strings.Contains(junk, "<b>") {
		t.Error("junk should show the live view")
	}
	clock = epoch.Add(7 * time.Hour)
	if w := get(t, h, "/panels"+q); w.Code != http.StatusNoContent || w.Body.Len() != 0 {
		t.Errorf("an aged-out poll: status %d, %d bytes; want an empty 204", w.Code, w.Body.Len())
	}
}

func TestAssets(t *testing.T) {
	h := testServer()
	for path, ct := range map[string]string{
		"/static/hx-plot.js":       "text/javascript; charset=utf-8",
		"/static/hx-plot-brush.js": "text/javascript; charset=utf-8",
		"/static/hx-plot.css":      "text/css; charset=utf-8",
		"/static/app.css":          "text/css; charset=utf-8",
	} {
		if w := get(t, h, path); w.Code != http.StatusOK || w.Header().Get("Content-Type") != ct {
			t.Errorf("%s: %d %q", path, w.Code, w.Header().Get("Content-Type"))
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
