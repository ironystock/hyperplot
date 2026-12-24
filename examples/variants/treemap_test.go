package main

import (
	"html"
	"math"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// The treemap page's endpoints, one test per mode it wires, as pie_test.go
// does for the pie page.

func TestTreemapPage(t *testing.T) { testPage(t, &treemapPage) }

// treemapTileRE matches a drawn tile: its id, its row and its path.
var treemapTileRE = regexp.MustCompile(`<path id="([a-z-]+-e-[^"]*)" class="hp-tile" data-hp-i="([0-9]+)" d="([^"]*)"`)

// TestTreemapNoAxes checks that no treemap carries a scale, so that the
// client neither brushes nor slides it (spec/spec.md §4.2), that the page
// wires neither, and that the matrix gives the reasons.
func TestTreemapNoAxes(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	var p *pageSite
	for _, q := range mustSite(t).pages {
		if q.Page == &treemapPage {
			p = q
		}
	}
	if p == nil {
		t.Fatal("the treemap page is missing")
	}
	for _, c := range p.cards {
		if c.XKind != "" {
			t.Errorf("%s: x kind %q, want none", c.ID, c.XKind)
		}
		body := get(t, h, "/treemap/chart/"+c.ID, htmxRequest).Body.String()
		if !strings.Contains(body, `{"mode":"el"`) || strings.Contains(body, "data-hp-y=") {
			t.Errorf("%s: not a chart in mode el without a y scale", c.ID)
		}
	}
	page := get(t, h, "/treemap", nil).Body.String()
	for _, bad := range []string{"hx-plot:brush", "hx-sse:", "/treemap/live/", "/treemap/stream/"} {
		if strings.Contains(page, bad) {
			t.Errorf("/treemap holds %q: treemaps have no brush and no slide", bad)
		}
	}
	for _, m := range modes {
		gap := m == Slide || m == Brush
		if gap != (p.first(m) == nil) || gap != strings.Contains(p.gap(m), "no x axis") {
			t.Errorf("%v: card %v, gap %q", m, p.first(m), p.gap(m))
		}
	}
}

// TestTreemapStatic checks what the static cards' notes claim.
func TestTreemapStatic(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct {
		id           string
		tiles, heads int
		has          []string
	}{
		{"treemap-groups", 10, 3, []string{
			"<title>Cloud, Compute: Spend 450k; Share 18.8%; Of group 59.2%</title>",
			`{"t":"People, Other","k":"Other","ky":"People",`, `{"t":"Cloud, Other","k":"Other","ky":"Cloud",`,
			`<tfoot><tr><th scope="row" colspan="2">Total</th><td>2,390k</td><td>100%</td><td></td></tr></tfoot>`,
		}},
		{"treemap-flat", 11, 0, []string{"the largest Go with 39.5%", `{"t":"Go","k":"Go","v":`}},
		{"treemap-uneven", 6, 2, []string{
			`{"t":"Logs, audit.log","k":"audit.log","ky":"Logs",`,
			"1 item is too small to draw; the table lists every item.",
		}},
		{"treemap-missing", 2, 0, []string{
			`{"t":"Retail","k":"Retail","v":[[1,"Orders","0; Share 0%"]]}`,
			`{"t":"Field","k":"Field","v":[[1,"Orders","–"]]}`,
			"1 item with no data.",
		}},
		{"treemap-no-data", 0, 0, []string{">No data</text>"}},
	} {
		body := get(t, h, "/treemap/chart/"+tt.id, htmxRequest).Body.String()
		checkMarkup(t, tt.id, body, 1)
		if n := len(treemapTileRE.FindAllString(body, -1)); n != tt.tiles {
			t.Errorf("%s: %d tiles drawn, want %d", tt.id, n, tt.tiles)
		}
		if n := strings.Count(body, "hp-group-label"); n != tt.heads {
			t.Errorf("%s: %d group names, want %d", tt.id, n, tt.heads)
		}
		for _, want := range tt.has {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s", tt.id, want)
			}
		}
	}
}

// TestTreemapPoll checks polling with content tags: the page seeds the
// tag, a poll in the same bucket gets a bodiless 304, and after the data
// moves on every tile keeps its id and its row.
func TestTreemapPoll(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/treemap", nil).Body.String()
	m := regexp.MustCompile(`<div id="treemap-poll-body" class="chart" hx-get="/treemap/chart/treemap-poll" hx-trigger="every 2s" hx-swap="innerMorph" hx-ptag="([^"]*)">`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the page has no polling box with a seeded hx-ptag")
	}
	tag := html.UnescapeString(m[1])
	first := get(t, h, "/treemap/chart/treemap-poll", poll(""))
	if first.Code != http.StatusOK || first.Header().Get("HX-PTag") != tag {
		t.Fatalf("poll: %d, tag %q, want 200 and the seed %q", first.Code, first.Header().Get("HX-PTag"), tag)
	}
	if !strings.Contains(first.Body.String(), `class="hp hp-anim"`) {
		t.Error("the polled treemap does not animate")
	}
	now = epoch.Add(9 * time.Second) // epoch is 14:20:30: the bucket runs to :40
	if w := get(t, h, "/treemap/chart/treemap-poll", poll(tag)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("same bucket: %d, %d bytes; want a bodiless 304", w.Code, w.Body.Len())
	}
	now = epoch.Add(10 * time.Second)
	next := get(t, h, "/treemap/chart/treemap-poll", poll(tag))
	if next.Code != http.StatusOK {
		t.Fatalf("after the data moved on: %d, want 200", next.Code)
	}
	a := treemapTileRE.FindAllStringSubmatch(first.Body.String(), -1)
	b := treemapTileRE.FindAllStringSubmatch(next.Body.String(), -1)
	if len(a) != 8 || len(a) != len(b) {
		t.Fatalf("%d tiles, then %d; want 8 both times", len(a), len(b))
	}
	moved := 0
	for i := range a {
		if a[i][1] != b[i][1] || a[i][2] != b[i][2] {
			t.Errorf("tile %d: %s became %s; the morph could not match it", i, a[i][1], b[i][1])
		}
		if a[i][3] != b[i][3] {
			moved++
		}
	}
	if moved == 0 {
		t.Error("no tile moved in the next bucket")
	}
}

