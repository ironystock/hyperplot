package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"html"
	"io"
	"io/fs"
	"maps"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/client"
	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// The tests are driven by pages: a page agent adds cards to its own file
// and these tests cover them without a change here. Per-page behavior
// goes in the page's own test file (line_test.go and so on).

// epoch is a fixed instant, mid-second, so every test sees the same data.
var epoch = time.Date(2026, 3, 3, 14, 20, 30, 0, time.UTC)

func mustSite(t *testing.T) *site {
	t.Helper()
	s, err := build(pages, sources)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// testServer serves the site with a clock that reads *now and a stream
// tick of 5 ms.
func testServer(t *testing.T, now *time.Time) http.Handler {
	t.Helper()
	return newServer(mustSite(t), func() time.Time { return *now }, time.UTC, 5*time.Millisecond).routes()
}

func get(t *testing.T, h http.Handler, target string, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	for k, v := range header {
		r.Header[k] = v
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// htmxRequest is the header htmx sends with every request.
var htmxRequest = http.Header{"Hx-Request": {"true"}, "Hx-Request-Type": {"partial"}}

// allCards calls fn with every card of every page.
func allCards(t *testing.T, fn func(p *pageSite, c *cardSite)) {
	t.Helper()
	for _, p := range mustSite(t).pages {
		for _, c := range p.cards {
			fn(p, c)
		}
	}
}

// frames are the frames every card must draw without error: the sample,
// a later instant, small and large boxes, and zooms of both kinds.
func frames() []Frame {
	z := func(t0, t1 time.Time, x0, x1 float64, kind string) Zoom {
		return Zoom{t0: t0, t1: t1, x0: x0, x1: x1, kind: kind}
	}
	return []Frame{
		sample,
		{Now: epoch.Add(37 * time.Hour), Loc: time.FixedZone("", -5*3600)},
		{Now: epoch, Loc: time.UTC, Width: 50, Height: 50},
		{Now: epoch, Loc: time.UTC, Width: 4096, Height: 900},
		{Now: epoch, Loc: time.UTC, Zoom: z(start.Add(30*time.Hour), start.Add(31*time.Hour), 0, 0, "time")},
		{Now: epoch, Loc: time.UTC, Zoom: z(start.AddDate(-1, 0, 0), start.AddDate(1, 0, 0), 0, 0, "time")},
		{Now: epoch, Loc: time.UTC, Zoom: z(time.Time{}, time.Time{}, 10, 20, "linear")},
		{Now: epoch, Loc: time.UTC, Zoom: z(time.Time{}, time.Time{}, -1e300, 1e300, "linear")},
	}
}

// TestCardsRender draws every card at every frame: no error, every SVG
// and table well-formed, and each chart's ID its card's id.
func TestCardsRender(t *testing.T) {
	n := 0
	allCards(t, func(p *pageSite, c *cardSite) {
		n++
		for _, f := range frames() {
			body, chart, err := render(c, f)
			if err != nil {
				t.Errorf("%s/%s at %v: %v", p.Slug, c.ID, f.Now, err)
				continue
			}
			checkMarkup(t, p.Slug+"/"+c.ID, string(body), 1)
			if chart != nil && chart.ID != c.ID {
				t.Errorf("%s/%s: chart ID %q", p.Slug, c.ID, chart.ID)
			}
		}
	})
	if n < len(pages)+14 {
		t.Errorf("only %d cards", n)
	}
}

// TestDetails selects every Select card's first row and checks the
// detail: drawn, well-formed, with its func's name as its ID.
func TestDetails(t *testing.T) {
	allCards(t, func(p *pageSite, c *cardSite) {
		if !c.has(Select) {
			return
		}
		key, ky := firstKey(t, c)
		d := c.Detail(sample, hx.Selection{Chart: c.ID, X: key, Y: ky})
		if d == nil {
			t.Errorf("%s: selecting its first row %q draws no detail", c.ID, key)
			return
		}
		if want := kebab(funcName(c.Detail)); d.ID != want {
			t.Errorf("%s: detail ID %q, want %q", c.ID, d.ID, want)
		}
		svg, err := d.Render()
		if err != nil {
			t.Fatal(err)
		}
		checkMarkup(t, c.ID+" detail", string(svg), 1)
		for _, bad := range []string{"", "junk", "2099-01-01T00:00:00Z", "<script>"} {
			if d := c.Detail(sample, hx.Selection{Chart: c.ID, X: bad, Y: ky}); d != nil {
				t.Errorf("%s: hp-x %q draws a detail", c.ID, bad)
			}
		}
	})
}

// firstKey returns the key of the first row of a card's chart at sample,
// and its second key, "" for none (spec/spec.md §3.5).
func firstKey(t *testing.T, c *cardSite) (k, ky string) {
	t.Helper()
	svg, err := c.Chart(sample).Render()
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)<metadata class="hp-tips">(.*?)</metadata>`).FindSubmatch(svg)
	if m == nil {
		t.Fatalf("%s: no hover metadata", c.ID)
	}
	var tips struct {
		Rows []struct {
			K  string `json:"k"`
			KY string `json:"ky"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(m[1], &tips); err != nil || len(tips.Rows) == 0 {
		t.Fatalf("%s: metadata %v, %d rows", c.ID, err, len(tips.Rows))
	}
	return tips.Rows[0].K, tips.Rows[0].KY
}

// TestModeClaims checks every claim a card makes against its chart: the
// client brushes and slides only a time or linear x (spec/spec.md §6.6,
// §6.8.3 rule 1), slides only an hp-anim chart (rule 2), and only svg.hp
// is a chart (§6.4).
func TestModeClaims(t *testing.T) {
	allCards(t, func(p *pageSite, c *cardSite) {
		if c.Sparks != nil {
			if c.has(Slide) || c.has(Select) || c.has(Brush) {
				t.Errorf("%s: sparklines claim a chart's gesture", c.ID)
			}
			return
		}
		svg, err := c.Chart(sample).Render()
		if err != nil {
			t.Fatal(err)
		}
		root := regexp.MustCompile(`^<svg[^>]*>`).FindString(string(svg))
		kind := regexp.MustCompile(`data-hp-x="([a-z]+)`).FindStringSubmatch(root)
		if c.has(Brush) || c.has(Slide) {
			if len(kind) < 2 || (kind[1] != "time" && kind[1] != "linear") {
				t.Errorf("%s/%s: brush or slide on x %v", p.Slug, c.ID, kind)
			}
		}
		if c.has(Slide) && !strings.Contains(root, `class="hp hp-anim"`) {
			t.Errorf("%s/%s: slides without hp-anim: %s", p.Slug, c.ID, root)
		}
	})
}

// TestCheckModes checks that the framework refuses what it cannot wire.
func TestCheckModes(t *testing.T) {
	chart := func(Frame) *plot.Chart { return nil }
	sparks := func(Frame) []plot.Sparkline { return nil }
	det := func(Frame, hx.Selection) *plot.Chart { return nil }
	for _, tt := range []struct {
		card Card
		ok   bool
	}{
		{Card{Modes: []Mode{Static}, Chart: chart}, true},
		{Card{Modes: []Mode{Slide, Select}, Chart: chart, Detail: det}, true},
		{Card{Modes: []Mode{Poll, AutosizeBoth}, Chart: chart}, true},
		{Card{Modes: []Mode{Static, Brush, Select}, Chart: chart, Detail: det}, true},
		{Card{Modes: []Mode{Poll, Autosize}, Sparks: sparks}, true},
		{Card{Modes: []Mode{Select}, Chart: chart, Detail: det}, false}, // no data mode
		{Card{Modes: []Mode{Static, Poll}, Chart: chart}, false},
		{Card{Modes: []Mode{Static, Select}, Chart: chart}, false}, // no Detail
		{Card{Modes: []Mode{Static}, Chart: chart, Detail: det}, false},
		{Card{Modes: []Mode{Static, Brush}, Sparks: sparks}, false},
		{Card{Modes: []Mode{Slide}, Sparks: sparks}, false},
		{Card{Modes: []Mode{Poll, Brush}, Chart: chart}, false},
		{Card{Modes: []Mode{Static, Brush, Autosize}, Chart: chart}, false},
		{Card{Modes: []Mode{Static, Autosize, AutosizeBoth}, Chart: chart}, false},
		{Card{Modes: []Mode{Slide, AutosizeBoth}, Chart: chart}, false},
	} {
		c := &cardSite{Card: tt.card}
		for _, m := range tt.card.Modes {
			c.modes[m] = true
		}
		if err := checkModes(c); (err == nil) != tt.ok {
			t.Errorf("%v: error %v, want ok %v", tt.card.Modes, err, tt.ok)
		}
	}
}

// TestBuildRefuses checks that build refuses a broken page, and for the
// reason the case is about: most cases are also uncovered pages, which
// build refuses last.
func TestBuildRefuses(t *testing.T) {
	good := linePage.Sections[0].Cards[0]
	one := func(cards ...Card) []Section { return []Section{{Title: "A", Cards: cards}} }
	for _, tt := range []struct {
		name, want string
		p          Page
	}{
		{"bad slug", "the slug must be", Page{Slug: "Line", File: "line.go"}},
		{"missing file", "nope.go", Page{Slug: "x", File: "nope.go"}},
		{"foreign func", "not declared in area.go", Page{Slug: "x", File: "area.go", Sections: one(good)}},
		{"gap and card", "a card shows that mode", Page{Slug: "x", File: "line.go", Sections: one(good), Gaps: []Gap{{Static, "no"}}}},
		{"gap twice", "listed twice", Page{Slug: "x", File: "line.go", Gaps: []Gap{{Brush, "a"}, {Brush, "b"}}}},
		{"gap no reason", "needs a mode and a reason", Page{Slug: "x", File: "line.go", Gaps: []Gap{{Brush, ""}}}},
		{"card twice", "is taken", Page{Slug: "x", File: "line.go", Sections: one(good, good)}},
		{"bad mode", "unknown or listed twice", Page{Slug: "x", File: "line.go", Sections: one(Card{Modes: []Mode{Static, 99}, Chart: lineGaps})}},
		{"chart and sparks", "exactly one of Chart and Sparks", Page{Slug: "x", File: "line.go", Sections: one(
			Card{Modes: []Mode{Static}, Chart: lineGaps, Sparks: compactSparklines},
		)}},
		// Two panels would draw two svgs with the id line-select-panel.
		{"detail twice", "the id line-select-panel is taken", Page{Slug: "x", File: "line.go", Sections: one(
			Card{Modes: []Mode{Static, Select}, Chart: lineSelect, Detail: lineSelectPanel},
			Card{Modes: []Mode{Static, Select}, Chart: lineGaps, Detail: lineSelectPanel},
		)}},
		// lineCategorical has a band x: the client cannot brush it.
		{"brush on band", "need a time or linear x", Page{Slug: "x", File: "line.go", Sections: one(
			Card{Modes: []Mode{Static, Brush}, Chart: lineCategorical},
		)}},
		// lineGaps is not animated: it would snap, not slide.
		{"slide without anim", "a slide needs Chart.Animate", Page{Slug: "x", File: "line.go", Sections: one(
			Card{Modes: []Mode{Slide}, Chart: lineGaps},
		)}},
		// Every matrix cell is a check mark or a reason.
		{"uncovered", "mode slide: neither a card nor a Gap", Page{Slug: "x", File: "line.go", Sections: one(good)}},
	} {
		if _, err := build([]*Page{&tt.p}, sources); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: build said %v, want an error with %q", tt.name, err, tt.want)
		}
	}
	if _, err := build([]*Page{&linePage, &linePage}, sources); err == nil {
		t.Error("build accepted the same slug twice")
	}
}

// TestShownCodeIsTheCalledFunc checks the gallery's promise: each code
// block of a card is the source of a func the card calls, a whole func
// declaration with its doc comment, and its highlighted HTML reads back
// as that source.
func TestShownCodeIsTheCalledFunc(t *testing.T) {
	allCards(t, func(p *pageSite, c *cardSite) {
		var fn any = c.Chart
		if c.Sparks != nil {
			fn = c.Sparks
		}
		want := []string{funcName(fn)}
		if c.Detail != nil {
			want = append(want, funcName(c.Detail))
		}
		if len(c.code) != len(want) {
			t.Fatalf("%s: %d code blocks, want %d", c.ID, len(c.code), len(want))
		}
		for i, ref := range c.code {
			if ref.Func != want[i] || ref.File != p.File {
				t.Errorf("%s: shows %s of %s, calls %s of %s", c.ID, ref.Func, ref.File, want[i], p.File)
			}
			f, err := parser.ParseFile(token.NewFileSet(), "", "package main\n\n"+ref.Source, parser.ParseComments)
			if err != nil || len(f.Decls) != 1 {
				t.Errorf("%s: source of %s does not parse as one declaration: %v", c.ID, ref.Func, err)
				continue
			}
			fd, ok := f.Decls[0].(*ast.FuncDecl)
			if !ok || fd.Name.Name != ref.Func || fd.Doc == nil {
				t.Errorf("%s: source is not func %s with a doc comment", c.ID, ref.Func)
			}
			if got := html.UnescapeString(stripTags(string(ref.Code))); got != ref.Source {
				t.Errorf("%s: highlighted %s reads back as\n%s", c.ID, ref.Func, got)
			}
		}
	})
}

// TestEveryChartFuncIsACard keeps each page file and its cards in step:
// every func that returns a chart or sparklines is called by exactly one
// card of its page (as Chart, Sparks or Detail).
func TestEveryChartFuncIsACard(t *testing.T) {
	for _, p := range mustSite(t).pages {
		used := map[string]int{}
		for _, c := range p.cards {
			for _, ref := range c.code {
				used[ref.Func]++
			}
		}
		src, err := fs.ReadFile(sources, p.File)
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, p.File, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Type.Results == nil || len(fd.Type.Results.List) != 1 {
				continue
			}
			var b bytes.Buffer
			if err := printer.Fprint(&b, fset, fd.Type.Results.List[0].Type); err != nil {
				t.Fatal(err)
			}
			if typ := b.String(); typ != "*plot.Chart" && typ != "[]plot.Sparkline" {
				continue
			}
			if used[fd.Name.Name] != 1 {
				t.Errorf("%s: %s returns %s and is on the page %d times, want once", p.File, fd.Name.Name, b.String(), used[fd.Name.Name])
			}
		}
		rest := "\n" + html.UnescapeString(stripTags(string(p.rest)))
		for name := range used {
			if strings.Contains(rest, "\nfunc "+name+"(") {
				t.Errorf("%s: %s is a card's func and also under the rest of the file", p.File, name)
			}
		}
	}
}

