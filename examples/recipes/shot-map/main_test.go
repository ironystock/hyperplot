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
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/client"
	"github.com/ironystock/hyperplot/plot"
)

var update = flag.Bool("update", false, "rewrite the files in preview/")

// epoch is a fixed instant for the clock tests.
var epoch = time.Date(2026, 3, 3, 14, 20, 0, 0, time.UTC)

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
	return w
}

func TestPage(t *testing.T) {
	h := (&server{}).routes()
	tests := []struct {
		target, html, current string
	}{
		{"/", `<html lang="en">`, "System"},
		{"/?theme=dark", `<html lang="en" data-theme="dark">`, "Dark"},
		{"/?theme=light", `<html lang="en" data-theme="light">`, "Light"},
		// Untrusted values fall back to the default and are never echoed.
		{`/?theme="><script>x</script>`, `<html lang="en">`, "System"},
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
		body := w.Body.String()
		checkMarkup(t, body, 4)
		for _, want := range []string{
			tt.html,
			`<p class="note">For display, such as a stream overlay.`,
			`<link rel="stylesheet" href="static/rink-theme.css">`,
			`<link rel="stylesheet" href="static/rink.css">`,
			`<script defer src="static/hx-plot.js"></script>`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: page lacks %s", tt.target, want)
			}
		}
		if !strings.Contains(body, `aria-current="true">`+tt.current+`<`) {
			t.Errorf("%s: %s is not marked current", tt.target, tt.current)
		}
		if n := strings.Count(body, `aria-current=`); n != 1 {
			t.Errorf("%s: %d current links, want 1", tt.target, n)
		}
		if strings.Contains(body, "<script>x") {
			t.Errorf("%s: echoed an untrusted value", tt.target)
		}
	}
}

// TestRinkMarkings checks every chart, the shot maps and the heat maps:
// one path per group of markings, in rink()'s order, each a shape
// anchored to x with its author class; a foot as many pixels across as
// along (EqualScale), with little space left around the plot; no axis
// line; and the description's sentence.
func TestRinkMarkings(t *testing.T) {
	shape := regexp.MustCompile(`<path class="hp-shape (?:hp-shape-fill )?hp-xa ([a-z-]+)"`)
	plotBox := regexp.MustCompile(`data-hp-plot="([^"]*)"`)
	yScale := regexp.MustCompile(`data-hp-y="linear ([^"]*)"`)
	for _, c := range charts() {
		b, err := c.Render()
		if err != nil {
			t.Fatal(err)
		}
		svg := string(b)
		var classes []string
		for _, m := range shape.FindAllStringSubmatch(svg, -1) {
			classes = append(classes, m[1])
		}
		if strings.Join(classes, " ") != strings.Join(rinkClasses, " ") {
			t.Errorf("%s: shape classes %v, want %v", c.ID, classes, rinkClasses)
		}
		for _, cls := range []string{"ice", "crease-area", "spot", "center-spot"} {
			if !strings.Contains(svg, `class="hp-shape hp-shape-fill hp-xa `+cls+`"`) {
				t.Errorf("%s: %s is not filled", c.ID, cls)
			}
		}
		if strings.Contains(svg, "hp-baseline") {
			t.Errorf("%s: draws an axis line along the boards", c.ID)
		}
		if !strings.Contains(svg, "Drawn over an NHL rink.") {
			t.Errorf("%s: the description lacks the rink's sentence", c.ID)
		}
		p := fields(t, plotBox.FindStringSubmatch(svg)[1], 4)
		y := fields(t, yScale.FindStringSubmatch(svg)[1], 2)
		kx := (p[2] - p[0]) / (c.X.Domain[1] - c.X.Domain[0])
		ky := (p[3] - p[1]) / (y[1] - y[0])
		if math.Abs(kx-ky) > 0.005 {
			t.Errorf("%s: %.3f px per foot along, %.3f across", c.ID, kx, ky)
		}
		// The size is chosen for the rink's aspect: the plot is as wide
		// as the margins allow, give or take a pixel of letterbox.
		if p[2]-p[0] < c.Width-20 {
			t.Errorf("%s: plot %v in a %v-wide chart; pick a size closer to the rink's aspect", c.ID, p, c.Width)
		}
		if bottom := c.Height - p[3]; bottom > 6 {
			t.Errorf("%s: %v px below the plot; pick a size closer to the rink's aspect", c.ID, bottom)
		}
	}
}

