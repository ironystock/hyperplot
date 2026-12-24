// The bar page: every way hyperplot draws bars, and every mode the
// extension gives them. Bars take Categories only, so their x is always a
// band axis: they can be polled, selected, sized and themed, but not
// brushed or slid (the Gaps below, and the band-axis card). Each card names
// one func of this file, which the page shows beside the chart it returns.
package main

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// barPage registers the bar cards.
var barPage = Page{
	Slug:  "bar",
	Title: "Bar",
	Lede: "Bars over categories: single, grouped, below zero and stacked; " +
		"polled, selected, sized to their box and themed. Always on a band axis.",
	File: "bar.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Single series", Modes: []Mode{Static}, Chart: barSingle,
				Note: "One column per category, with a rounded data end and a square foot on the baseline.",
			},
			{
				Title: "Grouped", Modes: []Mode{Static}, Chart: barGrouped,
				Note: "Several Bar marks over the same categories stand side by side, 2 px apart.",
			},
			{
				Title: "Negative values", Modes: []Mode{Static}, Chart: barNegative,
				Note: "Bars below zero grow down from the baseline, their rounded end pointing down.",
			},
			{
				Title: "Stacked, with negatives", Modes: []Mode{Static}, Chart: barStacked,
				Note: "Chart.Stack: positive values stack up from zero and negative values down; only the outermost segment of each stack is rounded.",
			},
			{
				Title: "Long category names", Modes: []Mode{Static}, Chart: barLongNames,
				Note: "Names longer than their band are shortened with an ellipsis so every band keeps a label; the tooltip and the table carry them whole.",
			},
		}},
		{Title: "Band axis", Cards: []Card{
			{
				Title: "Bars sit on a band axis: no brush, no slide", Modes: []Mode{Static}, Chart: barBandAxis,
				Note: `A Bar's x is Categories, which the chart writes as data-hp-x="band". The extension brushes and slides only a time or linear x (spec/spec.md §6.6, §6.8.3 rule 1), so no bar chart here can be brushed or slid. Polled bars change in place instead.`,
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: barPoll,
				Note: "Polls every 2 s. The data moves every 10 s, so most polls are a bodiless 304; a new bucket morphs each bar's height in place (a CSS transition where the browser animates d).",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: barSelect, Detail: barSelectPanel,
				Note: "Click a bar for that service's errors of that class by hour, or focus the chart, move with the arrow keys and press Enter for both classes.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: barAutosize,
				Note: "Resize the window: the bars are drawn again at the box's width. Wide, every month is named in full; narrower, each name is shortened to its band; narrower still, only every second or third is kept.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: barAutosizeBoth,
				Note:  "The box's height comes from CSS, so the chart takes both its width and height.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: barThemes,
				Note: "Four series, slots 1 to 4: the stylesheet and data-theme pick every color.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "No slide: bars sit on a band axis. A Bar's x is Categories, drawn " +
			`with data-hp-x="band", and the client slides only a time or ` +
			"linear x (spec/spec.md §6.8.3, rule 1). Polled bars still morph; " +
			"the histogram page slides bars over time buckets."},
		{Brush, "No brush: bars sit on a band axis. The client brushes only a chart " +
			"whose x is time or linear (spec/spec.md §6.6). The histogram page " +
			"brushes bars over a number axis."},
	},
}

// ---- Static -----------------------------------------------------------------

// barSingle draws one column per category. Bars always start at zero, so
// the y domain includes it without Axis.Zero.
func barSingle(Frame) *plot.Chart {
	components := plot.Categories{"parser", "renderer", "client", "docs", "build"}
	open := []float64{14, 23, 9, 31, 6}
	return &plot.Chart{
		ID:    "bar-single",
		Title: "Open issues by component",
		Y:     plot.Axis{Unit: " issues"},
		Marks: []plot.Mark{
			plot.Bar{Name: "open issues", X: components, Y: open},
		},
	}
}

// barGrouped draws three Bar marks over the same categories. Without
// Chart.Stack they are grouped: one bar per series in each band.
func barGrouped(Frame) *plot.Chart {
	regions := plot.Categories{"us-east", "us-west", "eu-west", "ap-south"}
	return &plot.Chart{
		ID:    "bar-grouped",
		Title: "Requests by region and year, millions",
		Y:     plot.Axis{Unit: " M"},
		Marks: []plot.Mark{
			plot.Bar{Name: "2024", X: regions, Y: []float64{42, 31, 27, 12}},
			plot.Bar{Name: "2025", X: regions, Y: []float64{51, 36, 33, 19}},
			plot.Bar{Name: "2026", X: regions, Y: []float64{58, 38, 41, 29}},
		},
	}
}

