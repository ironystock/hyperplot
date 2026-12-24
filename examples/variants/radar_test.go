package main

import (
	"html"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// The radar and units pages' endpoints, one test per mode they wire, as
// pie_test.go does for the pie page.

func TestRadarPage(t *testing.T) { testPage(t, &radarPage) }
func TestUnitsPage(t *testing.T) { testPage(t, &unitsPage) }

// TestRadarUnitsNoScale checks that no radar and no unit chart declares a
// scale, so that the client neither brushes nor slides it (spec/spec.md
// §4.2), that the pages wire neither, and that the matrix gives the
// reasons.
func TestRadarUnitsNoScale(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	reasons := map[*Page]string{&radarPage: "no x axis", &unitsPage: "no x scale"}
	seen := 0
	for _, p := range mustSite(t).pages {
		reason, ok := reasons[p.Page]
		if !ok {
			continue
		}
		seen++
		for _, c := range p.cards {
			if c.XKind != "" {
				t.Errorf("%s: x kind %q, want none", c.ID, c.XKind)
			}
			body := get(t, h, "/"+p.Slug+"/chart/"+c.ID, htmxRequest).Body.String()
			if !strings.Contains(body, `{"mode":"el"`) || strings.Contains(body, "data-hp-x=") || strings.Contains(body, "data-hp-y=") {
				t.Errorf("%s: not a chart in mode el without scales", c.ID)
			}
		}
		page := get(t, h, "/"+p.Slug, nil).Body.String()
		for _, bad := range []string{"hx-plot:brush", "hx-sse:", "/" + p.Slug + "/live/", "/" + p.Slug + "/stream/"} {
			if strings.Contains(page, bad) {
				t.Errorf("/%s holds %q: it has no brush and no slide", p.Slug, bad)
			}
		}
		for _, m := range modes {
			gap := m == Slide || m == Brush
			if gap != (p.first(m) == nil) || gap != strings.Contains(p.gap(m), reason) {
				t.Errorf("%s, %v: card %v, gap %q", p.Slug, m, p.first(m), p.gap(m))
			}
		}
	}
	if seen != len(reasons) {
		t.Fatalf("%d of the %d pages found", seen, len(reasons))
	}
}

// TestRadarUnitsStatic checks what the static cards' notes claim.
func TestRadarUnitsStatic(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct {
		url  string
		has  []string
		none string
	}{
		{"/radar/chart/radar-scores", []string{"<title>Speed: Air 64, Pro 96</title>", `<th scope="col">Aspect</th>`}, "hp-area"},
		{"/radar/chart/radar-fill", []string{`class="hp-area"`, "0 to 5 for every spoke"}, ""},
		{"/radar/chart/radar-missing", []string{"Camera: Score 112", "Battery: Score no data", "Repair: Score 0", "1 value past the rim. 1 value missing."}, ""},
		{"/radar/chart/radar-many", []string{"5 series", "over 12 spokes", "Dec: Harbor"}, ""},
		{"/radar/chart/radar-names", []string{"<tspan", "Quality of the goods received: Northwind 9"}, ""},
		{"/radar/chart/radar-three", []string{"over 3 spokes", "0 to 40 min"}, "hp-spoke"},
		{"/radar/chart/radar-no-data", []string{">No data</text>"}, "<circle"},
		{"/units/chart/units-seats", []string{"Car 1: Taken 37, Free 15", "Each icon is 1.", `<th scope="col">Car</th>`}, "= 1"},
		{"/units/chart/units-people", []string{">= 10 people</text>", "Saturday: Visitors 183 people", "Monday: Visitors 45 people", "rounded to the nearest icon"}, ""},
		{"/units/chart/units-missing", []string{"Wednesday: Incidents no data", "Thursday: Incidents 0"}, ""},
		{"/units/chart/units-large", []string{">= 50 parcels</text>", "Each icon is 50 parcels, raised from 1", "North: Parcels 21,400 parcels"}, ""},
		{"/units/chart/units-names", []string{"<tspan", "Customer support, nights and weekends: Positions 13"}, ""},
		{"/units/chart/units-no-data", []string{">No data</text>"}, "Each icon"},
	} {
		body := get(t, h, tt.url, htmxRequest).Body.String()
		checkMarkup(t, tt.url, body, 1)
		for _, want := range tt.has {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s", tt.url, want)
			}
		}
		if tt.none != "" && strings.Contains(body, tt.none) {
			t.Errorf("%s holds %s", tt.url, tt.none)
		}
	}
	// The icons agree with what the notes say about them: 18 and 5.
	body := get(t, h, "/units/chart/units-people", htmxRequest).Body.String()
	want := []int{10, 18, 21, 5}
	var got []int
	for _, m := range regexp.MustCompile(`<path class="hp-units" d="([^"]*)"`).FindAllStringSubmatch(body, -1) {
		got = append(got, strings.Count(m[1], "Z"))
	}
	if !slices.Equal(got, want) {
		t.Errorf("units-people draws %v icons, want %v", got, want)
	}
}

