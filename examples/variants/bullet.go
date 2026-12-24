// The bullet page: values against their targets, over the ranges that say
// how good a value is (poor, satisfactory, good). A Bullet is drawn over
// categories, upright or with Chart.Horizontal, and can be polled,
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

// bulletPage registers the bullet cards.
var bulletPage = Page{
	Slug:  "bullet",
	Title: "Bullet",
	Lede: "A thin bar for each value, a line at its target, and the ranges " +
		"behind both: many measures against their goals in little room, " +
		"polled, selected, sized to their box and themed.",
	File: "bullet.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "On their side", Modes: []Mode{Static}, Chart: bulletRegions,
				Note: "The usual form, with room for names. Hover a row, or step down it with the arrow keys: the reading names the target and the range, so no shade has to be told from the next. North America ends past the last range and says so.",
			},
			{
				Title: "Upright", Modes: []Mode{Static}, Chart: bulletUpright,
				Note: "The same mark without Horizontal. Ranges are tints of the text color, darkest first, with a line at each end: never red, amber and green.",
			},
			{
				Title: "What is missing", Modes: []Mode{Static}, Chart: bulletMissing,
				Note: "Thursday has a target and no value yet (NaN): it reads \"Target 40\". Friday has a value and no target. Saturday has neither and reads \"no data\". Wednesday ran a deficit, and its bar goes down from zero.",
			},
			{
				Title: "Targets without ranges", Modes: []Mode{Static}, Chart: bulletTargets,
				Note: "Ranges are optional, and so are targets: with neither, a bullet is a thin bar.",
			},
			{
				Title: "Nothing yet", Modes: []Mode{Static}, Chart: bulletNoData,
				Note: "Every value is missing and there is no target or range to show. The chart still renders, with \"No data\": data never makes a chart fail.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: bulletPoll,
				Note: "Polls every 2 s. The data moves every 10 s, so most polls are a bodiless 304. A new bucket glides the bars to their new ends and the targets to their new places; every element keeps its id.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: bulletSelect, Detail: bulletSelectPanel,
				Note: "Click a bar, a target or anywhere else in a row for its months, or focus the chart, move with the arrow keys and press Enter.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: bulletAutosize,
				Note: "Resize the window: the chart is drawn again at the box's width and keeps the height its rows need. The names never take more than a third of it.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: bulletAutosizeBoth,
				Note:  "The box's height comes from CSS, so the chart takes both its width and height.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: bulletThemes,
				Note: "Slot picks the bars' color. The ranges, the lines that end them and the targets are in the text color, in every theme.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "No slide: a bullet chart has categories, not a time axis. The " +
			"client slides a chart whose x is time or linear (spec/spec.md §6.8.3, " +
			"rule 1). A polled one glides in place; the line page slides a chart " +
			"over SSE."},
		{Brush, "No brush: a bullet chart has categories, not a time axis. The " +
			"client brushes only a chart whose x is time or linear (spec/spec.md " +
			"§6.6). The line, histogram and scatter pages brush to zoom."},
	},
}

// ---- Static -----------------------------------------------------------------

// bulletGrades are the ranges of the revenue cards. Each ends where the
// next begins.
var bulletGrades = []plot.Range{
	{To: 150, Label: "Poor"},
	{To: 225, Label: "Satisfactory"},
	{To: 300, Label: "Good"},
}

// bulletRegions compares each region's revenue with its goal.
func bulletRegions(Frame) *plot.Chart {
	return &plot.Chart{
		ID:         "bullet-regions",
		Title:      "Revenue against target by region",
		Horizontal: true,
		Y:          plot.Axis{Unit: " K"},
		Marks: []plot.Mark{
			plot.Bullet{
				Name: "Revenue",
				X: plot.Categories{
					"North America", "Latin America", "Europe",
					"Middle East and Africa", "Asia Pacific",
				},
				Y:      []float64{318, 96, 224, 142, 271},
				Target: []float64{250, 120, 240, 130, 260},
				Ranges: bulletGrades,
			},
		},
	}
}

