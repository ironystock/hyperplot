// The histogram page: Bins, one bar per interval of a linear or time x
// axis, in every mode the extension gives them. A Bins hovers by x like a
// line, at its intervals' centers, so it can slide, be brushed and be
// selected. Each card names one func of this file, which the page shows
// beside the chart it returns.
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

// histogramPage registers the histogram cards. Every mode has a card:
// Bins over Times or Floats slide and brush like a line.
var histogramPage = Page{
	Slug:  "histogram",
	Title: "Histogram",
	Lede: "Bars over the intervals of a number or time axis: distributions and " +
		"counts per time bucket, side by side or stacked, beside a line; " +
		"streamed, polled, selected, brushed, sized to their box and themed.",
	File: "histogram.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "A distribution", Modes: []Mode{Static}, Chart: histogramSingle,
				Note: "BinEdges picks round, even intervals over the raw values and BinCounts counts them. The bars fill their intervals from edge to edge of the plot; the tooltip reads an interval as its range. The rule marks the 95th percentile.",
			},
			{
				Title: "Two series side by side", Modes: []Mode{Static}, Chart: histogramGrouped,
				Note: "Bins in one chart share their edges and split each interval between them; one tooltip reads both.",
			},
			{
				Title: "Stacked counts per hour", Modes: []Mode{Static}, Chart: histogramStacked,
				Note: "Over Times the intervals are time buckets, here with Chart.Stack: a day of requests by status class.",
			},
			{
				Title: "Below zero", Modes: []Mode{Static}, Chart: histogramNegative,
				Note: "Edges and values may both be negative: a range that starts below zero is written with \"to\", and a negative value hangs from the baseline.",
			},
			{
				Title: "Days, with a weekly average", Modes: []Mode{Static}, Chart: histogramAverage,
				Note: "Intervals of whole days read as dates. The Line's points sit at the middle of each day, the center of its interval, so one row reads both.",
			},
			{
				Title: "No data is not zero", Modes: []Mode{Static}, Chart: histogramMissing,
				Note: "A bucket of 0 reads 0, and one that was not measured (NaN) reads as no data. Both keep their row, so the pointer over them never reads the bucket beside them.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Sliding window over SSE", Modes: []Mode{Slide}, Chart: histogramStream,
				Note: "Requests per second for a minute; the stream sends a frame a second, and the bars slide left instead of being redrawn. The bucket that just left the window is still drawn, clipped, so it slides out.",
			},
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: histogramPoll,
				Note: "Polls every 2 s. A bucket closes every 10 s, so most polls are a bodiless 304; a new one slides the window on.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: histogramSelect, Detail: histogramSelectPanel,
				Note: "Click a bar for the requests in that interval by endpoint, or focus the chart, move with the arrow keys and press Enter. The select sends the interval's center, and the server finds the interval that holds it.",
			},
			{
				Title: "Brush to zoom, with finer intervals", Modes: []Mode{Static, Brush}, Chart: histogramBrush,
				Note: "Drag across the chart, or mark a range with Shift and the arrow keys and press Enter: the server widens the range to whole intervals and counts it again in narrower ones.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: histogramAutosize,
				Note: "Resize the window: the number of intervals follows the box's width, about one per 24 px, so the bars stay readable.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: histogramAutosizeBoth,
				Note:  "The box's height comes from CSS, so the chart takes both its width and height.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: histogramThemes,
				Note: "Four series stacked, slots 1 to 4: the stylesheet and data-theme pick every color.",
			},
		}},
	},
}

// ---- Static -----------------------------------------------------------------

// histogramSingle counts 600 response times into about 20 intervals. A
// RuleX is drawn under the bars, like every annotation, so it shows where
// they are lower than the plot, as in a distribution's tail.
func histogramSingle(Frame) *plot.Chart {
	ms := histogramValues("single", 600, 25)
	edges := plot.BinEdges(ms, 20)
	p95 := slices.Sorted(slices.Values(ms))[len(ms)*95/100]
	return &plot.Chart{
		ID:    "histogram-single",
		Title: "Response time distribution",
		X:     plot.Axis{Unit: " ms"},
		Y:     plot.Axis{Label: "requests"},
		Marks: []plot.Mark{
			plot.Bins{Name: "requests", Edges: edges, Y: plot.BinCounts(ms, edges)},
			plot.RuleX{X: plot.Floats{p95}, Labels: []string{"p95"}},
		},
	}
}

