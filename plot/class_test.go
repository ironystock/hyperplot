package plot

import (
	"bytes"
	"strings"
	"testing"
)

// withClass returns m with its Class set to class, for every mark kind
// that has one (and a pointer to a copy for a pointer); other marks are
// returned as they are.
func withClass(m Mark, class string) Mark {
	switch m := m.(type) {
	case Line:
		m.Class = class
		return m
	case *Line:
		c := *m
		c.Class = class
		return &c
	case Area:
		m.Class = class
		return m
	case Bar:
		m.Class = class
		return m
	case Dot:
		m.Class = class
		return m
	case Waterfall:
		m.Class = class
		return m
	case Box:
		m.Class = class
		return m
	case *Box:
		c := *m
		c.Class = class
		return &c
	case Candle:
		m.Class = class
		return m
	case Dumbbell:
		m.Class = class
		return m
	case Diverging:
		m.Class = class
		return m
	}
	return m
}

// TestClass checks that a series' Class goes wherever its hp-s{slot} goes
// (its group, its legend keys and its end dot), after the hp-* classes,
// and nowhere else: not on labels, not on a waterfall's neutral Total key
// and not on another series. Removing the classes from the output gives
// the output without them byte for byte, so Class changes no id (not the
// default chart id, nor any element's) and nothing else; an empty or
// whitespace-only Class is no class, and names are normalised.
func TestClass(t *testing.T) {
	x := Floats{1, 2, 3, 4}
	cats := Categories{"a", "b", "c"}
	y := []float64{3, 1, 4, 1}
	other := Line{Name: "Boston", X: x, Y: []float64{2, 3, 2, 3}}
	o, h, l, c := ohlcWalk(4, 5, 10)
	tests := []struct {
		name string
		// marks are the chart's data marks; the first, pinned to slot 3,
		// gets the classes.
		marks   []Mark
		keys    int // legend keys of the classed series
		ends    int // end dots of the classed series
		noSlot  int // other elements that must not carry the class (Total key)
		labeled bool
	}{
		{"Line", []Mark{Line{Name: "Toronto", X: x, Y: y, Slot: 3}, other}, 1, 1, 0, false},
		{"Line pointer", []Mark{&Line{Name: "Toronto", X: x, Y: y, Slot: 3}, other}, 1, 1, 0, false},
		{"Line with points", []Mark{Line{Name: "Toronto", X: x, Y: y, Slot: 3, Points: true}}, 1, 0, 0, false},
		{"Area", []Mark{Area{Name: "Toronto", X: x, Y: y, Slot: 3}, other}, 1, 1, 0, false},
		{"Bar", []Mark{Bar{Name: "Toronto", X: cats, Y: []float64{1, 2, 3}, Slot: 3}, Bar{Name: "Boston", X: cats, Y: []float64{2, 1, 2}}}, 1, 0, 0, false},
		{"Dot", []Mark{Dot{Name: "Toronto", X: x, Y: y, Slot: 3, Labels: []string{"w", "x", "y", "z"}}, other}, 1, 0, 0, true},
		{"Waterfall", []Mark{Waterfall{Name: "Toronto", X: Categories{"a", "b", "c", "d"}, Y: []float64{120, 45, -30, nan}, Totals: []bool{true, false, false, true}, Slot: 3}}, 2, 0, 1, true},
		{"Box", []Mark{Box{Name: "Toronto", X: cats, Samples: [][]float64{{1, 2, 3, 4}, {2, 3, 4, 9}, {1, 1, 2}}, Slot: 3}, Box{Name: "Boston", X: cats, Stats: []BoxStats{{1, 2, 3, 4, 5}, {1, 2, 3, 4, 5}, {1, 2, 3, 4, 5}}}}, 1, 0, 0, false},
		{"Box pointer", []Mark{&Box{Name: "Toronto", X: cats, Samples: [][]float64{{1, 2, 3, 4}, {2, 3}, {1}}, Slot: 3}}, 1, 0, 0, false},
		{"Dumbbell", []Mark{Dumbbell{Name: "Toronto", X: cats, Y: []float64{1, 2, 3}, Slot: 3}, Dumbbell{Name: "Boston", X: cats, Y: []float64{2, 1, 2}}}, 1, 0, 0, false},
		{"Diverging", []Mark{Diverging{Name: "Toronto", X: cats, Y: []float64{1, 2, 3}, Slot: 3}, Diverging{Name: "Boston", X: cats, Y: []float64{2, 1, 2}}}, 1, 0, 0, false},
		{"Line with end labels", []Mark{Line{Name: "Toronto", X: cats, Y: []float64{1, 2, 3}, Slot: 3, EndLabels: true}, Line{Name: "Boston", X: cats, Y: []float64{2, 1, 2}, Points: true, EndLabels: true}}, 1, 1, 0, true},
		{"Candle", []Mark{Candle{Name: "Toronto", X: x, Open: o, High: h, Low: l, Close: c, Slot: 3}, other}, 2, 0, 0, false},
	}
	const cls = "team-tor rival"
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chart := func(class string) *Chart {
				marks := append([]Mark(nil), tt.marks...)
				marks[0] = withClass(marks[0], class)
				// No ID: the default id must not depend on Class.
				return &Chart{Title: "Teams", Legend: LegendShow, Marks: append(marks, RuleY{Y: 2, Label: "Par"})}
			}
			plain := mustRender(t, chart(""))
			got := mustRender(t, chart(cls))
			checkSVG(t, got)
			root, err := parseDOM(got)
			if err != nil {
				t.Fatal(err)
			}
			// The class follows the slot, and only the slot.
			n, keys, ends := 0, 0, 0
			root.walk(func(e *xnode) {
				has, slot := e.hasClass("team-tor"), e.hasClass("hp-s3")
				if has != e.hasClass("rival") {
					t.Errorf("%s: class %q has one author class without the other", e.path(), e.get("class"))
				}
				if has != slot {
					t.Errorf("%s: class %q: the author classes and hp-s3 must go together", e.path(), e.get("class"))
				}
				if !has {
					return
				}
				n++
				if !strings.HasSuffix(e.get("class"), " "+cls) {
					t.Errorf("%s: class %q, want the author classes last", e.path(), e.get("class"))
				}
				switch {
				case e.hasClass("hp-key"):
					keys++
				case e.hasClass("hp-end"):
					ends++
				case e.hasClass("hp-series"):
					if want := "hp-series hp-s3 " + cls; e.get("class") != want {
						t.Errorf("group class %q, want %q", e.get("class"), want)
					}
				default:
					t.Errorf("%s: unexpected element with the author classes", e.path())
				}
			})
			if n != 1+tt.keys+tt.ends || keys != tt.keys || ends != tt.ends {
				t.Errorf("%d elements with the class (%d keys, %d end dots), want 1 group, %d keys and %d end dots", n, keys, ends, tt.keys, tt.ends)
			}
			if tt.noSlot > 0 && len(query(root, "rect.hp-key.hp-total")) != tt.noSlot {
				t.Errorf("want %d Total keys", tt.noSlot)
			}
			if tt.labeled && len(query(root, ".hp-label")) == 0 {
				t.Error("no labels were drawn; the test needs some")
			}
			// Without the classes, the output is the plain one: same ids
			// (the chart's default id included), same everything else.
			if s := strings.ReplaceAll(string(got), " "+cls, ""); s != string(plain) {
				t.Errorf("with the author classes removed, the output differs from the output without Class:\n%s\n%s", s, plain)
			}
			for _, same := range []string{"   ", " team-tor   rival  "} {
				want := plain
				if strings.TrimSpace(same) != "" {
					want = got
				}
				if b := mustRender(t, chart(same)); !bytes.Equal(b, want) {
					t.Errorf("Class %q renders differently from %q", same, strings.Join(strings.Fields(same), " "))
				}
			}
		})
	}
}

