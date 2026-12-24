// The slope page: lines between a few categories, each named at both ends.
// A slope chart is plot.Line marks with Points and EndLabels over
// Categories, and can be polled, selected, sized and themed, but not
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

// slopePage registers the slope cards.
var slopePage = Page{
	Slug:  "slope",
	Title: "Slope",
	Lede: "Lines between two moments, with the name and the value at each end: " +
		"who rose, who fell and who overtook whom, polled, selected, sized to " +
		"their box and themed.",
	File: "slope.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Two years", Modes: []Mode{Static}, Chart: slopeYears,
				Note: "The names stand where the lines end, so no line has to be found by its color. On the right three would collide: they are moved apart, each with a thin line back to its point, and none is dropped.",
			},
			{
				Title: "More than two columns", Modes: []Mode{Static}, Chart: slopeColumns,
				Note: "EndLabels names the first and the last point of a line over any number of categories. Hover a column for the values between.",
			},
			{
				Title: "What is missing", Modes: []Mode{Static}, Chart: slopeMissing,
				Note: "Podcasts were not measured in 2020: a dot with one label, and no line. The description says that one series lacks a value.",
			},
			{
				Title: "Nothing yet", Modes: []Mode{Static}, Chart: slopeNoData,
				Note: "Every value is missing. The chart still renders, with \"No data\": data never makes a chart fail.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: slopePoll,
				Note: "Polls every 2 s. The data moves every 10 s, so most polls are a bodiless 304. A new bucket glides the lines to their new ends; the labels move to theirs.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: slopeSelect, Detail: slopeSelectPanel,
				Note: "Click near a column for its split, or focus the chart, move with the arrow keys and press Enter.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: slopeAutosize,
				Note: "Resize the window. The labels take up to a third of the plot on each side; on a phone the names are cut first, and the values stay whole.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: slopeAutosizeBoth,
				Note:  "The box's height comes from CSS, so the chart takes both its width and height.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: slopeThemes,
				Note: "Slot picks the colors of the lines. The labels are in the muted ink of each theme, as their place says whose they are.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "No slide: a slope chart has categories, not a time axis. The " +
			"client slides a chart whose x is time or linear (spec/spec.md §6.8.3, " +
			"rule 1). A polled one glides in place; the line page slides a chart " +
			"over SSE."},
		{Brush, "No brush: a slope chart has categories, not a time axis. The " +
			"client brushes only a chart whose x is time or linear (spec/spec.md " +
			"§6.6). The line, histogram and scatter pages brush to zoom."},
	},
}

// ---- Static -----------------------------------------------------------------

// slopeYears has five lines, three of which end close together.
func slopeYears(Frame) *plot.Chart {
	c := &plot.Chart{
		ID:     "slope-years",
		Title:  "Adults with a degree, by state",
		Height: 320,
		Y:      plot.Axis{Unit: "%"},
	}
	years := plot.Categories{"2020", "2025"}
	for _, s := range []struct {
		name     string
		from, to float64
	}{
		{"Ohio", 31, 37},
		{"Iowa", 33.5, 32},
		{"Utah", 38, 37.4},
		{"Texas", 34.4, 36.8},
		{"Maine", 35.2, 41},
	} {
		c.Marks = append(c.Marks, plot.Line{
			Name: s.name, X: years, Y: []float64{s.from, s.to},
			Points: true, EndLabels: true,
		})
	}
	return c
}

// slopeColumns has four columns.
func slopeColumns(Frame) *plot.Chart {
	quarters := plot.Categories{"Q1", "Q2", "Q3", "Q4"}
	return &plot.Chart{
		ID:    "slope-columns",
		Title: "Tickets closed per engineer",
		Marks: []plot.Mark{
			plot.Line{
				Name: "Support", X: quarters,
				Y:      []float64{61, 58, 72, 83},
				Points: true, EndLabels: true,
			},
			plot.Line{
				Name: "Billing", X: quarters,
				Y:      []float64{74, 70, 66, 59},
				Points: true, EndLabels: true,
			},
		},
	}
}

// slopeMissing has a line with one value (NaN for the other).
func slopeMissing(Frame) *plot.Chart {
	years := plot.Categories{"2020", "2025"}
	return &plot.Chart{
		ID:    "slope-missing",
		Title: "Hours a week by medium",
		Y:     plot.Axis{Unit: " h"},
		Marks: []plot.Mark{
			plot.Line{
				Name: "Television", X: years,
				Y:      []float64{19, 13},
				Points: true, EndLabels: true,
			},
			plot.Line{
				Name: "Video online", X: years,
				Y:      []float64{8, 14.5},
				Points: true, EndLabels: true,
			},
			plot.Line{
				Name: "Podcasts", X: years,
				Y:      []float64{math.NaN(), 4},
				Points: true, EndLabels: true,
			},
		},
	}
}

