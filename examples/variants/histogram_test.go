package main

import (
	"html"
	"math"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// The histogram page's endpoints, one test per mode it wires, as
// line_test.go does for the line page.

func TestHistogramPage(t *testing.T) { testPage(t, &histogramPage) }

// histogramBarRE matches a drawn bin: its id and its title.
var histogramBarRE = regexp.MustCompile(`<path id="([a-z-]+-b-[^"]*)" class="hp-bar hp-bin"[^>]*><title>([^<]*)</title>`)

// histogramBars returns a chart's bins, title by id.
func histogramBars(body string) map[string]string {
	bars := map[string]string{}
	for _, m := range histogramBarRE.FindAllStringSubmatch(body, -1) {
		bars[m[1]] = m[2]
	}
	return bars
}

// TestHistogramModes checks that the page has a card for every mode: bins
// are on a time or linear axis, which the client slides and brushes
// (spec/spec.md §6.6, §6.8.3 rule 1), never on a band axis.
func TestHistogramModes(t *testing.T) {
	for _, p := range mustSite(t).pages {
		if p.Page != &histogramPage {
			continue
		}
		for _, c := range p.cards {
			if c.XKind != "time" && c.XKind != "linear" {
				t.Errorf("%s: x kind %q, want time or linear", c.ID, c.XKind)
			}
		}
		if len(p.Gaps) != 0 {
			t.Errorf("gaps %v: every mode has a card", p.Gaps)
		}
		return
	}
	t.Fatal("the histogram page is missing")
}

// TestHistogramStatic checks what the static cards' notes claim.
func TestHistogramStatic(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	chart := func(id string) string {
		body := get(t, h, "/histogram/chart/"+id, htmxRequest).Body.String()
		checkMarkup(t, id, body, 1)
		return body
	}
	lacks := func(id, body string, wants ...string) {
		t.Helper()
		for _, want := range wants {
			if !strings.Contains(body, want) {
				t.Errorf("%s: lacks %s", id, want)
			}
		}
	}

	// One bar per interval, every value counted once, and the p95 rule.
	single := chart("histogram-single")
	bins := histogramSingle(sample).Marks[0].(plot.Bins)
	sum := 0.0
	for _, n := range bins.Y {
		sum += n
	}
	if n := len(histogramBars(single)); n != len(bins.Y) || sum != 600 {
		t.Errorf("single: %d bars for %d intervals, %v values counted; want 600", n, len(bins.Y), sum)
	}
	lacks("single", single, `"mode":"x"`, `"t":"0–20 ms"`, `>p95</text>`)

	// Two series on the same intervals; their rows list both.
	grouped := chart("histogram-grouped")
	lacks("grouped", grouped, `<th scope="col">before</th><th scope="col">after</th>`)
	if n, want := len(histogramBars(grouped)), 2*len(histogramGrouped(sample).Marks[0].(plot.Bins).Y); n != want {
		t.Errorf("grouped: %d bars, want %d", n, want)
	}

	// 24 hours of three classes.
	stacked := chart("histogram-stacked")
	if n := len(histogramBars(stacked)); n != 72 {
		t.Errorf("stacked: %d bars, want 72", n)
	}
	lacks("stacked", stacked, "Stacked histogram with 3 series", "24 intervals of 1 hour")

	// Ranges from a negative number are written with "to".
	lacks("negative", chart("histogram-negative"), `"t":"−20 to −15 °C"`, `"t":"−5 to 0 °C"`, `"t":"0–5 °C"`)

	// Days by date, and the average in the rows of its days.
	average := chart("histogram-average")
	if rows := strings.Count(average, `<th scope="row">`); rows != 42 {
		t.Errorf("average: %d rows, want one per day, 42", rows)
	}
	lacks("average", average, `"t":"Mar 2, 2026","k":"2026-03-02T12:00:00Z"`)

	// Zero reads 0 and missing reads as no data; both have rows.
	missing := chart("histogram-missing")
	if n := len(histogramBars(missing)); n != 10 {
		t.Errorf("missing: %d bars, want 10", n)
	}
	lacks("missing", missing,
		`"k":"2026-03-02T02:30:00Z","v":[[1,"errors","0"]]`,
		`"k":"2026-03-02T06:30:00Z","v":[[1,"errors","–"]]`)
}

// TestHistogramStream checks the slide: 61 bars a frame, 60 of them in
// the window, which ends at its id's second and moves on each frame; a
// bucket keeps its id and value from frame to frame.
func TestHistogramStream(t *testing.T) {
	srv := httptest.NewServer(tickingServer(t))
	defer srv.Close()
	res, cancel := openStream(t, srv, "/histogram/stream/histogram-stream?hp-w=420", nil)
	defer cancel()
	defer res.Body.Close()
	var prev map[string]string
	prevEnd := int64(0)
	for i, m := range readMessages(t, res.Body, 3) {
		id, err := strconv.ParseInt(m.id, 10, 64)
		if err != nil {
			t.Fatalf("message %d: id %q", i, m.id)
		}
		if !strings.Contains(m.data, ` id="histogram-stream"`) || !strings.Contains(m.data, `width="420"`) ||
			!strings.Contains(m.data, `class="hp hp-anim"`) {
			t.Errorf("message %d is not one animated chart 420 wide: %.80q", i, m.data)
		}
		d := xDomainRE.FindStringSubmatch(m.data)
		if d == nil {
			t.Fatalf("message %d has no time domain", i)
		}
		from, _ := strconv.ParseInt(d[1], 10, 64)
		to, _ := strconv.ParseInt(d[2], 10, 64)
		if to-from != 60000 || to != id*1000 || to <= prevEnd {
			t.Errorf("message %d: window %s to %s, want the minute ending at %d", i, d[1], d[2], id)
		}
		prevEnd = to
		bars := histogramBars(m.data)
		if rows := strings.Count(m.data, `<th scope="row">`); len(bars) != 61 || rows != 60 {
			t.Errorf("message %d: %d bars and %d rows, want 61 and 60", i, len(bars), rows)
		}
		kept := 0
		for id, title := range bars {
			if was, ok := prev[id]; ok {
				kept++
				if was != title {
					t.Errorf("message %d: bucket %s was %q, is %q", i, id, was, title)
				}
			}
		}
		if prev != nil && kept < 58 {
			t.Errorf("message %d: only %d buckets kept their ids", i, kept)
		}
		prev = bars
		checkMarkup(t, "message", m.data, 1)
	}
}

// TestHistogramPoll checks polling with content tags: a poll within the
// same bucket gets a bodiless 304, and the next bucket moves the window.
func TestHistogramPoll(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	const url = "/histogram/chart/histogram-poll"
	first := get(t, h, url, poll(""))
	tag := first.Header().Get("HX-PTag")
	if first.Code != http.StatusOK || tag == "" {
		t.Fatalf("poll: %d, tag %q", first.Code, tag)
	}
	now = epoch.Add(9 * time.Second) // epoch is 14:20:30: the bucket runs to :40
	if w := get(t, h, url, poll(tag)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("same bucket: %d, %d bytes; want a bodiless 304", w.Code, w.Body.Len())
	}
	now = epoch.Add(10 * time.Second)
	next := get(t, h, url, poll(tag))
	if nt := next.Header().Get("HX-PTag"); next.Code != http.StatusOK || nt == tag || nt == "" {
		t.Fatalf("next bucket: %d, tag %q; want 200 and a new tag", next.Code, nt)
	}
	was, is := histogramBars(first.Body.String()), histogramBars(next.Body.String())
	kept := 0
	for id := range is {
		if _, ok := was[id]; ok {
			kept++
		}
	}
	if len(is) != 62 || kept != 60 {
		t.Errorf("%d bars, %d kept; want 62 and all but the two new ones", len(is), kept)
	}
	// Two days of buckets stay inside the fixed y domains.
	ts := make(plot.Times, 17280)
	for i := range ts {
		ts[i] = epoch.Add(time.Duration(i) * 10 * time.Second)
	}
	ok := liveWave("histogram-2xx", ts, 10*time.Second, 450, 400)
	failed := liveWave("histogram-5xx", ts, 10*time.Second, 80, 70)
	for i := range ok {
		if ok[i] < 0 || ok[i]+max(0, failed[i]) > 1000 || failed[i] < 0 {
			t.Fatalf("bucket %d: %v and %v do not stack within 0 to 1000", i, ok[i], failed[i])
		}
	}
	for i := range ts {
		ts[i] = epoch.Add(time.Duration(i) * time.Second)
	}
	for i, v := range liveWave("histogram-stream", ts, time.Second, 50, 45) {
		if v < 0 || v > 100 {
			t.Fatalf("second %d: %v is outside 0 to 100", i, v)
		}
	}
}

// TestHistogramSelect checks the detail panel: a select sends an
// interval's center, and the panel adds up to that interval's bar; any
// number inside an interval finds it, and anything else is no selection.
func TestHistogramSelect(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	bins := histogramSelect(sample).Marks[0].(plot.Bins)
	edges := bins.Edges.(plot.Floats)
	total := func(x float64) float64 {
		c := histogramSelectPanel(sample, hx.Selection{Chart: "histogram-select", X: strconv.FormatFloat(x, 'g', -1, 64)})
		if c == nil {
			return math.NaN()
		}
		sum := 0.0
		for _, n := range c.Marks[0].(plot.Bar).Y {
			sum += n
		}
		return sum
	}
	for i, want := range bins.Y {
		if got := total((edges[i] + edges[i+1]) / 2); got != want {
			t.Errorf("interval %d: the panel counts %v, the bar %v", i, got, want)
		}
		if got := total(edges[i]); got != want { // its lower edge is its own
			t.Errorf("interval %d: its lower edge finds %v, want %v", i, got, want)
		}
	}
	for _, tt := range []struct{ x, status string }{
		{"30", "Showing Requests by endpoint, 20–40 ms."},
		{"-1", "Nothing to show for that point."},
		{"1e9", "Nothing to show for that point."},
		{"<script>alert(1)</script>", "Nothing to show for that point."},
	} {
		w := get(t, h, query("/histogram/detail/histogram-select", "hp-chart", "histogram-select", "hp-x", tt.x), htmxRequest)
		if want := html.EscapeString(tt.status) + `</p>`; w.Code != http.StatusOK || !strings.Contains(w.Body.String(), want) {
			t.Errorf("hp-x %s: %d %.200s, want %s", tt.x, w.Code, w.Body, want)
		}
		if strings.Contains(w.Body.String(), "<script>") {
			t.Errorf("hp-x %s: echoes an untrusted value", tt.x)
		}
	}
}

// TestHistogramBrush checks the zoom: a range is widened to the 20 ms
// intervals that hold its ends and counted in intervals of 5 ms, which
// add up to the bars they came from.
func TestHistogramBrush(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	linear := regexp.MustCompile(`data-hp-x="linear (\S+) (\S+)"`)
	for _, tt := range []struct {
		x0, x1 string
		lo, hi string
		bars   int
	}{
		{"", "", "0", "300", 15},
		{"50", "110", "40", "120", 16}, // the centers a keyboard brush sends
		{"110", "50", "40", "120", 16}, // reversed
		{"41.5", "42", "40", "60", 4},
		{"-1e300", "1e300", "0", "300", 60},
		{"400", "500", "0", "300", 15}, // off the chart
	} {
		target := "/histogram/chart/histogram-brush"
		if tt.x0 != "" {
			target = query(target, "hp-chart", "histogram-brush", "hp-x0", tt.x0, "hp-x1", tt.x1)
		}
		body := get(t, h, target, htmxRequest).Body.String()
		checkMarkup(t, target, body, 1)
		if d := linear.FindStringSubmatch(body); len(d) < 3 || d[1] != tt.lo || d[2] != tt.hi {
			t.Errorf("%s to %s: domain %v, want %s to %s", tt.x0, tt.x1, d, tt.lo, tt.hi)
		}
		if n := len(histogramBars(body)); n != tt.bars {
			t.Errorf("%s to %s: %d bars, want %d", tt.x0, tt.x1, n, tt.bars)
		}
	}
	if w := get(t, h, query("/histogram/chart/histogram-brush", "hp-x0", "junk", "hp-x1", "3"), htmxRequest); w.Code != http.StatusNoContent {
		t.Errorf("a brush that does not parse: %d, want 204", w.Code)
	}
}

// TestHistogramAutosize checks that the number of intervals follows the
// box's width.
func TestHistogramAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	bars := func(w string) int {
		body := get(t, h, query("/histogram/chart/histogram-autosize", "hp-w", w), htmxRequest).Body.String()
		if !strings.Contains(body, `width="`+w+`"`) {
			t.Errorf("hp-w %s: not drawn at that width", w)
		}
		return len(histogramBars(body))
	}
	if narrow, wide := bars("300"), bars("1200"); narrow < 5 || wide < 2*narrow {
		t.Errorf("%d intervals at 300 px and %d at 1200; want the count to follow the width", narrow, wide)
	}
}
