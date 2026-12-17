package game

import (
	"math"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// The join's refusal kinds for a map outside a character's level bounds
// (R2-ENGINE-1842): too strong below the low bound, too weak above the high.
const (
	joinTooStrong uint8 = 0xe
	joinTooWeak   uint8 = 0xf
)

// joinRefusalWords are the engine words each refusal kind shows.
var joinRefusalWords = map[uint8]string{
	joinTooStrong: "mapchoice.toostrong",
	joinTooWeak:   "mapchoice.tooweak",
}

// levelBounds are the lowest and highest map level a character may enter.
// The zero value bounds nothing.
type levelBounds struct {
	low, high int32
}

// intersectLevelBounds narrows a and b to the map levels both admit.
func intersectLevelBounds(a, b levelBounds) levelBounds {
	if a.high == 0 {
		return b
	}
	if b.high == 0 {
		return a
	}
	return levelBounds{low: max(a.low, b.low), high: min(a.high, b.high)}
}

// refusal is the join's refusal kind for a map whose level dword is level,
// or 0 when the bounds admit it. A level of -1 is never refused, nor a map
// with no level, level 0, in either game (DIV-6570).
func (b levelBounds) refusal(level uint32) uint8 {
	l := int32(level)
	switch {
	case b.high == 0 || l == -1 || l == 0:
		return 0
	case l < b.low:
		return joinTooStrong
	case l > b.high:
		return joinTooWeak
	}
	return 0
}

// levelBound is one row of a game's level bounds: a best skill level up to
// best gives the map levels of its bounds.
type levelBound struct {
	best int32
	levelBounds
}

// secondLevelBounds are the client loader's bounds by the best of the five
// skill levels (R2-ENGINE-2633).
var secondLevelBounds = []levelBound{
	{25, levelBounds{1, 1}}, {50, levelBounds{1, 2}}, {75, levelBounds{2, 3}},
	{89, levelBounds{3, 3}}, {95, levelBounds{3, 4}}, {math.MaxInt32, levelBounds{4, 4}},
}

// boundsAt is the first row of rows whose best skill is at least best.
func boundsAt(rows []levelBound, best int32) levelBounds {
	for _, r := range rows {
		if best <= r.best {
			return r.levelBounds
		}
	}
	return levelBounds{}
}

// levelBounds are the map levels the stored character c of row may enter:
// the row's bounds for the best of the five skill levels its experience
// holds by the table's experience curve. The map choice and the entry both
// read them; a row without bounds admits every level.
func (f *FrontEnd) levelBounds(row characterStoreRow, c storedCharacter) levelBounds {
	if len(row.levels) == 0 {
		return levelBounds{}
	}
	r, dialect := mapload.TableRules(f.Table), tableDialect(f.Table)
	best := int32(0)
	for s := data.SkillBlade; s < data.SkillSlots; s++ {
		best = max(best, sim.HeldSkillLevel(dialect, r, c.skillXP[s]))
	}
	return boundsAt(row.levels, best)
}

// joinRefusal is the entry's refusal of a map outside the character's
// bounds, by kind and with the kind's engine text.
type joinRefusal struct {
	kind uint8
	text string
}

func (e joinRefusal) Error() string { return e.text }

// refuseLevel is the refusal of entering a map whose level dword is level
// with bounds b, or nil.
func (f *FrontEnd) refuseLevel(b levelBounds, level uint32) error {
	kind := b.refusal(level)
	if kind == 0 {
		return nil
	}
	return joinRefusal{kind: kind, text: f.Words.Engine.Text(joinRefusalWords[kind])}
}
