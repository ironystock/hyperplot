package main

import (
	"html"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// The box page's endpoints, one test per mode it wires, as
// waterfall_test.go does for the waterfall page.

func TestBoxPage(t *testing.T) { testPage(t, &boxPage) }

// boxPathRE matches a drawn box or median: its id and its class.
var boxPathRE = regexp.MustCompile(`<path id="([a-z-]+-[bm]-[^"]*)" class="(hp-box|hp-median)" d="([^"]*)"`)

// boxSite returns the built box page.
func boxSite(t *testing.T) *pageSite {
	t.Helper()
	for _, q := range mustSite(t).pages {
		if q.Page == &boxPage {
			return q
		}
	}
	t.Fatal("the box page is missing")
	return nil
}

// boxReadings returns the values of a chart's rows by key, one per
// series (spec/spec.md §3.5).
func boxReadings(t *testing.T, body string) map[string][]string {
	t.Helper()
	m := regexp.MustCompile(`<metadata class="hp-tips">(.*?)</metadata>`).FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no hover metadata")
	}
	out := map[string][]string{}
	for _, row := range regexp.MustCompile(`"k":"([^"]*)","v":\[(.*?)\]\]`).FindAllStringSubmatch(html.UnescapeString(m[1]), -1) {
		for _, v := range regexp.MustCompile(`\[\d+,"[^"]*","([^"]*)"`).FindAllStringSubmatch(row[2]+"]", -1) {
			out[row[1]] = append(out[row[1]], v[1])
		}
	}
	return out
}

// TestBoxBandAxis checks every card's x is a band, which the client
// neither brushes nor slides (spec/spec.md §6.6, §6.8.3 rule 1), so the
// page wires neither and the matrix gives the reasons.
func TestBoxBandAxis(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	p := boxSite(t)
	for _, c := range p.cards {
		if c.XKind != "band" {
			t.Errorf("%s: x kind %q, want band", c.ID, c.XKind)
		}
	}
	page := get(t, h, "/box", nil).Body.String()
	for _, bad := range []string{"hx-plot:brush", "hx-sse:", "/box/live/", "/box/stream/"} {
		if strings.Contains(page, bad) {
			t.Errorf("/box holds %q: box plots have no brush and no slide", bad)
		}
	}
	for _, m := range []Mode{Slide, Brush} {
		if p.first(m) != nil || !strings.Contains(lead(p.gap(m)), "band axis") {
			t.Errorf("%v: card %v, gap %q; want no card and a band-axis gap", m, p.first(m), p.gap(m))
		}
	}
	for _, m := range modes {
		if m != Slide && m != Brush && p.first(m) == nil {
			t.Errorf("no box card shows %v", m)
		}
	}
	// A brush sent anyway is not a zoom: the chart is the same.
	plain := get(t, h, "/box/chart/box-latency", htmxRequest).Body.String()
	brushed := get(t, h, query("/box/chart/box-latency", "hp-chart", "box-latency",
		"hp-x0", "us-east", "hp-x1", "eu-west"), htmxRequest).Body.String()
	if plain != brushed || strings.Contains(brushed, "<hx-partial") {
		t.Error("a brush on a band axis changed the chart")
	}
}