// TestRinkSides checks which side of the goal lines each marking is on,
// from the end points of the path the full rink draws for it: the creases
// open toward center ice, the nets sit behind the goal lines, and the
// trapezoids run from the goal lines to the end boards.
func TestRinkSides(t *testing.T) {
	c := fullRink()
	b, err := c.Render()
	if err != nil {
		t.Fatal(err)
	}
	svg := string(b)
	p := fields(t, regexp.MustCompile(`data-hp-plot="([^"]*)"`).FindStringSubmatch(svg)[1], 4)
	// ft turns a pixel x back into feet from center ice.
	ft := func(px float64) float64 { return (px-p[0])/(p[2]-p[0])*2*rinkX - rinkX }
	for _, tc := range []struct {
		class    string
		min, max float64 // |x| of every end point, in feet
	}{
		{"crease", goalLineX - creaseRadius, goalLineX},
		{"crease-area", goalLineX - creaseRadius, goalLineX},
		{"net", goalLineX, goalLineX + netDepth},
		{"trapezoid", goalLineX, rinkX},
	} {
		m := regexp.MustCompile(`class="hp-shape (?:hp-shape-fill )?hp-xa ` + tc.class + `" d="([^"]*)"`).FindStringSubmatch(svg)
		if m == nil {
			t.Fatalf("no %s path", tc.class)
		}
		points := 0
		for _, seg := range regexp.MustCompile(`[A-Z][^A-Z]*`).FindAllString(m[1], -1) {
			nums := strings.FieldsFunc(seg[1:], func(r rune) bool { return r == ',' || r == ' ' })
			var x string
			switch seg[0] {
			case 'M', 'L':
				x = nums[0]
			case 'A':
				x = nums[5]
			default:
				continue
			}
			v, err := strconv.ParseFloat(x, 64)
			if err != nil {
				t.Fatalf("%s: %q: %v", tc.class, seg, err)
			}
			points++
			if f := math.Abs(ft(v)); f < tc.min-0.05 || f > tc.max+0.05 {
				t.Errorf("%s: an end point at |x| = %.2f ft, want %v to %v", tc.class, f, tc.min, tc.max)
			}
		}
		if points == 0 {
			t.Errorf("%s: no end points in %q", tc.class, m[1])
		}
	}
}

