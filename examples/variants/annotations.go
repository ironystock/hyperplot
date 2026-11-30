// The annotations page.
//
// TODO(variants): replace annotationsPlaceholder with the annotation
// cards, modeled on line.go: static (thresholds with RuleY, rules beside
// bars and areas, fixed domains and custom formats on other marks), live
// (a threshold over a sliding window over SSE, polling), select, brush to
// zoom with the rules kept, autosize (width, and both) and themes. Then
// drop Stub: every mode must be a card or a Gap.
package main

import "github.com/ironystock/hyperplot/plot"

// annotationsPage registers the annotation cards.
var annotationsPage = Page{
	Slug:  "annotations",
	Title: "Annotations",
	Lede:  "Reference lines, fixed domains and your own formats.",
	File:  "annotations.go",
	Stub:  true,
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Thresholds", Modes: []Mode{Static}, Chart: annotationsPlaceholder,
				Note: "A placeholder: the annotation variants come here.",
			},
		}},
	},
}

// annotationsPlaceholder adds RuleY marks: reference lines for targets
// and thresholds. They take no color slot and no legend entry.
func annotationsPlaceholder(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "annotations-placeholder",
		Title: "Checkout latency against its objectives",
		Y:     plot.Axis{Label: "ms", Unit: " ms", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "p95", X: hours(24), Y: wave("checkout", 24, 210, 90)},
			plot.RuleY{Y: 250, Label: "250 ms objective"},
			plot.RuleY{Y: 400, Label: "page the on-call"},
		},
	}
}
