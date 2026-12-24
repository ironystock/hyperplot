// The gallery's charts: one func per card, in page order. The page shows
// each func's source next to the chart it returns, cut out of this very
// file (embedded into the binary, see source.go), so the code on the page
// is always the code that drew the chart. A func's name in kebab case is
// its chart's ID. The data helpers are at the end of the file.
package main

import (
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/ironystock/hyperplot/plot"
)

// ---- Lines ------------------------------------------------------------------

// lineDirectLabels draws three lines over a time axis. With two to four
// lines whose ends are far enough apart, hyperplot writes each name at
// its last point, so nobody has to match colors against the legend.
func lineDirectLabels() *plot.Chart {
	xs := hours(24)
	return &plot.Chart{
		// An explicit, stable ID: the client keys hover state on it.
		ID:    "line-direct-labels",
		Title: "API latency by percentile",
		Y:     plot.Axis{Label: "ms", Unit: " ms", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "p50", X: xs, Y: wave("p50", 24, 90, 15)},
			plot.Line{Name: "p95", X: xs, Y: wave("p95", 24, 180, 30)},
			plot.Line{Name: "p99", X: xs, Y: wave("p99", 24, 290, 45)},
		},
	}
}

// lineLegendOnly draws five lines. Past four series (or when two ends
// would collide) there are no direct labels; the legend, the tooltip and
// the table name the series instead.
func lineLegendOnly() *plot.Chart {
	xs := hours(24)
	regions := []string{"us-east", "us-west", "eu-west", "eu-north", "ap-south"}
	var marks []plot.Mark
	for i, region := range regions {
		ys := wave(region, 24, 1200+150*float64(i), 300)
		marks = append(marks, plot.Line{Name: region, X: xs, Y: ys})
	}
	return &plot.Chart{
		ID:    "line-legend-only",
		Title: "Requests per minute by region",
		Y:     plot.Axis{Unit: " req/min"},
		Marks: marks,
	}
}

// lineGaps draws a line with missing readings. A NaN breaks the line
// rather than bridging the hole, and a lone reading between two gaps
// still shows. Points puts a dot (with a native tooltip) on every reading.
func lineGaps() *plot.Chart {
	ys := wave("sensor", 24, 21, 3)
	for _, i := range []int{6, 7, 8, 10, 11, 17} {
		ys[i] = math.NaN() // the sensor was offline
	}
	return &plot.Chart{
		ID:    "line-gaps",
		Title: "Room temperature, with outages",
		Y:     plot.Axis{Label: "°C", Unit: " °C"},
		Marks: []plot.Mark{
			plot.Line{Name: "temperature", X: hours(24), Y: ys, Points: true},
		},
	}
}

// lineCurves draws the same readings with each Curve. Monotone is smooth
// but never overshoots a point; step holds each value until the next one.
// The direct labels name the lines, so the legend is hidden.
func lineCurves() *plot.Chart {
	xs := hours(12)
	depth := []float64{2, 3, 3, 7, 6, 6, 9, 8, 4, 4, 6, 7}
	// up returns depth moved up by some amount, so the lines don't overlap.
	up := func(by float64) []float64 {
		ys := make([]float64, len(depth))
		for i, v := range depth {
			ys[i] = v + by
		}
		return ys
	}
	return &plot.Chart{
		ID:     "line-curves",
		Title:  "Queue depth, three ways",
		Legend: plot.LegendHide,
		Y:      plot.Axis{Hide: true}, // the offsets make the values meaningless
		Marks: []plot.Mark{
			plot.Line{
				Name: "linear", X: xs, Y: up(20),
				Curve: plot.CurveLinear,
			},
			plot.Line{
				Name: "monotone", X: xs, Y: up(10),
				Curve: plot.CurveMonotone,
			},
			plot.Line{
				Name: "step", X: xs, Y: up(0),
				Curve: plot.CurveStep,
			},
		},
	}
}

// lineLog draws latencies that span three decades on a log y axis
// (Axis.Log): each percentile gets the same room, and a doubling is the
// same height anywhere. A log axis has no zero, so the p50 reading of 0
// is left out, as a missing value is; the description counts it.
func lineLog() *plot.Chart {
	p50 := []float64{3.1, 3.4, 2.9, 3.6, 0, 3.8, 4.4, 4.1, 3.7, 3.5, 3.9, 3.6}
	p95 := []float64{14, 16, 13, 22, 19, 35, 60, 48, 27, 21, 18, 17}
	p99 := []float64{48, 61, 55, 120, 210, 640, 1700, 980, 310, 150, 90, 74}
	xs := hours(12)
	return &plot.Chart{
		ID:    "line-log",
		Title: "Latency through an incident",
		Y:     plot.Axis{Label: "ms", Unit: " ms", Log: true},
		Marks: []plot.Mark{
			plot.Line{Name: "p50", X: xs, Y: p50},
			plot.Line{Name: "p95", X: xs, Y: p95},
			plot.Line{Name: "p99", X: xs, Y: p99},
			plot.RuleY{Y: 500, Label: "SLO"},
		},
	}
}

// lineCategorical draws lines over Categories: a band scale, in order of
// first appearance, with each point at the middle of its band. A series
// may cover fewer categories than another.
func lineCategorical() *plot.Chart {
	months := plot.Categories{
		"Jan", "Feb", "Mar", "Apr", "May", "Jun",
		"Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
	}
	lastYear := []float64{310, 290, 350, 400, 380, 420, 460, 450, 500, 520, 610, 700}
	thisYear := []float64{520, 540, 600, 580, 640, 700, 690, 760, 820} // to September
	return &plot.Chart{
		ID:    "line-categorical",
		Title: "Sign-ups per month",
		Y:     plot.Axis{Unit: " sign-ups", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "2025", X: months, Y: lastYear, Points: true},
			plot.Line{Name: "2026", X: months[:9], Y: thisYear, Points: true},
		},
	}
}

// lineLinearX draws a line over Floats: a linear x scale, ticked like the
// y axis. The x label sits under the right end of the plot.
func lineLinearX() *plot.Chart {
	clients := plot.Floats{1, 2, 4, 8, 16, 32, 48, 64, 96, 128}
	rps := []float64{410, 800, 1530, 2810, 4620, 6100, 6480, 6550, 6420, 6180}
	return &plot.Chart{
		ID:    "line-linear-x",
		Title: "Throughput under load",
		X:     plot.Axis{Label: "concurrent clients"},
		Y:     plot.Axis{Label: "req/s", Unit: " req/s", Zero: true},
		Marks: []plot.Mark{
			plot.Line{
				Name: "throughput", X: clients, Y: rps,
				Curve: plot.CurveMonotone, Points: true,
			},
		},
	}
}

// ---- Areas ------------------------------------------------------------------

// areaSingle draws one area: a light wash under a 2 px line. Charts with
// areas or bars always include zero on y.
func areaSingle() *plot.Chart {
	return &plot.Chart{
		ID:    "area-single",
		Title: "Egress bandwidth, last two days",
		Y:     plot.Axis{Label: "Mbit/s", Unit: " Mbit/s"},
		Marks: []plot.Mark{
			plot.Area{
				Name:  "egress",
				X:     hours(48),
				Y:     wave("egress", 48, 420, 160),
				Curve: plot.CurveMonotone,
			},
		},
	}
}

