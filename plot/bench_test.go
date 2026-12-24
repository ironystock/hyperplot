package plot

import (
	"math"
	"math/rand/v2"
	"strconv"
	"testing"
	"time"
)

// The benchmarks draw charts of the sizes that pages show: up to about
// 1,000 points, or a mark's own cap. A larger chart costs the browser more
// than the server, so its render time says nothing useful.

func benchTimes(n int) Times {
	x := make(Times, n)
	for i := range x {
		x[i] = t0.Add(time.Duration(i) * time.Second)
	}
	return x
}

func benchValues(n int, phase float64) []float64 {
	y := make([]float64, n)
	for i := range y {
		y[i] = 50 + 30*math.Sin(float64(i)/20+phase) + float64(i%7)
	}
	return y
}

func benchRender(b *testing.B, c *Chart) {
	b.Helper()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := c.Render(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRenderLine1000(b *testing.B) {
	benchRender(b, &Chart{Title: "One line", Marks: []Mark{Line{Name: "a", X: benchTimes(1000), Y: benchValues(1000, 0)}}})
}

func BenchmarkRenderLines8x200(b *testing.B) {
	x := benchTimes(200)
	var marks []Mark
	for i := range 8 {
		marks = append(marks, Line{Name: "series " + strconv.Itoa(i), X: x, Y: benchValues(200, float64(i)), Curve: CurveMonotone})
	}
	benchRender(b, &Chart{Title: "Eight lines", Marks: marks})
}

func BenchmarkRenderBars50(b *testing.B) {
	cats := make(Categories, 50)
	for i := range cats {
		cats[i] = "c" + strconv.Itoa(i)
	}
	benchRender(b, &Chart{Title: "Bars", Marks: []Mark{Bar{Name: "a", X: cats, Y: benchValues(50, 0)}}})
}

// BenchmarkRenderWaterfall50 draws a waterfall of 50 steps, every tenth a
// subtotal: 50 bars, 49 links and their native titles.
func BenchmarkRenderWaterfall50(b *testing.B) {
	cats := make(Categories, 50)
	totals := make([]bool, 50)
	y := benchValues(50, 0)
	for i := range cats {
		cats[i] = "s" + strconv.Itoa(i)
		totals[i] = i%10 == 9
		y[i] -= 55
	}
	benchRender(b, &Chart{Title: "Waterfall", Marks: []Mark{Waterfall{Name: "a", X: cats, Y: y, Totals: totals}}})
}

// benchSamples returns cats categories of n samples each, normal around
// a different center per category (Tukey fences leave about 0.7% beyond),
// from a fixed seed.
func benchSamples(cats, n int) (Categories, [][]float64) {
	r := rand.New(rand.NewPCG(1, 2))
	x := make(Categories, cats)
	samples := make([][]float64, cats)
	for c := range cats {
		x[c] = "c" + strconv.Itoa(c)
		s := make([]float64, n)
		for i := range s {
			s[i] = 100 + 10*float64(c) + 15*r.NormFloat64()
		}
		samples[c] = s
	}
	return x, samples
}

// BenchmarkRenderBox2x8 draws the typical box plot: two series over eight
// categories of 200 samples each.
func BenchmarkRenderBox2x8(b *testing.B) {
	x, a := benchSamples(8, 200)
	_, c := benchSamples(8, 200)
	benchRender(b, &Chart{Title: "Boxes", Marks: []Mark{Box{Name: "a", X: x, Samples: a}, Box{Name: "b", X: x, Samples: c}}})
}

// BenchmarkRenderBox4x1000 draws a box plot of many samples, four
// categories of 1,000: one sort per category (plan §5.2), and the outliers
// (normal tails beyond Tukey's fences, about 0.7%).
func BenchmarkRenderBox4x1000(b *testing.B) {
	x, s := benchSamples(4, 1000)
	benchRender(b, &Chart{Title: "Many samples", Marks: []Mark{Box{Name: "a", X: x, Samples: s}}})
}

// BenchmarkRenderPie6 draws a donut of six slices, the most a Pie has,
// with its labels in columns.
func BenchmarkRenderPie6(b *testing.B) {
	benchRender(b, &Chart{Title: "Slices", Marks: []Mark{Pie{
		Name: "Spend", X: Categories{"Compute", "Storage", "Network", "Support", "Tax", "Other"},
		Y: []float64{900, 40, 20, 12, 8, 20}, Other: "Other", Hole: 0.6,
	}}})
}

// BenchmarkRenderHorizontal50 draws 50 horizontal bars, each with the row
// band the pointer hits.
func BenchmarkRenderHorizontal50(b *testing.B) {
	x := make(Categories, 50)
	for i := range x {
		x[i] = "category " + strconv.Itoa(i)
	}
	benchRender(b, &Chart{Title: "Bars", Horizontal: true, Marks: []Mark{Bar{Name: "a", X: x, Y: benchValues(50, 0)}}})
}

// BenchmarkRenderFunnel12 draws a funnel of twelve stages.
func BenchmarkRenderFunnel12(b *testing.B) {
	x, y := make(Categories, 12), make([]float64, 12)
	for i := range x {
		x[i], y[i] = "stage "+strconv.Itoa(i), 12000/float64(i+1)
	}
	benchRender(b, &Chart{Title: "Stages", Marks: []Mark{Funnel{Name: "People", X: x, Y: y}}})
}

// BenchmarkRenderBullet12 draws twelve bullets over three ranges, turned,
// each with a target.
func BenchmarkRenderBullet12(b *testing.B) {
	benchRender(b, &Chart{Title: "Bullets", Horizontal: true, Marks: []Mark{Bullet{
		Name: "a", X: numbered(12), Y: benchValues(12, 0), Target: benchValues(12, 1),
		Ranges: []Range{{20, "Poor"}, {60, "Satisfactory"}, {120, "Good"}},
	}}})
}

// BenchmarkRenderGauge draws a gauge with three ranges and a target.
func BenchmarkRenderGauge(b *testing.B) {
	benchRender(b, &Chart{Title: "CPU", Marks: []Mark{Gauge{
		Name: "CPU", Value: 72, Max: 100, Target: 80,
		Ranges: []Range{{50, "Low"}, {80, "Good"}, {100, "High"}},
	}}})
}

// BenchmarkRenderDumbbell50 draws two dumbbell marks over 50 categories,
// turned.
func BenchmarkRenderDumbbell50(b *testing.B) {
	x := numbered(50)
	benchRender(b, &Chart{Title: "Change", Horizontal: true, Marks: []Mark{
		Dumbbell{Name: "Before", X: x, Y: benchValues(50, 0)}, Dumbbell{Name: "After", X: x, Y: benchValues(50, 1)},
	}})
}

// BenchmarkRenderSlope8 draws a slope chart of eight lines, whose labels
// are close together.
func BenchmarkRenderSlope8(b *testing.B) {
	c := &Chart{Title: "Change"}
	for i := range 8 {
		c.Marks = append(c.Marks, slopeLine("Series "+strconv.Itoa(i), 50+float64(i), 60-float64(i%3)))
	}
	benchRender(b, c)
}

// BenchmarkRenderDiverging20 draws five levels over 20 categories, turned.
func BenchmarkRenderDiverging20(b *testing.B) {
	c := &Chart{Title: "Survey", Horizontal: true}
	for i := range 5 {
		c.Marks = append(c.Marks, Diverging{Name: "Level " + strconv.Itoa(i), X: numbered(20), Y: benchValues(20, float64(i)), Neutral: i == 2})
	}
	benchRender(b, c)
}

// BenchmarkRenderTreemap500 draws a treemap at the cap: 500 leaves of very
// uneven sizes in 8 groups.
func BenchmarkRenderTreemap500(b *testing.B) {
	benchRender(b, treemapAtCap())
}

// BenchmarkRenderHeatmap168 draws a heatmap of 7 days by 24 hours.
func BenchmarkRenderHeatmap168(b *testing.B) {
	benchRender(b, weekOfHours())
}

// BenchmarkRenderHeatmap2000 draws a heatmap at the cap, 40 rows of 50.
func BenchmarkRenderHeatmap2000(b *testing.B) {
	benchRender(b, heatmapAtCap())
}

// BenchmarkRenderRadar6x3 draws a radar of 3 series over 6 spokes.
func BenchmarkRenderRadar6x3(b *testing.B) {
	c := radarChart([]float64{80, 55, 72, 90, 60, 45}, []float64{65, 70, 88, 60, 82, 75}, []float64{50, 95, 40, 70, 77, 90})
	benchRender(b, c)
}

// BenchmarkRenderUnits1000 draws unit charts at the cap of 1,000 icons.
func BenchmarkRenderUnits1000(b *testing.B) {
	benchRender(b, unitsAtCap(IconPerson))
}

// BenchmarkRenderTreemap30 draws a treemap of 30 leaves in 3 groups.
func BenchmarkRenderTreemap30(b *testing.B) {
	c := &Chart{Title: "Spend", Y: Axis{Label: "Spend"}}
	for i := range 3 {
		m := Treemap{Name: "Group " + strconv.Itoa(i+1), X: numbered(10)}
		for j := range 10 {
			m.Y = append(m.Y, 1000/float64(1+i+j))
		}
		c.Marks = append(c.Marks, m)
	}
	benchRender(b, c)
}

// BenchmarkRenderCandle250 draws a year of daily candles (250 trading
// days on a time axis, prices in cents) with a 20-day moving average.
func BenchmarkRenderCandle250(b *testing.B) {
	const n = 250
	r := rand.New(rand.NewPCG(3, 4))
	x := make(Times, n)
	o, h, l, c := make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
	ma := make([]float64, n)
	price, sum := 100.0, 0.0
	for i := range n {
		x[i] = time.Date(2026, time.January, 1+i, 0, 0, 0, 0, time.UTC)
		cents := func(v float64) float64 { return math.Round(v*100) / 100 }
		o[i] = price
		price = cents(price + r.NormFloat64())
		c[i] = price
		h[i] = cents(math.Max(o[i], c[i]) + r.Float64())
		l[i] = cents(math.Min(o[i], c[i]) - r.Float64())
		sum += c[i]
		ma[i] = math.NaN()
		if i >= 20 {
			sum -= c[i-20]
		}
		if i >= 19 {
			ma[i] = sum / 20
		}
	}
	benchRender(b, &Chart{Title: "A year", Marks: []Mark{
		Candle{Name: "ACME", X: x, Open: o, High: h, Low: l, Close: c},
		Line{Name: "20-day average", X: x, Y: ma},
	}})
}

// BenchmarkRenderBins60 draws an hour of one-minute buckets, two stacked
// series.
func BenchmarkRenderBins60(b *testing.B) {
	e := benchTimes(61)
	benchRender(b, &Chart{Title: "An hour", Stack: true, Marks: []Mark{
		Bins{Name: "ok", Edges: e, Y: benchValues(60, 0)}, Bins{Name: "errors", Edges: e, Y: benchValues(60, 1)},
	}})
}

func BenchmarkSparkline(b *testing.B) {
	s := Sparkline{Values: benchValues(60, 0), Area: true}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := s.Render(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkAlign12 is a page of small multiples: twelve panels of three
// lines over 60 points, aligned and drawn.
func BenchmarkAlign12(b *testing.B) {
	x := make(Floats, 60)
	for i := range x {
		x[i] = float64(i)
	}
	charts := make([]Chart, 12)
	for p := range charts {
		c := Chart{ID: "p" + strconv.Itoa(p), Title: "Panel", Width: 240, Height: 160, Legend: LegendHide}
		for s := range 3 {
			y := make([]float64, len(x))
			for i := range y {
				y[i] = float64((i*(s+2)+p*7)%50 + s*40)
			}
			c.Marks = append(c.Marks, Line{Name: "s" + strconv.Itoa(s), X: x, Y: y})
		}
		charts[p] = c
	}
	b.ReportAllocs()
	for b.Loop() {
		panels, err := Align(charts, ShareXY)
		if err != nil {
			b.Fatal(err)
		}
		for i := range panels {
			if _, err := panels[i].Render(); err != nil {
				b.Fatal(err)
			}
		}
	}
}
