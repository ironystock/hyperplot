package main

import (
	"fmt"
	"math"
	"time"
	_ "time/tzdata" // the time zones, for systems without them, such as Windows
)

// place is somewhere to stand: a city, or a bare latitude from the slider.
type place struct {
	Key      string // names a city in the address; "" for a bare latitude
	Name     string
	Lat, Lon float64 // degrees, north and east positive

	// zone is the city's time zone, nil for a bare latitude, which has
	// no clock of its own and keeps sun time: noon is when the sun is
	// highest.
	zone *time.Location
}

// region groups the cities in the lists, from the equator to the poles.
type region struct {
	Name   string
	Places []place
}

func city(key, name string, lat, lon float64, zone string) place {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		panic(err) // unreachable: time/tzdata is embedded, and a test loads every city
	}
	return place{Key: key, Name: name, Lat: lat, Lon: lon, zone: loc}
}

var regions = []region{
	{"Near the equator", []place{
		city("quito", "Quito", -0.18, -78.47, "America/Guayaquil"),
		city("nairobi", "Nairobi", -1.29, 36.82, "Africa/Nairobi"),
		city("singapore", "Singapore", 1.35, 103.82, "Asia/Singapore"),
		city("mumbai", "Mumbai", 19.08, 72.88, "Asia/Kolkata"),
		city("honolulu", "Honolulu", 21.31, -157.86, "Pacific/Honolulu"),
	}},
	{"Southern middle latitudes", []place{
		city("cape-town", "Cape Town", -33.92, 18.42, "Africa/Johannesburg"),
		city("sydney", "Sydney", -33.87, 151.21, "Australia/Sydney"),
		city("buenos-aires", "Buenos Aires", -34.60, -58.38, "America/Argentina/Buenos_Aires"),
		city("wellington", "Wellington", -41.29, 174.78, "Pacific/Auckland"),
		city("ushuaia", "Ushuaia", -54.80, -68.30, "America/Argentina/Ushuaia"),
	}},
	{"Northern middle latitudes", []place{
		city("tokyo", "Tokyo", 35.68, 139.69, "Asia/Tokyo"),
		city("lisbon", "Lisbon", 38.72, -9.14, "Europe/Lisbon"),
		city("new-york", "New York", 40.71, -74.01, "America/New_York"),
		city("london", "London", 51.51, -0.13, "Europe/London"),
		city("stockholm", "Stockholm", 59.33, 18.07, "Europe/Stockholm"),
	}},
	{"The far north", []place{
		city("anchorage", "Anchorage", 61.22, -149.90, "America/Anchorage"),
		city("reykjavik", "Reykjavik", 64.15, -21.94, "Atlantic/Reykjavik"),
		city("tromso", "Tromsø", 69.65, 18.96, "Europe/Oslo"),
		city("longyearbyen", "Longyearbyen", 78.22, 15.65, "Arctic/Longyearbyen"),
	}},
	{"The far south", []place{
		city("mcmurdo", "McMurdo Station", -77.85, 166.67, "Antarctica/McMurdo"),
	}},
}

// cityByKey finds a city by its name in the address.
func cityByKey(key string) (place, bool) {
	for _, r := range regions {
		for _, p := range r.Places {
			if p.Key == key {
				return p, true
			}
		}
	}
	return place{}, false
}

// latitude returns the place of a bare latitude, to a tenth of a degree.
func latitude(lat float64) place {
	lat = math.Round(lat*10)/10 + 0 // + 0 turns -0 into 0
	return place{Name: degrees(lat), Lat: lat}
}

// degrees writes a latitude, such as "64.2° N".
func degrees(lat float64) string {
	switch {
	case lat > 0:
		return fmt.Sprintf("%.1f° N", lat)
	case lat < 0:
		return fmt.Sprintf("%.1f° S", -lat)
	}
	return "0°, the equator"
}

// where names p in a sentence: "in Quito", "at 5.0° N".
func (p place) where() string {
	switch {
	case p.Key != "":
		return "in " + p.Name
	case p.Lat == 0:
		return "at the equator"
	}
	return "at " + p.Name
}

// noon returns when the sun is highest on the date of day, which is
// midnight UTC of that date (every date in this program is).
func (p place) noon(day time.Time) time.Time {
	return solarNoon(p.at(day, 12), p.Lon)
}

// at returns the moment when p's clock shows hour on the date of day.
func (p place) at(day time.Time, hour int) time.Time {
	loc := p.zone
	if loc == nil {
		loc = time.UTC
	}
	y, m, d := day.Date()
	return time.Date(y, m, d, hour, 0, 0, 0, loc)
}

// hours returns what the clock at p shows at t, in hours after midnight on
// the date whose solar noon is noon: 24.1 is six minutes past the next
// midnight, and -0.5 half an hour before the last.
func (p place) hours(t, noon time.Time) float64 {
	if p.zone == nil {
		return 12 + t.Sub(noon).Hours()
	}
	// Both wall clocks are read as if they were UTC, so that a change to
	// or from daylight saving time between midnight and t cannot shift
	// the difference.
	return wall(t.In(p.zone)).Sub(wall(noon.In(p.zone)).Truncate(24 * time.Hour)).Hours()
}

func wall(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
}

// stretch is the part of a day around solar noon in which the sun stands
// higher than some altitude. From and To are zero when the sun does not
// cross that altitude: then Always says whether it stays above it from one
// solar midnight to the next, or below.
type stretch struct {
	From, To time.Time
	Always   bool
}

func (s stretch) never() bool { return !s.Always && s.From.IsZero() && s.To.IsZero() }

// length is how long the stretch lasts.
func (s stretch) length(noon time.Time) time.Duration {
	if s.never() {
		return 0
	}
	from, to := s.From, s.To
	if from.IsZero() {
		from = noon.Add(-12 * time.Hour)
	}
	if to.IsZero() {
		to = noon.Add(12 * time.Hour)
	}
	return to.Sub(from)
}

// above returns the stretch around noon in which the sun is higher than
// level, in degrees. At the poles noon means nothing: there the sun climbs
// or sinks all day, and comes up or goes down once a year.
func (p place) above(noon time.Time, level float64) stretch {
	f := func(t time.Time) float64 { return sunAltitude(t, p.Lat, p.Lon) - level }
	var s stretch
	from, okFrom := crossing(f, noon.Add(-12*time.Hour), noon)
	to, okTo := crossing(f, noon, noon.Add(12*time.Hour))
	if f(noon) < 0 { // what is crossed after noon, if anything, is a sunrise
		from, okFrom, to, okTo = to, okTo, from, okFrom
	}
	if okFrom {
		s.From = from
	}
	if okTo {
		s.To = to
	}
	s.Always = !okFrom && !okTo && f(noon) > 0
	return s
}

// sunDay is what the sun does at a place on one date.
type sunDay struct {
	Date time.Time // midnight UTC of the date
	Noon time.Time
	// Day is from sunrise to sunset. Civil is from dawn to dusk, when it
	// is light enough outdoors to do without a lamp, and Nautical until
	// it is truly dark at sea.
	Day, Civil, Nautical stretch
}

func (p place) sunDay(day time.Time) sunDay {
	noon := p.noon(day)
	return sunDay{day, noon, p.above(noon, horizon), p.above(noon, civil), p.above(noon, nautical)}
}

// daylight returns how long the sun is up at p on the date of day.
func (p place) daylight(day time.Time) time.Duration {
	noon := p.noon(day)
	return p.above(noon, horizon).length(noon)
}
