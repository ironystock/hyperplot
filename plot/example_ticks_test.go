package plot_test

import (
	"fmt"
	"log"
	"strings"

	"github.com/ironystock/hyperplot/plot"
)

// xTickLabels returns the text of the x tick labels in a rendered chart.
func xTickLabels(svg string) []string {
	_, axis, _ := strings.Cut(svg, `<g class="hp-axis hp-axis-x"`)
	axis, _, _ = strings.Cut(axis, "</g>")
	var out []string
	for _, el := range strings.Split(axis, `<text class="hp-tick"`)[1:] {
		_, el, _ = strings.Cut(el, ">")
		text, _, _ := strings.Cut(el, "<")
		out = append(out, text)
	}
	return out
}

func ExampleAxis_categoryFormat() {
	// On a narrow chart the long shot types would thin the axis to every
	// second band. Short tick labels fit every band, and the bars' titles,
	// the tooltips, the data table and the description keep the full
	// names.
	shots := plot.Categories{"Wrist", "Snap", "Slap", "Backhand", "Tip-in", "Deflection", "Wrap-around", "Bat"}
	short := map[string]string{"Backhand": "Bkhd", "Tip-in": "Tip", "Deflection": "Defl", "Wrap-around": "Wrap"}
	chart := plot.Chart{
		ID: "shots", Width: 366, Height: 220,
		TypeSizes: plot.TypeSizes{Tick: 12},
		X: plot.Axis{CategoryFormat: func(c string) string {
			if s, ok := short[c]; ok {
				return s
			}
			return c
		}},
		Marks: []plot.Mark{plot.Bar{Name: "Goals", X: shots, Y: []float64{9, 4, 3, 2, 5, 2, 1, 1}}},
	}
	svg, err := chart.Render()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(xTickLabels(string(svg)))
	fmt.Println(strings.Contains(string(svg), "<title>Goals · Backhand: 2</title>"))
	// Output:
	// [Wrist Snap Slap Bkhd Tip Defl Wrap Bat]
	// true
}

func ExampleAxis_keepTick() {
	// A game's goals, with a band at the end of each period. Where the
	// labels must be thinned, the period ends keep theirs, and the goals
	// between them are thinned around them.
	moments := plot.Categories{
		"P1 03:12", "P1 07:45", "P1 11:02", "P1 15:30", "End P1",
		"P2 02:10", "P2 05:44", "P2 09:09", "P2 13:13", "End P2",
		"P3 01:01", "P3 04:40", "P3 08:08", "P3 12:21", "P3 16:16", "End P3",
	}
	chart := plot.Chart{
		ID: "game", Width: 480, Height: 220,
		Marks: []plot.Mark{plot.Bar{Name: "Shots", X: moments, Y: make([]float64, len(moments))}},
	}
	for _, keep := range []func(string) bool{nil, func(c string) bool { return strings.HasPrefix(c, "End ") }} {
		chart.X.KeepTick = keep
		svg, err := chart.Render()
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%q\n", xTickLabels(string(svg)))
	}
	// Output:
	// ["P1 03:12" "P1 15:30" "P2 05:44" "End P2" "P3 08:08" "End P3"]
	// ["P1 03:12" "End P1" "End P2" "P3 08:08" "End P3"]
}

// tickRows returns the x tick labels of a rendered chart, those whose
// baseline is y after "y=y:", each label's lines joined by "/".
func tickRows(svg string) []string {
	_, axis, _ := strings.Cut(svg, `<g class="hp-axis hp-axis-x"`)
	axis, _, _ = strings.Cut(axis, "</g>")
	var rows []string
	byY := map[string][]string{}
	for _, el := range strings.Split(axis, `<text class="hp-tick"`)[1:] {
		_, y, _ := strings.Cut(el, ` y="`)
		y, _, _ = strings.Cut(y, `"`)
		_, el, _ = strings.Cut(el, ">")
		el, _, _ = strings.Cut(el, "</text>")
		var lines []string
		for _, l := range strings.Split(el, "</tspan>") {
			if _, line, ok := strings.Cut(l, "<tspan"); ok {
				_, line, _ = strings.Cut(line, ">")
				lines = append(lines, line)
			} else if l != "" {
				lines = append(lines, l)
			}
		}
		if byY[y] == nil {
			rows = append(rows, y)
		}
		byY[y] = append(byY[y], strings.Join(lines, "/"))
	}
	out := make([]string, len(rows))
	for i, y := range rows {
		out[i] = "y=" + y + ": " + strings.Join(byY[y], " ")
	}
	return out
}

func ExampleAxis_wrapLabels() {
	// On a narrow chart, labels that would be thinned or truncated wrap
	// after a space or an en dash, or, with no break to use, alternate
	// between two rows. The second row is kept whether or not it is used.
	for _, x := range []plot.Categories{
		{"Wrist", "Snap", "Slap", "Backhand", "Tip-in", "Deflected", "Wrap-around", "Poke"},
		{"0–10 ft", "10–20 ft", "20–30 ft", "30–40 ft", "40–50 ft", "50–60 ft", "60–70 ft", "70–80 ft"},
		{"0–10", "10–20", "20–30", "30–40", "40–60", "60+"},
	} {
		chart := plot.Chart{
			ID: "shots", Width: 366, Height: 220,
			TypeSizes: plot.TypeSizes{Tick: 12},
			X:         plot.Axis{WrapLabels: true},
			Marks:     []plot.Mark{plot.Bar{Name: "Shots", X: x, Y: make([]float64, len(x))}},
		}
		svg, err := chart.Render()
		if err != nil {
			log.Fatal(err)
		}
		for _, row := range tickRows(string(svg)) {
			fmt.Println(row)
		}
	}
	// Output:
	// y=200: Wrist Slap Tip-in Wrap-around
	// y=214: Snap Backhand Deflected Poke
	// y=200: 0–/10 ft 10–/20 ft 20–/30 ft 30–/40 ft 40–/50 ft 50–/60 ft 60–/70 ft 70–/80 ft
	// y=200: 0–10 10–20 20–30 30–40 40–60 60+
}
