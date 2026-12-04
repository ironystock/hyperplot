// The box page: distributions drawn as box-and-whisker summaries, in
// every mode the extension gives them. A Box's x is Categories, so like
// bars it sits on a band axis: it can be polled, selected, sized and
// themed, but not brushed or slid (the Gaps below). Each card names one
// func of this file, which the page shows beside the chart it returns.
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

// boxPage registers the box cards.
var boxPage = Page{
	Slug:  "box",
	Title: "Box plot",
	Lede: "Distributions as boxes and whiskers: from raw samples or precomputed " +
		"summaries, side by side, with outliers; polled, selected, sized to their " +
		"box and themed. Always on a band axis.",
	File: "box.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Latency by region", Modes: []Mode{Static}, Chart: boxLatency,
				Note: "Box computes each box from 200 raw samples: the quartiles (R's type 7, as NumPy and d3 do), whiskers by Tukey's rule, and every request beyond them as an outlier. Hover a box for its five numbers, its outliers and its count.",
			},
			{
				Title: "Side by side", Modes: []Mode{Static}, Chart: boxSideBySide,
				Note: "Two Box marks over the same categories stand side by side, like grouped bars, each in its series color. The table gives each series a group of columns.",
			},
			{
				Title: "Precomputed summaries", Modes: []Mode{Static}, Chart: boxStats,
				Note: "BoxStats takes the five numbers from a metrics store instead of samples: no outliers and no count. A summary with a missing field is no data, and one out of order is not drawn; the description counts it.",
			},
			{
				Title: "Tukey or the extremes", Modes: []Mode{Static}, Chart: boxMinMax,
				Note: "The same samples twice: Tukey's whiskers with outliers, and MinMax, whose whiskers reach the fastest and slowest requests with no outliers.",
			},
			{
				Title: "Few samples", Modes: []Mode{Static}, Chart: boxFewSamples,
				Note: "One sample is a flat box with no whiskers, and so is a category whose samples are all equal. A category with none draws nothing and reads as no data.",
			},
			{
				Title: "A target", Modes: []Mode{Static}, Chart: boxTarget,
				Note: "A RuleY is the one other mark a box shares its chart with. The y axis takes in the rule and every whisker and outlier; it does not start at zero unless Y.Zero asks.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: boxPoll,
				Note: "Polls every 2 s. The samples move every 10 s, so most polls are a bodiless 304; a new bucket morphs each box and median in place, under the same ids.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: boxSelect, Detail: boxSelectPanel,
				Note: "Click a box for a histogram of the samples behind it, or focus the chart, move with the arrow keys and press Enter.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: boxAutosize,
				Note: "Resize the window: the boxes are drawn again at the box's width. Narrower, the month names are shortened to their bands, then thinned.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: boxAutosizeBoth,
				Note:  "The box's height comes from CSS, so the chart takes both its width and height.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: boxThemes,
				Note: "Three series in slots 1 to 3. The stylesheet and data-theme pick each series color, the box's light wash and the surface inside each outlier.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "No slide: box plots sit on a band axis. A Box's x is " +
			`Categories, drawn with data-hp-x="band", and the client slides only ` +
			"a time or linear x (spec/spec.md §6.8.3, rule 1). A polled box plot " +
			"still morphs; the line and candlestick pages slide a chart over SSE."},
		{Brush, "No brush: box plots sit on a band axis. The client brushes only " +
			"a chart whose x is time or linear (spec/spec.md §6.6). The line, " +
			"candlestick and scatter pages brush to zoom."},
	},
}

// ---- Static -----------------------------------------------------------------

// boxRegions are the categories of most cards.
var boxRegions = plot.Categories{"us-east", "us-west", "eu-west", "ap-south"}

// boxLatency summarizes 200 requests per region. Box sorts a copy of
// each region's samples, so the caller's slices stay as they were.
func boxLatency(Frame) *plot.Chart {
	samples := make([][]float64, len(boxRegions))
	for i, region := range boxRegions {
		samples[i] = boxLatencies(region, 0, 200, 60+20*float64(i))
	}
	return &plot.Chart{
		ID:    "box-latency",
		Title: "Request latency by region",
		Y:     plot.Axis{Label: "ms", Unit: " ms"},
		Marks: []plot.Mark{
			plot.Box{Name: "latency", X: boxRegions, Samples: samples},
		},
	}
}

// boxSideBySide compares two releases' latencies per endpoint: one Box
// mark each, over the same categories.
func boxSideBySide(Frame) *plot.Chart {
	endpoints := plot.Categories{"/search", "/cart", "/checkout", "/login"}
	before := make([][]float64, len(endpoints))
	after := make([][]float64, len(endpoints))
	for i, e := range endpoints {
		before[i] = boxLatencies("v1.4"+e, 0, 120, 90+15*float64(i))
		after[i] = boxLatencies("v1.5"+e, 0, 120, 70+10*float64(i))
	}
	return &plot.Chart{
		ID:    "box-side-by-side",
		Title: "Latency by endpoint, before and after the release",
		Y:     plot.Axis{Label: "ms", Unit: " ms"},
		Marks: []plot.Mark{
			plot.Box{Name: "v1.4", X: endpoints, Samples: before},
			plot.Box{Name: "v1.5", X: endpoints, Samples: after},
		},
	}
}

