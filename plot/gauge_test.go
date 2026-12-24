package plot

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ironystock/hyperplot/internal/textwidth"
)

func gaugeChart(value, target float64, rs ...Range) *Chart {
	return &Chart{
		ID: "ga", Title: "Load", Width: 320, Height: 200, Animate: true, Y: Axis{Unit: "%"},
		Marks: []Mark{Gauge{Name: "CPU", Value: value, Max: 100, Target: target, Ranges: rs}},
	}
}

var loadRanges = []Range{{50, "Low"}, {80, "Good"}, {100, "High"}}

func TestGaugeErrors(t *testing.T) {
	inf := math.Inf(1)
	for _, tc := range []struct {
		g    Gauge
		want string
	}{
		{Gauge{}, "Min 0 is not less than Max 0"},
		{Gauge{Min: 100}, "Min 100 is not less than Max 0"},
		{Gauge{Max: nan}, "Min and Max must be finite"},
		{Gauge{Min: -inf, Max: 1}, "Min and Max must be finite"},
		{Gauge{Max: 2e300}, "Min and Max must be finite"},
		{Gauge{Max: 1, Slot: 9}, "Slot 9 is outside 1–8 (0 picks one)"},
		{Gauge{Max: 1, Class: "hp"}, `Class name "hp" is reserved (hp and hp-* are hyperplot's)`},
		{Gauge{Max: 10, Ranges: []Range{{5, ""}, {11, ""}}}, "range 2 ends at 11, outside the scale from 0 to 10"},
		{Gauge{Min: 2, Max: 10, Ranges: []Range{{2, ""}}}, "range 1 ends at 2, outside the scale from 2 to 10"},
	} {
		c := &Chart{Marks: []Mark{tc.g}}
		_, err := c.Render()
		if err == nil || err.Error() != "hyperplot: mark 0 (Gauge): "+tc.want {
			t.Errorf("error %v\nwant hyperplot: mark 0 (Gauge): %s", err, tc.want)
		}
	}
	for _, marks := range [][]Mark{{Gauge{Name: "g", Max: 1}, RuleY{Y: 1}}, {RuleY{Y: 1}, Gauge{Name: "g", Max: 1}}, {Gauge{Name: "g", Max: 1}, Gauge{Name: "g", Max: 1}}} {
		_, err := (&Chart{Marks: marks}).Render()
		if err == nil || !strings.Contains(err.Error(), "cannot share a chart with") || !strings.HasPrefix(err.Error(), "hyperplot: mark 1 ") {
			t.Errorf("%v: error %v", marks, err)
		}
	}
}

