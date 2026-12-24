// The treemap page: the parts of a whole as tiles, flat or in groups, in
// every mode the extension gives them. A Treemap has no axes: the pointer
// reads the tile under it (hover mode el, spec/spec.md §3.5.1), and it can
// be polled, selected, sized and themed, but not brushed or slid (the Gaps
// below). Each card names one func of this file, which the page shows
// beside the chart it returns.
package main

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/ironystock/hyperplot/hx"
	"github.com/ironystock/hyperplot/plot"
)

// treemapPage registers the treemap cards.
var treemapPage = Page{
	Slug:  "treemap",
	Title: "Treemap",
	Lede: "Many parts of a whole as tiles, each as large as its share, flat or " +
		"in groups: polled, selected, sized to their box and themed. To " +
		"compare sizes exactly, use bars.",
	File: "treemap.go",
	Sections: []Section{
		{Title: "Static", Cards: []Card{
			{
				Title: "Leaves in groups", Modes: []Mode{Static}, Chart: treemapGroups,
				Note: "One Treemap mark per group, with a name, a color and a heavier border. Two groups have a leaf called Other: a leaf is known by its group and its own name.",
			},
			{
				Title: "One flat treemap", Modes: []Mode{Static}, Chart: treemapFlat,
				Note: "A single mark has no groups and one color; borders and names tell its tiles apart. Sorted largest first, tiles come out squarest.",
			},
			{
				Title: "Very uneven sizes", Modes: []Mode{Static}, Chart: treemapUneven,
				Note: "One log takes almost all of it. A tile under 4 px wide or high is not drawn; the arrow keys and the table still reach it, and the description counts it. Names that don't fit are cut or left out.",
			},
			{
				Title: "Nothing, and no data", Modes: []Mode{Static}, Chart: treemapMissing,
				Note: "Retail is 0 and Field has no data (NaN). Neither has a tile; both keep their rows, so the arrow keys and the table reach them, and the shares leave Field out.",
			},
			{
				Title: "Nothing to draw", Modes: []Mode{Static}, Chart: treemapNoData,
				Note: "Every size is missing. The chart still renders, an empty outline with \"No data\": data never makes a chart fail.",
			},
		}},
		{Title: "Live", Cards: []Card{
			{
				Title: "Polling with content tags", Modes: []Mode{Poll}, Chart: treemapPoll,
				Note: "Polls every 2 s. The data moves every 10 s, so most polls are a bodiless 304. The order is fixed, never sorted again, so tiles keep their neighbors and glide to their new sizes.",
			},
		}},
		{Title: "Interactive", Cards: []Card{
			{
				Title: "Select to a detail panel", Modes: []Mode{Static, Select},
				Chart: treemapSelect, Detail: treemapSelectPanel,
				Note: "Click a tile for its months, or focus the chart, move with the arrow keys and press Enter. Both regions have the same services: the request names the service (hp-x) and the region (hp-y).",
			},
		}},
		{Title: "Sized", Cards: []Card{
			{
				Title: "Autosize: width", Modes: []Mode{Static, Autosize}, Chart: treemapAutosize,
				Note: "Resize the window: the tiles are laid out again for the box's width, and more names fit in a wider one.",
			},
			{
				Title: "Autosize: width and height", Modes: []Mode{Static, AutosizeBoth},
				Chart: treemapAutosizeBoth,
				Note:  "The box's height comes from CSS, so the chart takes both its width and height.",
			},
		}},
		{Title: "Themes", Cards: []Card{
			{
				Title: "Light, dark and Trace", Modes: []Mode{Static, Themed}, Chart: treemapThemes,
				Note: "The stylesheet and data-theme pick the groups' colors, the ink of the names and the surface color that parts the tiles. Eight groups are the most a chart takes.",
			},
		}},
	},
	Gaps: []Gap{
		{Slide, "No slide: a treemap has no x axis. The client slides a chart " +
			"whose x is time or linear (spec/spec.md §6.8.3, rule 1). A polled " +
			"treemap's tiles glide instead; the line page slides a chart over SSE."},
		{Brush, "No brush: a treemap has no x axis. The client brushes only a " +
			"chart whose x is time or linear (spec/spec.md §6.6). The line, area " +
			"and scatter pages brush to zoom."},
	},
}

// ---- Static -----------------------------------------------------------------

