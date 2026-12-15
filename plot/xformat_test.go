package plot

import (
	"bytes"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// periodX is the XFormat of most tests: "P2 {x}", and no x for point 1.
func periodX(i int, x string) string {
	if i == 1 {
		return ""
	}
	return "P2 " + x
}

// TestDotXFormatScatter checks every combination of a label, an x text
// of "" and a value of "" on a chart of only dots (mode xy): the row's
// heading and the native title leave out what is "", with no dangling
// " · " or ": ", and a labeled point whose x and value are both ""
// reads its label alone. The table keeps the x column, and the row keys
// and everything outside the headings and titles are unchanged.
func TestDotXFormatScatter(t *testing.T) {
	blankX := func(int, string) string { return "" }
	blankV := func(int, float64) string { return "" }
	tests := []struct {
		name         string
		label        string
		xf           func(int, string) string
		vf           func(int, float64) string
		head, title  string
		value, cellV string
	}{
		{"x", "", nil, nil, "64 ft", "Shots · 64 ft: 10", "10", "10"},
		{"label", "Keller", nil, nil, "Keller · 64 ft", "Shots · Keller · 64 ft: 10", "10", "10"},
		{"x text", "", func(_ int, x string) string { return "14:05 · " + x }, nil, "14:05 · 64 ft", "Shots · 14:05 · 64 ft: 10", "10", "10"},
		{"label and x text", "Keller", func(int, string) string { return "14:05" }, nil, "Keller · 14:05", "Shots · Keller · 14:05: 10", "10", "10"},
		{"no x", "", blankX, nil, "", "Shots: 10", "10", "10"},
		{"label, no x", "Keller", blankX, nil, "Keller", "Shots · Keller: 10", "10", "10"},
		{"no value", "", nil, blankV, "64 ft", "Shots · 64 ft", "", ""},
		{"label, no value", "Keller", nil, blankV, "Keller · 64 ft", "Shots · Keller · 64 ft", "", ""},
		{"no x, no value", "", blankX, blankV, "", "Shots", "", ""},
		{"label alone", "Keller", blankX, blankV, "Keller", "Shots · Keller", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := Dot{Name: "Shots", X: Floats{64}, Y: []float64{10}, XFormat: tt.xf, ValueFormat: tt.vf}
			if tt.label != "" {
				d.Labels = []string{tt.label}
			}
			c := &Chart{ID: "c", X: Axis{Unit: " ft"}, Marks: []Mark{d}}
			out, table := renderChecked(t, c)
			rows := tipReads(t, out)
			if len(rows) != 1 || rows[0].t != tt.head || rows[0].values[0] != tt.value || rows[0].names[0] != "Shots" {
				t.Errorf("tooltip rows %+v, want heading %q and value %q", rows, tt.head, tt.value)
			}
			if got := pointTitles(out); !slices.Equal(got, []string{tt.title}) {
				t.Errorf("titles %q, want %q", got, tt.title)
			}
			wantCells := []string{"64 ft", tt.cellV} // one series: no series column
			if tt.label != "" {
				wantCells = append([]string{tt.label}, wantCells...)
			}
			if got := tableCells(table); len(got) != 1 || !slices.Equal(got[0], wantCells) {
				t.Errorf("table cells %q, want %q", got, wantCells)
			}
			// Nothing but the headings and titles changes.
			d.XFormat = nil
			plain := mustRender(t, &Chart{ID: "c", X: Axis{Unit: " ft"}, Marks: []Mark{d}})
			if a, b := stripHeadsAndTitles(out), stripHeadsAndTitles(plain); !bytes.Equal(a, b) {
				t.Errorf("XFormat changed more than headings and titles:\n%s\n%s", a, b)
			}
			if !bytes.Contains(out, []byte(`"k":"64"`)) {
				t.Errorf("row key changed:\n%s", out)
			}
		})
	}
}

var (
	tipHeading = regexp.MustCompile(`\{"t":"(?:[^"\\]|\\.)*",`)
	titleText  = regexp.MustCompile(`<title>[^<]*</title>`)
)

// stripHeadsAndTitles blanks the tooltip rows' headings and the points'
// native titles, the text XFormat changes.
func stripHeadsAndTitles(out []byte) []byte {
	out = tipHeading.ReplaceAll(out, []byte(`{"t":"",`))
	return titleText.ReplaceAll(out, []byte(`<title></title>`))
}

// TestDotXFormatOverLine checks a Dot beside a Line (mode x): the rows'
// headings are the x values every series shares, so they keep the x
// text, and the Dot's native titles take XFormat's. The Line's titles
// (it has none without Points) and the table are unchanged.
func TestDotXFormatOverLine(t *testing.T) {
	line := Line{Name: "xG", X: Floats{0, 1, 2, 3}, Y: []float64{0, 1, 1, 2}}
	dot := Dot{Name: "Goals", X: Floats{1, 2, 3}, Y: []float64{1, 1, 2}, Labels: []string{"Keller", "", ""}, XFormat: periodX}
	c := &Chart{ID: "c", Marks: []Mark{line, dot}}
	out, table := renderChecked(t, c)
	var heads []string
	for _, r := range tipReads(t, out) {
		heads = append(heads, r.t)
	}
	if want := []string{"0", "1", "2", "3"}; !slices.Equal(heads, want) {
		t.Errorf("headings %q, want %q", heads, want)
	}
	if got, want := pointTitles(out), []string{"Goals · Keller · P2 1: 1", "Goals: 1", "Goals · P2 3: 2"}; !slices.Equal(got, want) {
		t.Errorf("titles %q, want %q", got, want)
	}
	dot.XFormat = nil
	if plain := mustTable(t, &Chart{ID: "c", Marks: []Mark{line, dot}}); plain != table {
		t.Errorf("XFormat changed the table:\n%s\n%s", plain, table)
	}
}

