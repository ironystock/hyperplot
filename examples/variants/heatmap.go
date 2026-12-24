// The heatmap page: a value for every pair of two categories, as cells
// colored in steps, in every mode the extension gives them. A Heatmap is a
// grid of hover mode el (spec/spec.md §3.5.1): the pointer reads the cell
// under it, the arrow keys step in four directions, and it can be polled,
// selected, sized and themed, but not brushed or slid (the Gaps below).
// Each card names one func of this file, which the page shows beside the
// chart it returns.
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

// heatmapPage registers the heatmap cards.
var heatmapPage = Page{
	Slug:  "heatmap",
	Title: "Heatmap",
	Lede: "A value for every pair of two categories, as a grid of cells " +
		"colored in steps: polled, selected, sized to their box and themed. " +
		"To compare single values exactly, print them, or use bars.",
	File: "heatmap.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "A week of hours", Modes: []Mode{Static}, Chart: heatmapWeek,
				Note: "Seven rows by 24 columns. Point at a cell, or focus the chart and use the arrow keys: they step in four directions, Home and End go to the ends of the row, Ctrl+Home and Ctrl+End to the first and last cell. The table below has the same rows and columns.",
			},
			{
				Title: "Values in the cells", Modes: []Mode{Static}, Chart: heatmapValues,
				Note: "ShowValues prints each value, black or white by its cell's color, so nothing is told by color alone. Where one value has no room, none is printed.",
			},
			{
				Title: "Zero, negative and missing", Modes: []Mode{Static}, Chart: heatmapMissing,
				Note: "Thresholds at 0 part losses from gains. A cell with no value (NaN), and one that is not in the data at all, are hollow with a slash and read \"no data\"; zero is a value like any other.",
			},
			{
				Title: "Long names", Modes: []Mode{Static}, Chart: heatmapNames,
				Note: "Row names take at most part of the width and wrap (WrapLabels); a name that still doesn't fit is cut, and column names that don't are left out. The tooltip and the table give every name in full.",
			},
			{
				Title: "One row", Modes: []Mode{Static}, Chart: heatmapRow,
				Note: "A single row, where only left and right lead anywhere. Without Thresholds the values fall in five round steps over the data, or over Y.Domain when it is set.",
			},
			{
				Title: "Nothing to draw", Modes: []Mode{Static}, Chart: heatmapNoData,
				Note: "No cells yet. The chart still renders, with \"No data\": data never makes a chart fail.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: heatmapPoll,
				Note: "Polls every 2 s. The data moves every 10 s, so most polls are a bodiless 304. Thresholds are fixed, so a color always means the same range, and a cell only changes color when its value changes step.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: heatmapSelect, Detail: heatmapSelectPanel,
				Note: "Click a cell for its weeks, or focus the chart, move with the arrow keys and press Enter. The request names the column (hp-x) and the row (hp-y).",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: heatmapAutosize,
				Note: "Resize the window: the cells share the box's width, the hours' names thin out when they get narrow, and the values go when one no longer fits.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: heatmapAutosizeBoth,
				Note:  "The box's height comes from CSS, so the chart takes both its width and height. Without a Height a chart gives each row at least 24 px.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: heatmapThemes,
				Note: "Every step of the ramp. The stylesheet and data-theme pick the seven colors (--hp-seq-1 to --hp-seq-7), low values nearest to the page's, and the ink of a value on each.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "No slide: a heatmap's columns are categories. The client slides " +
			"a chart whose x is time or linear (spec/spec.md §6.8.3, rule 1). A " +
			"polled heatmap's cells change color in place instead; the line page " +
			"slides a chart over SSE."},
		{Brush, "No brush: a heatmap's columns are categories. The client brushes " +
			"only a chart whose x is time or linear (spec/spec.md §6.6). The line, " +
			"area and scatter pages brush to zoom."},
	},
}

