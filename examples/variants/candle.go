// The candlestick page: prices drawn as candles, in every mode the
// extension gives them. On a time axis a Candle hovers by x like a line,
// so it can slide, be brushed and be selected; on Categories (trading
// days) it sits on a band axis. Each card names one func of this file,
// which the page shows beside the chart it returns.
package main

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// candlePage registers the candlestick cards. Every mode has a card: a
// Candle over Times or Floats slides and brushes like a line.
var candlePage = Page{
	Slug:  "candle",
	Title: "Candlestick",
	Lede: "Prices as candles, hollow when they rose and filled when they fell: " +
		"over time or trading days, with a moving average; streamed, polled, " +
		"selected, brushed, sized to their box and themed.",
	File: "candle.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Daily candles with an average", Modes: []Mode{Static}, Chart: candleDaily,
				Note: "A wick from the low to the high, a body from the open to the close: hollow when the price closed up, filled when it closed down, so direction reads without color. The average is a plain Line, and one crosshair reads both.",
			},
			{
				Title: "Trading days", Modes: []Mode{Static}, Chart: candleTradingDays,
				Note: "On Categories the weekends leave no gaps: each trading day is a band, and the chart hovers by band. A RuleY marks a stop price.",
			},
			{
				Title: "Too narrow: OHLC bars", Modes: []Mode{Static}, Chart: candleNarrow,
				Note: "Half a year of days leaves each body under 5 px, too narrow to tell hollow from filled, so every candle is drawn as an OHLC bar: the wick, the open as a tick to the left and the close as a tick to the right.",
			},
			{
				Title: "Missing and impossible prices", Modes: []Mode{Static}, Chart: candleMissing,
				Note: "A day with no open draws no candle, and neither does one whose high is below its close, which the description counts as out of order. The average has a value on both days, so their rows stay and read the candle as no data. Data never makes a chart fail.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Sliding window over SSE", Modes: []Mode{Slide}, Chart: candleStream,
				Note: "One candle a second; the stream sends a frame a second, and the candles slide left instead of being redrawn. Each candle is a function of its second alone, so it never changes once drawn.",
			},
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: candlePoll,
				Note: "Polls every 2 s. A candle closes every 10 s, so most polls are a bodiless 304; a new candle slides the window on by one.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: candleSelect, Detail: candleSelectPanel,
				Note: "Click a candle for the day's hourly prices, which it summarizes, or focus the chart, move with the arrow keys and press Enter.",
			},
			{
				Title: "Brush to zoom", Modes: []Mode{Static, Brush}, Chart: candleBrush,
				Note: "Half a year draws as OHLC bars. Drag across the chart, or mark a range with Shift and the arrow keys and press Enter: zoomed to a few weeks, the bodies are wide enough to be candles again.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: candleAutosize,
				Note: "Resize the window: the candles are drawn again at the box's width. Narrower than about 550 px their bodies would be under 5 px, and every candle becomes an OHLC bar.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: candleAutosizeBoth,
				Note:  "The box's height comes from CSS, so the chart takes both its width and height.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: candleThemes,
				Note: "Direction reads without hue: hollow against filled, never red against green. The stylesheet and data-theme pick the series colors and the surface inside each hollow body.",
			},
		}},
	},
}

// ---- Static -----------------------------------------------------------------

// candleDaily is six weeks of daily candles with a five-day average.
// The automatic x domain reaches half a day (half the smallest gap
// between candles) past the first and last candles, so both show whole.
func candleDaily(Frame) *plot.Chart {
	xs := candleDays(42)
	open, high, low, closing := candleWalk("daily", len(xs), 120, 3)
	return &plot.Chart{
		ID:    "candle-daily",
		Title: "ACME share price, daily",
		Y:     plot.Axis{Label: "USD"},
		Marks: []plot.Mark{
			plot.Candle{
				Name: "ACME", X: xs,
				Open: open, High: high, Low: low, Close: closing,
			},
			plot.Line{Name: "5-day average", X: xs, Y: candleAverage(closing, 5)},
		},
	}
}

