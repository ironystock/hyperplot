// The units page: small counts as rows of icons, in every mode the
// extension gives them. Units are a horizontal chart with one row per
// category and no value axis: the pointer reads the row under it (hover
// mode el, spec/spec.md §3.5.1), and the chart can be polled, selected,
// sized and themed, but not brushed or slid (the Gaps below). Each card
// names one func of this file, which the page shows beside the chart it
// returns.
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

// unitsPage registers the units cards.
var unitsPage = Page{
	Slug:  "units",
	Title: "Units",
	Lede: "Small counts as rows of icons, one for each thing or for each ten " +
		"or hundred of them: polled, selected, sized to their box and themed. " +
		"For large counts, use bars.",
	File: "units.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "One icon each", Modes: []Mode{Static}, Chart: unitsSeats,
				Note: "37 of the 52 seats in Car 1 are taken. Every icon is a seat, in lines of tens, so they can be counted. The series follow one another in a row. Point at a row for its numbers.",
			},
			{
				Title: "One icon for ten", Modes: []Mode{Static}, Chart: unitsPeople,
				Note: "Per is 10, and the legend says so. Values are drawn as the nearest whole number of icons, and halves round up: 183 people are 18 icons and 45 are 5. The tooltip and the table give 183 and 45.",
			},
			{
				Title: "Zero and missing", Modes: []Mode{Static}, Chart: unitsMissing,
				Note: "Nobody counted Wednesday (NaN), and Thursday had none. Both rows are empty; the tooltip and the table read \"no data\" for one and 0 for the other.",
			},
			{
				Title: "Too many to draw", Modes: []Mode{Static}, Chart: unitsLarge,
				Note: "One icon each would take 48,000, so each stands for the next larger 1, 2 or 5 times a power of ten that fits, and the legend and the description say which. Bars would serve this data better.",
			},
			{
				Title: "Long names", Modes: []Mode{Static}, Chart: unitsNames,
				Note: "Names take at most part of the width and wrap (WrapLabels). The tooltip and the table give every name in full.",
			},
			{
				Title: "Nothing to draw", Modes: []Mode{Static}, Chart: unitsNoData,
				Note: "Every count is missing. The chart still renders, with \"No data\": data never makes a chart fail.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: unitsPoll,
				Note: "Polls every 2 s. The data moves every 10 s, so most polls are a bodiless 304. Icons come and go at once: nothing slides or fades, since half an icon means nothing.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: unitsSelect, Detail: unitsSelectPanel,
				Note: "Click a row for its days, or focus the chart, move with the arrow keys and press Enter. Click on an icon and the panel shows its series alone.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: unitsAutosize,
				Note: "Resize the window: the icons break into more lines and shrink, and when they would get too small to count, each stands for more.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: unitsAutosizeBoth,
				Note:  "The box's height comes from CSS, and the rows share it.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: unitsThemes,
				Note: "Four series in squares. The stylesheet and data-theme color them; the key of what an icon stands for is neutral, since it is the same for all.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "No slide: a unit chart has no x scale. The client slides a chart " +
			"whose x is time or linear (spec/spec.md §6.8.3, rule 1). Polled units " +
			"are drawn again in place; the line page slides a chart over SSE."},
		{Brush, "No brush: a unit chart has no x scale. The client brushes only a " +
			"chart whose x is time or linear (spec/spec.md §6.6). The line, " +
			"histogram and scatter pages brush to zoom."},
	},
}

// ---- Static -----------------------------------------------------------------

// unitsSeats are the seats taken and free in each car of a train.
func unitsSeats(Frame) *plot.Chart {
	cars := plot.Categories{"Car 1", "Car 2", "Car 3"}
	return &plot.Chart{
		ID:    "units-seats",
		Title: "Seats on the 8:15",
		X:     plot.Axis{Label: "Car"}, // heads the table's first column
		Marks: []plot.Mark{
			plot.Units{Name: "Taken", X: cars, Y: []float64{37, 24, 18}},
			plot.Units{Name: "Free", X: cars, Y: []float64{15, 16, 22}},
		},
	}
}

