package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/ironystock/hyperplot/plot"
)

// paper is the look of the almanac, and its night edition: colors for the
// surface, the ink, the lines of up to three places, and seven steps from
// the dark of a new moon to the light of a full one.
var paper = plot.Theme{
	Light: plot.Palette{
		Surface: "#f6f0e2", Text: "#2a2118", TextMuted: "#65583f", Grid: "#ddd2ba", Axis: "#a3947a",
		Series:     [8]string{"#b8431f", "#2d5d7c", "#6f6f22", "#9a6a00", "#7b4a78", "#3d7a5e", "#8a5a3c", "#5a5a66"},
		Sequential: [7]string{"#1d2a4a", "#36446a", "#5a678c", "#8a92aa", "#c0bfba", "#ecdc9c", "#fff3b0"},
	},
	Dark: plot.Palette{
		Surface: "#151a2c", Text: "#f3ead3", TextMuted: "#b3ad9f", Grid: "#2b3249", Axis: "#59617d",
		Series:     [8]string{"#f08a5d", "#7fb7dc", "#c5c468", "#e0b04a", "#c792c4", "#7cc2a0", "#c99a78", "#a3a3b3"},
		Sequential: [7]string{"#0b1020", "#27304f", "#465177", "#747d9d", "#aeaeb4", "#e3d499", "#fff3b0"},
	},
}

// yearOf returns the sun's days at p in the year of day, January 1 first.
func yearOf(p place, year int) []sunDay {
	var days []sunDay
	for d := newYear(year); d.Year() == year; d = d.AddDate(0, 0, 1) {
		days = append(days, p.sunDay(d))
	}
	return days
}

func newYear(year int) time.Time { return time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC) }

// perStep is how many hours one unit of an hour axis spans. An axis has
// its ticks at round numbers, so an axis in hours would have them at 5, 10
// and 15 o'clock; one in steps of three hours has them at 3, 6 and 9, or
// 6, 12 and 18.
const perStep = 3

// inMonths writes a date as a number for the year chart's axis, whose unit
// is a month: 6.67 is 21 June. The first of a month stands a hair after the
// whole number, so that the axis's format can tell a day from a tick.
func inMonths(d time.Time) float64 {
	length := float64(d.AddDate(0, 1, -d.Day()).Day())
	return math.Round((float64(d.Month())+(float64(d.Day())-0.99)/length)*1e4) / 1e4
}

// monthsDate is the inverse of inMonths.
func monthsDate(year int, v float64) time.Time {
	first := time.Date(year, time.Month(math.Floor(v)), 1, 0, 0, 0, 0, time.UTC)
	length := float64(first.AddDate(0, 1, -1).Day())
	return first.AddDate(0, 0, int((v-math.Floor(v))*length))
}

