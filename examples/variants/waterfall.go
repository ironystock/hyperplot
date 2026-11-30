// The waterfall page: running totals drawn as floating bars, in every
// mode the extension gives them. A Waterfall's x is Categories, so like
// bars it sits on a band axis: it can be polled, selected, sized and
// themed, but not brushed or slid (the Gaps below). Each card names one
// func of this file, which the page shows beside the chart it returns.
package main

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// waterfallPage registers the waterfall cards.
var waterfallPage = Page{
	Slug:  "waterfall",
	Title: "Waterfall",
	Lede: "Running totals as floating bars: openings, rises, falls, skipped steps " +
		"and subtotals; polled, selected, sized to their box and themed. Always on " +
		"a band axis.",
	File: "waterfall.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Cash flow", Modes: []Mode{Static}, Chart: waterfallCashFlow,
				Note: "Each step's bar spans from the total before it to the total after it: rises hollow, falls filled, totals from zero in neutral ink. Thin links carry the running total from step to step.",
			},
			{
				Title: "A skipped step", Modes: []Mode{Static}, Chart: waterfallSkipped,
				Note: "A missing change (NaN) draws nothing and reads as no data in the tooltip and the table; the running total carries over, so the link spans the empty band.",
			},
			{
				Title: "Subtotals", Modes: []Mode{Static}, Chart: waterfallSubtotals,
				Note: "A total step with no number is a subtotal: it stands on zero at the running total. The table gives each step a Change and a Total column; a total step's Change is empty.",
			},
			{
				Title: "Below zero", Modes: []Mode{Static}, Chart: waterfallBelowZero,
				Note: "The running total falls through zero and climbs back: bars cross the baseline, and the y axis takes in zero and every running total.",
			},
			{
				Title: "Legend and a target", Modes: []Mode{Static}, Chart: waterfallLegend,
				Note: "Legend: LegendShow explains the encoding with three keys (Increase, Decrease, Total). A RuleY is the one other mark a waterfall shares its chart with.",
			},
			{
				Title: "Nothing to draw", Modes: []Mode{Static}, Chart: waterfallNoData,
				Note: "Every change is missing. The chart still renders, with \"No data\" in the plot: data never makes a chart fail.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: waterfallPoll,
				Note: "Polls every 2 s. The ledger moves every 10 s, so most polls are a bodiless 304; a new bucket morphs each step in place, under the same ids.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: waterfallSelect, Detail: waterfallSelectPanel,
				Note: "Click a step for its quarters, or focus the chart, move with the arrow keys and press Enter. Each panel's bars add up to the step that was clicked.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: waterfallAutosize,
				Note: "Resize the window: the steps are drawn again at the box's width. Narrower, the month names are shortened to their bands, then thinned.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: waterfallAutosizeBoth,
				Note:  "The box's height comes from CSS, so the chart takes both its width and height.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: waterfallThemes,
				Note: "Direction reads without hue: hollow against filled. The stylesheet and data-theme pick the series color, the neutral totals and the surface inside each hollow bar.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "No slide: waterfalls sit on a band axis. A Waterfall's x is " +
			`Categories, drawn with data-hp-x="band", and the client slides only ` +
			"a time or linear x (spec/spec.md §6.8.3, rule 1). A polled waterfall " +
			"still morphs; the line page slides a chart over SSE."},
		{Brush, "No brush: waterfalls sit on a band axis. The client brushes only " +
			"a chart whose x is time or linear (spec/spec.md §6.6). The line, area " +
			"and scatter pages brush to zoom."},
	},
}

// ---- Static -----------------------------------------------------------------

