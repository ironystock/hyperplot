package main

import (
	"bytes"
	"embed"
	"errors"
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
	mux.HandleFunc("GET /launch", s.launch)
	mux.HandleFunc("GET /launch/flight", s.launchFlight)
	mux.HandleFunc("GET /launch/stream", s.launchStream) // server-sent events

	mux.HandleFunc("GET /light", s.light) // the page, and what htmx swaps into it

	// Each page's stylesheet is hyperplot's for the page's theme, then the
	// page's own.
	// The front page has a chart of each, so it nests both, and each cover's
	// charts get their own colors.
	mux.Handle("GET /static/index-plot.css", stylesheet(".launch{"+glass.CSS()+"}\n.light{"+paper.CSS()+"}\n"))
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

// index serves the front page: two covers, each with one chart of its page.
func (s *server) index(w http.ResponseWriter, r *http.Request) {
	width, height := 480.0, 420.0
	if firstWidth(r) == phoneWidth {
		width, height = 296, 230
	}
	reykjavik, _ := cityByKey("reykjavik")
	launch, err1 := altitudeChart(view{From: countFrom, To: flightEnd}.moment(s.now()), width, height).HTML()
	today := s.today()
	light, err2 := yearChart(reykjavik, yearOf(reykjavik, today.Year()), today, width, height).HTML()
	if err := errors.Join(err1, err2); err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "index", struct{ Launch, Light template.HTML }{launch, light})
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
// spec/spec.md §4.6). hx.Size ignores what is not a number; the limits are
// the narrowest phone, whose browser scales the charts down from there, and
// a little more than the widest the pages get.
func chartWidth(r *http.Request) float64 {
	w, _ := hx.Size(r, firstWidth(r), 0)
	return min(max(w, 280), 1600)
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
