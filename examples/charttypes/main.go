// Command charttypes draws the chart-type index at the top of the
// repository's README: one small standalone SVG per chart type, in a light
// and a dark file, in the order of the live charts at
// https://hyperplot.vibehyper.media/charts/.
//
//	go run ./examples/charttypes                               # to a temp directory
//	go run ./examples/charttypes -out ../hyperplot-charttypes  # or one you pick
//
// The README shows the copies in preview/, which the package's test keeps
// equal to what this command writes; `make golden` rewrites them after a
// renderer change. Pick a directory outside the repository, so the files
// don't show up in git status.
//
// Each chart is 320 × 160 with Chart.Standalone set, as in
// examples/recipes/standalone-svg, so it carries its stylesheet and shows
// in an <img> tag. Its palette is fixed (light in <slug>.svg, dark in
// <slug>-dark.svg) rather than following the reader's color scheme: the
// README's <picture> picks the file, and GitHub's theme need not match the
// reader's system preference. A sparkline has no standalone mode, so the
// sparklines file is one SVG that holds three sparklines and the same
// stylesheet. The data is fixed: no clock and no randomness, so every run
// writes the same bytes.
package main

import (
	"bytes"
	"encoding/xml"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/ironystock/hyperplot/plot"
)

// The size of every file: 2:1, legible at about 240 to 320 px wide.
const width, height = 320, 160

// tile is one chart type in the README's grid.
type tile struct {
	// Slug names the files (<slug>.svg, <slug>-dark.svg) and the live
	// chart's page, https://hyperplot.vibehyper.media/charts/<slug>/.
	Slug string
	// Title is the caption under the thumbnail.
	Title string
	// Constructors are the Go values (and, for horizontal bars, bubbles and
	// donuts, the field) that draw the type.
	Constructors []string
	// Alt is the files' <title> and the README's alt text. On a chart it
	// is also the visible title, so it stays short.
	Alt string
	// chart draws the chart; nil for the sparklines, which are not a
	// chart.
	chart func() *plot.Chart
}

// tiles are the chart types, in the README's order.
var tiles = []tile{
	{"line", "Line", []string{"plot.Line"}, "Requests per second", lineChart},
	{"area", "Area", []string{"plot.Area"}, "Storage used, TB", areaChart},
	{"bar", "Bar", []string{"plot.Bar"}, "Deploys per quarter", barChart},
	{
		"horizontal", "Horizontal bar",
		[]string{"plot.Bar", "Horizontal"},
		"First response by queue, hours", horizontalChart,
	},
	{
		"histogram", "Histogram",
		[]string{"plot.Bins"},
		"Requests by latency, ms", histogramChart,
	},
	{
		"waterfall", "Waterfall",
		[]string{"plot.Waterfall"},
		"Revenue bridge, $k", waterfallChart,
	},
	{"box", "Box plot", []string{"plot.Box"}, "Latency by region, ms", boxChart},
	{
		"candle", "Candlestick",
		[]string{"plot.Candle"},
		"Share price, 20 days", candleChart,
	},
	{
		"pie", "Pie",
		[]string{"plot.Pie"},
		"Budget by team", pieChart,
	},
	{
		"donut", "Donut",
		[]string{"plot.Pie", "Hole"},
		"Visits by source", donutChart,
	},
	{
		"funnel", "Funnel",
		[]string{"plot.Funnel"},
		"Signups, last week", funnelChart,
	},
	{
		"treemap", "Treemap",
		[]string{"plot.Treemap"},
		"Disk use, GB", treemapChart,
	},
	{
		"bullet", "Bullet",
		[]string{"plot.Bullet"},
		"Revenue against target, $k", bulletChart,
	},
	{
		"gauge", "Gauge",
		[]string{"plot.Gauge"},
		"CPU load", gaugeChart,
	},
	{
		"heatmap", "Heatmap",
		[]string{"plot.Heatmap"},
		"Tickets by day and shift", heatmapChart,
	},
	{
		"radar", "Radar",
		[]string{"plot.Radar"},
		"Two laptops, scored", radarChart,
	},
	{
		"units", "Units",
		[]string{"plot.Units"},
		"Seats on the 8:15", unitsChart,
	},
	{
		"dumbbell", "Dumbbell",
		[]string{"plot.Dumbbell"},
		"Commute in 2020 and 2025, min", dumbbellChart,
	},
	{
		"slope", "Slope",
		[]string{"plot.Line", "EndLabels"},
		"Share of energy by source", slopeChart,
	},
	{
		"diverging", "Diverging bars",
		[]string{"plot.Diverging"},
		"Survey answers", divergingChart,
	},
	{
		"scatter", "Scatter",
		[]string{"plot.Dot"},
		"Latency vs payload size", scatterChart,
	},
	{
		"bubble", "Bubble",
		[]string{"plot.Dot", "Size"},
		"Services by CPU and latency", bubbleChart,
	},
	{
		"annotations", "Annotations",
		[]string{"plot.RuleY", "plot.RuleX", "plot.SpanX", "plot.SpanY"},
		"p95 latency around a deploy", annotationsChart,
	},
	{
		"sparklines", "Sparklines and tables",
		[]string{"plot.Sparkline"},
		"Sparklines of requests, latency and errors", nil,
	},
}