func TestSparklineClass(t *testing.T) {
	s := Sparkline{Values: []float64{3, 1, 4}, Label: "Load", Area: true}
	plain, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	s.Class = " team-tor  rival "
	got, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	checkSVG(t, got)
	root, err := parseDOM(got)
	if err != nil {
		t.Fatal(err)
	}
	g := query(root, "g.hp-s1")
	if len(g) != 1 || g[0].get("class") != "hp-s1 team-tor rival" {
		t.Fatalf("series groups %v, want one of class %q", g, "hp-s1 team-tor rival")
	}
	if n := len(query(root, ".team-tor")); n != 1 {
		t.Errorf("%d elements have the class, want only the group", n)
	}
	if strings.ReplaceAll(string(got), " team-tor rival", "") != string(plain) {
		t.Error("with the author classes removed, the output differs from the output without Class")
	}
	s.Class = "  "
	if b, err := s.Render(); err != nil || !bytes.Equal(b, plain) {
		t.Errorf("a whitespace-only Class renders differently from none (%v)", err)
	}
}

// TestChartClass checks Chart.Class: its names go on the root <svg>, after
// hp and hp-anim, normalized, inline and standalone, and nowhere else.
// Removing them gives the output without Class byte for byte (so the
// default id does not depend on Class), the result meets the spec's
// checks, and invalid or reserved names are errors that name the field.
func TestChartClass(t *testing.T) {
	tests := []struct {
		name       string
		class      string
		animate    bool
		standalone bool
		want       string // the root's class attribute; "" for an error
		err        string
	}{
		{"empty", "", false, false, "hp", ""},
		{"spaces only", "   ", true, false, "hp hp-anim", ""},
		{"one", "narrow", false, false, "hp narrow", ""},
		{"one, animated", "narrow", true, false, "hp hp-anim narrow", ""},
		{"several", " wide  team_tor  B-2 ", true, false, "hp hp-anim wide team_tor B-2", ""},
		{"standalone", "narrow", false, true, "hp narrow", ""},
		{"standalone, animated, several", "wide print", true, true, "hp hp-anim wide print", ""},
		{"invalid character", "narrow!", false, false, "", `hyperplot: Class "narrow!" has an invalid name "narrow!"`},
		{"starts with a digit", "ok 2col", false, false, "", `hyperplot: Class "ok 2col" has an invalid name "2col"`},
		{"tab", "a\tb", false, false, "", `hyperplot: Class "a\tb" has an invalid name`},
		{"too long", "a" + strings.Repeat("b", 64), false, false, "", `hyperplot: Class name "abbb`},
		{"hp", "hp", false, false, "", `hyperplot: Class name "hp" is reserved (hp and hp-* are hyperplot's)`},
		{"hp-n", "wide hp-n", true, false, "", `hyperplot: Class name "hp-n" is reserved`},
		{"HP-anim", "HP-anim", false, true, "", `hyperplot: Class name "HP-anim" is reserved`},
	}
	marks := []Mark{
		Line{Name: "Toronto", X: Floats{1, 2, 3}, Y: []float64{2, 5, 9}},
		Line{Name: "Boston", X: Floats{1, 2, 3}, Y: []float64{3, 4, 7}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// No ID: the default id must not depend on Class.
			chart := func(class string) *Chart {
				return &Chart{Title: "Points", Animate: tt.animate, Standalone: tt.standalone, Marks: marks, Class: class}
			}
			if tt.err != "" {
				b, err := chart(tt.class).Render()
				if err == nil || !strings.HasPrefix(err.Error(), tt.err) {
					t.Fatalf("Render() = %d bytes, %v, want an error starting %q", len(b), err, tt.err)
				}
				return
			}
			plain := mustRender(t, chart(""))
			got := mustRender(t, chart(tt.class))
			checkSVG(t, got)
			c := chart(tt.class)
			table, err := c.Table()
			if err != nil {
				t.Fatal(err)
			}
			assertSpec(t, tt.name, got, []byte(table))
			root, err := parseDOM(got)
			if err != nil {
				t.Fatal(err)
			}
			svgs := query(root, "svg")
			if len(svgs) != 1 || svgs[0].get("class") != tt.want {
				t.Fatalf("root %v, want one svg of class %q", svgs, tt.want)
			}
			names := strings.Fields(tt.class)
			for _, n := range names {
				if els := query(root, "."+n); len(els) != 1 {
					t.Errorf("%d elements have the class %q, want only the root", len(els), n)
				}
			}
			if len(names) == 0 {
				if !bytes.Equal(got, plain) {
					t.Error("a blank Class renders differently from none")
				}
				return
			}
			if s := strings.Replace(string(got), " "+strings.Join(names, " ")+`"`, `"`, 1); s != string(plain) {
				t.Errorf("with the author classes removed, the output differs from the output without Class:\n%s\n%s", s, plain)
			}
		})
	}
}

