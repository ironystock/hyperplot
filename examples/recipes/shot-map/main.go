// Command shot-map serves a hockey shot map: shots drawn as dots over an
// NHL rink, the whole rink and its attacking half, and a season's shots
// binned into a heat map on the same rink, light and dark.
//
//	go run ./examples/recipes/shot-map            # http://localhost:8080
//	go run ./examples/recipes/shot-map -addr :9000
//	go run ./examples/recipes/shot-map -out out/shot-map   # write static files and exit
//
// With -out, each scheme is written as its own page (index.html,
// light.html, dark.html), linked by file name, with the stylesheets and
// hx-plot.js under static/. The charts draw no times, so every run writes
// the same bytes. The clock flags (-now, -speed, -utc) are accepted and
// checked, as every recipe's are, and change nothing.
//
// The pattern: the rink is not a chart type. rink() builds it from
// plot.Shape marks, lines, arcs, circles and rounded rectangles in feet,
// one Shape per group of markings with an author class each (boards, red,
// blue, crease…), and the shots are an ordinary plot.Dot series on top,
// with the goals a second one drawn as diamonds (Dot.Symbol).
// Chart.EqualScale makes a foot as long across the rink as along it, so
// the circles stay round; X.NoLine drops the axis line that would run along
// the bottom boards. The half rink is the same rink with X.Domain 0 to 100:
// the shots keep their coordinates and the plot's clip crops the rest.
//
// Copy rink() and rink.css into your own code: the hockey lives here, not
// in hyperplot. rink.css colors each class, light and dark, with three-class
// selectors inside @media (forced-colors: none), so a contrast theme gets
// the system colors the core stylesheet gives every shape. rinkTheme() is
// the default palette with an ice-colored surface, served in place of
// plot.Stylesheet(), so the dots' rings and the tooltip match the ice.
//
// The heat map: plot.BinXY counts the shots in square cells, NaN where a
// cell has none; plot.NiceThresholds picks round edges between five steps
// of color; plot.Cells draws each counted cell in its step's color, and an
// empty one not at all. The cells are opaque, so heatRink() is rink() with
// its lines drawn Over them. A chart for reading holds cells or dots, not
// both: the pointer and the keys reach both alike, so the chart of
// tonight's shots over the season's cells is for display only.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"flag"
	"fmt"
	"hash/fnv"
	"html/template"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/ironystock/hyperplot/client"
	"github.com/ironystock/hyperplot/plot"
)

var (
	//go:embed page.html
	pageHTML string
	//go:embed app.css
	appCSS string
	//go:embed rink.css
	rinkCSS string

	page = template.Must(template.New("page").Parse(pageHTML))
)

// contentSecurityPolicy is examples/dashboard's policy without its htmx
// CDN (this page's one script, hx-plot.js, comes from this origin). It
// allows no inline style, which is why the rink's colors live in rink.css
// and never in the SVG.
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; " +
	"style-src 'self'; img-src 'self' data:; connect-src 'self'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// exportPolicy is the policy the static export carries in a <meta> tag,
// since a static host may send no headers. frame-ancestors is left out:
// browsers ignore it in a <meta> and log a warning.
const exportPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; " +
	"img-src 'self' data:; base-uri 'none'; form-action 'none'"