// candleTradingDays draws four weeks of trading days as Categories, so
// weekends take no room, with a stop price as a RuleY.
func candleTradingDays(Frame) *plot.Chart {
	var days plot.Categories
	for d := start; len(days) < 20; d = d.AddDate(0, 0, 1) {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			days = append(days, d.Format("Jan 2"))
		}
	}
	open, high, low, closing := candleWalk("trading", len(days), 80, 2)
	return &plot.Chart{
		ID:    "candle-trading-days",
		Title: "ACME share price, trading days",
		Y:     plot.Axis{Label: "USD"},
		Marks: []plot.Mark{
			plot.Candle{
				Name: "ACME", X: days,
				Open: open, High: high, Low: low, Close: closing,
			},
			plot.RuleY{Y: 76, Label: "stop 76"},
		},
	}
}

// candleNarrow is half a year of days at the default width: each body
// would be under 5 px, so every candle is drawn as an OHLC bar.
func candleNarrow(Frame) *plot.Chart {
	xs := candleDays(182)
	open, high, low, closing := candleWalk("half-year", len(xs), 100, 3)
	return &plot.Chart{
		ID:    "candle-narrow",
		Title: "ACME share price, half a year",
		Y:     plot.Axis{Label: "USD"},
		Marks: []plot.Mark{
			plot.Candle{
				Name: "ACME", X: xs,
				Open: open, High: high, Low: low, Close: closing,
			},
		},
	}
}