// TestSourcesFitTheCodePanel keeps every line of code a card shows, and
// of data.go, within 88 columns (a tab counts 4): the width app.css gives
// the code beside a chart, so no card's code needs scrolling sideways. A
// page's registration (its Page value) may be wider; it shows below the
// cards.
func TestSourcesFitTheCodePanel(t *testing.T) {
	fit := func(where, code string) {
		for i, line := range strings.Split(code, "\n") {
			if n := len([]rune(strings.ReplaceAll(line, "\t", "    "))); n > 88 {
				t.Errorf("%s, line %d, is %d columns wide, more than 88", where, i+1, n)
			}
		}
	}
	data, err := fs.ReadFile(sources, "data.go")
	if err != nil {
		t.Fatal(err)
	}
	fit("data.go", string(data))
	allCards(t, func(_ *pageSite, c *cardSite) {
		for _, ref := range c.code {
			fit(ref.File+": "+ref.Func, ref.Source)
		}
	})
	for _, p := range pages {
		if _, err := fs.Stat(sources, p.File); err != nil {
			t.Errorf("%s is not embedded (source.go)", p.File)
		}
	}
}

// TestPages loads every page in every theme, and with hostile query
// values: status, CSP header, markup rules, every card, data-theme, the
// current links and the htmx tags.
func TestPages(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	site := mustSite(t)
	paths := []string{"/"}
	for _, p := range site.pages {
		paths = append(paths, "/"+p.Slug)
	}
	for _, path := range paths {
		for _, tt := range []struct {
			query, scheme, stylesheet string
			current                   []string
		}{
			{"", "", "static/hx-plot.css", []string{"System", "Default"}},
			{"?theme=light", "light", "static/hx-plot.css", []string{"Light", "Default"}},
			{"?theme=dark&palette=trace", "dark", "static/trace.css", []string{"Dark", "Trace"}},
			{"?palette=trace", "", "static/trace.css", []string{"System", "Trace"}},
			{"?theme=%22%3E%3Cscript%3E&palette=%3Cb%3E", "", "static/hx-plot.css", []string{"System", "Default"}}, // untrusted: dropped
			{"?theme=DARK", "", "static/hx-plot.css", []string{"System", "Default"}},
		} {
			target := path + tt.query
			w := get(t, h, target, nil)
			if w.Code != http.StatusOK {
				t.Fatalf("%s: status %d", target, w.Code)
			}
			if csp := w.Header().Get("Content-Security-Policy"); csp != contentSecurityPolicy {
				t.Errorf("%s: CSP %q", target, csp)
			}
			if ct := w.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
				t.Errorf("%s: Content-Type %q", target, ct)
			}
			body := w.Body.String()
			checkMarkup(t, target, body, 0)
			root := regexp.MustCompile(`<html[^>]*>`).FindString(body)
			if want := `<html lang="en"` + map[bool]string{true: ` data-theme="` + tt.scheme + `"`}[tt.scheme != ""] + `>`; root != want {
				t.Errorf("%s: root %s, want %s", target, root, want)
			}
			if !strings.Contains(body, `<link rel="stylesheet" href="`+tt.stylesheet+`">`) {
				t.Errorf("%s: lacks the stylesheet %s", target, tt.stylesheet)
			}
			for _, label := range tt.current {
				if !regexp.MustCompile(`aria-current="true">` + label + `<`).MatchString(body) {
					t.Errorf("%s: %s is not marked current", target, label)
				}
			}
			if strings.Count(body, `aria-current="page"`) != 1 {
				t.Errorf("%s: %d current pages in the navigation", target, strings.Count(body, `aria-current="page"`))
			}
			for _, want := range []string{
				`<script src="https://cdn.jsdelivr.net/npm/htmx.org@4.0.2/dist/htmx.min.js" integrity="sha384-6NzMyCdh08UZ4b4M17SJJKQLdDijx4z2IqqKLKD0Q/PzCFQLpFuk3konY0WgqbTy" crossorigin="anonymous"></script>`,
				`<script defer src="static/hx-plot.js"></script>`,
				`<script defer src="static/hx-plot-brush.js"></script>`,
				`<meta name="htmx-config" content='{"noSwap":[204,304,"4xx","5xx"]}'>`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("%s: lacks %s", target, want)
				}
			}
		}
	}
	for _, p := range site.pages {
		body := get(t, h, "/"+p.Slug, nil).Body.String()
		checkCards(t, p.Slug, body, p)
		for _, c := range p.cards {
			if !strings.Contains(body, "Supports</span>") {
				t.Errorf("%s: no supports line", c.ID)
			}
		}
	}
}

