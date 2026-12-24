package plot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// tipsPayload matches the tooltip payload, which OmitMissing alone may
// change.
var tipsPayload = regexp.MustCompile(`<metadata class="hp-tips">.*?</metadata>`)

// bandTitles matches the title of a row band, which says what its row does.
var bandTitles = regexp.MustCompile(`pointer-events="all"><title>.*?</title>`)

// withOmitMissing returns a copy of c whose Dots set OmitMissing to omit.
func withOmitMissing(c *Chart, omit bool) *Chart {
	out := *c
	out.Marks = slices.Clone(c.Marks)
	for i, m := range out.Marks {
		if d, ok := m.(Dot); ok {
			d.OmitMissing = omit
			out.Marks[i] = d
		}
	}
	return &out
}

// tipEntries decodes the entries of each row of out's tooltip payload.
func tipEntries(t *testing.T, out []byte) [][]tipEntry {
	t.Helper()
	m := tipsPayload.Find(out)
	if m == nil {
		t.Fatal("no hp-tips payload")
	}
	var w struct {
		Rows []struct {
			V [][3]any `json:"v"`
		} `json:"rows"`
	}
	m = bytes.TrimSuffix(bytes.TrimPrefix(m, []byte(`<metadata class="hp-tips">`)), []byte("</metadata>"))
	if err := json.Unmarshal(m, &w); err != nil {
		t.Fatalf("payload: %v", err)
	}
	rows := make([][]tipEntry, len(w.Rows))
	for i, r := range w.Rows {
		rows[i] = []tipEntry{}
		for _, e := range r.V {
			rows[i] = append(rows[i], tipEntry{int(e[0].(float64)), e[1].(string), e[2].(string), ""})
		}
	}
	return rows
}

// checkRows compares tooltip rows with want, heading, names and values.
func checkRows(t *testing.T, got, want []tipRead) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d tooltip rows %+v, want %d %+v", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i].t != want[i].t || !slices.Equal(got[i].names, want[i].names) || !slices.Equal(got[i].values, want[i].values) {
			t.Errorf("tooltip row %d %+v, want %+v", i, got[i], want[i])
		}
	}
}

// TestDotOmitMissingGoldens checks every golden chart with its Dots'
// OmitMissing false (no byte changes, the goldens themselves) and true:
// the table and every byte outside the tooltip payload stay the same,
// each row lists exactly what it listed before less the "–" entries of
// the Dots, in the same order (in mode xy nothing changes at all), every
// row keeps at least one entry, and the chart and its table stay within
// the spec.
func TestDotOmitMissingGoldens(t *testing.T) {
	for _, tc := range goldenCases {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.chart()
			dots := map[string]bool{}
			for _, m := range c.Marks {
				if d, ok := m.(Dot); ok {
					dots[tipName(d.Name)] = true
				}
			}
			base := mustRender(t, c)
			if off := mustRender(t, withOmitMissing(c, false)); !bytes.Equal(off, base) {
				t.Fatalf("OmitMissing false changed the output:\n%s\n%s", base, off)
			}
			on := withOmitMissing(c, true)
			out, table := renderChecked(t, on)
			if tb := mustTable(t, c); table != tb {
				t.Errorf("OmitMissing changed the table:\n%s\n%s", tb, table)
			}
			data := func(b []byte) []byte { return bandTitles.ReplaceAll(tipsPayload.ReplaceAll(b, nil), nil) }
			if a, b := data(base), data(out); !bytes.Equal(a, b) {
				t.Errorf("OmitMissing changed the chart outside its tooltip payload:\n%s\n%s", a, b)
			}
			var want []tipRead
			for _, r := range tipReads(t, base) {
				w := tipRead{t: r.t}
				for i, name := range r.names {
					if dots[name] && r.values[i] == missing {
						continue
					}
					w.names = append(w.names, name)
					w.values = append(w.values, r.values[i])
				}
				want = append(want, w)
			}
			got := tipReads(t, out)
			checkRows(t, got, want)
			for i, r := range got {
				if len(r.names) == 0 {
					t.Errorf("row %d %q lists no series", i, r.t)
				}
			}
			if len(dots) > 0 && strings.Contains(string(base), `"mode":"xy"`) && !bytes.Equal(base, out) {
				t.Errorf("OmitMissing changed a mode xy chart:\n%s\n%s", base, out)
			}
		})
	}
}

