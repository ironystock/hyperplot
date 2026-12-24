package main

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/ironystock/hyperplot/plot"
)

// The charts of launch night. Five of them share one time axis, so their
// lines stand under each other and a zoom moves them all.

// moment is what the page shows: second T of a flight that lifts off at
// Liftoff, and the seconds From to To of it on the charts.
type moment struct {
	Liftoff  time.Time
	T        int
	From, To int
}

// clockTime is second t as a time on the wall. The charts' x axis is real
// time, whose ticks fall on whole minutes and half minutes, and its labels
// are written as a count.
func (m moment) clockTime(t int) time.Time { return m.Liftoff.Add(time.Duration(t) * time.Second) }

func (m moment) countOf(at time.Time) string { return count(int(at.Sub(m.Liftoff) / time.Second)) }

// timeMargins leaves the charts that share a time axis room for the widest
// tick label any of them has, "30,000", and for the half of a "T+07:00" at
// the end of the axis that hangs over it. So their plots stand under each
// other, and stay where they are while the flight goes on. (plot.Align would
// find the room that the labels of one message need.)
var timeMargins = plot.Margins{Left: 47, Right: 24}

// axis is the time axis the charts share.
func (m moment) axis(hide bool) plot.Axis {
	return plot.Axis{
		TimeDomain:      [2]time.Time{m.clockTime(m.From), m.clockTime(m.To)},
		TimeFormat:      m.countOf,
		TimeValueFormat: m.countOf,
		Hide:            hide,
	}
}

// expected is when e happened or, before that, when to expect it.
func (m moment) expected(e event) int {
	if e.At <= m.T {
		return e.At
	}
	return max(e.Plan, m.T)
}

// samples are the seconds the lines are drawn through: about 120 at even
// steps across the window, one step beyond each end so that a line reaches
// the edge, and every event, where the lines have their corners.
func (m moment) samples() []int {
	step := 1
	for _, s := range []int{2, 3, 5, 6, 10} {
		if (m.To-m.From)/step > 120 {
			step = s
		}
	}
	keep := map[int]bool{m.T: true}
	for _, e := range events() {
		keep[e.At] = !e.Surprise || e.At <= m.T
		keep[e.Plan] = true
	}
	var ts []int
	for t := max(countFrom, m.From-step); t <= min(flightEnd, m.To+step); t++ {
		if (t-countFrom)%step == 0 || keep[t] {
			ts = append(ts, t)
		}
	}
	return ts
}

// series returns the x and y values of one quantity: over the whole window
// for the plan, and up to now for the flight.
func (m moment) series(f *flight, until int, value func(reading) float64) (plot.Times, []float64) {
	var x plot.Times
	var y []float64
	for _, t := range m.samples() {
		if t > until {
			break
		}
		x = append(x, m.clockTime(t))
		y = append(y, math.Round(value(f.at(t))*1000)/1000)
	}
	return x, y
}

// phases shades the stretches in which each stage burns.
func (m moment) phases() []plot.Mark {
	span := func(from, to, class string) plot.Mark {
		a, _ := eventByKey(from)
		b, _ := eventByKey(to)
		return plot.SpanX{
			From:  plot.Times{m.clockTime(m.expected(a))},
			To:    plot.Times{m.clockTime(m.expected(b))},
			Class: class,
		}
	}
	return []plot.Mark{span("liftoff", "cutoff", "first"), span("second-stage", "orbit", "second")}
}

// rules draws a line at every event that is worth one: solid once it has
// happened, and dashed where the plan expects it.
func (m moment) rules(labels bool) []plot.Mark {
	past, ahead := plot.RuleX{X: plot.Times{}, Class: "past"}, plot.RuleX{X: plot.Times{}, Class: "ahead"}
	for _, e := range events() {
		if e.Rule == "" || e.Surprise && e.At > m.T {
			continue
		}
		r := &ahead
		if e.At <= m.T {
			r = &past
		}
		label := e.Rule
		if !labels {
			label = ""
		}
		r.X = append(r.X.(plot.Times), m.clockTime(m.expected(e)))
		r.Labels = append(r.Labels, label)
	}
	return []plot.Mark{ahead, past}
}

