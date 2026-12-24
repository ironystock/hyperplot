package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// event is one moment of the flight that has a name: a line in the flight
// log, a dot on the altitude chart and something to read.
type event struct {
	Key  string // names it in the address and on its dot (hp-key)
	Name string
	Rule string // the label of its line on the altitude chart, "" for no label
	At   int    // when it happened, in seconds after liftoff
	Plan int    // when it should have
	// Surprise marks an event that was not in the plan: the log keeps
	// quiet about it until it has happened.
	Surprise bool
	Story    string
}

// script is the flight's events with their stories; the seconds come from
// the simulation. The ones that compare the flight with the plan are found
// in events.
var script = []event{
	{Key: "power", Name: "On its own power", Story: "The tower's cables are off. From here the rocket runs on its batteries, and the count is in the hands of its computer."},
	{Key: "ignition", Name: "Engines start", Story: "All nine engines come up to full thrust while clamps hold the rocket to the pad. Two seconds is enough to see that every one of them is healthy."},
	{Key: "liftoff", Name: "Liftoff", Rule: "Liftoff", Story: "The clamps let go. The rocket weighs 562 tonnes, nine tenths of it propellant, and its engines push with only a quarter more than that, so it leaves slowly."},
	{Key: "mach", Name: "Faster than sound", Story: "The rocket overtakes its own noise. On the ground the roar goes on for more than a minute, from a place in the sky it has already left."},
	{Key: "maxq", Name: "Max Q", Rule: "Max Q", Story: "The air presses on the nose harder than it ever will again. Speed is still rising, but the air is thinning faster. The engines have eased off for half a minute to spare the structure."},
	{Key: "engine-out", Name: "Engine 5 shuts down", Rule: "Engine 5 out", Surprise: true, Story: "One of the nine engines stops. The computer shares its propellant among the other eight, which will burn longer to make up for it. Climbing more slowly, the rocket drops below its planned path."},
	{Key: "cutoff", Name: "Booster engines off", Rule: "Engines off", Story: "The booster is down to its last drops, and the engines stop. For ten seconds nothing pushes: whoever rode along would float."},
	{Key: "separation", Name: "Stages separate", Story: "Springs push the empty booster away. It weighs 27 tonnes, and there is no reason to carry it any further."},
	{Key: "second-stage", Name: "Second stage starts", Story: "One engine, built for empty space, takes over. It pushes with an eighth of the booster's force and will burn for more than six minutes."},
	{Key: "space", Name: "In space", Story: "One hundred kilometers up, where by convention space begins. The rocket is far from staying there: it has a third of the speed that an orbit needs."},
	{Key: "fairing", Name: "Nose cone opens", Rule: "Nose cone off", Story: "There is no air left to protect the satellite from, so the two halves of the nose cone fall away, and with them nearly two tonnes."},
	{Key: "lowest", Name: "Furthest below the plan", Surprise: true, Story: "This is as far as the lost engine sets the flight back. The second stage steers a little steeper than planned, and from here the gap closes."},
	{Key: "half", Name: "Halfway to orbital speed", Rule: "Half speed", Story: "The climb is nearly over. From here the engine pushes almost level, and nearly all of its work goes into speed: 14,000 km/h so far, and as much again to find in half the time."},
	{Key: "back", Name: "Back on the plan", Surprise: true, Story: "Less than half a kilometer off. The second stage has made up for the engine the booster lost, and paid for it with a few seconds of burning."},
	{Key: "orbit", Name: "In orbit", Rule: "Orbit", Story: "The engine stops at 28,050 km/h. The rocket falls around the earth now, as fast as the ground curves away beneath it, and needs no more push to stay up."},
	{Key: "release", Name: "Satellite released", Rule: "Released", Story: "A spring sends the satellite off at walking pace. It will circle the earth every 88 minutes. The next count begins in a moment."},
}

// events returns the script with its seconds filled in, in order of time.
var events = sync.OnceValue(func() []event {
	plan, actual := flights()
	when := func(f *flight) map[string]int {
		w := map[string]int{"power": countFrom, "ignition": -2, "liftoff": 0}
		for k, t := range f.when {
			w[k] = t
		}
		for t := 0; t <= flightEnd; t++ {
			if f.at(t).Speed > plan.at(flightEnd).Speed/2 {
				w["half"] = t
				break
			}
		}
		return w
	}
	planned, happened := when(plan), when(actual)
	lowest := 0.0
	for t := 0; t <= flightEnd; t++ {
		switch gap := offPlan(t); {
		case gap < lowest:
			lowest = gap
			happened["lowest"] = t
			delete(happened, "back")
		case gap > -0.5 && lowest < -0.5 && happened["back"] == 0:
			happened["back"] = t
		}
	}
	out := slices.Clone(script)
	for i, e := range out {
		out[i].At, out[i].Plan = happened[e.Key], planned[e.Key]
	}
	slices.SortStableFunc(out, func(a, b event) int { return a.At - b.At })
	return out
})

// offPlan is how far over the plan the rocket is at second t, in km.
func offPlan(t int) float64 {
	plan, actual := flights()
	return actual.at(t).Altitude - plan.at(t).Altitude
}

func eventByKey(key string) (event, bool) {
	for _, e := range events() {
		if e.Key == key {
			return e, true
		}
	}
	return event{}, false
}

// latest returns the last event at or before second t, and the next one
// that the plan knows of (ok is false when there is none).
func latest(t int) (last, next event, ok bool) {
	for _, e := range events() {
		if e.At <= t {
			last = e
		} else if !e.Surprise {
			return last, e, true
		}
	}
	return last, event{}, false
}

// count writes seconds of flight as mission control says them: "T+02:52",
// "T−00:30" (with a minus sign, not a hyphen).
func count(t int) string {
	sign := "+"
	if t < 0 {
		sign, t = "−", -t
	}
	return fmt.Sprintf("T%s%02d:%02d", sign, t/60, t%60)
}

// parseCount reads seconds of flight as a reader or an address may write
// them: "172", "2:52", "T+02:52", "-0:30".
func parseCount(s string) (int, bool) {
	s = strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(s)), "T")
	s = strings.TrimPrefix(strings.Replace(s, "−", "-", 1), "+")
	s, negative := strings.CutPrefix(s, "-")
	minutes, seconds, clock := strings.Cut(s, ":")
	if !clock {
		minutes, seconds = "0", s
	}
	m, err1 := strconv.ParseUint(minutes, 10, 8)
	sec, err2 := strconv.ParseUint(seconds, 10, 16)
	if err1 != nil || err2 != nil || clock && sec > 59 {
		return 0, false
	}
	t := int(m)*60 + int(sec)
	if negative {
		t = -t
	}
	return t, true
}