// goalFlow is Puckdelta's chart: a game's shot flow with two sparse
// goal-marker series, which read no value (ValueFormat "") and draw no
// label (LabelFormat ""), so their tooltip entries carry the scorer
// alone.
func goalFlow(omit bool) *Chart {
	none := func(int, float64) string { return "" }
	noLabel := func(int, string) string { return "" }
	return &Chart{ID: "flow", Width: 480, Height: 200, Marks: []Mark{
		Area{Name: "Shots", X: Floats{0, 10, 20, 30, 40}, Y: []float64{0, 6, 11, 19, 24}},
		Dot{
			Name: "UTA goals", X: Floats{10, 30}, Y: []float64{6, 19},
			Labels: []string{"Keller P1 10:00", "Guenther P2 10:00"}, LabelFormat: noLabel, ValueFormat: none,
			OmitMissing: omit,
		},
		Dot{
			Name: "WPG goals", X: Floats{30}, Y: []float64{19},
			Labels: []string{"Connor P2 10:00"}, LabelFormat: noLabel, ValueFormat: none,
			OmitMissing: omit,
		},
	}}
}

// TestDotOmitMissingGoalFlow checks mode x: a row leaves out each goal
// series with no point at its x and keeps those with one, in series
// order; the table keeps both columns and their missing cells; and
// without OmitMissing every row lists every series, as before.
func TestDotOmitMissingGoalFlow(t *testing.T) {
	out, table := renderChecked(t, goalFlow(true))
	checkRows(t, tipReads(t, out), []tipRead{
		{"0", []string{"Shots"}, []string{"0"}},
		{"10", []string{"Shots", "UTA goals · Keller P1 10:00"}, []string{"6", ""}},
		{"20", []string{"Shots"}, []string{"11"}},
		{"30", []string{"Shots", "UTA goals · Guenther P2 10:00", "WPG goals · Connor P2 10:00"}, []string{"19", "", ""}},
		{"40", []string{"Shots"}, []string{"24"}},
	})
	wantCells := [][]string{
		{"", "0", "0", missing, missing},
		{"Keller P1 10:00", "10", "6", "", missing},
		{"", "20", "11", missing, missing},
		{"Guenther P2 10:00, Connor P2 10:00", "30", "19", "", ""},
		{"", "40", "24", missing, missing},
	}
	if got := tableCells(table); !slices.EqualFunc(got, wantCells, slices.Equal) {
		t.Errorf("table cells %q, want %q\n%s", got, wantCells, table)
	}
	offOut, offTable := renderChecked(t, goalFlow(false))
	if offTable != table {
		t.Errorf("OmitMissing changed the table:\n%s\n%s", offTable, table)
	}
	for i, r := range tipReads(t, offOut) {
		if len(r.names) != 3 {
			t.Errorf("without OmitMissing, row %d lists %q", i, r.names)
		}
	}
	if !strings.Contains(string(out), `{"t":"20","k":"20","v":[[1,"Shots","11"]]}`) {
		t.Errorf("no row of the Shots alone:\n%s", out)
	}
}

// TestDotOmitMissingMixed checks that OmitMissing is per series: a Dot
// without it still lists "–" where it has no point, beside one with it,
// and points that are not plotted (a NaN y, a NaN x, a bubble without a
// size) count as no point.
func TestDotOmitMissingMixed(t *testing.T) {
	c := &Chart{ID: "c", Marks: []Mark{
		Line{Name: "Rate", X: Floats{1, 2, 3, 4}, Y: []float64{5, 6, 7, 8}},
		Dot{Name: "Kept", X: Floats{1}, Y: []float64{5}},
		Dot{Name: "Sparse", X: Floats{1, 2, math.NaN(), 4}, Y: []float64{math.NaN(), 6, 7, 8}, OmitMissing: true},
		Dot{Name: "Sized", X: Floats{2, 3}, Y: []float64{6, 7}, Size: []float64{1, math.NaN()}, OmitMissing: true},
	}}
	out, _ := renderChecked(t, c)
	checkRows(t, tipReads(t, out), []tipRead{
		{"1", []string{"Rate", "Kept"}, []string{"5", "5"}},
		{"2", []string{"Rate", "Kept", "Sparse", "Sized"}, []string{"6", missing, "6", "6; Size 1"}},
		{"3", []string{"Rate", "Kept"}, []string{"7", missing}},
		{"4", []string{"Rate", "Kept", "Sparse"}, []string{"8", missing, "8"}},
	})
}

