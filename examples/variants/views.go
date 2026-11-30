// What page.html renders: the index with its matrix, a chart type's page
// of cards, and the fragments the live endpoints answer with. The server
// and the static export (-out) build the same views; only the links
// (query strings or file names) and the wiring (htmx attributes, or a
// note that a card is live when served) differ.
package main

import (
	"bytes"
	"cmp"
	_ "embed"
	"fmt"
	"html/template"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

var (
	//go:embed page.html
	pageHTML string

	page = template.Must(template.New("page").Parse(pageHTML))
)

// theme is a page's color scheme ("", "light" or "dark"; "" follows the
// reader's system) and palette ("default" or "trace").
type theme struct{ scheme, palette string }

// schemes and palettes are the choices, in the switcher's order.
var (
	schemes  = []struct{ value, label string }{{"", "System"}, {"light", "Light"}, {"dark", "Dark"}}
	palettes = []struct{ value, label string }{{"default", "Default"}, {"trace", "Trace"}}
)

// hrefFunc returns the link to a page ("" is the index) in a theme.
type hrefFunc func(slug string, t theme) string

// serverHref links with query strings: relative, so "line" from /line or /
// is /line, and "./" is the index.
func serverHref(slug string, t theme) string {
	path := cmp.Or(slug, "./")
	q := url.Values{}
	if t.scheme != "" {
		q.Set("theme", t.scheme)
	}
	if t.palette == "trace" {
		q.Set("palette", "trace")
	}
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	return path
}

// exportHref links by file name: index.html, line.html, line-dark.html,
// line-trace.html, line-trace-light.html and so on.
func exportHref(slug string, t theme) string {
	name := cmp.Or(slug, "index")
	if t.palette == "trace" {
		name += "-trace"
	}
	if t.scheme != "" {
		name += "-" + t.scheme
	}
	return name + ".html"
}

// view is how one page is rendered: the frame every card draws (one clock
// read), the theme, the links and whether it is the static export.
type view struct {
	site   *site
	frame  Frame
	theme  theme
	href   hrefFunc
	export bool
	policy string // the export's <meta> CSP; the server sends a header
}

type link struct {
	Label, Href string
	Current     bool
}

// pageView is what the "page" template renders.
type pageView struct {
	Title, Lede        string
	Scheme, Stylesheet string
	Policy             string
	Export             bool
	Nav                []link
	Schemes, Palettes  []link

	// A chart type's page.
	File     string
	Sections []sectionView
	Rest     template.HTML
	Gaps     []gapView

	// The index.
	Index   bool
	Columns []string
	Rows    []matrixRow
	Helpers template.HTML
}

type sectionView struct {
	ID, Title string
	Cards     []cardView
}

type gapView struct{ Column, Reason string }

// matrixRow is a chart type in the index's matrix: a cell per mode.
type matrixRow struct {
	Title, Href string
	Cells       []matrixCell
}

// matrixCell is a check mark linking to the first card that shows the
// mode, or a gap with its reason's first sentence, linking to the page's
// list of gaps (build refuses a page with neither).
type matrixCell struct {
	Column, State string // State: "yes" or "gap"
	Href, Card    string
	Reason        string
}

// cardView is one card as the "card" template renders it.
type cardView struct {
	ID, Anchor, Title, Note string
	Supports                []string
	Code                    []codeRef
	Export                  bool
	Slide, Select, Brush    bool
	Themed                  bool
	Autosize                string // "", "width" or "both"
	LiveNote                string // the export's note on what the server does

	// The chart's box, #ID-body, and how it is wired.
	Body             template.HTML
	Table            template.HTML // an AutosizeBoth card's table, under its box
	Get, Trigger     string        // hx-get and hx-trigger of the box; "" for none
	Swap, Tag        string        // hx-swap and the seeded hx-ptag
	StreamURL        string        // always "" on the page: the box fetches the stream element
	ChartURL, Status string        // a brush card's fragment URL and status line
	Detail           detailView
	Themes           []link
}

// detailView is a Select card's detail panel.
type detailView struct {
	ID, URL         string // the card's id, and the URL that closes the panel
	Status, Heading string
	Body            template.HTML // the detail chart; "" for none
	Export          bool
}

// bodyView fills the "body" template: a chart with its table, or a
// sparkline table.
type bodyView struct {
	Title      string
	SVG, Table template.HTML
	Sparks     []sparkRow
}

type sparkRow struct {
	Label, Last string
	SVG         template.HTML
}

// index renders the index: the matrix and the data helpers.
func (v view) index() pageView {
	pv := v.frame0("Variants", "Every chart type hyperplot draws, and every mode the extension gives it: "+
		"live over SSE or by polling, select, brush, autosize and themes. "+
		"A check mark opens the card that shows it; a dash says why there is none.", "")
	pv.Index, pv.Helpers = true, v.site.helpers
	for _, m := range modes {
		pv.Columns = append(pv.Columns, modeNames[m].column)
	}
	for _, p := range v.site.pages {
		row := matrixRow{Title: p.Title, Href: v.href(p.Slug, v.theme)}
		for _, m := range modes {
			cell := matrixCell{
				Column: modeNames[m].column, State: "gap",
				Reason: lead(p.gap(m)), Href: row.Href + "#gaps",
			}
			if c := p.first(m); c != nil {
				cell.State, cell.Card, cell.Href = "yes", c.Title, row.Href+"#ex-"+c.ID
			}
			row.Cells = append(row.Cells, cell)
		}
		pv.Rows = append(pv.Rows, row)
	}
	return pv
}

// page renders a chart type's page, drawing every card at v.frame.
func (v view) page(p *pageSite) (pageView, error) {
	pv := v.frame0(p.Title, p.Lede, p.Slug)
	pv.File, pv.Rest = p.File, p.rest
	for _, g := range p.Gaps {
		pv.Gaps = append(pv.Gaps, gapView{Column: modeNames[g.Mode].column, Reason: g.Reason})
	}
	for _, sec := range p.sections {
		sv := sectionView{ID: sec.ID, Title: sec.Title}
		for _, c := range sec.Cards {
			cv, err := v.card(c)
			if err != nil {
				return pageView{}, err
			}
			sv.Cards = append(sv.Cards, cv)
		}
		pv.Sections = append(pv.Sections, sv)
	}
	return pv, nil
}

// frame0 fills what every page has: the head, the navigation and the
// theme switcher, all linking to slug in each theme.
func (v view) frame0(title, lede, slug string) pageView {
	pv := pageView{
		Title: title, Lede: lede, Scheme: v.theme.scheme, Policy: v.policy, Export: v.export,
		Stylesheet: "static/hx-plot.css",
	}
	if v.theme.palette == "trace" {
		pv.Stylesheet = "static/trace.css"
	}
	pv.Nav = append(pv.Nav, link{"Index", v.href("", v.theme), slug == ""})
	for _, p := range v.site.pages {
		pv.Nav = append(pv.Nav, link{p.Title, v.href(p.Slug, v.theme), p.Slug == slug})
	}
	for _, s := range schemes {
		t := theme{s.value, v.theme.palette}
		pv.Schemes = append(pv.Schemes, link{s.label, v.href(slug, t), t == v.theme})
	}
	for _, p := range palettes {
		t := theme{v.theme.scheme, p.value}
		pv.Palettes = append(pv.Palettes, link{p.label, v.href(slug, t), t == v.theme})
	}
	return pv
}

// card draws one card at v.frame and wires it for its modes.
func (v view) card(c *cardSite) (cardView, error) {
	cv := cardView{
		ID: c.ID, Anchor: "ex-" + c.ID, Title: c.Title, Note: c.Note, Code: c.code, Export: v.export,
		Slide: c.has(Slide), Select: c.has(Select), Brush: c.has(Brush), Themed: c.has(Themed),
	}
	for _, m := range modes {
		if c.has(m) {
			cv.Supports = append(cv.Supports, modeNames[m].label)
		}
	}
	switch {
	case c.has(AutosizeBoth):
		cv.Autosize = "both"
	case c.has(Autosize) || c.has(Slide):
		cv.Autosize = "width"
	}
	f := v.frame
	body, chart, err := render(c, f)
	if err != nil {
		return cardView{}, fmt.Errorf("%s: %w", c.ID, err)
	}
	cv.Body = body
	if c.has(AutosizeBoth) && chart != nil {
		if cv.Table, err = chart.Table(); err != nil {
			return cardView{}, fmt.Errorf("%s: %w", c.ID, err)
		}
	}
	base := "/" + c.page.Slug
	cv.ChartURL = base + "/chart/" + c.ID
	if c.has(Brush) {
		cv.Status = zoomStatus(f.Zoom, chart, body)
	}
	if c.has(Select) {
		cv.Detail = detailView{ID: c.ID, URL: base + "/detail/" + c.ID, Status: "Nothing selected yet.", Export: v.export}
	}
	if c.has(Themed) {
		for _, t := range []struct {
			label string
			theme theme
		}{{"Light", theme{"light", "default"}}, {"Dark", theme{"dark", "default"}}, {"Trace", theme{"", "trace"}}} {
			cv.Themes = append(cv.Themes, link{t.label, v.href(c.page.Slug, t.theme) + "#" + cv.Anchor, t.theme == v.theme})
		}
	}
	if v.export {
		cv.Autosize, cv.LiveNote = "", liveNote(c)
		return cv, nil
	}
	// The box's own requests. A brush card's box has none: its .zoom
	// wrapper sends the brush, and Reset sends the plain request.
	switch {
	case c.has(Slide):
		// The container of spec/spec.md §4.5: it fetches the stream
		// element at its real width, and again after a resize. innerHTML,
		// never a morph, so the old stream element leaves and its stream
		// closes.
		cv.Get, cv.Trigger, cv.Swap = base+"/live/"+c.ID, "load, htmx:plot:resize", "innerHTML"
	case c.has(Poll):
		cv.Get, cv.Swap, cv.Tag = cv.ChartURL, "innerMorph", hx.Tag([]byte(body))
		cv.Trigger = "every 2s"
		if cv.Autosize != "" {
			// load delay:1ms: htmx 4.0.2 fires load before the ptag
			// extension has read the seed (examples/dashboard).
			cv.Trigger = "load delay:1ms, every 2s, htmx:plot:resize"
		}
	case cv.Autosize != "":
		cv.Get, cv.Trigger, cv.Swap = cv.ChartURL, "load, htmx:plot:resize", "innerMorph"
	}
	return cv, nil
}

// liveNote says what a card does when served, for the static export.
func liveNote(c *cardSite) string {
	var does []string
	switch {
	case c.has(Slide):
		does = append(does, "it streams a new frame every second over server-sent events, and the chart slides")
	case c.has(Poll):
		does = append(does, "it polls every 2 s and the server answers an unchanged chart with a bodiless 304")
	}
	if c.has(Select) {
		does = append(does, "a click on the chart opens the detail of what it picks")
	}
	if c.has(Brush) {
		does = append(does, "a drag across it zooms in")
	}
	if c.has(Autosize) || c.has(AutosizeBoth) {
		does = append(does, "it is drawn again at its box's size")
	}
	if len(does) == 0 {
		return ""
	}
	note := "Live when served (go run ./examples/variants): " + strings.Join(does, "; ") + "."
	if c.has(Slide) || c.has(Poll) {
		note += " This is one frame, at the export's clock time."
	}
	return note
}

// render draws a card's body for frame f: its chart and table, or its
// sparklines. It also returns the chart (nil for sparklines).
func render(c *cardSite, f Frame) (template.HTML, *plot.Chart, error) {
	var bv bodyView
	var chart *plot.Chart
	if c.Sparks != nil {
		bv.Title = c.Title
		for _, s := range c.Sparks(f) {
			svg, err := s.HTML()
			if err != nil {
				return "", nil, err
			}
			latest := last(s.Values)
			if latest != "–" {
				latest += s.Unit // "– °C" would read as a value
			}
			bv.Sparks = append(bv.Sparks, sparkRow{Label: s.Label, Last: latest, SVG: svg})
		}
	} else {
		chart = c.Chart(f)
		var err error
		if bv, err = chartBody(chart); err != nil {
			return "", nil, err
		}
		if c.has(AutosizeBoth) {
			bv.Table = "" // the card draws it under the fixed-height box
		}
	}
	var b bytes.Buffer
	if err := page.ExecuteTemplate(&b, "body", bv); err != nil {
		return "", nil, err
	}
	return template.HTML(b.String()), chart, nil
}

func chartBody(chart *plot.Chart) (bodyView, error) {
	svg, err := chart.HTML()
	if err != nil {
		return bodyView{}, err
	}
	table, err := chart.Table()
	if err != nil {
		return bodyView{}, err
	}
	return bodyView{Title: chart.Title, SVG: svg, Table: table}, nil
}

// detail draws a Select card's panel for a selection: a missing or
// unknown one is no selection, not an error (spec/spec.md §5.2).
func detail(c *cardSite, f Frame, sel hx.Selection, ok bool, export bool) (detailView, error) {
	d := detailView{ID: c.ID, URL: "/" + c.page.Slug + "/detail/" + c.ID, Status: "Nothing selected yet.", Export: export}
	if !ok || (sel.Chart != "" && sel.Chart != c.ID) {
		return d, nil
	}
	chart := c.Detail(f, sel)
	if chart == nil {
		d.Status = "Nothing to show for that point."
		return d, nil
	}
	bv, err := chartBody(chart)
	if err != nil {
		return detailView{}, err
	}
	var b bytes.Buffer
	if err := page.ExecuteTemplate(&b, "body", bv); err != nil {
		return detailView{}, err
	}
	d.Status, d.Heading, d.Body = "Showing "+chart.Title+".", chart.Title, template.HTML(b.String())
	return d, nil
}

// domainRE reads the x domain a chart was drawn with (spec/spec.md §4.2).
var domainRE = regexp.MustCompile(`\sdata-hp-x="(time|linear) (\S+) (\S+)"`)

// zoomStatus is a brush card's status line: the range the chart shows,
// read from the chart's own data-hp-x, so it says what was drawn rather
// than what was asked for.
func zoomStatus(z Zoom, chart *plot.Chart, body template.HTML) string {
	m := domainRE.FindStringSubmatch(string(body))
	if m == nil || chart == nil {
		return ""
	}
	d0, err0 := strconv.ParseFloat(m[2], 64)
	d1, err1 := strconv.ParseFloat(m[3], 64)
	if err0 != nil || err1 != nil {
		return ""
	}
	format := func(v float64) string { return strconv.FormatFloat(v, 'g', 6, 64) }
	if m[1] == "time" {
		loc := cmp.Or(chart.Location, time.UTC)
		format = func(v float64) string {
			return time.UnixMilli(int64(math.Round(v))).In(loc).Format("Jan 2, 3:04 PM")
		}
	}
	shown := format(d0) + " to " + format(d1)
	if _, _, ok := z.Times(); ok {
		return "Zoomed to " + shown + "."
	}
	if _, _, ok := z.Floats(); ok {
		return "Zoomed to " + shown + "."
	}
	return "The whole range, " + shown + ". Drag across the chart to zoom in."
}

// lead is a gap reason's first sentence, which the matrix shows; the
// page's "Not on this page" section shows all of it.
func lead(reason string) string {
	if i := strings.Index(reason, ". "); i >= 0 {
		return reason[:i+1]
	}
	return reason
}

// last formats the last finite value, or "–" when there is none.
func last(vs []float64) string {
	for i := len(vs) - 1; i >= 0; i-- {
		if !math.IsNaN(vs[i]) && !math.IsInf(vs[i], 0) {
			return strconv.FormatFloat(vs[i], 'f', -1, 64)
		}
	}
	return "–"
}
