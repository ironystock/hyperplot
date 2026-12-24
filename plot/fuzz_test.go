package plot

import (
	"bytes"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // zones with clock changes for FuzzRender, even without system zoneinfo
	"unicode/utf8"
)

// fuzzZones are the time zones FuzzRender picks from. The embedded tzdata
// makes the zones with daylight-saving changes load everywhere.
var fuzzZones = []*time.Location{
	time.FixedZone("odd", -(5*3600 + 30*60)),
	mustZone("America/New_York"),
	mustZone("Australia/Lord_Howe"),
}

func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// FuzzRender builds charts of every kind from fuzzed names, categories,
// values and options, and checks that rendering never panics and that
// any chart it accepts is well-formed XML with a valid tooltip payload
// and no non-finite numbers.
//
// flags picks the x kind, the mark kinds (on categories with
// flags/3%7 == 6, a waterfall alone; with flags/3%7 == 5, boxes; with
// flags/3%7 == 4 on time or numeric x, or on categories with flags&128, a
// candle with lines) and boolean options; shape
// picks the number of series (1–8) and points (0–11), and the layout
// options that depend on them: fixed X and Y domains, font size, bar
// width, legend mode, slots, tick counts and the time zone. Points cycle
// through a, b and c with a growing offset, so x values repeat, collide
// and fall outside fixed domains.
//
// Every chart has a RuleX, a SpanX and a SpanY over its own x and y
// values, and a RuleY. With opt bit 24 its dots and end dots take radii
// from b. With opt bit 25 it is drawn with EqualScale and X.NoLine, and
// on numeric x (or none) has a Shape of every kind of figure from a, b
// and c, filled with flags bit 8 and drawn over the data with flags bit
// 16. With opt bit 25, flags bit 128 and flags/3%7 == 3 (a condition no
// earlier seed meets) a Cells grid from a, b and c comes first, and only
// the dots and annotations stay beside it. On time or numeric x, flags
// bit 128 and flags/3%7 == 2 (likewise) put Bins in the place of the
// first one or two marks, beside the lines, areas and dots that follow.
//
// On categories, opt bit 10 sets X.WrapLabels, opt bit 12 an
// X.CategoryFormat that blanks some bands and adds a space or an en dash
// to others, and opt bit 14 an X.KeepTick (bits no earlier seed sets);
// labels the cascade spaced (whole, wrapped, staggered or truncated, not
// thinned) must then clear each other on each row.
//
// Each accepted chart is rendered again with cat as the Class of every
// data mark and annotation and of the chart itself, and a sparkline with
// it too: that may fail, but must not
// panic, and a chart it accepts must pass the same checks; a Class of
// spaces must change nothing.
func FuzzRender(f *testing.F) {
	f.Add("p50", "Mon", 1.0, 2.0, 3.0, uint8(0), uint32(0))
	f.Add(`<script>"&'`, "", math.NaN(), math.Inf(1), math.Inf(-1), uint8(1), uint32(1))
	f.Add("", "\x00\xff", 0.0, 0.0, 0.0, uint8(2), uint32(2))
	f.Add("\U0001F600 emoji", "日本", -1e300, 1e300, 5e-324, uint8(3), uint32(3))
	f.Add("a", "a", -5.0, 0.0, 5.0, uint8(255), uint32(0xffffffff))
	f.Add("x", "]]>", math.MaxFloat64, -math.MaxFloat64, 1.0, uint8(77), uint32(77))
	f.Add("eu-central", "region", 10.0, 20.0, 30.0, uint8(4), uint32(7+8*11+96*0b1111111)) // 8 series, 11 points, every option
	f.Add("live", "now", 1.7e9, 1.7e9+60, 1.7e9+125, uint8(1), uint32(3+8*5+96*0b11))      // fixed time and Y domains
	f.Add("tiny", "fs", 1.0, 2.0, 3.0, uint8(5), uint32(5+8*9+96*0b100))                   // small font, narrow chart
	// Times in the repeated hour after a fall-back (New York, 1:40 AM
	// EST) and in Lord Howe's repeated half hour.
	f.Add("fall back", "dst", 1793515200.0, 1793515201.0, 1793515202.0, uint8(1), uint32(8*5+96*(128+256*1)))
	f.Add("lord howe", "dst", 1775315700.0, 1775316600.0, 1775317500.0, uint8(1), uint32(8*6+96*(128+256*2)))
	// Two points an hour apart with one wall time, 1:40 AM EDT and EST
	// (both with the nanoseconds of b).
	f.Add("repeat", "dst", 1793511600.0, 1793515200.0, 2793515200.0, uint8(1), uint32(8*3+96*(128+256*1)))
	// Times in years -249 and 0, which RFC 3339 cannot write as keys.
	f.Add("n", "c", -7e10, -7e10, -7e10, uint8(1), uint32(16))
	f.Add("n", "c", -6.2e10, -6.2e10, -6.2e10, uint8(1), uint32(16))
	// A time domain under a microsecond wide (5 s + 5 ns to 5 s + 1 µs).
	f.Add("us", "span", 5.2, 5.7, 1000.0, uint8(1), uint32(2*8))
	// Categories "x\xfe1" and "x\xff1", which the metadata writes alike,
	// on a line and on bars.
	f.Add("x\xfe1", "x\xff", 1.0, 2.0, 3.0, uint8(2), uint32(2*8))
	f.Add("x\xfe1", "x\xff", 1.0, 2.0, 3.0, uint8(11), uint32(2*8))
	// Waterfalls: steps up and down with Stack set (ignored); totals, huge
	// and missing values, fixed domains and a pinned slot; an empty one.
	f.Add("cash", "step", 100.0, 30.0, -20.0, uint8(20), uint32(5*8))
	f.Add("cash", "", 1e300, -1e300, math.NaN(), uint8(41), uint32(7*8+96*0b100001))
	f.Add("e", "", 1.0, 2.0, 3.0, uint8(62), uint32(0))
	// Boxes: samples and summaries side by side with Stack set (ignored);
	// eight series with MinMax, missing and huge values, fixed domains and
	// pinned slots.
	f.Add("p50", "eu", 1.0, 2.0, 40.0, uint8(17), uint32(2+8*6))
	f.Add("box", "", math.NaN(), math.Inf(1), 1e300, uint8(59), uint32(7+8*11+96*0b100001))
	// Candles: on time x with a line in a fixed time domain, on numeric x
	// as OHLC bars and as wide bodies, and on categories with missing and
	// huge values and a pinned slot.
	f.Add("ACME", "MA", 1.7e9, 1.7e9+3600, 1.7e9+7200, uint8(13), uint32(2+8*11+96*0b10))
	f.Add("px", "", 1.0, 2.5, 60.0, uint8(12), uint32(1+8*9))
	f.Add("px", "", 0.0, 200.0, 640.5, uint8(12), uint32(1+8*2)) // bodies 24 px wide
	f.Add("fund", "day", math.NaN(), 1e300, -3.0, uint8(140), uint32(3+8*7+96*0b100001))
	// Classes: several names with extra spaces on a legend's keys and end
	// dots, a reserved one, and only spaces.
	f.Add("tor", " team-tor  rival ", 1.0, 2.0, 3.0, uint8(0), uint32(2+8*4+96*0b10000))
	f.Add("wf", "ok hp-s3", 1.0, -2.0, 3.0, uint8(20), uint32(8*4))
	f.Add("sp", "   ", 1.0, 2.0, 3.0, uint8(3), uint32(1+8*3))
	// Labeled dots among lines, where Dot.LabelsAvoidLines moves a label
	// (found by the fuzzer).
	f.Add("0", "0", 1.7e9, 1.7000006e9, 1.7000012e9, uint8(26), uint32(704643108))
	// Layout controls: type sizes, a square bar radius, hidden direct
	// labels and floor-band spans, on lines (with RuleX and SpanX), on
	// bars and on a waterfall.
	f.Add("p50", "lbl", 10.0, 20.0, 30.0, uint8(0), uint32(3+8*6+96*(0b1111<<16)))
	f.Add("q", "cat", -5.0, 12.0, -3.0, uint8(5), uint32(2+8*4+96*(0b1111<<16|0b100)))
	f.Add("cash", "step", 100.0, 1e6+7, -20.0, uint8(20), uint32(5*8+96*(0b1011<<16)))
	// A Dot label, a name and a category that are a dash themselves: by
	// point in one and two series, by x beside a line, and on categories.
	f.Add("–", "–", 1.0, 2.0, 3.0, uint8(15), uint32(8*3))
	f.Add("–", " – ", 1.0, 2.0, 3.0, uint8(25), uint32(1+8*3))
	f.Add("–", "x", 1.0, 2.0, 3.0, uint8(8), uint32(2+8*3))
	// Dot and end-dot radii: dots, lines and areas on numeric x at r 9, 16
	// and 23; in fixed domains with labels and points; on categories with
	// bubbles; and rejected (105 past 100, NaN).
	f.Add("goals", "saves", 1.0, 9.0, 3.0, uint8(6), uint32(3+8*7+96*(1<<24)))
	f.Add("edge", "dot", 0.0, 10.0, 5.0, uint8(9), uint32(4+8*6+96*(1<<24|1)))
	f.Add("x", "cat", 2.0, 0.25, 9.0, uint8(8), uint32(4+8*5+96*(1<<24|1<<20)))
	f.Add("big", "", 1.0, 105.0, 3.0, uint8(6), uint32(2+8*4+96*(1<<24)))
	f.Add("nan", "", 1.0, math.NaN(), 3.0, uint8(6), uint32(2+8*4+96*(1<<24)))
	// Bubbles: sized dots on numeric x with automatic domains (padded), on
	// time x with a fixed Max and Radius, on categories with a format, and
	// with missing, negative and huge sizes beside plain dots and lines.
	f.Add("eu", "Requests", 3.0, 40.0, 7.0, uint8(6), uint32(3+8*7+96*(1<<20)))
	f.Add("us", "n", 1.7e9, 1.7e9+600, 1.7e9+1200, uint8(7), uint32(2+8*6+96*(1<<20|1<<21|1<<22)))
	f.Add("x", "cat", 2.0, -1.0, 9.0, uint8(8), uint32(4+8*5+96*(1<<20|1<<23|0b100001)))
	f.Add("y", "", math.NaN(), 1e300, -4.0, uint8(0), uint32(5+8*11+96*(1<<20|1<<21)))
	// A size label of a control character, which XML drops: the part
	// label falls back to "Size", so the table's part column still joins.
	f.Add("0", "\x10", -17.0, -134.57142857142858, 98.0, uint8(6), uint32(100663312))
	// Shapes and EqualScale (opt bit 25): on numeric x with fixed
	// domains, wide and tall; filled; with missing and huge values; and
	// on time x, where both are rejected.
	f.Add("rink", "boards", -40.0, 40.0, 100.0, uint8(0), uint32(3+8*6+96*(1<<25|1)))
	f.Add("rink", "ice", 5.0, 30.0, -60.0, uint8(9), uint32(2+8*5+96*(1<<25|1)))
	f.Add("x", "", math.NaN(), 1e300, -1e300, uint8(6), uint32(1+8*3+96*(1<<25|1)))
	// EqualScale on domains whose equal plot is under 1 px wide: the plot
	// stops at 1 px, not at an empty box (§4.2).
	f.Add("0", "0", 1.3600000688e+10, 1.70000006e+09, 1.700000186e+09, uint8(111), uint32(3221225577))
	f.Add("t", "", 1.7e9, 1.7e9+60, 1.7e9+120, uint8(1), uint32(1+8*3+96*(1<<25|1)))
	// Cells with dots and an over-shape (flags 156: numeric x, over), drawn
	// with EqualScale: without fixed domains (rejected), with them, with
	// missing and huge values, and on time x (flags 157, rejected).
	f.Add("heat", "rate", 0.0, 5.0, 0.0, uint8(156), uint32(3+8*6+96*(1<<25)))
	f.Add("heat", "rate", -100.0, 10.0, -45.0, uint8(156), uint32(3+8*7+96*(1<<25|1)))
	f.Add("x", "", math.NaN(), 1e300, -1e300, uint8(135), uint32(1+8*5+96*(1<<25)))
	f.Add("t", "", 1.7e9, 1.7e9+60, 1.7e9+120, uint8(157), uint32(1+8*3+96*(1<<25)))
	// Bins (flags 132 and 153: numeric x, 133 and 154: time x, with bit 8 a
	// line at the centers): several series in a wide fixed domain and
	// stacked; half-hour buckets across New York's fall-back; days;
	// missing and huge values; narrow intervals far from zero.
	f.Add("ok", "err", 0.0, 10.0, 40.0, uint8(132), uint32(2+8*6))
	f.Add("ok", "err", -30.0, 10.0, 40.0, uint8(153), uint32(3+8*9+96*1))
	f.Add("ok", "err", 1793505600.0, 1800.0, 700.0, uint8(133), uint32(1+8*9+96*(128+256*1)))
	f.Add("day", "", 1793491200.0, 86400.0, 300.0, uint8(154), uint32(2+8*5))
	f.Add("x", "", 1.7e9, 0.1, math.NaN(), uint8(132), uint32(1+8*11))
	f.Add("x", "", 1e300, -1e299, 5e-324, uint8(174), uint32(3+8*7))
	// Time bins in a fixed domain whose ends are one instant.
	f.Add("Mon", "– Q", 0.001, 5.0, 1e+12, uint8(196), uint32(243002480))
	f.Add("1", "x<&>", -10000.0, 1.0, 0.0, uint8(154), uint32(1277117104))
	f.Add("a b", "p50", 0.001, 0.5, 1e+06, uint8(238), uint32(2328974536))
	// Band tick options: wrapped labels at 366×220 (categories "10–20 ft
	// 0" and on), staggered one-word labels with blanked, wrapped and
	// kept bands, and all three at a large tick size.
	f.Add("0–10 ft", "10–20 ft ", 1.0, 170.0, 316.0, uint8(2), uint32(7+8*8+96*(1<<10)))
	f.Add("Backhand", "Deflected", 1.0, 170.0, 316.0, uint8(11), uint32(7+8*8+96*(1<<10|1<<12|1<<14)))
	f.Add("Wrap-around", "Tip-in", 2.0, 230.0, 590.0, uint8(2), uint32(3+8*11+96*(1<<10|1<<12|1<<14|1<<16)))
	f.Fuzz(func(t *testing.T, name, cat string, a, b, c float64, flags uint8, shape uint32) {
		vals := [3]float64{a, b, c}
		at := func(i int) float64 { return vals[i%3] + float64(i/3) }
		nSeries, nPts, opt := 1+int(shape%8), int(shape/8%12), shape/96
		xKind := flags % 3

		var x Values
		switch xKind {
		case 0:
			fs := make(Floats, nPts)
			for i := range fs {
				fs[i] = at(i)
			}
			x = fs
		case 1:
			ts := make(Times, nPts)
			for i := range ts {
				ts[i] = time.Unix(int64(at(i))%1e11, int64(math.Abs(at(i+1)))%1e9)
			}
			x = ts
		default:
			cs := make(Categories, nPts)
			for i := range cs {
				cs[i] = cat + strconv.Itoa(i)
			}
			if nPts > 0 {
				cs[0] = name
				if strings.HasPrefix(name, cat) {
					cs[0] = "#" + name // keep categories unique for bars
				}
			}
			x = cs
		}
		var marks []Mark
		for s := range nSeries {
			y := make([]float64, nPts)
			for i := range y {
				y[i] = at(i + s)
			}
			sname := name
			if s > 0 {
				sname = cat + " " + strconv.Itoa(s)
			}
			slot := 0
			if opt&32 != 0 {
				slot = 8 - s
			}
			kinds := 3
			if xKind == 2 {
				kinds = 4
			}
			switch (int(flags)/3 + s) % kinds {
			case 0:
				marks = append(marks, Line{Name: sname, X: x, Y: y, Curve: Curve(s % 3), Points: flags&8 != 0, Slot: slot})
			case 1:
				var base []float64
				if flags&8 != 0 {
					base = make([]float64, nPts)
					for i := range base {
						base[i] = at(i + 2)
					}
				}
				marks = append(marks, Area{Name: sname, X: x, Y: y, Base: base, Slot: slot})
			case 2:
				var labels []string
				if nPts > 0 && flags&8 != 0 {
					labels = make([]string, nPts)
					for i := range labels {
						labels[i] = []string{name, cat, ""}[i%3]
					}
				}
				// Bubbles (W4): sizes from the values, so some are missing,
				// negative, huge or 0, every fourth 0, and the fourth
				// series plain beside them.
				var size []float64
				if opt&(1<<20) != 0 && s != 3 {
					size = make([]float64, nPts)
					for i := range size {
						if size[i] = at(i + s + 1); i%4 == 3 {
							size[i] = 0
						}
					}
				}
				marks = append(marks, Dot{Name: sname, X: x, Y: y, Labels: labels, Slot: slot, Size: size})
			default:
				marks = append(marks, Bar{Name: sname, X: x.(Categories), Y: y, Slot: slot})
			}
		}
		// A waterfall is drawn alone, with the rule. Its condition is one
		// no earlier seed meets, so they still make the charts they made.
		if xKind == 2 && flags/3%7 == 6 {
			y := make([]float64, nPts)
			var totals []bool
			if flags&8 != 0 {
				totals = make([]bool, nPts)
			}
			for i := range y {
				if y[i] = at(i); i%2 == 1 {
					y[i] = -y[i]
				}
				if totals != nil {
					totals[i] = i%3 == 0
				}
			}
			slot := 0
			if opt&32 != 0 {
				slot = 8
			}
			marks = []Mark{Waterfall{Name: name, X: x.(Categories), Y: y, Totals: totals, Slot: slot}}
		}
		// Boxes share a chart only with boxes and the rule: from samples
		// (even series: 0 to 5 values and every fourth a far one, so empty
		// samples, one-sample boxes and outliers occur) or from summaries
		// (odd series, out of order where the middle value is off).
		if xKind == 2 && flags/3%7 == 5 {
			marks = marks[:0]
			for s := range nSeries {
				sname := name
				if s > 0 {
					sname = cat + " " + strconv.Itoa(s)
				}
				bx := Box{Name: sname, X: x.(Categories), MinMax: flags&8 != 0}
				if opt&32 != 0 {
					bx.Slot = 8 - s
				}
				if s%2 == 0 {
					bx.Samples = make([][]float64, nPts)
					for i := range bx.Samples {
						smp := make([]float64, (i+s)%6)
						for j := range smp {
							smp[j] = at(i + j + s)
						}
						if i%4 == 3 {
							smp = append(smp, at(i)*1e3)
						}
						bx.Samples[i] = smp
					}
				} else {
					bx.Stats = make([]BoxStats, nPts)
					for i := range bx.Stats {
						v := at(i + s)
						bx.Stats[i] = BoxStats{v, v + 1, at(i + s + 1), v + 3, v + 4}
					}
				}
				marks = append(marks, bx)
			}
		}
		// A candle shares a chart with lines and the rule: its prices come
		// from the values, with every fifth candle's high and low swapped
		// (out of order, so not drawn) and a missing value wherever a, b
		// or c is one. Its condition is one no earlier seed meets.
		if flags/3%7 == 4 && (xKind != 2 || flags&128 != 0) {
			cd := Candle{Name: name, X: x}
			if opt&32 != 0 {
				cd.Slot = 8
			}
			for i := range nPts {
				o, c := at(i), at(i+1)
				h, l := math.Max(o, c)+float64(i%3), math.Min(o, c)-float64(i%2)
				if i%5 == 4 {
					h, l = l, h
				}
				cd.Open, cd.High, cd.Low, cd.Close = append(cd.Open, o), append(cd.High, h), append(cd.Low, l), append(cd.Close, c)
			}
			lines := []Mark{cd}
			for _, m := range marks[1:] {
				if ln, ok := m.(Line); ok {
					lines = append(lines, ln)
				}
			}
			marks = lines
		}
		// Bins, with nPts intervals from a, |b| wide, whose values are the
		// series': one, or two when more series follow, with flags bit 8 a
		// line at their centers too. Its condition is one no earlier seed
		// meets.
		if xKind != 2 && flags&128 != 0 && flags/3%7 == 2 {
			var edges, mids Values
			if xKind == 0 {
				fs, ms := make(Floats, nPts+1), make(Floats, nPts)
				for i := range fs {
					fs[i] = a + math.Abs(b)*float64(i)
				}
				for i := range ms {
					ms[i] = (fs[i] + fs[i+1]) / 2
				}
				edges, mids = fs, ms
			} else {
				ts, ms := make(Times, nPts+1), make(Times, nPts)
				step := time.Duration(max(1, int64(math.Abs(b))%1e8)) * time.Second
				for i := range ts {
					ts[i] = time.Unix(int64(a)%1e11, 0).Add(time.Duration(i) * step)
				}
				for i := range ms {
					ms[i] = ts[i].Add(step / 2)
				}
				edges, mids = ts, ms
			}
			for s := range min(2, len(marks)) {
				y := make([]float64, nPts)
				for i := range y {
					y[i] = math.Mod(at(i+s+1), 1000) - float64(20*(i%3))
				}
				bn := Bins{Name: name, Edges: edges, Y: y}
				if s > 0 {
					bn.Name = cat
				}
				if opt&32 != 0 {
					bn.Slot = 8 - s
				}
				marks[s] = bn
			}
			if flags&8 != 0 && len(marks) > 2 {
				marks[2] = Line{Name: cat + " 2", X: mids, Y: make([]float64, nPts)}
			}
		}
		// Annotations on the chart's x kind: a rule at every x value; a
		// range from each x value to the next, so some are reversed, equal
		// or missing (on categories, to the category before, past the
		// start, or an unknown one); and a y range from a to c, which may
		// be reversed or missing too.
		if x != nil {
			labels := make([]string, nPts)
			for i := range labels {
				labels[i] = []string{name, cat, ""}[i%3]
			}
			var to Values
			switch x := x.(type) {
			case Floats:
				fs := make(Floats, nPts)
				for i := range fs {
					fs[i] = at(i + 1)
				}
				to = fs
			case Times:
				ts := make(Times, nPts)
				for i := range ts {
					ts[i] = x[(i+1)%nPts]
				}
				to = ts
			case Categories:
				cs := make(Categories, nPts)
				for i := range cs {
					cs[i] = x[(nPts-1-i)%nPts]
				}
				if nPts > 2 {
					cs[1] = cat + "?"
				}
				to = cs
			}
			// Floor bands (SpanX.Height), from 0 to past the plot's height.
			var height float64
			if opt&(1<<19) != 0 {
				if height = math.Abs(math.Mod(b, 400)); math.IsNaN(height) {
					height = 0
				}
			}
			marks = append(marks, RuleX{X: x, Labels: labels}, SpanX{From: x, To: to, Labels: labels, Height: height})
		}
		marks = append(marks, SpanY{From: a, To: c, Label: cat}, RuleY{Y: b, Label: name})
		// A Shape of every figure, some not drawn (reversed arcs,
		// negative radii, missing values, the zero Figure); on time or
		// category x it is rejected.
		if opt&(1<<25) != 0 {
			marks = append(marks, Shape{
				Figures: []Figure{
					ShapeLine(a, b, c, a), ShapeCircle(b, c, math.Abs(a)), ShapeArc(a, b, c, a, b),
					ShapeArc(c, a, math.Abs(b), c, c+math.Mod(math.Abs(a), 400)), ShapeRect(a, b, c, a, b),
					{},
				},
				Fill: flags&8 != 0, Label: name, Over: flags&16 != 0,
			})
		}
		// Cells, first, sharing the chart with the dots and
		// annotations only: a grid from a, b and c with values from them
		// (so some missing, huge or on a threshold), texts on some cells,
		// and thresholds from b, which may be missing or out of order. On
		// time or category x it is rejected.
		if opt&(1<<25) != 0 && flags&128 != 0 && flags/3%7 == 3 {
			cols := 1 + nPts%4
			vals := make([]float64, cols*(1+nPts%3))
			texts := make([]string, len(vals))
			for i := range vals {
				vals[i] = at(i)
				texts[i] = []string{"", name, cat}[i%3]
			}
			cl := Cells{
				Name: cat, X0: a, Y0: c, Size: math.Abs(b), Cols: cols, Values: vals, Texts: texts,
				Thresholds: []float64{b, b + 1 + math.Abs(math.Mod(a, 100))},
			}
			kept := []Mark{cl}
			for _, m := range marks {
				switch m.(type) {
				case Line, Area, Bar, Waterfall, Box, Candle:
				default:
					kept = append(kept, m)
				}
			}
			marks = kept
		}
		// Dot, point-dot and end-dot radii, one per mark from b: some
		// rejected (NaN, under 0.5, past 100), some past a bubble (ignored
		// there), some wider than the clip's default overhang.
		if opt&(1<<24) != 0 {
			for i, m := range marks {
				r := math.Mod(math.Abs(b)+float64(7*i), 110)
				switch m := m.(type) {
				case Line:
					m.EndRadius, m.PointRadius = r, r
					marks[i] = m
				case Area:
					m.EndRadius = r
					marks[i] = m
				case Dot:
					m.Radius = r
					marks[i] = m
				}
			}
		}

		ch := &Chart{
			Title: name, Description: cat, Marks: marks,
			Stack: flags&16 != 0, Standalone: flags&32 != 0, ShowTitle: flags&64 != 0,
			Width: 50 + math.Mod(math.Abs(c), 1000), Height: 50 + math.Mod(math.Abs(b), 500),
			X: Axis{Label: cat, Hide: flags&128 != 0},
			Y: Axis{Label: name, Unit: cat},
		}
		if math.IsNaN(ch.Width) {
			ch.Width = 0
		}
		if math.IsNaN(ch.Height) {
			ch.Height = 0
		}
		if opt&1 != 0 && valid(a) && valid(b) {
			ch.Y.Domain = [2]float64{a, b}
			ch.X.Domain = [2]float64{b, c}
		}
		if opt&2 != 0 {
			t0 := time.Unix(int64(a)%1e11, 0)
			ch.X.TimeDomain = [2]time.Time{t0, t0.Add(time.Duration(int64(c)%1e6) * time.Second)}
		}
		if opt&4 != 0 {
			ch.FontSize = 4 + float64(shape>>24%93) // 4..96
		}
		if opt&8 != 0 {
			ch.BarWidth = 1 + math.Mod(math.Abs(a), 100)
		}
		if math.IsNaN(ch.BarWidth) {
			ch.BarWidth = 0
		}
		ch.Legend = LegendMode(opt >> 4 % 3)
		// The layout controls: a size for each kind of text (zero or
		// 4–96, so the chart still renders), a bar radius (negative ones
		// square, a few past 96 rejected) and hidden direct labels.
		if opt&(1<<16) != 0 {
			h := shape * 2654435761 // spread shape's bits over each size
			size := func(k uint) float64 {
				v := (h >> k) % 100
				if v < 7 {
					return 0
				}
				return float64(4 + (v-7)%93)
			}
			ch.TypeSizes = TypeSizes{
				Tick: size(0), AxisLabel: size(5), RuleLabel: size(10),
				DotLabel: size(15), DirectLabel: size(20), Legend: size(25),
			}
		}
		if opt&(1<<17) != 0 {
			if ch.BarRadius = math.Mod(c, 100); math.IsNaN(ch.BarRadius) {
				ch.BarRadius = SquareCorners
			}
		}
		if opt&(1<<18) != 0 {
			ch.DirectLabels = DirectLabelsHide
		}
		// The bubble scale (W4): a label and unit from the text, and a Max
		// and Radius from the values, some of them rejected (negative,
		// NaN, ±Inf, a radius past 1000).
		if opt&(1<<20) != 0 {
			ch.Bubble = BubbleScale{Label: cat, Unit: name}
			if opt&(1<<21) != 0 {
				ch.Bubble.Max = math.Abs(a) / 3
			}
			if opt&(1<<22) != 0 {
				ch.Bubble.Radius = math.Mod(math.Abs(c), 1100)
			}
			if opt&(1<<23) != 0 {
				ch.Bubble.Format = func(v float64) string { return name + strconv.FormatFloat(v, 'g', 3, 64) }
			}
		}
		if opt&(1<<25) != 0 {
			ch.EqualScale, ch.X.NoLine = true, true
		}
		if xKind == 2 {
			ch.X.WrapLabels = opt&(1<<10) != 0
			if opt&(1<<12) != 0 {
				ch.X.CategoryFormat = func(c string) string {
					switch len(c) % 3 {
					case 0:
						return ""
					case 1:
						return c + " " + name
					}
					return name + "–" + c
				}
			}
			if opt&(1<<14) != 0 {
				ch.X.KeepTick = func(c string) bool { return len(c)%2 == 0 || strings.HasPrefix(c, name) }
			}
		}
		if opt&64 != 0 {
			ch.X.Ticks, ch.Y.Ticks = int(shape>>20%30), int(shape>>25%30)
			ch.ID = "c-" + strconv.Itoa(int(shape))
		}
		if opt&128 != 0 {
			// A fixed odd offset, and zones whose clocks change (Lord Howe
			// by 30 minutes), so ticks near a transition are reachable.
			ch.Location = fuzzZones[opt>>8%uint32(len(fuzzZones))]
		}

		out, err := ch.Render()
		if err != nil {
			return
		}
		inputs := func() string {
			return strconv.Quote(name) + " " + strconv.Quote(cat) + " " +
				strconv.FormatFloat(a, 'g', -1, 64) + " " + strconv.FormatFloat(b, 'g', -1, 64) + " " +
				strconv.FormatFloat(c, 'g', -1, 64) + " flags=" + strconv.Itoa(int(flags)) + " shape=" + strconv.Itoa(int(shape))
		}
		if _, err := parseSVG(out); err != nil {
			t.Fatalf("inputs %s: %v\n%s", inputs(), err, out)
		}
		if s := string(out); strings.Contains(s, "NaN") || strings.Contains(s, "Inf") {
			if !strings.Contains(name+cat, "NaN") && !strings.Contains(name+cat, "Inf") {
				t.Fatalf("inputs %s: output contains a non-finite number\n%s", inputs(), out)
			}
		}
		table, err := ch.Table()
		if err != nil {
			t.Fatalf("inputs %s: Table failed where Render succeeded: %v", inputs(), err)
		}
		// The wire spec's MUSTs hold for any input: the geometry
		// attributes parse, every row has a key in the x domain, the table
		// has a row per key, no raw CR, no transform where the slide moves
		// things, and every id is unique (speccheck_test.go).
		if v := checkSpec(out, []byte(table)); len(v) > 0 {
			t.Fatalf("inputs %s: spec violations:\n%s\n%s\n%s", inputs(), strings.Join(v, "\n"), out, table)
		}
		// Distinct times read differently in tooltips, keyboard readings
		// and table rows (Axis.TimeValueFormat), also in the hour a zone
		// repeats when its clocks go back.
		if xKind == 1 {
			const open, end = `<metadata class="hp-tips">`, `</metadata>`
			s := string(out)
			if i := strings.Index(s, open); i >= 0 {
				var tips wireTipsPayload
				body, _, _ := strings.Cut(s[i+len(open):], end)
				if err := json.Unmarshal([]byte(body), &tips); err != nil {
					t.Fatalf("inputs %s: %v", inputs(), err)
				}
				if tips.Mode == "x" {
					seen := map[string]string{}
					for _, r := range tips.Rows {
						if k, ok := seen[*r.T]; ok && k != *r.K {
							t.Fatalf("inputs %s: rows %s and %s both read %q", inputs(), k, *r.K, *r.T)
						}
						seen[*r.T] = *r.K
					}
				}
			}
		}
		// Ticks lie inside the domain, so their labels sit over the plot
		// (an hour early in a repeated DST hour, they ran off the chart).
		if p, err := newPlan(ch); err == nil {
			for _, tk := range p.xTicks {
				if tk.v < p.l-0.01 || tk.v > p.r+0.01 {
					t.Fatalf("inputs %s: x tick %q at %v is outside the plot [%v, %v]", inputs(), tk.text, tk.v, p.l, p.r)
				}
				if (tk.row != 0 || tk.line2 != "") && !ch.X.WrapLabels {
					t.Fatalf("inputs %s: x tick %q wrapped or staggered without WrapLabels", inputs(), tk.text)
				}
			}
			// Spaced labels (X.WrapLabels) were checked row by row, and
			// are not thinned again: they must clear each other on each
			// row.
			if p.xSpaced {
				if msg := crowdedTicks(p.xTicks, math.Max(minLabelGap, p.fTick)); msg != "" {
					t.Fatalf("inputs %s: %s", inputs(), msg)
				}
			}
		}
		// Dot.LabelsAvoidLines (opt-in, Go-only) moves dot labels off the
		// lines but draws the same ones: rendered again with it set on
		// every labeled Dot, the output stays well-formed and within the
		// spec, with as many dot labels.
		avoiding := *ch
		avoiding.Marks = make([]Mark, len(ch.Marks))
		copy(avoiding.Marks, ch.Marks)
		labeled := false
		for i, m := range avoiding.Marks {
			if d, ok := m.(Dot); ok && d.Labels != nil {
				d.LabelsAvoidLines, labeled = true, true
				avoiding.Marks[i] = d
			}
		}
		if labeled {
			out3, err := avoiding.Render()
			if err != nil {
				t.Fatalf("inputs %s: with LabelsAvoidLines: %v", inputs(), err)
			}
			p3, err := parseSVG(out3)
			if err != nil {
				t.Fatalf("inputs %s: with LabelsAvoidLines: %v\n%s", inputs(), err, out3)
			}
			if p1, _ := parseSVG(out); p3.classes["hp-dot-label"] != p1.classes["hp-dot-label"] {
				t.Fatalf("inputs %s: %d dot labels with LabelsAvoidLines, %d without", inputs(), p3.classes["hp-dot-label"], p1.classes["hp-dot-label"])
			}
			if v := checkSpec(out3, []byte(table)); len(v) > 0 {
				t.Fatalf("inputs %s: with LabelsAvoidLines: spec violations:\n%s\n%s", inputs(), strings.Join(v, "\n"), out3)
			}
			// Not just as many: the same labels, in the same order, as the
			// option moves labels but never drops or adds one. (Where a
			// moved label may lie across a rule line is checked by brute
			// force in TestDotLabelsAvoidLinesRandom, whose labels are
			// unique, so that each can be found by its text.)
			q1, err1 := newPlan(ch)
			q3, err3 := newPlan(&avoiding)
			if err1 == nil && err3 == nil {
				l1, _ := q1.placeDotLabels()
				l3, _ := q3.placeDotLabels()
				same := len(l1) == len(l3)
				for i := 0; same && i < len(l1); i++ {
					same = l1[i].text == l3[i].text
				}
				if !same {
					t.Fatalf("inputs %s: dot labels %+v with LabelsAvoidLines, %+v without", inputs(), l3, l1)
				}
			}
			// Dot.LabelFormat (Go-only) changes the drawn text alone:
			// rendered again with one on every labeled Dot (blanking some
			// labels, cutting some mid-rune, adding invalid UTF-8 and markup
			// to others), the output stays well-formed and within the
			// spec, everything but the dot labels is the same, the table
			// is the same, and the dot labels are those of Labels holding
			// the formatted text.
			format := func(i int, l string) string {
				switch i % 4 {
				case 0:
					return ""
				case 1:
					return l[:len(l)/2]
				case 2:
					return l + "\xff<&"
				}
				return l
			}
			formatted, premapped := *ch, *ch
			formatted.Marks, premapped.Marks = slices.Clone(ch.Marks), slices.Clone(ch.Marks)
			for i, m := range ch.Marks {
				if d, ok := m.(Dot); ok && d.Labels != nil {
					d.LabelFormat = format
					formatted.Marks[i] = d
					d.LabelFormat, d.Labels = nil, make([]string, len(d.Labels))
					for j, l := range m.(Dot).Labels {
						if l != "" {
							d.Labels[j] = validText(format(j, l))
						}
					}
					premapped.Marks[i] = d
				}
			}
			out4, err := formatted.Render()
			if err != nil {
				t.Fatalf("inputs %s: with LabelFormat: %v", inputs(), err)
			}
			if _, err := parseSVG(out4); err != nil {
				t.Fatalf("inputs %s: with LabelFormat: %v\n%s", inputs(), err, out4)
			}
			if v := checkSpec(out4, []byte(table)); len(v) > 0 {
				t.Fatalf("inputs %s: with LabelFormat: spec violations:\n%s\n%s", inputs(), strings.Join(v, "\n"), out4)
			}
			if stripDotLabels(out4) != stripDotLabels(out) {
				t.Fatalf("inputs %s: LabelFormat changed more than the dot labels:\n%s\n%s", inputs(), out, out4)
			}
			if table4, err := formatted.Table(); err != nil || table4 != table {
				t.Fatalf("inputs %s: LabelFormat changed the table (%v):\n%s\n%s", inputs(), err, table, table4)
			}
			out5, err := premapped.Render()
			if err != nil {
				t.Fatalf("inputs %s: with formatted Labels: %v", inputs(), err)
			}
			if a, b := dotLabelEls(out4), dotLabelEls(out5); !slices.Equal(a, b) {
				t.Fatalf("inputs %s: dot labels %q with LabelFormat, %q with its text as Labels", inputs(), a, b)
			}
		}
		// Dot.ValueFormat (Go-only) changes the values the dots read out:
		// one returning the value Y.Format and Y.Unit write changes no
		// byte of the chart or its table, and one that blanks some values,
		// cuts others mid-rune and adds invalid UTF-8 and markup keeps the
		// chart well-formed and within the spec, its own table included
		// (part cells joining to the values).
		if q, err := newPlan(ch); err == nil && slices.ContainsFunc(ch.Marks, func(m Mark) bool { _, ok := m.(Dot); return ok }) {
			// A unit of invalid UTF-8 reads the same both ways, but the
			// tooltip JSON spells its U+FFFD differently (\ufffd for the
			// invalid bytes, the character once validText has made it).
			if utf8.ValidString(ch.Y.Unit) {
				same := withValueFormat(ch, func(_ int, v float64) string { return q.yValue(v) })
				if out6, err := same.Render(); err != nil || !bytes.Equal(out6, out) {
					t.Fatalf("inputs %s: an identity ValueFormat changed the chart (%v):\n%s\n%s", inputs(), err, out, out6)
				}
				if table6, err := same.Table(); err != nil || table6 != table {
					t.Fatalf("inputs %s: an identity ValueFormat changed the table (%v):\n%s\n%s", inputs(), err, table, table6)
				}
			}
			valued := withValueFormat(ch, func(i int, v float64) string {
				s := q.yValue(v)
				switch i % 4 {
				case 0:
					return ""
				case 1:
					return s[:len(s)/2]
				case 2:
					return s + "\xff<&" + name
				}
				return s
			})
			out7, err := valued.Render()
			if err != nil {
				t.Fatalf("inputs %s: with ValueFormat: %v", inputs(), err)
			}
			if _, err := parseSVG(out7); err != nil {
				t.Fatalf("inputs %s: with ValueFormat: %v\n%s", inputs(), err, out7)
			}
			table7, err := valued.Table()
			if err != nil {
				t.Fatalf("inputs %s: ValueFormat table: %v", inputs(), err)
			}
			if v := checkSpec(out7, []byte(table7)); len(v) > 0 {
				t.Fatalf("inputs %s: with ValueFormat: spec violations:\n%s\n%s\n%s", inputs(), strings.Join(v, "\n"), out7, table7)
			}
		}
		// Dot.OmitMissing (Go-only) leaves a Dot out of the tooltip rows of
		// modes x and band where it has no plotted point: false changes no
		// byte, and true, on the Dots that shape picks, changes the tooltip
		// payload alone, whose rows are the old ones less those Dots' "–"
		// entries (matched by slot, which is unique), each row keeping an
		// entry, and keeps the chart and its own table within the spec.
		if slices.ContainsFunc(ch.Marks, func(m Mark) bool { _, ok := m.(Dot); return ok }) {
			if off, err := withOmitMissing(ch, false).Render(); err != nil || !bytes.Equal(off, out) {
				t.Fatalf("inputs %s: OmitMissing false changed the chart (%v):\n%s\n%s", inputs(), err, out, off)
			}
			omitted := *ch
			omitted.Marks = slices.Clone(ch.Marks)
			for i, m := range omitted.Marks {
				if d, ok := m.(Dot); ok && shape>>(i%32)&1 == 0 {
					d.OmitMissing = true
					omitted.Marks[i] = d
				}
			}
			out8, err := omitted.Render()
			if err != nil {
				t.Fatalf("inputs %s: with OmitMissing: %v", inputs(), err)
			}
			table8, err := omitted.Table()
			if err != nil || table8 != table {
				t.Fatalf("inputs %s: OmitMissing changed the table (%v):\n%s\n%s", inputs(), err, table, table8)
			}
			if a, b := tipsPayload.ReplaceAll(out, nil), tipsPayload.ReplaceAll(out8, nil); !bytes.Equal(a, b) {
				t.Fatalf("inputs %s: OmitMissing changed the chart outside its tooltip payload:\n%s\n%s", inputs(), out, out8)
			}
			q, err := newPlan(&omitted)
			if err != nil {
				t.Fatalf("inputs %s: OmitMissing plan: %v", inputs(), err)
			}
			slots := map[int]bool{}
			for _, s := range q.series {
				if s.omitMissing {
					slots[s.slot] = true
				}
			}
			before, after := tipEntries(t, out), tipEntries(t, out8)
			for i, row := range before {
				row = slices.DeleteFunc(row, func(e tipEntry) bool { return slots[e.slot] && e.value == missing })
				if i >= len(after) || !slices.Equal(after[i], row) || len(row) == 0 && len(before[i]) > 0 {
					t.Fatalf("inputs %s: with OmitMissing, row %d reads\n%v\nwant %v\n%s", inputs(), i, after, row, out8)
				}
			}
			if len(after) != len(before) {
				t.Fatalf("inputs %s: OmitMissing changed the rows from %d to %d", inputs(), len(before), len(after))
			}
			if v := checkSpec(out8, []byte(table8)); len(v) > 0 {
				t.Fatalf("inputs %s: with OmitMissing: spec violations:\n%s\n%s\n%s", inputs(), strings.Join(v, "\n"), out8, table8)
			}
			// Dot.Above draws a Dot's series group in g.hp-marks.hp-above,
			// straight before g.hp-labels: false changes no byte, and true,
			// on the Dots that shape picks, moves their groups unchanged
			// (movedAbove) and changes nothing else, the table and the
			// tooltip payload included, and keeps the chart within the
			// spec.
			if off, err := withAbove(ch, false).Render(); err != nil || !bytes.Equal(off, out) {
				t.Fatalf("inputs %s: Above false changed the chart (%v):\n%s\n%s", inputs(), err, out, off)
			}
			above := *ch
			above.Marks = slices.Clone(ch.Marks)
			for i, m := range above.Marks {
				if d, ok := m.(Dot); ok && shape>>((i+16)%32)&1 == 0 {
					d.Above = true
					above.Marks[i] = d
				}
			}
			out9, err := above.Render()
			if err != nil {
				t.Fatalf("inputs %s: with Above: %v", inputs(), err)
			}
			table9, err := above.Table()
			if err != nil || table9 != table {
				t.Fatalf("inputs %s: Above changed the table (%v):\n%s\n%s", inputs(), err, table, table9)
			}
			if want := movedAbove(t, &above, out); !bytes.Equal(out9, want) {
				t.Fatalf("inputs %s: Above did more than move the Dots' groups:\n got %s\nwant %s", inputs(), out9, want)
			}
			if v := checkSpec(out9, []byte(table9)); len(v) > 0 {
				t.Fatalf("inputs %s: with Above: spec violations:\n%s\n%s\n%s", inputs(), strings.Join(v, "\n"), out9, table9)
			}
			// Dot.Classes and Keys (Dot, Bar and Waterfall), on the marks
			// that shape picks, with the fuzzed name as the key of every
			// other point: they add the classes to circles and labels,
			// data-hp-key to circles, bars and steps, p to mode xy rows and
			// the entries' point keys to rows of modes x and band, and
			// nothing else (stripPointKeys gives back the chart without
			// them); the table is unchanged and the chart stays within the
			// spec.
			keyed := withPointKeys(ch, name, func(i int) bool { return shape>>((i+8)%32)&1 == 1 })
			out10, err := keyed.Render()
			if err != nil {
				t.Fatalf("inputs %s: with Classes and Keys: %v", inputs(), err)
			}
			table10, err := keyed.Table()
			if err != nil || table10 != table {
				t.Fatalf("inputs %s: Classes and Keys changed the table (%v):\n%s\n%s", inputs(), err, table, table10)
			}
			if got := stripPointKeys(out10); !bytes.Equal(got, out) {
				t.Fatalf("inputs %s: Classes and Keys did more than add classes and keys:\n got %s\nwant %s", inputs(), got, out)
			}
			if v := checkSpec(out10, []byte(table10)); len(v) > 0 {
				t.Fatalf("inputs %s: with Classes and Keys: spec violations:\n%s\n%s\n%s", inputs(), strings.Join(v, "\n"), out10, table10)
			}
			// Dot.Symbol and Symbols, on the Dots that shape picks (not the
			// bubbles, where they are an error): the table is unchanged and
			// the chart stays within the spec, the d of every symbol
			// included.
			symbols := withSymbols(keyed, int(shape>>20&15), func(i int) bool { return shape>>((i+12)%32)&1 == 1 })
			out12, err := symbols.Render()
			if err != nil {
				t.Fatalf("inputs %s: with symbols: %v", inputs(), err)
			}
			table12, err := symbols.Table()
			if err != nil || table12 != table {
				t.Fatalf("inputs %s: symbols changed the table (%v):\n%s\n%s", inputs(), err, table, table12)
			}
			if v := checkSpec(out12, []byte(table12)); len(v) > 0 {
				t.Fatalf("inputs %s: with symbols: spec violations:\n%s\n%s\n%s", inputs(), strings.Join(v, "\n"), out12, table12)
			}
			// Dot.XFormat, Chart.KeyOrder and Chart.NoEmptyText (v0.17.0).
			// An identity XFormat changes no byte. One that writes the
			// fuzzed category, or "" for the points shape picks, changes
			// only the headings and native titles (stripHeadsAndTitles),
			// never the table. KeyOrder, from shape, writes ko in mode xy
			// alone ("" and "x" change no byte), and NoEmptyText leaves
			// out the "No data" message alone. All of them together keep
			// the chart within the spec. (An x text that is already "", an
			// empty category, is left out by an identity XFormat too, with
			// its " · ", so there only headings and titles may change.)
			if same, err := withXFormat(ch, func(_ int, x string) string { return x }).Render(); err != nil ||
				!bytes.Equal(same, out) && (!hasEmptyDotX(t, ch) || !bytes.Equal(stripHeadsAndTitles(same), stripHeadsAndTitles(out))) {
				t.Fatalf("inputs %s: an identity XFormat changed the chart (%v):\n%s\n%s", inputs(), err, out, same)
			}
			v17 := withXFormat(ch, func(i int, _ string) string {
				if shape>>((i+4)%32)&1 == 1 {
					return ""
				}
				return cat
			})
			v17.KeyOrder = []string{"", "x", "y", "y-desc"}[shape>>12&3]
			v17.NoEmptyText = shape>>14&1 == 1
			out11, err := v17.Render()
			if err != nil {
				t.Fatalf("inputs %s: with XFormat, KeyOrder and NoEmptyText: %v", inputs(), err)
			}
			table11, err := v17.Table()
			if err != nil || table11 != table {
				t.Fatalf("inputs %s: XFormat, KeyOrder or NoEmptyText changed the table (%v):\n%s\n%s", inputs(), err, table, table11)
			}
			back := koField.ReplaceAll(out11, nil)
			if v17.KeyOrder != "y" && v17.KeyOrder != "y-desc" || !bytes.Contains(out, []byte(`{"mode":"xy"`)) {
				if !bytes.Equal(back, out11) {
					t.Fatalf("inputs %s: KeyOrder %q wrote ko outside mode xy:\n%s", inputs(), v17.KeyOrder, out11)
				}
			} else if bytes.Equal(back, out11) {
				t.Fatalf("inputs %s: KeyOrder %q wrote no ko in mode xy:\n%s", inputs(), v17.KeyOrder, out11)
			}
			want := out
			if v17.NoEmptyText {
				want = emptyText.ReplaceAll(out, nil)
			}
			if a, b := stripHeadsAndTitles(back), stripHeadsAndTitles(want); !bytes.Equal(a, b) {
				t.Fatalf("inputs %s: XFormat, KeyOrder or NoEmptyText did more than they should:\n got %s\nwant %s", inputs(), a, b)
			}
			if v := checkSpec(out11, []byte(table11)); len(v) > 0 {
				t.Fatalf("inputs %s: with XFormat, KeyOrder and NoEmptyText: spec violations:\n%s\n%s\n%s", inputs(), strings.Join(v, "\n"), out11, table11)
			}
		}
		if _, err := (Sparkline{Values: vals[:], Label: name, Area: true}).Render(); err != nil {
			t.Fatalf("inputs %s: Sparkline: %v", inputs(), err)
		}
		_, _ = Sparkline{Values: vals[:], Class: cat}.Render()
		classed := *ch
		classed.Class = cat
		classed.Marks = make([]Mark, len(marks))
		for i, m := range marks {
			classed.Marks[i] = annotWithClass(withClass(m, cat), cat)
		}
		out2, err := classed.Render()
		if err != nil {
			return
		}
		if strings.Trim(cat, " ") == "" && !bytes.Equal(out2, out) {
			t.Fatalf("inputs %s: a Class of spaces changed the output", inputs())
		}
		if _, err := parseSVG(out2); err != nil {
			t.Fatalf("inputs %s: with Class: %v\n%s", inputs(), err, out2)
		}
		if v := checkSpec(out2, []byte(table)); len(v) > 0 {
			t.Fatalf("inputs %s: with Class: spec violations:\n%s\n%s", inputs(), strings.Join(v, "\n"), out2)
		}
	})
}