// The rink in feet, with the origin at center ice and x along the rink.
// From the NHL's Official Rules 2024-2025, Section 1 (Rules 1 and 2, and
// the diagrams on pages iv and v):
// https://media.nhl.com/site/asset/public/ext/2024-25/2024-25Rules.pdf
const (
	rinkX        = 100.0 // Rule 1.2: 200 ft long
	rinkY        = 42.5  // Rule 1.2: 85 ft wide
	cornerRadius = 28.0  // Rule 1.2: corners are arcs of radius 28 ft
	goalLineX    = 89.0  // Rule 1.5: 11 ft from each end of the rink
	blueLineX    = 25.0  // Rule 1.5: 64 ft out from the goal lines (read as the lines' centers)
	postY        = 3.0   // Rule 2.1: the posts are 6 ft apart
	// netDepth is the goal frame's 40 in depth, from the frame diagram
	// (page v).
	netDepth = 40.0 / 12
	// netCorner rounds the net's back corners: a drawing choice, not a
	// rule.
	netCorner    = 1.0
	creaseRadius = 6.0  // Rule 1.7: a semicircle of radius 6 ft about the center of the goal line
	creaseY      = 4.0  // Rule 1.7: its sides run 1 ft outside each post
	trapGoalY    = 11.0 // Rule 1.8: the trapezoid starts 8 ft from each post on the goal line
	trapEndY     = 14.0 // Rule 1.8: and ends 11 ft from each post on the end boards
	circleRadius = 15.0 // Rule 1.9: center and end zone circles
	endSpotX     = 69.0 // Rule 1.9: end zone spots 20 ft from the goal lines
	spotY        = 22.0 // Rule 1.9: spots 44 ft apart, 22 ft each side of the rink's long axis
	neutralSpotX = 20.0 // Rule 1.9: neutral zone spots 5 ft from each blue line
	spotRadius   = 1.0  // Rule 1.9: spots are 2 ft in diameter
	centerSpot   = 0.5  // Rule 1.9: the center spot is 12 in in diameter
	// hashX is half the distance between the centers of the hash marks
	// on an end zone circle: 5 ft 7 in apart (Rule 1.9) plus a 2 in
	// line, so 5 ft 9 in between centers.
	hashX = 69.0 / 12 / 2
	// hashLength is the hash marks' length (Rule 1.9).
	hashLength = 2.0
)

// goalLineY is where the goal line meets the boards: x = ±89 crosses the
// rounded corner, whose center is at (±72, ±14.5), so the line is a chord
// of the boards, about ±36.75 ft long, not the full width of the ice.
func goalLineY() float64 {
	cx, cy := rinkX-cornerRadius, rinkY-cornerRadius
	return cy + math.Sqrt(cornerRadius*cornerRadius-(goalLineX-cx)*(goalLineX-cx))
}

// creaseDepth is how far the crease's straight sides run from the goal
// line before they meet its arc: √(6² − 4²) ≈ 4.47 ft, the rule's 4 ft 6 in.
func creaseDepth() float64 {
	return math.Sqrt(creaseRadius*creaseRadius - creaseY*creaseY)
}

