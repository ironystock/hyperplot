// The pie page: the parts of a whole as slices of a circle, in every mode
// the extension gives them. A Pie has no axes: the pointer reads the slice
// under it (hover mode el, spec/spec.md §3.5.1), and it can be polled,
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

// piePage registers the pie cards.
var piePage = Page{
	Slug:  "pie",
	Title: "Pie",
	Lede: "The parts of a whole: pies and donuts, every slice labeled, the " +
		"smallest parts folded into one; polled, selected, sized to their box " +
		"and themed. For totals, or more than about five parts, use bars.",
	File: "pie.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Shares of a whole", Modes: []Mode{Static}, Chart: pieShares,
				Note: "Slices run clockwise from 12 o'clock in the data's order, each labeled with its share. The pointer reads the slice under it; the table adds the total.",
			},
			{
				Title: "Donut", Modes: []Mode{Static}, Chart: pieDonut,
				Note: "Hole cuts out the middle, as a fraction of the radius. Three slices at most may go without labels (NoLabels), since the legend's colors then tell them apart.",
			},
			{
				Title: "Many parts, folded", Modes: []Mode{Static}, Chart: pieFold,
				Note: "Eleven languages: Fold keeps the five largest and sums the rest into Other, which is drawn last and in neutral ink. A pie of more than six slices is an error.",
			},
			{
				Title: "Crowded labels", Modes: []Mode{Static}, Chart: pieLabels,
				Note: "Thin slices side by side leave no room for labels at the rim, so every label moves into a column with a leader line. None is dropped.",
			},
			{
				Title: "Nothing, and no data", Modes: []Mode{Static}, Chart: pieMissing,
				Note: "Retail is 0: no slice, but a label, a legend entry and a row; the arrow keys reach it, and so does the pointer, just outside the rim at its place. Field has no data (NaN): its row says so, and the shares leave it out.",
			},
			{
				Title: "Nothing to draw", Modes: []Mode{Static}, Chart: pieNoData,
				Note: "Every size is missing. The chart still renders, an empty ring with \"No data\": data never makes a chart fail.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: piePoll,
				Note: "Polls every 2 s. The data moves every 10 s, so most polls are a bodiless 304. The order is fixed, so each slice keeps its place and color; slices change at once, since a CSS transition would pull their arcs off the circle.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: pieSelect, Detail: pieSelectPanel,
				Note: "Click a slice for its months, or focus the chart, move with the arrow keys and press Enter. Each panel's bars add up to the slice that was clicked.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: pieAutosize,
				Note: "Resize the window: the pie is drawn again at the box's width. It keeps its size until its labels need the room.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: pieAutosizeBoth,
				Note:  "The box's height comes from CSS, so the chart takes both its width and height.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: pieThemes,
				Note: "The stylesheet and data-theme pick the slices' colors, the neutral ink of Other and the surface color that parts the slices.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "No slide: a pie has no x axis. The client slides a chart whose x " +
			"is time or linear (spec/spec.md §6.8.3, rule 1). A polled pie still " +
			"morphs; the line page slides a chart over SSE."},
		{Brush, "No brush: a pie has no x axis. The client brushes only a chart " +
			"whose x is time or linear (spec/spec.md §6.6). The line, area and " +
			"scatter pages brush to zoom."},
	},
}

// ---- Static -----------------------------------------------------------------

// pieShares is spending by team, largest first. The sizes are in any
// unit: the chart works out the shares.
func pieShares(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "pie-shares",
		Title: "Cloud spend by service",
		Y:     plot.Axis{Unit: "k"},
		Marks: []plot.Mark{
			plot.Pie{
				Name: "Spend",
				X:    plot.Categories{"Compute", "Storage", "Network", "Support"},
				Y:    []float64{450, 280, 170, 100},
			},
		},
	}
}

