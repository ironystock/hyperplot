// The annotations page: reference lines (RuleY) for targets and
// thresholds, vertical rules (RuleX) and shaded ranges (SpanX, SpanY),
// shapes at equal scale (Shape, EqualScale), drawn over binned cells
// too (Shape.Over), fixed domains and your own formats, beside lines,
// bars, areas, dots and cells, in every mode the
// extension gives a chart. Each card names one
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
	Lede: "Reference lines for targets and thresholds, vertical rules and shaded " +
		"ranges, shapes at equal scale (also over binned cells), fixed domains and " +
		"your own formats, on lines, bars, areas, dots and cells; " +
		"streamed, sliding, polled, selected, brushed, sized and themed.",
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
			{
				Title: "Deploys as vertical rules", Modes: []Mode{Static}, Chart: annotationsDeploys,
				Note: "RuleX: labels sit at the top, right of their rules. The rollback came 25 minutes after v2.5, so its label fits on neither side and only the description names it; v2.6 is near the right edge, so its label goes left.",
			},
			{
				Title: "Shaded time ranges", Modes: []Mode{Static}, Chart: annotationsWindows,
				Note: "SpanX: the backup and the upgrade overlap, so the shading adds up. The one-minute restart is drawn 1 px wide rather than vanishing; a range that ends before it starts is not drawn.",
			},
			{
				Title: "Whole bands on a category axis", Modes: []Mode{Static}, Chart: annotationsBands,
				Note: "On categories a span covers whole bands, from Sat's to Sun's, and a rule stands at its band's center.",
			},
			{
				Title: "A target zone over stacked bars", Modes: []Mode{Static}, Chart: annotationsTargetZone,
				Note: "SpanY shades a y range across the plot, under the bars, and joins the fitted y domain as the RuleY does.",
			},
			{
				Title: "Shapes at equal scale", Modes: []Mode{Static}, Chart: annotationsCourt,
				Note: "Shape draws a half court in feet under the shots: lines, circles, an arc and the key's wash. EqualScale gives a foot the same length across and up, so the circles stay round; the plot narrows and centers. Shapes take no slot, legend entry or tooltip; the description says what they are.",
			},
			{
				Title: "Lines over binned shots", Modes: []Mode{Static}, Chart: annotationsCourtHeat,
				Note: "A season's shots counted in 5 ft cells (BinXY), colored in five round steps (NiceThresholds) and drawn as Cells, which are opaque. Shape.Over draws the court over them, in g.hp-overlay after the marks. Hover a cell for its ranges and its count; the legend shows the steps. A chart for reading holds cells or dots, not both: the pointer reaches each alike.",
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
			{
				Title: "Deploys and maintenance sliding with the window", Modes: []Mode{Slide}, Chart: annotationsReleases,
				Note: "A rule and a span are anchored to their instants (hp-xa), so they slide left with the line and leave through the left edge.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: annotationsSelect, Detail: annotationsSelectPanel,
				Note: "Click a point, or focus the chart, move with the arrow keys and press Enter. Rules have no points: the detail is the hour's.",
			},
			{
				Title: "Brush to zoom, rules kept", Modes: []Mode{Static, Brush}, Chart: annotationsBrush,
				Note: "Drag across the chart, or mark a range with Shift and the arrow keys and press Enter. The rules count in the fitted y domain, so they stay in view at every zoom.",
			},
			{
				Title: "Brush to zoom, incidents shaded", Modes: []Mode{Static, Brush}, Chart: annotationsIncidents,
				Note: "Zoom into an incident: the zoom fixes the x domain, so a span that crosses its edge is cut there, and deploys outside it are left out of the labels and the description.",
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
			{
				Title: "A game: periods and power plays in team colors", Modes: []Mode{Static, Themed},
				Chart: annotationsGame,
				Note:  "Class puts pp-edm, pp-tor and period on the spans and rules, and app.css colors them in light and dark, inside @media (forced-colors: none). The power plays overlap from 32.1 to 33; overtime has no class. The spans are too narrow for their labels, so the description names them.",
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

// annotationsAt returns start plus h hours and m minutes.
func annotationsAt(h, m int) time.Time {
	return start.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
}

// annotationsDeploys adds a RuleX mark: a vertical line at each deploy.
// Labels are placed in mark order at the top of the plot, right of their
// rules, or left where the right is taken or past the edge; a label that
// fits neither way is left out, and the description names every rule.
func annotationsDeploys(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "annotations-deploys",
		Title: "Error rate around the day's deploys",
		Y:     plot.Axis{Unit: "%", Zero: true},
		Marks: []plot.Mark{
			plot.Line{
				Name: "errors", X: hours(24), Y: wave("deploy-errors", 24, 0.8, 0.5),
			},
			plot.RuleX{
				X: plot.Times{
					annotationsAt(9, 30), annotationsAt(14, 0),
					annotationsAt(14, 25), annotationsAt(22, 45),
				},
				Labels: []string{"v2.4", "v2.5", "rollback", "v2.6"},
			},
		},
	}
}

// annotationsWindows adds a SpanX mark: each range From[i] to To[i] is
// shaded across the plot's height. Overlapping ranges are each drawn; a
// range is at least 1 px wide; one whose To is before its From is data,
// not an error, and is not drawn.
func annotationsWindows(Frame) *plot.Chart {
	at := annotationsAt
	return &plot.Chart{
		ID:    "annotations-windows",
		Title: "Queue depth through the day's maintenance",
		Y:     plot.Axis{Unit: " jobs", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "queued", X: hours(24), Y: wave("windows", 24, 140, 90)},
			plot.SpanX{
				From:   plot.Times{at(1, 0), at(3, 30), at(12, 0), at(18, 0)},
				To:     plot.Times{at(4, 0), at(6, 0), at(12, 1), at(17, 0)},
				Labels: []string{"backup", "upgrade", "restart", "never drawn"},
			},
		},
	}
}

// annotationsBands puts annotations on a band axis: a span covers whole
// bands, from the start of From's to the end of To's, and a rule stands
// at the center of its band.
func annotationsBands(Frame) *plot.Chart {
	week := plot.Categories{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	orders := []float64{412, 398, 455, 430, 476, 251, 223}
	return &plot.Chart{
		ID:    "annotations-bands",
		Title: "Orders per day, the weekend shaded",
		Y:     plot.Axis{Unit: " orders"},
		Marks: []plot.Mark{
			plot.Bar{Name: "orders", X: week, Y: orders},
			plot.SpanX{
				From: plot.Categories{"Sat"}, To: plot.Categories{"Sun"},
				Labels: []string{"weekend"},
			},
			plot.RuleX{X: plot.Categories{"Wed"}, Labels: []string{"sale"}},
		},
	}
}

// annotationsTargetZone shades a y range under stacked bars, beside a
// RuleY. SpanY joins the fitted y domain, as a rule does.
func annotationsTargetZone(Frame) *plot.Chart {
	teams := plot.Categories{"EDM", "TOR", "MTL", "BOS", "VAN"}
	return &plot.Chart{
		ID:    "annotations-target-zone",
		Title: "Points by team, against the wild-card race",
		Stack: true,
		Y:     plot.Axis{Unit: " pts"},
		Marks: []plot.Mark{
			plot.Bar{Name: "wins", X: teams, Y: []float64{58, 52, 40, 46, 36}},
			plot.Bar{Name: "overtime", X: teams, Y: []float64{7, 9, 8, 5, 10}},
			plot.SpanY{From: 60, To: 70, Label: "wild-card race"},
			plot.RuleY{Y: 82, Label: "clinched"},
		},
	}
}

// annotationsCourt marks a game's shots on a basketball half court, 50
// by 47 ft. Shape draws the court in feet under the dots: the lines, the
// hoop, the free-throw circle and the three-point line (an arc between
// two straight corners), and the key as a faint wash (Fill). EqualScale
// keeps a foot the same length across and up, so the circles are round;
// both domains are fixed, as it needs.
func annotationsCourt(Frame) *plot.Chart {
	const hoop = 5.25 // the hoop's center, in feet from the baseline
	return &plot.Chart{
		ID:         "annotations-court",
		Title:      "Shots on a half court",
		EqualScale: true,
		X:          plot.Axis{Domain: [2]float64{-25, 25}, Hide: true, NoLine: true},
		Y:          plot.Axis{Domain: [2]float64{0, 47}, Hide: true, NoGrid: true},
		Marks: []plot.Mark{
			plot.Shape{ // the key, a faint wash under the lines
				Figures: []plot.Figure{plot.ShapeRect(-8, 0, 8, 19, 0)},
				Fill:    true,
			},
			plot.Shape{
				Figures: []plot.Figure{
					plot.ShapeRect(-25, 0, 25, 47, 0),
					plot.ShapeRect(-8, 0, 8, 19, 0),
					plot.ShapeCircle(0, 19, 6),
					plot.ShapeCircle(0, hoop, 0.75),
					plot.ShapeLine(-3, 4, 3, 4), // the backboard
					plot.ShapeLine(-22, 0, -22, 14.2),
					plot.ShapeLine(22, 0, 22, 14.2),
					plot.ShapeArc(0, hoop, 23.75, 22.15, 157.85),
				},
				Label: "Drawn over a basketball half court",
			},
			plot.Dot{
				Name: "made",
				X:    plot.Floats{0, -2, 15, -18, 3, 1},
				Y:    []float64{8, 12, 22, 20, 16, 6},
			},
			plot.Dot{
				Name: "missed",
				X:    plot.Floats{-23, 24, 8, -10, 0, 12},
				Y:    []float64{3, 5, 27, 26, 30, 10},
			},
		},
	}
}

// annotationsCourtHeat bins a season's shots on the same half court into
// 5 ft cells. BinXY counts them (NaN where there are none: not drawn),
// NiceThresholds picks five round steps, and Cells colors each cell by
// its step. The cells are opaque, so the court is a Shape with Over: its
// lines are drawn over the cells, in a group of their own.
func annotationsCourtHeat(Frame) *plot.Chart {
	const hoop = 5.25 // the hoop's center, in feet from the baseline
	xs, ys := courtShots()
	// 10 by 10 cells of 5 ft: 50 by 50 ft, the top row clipped at 47.
	counts := plot.BinXY(xs, ys, -25, 0, 5, 10, 10)
	return &plot.Chart{
		ID:         "annotations-court-heat",
		Title:      "A season's shots on a half court, in 5 ft cells",
		EqualScale: true,
		X:          plot.Axis{Domain: [2]float64{-25, 25}, Hide: true, NoLine: true},
		Y:          plot.Axis{Domain: [2]float64{0, 47}, Hide: true, NoGrid: true},
		Marks: []plot.Mark{
			plot.Cells{
				Name: "shots", X0: -25, Y0: 0, Size: 5, Cols: 10,
				Values:     counts,
				Thresholds: plot.NiceThresholds(counts, 5),
			},
			plot.Shape{
				Figures: []plot.Figure{
					plot.ShapeRect(-25, 0, 25, 47, 0),
					plot.ShapeRect(-8, 0, 8, 19, 0),
					plot.ShapeCircle(0, 19, 6),
					plot.ShapeCircle(0, hoop, 0.75),
					plot.ShapeLine(-3, 4, 3, 4), // the backboard
					plot.ShapeLine(-22, 0, -22, 14.2),
					plot.ShapeLine(22, 0, 22, 14.2),
					plot.ShapeArc(0, hoop, 23.75, 22.15, 157.85),
				},
				Over:  true, // over the opaque cells
				Label: "Drawn over a basketball half court",
			},
		},
	}
}

// courtShots returns a season's shots on the half court, from
// deterministic noise: a quarter near the rim, the rest from mid-range
// and around the three-point line, every one on the court.
func courtShots() (xs, ys []float64) {
	const hoop = 5.25
	for i := range int64(300) {
		d := 1 + 7*noise("court-distance", i) // near the rim
		switch zone := noise("court-zone", i); {
		case zone > 0.6: // threes
			d = 22.5 + 3.5*noise("court-distance", i)
		case zone > 0.25: // mid-range
			d = 8 + 13*noise("court-distance", i)
		}
		// Toward half court, a little behind the hoop at either side.
		a := (1.2*noise("court-angle", i) - 0.1) * math.Pi
		xs = append(xs, round1(math.Max(-24.5, math.Min(24.5, d*math.Cos(a)))))
		ys = append(ys, round1(math.Max(0.5, hoop+d*math.Sin(a))))
	}
	return xs, ys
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

// annotationsReleases is the last minute of requests, one point a second,
// with a deploy every 25 s and a 10-second maintenance window every 40 s.
// Their instants are buckets of the clock, not offsets from the window's
// end, so each keeps its id from frame to frame and slides with the line
// (spec/spec.md §6.8.3). Those up to a second before the window are still
// drawn, clipped, so they leave through the left edge.
func annotationsReleases(f Frame) *plot.Chart {
	end := f.Now.Truncate(time.Second)
	from := end.Add(-time.Minute)
	xs := window(end, time.Minute, time.Second)
	first := from.Add(-time.Second) // one step before the window, as the line
	var deploys plot.Times
	var builds []string
	const every = 25 * time.Second
	for t := first.Truncate(every); !t.After(end); t = t.Add(every) {
		if t.Before(first) {
			continue
		}
		deploys = append(deploys, t)
		builds = append(builds, "build "+strconv.FormatInt(t.Unix()/25%1000, 10))
	}
	var down, up plot.Times
	var why []string
	const gap, long = 40 * time.Second, 10 * time.Second
	for t := first.Add(-long).Truncate(gap); !t.After(end); t = t.Add(gap) {
		if t.Add(long).Before(first) {
			continue
		}
		down, up = append(down, t), append(up, t.Add(long))
		why = append(why, "maintenance")
	}
	rps := liveWave("releases", xs, time.Second, 560, 360) // 200 to 920
	return &plot.Chart{
		ID:       "annotations-releases", // stable, so each frame morphs in place
		Title:    "Requests per second, last minute, with deploys",
		Animate:  true,    // slide when the window moves
		Width:    f.Width, // the stream box's width (hp-w); 0 is the default
		Height:   300,
		Location: f.Loc,
		X:        plot.Axis{TimeDomain: [2]time.Time{from, end}},
		Y:        plot.Axis{Unit: " req/s", Domain: [2]float64{0, 1000}},
		Marks: []plot.Mark{
			plot.Line{Name: "requests", X: xs, Y: rps},
			plot.SpanX{From: down, To: up, Labels: why},
			plot.RuleX{X: deploys, Labels: builds},
		},
	}
}

// ---- Interactive ------------------------------------------------------------

// annotationsEndpoints are the endpoints of annotationsSelectPanel.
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

// annotationsSelectPanel draws the selected hour's error rate by
// endpoint, under the same budget. hp-x comes from the browser, so it is
// matched against the chart's own keys; anything else is no selection
// (spec/spec.md §5.2).
func annotationsSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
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
		ID:     "annotations-select-panel",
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

// annotationsIncidents is two weeks of hourly error rates with the
// incidents shaded and the deploys marked. A brush fixes the x domain to
// the range (zoomTimes keeps at least six hours): a span that crosses the
// domain's edge is cut there by the plot's clip, and annotations outside
// it are written but clipped, without labels or a place in the
// description.
func annotationsIncidents(f Frame) *plot.Chart {
	xs := hours(14 * 24)
	rate := wave("incidents", len(xs), 0.9, 0.6)
	t0, t1 := zoomTimes(f.Zoom, xs[0], xs[len(xs)-1], 6*time.Hour)
	i, j := between(xs, t0, t1)
	day := func(d, h int) time.Time { return annotationsAt(24*d+h, 0) }
	return &plot.Chart{
		ID:     "annotations-incidents",
		Title:  "Error rate with incidents and deploys, two weeks",
		Height: 300,
		X:      plot.Axis{TimeDomain: [2]time.Time{t0, t1}},
		Y:      plot.Axis{Unit: "%", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "errors", X: xs[i:j], Y: rate[i:j]},
			plot.SpanX{
				From:   plot.Times{day(2, 9), day(8, 20), day(11, 3)},
				To:     plot.Times{day(2, 14), day(9, 4), day(11, 5)},
				Labels: []string{"INC-112", "INC-118", "INC-121"},
			},
			plot.RuleX{
				X:      plot.Times{day(2, 8), day(5, 15), day(8, 19), day(12, 10)},
				Labels: []string{"v3.0", "v3.1", "v3.2", "v3.3"},
			},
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

// annotationsShots returns a step line's points for shots at the given
// minutes: none at 0, one more at each shot, held to the game's end.
func annotationsShots(at []float64, end float64) (plot.Floats, []float64) {
	xs, ys := plot.Floats{0}, []float64{0}
	for i, m := range at {
		xs, ys = append(xs, m), append(ys, float64(i+1))
	}
	return append(xs, end), append(ys, float64(len(at)))
}

// annotationsGame is a hockey game that went to overtime: shots on goal
// by minute, the periods as rules and the power plays as spans. Class
// names the teams on the lines (team-edm, team-tor), the power plays on
// the spans (pp-edm, pp-tor) and the period rules (period); app.css
// colors them. Overtime is shaded with no class, so it stays neutral.
func annotationsGame(Frame) *plot.Chart {
	const end = 63.2 // the overtime winner
	edm, tor := "Edmonton power play", "Toronto power play"
	edmX, edmY := annotationsShots([]float64{
		1.5, 3.2, 4.8, 5.5, 9.1, 12.7, 16.0, 18.4, 22.3, 25.9, 28.1,
		31.4, 32.2, 35.7, 38.8, 41.0, 44.6, 46.5, 47.0, 50.2, 53.9, 57.4, 61.8,
	}, end)
	torX, torY := annotationsShots([]float64{
		2.4, 7.7, 10.3, 14.9, 19.2, 21.0, 24.4, 27.6, 32.6, 33.5, 36.1,
		39.9, 43.2, 48.8, 51.5, 55.0, 58.3, 59.6, 63.2,
	}, end)
	return &plot.Chart{
		ID:    "annotations-game",
		Title: "Shots on goal, Edmonton at Toronto",
		X:     plot.Axis{Label: "minute", Domain: [2]float64{0, 65}},
		Y:     plot.Axis{Label: "shots", Zero: true},
		Marks: []plot.Mark{
			plot.Line{
				Name: "Edmonton", X: edmX, Y: edmY,
				Curve: plot.CurveStep, Class: "team-edm",
			},
			plot.Line{
				Name: "Toronto", X: torX, Y: torY,
				Curve: plot.CurveStep, Class: "team-tor",
			},
			plot.RuleX{
				X:      plot.Floats{20, 40, 60},
				Labels: []string{"2nd", "3rd", "OT"},
				Class:  "period",
			},
			plot.SpanX{
				From:   plot.Floats{4.2, 31.0, 46.0},
				To:     plot.Floats{6.2, 33.0, 47.3},
				Labels: []string{edm, edm, edm},
				Class:  "pp-edm",
			},
			plot.SpanX{
				From:   plot.Floats{32.1},
				To:     plot.Floats{34.1},
				Labels: []string{tor},
				Class:  "pp-tor",
			},
			plot.SpanX{From: plot.Floats{60}, To: plot.Floats{65}},
		},
	}
}
