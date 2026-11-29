// The bar page.
//
// TODO(variants): replace barPlaceholder with the bar cards, modeled on
// line.go: static (single, grouped, grouped and stacked with negatives),
// live by polling with content tags (bars morph their heights in place),
// select to a detail panel, autosize (width, and both) and themes. Bars
// take Categories only, a band axis, so the two gaps below stay. Then
// drop Stub: every mode must be a card or a Gap.
package main

import "github.com/ironystock/hyperplot/plot"

// barPage registers the bar cards.
var barPage = Page{
	Slug:  "bar",
	Title: "Bar",
	Lede:  "Bars over categories: single, grouped and stacked.",
	File:  "bar.go",
	Stub:  true,
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Bars", Modes: []Mode{Static}, Chart: barPlaceholder,
				Note: "A placeholder: the bar variants come here.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "bars: no slide, band axis. A Bar's x is Categories, drawn " +
			`with data-hp-x="band", and the client slides only a time or ` +
			"linear x (spec/spec.md §6.8.3, rule 1). Polled bars still morph."},
		{Brush, "bars: no brush, band axis. The client brushes only a chart " +
			"whose x is time or linear (spec/spec.md §6.6)."},
	},
}

// barPlaceholder draws one column per category.
func barPlaceholder(Frame) *plot.Chart {
	components := plot.Categories{"parser", "renderer", "client", "docs", "build"}
	open := []float64{14, 23, 9, 31, 6}
	return &plot.Chart{
		ID:    "bar-placeholder",
		Title: "Open issues by component",
		Y:     plot.Axis{Unit: " issues"},
		Marks: []plot.Mark{
			plot.Bar{Name: "open issues", X: components, Y: open},
		},
	}
}