func main() {
	out := flag.String("out", filepath.Join(os.TempDir(), "hyperplot-charttypes"),
		"directory to write the files to")
	flag.Parse()
	names, err := write(*out)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote %d files to %s", len(names), *out)
}

// write renders every tile, light and dark, into dir and returns the file
// names in tile order, each light file before its dark one.
func write(dir string) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var names []string
	for _, t := range tiles {
		for _, dark := range []bool{false, true} {
			name := fileName(t.Slug, dark)
			b, err := t.render(dark)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
				return nil, err
			}
			names = append(names, name)
		}
	}
	return names, nil
}

// fileName is the tile's light or dark file.
func fileName(slug string, dark bool) string {
	if dark {
		return slug + "-dark.svg"
	}
	return slug + ".svg"
}

// theme is the default palette, light or dark, fixed whatever the reader's
// color scheme.
func theme(dark bool) plot.Theme {
	d := plot.DefaultTheme()
	if dark {
		return plot.Theme{Light: d.Dark, Dark: d.Dark}
	}
	return plot.Theme{Light: d.Light, Dark: d.Light}
}

// render draws the tile's light or dark file. Every file has its own ids
// (ct-<slug>, ct-<slug>-dark), so a page can inline several.
func (t tile) render(dark bool) ([]byte, error) {
	id := "ct-" + t.Slug
	if dark {
		id += "-dark"
	}
	th := theme(dark)
	if t.chart == nil {
		return sparklines(id, t.Alt, th)
	}
	c := t.chart()
	c.ID = id
	c.Title = t.Alt
	c.Width, c.Height = width, height
	c.Standalone = true // embed the stylesheet, draw a background and the title
	c.Theme = &th
	return c.Render()
}

// hours returns n times step apart from 2026-03-03 h:00 UTC.
func hours(h, n int, step time.Duration) plot.Times {
	start := time.Date(2026, 3, 3, h, 0, 0, 0, time.UTC)
	xs := make(plot.Times, n)
	for i := range xs {
		xs[i] = start.Add(time.Duration(i) * step)
	}
	return xs
}

// lineChart is a day of traffic for two services, every two hours.
func lineChart() *plot.Chart {
	xs := hours(0, 13, 2*time.Hour)
	return &plot.Chart{
		Legend: plot.LegendHide, // the lines are named at their ends
		X:      plot.Axis{Ticks: 4},
		Y:      plot.Axis{Ticks: 3, Zero: true},
		Marks: []plot.Mark{
			plot.Line{Name: "api", X: xs, Y: []float64{
				310, 260, 230, 250, 340, 480, 560, 590, 570, 540, 500, 430, 360,
			}},
			plot.Line{Name: "web", X: xs, Y: []float64{
				120, 100, 90, 95, 150, 230, 280, 300, 290, 270, 240, 200, 150,
			}},
		},
	}
}