// TestHeat checks the heat maps: the washes under the cells in g.hp-annot
// and every line over them in g.hp-overlay; one cell per bin with shots,
// none for an empty one; the thresholds NiceThresholds picks; rows that
// show no color key (slot 0); every step of the legend in use; the
// overlay's shots in teal and its goals in orange, and its title saying
// it is for display; and on the reading chart, cells
// only, each small enough that the pointer's 12 px reach from its center
// covers all of it.
func TestHeat(t *testing.T) {
	shape := regexp.MustCompile(`<path class="hp-shape (?:hp-shape-fill )?hp-xa ([a-z-]+)"`)
	plotBox := regexp.MustCompile(`data-hp-plot="([^"]*)"`)
	for _, tc := range []struct {
		chart      *plot.Chart
		thresholds []float64
		series     string
	}{
		{heatMap(), []float64{5, 10, 15, 20}, "Shots"},
		{heatOverlay(), []float64{20, 40, 60}, "Season"},
	} {
		c := tc.chart
		b, err := c.Render()
		if err != nil {
			t.Fatal(err)
		}
		svg := string(b)
		_, afterAnnot, ok1 := strings.Cut(svg, `<g class="hp-annot"`)
		annot, rest, ok2 := strings.Cut(afterAnnot, `<g class="hp-marks"`)
		marks, overlay, ok3 := strings.Cut(rest, `<g class="hp-overlay"`)
		if !ok1 || !ok2 || !ok3 {
			t.Fatalf("%s: want g.hp-annot, then g.hp-marks, then g.hp-overlay", c.ID)
		}
		overlay, _, _ = strings.Cut(overlay, "</g>")
		classes := func(s string) (out []string) {
			for _, m := range shape.FindAllStringSubmatch(s, -1) {
				out = append(out, m[1])
			}
			return out
		}
		if got := classes(annot); !slices.Equal(got, []string{"ice", "crease-area"}) {
			t.Errorf("%s: under the cells %v, want the washes", c.ID, got)
		}
		if got := classes(overlay); !slices.Equal(got, rinkClasses[2:]) {
			t.Errorf("%s: over the cells %v, want %v", c.ID, got, rinkClasses[2:])
		}
		var cells plot.Cells
		for _, m := range c.Marks {
			if v, ok := m.(plot.Cells); ok {
				cells = v
			}
		}
		if !slices.Equal(cells.Thresholds, tc.thresholds) {
			t.Errorf("%s: thresholds %v, want %v", c.ID, cells.Thresholds, tc.thresholds)
		}
		counted := 0
		for _, v := range cells.Values {
			if !math.IsNaN(v) {
				counted++
			}
		}
		if n := strings.Count(marks, `<path id="`+c.ID+`-c-`); n != counted || counted == 0 {
			t.Errorf("%s: %d cells drawn, %d bins with shots", c.ID, n, counted)
		}
		if n := strings.Count(svg, `[0,"`+tc.series+`",`); n != counted {
			t.Errorf("%s: %d tooltip rows without a color key, want %d", c.ID, n, counted)
		}
		for _, key := range regexp.MustCompile(`<rect class="hp-key (hp-q\d)"`).FindAllStringSubmatch(svg, -1) {
			if !strings.Contains(marks, `class="hp-cell `+key[1]+`"`) {
				t.Errorf("%s: the legend's %s step has no cell", c.ID, key[1])
			}
		}
		if c.ID == "heat" {
			if strings.Contains(svg, "hp-dot") {
				t.Errorf("%s: a chart for reading draws dots beside its cells", c.ID)
			}
			p := fields(t, plotBox.FindStringSubmatch(svg)[1], 4)
			px := (p[2] - p[0]) / (c.X.Domain[1] - c.X.Domain[0]) * cells.Size
			if half := px * math.Sqrt2 / 2; half > 12 {
				t.Errorf("%s: a cell is %.1f px wide; the pointer's 12 px reach covers it only to %.1f px from its center", c.ID, px, half)
			}
		} else {
			for _, slot := range []string{"hp-s3", "hp-s2"} {
				if !strings.Contains(svg, `class="hp-series `+slot) {
					t.Errorf("%s: no series in %s", c.ID, slot)
				}
			}
			if !strings.Contains(c.Title, "display only") {
				t.Errorf("%s: title %q does not say it is for display", c.ID, c.Title)
			}
		}
	}
}

