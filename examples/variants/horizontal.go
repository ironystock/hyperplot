// The horizontal page: bars, boxes and dots with their categories down the
// left (Chart.Horizontal), which is how to show long names and many
// categories. The axes change places and keep their roles: X still holds
// the categories and Y the values. The pointer reads the row under it
// (hover mode el, spec/spec.md §3.5.1), and the chart can be polled,
// selected, sized and themed, but not brushed or slid (the Gaps below).
// Each card names one func of this file, which the page shows beside the
// chart it returns.
package main

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// horizontalPage registers the horizontal cards.
var horizontalPage = Page{
	Slug:  "horizontal",
	Title: "Horizontal bar",
	Lede: "Bars, boxes and dots with their categories down the left: long names " +
		"stay readable, and the chart grows with its rows; polled, selected, " +
		"sized to its box and themed.",
	File: "horizontal.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Long names, ranked", Modes: []Mode{Static}, Chart: horizontalRanked,
				Note: "The bar page shortens these names to their bands; here they run along the bars. Sort the data yourself: rows keep its order. Without a Height the chart is as tall as its rows need.",
			},
			{
				Title: "Side by side, with a target", Modes: []Mode{Static}, Chart: horizontalGrouped,
				Note: "Negative bars run left from zero. A RuleY is a line at a value, so here it stands upright, and a SpanY is an upright band; both are labeled above the plot. Hover anywhere in a row to read all of it.",
			},
			{
				Title: "Stacked", Modes: []Mode{Static}, Chart: horizontalStacked,
				Note: "Chart.Stack stacks each row away from zero to both sides, in series order.",
			},
			{
				Title: "Names on two lines", Modes: []Mode{Static}, Chart: horizontalWrap,
				Note: "The names may take a third of the chart. Past that they are cut, or with X.WrapLabels first split over two lines. The tooltip and the table have them whole.",
			},
			{
				Title: "A dot plot", Modes: []Mode{Static}, Chart: horizontalDots,
				Note: "Dots need no zero to start from, so they can go on a log axis, where bars are an error. The row is still what the pointer reads: both percentiles at once.",
			},
			{
				Title: "Boxes", Modes: []Mode{Static}, Chart: horizontalBoxes,
				Note: "Box plots lie on their side, with their outliers, beside names of any length.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: horizontalPoll,
				Note: "Polls every 2 s. The data moves every 10 s, so most polls are a bodiless 304; a new bucket moves the ends of the bars in place, under the same ids. The rows keep one order: a live chart that sorted itself would swap rows under the reader.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: horizontalSelect, Detail: horizontalSelectPanel,
				Note: "Click a bar for that series' week, or the empty part of a row for both. From the keyboard, the arrow keys move by row and Enter selects it.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: horizontalAutosize,
				Note: "Resize the window: the chart is drawn again at the box's width and keeps the height its rows need. The names never take more than a third of it.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: horizontalAutosizeBoth,
				Note:  "The box's height comes from CSS, and the rows share it.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: horizontalThemes,
				Note: "Four series in slots 1 to 4, top to bottom in each row as in the legend. The stylesheet and data-theme pick the colors.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "No slide: a horizontal chart is read by its rows. It declares no " +
			"x scale, and the client slides a chart whose x is time or linear " +
			"(spec/spec.md §6.8.3, rule 1). A polled one still morphs; the line " +
			"page slides a chart over SSE."},
		{Brush, "No brush: a horizontal chart is read by its rows. The client " +
			"brushes only a chart whose x is time or linear (spec/spec.md §6.6). " +
			"The line, histogram and scatter pages brush to zoom."},
	},
}

// ---- Static -----------------------------------------------------------------

// horizontalRanked is the bar page's chart of long names, turned and
// sorted by value, longest wait first.
func horizontalRanked(Frame) *plot.Chart {
	queues := plot.Categories{
		"Integrations and the public API",
		"Everything else",
		"Data exports and reports",
		"Billing and invoices",
		"Mobile apps on iOS and Android",
		"Account access and passwords",
	}
	wait := []float64{6.8, 5.3, 4.1, 3.5, 2.6, 1.2}
	return &plot.Chart{
		ID:         "horizontal-ranked",
		Title:      "Median time to first response by support queue",
		Horizontal: true,
		Y:          plot.Axis{Label: "hours", Unit: " h"},
		Marks: []plot.Mark{
			plot.Bar{Name: "first response", X: queues, Y: wait},
		},
	}
}

