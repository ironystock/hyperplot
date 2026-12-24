package main

import (
	"math"
	"sync"
)

// The flight is worked out once, when the server starts, by stepping a
// two-stage rocket through the laws of motion: thrust along its axis, drag
// against the air, gravity toward the center of a round earth, and the
// mass of the propellant burned. Nothing on the page is drawn by hand, so
// speed, altitude and propellant agree with each other at every second.
//
// The rocket, Plover, is fictional, and its numbers are of the size of
// today's medium launchers. Two things are left out: the turning of the
// earth, which would give the rocket a push, and the wind.

const (
	earthRadius = 6371e3        // m
	gravity     = 3.986004e14   // the earth's mass times the gravitational constant, m³/s²
	g0          = 9.80665       // m/s², the g of "3 g" and of specific impulse
	seaPressure = 101325.0      // Pa
	seaDensity  = 1.225         // kg/m³
	airScale    = 7400.0        // m: up there the air is e times thinner
	orbitHeight = 200e3         // m, the circular orbit it aims for
	dragArea    = 0.36 * 11.0   // m²: the drag coefficient times the cross-section
	payload     = 14500.0       // kg
	fairing     = 1900.0        // kg
	maxLoad     = 4 * g0        // the engines throttle down to keep the push below this
)

// stage is one of the rocket's two: masses in kg, thrust in N at sea level
// and in vacuum, and exhaust speed in m/s in vacuum.
type stage struct{ empty, propellant, thrustSea, thrustVacuum, exhaust float64 }

var (
	booster = stage{empty: 27e3, propellant: 405e3, thrustSea: 7050e3, thrustVacuum: 7700e3, exhaust: 311 * g0}
	upper   = stage{empty: 4500, propellant: 109e3, thrustSea: 0, thrustVacuum: 960e3, exhaust: 348 * g0}
)

const (
	engines        = 9     // on the booster
	boosterReserve = 0.015 // the share of its propellant the booster keeps
)

// Seconds of flight. The count starts at countFrom, and the page follows
// the flight to flightEnd; then the next count begins.
const (
	countFrom = -60
	flightEnd = 660
	cycle     = flightEnd - countFrom
)

// reading is what the ground sees at one second of the flight.
type reading struct {
	Altitude  float64 // km
	Climb     float64 // km/h, straight up
	Speed     float64 // km/h
	Downrange float64 // km over the ground
	Load      float64 // g, what a passenger would feel
	Pressure  float64 // kPa, the air pressing on the nose: ½ρv²
	Booster   float64 // % of its propellant left
	Upper     float64 // % of its propellant left
	Burning   int     // engines burning
}

// flight is one trajectory, a reading for every second from countFrom to
// flightEnd, and the seconds at which its events happened.
type flight struct {
	readings []reading
	when     map[string]int
}

// at returns the reading at second t.
func (f *flight) at(t int) reading {
	return f.readings[min(max(t, countFrom), flightEnd)-countFrom]
}

// flights returns the plan and the flight that happens. They differ in one
// thing: on the way up, one of the booster's nine engines shuts down.
var flights = sync.OnceValues(func() (plan, actual *flight) {
	return simulate(math.Inf(1)), simulate(engineOutAt)
})

const engineOutAt = 98 // seconds after liftoff

// pitchProgram is how steeply the booster points, in degrees over the
// horizon, at seconds after liftoff: straight up, then over toward the
// east, slowly while the air is thick.
var pitchProgram = [][2]float64{
	{0, 90}, {12, 90}, {30, 80}, {60, 63}, {90, 49}, {120, 38}, {150, 30}, {180, 26},
}

func pitchAt(t float64) float64 {
	for i := 1; i < len(pitchProgram); i++ {
		if a, b := pitchProgram[i-1], pitchProgram[i]; t < b[0] {
			return a[1] + (b[1]-a[1])*(t-a[0])/(b[0]-a[0])
		}
	}
	return pitchProgram[len(pitchProgram)-1][1]
}