// pieDonut has three slices, few enough to go without labels: the legend
// names them.
func pieDonut(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "pie-donut",
		Title: "Seats by plan",
		Marks: []plot.Mark{
			plot.Pie{
				Name:     "Seats",
				X:        plot.Categories{"Team", "Business", "Enterprise"},
				Y:        []float64{1240, 860, 410},
				Hole:     0.6,
				NoLabels: true,
			},
		},
	}
}

// pieFold has eleven parts, more than a pie can tell apart. Fold keeps
// the five largest, in their order, and sums the rest into "Other"; the
// same name in Pie.Other draws that slice last, in neutral ink.
func pieFold(Frame) *plot.Chart {
	langs := plot.Categories{
		"Go", "TypeScript", "Python", "SQL", "CSS", "Shell",
		"HTML", "YAML", "Lua", "Make", "Nix",
	}
	lines := []float64{412, 268, 143, 88, 61, 24, 19, 12, 8, 5, 3}
	x, y := plot.Fold(langs, lines, 5, "Other")
	return &plot.Chart{
		ID:    "pie-fold",
		Title: "Lines of code by language, thousands",
		Y:     plot.Axis{Unit: "k"},
		Marks: []plot.Mark{
			plot.Pie{Name: "Lines", X: x, Y: y, Other: "Other"},
		},
	}
}

// pieLabels has one large slice and five thin ones, which would write
// their labels over each other at the rim.
func pieLabels(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "pie-labels",
		Title: "Requests by status",
		Marks: []plot.Mark{
			plot.Pie{
				Name: "Requests",
				X: plot.Categories{
					"200 OK", "304 Not Modified", "404 Not Found",
					"429 Too Many Requests", "500 Error", "503 Unavailable",
				},
				Y:    []float64{94210, 1830, 1210, 640, 410, 260},
				Hole: 0.5,
			},
		},
	}
}

// pieMissing has a size of 0 and a missing one (NaN). Both keep their
// row, their color and their legend entry.
func pieMissing(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "pie-missing",
		Title: "Orders by channel",
		Marks: []plot.Mark{
			plot.Pie{
				Name: "Orders",
				X:    plot.Categories{"Web", "Retail", "Partner", "Field"},
				Y:    []float64{640, 0, 210, math.NaN()},
			},
		},
	}
}

