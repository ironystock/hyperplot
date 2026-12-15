package plot

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// keyOrderCharts returns a chart of each hover mode: only dots (mode xy),
// a line with dots (mode x) and bars (mode band).
func keyOrderCharts() []struct {
	name, mode string
	chart      Chart
} {
	dots := []Mark{
		Dot{Name: "Home", X: Floats{1, 3, 2}, Y: []float64{20, 10, 20}},
		Dot{Name: "Away", X: Floats{4, 2, 3}, Y: []float64{30, 5, 20}},
	}
	return []struct {
		name, mode string
		chart      Chart
	}{
		{"dots", "xy", Chart{ID: "c", Width: 240, Height: 120, Marks: dots}},
		{"line and dots", "x", Chart{ID: "c", Width: 240, Height: 120, Marks: append([]Mark{
			Line{Name: "Trend", X: Floats{1, 2, 3, 4}, Y: []float64{5, 10, 20, 30}},
		}, dots...)}},
		{"bars", "band", Chart{ID: "c", Width: 240, Height: 120, Marks: []Mark{
			Bar{Name: "Goals", X: Categories{"P1", "P2", "P3"}, Y: []float64{1, 3, 2}},
		}}},
	}
}

// TestKeyOrder checks Chart.KeyOrder: "" and "x" write nothing (output
// byte-identical), "y" and "y-desc" write "ko" right after the mode in
// mode xy and change nothing else, and modes x and band ignore it. The
// table never changes.
func TestKeyOrder(t *testing.T) {
	for _, tt := range keyOrderCharts() {
		t.Run(tt.name, func(t *testing.T) {
			plain := tt.chart
			want := mustRender(t, &plain)
			wantTable := mustTable(t, &plain)
			for _, ko := range []string{"", "x", "y", "y-desc"} {
				c := tt.chart
				c.KeyOrder = ko
				out, table := renderChecked(t, &c)
				if table != wantTable {
					t.Errorf("KeyOrder %q changed the table:\n%s\n%s", ko, wantTable, table)
				}
				if tt.mode != "xy" || ko == "" || ko == "x" {
					if !bytes.Equal(out, want) {
						t.Errorf("KeyOrder %q changed the output:\n%s\n%s", ko, want, out)
					}
					continue
				}
				field := `{"mode":"xy","ko":"` + ko + `",`
				if !bytes.Contains(out, []byte(field)) {
					t.Errorf("KeyOrder %q: no %s in\n%s", ko, field, out)
				}
				if back := bytes.Replace(out, []byte(`,"ko":"`+ko+`"`), nil, 1); !bytes.Equal(back, want) {
					t.Errorf("KeyOrder %q did more than write ko:\n%s\n%s", ko, want, out)
				}
			}
		})
	}
}

// TestKeyOrderErrors checks that any other KeyOrder is an error naming
// the field, in every mode and for Table too.
func TestKeyOrderErrors(t *testing.T) {
	for _, tt := range keyOrderCharts() {
		for _, ko := range []string{"X", "Y", "y-asc", "desc", " y", "x-desc", "<y>"} {
			c := tt.chart
			c.KeyOrder = ko
			_, err := c.Render()
			if err == nil || !strings.HasPrefix(err.Error(), "hyperplot: unknown KeyOrder") || !strings.Contains(err.Error(), "y-desc") {
				t.Errorf("%s: KeyOrder %q: err %v, want an unknown KeyOrder error", tt.name, ko, err)
			}
			if _, err := c.Table(); err == nil || !strings.Contains(err.Error(), "KeyOrder") {
				t.Errorf("%s: KeyOrder %q: Table err %v", tt.name, ko, err)
			}
		}
	}
	// An empty chart has hover mode x: KeyOrder is checked all the same.
	if _, err := (&Chart{KeyOrder: "z"}).Render(); err == nil {
		t.Error(`an empty chart with KeyOrder "z" rendered`)
	}
	if _, err := (&Chart{KeyOrder: "y-desc"}).Render(); err != nil {
		t.Errorf(`an empty chart with KeyOrder "y-desc": %v`, err)
	}
}

// TestSpecCheckKeyOrder checks the spec checks' rule for ko (spec §3.5):
// "y" or "y-desc", and only in mode xy.
func TestSpecCheckKeyOrder(t *testing.T) {
	c := keyOrderCharts()[0].chart
	c.KeyOrder = "y"
	good := mustRender(t, &c)
	if v := checkSpec(good, nil); len(v) > 0 {
		t.Fatalf("valid chart reported: %v", v)
	}
	for _, m := range []struct {
		name, to string
		bad      bool
	}{
		{"y-desc", `"ko":"y-desc"`, false},
		{"escaped", `"ko":"y-desc"`, false},
		{"x", `"ko":"x"`, true},
		{"empty", `"ko":""`, true},
		{"a number", `"ko":1`, true},
		{"null", `"ko":null`, true},
		{"an object", `"ko":{"y":true}`, true},
	} {
		bad := bytes.Replace(good, []byte(`"ko":"y"`), []byte(m.to), 1)
		if got := len(checkSpec(bad, nil)) > 0; got != m.bad {
			t.Errorf("%s: reported %v, want %v", m.name, got, m.bad)
		}
	}
	line := mustRender(t, &Chart{ID: "x", Marks: []Mark{Line{Name: "l", X: Floats{1, 2}, Y: []float64{3, 4}}}})
	bad := bytes.Replace(line, []byte(`{"mode":"x",`), []byte(`{"mode":"x","ko":"y",`), 1)
	if bytes.Equal(bad, line) {
		t.Fatalf("no mode x payload in\n%s", line)
	}
	if v := checkSpec(bad, nil); !slices.ContainsFunc(v, func(s string) bool { return strings.Contains(s, "ko in mode x") }) {
		t.Errorf("a ko in mode x: %v", v)
	}
}

// TestTipsKoAssertion checks the fixtures' tips "ko" assertion against
// changes to the keyorder-xy reference and to the expectation; hpcheck's
// test_tips_ko_assertion runs the same cases.
func TestTipsKoAssertion(t *testing.T) {
	chart := readFile(t, "../spec/conformance/keyorder-xy/chart.svg")
	check := func(chart []byte, ko string) []string {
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
		if err := json.Unmarshal([]byte(`{"sel":"metadata.hp-tips","tips":{"ko":`+ko+`}}`), &a); err != nil {
			t.Fatal(err)
		}
		return checkTipsAssert(&a, tips[0])
	}
	if errs := check(chart, `"y-desc"`); len(errs) > 0 {
		t.Fatalf("reference: %q", errs)
	}
	for _, tt := range []struct {
		name  string
		chart []byte
		want  string
	}{
		{"another order", chart, `"y"`},
		{"x for the default", chart, `"x"`},
		{"ko dropped", bytes.Replace(chart, []byte(`,"ko":"y-desc"`), nil, 1), `"y-desc"`},
		{"ko changed", bytes.Replace(chart, []byte(`"ko":"y-desc"`), []byte(`"ko":"y"`), 1), `"y-desc"`},
	} {
		if errs := check(tt.chart, tt.want); !slices.ContainsFunc(errs, func(e string) bool { return strings.HasPrefix(e, "tips ko") }) {
			t.Errorf("%s: %q, want a tips ko failure", tt.name, errs)
		}
	}
}

// koField matches the keyboard order a KeyOrder of "y" or "y-desc" writes.
var koField = regexp.MustCompile(`,"ko":"(?:y|y-desc)"`)
