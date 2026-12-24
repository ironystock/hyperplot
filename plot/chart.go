// Package plot renders charts as server-side SVG, designed to be kept
// live by htmx. With its hx and client packages it is the reference server
// of the hx-plot wire spec (spec/spec.md, spec version 1, Level 3), the
// contract between any server and the hx-plot htmx 4 extension (npm
// htmx-ext-plot).
//
// A [Chart] is plain data: a size, two axes and a list of marks ([Line],
// [Area], [Bar], [Bins] (a histogram), [Dot] (with Size, a bubble chart),
// [Waterfall], [Box] and [Candle], [Dumbbell]s or [Diverging]s with their
// own kind alone, a [Bullet], or a [Pie], a [Funnel], a
// [Gauge] or a [Heatmap] alone, or [Treemap]s, [Radar]s or [Units] alone,
// and the annotations [RuleY], [RuleX], [SpanX], [SpanY] and [Shape]).
// [Chart.Render] turns it into a self-describing, accessible SVG element
// whose output is deterministic, so the same data always yields the same
// bytes. That makes charts cheap to cache, hash (for htmx's hx-ptag) and
// morph in place (with htmx's innerMorph swap), where stable element ids
// let CSS transitions animate each update.
//
// The SVG carries presentation attributes in terms of currentColor, so it
// is legible with no stylesheet at all. Serve [Stylesheet] (or a custom
// [Theme]'s CSS) to get the full palette, dark mode and tooltip styles.
// [Chart.Table] gives the same data as an accessible HTML table, and
// [Sparkline] draws compact, axis-free charts for stat tiles.
//
// Related packages: hx holds the htmx 4 server helpers (content tags,
// server-sent event streams, multi-target partials, client-reported sizes
// and the select and brush gestures), client embeds the optional browser
// extension, hx-plot.js, which adds tooltips, a crosshair, keyboard
// reading, sliding windows, gestures and responsive re-rendering, and
// scale holds the scales, ticks and number formatting the renderer
// uses. Labels follow US conventions by default (a 12-hour clock,
// month-first dates); see [Axis] for overriding them.
//
// The package uses only the Go standard library.
package plot

import (
	"context"
	"errors"
	"html/template"
	"io"
	"time"
)