// areaStacked stacks areas in mark order (Chart.Stack), matching points
// by x value. The top edge is the total.
func areaStacked() *plot.Chart {
	xs := hours(24)
	return &plot.Chart{
		ID:    "area-stacked",
		Title: "Storage used by tier",
		Stack: true,
		Y:     plot.Axis{Label: "TB", Unit: " TB"},
		Marks: []plot.Mark{
			plot.Area{Name: "hot", X: xs, Y: wave("hot", 24, 12, 2)},
			plot.Area{Name: "warm", X: xs, Y: wave("warm", 24, 20, 3)},
			plot.Area{Name: "cold", X: xs, Y: wave("cold", 24, 35, 2)},
		},
	}
}

// areaBand fills between two edges (Area.Base) for a min–max range that
// crosses zero, with the mean as a line on top.
func areaBand() *plot.Chart {
	xs := days(21)
	mean, spread := wave("mean", 21, 1, 6), wave("spread", 21, 4, 1.5)
	low, high := make([]float64, 21), make([]float64, 21)
	for i := range mean {
		low[i], high[i] = round1(mean[i]-spread[i]), round1(mean[i]+spread[i])
	}
	return &plot.Chart{
		ID:    "area-band",
		Title: "Daily temperature range",
		Y:     plot.Axis{Label: "°C", Unit: " °C"},
		Marks: []plot.Mark{
			plot.Area{Name: "low to high", X: xs, Y: high, Base: low},
			plot.Line{Name: "mean", X: xs, Y: mean},
		},
	}
}

// ---- Bars -------------------------------------------------------------------

// barsSingle draws one column per category. Bars are at most 24 px thick
// (Chart.BarWidth), with a rounded data end and a square base.
func barsSingle() *plot.Chart {
	components := plot.Categories{"parser", "renderer", "client", "docs", "build"}
	open := []float64{14, 23, 9, 31, 6}
	return &plot.Chart{
		ID:    "bars-single",
		Title: "Open issues by component",
		Y:     plot.Axis{Unit: " issues"},
		Marks: []plot.Mark{
			plot.Bar{Name: "open issues", X: components, Y: open},
		},
	}
}

// barsGrouped draws several Bar marks over the same categories side by
// side, one color slot per series in mark order.
func barsGrouped() *plot.Chart {
	quarters := plot.Categories{"Q1", "Q2", "Q3", "Q4"}
	return &plot.Chart{
		ID:    "bars-grouped",
		Title: "Revenue by quarter and market",
		Y:     plot.Axis{Label: "$M", Unit: " $M"},
		Marks: []plot.Mark{
			plot.Bar{Name: "US", X: quarters, Y: []float64{4.2, 4.8, 5.1, 6.0}},
			plot.Bar{Name: "EU", X: quarters, Y: []float64{3.1, 3.3, 3.9, 4.4}},
			plot.Bar{Name: "Asia", X: quarters, Y: []float64{2.0, 2.6, 3.4, 4.1}},
		},
	}
}

// barsSigned draws one series with gains and losses. A Bar below zero
// hangs from the baseline, and its value carries its sign.
func barsSigned() *plot.Chart {
	return &plot.Chart{
		ID:    "bars-signed",
		Title: "Net new customers by month",
		Marks: []plot.Mark{
			plot.Bar{
				Name: "Customers",
				X:    plot.Categories{"Jan", "Feb", "Mar", "Apr", "May", "Jun"},
				Y:    []float64{42, 18, -11, -26, 7, 35},
			},
		},
	}
}

// barsGroupedNegative draws grouped bars with negative values. They hang
// down from the zero baseline, with the rounded end pointing down.
func barsGroupedNegative() *plot.Chart {
	regions := plot.Categories{"us-east", "us-west", "eu-west", "ap-south"}
	return &plot.Chart{
		ID:    "bars-grouped-negative",
		Title: "Year-over-year change in traffic",
		Y:     plot.Axis{Label: "change, %", Unit: "%"},
		Marks: []plot.Mark{
			plot.Bar{Name: "2025", X: regions, Y: []float64{12.5, -4, 7.2, -9.8}},
			plot.Bar{Name: "2026", X: regions, Y: []float64{8.1, 3.4, -2.6, 15.3}},
		},
	}
}

// barsStackedNegative stacks bars (Chart.Stack): positive values stack
// upward from zero and negative values downward, so income and costs
// share one column per month.
func barsStackedNegative() *plot.Chart {
	months := plot.Categories{"Jan", "Feb", "Mar", "Apr", "May", "Jun"}
	sales := []float64{42, 38, 51, 47, 55, 61}
	refunds := []float64{-4, -6, -3, -5, -4, -7} // negative: they stack downward
	costs := []float64{-28, -30, -29, -33, -31, -35}
	return &plot.Chart{
		ID:    "bars-stacked-negative",
		Title: "Cash flow by month",
		Stack: true,
		Y:     plot.Axis{Label: "$k", Unit: " $k"},
		Marks: []plot.Mark{
			plot.Bar{Name: "sales", X: months, Y: sales},
			plot.Bar{Name: "refunds", X: months, Y: refunds},
			plot.Bar{Name: "costs", X: months, Y: costs},
		},
	}
}

// ---- Horizontal charts ------------------------------------------------------

// barsHorizontal puts the categories down the left (Chart.Horizontal). X
// still holds them, and Y the values. No Height is set, so the chart is as
// tall as its rows need.
func barsHorizontal() *plot.Chart {
	queues := plot.Categories{
		"Integrations and the public API",
		"Data exports and reports",
		"Billing and invoices",
		"Mobile apps on iOS and Android",
		"Account access and passwords",
	}
	return &plot.Chart{
		ID:         "bars-horizontal",
		Title:      "Hours to first response by support queue",
		Horizontal: true,
		Y:          plot.Axis{Label: "hours", Unit: " h"},
		Marks: []plot.Mark{
			plot.Bar{Name: "May", X: queues, Y: []float64{7.4, 3.9, 4.2, 2.1, 1.6}},
			plot.Bar{Name: "June", X: queues, Y: []float64{6.8, 4.1, 3.5, 2.6, 1.2}},
		},
	}
}

// boxesHorizontal turns a box plot on its side, beside names of any
// length. RuleY marks a value, so here its line stands upright.
func boxesHorizontal() *plot.Chart {
	endpoints := plot.Categories{"GET /search", "GET /products/{id}", "PUT /carts/{id}"}
	samples := make([][]float64, len(endpoints))
	for i, e := range endpoints {
		samples[i] = latencies(e, 200, 110-25*float64(i))
	}
	return &plot.Chart{
		ID:         "boxes-horizontal",
		Title:      "Request latency by endpoint",
		Horizontal: true,
		Y:          plot.Axis{Unit: " ms"},
		Marks: []plot.Mark{
			plot.Box{Name: "latency", X: endpoints, Samples: samples},
			plot.RuleY{Y: 200, Label: "objective"},
		},
	}
}