// areaChart is a year of storage in two tiers, stacked.
func areaChart() *plot.Chart {
	xs := make(plot.Times, 12)
	for i := range xs {
		xs[i] = time.Date(2026, time.Month(i+1), 1, 0, 0, 0, 0, time.UTC)
	}
	return &plot.Chart{
		Stack:  true,
		Legend: plot.LegendHide, // the areas are named at their ends
		X:      plot.Axis{Ticks: 4},
		Y:      plot.Axis{Ticks: 3},
		Marks: []plot.Mark{
			plot.Area{Name: "cold", X: xs, Y: []float64{
				8, 8.4, 8.9, 9.6, 10.1, 10.9, 11.6, 12.2, 13, 13.5, 14.3, 15,
			}},
			plot.Area{Name: "hot", X: xs, Y: []float64{
				4.1, 4.3, 4.6, 4.8, 5.2, 5.5, 5.9, 6.1, 6.6, 7, 7.3, 7.8,
			}},
		},
	}
}

// barChart compares two years' deploys, quarter by quarter.
func barChart() *plot.Chart {
	q := plot.Categories{"Q1", "Q2", "Q3", "Q4"}
	return &plot.Chart{
		Y: plot.Axis{Ticks: 2},
		Marks: []plot.Mark{
			plot.Bar{Name: "2025", X: q, Y: []float64{42, 51, 47, 58}},
			plot.Bar{Name: "2026", X: q, Y: []float64{55, 63, 60, 71}},
		},
	}
}

// horizontalChart ranks support queues by their wait: names too long to
// stand under columns.
func horizontalChart() *plot.Chart {
	return &plot.Chart{
		Horizontal: true,
		Y:          plot.Axis{Ticks: 3},
		Marks: []plot.Mark{plot.Bar{
			Name: "First response",
			X:    plot.Categories{"Integrations", "Data exports", "Billing", "Sign-in"},
			Y:    []float64{6.8, 4.1, 3.5, 1.2},
		}},
	}
}

// funnelChart is a week of signups, stage by stage.
func funnelChart() *plot.Chart {
	return &plot.Chart{
		Marks: []plot.Mark{plot.Funnel{
			Name: "People",
			X:    plot.Categories{"Visit", "Sign up", "Confirm", "Pay"},
			Y:    []float64{1200, 480, 310, 95},
		}},
	}
}

// waterfallChart walks one quarter's revenue to the next: an opening
// total, two increases, a decrease and the closing total.
func waterfallChart() *plot.Chart {
	return &plot.Chart{
		Y: plot.Axis{Ticks: 2},
		Marks: []plot.Mark{plot.Waterfall{
			Name:   "Revenue",
			X:      plot.Categories{"Q1", "New", "Upsell", "Churn", "Q2"},
			Y:      []float64{120, 34, 15, -27, math.NaN()},
			Totals: []bool{true, false, false, false, true},
		}},
	}
}

// pieChart is a budget by team, each slice labeled with its share.
func pieChart() *plot.Chart {
	return &plot.Chart{
		Legend: plot.LegendHide, // the slices are named beside the pie
		Marks: []plot.Mark{plot.Pie{
			Name: "Budget",
			X:    plot.Categories{"Platform", "Product", "Data", "Security"},
			Y:    []float64{40, 30, 18, 12},
		}},
	}
}

// donutChart is a site's visits by where they came from, with the smallest
// sources folded into Other.
func donutChart() *plot.Chart {
	return &plot.Chart{
		Legend: plot.LegendHide, // the slices are named beside the donut
		Marks: []plot.Mark{plot.Pie{
			Name:  "Visits",
			X:     plot.Categories{"Search", "Direct", "Email", "Social", "Other"},
			Y:     []float64{44, 25, 13, 10, 8},
			Other: "Other",
			Hole:  0.6,
		}},
	}
}

