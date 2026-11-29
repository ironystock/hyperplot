// Command errors-noswap shows what a live chart does when its server
// fails: it keeps the last good frame, and a status line says why.
//
//	go run ./examples/recipes/errors-noswap            # http://localhost:8080
//	go run ./examples/recipes/errors-noswap -addr :9000
//	go run ./examples/recipes/errors-noswap -now 2026-03-03T14:00:00Z -utc   # clock starts there, keeps running; UTC times
//
// The chart's wrapper polls /charts/requests every two seconds and swaps
// with innerMorph. Radio buttons on the page pick how the server answers
// the next polls (the fail parameter, sent by hx-include): healthy (200),
// 503 with Retry-After, a render failure (500), 429 with Retry-After, a
// response slower than the page's 3-second timeout, or 204 "no change".
//
// The page's htmx-config sets noSwap to [204,304,"4xx","5xx"], so htmx
// swaps none of those answers: the chart keeps its last good frame
// (docs/htmx.md, "Errors your handler never sees"; spec/spec.md §4.5).
// status.js, a script file (the page allows script-src 'self' only, so
// no inline script and no hx-on), listens for htmx:after:request and
// htmx:error and writes what happened into the status line with
// textContent. When an answer carries Retry-After it also skips the polls
// that fall inside that wait, which htmx itself does not do.
//
// The server's side: render the chart into memory first, so a failure is
// known before the first byte is written and a reader never gets half an
// SVG; answer a failure with its status, a short plain-text reason and
// no-store; add Retry-After when the client should back off; log every
// failure; and write nothing at all to a client that has gone away.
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
	"os"
	"os/signal"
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
	//go:embed status.js
	statusJS string

	page = template.Must(template.New("page").Parse(pageHTML))
)

// contentSecurityPolicy is examples/dashboard's policy: scripts from this
// origin and the pinned htmx release only, no inline script or style.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self' https://cdn.jsdelivr.net/npm/htmx.org@4.0.2/dist/; " +
	"style-src 'self'; img-src 'self' data:; connect-src 'self'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// The chart shows the last five minutes in 10-second buckets.
const (
	step   = 10 * time.Second
	window = 5 * time.Minute
)

// retryAfter is how long a 503 or a 429 asks the client to wait, in
// seconds. It is short so the demo comes back quickly.
const retryAfter = 5

// slowDelay is how long the slow mode takes to answer: longer than the
// page's hx-config timeout of 3 s, so htmx gives up first.
const slowDelay = 5 * time.Second

// A mode is one way the chart endpoint can answer, picked by the request's
// fail parameter.
type mode struct {
	Value, Label string
}

// modes are the page's radio buttons, in order; the first is the default.
var modes = []mode{
	{"", "Healthy (200)"},
	{"503", "503 Service Unavailable, Retry-After: 5"},
	{"500", "500: the render fails"},
	{"429", "429 Too Many Requests, Retry-After: 5"},
	{"slow", "Slow: answers after 5 s, the page gives up at 3 s"},
	{"204", "204 No Content: nothing new"},
}

type server struct {
	now   func() time.Time
	loc   *time.Location
	delay time.Duration // the slow mode's delay, on the wall clock (tests shorten it)
}

func newServer(now func() time.Time, loc *time.Location) *server {
	return &server{now: now, loc: loc, delay: slowDelay}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET /charts/requests", s.requests)
	mux.Handle("GET /static/hx-plot.js", client.Handler())
	mux.HandleFunc("GET /static/status.js", script(statusJS))
	mux.HandleFunc("GET /static/hx-plot.css", css(plot.Stylesheet()))
	mux.HandleFunc("GET /static/app.css", css(appCSS))
	return securityHeaders(mux)
}

