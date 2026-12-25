package sim

// Map presence: the mission script's power to take a unit off the map and put
// it back (0164). Five instant opcodes reach the two arms below — 16 and 17 for
// one unit, 32 and 33 for every member of a group, and 18 for the pair of a
// removal and a placement.
//
// AI-362: traversal unlink preserves survivor order; a return appends at the
// tail. Identity-sorted entity storage remains independent of that sequence.

// takeOffMap is instant 16's arm: it takes the entity at index i off the map
// and does nothing else.
//
// IT IS IDEMPOTENT, and that is the decoded arm's own first three instructions:
// an actor already carrying the bit returns immediately. So this reports whether
// it changed anything, which is what lets a caller — and a test — tell a removal
// from a re-removal without reading the world twice.
//
// WHAT IT DOES NOT TOUCH is the whole of the rest of the entity: group,
// command group, owner, position, container, equipment, health, order and
// attack target. A removal that reached into another entity's order — an
// attacker's victim, say — would be a write the arm does not make; the
// ATTACKER drops that victim between strikes (advanceAttack, combat.go), and a
// strike already begun lands first.
func (w *World) takeOffMap(i int) bool {
	if w.entities[i].OffMap {
		return false
	}
	w.unlinkActorTraversal(w.entities[i].ID)
	w.releaseFootprint(i)
	w.leavePresenceCells(i)
	w.entities[i].OffMap = true
	w.invalidateActorMotion(w.entities[i].ID, "native removal supersedes original cell membership")
	return true
}

// The two search bounds, both engine search bounds rather than stored fields
// (`TRIG-INSTCENSUS-046`): widening either changes no byte of any shipped file.
//
// placeRadius is the radius every placement search runs at, and placeExact the
// degenerate radius instant 17 tries the retained cell at first. attemptsAt is
// how many random attempts a radius makes: the original's counter starts at 0,
// is raised after a FAILED attempt and is compared JLE against (r*r)/2 + 1, so
// the body runs (r*r)/2 + 2 times — 2 at radius 0 and 6 at radius 3.
const (
	placeExact  int32 = 0
	placeRadius int32 = 3
)

func attemptsAt(r int32) int { return int((r*r)/2 + 2) }

// returnRadii are the radii a return runs positioning at, in order.
var returnRadii = [...]int32{placeExact, placeRadius}

// placeSearch is a positioning call's row data: the axis a random try draws
// first (0 x, 1 y), the map band a candidate is clamped out of, and the lowest
// row a candidate may stand on while the world is a session map. The zero row
// is the first game's search: x first, no clamp, no row bound.
type placeSearch struct {
	firstAxis int
	band      int32
	minRow    int32
}

// secondGameSearch is the second game's positioning row (R2-ENGINE-531,
// R2-ENGINE-2094): y first, an 8-cell band, and no candidate below row 12 on
// a session map.
var secondGameSearch = placeSearch{firstAxis: 1, band: 8, minRow: 12}

func (s placeSearch) clamp(w *World, x, y int32) (int32, int32) {
	if s.band == 0 {
		return x, y
	}
	return min(max(x, s.band), w.bounds.Width-1-s.band), min(max(y, s.band), w.bounds.Height-1-s.band)
}

// skips reports a candidate row the search may not stand on: the row bound
// holds only on a session map, also before its session runs.
func (s placeSearch) skips(w *World, y int32) bool {
	return s.minRow > 0 && (w.visits || w.build.SessionMap) && y < s.minRow
}

// returnToMap is instant 17's arm: it puts the entity at index i back on the
// map at the cell it retained, through the bounded search.
//
// THE CELL IS NOT AUTHORED ANYWHERE. No parameter of the node names one; the
// entity kept its coordinates when it was removed, and those are the cell. That
// is the whole reason the off-map bit is state and not a position.
//
// THE SEARCH IS TWO STAGES AND THEY ARE THE ORIGINAL'S TWO CALLS: one at radius
// 0, which is the exact cell twice because the half-radius and the draws are all
// zero there, and then one at radius 3. It reports whether the unit is back on
// the map.
//
// ON FAILURE NOTHING CHANGES AT ALL — the unit stays off the map, at the cell it
// retained, and there is no retry. This build commits no cell until an attempt
// succeeds, where the original writes the position object at each attempt and so
// leaves a failed search's last attempt standing (spec SC-4). The difference is
// unobservable on the shipped corpus: every trigger naming one of these nodes
// carries once = 1, so no shipped map ever searches from a drifted cell.
//
// AN ENTITY ALREADY ON THE MAP IS LEFT ALONE. The original's arm has no such
// test — it would append an already-listed actor a second time — and that is
// undefined behaviour rather than behaviour, refused here on registerAt's and
// the give-all self-transfer's own precedent.
func (w *World) returnToMap(i int) bool { return w.returnBy(i, w.game.sessionLeave) }

