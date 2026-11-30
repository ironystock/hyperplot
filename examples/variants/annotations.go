// The annotations page: reference lines (RuleY) for targets and
// thresholds, fixed domains and your own formats, beside lines, bars and
// areas, in every mode the extension gives a chart. Each card names one
// func of this file, which the page shows beside the chart it returns
// (source.go). A func's name in kebab case is its chart's ID and its
// card's id.
package main

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// annotationsPage registers the annotation cards. A card lists the modes
// it demonstrates; the framework (variants.go) wires each one and checks
// the claim against the chart it draws.
var annotationsPage = Page{
	Slug:  "annotations",
	Title: "Annotations",
	Lede: "Reference lines for targets and thresholds, fixed domains and your own " +
		"formats, on lines, bars and areas; streamed, polled, selected, brushed, " +
		"sized and themed.",
	File: "annotations.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Thresholds", Modes: []Mode{Static}, Chart: annotationsThresholds,
				Note: "Rules take no color slot and no legend entry. The 400 ms rule lies above the data, and the fitted y axis stretches to show it.",
			},
			{
				Title: "A target over bars", Modes: []Mode{Static}, Chart: annotationsTarget,
				Note: "One rule across every band: the label sits above its right end.",
			},
			{
				Title: "An average over an area", Modes: []Mode{Static}, Chart: annotationsAverage,
				Note: "The rule's value and label are computed from the data in the func. The chart's description names it; the table does not list it.",
			},
			{
				Title: "Fixed domains", Modes: []Mode{Static}, Chart: annotationsFixedDomain,
				Note: "Y is fixed at 0–100% and x at the whole week while the data stops on Thursday. The 110% rule lies outside the fixed domain, so it is not drawn.",
			},
			{
				Title: "Your own formats", Modes: []Mode{Static}, Chart: annotationsFormats,
				Note: "Axis.Format writes the ticks, the tooltips and the table in dollars; the rule's label is plain text, so it calls the same func.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "A threshold under a sliding window", Modes: []Mode{Slide}, Chart: annotationsStream,
				Note: "The line slides left a second at a time. A rule is not one of the elements that slide, and Y is fixed, so the threshold never moves.",
			},
			{
				Title: "Polled bars under a capacity rule", Modes: []Mode{Poll}, Chart: annotationsPoll,
				Note: "Polls every 2 s; every 10 s the bars are redrawn at their new heights, under a rule that stays at 100.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: annotationsSelect, Detail: annotationsSelectDetail,
				Note: "Click a point, or focus the chart, move with the arrow keys and press Enter. Rules have no points: the detail is the hour's.",
			},
			{
				Title: "Brush to zoom, rules kept", Modes: []Mode{Static, Brush}, Chart: annotationsBrush,
				Note: "Drag across the chart, or mark a range with Shift and the arrow keys and press Enter. The rules count in the fitted y domain, so they stay in view at every zoom.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: annotationsAutosize,
				Note: "Resize the window: the rule spans the plot at every width, its label at the right end.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: annotationsAutosizeBoth,
				Note:  "The box's height comes from CSS, so the chart takes both its width and height.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: annotationsThemes,
				Note: "A rule is drawn in the text color at half opacity, its label muted on a halo of the surface color: the stylesheet and data-theme pick them.",
			},
		}},
	},
}

// ---- Static -----------------------------------------------------------------

// annotationsThresholds adds RuleY marks: reference lines for an
// objective and a paging threshold. They take no color slot and no legend
// entry, and an unfixed y domain stretches to include them.
func annotationsThresholds(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "annotations-thresholds",
		Title: "Checkout latency against its objectives",
		Y:     plot.Axis{Label: "ms", Unit: " ms", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "p95", X: hours(24), Y: wave("checkout", 24, 210, 90)},
			plot.RuleY{Y: 250, Label: "250 ms objective"},
			plot.RuleY{Y: 400, Label: "page the on-call"},
		},
	}
}

// annotationsTarget draws a rule over bars: a weekly target across every
// category of a band axis.
func annotationsTarget(Frame) *plot.Chart {
	agents := plot.Categories{"Ana", "Ben", "Chi", "Dev", "Eli", "Fay"}
	closed := []float64{46, 38, 52, 29, 41, 35}
	return &plot.Chart{
		ID:    "annotations-target",
		Title: "Tickets closed this week by agent",
		Y:     plot.Axis{Unit: " tickets"},
		Marks: []plot.Mark{
			plot.Bar{Name: "closed", X: agents, Y: closed},
			plot.RuleY{Y: 40, Label: "target 40"},
		},
	}
}

