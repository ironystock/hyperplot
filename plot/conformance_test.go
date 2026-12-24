package plot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestConformance renders every fixture of spec/conformance (format in
// its README) and checks that the Go reference server reproduces each
// reference file byte for byte and passes every server assertion,
// including those marked should. With -update it rewrites the reference
// files instead; review the diff like a golden file, and remember that a
// change to a reference file is a change to what the spec's fixtures
// promise other implementations.

const conformanceDir = "../spec/conformance"

// confInput is a fixture's input.json.
type confInput struct {
	Spec   int                   `json:"spec"`
	About  string                `json:"about"`
	Chart  *confChart            `json:"chart"`
	Frames map[string]*confChart `json:"frames"`
	// Panels are charts that stand side by side, aligned (Align) on the
	// axes Share names: "xy" (the default), "x", "y" or "none". Their
	// documents are panel-1, panel-2, ... and, with Table, panel-1-table.
	Panels []*confChart `json:"panels"`
	Share  string       `json:"share"`
	Table  bool         `json:"table"`
}

// panels aligns the input's panels, by document name.
func (in *confInput) panels() (map[string]*Chart, error) {
	share, ok := map[string]Share{"": ShareXY, "xy": ShareXY, "x": ShareX, "y": ShareY, "none": ShareNone}[in.Share]
	if !ok {
		return nil, fmt.Errorf("unknown share %q", in.Share)
	}
	list := make([]Chart, len(in.Panels))
	for i, p := range in.Panels {
		c, err := p.chart()
		if err != nil {
			return nil, fmt.Errorf("panel %d: %w", i+1, err)
		}
		list[i] = *c
	}
	list, err := Align(list, share)
	if err != nil {
		return nil, err
	}
	out := map[string]*Chart{}
	for i := range list {
		out[fmt.Sprintf("panel-%d", i+1)] = &list[i]
	}
	return out, nil
}

// tableDoc reports whether a document is a table: "table", the one of the
// document "chart", or "{panel}-table".
func tableDoc(name string) bool { return name == "table" || strings.HasSuffix(name, "-table") }

// tableOf names the table of a chart's document.
func tableOf(name string) string {
	if name == "chart" {
		return "table"
	}
	return name + "-table"
}

// confChart describes one chart independently of any language.
type confChart struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Width   float64 `json:"width"`
	Height  float64 `json:"height"`
	Animate bool    `json:"animate"`
	// Horizontal exchanges the places of the axes: the categories run down
	// the left, the values along the bottom.
	Horizontal bool `json:"horizontal"`
	// KeyOrder is the keyboard order of a mode xy chart's points: "" or
	// "x", "y" or "y-desc", written to the metadata as "ko" (spec §3.5).
	KeyOrder string `json:"keyOrder"`
	X        struct {
		TimeDomain []string  `json:"timeDomain"`
		Domain     []float64 `json:"domain"`
		Log        bool      `json:"log"`
	} `json:"x"`
	Y struct {
		Domain []float64 `json:"domain"`
		Label  string    `json:"label"`
		Unit   string    `json:"unit"`
		Log    bool      `json:"log"`
	} `json:"y"`
	// Bubble is the chart's bubble scale (W4), every key optional.
	Bubble struct {
		Max    float64 `json:"max"`
		Radius float64 `json:"radius"`
		Label  string  `json:"label"`
		Unit   string  `json:"unit"`
	} `json:"bubble"`
	Marks []confMark `json:"marks"`
}

// confX is a fixture's x values: exactly one of times, floats and
// categories.
type confX struct {
	Times      []string  `json:"times"`
	Floats     []float64 `json:"floats"`
	Categories []string  `json:"categories"`
}

// values maps x values to Values, or nil when none is set.
func (cx *confX) values() (Values, error) {
	switch {
	case cx.Times != nil:
		ts := make(Times, len(cx.Times))
		for i, s := range cx.Times {
			t, err := time.Parse(time.RFC3339Nano, s)
			if err != nil {
				return nil, err
			}
			ts[i] = t
		}
		return ts, nil
	case cx.Floats != nil:
		return Floats(cx.Floats), nil
	case cx.Categories != nil:
		return Categories(cx.Categories), nil
	}
	return nil, nil
}

