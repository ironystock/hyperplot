package plot

// Mark is one layer of a chart: a [Line], [Area], [Bar], [Bins], [Dot],
// [Waterfall], [Box], [Candle], [Cells], [Pie], [Funnel], [Treemap], [Bullet],
// [Gauge], [Heatmap], [Radar], [Units], [Dumbbell] or [Diverging], or an
// annotation: [RuleY], [RuleX], [SpanX], [SpanY] or [Shape].
// Marks share the chart's scales, so several marks can be combined in a
// single plot. Pointers to marks (*Line and so on) are accepted too.
//
// The set of marks is closed for now; new kinds will be added in later
// releases without breaking existing code.
type Mark interface {
	isMark()
}

// Curve selects how a [Line] or [Area] connects its points.
type Curve int

const (
	// CurveLinear joins points with straight segments.
	CurveLinear Curve = iota
	// CurveMonotone draws a smooth curve that passes through every point
	// and never overshoots it: the curve is monotonic between any two
	// adjacent points, so it cannot invent peaks or dips that are not in
	// the data.
	CurveMonotone
	// CurveStep draws a step function that holds each value until the
	// next point (a "step-after" curve), suited to counts and states that
	// change at discrete moments.
	CurveStep
)

// Line draws a series as a 2px line. A missing value in Y (NaN, ±Inf or a
// magnitude beyond 1e300) breaks the line rather than being interpolated.
// The last valid point gets an end dot.
type Line struct {
	// Name identifies the series in the legend, tooltips and data table.
	Name string
	// X holds the x values: Floats, Times or Categories.
	X Values
	// Y holds one y value per x value.
	Y []float64
	// Curve selects straight, smooth or stepped interpolation.
	Curve Curve
	// Slot pins the series to a categorical color, 1 through 8. With 0
	// the series takes the lowest unused slot in mark order. Pin slots
	// when filters can hide series, so that a series keeps its color
	// whichever others are shown.
	Slot int
	// Points draws a dot at every data point, not just the last one.
	Points bool
	// PointRadius is the radius in px of the dots Points draws
	// (circle.hp-dot). 0 means 4, the default; otherwise it must be finite
	// and in [0.5, 100], and it is validated even without Points. As with
	// [Dot.Radius], the direct label moves out with it, the plot's clip
	// widens so that a dot up to r 10 on the plot's edge stays whole, and
	// the legend key stays a short line. Points still draws no end dot, so
	// EndRadius has no effect on a line with Points.
	PointRadius float64
	// Class adds CSS classes to the series, for a page's own stylesheet
	// to style it (a team color, say) instead of through its slot: one or
	// more names separated by spaces, each of ASCII letters, digits, '-'
	// and '_', starting with a letter and at most 64 bytes long. "hp" and
	// names beginning "hp-", in any letter case, are hyperplot's and are
	// rejected. The classes follow the hp-* classes on the series group,
	// its legend keys and its end dot, and the client copies them onto
	// its tooltip keys; labels do not get them. Class does not change the
	// chart's default id. The slot still colors the series wherever the
	// page's stylesheet does not (a standalone file, say).
	Class string
	// EndRadius is the radius in px of the end dot on the last point
	// (circle.hp-end). 0 means 4, the default; otherwise it must be
	// finite and in [0.5, 100]. The direct label moves out with it, and is
	// truncated more (or dropped) where the right margin has no more room. A
	// line with Points draws no end dot, so EndRadius has no effect there
	// (it is still validated): its point dots take PointRadius. The ring
	// around the dot is CSS; see [Dot.Radius].
	EndRadius float64
	// EndLabels writes the series' name and value beside its first point
	// ("Ohio 46") and its last ("58 Ohio"), as in a slope chart: Lines
	// over two categories, or a few more, with Points and EndLabels. The
	// slope then reads as the change, and the names stand where the lines
	// end, so none is told by color alone.
	//
	// Labels on one side that would collide are moved apart vertically,
	// with a thin line back to each point they leave, and never dropped;
	// in a plot too low for all of them they are drawn closer than their
	// height. The lines give up room for them, up to a third of the plot
	// on each side; a longer name is cut, or left out where three of its
	// letters do not fit, before its value is. A line with one valid point
	// has one label. A line that starts or ends at a category between the
	// first and the last has its label there, and where the categories are
	// closer than the label is wide it may cover what stands beside it. X
	// must be Categories. The labels have the size
	// TypeSizes.DirectLabel, and stand in place of the chart's direct
	// labels. Pin the order of the categories with the first Line: the axis
	// follows it.
	EndLabels bool
}