// TestMatrix checks the index's chart-type × mode matrix: a row per
// page, a cell per mode; each check mark links to the first card that
// shows the mode and resolves to it; each dash carries the page's reason.
func TestMatrix(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	body := get(t, h, "/", nil).Body.String()
	rows := regexp.MustCompile(`(?s)<tr><th scope="row"><a href="([^"]*)">([^<]*)</a></th>(.*?)</tr>`).FindAllStringSubmatch(body, -1)
	site := mustSite(t)
	if len(rows) != len(site.pages) {
		t.Fatalf("%d matrix rows, want %d", len(rows), len(site.pages))
	}
	cellRE := regexp.MustCompile(`<td class="(yes|gap)">(.*?)</td>`)
	for i, p := range site.pages {
		row := rows[i]
		if row[1] != p.Slug || row[2] != p.Title {
			t.Errorf("row %d: %s %s, want %s %s", i, row[1], row[2], p.Slug, p.Title)
		}
		cells := cellRE.FindAllStringSubmatch(row[3], -1)
		if len(cells) != len(modes) {
			t.Fatalf("%s: %d cells, want %d", p.Slug, len(cells), len(modes))
		}
		for j, m := range modes {
			state, cell := cells[j][1], cells[j][2]
			switch c := p.first(m); {
			case c != nil:
				href := p.Slug + "#ex-" + c.ID
				if state != "yes" || !strings.Contains(cell, `href="`+href+`"`) {
					t.Errorf("%s %v: cell %s %q, want a link to %s", p.Slug, m, state, cell, href)
				}
				// The link resolves: the page has the card.
				if page := get(t, h, "/"+p.Slug, nil).Body.String(); !strings.Contains(page, `id="ex-`+c.ID+`"`) {
					t.Errorf("%s %v: %s has no card %s", p.Slug, m, p.Slug, c.ID)
				}
			case p.gap(m) != "":
				// The cell gives the first sentence and links to the
				// page, which gives the whole reason.
				short := lead(p.gap(m))
				if state != "gap" || !strings.Contains(cell, `href="`+p.Slug+`#gaps"`) ||
					!strings.Contains(cell, ">"+html.EscapeString(short)+"<") || len(short) > 80 {
					t.Errorf("%s %v: cell %s %q, want a link to #gaps with %q, at most 80 bytes", p.Slug, m, state, cell, short)
				}
				page := get(t, h, "/"+p.Slug, nil).Body.String()
				if !strings.Contains(page, `id="gaps"`) || !strings.Contains(page, html.EscapeString(p.gap(m))) {
					t.Errorf("%s %v: the page does not give the whole reason under #gaps", p.Slug, m)
				}
			default:
				t.Errorf("%s %v: neither a card nor a gap; build should have refused it", p.Slug, m)
			}
		}
	}
	// The line page is the model: every mode is a card.
	for _, m := range modes {
		if mustSite(t).pages[0].first(m) == nil {
			t.Errorf("line: no card for %v", m)
		}
	}
}

