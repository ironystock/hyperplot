// Command small-multiples shows one live chart per region, side by side, on
// the same axes.
//
//	go run ./examples/recipes/small-multiples            # http://localhost:8080
//	go run ./examples/recipes/small-multiples -addr :9000
//	go run ./examples/recipes/small-multiples -now 2026-03-03T14:00:00Z -utc   # clock starts there, keeps running; UTC times
//
// The pattern (docs/htmx.md, "Small multiples", and docs/DESIGN.md): twelve
// lines in one chart cannot be told apart, and one chart per region with its
// own axis cannot be compared. plot.Align takes the regions' charts and
// returns copies with one x domain, one y domain, one color per series name
// and plots of one size, and the page puts them in one <figure> with one
// legend. Each panel stays a chart of its own, with its own name, tooltip,
// keyboard reading and table.
//
// The figure is one polling element: when a region's spend outgrows the
// shared y axis, every panel must be drawn again, so they always travel
// together. hx-ptag makes a poll with no news an empty 304. A drag across
// any panel (hx-plot-brush.js) redraws all of them zoomed to that range,
// as in the brush-zoom recipe, which explains that part.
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
	"slices"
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
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self' https://cdn.jsdelivr.net/npm/htmx.org@4.0.2/dist/; " +
	"style-src 'self'; img-src 'self' data:; connect-src 'self'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

const (
	res       = 10 * time.Second // the data's resolution
	live      = 30 * time.Minute // the unzoomed window
	history   = 6 * time.Hour    // how far back a zoom may reach
	minZoom   = time.Minute      // a shorter range is widened around its middle
	maxPoints = 60               // a line has at most this many points
	localTime = "2006-01-02T15:04:05"
)

// services are the lines, the same in every panel. Each pins its Slot, which
// is its color everywhere: in every panel and in the page's legend, whether
// a region has the service or not. (Without pins Align picks one slot per
// name itself.)
var services = []struct {
	Name string
	Slot int // Line.Slot, and the class hp-sN of its key in page.html
}{
	{"Compute", 1},
	{"Storage", 2},
	{"Network", 3},
}

// regions are the panels, in the page's order.
var regions = []struct {
	ID, Name string
	Spend    map[string]float64 // the usual spend per service, in $ an hour; no entry: not used there
}{
	{"spend-eu", "EU", map[string]float64{"Compute": 42, "Storage": 14, "Network": 7}},
	{"spend-us", "US", map[string]float64{"Compute": 76, "Storage": 23, "Network": 12}},
	{"spend-apac", "APAC", map[string]float64{"Compute": 34, "Storage": 11, "Network": 5}},
	{"spend-latam", "LATAM", map[string]float64{"Compute": 18, "Storage": 6}},
}

type server struct {
	now func() time.Time
	loc *time.Location // the charts' time zone, also for datetime-local input
}

func newServer(now func() time.Time, loc *time.Location) *server {
	return &server{now: now, loc: loc}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET /panels", s.panels)
	mux.Handle("GET /static/hx-plot.js", client.Handler())
	mux.Handle("GET /static/hx-plot-brush.js", client.BrushHandler())
	mux.HandleFunc("GET /static/hx-plot.css", css(plot.Stylesheet()))
	mux.HandleFunc("GET /static/app.css", css(appCSS))
	return securityHeaders(mux)
}

// zoom is a fixed window; the zero zoom is the live, sliding one.
type zoom struct{ from, to time.Time }

// query is the zoom's canonical form, "from=…&to=…", or "" when live.
func (z zoom) query() string {
	if z.from.IsZero() {
		return ""
	}
	return url.Values{"from": {z.from.Format(time.RFC3339)}, "to": {z.to.Format(time.RFC3339)}}.Encode()
}

