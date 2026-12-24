package main

import (
	"math"
	"time"
)

// Where the sun and the moon are, after Jean Meeus, Astronomical
// Algorithms (2nd edition, 1998): chapter 12 for sidereal time, 25 for the
// sun, 47 for the moon and 48 for its lit share. The sun is good to about
// 0.01°, and the moon, from the largest terms of its series, to better than
// 0.01° in longitude. That puts sunrise and sunset within a minute of the
// tables of the US Naval Observatory, and new and full moons within a few
// minutes (sky_test.go says where the published values come from).
// What no formula knows is the air: refraction near the horizon differs
// from day to day, and moves a real sunrise by a minute or two, or by far
// more near the poles.

// How high the center of the sun stands, in degrees, at the moments an
// almanac names. At sunrise and sunset its upper edge touches the horizon:
// the disc's radius is 16' and refraction lifts it 34'.
const (
	horizon  = -50.0 / 60
	civil    = -6.0  // bright enough to read outdoors
	nautical = -12.0 // the horizon at sea is still visible
)

// deltaT is how far the even time of the orbits runs ahead of the clock's
// UTC: 69 s now. It was 40 s in 1970, and nobody can know it for 2100; the
// difference moves the moon by less than its own width in an hour, and a
// moon phase by less than a minute.
const deltaT = 69 * time.Second

func sind(deg float64) float64 { return math.Sin(deg * math.Pi / 180) }
func cosd(deg float64) float64 { return math.Cos(deg * math.Pi / 180) }

// turn brings an angle in degrees into [0, 360).
func turn(deg float64) float64 {
	if deg = math.Mod(deg, 360); deg < 0 {
		deg += 360
	}
	return deg
}

// halfTurn brings an angle in degrees into [-180, 180).
func halfTurn(deg float64) float64 { return turn(deg+180) - 180 }

// daysSince2000 is t in days after noon UTC on January 1, 2000.
func daysSince2000(t time.Time) float64 {
	return (float64(t.Unix()) + float64(t.Nanosecond())/1e9 - 946728000) / 86400
}

// centuries is t in centuries of orbital time after the same noon.
func centuries(t time.Time) float64 { return daysSince2000(t.Add(deltaT)) / 36525 }

// body is a place in the sky seen from the center of the earth: ecliptic
// longitude and latitude in degrees, and distance in km.
type body struct{ lon, lat, dist float64 }

const astronomicalUnit = 149597870.7 // km

// sun returns the sun's apparent place.
func sun(t time.Time) body {
	c := centuries(t)
	mean := 280.46646 + 36000.76983*c + 0.0003032*c*c
	m := 357.52911 + 35999.05029*c - 0.0001537*c*c
	center := (1.914602-0.004817*c)*sind(m) + (0.019993-0.000101*c)*sind(2*m) + 0.000289*sind(3*m)
	e := 0.016708634 - 0.000042037*c
	return body{
		// Less 0.00569° because the light we see left eight minutes ago.
		lon:  turn(mean + center - 0.00569 + nutation(c)),
		dist: astronomicalUnit * 1.000001018 * (1 - e*e) / (1 + e*cosd(m+center)),
	}
}

// nutation is the main swing of the earth's axis, in degrees of longitude.
func nutation(c float64) float64 { return -0.00478 * sind(125.04-1934.136*c) }

// lunarTerm is one term of the moon's series: multiples of the four
// angles, and the amplitudes in longitude (10⁻⁶ degrees) and distance (m).
type lunarTerm struct{ d, m, mm, f, lon, dist float64 }