// Chart describes one chart. The zero value plus some marks is a valid
// chart: every field has a sensible default. Render does not modify the
// Chart or its slices, so a Chart can be rendered concurrently and
// repeatedly.
type Chart struct {
	// ID is the DOM id of the <svg> element and the prefix of every id
	// inside it (its <title>, <desc> and clip path, which aria-labelledby,
	// aria-describedby and clip-path refer to). It must be unique on the page, and live
	// updates need it to be stable. It may contain only ASCII letters,
	// digits, '-', '_', ':' and '.'.
	//
	// The default is "hp-" plus a 16-digit hash (SHA-256) of the Title,
	// Description, axis labels, and the kind and name of every series:
	// stable while the data changes, and different for charts that differ
	// in any of these. Set ID explicitly for every chart you update live,
	// and whenever two charts on a page could agree on all of these
	// (untitled charts of unnamed series, or the same chart rendered for
	// two filters), because charts with equal ids would share each other's
	// accessible name and clip path. In particular, set it whenever those
	// inputs can come from users: someone who can name a series or title
	// a chart can copy another chart's title and names, and so its id.
	ID string
	// Title is the chart's accessible name. It is drawn visibly only
	// when ShowTitle or Standalone is set.
	Title string
	// Description is the chart's accessible description. When empty, a
	// brief factual summary of the chart type, series and axis ranges is
	// generated.
	Description string
	// Width and Height are the size in pixels, 640 × 320 by default. Each
	// must be at least 50 and at most 32768. The default height of a chart
	// with Horizontal, and of a [Funnel], follows from its number of
	// categories instead: a row for each, as high as its bars at BarWidth
	// (or its dots) plus 8 px, and at least 24 px and what its label needs.
	// So does that of [Units], with room for two lines of icons in a row, and
	// for a legend once an icon stands for more than 1. Set Height to keep a
	// live chart's size as categories come and go, or its icons' meaning
	// changes.
	Width, Height float64
	// FontSize is the base font size in pixels, 12 by default, between 4
	// and 96. It sizes every kind of chart text that TypeSizes leaves at
	// zero; the visible title is 1.25 times it, rounded.
	FontSize float64
	// MinMargins sets the least distances, in pixels, from the edges of the
	// chart to its plot (the box data-hp-plot writes, inside the axis
	// labels); the layout uses larger ones where labels need them. Charts of
	// one size with the same margins line up, on a page or from one update
	// to the next; [Align] sets them for you. Each must be 0 to 16383. Two
	// that leave less than 1 px of plot between them shrink in proportion. A
	// [Pie], [Gauge] or [Radar] stays round: where it reaches past them it
	// shrinks, and moves to the middle of what they leave. A chart whose
	// height follows from its rows grows by them instead.
	MinMargins Margins
	// TypeSizes sets the font size of each kind of chart text; see
	// [TypeSizes]. The zero value draws all of them at FontSize.
	TypeSizes TypeSizes
	// X and Y configure the axes.
	X, Y Axis
	// Marks are the chart's layers, drawn in order.
	Marks []Mark
	// Stack stacks Bars and Bins (and Areas) instead of grouping (or
	// overlapping) them.
	Stack bool
	// Horizontal exchanges the places of the axes and not their roles: X
	// still holds the categories, which run down the left in order of
	// appearance, and Y the values, along the bottom. It suits long
	// category names and many categories. It draws [Bar], [Box], [Bullet],
	// [Diverging], [Dot] and [Dumbbell] over Categories; a [Funnel] and
	// [Units] are always horizontal. Any other mark, and x values of another
	// kind, are errors.
	//
	// The marks keep all their options, and Stack stacks to the left and
	// right of zero. A [RuleY] is a vertical line and a [SpanY] a vertical
	// band, labeled above the plot; a [RuleX] and a [SpanX] mark a category
	// and a run of categories, and SpanX.Height is the width of its band from
	// the plot's left edge. Labels too wide for the left margin, at most a
	// third of the chart, are cut, or split into two lines with
	// X.WrapLabels.
	//
	// The chart is read in hover mode "el": the pointer reads the category
	// whose row it is over, and the arrow keys step down the rows. A window
	// of categories does not slide, and there is nothing to brush.
	Horizontal bool
	// Legend controls the legend; see [LegendMode].
	Legend LegendMode
	// Animate adds the "hp-anim" class, so that the stylesheet's CSS
	// transitions animate the changes when htmx morphs in a new render.
	Animate bool
	// Class adds CSS classes to the root <svg>, after hyperplot's own
	// ("hp", then "hp-anim" when Animate is set), for a page's stylesheet
	// to target: for example, to show one of two renders of a chart at a
	// breakpoint, class="hp hp-anim narrow". It is a space-separated
	// list, normalized to single spaces; "" adds none. Each name must be
	// ASCII letters, digits, '-' and '_', starting with a letter, and at
	// most 64 bytes. The names "hp" and "hp-*", in any letter case, are
	// reserved for hyperplot (spec/spec.md §3.3, §9.1), so Render returns
	// an error for them, as it does for a mark's Class: name a narrow
	// twin "narrow", not "hp-n". The client extension reads
	// nothing from these classes, and the same classes go on the inline
	// and the Standalone root.
	Class string
	// ShowTitle draws Title as visible text at the top left.
	ShowTitle bool
	// Standalone makes a self-contained SVG file: it embeds the theme's
	// stylesheet, draws a background, adds a margin, and implies
	// ShowTitle. Use it for files and <img> tags, not for inline SVG in
	// a page that already loads the stylesheet.
	Standalone bool
	// Theme sets the colors embedded by Standalone. nil means
	// [DefaultTheme]. It has no effect on inline charts, which are
	// styled by the page's stylesheet.
	Theme *Theme
	// Location is the time zone for a time x axis. nil means UTC.
	Location *time.Location
	// BarWidth is the maximum bar thickness in pixels, 24 by default. The
	// bars of a [Bins] fill their intervals instead, and those of a [Bullet]
	// are a third of the ranges behind them, which are as thick as a bar.
	BarWidth float64
	// BarRadius is the corner radius of a [Bar]'s data end in pixels: 0
	// means the default, 4; a positive value, at most 96, sets it; and
	// any finite negative value, such as [SquareCorners], draws square
	// corners. NaN and ±Inf are errors. A bar's radius never exceeds half its thickness or its length.
	// Inner segments of stacked bars are always square. Bins, waterfalls,
	// boxes, candles, bullets and legend keys are not affected.
	BarRadius float64
	// DirectLabels controls the series names drawn at the last points of
	// lines and areas; see [DirectLabelMode].
	DirectLabels DirectLabelMode
	// Bubble sets the size scale shared by every [Dot] with Size; see
	// [BubbleScale]. It is ignored when no Dot has Size, so a live chart
	// may keep its scale while its data is empty.
	Bubble BubbleScale
	// EqualScale makes one x unit span as many pixels as one y unit, for
	// data in physical units such as a rink, a court or a floor plan,
	// where a circle must stay round. It is an equal-unit plot box, not a
	// map projection. It needs both X.Domain and Y.Domain set and Floats
	// x values (a chart whose marks have no x values yet, such as a shot
	// map before the first shot, is accepted too). After the usual
	// layout the plot shrinks along one axis, never grows, and is centered
	// in the space left: the margins around it widen, and the chart's
	// width and height stay as given. The plot never shrinks below 1 px
	// wide or high: where the equal size would be smaller (domains of very
	// different spans in a small chart), it stops at 1 px and the two
	// scales are left unequal.
	EqualScale bool
	// NoEmptyText leaves out the "No data" message (text.hp-label.hp-empty)
	// that a chart with no data draws at the plot's center, for charts
	// whose emptiness is a normal state that the page shows its own way,
	// such as a rink before the first event: the plot is drawn empty,
	// with its axes, annotations and shapes. The description still says
	// "No data." ("Empty chart." for a chart without marks), so
	// assistive technology still reads why the chart is empty, and the
	// data table has no rows, as always. false draws the message.
	NoEmptyText bool
	// KeyOrder sets the order in which the client's keyboard steps
	// through the points of a chart in hover mode "xy" (a chart of only
	// dots and cells): "" or "x" left to right, and bottom to top at equal
	// x; "y" bottom to top, by data y ascending; "y-desc" top to bottom,
	// such as the rows of a list drawn as a chart. Points at equal y go
	// left to right, then in metadata order. It is written to the hover
	// metadata as "ko" (spec/spec.md §3.5) for "y" and "y-desc" only. In
	// hover modes "x" and "band", whose keyboard steps through x values in
	// axis order, it has no effect. Any other value is an error.
	KeyOrder string
}

