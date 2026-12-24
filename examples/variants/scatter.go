// The scatter page: dots on a numeric or time x, with and without labels,
// sized as bubbles, and every mode the extension gives a chart of dots. A
// chart of only dots hovers in two dimensions (mode xy, spec/spec.md
// §3.5); add a line and it hovers by x, like a line chart. Each card names one func of this file,
// which the page shows beside the chart it returns (source.go).
package main

import (
	"cmp"
	"slices"
	"strconv"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// scatterPage registers the scatter cards.
var scatterPage = Page{
	Slug:  "scatter",
	Title: "Scatter",
	Lede: "Dots on a numeric or time axis, with and without labels, and sized as " +
		"bubbles; streamed, polled, selected, brushed, sized to their box and themed.",
	File: "scatter.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Two series", Modes: []Mode{Static}, Chart: scatterTwoSeries,
				Note: "A chart of only dots hovers in two dimensions: the pointer finds the nearest point, and the arrow keys step left to right.",
			},
			{
				Title: "Labeled points", Modes: []Mode{Static}, Chart: scatterLabels,
				Note: "Each point has a name: drawn beside it where it fits, at the head of its tooltip, and in the first column of the table.",
			},
			{
				Title: "Dots and a fitted line", Modes: []Mode{Static}, Chart: scatterFit,
				Note: "With a line in the chart, the hover snaps by x and lists every series, as a line chart's does.",
			},
			{
				Title: "Log scales", Modes: []Mode{Static}, Chart: scatterLog,
				Note: "Both axes on a log scale, where a power law is a straight line. Hover, the arrow keys and select work as on any scatter plot; a log x axis is not brushed or slid.",
			},
			{
				Title: "Bubbles", Modes: []Mode{Static}, Chart: scatterBubbles,
				Note: "Size makes the dots bubbles: each one's area is a cluster's node count, on one scale for both series. The automatic domains keep their round ends while every bubble fits inside them, and otherwise widen just past the bubbles that do not, never across zero. The tooltip and the table read the size as its own part.",
			},
			{
				Title: "Two dot sizes", Modes: []Mode{Static}, Chart: scatterRadius,
				Note: "Radius sizes plain dots: most requests recede at r 3 and the slow ones stand out at r 6.5. The ring is CSS: Class names the slow series, and the page's stylesheet widens its dots' ring to 3 px.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Sliding window over SSE", Modes: []Mode{Slide}, Chart: scatterStream,
				Note: "One event stream sends a frame a second; the dots slide left with their time axis instead of jumping.",
			},
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: scatterPoll,
				Note: "Polls every 2 s. The queries change every 10 s and the dots move to their new places; the other polls are a bodiless 304.",
			},
			{
				Title: "Bubbles sliding over SSE", Modes: []Mode{Slide}, Chart: scatterBubbleStream,
				Note: "A bubble per region every 5 s, sliding with its time axis. Bubble.Max is fixed, so a bubble keeps its size as the window moves; the domains are fixed too, so the clip cuts a bubble at the edge.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: scatterSelect, Detail: scatterSelectPanel,
				Note: "Click a service, or focus the chart, move with the arrow keys and press Enter.",
			},
			{
				Title: "Brush to zoom", Modes: []Mode{Static, Brush}, Chart: scatterBrush,
				Note: "Drag across the chart, or mark a range with Shift and the arrow keys and press Enter: the x axis zooms to the range.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: scatterAutosize,
				Note: "Resize the window: the chart is drawn again at its box's width.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: scatterAutosizeBoth,
				Note:  "The box's height comes from CSS, so the chart takes both its width and height.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: scatterThemes,
				Note: "Each series is a slot class; the stylesheet and data-theme pick its color, and the page's surface color rings each dot.",
			},
		}},
	},
}

// scatterCloud returns n points about the line y = base + slope·x: x
// spread over [x0, x1), and up to spread added to y, both rounded to one
// decimal place. A series name and an index make each point, so the cloud
// is the same on every run.
func scatterCloud(series string, n int, x0, x1, base, slope, spread float64,
) (plot.Floats, []float64) {
	xs, ys := make(plot.Floats, n), make([]float64, n)
	for i := range xs {
		xs[i] = round1(x0 + (x1-x0)*noise(series+"/x", int64(i)))
		ys[i] = round1(base + slope*xs[i] + spread*noise(series+"/y", int64(i)))
	}
	return xs, ys
}

// ---- Static -----------------------------------------------------------------

