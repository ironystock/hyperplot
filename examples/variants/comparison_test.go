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

// The dumbbell, slope and diverging pages' endpoints, one test per mode
// they wire, as bullet_test.go does for the bullet page.

func TestDumbbellPage(t *testing.T)  { testPage(t, &dumbbellPage) }
func TestSlopePage(t *testing.T)     { testPage(t, &slopePage) }
func TestDivergingPage(t *testing.T) { testPage(t, &divergingPage) }

// comparisonPages are the three pages.
var comparisonPages = []*Page{&dumbbellPage, &slopePage, &divergingPage}

// TestComparisonGaps checks that no page has a chart the client could brush
// or slide, that none wires one, and that the matrix says why.
func TestComparisonGaps(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	pages := mustSite(t).pages
	for _, want := range comparisonPages {
		i := slices.IndexFunc(pages, func(p *pageSite) bool { return p.Page == want })
		if i < 0 {
			t.Fatalf("/%s is missing", want.Slug)
		}
		for _, c := range pages[i].cards {
			if c.XKind != "" && c.XKind != "band" { // a horizontal chart writes none
				t.Errorf("%s: x kind %q, want none or band", c.ID, c.XKind)
			}
		}
		page := get(t, h, "/"+want.Slug, nil).Body.String()
		for _, bad := range []string{"hx-plot:brush", "hx-sse:"} {
			if strings.Contains(page, bad) {
				t.Errorf("/%s holds %q", want.Slug, bad)
			}
		}
		for _, m := range modes {
			gap := m == Slide || m == Brush
			if gap != (pages[i].first(m) == nil) || gap != strings.Contains(pages[i].gap(m), "not a time axis") {
				t.Errorf("/%s %v: card %v, gap %q", want.Slug, m, pages[i].first(m), pages[i].gap(m))
			}
		}
	}
}

// TestComparisonStatic checks what the static cards' notes claim.
func TestComparisonStatic(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	const (
		dot, link, bar = `class="hp-dot"`, `class="hp-link"`, `class="hp-bar"`
		label, leader  = `class="hp-label hp-end-label"`, `class="hp-leader"`
	)
	for _, tt := range []struct {
		id    string
		count map[string]int
		has   []string
	}{
		{"dumbbell-states", map[string]int{dot: 12, link: 5}, []string{
			"<title>2025 · Ohio: 34.5%; Change +3.5%</title>", "Change 0%",
			"2025 is higher in 4, lower in 1, equal in 1.", `data-hp-symbol="diamond"`,
		}},
		{"dumbbell-side", map[string]int{dot: 10, link: 5}, []string{`{"mode":"el"`, "Change −9 d"}},
		{"dumbbell-three", map[string]int{dot: 12, link: 4}, []string{`[[1,"p50","42 ms"],[2,"p90","96 ms"],[3,"p99","210 ms"]]`}},
		{"dumbbell-missing", map[string]int{dot: 6, link: 2}, []string{
			`[[1,"Before","–"],[2,"After","1.1 s"]]`, `[[1,"Before","–"],[2,"After","–"]]`, "3 categories lack a value.",
		}},
		{"dumbbell-log", map[string]int{dot: 8}, []string{`data-hp-y="log `, "Change −1,580 ms"}},
		{"dumbbell-no-data", map[string]int{dot: 0, link: 0}, []string{">No data</text>"}},
		{"slope-years", map[string]int{dot: 10, label: 10}, []string{
			">Ohio 31%</text>", ">37% Ohio</text>", leader, "3 rose, 2 fell.", `{"mode":"x"`,
		}},
		{"slope-columns", map[string]int{dot: 8, label: 4, leader: 0}, []string{">Billing 74</text>", ">59 Billing</text>"}},
		{"slope-missing", map[string]int{dot: 5, label: 5}, []string{">4 h Podcasts</text>", "1 lacks a value."}},
		{"slope-no-data", map[string]int{dot: 0, label: 0}, []string{">No data</text>"}},
		{"diverging-survey", map[string]int{bar: 20}, []string{
			"hp-neutral", "5 levels from Strongly disagree to Strongly agree, Neutral centered", `{"mode":"el"`,
		}},
		{"diverging-upright", map[string]int{bar: 16}, []string{`{"mode":"band"`, "4 levels from Much worse to Much better"}},
		{"diverging-missing", map[string]int{bar: 8}, []string{"Good · Parking: 34%", `[[1,"Poor","–"],[3,"Fair","–"],[2,"Good","–"]]`}},
		{"diverging-one-sided", map[string]int{bar: 6}, []string{"Values up to 40 on either side of the center line."}},
		{"diverging-no-data", map[string]int{bar: 0}, []string{">No data</text>"}},
	} {
		page, _, _ := strings.Cut(tt.id, "-")
		body := get(t, h, "/"+page+"/chart/"+tt.id, htmxRequest).Body.String()
		checkMarkup(t, tt.id, body, 1)
		svg, _, _ := strings.Cut(body, "</svg>")
		for what, n := range tt.count {
			if got := strings.Count(svg, what); got != n {
				t.Errorf("%s: %d × %s, want %d", tt.id, got, what, n)
			}
		}
		for _, want := range tt.has {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s", tt.id, want)
			}
		}
		if page == "diverging" && regexp.MustCompile(`class="hp-tick"[^>]*>[−-]`).MatchString(svg) {
			t.Errorf("%s has a tick label with a sign", tt.id)
		}
	}
}