// boxStats draws summaries a metrics store computed: the five numbers
// per device, no samples. TV has no p25 (NaN), so it is no data; the
// watch's median is below its first quartile, so it is not drawn.
func boxStats(Frame) *plot.Chart {
	devices := plot.Categories{"desktop", "tablet", "mobile", "TV", "watch"}
	stats := []plot.BoxStats{
		{Low: 0.6, Q1: 1.1, Median: 1.4, Q3: 1.9, High: 3.1},
		{Low: 0.8, Q1: 1.4, Median: 1.8, Q3: 2.4, High: 3.9},
		{Low: 1.1, Q1: 2.0, Median: 2.7, Q3: 3.6, High: 6.0},
		{Low: 1.5, Q1: math.NaN(), Median: 3.0, Q3: 4.2, High: 6.5},
		{Low: 1.2, Q1: 2.9, Median: 2.5, Q3: 3.8, High: 5.2}, // out of order
	}
	return &plot.Chart{
		ID:    "box-stats",
		Title: "Page load time by device",
		Y:     plot.Axis{Label: "s", Unit: " s"},
		Marks: []plot.Mark{
			plot.Box{Name: "page load", X: devices, Stats: stats},
		},
	}
}

// boxMinMax draws the same samples with Tukey's whiskers and with
// MinMax, which reach the extremes and leave no outliers.
func boxMinMax(Frame) *plot.Chart {
	samples := make([][]float64, len(boxRegions))
	for i, region := range boxRegions {
		samples[i] = boxLatencies(region, 0, 200, 60+20*float64(i))
	}
	return &plot.Chart{
		ID:    "box-min-max",
		Title: "Request latency by region, two kinds of whisker",
		Y:     plot.Axis{Label: "ms", Unit: " ms"},
		Marks: []plot.Mark{
			plot.Box{Name: "Tukey", X: boxRegions, Samples: samples},
			plot.Box{Name: "min–max", X: boxRegions, Samples: samples, MinMax: true},
		},
	}
}

// boxFewSamples has a category with one sample, one with two, one whose
// samples are all equal, and one with none.
func boxFewSamples(Frame) *plot.Chart {
	runs := plot.Categories{"one run", "two runs", "all equal", "no runs"}
	samples := [][]float64{
		{42},
		{30, 50},
		{18, 18, 18, 18, 18},
		{}, // no samples: no box, no data
	}
	return &plot.Chart{
		ID:    "box-few-samples",
		Title: "Test duration by suite",
		Y:     plot.Axis{Label: "s", Unit: " s"},
		Marks: []plot.Mark{
			plot.Box{Name: "duration", X: runs, Samples: samples},
		},
	}
}