// TestBoxStatic checks what the static cards' notes claim: a box and a
// median per category under the card's id, the outliers the readings
// count, R-7 medians, untouched samples, two series side by side,
// summaries with a missing field or out of order, MinMax without
// outliers, flat boxes and an empty category, and a rule in the domain.
func TestBoxStatic(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	chart := func(id string) string {
		body := get(t, h, "/box/chart/"+id, htmxRequest).Body.String()
		checkMarkup(t, id, body, 1)
		return body
	}
	count := func(body string) (boxes, medians, outliers int) {
		for _, m := range boxPathRE.FindAllStringSubmatch(body, -1) {
			if m[2] == "hp-box" {
				boxes++
			} else {
				medians++
			}
		}
		return boxes, medians, strings.Count(body, `class="hp-outlier"`)
	}
	outliersRE := regexp.MustCompile(`; Outliers (\d+)`)
	counted := func(readings map[string][]string) int {
		n := 0
		for _, vs := range readings {
			for _, v := range vs {
				if m := outliersRE.FindStringSubmatch(v); m != nil {
					k, _ := strconv.Atoi(m[1])
					n += k
				}
			}
		}
		return n
	}

	// Latency by region: four boxes and medians under the card's id,
	// one circle per outlier the readings count, and R-7 medians.
	latency := chart("box-latency")
	b, m, o := count(latency)
	readings := boxReadings(t, latency)
	if b != 4 || m != 4 || o == 0 || o != counted(readings) {
		t.Errorf("latency: %d boxes, %d medians, %d outliers (readings count %d); want 4, 4 and the count",
			b, m, o, counted(readings))
	}
	for _, id := range boxPathRE.FindAllStringSubmatch(latency, -1) {
		if !strings.HasPrefix(id[1], "box-latency-b-") && !strings.HasPrefix(id[1], "box-latency-m-") {
			t.Errorf("latency: id %s is not under the chart's id", id[1])
		}
	}
	samples := boxLatency(sample).Marks[0].(plot.Box).Samples
	for i, region := range boxRegions {
		v := slices.Clone(samples[i])
		if !slices.Equal(v, boxLatencies(region, 0, 200, 60+20*float64(i))) {
			t.Fatalf("%s: rendering changed the caller's samples", region)
		}
		slices.Sort(v)
		median := (v[99] + v[100]) / 2 // R-7 for n = 200
		want := "Median " + strconv.FormatFloat(median, 'f', -1, 64) + " ms;"
		if r := readings[region]; len(r) != 1 || !strings.Contains(r[0], want) || !strings.HasSuffix(r[0], "; n 200") {
			t.Errorf("%s: reads %q, want %s and n 200", region, r, want)
		}
	}
	if parts := strings.Count(latency, `<th scope="col" data-hp-part="`); parts != 7 {
		t.Errorf("latency: %d part columns, want 7 (Low to n)", parts)
	}

	// Side by side: two series groups, each with its four boxes, and a
	// group of part columns per series.
	side := chart("box-side-by-side")
	if b, m, _ := count(side); b != 8 || m != 8 {
		t.Errorf("side by side: %d boxes and %d medians, want 8 each", b, m)
	}
	for _, want := range []string{`class="hp-series hp-s1"`, `class="hp-series hp-s2"`, `>v1.4</th>`, `>v1.5</th>`} {
		if !strings.Contains(side, want) {
			t.Errorf("side by side: lacks %s", want)
		}
	}
	if parts := strings.Count(side, `<th scope="col" data-hp-part="`); parts != 14 {
		t.Errorf("side by side: %d part columns, want 7 per series", parts)
	}

	// Precomputed summaries: five numbers each, no outliers; TV (a
	// missing field) and the watch (out of order) draw nothing, read as
	// no data, and only the watch is counted.
	stats := chart("box-stats")
	if b, _, o := count(stats); b != 3 || o != 0 {
		t.Errorf("stats: %d boxes, %d outliers; want 3 and none", b, o)
	}
	sr := boxReadings(t, stats)
	if !strings.HasPrefix(sr["desktop"][0], "Low 0.6 s; Q1 1.1 s; Median 1.4 s; Q3 1.9 s; High 3.1 s") ||
		strings.Count(sr["desktop"][0], "; ") != 4 {
		t.Errorf("stats: desktop reads %q, want the five numbers alone", sr["desktop"])
	}
	missing := `<td><span aria-hidden="true">–</span><span class="hp-sr"> no data</span></td>`
	for _, device := range []string{"TV", "watch"} {
		if sr[device][0] != "–" || !strings.Contains(stats, `<th scope="row">`+device+`</th>`+strings.Repeat(missing, 5)) {
			t.Errorf("stats: %s reads %q, or its row is not five missing cells", device, sr[device])
		}
	}
	if !strings.Contains(stats, "1 summary is out of order and not shown.") {
		t.Error("stats: the description does not count the summary out of order")
	}

	// Tukey or the extremes: only the Tukey series has outliers.
	minMax := chart("box-min-max")
	groups := regexp.MustCompile(`(?s)<g id="[^"]*" class="hp-series hp-s(\d)".*?</g>`).FindAllStringSubmatch(minMax, -1)
	if len(groups) != 2 || strings.Count(groups[0][0], "hp-outlier") == 0 || strings.Count(groups[1][0], "hp-outlier") != 0 {
		t.Error("min–max: want outliers in the Tukey series only")
	}
	for region, vs := range boxReadings(t, minMax) {
		if len(vs) != 2 || !strings.Contains(vs[0], "; Outliers ") || strings.Contains(vs[1], "Outliers") {
			t.Errorf("min–max: %s reads %q", region, vs)
		}
	}

	// Few samples: one sample is a flat box, an empty category is no data.
	few := chart("box-few-samples")
	fr := boxReadings(t, few)
	if b, _, _ := count(few); b != 3 {
		t.Errorf("few samples: %d boxes, want 3", b)
	}
	if one := fr["one run"][0]; !strings.HasPrefix(one, "Low 42 s; Q1 42 s; Median 42 s; Q3 42 s; High 42 s;") || !strings.HasSuffix(one, "; n 1") {
		t.Errorf("few samples: one run reads %q", one)
	}
	if fr["no runs"][0] != "–" {
		t.Errorf("few samples: no runs reads %q, want no data", fr["no runs"])
	}

	// A target: the rule, and a y domain that holds it.
	target := chart("box-target")
	d := regexp.MustCompile(`data-hp-y="linear ([0-9.e+-]+) ([0-9.e+-]+)"`).FindStringSubmatch(target)
	if !strings.Contains(target, `class="hp-rule"`) || len(d) < 3 {
		t.Fatal("target: no rule or no y domain")
	}
	if y0, _ := strconv.ParseFloat(d[1], 64); y0 > 250 {
		t.Errorf("target: the y domain %v does not hold the rule", d)
	}
}

