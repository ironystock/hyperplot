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

// The pie page's endpoints, one test per mode it wires, as
// waterfall_test.go does for the waterfall page.

func TestPiePage(t *testing.T) { testPage(t, &piePage) }

// pieSliceRE matches a drawn slice: its id, its row and its path.
var pieSliceRE = regexp.MustCompile(`<path id="([a-z-]+-e-[^"]*)" class="hp-slice" data-hp-i="([0-9]+)" d="([^"]*)"`)

// TestPieNoAxes checks that no pie carries a scale, so that the client
// neither brushes nor slides it (spec/spec.md §4.2), that the page wires
// neither, and that the matrix gives the reasons.
func TestPieNoAxes(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	var p *pageSite
	for _, q := range mustSite(t).pages {
		if q.Page == &piePage {
			p = q
		}
	}
	if p == nil {
		t.Fatal("the pie page is missing")
	}
	for _, c := range p.cards {
		if c.XKind != "" {
			t.Errorf("%s: x kind %q, want none", c.ID, c.XKind)
		}
		body := get(t, h, "/pie/chart/"+c.ID, htmxRequest).Body.String()
		if !strings.Contains(body, `{"mode":"el"`) || strings.Contains(body, "data-hp-y=") || strings.Contains(body, "hp-anim") {
			t.Errorf("%s: not a chart in mode el without a y scale or hp-anim", c.ID)
		}
	}
	page := get(t, h, "/pie", nil).Body.String()
	for _, bad := range []string{"hx-plot:brush", "hx-sse:", "/pie/live/", "/pie/stream/"} {
		if strings.Contains(page, bad) {
			t.Errorf("/pie holds %q: pies have no brush and no slide", bad)
		}
	}
	for _, m := range modes {
		gap := m == Slide || m == Brush
		if gap != (p.first(m) == nil) || gap != strings.Contains(p.gap(m), "no x axis") {
			t.Errorf("%v: card %v, gap %q", m, p.first(m), p.gap(m))
		}
	}
}

// TestPieStatic checks what the static cards' notes claim.
func TestPieStatic(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct {
		id            string
		drawn, labels int
		leaders       bool
		has           []string
	}{
		{"pie-shares", 4, 4, false, []string{
			"<title>Compute: Spend 450k; Share 45%</title>",
			`<tfoot><tr><th scope="row">Total</th><td>1,000k</td><td>100%</td></tr></tfoot>`,
		}},
		{"pie-donut", 3, 0, false, []string{`class="hp-legend"`}},
		{"pie-fold", 6, 6, false, []string{`class="hp-series hp-s6 hp-neutral" data-hp-series="Other"`, "Other: Lines 71k"}},
		{"pie-labels", 6, 6, true, nil},
		{"pie-missing", 2, 3, false, []string{
			`{"t":"Retail","k":"Retail","v":[[2,"Orders","0; Share 0%"]]}`,
			`{"t":"Field","k":"Field","v":[[4,"Orders","–"]]}`,
			"1 slice with no data.",
		}},
		{"pie-no-data", 0, 0, false, []string{">No data</text>"}},
	} {
		body := get(t, h, "/pie/chart/"+tt.id, htmxRequest).Body.String()
		checkMarkup(t, tt.id, body, 1)
		if n := len(pieSliceRE.FindAllString(body, -1)); n != tt.drawn {
			t.Errorf("%s: %d slices drawn, want %d", tt.id, n, tt.drawn)
		}
		if n := strings.Count(body, "hp-slice-label"); n != tt.labels {
			t.Errorf("%s: %d labels, want %d", tt.id, n, tt.labels)
		}
		if got := strings.Contains(body, `class="hp-leader"`); got != tt.leaders {
			t.Errorf("%s: leader lines %v, want %v", tt.id, got, tt.leaders)
		}
		for _, want := range tt.has {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s", tt.id, want)
			}
		}
	}
}

// TestPiePoll checks polling with content tags: the page seeds the tag, a
// poll in the same bucket gets a bodiless 304, and after the data moves on
// every slice keeps its id, its row and its color.
func TestPiePoll(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/pie", nil).Body.String()
	m := regexp.MustCompile(`<div id="pie-poll-body" class="chart" hx-get="/pie/chart/pie-poll" hx-trigger="every 2s" hx-swap="innerMorph" hx-ptag="([^"]*)">`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the page has no polling box with a seeded hx-ptag")
	}
	tag := html.UnescapeString(m[1])
	first := get(t, h, "/pie/chart/pie-poll", poll(""))
	if first.Code != http.StatusOK || first.Header().Get("HX-PTag") != tag {
		t.Fatalf("poll: %d, tag %q, want 200 and the seed %q", first.Code, first.Header().Get("HX-PTag"), tag)
	}
	now = epoch.Add(9 * time.Second) // epoch is 14:20:30: the bucket runs to :40
	if w := get(t, h, "/pie/chart/pie-poll", poll(tag)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("same bucket: %d, %d bytes; want a bodiless 304", w.Code, w.Body.Len())
	}
	now = epoch.Add(10 * time.Second)
	next := get(t, h, "/pie/chart/pie-poll", poll(tag))
	if next.Code != http.StatusOK {
		t.Fatalf("after the data moved on: %d, want 200", next.Code)
	}
	a := pieSliceRE.FindAllStringSubmatch(first.Body.String(), -1)
	b := pieSliceRE.FindAllStringSubmatch(next.Body.String(), -1)
	if len(a) != len(pieRegions) || len(a) != len(b) {
		t.Fatalf("%d slices, then %d; want %d both times", len(a), len(b), len(pieRegions))
	}
	moved := 0
	for i := range a {
		if a[i][1] != b[i][1] || a[i][2] != b[i][2] {
			t.Errorf("slice %d: %s became %s; the morph could not match it", i, a[i][1], b[i][1])
		}
		if a[i][3] != b[i][3] {
			moved++
		}
	}
	if moved == 0 {
		t.Error("no slice moved in the next bucket")
	}
}

