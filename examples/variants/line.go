// The line page: every way hyperplot draws a line chart, and every mode
// the extension gives one. Each card names one func of this file, which
// the page shows beside the chart it returns (source.go). A func's name
// in kebab case is its chart's ID and its card's id.
package main

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// linePage registers the line cards. A card lists the modes it
// demonstrates; the framework (variants.go) wires each one and checks the
// claim against the chart it draws.
var linePage = Page{
	Slug:  "line",
	Title: "Line",
	Lede: "Lines over time, categories and numbers; streamed, polled, " +
		"selected, brushed, sized to their box and themed.",
	File: "line.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Direct labels", Modes: []Mode{Static}, Chart: lineDirectLabels,
				Note: "Two to four lines get their names at their last points. Hover, or focus the chart and use the arrow keys.",
			},
			{
				Title: "Legend only", Modes: []Mode{Static}, Chart: lineLegendOnly,
				Note: "Five series: past four, the legend names the lines.",
			},
			{
				Title: "Gaps", Modes: []Mode{Static}, Chart: lineGaps,
				Note: "Missing readings break the line; the reading between two gaps stands alone.",
			},
			{
				Title: "Curves", Modes: []Mode{Static}, Chart: lineCurves,
				Note: "Linear, monotone and step interpolation of the same readings.",
			},
			{
				Title: "Log scale", Modes: []Mode{Static}, Chart: lineLog,
				Note: "The percentiles span three decades: on a log y axis each keeps its shape. The p50 reading of 0 has no place there, so it is missing and counted in the description.",
			},
			{
				Title: "Categorical x", Modes: []Mode{Static}, Chart: lineCategorical,
				Note: "Months as categories: a band axis, which can be selected but not brushed or slid.",
			},
			{
				Title: "Numeric x", Modes: []Mode{Static}, Chart: lineLinearX,
				Note: "A linear x axis, labeled under its right end.",
			},
			{
				Title: "Fixed domains", Modes: []Mode{Static}, Chart: lineFixedDomain,
				Note: "Y is fixed at 0–100% and x at the whole day, while the data stops at 2 PM.",
			},
			{
				Title: "Your own formats", Modes: []Mode{Static}, Chart: lineCustomFormats,
				Note: "A 24-hour clock on the axis and in the tooltip, and values in thousands.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Sliding window over SSE", Modes: []Mode{Slide}, Chart: lineStream,
				Note: "One event stream sends a frame a second; the lines slide left instead of being redrawn.",
			},
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: linePoll,
				Note: "Polls every 2 s. The data moves every 10 s, so most polls are a bodiless 304.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: lineSelect, Detail: lineSelectPanel,
				Note: "Click a point, or focus the chart, move with the arrow keys and press Enter.",
			},
			{
				Title: "Brush to zoom", Modes: []Mode{Static, Brush}, Chart: lineBrush,
				Note: "Drag across the chart, or mark a range with Shift and the arrow keys and press Enter.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: lineAutosize,
				Note: "Resize the window: the chart is drawn again at its box's width.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: lineAutosizeBoth,
				Note:  "The box's height comes from CSS, so the chart takes both its width and height.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: lineThemes,
				Note: "The chart carries classes, never colors: the stylesheet and data-theme pick them.",
			},
		}},
	},
}

// ---- Static -----------------------------------------------------------------

// lineDirectLabels draws three lines over a time axis. With two to four
// lines whose ends are far enough apart, hyperplot writes each name at
// its last point, so nobody has to match colors against the legend.
func lineDirectLabels(Frame) *plot.Chart {
	xs := hours(24)
	return &plot.Chart{
		ID:    "line-direct-labels",
		Title: "API latency by percentile",
		Y:     plot.Axis{Label: "ms", Unit: " ms", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "p50", X: xs, Y: wave("p50", 24, 90, 15)},
			plot.Line{Name: "p95", X: xs, Y: wave("p95", 24, 180, 30)},
			plot.Line{Name: "p99", X: xs, Y: wave("p99", 24, 290, 45)},
		},
	}
}

// lineLegendOnly draws five lines. Past four series there are no direct
// labels; the legend, the tooltip and the table name the series.
func lineLegendOnly(Frame) *plot.Chart {
	xs := hours(24)
	regions := []string{"us-east", "us-west", "eu-west", "eu-north", "ap-south"}
	var marks []plot.Mark
	for i, region := range regions {
		ys := wave(region, 24, 1200+150*float64(i), 300)
		marks = append(marks, plot.Line{Name: region, X: xs, Y: ys})
	}
	return &plot.Chart{
		ID:    "line-legend-only",
		Title: "Requests per minute by region",
		Y:     plot.Axis{Unit: " req/min"},
		Marks: marks,
	}
}

