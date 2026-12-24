package plot

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

// FuzzComparison renders dumbbells and diverging bars, both ways up, and
// lines with end labels, of arbitrary data, and holds every one that
// renders to the wire spec. Values, however odd, must not decide whether a
// chart renders.
func FuzzComparison(f *testing.F) {
	f.Add("2020", "Ohio", 46.0, 58.0, 47.0, uint8(5), uint32(0))
	f.Add("<b>&\"", "\x00\r\n", math.NaN(), math.Inf(1), -1.0, uint8(3), uint32(1|1<<4|1<<7))
	f.Add("level", "", 1e300, 1.7e308, 5e-324, uint8(9), uint32(2|1<<4|3<<16))
	f.Add("", "\xfe", 0.0, 0.0, 0.0, uint8(2), uint32(2|1<<5|1<<8))
	f.Add("a longer name than there is room for", "日本", 40.0, 40.5, 41.0, uint8(2), uint32(1|1<<6|1<<9|6<<16))
	f.Add("n", "c", 1.0, 100.0, 1e6, uint8(12), uint32(0|1<<5|1<<10|7<<16))
	f.Add("end", "x", 3.0, -3.0, 0.1, uint8(1), uint32(1|1<<11|4<<16))
	// A series and the X label with one text (found by the fuzzer: both
	// checkers took the table's corner for the series' column).
	f.Add("", "1", 0.0, 0.0, 0.0, uint8(2), uint32(219))
	f.Fuzz(func(t *testing.T, name, cat string, a, b, c float64, n uint8, opt uint32) {
		vals := [3]float64{a, b, c}
		on := func(bit int) bool { return opt&(1<<bit) != 0 }
		k, ns := int(n%24), 2+int(opt>>16%7)
		x := make(Categories, k)
		for i := range x {
			x[i] = cat + strconv.Itoa(i)
		}
		chart := func(value func(i, s int) float64) *Chart {
			ch := &Chart{
				Title: name, ShowTitle: on(4), Horizontal: on(5) && opt%3 != 1, Standalone: on(6), Animate: true,
				X: Axis{Label: cat, WrapLabels: on(7)}, Y: Axis{Label: name, Unit: cat, Hide: on(8), Log: on(10) && opt%3 != 2},
			}
			if on(9) {
				ch.Width, ch.Height = 50+float64(opt>>17%600), 50+float64(opt>>19%400)
			}
			if on(11) {
				ch.TypeSizes.DirectLabel, ch.BarRadius = 4+float64(opt>>17%93), SquareCorners
			}
			for s := range ns {
				y, sname := make([]float64, k), name+strconv.Itoa(s)
				for i := range y {
					y[i] = value(i, s)
				}
				switch opt % 3 {
				case 0:
					ch.Marks = append(ch.Marks, Dumbbell{Name: sname, X: x, Y: y, Symbol: []string{"", "x", "circle"}[int(opt>>12%3)*s%3]})
				case 1:
					ch.Marks = append(ch.Marks, Line{Name: sname, X: x, Y: y, Points: on(12), EndLabels: s%4 != 3})
				default:
					ch.Marks = append(ch.Marks, Diverging{Name: sname, X: x, Y: y, Neutral: ns%2 == 1 && s == ns/2})
				}
			}
			ch.Marks = append(ch.Marks, RuleY{Y: b, Label: name})
			return ch
		}
		ch := chart(func(i, s int) float64 { return vals[(i+s)%3] + float64(i/3) })
		out, err := ch.Render()
		if _, err2 := chart(func(int, int) float64 { return 1 }).Render(); (err == nil) != (err2 == nil) {
			t.Fatalf("%v, but with other values: %v", err, err2)
		}
		if err != nil {
			return
		}
		table, err := ch.Table()
		if err != nil {
			t.Fatalf("Table failed where Render succeeded: %v", err)
		}
		if _, err := parseSVG(out); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if s := string(out); (strings.Contains(s, "NaN") || strings.Contains(s, "Inf")) && !strings.Contains(name+cat, "NaN") && !strings.Contains(name+cat, "Inf") {
			t.Fatalf("a number that is not finite:\n%s", out)
		}
		if v := checkSpec(out, []byte(table)); len(v) > 0 {
			t.Fatalf("spec violations:\n%s\n%s\n%s", strings.Join(v, "\n"), out, table)
		}
	})
}
