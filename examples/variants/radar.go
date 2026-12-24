// The radar page: a few items compared over the same handful of scores, as
// closed outlines over spokes, in every mode the extension gives them. A
// Radar is a chart of hover mode el (spec/spec.md §3.5.1): the pointer
// reads the spoke it is nearest to, and the chart can be polled, selected,
// sized and themed, but not brushed or slid (the Gaps below). Each card
// names one func of this file, which the page shows beside the chart it
// returns.
package main

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// radarPage registers the radar cards.
var radarPage = Page{
	Slug:  "radar",
	Title: "Radar",
	Lede: "The shape of a few items over the same three to twelve scores, one " +
		"spoke each: polled, selected, sized to their box and themed. All " +
		"spokes share one scale. To compare values, use bars.",
	File: "radar.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Two outlines", Modes: []Mode{Static}, Chart: radarScores,
				Note: "Point anywhere near a spoke and the tooltip reads every series on it. The arrow keys go around the spokes. Y.Domain fixes the rim at 100, so scores keep their distance from the center from one chart to the next.",
			},
			{
				Title: "A filled outline", Modes: []Mode{Static}, Chart: radarFill,
				Note: "Fill washes the inside. It is off by default, since an area exaggerates differences and one wash covers another; it suits a single series best.",
			},
			{
				Title: "Zero, missing and past the rim", Modes: []Mode{Static}, Chart: radarMissing,
				Note: "Battery has no value (NaN), so the outline breaks there; Repair is 0, a dot at the center. Camera is 112 on a scale that ends at 100: it is drawn on the rim, and its tooltip says 112.",
			},
			{
				Title: "Five outlines, twelve spokes", Modes: []Mode{Static}, Chart: radarMany,
				Note: "The most a radar takes, and more than most readers can follow. The first three colors are easy to tell apart; beyond them, small multiples read better.",
			},
			{
				Title: "Long names", Modes: []Mode{Static}, Chart: radarNames,
				Note: "Names wrap onto two lines (WrapLabels) and one that still doesn't fit is cut, so the outlines keep their room. The tooltip and the table give every name in full.",
			},
			{
				Title: "Three spokes, no spokes drawn", Modes: []Mode{Static}, Chart: radarThree,
				Note: "Three is the least that makes a shape. X.NoGrid leaves the spokes out. Without a Domain the scale runs from 0 to a round number past the largest value.",
			},
			{
				Title: "Nothing to draw", Modes: []Mode{Static}, Chart: radarNoData,
				Note: "Spokes without a single value. The chart still renders, with \"No data\": data never makes a chart fail.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: radarPoll,
				Note: "Polls every 2 s. The data moves every 10 s, so most polls are a bodiless 304; a new bucket reshapes the outlines in place. The Domain is fixed, so the rim always means the same.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: radarSelect, Detail: radarSelectPanel,
				Note: "Click near a spoke for the weeks behind its scores, or focus the chart, move with the arrow keys and press Enter. Click on an outline or a dot and the panel shows that service alone.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: radarAutosize,
				Note: "Resize the window: the radar stays round and takes the room its box leaves. Names are cut or left out before the radar gets too small.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: radarAutosizeBoth,
				Note:  "The box's height comes from CSS, and the radar fits the shorter side.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: radarThemes,
				Note: "Three series in the palette's first three colors. The stylesheet and data-theme draw the outlines, the rings and the spokes.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "No slide: a radar has no x axis. The client slides a chart whose " +
			"x is time or linear (spec/spec.md §6.8.3, rule 1). A polled radar's " +
			"outlines change shape in place instead; the line page slides a chart " +
			"over SSE."},
		{Brush, "No brush: a radar has no x axis. The client brushes only a chart " +
			"whose x is time or linear (spec/spec.md §6.6). The line, histogram " +
			"and scatter pages brush to zoom."},
	},
}

// ---- Static -----------------------------------------------------------------

// radarScores compares two laptops on six scores out of 100.
func radarScores(Frame) *plot.Chart {
	aspects := plot.Categories{
		"Speed", "Display", "Battery", "Weight", "Keyboard", "Price",
	}
	return &plot.Chart{
		ID:    "radar-scores",
		Title: "Two laptops, scores out of 100",
		X:     plot.Axis{Label: "Aspect"}, // heads the table's first column
		Y:     plot.Axis{Domain: [2]float64{0, 100}},
		Marks: []plot.Mark{
			plot.Radar{Name: "Air", X: aspects, Y: []float64{64, 78, 92, 95, 71, 58}},
			plot.Radar{Name: "Pro", X: aspects, Y: []float64{96, 93, 74, 52, 80, 31}},
		},
	}
}

