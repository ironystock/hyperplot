package plot

import (
	"bytes"
	"flag"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

var t0 = time.Date(2026, time.March, 3, 14, 0, 0, 0, time.UTC)

// minutes returns n times, step minutes apart, starting at t0.
func minutes(n, step int) Times {
	out := make(Times, n)
	for i := range out {
		out[i] = t0.Add(time.Duration(i*step) * time.Minute)
	}
	return out
}

// days returns n daily times starting at t0's date.
func days(n int) Times {
	out := make(Times, n)
	for i := range out {
		out[i] = time.Date(2026, time.March, 1+i, 0, 0, 0, 0, time.UTC)
	}
	return out
}

var nan = math.NaN()

type goldenCase struct {
	name    string
	preview bool // also write a standalone copy to testdata/preview
	chart   func() *Chart
}

var goldenCases = []goldenCase{
	{"line_time", false, func() *Chart {
		return &Chart{
			ID: "latency", Title: "Latency",
			Y:     Axis{Label: "Latency (ms)", Unit: " ms"},
			Marks: []Mark{Line{Name: "p50", X: minutes(13, 5), Y: []float64{42, 45, 41, 48, 52, 61, 58, 55, 50, 47, 49, 46, 44}}},
		}
	}},
	{"lines_direct_labels", true, func() *Chart {
		x := minutes(13, 5)
		return &Chart{
			ID: "percentiles", Title: "Request latency",
			Y: Axis{Label: "ms", Unit: " ms"},
			Marks: []Mark{
				Line{Name: "p50", X: x, Y: []float64{42, 45, 41, 48, 52, 61, 58, 55, 50, 47, 49, 46, 44}},
				Line{Name: "p90", X: x, Y: []float64{71, 76, 70, 82, 88, 97, 93, 90, 84, 80, 83, 79, 77}},
				Line{Name: "p99", X: x, Y: []float64{98, 110, 104, 121, 133, 152, 140, 131, 122, 117, 119, 115, 112}},
			},
		}
	}},
	{"lines_overlap_no_labels", false, func() *Chart {
		x := minutes(13, 5)
		return &Chart{
			ID: "overlap", Title: "Overlapping ends",
			Marks: []Mark{
				Line{Name: "eu-west", X: x, Y: []float64{20, 25, 30, 35, 40, 45, 50, 55, 60, 62, 61, 60, 60}},
				Line{Name: "us-east", X: x, Y: []float64{60, 58, 55, 52, 50, 49, 50, 52, 55, 57, 59, 60, 61}},
				Line{Name: "ap-south", X: x, Y: []float64{40, 41, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51, 70}},
			},
		}
	}},
	{"area_stacked", true, func() *Chart {
		x := days(14)
		return &Chart{
			ID: "traffic", Title: "Traffic by source", Stack: true,
			Y: Axis{Label: "Visits"},
			Marks: []Mark{
				Area{Name: "Search", X: x, Y: []float64{1200, 1350, 1280, 1400, 1520, 900, 850, 1300, 1420, 1380, 1500, 1610, 950, 870}},
				Area{Name: "Direct", X: x, Y: []float64{600, 640, 620, 700, 720, 400, 380, 650, 690, 700, 710, 760, 420, 390}},
				Area{Name: "Social", X: x, Y: []float64{300, 280, 350, 420, 380, 500, 520, 330, 310, 360, 400, 390, 560, 540}},
			},
		}
	}},
	{"bars_grouped", true, func() *Chart {
		q := Categories{"Q1", "Q2", "Q3", "Q4"}
		return &Chart{
			ID: "revenue", Title: "Revenue by quarter",
			Y: Axis{Label: "Revenue ($K)", Unit: "K"},
			Marks: []Mark{
				Bar{Name: "2024", X: q, Y: []float64{120, 135, 150, 170}},
				Bar{Name: "2025", X: q, Y: []float64{140, 150, 165, 190}},
				Bar{Name: "2026", X: q, Y: []float64{160, 172, nan, 210}},
			},
		}
	}},
	{"bars_stacked_negative", true, func() *Chart {
		m := Categories{"Jan", "Feb", "Mar", "Apr", "May", "Jun"}
		return &Chart{
			ID: "cashflow", Title: "Cash flow", Stack: true,
			Marks: []Mark{
				Bar{Name: "Sales", X: m, Y: []float64{50, 62, 48, 70, 75, 80}},
				Bar{Name: "Services", X: m, Y: []float64{20, 18, 25, 22, 0, 30}},
				Bar{Name: "Costs", X: m, Y: []float64{-40, -45, -60, -38, -50, -42}},
				Bar{Name: "Refunds", X: m, Y: []float64{-5, -8, -3, -12, -6, -4}},
			},
		}
	}},
	{"scatter_labels", true, func() *Chart {
		return &Chart{
			ID: "scatter", Title: "Size vs. speed",
			X: Axis{Label: "Bundle size (KB)", Unit: " KB"},
			Y: Axis{Label: "Load time (s)", Unit: " s"},
			Marks: []Mark{
				Dot{
					Name: "Frameworks", X: Floats{42, 130, 88, 310, 65, 210}, Y: []float64{1.2, 2.1, 1.6, 3.4, 1.3, 2.6},
					Labels: []string{"htmx", "React", "Vue", "Angular", "Preact", "Ember"},
				},
				Dot{Name: "No build", X: Floats{14, 20, 31}, Y: []float64{0.8, 0.9, 1.05}, Labels: []string{"hyperplot", "alpine", "petite"}},
			},
		}
	}},
	{"line_categorical", true, func() *Chart {
		return &Chart{
			ID: "weekly", Title: "Signups this week",
			Marks: []Mark{Line{
				Name: "Signups", Curve: CurveMonotone, Points: true,
				X: Categories{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"},
				Y: []float64{120, 132, 101, 134, 190, 230, 210},
			}},
		}
	}},
	{"line_gaps", false, func() *Chart {
		return &Chart{
			ID: "gaps", Title: "Sensor with dropouts",
			Marks: []Mark{
				Line{
					Name: "temp", Curve: CurveMonotone, X: minutes(16, 1),
					Y: []float64{21, 21.4, 21.9, nan, nan, 22.8, 23.1, 22.6, nan, 21.8, nan, 21.2, 21.5, 21.1, math.Inf(1), 20.6},
				},
			},
		}
	}},
	{"rule_y", false, func() *Chart {
		return &Chart{
			ID: "slo", Title: "Error rate",
			Y: Axis{Unit: "%"},
			Marks: []Mark{
				Area{Name: "errors", X: minutes(13, 5), Y: []float64{0.4, 0.5, 0.45, 0.6, 0.9, 1.4, 1.1, 0.8, 0.7, 0.65, 0.6, 0.5, 0.48}},
				RuleY{Y: 1, Label: "SLO 1%"},
			},
		}
	}},
	{"fixed_domain", false, func() *Chart {
		return &Chart{
			ID: "cpu", Title: "CPU",
			X: Axis{Domain: [2]float64{0, 60}, Label: "seconds"},
			Y: Axis{Domain: [2]float64{0, 100}, Unit: "%", Ticks: 5},
			Marks: []Mark{
				Line{Name: "cpu0", Curve: CurveStep, X: Floats{0, 10, 20, 30, 40, 50, 60, 70}, Y: []float64{20, 35, 90, 120, 60, 40, 30, 25}},
				RuleY{Y: 150, Label: "off-scale rule is not drawn"},
			},
		}
	}},
	{"standalone_dark", false, func() *Chart {
		x := days(10)
		return &Chart{
			ID: "standalone", Title: "Deploys and incidents", Standalone: true, Animate: true,
			Y: Axis{Label: "Count"},
			Marks: []Mark{
				Line{Name: "Deploys", X: x, Y: []float64{4, 6, 5, 8, 7, 3, 2, 9, 10, 8}},
				Line{Name: "Incidents", X: x, Y: []float64{1, 0, 2, 1, 0, 0, 1, 3, 1, 0}, Slot: 8},
			},
		}
	}},
	{"empty", false, func() *Chart { return &Chart{ID: "empty", Title: "Nothing yet"} }},
	{"waterfall", true, func() *Chart {
		return &Chart{
			ID: "cash", Title: "Cash flow",
			Y: Axis{Label: "$K", Unit: "K"},
			Marks: []Mark{Waterfall{
				Name:   "Cash",
				X:      Categories{"Opening", "Q1", "Q2", "Q3", "Q4", "Closing"},
				Y:      []float64{120, 45, -30, 20, -15, nan},
				Totals: []bool{true, false, false, false, false, true},
			}},
		}
	}},
	{"waterfall_negative", false, func() *Chart {
		// Totals and a change that cross zero, a skipped step whose total
		// carries over, a subtotal, a reference line and the legend.
		return &Chart{
			ID: "variance", Title: "Budget variance", Legend: LegendShow, Width: 480, Height: 260,
			Y: Axis{Unit: " h"},
			Marks: []Mark{
				RuleY{Y: 0, Label: "Plan"},
				Waterfall{
					Name:   "Hours",
					X:      Categories{"Start", "Design", "Review", "Build", "Subtotal", "Rework", "End"},
					Y:      []float64{20, -35, nan, -10, nan, 50, nan},
					Totals: []bool{true, false, false, false, true, false, true},
					Slot:   3,
				},
			},
		}
	}},
	{"box", true, func() *Chart {
		// Two Tukey box series side by side, with outliers on both sides.
		x := Categories{"eu", "us", "ap", "sa"}
		return &Chart{
			ID: "regions", Title: "Request latency by region",
			Y: Axis{Label: "Latency (ms)", Unit: " ms"},
			Marks: []Mark{
				Box{Name: "API", X: x, Samples: [][]float64{
					{42, 45, 41, 48, 52, 61, 58, 55, 50, 47, 49, 46, 44, 112},
					{61, 66, 58, 70, 73, 69, 64, 75, 68, 62, 71, 67},
					{88, 95, 91, 102, 99, 97, 93, 105, 90, 96, 140, 151, 31},
					{55, 59, 57, 60, 62, 58, 56, 61, 63, 54},
				}},
				Box{Name: "Web", X: x, Samples: [][]float64{
					{71, 76, 70, 82, 88, 97, 93, 90, 84, 80, 83, 79, 77},
					{92, 98, 95, 101, 107, 104, 99, 96, 103, 100, 160},
					{110, 121, 118, 125, 130, 127, 115, 119, 124, 122},
					{80, 84, 79, 86, 90, 83, 81, 88, 85, 87, 82},
				}},
			},
		}
	}},
	{"box_stats", false, func() *Chart {
		// Precomputed summaries beside min-max whiskers: a summary out of
		// order and one missing, a one-sample (flat) box, an all-equal
		// box, an empty sample, a reference line and the legend.
		x := Categories{"Mon", "Tue", "Wed", "Thu", "Fri"}
		return &Chart{
			ID: "builds", Title: "Build time", Legend: LegendShow, Width: 480, Height: 260,
			Y: Axis{Unit: " s"},
			Marks: []Mark{
				RuleY{Y: 300, Label: "Budget"},
				Box{Name: "Summary", X: x, Stats: []BoxStats{
					{120, 180, 210, 250, 330},
					{140, 170, 190, 230, 280},
					{300, 250, 200, 150, 100},
					{nan, 160, 200, 240, 290},
					{110, 150, 175, 205, 260},
				}, Slot: 4},
				Box{Name: "Range", X: x, Samples: [][]float64{
					{130, 190, 220, 260, 340, 205}, {210}, {}, {180, 180, 180}, {100, 120, 200, 240, 310},
				}, MinMax: true},
			},
		}
	}},
	{"candle", true, func() *Chart {
		// Twenty daily candles with a moving average: rising candles
		// hollow, falling ones filled, a doji, one with a missing open
		// and one whose high is below its close (both not drawn). The
		// automatic time domain reaches half a day (half the smallest
		// gap) past the first and last candles, so both bodies are whole,
		// and the legend keys the candles' encoding beside the average.
		x := days(20)
		o, h, l, c := ohlcWalk(20, 4, 180)
		o[6] = nan
		h[13] = c[13] - 1
		c[9] = o[9]
		ma := movingAverage(c, 5)
		return &Chart{
			ID: "acme", Title: "ACME daily",
			Y: Axis{Label: "Price (USD)", Unit: " USD"},
			Marks: []Mark{
				Candle{Name: "ACME", X: x, Open: o, High: h, Low: l, Close: c},
				Line{Name: "5-day average", X: x, Y: ma},
			},
		}
	}},
	{"candle_ohlc", false, func() *Chart {
		// Ninety candles on a narrow chart: bodies under 5 px, so every
		// candle is an OHLC bar (open tick left, close tick right).
		o, h, l, c := ohlcWalk(90, 7, 50)
		return &Chart{
			ID: "ohlc", Title: "Ninety days", Width: 320, Height: 180,
			Marks: []Mark{Candle{Name: "XYZ", X: days(90), Open: o, High: h, Low: l, Close: c}},
		}
	}},
	{"candle_band", false, func() *Chart {
		// Trading days as categories (no weekend gaps): band thickness,
		// mode band, and a line beside the candles.
		x := Categories{"Mon 2", "Tue 3", "Wed 4", "Thu 5", "Fri 6", "Mon 9", "Tue 10", "Wed 11", "Thu 12", "Fri 13"}
		o, h, l, c := ohlcWalk(10, 11, 92)
		return &Chart{
			ID: "week", Title: "Two weeks", Width: 480, Height: 240, Legend: LegendShow,
			Marks: []Mark{
				RuleY{Y: 92, Label: "Open"},
				Candle{Name: "Fund", X: x, Open: o, High: h, Low: l, Close: c, Slot: 3},
				Line{Name: "3-day average", X: x, Y: movingAverage(c, 3)},
			},
		}
	}},
	{"bubble", true, func() *Chart {
		// A bubble chart (W4): two sized series on automatic linear
		// domains (y keeps its round ends, which hold every bubble; x
		// widens past 90 for the bubble on that end), the big bubbles
		// first so small ones sit over them, a missing size (not drawn),
		// a size of 0 (r 0) and labeled points that clear their bubbles.
		return &Chart{
			ID: "load", Title: "Latency and load by service",
			X:      Axis{Label: "CPU", Unit: "%"},
			Y:      Axis{Label: "p95 latency (ms)", Unit: " ms"},
			Bubble: BubbleScale{Label: "Requests", Unit: "/s"},
			Marks: []Mark{
				Dot{
					Name: "eu-west", X: Floats{62, 35, 48, 80, 22, 55}, Y: []float64{140, 85, 110, 210, 60, nan},
					Size:   []float64{4800, 2100, 1300, 900, 0, 700},
					Labels: []string{"api", "auth", "", "search", "", ""},
				},
				Dot{
					Name: "us-east", X: Floats{70, 41, 28, 90}, Y: []float64{160, 95, 70, 240},
					Size: []float64{3900, 1700, nan, 12},
				},
			},
		}
	}},
	{"bubble_mixed", false, func() *Chart {
		// Bubbles beside a line and plain dots on time x (mode x): a fixed
		// Max, so one size above it is held to a quarter of the plot; the
		// automatic time domain is padded, the fixed y domain is not (the
		// clip cuts the big bubble); the series table gives the sized
		// series two part columns.
		x := minutes(8, 15)
		return &Chart{
			ID: "queue", Title: "Queue depth", Width: 480, Height: 240,
			Y:      Axis{Label: "Jobs", Domain: [2]float64{0, 40}},
			Bubble: BubbleScale{Max: 400, Radius: 18, Label: "Workers"},
			Marks: []Mark{
				Line{Name: "Depth", X: x, Y: []float64{12, 18, 25, 31, 28, 22, 15, 10}},
				Dot{Name: "Scale-ups", X: Times{x[2], x[3], x[5]}, Y: []float64{25, 31, 22}, Size: []float64{100, 400, 4000}},
				Dot{Name: "Alerts", X: Times{x[3], x[4]}, Y: []float64{31, 28}},
			},
		}
	}},
	{"dot_radius", false, func() *Chart {
		// Dot.Radius and Line.EndRadius: labeled dots at r 3 and 6.5 in two
		// marks (each label r + 3 from its dot), a line whose end dot is r
		// 4.5, and an r 9 dot on the fixed x domain's right edge, which the
		// clip rect's overhang (max(6, min(9 + 2, 12)) = 11) keeps whole.
		// The end dot is an obstacle (since labels PR 3), so "OT" goes
		// below-left of its dot rather than left, onto the end dot.
		return &Chart{
			ID: "game", Title: "Shots on goal", Width: 480, Height: 240,
			X: Axis{Label: "Minute", Domain: [2]float64{0, 60}},
			Y: Axis{Label: "Shots", Domain: [2]float64{0, 30}},
			Marks: []Mark{
				Line{Name: "Shots", X: Floats{0, 10, 20, 30, 40, 50, 57}, Y: []float64{0, 4, 9, 13, 17, 22, 25}, EndRadius: 4.5},
				Dot{Name: "Saves", X: Floats{8, 18, 33, 44}, Y: []float64{3, 8, 14, 19}, Radius: 3, Labels: []string{"Lind", "Lind", "Roy", ""}},
				Dot{Name: "Goals", X: Floats{12, 47}, Y: []float64{5, 20}, Radius: 6.5, Class: "goal", Labels: []string{"Nyman 1–0", "Okafor 2–1"}},
				Dot{Name: "Winner", X: Floats{60}, Y: []float64{26}, Radius: 9, Labels: []string{"OT"}},
			},
		}
	}},
	{"dot_labels_avoid_lines", true, func() *Chart {
		// Dot.LabelsAvoidLines on a game's flow: goals as labeled dots on
		// two step lines, with period rules. The option moves labels off
		// the lines and rules they would cross where an allowed spot is
		// clear ("Ehlers 3–3" to a far one); "Guenther 2–1" and "Connor
		// 2–2" have none, so they stay across a line, and in the preview
		// (a shorter plot) it moves no label (see TestDotLabelsAvoidLines).
		return avoidLinesGolden(true)
	}},
	{"band_area_negative", false, func() *Chart {
		return &Chart{
			ID: "band", Title: "Temperature range",
			Y: Axis{Unit: "°C", Label: "°C"},
			Marks: []Mark{
				Area{Name: "min–max", X: days(7), Y: []float64{-2, 1, 3, -1, -4, 0, 2}, Base: []float64{-9, -7, -5, -8, -12, -9, -6}},
				Line{Name: "mean", X: days(7), Y: []float64{-5.5, -3, -1, -4.5, -8, -4.5, -2}},
			},
		}
	}},
	{"long_names", false, func() *Chart {
		x := Categories{"A very long category name that goes on", "B", "C"}
		return &Chart{
			ID: "long", Title: "A title that is far too long to fit on a single line of a small chart, so it is truncated",
			Width: 320, Height: 200, ShowTitle: true,
			Marks: []Mark{
				Bar{Name: "A series name so long that the legend has to truncate it with an ellipsis", X: x, Y: []float64{1, 2, 3}},
				Bar{Name: "<b>markup & \"quotes\"</b>", X: x, Y: []float64{3, 2, 1}},
			},
		}
	}},
	{"band_stagger", false, func() *Chart {
		// X.WrapLabels on Puckdelta's narrow twin: the shot types have no
		// break, so every second band's label moves to the second row.
		return &Chart{
			ID: "shots", Width: 366, Height: 220, TypeSizes: TypeSizes{Tick: 12, AxisLabel: 11},
			X:     Axis{Label: "Shot type", WrapLabels: true},
			Marks: []Mark{Bar{Name: "Goals", X: shotTypes, Y: []float64{9, 4, 3, 2, 5, 2, 1, 1}}},
		}
	}},
	{"band_wrap", false, func() *Chart {
		// X.WrapLabels with eight distance buckets at 366: each wraps
		// after its en dash.
		return &Chart{
			ID: "distance", Width: 366, Height: 220, TypeSizes: TypeSizes{Tick: 12, AxisLabel: 11},
			X:     Axis{Label: "Distance from the net", WrapLabels: true},
			Marks: []Mark{Bar{Name: "Shots", X: distances8, Y: []float64{14, 22, 17, 11, 8, 5, 3, 2}}},
		}
	}},
	{"series_class", false, func() *Chart {
		// Author classes, normalised, on the groups, legend keys and end
		// dots of two lines; a third line has none.
		x := days(6)
		return &Chart{
			ID: "standings", Title: "Points", Legend: LegendShow,
			Marks: []Mark{
				Line{Name: "Toronto", X: x, Y: []float64{2, 5, 9, 12, 14, 17}, Class: "team-tor"},
				Line{Name: "Boston", X: x, Y: []float64{3, 4, 7, 10, 13, 15}, Class: "  team-bos   rival ", Slot: 4},
				Line{Name: "League average", X: x, Y: []float64{2.5, 4.5, 8, 11, 13.5, 16}},
			},
		}
	}},
	{"annotations", true, func() *Chart {
		// A live window on time x: deploys as rules (one before the
		// window, clipped, unlabeled and undescribed; a rollback a minute
		// after a deploy, whose label fits neither side and is dropped), a
		// maintenance range across
		// the window's start (its label dropped: its edge is outside) and
		// one inside it, labeled, and a target zone on y beside a RuleY.
		x := minutes(13, 5)
		return &Chart{
			ID: "deploys", Title: "Error rate",
			X: Axis{TimeDomain: [2]time.Time{x[1], x[12]}},
			Y: Axis{Unit: "%"},
			Marks: []Mark{
				Line{Name: "5xx", X: x, Y: []float64{0.4, 0.5, 0.4, 1.8, 2.6, 0.9, 0.6, 0.5, 0.7, 2.2, 1.1, 0.6, 0.5}},
				RuleX{
					X:      Times{x[0].Add(2 * time.Minute), x[3].Add(2 * time.Minute), x[3].Add(3 * time.Minute), x[9]},
					Labels: []string{"v2.0", "Deploy v2.1", "Rollback", ""},
				},
				SpanX{
					From:   Times{x[0], x[6]},
					To:     Times{x[2], x[8]},
					Labels: []string{"Maintenance", "Freeze"},
				},
				SpanY{From: 0, To: 1, Label: "Target"},
				RuleY{Y: 2, Label: "SLO"},
			},
		}
	}},
	{"annotations_band", false, func() *Chart {
		// Category x: stacked bars with a RuleY and a SpanY behind them, a
		// rule at a band's center and a range over whole bands, one
		// reversed (not drawn) and one at an unknown category (not drawn).
		months := Categories{"Oct", "Nov", "Dec", "Jan", "Feb", "Mar", "Apr"}
		return &Chart{
			ID: "season", Title: "Standings points", Stack: true,
			Marks: []Mark{
				Bar{Name: "Wins", X: months, Y: []float64{14, 12, 16, 10, 12, 18, 8}},
				Bar{Name: "Overtime", X: months, Y: []float64{2, 3, 1, 4, 2, 1, 3}},
				SpanY{From: 16, To: 20, Label: "Wild card"},
				RuleY{Y: 18, Label: "Pace"},
				RuleX{X: Categories{"Feb", "May"}, Labels: []string{"Deadline", "Playoffs"}},
				SpanX{From: Categories{"Dec", "Mar", "Jun"}, To: Categories{"Jan", "Feb", "Apr"}, Labels: []string{"Break", "", ""}},
			},
		}
	}},
	{"annotations_class", false, func() *Chart {
		// Puckdelta's game chart: a step line on a fixed 0–65 minute
		// domain, period rules with an author class, power plays as two
		// SpanX marks with team classes (one range overlapping, one a few
		// pixels wide), overtime reaching the domain's end, and a rule
		// outside the domain, clipped and without its label.
		return &Chart{
			ID: "game", Title: "Shots", Width: 320, Height: 160,
			X: Axis{Domain: [2]float64{0, 65}, Label: "Minute"},
			Marks: []Mark{
				Line{
					Name: "Shots", X: Floats{0, 4, 9, 15, 22, 28, 31, 37, 44, 46.5, 52, 58, 61},
					Y: []float64{0, 1, 3, 5, 6, 9, 11, 12, 15, 17, 19, 22, 23}, Curve: CurveStep, Class: "team-edm",
				},
				RuleX{X: Floats{20, 40, 60, 70}, Labels: []string{"2nd", "3rd", "OT", "far"}, Class: "period"},
				SpanX{From: Floats{4.2, 31, 46}, To: Floats{6.2, 33, 47.3}, Labels: []string{"PP", "", ""}, Class: "pp-edm"},
				SpanX{From: Floats{32.1}, To: Floats{34.1}, Class: "pp-tor"},
				SpanX{From: Floats{60}, To: Floats{65}, Class: "ot"},
				SpanY{From: 20, To: 25, Class: "  goal  zone "},
			},
		}
	}},
	{"type_sizes", true, func() *Chart {
		// Puckdelta's type scale: chart text at 15–16 on a 640-wide chart
		// whose base FontSize stays 12, with a legend, direct labels, axis
		// titles, a RuleY label and labeled RuleX marks.
		x := Floats{0, 5, 10, 15, 20, 25, 30, 35, 40, 45, 50, 55, 60}
		return &Chart{
			ID: "type-sizes", Title: "Shot attempts", Width: 640, Height: 320, FontSize: 12,
			TypeSizes: TypeSizes{Tick: 16, AxisLabel: 15, RuleLabel: 16, DotLabel: 16, DirectLabel: 16, Legend: 16},
			X:         Axis{Domain: [2]float64{0, 60}, Label: "Minute"},
			Y:         Axis{Label: "Shots"},
			Marks: []Mark{
				Line{Name: "Edmonton", X: x, Y: []float64{0, 3, 5, 9, 11, 14, 17, 20, 24, 27, 29, 33, 36}, Curve: CurveStep},
				Line{Name: "Toronto", X: x, Y: []float64{0, 1, 4, 5, 7, 9, 10, 12, 13, 15, 18, 19, 21}, Curve: CurveStep},
				RuleY{Y: 8, Label: "League low"},
				RuleX{X: Floats{20, 40}, Labels: []string{"2nd", "3rd"}},
			},
		}
	}},
	{"bars_square", false, func() *Chart {
		q := Categories{"Q1", "Q2", "Q3", "Q4"}
		return &Chart{
			ID: "bars-square", Title: "Revenue by product", BarRadius: SquareCorners,
			Y: Axis{Label: "Revenue ($k)"},
			Marks: []Mark{
				Bar{Name: "Hardware", X: q, Y: []float64{120, 135, 150, 170}},
				Bar{Name: "Software", X: q, Y: []float64{80, 95, 110, 140}},
				Bar{Name: "Services", X: q, Y: []float64{40, 42, 55, -8}},
			},
		}
	}},
	{"direct_hidden", false, func() *Chart {
		x := minutes(13, 5)
		return &Chart{
			ID: "direct-hidden", Title: "Request latency", DirectLabels: DirectLabelsHide,
			Y: Axis{Label: "ms", Unit: " ms"},
			Marks: []Mark{
				Line{Name: "p50", X: x, Y: []float64{42, 45, 41, 48, 52, 61, 58, 55, 50, 47, 49, 46, 44}},
				Line{Name: "p90", X: x, Y: []float64{71, 76, 70, 82, 88, 97, 93, 90, 84, 80, 83, 79, 77}},
				Line{Name: "p99", X: x, Y: []float64{98, 110, 104, 121, 133, 152, 140, 131, 122, 117, 119, 115, 112}},
			},
		}
	}},
	{"span_height", true, func() *Chart {
		// Puckdelta's floor bands: power plays as 10 px SpanX bands along
		// the plot's floor, one per team, unlabeled, under period rules
		// on a game's fixed 0–65 minute domain.
		return &Chart{
			ID: "span-height", Title: "Shots", Width: 640, Height: 240,
			X: Axis{Domain: [2]float64{0, 65}, Label: "Minute"},
			Marks: []Mark{
				Line{
					Name: "Shots", X: Floats{0, 4, 9, 15, 22, 28, 31, 37, 44, 46.5, 52, 58, 61},
					Y: []float64{0, 1, 3, 5, 6, 9, 11, 12, 15, 17, 19, 22, 23}, Curve: CurveStep, Class: "team-edm",
				},
				RuleX{X: Floats{20, 40, 60}, Labels: []string{"2nd", "3rd", "OT"}, Class: "period"},
				SpanX{From: Floats{4.2, 31, 46}, To: Floats{6.2, 33, 47.3}, Class: "pp-edm", Height: 10},
				SpanX{From: Floats{12, 52.5}, To: Floats{14, 54.5}, Class: "pp-tor", Height: 10},
				SpanX{From: Floats{60}, To: Floats{65}, Class: "ot"},
			},
		}
	}},
	{"log_y", true, func() *Chart {
		// Latency percentiles on a log y axis (W12): three decades, so 1,
		// 2 and 5 per decade; a 0 that breaks its line and is counted in
		// the description, a rule at 0 that is not drawn, and a range from
		// 0 that runs from the bottom of the plot.
		x := minutes(12, 5)
		return &Chart{
			ID: "log-y", Title: "Request latency",
			Y: Axis{Label: "Latency (ms)", Unit: " ms", Log: true},
			Marks: []Mark{
				Line{Name: "p50", X: x, Y: []float64{3.1, 3.4, 2.9, 3.6, 0, 3.8, 4.4, 4.1, 3.7, 3.5, 3.9, 3.6}},
				Line{Name: "p95", X: x, Y: []float64{14, 16, 13, 22, 19, 35, 60, 48, 27, 21, 18, 17}},
				Line{Name: "p99", X: x, Y: []float64{48, 61, 55, 120, 210, 640, 1700, 980, 310, 150, 90, 74}},
				SpanY{From: 0, To: 5, Label: "Fast"},
				RuleY{Y: 500, Label: "SLO"},
				RuleY{Y: 0, Label: "not on a log axis"},
			},
		}
	}},
	{"log_xy", true, func() *Chart {
		// Both axes log (W12): bubbles over five decades of x, so powers
		// of ten, whose domains widen for the bubbles at their ends by the
		// same number of decades wherever they lie, and one point at 0.
		return &Chart{
			ID: "log-xy", Title: "Duration by response size",
			X:      Axis{Label: "Response size (bytes)", Log: true},
			Y:      Axis{Label: "Duration (ms)", Unit: " ms", Log: true},
			Bubble: BubbleScale{Label: "Requests"},
			Marks: []Mark{
				Dot{
					Name: "GET", X: Floats{120, 900, 4200, 31000, 250000, 1.8e6, 0}, Y: []float64{1.2, 2.5, 4, 9.5, 41, 260, 1},
					Size:   []float64{9000, 7200, 4100, 1900, 600, 140, 50},
					Labels: []string{"health", "", "", "", "", "export", ""},
				},
				Dot{Name: "POST", X: Floats{300, 2100, 16000}, Y: []float64{6, 14, 88}, Size: []float64{2200, 1500, 300}},
			},
		}
	}},
	{"log_box", false, func() *Chart {
		// Boxes on a log y axis (W12) from heavy-tailed samples: quartiles
		// of the values, not of their logarithms, and samples at or below
		// zero left out and counted.
		return &Chart{
			ID: "log-box", Title: "Queue time by region", Y: Axis{Unit: " ms", Log: true},
			Marks: []Mark{Box{
				Name: "Queue time", X: Categories{"eu", "us", "ap"},
				Samples: [][]float64{{0, 1, 2, 3, 5, 8, 14, 900}, {4, 6, 9, 15, 22, 40, 95}, {-1, 0, 11, 30, 80, 200, 520}},
			}},
		}
	}},
	{"log_x_area", false, func() *Chart {
		// Stacked areas on a log x axis within a decade (W12), so the
		// ticks are the linear ones, unevenly spaced.
		x := Floats{1, 1.5, 2, 3, 4, 6, 8}
		return &Chart{
			ID: "log-x-area", Title: "Throughput by workers", Stack: true,
			X: Axis{Label: "Workers", Log: true, Domain: [2]float64{1, 8}},
			Marks: []Mark{
				Area{Name: "Reads", X: x, Y: []float64{10, 14, 18, 25, 30, 36, 39}},
				Area{Name: "Writes", X: x, Y: []float64{4, 6, 7, 9, 12, 13, 13}},
			},
		}
	}},
	{"shapes_rink", true, func() *Chart {
		// A shot map: shots over a rink drawn with Shape marks (testRink),
		// EqualScale with the axes, grid and baseline hidden. 200 × 85 ft
		// in 640 × 320 is the y branch: the plot is shortened and
		// centered.
		return rinkChart("rink", false)
	}},
	{"shapes_half", true, func() *Chart {
		// The same rink with X.Domain 0 to 100: the right half, the rest
		// cut by the clip. 100 × 85 ft is the x branch: the plot is
		// narrowed and centered.
		return rinkChart("rink-half", true)
	}},
	{"shapes_axes", false, func() *Chart {
		// A court-like floor with its axes shown: EqualScale keeps the
		// tick labels with the plot (the y branch moves the X ticks up),
		// shapes come before a RuleX in g.hp-annot whatever the mark
		// order, an arc and a filled one, and the baseline drawn.
		return &Chart{
			ID: "court", Title: "Floor", EqualScale: true,
			X: Axis{Domain: [2]float64{0, 50}, Label: "ft"}, Y: Axis{Domain: [2]float64{0, 30}, Label: "ft"},
			Marks: []Mark{
				Dot{Name: "Shots", X: Floats{5, 20, 33, 41}, Y: []float64{4, 22, 15, 9}},
				RuleX{X: Floats{25}, Labels: []string{"Half"}},
				Shape{Figures: []Figure{ShapeRect(0, 0, 50, 30, 0), ShapeLine(25, 0, 25, 30)}, Class: "lines", Label: "Drawn over a floor plan"},
				Shape{Figures: []Figure{ShapeArc(0, 15, 12, -90, 90), ShapeArc(50, 15, 12, 90, 270)}, Class: "arc"},
				Shape{Figures: []Figure{ShapeCircle(25, 15, 6)}, Fill: true, Class: "center"},
			},
		}
	}},
	{"bins", true, func() *Chart {
		// A histogram on numeric x: one missing and one empty interval, a
		// threshold, and a line through the centers.
		return &Chart{
			ID: "hist", Title: "Response times",
			X: Axis{Label: "Latency", Unit: " ms"}, Y: Axis{Label: "Requests"},
			Marks: []Mark{
				Bins{
					Name: "Requests", Edges: Floats{0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100, 110, 120},
					Y: []float64{2, 18, 57, 96, 121, 88, 61, 34, nan, 9, 0, 3},
				},
				Line{
					Name: "Fit", X: Floats{5, 15, 25, 35, 45, 55, 65, 75, 85, 95, 105, 115},
					Y: []float64{5, 21, 58, 99, 116, 95, 58, 32, 16, 8, 3, 1}, Curve: CurveMonotone,
				},
				RuleX{X: Floats{75}, Labels: []string{"p90"}},
			},
		}
	}},
	{"bins_time_stacked", true, func() *Chart {
		// Counts per five minutes in a sliding window with one overscan
		// bucket on the left: stacked, with values below zero.
		e := minutes(14, 5)
		return &Chart{
			ID: "traffic", Title: "Requests", Stack: true,
			X: Axis{TimeDomain: [2]time.Time{e[1], e[13]}},
			Marks: []Mark{
				Bins{Name: "OK", Edges: e, Y: []float64{30, 34, 41, 38, 45, 52, 49, 57, 61, 55, 48, 44, 40}},
				Bins{Name: "Errors", Edges: e, Y: []float64{2, 0, 3, 1, nan, 9, 14, 6, 3, 2, 1, 0, 2}},
				Bins{Name: "Dropped", Edges: e, Y: []float64{-3, -1, 0, -2, -4, -9, -7, -3, -2, 0, -1, -1, -2}},
			},
		}
	}},
	{"bins_grouped", false, func() *Chart {
		// Two histograms side by side, in intervals below zero.
		e := Floats{-3, -2, -1, 0, 1, 2, 3}
		return &Chart{ID: "ab", Title: "Error", Marks: []Mark{
			Bins{Name: "A", Edges: e, Y: []float64{1, 6, 14, 13, 5, 2}, Class: "control"},
			Bins{Name: "B", Edges: e, Y: []float64{3, 9, 12, 8, 4, 1}, Slot: 3},
		}}
	}},
	{"cells_rink", true, func() *Chart {
		// A heat map of shots on the rink (testHeat): counts in 10 ft
		// cells from BinXY, five steps from NiceThresholds, empty cells
		// left out, the shots pinned to slot 1 over them and the rink's
		// lines in g.hp-overlay (Shape.Over) above both, the ice under
		// them in g.hp-annot. The legend shows the ramp keys.
		return testHeat("heat")
	}},
	{"cells_axes", false, func() *Chart {
		// Cells alone with their axes: a 4 × 3 grid of rates with Format,
		// Headings and Texts on some cells, a missing value and an
		// infinite one (not drawn), a column outside X.Domain (drawn,
		// clipped, no row), seven steps, an author class, and a
		// generated description naming the three highest cells.
		pct := func(v float64) string { return strconv.FormatFloat(v*100, 'f', 0, 64) + "%" }
		return &Chart{
			ID: "rates", Title: "Goal rate",
			X: Axis{Domain: [2]float64{0, 30}, Label: "ft"}, Y: Axis{Label: "ft"},
			Marks: []Mark{Cells{
				Name: "Goal rate", X0: 0, Y0: 0, Size: 10, Cols: 4, Class: "rate",
				Values: []float64{
					0.02, 0.05, 0.08, 0.30,
					0.11, nan, 0.17, 0.25,
					0.21, 0.26, math.Inf(1), 0.12,
				},
				Thresholds: []float64{0.05, 0.1, 0.15, 0.2, 0.25, 0.3},
				Format:     pct,
				Headings:   []string{"Point", "", "", "", "", "", "", "", "Slot", "", "", ""},
				Texts:      []string{"", "", "", "", "", "", "", "", "21%; Goals 4; Shots 19", "", "", ""},
			}},
		}
	}},
	{"dot_above_rule", true, func() *Chart {
		// Puckdelta's momentum chart: a game's momentum as an Area crossing
		// zero, so the x axis line is the zero line, a RuleY at 0 on it,
		// period ends as shapes over the data (Shape.Over), and the goals
		// marked on the zero line with Dot.Above: their group goes in
		// g.hp-marks.hp-above, after g.hp-rules and before g.hp-labels,
		// so the dots paint over the rule, the axis line and the shapes,
		// and their labels over the dots.
		return &Chart{
			ID: "momentum", Title: "Momentum", Width: 640, Height: 240,
			X: Axis{Domain: [2]float64{0, 60}, Label: "Minute"},
			Marks: []Mark{
				Area{
					Name: "Momentum", X: Floats{0, 5, 10, 15, 20, 25, 30, 35, 40, 45, 50, 55, 60},
					Y: []float64{0, 4, 7, 3, -2, -6, -3, 2, 5, 1, -4, -2, 1},
				},
				RuleY{Y: 0},
				Dot{
					Name: "Goals", X: Floats{12, 31, 47}, Y: []float64{0, 0, 0},
					Labels: []string{"Keller", "Guenther", "Connor"}, Above: true,
				},
				Shape{Figures: []Figure{ShapeLine(20, -6, 20, 7), ShapeLine(40, -6, 40, 7)}, Over: true, Class: "period"},
			},
		}
	}},
	{"dot_symbols", true, func() *Chart {
		// Dot.Symbol and Dot.Symbols: every symbol beside a circle, in a
		// series of its own symbol per point (its legend key stays a dot),
		// a series drawn as triangles with a labeled point (the label
		// clears the apex), and one of large x's, whose arms cross a
		// triangle's; a triangle on the plot's top edge stays whole.
		return &Chart{
			ID: "symbols", Title: "Shots by kind", Width: 480, Height: 240,
			X: Axis{Domain: [2]float64{0, 9}}, Y: Axis{Domain: [2]float64{0, 10}},
			Marks: []Mark{
				Dot{
					Name: "Home", X: Floats{1, 2, 3, 4, 5, 6}, Y: []float64{3, 3, 3, 3, 3, 3},
					Symbols: []string{"", "square", "x", "triangle", "triangle-down", "diamond"},
				},
				Dot{
					Name: "Away", X: Floats{1, 3, 5, 7}, Y: []float64{7, 6, 7, 10},
					Symbol: "triangle", Symbols: []string{"", "", "circle", ""}, Labels: []string{"", "Peak", "", ""},
				},
				Dot{Name: "Missed", X: Floats{7, 8, 8.2}, Y: []float64{4, 6, 6.3}, Symbol: "x", Radius: 7},
			},
		}
	}},
	{"dot_keys", true, func() *Chart {
		// Puckdelta's rink visualizer: located events as Dots over a half
		// rink, each point classed by its kind (Dot.Classes) so that a
		// page's filters can hide kinds with CSS, and keyed by its event
		// id (Dot.Keys), which a select sends as hp-key: two events share
		// x 64, and one has no key. A goal's label takes its classes. The
		// fourth shot has no y, so its class and key go nowhere.
		return &Chart{
			ID: "events", Title: "Events, attacking half", Width: 480, Height: 240,
			EqualScale: true,
			X:          Axis{Domain: [2]float64{0, 100}, Unit: " ft", Hide: true, NoLine: true},
			Y:          Axis{Domain: [2]float64{-42.5, 42.5}, Unit: " ft", Hide: true, NoGrid: true},
			Marks: []Mark{
				Shape{Figures: []Figure{
					ShapeRect(0, -42.5, 100, 42.5, 28), ShapeLine(25, -42.5, 25, 42.5), ShapeLine(89, -40, 89, 40),
					ShapeCircle(69, 22, 15), ShapeCircle(69, -22, 15),
				}},
				Dot{
					Name: "Home", X: Floats{64, 64, 80, 72, 85, 50, 92},
					Y:       []float64{10, -5, 3, nan, -18, 25, -2},
					Labels:  []string{"", "", "Keller", "", "", "", ""},
					Classes: []string{"k-shot", "k-shot k-blocked", "k-goal", "k-shot", "k-hit", "k-hit", "k-shot"},
					Keys:    []string{"ev-101", "ev-102", "ev-117", "ev-120", "ev-131", "", "ev-140"},
				},
				Dot{
					Name: "Away", X: Floats{40, 70}, Y: []float64{-30, 30},
					Classes: []string{"k-hit", "k-shot"},
					Keys:    []string{"ev-205", "ev-211"},
				},
			},
		}
	}},
	{"rink_events", true, func() *Chart {
		// Puckdelta's rink visualizer, v0.17.0: an event's x on the rink
		// says nothing to a reader, so each point reads its game clock
		// (Dot.XFormat) in its tooltip heading and native title, and the
		// table keeps the x in feet. Two events have no clock (""): the
		// unlabeled one's heading is empty and its title "{series}:
		// {value}", and the goal, which shows no value either
		// (ValueFormat's ""), reads its label alone. The keyboard steps top
		// to bottom (KeyOrder "y-desc"), written as ko.
		clock := []string{"P1 4:12", "", "", "P3 0:48"}
		return &Chart{
			ID: "events", Title: "Events, attacking half", Width: 480, Height: 240,
			EqualScale: true, KeyOrder: "y-desc",
			X: Axis{Domain: [2]float64{0, 100}, Unit: " ft", Hide: true, NoLine: true},
			Y: Axis{Domain: [2]float64{-42.5, 42.5}, Unit: " ft", Hide: true, NoGrid: true},
			Marks: []Mark{
				Shape{Figures: []Figure{
					ShapeRect(0, -42.5, 100, 42.5, 28), ShapeLine(25, -42.5, 25, 42.5), ShapeLine(89, -40, 89, 40),
					ShapeCircle(69, 22, 15), ShapeCircle(69, -22, 15),
				}},
				Dot{
					Name: "Home", X: Floats{64, 72, 80, 85}, Y: []float64{10, -5, 3, -18},
					Labels:  []string{"", "", "Keller", ""},
					XFormat: func(i int, _ string) string { return clock[i] },
					ValueFormat: func(i int, v float64) string {
						if i == 2 {
							return ""
						}
						return strconv.FormatFloat(v, 'f', -1, 64) + " ft"
					},
				},
			},
		}
	}},
	// Element charts (hover mode el). Labels stand around the pie where
	// they have room, Other comes last in neutral ink, and a slice of 0%
	// has a label but no path.
	{"pie", true, func() *Chart {
		return &Chart{
			ID: "spend-pie", Title: "Cloud spend by service",
			Marks: []Mark{Pie{
				Name: "Spend",
				X:    Categories{"Compute", "Other", "Storage", "Network"},
				Y:    []float64{450, 100, 250, 200}, Other: "Other",
			}},
			X: Axis{Label: "Service"},
			Y: Axis{Unit: "K", Format: func(v float64) string { return "$" + strconv.FormatFloat(v, 'f', -1, 64) }},
		}
	}},
	// Three thin slices near 12 o'clock put every label into a column on
	// its side, joined by leaders; markup in a name is text, a long name is
	// cut, one slice has no data and one is exactly 0.
	{"donut", true, func() *Chart {
		return &Chart{
			ID: "errors-donut", Title: "Errors by cause", Width: 420, Height: 240, Animate: true,
			Marks: []Mark{&Pie{
				Name: "Errors",
				X:    Categories{`<b>Timeouts</b> & "resets"`, "DNS", "Upstream connection refused by the peer", "TLS", "Quota", "None"},
				Y:    []float64{900, 12, 10, 8, nan, 0}, Hole: 0.6, Class: "cause",
			}},
		}
	}},
	{"pie_empty", false, func() *Chart {
		return &Chart{
			ID: "pie-empty", Title: "Nothing yet", Width: 320, Height: 200,
			Marks: []Mark{Pie{Name: "Votes", X: Categories{"Yes", "No"}, Y: []float64{0, nan}, Hole: 0.5}},
		}
	}},
	// Horizontal charts and the funnel (row bands in mode el). Bars that
	// cross zero, side by side, with a rule and a range of values, a marked
	// category, names in two lines and one missing value.
	{"hbar", true, func() *Chart {
		x := Categories{"North America and the Caribbean", "Europe", "Middle East and North Africa", "Sub-Saharan Africa", "Asia Pacific"}
		return &Chart{
			ID: "growth-by-region", Title: "Growth by region", Width: 480, Horizontal: true, Animate: true,
			X: Axis{Label: "Region", WrapLabels: true}, Y: Axis{Label: "Growth", Unit: "%"},
			Marks: []Mark{
				Bar{Name: "2025", X: x, Y: []float64{4.2, 1.1, -2.4, nan, 6.8}, Keys: []string{"na25", "", "me25", "", "ap25"}},
				Bar{Name: "2026", X: x, Y: []float64{5.1, -0.8, -3.1, 2.2, 7.9}},
				RuleY{Y: 5, Label: "Target"},
				SpanY{From: -3, To: -1, Label: "At risk"},
				RuleX{X: x[1:2], Labels: []string{"HQ"}},
			},
		}
	}},
	{"hbar_stacked", false, func() *Chart {
		x := Categories{"Mon", "Tue", "Wed"}
		return &Chart{
			ID: "net", Title: "Net flow", Width: 400, Height: 180, Horizontal: true, Stack: true, BarRadius: 0,
			Marks: []Mark{
				Bar{Name: "in", X: x, Y: []float64{30, 40, 20}},
				Bar{Name: "more", X: x, Y: []float64{10, nan, 15}},
				Bar{Name: "out", X: x, Y: []float64{-20, -35, -5}},
			},
		}
	}},
	{"hbox", true, func() *Chart {
		return &Chart{
			ID: "latency-by-endpoint", Title: "Latency by endpoint", Width: 480, Horizontal: true,
			Y: Axis{Unit: " ms", Label: "Latency", Zero: true},
			Marks: []Mark{Box{Name: "Latency", X: Categories{"GET /search", "POST /checkout/payment-intents", "GET /healthz"}, Samples: [][]float64{
				{42, 48, 51, 55, 60, 63, 71, 130}, {80, 95, 101, 110, 126, 140, 160}, {4, 5, 5, 6, 7},
			}}},
		}
	}},
	// Dots in two symbols on a log axis, one labeled, one missing.
	{"hdot", true, func() *Chart {
		x := Categories{"GET /search", "POST /checkout", "GET /healthz", "PUT /carts"}
		return &Chart{
			ID: "p50-p99", Title: "p50 and p99 by endpoint", Width: 480, Horizontal: true, Y: Axis{Log: true, Unit: " ms"},
			Marks: []Mark{
				Dot{Name: "p50", X: x, Y: []float64{42, 95, 4, 60}},
				Dot{Name: "p99", X: x, Y: []float64{380, 2600, 21, nan}, Symbol: "diamond", Labels: []string{"", "slow", "", ""}},
				RuleY{Y: 1000, Label: "1 s"},
			},
		}
	}},
	{"funnel", true, func() *Chart {
		return &Chart{
			ID: "signup-funnel", Title: "Signup funnel", Width: 480, Animate: true,
			Marks: []Mark{Funnel{
				Name: "People", X: Categories{"Visit", "Sign up", "Confirm <email>", "Start a trial", "Pay"},
				Y: []float64{12000, 4800, nan, 1920, 310},
			}},
		}
	}},
	{"funnel_empty", false, func() *Chart {
		return &Chart{ID: "no-funnel", Title: "Signup funnel", Width: 320, Marks: []Mark{Funnel{Name: "People", X: Categories{"Visit", "Pay"}, Y: []float64{0, nan}}}}
	}},
	// A grouped treemap: a leaf of one name in two groups, a leaf without
	// data, one too small to draw, and names that are cut or dropped where
	// their tiles have no room.
	{"treemap", true, func() *Chart {
		return &Chart{
			ID: "spend-treemap", Title: "Spend by team", Animate: true,
			Marks: []Mark{
				Treemap{Name: "Cloud", X: Categories{"Compute", "Storage", "Network", "Other", "DNS"}, Y: []float64{450, 180, 90, 40, 0.1}},
				Treemap{Name: "People", X: Categories{"Salaries", "Contractors & freelancers", "Training"}, Y: []float64{310, 70, nan}},
				Treemap{Name: "Office", X: Categories{"Rent", "Other"}, Y: []float64{95, 25}, Class: "office"},
			},
			Y: Axis{Label: "Spend", Unit: "K", Format: func(v float64) string { return "$" + strconv.FormatFloat(v, 'f', -1, 64) }},
		}
	}},
	// A flat treemap has one color, no headers and one row header; markup
	// in a name is text.
	{"treemap_flat", true, func() *Chart {
		return &Chart{
			ID: "bundle-treemap", Title: "Bundle size", Width: 420, Height: 240, X: Axis{Label: "Module"}, Y: Axis{Unit: "kB"},
			Marks: []Mark{&Treemap{
				Name: "Size", Slot: 3,
				X: Categories{"react-dom", `<b>charts</b> & "maps"`, "date-fns", "router", "icons", "i18n", "app", "polyfills", "utils"},
				Y: []float64{130, 92, 75, 41, 38, 20, 18, 9, 3},
			}},
		}
	}},
	{"treemap_empty", false, func() *Chart {
		return &Chart{
			ID: "treemap-empty", Title: "Nothing yet", Width: 320, Height: 200, Y: Axis{Label: "Spend"},
			Marks: []Mark{Treemap{Name: "Cloud", X: Categories{"Compute"}, Y: []float64{0}}, Treemap{Name: "People", X: Categories{"Salaries"}, Y: []float64{nan}}},
		}
	}},
	// Bullets in every state: under, on and over a target, above the last
	// range, a target without a value and a value without a target, ranges
	// that start below zero.
	{"bullet", true, func() *Chart {
		return &Chart{
			ID: "bullet", Title: "Revenue against goal", Animate: true, Y: Axis{Label: "Revenue", Unit: " K"},
			Marks: []Mark{Bullet{
				Name: "Revenue", X: Categories{"North", "South", "East", "West", "Online"},
				Y: []float64{270, 140, 225, nan, 330}, Target: []float64{250, 200, 225, 180, nan},
				Ranges: []Range{{150, "Poor"}, {225, "Satisfactory"}, {300, "Good"}},
			}},
		}
	}},
	{"bullet_horizontal", true, func() *Chart {
		return &Chart{
			ID: "bullet-h", Title: "Margin by product", Width: 480, Horizontal: true, Y: Axis{Unit: "%"}, X: Axis{Label: "Product"},
			Marks: []Mark{
				Bullet{
					Name: "Margin", Class: "margin", Slot: 2,
					X: Categories{"Notebooks", "Pens & <pencils>", "Desk lamps, refurbished and sold by third parties", "Chairs"},
					Y: []float64{22, -8, 0, 31}, Target: []float64{18, 5, 10, 31},
					Ranges: []Range{{0, "Loss"}, {15, ""}, {40, "On plan"}},
				},
				RuleY{Y: 12, Label: "Industry"},
			},
		}
	}},
	{"bullet_plain", false, func() *Chart {
		return &Chart{
			ID: "bullet-plain", Title: "No targets, no ranges", Width: 320, Height: 200,
			Marks: []Mark{&Bullet{X: Categories{"a", "b"}, Y: []float64{3, 5}}},
		}
	}},
	{"bullet_empty", false, func() *Chart {
		return &Chart{
			ID: "bullet-empty", Title: "Waiting for data", Width: 320, Height: 200, Y: Axis{Unit: " K"},
			Marks: []Mark{Bullet{
				Name: "Revenue", X: Categories{"North", "South"}, Y: []float64{nan, nan}, Target: []float64{250, 200},
				Ranges: []Range{{75, ""}, {150, ""}, {225, ""}, {300, ""}, {375, ""}},
			}},
		}
	}},
	{"gauge", true, func() *Chart {
		return &Chart{
			ID: "gauge", Title: "CPU load", Width: 320, Height: 220, Animate: true, Y: Axis{Unit: "%"},
			Marks: []Mark{Gauge{
				Name: "CPU", Value: 72, Max: 100, Target: 80,
				Ranges: []Range{{50, "Low"}, {80, "Good"}, {100, "High"}},
			}},
		}
	}},
	{"gauge_outside", false, func() *Chart {
		return &Chart{
			ID: "gauge-outside", Title: "Temperature", Width: 280, Height: 180, Y: Axis{Label: "Outdoors", Unit: " °C"},
			Marks: []Mark{&Gauge{
				Value: 47.5, Min: -20, Max: 40, Target: -25, Slot: 5, Class: "hot",
				Ranges: []Range{{0, ""}, {25, ""}},
			}},
		}
	}},
	{"gauge_empty", false, func() *Chart {
		return &Chart{
			ID: "gauge-empty", Title: "Waiting for data", Width: 240, Height: 140,
			Marks: []Mark{Gauge{Name: "Queue", Value: nan, Max: 500, Target: nan}},
		}
	}},
	// A heatmap with values in its cells, a cell without data and one that
	// is missing, zero and negative values, a value on every step of the
	// ramp, and markup in the names.
	// A rise, a fall, two equal values, near ones and a missing one of
	// either mark; then turned, with names to wrap; then six marks, one of
	// every shape.
	{"dumbbell", true, func() *Chart {
		x := Categories{"Ohio", "Iowa", "Utah", "Texas", "Maine", "Idaho"}
		return &Chart{
			ID: "dumbbell", Title: "Share with a degree", Animate: true, Y: Axis{Label: "Share", Unit: "%"},
			Marks: []Mark{
				Dumbbell{Name: "2020", X: x, Y: []float64{46, 58, 50, nan, 40, 44}},
				Dumbbell{Name: "2025", X: x, Y: []float64{58, 47, 50, 55, nan, 44.4}},
			},
		}
	}},
	{"dumbbell_horizontal", true, func() *Chart {
		x := Categories{"Commonwealth of Massachusetts", "Iowa & <Nebraska>", "Utah"}
		return &Chart{
			ID: "dumbbell-h", Title: "Latency before and after", Width: 480, Horizontal: true, Y: Axis{Unit: " ms", Log: true},
			Marks: []Mark{
				Dumbbell{Name: "Before", X: x, Y: []float64{1200, 90, 45}, Slot: 3, Symbol: "square"},
				Dumbbell{Name: "After", X: x, Y: []float64{140, 95, 8}, Slot: 1, Class: "after"},
				RuleY{Y: 100, Label: "SLO"},
			},
		}
	}},
	{"dumbbell_six", false, func() *Chart {
		c := &Chart{ID: "dumbbell-six", Title: "Six years", Width: 320, Height: 240}
		for i := range 6 {
			c.Marks = append(c.Marks, Dumbbell{Name: strconv.Itoa(2020 + i), X: Categories{"a", "b", "c"}, Y: []float64{float64(i * 10), 25, float64(i * i)}})
		}
		return c
	}},
	{"dumbbell_empty", false, func() *Chart {
		return &Chart{ID: "dumbbell-empty", Title: "Nothing yet", Width: 320, Height: 200, Marks: []Mark{Dumbbell{Name: "Before"}, Dumbbell{Name: "After"}}}
	}},
	// Slopes: labels that collide on both sides, and lines without an end;
	// then a long name at a phone's width under a reference line; then more
	// than two categories.
	{"slope", true, func() *Chart {
		c := slopeChart()
		c.ID, c.Y.Unit = "slope", "%"
		return c
	}},
	{"slope_phone", false, func() *Chart {
		return &Chart{
			ID: "slope-phone", Title: "Share with a degree", Width: 320, Height: 240, Y: Axis{Unit: "%"},
			Marks: []Mark{slopeLine("Commonwealth of Massachusetts", 46, 58), slopeLine("Iowa & <Nebraska>", 58, 46), RuleY{Y: 52, Label: "Mean"}},
		}
	}},
	{"slope_columns", false, func() *Chart {
		x := Categories{"2010", "2015", "2020", "2025"}
		return &Chart{
			ID: "slope-columns", Title: "Share with a degree", Width: 480,
			Marks: []Mark{
				Line{Name: "Ohio", X: x, Y: []float64{40, 46, 44, 58}, Points: true, EndLabels: true},
				Line{Name: "Iowa", X: x, Y: []float64{nan, 41, 44, 57}, EndLabels: true},
			},
		}
	}},
	// Levels around a neutral one, upright and turned, whose shares do not
	// add up to 100, with a zero and a missing one; then an even count with
	// data on one side alone.
	{"diverging", true, func() *Chart {
		c := divergingChart(false, true)
		c.ID, c.Y.Label = "diverging", "Answers"
		return c
	}},
	{"diverging_horizontal", true, func() *Chart {
		c := divergingChart(true, true)
		c.ID, c.Marks = "diverging-h", append(c.Marks, RuleY{Y: 50, Label: "Goal"})
		return c
	}},
	{"diverging_even", false, func() *Chart {
		return &Chart{
			ID: "diverging-even", Title: "One side", Width: 320, Horizontal: true, BarRadius: SquareCorners,
			Marks: []Mark{
				Diverging{Name: "No", X: questions, Y: []float64{nan, nan, nan, 0}},
				Diverging{Name: "Yes", X: questions, Y: []float64{10, 24.5, 0, 7}, Slot: 6, Class: "yes"},
			},
		}
	}},
	{"heatmap", true, func() *Chart {
		return &Chart{
			ID: "p95-heatmap", Title: "Latency by day and part of the day", Animate: true, X: Axis{Label: "Part of the day"}, Y: Axis{Unit: " ms"},
			Marks: []Mark{Heatmap{
				Name: "p95",
				X:    Categories{"Night", "Morning", "<i>Noon</i> & after", "Evening", "Night", "Morning", "<i>Noon</i> & after", "Evening", "Night", "Morning", "Evening"},
				Rows: Categories{"Mon", "Mon", "Mon", "Mon", "Tue", "Tue", "Tue", "Tue", "Weekend", "Weekend", "Weekend"},
				Y:    []float64{12, 48, 95, 60, 18, 52, nan, 85, 0, -2, 31}, Thresholds: []float64{10, 20, 40, 60, 80, 90}, ShowValues: true,
			}},
		}
	}},
	// The week of hours of the gallery: every step chosen by the library,
	// one row's name wrapped, and column labels thinned for want of room.
	{"heatmap_week", true, func() *Chart {
		c := weekOfHours()
		c.ID, c.Width, c.X.WrapLabels = "week-heatmap", 400, true
		m := c.Marks[0].(Heatmap)
		for i, r := range m.Rows {
			if r == "Sun" {
				m.Rows[i] = "Sunday, a day of maintenance"
			}
		}
		return c
	}},
	{"heatmap_empty", false, func() *Chart {
		return &Chart{ID: "heatmap-empty", Title: "Nothing yet", Width: 320, Marks: []Mark{Heatmap{Name: "p95"}}}
	}},
	{"heatmap_nodata", false, func() *Chart {
		return &Chart{ID: "heatmap-nodata", Title: "No values", Width: 320, Marks: []Mark{Heatmap{Name: "p95", X: Categories{"a", "b"}, Rows: Categories{"r", "r"}, Y: []float64{nan, nan}}}}
	}},
	// Two outlines over six spokes, one of them broken by a missing value.
	{"radar", true, func() *Chart {
		return &Chart{
			ID: "cars-radar", Title: "Two model years, scored", Animate: true, X: Axis{Label: "Aspect"}, Y: Axis{Domain: [2]float64{0, 100}},
			Marks: []Mark{
				Radar{Name: "2025", X: aspects, Y: []float64{80, 55, 72, 90, 60, 45}},
				Radar{Name: "2026", X: aspects, Y: []float64{65, 70, 88, nan, 82, 75}},
			},
		}
	}},
	// Washes, a value past the rim and one below the center, a center that
	// is not 0, names on two lines and names that are cut, and markup in all.
	{"radar_fill", true, func() *Chart {
		return &Chart{
			ID: "fill-radar", Title: "Survey <answers>", Width: 340, Height: 300, X: Axis{WrapLabels: true},
			Y: Axis{Domain: [2]float64{1, 5}, Unit: " pts", Ticks: 4},
			Marks: []Mark{
				Radar{Name: "Us & co", X: Categories{"Onboarding, first contact", "Docs", "Reliability under load", "Price <per seat>", "Supportivenesslessness"}, Y: []float64{4, 3.5, 6, 2, 0}, Fill: true, Class: "us"},
				&Radar{X: Categories{"Docs", "Price <per seat>", "Onboarding, first contact", "Reliability under load", "Supportivenesslessness"}, Y: []float64{1, 5, 2.5, 3, 4}, Fill: true, Slot: 5},
			},
		}
	}},
	{"radar_empty", false, func() *Chart {
		return &Chart{ID: "radar-empty", Title: "Nothing yet", Width: 320, Height: 240, Marks: []Mark{Radar{Name: "2026", X: aspects, Y: []float64{nan, nan, nan, nan, nan, nan}}}}
	}},
	// Two series of people, ten to an icon: values that round up and down,
	// one too small for an icon and one missing.
	{"units", true, func() *Chart {
		return &Chart{
			ID: "staff-units", Title: "Staff by team", Animate: true, X: Axis{Label: "Team"}, Y: Axis{Unit: " people"},
			Marks: []Mark{
				Units{Name: "Women", X: Categories{"Engineering", "Design", "Operations & <support>"}, Y: []float64{187, 52, 35}, Per: 10, Icon: IconPerson},
				Units{Name: "Men", X: Categories{"Engineering", "Design", "Operations & <support>"}, Y: []float64{214, 3, nan}, Per: 10, Icon: IconPerson},
			},
		}
	}},
	// Counts that one icon each would not fit, so that each stands for more
	// than was asked.
	{"units_raised", true, func() *Chart {
		return &Chart{
			ID: "raised-units", Title: "Seats sold", Width: 320,
			Marks: []Mark{&Units{Name: "Seats", X: teams, Y: []float64{1840, 960, 0}, Icon: IconSquare, Slot: 3}},
		}
	}},
	{"units_empty", false, func() *Chart {
		return &Chart{ID: "units-empty", Title: "Nothing yet", Width: 320, Marks: []Mark{Units{Name: "Seats", X: teams[:2], Y: []float64{nan, -1}}}}
	}},
	{"rink_empty", false, func() *Chart {
		// The same rink before the first event: NoEmptyText leaves out
		// the "No data" message, so the page shows an empty rink; the
		// description still says "No data.".
		return &Chart{
			ID: "events", Title: "Events, attacking half", Width: 480, Height: 240,
			EqualScale: true, NoEmptyText: true,
			X: Axis{Domain: [2]float64{0, 100}, Unit: " ft", Hide: true, NoLine: true},
			Y: Axis{Domain: [2]float64{-42.5, 42.5}, Unit: " ft", Hide: true, NoGrid: true},
			Marks: []Mark{
				Shape{Figures: []Figure{
					ShapeRect(0, -42.5, 100, 42.5, 28), ShapeLine(25, -42.5, 25, 42.5), ShapeLine(89, -40, 89, 40),
					ShapeCircle(69, 22, 15), ShapeCircle(69, -22, 15),
				}},
				Dot{Name: "Home", X: Floats{}, Y: []float64{}},
			},
		}
	}},
}

// ohlcWalk returns n deterministic candles: a random walk in steps of a
// quarter from start, with seed choosing the walk, its highs and lows
// beyond the open and close. It uses integer arithmetic only, so every
// platform makes the same prices.
func ohlcWalk(n int, seed uint32, start float64) (o, h, l, c []float64) {
	r := seed
	next := func(k uint32) float64 {
		r = r*1664525 + 1013904223
		return float64(r >> 16 % k)
	}
	price := start
	for range n {
		open := price
		price += (next(17) - 8) / 4
		hi := math.Max(open, price) + next(7)/4
		lo := math.Min(open, price) - next(7)/4
		o, h, l, c = append(o, open), append(h, hi), append(l, lo), append(c, price)
	}
	return o, h, l, c
}

// movingAverage returns the trailing k-point mean of v, NaN until k
// values have been seen or where any of them is NaN.
func movingAverage(v []float64, k int) []float64 {
	out := make([]float64, len(v))
	for i := range v {
		out[i] = nan
		if i+1 < k {
			continue
		}
		sum := 0.0
		for _, x := range v[i+1-k : i+1] {
			sum += x
		}
		out[i] = sum / float64(k)
	}
	return out
}

func TestGolden(t *testing.T) {
	for _, tc := range goldenCases {
		t.Run(tc.name, func(t *testing.T) {
			got := mustRender(t, tc.chart())
			checkSVG(t, got)
			compareGolden(t, filepath.Join("testdata", tc.name+".svg"), got)
		})
	}
}

// TestGoldenPreview renders standalone copies of some golden charts, for
// opening directly in a browser.
func TestGoldenPreview(t *testing.T) {
	for _, tc := range goldenCases {
		if !tc.preview {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			c := tc.chart()
			c.Standalone = true
			got := mustRender(t, c)
			checkSVG(t, got)
			compareGolden(t, filepath.Join("testdata", "preview", tc.name+".svg"), got)
		})
	}
}

func compareGolden(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test -run Golden -update to create it)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from the golden file; run go test -run Golden -update and review the diff\ngot:\n%s", path, got)
	}
}

// TestGoldenFilesWellFormed parses every SVG in testdata with
// encoding/xml, and fails on any file that no golden case writes (one
// left over from a renamed or removed case), so testdata always matches
// the cases. Delete such files rather than keeping them.
func TestGoldenFilesWellFormed(t *testing.T) {
	want := map[string]bool{}
	for _, tc := range goldenCases {
		want[filepath.Join("testdata", tc.name+".svg")] = true
		if tc.preview {
			want[filepath.Join("testdata", "preview", tc.name+".svg")] = true
		}
	}
	for _, pattern := range []string{"testdata/*.svg", "testdata/preview/*.svg"} {
		files, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if !want[filepath.Clean(f)] {
				t.Errorf("%s matches no golden case; delete it or add the case", f)
			}
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := parseSVG(b); err != nil {
				t.Errorf("%s: %v", f, err)
			}
		}
	}
}