// TestDotOmitMissingBand checks mode band: a Dot over bars is left out of
// the categories where it has no point, while a Bar, which has no such
// field, still lists "–" where its value is missing, so a band row always
// has an entry and the empty row the spec allows never occurs here.
func TestDotOmitMissingBand(t *testing.T) {
	cats := Categories{"Mon", "Tue", "Wed"}
	c := &Chart{ID: "c", Marks: []Mark{
		Bar{Name: "Deploys", X: cats, Y: []float64{3, math.NaN(), 5}},
		Dot{Name: "Incidents", X: Categories{"Mon"}, Y: []float64{2}, Labels: []string{"outage"}, OmitMissing: true},
	}}
	out, table := renderChecked(t, c)
	checkRows(t, tipReads(t, out), []tipRead{
		{"Mon", []string{"Deploys", "Incidents · outage"}, []string{"3", "2"}},
		{"Tue", []string{"Deploys"}, []string{missing}},
		{"Wed", []string{"Deploys"}, []string{"5"}},
	})
	wantCells := [][]string{{"outage", "Mon", "3", "2"}, {"", "Tue", missing, missing}, {"", "Wed", "5", missing}}
	if got := tableCells(table); !slices.EqualFunc(got, wantCells, slices.Equal) {
		t.Errorf("table cells %q, want %q\n%s", got, wantCells, table)
	}
}

// TestDotOmitMissingXY checks that a chart of only dots (mode xy), whose
// rows list only their point's own series, is unchanged by OmitMissing.
func TestDotOmitMissingXY(t *testing.T) {
	c := &Chart{ID: "c", Marks: []Mark{
		Dot{Name: "A", X: Floats{1, 2, 3}, Y: []float64{1, math.NaN(), 3}},
		Dot{Name: "B", X: Floats{2}, Y: []float64{2}, Size: []float64{4}},
	}}
	a, ta := renderChecked(t, c)
	b, tb := renderChecked(t, withOmitMissing(c, true))
	if !bytes.Equal(a, b) || ta != tb {
		t.Errorf("OmitMissing changed a chart of only dots:\n%s\n%s", a, b)
	}
}

// TestSpecCheckOmittedEntries checks that the spec checks accept rows
// that leave a series out (§3.5), down to a row with no entries (which
// the reference never writes, as each row keeps a series without
// OmitMissing), and still catch what the relaxation
// must not let through: a left-out series whose table cell holds a
// value, series listed twice or in another order, and more entries than
// series.
func TestSpecCheckOmittedEntries(t *testing.T) {
	c := goalFlow(true)
	out, table := renderChecked(t, c)
	const at20 = `{"t":"20","k":"20","v":[[1,"Shots","11"]]}`
	const at30 = `[[1,"Shots","19"],[2,"UTA goals · Guenther P2 10:00",""],[3,"WPG goals · Connor P2 10:00",""]]`
	for _, s := range []string{at20, at30} {
		if !strings.Contains(string(out), s) {
			t.Fatalf("no %s in\n%s", s, out)
		}
	}
	for _, tt := range []struct {
		name         string
		chart, table [2]string // old, new
		want         string
	}{
		{
			"a left-out series with a value in the table",
			[2]string{},
			[2]string{"<td>11</td>" + missingTD, "<td>11</td><td>3</td>"},
			`holds ["11" "3" "–"], but its metadata row ["11" "–" "–"]`,
		},
		{
			// A server that pairs a short row with the columns by
			// position: the left-out series' cells are dropped.
			"a short table row",
			[2]string{},
			[2]string{"<td>11</td>" + missingTD + missingTD, "<td>11</td>"},
			`holds ["11"], but its metadata row ["11" "–" "–"]`,
		},
		{
			// The same server, with a short row of [Shots, UTA goals]
			// put in the Shots and WPG goals columns.
			"a value in another series' column",
			[2]string{},
			[2]string{"<td>6</td><td></td>" + missingTD, "<td>6</td>" + missingTD + "<td></td>"},
			`holds ["6" "–" ""], but its metadata row ["6" "" "–"]`,
		},
		{
			"a row with no entries",
			[2]string{at20, `{"t":"20","k":"20","v":[]}`},
			[2]string{"<td>11</td>", missingTD},
			"",
		},
		{
			"a series listed twice",
			[2]string{at30, `[[1,"Shots","19"],[1,"Shots","19"],[3,"WPG goals · Connor P2 10:00",""]]`},
			[2]string{},
			"§3.5: row 3 lists slot 1 twice",
		},
		{
			"series in another order",
			[2]string{at30, `[[2,"UTA goals · Guenther P2 10:00",""],[1,"Shots","19"],[3,"WPG goals · Connor P2 10:00",""]]`},
			[2]string{},
			"§3.5: row 3 lists slot 2 before slot 1, another row the other way round",
		},
		{
			"more entries than series",
			[2]string{at30, `[[1,"Shots","19"],[2,"UTA goals · Guenther P2 10:00",""],[3,"WPG goals · Connor P2 10:00",""],[3,"WPG goals · Connor P2 10:00",""]]`},
			[2]string{},
			"§3.5: row 3 lists 4 series, want at most 3",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			o, tab := string(out), table
			if tt.chart[0] != "" {
				o = strings.Replace(o, tt.chart[0], tt.chart[1], 1)
			}
			if tt.table[0] != "" {
				if !strings.Contains(tab, tt.table[0]) {
					t.Fatalf("no %s in\n%s", tt.table[0], tab)
				}
				tab = strings.Replace(tab, tt.table[0], tt.table[1], 1)
			}
			v := checkSpec([]byte(o), []byte(tab))
			if tt.want == "" && len(v) > 0 {
				t.Errorf("violations %q, want none", v)
			}
			if tt.want != "" && !slices.ContainsFunc(v, func(m string) bool { return strings.Contains(m, tt.want) }) {
				t.Errorf("violations %q, want %q", v, tt.want)
			}
		})
	}
}