// unitsPeople draws one person for every ten.
func unitsPeople(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "units-people",
		Title: "Visitors by afternoon",
		Y:     plot.Axis{Unit: " people"}, // the legend reads "= 10 people"
		Marks: []plot.Mark{
			plot.Units{
				Name: "Visitors",
				X:    plot.Categories{"Friday", "Saturday", "Sunday", "Monday"},
				Y:    []float64{96, 183, 214, 45},
				Per:  10,
				Icon: plot.IconPerson,
			},
		},
	}
}

// unitsMissing has a day nobody counted (NaN) and one with nothing to
// count. Neither is an error.
func unitsMissing(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "units-missing",
		Title: "Incidents this week",
		Marks: []plot.Mark{
			plot.Units{
				Name: "Incidents",
				X: plot.Categories{
					"Monday", "Tuesday", "Wednesday", "Thursday", "Friday",
				},
				Y:    []float64{3, 7, math.NaN(), 0, 12},
				Icon: plot.IconSquare,
			},
		},
	}
}

// unitsLarge has counts that no chart could draw one by one.
func unitsLarge(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "units-large",
		Title: "Parcels last month",
		Y:     plot.Axis{Unit: " parcels"},
		Marks: []plot.Mark{
			plot.Units{
				Name: "Parcels",
				X:    plot.Categories{"North", "South", "West"},
				Y:    []float64{21400, 17850, 8750},
				Icon: plot.IconSquare,
			},
		},
	}
}

// unitsNames has names too long for the room beside the icons.
func unitsNames(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "units-names",
		Title: "Open positions",
		X:     plot.Axis{WrapLabels: true},
		Marks: []plot.Mark{
			plot.Units{
				Name: "Positions",
				X: plot.Categories{
					"Finance", "Research and product development",
					"Customer support, nights and weekends",
				},
				Y:    []float64{4, 21, 13},
				Icon: plot.IconPerson,
			},
		},
	}
}

