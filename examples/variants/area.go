// The area page: every way hyperplot draws a filled area, and every mode
// the extension gives one. Each card names one func of this file, which
// the page shows beside the chart it returns (source.go). A func's name
// in kebab case is its chart's ID and its card's id.
package main

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// areaPage registers the area cards. A card lists the modes it
// demonstrates; the framework (variants.go) wires each one and checks the
// claim against the chart it draws.
var areaPage = Page{
	Slug:  "area",
	Title: "Area",
	Lede: "Filled areas: one series, overlapping, stacked and banded; streamed, " +
		"polled, selected, brushed, sized to their box and themed.",
	File: "area.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "One area", Modes: []Mode{Static}, Chart: areaSingle,
				Note: "A light wash under a 2 px line. A chart with an area always includes zero on y.",
			},
			{
				Title: "Overlapping", Modes: []Mode{Static}, Chart: areaOverlap,
				Note: "Without Stack, each area fills down to zero and the washes overlap.",
			},
			{
				Title: "Stacked", Modes: []Mode{Static}, Chart: areaStacked,
				Note: "Chart.Stack piles the areas in mark order, matching points by x. Tooltips and the table give each series' own value, not the running total.",
			},
			{
				Title: "A band across zero", Modes: []Mode{Static}, Chart: areaBand,
				Note: "Area.Base is the lower edge, so the band runs from each day's low to its high, across zero. A band reads as its top; the Line along its base gives the low a row of its own.",
			},
			{
				Title: "Steps", Modes: []Mode{Static}, Chart: areaSteps,
				Note: "CurveStep holds each count until the next one, as an autoscaler does.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Stacked, sliding over SSE", Modes: []Mode{Slide}, Chart: areaStream,
				Note: "One event stream sends a frame a second; the stacked areas slide left instead of being redrawn.",
			},
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: areaPoll,
				Note: "Polls every 2 s. The data moves every 10 s, so most polls are a bodiless 304.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: areaSelect, Detail: areaSelectDetail,
				Note: "Click inside a layer: the hour and that layer's source go to the server. Enter on a focused chart sends the hour alone.",
			},
			{
				Title: "Brush to zoom", Modes: []Mode{Static, Brush}, Chart: areaBrush,
				Note: "Drag across the chart, or mark a range with Shift and the arrow keys and press Enter.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: areaAutosize,
				Note: "Resize the window: the chart is drawn again at its box's width.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: areaAutosizeBoth,
				Note:  "The box's height comes from CSS, so the chart takes both its width and height.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: areaThemes,
				Note: "Each layer is its series' color, the wash a light tint of it: the stylesheet and data-theme pick both.",
			},
		}},
	},
}

// areaDays returns n daily instants from start.
func areaDays(n int) plot.Times {
	ts := make(plot.Times, n)
	for i := range ts {
		ts[i] = start.AddDate(0, 0, i)
	}
	return ts
}

// ---- Static -----------------------------------------------------------------

// areaSingle draws one area: a light wash under a 2 px line. Charts with
// areas or bars always include zero on y, so the wash starts at zero.
func areaSingle(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "area-single",
		Title: "Egress bandwidth, last two days",
		Y:     plot.Axis{Label: "Mbit/s", Unit: " Mbit/s"},
		Marks: []plot.Mark{
			plot.Area{Name: "egress", X: hours(48), Y: wave("egress", 48, 420, 160)},
		},
	}
}

// areaOverlap draws two areas over the same hours without Stack: each
// fills down to zero, and the washes overlap.
func areaOverlap(Frame) *plot.Chart {
	xs := hours(24)
	return &plot.Chart{
		ID:    "area-overlap",
		Title: "Sessions per hour, today against yesterday",
		Y:     plot.Axis{Unit: " sessions"},
		Marks: []plot.Mark{
			plot.Area{Name: "yesterday", X: xs, Y: wave("yesterday", 24, 1800, 900)},
			plot.Area{Name: "today", X: xs, Y: wave("today", 24, 2100, 900)},
		},
	}
}

// areaStacked stacks three areas (Chart.Stack): each sits on the ones
// before it in mark order, point by point at equal x. Tooltips and the
// table still give each series' own value.
func areaStacked(Frame) *plot.Chart {
	xs := areaDays(30)
	return &plot.Chart{
		ID:    "area-stacked",
		Title: "Storage by tier, March",
		Stack: true,
		Y:     plot.Axis{Label: "TB", Unit: " TB"},
		Marks: []plot.Mark{
			plot.Area{Name: "hot", X: xs, Y: wave("hot", 30, 40, 16)},
			plot.Area{Name: "warm", X: xs, Y: wave("warm", 30, 90, 24)},
			plot.Area{Name: "cold", X: xs, Y: wave("cold", 30, 160, 30)},
		},
	}
}

