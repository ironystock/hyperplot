// The funnel page: the stages of a process and how much of each reached
// the next. A Funnel is a horizontal chart with one row per stage and no
// value axis: the pointer reads the row under it (hover mode el,
// spec/spec.md §3.5.1), and it can be polled, selected, sized and themed,
// but not brushed or slid (the Gaps below). Each card names one func of
// this file, which the page shows beside the chart it returns.
package main

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// funnelPage registers the funnel cards.
var funnelPage = Page{
	Slug:  "funnel",
	Title: "Funnel",
	Lede: "The stages of a process, top to bottom, each as wide as its value " +
		"and labeled with the share that came through; polled, selected, sized " +
		"to its box and themed.",
	File: "funnel.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Signups", Modes: []Mode{Static}, Chart: funnelSignup,
				Note: "Beside each bar stand its value and its conversion from the stage before. The tooltip and the table add the share of the first stage. The stages are bars and not a cone, so width alone is the value.",
			},
			{
				Title: "A gap and a rise", Modes: []Mode{Static}, Chart: funnelMissing,
				Note: "Nobody measured Trial (NaN): it keeps its row, without a bar, and Purchase is compared with Install. Renewals pass 100%, since customers of earlier years renew too.",
			},
			{
				Title: "Nothing yet", Modes: []Mode{Static}, Chart: funnelNoData,
				Note: "Every value is 0 before the first visit. The chart still renders, with \"No data\": data never makes a chart fail.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: funnelPoll,
				Note: "Polls every 2 s. The data moves every 10 s, so most polls are a bodiless 304; a new bucket changes the bars' widths in place, under the same ids.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: funnelSelect, Detail: funnelSelectPanel,
				Note: "Click a stage, on its bar or beside it, for its value by device, or focus the chart, move with the arrow keys and press Enter.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: funnelAutosize,
				Note: "Resize the window: the funnel is drawn again at the box's width and keeps the height its stages need. A box too narrow for the values beside the bars goes without them.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: funnelAutosizeBoth,
				Note:  "The box's height comes from CSS, and the stages share it.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: funnelThemes,
				Note: "A funnel is one series: Slot picks its color, and the stylesheet and data-theme draw it.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "No slide: a funnel has no x scale. The client slides a chart whose " +
			"x is time or linear (spec/spec.md §6.8.3, rule 1). A polled funnel " +
			"still morphs; the line page slides a chart over SSE."},
		{Brush, "No brush: a funnel has no x scale. The client brushes only a chart " +
			"whose x is time or linear (spec/spec.md §6.6). The line, histogram " +
			"and scatter pages brush to zoom."},
	},
}

// ---- Static -----------------------------------------------------------------

// funnelSignup is a week of visitors on their way to a paid plan. The
// chart works out the conversions.
func funnelSignup(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "funnel-signup",
		Title: "From visit to paid plan, last week",
		Marks: []plot.Mark{
			plot.Funnel{
				Name: "People",
				X: plot.Categories{
					"Visited the site", "Opened an account",
					"Confirmed the email address",
					"Created a project", "Chose a paid plan",
				},
				Y: []float64{12000, 4800, 3100, 1450, 310},
			},
		},
	}
}

// funnelMissing has a stage without data (NaN) and one larger than the one
// before it. Neither is an error.
func funnelMissing(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "funnel-missing",
		Title: "From install to renewal, this year",
		Marks: []plot.Mark{
			plot.Funnel{
				Name: "Customers",
				X:    plot.Categories{"Install", "Trial", "Purchase", "Renewal"},
				Y:    []float64{8200, math.NaN(), 1900, 2450},
			},
		},
	}
}