// histogramGrouped compares response times before and after a release. The
// edges are taken over both, so the two series share them.
func histogramGrouped(Frame) *plot.Chart {
	before := histogramValues("before", 400, 30)
	after := histogramValues("after", 400, 20)
	edges := plot.BinEdges(slices.Concat(before, after), 12)
	return &plot.Chart{
		ID:    "histogram-grouped",
		Title: "Response time before and after the release",
		X:     plot.Axis{Unit: " ms"},
		Y:     plot.Axis{Label: "requests"},
		Marks: []plot.Mark{
			plot.Bins{Name: "before", Edges: edges, Y: plot.BinCounts(before, edges)},
			plot.Bins{Name: "after", Edges: edges, Y: plot.BinCounts(after, edges)},
		},
	}
}

// histogramStacked is a day of requests per hour by status class: 24
// intervals need 25 edges.
func histogramStacked(Frame) *plot.Chart {
	edges := hours(25)
	ok := histogramCounts("2xx", 24, 420, 200)
	client := histogramCounts("4xx", 24, 90, 60)
	server := histogramCounts("5xx", 24, 40, 40)
	return &plot.Chart{
		ID:    "histogram-stacked",
		Title: "Requests per hour by status",
		Stack: true,
		Y:     plot.Axis{Label: "requests"},
		Marks: []plot.Mark{
			plot.Bins{Name: "2xx", Edges: edges, Y: ok},
			plot.Bins{Name: "4xx", Edges: edges, Y: client},
			plot.Bins{Name: "5xx", Edges: edges, Y: server},
		},
	}
}

// histogramNegative is the net change of a stock by outside temperature:
// both the edges and the values cross zero.
func histogramNegative(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "histogram-negative",
		Title: "Change in heating oil stock by temperature",
		X:     plot.Axis{Unit: " °C"},
		Y:     plot.Axis{Label: "barrels"},
		Marks: []plot.Mark{
			plot.Bins{
				Name: "change", Edges: plot.Floats{-20, -15, -10, -5, 0, 5, 10, 15, 20},
				Y: []float64{-62, -48, -31, -12, 4, 19, 33, 41},
			},
		},
	}
}

// histogramAverage is six weeks of signups per day with a seven-day
// average. The line's x are the middles of the days: the centers of the
// intervals, which is where their rows are.
func histogramAverage(Frame) *plot.Chart {
	const days = 42
	edges := make(plot.Times, days+1)
	for i := range edges {
		edges[i] = start.AddDate(0, 0, i)
	}
	noon := make(plot.Times, days)
	for i := range noon {
		noon[i] = edges[i].Add(12 * time.Hour)
	}
	signups := histogramCounts("signups", days, 60, 40)
	average := make([]float64, days)
	for i := range average {
		average[i] = math.NaN() // until there are seven days
		if i >= 6 {
			sum := 0.0
			for _, v := range signups[i-6 : i+1] {
				sum += v
			}
			average[i] = round1(sum / 7)
		}
	}
	return &plot.Chart{
		ID:    "histogram-average",
		Title: "Signups per day",
		Marks: []plot.Mark{
			plot.Bins{Name: "signups", Edges: edges, Y: signups},
			plot.Line{Name: "7-day average", X: noon, Y: average},
		},
	}
}

