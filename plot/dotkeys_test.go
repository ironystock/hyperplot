package plot

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// dotKeysChart is a chart of only dots (hover mode xy) whose Dot sets
// Classes, Keys and Labels: a point with two classes, a labeled point
// with a class, a point with an empty key, and a point with no y.
func dotKeysChart() *Chart {
	return &Chart{
		ID: "dk", Title: "Shots", Width: 320, Height: 200,
		X: Axis{Domain: [2]float64{0, 4}}, Y: Axis{Domain: [2]float64{0, 30}},
		Marks: []Mark{
			Dot{
				Name: "Shots", X: Floats{1, 2, 2, 3, 4}, Y: []float64{10, 20, 12, nan, 15},
				Labels:  []string{"", "Keller", "", "", ""},
				Classes: []string{"", "on-goal", "  missed   blocked ", "on-goal", "missed"},
				Keys:    []string{"ev-1", `ev "2" <&>`, "", "ev-4", "ev-5"},
			},
			Dot{Name: "Goals", X: Floats{3}, Y: []float64{28}, Keys: []string{"ev-9"}},
		},
	}
}

// rawTipRows decodes the rows of a chart's hover metadata.
func rawTipRows(t *testing.T, svg []byte) (mode string, rows []map[string]json.RawMessage) {
	t.Helper()
	m := regexp.MustCompile(`<metadata class="hp-tips">(.*?)</metadata>`).FindSubmatch(svg)
	if m == nil {
		t.Fatalf("no metadata in\n%s", svg)
	}
	var tips struct {
		Mode string                       `json:"mode"`
		Rows []map[string]json.RawMessage `json:"rows"`
	}
	if err := json.Unmarshal(m[1], &tips); err != nil {
		t.Fatal(err)
	}
	return tips.Mode, tips.Rows
}

func TestDotClassesAndKeys(t *testing.T) {
	c := dotKeysChart()
	d := c.Marks[0].(Dot)
	classes, keys := slices.Clone(d.Classes), slices.Clone(d.Keys)
	out := mustRender(t, c)
	if !slices.Equal(d.Classes, classes) || !slices.Equal(d.Keys, keys) {
		t.Errorf("Render changed the Dot's slices: %q %q", d.Classes, d.Keys)
	}
	s := string(out)
	for _, want := range []string{
		// The circles, in data order: classes after hp-dot, normalized,
		// and the key, escaped, after the other attributes.
		`<circle class="hp-dot" cx="`,
		`stroke-width="2" data-hp-key="ev-1"><title>Shots · 1: 10</title>`,
		`<circle class="hp-dot on-goal" cx="`,
		`data-hp-key="ev &quot;2&quot; &lt;&amp;&gt;"><title>Shots · Keller · 2: 20</title>`,
		`<circle class="hp-dot missed blocked" cx="`,
		`stroke-width="2"><title>Shots · 2: 12</title>`,
		`<circle class="hp-dot missed" cx="`,
		`data-hp-key="ev-5"><title>Shots · 4: 15</title>`,
		`data-hp-key="ev-9"><title>Goals · 3: 28</title>`,
		// The label takes its point's classes.
		`<text class="hp-label hp-dot-label on-goal" `,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("no %s in\n%s", want, s)
		}
	}
	for _, absent := range []string{"ev-4", `class="hp-series hp-s1 `, "hp-key hp-s1 on-goal", "hp-key hp-s1 missed"} {
		if strings.Contains(s, absent) {
			t.Errorf("%s in\n%s", absent, s)
		}
	}
	if n := strings.Count(s, "data-hp-key="); n != 4 {
		t.Errorf("%d data-hp-key, want 4", n)
	}
	// The rows carry each plotted point's own key as p, none for "".
	mode, rows := rawTipRows(t, out)
	if mode != "xy" {
		t.Fatalf("mode %s", mode)
	}
	var ps []string
	for _, r := range rows {
		p := "-"
		if raw, ok := r["p"]; ok {
			if err := json.Unmarshal(raw, &p); err != nil {
				t.Fatal(err)
			}
		}
		ps = append(ps, p)
	}
	if want := []string{"ev-1", `ev "2" <&>`, "-", "ev-5", "ev-9"}; !slices.Equal(ps, want) {
		t.Errorf("p %q, want %q", ps, want)
	}
	table, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	if v := checkSpec(out, []byte(table)); len(v) > 0 {
		t.Errorf("spec violations:\n%s", strings.Join(v, "\n"))
	}
	// The table is unchanged.
	plain := dotKeysChart()
	for i, m := range plain.Marks {
		d := m.(Dot)
		d.Classes, d.Keys = nil, nil
		plain.Marks[i] = d
	}
	if want, err := plain.Table(); err != nil || table != want {
		t.Errorf("Classes and Keys changed the table (%v):\n%s\n%s", err, table, want)
	}
}

