package sim

import "encoding/binary"

// beginSavedRouteContinuation hands a saved walk that stands at a cell centre
// to ordinary native movement, which walks a far route by near searches of its
// own. listed says the unit was loaded at the centre: its near list is then
// still owed its first step, where a crossing's arrival frees it.
// m.StaticRoute and m.DynamicRoute stay untouched for export.
//
// SAV-630, SAV-631, SAV-632, SAV-634, MOVE-283, SESSION-223, UNIT-557
func (w *World) beginSavedRouteContinuation(i int, m *SavedActorMotion, listed bool) bool {
	e := &w.entities[i]
	route, near, goal, anew, ok := w.savedWalk(i, m)
	if !ok {
		return false
	}
	if o := w.savedOrder(e.ID); o != nil && o.Raw[8] == 1 {
		w.settleSavedDestination(e.ID, o.walkCell(), goal)
	}
	m.Current, m.Active, m.Issue = false, false, "native movement continues the imported route"
	w.cancelTurnForTargetChange(i, goal.x, goal.y)
	w.routes[i] = route
	e.HasTarget, e.TargetX, e.TargetY = true, goal.x, goal.y
	moverBodies[w.game.movers].loadWalk(e, &m.Mover)
	if anew {
		e.Walk = WalkRefresh{Age: e.Walk.Age}
	}
	if listed && len(near) > 0 && (cell{x: e.X, y: e.Y}).chebyshevTo(near[0]) == 1 {
		e.Walk.list(near[0])
	}
	return true
}

// savedWalk is what the order of entity i goes on with at a cell centre: the
// far route left, the near list and the goal. Only a walk, an attack and a
// cast at a unit use a saved route (SESSION-223); any other order stands,
// whatever lists it carries. A walk keeps the lists only while its destination
// is the one its last static search was for, else that search runs anew and its
// count restarts (MOVE-130). With no static node left it goes on to that
// search's end (MOVE-208), where the static list always ends (AI-1112); an
// order that names no destination asks no walk to it. This
// engine's saves may name no searched target, or keep an older walk's list: a
// list is walked only where it ends at the cell the words name. A pursuit
// whose search was adopted counts the static list alone: with none left it
// goes on to that search's end (SAV-1590).
func (w *World) savedWalk(i int, m *SavedActorMotion) (far, near []cell, goal cell, anew, ok bool) {
	e := &w.entities[i]
	return w.savedWalkFrom(e, cell{x: e.X, y: e.Y}, m, w.savedOrder(e.ID))
}

// savedWalkFrom is savedWalk of actor e from the centre here under order o,
// nil for none.
func (w *World) savedWalkFrom(e *Entity, here cell, m *SavedActorMotion, o *SavedActorOrder) (far, near []cell, goal cell, anew, ok bool) {
	unpack := func(list []uint16) (out []cell) {
		for _, p := range list {
			if c := unpackCell(p); len(out) > 0 || c != here {
				out = append(out, c)
			}
		}
		return out
	}
	endsAt := func(list []cell, at cell) bool { return len(list) > 0 && list[len(list)-1] == at }
	far, near = unpack(m.StaticRoute), unpack(m.DynamicRoute)
	known := false
	if o != nil {
		switch kind, asked, last := o.Raw[8], binary.LittleEndian.Uint16(o.Raw[10:]), readWalkClaim(&m.Mover); {
		case (kind == 5 || kind == 8) && (o.Raw[9] == 1 || o.Raw[9] == 2):
			// The strike or the cast already runs: no step of it walks, and a
			// route left from the approach stays unused (UNIT-625, SAV-1807).
			return nil, nil, cell{}, false, false
		case kind == 5 && e.Pursuit.Held && len(far) == 0 && len(near) > 0:
			goal = cell{x: e.Pursuit.EndX, y: e.Pursuit.EndY}
			return nil, near, goal, false, goal != here
		case kind == 5 || kind == 8:
		case kind != 1:
			return nil, nil, cell{}, false, false
		case asked != 0 && last.Target == 0 && (endsAt(far, unpackCell(asked)) || endsAt(near, unpackCell(asked))):
			goal, known = unpackCell(asked), true
			if !endsAt(far, goal) {
				far = near
			}
			near = nil // no search of this engine listed a step
		case asked != 0 && asked != last.Target:
			far, near, goal, known, anew = nil, nil, unpackCell(asked), true, true
		case asked != 0 && last.Claim != 0:
			goal, known = unpackCell(last.Claim), true
			if len(far) > 0 && !endsAt(far, goal) {
				far, near = nil, nil
			}
		}
	}
	if len(far) == 0 && len(near) > 0 && (!known || endsAt(near, goal)) {
		far = near
	}
	if len(far) > 0 {
		goal, known = far[len(far)-1], true
	}
	if !known {
		return nil, nil, cell{}, false, false
	}
	_, inside := w.cellIndex(goal.x, goal.y)
	return far, near, goal, anew, inside && goal != here
}

func unpackCell(p uint16) cell { return cell{x: int32(p & 255), y: int32(p >> 8)} }

// listSavedClaim lists the step a loaded turn claimed, unless an adjacent route
// head replaces it (MOVE-219). A held cell clears the walk.
func (w *World) listSavedClaim(s *routeScratch, i int, m *SavedActorMotion) {
	e := &w.entities[i]
	claim := moverClaim(&m.Mover)
	here, next := cell{x: e.X, y: e.Y}, unpackCell(claim)
	if claim == 0 || !e.HasTarget || e.Walk.Listed || here.chebyshevTo(next) != 1 {
		return
	}
	if route := w.routes[i]; len(route) > 0 && route[0] != next && here.chebyshevTo(route[0]) == 1 {
		return
	}
	if !w.cellsOpen(s, i, next.x, next.y, e.TokenSize, true) {
		e.Walk = WalkRefresh{}
		return
	}
	e.Walk.list(next)
	s.syncClaim(w, i)
}
