// Command trace-theme serves three charts in Trace, hyperplot's own
// branded palette (plot.TraceTheme), light or dark.
//
//	go run ./examples/recipes/trace-theme            # http://localhost:8080
//	go run ./examples/recipes/trace-theme -addr :9000
//	go run ./examples/recipes/trace-theme -now 2026-03-03T14:00:00Z -utc   # clock starts there, keeps running; UTC times
//	go run ./examples/recipes/trace-theme -out out/trace-theme   # write static files and exit
//
// With -out, each scheme is written as its own page (index.html,
// light.html, dark.html), linked by file name, with the stylesheets and
// hx-plot.js under static/; add -now and -utc and every run writes the
// same bytes.
//
// Trace is opt-in: plot.DefaultTheme and plot.Stylesheet are unchanged. To
// opt in, serve plot.TraceTheme().CSS() where a page would serve
// plot.Stylesheet(); the charts' markup is the same either way, since charts
// carry classes (hp-s1 … hp-s8), never colors. The stylesheet switches to
// Trace's dark palette, the phosphor on glass, under prefers-color-scheme:
// dark or when <html data-theme="dark">; the scheme links here are plain
// links that make the server write that attribute. For a standalone SVG
// file, set Chart.Theme instead (see TestPreview).
package main

import (
	"bytes"
	"context"
	_ "embed"
	"flag"
	"fmt"
	"hash/fnv"
	"html/template"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/ironystock/hyperplot/client"
	"github.com/ironystock/hyperplot/plot"
)

var (
	//go:embed page.html
	pageHTML string
	//go:embed app.css
	appCSS string

	page = template.Must(template.New("page").Parse(pageHTML))
)

// contentSecurityPolicy is examples/dashboard's policy without its htmx
// CDN (this page's one script, hx-plot.js, comes from this origin). It
// allows no inline style, which is why colors live in a stylesheet and
// never in the SVG.
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; " +
	"style-src 'self'; img-src 'self' data:; connect-src 'self'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// exportPolicy is the policy the static export carries in a <meta> tag,
// since a static host may send no headers. frame-ancestors is left out:
// browsers ignore it in a <meta> and log a warning.
const exportPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; " +
	"img-src 'self' data:; base-uri 'none'; form-action 'none'"

// traceCSS is the whole opt-in: the Trace theme's stylesheet, served in
// place of plot.Stylesheet(). It is computed once; Theme.CSS is
// deterministic, so every request gets the same bytes.
var traceCSS = plot.TraceTheme().CSS()

type server struct {
	now func() time.Time
	loc *time.Location
}

func newServer(now func() time.Time, loc *time.Location) *server {
	return &server{now: now, loc: loc}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.page)
	mux.Handle("GET /static/hx-plot.js", client.Handler()) // tooltips use the theme too
	// Where another page serves plot.Stylesheet() as hx-plot.css.
	mux.HandleFunc("GET /static/trace.css", css(traceCSS))
	mux.HandleFunc("GET /static/app.css", css(appCSS))
	return securityHeaders(mux)
}

type link struct {
	Label, Href string
	Current     bool
}

type figure struct {
	ID, Title  string
	SVG, Table template.HTML
}