// TestDotClassesKeysEmpty checks that Classes and Keys of empty entries
// write what nil does, byte for byte, on plain dots, bubbles and in every
// hover mode.
func TestDotClassesKeysEmpty(t *testing.T) {
	for _, c := range []*Chart{
		dotKeysChart(),
		{ID: "b", Marks: []Mark{Dot{Name: "b", X: Floats{1, 2}, Y: []float64{3, 4}, Size: []float64{1, 9}}}},
		{ID: "x", Marks: []Mark{Line{Name: "l", X: Floats{1, 2}, Y: []float64{3, 4}}, Dot{Name: "d", X: Floats{1, 2}, Y: []float64{2, 5}}}},
		{ID: "band", Marks: []Mark{Bar{Name: "b", X: Categories{"a", "b"}, Y: []float64{3, 4}}, Dot{Name: "d", X: Categories{"a", "b"}, Y: []float64{2, 5}}}},
	} {
		set := func(classes, keys bool) *Chart {
			out := *c
			out.Marks = slices.Clone(c.Marks)
			for i, m := range out.Marks {
				if d, ok := m.(Dot); ok {
					d.Classes, d.Keys = nil, nil
					if classes {
						d.Classes = make([]string, len(d.Y))
						d.Classes[0] = " "
					}
					if keys {
						d.Keys = make([]string, len(d.Y))
					}
					out.Marks[i] = d
				}
			}
			return &out
		}
		want := mustRender(t, set(false, false))
		if got := mustRender(t, set(true, true)); !bytes.Equal(got, want) {
			t.Errorf("%s: empty Classes and Keys changed the chart:\n%s\n%s", c.ID, got, want)
		}
	}
}

// TestDotKeysOtherModes checks that in hover modes x and band, whose rows
// are per x value, keys go on the circles alone, and classes on the
// circles and labels as in mode xy.
func TestDotKeysOtherModes(t *testing.T) {
	for _, c := range []*Chart{
		{ID: "x", Marks: []Mark{
			Line{Name: "l", X: Floats{1, 2}, Y: []float64{3, 4}},
			Dot{Name: "d", X: Floats{1, 2}, Y: []float64{2, 5}, Labels: []string{"a", "b"}, Classes: []string{"k", ""}, Keys: []string{"e1", "e2"}},
		}},
		{ID: "band", Marks: []Mark{
			Bar{Name: "b", X: Categories{"a", "b"}, Y: []float64{3, 4}},
			Dot{Name: "d", X: Categories{"a", "b"}, Y: []float64{2, 5}, Labels: []string{"a", "b"}, Classes: []string{"k", ""}, Keys: []string{"e1", "e2"}},
		}},
	} {
		out := mustRender(t, c)
		s := string(out)
		if !strings.Contains(s, `data-hp-key="e1"`) || !strings.Contains(s, `data-hp-key="e2"`) || !strings.Contains(s, `<circle class="hp-dot k" `) {
			t.Errorf("%s: keys or classes missing from the circles:\n%s", c.ID, s)
		}
		if !strings.Contains(s, `<text class="hp-label hp-dot-label k" `) {
			t.Errorf("%s: no class on the label:\n%s", c.ID, s)
		}
		mode, rows := rawTipRows(t, out)
		if mode == "xy" {
			t.Fatalf("%s: mode xy", c.ID)
		}
		for i, r := range rows {
			if _, ok := r["p"]; ok {
				t.Errorf("%s: row %d has a p in mode %s", c.ID, i, mode)
			}
		}
		table, err := c.Table()
		if err != nil {
			t.Fatal(err)
		}
		if v := checkSpec(out, []byte(table)); len(v) > 0 {
			t.Errorf("%s: spec violations:\n%s", c.ID, strings.Join(v, "\n"))
		}
	}
}