// TestFragments requests every card's fragment endpoints: each answers
// as its modes say, with well-formed charts, and unknown cards and modes
// a card lacks are 404s.
func TestFragments(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	allCards(t, func(p *pageSite, c *cardSite) {
		base := "/" + p.Slug
		w := get(t, h, base+"/chart/"+c.ID, htmxRequest)
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
			t.Errorf("%s: chart: %d %q", c.ID, w.Code, w.Header().Get("Content-Type"))
		}
		checkMarkup(t, c.ID, w.Body.String(), 1)
		for _, tt := range []struct {
			path string
			mode Mode
		}{{"/live/", Slide}, {"/detail/", Select}} {
			w := get(t, h, base+tt.path+c.ID, htmxRequest)
			if want := map[bool]int{true: http.StatusOK, false: http.StatusNotFound}[c.has(tt.mode)]; w.Code != want {
				t.Errorf("%s%s: status %d, want %d", tt.path, c.ID, w.Code, want)
			}
		}
		if !c.has(Slide) {
			if w := get(t, h, base+"/stream/"+c.ID, nil); w.Code != http.StatusNotFound {
				t.Errorf("stream of %s: status %d, want 404", c.ID, w.Code)
			}
		}
	})
	for _, path := range []string{"/line/chart/nope", "/line/chart/", "/nope", "/line/", "/area/chart/line-gaps"} {
		if w := get(t, h, path, nil); w.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, w.Code)
		}
	}
}