// candleMissing has a day with no open (NaN) and a day whose high was
// keyed in below its close. Neither is drawn; both read as no data. A
// day on which no series has a value would have no row at all, as on a
// line chart; the average keeps both days' rows.
func candleMissing(Frame) *plot.Chart {
	xs := candleDays(14)
	open, high, low, closing := candleWalk("missing", len(xs), 50, 2)
	open[5] = math.NaN()       // no open: no candle
	high[9] = closing[9] - 0.5 // a high below the close: out of order
	return &plot.Chart{
		ID:    "candle-missing",
		Title: "ACME share price, two days with bad prices",
		Y:     plot.Axis{Label: "USD"},
		Marks: []plot.Mark{
			plot.Candle{
				Name: "ACME", X: xs,
				Open: open, High: high, Low: low, Close: closing,
			},
			plot.Line{Name: "3-day average", X: xs, Y: candleAverage(closing, 3)},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// candleStream is the last 30 seconds, one candle a second. The stream
// sends a frame a second, each 30 seconds ending at that second, so
// hx-plot.js slides the candles (spec/spec.md §6.8.3). The window has two
// candles before it, drawn clipped, so one slides out as one slides in.
func candleStream(f Frame) *plot.Chart {
	const step = time.Second
	end := f.Now.Truncate(step)
	xs := window(end, 30*step, step) // and two seconds before, clipped
	open, high, low, closing := candleBuckets("stream", xs, step)
	return &plot.Chart{
		ID:       "candle-stream", // stable, so each frame morphs the chart in place
		Title:    "Price, one candle a second, last 30 seconds",
		Animate:  true,    // slide when the window moves
		Width:    f.Width, // the stream box's width (hp-w); 0 is the default
		Height:   300,
		Location: f.Loc,
		X:        plot.Axis{TimeDomain: candlePadded(xs[2:], step)},
		Y:        plot.Axis{Domain: [2]float64{92, 108}}, // holds still
		Marks: []plot.Mark{
			plot.Candle{
				Name: "price", X: xs,
				Open: open, High: high, Low: low, Close: closing,
			},
		},
	}
}

// candlePoll is the last five minutes in 10-second candles. A poll within
// one candle draws the same bytes, so it gets the same tag (hx.Tag) and
// hx.CheckPTag answers it with a bodiless 304.
func candlePoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	end := f.Now.Truncate(step)
	xs := window(end, 30*step, step)
	open, high, low, closing := candleBuckets("poll", xs, step)
	return &plot.Chart{
		ID:       "candle-poll",
		Title:    "Price, 10-second candles, last 5 minutes",
		Animate:  true, // a new candle slides the window
		Height:   280,
		Location: f.Loc,
		X:        plot.Axis{TimeDomain: candlePadded(xs[2:], step)},
		Y:        plot.Axis{Domain: [2]float64{92, 108}},
		Marks: []plot.Mark{
			plot.Candle{
				Name: "price", X: xs,
				Open: open, High: high, Low: low, Close: closing,
			},
		},
	}
}

// ---- Interactive ------------------------------------------------------------

// candleSessions are the days of candleSelect.
var candleSessions = candleDays(20)

// candleSession returns a day's hourly prices, 9 AM to 4 PM: a walk that
// starts where the day before ended. candleSelect draws each day's candle
// from them, and candleSelectPanel the hours.
func candleSession(day int) []float64 {
	price := 100.0
	hours := make([]float64, 8)
	for d := 0; d <= day; d++ {
		for h := range hours {
			price = round2(price + 1.6*(noise("session", int64(d*8+h))-0.5))
			hours[h] = price
		}
	}
	return hours
}

// candleSelect draws each day's candle from its hours: the first is the
// open, the last the close, and the extremes the wicks. A select sends
// the day's row key as hp-x and, for a click on a candle, hp-series.
func candleSelect(Frame) *plot.Chart {
	n := len(candleSessions)
	open, high, low := make([]float64, n), make([]float64, n), make([]float64, n)
	closing := make([]float64, n)
	for d := range n {
		hours := candleSession(d)
		open[d], closing[d] = hours[0], hours[len(hours)-1]
		high[d], low[d] = slices.Max(hours), slices.Min(hours)
	}
	return &plot.Chart{
		ID:    "candle-select",
		Title: "ACME share price, daily",
		Y:     plot.Axis{Label: "USD"},
		Marks: []plot.Mark{
			plot.Candle{
				Name: "ACME", X: candleSessions,
				Open: open, High: high, Low: low, Close: closing,
			},
		},
	}
}

// candleSelectPanel draws the selected day's hours. hp-x comes from the
// browser, so it is matched against the chart's own days; anything else
// is no selection (spec/spec.md §5.2).
func candleSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	t, err := sel.Time()
	day := slices.IndexFunc(candleSessions, t.Equal)
	if err != nil || day < 0 {
		return nil
	}
	hours := candleSession(day)
	xs := make(plot.Times, len(hours))
	for h := range xs {
		xs[h] = candleSessions[day].Add(time.Duration(9+h) * time.Hour)
	}
	return &plot.Chart{
		ID:     "candle-select-panel",
		Title:  "ACME by the hour, " + t.UTC().Format("Jan 2"),
		Height: 240,
		Y:      plot.Axis{Label: "USD"},
		Marks: []plot.Mark{
			plot.Line{Name: "ACME", X: xs, Y: hours, Points: true},
		},
	}
}

// candleBrush is half a year of days. A brush fixes the x domain to the
// brushed range (zoomTimes clips it to the data and keeps at least a
// week); the candles drawn are the range and one more on each side.
func candleBrush(f Frame) *plot.Chart {
	xs := candleDays(182)
	open, high, low, closing := candleWalk("brush", len(xs), 100, 3)
	whole := candlePadded(xs, 24*time.Hour)
	t0, t1 := zoomTimes(f.Zoom, whole[0], whole[1], 7*24*time.Hour)
	i, j := between(xs, t0, t1)
	return &plot.Chart{
		ID:     "candle-brush",
		Title:  "ACME share price, half a year",
		Height: 300,
		X:      plot.Axis{TimeDomain: [2]time.Time{t0, t1}},
		Y:      plot.Axis{Label: "USD"},
		Marks: []plot.Mark{
			plot.Candle{
				Name: "ACME", X: xs[i:j],
				Open: open[i:j], High: high[i:j], Low: low[i:j], Close: closing[i:j],
			},
		},
	}
}

// ---- Sized ------------------------------------------------------------------

// candleAutosize is drawn at its box's width (hp-w), at a fixed height.
// Below about 550 px the bodies would be under 5 px, and every candle
// is drawn as an OHLC bar.
func candleAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	xs := candleDays(60)
	open, high, low, closing := candleWalk("sized", len(xs), 100, 3)
	return &plot.Chart{
		ID:        "candle-autosize", // stable, so a resize morphs it in place
		Title:     "ACME share price, drawn " + px(w) + " px wide",
		ShowTitle: true,
		Width:     w,
		Height:    260,
		Marks: []plot.Mark{
			plot.Candle{
				Name: "ACME", X: xs,
				Open: open, High: high, Low: low, Close: closing,
			},
		},
	}
}

// candleAutosizeBoth is drawn at its box's width and height (hp-w,
// hp-h). Only a box whose height CSS sets may report it (app.css
// .box-both).
func candleAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	xs := candleDays(60)
	open, high, low, closing := candleWalk("sized", len(xs), 100, 3)
	return &plot.Chart{
		ID:        "candle-autosize-both",
		Title:     "ACME share price, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Marks: []plot.Mark{
			plot.Candle{
				Name: "ACME", X: xs,
				Open: open, High: high, Low: low, Close: closing,
			},
		},
	}
}