// yearChart draws night, twilight and day at p over days, a year, with a
// line at the chosen one. Each band is an area from dawn to dusk painted
// over the longer one before it. The bands hide what is under them, and
// only a Shape can be drawn over the data; a Shape needs an axis of
// numbers, not times. So the chart counts in months, and spells the dates
// out itself.
//
// The clock's day starts at midnight, but a northern summer evening does
// not end there: in Reykjavik the sun sets at four minutes past. So the
// chart's day starts at the darkest moment of the shortest night instead,
// and no band is ever cut in two.
func yearChart(p place, days []sunDay, day time.Time, width, height float64) *plot.Chart {
	midsummer := time.Date(day.Year(), time.June, 21, 0, 0, 0, 0, time.UTC)
	if p.Lat < 0 {
		midsummer = midsummer.AddDate(0, 6, 0)
	}
	noon := p.noon(midsummer)
	first := (p.hours(noon, noon) - 12) / perStep
	if first == math.Round(first) {
		first += 1e-6 // so that no tick falls on an end; see below
	}
	last := first + 24/perStep

	x := make(plot.Floats, len(days))
	band := func(name, class string, of func(sunDay) stretch) plot.Area {
		a := plot.Area{Name: name, X: x, Class: class, Y: make([]float64, len(days)), Base: make([]float64, len(days))}
		for i, d := range days {
			s := of(d)
			// first and last, exactly, stand for "it does not come", and the
			// axis's format writes them so.
			from, to := first, last
			if !s.From.IsZero() {
				from = max(first, p.hours(s.From, d.Noon)/perStep)
			}
			if !s.To.IsZero() {
				to = p.hours(s.To, d.Noon) / perStep
			}
			if s.never() {
				from, to = math.NaN(), math.NaN()
			}
			a.Base[i], a.Y[i] = from, to
		}
		return a
	}
	for i, d := range days {
		x[i] = inMonths(d.Date)
	}
	sea := band("Night falls", "sea", func(d sunDay) stretch { return d.Nautical })
	dusk := band("Last light", "dusk", func(d sunDay) stretch { return d.Civil })
	light := band("Sunset", "day", func(d sunDay) stretch { return d.Day })
	at := inMonths(day)
	line := []plot.Figure{plot.ShapeLine(at, first, at, last)}
	return &plot.Chart{
		ID: "year", Title: "Night, twilight and day " + p.where() + ", " + strconv.Itoa(day.Year()),
		Description: "The hours of the day from bottom to top, for every day of the year. " + yearInWords(days),
		Width:       width, Height: height, Animate: true,
		Legend: plot.LegendHide, DirectLabels: plot.DirectLabelsHide,
		X: plot.Axis{
			Domain: [2]float64{1, x[len(x)-1]},
			Ticks:  monthTicks(width),
			Format: func(v float64) string {
				d := monthsDate(day.Year(), v)
				if v == math.Floor(v) {
					return d.Format("Jan")
				}
				return longDate(d)
			},
		},
		Y: plot.Axis{
			Domain: [2]float64{first, last}, Ticks: 8, NoGrid: true,
			Format: func(v float64) string {
				if v == first || v == last {
					return "none"
				}
				return hourText(v * perStep)
			},
		},
		Marks: []plot.Mark{
			plot.SpanY{From: first, To: last, Class: "night"},
			sea, dusk, light,
			// For the tooltip and the keyboard: its line is not drawn.
			plot.Line{Name: "Sunrise", X: x, Y: light.Base, Class: "sunrise"},
			// The chosen date: a light line under a dark one, to show on
			// every band. The rule is there for its label.
			plot.Shape{Figures: line, Over: true, Class: "halo"},
			plot.Shape{Figures: line, Over: true, Class: "chosen"},
			plot.RuleX{X: plot.Floats{at}, Labels: []string{shortDate(day)}},
		},
	}
}

// monthTicks asks for a label a month where they fit.
func monthTicks(width float64) int {
	if width < 560 {
		return 4
	}
	return 12
}

// hourText writes hours after midnight as a clock shows them, to the
// nearest minute: 24.07 is "00:04".
func hourText(h float64) string {
	m := int(math.Round(h*60)) % (24 * 60)
	if m < 0 {
		m += 24 * 60
	}
	return fmt.Sprintf("%02d:%02d", m/60, m%60)
}

func shortDate(t time.Time) string { return t.Format("2 January") }
func longDate(t time.Time) string  { return t.Format("2 January 2006") }

// heightChart draws how high the sun and the moon stand through the chosen
// day, over the sun's paths on the two solstices.
func heightChart(p place, day time.Time, width, height float64) *plot.Chart {
	noon := p.noon(day)
	from, to := p.at(day, 0), p.at(day, 24)
	// A bare latitude keeps sun time, so its day runs from one solar
	// midnight to the next, whatever the clock in Greenwich says.
	shift := time.Duration(0)
	if p.zone == nil {
		shift = noon.Sub(p.at(day, 12))
	}
	path := func(on time.Time, of func(time.Time, float64, float64) float64) (y []float64) {
		// The same hours on another date: a whole number of days away.
		away := on.Sub(day)
		for t := from; !t.After(to); t = t.Add(15 * time.Minute) {
			y = append(y, math.Round(of(t.Add(shift+away), p.Lat, p.Lon)*10)/10+0)
		}
		return y
	}
	var x plot.Times
	for t := from; !t.After(to); t = t.Add(15 * time.Minute) {
		x = append(x, t)
	}
	june := time.Date(day.Year(), time.June, 21, 0, 0, 0, 0, time.UTC)
	december := time.Date(day.Year(), time.December, 21, 0, 0, 0, 0, time.UTC)
	top := min(90, 90-math.Abs(p.Lat)+30)
	return &plot.Chart{
		ID: "height", Title: "How high the sun and the moon stand " + p.where() + " on " + longDate(day),
		Width: width, Height: height, Animate: true, DirectLabels: plot.DirectLabelsHide, Legend: plot.LegendHide,
		Location: from.Location(),
		X: plot.Axis{
			TimeDomain:      [2]time.Time{from, to},
			TimeFormat:      func(t time.Time) string { return t.Format("15:04") },
			TimeValueFormat: func(t time.Time) string { return t.Format("15:04 MST") },
		},
		Y: plot.Axis{Domain: [2]float64{-25, top}, Ticks: 4, Unit: "°", Format: func(v float64) string { return signed(v) }},
		Marks: []plot.Mark{
			plot.SpanY{From: -25, To: nautical, Class: "night"},
			plot.SpanY{From: nautical, To: civil, Class: "sea"},
			plot.SpanY{From: civil, To: 0, Class: "dusk"},
			plot.RuleY{Y: 0, Label: "Horizon"},
			plot.Line{Name: "Sun, 21 June", X: x, Y: path(june, sunAltitude), Slot: 4, Class: "solstice"},
			plot.Line{Name: "Sun, 21 December", X: x, Y: path(december, sunAltitude), Slot: 5, Class: "solstice"},
			plot.Line{Name: "Moon", X: x, Y: path(day, moonAltitude), Slot: 2, Class: "moon"},
			plot.Line{Name: "Sun", X: x, Y: path(day, sunAltitude), Slot: 1, Class: "sun"},
		},
	}
}

