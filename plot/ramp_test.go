package plot

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// TestRampTokens measures the sequential ramps (Palette.Sequential) of
// both themes in both modes against the criteria of ADR 0008 and
// docs/design/new-marks.md §4.11, for cells drawn without labels:
//
//   - CIELAB L* moves monotonically away from the surface over the seven
//     steps (darker on a light surface, lighter on a dark one), at least 8
//     between neighbors, with a span of at least 55;
//   - lightness stays monotone under the three color-vision simulations;
//   - step 1 has at least 1.2:1 contrast against the surface, so the
//     lowest values still show as cells;
//   - the ink of a value printed on a step has 4.5:1 on it, and the outline
//     of a cell without data 3:1 against the surface.
//
// Every value must also survive Theme.CSS unchanged.
func TestRampTokens(t *testing.T) {
	for _, np := range palettes() {
		name := np.theme + " " + np.mode
		t.Run(name, func(t *testing.T) {
			pl := np.p
			theme := DefaultTheme()
			if np.theme == "trace" {
				theme = TraceTheme()
			}
			css := theme.CSS()
			for i, c := range pl.Sequential {
				if !strings.Contains(css, "--hp-seq-"+strconv.Itoa(i+1)+":"+c+";") {
					t.Errorf("step %d %s is not declared as --hp-seq-%d", i+1, c, i+1)
				}
			}
			bg := hexRGB(t, pl.Surface)
			surfL := labOf(linearRGB(bg))[0]
			for _, sim := range cvdSims {
				var ls [7]float64
				for i, c := range pl.Sequential {
					ls[i] = labOf(sim.simulate(hexRGB(t, c)))[0]
				}
				// The direction away from the surface.
				dir := 1.0
				if surfL > ls[0] {
					dir = -1
				}
				for i := 1; i < len(ls); i++ {
					d := (ls[i] - ls[i-1]) * dir
					switch {
					case d <= 0:
						t.Errorf("%s: L* of step %d (%.1f) does not move away from the surface past step %d (%.1f)", sim.name, i+1, ls[i], i, ls[i-1])
					case sim.name == "normal" && d < 8:
						t.Errorf("L* of steps %d and %d differ by %.1f, want 8 or more", i, i+1, d)
					}
				}
				if sim.name == "normal" {
					if span := (ls[6] - ls[0]) * dir; span < 55 {
						t.Errorf("the ramp spans %.1f in L*, want 55 or more", span)
					}
					if (ls[0]-surfL)*dir <= 0 {
						t.Errorf("step 1 (L* %.1f) is not between the surface (L* %.1f) and step 7", ls[0], surfL)
					}
				}
			}
			if r := contrastRatio(hexRGB(t, pl.Sequential[0]), bg); r < 1.2 {
				t.Errorf("step 1 %s: %.3f:1 against the surface %s, want 1.2:1", pl.Sequential[0], r, pl.Surface)
			}
			// A value printed on a step (Heatmap.ShowValues) has 4.5:1.
			for i, c := range pl.Sequential {
				ink := inkOn(c)
				if !strings.Contains(css, "--hp-on-seq-"+strconv.Itoa(i+1)+":"+ink+";") {
					t.Errorf("the ink of step %d, %s, is not declared as --hp-on-seq-%d", i+1, ink, i+1)
				}
				r := contrastRatio(hexRGB(t, ink+ink[1:]), hexRGB(t, c))
				t.Logf("step %d: %s on %s, %.2f:1", i+1, ink, c, r)
				if r < 4.5 {
					t.Errorf("%s on step %d %s: %.2f:1, want 4.5:1", ink, i+1, c, r)
				}
			}
			// The outline and slash of a cell without data, in --hp-text-muted.
			if r := contrastRatio(hexRGB(t, pl.TextMuted), bg); r < 3 {
				t.Errorf("a cell without data: %.2f:1 against the surface, want 3:1", r)
			}
		})
	}
}

// TestRampFallsBackByStep checks that an empty or invalid ramp step takes
// the default theme's value for that step and mode, so palettes written
// before the ramp existed, and palettes that set only some steps, keep a
// full ramp.
func TestRampFallsBackByStep(t *testing.T) {
	th := DefaultTheme()
	def := th
	th.Light.Sequential = [7]string{2: "#123456", 4: "url(x)"}
	th.Dark.Sequential = [7]string{}
	css := th.CSS()
	for i := range 7 {
		want := def.Light.Sequential[i]
		if i == 2 {
			want = "#123456"
		}
		if decl := "--hp-seq-" + strconv.Itoa(i+1) + ":" + want + ";"; !strings.Contains(css, decl) {
			t.Errorf("light step %d: the CSS lacks %s", i+1, decl)
		}
		if decl := "--hp-seq-" + strconv.Itoa(i+1) + ":" + def.Dark.Sequential[i] + ";"; !strings.Contains(css, decl) {
			t.Errorf("dark step %d: the CSS lacks %s", i+1, decl)
		}
	}
	if strings.Contains(css, "url(") {
		t.Error("an invalid ramp value reached the CSS")
	}
}

