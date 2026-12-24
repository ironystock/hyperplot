// Command variants is a live gallery: one page per chart type, each card
// a chart beside the Go code that drew it and the modes it demonstrates,
// static or live (a sliding window over SSE, polling with content tags),
// interactive (select to a detail panel, brush to zoom), sized
// (hx-plot:autosize, "both") or themed (light, dark, Trace), all under a
// strict Content Security Policy.
//
//	go run ./examples/variants            # http://localhost:8080
//	go run ./examples/variants -addr :9000
//	go run ./examples/variants -now 2026-03-03T14:00:00Z -utc   # clock starts there, keeps running; UTC times
//	go run ./examples/variants -out out/variants -now 2026-03-03T14:00:00Z -utc   # write static files and exit
//
// The index (/) is a chart type × mode matrix: each cell links to the
// card that shows the mode, or says why the type has none. Each page
// (/line, /area, /bar, /horizontal, /histogram, /waterfall, /box,
// /candle, /pie, /funnel, /treemap, /bullet, /gauge, /heatmap,
// /radar, /units, /dumbbell, /slope, /diverging, /scatter, /annotations, /compact)
// lives in its own file, which declares its cards in one Page value;
// variants.go lists the pages. A card's code is the source of the func
// it calls, cut out of the embedded file at startup (source.go), so
// code and chart cannot drift.
//
// With -out, every page is written as static HTML, once per scheme and
// palette, linked by file name, with the assets under static/; live cards
// are one frame at the clock's time, with a note that they are live when
// served. Add -now and -utc and every run writes the same bytes.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/ironystock/hyperplot/client"
	"github.com/ironystock/hyperplot/plot"
)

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
	// Every card is checked and drawn once here. One that fails stops the
	// program instead of leaving a hole in a page.
	s, err := build(pages, sources)
	if err != nil {
		log.Fatal(err)
	}
	if *out != "" {
		if err := export(*out, s, now, loc); err != nil {
			log.Fatal(err)
		}
		log.Printf("wrote %s", filepath.Join(*out, "index.html"))
		return
	}
	// Ctrl-C cancels ctx, and run shuts the server down cleanly. One
	// stream frame per real second whatever -speed is, as in
	// examples/dashboard: at -speed 5 each frame moves five seconds on.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err = run(ctx, *addr, newServer(s, now, loc, time.Second).routes())
	stop()
	if err != nil {
		log.Fatal(err)
	}
}

// export writes every page as static files: the index and each chart
// type's page, once per scheme and palette (index.html, line.html,
// line-dark.html, line-trace.html, line-trace-light.html, …), and the
// assets under static/. The clock is read once, so every live card of
// every file shows the same instant. Every URL is relative, so the
// directory works from any path on any host, or opened from disk.
func export(dir string, s *site, now func() time.Time, loc *time.Location) error {
	if err := os.MkdirAll(filepath.Join(dir, "static"), 0o755); err != nil {
		return err
	}
	type file struct {
		name string
		body []byte
	}
	files := []file{
		{"static/hx-plot.js", client.JS()},
		{"static/hx-plot.css", []byte(plot.Stylesheet())},
		{"static/trace.css", []byte(plot.TraceTheme().CSS())},
		{"static/app.css", []byte(appCSS)},
	}
	frame := Frame{Now: now(), Loc: loc}
	for _, p := range palettes {
		for _, sc := range schemes {
			v := view{site: s, frame: frame, theme: theme{sc.value, p.value}, href: exportHref, export: true, policy: exportPolicy}
			write := func(slug string, pv *pageView) error {
				var b bytes.Buffer
				if err := page.ExecuteTemplate(&b, "page", pv); err != nil {
					return err
				}
				files = append(files, file{exportHref(slug, v.theme), b.Bytes()})
				return nil
			}
			index := v.index()
			if err := write("", &index); err != nil {
				return err
			}
			for _, ps := range s.pages {
				pv, err := v.page(ps)
				if err == nil {
					err = write(ps.Slug, &pv)
				}
				if err != nil {
					return fmt.Errorf("%s: %w", ps.Slug, err)
				}
			}
		}
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(f.name)), f.body, 0o644); err != nil {
			return err
		}
	}
	return nil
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
