package sim

import (
	"encoding/binary"
)

// WalkRefresh is a walking mover's dynamic route state between passes
// (MOVE-REFRESH-012, AI-885). Age counts centred calls and a search resets it. Searches is
// +0x09: near searches since the last far one. Listed says the head of the
// last near route, NextX/NextY (+0x06), is still owed a step; the step taking
// it ends the list and clears the cell. Waited is the pending byte a
// blocked-cell wait leaves in place of the walk's. Every field is zero while
// the mover holds no walk.
type WalkRefresh struct {
	Age, Searches uint8
	Listed        bool
	Waited        bool
	NextX, NextY  int32
}

// list is the one writer of a listed step.
func (r *WalkRefresh) list(c cell) {
	r.Listed, r.NextX, r.NextY = true, c.x, c.y
}

// listedStep is the step e has listed and not yet taken.
func (e *Entity) listedStep() (cell, bool) {
	return cell{x: e.Walk.NextX, y: e.Walk.NextY}, e.Walk.Listed && e.HasTarget && e.Transit == 0
}

func (w *World) countWalkPass(i int) { w.entities[i].Walk.Age++ }

// walkNext is the listed step of entity i while it is still one cell off.
func (w *World) walkNext(i int) (cell, bool) {
	e := &w.entities[i]
	next := cell{x: e.Walk.NextX, y: e.Walk.NextY}
	return next, e.Walk.Listed && int32(e.Walk.Age) <= w.pathFinding().DynamicRefreshRate &&
		(cell{x: e.X, y: e.Y}).chebyshevTo(next) == 1
}

// nearBudgetRule is the layer budget rule of entity i's near search.
func (w *World) nearBudgetRule(i int) budgetRule {
	if footprintSide(w.entities[i].TokenSize) > 1 {
		return nearLargeBudget
	}
	return scaledBudget
}

func (w *World) nearStep(s *routeScratch, i int, goal cell, settle settleRule) (cell, bool) {
	r := &w.entities[i].Walk
	rule := w.nearBudgetRule(i)
	step, ok := w.searchRoute(s, i, unitRelation, dynamicWindow, rule, settle, goal.x, goal.y)
	e := &w.entities[i]
	if route := w.routes[i]; len(route) > 0 && (cell{e.X, e.Y}).chebyshevTo(route[0]) <= int64(w.pathFinding().DynamicByStaticLookup) {
		w.routes[i] = route[1:]
	}
	*r = WalkRefresh{Searches: r.Searches}
	if !ok || len(step) == 0 {
		return cell{}, false
	}
	r.list(step[0])
	return step[0], true
}

// waitsBehind is the walk's admission gate (MOVE-WAIT-008, MOVE-130): with
// the stored route's next cell exactly one cell off and held on the plane, a
// nonzero blocked verdict turns entity i toward that cell and ends its pass
// with no search and no step.
func (w *World) waitsBehind(s *routeScratch, i int) bool {
	route := w.routes[i]
	e := &w.entities[i]
	if len(route) == 0 {
		return false
	}
	c := route[0]
	if (cell{x: e.X, y: e.Y}).chebyshevTo(c) != 1 || w.cellsOpen(s, i, c.x, c.y, e.TokenSize, true) || w.blockedVerdict(s, i, c) == 0 {
		return false
	}
	w.turnToStep(i, c.x, c.y)
	e.Walk.Waited = true
	return true
}

// endBlockedWaits sends every waiting walk on again: a wait leaves no pending
// walk, and the Group pass, once in 16 ticks, issues the next one (MOVE-305,
// AI-1092, AI-1441).
func (w *World) endBlockedWaits() {
	for i := range w.entities {
		w.entities[i].Walk.Waited = false
	}
}

// besideClosedCell reports that entity i stands next to goal while goal is
// closed to it: a walk there is refused on its first pass, and the unit stands
// until the Group pass sends it again (MOVE-181, AI-1221, R2-ENGINE-1970). The
// walk of a player keeps its target through that stand (DIV-2561). s is the
// walk's settled grid, nil outside a walk.
func (w *World) besideClosedCell(s *routeScratch, i int, goal cell) bool {
	return cellOf(&w.entities[i]).chebyshevTo(goal) == 1 && !w.placementOpenOn(s, i, goal.x, goal.y)
}