// boxTarget draws latency against a 250 ms objective.
func boxTarget(Frame) *plot.Chart {
	samples := make([][]float64, len(boxRegions))
	for i, region := range boxRegions {
		samples[i] = boxLatencies(region+"/slo", 0, 200, 80+30*float64(i))
	}
	return &plot.Chart{
		ID:    "box-target",
		Title: "Request latency by region against the objective",
		Y:     plot.Axis{Label: "ms", Unit: " ms"},
		Marks: []plot.Mark{
			plot.Box{Name: "latency", X: boxRegions, Samples: samples},
			plot.RuleY{Y: 250, Label: "objective 250 ms"},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// boxPoll summarizes the last 10-second bucket's requests per region. A
// poll within one bucket draws the same bytes, so it gets the same tag
// (hx.Tag) and hx.CheckPTag answers it with a bodiless 304. Each box
// keeps its id across buckets, so the morph moves it in place.
func boxPoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	at := f.Now.Truncate(step)
	bucket := at.Unix() / int64(step/time.Second)
	samples := make([][]float64, len(boxRegions))
	for i, region := range boxRegions {
		samples[i] = boxLatencies(region, bucket, 100, 40+10*float64(i))
	}
	return &plot.Chart{
		ID:      "box-poll",
		Title:   "Request latency at " + at.In(f.Loc).Format("3:04:05 PM"),
		Animate: true, // CSS transitions carry the moves
		Height:  280,
		Y:       plot.Axis{Unit: " ms", Domain: [2]float64{0, 400}}, // holds still
		Marks: []plot.Mark{
			plot.Box{Name: "latency", X: boxRegions, Samples: samples},
		},
	}
}

// ---- Interactive ------------------------------------------------------------

// boxSelectSamples returns a region's samples for boxSelect and its
// panel, which must agree.
func boxSelectSamples(region string) []float64 {
	i := slices.Index(boxRegions, region)
	return boxLatencies(region+"/select", 0, 200, 60+20*float64(i))
}

// boxSelect is the latency by region. A select sends the region as hp-x
// and, for a click on a box, the series as hp-series.
func boxSelect(Frame) *plot.Chart {
	samples := make([][]float64, len(boxRegions))
	for i, region := range boxRegions {
		samples[i] = boxSelectSamples(region)
	}
	return &plot.Chart{
		ID:    "box-select",
		Title: "Request latency by region",
		Y:     plot.Axis{Label: "ms", Unit: " ms"},
		Marks: []plot.Mark{
			plot.Box{Name: "latency", X: boxRegions, Samples: samples},
		},
	}
}

// boxSelectPanel draws a histogram of the selected region's samples, in
// 50 ms bins. hp-x comes from the browser, so it is matched against the
// chart's own regions; anything else is no selection (spec/spec.md
// §5.2).
func boxSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	if !slices.Contains(boxRegions, sel.X) {
		return nil
	}
	const width, bins = 50, 8 // the last bin takes everything slower
	var labels plot.Categories
	counts := make([]float64, bins)
	for i := range bins {
		labels = append(labels, strconv.Itoa(i*width))
	}
	labels[bins-1] += "+"
	for _, ms := range boxSelectSamples(sel.X) {
		counts[min(int(ms)/width, bins-1)]++
	}
	return &plot.Chart{
		ID:     "box-select-panel",
		Title:  sel.X + ": requests by latency, in 50 ms bins from 0 ms",
		Height: 240,
		Y:      plot.Axis{Unit: " requests"},
		Marks: []plot.Mark{
			plot.Bar{Name: sel.X, X: labels, Y: counts},
		},
	}
}

// ---- Sized ------------------------------------------------------------------

// boxMonths are the categories of the sized cards.
var boxMonths = plot.Categories{
	"January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December",
}

// boxDaily returns each month's 30 daily median latencies.
func boxDaily() [][]float64 {
	samples := make([][]float64, len(boxMonths))
	for i, month := range boxMonths {
		samples[i] = boxLatencies(month, 0, 30, 70+3*float64(i))
	}
	return samples
}

// boxAutosize is drawn at its box's width (hp-w), at a fixed height. The
// month names fit as they can: whole, shortened to their bands, or
// thinned to every k-th band.
func boxAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:        "box-autosize", // stable, so a resize morphs it in place
		Title:     "Daily latency by month, drawn " + px(w) + " px wide",
		ShowTitle: true,
		Width:     w,
		Height:    260,
		Y:         plot.Axis{Unit: " ms"},
		Marks: []plot.Mark{
			plot.Box{Name: "latency", X: boxMonths, Samples: boxDaily()},
		},
	}
}

// boxAutosizeBoth is drawn at its box's width and height (hp-w, hp-h).
// Only a box whose height CSS sets may report it (app.css .box-both).
func boxAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	return &plot.Chart{
		ID:        "box-autosize-both",
		Title:     "Daily latency by month, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Y:         plot.Axis{Unit: " ms"},
		Marks: []plot.Mark{
			plot.Box{Name: "latency", X: boxMonths, Samples: boxDaily()},
		},
	}
}

// ---- Themes -----------------------------------------------------------------

// boxThemes draws three series, slots 1 to 3. Nothing here picks a
// color: the page's stylesheet (plot.Stylesheet or plot.TraceTheme's
// CSS) maps the slots, and data-theme on <html> picks light or dark.
func boxThemes(Frame) *plot.Chart {
	sizes := plot.Categories{"small", "medium", "large"}
	var marks []plot.Mark
	for slot, service := range []string{"api", "web", "worker"} {
		samples := make([][]float64, len(sizes))
		for i, size := range sizes {
			median := 400 / float64(i+1) * (1 + 0.3*float64(slot))
			samples[i] = boxLatencies(service+"/"+size, 0, 80, median)
		}
		marks = append(marks, plot.Box{Name: service, X: sizes, Samples: samples})
	}
	return &plot.Chart{
		ID:    "box-themes",
		Title: "Build time by runner size",
		Y:     plot.Axis{Label: "s", Unit: " s"},
		Marks: marks,
	}
}

// ---- Data -------------------------------------------------------------------

// boxLatencies returns n request latencies in whole milliseconds around
// median, for a series and a seed (a live bucket, or 0): log-normally
// spread, so the slow side is longer, and every 25th request stalled for
// one and a half to two and a half times as long. The spread is bounded,
// so no latency passes 5.3 times the median.
func boxLatencies(series string, seed int64, n int, median float64) []float64 {
	ms := make([]float64, n)
	for i := range ms {
		k := seed*int64(n) + int64(i)
		u, v := 1-noise(series+"/u", k), noise(series+"/v", k) // u in (0, 1]
		z := math.Sqrt(-2*math.Log(u)) * math.Cos(2*math.Pi*v)
		ms[i] = median * math.Exp(0.3*max(-2.5, min(z, 2.5)))
		if i%25 == 24 {
			ms[i] *= 1.5 + noise(series+"/stall", k)
		}
		ms[i] = math.Round(ms[i])
	}
	return ms
}