// barNegative draws changes, some below zero. The baseline is drawn at
// zero, and a negative bar's rounded end points down.
func barNegative(Frame) *plot.Chart {
	countries := plot.Categories{"Brazil", "Canada", "France", "India", "Japan", "Peru"}
	change := []float64{12.4, -3.1, 5.6, 18.9, -8.2, -1.4}
	return &plot.Chart{
		ID:    "bar-negative",
		Title: "Change in weekly active users by country",
		Y:     plot.Axis{Label: "%", Unit: "%"},
		Marks: []plot.Mark{
			plot.Bar{Name: "change", X: countries, Y: change},
		},
	}
}

// barStacked stacks money in and money out. Chart.Stack stacks the
// positive values of each quarter up from zero and the negative values
// down, in mark order.
func barStacked(Frame) *plot.Chart {
	quarters := plot.Categories{"Q1", "Q2", "Q3", "Q4"}
	return &plot.Chart{
		ID:    "bar-stacked",
		Title: "Cash flow by quarter, thousands of dollars",
		Stack: true,
		Y:     plot.Axis{Label: "$k", Unit: "k"},
		Marks: []plot.Mark{
			plot.Bar{Name: "sales", X: quarters, Y: []float64{120, 135, 128, 160}},
			plot.Bar{Name: "services", X: quarters, Y: []float64{40, 38, 52, 61}},
			plot.Bar{Name: "payroll", X: quarters, Y: []float64{-95, -98, -104, -110}},
			plot.Bar{Name: "hosting", X: quarters, Y: []float64{-22, -25, -24, -30}},
		},
	}
}

// barLongNames has categories wider than their bands. Rather than drop
// every other label, hyperplot shortens each one to its band, so no long
// name hides its neighbors; tooltips and the table use the whole name.
func barLongNames(Frame) *plot.Chart {
	queues := plot.Categories{
		"Billing and invoices",
		"Account access and passwords",
		"Integrations and the public API",
		"Data exports and reports",
		"Mobile apps on iOS and Android",
		"Everything else",
	}
	wait := []float64{3.5, 1.2, 6.8, 4.1, 2.6, 5.3}
	return &plot.Chart{
		ID:    "bar-long-names",
		Title: "Median time to first response by support queue",
		Y:     plot.Axis{Label: "hours", Unit: " h"},
		Marks: []plot.Mark{
			plot.Bar{Name: "first response", X: queues, Y: wait},
		},
	}
}

// ---- Band axis --------------------------------------------------------------

