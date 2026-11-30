package main

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/plot"
)

// The area page's endpoints, one test per mode it wires, and the claims
// its static cards make.

func TestAreaPage(t *testing.T) { testPage(t, &areaPage) }

// areaRow is a row of a chart's hover metadata: its key and, per series,
// [slot, name, value] (spec/spec.md §3.5).
type areaRow struct {
	K string  `json:"k"`
	V [][]any `json:"v"`
}

// areaTips reads a chart's hover metadata rows.
func areaTips(t *testing.T, svg string) []areaRow {
	t.Helper()
	m := regexp.MustCompile(`(?s)<metadata class="hp-tips">(.*?)</metadata>`).FindStringSubmatch(svg)
	if m == nil {
		t.Fatal("no hover metadata")
	}
	var tips struct {
		Rows []areaRow `json:"rows"`
	}
	if err := json.Unmarshal([]byte(m[1]), &tips); err != nil {
		t.Fatal(err)
	}
	return tips.Rows
}

// areaRender renders a chart func at sample.
func areaRender(t *testing.T, fn func(Frame) *plot.Chart) string {
	t.Helper()
	b, err := fn(sample).Render()
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// areaYDomain reads a chart's y domain (spec/spec.md §4.2).
func areaYDomain(t *testing.T, svg string) (lo, hi float64) {
	t.Helper()
	m := regexp.MustCompile(`data-hp-y="linear (\S+) (\S+)"`).FindStringSubmatch(svg)
	if m == nil {
		t.Fatal("no y domain")
	}
	lo, _ = strconv.ParseFloat(m[1], 64)
	hi, _ = strconv.ParseFloat(m[2], 64)
	return lo, hi
}

// TestAreaStatic checks what the static cards say: an area includes zero
// on y; stacked tooltips give each series' own value; a band's Base
// crosses zero and reads as its top, with the low on its own Line; steps
// draw with CurveStep.
func TestAreaStatic(t *testing.T) {
	render := func(fn func(Frame) *plot.Chart) string { return areaRender(t, fn) }
	yDomain := func(svg string) (float64, float64) { return areaYDomain(t, svg) }

	single := render(areaSingle)
	if lo, _ := yDomain(single); lo != 0 {
		t.Errorf("area-single: y starts at %v, want 0", lo)
	}

	// Stacked: the tooltip's and the table's values are each series'
	// own, not the running totals.
	stacked := render(areaStacked)
	if !strings.Contains(stacked, "Stacked area chart") {
		t.Error("area-stacked: the description does not say stacked")
	}
	row := areaTips(t, stacked)[0]
	tb, err := areaStacked(sample).Table()
	if err != nil {
		t.Fatal(err)
	}
	firstRow := regexp.MustCompile(`(?s)<tbody>\s*<tr[^>]*>(.*?)</tr>`).FindStringSubmatch(string(tb))
	if firstRow == nil {
		t.Fatal("area-stacked: the table has no rows")
	}
	cells := regexp.MustCompile(`<td>([^<]*)</td>`).FindAllStringSubmatch(firstRow[1], -1)
	if len(cells) != 3 {
		t.Fatalf("area-stacked: %d value cells in the table's first row, want 3", len(cells))
	}
	for i, name := range []string{"hot", "warm", "cold"} {
		want := strconv.FormatFloat(wave(name, 30, []float64{40, 90, 160}[i], []float64{16, 24, 30}[i])[0], 'f', -1, 64) + " TB"
		if got := row.V[i][2]; got != want {
			t.Errorf("area-stacked: the tooltip's %s reads %v, want its own value %s", name, got, want)
		}
		if got := cells[i][1]; got != want {
			t.Errorf("area-stacked: the table's %s reads %v, want its own value %s", name, got, want)
		}
	}
	if _, hi := yDomain(stacked); hi < 200 {
		t.Errorf("area-stacked: y ends at %v; the stack's total is over 200", hi)
	}

	// Band: across zero, reading as its top, the low on its own line.
	band := render(areaBand)
	if lo, hi := yDomain(band); lo >= 0 || hi <= 0 {
		t.Errorf("area-band: y %v to %v does not cross zero", lo, hi)
	}
	low := wave("low", 28, -2, 6)
	for i, r := range areaTips(t, band) {
		if len(r.V) != 2 || r.V[0][1] != "high" || r.V[1][1] != "low" {
			t.Fatalf("area-band row %d: %v, want high then low", i, r.V)
		}
		want := strconv.FormatFloat(low[i], 'f', -1, 64) + " °C"
		if want = strings.Replace(want, "-", "−", 1); r.V[1][2] != want { // a minus sign
			t.Errorf("area-band row %d: low %v, want %s", i, r.V[1][2], want)
		}
	}
	if strings.Count(band, `class="hp-area"`) != 1 {
		t.Error("area-band: want one area")
	}

	// Steps: every segment of the line is level or upright.
	steps := render(areaSteps)
	d := regexp.MustCompile(`class="hp-line" d="M([^"]*)"`).FindStringSubmatch(steps)
	if len(d) < 2 || strings.ContainsAny(d[1], "CQSM") {
		t.Fatalf("area-steps: the line is not one run of segments: %v", d)
	}
	var px, py string
	for i, pt := range strings.Split(d[1], "L") {
		x, y, _ := strings.Cut(pt, ",")
		if i > 0 && x != px && y != py {
			t.Errorf("area-steps: a sloped segment, %s,%s to %s,%s", px, py, x, y)
		}
		px, py = x, y
	}
}

// TestAreaStream reads frames as hx-sse would: each is the stacked chart
// with its table at the stream's width, animated, a minute ending at its
// id, and every frame one second on (spec/spec.md §4.5, §6.8.3).
func TestAreaStream(t *testing.T) {
	srv := httptest.NewServer(tickingServer(t))
	defer srv.Close()
	res, cancel := openStream(t, srv, "/area/stream/area-stream?hp-w=500", nil)
	defer cancel()
	defer res.Body.Close()
	msgs := readMessages(t, res.Body, 3)
	if msgs[0].retry != "2000" {
		t.Errorf("first message retry %q, want 2000", msgs[0].retry)
	}
	prev := int64(0)
	for i, m := range msgs {
		id, err := strconv.ParseInt(m.id, 10, 64)
		if err != nil || id <= prev {
			t.Errorf("message %d: id %q, want a second after %d", i, m.id, prev)
		}
		prev = id
		if !strings.Contains(m.data, ` id="area-stream"`) || !strings.Contains(m.data, `id="area-stream-table"`) {
			t.Errorf("message %d is not the chart with its table", i)
		}
		if !strings.Contains(m.data, `width="500"`) || !strings.Contains(m.data, `class="hp hp-anim"`) {
			t.Errorf("message %d is not 500 wide and animated", i)
		}
		if n := strings.Count(m.data, `class="hp-area"`); n != 3 {
			t.Errorf("message %d: %d areas, want 3", i, n)
		}
		d := xDomainRE.FindStringSubmatch(m.data)
		if d == nil {
			t.Fatalf("message %d has no time domain", i)
		}
		start, _ := strconv.ParseInt(d[1], 10, 64)
		end, _ := strconv.ParseInt(d[2], 10, 64)
		if end-start != 60000 || end != id*1000 {
			t.Errorf("message %d: window %s to %s, want the minute ending at %d", i, d[1], d[2], id)
		}
		checkMarkup(t, "message", m.data, 1)
	}
}

// TestAreaLive checks the stream card's box and its live endpoint.
func TestAreaLive(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/area", nil).Body.String()
	want := `<div id="area-stream-body" class="chart box" hx-plot:autosize hx-get="/area/live/area-stream" hx-trigger="load, htmx:plot:resize" hx-swap="innerHTML">`
	if !strings.Contains(page, want) {
		t.Errorf("page lacks %s", want)
	}
	w := get(t, h, "/area/live/area-stream?hp-w=480", htmxRequest)
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.HasPrefix(body, `<div class="stream" hx-sse:connect="/area/stream/area-stream?hp-w=480" hx-swap="innerMorph">`) {
		t.Errorf("live: %d %.120s", w.Code, body)
	}
	checkMarkup(t, "live", body, 1)
	if w := get(t, h, "/area/live/area-poll", htmxRequest); w.Code != http.StatusNotFound {
		t.Errorf("live on a poll card: %d, want 404", w.Code)
	}
}

// TestAreaPoll checks polling with content tags: the seeded tag is a 304,
// so is any poll in the same 10-second bucket, and the next bucket is a
// new chart with a new tag.
func TestAreaPoll(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/area", nil).Body.String()
	m := regexp.MustCompile(`<div id="area-poll-body" class="chart" hx-get="/area/chart/area-poll" hx-trigger="every 2s" hx-swap="innerMorph" hx-ptag="([^"]*)">`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the page has no polling box with a seeded hx-ptag")
	}
	seed := html.UnescapeString(m[1])
	if w := get(t, h, "/area/chart/area-poll", poll(seed)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("first poll with the seeded tag: %d, %d bytes; want a bodiless 304", w.Code, w.Body.Len())
	}
	now = epoch.Add(9 * time.Second) // the bucket runs to :40
	if w := get(t, h, "/area/chart/area-poll", poll(seed)); w.Code != http.StatusNotModified {
		t.Errorf("a poll in the same bucket: %d, want 304", w.Code)
	}
	now = epoch.Add(10 * time.Second)
	w := get(t, h, "/area/chart/area-poll", poll(seed))
	if next := w.Header().Get("HX-PTag"); w.Code != http.StatusOK || next == seed || next == "" {
		t.Errorf("after the data moved on: %d, tag %q; want 200 and a new tag", w.Code, next)
	}
	checkMarkup(t, "poll", w.Body.String(), 1)
}

// TestAreaSelect checks the detail panel: a click inside a layer sends
// its source and draws that source alone; Enter (no series) or an unknown
// one draws all three; anything else is no selection.
func TestAreaSelect(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/area", nil).Body.String()
	for _, want := range []string{
		`<div class="drill" hx-get="/area/detail/area-select" hx-trigger="htmx:plot:select"`,
		`<section id="area-select-detail" class="detail"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	key := "2026-03-02T09:00:00Z"
	for _, tt := range []struct {
		params []string
		status string
		series int
	}{
		{[]string{"hp-chart", "area-select", "hp-x", key, "hp-series", "social"}, "Showing Visits by landing page, Mar 2, 9 AM.", 1},
		{[]string{"hp-chart", "area-select", "hp-x", key}, "Showing Visits by landing page, Mar 2, 9 AM.", 3},
		{[]string{"hp-chart", "area-select", "hp-x", key, "hp-series", "<i>tv</i>"}, "Showing Visits by landing page, Mar 2, 9 AM.", 3},
		{[]string{"hp-chart", "area-select", "hp-x", "2026-03-02T09:30:00Z"}, "Nothing to show for that point.", 0},
		{[]string{"hp-chart", "area-brush", "hp-x", key}, "Nothing selected yet.", 0},
		{nil, "Nothing selected yet.", 0},
	} {
		target := "/area/detail/area-select"
		if tt.params != nil {
			target = query(target, tt.params...)
		}
		w := get(t, h, target, htmxRequest)
		body := w.Body.String()
		if want := `<p id="area-select-detail-status" class="status" role="status">` + html.EscapeString(tt.status) + `</p>`; w.Code != http.StatusOK || !strings.HasPrefix(body, want) {
			t.Errorf("%s: %d %.140s, want %s", target, w.Code, body, want)
		}
		if got := strings.Count(body, ` data-hp-series="`); got != tt.series {
			t.Errorf("%s: %d series, want %d", target, got, tt.series)
		}
		if strings.Contains(body, "<i>tv") {
			t.Errorf("%s: echoes an untrusted value", target)
		}
		checkMarkup(t, target, body, min(tt.series, 1))
	}
	// The detail keeps each source's slot from the area chart.
	body := get(t, h, query("/area/detail/area-select", "hp-x", key, "hp-series", "email"), htmxRequest).Body.String()
	if !strings.Contains(body, `class="hp-series hp-s3" data-hp-series="email"`) {
		t.Error("the email bars do not keep slot 3")
	}
}