// returnBy runs positioning by row s at each return radius from the retained
// cell. A failed radius hands the next its clamped origin, where the original's
// failed call leaves the position.
func (w *World) returnBy(i int, s placeSearch) bool {
	if !w.entities[i].OffMap {
		return false
	}
	x, y := w.entities[i].X, w.entities[i].Y
	for _, r := range returnRadii {
		if w.position(i, x, y, r, s) {
			return true
		}
		x, y = s.clamp(w, x, y)
	}
	return false
}

// position is one positioning call that puts the entity at index i on the
// first cell the search finds.
func (w *World) position(i int, x, y, r int32, s placeSearch) bool {
	_, _, ok := w.placementCell(x, y, r, s, func(cx, cy int32) bool { return w.placeAt(i, cx, cy) })
	return ok
}

// placeNear is the placement half alone: the six random attempts around (x,
// y) and then the exhaustive square, with the cell supplied by the caller
// rather than read off the entity. It is what instant 18 reaches, and what
// returnToMap falls through to once the exact cell has been tried twice.
func (w *World) placeNear(i int, x, y int32) bool {
	return w.position(i, x, y, placeRadius, w.game.sessionLeave)
}

// placementCell is the one positioning search, for both games' callers: the
// entity-placing calls above, the second game's Summon and the Outposts. At
// radius r it makes attemptsAt(r) random tries, each drawn as (x - r/2 +
// uniform(r), y - r/2 + uniform(r)) in the row's axis order, then, when r is
// above 0, scans [x-r/2, x+r/2] by [y-r/2, y+r/2], x outer and y inner. Each
// candidate is offered to fits and the first that fits is returned. It writes
// nothing itself.
//
// EVERY TRY DRAWS TWICE, radius 0 included. The original's helper calls its
// random routine at every try whatever the radius, and this package's uniform
// draws even where the answer is fixed, for the same reason: how many draws an
// advance makes must follow from the world's state and never from a value a
// draw produced. At radius 0 both draws return 0 and both are consumed, so the
// two tries are the exact cell twice.
//
// THE WINDOW IS THE CLAIM'S OWN ARITHMETIC and not its prose summary (spec
// SC-5). `TRIG-RETURN-042` quotes the try as (x - r/2 + rand(r), ...), which at
// r = 3 reaches x - 1 through x + 2, and separately summarises the six tries as
// falling inside the 3x3 square. The quoted expression is the instruction-level
// fact and is what is implemented; the scan is 3x3 in both readings.
//
// THE SCAN'S AXIS ORDER IS AUTHORED for the first game (spec SC-6): its claim
// says "in order" and not which axis is outer. The second game's claim states
// x outer.
//
// Row s orders the two draws, clamps a drawn cell, and skips a clamped row
// below its bound in the random tries (a skipped try has drawn both values) and
// an unclamped row below it in the scan, before the clamp.
func (w *World) placementCell(x, y, r int32, s placeSearch, fits func(cx, cy int32) bool) (int32, int32, bool) {
	half := r / 2
	for n := attemptsAt(r); n > 0; n-- {
		var drawn [2]int32
		drawn[s.firstAxis] = w.uniform(r)
		drawn[1-s.firstAxis] = w.uniform(r)
		cx, cy := s.clamp(w, x-half+drawn[0], y-half+drawn[1])
		if !s.skips(w, cy) && fits(cx, cy) {
			return cx, cy, true
		}
	}
	if r == 0 {
		return 0, 0, false
	}
	for cx := x - half; cx <= x+half; cx++ {
		for cy := y - half; cy <= y+half; cy++ {
			if s.skips(w, cy) {
				continue
			}
			if px, py := s.clamp(w, cx, cy); fits(px, py) {
				return px, py, true
			}
		}
	}
	return 0, 0, false
}

