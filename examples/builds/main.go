// Command builds is a CI analytics page: simulated builds of three
// pipelines, drawn as server-side SVG by hyperplot and kept current by
// htmx 4 and the hx-plot extension.
//
//	go run ./examples/builds              # http://localhost:8080
//	go run ./examples/builds -addr :9000
//	go run ./examples/builds -speed 60    # builds finish 60x faster
//	go run ./examples/builds -now 2026-03-04T15:00:00Z -utc
//
// -now starts the simulated clock at that instant and -utc draws times in
// UTC, so a recording looks the same on any machine. -now anchors the
// clock rather than freezing it: it runs on from there at -speed, so
// builds keep finishing.
//
// It is analytical rather than streaming: nothing is pushed, and the
// charts change only when a build finishes. That makes it a good fit for
// polling with content tags (hx-ptag): every chart polls its URL, the
// server hashes the render with hx.Tag, and while no build has finished
// hx.CheckPTag answers with a bodiless 304 that htmx does not swap.
//
//   - Build durations is a scatter, one series per pipeline, with the slow
//     outliers labeled by build number. Drag across it to zoom (brush,
//     spec/spec.md §5.3); the zoom becomes the page URL, so Back undoes it.
//   - Builds per day stacks passed and failed builds. Click a segment (or
//     focus a day and press Enter, or use the day links) to list that
//     day's builds (select, spec/spec.md §5.2).
//   - Duration trends are small multiples, one per pipeline, with daily
//     p50 and p95 lines; the server picks the column count from the
//     container's width.
//   - One filter form (range, pipelines, branch) re-renders all of it with
//     one hx-get and innerMorph. Each pipeline pins a color slot, so it
//     keeps its color whichever others are shown.
//
// The page loads htmx and its hx-ptag extension from a CDN, so a browser
// needs network access; the server uses only the standard library.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "address to listen on")
	speed := flag.Float64("speed", 1, "how many times faster than real time the simulated clock runs, in (0, 1000], so builds finish sooner")
	start := flag.String("now", "", "start the simulated clock at this RFC 3339 time; it keeps running from there (default: the real time)")
	utc := flag.Bool("utc", false, "render times in UTC instead of the local time zone")
	flag.Parse()
	logger := log.New(os.Stderr, "builds: ", log.LstdFlags)
	now, loc, err := clock(time.Now, *start, *speed, *utc)
	if err != nil {
		logger.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *addr, now, loc, logger); err != nil {
		logger.Fatal(err)
	}
}

// run serves the page on addr until ctx is canceled, then shuts down
// gracefully. now is the simulated clock and loc the time zone the charts
// are drawn in.
func run(ctx context.Context, addr string, now func() time.Time, loc *time.Location, logger *log.Logger) error {
	s, err := newServer(logger)
	if err != nil {
		return err
	}
	s.now, s.loc = now, loc
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	srv := newHTTPServer(ctx, s.routes(), logger)
	logger.Printf("listening on http://%s", displayAddr(ln.Addr()))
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

// newHTTPServer configures the http.Server, with timeouts that bound slow
// clients: ReadHeaderTimeout and ReadTimeout drop one that trickles in its
// request, WriteTimeout one that stops reading a response. Every request
// context derives from ctx.
func newHTTPServer(ctx context.Context, h http.Handler, logger *log.Logger) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ErrorLog:          logger,
	}
}

// clock turns the -now, -speed and -utc flags into the server's clock and
// time zone. The clock starts at start, an RFC 3339 time (the wall time
// when start is empty), and runs speed times faster than wall: -now anchors
// time, it does not freeze it. Times are drawn in UTC with utc, else in the
// local zone.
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

// displayAddr turns a wildcard listen address into one a browser can open.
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
