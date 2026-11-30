// The compact page: sparklines for tiles and table rows, and charts read
// as tables. A sparkline is svg.hp-spark, not a chart (spec/spec.md
// §6.4): no axes, tooltip or gestures, an accessible name instead. The
// charts here are for their tables: a live one the client keeps open and
// at its end, an empty one, and one of untrusted text. Each card names
// one func of this file, which the page shows beside what it draws.
package main

import (
	"cmp"
	"math"
	"time"

	"github.com/ironystock/hyperplot/plot"
)

// compactPage registers the compact cards.
var compactPage = Page{
	Slug:  "compact",
	Title: "Compact",
	Lede: "Sparklines for tiles and table rows, and charts read as tables: " +
		"a live table, an empty chart and untrusted text.",
	File: "compact.go",
	Sections: []Section{
		{Title: "Sparklines", Cards: []Card{
			{
				Title: "Label and Unit", Modes: []Mode{Static}, Sparks: compactSparklines,
				Note: "Label and Unit make each sparkline's accessible name: its first, lowest, highest and last values. Area adds the wash.",
			},
			{
				Title: "Gaps and no data", Modes: []Mode{Static}, Sparks: compactMissing,
				Note: "A missing value breaks the line. With no value at all a sparkline draws nothing and is named \"no data\".",
			},
		}},
		{Title: "Tables", Cards: []Card{
			{
				Title: "An empty chart", Modes: []Mode{Static}, Chart: compactEmpty,
				Note: "No readings yet: the plot and its description say No data, and the table has no rows.",
			},
			{
				Title: "Untrusted text", Modes: []Mode{Static}, Chart: compactUntrusted,
				Note: "Names that look like markup are drawn as text, in the chart, its tooltips and its table. Open the table to see them.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "A live table, kept open and followed", Modes: []Mode{Poll}, Chart: compactLiveTable,
				Note: "A row every 10 s. Open View as table and scroll to its end: each poll's morph keeps it open, and at its end as rows arrive.",
			},
			{
				Title: "Live sparklines", Modes: []Mode{Poll}, Sparks: compactLiveSparks,
				Note: "Polls every 2 s. The values move every 10 s, so most polls are a bodiless 304.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Sparks: compactAutosize,
				Note: "Resize the window: the sparklines are drawn again to fill the table's width.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Sparks: compactAutosizeBoth,
				Note:   "The box's height comes from CSS: two tall sparklines share it, as in a stat tile.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Sparks: compactThemes,
				Note: "A sparkline is slot 1 of the chart stylesheet: data-theme and the palette color it, and the surface color rings its end dot.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "No slide: sparklines cannot slide, and the live table grows. A " +
			"sparkline is svg.hp-spark, not a chart (spec/spec.md §6.4), with no " +
			"data-hp-x to slide (§6.8.3, rule 1), and the live table's chart fills a " +
			"fixed ten minutes rather than sliding. The line page slides a chart over SSE."},
		{Select, "No select: this page's charts are here for their tables, and " +
			"sparklines cannot be selected. The client selects only svg.hp charts " +
			"(spec/spec.md §6.4), and a sparkline has no hover rows. The line and " +
			"scatter pages select a point."},
		{Brush, "No brush: this page's charts are here for their tables, and " +
			"sparklines cannot be brushed. The client brushes only svg.hp charts with " +
			"a time or linear x (spec/spec.md §6.4, §6.6). The line and scatter pages " +
			"brush to zoom."},
	},
}

// ---- Sparklines -------------------------------------------------------------

// compactSparklines draws four sparklines. Label and Unit make each one's
// accessible name ("p95 latency: first 187 ms, min 152.3 ms, …"), so a
// reader hears what a sighted reader sees; Area adds a wash under the line.
func compactSparklines(Frame) []plot.Sparkline {
	return []plot.Sparkline{
		{Label: "Requests per second", Values: wave("rps", 30, 820, 140), Area: true},
		{Label: "p95 latency", Unit: " ms", Values: wave("p95", 30, 180, 30)},
		{Label: "Error rate", Unit: "%", Values: wave("errors", 30, 1.2, 0.6)},
		{Label: "Queue depth", Values: wave("queue", 30, 40, 30), Area: true},
	}
}

// compactMissing draws sparklines with missing values. A NaN breaks the
// line, a lone value between two gaps is a dot (a zero-length segment
// with round caps), and a sparkline with no finite value draws no line
// and is named "…: no data".
func compactMissing(Frame) []plot.Sparkline {
	gaps := wave("temp", 30, 21, 3)
	for _, i := range []int{8, 9, 10, 12, 13, 22} {
		gaps[i] = math.NaN() // the sensor was offline
	}
	nan := math.NaN()
	return []plot.Sparkline{
		{Label: "Temperature, with outages", Unit: " °C", Values: gaps},
		{Label: "One reading", Unit: " °C", Values: []float64{nan, nan, 19.5, nan}},
		{Label: "Offline sensor", Unit: " °C", Values: []float64{nan, nan, nan}},
		{Label: "New sensor", Unit: " °C"}, // no values yet
	}
}

// ---- Tables -----------------------------------------------------------------

// compactEmpty is a chart with a series but no readings yet. The plot
// says "No data", so does the generated description, and the table keeps
// its caption and header with no rows (spec/spec.md §3.8).
func compactEmpty(Frame) *plot.Chart {
	return &plot.Chart{
		ID:     "compact-empty",
		Title:  "Errors today",
		Height: 200,
		Y:      plot.Axis{Unit: " errors", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "errors", X: plot.Times{}, Y: nil},
		},
	}
}

// compactUntrusted draws names that often come from users: the title,
// categories, series names and unit here look like markup. hyperplot
// escapes every one in the SVG, the hover metadata and the table, and
// html/template escapes the page around them (spec/spec.md §3.6).
func compactUntrusted(Frame) *plot.Chart {
	teams := plot.Categories{
		`<script>alert(1)</script>`,
		`<img src=x onerror=alert(1)>`,
		`"Quotes" & 'apostrophes'`,
		`</table></details>`,
		`Ünïcödé ✓ 🙂`,
	}
	this, past := []float64{42, 17, 33, 8, 25}, []float64{35, 21, 30, 12, 19}
	return &plot.Chart{
		ID:     "compact-untrusted",
		Title:  `Votes by team, <b>"live"</b> & unfiltered`,
		Height: 260,
		Y:      plot.Axis{Unit: ` <votes>`},
		Marks: []plot.Mark{
			plot.Bar{Name: `<i>this</i> week`, X: teams, Y: this},
			plot.Bar{Name: `last & "week"`, X: teams, Y: past},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// compactLiveTable is the current ten minutes, a row every 10 seconds:
// the x domain is the whole period and the rows grow into it, then a new
// period starts. A poll morphs the new rows in by their stable ids
// (spec/spec.md §4.1); the client keeps the table's <details> as the
// reader left it, and keeps a table scrolled to its end at its end
// (§6.8.7). A poll in the same bucket gets a bodiless 304.
func compactLiveTable(f Frame) *plot.Chart {
	const step = 10 * time.Second
	from := f.Now.Truncate(10 * time.Minute)
	var xs plot.Times
	for t := from; !t.After(f.Now); t = t.Add(step) {
		xs = append(xs, t)
	}
	queued := liveWave("queued", xs, step, 60, 40)
	running := liveWave("running", xs, step, 24, 10)
	return &plot.Chart{
		ID:       "compact-live-table",
		Title:    "Jobs queued and running, this ten minutes",
		Height:   220,
		Location: f.Loc,
		X:        plot.Axis{TimeDomain: [2]time.Time{from, from.Add(10 * time.Minute)}},
		Y:        plot.Axis{Unit: " jobs", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "queued", X: xs, Y: queued, Points: true},
			plot.Line{Name: "running", X: xs, Y: running, Points: true},
		},
	}
}

// compactLiveSparks is the last five minutes in 10-second buckets. Each
// bucket's value is a function of the bucket alone, so a poll within one
// bucket draws the same bytes and gets a 304 (hx.Tag, hx.CheckPTag).
// hx-plot.js leaves sparklines alone: the morph alone updates them.
func compactLiveSparks(f Frame) []plot.Sparkline {
	const step = 10 * time.Second
	xs := window(f.Now, 5*time.Minute, step)[1:] // a sparkline clips nothing
	rps := liveWave("rps", xs, step, 820, 300)
	p95 := liveWave("p95", xs, step, 180, 60)
	open := liveWave("connections", xs, step, 420, 160)
	return []plot.Sparkline{
		{Label: "Requests per second", Values: rps, Area: true},
		{Label: "p95 latency", Unit: " ms", Values: p95},
		{Label: "Open connections", Values: open},
	}
}

// ---- Sized ------------------------------------------------------------------

// compactAutosize draws each sparkline at its box's width (hp-w) less
// the label and value columns, so the table fills the box; never under
// 60 px. The box reports its own width, not the cell's: hence the
// arithmetic.
func compactAutosize(f Frame) []plot.Sparkline {
	w := cmp.Or(f.Width, 640) // the default until the first request
	spark := max(60, math.Round(w-300))
	rps, p95 := wave("rps", 60, 820, 140), wave("p95", 60, 180, 30)
	return []plot.Sparkline{
		{Label: "Requests per second", Values: rps, Width: spark, Area: true},
		{Label: "p95 latency", Unit: " ms", Values: p95, Width: spark},
	}
}

// compactAutosizeBoth draws two sparklines that share their box's width
// and height (hp-w, hp-h): the width less the text columns, and half the
// height less the header row and the cells' padding; never under 10 px.
// Only a box whose height CSS sets may report it (app.css .box-both).
func compactAutosizeBoth(f Frame) []plot.Sparkline {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	sw, sh := max(60, math.Round(w-300)), max(10, math.Round((h-64)/2))
	rps, p95 := wave("rps", 60, 820, 140), wave("p95", 60, 180, 30)
	return []plot.Sparkline{
		{Label: "Requests per second", Values: rps, Width: sw, Height: sh, Area: true},
		{Label: "p95 latency", Unit: " ms", Values: p95, Width: sw, Height: sh},
	}
}

// ---- Themes -----------------------------------------------------------------

// compactThemes draws sparklines with and without an area. Like a chart's
// series, a sparkline is a slot class (hp-s1), so the page's stylesheet
// (plot.Stylesheet or plot.TraceTheme's CSS) and data-theme color it.
func compactThemes(Frame) []plot.Sparkline {
	return []plot.Sparkline{
		{Label: "CPU", Unit: "%", Values: wave("cpu", 30, 45, 30), Area: true},
		{Label: "Memory", Unit: " GB", Values: wave("mem", 30, 6, 2)},
	}
}