// TestRadarUnitsPoll checks polling with content tags: the page seeds the
// tag, a poll in the same bucket gets a bodiless 304, and after the data
// moves on the chart keeps its ids, its rows and its targets and draws
// other values.
func TestRadarUnitsPoll(t *testing.T) {
	idRE := regexp.MustCompile(` id="([^"]*)"`)
	for _, slug := range []string{"radar", "units"} {
		now := epoch
		h := testServer(t, &now)
		url := "/" + slug + "/chart/" + slug + "-poll"
		page := get(t, h, "/"+slug, nil).Body.String()
		m := regexp.MustCompile(`<div id="` + slug + `-poll-body" class="chart" hx-get="` + url + `" hx-trigger="every 2s" hx-swap="innerMorph" hx-ptag="([^"]*)">`).FindStringSubmatch(page)
		if m == nil {
			t.Fatalf("/%s has no polling box with a seeded hx-ptag", slug)
		}
		tag := html.UnescapeString(m[1])
		first := get(t, h, url, poll(""))
		if first.Code != http.StatusOK || first.Header().Get("HX-PTag") != tag {
			t.Fatalf("%s: %d, tag %q, want 200 and the seed %q", url, first.Code, first.Header().Get("HX-PTag"), tag)
		}
		if anim := strings.Contains(first.Body.String(), `class="hp hp-anim"`); anim != (slug == "radar") {
			t.Errorf("%s: animates: %v", url, anim)
		}
		now = epoch.Add(9 * time.Second) // epoch is 14:20:30: the bucket runs to :40
		if w := get(t, h, url, poll(tag)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
			t.Errorf("%s, same bucket: %d, %d bytes; want a bodiless 304", url, w.Code, w.Body.Len())
		}
		now = epoch.Add(10 * time.Second)
		next := get(t, h, url, poll(tag))
		if next.Code != http.StatusOK || next.Body.String() == first.Body.String() {
			t.Fatalf("%s, after the data moved on: %d, want 200 and another chart", url, next.Code)
		}
		ids := func(body string) (out []string) {
			for _, m := range idRE.FindAllStringSubmatch(body, -1) {
				out = append(out, m[1])
			}
			return out
		}
		if a, b := ids(first.Body.String()), ids(next.Body.String()); !slices.Equal(a, b) {
			t.Errorf("%s: ids %v became %v", url, a, b)
		}
	}
}