// areaBand fills between two edges: Base is the lower one, point by
// point, so the band runs from each day's low to its high and crosses
// zero. A band reads as its top (Y) in tooltips and the table, so a Line
// along the base gives the low a row of its own.
func areaBand(Frame) *plot.Chart {
	const n = 28
	low := wave("low", n, -2, 6)
	high := make([]float64, n)
	for i, v := range low {
		high[i] = round1(v + 5 + 4*noise("spread", int64(i)))
	}
	xs := areaDays(n)
	return &plot.Chart{
		ID:    "area-band",
		Title: "Daily low and high, March",
		Y:     plot.Axis{Label: "°C", Unit: " °C"},
		Marks: []plot.Mark{
			plot.Area{Name: "high", X: xs, Y: high, Base: low},
			plot.Line{Name: "low", X: xs, Y: low},
		},
	}
}

// areaSteps draws an area with CurveStep: each value holds until the
// next point, which is how a count of running instances changes.
func areaSteps(Frame) *plot.Chart {
	running := []float64{
		4, 4, 4, 4, 4, 4, 6, 8, 12, 12, 14, 14,
		16, 14, 14, 12, 12, 10, 8, 8, 6, 6, 4, 4,
	}
	step := plot.Area{
		Name: "instances", X: hours(24), Y: running, Curve: plot.CurveStep,
	}
	return &plot.Chart{
		ID:    "area-steps",
		Title: "Instances running",
		Y:     plot.Axis{Unit: " instances"},
		Marks: []plot.Mark{step},
	}
}

// ---- Live -------------------------------------------------------------------

// areaStream is the last minute of memory by process, stacked, one point
// a second. Each frame is a minute ending at its second, so hx-plot.js
// slides every layer (spec/spec.md §6.8.3). The series share xs, so the
// stack matches each point at its x.
func areaStream(f Frame) *plot.Chart {
	end := f.Now.Truncate(time.Second)
	xs := window(end, time.Minute, time.Second) // and one second before, clipped
	mb := func(name string, base, amp float64) []float64 {
		return liveWave(name, xs, time.Second, base, amp)
	}
	return &plot.Chart{
		ID:       "area-stream", // stable, so each frame morphs the chart in place
		Title:    "Memory by process, last minute",
		Stack:    true,
		Animate:  true,    // slide when the window moves
		Width:    f.Width, // the stream box's width (hp-w); 0 is the default
		Height:   300,
		Location: f.Loc,
		X:        plot.Axis{TimeDomain: [2]time.Time{end.Add(-time.Minute), end}},
		Y:        plot.Axis{Unit: " MB"},
		Marks: []plot.Mark{
			plot.Area{Name: "api", X: xs, Y: mb("api", 900, 300)},
			plot.Area{Name: "worker", X: xs, Y: mb("worker", 600, 200)},
			plot.Area{Name: "cache", X: xs, Y: mb("cache", 300, 120)},
		},
	}
}

// areaPoll is the job backlog over five minutes in 10-second buckets. A
// poll within one bucket draws the same bytes, so it gets the same tag
// (hx.Tag) and hx.CheckPTag answers it with a bodiless 304.
func areaPoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	end := f.Now.Truncate(step)
	xs := window(end, 5*time.Minute, step)
	backlog := liveWave("backlog", xs, step, 240, 160)
	return &plot.Chart{
		ID:       "area-poll",
		Title:    "Job backlog, last 5 minutes",
		Animate:  true, // a new bucket slides the area
		Height:   280,
		Location: f.Loc,
		X:        plot.Axis{TimeDomain: [2]time.Time{end.Add(-5 * time.Minute), end}},
		Y:        plot.Axis{Unit: " jobs"},
		Marks: []plot.Mark{
			plot.Area{Name: "backlog", X: xs, Y: backlog},
		},
	}
}

// ---- Interactive ------------------------------------------------------------

// areaSources are the layers of areaSelect, in slot order.
var areaSources = []string{"search", "social", "email"}

// areaSelect is a day of visits per hour by source, stacked. A select
// sends the hour's row key as hp-x; a click inside a layer also sends its
// name as hp-series, since each stacked layer is a shape of its own.
func areaSelect(Frame) *plot.Chart {
	xs := hours(24)
	var marks []plot.Mark
	for i, source := range areaSources {
		ys := wave(source, 24, 1600-400*float64(i), 600)
		marks = append(marks, plot.Area{Name: source, X: xs, Y: ys})
	}
	return &plot.Chart{
		ID:    "area-select",
		Title: "Visits per hour by source",
		Stack: true,
		Y:     plot.Axis{Unit: " visits"},
		Marks: marks,
	}
}