// TestGaugeReading holds every state of a gauge to its reading, its table
// and its description, and to the marks it draws.
func TestGaugeReading(t *testing.T) {
	for _, tc := range []struct {
		name         string
		value, tgt   float64
		rs           []Range
		reading      string // of the target, after "CPU: "
		cells        string // of the table, "|" between
		desc         string // after "Gauge: CPU "
		value0, tgt0 bool   // draws an arc, a target
	}{
		{"in a range", 72, 80, loadRanges, "72%; Target 80%; Range Good; Scale 0% to 100%", "72%|80%|Good|0% to 100%", "72% on a scale of 0% to 100%. Target 80%. Range: Good (50–80%).", true, true},
		{"on an end", 50, 50, loadRanges, "50%; Target 50%; Range Low; Scale 0% to 100%", "50%|50%|Low|0% to 100%", "50% on a scale of 0% to 100%. Target 50%. Range: Low (0–50%).", true, true},
		{"no target", 72, nan, loadRanges, "72%; Range Good; Scale 0% to 100%", "72%|Good|0% to 100%", "72% on a scale of 0% to 100%. Range: Good (50–80%).", true, false},
		{"bare", 72, math.Inf(1), nil, "72%; Scale 0% to 100%", "72%|0% to 100%", "72% on a scale of 0% to 100%.", true, false},
		{"unlabelled", 72, nan, []Range{{50, ""}, {80, ""}}, "72%; Range 50–80%; Scale 0% to 100%", "72%|50–80%|0% to 100%", "72% on a scale of 0% to 100%. Range: 50–80%.", true, false},
		{"past the ranges", 90, nan, []Range{{50, ""}, {80, "Good"}}, "90%; Range above Good; Scale 0% to 100%", "90%|above Good|0% to 100%", "90% on a scale of 0% to 100%. Range: above Good.", true, false},
		{"above the scale", 130, 120, loadRanges, "130%; Target 120%; Range above the scale; Scale 0% to 100%", "130%|120%|above the scale|0% to 100%", "130% on a scale of 0% to 100%. Target 120%. Range: above the scale.", true, false},
		{"below the scale", -4, -2, loadRanges, "−4%; Target −2%; Range below the scale; Scale 0% to 100%", "−4%|−2%|below the scale|0% to 100%", "−4% on a scale of 0% to 100%. Target −2%. Range: below the scale.", false, false},
		{"at Min", 0, 0, nil, "0%; Target 0%; Scale 0% to 100%", "0%|0%|0% to 100%", "0% on a scale of 0% to 100%. Target 0%.", false, true},
		{"missing", nan, 80, loadRanges, "no data", "– no data|– no data|– no data|– no data", "on a scale of 0% to 100%. No data. Target 80%.", false, true},
	} {
		c := gaugeChart(tc.value, tc.tgt, tc.rs...)
		root, tips, table := bubbleDOM(t, c)
		if len(tips.Rows) != 1 || len(tips.Rows[0].V) != 1 || *tips.Rows[0].K != "CPU" {
			t.Fatalf("%s: rows %v", tc.name, tips.Rows)
		}
		hit := query(root, "g.hp-series > path.hp-hit")
		if len(hit) != 1 || len(query(root, "[data-hp-i]")) != 1 {
			t.Fatalf("%s: %d targets", tc.name, len(hit))
		}
		if got := query(hit[0], "title")[0].text(); got != "CPU: "+tc.reading {
			t.Errorf("%s: title %q, want %q", tc.name, got, "CPU: "+tc.reading)
		}
		var cells []string
		for _, td := range query(table, "tbody td") {
			cells = append(cells, td.text())
		}
		if got := strings.Join(cells, "|"); got != tc.cells {
			t.Errorf("%s: table %q, want %q", tc.name, got, tc.cells)
		}
		if got := query(root, "desc")[0].text(); got != "Gauge: CPU "+tc.desc {
			t.Errorf("%s: description %q, want %q", tc.name, got, "Gauge: CPU "+tc.desc)
		}
		if n := len(query(root, "path.hp-gauge-value")); n > 0 != tc.value0 {
			t.Errorf("%s: %d arcs of the value", tc.name, n)
		}
		if n := len(query(root, "path.hp-target")); n > 0 != tc.tgt0 {
			t.Errorf("%s: %d targets drawn", tc.name, n)
		}
		if n := len(query(root, "rect.hp-target")); n > 0 != tc.tgt0 {
			t.Errorf("%s: %d keys to a target", tc.name, n)
		}
		if n := len(query(root, "text.hp-empty")); n > 0 != math.IsNaN(tc.value) {
			t.Errorf("%s: %d messages of no data", tc.name, n)
		}
		// What the eye reads without a pointer: the value, and the name of
		// its range.
		var texts []string
		for _, n := range query(root, "text.hp-gauge-label") {
			texts = append(texts, n.text())
		}
		first, rest, _ := strings.Cut(tc.reading, "; ")
		if first == "no data" {
			if len(texts) != 0 {
				t.Errorf("%s: texts %q", tc.name, texts)
			}
			continue
		}
		want := []string{first}
		if _, r, ok := strings.Cut("; "+rest, "; Range "); ok {
			r, _, _ = strings.Cut(r, ";")
			want = []string{r, first}
		}
		if !slices.Equal(texts, want) {
			t.Errorf("%s: texts %q, want %q", tc.name, texts, want)
		}
		if root.hasClass("hp-anim") {
			t.Errorf("%s: a gauge that animates", tc.name)
		}
	}
}

// TestGaugeTrack checks that the track is the part of the ring that no
// range covers: under a range it would darken the shade, on which the
// value's arc in slot 1 then has 2.86:1 and not the 3.09:1 that
// TestRangeContrast measures, and which its legend key would not match.
func TestGaugeTrack(t *testing.T) {
	for _, tc := range []struct {
		name string
		rs   []Range
		from float64 // where the track starts, in turns; NaN for no track
	}{
		{"no ranges", nil, 0.75},
		{"ranges to the end", loadRanges, nan},
		{"ranges to the middle", []Range{{20, "Low"}, {50, "Good"}}, 0},
	} {
		root, _, _ := bubbleDOM(t, gaugeChart(72, 80, tc.rs...))
		tracks := query(root, "path.hp-gauge-track")
		if math.IsNaN(tc.from) {
			if len(tracks) != 0 {
				t.Errorf("%s: a track under the ranges, %q", tc.name, tracks[0].get("d"))
			}
			continue
		}
		var x0, y0, x1, y1, ro float64
		plot := root.get("data-hp-plot")
		if _, err := fmt.Sscan(plot, &x0, &y0, &x1, &y1); err != nil {
			t.Fatal(err)
		}
		ro = y1 - y0
		x, y := annulus{cx: (x0 + x1) / 2, cy: y1, ro: ro}.at(tc.from, ro)
		if want := fmt.Sprintf("M%v,%vA", x, y); len(tracks) != 1 || !strings.HasPrefix(tracks[0].get("d"), want) {
			t.Errorf("%s: %d tracks, want one from %s", tc.name, len(tracks), want)
		}
	}
}

