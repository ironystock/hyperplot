package plot

import (
	"math"
	"strconv"
	"strings"
)

// Palette is one set of color tokens: the surface, ink, the eight
// categorical series colors and the seven steps of the sequential ramp.
// Values are CSS colors such as "#257de0", "rgb(37 125 224)",
// "rebeccapurple", "var(--brand, #0b6bcb)" or
// "color-mix(in srgb, #0b6bcb 80%, white)". [Theme.CSS] silently
// replaces a value that is not shaped like a color (including any
// function other than the color functions, var(), calc(), min(), max()
// and clamp(), so never url()) with the default theme's value, so a
// palette taken from user input can neither inject CSS nor make viewers'
// browsers fetch a URL. If a color does not show, check it against that
// rule.
type Palette struct {
	// Surface is the background the chart sits on. Dot and end-dot rings
	// use it so that points stand out from lines.
	Surface string
	// Text is the primary ink, for titles and reference lines.
	Text string
	// TextMuted is the secondary ink, for tick labels, legend names and
	// direct labels.
	TextMuted string
	// Grid colors the gridlines.
	Grid string
	// Axis colors the baseline, one step darker than Grid.
	Axis string
	// Series holds the categorical colors for slots 1 through 8, in
	// order. The order is part of the color-vision safety of the palette:
	// adjacent slots are chosen to stay distinguishable.
	Series [8]string
	// Sequential holds the seven steps of the sequential ramp that colors
	// [Cells] and a [Heatmap] (the hp-q1 to hp-q7 classes, tokens
	// --hp-seq-1 to --hp-seq-7), from the lowest values to the highest. Each step should
	// lie further from the surface in lightness than the one before it,
	// so that the ramp reads as an order: darker on a light surface,
	// lighter on a dark one. An empty step takes the default theme's
	// value for the same mode, step by step, so a palette written before
	// the ramp existed keeps working. A value printed on a step
	// (Heatmap.ShowValues) is black or white, whichever has more contrast
	// (--hp-on-seq-1 to --hp-on-seq-7); that is known only of #rrggbb and
	// #rgb colors, and other steps take the ink of the default theme's.
	Sequential [7]string
}

// Theme is a pair of palettes: Light, and Dark for readers who select a
// dark color scheme. Dark is a separately chosen palette, not an
// inversion of Light. The zero Theme is not useful; start from
// [DefaultTheme] and change what you need.
type Theme struct {
	// Light is the default palette.
	Light Palette
	// Dark applies under prefers-color-scheme: dark (unless the page sets
	// data-theme="light" on its root element) and whenever the root
	// element has data-theme="dark".
	Dark Palette
}

// DefaultTheme returns hyperplot's validated default palette.
func DefaultTheme() Theme {
	return Theme{
		Light: Palette{
			Surface:   "#ffffff",
			Text:      "#191919",
			TextMuted: "#666666",
			Grid:      "#e7e7e7",
			Axis:      "#c2c2c2",
			Series: [8]string{
				"#257de0", "#f47230", "#00b894", "#f2a600",
				"#ee7fac", "#008a17", "#6a4ce2", "#ec4647",
			},
			// ColorBrewer Blues, from its second step: the first is too
			// close to the surface (TestRampTokens).
			Sequential: [7]string{
				"#deebf7", "#9ecae1", "#6baed6", "#4292c6", "#2171b5", "#08519c", "#08306b",
			},
		},
		Dark: Palette{
			Surface:   "#191919",
			Text:      "#efefef",
			TextMuted: "#9c9c9c",
			Grid:      "#303030",
			Axis:      "#474747",
			Series: [8]string{
				"#338ced", "#e76624", "#00a888", "#d28e05",
				"#e24d8b", "#0aac23", "#9887ef", "#eb6263",
			},
			// The light ramp's colors, reversed: the highest values are
			// the lightest against the dark surface.
			Sequential: [7]string{
				"#08306b", "#08519c", "#2171b5", "#4292c6", "#6baed6", "#9ecae1", "#deebf7",
			},
		},
	}
}

