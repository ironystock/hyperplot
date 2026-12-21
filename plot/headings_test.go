package plot

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// tipsHeadings returns each hover row's heading t and key k.
func tipsHeadings(t *testing.T, svg []byte) (heads, keys []string) {
	t.Helper()
	mode, rows := rawTipRows(t, svg)
	if mode != "band" {
		t.Fatalf("mode %q, want band", mode)
	}
	for _, r := range rows {
		var h, k string
		if err := json.Unmarshal(r["t"], &h); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(r["k"], &k); err != nil {
			t.Fatal(err)
		}
		heads, keys = append(heads, h), append(keys, k)
	}
	return heads, keys
}

// hoverRe matches the hover metadata, the one part of a chart Headings
// may change.
var hoverRe = regexp.MustCompile(`<metadata class="hp-tips">.*?</metadata>`)

// TestWaterfallHeadings checks Waterfall.Headings: a step's non-empty
// heading is its band's row heading t in place of the category, "" keeps
// the category, a skipped step and a total step keep theirs, and text is
// escaped like any other. Everything else (the step's <title>, the table,
// the ids, the row key k) keeps the category, and checkSpec passes with
// the table.
func TestWaterfallHeadings(t *testing.T) {
	steps := Categories{"Open", "P1 04:12", "P2 18:15", "skip", "Final"}
	y := []float64{0, 1, 1, nan, nan}
	totals := []bool{true, false, false, false, true}
	for _, tt := range []struct {
		name     string
		headings []string
		want     []string // each row's t
	}{
		{"unset", nil, steps},
		{"all empty", []string{"", "", "", "", ""}, steps},
		{
			"heading used, empty falls back",
			[]string{"", "TOR 04:12 Keller", "CAR 18:15 Staal", "", ""},
			[]string{"Open", "TOR 04:12 Keller", "CAR 18:15 Staal", "skip", "Final"},
		},
		{
			"skipped step and totals",
			[]string{"Start", "", "", "No goal", "End 2–0"},
			[]string{"Start", "P1 04:12", "P2 18:15", "No goal", "End 2–0"},
		},
		{
			"escaped",
			[]string{"", `<b>&"x"</b>`, "", "", ""},
			[]string{"Open", `<b>&"x"</b>`, "P2 18:15", "skip", "Final"},
		},
		{
			"invalid UTF-8",
			[]string{"", "a\xffb", "", "", ""},
			[]string{"Open", "a" + string(utf8.RuneError) + "b", "P2 18:15", "skip", "Final"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			plain := &Chart{ID: "wh", Title: "Goals", Marks: []Mark{Waterfall{Name: "Goals", X: steps, Y: y, Totals: totals, Keys: []string{"", "g1", "g2", "", ""}}}}
			c := &Chart{ID: "wh", Title: "Goals", Marks: []Mark{Waterfall{Name: "Goals", X: steps, Y: y, Totals: totals, Keys: []string{"", "g1", "g2", "", ""}, Headings: slices.Clone(tt.headings)}}}
			out := mustRender(t, c)
			if got := c.Marks[0].(Waterfall).Headings; !slices.Equal(got, tt.headings) {
				t.Errorf("Render changed Headings: %q", got)
			}
			heads, keys := tipsHeadings(t, out)
			if !slices.Equal(heads, tt.want) {
				t.Errorf("headings %q, want %q", heads, tt.want)
			}
			if !slices.Equal(keys, steps) {
				t.Errorf("row keys %q, want the categories %q", keys, steps)
			}
			base := mustRender(t, plain)
			if slices.Equal(tt.want, steps) && !bytes.Equal(out, base) {
				t.Errorf("output differs from the chart without Headings")
			}
			// Only the hover metadata differs: titles, ids, keys and the
			// description keep the categories.
			if hoverRe.ReplaceAllString(string(out), "") != hoverRe.ReplaceAllString(string(base), "") {
				t.Errorf("Headings changed more than the hover metadata:\n%s\nwant\n%s", out, base)
			}
			if strings.Contains(string(out), "<b>") || strings.Contains(string(out), `&"x"`) {
				t.Errorf("a heading is not escaped:\n%s", out)
			}
			table := mustTable(t, c)
			if table != mustTable(t, plain) {
				t.Errorf("Headings changed the table:\n%s", table)
			}
			if v := checkSpec(out, []byte(table)); len(v) > 0 {
				t.Errorf("spec violations: %v", v)
			}
			// A row header that is neither the heading nor the category
			// is still reported.
			bad := strings.Replace(table, `<th scope="row">P1 04:12</th>`, `<th scope="row">bogus</th>`, 1)
			if bad == table {
				t.Fatalf("no row header P1 04:12 in\n%s", table)
			}
			if v := checkSpec(out, []byte(bad)); len(v) == 0 {
				t.Error("a bogus row header is not reported")
			}
		})
	}
}

// TestBandHeadingsFirstWins checks that when several marks give one
// category a heading, the first non-empty one in mark order wins (a chart
// holds one Waterfall today, so this builds the plan by hand).
func TestBandHeadingsFirstWins(t *testing.T) {
	p := &plan{series: []*series{
		{x: Categories{"a", "b"}},
		{x: Categories{"a", "b", "c"}, headings: []string{"", "B1", "C1"}},
		{x: Categories{"c", "b", "a"}, headings: []string{"C2", "B2", "A2"}},
	}}
	want := map[string]string{"a": "A2", "b": "B1", "c": "C1"}
	got := p.bandHeadings()
	if len(got) != len(want) {
		t.Fatalf("headings %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("heading of %q: %q, want %q", k, got[k], v)
		}
	}
	if h := (&plan{series: []*series{{x: Categories{"a"}}}}).bandHeadings(); h != nil {
		t.Errorf("no headings: %v, want nil", h)
	}
}