// dotsHorizontal compares two percentiles per endpoint. A dot's place is
// its value and not its length, so the axis can be a log one.
func dotsHorizontal() *plot.Chart {
	endpoints := plot.Categories{
		"GET /search", "GET /products/{id}", "PUT /carts/{id}",
		"POST /orders", "GET /healthz",
	}
	return &plot.Chart{
		ID:         "dots-horizontal",
		Title:      "Latency by endpoint",
		Horizontal: true,
		Y:          plot.Axis{Unit: " ms", Log: true},
		Marks: []plot.Mark{
			plot.Dot{Name: "p50", X: endpoints, Y: []float64{38, 12, 24, 95, 1.5}},
			plot.Dot{Name: "p99", X: endpoints, Y: []float64{910, 140, 260, 2400, 6}},
		},
	}
}

// ---- Histogram --------------------------------------------------------------

// histogram counts raw values in even intervals: BinEdges picks the edges
// at round numbers, BinCounts counts the values between them, and Bins
// draws one bar per interval, from edge to edge of the plot. The rule at
// the 95th percentile is drawn under the bars, like every annotation, and
// shows above the low ones of the tail.
func histogram() *plot.Chart {
	ms := latencies("histogram", 1000, 80)
	edges := plot.BinEdges(ms, 24)
	p95 := slices.Sorted(slices.Values(ms))[len(ms)*95/100]
	return &plot.Chart{
		ID:    "histogram",
		Title: "Requests by latency",
		X:     plot.Axis{Unit: " ms"},
		Y:     plot.Axis{Label: "requests"},
		Marks: []plot.Mark{
			plot.Bins{Name: "requests", Edges: edges, Y: plot.BinCounts(ms, edges)},
			plot.RuleX{X: plot.Floats{p95}, Labels: []string{"p95"}},
		},
	}
}

// timeBuckets draws counts per time bucket: the same mark with Times for
// edges, here two days in buckets of two hours, stacked by status. The 24
// buckets need 25 edges.
func timeBuckets() *plot.Chart {
	const buckets = 24
	edges := make(plot.Times, buckets+1)
	for i := range edges {
		edges[i] = hours(1)[0].Add(time.Duration(2*i) * time.Hour)
	}
	ok, failed := wave("ok", buckets, 420, 260), wave("failed", buckets, 60, 40)
	for i := range buckets {
		ok[i], failed[i] = math.Round(ok[i]), math.Round(failed[i])
	}
	return &plot.Chart{
		ID:    "time-buckets",
		Title: "Requests every two hours by result",
		Stack: true,
		Marks: []plot.Mark{
			plot.Bins{Name: "ok", Edges: edges, Y: ok},
			plot.Bins{Name: "failed", Edges: edges, Y: failed},
		},
	}
}

// ---- Waterfall --------------------------------------------------------------

// waterfall draws a running total as floating bars: each step spans from
// the total before it to the total after it. Rises are hollow and falls
// filled, so the direction reads without color, and totals stand on zero
// in neutral ink. A NaN change skips its step: nothing is drawn, the
// table shows no data, and the running total carries over.
func waterfall() *plot.Chart {
	steps := plot.Categories{
		"Opening", "Sales", "Services", "Payroll",
		"Hosting", "Grants", "Taxes", "Closing",
	}
	// Opening is a total step with a number: the balance it opens with.
	// Closing is one without (NaN): a subtotal of everything before it.
	// No grant came in this quarter, so Grants is NaN too, and skipped.
	change := []float64{120, 85, 30, -70, -25, math.NaN(), -18, math.NaN()}
	totals := []bool{true, false, false, false, false, false, false, true}
	return &plot.Chart{
		ID:    "waterfall",
		Title: "Cash flow this quarter",
		Y:     plot.Axis{Label: "$k", Unit: "k"},
		Marks: []plot.Mark{
			plot.Waterfall{Name: "cash", X: steps, Y: change, Totals: totals},
		},
	}
}

// ---- Box plot ---------------------------------------------------------------

// boxPlot summarizes each region's request latencies: a box from the
// first quartile to the third (the middle half of the requests), a line
// at the median, and whiskers to the furthest requests within 1.5 box
// lengths of it. The slow requests beyond are drawn one by one as
// outliers. Box computes all of it from the raw samples.
func boxPlot() *plot.Chart {
	regions := plot.Categories{"us-east", "us-west", "eu-west", "ap-south"}
	samples := make([][]float64, len(regions))
	for i, region := range regions {
		samples[i] = latencies(region, 200, 80+25*float64(i))
	}
	return &plot.Chart{
		ID:    "box-plot",
		Title: "Request latency by region",
		Y:     plot.Axis{Label: "ms", Unit: " ms"},
		Marks: []plot.Mark{
			plot.Box{Name: "latency", X: regions, Samples: samples},
		},
	}
}

// ---- Candlestick ------------------------------------------------------------

// candlestick draws a month of daily prices: a wick from each day's low
// to its high and a body from its open to its close, hollow when the
// price rose and filled when it fell, so direction reads without color.
// A Line of the five-day average joins it, and one crosshair reads both.
// The automatic x domain reaches half a day (half the smallest gap
// between candles) past the ends, so they show whole, and the legend
// keys the hollow and filled candles beside the average.
func candlestick() *plot.Chart {
	xs := days(30)
	open, high, low, closing := prices("ACME", len(xs), 120)
	return &plot.Chart{
		ID:    "candlestick",
		Title: "ACME share price, March 2026",
		Y:     plot.Axis{Label: "USD"},
		Marks: []plot.Mark{
			plot.Candle{
				Name: "ACME", X: xs,
				Open: open, High: high, Low: low, Close: closing,
			},
			plot.Line{Name: "5-day average", X: xs, Y: average(closing, 5)},
		},
	}
}

// ---- Scatter ----------------------------------------------------------------

// pie draws a budget by the team that spends it, clockwise from the top in
// the order given. The chart works out the shares and labels every slice.
func pie() *plot.Chart {
	return &plot.Chart{
		ID:    "pie",
		Title: "Budget by team",
		Y:     plot.Axis{Unit: "k"},
		Marks: []plot.Mark{
			plot.Pie{
				Name: "Budget",
				X:    plot.Categories{"Platform", "Product", "Data", "Security"},
				Y:    []float64{520, 410, 240, 130},
			},
		},
	}
}

// donut folds nine traffic sources into six slices: Fold keeps the five
// largest and sums the rest into "Other", which Pie.Other draws last and
// in neutral ink. Hole makes the pie a donut.
func donut() *plot.Chart {
	sources := plot.Categories{
		"Search", "Direct", "Newsletter", "GitHub", "Forums",
		"Podcast", "Video", "Ads", "Events",
	}
	visits := []float64{4210, 2680, 1390, 1120, 640, 210, 180, 150, 90}
	x, y := plot.Fold(sources, visits, 5, "Other")
	return &plot.Chart{
		ID:    "donut",
		Title: "Visits by source, last week",
		Marks: []plot.Mark{
			plot.Pie{Name: "Visits", X: x, Y: y, Other: "Other", Hole: 0.6},
		},
	}
}