// rink returns an NHL rink as Shape marks, one per group of markings, in
// the order they are drawn: the ice and crease washes first, the boards
// last. Each carries an author class for rink.css. Not drawn: the
// L-shaped marks beside the end zone spots, the 5 in marks inside the
// crease, the center line's interval markings and the referee's crease.
// The goalkeeper's trapezoid is optional in a shot map: drop the Shape
// whose class is trapezoid (and its entry in rinkClasses) to leave it
// out.
func rink() []plot.Mark {
	board := plot.ShapeRect(-rinkX, -rinkY, rinkX, rinkY, cornerRadius)
	goalY := goalLineY()
	depth := creaseDepth()
	creaseAngle := math.Asin(creaseY/creaseRadius) * 180 / math.Pi

	var goal, trapezoid, creaseArea, crease, net []plot.Figure
	for _, s := range []float64{-1, 1} { // the left (−x) and right (+x) ends
		gx := s * goalLineX
		goal = append(goal, plot.ShapeLine(gx, -goalY, gx, goalY))
		for _, y := range []float64{-1, 1} {
			trapezoid = append(trapezoid, plot.ShapeLine(gx, y*trapGoalY, s*rinkX, y*trapEndY))
		}
		// The crease opens toward center ice: an arc about the goal
		// line's center, facing −x at the right end and +x at the left,
		// between two straight sides.
		mid := 90 + s*90 // 180 (toward −x) at the right end, 0 at the left
		arc := plot.ShapeArc(gx, 0, creaseRadius, mid-creaseAngle, mid+creaseAngle)
		front := gx - s*depth
		crease = append(crease, arc, plot.ShapeLine(gx, -creaseY, front, -creaseY), plot.ShapeLine(gx, creaseY, front, creaseY))
		// Filled, the arc covers the segment its chord cuts off; the
		// rectangle covers the rest, between the sides.
		creaseArea = append(creaseArea, plot.ShapeRect(front, -creaseY, gx, creaseY, 0), arc)
		// The net behind the goal line: the frame's base, its back
		// corners rounded.
		back, inner := gx+s*netDepth, gx+s*(netDepth-netCorner)
		net = append(net,
			plot.ShapeLine(gx, -postY, inner, -postY),
			plot.ShapeLine(back, -postY+netCorner, back, postY-netCorner),
			plot.ShapeLine(inner, postY, gx, postY),
		)
		if s > 0 {
			net = append(net, plot.ShapeArc(inner, -postY+netCorner, netCorner, -90, 0), plot.ShapeArc(inner, postY-netCorner, netCorner, 0, 90))
		} else {
			net = append(net, plot.ShapeArc(inner, postY-netCorner, netCorner, 90, 180), plot.ShapeArc(inner, -postY+netCorner, netCorner, 180, 270))
		}
	}

	var faceoff, spots []plot.Figure
	for _, x := range []float64{-endSpotX, endSpotX} {
		for _, y := range []float64{-spotY, spotY} {
			faceoff = append(faceoff, plot.ShapeCircle(x, y, circleRadius))
			// Hash marks: 2 ft lines at the circle's edge, on the
			// side toward the boards and the side toward center,
			// parallel to the goal line.
			edge := math.Sqrt(circleRadius*circleRadius - hashX*hashX)
			for _, dx := range []float64{-hashX, hashX} {
				for _, dy := range []float64{-1, 1} {
					faceoff = append(faceoff, plot.ShapeLine(x+dx, y+dy*edge, x+dx, y+dy*(edge+hashLength)))
				}
			}
			spots = append(spots, plot.ShapeCircle(x, y, spotRadius))
		}
	}
	for _, x := range []float64{-neutralSpotX, neutralSpotX} {
		for _, y := range []float64{-spotY, spotY} {
			spots = append(spots, plot.ShapeCircle(x, y, spotRadius))
		}
	}

	return []plot.Mark{
		plot.Shape{Figures: []plot.Figure{board}, Fill: true, Class: "ice"},
		plot.Shape{Figures: creaseArea, Fill: true, Class: "crease-area"},
		plot.Shape{Figures: []plot.Figure{plot.ShapeLine(0, -rinkY, 0, rinkY)}, Class: "red"},
		plot.Shape{Figures: []plot.Figure{plot.ShapeLine(-blueLineX, -rinkY, -blueLineX, rinkY), plot.ShapeLine(blueLineX, -rinkY, blueLineX, rinkY)}, Class: "blue"},
		plot.Shape{Figures: goal, Class: "goal"},
		plot.Shape{Figures: trapezoid, Class: "trapezoid"},
		plot.Shape{Figures: crease, Class: "crease"},
		plot.Shape{Figures: net, Class: "net"},
		plot.Shape{Figures: faceoff, Class: "faceoff"},
		plot.Shape{Figures: []plot.Figure{plot.ShapeCircle(0, 0, circleRadius)}, Class: "center"},
		plot.Shape{Figures: spots, Fill: true, Class: "spot"},
		plot.Shape{Figures: []plot.Figure{plot.ShapeCircle(0, 0, centerSpot)}, Fill: true, Class: "center-spot"},
		plot.Shape{Figures: []plot.Figure{board}, Class: "boards", Label: "Drawn over an NHL rink"},
	}
}

// rinkClasses are the author classes rink() uses, in its order; rink.css
// colors each.
var rinkClasses = []string{"ice", "crease-area", "red", "blue", "goal", "trapezoid", "crease", "net", "faceoff", "center", "spot", "center-spot", "boards"}