// heatmapDays and heatmapHours are the rows and columns of a week.
var (
	heatmapDays  = plot.Categories{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	heatmapHours = func() plot.Categories {
		hours := make(plot.Categories, 24)
		for h := range hours {
			hours[h] = strconv.Itoa(h/10) + strconv.Itoa(h%10)
		}
		return hours
	}()
)

// heatmapGrid returns a Heatmap with a cell for every row and column, whose
// value the func gives.
func heatmapGrid(name string, rows, cols plot.Categories, value func(row, col string) float64) plot.Heatmap {
	m := plot.Heatmap{Name: name}
	for _, row := range rows {
		for _, col := range cols {
			m.X = append(m.X, col)
			m.Rows = append(m.Rows, row)
			m.Y = append(m.Y, value(row, col))
		}
	}
	return m
}

// heatmapLoad is the requests per second in an hour of a day: a slow start,
// two peaks and quiet weekends.
func heatmapLoad(day, hour string) float64 {
	h, d := float64(slices.Index(heatmapHours, hour)), slices.Index(heatmapDays, day)
	load := 20 + 130*math.Exp(-(h-11)*(h-11)/12) + 160*math.Exp(-(h-20)*(h-20)/9)
	if d > 4 {
		load *= 0.55
	}
	return math.Round(load * (0.85 + 0.3*noise("load/"+day, int64(h))))
}

// ---- Static -----------------------------------------------------------------

// heatmapWeek has one cell per hour of a week.
func heatmapWeek(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "heatmap-week",
		Title: "Requests per second by day and hour",
		X:     plot.Axis{Label: "Hour"},
		Y:     plot.Axis{Unit: "/s"},
		Marks: []plot.Mark{
			heatmapGrid("Requests", heatmapDays, heatmapHours, heatmapLoad),
		},
	}
}

// heatmapValues prints the values in the cells.
func heatmapValues(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "heatmap-values",
		Title: "p95 latency by service and region",
		Y:     plot.Axis{Unit: " ms"},
		Marks: []plot.Mark{
			plot.Heatmap{
				Name: "p95",
				X: plot.Categories{
					"us-east", "eu-west", "ap-south",
					"us-east", "eu-west", "ap-south",
					"us-east", "eu-west", "ap-south",
				},
				Rows: plot.Categories{
					"checkout", "checkout", "checkout",
					"search", "search", "search",
					"accounts", "accounts", "accounts",
				},
				Y:          []float64{42, 58, 131, 88, 97, 204, 35, 39, 76},
				Thresholds: []float64{50, 100, 150, 200},
				ShowValues: true,
			},
		},
	}
}

// heatmapMissing has gains, losses, a zero, a missing value and a cell that
// is not in the data.
func heatmapMissing(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "heatmap-missing",
		Title: "Change in signups by plan and month",
		Y:     plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Heatmap{
				Name: "Change",
				X: plot.Categories{
					"January", "February", "March",
					"January", "February", "March",
					"February", "March", // Team began in February
				},
				Rows: plot.Categories{
					"Free", "Free", "Free",
					"Pro", "Pro", "Pro",
					"Team", "Team",
				},
				Y:          []float64{4, -6, 12, 0, 7, -1.5, math.NaN(), 31},
				Thresholds: []float64{0, 10, 20},
				ShowValues: true,
			},
		},
	}
}

// heatmapNames has rows and columns with long names.
func heatmapNames(Frame) *plot.Chart {
	rows := plot.Categories{
		"Accounts receivable and billing",
		"Customer support, second line",
		"Platform engineering",
	}
	cols := plot.Categories{
		"North America", "Latin America", "Western Europe",
		"Middle East and Africa", "Asia-Pacific",
	}
	return &plot.Chart{
		ID:    "heatmap-names",
		Title: "Open requests by team and region",
		X:     plot.Axis{WrapLabels: true},
		Marks: []plot.Mark{
			heatmapGrid("Open", rows, cols, func(row, col string) float64 {
				return math.Floor(60 * noise(row, int64(len(col))))
			}),
		},
	}
}

// heatmapRow is a single row.
func heatmapRow(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "heatmap-row",
		Title: "Errors by hour, today",
		Marks: []plot.Mark{
			heatmapGrid("Errors", plot.Categories{"Today"}, heatmapHours,
				func(_, hour string) float64 {
					h := slices.Index(heatmapHours, hour)
					return math.Floor(12 * noise("errors", int64(h)))
				}),
		},
	}
}

// heatmapNoData has no cells yet.
func heatmapNoData(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "heatmap-no-data",
		Title: "Requests by day and hour, before the first request",
		Marks: []plot.Mark{plot.Heatmap{Name: "Requests"}},
	}
}

// ---- Live -------------------------------------------------------------------

// heatmapPoll is the CPU use of four hosts by core in 10-second buckets. A
// poll within one bucket draws the same bytes, so it gets the same tag
// (hx.Tag) and hx.CheckPTag answers it with a bodiless 304.
func heatmapPoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	at := plot.Times{f.Now.Truncate(step)}
	hosts := plot.Categories{"web-1", "web-2", "db-1", "jobs-1"}
	cores := plot.Categories{
		"cpu0", "cpu1", "cpu2", "cpu3", "cpu4", "cpu5", "cpu6", "cpu7",
	}
	m := heatmapGrid("CPU", hosts, cores, func(host, core string) float64 {
		return min(max(liveWave(host+core, at, step, 50, 80)[0], 0), 100)
	})
	// Fixed, so that a color means the same in every frame.
	m.Thresholds = []float64{20, 40, 60, 80}
	return &plot.Chart{
		ID:      "heatmap-poll",
		Title:   "CPU use by core at " + at[0].In(f.Loc).Format("3:04:05 PM"),
		Animate: true, // CSS transitions fade a cell to its new color
		Y:       plot.Axis{Unit: "%"},
		Marks:   []plot.Mark{m},
	}
}

