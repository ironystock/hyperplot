package main

import (
	"html"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// The heatmap page's endpoints, one test per mode it wires, as pie_test.go
// does for the pie page.

func TestHeatmapPage(t *testing.T) { testPage(t, &heatmapPage) }

// heatmapCellRE matches a cell: its id, its class, its row and its path.
var heatmapCellRE = regexp.MustCompile(`<path id="([a-z-]+-e-[^"]*)" class="hp-cell (hp-[a-z0-9]+)" data-hp-i="([0-9]+)" d="([^"]*)"`)

// TestHeatmapNoScale checks that every heatmap is a grid on a band x
// without a y scale, so that the client neither brushes nor slides it
// (spec/spec.md §4.2), that the page wires neither, and that the matrix
// gives the reasons.
func TestHeatmapNoScale(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	var p *pageSite
	for _, q := range mustSite(t).pages {
		if q.Page == &heatmapPage {
			p = q
		}
	}
	if p == nil {
		t.Fatal("the heatmap page is missing")
	}
	for _, c := range p.cards {
		if c.ID != "heatmap-no-data" && c.XKind != "band" {
			t.Errorf("%s: x kind %q, want band", c.ID, c.XKind)
		}
		body := get(t, h, "/heatmap/chart/"+c.ID, htmxRequest).Body.String()
		if !strings.Contains(body, `{"mode":"el"`) || strings.Contains(body, "data-hp-y=") {
			t.Errorf("%s: not a chart in mode el without a y scale", c.ID)
		}
		if c.ID != "heatmap-no-data" && !strings.Contains(body, `{"mode":"el","cols":`) {
			t.Errorf("%s: not a grid", c.ID)
		}
	}
	page := get(t, h, "/heatmap", nil).Body.String()
	for _, bad := range []string{"hx-plot:brush", "hx-sse:", "/heatmap/live/", "/heatmap/stream/"} {
		if strings.Contains(page, bad) {
			t.Errorf("/heatmap holds %q: heatmaps have no brush and no slide", bad)
		}
	}
	for _, m := range modes {
		gap := m == Slide || m == Brush
		if gap != (p.first(m) == nil) || gap != strings.Contains(p.gap(m), "columns are categories") {
			t.Errorf("%v: card %v, gap %q", m, p.first(m), p.gap(m))
		}
	}
}

// TestHeatmapStatic checks what the static cards' notes claim.
func TestHeatmapStatic(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct {
		id                    string
		cells, nodata, labels int
		has                   []string
	}{
		{"heatmap-week", 168, 0, 0, []string{`"cols":24`, `<th scope="row">Sun</th>`, `<th scope="col">23</th>`}},
		{"heatmap-values", 9, 0, 9, []string{"<title>search, ap-south: p95 204 ms</title>", ">204</text>", "≥ 200 ms"}},
		{"heatmap-missing", 9, 2, 7, []string{
			"<title>Team, January: Change no data</title>", "<title>Team, February: Change no data</title>",
			"<title>Pro, January: Change 0%</title>", "2 cells have no data.", "&lt; 0%", ">No data</text>",
		}},
		{"heatmap-names", 15, 0, 0, []string{`"ky":"Accounts receivable and billing"`, `<th scope="col">Middle East and Africa</th>`, "<tspan"}},
		{"heatmap-row", 24, 0, 0, []string{"Heatmap of Errors: 1 row (Today) by 24 columns (00 to 23)."}},
		{"heatmap-no-data", 0, 0, 0, []string{">No data</text>"}},
	} {
		body := get(t, h, "/heatmap/chart/"+tt.id, htmxRequest).Body.String()
		checkMarkup(t, tt.id, body, 1)
		cells := heatmapCellRE.FindAllStringSubmatch(body, -1)
		nodata := 0
		for _, c := range cells {
			if c[2] == "hp-nodata" {
				nodata++
			}
		}
		if labels := strings.Count(body, "hp-cell-label"); len(cells) != tt.cells || nodata != tt.nodata || labels != tt.labels {
			t.Errorf("%s: %d cells, %d without data, %d values printed; want %d, %d, %d", tt.id, len(cells), nodata, labels, tt.cells, tt.nodata, tt.labels)
		}
		for _, want := range tt.has {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s", tt.id, want)
			}
		}
	}
}

// TestHeatmapPoll checks polling with content tags: the page seeds the tag,
// a poll in the same bucket gets a bodiless 304, and after the data moves on
// every cell keeps its id, its row and its place, and some change color.
func TestHeatmapPoll(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/heatmap", nil).Body.String()
	m := regexp.MustCompile(`<div id="heatmap-poll-body" class="chart" hx-get="/heatmap/chart/heatmap-poll" hx-trigger="every 2s" hx-swap="innerMorph" hx-ptag="([^"]*)">`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the page has no polling box with a seeded hx-ptag")
	}
	tag := html.UnescapeString(m[1])
	first := get(t, h, "/heatmap/chart/heatmap-poll", poll(""))
	if first.Code != http.StatusOK || first.Header().Get("HX-PTag") != tag {
		t.Fatalf("poll: %d, tag %q, want 200 and the seed %q", first.Code, first.Header().Get("HX-PTag"), tag)
	}
	if !strings.Contains(first.Body.String(), `class="hp hp-anim"`) {
		t.Error("the polled heatmap does not animate")
	}
	now = epoch.Add(9 * time.Second) // epoch is 14:20:30: the bucket runs to :40
	if w := get(t, h, "/heatmap/chart/heatmap-poll", poll(tag)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("same bucket: %d, %d bytes; want a bodiless 304", w.Code, w.Body.Len())
	}
	now = epoch.Add(10 * time.Second)
	next := get(t, h, "/heatmap/chart/heatmap-poll", poll(tag))
	if next.Code != http.StatusOK {
		t.Fatalf("after the data moved on: %d, want 200", next.Code)
	}
	a := heatmapCellRE.FindAllStringSubmatch(first.Body.String(), -1)
	b := heatmapCellRE.FindAllStringSubmatch(next.Body.String(), -1)
	if len(a) != 32 || len(a) != len(b) {
		t.Fatalf("%d cells, then %d; want 32 both times", len(a), len(b))
	}
	changed := 0
	for i := range a {
		if a[i][1] != b[i][1] || a[i][3] != b[i][3] || a[i][4] != b[i][4] {
			t.Errorf("cell %d: %v became %v", i, a[i][1:], b[i][1:])
		}
		if a[i][2] != b[i][2] {
			changed++
		}
	}
	if changed == 0 {
		t.Error("no cell changed color in the next bucket")
	}
}

