// The area page.
//
// TODO(variants): replace areaPlaceholder with the area cards, modeled on
// line.go: static (one area, stacked areas, a band across zero with
// Area.Base), live (a sliding window over SSE, polling with content
// tags), select to a detail panel, brush to zoom on a time x, autosize
// (width, and both) and themes. Then drop Stub: every mode must be a card
// or a Gap.
package main

import "github.com/ironystock/hyperplot/plot"

// areaPage registers the area cards.
var areaPage = Page{
	Slug:  "area",
	Title: "Area",
	Lede:  "Filled areas: one series, stacked series and bands.",
	File:  "area.go",
	Stub:  true,
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Area", Modes: []Mode{Static}, Chart: areaPlaceholder,
				Note: "A placeholder: the area variants come here.",
			},
		}},
	},
}

// areaPlaceholder draws one area: a light wash under a 2 px line. Charts
// with areas or bars always include zero on y.
func areaPlaceholder(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "area-placeholder",
		Title: "Egress bandwidth, last two days",
		Y:     plot.Axis{Label: "Mbit/s", Unit: " Mbit/s"},
		Marks: []plot.Mark{
			plot.Area{Name: "egress", X: hours(48), Y: wave("egress", 48, 420, 160)},
		},
	}
}