// BubbleScale configures the bubble scale shared by every [Dot] with Size:
// a bubble of size Max has radius Radius, and the area of every bubble is
// in proportion to its size, so its radius is Radius·sqrt(size/Max). A
// radius is at most a quarter of the plot's shorter side; the
// description counts the bubbles held to that limit. The zero value
// scales to the data with a 20 px largest bubble.
type BubbleScale struct {
	// Label names the size in tooltips, native titles, the data table and
	// the description: "Size" when empty.
	Label string
	// Unit is appended to each formatted size, as Axis.Unit is to y
	// values (shortened past 32 runes where it repeats per value).
	Unit string
	// Format formats a size. nil uses a compact format: about four
	// significant digits, with a K, M, B or T suffix from 1,000 ("200",
	// "1.25K", "4.8M"); the description writes its range of sizes in full
	// ("12 to 4,800"), as it writes the axis ranges.
	Format func(float64) string
	// Max is the size drawn at Radius. 0 uses the largest size drawn in
	// the chart, across every Dot; fix it for live charts, or every
	// bubble resizes when the largest one changes. Otherwise it must be
	// positive and finite.
	Max float64
	// Radius is the radius in px of a bubble of size Max: 20 when 0,
	// otherwise at least 1 and at most 1000.
	Radius float64
}