// bulletUpright is a bullet chart over short names, side by side.
func bulletUpright(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "bullet-upright",
		Title: "Revenue against target by quarter",
		Y:     plot.Axis{Unit: " K"},
		Marks: []plot.Mark{
			plot.Bullet{
				Name:   "Revenue",
				X:      plot.Categories{"Q1", "Q2", "Q3", "Q4"},
				Y:      []float64{138, 207, 262, 241},
				Target: []float64{160, 200, 240, 280},
				Ranges: bulletGrades,
			},
		},
	}
}

// bulletMissing has missing values and targets (NaN) and a negative value.
func bulletMissing(Frame) *plot.Chart {
	nan := math.NaN()
	return &plot.Chart{
		ID:    "bullet-missing",
		Title: "Net new customers this week",
		Marks: []plot.Mark{
			plot.Bullet{
				Name:   "Customers",
				X:      plot.Categories{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
				Y:      []float64{34, 47, -12, nan, 29, nan},
				Target: []float64{40, 40, 40, 40, nan, nan},
				Ranges: []plot.Range{
					{To: 0, Label: "Shrinking"},
					{To: 30, Label: "Slow"},
					{To: 60, Label: "On track"},
				},
			},
		},
	}
}

// bulletTargets has targets and no ranges.
func bulletTargets(Frame) *plot.Chart {
	return &plot.Chart{
		ID:         "bullet-targets",
		Title:      "Training hours against plan",
		Horizontal: true,
		Y:          plot.Axis{Unit: " h"},
		Marks: []plot.Mark{
			plot.Bullet{
				Name: "Hours",
				X: plot.Categories{
					"Engineering", "Support", "Sales", "Operations",
				},
				Y:      []float64{31, 44, 18, 26},
				Target: []float64{40, 40, 24, 24},
			},
		},
	}
}

// bulletNoData has categories but no values yet.
func bulletNoData(Frame) *plot.Chart {
	nan := math.NaN()
	return &plot.Chart{
		ID:    "bullet-no-data",
		Title: "Revenue, before the first close",
		Marks: []plot.Mark{
			plot.Bullet{
				Name: "Revenue",
				X:    plot.Categories{"North", "South", "West"},
				Y:    []float64{nan, nan, nan},
			},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// bulletLines are the production lines of bulletPoll.
var bulletLines = plot.Categories{"Line A", "Line B", "Line C", "Packing"}

// bulletPoll is the output of four production lines in 10-second buckets,
// against a target that moves with the shift's plan. A poll within one
// bucket draws the same bytes, so it gets the same tag (hx.Tag) and
// hx.CheckPTag answers it with a bodiless 304.
func bulletPoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	at := plot.Times{f.Now.Truncate(step)}
	made, plan := make([]float64, len(bulletLines)), make([]float64, len(bulletLines))
	for i, line := range bulletLines {
		made[i] = math.Round(liveWave("made/"+line, at, step, 70, 40)[0])
		plan[i] = math.Round(liveWave("plan/"+line, at, step, 80, 10)[0])
	}
	return &plot.Chart{
		ID:         "bullet-poll",
		Title:      "Output at " + at[0].In(f.Loc).Format("3:04:05 PM"),
		Animate:    true, // CSS transitions carry the bars and targets
		Horizontal: true,
		Y:          plot.Axis{Unit: "/min", Domain: [2]float64{0, 120}},
		Marks: []plot.Mark{
			plot.Bullet{
				Name: "Units", X: bulletLines, Y: made, Target: plan,
				Ranges: []plot.Range{
					{To: 40, Label: "Slow"},
					{To: 80, Label: "Steady"},
					{To: 120, Label: "Fast"},
				},
			},
		},
	}
}

// ---- Interactive ------------------------------------------------------------

// bulletTeams are the teams of bulletSelect, and bulletGoals their goals
// for the quarter.
var (
	bulletTeams = plot.Categories{"Search", "Checkout", "Accounts & login", "Mobile apps"}
	bulletGoals = []float64{60, 45, 40, 70}
)

// bulletMonths returns how many tasks a team closed in each month of the
// quarter. bulletSelect draws their sums, and bulletSelectPanel the months.
func bulletMonths(team int) []float64 {
	n := make([]float64, 3)
	for i := range n {
		n[i] = math.Round(bulletGoals[team] / 3 * (0.5 + noise("closed/"+bulletTeams[team], int64(i))))
	}
	return n
}

// bulletSelect is each team's quarter against its goal. A select sends the
// team as hp-x.
func bulletSelect(Frame) *plot.Chart {
	ys := make([]float64, len(bulletTeams))
	for i := range ys {
		for _, v := range bulletMonths(i) {
			ys[i] += v
		}
	}
	return &plot.Chart{
		ID:         "bullet-select",
		Title:      "Tasks closed this quarter, against each team's goal",
		Horizontal: true,
		Marks: []plot.Mark{
			plot.Bullet{Name: "Closed", X: bulletTeams, Y: ys, Target: bulletGoals},
		},
	}
}

// bulletSelectPanel draws the selected team by month. hp-x comes from the
// browser, so it is matched against the chart's own teams; anything else
// is no selection (spec/spec.md §5.2).
func bulletSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	team := slices.Index(bulletTeams, sel.X)
	if team < 0 {
		return nil
	}
	return &plot.Chart{
		ID:     "bullet-select-panel",
		Title:  sel.X + " by month",
		Height: 240,
		Marks: []plot.Mark{
			plot.Bar{
				Name: "Closed",
				X:    plot.Categories{"January", "February", "March"},
				Y:    bulletMonths(team),
			},
		},
	}
}

// ---- Sized ------------------------------------------------------------------

// bulletService is the mark of the sized cards: how long requests take,
// where less is better.
var bulletService = plot.Bullet{
	Name:   "p95",
	X:      plot.Categories{"checkout", "search", "accounts and login", "reports"},
	Y:      []float64{184, 92, 131, 367},
	Target: []float64{200, 100, 120, 300},
	Ranges: []plot.Range{
		{To: 100, Label: "Fast"}, {To: 250, Label: "Fair"}, {To: 400, Label: "Slow"},
	},
}

// bulletAutosize is drawn at its box's width (hp-w). It sets no Height, so
// it keeps the one its rows need at every width.
func bulletAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:         "bullet-autosize", // stable, so a resize morphs it in place
		Title:      "Latency against its limit, " + px(w) + " px wide",
		ShowTitle:  true,
		Horizontal: true,
		Width:      w,
		Y:          plot.Axis{Unit: " ms"},
		Marks:      []plot.Mark{bulletService},
	}
}

