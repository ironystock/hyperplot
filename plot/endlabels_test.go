package plot

import (
	"math"
	"math/rand"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ironystock/hyperplot/internal/textwidth"
)

// slopeLine is a line of a slope chart from 2020 to 2025.
func slopeLine(name string, a, b float64) Line {
	return Line{Name: name, X: Categories{"2020", "2025"}, Y: []float64{a, b}, Points: true, EndLabels: true}
}

// slopeChart draws a rise, two that collide on both sides, a fall, and a
// line without either end.
func slopeChart() *Chart {
	return &Chart{ID: "sl", Title: "Share with a degree", Width: 420, Height: 300, Animate: true, Marks: []Mark{
		slopeLine("Ohio", 46, 58), slopeLine("Iowa", 58, 47), slopeLine("Utah", 46.5, 57.5), slopeLine("Texas", nan, 52), slopeLine("Maine", 41, nan),
	}}
}

// endTexts returns the end labels of one side, by their anchor, from the
// top down, and their positions.
func endTexts(root *xnode, anchor string) (texts []string, at [][2]float64) {
	ls := query(root, `text.hp-end-label[text-anchor="`+anchor+`"]`)
	slices.SortStableFunc(ls, func(a, b *xnode) int {
		return int(math.Copysign(1, numsIn(a.get("y"))[0]-numsIn(b.get("y"))[0]))
	})
	for _, l := range ls {
		texts = append(texts, l.text())
		at = append(at, [2]float64{numsIn(l.get("x"))[0], numsIn(l.get("y"))[0]})
	}
	return texts, at
}

// TestSlope reads a slope chart whole: labels, lines back to moved labels,
// rows, titles and the description. The direction of each line is in the
// order of its labels' values, and the names stand beside the lines, so
// nothing rests on color.
func TestSlope(t *testing.T) {
	root, tips, table := bubbleDOM(t, slopeChart())
	if tips.Mode != "x" {
		t.Errorf("mode %q", tips.Mode)
	}
	if got, want := entryTexts(t, tips), []string{"46 | 58 | 46.5 | – | 41", "58 | 47 | 57.5 | 52 | –"}; !slices.Equal(got, want) {
		t.Errorf("values %q, want %q", got, want)
	}
	if got, want := tableRows(table), []string{
		"X | Ohio | Iowa | Utah | Texas | Maine", "2020 | 46 | 58 | 46.5 | – no data | 41", "2025 | 58 | 47 | 57.5 | 52 | – no data",
	}; !slices.Equal(got, want) {
		t.Errorf("table %q, want %q", got, want)
	}
	left, lat := endTexts(root, "end")
	right, rat := endTexts(root, "start")
	if want := []string{"Iowa 58", "Utah 46.5", "Ohio 46", "Maine 41"}; !slices.Equal(left, want) {
		t.Errorf("left labels %q, want %q", left, want)
	}
	if want := []string{"58 Ohio", "57.5 Utah", "52 Texas", "47 Iowa"}; !slices.Equal(right, want) {
		t.Errorf("right labels %q, want %q", right, want)
	}
	p, err := newPlan(slopeChart())
	if err != nil {
		t.Fatal(err)
	}
	for _, side := range [][][2]float64{lat, rat} {
		for i := 1; i < len(side); i++ {
			if side[i][0] != side[0][0] {
				t.Errorf("labels of one side at x %v and %v", side[i][0], side[0][0])
			}
			if d := side[i][1] - side[i-1][1]; d < p.fDirect+1.98 {
				t.Errorf("two labels %v px apart", d)
			}
		}
	}
	for _, d := range query(root, "circle.hp-dot") {
		if x := dotMiddle(d)[0]; x <= lat[0][0] || x >= rat[0][0] {
			t.Errorf("a point at %v outside its labels", x)
		}
	}
	// Every moved label, and no other, has a line from its point to it.
	leaders, moved := query(root, "path.hp-leader"), 0
	for _, e := range p.ends {
		if math.Abs(e.y-e.s.pyHi[e.i]) > leaderFrom {
			moved++
		}
	}
	if moved == 0 || len(leaders) != moved {
		t.Errorf("%d lines back for %d moved labels", len(leaders), moved)
	}
	for _, l := range leaders {
		n, ok := numsIn(l.get("d")), false
		for _, e := range p.ends {
			ok = ok || math.Abs(n[1]-e.s.pyHi[e.i]) < 0.02 && math.Abs(n[3]-e.y) < 0.02
		}
		if !ok {
			t.Errorf("leader %q joins no label to its point", l.get("d"))
		}
	}
	if len(query(root, "text.hp-direct"))+len(query(root, ".hp-end")) != 0 {
		t.Error("direct labels or end dots beside end labels")
	}
	if n := len(query(root, ".hp-legend .hp-key")); n != 5 {
		t.Errorf("%d legend keys", n)
	}
	if got, want := query(root, "desc")[0].text(), "Slope chart of 5 series from 2020 to 2025: 2 rose, 1 fell. 2 lack a value. Y axis 40 to 60."; got != want {
		t.Errorf("description %q, want %q", got, want)
	}
}

