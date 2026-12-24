// The dumbbell page: two or more measurements of the same categories, a dot
// each, joined by a line. Dumbbells are drawn over categories, upright or
// with Chart.Horizontal, and can be polled, selected, sized and themed, but
// not brushed or slid (the Gaps below). Each card names one func of this
// file, which the page shows beside the chart it returns.
package main

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// dumbbellPage registers the dumbbell cards.
var dumbbellPage = Page{
	Slug:  "dumbbell",
	Title: "Dumbbell",
	Lede: "A dot for each of two or more measurements and a line between them: " +
		"what changed, by how much and which way, polled, selected, sized to " +
		"their box and themed.",
	File: "dumbbell.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Before and after", Modes: []Mode{Static}, Chart: dumbbellStates,
				Note: "With two marks the second's value names the change from the first. Each mark has a shape of its own, so which end is newer, and so whether the value rose or fell, never rests on color. Utah's two values are equal: its dots stand side by side.",
			},
			{
				Title: "On their side", Modes: []Mode{Static}, Chart: dumbbellSide,
				Note: "Chart.Horizontal has room for long names. Hover a row, or step down it with the arrow keys. The values are positions, so the axis need not start at zero.",
			},
			{
				Title: "Three measurements", Modes: []Mode{Static}, Chart: dumbbellThree,
				Note: "The line runs from the lowest dot to the highest. With more than two marks there is no one change to name, so the readings give the values alone.",
			},
			{
				Title: "What is missing", Modes: []Mode{Static}, Chart: dumbbellMissing,
				Note: "A category with one value has its dot and no line, and its reading says \"no data\" for the other. Search has neither.",
			},
			{
				Title: "On a log axis", Modes: []Mode{Static}, Chart: dumbbellLog,
				Note: "Values from 4 ms to 8 s. Equal gaps are equal ratios here, and the change is still the difference.",
			},
			{
				Title: "Nothing yet", Modes: []Mode{Static}, Chart: dumbbellNoData,
				Note: "Every value is missing. The chart still renders, with \"No data\": data never makes a chart fail.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: dumbbellPoll,
				Note: "Polls every 2 s. The data moves every 10 s, so most polls are a bodiless 304. A new bucket glides the dots and the lines to their new places; every one keeps its id.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: dumbbellSelect, Detail: dumbbellSelectPanel,
				Note: "Click anywhere in a row for its months, or focus the chart, move with the arrow keys and press Enter.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: dumbbellAutosize,
				Note: "Resize the window: the chart is drawn again at the box's width and keeps the height its rows need. The names never take more than a third of it.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: dumbbellAutosizeBoth,
				Note:  "The box's height comes from CSS, so the chart takes both its width and height.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: dumbbellThemes,
				Note: "Slot picks the colors of the dots and Symbol their shapes. The lines between them are in the muted ink of each theme.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "No slide: a dumbbell chart has categories, not a time axis. The " +
			"client slides a chart whose x is time or linear (spec/spec.md §6.8.3, " +
			"rule 1). A polled one glides in place; the line page slides a chart " +
			"over SSE."},
		{Brush, "No brush: a dumbbell chart has categories, not a time axis. The " +
			"client brushes only a chart whose x is time or linear (spec/spec.md " +
			"§6.6). The line, histogram and scatter pages brush to zoom."},
	},
}

// ---- Static -----------------------------------------------------------------

// dumbbellStates compares two years, state by state.
func dumbbellStates(Frame) *plot.Chart {
	states := plot.Categories{"Ohio", "Iowa", "Utah", "Texas", "Maine", "Idaho"}
	return &plot.Chart{
		ID:    "dumbbell-states",
		Title: "Adults with a degree, by state",
		Y:     plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Dumbbell{
				Name: "2020", X: states,
				Y: []float64{31, 33.5, 38, 34, 35, 30},
			},
			plot.Dumbbell{
				Name: "2025", X: states,
				Y: []float64{34.5, 32, 38, 37, 41, 33},
			},
		},
	}
}

// dumbbellSide is the same comparison with a row per category.
func dumbbellSide(Frame) *plot.Chart {
	teams := plot.Categories{
		"Customer support", "Payments and billing", "Search and discovery",
		"Mobile applications", "Platform",
	}
	return &plot.Chart{
		ID:         "dumbbell-side",
		Title:      "Days from request to release",
		Horizontal: true,
		Y:          plot.Axis{Unit: " d"},
		Marks: []plot.Mark{
			plot.Dumbbell{
				Name: "Last year", X: teams,
				Y: []float64{21, 34, 27, 30, 18},
			},
			plot.Dumbbell{
				Name: "This year", X: teams,
				Y: []float64{12, 25, 29, 17, 16},
			},
		},
	}
}