// TraceTheme returns hyperplot's own branded palette, "Trace": a phosphor
// trace on an oscilloscope's dark glass. It is opt-in; [DefaultTheme] stays
// the default. Use it with [Theme.CSS] in place of [Stylesheet], or as
// [Chart.Theme] for standalone SVG.
//
// Slot 1 is the brand color in both modes: the phosphor #fae431 on the dark
// glass, and #a88d00, the nearest yellow that keeps 3:1 contrast, on the
// light paper. No slot is red: in the identity, red belongs only to the
// spot in the mark, and a red series reads as an alarm.
//
// Every series color has at least 3:1 contrast against its surface in
// both modes (the light default theme's slots 2 to 5 do not), and
// adjacent slots stay distinguishable
// under protanopia, deuteranopia and tritanopia. One deliberate exception:
// the dark phosphor is lighter than the usual lightness band, so slot 1
// leads every chart. As with the default theme, charts that need more
// than three series without direct labels should fold the rest into
// "Other".
func TraceTheme() Theme {
	return Theme{
		Light: Palette{
			Surface:   "#fbfaf6", // paper
			Text:      "#101818", // ink, 17.2:1
			TextMuted: "#525d5e", // 6.5:1
			Grid:      "#e3e1db",
			Axis:      "#b3b1aa",
			Series: [8]string{
				"#a88d00", "#239cbe", "#940080", "#df7100",
				"#3080c5", "#904900", "#4936b6", "#008a2a",
			},
			// The brand yellow's hue, from pale to deep olive, step 4
			// near slot 1.
			Sequential: [7]string{
				"#ffe17c", "#e3c33e", "#c3a60d", "#a38a01", "#846f01", "#665501", "#483d0c",
			},
		},
		Dark: Palette{
			Surface:   "#111a1a", // glass
			Text:      "#efecd6", // 14.9:1
			TextMuted: "#a3b3a6", // 8.1:1
			Grid:      "#253432",
			Axis:      "#455755",
			Series: [8]string{
				"#fae431", "#00aed4", "#ad368a", "#e77c00",
				"#3f8ed3", "#995602", "#6054d4", "#24ae56",
			},
			// The phosphor's hue, from dim on the glass to pale.
			Sequential: [7]string{
				"#3b3501", "#575001", "#756c01", "#958a02", "#b5a830", "#d5c672", "#f1e6b6",
			},
		},
	}
}

// Stylesheet returns the CSS of the default theme. Serve it once per page,
// or embed it in a <style> element; charts render legibly without it, but
// in monochrome.
func Stylesheet() string { return DefaultTheme().CSS() }

