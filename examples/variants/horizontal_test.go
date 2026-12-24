package main

import (
	"html"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// The endpoints of the horizontal and the funnel page, whose charts are
// both read by their rows, as pie_test.go does for the pie page.

func TestHorizontalPage(t *testing.T) { testPage(t, &horizontalPage) }

func TestFunnelPage(t *testing.T) { testPage(t, &funnelPage) }

// rowBandRE matches a row band: its id and its row. rowBarRE matches a bar:
// its id and its path.
var (
	rowBandRE = regexp.MustCompile(`<path id="([a-z-]+-e-[^"]*)" class="hp-hit" data-hp-i="([0-9]+)"`)
	rowBarRE  = regexp.MustCompile(`<path id="([a-z-]+-b-[^"]*)" class="hp-bar(?: hp-funnel)?" d="([^"]*)"`)
)

// TestRowPages checks that every chart of the two pages is read by row
// bands and declares no scale, so that the client neither brushes nor
// slides it (spec/spec.md §4.2), that the pages wire neither, and that the
// matrix gives the reasons.
func TestRowPages(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	seen := 0
	for _, p := range mustSite(t).pages {
		if p.Page != &horizontalPage && p.Page != &funnelPage {
			continue
		}
		seen++
		for _, c := range p.cards {
			if c.XKind != "" {
				t.Errorf("%s: x kind %q, want none", c.ID, c.XKind)
			}
			body := get(t, h, "/"+p.Slug+"/chart/"+c.ID, htmxRequest).Body.String()
			if !strings.Contains(body, `{"mode":"el"`) || !rowBandRE.MatchString(body) || strings.Contains(body, "data-hp-y=") {
				t.Errorf("%s: not a chart in mode el, with row bands and without a y scale", c.ID)
			}
		}
		page := get(t, h, "/"+p.Slug, nil).Body.String()
		for _, bad := range []string{"hx-plot:brush", "hx-sse:", "/" + p.Slug + "/live/", "/" + p.Slug + "/stream/"} {
			if strings.Contains(page, bad) {
				t.Errorf("/%s holds %q: its charts have no brush and no slide", p.Slug, bad)
			}
		}
		for _, m := range modes {
			gap := m == Slide || m == Brush
			if gap != (p.first(m) == nil) || gap != strings.Contains(p.gap(m), "time or linear") {
				t.Errorf("%s %v: card %v, gap %q", p.Slug, m, p.first(m), p.gap(m))
			}
		}
	}
	if seen != 2 {
		t.Fatalf("%d of the 2 pages found", seen)
	}
}

// TestRowStatic checks what the static cards' notes claim.
func TestRowStatic(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	for _, tt := range []struct {
		id         string
		rows, bars int
		want       []string
	}{
		{"horizontal-ranked", 6, 6, []string{">Integrations and the public API</text>"}},
		{"horizontal-grouped", 5, 10, []string{">target</text>", ">shrinking</text>"}},
		{"horizontal-stacked", 4, 12, nil},
		{"horizontal-wrap", 4, 4, []string{"<tspan ", ">Wrong size</text>"}},
		{"horizontal-dots", 5, 0, []string{"GET /search: p50 38 ms, p99 910 ms", "log scale"}},
		{"horizontal-boxes", 3, 0, []string{`class="hp-box"`, `class="hp-outlier"`, ">objective</text>"}},
		{"funnel-signup", 5, 5, []string{">4,800 · 40%</text>", "4,800; Conversion 40%; Overall 40%"}},
		{"funnel-missing", 4, 3, []string{"<title>Trial: Customers no data</title>", ">1,900 · 23.2%</text>", ">2,450 · 129%</text>"}},
		{"funnel-no-data", 4, 0, []string{">No data</text>"}},
	} {
		page, _, _ := strings.Cut(tt.id, "-")
		body := get(t, h, "/"+page+"/chart/"+tt.id, htmxRequest).Body.String()
		checkMarkup(t, tt.id, body, 1)
		if n := len(rowBandRE.FindAllString(body, -1)); n != tt.rows {
			t.Errorf("%s: %d rows, want %d", tt.id, n, tt.rows)
		}
		if n := len(rowBarRE.FindAllString(body, -1)); n != tt.bars {
			t.Errorf("%s: %d bars, want %d", tt.id, n, tt.bars)
		}
		for _, want := range tt.want {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s", tt.id, want)
			}
		}
	}
}

// TestRowPoll checks polling with content tags: the page seeds the tag, a
// poll in the same bucket gets a bodiless 304, and after the data moves on
// every bar keeps its id.
func TestRowPoll(t *testing.T) {
	for _, slug := range []string{"horizontal", "funnel"} {
		now := epoch
		h := testServer(t, &now)
		url := "/" + slug + "/chart/" + slug + "-poll"
		page := get(t, h, "/"+slug, nil).Body.String()
		m := regexp.MustCompile(`hx-get="` + url + `" hx-trigger="every 2s" hx-swap="innerMorph" hx-ptag="([^"]*)">`).FindStringSubmatch(page)
		if m == nil {
			t.Fatalf("%s: the page has no polling box with a seeded hx-ptag", slug)
		}
		tag := html.UnescapeString(m[1])
		first := get(t, h, url, poll(""))
		if first.Code != http.StatusOK || first.Header().Get("HX-PTag") != tag {
			t.Fatalf("%s: %d, tag %q, want 200 and the seed %q", url, first.Code, first.Header().Get("HX-PTag"), tag)
		}
		now = epoch.Add(9 * time.Second) // epoch is 14:20:30: the bucket runs to :40
		if w := get(t, h, url, poll(tag)); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
			t.Errorf("%s, same bucket: %d, %d bytes; want a bodiless 304", url, w.Code, w.Body.Len())
		}
		now = epoch.Add(10 * time.Second)
		next := get(t, h, url, poll(tag))
		if next.Code != http.StatusOK {
			t.Fatalf("%s, after the data moved on: %d, want 200", url, next.Code)
		}
		a := rowBarRE.FindAllStringSubmatch(first.Body.String(), -1)
		b := rowBarRE.FindAllStringSubmatch(next.Body.String(), -1)
		if len(a) == 0 || len(a) != len(b) {
			t.Fatalf("%s: %d bars, then %d", url, len(a), len(b))
		}
		moved := 0
		for i := range a {
			if a[i][1] != b[i][1] {
				t.Errorf("%s, bar %d: %s became %s; the morph could not match it", url, i, a[i][1], b[i][1])
			}
			if a[i][2] != b[i][2] {
				moved++
			}
		}
		if moved == 0 {
			t.Errorf("%s: no bar moved in the next bucket", url)
		}
	}
}