// TestDotClassesBubble checks that a bubble's classes follow hp-dot
// hp-bubble.
func TestDotClassesBubble(t *testing.T) {
	c := &Chart{ID: "b", Marks: []Mark{Dot{
		Name: "b", X: Floats{1, 2}, Y: []float64{3, 4}, Size: []float64{1, 9},
		Classes: []string{"big one", ""}, Keys: []string{"", "k2"},
	}}}
	s := string(mustRender(t, c))
	if !strings.Contains(s, `<circle class="hp-dot hp-bubble big one" `) || !strings.Contains(s, `<circle class="hp-dot hp-bubble" `) {
		t.Errorf("bubble classes:\n%s", s)
	}
	if strings.Count(s, "data-hp-key=") != 1 || !strings.Contains(s, `"p":"k2"`) {
		t.Errorf("bubble keys:\n%s", s)
	}
}

func TestDotClassesKeysErrors(t *testing.T) {
	dot := func(classes, keys []string) *Chart {
		return &Chart{Marks: []Mark{
			Line{Name: "l", X: Floats{1}, Y: []float64{1}},
			Dot{Name: "s", X: Floats{1, 2}, Y: []float64{1, 2}, Classes: classes, Keys: keys},
		}}
	}
	for _, tt := range []struct {
		name string
		c    *Chart
		want string
	}{
		{"classes too few", dot([]string{"a"}, nil), `hyperplot: mark 1 (Dot "s"): Classes has 1 values but Y has 2`},
		{"keys too many", dot(nil, []string{"a", "b", "c"}), `hyperplot: mark 1 (Dot "s"): Keys has 3 values but Y has 2`},
		{"invalid name", dot([]string{"", "ok 1x"}, nil), `hyperplot: mark 1 (Dot "s"): Classes[1] "ok 1x" has an invalid name "1x"`},
		{"reserved", dot([]string{"HP-dot", ""}, nil), `hyperplot: mark 1 (Dot "s"): Classes[0] name "HP-dot" is reserved`},
		{"long", dot([]string{"", "a" + strings.Repeat("b", maxClassName)}, nil), `hyperplot: mark 1 (Dot "s"): Classes[1] name "abbb`},
		{"markup", dot([]string{`a"><b`, ""}, nil), `hyperplot: mark 1 (Dot "s"): Classes[0] "a\"><b" has an invalid name`},
	} {
		_, err := tt.c.Render()
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("%s: %v, want %s…", tt.name, err, tt.want)
		}
		if _, err := tt.c.Table(); err == nil {
			t.Errorf("%s: Table did not fail", tt.name)
		}
	}
}

// TestSpecCheckPointKey checks the spec checks' rule for a row's p (spec
// §3.5): a string, and only in mode xy.
func TestSpecCheckPointKey(t *testing.T) {
	c := dotKeysChart()
	good := mustRender(t, c)
	if v := checkSpec(good, nil); len(v) > 0 {
		t.Fatalf("valid chart reported: %v", v)
	}
	for _, m := range []struct{ name, from, to string }{
		{"a number", `"p":"ev-1"`, `"p":1`},
		{"null", `"p":"ev-1"`, `"p":null`},
		{"an array", `"p":"ev-1"`, `"p":["ev-1"]`},
	} {
		if !bytes.Contains(good, []byte(m.from)) {
			t.Fatalf("%s: no %s in\n%s", m.name, m.from, good)
		}
		if v := checkSpec(bytes.Replace(good, []byte(m.from), []byte(m.to), 1), nil); len(v) == 0 {
			t.Errorf("%s: not reported", m.name)
		}
	}
	x := mustRender(t, &Chart{ID: "x", Marks: []Mark{Line{Name: "l", X: Floats{1, 2}, Y: []float64{3, 4}}}})
	if v := checkSpec(x, nil); len(v) > 0 {
		t.Fatalf("valid chart reported: %v", v)
	}
	bad := bytes.Replace(x, []byte(`"k":"1",`), []byte(`"k":"1","p":"e",`), 1)
	if bytes.Equal(bad, x) {
		t.Fatalf("no row key 1 in\n%s", x)
	}
	if v := checkSpec(bad, nil); len(v) == 0 {
		t.Error("a p in mode x: not reported")
	}
}