// Area draws a series as a filled area with a 2px line on its upper edge.
// The fill is a light wash of the series color. When the chart stacks
// (Chart.Stack), areas stack on one another in mark order, matching
// points by x value.
type Area struct {
	// Name identifies the series in the legend, tooltips and data table.
	Name string
	// X holds the x values: Floats, Times or Categories.
	X Values
	// Y holds the upper edge, one value per x value.
	Y []float64
	// Curve selects straight, smooth or stepped interpolation.
	Curve Curve
	// Slot pins the series to a categorical color; see [Line].
	Slot int
	// Class adds CSS classes to the series; see [Line].
	Class string
	// Base is the lower edge of the area, one value per point, for bands
	// such as a min–max range. nil fills down to zero. Base is ignored
	// when the chart stacks.
	Base []float64
	// EndRadius is the radius in px of the end dot on the last point; see
	// [Line].
	EndRadius float64
}

// Bar draws one column per category. Several Bar marks over the same
// categories are drawn side by side as a grouped column chart, or stacked
// when Chart.Stack is set (positive values stack upward and negative
// values downward). Each category may appear at most once in X.
//
// A value below zero is drawn down from the baseline (to its left with
// [Chart.Horizontal]), so one Bar with gains and losses is a diverging bar
// chart as it is: its position and its sign, not its color, tell the two
// apart. For levels stacked on both sides of a center line, such as the
// answers of a survey, see [Diverging].
type Bar struct {
	// Name identifies the series in the legend, tooltips and data table.
	Name string
	// X holds the categories. It must not be empty.
	X Categories
	// Y holds one value per category.
	Y []float64
	// Slot pins the series to a categorical color; see [Line].
	Slot int
	// Class adds CSS classes to the series; see [Line].
	Class string
	// Keys optionally gives each bar a key of the author's, such as the
	// id of the record it draws: entry i is the key of the bar of Y[i],
	// any text, and "" gives that bar none. Keys need not be unique. A
	// drawn bar's key is written on its path as data-hp-key and in the
	// series' entry of its category's tooltip row, which the client sends
	// as the hp-key parameter when the bar is selected (read it with
	// hx.Selected, as Selection.Key): a click on the bar sends its key,
	// and a click elsewhere in the band, or Enter, sends the key of the
	// one bar in that row that has one, and none when several do
	// (spec/spec.md §6.6). So with grouped or stacked bars, each series
	// keys its own bars. A bar that is not drawn (a missing value) has no
	// key. A key is text like any other: invalid UTF-8 becomes U+FFFD,
	// and data-hp-key drops the characters XML forbids, which the
	// tooltip entry, and so hp-key, keeps. The data table is unchanged,
	// as are the ids. If set, it must have one entry per value of Y. nil
	// writes no keys.
	Keys []string
}

