package mapload

import (
	"image"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

// Refusal is why the loader builds no unit from a placement, in the order it
// asks.
type Refusal uint8

const (
	// Kept is a placement that becomes a unit.
	Kept Refusal = iota
	// RefusedOwner names no Player of the map, before any actor exists (AI-476).
	RefusedOwner
	// RefusedClass has keys no definition holds (DIV-7122).
	RefusedClass
	// RefusedRing stands on the border ring (TERR-PLACE-208).
	RefusedRing
	// RefusedRow stands above the first row a session map gives out.
	RefusedRow
	// RefusedGround has ground or a structure under its footprint that its
	// movement domain cannot enter.
	RefusedGround
	// RefusedTaken has an earlier unit of its layer under its footprint.
	RefusedTaken
)

// PlacementFate is what the loader does with one placement; By is the index of
// the earlier placement of a RefusedTaken one.
type PlacementFate struct {
	Refusal
	By int
}

// PlacementFates is the fate of every placement of m under table t, by the
// original's own order: each record is tested against the ground, the
// structures and the units placed before it (AI-1542, MOVE-394,
// R2-ENGINE-1325). Without a table a placement has no body to test, and only
// the owner and the ring refuse it.
func PlacementFates(m *alm.Map, t *Table) []PlacementFate { return placementFates(m, m.Units, t) }

func placementFates(m *alm.Map, units []alm.Unit, t *Table) []PlacementFate {
	type slot struct{ layer, cell int }
	var plane []byte
	if t != nil {
		plane = placementPlane(m, t)
	}
	w, h := int(m.Width), int(m.Height)
	taken := map[slot]int{}
	out := make([]PlacementFate, len(units))
	for i, u := range units {
		cx, cy := unitCell(u)
		x, y := int(cx), int(cy)
		switch {
		case unrostered(m, u):
			out[i].Refusal = RefusedOwner
		case undefined(u, t):
			out[i].Refusal = RefusedClass
		case inBorderRing(x, y, w, h):
			out[i].Refusal = RefusedRing
		case sessionMap(m) && y < t.unitKeys().sessionFirstRow():
			out[i].Refusal = RefusedRow
		}
		if out[i].Refusal != Kept || t == nil {
			continue
		}
		domain, side := placedBody(u, t)
		layer := 0
		if domain == sim.DomainAir {
			layer = 1
		}
		var cells []slot
		for k := range side * side {
			fx, fy := x+k/side, y+k%side
			if fx >= w || fy >= h {
				continue
			}
			at := slot{layer, fy*w + fx}
			if at.cell < len(plane) && plane[at.cell]&placementMask(domain) != 0 {
				out[i] = PlacementFate{Refusal: RefusedGround}
				break
			}
			if by, held := taken[at]; held && out[i].Refusal == Kept {
				out[i] = PlacementFate{Refusal: RefusedTaken, By: by}
			}
			cells = append(cells, at)
		}
		if out[i].Refusal == Kept {
			for _, at := range cells {
				taken[at] = i
			}
		}
	}
	return out
}

// undefined reports a placement whose keys name no row of the collection they
// search. A scenario person is kept: his row is composed at the start.
func undefined(u alm.Unit, t *Table) bool {
	r := Resolve(u, t)
	c := t.humans()
	if r.Arm == ArmUnits {
		c = t.units()
	}
	return !r.Found() && r.Arm != ArmNPC && c != nil && c.Len() > 0
}

// placedBody is the movement domain and the footprint side of u's definition.
// A row that does not decode reads as a one-cell walker; the build names it.
func placedBody(u alm.Unit, t *Table) (sim.Domain, int) {
	r := Resolve(u, t)
	switch {
	case !r.Found():
	case r.Arm == ArmUnits:
		if d, err := data.NewUnitDef(t.units().EntryName(r.Index), t.units().EntryParams(r.Index)); err == nil {
			return domainFor(d), max(int(uint8(d.TokenSize)), 1)
		}
	default:
		if h, err := data.NewHumanDef(t.humans().EntryName(r.Index), t.humans().EntryParams(r.Index)); err == nil {
			return domainForCode(h.MovementType), max(int(uint8(h.TokenSize)), 1)
		}
	}
	return sim.DomainGround, 1
}

// WithdrawBorderPlacements removes, in place, every placed unit the original
// loader builds none from under table t (PlacementFates) and returns how many
// it removed. Such a placement is no entity and takes no id, so the surviving
// placements take consecutive ids.
func WithdrawBorderPlacements(m *alm.Map, t *Table) int {
	if m == nil {
		return 0
	}
	fates, i := PlacementFates(m, t), -1
	return WithdrawUnits(m, func(alm.Unit) bool {
		i++
		return fates[i].Refusal != Kept
	})
}

// WithdrawUnits removes from m each placement drop selects, asked once for
// each in record order, into a new list, so a list taken before stays whole;
// it answers how many.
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
// map applies it to its own copy of the map; every other placement stays.
func WithdrawUnrostered(m *alm.Map) int {
	return WithdrawUnits(m, func(u alm.Unit) bool { return unrostered(m, u) })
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

// withdrawnBefore lists, for each placement WithdrawBorderPlacements took out
// of m.Units after its actor was built, how many kept units precede it in
// record order: the original draws such an actor's facing before it deletes
// it (MOVE-120, MOVE-141). It is empty when nothing was withdrawn, or when
// the authored records cannot be reconciled with Units.
func withdrawnBefore(m *alm.Map, t *Table) []int {
	if m == nil || len(m.AuthoredUnits) <= len(m.Units) {
		return nil
	}
	var out []int
	kept := 0
	for _, fate := range placementFates(m, m.AuthoredUnits, t) {
		switch fate.Refusal {
		case RefusedOwner:
		case Kept:
			kept++
		default:
			out = append(out, kept)
		}
	}
	if kept != len(m.Units) {
		return nil
	}
	return out
}