// cssValue strips everything but the characters CSS color values need,
// so that a theme value can never break out of its declaration.
func cssValue(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			strings.ContainsRune("#(),.%/ -+", r) {
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// colorFuncs are the CSS functions a theme color may use: color
// functions, plus var() and the math functions their arguments may need.
// Anything else, notably url(), image-set() and other functions that
// load resources, is rejected.
var colorFuncs = map[string]bool{
	"rgb": true, "rgba": true, "hsl": true, "hsla": true, "hwb": true,
	"lab": true, "lch": true, "oklab": true, "oklch": true, "color": true,
	"color-mix": true, "light-dark": true, "var": true,
	"calc": true, "min": true, "max": true, "clamp": true,
}

// cssColor returns s, reduced to the characters CSS colors need (see
// cssValue), if it is shaped like a CSS color: a #hex color, a keyword
// (a named or system color, transparent, currentColor), or a call of one
// of colorFuncs whose arguments call only colorFuncs (and may be #hex
// colors). Otherwise it
// returns fallback. A theme color can thus neither break out of its
// declaration nor make the browser fetch anything.
func cssColor(s, fallback string) string {
	s = cssValue(s)
	if s == "" {
		return fallback
	}
	if s[0] == '#' {
		hex := s[1:]
		switch len(hex) {
		case 3, 4, 6, 8:
			for _, c := range hex {
				isHex := c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
				if !isHex {
					return fallback
				}
			}
			return s
		}
		return fallback
	}
	depth, start := 0, 0 // start is where the current identifier began
	for i, c := range s {
		switch {
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-':
			continue
		case c == '(':
			if !colorFuncs[strings.ToLower(s[start:i])] {
				return fallback
			}
			depth++
		case c == ')':
			if depth--; depth < 0 {
				return fallback
			}
		case c == '#':
			// A #hex argument, as in var(--brand, #0b6bcb) or
			// light-dark(#fff, #000). It cannot end the declaration or
			// load anything; outside a call it would be a second word.
			if depth == 0 || !hexArg(s[i+1:]) {
				return fallback
			}
		}
		start = i + 1
	}
	if depth != 0 || !strings.Contains(s, "(") && strings.ContainsAny(s, " ,/%+.") {
		return fallback // unbalanced, or several bare words
	}
	return s
}

// hexArg reports whether s starts with 3, 4, 6 or 8 hex digits followed by
// the end of a function argument.
func hexArg(s string) bool {
	n := 0
	for n < len(s) && (s[n] >= '0' && s[n] <= '9' || s[n] >= 'a' && s[n] <= 'f' || s[n] >= 'A' && s[n] <= 'F') {
		n++
	}
	return (n == 3 || n == 4 || n == 6 || n == 8) && n < len(s) && strings.IndexByte(" ,)/", s[n]) >= 0
}

// vars returns the custom property declarations for pl. A value that is
// not a CSS color is replaced by the same token of def.
func (pl Palette) vars(def Palette) string {
	var b strings.Builder
	decl := func(name, value, fallback string) {
		b.WriteString("--hp-" + name + ":" + cssColor(value, fallback) + ";")
	}
	decl("surface", pl.Surface, def.Surface)
	decl("text", pl.Text, def.Text)
	decl("text-muted", pl.TextMuted, def.TextMuted)
	decl("grid", pl.Grid, def.Grid)
	decl("axis", pl.Axis, def.Axis)
	for i, c := range pl.Series {
		decl("series-"+strconv.Itoa(i+1), c, def.Series[i])
	}
	for i, c := range pl.Sequential {
		decl("seq-"+strconv.Itoa(i+1), c, def.Sequential[i])
	}
	for i, c := range pl.Sequential {
		decl("on-seq-"+strconv.Itoa(i+1), inkOn(cssColor(c, def.Sequential[i])), inkOn(def.Sequential[i]))
	}
	return b.String()
}

// inkOn returns the ink of a value printed on a cell of the ramp color c:
// black or white, whichever has more contrast. One of them always has
// 4.58:1 or more, where a theme's own text or surface color can fall below
// 4.5:1 on the middle steps. It returns "" for a color it cannot measure,
// one that is not #rrggbb or #rgb.
func inkOn(c string) string {
	if len(c) == 4 && c[0] == '#' {
		c = string([]byte{'#', c[1], c[1], c[2], c[2], c[3], c[3]})
	}
	if len(c) != 7 || c[0] != '#' {
		return ""
	}
	v, err := strconv.ParseUint(c[1:], 16, 32)
	if err != nil {
		return ""
	}
	// The relative luminance of WCAG 2.
	l := 0.0
	for i, k := range [3]float64{0.2126, 0.7152, 0.0722} {
		x := float64(v>>(16-8*i)&0xff) / 255
		if x <= 0.04045 {
			x /= 12.92
		} else {
			x = math.Pow((x+0.055)/1.055, 2.4)
		}
		l += float64(k * x)
	}
	if (l+0.05)/0.05 >= 1.05/(l+0.05) {
		return "#000"
	}
	return "#fff"
}

// CSS returns the theme's stylesheet. It declares the --hp-* custom
// properties on .hp (charts), .hp-spark (sparklines), .hp-tip (the
// client's tooltip) and .hp-table (data tables), switches to the dark palette for a dark color
// scheme or data-theme="dark", and styles marks, text, tooltips and
// tables. It also honors prefers-reduced-motion and forced-colors.
func (t Theme) CSS() string {
	var b strings.Builder
	w := func(s ...string) {
		for _, x := range s {
			b.WriteString(x)
		}
		b.WriteByte('\n')
	}
	scopes := []string{".hp", ".hp-spark", ".hp-tip", ".hp-table"}
	under := func(prefix string) string {
		parts := make([]string, len(scopes))
		for i, s := range scopes {
			parts[i] = prefix + " " + s
		}
		return strings.Join(parts, ",")
	}
	// Tokens. A standalone SVG file is its own document root, which the
	// svg.hp:root selectors cover.
	def := DefaultTheme()
	dark := t.Dark.vars(def.Dark)
	w(strings.Join(scopes, ","), "{", t.Light.vars(def.Light), "}")
	w(`@media (prefers-color-scheme:dark){`, under(`:root:where(:not([data-theme="light"]))`),
		`,svg.hp:root:not([data-theme="light"]){`, dark, "}}")
	w(under(`:root[data-theme="dark"]`), `,svg.hp:root[data-theme="dark"]{`, dark, "}")

	// Chart frame and text.
	// touch-action lets a sideways finger drag reach the client as
	// pointer events (the touch scrub) while vertical scrolling and pinch
	// zoom still work; without it the browser takes the drag as a pan and
	// cancels the pointer. spec/spec.md §3.4 makes it a MUST for any
	// replacement stylesheet.
	w(".hp{color:var(--hp-text);max-width:100%;height:auto;overflow:visible;touch-action:pan-y pinch-zoom}")
	w(".hp-spark{color:var(--hp-text);max-width:100%;height:auto;overflow:visible}")
	w(".hp:focus{outline:none}")
	w(".hp:focus-visible{outline:2px solid var(--hp-series-1);outline-offset:2px;border-radius:2px}")
	w(".hp text{fill:var(--hp-text);fill-opacity:1}")
	w(".hp .hp-tick,.hp .hp-axis-label,.hp .hp-legend-label,.hp .hp-label,.hp .hp-rule-label{fill:var(--hp-text-muted)}")
	w(".hp .hp-tick{font-variant-numeric:tabular-nums}")
	// A halo in the surface color keeps labels legible where a line or
	// dot passes behind them (a spike through a rule label, say).
	w(".hp .hp-label,.hp .hp-rule-label{paint-order:stroke;stroke:var(--hp-surface);stroke-width:3px;stroke-linejoin:round}")
	w(".hp .hp-bg{fill:var(--hp-surface)}")
	w(".hp .hp-grid{stroke:var(--hp-grid);stroke-opacity:1}")
	w(".hp .hp-baseline{stroke:var(--hp-axis);stroke-opacity:1}")
	w(".hp .hp-rule{stroke:var(--hp-text);stroke-opacity:.5}")
	// Shaded ranges (SpanX, SpanY): a light neutral wash that lets the
	// pointer through to the plot, so the brush cursor and hover work over
	// them. Vertical rules (RuleX) are .hp-rule.
	w(".hp .hp-span{fill:var(--hp-text);fill-opacity:.06;pointer-events:none}")
	// Shapes (Shape): outlines in the axis ink, as the baseline, or a
	// fainter wash when filled (.hp-shape-fill, after .hp-shape so that
	// it wins at the same specificity); the pointer passes through, as
	// over ranges. A page colors them with author classes (spec §3.4).
	w(".hp .hp-shape{fill:none;stroke:var(--hp-axis);stroke-opacity:1;pointer-events:none}")
	w(".hp .hp-shape-fill{fill:var(--hp-text);fill-opacity:.04;stroke:none}")
	w(".hp .hp-dot,.hp .hp-end,.hp-spark .hp-end{stroke:var(--hp-surface)}")
	// The active point's indicators: the crosshair (mode x), the band
	// highlight (mode band) and the brushed range (rect.hp-brush, drawn by
	// the client). With a keyboard they are the chart's focus state, so
	// each has an edge in the muted ink at 3:1 or more against the surface
	// (WCAG 1.4.11): a 1.5 px stroke whose worst-case antialiasing still
	// covers 75% of a pixel, in screen pixels whatever the chart's scale.
	// The washes alone, about 1.1:1, were barely visible. Then the
	// crosshair cursor over charts inside an hx-plot:brush container.
	const edge = "stroke:var(--hp-text-muted);stroke-opacity:1;stroke-width:1.5px;vector-effect:non-scaling-stroke;"
	w(".hp .hp-crosshair{", edge, "pointer-events:none}")
	w(".hp .hp-band-hl{fill:var(--hp-text);fill-opacity:.06;", edge, "pointer-events:none}")
	w(".hp .hp-brush{fill:currentColor;fill-opacity:.1;", edge, "pointer-events:none}")
	// The ring the client draws round the active point in mode xy
	// (circle.hp-focus, a 2 px stroke in the text ink) gets a 1 px halo
	// in the surface color on both sides. Over a cell of the ramp's
	// darkest steps the bare ring all but vanished (about 1.4:1 on hp-q7
	// in light, 1.05:1 in dark); with the halo one of its two inks always
	// stands off what lies under it, by at least the square root of the
	// text's contrast with the surface. Over the surface the halo is
	// invisible. Four crisp drop shadows, not a blur, so the halo is a
	// whole pixel; a browser without filters on SVG shows the bare ring.
	// Circles only: in mode el the client draws the outline of the active
	// target, path.hp-focus, over a halo path of its own, path.hp-halo, 4 px
	// under 2 px, so the same 1 px shows on both sides.
	w(".hp circle.hp-focus{filter:", focusHalo("var(--hp-surface)"), "}")
	w(".hp .hp-halo{stroke:var(--hp-surface)}")
	w(`:is([hx-plot\:brush],[data-hx-plot\:brush]) .hp{cursor:crosshair}`)

	// Series colors. Marks paint with currentColor.
	for i := 1; i <= 8; i++ {
		n := strconv.Itoa(i)
		w(".hp-s", n, "{color:var(--hp-series-", n, ")}")
	}
	// Direction without hue (a waterfall's steps): an increase is hollow,
	// a decrease filled, both in the series color, and a total is in
	// neutral ink; never status colors, never red and green. The links
	// between steps are in the muted ink.
	w(".hp-up{fill:var(--hp-surface);stroke:currentColor;stroke-width:1.5px}")
	w(".hp-down{fill:currentColor}")
	w(".hp-total{color:var(--hp-text-muted)}")
	w(".hp-link{stroke:var(--hp-text-muted);stroke-width:1px}")
	// Box plots: a light wash of the series color inside a full-strength
	// outline, a heavier median, and hollow outliers.
	w(".hp-box{fill:currentColor;fill-opacity:.12;stroke:currentColor;stroke-width:1.5px}")
	w(".hp-median{stroke:currentColor;stroke-width:2px}")
	w(".hp-outlier{fill:var(--hp-surface);stroke:currentColor;stroke-width:1.5px}")
	// Candlesticks take their direction from hp-up (hollow) and hp-down
	// (filled) with a 1 px outline and wick; these rules come after
	// .hp-up and .hp-down so that they win. An OHLC bar is a stroke only,
	// its ticks giving the direction by position.
	w(".hp-candle{stroke:currentColor;stroke-width:1px}")
	w(".hp-ohlc{fill:none;stroke-width:1.5px}")
	// Bubbles (a Dot with Size): a translucent fill, so overlapping bubbles
	// stay readable, inside a 1 px ring; the ring's surface color is
	// .hp .hp-dot's, here and in forced colors (Canvas).
	w(".hp .hp-bubble{fill-opacity:.55;stroke-width:1px}")
	// The sequential ramp (Cells): each step class fills from its token,
	// opaque, over the fill-opacity steps a cell carries as its fallback
	// without the stylesheet; legend keys carry the same classes. Cells
	// are parted by a hairline in the surface color.
	for i := 1; i <= 7; i++ {
		n := strconv.Itoa(i)
		w(".hp-q", n, "{fill:var(--hp-seq-", n, ");fill-opacity:1}")
	}
	w(".hp .hp-cell{stroke:var(--hp-surface)}")
	// A Heatmap: a cell without data is a slashed outline, as is its legend
	// key; a value printed in a cell takes the ink of the cell's step, not
	// the step's fill, and no halo.
	w(".hp .hp-nodata{fill:none;stroke:var(--hp-text-muted)}")
	w(".hp .hp-cell-label{stroke:none}")
	for i := 1; i <= 7; i++ {
		n := strconv.Itoa(i)
		w(".hp .hp-cell-label.hp-q", n, "{fill:var(--hp-on-seq-", n, ")}")
	}
	// Pies: slices are parted by a stroke in the surface color, drawn on
	// the slices so that the pointer never falls between two. The slice
	// for the rest (Pie.Other) and its keys are in neutral ink, whatever
	// slot it holds.
	w(".hp .hp-slice{stroke:var(--hp-surface)}")
	w(".hp-series.hp-neutral,.hp-key.hp-neutral{color:var(--hp-text-muted)}")
	w(".hp .hp-leader{stroke:var(--hp-text-muted);stroke-opacity:1}")
	// Treemaps: tiles are washes of their group's color, parted by a stroke
	// in the surface color, and groups by a wider one, drawn over the
	// tiles. The names on the tiles are in full ink, without the halo of
	// other labels: the secondary ink falls under 4.5:1 on a wash.
	w(".hp .hp-tile,.hp .hp-group{stroke:var(--hp-surface)}")
	w(".hp .hp-tile-label,.hp .hp-group-label{fill:var(--hp-text);stroke:none}")
	// Bullets and gauges: ranges are washes of the text ink, and never of a
	// status color; the lines that end them and the targets, in the muted
	// and the full ink, carry what a wash alone would not.
	w(".hp-range,.hp-target,.hp-gauge-track{color:var(--hp-text)}")
	w(".hp-range-edge{stroke:var(--hp-text-muted);stroke-opacity:1}")
	w(".hp .hp-gauge-label{fill:var(--hp-text)}")
	// A bullet's bar stands on the ranges, not on the surface: 1 px of the
	// surface around it (half of the stroke is under the fill) gives every
	// color the contrast it has in a plain bar chart.
	w(".hp .hp-bullet{stroke:var(--hp-surface);stroke-width:2px;paint-order:stroke}")

	// Motion: animate morph updates only for readers who allow motion.
	w("@media (prefers-reduced-motion:no-preference){",
		".hp-anim path,.hp-anim circle,.hp-anim rect,.hp-anim text{",
		"transition:d .35s ease-out,x .35s ease-out,y .35s ease-out,cx .35s ease-out,cy .35s ease-out,r .35s ease-out,opacity .35s ease-out}",
		// A cell that changes step fades to its new fill rather than snap.
		// transition is a shorthand, so the rule lists everything a cell
		// animates.
		".hp-anim .hp-cell{transition:d .35s ease-out,fill .35s ease-out,opacity .35s ease-out}",
		// A slice and a gauge's arc never animate, should a server write
		// hp-anim on their chart: interpolating d would pull the arcs off
		// the circle.
		".hp-anim .hp-slice{transition:none}.hp-anim .hp-gauge-value{transition:none}}")
	// Keep the frame while a refetch is in flight, dimmed only once the
	// request has taken half a second: htmx marks a polling wrapper (an
	// element without hx-indicator) with htmx-request on every poll, and
	// a fast poll, often a bodiless 304, must not make the chart pulse.
	w(".htmx-request .hp,.hp.htmx-request{opacity:.6;transition:opacity .2s .5s}")

	// Tooltip (built by the client script).
	w(".hp-tip{z-index:1000;box-sizing:border-box;max-width:min(320px,calc(100vw - 16px));padding:8px 10px;",
		"border-radius:6px;background:var(--hp-surface);color:var(--hp-text);",
		"box-shadow:0 0 0 1px color-mix(in srgb,var(--hp-text) 14%,transparent),0 4px 16px rgb(0 0 0/.14);",
		"font:12px/1.4 system-ui,-apple-system,'Segoe UI',sans-serif;font-variant-numeric:tabular-nums;pointer-events:none}")
	// Long headings (a band category the axis truncates) and long values
	// (repeated observations) wrap inside the card rather than run past
	// it. The series name keeps its width up to 60% of the row and is
	// ellipsized beyond, so it never shrinks away and leaves the row
	// identified by color alone.
	w(".hp-tip-t{color:var(--hp-text-muted);margin-bottom:4px;overflow-wrap:anywhere}")
	w(".hp-tip-row{display:flex;align-items:center;gap:6px}")
	w(".hp-tip-v{font-weight:600;color:var(--hp-text);min-width:0;overflow-wrap:anywhere}")
	// An empty value (a marker with no value worth reading, spec §3.5)
	// takes no part in the row's gap, so its name sits beside its key as
	// in other rows.
	w(".hp-tip-v:empty{display:none}")
	w(".hp-tip-n{flex:none;max-width:60%;color:var(--hp-text-muted);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}")
	// After an empty value the name is all the row says (ValueFormat
	// returning "" for every point), so the 60% cap, there to leave room
	// for a value, is lifted: the name shows in full, and one longer than
	// the card (at most 320px wide) shrinks to the card's edge and is
	// ellipsized there instead of running past it.
	w(".hp-tip-v:empty+.hp-tip-n{max-width:none;flex:0 1 auto;min-width:0}")
	w(".hp-tip .hp-key{flex:none;width:12px;height:2px;border-radius:1px;background:currentColor}")
	// Slot 0 (a cell's row) has no color key (spec §3.5), and no other class.
	w(".hp-tip [class=hp-key]{display:none}")
	// A dot drawn as a symbol (spec §3.3, §6.5): the client copies its
	// data-hp-symbol to the key, which is then cut to the symbol, at the
	// legend key's size. An unknown name keeps the bar. The legend's own
	// key needs no rule: it is the symbol's path, in currentColor.
	for _, y := range dotSymbols {
		w(".hp-tip .hp-key[data-hp-symbol=", y.name, "]{height:12px;clip-path:polygon(", y.polygon(6, 6, dotRadius), ")}")
	}

	// Data table.
	w(".hp-table{border-collapse:collapse;font-variant-numeric:tabular-nums;color:var(--hp-text);background:var(--hp-surface);font-size:.875em}")
	w(".hp-table caption{text-align:left;font-weight:600;padding:0 0 6px}")
	w(".hp-table th,.hp-table td{padding:4px 12px;text-align:right;border-bottom:1px solid var(--hp-grid)}")
	w(".hp-table thead th{color:var(--hp-text-muted);font-weight:600;border-bottom-color:var(--hp-axis)}")
	w(".hp-table th:first-child,.hp-table td:first-child{text-align:left;padding-left:0}")
	// A second row header (a treemap's leaf beside its group) is a name
	// too, so it and its heading are set like the first.
	w(".hp-table:has(tbody th+th) th:nth-child(2){text-align:left}")
	w(".hp-table tbody th{font-weight:400}")
	// Visually hidden text for screen readers, such as "no data" beside
	// the dash of a missing value.
	w(".hp-sr{position:absolute;width:1px;height:1px;margin:-1px;padding:0;border:0;overflow:hidden;clip-path:inset(50%);white-space:nowrap}")

	// Forced colors (Windows high contrast): text, grid and frame take
	// the system colors, but data marks and their keys keep the series
	// palette (forced-color-adjust:none), the usual practice for data
	// visualization: with every series in CanvasText, the legend and
	// grouped bars could no longer tell series apart. Tooltip text is set
	// to CanvasText explicitly, because the tooltip opts out of forcing
	// to keep its keys and its own color tokens would follow the page
	// theme rather than the system one. The band highlight gets a
	// Highlight outline and a stronger wash: at the usual 6% it is about
	// 1:1 against Canvas, and in band mode it is the only mark of the
	// active category on the plot. Shaded ranges get the same wash, for
	// the same reason. Shapes are repainted in CanvasText, as the
	// baseline and rules are: how far forcing reaches SVG strokes and
	// fills varies by engine. Cells keep their ramp (g.hp-marks opts out),
	// parted by Canvas hairlines, so the focus ring, in CanvasText, keeps
	// its halo in Canvas: the theme's surface may not be the system's.
	// A value printed in a cell lies in g.hp-labels, which is forced, and so
	// opts out itself, to keep its ink on the ramp.
	// Slices keep their slots in the same way, and the outline of the
	// active one, its only mark, is in Highlight as the active band's is.
	w("@media (forced-colors:active){",
		".hp,.hp-spark{color:CanvasText}",
		".hp .hp-marks,.hp .hp-key,.hp .hp-end,.hp-spark .hp-end{forced-color-adjust:none}",
		".hp text,.hp .hp-tick,.hp .hp-axis-label,.hp .hp-legend-label,.hp .hp-label,.hp .hp-rule-label{fill:CanvasText}",
		".hp .hp-grid{stroke:GrayText}.hp .hp-baseline,.hp .hp-rule,.hp .hp-crosshair{stroke:CanvasText}",
		".hp .hp-dot,.hp .hp-end,.hp-spark .hp-end,.hp .hp-label,.hp .hp-rule-label{stroke:Canvas}.hp .hp-bg{fill:Canvas}",
		".hp .hp-band-hl{fill:Highlight;fill-opacity:.25;stroke:Highlight;stroke-width:2px}",
		".hp .hp-up{fill:Canvas}.hp .hp-outlier{fill:Canvas}",
		".hp .hp-brush{fill:Highlight;fill-opacity:.25;stroke:Highlight}",
		".hp .hp-span{fill:Highlight;fill-opacity:.25}",
		".hp .hp-shape{stroke:CanvasText}.hp .hp-shape-fill{fill:CanvasText;stroke:none}",
		".hp .hp-cell{stroke:Canvas}.hp circle.hp-focus{filter:", focusHalo("Canvas"), "}",
		".hp .hp-slice,.hp .hp-halo{stroke:Canvas}.hp path.hp-focus{stroke:Highlight}.hp .hp-leader{stroke:CanvasText}",
		".hp .hp-tile,.hp .hp-group{stroke:Canvas}",
		".hp .hp-bullet{stroke:Canvas}.hp .hp-range,.hp .hp-gauge-track{color:GrayText}.hp .hp-range-edge{stroke:CanvasText}.hp .hp-target{color:CanvasText}",
		".hp .hp-nodata{stroke:CanvasText}.hp .hp-cell-label{forced-color-adjust:none;stroke:none}",
		".hp-tip{border:1px solid CanvasText;forced-color-adjust:none;background:Canvas;color:CanvasText}",
		".hp-tip-t,.hp-tip-v,.hp-tip-n{color:CanvasText}}")
	return b.String()
}

// focusHalo is the filter that edges the focus ring with a 1 px halo in
// color c on both sides: four unblurred drop shadows, one per direction.
func focusHalo(c string) string {
	return "drop-shadow(1px 0 " + c + ") drop-shadow(-1px 0 " + c + ") drop-shadow(0 1px " + c + ") drop-shadow(0 -1px " + c + ")"
}
