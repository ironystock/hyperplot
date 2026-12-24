// The diverging page: the levels of an answer stacked on both sides of a
// center line. Diverging bars are drawn over categories, upright or with
// Chart.Horizontal, and can be polled, selected, sized and themed, but not
// brushed or slid (the Gaps below). Each card names one func of this file,
// which the page shows beside the chart it returns.
package main

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// divergingPage registers the diverging bar cards.
var divergingPage = Page{
	Slug:  "diverging",
	Title: "Diverging bars",
	Lede: "The answers against on one side of a line and those for on the other: " +
		"the balance of each question at a glance, polled, selected, sized to " +
		"its box and themed.",
	File: "diverging.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Five answers", Modes: []Mode{Static}, Chart: divergingSurvey,
				Note: "Two levels against, two for, and a neutral one centered on the line in neutral ink. Values and tick labels are magnitudes on both sides: a share is never below zero. Hover a row, or step down it with the arrow keys.",
			},
			{
				Title: "Four answers, upright", Modes: []Mode{Static}, Chart: divergingUpright,
				Note: "Without a middle answer the two sides meet at the line. The first half of the marks goes down from it, the second half up.",
			},
			{
				Title: "What is missing", Modes: []Mode{Static}, Chart: divergingMissing,
				Note: "Shares that do not add up to 100 are drawn as they are. Parking has no neutral answers and no value for \"Poor\", and nobody has rated the canteen yet.",
			},
			{
				Title: "All on one side", Modes: []Mode{Static}, Chart: divergingOneSided,
				Note: "Nobody disagreed. The axis still reaches as far to the left, so the empty side says so. Y.Domain sets other ends.",
			},
			{
				Title: "Nothing yet", Modes: []Mode{Static}, Chart: divergingNoData,
				Note: "Every value is missing. The chart still renders, with \"No data\": data never makes a chart fail.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: divergingPoll,
				Note: "Polls every 2 s. The data moves every 10 s, so most polls are a bodiless 304. A new bucket glides every segment to its new ends; each keeps its id.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: divergingSelect, Detail: divergingSelectPanel,
				Note: "Click anywhere in a row for its answers as counts, or focus the chart, move with the arrow keys and press Enter. A click on a segment names its level too (hp-series).",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: divergingAutosize,
				Note: "Resize the window: the chart is drawn again at the box's width and keeps the height its rows need. The questions never take more than a third of it.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: divergingAutosizeBoth,
				Note:  "The box's height comes from CSS, so the chart takes both its width and height.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: divergingThemes,
				Note: "Slot picks the levels' colors, here one pair for each side. The neutral level is gray in every theme.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "No slide: a diverging bar chart has categories, not a time axis. " +
			"The client slides a chart whose x is time or linear (spec/spec.md " +
			"§6.8.3, rule 1). A polled one glides in place; the line page slides a " +
			"chart over SSE."},
		{Brush, "No brush: a diverging bar chart has categories, not a time axis. " +
			"The client brushes only a chart whose x is time or linear " +
			"(spec/spec.md §6.6). The line, histogram and scatter pages brush to " +
			"zoom."},
	},
}

// ---- Static -----------------------------------------------------------------

// divergingLevels are five answers, from the most negative to the most
// positive. The middle one is neutral.
var divergingLevels = []string{"Strongly disagree", "Disagree", "Neutral", "Agree", "Strongly agree"}

// divergingMarks returns a Diverging mark for each of the levels, over the
// categories in x. The middle one of an odd number is Neutral.
func divergingMarks(levels []string, x plot.Categories, ys ...[]float64) []plot.Mark {
	marks := make([]plot.Mark, len(levels))
	for i, l := range levels {
		marks[i] = plot.Diverging{
			Name: l, X: x,
			Y:       ys[i],
			Neutral: len(levels)%2 == 1 && i == len(levels)/2,
		}
	}
	return marks
}