// newZoom turns an ordered range into a window we can draw: clipped to the
// data we keep, at least minZoom long, in whole seconds. ok is false when
// the range lies wholly outside the data.
func (s *server) newZoom(t0, t1 time.Time) (z zoom, ok bool) {
	latest := s.now().Truncate(res)
	oldest := latest.Add(-history)
	if t1.Before(t0) || t0.After(latest) || t1.Before(oldest) {
		return zoom{}, false
	}
	if t0.Before(oldest) {
		t0 = oldest
	}
	if t1.After(latest) {
		t1 = latest
	}
	// A drag of a few pixels is a brush of a few seconds, which may hold
	// no point at all. Widen it around its middle rather than refuse it,
	// as the dashboard and the Python and Node examples do: the reader
	// sees the zoom happen and the status line says what it shows.
	if t1.Sub(t0) < minZoom {
		t0 = t0.Add(t1.Sub(t0)/2 - minZoom/2)
		t1 = t0.Add(minZoom)
		if t1.After(latest) {
			t0, t1 = latest.Add(-minZoom), latest
		}
		if t0.Before(oldest) {
			t0, t1 = oldest, oldest.Add(minZoom)
		}
	}
	return zoom{t0.UTC().Truncate(time.Second), t1.UTC().Truncate(time.Second)}, true
}