// heatRink is rink() for a chart with Cells, whose cells are opaque: the
// markings are drawn Over, above the cells, so the lines show through the
// heat. The two washes, the ice and the creases' fill, stay under the
// cells, where they show only through the empty ones.
func heatRink() []plot.Mark {
	marks := rink()
	for i, m := range marks {
		if s, ok := m.(plot.Shape); ok && s.Class != "ice" && s.Class != "crease-area" {
			s.Over = true
			marks[i] = s
		}
	}
	return marks
}

// rinkTheme is the default palette with an ice-colored surface, light and
// dark. The surface is what the dots' rings, the labels' halos, the
// tooltip and the lines between cells paint with, so it matches the ice
// that rink.css fills inside the boards. Axis, the ink every Shape gets
// without rink.css (in a standalone file, say), is darkened to 3:1
// against the ice; nothing else on these charts uses it, since their axis
// lines are hidden. The light ramp's first step is darkened too: the
// default's #deebf7 is 1.13:1 against the ice, too close to the surface
// for the lowest cells to show (plot's TestRampTokens asks 1.2:1 of a
// ramp's first step).
func rinkTheme() plot.Theme {
	t := plot.DefaultTheme()
	t.Light.Surface, t.Light.Axis = "#f4f8fb", "#7a8590"
	t.Dark.Surface, t.Dark.Axis = "#0f1923", "#75828f"
	t.Light.Sequential[0] = "#cfe1f2" // 1.25:1 against the ice
	return t
}

// shots returns a game's shots at the right-hand goal (x = 89), as two
// series: the shots that were stopped or missed, and the goals, which are
// diamonds, so that they stand out by form and not by color alone. The
// coordinates are the sample's own, from deterministic noise, so every
// render is the same. A few long shots come from the far half, which the
// half rink crops.
func shots() (saved, goals plot.Dot) {
	var sx, gx plot.Floats
	var sy, gy []float64
	for i := range int64(48) {
		// Distance from the goal, most shots near the net, and angle
		// from the rink's long axis, within ±70°.
		d := 8 + 56*noise("distance", i)*noise("near", i)
		a := (noise("angle", i)*2 - 1) * 70 * math.Pi / 180
		if i%12 == 5 { // a goal now and then, from closer in
			gx = append(gx, math.Round(goalLineX-d/2*math.Cos(a)))
			gy = append(gy, math.Round(d/2*math.Sin(a)))
			continue
		}
		sx = append(sx, math.Round(goalLineX-d*math.Cos(a)))
		sy = append(sy, math.Max(-38, math.Min(38, math.Round(d*math.Sin(a)))))
	}
	for _, p := range [][2]float64{{-62, 12}, {-45, -30}, {-18, 6}} { // from the far half
		sx, sy = append(sx, p[0]), append(sy, p[1])
	}
	return plot.Dot{Name: "Shots", X: sx, Y: sy, Slot: 1}, plot.Dot{Name: "Goals", X: gx, Y: gy, Slot: 2, Symbol: "diamond"}
}

// shotMap is the shot map over the rink with x running over xDomain. It
// has a fixed size whose aspect is close to the rink's, so that
// EqualScale, which only ever shrinks the plot and centers it, leaves
// little empty space around it.
func shotMap(id, title string, xDomain [2]float64, width, height float64) *plot.Chart {
	saved, goals := shots()
	return &plot.Chart{
		ID: id, Title: title, Width: width, Height: height,
		EqualScale: true, // a foot is as long across the rink as along it
		// Fixed domains: EqualScale needs them, and they keep the rink
		// put whatever the shots. The axes say nothing a rink doesn't.
		X:     plot.Axis{Domain: xDomain, Unit: " ft", Hide: true, NoLine: true},
		Y:     plot.Axis{Domain: [2]float64{-rinkY, rinkY}, Unit: " ft", Hide: true, NoGrid: true},
		Marks: append(rink(), saved, goals),
	}
}

// fullRink is the whole rink.
func fullRink() *plot.Chart {
	return shotMap("rink", "Shots on goal, whole rink", [2]float64{-rinkX, rinkX}, 640, 294)
}