// page renders the chart once, healthy whatever fail says: the page is
// where the reader picks a failure, so it must always load.
func (s *server) page(w http.ResponseWriter, r *http.Request) {
	svg, err := s.chart(false).Render()
	if err != nil {
		log.Printf("%s: %v", r.URL.Path, err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	var b bytes.Buffer
	data := struct {
		Chart template.HTML // trusted: hyperplot escapes everything it renders
		Modes []mode
	}{template.HTML(svg), modes}
	if err := page.Execute(&b, data); err != nil {
		log.Printf("%s: %v", r.URL.Path, err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	writeHTML(w, b.Bytes())
}

// requests answers each poll the way its fail parameter asks. Every
// branch decides its status before writing a byte.
func (s *server) requests(w http.ResponseWriter, r *http.Request) {
	// No cache may answer a poll, a failure least of all: the next poll
	// must reach the server to find out whether it has recovered.
	w.Header().Set("Cache-Control", "no-store")
	fail := r.URL.Query().Get("fail")
	switch fail {
	case "":
	case "503":
		// The service is down for a known while: say how long, so a
		// client that reads Retry-After (status.js does) backs off.
		log.Printf("%s: 503, fail=503 (simulated outage)", r.URL.Path)
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
		failure(w, "the metrics store is down for maintenance", http.StatusServiceUnavailable)
		return
	case "429":
		log.Printf("%s: 429, fail=429 (simulated rate limit)", r.URL.Path)
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
		failure(w, "too many requests from this client", http.StatusTooManyRequests)
		return
	case "204":
		// Nothing new to draw. A 204 has no body, and htmx swaps nothing.
		w.WriteHeader(http.StatusNoContent)
		return
	case "slow":
		// A slow dependency. Wait on the wall clock, not the -speed
		// clock, and stop as soon as the client gives up (htmx aborts
		// the fetch at the page's timeout), writing nothing.
		t := time.NewTimer(s.delay)
		defer t.Stop()
		select {
		case <-r.Context().Done():
			log.Printf("%s: fail=slow: the client gave up before the answer: %v", r.URL.Path, context.Cause(r.Context()))
			return
		case <-t.C:
		}
	case "500":
	default:
		// An unknown mode is the client's mistake: 400, and the value
		// quoted in the log, never echoed into HTML.
		log.Printf("%s: 400, unknown fail=%q", r.URL.Path, fail)
		failure(w, "unknown fail mode", http.StatusBadRequest)
		return
	}
	// Render the whole chart into memory before writing anything: if it
	// fails, nothing has been sent, and the answer is a clean 500 rather
	// than a 200 with half an SVG.
	svg, err := s.chart(fail == "500").Render()
	if err != nil {
		log.Printf("%s: 500: %v", r.URL.Path, err) // the detail goes to the log, not the client
		failure(w, "the chart could not be drawn", http.StatusInternalServerError)
		return
	}
	writeHTML(w, svg)
}

// failure writes a short plain-text reason with status code. status.js
// shows a text/plain body of a few words beside the status; a proxy's
// HTML error page it leaves out.
func failure(w http.ResponseWriter, reason string, code int) {
	http.Error(w, reason, code)
}

// chart is requests per second over the last five minutes. Its values are
// a pure function of the bucket, so any instant renders the same bytes.
// broken drops the last value, which Render rejects (one x per y): a
// stand-in for any render failure, such as bad data from upstream.
func (s *server) chart(broken bool) *plot.Chart {
	end := s.now().Truncate(step)
	n := int(window / step)
	// One bucket before the window is drawn too (clipped), so the line
	// reaches the left edge while it slides (spec/spec.md §4.4).
	xs, ys := make(plot.Times, n+1), make([]float64, n+1)
	for i := range n + 1 {
		t := end.Add(time.Duration(i-n) * step)
		b := t.Unix() / int64(step/time.Second)
		xs[i] = t
		ys[i] = math.Round(180 + 40*math.Sin(float64(b)/6) + 30*noise("requests", b))
	}
	if broken {
		ys = ys[:n]
	}
	return &plot.Chart{
		ID:       "requests", // stable, so the morph updates the chart in place
		Title:    "Requests per second, last 5 minutes",
		Animate:  true, // hx-plot.js slides the line when the window moves
		Height:   280,
		Location: s.loc,
		X:        plot.Axis{TimeDomain: [2]time.Time{end.Add(-window), end}},
		Y:        plot.Axis{Zero: true},
		Marks:    []plot.Mark{plot.Line{Name: "requests", X: xs, Y: ys}},
	}
}

// noise is a deterministic number in [0, 1) for a series and a bucket:
// FNV-1a of both, finished with the splitmix64 mixer.
func noise(series string, bucket int64) float64 {
	h := fnv.New64a()
	_, _ = io.WriteString(h, series+"/"+strconv.FormatInt(bucket, 10))
	x := h.Sum64()
	x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	x ^= x >> 31
	return float64(x>>11) / (1 << 53)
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

// script serves a JavaScript file; nosniff makes the browser check its
// type, so it must be a JavaScript type.
func script(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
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
	flag.Parse()
	now, loc, err := clock(time.Now, *start, *speed, *utc)
	if err != nil {
		log.Fatal(err)
	}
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
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second, // longer than the slow mode's delay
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