// barBandAxis is an ordinary bar chart, here for what it cannot do. Its x
// is a band scale over the weekdays (data-hp-x="band"): there is no
// continuous range to brush, and no window to slide.
func barBandAxis(Frame) *plot.Chart {
	days := plot.Categories{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	deploys := []float64{18, 24, 21, 26, 11, 2, 1}
	return &plot.Chart{
		ID:    "bar-band-axis",
		Title: "Deploys by weekday",
		Y:     plot.Axis{Unit: " deploys"},
		Marks: []plot.Mark{
			plot.Bar{Name: "deploys", X: days, Y: deploys},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// barQueues are the categories of barPoll.
var barQueues = plot.Categories{"email", "exports", "thumbnails", "webhooks", "billing"}

// barPoll is the jobs in each queue, stacked, in 10-second buckets. A
// poll within one bucket draws the same bytes, so it gets the same tag
// (hx.Tag) and hx.CheckPTag answers it with a bodiless 304. The bars keep
// their ids across buckets, so the morph changes their heights in place.
func barPoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	at := plot.Times{f.Now.Truncate(step)}
	running := make([]float64, len(barQueues))
	waiting := make([]float64, len(barQueues))
	for i, q := range barQueues {
		running[i] = liveWave(q+"/running", at, step, 15, 10)[0]
		waiting[i] = liveWave(q+"/waiting", at, step, 35, 30)[0]
	}
	return &plot.Chart{
		ID:      "bar-poll",
		Title:   "Jobs by queue at " + at[0].In(f.Loc).Format("3:04:05 PM"),
		Animate: true, // CSS transitions carry the height changes
		Stack:   true,
		Height:  280,
		Y:       plot.Axis{Unit: " jobs", Domain: [2]float64{0, 100}}, // holds still
		Marks: []plot.Mark{
			plot.Bar{Name: "running", X: barQueues, Y: running},
			plot.Bar{Name: "waiting", X: barQueues, Y: waiting},
		},
	}
}

// ---- Interactive ------------------------------------------------------------

// barServices and barClasses are the categories and series of barSelect.
// One service has an "&" in its name: hp-x carries it back as it is.
var (
	barServices = plot.Categories{"search", "cart", "checkout", "accounts & login", "admin"}
	barClasses  = []string{"4xx", "5xx"}
)

// barErrors returns a service's errors of one class in each hour of the
// day. barSelect draws their sums, and barSelectPanel the hours.
func barErrors(service, class string) []float64 {
	ys := make([]float64, 24)
	for h := range ys {
		ys[h] = math.Round(40 * noise(service+"/"+class, int64(h)))
	}
	return ys
}

// barSelect is a day's errors by service, grouped by class. A select
// sends the band's category as hp-x and, for a click on a bar, that bar's
// series as hp-series.
func barSelect(Frame) *plot.Chart {
	var marks []plot.Mark
	for _, class := range barClasses {
		totals := make([]float64, len(barServices))
		for i, s := range barServices {
			for _, v := range barErrors(s, class) {
				totals[i] += v
			}
		}
		marks = append(marks, plot.Bar{Name: class, X: barServices, Y: totals})
	}
	return &plot.Chart{
		ID:    "bar-select",
		Title: "Errors by service, today",
		Y:     plot.Axis{Unit: " errors"},
		Marks: marks,
	}
}

// barSelectPanel draws the selected service's errors by hour, for the
// clicked class or both. hp-x and hp-series come from the browser, so
// both are matched against the chart's own categories and names; anything
// else is no selection (spec/spec.md §5.2).
func barSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	if !slices.Contains(barServices, sel.X) {
		return nil
	}
	shown, title := barClasses, "Errors"
	if slices.Contains(barClasses, sel.Series) {
		shown, title = []string{sel.Series}, sel.Series+" errors" // Enter sends none
	}
	var marks []plot.Mark
	for slot, class := range barClasses {
		if !slices.Contains(shown, class) {
			continue
		}
		ys := barErrors(sel.X, class)
		// Slot keeps each class's color from the bar chart.
		line := plot.Line{Name: class, Slot: slot + 1, X: hours(24), Y: ys}
		marks = append(marks, line)
	}
	return &plot.Chart{
		ID:     "bar-select-panel",
		Title:  title + " per hour, " + sel.X,
		Height: 240,
		Y:      plot.Axis{Unit: " errors", Zero: true},
		Marks:  marks,
	}
}

// ---- Sized ------------------------------------------------------------------

// barMonths are the categories of the sized cards.
var barMonths = plot.Categories{
	"January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December",
}

// barAutosize is drawn at its box's width (hp-w), at a fixed height. The
// month names fit as they can: whole, shortened to their bands, or
// thinned to every k-th band, never both shortened and thinned.
func barAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:        "bar-autosize", // stable, so a resize morphs it in place
		Title:     "Builds per month, drawn " + px(w) + " px wide",
		ShowTitle: true,
		Width:     w,
		Height:    260,
		Y:         plot.Axis{Unit: " builds"},
		Marks: []plot.Mark{
			plot.Bar{Name: "builds", X: barMonths, Y: wave("builds", 12, 900, 500)},
		},
	}
}

// barAutosizeBoth is drawn at its box's width and height (hp-w, hp-h).
// Only a box whose height CSS sets may report it (app.css .box-both).
func barAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	return &plot.Chart{
		ID:        "bar-autosize-both",
		Title:     "Builds per month, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Y:         plot.Axis{Unit: " builds"},
		Marks: []plot.Mark{
			plot.Bar{Name: "builds", X: barMonths, Y: wave("builds", 12, 900, 500)},
		},
	}
}

// ---- Themes -----------------------------------------------------------------

// barThemes draws four grouped series, slots 1 to 4. Nothing here picks
// a color: the page's stylesheet (plot.Stylesheet or plot.TraceTheme's
// CSS) maps the slots, and data-theme on <html> picks light or dark.
func barThemes(Frame) *plot.Chart {
	days := plot.Categories{"Mon", "Tue", "Wed", "Thu", "Fri"}
	var marks []plot.Mark
	for i, name := range []string{"api", "web", "worker", "cron"} {
		ys := wave(name, len(days), 20+15*float64(i), 12)
		marks = append(marks, plot.Bar{Name: name, X: days, Y: ys})
	}
	return &plot.Chart{
		ID:    "bar-themes",
		Title: "CPU by service and weekday",
		Y:     plot.Axis{Unit: "%"},
		Marks: marks,
	}
}