func altitudeChart(m moment, width, height float64) *plot.Chart {
	plan, actual := flights()
	altitude := func(r reading) float64 { return r.Altitude }
	planX, planY := m.series(plan, flightEnd, altitude)
	x, y := m.series(actual, m.T, altitude)

	// One dot for each event so far. Its key names the event: clicking the
	// dot sends it as hp-key (the page loads hx-plot-marks.js for that).
	dots := plot.Dot{Name: "Event", X: plot.Times{}, Slot: 3, Radius: 5, OmitMissing: true, Class: "events"}
	var names []string
	for _, e := range events() {
		if e.At > m.T || e.At < m.From || e.At > m.To {
			continue
		}
		dots.X = append(dots.X.(plot.Times), m.clockTime(e.At))
		dots.Y = append(dots.Y, actual.at(e.At).Altitude)
		dots.Keys = append(dots.Keys, e.Key)
		names = append(names, e.Name)
	}
	dots.ValueFormat = func(i int, _ float64) string { return names[i] }

	top := 0.0
	for t := m.From; t <= m.To; t++ {
		top = max(top, plan.at(t).Altitude, actual.at(t).Altitude)
	}
	marks := append(m.phases(), m.rules(true)...)
	marks = append(marks,
		plot.Line{Name: "Planned altitude", X: planX, Y: planY, Slot: 2, Class: "plan"},
		plot.Area{Name: "Altitude", X: x, Y: y, Slot: 1, EndRadius: 6, Class: "flown"},
	)
	if len(dots.Y) > 0 {
		marks = append(marks, dots)
	}
	return &plot.Chart{
		ID: "altitude", Title: "Altitude over the flight, with the plan",
		Width: width, Height: height, Animate: true, MinMargins: timeMargins,
		Legend: plot.LegendHide, DirectLabels: plot.DirectLabelsHide,
		X:     m.axis(false),
		Y:     plot.Axis{Unit: " km", Domain: [2]float64{0, roundUp(top)}, Ticks: 4, Format: fine},
		Marks: marks,
	}
}

// strip is one of the low charts under the altitude, on the same time axis.
func strip(m moment, id, title string, width, height float64, last bool, y plot.Axis, marks ...plot.Mark) *plot.Chart {
	y.Ticks = 2
	return &plot.Chart{
		ID: id, Title: title, Width: width, Height: height, Animate: true, MinMargins: timeMargins,
		Legend: plot.LegendHide, DirectLabels: plot.DirectLabelsHide,
		X: m.axis(!last), Y: y,
		Marks: append(append(m.phases(), m.rules(false)...), marks...),
	}
}