// TestComparisonPoll checks polling with content tags: the page seeds the
// tag, a poll in the same bucket gets a bodiless 304, and the next bucket
// moves the marks under the same ids.
func TestComparisonPoll(t *testing.T) {
	marks := regexp.MustCompile(`id="([^"]*-(?:[bdl]-[^"]*|s-[^"]*-line))" class="[^"]*"[^>]*?(?: d="([^"]*)"| cx="([^"]*)")`)
	for _, tt := range []struct {
		id string
		n  int // the elements with an id that move, 0 when lines have none
	}{{"dumbbell-poll", 12}, {"slope-poll", 0}, {"diverging-poll", 12}} {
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
		if !strings.Contains(first.Body.String(), `class="hp hp-anim"`) {
			t.Errorf("%s does not animate", tt.id)
		}
		now = epoch.Add(9 * time.Second) // epoch is 14:20:30: the bucket runs to :40
		if w := get(t, h, url, poll(tag)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
			t.Errorf("%s, same bucket: %d, %d bytes; want a bodiless 304", tt.id, w.Code, w.Body.Len())
		}
		now = epoch.Add(10 * time.Second)
		next := get(t, h, url, poll(tag))
		if next.Code != http.StatusOK || first.Body.String() == next.Body.String() {
			t.Fatalf("%s, next bucket: %d, want 200 and another chart", tt.id, next.Code)
		}
		a := marks.FindAllStringSubmatch(first.Body.String(), -1)
		b := marks.FindAllStringSubmatch(next.Body.String(), -1)
		if len(a) != tt.n || len(b) != tt.n {
			t.Fatalf("%s: %d marks, then %d; want %d both times", tt.id, len(a), len(b), tt.n)
		}
		moved := 0
		for i := range a {
			if a[i][1] != b[i][1] {
				t.Errorf("%s: %s became %s; the morph could not match it", tt.id, a[i][1], b[i][1])
			}
			if a[i][0] != b[i][0] {
				moved++
			}
		}
		if moved < tt.n*2/3 {
			t.Errorf("%s: %d of %d marks moved in the next bucket", tt.id, moved, tt.n)
		}
	}
}