func (s *server) page(w http.ResponseWriter, r *http.Request) {
	// The parameter is untrusted: anything unknown means the default.
	theme := r.URL.Query().Get("theme")
	if theme != "light" && theme != "dark" {
		theme = "" // follow the reader's system setting
	}
	query := func(t string) string {
		if t == "" {
			return "/"
		}
		return "/?" + url.Values{"theme": {t}}.Encode()
	}
	var b bytes.Buffer
	if err := s.render(&b, theme, query, ""); err != nil {
		log.Printf("page: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b.Bytes())
}

// render writes the page in one scheme: "" (the reader's system setting),
// "light" or "dark". href gives the link to each scheme: a query string on
// the server, a file name in the static export. policy is the export's
// <meta> CSP, or "" on the server, which sends a header.
func (s *server) render(w io.Writer, theme string, href func(theme string) string, policy string) error {
	data := struct {
		Theme, Policy string
		Themes        []link
		Figures       []figure
	}{
		Theme:  theme,
		Policy: policy,
		Themes: []link{
			{"System", href(""), theme == ""},
			{"Light", href("light"), theme == "light"},
			{"Dark", href("dark"), theme == "dark"},
		},
	}
	end := s.now().Truncate(time.Hour)
	for _, c := range []*plot.Chart{latencyChart(end, s.loc), throughputChart(end, s.loc), runnersChart()} {
		svg, err := c.HTML()
		if err != nil {
			return err
		}
		table, err := c.Table()
		if err != nil {
			return err
		}
		data.Figures = append(data.Figures, figure{c.ID, c.Title, svg, table})
	}
	return page.Execute(w, data)
}

// exportFile names a scheme's page in the static export: index.html,
// light.html and dark.html.
func exportFile(theme string) string {
	if theme == "" {
		return "index.html"
	}
	return theme + ".html"
}

// export writes the page as static files, one per scheme, whose links
// point at each other by file name, and the assets under static/. Every
// URL is relative, so the directory works from any path on any host, or
// opened from disk. examples/recipes/theming exports the same way.
func export(dir string, s *server) error {
	if err := os.MkdirAll(filepath.Join(dir, "static"), 0o755); err != nil {
		return err
	}
	type file struct {
		name string
		body []byte
	}
	files := []file{
		{"static/hx-plot.js", client.JS()},
		{"static/trace.css", []byte(traceCSS)},
		{"static/app.css", []byte(appCSS)},
	}
	for _, theme := range []string{"", "light", "dark"} {
		name := exportFile(theme)
		var b bytes.Buffer
		if err := s.render(&b, theme, exportFile, exportPolicy); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		files = append(files, file{name, b.Bytes()})
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(f.name)), f.body, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// percentiles are the latency chart's series, each with its own baseline
// and swing in milliseconds. The bands never come within 40 ms of each
// other (about 20 px), so the four direct labels, which are drawn only
// when no two sit within 14 px, appear at every hour.
var percentiles = []struct {
	name       string
	base, wave float64
}{
	{"p50", 40, 8},
	{"p90", 110, 15},
	{"p99", 220, 20},
	{"p99.9", 370, 30},
}

// latencyChart is four lines over the last 24 hours: slots 1 to 4, with a
// direct label at the end of each line. Slot 1, the brand trace, is p50.
func latencyChart(end time.Time, loc *time.Location) *plot.Chart {
	c := &plot.Chart{ID: "latency", Title: "API latency percentiles, last 24 hours", Location: loc, Y: plot.Axis{Unit: " ms"}}
	for _, p := range percentiles {
		xs, ys := make(plot.Times, 24), make([]float64, 24)
		for i := range 24 {
			t := end.Add(time.Duration(i-23) * time.Hour)
			b := t.Unix() / 3600
			xs[i] = t
			// Within base ± wave: a daily swing plus a little noise.
			ys[i] = math.Round(p.base + p.wave*(0.7*math.Sin(2*math.Pi*float64(b)/24+noise(p.name, 0))+0.6*(noise(p.name, b)-0.5)))
		}
		c.Marks = append(c.Marks, plot.Line{Name: p.name, X: xs, Y: ys})
	}
	return c
}

// throughputChart is one smooth area over the last six hours in 5-minute
// steps. A single series takes slot 1: on the dark palette, a phosphor
// trace on glass.
func throughputChart(end time.Time, loc *time.Location) *plot.Chart {
	const n = 6 * 12
	xs, ys := make(plot.Times, n), make([]float64, n)
	for i := range n {
		t := end.Add(time.Duration(i-n+1) * 5 * time.Minute)
		b := t.Unix() / 300
		xs[i] = t
		ys[i] = math.Round(900 + 350*math.Sin(float64(b)/9) + 180*noise("throughput", b))
	}
	return &plot.Chart{
		ID: "throughput", Title: "Throughput, last 6 hours", Location: loc, Y: plot.Axis{Unit: " req/s"},
		Marks: []plot.Mark{plot.Area{Name: "requests", X: xs, Y: ys, Curve: plot.CurveMonotone}},
	}
}

// runnersChart is grouped bars pinned to slots 5 to 8, so the page shows
// all eight series colors.
func runnersChart() *plot.Chart {
	quarters := plot.Categories{"Q1", "Q2", "Q3", "Q4"}
	c := &plot.Chart{ID: "runners", Title: "Build minutes by runner, 2026", Y: plot.Axis{Unit: "k min"}}
	for i, name := range []string{"linux", "macos", "windows", "arm64"} {
		ys := make([]float64, len(quarters))
		for q := range quarters {
			ys[q] = math.Round(20 + 60*noise(name, int64(q)))
		}
		c.Marks = append(c.Marks, plot.Bar{Name: name, X: quarters, Y: ys, Slot: 5 + i})
	}
	return c
}

// noise is a deterministic number in [0, 1) for a series and a bucket:
// FNV-1a of both, finished with the splitmix64 mixer. (FNV-1a alone
// barely changes its high bits when only the last digit changes.)
func noise(series string, bucket int64) float64 {
	h := fnv.New64a()
	_, _ = io.WriteString(h, series+"/"+strconv.FormatInt(bucket, 10))
	x := h.Sum64()
	x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	x ^= x >> 31
	return float64(x>>11) / (1 << 53)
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

func main() {
	addr := flag.String("addr", "localhost:8080", "address to listen on")
	speed := flag.Float64("speed", 1, "how many times faster than real time the clock runs, in (0, 1000]")
	start := flag.String("now", "", "start the clock at this RFC 3339 time; it keeps running from there (default: the real time)")
	utc := flag.Bool("utc", false, "render times in UTC instead of the local time zone")
	out := flag.String("out", "", "write the pages as static files to this directory and exit")
	flag.Parse()
	now, loc, err := clock(time.Now, *start, *speed, *utc)
	if err != nil {
		log.Fatal(err)
	}
	if *out != "" {
		if err := export(*out, newServer(now, loc)); err != nil {
			log.Fatal(err)
		}
		log.Printf("wrote %s", filepath.Join(*out, "index.html"))
		return
	}
	// Ctrl-C cancels ctx, and run shuts the server down cleanly.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err = run(ctx, *addr, newServer(now, loc).routes())
	stop()
	if err != nil {
		log.Fatal(err)
	}
}

// clock turns the -now, -speed and -utc flags into the server's clock and
// time zone. The clock starts at start, an RFC 3339 time (the wall time
// when start is empty), and runs speed times faster than wall: -now anchors
// time, it does not freeze it. Times are drawn in UTC with utc, else in the
// local zone. examples/dashboard has the same two functions.
func clock(wall func() time.Time, start string, speed float64, utc bool) (func() time.Time, *time.Location, error) {
	if !(speed > 0 && speed <= 1000) {
		return nil, nil, fmt.Errorf("-speed %v: want a number in (0, 1000]", speed)
	}
	loc := time.Local
	if utc {
		loc = time.UTC
	}
	if start == "" && speed == 1 {
		return wall, loc, nil // no -now or -speed: the real clock
	}
	from := wall()
	if start != "" {
		t, err := time.Parse(time.RFC3339Nano, start)
		if err != nil {
			return nil, nil, fmt.Errorf("-now %q: want an RFC 3339 time such as 2026-03-03T14:00:00Z", start)
		}
		from = t
	}
	return fastClock(wall, from, speed), loc, nil
}

// fastClock returns a clock that reads start now and then runs speed times
// faster than wall.
func fastClock(wall func() time.Time, start time.Time, speed float64) func() time.Time {
	t0 := wall()
	return func() time.Time {
		return start.Add(time.Duration(float64(wall().Sub(t0)) * speed))
	}
}

// run serves h on addr until ctx is canceled (Ctrl-C), then shuts down.
func run(ctx context.Context, addr string, h http.Handler) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	// The timeouts drop clients that send a request or read a response
	// too slowly, so one stalled client cannot hold a connection forever.
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	log.Printf("listening on http://%s", displayAddr(ln.Addr()))
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

// displayAddr turns a wildcard listen address (-addr :9000 listens on
// [::]:9000) into one a browser can open.
func displayAddr(a net.Addr) string {
	host, port, err := net.SplitHostPort(a.String())
	if err != nil {
		return a.String()
	}
	if ip := net.ParseIP(host); ip == nil || ip.IsUnspecified() {
		host = "localhost"
	}
	return net.JoinHostPort(host, port)
}
