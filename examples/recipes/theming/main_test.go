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
	"strconv"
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
		target, html, stylesheet string
		current                  []string // labels of the links marked current
	}{
		{"/", `<html lang="en">`, "static/hx-plot.css", []string{"System", "Default"}},
		{"/?theme=dark&palette=brand", `<html lang="en" data-theme="dark">`, "static/brand.css", []string{"Dark", "Brand"}},
		{"/?theme=light", `<html lang="en" data-theme="light">`, "static/hx-plot.css", []string{"Light", "Default"}},
		// Untrusted values fall back to the defaults and are never echoed.
		{`/?theme="><script>x</script>&palette=../../etc`, `<html lang="en">`, "static/hx-plot.css", []string{"System", "Default"}},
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
		for _, want := range []string{tt.html, `<link rel="stylesheet" href="` + tt.stylesheet + `">`} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: page lacks %s", tt.target, want)
			}
		}
		for _, label := range tt.current {
			if !regexp.MustCompile(`aria-current="true">` + label + `<`).MatchString(body) {
				t.Errorf("%s: %s is not marked current", tt.target, label)
			}
		}
		if n := strings.Count(body, `aria-current=`); n != 2 {
			t.Errorf("%s: %d current links, want 2", tt.target, n)
		}
		if strings.Contains(body, "<script>x") || strings.Contains(body, "etc") {
			t.Errorf("%s: echoed an untrusted value", tt.target)
		}
	}
}

// TestAllSlots checks that the page uses all eight series colors, so the
// palette shows in full.
func TestAllSlots(t *testing.T) {
	body := get(t, newServer(func() time.Time { return epoch }, time.UTC).routes(), "/").Body.String()
	for _, slot := range []string{"hp-s1", "hp-s2", "hp-s3", "hp-s4", "hp-s5", "hp-s6", "hp-s7", "hp-s8"} {
		if !strings.Contains(body, slot) {
			t.Errorf("no %s on the page", slot)
		}
	}
}

// TestTeamClasses checks that the teams chart's series carry their author
// classes, after the hp-* ones, on the series group, the legend key and
// the end dot, and nowhere else (not on labels), in either palette and
// scheme; and that the other charts, which set no Class, carry none.
func TestTeamClasses(t *testing.T) {
	h := newServer(func() time.Time { return epoch }, time.UTC).routes()
	authored := regexp.MustCompile(`class="hp-(?:series|key|end) hp-s\d [^"]*"`)
	for _, target := range []string{"/", "/?theme=dark&palette=brand"} {
		body := get(t, h, target).Body.String()
		svg := chartSVG(t, body, "teams")
		for i, team := range teams {
			slot := "hp-s" + strconv.Itoa(i+1)
			for _, want := range []string{
				`class="hp-series ` + slot + ` ` + team.Class + `" data-hp-series="` + team.Name + `"`,
				`class="hp-key ` + slot + ` ` + team.Class + `"`,
				`class="hp-end ` + slot + ` ` + team.Class + `"`,
			} {
				if !strings.Contains(svg, want) {
					t.Errorf("%s: the teams chart lacks %s", target, want)
				}
			}
			if n := strings.Count(svg, team.Class); n != 3 {
				t.Errorf("%s: %s appears %d times in the teams chart, want 3 (group, key, end dot)", target, team.Class, n)
			}
		}
		for _, id := range []string{"regions", "clients"} {
			if m := authored.FindString(chartSVG(t, body, id)); m != "" {
				t.Errorf("%s: the %s chart sets no Class but has %s", target, id, m)
			}
		}
	}
}

// chartSVG returns the <svg> element whose id is id in body.
func chartSVG(t *testing.T, body, id string) string {
	t.Helper()
	i := strings.Index(body, `<svg xmlns="http://www.w3.org/2000/svg" id="`+id+`"`)
	if i < 0 {
		t.Fatalf("no %s chart on the page", id)
	}
	j := strings.Index(body[i:], "</svg>")
	if j < 0 {
		t.Fatalf("the %s chart is unterminated", id)
	}
	return body[i : i+j+len("</svg>")]
}

