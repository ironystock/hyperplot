package main

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/ironystock/hyperplot/client"
	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

// contentSecurityPolicy allows scripts from this origin and from the one
// pinned htmx release on the CDN, and no inline script or style at all:
// charts carry classes and presentation attributes, never style=""
// attributes, and nothing on these pages needs eval.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self' https://cdn.jsdelivr.net/npm/htmx.org@4.0.2/dist/; " +
	"style-src 'self'; img-src 'self' data:; connect-src 'self'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// server renders the pages. Its fields are set at construction and only
// read afterwards, so concurrent handlers share it freely.
type server struct {
	now    func() time.Time // the clock; tests substitute a fixed one
	loc    *time.Location   // the time zone of today's date
	tick   time.Duration    // how often the launch stream looks at the clock
	tmpl   *template.Template
	logger *log.Logger
}

func newServer(logger *log.Logger) (*server, error) {
	tmpl, err := template.ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	return &server{now: time.Now, loc: time.Local, tick: time.Second, tmpl: tmpl, logger: logger}, nil
}

// glass is the look of launch night: the dark half of hyperplot's Trace
// theme, in both modes, because the page is dark only.
var glass = plot.Theme{Light: plot.TraceTheme().Dark, Dark: plot.TraceTheme().Dark}

func (s *server) routes() http.Handler {
	static, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err) // unreachable: the directory is embedded at build time
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.index)
	mux.HandleFunc("GET /launch.svg", s.launchCover)
	mux.HandleFunc("GET /light.svg", s.lightCover)

	mux.HandleFunc("GET /launch", s.launch)
	mux.HandleFunc("GET /launch/flight", s.launchFlight)
	mux.HandleFunc("GET /launch/stream", s.launchStream) // server-sent events

	mux.HandleFunc("GET /light", s.light) // the page, and what htmx swaps into it

	// Each page's stylesheet is hyperplot's for the page's theme, then the
	// page's own.
	mux.Handle("GET /static/launch-plot.css", stylesheet(glass.CSS()))
	mux.Handle("GET /static/light-plot.css", stylesheet(paper.CSS()+moonMarkCSS()))
	mux.Handle("GET /static/hx-plot.js", client.Handler())
	mux.Handle("GET /static/hx-plot-brush.js", client.BrushHandler())
	mux.Handle("GET /static/hx-plot-marks.js", client.MarksHandler())
	mux.Handle("GET /static/", http.StripPrefix("/static/", staticTypes(http.FileServerFS(static))))
	return securityHeaders(mux)
}

// stylesheet serves css with an ETag, so a browser asks for it again but
// loads it once.
func stylesheet(css string) http.Handler {
	b := []byte(css)
	tag := hx.Tag(b)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Type", "text/css; charset=utf-8")
		h.Set("Cache-Control", "no-cache")
		h.Set("ETag", tag)
		http.ServeContent(w, r, "plot.css", time.Time{}, bytes.NewReader(b))
	})
}

// staticTypes sets the Content-Type of the static files explicitly. The
// file server otherwise asks package mime, which on Windows reads the
// registry.
func staticTypes(next http.Handler) http.Handler {
	types := map[string]string{".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8"}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if t := types[path.Ext(r.URL.Path)]; t != "" {
			w.Header().Set("Content-Type", t)
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// index serves the front page: two covers, each a chart as an image.
func (s *server) index(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "index", nil)
}

// launchCover draws the flight so far, as a picture for the front page.
func (s *server) launchCover(w http.ResponseWriter, r *http.Request) {
	m := view{}.moment(s.now())
	m.From, m.To = countFrom, flightEnd
	c := altitudeChart(m, 720, 420)
	c.Title, c.Theme = "Altitude, km", &glass
	s.cover(w, r, c)
}

// lightCover draws a year of daylight in Reykjavik.
func (s *server) lightCover(w http.ResponseWriter, r *http.Request) {
	reykjavik, _ := cityByKey("reykjavik")
	c := yearChart(reykjavik, s.today(), 720, 420)
	c.Title, c.Theme = "Night, twilight and day in Reykjavik", &paper
	s.cover(w, r, c)
}

func (s *server) cover(w http.ResponseWriter, r *http.Request, c *plot.Chart) {
	c.Standalone = true
	svg, err := c.Render()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(svg)
}

// today is the date on the server's clock, as midnight UTC.
func (s *server) today() time.Time {
	y, m, d := s.now().In(s.loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// ---- Helpers ------------------------------------------------------------------

// The width of the page area before the browser has reported it: that of a
// laptop, or of a phone. It matters for a moment, and for good to readers
// without JavaScript, whose browser scales the charts to fit.
const (
	laptopWidth = 1200
	phoneWidth  = 340
)

func firstWidth(r *http.Request) float64 {
	if strings.Contains(r.UserAgent(), "Mobi") {
		return phoneWidth
	}
	return laptopWidth
}

// chartWidth is the width the extension reported for the page area (hp-w,
// spec/spec.md §4.6). hx.Size clamps it and ignores what is not a number.
func chartWidth(r *http.Request) float64 {
	w, _ := hx.Size(r, firstWidth(r), 0)
	return min(w, 1600)
}

// render executes a template into a buffer first, so that a failure can
// still become a clean error response.
func (s *server) render(w http.ResponseWriter, r *http.Request, name string, data any) {
	var b bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&b, name, data); err != nil {
		s.fail(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Cache-Control", "no-cache")
	// The first width depends on the kind of browser, and /light answers
	// htmx with a part of the page.
	h.Set("Vary", "User-Agent, "+hx.HeaderRequest+", "+hx.HeaderRequestType)
	writeHTML(w, b.Bytes())
}

func writeHTML(w http.ResponseWriter, b []byte) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	_, _ = w.Write(b) // the reader may be gone; there is nothing left to do
}

// fail logs err and answers without breaking the page. An htmx request gets
// 204 No Content, so the page keeps what it shows; anything else gets a
// plain 500.
func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	s.logger.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	if hx.IsRequest(r) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Error(w, "internal error", http.StatusInternalServerError)
}
