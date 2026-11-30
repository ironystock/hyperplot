package plot

import "github.com/ironystock/hyperplot/scale"

// axisScale is a continuous axis scale: the y scale, and the x scale of a
// linear x axis. The pipeline maps, ticks and writes the domain through
// it, so a scale of another kind (a log scale) can take an axis without
// touching the code that draws it. Time and band x axes keep their own
// scales in xScale.
type axisScale interface {
	// Map converts a domain value to a pixel.
	Map(v float64) float64
	// Invert converts a pixel back to a domain value.
	Invert(px float64) float64
	// Ticks returns roughly count tick values inside the domain.
	Ticks(count int) []float64
	// Domain returns the domain as drawn, [d0, d1].
	Domain() [2]float64
	// Kind returns the scale kind as data-hp-x and data-hp-y write it
	// (spec/spec.md §4.2): "linear".
	Kind() string
}

// linearAxis is a scale.Linear as an axisScale. It wraps the scale
// rather than embedding it, because scale.Linear's Domain is a field.
type linearAxis struct{ s scale.Linear }

// Map implements axisScale.
func (a linearAxis) Map(v float64) float64 { return a.s.Map(v) }

// Invert implements axisScale.
func (a linearAxis) Invert(px float64) float64 { return a.s.Invert(px) }

// Ticks implements axisScale.
func (a linearAxis) Ticks(count int) []float64 { return a.s.Ticks(count) }

// Domain implements axisScale.
func (a linearAxis) Domain() [2]float64 { return a.s.Domain }

// Kind implements axisScale.
func (linearAxis) Kind() string { return "linear" }
