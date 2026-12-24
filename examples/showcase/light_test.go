package main

import (
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func values(t *testing.T, query string) url.Values {
	t.Helper()
	q, err := url.ParseQuery(query)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

// TestChoice checks how addresses and the form are read: every choice has
// one address, which reads back as the same choice, and of two fields for
// the same thing the one the reader changed wins.
func TestChoice(t *testing.T) {
	today := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	const form = "was=reykjavik+2026-12-24&lat=64&date=2026-12-24&year=2026"
	for _, tt := range []struct{ name, query, want string }{
		{"bare", "", "date=2026-12-24&place=reykjavik&with=lisbon&with=nairobi"},
		{"city", "place=quito&date=2027-03-20", "date=2027-03-20&place=quito"},
		{"latitude", "lat=-33.44&date=2027-03-20", "date=2027-03-20&lat=-33.4"},
		{"equator", "lat=-0.01", "date=2026-12-24&lat=0"},
		{"city before latitude", "place=quito&lat=70", "date=2026-12-24&place=quito"},
		{"leap day", "place=quito&date=2028-02-29", "date=2028-02-29&place=quito"},
		{"no leap day", "place=quito&date=2027-02-29", "date=2026-12-24&place=quito"},
		{"year alone", "place=quito&year=2030", "date=2030-12-24&place=quito"},
		{"too early", "place=quito&date=1969-12-31", "date=1970-01-01&place=quito"},
		{"too late", "place=quito&date=2101-01-01", "date=2100-12-31&place=quito"},
		{"unknown", "place=atlantis&lat=abc&date=x&year=y&with=z&edition=q", "date=2026-12-24&place=reykjavik"},
		{"compare", "place=quito&with=quito&with=lisbon&with=lisbon&with=tokyo&with=london", "date=2026-12-24&place=quito&with=lisbon&with=tokyo"},
		{"edition", "place=quito&edition=night", "date=2026-12-24&edition=night&place=quito"},

		{"form as it was", form + "&place=reykjavik", "date=2026-12-24&place=reykjavik"},
		{"form, another city", form + "&place=sydney", "date=2026-12-24&place=sydney"},
		{"form, slider moved", "was=reykjavik+2026-12-24&place=reykjavik&lat=-12.5&date=2026-12-24&year=2026", "date=2026-12-24&lat=-12.5"},
		{"form, no city any more", form + "&place=", "date=2026-12-24&lat=64.2"},
		{"form, a city from a latitude", "was=-12.5+2026-12-24&place=lisbon&lat=-12.5&date=2026-12-24&year=2026", "date=2026-12-24&place=lisbon"},
		{"form, a latitude again", "was=-12.5+2026-12-24&place=&lat=7&date=2026-12-24&year=2026", "date=2026-12-24&lat=7"},
		{"form, a latitude between two steps", "was=33.4+2026-12-24&place=&lat=33.5&date=2026-12-24&year=2026", "date=2026-12-24&lat=33.4"},
		{"form, another date", "was=quito+2026-12-24&place=quito&lat=0&date=1999-06-01&year=2026", "date=1999-06-01&place=quito"},
		{"form, another year", "was=quito+2024-02-29&place=quito&lat=0&date=2024-02-29&year=2025", "date=2025-02-28&place=quito"},
		{"form, a year out of range", "was=quito+2024-02-29&place=quito&lat=0&date=2024-02-29&year=3000", "date=2100-02-28&place=quito"},
		{"form, date and year", "was=quito+2026-12-24&place=quito&lat=0&date=2030-01-02&year=2031", "date=2031-01-02&place=quito"},
	} {
		c := choiceOf(values(t, tt.query), today)
		if got := c.query(); got != tt.want {
			t.Errorf("%s: %s reads as %s, want %s", tt.name, tt.query, got, tt.want)
		}
		if again := choiceOf(values(t, c.query()), today); again.query() != c.query() {
			t.Errorf("%s: %s reads back as %s", tt.name, c.query(), again.query())
		}
	}
	for _, r := range regions { // a city's slider position must not read as a move
		for _, p := range r.Places {
			c := choice{Place: p, Day: today}
			f := c.form()
			q := url.Values{"was": {f.Was}, "place": {f.Place}, "lat": {strings.TrimSuffix(degreesNumber(f.Slider), ".0")}, "date": {f.Date}}
			if got := choiceOf(q, today); got.Place.Key != p.Key {
				t.Errorf("%s: its own form reads as %q", p.Key, got.Place.Name)
			}
		}
	}
}

func degreesNumber(v float64) string { return place{Lat: v}.inAddress() }

// TestLightRequests checks the three ways a choice arrives: the form
// without JavaScript is sent on to the choice's address, htmx gets the part
// that changes and pushes the address, and the slider on its way pushes
// nothing.
func TestLightRequests(t *testing.T) {
	h := newTestServer(t).routes()
	const form = "was=reykjavik+2026-12-24&place=quito&lat=64&date=2026-12-24&year=2027&with=lisbon&with="
	const want = "/light?date=2027-12-24&place=quito&with=lisbon"
	res := get(t, h, "/light?"+form, nil)
	if res.Status != http.StatusSeeOther || res.Header.Get("Location") != want {
		t.Errorf("form without htmx: %d to %q, want 303 to %s", res.Status, res.Header.Get("Location"), want)
	}
	res = get(t, h, "/light?"+form, from(htmxHeader(), "/light"))
	if res.Header.Get("HX-Push-Url") != want || strings.Contains(res.Body, "<html") ||
		!strings.Contains(res.Body, `<hx-partial hx-target="#status" hx-swap="innerHTML">Quito, 24 December 2027. The sun rises at`) {
		t.Errorf("form with htmx: push %q, body %.80q", res.Header.Get("HX-Push-Url"), res.Body)
	}
	for _, q := range []string{form + "&preview=1", "was=reykjavik+2026-12-24&place=reykjavik&lat=64&date=2026-12-24&year=2026&with=lisbon&with=nairobi&hp-w=500"} {
		if res := get(t, h, "/light?"+q, from(htmxHeader(), "/light")); res.Status != http.StatusOK || res.Header.Get("HX-Push-Url") != "" || strings.Contains(res.Body, "#status") {
			t.Errorf("%s: status %d, push %q, want 200 and none", q, res.Status, res.Header.Get("HX-Push-Url"))
		}
	}
	// Back and Forward ask for a whole page, as a browser would.
	history := htmxHeader()
	history.Set("HX-Request-Type", "full")
	if res := get(t, h, want, history); !strings.Contains(res.Body, "<html") {
		t.Error("a history restore does not get the whole page")
	}
}

// TestPickDate checks a click in the two charts whose days can be chosen,
// at both widths of the moon calendar.
func TestPickDate(t *testing.T) {
	h := newTestServer(t).routes()
	for _, tt := range []struct{ click, want string }{
		{"hp-chart=moon&hp-x=29&hp-y=Feb", "2028-02-29"},
		{"hp-chart=moon&hp-x=Feb&hp-y=29", "2028-02-29"},
		{"hp-chart=moon&hp-x=31&hp-y=Dec", "2028-12-31"},
		{"hp-chart=year&hp-x=1.0003", "2028-01-01"},
		{"hp-chart=year&hp-x=6.6670", "2028-06-21"},
		{"hp-chart=year&hp-x=12.9681", "2028-12-31"},
		{"hp-chart=moon&hp-x=30&hp-y=Feb", ""},
		{"hp-chart=moon&hp-x=0&hp-y=Feb", ""},
		{"hp-chart=height&hp-x=2028-06-21T12:00:00Z", ""},
	} {
		res := get(t, h, "/light?place=quito&date=2028-05-05&"+tt.click, from(htmxHeader(), "/light?place=quito&date=2028-05-05"))
		if tt.want == "" {
			if res.Status != http.StatusNoContent {
				t.Errorf("%s: status %d, want 204", tt.click, res.Status)
			}
			continue
		}
		if got := res.Header.Get("HX-Push-Url"); got != "/light?date="+tt.want+"&place=quito" {
			t.Errorf("%s: pushes %q, want %s", tt.click, got, tt.want)
		}
	}
	for _, year := range []int{2027, 2028} { // every day has its own place on the axis, and reads back
		last := 0.0
		for d := newYear(year); d.Year() == year; d = d.AddDate(0, 0, 1) {
			v := inMonths(d)
			if got := monthsDate(year, v); !got.Equal(d) || v <= last || v == math.Floor(v) {
				t.Fatalf("%s is %v on the axis, which reads as %s", d.Format(time.DateOnly), v, got.Format(time.DateOnly))
			}
			last = v
		}
	}
}

// TestMoonCell checks that the cell the stylesheet outlines is the chosen
// day's, at both widths.
func TestMoonCell(t *testing.T) {
	quito, _ := cityByKey("quito")
	day := utcDate(t, "2028-02-29")
	for width, want := range map[float64]string{400: "29, Feb", 800: "Feb, 29"} {
		svg, err := moonCalendar(quito, 2028, width).Render()
		if err != nil {
			t.Fatal(err)
		}
		_, cell, _ := strings.Cut(string(svg), `data-hp-i="`+strconv.Itoa(moonCell(day, width))+`"`)
		cell, _, ok := strings.Cut(cell, "</title>")
		if !ok || !strings.Contains(cell, "<title>"+want+":") {
			t.Errorf("%v wide: the marked cell is %.200s, want %s", width, cell, want)
		}
	}
}

// TestWords checks what the page says about days of every kind.
func TestWords(t *testing.T) {
	for _, tt := range []struct {
		query string
		says  []string
	}{
		{"place=quito&date=2027-03-20", []string{"The sun rises at 06:", "Every day has about 12 hours of sun", "UTC−5 on this date."}},
		{"place=tromso&date=2027-06-21", []string{"The sun does not set. At its lowest it stands 3° over the horizon. The next sunset is on 26 July.", "all 24 h", "The sun does not set from 19 May to 25 July, and it does not rise from 28 November to 14 January."}},
		{"place=tromso&date=2027-05-20", []string{"The sun does not set. At its lowest it touches the horizon."}},
		{"place=tromso&date=2027-12-21", []string{"The sun does not rise. There is twilight to see by from 09:31 to 13:53. The sun is back on 15 January."}},
		{"place=longyearbyen&date=2027-12-21", []string{"The sun does not rise. Around noon there is a deep twilight and no more. The sun is back on 16 February."}},
		{"lat=90&date=2027-12-21", []string{"Even at noon it is night.", "sun time"}},
		{"lat=90&date=2027-03-18", []string{"The sun rises at 17:50 and stays up through the night.", "6 h 10 min"}}, // for half a year
		{"lat=90&date=2027-09-25", []string{"The sun, up since the day before, sets at 09:17.", "9 h 17 min"}},
		{"lat=-90&date=2027-12-21", []string{"The sun does not set.", "90.0° S, 2027"}},
		{"place=reykjavik&date=2027-06-21", []string{"sets at 00:04 after midnight: 21 hours and 9 minutes of daylight.", "All night it stays light enough to see by."}},
		{"place=mcmurdo&date=2027-06-21", []string{"The sun does not rise.", "from 24 October to 18 February", "two steps"}},
		{"place=sydney&date=2027-06-21", []string{"The longest day has 14 hours and 25 minutes of sun, on 22 December", "UTC+10 on this date"}},
		{"place=sydney&date=2027-12-21", []string{"UTC+11 on this date"}}, // daylight saving time
		{"place=mumbai&date=2027-12-21", []string{"UTC+5:30 on this date."}},
		{"place=london&date=2027-03-27", []string{"rises at 05:48", "UTC+0 on this date"}}, // the day before the clocks change
		{"place=london&date=2027-03-28", []string{"rises at 06:46", "UTC+1 on this date"}},
		{"place=quito&date=1993-06-01", []string{"UTC−5 on this date. The step in the year chart is the clocks changing."}},
		{"place=buenos-aires&date=1974-12-01", []string{"The two steps in the year chart"}}, // both before July
		{"place=london&date=2028-02-29", []string{"Tuesday, 29 February 2028"}},
		{"place=london&date=2027-01-22", []string{"Full moon"}},
		{"lat=0&date=2027-01-22", []string{"0°, the equator, 2027"}},
	} {
		page := get(t, newTestServer(t).routes(), "/light?"+tt.query, nil).Body
		page = strings.ReplaceAll(page, "&#43;", "+")
		for _, want := range tt.says {
			if !strings.Contains(page, want) {
				i := max(0, strings.Index(page, `class="lead"`))
				t.Errorf("%s: the page does not say %q but %.300q", tt.query, want, page[i:])
			}
		}
	}
}

// TestSeasons checks the links to the equinoxes and solstices against the
// US Naval Observatory's table (https://aa.usno.navy.mil/data/Earth_Seasons):
// in 2027 March 20 20:25, June 21 14:11, September 23 06:02 and December 22
// 02:42 universal time, which is a day earlier or later on some clocks.
func TestSeasons(t *testing.T) {
	for _, tt := range []struct {
		place string
		want  [4]string
	}{
		{"lat=10", [4]string{"2027-03-20", "2027-06-21", "2027-09-23", "2027-12-22"}},
		{"place=honolulu", [4]string{"2027-03-20", "2027-06-21", "2027-09-22", "2027-12-21"}},
		{"place=sydney", [4]string{"2027-03-21", "2027-06-22", "2027-09-23", "2027-12-22"}},
	} {
		c := choiceOf(values(t, tt.place+"&date=2027-01-01"), epoch)
		for i, want := range tt.want {
			if got := c.season(i).Format(time.DateOnly); got != want {
				t.Errorf("%s: season %d on %s, want %s", tt.place, i, got, want)
			}
		}
	}
}

// TestEveryPlaceAndYear renders the almanac for each city and for latitudes
// from pole to pole, in the first year, the last and a leap year: it must
// not fail, and every day must have its place in the year chart.
func TestEveryPlaceAndYear(t *testing.T) {
	var places []place
	for _, r := range regions {
		places = append(places, r.Places...)
	}
	for lat := -90.0; lat <= 90; lat += 22.5 {
		places = append(places, latitude(lat))
	}
	for i, p := range places {
		year := []int{firstYear, 2028, lastYear}[i%3]
		c := choice{Place: p, Day: time.Date(year, 2, 28, 0, 0, 0, 0, time.UTC)}
		a, err := c.almanac(epoch, 600)
		if err != nil {
			t.Errorf("%s, %d: %v", p.Name, year, err)
			continue
		}
		for _, svg := range []string{string(a.Year), string(a.Height), string(a.Radar), string(a.Moon)} {
			if strings.Contains(svg, "NaN") || strings.Contains(svg, "No data") {
				t.Errorf("%s, %d: a chart lacks data: %.300s", p.Name, year, svg)
			}
		}
	}
}

// TestLightWidths checks that every chart is drawn as wide as light.css
// lays it out in a page area of the reported width.
func TestLightWidths(t *testing.T) {
	h := newTestServer(t).routes()
	for _, tt := range []struct{ w, year, height, moon, radar string }{
		{"328", "328", "328", "328", "328"}, {"720", "720", "720", "720", "440"}, {"1200", "1200", "768", "768", "384"},
	} {
		body := get(t, h, "/light?hp-w="+tt.w, htmxHeader()).Body
		for id, want := range map[string]string{"year": tt.year, "height": tt.height, "moon": tt.moon, "daylight": tt.radar} {
			i := strings.Index(body, `<svg xmlns="http://www.w3.org/2000/svg" id="`+id+`"`)
			if i < 0 || !strings.Contains(body[i:i+250], ` width="`+want+`"`) {
				t.Errorf("hp-w=%s: %s is not %s wide: %.250s", tt.w, id, want, body[max(i, 0):])
			}
		}
	}
}