// annotationsAverage computes a rule from the data: the mean, drawn over
// the area it summarizes and labeled with its value.
func annotationsAverage(Frame) *plot.Chart {
	ys := wave("egress", 48, 420, 160)
	var sum float64
	for _, v := range ys {
		sum += v
	}
	mean := math.Round(sum / float64(len(ys)))
	label := "mean " + strconv.FormatFloat(mean, 'f', -1, 64) + " Mbit/s"
	return &plot.Chart{
		ID:    "annotations-average",
		Title: "Egress bandwidth against its mean",
		Y:     plot.Axis{Label: "Mbit/s", Unit: " Mbit/s"},
		Marks: []plot.Mark{
			plot.Area{Name: "egress", X: hours(48), Y: ys},
			plot.RuleY{Y: mean, Label: label},
		},
	}
}

// annotationsFixedDomain fixes both axes: y at 0–100%, x at the whole
// week while the data stops on Thursday. A rule outside a fixed y domain
// is not drawn, so the 110% one is left out (and out of the description).
func annotationsFixedDomain(Frame) *plot.Chart {
	week := [2]time.Time{start, start.AddDate(0, 0, 7)}
	used := wave("disk", 84, 62, 24) // 3½ days of hourly readings
	return &plot.Chart{
		ID:    "annotations-fixed-domain",
		Title: "Disk use this week",
		X:     plot.Axis{TimeDomain: week},
		Y:     plot.Axis{Label: "%", Unit: "%", Domain: [2]float64{0, 100}},
		Marks: []plot.Mark{
			plot.Area{Name: "disk", X: hours(84), Y: used},
			plot.RuleY{Y: 90, Label: "alert"},
			plot.RuleY{Y: 110, Label: "never drawn"}, // outside the domain
		},
	}
}

// annotationsFormats writes dollars: Format is used for the ticks, the
// tooltips, the table and the description. A rule's Label is plain text,
// so it calls the same func to match the axis.
func annotationsFormats(Frame) *plot.Chart {
	dollars := func(v float64) string {
		if v == 0 {
			return "$0"
		}
		return "$" + strconv.FormatFloat(v/1000, 'f', -1, 64) + "k"
	}
	teams := plot.Categories{"web", "data", "infra", "mobile"}
	spend := []float64{18500, 42250, 36000, 12750}
	const budget = 40000
	return &plot.Chart{
		ID:    "annotations-formats",
		Title: "Cloud spend by team, March",
		Y:     plot.Axis{Format: dollars},
		Marks: []plot.Mark{
			plot.Bar{Name: "spend", X: teams, Y: spend},
			plot.RuleY{Y: budget, Label: "budget " + dollars(budget)},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// annotationsStream is the last minute of CPU, one point a second, under
// a throttling threshold. The line slides (spec/spec.md §6.8.3); the rule
// is not x-anchored, so it stays still. Y is fixed, so it never moves.
func annotationsStream(f Frame) *plot.Chart {
	end := f.Now.Truncate(time.Second)
	xs := window(end, time.Minute, time.Second)     // and one second before, clipped
	cpu := liveWave("cpu", xs, time.Second, 56, 36) // 20 to 92: inside the fixed y
	return &plot.Chart{
		ID:       "annotations-stream", // stable, so each frame morphs in place
		Title:    "CPU, last minute",
		Animate:  true,    // slide when the window moves
		Width:    f.Width, // the stream box's width (hp-w); 0 is the default
		Height:   300,
		Location: f.Loc,
		X:        plot.Axis{TimeDomain: [2]time.Time{end.Add(-time.Minute), end}},
		Y:        plot.Axis{Unit: "%", Domain: [2]float64{0, 100}},
		Marks: []plot.Mark{
			plot.Line{Name: "cpu", X: xs, Y: cpu},
			plot.RuleY{Y: 80, Label: "throttled above 80%"},
		},
	}
}

// annotationsPoll is each worker's queue depth in 10-second buckets,
// under its capacity. A poll within one bucket draws the same bytes, so
// hx.CheckPTag answers it with a bodiless 304. Y is fixed, so the rule
// stays where it is while the bars change.
func annotationsPoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	now := plot.Times{f.Now.Truncate(step)}
	workers := plot.Categories{"w1", "w2", "w3", "w4", "w5"}
	depth := make([]float64, len(workers))
	for i, w := range workers {
		depth[i] = liveWave("queue-"+w, now, step, 60, 50)[0]
	}
	return &plot.Chart{
		ID:      "annotations-poll",
		Title:   "Queue depth by worker",
		Animate: true, // the stylesheet's transitions move the bars
		Height:  280,
		Y:       plot.Axis{Unit: " jobs", Domain: [2]float64{0, 120}},
		Marks: []plot.Mark{
			plot.Bar{Name: "queued", X: workers, Y: depth},
			plot.RuleY{Y: 100, Label: "capacity 100"},
		},
	}
}

// ---- Interactive ------------------------------------------------------------

// annotationsEndpoints are the endpoints of annotationsSelectDetail.
var annotationsEndpoints = plot.Categories{"/search", "/cart", "/checkout", "/login"}

// annotationsSelect is a day of error rates per hour under the error
// budget. Rules have no points, so a select is always a point of the
// line: hp-x is the hour's row key.
func annotationsSelect(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "annotations-select",
		Title: "Error rate per hour",
		Y:     plot.Axis{Unit: "%", Zero: true},
		Marks: []plot.Mark{
			plot.Line{
				Name: "errors", X: hours(24), Y: wave("errors", 24, 0.7, 0.6),
				Points: true,
			},
			plot.RuleY{Y: 1, Label: "budget 1%"},
		},
	}
}

// annotationsSelectDetail draws the selected hour's error rate by
// endpoint, under the same budget. hp-x comes from the browser, so it is
// matched against the chart's own keys; anything else is no selection
// (spec/spec.md §5.2).
func annotationsSelectDetail(_ Frame, sel hx.Selection) *plot.Chart {
	t, err := sel.Time()
	hour := slices.IndexFunc(hours(24), t.Equal)
	if err != nil || hour < 0 {
		return nil
	}
	rates := make([]float64, len(annotationsEndpoints))
	for i, e := range annotationsEndpoints {
		rates[i] = round1(0.1 + 1.6*noise("errors"+e, int64(hour)))
	}
	return &plot.Chart{
		ID:     "annotations-select-detail",
		Title:  "Error rate by endpoint, " + t.UTC().Format("Jan 2, 3 PM"),
		Height: 240,
		Y:      plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Bar{Name: "errors", X: annotationsEndpoints, Y: rates},
			plot.RuleY{Y: 1, Label: "budget 1%"},
		},
	}
}

