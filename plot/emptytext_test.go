package plot

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

// emptyText matches the "No data" message.
var emptyText = regexp.MustCompile(`<text class="hp-label hp-empty"[^>]*>No data</text>`)

// TestNoEmptyText checks Chart.NoEmptyText: on a chart with no data it
// leaves out the "No data" message and nothing else (the description
// still says the chart is empty, the table is unchanged), and on a chart
// with data it changes nothing.
func TestNoEmptyText(t *testing.T) {
	rink := Shape{Figures: []Figure{ShapeRect(0, -42.5, 100, 42.5, 28), ShapeCircle(69, 22, 15)}}
	tests := []struct {
		name  string
		chart Chart
		empty bool
	}{
		{"no marks", Chart{ID: "c"}, true},
		{"no values", Chart{ID: "c", Marks: []Mark{Line{Name: "a", X: Floats{1, 2}, Y: []float64{nan, nan}}}}, true},
		{"no bar values", Chart{ID: "c", Marks: []Mark{Bar{Name: "a", X: Categories{"P1", "P2"}, Y: []float64{nan, nan}}}}, true},
		{"empty rink", Chart{
			ID: "c", EqualScale: true,
			X:     Axis{Domain: [2]float64{0, 100}, Hide: true},
			Y:     Axis{Domain: [2]float64{-42.5, 42.5}, Hide: true},
			Marks: []Mark{rink, Dot{Name: "Shots", X: Floats{}, Y: []float64{}}},
		}, true},
		{"data", Chart{ID: "c", Marks: []Mark{Dot{Name: "a", X: Floats{1, 2}, Y: []float64{3, 4}}}}, false},
	}
	desc := regexp.MustCompile(`<desc[^>]*>[^<]*</desc>`)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plain := tt.chart
			want := mustRender(t, &plain)
			wantTable := mustTable(t, &plain)
			c := tt.chart
			c.NoEmptyText = true
			got, table := renderChecked(t, &c)
			if table != wantTable {
				t.Errorf("NoEmptyText changed the table:\n%s\n%s", wantTable, table)
			}
			if !tt.empty {
				if !bytes.Equal(got, want) {
					t.Errorf("NoEmptyText changed a chart with data:\n%s\n%s", want, got)
				}
				return
			}
			if !emptyText.Match(want) {
				t.Fatalf("no No data message without NoEmptyText:\n%s", want)
			}
			if emptyText.Match(got) || bytes.Contains(got, []byte("hp-empty")) {
				t.Errorf("NoEmptyText drew the message:\n%s", got)
			}
			if back := emptyText.ReplaceAll(want, nil); !bytes.Equal(got, back) {
				t.Errorf("NoEmptyText did more than leave out the message:\n%s\n%s", back, got)
			}
			d := desc.Find(got)
			if !bytes.Equal(d, desc.Find(want)) {
				t.Errorf("description %s, want %s", d, desc.Find(want))
			}
			if !strings.Contains(string(d), "No data.") && !strings.Contains(string(d), "Empty chart.") {
				t.Errorf("description %s does not say the chart is empty", d)
			}
			// An empty rink's shapes give x values that the description
			// has no words for: no sentence, and no space left for one.
			if strings.HasSuffix(string(d), " </desc>") {
				t.Errorf("description %s ends in a space", d)
			}
		})
	}
}