// funnel draws the stages of a signup, top to bottom, and works out how
// much of each reached the next.
func funnel() *plot.Chart {
	return &plot.Chart{
		ID:    "funnel",
		Title: "From visit to paid plan, last week",
		Marks: []plot.Mark{
			plot.Funnel{
				Name: "People",
				X: plot.Categories{
					"Visited the site", "Opened an account", "Created a project",
					"Invited a colleague", "Chose a paid plan",
				},
				Y: []float64{12000, 4800, 3100, 1450, 310},
			},
		},
	}
}

// treemap draws the packages of a binary by size, largest first. One
// Treemap mark has no groups; its Name says what the sizes measure.
func treemap() *plot.Chart {
	return &plot.Chart{
		ID:    "treemap",
		Title: "Binary size by package",
		Y:     plot.Axis{Unit: " KB"},
		Marks: []plot.Mark{
			plot.Treemap{
				Name: "Size",
				X: plot.Categories{
					"runtime", "net/http", "crypto/tls", "reflect", "encoding/json",
					"html/template", "time", "regexp", "plot", "strconv", "sort",
				},
				Y: []float64{1480, 1120, 890, 430, 310, 290, 210, 180, 160, 60, 24},
			},
		},
	}
}

// treemapGroups draws two Treemap marks, one per group, each with its own
// color slot, header and border. Y.Label names the sizes.
func treemapGroups() *plot.Chart {
	return &plot.Chart{
		ID:    "treemap-groups",
		Title: "Monthly spend",
		X:     plot.Axis{Label: "Service"},
		Y:     plot.Axis{Label: "Spend", Unit: "k"},
		Marks: []plot.Mark{
			plot.Treemap{
				Name: "Cloud",
				X:    plot.Categories{"Compute", "Storage", "Network", "Other"},
				Y:    []float64{450, 180, 90, 40},
			},
			plot.Treemap{
				Name: "Licenses",
				X:    plot.Categories{"Design tools", "CI", "Monitoring", "Other"},
				Y:    []float64{160, 120, 70, 30},
			},
		},
	}
}

// bullet compares each region's revenue with its target, over three
// ranges. Horizontal leaves room for the names; a missing value (NaN) keeps
// its row and its target.
func bullet() *plot.Chart {
	return &plot.Chart{
		ID:         "bullet",
		Title:      "Revenue against target",
		Horizontal: true,
		Y:          plot.Axis{Unit: " K"},
		Marks: []plot.Mark{
			plot.Bullet{
				Name: "Revenue",
				X: plot.Categories{
					"North America", "Europe", "South", "Asia Pacific",
				},
				Y:      []float64{318, 210, math.NaN(), 142},
				Target: []float64{250, 240, 180, 130},
				Ranges: []plot.Range{
					{To: 150, Label: "Poor"},
					{To: 225, Label: "Satisfactory"},
					{To: 300, Label: "Good"},
				},
			},
		},
	}
}

// gauge shows one value between the ends of its scale. Target is a number
// like Value, so a gauge without one sets it to math.NaN().
func gauge() *plot.Chart {
	return &plot.Chart{
		ID:     "gauge",
		Title:  "CPU load",
		Height: 240,
		Y:      plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Gauge{
				Name: "CPU", Value: 72, Min: 0, Max: 100, Target: 80,
				Ranges: []plot.Range{
					{To: 50, Label: "Low"},
					{To: 80, Label: "Normal"},
					{To: 100, Label: "High"},
				},
			},
		},
	}
}

// heatmap draws the builds of a week by hour. Every cell is a pair of a
// column (X) and a row (Rows); without Thresholds the values fall in five
// round steps.
func heatmap() *plot.Chart {
	m := plot.Heatmap{Name: "Builds"}
	for d, day := range []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"} {
		for h := range 24 {
			builds := 4 + 40*math.Exp(-math.Pow(float64(h)-14, 2)/18)
			if d > 4 {
				builds /= 5 // the weekend
			}
			m.X = append(m.X, fmt.Sprintf("%02d", h))
			m.Rows = append(m.Rows, day)
			m.Y = append(m.Y, math.Round(builds+3*math.Abs(math.Sin(float64(d*h)))))
		}
	}
	return &plot.Chart{
		ID:    "heatmap",
		Title: "Builds by day and hour",
		X:     plot.Axis{Label: "Hour"},
		Marks: []plot.Mark{m},
	}
}

// heatmapValues prints the values in the cells. NaN is a cell without data,
// and so is a pair that is not listed: here Search in the North.
func heatmapValues() *plot.Chart {
	return &plot.Chart{
		ID:    "heatmap-values",
		Title: "Conversion by channel and region",
		Y:     plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Heatmap{
				Name: "Conversion",
				X: plot.Categories{
					"North", "South", "East", "West",
					"South", "East", "West",
					"North", "South", "East", "West",
				},
				Rows: plot.Categories{
					"Email", "Email", "Email", "Email",
					"Search", "Search", "Search",
					"Referral", "Referral", "Referral", "Referral",
				},
				Y: []float64{
					3.1, 2.4, 0, 4.8,
					5.2, 6.9, 5.5,
					8.4, math.NaN(), 7.7, 9.6,
				},
				Thresholds: []float64{2, 4, 6, 8},
				ShowValues: true,
			},
		},
	}
}

// radar compares two laptops on six scores. Chromebook has no score for
// Display (NaN), so its outline breaks there.
func radar() *plot.Chart {
	aspects := plot.Categories{
		"Speed", "Display", "Battery", "Weight", "Keyboard", "Price",
	}
	return &plot.Chart{
		ID:    "radar",
		Title: "Two laptops, scores out of 100",
		Y:     plot.Axis{Domain: [2]float64{0, 100}},
		Marks: []plot.Mark{
			plot.Radar{
				Name: "Workstation", X: aspects,
				Y: []float64{96, 93, 58, 41, 80, 31},
			},
			plot.Radar{
				Name: "Chromebook", X: aspects,
				Y: []float64{38, math.NaN(), 92, 88, 61, 95},
			},
		},
	}
}

// radarFilled is one series with its inside washed.
func radarFilled() *plot.Chart {
	return &plot.Chart{
		ID:    "radar-filled",
		Title: "What the team says it knows, 0 to 5",
		Y:     plot.Axis{Domain: [2]float64{0, 5}, Ticks: 5},
		Marks: []plot.Mark{
			plot.Radar{
				Name: "Team average",
				X:    plot.Categories{"Go", "SQL", "Frontend", "Linux", "Testing"},
				Y:    []float64{4.4, 3.8, 2.1, 3.9, 4.1},
				Fill: true,
			},
		},
	}
}

// units draws one icon per seat, the taken ones first.
func units() *plot.Chart {
	cars := plot.Categories{"Car 1", "Car 2", "Car 3"}
	return &plot.Chart{
		ID:    "units",
		Title: "Seats on the 8:15",
		Marks: []plot.Mark{
			plot.Units{Name: "Taken", X: cars, Y: []float64{37, 24, 18}},
			plot.Units{Name: "Free", X: cars, Y: []float64{15, 16, 22}},
		},
	}
}