// Dot draws one point per value (8px across unless Radius sets its size),
// for scatter plots or to emphasize individual observations. With Size it
// draws a bubble chart: each point's area shows a third number, on the
// scale Chart.Bubble sets.
//
// Color alone separates at most three scatter series reliably for readers
// with color-vision deficiencies; beyond that, use small multiples or
// label the points.
//
// A bubble reads as parts in tooltips, native titles and the data table:
// the y value, then the size under its label ("41 ms; Requests 1.2K").
// Automatic x (time or linear) and y domains make room for the bubbles: a
// linear one keeps its round ends while every bubble fits inside them,
// and otherwise widens just past the bubbles that do not, never across
// zero; a time one is padded for the largest bubble. Fixed domains are
// kept, and the plot's edge cuts a bubble that reaches past it. The
// pointer activates a bubble near its center, as it does a dot; its
// native title reads anywhere over it.
//
// Rules and the baseline are drawn on half pixels, so that they stay
// crisp, up to 1 px from where their values map. A point (dot or bubble)
// whose y is on a horizontal line is drawn on that line, so that a
// marker at a [RuleY] of 0 sits on it: its y when it equals a RuleY's Y,
// or is 0 on a chart whose baseline is the zero line (one with bars,
// areas or a waterfall and 0 in its Y domain, unless X.NoLine hides it).
// The values are compared exactly; its hover point and label follow it.
// Only y moves: a point at a [RuleX] value stays at the x its value maps
// to, which may be up to 1 px beside the rule's line. Gridlines, ticks
// and the baseline at the plot's bottom move no point, and a [Line]'s
// Points stay where they map, on the line.
type Dot struct {
	// Name identifies the series in the legend, tooltips and data table.
	Name string
	// X holds the x values: Floats, Times or Categories.
	X Values
	// Y holds one y value per x value.
	Y []float64
	// Slot pins the series to a categorical color; see [Line].
	Slot int
	// Class adds CSS classes to the series; see [Line].
	Class string
	// Labels optionally names each point. Labels are drawn beside the
	// points where they fit without overlapping and fill the first column
	// of the data table. In tooltips, native titles and keyboard reading
	// a label heads the point's row, ahead of its x value, in a chart of
	// only dots, and follows the series name in charts with lines, areas
	// or bars. If set, it must have one entry per point. LabelFormat
	// changes the drawn text alone.
	Labels []string
	// LabelFormat returns the text drawn beside point i in place of its
	// label, such as "Keller" for "Keller P2 3:03" on a small card; ""
	// draws no label for that point. It affects the drawn labels only:
	// tooltips, native titles, keyboard reading and the data table keep
	// Labels, and no other output changes. The text it returns is what
	// placement measures, truncates and keeps clear of other labels and
	// dots, so shorter text can place labels that would otherwise be
	// dropped, and two points may share one. It is called only for points
	// whose label is not "", at most once per point on each render (and
	// on each Table call), in point order, and renders may run
	// concurrently, so it must be pure and safe for concurrent use. It
	// does nothing without Labels. nil draws each label as it is.
	LabelFormat func(i int, label string) string
	// ValueFormat returns the value text of point i, whose y value is v,
	// wherever the chart reads its value out: its tooltip entry (and so
	// keyboard reading), its native title and its data table cell, in
	// place of the value Y.Format and Y.Unit write, such as "goal 3" for
	// a marker drawn at 3. "" means the point shows no value: its tooltip
	// value is empty, its native title reads "{series} · {x}" with no
	// ": " and no value, and its table cell is empty, while its label
	// still shows. On a bubble (a Dot with Size) it formats the y part
	// alone, and "" leaves that part out, so the value reads the size
	// only. Where several points share an x value in one tooltip row, the
	// row joins their values that are not "". The axes and the chart
	// description, whose summaries span the series, keep Y.Format. It is
	// called only for plotted points (not those whose x, y or size is
	// missing), once per point on each render (and on each Table call),
	// in point order, and renders may run concurrently, so it must be pure
	// and safe for concurrent use. nil reads each value through Y.Format
	// and Y.Unit.
	ValueFormat func(i int, v float64) string
	// XFormat returns the x text of point i, which is x, the text
	// hyperplot would write for it (X.Format, X.Unit or the time
	// format), wherever the point's own reading carries its x value: the
	// heading of its tooltip row in hover mode "xy" (a chart of only dots
	// and cells), and so its keyboard reading, and its native title, such
	// as "2nd period 14:05" for an event placed at x 64 on a rink. ""
	// leaves the x out: a labeled point's heading reads its label alone
	// and its title "{series} · {label}: {value}", and an unlabeled
	// point's heading is empty and its title "{series}: {value}". With
	// ValueFormat returning "" as well, a labeled point's row reads
	// just its label. Returning x itself changes nothing, except where x
	// is "" (an empty category), which is then left out with its
	// " · ". In hover modes "x" and "band" (a chart with a line,
	// area or bar beside the dots) a row's heading is the x value that
	// every series shares, so it keeps the x text, and XFormat changes
	// the native titles alone. The data table keeps its x column, and
	// row keys, ids, data-hp-* attributes, the axes and the description
	// are unchanged. It is called only for plotted points (not those
	// whose x, y or size is missing), once per point on each render (not
	// on Table calls), in point order, and renders may run concurrently,
	// so it must be pure and safe for concurrent use. nil writes x as it
	// is.
	XFormat func(i int, x string) string
	// OmitMissing leaves the series out of a tooltip row, and so out of
	// the keyboard reading, wherever it has no plotted point at the row's
	// x value (no point there, or only points with a missing x, y or size,
	// which are not plotted), in hover modes "x" and "band" (a chart with
	// a line, area or bar beside the dots) and with Chart.Horizontal: a row then lists the
	// series that have a point there, in series order, rather than every
	// series with "–" for the others. It is for sparse markers, such as
	// goals drawn on a game's shot flow, whose "–" would fill most rows.
	// It changes nothing else: the data table keeps the series' column
	// and its missing cells, and the legend, description and native
	// titles are unchanged; mode "xy" rows already list only their
	// point's own series. false lists the series in every row.
	OmitMissing bool
	// Above draws the series over the x axis line and the RuleY lines
	// instead of under them, such as goals marked on a momentum chart's
	// zero line, which a page may draw heavier than the dots' ring. Its
	// group, unchanged (id, classes, data-hp-series, native titles), goes
	// in a second g.hp-marks with class hp-above, clipped as the first,
	// after g.hp-rules and before g.hp-labels: its dots paint over the
	// other series, shapes with Over, the axes and the rules (and over a
	// RuleY's label or a tick label where a dot reaches it), and under end
	// dots, labels, and the hover crosshair and focus ring. Tooltips,
	// keyboard reading, the legend, the data table, ids and series order
	// are unchanged. false draws the series in g.hp-marks with the others.
	Above bool
	// Size makes the dots bubbles: one value per point, drawn as the dot's
	// area (the radius grows with the square root of the size) on the
	// scale Chart.Bubble sets for every Dot, so bubbles in different series
	// compare. A point whose size is missing (NaN, ±Inf or beyond ±1e300)
	// or negative is not plotted, as a missing y is not. Bubbles are drawn
	// in data order: put large ones first. nil draws ordinary dots. If set,
	// it must have one entry per point.
	Size []float64
	// Radius is the radius in px of every plain dot of the mark. 0 means
	// 4, the default; otherwise it must be finite and in [0.5, 100]. It is
	// ignored for a Dot with Size (a bubble), whose radius comes from
	// Chart.Bubble, though it is still validated. Labels move out with the
	// radius and the plot's clip widens so that a dot up to r 10 on the
	// plot's edge stays whole (a larger one is cut there, as a bubble is);
	// the domains are not widened, and the legend key stays r 4. The clip
	// is shared, so every mark and annotation outside a fixed domain then
	// shows up to that much more (at most 12 px, against 6) past the plot,
	// into the header, legend row and tick column: keep Radius small on
	// charts with fixed domains or annotations. The 2 px surface-colored
	// ring around a dot is CSS: a page
	// widens it through Class, with a rule such as
	// .hp .goal .hp-dot{stroke-width:3px} (.hp .hp-end.goal for a line's
	// end dot, which carries the class itself). For phones, pick the
	// radius per request from the chart's size (hx.Size).
	Radius float64
	// LabelsAvoidLines moves the mark's Labels off the chart's lines where
	// it can, and keeps them on their dot's side of rule lines: a label
	// that crosses the stroked line of a Line or of an Area's upper edge,
	// or a RuleX or RuleY line, or that has a RuleX or RuleY line between
	// it and its dot, moves to the first position beside its dot, in the
	// usual order, that crosses none, has no RuleX or RuleY line across it
	// from the dot, and is free of dots, rule labels and other labels; a
	// far position (at twice or three times the usual distance) must also,
	// as always, have the label's own dot clearly the nearest dot to it,
	// so a free spot clear of the lines that is about as near another dot
	// is refused. A label that crosses a line and has no such position
	// takes the first free position at the usual distance that crosses
	// no line, even across a rule line, as getting off the lines comes
	// first. A label with neither stays where it was placed, across the
	// line or rule (the label's halo keeps it legible), so the option
	// moves labels but never drops or adds one. It is off by default
	// because a label then may sit farther from its dot.
	LabelsAvoidLines bool
	// Classes optionally adds CSS classes to single points: entry i holds
	// point i's class names, separated by spaces, each name validated as
	// Class's are; "" adds none. Point i's classes go on its circle,
	// after hyperplot's own (hp-dot, and hp-bubble on a bubble), and on
	// its drawn label, so that a page rule such as
	// .hp .missed{display:none} hides a point and its label together.
	// They go nowhere else: not on the series group, the legend, the
	// tooltip's keys or the data table (Class styles the whole series).
	// If set, it must have one entry per value of Y. nil adds none.
	Classes []string
	// Keys optionally gives each point a key of the author's, such as
	// the id of the event it draws: entry i is point i's key, any text,
	// and "" gives the point none. Keys need not be unique. Point i's key
	// is written on its circle as data-hp-key and goes in its tooltip
	// row, which the client sends as the hp-key parameter when the point
	// is selected (read it with hx.Selected, as Selection.Key). In a chart
	// of only dots (with sizes or without) and cells, whose tooltip rows
	// are per point (hover mode "xy"), it is its row's "p": so a select
	// names one point among several at one x value. In a chart with a
	// line, area, bar or candle, whose rows are per x value (modes "x" and
	// "band"), it is the point key of the series' entry in its x value's
	// row: a click on the series sends it, and a click elsewhere, or
	// Enter, sends the key of the one entry in the row that has one, and
	// none when several do (spec/spec.md §6.6). Several points of the
	// series at one x value share an entry, which has a key only when
	// every non-empty key among them is the same. A key is text like any
	// other: invalid UTF-8 becomes U+FFFD, and data-hp-key drops the
	// characters XML forbids, which the payload, and so hp-key, keeps.
	// The data table is unchanged, as are the default chart id and the
	// series' ids. If set, it must have one entry per value of Y. nil
	// writes no keys.
	Keys []string
	// Symbol draws the mark's dots as a symbol instead of circles:
	// "square", "x", "triangle", "triangle-down" or "diamond". "" and
	// "circle" keep circles. A symbol is a filled outline with the area of
	// the circle of the same Radius, its centroid on the point, and the
	// circle's ring as its stroke. The ring covers the outline's edge, as a
	// circle's does, except on an x, whose thin arms it would hide: there
	// it lies outside, so a small x shows more ink than the others. A symbol's
	// corners reach farther than Radius: 1.555 times it for the two triangles,
	// 1.253 times it for the others. Drawn labels and the plot's clip allow for
	// that reach (so on the plot's edge a triangle stays whole up to Radius 6.4
	// and the others up to 7.9). The legend key is drawn as the symbol, and so
	// is the tooltip's, by the client and the stylesheet (attribute
	// data-hp-symbol). A symbol is a path.hp-dot rather than a circle.hp-dot, so
	// page CSS should select .hp-dot; hover, keyboard, select, Classes, Keys and
	// slides work as on a circle. An update that changes a point's symbol shows
	// the new one at once instead of animating to it; in Safari a symbol whose
	// value changes moves at once too. Any other name is an error, and so is a
	// Symbol on a Dot with Size: a bubble is a circle.
	Symbol string
	// Symbols optionally sets the symbol of single points: entry i is
	// point i's, a name as in Symbol, and "" keeps the mark's Symbol
	// ("circle" makes the point a circle whatever Symbol is). A point's
	// tooltip key shows its own symbol in a chart of only dots and cells
	// (hover mode "xy"), and the mark's Symbol in modes "x" and "band",
	// whose rows are per series; the legend key shows the mark's Symbol
	// alone. Color alone should not tell two kinds of point apart, nor
	// should shape without a key: name the symbols on the page. If set, it
	// must have one entry per value of Y, and Size must be nil. nil gives
	// every point the mark's Symbol.
	Symbols []string
}

