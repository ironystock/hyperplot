package main

import (
	"bytes"
	"encoding/xml"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the files in preview/")

// forbidden matches a style attribute or an inline event handler in a tag.
// (A <style> element is expected: that is what makes the file standalone.)
var forbidden = regexp.MustCompile(`(?i)<[^>]*\s(style|on[a-z]+)\s*=`)

// idAttr matches an id attribute.
var idAttr = regexp.MustCompile(`\sid="([^"]*)"`)

// root is the part of the root element that the tests check.
type root struct {
	XMLName xml.Name
	ID      string `xml:"id,attr"`
	Class   string `xml:"class,attr"`
	ViewBox string `xml:"viewBox,attr"`
	Width   string `xml:"width,attr"`
	Height  string `xml:"height,attr"`
	DataHP  string `xml:"data-hp,attr"`
	Title   string `xml:"title"`
	Style   string `xml:"style"`
}

// wantNames is every file, in tile order, light before dark.
func wantNames() []string {
	var names []string
	for _, t := range tiles {
		names = append(names, fileName(t.Slug, false), fileName(t.Slug, true))
	}
	return names
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	names, err := write(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(names, wantNames()) {
		t.Fatalf("wrote %v, want %v", names, wantNames())
	}
	ids := map[string]string{} // id to the file that has it
	for _, tl := range tiles {
		for _, dark := range []bool{false, true} {
			name := fileName(tl.Slug, dark)
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			// The whole file must parse as XML: <img> and most tools
			// that open .svg files are XML parsers.
			var r root
			if err := xml.Unmarshal(b, &r); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if r.XMLName.Space != "http://www.w3.org/2000/svg" || r.XMLName.Local != "svg" {
				t.Errorf("%s: root %v", name, r.XMLName)
			}
			chart := strings.Contains(" "+r.Class+" ", " hp ") && r.DataHP == "1"
			if chart != (tl.chart != nil) {
				t.Errorf("%s: class %q, data-hp %q; a chart is svg.hp[data-hp] "+
					"and the sparklines are not", name, r.Class, r.DataHP)
			}
			if r.Title != tl.Alt {
				t.Errorf("%s: <title> %q, want the alt text %q", name, r.Title, tl.Alt)
			}
			if !strings.Contains(r.Style, "--hp-series-1:") {
				t.Errorf("%s: no embedded stylesheet", name)
			}
			if r.Width != "320" || r.Height != "160" || r.ViewBox != "0 0 320 160" {
				t.Errorf("%s: %s × %s, viewBox %q; want 320 × 160",
					name, r.Width, r.Height, r.ViewBox)
			}
			if m := forbidden.Find(b); m != nil {
				t.Errorf("%s: forbidden attribute in %q", name, m)
			}
			if bytes.ContainsRune(b, '\r') {
				t.Errorf("%s: raw CR", name)
			}
			// No id in two files, so a page can inline any of them
			// together.
			for _, m := range idAttr.FindAllSubmatch(b, -1) {
				id := string(m[1])
				if other, ok := ids[id]; ok && other != name {
					t.Errorf("id %q is in %s and %s", id, other, name)
				}
				ids[id] = name
			}
		}
	}
}

// TestFixedPalette checks that each file keeps its palette whatever the
// reader's color scheme: the light files never declare the dark surface,
// and the dark files never the light one.
func TestFixedPalette(t *testing.T) {
	dir := t.TempDir()
	if _, err := write(dir); err != nil {
		t.Fatal(err)
	}
	for _, tl := range tiles {
		for _, dark := range []bool{false, true} {
			name := fileName(tl.Slug, dark)
			b, _ := os.ReadFile(filepath.Join(dir, name))
			want, never := "--hp-surface:#ffffff", "--hp-surface:#191919"
			if dark {
				want, never = never, want
			}
			if !bytes.Contains(b, []byte(want)) || bytes.Contains(b, []byte(never)) {
				t.Errorf("%s: want %s only", name, want)
			}
		}
	}
}

// TestDeterministic checks that writing twice gives the same bytes.
func TestDeterministic(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	if _, err := write(a); err != nil {
		t.Fatal(err)
	}
	if _, err := write(b); err != nil {
		t.Fatal(err)
	}
	for _, name := range wantNames() {
		x, _ := os.ReadFile(filepath.Join(a, name))
		y, _ := os.ReadFile(filepath.Join(b, name))
		if len(x) == 0 || !bytes.Equal(x, y) {
			t.Errorf("%s differs between runs", name)
		}
	}
}

// TestPreview keeps preview/, the pictures in the repository's README,
// identical to what the command writes, with no other file there.
// Regenerate it with:
//
//	go test ./examples/charttypes -update
func TestPreview(t *testing.T) {
	dir := t.TempDir()
	names, err := write(dir)
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.MkdirAll("preview", 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range names {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join("preview", name)
		if *update {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s is out of date; run go test ./examples/charttypes -update "+
				"(or, after a renderer change, make golden) and review it", path)
		}
	}
	entries, err := os.ReadDir("preview")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !slices.Contains(names, e.Name()) {
			t.Errorf("preview/%s is not a tile's file; remove it", e.Name())
		}
	}
}

// liveCharts is where the README's captions link: the live chart of each
// type.
const liveCharts = "https://hyperplot.vibehyper.media/charts/"

// awaitingPage names, by slug, the file of examples/variants that a caption
// links while the website has no page for its type. Drop an entry, and link
// the page in the README, once the page is up.
var awaitingPage = map[string]string{
	"bullet":     "bullet.go",
	"diverging":  "diverging.go",
	"donut":      "pie.go",
	"dumbbell":   "dumbbell.go",
	"funnel":     "funnel.go",
	"gauge":      "gauge.go",
	"histogram":  "histogram.go",
	"horizontal": "horizontal.go",
	"pie":        "pie.go",
	"radar":      "radar.go",
	"slope":      "slope.go",
	"treemap":    "treemap.go",
	"units":      "units.go",
}

// gridCols is the number of tiles in each row of the README's grid.
const gridCols = 3

// previewRef matches a reference to a file in preview/ from the
// repository root.
var previewRef = regexp.MustCompile(`examples/charttypes/preview/([^"'\s)]+)`)

// TestReadme checks the repository README's "What it draws" grid against
// the tiles: it sits after the intro and before the status note, the
// Contents list links it, its rows hold gridCols cells each (a shorter
// last row holds its tiles from the left, or one tile in a cell spanning
// them all), and its cells, in tile
// order, show each tile's dark and light files in a <picture>, with the
// alt text, a caption linking the live chart (or awaitingPage), and the constructors. The
// README references no other file in preview/, and each file once.
func TestReadme(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readme := string(b)
	const head = "\n## What it draws\n"
	start := strings.Index(readme, head)
	if start < 0 {
		t.Fatal("README.md has no ## What it draws section")
	}
	intro := strings.Index(readme, "builds one in Python.")
	status := strings.Index(readme, "> **Status: early release.**")
	if intro < 0 || status < 0 || intro > start || start > status {
		t.Error("README.md: ## What it draws must come after the intro " +
			"and before the status note")
	}
	if !strings.Contains(readme, "- [What it draws](#what-it-draws)\n") {
		t.Error("README.md: the Contents list does not link What it draws")
	}
	section := readme[start+len(head):]
	if end := strings.Index(section, "\n## "); end >= 0 {
		section = section[:end]
	}

	var want []string
	for _, tl := range tiles {
		want = append(want, fileName(tl.Slug, true), fileName(tl.Slug, false))
	}
	var got []string
	for _, m := range previewRef.FindAllStringSubmatch(readme, -1) {
		got = append(got, m[1])
	}
	if !slices.Equal(got, want) {
		t.Errorf("README.md references preview files\n\t%v\n"+
			"want, in tile order, dark then light:\n\t%v", got, want)
	}

	cells := strings.Split(section, "<td")[1:]
	if len(cells) != len(tiles) {
		t.Fatalf("README.md: What it draws has %d cells, want %d", len(cells), len(tiles))
	}
	// The grid is gridCols wide; a last row with one tile spans every
	// column, so that tile sits centered.
	rows := strings.Split(section, "<tr>")[1:]
	if want := (len(tiles) + gridCols - 1) / gridCols; len(rows) != want {
		t.Errorf("README.md: What it draws has %d rows, want %d", len(rows), want)
	}
	span := `<td colspan="` + strconv.Itoa(gridCols) + `" align="center">`
	for i, row := range rows {
		n := strings.Count(row, "<td")
		switch last := len(tiles) - i*gridCols; {
		case last >= gridCols:
			if n != gridCols || strings.Contains(row, "colspan") {
				t.Errorf("README.md: row %d has %d cells, want %d with no colspan",
					i+1, n, gridCols)
			}
		case last == 1:
			if n != 1 || !strings.Contains(row, span) {
				t.Errorf("README.md: row %d, the last, must be one cell %s", i+1, span)
			}
		default:
			if n != last || strings.Contains(row, "colspan") {
				t.Errorf("README.md: row %d, the last, has %d cells, want %d with no colspan",
					i+1, n, last)
			}
		}
	}
	const pre = "examples/charttypes/preview/"
	for i, tl := range tiles {
		cell := cells[i]
		link := liveCharts + tl.Slug + "/"
		if f, ok := awaitingPage[tl.Slug]; ok {
			link = "examples/variants/" + f
			if _, err := os.Stat(filepath.Join("..", "variants", f)); err != nil {
				t.Error(err)
			}
		}
		for _, s := range []string{
			`<source media="(prefers-color-scheme: dark)" srcset="` +
				pre + fileName(tl.Slug, true) + `">`,
			`<img src="` + pre + fileName(tl.Slug, false) + `" alt="` + tl.Alt + `"`,
			`<a href="` + link + `">` + tl.Title + `</a>`,
		} {
			if !strings.Contains(cell, s) {
				t.Errorf("README.md: cell %d (%s) lacks %s", i+1, tl.Slug, s)
			}
		}
		for _, c := range tl.Constructors {
			if !strings.Contains(cell, "<code>"+c+"</code>") {
				t.Errorf("README.md: cell %d (%s) lacks <code>%s</code>", i+1, tl.Slug, c)
			}
		}
	}
}

// outArg matches the -out flag in a documented run line.
var outArg = regexp.MustCompile(`-out\s+(\S+)`)

// TestRunLinesWriteOutsideRepo keeps the documented -out examples out of
// the repository in every shell, as standalone-svg's test of the same
// name explains: "../DIR" is outside it whatever the shell.
func TestRunLinesWriteOutsideRepo(t *testing.T) {
	for _, name := range []string{"README.md", "main.go"} {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, m := range outArg.FindAllStringSubmatch(string(b), -1) {
			found++
			dir := strings.Trim(m[1], `"'`)
			inside := !strings.HasPrefix(dir, "../") && !strings.HasPrefix(dir, "/")
			if inside && !filepath.IsAbs(dir) {
				t.Errorf("%s: -out %s may write inside the repository; use ../DIR", name, m[1])
			}
		}
		if found == 0 {
			t.Errorf("%s: no -out example found", name)
		}
	}
}
