// The gallery's contents: which funcs of charts.go appear, in what order,
// under which heading, and what to look at in each. build renders every
// entry once and pairs it with its source.
package main

import (
	"fmt"
	"html/template"
	"math"
	"strconv"
	"strings"

	"github.com/ironystock/hyperplot/plot"
)

// entry is one card. Exactly one of Chart and Sparks is set.
type entry struct {
	Title     string
	Note      string // what to look at, one or two sentences
	Chart     func() *plot.Chart
	Sparks    func() []plot.Sparkline
	OpenTable bool // show the data table unfolded
}

// section is a group of cards with a heading.
type section struct {
	ID, Title string
	Entries   []entry
}

// sections is the gallery, in page order. It is a slice, not a map, so the
// page is the same bytes on every run.
var sections = []section{
	{
		ID:    "lines",
		Title: "Lines",
		Entries: []entry{
			{
				Title: "Direct labels",
				Chart: lineDirectLabels,
				Note:  "Two to four lines get their names at their last points. Hover or focus the chart and use the arrow keys to read the values.",
			},
			{
				Title: "Legend only",
				Chart: lineLegendOnly,
				Note:  "Five series: past four, the legend names the lines. Colors come from eight fixed slots, in mark order.",
			},
			{
				Title: "Gaps",
				Chart: lineGaps,
				Note:  "Missing readings break the line. The reading between the two gaps stands alone; every reading has a dot.",
			},
			{
				Title: "Curves",
				Chart: lineCurves,
				Note:  "Linear, monotone and step interpolation of the same readings.",
			},
			{
				Title: "Log scale",
				Chart: lineLog,
				Note:  "The percentiles span three decades: on a log y axis each keeps its shape. The p50 reading of 0 has no place there, so it is missing and counted in the description.",
			},
			{
				Title: "Categorical x",
				Chart: lineCategorical,
				Note:  "Months as categories. The 2026 line stops where its data does.",
			},
			{
				Title: "Numeric x",
				Chart: lineLinearX,
				Note:  "A linear x axis, labeled under its right end.",
			},
		},
	},
	{
		ID:    "areas",
		Title: "Areas",
		Entries: []entry{
			{
				Title: "Area",
				Chart: areaSingle,
				Note:  "A light wash under a 2 px line. The y axis starts at zero.",
			},
			{
				Title: "Stacked areas",
				Chart: areaStacked,
				Note:  "Each tier stacks on the ones before it; the top edge is the total.",
			},
			{
				Title: "Band across zero",
				Chart: areaBand,
				Note:  "A min–max band (Area.Base) that dips below zero, with the mean drawn over it.",
			},
		},
	},
	{
		ID:    "bars",
		Title: "Bars",
		Entries: []entry{
			{
				Title: "Bars",
				Chart: barsSingle,
				Note:  "One series of categories. Each bar has a native tooltip, even without JavaScript.",
			},
			{
				Title: "Grouped bars",
				Chart: barsGrouped,
				Note:  "Three series side by side in each category.",
			},
			{
				Title: "Grouped bars with negatives",
				Chart: barsGroupedNegative,
				Note:  "Negative bars hang from the zero baseline with their rounded end down.",
			},
			{
				Title: "Stacked bars with negatives",
				Chart: barsStackedNegative,
				Note:  "Positive values stack up from zero and negative values down.",
			},
			{
				Title: "Gains and losses",
				Chart: barsSigned,
				Note:  "One series above and below zero needs no mark of its own. The side of the line and the sign say which is which; one series keeps one color.",
			},
		},
	},
	{
		ID:    "horizontal-charts",
		Title: "Horizontal charts",
		Entries: []entry{
			{
				Title: "Horizontal bars",
				Chart: barsHorizontal,
				Note:  "Long names stand beside the bars instead of under them. Hover anywhere in a row, or step through the rows with the arrow keys, to read every series in it.",
			},
			{
				Title: "Horizontal boxes",
				Chart: boxesHorizontal,
				Note:  "The same Box mark on its side. The objective is a RuleY: Y holds the values, wherever they are drawn.",
			},
			{
				Title: "Dot plot",
				Chart: dotsHorizontal,
				Note:  "One row per endpoint on a log scale, with room for as many rows as there are: without a Height, the chart is as tall as they need.",
			},
		},
	},
	{
		ID:    "histograms", // not "histogram": that is a chart's id
		Title: "Histogram",
		Entries: []entry{
			{
				Title: "A distribution",
				Chart: histogram,
				Note:  "BinEdges and BinCounts turn 1,000 raw latencies into even intervals and their counts. The tooltip and the table name an interval by its range, and the pointer reads the interval it is over, bar or not.",
			},
			{
				Title: "Counts per time bucket",
				Chart: timeBuckets,
				Note:  "The same mark on a time axis, stacked. Unlike bars over categories it can slide in a live window and be brushed.",
			},
		},
	},
	{
		ID:    "waterfalls", // not "waterfall": that is a chart's id
		Title: "Waterfall",
		Entries: []entry{
			{
				Title: "Cash flow",
				Chart: waterfall,
				Note:  "Hollow rises, filled falls and neutral totals, joined by thin links at the running total. Grants is skipped (NaN): the tooltip and the table show no data there, and the total carries over.",
			},
		},
	},
	{
		ID:    "box-plots", // not "box-plot": that is a chart's id
		Title: "Box plot",
		Entries: []entry{
			{
				Title: "Latency by region",
				Chart: boxPlot,
				Note:  "Box computes the quartiles and Tukey's whiskers from 200 raw samples a region, and draws each request beyond them as an outlier. Hover a box for the five numbers, the outliers and the count; the table gives each its own column.",
			},
		},
	},
	{
		ID:    "candlesticks", // not "candlestick": that is a chart's id
		Title: "Candlestick",
		Entries: []entry{
			{
				Title: "Daily prices with an average",
				Chart: candlestick,
				Note:  "Hollow candles closed up and filled ones down, so direction reads without color. The five-day average is a plain Line on the same time axis: one crosshair reads the candle's open, high, low, close and change, and the average.",
			},
		},
	},
	{
		ID:    "pies", // not "pie": that is a chart's id
		Title: "Pie and donut",
		Entries: []entry{
			{
				Title: "Parts of a whole",
				Chart: pie,
				Note:  "Every slice carries its name and share. Hover a slice, or focus the chart and use the arrow keys: the slice is outlined, and the tooltip gives its size and share. The table adds the total.",
			},
			{
				Title: "Donut with the rest folded",
				Chart: donut,
				Note:  "Nine sources, six slices: Fold sums the smallest into Other, drawn last in neutral ink. Six is the most a pie takes, since more colors around a ring cannot be told apart; for more parts, use bars.",
			},
		},
	},
	{
		ID:    "funnels", // not "funnel": that is a chart's id
		Title: "Funnel",
		Entries: []entry{
			{
				Title: "Signups",
				Chart: funnel,
				Note:  "Each stage is a bar as wide as its value, with its conversion from the stage before. The tooltip and the table add the share of the first stage.",
			},
		},
	},
	{
		ID:    "treemaps",
		Title: "Treemap",
		Entries: []entry{
			{
				Title: "Many parts of a whole",
				Chart: treemap,
				Note:  "Each tile is as large as its share. They are laid out in the order given; largest first gives the squarest tiles. Names that don't fit are cut or left out, and the tooltip and the table give them in full.",
			},
			{
				Title: "Leaves in groups",
				Chart: treemapGroups,
				Note:  "One Treemap per group. The tooltip and the table give each leaf's share of the whole and of its group. A select sends the leaf as hp-x and its group as hp-y, so two leaves called Other are told apart.",
			},
		},
	},
	{
		ID:    "bullets",
		Title: "Bullet and gauge",
		Entries: []entry{
			{
				Title: "Values against targets",
				Chart: bullet,
				Note:  "A thin bar for each value, a line at its target, and the ranges behind them. The tooltip and the table name the range, so nobody has to tell the shades apart. South has a target and no value yet.",
			},
			{
				Title: "One value on its scale",
				Chart: gauge,
				Note:  "The value and the name of its range stand in the arc. A gauge shows one number; for several, or in little room, use a bullet chart.",
			},
		},
	},
	{
		ID:    "heatmaps",
		Title: "Heatmap",
		Entries: []entry{
			{
				Title: "Two categories",
				Chart: heatmap,
				Note:  "One cell per pair, colored in steps; the legend gives each step's range. The arrow keys move in all four directions, and the table is a grid of the same rows and columns. A select sends the column as hp-x and the row as hp-y.",
			},
			{
				Title: "Values in the cells",
				Chart: heatmapValues,
				Note:  "ShowValues prints each value where all of them fit. A cell without data is hollow with a slash, so it is not taken for a low value. Thresholds sets the steps, which a live chart should do, so that a color keeps its meaning.",
			},
		},
	},
	{
		ID:    "radars",
		Title: "Radar",
		Entries: []entry{
			{
				Title: "Two outlines",
				Chart: radar,
				Note:  "One closed outline per series over shared spokes, all on one scale. Point near a spoke to read every series on it. The rim is fixed at 100; a missing value breaks the outline. To compare values, use bars.",
			},
			{
				Title: "One filled outline",
				Chart: radarFilled,
				Note:  "Fill washes the inside. It is off by default, since an area exaggerates differences and one wash hides another.",
			},
		},
	},
	{
		ID:    "unit-charts",
		Title: "Units",
		Entries: []entry{
			{
				Title: "One icon each",
				Chart: units,
				Note:  "Small counts as rows of icons, in lines of tens. Two series share a row: 37 of 52 seats in Car 1 are taken.",
			},
			{
				Title: "One icon for ten",
				Chart: unitsPeople,
				Note:  "With Per an icon stands for more, and the legend says how much. Values are drawn as the nearest whole number of icons; the tooltip and the table give them exactly. For large counts, use bars.",
			},
		},
	},
	{
		ID:    "comparisons",
		Title: "Dumbbell, slope and diverging bars",
		Entries: []entry{
			{
				Title: "Before and after",
				Chart: dumbbell,
				Note:  "A dot per year and a line between them. Each year has a shape of its own, so the direction of a change never rests on color, and the newer value names the change. Austin was not surveyed in 2020, and Boise did not move: neither of its dots covers the other.",
			},
			{
				Title: "Slope chart",
				Chart: slope,
				Note:  "Lines over two categories, with Points and EndLabels: the name and the value stand at both ends. Labels that would collide are moved apart, with a thin line back to their point, never dropped.",
			},
			{
				Title: "Answers on both sides of a line",
				Chart: diverging,
				Note:  "One Diverging per level, from the most negative to the most positive; the neutral one is centered on the line, in neutral ink. Values and tick labels are magnitudes on both sides.",
			},
		},
	},
	{
		ID:    "scatter-plots", // not "scatter": that is a chart's id, and ids share one page
		Title: "Scatter",
		Entries: []entry{
			{
				Title: "Scatter",
				Chart: scatter,
				Note:  "Two series of dots on numeric axes.",
			},
			{
				Title: "Labeled points",
				Chart: scatterLabels,
				Note:  "Labels go where they fit. In the crowd at the lower right there is no room for \"catalog\", so it is only in the tooltip and the table.",
			},
			{
				Title: "Symbols",
				Chart: scatterSymbols,
				Note:  "One series whose points differ by form: a failed build is an x, a canceled one a square. Every symbol has the area of the circle, though the ring around it cuts into every one but the x, which looks a little heavier. The tooltip's key is drawn as the point's symbol. The legend does not explain single points' symbols, so say on the page what they mean, as this note does.",
			},
			{
				Title: "Log scales",
				Chart: scatterLog,
				Note:  "Both axes on a log scale, where a power law is a straight line. Hover, the arrow keys and select work as on any scatter plot; a log x axis is not brushed or slid.",
			},
			{
				Title: "Bubbles",
				Chart: bubbles,
				Note:  "Each bubble's area is a service's traffic: four times the requests, twice the radius. The tooltip, the table and the description read the size as its own part, \"Requests 48K/min\", and labels keep clear of the bubbles.",
			},
			{
				Title: "Bubbles and plain dots",
				Chart: bubblesAndDots,
				Note:  "Sized and plain dots share one chart. The incidents still being assessed have no size, so they are plain dots in a series of their own, and their size cells in the table are empty.",
			},
		},
	},
	{
		ID:    "binned-cells",
		Title: "Binned cells",
		Entries: []entry{
			{
				Title: "Heat cells on a plan",
				Chart: roomHeat,
				Note:  "Minutes spent in each 2 m square of a room, in five steps of the ramp; the empty squares are not drawn. The walls and the table are drawn over the opaque cells (Shape.Over). Hover a square for its ranges and its minutes: a cell has no color key, since the ramp says how hot it is.",
			},
		},
	},
	{
		ID:    "annotations",
		Title: "Rules, shapes, domains and formats",
		Entries: []entry{
			{
				Title: "Thresholds",
				Chart: rules,
				Note:  "Reference lines with labels. They take no color and stay out of the legend.",
			},
			{
				Title: "Deploys",
				Chart: deploys,
				Note:  "Vertical rules at three instants, labeled at the top of the plot. The last rule is near the right edge, so its label sits to its left.",
			},
			{
				Title: "Shaded ranges",
				Chart: maintenance,
				Note:  "Each range is shaded across the plot's height. The backup and the upgrade overlap, so the shading is darker where they meet.",
			},
			{
				Title: "Target band",
				Chart: targetZone,
				Note:  "A shaded y range, labeled at its right end like a rule. The readings outside it stand out.",
			},
			{
				Title: "Fixed domains",
				Chart: fixedDomains,
				Note:  "Y is fixed at 0–100% and x at the whole day, while the data stops at 2 PM.",
			},
			{
				Title: "Your own formats",
				Chart: customFormats,
				Note:  "A 24-hour clock on the axis and in the tooltip, and values in thousands.",
			},
			{
				Title: "Shapes at equal scale",
				Chart: floorPlan,
				Note:  "Walls, a table, a door's swing and a rug drawn in meters under the sensors. EqualScale gives a meter the same length across and up, so the table stays round: the plot narrows and centers. Shapes take no color, legend entry or tooltip.",
			},
		},
	},
	{
		ID:    "layout-controls",
		Title: "Type sizes, square bars, floor bands",
		Entries: []entry{
			{
				Title: "A game's shots",
				Chart: gameShots,
				Note:  "Ticks, axis titles, rule labels and the legend at 15–16 px on a base of 12; the margins grow to fit them. No names at the line ends: the legend has them. The short bands along the floor are power plays.",
			},
			{
				Title: "Square bars",
				Chart: periodShots,
				Note:  "The same game by period, with square corners where bars are rounded by default.",
			},
		},
	},
	{
		ID:    "edge-cases",
		Title: "Long text, no data, untrusted text",
		Entries: []entry{
			{
				Title: "Long names",
				Chart: longNames,
				Note:  "The title, the legend and the category labels are cut with an ellipsis. Hover a bar for the full text.",
			},
			{
				Title: "No data",
				Chart: empty,
				Note:  "An empty series still renders a chart, with \"No data\" where the plot would be.",
			},
			{
				Title: "Untrusted text",
				Chart: untrustedText,
				Note:  "Markup in names and categories is escaped and shown as text.",
			},
		},
	},
	{
		ID:    "compact",
		Title: "Sparklines and tables",
		Entries: []entry{
			{
				Title:  "Sparklines",
				Sparks: sparklines,
				Note:   "Axis-free lines for tiles and table rows. A screen reader hears the label, the first, lowest, highest and last values.",
			},
			{
				Title:     "Data table",
				Chart:     dataTable,
				OpenTable: true,
				Note:      "Chart.Table is the chart as an accessible HTML table. Every card has one under \"View as table\"; here it is open.",
			},
		},
	},
}

