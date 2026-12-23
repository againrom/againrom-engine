package terrain

// UnitCategory separates registration populations sharing one sprite format.
// ANIM-CATEGORY-084 joins ordinary/alternate CUnit and CAirUnit to selectors
// 2/4/3. Zero is an ordinary unit, including artless native fixtures.
type UnitCategory uint8

const (
	UnitOrdinary UnitCategory = iota
	UnitAlternate
	UnitAir
)

// AirHeight is how many pixels a flying body, its bars and marks stand above
// its ground point; its shadow stays on the ground (ANIM-CATEGORY-084,
// ANIM-044, UNIT-268).
const AirHeight = 16

// UnitCategoryFor reads the placed class before any art substitution.
// REG-UNITS-061 and ANIM-CATEGORY-084: nonzero Z selects CAirUnit regardless
// of corpse stage; CUnit stages >=2 use the alternate registration.
// Native state has no equivalent of drawable client flag +0x18c & 0x80.
// This function does not substitute an unrelated simulation flag for it.
func UnitCategoryFor(class *UnitClass, corpseStage uint8) UnitCategory {
	if class != nil && class.Z != 0 {
		return UnitAir
	}
	if corpseStage >= 2 {
		return UnitAlternate
	}
	return UnitOrdinary
}