// slopeNoData has its columns but no values yet.
func slopeNoData(Frame) *plot.Chart {
	nan := math.NaN()
	years := plot.Categories{"2025", "2026"}
	return &plot.Chart{
		ID:    "slope-no-data",
		Title: "Survey, before the first answer",
		Marks: []plot.Mark{
			plot.Line{
				Name: "North", X: years,
				Y:      []float64{nan, nan},
				Points: true, EndLabels: true,
			},
			plot.Line{
				Name: "South", X: years,
				Y:      []float64{nan, nan},
				Points: true, EndLabels: true,
			},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// slopePoll is the load of three servers an hour ago and now, in 10-second
// buckets. A poll within one bucket draws the same bytes, so it gets the
// same tag (hx.Tag) and hx.CheckPTag answers it with a bodiless 304.
func slopePoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	at := f.Now.Truncate(step)
	c := &plot.Chart{
		ID:      "slope-poll",
		Title:   "Load at " + at.In(f.Loc).Format("3:04:05 PM"),
		Animate: true, // CSS transitions carry the lines
		Y:       plot.Axis{Unit: "%", Domain: [2]float64{0, 100}},
	}
	for _, name := range []string{"web-1", "web-2", "db-1"} {
		w := liveWave("slope/"+name, plot.Times{at.Add(-time.Hour), at}, step, 50, 35)
		c.Marks = append(c.Marks, plot.Line{
			Name: name, X: plot.Categories{"An hour ago", "Now"},
			Y:      []float64{math.Round(w[0]), math.Round(w[1])},
			Points: true, EndLabels: true,
		})
	}
	return c
}

// ---- Interactive ------------------------------------------------------------

// slopeSurveys are the columns of slopeSelect, and slopeChoices its lines,
// each with its share of the answers in each survey.
var (
	slopeSurveys = plot.Categories{"Spring & summer", "Fall"}
	slopeChoices = []struct {
		name   string
		shares []float64
	}{
		{"Train", []float64{38, 51}},
		{"Car", []float64{44, 30}},
		{"Bicycle", []float64{18, 19}},
	}
)

// slopeSelect is how people travel to work in two surveys. A select sends
// the survey as hp-x.
func slopeSelect(Frame) *plot.Chart {
	c := &plot.Chart{
		ID:    "slope-select",
		Title: "How people travel to work",
		Y:     plot.Axis{Unit: "%"},
	}
	for _, s := range slopeChoices {
		c.Marks = append(c.Marks, plot.Line{
			Name: s.name, X: slopeSurveys,
			Y:      s.shares,
			Points: true, EndLabels: true,
		})
	}
	return c
}

// slopeSelectPanel draws the selected survey. hp-x comes from the browser,
// so it is matched against the chart's own columns; anything else is no
// selection (spec/spec.md §5.2).
func slopeSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	at := slices.Index(slopeSurveys, sel.X)
	if at < 0 {
		return nil
	}
	b := plot.Bar{Name: "Answers"}
	for _, s := range slopeChoices {
		b.X = append(b.X, s.name)
		b.Y = append(b.Y, s.shares[at])
	}
	return &plot.Chart{
		ID:     "slope-select-panel",
		Title:  sel.X + " by choice",
		Height: 240,
		Y:      plot.Axis{Unit: "%"},
		Marks:  []plot.Mark{b},
	}
}

// ---- Sized ------------------------------------------------------------------

// slopeCities are the marks of the sized cards.
var slopeCities = []plot.Mark{
	plot.Line{
		Name: "Santa Cruz de Tenerife", X: plot.Categories{"2015", "2025"},
		Y:      []float64{640, 910},
		Points: true, EndLabels: true,
	},
	plot.Line{
		Name: "Lisbon", X: plot.Categories{"2015", "2025"},
		Y:      []float64{820, 1420},
		Points: true, EndLabels: true,
	},
	plot.Line{
		Name: "Porto", X: plot.Categories{"2015", "2025"},
		Y:      []float64{610, 930},
		Points: true, EndLabels: true,
	},
}

// slopeAutosize is drawn at its box's width (hp-w).
func slopeAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:        "slope-autosize", // stable, so a resize morphs it in place
		Title:     "Rent, drawn " + px(w) + " px wide",
		ShowTitle: true,
		Width:     w,
		Height:    260,
		Marks:     slopeCities,
	}
}

// slopeAutosizeBoth is drawn at its box's width and height (hp-w, hp-h).
func slopeAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	return &plot.Chart{
		ID:        "slope-autosize-both",
		Title:     "Rent, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Marks:     slopeCities,
	}
}

// ---- Themes -----------------------------------------------------------------

// slopeThemes picks slots 2 and 5. Nothing here picks a color: the page's
// stylesheet (plot.Stylesheet or plot.TraceTheme's CSS) maps the slots, and
// data-theme on <html> picks light or dark.
func slopeThemes(Frame) *plot.Chart {
	x := plot.Categories{"Before", "After"}
	return &plot.Chart{
		ID:    "slope-themes",
		Title: "Errors per release",
		Marks: []plot.Mark{
			plot.Line{
				Name: "API", X: x,
				Y:      []float64{24, 9},
				Slot:   2,
				Points: true, EndLabels: true,
			},
			plot.Line{
				Name: "Web app", X: x,
				Y:      []float64{13, 16},
				Slot:   5,
				Points: true, EndLabels: true,
			},
		},
	}
}