// TestGaugeNames checks the name of a gauge without one: the Y label's, and
// without that "Series 1", with the key of an unnamed series.
func TestGaugeNames(t *testing.T) {
	for _, tc := range []struct{ name, label, want, key string }{
		{"CPU", "Load", "CPU", hash8("CPU")},
		{"", "Load", "Load", hash8("Load")},
		{"", "", "Series 1", hash8("#0")},
		{"<b>\xff", "", "<b>\uFFFD", hash8("<b>\uFFFD")},
	} {
		root, tips, _ := bubbleDOM(t, &Chart{ID: "n", Y: Axis{Label: tc.label}, Marks: []Mark{&Gauge{Name: tc.name, Max: 1, Target: 1}}})
		g := query(root, "g.hp-series")[0]
		if g.get("data-hp-series") != tc.want || g.get("id") != "n-s-"+tc.key || *tips.Rows[0].T != tc.want {
			t.Errorf("%q, %q: group %q %q, heading %q", tc.name, tc.label, g.get("data-hp-series"), g.get("id"), *tips.Rows[0].T)
		}
	}
}

// TestGaugeSizes draws gauges in charts of every shape: the arc and every
// text keep inside the chart, texts under the arc clear of each other, and
// the arc keeps its place whatever the value.
func TestGaugeSizes(t *testing.T) {
	long := []Range{{50, "Well within what the machine was bought for"}, {100, "Over"}}
	for _, size := range [][2]float64{{640, 320}, {320, 240}, {320, 120}, {200, 480}, {120, 90}, {50, 50}} {
		for _, unit := range []string{"%", " requests per second"} {
			var place string
			for _, v := range []float64{0, 12.5, 100, 123456789, nan} {
				c := gaugeChart(v, 60, long...)
				c.Width, c.Height, c.Y.Unit = size[0], size[1], unit
				root, _, _ := bubbleDOM(t, c)
				if at := root.get("data-hp-plot") + query(root, "path.hp-hit")[0].get("d"); place == "" {
					place = at
				} else if at != place {
					t.Errorf("%v: the arc moves with the value", size)
				}
				plot := strings.Fields(root.get("data-hp-plot"))
				for i, s := range plot {
					if f, _ := strconv.ParseFloat(s, 64); f < 0 || f > size[i%2] {
						t.Errorf("%v: plot %v leaves the chart", size, plot)
					}
				}
				var boxes []box
				for _, n := range query(root, "g.hp-labels text") {
					fs := 12.0
					if s := n.get("font-size"); s != "" {
						fs, _ = strconv.ParseFloat(s, 64)
					}
					x, _ := strconv.ParseFloat(n.get("x"), 64)
					y, _ := strconv.ParseFloat(n.get("y"), 64)
					w := textwidth.Width(n.text(), fs)
					b := box{x - w/2, y - fs/2, x + w/2, y + fs/2}
					if b.x0 < -0.5 || b.x1 > size[0]+0.5 {
						t.Errorf("%v %s: %q runs from %.1f to %.1f", size, unit, n.text(), b.x0, b.x1)
					}
					for _, o := range boxes {
						if b.overlaps(o) {
							t.Errorf("%v %s, value %v: %q overlaps another text", size, unit, v, n.text())
						}
					}
					boxes = append(boxes, b)
				}
			}
		}
	}
}

