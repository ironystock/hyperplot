package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"flag"
	"html"
	"io"
	"io/fs"
	"maps"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/client"
	"github.com/ironystock/hyperplot/plot"
)

var update = flag.Bool("update", false, "rewrite the files in preview/")

// epoch is a fixed instant, so every test sees the same data.
var epoch = time.Date(2026, 3, 3, 14, 20, 0, 0, time.UTC)

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
	return w
}

func TestPage(t *testing.T) {
	h := newServer(func() time.Time { return epoch }, time.UTC).routes()
	tests := []struct {
		target, html, current string
	}{
		{"/", `<html lang="en">`, "System"},
		{"/?theme=dark", `<html lang="en" data-theme="dark">`, "Dark"},
		{"/?theme=light", `<html lang="en" data-theme="light">`, "Light"},
		// Untrusted values fall back to the default and are never echoed.
		{`/?theme="><script>x</script>`, `<html lang="en">`, "System"},
		{"/?theme=../../etc", `<html lang="en">`, "System"},
	}
	for _, tt := range tests {
		w := get(t, h, tt.target)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status %d", tt.target, w.Code)
		}
		csp := w.Header().Get("Content-Security-Policy")
		if csp != contentSecurityPolicy {
			t.Errorf("%s: CSP = %q", tt.target, csp)
		}
		// The page loads hx-plot.js from this origin and nothing else.
		if !strings.Contains(csp, "script-src 'self';") || strings.Contains(csp, "jsdelivr") {
			t.Errorf("%s: CSP allows more scripts than the page loads: %q", tt.target, csp)
		}
		body := w.Body.String()
		checkMarkup(t, body, 3)
		for _, want := range []string{
			tt.html,
			`<link rel="stylesheet" href="static/trace.css">`,
			`<a href="/?theme=dark"`, `<a href="/"`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: page lacks %s", tt.target, want)
			}
		}
		// The opt-in replaces the default stylesheet; it is not added to it.
		if strings.Contains(body, "hx-plot.css") {
			t.Errorf("%s: page loads the default stylesheet too", tt.target)
		}
		if !regexp.MustCompile(`aria-current="true">` + tt.current + `<`).MatchString(body) {
			t.Errorf("%s: %s is not marked current", tt.target, tt.current)
		}
		if n := strings.Count(body, `aria-current=`); n != 1 {
			t.Errorf("%s: %d current links, want 1", tt.target, n)
		}
		if strings.Contains(body, "<script>x") || strings.Contains(body, "etc") {
			t.Errorf("%s: echoed an untrusted value", tt.target)
		}
	}
}

// TestAllSlots checks that the page uses all eight series colors, so the
// palette shows in full, and that slot 1, the brand trace, leads the line
// and area charts.
func TestAllSlots(t *testing.T) {
	body := get(t, newServer(func() time.Time { return epoch }, time.UTC).routes(), "/").Body.String()
	for _, slot := range []string{"hp-s1", "hp-s2", "hp-s3", "hp-s4", "hp-s5", "hp-s6", "hp-s7", "hp-s8"} {
		if !strings.Contains(body, slot) {
			t.Errorf("no %s on the page", slot)
		}
	}
	for _, c := range []*plot.Chart{latencyChart(epoch, time.UTC), throughputChart(epoch, time.UTC)} {
		svg, err := c.Render()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(svg, []byte("hp-s1")) {
			t.Errorf("%s: no series in slot 1", c.ID)
		}
	}
}

// TestDirectLabels checks that the latency chart labels each line at its
// end at every hour of a few days, not only at epoch: the renderer drops
// all direct labels when any two would collide, so the percentiles'
// baselines must stay apart.
func TestDirectLabels(t *testing.T) {
	for h := range 72 {
		end := epoch.Truncate(time.Hour).Add(time.Duration(h) * time.Hour)
		svg, err := latencyChart(end, time.UTC).Render()
		if err != nil {
			t.Fatal(err)
		}
		if n := bytes.Count(svg, []byte("hp-direct")); n != len(percentiles) {
			t.Fatalf("at %v: %d direct labels, want %d", end, n, len(percentiles))
		}
	}
}