// bulletAutosizeBoth is drawn at its box's width and height (hp-w, hp-h).
func bulletAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	return &plot.Chart{
		ID:        "bullet-autosize-both",
		Title:     "Latency against its limit, " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Y:         plot.Axis{Unit: " ms"},
		Marks:     []plot.Mark{bulletService},
	}
}

// ---- Themes -----------------------------------------------------------------

// bulletThemes is drawn in slot 2, over five ranges, the most there can
// be. Nothing here picks a color: the page's stylesheet (plot.Stylesheet
// or plot.TraceTheme's CSS) maps the slot, and data-theme on <html> picks
// light or dark.
func bulletThemes(Frame) *plot.Chart {
	return &plot.Chart{
		ID:         "bullet-themes",
		Title:      "Satisfaction by product",
		Horizontal: true,
		Marks: []plot.Mark{
			plot.Bullet{
				Name:   "Score",
				X:      plot.Categories{"Desktop app", "Mobile app", "Web app", "API"},
				Y:      []float64{8.1, 6.4, 7.2, 9.3},
				Target: []float64{8, 8, 7, 9},
				Ranges: []plot.Range{
					{To: 2, Label: "Very poor"},
					{To: 4, Label: "Poor"},
					{To: 6, Label: "Fair"},
					{To: 8, Label: "Good"},
					{To: 10, Label: "Very good"},
				},
				Slot: 2,
			},
		},
	}
}