// The point classes and key withPointKeys gives, and what stripPointKeys
// cuts from the output again.
const fuzzPointClasses = "fz-a fz-b"

var (
	pointClassAttr = regexp.MustCompile(`(class="hp-(?:dot|dot hp-bubble|label hp-dot-label)) ` + fuzzPointClasses + `"`)
	pointKeyAttr   = regexp.MustCompile(`(stroke-width="[12]") data-hp-key="[^"]*">`)
	pointKeyJSON   = regexp.MustCompile(`,"p":"(?:[^"\\]|\\.)*","v":`)
)

// withPointKeys returns a shallow copy of c whose Dots that pick selects
// (by mark index) carry Classes and Keys: even points the classes
// fuzzPointClasses and the key key, odd points none ("" for both).
func withPointKeys(c *Chart, key string, pick func(i int) bool) *Chart {
	out := *c
	out.Marks = slices.Clone(c.Marks)
	for i, m := range out.Marks {
		d, ok := m.(Dot)
		if !ok || !pick(i) {
			continue
		}
		d.Classes, d.Keys = make([]string, len(d.Y)), make([]string, len(d.Y))
		for j := 0; j < len(d.Y); j += 2 {
			d.Classes[j], d.Keys[j] = fuzzPointClasses, key
		}
		out.Marks[i] = d
	}
	return &out
}

// stripPointKeys cuts from a chart the point classes, data-hp-key
// attributes and row keys withPointKeys added, giving the chart without
// them.
func stripPointKeys(b []byte) []byte {
	b = pointClassAttr.ReplaceAll(b, []byte(`$1"`))
	b = pointKeyAttr.ReplaceAll(b, []byte(`$1>`))
	return pointKeyJSON.ReplaceAll(b, []byte(`,"v":`))
}

// TestStripPointKeys keeps FuzzRender's check of Classes and Keys from
// being vacuous: withPointKeys changes a chart of each hover mode, and
// stripPointKeys gives the chart back.
func TestStripPointKeys(t *testing.T) {
	for _, c := range []*Chart{
		{ID: "xy", Marks: []Mark{Dot{Name: "d", X: Floats{1, 2, 3}, Y: []float64{2, 5, 4}, Labels: []string{"a", "b", "c"}}}},
		{ID: "b", Marks: []Mark{Dot{Name: "b", X: Floats{1, 2, 3}, Y: []float64{3, 4, 5}, Size: []float64{1, 9, 4}}}},
		{ID: "x", Marks: []Mark{Line{Name: "l", X: Floats{1, 2}, Y: []float64{3, 4}}, Dot{Name: "d", X: Floats{1, 2}, Y: []float64{2, 5}, Labels: []string{"a", "b"}}}},
	} {
		plain := mustRender(t, c)
		for _, key := range []string{"k", `a"<&>\` + "\x01\t\xff"} {
			out := mustRender(t, withPointKeys(c, key, func(int) bool { return true }))
			if bytes.Equal(out, plain) || !bytes.Contains(out, []byte(fuzzPointClasses)) || !bytes.Contains(out, []byte("data-hp-key=")) {
				t.Errorf("%s: withPointKeys %q changed nothing:\n%s", c.ID, key, out)
			}
			if got := stripPointKeys(out); !bytes.Equal(got, plain) {
				t.Errorf("%s: key %q: stripped\n%s\nwant\n%s", c.ID, key, got, plain)
			}
		}
	}
}