// halfRink is the attacking half: the same rink and shots, with x from
// center ice to the end boards.
func halfRink() *plot.Chart {
	return shotMap("half", "Shots on goal, attacking half", [2]float64{0, rinkX}, 480, 421)
}

// seasonShots returns a season's shots at the right-hand goal, as the
// points the heat maps bin: 1,200 of them, from the same kind of
// deterministic noise as shots() but their own, since one game's 51 shots
// leave most cells empty. The square roots spread them farther from the
// net than shots() does, so the counts fill all five steps. Like shots(),
// every one is on the ice.
func seasonShots() (xs, ys []float64) {
	for i := range int64(1200) {
		d := 6 + 58*math.Sqrt(noise("season-distance", i)*noise("season-near", i))
		a := (noise("season-angle", i)*2 - 1) * 70 * math.Pi / 180
		xs = append(xs, math.Round(goalLineX-d*math.Cos(a)))
		ys = append(ys, math.Max(-38, math.Min(38, math.Round(d*math.Sin(a)))))
	}
	return xs, ys
}

// heatCells bins the season's shots into a grid of size-foot cells from
// (x0, y0), cols by rows, as a Cells mark in the given number of steps.
// NiceThresholds runs here because the season is fixed; on a live chart,
// run it once per period (over last season's counts, say) and pass its
// result to every frame, or a cell changes color while its count does
// not.
func heatCells(name string, x0, y0, size float64, cols, rows, steps int) plot.Cells {
	xs, ys := seasonShots()
	counts := plot.BinXY(xs, ys, x0, y0, size, cols, rows)
	return plot.Cells{
		Name: name, X0: x0, Y0: y0, Size: size, Cols: cols,
		Values:     counts, // NaN where a cell has no shots: not drawn
		Thresholds: plot.NiceThresholds(counts, steps),
	}
}

// heatMap is the season's shots counted in 5 ft cells over the whole
// rink, 40 by 17: a chart for reading. It holds cells only, so the pointer
// and the arrow keys reach each cell; at this size a cell is about 15 px
// wide, and the 12 px the pointer reaches from a cell's center covers all
// of it. The markings are drawn over the cells (heatRink). Its size is
// fullRink's: the ramp's legend takes the row the shots' legend does.
func heatMap() *plot.Chart {
	return &plot.Chart{
		ID: "heat", Title: "Shot density, season, 5 ft cells", Width: 640, Height: 294,
		EqualScale: true,
		X:          plot.Axis{Domain: [2]float64{-rinkX, rinkX}, Unit: " ft", Hide: true, NoLine: true},
		Y:          plot.Axis{Domain: [2]float64{-rinkY, rinkY}, Unit: " ft", Hide: true, NoGrid: true},
		Marks:      append(heatRink(), heatCells("Shots", -rinkX, -rinkY, 5, 40, 17, 5)),
	}
}

// heatOverlay is tonight's shots over the season's, on the attacking
// half: the season in 10 ft cells (10 by 9, the outer rows overhanging
// the boards and clipped), the game as dots on top, for a stream overlay.
// 10 ft cells keep a live frame small. It is for display, not for
// reading: the pointer and the arrow keys reach cells and dots alike, so
// a dot near a cell's center reads in its place. A chart for reading
// shows cells (heatMap) or dots (halfRink), not both. Its size is
// halfRink's.
func heatOverlay() *plot.Chart {
	saved, goals := shots()
	// The shots move from blue, which would sink into the blue ramp, to
	// teal; the goals keep their orange. Not red: the face-off spots are
	// red dots drawn over everything.
	saved.Slot = 3
	return &plot.Chart{
		ID: "overlay", Title: "Tonight's shots over the season's (display only)", Width: 480, Height: 421,
		EqualScale: true,
		X:          plot.Axis{Domain: [2]float64{0, rinkX}, Unit: " ft", Hide: true, NoLine: true},
		Y:          plot.Axis{Domain: [2]float64{-rinkY, rinkY}, Unit: " ft", Hide: true, NoGrid: true},
		// The cells before the dots, so the dots paint over them. Four
		// steps: with five, the top one (80 shots and up) would be empty.
		Marks: append(heatRink(), heatCells("Season", 0, -45, 10, 10, 9, 4), saved, goals),
	}
}

