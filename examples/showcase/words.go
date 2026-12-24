package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// The almanac in words: what the charts show, said for the chosen place and
// date.

// dayWords is the chosen date in words and times.
type dayWords struct {
	Date  string
	Sun   string // a sentence or two
	Moon  string
	Times []fact
}

func (c choice) dayWords(days []sunDay) dayWords {
	p := c.Place
	d := days[c.Day.YearDay()-1]
	clock := func(t time.Time) string {
		if t.IsZero() {
			return "none"
		}
		return hourText(p.hours(t, d.Noon))
	}
	length := d.Day.length(d.Noon)
	return dayWords{
		Date: c.Day.Format("Monday, 2 January 2006"),
		Sun:  sunInWords(p, d),
		Moon: moonInWords(p, d),
		Times: []fact{
			{"First light", clock(d.Civil.From), ""},
			{"Sunrise", clock(d.Day.From), ""},
			{"Sun highest", clock(d.Noon), fmt.Sprintf("at %s°", signed(math.Round(sunAltitude(d.Noon, p.Lat, p.Lon))+0))},
			{"Sunset", clock(d.Day.To), ""},
			{"Last light", clock(d.Civil.To), ""},
			{"Daylight", lengthText(length), ""},
		},
	}
}

// lengthText writes how long the sun is up: "21 h 9 min".
func lengthText(d time.Duration) string {
	m := int(d.Round(time.Minute) / time.Minute)
	switch m {
	case 0:
		return "none"
	case 24 * 60:
		return "all 24 h"
	}
	return fmt.Sprintf("%d h %d min", m/60, m%60)
}

