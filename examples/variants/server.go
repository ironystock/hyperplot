// The HTTP side: one route per page, and for every card the fragment
// endpoints its modes need, all generic over the cards of pages.
//
//	GET /                      the index: the chart-type × mode matrix
//	GET /{page}                a chart type's cards (?theme=light|dark, ?palette=trace)
//	GET /{page}/chart/{card}   the card's box: polls (304 on an unchanged tag),
//	                           autosize (hp-w, hp-h), brush (hp-x0, hp-x1) and Reset
//	GET /{page}/live/{card}    a Slide card's stream element, at the box's width
//	GET /{page}/stream/{card}  a Slide card's event stream
//	GET /{page}/detail/{card}  a Select card's detail panel (hp-chart, hp-x, hp-series)
package main

import (
	"bytes"
	"cmp"
	_ "embed"
	"html"
	"html/template"
	"io"
	"log"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/ironystock/hyperplot/client"
	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// contentSecurityPolicy is examples/dashboard's policy: scripts from this
// origin and the pinned htmx release only, no inline script or style.
// connect-src 'self' allows the event streams.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self' https://cdn.jsdelivr.net/npm/htmx.org@4.0.2/dist/; " +
	"style-src 'self'; img-src 'self' data:; connect-src 'self'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// exportPolicy is the policy the static export carries in a <meta> tag,
// since a static host may send no headers. The export loads no htmx, and
// frame-ancestors is left out: browsers ignore it in a <meta>.
const exportPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; " +
	"img-src 'self' data:; base-uri 'none'; form-action 'none'"

//go:embed static/app.css
var appCSS string

type server struct {
	site *site
	now  func() time.Time
	loc  *time.Location
	tick time.Duration // how often a stream sends a frame
}

func newServer(s *site, now func() time.Time, loc *time.Location, tick time.Duration) *server {
	return &server{site: s, now: now, loc: loc, tick: tick}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.index)
	for _, p := range s.site.pages {
		base := "GET /" + p.Slug
		mux.HandleFunc(base, s.page(p))
		mux.HandleFunc(base+"/chart/{card}", s.card(p, s.chart))
		mux.HandleFunc(base+"/live/{card}", s.card(p, s.live))
		mux.HandleFunc(base+"/stream/{card}", s.card(p, s.stream))
		mux.HandleFunc(base+"/detail/{card}", s.card(p, s.detail))
	}
	mux.Handle("GET /static/hx-plot.js", client.Handler())
	mux.Handle("GET /static/hx-plot-brush.js", client.BrushHandler())
	mux.HandleFunc("GET /static/hx-plot.css", css(plot.Stylesheet()))
	mux.HandleFunc("GET /static/trace.css", css(plot.TraceTheme().CSS()))
	mux.HandleFunc("GET /static/app.css", css(appCSS))
	return securityHeaders(mux)
}

// view starts a page view at the clock's time, read once: every card of
// the page draws the same instant, so a poll card's seeded tag is the
// tag of a poll in the same bucket.
func (s *server) view(r *http.Request) view {
	return view{site: s.site, frame: Frame{Now: s.now(), Loc: s.loc}, theme: themeOf(r), href: serverHref}
}

// themeOf reads ?theme= and ?palette=. Both are untrusted: anything but
// the known values means the default.
func themeOf(r *http.Request) theme {
	t := theme{r.URL.Query().Get("theme"), r.URL.Query().Get("palette")}
	if t.scheme != "light" && t.scheme != "dark" {
		t.scheme = ""
	}
	if t.palette != "trace" {
		t.palette = "default"
	}
	return t
}

func (s *server) index(w http.ResponseWriter, r *http.Request) {
	s.execute(w, "page", s.view(r).index(), nil)
}

func (s *server) page(p *pageSite) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pv, err := s.view(r).page(p)
		s.execute(w, "page", pv, err)
	}
}

