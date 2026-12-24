package plot

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestFormatterDash: a formatter that writes a dash, with or without spaces
// around it, gives no value, in every mark. The table spells it out for
// screen readers, and never holds a bare dash (spec §3.8).
func TestFormatterDash(t *testing.T) {
	cats, xs, ys := Categories{"a", "b"}, Floats{1, 2}, []float64{1, 2}
	ohlc := Candle{Name: "s", X: cats, Open: ys, High: ys, Low: ys, Close: ys}
	cells := Cells{Name: "s", Size: 1, Cols: 2, Values: ys, Thresholds: []float64{1}}
	for _, text := range []string{"–", " – ", " –", "–\u00a0", "–\x01", "\ufffe – ", "\u0085–"} {
		format := func(float64) string { return text }
		formatted, texts := cells, cells
		formatted.Format, texts.Texts = format, []string{text, text}
		for _, unit := range []string{"", " ", " ms"} {
			for name, marks := range map[string][]Mark{
				"line":        {Line{Name: "s", X: xs, Y: ys}},
				"bar":         {Bar{Name: "s", X: cats, Y: ys}},
				"dot":         {Dot{Name: "s", X: xs, Y: ys}},
				"value text":  {Dot{Name: "s", X: xs, Y: ys, ValueFormat: func(int, float64) string { return text }}},
				"bubble":      {Dot{Name: "s", X: xs, Y: ys, Size: ys}},
				"bubble text": {Dot{Name: "s", X: xs, Y: ys, Size: ys, ValueFormat: func(int, float64) string { return text }}},
				"box":         {Box{Name: "s", X: cats, Samples: [][]float64{{1, 2, 3}, {4, 5}}}},
				"candle":      {ohlc},
				"waterfall":   {Waterfall{Name: "s", X: cats, Y: ys}},
				"bins":        {Bins{Name: "s", Edges: Floats{0, 1, 2}, Y: ys}},
				"cells":       {formatted},
				"cell texts":  {texts},
				"bullet":      {Bullet{Name: "s", X: cats, Y: ys, Target: ys}},
				"dumbbell":    {Dumbbell{Name: "s", X: cats, Y: ys}, Dumbbell{Name: "t", X: cats, Y: ys}},
				"diverging":   {Diverging{Name: "s", X: cats, Y: ys}, Diverging{Name: "t", X: cats, Y: ys}},
				"pie":         {Pie{Name: "s", X: cats, Y: ys}},
				"funnel":      {Funnel{Name: "s", X: cats, Y: ys}},
				"treemap":     {Treemap{Name: "s", X: cats, Y: ys}},
				"gauge":       {Gauge{Name: "s", Value: 1, Max: 2}},
				"heatmap":     {Heatmap{Name: "s", X: cats, Rows: cats, Y: ys, ShowValues: true}},
				"radar":       {Radar{Name: "s", X: Categories{"a", "b", "c"}, Y: []float64{1, 2, 3}}},
				"units":       {Units{Name: "s", X: cats, Y: ys}},
			} {
				c := &Chart{ID: "z", Y: Axis{Unit: unit, Format: format}, Bubble: BubbleScale{Unit: unit, Format: format}, Marks: marks}
				svg, err := c.Render()
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				table, err := c.Table()
				if err != nil {
					t.Fatalf("%s: Table: %v", name, err)
				}
				assertSpec(t, fmt.Sprintf("%s, format %q, unit %q", name, text, unit), svg, []byte(table))
				if unit == "" && name != "gauge" && !strings.Contains(string(table), missingCell) {
					t.Errorf("%s, format %q: no cell is written as missing", name, text)
				}
			}
		}
	}
}

// TestDashNames: a label, a series name or a category may itself be a dash.
// In a cell of the table it is written as a missing value is, since a
// screen reader reads a bare dash as blank (spec §3.8).
func TestDashNames(t *testing.T) {
	xs, ys, times := Floats{1, 2}, []float64{1, 2}, Times{time.Unix(0, 0), time.Unix(60, 0)}
	for _, text := range []string{"–", " – ", "–\u00a0", "–\x01", "\ufffe – ", "\u0085–"} {
		labels, cats := []string{text, ""}, Categories{text, "b"}
		dot := func(name string, x Values, size []float64) Dot {
			return Dot{Name: name, X: x, Y: ys, Labels: labels, Size: size}
		}
		for name, marks := range map[string][]Mark{
			"points":          {dot(text, xs, nil)},
			"points of two":   {dot(text, xs, nil), dot("t", xs, nil)},
			"points in time":  {dot(text, times, nil), dot("t", times, nil)},
			"bubbles":         {dot(text, xs, ys), dot("t", xs, nil)},
			"beside a line":   {Line{Name: text, X: xs, Y: ys}, dot("t", xs, nil)},
			"on bands":        {dot(text, cats, nil), Bar{Name: "t", X: cats, Y: ys}},
			"bubble on bands": {dot(text, cats, ys), Bar{Name: "t", X: cats, Y: ys}},
			"horizontal":      {Bar{Name: text, X: cats, Y: ys}, Bar{Name: "t", X: cats, Y: ys}},
			"pie":             {Pie{Name: text, X: cats, Y: ys}},
			"funnel":          {Funnel{Name: text, X: cats, Y: ys}},
			"treemap":         {Treemap{Name: text, X: cats, Y: ys}, Treemap{Name: "t", X: cats, Y: ys}},
			"gauge":           {Gauge{Name: text, Value: 1, Max: 2}},
			"heatmap":         {Heatmap{Name: text, X: cats, Rows: cats, Y: ys}},
			"units":           {Units{Name: text, X: cats, Y: ys}},
			"radar":           {Radar{Name: text, X: Categories{text, "b", "c"}, Y: []float64{1, 2, 3}}},
			"dumbbell":        {Dumbbell{Name: text, X: cats, Y: ys}, Dumbbell{Name: "t", X: cats, Y: ys}},
		} {
			c := &Chart{ID: "z", Marks: marks, Horizontal: name == "horizontal"}
			svg, err := c.Render()
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			table, err := c.Table()
			if err != nil {
				t.Fatalf("%s: Table: %v", name, err)
			}
			assertSpec(t, fmt.Sprintf("%s, name %q", name, text), svg, []byte(table))
			if _, ok := marks[len(marks)-1].(Dot); ok && !strings.Contains(string(table), "<td>"+missingCell+"</td>") {
				t.Errorf("%s, label %q: its cell is not spelled out", name, text)
			}
		}
	}
}