// blockedVerdict is the blocked-cell verdict for asker i at cell c
// (MOVE-132): 0 lets the asker search round, 1 or 2 makes it wait. Only a
// one-cell unit of a human participant waits. A direct occupant waits it
// while that occupant is alive and either between cells or centred under a
// plain walk or an escort approach (no pursuit, no walk to a cast,
// MOVE-305) that has not itself stopped to wait, unless c is the asker's own
// listed step or its target. With no direct occupant, a mover still between
// cells that left c waits it. Whatever the asker's domain, the units it reads
// are the ground layer's: a flyer waits for the ground unit under the cell and
// never for another flyer (MOVE-220, R2-ENGINE-2318). A walk refused beside its
// closed goal holds nobody up (besideClosedCell).
func (w *World) blockedVerdict(s *routeScratch, i int, c cell) uint8 {
	a := &w.entities[i]
	if footprintSide(a.TokenSize) != 1 || w.computerControlledUnit(*a) || w.claimOf(i).covers(a.ID, c.x, c.y) {
		return 0
	}
	layer := DomainGround.layer()
	for j := range w.entities {
		b := &w.entities[j]
		if j == i || !counted(b) || b.Domain.layer() != layer || !entityCoversCell(b, c.x, c.y) {
			continue
		}
		switch {
		case b.InLife(LifeDecaying):
			return 0
		case w.offCentre(b):
			if !a.Walk.Listed || a.Walk.NextX != c.x || a.Walk.NextY != c.y {
				return 1
			}
			return 0
		case b.HasTarget && !b.Walk.Waited && !b.HasAttackTarget && !w.orderState(b).approaching():
			if w.besideClosedCell(s, j, cell{x: b.TargetX, y: b.TargetY}) {
				return 0
			}
			if a.TargetX != c.x || a.TargetY != c.y {
				return 2
			}
		}
		return 0
	}
	for j := range w.entities {
		b := &w.entities[j]
		if j != i && counted(b) && b.Domain.layer() == layer && w.leavesCell(b, c) {
			return 2
		}
	}
	return 0
}

// loadedStep is the mover of a unit whose loaded step still runs, or nil.
func (w *World) loadedStep(b *Entity) *SavedActorMotion {
	if m := w.motionFor(b.ID); m != nil && m.Current && m.Active {
		return m
	}
	return nil
}

// offCentre reports a unit between two cell centres, on its own step or on
// one a LOAD brought.
func (w *World) offCentre(b *Entity) bool { return b.Transit > 0 || w.loadedStep(b) != nil }

// leavesCell reports that unit b, off centre, comes from cell c (MOVE-220,
// R2-ENGINE-2318). A loaded step names that cell once it has crossed out.
func (w *World) leavesCell(b *Entity, c cell) bool {
	if b.stepping() {
		return b.Stride.FromX == c.x && b.Stride.FromY == c.y
	}
	m := w.loadedStep(b)
	if m == nil {
		return false
	}
	words := moverClaimWords(&m.Mover)
	from := words[1]
	return from != 0 && from != words[0] && from != m.Position.Cell && unpackCell(from) == c
}

// listedStepOpen reports that unit i may take next, the step it has listed.
// Such a step asks no plane again, so a wall raised since the search does not
// hold it (MOVE-WAIT-008, MOVE-219; DIV-7460); a unit on the cell does
// (DIV-2028).
func (w *World) listedStepOpen(s *routeScratch, i int, next cell) bool {
	e := &w.entities[i]
	if w.cellsOpen(s, i, next.x, next.y, e.TokenSize, true) {
		return true
	}
	walled := !eachFootprintCell(e.TokenSize, next.x, next.y, edgeKeepAll, func(x, y int32) bool {
		at, ok := w.cellIndex(x, y)
		return ok && w.grid[at]&blockMagicWall == 0
	})
	return walled && e.Domain != DomainAir && w.cellsOpen(s, i, next.x, next.y, e.TokenSize, false)
}

// walkRefreshFormVersion wraps only Worlds with a mover holding walk refresh
// state. Older forms hold none, which is the zero every mover decodes with.
const walkRefreshFormVersion byte = 145

// walkRefreshRecordLen is one record: the entity index, the two counters, the
// flag byte (bit 0 Listed, bit 1 Waited) and the listed cell.
const walkRefreshRecordLen = 15

var walkRefreshRows = entityFact{version: walkRefreshFormVersion, what: "walk refresh", size: walkRefreshRecordLen,
	held: func(w *World, i int) bool { return w.entities[i].Walk != WalkRefresh{} },
	put: func(e *Entity, b []byte) []byte {
		r := e.Walk
		b = append(b, r.Age, r.Searches, layoutBool(r.Listed)|layoutBool(r.Waited)<<1)
		b = binary.LittleEndian.AppendUint32(b, uint32(r.NextX))
		return binary.LittleEndian.AppendUint32(b, uint32(r.NextY))
	},
	take: func(_ *World, e *Entity, row []byte) bool {
		flags := row[2]
		e.Walk = WalkRefresh{Age: row[0], Searches: row[1], Listed: flags&1 != 0, Waited: flags&2 != 0,
			NextX: int32(binary.LittleEndian.Uint32(row[3:])), NextY: int32(binary.LittleEndian.Uint32(row[7:]))}
		return flags <= 3 && e.HasTarget
	},
}.section()