// missingTD is a table cell in the missing form.
const missingTD = "<td>" + missingCell + "</td>"

// sparseCase is a chart with sparse series and a table for it: want is
// "" when the two pass the spec checks, else text a violation holds.
type sparseCase struct {
	name         string
	chart, table []byte
	want         string
}

// sparseCorpus returns charts with sparse series, whose rows leave series
// out (§3.5), and tables for them that the series order checks of §3.8
// must pass or catch: goalFlow (UTA's goals at 10 and 30, WPG's at 30);
// the same with WPG's goal at 20, so that no row lists both goal series;
// the same with no UTA goal (every game until both teams score); and the
// most a chart may hold, one series in every row and seven sparse
// markers, never two in a row, which 5,040 orders keep. The series
// groups' document order is not pinned, so some charts draw them in
// reverse. A head that names each series fixes the columns' order; a
// head that does not ("unnamed") leaves it to the search for an order
// the rows allow, which cannot tell a sparse series' column from
// another's. TestSpecCheckSeriesOrder runs checkSpec on it, and
// TestCheckersAgree both checkers.
func sparseCorpus(t *testing.T) []sparseCase {
	t.Helper()
	var cases []sparseCase
	add := func(name string, chart []byte, table, want string) {
		cases = append(cases, sparseCase{name, chart, []byte(table), want})
	}
	rep := func(s, from, to string) string {
		t.Helper()
		if !strings.Contains(s, from) {
			t.Fatalf("no %s in\n%s", from, s)
		}
		return strings.Replace(s, from, to, 1)
	}
	const heads = `<th scope="col">UTA goals</th><th scope="col">WPG goals</th>`
	unname := func(table string) string {
		return rep(table, heads, `<th scope="col">Home</th><th scope="col">Away</th>`)
	}
	// A row's goal cells, and the same swapped.
	r10 := [2]string{"<td>6</td><td></td>" + missingTD, "<td>6</td>" + missingTD + "<td></td>"}
	r20 := [2]string{"<td>11</td>" + missingTD + "<td></td>", "<td>11</td><td></td>" + missingTD}
	r30 := [2]string{"<td>19</td><td></td>" + missingTD, "<td>19</td>" + missingTD + "<td></td>"}
	rowMismatch := "§3.8: row flow-r-"

	flow, flowTable := renderChecked(t, goalFlow(true))
	fs := string(flow)
	const at20 = `{"t":"20","k":"20","v":[[1,"Shots","11"]]}`
	const at30 = `[[1,"Shots","19"],[2,"UTA goals · Guenther P2 10:00",""],[3,"WPG goals · Connor P2 10:00",""]]`
	add("goals", flow, flowTable, "")
	add("goals/groups reversed", swapGoalGroups(t, flow), flowTable, "")
	add("goals/a row with no entries", []byte(rep(fs, at20, `{"t":"20","k":"20","v":[]}`)),
		rep(flowTable, "<td>11</td>", missingTD), "")
	// A server that pairs a short row with the columns by position: the
	// left-out series' cells dropped, or a value in another's column.
	add("goals/a short row", flow, rep(flowTable, "<td>11</td>"+missingTD+missingTD, "<td>11</td>"), rowMismatch)
	add("goals/a value in another series' column", flow, rep(flowTable, r10[0], r10[1]), rowMismatch)
	add("goals/a series listed twice",
		[]byte(rep(fs, at30, `[[1,"Shots","19"],[1,"Shots","19"],[3,"WPG goals · Connor P2 10:00",""]]`)), flowTable,
		"§3.5: row 3 lists slot 1 twice")
	add("goals/more entries than series",
		[]byte(rep(fs, at30, `[[1,"Shots","19"],[2,"UTA goals · Guenther P2 10:00",""],[3,"WPG goals · Connor P2 10:00",""],[3,"WPG goals · Connor P2 10:00",""]]`)),
		flowTable, "§3.5: row 3 lists 4 series, want at most 3")
	add("goals/two rows listing a pair in opposite orders",
		[]byte(rep(fs, at30, `[[2,"UTA goals · Guenther P2 10:00",""],[1,"Shots","19"],[3,"WPG goals · Connor P2 10:00",""]]`)),
		flowTable, "§3.5: row 3 lists slot 2 before slot 1, another row the other way round")
	// The head names the goal series in the order the row at 30
	// contradicts, its cells following the head (row 30 holds "" in
	// both): the columns are not in series order.
	add("goals/head in an order a row contradicts", flow,
		rep(rep(flowTable, heads, `<th scope="col">WPG goals</th><th scope="col">UTA goals</th>`), r10[0], r10[1]),
		"§3.8: the table head puts slot 3 before slot 2")

	apart := goalFlow(true)
	wpg := apart.Marks[2].(Dot)
	wpg.X, wpg.Y = Floats{20}, []float64{11}
	apart.Marks[2] = wpg
	ap, apTable := renderChecked(t, apart)
	rev := swapGoalGroups(t, ap)
	add("apart/groups reversed", rev, apTable, "")
	add("apart/groups reversed, unnamed", rev, unname(apTable), "")
	// Paired by position, the row at 20 puts WPG's empty value in UTA's
	// column: unnamed, each row fits one order, but none fits every row.
	add("apart/a short row paired by position", rev, rep(apTable, r20[0], r20[1]), rowMismatch)
	add("apart/a short row paired by position, unnamed", rev, unname(rep(apTable, r20[0], r20[1])), rowMismatch)
	// Each goal series' cells in the other's column, under kept heads: the
	// order [Shots, WPG, UTA] fits every row, but the head names them.
	swapped := rep(rep(rep(apTable, r10[0], r10[1]), r20[0], r20[1]), r30[0], r30[1])
	add("apart/goal cells swapped under kept heads", ap, swapped, rowMismatch)
	add("apart/goal cells swapped under kept heads, groups reversed", rev, swapped, rowMismatch)

	only := goalFlow(true)
	uta := only.Marks[1].(Dot)
	uta.X, uta.Y, uta.Labels = Floats{}, []float64{}, nil
	only.Marks[1], only.Marks[2] = uta, wpg
	on, onTable := renderChecked(t, only)
	add("only WPG", on, onTable, "")
	// Paired by position, WPG's value sits under UTA's head.
	add("only WPG/paired by position", on, rep(onTable, r20[0], r20[1]), rowMismatch)

	// The goal series drawn above (Dot.Above) and listed before the
	// shots: series order, which the rows and the columns follow, is UTA,
	// WPG, Shots, but the groups' document order is Shots, UTA, WPG, as
	// g.hp-marks.hp-above comes after g.hp-marks.
	first := goalFlow(true)
	uta, wpg = first.Marks[1].(Dot), first.Marks[2].(Dot)
	uta.Above, wpg.Above = true, true
	first.Marks = []Mark{uta, wpg, first.Marks[0]}
	ab, abTable := renderChecked(t, first)
	if !regexp.MustCompile(`data-hp-series="Shots".*class="hp-marks hp-above".*data-hp-series="UTA goals".*data-hp-series="WPG goals"`).Match(ab) {
		t.Fatalf("the goal groups are not after the shots' in\n%s", ab)
	}
	add("goals above", ab, abTable, "")
	add("goals above, unnamed", ab, unname(abTable), "")
	// UTA's and WPG's cells swapped in the row at 10.
	r10a := [2]string{"<td></td>" + missingTD + "<td>6</td>", missingTD + "<td></td><td>6</td>"}
	add("goals above/a value in another series' column", ab, rep(abTable, r10a[0], r10a[1]), rowMismatch)
	// Mode xy, only dots: the first series drawn above, so the groups'
	// document order is the reverse of series order.
	xy := &Chart{ID: "xy", Width: 480, Height: 200, Marks: []Mark{
		Dot{Name: "Goals", X: Floats{2}, Y: []float64{2}, Labels: []string{"Keller"}, Above: true},
		Dot{Name: "Shots", X: Floats{1, 2, 3}, Y: []float64{1, 2, 3}},
	}}
	xo, xoTable := renderChecked(t, xy)
	add("dots above, mode xy", xo, xoTable, "")

	many := &Chart{ID: "m", Width: 480, Height: 200, Marks: []Mark{
		Area{Name: "Shots", X: Floats{1, 2, 3, 4, 5, 6, 7}, Y: []float64{1, 2, 3, 4, 5, 6, 7}},
	}}
	for i := 1; i <= 7; i++ {
		many.Marks = append(many.Marks, Dot{
			Name: fmt.Sprintf("M%d", i), X: Floats{float64(i)}, Y: []float64{float64(i)}, OmitMissing: true,
			ValueFormat: func(int, float64) string { return fmt.Sprintf("g%d", i) },
		})
	}
	mo, moTable := renderChecked(t, many)
	groups := regexp.MustCompile(`<g id="m-s-[^"]*" class="hp-series hp-s\d"[^>]*>.*?</g>`).FindAll(mo, -1)
	if len(groups) != 8 || !bytes.Contains(mo, bytes.Join(groups, nil)) {
		t.Fatalf("no 8 adjacent series groups in\n%s", mo)
	}
	markers := slices.Clone(groups[1:])
	slices.Reverse(markers)
	moRev := bytes.Replace(mo, bytes.Join(groups, nil), append(slices.Clone(groups[0]), bytes.Join(markers, nil)...), 1)
	moUnnamed := moTable
	for i := 1; i <= 7; i++ {
		moUnnamed = rep(moUnnamed, fmt.Sprintf(`<th scope="col">M%d</th>`, i), fmt.Sprintf(`<th scope="col">Marker %d</th>`, i))
	}
	const row1 = "<td>1</td><td>g1</td>" + missingTD
	for _, tb := range []struct{ name, table string }{{"markers", moTable}, {"markers, unnamed", moUnnamed}} {
		add(tb.name+"/groups reversed", moRev, tb.table, "")
		// Two markers' cells swapped in one row: no order fits.
		add(tb.name+"/two markers' cells swapped", moRev, rep(tb.table, row1, "<td>1</td>"+missingTD+"<td>g1</td>"), "§3.8: row m-r-")
	}
	return cases
}

