package main

import (
	"html"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// The bullet and gauge pages' endpoints, one test per mode they wire, as
// treemap_test.go does for the treemap page.

func TestBulletPage(t *testing.T) { testPage(t, &bulletPage) }
func TestGaugePage(t *testing.T)  { testPage(t, &gaugePage) }

// TestBulletAndGaugeGaps checks that neither page has a chart the client
// could brush or slide, that neither wires one, and that the matrix says
// why.
func TestBulletAndGaugeGaps(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct {
		page *Page
		why  string
	}{{&bulletPage, "not a time axis"}, {&gaugePage, "no x axis"}} {
		pages := mustSite(t).pages
		i := slices.IndexFunc(pages, func(p *pageSite) bool { return p.Page == tt.page })
		if i < 0 {
			t.Fatalf("/%s is missing", tt.page.Slug)
		}
		for _, c := range pages[i].cards {
			if c.XKind != "" && c.XKind != "band" {
				t.Errorf("%s: x kind %q, want none or band", c.ID, c.XKind)
			}
		}
		page := get(t, h, "/"+tt.page.Slug, nil).Body.String()
		for _, bad := range []string{"hx-plot:brush", "hx-sse:"} {
			if strings.Contains(page, bad) {
				t.Errorf("/%s holds %q", tt.page.Slug, bad)
			}
		}
		for _, m := range modes {
			gap := m == Slide || m == Brush
			if gap != (pages[i].first(m) == nil) || gap != strings.Contains(pages[i].gap(m), tt.why) {
				t.Errorf("/%s %v: card %v, gap %q", tt.page.Slug, m, pages[i].first(m), pages[i].gap(m))
			}
		}
	}
}

// TestBulletAndGaugeStatic checks what the static cards' notes claim.
func TestBulletAndGaugeStatic(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct {
		id            string
		bars, targets int
		has           []string
	}{
		{"bullet-regions", 5, 5, []string{
			"<title>North America: Revenue 318 K; Target 250 K; Range above Good</title>",
			`>Satisfactory</text>`, `<th scope="col" data-hp-part="Range">Range</th>`,
		}},
		{"bullet-upright", 4, 4, []string{`{"mode":"band"`, "Q1: 138 K; Target 160 K; Range Poor"}},
		{"bullet-missing", 4, 4, []string{
			`[[1,"Customers","Target 40"]]`, `[[1,"Customers","29; Range Slow"]]`, `[[1,"Customers","–"]]`,
			"−12; Target 40; Range Shrinking", "2 values missing.",
		}},
		{"bullet-targets", 4, 4, []string{"Engineering: Hours 31 h; Target 40 h</title>"}},
		{"bullet-no-data", 0, 0, []string{">No data</text>"}},
		{"gauge-ranges", 0, 1, []string{"<title>CPU: 72%; Target 80%; Range Normal; Scale 0% to 100%</title>", ">Normal</text>"}},
		{"gauge-plain", 0, 0, []string{"<title>Cold store: −18.4 °C; Scale −30 °C to 10 °C</title>"}},
		{"gauge-past", 0, 1, []string{"118%; Target 95%; Range above the scale"}},
		{"gauge-no-data", 0, 1, []string{"<title>Memory: no data</title>", "No data."}},
	} {
		page, _, _ := strings.Cut(tt.id, "-")
		body := get(t, h, "/"+page+"/chart/"+tt.id, htmxRequest).Body.String()
		checkMarkup(t, tt.id, body, 1)
		if n := strings.Count(body, `class="hp-bar hp-bullet"`); n != tt.bars {
			t.Errorf("%s: %d bars, want %d", tt.id, n, tt.bars)
		}
		if n := strings.Count(body, `class="hp-target"`); n != tt.targets {
			t.Errorf("%s: %d targets, want %d", tt.id, n, tt.targets)
		}
		for _, want := range tt.has {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s", tt.id, want)
			}
		}
	}
}