// treemapChart is a disk's use in two groups, each file kind sized by its
// share.
func treemapChart() *plot.Chart {
	return &plot.Chart{
		Legend: plot.LegendHide, // the groups are named on their tiles
		Y:      plot.Axis{Label: "Size", Unit: " GB"},
		Marks: []plot.Mark{
			plot.Treemap{
				Name: "Media",
				X:    plot.Categories{"Video", "Photos", "Audio"},
				Y:    []float64{46, 24, 9},
			},
			plot.Treemap{
				Name: "Work",
				X:    plot.Categories{"Data", "Code", "Docs"},
				Y:    []float64{22, 12, 7},
			},
		},
	}
}

// bulletChart is revenue against a target, over the ranges that say how
// good it is.
func bulletChart() *plot.Chart {
	return &plot.Chart{
		Legend:     plot.LegendHide, // no room; the tooltips name the ranges
		Horizontal: true,
		Y:          plot.Axis{Ticks: 3},
		Marks: []plot.Mark{plot.Bullet{
			Name:   "Revenue",
			X:      plot.Categories{"North", "South", "West"},
			Y:      []float64{270, 190, 140},
			Target: []float64{250, 220, 130},
			Ranges: []plot.Range{{To: 150, Label: "Poor"}, {To: 225, Label: "Fair"}, {To: 300, Label: "Good"}},
		}},
	}
}

// gaugeChart is a load on a scale of its own, with the level to stay under.
func gaugeChart() *plot.Chart {
	return &plot.Chart{
		Legend: plot.LegendHide, // the value's range is named under it
		Y:      plot.Axis{Unit: "%"},
		Marks: []plot.Mark{plot.Gauge{
			Name: "CPU", Value: 72, Max: 100, Target: 80,
			Ranges: []plot.Range{{To: 50, Label: "Low"}, {To: 80, Label: "Normal"}, {To: 100, Label: "High"}},
		}},
	}
}

// heatmapChart is the tickets opened in each shift of a working week, with
// the counts in the cells.
func heatmapChart() *plot.Chart {
	m := plot.Heatmap{Name: "Tickets", Thresholds: []float64{5, 10, 20, 30}, ShowValues: true}
	days := []string{"Mon", "Tue", "Wed", "Thu", "Fri"}
	for i, shift := range []string{"Night", "Day", "Evening"} {
		counts := [][]float64{{3, 2, 4, 6, 1}, {34, 27, 22, 25, 12}, {16, 14, 9, 11, 8}}[i]
		for d, day := range days {
			m.X = append(m.X, day)
			m.Rows = append(m.Rows, shift)
			m.Y = append(m.Y, counts[d])
		}
	}
	return &plot.Chart{Legend: plot.LegendHide, Marks: []plot.Mark{m}} // the counts are printed
}

// radarChart is two laptops over the same five scores.
func radarChart() *plot.Chart {
	aspects := plot.Categories{"Speed", "Display", "Battery", "Weight", "Price"}
	return &plot.Chart{
		Legend: plot.LegendHide,       // no room at this size for the
		X:      plot.Axis{Hide: true}, // names: the tooltips give them
		Y:      plot.Axis{Domain: [2]float64{0, 100}, Ticks: 2, Hide: true},
		Marks: []plot.Mark{
			plot.Radar{Name: "Pro", X: aspects, Y: []float64{96, 90, 62, 45, 40}},
			plot.Radar{Name: "Air", X: aspects, Y: []float64{58, 72, 94, 92, 78}},
		},
	}
}

// unitsChart is the seats taken and free in each car of a train.
func unitsChart() *plot.Chart {
	cars := plot.Categories{"Car 1", "Car 2", "Car 3"}
	return &plot.Chart{
		Marks: []plot.Mark{
			plot.Units{Name: "Taken", X: cars, Y: []float64{17, 12, 9}},
			plot.Units{Name: "Free", X: cars, Y: []float64{3, 8, 11}},
		},
	}
}

// dumbbellChart is the commute in three cities in two years. The shapes tell
// the years apart without the legend.
func dumbbellChart() *plot.Chart {
	cities := plot.Categories{"Austin", "Chicago", "Denver"}
	return &plot.Chart{
		Horizontal: true,
		Y:          plot.Axis{Ticks: 3},
		Marks: []plot.Mark{
			plot.Dumbbell{Name: "2020", X: cities, Y: []float64{24, 38, 31}},
			plot.Dumbbell{Name: "2025", X: cities, Y: []float64{29, 33, 22}},
		},
	}
}

