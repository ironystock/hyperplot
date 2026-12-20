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

// rawEntries decodes every entry of every row of a chart's hover
// metadata as raw JSON values.
func rawEntries(t *testing.T, rows []map[string]json.RawMessage) [][][]any {
	t.Helper()
	out := make([][][]any, len(rows))
	for i, r := range rows {
		if err := json.Unmarshal(r["v"], &out[i]); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// entryKeys returns each row's entries' point keys (spec/spec.md §3.5):
// the 4th element of each entry, "-" for an entry without one.
func entryKeys(t *testing.T, rows []map[string]json.RawMessage) [][]string {
	t.Helper()
	var out [][]string
	for _, row := range rawEntries(t, rows) {
		ks := []string{}
		for _, e := range row {
			k := "-"
			if len(e) == 4 {
				k, _ = e[3].(string)
			} else if len(e) != 3 {
				t.Fatalf("entry %v", e)
			}
			ks = append(ks, k)
		}
		out = append(out, ks)
	}
	return out
}

// TestDotKeysOtherModes checks that in hover modes x and band, whose rows
// are per x value, a Dot's keys go on its circles and, as each entry's
// point key, in its rows' entries, never in a row's p, and classes on the
// circles and labels as in mode xy.
func TestDotKeysOtherModes(t *testing.T) {
	for _, tt := range []struct {
		c    *Chart
		keys [][]string
	}{
		{&Chart{ID: "x", Marks: []Mark{
			Line{Name: "l", X: Floats{1, 2}, Y: []float64{3, 4}},
			Dot{Name: "d", X: Floats{1, 2}, Y: []float64{2, 5}, Labels: []string{"a", "b"}, Classes: []string{"k", ""}, Keys: []string{"e1", "e2"}},
		}}, [][]string{{"-", "e1"}, {"-", "e2"}}},
		{&Chart{ID: "band", Marks: []Mark{
			Bar{Name: "b", X: Categories{"a", "b"}, Y: []float64{3, 4}},
			Dot{Name: "d", X: Categories{"a", "b"}, Y: []float64{2, 5}, Labels: []string{"a", "b"}, Classes: []string{"k", ""}, Keys: []string{"e1", "e2"}},
		}}, [][]string{{"-", "e1"}, {"-", "e2"}}},
	} {
		c := tt.c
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
		if got := entryKeys(t, rows); !slices.EqualFunc(got, tt.keys, slices.Equal) {
			t.Errorf("%s: entry keys %q, want %q", c.ID, got, tt.keys)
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

// TestEntryKeys checks the point keys of modes x and band (spec/spec.md
// §3.5): Bar.Keys, Waterfall.Keys and Dot.Keys go in their series'
// entries, each series keys its own, an unplotted point has none,
// repeated points share a key only when every non-empty key among them
// is the same, and the bars and steps drawn carry data-hp-key. The table
// and everything else but the keys are unchanged.
func TestEntryKeys(t *testing.T) {
	cats := Categories{"a", "b", "c"}
	for _, tt := range []struct {
		name  string
		c     *Chart
		keys  [][]string // each row's entries' keys, "-" for none
		attrs []string   // the data-hp-key values, in document order
	}{
		{
			"grouped bars", &Chart{ID: "g", Marks: []Mark{
				Bar{Name: "A", X: cats, Y: []float64{1, nan, 3}, Keys: []string{"a1", "a2", ""}},
				Bar{Name: "B", X: cats, Y: []float64{2, 2, 2}, Keys: []string{"b1", "b2", "b3"}},
				Bar{Name: "C", X: cats, Y: []float64{1, 1, 1}},
			}},
			[][]string{{"a1", "b1", "-"}, {"-", "b2", "-"}, {"-", "b3", "-"}},
			[]string{"a1", "b1", "b2", "b3"},
		},
		{
			"stacked bars", &Chart{ID: "s", Stack: true, Marks: []Mark{
				Bar{Name: "A", X: cats, Y: []float64{1, -2, 3}, Keys: []string{"a1", "a2", "a3"}},
				Bar{Name: "B", X: cats, Y: []float64{2, 2, 2}, Keys: []string{"b1", "", "b3"}},
			}},
			[][]string{{"a1", "b1"}, {"a2", "-"}, {"a3", "b3"}},
			[]string{"a1", "a2", "a3", "b1", "b3"},
		},
		{
			"waterfall", &Chart{ID: "w", Marks: []Mark{Waterfall{
				Name: "W", X: Categories{"open", "up", "skip", "down", "total"},
				Y: []float64{10, 5, nan, -3, nan}, Totals: []bool{true, false, false, false, true},
				Keys: []string{"w0", "w1", "w2", "w3", "w4"},
			}}},
			[][]string{{"w0"}, {"w1"}, {"-"}, {"w3"}, {"w4"}},
			[]string{"w0", "w1", "w3", "w4"},
		},
		{
			"line and repeated dots", &Chart{ID: "r", Marks: []Mark{
				Line{Name: "l", X: Floats{1, 2, 3, 4}, Y: []float64{1, 2, 3, 4}},
				Dot{
					Name: "same", X: Floats{1, 1, 2, 2, 3, 4}, Y: []float64{1, 2, 1, 2, 1, nan},
					Keys: []string{"s", "s", "s", "", "x", "y"},
				},
				Dot{
					Name: "diff", X: Floats{1, 1, 2, 2, 3, 3}, Y: []float64{1, 2, 1, 2, 1, 2},
					Keys: []string{"d1", "d2", "", "", "", "d3"},
				},
				Dot{
					Name: "bubbles", X: Floats{1, 1, 2, 2}, Y: []float64{1, 2, 1, 2}, Size: []float64{1, 2, 1, 2},
					Keys: []string{"b", "b", "b1", "b2"},
				},
			}},
			// x 4: the dot with a key there has no y, so no key.
			[][]string{{"-", "s", "-", "b"}, {"-", "s", "-", "-"}, {"-", "x", "d3", "-"}, {"-", "-", "-", "-"}},
			[]string{"s", "s", "s", "x", "d1", "d2", "d3", "b", "b", "b1", "b2"},
		},
		{
			// A zero bar is drawn (with no height), and a dot above a fixed
			// y domain is drawn and clipped: both have their key on the
			// element and in the entry, together.
			"zero bar and clipped dot", &Chart{ID: "z", Y: Axis{Domain: [2]float64{0, 10}}, Marks: []Mark{
				Bar{Name: "B", X: Categories{"a", "b"}, Y: []float64{0, 4}, Keys: []string{"z0", "z1"}},
				Dot{Name: "D", X: Categories{"a", "b"}, Y: []float64{50, 2}, Keys: []string{"c0", "c1"}},
			}},
			[][]string{{"z0", "c0"}, {"z1", "c1"}},
			[]string{"z0", "z1", "c0", "c1"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var keys [][]string
			for _, m := range tt.c.Marks {
				switch m := m.(type) {
				case Bar:
					keys = append(keys, slices.Clone(m.Keys))
				case Waterfall:
					keys = append(keys, slices.Clone(m.Keys))
				case Dot:
					keys = append(keys, slices.Clone(m.Keys))
				}
			}
			out := mustRender(t, tt.c)
			_, rows := rawTipRows(t, out)
			if got := entryKeys(t, rows); !slices.EqualFunc(got, tt.keys, slices.Equal) {
				t.Errorf("entry keys %q, want %q", got, tt.keys)
			}
			var attrs []string
			for _, m := range regexp.MustCompile(`data-hp-key="([^"]*)"`).FindAllSubmatch(out, -1) {
				attrs = append(attrs, string(m[1]))
			}
			if !slices.Equal(attrs, tt.attrs) {
				t.Errorf("data-hp-key %q, want %q", attrs, tt.attrs)
			}
			for i, r := range rows {
				if _, ok := r["p"]; ok {
					t.Errorf("row %d has a p", i)
				}
			}
			table, err := tt.c.Table()
			if err != nil {
				t.Fatal(err)
			}
			if v := checkSpec(out, []byte(table)); len(v) > 0 {
				t.Errorf("spec violations:\n%s", strings.Join(v, "\n"))
			}
			// Without keys: the same chart and table, but for the keys.
			plain := *tt.c
			plain.Marks = slices.Clone(tt.c.Marks)
			j := 0
			for i, m := range plain.Marks {
				switch m := m.(type) {
				case Bar:
					if !slices.Equal(m.Keys, keys[j]) {
						t.Errorf("Render changed Keys of mark %d", i)
					}
					m.Keys, j = nil, j+1
					plain.Marks[i] = m
				case Waterfall:
					if !slices.Equal(m.Keys, keys[j]) {
						t.Errorf("Render changed Keys of mark %d", i)
					}
					m.Keys, j = nil, j+1
					plain.Marks[i] = m
				case Dot:
					if !slices.Equal(m.Keys, keys[j]) {
						t.Errorf("Render changed Keys of mark %d", i)
					}
					m.Keys, j = nil, j+1
					plain.Marks[i] = m
				}
			}
			if want := mustRender(t, &plain); !bytes.Equal(stripPointKeys(out), want) {
				t.Errorf("keys did more than add keys:\n%s\nwant\n%s", stripPointKeys(out), want)
			}
			if want, err := plain.Table(); err != nil || table != want {
				t.Errorf("keys changed the table (%v):\n%s\n%s", err, table, want)
			}
		})
	}
}

func TestEntryKeysErrors(t *testing.T) {
	for _, tt := range []struct {
		name string
		c    *Chart
		want string
	}{
		{"bar", &Chart{Marks: []Mark{Bar{Name: "b", X: Categories{"a", "b"}, Y: []float64{1, 2}, Keys: []string{"k"}}}}, `hyperplot: mark 0 (Bar "b"): Keys has 1 values but Y has 2`},
		{"waterfall", &Chart{Marks: []Mark{Waterfall{Name: "w", X: Categories{"a"}, Y: []float64{1}, Keys: []string{"k", "l"}}}}, `hyperplot: mark 0 (Waterfall "w"): Keys has 2 values but Y has 1`},
	} {
		_, err := tt.c.Render()
		if err == nil || err.Error() != tt.want {
			t.Errorf("%s: %v, want %s", tt.name, err, tt.want)
		}
		if _, err := tt.c.Table(); err == nil {
			t.Errorf("%s: Table did not fail", tt.name)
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

// TestSpecCheckEntryKey checks the spec checks' rule for an entry's point
// key (spec §3.5): a 4th element, a non-empty string, only in modes x and
// band, and nothing past it. hpcheck's test_entry_key_rule and the
// crosscheck run the same mutations.
func TestSpecCheckEntryKey(t *testing.T) {
	band := readFile(t, "../spec/conformance/bar-keys-band/chart.svg")
	if v := checkSpec(band, nil); len(v) > 0 {
		t.Fatalf("valid chart reported: %v", v)
	}
	for _, m := range []struct {
		name, from, to string
		bad            bool
	}{
		{"a number", `"3","n1"]`, `"3",1]`, true},
		{"null", `"3","n1"]`, `"3",null]`, true},
		{"an empty string", `"3","n1"]`, `"3",""]`, true},
		{"an array", `"3","n1"]`, `"3",["n1"]]`, true},
		{"a 5th element", `"3","n1"]`, `"3","n1","x"]`, true},
		{"a key on an entry that had none", `[3,"West","2"]`, `[3,"West","2","w1"]`, false},
	} {
		if !bytes.Contains(band, []byte(m.from)) {
			t.Fatalf("%s: no %s in\n%s", m.name, m.from, band)
		}
		if v := checkSpec(bytes.Replace(band, []byte(m.from), []byte(m.to), 1), nil); (len(v) > 0) != m.bad {
			t.Errorf("%s: %q, want bad %v", m.name, v, m.bad)
		}
	}
	xy := readFile(t, "../spec/conformance/dot-keys-xy/chart.svg")
	const entry = `[1,"Shots","10"]`
	if !bytes.Contains(xy, []byte(entry)) {
		t.Fatalf("no %s in\n%s", entry, xy)
	}
	if v := checkSpec(bytes.Replace(xy, []byte(entry), []byte(`[1,"Shots","10","ev-1"]`), 1), nil); len(v) == 0 {
		t.Error("an entry key in mode xy: not reported")
	}
}

// The point classes and key withPointKeys gives, and what stripPointKeys
// cuts from the output again.
const fuzzPointClasses = "fz-a fz-b"

var (
	pointClassAttr = regexp.MustCompile(`(class="hp-(?:dot|dot hp-bubble|label hp-dot-label)) ` + fuzzPointClasses + `"`)
	pointKeyAttr   = regexp.MustCompile(`((?:stroke-width="(?:[12]|1\.5)"|fill="currentColor")) data-hp-key="[^"]*">`)
	pointKeyJSON   = regexp.MustCompile(`,"p":"(?:[^"\\]|\\.)*","v":`)
	// An entry's point key, its 4th element (modes x and band).
	entryKeyJSON = regexp.MustCompile(`(\[[1-8],"(?:[^"\\]|\\.)*","(?:[^"\\]|\\.)*"),"(?:[^"\\]|\\.)*"\]`)
)

// withPointKeys returns a shallow copy of c whose Dots, Bars and
// Waterfalls that pick selects (by mark index) carry Keys, and the Dots
// also Classes: even points the key key and the classes fuzzPointClasses,
// odd points none ("" for both).
func withPointKeys(c *Chart, key string, pick func(i int) bool) *Chart {
	out := *c
	out.Marks = slices.Clone(c.Marks)
	every := func(n int, v string) []string {
		s := make([]string, n)
		for j := 0; j < n; j += 2 {
			s[j] = v
		}
		return s
	}
	for i, m := range out.Marks {
		if !pick(i) {
			continue
		}
		switch m := m.(type) {
		case Dot:
			m.Classes, m.Keys = every(len(m.Y), fuzzPointClasses), every(len(m.Y), key)
			out.Marks[i] = m
		case Bar:
			m.Keys = every(len(m.Y), key)
			out.Marks[i] = m
		case Waterfall:
			m.Keys = every(len(m.Y), key)
			out.Marks[i] = m
		}
	}
	return &out
}

// stripPointKeys cuts from a chart the point classes, data-hp-key
// attributes, row keys and entry keys withPointKeys added, giving the
// chart without them.
func stripPointKeys(b []byte) []byte {
	b = pointClassAttr.ReplaceAll(b, []byte(`$1"`))
	b = pointKeyAttr.ReplaceAll(b, []byte(`$1>`))
	b = entryKeyJSON.ReplaceAll(b, []byte(`$1]`))
	return pointKeyJSON.ReplaceAll(b, []byte(`,"v":`))
}

// TestStripPointKeys keeps FuzzRender's check of Classes and Keys from
// being vacuous: withPointKeys changes a chart of each hover mode, with
// dots, bars or a waterfall, and stripPointKeys gives the chart back.
func TestStripPointKeys(t *testing.T) {
	for _, c := range []*Chart{
		{ID: "xy", Marks: []Mark{Dot{Name: "d", X: Floats{1, 2, 3}, Y: []float64{2, 5, 4}, Labels: []string{"a", "b", "c"}}}},
		{ID: "b", Marks: []Mark{Dot{Name: "b", X: Floats{1, 2, 3}, Y: []float64{3, 4, 5}, Size: []float64{1, 9, 4}}}},
		{ID: "x", Marks: []Mark{Line{Name: "l", X: Floats{1, 2}, Y: []float64{3, 4}}, Dot{Name: "d", X: Floats{1, 2}, Y: []float64{2, 5}, Labels: []string{"a", "b"}}}},
		{ID: "band", Marks: []Mark{Bar{Name: "b", X: Categories{"a", "b", "c"}, Y: []float64{3, 4, 5}}, Bar{Name: "c", X: Categories{"a", "b", "c"}, Y: []float64{1, 2, 3}}}},
		{ID: "w", Marks: []Mark{Waterfall{Name: "w", X: Categories{"a", "b", "c"}, Y: []float64{3, -4, 5}, Totals: []bool{false, false, true}}}},
	} {
		plain := mustRender(t, c)
		for _, key := range []string{"k", `a"<&>\` + "\x01\t\xff"} {
			out := mustRender(t, withPointKeys(c, key, func(int) bool { return true }))
			_, dots := c.Marks[len(c.Marks)-1].(Dot)
			if bytes.Equal(out, plain) || dots != bytes.Contains(out, []byte(fuzzPointClasses)) || !bytes.Contains(out, []byte("data-hp-key=")) {
				t.Errorf("%s: withPointKeys %q changed nothing:\n%s", c.ID, key, out)
			}
			if got := stripPointKeys(out); !bytes.Equal(got, plain) {
				t.Errorf("%s: key %q: stripped\n%s\nwant\n%s", c.ID, key, got, plain)
			}
		}
	}
}