// Waterfall draws a running total as floating bars: each step's bar spans
// from the total before the step to the total after it. Increases are
// drawn hollow and decreases filled, both in the series color, and every
// change states its sign; totals are drawn from zero in neutral ink. Thin
// links join each drawn step to the next one at the running total.
//
// A Waterfall is the chart's only data mark: it shares a chart only with
// annotations ([RuleY], [RuleX], [SpanX], [SpanY]), and a chart holds at
// most one. Chart.Stack and the grouping that Chart.BarWidth caps do not apply and are ignored;
// BarWidth still caps the thickness of the bars.
//
// Each step reads as parts in tooltips, native titles and the data table:
// "Change +12; Total 140", or "Total 140" for a total step (the table
// gives each part its own column). A step whose change is missing (NaN,
// ±Inf or beyond ±1e300) is skipped: it draws nothing, reads as no data,
// and the running total carries over to the next step. Value labels are
// drawn at each bar's outer end when every one of them fits its band and
// the plot; otherwise none are drawn.
type Waterfall struct {
	// Name identifies the series in tooltips, the data table and the
	// description.
	Name string
	// X holds the steps, in order. Each category may appear at most once.
	// An empty X draws "No data".
	X Categories
	// Y holds the change at each step.
	Y []float64
	// Totals optionally marks total steps, one entry per step. A total
	// step is drawn from zero to the running total. A valid Y at a total
	// step is added to the running total first (an opening balance); a
	// missing Y makes it a pure subtotal.
	Totals []bool
	// Slot pins the series to a categorical color; see [Line].
	Slot int
	// Class adds CSS classes to the series (see [Line]): to its group and
	// to its Increase and Decrease legend keys, not to the Total key, which
	// is drawn in neutral ink.
	Class string
	// Keys optionally gives each step a key of the author's, as
	// [Bar.Keys] does each bar: entry i is the key of step i, total steps
	// included, written on its drawn bar as data-hp-key and in the step's
	// tooltip entry, which a select sends as hp-key. A skipped step has
	// no key. If set, it must have one entry per value of Y. nil writes
	// no keys.
	Keys []string
	// Headings optionally gives each step a heading of the author's, one
	// entry per value of Y ("" for the step's category), for its band's
	// hover row: the tooltip's heading and the keyboard's reading show it
	// in place of the category ("CAR 18:15 Staal" for a goal step). It is
	// text like any other and is escaped. A skipped step keeps its
	// heading, as its band still reads. The step's <title>, the data
	// table, the ids and the row key keep the category. If set, it must
	// have one entry per value of Y. nil writes the categories.
	Headings []string
}

