package main

import (
	"bufio"
	"context"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// TestFlightAgrees checks that the numbers on the page belong to one
// flight: the altitude is what the climb adds up to, the distance what the
// speed along the ground does, and the speed no more than the propellant
// burned can give.
func TestFlightAgrees(t *testing.T) {
	plan, actual := flights()
	for name, f := range map[string]*flight{"plan": plan, "actual": actual} {
		if len(f.readings) != cycle+1 {
			t.Fatalf("%s: %d readings, want %d", name, len(f.readings), cycle+1)
		}
		altitude, downrange := 0.0, 0.0
		for at := 1; at <= flightEnd; at++ {
			a, b := f.at(at-1), f.at(at)
			altitude += (a.Climb + b.Climb) / 2 / 3600
			if math.Abs(altitude-b.Altitude) > 0.05+b.Altitude*0.002 {
				t.Fatalf("%s at %s: altitude %.2f km, but the climb adds up to %.2f", name, count(at), b.Altitude, altitude)
			}
			ground := func(r reading) float64 {
				return math.Sqrt(max(0, r.Speed*r.Speed-r.Climb*r.Climb)) / 3600 * 6371 / (6371 + r.Altitude)
			}
			downrange += (ground(a) + ground(b)) / 2
			if math.Abs(downrange-b.Downrange) > 0.05+b.Downrange*0.002 {
				t.Fatalf("%s at %s: %.1f km from the pad, but the speed adds up to %.1f", name, count(at), b.Downrange, downrange)
			}
			// Fuel goes down while an engine burns, and at no other time.
			if burned := a.Booster+a.Upper > b.Booster+b.Upper; burned != (a.Burning > 0) && a.Burning == b.Burning {
				t.Errorf("%s at %s: %d engines burn, propellant %v and %v", name, count(at), a.Burning, a, b)
			}
			if b.Load > 4.01 || b.Altitude < 0 {
				t.Errorf("%s at %s: load %.2f g, altitude %.2f km", name, count(at), b.Load, b.Altitude)
			}
		}

		// Tsiolkovsky's rocket equation: the speed the propellant gives with
		// no gravity and no air. The rest is lost to both, and for a rocket
		// like this one the loss is known to be 1.3 to 2 km/s.
		end := f.at(flightEnd)
		full := booster.empty + booster.propellant + upper.empty + upper.propellant + payload + fairing
		atCutoff := full - booster.propellant*(1-f.at(f.when["separation"]).Booster/100)
		alone := upper.empty + upper.propellant + payload
		ideal := booster.exhaust*math.Log(full/atCutoff) + upper.exhaust*math.Log(alone/(alone-upper.propellant*(1-end.Upper/100)))
		if lost := ideal - end.Speed/3.6; lost < 1300 || lost > 2000 {
			t.Errorf("%s: the propellant is worth %.0f m/s and the orbit has %.0f: %.0f lost", name, ideal, end.Speed/3.6, lost)
		}

		// And the orbit is one: circular at its height.
		if want := math.Sqrt(gravity/(earthRadius+end.Altitude*1000)) * 3.6; math.Abs(end.Speed-want) > 15 ||
			math.Abs(end.Altitude-200) > 1 || math.Abs(end.Climb) > 5 || end.Upper <= 0 {
			t.Errorf("%s: ends at %.1f km, %.0f km/h (an orbit there needs %.0f), climbing %.1f, with %.1f%% left", name, end.Altitude, end.Speed, want, end.Climb, end.Upper)
		}
	}
}

// TestStoriesAreTrue checks the numbers that the events' texts state.
func TestStoriesAreTrue(t *testing.T) {
	_, actual := flights()
	at := func(key string) (int, reading) {
		e, ok := eventByKey(key)
		if !ok {
			t.Fatalf("no event %q", key)
		}
		return e.At, actual.at(e.At)
	}
	full := booster.empty + booster.propellant + upper.empty + upper.propellant + payload + fairing
	cutoff, _ := at("cutoff")
	second, _ := at("second-stage")
	orbit, orbiting := at("orbit")
	half, halfway := at("half")
	_, space := at("space")
	radius := earthRadius + orbitHeight
	period := 2 * math.Pi * radius * math.Sqrt(radius/gravity) / 60
	for _, tt := range []struct {
		key, says string
		got       float64
		low, high float64
	}{
		{"liftoff", "562 tonnes", full / 1000, 561.5, 562.5},
		{"liftoff", "nine tenths of it propellant", (booster.propellant + upper.propellant) / full, 0.88, 0.93},
		{"liftoff", "only a quarter more", booster.thrustSea / (full * g0), 1.23, 1.3},
		{"cutoff", "For ten seconds", float64(second - cutoff), 9, 11},
		{"second-stage", "an eighth", upper.thrustVacuum / booster.thrustVacuum, 0.115, 0.135},
		{"second-stage", "more than six minutes", float64(orbit-second) / 60, 6, 6.5},
		{"space", "a third", space.Speed / orbiting.Speed, 0.31, 0.35},
		{"half", "14,000 km/h", halfway.Speed, 13900, 14200},
		{"half", "half the time", float64(orbit-half) / float64(half), 0.4, 0.55},
		{"orbit", "28,050 km/h", orbiting.Speed, 28040, 28060},
		{"release", "every 88 minutes", period, 87.5, 88.6},
	} {
		if e, _ := eventByKey(tt.key); !strings.Contains(e.Story, tt.says) {
			t.Errorf("%s: the story no longer says %q: %s", tt.key, tt.says, e.Story)
		}
		if tt.got < tt.low || tt.got > tt.high {
			t.Errorf("%s: %q, but it is %.3f", tt.key, tt.says, tt.got)
		}
	}

	before := event{At: countFrom}
	for _, e := range events() {
		if e.At < before.At || e.At > flightEnd || e.Name == "" || e.Story == "" || !e.Surprise && e.Plan == 0 && e.Key != "liftoff" {
			t.Errorf("event %+v after %+v", e, before)
		}
		before = e
	}
	if lowest, _ := eventByKey("lowest"); offPlan(lowest.At) > -5 {
		t.Errorf("the lost engine costs only %.1f km", offPlan(lowest.At))
	}
	peak := 0.0
	maxq, _ := eventByKey("maxq")
	for s := range flightEnd {
		peak = max(peak, actual.at(s).Pressure)
	}
	if got := actual.at(maxq.At).Pressure; got < peak-0.05 {
		t.Errorf("max Q at %s has %.2f kPa, but the peak is %.2f", count(maxq.At), got, peak)
	}
}

func TestCount(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want int
		ok   bool
	}{
		{"172", 172, true},
		{"2:52", 172, true},
		{"T+02:52", 172, true},
		{" t+2:52 ", 172, true},
		{"-60", -60, true},
		{"T-01:00", -60, true},
		{"T−00:30", -30, true},
		{"+5", 5, true},
		{"0", 0, true},
		{"", 0, false},
		{"T", 0, false},
		{"--5", 0, false},
		{"1:60", 0, false},
		{"1:", 0, false},
		{":5", 0, false},
		{"1.5", 0, false},
		{"1e3", 0, false},
		{"NaN", 0, false},
		{"1:2:3", 0, false},
		{"99999999999", 0, false},
	} {
		if got, ok := parseCount(tt.in); got != tt.want || ok != tt.ok {
			t.Errorf("parseCount(%q) = %d, %v; want %d, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
	for s := countFrom; s <= flightEnd; s += 7 {
		if got, ok := parseCount(count(s)); got != s || !ok {
			t.Errorf("parseCount(%q) = %d, %v; want %d", count(s), got, ok, s)
		}
	}
}

// TestFlightClock checks that a count starts on the full hour and every
// twelve minutes, and that flights follow each other without a gap.
func TestFlightClock(t *testing.T) {
	hour := time.Date(2026, 12, 24, 20, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		after time.Duration
		t     int
	}{
		{0, countFrom},
		{time.Minute, 0},
		{232 * time.Second, 172},
		{719 * time.Second, flightEnd - 1},
		{720 * time.Second, countFrom},
		{-time.Second, flightEnd - 1},
		{time.Hour, countFrom},
	} {
		now := hour.Add(tt.after + 300*time.Millisecond)
		liftoff, at := flightClock(now)
		if at != tt.t || !liftoff.Add(time.Duration(at)*time.Second).Equal(now.Truncate(time.Second)) {
			t.Errorf("%v after the hour: %s of the flight at %v, want %s", tt.after, count(at), liftoff, count(tt.t))
		}
	}
}

// TestNothingGivenAway checks that the page tells what has not happened yet
// only as the plan has it: no word of the engine before it fails, nor in an
// address from an earlier flight.
func TestNothingGivenAway(t *testing.T) {
	s := newTestServer(t)
	h := s.routes()
	for _, tt := range []struct {
		second int
		told   bool
	}{{-30, false}, {97, false}, {98, true}} {
		s.now = func() time.Time { return epoch.Add(time.Duration(tt.second-172) * time.Second) }
		for _, target := range []string{"/launch", "/launch?event=engine-out", "/launch?from=60&to=300"} {
			body := get(t, h, target, nil).Body
			if told := strings.Contains(body, "Engine 5") || strings.Contains(body, "One of the nine engines stops"); told != tt.told {
				t.Errorf("%s at %s: tells of engine 5: %v", target, count(tt.second), told)
			}
		}
	}
}

func brush(chart, x0, x1 string) string {
	return url.Values{"hp-chart": {chart}, "hp-x0": {x0}, "hp-x1": {x1}}.Encode()
}

// TestGestures checks what a drag and a click on the charts, the form and
// the links ask for: the live part for the new view, with its stream, and
// the view's address.
func TestGestures(t *testing.T) {
	h := newTestServer(t).routes()
	for _, tt := range []struct {
		name, query, shown string // shown is the address the browser is at
		push               string // "" for none
		stream             string
		status             string
	}{
		{"load", "", "/launch", "", "/launch/stream?hp-w=1200", ""},
		{"width", "hp-w=640", "/launch", "", "/launch/stream?hp-w=640", ""},
		{"brush", brush("speed", "2026-12-24T20:02:00Z", "2026-12-24T20:03:00Z"), "/launch", "/launch?from=60&to=120", "/launch/stream?from=60&amp;hp-w=1200&amp;to=120", "Showing T+01:00 to T+02:00."},
		{"brush backwards", brush("altitude", "2026-12-24T20:03:00Z", "2026-12-24T20:02:00Z"), "/launch", "/launch?from=60&to=120", "", ""},
		{"brush past the ends", brush("air", "2026-12-24T19:00:00Z", "2026-12-24T20:01:30Z"), "/launch", "/launch?from=-60&to=30", "", ""},
		{"brush of a moment", brush("gap", "2026-12-24T20:02:00Z", "2026-12-24T20:02:01Z"), "/launch", "/launch?from=56&to=66", "", ""},
		{"brush keeps the event", "event=maxq&" + brush("load", "2026-12-24T20:02:00Z", "2026-12-24T20:03:00Z"), "/launch?event=maxq", "/launch?event=maxq&from=60&to=120", "", ""},
		{"dot", "hp-chart=altitude&hp-x=2026-12-24T20:02:13Z&hp-key=maxq", "/launch", "/launch?event=maxq", "", "Reading about Max Q."},
		{"dot keeps the zoom", "from=60&to=120&hp-chart=altitude&hp-x=2026-12-24T20:02:13Z&hp-key=maxq", "/launch?from=60&to=120", "/launch?event=maxq&from=60&to=120", "", ""},
		{"an event's second on another chart", "hp-chart=speed&hp-x=2026-12-24T20:02:13Z", "/launch", "/launch?event=maxq", "", ""},
		{"form", "from=T%2B01:00&to=2:00", "/launch", "/launch?from=60&to=120", "", ""},
		{"back to live", "", "/launch?from=60&to=120", "/launch", "", "Showing the flight live."},
		{"follow", "from=60&to=120", "/launch?event=maxq&from=60&to=120", "/launch?from=60&to=120", "", "Following the flight."},
		{"the same view again", "event=maxq", "/launch?event=maxq", "", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res := get(t, h, "/launch/flight?"+tt.query, from(htmxHeader(), tt.shown))
			if res.Status != http.StatusOK {
				t.Fatalf("status %d", res.Status)
			}
			if got := res.Header.Get("HX-Push-Url"); got != tt.push {
				t.Errorf("HX-Push-Url %q, want %q", got, tt.push)
			}
			if !strings.Contains(res.Body, `hx-sse:connect="`+tt.stream) {
				t.Errorf("no stream %s", tt.stream)
			}
			said := strings.Contains(res.Body, `<hx-partial hx-target="#status"`)
			if said != (tt.push != "") || !strings.Contains(res.Body, template.HTMLEscapeString(tt.status)) {
				t.Errorf("announced: %v, want %q", said, tt.status)
			}
			if tt.push != "" { // the address shows what the gesture showed
				page := get(t, h, tt.push, nil).Body
				of := func(s string) string { return regexp.MustCompile(`data-hp-x="[^"]*"`).FindString(s) }
				if of(page) != of(res.Body) {
					t.Errorf("the page at %s shows %s, the gesture %s", tt.push, of(page), of(res.Body))
				}
			}
		})
	}
	for _, q := range []string{
		"hp-chart=speed&hp-x=2026-12-24T20:02:14Z",                     // no event then
		"hp-chart=altitude&hp-x=nonsense",                              //
		brush("speed", "2020-01-01T00:00:00Z", "2020-01-01T00:01:00Z"), // years before the flight
		brush("speed", "0001-01-01T00:00:00Z", "0001-01-02T00:00:00Z"), brush("speed", "a", "b"),
	} {
		if res := get(t, h, "/launch/flight?"+q, htmxHeader()); res.Status != http.StatusNoContent || res.Body != "" {
			t.Errorf("%s: status %d with %d bytes, want 204 and nothing", q, res.Status, len(res.Body))
		}
	}
}

// TestLaunchWidths checks that every chart is drawn as wide as launch.css
// lays it out in a page area of the reported width.
func TestLaunchWidths(t *testing.T) {
	h := newTestServer(t).routes()
	for _, tt := range []struct{ w, main, side string }{
		{"328", "328", "328"}, {"720", "720", "344"}, {"1232", "795", "397"}, {"99999", "1040", "520"}, {"abc", "774", "386"},
	} {
		body := get(t, h, "/launch/flight?hp-w="+tt.w, htmxHeader()).Body
		for id, want := range map[string]string{"altitude": tt.main, "air": tt.main, "gauge": tt.side, "propellant": tt.side} {
			i := strings.Index(body, `id="`+id+`" class="hp`)
			if i < 0 || !strings.Contains(body[i:i+200], ` width="`+want+`"`) {
				t.Errorf("hp-w=%s: %s is not %s wide: %.200s", tt.w, id, want, body[max(i, 0):])
			}
		}
	}
	phone := get(t, h, "/launch", http.Header{"User-Agent": {"Mozilla/5.0 (Linux; Android 16) Mobile"}}).Body
	if !strings.Contains(phone, ` width="340"`) {
		t.Error("a phone's first page is not drawn for a phone")
	}
}

// TestPlotsLineUp checks that the plots of the charts on the flight's time
// axis stand exactly under each other, at a phone's width, a tablet's and a
// desktop's, live and zoomed, down to seconds in which the rocket has not
// climbed a kilometer, and to seconds still to come; and that they have the
// same margins in every view, so that no message moves them.
func TestPlotsLineUp(t *testing.T) {
	box := regexp.MustCompile(` data-hp-plot="(\S+) \S+ (\S+) `)
	margins := map[string]bool{}
	for _, width := range []float64{328, 720, 1232} {
		main, _ := columns(width)
		for _, v := range []view{{}, {From: -30, To: 0}, {From: -60, To: -20}, {From: 0, To: 10}, {From: 3, To: 18}, {From: 60, To: 200}, {From: 400, To: 420}} {
			for _, at := range []int{countFrom, 5, 100, 185, 600} {
				m := v.moment(time.Unix(cycle*1e6+int64(at-countFrom), 0))
				if m.T != at {
					t.Fatalf("the moment is %d, want %d", m.T, at)
				}
				var want string
				for _, c := range append([]*plot.Chart{altitudeChart(m, main, 440)}, stripCharts(m, main)...) {
					b, err := c.Render()
					if err != nil {
						t.Fatal(err)
					}
					p := box.FindSubmatch(b)
					got := string(p[1]) + " to " + string(p[2])
					if want == "" {
						want = got
					}
					if got != want {
						t.Errorf("%v px, %s to %s at %s: the plot of %s goes from %s, that of altitude from %s", width, count(m.From), count(m.To), count(at), c.ID, got, want)
					}
					r, err := strconv.ParseFloat(string(p[2]), 64)
					if err != nil {
						t.Fatal(err)
					}
					margins[fmt.Sprintf("%s and %.2f", p[1], main-r)] = true
				}
			}
		}
	}
	if len(margins) != 1 {
		t.Errorf("the plots have the margins %v, want one pair", margins)
	}
}

// TestTicksDiffer checks that no value axis of the flight repeats a label,
// however short the stretch shown: before liftoff, when nothing has moved,
// and in its first seconds, when the rocket is meters up.
func TestTicksDiffer(t *testing.T) {
	axis := regexp.MustCompile(`(?s)<g class="hp-axis hp-axis-y".*?</g>`)
	label := regexp.MustCompile(`>([^<]*)</text>`)
	for from := countFrom; from <= 60; from++ {
		for _, long := range []int{minZoom, 20, 60} {
			m := view{From: from, To: from + long}.moment(time.Unix(cycle*1e6+600, 0))
			for _, c := range append([]*plot.Chart{altitudeChart(m, 795, 440)}, stripCharts(m, 795)...) {
				b, err := c.Render()
				if err != nil {
					t.Fatal(err)
				}
				seen := map[string]bool{}
				for _, l := range label.FindAllSubmatch(axis.Find(b), -1) {
					if seen[string(l[1])] {
						t.Errorf("%s, %s to %s: two ticks read %s", c.ID, count(m.From), count(m.To), l[1])
					}
					seen[string(l[1])] = true
				}
				if len(seen) < 2 {
					t.Errorf("%s, %s to %s: %d ticks", c.ID, count(m.From), count(m.To), len(seen))
				}
			}
		}
	}
}

// stream reads n messages of the launch stream at target.
func stream(t *testing.T, s *server, target string, header http.Header, n int) (ids, data []string, retry bool) {
	t.Helper()
	srv := httptest.NewServer(s.routes())
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+target, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header = header
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type %q, want text/event-stream", ct)
	}
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
	var lines []string
	for len(data) < n && sc.Scan() {
		switch name, value, _ := strings.Cut(sc.Text(), ": "); name {
		case "retry":
			retry = true
		case "id":
			ids = append(ids, value)
		case "data":
			lines = append(lines, value)
		case "":
			if len(lines) > 0 {
				data, lines = append(data, strings.Join(lines, "\n")), nil
			}
		}
	}
	if len(data) < n {
		t.Fatalf("got %d messages, want %d (%v)", len(data), n, sc.Err())
	}
	return ids, data, retry
}

// TestStream checks the stream: retry first, then one message a second with
// all that moves and the second as its id, and a word for screen readers
// when, and only when, something happens.
func TestStream(t *testing.T) {
	s := newTestServer(t)
	var calls atomic.Int64
	start := epoch.Add(-3 * time.Second) // T+02:49, two seconds before the engines stop
	s.now = func() time.Time { return start.Add(time.Duration(calls.Add(1)-1) * time.Second) }
	ids, data, retry := stream(t, s, "/launch/stream?hp-w=640&from=100&to=200", http.Header{}, 4)
	if !retry {
		t.Error("no retry field")
	}
	for i, body := range data {
		now := start.Add(time.Duration(i) * time.Second)
		if ids[i] != strconv.FormatInt(now.Unix(), 10) {
			t.Errorf("message %d: id %s, want %d", i, ids[i], now.Unix())
		}
		if want := `<p class="count">` + strings.Replace(count(169+i), "+", "&#43;", 1) + `</p>`; !strings.Contains(body, want) {
			t.Errorf("message %d lacks %s", i, want)
		}
		if n := strings.Count(body, "<svg"); n != 7 || !strings.Contains(body, `<input type="hidden" name="from" value="100">`) {
			t.Errorf("message %d: %d charts, or not zoomed", i, n)
		}
		if said := strings.Contains(body, `hx-target="#status" hx-swap="innerHTML">`) && strings.Contains(body, "T+02:51: Booster engines off."); said != (i == 2) {
			t.Errorf("message %d: event announced: %v", i, said)
		}
		checkSVGs(t, "message", body, 7)
		checkSafe(t, "message", body)
	}
}

// TestStreamResume checks that a reader who reconnects is not sent the
// second they have.
func TestStreamResume(t *testing.T) {
	s := newTestServer(t)
	var calls atomic.Int64
	s.now = func() time.Time { return epoch.Add(time.Duration(calls.Add(1)/5) * time.Second) }
	header := http.Header{}
	header.Set(hx.HeaderLastEventID, strconv.FormatInt(epoch.Unix(), 10))
	if ids, _, _ := stream(t, s, "/launch/stream", header, 1); ids[0] != strconv.FormatInt(epoch.Unix()+1, 10) {
		t.Errorf("first id %s, want %d", ids[0], epoch.Unix()+1)
	}
}
