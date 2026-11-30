// The scatter page.
//
// TODO(variants): replace scatterPlaceholder with the scatter cards,
// modeled on line.go: static (two series, labeled points), live (dots
// over a sliding time window over SSE, polling), select to a detail
// panel (mode xy, spec/spec.md §3.5), brush to zoom on a linear x (the
// Zoom's Floats), autosize (width, and both) and themes. Then drop Stub:
// every mode must be a card or a Gap.
package main

import "github.com/ironystock/hyperplot/plot"

// scatterPage registers the scatter cards.
var scatterPage = Page{
	Slug:  "scatter",
	Title: "Scatter",
	Lede:  "Dots on two numeric axes, with and without labels.",
	File:  "scatter.go",
	Stub:  true,
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Scatter", Modes: []Mode{Static}, Chart: scatterPlaceholder,
				Note: "A placeholder: the scatter variants come here.",
			},
		}},
	},
}

// scatterPlaceholder draws Dot marks over Floats.
func scatterPlaceholder(Frame) *plot.Chart {
	kb, ms := make(plot.Floats, 40), make([]float64, 40)
	for i := range kb {
		kb[i] = round1(1 + 99*noise("kb", int64(i)))
		ms[i] = round1(20 + 1.8*kb[i] + 40*noise("ms", int64(i)))
	}
	return &plot.Chart{
		ID:    "scatter-placeholder",
		Title: "Latency against payload size",
		X:     plot.Axis{Label: "payload, KB", Zero: true},
		Y:     plot.Axis{Label: "ms", Unit: " ms", Zero: true},
		Marks: []plot.Mark{plot.Dot{Name: "requests", X: kb, Y: ms}},
	}
}
