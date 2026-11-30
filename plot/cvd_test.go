package plot

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// The color-vision test helper: simulated color-vision deficiency, the
// CIEDE2000 color difference and WCAG contrast (contrastRatio, in
// robustness_test.go). The palettes were validated outside this test
// suite; these tests measure them, and the floors below are what later
// tests (pie slices, ramps, diverging levels) check new colors against.

// cvdSim is a simulated color vision: a 3×3 matrix applied to linear RGB.
type cvdSim struct {
	name string
	m    [3][3]float64
}

// cvdSims are normal vision and the three dichromacies, from Machado,
// Oliveira and Fernandes, "A Physiologically-based Model for Simulation of
// Color Vision Deficiency", IEEE TVCG 15(6), 2009, pp. 1291–1298: the
// matrices of severity 1.0 in Table 1 of the authors' page
// (https://www.inf.ufrgs.br/~oliveira/pubs_files/CVD_Simulation/CVD_Simulation.html),
// checked digit for digit against it on 2026-11-29. The authors' page
// applies them to RGB without saying whether it is gamma-encoded; like
// colorspacious and DaltonLens, this helper applies them to linear sRGB
// and clamps the result to [0, 1].
var cvdSims = [...]cvdSim{
	{"normal", [3][3]float64{
		{1, 0, 0},
		{0, 1, 0},
		{0, 0, 1},
	}},
	{"protanopia", [3][3]float64{
		{0.152286, 1.052583, -0.204868},
		{0.114503, 0.786281, 0.099216},
		{-0.003882, -0.048116, 1.051998},
	}},
	{"deuteranopia", [3][3]float64{
		{0.367322, 0.860646, -0.227968},
		{0.280085, 0.672501, 0.047413},
		{-0.011820, 0.042940, 0.968881},
	}},
	{"tritanopia", [3][3]float64{
		{1.255528, -0.076749, -0.178779},
		{-0.078411, 0.930809, 0.147602},
		{0.004733, 0.691367, 0.303900},
	}},
}