// TestPieSelect checks the detail panel: a slice the chart has draws its
// months, which add up to it; anything else is no selection, and untrusted
// values are never echoed unescaped.
func TestPieSelect(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct {
		x, status string
		bars      int
	}{
		{"Data", "Showing Data hours by month.", 1},
		{"data", "Nothing to show for that point.", 0}, // keys match exactly
		{"<script>alert(1)</script>", "Nothing to show for that point.", 0},
	} {
		body := get(t, h, query("/pie/detail/pie-select", "hp-chart", "pie-select", "hp-x", tt.x, "hp-series", tt.x), htmxRequest).Body.String()
		if want := `<p id="pie-select-detail-status" class="status" role="status">` + tt.status + `</p>`; !strings.HasPrefix(body, want) {
			t.Errorf("%s: %.140s, want %s", tt.x, body, want)
		}
		if got := strings.Count(body, ` data-hp-series="`); got != tt.bars {
			t.Errorf("%s: %d series in the detail, want %d", tt.x, got, tt.bars)
		}
		if strings.Contains(body, "<script>") {
			t.Errorf("%s: echoes an untrusted value", tt.x)
		}
	}
	whole := pieSelect(sample).Marks[0].(plot.Pie)
	for i, team := range whole.X {
		b := pieSelectPanel(sample, hx.Selection{Chart: "pie-select", X: team}).Marks[0].(plot.Bar)
		sum := 0.0
		for _, v := range b.Y {
			sum += v
		}
		if math.Abs(sum-whole.Y[i]) > 1e-9 || b.Slot != i+1 {
			t.Errorf("%s: the months sum to %v in slot %d, the slice is %v in slot %d", team, sum, b.Slot, whole.Y[i], i+1)
		}
	}
}

// TestPieAutosize checks both sized cards at the sizes a box may report,
// the smallest and largest included: a chart too short for its labels
// would be an error, so the height has a floor.
func TestPieAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct {
		target, size, title string
	}{
		{"/pie/chart/pie-autosize?hp-w=500&hp-h=999", `viewBox="0 0 500 260"`, "drawn 500 px wide"},
		{"/pie/chart/pie-autosize?hp-w=1", `viewBox="0 0 50 260"`, "drawn 50 px wide"},
		{"/pie/chart/pie-autosize?hp-w=-3", `viewBox="0 0 640 260"`, "drawn 640 px wide"},
		{"/pie/chart/pie-autosize-both?hp-w=420&hp-h=280", `viewBox="0 0 420 280"`, "drawn at 420 × 280 px"},
		{"/pie/chart/pie-autosize-both?hp-w=50&hp-h=50", `viewBox="0 0 50 120"`, "drawn at 50 × 120 px"},
		{"/pie/chart/pie-autosize-both?hp-w=1e9&hp-h=NaN", `viewBox="0 0 4096 300"`, "drawn at 4096 × 300 px"},
	} {
		body := get(t, h, tt.target, htmxRequest).Body.String()
		if !strings.Contains(body, tt.size) || !strings.Contains(body, tt.title) {
			t.Errorf("%s: not %s with %q", tt.target, tt.size, tt.title)
		}
		checkMarkup(t, tt.target, body, 1)
	}
}

// TestPieThemes checks the themes card: links to it in light, dark and
// Trace, a full ring with its neutral slice, and no color of its own but
// the slices' separators, which the stylesheet replaces.
func TestPieThemes(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	page := get(t, h, "/pie?theme=dark", nil).Body.String()
	for _, want := range []string{`href="pie?theme=light#ex-pie-themes"`, `href="pie?palette=trace#ex-pie-themes"`} {
		if !strings.Contains(page, want) {
			t.Errorf("themes card lacks %s", want)
		}
	}
	body := get(t, h, "/pie/chart/pie-themes", htmxRequest).Body.String()
	for _, want := range []string{`class="hp-series hp-s5"`, `class="hp-series hp-s6 hp-neutral"`, "hp-key hp-s6 hp-neutral"} {
		if !strings.Contains(body, want) {
			t.Errorf("pie-themes lacks %s", want)
		}
	}
	if regexp.MustCompile(`fill="#`).MatchString(body) {
		t.Error("pie-themes picks a color itself")
	}
}
