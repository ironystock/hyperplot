package main

import (
	"math"
	"testing"
	"time"
)

// The published values below were copied on 2026-12-24 from the
// Astronomical Applications Department of the US Naval Observatory,
// https://aa.usno.navy.mil: "Sun and Moon Data for One Day"
// (/api/rstt/oneday), "Phases of the Moon" (/api/moon/phases/year) and
// "Fraction of the Moon Illuminated" (/calculated/moon/fraction, at
// midnight universal time). They are given to the minute, and to 1%.

// utcDate returns midnight UTC of an ISO date.
func utcDate(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// within fails unless got lies no more than tol from the published minute
// want ("15:04", or "" for none), which stands for an instant rounded to
// it. Published tables give the events of a calendar day, and stretch those
// around a solar noon, so want may be a day away from got.
func within(t *testing.T, what string, got time.Time, want string, zone *time.Location, tol time.Duration) {
	t.Helper()
	if want == "" || got.IsZero() {
		if want != "" || !got.IsZero() {
			t.Errorf("%s: got %v, want %q", what, got, want)
		}
		return
	}
	w, err := time.Parse("15:04", want)
	if err != nil {
		t.Fatal(err)
	}
	g := got.In(zone)
	off := time.Duration(g.Hour()-w.Hour())*time.Hour + time.Duration(g.Minute()-w.Minute())*time.Minute +
		time.Duration(g.Second())*time.Second
	off = (off+36*time.Hour)%(24*time.Hour) - 12*time.Hour
	if off.Abs() > tol {
		t.Errorf("%s: got %s, want %s (off by %v)", what, g.Format("15:04:05"), want, off)
	}
}

func TestSunAgainstUSNO(t *testing.T) {
	// The times are in the zone's standard time, zone hours from UTC.
	tests := []struct {
		city, date                    string
		zone                          int
		dawn, rise, transit, set, end string // civil twilight around the day
	}{
		{"reykjavik", "2027-03-15", 0, "07:00", "07:47", "13:37", "19:28", "20:15"},
		{"reykjavik", "2027-06-21", 0, "", "02:55", "13:30", "00:04", ""},
		{"reykjavik", "2027-12-21", 0, "10:03", "11:22", "13:26", "15:29", "16:49"},
		{"tromso", "2027-02-10", 1, "07:28", "08:40", "11:58", "15:18", "16:30"},
		{"tromso", "2027-06-21", 1, "", "", "11:46", "", ""},
		{"tromso", "2027-12-21", 1, "09:31", "", "11:42", "", "13:53"},
		{"longyearbyen", "2027-10-20", 1, "07:04", "09:14", "11:42", "14:08", "16:18"},
		{"longyearbyen", "2028-04-10", 1, "", "02:43", "11:59", "21:23", ""},
		{"lisbon", "2024-02-29", 0, "06:43", "07:10", "12:49", "18:29", "18:55"},
		{"lisbon", "2027-08-01", 0, "05:08", "05:38", "12:43", "19:48", "20:17"},
		{"nairobi", "2027-01-05", 3, "06:10", "06:32", "12:38", "18:44", "19:06"},
		{"nairobi", "2027-07-04", 3, "06:13", "06:36", "12:37", "18:39", "19:01"},
		{"singapore", "2050-09-23", 8, "06:33", "06:54", "12:57", "19:00", "19:21"},
		{"sydney", "1987-06-10", 10, "06:28", "06:56", "11:54", "16:53", "17:20"},
		{"sydney", "2026-12-24", 10, "04:13", "04:42", "11:55", "19:07", "19:36"},
		{"new-york", "1975-04-20", -5, "04:42", "05:11", "11:55", "18:40", "19:09"},
		{"new-york", "2027-11-07", -5, "06:04", "06:33", "11:40", "16:46", "17:15"},
		{"ushuaia", "2090-06-21", -3, "09:14", "09:59", "13:35", "17:12", "17:57"},
		{"mcmurdo", "2027-02-25", 12, "", "03:19", "13:06", "22:44", ""},
	}
	for _, tt := range tests {
		t.Run(tt.city+" "+tt.date, func(t *testing.T) {
			p, ok := cityByKey(tt.city)
			if !ok {
				t.Fatal("no such city")
			}
			zone := time.FixedZone("", tt.zone*3600)
			d := p.sunDay(utcDate(t, tt.date))
			// A published minute is up to 30 s from the instant, and the
			// sun moves by up to 9 minutes a day where it grazes the
			// horizon, as at Reykjavik in June, whose sunset at 00:04 is
			// the one before that day's noon.
			const tol = 61 * time.Second
			within(t, "noon", d.Noon, tt.transit, zone, tol)
			within(t, "sunrise", d.Day.From, tt.rise, zone, tol)
			within(t, "sunset", d.Day.To, tt.set, zone, tol)
			within(t, "dawn", d.Civil.From, tt.dawn, zone, tol)
			within(t, "dusk", d.Civil.To, tt.end, zone, tol)
			if want := tt.rise == "" && tt.date[5:7] == "06"; d.Day.Always != want {
				t.Errorf("the sun is up all day: %v, want %v", d.Day.Always, want)
			}
		})
	}
}

// TestSunAcrossTheYear checks the daylight of whole years in every place
// for what holds anywhere: the stretches nest, and the length of the day
// changes smoothly.
func TestSunAcrossTheYear(t *testing.T) {
	places := []place{latitude(0), latitude(66.6), latitude(-66.6), latitude(90), latitude(-90)}
	for _, r := range regions {
		places = append(places, r.Places...)
	}
	for _, p := range places {
		last := time.Duration(-1)
		for d := utcDate(t, "2028-01-01"); d.Year() == 2028; d = d.AddDate(0, 0, 3) {
			s := p.sunDay(d)
			day, dusk, sea := s.Day.length(s.Noon), s.Civil.length(s.Noon), s.Nautical.length(s.Noon)
			if day < 0 || day > dusk || dusk > sea || sea > 24*time.Hour {
				t.Errorf("%s on %s: day %v, civil %v, nautical %v", p.Name, d.Format(time.DateOnly), day, dusk, sea)
			}
			if limit := 3 * time.Hour; last >= 0 && math.Abs(p.Lat) < 70 && (day-last).Abs() > limit {
				t.Errorf("%s on %s: %v of daylight, three days after %v", p.Name, d.Format(time.DateOnly), day, last)
			}
			last = day
			if h := p.hours(s.Noon, s.Noon); h < 11 || h > 15 {
				t.Errorf("%s on %s: solar noon at %v on the clock", p.Name, d.Format(time.DateOnly), h)
			}
		}
	}
}

func TestMoonPhasesAgainstUSNO(t *testing.T) {
	tests := []struct {
		deg  float64
		want string
	}{
		{270, "1975-01-04T19:04"},
		{0, "1975-02-11T05:17"},
		{90, "1975-03-20T20:05"},
		{180, "1975-04-25T19:55"},
		{270, "1975-06-01T23:22"},
		{0, "1975-07-09T04:10"},
		{90, "1975-08-14T02:24"},
		{180, "1975-09-20T11:50"},
		{0, "2000-01-06T18:14"},
		{90, "2000-02-12T23:21"},
		{180, "2000-03-20T04:44"},
		{270, "2000-04-26T19:30"},
		{0, "2027-01-07T20:24"},
		{180, "2027-01-22T12:17"},
		{90, "2027-02-14T07:58"},
		{180, "2027-03-22T10:44"},
		{270, "2027-04-28T20:18"},
		{0, "2027-06-04T19:40"},
		{90, "2027-07-10T18:39"},
		{180, "2027-08-17T07:29"},
		{270, "2027-09-23T10:20"},
		{0, "2027-10-29T13:36"},
		{90, "2027-12-06T05:22"},
		{0, "2060-01-03T16:40"},
		{90, "2060-02-08T21:41"},
		{180, "2060-03-17T03:41"},
		{270, "2060-04-23T18:54"},
		{180, "2060-08-12T00:51"},
		{270, "2060-09-17T01:00"},
		{90, "2060-11-30T23:11"},
	}
	for _, tt := range tests {
		want, err := time.Parse("2006-01-02T15:04", tt.want)
		if err != nil {
			t.Fatal(err)
		}
		got := nextPhase(want.AddDate(0, 0, -6), tt.deg)
		if off := got.Sub(want); off.Abs() > 3*time.Minute {
			t.Errorf("phase %v near %s: got %s, off by %v", tt.deg, tt.want, got.Format(time.RFC3339), off)
		}
	}
}

// TestNextPhase checks that the next phase is the same from every day before
// it, back to the one before. The moon is up to a day off its average pace,
// which a search from close by does not notice.
func TestNextPhase(t *testing.T) {
	for deg, published := range map[float64][]string{ // of 2026
		0:   {"01-18T19:52", "02-17T12:01", "03-19T01:23", "04-17T11:52", "05-16T20:01", "06-15T02:54", "07-14T09:43", "08-12T17:37", "09-11T03:27", "10-10T15:50", "11-09T07:02", "12-09T00:52"},
		90:  {"01-26T04:47", "02-24T12:27", "03-25T19:18", "04-24T02:32", "05-23T11:11", "06-21T21:55", "07-21T11:05", "08-20T02:46", "09-18T20:44", "10-18T16:12", "11-17T11:48", "12-17T05:42"},
		180: {"01-03T10:03", "02-01T22:09", "03-03T11:38", "04-02T02:12", "05-01T17:23", "05-31T08:45", "06-29T23:56", "07-29T14:36", "08-28T04:18", "09-26T16:49", "10-26T04:12", "11-24T14:53", "12-24T01:28"},
		270: {"01-10T15:48", "02-09T12:43", "03-11T09:38", "04-10T04:51", "05-09T21:10", "06-08T10:00", "07-07T19:29", "08-06T02:21", "09-04T07:51", "10-03T13:25", "11-01T20:28", "12-01T06:08", "12-30T18:59"},
	} {
		var last time.Time
		for _, s := range published {
			want, err := time.Parse("2006-01-02T15:04", "2026-"+s)
			if err != nil {
				t.Fatal(err)
			}
			if last.IsZero() {
				last = want.AddDate(0, 0, -20)
			}
			for from := last.Add(time.Hour); from.Before(want.Add(-time.Hour)); from = from.Add(24 * time.Hour) {
				if got := nextPhase(from, deg); got.Sub(want).Abs() > 3*time.Minute {
					t.Errorf("phase %v after %s: got %s, want %s", deg, from.Format(time.DateOnly), got.Format(time.RFC3339), s)
				}
			}
			last = want
		}
	}
}

func TestMoonLitAgainstUSNO(t *testing.T) {
	// The first five days of each month of 2027.
	published := [5][12]float64{
		{0.38, 0.26, 0.43, 0.32, 0.30, 0.18, 0.14, 0.03, 0.00, 0.01, 0.07, 0.08},
		{0.28, 0.18, 0.33, 0.23, 0.21, 0.11, 0.07, 0.00, 0.02, 0.05, 0.13, 0.14},
		{0.20, 0.12, 0.25, 0.16, 0.14, 0.05, 0.02, 0.01, 0.07, 0.11, 0.20, 0.22},
		{0.13, 0.06, 0.17, 0.09, 0.07, 0.01, 0.00, 0.04, 0.14, 0.18, 0.29, 0.30},
		{0.07, 0.03, 0.11, 0.04, 0.03, 0.00, 0.01, 0.10, 0.23, 0.27, 0.38, 0.39},
	}
	for d, months := range published {
		for m, want := range months {
			at := time.Date(2027, time.Month(m+1), d+1, 0, 0, 0, 0, time.UTC)
			if got := moonLit(at); math.Abs(got-want) > 0.0061 {
				t.Errorf("%s: %.4f lit, want %.2f", at.Format(time.DateOnly), got, want)
			}
		}
	}
}

func TestMoonriseAgainstUSNO(t *testing.T) {
	tests := []struct {
		city, date string
		zone       int
		rise, set  string
	}{
		{"reykjavik", "2027-03-15", 0, "", ""},
		{"reykjavik", "2027-06-21", 0, "01:23", "05:08"},
		{"reykjavik", "2027-12-21", 0, "03:00", "12:45"},
		{"tromso", "2027-02-10", 1, "07:43", "22:13"},
		{"tromso", "2027-05-15", 1, "13:57", "01:49"},
		{"longyearbyen", "2028-04-10", 1, "", ""},
		{"lisbon", "2024-02-29", 0, "23:25", "09:16"},
		{"nairobi", "2027-01-05", 3, "04:22", "16:52"},
		{"singapore", "2050-09-23", 8, "12:12", ""},
		{"sydney", "1987-06-10", 10, "15:09", "04:48"},
		{"new-york", "2027-11-07", -5, "13:30", ""},
		{"ushuaia", "2090-06-21", -3, "02:42", "14:11"},
	}
	for _, tt := range tests {
		t.Run(tt.city+" "+tt.date, func(t *testing.T) {
			p, _ := cityByKey(tt.city)
			zone := time.FixedZone("", tt.zone*3600)
			y, m, d := utcDate(t, tt.date).Date()
			from := time.Date(y, m, d, 0, 0, 0, 0, zone)
			rise, set := moonTimes(from, from.AddDate(0, 0, 1), p.Lat, p.Lon)
			within(t, "moonrise", rise, tt.rise, zone, 2*time.Minute)
			within(t, "moonset", set, tt.set, zone, 2*time.Minute)
		})
	}
}

// TestMeeusMoon is the worked example 47.a of Astronomical Algorithms: the
// moon's place on 1992 April 12 at 0h dynamical time.
func TestMeeusMoon(t *testing.T) {
	got := moon(time.Date(1992, 4, 12, 0, 0, 0, 0, time.UTC).Add(-deltaT))
	if math.Abs(got.lon-133.167265) > 0.01 || math.Abs(got.lat+3.229126) > 0.01 || math.Abs(got.dist-368409.7) > 60 {
		t.Errorf("got %+v, want longitude 133.167265, latitude -3.229126, distance 368409.7", got)
	}
}