var (
	lunarTerms = []lunarTerm{
		{0, 0, 1, 0, 6288774, -20905355},
		{2, 0, -1, 0, 1274027, -3699111},
		{2, 0, 0, 0, 658314, -2955968},
		{0, 0, 2, 0, 213618, -569925},
		{0, 1, 0, 0, -185116, 48888},
		{0, 0, 0, 2, -114332, -3149},
		{2, 0, -2, 0, 58793, 246158},
		{2, -1, -1, 0, 57066, -152138},
		{2, 0, 1, 0, 53322, -170733},
		{2, -1, 0, 0, 45758, -204586},
		{0, 1, -1, 0, -40923, -129620},
		{1, 0, 0, 0, -34720, 108743},
		{0, 1, 1, 0, -30383, 104755},
		{2, 0, 0, -2, 15327, 10321},
		{0, 0, 1, 2, -12528, 0},
		{0, 0, 1, -2, 10980, 79661},
		{4, 0, -1, 0, 10675, -34782},
		{0, 0, 3, 0, 10034, -23210},
		{4, 0, -2, 0, 8548, -21636},
		{2, 1, -1, 0, -7888, 24208},
		{2, 1, 0, 0, -6766, 30824},
		{1, 0, -1, 0, -5163, -8379},
		{1, 1, 0, 0, 4987, -16675},
		{2, -1, 1, 0, 4036, -12831},
		{2, 0, 2, 0, 3994, -10445},
		{4, 0, 0, 0, 3861, -11650},
		{2, 0, -3, 0, 3665, 14403},
		{0, 1, -2, 0, -2689, -7003},
		{2, 0, -1, 2, -2602, 0},
		{2, -1, -2, 0, 2390, 10056},
		{1, 0, 1, 0, -2348, 6322},
		{2, -2, 0, 0, 2236, -9884},
	}
	// lunarLatitude is the same for latitude: no distance.
	lunarLatitude = []lunarTerm{
		{0, 0, 0, 1, 5128122, 0},
		{0, 0, 1, 1, 280602, 0},
		{0, 0, 1, -1, 277693, 0},
		{2, 0, 0, -1, 173237, 0},
		{2, 0, -1, 1, 55413, 0},
		{2, 0, -1, -1, 46271, 0},
		{2, 0, 0, 1, 32573, 0},
		{0, 0, 2, 1, 17198, 0},
		{2, 0, 1, -1, 9266, 0},
		{0, 0, 2, -1, 8822, 0},
		{2, -1, 0, -1, 8216, 0},
		{2, 0, -2, -1, 4324, 0},
		{2, 0, 1, 1, 4200, 0},
		{2, 1, 0, -1, -3359, 0},
		{2, -1, -1, 1, 2463, 0},
		{2, -1, 0, 1, 2211, 0},
		{2, -1, -1, -1, 2065, 0},
		{0, 1, -1, -1, -1870, 0},
	}
)

// moon returns the moon's apparent place.
func moon(t time.Time) body {
	c := centuries(t)
	mean := turn(218.3164477 + 481267.88123421*c - 0.0015786*c*c) // the moon's mean longitude
	d := turn(297.8501921 + 445267.1114034*c - 0.0018819*c*c)     // from the sun
	m := turn(357.5291092 + 35999.0502909*c - 0.0001536*c*c)      // the sun, from its nearest point
	mm := turn(134.9633964 + 477198.8675055*c + 0.0087414*c*c)    // the moon, from its nearest point
	f := turn(93.2720950 + 483202.0175233*c - 0.0036539*c*c)      // from where its path crosses the sun's
	e := 1 - 0.002516*c - 0.0000074*c*c                           // the earth's orbit is getting rounder

	sum := func(terms []lunarTerm) (lon, dist float64) {
		for _, k := range terms {
			arg := k.d*d + k.m*m + k.mm*mm + k.f*f
			w := 1.0
			for range int(math.Abs(k.m)) {
				w *= e
			}
			lon += w * k.lon * sind(arg)
			dist += w * k.dist * cosd(arg)
		}
		return lon, dist
	}
	lon, dist := sum(lunarTerms)
	lat, _ := sum(lunarLatitude)
	a1 := 119.75 + 131.849*c // Venus
	lon += 3958*sind(a1) + 1962*sind(mean-f)
	lat += -2235*sind(mean) + 382*sind(313.45+481266.484*c) + 127*sind(mean-mm) - 115*sind(mean+mm)
	return body{
		lon:  turn(mean + lon/1e6 + nutation(c)),
		lat:  lat / 1e6,
		dist: 385000.56 + dist/1000,
	}
}

// altitude returns how high b stands over the horizon at t, in degrees, as
// seen from latitude and longitude (east positive) at sea level. It leaves
// refraction out: the constants above and moonDip allow for it.
func (b body) altitude(t time.Time, lat, lon float64) float64 {
	c := centuries(t)
	tilt := 23.4392911 - 0.0130042*c + 0.00256*cosd(125.04-1934.136*c)
	sinDec := sind(b.lat)*cosd(tilt) + cosd(b.lat)*sind(tilt)*sind(b.lon)
	ra := math.Atan2(sind(b.lon)*cosd(tilt)-sind(b.lat)/cosd(b.lat)*sind(tilt), cosd(b.lon)) * 180 / math.Pi
	days := daysSince2000(t)
	sidereal := 280.46061837 + 360.98564736629*days + nutation(c)*cosd(tilt)
	hourAngle := turn(sidereal) + lon - ra
	sinAlt := sind(lat)*sinDec + cosd(lat)*math.Sqrt(1-sinDec*sinDec)*cosd(hourAngle)
	alt := math.Asin(max(-1, min(1, sinAlt))) * 180 / math.Pi
	// Standing on the surface, not at the center, lowers a near body:
	// by up to 1° for the moon and 9" for the sun.
	return alt - 6378.14/b.dist*cosd(alt)*180/math.Pi
}