// TestSpecCheckSeriesOrder checks the spec checks on sparseCorpus: they
// do not take series order from the series groups' document order, which
// the spec does not pin; a head that names each series (§3.8) fixes the
// columns' order, so a table with two sparse series' cells swapped under
// kept heads fails, and so does one that pairs a short row with its
// columns by position, even when only the second sparse series has a
// point; without names in the head, the search for an order the rows
// allow (5,040 of them with seven markers) still catches a table that no
// order fits.
func TestSpecCheckSeriesOrder(t *testing.T) {
	for _, c := range sparseCorpus(t) {
		v := checkSpec(c.chart, c.table)
		if c.want == "" && len(v) > 0 {
			t.Errorf("%s: violations %q, want none\n%s", c.name, v, c.table)
		}
		if c.want != "" && !slices.ContainsFunc(v, func(m string) bool { return strings.Contains(m, c.want) }) {
			t.Errorf("%s: violations %q, want %q\n%s", c.name, v, c.want, c.table)
		}
	}
}

// swapGoalGroups returns a goalFlow chart with its two goal series'
// groups drawn in reverse.
func swapGoalGroups(t *testing.T, out []byte) []byte {
	t.Helper()
	groups := regexp.MustCompile(`<g id="flow-s-[^"]*" class="hp-series hp-s([23])"[^>]*>.*?</g>`).FindAllSubmatch(out, -1)
	if len(groups) != 2 || string(groups[0][1]) != "2" || !bytes.Contains(out, append(slices.Clone(groups[0][0]), groups[1][0]...)) {
		t.Fatalf("no adjacent goal groups in\n%s", out)
	}
	ab := append(slices.Clone(groups[0][0]), groups[1][0]...)
	ba := append(slices.Clone(groups[1][0]), groups[0][0]...)
	return bytes.Replace(out, ab, ba, 1)
}