// Box draws a box-and-whisker summary per category: a box from the first
// to the third quartile, a line at the median, and whiskers with caps.
// Several Box marks over the same categories are drawn side by side, at
// most Chart.BarWidth wide each, like grouped bars; Chart.Stack does not
// apply and is ignored. A Box shares a chart only with other Box marks
// and annotations ([RuleY], [RuleX], [SpanX], [SpanY]). The y axis covers
// the whiskers and outliers; it does not include zero unless Y.Zero asks
// for it.
//
// Each box reads as parts in tooltips, native titles and the data table:
// "Low 2; Q1 4; Median 5; Q3 7; High 9; Outliers 2 (21, 40); n 40" from
// Samples (up to ten outlier values, then "…"), or the five numbers alone
// from Stats; the table gives each part its own column.
//
// Data never makes Render fail: a category with no valid sample, or a
// Stats entry with a missing field or fields out of order, is not drawn
// and reads as no data; the description counts the summaries skipped for
// being out of order.
type Box struct {
	// Name identifies the series in tooltips, the data table and the
	// description.
	Name string
	// X holds the categories. Each may appear at most once. An empty X
	// draws "No data".
	X Categories
	// Samples holds the observations of each category, one slice per
	// category. Missing values (NaN, ±Inf, beyond ±1e300) are ignored;
	// a category with none is not drawn. The quartiles are R's type 7
	// (the default of NumPy and d3): for n sorted values the quantile p
	// lies at index h = (n−1)·p, between the values at ⌊h⌋ and ⌊h⌋+1.
	// The slices are copied before sorting and never modified. Set
	// exactly one of Samples and Stats.
	Samples [][]float64
	// Stats holds precomputed summaries instead, one per category. They
	// carry no outliers and no counts.
	Stats []BoxStats
	// MinMax draws the whiskers to the smallest and largest samples, with
	// no outliers. By default (Tukey's rule) they reach the most extreme
	// samples within 1.5 interquartile ranges of the box, and the samples
	// beyond are drawn as outliers. It does not apply to Stats.
	MinMax bool
	// Slot pins the series to a categorical color; see [Line].
	Slot int
	// Class adds CSS classes to the series; see [Line].
	Class string
}

