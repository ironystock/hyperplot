package main

import (
	"bytes"
	"errors"
	"html/template"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// A year of light: /light is the almanac, whole for a browser and the part
// that changes for htmx. What the reader has chosen is in the address and
// nowhere else.

// choice is what the almanac shows.
type choice struct {
	Place place
	Day   time.Time // midnight UTC of the date; the almanac's year is its year
	With  []place   // up to two cities to compare with
	Night bool      // the night edition
}

// The years the almanac covers. Time zones are on record from 1970 on; for
// years to come the page assumes that today's rules stay.
const firstYear, lastYear = 1970, 2100

func (c choice) query() string {
	q := url.Values{"date": {c.Day.Format(time.DateOnly)}}
	if c.Place.Key != "" {
		q.Set("place", c.Place.inAddress())
	} else {
		q.Set("lat", c.Place.inAddress())
	}
	for _, p := range c.With {
		q.Add("with", p.Key)
	}
	if c.Night {
		q.Set("edition", "night")
	}
	return q.Encode()
}

func (c choice) address() string { return "/light?" + c.query() }

// on returns c for another date, kept within the years of the almanac.
func (c choice) on(day time.Time) choice {
	c.Day = inYears(day)
	return c
}

func inYears(day time.Time) time.Time {
	if day.Year() < firstYear {
		return newYear(firstYear)
	}
	if day.Year() > lastYear {
		return newYear(lastYear+1).AddDate(0, 0, -1)
	}
	return day
}

// inYear moves a date to another year. February 29 becomes the 28th in a
// year without one.
func inYear(day time.Time, year int) time.Time {
	moved := time.Date(year, day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	if moved.Month() != day.Month() {
		moved = moved.AddDate(0, 0, -1)
	}
	return moved
}

// choiceOf reads the choice in q, the parameters of an address or of the
// form. What is missing or not valid falls back to a default, so every
// address shows a page.
//
// The form shows two things twice: the place as a city in a list and as a
// latitude on a slider, and the year in the date and on its own. When they
// disagree, the one the reader changed wins, and "was", the place and the
// date that the form was filled in with, tells which that is. It works the
// same with and without JavaScript.
func choiceOf(q url.Values, today time.Time) choice {
	reykjavik, _ := cityByKey("reykjavik")
	c := choice{Place: reykjavik, Day: inYears(today), Night: q.Get("edition") == "night"}
	wasPlace, wasDate, form := strings.Cut(q.Get("was"), " ")

	picked, isCity := cityByKey(q.Get("place"))
	slider, isLat := parseLatitude(q.Get("lat"))
	old, known := placeOf(wasPlace)
	switch form = form && known; {
	case form && isCity && picked.Key != old.Key:
		c.Place = picked // a city from the list
	case form && isLat && slider.Lat != sliderValue(old):
		c.Place = slider // the slider has moved
	case form && !isCity && old.Key != "":
		c.Place = latitude(old.Lat) // "Any latitude" from the list
	case form:
		c.Place = old
	case isCity:
		c.Place = picked
	case isLat:
		c.Place = slider
	}

	if d, err := time.Parse(time.DateOnly, q.Get("date")); err == nil {
		c.Day = inYears(d)
	}
	if year, err := strconv.Atoi(q.Get("year")); err == nil {
		if old, err := time.Parse(time.DateOnly, wasDate); err != nil || year != old.Year() {
			c.Day = inYear(c.Day, min(max(year, firstYear), lastYear))
		}
	}

	with := q["with"]
	if len(q) == 0 { // the bare address
		with = []string{"lisbon", "nairobi"}
	}
	for _, key := range with {
		p, ok := cityByKey(key)
		same := func(o place) bool { return o.Key == key }
		if ok && key != c.Place.Key && len(c.With) < 2 && !slices.ContainsFunc(c.With, same) {
			c.With = append(c.With, p)
		}
	}
	return c
}

// placeOf reads a place as an address or the form names it: a city's key,
// or a latitude.
func placeOf(s string) (place, bool) {
	if p, ok := cityByKey(s); ok {
		return p, true
	}
	return parseLatitude(s)
}

func parseLatitude(s string) (place, bool) {
	lat, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || !(math.Abs(lat) <= 90) { // the comparison is false for NaN
		return place{}, false
	}
	return latitude(lat), true
}

// inAddress is how an address names p, the inverse of placeOf.
func (p place) inAddress() string {
	if p.Key != "" {
		return p.Key
	}
	return strconv.FormatFloat(p.Lat, 'f', -1, 64)
}

// sliderValue is where the latitude slider stands for p: the slider moves
// in half degrees.
func sliderValue(p place) float64 { return math.Round(p.Lat*2)/2 + 0 }

// pick returns c with the date the reader clicked in the year chart or the
// moon calendar. ok is false for a click that names no date, such as one
// on February 30.
func (c choice) pick(sel hx.Selection) (choice, bool) {
	switch sel.Chart {
	case "year":
		if v, err := sel.Float(); err == nil && v >= 1 && v < 13 {
			return c.on(monthsDate(c.Day.Year(), v)), true
		}
	case "moon":
		// Its columns are days or months, whichever fits the screen.
		month, day := slices.Index(monthNames, sel.Y)+1, sel.X
		if month == 0 {
			month, day = slices.Index(monthNames, sel.X)+1, sel.Y
		}
		d, err := strconv.Atoi(day)
		t := time.Date(c.Day.Year(), time.Month(month), d, 0, 0, 0, 0, time.UTC)
		if err == nil && month > 0 && t.Day() == d && int(t.Month()) == month {
			return c.on(t), true
		}
	}
	return c, false
}

// ---- What the page shows ----------------------------------------------------

type lightPage struct {
	Night   bool
	Edition string // the address of the other edition
	Almanac almanac
}

// almanac is everything that a new choice changes.
type almanac struct {
	Title, Summary string
	ClockNote      string // which time the page shows
	Form           lightForm
	Steps          []step
	Day            dayWords

	Year, Height, Radar, Moon template.HTML
	MoonClass                 string // marks the chosen day; see moonMarkCSS
	Tables                    []table
	YearNumber                int
}

type lightForm struct {
	Was        string
	Regions    []region
	Place      string // the key of the chosen city, "" for a bare latitude
	Slider     float64
	Latitude   string
	Date       string
	Year       int
	First, End int
	With       [2]string
	Night      bool
}

// step is a link to another date.
type step struct{ Name, Address string }

type table struct {
	Title string
	HTML  template.HTML
}

func (c choice) form() lightForm {
	f := lightForm{
		Regions: regions, Place: c.Place.Key, Slider: sliderValue(c.Place), Latitude: degrees(math.Round(c.Place.Lat*10) / 10),
		Date: c.Day.Format(time.DateOnly), Year: c.Day.Year(), First: firstYear, End: lastYear, Night: c.Night,
	}
	f.Was = c.Place.inAddress() + " " + f.Date
	for i, p := range c.With {
		f.With[i] = p.Key
	}
	return f
}

func (c choice) steps(today time.Time) []step {
	out := []step{
		{"Day before", c.on(c.Day.AddDate(0, 0, -1)).address()},
		{"Day after", c.on(c.Day.AddDate(0, 0, 1)).address()},
	}
	for i, name := range []string{"March equinox", "June solstice", "September equinox", "December solstice"} {
		out = append(out, step{name, c.on(c.season(i)).address()})
	}
	return append(out, step{"Today", c.on(today).address()})
}

// season returns the date, at the chosen place, on which the sun passes the
// i-th quarter of its yearly path: 0 is the March equinox.
func (c choice) season(i int) time.Time {
	guess := time.Date(c.Day.Year(), time.Month(3+3*i), 21, 0, 0, 0, 0, time.UTC)
	off := func(t time.Time) float64 { return halfTurn(sun(t).lon - float64(90*i)) }
	at, ok := crossing(off, guess.AddDate(0, 0, -4), guess.AddDate(0, 0, 5))
	if !ok {
		return guess // unreachable for the years the almanac covers
	}
	if c.Place.zone != nil {
		at = at.In(c.Place.zone)
	}
	y, m, d := at.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// almanac renders everything for c, for a page area width pixels wide.
func (c choice) almanac(today time.Time, width float64) (almanac, error) {
	days := yearOf(c.Place, c.Day.Year())
	a := almanac{
		Title: c.Place.Name, YearNumber: c.Day.Year(), Summary: yearInWords(days), ClockNote: clockNote(c.Place, c.Day),
		Form: c.form(), Steps: c.steps(today), Day: c.dayWords(days),
		MoonClass: "m" + strconv.Itoa(moonCell(c.Day, lightColumns(width).moon)),
	}
	w := lightColumns(width)
	yearHeight := 360.0
	if w.year < 560 {
		yearHeight = 260
	}
	var err error
	draw := func(c *plot.Chart, tabled bool) template.HTML {
		svg, e := c.HTML()
		if tabled {
			t, e2 := c.Table()
			a.Tables = append(a.Tables, table{c.Title, t})
			e = errors.Join(e, e2)
		}
		err = errors.Join(err, e)
		return svg
	}
	a.Year = draw(yearChart(c.Place, days, c.Day, w.year, yearHeight), false)
	a.Height = draw(heightChart(c.Place, c.Day, w.height, w.high), false)
	a.Radar = draw(daylightRadar(append([]place{c.Place}, c.With...), c.Day.Year(), w.radar), true)
	a.Moon = draw(moonCalendar(c.Place, c.Day.Year(), w.moon), true)
	return a, err
}

type lightWidths struct{ year, height, moon, radar, high float64 }

// lightColumns returns the widths of the charts in a page area of the given
// width, as light.css lays them out.
func lightColumns(width float64) lightWidths {
	if width < 900 {
		return lightWidths{width, width, width, min(width, 440), 280}
	}
	third := math.Floor((width - 48) / 3)
	return lightWidths{year: width, height: width - 48 - third, moon: width - 48 - third, radar: third, high: 400}
}

// ---- Handler ------------------------------------------------------------------

// light serves the almanac: the whole page, or, to htmx, the part inside
// #almanac. The requests are a page load, the form (a new choice, or the
// slider on its way), a click on a chart, and a new width.
func (s *server) light(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	today := s.today()
	c := choiceOf(q, today)
	if sel, ok := hx.Selected(r); ok {
		if c, ok = c.pick(sel); !ok {
			w.WriteHeader(http.StatusNoContent) // htmx swaps nothing
			return
		}
	}
	if !hx.IsPartial(r) {
		if q.Has("was") {
			// The form, sent without JavaScript: give the choice its own
			// short address, so that it can be linked.
			http.Redirect(w, r, c.address(), http.StatusSeeOther)
			return
		}
		a, err := c.almanac(today, firstWidth(r))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		other := c
		other.Night = !c.Night
		s.render(w, r, "light", lightPage{Night: c.Night, Edition: other.address(), Almanac: a})
		return
	}
	a, err := c.almanac(today, chartWidth(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var b bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&b, "almanac", a); err != nil {
		s.fail(w, r, err)
		return
	}
	// A new choice goes into the address bar and is announced. A new width
	// shows what the address already says, and the slider sends preview
	// while it is on its way: only where it stops is a choice.
	before, err := url.Parse(r.Header.Get("HX-Current-URL"))
	if err == nil && !q.Has("preview") && choiceOf(before.Query(), today).address() != c.address() {
		w.Header().Set("HX-Push-Url", c.address())
		b.Write(hx.Partial("#status", "innerHTML", []byte(template.HTMLEscapeString(
			a.Title+", "+longDate(c.Day)+". "+a.Day.Sun))))
	}
	h := w.Header()
	h.Set("Cache-Control", "no-cache")
	h.Set("Vary", "User-Agent, "+hx.HeaderRequest+", "+hx.HeaderRequestType)
	writeHTML(w, b.Bytes())
}