// lineGaps draws a line with missing readings. A NaN breaks the line
// rather than bridging the hole. Points puts a dot on every reading.
func lineGaps(Frame) *plot.Chart {
	ys := wave("sensor", 24, 21, 3)
	for _, i := range []int{6, 7, 8, 10, 11, 17} {
		ys[i] = math.NaN() // the sensor was offline
	}
	return &plot.Chart{
		ID:    "line-gaps",
		Title: "Room temperature, with outages",
		Y:     plot.Axis{Label: "°C", Unit: " °C"},
		Marks: []plot.Mark{
			plot.Line{Name: "temperature", X: hours(24), Y: ys, Points: true},
		},
	}
}

// lineCurves draws the same readings with each Curve. Monotone is smooth
// but never overshoots a point; step holds each value until the next.
func lineCurves(Frame) *plot.Chart {
	xs := hours(12)
	depth := []float64{2, 3, 3, 7, 6, 6, 9, 8, 4, 4, 6, 7}
	// up returns depth moved up by some amount, so the lines don't overlap.
	up := func(by float64) []float64 {
		ys := make([]float64, len(depth))
		for i, v := range depth {
			ys[i] = v + by
		}
		return ys
	}
	return &plot.Chart{
		ID:     "line-curves",
		Title:  "Queue depth, three ways",
		Legend: plot.LegendHide,
		Y:      plot.Axis{Hide: true}, // the offsets make the values meaningless
		Marks: []plot.Mark{
			plot.Line{Name: "linear", X: xs, Y: up(20), Curve: plot.CurveLinear},
			plot.Line{Name: "monotone", X: xs, Y: up(10), Curve: plot.CurveMonotone},
			plot.Line{Name: "step", X: xs, Y: up(0), Curve: plot.CurveStep},
		},
	}
}

// lineLog draws latencies that span three decades on a log y axis
// (Axis.Log): each percentile gets the same room, and a doubling is the
// same height anywhere. A log axis has no zero, so the p50 reading of 0
// is left out, as a missing value is; the description counts it.
func lineLog(Frame) *plot.Chart {
	p50 := []float64{3.1, 3.4, 2.9, 3.6, 0, 3.8, 4.4, 4.1, 3.7, 3.5, 3.9, 3.6}
	p95 := []float64{14, 16, 13, 22, 19, 35, 60, 48, 27, 21, 18, 17}
	p99 := []float64{48, 61, 55, 120, 210, 640, 1700, 980, 310, 150, 90, 74}
	xs := hours(12)
	return &plot.Chart{
		ID:    "line-log",
		Title: "Latency through an incident",
		Y:     plot.Axis{Label: "ms", Unit: " ms", Log: true},
		Marks: []plot.Mark{
			plot.Line{Name: "p50", X: xs, Y: p50},
			plot.Line{Name: "p95", X: xs, Y: p95},
			plot.Line{Name: "p99", X: xs, Y: p99},
			plot.RuleY{Y: 500, Label: "SLO"},
		},
	}
}

// lineCategorical draws lines over Categories: a band scale, each point
// at the middle of its band. A series may cover fewer categories.
func lineCategorical(Frame) *plot.Chart {
	months := plot.Categories{
		"Jan", "Feb", "Mar", "Apr", "May", "Jun",
		"Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
	}
	lastYear := []float64{310, 290, 350, 400, 380, 420, 460, 450, 500, 520, 610, 700}
	thisYear := []float64{520, 540, 600, 580, 640, 700, 690, 760, 820} // to September
	return &plot.Chart{
		ID:    "line-categorical",
		Title: "Sign-ups per month",
		Y:     plot.Axis{Unit: " sign-ups", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "2025", X: months, Y: lastYear, Points: true},
			plot.Line{Name: "2026", X: months[:9], Y: thisYear, Points: true},
		},
	}
}