// BoxStats is a precomputed box summary: the whisker ends, the quartiles
// and the median. One with a missing field, or whose fields are not in
// order (Low ≤ Q1 ≤ Median ≤ Q3 ≤ High), is not drawn and reads as
// missing.
type BoxStats struct{ Low, Q1, Median, Q3, High float64 }

// Candle draws one candlestick per x value: a wick from Low to High and a
// body from Open to Close. A candle that closes at or above its open is
// drawn hollow and one that closes below filled, both in the series
// color, so direction never depends on hue (restyle the hp-up and hp-down
// classes to change that). The y axis covers the lows and highs; it does
// not include zero unless Y.Zero asks for it.
//
// On Categories (trading days, say) each body is as wide as one bar in its
// band and the chart hovers by band. On Times or Floats it hovers by x,
// like a line, and each body is 0.6 times the smallest gap between plotted
// candles, so irregular gaps (weekends) narrow every body: use Categories
// for trading days. Bodies are at most Chart.BarWidth wide. When they
// would be narrower than 5 px, every candle of the chart is drawn as an
// OHLC bar instead: the wick with a tick left at the open and a tick right
// at the close, which carry the direction by position. An automatic x
// domain reaches half that smallest gap past the first and last x values,
// so the first and last bodies are whole; X.Domain or X.TimeDomain (a
// live window that slides) is used exactly as given.
//
// The legend keys the encoding, not the name: a hollow "Up" key and a
// filled "Down" key in the series color, beside the keys of any lines.
//
// A chart holds at most one Candle; lines (a moving average, say) and
// annotations ([RuleY], [RuleX], [SpanX], [SpanY]) may join it.
// Chart.Stack does not apply and is ignored.
//
// Each candle reads as parts in tooltips, native titles and the data
// table: "Open 10.2; High 12; Low 9.8; Close 11.5; Change +1.3" (the
// table gives each part its own column).
//
// Data never makes Render fail: a candle with a missing price (NaN, ±Inf
// or beyond ±1e300) or a missing x value, or whose high is below its open
// or close or whose low is above them, is not drawn and reads as no data;
// the description counts the candles skipped for prices out of order.
type Candle struct {
	// Name identifies the series in tooltips, the data table and the
	// description; the legend keys its Up and Down candles instead.
	Name string
	// X holds the x values: Times, Floats or Categories. Each may appear
	// at most once. An empty X draws "No data".
	X Values
	// Open, High, Low and Close hold one price each per x value.
	Open, High, Low, Close []float64
	// Slot pins the series to a categorical color; see [Line].
	Slot int
	// Class adds CSS classes to the series (see [Line]): to its group and
	// to its Up and Down legend keys.
	Class string
}

// RuleY draws a horizontal reference line across the plot, such as a
// target, threshold or average. It is an annotation, not a series: it
// takes no color slot and does not appear in the legend. A rule outside a
// fixed Y domain is not drawn. A [Dot]'s point at the rule's Y is drawn
// on the rule's line (its y moves onto the line; its x does not).
type RuleY struct {
	// Y is the value at which the rule is drawn.
	Y float64
	// Label is drawn above the right end of the rule.
	Label string
}

// RuleX draws a vertical line across the plot at each x value, such as
// deploys, incidents or the end of a period. Like [RuleY] it is an
// annotation, not a series: no color slot, no legend entry, no tooltip
// and no table column. Rules are anchored to their x values, so they move
// with a sliding window.
//
// The values join an automatic x domain, as RuleY's join the y domain; a
// fixed X.Domain or X.TimeDomain is kept as given, and a rule outside it
// is cut off by the plot's edge, without its label. On Categories a rule
// is drawn at the center of its category's band; a category the chart's
// data marks do not have is not drawn, and neither is a missing value. A
// chart whose data marks have no x values draws no x annotations. A
// [Dot]'s point at a rule's x value is not moved onto the rule's line,
// as it is onto a RuleY's: it stays at the x its value maps to, up to
// 1 px beside the line, which is drawn on a half pixel.
type RuleX struct {
	// X holds the x values: Times, Floats or Categories, the same kind
	// as the chart's data marks.
	X Values
	// Labels optionally names each rule, one entry per value ("" for
	// none). Labels are drawn at the top of the plot, to the right of
	// their rules, or to the left where that does not fit, in mark order;
	// a label that fits neither way is not drawn. The description names
	// every rule inside the domain.
	Labels []string
	// Class adds CSS classes to each rule's line, for a page's own
	// stylesheet, under [Line]'s naming rules; labels do not get them.
	// Class does not change any id.
	Class string
}