func signed(v float64) string {
	return strings.Replace(strconv.FormatFloat(v, 'f', -1, 64), "-", "−", 1)
}

var monthNames = func() (names plot.Categories) {
	for m := time.January; m <= time.December; m++ {
		names = append(names, m.String()[:3])
	}
	return names
}()

// daylightRadar compares the average length of the day, month by month, in
// up to three places.
func daylightRadar(places []place, year int, size float64) *plot.Chart {
	const ring = 6 // hours from ring to ring, for the reason perStep gives
	c := &plot.Chart{
		ID: "daylight", Title: "Hours of daylight by month, " + strconv.Itoa(year),
		Width: size, Height: size + 24, Animate: true,
		Y: plot.Axis{
			Domain: [2]float64{0, 24 / ring}, Ticks: 4, Unit: " h",
			Format: func(v float64) string { return strconv.FormatFloat(math.Round(v*ring*10)/10, 'f', -1, 64) },
		},
	}
	for i, p := range places {
		sum, n := make([]float64, 12), make([]float64, 12)
		for d := newYear(year); d.Year() == year; d = d.AddDate(0, 0, 1) {
			sum[d.Month()-1] += p.daylight(d).Hours()
			n[d.Month()-1]++
		}
		for m := range sum {
			sum[m] /= n[m] * ring
		}
		c.Marks = append(c.Marks, plot.Radar{Name: p.Name, X: monthNames, Y: sum, Slot: i + 1, Fill: i == 0})
	}
	return c
}

// moonNarrow is the width under which the moon calendar stands on its
// side: twelve months across and the days down, so that a phone's cells
// are wide enough to tap.
const moonNarrow = 560

// moonCalendar draws the share of the moon that is lit at noon, for every
// day of the year.
func moonCalendar(p place, year int, width float64) *plot.Chart {
	h := plot.Heatmap{Name: "Lit", Thresholds: []float64{3, 20, 40, 60, 80, 97}}
	add := func(month, day int) {
		lit := math.NaN() // there is no February 30
		if d := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC); d.Day() == day {
			lit = math.Round(moonLit(p.noon(d)) * 100)
		}
		h.X, h.Rows = append(h.X, strconv.Itoa(day)), append(h.Rows, monthNames[month-1])
		h.Y = append(h.Y, lit)
	}
	c := &plot.Chart{
		ID: "moon", Title: "How much of the moon is lit at noon " + p.where() + ", every day of " + strconv.Itoa(year),
		Width: width, Height: 380, Animate: true, Legend: plot.LegendHide, Y: plot.Axis{Unit: "%"},
	}
	if width < moonNarrow {
		for day := 1; day <= 31; day++ {
			for month := 1; month <= 12; month++ {
				add(month, day)
			}
		}
		h.X, h.Rows = h.Rows, h.X
		c.Height = 31*20 + 30
	} else {
		for month := 1; month <= 12; month++ {
			for day := 1; day <= 31; day++ {
				add(month, day)
			}
		}
	}
	c.Marks = []plot.Mark{h}
	return c
}

// moonCell returns the number of the cell of day in moonCalendar, which
// the chart writes on it as data-hp-i.
func moonCell(day time.Time, width float64) int {
	m, d := int(day.Month())-1, day.Day()-1
	if width < moonNarrow {
		return d*12 + m
	}
	return m*31 + d
}

// moonMarkCSS outlines the chosen day in the moon calendar. A heatmap takes
// no annotations, so the page's stylesheet does it: the figure around the
// chart has the class m0 to m371, and one rule says that a cell with the
// same number is the chosen one.
func moonMarkCSS() string {
	var b strings.Builder
	for i := range 12 * 31 {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `.m%d [data-hp-i="%d"]`, i, i)
	}
	b.WriteString("{stroke:var(--chosen)!important;stroke-width:3px;transform-box:fill-box;transform-origin:center;transform:scale(.8)}\n")
	return b.String()
}
