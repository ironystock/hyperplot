// Command sse-events shows one server-sent event stream that carries two
// kinds of message: chart frames, which htmx swaps into the chart, and a
// named event, "alert", which a second element on the page reacts to with
// an ordinary GET.
//
//	go run ./examples/recipes/sse-events            # http://localhost:8080
//	go run ./examples/recipes/sse-events -addr :9000
//	go run ./examples/recipes/sse-events -now 2026-03-03T14:00:00Z -utc   # clock starts there, keeps running; UTC times
//
// The chart is examples/recipes/sse-stream's: the page draws the first
// frame with no stream, its container (hx-plot:autosize) fetches a stream
// element at its real width on "load" and after a resize, and htmx's
// hx-sse extension morphs every unnamed message into that element.
//
// What this recipe adds: when the queue depth crosses the limit drawn by
// the chart's RuleY, the stream also sends a named event,
//
//	event: alert
//	data: above 700 at 14:20:05 (712 jobs)
//
// hx-sse does not swap a named event. It dispatches a DOM event of that
// name on the stream element, which bubbles, so the alerts panel listens
// with hx-trigger="alert from:body" and fetches /alerts, which renders
// the list from the data alone. It also fetches the list each time a
// stream opens (htmx:sse:after:connection from:body), since a new stream
// cannot know what the panel missed while no stream was open. No script
// and no hx-on: the page runs under script-src 'self'.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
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
	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

var (
	//go:embed page.html
	pageHTML string
	//go:embed app.css
	appCSS string

	page = template.Must(template.New("page").Parse(pageHTML))
)

// contentSecurityPolicy is examples/dashboard's policy: scripts from this
// origin and the pinned htmx release only, no inline script or style.
// connect-src 'self' allows the event stream.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self' https://cdn.jsdelivr.net/npm/htmx.org@4.0.2/dist/; " +
	"style-src 'self'; img-src 'self' data:; connect-src 'self'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

const (
	defaultWidth = 640
	// limit is the queue depth the chart's rule marks; crossing it, either
	// way, is an alert.
	limit = 700
	// alertEvent is the name of the stream's named event, and the event
	// the alerts panel's hx-trigger listens for.
	alertEvent = "alert"
	// history is how far back the alerts list looks, and how far back a
	// reconnecting stream looks for a crossing it did not report.
	history = time.Hour
	// maxAlerts is how many crossings the alerts list shows.
	maxAlerts = 6
)

type server struct {
	now  func() time.Time
	loc  *time.Location
	tick time.Duration // how often the stream sends a frame
}

func newServer(now func() time.Time, loc *time.Location, tick time.Duration) *server {
	return &server{now: now, loc: loc, tick: tick}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET /cards/queue", s.card)
	mux.HandleFunc("GET /stream/queue", s.stream)
	mux.HandleFunc("GET /alerts", s.alerts)
	mux.Handle("GET /static/hx-plot.js", client.Handler())
	mux.HandleFunc("GET /static/hx-plot.css", css(plot.Stylesheet()))
	mux.HandleFunc("GET /static/app.css", css(appCSS))
	return securityHeaders(mux)
}

// streamData fills the "stream" template: the chart, and the stream's URL,
// which is empty on the page so that only the card's element connects.
type streamData struct {
	URL   string
	Chart template.HTML
}

// pageData fills the "page" template.
type pageData struct {
	Stream streamData
	Alerts alertsData
}

// alertsData fills the "alerts" template: the panel's content.
type alertsData struct {
	Summary string
	Rows    []alertRow
}

// alertRow is one crossing in the alerts list.
type alertRow struct {
	ID       string // "crossing-1772547605": the Unix second, so a morph keeps the row
	Class    string // "up" or "down"
	Datetime string // the second, RFC 3339 in UTC, for <time datetime>
	Clock    string // the second as the page shows it
	Text     string
}

func (s *server) page(w http.ResponseWriter, _ *http.Request) {
	now := s.now()
	svg, err := s.chart(now, defaultWidth).HTML()
	var b bytes.Buffer
	if err == nil {
		err = page.ExecuteTemplate(&b, "page", pageData{
			Stream: streamData{Chart: svg},
			Alerts: s.alertsData(now),
		})
	}
	s.write(w, b.Bytes(), err)
}