// placeAt offers one anchor: if the entity at index i fits there with its whole
// footprint, it is put there and put back on the map, and this reports true.
// Otherwise nothing is written.
//
// THE TWO WRITES ARE ONE ACT. A cell written without the bit cleared would move
// a unit that is still off the map, and a bit cleared without a cell would put
// one back wherever it happened to be standing.
func (w *World) placeAt(i int, x, y int32) bool {
	if !w.attachFootprint(i, x, y) {
		return false
	}
	e := &w.entities[i]
	w.setActorCell(i, x, y)
	w.invalidateActorMotion(e.ID, "native placement supersedes original movement")
	e.clearStride()
	// The placed body stands at its cell's centre; a known native position
	// block says so, as the SAV writer writes it.
	for index, value := range [4]byte{byte(x), byte(y), 128, 128} {
		if e.NativeBasis.BlockByteKnown(index) {
			e.NativeBasis.Block[index] = value
		}
	}
	w.appendActorTraversal(e.ID)
	e.OffMap = false
	w.insertActorRuntimeID(e.ID)
	w.enterPresenceCells(i)
	w.syncFootprint(i)
	return true
}

// leavePresenceCells and enterPresenceCells keep a World's cell slots with
// map presence: a removal leaves the actor's cells and a placement enters
// them, by the crossing's rules (SAV-CELLLEAVE-584, SAV-CELLENTRY-582;
// DIV-3099). A World holds slots with planes or as a slot table; any other
// World holds none.
func (w *World) leavePresenceCells(i int) {
	if w.holdsPresenceSlots() {
		w.releaseCellSlots(i, cell{x: w.entities[i].X, y: w.entities[i].Y})
		w.refreshSavedPlaneBlocks()
	}
}

// holdsPresenceSlots is true for a World with planes and for one whose own
// slot table stands without imported motion.
func (w *World) holdsPresenceSlots() bool {
	return w.savedCellPlanes != nil || w.HoldsSlotTable() && (w.savedMotion == nil || len(w.savedMotion.Motions) == 0)
}

// enteredCell reports whether actor i really entered cell (x, y) of its
// footprint. A wide unit's placement stops at the first taken cell, so its
// lists and the strikes find it only on the cells before that one (UNIT-740,
// AI-1298). A World without slots, or whose slots hold no cell of the actor,
// has the whole footprint entered.
func (w *World) enteredCell(i int, x, y int32) bool {
	e := &w.entities[i]
	if e.TokenSize <= 1 || !w.holdsPresenceSlots() || w.slotHolds(e, x, y) {
		return true
	}
	some := false
	eachFootprintCell(e.TokenSize, e.X, e.Y, edgeKeepAll, func(cx, cy int32) bool {
		some = w.slotHolds(e, cx, cy)
		return !some
	})
	return !some
}

// slotHolds reports whether the slot of e's layer at cell (x, y) holds e.
func (w *World) slotHolds(e *Entity, x, y int32) bool {
	key, ok := savedPlaneKey(x, y)
	if !ok {
		return false
	}
	c := w.motionCell(key)
	if c == nil {
		return false
	}
	slot := motionSlot(c, e.Domain.layer())
	return slot.Bound && slot.Entity == e.ID
}

func (w *World) enterPresenceCells(i int) {
	if w.holdsPresenceSlots() {
		e := w.entities[i]
		w.occupyCellSlots(i, cell{x: e.X, y: e.Y}, w.motionActorKey(e.ID), false)
		w.refreshSavedPlaneBlocks()
	}
}

// placeFree is the fit test: may the entity at index i stand with its complete
// footprint anchored on (x, y) as the world stands right now?
//
// IT ASKS THE SAME TWO RELATIONS THE MOVEMENT PREDICATE ASKS — every footprint
// cell is open to the asker's OWN domain's terrain, and no OTHER counted entity
// of that domain's layer overlaps one — so this is not a second movement law.
// What the original's own fit test rejects a cell for beyond occupancy is
// Unknown (`TRIG-RETURN-042`): the routine was not read. This build's answer is
// authored on that seam and provenance.md names it.
//
// IT IS THE ROUTE PLANNER'S OWN OCCUPANCY PREDICATE over a plan built here from
// the entities as they stand (placementOpen), so placement and routing cannot
// disagree about who covers a cell.
//
// THE ASKER IS SKIPPED. It is off the map at every call this package makes, so
// counted already answers false for it; skipping by index says so once rather
// than relying on that, which keeps the test right if it is ever offered an
// on-map asker.
func (w *World) placeFree(i int, x, y int32) bool {
	return w.placementOpen(i, x, y)
}

// groupMembers resolves the current registry membership for instants 32 and 33.
// The dead remain members until teardown; selector resolution retains LOAD order.
func (w *World) groupMembers(group uint32) []int {
	groups, err := w.resolveSavedGroups(group)
	if err != nil {
		return nil
	}
	var out []int
	for _, g := range groups {
		for _, m := range g.Members {
			out = append(out, indexOfEntity(w.entities, m.Entity))
		}
	}
	return out
}