// TestStylesheet checks that trace.css is TraceTheme's stylesheet, with
// both palettes and the switches the links and the system setting use,
// and that the default stylesheet is not served at all.
func TestStylesheet(t *testing.T) {
	h := newServer(time.Now, time.UTC).routes()
	w := get(t, h, "/static/trace.css")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/css; charset=utf-8" {
		t.Fatalf("trace.css: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	got := w.Body.String()
	if got != plot.TraceTheme().CSS() {
		t.Error("trace.css is not plot.TraceTheme().CSS()")
	}
	if got == plot.Stylesheet() {
		t.Error("trace.css is the default stylesheet")
	}
	for _, want := range []string{
		"--hp-surface:#fbfaf6",               // paper, the light palette
		"--hp-series-1:#a88d00",              // the brand slot on paper
		"--hp-surface:#111a1a",               // glass, the dark palette
		"--hp-series-1:#fae431",              // the phosphor
		`:root[data-theme="dark"] .hp`,       // the switch the links set
		"@media (prefers-color-scheme:dark)", // and the system setting
		"@media (forced-colors:active)",      // contrast themes
	} {
		if !strings.Contains(got, want) {
			t.Errorf("trace.css lacks %s", want)
		}
	}
	if w := get(t, h, "/static/hx-plot.css"); w.Code != http.StatusNotFound {
		t.Errorf("hx-plot.css: %d, want 404: the page opts out of the default", w.Code)
	}
	for _, path := range []string{"/static/hx-plot.js", "/static/app.css"} {
		if w := get(t, h, path); w.Code != http.StatusOK {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}

// TestPageColors keeps app.css in step with TraceTheme: the page's
// background and ink are the theme's surface and text, light once and dark
// twice (the system setting and data-theme="dark"), so the charts sit on
// their own surface; links are ink on paper and the phosphor on glass; and
// no red, which belongs only to the brand mark.
func TestPageColors(t *testing.T) {
	tr := plot.TraceTheme()
	for _, tc := range []struct {
		prop, light, dark string
	}{
		{"--page-bg", tr.Light.Surface, tr.Dark.Surface},
		{"--page-ink", tr.Light.Text, tr.Dark.Text},
		{"--page-muted", tr.Light.TextMuted, tr.Dark.TextMuted},
		{"--page-rule", tr.Light.Grid, tr.Dark.Grid},
		{"--page-link", tr.Light.Text, tr.Dark.Series[0]},
	} {
		if n := strings.Count(appCSS, tc.prop+": "+tc.light+";"); n != 1 {
			t.Errorf("app.css sets %s to %s %d times, want once", tc.prop, tc.light, n)
		}
		if n := strings.Count(appCSS, tc.prop+": "+tc.dark+";"); n != 2 {
			t.Errorf("app.css sets %s to %s %d times, want twice", tc.prop, tc.dark, n)
		}
	}
	if strings.Contains(strings.ToLower(appCSS), "#db0018") {
		t.Error("app.css uses the mark's red")
	}
}

func TestRunStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := run(ctx, "127.0.0.1:0", http.NotFoundHandler()); err != nil {
		t.Fatal(err)
	}
}

// TestDisplayAddr checks that the logged URL opens in a browser: a
// wildcard listen address such as -addr :9000 logs as localhost.
func TestDisplayAddr(t *testing.T) {
	for _, tc := range []struct {
		addr net.Addr
		want string
	}{
		{&net.TCPAddr{IP: net.IPv6unspecified, Port: 9000}, "localhost:9000"},
		{&net.TCPAddr{IP: net.IPv4zero, Port: 9000}, "localhost:9000"},
		{&net.TCPAddr{Port: 9000}, "localhost:9000"},
		{&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080}, "127.0.0.1:8080"},
		{&net.TCPAddr{IP: net.IPv6loopback, Port: 8080}, "[::1]:8080"},
	} {
		if got := displayAddr(tc.addr); got != tc.want {
			t.Errorf("displayAddr(%v) = %q, want %q", tc.addr, got, tc.want)
		}
	}
}

// TestPreview keeps preview/, the pictures in the README, in step with
// TraceTheme: the latency chart as a standalone file, light and (with the
// dark palette in both places) dark, and the throughput area on glass.
// Regenerate with:
//
//	go test ./examples/recipes/trace-theme -update
func TestPreview(t *testing.T) {
	trace := plot.TraceTheme()
	dark := plot.Theme{Light: trace.Dark, Dark: trace.Dark}
	end := epoch.Truncate(time.Hour)
	for _, p := range []struct {
		name  string
		chart *plot.Chart
		theme *plot.Theme
	}{
		{"latency-light.svg", latencyChart(end, time.UTC), &trace},
		{"latency-dark.svg", latencyChart(end, time.UTC), &dark},
		{"throughput-dark.svg", throughputChart(end, time.UTC), &dark},
	} {
		c := p.chart
		c.Standalone, c.Theme = true, p.theme
		got, err := c.Render()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(got, []byte("--hp-series-1:"+p.theme.Light.Series[0])) {
			t.Errorf("%s does not embed the Trace palette", p.name)
		}
		if c.ID == "latency" && bytes.Count(got, []byte("hp-direct")) != len(percentiles) {
			t.Errorf("%s lacks its direct labels", p.name)
		}
		checkPreview(t, p.name, got)
	}
}

func checkPreview(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("preview", name)
	if err := wellFormed(string(got)); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if *update {
		if err := os.MkdirAll("preview", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s is out of date; run go test ./examples/recipes/trace-theme -update "+
			"(or, after a renderer change, make golden) and review it", path)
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

// TestExport checks the -out files: a page per scheme whose links name
// each other's files, relative URLs only, the CSP as a <meta>, the assets
// byte for byte, the same bytes from two runs with the same -now and -utc,
// and other bytes an hour later.
func TestExport(t *testing.T) {
	files := exportFiles(t, "2026-03-03T14:30:00Z") // mid-hour, so a run cannot straddle one
	assets := map[string]string{
		"static/hx-plot.js": string(client.JS()),
		"static/trace.css":  plot.TraceTheme().CSS(),
		"static/app.css":    appCSS,
	}
	for name, want := range assets {
		if files[name] != want {
			t.Errorf("%s differs from what the server serves", name)
		}
	}
	pages := []struct {
		file, html, current string
	}{
		{"index.html", `<html lang="en">`, "System"},
		{"light.html", `<html lang="en" data-theme="light">`, "Light"},
		{"dark.html", `<html lang="en" data-theme="dark">`, "Dark"},
	}
	if len(files) != len(assets)+len(pages) {
		t.Errorf("wrote %d files, want %d pages and %d assets", len(files), len(pages), len(assets))
	}
	href := regexp.MustCompile(`\s(?:href|src)="([^"#][^"]*)"`)
	for _, p := range pages {
		body := files[p.file]
		checkMarkup(t, body, 3)
		for _, want := range []string{
			p.html, `<link rel="stylesheet" href="static/trace.css">`,
			`<a href="index.html"`, `<a href="light.html"`, `<a href="dark.html"`,
			`<meta http-equiv="Content-Security-Policy" content="` + html.EscapeString(exportPolicy) + `">`,
			`2026-03-03T14:00:00Z`, // the hour -now names, in UTC
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s", p.file, want)
			}
		}
		if !regexp.MustCompile(`aria-current="true">` + p.current + `<`).MatchString(body) {
			t.Errorf("%s: %s is not marked current", p.file, p.current)
		}
		// Every link and asset is a file of the export.
		for _, m := range href.FindAllStringSubmatch(body, -1) {
			if _, ok := files[m[1]]; !ok && m[1] != "data:," {
				t.Errorf("%s links to %s, which the export lacks", p.file, m[1])
			}
		}
	}
	if again := exportFiles(t, "2026-03-03T14:30:00Z"); !maps.Equal(files, again) {
		t.Error("two exports with the same -now differ")
	}
	// The charts end at the last whole hour, so an hour later moves them.
	if later := exportFiles(t, "2026-03-03T15:30:00Z"); later["index.html"] == files["index.html"] {
		t.Error("an export an hour later is the same")
	}
}

// exportFiles runs the export with -now start and -utc into a new
// directory and returns its files by slash-separated path.
func exportFiles(t *testing.T, start string) map[string]string {
	t.Helper()
	now, loc, err := clock(time.Now, start, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := export(dir, newServer(now, loc)); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		files[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