// treemapGroups is a budget in three groups. The groups, and the leaves in
// each, are drawn in the order given.
func treemapGroups(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "treemap-groups",
		Title: "Yearly budget",
		Y:     plot.Axis{Label: "Spend", Unit: "k"},
		X:     plot.Axis{Label: "Line"},
		Marks: []plot.Mark{
			plot.Treemap{
				Name: "People",
				X:    plot.Categories{"Engineering", "Support", "Design", "Other"},
				Y:    []float64{820, 260, 190, 70},
			},
			plot.Treemap{
				Name: "Cloud",
				X:    plot.Categories{"Compute", "Storage", "Network", "Other"},
				Y:    []float64{450, 180, 90, 40},
			},
			plot.Treemap{
				Name: "Office",
				X:    plot.Categories{"Rent", "Travel"},
				Y:    []float64{210, 80},
			},
		},
	}
}

// treemapFlat has no groups. Its Name says what the sizes measure.
func treemapFlat(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "treemap-flat",
		Title: "Lines of code by language, thousands",
		Y:     plot.Axis{Unit: "k"},
		Marks: []plot.Mark{
			plot.Treemap{
				Name: "Lines",
				X: plot.Categories{
					"Go", "TypeScript", "Python", "SQL", "CSS", "Shell",
					"HTML", "YAML", "Lua", "Make", "Nix",
				},
				Y: []float64{412, 268, 143, 88, 61, 24, 19, 12, 8, 5, 3},
			},
		},
	}
}

// treemapUneven has leaves too small to draw beside a very large one.
func treemapUneven(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "treemap-uneven",
		Title: "Disk use on the build server",
		Y:     plot.Axis{Label: "Size", Unit: " MB"},
		Marks: []plot.Mark{
			plot.Treemap{
				Name: "Logs",
				X: plot.Categories{
					"trace.log", "access.log", "error.log", "audit.log",
				},
				Y: []float64{94000, 1200, 85, 0.4},
			},
			plot.Treemap{
				Name: "Caches",
				X: plot.Categories{
					"module cache", "build cache", "test cache with a long name",
				},
				Y: []float64{8600, 5200, 900},
			},
		},
	}
}

// treemapMissing has a size of 0 and a missing one (NaN).
func treemapMissing(Frame) *plot.Chart {
	return &plot.Chart{
		ID:    "treemap-missing",
		Title: "Orders by channel",
		Marks: []plot.Mark{
			plot.Treemap{
				Name: "Orders",
				X:    plot.Categories{"Web", "Retail", "Partner", "Field"},
				Y:    []float64{640, 0, 210, math.NaN()},
			},
		},
	}
}

// treemapNoData has leaves but no sizes yet.
func treemapNoData(Frame) *plot.Chart {
	nan := math.NaN()
	return &plot.Chart{
		ID:    "treemap-no-data",
		Title: "Orders by channel, before the first order",
		Marks: []plot.Mark{
			plot.Treemap{
				Name: "Orders",
				X:    plot.Categories{"Web", "Retail", "Partner"},
				Y:    []float64{nan, nan, nan},
			},
		},
	}
}

// ---- Live -------------------------------------------------------------------

// treemapPods are the groups and leaves of treemapPoll, in the order they
// are drawn: a live treemap is sorted once, not on every frame, or its
// tiles would trade places whenever two sizes cross.
var treemapPods = []struct {
	pool  string
	names plot.Categories
	base  []float64
}{
	{"web", plot.Categories{"frontend", "gateway", "sessions"}, []float64{320, 210, 90}},
	{"data", plot.Categories{"postgres", "redis", "search"}, []float64{260, 120, 110}},
	{"jobs", plot.Categories{"exports", "email"}, []float64{100, 60}},
}

// treemapPoll is the memory of each service in 10-second buckets. A poll
// within one bucket draws the same bytes, so it gets the same tag (hx.Tag)
// and hx.CheckPTag answers it with a bodiless 304.
func treemapPoll(f Frame) *plot.Chart {
	const step = 10 * time.Second
	at := plot.Times{f.Now.Truncate(step)}
	c := &plot.Chart{
		ID:      "treemap-poll",
		Title:   "Memory by service at " + at[0].In(f.Loc).Format("3:04:05 PM"),
		Animate: true, // CSS transitions carry the tiles to their new places
		Height:  280,
		Y:       plot.Axis{Label: "Memory", Unit: " MB"},
	}
	for _, p := range treemapPods {
		m := plot.Treemap{Name: p.pool, X: p.names}
		for i, base := range p.base {
			mb := liveWave(p.pool+"/"+p.names[i], at, step, base, base/3)[0]
			m.Y = append(m.Y, math.Round(mb))
		}
		c.Marks = append(c.Marks, m)
	}
	return c
}

// ---- Interactive ------------------------------------------------------------

// treemapRegions and treemapServices are the groups and leaves of
// treemapSelect: every region runs the same services.
var (
	treemapRegions  = []string{"us-east", "eu-west"}
	treemapServices = plot.Categories{"checkout", "search", "accounts & login", "reports"}
)