// TestTeamColors checks app.css against the recipe in docs/DESIGN.md
// ("CSS"): each team class has a color rule that beats .hp-sN in any
// order and also reaches the tooltip, a light value, and a different dark
// value under both switches, the system setting and data-theme="dark".
func TestTeamColors(t *testing.T) {
	w := get(t, newServer(time.Now, time.UTC).routes(), "/static/app.css")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/css; charset=utf-8" {
		t.Fatalf("app.css: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	css := w.Body.String()
	if css != appCSS {
		t.Fatal("app.css is not the embedded file")
	}
	const media = "@media (prefers-color-scheme: dark) {\n  :root:not([data-theme=\"light\"]) {"
	if !strings.Contains(css, media) {
		t.Errorf("app.css lacks %q", media)
	}
	for _, team := range teams {
		prop := "--" + team.Class
		rule := ":is(.hp, .hp-spark, .hp-tip) ." + team.Class + " { color: var(" + prop + ") }"
		if !strings.Contains(css, rule) {
			t.Errorf("app.css lacks %s", rule)
		}
		light := decl(css, ":root", prop)
		system := decl(css, `:root:not([data-theme="light"])`, prop)
		dark := decl(css, `:root[data-theme="dark"]`, prop)
		if light == "" || system == "" || dark == "" {
			t.Errorf("%s: light %q, system dark %q, data-theme dark %q; want all three", prop, light, system, dark)
			continue
		}
		if system != dark || dark == light {
			t.Errorf("%s: light %q, system dark %q, data-theme dark %q; want one dark value, not the light one", prop, light, system, dark)
		}
	}
}

// decl returns the value of the custom property prop in the rules whose
// selector is exactly selector in css, or "" if none sets it.
func decl(css, selector, prop string) string {
	for rest := css; ; {
		i := strings.Index(rest, selector+" {")
		if i < 0 {
			return ""
		}
		body, after, _ := strings.Cut(rest[i+len(selector)+2:], "}")
		rest = after
		for _, d := range strings.Split(body, ";") {
			if name, value, ok := strings.Cut(d, ":"); ok && strings.TrimSpace(name) == prop {
				return strings.TrimSpace(value)
			}
		}
	}
}

func TestStylesheets(t *testing.T) {
	h := newServer(time.Now, time.UTC).routes()
	if got := get(t, h, "/static/hx-plot.css").Body.String(); got != plot.Stylesheet() {
		t.Error("hx-plot.css is not the default stylesheet")
	}
	w := get(t, h, "/static/brand.css")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/css; charset=utf-8" {
		t.Fatalf("brand.css: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	brand := w.Body.String()
	for _, want := range []string{
		"--hp-surface:#fbfaf7",                // the light palette
		"--hp-surface:#1b1a17",                // the dark palette
		"--hp-series-1:var(--brand, #0b6bcb)", // slot 1 follows the page's variable
		"--hp-series-2:#f47230",               // the rest keep the validated order
		`:root[data-theme="dark"] .hp`,        // the switch the links set
		"@media (prefers-color-scheme:dark)",  // and the system setting
		"@media (forced-colors:active)",       // contrast themes
	} {
		if !strings.Contains(brand, want) {
			t.Errorf("brand.css lacks %s", want)
		}
	}
	for _, path := range []string{"/static/hx-plot.js", "/static/app.css"} {
		if w := get(t, h, path); w.Code != http.StatusOK {
			t.Errorf("%s: %d", path, w.Code)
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
// brandTheme: the regions chart as a standalone file in the brand palette,
// light and (with the dark palette in both places) dark. Regenerate with:
//
//	go test ./examples/recipes/theming -update
func TestPreview(t *testing.T) {
	brand := brandTheme()
	dark := plot.Theme{Light: brand.Dark, Dark: brand.Dark}
	for _, p := range []struct {
		name  string
		theme *plot.Theme
	}{{"brand-light.svg", &brand}, {"brand-dark.svg", &dark}} {
		c := regionsChart(epoch.Truncate(time.Hour), time.UTC)
		c.Standalone, c.Theme = true, p.theme
		got, err := c.Render()
		if err != nil {
			t.Fatal(err)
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
		t.Errorf("%s is out of date; run go test ./examples/recipes/theming -update "+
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

// TestExport checks the -out files: a page per theme and palette whose
// links name each other's files, relative URLs only, the CSP as a <meta>,
// the assets byte for byte, the same bytes from two runs with the same
// -now and -utc, and other bytes an hour later.
func TestExport(t *testing.T) {
	files := exportFiles(t, "2026-03-03T14:30:00Z") // mid-hour, so a run cannot straddle one
	assets := map[string]string{
		"static/hx-plot.js":  string(client.JS()),
		"static/hx-plot.css": plot.Stylesheet(),
		"static/brand.css":   brandTheme().CSS(),
		"static/app.css":     appCSS,
	}
	for name, want := range assets {
		if files[name] != want {
			t.Errorf("%s differs from what the server serves", name)
		}
	}
	pages := []struct {
		file, html, stylesheet string
		current                []string // labels of the links marked current
	}{
		{"index.html", `<html lang="en">`, "static/hx-plot.css", []string{"System", "Default"}},
		{"light.html", `<html lang="en" data-theme="light">`, "static/hx-plot.css", []string{"Light", "Default"}},
		{"dark.html", `<html lang="en" data-theme="dark">`, "static/hx-plot.css", []string{"Dark", "Default"}},
		{"brand.html", `<html lang="en">`, "static/brand.css", []string{"System", "Brand"}},
		{"brand-light.html", `<html lang="en" data-theme="light">`, "static/brand.css", []string{"Light", "Brand"}},
		{"brand-dark.html", `<html lang="en" data-theme="dark">`, "static/brand.css", []string{"Dark", "Brand"}},
	}
	if len(files) != len(assets)+len(pages) {
		t.Errorf("wrote %d files, want %d pages and %d assets", len(files), len(pages), len(assets))
	}
	href := regexp.MustCompile(`\s(?:href|src)="([^"#][^"]*)"`)
	for _, p := range pages {
		body := files[p.file]
		checkMarkup(t, body, 3)
		for _, want := range []string{
			p.html, `<link rel="stylesheet" href="` + p.stylesheet + `">`,
			`<meta http-equiv="Content-Security-Policy" content="` + html.EscapeString(exportPolicy) + `">`,
			`2026-03-03T14:00:00Z`, // the hour -now names, in UTC
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s", p.file, want)
			}
		}
		for _, label := range p.current {
			if !regexp.MustCompile(`aria-current="true">` + label + `<`).MatchString(body) {
				t.Errorf("%s: %s is not marked current", p.file, label)
			}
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