// unitsPeople draws one person for every ten.
func unitsPeople() *plot.Chart {
	return &plot.Chart{
		ID:    "units-people",
		Title: "Visitors by day",
		Y:     plot.Axis{Unit: " people"},
		Marks: []plot.Mark{
			plot.Units{
				Name: "Visitors",
				X:    plot.Categories{"Friday", "Saturday", "Sunday"},
				Y:    []float64{96, 183, 45},
				Per:  10,
				Icon: plot.IconPerson,
			},
		},
	}
}

// dumbbell compares two measurements of each category: one Dumbbell each,
// over the same categories in the same order. A missing value (NaN) leaves
// the category with one dot and no line.
func dumbbell() *plot.Chart {
	cities := plot.Categories{
		"Austin", "Boise", "Chicago", "Denver", "El Paso", "Fargo",
	}
	return &plot.Chart{
		ID:         "dumbbell",
		Title:      "Commute, minutes",
		Horizontal: true,
		Y:          plot.Axis{Unit: " min"},
		Marks: []plot.Mark{
			plot.Dumbbell{
				Name: "2020", X: cities,
				Y: []float64{math.NaN(), 21, 38, 31, 24, 16},
			},
			plot.Dumbbell{
				Name: "2025", X: cities,
				Y: []float64{29, 21, 33, 27, 26, 18},
			},
		},
	}
}

// slope draws a Line per series over two categories. Points draws the dots
// at the ends and EndLabels names them.
func slope() *plot.Chart {
	years := plot.Categories{"2020", "2025"}
	c := &plot.Chart{
		ID:    "slope",
		Title: "Share of energy by source",
		Y:     plot.Axis{Unit: "%"},
	}
	for _, s := range []struct {
		name     string
		from, to float64
	}{
		{"Coal", 37, 21},
		{"Gas", 28, 31},
		{"Nuclear", 18, 17},
		{"Wind", 9, 19},
		{"Solar", 8, 12},
	} {
		c.Marks = append(c.Marks, plot.Line{
			Name: s.name, X: years, Y: []float64{s.from, s.to},
			Points: true, EndLabels: true,
		})
	}
	return c
}

// diverging draws the answers to a survey, one Diverging per level. An odd
// number of levels has a middle one, which is Neutral.
func diverging() *plot.Chart {
	questions := plot.Categories{
		"The docs helped", "It was easy to install", "I would use it again",
	}
	return &plot.Chart{
		ID:         "diverging",
		Title:      "What people said",
		Horizontal: true,
		Y:          plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Diverging{
				Name: "Strongly disagree", X: questions, Y: []float64{4, 12, 3},
			},
			plot.Diverging{
				Name: "Disagree", X: questions, Y: []float64{11, 21, 6},
			},
			plot.Diverging{
				Name: "Neutral", X: questions, Y: []float64{18, 14, 15},
				Neutral: true,
			},
			plot.Diverging{
				Name: "Agree", X: questions, Y: []float64{42, 32, 36},
			},
			plot.Diverging{
				Name: "Strongly agree", X: questions, Y: []float64{25, 21, 40},
			},
		},
	}
}

// scatter draws Dot marks over Floats. Color alone separates about three
// series for readers with color-vision deficiencies; past that, label the
// points or use small multiples.
func scatter() *plot.Chart {
	var marks []plot.Mark
	for _, method := range []struct {
		name  string
		slope float64
	}{{"GET", 1.2}, {"POST", 2.4}} {
		kb, ms := make(plot.Floats, 40), make([]float64, 40)
		for i := range kb {
			kb[i] = round1(1 + 99*noise(method.name+"/kb", i))
			ms[i] = round1(20 + method.slope*kb[i] + 40*noise(method.name+"/ms", i))
		}
		marks = append(marks, plot.Dot{Name: method.name, X: kb, Y: ms})
	}
	return &plot.Chart{
		ID:    "scatter",
		Title: "Latency against payload size",
		X:     plot.Axis{Label: "payload, KB", Zero: true},
		Y:     plot.Axis{Label: "ms", Unit: " ms", Zero: true},
		Marks: marks,
	}
}

// scatterLabels names each point (Dot.Labels). A label is drawn where it
// fits without covering another label or dot, and skipped where it does
// not; the tooltip and the table always carry it.
func scatterLabels() *plot.Chart {
	services := []string{
		"auth", "billing", "search", "cart", "catalog",
		"images", "mail", "pricing", "profile", "reviews",
		"shipping", "stock", "suggest", "spelling", "autocomplete",
	}
	rps := plot.Floats{
		820, 140, 1960, 610, 1500,
		2400, 90, 350, 720, 260,
		480, 1100, 1530, 1480, 1515,
	}
	errorPct := []float64{
		0.4, 2.9, 0.6, 1.1, 0.3,
		0.8, 4.2, 0.5, 0.9, 1.6,
		2.2, 0.7, 0.35, 0.25, 0.4,
	}
	return &plot.Chart{
		ID:    "scatter-labels",
		Title: "Error rate against traffic, by service",
		X:     plot.Axis{Label: "requests per second", Zero: true},
		Y:     plot.Axis{Label: "errors, %", Unit: "%", Zero: true},
		Marks: []plot.Mark{
			plot.Dot{Name: "services", X: rps, Y: errorPct, Labels: services},
		},
	}
}

// scatterSymbols draws single points as symbols (Dot.Symbols), here by how
// each build ended: a failed one is an x, a canceled one a square, and ""
// keeps the circle. The legend knows only series, so the card's note says
// what the symbols mean, the title says it to a screen reader, and
// ValueFormat says it in the tooltip and the table.
func scatterSymbols() *plot.Chart {
	symbols := map[string]string{"failed": "x", "canceled": "square"}
	const n = 36
	queue, run := make(plot.Floats, n), make([]float64, n)
	outcome, symbol := make([]string, n), make([]string, n)
	for i := range n {
		queue[i] = round1(0.2 + 5.6*noise("build/queue", i))
		run[i] = round1(5 + 9*noise("build/run", i))
		switch p := noise("build/outcome", i); {
		case p < 0.2:
			outcome[i], run[i] = "failed", round1(run[i]*0.6)
		case p < 0.32:
			outcome[i], run[i] = "canceled", round1(run[i]*0.4)
		default:
			outcome[i] = "passed"
		}
		symbol[i] = symbols[outcome[i]]
	}
	return &plot.Chart{
		ID:    "scatter-symbols",
		Title: "Builds: a circle passed, an x failed, a square was canceled",
		X:     plot.Axis{Label: "minutes in the queue", Unit: " min", Zero: true},
		Y:     plot.Axis{Label: "minutes to run", Unit: " min", Zero: true},
		Marks: []plot.Mark{
			plot.Dot{
				Name: "builds", X: queue, Y: run, Symbols: symbol, Radius: 5,
				ValueFormat: func(i int, v float64) string {
					return strconv.FormatFloat(v, 'f', 1, 64) + " min, " + outcome[i]
				},
			},
		},
	}
}