// TestBulletAndGaugePoll checks polling with content tags: the page seeds
// the tag, a poll in the same bucket gets a bodiless 304, and the next
// bucket moves the marks under the same ids.
func TestBulletAndGaugePoll(t *testing.T) {
	marks := regexp.MustCompile(`<path id="([^"]*-[bte]-[^"]*)" class="[^"]*"(?: data-hp-i="0")? d="([^"]*)"`)
	for _, tt := range []struct {
		id   string
		anim bool
		n    int // the elements with an id: bars and targets with row bands, or a gauge's arc and target
	}{{"bullet-poll", true, 8}, {"gauge-poll", false, 2}} {
		now := epoch
		h := testServer(t, &now)
		slug, _, _ := strings.Cut(tt.id, "-")
		url := "/" + slug + "/chart/" + tt.id
		page := get(t, h, "/"+slug, nil).Body.String()
		m := regexp.MustCompile(`<div id="` + tt.id + `-body" class="chart" hx-get="` + url + `" hx-trigger="every 2s" hx-swap="innerMorph" hx-ptag="([^"]*)">`).FindStringSubmatch(page)
		if m == nil {
			t.Fatalf("%s: no polling box with a seeded hx-ptag", tt.id)
		}
		tag := html.UnescapeString(m[1])
		first := get(t, h, url, poll(""))
		if first.Code != http.StatusOK || first.Header().Get("HX-PTag") != tag {
			t.Fatalf("%s: %d, tag %q, want 200 and the seed %q", tt.id, first.Code, first.Header().Get("HX-PTag"), tag)
		}
		if got := strings.Contains(first.Body.String(), `class="hp hp-anim"`); got != tt.anim {
			t.Errorf("%s: animates %v, want %v", tt.id, got, tt.anim)
		}
		now = epoch.Add(9 * time.Second) // epoch is 14:20:30: the bucket runs to :40
		if w := get(t, h, url, poll(tag)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
			t.Errorf("%s, same bucket: %d, %d bytes; want a bodiless 304", tt.id, w.Code, w.Body.Len())
		}
		now = epoch.Add(10 * time.Second)
		next := get(t, h, url, poll(tag))
		if next.Code != http.StatusOK {
			t.Fatalf("%s, next bucket: %d, want 200", tt.id, next.Code)
		}
		if first.Body.String() == next.Body.String() {
			t.Errorf("%s: the next bucket is the same chart", tt.id)
		}
		var a, b [][]string
		for _, m := range marks.FindAllStringSubmatch(first.Body.String(), -1) {
			if !strings.Contains(m[1], "-e-") || !tt.anim {
				a = append(a, m)
			}
		}
		for _, m := range marks.FindAllStringSubmatch(next.Body.String(), -1) {
			if !strings.Contains(m[1], "-e-") || !tt.anim {
				b = append(b, m)
			}
		}
		if len(a) != tt.n || len(b) != tt.n {
			t.Fatalf("%s: %d marks, then %d; want %d both times", tt.id, len(a), len(b), tt.n)
		}
		moved := 0
		for i := range a {
			if a[i][1] != b[i][1] {
				t.Errorf("%s: %s became %s; the morph could not match it", tt.id, a[i][1], b[i][1])
			}
			if a[i][2] != b[i][2] {
				moved++
			}
		}
		if tt.anim && moved < 5 { // the bars, and at least one target
			t.Errorf("%s: %d of 8 marks moved in the next bucket", tt.id, moved)
		}
		if !tt.anim && moved != 0 {
			t.Errorf("%s: the arc or its target moved with the value", tt.id)
		}
	}
}