// card answers the container's "load" and htmx:plot:resize requests with a
// stream element whose URL carries the container's width (hp-w).
func (s *server) card(w http.ResponseWriter, r *http.Request) {
	width, _ := hx.Size(r, defaultWidth, 0)
	svg, err := s.chart(s.now(), width).HTML()
	var b bytes.Buffer
	if err == nil {
		err = page.ExecuteTemplate(&b, "stream", streamData{
			URL:   "/stream/queue?hp-w=" + strconv.FormatFloat(width, 'f', -1, 64),
			Chart: svg,
		})
	}
	w.Header().Set("Cache-Control", "no-cache")
	s.write(w, b.Bytes(), err)
}

// alerts answers the panel's requests, sent on every alert event and
// every time a stream opens. The event's data does not travel with the
// request (htmx does not send it), and is not needed: the list is a
// function of the data and the clock, so asking twice is harmless.
func (s *server) alerts(w http.ResponseWriter, _ *http.Request) {
	var b bytes.Buffer
	err := page.ExecuteTemplate(&b, "alerts", s.alertsData(s.now()))
	w.Header().Set("Cache-Control", "no-cache")
	s.write(w, b.Bytes(), err)
}

func (s *server) write(w http.ResponseWriter, b []byte, err error) {
	if err != nil {
		log.Print(err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b)
}

// stream sends a freshly rendered chart once per tick until the client
// goes away. Each frame's id is the second it shows. When the queue
// crossed the limit since the last frame, an alert event goes first.
func (s *server) stream(w http.ResponseWriter, r *http.Request) {
	width, _ := hx.Size(r, defaultWidth, 0) // the URL is fixed when the stream connects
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
	// dropped (spec/spec.md §4.5 SHOULD); without it, 500 ms.
	if err := stream.Retry(2 * time.Second); err != nil {
		return
	}
	// After a reconnect, Last-Event-ID names the second the client already
	// shows. That second is not sent again, and a crossing after it that
	// the client missed while it was away is reported on the first frame.
	// A new connection (the page's first, or one after a resize) has no
	// id, so the stream cannot tell what the client missed while no stream
	// was open, and reports crossings from its first frame on. The panel
	// catches up itself: it re-reads /alerts whenever a stream opens
	// (htmx:sse:after:connection, page.html).
	last, seen := parseID(stream.LastEventID())
	t := time.NewTicker(s.tick)
	defer t.Stop()
	for {
		now := s.now().Truncate(time.Second) // one clock read per tick
		if sec := now.Unix(); !seen || sec != last {
			// The event goes before the frame: an id acknowledges what came
			// before it, so a client that drops between the two reconnects
			// with the previous second and gets the alert again. Twice is
			// harmless, since the panel's GET only re-reads the list;
			// never is not.
			if seen && last < sec {
				if c, ok := latestCrossing(max(last, sec-int64(history/time.Second)), sec); ok {
					if err := stream.Event(alertEvent, []byte(c.describe(s.loc))); err != nil {
						return // the client went away
					}
				}
			}
			svg, err := s.chart(now, width).Render()
			if err != nil {
				log.Printf("%s: %v", r.URL.Path, err) // skip the frame; returning would reconnect
			} else if err := stream.SendID(strconv.FormatInt(sec, 10), svg); err != nil {
				return // the client went away
			}
			last, seen = sec, true
		}
		select {
		case <-r.Context().Done(): // the tab closed, or hx-sse paused a hidden tab
			return
		case <-t.C:
		}
	}
}

// parseID reads a Last-Event-ID this server sent: a Unix second.
func parseID(id string) (int64, bool) {
	sec, err := strconv.ParseInt(id, 10, 64)
	return sec, err == nil
}

// chart is the queue depth over the last minute, with the limit as a rule.
func (s *server) chart(now time.Time, width float64) *plot.Chart {
	end := now.Truncate(time.Second)
	const n = 60
	xs := make(plot.Times, n+1) // one extra second, drawn clipped at the left edge
	ys := make([]float64, n+1)
	for i := range n + 1 {
		t := end.Add(time.Duration(i-n) * time.Second)
		xs[i] = t
		ys[i] = depth(t.Unix())
	}
	return &plot.Chart{
		ID:       "queue", // stable, so each message morphs the chart in place
		Title:    "Queue depth, last minute",
		Animate:  true, // hx-plot.js slides the line one second left per frame
		Width:    width,
		Height:   300,
		Location: s.loc,
		X:        plot.Axis{TimeDomain: [2]time.Time{end.Add(-n * time.Second), end}},
		// A fixed domain keeps the rule at the same height in every frame.
		Y: plot.Axis{Unit: " jobs", Domain: [2]float64{0, 1000}},
		Marks: []plot.Mark{
			plot.Line{Name: "queue depth", X: xs, Y: ys},
			plot.RuleY{Y: limit, Label: "limit " + strconv.Itoa(limit)},
		},
	}
}

// depth is the queue depth at a Unix second: a slow wave of about 75
// seconds with a little noise. Near the limit the wave moves about 15 jobs
// a second and the noise at most 12 from one second to the next, so the
// depth crosses the limit once on the way up and once on the way down,
// without flapping (TestNoFlapping).
func depth(sec int64) float64 {
	return math.Round(520 + 240*math.Sin(float64(sec)/12) + 12*(noise("queue", sec)-0.5))
}

func above(sec int64) bool { return depth(sec) > limit }

// crossing is a second at which the depth crossed the limit.
type crossing struct {
	sec int64
	up  bool // above the limit from this second on, else back below it
}

// crossingAt reports whether the depth crossed the limit at sec, that is
// between sec-1 and sec.
func crossingAt(sec int64) (crossing, bool) {
	up := above(sec)
	return crossing{sec: sec, up: up}, up != above(sec-1)
}

// latestCrossing returns the last crossing in the seconds (from, to].
func latestCrossing(from, to int64) (crossing, bool) {
	for sec := to; sec > from; sec-- {
		if c, ok := crossingAt(sec); ok {
			return c, true
		}
	}
	return crossing{}, false
}

// recentCrossings returns up to n crossings in the history before now,
// newest first.
func recentCrossings(now time.Time, n int) []crossing {
	end := now.Truncate(time.Second).Unix()
	var cs []crossing
	for sec := end; sec > end-int64(history/time.Second) && len(cs) < n; sec-- {
		if c, ok := crossingAt(sec); ok {
			cs = append(cs, c)
		}
	}
	return cs
}

// verb is how a crossing reads: "above 700" or "back below 700".
func (c crossing) verb() string {
	if c.up {
		return "above " + strconv.Itoa(limit)
	}
	return "back below " + strconv.Itoa(limit)
}

// describe is the alert event's data, which devtools' EventStream tab and
// any listener in a script file see: "above 700 at 14:20:05 (712 jobs)".
func (c crossing) describe(loc *time.Location) string {
	return c.verb() + " at " + time.Unix(c.sec, 0).In(loc).Format("15:04:05") +
		" (" + strconv.FormatFloat(depth(c.sec), 'f', -1, 64) + " jobs)"
}

func (s *server) alertsData(now time.Time) alertsData {
	cs := recentCrossings(now, maxAlerts)
	var d alertsData
	for _, c := range cs {
		at := time.Unix(c.sec, 0)
		class := "down"
		if c.up {
			class = "up"
		}
		d.Rows = append(d.Rows, alertRow{
			ID:       "crossing-" + strconv.FormatInt(c.sec, 10),
			Class:    class,
			Datetime: at.UTC().Format(time.RFC3339),
			Clock:    at.In(s.loc).Format("15:04:05"),
			Text:     c.verb() + " (" + strconv.FormatFloat(depth(c.sec), 'f', -1, 64) + " jobs)",
		})
	}
	switch {
	case len(cs) == 0 && above(now.Unix()):
		d.Summary = "Above the limit for the last hour."
	case len(cs) == 0:
		d.Summary = "Below the limit for the last hour."
	case cs[0].up:
		d.Summary = "Above the limit since " + d.Rows[0].Clock + "."
	default:
		d.Summary = "Below the limit since " + d.Rows[0].Clock + "."
	}
	return d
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
	flag.Parse()
	now, loc, err := clock(time.Now, *start, *speed, *utc)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// One frame per real second whatever -speed is, as in examples/dashboard:
	// at -speed 5 each frame moves the chart five seconds on.
	err = run(ctx, *addr, newServer(now, loc, time.Second).routes())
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
		Handler: h,
		// Every request's context derives from ctx, so Ctrl-C ends the
		// open streams too; Shutdown alone waits for them to go idle,
		// which a stream never does.
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		// hx.Stream pushes the write deadline ahead on every message, so
		// a stream outlives WriteTimeout while other responses keep it.
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  2 * time.Minute,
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
	if err := srv.Shutdown(shutdown); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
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