// linearRGB converts an sRGB color (0–255 per channel) to linear RGB in
// [0, 1].
func linearRGB(c [3]float64) [3]float64 {
	var l [3]float64
	for i, v := range c {
		v /= 255
		if v <= 0.04045 {
			l[i] = v / 12.92
		} else {
			l[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return l
}

// simulate returns c (sRGB, 0–255) as seen under sim, in linear RGB.
func (sim cvdSim) simulate(c [3]float64) [3]float64 {
	l := linearRGB(c)
	var out [3]float64
	for i, row := range sim.m {
		v := row[0]*l[0] + row[1]*l[1] + row[2]*l[2]
		out[i] = math.Max(0, math.Min(1, v))
	}
	return out
}

// labOf converts linear sRGB to CIELAB (D65 white).
func labOf(l [3]float64) [3]float64 {
	x := 0.4124564*l[0] + 0.3575761*l[1] + 0.1804375*l[2]
	y := 0.2126729*l[0] + 0.7151522*l[1] + 0.0721750*l[2]
	z := 0.0193339*l[0] + 0.1191920*l[1] + 0.9503041*l[2]
	f := func(t float64) float64 {
		const d = 6.0 / 29
		if t > d*d*d {
			return math.Cbrt(t)
		}
		return t/(3*d*d) + 4.0/29
	}
	fx, fy, fz := f(x/0.95047), f(y/1.0), f(z/1.08883)
	return [3]float64{116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)}
}

// deltaE2000 is the CIEDE2000 color difference of two CIELAB colors,
// with kL = kC = kH = 1 (Sharma, Wu and Dalal, "The CIEDE2000
// Color-Difference Formula: Implementation Notes, Supplementary Test
// Data, and Mathematical Observations", Color Research and Application
// 30(1), 2005).
func deltaE2000(a, b [3]float64) float64 {
	const deg = math.Pi / 180
	l1, a1, b1 := a[0], a[1], a[2]
	l2, a2, b2 := b[0], b[1], b[2]
	cBar := (math.Hypot(a1, b1) + math.Hypot(a2, b2)) / 2
	c7 := math.Pow(cBar, 7)
	g := 0.5 * (1 - math.Sqrt(c7/(c7+math.Pow(25, 7))))
	a1p, a2p := (1+g)*a1, (1+g)*a2
	c1p, c2p := math.Hypot(a1p, b1), math.Hypot(a2p, b2)
	hue := func(b, ap float64) float64 {
		if b == 0 && ap == 0 {
			return 0
		}
		h := math.Atan2(b, ap) / deg
		if h < 0 {
			h += 360
		}
		return h
	}
	h1p, h2p := hue(b1, a1p), hue(b2, a2p)

	dLp := l2 - l1
	dCp := c2p - c1p
	// Hue differences within hueEps of 180° count as 180°: opposite hues
	// computed with atan2 can land a rounding error past it, which flips
	// both Δh′ and the mean hue (Sharma's pair 14 is exactly 180°).
	const hueEps = 1e-9
	var dhp float64
	if c1p*c2p != 0 {
		dhp = h2p - h1p
		switch {
		case dhp > 180+hueEps:
			dhp -= 360
		case dhp < -180-hueEps:
			dhp += 360
		}
	}
	dHp := 2 * math.Sqrt(c1p*c2p) * math.Sin(dhp/2*deg)

	lBarp := (l1 + l2) / 2
	cBarp := (c1p + c2p) / 2
	hBarp := h1p + h2p
	if c1p*c2p != 0 {
		switch {
		case math.Abs(h1p-h2p) <= 180+hueEps:
			hBarp /= 2
		case h1p+h2p < 360:
			hBarp = (hBarp + 360) / 2
		default:
			hBarp = (hBarp - 360) / 2
		}
	}
	t := 1 - 0.17*math.Cos((hBarp-30)*deg) + 0.24*math.Cos(2*hBarp*deg) +
		0.32*math.Cos((3*hBarp+6)*deg) - 0.20*math.Cos((4*hBarp-63)*deg)
	dTheta := 30 * math.Exp(-((hBarp-275)/25)*((hBarp-275)/25))
	cBarp7 := math.Pow(cBarp, 7)
	rc := 2 * math.Sqrt(cBarp7/(cBarp7+math.Pow(25, 7)))
	l50 := (lBarp - 50) * (lBarp - 50)
	sl := 1 + 0.015*l50/math.Sqrt(20+l50)
	sc := 1 + 0.045*cBarp
	sh := 1 + 0.015*cBarp*t
	rt := -math.Sin(2*dTheta*deg) * rc
	return math.Sqrt((dLp/sl)*(dLp/sl) + (dCp/sc)*(dCp/sc) + (dHp/sh)*(dHp/sh) + rt*(dCp/sc)*(dHp/sh))
}

// cvdDeltaE returns the CIEDE2000 difference of two sRGB colors
// (0–255) as seen under sim.
func cvdDeltaE(sim cvdSim, a, b [3]float64) float64 {
	return deltaE2000(labOf(sim.simulate(a)), labOf(sim.simulate(b)))
}

// paletteFloor is what a palette measured on 2026-11-29 (W0 of ADR
// 0007), rounded down: deltaE is the smallest CIEDE2000 difference of the
// validated adjacent slot pairs (1, 2) to (7, 8) under each of cvdSims,
// and contrast the smallest WCAG contrast of a slot against the surface.
// TestPaletteFloors fails when a palette change drops below them.
type paletteFloor struct {
	theme, mode string
	deltaE      [len(cvdSims)]float64 // normal, protanopia, deuteranopia, tritanopia
	contrast    float64
}

// The floors later tests use for new color adjacencies and new colors:
// the lowest of paletteFloors. A mark that puts two slot colors side by
// side in a pair the palette does not validate (a pie's last and first
// slice, a diverging level beside a level two slots away) must reach
// cvdFloorDeltaE under every simulation, so that it is no worse than the
// worst pair already shipped.
const (
	// cvdFloorDeltaE is the default light palette's slots 4 and 5
	// (#f2a600, #ee7fac) under tritanopia: ΔE00 8.17. The clamp in
	// simulate shapes it: the simulation takes #f2a600's linear red to
	// 1.086, and unclamped the pair measures 8.56.
	cvdFloorDeltaE = 8.1
	// seriesContrastFloor is the default light palette's slot 4
	// (#f2a600 on #ffffff): 2.05:1. Slots 2 to 5 of that palette are
	// below WCAG 1.4.11's 3:1 (2.88, 2.54, 2.05, 2.54); the other three
	// palettes reach 3:1 in every slot.
	seriesContrastFloor = 2.05
)

// paletteFloors are the measured floors, rounded down (ΔE00 to 0.1,
// contrast to 0.01). Raise one when a palette improves; never lower one
// to make a palette change pass.
//
// The ΔE00 floors depend on this helper's exact constants as well as on
// the palettes: the sRGB-to-XYZ matrix and D65 white in labOf, and the
// clamp in simulate. Some margins are tiny (default light under normal
// vision measures 41.3011 against 41.3), so a change to those constants
// re-measures every floor in the same change rather than reading as a
// palette regression.
var paletteFloors = []paletteFloor{
	{"default", "light", [len(cvdSims)]float64{41.3, 19.3, 23.4, 8.1}, 2.05},
	{"default", "dark", [len(cvdSims)]float64{35.3, 19.5, 20.4, 11.9}, 4.74},
	{"trace", "light", [len(cvdSims)]float64{46.8, 33.7, 20.4, 24.0}, 3.06},
	{"trace", "dark", [len(cvdSims)]float64{48.6, 30.0, 18.1, 20.3}, 3.09},
}

// namedPalette is one of the shipped palettes.
type namedPalette struct {
	theme, mode string
	p           Palette
}

// palettes returns the palettes the floors are measured on.
func palettes() []namedPalette {
	d, tr := DefaultTheme(), TraceTheme()
	return []namedPalette{
		{"default", "light", d.Light},
		{"default", "dark", d.Dark},
		{"trace", "light", tr.Light},
		{"trace", "dark", tr.Dark},
	}
}

// TestCVDMatrices checks that each row of a simulation matrix sums to 1
// (to the table's six decimals), so that white and grey stay achromatic.
// It is a coarse guard on the transcription: it catches a wrong digit or
// sign that changes a row's sum, not two values swapped within a row.
// The values themselves were checked digit for digit against the source
// (see cvdSims), and TestPaletteFloors would catch most later edits.
func TestCVDMatrices(t *testing.T) {
	for _, sim := range cvdSims {
		for i, row := range sim.m {
			if s := row[0] + row[1] + row[2]; math.Abs(s-1) > 1e-5 {
				t.Errorf("%s row %d sums to %v, want 1", sim.name, i, s)
			}
		}
	}
}

// TestDeltaE2000 checks deltaE2000 against all 34 pairs of Sharma, Wu and
// Dalal's supplementary test data
// (https://hajim.rochester.edu/ece/sites/gsharma/ciede2000/dataNprograms/ciede2000testdata.txt),
// which include the hue-angle wraparound cases that catch mistakes in the
// mean hue and in Δh′.
func TestDeltaE2000(t *testing.T) {
	data := [][7]float64{
		{50.0000, 2.6772, -79.7751, 50.0000, 0.0000, -82.7485, 2.0425},
		{50.0000, 3.1571, -77.2803, 50.0000, 0.0000, -82.7485, 2.8615},
		{50.0000, 2.8361, -74.0200, 50.0000, 0.0000, -82.7485, 3.4412},
		{50.0000, -1.3802, -84.2814, 50.0000, 0.0000, -82.7485, 1.0000},
		{50.0000, -1.1848, -84.8006, 50.0000, 0.0000, -82.7485, 1.0000},
		{50.0000, -0.9009, -85.5211, 50.0000, 0.0000, -82.7485, 1.0000},
		{50.0000, 0.0000, 0.0000, 50.0000, -1.0000, 2.0000, 2.3669},
		{50.0000, -1.0000, 2.0000, 50.0000, 0.0000, 0.0000, 2.3669},
		{50.0000, 2.4900, -0.0010, 50.0000, -2.4900, 0.0009, 7.1792},
		{50.0000, 2.4900, -0.0010, 50.0000, -2.4900, 0.0010, 7.1792},
		{50.0000, 2.4900, -0.0010, 50.0000, -2.4900, 0.0011, 7.2195},
		{50.0000, 2.4900, -0.0010, 50.0000, -2.4900, 0.0012, 7.2195},
		{50.0000, -0.0010, 2.4900, 50.0000, 0.0009, -2.4900, 4.8045},
		{50.0000, -0.0010, 2.4900, 50.0000, 0.0010, -2.4900, 4.8045},
		{50.0000, -0.0010, 2.4900, 50.0000, 0.0011, -2.4900, 4.7461},
		{50.0000, 2.5000, 0.0000, 50.0000, 0.0000, -2.5000, 4.3065},
		{50.0000, 2.5000, 0.0000, 73.0000, 25.0000, -18.0000, 27.1492},
		{50.0000, 2.5000, 0.0000, 61.0000, -5.0000, 29.0000, 22.8977},
		{50.0000, 2.5000, 0.0000, 56.0000, -27.0000, -3.0000, 31.9030},
		{50.0000, 2.5000, 0.0000, 58.0000, 24.0000, 15.0000, 19.4535},
		{50.0000, 2.5000, 0.0000, 50.0000, 3.1736, 0.5854, 1.0000},
		{50.0000, 2.5000, 0.0000, 50.0000, 3.2972, 0.0000, 1.0000},
		{50.0000, 2.5000, 0.0000, 50.0000, 1.8634, 0.5757, 1.0000},
		{50.0000, 2.5000, 0.0000, 50.0000, 3.2592, 0.3350, 1.0000},
		{60.2574, -34.0099, 36.2677, 60.4626, -34.1751, 39.4387, 1.2644},
		{63.0109, -31.0961, -5.8663, 62.8187, -29.7946, -4.0864, 1.2630},
		{61.2901, 3.7196, -5.3901, 61.4292, 2.2480, -4.9620, 1.8731},
		{35.0831, -44.1164, 3.7933, 35.0232, -40.0716, 1.5901, 1.8645},
		{22.7233, 20.0904, -46.6940, 23.0331, 14.9730, -42.5619, 2.0373},
		{36.4612, 47.8580, 18.3852, 36.2715, 50.5065, 21.2231, 1.4146},
		{90.8027, -2.0831, 1.4410, 91.1528, -1.6435, 0.0447, 1.4441},
		{90.9257, -0.5406, -0.9208, 88.6381, -0.8985, -0.7239, 1.5381},
		{6.7747, -0.2908, -2.4247, 5.8714, -0.0985, -2.2286, 0.6377},
		{2.0776, 0.0795, -1.1350, 0.9033, -0.0636, -0.5514, 0.9082},
	}
	for i, d := range data {
		a, b := [3]float64{d[0], d[1], d[2]}, [3]float64{d[3], d[4], d[5]}
		// The published values have four decimals.
		if got := deltaE2000(a, b); math.Abs(got-d[6]) > 1e-4 {
			t.Errorf("pair %d: ΔE00 %.6f, want %.4f", i+1, got, d[6])
		}
		if got := deltaE2000(b, a); math.Abs(got-d[6]) > 1e-4 {
			t.Errorf("pair %d reversed: ΔE00 %.6f, want %.4f", i+1, got, d[6])
		}
	}
}

// TestPaletteFloors measures every palette and fails when one drops below
// its recorded floor. The log is the measured table (go test -run
// PaletteFloors -v).
func TestPaletteFloors(t *testing.T) {
	var log strings.Builder
	for _, pl := range palettes() {
		bg := hexRGB(t, pl.p.Surface)
		var rgb [8][3]float64
		for i, c := range pl.p.Series {
			rgb[i] = hexRGB(t, c)
		}
		fmt.Fprintf(&log, "%s %s\n", pl.theme, pl.mode)
		var minDE [len(cvdSims)]float64
		for si, sim := range cvdSims {
			minDE[si] = math.Inf(1)
			fmt.Fprintf(&log, "  %-12s", sim.name)
			for i := range 7 {
				de := cvdDeltaE(sim, rgb[i], rgb[i+1])
				minDE[si] = math.Min(minDE[si], de)
				fmt.Fprintf(&log, " %d-%d %5.1f", i+1, i+2, de)
			}
			fmt.Fprintf(&log, "  (8-1 %5.1f)  min %7.4f\n", cvdDeltaE(sim, rgb[7], rgb[0]), minDE[si])
		}
		minC := math.Inf(1)
		fmt.Fprintf(&log, "  %-12s", "contrast")
		for i := range rgb {
			c := contrastRatio(rgb[i], bg)
			minC = math.Min(minC, c)
			fmt.Fprintf(&log, " %d %4.2f", i+1, c)
		}
		fmt.Fprintf(&log, "  min %6.4f\n", minC)

		var floor *paletteFloor
		for i := range paletteFloors {
			if f := &paletteFloors[i]; f.theme == pl.theme && f.mode == pl.mode {
				floor = f
			}
		}
		if floor == nil {
			t.Errorf("%s %s: no recorded floor", pl.theme, pl.mode)
			continue
		}
		for si, sim := range cvdSims {
			if minDE[si] < floor.deltaE[si] {
				t.Errorf("%s %s under %s: adjacent slots ΔE00 %.2f, below the floor %.1f",
					pl.theme, pl.mode, sim.name, minDE[si], floor.deltaE[si])
			}
			if floor.deltaE[si] < cvdFloorDeltaE {
				t.Errorf("%s %s under %s: floor %.1f is below cvdFloorDeltaE %.1f", pl.theme, pl.mode, sim.name, floor.deltaE[si], float64(cvdFloorDeltaE))
			}
		}
		if minC < floor.contrast {
			t.Errorf("%s %s: series contrast %.2f:1, below the floor %.2f:1", pl.theme, pl.mode, minC, floor.contrast)
		}
		if floor.contrast < seriesContrastFloor {
			t.Errorf("%s %s: contrast floor %.2f is below seriesContrastFloor %.2f", pl.theme, pl.mode, floor.contrast, float64(seriesContrastFloor))
		}
	}
	t.Log("\n" + log.String())
}