// scatterLog puts both axes on a log scale: response sizes from bytes to
// megabytes against durations. A straight line here is a power law. The
// arrow keys and a select work as on any scatter plot.
func scatterLog() *plot.Chart {
	return &plot.Chart{
		ID:    "scatter-log",
		Title: "Duration by response size",
		X:     plot.Axis{Label: "bytes", Unit: " B", Log: true},
		Y:     plot.Axis{Label: "ms", Unit: " ms", Log: true},
		Marks: []plot.Mark{
			plot.Dot{
				Name: "GET",
				X:    plot.Floats{120, 350, 900, 4200, 31000, 250000, 1.8e6},
				Y:    []float64{1.2, 1.9, 2.5, 4, 9.5, 41, 260},
			},
			plot.Dot{
				Name: "POST",
				X:    plot.Floats{300, 2100, 16000, 96000},
				Y:    []float64{6, 14, 88, 310},
			},
		},
	}
}

// bubbles sizes each point (Dot.Size). A bubble's area, not its radius,
// grows with its size, on one scale for every Dot (Chart.Bubble), so the
// two tiers compare. With no Max, the largest bubble is drawn at Radius
// (20 px); an automatic domain widens past its round ends only where a
// bubble would not fit inside them. Large bubbles come first in each
// series, so small ones are drawn over them.
func bubbles() *plot.Chart {
	return &plot.Chart{
		ID:     "bubbles",
		Title:  "Services by CPU, latency and traffic",
		X:      plot.Axis{Label: "CPU", Unit: "%"},
		Y:      plot.Axis{Label: "p95", Unit: " ms"},
		Bubble: plot.BubbleScale{Label: "Requests", Unit: "/min"},
		Marks: []plot.Mark{
			plot.Dot{
				Name:   "web",
				X:      plot.Floats{62, 41, 35, 28, 22},
				Y:      []float64{180, 320, 95, 140, 210},
				Size:   []float64{48000, 21000, 15500, 9200, 6400},
				Labels: []string{"search", "checkout", "images", "login", "cart"},
			},
			plot.Dot{
				Name:   "batch",
				X:      plot.Floats{74, 55, 18},
				Y:      []float64{950, 610, 420},
				Size:   []float64{4000, 3100, 2400},
				Labels: []string{"reports", "indexer", "mailer"},
			},
		},
	}
}

// bubblesAndDots mixes sized and plain dots. A missing size leaves its
// point out, so the incidents whose impact is still being assessed are
// a plain Dot of their own: drawn at the usual 4 px, with no size in
// their tooltips and an empty size cell in the table.
func bubblesAndDots() *plot.Chart {
	return &plot.Chart{
		ID:     "bubbles-and-dots",
		Title:  "Incidents this quarter, by time to detect and to resolve",
		X:      plot.Axis{Label: "minutes to detect", Unit: " min"},
		Y:      plot.Axis{Label: "minutes to resolve", Unit: " min"},
		Bubble: plot.BubbleScale{Label: "Customers affected", Radius: 24},
		Marks: []plot.Mark{
			plot.Dot{
				Name: "impact known",
				X:    plot.Floats{38, 12, 25, 6, 18, 4, 30},
				Y:    []float64{240, 95, 160, 45, 130, 30, 70},
				Size: []float64{12000, 4800, 3100, 1500, 900, 350, 120},
			},
			plot.Dot{
				Name: "being assessed",
				X:    plot.Floats{9, 22, 15},
				Y:    []float64{60, 110, 200},
			},
		},
	}
}

// ---- Binned cells -----------------------------------------------------------

// roomHeat shows where people spent their time in the meeting room, in
// minutes per 2 m square from its ceiling sensor. Cells colors each
// square by its step of the ramp and leaves a NaN one out; the walls and
// the table are a Shape drawn Over the opaque cells. EqualScale keeps the
// squares square. With positions rather than counts, plot.BinXY bins
// them, and plot.NiceThresholds picks the edges.
func roomHeat() *plot.Chart {
	nan := math.NaN() // no one there: not drawn
	return &plot.Chart{
		ID:         "room-heat",
		Title:      "Time spent in the meeting room",
		EqualScale: true,
		X:          plot.Axis{Label: "m", Domain: [2]float64{0, 12}, NoLine: true},
		Y:          plot.Axis{Label: "m", Domain: [2]float64{0, 8}, NoGrid: true},
		Marks: []plot.Mark{
			plot.Cells{
				Name: "minutes", X0: 0, Y0: 0, Size: 2, Cols: 6,
				Values: []float64{ // row by row, from the bottom
					4, 12, 9, 3, nan, 18,
					22, 41, 37, 15, 6, 9,
					25, 46, 40, 12, nan, 2,
					8, 19, 14, 5, 3, 1,
				},
				Thresholds: []float64{10, 20, 30, 40}, // five steps
			},
			plot.Shape{
				Figures: []plot.Figure{
					plot.ShapeRect(0, 0, 12, 8, 0),     // the walls
					plot.ShapeCircle(4, 4, 1.5),        // the table
					plot.ShapeLine(10, 0, 10, 0.9),     // the door, open
					plot.ShapeArc(10, 0, 0.9, 90, 180), // and its swing
				},
				Over:  true, // over the cells, which are opaque
				Label: "Drawn over the room's plan",
			},
		},
	}
}

// ---- Rules, shapes, domains and formats -------------------------------------

// rules adds RuleY marks: reference lines for targets and thresholds.
// They are annotations, not series: no color slot, no legend entry.
func rules() *plot.Chart {
	return &plot.Chart{
		ID:    "rules",
		Title: "Checkout latency against its objectives",
		Y:     plot.Axis{Label: "ms", Unit: " ms", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "p95", X: hours(24), Y: wave("checkout", 24, 210, 90)},
			plot.RuleY{Y: 250, Label: "250 ms objective"},
			plot.RuleY{Y: 400, Label: "page the on-call"},
		},
	}
}

// deploys adds a RuleX mark: a vertical line at each deploy. Its labels
// sit at the top of the plot, right of their rules, or left where there
// is no room; one that fits neither way is left to the description.
func deploys() *plot.Chart {
	at := func(h, m int) time.Time {
		return start.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
	}
	return &plot.Chart{
		ID:    "deploys",
		Title: "Error rate around the day's deploys",
		Y:     plot.Axis{Unit: "%", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "errors", X: hours(24), Y: wave("errors", 24, 0.8, 0.5)},
			plot.RuleX{
				X:      plot.Times{at(9, 30), at(15, 10), at(22, 40)},
				Labels: []string{"v2.4", "v2.5", "v2.6"},
			},
		},
	}
}

// maintenance adds a SpanX mark: each range From[i] to To[i] is shaded
// across the plot's height. Ranges that overlap are each drawn, so the
// shading adds up where they meet.
func maintenance() *plot.Chart {
	at := func(h, m int) time.Time {
		return start.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
	}
	return &plot.Chart{
		ID:    "maintenance",
		Title: "Queue depth through the night's maintenance",
		Y:     plot.Axis{Unit: " jobs", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "queued", X: hours(24), Y: wave("queued", 24, 140, 90)},
			plot.SpanX{
				From:   plot.Times{at(1, 0), at(3, 30), at(14, 0)},
				To:     plot.Times{at(4, 0), at(6, 0), at(16, 30)},
				Labels: []string{"backup", "upgrade", "failover test"},
			},
		},
	}
}