// gallery is everything the page shows, rendered once.
type gallery struct {
	Sections []sectionView
	Helpers  template.HTML // the declarations of charts.go that are not cards, highlighted
}

type sectionView struct {
	ID, Title string
	Cards     []card
}

// card is one rendered entry.
type card struct {
	Anchor      string // the card's id: "ex-" plus the chart id
	Title, Note string
	Func        string        // the func in charts.go that made the chart
	Source      string        // that func's source text
	Code        template.HTML // Source, highlighted
	SVG         template.HTML
	Table       template.HTML
	TableOpen   bool
	Sparks      []sparkRow
}

// sparkRow is one sparkline with its label and latest value.
type sparkRow struct {
	Label, Last string
	SVG         template.HTML
}

// build renders every entry and looks up its source in src (charts.go).
func build(sections []section, src []byte) (*gallery, error) {
	decls, err := parseDecls(src)
	if err != nil {
		return nil, fmt.Errorf("parse charts.go: %w", err)
	}
	source := make(map[string]string, len(decls))
	for _, d := range decls {
		if d.Name != "" {
			source[d.Name] = d.Code
		}
	}

	g := &gallery{}
	shown := map[string]bool{}
	for _, sec := range sections {
		view := sectionView{ID: sec.ID, Title: sec.Title}
		for _, e := range sec.Entries {
			c, err := render(e)
			if err != nil {
				return nil, err
			}
			code, ok := source[c.Func]
			if !ok {
				return nil, fmt.Errorf("%s: not declared in charts.go", c.Func)
			}
			c.Source, c.Code = code, highlight(code)
			shown[c.Func] = true
			view.Cards = append(view.Cards, c)
		}
		g.Sections = append(g.Sections, view)
	}

	// The rest of charts.go (the data helpers) goes at the end of the page,
	// so every name a card calls can be looked up.
	var rest []string
	for _, d := range decls {
		if !shown[d.Name] {
			rest = append(rest, d.Code)
		}
	}
	g.Helpers = highlight(strings.Join(rest, "\n\n"))
	return g, nil
}