func sunAltitude(t time.Time, lat, lon float64) float64  { return sun(t).altitude(t, lat, lon) }
func moonAltitude(t time.Time, lat, lon float64) float64 { return moon(t).altitude(t, lat, lon) }

// solarNoon returns when the sun is highest at lon, near guess: the moment
// the sun's hour angle is zero.
func solarNoon(guess time.Time, lon float64) time.Time {
	t := guess
	for range 3 {
		s, c := sun(t), centuries(t)
		tilt := 23.4392911 - 0.0130042*c + 0.00256*cosd(125.04-1934.136*c)
		ra := math.Atan2(sind(s.lon)*cosd(tilt), cosd(s.lon)) * 180 / math.Pi
		hourAngle := halfTurn(280.46061837 + 360.98564736629*daysSince2000(t) + lon - ra)
		t = t.Add(-time.Duration(hourAngle / 360 * 24 * float64(time.Hour)))
	}
	return t
}

// crossing returns when f passes zero between a and b, to the second. It
// reports false when f has the same sign at both ends.
func crossing(f func(time.Time) float64, a, b time.Time) (time.Time, bool) {
	fa, fb := f(a), f(b)
	if (fa < 0) == (fb < 0) {
		return time.Time{}, false
	}
	// The Illinois variant of false position: a straight line between the
	// ends, with the weight of an end that stays put halved each time.
	for side := 0; b.Sub(a) > time.Second; {
		t := a.Add(time.Duration(float64(b.Sub(a)) * fa / (fa - fb)))
		ft := f(t)
		if math.Abs(ft) < 1e-5 {
			return t, true
		}
		if (ft < 0) == (fa < 0) {
			a, fa = t, ft
			if side == -1 {
				fb /= 2
			}
			side = -1
		} else {
			b, fb = t, ft
			if side == 1 {
				fa /= 2
			}
			side = 1
		}
	}
	return a, true
}

// moonLit returns the share of the moon's disc that is lit at t, 0 to 1.
func moonLit(t time.Time) float64 {
	s, m := sun(t), moon(t)
	away := math.Acos(cosd(m.lat) * cosd(m.lon-s.lon)) // from the sun, as seen from earth
	// The angle at the moon between the sun and the earth.
	phase := math.Atan2(s.dist*math.Sin(away), m.dist-s.dist*math.Cos(away))
	return (1 + math.Cos(phase)) / 2
}

// moonAge returns how far the moon has moved ahead of the sun at t, in
// degrees: 0 is a new moon, 90 the first quarter, 180 a full moon.
func moonAge(t time.Time) float64 { return turn(moon(t).lon - sun(t).lon) }

// nextPhase returns the first moment after t when moonAge is deg.
func nextPhase(t time.Time, deg float64) time.Time {
	ahead := turn(deg - moonAge(t))
	const perDay = 360 / 29.530589 // degrees a day, on average
	in := func(deg float64) time.Duration { return time.Duration(deg / perDay * 24 * float64(time.Hour)) }
	off := func(t time.Time) float64 { return halfTurn(moonAge(t) - deg) }
	// The moon hurries and lags: over a few weeks it can be more than a day
	// off its average. So correct the guess by what it misses, twice.
	guess := t.Add(in(ahead))
	for range 2 {
		guess = guess.Add(-in(off(guess)))
	}
	at, ok := crossing(off, guess.Add(-20*time.Hour), guess.Add(20*time.Hour))
	if !ok {
		return guess // unreachable for the years the page serves
	}
	if at.Before(t) { // t itself is a few minutes after the phase
		return nextPhase(t.Add(24*time.Hour), deg)
	}
	return at
}

// moonDip is how high the moon's center stands at moonrise and moonset:
// its upper edge is on the horizon, lifted by refraction. altitude already
// takes the parallax off.
func moonDip(t time.Time) float64 {
	radius := math.Asin(1737.4/moon(t).dist) * 180 / math.Pi
	return -34.0/60 - radius
}

// moonTimes returns when the moon rises and sets between from and to. A
// zero time means it does not: about once a month a day has no moonrise,
// or no moonset.
func moonTimes(from, to time.Time, lat, lon float64) (rise, set time.Time) {
	f := func(t time.Time) float64 { return moonAltitude(t, lat, lon) - moonDip(t) }
	const step = 20 * time.Minute // short enough not to miss a brief appearance by much
	for a := from; a.Before(to); a = a.Add(step) {
		b := a.Add(step)
		if b.After(to) {
			b = to
		}
		at, ok := crossing(f, a, b)
		switch {
		case !ok:
		case f(b) > f(a):
			if rise.IsZero() {
				rise = at
			}
		case set.IsZero():
			set = at
		}
	}
	return rise, set
}