// lineLinearX draws a line over Floats: a linear x scale, ticked like the
// y axis. The x label sits under the right end of the plot.
func lineLinearX(Frame) *plot.Chart {
	clients := plot.Floats{1, 2, 4, 8, 16, 32, 48, 64, 96, 128}
	rps := []float64{410, 800, 1530, 2810, 4620, 6100, 6480, 6550, 6420, 6180}
	return &plot.Chart{
		ID:    "line-linear-x",
		Title: "Throughput under load",
		X:     plot.Axis{Label: "concurrent clients"},
		Y:     plot.Axis{Label: "req/s", Unit: " req/s", Zero: true},
		Marks: []plot.Mark{
			plot.Line{
				Name: "throughput", X: clients, Y: rps,
				Curve: plot.CurveMonotone, Points: true,
			},
		},
	}
}

// lineFixedDomain fixes both axes instead of fitting the data: a
// percentage keeps its 0–100 scale, and today's chart spans the whole
// day while the data is still arriving.
func lineFixedDomain(Frame) *plot.Chart {
	day := [2]time.Time{start, start.Add(24 * time.Hour)}
	return &plot.Chart{
		ID:    "line-fixed-domain",
		Title: "CPU use today",
		X:     plot.Axis{TimeDomain: day},
		Y:     plot.Axis{Label: "%", Unit: "%", Domain: [2]float64{0, 100}},
		Marks: []plot.Mark{
			plot.Line{Name: "cpu", X: hours(15), Y: wave("cpu", 15, 45, 30)},
		},
	}
}

// lineCustomFormats replaces the default labels, which follow US
// conventions, with a 24-hour clock and a "k" for thousands. TimeFormat is
// for ticks; TimeValueFormat for tooltips, the table and the description.
func lineCustomFormats(Frame) *plot.Chart {
	clock := func(t time.Time) string { return t.Format("15:04") }
	full := func(t time.Time) string { return t.Format("2 Jan 2006 15:04") }
	thousands := func(v float64) string {
		return strconv.FormatFloat(v/1000, 'f', 1, 64) + "k"
	}
	return &plot.Chart{
		ID:    "line-custom-formats",
		Title: "Orders per hour",
		X:     plot.Axis{TimeFormat: clock, TimeValueFormat: full},
		Y:     plot.Axis{Label: "orders", Format: thousands},
		Marks: []plot.Mark{
			plot.Line{Name: "orders", X: hours(24), Y: wave("orders", 24, 5200, 2100)},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// lineStream is the last minute of requests per second, one point a
// second. The stream sends a frame a second, each a minute ending at
// that second, so hx-plot.js slides the lines (spec/spec.md §6.8.3).
func lineStream(f Frame) *plot.Chart {
	end := f.Now.Truncate(time.Second)
	xs := window(end, time.Minute, time.Second) // and one second before, clipped
	reads := liveWave("reads", xs, time.Second, 900, 400)
	writes := liveWave("writes", xs, time.Second, 300, 160)
	return &plot.Chart{
		ID:       "line-stream", // stable, so each frame morphs the chart in place
		Title:    "Requests per second, last minute",
		Animate:  true,    // slide when the window moves
		Width:    f.Width, // the stream box's width (hp-w); 0 is the default
		Height:   300,
		Location: f.Loc,
		X:        plot.Axis{TimeDomain: [2]time.Time{end.Add(-time.Minute), end}},
		Y:        plot.Axis{Unit: " req/s", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "reads", X: xs, Y: reads},
			plot.Line{Name: "writes", X: xs, Y: writes},
		},
	}
}

// linePoll is open connections over five minutes in 10-second buckets.
// A poll within one bucket draws the same bytes, so it gets the same tag
// (hx.Tag) and hx.CheckPTag answers it with a bodiless 304.
func linePoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	end := f.Now.Truncate(step)
	xs := window(end, 5*time.Minute, step)
	open := liveWave("connections", xs, step, 420, 160)
	return &plot.Chart{
		ID:       "line-poll",
		Title:    "Open connections, last 5 minutes",
		Animate:  true, // a new bucket slides the line
		Height:   280,
		Location: f.Loc,
		X:        plot.Axis{TimeDomain: [2]time.Time{end.Add(-5 * time.Minute), end}},
		Y:        plot.Axis{Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "connections", X: xs, Y: open},
		},
	}
}

// ---- Interactive ------------------------------------------------------------

// lineRegions are the series of lineSelect, in slot order.
var lineRegions = []string{"us-east", "eu-west", "ap-south"}

// lineSelect is a day of requests per hour by region. A select sends the
// hour's row key as hp-x and the clicked line's name as hp-series.
func lineSelect(Frame) *plot.Chart {
	xs := hours(24)
	var marks []plot.Mark
	for _, region := range lineRegions {
		ys := wave(region, 24, 3000, 1400)
		marks = append(marks, plot.Line{Name: region, X: xs, Y: ys, Points: true})
	}
	return &plot.Chart{
		ID:    "line-select",
		Title: "Requests per hour by region",
		Y:     plot.Axis{Unit: " req/h"},
		Marks: marks,
	}
}