// waterfallCashFlow starts from an opening balance, adds money in and
// takes money out, and ends on the closing balance. A total step with a
// number (Opening) is a balance; one with NaN (Closing) is a subtotal of
// everything before it.
func waterfallCashFlow(Frame) *plot.Chart {
	steps := plot.Categories{
		"Opening", "Sales", "Services", "Payroll", "Hosting", "Closing",
	}
	change := []float64{140, 95, 35, -110, -40, math.NaN()}
	return &plot.Chart{
		ID:    "waterfall-cash-flow",
		Title: "Cash flow this quarter, thousands of dollars",
		Y:     plot.Axis{Label: "$k", Unit: "k"},
		Marks: []plot.Mark{
			plot.Waterfall{
				Name: "cash", X: steps, Y: change,
				Totals: []bool{true, false, false, false, false, true},
			},
		},
	}
}

// waterfallSkipped has a step with no change: nothing came in from
// grants this quarter. The step keeps its band but draws no bar.
func waterfallSkipped(Frame) *plot.Chart {
	steps := plot.Categories{"Opening", "Sales", "Grants", "Payroll", "Closing"}
	change := []float64{140, 95, math.NaN(), -110, math.NaN()} // Grants: no data
	return &plot.Chart{
		ID:    "waterfall-skipped",
		Title: "Cash flow, no grants this quarter",
		Y:     plot.Axis{Label: "$k", Unit: "k"},
		Marks: []plot.Mark{
			plot.Waterfall{
				Name: "cash", X: steps, Y: change,
				Totals: []bool{true, false, false, false, true},
			},
		},
	}
}

// waterfallSubtotals walks revenue down to net profit, with a subtotal
// after each group of costs. Revenue is a total step with a number;
// the profits are total steps without one.
func waterfallSubtotals(Frame) *plot.Chart {
	steps := plot.Categories{
		"Revenue", "Cost of sales", "Gross profit",
		"Salaries", "Marketing", "Operating profit",
		"Interest", "Tax", "Net profit",
	}
	nan := math.NaN()
	change := []float64{480, -190, nan, -120, -45, nan, -12, -28, nan}
	totals := []bool{true, false, true, false, false, true, false, false, true}
	return &plot.Chart{
		ID:    "waterfall-subtotals",
		Title: "Revenue to net profit, thousands of dollars",
		Y:     plot.Axis{Label: "$k", Unit: "k"},
		Marks: []plot.Mark{
			plot.Waterfall{Name: "profit", X: steps, Y: change, Totals: totals},
		},
	}
}

// waterfallBelowZero follows a project's hours against its budget. The
// running total starts in credit, falls below zero and recovers, so
// some bars straddle the baseline.
func waterfallBelowZero(Frame) *plot.Chart {
	steps := plot.Categories{
		"Budget", "Design", "Build", "Test", "Rework", "Credit", "Now",
	}
	change := []float64{40, -25, -50, -15, -10, 70, math.NaN()}
	return &plot.Chart{
		ID:    "waterfall-below-zero",
		Title: "Hours left in the budget",
		Y:     plot.Axis{Unit: " h"},
		Marks: []plot.Mark{
			plot.Waterfall{
				Name: "hours", X: steps, Y: change,
				Totals: []bool{true, false, false, false, false, false, true},
			},
		},
	}
}

// waterfallLegend shows the legend, which a waterfall hides by default:
// its keys explain the three encodings rather than name series. The
// RuleY marks a target; a waterfall shares its chart only with
// annotations.
func waterfallLegend(Frame) *plot.Chart {
	steps := plot.Categories{
		"2025", "New customers", "Upsell", "Churn", "Discounts", "2026",
	}
	change := []float64{820, 260, 90, -140, -60, math.NaN()}
	return &plot.Chart{
		ID:     "waterfall-legend",
		Title:  "Annual recurring revenue, thousands of dollars",
		Legend: plot.LegendShow,
		Y:      plot.Axis{Label: "$k", Unit: "k"},
		Marks: []plot.Mark{
			plot.Waterfall{
				Name: "ARR", X: steps, Y: change,
				Totals: []bool{true, false, false, false, false, true},
			},
			plot.RuleY{Y: 1000, Label: "target 1,000k"},
		},
	}
}

