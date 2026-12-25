package sim

import "slices"

// PlaceMissionParty seats newly constructed party actors in the order given,
// nil being the list's. The first of each player is his hero, whom the drop
// cell itself is offered when his turn comes (SAV-1777, R2-ENGINE-530). The
// caller owns entities and supplies the terrain base was built from.
// Entries marked preserved retain their saved positions. In the first game a
// member the radius search cannot seat is widened onto the nearest admitted
// cell; only a map admitting no cell leaves him refused, OffMap at the last
// tried cell. The second game leaves him off the map there (R2-ENGINE-531).
//
// MISSION-SCATTER-053 supplies radius, candidate order, retries and fallback.
// Admission uses full-footprint rules; a teamplay member starts at his team's
// cell (R2-ENGINE-5863). second names the second game, which base does not know.
func PlaceMissionParty(base *World, grid []byte, entities []Entity, first int, order []int, preserved []bool, x, y int32, draws *Draws, second bool) int {
	view := World{bounds: base.bounds, grid: grid, entities: entities}
	seat := partySeat{draw: draws.Upto, keep: base.seatClamp, low: base.seatLow}
	if second {
		seat.low = func(y int32) bool { return secondGameSearch.skips(base, y) }
	}
	for i := range entities[first:] {
		if !preserved[i] {
			entities[first+i].OffMap = true
		}
	}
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
		hero := !slices.ContainsFunc(entities[first:i], func(e Entity) bool { return e.Owner == entities[i].Owner })
		cx, cy, ok := seat.cell(x, y, partyRadius(entities, i), hero, admit)
		if !ok && !second {
			if wx, wy, found := missionPlacementWiden(x, y, seat.keep, seat.low, admit, base.bounds); found {
				cx, cy, ok = wx, wy, true
			}
		}
		if !ok && (cx < 0 || cy < 0 || cx >= base.bounds.Width || cy >= base.bounds.Height) {
			cx, cy = x, y // a map too small for seatEdge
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

// partyRadius is the radius the actor at index i is seated by: it counts him
// and the units of his own player, bodies left out (PARTY-056, R2-ENGINE-529,
// R2-ENGINE-5905).
func partyRadius(entities []Entity, i int) int32 {
	population := 0
	for j := range entities {
		if j == i || entities[j].Owner == entities[i].Owner && !terminalRegistryActor(&entities[j]) {
			population++
		}
	}
	return missionPlacementRadius(population)
}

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

// partySeat is the one rule a member of a party is seated by: at the start of
// a map, when he enters a running one and when a hero returns.
type partySeat struct {
	draw func(int32) int32
	keep func(x, y int32) (int32, int32)
	low  func(y int32) bool
}

// cell offers a hero (x, y) itself, then scatters him by radius like any other
// member (PARTY-056, R2-ENGINE-530).
func (s partySeat) cell(x, y, radius int32, hero bool, admit func(x, y int32) bool) (int32, int32, bool) {
	if hero {
		if cx, cy, ok := missionPlacementCell(x, y, 0, s.draw, s.keep, s.low, admit); ok {
			return cx, cy, true
		}
	}
	return missionPlacementCell(x, y, radius, s.draw, s.keep, s.low, admit)
}

// missionPlacementCell is the first admitted cell of the radius search, or on
// failure the last one tried (R2-ENGINE-531, DIV-7442). The first game widens
// from the offered cell; a failed second-game search keeps that last cell off
// the map.
func missionPlacementCell(x, y, radius int32, draw func(int32) int32, keep func(x, y int32) (int32, int32), low func(y int32) bool, admit func(int32, int32) bool) (int32, int32, bool) {
	half := radius / 2
	lastX, lastY := x, y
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
		lastX, lastY = cx, cy
	}
	if radius != 0 {
		for cx := x - half; cx <= x+half; cx++ {
			for cy := y - half; cy <= y+half; cy++ {
				if low(cy) {
					continue
				}
				if lastX, lastY = keep(cx, cy); admit(lastX, lastY) {
					return lastX, lastY, true
				}
			}
		}
	}
	return lastX, lastY, false
}

// missionPlacementWiden seats a first-game member the radius search could not
// place on the first admitted cell of growing square rings d = 1, 2, ... around
// the offered cell (MISSION-401). Every ring cell passes through keep and low
// and the same admit; the order is fixed and no draw is taken, so later draws
// do not move. It reports false only when the whole map admits no cell.
func missionPlacementWiden(x, y int32, keep func(x, y int32) (int32, int32), low func(y int32) bool, admit func(int32, int32) bool, bounds Bounds) (int32, int32, bool) {
	abs := func(v int32) int32 {
		if v < 0 {
			return -v
		}
		return v
	}
	limit := max(abs(x)+bounds.Width, abs(y)+bounds.Height) + 1
	try := func(dx, dy int32) (int32, int32, bool) {
		cx, cy := keep(x+dx, y+dy)
		if low(cy) || !admit(cx, cy) {
			return 0, 0, false
		}
		return cx, cy, true
	}
	for d := int32(1); d <= limit; d++ {
		for dy := -d; dy <= d; dy++ {
			if dy == -d || dy == d {
				for dx := -d; dx <= d; dx++ {
					if cx, cy, ok := try(dx, dy); ok {
						return cx, cy, true
					}
				}
				continue
			}
			if cx, cy, ok := try(-d, dy); ok {
				return cx, cy, true
			}
			if cx, cy, ok := try(d, dy); ok {
				return cx, cy, true
			}
		}
	}
	return 0, 0, false
}
