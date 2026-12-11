package plot

import (
	"bytes"
	"html"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

// dotLabelEl matches a drawn dot label, whole, and captures its text.
var dotLabelEl = regexp.MustCompile(`<text class="hp-label hp-dot-label"[^>]*>([^<]*)</text>`)

// dotLabelEls returns the drawn dot label elements of out, whole.
func dotLabelEls(out []byte) []string {
	return dotLabelEl.FindAllString(string(out), -1)
}

// dotLabelTexts returns the text of the drawn dot labels of out.
func dotLabelTexts(out []byte) []string {
	var texts []string
	for _, m := range dotLabelEl.FindAllStringSubmatch(string(out), -1) {
		texts = append(texts, html.UnescapeString(m[1]))
	}
	return texts
}

// stripDotLabels returns out without its drawn dot labels.
func stripDotLabels(out []byte) string {
	return dotLabelEl.ReplaceAllString(string(out), "")
}

// firstWord is the LabelFormat of most tests: the scorer's name alone,
// and no label on every fifth point.
func firstWord(i int, l string) string {
	if i%5 == 4 {
		return ""
	}
	name, _, _ := strings.Cut(l, " ")
	return name
}

// withLabelFormat returns a copy of c whose labeled Dots set
// LabelFormat f, and with premap a copy whose labeled Dots have Labels
// mapped through f (an empty label kept empty) and no LabelFormat: the
// chart the LabelFormat is meant to draw like.
func withLabelFormat(c *Chart, f func(int, string) string, premap bool) *Chart {
	out := *c
	out.Marks = slices.Clone(c.Marks)
	for i, m := range out.Marks {
		d, ok := m.(Dot)
		if !ok || d.Labels == nil {
			continue
		}
		if premap {
			labels := make([]string, len(d.Labels))
			for j, l := range d.Labels {
				if l != "" {
					labels[j] = f(j, l)
				}
			}
			d.Labels = labels
		} else {
			d.LabelFormat = f
		}
		out.Marks[i] = d
	}
	return &out
}

// goals are a game's goals, labeled as Puckdelta labels them.
var (
	goalX      = Floats{3.2, 10.2, 12.6, 21.5, 23.1, 33.0, 41.4, 47.9, 52.8, 55.0}
	goalY      = []float64{1, 2, 1, 3, 2, 4, 3, 5, 4, 6}
	goalLabels = []string{
		"Keller P1 3:12", "Trocheck P1 10:11", "", "Lowry P2 1:30", "Barron P2 3:03",
		"McDavid P2 13:00", "Keller P3 1:24", "Marchand P3 7:55", "Ehlers P3 12:48", "Scheifele P3 15:00",
	}
)

func labelFormatCharts() []struct {
	name  string
	chart *Chart
} {
	periods := RuleX{X: Floats{20, 40}, Labels: []string{"P2", "P3"}}
	return []struct {
		name  string
		chart *Chart
	}{
		{"scatter", &Chart{ID: "c", Width: 480, Height: 220, Marks: []Mark{
			Dot{Name: "Goals", X: goalX, Y: goalY, Labels: goalLabels},
		}}},
		{"narrow scatter", &Chart{ID: "c", Width: 240, Height: 160, Marks: []Mark{
			Dot{Name: "Goals", X: goalX, Y: goalY, Labels: goalLabels},
		}}},
		{"flow with rules", &Chart{ID: "c", Width: 366, Height: 220, Marks: []Mark{
			Line{Name: "Shots", X: goalX, Y: goalY, Curve: CurveStep},
			periods,
			Dot{Name: "Goals", X: goalX, Y: goalY, Labels: goalLabels},
		}}},
		{"flow avoiding lines", &Chart{ID: "c", Width: 366, Height: 220, Marks: []Mark{
			Line{Name: "Shots", X: goalX, Y: goalY, Curve: CurveStep},
			periods,
			Dot{Name: "Goals", X: goalX, Y: goalY, Labels: goalLabels, LabelsAvoidLines: true},
		}}},
		{"bubbles", &Chart{ID: "c", Width: 360, Height: 200, Marks: []Mark{
			Dot{Name: "Goals", X: goalX, Y: goalY, Labels: goalLabels, Size: []float64{1, 4, 2, 8, 3, 9, 1, 2, 5, 7}},
		}}},
		{"two dots on categories", &Chart{ID: "c", Width: 320, Height: 200, Marks: []Mark{
			Dot{Name: "Home", X: Categories{"P1", "P2", "P3"}, Y: []float64{1, 2, 3}, Labels: []string{"Keller P1 3:12", "Lowry P2 1:30", "Ehlers P3 12:48"}},
			Dot{Name: "Away", X: Categories{"P1", "P2", "P3"}, Y: []float64{2, 2, 1}, Labels: []string{"", "McDavid P2 13:00", "Marchand P3 7:55"}},
		}}},
	}
}

// TestDotLabelFormatDrawsOnlyTheLabel checks that LabelFormat changes the
// drawn dot labels alone, and draws them exactly as Labels holding its
// text would: measured, truncated, placed around dots, rule labels and
// each other, in the far rings and off the lines, all from the drawn
// text. Everything else (native titles, the tooltip payload, the
// description, the data table) keeps the full labels.
func TestDotLabelFormatDrawsOnlyTheLabel(t *testing.T) {
	for _, tt := range labelFormatCharts() {
		t.Run(tt.name, func(t *testing.T) {
			plain := mustRender(t, tt.chart)
			formatted := mustRender(t, withLabelFormat(tt.chart, firstWord, false))
			premapped := mustRender(t, withLabelFormat(tt.chart, firstWord, true))
			checkSVG(t, formatted)
			if v := checkSpec(formatted, nil); len(v) > 0 {
				t.Errorf("spec violations:\n%s", strings.Join(v, "\n"))
			}
			if got, want := dotLabelEls(formatted), dotLabelEls(premapped); !slices.Equal(got, want) {
				t.Errorf("drawn labels\n%q\nwant those of Labels holding the formatted text\n%q", got, want)
			}
			if len(dotLabelEls(formatted)) == 0 {
				t.Fatal("no label drawn")
			}
			for _, text := range dotLabelTexts(formatted) {
				if strings.Contains(text, " ") {
					t.Errorf("drawn label %q is not LabelFormat's text", text)
				}
			}
			if a, b := stripDotLabels(plain), stripDotLabels(formatted); a != b {
				t.Errorf("LabelFormat changed more than the drawn labels:\n%s\n%s", a, b)
			}
			// What stayed the same holds the full labels.
			for _, l := range []string{"Keller P1 3:12", "McDavid P2 13:00"} {
				if !strings.Contains(stripDotLabels(formatted), l) {
					t.Errorf("titles and tooltips lack %q", l)
				}
			}
			ta, err := tt.chart.Table()
			if err != nil {
				t.Fatal(err)
			}
			tb, err := withLabelFormat(tt.chart, firstWord, false).Table()
			if err != nil {
				t.Fatal(err)
			}
			if ta != tb {
				t.Errorf("LabelFormat changed the table:\n%s\n%s", ta, tb)
			}
			if !strings.Contains(string(tb), "McDavid P2 13:00") {
				t.Errorf("table lacks the full label:\n%s", tb)
			}
		})
	}
}

// TestDotLabelFormatIdentity checks that a LabelFormat returning each
// label as it is changes no byte.
func TestDotLabelFormatIdentity(t *testing.T) {
	same := func(_ int, l string) string { return l }
	for _, tt := range labelFormatCharts() {
		t.Run(tt.name, func(t *testing.T) {
			a, b := mustRender(t, tt.chart), mustRender(t, withLabelFormat(tt.chart, same, false))
			if !bytes.Equal(a, b) {
				t.Errorf("an identity LabelFormat changed the output:\n%s\n%s", a, b)
			}
		})
	}
}

// TestDotLabelFormatText checks the drawn text for one label in a
// sparse chart, where every label places: an empty result drops just
// that label, invalid UTF-8 is drawn as U+FFFD (validText), markup is
// escaped, and points may share a text.
func TestDotLabelFormatText(t *testing.T) {
	labels := []string{"Keller P1 3:12", "Lowry P2 1:30", "Ehlers P3 12:48"}
	tests := []struct {
		name   string
		format func(int, string) string
		want   []string
	}{
		{"nil", nil, labels},
		{"first word", firstWord, []string{"Keller", "Lowry", "Ehlers"}},
		{"empty drops one", func(i int, l string) string {
			if i == 1 {
				return ""
			}
			return l
		}, []string{"Keller P1 3:12", "Ehlers P3 12:48"}},
		{"all empty", func(int, string) string { return "" }, nil},
		{"invalid UTF-8", func(i int, l string) string { return l[:2] + "\xff" }, []string{"Ke�", "Lo�", "Eh�"}},
		{"markup", func(i int, l string) string { return "<b>&" }, []string{"<b>&", "<b>&", "<b>&"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Chart{ID: "c", Width: 480, Height: 240, Marks: []Mark{
				Dot{Name: "Goals", X: Floats{0, 10, 20}, Y: []float64{0, 10, 20}, Labels: labels, LabelFormat: tt.format},
			}}
			out := mustRender(t, c)
			checkSVG(t, out)
			if got := dotLabelTexts(out); !slices.Equal(got, tt.want) {
				t.Errorf("drawn labels %q, want %q", got, tt.want)
			}
			// The markup writer would draw invalid bytes as U+FFFD anyway:
			// the text placement measures must be valid too (validText).
			p, err := newPlan(c)
			if err != nil {
				t.Fatal(err)
			}
			placed, _ := p.placeDotLabels()
			var got []string
			for _, l := range placed {
				got = append(got, l.text)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("placed labels %q, want %q", got, tt.want)
			}
			for _, l := range labels {
				if !strings.Contains(string(out), "<title>Goals · "+l+" · ") {
					t.Errorf("no <title> holds %q", l)
				}
			}
		})
	}
}

// TestDotLabelFormatPlacesMore checks, on a small card where the full
// labels crowd (truncated to a third of the plot, most dropped), that
// the drawn text is what placement measures: short names place more
// labels, none truncated, as Puckdelta measured on its game card (4 to
// 9 labels).
func TestDotLabelFormatPlacesMore(t *testing.T) {
	c := &Chart{ID: "card", Width: 260, Height: 140, Marks: []Mark{
		Line{Name: "Shots", X: goalX, Y: goalY, Curve: CurveStep},
		RuleX{X: Floats{20, 40}, Labels: []string{"P2", "P3"}},
		Dot{Name: "Goals", X: goalX, Y: goalY, Labels: goalLabels},
	}}
	name := func(_ int, l string) string {
		n, _, _ := strings.Cut(l, " ")
		return n
	}
	full := dotLabelTexts(mustRender(t, c))
	short := dotLabelTexts(mustRender(t, withLabelFormat(c, name, false)))
	truncated := 0
	for _, l := range full {
		if strings.HasSuffix(l, "…") {
			truncated++
		}
	}
	if truncated == 0 || len(full) >= 9 {
		t.Fatalf("full labels %q: want some truncated and some dropped, to test anything", full)
	}
	// The counts docs/DESIGN.md quotes.
	if len(full) != 4 || len(short) != 6 {
		t.Errorf("short labels placed %d (%q), full labels %d (%q): want 6 and 4", len(short), short, len(full), full)
	}
	for _, l := range short {
		if strings.HasSuffix(l, "…") || strings.Contains(l, " ") {
			t.Errorf("short label %q truncated or not LabelFormat's", l)
		}
	}
	t.Logf("full %d %q, short %d %q", len(full), full, len(short), short)
}

// TestDotLabelFormatCalls checks when LabelFormat is called: once per
// point whose label is not "", in mark and point order, on each render
// and each Table call; not at all without Labels, and not on a chart
// that fails validation. It never writes the Chart's Labels.
func TestDotLabelFormatCalls(t *testing.T) {
	type call struct {
		mark, i int
		label   string
	}
	var calls []call
	record := func(mark int) func(int, string) string {
		return func(i int, l string) string {
			calls = append(calls, call{mark, i, l})
			return "x"
		}
	}
	home := []string{"Keller P1 3:12", "", "Ehlers P3 12:48"}
	away := []string{"", "McDavid P2 13:00", "Marchand P3 7:55"}
	saved := slices.Clone(home)
	c := &Chart{ID: "c", Marks: []Mark{
		Dot{Name: "Home", X: Floats{1, 2, 3}, Y: []float64{1, 2, 3}, Labels: home, LabelFormat: record(0)},
		Dot{Name: "Unlabeled", X: Floats{1, 2, 3}, Y: []float64{3, 2, 1}, LabelFormat: record(1)},
		Dot{Name: "Away", X: Floats{1, 2, 3}, Y: []float64{2, 2, 1}, Labels: away, LabelFormat: record(2)},
	}}
	want := []call{{0, 0, "Keller P1 3:12"}, {0, 2, "Ehlers P3 12:48"}, {2, 1, "McDavid P2 13:00"}, {2, 2, "Marchand P3 7:55"}}
	mustRender(t, c)
	if !slices.Equal(calls, want) {
		t.Errorf("Render called LabelFormat %v, want %v", calls, want)
	}
	calls = nil
	if _, err := c.Table(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(calls, want) {
		t.Errorf("Table called LabelFormat %v, want %v", calls, want)
	}
	if !slices.Equal(home, saved) {
		t.Errorf("Labels written: %q, want %q", home, saved)
	}
	calls = nil
	bad := &Chart{Marks: []Mark{Dot{Name: "Home", X: Floats{1, 2}, Y: []float64{1, 2}, Labels: []string{"a"}, LabelFormat: record(0)}}}
	if _, err := bad.Render(); err == nil || !strings.Contains(err.Error(), "Labels has 1 values but Y has 2") {
		t.Errorf("err %v, want the Labels length error", err)
	}
	if len(calls) != 0 {
		t.Errorf("an invalid chart called LabelFormat %v", calls)
	}
}

// TestDotLabelFormatConcurrent renders one chart with LabelFormat from
// several goroutines (run with -race): every render is the same.
func TestDotLabelFormatConcurrent(t *testing.T) {
	c := withLabelFormat(labelFormatCharts()[3].chart, firstWord, false)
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