// targetZone adds a SpanY mark: the y range the readings should stay in,
// shaded across the plot's width. Like a rule's, its range joins the
// fitted y domain.
func targetZone() *plot.Chart {
	return &plot.Chart{
		ID:    "target-zone",
		Title: "Server room temperature against its target",
		Y:     plot.Axis{Label: "°C", Unit: " °C"},
		Marks: []plot.Mark{
			plot.Line{Name: "temperature", X: hours(24), Y: wave("room", 24, 22, 5)},
			plot.SpanY{From: 18, To: 24, Label: "target 18–24 °C"},
		},
	}
}

// fixedDomains fixes both axes instead of fitting the data: a percentage
// keeps its 0–100 scale, and today's chart spans the whole day while the
// data is still arriving.
func fixedDomains() *plot.Chart {
	day := [2]time.Time{start, start.Add(24 * time.Hour)}
	return &plot.Chart{
		ID:    "fixed-domains",
		Title: "CPU use today",
		X:     plot.Axis{TimeDomain: day},
		Y:     plot.Axis{Label: "%", Unit: "%", Domain: [2]float64{0, 100}},
		Marks: []plot.Mark{
			plot.Area{Name: "cpu", X: hours(15), Y: wave("cpu", 15, 45, 30)},
			plot.RuleY{Y: 80, Label: "scale out at 80%"},
		},
	}
}

// customFormats replaces the default labels, which follow US conventions,
// with a 24-hour clock and a "k" for thousands. TimeFormat is for ticks;
// TimeValueFormat is for tooltips, the table and the description.
func customFormats() *plot.Chart {
	clock := func(t time.Time) string { return t.Format("15:04") }
	full := func(t time.Time) string { return t.Format("2 Jan 2006 15:04") }
	thousands := func(v float64) string {
		return strconv.FormatFloat(v/1000, 'f', 1, 64) + "k"
	}
	orders := wave("orders", 24, 5200, 2100)
	return &plot.Chart{
		ID:    "custom-formats",
		Title: "Orders per hour",
		X:     plot.Axis{TimeFormat: clock, TimeValueFormat: full},
		Y:     plot.Axis{Label: "orders", Format: thousands},
		Marks: []plot.Mark{
			plot.Line{Name: "orders", X: hours(24), Y: orders},
		},
	}
}

// floorPlan places sensors on a room's plan, in meters. Shape draws the
// walls, a table, a door's swing and a rug (Fill) in data units, under
// the dots; EqualScale keeps a meter the same length across and up, so
// the table is round and the door's swing a quarter circle. Both domains
// are fixed, as EqualScale needs.
func floorPlan() *plot.Chart {
	return &plot.Chart{
		ID:         "floor-plan",
		Title:      "Sensors in the meeting room",
		EqualScale: true, // the plot narrows to 12 by 8, centered
		X:          plot.Axis{Label: "m", Domain: [2]float64{0, 12}, NoLine: true},
		Y:          plot.Axis{Label: "m", Domain: [2]float64{0, 8}, NoGrid: true},
		Marks: []plot.Mark{
			plot.Shape{
				Figures: []plot.Figure{plot.ShapeRect(7, 4.5, 11, 7.5, 0.3)},
				Fill:    true, // the rug: a faint wash, under the lines
			},
			plot.Shape{
				Figures: []plot.Figure{
					plot.ShapeRect(0, 0, 12, 8, 0),     // the walls
					plot.ShapeCircle(4, 4, 1.5),        // the table
					plot.ShapeLine(10, 0, 10, 0.9),     // the door, open
					plot.ShapeArc(10, 0, 0.9, 90, 180), // and its swing
				},
				Label: "Drawn over the room's plan",
			},
			plot.Dot{
				Name: "sensors",
				X:    plot.Floats{0.5, 4, 6.2, 9, 11.5, 2},
				Y:    []float64{7.5, 4, 1, 6, 3.5, 0.5},
			},
		},
	}
}

// ---- Type sizes, square bars, floor bands -----------------------------------

// gameShots follows a hockey game's shots on goal. TypeSizes draws the
// chart's text at 15–16 px while FontSize stays 12; DirectLabelsHide
// leaves the naming to the legend; and each power play is a 10 px SpanX
// band along the plot's floor instead of a full-height shade.
func gameShots() *plot.Chart {
	minute := plot.Floats{0, 5, 10, 15, 20, 25, 30, 35, 40, 45, 50, 55, 60}
	harbor := []float64{0, 2, 5, 7, 10, 13, 15, 18, 22, 24, 27, 31, 33}
	ridge := []float64{0, 3, 4, 6, 9, 11, 12, 14, 15, 18, 20, 21, 24}
	return &plot.Chart{
		ID:    "game-shots",
		Title: "Shots on goal through the game",
		TypeSizes: plot.TypeSizes{
			Tick: 16, AxisLabel: 15, RuleLabel: 16, Legend: 16,
		},
		DirectLabels: plot.DirectLabelsHide, // the legend names the teams
		X:            plot.Axis{Label: "minute", Domain: [2]float64{0, 60}},
		Y:            plot.Axis{Label: "shots", Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "Harbor", X: minute, Y: harbor, Curve: plot.CurveStep},
			plot.Line{Name: "Ridge", X: minute, Y: ridge, Curve: plot.CurveStep},
			plot.RuleX{X: plot.Floats{20, 40}, Labels: []string{"2nd", "3rd"}},
			// Power plays, in minutes: Height is in pixels up from the floor.
			plot.SpanX{
				From:   plot.Floats{6, 23.5, 41, 51},
				To:     plot.Floats{8, 25.5, 43, 53},
				Height: 10,
			},
		},
	}
}

// periodShots counts the same game's shots by period. BarRadius set to
// SquareCorners squares the bars' data ends, which are otherwise rounded
// by 4 px; the type sizes match the chart above.
func periodShots() *plot.Chart {
	periods := plot.Categories{"1st", "2nd", "3rd"}
	return &plot.Chart{
		ID:        "period-shots",
		Title:     "Shots on goal by period",
		BarRadius: plot.SquareCorners,
		TypeSizes: plot.TypeSizes{Tick: 16, AxisLabel: 15, Legend: 16},
		Y:         plot.Axis{Label: "shots"},
		Marks: []plot.Mark{
			plot.Bar{Name: "Harbor", X: periods, Y: []float64{10, 12, 11}},
			plot.Bar{Name: "Ridge", X: periods, Y: []float64{9, 6, 9}},
		},
	}
}

// ---- Long text, no data, untrusted text -------------------------------------