// TestBulletAndGaugeSelect checks the detail panels: the months add up to
// the bar, the last hour is the gauge's, and an untrusted value is never
// echoed unescaped.
func TestBulletAndGaugeSelect(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	const none = "Nothing to show for that point."
	for _, tt := range []struct{ id, x, status string }{
		{"bullet-select", "Search", "Showing Search by month."},
		{"bullet-select", "Accounts & login", "Showing Accounts &amp; login by month."},
		{"bullet-select", "Payments", none},
		{"bullet-select", "<script>alert(1)</script>", none},
		{"gauge-select", "Disk", "Showing Disk load by hour."},
		{"gauge-select", "CPU", none},
	} {
		slug, _, _ := strings.Cut(tt.id, "-")
		body := get(t, h, query("/"+slug+"/detail/"+tt.id, "hp-chart", tt.id, "hp-x", tt.x), htmxRequest).Body.String()
		if want := `<p id="` + tt.id + `-detail-status" class="status" role="status">` + tt.status + `</p>`; !strings.HasPrefix(body, want) {
			t.Errorf("%s, %q: %.160s, want %s", tt.id, tt.x, body, want)
		}
		if strings.Contains(body, "<script>") {
			t.Errorf("%s echoes an untrusted value", tt.id)
		}
	}
	m := bulletSelect(sample).Marks[0].(plot.Bullet)
	for i, team := range m.X {
		sum := 0.0
		for _, v := range bulletSelectPanel(sample, hx.Selection{X: team}).Marks[0].(plot.Bar).Y {
			sum += v
		}
		if math.Abs(sum-m.Y[i]) > 1e-9 {
			t.Errorf("%s: the months sum to %v, the bar is %v", team, sum, m.Y[i])
		}
	}
	hours := gaugeHours()
	if g := gaugeSelect(sample).Marks[0].(plot.Gauge); g.Value != hours[len(hours)-1] {
		t.Errorf("the gauge shows %v, the last hour is %v", g.Value, hours[len(hours)-1])
	}
}

// TestBulletAndGaugeAutosize checks the sized cards at the sizes a box may
// report, the smallest and largest included.
func TestBulletAndGaugeAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct{ target, size, title string }{
		{"/bullet/chart/bullet-autosize?hp-w=500", `viewBox="0 0 500 `, "500 px wide"},
		{"/bullet/chart/bullet-autosize?hp-w=1", `viewBox="0 0 50 `, "50 px wide"},
		{"/bullet/chart/bullet-autosize-both?hp-w=420&hp-h=280", `viewBox="0 0 420 280"`, "420 × 280 px"},
		{"/bullet/chart/bullet-autosize-both?hp-w=50&hp-h=50", `viewBox="0 0 50 50"`, "50 × 50 px"},
		{"/gauge/chart/gauge-autosize?hp-w=-3", `viewBox="0 0 640 240"`, "drawn 640 px wide"},
		{"/gauge/chart/gauge-autosize?hp-w=300&hp-h=999", `viewBox="0 0 300 240"`, "drawn 300 px wide"},
		{"/gauge/chart/gauge-autosize-both?hp-w=50&hp-h=50", `viewBox="0 0 50 50"`, "drawn at 50 × 50 px"},
		{"/gauge/chart/gauge-autosize-both?hp-w=1e9&hp-h=NaN", `viewBox="0 0 4096 300"`, "drawn at 4096 × 300 px"},
	} {
		body := get(t, h, tt.target, htmxRequest).Body.String()
		if !strings.Contains(body, tt.size) || !strings.Contains(body, tt.title) {
			t.Errorf("%s: not %s with %q", tt.target, tt.size, tt.title)
		}
		checkMarkup(t, tt.target, body, 1)
	}
}

// TestBulletAndGaugeThemes checks the themes cards: links to them in light,
// dark and Trace, and no color of their own.
func TestBulletAndGaugeThemes(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for slug, slot := range map[string]string{"bullet": "hp-s2", "gauge": "hp-s3"} {
		page := get(t, h, "/"+slug+"?theme=dark", nil).Body.String()
		for _, want := range []string{`href="` + slug + `?theme=light#ex-` + slug + `-themes"`, `href="` + slug + `?palette=trace#ex-` + slug + `-themes"`} {
			if !strings.Contains(page, want) {
				t.Errorf("/%s: the themes card lacks %s", slug, want)
			}
		}
		body := get(t, h, "/"+slug+"/chart/"+slug+"-themes", htmxRequest).Body.String()
		if !strings.Contains(body, `class="hp-series `+slot+`"`) {
			t.Errorf("%s-themes is not in %s", slug, slot)
		}
		if regexp.MustCompile(`(fill|stroke)="#`).MatchString(body) {
			t.Errorf("%s-themes picks a color itself", slug)
		}
	}
}