// scatterTwoSeries draws two series of Dot marks over Floats: a linear x
// scale, ticked like the y axis. Only dots, so the chart hovers in mode
// xy: the nearest point in two dimensions (spec/spec.md §3.5).
func scatterTwoSeries(Frame) *plot.Chart {
	getKB, getMS := scatterCloud("GET", 40, 1, 100, 20, 1.2, 40)
	postKB, postMS := scatterCloud("POST", 30, 5, 100, 60, 2.1, 60)
	return &plot.Chart{
		ID:    "scatter-two-series",
		Title: "Latency against payload size",
		X:     plot.Axis{Label: "payload, KB", Unit: " KB", Zero: true},
		Y:     plot.Axis{Label: "ms", Unit: " ms", Zero: true},
		Marks: []plot.Mark{
			plot.Dot{Name: "GET", X: getKB, Y: getMS},
			plot.Dot{Name: "POST", X: postKB, Y: postMS},
		},
	}
}

// scatterLabels names each point with Labels. hyperplot draws a label
// beside its point where it fits without overlapping another, and leaves
// it out where it does not; the tooltip and the table always have it.
func scatterLabels(Frame) *plot.Chart {
	names := []string{"api", "web", "search", "auth", "billing", "media", "mail"}
	rps := plot.Floats{1850, 1320, 940, 610, 180, 2400, 75}
	p95 := []float64{210, 145, 380, 95, 520, 160, 290}
	return &plot.Chart{
		ID:    "scatter-labels",
		Title: "Services by traffic and latency",
		X:     plot.Axis{Label: "requests per second", Unit: " req/s", Zero: true},
		Y:     plot.Axis{Label: "p95", Unit: " ms", Zero: true},
		Marks: []plot.Mark{
			plot.Dot{Name: "services", X: rps, Y: p95, Labels: names},
		},
	}
}

// scatterFit draws dots and the least-squares line through them. A line
// makes the chart hover by x (mode x), one row per x value (spec/spec.md
// §4.3), so the x values are kept distinct: each row is one dot and the
// fit at its x.
func scatterFit(Frame) *plot.Chart {
	kb, ms := make(plot.Floats, 30), make([]float64, 30)
	var sx, sy, sxx, sxy float64
	for i := range kb {
		kb[i] = round1(2 + 3*float64(i) + 2*noise("fit/x", int64(i))) // ascending
		ms[i] = round1(30 + 1.6*kb[i] + 50*noise("fit/y", int64(i)))
		sx, sy = sx+kb[i], sy+ms[i]
		sxx, sxy = sxx+kb[i]*kb[i], sxy+kb[i]*ms[i]
	}
	n := float64(len(kb))
	slope := (n*sxy - sx*sy) / (n*sxx - sx*sx)
	icept := (sy - slope*sx) / n
	fit := make([]float64, len(kb))
	for i, x := range kb {
		fit[i] = round1(icept + slope*x)
	}
	return &plot.Chart{
		ID:    "scatter-fit",
		Title: "Latency against payload size, with a fit",
		X:     plot.Axis{Label: "payload, KB", Unit: " KB", Zero: true},
		Y:     plot.Axis{Label: "ms", Unit: " ms", Zero: true},
		Marks: []plot.Mark{
			plot.Dot{Name: "requests", X: kb, Y: ms},
			plot.Line{Name: "fit", X: kb, Y: fit},
		},
	}
}

// scatterLog puts both axes on a log scale: response sizes from bytes to
// megabytes against durations. A straight line here is a power law. The
// arrow keys and a select work as on any scatter plot.
func scatterLog(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "scatter-log",
		Title: "Duration by response size",
		X:     plot.Axis{Label: "bytes", Unit: " B", Log: true},
		Y:     plot.Axis{Label: "ms", Unit: " ms", Log: true},
		Marks: []plot.Mark{
			plot.Dot{
				Name: "GET",
				X:    plot.Floats{120, 350, 900, 4200, 31000, 250000, 1.8e6},
				Y:    []float64{1.2, 1.9, 2.5, 4, 9.5, 41, 260},
			},
			plot.Dot{
				Name: "POST",
				X:    plot.Floats{300, 2100, 16000, 96000},
				Y:    []float64{6, 14, 88, 310},
			},
		},
	}
}

