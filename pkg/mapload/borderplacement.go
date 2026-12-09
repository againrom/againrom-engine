package mapload

import (
	"image"

	"againrom/pkg/formats/alm"
)

// WithdrawBorderPlacements removes, in place, every placed unit the loader does
// not place and returns how many it removed. Two kinds are withdrawn. The
// original loader refuses a ring cell and deletes the actor (TERR-PLACE-208).
// It also skips a record whose owner names no Player of the map before any
// actor, Group or order exists (AI-476). Such a placement is no entity and
// takes no id, so the surviving placements take consecutive ids. Interior
// blocked cells keep their placements.
func WithdrawBorderPlacements(m *alm.Map) int {
	return withdrawPlacements(m, true)
}

// withdrawPlacements is the one withdrawal both builds of a world call. It
// always removes a record whose owner names no Player of m; with ring set it
// also removes a record on the border ring.
func withdrawPlacements(m *alm.Map, ring bool) int {
	if m == nil {
		return 0
	}
	w, h := int(m.Width), int(m.Height)
	return WithdrawUnits(m, func(u alm.Unit) bool {
		x, y := unitCell(u)
		return (ring && inBorderRing(int(x), int(y), w, h)) || unrostered(m, u)
	})
}

// WithdrawUnits removes from m each placement drop selects, in record order,
// into a new list, so a list taken before stays whole; it answers how many.
func WithdrawUnits(m *alm.Map, drop func(alm.Unit) bool) int {
	if m == nil || len(m.Units) == 0 {
		return 0
	}
	kept := make([]alm.Unit, 0, len(m.Units))
	for _, u := range m.Units {
		if !drop(u) {
			kept = append(kept, u)
		}
	}
	n := len(m.Units) - len(kept)
	m.Units = kept
	return n
}

// RosterSlots is how many Players m has: its type-5 roster, or the one entry
// the engine synthesises for a map with no type-5 record (ALM-REQ-056).
func RosterSlots(m *alm.Map) int {
	if len(m.Groups) == 0 && !m.Present(alm.TypeGroups) {
		return 1
	}
	return len(m.Groups)
}

// unrostered reports whether u's owner slot names no Player of m. A slot is
// 1-based over the roster, so zero names none.
func unrostered(m *alm.Map, u alm.Unit) bool {
	return u.Owner < 1 || uint64(u.Owner) > uint64(RosterSlots(m))
}

// WithdrawUnrostered removes, in place, every placed unit whose owner names no
// Player of m and returns how many it removed. A world built straight from a
// map applies it to its own copy of the map; a placement on the border ring
// stays.
func WithdrawUnrostered(m *alm.Map) int {
	return withdrawPlacements(m, false)
}

// PlacementEntities maps each placement of m to the entity id a world built
// straight from m gives it, or -1 for a placement that world does not place.
// The ids of the placements it keeps are consecutive.
func PlacementEntities(m *alm.Map) []int {
	out := make([]int, len(m.Units))
	next := 0
	for i, u := range m.Units {
		if unrostered(m, u) {
			out[i] = -1
			continue
		}
		out[i] = next
		next++
	}
	return out
}

// BorderWithdrawn reports whether WithdrawBorderPlacements removes placement i
// of m.
func BorderWithdrawn(m *alm.Map, i int) bool {
	x, y := unitCell(m.Units[i])
	return inBorderRing(int(x), int(y), int(m.Width), int(m.Height)) || unrostered(m, m.Units[i])
}

// InBorderRing reports whether cell x,y is in the border ring.
func InBorderRing(m *alm.Map, x, y int) bool {
	return inBorderRing(x, y, int(m.Width), int(m.Height))
}

// Playable is the rectangle of m's cells inside the border ring: the cells a
// unit can be placed on. It is empty on a map whose ring covers every cell.
func Playable(m *alm.Map) image.Rectangle {
	return playable(int(m.Width), int(m.Height))
}

func playable(w, h int) image.Rectangle {
	r := image.Rectangle{Min: image.Pt(borderDepth, borderDepth), Max: image.Pt(w-borderDepth, h-borderDepth)}
	if r.Empty() {
		return image.Rectangle{}
	}
	return r
}

func inBorderRing(x, y, w, h int) bool {
	return !image.Pt(x, y).In(playable(w, h))
}

// withdrawnBefore lists, for each ring placement WithdrawBorderPlacements took
// out of m.Units, how many kept units precede it in record order. The
// original constructs such an actor, drawing its facing, before the cell
// refusal deletes it (MOVE-120, MOVE-141). It is empty when nothing was
// withdrawn, or when the authored records cannot be reconciled with Units.
func withdrawnBefore(m *alm.Map) []int {
	if m == nil || len(m.AuthoredUnits) <= len(m.Units) {
		return nil
	}
	w, h := int(m.Width), int(m.Height)
	var out []int
	kept := 0
	for _, u := range m.AuthoredUnits {
		if unrostered(m, u) {
			continue
		}
		x, y := unitCell(u)
		if inBorderRing(int(x), int(y), w, h) {
			out = append(out, kept)
			continue
		}
		kept++
	}
	if kept != len(m.Units) {
		return nil
	}
	return out
}