// charts returns the page's charts in order: the shot map, whole and
// half, then the heat map and the overlay.
func charts() []*plot.Chart {
	return []*plot.Chart{fullRink(), halfRink(), heatMap(), heatOverlay()}
}

type server struct{}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.page)
	mux.Handle("GET /static/hx-plot.js", client.Handler()) // tooltips use the theme too
	mux.HandleFunc("GET /static/rink-theme.css", css(rinkTheme().CSS()))
	mux.HandleFunc("GET /static/rink.css", css(rinkCSS))
	mux.HandleFunc("GET /static/app.css", css(appCSS))
	return securityHeaders(mux)
}

type link struct {
	Label, Href string
	Current     bool
}

type figure struct {
	ID, Title, Note string
	SVG, Table      template.HTML
}

// notes are the lines the page prints under a chart's heading, by id.
var notes = map[string]string{
	"heat": "A season's shots counted in 5 ft cells (BinXY), colored in five steps of round counts " +
		"(NiceThresholds), under the rink's lines (Shape.Over). Hover a cell, or focus the chart and press " +
		"the arrow keys: each cell reads as its x and y ranges and its count.",
	"overlay": "For display, such as a stream overlay. The pointer and the arrow keys reach cells and dots " +
		"alike, so a shot near a cell's center reads in the cell's place: to read the data, use a chart " +
		"with cells only or dots only, as above. 10 ft cells keep a live frame small.",
}

