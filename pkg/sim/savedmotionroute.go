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
	route, near, goal, ok := w.savedWalk(i, m)
	if !ok {
		return false
	}
	if o := w.savedOrder(e.ID); o != nil && o.Raw[8] == 1 {
		w.settleSavedDestination(e.ID, unpackCell(binary.LittleEndian.Uint16(o.Raw[10:])), goal)
	}
	m.Current, m.Active, m.Issue = false, false, "native movement continues the imported route"
	w.cancelTurnForTargetChange(i, goal.x, goal.y)
	w.routes[i] = route
	e.HasTarget, e.TargetX, e.TargetY = true, goal.x, goal.y
	moverBodies[w.game.movers].loadWalk(e, &m.Mover)
	if listed && len(near) > 0 && (cell{x: e.X, y: e.Y}).chebyshevTo(near[0]) == 1 {
		e.Walk.list(near[0])
	}
	return true
}

// savedWalk is what the order of entity i goes on with at a cell centre: the
// far route left, the near list and the goal. Only a walk, an attack and a
// cast at a unit use a saved route (SESSION-223); any other order stands,
// whatever lists it carries. A walk keeps the lists only while its destination
// is the one its last static search was for, else that search runs anew
// (MOVE-283), and with no static node left it goes on to that search's end
// (MOVE-208). A near list that itself leads to the goal serves as the route.
func (w *World) savedWalk(i int, m *SavedActorMotion) (far, near []cell, goal cell, ok bool) {
	e := &w.entities[i]
	here := cell{x: e.X, y: e.Y}
	unpack := func(list []uint16) (out []cell) {
		for _, p := range list {
			if c := unpackCell(p); len(out) > 0 || c != here {
				out = append(out, c)
			}
		}
		return out
	}
	far, near = unpack(m.StaticRoute), unpack(m.DynamicRoute)
	known := false
	if o := w.savedOrder(e.ID); o != nil {
		switch kind, asked, last := o.Raw[8], binary.LittleEndian.Uint16(o.Raw[10:]), readWalkClaim(&m.Mover); {
		case kind == 5 || kind == 8:
		case kind != 1:
			return nil, nil, cell{}, false
		case asked != 0 && asked != last.Target:
			far, near, goal, known = nil, nil, unpackCell(asked), true
		case last.Claim != 0:
			goal, known = unpackCell(last.Claim), true
		}
	}
	if len(far) == 0 && len(near) > 0 && (!known || near[len(near)-1] == goal) {
		far = near
	}
	if len(far) > 0 {
		goal, known = far[len(far)-1], true
	}
	if !known {
		return nil, nil, cell{}, false
	}
	_, inside := w.cellIndex(goal.x, goal.y)
	return far, near, goal, inside && goal != here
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
