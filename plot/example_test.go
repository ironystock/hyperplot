package plot_test

import (
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ironystock/hyperplot/plot"
)

func ExampleChart_Render() {
	start := time.Date(2026, time.March, 3, 14, 0, 0, 0, time.UTC)
	x := make(plot.Times, 5)
	for i := range x {
		x[i] = start.Add(time.Duration(i) * 15 * time.Minute)
	}
	chart := plot.Chart{
		ID:    "latency",
		Title: "Request latency",
		Y:     plot.Axis{Label: "Latency", Unit: " ms"},
		Marks: []plot.Mark{
			plot.Line{Name: "p50", X: x, Y: []float64{42, 45, 41, 48, 44}},
			plot.Line{Name: "p99", X: x, Y: []float64{98, 121, 104, 152, 112}},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	s := string(svg)
	fmt.Println(strings.HasPrefix(s, `<svg xmlns="http://www.w3.org/2000/svg" id="latency" class="hp"`))
	start2 := strings.Index(s, "<desc")
	end := strings.Index(s, "</desc>")
	fmt.Println(s[strings.Index(s[start2:], ">")+start2+1 : end])
	// Output:
	// true
	// Line chart with 2 series: p50, p99. X axis time from Mar 3, 2026 2:00 PM to Mar 3, 2026 3:00 PM. Y axis Latency, 40 to 160 ms.
}

func ExampleChart_Render_bars() {
	quarters := plot.Categories{"Q1", "Q2", "Q3", "Q4"}
	chart := plot.Chart{
		Title: "Revenue",
		Stack: true,
		Marks: []plot.Mark{
			plot.Bar{Name: "Products", X: quarters, Y: []float64{120, 135, 150, 170}},
			plot.Bar{Name: "Services", X: quarters, Y: []float64{40, 42, 55, 61}},
			plot.RuleY{Y: 200, Label: "Target"},
		},
	}
	// WriteTo streams the SVG to any io.Writer, such as an
	// http.ResponseWriter.
	var b strings.Builder
	n, err := chart.WriteTo(&b)
	if err != nil {
		log.Fatal(err)
	}
	svg := b.String()
	fmt.Println(n == int64(len(svg)))
	fmt.Println(strings.Count(svg, `class="hp-bar"`), "bars")
	fmt.Println(strings.Contains(svg, ">Target</text>"))
	// Output:
	// true
	// 8 bars
	// true
}

func ExampleChart_HTML() {
	tmpl := template.Must(template.New("page").Parse(`<figure>{{.Chart}}<details><summary>Data</summary>{{.Table}}</details></figure>`))
	chart := &plot.Chart{
		Title: "Signups",
		Marks: []plot.Mark{plot.Bar{Name: "Signups", X: plot.Categories{"Mon", "Tue"}, Y: []float64{12, 19}}},
	}
	svg, err := chart.HTML()
	if err != nil {
		log.Fatal(err)
	}
	table, err := chart.Table()
	if err != nil {
		log.Fatal(err)
	}
	var b strings.Builder
	if err := tmpl.Execute(&b, map[string]template.HTML{"Chart": svg, "Table": table}); err != nil {
		log.Fatal(err)
	}
	out := b.String()
	if i := strings.Index(out, "<details>"); i >= 0 {
		fmt.Println(out[i:])
	}
	// Output:
	// <details><summary>Data</summary><table class="hp-table" id="hp-01b169927afb57c8-table"><caption>Signups</caption><thead><tr><th scope="col">X</th><th scope="col">Signups</th></tr></thead><tbody><tr id="hp-01b169927afb57c8-r-4ea382e1"><th scope="row">Mon</th><td>12</td></tr><tr id="hp-01b169927afb57c8-r-fab4f425"><th scope="row">Tue</th><td>19</td></tr></tbody></table></details></figure>
}

func ExampleChart_class() {
	// Class puts a page's own classes on the root <svg>, for example to
	// render a chart twice, wide and narrow, and show one at a breakpoint:
	//
	//	svg.hp.narrow { display: none }
	//	@media (max-width: 720px) {
	//		svg.hp.wide { display: none }
	//		svg.hp.narrow { display: block }
	//	}
	chart := plot.Chart{
		ID: "goals-n", Title: "Goals", Width: 366, Animate: true, Class: "narrow",
		Marks: []plot.Mark{plot.Line{Name: "Goals", X: plot.Floats{1, 2, 3}, Y: []float64{1, 3, 4}}},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(strings.Contains(string(svg), `id="goals-n" class="hp hp-anim narrow"`))
	// hp and hp-* are hyperplot's own classes.
	chart.Class = "hp-n"
	_, err = chart.Render()
	fmt.Println(err)
	// Output:
	// true
	// hyperplot: Class name "hp-n" is reserved (hp and hp-* are hyperplot's)
}

func ExampleChart_Table() {
	chart := &plot.Chart{
		Title: "Error rate",
		Y:     plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Line{Name: "api", X: plot.Floats{1, 2}, Y: []float64{0.5, 1.25}},
		},
	}
	table, err := chart.Table()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(table)
	// Output:
	// <table class="hp-table" id="hp-ebb8e6092fae8e75-table"><caption>Error rate</caption><thead><tr><th scope="col">X</th><th scope="col">api</th></tr></thead><tbody><tr id="hp-ebb8e6092fae8e75-r-340ca71c"><th scope="row">1</th><td>0.5%</td></tr><tr id="hp-ebb8e6092fae8e75-r-370cabd5"><th scope="row">2</th><td>1.25%</td></tr></tbody></table>
}

func ExampleWaterfall() {
	chart := &plot.Chart{
		ID:    "cash",
		Title: "Cash flow",
		Marks: []plot.Mark{plot.Waterfall{
			Name:   "Cash",
			X:      plot.Categories{"Opening", "Sales", "Costs", "Closing"},
			Y:      []float64{100, 30, -20, math.NaN()},
			Totals: []bool{true, false, false, true},
		}},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	s := string(svg)
	fmt.Println(strings.Count(s, `class="hp-bar hp-total"`), "totals,", strings.Count(s, `class="hp-link"`), "links")
	fmt.Println(strings.Contains(s, "<title>Cash · Costs: Change −20; Total 110</title>"))
	table, err := chart.Table()
	if err != nil {
		log.Fatal(err)
	}
	head := string(table)
	fmt.Println(head[strings.Index(head, "<thead>"):strings.Index(head, "<tbody>")])
	// Output:
	// 2 totals, 3 links
	// true
	// <thead><tr><th scope="col">Step</th><th scope="col" data-hp-part="Change">Change</th><th scope="col" data-hp-part="Total">Total</th></tr></thead>
}

// Headings give a step's band a heading of the author's: the tooltip and
// the keyboard's reading show it in place of the category, here the goal
// a step stands for. The step's native title, the table and the ids keep
// the category, and "" keeps it in the heading too.
func ExampleWaterfall_headings() {
	chart := &plot.Chart{
		ID:    "goals",
		Title: "Goal differential",
		Marks: []plot.Mark{plot.Waterfall{
			Name:     "Differential",
			X:        plot.Categories{"P1", "P2", "P3", "Final"},
			Y:        []float64{1, -1, 1, math.NaN()},
			Totals:   []bool{false, false, false, true},
			Headings: []string{"TOR 04:12 Keller", "CAR 18:15 Staal", "", ""},
		}},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`\{"t":("[^"]*"),"k":("[^"]*")`).FindAllStringSubmatch(string(svg), -1) {
		fmt.Println(m[1], m[2])
	}
	fmt.Println(strings.Contains(string(svg), "<title>Differential · P2: Change −1; Total 0</title>"))
	// Output:
	// "TOR 04:12 Keller" "P1"
	// "CAR 18:15 Staal" "P2"
	// "P3" "P3"
	// "Final" "Final"
	// true
}

func ExampleBox() {
	chart := &plot.Chart{
		ID:    "latency",
		Title: "Latency",
		Marks: []plot.Mark{
			// Quartiles by R's type 7; 40 lies beyond Tukey's upper fence.
			plot.Box{Name: "API", X: plot.Categories{"eu"}, Samples: [][]float64{{1, 2, 3, 4, 5, 6, 7, 8, 9, 40}}},
			plot.Box{Name: "Web", X: plot.Categories{"eu"}, Stats: []plot.BoxStats{{Low: 2, Q1: 4, Median: 5, Q3: 7, High: 9}}},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	s := string(svg)
	fmt.Println(strings.Count(s, `class="hp-box"`), "boxes,", strings.Count(s, `class="hp-outlier"`), "outlier")
	fmt.Println(strings.Contains(s, "<title>API · eu: Low 1; Q1 3.25; Median 5.5; Q3 7.75; High 9; Outliers 1 (40); n 10</title>"))
	fmt.Println(strings.Contains(s, "<title>Web · eu: Low 2; Q1 4; Median 5; Q3 7; High 9</title>"))
	// Output:
	// 2 boxes, 1 outlier
	// true
	// true
}

func ExampleBubbleScale() {
	chart := &plot.Chart{
		ID:    "load",
		Title: "Latency and load",
		Y:     plot.Axis{Unit: " ms"},
		// A fixed Max keeps the bubbles' sizes steady as live data changes:
		// a bubble of 5,000 requests has a radius of 16 px.
		Bubble: plot.BubbleScale{Label: "Requests", Max: 5000, Radius: 16},
		Marks: []plot.Mark{
			// Large bubbles first, so the small ones are drawn over them.
			plot.Dot{Name: "eu-west", X: plot.Floats{2, 5}, Y: []float64{40, 60}, Size: []float64{5000, 1250}},
			plot.Dot{Name: "us-east", X: plot.Floats{2.3}, Y: []float64{41}, Size: []float64{200}},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	s := string(svg)
	fmt.Println(strings.Count(s, `class="hp-dot hp-bubble"`), "bubbles")
	fmt.Println(strings.Contains(s, `r="16"`), strings.Contains(s, `r="8"`), strings.Contains(s, `r="3.2"`))
	fmt.Println(strings.Contains(s, "<title>us-east · 2.3: 41 ms; Requests 200</title>"))
	table, err := chart.Table()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(strings.Contains(string(table), `<th scope="col" data-hp-part="">Y</th><th scope="col" data-hp-part="Requests">Requests</th>`))
	// Output:
	// 3 bubbles
	// true true true
	// true
	// true
}

func ExampleDot_radius() {
	chart := &plot.Chart{
		ID:    "game",
		Title: "Shots and goals",
		Marks: []plot.Mark{
			// The end dot on the line's last point is r 4.5 instead of 4.
			plot.Line{Name: "Shots", X: plot.Floats{0, 20, 40, 60}, Y: []float64{0, 9, 17, 28}, EndRadius: 4.5},
			// Goals stand out at r 6.5, saves recede at r 3. A page widens
			// the goals' ring with its own rule on the Class:
			// .hp .goal .hp-dot { stroke-width: 3px }
			plot.Dot{Name: "Goals", X: plot.Floats{12, 47}, Y: []float64{5, 20}, Radius: 6.5, Class: "goal"},
			plot.Dot{Name: "Saves", X: plot.Floats{8, 30, 52}, Y: []float64{3, 13, 24}, Radius: 3},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	s := string(svg)
	fmt.Println(strings.Count(s, `r="6.5"`), "goals,", strings.Count(s, `r="3"`), "saves")
	fmt.Println(strings.Contains(s, `class="hp-end hp-s1"`) && strings.Contains(s, `r="4.5"`))
	_, err = (&plot.Chart{Marks: []plot.Mark{plot.Dot{Name: "Goals", Radius: 200}}}).Render()
	fmt.Println(err)
	// Output:
	// 2 goals, 3 saves
	// true
	// hyperplot: mark 0 (Dot "Goals"): Radius 200 is out of range (0.5 to 100)
}

// Symbols tell kinds of point apart by shape as well as by color: here a
// goal is a diamond, a missed shot an x and a saved one the series'
// circle. A symbol has the area of the circle, and the legend key and the
// tooltip's key are drawn as the symbol too.
func ExampleDot_symbols() {
	chart := &plot.Chart{
		ID: "shots",
		Marks: []plot.Mark{
			plot.Dot{
				Name: "Home", X: plot.Floats{64, 71, 80}, Y: []float64{10, -5, 3},
				Symbols: []string{"", "x", "diamond"},
			},
			// Every point of this series is a triangle, and so is its key.
			plot.Dot{Name: "Away", X: plot.Floats{58}, Y: []float64{20}, Symbol: "triangle"},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`<(circle|path) class="(hp-dot|hp-key[^"]*)"[^>]*?(?: data-hp-symbol="([^"]*)")?/?>`).FindAllStringSubmatch(string(svg), -1) {
		fmt.Printf("%s.%s %q\n", m[1], m[2], m[3])
	}
	_, err = (&plot.Chart{Marks: []plot.Mark{plot.Dot{Name: "Home", Symbol: "star"}}}).Render()
	fmt.Println(err)
	// Output:
	// circle.hp-key hp-s1 ""
	// path.hp-key hp-s2 "triangle"
	// circle.hp-dot ""
	// path.hp-dot "x"
	// path.hp-dot "diamond"
	// path.hp-dot "triangle"
	// hyperplot: mark 0 (Dot "Home"): Symbol "star" is not a symbol (circle, square, x, triangle, triangle-down, diamond)
}

// Classes and Keys tag single points: a page hides kinds of events with
// its own CSS on the classes (.hp .blocked { display: none }), and a
// select of a point sends its key as hp-key, which hx.Selected reads as
// Selection.Key, so a handler finds the one event among several at one x.
func ExampleDot_keys() {
	chart := &plot.Chart{
		ID: "events",
		Marks: []plot.Mark{
			plot.Dot{
				Name: "Shots", X: plot.Floats{64, 64, 80}, Y: []float64{10, -5, 3},
				Labels:  []string{"", "", "Keller"},
				Classes: []string{"shot", "shot blocked", "goal"},
				Keys:    []string{"ev-101", "ev-102", ""}, // "": no key
			},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`<(circle|text) class="([^"]+)"[^>]*?(?: data-hp-key="([^"]*)")?>`).FindAllStringSubmatch(string(svg), -1) {
		if strings.Contains(m[2], "hp-dot") {
			fmt.Printf("%s %q %q\n", m[1], m[2], m[3])
		}
	}
	// The tooltip rows, one per point, carry the keys as "p".
	fmt.Println(strings.Count(string(svg), `"p":"ev-10`))
	_, err = (&plot.Chart{Marks: []plot.Mark{plot.Dot{Name: "Shots", X: plot.Floats{1}, Y: []float64{1}, Classes: []string{"hp-x"}}}}).Render()
	fmt.Println(err)
	// Output:
	// circle "hp-dot shot" "ev-101"
	// circle "hp-dot shot blocked" "ev-102"
	// circle "hp-dot goal" ""
	// text "hp-label hp-dot-label goal" ""
	// 2
	// hyperplot: mark 0 (Dot "Shots"): Classes[0] name "hp-x" is reserved (hp and hp-* are hyperplot's)
}

// Keys tag single bars: each bar of a series carries its own key, which
// a click on the bar sends as hp-key (hx.Selected reads it as
// Selection.Key), so a handler finds the record behind it. A click off
// the bars, or Enter, sends the key of the one keyed bar in the band,
// and none when there are several. Each series keys its own bars, and a
// bar that is not drawn has no key.
func ExampleBar_keys() {
	quarters := plot.Categories{"Q1", "Q2"}
	chart := &plot.Chart{
		ID: "orders",
		Marks: []plot.Mark{
			plot.Bar{Name: "North", X: quarters, Y: []float64{3, math.NaN()}, Keys: []string{"ord-1", "ord-2"}},
			plot.Bar{Name: "South", X: quarters, Y: []float64{4, 2}, Keys: []string{"ord-3", ""}}, // "": no key
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`<path id="orders-b-[^"]*" class="hp-bar"[^>]*?(?: data-hp-key="([^"]*)")?><title>([^<]*)</title>`).FindAllStringSubmatch(string(svg), -1) {
		fmt.Printf("%s %q\n", m[2], m[1])
	}
	// Each band's tooltip row lists the series, each entry with its bar's
	// key after its value.
	fmt.Println(regexp.MustCompile(`"v":\[.*?\]\]`).FindAllString(string(svg), -1))
	// Output:
	// North · Q1: 3 "ord-1"
	// South · Q1: 4 "ord-3"
	// South · Q2: 2 ""
	// ["v":[[1,"North","3","ord-1"],[2,"South","4","ord-3"]] "v":[[1,"North","–"],[2,"South","2"]]]
}

func ExampleLine_pointRadius() {
	chart := &plot.Chart{
		ID: "flow",
		Marks: []plot.Mark{
			// A dot of r 3 on every point, instead of 4. A line with
			// Points draws no end dot, so EndRadius would have no effect.
			plot.Line{Name: "Shots", X: plot.Floats{0, 20, 40, 60}, Y: []float64{0, 9, 17, 28}, Points: true, PointRadius: 3},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	s := string(svg)
	fmt.Println(strings.Count(s, `class="hp-dot"`), "dots,", strings.Count(s, `r="3"`), "at r 3")
	_, err = (&plot.Chart{Marks: []plot.Mark{plot.Line{Name: "Shots", Points: true, PointRadius: 0.25}}}).Render()
	fmt.Println(err)
	// Output:
	// 4 dots, 4 at r 3
	// hyperplot: mark 0 (Line "Shots"): PointRadius 0.25 is out of range (0.5 to 100)
}

func ExampleDot_labelsAvoidLines() {
	chart := func(avoid bool) *plot.Chart {
		return &plot.Chart{
			ID: "flow", Width: 480, Height: 240,
			X: plot.Axis{Domain: [2]float64{0, 60}},
			Marks: []plot.Mark{
				plot.Line{Name: "Shots", X: plot.Floats{0, 10, 20, 30, 40, 50}, Y: []float64{0, 6, 11, 17, 22, 28}, Curve: plot.CurveStep},
				// Each goal sits on the line, at a step's corner: a label
				// right of it runs along the line's next step.
				plot.Dot{
					Name: "Goals", X: plot.Floats{20, 40}, Y: []float64{11, 22},
					Labels: []string{"Nyman 1–0", "Okafor 2–1"}, LabelsAvoidLines: avoid,
				},
			},
		}
	}
	dot := regexp.MustCompile(`<circle class="hp-dot" cx="[^"]+" cy="([^"]+)"`)
	label := regexp.MustCompile(`<text class="hp-label hp-dot-label" x="[^"]+" y="([^"]+)"[^>]*text-anchor="([^"]+)"[^>]*>([^<]*)<`)
	for _, avoid := range []bool{false, true} {
		svg, err := chart(avoid).Render()
		if err != nil {
			log.Fatal(err)
		}
		dots, labels := dot.FindAllStringSubmatch(string(svg), -1), label.FindAllStringSubmatch(string(svg), -1)
		for i, l := range labels {
			// The side of its dot a label is on: its anchor says right or
			// left, its y above or below.
			var where []string
			if dy := attrFloat(l[1]) - attrFloat(dots[i][1]); dy < 0 {
				where = append(where, "above")
			} else if dy > 0 {
				where = append(where, "below")
			}
			switch l[2] {
			case "start":
				where = append(where, "right")
			case "end":
				where = append(where, "left")
			}
			fmt.Printf("LabelsAvoidLines %v: %s %s of its dot\n", avoid, l[3], strings.Join(where, "-"))
		}
	}
	// Output:
	// LabelsAvoidLines false: Nyman 1–0 right of its dot
	// LabelsAvoidLines false: Okafor 2–1 right of its dot
	// LabelsAvoidLines true: Nyman 1–0 left of its dot
	// LabelsAvoidLines true: Okafor 2–1 left of its dot
}

func ExampleDot_labelFormat() {
	// On a small card the full goal labels are cut to a third of the plot,
	// and one is crowded out. Drawing the scorer's name alone places
	// them all whole, and the native titles (the card's only tooltip
	// without hx-plot.js), the tooltips and the data table keep the full
	// labels. Two goals by one scorer may both read "Keller".
	scorer := func(_ int, label string) string {
		name, _, _ := strings.Cut(label, " ")
		return name
	}
	chart := plot.Chart{ID: "card", Width: 260, Height: 140}
	label := regexp.MustCompile(`<text class="hp-label hp-dot-label"[^>]*>([^<]*)<`)
	for _, format := range []func(int, string) string{nil, scorer} {
		chart.Marks = []plot.Mark{plot.Dot{
			Name: "Goals",
			X:    plot.Floats{3.2, 10.2, 21.5, 23.1, 33, 41.4, 47.9},
			Y:    []float64{1, 2, 3, 2, 4, 3, 5},
			Labels: []string{
				"Keller P1 3:12", "Trocheck P1 10:11", "Lowry P2 1:30", "Barron P2 3:03",
				"McDavid P2 13:00", "Keller P3 1:24", "Marchand P3 7:55",
			},
			LabelFormat: format,
		}}
		svg, err := chart.Render()
		if err != nil {
			log.Fatal(err)
		}
		var drawn []string
		for _, m := range label.FindAllStringSubmatch(string(svg), -1) {
			drawn = append(drawn, m[1])
		}
		fmt.Printf("%q\n", drawn)
		if format != nil {
			fmt.Println(strings.Contains(string(svg), "<title>Goals · Keller P3 1:24 · "))
		}
	}
	// Output:
	// ["Keller P1 3…" "Trocheck…" "Lowry P2…" "Barron P2…" "McDavid P…" "Marchand…"]
	// ["Keller" "Trocheck" "Lowry" "Barron" "McDavid" "Keller" "Marchand"]
	// true
}

func ExampleDot_valueFormat() {
	// Goal markers on a game's shot flow: each goal sits on the flow at
	// the minute it was scored, so its y is a position, not a value worth
	// reading. ValueFormat returning "" reads the scorer alone in the
	// tooltip, the keyboard reading, the native title and the table, and
	// LabelFormat returning "" draws no label, keeping a small card clean.
	chart := plot.Chart{
		ID: "flow", Width: 360, Height: 160,
		Marks: []plot.Mark{
			plot.Area{Name: "Shots", X: plot.Floats{0, 10, 20, 30}, Y: []float64{0, 6, 11, 19}},
			plot.Dot{
				Name:        "Goals",
				X:           plot.Floats{10, 30},
				Y:           []float64{6, 19},
				Labels:      []string{"Keller P1 10:00", "Lowry P2 10:00"},
				LabelFormat: func(int, string) string { return "" },
				ValueFormat: func(int, float64) string { return "" },
			},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`<title>([^<]*)</title>`).FindAllStringSubmatch(string(svg), -1) {
		fmt.Println(m[1])
	}
	// The tooltip entry: the goal's labels, and an empty value.
	fmt.Println(strings.Contains(string(svg), `[2,"Goals · Keller P1 10:00",""]`))
	fmt.Println(strings.Contains(string(svg), "hp-dot-label"))
	// Output:
	// Goals · Keller P1 10:00 · 10
	// Goals · Lowry P2 10:00 · 30
	// true
	// false
}

func ExampleDot_xFormat() {
	// Events on a rink: where an event happened is drawn, but its x in
	// feet says nothing to a reader, so each point reads its game clock
	// instead, and the goal, whose y only places it, reads its scorer
	// alone. The table keeps the x in feet.
	clock := []string{"P1 4:12", ""}
	chart := plot.Chart{
		ID: "events",
		X:  plot.Axis{Unit: " ft"},
		Marks: []plot.Mark{
			plot.Dot{
				Name:        "Home",
				X:           plot.Floats{64, 80},
				Y:           []float64{10, 3},
				Labels:      []string{"", "Keller"},
				XFormat:     func(i int, x string) string { return clock[i] },
				ValueFormat: func(i int, v float64) string { return []string{"shot", ""}[i] },
			},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`<title>([^<]*)</title>`).FindAllStringSubmatch(string(svg), -1) {
		fmt.Println(m[1])
	}
	for _, m := range regexp.MustCompile(`\{"t":"([^"]*)"`).FindAllStringSubmatch(string(svg), -1) {
		fmt.Printf("heading %q\n", m[1])
	}
	table, err := chart.Table()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(strings.Contains(string(table), `<th scope="row">80 ft</th>`))
	// Output:
	// Home · P1 4:12: shot
	// Home · Keller
	// heading "P1 4:12"
	// heading "Keller"
	// true
}

func ExampleChart_noEmptyText() {
	// A rink before the first event: the page shows the empty rink, so
	// the chart draws no "No data" message; the description still says
	// why it is empty.
	chart := plot.Chart{
		ID: "events", NoEmptyText: true,
		X: plot.Axis{Domain: [2]float64{0, 100}},
		Y: plot.Axis{Domain: [2]float64{-42.5, 42.5}},
		Marks: []plot.Mark{
			plot.Shape{Figures: []plot.Figure{plot.ShapeRect(0, -42.5, 100, 42.5, 28)}},
			plot.Dot{Name: "Shots", X: plot.Floats{}, Y: []float64{}},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(strings.Contains(string(svg), "hp-empty"))
	fmt.Println(regexp.MustCompile(`<desc[^>]*>([^<]*)</desc>`).FindStringSubmatch(string(svg))[1])
	// Output:
	// false
	// Scatter plot of Shots. No data.
}

func ExampleChart_keyOrder() {
	// A lineup drawn as a chart, read top to bottom from the keyboard:
	// the hover metadata carries "ko", which the client follows.
	chart := plot.Chart{
		ID: "lineup", KeyOrder: "y-desc",
		Marks: []plot.Mark{
			plot.Dot{Name: "Lines", X: plot.Floats{1, 2, 3}, Y: []float64{1, 3, 2}},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(strings.Contains(string(svg), `{"mode":"xy","ko":"y-desc",`))
	chart.KeyOrder = "top"
	_, err = chart.Render()
	fmt.Println(err)
	// Output:
	// true
	// hyperplot: unknown KeyOrder "top": use "" or "x" (left to right), "y" or "y-desc"
}

func ExampleDot_omitMissing() {
	// The goal markers again, now one series per team. Goals are sparse,
	// so most tooltip rows would read "UTA goals –" and "WPG goals –";
	// OmitMissing leaves a series out of the rows where it has no point.
	// The data table keeps both columns, with their missing cells.
	none := func(int, float64) string { return "" }
	noLabel := func(int, string) string { return "" }
	chart := plot.Chart{
		ID: "flow", Width: 360, Height: 160,
		Marks: []plot.Mark{
			plot.Area{Name: "Shots", X: plot.Floats{0, 10, 20, 30}, Y: []float64{0, 6, 11, 19}},
			plot.Dot{
				Name: "UTA goals", X: plot.Floats{10}, Y: []float64{6},
				Labels: []string{"Keller P1 10:00"}, LabelFormat: noLabel, ValueFormat: none,
				OmitMissing: true,
			},
			plot.Dot{
				Name: "WPG goals", X: plot.Floats{30}, Y: []float64{19},
				Labels: []string{"Connor P2 10:00"}, LabelFormat: noLabel, ValueFormat: none,
				OmitMissing: true,
			},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	// What each tooltip row reads: its heading, then its entries.
	payload := regexp.MustCompile(`<metadata class="hp-tips">(.*?)</metadata>`).FindStringSubmatch(string(svg))[1]
	var tips struct {
		Rows []struct {
			T string
			V [][3]any
		}
	}
	if err := json.Unmarshal([]byte(payload), &tips); err != nil {
		log.Fatal(err)
	}
	for _, row := range tips.Rows {
		var entries []string
		for _, e := range row.V {
			entries = append(entries, strings.TrimSpace(fmt.Sprint(e[1], " ", e[2])))
		}
		fmt.Printf("%s: %s\n", row.T, strings.Join(entries, ", "))
	}
	// Output:
	// 0: Shots 0
	// 10: Shots 6, UTA goals · Keller P1 10:00
	// 20: Shots 11
	// 30: Shots 19, WPG goals · Connor P2 10:00
}

func ExampleDot_above() {
	// Goals marked on a momentum chart's zero line, where the x axis line
	// and a RuleY at 0 are drawn too. Above draws the goal dots over both:
	// their series group goes in a second g.hp-marks, with class hp-above,
	// after the axes and rules and before the labels.
	chart := plot.Chart{
		ID: "momentum", Width: 360, Height: 160,
		Marks: []plot.Mark{
			plot.Area{Name: "Momentum", X: plot.Floats{0, 10, 20, 30, 40}, Y: []float64{0, 4, -3, 2, -1}},
			plot.RuleY{Y: 0},
			plot.Dot{Name: "Goals", X: plot.Floats{12, 31}, Y: []float64{0, 0}, Above: true},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	// The groups at the chart's top level, in paint order, and the series
	// in each g.hp-marks.
	groups := regexp.MustCompile(`<g class="(hp-[^"]*)"[^>]*>|data-hp-series="([^"]*)"`).FindAllStringSubmatch(string(svg), -1)
	for _, g := range groups {
		switch {
		case g[2] != "":
			fmt.Println("  series", g[2])
		case strings.HasPrefix(g[1], "hp-marks") || strings.HasPrefix(g[1], "hp-axis") || g[1] == "hp-rules" || g[1] == "hp-labels":
			fmt.Println(g[1])
		}
	}
	// Output:
	// hp-marks
	//   series Momentum
	// hp-axis hp-axis-x
	// hp-axis hp-axis-y
	// hp-rules
	// hp-marks hp-above
	//   series Goals
	// hp-labels
}

// attrFloat returns the number in the SVG attribute value s, or NaN.
func attrFloat(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return math.NaN()
	}
	return v
}

func ExampleCandle() {
	day := func(d int) time.Time { return time.Date(2026, time.March, d, 0, 0, 0, 0, time.UTC) }
	chart := &plot.Chart{
		ID:    "acme",
		Title: "ACME",
		// Daily candles read as dates.
		X: plot.Axis{TimeValueFormat: func(t time.Time) string { return t.Format("Jan 2, 2006") }},
		Marks: []plot.Mark{
			// The first day closes up (hollow), the second down (filled).
			plot.Candle{
				Name:  "ACME",
				X:     plot.Times{day(2), day(3)},
				Open:  []float64{10.2, 11.5},
				High:  []float64{12, 12},
				Low:   []float64{9.8, 10.5},
				Close: []float64{11.5, 11},
			},
			plot.Line{Name: "Average", X: plot.Times{day(2), day(3)}, Y: []float64{10.8, 11.2}},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	s := string(svg)
	fmt.Println(strings.Count(s, `class="hp-candle hp-up"`), "up,", strings.Count(s, `class="hp-candle hp-down"`), "down")
	fmt.Println(strings.Contains(s, "<title>ACME · Mar 2, 2026: Open 10.2; High 12; Low 9.8; Close 11.5; Change +1.3</title>"))
	fmt.Println(strings.Contains(s, `"mode":"x"`))
	// Output:
	// 1 up, 1 down
	// true
	// true
}

func ExampleBins() {
	// A histogram of raw latencies: BinEdges picks round edges, BinCounts
	// counts the values between them.
	latencies := []float64{12, 18, 21, 24, 25, 27, 31, 33, 38, 44, 52}
	edges := plot.BinEdges(latencies, 5)
	chart := &plot.Chart{
		ID:    "latency",
		Title: "Latency",
		X:     plot.Axis{Unit: " ms"},
		Marks: []plot.Mark{
			plot.Bins{Name: "Requests", Edges: edges, Y: plot.BinCounts(latencies, edges)},
			plot.RuleX{X: plot.Floats{40}, Labels: []string{"target"}},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	s := string(svg)
	fmt.Println(edges, strings.Count(s, "hp-bin"), "bars")
	fmt.Println(strings.Contains(s, "<title>Requests · 20–30 ms: 4</title>"))
	// Output:
	// [10 20 30 40 50 60] 5 bars
	// true
}

func ExampleBins_time() {
	// Counts per time bucket: evenly spaced instants, and an index by
	// division. The window ends where the newest bucket does, and the
	// bucket before it stays to slide out.
	const buckets, step = 13, 5 * time.Minute
	now := time.Date(2026, time.March, 3, 14, 3, 0, 0, time.UTC)
	end := now.Truncate(step).Add(step)
	start := end.Add(-buckets * step)
	edges := make(plot.Times, buckets+1)
	for i := range edges {
		edges[i] = start.Add(time.Duration(i) * step)
	}
	counts := make([]float64, buckets)
	for _, at := range []time.Time{now, now.Add(-time.Minute), now.Add(-4 * time.Minute)} {
		if i := int(at.Sub(start) / step); !at.Before(start) && i < buckets {
			counts[i]++
		}
	}
	chart := &plot.Chart{
		ID:    "traffic",
		X:     plot.Axis{TimeDomain: [2]time.Time{edges[1], end}},
		Marks: []plot.Mark{plot.Bins{Name: "Requests", Edges: edges, Y: counts}},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	s := string(svg)
	fmt.Println(strings.Contains(s, "<title>Requests · Mar 3, 2026 2:00–2:05 PM: 2</title>"))
	fmt.Println(strings.Contains(s, `"k":"2026-03-03T14:02:30Z"`)) // the center, sent on a click
	// Output:
	// true
	// true
}

func ExampleBinEdges() {
	fmt.Println(plot.BinEdges([]float64{3, 41, 97}, 10))
	fmt.Println(plot.BinEdges([]float64{-0.12, 0.31}, 5))
	fmt.Println(plot.BinEdges([]float64{42, 42}, 10))
	// Output:
	// [0 10 20 30 40 50 60 70 80 90 100]
	// [-0.2 -0.1 0 0.1 0.2 0.3 0.4]
	// [40 50]
}

func ExampleBinCounts() {
	// A value on an edge counts in the interval it starts, and one on the
	// last edge in the last interval.
	fmt.Println(plot.BinCounts([]float64{0, 5, 10, 20, 25}, plot.Floats{0, 10, 20}))
	// Output:
	// [2 2]
}

func ExampleLine_class() {
	// Class lets a page color a series from its own stylesheet, with no
	// style attributes, for example:
	//
	//	:is(.hp, .hp-spark, .hp-tip) .team-tor { color: #00205b }
	//
	// The classes follow hp-series and the slot on the series group, and
	// the slot on its legend key and end dot.
	x := plot.Floats{1, 2, 3}
	chart := plot.Chart{
		ID: "standings", Title: "Points", Legend: plot.LegendShow,
		Marks: []plot.Mark{
			plot.Line{Name: "Toronto", X: x, Y: []float64{2, 5, 9}, Class: "team-tor"},
			plot.Line{Name: "Boston", X: x, Y: []float64{3, 4, 7}, Class: "team-bos rival"},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	s := string(svg)
	for _, class := range []string{"hp-series hp-s1 team-tor", "hp-key hp-s2 team-bos rival", "hp-end hp-s2 team-bos rival"} {
		fmt.Println(strings.Contains(s, `class="`+class+`"`))
	}
	// hp and hp-* are hyperplot's own classes.
	chart.Marks = []plot.Mark{plot.Line{Name: "Toronto", Class: "hp-s3"}}
	_, err = chart.Render()
	fmt.Println(err)
	// Output:
	// true
	// true
	// true
	// hyperplot: mark 0 (Line "Toronto"): Class name "hp-s3" is reserved (hp and hp-* are hyperplot's)
}

func ExampleRuleX() {
	// Vertical rules mark moments on the x axis, such as deploys. Their
	// labels sit at the top of the plot, and the description names them.
	start := time.Date(2026, time.March, 3, 14, 0, 0, 0, time.UTC)
	x := make(plot.Times, 7)
	for i := range x {
		x[i] = start.Add(time.Duration(i) * 10 * time.Minute)
	}
	chart := plot.Chart{
		ID: "errors", Title: "Errors",
		Marks: []plot.Mark{
			plot.Line{Name: "5xx", X: x, Y: []float64{2, 3, 2, 9, 4, 2, 2}},
			plot.RuleX{
				X:      plot.Times{start.Add(25 * time.Minute)},
				Labels: []string{"Deploy v2.1"},
				Class:  "deploy",
			},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	s := string(svg)
	fmt.Println(strings.Contains(s, `class="hp-rule hp-rule-x hp-xa deploy"`))
	fmt.Println(strings.Contains(s, ">Deploy v2.1</text>"))
	fmt.Println(strings.Contains(s, "Marked: Deploy v2.1 at Mar 3, 2026 2:25 PM."))
	// Output:
	// true
	// true
	// true
}

func ExampleSpanX() {
	// Shaded ranges mark periods on the x axis. A page's stylesheet can
	// color them through Class; with a selector of three classes it wins
	// over the theme's .hp .hp-span in any order:
	//
	//	.hp .hp-span.pp-edm { fill: #c8102e; fill-opacity: .15 }
	minute := plot.Floats{0, 10, 20, 30, 40, 50, 60}
	chart := plot.Chart{
		ID: "game", Title: "Shots",
		X: plot.Axis{Domain: [2]float64{0, 65}},
		Marks: []plot.Mark{
			plot.Line{Name: "Shots", X: minute, Y: []float64{0, 6, 11, 19, 24, 30, 33}, Curve: plot.CurveStep},
			plot.SpanX{
				From:   plot.Floats{4.2, 31},
				To:     plot.Floats{6.2, 33},
				Labels: []string{"PP", ""},
				Class:  "pp-edm",
			},
			plot.SpanY{From: 20, To: 25, Label: "Target"},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	s := string(svg)
	fmt.Println(strings.Count(s, `class="hp-span hp-xa pp-edm"`), "ranges")
	fmt.Println(strings.Count(s, `class="hp-span"`), "y range")
	fmt.Println(s[strings.Index(s, "Shaded"):strings.Index(s, "</desc>")])
	// Output:
	// 2 ranges
	// 1 y range
	// Shaded: PP from 4.2 to 6.2; from 31 to 33. Shaded on the y axis: Target from 20 to 25.
}

func ExampleShape() {
	// Shapes draw markings in data units under the data: here a 200 × 85
	// ft rink with rounded corners, its center line and center circle,
	// under two shots. EqualScale keeps a foot the same length on both
	// axes, so the circle is round: the plot shrinks to fit and is
	// centered. Each Shape is one path, colored by its Class from the
	// page's own stylesheet.
	chart := plot.Chart{
		ID: "shots", Title: "Shots", EqualScale: true, Legend: plot.LegendHide,
		X: plot.Axis{Domain: [2]float64{-100, 100}, Hide: true, NoLine: true},
		Y: plot.Axis{Domain: [2]float64{-42.5, 42.5}, Hide: true, NoGrid: true},
		Marks: []plot.Mark{
			plot.Shape{
				Figures: []plot.Figure{plot.ShapeRect(-100, -42.5, 100, 42.5, 28)},
				Class:   "boards", Label: "Drawn over a hockey rink",
			},
			plot.Shape{
				Figures: []plot.Figure{plot.ShapeLine(0, -42.5, 0, 42.5), plot.ShapeCircle(0, 0, 15)},
				Class:   "red",
			},
			plot.Dot{Name: "Shots", X: plot.Floats{-80, 62}, Y: []float64{8, -6}},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	s := string(svg)
	fmt.Println(strings.Count(s, `<path class="hp-shape hp-xa `))
	fmt.Println(strings.Contains(s, `data-hp-plot="8 30.25 628 293.75"`)) // 3.1 px per foot both ways
	fmt.Println(strings.Contains(s, "hp-baseline"))
	fmt.Println(strings.Contains(s, "Drawn over a hockey rink."))
	// Output:
	// 2
	// true
	// false
	// true
}

func ExampleCells() {
	// A heat map of shots on a rink: BinXY counts them in 10 ft cells,
	// NiceThresholds picks round steps once for the period, and Cells
	// draws each cell with a shot in its step's class of the ramp.
	// The shots are drawn over the cells (listed after them, their slot
	// pinned), and the rink's center line over both (Shape.Over).
	xs := []float64{62, 65, 71, 74, 78, 80, 84, 85, 86, -70}
	ys := []float64{-12, 8, 4, -3, 2, -1, 1, 0, -2, 20}
	counts := plot.BinXY(xs, ys, -100, -45, 10, 20, 9)
	chart := plot.Chart{
		ID: "heat", Title: "Shots", EqualScale: true,
		X: plot.Axis{Domain: [2]float64{-100, 100}, Hide: true, NoLine: true},
		Y: plot.Axis{Domain: [2]float64{-42.5, 42.5}, Hide: true, NoGrid: true},
		Marks: []plot.Mark{
			plot.Cells{
				Name: "Shot count", X0: -100, Y0: -45, Size: 10, Cols: 20,
				Values: counts, Thresholds: plot.NiceThresholds(counts, 3),
			},
			plot.Dot{Name: "Shots", Slot: 1, X: plot.Floats(xs), Y: ys},
			plot.Shape{Figures: []plot.Figure{plot.ShapeLine(0, -42.5, 0, 42.5)}, Class: "red", Over: true},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	s := string(svg)
	fmt.Println(plot.NiceThresholds(counts, 3))
	fmt.Println(strings.Count(s, `class="hp-cell `), strings.Count(s, `class="hp-cell hp-q7"`))
	fmt.Println(strings.Contains(s, `<g class="hp-overlay"`))
	fmt.Println(strings.Contains(s, `[0,"Shot count","4"]`)) // no color key: slot 0
	// Output:
	// [2 3]
	// 5 2
	// true
	// true
}

func ExampleBinXY() {
	// Two columns and two rows of 5 by 5: a point on a cell's lower or
	// left edge counts in that cell, and one on the grid's far edge in the
	// last; a point outside is skipped, and a cell with none is NaN.
	counts := plot.BinXY(
		[]float64{0, 4.9, 5, 10, 11},
		[]float64{0, 0, 5, 10, 1},
		0, 0, 5, 2, 2)
	fmt.Println(counts)
	// Output:
	// [2 NaN NaN 2]
}

func ExampleRatio() {
	// Goals per shot: a cell with shots and no goals (NaN from BinXY) is
	// 0%, one with fewer shots than the minimum is left empty.
	goals := []float64{math.NaN(), 2, 1}
	shots := []float64{12, 8, 2}
	fmt.Println(plot.Ratio(goals, shots, 3))
	// Output:
	// [0 0.25 NaN]
}

func ExampleNiceThresholds() {
	// Five steps over a season's rates: four round edges.
	fmt.Println(plot.NiceThresholds([]float64{0.02, 0.31, 0.17, 0.08}, 5))
	// Output:
	// [0.1 0.2 0.3 0.4]
}

func ExampleTypeSizes() {
	// A design that draws chart text at 16 on a 640-wide chart keeps the
	// base FontSize at 12 and sizes each kind of text: the layout makes
	// room for each size. BarRadius squares the bars, and DirectLabels
	// leaves the series names to the legend.
	quarter := plot.Categories{"Q1", "Q2", "Q3", "Q4"}
	chart := plot.Chart{
		ID: "revenue", Title: "Revenue",
		FontSize: 12,
		TypeSizes: plot.TypeSizes{
			Tick: 16, AxisLabel: 15, RuleLabel: 16, DotLabel: 16, DirectLabel: 16, Legend: 16,
		},
		BarRadius:    plot.SquareCorners,
		DirectLabels: plot.DirectLabelsHide,
		Y:            plot.Axis{Label: "USD (k)"},
		Marks: []plot.Mark{
			plot.Bar{Name: "Products", X: quarter, Y: []float64{120, 135, 150, 170}},
			plot.Bar{Name: "Services", X: quarter, Y: []float64{40, 42, 55, 61}},
			plot.RuleY{Y: 160, Label: "Target"},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	s := string(svg)
	// The root keeps FontSize; the legend and the y axis carry their
	// size once, on their group.
	fmt.Println(strings.Contains(s, `font-family="system-ui, -apple-system, 'Segoe UI', sans-serif" font-size="12"`))
	fmt.Println(strings.Contains(s, `<g class="hp-legend" aria-hidden="true" font-size="16">`))
	fmt.Println(strings.Contains(s, `<g class="hp-axis hp-axis-y" aria-hidden="true" font-size="16">`))
	fmt.Println(strings.Count(s, `A0,0,0,0,1`), "square corners")
	// Output:
	// true
	// true
	// true
	// 16 square corners
}

func ExampleSparkline() {
	spark := plot.Sparkline{Values: []float64{3, 4, 2, 6}, Label: "Requests per second", Width: 60, Height: 20}
	svg, err := spark.Render()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(svg))
	// Output:
	// <svg xmlns="http://www.w3.org/2000/svg" class="hp-spark" viewBox="0 0 60 20" width="60" height="20" role="img" aria-label="Requests per second: first 3, min 2, max 6, last 6"><g class="hp-s1"><path class="hp-line" d="M4,13L21.33,10L38.67,16L56,4" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"/><circle class="hp-end" cx="56" cy="4" r="2.5" fill="currentColor"/></g></svg>
}

func ExampleSparkline_HTML() {
	// HTML returns template.HTML, so a template embeds the sparkline
	// without a conversion of its own.
	tile := template.Must(template.New("tile").Parse(`<div class="tile"><b>{{.Value}}</b>{{.Spark}}</div>`))
	spark, err := plot.Sparkline{Values: []float64{198, 180, 240, 212}, Label: "p99 latency", Unit: " ms"}.HTML()
	if err != nil {
		log.Fatal(err)
	}
	var b strings.Builder
	if err := tile.Execute(&b, map[string]any{"Value": "212 ms", "Spark": spark}); err != nil {
		log.Fatal(err)
	}
	fmt.Println(strings.Contains(b.String(), `aria-label="p99 latency: first 198 ms, min 180 ms, max 240 ms, last 212 ms"`))
	// Output: true
}

func ExampleStylesheet() {
	// Serve the stylesheet once; every chart on the page uses it.
	http.HandleFunc("/hyperplot.css", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		fmt.Fprint(w, plot.Stylesheet())
	})
}

func ExampleTheme_CSS() {
	theme := plot.DefaultTheme()
	theme.Light.Series[0] = "#0b6bcb" // a brand blue for slot 1
	css := theme.CSS()
	fmt.Println(strings.Contains(css, "--hp-series-1:#0b6bcb;"))
	// Output: true
}

func ExampleTraceTheme() {
	// Serve TraceTheme().CSS() in place of Stylesheet() to give every
	// chart on the page hyperplot's branded palette.
	css := plot.TraceTheme().CSS()
	fmt.Println(strings.Contains(css, "--hp-series-1:#a88d00;"))
	// Output: true
}

func ExampleAxis_log() {
	// Latency percentiles spread over decades: a log Y axis gives each
	// the same room. A value at or below zero has no place on it, so it
	// is left out and counted.
	start := time.Date(2026, 3, 3, 14, 0, 0, 0, time.UTC)
	x := plot.Times{start, start.Add(time.Minute), start.Add(2 * time.Minute)}
	chart := &plot.Chart{
		Title: "Latency",
		Y:     plot.Axis{Log: true, Unit: " ms"},
		Marks: []plot.Mark{
			plot.Line{Name: "p50", X: x, Y: []float64{3.2, 0, 4.1}},
			plot.Line{Name: "p99", X: x, Y: []float64{120, 1900, 260}},
		},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	_, desc, _ := strings.Cut(string(svg), "Y axis")
	desc, _, _ = strings.Cut(desc, "</desc>")
	fmt.Println("Y axis" + desc)

	// Bars are lengths from zero, which a log axis does not have.
	chart.Marks = []plot.Mark{plot.Bar{Name: "Errors", X: plot.Categories{"eu"}, Y: []float64{3}}}
	_, err = chart.Render()
	fmt.Println(err)
	// Output:
	// Y axis 2 to 2,000 ms, log scale. 1 value at or below zero is not shown.
	// hyperplot: mark 0 (Bar "Errors"): bars need a linear Y axis; a log axis has no zero
}

// Long names read best beside horizontal bars. X still holds the
// categories and Y the values, and without a Height the chart is as tall as
// its rows need.
func ExampleChart_horizontal() {
	c := plot.Chart{
		ID: "sales", Title: "Sales by region", Width: 400, Horizontal: true,
		X: plot.Axis{Label: "Region", WrapLabels: true},
		Marks: []plot.Mark{plot.Bar{
			Name: "Sales",
			X:    plot.Categories{"North America", "Europe, Middle East and Africa", "Asia Pacific"},
			Y:    []float64{320, 210, 145},
		}},
	}
	b, err := c.Render()
	if err != nil {
		log.Fatal(err)
	}
	// Every category has a row band, the pointer's target and tooltip.
	for _, m := range regexp.MustCompile(`class="hp-hit" data-hp-i="(\d)".*?<title>(.*?)</title>`).FindAllSubmatch(b, -1) {
		fmt.Printf("%s: %s\n", m[1], m[2])
	}
	fmt.Printf("%s\n", regexp.MustCompile(`height="\d+"`).Find(b))
	// Output:
	// 0: North America: Sales 320
	// 1: Europe, Middle East and Africa: Sales 210
	// 2: Asia Pacific: Sales 145
	// height="144"
}

// A Funnel shows how many go on from each stage of a process to the next.
func ExampleFunnel() {
	c := plot.Chart{
		ID: "signup", Title: "Signup funnel",
		Marks: []plot.Mark{plot.Funnel{
			Name: "People",
			X:    plot.Categories{"Visit", "Sign up", "Start a trial", "Pay"},
			Y:    []float64{12000, 4800, 1920, 310},
		}},
	}
	b, err := c.Render()
	if err != nil {
		log.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`<text class="hp-label"[^>]*>(.*?)</text>`).FindAllSubmatch(b, -1) {
		fmt.Printf("%s\n", m[1])
	}
	fmt.Printf("%s\n", regexp.MustCompile(`<desc[^>]*>.*?</desc>`).Find(b))
	// Output:
	// 12,000
	// 4,800 · 40%
	// 1,920 · 40%
	// 310 · 16.1%
	// <desc id="signup-desc">Funnel of People over 4 stages, from Visit (12,000) to Pay (310): 2.58% of the first stage.</desc>
}

// A Bullet compares each category's value with its target, over ranges
// that say how good a value is.
func ExampleBullet() {
	c := plot.Chart{
		Title:      "Revenue by region",
		Horizontal: true, // room for the names
		Y:          plot.Axis{Unit: " K"},
		Marks: []plot.Mark{plot.Bullet{
			Name:   "Revenue",
			X:      plot.Categories{"North America", "Europe", "Asia Pacific"},
			Y:      []float64{270, 210, 140},
			Target: []float64{250, 240, math.NaN()}, // no target for Asia Pacific
			Ranges: []plot.Range{{To: 150, Label: "Poor"}, {To: 225, Label: "Satisfactory"}, {To: 300, Label: "Good"}},
		}},
	}
	svg, err := c.Render()
	if err != nil {
		log.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`data-hp-i="\d"[^>]*><title>(.*?)</title>`).FindAllSubmatch(svg, -1) {
		fmt.Printf("%s\n", m[1])
	}
	// Output:
	// North America: Revenue 270 K; Target 250 K; Range Good
	// Europe: Revenue 210 K; Target 240 K; Range Satisfactory
	// Asia Pacific: Revenue 140 K; Range Poor
}

// Two Dumbbell marks compare two measurements of every category; the second
// one's values carry the change.
func ExampleDumbbell() {
	states := plot.Categories{"Ohio", "Iowa", "Utah"}
	c := plot.Chart{
		Title:      "Share with a degree",
		Horizontal: true, // a row per state
		Y:          plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Dumbbell{Name: "2020", X: states, Y: []float64{46, 58, 50}},
			plot.Dumbbell{Name: "2025", X: states, Y: []float64{58, 47, 50}},
		},
	}
	svg, err := c.Render()
	if err != nil {
		log.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`data-hp-i="\d"[^>]*><title>(.*?)</title>`).FindAllSubmatch(svg, -1) {
		fmt.Printf("%s\n", m[1])
	}
	fmt.Printf("%s\n", regexp.MustCompile(`2025 is [^.]*`).Find(svg))
	// Output:
	// Ohio: 2020 46%, 2025 58%; Change +12%
	// Iowa: 2020 58%, 2025 47%; Change −11%
	// Utah: 2020 50%, 2025 50%; Change 0%
	// 2025 is higher in 1, lower in 1, equal in 1
}

// Lines over two categories, with Points and EndLabels, make a slope chart:
// the names and values stand at the ends of the lines.
func ExampleLine_endLabels() {
	years := plot.Categories{"2020", "2025"}
	c := plot.Chart{
		Title: "Share with a degree",
		Width: 360, Height: 300,
		Y: plot.Axis{Unit: "%", Hide: true, NoGrid: true}, // the labels give the values
		Marks: []plot.Mark{
			plot.Line{Name: "Ohio", X: years, Y: []float64{46, 58}, Points: true, EndLabels: true},
			plot.Line{Name: "Iowa", X: years, Y: []float64{58, 47}, Points: true, EndLabels: true},
		},
	}
	svg, err := c.Render()
	if err != nil {
		log.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`<text class="hp-label hp-end-label"[^>]*>(.*?)</text>`).FindAllSubmatch(svg, -1) {
		fmt.Printf("%s\n", m[1])
	}
	// Output:
	// Ohio 46%
	// Iowa 58%
	// 58% Ohio
	// 47% Iowa
}

// Diverging marks stack the answers of a survey on both sides of a center
// line, the neutral one over it. Values are magnitudes.
func ExampleDiverging() {
	questions := plot.Categories{"Service was quick", "Prices are fair"}
	c := plot.Chart{
		Title:      "What visitors say",
		Horizontal: true, // room for the questions
		Y:          plot.Axis{Unit: "%"},
		Marks: []plot.Mark{
			plot.Diverging{Name: "Disagree", X: questions, Y: []float64{17, 48}},
			plot.Diverging{Name: "Neutral", X: questions, Y: []float64{15, 12}, Neutral: true},
			plot.Diverging{Name: "Agree", X: questions, Y: []float64{68, 40}},
		},
	}
	svg, err := c.Render()
	if err != nil {
		log.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`data-hp-i="\d"[^>]*><title>(.*?)</title>`).FindAllSubmatch(svg, -1) {
		fmt.Printf("%s\n", m[1])
	}
	fmt.Printf("%s\n", regexp.MustCompile(`<desc[^>]*>(.*?)</desc>`).FindSubmatch(svg)[1])
	// Output:
	// Service was quick: Disagree 17%, Neutral 15%, Agree 68%
	// Prices are fair: Disagree 48%, Neutral 12%, Agree 40%
	// Horizontal diverging bar chart of 3 levels from Disagree to Agree, Neutral centered, for 2 categories from Service was quick to Prices are fair. Values up to 80% on either side of the center line.
}

// A Gauge shows one value on a scale of its own. Set Target to math.NaN()
// for a gauge without one.
func ExampleGauge() {
	c := plot.Chart{
		Title: "CPU load",
		Width: 240, Height: 160,
		Y: plot.Axis{Unit: "%"},
		Marks: []plot.Mark{plot.Gauge{
			Name: "CPU", Value: 72, Min: 0, Max: 100, Target: 80,
			Ranges: []plot.Range{{To: 50, Label: "Low"}, {To: 80, Label: "Good"}, {To: 100, Label: "High"}},
		}},
	}
	svg, err := c.Render()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s\n", regexp.MustCompile(`<title>(.*?)</title>`).FindSubmatch(svg)[1])
	// Output: CPU: 72%; Target 80%; Range Good; Scale 0% to 100%
}

func ExamplePie() {
	c := plot.Chart{
		Title: "Cloud spend by service",
		Marks: []plot.Mark{plot.Pie{
			Name: "Spend",
			X:    plot.Categories{"Compute", "Storage", "Network"},
			Y:    []float64{450, 350, 200},
			Hole: 0.6, // a donut
		}},
		Y: plot.Axis{Unit: " k"},
	}
	svg, err := c.Render()
	if err != nil {
		fmt.Println(err)
		return
	}
	_, title, _ := strings.Cut(string(svg), `data-hp-i="0"`)
	_, title, _ = strings.Cut(title, "<title>")
	title, _, _ = strings.Cut(title, "</title>")
	fmt.Println(title)
	// Output: Compute: Spend 450 k; Share 45%
}

func ExampleHeatmap() {
	c := plot.Chart{
		Title: "Latency by day and part of the day",
		Marks: []plot.Mark{plot.Heatmap{
			Name:       "p95",
			X:          plot.Categories{"Morning", "Evening", "Morning"},
			Rows:       plot.Categories{"Monday", "Monday", "Tuesday"},
			Y:          []float64{42, 118, 57},
			Thresholds: []float64{50, 100},
		}},
		Y: plot.Axis{Unit: " ms"},
	}
	svg, err := c.Render()
	if err != nil {
		fmt.Println(err)
		return
	}
	// The cells stand row by row; Tuesday evening is not in the data.
	for i := range 4 {
		_, title, _ := strings.Cut(string(svg), `data-hp-i="`+strconv.Itoa(i)+`"`)
		_, title, _ = strings.Cut(title, "<title>")
		title, _, _ = strings.Cut(title, "</title>")
		fmt.Println(title)
	}
	// Output:
	// Monday, Morning: p95 42 ms
	// Monday, Evening: p95 118 ms
	// Tuesday, Morning: p95 57 ms
	// Tuesday, Evening: p95 no data
}

func ExampleTreemap() {
	c := plot.Chart{
		Title: "Spend by service",
		Marks: []plot.Mark{
			plot.Treemap{Name: "Cloud", X: plot.Categories{"Compute", "Storage"}, Y: []float64{450, 250}},
			plot.Treemap{Name: "People", X: plot.Categories{"Salaries", "Training"}, Y: []float64{280, 20}},
		},
		Y: plot.Axis{Label: "Spend", Unit: " k"},
	}
	svg, err := c.Render()
	if err != nil {
		fmt.Println(err)
		return
	}
	_, title, _ := strings.Cut(string(svg), `data-hp-i="0"`)
	_, title, _ = strings.Cut(title, "<title>")
	title, _, _ = strings.Cut(title, "</title>")
	fmt.Println(title)
	// Output: Cloud, Compute: Spend 450 k; Share 45%; Of group 64.3%
}

func ExampleRadar() {
	aspects := plot.Categories{"Speed", "Range", "Comfort", "Price"}
	c := plot.Chart{
		Title: "Two cars, scored",
		Marks: []plot.Mark{
			plot.Radar{Name: "2025", X: aspects, Y: []float64{80, 72, 60, 45}},
			plot.Radar{Name: "2026", X: aspects, Y: []float64{65, 88, 82, 75}},
		},
		Y: plot.Axis{Domain: [2]float64{0, 100}},
	}
	svg, err := c.Render()
	if err != nil {
		fmt.Println(err)
		return
	}
	_, title, _ := strings.Cut(string(svg), `data-hp-i="0"`)
	_, title, _ = strings.Cut(title, "<title>")
	title, _, _ = strings.Cut(title, "</title>")
	fmt.Println(title)
	// Output: Speed: 2025 80, 2026 65
}

func ExampleUnits() {
	c := plot.Chart{
		Title: "Staff by team",
		Marks: []plot.Mark{plot.Units{
			Name: "Staff", Per: 10, Icon: plot.IconPerson,
			X: plot.Categories{"Engineering", "Design"}, Y: []float64{37, 12},
		}},
		Y: plot.Axis{Unit: " people"},
	}
	svg, err := c.Render()
	if err != nil {
		fmt.Println(err)
		return
	}
	// Four icons for 37, and one for 12: the text keeps the value.
	_, s, _ := strings.Cut(string(svg), `class="hp-units"`)
	d, s, _ := strings.Cut(s, "<title>")
	title, _, _ := strings.Cut(s, "</title>")
	fmt.Println(strings.Count(d, "M"), "icons;", title)
	// Output: 4 icons; Staff · Engineering: 37 people
}

// Three regions side by side: the same axes, the same colors, and a plot of
// the same size at the same place in each svg. The page lays them out, with
// one legend for all.
func ExampleAlign() {
	hours := plot.Floats{0, 6, 12, 18}
	panel := func(id, region string, orders, returns []float64) plot.Chart {
		return plot.Chart{
			ID: id, Title: "Orders, " + region, Width: 240, Height: 160,
			Legend: plot.LegendHide,
			Marks: []plot.Mark{
				plot.Line{Name: "Orders", X: hours, Y: orders},
				plot.Line{Name: "Returns", X: hours, Y: returns},
			},
		}
	}
	panels, err := plot.Align([]plot.Chart{
		panel("eu", "EU", []float64{40, 90, 120, 70}, []float64{4, 6, 9, 5}),
		panel("us", "US", []float64{310, 180, 260, 420}, []float64{22, 12, 18, 35}),
	}, plot.ShareXY)
	if err != nil {
		log.Fatal(err)
	}
	for i := range panels {
		c := &panels[i]
		if _, err := c.Render(); err != nil {
			log.Fatal(err)
		}
		fmt.Println(c.Title, c.Y.Domain)
	}
	// Output:
	// Orders, EU [0 600]
	// Orders, US [0 600]
}

func ExampleFold() {
	teams := plot.Categories{"Web", "API", "Data", "Mail", "Docs", "Ops", "QA"}
	hours := []float64{120, 310, 95, 12, 8, 240, 20}
	x, y := plot.Fold(teams, hours, 4, "Other")
	fmt.Println(x, y)

	c := plot.Chart{
		Title: "Hours by team",
		Marks: []plot.Mark{plot.Pie{Name: "Hours", X: x, Y: y, Other: "Other"}},
	}
	_, err := c.Render()
	fmt.Println(err)
	// Output:
	// [Web API Data Ops Other] [120 310 95 240 40]
	// <nil>
}

func ExampleMap() {
	type row struct {
		Day   string
		Count float64
	}
	rows := []row{{"Mon", 3}, {"Tue", 5}}
	bar := plot.Bar{
		Name: "Count",
		X:    plot.Map(rows, func(r row) string { return r.Day }),
		Y:    plot.Map(rows, func(r row) float64 { return r.Count }),
	}
	fmt.Println(bar.X, bar.Y)
	// Output: [Mon Tue] [3 5]
}
