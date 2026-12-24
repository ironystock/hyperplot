// The gauge page: one value on a scale of its own, over half a circle. A
// Gauge has no axes: the pointer reads its arc (hover mode el,
// spec/spec.md §3.5.1), and it can be polled, selected, sized and themed,
// but not brushed or slid (the Gaps below). Each card names one func of
// this file, which the page shows beside the chart it returns.
package main

import (
	"cmp"
	"math"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// gaugePage registers the gauge cards.
var gaugePage = Page{
	Slug:  "gauge",
	Title: "Gauge",
	Lede: "One value on a scale with two ends, with the ranges it can fall in " +
		"and a target: polled, selected, sized to its box and themed. For " +
		"several values, or little room, use a bullet chart.",
	File: "gauge.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Ranges and a target", Modes: []Mode{Static}, Chart: gaugeRanges,
				Note: "The value and the name of its range stand in the arc, so neither has to be read from an angle or a shade. Hover the arc, or press an arrow key, for the target and the scale too.",
			},
			{
				Title: "A value on its scale", Modes: []Mode{Static}, Chart: gaugePlain,
				Note: "Without ranges and with Target set to NaN. Target is a number like Value: left out, it would be a target of 0.",
			},
			{
				Title: "Past the end", Modes: []Mode{Static}, Chart: gaugePast,
				Note: "118% on a scale that ends at 100%: the arc stops at the end, the number doesn't, and the range reads \"above the scale\".",
			},
			{
				Title: "No value yet", Modes: []Mode{Static}, Chart: gaugeNoData,
				Note: "The value is missing (NaN). The scale, its ranges and the target are still drawn, and the chart reads \"no data\".",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: gaugePoll,
				Note: "Polls every 2 s. The value moves every 10 s, so most polls are a bodiless 304. A gauge doesn't animate: its arc jumps to the new value, in place.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: gaugeSelect, Detail: gaugeSelectPanel,
				Note: "Click the arc, or focus the chart and press an arrow key and Enter, for the readings behind the number.",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: gaugeAutosize,
				Note: "Resize the window: the arc grows with its box until the height, set here, holds it back.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: gaugeAutosizeBoth,
				Note:  "The box's height comes from CSS, so the arc takes what its box gives it.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: gaugeThemes,
				Note: "Slot picks the color of the value's arc. The scale, the ranges and the target are in the text color, in every theme.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "No slide: a gauge has no x axis. The client slides a chart whose " +
			"x is time or linear (spec/spec.md §6.8.3, rule 1). A polled gauge " +
			"changes at once; the line page slides a chart over SSE."},
		{Brush, "No brush: a gauge has no x axis. The client brushes only a chart " +
			"whose x is time or linear (spec/spec.md §6.6). The line, histogram " +
			"and scatter pages brush to zoom."},
	},
}

// gaugeLoad are the ranges of a load in percent.
var gaugeLoad = []plot.Range{
	{To: 50, Label: "Low"},
	{To: 80, Label: "Normal"},
	{To: 100, Label: "High"},
}

// ---- Static -----------------------------------------------------------------

// gaugeRanges is a load with a level to stay under.
func gaugeRanges(Frame) *plot.Chart {
	return &plot.Chart{
		ID:     "gauge-ranges",
		Title:  "CPU load",
		Height: 240,
		Y:      plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Gauge{
				Name: "CPU", Value: 72, Min: 0, Max: 100,
				Target: 80, Ranges: gaugeLoad,
			},
		},
	}
}

// gaugePlain has neither ranges nor a target, on a scale that starts below
// zero.
func gaugePlain(Frame) *plot.Chart {
	return &plot.Chart{
		ID:     "gauge-plain",
		Title:  "Temperature in the cold store",
		Height: 240,
		Y:      plot.Axis{Unit: " °C"},
		Marks: []plot.Mark{
			plot.Gauge{
				Name: "Cold store", Value: -18.4, Min: -30, Max: 10,
				Target: math.NaN(), // none
			},
		},
	}
}

// gaugePast shows a value above the end of its scale.
func gaugePast(Frame) *plot.Chart {
	return &plot.Chart{
		ID:     "gauge-past",
		Title:  "Seats sold",
		Height: 240,
		Y:      plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Gauge{
				Name: "Seats", Value: 118, Min: 0, Max: 100, Target: 95,
				Ranges: []plot.Range{
					{To: 60, Label: "Empty rows"}, {To: 100, Label: "Full house"},
				},
			},
		},
	}
}