// SpanX shades the x ranges From[i] to To[i] across the plot's height,
// such as a maintenance window or a power play. Like [RuleX] it is an
// annotation, anchored to its x values, and its ranges join an automatic
// x domain. Overlapping ranges are each drawn, so their shading adds up.
//
// A range is drawn at least 1 px wide, so a short one never vanishes. On
// Categories it covers whole bands, from the start of From's band to the
// end of To's. A range whose To is before its From, or with a missing
// end (NaN, ±Inf, beyond ±1e300, or a category the chart does not have),
// is not drawn; data never makes Render fail.
type SpanX struct {
	// From and To hold the start and end of each range: Times, Floats or
	// Categories, the same kind as each other and as the chart's data
	// marks, and the same length.
	From, To Values
	// Labels optionally names each range, one entry per range ("" for
	// none). A label is drawn at the top of the plot inside its range,
	// from the range's left edge, when it fits there without overlapping
	// another annotation's label; otherwise it is not drawn.
	Labels []string
	// Class adds CSS classes to each range's shading; see [RuleX].
	// Several team colors take several SpanX marks.
	Class string
	// Height is the shading's height in pixels (viewBox units), measured
	// up from the bottom of the plot (not from the zero baseline), for a
	// band along the floor. 0 shades the plot's full height, and so does
	// a Height above it. It must not be negative, NaN or ±Inf. Labels
	// stay on the plot's top row whatever the Height.
	Height float64
}

// SpanY shades the y range From to To across the plot's width, such as a
// target zone. It is an annotation like [RuleY], and its range joins an
// automatic y domain. It is drawn at least 1 px high. A range whose To is
// below its From, or with a missing end, is not drawn.
type SpanY struct {
	// From and To are the range's lower and upper y values.
	From, To float64
	// Label is drawn above the right end of the range, as RuleY's is.
	Label string
	// Class adds CSS classes to the shading; see [RuleX].
	Class string
}

// Every Mark type needs an entry in markTypes (build.go) as well as an
// isMark method, and a case in TestMarkInfo: without the entry, Render
// fails with "unknown mark type".

func (Line) isMark()      {}
func (Area) isMark()      {}
func (Bar) isMark()       {}
func (Dot) isMark()       {}
func (Waterfall) isMark() {}
func (Box) isMark()       {}
func (Candle) isMark()    {}
func (RuleY) isMark()     {}
func (RuleX) isMark()     {}
func (SpanX) isMark()     {}
func (SpanY) isMark()     {}
func (Shape) isMark()     {}