func fields(t *testing.T, s string, n int) []float64 {
	t.Helper()
	f := strings.Fields(s)
	if len(f) != n {
		t.Fatalf("%q: want %d numbers", s, n)
	}
	out := make([]float64, n)
	for i, v := range f {
		var err error
		if out[i], err = strconv.ParseFloat(v, 64); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// TestRinkGeometry checks the rule-book numbers against each other: the
// goal line is a chord of the rounded corner, the crease's sides meet its
// arc at the rule's 4 ft 6 in, and every marking lies on the ice where the
// rules put it.
func TestRinkGeometry(t *testing.T) {
	cx, cy := rinkX-cornerRadius, rinkY-cornerRadius
	gy := goalLineY()
	if d := math.Hypot(goalLineX-cx, gy-cy); math.Abs(d-cornerRadius) > 1e-9 || math.Abs(gy-36.75) > 0.01 {
		t.Errorf("goal line ends at y = %v, %v ft from the corner's center", gy, d)
	}
	if d := creaseDepth(); math.Abs(d-4.5) > 0.05 {
		t.Errorf("the crease's sides run %v ft, want about 4 ft 6 in", d)
	}
	for _, c := range []struct {
		what string
		ok   bool
	}{
		{"the trapezoid meets the straight end boards", trapEndY <= cy},
		{"the trapezoid widens toward the boards", trapGoalY < trapEndY},
		{"the crease is outside the posts", creaseY > postY},
		{"the net fits behind the goal line", goalLineX+netDepth < rinkX},
		{"the end zone circles are inside the goal lines", endSpotX+circleRadius < goalLineX},
		{"the end zone circles are past the blue lines", endSpotX-circleRadius > blueLineX},
		{"the hash marks are on the ice", spotY+circleRadius+hashLength < rinkY},
		{"the neutral zone spots are in the neutral zone", neutralSpotX < blueLineX},
	} {
		if !c.ok {
			t.Error(c.what + ": false")
		}
	}
}

// TestShots checks the samples: every shot of the game and of the season
// is on the ice, inside the rounded boards, and the half rink has shots
// to show and crops some.
func TestShots(t *testing.T) {
	saved, goals := shots()
	sx, sy := seasonShots()
	season := plot.Dot{Name: "season", X: plot.Floats(sx), Y: sy}
	for _, d := range []plot.Dot{saved, goals, season} {
		xs := d.X.(plot.Floats)
		if len(xs) != len(d.Y) || len(xs) == 0 {
			t.Fatalf("%s: %d x values, %d y values", d.Name, len(xs), len(d.Y))
		}
		for i, x := range xs {
			if !onIce(x, d.Y[i]) {
				t.Errorf("%s: (%v, %v) is off the ice", d.Name, x, d.Y[i])
			}
		}
	}
	if len(sx) != 1200 {
		t.Errorf("%d season shots, want 1200", len(sx))
	}
	inHalf, total := 0, 0
	for _, d := range []plot.Dot{saved, goals} {
		for _, x := range d.X.(plot.Floats) {
			total++
			if x >= 0 {
				inHalf++
			}
		}
	}
	if inHalf == 0 || inHalf == total {
		t.Errorf("%d of %d shots in the attacking half; want some in each", inHalf, total)
	}
}

// onIce reports whether (x, y) is inside the rounded boards: within the
// rectangle, and within the corner circle where both coordinates are past
// the corner's center.
func onIce(x, y float64) bool {
	ax, ay := math.Abs(x), math.Abs(y)
	cx, cy := rinkX-cornerRadius, rinkY-cornerRadius
	return ax <= rinkX && ay <= rinkY && (ax <= cx || ay <= cy || math.Hypot(ax-cx, ay-cy) <= cornerRadius)
}

// TestContrast checks rink.css's inks against the ice, which is
// rinkTheme's surface, light and dark: at least 3:1 for each, as for any
// graphic that carries meaning (WCAG 1.4.11). The washes (the ice itself
// and the crease's fill) are under the lines, not inks, and are not
// measured. The theme's Axis, the ink of every shape where rink.css is
// missing (a standalone file), is held to the same.
func TestContrast(t *testing.T) {
	theme := rinkTheme()
	const media = "@media (prefers-color-scheme: dark) {\n  :root:not([data-theme=\"light\"]) {"
	if !strings.Contains(rinkCSS, media) {
		t.Errorf("rink.css lacks %q", media)
	}
	for _, prop := range []string{"--rink-red", "--rink-blue", "--rink-boards", "--rink-crease"} {
		light := decl(rinkCSS, ":root", prop)
		system := decl(rinkCSS, `:root:not([data-theme="light"])`, prop)
		dark := decl(rinkCSS, `:root[data-theme="dark"]`, prop)
		if light == "" || system == "" || system != dark || dark == light {
			t.Errorf("%s: light %q, system dark %q, data-theme dark %q; want a light value and one different dark value", prop, light, system, dark)
			continue
		}
		if prop == "--rink-crease" {
			continue // a wash
		}
		for _, p := range []struct{ ink, surface, scheme string }{{light, theme.Light.Surface, "light"}, {dark, theme.Dark.Surface, "dark"}} {
			if r := contrast(t, p.ink, p.surface); r < 3 {
				t.Errorf("%s %s %s on the ice %s: %.2f:1, want 3:1", p.scheme, prop, p.ink, p.surface, r)
			}
		}
	}
	for _, p := range []plot.Palette{theme.Light, theme.Dark} {
		if r := contrast(t, p.Axis, p.Surface); r < 3 {
			t.Errorf("rinkTheme Axis %s on %s: %.2f:1, want 3:1", p.Axis, p.Surface, r)
		}
	}
}

// TestRamp holds rinkTheme's sequential ramp, the cells' colors, to what
// plot asks of its own ramps (TestRampTokens), measured against the ice,
// light and dark: CIELAB L* moving away from the surface over the seven
// steps, at least 8 between neighbors, and step 1 at least 1.2:1 against
// the surface, so the lowest cells show on the ice.
func TestRamp(t *testing.T) {
	theme := rinkTheme()
	for _, p := range []struct {
		scheme string
		pal    plot.Palette
	}{{"light", theme.Light}, {"dark", theme.Dark}} {
		surface := lightness(t, p.pal.Surface)
		dir := 1.0
		if surface > lightness(t, p.pal.Sequential[0]) {
			dir = -1
		}
		prev := surface
		for i, c := range p.pal.Sequential {
			l := lightness(t, c)
			if d := (l - prev) * dir; i > 0 && d < 8 || d <= 0 {
				t.Errorf("%s: step %d %s has L* %.1f, %.1f past the step (or surface) before it; want 8 away", p.scheme, i+1, c, l, d)
			}
			prev = l
		}
		if r := contrast(t, p.pal.Sequential[0], p.pal.Surface); r < 1.2 {
			t.Errorf("%s: step 1 %s is %.3f:1 against the ice %s, want 1.2:1", p.scheme, p.pal.Sequential[0], r, p.pal.Surface)
		}
	}
	css := theme.CSS()
	if !strings.Contains(css, "--hp-seq-1:"+theme.Light.Sequential[0]+";") {
		t.Errorf("rink-theme.css does not declare the light ramp's step 1 %s", theme.Light.Sequential[0])
	}
}

// lightness is a #rrggbb color's CIELAB L*.
func lightness(t *testing.T, hex string) float64 {
	t.Helper()
	y := luminance(t, hex)
	if y > 216.0/24389 {
		return 116*math.Cbrt(y) - 16
	}
	return y * 24389 / 27
}

// TestRinkCSS checks that rink.css colors every class rink() uses with a
// three-class rule, and that every color rule is inside
// @media (forced-colors: none), so a contrast theme gets system colors.
func TestRinkCSS(t *testing.T) {
	const open = "@media (forced-colors: none) {"
	before, inside, ok := strings.Cut(rinkCSS, open)
	if !ok {
		t.Fatalf("rink.css lacks %q", open)
	}
	inside, after, _ := strings.Cut(inside, "\n}\n")
	for _, cls := range rinkClasses {
		if !regexp.MustCompile(`\.hp \.hp-shape(?:-fill)?\.` + regexp.QuoteMeta(cls) + ` \{ (?:fill|stroke): var\(`).MatchString(inside) {
			t.Errorf("rink.css colors no .%s inside %s", cls, open)
		}
	}
	for _, out := range []string{before, after} {
		if regexp.MustCompile(`[{;]\s*(?:fill|stroke)\s*:`).MatchString(out) {
			t.Errorf("a color rule outside %s: %q", open, out)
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

// contrast returns the WCAG contrast ratio of two #rrggbb colors.
func contrast(t *testing.T, a, b string) float64 {
	t.Helper()
	la, lb := luminance(t, a), luminance(t, b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// luminance is a #rrggbb color's relative luminance (WCAG 2).
func luminance(t *testing.T, hex string) float64 {
	t.Helper()
	if len(hex) != 7 || hex[0] != '#' {
		t.Fatalf("%q: want #rrggbb", hex)
	}
	var c [3]float64
	for i := range c {
		v, err := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		if err != nil {
			t.Fatalf("%q: %v", hex, err)
		}
		s := float64(v) / 255
		if s <= 0.04045 {
			c[i] = s / 12.92
		} else {
			c[i] = math.Pow((s+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
}

func TestStylesheets(t *testing.T) {
	h := (&server{}).routes()
	for path, want := range map[string]string{
		"/static/rink-theme.css": rinkTheme().CSS(),
		"/static/rink.css":       rinkCSS,
		"/static/app.css":        appCSS,
	} {
		w := get(t, h, path)
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/css; charset=utf-8" {
			t.Fatalf("%s: %d %q", path, w.Code, w.Header().Get("Content-Type"))
		}
		if w.Body.String() != want {
			t.Errorf("%s is not what it should serve", path)
		}
	}
	theme := get(t, h, "/static/rink-theme.css").Body.String()
	for _, want := range []string{
		"--hp-surface:#f4f8fb",               // the ice, light
		"--hp-surface:#0f1923",               // and dark
		`:root[data-theme="dark"] .hp`,       // the switch the links set
		"@media (prefers-color-scheme:dark)", // and the system setting
		".hp .hp-shape{",                     // the shapes' default ink
		"@media (forced-colors:active)",      // contrast themes
	} {
		if !strings.Contains(theme, want) {
			t.Errorf("rink-theme.css lacks %s", want)
		}
	}
	if w := get(t, h, "/static/hx-plot.js"); w.Code != http.StatusOK {
		t.Errorf("hx-plot.js: %d", w.Code)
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
// rink() and rinkTheme: each chart as a standalone file in rinkTheme,
// the whole rink and the heat map light and dark, the half rink and the
// overlay light. A standalone file carries the theme's CSS but not
// rink.css, so the markings show in the theme's axis ink. Regenerate with:
//
//	go test ./examples/recipes/shot-map -update
func TestPreview(t *testing.T) {
	light := rinkTheme()
	dark := plot.Theme{Light: light.Dark, Dark: light.Dark}
	for _, p := range []struct {
		name  string
		chart *plot.Chart
		theme *plot.Theme
	}{
		{"rink.svg", fullRink(), &light},
		{"rink-dark.svg", fullRink(), &dark},
		{"half.svg", halfRink(), &light},
		{"heat.svg", heatMap(), &light},
		{"heat-dark.svg", heatMap(), &dark},
		{"overlay.svg", heatOverlay(), &light},
	} {
		p.chart.Standalone, p.chart.Theme = true, p.theme
		// A standalone file draws the title inside the chart and pads
		// it: 41 px more keeps the plot as large as on the page.
		p.chart.Height += 41
		got, err := p.chart.Render()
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
		t.Errorf("%s is out of date; run go test ./examples/recipes/shot-map -update "+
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
// which keeps running at -speed, and bad values name their flag. The shot
// map draws no times, but main still rejects a bad flag.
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

// TestExport checks the -out files: a page per scheme whose links name
// each other's files, relative URLs only, the CSP as a <meta>, the assets
// byte for byte, and the same bytes from every run.
func TestExport(t *testing.T) {
	files := exportFiles(t)
	assets := map[string]string{
		"static/hx-plot.js":     string(client.JS()),
		"static/rink-theme.css": rinkTheme().CSS(),
		"static/rink.css":       rinkCSS,
		"static/app.css":        appCSS,
	}
	for name, want := range assets {
		if files[name] != want {
			t.Errorf("%s differs from what the server serves", name)
		}
	}
	pages := []struct{ file, html, current string }{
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
		checkMarkup(t, body, 4)
		for _, want := range []string{
			p.html,
			`<meta http-equiv="Content-Security-Policy" content="` + html.EscapeString(exportPolicy) + `">`,
			`aria-current="true">` + p.current + `<`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s", p.file, want)
			}
		}
		// Every link and asset is a file of the export.
		for _, m := range href.FindAllStringSubmatch(body, -1) {
			if _, ok := files[m[1]]; !ok && m[1] != "data:," {
				t.Errorf("%s links to %s, which the export lacks", p.file, m[1])
			}
		}
	}
	if again := exportFiles(t); !maps.Equal(files, again) {
		t.Error("two exports differ")
	}
}

// exportFiles runs the export into a new directory and returns its files
// by slash-separated path.
func exportFiles(t *testing.T) map[string]string {
	t.Helper()
	dir := t.TempDir()
	if err := export(dir, &server{}); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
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