// longNames has a title, series names and categories too long for their
// space. They are cut with an ellipsis rather than overlapping; the
// tooltip, the table and the accessible name keep the full text.
func longNames() *plot.Chart {
	teams := plot.Categories{
		"Platform infrastructure and developer experience",
		"Payments",
		"Search relevance and ranking quality",
		"Mobile",
	}
	q3 := "Incidents in the third quarter of the fiscal year"
	q4 := "Incidents in the fourth quarter, after the reorganization"
	return &plot.Chart{
		ID: "long-names",
		Title: "Incidents per team in the last two quarters of the fiscal year, " +
			"not counting planned maintenance",
		ShowTitle: true, // draw the title inside the chart, where it has to fit
		Marks: []plot.Mark{
			plot.Bar{Name: q3, X: teams, Y: []float64{7, 3, 5, 2}},
			plot.Bar{Name: q4, X: teams, Y: []float64{4, 5, 2, 3}},
		},
	}
}

// empty has a series with no values yet. The chart still renders, with
// "No data" in the middle of the plot, so a page never breaks on an empty
// query.
func empty() *plot.Chart {
	return &plot.Chart{
		ID:    "empty",
		Title: "Error rate (nothing reported yet)",
		Y:     plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Line{Name: "errors", X: plot.Times{}, Y: nil},
		},
	}
}

// untrustedText puts markup in every string. Names and categories often
// come from users, so hyperplot escapes all text: the markup is shown,
// never run (spec/spec.md §3.6).
func untrustedText() *plot.Chart {
	names := plot.Categories{
		`<script>alert(1)</script>`, `Tom & Jerry`, `"quoted"`, `<b>bold?</b>`,
	}
	return &plot.Chart{
		ID:    "untrusted-text",
		Title: `Votes for <em>your</em> favorite`,
		Marks: []plot.Mark{
			plot.Bar{
				Name: `votes <img src=x onerror=alert(1)>`,
				X:    names,
				Y:    []float64{12, 30, 7, 19},
			},
		},
	}
}

// ---- Sparklines and tables --------------------------------------------------

// sparklines are compact, axis-free lines for stat tiles and table rows.
// Label and Unit make the accessible name ("Requests per second: first
// …, min …"); a NaN breaks the line, as in a chart.
func sparklines() []plot.Sparkline {
	errs := wave("errors", 30, 1.2, 0.6)
	errs[12], errs[13] = math.NaN(), math.NaN() // no data for two days
	return []plot.Sparkline{
		{Label: "Requests per second", Values: wave("rps", 30, 820, 140), Area: true},
		{Label: "p95 latency", Unit: " ms", Values: wave("p95", 30, 180, 30)},
		{Label: "Error rate", Unit: "%", Values: errs},
	}
}

// dataTable is an ordinary chart; the gallery shows its Chart.Table open
// below it. The table is the chart's accessible equivalent: a caption,
// one row per x value, one column per series (spec/spec.md §3.8).
func dataTable() *plot.Chart {
	weekdays := plot.Categories{"Mon", "Tue", "Wed", "Thu", "Fri"}
	return &plot.Chart{
		ID:    "data-table",
		Title: "Deploys this week",
		Stack: true,
		X:     plot.Axis{Label: "Day"}, // heads the table's first column
		Y:     plot.Axis{Unit: " deploys"},
		Marks: []plot.Mark{
			plot.Bar{Name: "succeeded", X: weekdays, Y: []float64{5, 8, 6, 9, 3}},
			plot.Bar{Name: "failed", X: weekdays, Y: []float64{1, 0, 2, 1, 0}},
		},
	}
}

// ---- Data helpers -----------------------------------------------------------
//
// The charts draw made-up data. These helpers keep it deterministic:
// every value is a pure function of a series name and an index, so the
// gallery renders the same bytes on every run.

// start is the first instant of every time axis.
var start = time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)

// hours returns n hourly instants from start.
func hours(n int) plot.Times {
	ts := make(plot.Times, n)
	for i := range ts {
		ts[i] = start.Add(time.Duration(i) * time.Hour)
	}
	return ts
}

// days returns n daily instants from start.
func days(n int) plot.Times {
	ts := make(plot.Times, n)
	for i := range ts {
		ts[i] = start.AddDate(0, 0, i)
	}
	return ts
}

// wave returns n values around base: a slow swing of ±amp/2 plus up to
// ±amp/2 of noise, rounded to one decimal place.
func wave(series string, n int, base, amp float64) []float64 {
	ys := make([]float64, n)
	for i := range ys {
		swing := math.Sin(float64(i) / 4)
		ys[i] = round1(base + amp/2*swing + amp*(noise(series, i)-0.5))
	}
	return ys
}

// round1 rounds to one decimal place, so tooltips read 21.4, not
// 21.396254.
func round1(v float64) float64 { return math.Round(v*10) / 10 }

// latencies returns n request latencies in whole milliseconds around
// median: log-normally spread, so the slow side is longer, and every
// 25th request stalled for two to four times as long.
func latencies(series string, n int, median float64) []float64 {
	ms := make([]float64, n)
	for i := range ms {
		u, v := 1-noise(series+"/u", i), noise(series+"/v", i) // u in (0, 1]
		z := math.Sqrt(-2*math.Log(u)) * math.Cos(2*math.Pi*v)
		ms[i] = median * math.Exp(0.3*z)
		if i%25 == 24 {
			ms[i] *= 2 + 2*noise(series+"/stall", i)
		}
		ms[i] = math.Round(ms[i])
	}
	return ms
}

// prices returns n days of open, high, low and close prices, to the
// cent, from first: each day opens where the last one closed and moves
// up to three dollars either way, and its wicks reach past both.
func prices(series string, n int, first float64) (open, high, low, closing []float64) {
	open, high = make([]float64, n), make([]float64, n)
	low, closing = make([]float64, n), make([]float64, n)
	last := first
	for i := range n {
		open[i] = last
		closing[i] = round2(last + 6*(noise(series, i)-0.5))
		top, bottom := math.Max(open[i], closing[i]), math.Min(open[i], closing[i])
		high[i] = round2(top + 1.5*noise(series+"/high", i))
		low[i] = round2(bottom - 1.5*noise(series+"/low", i))
		last = closing[i]
	}
	return open, high, low, closing
}

// average returns the mean of each value and the k-1 before it: NaN
// until there are k values, which leaves a gap at the line's start.
func average(ys []float64, k int) []float64 {
	out := make([]float64, len(ys))
	sum := 0.0
	for i, y := range ys {
		sum += y
		if i >= k {
			sum -= ys[i-k]
		}
		out[i] = math.NaN()
		if i >= k-1 {
			out[i] = round2(sum / float64(k))
		}
	}
	return out
}

// round2 rounds to cents.
func round2(v float64) float64 { return math.Round(v*100) / 100 }

// noise is a deterministic number in [0, 1) for a series and an index:
// FNV-1a of both, finished with the splitmix64 mixer. (FNV-1a alone
// barely changes its high bits when only the last digit changes.)
func noise(series string, i int) float64 {
	h := fnv.New64a()
	_, _ = io.WriteString(h, series+"/"+strconv.Itoa(i))
	x := h.Sum64()
	x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	x ^= x >> 31
	return float64(x>>11) / (1 << 53)
}