// funnelNoData is a funnel before anyone entered it.
func funnelNoData(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "funnel-no-data",
		Title: "Checkout, before the first visit",
		Marks: []plot.Mark{
			plot.Funnel{
				Name: "Shoppers",
				X:    plot.Categories{"Cart", "Address", "Payment", "Order"},
				Y:    []float64{0, 0, 0, 0},
			},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// funnelSteps are the stages of funnelPoll and of the sized cards.
var funnelSteps = plot.Categories{"Cart", "Address", "Payment", "Order"}

// funnelPoll is a shop's checkouts in 10-second buckets. A poll within one
// bucket draws the same bytes, so it gets the same tag (hx.Tag) and
// hx.CheckPTag answers it with a bodiless 304.
func funnelPoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	at := plot.Times{f.Now.Truncate(step)}
	ys := make([]float64, len(funnelSteps))
	left := 1.0 // the share of the shoppers who came this far
	for i, s := range funnelSteps {
		ys[i] = math.Round(800 * left)
		left *= liveWave("funnel/"+s, at, step, 65, 40)[0] / 100
	}
	return &plot.Chart{
		ID:      "funnel-poll",
		Title:   "Checkouts at " + at[0].In(f.Loc).Format("3:04:05 PM"),
		Animate: true, // CSS transitions carry the changes
		Marks: []plot.Mark{
			plot.Funnel{Name: "Shoppers", X: funnelSteps, Y: ys},
		},
	}
}

// ---- Interactive ------------------------------------------------------------

// funnelStages are the stages of funnelSelect, and funnelDevices the bars
// of its panel.
var (
	funnelStages  = plot.Categories{"Landing page", "Sign-up form", "Email & password", "Welcome"}
	funnelDevices = plot.Categories{"Desktop", "Phone", "Tablet"}
)

// funnelByDevice returns how many people reached a stage on each device.
// funnelSelect draws their sums, and funnelSelectPanel the devices.
func funnelByDevice(stage int) []float64 {
	n := make([]float64, len(funnelDevices))
	for i, start := range []float64{5200, 6100, 700} {
		n[i] = start
		for s := range stage {
			n[i] *= 0.35 + 0.4*noise("reach/"+funnelDevices[i], int64(s))
		}
		n[i] = math.Round(n[i])
	}
	return n
}

// funnelSelect is a signup flow over all devices. A select sends the
// stage as hp-x.
func funnelSelect(Frame) *plot.Chart {
	ys := make([]float64, len(funnelStages))
	for i := range ys {
		for _, v := range funnelByDevice(i) {
			ys[i] += v
		}
	}
	return &plot.Chart{
		ID:    "funnel-select",
		Title: "Signups by stage",
		Marks: []plot.Mark{
			plot.Funnel{Name: "People", X: funnelStages, Y: ys},
		},
	}
}

// funnelSelectPanel draws the selected stage by device. hp-x comes from
// the browser, so it is matched against the chart's own stages; anything
// else is no selection (spec/spec.md §5.2).
func funnelSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	stage := slices.Index(funnelStages, sel.X)
	if stage < 0 {
		return nil
	}
	return &plot.Chart{
		ID:         "funnel-select-panel",
		Title:      sel.X + " by device",
		Horizontal: true,
		Marks: []plot.Mark{
			plot.Bar{Name: "People", X: funnelDevices, Y: funnelByDevice(stage)},
		},
	}
}

// ---- Sized ------------------------------------------------------------------

// funnelCheckouts are the values of the sized cards.
var funnelCheckouts = []float64{940, 610, 480, 455}

// funnelAutosize is drawn at its box's width (hp-w). It sets no Height, so
// it keeps the one its stages need at every width.
func funnelAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:        "funnel-autosize", // stable, so a resize morphs it in place
		Title:     "Checkout, drawn " + px(w) + " px wide",
		ShowTitle: true,
		Width:     w,
		Marks: []plot.Mark{
			plot.Funnel{Name: "Shoppers", X: funnelSteps, Y: funnelCheckouts},
		},
	}
}

// funnelAutosizeBoth is drawn at its box's width and height (hp-w, hp-h).
func funnelAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	return &plot.Chart{
		ID:        "funnel-autosize-both",
		Title:     "Checkout, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Marks: []plot.Mark{
			plot.Funnel{Name: "Shoppers", X: funnelSteps, Y: funnelCheckouts},
		},
	}
}

// ---- Themes -----------------------------------------------------------------

// funnelThemes is drawn in slot 3. Nothing here picks a color: the page's
// stylesheet (plot.Stylesheet or plot.TraceTheme's CSS) maps the slot, and
// data-theme on <html> picks light or dark.
func funnelThemes(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "funnel-themes",
		Title: "Job applications",
		Marks: []plot.Mark{
			plot.Funnel{
				Name: "Candidates",
				X: plot.Categories{
					"Applied", "Phone call", "Interviews", "Offer", "Hired",
				},
				Y:    []float64{320, 96, 41, 9, 7},
				Slot: 3,
			},
		},
	}
}