// render calls an entry's func and renders what it returns.
func render(e entry) (card, error) {
	c := card{Title: e.Title, Note: e.Note, TableOpen: e.OpenTable}
	if e.Sparks != nil {
		c.Func = funcName(e.Sparks)
		c.Anchor = "ex-" + kebab(c.Func)
		for _, s := range e.Sparks() {
			svg, err := s.HTML()
			if err != nil {
				return card{}, fmt.Errorf("%s: %w", c.Func, err)
			}
			c.Sparks = append(c.Sparks, sparkRow{Label: s.Label, Last: last(s.Values) + s.Unit, SVG: svg})
		}
		return c, nil
	}
	c.Func = funcName(e.Chart)
	chart := e.Chart()
	c.Anchor = "ex-" + chart.ID
	var err error
	if c.SVG, err = chart.HTML(); err != nil {
		return card{}, fmt.Errorf("%s: %w", c.Func, err)
	}
	if c.Table, err = chart.Table(); err != nil {
		return card{}, fmt.Errorf("%s: %w", c.Func, err)
	}
	return c, nil
}

// last formats the last finite value, or "–" when there is none.
func last(vs []float64) string {
	for i := len(vs) - 1; i >= 0; i-- {
		if !math.IsNaN(vs[i]) && !math.IsInf(vs[i], 0) {
			return strconv.FormatFloat(vs[i], 'f', -1, 64)
		}
	}
	return "–"
}