// TestEndLabelsCategories lists where end labels may and may not stand.
func TestEndLabelsCategories(t *testing.T) {
	ys := []float64{1, 2, 3}
	chartErrors(t, []struct {
		name  string
		marks []Mark
		want  string
	}{
		{"floats", []Mark{Line{Name: "l", X: Floats{1, 2, 3}, Y: ys, EndLabels: true}}, `mark 0 (Line "l"): EndLabels needs Categories x values`},
		{"times", []Mark{hdotTimes(), Line{Name: "l", X: minutes(3, 10), Y: ys, EndLabels: true}}, `mark 1 (Line "l"): EndLabels needs Categories x values`},
		{"no times yet", []Mark{Line{X: Times{}, EndLabels: true}}, `mark 0 (Line): EndLabels needs Categories x values`},
	})
	for _, l := range []Line{{EndLabels: true}, {X: Categories{}, EndLabels: true}} {
		root, _, _ := bubbleDOM(t, &Chart{ID: "e", Marks: []Mark{l}})
		if n := len(query(root, ".hp-end-label")); n != 0 {
			t.Errorf("%d labels on no data", n)
		}
	}
	// More columns than two, other marks beside the lines, a line without
	// labels: a line chart as it was, with labels at the first and the last
	// category each line has a value in, along the axis.
	cats := Categories{"a", "b", "c", "d"}
	c := &Chart{ID: "m", Marks: []Mark{
		Line{Name: "p", X: cats, Y: []float64{nan, 2, 3, 4}, EndLabels: true},
		Line{Name: "q", X: Categories{"d", "b", "a"}, Y: []float64{8, 9, 7}, EndLabels: true},
		Line{Name: "r", X: cats, Y: []float64{1, 1, 1, 1}},
		Dot{Name: "s", X: cats, Y: []float64{5, 5, 5, 5}, Labels: []string{"w", "x", "y", "z"}},
	}}
	root, _, _ := bubbleDOM(t, c)
	left, _ := endTexts(root, "end")
	right, _ := endTexts(root, "start")
	if !slices.Equal(left, []string{"q 7", "p 2"}) || !slices.Equal(right, []string{"8 q", "4 p"}) {
		t.Errorf("labels %q and %q", left, right)
	}
	if d := query(root, "desc")[0].text(); strings.Contains(d, "Slope") {
		t.Errorf("description %q", d)
	}
}

func hdotTimes() Dot { return Dot{Name: "d", X: minutes(3, 10), Y: []float64{1, 2, 3}} }

