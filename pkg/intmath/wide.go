package intmath

import "math"

// Clamp32 is v held to the 32-bit range a live number has.
func Clamp32(v int64) int32 { return int32(max(math.MinInt32, min(v, math.MaxInt32))) }

// Add32 is a + b with no wrap.
func Add32(a, b int32) int32 { return Clamp32(int64(a) + int64(b)) }

// MulDiv is a x b / c, taken in 64 bits and truncated toward zero.
func MulDiv(a, b, c int32) int32 { return Clamp32(int64(a) * int64(b) / int64(c)) }

// Word is the signed 16-bit field that holds v, or the field's nearest end
// for a v past it.
func Word(v int32) uint16 { return uint16(int16(max(math.MinInt16, min(v, math.MaxInt16)))) }

// Byte is the unsigned 8-bit field that holds v. A v above the field takes
// its highest value; a negative one keeps its low bits, as a subtraction
// from the field does.
func Byte(v int32) uint8 { return uint8(min(v, math.MaxUint8)) }

// Trunc32 truncates v toward zero into the 32-bit range; NaN is zero.
func Trunc32(v float64) int32 {
	switch {
	case v != v:
		return 0
	case v >= math.MaxInt32:
		return math.MaxInt32
	case v <= math.MinInt32:
		return math.MinInt32
	}
	return int32(v)
}
