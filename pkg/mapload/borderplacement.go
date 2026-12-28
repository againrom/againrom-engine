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
	// RefusedRing is on a map whose border ring covers every cell. On any other
	// map a ring placement is seated on the nearest inner cell (seatCell).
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
// original's own order: each record is seated inside the border ring and
// tested there against the ground, the structures and the units placed before
// it (AI-1542, MOVE-394, R2-ENGINE-1325). Without a table a placement has no
// body to test, and only its owner refuses it.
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
		x, y, seated := seatCell(int(cx), int(cy), w, h)
		switch {
		case unrostered(m, u):
			out[i].Refusal = RefusedOwner
		case undefined(u, t):
			out[i].Refusal = RefusedClass
		case !seated:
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

// seatCell is the cell the loader seats a unit of cell x,y on: a border-ring
// coordinate goes to the nearest inner one, and the unit is tested there and
// nowhere else (MISSION-115, MISSION-172, R2-ENGINE-2094, R2-ENGINE-2095). ok
// is false on a map with no inner cell.
func seatCell(x, y, w, h int) (sx, sy int, ok bool) {
	in := playable(w, h)
	if in.Empty() {
		return x, y, false
	}
	return min(max(x, in.Min.X), in.Max.X-1), min(max(y, in.Min.Y), in.Max.Y-1), true
}

// SeatCell is the cell of m a unit authored on cell stands on (seatCell).
func SeatCell(m *alm.Map, cell image.Point) image.Point {
	x, y, _ := seatCell(cell.X, cell.Y, int(m.Width), int(m.Height))
	return image.Pt(x, y)
}

// WithdrawBorderPlacements removes, in place, every placed unit the original
// loader builds none from under table t (PlacementFates), moves each kept one
// of the border ring to its seat, and returns how many it removed. A removed
// placement is no entity and takes no id, so the surviving placements take
// consecutive ids.
func WithdrawBorderPlacements(m *alm.Map, t *Table) int {
	n, _ := WithdrawPlacementsWithReport(m, t)
	return n
}

// WithdrawPlacementsWithReport also names each unit skipped for an unknown class.
func WithdrawPlacementsWithReport(m *alm.Map, t *Table) (int, []uint16) {
	if m == nil {
		return 0, nil
	}
	var missing []uint16
	fates, i := PlacementFates(m, t), -1
	n := WithdrawUnits(m, func(u alm.Unit) bool {
		i++
		if fates[i].Refusal == RefusedClass {
			missing = append(missing, u.UnitID)
		}
		return fates[i].Refusal != Kept
	})
	for i := range m.Units {
		m.Units[i] = SeatedPlacement(m, m.Units[i])
	}
	return n, missing
}

// SeatedPlacement moves u to its start cell and keeps the subcell offsets.
func SeatedPlacement(m *alm.Map, u alm.Unit) alm.Unit {
	cx, cy := unitCell(u)
	x, y, _ := seatCell(int(cx), int(cy), m.Width, m.Height)
	u.X, u.Y = uint32(x)<<8|u.X&0xff, uint32(y)<<8|u.Y&0xff
	return u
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
	return !HasRosterSlot(m, u.Owner)
}

func HasRosterSlot(m *alm.Map, slot uint32) bool {
	return slot > 0 && uint64(slot) <= uint64(RosterSlots(m))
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
// unit can stand on. It is empty on a map whose ring covers every cell.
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