// slopeChart is where power came from in two years, each source named at
// the ends of its line.
func slopeChart() *plot.Chart {
	years := plot.Categories{"2020", "2025"}
	c := &plot.Chart{
		Legend: plot.LegendHide, // the ends of the lines name them
		Y:      plot.Axis{Unit: "%", Ticks: 3},
	}
	for _, s := range []struct {
		name     string
		from, to float64
	}{{"Coal", 38, 24}, {"Gas", 27, 35}, {"Wind", 6, 12}} {
		c.Marks = append(c.Marks, plot.Line{
			Name: s.name, X: years, Y: []float64{s.from, s.to}, Points: true, EndLabels: true,
		})
	}
	return c
}

// divergingChart is a survey: disagreement left of the line, agreement
// right of it, and the neutral answers centered on it.
func divergingChart() *plot.Chart {
	questions := plot.Categories{"Quick", "Friendly", "Fair price"}
	return &plot.Chart{
		Legend:     plot.LegendHide, // no room; the tooltips name the levels
		Horizontal: true,
		Y:          plot.Axis{Unit: "%", Ticks: 5},
		Marks: []plot.Mark{
			plot.Diverging{Name: "Strongly disagree", X: questions, Y: []float64{8, 6, 17}},
			plot.Diverging{Name: "Disagree", X: questions, Y: []float64{17, 11, 26}},
			plot.Diverging{Name: "Neutral", X: questions, Y: []float64{15, 12, 21}, Neutral: true},
			plot.Diverging{Name: "Agree", X: questions, Y: []float64{38, 41, 25}},
			plot.Diverging{Name: "Strongly agree", X: questions, Y: []float64{22, 30, 11}},
		},
	}
}

// boxChart is response times in three regions, each with its outliers.
func boxChart() *plot.Chart {
	return &plot.Chart{
		Y: plot.Axis{Ticks: 3, Domain: [2]float64{50, 300}},
		Marks: []plot.Mark{plot.Box{
			Name: "Latency",
			X:    plot.Categories{"us", "eu", "ap"},
			Samples: [][]float64{
				{82, 88, 91, 94, 96, 99, 101, 104, 107, 110, 114, 119, 126, 138, 171},
				{95, 102, 108, 112, 115, 118, 121, 125, 129, 133, 138, 144, 152, 160, 168},
				{120, 131, 139, 146, 150, 155, 161, 166, 172, 179, 186, 194, 205, 221, 262},
			},
		}},
	}
}

// candleChart is 20 days of a share price, rising with pullbacks.
func candleChart() *plot.Chart {
	start := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	xs := make(plot.Times, 20)
	for i := range xs {
		xs[i] = start.AddDate(0, 0, i)
	}
	return &plot.Chart{
		X: plot.Axis{Ticks: 3},
		Y: plot.Axis{Ticks: 3},
		Marks: []plot.Mark{plot.Candle{
			Name: "Price",
			X:    xs,
			Open: []float64{
				100.6, 101.3, 102.6, 101.9, 103.5, 104.0, 103.1, 102.3, 103.8, 105.7,
				106.2, 105.0, 104.5, 106.1, 107.9, 107.0, 109.0, 110.1, 109.1, 108.0,
			},
			High: []float64{
				101.8, 102.9, 102.9, 103.9, 104.6, 104.4, 103.5, 104.3, 106.0, 106.9,
				106.5, 105.4, 106.4, 108.3, 108.4, 109.3, 110.8, 110.5, 109.6, 110.1,
			},
			Low: []float64{
				100.1, 101.0, 101.4, 101.5, 103.1, 102.7, 101.7, 102.0, 103.5, 105.4,
				104.8, 103.9, 104.1, 105.8, 106.7, 106.6, 108.6, 108.7, 107.6, 107.6,
			},
			Close: []float64{
				101.2, 102.5, 101.8, 103.4, 104.1, 103.0, 102.2, 103.9, 105.6, 106.3,
				105.1, 104.4, 106.0, 107.8, 107.1, 108.9, 110.2, 109.0, 108.1, 109.7,
			},
		}},
	}
}