// TestEndLabelsOnePoint gives a line with one value one label, on the side
// where the value stands, and a chart of one category one per line.
func TestEndLabelsOnePoint(t *testing.T) {
	for _, tc := range []struct {
		name        string
		marks       []Mark
		left, right []string
		desc        string
	}{
		{"first only", []Mark{slopeLine("a", 3, nan)}, []string{"a 3"}, nil, "Slope chart of a from 2020 to 2025. 1 lacks a value. Y axis 2.7 to 3.3."},
		{"second only", []Mark{slopeLine("a", nan, 3)}, nil, []string{"3 a"}, "Slope chart of a from 2020 to 2025. 1 lacks a value. Y axis 2.7 to 3.3."},
		{"level", []Mark{slopeLine("a", 3, 3)}, []string{"a 3"}, []string{"3 a"}, "Slope chart of a from 2020 to 2025: 1 stayed the same. Y axis 2.7 to 3.3."},
		{"none", []Mark{slopeLine("a", nan, nan), slopeLine("b", nan, nan)}, nil, nil, "Slope chart of 2 series from 2020 to 2025. No data."},
		{"one category", []Mark{Line{Name: "a", X: Categories{"2025"}, Y: []float64{3}, Points: true, EndLabels: true}}, nil, []string{"3 a"}, "Line chart of a. X axis 1 category: 2025. Y axis 2.7 to 3.3."},
	} {
		root, _, _ := bubbleDOM(t, &Chart{ID: "o", Marks: tc.marks})
		left, _ := endTexts(root, "end")
		right, _ := endTexts(root, "start")
		if !slices.Equal(left, tc.left) || !slices.Equal(right, tc.right) {
			t.Errorf("%s: labels %q and %q, want %q and %q", tc.name, left, right, tc.left, tc.right)
		}
		if got := query(root, "desc")[0].text(); got != tc.desc {
			t.Errorf("%s: description %q, want %q", tc.name, got, tc.desc)
		}
	}
}

// TestEndLabelsRoom checks the room the lines give up: the labels lie
// inside the plot, whatever the names, widths and sizes; a name is cut, a
// value is not while there is room for it; and the lines keep a third of
// the plot.
func TestEndLabelsRoom(t *testing.T) {
	const long = "Commonwealth of Massachusetts and the Islands"
	for _, w := range []float64{200, 320, 480, 900} {
		for _, name := range []string{"a", "Ohio", long} {
			for _, ft := range []float64{0, 9, 18} {
				for _, cats := range []int{2, 5, 12} {
					x, y, z := make(Categories, cats), make([]float64, cats), make([]float64, cats)
					for i := range x {
						x[i], y[i], z[i] = strconv.Itoa(2000+i), float64(100+i), float64(100+3*i)
					}
					c := &Chart{ID: "r", Width: w, Height: 240, TypeSizes: TypeSizes{DirectLabel: ft}, Marks: []Mark{
						Line{Name: name, X: x, Y: y, Points: true, EndLabels: true}, Line{Name: "Iowa", X: x, Y: z, EndLabels: true},
					}}
					p, err := newPlan(c)
					if err != nil {
						t.Fatal(err)
					}
					if len(p.ends) != 4 {
						t.Fatalf("%d labels", len(p.ends))
					}
					if first, last := p.bandCenter(0), p.bandCenter(cats-1); last-first < (p.r-p.l)/3/float64(cats)*float64(cats-1)-0.01 {
						t.Errorf("width %v, %q, %d columns: the lines are left %v px of %v", w, name, cats, last-first, p.r-p.l)
					}
					for i := range p.ends {
						e := &p.ends[i]
						b := p.endLabelBox(e)
						if b.x0 < p.l-0.01 || b.x1 > p.r+0.01 || b.y0 < p.t-p.fDirect || b.y1 > p.b+p.fDirect {
							t.Errorf("width %v, %q, size %v: label %q at %v leaves the plot [%v, %v]", w, name, ft, e.text, b, p.l, p.r)
						}
						if v := p.yValue(e.s.hi[e.i]); w >= 320 && ft < 10 && !strings.Contains(e.text, v) {
							t.Errorf("label %q lost its value %s", e.text, v)
						}
					}
					if w == 900 && name != long && (p.ends[0].text != name+" 100" || p.ends[2].text != p.yValue(y[cats-1])+" "+name) {
						t.Errorf("labels %q and %q", p.ends[0].text, p.ends[2].text)
					}
				}
			}
		}
	}
}