// histogramMissing has two hours without errors and two in which the
// collector was down.
func histogramMissing(Frame) *plot.Chart {
	errs := []float64{3, 5, 0, 0, 2, 6, math.NaN(), math.NaN(), 4, 1, 2, 3}
	return &plot.Chart{
		ID:     "histogram-missing",
		Title:  "Errors per hour, the collector down from 6 to 8 AM",
		Height: 260,
		Marks: []plot.Mark{
			plot.Bins{Name: "errors", Edges: hours(len(errs) + 1), Y: errs},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// histogramStream is the last minute in buckets of a second. The window
// ends where the newest bucket does, so that one has its row at once, and
// one bucket before the window is drawn, clipped, to slide out
// (spec/spec.md §4.4, §6.8.3).
func histogramStream(f Frame) *plot.Chart {
	const step = time.Second
	edges := window(f.Now, 60*step, step)
	return &plot.Chart{
		ID:       "histogram-stream", // stable, so each frame morphs the chart in place
		Title:    "Requests per second, last minute",
		Animate:  true,    // slide when the window moves
		Width:    f.Width, // the stream box's width (hp-w); 0 is the default
		Height:   300,
		Location: f.Loc,
		X:        plot.Axis{TimeDomain: [2]time.Time{edges[1], edges[61]}},
		Y:        plot.Axis{Domain: [2]float64{0, 100}}, // holds still
		Marks: []plot.Mark{
			plot.Bins{
				Name: "requests", Edges: edges,
				Y: liveWave("histogram-stream", edges[:61], step, 50, 45),
			},
		},
	}
}

// histogramPoll is the last five minutes in 10-second buckets by status,
// stacked. A poll within one bucket draws the same bytes, so it gets the
// same tag (hx.Tag) and hx.CheckPTag answers it with a bodiless 304.
func histogramPoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	edges := window(f.Now, 30*step, step)
	from := edges[:31] // the start of each bucket
	ok := liveWave("histogram-2xx", from, step, 450, 400)
	failed := liveWave("histogram-5xx", from, step, 80, 70)
	return &plot.Chart{
		ID:       "histogram-poll",
		Title:    "Requests per 10 seconds, last 5 minutes",
		Animate:  true, // a new bucket slides the window
		Stack:    true,
		Height:   280,
		Location: f.Loc,
		X:        plot.Axis{TimeDomain: [2]time.Time{edges[1], edges[31]}},
		Y:        plot.Axis{Domain: [2]float64{0, 1000}},
		Marks: []plot.Mark{
			plot.Bins{Name: "2xx", Edges: edges, Y: ok},
			plot.Bins{Name: "5xx", Edges: edges, Y: failed},
		},
	}
}

// ---- Interactive ------------------------------------------------------------

// histogramEndpoints are the endpoints of histogramSelect's requests:
// request i went to endpoint i mod 4.
var histogramEndpoints = plot.Categories{"/", "/search", "/cart", "/login"}

// histogramRequests are the response times behind histogramSelect and
// its panel, and their edges.
func histogramRequests() ([]float64, plot.Floats) {
	ms := histogramValues("select", 480, 25)
	return ms, plot.BinEdges(ms, 12)
}

// histogramSelect is a distribution whose bars open their requests. A
// select sends the interval's center as hp-x.
func histogramSelect(Frame) *plot.Chart {
	ms, edges := histogramRequests()
	return &plot.Chart{
		ID:    "histogram-select",
		Title: "Response time distribution, by request",
		X:     plot.Axis{Unit: " ms"},
		Y:     plot.Axis{Label: "requests"},
		Marks: []plot.Mark{
			plot.Bins{Name: "requests", Edges: edges, Y: plot.BinCounts(ms, edges)},
		},
	}
}

// histogramSelectPanel draws the selected interval's requests by
// endpoint. hp-x comes from the browser: the interval is the one that
// holds it, and a number outside every interval, or none, is no
// selection (spec/spec.md §5.2).
func histogramSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	ms, edges := histogramRequests()
	x, err := sel.Float()
	i := slices.IndexFunc(edges, func(edge float64) bool { return edge > x }) - 1
	if err != nil || i < 0 {
		return nil
	}
	lo, hi := edges[i], edges[i+1]
	counts := make([]float64, len(histogramEndpoints))
	for r, v := range ms {
		if lo <= v && (v < hi || v == hi && i == len(edges)-2) { // as BinCounts counts
			counts[r%len(counts)]++
		}
	}
	return &plot.Chart{
		ID:     "histogram-select-panel",
		Title:  "Requests by endpoint, " + px(lo) + "–" + px(hi) + " ms",
		Height: 240,
		Marks: []plot.Mark{
			plot.Bar{Name: "requests", X: histogramEndpoints, Y: counts},
		},
	}
}

// histogramBrush counts 2,000 response times, those up to 300 ms, in
// intervals of 20 ms, and a
// brushed range in intervals of a quarter of that. The range is widened to
// the 20 ms intervals that hold its ends (spec/spec.md §5.3): a keyboard
// brush sends their centers, which would cut the bars at both ends in
// half.
func histogramBrush(f Frame) *plot.Chart {
	const width, end = 20, 300
	ms := histogramValues("brush", 2000, 30)
	lo, hi, step := 0.0, float64(end), float64(width)
	if x0, x1, ok := f.Zoom.Floats(); ok && x1 > lo && x0 < hi {
		lo = math.Floor(max(x0, lo)/width) * width
		hi = max(math.Ceil(min(x1, hi)/width)*width, lo+width)
		step = width / 4
	}
	edges := make(plot.Floats, int((hi-lo)/step)+1)
	for i := range edges {
		edges[i] = lo + float64(i)*step
	}
	return &plot.Chart{
		ID:     "histogram-brush",
		Title:  "Response time distribution",
		Height: 300,
		X:      plot.Axis{Unit: " ms"}, // from the first edge to the last
		Y:      plot.Axis{Label: "requests per " + px(step) + " ms"},
		Marks: []plot.Mark{
			plot.Bins{Name: "requests", Edges: edges, Y: plot.BinCounts(ms, edges)},
		},
	}
}

// ---- Sized ------------------------------------------------------------------

// histogramAutosize is drawn at its box's width (hp-w), at a fixed
// height, in about one interval per 24 px.
func histogramAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	ms := histogramValues("sized", 800, 25)
	edges := plot.BinEdges(ms, int(w/24))
	return &plot.Chart{
		ID:        "histogram-autosize", // stable, so a resize morphs it in place
		Title:     strconv.Itoa(len(edges)-1) + " intervals in " + px(w) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    260,
		X:         plot.Axis{Unit: " ms"},
		Marks: []plot.Mark{
			plot.Bins{Name: "requests", Edges: edges, Y: plot.BinCounts(ms, edges)},
		},
	}
}