// TestGaugeArcs measures the arcs: the value's runs from Min to the value
// within the track, and the ranges cover the scale from Min to the last end
// without a gap.
func TestGaugeArcs(t *testing.T) {
	c := gaugeChart(25, 75, loadRanges...)
	root, _, _ := bubbleDOM(t, c)
	num := regexp.MustCompile(`-?[\d.]+`)
	coords := func(sel string) []float64 {
		var v []float64
		for _, s := range num.FindAllString(query(root, sel)[0].get("d"), -1) {
			f, _ := strconv.ParseFloat(s, 64)
			v = append(v, f)
		}
		return v
	}
	plot := strings.Fields(root.get("data-hp-plot"))
	l, _ := strconv.ParseFloat(plot[0], 64)
	r, _ := strconv.ParseFloat(plot[2], 64)
	b, _ := strconv.ParseFloat(plot[3], 64)
	cx, ro := (l+r)/2, (r-l)/2
	// M x0,y0 A r,r,0,large,sweep,x1,y1: a quarter of the scale is an
	// eighth of a turn.
	v := coords("path.hp-gauge-value")
	rv := v[2]
	if math.Abs(v[0]-(cx-rv)) > 0.011 || v[1] != b || math.Abs(v[7]-(cx-rv*math.Sqrt2/2)) > 0.011 || math.Abs(v[8]-(b-rv*math.Sqrt2/2)) > 0.011 {
		t.Errorf("value %v, center %v, %v", v, cx, b)
	}
	if rv >= ro {
		t.Errorf("the value's arc is as wide as the track: %v of %v", rv, ro)
	}
	var end [2]float64
	for i, rg := range []string{"path.hp-range1", "path.hp-range2", "path.hp-range3"} {
		v := coords(rg)
		if i == 0 && (v[0] != l || v[1] != b) || i > 0 && (v[0] != end[0] || v[1] != end[1]) {
			t.Errorf("%s starts at %v, %v", rg, v[0], v[1])
		}
		end = [2]float64{v[7], v[8]}
	}
	if end != [2]float64{r, b} {
		t.Errorf("the ranges end at %v, not at %v, %v", end, r, b)
	}
	tg := coords("path.hp-target")
	if math.Abs(math.Hypot(tg[2]-cx, tg[3]-b)-ro-2) > 0.02 || math.Abs((tg[2]-cx)+(tg[3]-b)) > 0.02 {
		t.Errorf("target %v is not at three quarters of the scale, 2 px over the arc", tg)
	}
}

// FuzzRanges renders bullets, both ways up, and gauges of arbitrary data
// and holds every one that renders to the wire spec; a value or a target,
// however odd, must not decide whether it does.
func FuzzRanges(f *testing.F) {
	f.Add("Revenue", "a", "Poor", 1.0, 2.0, 3.0, uint8(4), uint16(0))
	f.Add("", "", "", math.NaN(), math.Inf(1), -1.0, uint8(6), uint16(1|2|16))
	f.Add("<b>&\"", "\x00\r\n", "a; Target 3", 1e300, 5e-324, 0.0, uint8(3), uint16(2|8|64))
	f.Add("n", "日本", "\xfe", 1e-9, 1.0, 1e9, uint8(5), uint16(4|16|32))
	f.Add("n", "x\xfe", "–", -1e300, 1e300, 0.1, uint8(1), uint16(64|128))
	f.Fuzz(func(t *testing.T, name, cat, label string, a, b, c float64, n uint8, opt uint16) {
		vals := [3]float64{a, b, c}
		k := int(n % 8)
		bl := Bullet{Name: name}
		for i := range k {
			bl.X = append(bl.X, cat+strconv.Itoa(i))
			bl.Y = append(bl.Y, vals[i%3])
			if opt&1 != 0 {
				bl.Target = append(bl.Target, vals[(i+1)%3])
			}
		}
		if opt&2 != 0 {
			for i, v := range vals {
				bl.Ranges = append(bl.Ranges, Range{To: v, Label: strings.Repeat(label, i)})
			}
		}
		g := Gauge{Name: name, Value: a, Target: b, Max: 100, Ranges: []Range{{33.3, label}, {66.6, ""}}}
		if opt&4 != 0 {
			g.Min, g.Max, g.Ranges = b, c, bl.Ranges
		}
		bl2, g2 := bl, g
		bl2.Y, bl2.Target = ones(k), nil
		g2.Value, g2.Target = 1, 1
		for i, m := range [][2]Mark{{bl, bl2}, {g, g2}} {
			ch := &Chart{
				Title: name, Marks: []Mark{m[0]}, Standalone: opt&8 != 0, ShowTitle: opt&16 != 0,
				Width: 50 + float64(opt%700), Height: 50 + float64(opt>>4%400),
				X: Axis{Label: cat}, Y: Axis{Unit: name}, Horizontal: opt&128 != 0 && i == 0,
			}
			if opt&32 != 0 {
				ch.Y.Format = func(v float64) string { return cat + formatValue(v) }
			}
			if opt&64 != 0 {
				ch.FontSize = 4 + float64(opt>>7%93)
			}
			out, err := ch.Render()
			same := *ch
			same.Marks = []Mark{m[1]}
			if _, err2 := same.Render(); (err == nil) != (err2 == nil) {
				t.Fatalf("%#v: %v, but with other values: %v", m[0], err, err2)
			}
			if err != nil {
				continue
			}
			table, err := ch.Table()
			if err != nil {
				t.Fatalf("Table failed where Render succeeded: %v", err)
			}
			if _, err := parseSVG(out); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			if v := checkSpec(out, []byte(table)); len(v) > 0 {
				t.Fatalf("spec violations:\n%s\n%s\n%s", strings.Join(v, "\n"), out, table)
			}
		}
	})
}