// waterfallNoData has steps but no changes yet: every Y is NaN, and
// no step is a total. A waterfall with nothing to draw renders "No
// data", as any chart does.
func waterfallNoData(Frame) *plot.Chart {
	steps := plot.Categories{"Opening", "In", "Out", "Closing"}
	nan := math.NaN()
	return &plot.Chart{
		ID:    "waterfall-no-data",
		Title: "Cash flow, nothing booked yet",
		Y:     plot.Axis{Unit: "k"},
		Marks: []plot.Mark{
			plot.Waterfall{Name: "cash", X: steps, Y: []float64{nan, nan, nan, nan}},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// waterfallLedger are the steps of waterfallPoll.
var waterfallLedger = plot.Categories{
	"Opening", "Card sales", "Transfers", "Refunds", "Fees", "Payouts", "Now",
}

// waterfallPoll is the day's ledger in 10-second buckets. A poll within
// one bucket draws the same bytes, so it gets the same tag (hx.Tag) and
// hx.CheckPTag answers it with a bodiless 304. Each step keeps its id and
// its direction across buckets, so the morph moves the bars in place.
func waterfallPoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	at := plot.Times{f.Now.Truncate(step)}
	in := func(name string, base, amp float64) float64 {
		return liveWave(name, at, step, base, amp)[0]
	}
	change := []float64{
		in("opening", 100, 20),
		in("card sales", 40, 15), in("transfers", 20, 10),
		-in("refunds", 10, 6), -in("fees", 5, 4), -in("payouts", 40, 20),
		math.NaN(), // Now: the running total
	}
	return &plot.Chart{
		ID:      "waterfall-poll",
		Title:   "Cash at " + at[0].In(f.Loc).Format("3:04:05 PM"),
		Animate: true, // CSS transitions carry the moves
		Height:  280,
		Y:       plot.Axis{Unit: "k", Domain: [2]float64{0, 250}}, // holds still
		Marks: []plot.Mark{
			plot.Waterfall{
				Name: "cash", X: waterfallLedger, Y: change,
				Totals: []bool{true, false, false, false, false, false, true},
			},
		},
	}
}

// ---- Interactive ------------------------------------------------------------

// waterfallBridge are the steps of waterfallSelect: last year's revenue,
// what changed it, and this year's.
var waterfallBridge = plot.Categories{"2025", "Price", "Volume", "Mix", "Churn", "2026"}

// waterfallQuarters returns a step's amount in each quarter: revenue for
// the two years, the change for the others. waterfallSelect draws their
// sums, and waterfallSelectPanel the quarters.
func waterfallQuarters(step string) []float64 {
	q := make([]float64, 4)
	for i := range q {
		n := noise("bridge/"+step, int64(i))
		switch step {
		case "2025":
			q[i] = math.Round(200 + 60*n)
		case "Price":
			q[i] = math.Round(5 + 10*n)
		case "Volume":
			q[i] = math.Round(10 + 20*n)
		case "Mix":
			q[i] = -math.Round(2 + 8*n)
		case "Churn":
			q[i] = -math.Round(8 + 12*n)
		case "2026": // 2025 plus every change
			for _, s := range waterfallBridge[:5] {
				q[i] += waterfallQuarters(s)[i]
			}
		}
	}
	return q
}

// waterfallSelect is the revenue bridge from 2025 to 2026. A select sends
// the step as hp-x and, for a click on a bar, the series as hp-series.
func waterfallSelect(Frame) *plot.Chart {
	change := make([]float64, len(waterfallBridge))
	for i, s := range waterfallBridge[:5] {
		for _, v := range waterfallQuarters(s) {
			change[i] += v
		}
	}
	change[5] = math.NaN() // 2026: the running total
	return &plot.Chart{
		ID:    "waterfall-select",
		Title: "Revenue, 2025 to 2026, thousands of dollars",
		Y:     plot.Axis{Label: "$k", Unit: "k"},
		Marks: []plot.Mark{
			plot.Waterfall{
				Name: "revenue", X: waterfallBridge, Y: change,
				Totals: []bool{true, false, false, false, false, true},
			},
		},
	}
}

// waterfallSelectPanel draws the selected step by quarter. hp-x comes
// from the browser, so it is matched against the chart's own steps;
// anything else is no selection (spec/spec.md §5.2).
func waterfallSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	if !slices.Contains(waterfallBridge, sel.X) {
		return nil
	}
	quarters := plot.Categories{"Q1", "Q2", "Q3", "Q4"}
	return &plot.Chart{
		ID:     "waterfall-select-panel",
		Title:  sel.X + " by quarter, thousands of dollars",
		Height: 240,
		Y:      plot.Axis{Unit: "k"},
		Marks: []plot.Mark{
			plot.Bar{Name: sel.X, X: quarters, Y: waterfallQuarters(sel.X)},
		},
	}
}

// ---- Sized ------------------------------------------------------------------

// waterfallMonths are the steps of the sized cards: an opening balance,
// twelve months and the closing balance.
var waterfallMonths = plot.Categories{
	"Opening",
	"January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December",
	"Closing",
}

// waterfallNet returns the opening balance, each month's net cash and
// NaN for the closing subtotal, in whole thousands.
func waterfallNet() []float64 {
	ys := []float64{120}
	for _, v := range wave("net", 12, 4, 50) {
		ys = append(ys, math.Round(v))
	}
	return append(ys, math.NaN())
}

// waterfallYearEnds marks the opening and closing steps as totals.
var waterfallYearEnds = []bool{
	true, false, false, false, false, false, false,
	false, false, false, false, false, false, true,
}

// waterfallAutosize is drawn at its box's width (hp-w), at a fixed
// height. The month names fit as they can: whole, shortened to their
// bands, or thinned to every k-th band.
func waterfallAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:        "waterfall-autosize", // stable, so a resize morphs it in place
		Title:     "Net cash by month, drawn " + px(w) + " px wide",
		ShowTitle: true,
		Width:     w,
		Height:    260,
		Y:         plot.Axis{Unit: "k"},
		Marks: []plot.Mark{
			plot.Waterfall{
				Name: "cash", X: waterfallMonths, Y: waterfallNet(),
				Totals: waterfallYearEnds,
			},
		},
	}
}