// stripCharts returns the charts under the altitude, top to bottom.
func stripCharts(m moment, width float64) []*plot.Chart {
	plan, actual := flights()
	speed := func(r reading) float64 { return r.Speed }
	planX, planY := m.series(plan, flightEnd, speed)
	x, y := m.series(actual, m.T, speed)

	var gapY []float64
	for i, t := range m.samples() {
		if i < len(x) {
			gapY = append(gapY, math.Round(offPlan(t)*100)/100+0) // + 0 turns -0 into 0
		}
	}
	loadX, loadY := m.series(actual, m.T, func(r reading) float64 { return r.Load })
	airX, airY := m.series(actual, m.T, func(r reading) float64 { return r.Pressure })

	topSpeed, topLoad, topAir, low := 0.0, 0.0, 0.0, -1.0
	for t := m.From; t <= m.To; t++ {
		r := actual.at(t)
		topSpeed = max(topSpeed, r.Speed, plan.at(t).Speed)
		topLoad, topAir = max(topLoad, r.Load), max(topAir, r.Pressure)
		if t <= m.T { // the page must not give away what is still to come
			low = min(low, offPlan(t))
		}
	}
	deep := roundUp(-low)
	return []*plot.Chart{
		strip(m, "speed", "Speed, with the plan", width, 160, false,
			plot.Axis{Unit: " km/h", Domain: [2]float64{0, max(10, roundUp(topSpeed))}, Format: short},
			plot.Line{Name: "Planned speed", X: planX, Y: planY, Slot: 2, Class: "plan"},
			plot.Line{Name: "Speed", X: x, Y: y, Slot: 1, EndRadius: 5}),
		strip(m, "gap", "Altitude compared with the plan", width, 140, false,
			plot.Axis{Unit: " km", Domain: [2]float64{-deep, deep / 5}, Format: short},
			plot.RuleY{Y: 0},
			plot.Area{Name: "Off the plan", X: x, Y: gapY, Slot: 4, EndRadius: 5}),
		strip(m, "load", "Load on the satellite", width, 140, false,
			plot.Axis{Unit: " g", Domain: [2]float64{0, max(2, roundUp(topLoad))}, Format: short},
			plot.Line{Name: "Load", X: loadX, Y: loadY, Slot: 8, EndRadius: 5}),
		strip(m, "air", "Air pressure on the nose", width, 164, true,
			plot.Axis{Unit: " kPa", Domain: [2]float64{0, max(2, roundUp(topAir))}, Format: short},
			plot.Area{Name: "Air pressure", X: airX, Y: airY, Slot: 5, EndRadius: 5}),
	}
}

func speedGauge(m moment, width float64) *plot.Chart {
	plan, actual := flights()
	return &plot.Chart{
		ID: "gauge", Title: "Speed now, and the speed an orbit needs", Width: width, Height: min(190, width*0.56), Animate: true,
		TypeSizes: plot.TypeSizes{Tick: 11},
		Y:         plot.Axis{Unit: " km/h", Format: thousands},
		Marks: []plot.Mark{plot.Gauge{
			Name: "Speed", Value: toTen(actual.at(m.T).Speed), Max: 30000,
			Target: toTen(plan.at(flightEnd).Speed), Slot: 1,
		}},
	}
}

func propellantChart(m moment, width float64) *plot.Chart {
	plan, actual := flights()
	now, then := actual.at(m.T), plan.at(m.T)
	return &plot.Chart{
		ID: "propellant", Title: "Propellant left, with the plan", Width: width, Height: 124, Animate: true,
		Horizontal: true, Legend: plot.LegendHide,
		Y: plot.Axis{Unit: "%", Domain: [2]float64{0, 100}, Ticks: 2},
		Marks: []plot.Mark{plot.Bullet{
			Name: "Left", X: plot.Categories{"Booster", "Second stage"}, Slot: 2,
			Y:      []float64{math.Round(now.Booster), math.Round(now.Upper)},
			Target: []float64{math.Round(then.Booster), math.Round(then.Upper)},
			Ranges: []plot.Range{{To: 100, Label: "Tank"}},
		}},
	}
}

// roundUp returns a round number a little over v, for the top of an axis.
func roundUp(v float64) float64 {
	unit := math.Pow(10, math.Floor(math.Log10(max(v, 0.1))))
	for _, k := range []float64{1, 1.5, 2, 2.5, 3, 4, 5, 6, 8} {
		if k*unit >= v*1.04 {
			return k * unit
		}
	}
	return 10 * unit
}

func toTen(v float64) float64 { return math.Round(v/10) * 10 }

// thousands writes a whole number with commas, such as "9,180".
func thousands(v float64) string {
	s := strconv.FormatFloat(math.Abs(math.Round(v)), 'f', 0, 64)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if v <= -0.5 {
		s = "−" + s
	}
	return s
}

// fine writes a value as short does, but one below 1 with two decimals: in
// the first seconds of the flight the altitude's ticks are 20 or 50 meters
// apart.
func fine(v float64) string {
	if math.Abs(v) >= 1 {
		return short(v)
	}
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
}

// short writes a value with at most one decimal, such as "68.9" or "9,180".
func short(v float64) string {
	if math.Abs(v) >= 1000 {
		return thousands(v)
	}
	return strings.Replace(strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64), "-", "−", 1)
}
