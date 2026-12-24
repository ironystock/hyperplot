package plot

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Range is one qualitative range of a [Bullet] or a [Gauge], such as
// "Poor", "Satisfactory" or "Good". A range starts where the one before it
// ends, so ranges always touch, and neither overlap nor leave a gap; the
// first starts at the end of the axis (a Gauge's Min).
type Range struct {
	// To is the range's upper end, which belongs to the range: a value of
	// exactly To is still in it. It must be finite, and above the To of the
	// range before.
	To float64
	// Label names the range in tooltips, the table, the description and
	// the legend. "" reads as its bounds, "150–225 K".
	Label string
}

// maxRanges is the most ranges a mark takes: with more, neighbors' shades
// are too close to tell apart.
const maxRanges = 5

// rangeOpacity are the fill opacities of ranges in the text ink, by their
// number: the darkest first, so that a bullet's bar starts on it, and no
// darker than the bar still stands off (see TestRangeContrast).
var rangeOpacity = [maxRanges + 1][]string{
	1: {"0.1"},
	2: {"0.14", "0.07"},
	3: {"0.14", "0.09", "0.05"},
	4: {"0.14", "0.11", "0.08", "0.05"},
	5: {"0.14", "0.115", "0.09", "0.065", "0.04"},
}

// checkRanges validates a mark's ranges, and returns them with their
// labels as the markup writes them, in a slice of the renderer's own. An
// error starts with pre, which names the mark.
func checkRanges(rs []Range, pre string) ([]Range, error) {
	if len(rs) == 0 {
		return nil, nil
	}
	if len(rs) > maxRanges {
		return nil, fmt.Errorf("%s%d ranges; at most %d can be told apart (3 is usual)", pre, len(rs), maxRanges)
	}
	out := make([]Range, len(rs))
	for i, r := range rs {
		if !valid(r.To) {
			return nil, fmt.Errorf("%srange %d's To is not finite", pre, i+1)
		}
		if i > 0 && r.To <= rs[i-1].To {
			return nil, fmt.Errorf("%srange %d ends at %v, not above range %d's %v", pre, i+1, r.To, i, rs[i-1].To)
		}
		out[i] = Range{To: r.To, Label: validText(r.Label)}
	}
	return out, nil
}

// rangeAt returns the index of the range that holds v: the first that does
// not end below it, or len(rs) past the last.
func rangeAt(rs []Range, v float64) int {
	for i, r := range rs {
		if v <= r.To {
			return i
		}
	}
	return len(rs)
}

// rangeText returns what a value in range i reads: the range's label, or
// its bounds, with the unit once; "above {label}" past the last range, or
// "above {its end}" when that has no label. from is where the first range
// starts, or NaN for a first range that starts wherever the axis does
// ("up to 150 K").
func (p *plan) rangeText(rs []Range, i int, from float64) string {
	if i >= len(rs) {
		last := rs[len(rs)-1]
		if last.Label != "" {
			return "above " + last.Label
		}
		return "above " + p.yValue(last.To)
	}
	if rs[i].Label != "" {
		return noDash(rs[i].Label)
	}
	if i > 0 {
		from = rs[i-1].To
	}
	return noDash(p.boundsText(from, rs[i].To))
}

// partText formats a value as a part.
func (p *plan) partText(v float64) string { return noDash(p.yValue(v)) }

// noDash returns the text of a part, or "", a part left out, for one that a
// formatter has made a dash of: the table would read it as missing.
func noDash(s string) string {
	if strings.TrimSpace(s) == missing {
		return ""
	}
	return s
}

// boundsText writes the values between from and to, "150–225 K", and "−20
// to −10 K" from a negative number, whose minus would run into the dash;
// "up to 150 K" when from is NaN.
func (p *plan) boundsText(from, to float64) string {
	switch {
	case math.IsNaN(from):
		return "up to " + p.yValue(to)
	case from < 0:
		return p.yNumber(from) + " to " + p.yValue(to)
	}
	return p.yNumber(from) + "–" + p.yValue(to)
}

// rangeClass is the class of the shade of range i of a mark's.
func rangeClass(i int) string { return "hp-range hp-range" + strconv.Itoa(i+1) }

// rangeKeys returns the legend's keys to the ranges, with their shades: of
// those with a label, since the axis names the bounds of the others, and
// of at most 3 ranges, since the shades of more are too close to match by
// eye.
func rangeKeys(rs []Range) []legendEntry {
	if len(rs) > 3 {
		return nil
	}
	var es []legendEntry
	for i, r := range rs {
		if r.Label != "" {
			es = append(es, legendEntry{class: rangeClass(i), opacity: rangeOpacity[len(rs)][i], label: r.Label, key: keyRange})
		}
	}
	return es
}

// targetKey is the legend's key to the target marks.
var targetKey = legendEntry{class: "hp-target", label: "Target", key: keyTarget}
