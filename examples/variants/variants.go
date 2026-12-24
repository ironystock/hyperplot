// The variants' framework: what a card and a page are, the one list of
// pages, and build, which checks every card once at startup and finds the
// source of each func it calls. A page file (line.go, area.go, …)
// declares one Page value; pages below lists them, and nothing else needs
// to change for a page to grow cards.
package main

import (
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// pages is the site, in navigation and matrix order. It is a slice, not
// a map, so every page and the matrix are the same bytes on every run.
var pages = []*Page{
	&linePage, &areaPage, &barPage, &horizontalPage, &histogramPage, &waterfallPage, &boxPage, &candlePage,
	&piePage, &funnelPage, &treemapPage, &bulletPage, &gaugePage, &heatmapPage, &radarPage, &unitsPage,
	&dumbbellPage, &slopePage, &divergingPage, &scatterPage, &annotationsPage, &compactPage,
}

// Mode is one thing a card demonstrates. A card has exactly one data mode
// (Static, Slide or Poll) and any number of the others.
type Mode int

// The modes, in the matrix's column order.
const (
	// Static is fixed data, drawn once.
	Static Mode = iota
	// Slide is a sliding time window streamed over server-sent events:
	// hx.Stream sends a frame a second and hx-plot.js slides the marks
	// (spec/spec.md §6.8.3). The chart needs a time or linear x and
	// Animate.
	Slide
	// Poll is a chart that polls its own URL; hx.Tag and hx.CheckPTag
	// answer an unchanged chart with a bodiless 304 (spec/spec.md §4.5).
	Poll
	// Select opens a detail panel for the selected point: hx.Selected
	// reads hp-chart, hp-x and hp-series (spec/spec.md §5.2).
	Select
	// Brush zooms to the brushed range: hx.Brushed reads hp-x0 and hp-x1
	// (spec/spec.md §5.3). The chart needs a time or linear x.
	Brush
	// Autosize redraws the chart at its box's width (hx-plot:autosize,
	// hx.Size; spec/spec.md §4.6).
	Autosize
	// AutosizeBoth redraws it at its box's width and height
	// (hx-plot:autosize="both"); CSS sets the box's height.
	AutosizeBoth
	// Themed shows the card in the light and dark schemes and the Trace
	// palette: data-theme on <html>, and plot.TraceTheme's stylesheet.
	Themed
)

// modes is every mode, in column order.
var modes = []Mode{Static, Slide, Poll, Select, Brush, Autosize, AutosizeBoth, Themed}

// modeNames are each mode's key, matrix column and supports-line label.
var modeNames = [...]struct{ key, column, label string }{
	Static:       {"static", "Static", "static"},
	Slide:        {"slide", "Slide (SSE)", "live: sliding window over SSE"},
	Poll:         {"poll", "Poll (ptag)", "live: polling with content tags"},
	Select:       {"select", "Select", "select to a detail panel"},
	Brush:        {"brush", "Brush", "brush to zoom"},
	Autosize:     {"autosize", "Autosize", "autosize: width"},
	AutosizeBoth: {"autosize-both", "Autosize both", "autosize: width and height"},
	Themed:       {"themes", "Themes", "themes: light, dark and Trace"},
}

// String returns the mode's key, such as "slide".
func (m Mode) String() string {
	if m < 0 || int(m) >= len(modeNames) {
		return "mode(" + strconv.Itoa(int(m)) + ")"
	}
	return modeNames[m].key
}

// Card is one variant: a chart (or sparklines), the source of the funcs
// that drew it, and the modes it demonstrates. Exactly one of Chart and
// Sparks is set. The card's id is its func's name in kebab case
// (lineGaps is "line-gaps"), and the chart's ID must be that id.
type Card struct {
	// Title heads the card.
	Title string
	// Note says what to look at, in one or two sentences.
	Note string
	// Modes are what the card demonstrates; the framework wires each one
	// (see Mode) and lists them on the card.
	Modes []Mode
	// Chart draws the chart for a frame. Its source is shown on the card.
	Chart func(Frame) *plot.Chart
	// Sparks draws sparklines instead of a chart.
	Sparks func(Frame) []plot.Sparkline
	// Detail draws the detail panel of a Select card for a selection, or
	// returns nil when the selection names no point the chart has. Its
	// source is shown on the card too.
	Detail func(Frame, hx.Selection) *plot.Chart
}

// Section is a group of cards under a heading.
type Section struct {
	// Title heads the section.
	Title string
	// Cards are the section's cards, in page order.
	Cards []Card
}

// Gap is a mode that no card of a page shows, and why: the matrix shows
// the reason's first sentence in that cell, linked to the page, which
// shows all of it.
type Gap struct {
	// Mode is the mode the page lacks.
	Mode Mode
	// Reason says why, citing spec/spec.md where the spec decides it. Its
	// first sentence ("No brush: bars sit on a band axis.") stands alone.
	Reason string
}

// Page is one chart type's page.
type Page struct {
	// Slug is the page's path and export file name: "line" is /line and
	// line.html.
	Slug string
	// Title names the chart type, in the navigation and the matrix.
	Title string
	// Lede introduces the page.
	Lede string
	// File is the source file that declares the page's card funcs; it
	// must be embedded (sources, source.go).
	File string
	// Sections are the page's cards.
	Sections []Section
	// Gaps are the modes no card shows, each with its reason. Every mode
	// is a card or a gap: build refuses a page that leaves one out.
	Gaps []Gap
}

// Frame is what a card's funcs draw from: the instant (read once per
// request, so every card of a page and its first poll agree), the time
// zone, the size the chart's box reported (0 when none: plot's default)
// and a brushed range. A card's funcs must be pure functions of it.
type Frame struct {
	// Now is the clock's time.
	Now time.Time
	// Loc is the time zone to draw times in (-utc).
	Loc *time.Location
	// Width and Height are the box's size from hp-w and hp-h, or 0. Only
	// Autosize, AutosizeBoth and Slide cards get them.
	Width, Height float64
	// Zoom is the brushed range of a Brush card; the zero Zoom is none.
	Zoom Zoom
}

// Zoom is a brushed range, ordered: times on a time axis, numbers on a
// linear one.
type Zoom struct {
	t0, t1 time.Time
	x0, x1 float64
	kind   string // "time", "linear" or "" for none
}

// Times returns the range of a brush on a time axis; ok is false when
// there is none.
func (z Zoom) Times() (t0, t1 time.Time, ok bool) {
	return z.t0, z.t1, z.kind == "time"
}

// Floats returns the range of a brush on a linear axis; ok is false when
// there is none.
func (z Zoom) Floats() (x0, x1 float64, ok bool) {
	return z.x0, z.x1, z.kind == "linear"
}

// ---- Build -------------------------------------------------------------

// site is the pages, checked, with every card's source found.
type site struct {
	pages   []*pageSite
	helpers template.HTML // data.go, highlighted
}

// pageSite is a checked page.
type pageSite struct {
	*Page
	sections []sectionSite
	cards    []*cardSite // in page order
	byID     map[string]*cardSite
	rest     template.HTML // the declarations of File that no card shows
}

type sectionSite struct {
	ID, Title string
	Cards     []*cardSite
}

// cardSite is a checked card.
type cardSite struct {
	Card
	page  *pageSite
	ID    string               // the card's id: its func's name in kebab case
	XKind string               // the x kind of its chart (data-hp-x): "time", "linear", "band" or ""
	modes [len(modeNames)]bool // which modes it has, by Mode
	code  []codeRef            // the source of each func it calls
}

// has reports whether the card demonstrates m.
func (c *cardSite) has(m Mode) bool { return m >= 0 && int(m) < len(c.modes) && c.modes[m] }

// codeRef is the source of one func a card calls.
type codeRef struct {
	File, Func, Source string
	Code               template.HTML // Source, highlighted
}

var (
	slugRE  = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	xKindRE = regexp.MustCompile(`\sdata-hp-x="([a-z]+)`)
)

// sample is the frame build draws every card at once, to check it.
var sample = Frame{Now: time.Date(2026, 3, 3, 14, 20, 30, 0, time.UTC), Loc: time.UTC}

// build checks every page and card, draws each card once, and finds the
// source of each func a card calls in fsys (the embedded sources).
func build(pages []*Page, fsys fs.FS) (*site, error) {
	data, err := fs.ReadFile(fsys, "data.go")
	if err != nil {
		return nil, err
	}
	decls, err := parseDecls("data.go", data)
	if err != nil {
		return nil, err
	}
	var helpers []string
	for _, d := range decls {
		helpers = append(helpers, d.Code)
	}
	s := &site{helpers: highlight(strings.Join(helpers, "\n\n"))}
	slugs := map[string]bool{}
	for _, p := range pages {
		if !slugRE.MatchString(p.Slug) || p.Slug == "static" || p.Slug == "index" || slugs[p.Slug] {
			return nil, fmt.Errorf("page %q: the slug must be unique, lowercase and not static or index", p.Slug)
		}
		slugs[p.Slug] = true
		ps, err := buildPage(p, fsys)
		if err != nil {
			return nil, fmt.Errorf("page %s: %w", p.Slug, err)
		}
		s.pages = append(s.pages, ps)
	}
	return s, nil
}

func buildPage(p *Page, fsys fs.FS) (*pageSite, error) {
	src, err := fs.ReadFile(fsys, p.File)
	if err != nil {
		return nil, err
	}
	decls, err := parseDecls(p.File, src)
	if err != nil {
		return nil, err
	}
	source := map[string]string{}
	for _, d := range decls {
		if d.Name != "" {
			source[d.Name] = d.Code
		}
	}
	ps := &pageSite{Page: p, byID: map[string]*cardSite{}}
	shown := map[string]bool{}
	ids := map[string]bool{}
	for _, sec := range p.Sections {
		view := sectionSite{ID: "sec-" + slug(sec.Title), Title: sec.Title}
		if ids[view.ID] {
			return nil, fmt.Errorf("section %q: two sections have this title", sec.Title)
		}
		ids[view.ID] = true
		for _, card := range sec.Cards {
			c, err := buildCard(card, ps, source)
			if err != nil {
				return nil, err
			}
			for _, ref := range c.code {
				shown[ref.Func] = true
			}
			// Every id page.html derives from the card, and the detail
			// chart's: a detail func named xSelectDetail would draw an svg
			// with the id of its own #x-select-detail panel.
			own := []string{c.ID, "ex-" + c.ID, "ex-" + c.ID + "-heading", c.ID + "-body", c.ID + "-status"}
			if c.Detail != nil {
				own = append(own, c.ID+"-detail", c.ID+"-detail-status", kebab(funcName(c.Detail)))
			}
			for _, id := range own {
				if ids[id] {
					return nil, fmt.Errorf("%s: the id %s is taken", c.code[0].Func, id)
				}
				ids[id] = true
			}
			ps.byID[c.ID] = c
			ps.cards = append(ps.cards, c)
			view.Cards = append(view.Cards, c)
		}
		ps.sections = append(ps.sections, view)
	}
	gaps := map[Mode]bool{}
	for _, g := range p.Gaps {
		switch {
		case g.Reason == "" || int(g.Mode) < 0 || int(g.Mode) >= len(modes):
			return nil, fmt.Errorf("gap %v: needs a mode and a reason", g.Mode)
		case ps.first(g.Mode) != nil:
			return nil, fmt.Errorf("gap %v: a card shows that mode", g.Mode)
		case gaps[g.Mode]:
			return nil, fmt.Errorf("gap %v: listed twice", g.Mode)
		}
		gaps[g.Mode] = true
	}
	// The matrix has a check mark or a reason in every cell.
	for _, m := range modes {
		if !gaps[m] && ps.first(m) == nil {
			return nil, fmt.Errorf("mode %v: neither a card nor a Gap with the reason", m)
		}
	}
	var rest []string
	for _, d := range decls {
		if !shown[d.Name] {
			rest = append(rest, d.Code)
		}
	}
	ps.rest = highlight(strings.Join(rest, "\n\n"))
	return ps, nil
}

func buildCard(card Card, ps *pageSite, source map[string]string) (*cardSite, error) {
	var fn any = card.Chart
	if (card.Chart == nil) == (card.Sparks == nil) {
		return nil, fmt.Errorf("card %q: set exactly one of Chart and Sparks", card.Title)
	}
	if card.Sparks != nil {
		fn = card.Sparks
	}
	c := &cardSite{Card: card, page: ps}
	name := funcName(fn)
	c.ID = kebab(name)
	funcs := []string{name}
	if card.Detail != nil {
		funcs = append(funcs, funcName(card.Detail))
	}
	for _, f := range funcs {
		code, ok := source[f]
		if !ok {
			return nil, fmt.Errorf("%s: not declared in %s", f, ps.File)
		}
		c.code = append(c.code, codeRef{File: ps.File, Func: f, Source: code, Code: highlight(code)})
	}
	for _, m := range card.Modes {
		if int(m) < 0 || int(m) >= len(c.modes) || c.modes[m] {
			return nil, fmt.Errorf("%s: mode %v is unknown or listed twice", name, m)
		}
		c.modes[m] = true
	}
	if err := checkModes(c); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if card.Sparks != nil {
		for _, sp := range card.Sparks(sample) {
			if _, err := sp.Render(); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
		}
		return c, nil
	}
	chart := card.Chart(sample)
	if chart.ID != c.ID {
		return nil, fmt.Errorf("%s: chart ID %q, want %q, the func's name in kebab case", name, chart.ID, c.ID)
	}
	svg, err := chart.Render()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if m := xKindRE.FindSubmatch(svg); m != nil {
		c.XKind = string(m[1])
	}
	// The matrix's claims, checked against what the chart really is: the
	// client brushes and slides only a time or linear x (spec/spec.md
	// §6.6, §6.8.3 rule 1), and slides only an hp-anim chart (rule 2).
	if (c.has(Brush) || c.has(Slide)) && c.XKind != "time" && c.XKind != "linear" {
		return nil, fmt.Errorf("%s: brush and slide need a time or linear x, not %q (spec/spec.md §6.6, §6.8.3)", name, c.XKind)
	}
	if c.has(Slide) && !chart.Animate {
		return nil, fmt.Errorf("%s: a slide needs Chart.Animate (spec/spec.md §6.8.3)", name)
	}
	if card.Detail != nil {
		if d := card.Detail(sample, hx.Selection{}); d != nil {
			return nil, fmt.Errorf("%s: an empty selection must draw no detail", funcs[1])
		}
	}
	return c, nil
}

// errCombo is a combination of modes the framework cannot wire.
var errCombo = errors.New("unsupported combination of modes")

// checkModes checks a card's modes against what the framework wires.
func checkModes(c *cardSite) error {
	data := 0
	for _, m := range []Mode{Static, Slide, Poll} {
		if c.has(m) {
			data++
		}
	}
	switch {
	case data != 1:
		return errors.New("set exactly one of Static, Slide and Poll")
	case c.has(Select) != (c.Detail != nil):
		return errors.New("a Select card needs a Detail func, and only a Select card has one")
	case c.Sparks != nil && (c.has(Slide) || c.has(Select) || c.has(Brush)):
		// spec/spec.md §6.4: only svg.hp is a chart.
		return errors.New("sparklines are svg.hp-spark, not charts: they cannot slide or be selected or brushed")
	case c.has(Brush) && (c.has(Poll) || c.has(Autosize) || c.has(AutosizeBoth)):
		// A poll or a resize would fetch the unzoomed chart; keeping the
		// zoom in the polling element's URL is the brush-zoom recipe's
		// pattern, not wired here.
		return fmt.Errorf("%w: brush with poll or autosize", errCombo)
	case c.has(Autosize) && c.has(AutosizeBoth):
		return fmt.Errorf("%w: Autosize and AutosizeBoth", errCombo)
	case c.has(Slide) && c.has(AutosizeBoth):
		// The stream's container reports its width only (sse-stream).
		return fmt.Errorf("%w: slide with AutosizeBoth", errCombo)
	}
	return nil
}

// first returns the first card of the page that shows m, or nil.
func (ps *pageSite) first(m Mode) *cardSite {
	for _, c := range ps.cards {
		if c.has(m) {
			return c
		}
	}
	return nil
}

// gap returns the page's reason for lacking m, or "".
func (ps *pageSite) gap(m Mode) string {
	for _, g := range ps.Gaps {
		if g.Mode == m {
			return g.Reason
		}
	}
	return ""
}

// slug turns a heading into an id: "Live charts" becomes "live-charts".
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if 'a' <= r && r <= 'z' || '0' <= r && r <= '9' {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
			continue
		}
		dash = true
	}
	return b.String()
}