// horizontalGrouped compares two years, with a target and a range. X holds
// the categories and Y the values, as in any bar chart, so RuleY and SpanY
// mark values here too.
func horizontalGrouped(Frame) *plot.Chart {
	regions := plot.Categories{
		"North America", "Latin America", "Europe",
		"Middle East and Africa", "Asia Pacific",
	}
	return &plot.Chart{
		ID:         "horizontal-grouped",
		Title:      "Growth by region",
		Horizontal: true,
		Y:          plot.Axis{Label: "growth", Unit: "%"},
		Marks: []plot.Mark{
			plot.Bar{Name: "2025", X: regions, Y: []float64{4.1, 2.2, -1.8, 5.6, 7.2}},
			plot.Bar{Name: "2026", X: regions, Y: []float64{5.3, -2.7, 1.1, 6.4, 8.9}},
			plot.RuleY{Y: 5, Label: "target"},
			plot.SpanY{From: -3, To: 0, Label: "shrinking"},
		},
	}
}

// horizontalStacked is a week of tickets by team: answered to the right of
// zero, waiting to the left of it, as negative values.
func horizontalStacked(Frame) *plot.Chart {
	teams := plot.Categories{"Platform", "Payments", "Search", "Mobile"}
	return &plot.Chart{
		ID:         "horizontal-stacked",
		Title:      "Tickets by team, waiting and answered",
		Horizontal: true,
		Stack:      true,
		Marks: []plot.Mark{
			plot.Bar{Name: "answered in a day", X: teams, Y: []float64{42, 31, 18, 25}},
			plot.Bar{Name: "answered later", X: teams, Y: []float64{12, 22, 9, 14}},
			plot.Bar{Name: "waiting", X: teams, Y: []float64{-9, -21, -3, -6}},
		},
	}
}

// horizontalWrap has names longer than a third of the chart. WrapLabels
// splits each over two lines before it cuts what is still too long.
func horizontalWrap(Frame) *plot.Chart {
	reasons := plot.Categories{
		"The parcel was damaged on its way to the customer",
		"It arrived later than the date we promised",
		"The item does not match its description or photos",
		"Wrong size",
	}
	return &plot.Chart{
		ID:         "horizontal-wrap",
		Title:      "Returns by reason, last month",
		Horizontal: true,
		X:          plot.Axis{WrapLabels: true},
		Marks: []plot.Mark{
			plot.Bar{Name: "returns", X: reasons, Y: []float64{184, 131, 96, 240}},
		},
	}
}

// horizontalDots compares two percentiles per endpoint on a log axis. A
// dot's place is its value, so no axis has to start at zero.
func horizontalDots(Frame) *plot.Chart {
	endpoints := plot.Categories{
		"GET /search", "GET /products/{id}", "PUT /carts/{id}",
		"POST /orders", "GET /healthz",
	}
	return &plot.Chart{
		ID:         "horizontal-dots",
		Title:      "Latency by endpoint",
		Horizontal: true,
		Y:          plot.Axis{Unit: " ms", Log: true},
		Marks: []plot.Mark{
			plot.Dot{Name: "p50", X: endpoints, Y: []float64{38, 12, 24, 95, 1.5}},
			plot.Dot{
				Name: "p99", X: endpoints, Y: []float64{910, 140, 260, 2400, 6},
				Symbol: "diamond",
			},
		},
	}
}

