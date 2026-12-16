package sim

import "cmp"

// beginSavedRouteContinuation hands a motion's still-unwalked saved route to
// ordinary native movement when its imported crossing and pending turn finish.
// A route whose first element lies past Chebyshev 2 follows MOVE-283's plain
// reading (DIV-953): with more than StaticIsntNeeded (5) nodes the unit walks
// toward the head cell; otherwise it takes one cell step toward the head and
// frees its route. m.StaticRoute and m.DynamicRoute stay untouched for export.
//
// SAV-630, SAV-631, SAV-632, SAV-634, MOVE-283
func (w *World) beginSavedRouteContinuation(i int, m *SavedActorMotion) bool {
	e := &w.entities[i]
	here := uint16(e.Y)<<8 | uint16(e.X)
	trim := func(list []uint16) []uint16 {
		for len(list) > 0 && list[0] == here {
			list = list[1:]
		}
		return list
	}
	raw := m.DynamicRoute
	packed := trim(raw)
	if len(packed) == 0 {
		raw = m.StaticRoute
		packed = trim(raw)
	}
	if len(packed) == 0 {
		return false
	}
	const anchorRadius = 2
	anchor := cell{x: int32(raw[0] & 0xff), y: int32(raw[0] >> 8)}
	var route []cell
	if (cell{x: e.X, y: e.Y}).chebyshevTo(anchor) > anchorRadius {
		// A guard stands (original saves game0022 to game0024).
		if e.ActorState == actorStateGuard {
			return false
		}
		// DIV-953, MOVE-283: a far saved route is not dropped; above
		// StaticIsntNeeded (5) nodes aim at the head goal, else take one step
		// toward it by sign and clear the route once that step finishes.
		if int64(len(packed)) > int64(w.pathFinding().StaticIsntNeeded) {
			route = []cell{anchor}
		} else {
			route = []cell{{
				x: e.X + int32(cmp.Compare(anchor.x, e.X)),
				y: e.Y + int32(cmp.Compare(anchor.y, e.Y)),
			}}
		}
	} else {
		route = make([]cell, len(packed))
		for k, p := range packed {
			route[k] = cell{x: int32(p & 0xff), y: int32(p >> 8)}
		}
	}
	last := route[len(route)-1]
	m.Current, m.Active, m.Issue = false, false, "native movement continues the imported route"
	w.cancelTurnForTargetChange(i, last.x, last.y)
	w.routes[i] = route
	e.HasTarget, e.TargetX, e.TargetY = true, last.x, last.y
	moverBodies[w.game.movers].loadWalk(e, &m.Mover)
	return true
}

// listSavedClaim lists the step a loaded turn claimed, unless an adjacent route
// head replaces it (MOVE-219). A held cell clears the walk.
func (w *World) listSavedClaim(s *routeScratch, i int, m *SavedActorMotion) {
	e := &w.entities[i]
	claim := moverClaim(&m.Mover)
	here, next := cell{x: e.X, y: e.Y}, cell{x: int32(claim & 255), y: int32(claim >> 8)}
	if claim == 0 || !e.HasTarget || here.chebyshevTo(next) != 1 {
		return
	}
	if head := w.routes[i][0]; head != next && here.chebyshevTo(head) == 1 {
		return
	}
	if !w.cellsOpen(s, i, next.x, next.y, e.TokenSize, true) {
		e.Walk = WalkRefresh{}
		return
	}
	e.Walk.list(next)
	s.syncClaim(w, i)
}