// scatterBubbles sizes the dots (Dot.Size): each bubble's area is a
// cluster's node count, on the one scale Chart.Bubble sets for every Dot,
// so the two regions compare. Max is 0, so the largest cluster is drawn
// at Radius; an automatic domain widens past its round ends only where a
// bubble would not fit inside them. The node counts fall with the index
// (96, 48, 32, …), so the large bubbles are drawn first and the small
// ones over them.
func scatterBubbles(Frame) *plot.Chart {
	var marks []plot.Mark
	for _, region := range []string{"eu-west", "us-east"} {
		cpu, p95 := scatterCloud(region, 10, 15, 85, 60, 2.5, 120)
		nodes := make([]float64, len(cpu))
		for i := range nodes {
			nodes[i] = float64(96/(i+1) + int(4*noise(region+"/nodes", int64(i))))
		}
		marks = append(marks, plot.Dot{Name: region, X: cpu, Y: p95, Size: nodes})
	}
	return &plot.Chart{
		ID:     "scatter-bubbles",
		Title:  "Clusters by CPU and latency, sized by nodes",
		X:      plot.Axis{Label: "CPU", Unit: "%"},
		Y:      plot.Axis{Label: "p95", Unit: " ms"},
		Bubble: plot.BubbleScale{Label: "Nodes", Radius: 18},
		Marks:  marks,
	}
}