// TestSpreadLabels checks the spreading on random labels: in order, inside
// the plot, a gap apart while there is room, and none moved that need not.
func TestSpreadLabels(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	const top, bottom, gap = 10.0, 210.0, 14.0
	for range 500 {
		n := rng.Intn(20)
		ls, from := make([]endLabel, n), make([]float64, n)
		for i := range ls {
			ls[i].y = top + float64(rng.Intn(9))*25
			from[i] = ls[i].y
		}
		moved := spreadLabels(ls, top, bottom, gap)
		want := math.Min(gap, (bottom-top)/math.Max(float64(n-1), 1))
		anyMoved, crowded := false, false
		for i := range ls {
			if ls[i].y < top-1e-6 || ls[i].y > bottom+1e-6 {
				t.Fatalf("a label at %v", ls[i].y)
			}
			anyMoved = anyMoved || ls[i].moved
			for j := range i {
				crowded = crowded || math.Abs(from[i]-from[j]) < gap
				d := ls[i].y - ls[j].y
				if math.Abs(d) < want-1e-6 {
					t.Fatalf("%d labels, two %v apart, want %v", n, d, want)
				}
				// Points in order keep their labels in order, and level
				// ones the order of the marks.
				if (from[i] < from[j]) != (d < 0) {
					t.Fatalf("points at %v and %v have labels at %v and %v", from[i], from[j], ls[i].y, ls[j].y)
				}
			}
		}
		if moved != anyMoved || !crowded && moved {
			t.Fatalf("moved %v, %v; crowded %v", moved, anyMoved, crowded)
		}
	}
	if spreadLabels(nil, 0, 1, 1) {
		t.Error("no labels moved")
	}
}

// TestEndLabelsOptions checks end labels under the options that touch them.
func TestEndLabelsOptions(t *testing.T) {
	base := func() *Chart {
		return &Chart{ID: "o", Marks: []Mark{slopeLine("Ohio", 10, 1000), slopeLine("Iowa", 100, 20)}}
	}
	for _, tc := range []struct {
		name string
		set  func(*Chart)
		want string // the labels of both sides
	}{
		{"plain", func(*Chart) {}, "Iowa 100, Ohio 10, 1,000 Ohio, 20 Iowa"},
		{"unit and format", func(c *Chart) {
			c.Y.Unit, c.Y.Format = " K", func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }
		}, "Iowa 100.0 K, Ohio 10.0 K, 1000.0 K Ohio, 20.0 K Iowa"},
		{"log", func(c *Chart) { c.Y.Log = true }, "Iowa 100, Ohio 10, 1,000 Ohio, 20 Iowa"},
		{"outside a fixed domain", func(c *Chart) { c.Y.Domain = [2]float64{0, 100} }, "Iowa 100, Ohio 10, 20 Iowa"},
		{"reversed", func(c *Chart) { c.Y.Domain = [2]float64{1000, 0} }, "Iowa 100, Ohio 10, 1,000 Ohio, 20 Iowa"},
		{"no direct labels", func(c *Chart) { c.DirectLabels = DirectLabelsHide }, "Iowa 100, Ohio 10, 1,000 Ohio, 20 Iowa"},
		{"hidden axes", func(c *Chart) { c.X.Hide, c.Y.Hide = true, true }, "Iowa 100, Ohio 10, 1,000 Ohio, 20 Iowa"},
	} {
		c := base()
		tc.set(c)
		root, _, _ := bubbleDOM(t, c)
		left, _ := endTexts(root, "end")
		right, _ := endTexts(root, "start")
		if got := strings.Join(append(left, right...), ", "); got != tc.want {
			t.Errorf("%s: %s\nwant %s", tc.name, got, tc.want)
		}
	}
	// A value below zero on a log axis has no point and no label.
	c := base()
	c.Y.Log = true
	c.Marks[0] = slopeLine("Ohio", -1, 1000)
	root, _, _ := bubbleDOM(t, c)
	if left, _ := endTexts(root, "end"); !slices.Equal(left, []string{"Iowa 100"}) {
		t.Errorf("labels %q", left)
	}
	// The size of the labels follows TypeSizes.DirectLabel.
	c = base()
	c.TypeSizes.DirectLabel = 17
	root, _, _ = bubbleDOM(t, c)
	if l := query(root, ".hp-end-label")[0]; l.get("font-size") != "17" {
		t.Errorf("font size %q", l.get("font-size"))
	}
	// Dots among the lines keep their labels clear of the end labels.
	c = base()
	c.Marks = append(c.Marks, Dot{Name: "d", X: Categories{"2020", "2025"}, Y: []float64{100, 1000}, Labels: []string{"goal", "goal"}})
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	labels, _ := p.placeDotLabels()
	for _, l := range labels {
		for i := range p.ends {
			e := p.endLabelBox(&p.ends[i])
			if l.y-p.fDot < e.y1-1 && l.y > e.y0+1 && l.x > e.x0 && l.x < e.x1 {
				t.Errorf("dot label %q at %v, %v lies on end label %v", l.text, l.x, l.y, e)
			}
		}
	}
}