// TestRadarUnitsSelect checks the detail panels: a row opens for every
// series or for the clicked one, the panel adds up to the chart, and
// untrusted values are never echoed unescaped.
func TestRadarUnitsSelect(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	const none = "Nothing to show for that point."
	for _, tt := range []struct {
		page, x, series, status string
		bars                    int
	}{
		{"radar", "Uptime", "", "Showing Uptime by week.", 2},
		{"radar", "Errors & retries", "Search", "Showing Errors &amp; retries by week.", 1},
		{"radar", "Uptime", "Payments", none, 0},
		{"radar", "Search", "", none, 0},
		{"radar", "<script>alert(1)</script>", "", none, 0},
		{"units", "Teeth", "", "Showing Teeth by day.", 2},
		{"units", "Skin & allergies", "Missed", "Showing Skin &amp; allergies by day.", 1},
		{"units", "Teeth", "<script>alert(1)</script>", none, 0},
	} {
		id := tt.page + "-select"
		body := get(t, h, query("/"+tt.page+"/detail/"+id, "hp-chart", id, "hp-x", tt.x, "hp-series", tt.series), htmxRequest).Body.String()
		if want := `<p id="` + id + `-detail-status" class="status" role="status">` + tt.status + `</p>`; !strings.HasPrefix(body, want) {
			t.Errorf("%s, %q: %.160s, want %s", tt.x, tt.series, body, want)
		}
		if got := strings.Count(body, ` data-hp-series="`); got != tt.bars {
			t.Errorf("%s, %q: %d series in the detail, want %d", tt.x, tt.series, got, tt.bars)
		}
		if strings.Contains(body, "<script>") {
			t.Errorf("%s, %q: echoes an untrusted value", tt.x, tt.series)
		}
	}
	sum := func(ys []float64) (s float64) {
		for _, y := range ys {
			s += y
		}
		return s
	}
	for _, m := range radarSelect(sample).Marks {
		m := m.(plot.Radar)
		for i, v := range m.Y {
			b := radarSelectPanel(sample, hx.Selection{X: m.X[i], Series: m.Name}).Marks[0].(plot.Bar)
			if got := sum(b.Y) / float64(len(b.Y)); got != v {
				t.Errorf("%s, %s: the weeks' mean is %v, the spoke is %v", m.Name, m.X[i], got, v)
			}
		}
	}
	for _, m := range unitsSelect(sample).Marks {
		m := m.(plot.Units)
		for i, v := range m.Y {
			b := unitsSelectPanel(sample, hx.Selection{X: m.X[i], Series: m.Name}).Marks[0].(plot.Bar)
			if got := sum(b.Y); got != v {
				t.Errorf("%s, %s: the days sum to %v, the row is %v", m.Name, m.X[i], got, v)
			}
		}
	}
}

// TestRadarUnitsAutosize checks the sized cards at the sizes a box may
// report, the smallest and largest included.
func TestRadarUnitsAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct{ target, size, title string }{
		{"/radar/chart/radar-autosize?hp-w=500&hp-h=999", `viewBox="0 0 500 320"`, "drawn 500 px wide"},
		{"/radar/chart/radar-autosize?hp-w=1", `viewBox="0 0 50 320"`, "drawn 50 px wide"},
		{"/radar/chart/radar-autosize?hp-w=-3", `viewBox="0 0 640 320"`, "drawn 640 px wide"},
		{"/radar/chart/radar-autosize-both?hp-w=50&hp-h=50", `viewBox="0 0 50 50"`, "drawn at 50 × 50 px"},
		{"/radar/chart/radar-autosize-both?hp-w=1e9&hp-h=NaN", `viewBox="0 0 4096 300"`, "drawn at 4096 × 300 px"},
		{"/units/chart/units-autosize?hp-w=500&hp-h=999", `viewBox="0 0 500 `, "drawn 500 px wide"},
		{"/units/chart/units-autosize?hp-w=1", `viewBox="0 0 50 `, "drawn 50 px wide"},
		{"/units/chart/units-autosize-both?hp-w=420&hp-h=280", `viewBox="0 0 420 280"`, "drawn at 420 × 280 px"},
		{"/units/chart/units-autosize-both?hp-w=50&hp-h=50", `viewBox="0 0 50 50"`, "drawn at 50 × 50 px"},
		{"/units/chart/units-autosize-both?hp-w=1e9&hp-h=NaN", `viewBox="0 0 4096 300"`, "drawn at 4096 × 300 px"},
	} {
		body := get(t, h, tt.target, htmxRequest).Body.String()
		if !strings.Contains(body, tt.size) || !strings.Contains(body, tt.title) {
			t.Errorf("%s: not %s with %q", tt.target, tt.size, tt.title)
		}
		checkMarkup(t, tt.target, body, 1)
	}
}