// scatterChart is latency against payload size, from cache and from the
// origin.
func scatterChart() *plot.Chart {
	return &plot.Chart{
		X: plot.Axis{Ticks: 4, Unit: " KB"},
		Y: plot.Axis{Ticks: 2, Unit: " ms"},
		Marks: []plot.Mark{
			plot.Dot{
				Name: "cache",
				X:    plot.Floats{4, 9, 15, 22, 28, 35, 41, 50, 58, 66, 74, 83},
				Y:    []float64{18, 21, 24, 23, 29, 31, 30, 36, 38, 41, 45, 47},
			},
			plot.Dot{
				Name: "origin",
				X:    plot.Floats{6, 12, 19, 25, 31, 38, 46, 53, 61, 70, 78, 88},
				Y:    []float64{62, 71, 69, 84, 90, 88, 104, 111, 109, 126, 131, 142},
			},
		},
	}
}

// bubbleChart is services by CPU and p95 latency, each bubble's area its
// requests per minute. Bubble.Max is fixed, so the largest service is
// drawn just under Radius; the large bubbles come first in each series,
// so the small ones are drawn over them. Every bubble fits inside the
// automatic domains' round ends, so they are kept.
func bubbleChart() *plot.Chart {
	return &plot.Chart{
		X:      plot.Axis{Ticks: 4, Unit: "%"},
		Y:      plot.Axis{Ticks: 2, Unit: " ms"},
		Bubble: plot.BubbleScale{Label: "Requests", Unit: "/min", Max: 50000, Radius: 14},
		Marks: []plot.Mark{
			plot.Dot{
				Name: "web",
				X:    plot.Floats{58, 34, 46, 24},
				Y:    []float64{180, 130, 270, 220},
				Size: []float64{46000, 21000, 9000, 3500},
			},
			plot.Dot{
				Name: "batch",
				X:    plot.Floats{72, 40, 64},
				Y:    []float64{300, 330, 230},
				Size: []float64{28000, 12000, 5000},
			},
		},
	}
}

// histogramChart counts requests by latency in intervals of 20 ms, from 0
// to 320 ms: 16 counts need 17 edges. (From raw values, plot.BinEdges and
// plot.BinCounts make both.)
func histogramChart() *plot.Chart {
	counts := []float64{4, 21, 58, 96, 118, 109, 87, 66, 47, 34, 23, 16, 10, 7, 4, 2}
	edges := make(plot.Floats, len(counts)+1)
	for i := range edges {
		edges[i] = float64(i) * 20
	}
	return &plot.Chart{
		X:     plot.Axis{Ticks: 4},
		Y:     plot.Axis{Ticks: 3},
		Marks: []plot.Mark{plot.Bins{Name: "Requests", Edges: edges, Y: counts}},
	}
}

// annotationsChart is two hours of latency with its usual range, a
// target, a deploy that spikes it, and a maintenance window.
func annotationsChart() *plot.Chart {
	xs := hours(14, 25, 5*time.Minute)
	deploy := xs[8]
	return &plot.Chart{
		X: plot.Axis{Ticks: 3},
		Y: plot.Axis{Ticks: 3},
		Marks: []plot.Mark{
			plot.Line{Name: "p95", X: xs, Y: []float64{
				182, 178, 185, 190, 184, 188, 193, 187,
				231, 262, 274, 258, 236, 214, 201, 196,
				190, 186, 183, 188, 185, 181, 184, 187, 182,
			}},
			plot.SpanY{From: 170, To: 200},
			plot.RuleY{Y: 250, Label: "SLO"},
			plot.RuleX{X: plot.Times{deploy}, Labels: []string{"Deploy"}},
			plot.SpanX{
				From:   plot.Times{xs[16]},
				To:     plot.Times{xs[20]},
				Labels: []string{"Maint."},
			},
		},
	}
}

// spark is one row of the sparklines file.
type spark struct {
	name, value string
	s           plot.Sparkline
}