// areaSelectDetail draws the selected hour's visits by landing page, for
// the clicked source or all of them. hp-x and hp-series come from the
// browser, so both are matched against the chart's own keys; anything
// else is no selection (spec/spec.md §5.2).
func areaSelectDetail(_ Frame, sel hx.Selection) *plot.Chart {
	t, err := sel.Time()
	hour := slices.IndexFunc(hours(24), t.Equal)
	if err != nil || hour < 0 {
		return nil
	}
	shown := areaSources
	if slices.Contains(areaSources, sel.Series) {
		shown = []string{sel.Series} // Enter sends no series
	}
	landing := plot.Categories{"/", "/pricing", "/docs", "/blog"}
	var marks []plot.Mark
	for slot, source := range areaSources {
		if !slices.Contains(shown, source) {
			continue
		}
		ys := make([]float64, len(landing))
		for i, p := range landing {
			ys[i] = math.Round(40 + 400*noise(source+p, int64(hour)))
		}
		// Slot keeps each source's color from the area chart.
		bar := plot.Bar{Name: source, Slot: slot + 1, X: landing, Y: ys}
		marks = append(marks, bar)
	}
	return &plot.Chart{
		ID:     "area-select-detail",
		Title:  "Visits by landing page, " + t.UTC().Format("Jan 2, 3 PM"),
		Height: 240,
		Y:      plot.Axis{Unit: " visits"},
		Marks:  marks,
	}
}

// areaBrush is two weeks of hourly disk reads. A brush fixes the x domain
// to the brushed range (zoomTimes clips it to the data and keeps at least
// half a day, so an area of a few points still reads as one); the points
// drawn are the range and one more on each side, so it reaches both edges.
func areaBrush(f Frame) *plot.Chart {
	xs := hours(14 * 24)
	reads := wave("reads", len(xs), 320, 220)
	t0, t1 := zoomTimes(f.Zoom, xs[0], xs[len(xs)-1], 12*time.Hour)
	i, j := between(xs, t0, t1)
	return &plot.Chart{
		ID:     "area-brush",
		Title:  "Disk reads, two weeks",
		Height: 300,
		X:      plot.Axis{TimeDomain: [2]time.Time{t0, t1}},
		Y:      plot.Axis{Unit: " MB/s"},
		Marks: []plot.Mark{
			plot.Area{Name: "reads", X: xs[i:j], Y: reads[i:j]},
		},
	}
}

// ---- Sized ------------------------------------------------------------------

// areaAutosize is drawn at its box's width (hp-w), at a fixed height. Its
// visible title says what the request asked for.
func areaAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:        "area-autosize", // stable, so a resize morphs it in place
		Title:     "Egress per hour, drawn " + px(w) + " px wide",
		ShowTitle: true,
		Width:     w,
		Height:    260,
		Y:         plot.Axis{Unit: " GB"},
		Marks: []plot.Mark{
			plot.Area{Name: "egress", X: hours(24), Y: wave("egress", 24, 80, 50)},
		},
	}
}

// areaAutosizeBoth is drawn, stacked, at its box's width and height
// (hp-w, hp-h). Only a box whose height CSS sets may report it (app.css
// .box-both).
func areaAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	xs := hours(24)
	return &plot.Chart{
		ID:        "area-autosize-both",
		Title:     "Egress per hour, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Stack:     true,
		Width:     w,
		Height:    h,
		Y:         plot.Axis{Unit: " GB"},
		Marks: []plot.Mark{
			plot.Area{Name: "video", X: xs, Y: wave("video", 24, 60, 30)},
			plot.Area{Name: "images", X: xs, Y: wave("images", 24, 25, 12)},
		},
	}
}

// ---- Themes -----------------------------------------------------------------

// areaThemes stacks four series, slots 1 to 4. Nothing here picks a
// color: the page's stylesheet (plot.Stylesheet or plot.TraceTheme's CSS)
// maps each slot to a color, which the line and its wash take, and
// data-theme on <html> picks light or dark.
func areaThemes(Frame) *plot.Chart {
	xs := hours(24)
	var marks []plot.Mark
	for i, name := range []string{"api", "web", "worker", "cron"} {
		ys := wave(name, 24, 30-6*float64(i), 10)
		marks = append(marks, plot.Area{Name: name, X: xs, Y: ys})
	}
	return &plot.Chart{
		ID:    "area-themes",
		Title: "CPU by service, stacked",
		Stack: true,
		Y:     plot.Axis{Unit: "%"},
		Marks: marks,
	}
}