// TestHeatmapSelect checks the detail panel: a cell is found by its column
// and its row together, its weeks add up to it, and untrusted values are
// never echoed unescaped.
func TestHeatmapSelect(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	const none = "Nothing to show for that point."
	for _, tt := range []struct {
		x, y, status string
		bars         int
	}{
		{"Tue", "Mobile", "Showing Mobile on Tue, by week.", 1},
		{"Fri", "Search & browse", "Showing Search &amp; browse on Fri, by week.", 1},
		{"Tue", "", none, 0},
		{"Sun", "Mobile", none, 0},
		{"Mobile", "Tue", none, 0},
		{"Tue", "<script>alert(1)</script>", none, 0},
	} {
		body := get(t, h, query("/heatmap/detail/heatmap-select", "hp-chart", "heatmap-select", "hp-x", tt.x, "hp-y", tt.y), htmxRequest).Body.String()
		if want := `<p id="heatmap-select-detail-status" class="status" role="status">` + tt.status + `</p>`; !strings.HasPrefix(body, want) {
			t.Errorf("%s, %s: %.160s, want %s", tt.x, tt.y, body, want)
		}
		if got := strings.Count(body, ` data-hp-series="`); got != tt.bars {
			t.Errorf("%s, %s: %d series in the detail, want %d", tt.x, tt.y, got, tt.bars)
		}
		if strings.Contains(body, "<script>") {
			t.Errorf("%s: echoes an untrusted value", tt.y)
		}
	}
	m := heatmapSelect(sample).Marks[0].(plot.Heatmap)
	for i, v := range m.Y {
		b := heatmapSelectPanel(sample, hx.Selection{Chart: "heatmap-select", X: m.X[i], Y: m.Rows[i]}).Marks[0].(plot.Bar)
		sum := 0.0
		for _, w := range b.Y {
			sum += w
		}
		if sum != v {
			t.Errorf("%s, %s: the weeks sum to %v, the cell is %v", m.Rows[i], m.X[i], sum, v)
		}
	}
}

// TestHeatmapAutosize checks both sized cards at the sizes a box may
// report, the smallest and largest included, and that the values are
// printed only where they fit.
func TestHeatmapAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct {
		target, size, title string
		values              bool
	}{
		{"/heatmap/chart/heatmap-autosize?hp-w=500&hp-h=999", `viewBox="0 0 500 `, "drawn 500 px wide", true},
		{"/heatmap/chart/heatmap-autosize?hp-w=1", `viewBox="0 0 50 `, "drawn 50 px wide", false},
		{"/heatmap/chart/heatmap-autosize?hp-w=-3", `viewBox="0 0 640 `, "drawn 640 px wide", true},
		{"/heatmap/chart/heatmap-autosize-both?hp-w=420&hp-h=280", `viewBox="0 0 420 280"`, "drawn at 420 × 280 px", true},
		{"/heatmap/chart/heatmap-autosize-both?hp-w=50&hp-h=50", `viewBox="0 0 50 50"`, "drawn at 50 × 50 px", false},
		{"/heatmap/chart/heatmap-autosize-both?hp-w=1e9&hp-h=NaN", `viewBox="0 0 4096 300"`, "drawn at 4096 × 300 px", true},
	} {
		body := get(t, h, tt.target, htmxRequest).Body.String()
		if !strings.Contains(body, tt.size) || !strings.Contains(body, tt.title) {
			t.Errorf("%s: not %s with %q", tt.target, tt.size, tt.title)
		}
		if got := strings.Contains(body, "hp-cell-label"); got != tt.values {
			t.Errorf("%s: values printed: %v, want %v", tt.target, got, tt.values)
		}
		checkMarkup(t, tt.target, body, 1)
	}
}

// TestHeatmapThemes checks the themes card: links to it in light, dark and
// Trace, and a cell, a legend key and a value on every step.
func TestHeatmapThemes(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/heatmap?theme=dark", nil).Body.String()
	for _, want := range []string{`href="heatmap?theme=light#ex-heatmap-themes"`, `href="heatmap?palette=trace#ex-heatmap-themes"`} {
		if !strings.Contains(page, want) {
			t.Errorf("themes card lacks %s", want)
		}
	}
	body := get(t, h, "/heatmap/chart/heatmap-themes", htmxRequest).Body.String()
	for i := 1; i <= 7; i++ {
		for _, class := range []string{"hp-cell hp-q", "hp-key hp-q", "hp-label hp-cell-label hp-q"} {
			if want := `class="` + class + strconv.Itoa(i) + `"`; !strings.Contains(body, want) {
				t.Errorf("heatmap-themes lacks %s", want)
			}
		}
	}
}