// histogramAutosizeBoth is drawn at its box's width and height (hp-w,
// hp-h). Only a box whose height CSS sets may report it (app.css
// .box-both).
func histogramAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	perHour := histogramCounts("both", 24, 400, 300)
	return &plot.Chart{
		ID:        "histogram-autosize-both",
		Title:     "Requests per hour, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Marks: []plot.Mark{
			plot.Bins{Name: "requests", Edges: hours(25), Y: perHour},
		},
	}
}

// ---- Themes -----------------------------------------------------------------

// histogramThemes stacks four series, slots 1 to 4. Nothing here picks a
// color: the page's stylesheet maps the slots, and data-theme on <html>
// picks light or dark.
func histogramThemes(Frame) *plot.Chart {
	edges := hours(25)
	var marks []plot.Mark
	for i, region := range []string{"us-east", "us-west", "eu-west", "ap-south"} {
		counts := histogramCounts(region, 24, float64(200-40*i), 80)
		marks = append(marks, plot.Bins{Name: region, Edges: edges, Y: counts})
	}
	return &plot.Chart{
		ID:    "histogram-themes",
		Title: "Requests per hour by region",
		Stack: true,
		Marks: marks,
	}
}

// ---- Data -------------------------------------------------------------------

// histogramValues returns n response times in ms, to a tenth, skewed as
// they are: most near twice spread, with a long tail above. Each is the
// sum of three exponential waits.
func histogramValues(series string, n int, spread float64) []float64 {
	ms := make([]float64, n)
	for i := range ms {
		u := 1.0
		for k := range 3 {
			u *= 1 - noise(series, int64(3*i+k))
		}
		ms[i] = round1(-spread * math.Log(u))
	}
	return ms
}

// histogramCounts returns n whole counts around base (see wave).
func histogramCounts(series string, n int, base, amp float64) []float64 {
	ys := wave(series, n, base, amp)
	for i := range ys {
		ys[i] = max(0, math.Round(ys[i]))
	}
	return ys
}