// dumbbellThree has three marks: the fastest, the median and the slowest.
func dumbbellThree(Frame) *plot.Chart {
	services := plot.Categories{"checkout", "search", "accounts", "reports"}
	return &plot.Chart{
		ID:         "dumbbell-three",
		Title:      "Response times by service",
		Horizontal: true,
		Y:          plot.Axis{Unit: " ms"},
		Marks: []plot.Mark{
			plot.Dumbbell{Name: "p50", X: services, Y: []float64{42, 31, 55, 120}},
			plot.Dumbbell{Name: "p90", X: services, Y: []float64{96, 64, 88, 260}},
			plot.Dumbbell{
				Name: "p99", X: services,
				Y: []float64{210, 92, 190, 395},
			},
		},
	}
}

// dumbbellMissing has categories that lack one value or both (NaN).
func dumbbellMissing(Frame) *plot.Chart {
	nan := math.NaN()
	x := plot.Categories{"Home", "Pricing", "Docs", "Blog", "Search"}
	return &plot.Chart{
		ID:         "dumbbell-missing",
		Title:      "Load time before and after the redesign",
		Horizontal: true,
		Y:          plot.Axis{Unit: " s"},
		Marks: []plot.Mark{
			plot.Dumbbell{
				Name: "Before", X: x,
				Y: []float64{3.1, 2.4, nan, 2.9, nan},
			},
			plot.Dumbbell{
				Name: "After", X: x,
				Y: []float64{1.4, 2.6, 1.1, nan, nan},
			},
		},
	}
}

// dumbbellLog spans three powers of ten.
func dumbbellLog(Frame) *plot.Chart {
	x := plot.Categories{"cache hit", "index scan", "full scan", "export"}
	return &plot.Chart{
		ID:    "dumbbell-log",
		Title: "Query time, old and new planner",
		Y:     plot.Axis{Log: true, Unit: " ms"},
		Marks: []plot.Mark{
			plot.Dumbbell{Name: "Old", X: x, Y: []float64{5, 48, 1900, 8000}},
			plot.Dumbbell{Name: "New", X: x, Y: []float64{4, 12, 320, 7600}},
		},
	}
}

