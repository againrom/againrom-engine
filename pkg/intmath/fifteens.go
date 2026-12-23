package intmath

// FromFifteens is the pair two bytes state: both as they stand, or, when the
// first has its top bit, its other bits and the second in fifteens
// (R2-ENGINE-478 step 1).
func FromFifteens(base, spread byte) (int32, int32) {
	if base&0x80 == 0 {
		return int32(base), int32(spread)
	}
	return int32(base&0x7f) * 15, int32(spread) * 15
}

// InFifteens is the two bytes FromFifteens reads as exactly this pair; ok is
// false for a pair no two bytes state.
func InFifteens(base, spread int32) (b, s byte, ok bool) {
	switch {
	case base >= 0 && base < 0x80 && spread >= 0 && spread <= 255:
		return byte(base), byte(spread), true
	case base >= 0 && base <= 0x7f*15 && base%15 == 0 && spread >= 0 && spread <= 255*15 && spread%15 == 0:
		return byte(base/15) | 0x80, byte(spread / 15), true
	}
	return 0, 0, false
}
