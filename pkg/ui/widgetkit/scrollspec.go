package widgetkit

import "math"

// ScrollSpec is one scrolling list's row of the list model: its steps, in the
// rows or lines the list counts.
type ScrollSpec struct {
	// Wheel is the units one notch moves.
	Wheel int
	// Whole means the wheel moves by its whole notches (a fraction below one
	// notch moves nothing); otherwise it moves by its sign alone.
	Whole bool
	// Key is the arrow key's step, and a bar line request's.
	Key int
	// Lap is how many units a page down keeps in view; a page up keeps none.
	Lap int
}

// LauncherList is the row of the launcher window's lists.
var LauncherList = ScrollSpec{Wheel: 1}

// WheelSource is an input that carries a wheel reading.
type WheelSource interface {
	WheelNotches() float64
}

// Notches is a bare wheel reading.
type Notches float64

func (n Notches) WheelNotches() float64 { return float64(n) }

// WheelStep is the signed step the wheel asks of the list, positive towards
// the end: a turn away from the user goes towards the first unit.
func (s ScrollSpec) WheelStep(in WheelSource) int {
	w := in.WheelNotches()
	switch {
	case s.Whole:
		return -int(w) * s.Wheel
	case w > 0:
		return -s.Wheel
	case w < 0:
		return s.Wheel
	}
	return 0
}

// WheelAccumulated is WheelStep for a high-resolution wheel: the fraction left
// over from each tick is kept in remainder rather than dropped.
func (s ScrollSpec) WheelAccumulated(remainder *float64, in WheelSource) int {
	wheel := in.WheelNotches()
	if math.IsNaN(wheel) || math.IsInf(wheel, 0) {
		return 0
	}
	*remainder -= math.Max(-100000, math.Min(100000, wheel)) * float64(s.Wheel)
	rows := int(*remainder)
	*remainder -= float64(rows)
	return rows
}

// KeyStep is the signed step of the arrow keys, Up first.
func (s ScrollSpec) KeyStep(up, down bool) int {
	switch {
	case up:
		return -s.Key
	case down:
		return s.Key
	}
	return 0
}

// PageUp and PageDown are the units a page moves over visible units.
func (s ScrollSpec) PageUp(visible int) int   { return visible }
func (s ScrollSpec) PageDown(visible int) int { return visible - s.Lap }

// ListTop clamps a list's first unit in view to its n units, visible of them
// in view at once.
func ListTop(top, n, visible int) int { return max(0, min(top, n-visible)) }