// TypeSizes sets the font size of each kind of chart text, in pixels.
// A zero field means Chart.FontSize. A non-zero field must be between 4
// and 96, as FontSize must. Every measurement of a kind of text (label
// widths, row heights, margins and collision tests) uses that kind's
// size, so a larger size makes room for itself. The visible title stays
// at 1.25 times FontSize and the "No data" message at FontSize.
type TypeSizes struct {
	// Tick sizes the tick labels on both axes (text.hp-tick).
	Tick float64
	// AxisLabel sizes the axis titles (hp-xlabel, hp-ylabel).
	AxisLabel float64
	// RuleLabel sizes the labels of RuleY, RuleX, SpanX and SpanY marks
	// (hp-rule-label).
	RuleLabel float64
	// DotLabel sizes the labels on data points and bars: Dot labels
	// (hp-dot-label) and a Waterfall's value labels.
	DotLabel float64
	// DirectLabel sizes the series names at line ends (hp-direct).
	DirectLabel float64
	// Legend sizes the legend labels (hp-legend-label).
	Legend float64
}

// SquareCorners draws bars with square corners when it is set as
// Chart.BarRadius (as any finite negative radius does).
const SquareCorners = -1

// DirectLabelMode controls whether a chart labels its series at their
// last points.
type DirectLabelMode int

const (
	// DirectLabelsAuto is the default: it labels two to four line and
	// area series at their last points, unless two labels would
	// collide, the chart has other kinds of series, or a last point
	// lies outside a fixed domain; then none are drawn.
	DirectLabelsAuto DirectLabelMode = iota
	// DirectLabelsHide never draws direct labels, and keeps no right
	// margin for them, so labels coming and going never move the plot's
	// right edge. End dots are still drawn,
	// and the legend's rules are unchanged: [LegendAuto] already names
	// two or more series.
	DirectLabelsHide
)

