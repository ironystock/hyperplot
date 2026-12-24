// Command showcase is two whole pages drawn by hyperplot, to show how far
// server-rendered charts go when the page around them is designed too.
//
//	go run ./examples/showcase              # http://localhost:8080
//	go run ./examples/showcase -addr :9000
//	go run ./examples/showcase -now 2026-12-24T20:02:00Z -utc
//	go run ./examples/showcase -speed 10    # simulated time runs 10x faster
//
// /launch is Launch night: a rocket's ascent told live. One server-sent
// event stream moves seven charts, a clock and a flight log together; drag
// over a stretch to zoom in on it, or click an event to read about it. The
// flight is simulated, and a new count starts every twelve minutes on the
// clock, from the full hour.
//
// /light is A year of light: an almanac of the sun and the moon for a
// place, a date and a year of the reader's choice. Everything is computed
// here, with the standard library. Every choice is a field of one plain GET
// form, so it works without JavaScript, and has an address of its own.
//
// -now starts the clock at that instant and -utc makes "today" the date in
// UTC, so a recording looks the same on any machine: the same request at
// the same second of the clock gives the same bytes. -now anchors the clock
// rather than freezing it.
//
// The pages load htmx and its SSE extension from a CDN, so a browser needs
// network access; the server uses only the standard library and this
// module.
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
	speed := flag.Float64("speed", 1, "how many times faster than real time the clock runs, in (0, 1000]")
	start := flag.String("now", "", "start the clock at this RFC 3339 time; it keeps running from there (default: the real time)")
	utc := flag.Bool("utc", false, "take today's date in UTC instead of the local time zone")
	flag.Parse()
	logger := log.New(os.Stderr, "showcase: ", log.LstdFlags)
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

// run serves the pages on addr until ctx is canceled, then shuts down
// gracefully. Open SSE streams end when ctx does, because every request
// context derives from it. now is the simulated clock and loc the time
// zone of today's date.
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

// newHTTPServer configures the http.Server. The timeouts drop clients that
// trickle in a request or stop reading a response. They don't cut off the
// launch stream: net/http clears the read deadline once it has read the
// request, and hx.Stream moves the write deadline 30 seconds ahead on
// every message.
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
// time, it does not freeze it. Today's date is that of UTC with utc, else of
// the local zone.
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
