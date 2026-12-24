package plot

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The spec's universal checks are written twice, here (checkSpec) and in
// spec/hpcheck/hpcheck.py (check_spec), so that a server in any language
// can run them. TestCheckersAgree keeps the two from drifting: it runs both
// on one corpus, the goldens, the conformance references and mutations of
// a waterfall's chart and table that one checker or the other is there to
// catch, and requires the same verdict on each, pass or fail. The messages
// differ in wording, so only the verdicts are compared.

// crossInput is a corpus case: a chart, its table (nil for none), and
// whether it breaks the spec, which both checkers must then report.
type crossInput struct {
	chart, table []byte
	bad          bool
}

// crossCase is one chart and its table (nil for none) for both checkers.
type crossCase struct {
	Name  string `json:"name"`
	Chart string `json:"chart"`
	Table string `json:"table,omitempty"`
}

// crossDriver runs hpcheck's check_spec on each case of a manifest and
// prints the violations of each, by name, as JSON.
const crossDriver = `import json, sys
sys.path.insert(0, sys.argv[1])
import hpcheck
with open(sys.argv[2], encoding='utf-8') as f:
    cases = json.load(f)
out = {}
for c in cases:
    with open(c['chart'], 'rb') as f:
        chart = f.read()
    table = None
    if c.get('table'):
        with open(c['table'], 'rb') as f:
            table = f.read()
    out[c['name']] = hpcheck.check_spec(chart, table)
sys.stdout.write(json.dumps(out))
`

// crossPython returns a Python 3.8+ interpreter, or "" when there is none
// (docs/wire_test.go's pythonCommand: python3 may be the Windows Store
// stub, so each candidate is run once).
func crossPython(ctx context.Context) string {
	for _, name := range []string{"python3", "python"} {
		path, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		if exec.CommandContext(ctx, path, "-c", "import sys; sys.exit(0 if sys.version_info >= (3, 8) else 1)").Run() == nil {
			return path
		}
	}
	return ""
}