// page serves the live view, a pushed or bookmarked zoom (from, to), and
// the from/to form submitted without script (hp-x0, hp-x1).
func (s *server) page(w http.ResponseWriter, r *http.Request) {
	z, ok := s.brushed(r)
	if !ok {
		z, _ = s.fromQuery(r) // live when it cannot be drawn as it is
	}
	var b bytes.Buffer
	if err := s.execute(&b, "page", z); err != nil {
		log.Print(err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	writeHTML(w, b.Bytes())
}

// panels serves the polls, the brush, the form and "Back to live".
func (s *server) panels(w http.ResponseWriter, r *http.Request) {
	// A brush and a poll share this URL; the brush has hp-x0 and hp-x1.
	if _, brush := hx.Brushed(r); brush {
		z, ok := s.brushed(r)
		if !ok {
			// spec/spec.md §5.3: ignore a brush that does not parse (or
			// that lies wholly outside the data, or is another chart's).
			// htmx swaps nothing for a 204, so the panels stay as they were.
			w.WriteHeader(http.StatusNoContent)
			return
		}
		s.zoomTo(w, z)
		return
	}
	if r.FormValue("zoom") == "out" { // "Back to live"
		s.zoomTo(w, zoom{})
		return
	}
	// A poll. Its URL carries the range of a zoomed figure; the answer is
	// every panel, which innerMorph swaps into the polling element.
	z, ok := s.fromQuery(r)
	if !ok && (r.FormValue("from") != "" || r.FormValue("to") != "") {
		// A zoomed poll whose range has aged out of the data (or was edited
		// by hand): keep the frame, as in the brush-zoom recipe.
		w.WriteHeader(http.StatusNoContent)
		return
	}
	b, err := s.panelsHTML(z)
	if err != nil {
		log.Printf("%s: %v", r.URL.Path, err)
		w.WriteHeader(http.StatusNoContent) // keep the last good panels
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	// One tag for the whole figure: the same data gives the same bytes, so
	// a poll between two points is a bodiless 304 (the polling-ptag recipe).
	if hx.CheckPTag(w, r, hx.Tag(b)) {
		return
	}
	writeHTML(w, b)
}

// brushed reads hp-x0 and hp-x1. Every panel has the same x domain, so a
// brush of any of them names the same range, and hp-chart only has to be
// one of ours. Brush.TimesIn orders the ends and reads datetime-local
// values in the charts' zone.
func (s *server) brushed(r *http.Request) (zoom, bool) {
	b, ok := hx.Brushed(r)
	if !ok || (b.Chart != "" && !isPanel(b.Chart)) {
		return zoom{}, false
	}
	t0, t1, err := b.TimesIn(s.loc)
	if err != nil {
		return zoom{}, false
	}
	return s.newZoom(t0, t1)
}

func isPanel(id string) bool {
	for _, r := range regions {
		if r.ID == id {
			return true
		}
	}
	return false
}

// fromQuery reads the canonical from and to that zoomTo pushed and put in
// the polling element's hx-get. They are drawn exactly as they are, never
// clipped again, so every poll of a zoom shows the same window. ok is false
// (and the zoom live) when they are missing or not canonical, or once the
// window has started to leave the data we keep.
func (s *server) fromQuery(r *http.Request) (zoom, bool) {
	t0, err0 := time.Parse(time.RFC3339, r.FormValue("from"))
	t1, err1 := time.Parse(time.RFC3339, r.FormValue("to"))
	if err0 != nil || err1 != nil {
		return zoom{}, false
	}
	z, ok := s.newZoom(t0, t1)
	if !ok || !z.from.Equal(t0) || !z.to.Equal(t1) {
		return zoom{}, false
	}
	return z, true
}

// zoomTo answers a zoom in or out with the whole polling element, whose
// hx-get carries the range, plus the toolbar as an <hx-partial>. It sends no
// HX-PTag, which would name the element's content rather than this answer's.
func (s *server) zoomTo(w http.ResponseWriter, z zoom) {
	var b, bar bytes.Buffer
	err := s.execute(&b, "figure-body", z)
	if err == nil {
		err = s.execute(&bar, "toolbar", z)
	}
	if err != nil {
		log.Print(err)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// The toolbar holds the polite status line (spec/spec.md §5.5) and
	// the form's from/to values; htmx swaps it after the main swap.
	b.Write(hx.Partial("#zoom-bar", "innerMorph", bar.Bytes()))
	// The page URL of this view, not the fragment's (spec/spec.md §5.3).
	push := "/"
	if q := z.query(); q != "" {
		push += "?" + q
	}
	w.Header().Set("HX-Push-Url", push)
	w.Header().Set("Cache-Control", "no-cache")
	writeHTML(w, b.Bytes())
}

// panel is one region's chart and its table.
type panel struct {
	Name       string
	Empty      bool          // no point in the range
	SVG, Table template.HTML // trusted: hyperplot escapes everything it renders
}

// empty reports whether no line of a panel has a point to show. The panel is
// drawn all the same, on the shared axes, and the page says why it is blank.
func empty(c plot.Chart) bool {
	for _, m := range c.Marks {
		if slices.ContainsFunc(m.(plot.Line).Y, func(v float64) bool { return !math.IsNaN(v) }) {
			return false
		}
	}
	return true
}

// panelsHTML renders what the polling element holds: every panel.
func (s *server) panelsHTML(z zoom) ([]byte, error) {
	charts, err := s.charts(z)
	if err != nil {
		return nil, err
	}
	list := make([]panel, len(charts))
	for i := range charts {
		svg, err := charts[i].HTML()
		if err != nil {
			return nil, err
		}
		table, err := charts[i].Table()
		if err != nil {
			return nil, err
		}
		list[i] = panel{Name: regions[i].Name, Empty: empty(charts[i]), SVG: svg, Table: table}
	}
	var b bytes.Buffer
	if err := page.ExecuteTemplate(&b, "panels", list); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// view fills page.html's templates. html/template escapes every string.
type view struct {
	Panels   template.HTML // the output of the "panels" template
	Tag      string        // seeds hx-ptag, so the first poll can be a 304
	URL      string        // the polling element's hx-get
	Services any           // the legend
	Count    int
	Zoomed   bool
	Status   string
	From, To string // datetime-local values in the charts' zone
}

// execute renders one of page.html's templates for zoom z.
func (s *server) execute(w io.Writer, name string, z zoom) error {
	b, err := s.panelsHTML(z)
	if err != nil {
		return err
	}
	v := view{
		Panels: template.HTML(b), Tag: hx.Tag(b), URL: "/panels",
		Services: services, Count: len(regions), Zoomed: !z.from.IsZero(),
	}
	from, to := z.from, z.to
	if v.Zoomed {
		v.URL += "?" + z.query()
		v.Status = "Zoomed to " + from.In(s.loc).Format("3:04:05 PM") + " to " + to.In(s.loc).Format("3:04:05 PM") + "."
	} else {
		from, to = s.window()
		v.Status = "Live: the last 30 minutes."
	}
	v.From, v.To = from.In(s.loc).Format(localTime), to.In(s.loc).Format(localTime)
	return page.ExecuteTemplate(w, name, v)
}

// step is the time between two points of a range: res, or a multiple that
// keeps a line to maxPoints.
func step(d time.Duration) time.Duration {
	return res * time.Duration(math.Ceil(float64(d)/float64(maxPoints*res)))
}

// window is the live window. It moves a whole step at a time, so the polls
// in between draw the same bytes.
func (s *server) window() (from, to time.Time) {
	to = s.now().Truncate(step(live))
	return to.Add(-live), to
}

// charts is the figure: one chart per region over a zoom, or over the live
// window, set on the same axes by plot.Align.
func (s *server) charts(z zoom) ([]plot.Chart, error) {
	from, to := z.from, z.to
	if from.IsZero() {
		from, to = s.window()
	}
	step := step(to.Sub(from))
	latest := s.now().Truncate(res)
	// One point beyond each end is drawn too (clipped), so the lines reach
	// both edges (spec/spec.md §4.4).
	var xs plot.Times
	for t := from.Truncate(step).Add(-step); !t.After(latest) && !t.After(to.Add(step)); t = t.Add(step) {
		xs = append(xs, t)
	}
	charts := make([]plot.Chart, len(regions))
	for i, r := range regions {
		var lines []plot.Mark
		for _, sv := range services {
			usual, ok := r.Spend[sv.Name]
			if !ok {
				continue // the panel has one line less; the others keep their colors
			}
			ys := make([]float64, len(xs))
			for j, t := range xs {
				ys[j] = spend(r.Name, sv.Name, usual, t)
			}
			lines = append(lines, plot.Line{Name: sv.Name, X: xs, Y: ys, Slot: sv.Slot})
		}
		charts[i] = plot.Chart{
			ID:    r.ID, // stable, so polls and zooms morph each panel in place
			Title: "Spend, " + r.Name,
			// What a screen reader needs to know beyond the name: where the
			// panel stands, and that heights compare from one to the next.
			Description: fmt.Sprintf("Panel %d of %d; the same time axis and the same spend axis in all %d panels.",
				i+1, len(regions), len(regions)),
			Animate:  true,
			Width:    380,
			Height:   200,
			Location: s.loc,
			// The page has one legend for all the panels, so none draws its own,
			// nor labels at the ends of its lines, which only some would have
			// room for.
			Legend:       plot.LegendHide,
			DirectLabels: plot.DirectLabelsHide,
			X:            plot.Axis{TimeDomain: [2]time.Time{from, to}},
			Y:            plot.Axis{Zero: true, Format: dollars},
			Marks:        lines,
		}
		if empty(charts[i]) {
			charts[i].Description += " No data in this range."
		}
	}
	// The y domain is the least that holds every region's own. Nothing else
	// here says that a busy US draws the other panels' lines lower.
	return plot.Align(charts, plot.ShareXY)
}

func dollars(v float64) string { return "$" + strconv.FormatFloat(v, 'f', -1, 64) }

// spend is a service's spend in one region at one time, a pure function of
// both. The US runs a batch job for four minutes in every hour, which moves
// the shared y axis while the window holds it; APAC's billing feed goes
// quiet for eight, which leaves a gap (NaN is missing), not a zero.
func spend(region, service string, usual float64, t time.Time) float64 {
	b := t.Unix() / int64(res/time.Second)
	minute := t.UTC().Minute()
	if region == "APAC" && minute >= 10 && minute < 18 {
		return math.NaN()
	}
	v := usual * (1 + 0.12*math.Sin(float64(b)/30+usual) + 0.1*noise(region+service, b))
	if region == "US" && service == "Compute" && minute >= 25 && minute < 29 {
		v *= 2.1
	}
	return math.Round(v*10) / 10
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