func (s *server) page(w http.ResponseWriter, r *http.Request) {
	// The parameter is untrusted: anything unknown means the default.
	theme := r.URL.Query().Get("theme")
	if theme != "light" && theme != "dark" {
		theme = "" // follow the reader's system setting
	}
	query := func(t string) string {
		if t == "" {
			return "/"
		}
		return "/?" + url.Values{"theme": {t}}.Encode()
	}
	var b bytes.Buffer
	if err := s.render(&b, theme, query, ""); err != nil {
		log.Printf("page: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b.Bytes())
}

// render writes the page in one scheme ("", "light" or "dark"). href
// gives the link to each scheme: a query string on the server, a file
// name in the static export. policy is the export's <meta> CSP, or "" on
// the server, which sends a header.
func (s *server) render(w io.Writer, theme string, href func(theme string) string, policy string) error {
	data := struct {
		Theme, Policy string
		Themes        []link
		Figures       []figure
	}{
		Theme:  theme,
		Policy: policy,
		Themes: []link{
			{"System", href(""), theme == ""},
			{"Light", href("light"), theme == "light"},
			{"Dark", href("dark"), theme == "dark"},
		},
	}
	for _, c := range charts() {
		svg, err := c.HTML()
		if err != nil {
			return err
		}
		table, err := c.Table()
		if err != nil {
			return err
		}
		data.Figures = append(data.Figures, figure{c.ID, c.Title, notes[c.ID], svg, table})
	}
	return page.Execute(w, data)
}

// exportFile names a scheme's page in the static export: index.html,
// light.html and dark.html.
func exportFile(theme string) string {
	if theme == "" {
		return "index.html"
	}
	return theme + ".html"
}

// export writes the page as static files, one per scheme, whose links
// point at each other by file name, and the assets under static/. Every
// URL is relative, so the directory works from any path on any host, or
// opened from disk.
func export(dir string, s *server) error {
	if err := os.MkdirAll(filepath.Join(dir, "static"), 0o755); err != nil {
		return err
	}
	files := map[string][]byte{
		"static/hx-plot.js":     client.JS(),
		"static/rink-theme.css": []byte(rinkTheme().CSS()),
		"static/rink.css":       []byte(rinkCSS),
		"static/app.css":        []byte(appCSS),
	}
	for _, theme := range []string{"", "light", "dark"} {
		name := exportFile(theme)
		var b bytes.Buffer
		if err := s.render(&b, theme, exportFile, exportPolicy); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		files[name] = b.Bytes()
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), body, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// noise is a deterministic number in [0, 1) for a series and a bucket:
// FNV-1a of both, finished with the splitmix64 mixer. (FNV-1a alone
// barely changes its high bits when only the last digit changes.)
func noise(series string, bucket int64) float64 {
	h := fnv.New64a()
	_, _ = io.WriteString(h, series+"/"+strconv.FormatInt(bucket, 10))
	x := h.Sum64()
	x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	x ^= x >> 31
	return float64(x>>11) / (1 << 53)
}

func css(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = io.WriteString(w, body)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func main() {
	addr := flag.String("addr", "localhost:8080", "address to listen on")
	speed := flag.Float64("speed", 1, "how many times faster than real time the clock runs, in (0, 1000]")
	start := flag.String("now", "", "start the clock at this RFC 3339 time; it keeps running from there (default: the real time)")
	utc := flag.Bool("utc", false, "render times in UTC instead of the local time zone")
	out := flag.String("out", "", "write the pages as static files to this directory and exit")
	flag.Parse()
	// The shot map draws no times, so the clock is not used; the flags
	// are still checked, so a recipe's command line works on every one.
	if _, _, err := clock(time.Now, *start, *speed, *utc); err != nil {
		log.Fatal(err)
	}
	if *out != "" {
		if err := export(*out, &server{}); err != nil {
			log.Fatal(err)
		}
		log.Printf("wrote %s", filepath.Join(*out, "index.html"))
		return
	}
	// Ctrl-C cancels ctx, and run shuts the server down cleanly.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, *addr, (&server{}).routes())
	stop()
	if err != nil {
		log.Fatal(err)
	}
}

// clock turns the -now, -speed and -utc flags into a clock and time zone.
// The clock starts at start, an RFC 3339 time (the wall time when start
// is empty), and runs speed times faster than wall: -now anchors time, it
// does not freeze it. Times are drawn in UTC with utc, else in the local
// zone. examples/dashboard has the same two functions.
func clock(wall func() time.Time, start string, speed float64, utc bool) (func() time.Time, *time.Location, error) {
	if !(speed > 0 && speed <= 1000) {
		return nil, nil, fmt.Errorf("-speed %v: want a number in (0, 1000]", speed)
	}
	loc := time.Local
	if utc {
		loc = time.UTC
	}
	if start == "" && speed == 1 {
		return wall, loc, nil // no -now or -speed: the real clock
	}
	from := wall()
	if start != "" {
		t, err := time.Parse(time.RFC3339Nano, start)
		if err != nil {
			return nil, nil, fmt.Errorf("-now %q: want an RFC 3339 time such as 2026-03-03T14:00:00Z", start)
		}
		from = t
	}
	return fastClock(wall, from, speed), loc, nil
}

// fastClock returns a clock that reads start now and then runs speed times
// faster than wall.
func fastClock(wall func() time.Time, start time.Time, speed float64) func() time.Time {
	t0 := wall()
	return func() time.Time {
		return start.Add(time.Duration(float64(wall().Sub(t0)) * speed))
	}
}

// run serves h on addr until ctx is canceled (Ctrl-C), then shuts down.
func run(ctx context.Context, addr string, h http.Handler) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	// The timeouts drop clients that send a request or read a response
	// too slowly, so one stalled client cannot hold a connection forever.
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	log.Printf("listening on http://%s", displayAddr(ln.Addr()))
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

// displayAddr turns a wildcard listen address (-addr :9000 listens on
// [::]:9000) into one a browser can open.
func displayAddr(a net.Addr) string {
	host, port, err := net.SplitHostPort(a.String())
	if err != nil {
		return a.String()
	}
	if ip := net.ParseIP(host); ip == nil || ip.IsUnspecified() {
		host = "localhost"
	}
	return net.JoinHostPort(host, port)
}