// ---- Themes -----------------------------------------------------------------

// candleThemes draws candles in slot 1 and two averages in slots 2 and
// 3. Nothing here picks a color: the page's stylesheet (plot.Stylesheet
// or plot.TraceTheme's CSS) maps the slots and fills the hollow bodies
// with the surface, and data-theme on <html> picks light or dark.
func candleThemes(Frame) *plot.Chart {
	xs := candleDays(30)
	open, high, low, closing := candleWalk("themes", len(xs), 60, 2)
	return &plot.Chart{
		ID:     "candle-themes",
		Title:  "ACME share price with two averages",
		Legend: plot.LegendShow,
		Y:      plot.Axis{Label: "USD"},
		Marks: []plot.Mark{
			plot.Candle{
				Name: "ACME", X: xs,
				Open: open, High: high, Low: low, Close: closing,
			},
			plot.Line{Name: "5-day", X: xs, Y: candleAverage(closing, 5)},
			plot.Line{Name: "10-day", X: xs, Y: candleAverage(closing, 10)},
		},
	}
}

// ---- Data -------------------------------------------------------------------

// candleDays returns n daily instants from start.
func candleDays(n int) plot.Times {
	ts := make(plot.Times, n)
	for i := range ts {
		ts[i] = start.AddDate(0, 0, i)
	}
	return ts
}

// candlePadded returns a time domain from half a step before the first
// instant to half a step after the last, so the candles at both ends
// show whole. An automatic domain is padded so already; a fixed one (a
// sliding window, the whole range a brush zooms within) is used exactly
// as given, so the live and brushed cards pad it themselves.
func candlePadded(xs plot.Times, step time.Duration) [2]time.Time {
	return [2]time.Time{xs[0].Add(-step / 2), xs[len(xs)-1].Add(step / 2)}
}

// candleWalk returns n periods of open, high, low and close prices, to
// the cent, from first: each opens where the last one closed and moves up
// to swing either way, and its wicks reach up to half of swing past both.
func candleWalk(series string, n int, first, swing float64,
) (open, high, low, closing []float64) {
	open, high = make([]float64, n), make([]float64, n)
	low, closing = make([]float64, n), make([]float64, n)
	last := first
	for i := range n {
		k := int64(i)
		open[i] = last
		closing[i] = round2(last + 2*swing*(noise(series, k)-0.5))
		top, bottom := max(open[i], closing[i]), min(open[i], closing[i])
		high[i] = round2(top + swing/2*noise(series+"/high", k))
		low[i] = round2(bottom - swing/2*noise(series+"/low", k))
		last = closing[i]
	}
	return open, high, low, closing
}

// candleBuckets returns a candle for each instant of ts, one per bucket
// of step: it opens at the level of the bucket before and closes at its
// own, so a candle is a function of its bucket alone and never changes
// once drawn. Prices stay within 7 of 100 (0.875 of the swing, 8).
func candleBuckets(series string, ts plot.Times, step time.Duration) (open, high, low, closing []float64) {
	const base, amp = 100.0, 8.0
	phase := 6 * noise(series, -1) // each series swings on its own phase
	level := func(b int64) float64 {
		swing := math.Sin(float64(b)/9 + phase)
		return round2(base + amp/2*swing + amp/2*(noise(series, b)-0.5))
	}
	n := len(ts)
	open, high = make([]float64, n), make([]float64, n)
	low, closing = make([]float64, n), make([]float64, n)
	for i, t := range ts {
		b := t.Unix() / int64(step/time.Second)
		open[i], closing[i] = level(b-1), level(b)
		top, bottom := max(open[i], closing[i]), min(open[i], closing[i])
		high[i] = round2(top + amp/8*noise(series+"/high", b))
		low[i] = round2(bottom - amp/8*noise(series+"/low", b))
	}
	return open, high, low, closing
}

// candleAverage returns the mean of each close and the k-1 before it:
// NaN until there are k, which leaves the line's start empty.
func candleAverage(closing []float64, k int) []float64 {
	out := make([]float64, len(closing))
	sum := 0.0
	for i, c := range closing {
		sum += c
		if i >= k {
			sum -= closing[i-k]
		}
		out[i] = math.NaN()
		if i >= k-1 {
			out[i] = round2(sum / float64(k))
		}
	}
	return out
}

// round2 rounds to the cent.
func round2(v float64) float64 { return math.Round(v*100) / 100 }