// decodeRaw decodes a fixture's from or to strictly into v.
func decodeRaw(raw json.RawMessage, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

type confMark struct {
	// A pie's hole (a fraction of its radius), the category that stands
	// for the rest, its slices' pinned slots, and whether it leaves out
	// its labels.
	Hole     float64 `json:"hole"`
	Other    string  `json:"other"`
	Slots    []int   `json:"slots"`
	NoLabels bool    `json:"noLabels"`

	Type  string  `json:"type"`
	Name  *string `json:"name"`
	Class string  `json:"class"` // the mark's Class
	X     confX   `json:"x"`
	// From and To are a spanx's x values (like x) or a spany's numbers.
	From    json.RawMessage `json:"from"`
	To      json.RawMessage `json:"to"`
	Y       []*float64      `json:"y"`
	Labels  []string        `json:"labels"`
	Totals  []bool          `json:"totals"`
	Samples [][]*float64    `json:"samples"`
	Stats   [][]*float64    `json:"stats"`
	MinMax  bool            `json:"minMax"`
	// A candle's prices, one per x value, null for a missing one.
	Open  []*float64 `json:"open"`
	High  []*float64 `json:"high"`
	Low   []*float64 `json:"low"`
	Close []*float64 `json:"close"`
	// A dot's sizes (W4), one per x value, null for a missing one.
	Size []*float64 `json:"size"`
	// A dot's value texts, one per point ("" an empty value), and whether
	// it leaves its series out of rows where it has no point (spec §3.5).
	ValueTexts  []string `json:"valueTexts"`
	OmitMissing bool     `json:"omitMissing"`
	// Points draws a dot at each point of a line, and EndLabels its name
	// and value beside its first and last ones. Neutral centers a diverging
	// level on the line.
	Points    bool `json:"points"`
	EndLabels bool `json:"endLabels"`
	Neutral   bool `json:"neutral"`
	// Above draws a dot's series over the axes and rules, in
	// g.hp-marks.hp-above (spec §3.3).
	Above bool `json:"above"`
	// A dot's author classes and keys, one entry per point ("" for none):
	// the classes go on the point's circle and label, the key on its
	// circle (data-hp-key) and its mode xy row ("p").
	Classes []string `json:"classes"`
	Keys    []string `json:"keys"`
	// A dot's symbols (spec §3.3): the series' and one per point ("" for
	// the series'); a dumbbell has the series' alone.
	Symbol  string   `json:"symbol"`
	Symbols []string `json:"symbols"`
	// A shape's figures, each an object with one key, "line", "circle",
	// "arc" or "rect", holding its numbers (null for a missing one), and
	// whether it is filled.
	Figures []map[string][]*float64 `json:"figures"`
	Fill    bool                    `json:"fill"` // a radar's too: whether its outline is washed
	// Over draws a shape over the data (g.hp-overlay).
	Over bool `json:"over"`
	// A cells mark's grid: its lower left corner, cell size and columns,
	// its values row by row (null for a missing one), thresholds, and
	// optional headings and texts, one per value.
	X0         *float64   `json:"x0"`
	Y0         *float64   `json:"y0"`
	CellSize   float64    `json:"cellSize"`
	Cols       int        `json:"cols"`
	Values     []*float64 `json:"values"`
	Thresholds []float64  `json:"thresholds"`
	Headings   []string   `json:"headings"`
	Texts      []string   `json:"texts"`
	// A bins mark's edges, floats or times, one more than its y.
	Edges *confX `json:"edges"`
	// A heatmap's rows, one category per value, and whether it prints its
	// values. (Its thresholds are Thresholds.)
	Rows       *confX `json:"rows"`
	ShowValues bool   `json:"showValues"`
	// What one icon of a units mark stands for (0 for 1), and its shape:
	// "dot" (the default), "square" or "person".
	Per  float64 `json:"per"`
	Icon string  `json:"icon"`
	// A bullet's targets, one per category (null for none), or a gauge's one
	// number; the ranges of either; and a gauge's value (null for a missing
	// one) and the ends of its scale.
	Target json.RawMessage `json:"target"`
	Ranges []confRange     `json:"ranges"`
	Value  *float64        `json:"value"`
	Min    float64         `json:"min"`
	Max    float64         `json:"max"`
}

// confRange is a range of a bullet or a gauge.
type confRange struct {
	To    float64 `json:"to"`
	Label string  `json:"label"`
}

// ranges maps the ranges of a bullet or a gauge.
func (m *confMark) ranges() []Range {
	var out []Range
	for _, r := range m.Ranges {
		out = append(out, Range(r))
	}
	return out
}

// bullet maps a fixture's bullet mark (spec/conformance README).
func (m *confMark) bullet(mi int, name string, x Values, y []float64) (Bullet, error) {
	cats, ok := x.(Categories)
	if !ok {
		return Bullet{}, fmt.Errorf("mark %d: a bullet needs categories", mi)
	}
	b := Bullet{Name: name, X: cats, Y: y, Ranges: m.ranges(), Class: m.Class}
	if m.Target != nil {
		var ts []*float64
		if err := decodeRaw(m.Target, &ts); err != nil {
			return Bullet{}, fmt.Errorf("mark %d: target: %w", mi, err)
		}
		b.Target = numbers(ts)
	}
	return b, nil
}

// gauge maps a fixture's gauge mark (spec/conformance README), which has no
// x and no y.
func (m *confMark) gauge(mi int, name string) (Gauge, error) {
	if m.Y != nil || m.X.Times != nil || m.X.Floats != nil || m.X.Categories != nil {
		return Gauge{}, fmt.Errorf("mark %d: a gauge has a value, not x and y", mi)
	}
	g := Gauge{Name: name, Value: numbers([]*float64{m.Value})[0], Min: m.Min, Max: m.Max, Ranges: m.ranges(), Target: math.NaN(), Class: m.Class}
	if m.Target != nil {
		if err := decodeRaw(m.Target, &g.Target); err != nil {
			return Gauge{}, fmt.Errorf("mark %d: target: %w", mi, err)
		}
	}
	return g, nil
}

// radar maps a fixture's radar mark (spec/conformance README): name, x
// (categories), y and fill.
func (m *confMark) radar(mi int, name string, y []float64) (Radar, error) {
	if m.X.Categories == nil || m.Labels != nil || m.Class != "" || m.Figures != nil || m.Over {
		return Radar{}, fmt.Errorf("mark %d: a radar has only name, x (categories), y and fill", mi)
	}
	return Radar{Name: name, X: m.X.Categories, Y: y, Fill: m.Fill}, nil
}

// units maps a fixture's units mark (spec/conformance README): name, x
// (categories), y, per and icon.
func (m *confMark) units(mi int, name string, y []float64) (Units, error) {
	icon, ok := map[string]Icon{"": IconDot, "dot": IconDot, "square": IconSquare, "person": IconPerson}[m.Icon]
	if !ok {
		return Units{}, fmt.Errorf("mark %d: icon %q is not dot, square or person", mi, m.Icon)
	}
	if m.X.Categories == nil || m.Labels != nil || m.Class != "" {
		return Units{}, fmt.Errorf("mark %d: a units mark has only name, x (categories), y, per and icon", mi)
	}
	return Units{Name: name, X: m.X.Categories, Y: y, Per: m.Per, Icon: icon}, nil
}

// heatmap maps a fixture's heatmap mark (spec/conformance README): name, x
// and rows (categories), y, and optional thresholds and showValues.
func (m *confMark) heatmap(mi int, name string, y []float64) (Heatmap, error) {
	if m.Rows == nil || m.Rows.Categories == nil || m.X.Categories == nil || m.Labels != nil || m.Class != "" ||
		m.Values != nil || m.Headings != nil || m.Texts != nil || m.Cols != 0 {
		return Heatmap{}, fmt.Errorf("mark %d: a heatmap has only name, x and rows (categories), y, thresholds and showValues", mi)
	}
	return Heatmap{
		Name: name, X: m.X.Categories, Rows: m.Rows.Categories, Y: y, Thresholds: m.Thresholds, ShowValues: m.ShowValues,
	}, nil
}

// bins maps a fixture's bins mark (spec/conformance README): name, edges
// (floats or times), y and class.
func (m *confMark) bins(mi int, name string, y []float64) (Bins, error) {
	if m.cellsFields() || m.Labels != nil || m.Totals != nil || m.Samples != nil || m.Stats != nil || m.MinMax ||
		m.Open != nil || m.High != nil || m.Low != nil || m.Close != nil || m.Size != nil || m.ValueTexts != nil || m.OmitMissing ||
		m.Figures != nil || m.Fill || m.Over || m.X.Times != nil || m.X.Floats != nil || m.X.Categories != nil {
		return Bins{}, fmt.Errorf("mark %d: a bins mark has only name, edges, y and class", mi)
	}
	if m.Edges == nil || m.Edges.Categories != nil {
		return Bins{}, fmt.Errorf("mark %d: a bins mark needs edges, floats or times", mi)
	}
	e, err := m.Edges.values()
	if err != nil {
		return Bins{}, err
	}
	return Bins{Name: name, Edges: e, Y: y, Class: m.Class}, nil
}

// cellsFields reports whether any of a cells mark's own keys is set.
func (m *confMark) cellsFields() bool {
	return m.X0 != nil || m.Y0 != nil || m.CellSize != 0 || m.Cols != 0 || m.Values != nil ||
		m.Thresholds != nil || m.Headings != nil || m.Texts != nil
}

// cells maps a fixture's cells mark (spec/conformance README): name,
// x0, y0, cellSize, cols, values, thresholds, and optional headings, texts
// and class.
func (m *confMark) cells(mi int, name string) (Cells, error) {
	if m.Y != nil || m.Labels != nil || m.Totals != nil || m.Samples != nil || m.Stats != nil || m.MinMax ||
		m.Open != nil || m.High != nil || m.Low != nil || m.Close != nil || m.Size != nil || m.Figures != nil || m.Fill || m.Over ||
		m.X.Times != nil || m.X.Floats != nil || m.X.Categories != nil {
		return Cells{}, fmt.Errorf("mark %d: a cells mark has only name, x0, y0, cellSize, cols, values, thresholds, headings, texts and class", mi)
	}
	if m.X0 == nil || m.Y0 == nil {
		return Cells{}, fmt.Errorf("mark %d: a cells mark needs x0 and y0", mi)
	}
	return Cells{
		Name: name, X0: *m.X0, Y0: *m.Y0, Size: m.CellSize, Cols: m.Cols, Values: numbers(m.Values),
		Thresholds: m.Thresholds, Headings: m.Headings, Texts: m.Texts, Class: m.Class,
	}, nil
}

// shape maps a fixture's shape mark (spec/conformance README): figures,
// fill, over, class and at most one label, the description's sentence.
func (m *confMark) shape(mi int) (Shape, error) {
	if m.cellsFields() || m.Y != nil || m.Name != nil || m.Totals != nil || m.Samples != nil || m.Stats != nil || m.MinMax ||
		m.Open != nil || m.High != nil || m.Low != nil || m.Close != nil || m.Size != nil ||
		m.X.Times != nil || m.X.Floats != nil || m.X.Categories != nil || m.From != nil || m.To != nil || len(m.Labels) > 1 {
		return Shape{}, fmt.Errorf("mark %d: a shape has only figures, fill, over, class and at most one label", mi)
	}
	s := Shape{Fill: m.Fill, Over: m.Over, Class: m.Class}
	if len(m.Labels) == 1 {
		s.Label = m.Labels[0]
	}
	for i, f := range m.Figures {
		if len(f) != 1 {
			return s, fmt.Errorf("mark %d: figures[%d] has %d keys, want one", mi, i, len(f))
		}
		for kind, raw := range f {
			v := numbers(raw)
			want := map[string]int{"line": 4, "circle": 3, "arc": 5, "rect": 5}[kind]
			if want == 0 || len(v) != want {
				return s, fmt.Errorf("mark %d: figures[%d]: %q with %d numbers", mi, i, kind, len(v))
			}
			switch kind {
			case "line":
				s.Figures = append(s.Figures, ShapeLine(v[0], v[1], v[2], v[3]))
			case "circle":
				s.Figures = append(s.Figures, ShapeCircle(v[0], v[1], v[2]))
			case "arc":
				s.Figures = append(s.Figures, ShapeArc(v[0], v[1], v[2], v[3], v[4]))
			default:
				s.Figures = append(s.Figures, ShapeRect(v[0], v[1], v[2], v[3], v[4]))
			}
		}
	}
	return s, nil
}

// numbers maps a fixture's numbers to floats, null to NaN.
func numbers(vs []*float64) []float64 {
	out := make([]float64, len(vs))
	for i, v := range vs {
		out[i] = math.NaN()
		if v != nil {
			out[i] = *v
		}
	}
	return out
}

// box maps a fixture's box mark: samples (arrays of numbers, null for a
// missing one) or stats ([low, q1, median, q3, high] per category, null
// for a missing summary or value).
func (m *confMark) box(mi int, name string, cats Categories) (Box, error) {
	b := Box{Name: name, X: cats, MinMax: m.MinMax, Class: m.Class}
	if m.Y != nil {
		return b, fmt.Errorf("mark %d: a box has samples or stats, not y", mi)
	}
	if m.Samples != nil {
		b.Samples = make([][]float64, len(m.Samples))
		for i, s := range m.Samples {
			b.Samples[i] = numbers(s)
		}
	}
	if m.Stats != nil {
		b.Stats = make([]BoxStats, len(m.Stats))
		for i, s := range m.Stats {
			v := numbers(s)
			switch len(v) {
			case 0: // null: a missing summary
				v = []float64{math.NaN(), math.NaN(), math.NaN(), math.NaN(), math.NaN()}
			case 5:
			default:
				return b, fmt.Errorf("mark %d: stats[%d] has %d numbers, want 5", mi, i, len(v))
			}
			b.Stats[i] = BoxStats{v[0], v[1], v[2], v[3], v[4]}
		}
	}
	return b, nil
}

// annotation maps a fixture's rulex, spanx or spany mark (spec/conformance
// README): rulex's x and spanx's from and to are x values like a mark's
// x; spany's from and to are numbers and its labels hold at most one
// entry, its Label. labels and class are optional.
func (m *confMark) annotation(mi int) (Mark, error) {
	if m.cellsFields() || m.Y != nil || m.Name != nil || m.Totals != nil || m.Samples != nil || m.Stats != nil || m.MinMax ||
		m.Open != nil || m.High != nil || m.Low != nil || m.Close != nil || m.Figures != nil || m.Fill || m.Over {
		return nil, fmt.Errorf("mark %d: a %s has only x, from, to, labels and class", mi, m.Type)
	}
	x, err := m.X.values()
	if err != nil {
		return nil, err
	}
	switch m.Type {
	case "rulex":
		if x == nil {
			return nil, fmt.Errorf("mark %d: a rulex needs x", mi)
		}
		return RuleX{X: x, Labels: m.Labels, Class: m.Class}, nil
	case "spanx":
		if x != nil || m.From == nil || m.To == nil {
			return nil, fmt.Errorf("mark %d: a spanx has from and to, not x", mi)
		}
		var from, to confX
		if err := decodeRaw(m.From, &from); err != nil {
			return nil, fmt.Errorf("mark %d: from: %w", mi, err)
		}
		if err := decodeRaw(m.To, &to); err != nil {
			return nil, fmt.Errorf("mark %d: to: %w", mi, err)
		}
		fv, err := from.values()
		if err != nil {
			return nil, err
		}
		tv, err := to.values()
		if err != nil {
			return nil, err
		}
		return SpanX{From: fv, To: tv, Labels: m.Labels, Class: m.Class}, nil
	default: // spany
		if x != nil || m.From == nil || m.To == nil || len(m.Labels) > 1 {
			return nil, fmt.Errorf("mark %d: a spany has numbers from and to and at most one label, not x", mi)
		}
		var from, to float64
		if err := decodeRaw(m.From, &from); err != nil {
			return nil, fmt.Errorf("mark %d: from: %w", mi, err)
		}
		if err := decodeRaw(m.To, &to); err != nil {
			return nil, fmt.Errorf("mark %d: to: %w", mi, err)
		}
		sy := SpanY{From: from, To: to, Class: m.Class}
		if len(m.Labels) == 1 {
			sy.Label = m.Labels[0]
		}
		return sy, nil
	}
}

// chart maps the fixture's chart to a Chart.
func (in *confChart) chart() (*Chart, error) {
	c := &Chart{ID: in.ID, Title: in.Title, Width: in.Width, Height: in.Height, Animate: in.Animate, KeyOrder: in.KeyOrder, Horizontal: in.Horizontal}
	c.Y.Label, c.Y.Unit = in.Y.Label, in.Y.Unit
	c.X.Log, c.Y.Log = in.X.Log, in.Y.Log
	b := in.Bubble
	c.Bubble = BubbleScale{Max: b.Max, Radius: b.Radius, Label: b.Label, Unit: b.Unit}
	parseTime := func(s string) (time.Time, error) { return time.Parse(time.RFC3339Nano, s) }
	if d := in.X.TimeDomain; d != nil {
		if len(d) != 2 {
			return nil, fmt.Errorf("x.timeDomain needs two times")
		}
		for i, s := range d {
			t, err := parseTime(s)
			if err != nil {
				return nil, err
			}
			c.X.TimeDomain[i] = t
		}
	}
	for name, src := range map[string][]float64{"x.domain": in.X.Domain, "y.domain": in.Y.Domain} {
		if src != nil && len(src) != 2 {
			return nil, fmt.Errorf("%s needs two numbers", name)
		}
	}
	if in.X.Domain != nil {
		c.X.Domain = [2]float64{in.X.Domain[0], in.X.Domain[1]}
	}
	if in.Y.Domain != nil {
		c.Y.Domain = [2]float64{in.Y.Domain[0], in.Y.Domain[1]}
	}
	for mi := range in.Marks {
		m := &in.Marks[mi]
		y := make([]float64, len(m.Y))
		for i, v := range m.Y {
			y[i] = math.NaN()
			if v != nil {
				y[i] = *v
			}
		}
		name := ""
		if m.Name != nil {
			name = *m.Name
		}
		if (m.From != nil || m.To != nil) && m.Type != "spanx" && m.Type != "spany" {
			return nil, fmt.Errorf("mark %d: from and to belong to a spanx or spany, not a %s", mi, m.Type)
		}
		if m.Above && m.Type != "dot" {
			return nil, fmt.Errorf("mark %d: above belongs to a dot, not a %s", mi, m.Type)
		}
		if m.Classes != nil && m.Type != "dot" {
			return nil, fmt.Errorf("mark %d: classes belong to a dot, not a %s", mi, m.Type)
		}
		if m.Symbol != "" && m.Type != "dot" && m.Type != "dumbbell" || m.Symbols != nil && m.Type != "dot" {
			return nil, fmt.Errorf("mark %d: symbol belongs to a dot or a dumbbell and symbols to a dot, not to a %s", mi, m.Type)
		}
		if m.Keys != nil && m.Type != "dot" && m.Type != "bar" && m.Type != "waterfall" {
			return nil, fmt.Errorf("mark %d: keys belong to a dot, a bar or a waterfall, not a %s", mi, m.Type)
		}
		if m.Classes != nil && len(m.Classes) != len(m.Y) || m.Keys != nil && len(m.Keys) != len(m.Y) {
			return nil, fmt.Errorf("mark %d: %d classes and %d keys for %d points", mi, len(m.Classes), len(m.Keys), len(m.Y))
		}
		if m.Edges != nil && m.Type != "bins" {
			return nil, fmt.Errorf("mark %d: edges belong to a bins mark, not a %s", mi, m.Type)
		}
		switch m.Type {
		case "rulex", "spanx", "spany":
			a, err := m.annotation(mi)
			if err != nil {
				return nil, err
			}
			c.Marks = append(c.Marks, a)
			continue
		case "shape":
			s, err := m.shape(mi)
			if err != nil {
				return nil, err
			}
			c.Marks = append(c.Marks, s)
			continue
		case "cells":
			cl, err := m.cells(mi, name)
			if err != nil {
				return nil, err
			}
			c.Marks = append(c.Marks, cl)
			continue
		case "bins":
			b, err := m.bins(mi, name, y)
			if err != nil {
				return nil, err
			}
			c.Marks = append(c.Marks, b)
			continue
		case "heatmap":
			h, err := m.heatmap(mi, name, y)
			if err != nil {
				return nil, err
			}
			c.Marks = append(c.Marks, h)
			continue
		case "radar":
			r, err := m.radar(mi, name, y)
			if err != nil {
				return nil, err
			}
			c.Marks = append(c.Marks, r)
			continue
		case "units":
			u, err := m.units(mi, name, y)
			if err != nil {
				return nil, err
			}
			c.Marks = append(c.Marks, u)
			continue
		}
		if m.Per != 0 || m.Icon != "" {
			return nil, fmt.Errorf("mark %d: per and icon belong to a units mark, not a %s", mi, m.Type)
		}
		if m.Rows != nil || m.ShowValues {
			return nil, fmt.Errorf("mark %d: rows and showValues belong to a heatmap, not a %s", mi, m.Type)
		}
		if m.Figures != nil || m.Fill || m.Over {
			return nil, fmt.Errorf("mark %d: figures and over belong to a shape, and fill to a shape or a radar, not a %s", mi, m.Type)
		}
		if m.cellsFields() {
			return nil, fmt.Errorf("mark %d: x0, y0, cellSize, cols, values, thresholds, headings and texts belong to a cells mark, not a %s", mi, m.Type)
		}
		if (m.Target != nil || m.Ranges != nil) && m.Type != "bullet" && m.Type != "gauge" {
			return nil, fmt.Errorf("mark %d: target and ranges belong to a bullet or a gauge, not a %s", mi, m.Type)
		}
		if (m.Value != nil || m.Min != 0 || m.Max != 0) && m.Type != "gauge" {
			return nil, fmt.Errorf("mark %d: value, min and max belong to a gauge, not a %s", mi, m.Type)
		}
		if m.Type == "gauge" {
			g, err := m.gauge(mi, name)
			if err != nil {
				return nil, err
			}
			c.Marks = append(c.Marks, g)
			continue
		}
		x, err := m.X.values()
		if err != nil {
			return nil, err
		}
		if x == nil {
			return nil, fmt.Errorf("mark %d has no x values", mi)
		}
		if m.Totals != nil && m.Type != "waterfall" {
			return nil, fmt.Errorf("mark %d: totals belong to a waterfall, not a %s", mi, m.Type)
		}
		if (m.Samples != nil || m.Stats != nil || m.MinMax) && m.Type != "box" {
			return nil, fmt.Errorf("mark %d: samples, stats and minMax belong to a box, not a %s", mi, m.Type)
		}
		if (m.Open != nil || m.High != nil || m.Low != nil || m.Close != nil) && m.Type != "candle" {
			return nil, fmt.Errorf("mark %d: open, high, low and close belong to a candle, not a %s", mi, m.Type)
		}
		if (m.Size != nil || m.ValueTexts != nil || m.OmitMissing) && m.Type != "dot" {
			return nil, fmt.Errorf("mark %d: size, valueTexts and omitMissing belong to a dot, not a %s", mi, m.Type)
		}
		if (m.Hole != 0 || m.Other != "" || m.Slots != nil || m.NoLabels) && m.Type != "pie" {
			return nil, fmt.Errorf("mark %d: hole, other, slots and noLabels belong to a pie, not a %s", mi, m.Type)
		}
		if (m.Points || m.EndLabels) && m.Type != "line" {
			return nil, fmt.Errorf("mark %d: points and endLabels belong to a line, not a %s", mi, m.Type)
		}
		if m.Neutral && m.Type != "diverging" {
			return nil, fmt.Errorf("mark %d: neutral belongs to a diverging level, not a %s", mi, m.Type)
		}
		if m.ValueTexts != nil && len(m.ValueTexts) != len(m.Y) {
			return nil, fmt.Errorf("mark %d: %d valueTexts for %d points", mi, len(m.ValueTexts), len(m.Y))
		}
		switch m.Type {
		case "line":
			c.Marks = append(c.Marks, Line{Name: name, X: x, Y: y, Class: m.Class, Points: m.Points, EndLabels: m.EndLabels})
		case "area":
			c.Marks = append(c.Marks, Area{Name: name, X: x, Y: y, Class: m.Class})
		case "dot":
			d := Dot{
				Name: name, X: x, Y: y, Labels: m.Labels, Class: m.Class, OmitMissing: m.OmitMissing, Above: m.Above,
				Classes: m.Classes, Keys: m.Keys, Symbol: m.Symbol, Symbols: m.Symbols,
			}
			if m.Size != nil {
				d.Size = numbers(m.Size)
			}
			if texts := m.ValueTexts; texts != nil {
				d.ValueFormat = func(i int, _ float64) string { return texts[i] }
			}
			c.Marks = append(c.Marks, d)
		case "bar":
			cats, ok := x.(Categories)
			if !ok {
				return nil, fmt.Errorf("mark %d: bars need categories", mi)
			}
			c.Marks = append(c.Marks, Bar{Name: name, X: cats, Y: y, Class: m.Class, Keys: m.Keys})
		case "waterfall":
			cats, ok := x.(Categories)
			if !ok {
				return nil, fmt.Errorf("mark %d: a waterfall needs categories", mi)
			}
			c.Marks = append(c.Marks, Waterfall{Name: name, X: cats, Y: y, Totals: m.Totals, Class: m.Class, Keys: m.Keys})
		case "pie":
			cats, ok := x.(Categories)
			if !ok {
				return nil, fmt.Errorf("mark %d: a pie needs categories", mi)
			}
			c.Marks = append(c.Marks, Pie{
				Name: name, X: cats, Y: y, Slots: m.Slots, Other: m.Other, Hole: m.Hole, NoLabels: m.NoLabels, Class: m.Class,
			})
		case "funnel":
			cats, ok := x.(Categories)
			if !ok {
				return nil, fmt.Errorf("mark %d: a funnel needs categories", mi)
			}
			if m.Labels != nil {
				return nil, fmt.Errorf("mark %d: a funnel has only name, x, y and class", mi)
			}
			c.Marks = append(c.Marks, Funnel{Name: name, X: cats, Y: y, Class: m.Class})
		case "treemap":
			cats, ok := x.(Categories)
			if !ok {
				return nil, fmt.Errorf("mark %d: a treemap needs categories", mi)
			}
			c.Marks = append(c.Marks, Treemap{Name: name, X: cats, Y: y, Class: m.Class})
		case "dumbbell", "diverging":
			cats, ok := x.(Categories)
			if !ok {
				return nil, fmt.Errorf("mark %d: a %s mark needs categories", mi, m.Type)
			}
			if m.Labels != nil || m.Keys != nil {
				return nil, fmt.Errorf("mark %d: a %s mark has no labels and no keys", mi, m.Type)
			}
			if m.Type == "dumbbell" {
				c.Marks = append(c.Marks, Dumbbell{Name: name, X: cats, Y: y, Symbol: m.Symbol, Class: m.Class})
			} else {
				c.Marks = append(c.Marks, Diverging{Name: name, X: cats, Y: y, Neutral: m.Neutral, Class: m.Class})
			}
		case "bullet":
			b, err := m.bullet(mi, name, x, y)
			if err != nil {
				return nil, err
			}
			c.Marks = append(c.Marks, b)
		case "box":
			cats, ok := x.(Categories)
			if !ok {
				return nil, fmt.Errorf("mark %d: a box needs categories", mi)
			}
			b, err := m.box(mi, name, cats)
			if err != nil {
				return nil, err
			}
			c.Marks = append(c.Marks, b)
		case "candle":
			if m.Y != nil {
				return nil, fmt.Errorf("mark %d: a candle has open, high, low and close, not y", mi)
			}
			c.Marks = append(c.Marks, Candle{
				Name: name, X: x, Class: m.Class,
				Open: numbers(m.Open), High: numbers(m.High), Low: numbers(m.Low), Close: numbers(m.Close),
			})
		default:
			return nil, fmt.Errorf("mark %d: unknown type %q", mi, m.Type)
		}
	}
	return c, nil
}

// confChecks is a fixture's checks.json (the client part is not read
// here).
type confChecks struct {
	Fixture   string            `json:"fixture"`
	Level     int               `json:"level"`
	Input     string            `json:"input"`
	Reference map[string]string `json:"reference"`
	Forbid    struct {
		Elements     []string `json:"elements"`
		Attrs        []string `json:"attrs"`
		AttrPrefixes []string `json:"attrPrefixes"`
		Where        []struct {
			Sel      string   `json:"sel"`
			Attrs    []string `json:"attrs"`
			Elements []string `json:"elements"`
			Deep     bool     `json:"deep"`
		} `json:"where"`
	} `json:"forbid"`
	Raw struct {
		Absent []string `json:"absent"`
	} `json:"raw"`
	TipsRaw struct {
		Absent []string `json:"absent"`
	} `json:"tipsRaw"`
	Server []confAssert `json:"server"`
	Unique []struct {
		Sel  string `json:"sel"`
		Attr string `json:"attr"`
		In   string `json:"in"`
	} `json:"unique"`
	Stable []struct {
		Sel  string `json:"sel"`
		Attr string `json:"attr"`
	} `json:"stable"`
	Same []confSame `json:"same"`
}

// confSame is an attribute with one value over every match in every
// document of a chart: what panels on shared axes agree on.
type confSame struct {
	Sel    string `json:"sel"`
	Attr   string `json:"attr"`
	Should bool   `json:"should"`
}

// check returns what is wrong: fewer than two charts with a match, a match
// without the attribute, or two values. A chart without a match is passed
// over, as a panel may lack a series.
func (s confSame) check(docs []confDoc) []string {
	var errs []string
	var first *string
	var in string
	charts := 0
	for _, d := range docs {
		if !d.chart {
			continue
		}
		matches := query(d.root, s.Sel)
		if len(matches) > 0 {
			charts++
		}
		for _, n := range matches {
			v, ok := n.attr(s.Attr)
			switch {
			case !ok:
				errs = append(errs, fmt.Sprintf("%s has no %s", d.name, s.Attr))
			case first == nil:
				first, in = &v, d.name
			case v != *first:
				errs = append(errs, fmt.Sprintf("%s has %q, %s has %q", in, *first, d.name, v))
			}
		}
	}
	if charts < 2 {
		errs = append(errs, fmt.Sprintf("%d documents have a match, want at least 2", charts))
	}
	return errs
}

type confAssert struct {
	Sel     string            `json:"sel"`
	In      string            `json:"in"`
	Frame   string            `json:"frame"`
	Count   *int              `json:"count"`
	Classes []string          `json:"classes"`
	Attrs   map[string]string `json:"attrs"`
	Match   map[string]string `json:"match"`
	Text    *string           `json:"text"`
	Tips    *struct {
		Mode  *string   `json:"mode"`
		Count *int      `json:"count"`
		K     *[]string `json:"k"`
		Names *[]string `json:"names"`
		Slots *[][2]any `json:"slots"`
		// Entries is every row's entries, in order, as [name, value],
		// a null value matching any.
		Entries *[][][2]any `json:"entries"`
		// KY is every row's second key "ky", in order, null for a row
		// without one.
		KY *[]*string `json:"ky"`
		// Cols is the payload's number of columns (spec §3.5), which
		// must be present and equal.
		Cols *int `json:"cols"`
		// P is every row's point key "p", in order, null for a row
		// without one.
		P *[]*string `json:"p"`
		// Ko is the payload's keyboard order "ko" (spec §3.5), which
		// must be present and equal.
		Ko *string `json:"ko"`
		// EntryKeys is every row's entries' point keys (their 4th
		// elements, spec §3.5), in order, null for an entry without one.
		EntryKeys *[][]*string `json:"entryKeys"`
	} `json:"tips"`
	Should bool   `json:"should"`
	Note   string `json:"note"`
}

// confDoc is one reference document: a chart (or a slide frame) or a
// table.
type confDoc struct {
	name  string // "chart", "table" or a frame name
	chart bool
	raw   []byte
	root  *xnode
}

func TestConformance(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(conformanceDir, "*", "checks.json"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no fixtures in %s: %v", conformanceDir, err)
	}
	for _, path := range dirs {
		dir := filepath.Dir(path)
		t.Run(filepath.Base(dir), func(t *testing.T) { runFixture(t, dir) })
	}
}

func decodeStrict(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func runFixture(t *testing.T, dir string) {
	t.Helper()
	var checks confChecks
	b, err := os.ReadFile(filepath.Join(dir, "checks.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &checks); err != nil {
		t.Fatal(err)
	}
	var in confInput
	if err := decodeStrict(filepath.Join(dir, checks.Input), &in); err != nil {
		t.Fatalf("%s: %v", checks.Input, err)
	}
	if in.Spec != 1 {
		t.Fatalf("input is for spec %d", in.Spec)
	}

	// Render every reference document.
	rendered := map[string][]byte{}
	charts := map[string]*Chart{}
	switch {
	case in.Frames != nil:
		for name, fc := range in.Frames {
			c, err := fc.chart()
			if err != nil {
				t.Fatalf("frame %s: %v", name, err)
			}
			charts[name] = c
		}
	case in.Panels != nil:
		if charts, err = in.panels(); err != nil {
			t.Fatal(err)
		}
	default:
		c, err := in.Chart.chart()
		if err != nil {
			t.Fatal(err)
		}
		charts["chart"] = c
	}
	for name, c := range charts {
		out, err := c.Render()
		if err != nil {
			t.Fatalf("%s: Render: %v", name, err)
		}
		rendered[name] = out
		if in.Table && in.Frames == nil {
			table, err := c.Table()
			if err != nil {
				t.Fatalf("Table: %v", err)
			}
			rendered[tableOf(name)] = []byte(table)
		}
	}

	// Compare with (or rewrite) the reference files.
	names := sortedKeys(checks.Reference)
	if len(names) != len(rendered) {
		t.Errorf("references %v, but the input renders %d documents", names, len(rendered))
	}
	var docs []confDoc
	for _, name := range names {
		file := filepath.Join(dir, checks.Reference[name])
		got, ok := rendered[name]
		if !ok {
			t.Errorf("reference %s: the input renders no such document", name)
			continue
		}
		if *update {
			if err := os.WriteFile(file, got, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs from the reference file %s at byte %d; run go test . -run Conformance -update and review the diff\n%s",
				name, file, firstDiff(got, want), diffContext(got, want))
		}
		root, err := parseDOM(want)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		docs = append(docs, confDoc{name: name, chart: !tableDoc(name), raw: want, root: root})
	}
	byName := map[string]confDoc{}
	for _, d := range docs {
		byName[d.name] = d
	}

	// The universal MUSTs of the spec, on each chart with its table.
	for _, d := range docs {
		if !d.chart {
			continue
		}
		assertSpec(t, d.name, d.raw, byName[tableOf(d.name)].raw)
	}

	checkForbid(t, checks, docs)
	for i := range checks.Server {
		a := &checks.Server[i]
		name := fmt.Sprintf("server[%d] %s", i, a.Sel)
		if a.Should {
			name += " (should)"
		}
		doc := "chart"
		if a.Frame != "" {
			doc = a.Frame
		}
		if a.In == "table" {
			doc = tableOf(doc)
		}
		d, ok := byName[doc]
		if !ok {
			t.Errorf("%s: no document %q", name, doc)
			continue
		}
		for _, e := range checkAssert(a, d.root) {
			t.Errorf("%s in %s: %s", name, doc, e)
		}
	}
	for _, u := range checks.Unique {
		in := u.In
		if in == "" {
			in = "chart"
		}
		for _, d := range docs {
			if d.name != in && (in != "chart" || !d.chart) {
				continue
			}
			seen := map[string]bool{}
			for _, n := range query(d.root, u.Sel) {
				v := n.get(u.Attr)
				if seen[v] {
					t.Errorf("unique %s %s in %s: %q repeats", u.Sel, u.Attr, d.name, v)
				}
				seen[v] = true
			}
		}
	}
	for _, s := range checks.Stable {
		var first []string
		for i, d := range docs {
			var vals []string
			for _, n := range query(d.root, s.Sel) {
				vals = append(vals, n.get(s.Attr))
			}
			if i == 0 {
				first = vals
			} else if !slices.Equal(vals, first) {
				t.Errorf("stable %s %s: %s has %q, %s has %q", s.Sel, s.Attr, docs[0].name, first, d.name, vals)
			}
		}
	}
	for _, s := range checks.Same {
		for _, e := range s.check(docs) {
			t.Errorf("same %s %s: %s", s.Sel, s.Attr, e)
		}
	}
}

// TestConformanceSame: what the "same" assertion accepts and refuses. The
// cases are those of spec/hpcheck/test_hpcheck.py.
func TestConformanceSame(t *testing.T) {
	doc := func(name, body string) confDoc {
		root, err := parseDOM([]byte(`<svg xmlns="http://www.w3.org/2000/svg">` + body + `</svg>`))
		if err != nil {
			t.Fatal(err)
		}
		return confDoc{name: name, chart: !tableDoc(name), root: root}
	}
	s := confSame{Sel: "g.s", Attr: "id"}
	a, b := `<g class="s" id="a"/>`, `<g class="s" id="b"/>`
	for name, c := range map[string]struct {
		docs []confDoc
		want string // "" when it holds
	}{
		"same":             {[]confDoc{doc("panel-1", a), doc("panel-2", a)}, ""},
		"one without":      {[]confDoc{doc("panel-1", a), doc("panel-2", ""), doc("panel-3", a)}, ""},
		"a table differs":  {[]confDoc{doc("panel-1", a), doc("panel-1-table", b), doc("panel-2", a)}, ""},
		"different":        {[]confDoc{doc("panel-1", a), doc("panel-2", a), doc("panel-3", b)}, `panel-1 has "a", panel-3 has "b"`},
		"different in one": {[]confDoc{doc("panel-1", a+b), doc("panel-2", a)}, `panel-1 has "a", panel-1 has "b"`},
		"only one":         {[]confDoc{doc("panel-1", a), doc("panel-2", "")}, "1 documents have a match"},
		"none":             {[]confDoc{doc("panel-1", ""), doc("panel-2", "")}, "0 documents have a match"},
		"no attribute":     {[]confDoc{doc("panel-1", a), doc("panel-2", `<g class="s"/>`)}, "panel-2 has no id"},
	} {
		got := strings.Join(s.check(c.docs), "; ")
		if (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

// checkForbid runs forbid, raw.absent and tipsRaw.absent on every
// document.
func checkForbid(t *testing.T, checks confChecks, docs []confDoc) {
	t.Helper()
	f := checks.Forbid
	for _, d := range docs {
		d.root.walk(func(n *xnode) {
			if slices.Contains(f.Elements, n.name) {
				t.Errorf("forbid: %s holds <%s> at %s", d.name, n.name, n.path())
			}
			for _, a := range n.attrs {
				name := a.Name.Local
				if slices.Contains(f.Attrs, name) {
					t.Errorf("forbid: %s carries %s", n.path(), name)
				}
				for _, p := range f.AttrPrefixes {
					if strings.HasPrefix(name, p) {
						t.Errorf("forbid: %s carries %s (prefix %s)", n.path(), name, p)
					}
				}
			}
		})
		for _, w := range f.Where {
			for _, g := range query(d.root, w.Sel) {
				targets := []*xnode{g}
				if w.Deep {
					targets = append(targets, g.descendants()...)
				}
				for _, n := range targets {
					for _, a := range w.Attrs {
						if _, ok := n.attr(a); ok {
							t.Errorf("forbid.where %s: %s carries %s", w.Sel, n.path(), a)
						}
					}
				}
				for _, n := range g.descendants() {
					if slices.Contains(w.Elements, n.name) {
						t.Errorf("forbid.where %s: holds <%s> at %s", w.Sel, n.name, n.path())
					}
				}
			}
		}
		for _, s := range checks.Raw.Absent {
			if bytes.Contains(d.raw, []byte(s)) {
				t.Errorf("raw: %s holds %q", d.name, s)
			}
		}
		if d.chart {
			for _, m := range query(d.root, "metadata.hp-tips") {
				// The raw text: between the start tag and </metadata>.
				start := bytes.Index(d.raw, []byte(`<metadata class="hp-tips">`))
				end := bytes.Index(d.raw, []byte("</metadata>"))
				if start < 0 || end < start {
					t.Errorf("tipsRaw: cannot find the metadata text of %s", m.path())
					continue
				}
				text := d.raw[start+len(`<metadata class="hp-tips">`) : end]
				for _, s := range checks.TipsRaw.Absent {
					if bytes.Contains(text, []byte(s)) {
						t.Errorf("tipsRaw: %s's metadata holds %q", d.name, s)
					}
				}
			}
		}
	}
}

// checkAssert runs one server assertion and returns its failures.
func checkAssert(a *confAssert, root *xnode) []string {
	sel, err := parseSelector(a.Sel)
	if err != nil {
		return []string{err.Error()}
	}
	matches := selectAll(root, sel)
	var errs []string
	fail := func(format string, args ...any) { errs = append(errs, fmt.Sprintf(format, args...)) }
	if a.Count != nil {
		if len(matches) != *a.Count {
			fail("%d matches, want %d", len(matches), *a.Count)
		}
	} else if len(matches) == 0 {
		fail("no match")
	}
	for _, n := range matches {
		for _, c := range a.Classes {
			if !n.hasClass(c) {
				fail("%s lacks class %s", n.path(), c)
			}
		}
		for _, k := range sortedKeys(a.Attrs) {
			if v, ok := n.attr(k); !ok || v != a.Attrs[k] {
				fail("%s: %s = %q, want %q", n.path(), k, v, a.Attrs[k])
			}
		}
		for _, k := range sortedKeys(a.Match) {
			re, err := regexp.Compile(a.Match[k])
			if err != nil {
				fail("bad pattern %q: %v", a.Match[k], err)
				continue
			}
			if v, ok := n.attr(k); !ok || !re.MatchString(v) {
				fail("%s: %s = %q does not match %s", n.path(), k, v, a.Match[k])
			}
		}
		if a.Text != nil && n.text() != *a.Text {
			fail("%s: text %q, want %q", n.path(), n.text(), *a.Text)
		}
		if a.Tips != nil {
			errs = append(errs, checkTipsAssert(a, n)...)
		}
	}
	return errs
}

// TestTipsEntriesAssertion checks the fixtures' tips "entries" assertion
// (markers-time) on the reference and on wrong wants and wrong charts, as
// hpcheck's test_tips_entries_assertion and the Node example's
// render.test.mjs do: every row's entries as [name, value], a null value
// matching any, each entry [slot, name, value].
func TestTipsEntriesAssertion(t *testing.T) {
	chart := readFile(t, "../spec/conformance/markers-time/chart.svg")
	const want = `[[["Shots",null]],[["Shots",null],["Goals",""]],[["Shots",null]],[["Shots",null],["Goals","PP"]]]`
	check := func(chart []byte, entries string) []string {
		t.Helper()
		root, err := parseDOM(chart)
		if err != nil {
			t.Fatal(err)
		}
		tips := query(root, "metadata.hp-tips")
		if len(tips) != 1 {
			t.Fatalf("%d metadata.hp-tips", len(tips))
		}
		var a confAssert
		if err := json.Unmarshal([]byte(`{"sel":"metadata.hp-tips","tips":{"entries":`+entries+`}}`), &a); err != nil {
			t.Fatal(err)
		}
		return checkTipsAssert(&a, tips[0])
	}
	if errs := check(chart, want); len(errs) > 0 {
		t.Fatalf("reference: %q", errs)
	}
	for _, tt := range []struct {
		name, from, to string // a change to want, or with chart to the chart
		chart          bool
	}{
		{"a value", `["Goals",""]`, `["Goals","–"]`, false},
		{"an entry too many", `[["Shots",null]],[["Shots",null],["Goals",""]]`, `[["Shots",null],["Goals",null]],[["Shots",null],["Goals",""]]`, false},
		{"a name", `["Goals",""]`, `["Goal",""]`, false},
		{"a row too few", `,[["Shots",null],["Goals","PP"]]]`, `]`, false},
		{"a full row with –", `"v":[[1,"Shots","3"]]`, `"v":[[1,"Shots","3"],[2,"Goals","–"]]`, true},
		{"– in place of an empty value", `[2,"Goals",""]`, `[2,"Goals","–"]`, true},
		{"a null value", `[2,"Goals",""]`, `[2,"Goals",null]`, true},
		{"an entry of two", `[1,"Shots","3"]`, `[1,"Shots"]`, true},
	} {
		c, w := chart, want
		if tt.chart {
			if !bytes.Contains(c, []byte(tt.from)) {
				t.Fatalf("%s: no %s in the chart", tt.name, tt.from)
			}
			c = bytes.Replace(c, []byte(tt.from), []byte(tt.to), 1)
		} else {
			if !strings.Contains(w, tt.from) {
				t.Fatalf("%s: no %s in %s", tt.name, tt.from, w)
			}
			w = strings.Replace(w, tt.from, tt.to, 1)
		}
		if errs := check(c, w); !slices.ContainsFunc(errs, func(e string) bool { return strings.HasPrefix(e, "tips entries") }) {
			t.Errorf("%s: %q, want a tips entries failure", tt.name, errs)
		}
	}
}

// TestTipsPAssertion checks the fixtures' tips "p" assertion (every row's
// point key, null for none) against changes to the dot-keys-xy reference
// and to the expectation; hpcheck's test_tips_p_assertion runs the same
// cases.
func TestTipsPAssertion(t *testing.T) {
	chart := readFile(t, "../spec/conformance/dot-keys-xy/chart.svg")
	const want = `["ev-1","ev-2",null,"ev-5","ev-9"]`
	check := func(chart []byte, p string) []string {
		t.Helper()
		root, err := parseDOM(chart)
		if err != nil {
			t.Fatal(err)
		}
		tips := query(root, "metadata.hp-tips")
		if len(tips) != 1 {
			t.Fatalf("%d metadata.hp-tips", len(tips))
		}
		var a confAssert
		if err := json.Unmarshal([]byte(`{"sel":"metadata.hp-tips","tips":{"p":`+p+`}}`), &a); err != nil {
			t.Fatal(err)
		}
		return checkTipsAssert(&a, tips[0])
	}
	if errs := check(chart, want); len(errs) > 0 {
		t.Fatalf("reference: %q", errs)
	}
	for _, tt := range []struct {
		name, from, to string // a change to want, or with chart to the chart
		chart          bool
	}{
		{"a key", `"ev-5"`, `"ev-4"`, false},
		{"a key for the row without one", `null`, `""`, false},
		{"a row too few", `,"ev-9"]`, `]`, false},
		{"a key dropped", `"p":"ev-9",`, ``, true},
		{"an empty key written", `"t":"2","k":"2",`, `"t":"2","k":"2","p":"",`, true},
		{"keys shifted", `"p":"ev-5"`, `"p":"ev-4"`, true},
	} {
		c, w := chart, want
		if tt.chart {
			if !bytes.Contains(c, []byte(tt.from)) {
				t.Fatalf("%s: no %s in the chart", tt.name, tt.from)
			}
			c = bytes.Replace(c, []byte(tt.from), []byte(tt.to), 1)
		} else {
			if !strings.Contains(w, tt.from) {
				t.Fatalf("%s: no %s in %s", tt.name, tt.from, w)
			}
			w = strings.Replace(w, tt.from, tt.to, 1)
		}
		if errs := check(c, w); !slices.ContainsFunc(errs, func(e string) bool { return strings.HasPrefix(e, "tips p") }) {
			t.Errorf("%s: %q, want a tips p failure", tt.name, errs)
		}
	}
}

// TestTipsKYAssertion checks the fixtures' tips "ky" assertion (every row's
// second key, null for none); hpcheck's test_ky_assertion runs the same
// cases.
func TestTipsKYAssertion(t *testing.T) {
	check := func(fixture, ky string) []string {
		root, err := parseDOM(readFile(t, filepath.Join(conformanceDir, fixture, "chart.svg")))
		if err != nil {
			t.Fatal(err)
		}
		var a confAssert
		if err := json.Unmarshal([]byte(`{"tips":{"ky":`+ky+`}}`), &a); err != nil {
			t.Fatal(err)
		}
		return checkTipsAssert(&a, query(root, "metadata.hp-tips")[0])
	}
	for _, tt := range []struct {
		fixture, ky string
		ok          bool
	}{
		{"treemap-el", `["Cloud","Cloud","Cloud","People","People"]`, true},
		{"treemap-el", `["Cloud","Cloud","Cloud","People"]`, false},
		{"treemap-el", `["Cloud","Cloud","Cloud","People","Cloud"]`, false},
		{"treemap-el", `["Cloud","Cloud","Cloud","People",null]`, false},
		{"pie-el", `[null,null,null,null,null]`, true},
	} {
		if errs := check(tt.fixture, tt.ky); (len(errs) == 0) != tt.ok || !tt.ok && !strings.HasPrefix(errs[0], "tips ky ") {
			t.Errorf("%s, %s: %q, want ok %v", tt.fixture, tt.ky, errs, tt.ok)
		}
	}
}

// TestTipsEntryKeysAssertion checks the fixtures' tips "entryKeys"
// assertion (every row's entries' point keys, null for none) against
// changes to the bar-keys-band reference and to the expectation;
// hpcheck's test_tips_entry_keys_assertion runs the same cases.
func TestTipsEntryKeysAssertion(t *testing.T) {
	chart := readFile(t, "../spec/conformance/bar-keys-band/chart.svg")
	const want = `[["n1","s1",null],["n2",null,null],[null,"s3",null]]`
	check := func(chart []byte, ek string) []string {
		t.Helper()
		root, err := parseDOM(chart)
		if err != nil {
			t.Fatal(err)
		}
		tips := query(root, "metadata.hp-tips")
		if len(tips) != 1 {
			t.Fatalf("%d metadata.hp-tips", len(tips))
		}
		var a confAssert
		if err := json.Unmarshal([]byte(`{"sel":"metadata.hp-tips","tips":{"entryKeys":`+ek+`}}`), &a); err != nil {
			t.Fatal(err)
		}
		return checkTipsAssert(&a, tips[0])
	}
	if errs := check(chart, want); len(errs) > 0 {
		t.Fatalf("reference: %q", errs)
	}
	for _, tt := range []struct {
		name, from, to string // a change to want, or with chart to the chart
		chart          bool
	}{
		{"a key", `"s3"`, `"s1"`, false},
		{"a key for an entry without one", `["n2",null,null]`, `["n2","",null]`, false},
		{"an entry too few", `,"s3",null]`, `,"s3"]`, false},
		{"a key dropped", `"3","n1"]`, `"3"]`, true},
		{"a key that is a number", `"3","n1"]`, `"3",1]`, true},
		{"an empty key written", `[3,"West","2"]`, `[3,"West","2",""]`, true},
		{"keys swapped", `"3","n1"],[2,"South","4","s1"]`, `"3","s1"],[2,"South","4","n1"]`, true},
	} {
		c, w := chart, want
		if tt.chart {
			if !bytes.Contains(c, []byte(tt.from)) {
				t.Fatalf("%s: no %s in the chart", tt.name, tt.from)
			}
			c = bytes.Replace(c, []byte(tt.from), []byte(tt.to), 1)
		} else {
			if !strings.Contains(w, tt.from) {
				t.Fatalf("%s: no %s in %s", tt.name, tt.from, w)
			}
			w = strings.Replace(w, tt.from, tt.to, 1)
		}
		if errs := check(c, w); !slices.ContainsFunc(errs, func(e string) bool { return strings.HasPrefix(e, "tips entryKeys") }) {
			t.Errorf("%s: %q, want a tips entryKeys failure", tt.name, errs)
		}
	}
}

func checkTipsAssert(a *confAssert, n *xnode) []string {
	var tips struct {
		Mode string  `json:"mode"`
		Ko   *string `json:"ko"`
		Cols *int    `json:"cols"`
		Rows []struct {
			K  string  `json:"k"`
			KY *string `json:"ky"`
			P  *string `json:"p"`
			V  [][]any `json:"v"`
		} `json:"rows"`
	}
	if err := json.Unmarshal([]byte(n.text()), &tips); err != nil {
		return []string{"tips: " + err.Error()}
	}
	var errs []string
	w := a.Tips
	if w.Mode != nil && tips.Mode != *w.Mode {
		errs = append(errs, fmt.Sprintf("tips mode %q, want %q", tips.Mode, *w.Mode))
	}
	if w.Ko != nil && (tips.Ko == nil || *tips.Ko != *w.Ko) {
		got := "none"
		if tips.Ko != nil {
			got = strconv.Quote(*tips.Ko)
		}
		errs = append(errs, fmt.Sprintf("tips ko %s, want %q", got, *w.Ko))
	}
	if w.Cols != nil && (tips.Cols == nil || *tips.Cols != *w.Cols) {
		errs = append(errs, fmt.Sprintf("tips cols is not %d", *w.Cols))
	}
	if w.Count != nil && len(tips.Rows) != *w.Count {
		errs = append(errs, fmt.Sprintf("tips: %d rows, want %d", len(tips.Rows), *w.Count))
	}
	if w.K != nil {
		keys := []string{}
		for _, r := range tips.Rows {
			keys = append(keys, r.K)
		}
		if !slices.Equal(keys, *w.K) {
			errs = append(errs, fmt.Sprintf("tips k %q, want %q", keys, *w.K))
		}
	}
	// Every row's ky and its p: strings, or none.
	each := func(name string, want *[]*string, of func(i int) *string) {
		if want == nil {
			return
		}
		got := make([]*string, len(tips.Rows))
		for i := range got {
			got[i] = of(i)
		}
		if g, w := derefAll(got), derefAll(*want); !slices.Equal(g, w) {
			errs = append(errs, fmt.Sprintf("tips %s %v, want %v", name, g, w))
		}
	}
	each("ky", w.KY, func(i int) *string { return tips.Rows[i].KY })
	each("p", w.P, func(i int) *string { return tips.Rows[i].P })
	if w.EntryKeys != nil {
		// Each entry's 4th element, compared as JSON: a key that is not a
		// string differs from every expectation.
		got := [][]any{}
		for _, r := range tips.Rows {
			ks := []any{}
			for _, e := range r.V {
				var k any
				if len(e) > 3 {
					k = e[3]
				}
				ks = append(ks, k)
			}
			got = append(got, ks)
		}
		g, gErr := json.Marshal(got)
		wnt, wErr := json.Marshal(*w.EntryKeys)
		switch {
		case gErr != nil || wErr != nil:
			errs = append(errs, fmt.Sprintf("tips entryKeys: %v %v", gErr, wErr))
		case !bytes.Equal(g, wnt):
			errs = append(errs, fmt.Sprintf("tips entryKeys %s, want %s", g, wnt))
		}
	}
	names, slots := []string{}, []string{}
	seenN, seenS := map[string]bool{}, map[string]bool{}
	for _, r := range tips.Rows {
		for _, e := range r.V {
			if len(e) != 3 && len(e) != 4 {
				errs = append(errs, fmt.Sprintf("tips entry %v is not [slot, name, value] or [slot, name, value, key]", e))
				continue
			}
			name, _ := e[1].(string)
			if !seenN[name] {
				seenN[name] = true
				names = append(names, name)
			}
			pair := fmt.Sprint(e[0], "|", name)
			if !seenS[pair] {
				seenS[pair] = true
				slots = append(slots, pair)
			}
		}
	}
	if w.Names != nil && !slices.Equal(names, *w.Names) {
		errs = append(errs, fmt.Sprintf("tips names %q, want %q", names, *w.Names))
	}
	if w.Slots != nil {
		want := []string{}
		for _, p := range *w.Slots {
			want = append(want, fmt.Sprint(p[0], "|", p[1]))
		}
		if !slices.Equal(slots, want) {
			errs = append(errs, fmt.Sprintf("tips slots %q, want %q", slots, want))
		}
	}
	if w.Entries != nil {
		ok := len(tips.Rows) == len(*w.Entries)
		for i := 0; ok && i < len(tips.Rows); i++ {
			got, want := tips.Rows[i].V, (*w.Entries)[i]
			ok = len(got) == len(want)
			for j := 0; ok && j < len(got); j++ {
				ok = (len(got[j]) == 3 || len(got[j]) == 4) && got[j][1] == want[j][0] && (want[j][1] == nil || got[j][2] == want[j][1])
			}
		}
		if !ok {
			var rows [][][]any
			for _, r := range tips.Rows {
				rows = append(rows, r.V)
			}
			errs = append(errs, fmt.Sprintf("tips entries %v, want %v", rows, *w.Entries))
		}
	}
	return errs
}

// derefAll returns ps as values, nil for a nil pointer, for messages.
func derefAll(ps []*string) []any {
	out := make([]any, len(ps))
	for i, p := range ps {
		if p != nil {
			out[i] = *p
		}
	}
	return out
}

// stylesheetFile is the reference stylesheet shipped in the npm package
// for servers in other languages (spec/spec.md §3.4).
const stylesheetFile = "../client/hx-plot.css"

// TestStylesheetFile checks that client/hx-plot.css is Stylesheet() byte
// for byte. Run go test . -run StylesheetFile -update to write it after a
// change to Theme.CSS.
func TestStylesheetFile(t *testing.T) {
	css := []byte(Stylesheet())
	if *update {
		if err := os.WriteFile(stylesheetFile, css, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(stylesheetFile)
	if os.IsNotExist(err) {
		// The npm package ships it (package.json "files"), and npm would
		// pack without it silently.
		t.Fatalf("%s is missing; write it with go test . -run StylesheetFile -update", stylesheetFile)
	}
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, css) {
		t.Errorf("%s differs from Stylesheet() at byte %d; run go test . -run StylesheetFile -update\n%s",
			stylesheetFile, firstDiff(css, got), diffContext(css, got))
	}
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// firstDiff returns the offset of the first byte where a and b differ.
func firstDiff(a, b []byte) int {
	n := min(len(a), len(b))
	for i := range n {
		if a[i] != b[i] {
			return i
		}
	}
	return n
}

// diffContext shows both documents around their first difference.
func diffContext(got, want []byte) string {
	i := firstDiff(got, want)
	cut := func(b []byte) string {
		lo, hi := max(0, i-80), min(len(b), i+80)
		return fmt.Sprintf("%q", b[lo:hi])
	}
	return "got:  " + cut(got) + "\nwant: " + cut(want)
}