// radarFill is one series with a wash.
func radarFill(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "radar-fill",
		Title: "What the team says it knows, 0 to 5",
		Y:     plot.Axis{Domain: [2]float64{0, 5}, Ticks: 5},
		Marks: []plot.Mark{
			plot.Radar{
				Name: "Team average",
				X: plot.Categories{
					"Go", "SQL", "Frontend", "Linux", "Networks", "Testing", "Writing",
				},
				Y:    []float64{4.4, 3.8, 2.1, 3.9, 2.6, 4.1, 3.2},
				Fill: true,
			},
		},
	}
}

// radarMissing has a spoke without a value (NaN), one at zero and one past
// the end of the scale. None is an error.
func radarMissing(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "radar-missing",
		Title: "A phone under test",
		Y:     plot.Axis{Domain: [2]float64{0, 100}},
		Marks: []plot.Mark{
			plot.Radar{
				Name: "Score",
				X: plot.Categories{
					"Camera", "Screen", "Battery", "Speed", "Sound", "Repair",
				},
				Y: []float64{112, 81, math.NaN(), 74, 66, 0},
			},
		},
	}
}

// radarMany is the largest radar there is: five series, twelve spokes.
func radarMany(Frame) *plot.Chart {
	months := plot.Categories{
		"Jan", "Feb", "Mar", "Apr", "May", "Jun",
		"Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
	}
	c := &plot.Chart{
		ID:     "radar-many",
		Title:  "Occupied rooms by month",
		Height: 360,
		Y:      plot.Axis{Domain: [2]float64{0, 100}, Unit: "%"},
	}
	for i, hotel := range []string{"Harbor", "Station", "Park", "Airport", "Old Town"} {
		ys := make([]float64, len(months))
		for m := range ys {
			season := math.Cos(2 * math.Pi * (float64(m) - 6 - float64(i)) / 12)
			ys[m] = math.Round(62 + 24*season + 10*noise(hotel, int64(m)))
		}
		c.Marks = append(c.Marks, plot.Radar{Name: hotel, X: months, Y: ys})
	}
	return c
}

// radarNames has names too long for the room beside a radar.
func radarNames(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "radar-names",
		Title: "Supplier review, 1 to 10",
		X:     plot.Axis{WrapLabels: true},
		Y:     plot.Axis{Domain: [2]float64{0, 10}},
		Marks: []plot.Mark{
			plot.Radar{
				Name: "Northwind",
				X: plot.Categories{
					"Price", "Quality of the goods received",
					"Delivery on the day promised",
					"Answers to questions", "Environmental and labor standards",
				},
				Y: []float64{6, 9, 7, 8, 5},
			},
		},
	}
}

// radarThree is the smallest shape, over rings alone.
func radarThree(Frame) *plot.Chart {
	parts := plot.Categories{"Build", "Test", "Deploy"}
	return &plot.Chart{
		ID:    "radar-three",
		Title: "Minutes per release",
		X:     plot.Axis{NoGrid: true}, // no spokes
		Y:     plot.Axis{Unit: " min"},
		Marks: []plot.Mark{
			plot.Radar{Name: "Before", X: parts, Y: []float64{14, 31, 9}},
			plot.Radar{Name: "After", X: parts, Y: []float64{8, 12, 7}},
		},
	}
}