// gaugeNoData has no value yet.
func gaugeNoData(Frame) *plot.Chart {
	return &plot.Chart{
		ID:     "gauge-no-data",
		Title:  "Memory, before the first reading",
		Height: 240,
		Y:      plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Gauge{
				Name: "Memory", Value: math.NaN(), Min: 0, Max: 100,
				Target: 75, Ranges: gaugeLoad,
			},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// gaugePoll is a queue's fill level in 10-second buckets. A poll within one
// bucket draws the same bytes, so it gets the same tag (hx.Tag) and
// hx.CheckPTag answers it with a bodiless 304.
func gaugePoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	at := plot.Times{f.Now.Truncate(step)}
	fill := liveWave("queue", at, step, 60, 38)[0]
	return &plot.Chart{
		ID:     "gauge-poll",
		Title:  "Queue at " + at[0].In(f.Loc).Format("3:04:05 PM"),
		Height: 240,
		Y:      plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Gauge{
				Name: "Queue", Value: math.Round(fill), Min: 0, Max: 100,
				Target: 80, Ranges: gaugeLoad,
			},
		},
	}
}

// ---- Interactive ------------------------------------------------------------

// gaugeHours returns a disk's load in each hour of the shift. gaugeSelect
// shows the last one, and gaugeSelectPanel all of them.
func gaugeHours() []float64 {
	load := make([]float64, 8)
	for i := range load {
		load[i] = math.Round(35 + 55*noise("disk", int64(i)))
	}
	return load
}

// gaugeSelect is a disk's load now. A select sends the gauge's name as
// hp-x.
func gaugeSelect(Frame) *plot.Chart {
	load := gaugeHours()
	return &plot.Chart{
		ID:     "gauge-select",
		Title:  "Disk load now",
		Height: 240,
		Y:      plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Gauge{
				Name: "Disk", Value: load[len(load)-1], Min: 0, Max: 100,
				Target: math.NaN(), Ranges: gaugeLoad,
			},
		},
	}
}

// gaugeSelectPanel draws the hours behind the gauge. hp-x comes from the
// browser, so it is matched against the gauge's name; anything else is no
// selection (spec/spec.md §5.2).
func gaugeSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	if sel.X != "Disk" {
		return nil
	}
	return &plot.Chart{
		ID:     "gauge-select-panel",
		Title:  "Disk load by hour",
		Height: 240,
		Y:      plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Bar{
				Name: "Load",
				X: plot.Categories{
					"8 AM", "9 AM", "10 AM", "11 AM", "12 PM", "1 PM", "2 PM", "3 PM",
				},
				Y: gaugeHours(),
			},
		},
	}
}

// ---- Sized ------------------------------------------------------------------

// gaugeBattery is the mark of the sized cards.
var gaugeBattery = plot.Gauge{
	Name: "Battery", Value: 41, Min: 0, Max: 100, Target: 20,
	Ranges: []plot.Range{{To: 20, Label: "Critical"}, {To: 50, Label: "Low"}, {To: 100, Label: "Charged"}},
}

// gaugeAutosize is drawn at its box's width (hp-w), at a fixed height.
func gaugeAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:        "gauge-autosize", // stable, so a resize morphs it in place
		Title:     "Battery, drawn " + px(w) + " px wide",
		ShowTitle: true,
		Width:     w,
		Height:    240,
		Y:         plot.Axis{Unit: "%"},
		Marks:     []plot.Mark{gaugeBattery},
	}
}

// gaugeAutosizeBoth is drawn at its box's width and height (hp-w, hp-h).
func gaugeAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	return &plot.Chart{
		ID:        "gauge-autosize-both",
		Title:     "Battery, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Y:         plot.Axis{Unit: "%"},
		Marks:     []plot.Mark{gaugeBattery},
	}
}

// ---- Themes -----------------------------------------------------------------

// gaugeThemes is drawn in slot 3. Nothing here picks a color: the page's
// stylesheet (plot.Stylesheet or plot.TraceTheme's CSS) maps the slot, and
// data-theme on <html> picks light or dark.
func gaugeThemes(Frame) *plot.Chart {
	return &plot.Chart{
		ID:     "gauge-themes",
		Title:  "Budget spent",
		Height: 240,
		Y:      plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Gauge{
				Name: "Budget", Value: 64, Min: 0, Max: 120, Target: 100,
				Ranges: []plot.Range{
					{To: 80, Label: "Within"},
					{To: 100, Label: "Close"},
					{To: 120, Label: "Over"},
				},
				Slot: 3,
			},
		},
	}
}