func TestAssets(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for path, ct := range map[string]string{
		"/static/hx-plot.js":       "text/javascript; charset=utf-8",
		"/static/hx-plot-brush.js": "text/javascript; charset=utf-8",
		"/static/hx-plot.css":      "text/css; charset=utf-8",
		"/static/trace.css":        "text/css; charset=utf-8",
		"/static/app.css":          "text/css; charset=utf-8",
	} {
		if w := get(t, h, path, nil); w.Code != http.StatusOK || w.Header().Get("Content-Type") != ct {
			t.Errorf("%s: %d %q", path, w.Code, w.Header().Get("Content-Type"))
		}
	}
}

// TestDeterministic renders every page twice from separate builds.
func TestDeterministic(t *testing.T) {
	for _, path := range []string{"/", "/line", "/compact"} {
		now := epoch
		a := get(t, testServer(t, &now), path, nil).Body.String()
		b := get(t, testServer(t, &now), path, nil).Body.String()
		if a != b {
			t.Errorf("%s: two builds render different pages", path)
		}
	}
}

// TestExport checks the -out files: a page per page, scheme and palette
// whose links name each other's files (and anchors those files have),
// relative URLs only, the CSP as a <meta>, no htmx, the assets byte for
// byte, the same bytes from two runs with the same -now and -utc, and
// other bytes a second later.
func TestExport(t *testing.T) {
	const at = "2026-03-03T14:20:30.5Z" // mid-second, so a run cannot straddle one
	files := exportFiles(t, at)
	assets := map[string]string{
		"static/hx-plot.js":  string(client.JS()),
		"static/hx-plot.css": plot.Stylesheet(),
		"static/trace.css":   plot.TraceTheme().CSS(),
		"static/app.css":     appCSS,
	}
	for name, want := range assets {
		if files[name] != want {
			t.Errorf("%s differs from what the server serves", name)
		}
	}
	site := mustSite(t)
	slugs := []string{""}
	for _, p := range site.pages {
		slugs = append(slugs, p.Slug)
	}
	if want := len(assets) + len(slugs)*len(schemes)*len(palettes); len(files) != want {
		t.Errorf("wrote %d files, want %d", len(files), want)
	}
	ref := regexp.MustCompile(`\s(?:href|src)="([^"]*)"`)
	for _, slug := range slugs {
		for _, pal := range palettes {
			for _, sc := range schemes {
				name := exportHref(slug, theme{sc.value, pal.value})
				body, ok := files[name]
				if !ok {
					t.Errorf("no %s", name)
					continue
				}
				checkMarkup(t, name, body, 0)
				if !strings.Contains(body, `<meta http-equiv="Content-Security-Policy" content="`+html.EscapeString(exportPolicy)+`">`) {
					t.Errorf("%s lacks the CSP meta", name)
				}
				for _, bad := range []string{"htmx.org", "htmx-config", " hx-get=", " hx-sse:", " hx-ptag=", " hx-plot:", " hx-trigger="} {
					if strings.Contains(body, bad) {
						t.Errorf("%s holds %q: the export loads no htmx", name, bad)
					}
				}
				for _, m := range ref.FindAllStringSubmatch(body, -1) {
					u := html.UnescapeString(m[1])
					if u == "data:," || strings.HasPrefix(u, "https://") {
						continue
					}
					file, frag, _ := strings.Cut(u, "#")
					if file == "" {
						file = name
					}
					target, ok := files[file]
					if !ok || strings.HasPrefix(u, "/") {
						t.Errorf("%s links to %s, which the export lacks", name, u)
						continue
					}
					if frag != "" && !strings.Contains(target, ` id="`+frag+`"`) {
						t.Errorf("%s links to %s, whose file has no id %s", name, u, frag)
					}
				}
			}
		}
	}
	line := files["line.html"]
	for _, want := range []string{"Live when served", `data-hp-x="time 1772547570000 1772547630000"`} {
		if !strings.Contains(line, want) {
			t.Errorf("line.html lacks %s", want)
		}
	}
	if again := exportFiles(t, at); !maps.Equal(files, again) {
		t.Error("two exports with the same -now differ")
	}
	if later := exportFiles(t, "2026-03-03T14:20:31.5Z"); later["line.html"] == files["line.html"] {
		t.Error("an export a second later draws the same live frames")
	}
}