// series is the renderer's uniform view of a data-carrying mark. Slices
// alias the caller's data and are never written to, except a Box's y,
// which the renderer owns (see boxEdges). A Candle's y is its Close.
type series struct {
	mark   int // index in Chart.Marks
	index  int // position among data marks, in mark order
	name   string
	label  string // display name: name, or "Series N"
	slot   int
	pinned bool
	x      Values
	y      []float64
	base   []float64 // area lower edge, or nil
	curve  Curve
	labels []string
	// drawn is a kindDot's drawn label text (see dotLabelText): labels
	// itself without Dot.LabelFormat, else a slice the renderer owns.
	drawn    []string
	labelFmt func(int, string) string  // kindDot: Dot.LabelFormat
	valueFmt func(int, float64) string // kindDot: Dot.ValueFormat
	// fvals is a kindDot's value text per point from Dot.ValueFormat (see
	// dotValueText), owned by the renderer, "" for points not plotted; nil
	// without ValueFormat. "" is a value too: read fvals only when
	// valueFmt is set.
	fvals []string
	xFmt  func(int, string) string // kindDot: Dot.XFormat
	// fxs is a kindDot's x text per point from Dot.XFormat (see
	// dotXText), owned by the renderer, "" for points not plotted; nil
	// without XFormat. "" is a text too: read fxs only when xFmt is set.
	fxs    []string
	totals []bool // kindWaterfall: Waterfall.Totals, or nil
	// kindBox: Box.Samples or Box.Stats (one of them nil), and Box.MinMax.
	samples [][]float64
	stats   []BoxStats
	minMax  bool
	// kindCandle: Candle.Open, High and Low; y is Candle.Close.
	open, high, low []float64
	// size is a kindDot's Dot.Size, or nil for plain dots, and sizeParts
	// its part labels: the unlabelled y value, then the size's label
	// (Bubble.Label, or "Size").
	size      []float64
	sizeParts []string
	// rad is a bubble's radius in px per point, owned by the renderer: set
	// by bubbleRadii, NaN where no bubble is drawn. nil for plain dots.
	rad []float64
	// dotRad is the radius of a plain dot (Dot.Radius, or a Line's
	// PointRadius for its Points dots) and endRad that of a Line's or
	// Area's end dot (EndRadius): as the mark sets them until checkSeries
	// resolves 0 to dotRadius.
	dotRad, endRad float64
	kind           seriesKind
	points         bool
	endLabels      bool // kindLine: Line.EndLabels
	neutral        bool // kindDiverging: Diverging.Neutral
	avoidLines     bool // kindDot: Dot.LabelsAvoidLines
	omitMissing    bool // kindDot: Dot.OmitMissing
	above          bool // kindDot: Dot.Above, drawn in g.hp-marks.hp-above
	// classes is a kindDot's Dot.Classes with each entry normalised by
	// checkSeries, in a slice the renderer owns, or nil; keys is the
	// mark's Keys (Dot, Bar or Waterfall), or nil.
	classes, keys []string
	// symName and symNames are a kindDot's Dot.Symbol and Dot.Symbols as
	// the mark has them, and sym and syms what checkSeries resolves them
	// to, nil for a circle: read them through symbol. syms is nil without
	// Dot.Symbols, and an entry that is "" there is sym.
	symName  string
	symNames []string
	sym      *dotSymbol
	syms     []*dotSymbol
	// headings is a kindWaterfall's Waterfall.Headings, or nil.
	headings []string
	key      string // stable id fragment
	// css is the mark's Class, normalised by checkSeries: author classes
	// written after the hp-* classes wherever the series' hp-s{slot} goes
	// (see withCSS). Not part of the id key.
	css string

	// lo and hi are the lower and upper edges in data units, owned by
	// the renderer. Missing points are NaN.
	lo, hi []float64
	// px, pyLo and pyHi are pixel positions, NaN when missing: px on the
	// axis of the x values, pyLo and pyHi on that of the y values. turn is
	// Chart.Horizontal, where px runs down the screen and pyLo and pyHi run
	// across it: read a point's place on the screen with at.
	px, pyLo, pyHi []float64
	turn           bool
	// snapY is how far snapDots moved each point of a kindDot onto a
	// line along the y values' axis (drawn minus mapped position), nil when it moved none.
	snapY []float64
	round []bool // kindBar: whether a bar's data end is rounded
	// total is kindWaterfall's running total after each step, owned by
	// the renderer; NaN where a step is skipped.
	total []float64
	// box is kindBox's summary of each category, owned by the renderer,
	// and disorder the number of Stats entries skipped for being out of
	// order.
	box      []boxSummary
	disorder int
	// dropped counts what a log axis left out (see dropNonPositive).
	dropped logDrop
	// vals caches the value of each point of a series whose values have
	// parts (see pointValue), owned by the renderer: "" until formatted.
	vals []string
	// cells is a kindCells series' grid (see checkCells), whose x and y
	// are the centers of its cells.
	cells *cellGrid
	// edges is a kindBins' Bins.Edges, nil when it has no intervals, whose
	// centers are x (see checkBins).
	edges Values
	// target and ranges are a kindBullet's Target, or nil, and its Ranges
	// as checkRanges returns them, nil for none.
	target []float64
	ranges []Range
	// from is the first of two kindDumbbell series, on the second (see
	// checkDumbbells).
	from *series
}

type seriesKind int

const (
	kindLine seriesKind = iota
	kindArea
	kindBar
	kindDot
	kindWaterfall
	kindBox
	kindCandle
	kindCells
	kindBins
	kindBullet
	kindDumbbell
	kindDiverging
)

// kindSet is a set of series kinds, one bit per kind.
type kindSet uint16

// with returns the set with k added.
func (ks kindSet) with(k seriesKind) kindSet { return ks | 1<<k }

// has reports whether the chart has a series of any of the kinds ks.
func (p *plan) has(ks ...seriesKind) bool {
	for _, k := range ks {
		if p.kinds&(1<<k) != 0 {
			return true
		}
	}
	return false
}

func (k seriesKind) String() string {
	switch k {
	case kindLine:
		return "Line"
	case kindArea:
		return "Area"
	case kindBar:
		return "Bar"
	case kindWaterfall:
		return "Waterfall"
	case kindBox:
		return "Box"
	case kindCandle:
		return "Candle"
	case kindCells:
		return "Cells"
	case kindBins:
		return "Bins"
	case kindBullet:
		return "Bullet"
	case kindDumbbell:
		return "Dumbbell"
	case kindDiverging:
		return "Diverging"
	default:
		return "Dot"
	}
}