// annotationsBrush is two weeks of hourly latency under two rules. A
// brush fixes the x domain to the range (zoomTimes keeps at least six
// hours); y is fitted, and rules count in it, so both stay in view.
func annotationsBrush(f Frame) *plot.Chart {
	xs := hours(14 * 24)
	p95 := wave("p95", len(xs), 190, 90)
	t0, t1 := zoomTimes(f.Zoom, xs[0], xs[len(xs)-1], 6*time.Hour)
	i, j := between(xs, t0, t1)
	return &plot.Chart{
		ID:     "annotations-brush",
		Title:  "Request latency against its objectives, two weeks",
		Height: 300,
		X:      plot.Axis{TimeDomain: [2]time.Time{t0, t1}},
		Y:      plot.Axis{Unit: " ms", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "p95", X: xs[i:j], Y: p95[i:j]},
			plot.RuleY{Y: 250, Label: "250 ms objective"},
			plot.RuleY{Y: 400, Label: "page the on-call"},
		},
	}
}

// ---- Sized ------------------------------------------------------------------

// annotationsAutosize is drawn at its box's width (hp-w), at a fixed
// height. The rule spans the plot at any width; its label stays at the
// right end.
func annotationsAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:        "annotations-autosize", // stable, so a resize morphs it in place
		Title:     "Latency, drawn " + px(w) + " px wide",
		ShowTitle: true,
		Width:     w,
		Height:    260,
		Y:         plot.Axis{Unit: " ms", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "p95", X: hours(24), Y: wave("p95", 24, 190, 90)},
			plot.RuleY{Y: 250, Label: "250 ms objective"},
		},
	}
}

// annotationsAutosizeBoth is drawn at its box's width and height (hp-w,
// hp-h). Only a box whose height CSS sets may report it (app.css
// .box-both).
func annotationsAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	return &plot.Chart{
		ID:        "annotations-autosize-both",
		Title:     "Latency, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Y:         plot.Axis{Unit: " ms", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "p95", X: hours(24), Y: wave("p95", 24, 190, 90)},
			plot.RuleY{Y: 250, Label: "250 ms objective"},
		},
	}
}

// ---- Themes -----------------------------------------------------------------

// annotationsThemes draws three series and two rules. Nothing here picks
// a color: the stylesheet draws rules in its text color at half opacity
// (.hp-rule) and their labels muted, on a halo of the surface color.
func annotationsThemes(Frame) *plot.Chart {
	xs := hours(24)
	var marks []plot.Mark
	for i, name := range []string{"api", "web", "worker"} {
		ys := wave(name, 24, 30+18*float64(i), 12)
		marks = append(marks, plot.Line{Name: name, X: xs, Y: ys})
	}
	marks = append(marks,
		plot.RuleY{Y: 80, Label: "scale out"},
		plot.RuleY{Y: 15, Label: "scale in"},
	)
	return &plot.Chart{
		ID:    "annotations-themes",
		Title: "CPU by service, with scaling thresholds",
		Y:     plot.Axis{Unit: "%", Zero: true},
		Marks: marks,
	}
}
