package sim

import "slices"

// PlaceMissionParty seats newly constructed party actors in the order given,
// nil being the list's. The first of the list is the hero, whom the drop cell
// itself is offered whenever his turn comes (SAV-1777). The caller owns
// entities and supplies the terrain base was built from.
// Entries marked preserved retain their saved positions. Refused actors remain
// in the list with OffMap set; they do not occupy the drop cell.
//
// MISSION-SCATTER-053 supplies radius, candidate order, retries and fallback.
// Admission uses our existing full-footprint rules. In a teamplay session each
// member is seated from his team's start cell instead (R2-ENGINE-5863).
// second names the second game, which base does not know yet.
func PlaceMissionParty(base *World, grid []byte, entities []Entity, first int, order []int, preserved []bool, x, y int32, draws *Draws, second bool) int {
	view := World{bounds: base.bounds, grid: grid, entities: entities}
	keep, low := base.seatClamp, base.seatLow
	if second {
		low = func(y int32) bool { return secondGameSearch.skips(base, y) }
	}
	population := 0
	for i := range entities {
		if view.HumanOwner(entities[i].Owner) {
			population++
		}
		if i >= first && !preserved[i-first] {
			entities[i].OffMap = true
		}
	}
	radius := missionPlacementRadius(population)
	refused := 0
	seated := func(slot uint32) bool {
		return slices.ContainsFunc(entities[first:], func(e Entity) bool { return e.Owner == slot })
	}
	for at := range entities[first:] {
		i := first + at
		if order != nil {
			i = first + order[at]
		}
		if preserved[i-first] {
			continue
		}
		admit := func(cx, cy int32) bool { return view.placementOpen(i, cx, cy) }
		if base.hasRunes() {
			start := base.build.StartCells[TeamOf(entities[i].Owner, seated)]
			x, y = start.X, start.Y
		}
		cx, cy, ok := x, y, false
		if i == first {
			cx, cy, ok = missionPlacementCell(x, y, 0, draws.Upto, keep, low, admit)
		}
		if !ok {
			cx, cy, ok = missionPlacementCell(x, y, radius, draws.Upto, keep, low, admit)
		}
		entities[i].X, entities[i].Y, entities[i].OffMap = cx, cy, !ok
		if !ok {
			refused++
		}
	}
	return refused
}

// seatEdge is how many cells inside the map a party member is seated.
const seatEdge int32 = 8

// seatClamp brings a candidate cell inside 8..size-9; a coordinate below 0
// goes to the far edge, wherever the drop lies (MISSION-172, R2-ENGINE-531,
// R2-ENGINE-2092).
func (w *World) seatClamp(x, y int32) (int32, int32) {
	clamp := func(v, size int32) int32 {
		if v >= 0 && v < seatEdge {
			return seatEdge
		}
		if v < 0 || v > size-seatEdge-1 {
			return size - seatEdge - 1
		}
		return v
	}
	return clamp(x, int32(w.bounds.Width)), clamp(y, int32(w.bounds.Height))
}

// seatLow reports a row no one is seated on: the second game's session map
// skips the rows below its bound (R2-ENGINE-530, R2-ENGINE-531).
func (w *World) seatLow(y int32) bool { return w.game.sessionLeave.skips(w, y) }

func missionPlacementRadius(population int) int32 {
	// floor(sqrt(n)+4) = floor(sqrt(n))+4. Integer arithmetic keeps
	// this constructor inside the simulation's deterministic numeric boundary.
	n, root := int64(population), int64(0)
	for bit := int64(1) << 31; bit != 0; bit >>= 1 {
		candidate := root | bit
		if candidate <= n/candidate {
			root = candidate
		}
	}
	return int32(uint8(max(5, root+4)))
}

func missionPlacementCell(x, y, radius int32, draw func(int32) int32, keep func(x, y int32) (int32, int32), low func(y int32) bool, admit func(int32, int32) bool) (int32, int32, bool) {
	half := radius / 2
	axis := func() int32 {
		if radius == 0 {
			return 0
		}
		// The original scales a 15-bit draw to inclusive 0..radius.
		return (draw(32767)*(radius+1))>>15 - half
	}
	for attempt := int32(0); attempt < radius*radius/2+2; attempt++ {
		dy := axis()
		cx, cy := keep(x+axis(), y+dy)
		if !low(cy) && admit(cx, cy) {
			return cx, cy, true
		}
	}
	if radius != 0 {
		for cx := x - half; cx <= x+half; cx++ {
			for cy := y - half; cy <= y+half; cy++ {
				if kx, ky := keep(cx, cy); !low(cy) && admit(kx, ky) {
					return kx, ky, true
				}
			}
		}
	}
	return x, y, false
}