// TestEndLabelsUnset holds a chart without the option to what it was:
// writing it as false or on no line changes nothing (the goldens hold the
// bytes), and it takes nothing from the band scale's range.
func TestEndLabelsUnset(t *testing.T) {
	c := slopeChart()
	for i, m := range c.Marks {
		l := m.(Line)
		l.EndLabels = false
		c.Marks[i] = l
	}
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	if p.ends != nil || p.bandCenter(0) != p.l+(p.r-p.l)/4 {
		t.Errorf("%d end labels, the first band at %v of [%v, %v]", len(p.ends), p.bandCenter(0), p.l, p.r)
	}
	if n := bytesCount(mustRender(t, c), "hp-end-label", "hp-leader", "Slope"); n != 0 {
		t.Errorf("%d traces of end labels", n)
	}
}

func bytesCount(b []byte, subs ...string) int {
	n := 0
	for _, s := range subs {
		n += strings.Count(string(b), s)
	}
	return n
}

// TestEndLabelsUpdates checks what a morph finds: the labels in the order
// of the marks, whichever way their values stand, and every line back to a
// point after all of them, so that a label is never matched with a line.
func TestEndLabelsUpdates(t *testing.T) {
	shape := func(marks ...Mark) (names []string, tail string) {
		root, _, _ := bubbleDOM(t, &Chart{ID: "u", Animate: true, Marks: marks})
		for _, n := range query(root, "g.hp-labels > *") {
			if n.hasClass("hp-end-label") {
				if tail != "" {
					t.Error("a label after a leader")
				}
				names = append(names, regexp.MustCompile(`[\d .]+`).ReplaceAllString(n.text(), ""))
			} else if n.hasClass("hp-leader") {
				tail += "l"
			}
		}
		return names, tail
	}
	a, _ := shape(slopeLine("a", 1, 9), slopeLine("b", 9, 1))
	b, crowded := shape(slopeLine("a", 9, 1), slopeLine("b", 9, 1))
	if !slices.Equal(a, b) || !slices.Equal(a, []string{"a", "b", "a", "b"}) {
		t.Errorf("labels %q, then %q", a, b)
	}
	if crowded == "" {
		t.Error("level labels have no lines back")
	}
}

// TestEndText checks that a label fits, and what it gives up first.
func TestEndText(t *testing.T) {
	const f = 11.0
	for _, tc := range []struct {
		name, value string
		w           float64
		left, right string
	}{
		{"Ohio", "58%", 200, "Ohio 58%", "58% Ohio"},
		{"Massachusetts", "58%", 70, "Mass… 58%", "58% Mass…"},
		{"Massachusetts", "58%", 24, "58%", "58%"},
		{"Massachusetts", "58%", 40, "58%", "58%"}, // no room for three of its letters
		{"", "58%", 200, "58%", "58%"},
	} {
		left, right := endText(tc.name, tc.value, true, f, tc.w), endText(tc.name, tc.value, false, f, tc.w)
		if left != tc.left || right != tc.right {
			t.Errorf("%q in %v: %q and %q, want %q and %q", tc.name, tc.w, left, right, tc.left, tc.right)
		}
	}
	for w := 0.0; w < 120; w += 3 {
		for _, left := range []bool{true, false} {
			if s := endText("Massachusetts", "1,234,567", left, f, w); textwidth.Width(s, f) > w+0.01 && s != "" && s != "…" {
				t.Errorf("%q is wider than %v", s, w)
			}
		}
	}
}