// divergingSurvey is the usual form: a row per question.
func divergingSurvey(Frame) *plot.Chart {
	return &plot.Chart{
		ID:         "diverging-survey",
		Title:      "What our guests say",
		Horizontal: true,
		Y:          plot.Axis{Unit: "%"},
		Marks: divergingMarks(divergingLevels,
			plot.Categories{
				"The service was quick", "The staff were friendly",
				"The price was fair", "I would come back",
			},
			[]float64{8, 2, 17, 5},
			[]float64{17, 8, 26, 9},
			[]float64{15, 12, 21, 16},
			[]float64{38, 41, 25, 33},
			[]float64{22, 37, 11, 37},
		),
	}
}

// divergingUpright has four levels, so none is neutral.
func divergingUpright(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "diverging-upright",
		Title: "Is the change an improvement?",
		Y:     plot.Axis{Unit: "%"},
		Marks: divergingMarks([]string{"Much worse", "Worse", "Better", "Much better"},
			plot.Categories{"Layout", "Search", "Speed", "Colors"},
			[]float64{6, 12, 2, 21},
			[]float64{18, 27, 9, 34},
			[]float64{47, 42, 38, 31},
			[]float64{29, 19, 51, 14},
		),
	}
}

// divergingMissing has shares that do not add up to 100, missing values
// (NaN) and a row without any.
func divergingMissing(Frame) *plot.Chart {
	nan := math.NaN()
	return &plot.Chart{
		ID:         "diverging-missing",
		Title:      "Ratings of the office",
		Horizontal: true,
		Y:          plot.Axis{Unit: "%"},
		Marks: divergingMarks([]string{"Poor", "Fair", "Good"},
			plot.Categories{"Desks", "Quiet rooms", "Parking", "Canteen"},
			[]float64{12, 41, nan, nan},
			[]float64{20, 18, 0, nan},
			[]float64{55, 22, 34, nan},
		),
	}
}

// divergingOneSided has no answers on the negative side.
func divergingOneSided(Frame) *plot.Chart {
	return &plot.Chart{
		ID:         "diverging-one-sided",
		Title:      "Should we do this again?",
		Horizontal: true,
		Marks: divergingMarks([]string{"No", "Yes"},
			plot.Categories{"Workshop", "Field trip", "Team lunch"},
			[]float64{0, 0, 0},
			[]float64{18, 25, 31},
		),
	}
}

// divergingNoData has questions but no answers yet.
func divergingNoData(Frame) *plot.Chart {
	nan := math.NaN()
	none := []float64{nan, nan, nan}
	return &plot.Chart{
		ID:         "diverging-no-data",
		Title:      "Survey, before the first answer",
		Horizontal: true,
		Marks: divergingMarks([]string{"No", "Yes"},
			plot.Categories{"Workshop", "Field trip", "Team lunch"}, none, none),
	}
}

// ---- Live -------------------------------------------------------------------

// divergingTopics are the rows of divergingPoll.
var divergingTopics = plot.Categories{"delivery", "prices", "app", "support"}

// divergingPoll is the mood of the last messages on four topics, in
// 10-second buckets. A poll within one bucket draws the same bytes, so it
// gets the same tag (hx.Tag) and hx.CheckPTag answers it with a bodiless
// 304.
func divergingPoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	at := plot.Times{f.Now.Truncate(step)}
	levels := []string{"Angry", "Neutral", "Happy"}
	ys := make([][]float64, len(levels))
	for i, l := range levels {
		for _, topic := range divergingTopics {
			v := liveWave(l+"/"+topic, at, step, 30, 22)[0]
			ys[i] = append(ys[i], math.Round(v))
		}
	}
	return &plot.Chart{
		ID:         "diverging-poll",
		Title:      "Messages at " + at[0].In(f.Loc).Format("3:04:05 PM"),
		Animate:    true, // CSS transitions carry the segments
		Horizontal: true,
		Y:          plot.Axis{Domain: [2]float64{-90, 90}},
		Marks:      divergingMarks(levels, divergingTopics, ys...),
	}
}