func (s *server) execute(w http.ResponseWriter, name string, data any, err error) {
	var b bytes.Buffer
	if err == nil {
		err = page.ExecuteTemplate(&b, name, data)
	}
	if err != nil {
		log.Print(err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	writeHTML(w, b.Bytes())
}

// card looks up the {card} of p and hands it to h; an unknown card is a
// 404.
func (s *server) card(p *pageSite, h func(http.ResponseWriter, *http.Request, *cardSite)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := p.byID[r.PathValue("card")]
		if c == nil {
			http.NotFound(w, r)
			return
		}
		h(w, r, c)
	}
}

// frame is the frame a fragment draws: now, and the box's size for the
// cards whose box reports one.
func (s *server) frame(r *http.Request, c *cardSite) Frame {
	f := Frame{Now: s.now(), Loc: s.loc}
	switch {
	case c.has(AutosizeBoth):
		f.Width, f.Height = hx.Size(r, 0, 0) // clamped to [50, 4096]; 0 when absent or bad
	case c.has(Autosize) || c.has(Slide):
		f.Width, _ = hx.Size(r, 0, 0) // the height stays the card's own
	}
	return f
}

// chart answers a card's box: a poll, a resize, a brush or Reset. A
// render error answers 204, which htmx does not swap, so the chart keeps
// its last good frame.
func (s *server) chart(w http.ResponseWriter, r *http.Request, c *cardSite) {
	f := s.frame(r, c)
	if c.has(Brush) {
		z, brushed, ok := zoom(r, c, f)
		if brushed && !ok {
			// spec/spec.md §5.3: ignore a brush that does not parse, or
			// another chart's. 204: the chart stays as it was.
			w.WriteHeader(http.StatusNoContent)
			return
		}
		f.Zoom = z
	}
	body, chart, err := render(c, f)
	if err != nil {
		log.Printf("%s: %v", r.URL.Path, err)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// The browser must ask every time; the tag, not a cache, saves work.
	w.Header().Set("Cache-Control", "no-cache")
	// CheckPTag sets HX-PTag and, when the request's tag (the one htmx
	// stored from the last response) matches, writes a bodiless 304.
	if c.has(Poll) && hx.CheckPTag(w, r, hx.Tag([]byte(body))) {
		return
	}
	b := []byte(body)
	if c.has(Brush) {
		// The polite status line (spec/spec.md §5.5) rides along as an
		// <hx-partial>, which htmx swaps after the chart.
		status := html.EscapeString(zoomStatus(f.Zoom, chart, body))
		b = append(b, hx.Partial("#"+c.ID+"-status", "innerHTML", []byte(status))...)
	}
	writeHTML(w, b)
}

// zoom reads a brush (hp-x0, hp-x1) by the card's x kind, for a card
// drawn at frame f. brushed is false for a plain request (a Reset); ok is
// false for a brush to ignore.
func zoom(r *http.Request, c *cardSite, f Frame) (z Zoom, brushed, ok bool) {
	b, brushed := hx.Brushed(r)
	if !brushed {
		return Zoom{}, false, true
	}
	if b.Chart != "" && b.Chart != c.ID {
		return Zoom{}, true, false
	}
	switch c.XKind {
	case "time":
		// TimesIn orders the ends and reads datetime-local values (a
		// plain from/to form, spec/spec.md §5.5) in the chart's time zone
		// (§5.3): the one the card's chart draws in, unzoomed, which is
		// UTC when it sets no Location (whatever -utc says), as in
		// zoomStatus.
		loc := time.UTC
		if c.Chart != nil {
			loc = cmp.Or(c.Chart(f).Location, time.UTC)
		}
		t0, t1, err := b.TimesIn(loc)
		if err != nil || !t0.Before(t1) {
			return Zoom{}, true, false
		}
		return Zoom{t0: t0, t1: t1, kind: "time"}, true, true
	case "linear":
		x0, x1, err := b.Floats()
		if err != nil || !(x0 < x1) || math.Abs(x0) > 1e300 || math.Abs(x1) > 1e300 {
			return Zoom{}, true, false
		}
		return Zoom{x0: x0, x1: x1, kind: "linear"}, true, true
	}
	return Zoom{}, true, false
}

// live answers a Slide card's box with its stream element, whose URL
// carries the box's width (hp-w): a stream's URL, and so its width, is
// fixed when it connects (examples/recipes/sse-stream).
func (s *server) live(w http.ResponseWriter, r *http.Request, c *cardSite) {
	if !c.has(Slide) {
		http.NotFound(w, r)
		return
	}
	f := s.frame(r, c)
	body, _, err := render(c, f)
	if err != nil {
		log.Printf("%s: %v", r.URL.Path, err)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	url := "/" + c.page.Slug + "/stream/" + c.ID
	if f.Width > 0 {
		url += "?hp-w=" + px(f.Width)
	}
	w.Header().Set("Cache-Control", "no-cache")
	s.execute(w, "stream", struct {
		StreamURL string
		Body      template.HTML
	}{url, body}, nil)
}

// stream sends a Slide card's body once per tick until the client goes
// away. Each message's id is the second it shows.
func (s *server) stream(w http.ResponseWriter, r *http.Request, c *cardSite) {
	if !c.has(Slide) {
		http.NotFound(w, r)
		return
	}
	width, _ := hx.Size(r, 0, 0)
	stream, err := hx.NewStream(w, r)
	if err != nil {
		// Not an event stream, so htmx would swap this answer over the
		// chart: HX-Reswap: none stops that, and a non-2xx status makes a
		// reconnecting hx-sse back off (spec/spec.md §4.5).
		log.Printf("%s: %v", r.URL.Path, err)
		w.Header().Set("HX-Reswap", "none")
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	// retry: is how long hx-sse waits before reconnecting a stream that
	// dropped (spec/spec.md §4.5 SHOULD).
	if err := stream.Retry(2 * time.Second); err != nil {
		return
	}
	// After a reconnect, Last-Event-ID names the second the client already
	// shows; that second is not sent again.
	last := stream.LastEventID()
	t := time.NewTicker(s.tick)
	defer t.Stop()
	for {
		now := s.now().Truncate(time.Second)
		if id := strconv.FormatInt(now.Unix(), 10); id != last {
			body, _, err := render(c, Frame{Now: now, Loc: s.loc, Width: width})
			if err != nil {
				log.Printf("%s: %v", r.URL.Path, err) // skip the frame; returning would reconnect
			} else if err := stream.SendID(id, []byte(body)); err != nil {
				return // the client went away
			}
			last = id
		}
		select {
		case <-r.Context().Done(): // the tab closed, or hx-sse paused a hidden tab
			return
		case <-t.C:
		}
	}
}

// detail answers a select, or Close, with a Select card's detail panel.
func (s *server) detail(w http.ResponseWriter, r *http.Request, c *cardSite) {
	if !c.has(Select) {
		http.NotFound(w, r)
		return
	}
	sel, ok := hx.Selected(r)
	d, err := detail(c, s.frame(r, c), sel, ok, false)
	if err != nil {
		log.Printf("%s: %v", r.URL.Path, err)
		w.WriteHeader(http.StatusNoContent) // htmx swaps nothing: the panel stays
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	s.execute(w, "detail", d, nil)
}

func writeHTML(w http.ResponseWriter, b []byte) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b)
}

func css(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = io.WriteString(w, body)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}