// waterfallAutosizeBoth is drawn at its box's width and height (hp-w,
// hp-h). Only a box whose height CSS sets may report it (app.css
// .box-both).
func waterfallAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	return &plot.Chart{
		ID:        "waterfall-autosize-both",
		Title:     "Net cash by month, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Y:         plot.Axis{Unit: "k"},
		Marks: []plot.Mark{
			plot.Waterfall{
				Name: "cash", X: waterfallMonths, Y: waterfallNet(),
				Totals: waterfallYearEnds,
			},
		},
	}
}

// ---- Themes -----------------------------------------------------------------

// waterfallThemes shows all three encodings and the legend that names
// them. Nothing here picks a color: the page's stylesheet (plot.Stylesheet
// or plot.TraceTheme's CSS) maps the slot and the neutral ink, and
// data-theme on <html> picks light or dark.
func waterfallThemes(Frame) *plot.Chart {
	steps := plot.Categories{"Start", "Mon", "Tue", "Wed", "Thu", "Fri", "End"}
	change := []float64{60, 18, -12, 25, -30, 14, math.NaN()}
	return &plot.Chart{
		ID:     "waterfall-themes",
		Title:  "Open tickets over the week",
		Legend: plot.LegendShow,
		Y:      plot.Axis{Unit: " tickets"},
		Marks: []plot.Mark{
			plot.Waterfall{
				Name: "tickets", X: steps, Y: change,
				Totals: []bool{true, false, false, false, false, false, true},
			},
		},
	}
}