// scatterRadius sizes plain dots with Dot.Radius (0 is r 4): requests at
// r 3, and those slower than 120 ms at r 6.5, so they stand out. The
// clip rect overhangs the plot by max(6, min(r + 2, 12)) px, so a dot
// up to r 10 on the edge stays whole; the domains are not widened. The
// ring is CSS:
// Class puts "slow" on that series' group, and the page widens its dots'
// ring with .hp .slow .hp-dot { stroke-width: 3px } (static/app.css). A
// server drawing for phones would pick larger radii from the chart's
// width (hx.Size).
func scatterRadius(Frame) *plot.Chart {
	kb, ms := scatterCloud("radius", 40, 1, 100, 20, 1.2, 40)
	var fastKB, slowKB plot.Floats
	var fastMS, slowMS []float64
	for i, v := range ms {
		if v > 120 {
			slowKB, slowMS = append(slowKB, kb[i]), append(slowMS, v)
		} else {
			fastKB, fastMS = append(fastKB, kb[i]), append(fastMS, v)
		}
	}
	return &plot.Chart{
		ID:    "scatter-radius",
		Title: "Slow requests by payload size",
		X:     plot.Axis{Label: "payload, KB", Unit: " KB", Zero: true},
		Y:     plot.Axis{Label: "ms", Unit: " ms", Zero: true},
		Marks: []plot.Mark{
			plot.Dot{Name: "requests", X: fastKB, Y: fastMS, Radius: 3},
			plot.Dot{Name: "slow", X: slowKB, Y: slowMS, Radius: 6.5, Class: "slow"},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// scatterStream is each slow request of the last minute, by when it
// ended. The stream sends a frame a second, each a minute ending at that
// second, so hx-plot.js slides the dots with the axis (spec/spec.md
// §6.8.3). Each second's requests are a function of that second alone.
func scatterStream(f Frame) *plot.Chart {
	end := f.Now.Truncate(time.Second)
	var marks []plot.Mark
	for _, method := range []string{"GET", "POST"} {
		var at plot.Times
		var ms []float64
		for _, sec := range window(end, time.Minute, time.Second) {
			b := sec.Unix()
			for j := range int64(3 * noise(method+"/n", b)) { // 0 to 2 a second
				ago := time.Duration(999*noise(method+"/t", 4*b+j)) * time.Millisecond
				at = append(at, sec.Add(-ago))
				ms = append(ms, round1(400+900*noise(method+"/ms", 4*b+j)))
			}
		}
		marks = append(marks, plot.Dot{Name: method, X: at, Y: ms})
	}
	return &plot.Chart{
		ID:       "scatter-stream", // stable, so each frame morphs the chart in place
		Title:    "Slow requests, last minute",
		Animate:  true,    // slide when the window moves
		Width:    f.Width, // the stream box's width (hp-w); 0 is the default
		Height:   300,
		Location: f.Loc,
		X:        plot.Axis{TimeDomain: [2]time.Time{end.Add(-time.Minute), end}},
		Y:        plot.Axis{Label: "ms", Unit: " ms", Domain: [2]float64{0, 1400}},
		Marks:    marks,
	}
}

// scatterPoll is the 30 slowest queries of the last 10 seconds. A poll
// within one 10-second bucket draws the same bytes, so it gets the same
// tag (hx.Tag) and hx.CheckPTag answers it with a bodiless 304. Fixed
// domains keep the axes still, so Animate moves each dot to its new place.
func scatterPoll(f Frame) *plot.Chart {
	b := f.Now.Unix() / 10 // the bucket
	rows, ms := make(plot.Floats, 30), make([]float64, 30)
	for i := range rows {
		q := "query" + strconv.Itoa(i)
		rows[i] = round1(2 + 95*noise(q+"/rows", b))
		ms[i] = round1(20 + 3.8*rows[i] + 90*noise(q+"/ms", b))
	}
	return &plot.Chart{
		ID:      "scatter-poll",
		Title:   "Slowest queries, last 10 seconds",
		Animate: true, // the dots move to their new places
		Height:  280,
		X:       plot.Axis{Label: "rows scanned, 1000s", Domain: [2]float64{0, 100}},
		Y:       plot.Axis{Label: "ms", Unit: " ms", Domain: [2]float64{0, 500}},
		Marks: []plot.Mark{
			plot.Dot{Name: "queries", X: rows, Y: ms},
		},
	}
}

// scatterBubbleStream is each region's requests in 5-second buckets over
// the last minute: x is the bucket, y its p95 latency and the bubble its
// request count. Bubble.Max is fixed, as BubbleScale's doc advises for a
// live chart: with Max 0 every bubble would resize whenever the largest
// one left the window. A bucket is a function of its instant alone, so a
// bubble never changes once drawn, and Animate slides it with the axis.
func scatterBubbleStream(f Frame) *plot.Chart {
	end := f.Now.Truncate(time.Second)
	const step = 5 * time.Second
	ts := window(end, time.Minute, step)
	var marks []plot.Mark
	for _, region := range []string{"eu-west", "us-east"} {
		marks = append(marks, plot.Dot{
			Name: region,
			X:    ts,
			Y:    liveWave(region+"/p95", ts, step, 220, 140),
			Size: liveWave(region+"/requests", ts, step, 900, 800),
		})
	}
	return &plot.Chart{
		ID:       "scatter-bubble-stream", // stable, so frames morph it in place
		Title:    "Requests by region, last minute",
		Animate:  true,    // slide when the window moves
		Width:    f.Width, // the stream box's width (hp-w); 0 is the default
		Height:   300,
		Location: f.Loc,
		X:        plot.Axis{TimeDomain: [2]time.Time{end.Add(-time.Minute), end}},
		Y:        plot.Axis{Label: "p95", Unit: " ms", Domain: [2]float64{0, 400}},
		Bubble:   plot.BubbleScale{Label: "Requests", Max: 2000, Radius: 16},
		Marks:    marks,
	}
}

// ---- Interactive ------------------------------------------------------------

// scatterService is one point of scatterSelect.
type scatterService struct {
	tier, name  string
	rps, errors float64 // rps is the point's x: unique, so hp-x names it
}

// scatterServices are scatterSelect's points; the tiers are its series.
var scatterServices = []scatterService{
	{"web", "checkout", 420, 1.8},
	{"web", "search", 1250, 0.4},
	{"web", "cart", 610, 0.9},
	{"web", "login", 880, 2.6},
	{"web", "images", 2100, 0.2},
	{"batch", "billing", 95, 3.1},
	{"batch", "reports", 160, 1.2},
	{"batch", "mailer", 340, 4.4},
	{"batch", "indexer", 520, 0.7},
}

// scatterTiers are scatterSelect's series, in slot order.
var scatterTiers = []string{"web", "batch"}

// scatterSelect is the services by traffic and error rate, a series per
// tier. A select sends the point's x (its row key) as hp-x and its
// series as hp-series (spec/spec.md §6.6, mode xy).
func scatterSelect(Frame) *plot.Chart {
	var marks []plot.Mark
	for _, tier := range scatterTiers {
		var rps plot.Floats
		var errs []float64
		var names []string
		for _, s := range scatterServices {
			if s.tier == tier {
				rps, errs = append(rps, s.rps), append(errs, s.errors)
				names = append(names, s.name)
			}
		}
		marks = append(marks, plot.Dot{Name: tier, X: rps, Y: errs, Labels: names})
	}
	return &plot.Chart{
		ID:    "scatter-select",
		Title: "Services by traffic and error rate",
		X:     plot.Axis{Label: "requests per second", Unit: " req/s", Zero: true},
		Y:     plot.Axis{Label: "errors", Unit: "%", Zero: true},
		Marks: marks,
	}
}

// scatterSelectPanel draws the selected service's error rate over a day.
// hp-x comes from the browser, so it is matched against the chart's own
// x values; no service has it, and it is no selection (spec/spec.md
// §5.2). Each x is one service's, so hp-series is not needed.
func scatterSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	x, err := sel.Float()
	i := slices.IndexFunc(scatterServices, func(s scatterService) bool {
		return s.rps == x
	})
	if err != nil || i < 0 {
		return nil
	}
	s := scatterServices[i]
	slot := slices.Index(scatterTiers, s.tier) + 1 // the tier's color
	errs := wave(s.name, 24, s.errors, 0.8*s.errors)
	return &plot.Chart{
		ID:     "scatter-select-panel",
		Title:  "Error rate by hour, " + s.name,
		Height: 220,
		Y:      plot.Axis{Unit: "%", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: s.name, Slot: slot, X: hours(24), Y: errs, Points: true},
		},
	}
}

// scatterBrush is 400 responses by size. A brush fixes the x domain to
// the brushed range (scatterZoom clips it to the data and keeps at least
// 10 KB), and only the points inside it are drawn.
func scatterBrush(f Frame) *plot.Chart {
	kb, ms := scatterCloud("brush", 400, 0, 500, 30, 0.9, 160)
	x0, x1 := scatterZoom(f.Zoom, 0, 500, 10)
	var in plot.Floats
	var ys []float64
	for i, x := range kb {
		if x0 <= x && x <= x1 {
			in, ys = append(in, x), append(ys, ms[i])
		}
	}
	return &plot.Chart{
		ID:     "scatter-brush",
		Title:  "Response time by size",
		Height: 300,
		X:      plot.Axis{Label: "size, KB", Unit: " KB", Domain: [2]float64{x0, x1}},
		Y:      plot.Axis{Label: "ms", Unit: " ms", Zero: true},
		Marks: []plot.Mark{
			plot.Dot{Name: "responses", X: in, Y: ys},
		},
	}
}

// scatterZoom returns the x range a brush card draws: the whole of
// [lo, hi] when z has no linear range or misses it, else z's range
// clipped to it and widened around its middle to at least least, so a
// brush of a few pixels still shows something.
func scatterZoom(z Zoom, lo, hi, least float64) (x0, x1 float64) {
	x0, x1, ok := z.Floats()
	if !ok || x1 <= lo || x0 >= hi {
		return lo, hi
	}
	x0, x1 = max(x0, lo), min(x1, hi)
	if x1-x0 < least {
		x0 = min(max((x0+x1)/2-least/2, lo), hi-least)
		x1 = x0 + least
	}
	return x0, x1
}

// ---- Sized ------------------------------------------------------------------

// scatterAutosize is drawn at its box's width (hp-w), at a fixed height.
// Its visible title says what the request asked for.
func scatterAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	kb, ms := scatterCloud("size", 60, 1, 100, 20, 1.5, 50)
	return &plot.Chart{
		ID:        "scatter-autosize", // stable, so a resize morphs it in place
		Title:     "Latency by payload, drawn " + px(w) + " px wide",
		ShowTitle: true,
		Width:     w,
		Height:    260,
		X:         plot.Axis{Label: "payload, KB", Unit: " KB", Zero: true},
		Y:         plot.Axis{Unit: " ms", Zero: true},
		Marks:     []plot.Mark{plot.Dot{Name: "requests", X: kb, Y: ms}},
	}
}