// radarNoData is a radar before the first score.
func radarNoData(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "radar-no-data",
		Title: "Scores, before the first review",
		Marks: []plot.Mark{
			plot.Radar{
				Name: "Score",
				X:    plot.Categories{"Design", "Code", "Docs", "Tests"},
				Y:    []float64{math.NaN(), math.NaN(), math.NaN(), math.NaN()},
			},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// radarPoll is the health of two regions in 10-second buckets. A poll
// within one bucket draws the same bytes, so it gets the same tag (hx.Tag)
// and hx.CheckPTag answers it with a bodiless 304.
func radarPoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	at := plot.Times{f.Now.Truncate(step)}
	checks := plot.Categories{"CPU", "Memory", "Disk", "Network", "Queue", "Threads"}
	c := &plot.Chart{
		ID:      "radar-poll",
		Title:   "Load by resource at " + at[0].In(f.Loc).Format("3:04:05 PM"),
		Animate: true, // CSS transitions carry the changes
		Y:       plot.Axis{Domain: [2]float64{0, 100}, Unit: "%"},
	}
	for _, region := range []string{"eu-west", "us-east"} {
		ys := make([]float64, len(checks))
		for i, check := range checks {
			ys[i] = liveWave("radar/"+region+"/"+check, at, step, 55, 50)[0]
		}
		c.Marks = append(c.Marks, plot.Radar{Name: region, X: checks, Y: ys})
	}
	return c
}

// ---- Interactive ------------------------------------------------------------

// radarServices and radarGoals are the series and spokes of radarSelect,
// and radarWeeks the bars of its panel.
var (
	radarServices = []string{"Checkout", "Search"}
	radarGoals    = plot.Categories{"Uptime", "Speed", "Errors & retries", "Support", "Cost"}
	radarWeeks    = plot.Categories{"Week 1", "Week 2", "Week 3", "Week 4"}
)

// radarByWeek returns a service's scores for a goal in each week.
// radarSelect draws their mean, and radarSelectPanel the weeks.
func radarByWeek(service, goal string) []float64 {
	ys := make([]float64, len(radarWeeks))
	for w := range ys {
		ys[w] = math.Round(40 + 45*noise(service+goal, -1) + 15*noise(service+goal, int64(w)))
	}
	return ys
}

// radarSelect is a month of scores for two services. A select sends the
// spoke as hp-x, and the service as hp-series when the click was on its
// outline or a dot.
func radarSelect(Frame) *plot.Chart {
	c := &plot.Chart{
		ID:    "radar-select",
		Title: "Service scores, mean of four weeks",
		Y:     plot.Axis{Domain: [2]float64{0, 100}},
	}
	for _, service := range radarServices {
		ys := make([]float64, len(radarGoals))
		for i, goal := range radarGoals {
			for _, v := range radarByWeek(service, goal) {
				ys[i] += v / float64(len(radarWeeks))
			}
		}
		c.Marks = append(c.Marks, plot.Radar{Name: service, X: radarGoals, Y: ys})
	}
	return c
}

// radarSelectPanel draws the weeks behind a spoke, for the clicked service
// or for both. hp-x and hp-series come from the browser, so they are
// matched against the chart's own names; anything else is no selection
// (spec/spec.md §5.2).
func radarSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	if !slices.Contains(radarGoals, sel.X) {
		return nil
	}
	c := &plot.Chart{
		ID:    "radar-select-panel",
		Title: sel.X + " by week",
		Y:     plot.Axis{Domain: [2]float64{0, 100}},
	}
	for i, service := range radarServices {
		if sel.Series == "" || sel.Series == service {
			c.Marks = append(c.Marks, plot.Bar{
				Name: service, X: radarWeeks, Y: radarByWeek(service, sel.X),
				Slot: i + 1, // the color it has in the radar, alone or not
			})
		}
	}
	if len(c.Marks) == 0 {
		return nil
	}
	return c
}

// ---- Sized ------------------------------------------------------------------

// radarReview is the mark of the sized cards.
var radarReview = plot.Radar{
	Name: "Rating",
	X:    plot.Categories{"Food", "Service", "Comfort", "Quiet", "Value"},
	Y:    []float64{4.6, 4.1, 3.2, 2.4, 3.8},
}

// radarAutosize is drawn at its box's width (hp-w).
func radarAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:        "radar-autosize", // stable, so a resize morphs it in place
		Title:     "Restaurant rating, drawn " + px(w) + " px wide",
		ShowTitle: true,
		Width:     w,
		Y:         plot.Axis{Domain: [2]float64{0, 5}},
		Marks:     []plot.Mark{radarReview},
	}
}

// radarAutosizeBoth is drawn at its box's width and height (hp-w, hp-h).
func radarAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	return &plot.Chart{
		ID:        "radar-autosize-both",
		Title:     "Restaurant rating, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Y:         plot.Axis{Domain: [2]float64{0, 5}},
		Marks:     []plot.Mark{radarReview},
	}
}

// ---- Themes -----------------------------------------------------------------

// radarThemes has three series. Nothing here picks a color: the page's
// stylesheet (plot.Stylesheet or plot.TraceTheme's CSS) maps the slots, and
// data-theme on <html> picks light or dark.
func radarThemes(Frame) *plot.Chart {
	tastes := plot.Categories{"Sweet", "Sour", "Bitter", "Body", "Aroma", "Finish"}
	return &plot.Chart{
		ID:    "radar-themes",
		Title: "Three coffees, tasted blind",
		Y:     plot.Axis{Domain: [2]float64{0, 10}},
		Marks: []plot.Mark{
			plot.Radar{Name: "Ethiopia", X: tastes, Y: []float64{7, 8, 3, 4, 9, 7}},
			plot.Radar{Name: "Brazil", X: tastes, Y: []float64{8, 3, 5, 8, 6, 6}},
			plot.Radar{Name: "Sumatra", X: tastes, Y: []float64{4, 2, 8, 9, 5, 8}},
		},
	}
}