// Axis configures one axis of a [Chart].
type Axis struct {
	// Label is the axis title. The Y label is drawn horizontally above
	// the plot at the top left; the X label is drawn under the right end
	// of the plot.
	Label string
	// Unit is appended to values in tooltips, the data table and the
	// description, such as " ms" or "%". It is not added to tick labels.
	// Where it repeats once per value it is shortened with an ellipsis
	// past 32 runes, so a long unit cannot multiply the output size; the
	// description carries it whole.
	Unit string
	// Ticks is the approximate number of ticks. 0 picks a count from the
	// axis length: one per 50px on Y and one per 90px on X.
	Ticks int
	// Format formats numeric ticks and values. nil uses a format chosen
	// from the ticks for tick labels and a precise, compact format for
	// values.
	Format func(float64) string
	// TimeFormat formats time tick labels. nil uses multi-scale labels
	// from [github.com/ironystock/hyperplot/scale.Time.TickFormatFor]
	// ("Mar 3", "6 AM", "12 PM", …), which follow US conventions: a
	// 12-hour clock and month-first dates. It affects ticks only; set
	// TimeValueFormat too for 24-hour or other locale-specific labels
	// throughout the chart.
	TimeFormat func(time.Time) string
	// TimeValueFormat formats a time in full, where it is read out of
	// context: tooltip headings, data table rows and the description.
	// It should label distinct data times differently, including the two
	// instants of a wall time that the Location shows twice when its
	// clocks go back. nil uses
	// [github.com/ironystock/hyperplot/scale.Time.FormatterFor], US
	// style at the precision the ticks and data need
	// ("Mar 3, 2026 2:05 PM"), which adds the zone to such repeated wall
	// times ("Nov 1, 2026 1:30 AM EDT", "Nov 1, 2026 1:30 AM EST").
	TimeValueFormat func(time.Time) string
	// Categories fixes the categories of a band axis and their order,
	// first to last, in place of the order in which the marks first have
	// them. Values in categories that are not listed are not drawn and have
	// no row, and do not count toward the Y domain; a listed category
	// without a value keeps its place on the axis, and among bars and other
	// marks read by category its row, with "–". List every weekday, say, so
	// that a day without data stays, or give several charts one list, as
	// [Align] does. Each may be listed once.
	//
	// It applies to X, and so to the rows of a chart with Horizontal, the
	// columns of a [Heatmap], the spokes of a [Radar] and the rows of
	// [Units]. A [Waterfall] and a [Funnel], whose steps follow from one
	// another, need all of theirs listed, in their order. Marks over [Times]
	// or [Floats] are an error, as is Log. A [Pie], a [Treemap] and a
	// [Gauge] have no such axis and ignore it, as Y does.
	Categories Categories
	// CategoryFormat returns the tick label drawn for a category on a
	// band axis, such as "Bkhd" for "Backhand" on a narrow chart; ""
	// draws no label for that band. It affects tick labels only: ids,
	// row keys, tooltips, titles, the data table and the description
	// keep the full category. Labels it returns are truncated or thinned
	// as categories are, and two categories may share one. It is called
	// at most once per category on each render, in category order, and
	// renders may run concurrently, so it must be pure and safe for
	// concurrent use. It applies to an X band axis only, and does
	// nothing with Hide set. nil labels each band with its category.
	CategoryFormat func(string) string
	// KeepTick reports whether the tick label of a category must
	// survive thinning on a band axis, such as the "End P2" bands
	// among the goals of a game. It is passed the category itself, not
	// the label CategoryFormat returns. When the labels collide and some
	// must be dropped, labels it keeps are dropped only where they
	// collide with each other, and then the later wins: going from the
	// last kept label to the first, each is drawn if it clears the last
	// one drawn by the usual gap. So the last kept label is always drawn,
	// and so is every kept label that collides with no other kept label
	// ("OT" wins over "P3" just before it, and "P1" and "P2" still show).
	// The other labels are thinned between the drawn kept labels, each
	// clear of its neighbors by the usual gap; labels that fit are all
	// drawn, as with nil. It is called at most once per category on each
	// render, so it must be pure and safe for concurrent use. It applies
	// to an X band axis only, and does nothing with Hide set.
	KeepTick func(string) bool
	// WrapLabels lets band tick labels that do not fit take two lines,
	// for narrow charts with long categories. When the labels collide
	// whole, a label wider than its band step (less the label gap)
	// splits once into two lines, after a space (dropped) or an en dash
	// "–" (kept), at the break that makes the wider line shortest, as
	// "10–" over "20 ft"; a label without either stays on one line. If
	// labels still collide, every second band's label moves to a second
	// row below the first (staggering), on one line and whole up to the
	// usual 160 px label cap, so that
	// one long label staggers the whole axis rather than losing
	// characters. Only when neither fits are labels truncated to their
	// step (where that leaves at least 40 px), or as a last resort
	// (wrapped where they were too wide) thinned, as without it. The
	// labels it wraps are those CategoryFormat returns, and KeepTick
	// still picks the labels that survive that thinning. The second
	// row's room (the tick size plus 2 px) is kept whenever it is set,
	// even when nothing wraps, so the plot is that much shorter but does
	// not move as the data changes. It applies to an X band axis only,
	// and does nothing on Y, on time and numeric axes, or with Hide set.
	WrapLabels bool
	// Domain fixes a numeric domain instead of fitting the data. It is
	// used when Domain[0] != Domain[1]; both must then be finite and
	// within ±1e300, the largest magnitude hyperplot plots (a number that
	// [github.com/ironystock/hyperplot/hx.Brush.Floats] accepts can lie
	// beyond it).
	Domain [2]float64
	// TimeDomain fixes a time domain. It is used when both ends are
	// non-zero; both must then fall in years 1 to 9999 in UTC. Two equal
	// ends show that time with a second on each side.
	TimeDomain [2]time.Time
	// Zero always includes 0 in a numeric domain. Charts with bars, bins
	// or areas always include 0 on Y. It cannot be combined with Log.
	Zero bool
	// Log draws the axis on a base-10 logarithmic scale, where equal
	// ratios span equal distances, for heavy-tailed data such as latency
	// percentiles. Values at or below zero cannot be placed: they are
	// missing, as NaN is, and the generated description says how many
	// were left out. A fixed Domain must be positive; an automatic one is
	// rounded outward to 1, 2 or 5 times a power of ten, and is never
	// less than wide enough to read.
	//
	// On Y it takes [Line], [Dot] (with or without Size), [Dumbbell], [Box]
	// (its statistics are those of the samples above zero) and [Candle].
	// [Bar], [Bullet], [Bins], [Diverging], [Area] and [Waterfall] need a linear Y axis, since a
	// log axis has no zero to draw them from. On X it needs [Floats], and
	// takes Line, Area and Dot. A [Funnel] and a [Radar] need a linear Y
	// axis too. [Cells], [Shape], Zero and
	// Chart.EqualScale need linear axes. All of these are errors. A
	// [RuleY] or [RuleX] at or below zero is not drawn, and a [SpanY] or
	// [SpanX] that starts there runs from the edge of the plot.
	//
	// The hover, keyboard and select gestures of the browser extension
	// work on a log axis. A chart with a log X axis does not slide as its
	// window moves, and cannot be brushed.
	Log bool
	// Hide hides the axis's tick labels. Gridlines stay.
	Hide bool
	// NoGrid hides the horizontal gridlines. It applies to Y only, except in
	// a [Radar], whose rings are Y's and whose spokes are X's.
	NoGrid bool
	// NoLine hides the axis line (line.hp-baseline) along the bottom of
	// the plot, for charts whose plot edge is drawn by the data, such as
	// the boards of a rink. It applies to X only.
	NoLine bool

	// shared is what Align adds to the fields above.
	shared sharedAxis
}