// crossCorpus returns the charts and tables both checkers judge, keyed by
// name: each golden (and its standalone form), each conformance reference,
// mutations of a waterfall and of a two-series parts table, the sparse
// series charts and tables of sparseCorpus, the element charts and
// mutations of el_test.go, and, when
// HP_CROSSCHECK_DIR names a directory, every NAME.svg in it with
// NAME.table.html beside it when there is one (charts taken from a page,
// such as the gallery or variants exports).
func crossCorpus(t *testing.T) map[string]crossInput {
	t.Helper()
	corpus := map[string]crossInput{}
	add := func(name string, chart, table []byte, bad bool) {
		if _, dup := corpus[name]; dup {
			t.Fatalf("corpus case %q twice", name)
		}
		corpus[name] = crossInput{chart, table, bad}
	}
	for _, gc := range goldenCases {
		c := gc.chart()
		table, err := c.Table()
		if err != nil {
			t.Fatal(err)
		}
		add("golden/"+gc.name, mustRender(t, c), []byte(table), false)
		s := *c
		s.Standalone = true
		add("golden/"+gc.name+"/standalone", mustRender(t, &s), nil, false)
	}
	refs, err := filepath.Glob("../spec/conformance/*/*.svg")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range refs {
		chart := readFile(t, f)
		var table []byte
		if filepath.Base(f) == "chart.svg" {
			if b, err := os.ReadFile(filepath.Join(filepath.Dir(f), "table.html")); err == nil {
				table = b
			}
		}
		add("conformance/"+filepath.Base(filepath.Dir(f))+"/"+filepath.Base(f), chart, table, false)
	}

	// A waterfall and its table, then each mutation of one of them.
	c := &Chart{ID: "w", Marks: []Mark{Waterfall{
		Name: "Cash", X: Categories{"Open", "In", "Gap", "Close"},
		Y: []float64{100, 30, nan, nan}, Totals: []bool{true, false, false, true},
	}}}
	good := mustRender(t, c)
	tb, err := c.Table()
	if err != nil {
		t.Fatal(err)
	}
	table := string(tb)
	add("waterfall", good, []byte(table), false)
	for _, m := range []struct {
		name, from, to string
		bad            bool
	}{
		{"part cell differs", `<td>+30</td>`, `<td>+31</td>`, true},
		{"part cell missing", `<td>+30</td>`, `<td>` + missingCell + `</td>`, true},
		{
			"part cell empty", `<tr id="w-r-` + rowKeyOf(t, table, "Open") + `"><th scope="row">Open</th><td>` + missingCell + `</td>`,
			`<tr id="w-r-` + rowKeyOf(t, table, "Open") + `"><th scope="row">Open</th><td></td>`, true,
		},
		{"part cell a bare dash", `<td>+30</td>`, `<td>–</td>`, true},
		{"part label differs", `data-hp-part="Change"`, `data-hp-part="Delta"`, true},
		{"part label emptied", `data-hp-part="Change"`, `data-hp-part=""`, true},
		{"part column without scope", `<th scope="col" data-hp-part="Total">`, `<th data-hp-part="Total">`, true},
		{"part column a td", `<th scope="col" data-hp-part="Total">Total</th>`, `<td scope="col" data-hp-part="Total">Total</td>`, true},
		{"lost part column", `<th scope="col" data-hp-part="Total">`, `<th scope="col">`, true},
		{"extra cell", `<td>+30</td>`, `<td>+30</td><td>1</td>`, true},
		{"three head rows", `</thead>`, `<tr><th scope="col">x</th></tr><tr><th scope="col">y</th></tr></thead>`, true},
		{"two runs of part columns", `<th scope="col" data-hp-part="Total">`, `<th scope="col">Gap</th><th scope="col" data-hp-part="Total">`, true},
		{"one colgroup head", `<thead><tr><th scope="col">Step</th>`, `<thead><tr><th scope="col" rowspan="2">Step</th><th scope="colgroup" colspan="2">Cash</th></tr><tr>`, false},
		{"one colgroup head, colspan 02", `<thead><tr><th scope="col">Step</th>`, `<thead><tr><th scope="col" rowspan="2">Step</th><th scope="colgroup" colspan="02">Cash</th></tr><tr>`, true},
	} {
		if !strings.Contains(table, m.from) {
			t.Fatalf("%s: %q not in the table:\n%s", m.name, m.from, table)
		}
		add("waterfall/table/"+m.name, good, []byte(strings.Replace(table, m.from, m.to, 1)), m.bad)
	}
	for _, m := range []struct{ name, from, to string }{
		{"dash inside a value", `"Change +30; Total 130"`, `"Change –; Total 130"`},
		{"value differs", `"Change +30; Total 130"`, `"Change +30; Total 131"`},
		{"link id", `id="w-l-`, `id="w-x-`},
	} {
		if !bytes.Contains(good, []byte(m.from)) {
			t.Fatalf("%s: %q not in the chart", m.name, m.from)
		}
		add("waterfall/chart/"+m.name, bytes.Replace(good, []byte(m.from), []byte(m.to), 1), []byte(table), true)
	}
	loc := regexp.MustCompile(`id="w-l-[0-9a-f]{8}"`).FindIndex(good)
	if loc == nil {
		t.Fatal("no link id in the chart")
	}
	add("waterfall/chart/link key emptied", append(append(append([]byte(nil), good[:loc[0]]...), `id="w-l-"`...), good[loc[1]:]...), []byte(table), true)
	// A dash inside a part's value is formatting, not a missing part: the
	// value and its cell agree, so both checkers pass it.
	add("waterfall/dash as a minus sign",
		bytes.Replace(good, []byte(`"Change +30; Total 130"`), []byte(`"Change –30; Total 130"`), 1),
		[]byte(strings.Replace(table, `<td>+30</td>`, `<td>–30</td>`, 1)), false)
	add("waterfall/no table", good, nil, false)

	// Two series with parts need the two-row head (§3.8). No chart draws
	// them in this wave, so a plan of one waterfall is given a second
	// whose one drawn step has no link (TestPartsTableTwoSeries).
	p, err := newPlan(&Chart{ID: "w2", Marks: []Mark{Waterfall{
		Name: "A", X: Categories{"Open", "In", "Gap"}, Y: []float64{100, 30, nan}, Totals: []bool{true, false, false},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	b := *p.series[0]
	b.index, b.mark, b.slot, b.key, b.name, b.label = 1, 1, 2, "bkey", "B", "B"
	b.total = []float64{100, nan, nan}
	b.hi = []float64{100, nan, nan}
	// Clear the copied pixel positions of the steps B does not draw, or
	// B draws A's link again under the same id.
	b.pyHi = []float64{b.pyHi[0], nan, nan}
	b.pyLo = []float64{b.pyLo[0], nan, nan}
	p.series = append(p.series, &b)
	two, twoTable := p.render(), p.table()
	add("two series", two, []byte(twoTable), false)
	for _, m := range []struct{ name, from, to string }{
		{"colgroup too wide", `colspan="2">B`, `colspan="3">B`},
		{"colgroup too narrow", `colspan="2">A`, `colspan="1">A`},
		{"row heading spans one row", `rowspan="2">Step`, `>Step`},
		{"second-series part differs", `<td>100</td></tr>`, `<td>101</td></tr>`},
		{"one head row", `<th scope="colgroup" colspan="2">A</th><th scope="colgroup" colspan="2">B</th></tr><tr>`, ``},
	} {
		if !strings.Contains(twoTable, m.from) {
			t.Fatalf("%s: %q not in the table:\n%s", m.name, m.from, twoTable)
		}
		add("two series/"+m.name, two, []byte(strings.Replace(twoTable, m.from, m.to, 1)), true)
	}

	// Two box series with parts (W3), from samples and from summaries, and
	// their table: the two-row head of a real chart. Then mutations of the
	// box and median ids (§4.1) and of the parts table.
	bc := &Chart{ID: "bx", Marks: []Mark{
		Box{Name: "A", X: Categories{"eu", "us"}, Samples: [][]float64{{1, 2, 3, 4, 5, 6, 7, 8, 9, 40}, {2, 3, nan, 4, 5, 6}}},
		Box{Name: "B", X: Categories{"eu", "us"}, Stats: []BoxStats{{2, 4, 5, 7, 9}, {nan, 5, 6, 8, 10}}},
	}}
	boxes := mustRender(t, bc)
	bt, err := bc.Table()
	if err != nil {
		t.Fatal(err)
	}
	boxTable := string(bt)
	add("box", boxes, []byte(boxTable), false)
	add("box/no table", boxes, nil, false)
	for _, m := range []struct{ name, from, to string }{
		{"box id prefix", `id="bx-b-`, `id="bx-x-`},
		{"median id prefix", `id="bx-m-`, `id="bx-x-`},
		{"median with a box id", `id="bx-m-`, `id="bx-b-`},
		{"box value differs", `"Low 2; Q1 4; Median 5; Q3 7; High 9"`, `"Low 2; Q1 4; Median 6; Q3 7; High 9"`},
	} {
		if !bytes.Contains(boxes, []byte(m.from)) {
			t.Fatalf("%s: %q not in the chart", m.name, m.from)
		}
		add("box/chart/"+m.name, bytes.Replace(boxes, []byte(m.from), []byte(m.to), 1), []byte(boxTable), true)
	}
	for _, m := range []struct{ name, from, to string }{
		{"outliers cell differs", `<td>1 (40)</td>`, `<td>1 (41)</td>`},
		{"colgroup too wide", `colspan="7">A`, `colspan="8">A`},
		{"stats part label differs", `data-hp-part="High">High</th></tr>`, `data-hp-part="Top">High</th></tr>`},
		{"missing part written as a dash", `<td>` + missingCell + `</td>`, `<td>–</td>`},
	} {
		if !strings.Contains(boxTable, m.from) {
			t.Fatalf("%s: %q not in the table:\n%s", m.name, m.from, boxTable)
		}
		add("box/table/"+m.name, boxes, []byte(strings.Replace(boxTable, m.from, m.to, 1)), true)
	}

	// A candle with a moving average on a time axis (W3): mode x rows
	// whose candle values are parts and whose line values are plain, a
	// candle that is not drawn reading "–" beside the line, and a table of
	// part columns beside a plain column. Then mutations of the candle ids
	// (§4.1) and of the parts table.
	cc := &Chart{ID: "cd", Marks: []Mark{
		Candle{
			Name: "ACME", X: minutes(4, 10),
			Open: []float64{10, 11.5, nan, 10.5}, High: []float64{12, 12.5, 11, 11},
			Low: []float64{9.5, 10, 10, 10}, Close: []float64{11.5, 10.5, 10.5, 10.5},
		},
		Line{Name: "MA", X: minutes(4, 10), Y: []float64{10.5, 11, 11, 10.75}},
	}}
	candles := mustRender(t, cc)
	ct, err := cc.Table()
	if err != nil {
		t.Fatal(err)
	}
	candleTable := string(ct)
	add("candle", candles, []byte(candleTable), false)
	add("candle/no table", candles, nil, false)
	for _, m := range []struct{ name, from, to string }{
		{"candle id prefix", `id="cd-b-`, `id="cd-x-`},
		{"candle id of no series", `id="cd-b-4adf3eef-`, `id="cd-b-00000000-`},
		{"candle value differs", `"Open 11.5; High 12.5; Low 10; Close 10.5; Change −1"`, `"Open 11.5; High 12.5; Low 10; Close 10.5; Change −2"`},
	} {
		if !bytes.Contains(candles, []byte(m.from)) {
			t.Fatalf("%s: %q not in the chart", m.name, m.from)
		}
		add("candle/chart/"+m.name, bytes.Replace(candles, []byte(m.from), []byte(m.to), 1), []byte(candleTable), true)
	}
	for _, m := range []struct{ name, from, to string }{
		{"change cell differs", `<td>+1.5</td>`, `<td>+1.6</td>`},
		{"part label differs", `data-hp-part="Close">Close</th>`, `data-hp-part="Last">Close</th>`},
		{"missing part written as a dash", `<td>` + missingCell + `</td>`, `<td>–</td>`},
		{"line cell differs", `<td>10.75</td>`, `<td>10.5</td>`},
	} {
		if !strings.Contains(candleTable, m.from) {
			t.Fatalf("%s: %q not in the table:\n%s", m.name, m.from, candleTable)
		}
		add("candle/table/"+m.name, candles, []byte(strings.Replace(candleTable, m.from, m.to, 1)), true)
	}

	// Bubbles (W4): the bubble-xy fixture's chart plus a plain dot, whose
	// point table has a run of two part columns (the y value and the
	// size) shared by every series, a plain dot's size cell missing. Then
	// mutations of its cells, its head and its values.
	bub := bubbleChart()
	bub.Marks = append(bub.Marks, Dot{Name: "plain", X: Floats{9}, Y: []float64{20}})
	bubbles := mustRender(t, bub)
	bubT, err := bub.Table()
	if err != nil {
		t.Fatal(err)
	}
	bubTable := string(bubT)
	add("bubble", bubbles, []byte(bubTable), false)
	add("bubble/no table", bubbles, nil, false)
	for _, m := range []struct {
		name, from, to string
		bad            bool
	}{
		{"size cell differs", `<td>200</td>`, `<td>201</td>`, true},
		{"y cell differs", `<td>42</td>`, `<td>43</td>`, true},
		{"size cell missing", `<td>200</td>`, `<td>` + missingCell + `</td>`, true},
		{"size cell a bare dash", `<td>200</td>`, `<td>–</td>`, true},
		{"plain size cell filled", `<td>20</td><td>` + missingCell + `</td>`, `<td>20</td><td>0</td>`, true},
		{"size label differs", `data-hp-part="Requests">`, `data-hp-part="Load">`, true},
		{"y part given a label", `data-hp-part="">Y`, `data-hp-part="Y">Y`, true},
		{"lost size part column", `<th scope="col" data-hp-part="Requests">`, `<th scope="col">`, true},
		{"extra cell", `<td>200</td>`, `<td>200</td><td>1</td>`, true},
		// Labels come from data-hp-part, not the head's text.
		{"size head text differs", `>Requests</th>`, `>Load</th>`, false},
	} {
		if !strings.Contains(bubTable, m.from) {
			t.Fatalf("%s: %q not in the table:\n%s", m.name, m.from, bubTable)
		}
		add("bubble/table/"+m.name, bubbles, []byte(strings.Replace(bubTable, m.from, m.to, 1)), m.bad)
	}
	for _, m := range []struct{ name, from, to string }{
		{"value differs", `"42; Requests 200"`, `"42; Requests 201"`},
		{"missing size written as a dash", `"42; Requests 200"`, `"42; Requests –"`},
		{"size part dropped", `"42; Requests 200"`, `"42"`},
	} {
		if !bytes.Contains(bubbles, []byte(m.from)) {
			t.Fatalf("%s: %q not in the chart", m.name, m.from)
		}
		add("bubble/chart/"+m.name, bytes.Replace(bubbles, []byte(m.from), []byte(m.to), 1), []byte(bubTable), true)
	}
	// A size written "Requests –" in both the value and its cell: the cell
	// joins back, but a missing part is left out, never a dash (§3.5).
	add("bubble/size written as Requests –",
		bytes.Replace(bubbles, []byte(`"42; Requests 200"`), []byte(`"42; Requests –"`), 1),
		[]byte(strings.Replace(bubTable, `<td>200</td>`, `<td>`+missingCell+`</td>`, 1)), true)

	// Dots drawn as symbols (§3.3): changes to their d.
	symbols := readFile(t, "../spec/conformance/dot-symbols-xy/chart.svg")
	for _, m := range symbolMutations {
		add("symbols/"+m.name, mutateSymbols(symbols, m.re, m.with), nil, m.bad)
	}

	// Annotations (W13): mutations of the annotations-linear reference that
	// break the g.hp-annot rule (§3.3: a child of the root, before
	// g.hp-marks, clipped by the plot clip, no transform on it, in it or
	// above an hp-xa element) or the -a- ids (§4.1).
	annots := readFile(t, "../spec/conformance/annotations-linear/chart.svg")
	group := regexp.MustCompile(`<g class="hp-annot"[^>]*>(?:[^<]|<[^/]|</[^g])*</g>`).Find(annots)
	if group == nil {
		t.Fatal("no g.hp-annot in the annotations-linear reference")
	}
	ruleIDs := regexp.MustCompile(`<line id="(al-a-[0-9a-f]{8})"`).FindAllSubmatch(annots, 2)
	if len(ruleIDs) < 2 {
		t.Fatal("fewer than two rule ids in the annotations-linear reference")
	}
	for _, m := range []struct{ name, from, to string }{
		{"no clip", `<g class="hp-annot" clip-path="url(#al-clip)"`, `<g class="hp-annot"`},
		{"another clip", `<g class="hp-annot" clip-path="url(#al-clip)"`, `<g class="hp-annot" clip-path="url(#al-other)"`},
		{"transform on the group", `<g class="hp-annot"`, `<g class="hp-annot" transform="translate(1,0)"`},
		{"transform on a rule", `<line id="` + string(ruleIDs[0][1]) + `"`, `<line transform="translate(1,0)" id="` + string(ruleIDs[0][1]) + `"`},
		{"transform above a label", `<g class="hp-labels" aria-hidden="true">`, `<g class="hp-labels" aria-hidden="true" transform="translate(1,0)">`},
		{"id prefix", `id="` + string(ruleIDs[0][1]) + `"`, `id="al-x-` + string(ruleIDs[0][1][5:]) + `"`},
		{"id key emptied", `id="` + string(ruleIDs[0][1]) + `"`, `id="al-a-"`},
		{"id twice", `id="` + string(ruleIDs[1][1]) + `"`, `id="` + string(ruleIDs[0][1]) + `"`},
		{"after the marks", string(group) + `<g class="hp-marks"`, `<g class="hp-marks"`},
		{"not a child of the root", string(group), `<g>` + string(group) + `</g>`},
	} {
		if !bytes.Contains(annots, []byte(m.from)) {
			t.Fatalf("annotations/%s: %q not in the chart", m.name, m.from)
		}
		bad := bytes.Replace(annots, []byte(m.from), []byte(m.to), 1)
		if m.name == "after the marks" {
			bad = bytes.Replace(bad, []byte(`<g class="hp-labels"`), append(append([]byte(nil), group...), `<g class="hp-labels"`...), 1)
		}
		add("annotations/"+m.name, bad, nil, true)
	}

	// Series over the axes and rules (§3.3): the above-time reference's
	// frame-a, and mutations that break the rules of
	// g.hp-marks.hp-above (a child of the root straight before
	// g.hp-labels, after the first g.hp-marks, with the plot's clip, no
	// transform, only series groups, at most one) or that put
	// g.hp-overlay after it.
	above := readFile(t, "../spec/conformance/above-time/frame-a.svg")
	aboveGroup := regexp.MustCompile(`<g class="hp-marks hp-above"[^>]*>.*?</g></g>`).Find(above)
	if aboveGroup == nil {
		t.Fatal("no g.hp-marks.hp-above in the above-time reference")
	}
	aboveOpen := `<g class="hp-marks hp-above" clip-path="url(#ab-clip)">`
	aboveWithout := bytes.Replace(above, aboveGroup, nil, 1)
	overlay := `<g class="hp-overlay" clip-path="url(#ab-clip)" aria-hidden="true"></g>`
	for _, m := range []struct {
		name     string
		in       []byte
		from, to string
	}{
		{"no clip", above, aboveOpen, `<g class="hp-marks hp-above">`},
		{"another clip", above, aboveOpen, `<g class="hp-marks hp-above" clip-path="url(#ab-other)">`},
		{"transform on the group", above, aboveOpen, `<g class="hp-marks hp-above" clip-path="url(#ab-clip)" transform="translate(1,0)">`},
		{"wrapped in a g", above, string(aboveGroup), "<g>" + string(aboveGroup) + "</g>"},
		{"before the x axis", aboveWithout, `<g class="hp-axis hp-axis-x"`, string(aboveGroup) + `<g class="hp-axis hp-axis-x"`},
		{"before the first g.hp-marks", aboveWithout, `<g class="hp-marks" `, string(aboveGroup) + `<g class="hp-marks" `},
		{"a circle child", above, aboveOpen, aboveOpen + `<circle cx="1" cy="1" r="1"/>`},
		{"two groups", above, string(aboveGroup), string(aboveGroup) + strings.Replace(string(aboveGroup), `id="ab-s-`, `id="ab-t-`, 1)},
		{"an overlay after it", above, string(aboveGroup), string(aboveGroup) + overlay},
	} {
		if !bytes.Contains(m.in, []byte(m.from)) {
			t.Fatalf("above/%s: %q not in the chart", m.name, m.from)
		}
		add("above/"+m.name, bytes.Replace(m.in, []byte(m.from), []byte(m.to), 1), nil, true)
	}

	// Point keys (§3.5): the dot-keys-xy reference, whose rows carry p,
	// and mutations that write a p that is not a string, or a p in mode
	// x; an empty p is a string, and allowed.
	keyed := readFile(t, "../spec/conformance/dot-keys-xy/chart.svg")
	keyedTable := readFile(t, "../spec/conformance/dot-keys-xy/table.html")
	for _, m := range []struct {
		name, from, to string
		bad            bool
	}{
		{"a number", `"p":"ev-1"`, `"p":1`, true},
		{"null", `"p":"ev-1"`, `"p":null`, true},
		{"an object", `"p":"ev-1"`, `"p":{"id":"ev-1"}`, true},
		{"an empty string", `"p":"ev-1"`, `"p":""`, false},
	} {
		if !bytes.Contains(keyed, []byte(m.from)) {
			t.Fatalf("keys/%s: %q not in the chart", m.name, m.from)
		}
		add("keys/"+m.name, bytes.Replace(keyed, []byte(m.from), []byte(m.to), 1), keyedTable, m.bad)
	}
	lineX := readFile(t, "../spec/conformance/line-time/chart.svg")
	rowKey := []byte(`"k":"2026-03-03T14:00:00Z",`)
	if !bytes.Contains(lineX, rowKey) {
		t.Fatal("keys/mode x: no row key in the line-time reference")
	}
	add("keys/mode x", bytes.Replace(lineX, rowKey, append(append([]byte(nil), rowKey...), `"p":"e",`...), 1), nil, true)

	// Entry keys (§3.5): the bar-keys-band reference, whose entries carry
	// point keys, and mutations that write a key that is not a non-empty
	// string, an element past it, or a key on an entry of mode xy.
	band := readFile(t, "../spec/conformance/bar-keys-band/chart.svg")
	bandTable := readFile(t, "../spec/conformance/bar-keys-band/table.html")
	for _, m := range []struct {
		name, from, to string
		bad            bool
	}{
		{"a number", `"3","n1"]`, `"3",1]`, true},
		{"null", `"3","n1"]`, `"3",null]`, true},
		{"an empty string", `"3","n1"]`, `"3",""]`, true},
		{"a 5th element", `"3","n1"]`, `"3","n1","x"]`, true},
		{"a key on an entry that had none", `[3,"West","2"]`, `[3,"West","2","w1"]`, false},
	} {
		if !bytes.Contains(band, []byte(m.from)) {
			t.Fatalf("entry keys/%s: %q not in the chart", m.name, m.from)
		}
		add("entry keys/"+m.name, bytes.Replace(band, []byte(m.from), []byte(m.to), 1), bandTable, m.bad)
	}
	const xyEntry = `[1,"Shots","10"]`
	if !bytes.Contains(keyed, []byte(xyEntry)) {
		t.Fatalf("entry keys/mode xy: %q not in the chart", xyEntry)
	}
	add("entry keys/mode xy", bytes.Replace(keyed, []byte(xyEntry), []byte(`[1,"Shots","10","ev-1"]`), 1), keyedTable, true)

	// Keyboard order (§3.5): the keyorder-xy reference, whose payload
	// carries ko, and mutations that write a ko other than "y" or
	// "y-desc", or a ko in mode x.
	ordered := readFile(t, "../spec/conformance/keyorder-xy/chart.svg")
	orderedTable := readFile(t, "../spec/conformance/keyorder-xy/table.html")
	const ko = `,"ko":"y-desc"`
	if !bytes.Contains(ordered, []byte(ko)) {
		t.Fatalf("keyorder: %q not in the chart", ko)
	}
	for _, m := range []struct {
		name, to string
		bad      bool
	}{
		{"y", `,"ko":"y"`, false},
		{"y escaped", `,"ko":"y"`, false},
		{"none", ``, false},
		{"x", `,"ko":"x"`, true},
		{"empty", `,"ko":""`, true},
		{"upper case", `,"ko":"Y-DESC"`, true},
		{"a number", `,"ko":1`, true},
		{"null", `,"ko":null`, true},
		{"an array", `,"ko":["y"]`, true},
	} {
		add("keyorder/"+m.name, bytes.Replace(ordered, []byte(ko), []byte(m.to), 1), orderedTable, m.bad)
	}
	lineMode := []byte(`{"mode":"x",`)
	if !bytes.Contains(lineX, lineMode) {
		t.Fatal("keyorder/mode x: no mode x payload in the line-time reference")
	}
	add("keyorder/mode x", bytes.Replace(lineX, lineMode, []byte(`{"mode":"x","ko":"y",`), 1), nil, true)

	// Log axes (§4.2): the log-y and log-x references, and mutations of
	// their domains and row keys.
	for name, muts := range logMutations {
		chart := readFile(t, "../spec/conformance/"+name+"/chart.svg")
		table := readFile(t, "../spec/conformance/"+name+"/table.html")
		add(name, chart, table, false)
		for _, m := range muts {
			if !bytes.Contains(chart, []byte(m.from)) {
				t.Fatalf("%s/%s: %q not in the chart", name, m.name, m.from)
			}
			add(name+"/"+m.name, bytes.Replace(chart, []byte(m.from), []byte(m.to), 1), nil, true)
		}
	}

	// Sparse series (§3.5) and the table's series order (§3.8): charts
	// whose rows leave series out, with series groups drawn in reverse,
	// heads that name the series or not, and tables paired by position or
	// with sparse series' cells swapped.
	for _, c := range sparseCorpus(t) {
		add("sparse/"+c.name, c.chart, c.table, c.want != "")
	}

	// Hover mode el: charts whose targets lie inside and outside the series
	// groups, then each mutation of el_test.go.
	for name, c := range map[string]*Chart{
		"pie": pieMutationChart(), "bands": bandsChart(), "horizontal": rowsChart(), "funnel": funnelChart(1200, 480, 0, 31),
		"treemap": treemapMutationChart(), "heatmap": heatmapMutationChart(),
		"radar": radarChart([]float64{3, nan, 5}, []float64{1, 2, 3}), "units": unitsChart(10, []float64{37, 3}, []float64{nan, 52}),
	} {
		table, err := c.Table()
		if err != nil {
			t.Fatal(err)
		}
		add("el/"+name, mustRender(t, c), []byte(table), false)
	}
	bandsKY, bandsKYTable := sparseBandsKY(t)
	add("el/bands with a ky", bandsKY, bandsKYTable, false)
	add("el/bands with a ky, a value", bandsKY, bytes.Replace(bandsKYTable, []byte("<td>30</td>"), []byte("<td>31</td>"), 1), true)
	add("el/treemap, one row header", mustRender(t, treemapMutationChart()), oneRowHeader(t), false)
	for _, m := range elMutations {
		chart, table := mutateEl(t, m)
		add("el/"+m.name, chart, table, m.want != "")
	}

	// A bullet's ranges and the ids of targets.
	for _, tc := range rangeCases(t) {
		add("ranges/"+tc.name, tc.b, nil, tc.want != "")
	}

	// Dumbbells: the ids of their dots and links, and a table whose corner
	// has the name of a series.
	for _, tc := range dumbbellCases(t) {
		add("dumbbell/"+tc.name, tc.b, tc.table, tc.want != "")
	}

	if dir := os.Getenv("HP_CROSSCHECK_DIR"); dir != "" {
		files, err := filepath.Glob(filepath.Join(dir, "*.svg"))
		if err != nil {
			t.Fatal(err)
		}
		if len(files) == 0 {
			t.Fatalf("HP_CROSSCHECK_DIR=%s holds no .svg files", dir)
		}
		for _, f := range files {
			var table []byte
			if b, err := os.ReadFile(strings.TrimSuffix(f, ".svg") + ".table.html"); err == nil {
				table = b
			}
			add("dir/"+filepath.Base(f), readFile(t, f), table, false)
		}
	}
	return corpus
}

// rowKeyOf returns the row key of the table row headed by category.
func rowKeyOf(t *testing.T, table, category string) string {
	t.Helper()
	m := regexp.MustCompile(`<tr id="w-r-([0-9a-f]{8})"><th scope="row">` + regexp.QuoteMeta(category) + `</th>`).FindStringSubmatch(table)
	if m == nil {
		t.Fatalf("no row %q in the table:\n%s", category, table)
	}
	return m[1]
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestCheckersAgree runs checkSpec and hpcheck's check_spec on one corpus
// and requires the same verdict, and the expected one, on every case
// (plan W2: "cross-checks both table checkers on one corpus"). It needs
// Python 3.8 or later and is skipped without one, and under -short.
func TestCheckersAgree(t *testing.T) {
	if testing.Short() {
		t.Skip("runs Python")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	py := crossPython(ctx)
	if py == "" {
		t.Skip("no Python 3.8+ on PATH")
	}
	corpus := crossCorpus(t)
	dir := t.TempDir()
	names := make([]string, 0, len(corpus))
	for name := range corpus {
		names = append(names, name)
	}
	sort.Strings(names)
	var cases []crossCase
	for i, name := range names {
		c := crossCase{Name: name, Chart: filepath.Join(dir, "c"+strconv.Itoa(i)+".svg")}
		if err := os.WriteFile(c.Chart, corpus[name].chart, 0o644); err != nil {
			t.Fatal(err)
		}
		if corpus[name].table != nil {
			c.Table = filepath.Join(dir, "t"+strconv.Itoa(i)+".html")
			if err := os.WriteFile(c.Table, corpus[name].table, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		cases = append(cases, c)
	}
	manifest, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}
	for file, b := range map[string][]byte{"cases.json": manifest, "driver.py": []byte(crossDriver)} {
		if err := os.WriteFile(filepath.Join(dir, file), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	hp, err := filepath.Abs("../spec/hpcheck")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, py, filepath.Join(dir, "driver.py"), hp, filepath.Join(dir, "cases.json"))
	cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8", "PYTHONDONTWRITEBYTECODE=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("hpcheck driver: %v\n%s", err, stderr.Bytes())
	}
	var pyReports map[string][]string
	if err := json.Unmarshal(out, &pyReports); err != nil {
		t.Fatalf("hpcheck driver output: %v\n%s", err, out)
	}
	fails := 0
	for _, name := range names {
		in := corpus[name]
		goReport := checkSpec(in.chart, in.table)
		pyReport, ok := pyReports[name]
		if !ok {
			t.Errorf("%s: hpcheck gave no verdict", name)
			continue
		}
		if len(goReport) > 0 {
			fails++
		}
		if (len(goReport) > 0) != in.bad {
			t.Errorf("%s: checkSpec says bad=%v, the case expects bad=%v: %q", name, len(goReport) > 0, in.bad, goReport)
		}
		if (len(goReport) == 0) != (len(pyReport) == 0) {
			t.Errorf("%s: the checkers disagree\ncheckSpec: %q\nhpcheck:   %q", name, goReport, pyReport)
		}
	}
	// The corpus must hold both verdicts, or agreement says nothing.
	if fails == 0 || fails == len(names) {
		t.Errorf("%d of %d cases fail: the corpus needs passing and failing cases", fails, len(names))
	}
	t.Logf("%d cases, %d failing in both checkers", len(names), fails)
}