// horizontalBoxes summarizes 200 requests per endpoint: the box page's
// Box mark, turned by the chart.
func horizontalBoxes(Frame) *plot.Chart {
	endpoints := plot.Categories{"GET /search", "GET /products/{id}", "PUT /carts/{id}"}
	samples := make([][]float64, len(endpoints))
	for i, e := range endpoints {
		samples[i] = boxLatencies(e, 0, 200, 90-25*float64(i))
	}
	return &plot.Chart{
		ID:         "horizontal-boxes",
		Title:      "Request latency by endpoint",
		Horizontal: true,
		Y:          plot.Axis{Unit: " ms"},
		Marks: []plot.Mark{
			plot.Box{Name: "latency", X: endpoints, Samples: samples},
			plot.RuleY{Y: 200, Label: "objective"},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// horizontalQueues are the rows of horizontalPoll, in the order they are
// drawn on every frame.
var horizontalQueues = plot.Categories{
	"Email to customers", "Data exports", "Image thumbnails", "Webhooks to partners", "Billing runs",
}

// horizontalPoll is the jobs in each queue in 10-second buckets. A poll
// within one bucket draws the same bytes, so it gets the same tag (hx.Tag)
// and hx.CheckPTag answers it with a bodiless 304. The bars keep their ids
// across buckets, so the morph moves their ends in place.
func horizontalPoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	at := plot.Times{f.Now.Truncate(step)}
	waiting := make([]float64, len(horizontalQueues))
	for i, q := range horizontalQueues {
		waiting[i] = liveWave("horizontal/"+q, at, step, 45, 60)[0]
	}
	return &plot.Chart{
		ID:         "horizontal-poll",
		Title:      "Jobs waiting at " + at[0].In(f.Loc).Format("3:04:05 PM"),
		Horizontal: true,
		Animate:    true, // CSS transitions carry the changes
		// A fixed domain holds still while the values move.
		Y: plot.Axis{Unit: " jobs", Domain: [2]float64{0, 100}},
		Marks: []plot.Mark{
			plot.Bar{Name: "waiting", X: horizontalQueues, Y: waiting},
		},
	}
}

// ---- Interactive ------------------------------------------------------------

// horizontalPages and horizontalDevices are the rows and the series of
// horizontalSelect.
var (
	horizontalPages   = plot.Categories{"Pricing", "Documentation", "Blog & changelog", "Careers"}
	horizontalDevices = []string{"desktop", "phone"}
)

// horizontalWeek returns a page's visits on each day of the week from one
// kind of device. horizontalSelect draws their sums, and
// horizontalSelectPanel the days.
func horizontalWeek(page, device string) []float64 {
	days := make([]float64, 7)
	for i := range days {
		days[i] = math.Round(400 * noise("visits/"+page+"/"+device, int64(i)))
	}
	return days
}

// horizontalSelect is a week's visits by page and device. A select sends
// the row's category as hp-x and, for a click on a bar, that bar's series
// as hp-series.
func horizontalSelect(Frame) *plot.Chart {
	var marks []plot.Mark
	for _, device := range horizontalDevices {
		totals := make([]float64, len(horizontalPages))
		for i, page := range horizontalPages {
			for _, v := range horizontalWeek(page, device) {
				totals[i] += v
			}
		}
		marks = append(marks, plot.Bar{Name: device, X: horizontalPages, Y: totals})
	}
	return &plot.Chart{
		ID:         "horizontal-select",
		Title:      "Visits by page, this week",
		Horizontal: true,
		Marks:      marks,
	}
}

// horizontalSelectPanel draws the selected page by day, for the clicked
// device or both. hp-x and hp-series come from the browser, so both are
// matched against the chart's own rows and series; anything else is no
// selection (spec/spec.md §5.2).
func horizontalSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	if !slices.Contains(horizontalPages, sel.X) {
		return nil
	}
	shown, title := horizontalDevices, sel.X+" visits by day"
	if slices.Contains(horizontalDevices, sel.Series) {
		shown, title = []string{sel.Series}, title+", "+sel.Series // Enter sends none
	}
	days := plot.Categories{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	var marks []plot.Mark
	for i, device := range horizontalDevices {
		if !slices.Contains(shown, device) {
			continue
		}
		ys := horizontalWeek(sel.X, device)
		// Slot keeps each device's color from the chart above.
		marks = append(marks, plot.Bar{Name: device, Slot: i + 1, X: days, Y: ys})
	}
	return &plot.Chart{
		ID:     "horizontal-select-panel",
		Title:  title,
		Height: 240,
		Marks:  marks,
	}
}

// ---- Sized ------------------------------------------------------------------

// horizontalDisk are the bars of the sized cards.
func horizontalDisk() []plot.Mark {
	return []plot.Mark{plot.Bar{
		Name: "used",
		X: plot.Categories{
			"Databases and their replicas", "Object storage", "Backups",
			"Logs and traces", "Build cache",
		},
		Y: []float64{3.4, 2.6, 1.9, 0.8, 0.4},
	}}
}

// horizontalAutosize is drawn at its box's width (hp-w). It sets no
// Height, so it keeps the one its rows need at every width.
func horizontalAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:         "horizontal-autosize", // stable, so a resize morphs it in place
		Title:      "Disk use, drawn " + px(w) + " px wide",
		ShowTitle:  true,
		Horizontal: true,
		Width:      w,
		Y:          plot.Axis{Unit: " TB"},
		Marks:      horizontalDisk(),
	}
}

// horizontalAutosizeBoth is drawn at its box's width and height (hp-w,
// hp-h). Only a box whose height CSS sets may report it (app.css
// .box-both).
func horizontalAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	return &plot.Chart{
		ID:         "horizontal-autosize-both",
		Title:      "Disk use, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle:  true,
		Horizontal: true,
		Width:      w,
		Height:     h,
		Y:          plot.Axis{Unit: " TB"},
		Marks:      horizontalDisk(),
	}
}

// ---- Themes -----------------------------------------------------------------

// horizontalThemes draws four grouped series, slots 1 to 4. Nothing here
// picks a color: the page's stylesheet (plot.Stylesheet or
// plot.TraceTheme's CSS) maps the slots, and data-theme on <html> picks
// light or dark.
func horizontalThemes(Frame) *plot.Chart {
	hosts := plot.Categories{"build runners", "web servers", "databases"}
	var marks []plot.Mark
	for i, name := range []string{"cpu", "memory", "disk", "network"} {
		ys := wave("horizontal/"+name, len(hosts), 30+12*float64(i), 20)
		marks = append(marks, plot.Bar{Name: name, X: hosts, Y: ys})
	}
	return &plot.Chart{
		ID:         "horizontal-themes",
		Title:      "Use by kind of host",
		Horizontal: true,
		Y:          plot.Axis{Unit: "%"},
		Marks:      marks,
	}
}