// dumbbellNoData has categories but no values yet.
func dumbbellNoData(Frame) *plot.Chart {
	nan := math.NaN()
	x, none := plot.Categories{"North", "South", "West"}, []float64{nan, nan, nan}
	return &plot.Chart{
		ID:    "dumbbell-no-data",
		Title: "Survey, before the first answer",
		Marks: []plot.Mark{
			plot.Dumbbell{Name: "2025", X: x, Y: none},
			plot.Dumbbell{Name: "2026", X: x, Y: none},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// dumbbellQueues are the queues of dumbbellPoll.
var dumbbellQueues = plot.Categories{"orders", "emails", "invoices", "reports"}

// dumbbellPoll is the wait in four queues now and an hour ago, in 10-second
// buckets. A poll within one bucket draws the same bytes, so it gets the
// same tag (hx.Tag) and hx.CheckPTag answers it with a bodiless 304.
func dumbbellPoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	at := f.Now.Truncate(step)
	var ago, now []float64
	for _, q := range dumbbellQueues {
		w := liveWave("wait/"+q, plot.Times{at.Add(-time.Hour), at}, step, 45, 28)
		ago, now = append(ago, math.Round(w[0])), append(now, math.Round(w[1]))
	}
	return &plot.Chart{
		ID:         "dumbbell-poll",
		Title:      "Queue wait at " + at.In(f.Loc).Format("3:04:05 PM"),
		Animate:    true, // CSS transitions carry the dots and the lines
		Horizontal: true,
		Y:          plot.Axis{Unit: " s", Domain: [2]float64{0, 90}},
		Marks: []plot.Mark{
			plot.Dumbbell{Name: "An hour ago", X: dumbbellQueues, Y: ago},
			plot.Dumbbell{Name: "Now", X: dumbbellQueues, Y: now},
		},
	}
}

// ---- Interactive ------------------------------------------------------------

// dumbbellOffices are the offices of dumbbellSelect.
var dumbbellOffices = plot.Categories{"Lisbon", "Oslo", "Denver", "Research & labs"}

// dumbbellMonths returns an office's head count at the end of each month.
// dumbbellSelect draws the first and the last, and dumbbellSelectPanel all.
func dumbbellMonths(office int) []float64 {
	n := make([]float64, 6)
	at := 40 + float64(12*office)
	for i := range n {
		at += math.Round(9*noise("staff/"+dumbbellOffices[office], int64(i)) - 3)
		n[i] = at
	}
	return n
}

// dumbbellSelect is each office's head count in January and June. A select
// sends the office as hp-x.
func dumbbellSelect(Frame) *plot.Chart {
	var from, to []float64
	for i := range dumbbellOffices {
		m := dumbbellMonths(i)
		from, to = append(from, m[0]), append(to, m[len(m)-1])
	}
	return &plot.Chart{
		ID:         "dumbbell-select",
		Title:      "Head count by office",
		Horizontal: true,
		Marks: []plot.Mark{
			plot.Dumbbell{Name: "January", X: dumbbellOffices, Y: from},
			plot.Dumbbell{Name: "June", X: dumbbellOffices, Y: to},
		},
	}
}

// dumbbellSelectPanel draws the selected office by month. hp-x comes from
// the browser, so it is matched against the chart's own offices; anything
// else is no selection (spec/spec.md §5.2).
func dumbbellSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	office := slices.Index(dumbbellOffices, sel.X)
	if office < 0 {
		return nil
	}
	return &plot.Chart{
		ID:     "dumbbell-select-panel",
		Title:  sel.X + " by month",
		Height: 240,
		Marks: []plot.Mark{
			plot.Bar{
				Name: "Head count",
				X: plot.Categories{
					"January", "February", "March", "April", "May", "June",
				},
				Y: dumbbellMonths(office),
			},
		},
	}
}

// ---- Sized ------------------------------------------------------------------

// dumbbellRoutes are the marks of the sized cards.
var dumbbellRoutes = []plot.Mark{
	plot.Dumbbell{
		Name: "Off-peak",
		X: plot.Categories{
			"Harbour to Central", "Airport to Old Town",
			"Stadium to University", "Ring road",
		},
		Y: []float64{14, 28, 11, 22},
	},
	plot.Dumbbell{
		Name: "Rush hour",
		X: plot.Categories{
			"Harbour to Central", "Airport to Old Town",
			"Stadium to University", "Ring road",
		},
		Y: []float64{31, 43, 13, 47},
	},
}

// dumbbellAutosize is drawn at its box's width (hp-w). It sets no Height,
// so it keeps the one its rows need at every width.
func dumbbellAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:         "dumbbell-autosize", // stable, so a resize morphs it in place
		Title:      "Travel times, drawn " + px(w) + " px wide",
		ShowTitle:  true,
		Horizontal: true,
		Width:      w,
		Y:          plot.Axis{Unit: " min"},
		Marks:      dumbbellRoutes,
	}
}

// dumbbellAutosizeBoth is drawn at its box's width and height (hp-w, hp-h).
func dumbbellAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	return &plot.Chart{
		ID:        "dumbbell-autosize-both",
		Title:     "Travel times, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Y:         plot.Axis{Unit: " min"},
		Marks:     dumbbellRoutes,
	}
}

// ---- Themes -----------------------------------------------------------------

// dumbbellThemes picks slots and shapes. Nothing here picks a color: the
// page's stylesheet (plot.Stylesheet or plot.TraceTheme's CSS) maps the
// slots, and data-theme on <html> picks light or dark.
func dumbbellThemes(Frame) *plot.Chart {
	x := plot.Categories{"Desktop app", "Mobile app", "Web app", "API"}
	return &plot.Chart{
		ID:         "dumbbell-themes",
		Title:      "Satisfaction by product",
		Horizontal: true,
		Marks: []plot.Mark{
			plot.Dumbbell{
				Name: "Spring", X: x,
				Y:    []float64{6.8, 6.4, 7.6, 8.1},
				Slot: 3, Symbol: "square",
			},
			plot.Dumbbell{
				Name: "Fall", X: x,
				Y:    []float64{8.1, 7.7, 7.2, 9.3},
				Slot: 2, Symbol: "triangle",
			},
		},
	}
}