// TestDotXFormatIdentity checks that an XFormat returning the x text it
// is given changes no byte of the chart or its table, on every chart
// LabelFormat is tested with and on a time x axis.
func TestDotXFormatIdentity(t *testing.T) {
	same := func(_ int, x string) string { return x }
	at := func(m int) time.Time { return time.Date(2026, 3, 3, 14, m, 0, 0, time.UTC) }
	charts := labelFormatCharts()
	charts = append(charts, struct {
		name  string
		chart *Chart
	}{"time", &Chart{ID: "c", Marks: []Mark{
		Dot{Name: "Deploys", X: Times{at(0), at(10), at(25)}, Y: []float64{1, 3, 2}, Labels: []string{"v1", "", "v2"}},
	}}})
	for _, tt := range charts {
		t.Run(tt.name, func(t *testing.T) {
			a := mustRender(t, tt.chart)
			c := withXFormat(tt.chart, same)
			if b := mustRender(t, c); !bytes.Equal(a, b) {
				t.Errorf("an identity XFormat changed the output:\n%s\n%s", a, b)
			}
			if ta, tb := mustTable(t, tt.chart), mustTable(t, withXFormat(tt.chart, periodX)); ta != tb {
				t.Errorf("XFormat changed the table:\n%s\n%s", ta, tb)
			}
		})
	}
}

// withXFormat returns a copy of c whose Dots set XFormat f.
func withXFormat(c *Chart, f func(int, string) string) *Chart {
	out := *c
	out.Marks = slices.Clone(c.Marks)
	for i, m := range out.Marks {
		if d, ok := m.(Dot); ok {
			d.XFormat = f
			out.Marks[i] = d
		}
	}
	return &out
}

// TestDotXFormatText checks that XFormat's text is made valid (invalid
// UTF-8 becomes U+FFFD, as validText does) and escaped in every channel.
func TestDotXFormatText(t *testing.T) {
	c := &Chart{ID: "c", Marks: []Mark{Dot{
		Name: "Goals", X: Floats{1}, Y: []float64{1},
		XFormat: func(int, string) string { return "a\xffb<&\"" },
	}}}
	out, _ := renderChecked(t, c)
	const want = "a�b<&\""
	if got := tipReads(t, out)[0].t; got != want {
		t.Errorf("heading %q, want %q", got, want)
	}
	if got := pointTitles(out); !slices.Equal(got, []string{"Goals · " + want + ": 1"}) {
		t.Errorf("titles %q", got)
	}
}

// TestDotXFormatCalls checks when XFormat is called: once per plotted
// point with the x text hyperplot would write, in mark and point order,
// on each render; not on Table calls; not for points whose x, y or size
// is missing, but for points outside the x domain, which are drawn; not
// on other marks, nor on a chart that fails validation.
func TestDotXFormatCalls(t *testing.T) {
	type call struct {
		mark, i int
		x       string
	}
	var calls []call
	record := func(mark int) func(int, string) string {
		return func(i int, x string) string {
			calls = append(calls, call{mark, i, x})
			return "x"
		}
	}
	c := &Chart{ID: "c", X: Axis{Domain: [2]float64{0, 10}, Unit: " ft"}, Marks: []Mark{
		Dot{Name: "Plain", X: Floats{1, 2, math.NaN(), 4, 12}, Y: []float64{1, math.NaN(), 3, 4, 5}, XFormat: record(0)},
		Dot{Name: "Bubbles", X: Floats{1, 2, 3}, Y: []float64{2, 3, 4}, Size: []float64{1, -1, 2}, XFormat: record(1)},
	}}
	want := []call{{0, 0, "1 ft"}, {0, 3, "4 ft"}, {0, 4, "12 ft"}, {1, 0, "1 ft"}, {1, 2, "3 ft"}}
	mustRender(t, c)
	if !slices.Equal(calls, want) {
		t.Errorf("Render called XFormat %v, want %v", calls, want)
	}
	calls = nil
	if _, err := c.Table(); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 0 {
		t.Errorf("Table called XFormat %v", calls)
	}
	bad := &Chart{Marks: []Mark{Dot{Name: "Goals", X: Floats{1, 2}, Y: []float64{1, 2}, Labels: []string{"a"}, XFormat: record(0)}}}
	if _, err := bad.Render(); err == nil || !strings.Contains(err.Error(), "Labels has 1 values but Y has 2") {
		t.Errorf("err %v, want the Labels length error", err)
	}
	if len(calls) != 0 {
		t.Errorf("an invalid chart called XFormat %v", calls)
	}
}

// TestDotXFormatConcurrent renders one chart with XFormat from several
// goroutines (run with -race): every render is the same.
func TestDotXFormatConcurrent(t *testing.T) {
	c := withXFormat(labelFormatCharts()[4].chart, func(i int, x string) string { return strconv.Itoa(i) + ": " + x }) // bubbles
	want := string(mustRender(t, c))
	var wg sync.WaitGroup
	errs := make(chan string, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 5 {
				out, err := c.Render()
				if err != nil {
					errs <- err.Error()
					return
				}
				if string(out) != want {
					errs <- "renders differ"
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}

// hasEmptyDotX reports whether a plotted point of a Dot of c has the x
// text "" (an empty category), which XFormat's "" leaves out, so that an
// identity XFormat changes its heading and title.
func hasEmptyDotX(t *testing.T, c *Chart) bool {
	t.Helper()
	p, err := newPlan(c)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range p.series {
		for i := range s.y {
			if s.kind == kindDot && !math.IsNaN(s.hi[i]) && p.xValue(s, i) == "" {
				return true
			}
		}
	}
	return false
}