// TestRowSelect checks the detail panels: a row the chart has draws its
// parts, for one series when a bar was clicked; anything else is no
// selection, and untrusted values are never echoed unescaped.
func TestRowSelect(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	const none = "Nothing to show for that point."
	for _, tt := range []struct {
		slug, x, series, status string
		groups                  int
	}{
		{"horizontal", "Blog & changelog", "", "Showing Blog &amp; changelog visits by day.", 2},
		{"horizontal", "Pricing", "phone", "Showing Pricing visits by day, phone.", 1},
		{"horizontal", "Pricing", "fridge", "Showing Pricing visits by day.", 2},
		{"horizontal", "pricing", "phone", none, 0}, // keys match exactly
		{"horizontal", "<script>alert(1)</script>", "", none, 0},
		{"funnel", "Email & password", "People", "Showing Email &amp; password by device.", 1},
		{"funnel", "<script>alert(1)</script>", "", none, 0},
	} {
		id := tt.slug + "-select"
		body := get(t, h, query("/"+tt.slug+"/detail/"+id, "hp-chart", id, "hp-x", tt.x, "hp-series", tt.series), htmxRequest).Body.String()
		if want := `<p id="` + id + `-detail-status" class="status" role="status">` + tt.status + `</p>`; !strings.HasPrefix(body, want) {
			t.Errorf("%s %s: %.160s, want %s", id, tt.x, body, want)
		}
		if got := strings.Count(body, ` data-hp-series="`); got != tt.groups {
			t.Errorf("%s %s: %d series in the detail, want %d", id, tt.x, got, tt.groups)
		}
		if strings.Contains(body, "<script>") {
			t.Errorf("%s %s: echoes an untrusted value", id, tt.x)
		}
	}
	sum := func(ys []float64) (s float64) {
		for _, y := range ys {
			s += y
		}
		return s
	}
	for i, m := range horizontalSelect(sample).Marks {
		whole := m.(plot.Bar)
		for j, x := range whole.X {
			part := horizontalSelectPanel(sample, hx.Selection{X: x, Series: whole.Name}).Marks[0].(plot.Bar)
			if part.Slot != i+1 || sum(part.Y) != whole.Y[j] {
				t.Errorf("%s, %s: the days sum to %v in slot %d, the bar is %v in slot %d", x, whole.Name, sum(part.Y), part.Slot, whole.Y[j], i+1)
			}
		}
	}
	whole := funnelSelect(sample).Marks[0].(plot.Funnel)
	for j, x := range whole.X {
		part := funnelSelectPanel(sample, hx.Selection{X: x}).Marks[0].(plot.Bar)
		if sum(part.Y) != whole.Y[j] || j > 0 && whole.Y[j] >= whole.Y[j-1] {
			t.Errorf("%s: the devices sum to %v, the stage is %v after %v", x, sum(part.Y), whole.Y[j], whole.Y[max(j-1, 0)])
		}
	}
}

// TestRowAutosize checks the sized cards at the sizes a box may report, the
// smallest and largest included. A width alone keeps the height that the
// rows need.
func TestRowAutosize(t *testing.T) {
	now := epoch
	h := testServer(t, &now)
	viewBox := regexp.MustCompile(`viewBox="0 0 (\S+ \S+)"`)
	for _, slug := range []string{"horizontal", "funnel"} {
		sizes := map[string]string{}
		for _, tt := range []struct{ target, title string }{
			{"?hp-w=500&hp-h=999", "drawn 500 px wide"},
			{"?hp-w=1", "drawn 50 px wide"},
			{"?hp-w=-3", "drawn 640 px wide"},
			{"-both?hp-w=420&hp-h=280", "drawn at 420 × 280 px"},
			{"-both?hp-w=50&hp-h=50", "drawn at 50 × 50 px"},
			{"-both?hp-w=1e9&hp-h=NaN", "drawn at 4096 × 300 px"},
		} {
			target := "/" + slug + "/chart/" + slug + "-autosize" + tt.target
			body := get(t, h, target, htmxRequest).Body.String()
			m := viewBox.FindStringSubmatch(body)
			if m == nil || !strings.Contains(body, tt.title) {
				t.Fatalf("%s: no chart titled %q", target, tt.title)
			}
			checkMarkup(t, target, body, 1)
			sizes[tt.target] = m[1]
		}
		_, a, _ := strings.Cut(sizes["?hp-w=500&hp-h=999"], " ")
		_, b, _ := strings.Cut(sizes["?hp-w=1"], " ")
		if a != b || sizes["-both?hp-w=420&hp-h=280"] != "420 280" {
			t.Errorf("%s: sizes %v; want one height at every width, and both when both are given", slug, sizes)
		}
	}
}