// TestInkOn checks the ink of a value on a step: black or white, whichever
// has more contrast, for the colors it can measure, and the default theme's
// for others, as well as that no color defeats both.
func TestInkOn(t *testing.T) {
	for c, want := range map[string]string{
		"#fff": "#000", "#000": "#fff", "#ffffff": "#000", "#767676": "#000", "#757575": "#fff", "#0000ff": "#fff", "#0f0": "#000",
		"": "", "red": "", "#12": "", "#12345": "", "#12345g": "", "#ggg": "", "rgb(0,0,0)": "", "#12345678": "",
	} {
		if got := inkOn(c); got != want {
			t.Errorf("inkOn(%q) = %q, want %q", c, got, want)
		}
	}
	for v := range 256 {
		c := fmt.Sprintf("#%02x%02x%02x", v, v, v)
		ink := inkOn(c)
		if r := contrastRatio(hexRGB(t, ink+ink[1:]), hexRGB(t, c)); r < 4.5 {
			t.Errorf("%s on %s: %.2f:1", ink, c, r)
		}
	}
	th := DefaultTheme()
	th.Light.Sequential = [7]string{0: "#000", 1: "oklch(0.2 0 0)"}
	css := th.CSS()
	light, _, _ := strings.Cut(css, "prefers-color-scheme")
	for i, want := range []string{"#fff", inkOn(DefaultTheme().Light.Sequential[1])} {
		if decl := "--hp-on-seq-" + strconv.Itoa(i+1) + ":" + want + ";"; !strings.Contains(light, decl) {
			t.Errorf("the CSS lacks %s", decl)
		}
	}
}

// TestHeatmapCSS pins the rules only a heatmap needs: a cell without data
// is an outline in the muted ink, CanvasText in forced colors, and a value
// takes the ink of its step, there too.
func TestHeatmapCSS(t *testing.T) {
	normal, forced, _ := strings.Cut(Stylesheet(), "@media (forced-colors:active){")
	for i := 1; i <= 7; i++ {
		n := strconv.Itoa(i)
		if want := ".hp .hp-cell-label.hp-q" + n + "{fill:var(--hp-on-seq-" + n + ")}"; !strings.Contains(normal, want) {
			t.Errorf("the stylesheet lacks %s", want)
		}
	}
	for _, want := range []string{".hp .hp-nodata{fill:none;stroke:var(--hp-text-muted)}", ".hp .hp-cell-label{stroke:none}"} {
		if !strings.Contains(normal, want) {
			t.Errorf("the stylesheet lacks %s", want)
		}
	}
	for _, want := range []string{".hp .hp-nodata{stroke:CanvasText}", ".hp .hp-cell-label{forced-color-adjust:none;stroke:none}"} {
		if !strings.Contains(forced, want) {
			t.Errorf("forced colors lack %s", want)
		}
	}
}

// TestCellRules pins the stylesheet's cell and ramp rules (ADR 0008): each
// step class fills from its token, opaque; cells are parted by
// surface-colored hairlines, Canvas ones in forced colors; the focus ring
// has a halo of the same colors, so it shows over any step; and a cell's
// transition, which adds fill to what it animates, sits inside the
// reduced-motion block like every transition.
func TestCellRules(t *testing.T) {
	css := Stylesheet()
	for i := 1; i <= 7; i++ {
		n := strconv.Itoa(i)
		if want := ".hp-q" + n + "{fill:var(--hp-seq-" + n + ");fill-opacity:1}"; !strings.Contains(css, want) {
			t.Errorf("the stylesheet lacks %s", want)
		}
	}
	if !strings.Contains(css, ".hp .hp-cell{stroke:var(--hp-surface)}") {
		t.Error("cells have no surface-colored separators")
	}
	// The focus ring's halo, in the surface color and in Canvas under
	// forced colors (client/browser/examples.browser.mjs measures the ring
	// over the darkest steps).
	normal, forced, _ := strings.Cut(css, "@media (forced-colors:active){")
	if want := ".hp circle.hp-focus{filter:drop-shadow(1px 0 var(--hp-surface)) drop-shadow(-1px 0 var(--hp-surface)) drop-shadow(0 1px var(--hp-surface)) drop-shadow(0 -1px var(--hp-surface))}"; !strings.Contains(normal, want) {
		t.Errorf("the stylesheet lacks %s", want)
	}
	if !strings.Contains(forced, ".hp .hp-cell{stroke:Canvas}") {
		t.Error("forced colors do not part the cells with Canvas")
	}
	if want := ".hp circle.hp-focus{filter:drop-shadow(1px 0 Canvas) drop-shadow(-1px 0 Canvas) drop-shadow(0 1px Canvas) drop-shadow(0 -1px Canvas)}"; !strings.Contains(forced, want) {
		t.Errorf("forced colors lack %s", want)
	}
	_, motion, _ := strings.Cut(css, "@media (prefers-reduced-motion:no-preference){")
	motion, _, _ = strings.Cut(motion, "}}")
	if !strings.Contains(motion, ".hp-anim .hp-cell{transition:d .35s ease-out,fill .35s ease-out,opacity .35s ease-out") {
		t.Error("the cell transition is not inside the reduced-motion block")
	}
}