// LegendMode controls when a chart draws its legend.
type LegendMode int

const (
	// LegendAuto shows the legend when the chart has two or more
	// series, or [Cells], whose ramp keys are the only key to their
	// colors, or a [Bullet] or a [Gauge] with a target or up to three
	// ranges with a Label, or [Units] whose icons stand for more or less than
	// 1. Any other single series is named by the chart's title.
	LegendAuto LegendMode = iota
	// LegendShow always shows the legend.
	LegendShow
	// LegendHide never shows the legend.
	LegendHide
)

// ErrTooManySeries is returned (wrapped) when a chart has more than eight
// series, a [Pie] more than six slices, or a chart more than five
// [Radar]s. Beyond that, colors can no
// longer be told apart reliably: fold the smallest series into an "Other"
// series (for a Pie, with [Fold]) or use small multiples.
var ErrTooManySeries = errors.New("hyperplot: too many series; at most 8 can be told apart by color, so fold the rest into an \"Other\" series or use small multiples")

var errNilChart = errors.New("hyperplot: nil *Chart")

// Render renders the chart as an <svg> element. It returns an error, and
// never panics, for invalid input: mismatched X and Y lengths, mixed x
// kinds across marks, a Bar with no categories or a repeated category, a
// Waterfall with a repeated step, Totals of the wrong length or another
// data mark beside it, a Box with a repeated category, neither or both of
// Samples and Stats, either of the wrong length or a mark other than a
// Box beside it, a Candle with prices of the wrong length, a repeated x
// value, a second Candle or a mark other than a Line beside it, an
// invalid or doubly pinned Slot, more than eight series
// ([ErrTooManySeries]), an invalid ID, a size, font size (FontSize,
// TypeSizes) or BarRadius out of range, an unknown DirectLabels mode, a
// SpanX Height that is negative or not finite, a Dot whose Size has the
// wrong length, a Bubble.Max or Bubble.Radius out of range, or a non-zero
// Dot.Radius, Line.EndRadius or Area.EndRadius outside [0.5, 100], a
// Shape on a chart whose x values are Times or Categories, a Bins whose
// Edges are not one more than Y, increasing and evenly spaced, or differ
// from another Bins', or a Bins beside a bar, waterfall, box, candle or
// cells, EqualScale without both X.Domain and Y.Domain or on such a chart, a
// mark, Domain or option that an axis with Log cannot take (see [Axis]), a
// Pie with a repeated category, Y or Slots of the wrong length, a Hole
// outside [0, 0.9], an Other that is not a category, more than six
// slices, NoLabels with more than three, too little Height for its labels
// or any other mark beside it, a Funnel with a repeated stage, Y of the
// wrong length, a log Y axis or any other mark beside it, a Treemap with a
// repeated category, a Y of the wrong length or a mark other than a Treemap
// beside it, or Treemaps of more than 500 leaves in all or, when there are
// several, with a Name that is empty or repeated, a Bullet with a repeated
// category, Y or Target of the wrong length or another data mark beside it, a
// Gauge whose Min is not below its Max or any other mark beside it, in either
// of them more than five Ranges, or Ranges whose ends do not ascend or, in a
// Gauge, leave its scale, a Heatmap whose X or Rows
// is not as long as Y or holds an empty name, with a cell given twice, more
// than 2,000 cells or any other mark beside it, a Radar or Units with a
// repeated category, a Y of the wrong length or a mark of another kind
// beside it, Radars over one, two or more than twelve spokes, more than five
// of them or a log Y axis under them, Units with a Per that is negative or
// not finite, an unknown Icon, or a Per or Icon unlike the first's, a
// Dumbbell or a Diverging alone, beside another kind of data mark or over
// other categories than the first's, an odd number of Diverging marks whose
// middle one is not Neutral, or Neutral on any other, MinMargins out of
// range, X.Categories with a category listed twice, over x values that are
// not Categories or without a Waterfall's or a Funnel's steps in their
// order, EndLabels on a Line
// over anything but Categories, or with Horizontal a mark other than a Bar,
// Box, Bullet, Diverging, Dot, Dumbbell, Funnel, Units, RuleY, RuleX, SpanX
// or SpanY, or x values other than Categories.
//
// The output meets Level 3 of the hx-plot wire spec (spec/spec.md), which
// the hx-plot htmx extension reads. The root carries data-hp="1" (the
// spec version) and the geometry the extension needs to slide a moving
// window and to turn a brush into data values: data-hp-plot (the plot
// rectangle in viewBox units), data-hp-x ("time ms0 ms1" in Unix
// milliseconds, "linear d0 d1", "log d0 d1" or "band"; omitted when the
// chart has no x values) and data-hp-y ("linear y0 y1" or "log y0 y1"), with domain numbers written in
// full in the spec's number form; a Pie, a Funnel, a Treemap, a Gauge, a
// Radar, Units and a chart with Horizontal have only data-hp-plot, and a Heatmap has data-hp-x too. Every row of the hover metadata carries
// its x value's key "k" (an RFC 3339 time in UTC, a number, or the
// category), which the extension sends back as hp-x on a select (a grouped
// Treemap's leaf also its group's, and a Heatmap's cell its row's, "ky",
// sent as hp-y); points
// outside the x domain are drawn, clipped, but have no row. Series, bars
// and the [Chart.Table] rows have stable ids derived from FNV-1a keys, so
// htmx's morph updates them in place. The same Chart always renders the
// same bytes, no text is unescaped, and the output never holds a raw CR,
// a style attribute or a script.
func (c *Chart) Render() ([]byte, error) {
	if c == nil {
		return nil, errNilChart
	}
	p, err := newPlan(c)
	if err != nil {
		return nil, err
	}
	return p.render(), nil
}