// pieNoData has categories but no sizes yet.
func pieNoData(Frame) *plot.Chart {
	nan := math.NaN()
	return &plot.Chart{
		ID:    "pie-no-data",
		Title: "Orders by channel, before the first order",
		Marks: []plot.Mark{
			plot.Pie{
				Name: "Orders",
				X:    plot.Categories{"Web", "Retail", "Partner"},
				Y:    []float64{nan, nan, nan},
				Hole: 0.6,
			},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// pieRegions are the slices of piePoll, in the order they are drawn: a
// live pie is sorted once, not on every frame.
var pieRegions = plot.Categories{"us-east", "eu-west", "ap-south", "sa-east", "Other"}

// piePoll is traffic by region in 10-second buckets. A poll within one
// bucket draws the same bytes, so it gets the same tag (hx.Tag) and
// hx.CheckPTag answers it with a bodiless 304.
func piePoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	at := plot.Times{f.Now.Truncate(step)}
	ys := make([]float64, len(pieRegions))
	for i, base := range []float64{420, 300, 180, 90, 60} {
		ys[i] = math.Round(liveWave("pie/"+pieRegions[i], at, step, base, base/3)[0])
	}
	return &plot.Chart{
		ID:     "pie-poll",
		Title:  "Requests per second at " + at[0].In(f.Loc).Format("3:04:05 PM"),
		Height: 280,
		Y:      plot.Axis{Unit: "/s"},
		Marks: []plot.Mark{
			plot.Pie{
				Name: "Requests", X: pieRegions, Y: ys,
				Other: "Other", Hole: 0.55,
			},
		},
	}
}

// ---- Interactive ------------------------------------------------------------

// pieTeams are the slices of pieSelect.
var pieTeams = plot.Categories{"Platform", "Product", "Data", "Security"}

// pieMonths returns a team's hours in each month of the quarter.
// pieSelect draws their sums, and pieSelectPanel the months.
func pieMonths(team string) []float64 {
	base := map[string]float64{"Platform": 300, "Product": 220, "Data": 120, "Security": 70}[team]
	hours := make([]float64, 3)
	for i := range hours {
		hours[i] = math.Round(base * (0.8 + 0.4*noise("hours/"+team, int64(i))))
	}
	return hours
}

// pieSelect is the quarter's hours by team. A select sends the slice's
// category as hp-x, and as hp-series too.
func pieSelect(Frame) *plot.Chart {
	hours := make([]float64, len(pieTeams))
	for i, team := range pieTeams {
		for _, h := range pieMonths(team) {
			hours[i] += h
		}
	}
	return &plot.Chart{
		ID:    "pie-select",
		Title: "Hours by team, this quarter",
		Y:     plot.Axis{Unit: " h"},
		Marks: []plot.Mark{
			plot.Pie{Name: "Hours", X: pieTeams, Y: hours},
		},
	}
}

// pieSelectPanel draws the selected team by month. hp-x comes from the
// browser, so it is matched against the chart's own slices; anything else
// is no selection (spec/spec.md §5.2).
func pieSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	if !slices.Contains(pieTeams, sel.X) {
		return nil
	}
	return &plot.Chart{
		ID:     "pie-select-panel",
		Title:  sel.X + " hours by month",
		Height: 240,
		Y:      plot.Axis{Unit: " h"},
		Marks: []plot.Mark{
			plot.Bar{
				Name: sel.X,
				X:    plot.Categories{"January", "February", "March"},
				Y:    pieMonths(sel.X),
				Slot: slices.Index(pieTeams, sel.X) + 1, // the slice's color
			},
		},
	}
}

// ---- Sized ------------------------------------------------------------------

// pieDisk are the slices and sizes of the sized cards.
func pieDisk() plot.Pie {
	return plot.Pie{
		Name:  "Used",
		X:     plot.Categories{"Databases", "Object storage", "Backups", "Logs", "Free"},
		Y:     []float64{3.4, 2.6, 1.9, 0.8, 1.3},
		Other: "Free", // neutral: nothing uses it
		Hole:  0.5,
	}
}

// pieAutosize is drawn at its box's width (hp-w), at a fixed height.
func pieAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:        "pie-autosize", // stable, so a resize morphs it in place
		Title:     "Disk use, drawn " + px(w) + " px wide",
		ShowTitle: true,
		Width:     w,
		Height:    260,
		Y:         plot.Axis{Unit: " TB"},
		Marks:     []plot.Mark{pieDisk()},
	}
}

// pieAutosizeBoth is drawn at its box's width and height (hp-w, hp-h). A
// chart too short for its labels is an error, so the height it accepts has
// a floor.
func pieAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), max(cmp.Or(f.Height, 300), 120)
	return &plot.Chart{
		ID:        "pie-autosize-both",
		Title:     "Disk use, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Y:         plot.Axis{Unit: " TB"},
		Marks:     []plot.Mark{pieDisk()},
	}
}

// ---- Themes -----------------------------------------------------------------

// pieThemes has a full ring: five colored slices and Other. Nothing here
// picks a color: the page's stylesheet (plot.Stylesheet or
// plot.TraceTheme's CSS) maps the slots and the neutral ink, and
// data-theme on <html> picks light or dark.
func pieThemes(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "pie-themes",
		Title: "Tickets by area",
		Marks: []plot.Mark{
			plot.Pie{
				Name: "Tickets",
				X: plot.Categories{
					"Billing", "Sign-in", "Exports", "Search", "Mobile", "Other",
				},
				Y:     []float64{34, 27, 19, 15, 11, 14},
				Other: "Other",
			},
		},
	}
}