// scatterAutosizeBoth is drawn at its box's width and height (hp-w,
// hp-h). Only a box whose height CSS sets may report it (app.css
// .box-both).
func scatterAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	kb, ms := scatterCloud("size", 60, 1, 100, 20, 1.5, 50)
	return &plot.Chart{
		ID:        "scatter-autosize-both",
		Title:     "Latency by payload, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		X:         plot.Axis{Label: "payload, KB", Unit: " KB", Zero: true},
		Y:         plot.Axis{Unit: " ms", Zero: true},
		Marks:     []plot.Mark{plot.Dot{Name: "requests", X: kb, Y: ms}},
	}
}

// ---- Themes -----------------------------------------------------------------

// scatterThemes draws four series, slots 1 to 4. Nothing here picks a
// color: the page's stylesheet (plot.Stylesheet or plot.TraceTheme's CSS)
// maps the slots, and data-theme on <html> picks light or dark.
func scatterThemes(Frame) *plot.Chart {
	var marks []plot.Mark
	for i, name := range []string{"api", "web", "worker", "cron"} {
		lo := 5 + 20*float64(i) // each service's CPU band
		cpu, mem := scatterCloud(name, 15, lo, lo+20, 0.5, 0.04, 1.5)
		marks = append(marks, plot.Dot{Name: name, X: cpu, Y: mem})
	}
	return &plot.Chart{
		ID:    "scatter-themes",
		Title: "Memory against CPU by service",
		X:     plot.Axis{Label: "CPU", Unit: "%", Zero: true},
		Y:     plot.Axis{Label: "GB", Unit: " GB", Zero: true},
		Marks: marks,
	}
}