// WriteTo renders the chart and writes it to w. It implements
// [io.WriterTo]. Nothing is written if rendering fails.
func (c *Chart) WriteTo(w io.Writer) (int64, error) {
	b, err := c.Render()
	if err != nil {
		return 0, err
	}
	n, err := w.Write(b)
	return int64(n), err
}

// HTML renders the chart for use in an html/template. The output is
// escaped by construction, so it is safe to mark as trusted HTML.
func (c *Chart) HTML() (template.HTML, error) {
	b, err := c.Render()
	if err != nil {
		return "", err
	}
	return template.HTML(b), nil //nolint:gosec // all text in b is escaped by the SVG writer
}

// Component is a value that renders itself to a writer. Its method set
// matches templ.Component, so a chart can be used directly in templ
// templates without hyperplot importing templ.
type Component interface {
	Render(ctx context.Context, w io.Writer) error
}

// Component returns the chart as a [Component], for templ templates:
//
//	@chart.Component()
//
// The chart is rendered when the component is, so later changes to the
// Chart are reflected.
func (c *Chart) Component() Component { return chartComponent{c} }

type chartComponent struct{ c *Chart }

// Render renders the chart to w, first checking that ctx is not done.
func (cc chartComponent) Render(ctx context.Context, w io.Writer) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	_, err := cc.c.WriteTo(w)
	return err
}
