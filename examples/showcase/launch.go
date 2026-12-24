package main

import (
	"bytes"
	"context"
	"errors"
	"html/template"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// Launch night: /launch is the page, /launch/flight its live part, and
// /launch/stream the server-sent events that move it.

// view is what a reader has chosen: a stretch of the flight to look at,
// and an event to read about. The zero view follows the flight.
type view struct {
	From, To int // seconds of flight; both zero for the live window
	Event    string
}

func (v view) zoomed() bool { return v.From != v.To }

// minZoom is the shortest stretch to look at, in seconds.
const minZoom = 10

// zoomTo returns v zoomed to the seconds from a to b, in either order, as
// far as the flight has them. It reports false when it has none of them.
func (v view) zoomTo(a, b int) (view, bool) {
	a, b = min(a, b), max(a, b)
	if b < countFrom || a > flightEnd {
		return v, false
	}
	a, b = max(a, countFrom), min(b, flightEnd)
	if short := minZoom - (b - a); short > 0 {
		a = max(countFrom, a-short/2)
		b = min(flightEnd, a+minZoom)
		a = b - minZoom
	}
	v.From, v.To = a, b
	return v, true
}

// viewOf reads the view in q, the parameters of an address. What is not
// valid is left out, so any address shows a page.
func viewOf(q url.Values) view {
	var v view
	if e, ok := eventByKey(q.Get("event")); ok {
		v.Event = e.Key
	}
	from, ok1 := parseCount(q.Get("from"))
	to, ok2 := parseCount(q.Get("to"))
	if ok1 && ok2 {
		v, _ = v.zoomTo(from, to)
	}
	return v
}

// query writes v as the parameters of an address, the inverse of viewOf.
func (v view) query() string {
	q := url.Values{}
	if v.zoomed() {
		q.Set("from", strconv.Itoa(v.From))
		q.Set("to", strconv.Itoa(v.To))
	}
	if v.Event != "" {
		q.Set("event", v.Event)
	}
	return q.Encode()
}

func (v view) page() string     { return address("/launch", v.query()) }
func (v view) fragment() string { return address("/launch/flight", v.query()) }

func address(path, query string) string {
	if query == "" {
		return path
	}
	return path + "?" + query
}

// flightClock returns where the flights stand at now: the liftoff of the
// one that is on, and its second. A flight takes 12 minutes from its count
// to the next one's, so a count starts on every full hour.
func flightClock(now time.Time) (liftoff time.Time, t int) {
	into := int((now.Unix()%cycle + cycle) % cycle)
	t = into + countFrom
	return time.Unix(now.Unix()-int64(t), 0).UTC(), t
}

// moment returns what v shows at now. A reader who has not zoomed sees the
// booster's flight while it lasts, and then all of it.
func (v view) moment(now time.Time) moment {
	liftoff, t := flightClock(now)
	m := moment{Liftoff: liftoff, T: t, From: countFrom, To: flightEnd}
	switch {
	case v.zoomed():
		m.From, m.To = v.From, v.To
	case t <= 180:
		m.To = 190
	}
	return m
}

// gestureView returns the view a request asks for: v, the one in its
// parameters, changed by a brush or a click on a chart. ok is false for a
// gesture that means nothing, such as a click where nothing happened.
func gestureView(r *http.Request, now time.Time) (v view, ok bool) {
	v = viewOf(r.URL.Query())
	liftoff, _ := flightClock(now)
	second := func(t time.Time) int {
		// Bound the range before converting: a hand-written one may lie
		// thousands of years away.
		return int(math.Round(max(-1e6, min(1e6, t.Sub(liftoff).Seconds()))))
	}
	if b, brushed := hx.Brushed(r); brushed {
		t0, t1, err := b.Times()
		if err != nil {
			return v, false
		}
		return v.zoomTo(second(t0), second(t1))
	}
	if sel, selected := hx.Selected(r); selected {
		if e, found := eventByKey(sel.Key); found { // on an event's dot
			v.Event = e.Key
			return v, true
		}
		at, err := sel.Time()
		if err != nil {
			return v, false
		}
		for _, e := range events() { // on another chart, at an event's second
			if e.At == second(at) {
				v.Event = e.Key
				return v, true
			}
		}
		return v, false
	}
	return v, true
}

// ---- What the page shows ----------------------------------------------------

type launchPage struct {
	Status string
	Live   launchLive
}

// launchLive is everything that moves: the whole of one stream message.
type launchLive struct {
	View   view
	Stream string // the address of the stream; "" in the page itself
	Clock  string
	Now    string // the event the flight is in
	Next   string // the next one, and how long until then
	Zoom   zoomBar

	Altitude, Gauge, Propellant template.HTML
	Strips                      []figure
	Facts                       []fact
	Story                       story
	Log                         []logLine
}

type figure struct {
	Name, Note string
	SVG        template.HTML
}

type fact struct{ Name, Value, Unit string }

type zoomBar struct {
	On       bool
	From, To string
	Event    string
	Live     link // back to the live window
}

// link is an address twice: as a page for a plain click, and as the part
// of the page that htmx swaps in.
type link struct{ Page, Fragment string }

func (v view) link() link { return link{v.page(), v.fragment()} }

type story struct {
	Heading string // what the panel is: the news, or an event the reader chose
	Name    string
	Text    string
	When    string
	Facts   []fact
	Pinned  bool
	Follow  link // back to the news
}

type logLine struct {
	Key, Time, Late, Name string
	Altitude, Speed       string
	State                 string // "past", "now" or "ahead"
	Reading               bool   // the panel is about this one
	Link                  link
}

func duration(s int) string {
	return strconv.Itoa(s/60) + ":" + strconv.Itoa(s%60/10) + strconv.Itoa(s%10)
}

// launchView renders all that moves for v at now, for a page area width
// pixels wide.
func launchView(v view, now time.Time, width float64) (launchLive, error) {
	m := v.moment(now)
	_, actual := flights()
	r := actual.at(m.T)
	last, next, more := latest(m.T)

	d := launchLive{
		View: v, Clock: count(m.T), Now: last.Name,
		Zoom: zoomBar{On: v.zoomed(), From: count(m.From), To: count(m.To), Event: v.Event, Live: view{Event: v.Event}.link()},
		Facts: []fact{
			{"Altitude", tick(r.Altitude), "km"},
			{"Climbing", thousands(toTen(max(0, r.Climb))), "km/h"},
			{"From the pad", thousands(r.Downrange), "km"},
			{"Engines", strconv.Itoa(r.Burning), "burning"},
		},
		Story: storyOf(v, m, last),
	}
	switch wait := m.expected(next) - m.T; {
	case !more:
		d.Next = "The next count starts in " + duration(flightEnd-m.T)
	case wait <= 0:
		d.Next = "Next: " + next.Name + ", any second now"
	default:
		d.Next = "Next: " + next.Name + ", in " + duration(wait)
	}
	for _, e := range events() {
		if e.Surprise && e.At > m.T {
			continue
		}
		l := logLine{Key: e.Key, Name: e.Name, Time: count(m.expected(e)), State: "ahead", Reading: e.Key == v.Event}
		if e.At <= m.T {
			at := actual.at(e.At)
			l.State, l.Altitude, l.Speed = "past", tick(at.Altitude), thousands(toTen(at.Speed))
			if late := e.At - e.Plan; late > 0 && !e.Surprise {
				l.Late = strconv.Itoa(late) + " s late"
			}
			if e.Key == last.Key {
				l.State = "now"
			}
		}
		l.Link = view{v.From, v.To, e.Key}.link()
		d.Log = append(d.Log, l)
	}

	main, side := columns(width)
	height := 380.0
	if main < 560 {
		height = 280
	}
	strips := stripCharts(m, main)
	d.Strips = []figure{
		{Name: "Speed", Note: "km/h"},
		{Name: "Off the plan", Note: "km above or below the planned altitude"},
		{Name: "Load", Note: "g, what a passenger would feel"},
		{Name: "Air pressure", Note: "kPa on the nose"},
	}
	var err error
	draw := func(c *plot.Chart) template.HTML {
		svg, e := c.HTML()
		err = errors.Join(err, e)
		return svg
	}
	d.Altitude = draw(altitudeChart(m, main, height))
	d.Gauge = draw(speedGauge(m, side))
	d.Propellant = draw(propellantChart(m, side))
	for i, c := range strips {
		d.Strips[i].SVG = draw(c)
	}
	return d, err
}

// columns returns the widths of the main column and the side column in a
// page area of the given width. launch.css lays the page out with the same
// numbers, as container queries, so that every chart is drawn at the size
// it has on the screen from the one width the browser reports (hp-w).
func columns(width float64) (main, side float64) {
	switch {
	case width >= 900:
		side = math.Floor((width - 40) / 3)
		return width - 40 - side, side
	case width >= 560:
		return width, math.Floor((width - 32) / 2)
	}
	return width, width
}

func storyOf(v view, m moment, last event) story {
	e, pinned := eventByKey(v.Event)
	if !pinned {
		e = last
	}
	s := story{Heading: "Latest", Name: e.Name, Text: e.Story, When: count(m.expected(e)), Pinned: pinned, Follow: view{From: v.From, To: v.To}.link()}
	if pinned {
		s.Heading = "From the flight log"
	}
	if e.At > m.T {
		if e.Surprise { // a link from an earlier flight must not give it away
			s.Name, s.Text, s.When = "Not yet", "Nothing to read here so far. Keep watching.", ""
			return s
		}
		s.When = "planned for " + s.When
		return s
	}
	_, actual := flights()
	r := actual.at(e.At)
	s.When = "at " + s.When
	s.Facts = []fact{
		{"Altitude", tick(r.Altitude), "km"},
		{"Speed", thousands(toTen(r.Speed)), "km/h"},
		{"Off the plan", strconv.FormatFloat(offPlan(e.At)+0, 'f', 1, 64), "km"},
	}
	return s
}

// ---- Handlers ---------------------------------------------------------------

// launch serves the page. Everything the live part shows is in it already,
// so a reader without JavaScript sees the flight as it was when the page
// was sent.
func (s *server) launch(w http.ResponseWriter, r *http.Request) {
	live, err := launchView(viewOf(r.URL.Query()), s.now(), firstWidth(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "launch", launchPage{Live: live})
}

// launchFlight serves the live part with its stream: when the page has
// loaded or changed its width, and for every zoom and every event the
// reader picks. The stream's address names what it shows, so a new choice
// needs a new stream element. It must replace the old one with a plain
// innerHTML swap: morphing a new hx-sse:connect address into a connected
// element leaves the old stream open (docs/htmx.md, "htmx 4 gotchas").
func (s *server) launchFlight(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	v, ok := gestureView(r, now)
	if !ok {
		w.WriteHeader(http.StatusNoContent) // htmx swaps nothing
		return
	}
	width := chartWidth(r)
	live, err := launchView(v, now, width)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	q, _ := url.ParseQuery(v.query())
	q.Set(hx.ParamWidth, strconv.FormatFloat(width, 'f', -1, 64))
	live.Stream = address("/launch/stream", q.Encode())

	var b bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&b, "flight", live); err != nil {
		s.fail(w, r, err)
		return
	}
	// A new choice goes into the address bar and is announced. A request
	// for a new width shows what the address already says.
	if before, err := url.Parse(r.Header.Get("HX-Current-URL")); err == nil && viewOf(before.Query()) != v {
		w.Header().Set("HX-Push-Url", v.page())
		b.Write(hx.Partial("#status", "innerHTML", []byte(template.HTMLEscapeString(announce(viewOf(before.Query()), v)))))
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeHTML(w, b.Bytes())
}

// announce says what changed from one view to the next.
func announce(before, v view) string {
	switch e, _ := eventByKey(v.Event); {
	case v.zoomed() && (before.From != v.From || before.To != v.To):
		return "Showing " + count(v.From) + " to " + count(v.To) + "."
	case before.zoomed() && !v.zoomed():
		return "Showing the flight live."
	case e.Key != "":
		return "Reading about " + e.Name + "."
	}
	return "Following the flight."
}

// launchStream sends the live part once a second until the reader leaves.
// A message's id is its second, so a reader who reconnects is not sent the
// second they already have.
func (s *server) launchStream(w http.ResponseWriter, r *http.Request) {
	v, width := viewOf(r.URL.Query()), chartWidth(r)
	stream, err := hx.NewStream(w, r)
	if err != nil {
		// Not an event stream: tell htmx to swap nothing, and hx-sse to
		// back off before it tries again.
		s.logger.Printf("%s %s: %v", r.Method, r.URL.Path, err)
		w.Header().Set("HX-Reswap", "none")
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if err := stream.Retry(2 * time.Second); err != nil {
		s.streamEnded(err)
		return
	}
	sent, event := stream.LastEventID(), ""
	send := func() error {
		now := s.now()
		id := strconv.FormatInt(now.Unix(), 10)
		if id == sent {
			return nil
		}
		live, err := launchView(v, now, width)
		var b bytes.Buffer
		if err == nil {
			err = s.tmpl.ExecuteTemplate(&b, "live", live)
		}
		if err != nil {
			s.logger.Printf("launch stream: %v", err)
			return nil // skip the frame and keep the stream open
		}
		// Events are announced as they happen; the ticking clock is not.
		if event != "" && event != live.Now {
			b.Write(hx.Partial("#status", "innerHTML", []byte(template.HTMLEscapeString(live.Clock+": "+live.Now+"."))))
		}
		sent, event = id, live.Now
		return stream.SendID(id, b.Bytes())
	}
	tick := time.NewTicker(s.tick)
	defer tick.Stop()
	for {
		if err := send(); err != nil {
			s.streamEnded(err)
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
		}
	}
}

// streamEnded logs why a stream failed, unless the reader simply left.
func (s *server) streamEnded(err error) {
	if !errors.Is(err, context.Canceled) {
		s.logger.Printf("launch stream: %v", err)
	}
}