// ---- Interactive ------------------------------------------------------------

// heatmapTeams and heatmapWeekdays are the rows and columns of
// heatmapSelect.
var (
	heatmapTeams    = plot.Categories{"Payments", "Search & browse", "Mobile", "Platform"}
	heatmapWeekdays = heatmapDays[:5]
)

// heatmapDeploys returns a team's deploys on one weekday in each of the
// last six weeks. heatmapSelect draws their sums, and heatmapSelectPanel
// the weeks.
func heatmapDeploys(team, day string) []float64 {
	n := make([]float64, 6)
	for i := range n {
		n[i] = math.Floor(6 * noise("deploys/"+team+"/"+day, int64(i)))
	}
	return n
}

// heatmapSelect is the deploys by team and weekday. A select sends the
// column as hp-x and the row as hp-y.
func heatmapSelect(Frame) *plot.Chart {
	m := heatmapGrid("Deploys", heatmapTeams, heatmapWeekdays,
		func(team, day string) float64 {
			sum := 0.0
			for _, v := range heatmapDeploys(team, day) {
				sum += v
			}
			return sum
		})
	m.ShowValues = true
	return &plot.Chart{
		ID:    "heatmap-select",
		Title: "Deploys by team and weekday, last six weeks",
		Marks: []plot.Mark{m},
	}
}

// heatmapSelectPanel draws the selected team's deploys on the selected
// weekday, week by week. hp-x and hp-y come from the browser, so both are
// matched against the chart's own columns and rows; anything else is no
// selection (spec/spec.md §5.2).
func heatmapSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	if !slices.Contains(heatmapTeams, sel.Y) ||
		!slices.Contains(heatmapWeekdays, sel.X) {
		return nil
	}
	weeks := plot.Categories{
		"Week 1", "Week 2", "Week 3", "Week 4", "Week 5", "Week 6",
	}
	return &plot.Chart{
		ID:     "heatmap-select-panel",
		Title:  sel.Y + " on " + sel.X + ", by week",
		Height: 240,
		Marks: []plot.Mark{
			plot.Bar{
				Name: "Deploys",
				X:    weeks,
				Y:    heatmapDeploys(sel.Y, sel.X),
			},
		},
	}
}

// ---- Sized ------------------------------------------------------------------

// heatmapShift is the queue length by day in the hours of a working day.
func heatmapShift() plot.Heatmap {
	m := heatmapGrid("Waiting", heatmapDays[:5], heatmapHours[8:20], func(day, hour string) float64 {
		return math.Round(heatmapLoad(day, hour) / 7)
	})
	m.ShowValues = true
	return m
}

// heatmapAutosize is drawn at its box's width (hp-w); its height follows
// from its rows.
func heatmapAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:        "heatmap-autosize", // stable, so a resize morphs it in place
		Title:     "Calls waiting, drawn " + px(w) + " px wide",
		ShowTitle: true,
		Width:     w,
		Marks:     []plot.Mark{heatmapShift()},
	}
}

// heatmapAutosizeBoth is drawn at its box's width and height (hp-w, hp-h).
func heatmapAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	return &plot.Chart{
		ID:        "heatmap-autosize-both",
		Title:     "Calls waiting, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Marks:     []plot.Mark{heatmapShift()},
	}
}

// ---- Themes -----------------------------------------------------------------

// heatmapThemes has a value on each of the seven steps, the most a chart
// takes. Nothing here picks a color: the page's stylesheet
// (plot.Stylesheet or plot.TraceTheme's CSS) maps the steps, and data-theme
// on <html> picks light or dark.
func heatmapThemes(Frame) *plot.Chart {
	rounds := plot.Categories{"First", "Second"}
	groups := plot.Categories{"A", "B", "C", "D", "E", "F", "G"}
	m := heatmapGrid("Score", rounds, groups, func(row, col string) float64 {
		v := 5 + 10*float64(col[0]-'A')
		if row == "Second" {
			return 70 - v
		}
		return v
	})
	m.Thresholds = []float64{10, 20, 30, 40, 50, 60}
	m.ShowValues = true
	return &plot.Chart{
		ID:    "heatmap-themes",
		Title: "Score by round and group",
		Marks: []plot.Mark{m},
	}
}