// changeInWords compares a day's length with that of the day before, as one
// more sentence. A change of under a second is not worth one.
func changeInWords(d time.Duration) string {
	s := int(d.Abs().Round(time.Second) / time.Second)
	if s == 0 {
		return ""
	}
	text := plural(s%60, "second")
	if s >= 60 {
		text = plural(s/60, "minute")
		if s%60 != 0 {
			text += " and " + plural(s%60, "second")
		}
	}
	if d < 0 {
		return " That is " + text + " less than the day before."
	}
	return " That is " + text + " more than the day before."
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

// inWords writes a length of time in a sentence: "21 hours and 9 minutes".
func inWords(d time.Duration) string {
	m := int(d.Round(time.Minute) / time.Minute)
	switch h := m / 60; {
	case h == 0:
		return plural(m, "minute")
	case m%60 == 0:
		return plural(h, "hour")
	default:
		return plural(h, "hour") + " and " + plural(m%60, "minute")
	}
}

func sunInWords(p place, d sunDay) string {
	clock := func(t time.Time) string {
		s := hourText(p.hours(t, d.Noon))
		switch h := p.hours(t, d.Noon); {
		case h >= 24:
			s += " after midnight"
		case h < 0:
			s += " the evening before"
		}
		return s
	}
	day := d.Day
	switch {
	case day.Always:
		s := "The sun does not set. At its lowest it touches the horizon."
		if low := sunAltitude(d.Noon.Add(12*time.Hour), p.Lat, p.Lon); low >= 0.5 {
			s = fmt.Sprintf("The sun does not set. At its lowest it stands %.0f° over the horizon.", low)
		}
		if next, ok := p.nextDay(d.Date, func(s stretch) bool { return !s.Always }); ok {
			s += " The next sunset is on " + shortDate(next) + "."
		}
		return s
	case day.never():
		s := "The sun does not rise."
		switch {
		case d.Civil.never() && d.Nautical.never():
			s += " Even at noon it is night."
		case d.Civil.never():
			s += " Around noon there is a deep twilight and no more."
		case !d.Civil.From.IsZero() && !d.Civil.To.IsZero():
			s += " There is twilight to see by from " + clock(d.Civil.From) + " to " + clock(d.Civil.To) + "."
		}
		if next, ok := p.nextDay(d.Date, func(s stretch) bool { return !s.never() }); ok {
			s += " The sun is back on " + shortDate(next) + "."
		}
		return s
	case day.From.IsZero():
		return "The sun, up since the day before, sets at " + clock(day.To) + "."
	case day.To.IsZero():
		return "The sun rises at " + clock(day.From) + " and stays up through the night."
	}
	s := "The sun rises at " + clock(day.From) + " and sets at " + clock(day.To) + ": " + inWords(day.length(d.Noon)) + " of daylight." + changeInWords(day.length(d.Noon)-p.daylight(d.Date.AddDate(0, 0, -1)))
	switch {
	case d.Civil.Always:
		s += " All night it stays light enough to see by."
	case d.Nautical.Always:
		s += " The night is a deep twilight from end to end."
	}
	return s
}

// nextDay returns the first date after day whose daylight passes test,
// within the next 200 days.
func (p place) nextDay(day time.Time, test func(stretch) bool) (time.Time, bool) {
	for i := 1; i <= 200; i++ {
		d := day.AddDate(0, 0, i)
		if test(p.above(p.noon(d), horizon)) {
			return d, true
		}
	}
	return time.Time{}, false
}

func moonInWords(p place, d sunDay) string {
	from, to := p.at(d.Date, 0), p.at(d.Date, 24)
	if p.zone == nil {
		from, to = d.Noon.Add(-12*time.Hour), d.Noon.Add(12*time.Hour)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s, %.0f%% lit at noon.", phaseName(from, to, d.Noon), 100*moonLit(d.Noon))
	switch rise, set := moonTimes(from, to, p.Lat, p.Lon); {
	case rise.IsZero() && set.IsZero():
		if moonAltitude(d.Noon, p.Lat, p.Lon) > 0 {
			b.WriteString(" The moon is up all day and all night.")
		} else {
			b.WriteString(" The moon does not rise.")
		}
	case rise.IsZero():
		fmt.Fprintf(&b, " The moon sets at %s and does not rise.", hourText(p.hours(set, d.Noon)))
	case set.IsZero():
		fmt.Fprintf(&b, " The moon rises at %s and does not set.", hourText(p.hours(rise, d.Noon)))
	case set.Before(rise):
		fmt.Fprintf(&b, " The moon sets at %s and rises at %s.", hourText(p.hours(set, d.Noon)), hourText(p.hours(rise, d.Noon)))
	default:
		fmt.Fprintf(&b, " The moon rises at %s and sets at %s.", hourText(p.hours(rise, d.Noon)), hourText(p.hours(set, d.Noon)))
	}
	date := func(t time.Time) string {
		if p.zone != nil {
			return t.In(p.zone).Format("2 January")
		}
		return t.UTC().Format("2 January")
	}
	fmt.Fprintf(&b, " Next full moon: %s. Next new moon: %s.", date(nextPhase(to, 180)), date(nextPhase(to, 0)))
	return b.String()
}

// phaseName names the moon's shape on the day from from to to.
func phaseName(from, to, noon time.Time) string {
	for i, name := range []string{"New moon", "First quarter", "Full moon", "Last quarter"} {
		if nextPhase(from, float64(90*i)).Before(to) {
			return name
		}
	}
	return []string{"Waxing crescent", "Waxing gibbous", "Waning gibbous", "Waning crescent"}[int(moonAge(noon)/90)]
}

// yearInWords says what the year's daylight is like, in a sentence or two.
func yearInWords(days []sunDay) string {
	longest, shortest := &days[0], &days[0]
	for i := range days {
		d := &days[i]
		if d.Day.length(d.Noon) > longest.Day.length(longest.Noon) {
			longest = d
		}
		if d.Day.length(d.Noon) < shortest.Day.length(shortest.Noon) {
			shortest = d
		}
	}
	long, short := longest.Day.length(longest.Noon), shortest.Day.length(shortest.Noon)
	if long-short < 30*time.Minute {
		return "Every day has about 12 hours of sun, the whole year round."
	}
	summer := "The longest day has " + inWords(long) + " of sun, on " + shortDate(longest.Date)
	if from, to, ok := spell(days, func(s stretch) bool { return s.Always }); ok {
		summer = "The sun does not set from " + shortDate(from) + " to " + shortDate(to)
	}
	winter := "the shortest has " + inWords(short) + ", on " + shortDate(shortest.Date)
	if from, to, ok := spell(days, stretch.never); ok {
		winter = "it does not rise from " + shortDate(from) + " to " + shortDate(to)
		if !longest.Day.Always {
			winter = "the sun does not rise from " + shortDate(from) + " to " + shortDate(to)
		}
	}
	return summer + ", and " + winter + "."
}

// spell returns the first and the last date of the stretch of days that pass
// test. In the southern summer it goes over the new year: then the first
// date is late in the year and the last one early.
func spell(days []sunDay, test func(stretch) bool) (first, last time.Time, ok bool) {
	n := len(days)
	for i := range days {
		d := &days[i]
		if !test(d.Day) {
			continue
		}
		if !test(days[(i+n-1)%n].Day) {
			first, ok = d.Date, true
		}
		if !test(days[(i+1)%n].Day) {
			last = d.Date
		}
	}
	return first, last, ok
}

// clockNote says which time the page shows.
func clockNote(p place, day time.Time) string {
	if p.zone == nil {
		return "A bare latitude has no clock of its own, so times are sun time: at 12:00 the sun is highest. Clocks in a city there can be an hour or two off."
	}
	_, now := p.at(day, 12).Zone()
	s := "Times are what a clock in " + p.Name + " shows: " + offset(now) + " on this date"
	steps := 0
	_, before := p.at(newYear(day.Year()), 12).Zone()
	for d := newYear(day.Year()); d.Year() == day.Year(); d = d.AddDate(0, 0, 1) {
		if _, after := p.at(d, 12).Zone(); after != before {
			steps, before = steps+1, after
		}
	}
	switch steps {
	case 0:
		return s + "."
	case 1: // a country began or ended daylight saving time, or changed its zone
		return s + ". The step in the year chart is the clocks changing."
	}
	return s + ". The two steps in the year chart are the clocks changing for daylight saving time."
}

// offset writes seconds east of Greenwich as "UTC+5:30".
func offset(seconds int) string {
	sign := "+"
	if seconds < 0 {
		sign, seconds = "−", -seconds
	}
	if m := seconds / 60 % 60; m != 0 {
		return fmt.Sprintf("UTC%s%d:%02d", sign, seconds/3600, m)
	}
	return fmt.Sprintf("UTC%s%d", sign, seconds/3600)
}