// TestBoxPoll checks polling with content tags: the page seeds the tag a
// poll in the same bucket gets; a poll that echoes the tag gets a
// bodiless 304; and after the samples move on, each box and median keeps
// its id, so the morph moves it in place.
func TestBoxPoll(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/box", nil).Body.String()
	m := regexp.MustCompile(`<div id="box-poll-body" class="chart" hx-get="/box/chart/box-poll" hx-trigger="every 2s" hx-swap="innerMorph" hx-ptag="([^"]*)">`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the page has no polling box with a seeded hx-ptag")
	}
	seed := html.UnescapeString(m[1])
	if w := get(t, h, "/box/chart/box-poll", poll(seed)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("first poll with the seeded tag: status %d, %d bytes; want a bodiless 304", w.Code, w.Body.Len())
	}
	first := get(t, h, "/box/chart/box-poll", poll(""))
	tag := first.Header().Get("HX-PTag")
	if first.Code != http.StatusOK || tag != seed {
		t.Fatalf("poll: %d, tag %q, want 200 and the seed %q", first.Code, tag, seed)
	}
	checkMarkup(t, "poll", first.Body.String(), 1)
	if !strings.Contains(first.Body.String(), `class="hp hp-anim"`) {
		t.Error("the polled chart is not animated: its boxes would snap")
	}
	now = epoch.Add(9 * time.Second) // epoch is 14:20:30: the bucket runs to :40
	if w := get(t, h, "/box/chart/box-poll", poll(tag)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("same bucket: %d, %d bytes; want a bodiless 304", w.Code, w.Body.Len())
	}
	now = epoch.Add(10 * time.Second)
	next := get(t, h, "/box/chart/box-poll", poll(tag))
	if nt := next.Header().Get("HX-PTag"); next.Code != http.StatusOK || nt == tag || nt == "" {
		t.Fatalf("after the samples moved on: %d, tag %q; want 200 and a new tag", next.Code, nt)
	}
	a := boxPathRE.FindAllStringSubmatch(first.Body.String(), -1)
	b := boxPathRE.FindAllStringSubmatch(next.Body.String(), -1)
	if len(a) != 2*len(boxRegions) || len(a) != len(b) {
		t.Fatalf("%d paths, then %d; want %d both times", len(a), len(b), 2*len(boxRegions))
	}
	moved := 0
	for i := range a {
		if a[i][1] != b[i][1] || a[i][2] != b[i][2] {
			t.Errorf("path %d: %s became %s; the morph could not match it", i, a[i][1], b[i][1])
		}
		if a[i][3] != b[i][3] {
			moved++
		}
	}
	if moved == 0 {
		t.Error("no box moved in the next bucket")
	}
	if !strings.Contains(next.Body.String(), "Request latency at 2:20:40 PM") {
		t.Error("the next bucket's chart does not name its time")
	}
	// Buckets across a day stay inside the fixed y domain.
	for s := 0; s < 8640; s += 7 {
		f := Frame{Now: epoch.Add(time.Duration(s) * 10 * time.Second), Loc: time.UTC}
		for _, ms := range boxPoll(f).Marks[0].(plot.Box).Samples {
			if lo, hi := slices.Min(ms), slices.Max(ms); lo < 0 || hi > 400 {
				t.Fatalf("%v: samples from %v to %v, outside the 0 to 400 ms domain", f.Now, lo, hi)
			}
		}
	}
}

