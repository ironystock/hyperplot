// The compact page: sparklines and tables.
//
// TODO(variants): replace compactPlaceholder with the compact cards,
// modeled on line.go: static (sparklines with and without an area, a gap,
// a data table open under a chart), live sparklines by polling with
// content tags, autosize (a sparkline row that takes its box's width, and
// both) and themes. Sparklines are svg.hp-spark, not charts, so the gaps
// below stay unless a chart card (a data table's chart, say) covers the
// mode; build refuses a gap that a card shows. Then drop Stub: every mode
// must be a card or a Gap.
package main

import "github.com/ironystock/hyperplot/plot"

// compactPage registers the compact cards.
var compactPage = Page{
	Slug:  "compact",
	Title: "Compact",
	Lede:  "Sparklines for tiles and table rows, and charts as tables.",
	File:  "compact.go",
	Stub:  true,
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Sparklines", Modes: []Mode{Static}, Sparks: compactPlaceholder,
				Note: "A placeholder: the compact variants come here.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "sparklines: no slide. svg.hp-spark is not a chart " +
			"(spec/spec.md §6.4) and has no data-hp-x, and the client slides " +
			"only a time or linear x (§6.8.3, rule 1)."},
		{Select, "sparklines: no select. The client reads and selects only " +
			"svg.hp charts (spec/spec.md §6.4); a sparkline has no hover rows."},
		{Brush, "sparklines: no brush. The client brushes only svg.hp charts " +
			"with a time or linear x (spec/spec.md §6.4, §6.6)."},
	},
}

// compactPlaceholder draws three sparklines. Label and Unit make each
// one's accessible name; a NaN breaks the line.
func compactPlaceholder(Frame) []plot.Sparkline {
	return []plot.Sparkline{
		{Label: "Requests per second", Values: wave("rps", 30, 820, 140), Area: true},
		{Label: "p95 latency", Unit: " ms", Values: wave("p95", 30, 180, 30)},
		{Label: "Error rate", Unit: "%", Values: wave("errors", 30, 1.2, 0.6)},
	}
}