// treemapMonths returns a service's cost in a region in each month of the
// quarter. treemapSelect draws their sums, and treemapSelectPanel the
// months.
func treemapMonths(region, service string) []float64 {
	base := map[string]float64{"checkout": 300, "search": 220, "accounts & login": 120, "reports": 70}[service]
	cost := make([]float64, 3)
	for i := range cost {
		cost[i] = math.Round(base * (0.6 + 0.8*noise("cost/"+region+"/"+service, int64(i))))
	}
	return cost
}

// treemapSelect is the quarter's cost by region and service. A select
// sends the leaf as hp-x and its group as hp-y.
func treemapSelect(Frame) *plot.Chart {
	c := &plot.Chart{
		ID:    "treemap-select",
		Title: "Cost by region and service, this quarter",
		X:     plot.Axis{Label: "Service"},
		Y:     plot.Axis{Label: "Cost", Unit: "k"},
	}
	for _, region := range treemapRegions {
		m := plot.Treemap{Name: region, X: treemapServices}
		for _, service := range treemapServices {
			sum := 0.0
			for _, v := range treemapMonths(region, service) {
				sum += v
			}
			m.Y = append(m.Y, sum)
		}
		c.Marks = append(c.Marks, m)
	}
	return c
}

// treemapSelectPanel draws the selected service by month in the selected
// region. hp-x and hp-y come from the browser, so both are matched against
// the chart's own leaves and groups; anything else is no selection
// (spec/spec.md §5.2).
func treemapSelectPanel(_ Frame, sel hx.Selection) *plot.Chart {
	region := slices.Index(treemapRegions, sel.Y)
	if region < 0 || !slices.Contains(treemapServices, sel.X) {
		return nil
	}
	return &plot.Chart{
		ID:     "treemap-select-panel",
		Title:  sel.X + " in " + sel.Y + " by month",
		Height: 240,
		Y:      plot.Axis{Unit: "k"},
		Marks: []plot.Mark{
			plot.Bar{
				Name: "Cost",
				X:    plot.Categories{"January", "February", "March"},
				Y:    treemapMonths(sel.Y, sel.X),
				Slot: region + 1, // the group's color
			},
		},
	}
}

// ---- Sized ------------------------------------------------------------------

// treemapDisk are the groups of the sized cards.
func treemapDisk() []plot.Mark {
	return []plot.Mark{
		plot.Treemap{
			Name: "Databases",
			X:    plot.Categories{"orders", "customers", "analytics", "sessions"},
			Y:    []float64{3.4, 2.1, 1.6, 0.5},
		},
		plot.Treemap{
			Name: "Objects",
			X:    plot.Categories{"images", "exports", "backups"},
			Y:    []float64{2.6, 1.2, 1.9},
		},
	}
}

// treemapAutosize is drawn at its box's width (hp-w), at a fixed height.
func treemapAutosize(f Frame) *plot.Chart {
	w := cmp.Or(f.Width, 640) // the default until the first request
	return &plot.Chart{
		ID:        "treemap-autosize", // stable, so a resize morphs it in place
		Title:     "Disk use, drawn " + px(w) + " px wide",
		ShowTitle: true,
		Width:     w,
		Height:    260,
		Y:         plot.Axis{Label: "Used", Unit: " TB"},
		Marks:     treemapDisk(),
	}
}

// treemapAutosizeBoth is drawn at its box's width and height (hp-w, hp-h).
func treemapAutosizeBoth(f Frame) *plot.Chart {
	w, h := cmp.Or(f.Width, 640), cmp.Or(f.Height, 300)
	return &plot.Chart{
		ID:        "treemap-autosize-both",
		Title:     "Disk use, drawn at " + px(w) + " × " + px(h) + " px",
		ShowTitle: true,
		Width:     w,
		Height:    h,
		Y:         plot.Axis{Label: "Used", Unit: " TB"},
		Marks:     treemapDisk(),
	}
}

// ---- Themes -----------------------------------------------------------------

// treemapThemes has a group in every color slot. Nothing here picks a
// color: the page's stylesheet (plot.Stylesheet or plot.TraceTheme's CSS)
// maps the slots, and data-theme on <html> picks light or dark.
func treemapThemes(Frame) *plot.Chart {
	c := &plot.Chart{
		ID:    "treemap-themes",
		Title: "Open tickets by area",
		Y:     plot.Axis{Label: "Tickets"},
	}
	areas := []string{
		"Billing", "Sign-in", "Exports", "Search",
		"Mobile", "Email", "Reports", "API",
	}
	for i, area := range areas {
		c.Marks = append(c.Marks, plot.Treemap{
			Name: area,
			X:    plot.Categories{"New", "Assigned", "Blocked"},
			Y:    []float64{float64(40 - 3*i), float64(26 - 2*i), float64(12 - i)},
		})
	}
	return c
}