// unitsNoData is a count nobody has started.
func unitsNoData(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "units-no-data",
		Title: "Votes, before the count",
		Marks: []plot.Mark{
			plot.Units{
				Name: "Votes",
				X:    plot.Categories{"For", "Against"},
				Y:    []float64{math.NaN(), math.NaN()},
			},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// unitsPoll is the machines of three pools in 10-second buckets. A poll
// within one bucket draws the same bytes, so it gets the same tag (hx.Tag)
// and hx.CheckPTag answers it with a bodiless 304.
func unitsPoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	at := plot.Times{f.Now.Truncate(step)}
	pools := plot.Categories{"Web", "Workers", "Batch"}
	busy, idle := make([]float64, len(pools)), make([]float64, len(pools))
	for i, size := range []float64{40, 24, 16} {
		share := liveWave("units/"+pools[i], at, step, 55, 50)[0] / 100
		busy[i] = math.Round(size * share)
		idle[i] = size - busy[i] // each pool keeps its size
	}
	return &plot.Chart{
		ID:    "units-poll",
		Title: "Machines at " + at[0].In(f.Loc).Format("3:04:05 PM"),
		Marks: []plot.Mark{
			plot.Units{Name: "Busy", X: pools, Y: busy, Icon: plot.IconSquare},
			plot.Units{Name: "Idle", X: pools, Y: idle, Icon: plot.IconSquare},
		},
	}
}

// ---- Interactive ------------------------------------------------------------

// unitsOutcomes and unitsClinics are the series and rows of unitsSelect,
// and unitsDays the bars of its panel.
var (
	unitsOutcomes = []string{"Kept", "Missed"}
	unitsClinics  = plot.Categories{"Eyes", "Skin & allergies", "Teeth"}
	unitsDays     = plot.Categories{"Mon", "Tue", "Wed", "Thu", "Fri"}
)

// unitsByDay returns how many of a clinic's appointments had an outcome on
// each day. unitsSelect draws their sum, and unitsSelectPanel the days.
func unitsByDay(outcome, clinic string) []float64 {
	most := 9.0
	if outcome == "Missed" {
		most = 3
	}
	ys := make([]float64, len(unitsDays))
	for d := range ys {
		ys[d] = math.Round(most * noise(outcome+clinic, int64(d)))
	}
	return ys
}

// unitsSelect is a week of appointments. A select sends the clinic as
// hp-x, and the outcome as hp-series when the click was on an icon.
func unitsSelect(Frame) *plot.Chart {
	c := &plot.Chart{
		ID:    "units-select",
		Title: "Appointments this week",
	}
	for _, outcome := range unitsOutcomes {
		ys := make([]float64, len(unitsClinics))
		for i, clinic := range unitsClinics {
			for _, v := range unitsByDay(outcome, clinic) {
				ys[i] += v
			}
		}
		c.Marks = append(c.Marks, plot.Units{
			Name: outcome, X: unitsClinics, Y: ys, Icon: plot.IconPerson,
		})
	}
	return c
}

// unitsSelectPanel draws the days behind a row, for the clicked outcome or
// for both. hp-x and hp-series come from the browser, so they are matched
// against the chart's own names; anything else is no selection
// (spec/spec.md §5.2).
func unitsSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	if !slices.Contains(unitsClinics, sel.X) {
		return nil
	}
	c := &plot.Chart{
		ID:    "units-select-panel",
		Title: sel.X + " by day",
	}
	for i, outcome := range unitsOutcomes {
		if sel.Series == "" || sel.Series == outcome {
			c.Marks = append(c.Marks, plot.Bar{
				Name: outcome, X: unitsDays, Y: unitsByDay(outcome, sel.X),
				Slot: i + 1, // the color it has in the unit chart, alone or not
			})
		}
	}
	if len(c.Marks) == 0 {
		return nil
	}
	return c
}

// ---- Sized ------------------------------------------------------------------

// unitsBikes is the mark of the sized cards.
var unitsBikes = plot.Units{
	Name: "Bikes",
	X:    plot.Categories{"Station", "Market", "Campus"},
	Y:    []float64{46, 18, 71},
}

// unitsAutosize is drawn at its box's width (hp-w). It sets no Height, so
// it keeps the one its rows need at every width.
func unitsAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:        "units-autosize", // stable, so a resize morphs it in place
		Title:     "Bikes to rent, drawn " + px(w) + " px wide",
		ShowTitle: true,
		Width:     w,
		Marks:     []plot.Mark{unitsBikes},
	}
}

// unitsAutosizeBoth is drawn at its box's width and height (hp-w, hp-h).
func unitsAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	return &plot.Chart{
		ID:        "units-autosize-both",
		Title:     "Bikes to rent, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Marks:     []plot.Mark{unitsBikes},
	}
}

// ---- Themes -----------------------------------------------------------------

// unitsThemes has four series. Nothing here picks a color: the page's
// stylesheet (plot.Stylesheet or plot.TraceTheme's CSS) maps the slots, and
// data-theme on <html> picks light or dark.
func unitsThemes(Frame) *plot.Chart {
	c := &plot.Chart{
		ID:    "units-themes",
		Title: "Trees planted",
		Y:     plot.Axis{Unit: " trees"},
	}
	streets := plot.Categories{"Elm Street", "Mill Road"}
	for i, ys := range [][]float64{{60, 35}, {45, 50}, {30, 25}, {15, 40}} {
		c.Marks = append(c.Marks, plot.Units{
			Name: strconv.Itoa(2022 + i), X: streets, Y: ys,
			Per: 5, Icon: plot.IconSquare,
		})
	}
	return c
}