// TestBoxSelect checks the detail panel: a select of a region the chart
// has draws a histogram of the very samples behind its box; anything else
// is no selection, and untrusted values are never echoed unescaped.
func TestBoxSelect(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/box", nil).Body.String()
	for _, want := range []string{
		`<div class="drill" hx-get="/box/detail/box-select" hx-trigger="htmx:plot:select"`,
		`hx-target="#box-select-detail" hx-swap="innerMorph">`,
		`<section id="box-select-detail" class="detail"`,
		`<p id="box-select-detail-status" class="status" role="status">Nothing selected yet.</p>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	for _, tt := range []struct {
		params []string
		status string
		bars   int // series (data-hp-series) in the detail
	}{
		{[]string{"hp-chart", "box-select", "hp-x", "eu-west", "hp-series", "latency"}, "Showing eu-west: requests by latency, in 50 ms bins from 0 ms.", 1},
		{[]string{"hp-chart", "box-select", "hp-x", "us-east"}, "Showing us-east: requests by latency, in 50 ms bins from 0 ms.", 1}, // Enter sends no series
		{[]string{"hp-chart", "box-select", "hp-x", "EU-WEST"}, "Nothing to show for that point.", 0},                                // keys match exactly
		{[]string{"hp-chart", "box-select", "hp-x", "<script>alert(1)</script>"}, "Nothing to show for that point.", 0},
		{[]string{"hp-chart", "box-latency", "hp-x", "eu-west"}, "Nothing selected yet.", 0}, // another chart's
		{nil, "Nothing selected yet.", 0}, // Close
	} {
		target := "/box/detail/box-select"
		if tt.params != nil {
			target = query(target, tt.params...)
		}
		w := get(t, h, target, htmxRequest)
		body := w.Body.String()
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status %d", target, w.Code)
		}
		if want := `<p id="box-select-detail-status" class="status" role="status">` + html.EscapeString(tt.status) + `</p>`; !strings.HasPrefix(body, want) {
			t.Errorf("%s: %.140s, want %s", target, body, want)
		}
		if got := strings.Count(body, ` data-hp-series="`); got != tt.bars {
			t.Errorf("%s: %d series in the detail, want %d", target, got, tt.bars)
		}
		if strings.Contains(body, "<script>") {
			t.Errorf("%s: echoes an untrusted value", target)
		}
		checkMarkup(t, target, body, min(tt.bars, 1))
	}
	// Each histogram counts every sample of its box once.
	boxes := boxSelect(sample).Marks[0].(plot.Box)
	for i, region := range boxRegions {
		d := boxSelectPanel(sample, hx.Selection{Chart: "box-select", X: region})
		sum := 0.0
		for _, v := range d.Marks[0].(plot.Bar).Y {
			sum += v
		}
		if n := float64(len(boxes.Samples[i])); sum != n || n != 200 {
			t.Errorf("%s: the histogram counts %v samples, the box has %v", region, sum, n)
		}
	}
}

