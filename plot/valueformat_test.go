package plot

import (
	"bytes"
	"encoding/json"
	"html"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// pointTitleEl matches a point's native title (the chart's own <title>
// has an id) and captures its text.
var pointTitleEl = regexp.MustCompile(`<title>([^<]*)</title>`)

// pointTitles returns the text of the native titles of out's points.
func pointTitles(out []byte) []string {
	var titles []string
	for _, m := range pointTitleEl.FindAllSubmatch(out, -1) {
		titles = append(titles, html.UnescapeString(string(m[1])))
	}
	return titles
}

// tipRead is a tooltip row as it reads: its heading, and its entries'
// names and values.
type tipRead struct {
	t      string
	names  []string
	values []string
}

// tipReads decodes out's tooltip payload.
func tipReads(t *testing.T, out []byte) []tipRead {
	t.Helper()
	m := regexp.MustCompile(`<metadata class="hp-tips">(.*?)</metadata>`).FindSubmatch(out)
	if m == nil {
		t.Fatal("no hp-tips payload")
	}
	var w struct {
		Rows []struct {
			T string  `json:"t"`
			V [][]any `json:"v"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(m[1], &w); err != nil {
		t.Fatalf("payload: %v", err)
	}
	rows := make([]tipRead, len(w.Rows))
	for i, r := range w.Rows {
		rows[i].t = r.T
		for _, e := range r.V {
			rows[i].names = append(rows[i].names, e[1].(string))
			rows[i].values = append(rows[i].values, e[2].(string))
		}
	}
	return rows
}

// tableCells returns the cells of each body row of a data table, the
// missing form read as "–".
func tableCells(table string) [][]string {
	_, body, _ := strings.Cut(table, "<tbody>")
	var rows [][]string
	cell := regexp.MustCompile(`<t[hd][^>]*>(.*?)</t[hd]>`)
	for _, tr := range strings.Split(body, "<tr ")[1:] {
		var cells []string
		for _, c := range cell.FindAllStringSubmatch(tr, -1) {
			text := c[1]
			if text == missingCell {
				text = missing
			}
			cells = append(cells, html.UnescapeString(text))
		}
		rows = append(rows, cells)
	}
	return rows
}

// renderChecked renders c and its table, checks both are well-formed and
// within the spec (the table's part cells joining to the tooltip values
// included), and returns them.
func renderChecked(t *testing.T, c *Chart) ([]byte, string) {
	t.Helper()
	out := mustRender(t, c)
	checkSVG(t, out)
	table := mustTable(t, c)
	if v := checkSpec(out, []byte(table)); len(v) > 0 {
		t.Errorf("spec violations:\n%s\n%s\n%s", strings.Join(v, "\n"), out, table)
	}
	return out, table
}

// goalValue is the ValueFormat of most tests: "goal {v}", and no value
// for point 1.
func goalValue(i int, v float64) string {
	if i == 1 {
		return ""
	}
	return "goal " + strconv.FormatFloat(v, 'f', -1, 64)
}

// TestDotValueFormatScatter checks a chart of only dots (mode xy): each
// plotted point's tooltip value, native title and table cell are
// ValueFormat's text, and "" shows no value at all (an empty value, no
// ": " in the title, an empty cell) while the label stays.
func TestDotValueFormatScatter(t *testing.T) {
	c := &Chart{ID: "c", Marks: []Mark{Dot{
		Name:        "Goals",
		X:           Floats{1, 2, 3, 4},
		Y:           []float64{1, 2, math.NaN(), 3},
		Labels:      []string{"Keller", "Lowry", "Barron", "Ehlers"},
		ValueFormat: goalValue,
	}}}
	out, table := renderChecked(t, c)
	want := []tipRead{
		{"Keller · 1", []string{"Goals"}, []string{"goal 1"}},
		{"Lowry · 2", []string{"Goals"}, []string{""}},
		{"Ehlers · 4", []string{"Goals"}, []string{"goal 3"}},
	}
	got := tipReads(t, out)
	if len(got) != len(want) {
		t.Fatalf("tooltip rows %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].t != want[i].t || !slices.Equal(got[i].names, want[i].names) || !slices.Equal(got[i].values, want[i].values) {
			t.Errorf("tooltip row %d %+v, want %+v", i, got[i], want[i])
		}
	}
	wantTitles := []string{"Goals · Keller · 1: goal 1", "Goals · Lowry · 2", "Goals · Ehlers · 4: goal 3"}
	if got := pointTitles(out); !slices.Equal(got, wantTitles) {
		t.Errorf("titles %q, want %q", got, wantTitles)
	}
	wantCells := [][]string{{"Keller", "1", "goal 1"}, {"Lowry", "2", ""}, {"Ehlers", "4", "goal 3"}}
	if got := tableCells(table); !slices.EqualFunc(got, wantCells, slices.Equal) {
		t.Errorf("table cells %q, want %q\n%s", got, wantCells, table)
	}
	if !strings.Contains(table, "<td></td>") {
		t.Errorf("no empty cell for the point without a value:\n%s", table)
	}
}

// TestDotValueFormatOverArea checks a Dot beside an Area (mode x), the
// goal markers on a flow chart: the Dot's entry carries its labels and
// ValueFormat's value, repeated points at one x join the values that are
// not "", and a row whose values are all "" reads "". The Area is
// untouched.
func TestDotValueFormatOverArea(t *testing.T) {
	area := Area{Name: "xG", X: Floats{0, 1, 2, 3, 4}, Y: []float64{0, 1, 1, 2, 3}}
	tests := []struct {
		name   string
		format func(int, float64) string
		values []string // the Goals entry at x 1, 3 and 4
	}{
		{"nil", nil, []string{"1", "2, 2", "3"}},
		{"values", func(i int, v float64) string { return "g" + strconv.Itoa(i) }, []string{"g0", "g1, g2", "g3"}},
		{"one of two empty", goalValue, []string{"goal 1", "goal 2", "goal 3"}},
		{"all empty", func(int, float64) string { return "" }, []string{"", "", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Chart{ID: "c", Marks: []Mark{area, Dot{
				Name:        "Goals",
				X:           Floats{1, 3, 3, 4},
				Y:           []float64{1, 2, 2, 3},
				Labels:      []string{"Keller", "Lowry", "Ehlers", ""},
				ValueFormat: tt.format,
			}}}
			out, table := renderChecked(t, c)
			rows := tipReads(t, out)
			var got []string
			for _, r := range rows {
				if r.values[1] != missing {
					got = append(got, r.values[1])
				}
				if want := []string{"0", "1", "1", "2", "3"}[slices.Index([]string{"0", "1", "2", "3", "4"}, r.t)]; r.values[0] != want {
					t.Errorf("row %q: xG reads %q, want %q", r.t, r.values[0], want)
				}
			}
			if !slices.Equal(got, tt.values) {
				t.Errorf("Goals values %q, want %q", got, tt.values)
			}
			if rows[3].names[1] != "Goals · Lowry, Ehlers" {
				t.Errorf("repeated points' entry name %q", rows[3].names[1])
			}
			cells := tableCells(table)
			for i, r := range rows {
				if cells[i][len(cells[i])-1] != r.values[1] {
					t.Errorf("table row %d %q, want its Goals cell to read %q", i, cells[i], r.values[1])
				}
			}
		})
	}
}

// TestDotValueFormatBubbles checks that on a bubble ValueFormat formats
// the y part alone, and that "" leaves the part out by the parts rule,
// so the value reads its size and the y part cell is missing, while a
// plain dot in the same chart with "" has an empty y cell and a missing
// size cell: both rows' part cells still join to their values (checked
// by renderChecked).
func TestDotValueFormatBubbles(t *testing.T) {
	c := &Chart{ID: "c", Width: 360, Height: 200, Marks: []Mark{
		Dot{Name: "Shots", X: Floats{1, 2, 3}, Y: []float64{1, 2, 3}, Size: []float64{4, 9, math.NaN()}, ValueFormat: goalValue},
		Dot{Name: "Goals", X: Floats{1, 2}, Y: []float64{2, 1}, ValueFormat: func(i int, _ float64) string {
			if i == 0 {
				return ""
			}
			return "GWG"
		}},
	}}
	out, table := renderChecked(t, c)
	var got []string
	for _, r := range tipReads(t, out) {
		got = append(got, r.values[0])
	}
	if want := []string{"goal 1; Size 4", "Size 9", "", "GWG"}; !slices.Equal(got, want) {
		t.Errorf("values %q, want %q", got, want)
	}
	wantTitles := []string{"Shots · 1: goal 1; Size 4", "Shots · 2: Size 9", "Goals · 1", "Goals · 2: GWG"}
	if got := pointTitles(out); !slices.Equal(got, wantTitles) {
		t.Errorf("titles %q, want %q", got, wantTitles)
	}
	wantCells := [][]string{
		{"Shots", "1", "goal 1", "4"},
		{"Shots", "2", missing, "9"},
		{"Goals", "1", "", missing},
		{"Goals", "2", "GWG", missing},
	}
	if got := tableCells(table); !slices.EqualFunc(got, wantCells, slices.Equal) {
		t.Errorf("table cells %q, want %q\n%s", got, wantCells, table)
	}
}

// TestDotValueFormatRepeatedBubbles checks repeated bubbles at one x in
// mode x: each part joins its values, and a y part that is "" adds none.
func TestDotValueFormatRepeatedBubbles(t *testing.T) {
	c := &Chart{ID: "c", Width: 360, Height: 200, Marks: []Mark{
		Line{Name: "Trend", X: Floats{1, 2}, Y: []float64{1, 2}},
		Dot{Name: "Shots", X: Floats{2, 2, 2}, Y: []float64{1, 2, 3}, Size: []float64{4, 9, 1}, ValueFormat: goalValue},
	}}
	out, _ := renderChecked(t, c)
	rows := tipReads(t, out)
	if got, want := rows[1].values[1], "goal 1, goal 3; Size 4, 9, 1"; got != want {
		t.Errorf("repeated bubbles read %q, want %q", got, want)
	}
}

// TestDotValueFormatIdentity checks that a ValueFormat returning the
// value Y.Format would write changes no byte of the chart or its table,
// on every chart LabelFormat is tested with (bubbles among them), and
// that a ValueFormat leaves the description alone.
func TestDotValueFormatIdentity(t *testing.T) {
	same := func(_ int, v float64) string { return formatValue(v) }
	desc := regexp.MustCompile(`<desc[^>]*>[^<]*</desc>`)
	for _, tt := range labelFormatCharts() {
		t.Run(tt.name, func(t *testing.T) {
			a := mustRender(t, tt.chart)
			c := withValueFormat(tt.chart, same)
			b := mustRender(t, c)
			if !bytes.Equal(a, b) {
				t.Errorf("an identity ValueFormat changed the output:\n%s\n%s", a, b)
			}
			if ta, tb := mustTable(t, tt.chart), mustTable(t, c); ta != tb {
				t.Errorf("an identity ValueFormat changed the table:\n%s\n%s", ta, tb)
			}
			other := mustRender(t, withValueFormat(tt.chart, goalValue))
			if da, db := desc.Find(a), desc.Find(other); !bytes.Equal(da, db) {
				t.Errorf("ValueFormat changed the description:\n%s\n%s", da, db)
			}
		})
	}
}

// withValueFormat returns a copy of c whose Dots set ValueFormat f.
func withValueFormat(c *Chart, f func(int, float64) string) *Chart {
	out := *c
	out.Marks = slices.Clone(c.Marks)
	for i, m := range out.Marks {
		if d, ok := m.(Dot); ok {
			d.ValueFormat = f
			out.Marks[i] = d
		}
	}
	return &out
}

// TestDotValueFormatText checks that ValueFormat's text is made valid
// (invalid UTF-8 becomes U+FFFD, as validText does) and escaped in every
// channel.
func TestDotValueFormatText(t *testing.T) {
	c := &Chart{ID: "c", Marks: []Mark{Dot{
		Name: "Goals", X: Floats{1}, Y: []float64{1},
		ValueFormat: func(int, float64) string { return "a\xffb<&" },
	}}}
	out, table := renderChecked(t, c)
	const want = "a�b<&"
	if got := tipReads(t, out)[0].values[0]; got != want {
		t.Errorf("tooltip value %q, want %q", got, want)
	}
	if got := pointTitles(out); !slices.Equal(got, []string{"Goals · 1: " + want}) {
		t.Errorf("titles %q", got)
	}
	if got := tableCells(table)[0]; got[len(got)-1] != want {
		t.Errorf("table row %q", got)
	}
}

// TestDotValueFormatCalls checks when ValueFormat is called: once per
// plotted point with its y value, in mark and point order, on each
// render and each Table call; not for points whose x, y or size is
// missing, but for points outside the x domain, which are drawn; not on
// other marks, nor on a chart that fails validation. It never writes the
// Chart's Y.
func TestDotValueFormatCalls(t *testing.T) {
	type call struct {
		mark, i int
		v       float64
	}
	var calls []call
	record := func(mark int) func(int, float64) string {
		return func(i int, v float64) string {
			calls = append(calls, call{mark, i, v})
			return "x"
		}
	}
	y := []float64{1, math.NaN(), 3, 4, 5}
	saved := slices.Clone(y)
	c := &Chart{ID: "c", X: Axis{Domain: [2]float64{0, 10}}, Marks: []Mark{
		Dot{Name: "Plain", X: Floats{1, 2, math.NaN(), 4, 12}, Y: y, ValueFormat: record(0)},
		Dot{Name: "Bubbles", X: Floats{1, 2, 3}, Y: []float64{2, 3, 4}, Size: []float64{1, -1, 2}, ValueFormat: record(1)},
	}}
	want := []call{{0, 0, 1}, {0, 3, 4}, {0, 4, 5}, {1, 0, 2}, {1, 2, 4}}
	mustRender(t, c)
	if !slices.Equal(calls, want) {
		t.Errorf("Render called ValueFormat %v, want %v", calls, want)
	}
	calls = nil
	if _, err := c.Table(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(calls, want) {
		t.Errorf("Table called ValueFormat %v, want %v", calls, want)
	}
	if !slices.EqualFunc(y, saved, func(a, b float64) bool { return a == b || math.IsNaN(a) && math.IsNaN(b) }) {
		t.Errorf("Y written: %v, want %v", y, saved)
	}
	calls = nil
	bad := &Chart{Marks: []Mark{Dot{Name: "Goals", X: Floats{1, 2}, Y: []float64{1, 2}, Labels: []string{"a"}, ValueFormat: record(0)}}}
	if _, err := bad.Render(); err == nil || !strings.Contains(err.Error(), "Labels has 1 values but Y has 2") {
		t.Errorf("err %v, want the Labels length error", err)
	}
	if len(calls) != 0 {
		t.Errorf("an invalid chart called ValueFormat %v", calls)
	}
}

// TestDotValueFormatConcurrent renders one chart with ValueFormat from
// several goroutines (run with -race): every render and table is the
// same.
func TestDotValueFormatConcurrent(t *testing.T) {
	c := withValueFormat(labelFormatCharts()[4].chart, goalValue) // bubbles
	want, wantTable := string(mustRender(t, c)), mustTable(t, c)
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
				table, err := c.Table()
				if err != nil {
					errs <- err.Error()
					return
				}
				if string(out) != want || string(table) != wantTable {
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
