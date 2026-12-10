package plot

import (
	"errors"
	"fmt"
	"math"
)

// This file holds Chart.EqualScale: a plot box in which one x unit spans
// as many pixels as one y unit (docs/DESIGN.md "Layout").

// maxEqualPasses bounds EqualScale's y passes. Each pass that does not
// settle widens the left margin to a wider set of Y tick labels, of
// which a shrinking plot has few, so two or three passes are the most
// seen in practice.
const maxEqualPasses = 8

// equalTol is the relative difference between the two axes' pixels per
// unit that EqualScale leaves alone: float noise, far below what the
// output's two decimals show.
const equalTol = 1e-9

// checkEqualScale validates Chart.EqualScale: both domains fixed, since
// Nice would round them apart, and a linear x axis (Floats x values, or
// none yet, so that a live chart renders before its first point).
func (p *plan) checkEqualScale() error {
	c := p.c
	if !c.EqualScale {
		return nil
	}
	if c.X.Domain[0] == c.X.Domain[1] || c.Y.Domain[0] == c.Y.Domain[1] {
		return errors.New("hyperplot: EqualScale needs X.Domain and Y.Domain")
	}
	if p.xk == xTime || p.xk == xBand {
		return fmt.Errorf("hyperplot: EqualScale needs Floats x values, but the chart's x values are %s", p.xk)
	}
	return nil
}

// unitScales returns the pixels per data unit along x and along y.
func (p *plan) unitScales() (kx, ky float64) {
	xd, yd := p.x.lin.Domain(), p.y.Domain()
	return (p.r - p.l) / (xd[1] - xd[0]), (p.b - p.t) / (yd[1] - yd[0])
}

// equalScale applies Chart.EqualScale after the usual layout, last, and
// only ever shrinks the plot, centring it in the space it leaves. pre is
// the plan as it was before the first layout.
//
// When y has more pixels per unit than x (the y branch), the plot is too
// tall: the layout runs again from pre with the plot inset at its top and
// bottom to the height that matches x, which recomputes everything
// derived from the plot's height (the Y ticks and so the left margin, the
// X axis rows, the direct labels). Should wider Y tick labels move the
// plot's left edge right, x has fewer pixels per unit than y again, so
// the pass repeats, never letting the left margin narrow, until the two
// agree. When x has more pixels per unit than y (the x branch, also after
// a y pass whose Y labels came out narrower), the plot narrows about its
// center, and the x scale, its tick labels, the X label and the
// positions are recomputed; nothing on the y side depends on the plot's
// left or right edge, except where the Y tick labels are drawn, which
// follows the left edge. Bubbles are refitted to the final plot.
//
// Neither branch takes the plot below 1 px, wide or high: where the
// equal size would be smaller (domains of very different spans in a
// small chart), the plot stops at 1 px and its scales stay unequal.
func (p *plan) equalScale(pre *plan) {
	kx, ky := p.unitScales()
	if !(kx > 0 && ky > 0 && valid(kx) && valid(ky)) {
		return
	}
	yd := p.y.Domain()
	for pass := 0; ky > kx*(1+equalTol) && pass < maxEqualPasses; pass++ {
		inset := p.eqInset + ((p.b-p.t)-float64(kx*(yd[1]-yd[0])))/2
		minLeft := p.l - p.cl
		// The bubbles' fitted domains, which pre predates; EqualScale's
		// fixed domains leave them unset, but a re-layout must not lose
		// them.
		fitY, fitX, padT, stepY, stepX := p.fitY, p.fitX, p.padT, p.stepY, p.stepX
		*p = *pre
		p.fitY, p.fitX, p.padT, p.stepY, p.stepX = fitY, fitX, padT, stepY, stepX
		p.eqInset, p.eqMinLeft = inset, minLeft
		p.layout()
		if p.sized {
			p.bubbleRadii()
		}
		kx, ky = p.unitScales()
	}
	if kx > ky*(1+equalTol) {
		xd := p.x.lin.Domain()
		// At least 1 px wide, as the y pass keeps the plot 1 px high: an
		// x domain whose equal width would be under 1 px is drawn as a
		// 1 px sliver, its scales unequal, rather than as an empty plot
		// (spec §4.2). Never wider than it was.
		w := math.Min(math.Max(float64(ky*(xd[1]-xd[0])), 1), p.r-p.l)
		mid := (p.l + p.r) / 2
		p.l, p.r = mid-w/2, mid+w/2
		p.setXScale()
		p.xTicks = p.xTickLabels()
		p.finishX()
		if p.sized {
			p.bubbleRadii()
		}
	}
}