// TestTreemapSelect checks the detail panel: a leaf is found by its name
// and its group together, its months add up to it, and untrusted values
// are never echoed unescaped.
func TestTreemapSelect(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	const none = "Nothing to show for that point."
	for _, tt := range []struct {
		x, y, status string
		bars         int
	}{
		{"search", "us-east", "Showing search in us-east by month.", 1},
		{"search", "eu-west", "Showing search in eu-west by month.", 1},
		{"accounts & login", "eu-west", "Showing accounts &amp; login in eu-west by month.", 1},
		{"search", "", none, 0}, // a client that does not know ky: which one?
		{"search", "ap-south", none, 0},
		{"us-east", "search", none, 0},
		{"search", "<script>alert(1)</script>", none, 0},
	} {
		body := get(t, h, query("/treemap/detail/treemap-select", "hp-chart", "treemap-select", "hp-x", tt.x, "hp-y", tt.y), htmxRequest).Body.String()
		if want := `<p id="treemap-select-detail-status" class="status" role="status">` + tt.status + `</p>`; !strings.HasPrefix(body, want) {
			t.Errorf("%s, %s: %.160s, want %s", tt.x, tt.y, body, want)
		}
		if got := strings.Count(body, ` data-hp-series="`); got != tt.bars {
			t.Errorf("%s, %s: %d series in the detail, want %d", tt.x, tt.y, got, tt.bars)
		}
		if strings.Contains(body, "<script>") {
			t.Errorf("%s: echoes an untrusted value", tt.y)
		}
	}
	for i, mark := range treemapSelect(sample).Marks {
		m := mark.(plot.Treemap)
		for j, service := range m.X {
			b := treemapSelectPanel(sample, hx.Selection{Chart: "treemap-select", X: service, Y: m.Name}).Marks[0].(plot.Bar)
			sum := 0.0
			for _, v := range b.Y {
				sum += v
			}
			if math.Abs(sum-m.Y[j]) > 1e-9 || b.Slot != i+1 {
				t.Errorf("%s, %s: the months sum to %v in slot %d, the tile is %v in slot %d", m.Name, service, sum, b.Slot, m.Y[j], i+1)
			}
		}
	}
}

// TestTreemapAutosize checks both sized cards at the sizes a box may
// report, the smallest and largest included.
func TestTreemapAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct {
		target, size, title string
	}{
		{"/treemap/chart/treemap-autosize?hp-w=500&hp-h=999", `viewBox="0 0 500 260"`, "drawn 500 px wide"},
		{"/treemap/chart/treemap-autosize?hp-w=1", `viewBox="0 0 50 260"`, "drawn 50 px wide"},
		{"/treemap/chart/treemap-autosize?hp-w=-3", `viewBox="0 0 640 260"`, "drawn 640 px wide"},
		{"/treemap/chart/treemap-autosize-both?hp-w=420&hp-h=280", `viewBox="0 0 420 280"`, "drawn at 420 × 280 px"},
		{"/treemap/chart/treemap-autosize-both?hp-w=50&hp-h=50", `viewBox="0 0 50 50"`, "drawn at 50 × 50 px"},
		{"/treemap/chart/treemap-autosize-both?hp-w=1e9&hp-h=NaN", `viewBox="0 0 4096 300"`, "drawn at 4096 × 300 px"},
	} {
		body := get(t, h, tt.target, htmxRequest).Body.String()
		if !strings.Contains(body, tt.size) || !strings.Contains(body, tt.title) {
			t.Errorf("%s: not %s with %q", tt.target, tt.size, tt.title)
		}
		checkMarkup(t, tt.target, body, 1)
	}
}

// TestTreemapThemes checks the themes card: links to it in light, dark and
// Trace, a group in every slot, and no color of its own but the tiles'
// separators, which the stylesheet replaces.
func TestTreemapThemes(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/treemap?theme=dark", nil).Body.String()
	for _, want := range []string{`href="treemap?theme=light#ex-treemap-themes"`, `href="treemap?palette=trace#ex-treemap-themes"`} {
		if !strings.Contains(page, want) {
			t.Errorf("themes card lacks %s", want)
		}
	}
	body := get(t, h, "/treemap/chart/treemap-themes", htmxRequest).Body.String()
	for _, want := range []string{`class="hp-series hp-s1"`, `class="hp-series hp-s8"`} {
		if !strings.Contains(body, want) {
			t.Errorf("treemap-themes lacks %s", want)
		}
	}
	if regexp.MustCompile(`fill="#`).MatchString(body) {
		t.Error("treemap-themes picks a color itself")
	}
}