// sparks are the sparklines file's rows: a stat tile's name, latest value
// and trend.
var sparks = []spark{
	{"Requests/s", "1,284", plot.Sparkline{
		Label: "Requests per second", Area: true, Values: []float64{
			820, 860, 840, 910, 980, 950, 1020, 1090, 1060, 1130, 1110, 1180,
			1150, 1210, 1240, 1190, 1230, 1270, 1250, 1300, 1260, 1290, 1270, 1284,
		},
	}},
	{"p95 latency", "212 ms", plot.Sparkline{
		Label: "p95 latency", Unit: " ms", Values: []float64{
			188, 192, 185, 190, 196, 201, 194, 189, 236, 268, 254, 231,
			214, 206, 199, 203, 197, 205, 210, 202, 208, 215, 209, 212,
		},
	}},
	{"Error rate", "0.4%", plot.Sparkline{
		Label: "Error rate", Unit: "%", Values: []float64{
			0.9, 0.8, 1.1, 0.9, 0.7, 0.8, 0.6, 0.7, 1.4, 1.9, 1.2, 0.8,
			0.7, 0.6, 0.5, 0.6, 0.5, 0.4, 0.5, 0.4, 0.5, 0.3, 0.4, 0.4,
		},
	}},
}

// Row geometry of the sparklines file.
const (
	sparkTop  = 10  // the first row's top
	sparkRow  = 47  // row pitch
	sparkX    = 118 // the sparklines' left edge
	sparkW    = 186 // sparkline width
	sparkH    = 36  // sparkline height
	sparkFont = 13  // the names' font size; values are 16
)

// sparklines draws the sparks as one standalone file: a background, then a
// row per spark with its name and value on the left and the sparkline on
// the right. The stylesheet colors the sparklines; the background and text
// take the palette's colors as attributes, since the palette is fixed. The
// file is a picture of sparklines, not a chart (spec/spec.md §6.4): its
// root has no hp class.
func sparklines(id, alt string, th plot.Theme) ([]byte, error) {
	pal := th.Light
	var b bytes.Buffer
	n := strconv.Itoa
	w, h := n(width), n(height)
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" id="` + id +
		`" viewBox="0 0 ` + w + ` ` + h + `" width="` + w + `" height="` + h +
		`" role="img" aria-labelledby="` + id + `-title"` +
		` font-family="system-ui, -apple-system, 'Segoe UI', sans-serif"` +
		` font-size="` + n(sparkFont) + `">`)
	b.WriteString(`<title id="` + id + `-title">`)
	if err := xml.EscapeText(&b, []byte(alt)); err != nil {
		return nil, err
	}
	b.WriteString(`</title><style>` + th.CSS() + `</style>`)
	b.WriteString(`<rect width="` + w + `" height="` + h + `" fill="` +
		pal.Surface + `"/>`)
	for i := range sparks {
		s := &sparks[i]
		top := sparkTop + i*sparkRow
		if i > 0 {
			y := n(top - 5)
			b.WriteString(`<line x1="16" x2="` + n(width-16) + `" y1="` + y +
				`" y2="` + y + `" stroke="` + pal.Grid + `"/>`)
		}
		b.WriteString(`<g transform="translate(0 ` + n(top) + `)">`)
		b.WriteString(`<text x="16" y="15" fill="` + pal.TextMuted + `">`)
		if err := xml.EscapeText(&b, []byte(s.name)); err != nil {
			return nil, err
		}
		b.WriteString(`</text><text x="16" y="34" font-size="16" font-weight="600" fill="` +
			pal.Text + `">`)
		if err := xml.EscapeText(&b, []byte(s.value)); err != nil {
			return nil, err
		}
		sl := s.s // a copy: sparks stays as declared
		sl.Width, sl.Height = sparkW, sparkH
		svg, err := sl.Render()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.name, err)
		}
		b.WriteString(`</text><g transform="translate(` + n(sparkX) + ` 0)">`)
		b.Write(svg)
		b.WriteString(`</g></g>`)
	}
	b.WriteString("</svg>\n")
	return b.Bytes(), nil
}