// simulate flies the rocket in steps of 1/20 s. engineOut is when one of
// the booster's engines shuts down, in seconds after liftoff.
func simulate(engineOut float64) *flight {
	const dt = 0.05
	f := &flight{when: map[string]int{}}
	var (
		r, angle      = earthRadius, 0.0 // where it is: distance from the center, and around it
		up, along     float64            // m/s
		tank1, tank2  = booster.propellant, upper.propellant
		dry           = booster.empty + upper.empty + payload + fairing
		stacked       = true        // the booster is still attached
		off           = math.Inf(1) // when its engines went off
		inOrbit       bool
		peakAir       float64
	)
	note := func(event string, t float64) {
		if _, done := f.when[event]; !done {
			f.when[event] = int(math.Round(t))
		}
	}
	for t := countFrom; t < 0; t++ {
		n := 0
		if t >= -2 {
			n = engines
		}
		// The engines run up on the ground for the last seconds; what they
		// burn there is topped up until the clamps let go.
		f.readings = append(f.readings, reading{Load: 1, Booster: 100, Upper: 100, Burning: n})
	}
	for step := 0; step <= flightEnd*20; step++ {
		t := float64(step) * dt
		h, speed := r-earthRadius, math.Hypot(up, along)
		density := seaDensity * math.Exp(-h/airScale)
		air := density * speed * speed / 2
		mass := dry + tank2
		if stacked {
			mass += tank1
		}

		// Which engines burn, how hard, and where they point.
		var thrust, flow, pitch float64
		burning := 0
		switch {
		case tank1 > boosterReserve*booster.propellant && math.IsInf(off, 1):
			burning = engines
			if t >= engineOut {
				burning--
				note("engine-out", t)
			}
			share := float64(burning) / engines
			full := booster.thrustVacuum - (booster.thrustVacuum-booster.thrustSea)*density/seaDensity
			throttle := min(1, maxLoad*mass/(full*share))
			if t >= 56 && t < 90 { // ease off while the air presses hardest
				throttle = min(throttle, 0.85)
			}
			thrust = full * share * throttle
			flow = booster.thrustVacuum / booster.exhaust * share * throttle
			pitch = pitchAt(t)
			tank1 = max(0, tank1-flow*dt)
		case math.IsInf(off, 1):
			off = t
			note("cutoff", t)
		case t >= off+3 && stacked: // the booster falls away, with what is left in its tanks
			stacked = false
			dry -= booster.empty
			note("separation", t)
		case t >= off+10 && !inOrbit:
			note("second-stage", t)
			burning = 1
			thrust = upper.thrustVacuum * min(1, maxLoad*mass/upper.thrustVacuum)
			flow = thrust / upper.exhaust
			pitch = steer(r, up, along, thrust, mass)
			tank2 = max(0, tank2-flow*dt)
			if along >= math.Sqrt(gravity/r) {
				inOrbit = true
				note("orbit", t)
			}
		}
		if h > 110e3 && f.when["fairing"] == 0 {
			dry -= fairing
			note("fairing", t)
		}
		if h > 100e3 {
			note("space", t)
		}
		if speed > max(340-4.1*h/1000, 295) { // sound is slower in the cold air higher up
			note("mach", t)
		}
		if air > peakAir && t < 120 {
			peakAir = air
			f.when["maxq"] = int(math.Round(t))
		}

		// What it feels: everything but gravity.
		drag := air * dragArea
		pushUp := thrust * sind(pitch) / mass
		pushAlong := thrust * cosd(pitch) / mass
		if speed > 0 {
			pushUp -= drag * up / speed / mass
			pushAlong -= drag * along / speed / mass
		}
		if step%20 == 0 {
			f.readings = append(f.readings, reading{
				Altitude: h / 1000, Climb: up * 3.6, Speed: speed * 3.6, Downrange: angle * earthRadius / 1000,
				Load: math.Hypot(pushUp, pushAlong) / g0, Pressure: air / 1000,
				Booster: 100 * tank1 / booster.propellant, Upper: 100 * tank2 / upper.propellant,
				Burning: burning,
			})
		}
		up += (pushUp - gravity/(r*r) + along*along/r) * dt
		along += (pushAlong - up*along/r) * dt
		r += up * dt
		angle += along / r * dt
	}
	f.when["release"] = f.when["orbit"] + 45
	return f
}

// steer returns the pitch that brings the second stage to orbitHeight,
// level and at orbital speed, all at once: it works out how long the
// engine still has to burn, and from that how hard it must push upward now.
func steer(r, up, along, thrust, mass float64) float64 {
	orbital := math.Sqrt(gravity / (earthRadius + orbitHeight))
	flow := thrust / upper.exhaust
	left := max(4, mass/flow*(1-math.Exp((along-orbital)/upper.exhaust)))
	need := 6*(earthRadius+orbitHeight-r)/(left*left) - 4*up/left // smooth path to height, ending level
	need += gravity/(r*r) - along*along/r                         // and hold what falls
	return math.Asin(max(-0.5, min(0.9, need*mass/thrust))) * 180 / math.Pi
}
