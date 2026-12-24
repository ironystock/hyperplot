package plot

import "github.com/ironystock/hyperplot/scale"

// axisScale is a continuous axis scale: the y scale, and the x scale of a
// numeric x axis. The pipeline maps, ticks and writes the domain through
// it, so that a linear and a log axis (Axis.Log) are drawn by the same
// code. Time and band x axes keep their own
// scales in xScale.
type axisScale interface {
	// Map converts a domain value to a pixel: NaN for one the scale has
	// no place for (a value at or below zero on a log axis).
	Map(v float64) float64
	// Invert converts a pixel back to a domain value.
	Invert(px float64) float64
	// Ticks returns roughly count tick values inside the domain.
	Ticks(count int) []float64
	// TickFormat returns the default labels of ticks, as Ticks(count) or
	// linearTicks chose them.
	TickFormat(ticks []float64, count int) func(float64) string
	// Domain returns the domain as drawn, [d0, d1].
	Domain() [2]float64
	// Kind returns the scale kind as data-hp-x and data-hp-y write it
	// (spec/spec.md §4.2): "linear" or "log".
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

// TickFormat implements axisScale: one precision and one suffix for all
// the ticks.
func (a linearAxis) TickFormat(ticks []float64, _ int) func(float64) string {
	return scale.TickFormat(ticks)
}

// Domain implements axisScale.
func (a linearAxis) Domain() [2]float64 { return a.s.Domain }

// Kind implements axisScale.
func (linearAxis) Kind() string { return "linear" }

// logAxis is a scale.Log as an axisScale. Its domain is positive and
// never empty: see checkLogDomain for a fixed one and logDomain for an
// automatic one.
type logAxis struct{ s scale.Log }

// Map implements axisScale.
func (a logAxis) Map(v float64) float64 { return a.s.Map(v) }

// Invert implements axisScale.
func (a logAxis) Invert(px float64) float64 { return a.s.Invert(px) }

// Ticks implements axisScale.
func (a logAxis) Ticks(count int) []float64 { return a.s.Ticks(count) }

// TickFormat implements axisScale: over a decade or more, each tick in
// its own compact form.
func (a logAxis) TickFormat(_ []float64, count int) func(float64) string {
	return a.s.TickFormat(count)
}

// Domain implements axisScale.
func (a logAxis) Domain() [2]float64 { return a.s.Domain }

// Kind implements axisScale.
func (logAxis) Kind() string { return "log" }