// TestComparisonSelect checks the detail panels: they show the numbers the
// chart was drawn from, and an untrusted value is never echoed unescaped.
func TestComparisonSelect(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	const none = "Nothing to show for that point."
	for _, tt := range []struct{ id, x, status string }{
		{"dumbbell-select", "Oslo", "Showing Oslo by month."},
		{"dumbbell-select", "Research & labs", "Showing Research &amp; labs by month."},
		{"dumbbell-select", "Paris", none},
		{"slope-select", "Spring & summer", "Showing Spring &amp; summer by choice."},
		{"slope-select", "Winter", none},
		{"diverging-select", "Pay & bonus", "Showing Pay &amp; bonus by answer."},
		{"diverging-select", "<script>alert(1)</script>", none},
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
	marks := dumbbellSelect(sample).Marks
	for i, office := range dumbbellOffices {
		m := dumbbellSelectPanel(sample, hx.Selection{X: office}).Marks[0].(plot.Bar).Y
		if m[0] != marks[0].(plot.Dumbbell).Y[i] || m[len(m)-1] != marks[1].(plot.Dumbbell).Y[i] {
			t.Errorf("%s: the panel's months %v do not start and end at the dots", office, m)
		}
	}
	for q, x := range divergingAsked {
		sum := 0.0
		for _, m := range divergingSelect(sample).Marks {
			sum += m.(plot.Diverging).Y[q]
		}
		if math.Abs(sum-100) > 2 {
			t.Errorf("%s: the rounded shares sum to %v", x, sum)
		}
	}
}

// TestComparisonAutosize checks the sized cards at the sizes a box may
// report, the smallest and largest included.
func TestComparisonAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, p := range comparisonPages {
		for _, tt := range []struct{ query, size, title string }{
			{"?hp-w=500", `viewBox="0 0 500 `, "500 px wide"},
			{"?hp-w=1", `viewBox="0 0 50 `, "50 px wide"},
			{"-both?hp-w=420&hp-h=280", `viewBox="0 0 420 280"`, "420 × 280 px"},
			{"-both?hp-w=50&hp-h=50", `viewBox="0 0 50 50"`, "50 × 50 px"},
			{"-both?hp-w=1e9&hp-h=NaN", `viewBox="0 0 4096 300"`, "4096 × 300 px"},
		} {
			target := "/" + p.Slug + "/chart/" + p.Slug + "-autosize" + tt.query
			body := get(t, h, target, htmxRequest).Body.String()
			if !strings.Contains(body, tt.size) || !strings.Contains(body, tt.title) {
				t.Errorf("%s: not %s with %q", target, tt.size, tt.title)
			}
			checkMarkup(t, target, body, 1)
		}
	}
}

// TestComparisonThemes checks the themes cards: links to them in light,
// dark and Trace, the slots they pin, and no color of their own but the
// rings around dots, which the stylesheet replaces.
func TestComparisonThemes(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for slug, slots := range map[string][]string{
		"dumbbell": {"hp-s2", "hp-s3"}, "slope": {"hp-s2", "hp-s5"}, "diverging": {"hp-s1", "hp-s2", "hp-s3 hp-neutral"},
	} {
		page := get(t, h, "/"+slug+"?theme=dark", nil).Body.String()
		for _, want := range []string{`href="` + slug + `?theme=light#ex-` + slug + `-themes"`, `href="` + slug + `?palette=trace#ex-` + slug + `-themes"`} {
			if !strings.Contains(page, want) {
				t.Errorf("/%s: the themes card lacks %s", slug, want)
			}
		}
		body := get(t, h, "/"+slug+"/chart/"+slug+"-themes", htmxRequest).Body.String()
		for _, slot := range slots {
			if !strings.Contains(body, `class="hp-series `+slot+`"`) {
				t.Errorf("%s-themes has nothing in %s", slug, slot)
			}
		}
		if regexp.MustCompile(`(fill|stroke)="#`).MatchString(strings.ReplaceAll(body, `stroke="#fff"`, "")) {
			t.Errorf("%s-themes picks a color itself", slug)
		}
	}
}