// exportFiles runs the export with -now start and -utc into a new
// directory and returns its files by slash-separated path.
func exportFiles(t *testing.T, start string) map[string]string {
	t.Helper()
	// The site is built before the clock starts: the clock runs at wall
	// speed from start, and building it under -race can take more than the
	// second that would move the live cards' windows.
	s := mustSite(t)
	dir := t.TempDir()
	now, loc, err := clock(time.Now, start, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := export(dir, s, now, loc); err != nil {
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

// TestUTCFlag checks that -utc draws the same pages whatever zone -now is
// written in.
func TestUTCFlag(t *testing.T) {
	page := func(start, path string) string {
		now, loc, err := clock(func() time.Time { return epoch }, start, 1, true)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		newServer(mustSite(t), now, loc, time.Second).routes().ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		return w.Body.String()
	}
	for _, path := range []string{"/", "/line"} {
		want := page(epoch.Format(time.RFC3339), path)
		for _, zone := range []*time.Location{time.FixedZone("", 9*3600), time.FixedZone("", -5*3600)} {
			if start := epoch.In(zone).Format(time.RFC3339); page(start, path) != want {
				t.Errorf("%s with -now %s -utc differs from the one at %v", path, start, epoch)
			}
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

// TestRunEndsStreams checks that Ctrl-C ends the server with a stream
// open: run's BaseContext cancels the stream's request.
func TestRunEndsStreams(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0") // find a free port
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	ctx, cancel := context.WithCancel(t.Context())
	errc := make(chan error, 1)
	now := epoch
	go func() { errc <- run(ctx, addr, testServer(t, &now)) }()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/line/stream/line-stream", nil)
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

// TestDisplayAddr checks that the logged URL opens in a browser: a
// wildcard listen address such as -addr :9000 logs as localhost.
func TestDisplayAddr(t *testing.T) {
	for _, tc := range []struct {
		addr net.Addr
		want string
	}{
		{&net.TCPAddr{IP: net.IPv6unspecified, Port: 9000}, "localhost:9000"},
		{&net.TCPAddr{IP: net.IPv4zero, Port: 9000}, "localhost:9000"},
		{&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080}, "127.0.0.1:8080"},
	} {
		if got := displayAddr(tc.addr); got != tc.want {
			t.Errorf("displayAddr(%v) = %q, want %q", tc.addr, got, tc.want)
		}
	}
}

// TestExamplePaths checks that every examples/... path the README and the
// package comment mention exists.
func TestExamplePaths(t *testing.T) {
	mention := regexp.MustCompile(`examples/[A-Za-z0-9_./-]*[A-Za-z0-9]`)
	for _, name := range []string{"README.md", "main.go"} {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range mention.FindAllString(string(b), -1) {
			if _, err := os.Stat(filepath.Join("..", "..", filepath.FromSlash(p))); err != nil {
				t.Errorf("%s mentions %s, which does not exist", name, p)
			}
		}
	}
}

func TestHighlight(t *testing.T) {
	tests := []struct{ in, want string }{
		{"x := 1", `x := <span class="tok-n">1</span>`},
		{`return "<b>&"`, `<span class="tok-k">return</span> <span class="tok-s">&#34;&lt;b&gt;&amp;&#34;</span>`},
		{"// a < b\nfunc f() {}", `<span class="tok-c">// a &lt; b</span>` + "\n" + `<span class="tok-k">func</span> f() {}`},
		{"", ""},
	}
	for _, tt := range tests {
		if got := string(highlight(tt.in)); got != tt.want {
			t.Errorf("highlight(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{"lineGaps": "line-gaps", "lineLinearX": "line-linear-x", "rules": "rules"} {
		if got := kebab(in); got != want {
			t.Errorf("kebab(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"Static": "static", "Live charts": "live-charts", " A/B 2 ": "a-b-2"} {
		if got := slug(in); got != want {
			t.Errorf("slug(%q) = %q, want %q", in, got, want)
		}
	}
	for _, m := range modes {
		if m.String() == "" || strings.HasPrefix(m.String(), "mode(") {
			t.Errorf("mode %d has no name", int(m))
		}
	}
	if Mode(99).String() != "mode(99)" {
		t.Errorf("Mode(99) = %q", Mode(99).String())
	}
}

// TestDataHelpers checks the live window and the zoom helpers.
func TestDataHelpers(t *testing.T) {
	ts := window(epoch, time.Minute, time.Second)
	if len(ts) != 62 || !ts[61].Equal(epoch.Truncate(time.Second)) || !ts[0].Equal(epoch.Truncate(time.Second).Add(-61*time.Second)) {
		t.Errorf("window: %d instants from %v to %v", len(ts), ts[0], ts[len(ts)-1])
	}
	// The same instant in another frame has the same value.
	a, b := liveWave("x", ts[1:3], time.Second, 100, 10), liveWave("x", window(epoch.Add(time.Second), time.Minute, time.Second)[0:2], time.Second, 100, 10)
	if a[0] != b[0] || a[1] != b[1] {
		t.Errorf("liveWave: %v and %v for the same instants", a, b)
	}
	lo, hi := start, start.Add(48*time.Hour)
	zt := func(t0, t1 time.Time) Zoom { return Zoom{t0: t0, t1: t1, kind: "time"} }
	for _, tt := range []struct {
		z        Zoom
		from, to time.Time
	}{
		{Zoom{}, lo, hi},
		{zt(lo.Add(time.Hour), lo.Add(20*time.Hour)), lo.Add(time.Hour), lo.Add(20 * time.Hour)},
		{zt(lo.Add(-time.Hour), lo.Add(20*time.Hour)), lo, lo.Add(20 * time.Hour)}, // clipped
		{ // widened around its middle
			zt(lo.Add(10*time.Hour), lo.Add(10*time.Hour+time.Minute)),
			lo.Add(7*time.Hour + 30*time.Second), lo.Add(13*time.Hour + 30*time.Second),
		},
		{zt(hi.Add(-time.Minute), hi), hi.Add(-6 * time.Hour), hi}, // widened, at the end
		{zt(hi.Add(time.Hour), hi.Add(2*time.Hour)), lo, hi},       // outside: the whole range
	} {
		from, to := zoomTimes(tt.z, lo, hi, 6*time.Hour)
		if !from.Equal(tt.from) || !to.Equal(tt.to) {
			t.Errorf("zoomTimes(%v) = %v, %v; want %v, %v", tt.z, from, to, tt.from, tt.to)
		}
	}
	xs := hours(10)
	if i, j := between(xs, xs[3], xs[5]); i != 2 || j != 7 {
		t.Errorf("between = %d, %d; want 2, 7", i, j)
	}
	if i, j := between(xs, xs[0], xs[9]); i != 0 || j != 10 {
		t.Errorf("between the ends = %d, %d; want 0, 10", i, j)
	}
}

// ---- Markup checks -------------------------------------------------------

var (
	svgRE    = regexp.MustCompile(`(?s)<svg\b.*?</svg>`)
	tagRE    = regexp.MustCompile(`<[a-zA-Z][^>]*>`)
	attrRE   = regexp.MustCompile(`\s([^\s=/>"']+)(?:\s*=\s*("[^"]*"|'[^']*'|[^\s>"']+))?`)
	scriptRE = regexp.MustCompile(`<script\b[^>]*>`)
	anyTagRE = regexp.MustCompile(`<[^>]*>`)
)

// checkMarkup checks a page or fragment: at least minSVGs <svg>, each
// well-formed XML, ids unique, and no style or on* attribute, <style>
// element or inline script, which the CSP would block anyway.
func checkMarkup(t *testing.T, where, body string, minSVGs int) {
	t.Helper()
	svgs := svgRE.FindAllString(body, -1)
	if len(svgs) < minSVGs {
		t.Errorf("%s: %d <svg> elements, want at least %d", where, len(svgs), minSVGs)
	}
	for _, s := range svgs {
		wellFormed(t, where, s)
	}
	seen := map[string]bool{}
	for _, tag := range tagRE.FindAllString(body, -1) {
		for _, a := range attrRE.FindAllStringSubmatch(tag, -1) {
			name, value := strings.ToLower(a[1]), strings.Trim(a[2], `"'`)
			if name == "style" || strings.HasPrefix(name, "on") || strings.HasPrefix(name, "hx-on") {
				t.Errorf("%s: forbidden attribute %s in %.120s", where, name, tag)
			}
			if name == "id" {
				if seen[value] {
					t.Errorf("%s: duplicate id %q", where, value)
				}
				seen[value] = true
			}
		}
	}
	for _, s := range scriptRE.FindAllString(body, -1) {
		if !strings.Contains(s, " src=") {
			t.Errorf("%s: inline script %s", where, s)
		}
	}
	if strings.Contains(body, "<style") {
		t.Errorf("%s: has a <style> element", where)
	}
}

// checkCards checks that a page holds every card of p, its chart and
// table.
func checkCards(t *testing.T, where, body string, p *pageSite) {
	t.Helper()
	for _, c := range p.cards {
		want := []string{`id="ex-` + c.ID + `"`, `id="` + c.ID + `-body"`}
		if c.Chart != nil {
			want = append(want, `id="`+c.ID+`"`, `id="`+c.ID+`-table"`)
		}
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Errorf("%s: lacks %s", where, w)
			}
		}
	}
}

func wellFormed(t *testing.T, where, markup string) {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(markup))
	for {
		_, err := d.Token()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			t.Errorf("%s: not well-formed: %v", where, err)
			return
		}
	}
}

func stripTags(s string) string { return anyTagRE.ReplaceAllString(s, "") }

// ---- Helpers for the page test files --------------------------------------
//
// Every page's tests share package main: a page test file declares only
// Test<Page>… funcs and names prefixed with its page, and uses these.

// tickingServer moves one second on per clock read, so every stream tick
// is a new frame.
func tickingServer(t *testing.T) http.Handler {
	t.Helper()
	var n atomic.Int64
	return newServer(mustSite(t), func() time.Time {
		return epoch.Add(time.Duration(n.Add(1)) * time.Second)
	}, time.UTC, 5*time.Millisecond).routes()
}

// message is one server-sent event.
type message struct{ id, retry, data string }

// openStream opens an event stream on srv as hx-sse does.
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

// noFlush hides the recorder's Flush, so hx.NewStream cannot stream.
type noFlush struct{ http.ResponseWriter }

// poll is a request as htmx and the ptag extension send it.
func poll(tag string) http.Header {
	h := http.Header{"Hx-Request": {"true"}, "Hx-Request-Type": {"partial"}}
	if tag != "" {
		h.Set("HX-PTag", tag)
	}
	return h
}

// xDomainRE reads a time x domain (spec/spec.md §4.2) in epoch ms.
var xDomainRE = regexp.MustCompile(`data-hp-x="time (\d+) (\d+)"`)

// query builds a target with parameters.
func query(path string, kv ...string) string {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	return path + "?" + v.Encode()
}

// testPage is what each page's own test file runs first: the page is
// registered, builds, and renders in every theme with every card.
func testPage(t *testing.T, p *Page) {
	t.Helper()
	found := false
	for _, q := range pages {
		found = found || q == p
	}
	if !found {
		t.Fatalf("%s is not in pages (variants.go)", p.Slug)
	}
	s, err := build([]*Page{p}, sources)
	if err != nil {
		t.Fatal(err)
	}
	now := epoch
	h := newServer(s, func() time.Time { return now }, time.UTC, 5*time.Millisecond).routes()
	for _, q := range []string{"", "?theme=dark", "?palette=trace&theme=light"} {
		w := get(t, h, "/"+p.Slug+q, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("/%s%s: status %d", p.Slug, q, w.Code)
		}
		checkMarkup(t, p.Slug+q, w.Body.String(), 1)
		checkCards(t, p.Slug+q, w.Body.String(), s.pages[0])
	}
}