func TestAuthorClass(t *testing.T) {
	long := "a" + strings.Repeat("b", 63)
	tests := []struct {
		in, want, err string
	}{
		{"", "", ""},
		{"   ", "", ""},
		{"a", "a", ""},
		{" team-tor  rival ", "team-tor rival", ""},
		{"b a b", "b a b", ""}, // kept in order, repeats too
		{"hpx hp_x Hpo h-p H9_-", "hpx hp_x Hpo h-p H9_-", ""},
		{long, long, ""},
		{long + "c", "", `Class name "` + long + `c" is longer than 64 bytes`},
		{"tor!", "", `Class "tor!" has an invalid name "tor!": use ASCII letters, digits, '-' and '_', starting with a letter`},
		{"9a", "", `invalid name "9a"`},
		{"-a", "", `invalid name "-a"`},
		{"_a", "", `invalid name "_a"`},
		{"a\tb", "", `invalid name "a\tb"`}, // only spaces separate names
		{"é", "", `invalid name "é"`},
		{"a\xff", "", `invalid name "a\xff"`},
		{`a"b`, "", `invalid name "a\"b"`},
		{"hp", "", `Class name "hp" is reserved (hp and hp-* are hyperplot's)`},
		{"Hp", "", `Class name "Hp" is reserved`},
		{"ok hp-s3", "", `Class name "hp-s3" is reserved`},
		{"HP-x", "", `Class name "HP-x" is reserved`},
		{"hP-", "", `Class name "hP-" is reserved`},
		{"hp-!", "", `invalid name "hp-!"`}, // characters are checked first
	}
	for _, tt := range tests {
		got, err := authorClass(tt.in, "hyperplot: X ")
		switch {
		case tt.err == "" && (err != nil || got != tt.want):
			t.Errorf("authorClass(%q) = %q, %v, want %q", tt.in, got, err, tt.want)
		case tt.err != "" && (err == nil || !strings.HasPrefix(err.Error(), "hyperplot: X ") || !strings.Contains(err.Error(), tt.err)):
			t.Errorf("authorClass(%q) error %v, want one containing %q", tt.in, err, tt.err)
		}
	}
}