// TestBoxAutosize checks both sized cards: the width card takes hp-w and
// keeps its height, and its month labels are whole, shortened or thinned
// by width; the both card takes hp-w and hp-h; bad values give the
// default.
func TestBoxAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/box", nil).Body.String()
	for _, want := range []string{
		`<div id="box-autosize-body" class="chart box" hx-plot:autosize hx-get="/box/chart/box-autosize" hx-trigger="load, htmx:plot:resize" hx-swap="innerMorph">`,
		`<div id="box-autosize-both-body" class="chart box box-both" hx-plot:autosize="both" hx-get="/box/chart/box-autosize-both" hx-trigger="load, htmx:plot:resize" hx-swap="innerMorph">`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	for _, tt := range []struct {
		target, size, title string
	}{
		{"/box/chart/box-autosize?hp-w=500&hp-h=999", `viewBox="0 0 500 260"`, "drawn 500 px wide"},
		{"/box/chart/box-autosize?hp-w=-3", `viewBox="0 0 640 260"`, "drawn 640 px wide"},
		{"/box/chart/box-autosize-both?hp-w=420&hp-h=280", `viewBox="0 0 420 280"`, "drawn at 420 × 280 px"},
		{"/box/chart/box-autosize-both?hp-w=1e9&hp-h=NaN", `viewBox="0 0 4096 300"`, "drawn at 4096 × 300 px"},
	} {
		body := get(t, h, tt.target, htmxRequest).Body.String()
		if !strings.Contains(body, tt.size) || !strings.Contains(body, tt.title) {
			t.Errorf("%s: not %s with %q", tt.target, tt.size, tt.title)
		}
		checkMarkup(t, tt.target, body, 1)
	}
	months := len(boxMonths)
	for _, tt := range []struct {
		width           string
		labels, shorter int // x labels drawn (-1: fewer than all), and shortened (-1: some)
	}{
		{"1400", months, 0}, // whole
		{"700", months, -1}, // shortened to their bands, none dropped
		{"320", -1, 0},      // thinned, none shortened
	} {
		body := get(t, h, "/box/chart/box-autosize?hp-w="+tt.width, htmxRequest).Body.String()
		ticks := regexp.MustCompile(`<g class="hp-axis hp-axis-x"(?s:.*?)</g>`).FindString(body)
		n, short := strings.Count(ticks, "<text"), strings.Count(ticks, "…</text>")
		switch {
		case tt.labels == months && n != months,
			tt.labels == -1 && (n >= months || n == 0),
			tt.shorter == 0 && short != 0,
			tt.shorter == -1 && short == 0:
			t.Errorf("%s px: %d labels, %d shortened", tt.width, n, short)
		}
	}
}

// TestBoxThemes checks the themes card: links to this card in light,
// dark and Trace, three series with boxes, medians and outliers, and no
// color of its own.
func TestBoxThemes(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/box?theme=dark", nil).Body.String()
	nav := regexp.MustCompile(`(?s)<nav class="card-themes".*?</nav>`).FindString(page)
	for _, want := range []string{
		`href="box?theme=light#ex-box-themes"`, `href="box?theme=dark#ex-box-themes"`,
		`href="box?palette=trace#ex-box-themes"`, `aria-current="true">Dark<`,
	} {
		if !strings.Contains(nav, want) {
			t.Errorf("themes card lacks %s", want)
		}
	}
	body := get(t, h, "/box/chart/box-themes", htmxRequest).Body.String()
	for _, want := range []string{
		`class="hp-series hp-s1"`, `class="hp-series hp-s2"`, `class="hp-series hp-s3"`,
		`class="hp-box"`, `class="hp-median"`, `class="hp-outlier"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("box-themes lacks %s", want)
		}
	}
	if regexp.MustCompile(`(?:fill|stroke)="#`).MatchString(body) {
		t.Error("box-themes picks a color itself")
	}
}

// TestBoxLatencies checks the data helper's promises: deterministic,
// whole milliseconds, and never past 5.3 times the median.
func TestBoxLatencies(t *testing.T) {
	a := boxLatencies("x", 7, 500, 100)
	if !slices.Equal(a, boxLatencies("x", 7, 500, 100)) || slices.Equal(a, boxLatencies("x", 8, 500, 100)) {
		t.Error("not a function of the series and the seed")
	}
	for _, v := range a {
		if v != math.Round(v) || v <= 0 || v > 530 {
			t.Fatalf("latency %v: want whole milliseconds in (0, 530]", v)
		}
	}
}