// ---- Interactive ------------------------------------------------------------

// divergingAsked is how many people answered each question of
// divergingSelect, and divergingCounts their answers, level by level.
var (
	divergingAsked = plot.Categories{
		"Benefits", "Tools", "Meetings", "Pay & bonus",
	}
	divergingCounts = [][]float64{
		{4, 11, 22, 19},
		{9, 18, 31, 24},
		{12, 15, 14, 10},
		{34, 28, 9, 17},
		{21, 8, 4, 10},
	}
)

// divergingSelect draws the shares of the answers to each question. A
// select sends the question as hp-x, and a click on a segment its level as
// hp-series.
func divergingSelect(Frame) *plot.Chart {
	shares := make([][]float64, len(divergingCounts))
	for q := range divergingAsked {
		total := 0.0
		for _, n := range divergingCounts {
			total += n[q]
		}
		for i, n := range divergingCounts {
			shares[i] = append(shares[i], math.Round(100*n[q]/total))
		}
	}
	return &plot.Chart{
		ID:         "diverging-select",
		Title:      "I am happy with my …",
		Horizontal: true,
		Y:          plot.Axis{Unit: "%"},
		Marks:      divergingMarks(divergingLevels, divergingAsked, shares...),
	}
}

// divergingSelectPanel draws the selected question's answers as counts.
// hp-x comes from the browser, so it is matched against the chart's own
// questions; anything else is no selection (spec/spec.md §5.2).
func divergingSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	q := slices.Index(divergingAsked, sel.X)
	if q < 0 {
		return nil
	}
	b := plot.Bar{Name: "People", X: divergingLevels}
	for _, n := range divergingCounts {
		b.Y = append(b.Y, n[q])
	}
	return &plot.Chart{
		ID:         "diverging-select-panel",
		Title:      sel.X + " by answer",
		Horizontal: true,
		Marks:      []plot.Mark{b},
	}
}

// ---- Sized ------------------------------------------------------------------

// divergingCourse are the marks of the sized cards.
var divergingCourse = divergingMarks([]string{"Disagree", "Neither", "Agree"},
	plot.Categories{
		"I learned something new", "The pace was right",
		"I would recommend it to a friend",
	},
	[]float64{7, 31, 12},
	[]float64{14, 24, 19},
	[]float64{79, 45, 69},
)

// divergingAutosize is drawn at its box's width (hp-w). It sets no Height,
// so it keeps the one its rows need at every width.
func divergingAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:         "diverging-autosize", // stable, so a resize morphs it in place
		Title:      "The course, drawn " + px(w) + " px wide",
		ShowTitle:  true,
		Horizontal: true,
		Width:      w,
		Y:          plot.Axis{Unit: "%"},
		Marks:      divergingCourse,
	}
}

// divergingAutosizeBoth is drawn at its box's width and height (hp-w, hp-h).
func divergingAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	return &plot.Chart{
		ID:        "diverging-autosize-both",
		Title:     "The course, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Y:         plot.Axis{Unit: "%"},
		Marks:     divergingCourse,
	}
}

// ---- Themes -----------------------------------------------------------------

// divergingThemes pins a slot to each level. Nothing here picks a color:
// the page's stylesheet (plot.Stylesheet or plot.TraceTheme's CSS) maps the
// slots, and data-theme on <html> picks light or dark.
func divergingThemes(Frame) *plot.Chart {
	x := plot.Categories{"Handbook", "Onboarding", "Reviews"}
	return &plot.Chart{
		ID:         "diverging-themes",
		Title:      "How useful is it?",
		Horizontal: true,
		Y:          plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Diverging{Name: "Useless", X: x, Y: []float64{14, 6, 25}, Slot: 2},
			plot.Diverging{
				Name: "No opinion", X: x,
				Y:       []float64{22, 15, 30},
				Neutral: true,
			},
			plot.Diverging{Name: "Useful", X: x, Y: []float64{64, 79, 45}, Slot: 1},
		},
	}
}