// lineSelectPanel draws the selected hour by endpoint, for the clicked
// region or all of them. hp-x and hp-series come from the browser, so
// both are matched against the chart's own keys; anything else is no
// selection (spec/spec.md §5.2).
func lineSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	t, err := sel.Time()
	hour := slices.IndexFunc(hours(24), t.Equal)
	if err != nil || hour < 0 {
		return nil
	}
	shown := lineRegions
	if slices.Contains(lineRegions, sel.Series) {
		shown = []string{sel.Series} // a hint: Enter sends no series
	}
	endpoints := plot.Categories{"/search", "/cart", "/checkout", "/login"}
	var marks []plot.Mark
	for slot, region := range lineRegions {
		if !slices.Contains(shown, region) {
			continue
		}
		ys := make([]float64, len(endpoints))
		for i, e := range endpoints {
			ys[i] = math.Round(200 + 900*noise(region+e, int64(hour)))
		}
		// Slot keeps each region's color from the line chart.
		bar := plot.Bar{Name: region, Slot: slot + 1, X: endpoints, Y: ys}
		marks = append(marks, bar)
	}
	return &plot.Chart{
		ID:     "line-select-panel",
		Title:  "Requests by endpoint, " + t.UTC().Format("Jan 2, 3 PM"),
		Height: 240,
		Y:      plot.Axis{Unit: " req"},
		Marks:  marks,
	}
}

// lineBrush is two weeks of hourly latency. A brush fixes the x domain to
// the brushed range (zoomTimes clips it to the data and keeps at least
// six hours); the points drawn are the range and one more on each side.
func lineBrush(f Frame) *plot.Chart {
	xs := hours(14 * 24)
	p50, p95 := wave("p50", len(xs), 80, 30), wave("p95", len(xs), 190, 90)
	t0, t1 := zoomTimes(f.Zoom, xs[0], xs[len(xs)-1], 6*time.Hour)
	i, j := between(xs, t0, t1)
	return &plot.Chart{
		ID:     "line-brush",
		Title:  "Request latency, two weeks",
		Height: 300,
		X:      plot.Axis{TimeDomain: [2]time.Time{t0, t1}},
		Y:      plot.Axis{Unit: " ms", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "p50", X: xs[i:j], Y: p50[i:j]},
			plot.Line{Name: "p95", X: xs[i:j], Y: p95[i:j]},
		},
	}
}

// ---- Sized ------------------------------------------------------------------

// lineAutosize is drawn at its box's width (hp-w), at a fixed height. Its
// visible title says what the request asked for.
func lineAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:        "line-autosize", // stable, so a resize morphs it in place
		Title:     "Requests per hour, drawn " + px(w) + " px wide",
		ShowTitle: true,
		Width:     w,
		Height:    260,
		Y:         plot.Axis{Unit: " req/h"},
		Marks: []plot.Mark{
			plot.Line{Name: "requests", X: hours(24), Y: wave("req", 24, 3000, 1600)},
		},
	}
}

// lineAutosizeBoth is drawn at its box's width and height (hp-w, hp-h).
// Only a box whose height CSS sets may report it (app.css .box-both).
func lineAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	return &plot.Chart{
		ID:        "line-autosize-both",
		Title:     "Requests per hour, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Y:         plot.Axis{Unit: " req/h"},
		Marks: []plot.Mark{
			plot.Line{Name: "requests", X: hours(24), Y: wave("req", 24, 3000, 1600)},
		},
	}
}

// ---- Themes -----------------------------------------------------------------

// lineThemes draws four series, slots 1 to 4. Nothing here picks a
// color: the page's stylesheet (plot.Stylesheet or plot.TraceTheme's CSS)
// maps the slots, and data-theme on <html> picks light or dark.
func lineThemes(Frame) *plot.Chart {
	xs := hours(24)
	var marks []plot.Mark
	for i, name := range []string{"api", "web", "worker", "cron"} {
		ys := wave(name, 24, 20+18*float64(i), 14)
		marks = append(marks, plot.Line{Name: name, X: xs, Y: ys})
	}
	return &plot.Chart{
		ID:    "line-themes",
		Title: "CPU by service",
		Y:     plot.Axis{Unit: "%", Zero: true},
		Marks: marks,
	}
}