// TestAreaBrush checks brush to zoom on the area: the range is the x
// domain, the status rides along, and a bad brush is a 204.
func TestAreaBrush(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/area", nil).Body.String()
	for _, want := range []string{
		`<div class="zoom" hx-plot:brush hx-get="/area/chart/area-brush" hx-trigger="htmx:plot:brush"`,
		`<p id="area-brush-status" class="status" role="status">The whole range, Mar 2, 12:00 AM to Mar 15, 11:00 PM.`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	ms := func(s string) string {
		t, _ := time.Parse(time.RFC3339, s)
		return strconv.FormatInt(t.UnixMilli(), 10)
	}
	for _, tt := range []struct {
		params   []string
		code     int
		from, to string
	}{
		{[]string{"hp-chart", "area-brush", "hp-x0", "2026-03-05T00:00:00Z", "hp-x1", "2026-03-04T00:00:00Z"}, 200, "2026-03-04T00:00:00Z", "2026-03-05T00:00:00Z"},
		{[]string{"hp-x0", "2026-03-04T12:00:00Z", "hp-x1", "2026-03-04T13:00:00Z"}, 200, "2026-03-04T06:30:00Z", "2026-03-04T18:30:00Z"}, // widened to 12 h
		{nil, 200, "2026-03-02T00:00:00Z", "2026-03-15T23:00:00Z"},
		{[]string{"hp-x0", "soon", "hp-x1", "2026-03-04T00:00:00Z"}, 204, "", ""},
		{[]string{"hp-chart", "area-select", "hp-x0", "2026-03-04T00:00:00Z", "hp-x1", "2026-03-05T00:00:00Z"}, 204, "", ""},
	} {
		target := "/area/chart/area-brush"
		if tt.params != nil {
			target = query(target, tt.params...)
		}
		w := get(t, h, target, htmxRequest)
		if w.Code != tt.code {
			t.Errorf("%s: status %d, want %d", target, w.Code, tt.code)
			continue
		}
		if tt.code != 200 {
			continue
		}
		body := w.Body.String()
		checkMarkup(t, target, body, 1)
		d := xDomainRE.FindStringSubmatch(body)
		if len(d) < 3 || d[1] != ms(tt.from) || d[2] != ms(tt.to) {
			t.Errorf("%s: domain %v, want %s to %s", target, d, tt.from, tt.to)
		}
		if !regexp.MustCompile(`<hx-partial hx-target="#area-brush-status" hx-swap="innerHTML">[^<]+</hx-partial>$`).MatchString(body) {
			t.Errorf("%s: no status partial at the end", target)
		}
	}
}

// TestAreaAutosize checks both sized cards take the box's size.
func TestAreaAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct{ target, size, title string }{
		{"/area/chart/area-autosize?hp-w=500&hp-h=999", `viewBox="0 0 500 260"`, "drawn 500 px wide"},
		{"/area/chart/area-autosize", `viewBox="0 0 640 260"`, "drawn 640 px wide"},
		{"/area/chart/area-autosize-both?hp-w=420&hp-h=280", `viewBox="0 0 420 280"`, "drawn at 420 × 280 px"},
		{"/area/chart/area-autosize-both?hp-w=x", `viewBox="0 0 640 300"`, "drawn at 640 × 300 px"},
	} {
		body := get(t, h, tt.target, htmxRequest).Body.String()
		if !strings.Contains(body, tt.size) || !strings.Contains(body, tt.title) {
			t.Errorf("%s: not %s with %q", tt.target, tt.size, tt.title)
		}
		checkMarkup(t, tt.target, body, 1)
	}
}

// TestAreaThemes checks the themes card's links.
func TestAreaThemes(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/area?theme=dark", nil).Body.String()
	nav := regexp.MustCompile(`(?s)<nav class="card-themes".*?</nav>`).FindString(page)
	for _, want := range []string{
		`href="area?theme=light#ex-area-themes"`, `href="area?theme=dark#ex-area-themes"`, `href="area?palette=trace#ex-area-themes"`,
	} {
		if !strings.Contains(nav, want) {
			t.Errorf("themes card lacks %s", want)
		}
	}
}
