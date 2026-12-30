package sim

// PursuitSearch is a pursuer's route-search state between passes: the victim
// its last full search or rebuild was for (`mover+0x7c`), the static count
// that search left (`mover+0x8a`), the passes counted since (`mover+0x09`),
// the route end (`mover+0x76`) and the victim's cell at the last full search
// or rebuild (`mover+0x8c`). The static list itself is the world's stored route
// (AI-413, AI-415, AI-417).
//
// Held false is the one inactive shape and it is all zero, which is also what
// a fresh mover holds: its first centred pass out of reach is a full search
// (AI-414).
type PursuitSearch struct {
	Held       bool
	Victim     EntityID
	Count      uint16
	Passes     uint8
	EndX, EndY int32
	AimX, AimY int32
}

// pursuitEntry is what a pursuit pass is entered for: the unit at index
// target, the attack's victim or, with cast, the target of an armed cast
// order at a unit. The actor approach passes the order's target and reach to
// the pursuit step (MAGIC-538); the cast starts once in reach, so a cast
// entry never strikes (stepBookCast).
type pursuitEntry struct {
	target int
	cast   bool
}

// pursue is one pursuit pass of actor i on its entry's unit, run for a
// mover on its cell centre and outside its stop distance (AI-414). A changed
// victim starts afresh (AI-413). Passes above a third of the static count plus
// one re-search: in full toward the victim's cell while the last count is above
// five, else the route end alone, and an empty list cancels (AI-415, AI-373).
// A full search that misses the victim's cell stamps (stampMissedApproach).
// Every full search and every rebuild stores the victim's present cell as the
// aim, so a unit standing on its route end after a rebuild matches in the same
// pass (AI-1250, AI-1251). Standing on the route end with the victim where the
// last rebuild or full search found it forgets the victim (AI-415). The near search aims at the route end, the
// head or the configured lookup node. An empty search aimed at the end cancels
// (AI-373, MOVE-100). A listed step survives a turn until its age expires (AI-885).
func (w *World) pursue(s *routeScratch, i int, entry pursuitEntry, heldFirstCall bool) {
	e := &w.entities[i]
	t := w.entities[entry.target]
	victim := cell{x: t.X, y: t.Y}
	p := &e.Pursuit
	e.Walk.Age++
	if !p.Held || p.Victim != t.ID {
		*p = PursuitSearch{Count: 0xff, Passes: 0xff, EndX: victim.x, EndY: victim.y, AimX: victim.x, AimY: victim.y}
		e.Walk = WalkRefresh{Age: e.Walk.Age}
		w.routes[i] = nil
	}
	if int(p.Passes) > len(w.routes[i])/3+1 {
		if int32(p.Count) > w.pathFinding().StaticIsntNeeded {
			route, ok := w.searchRoute(s, i, terrainRelation, noWindow, w.farBudgetFor(i), settleOrdered, victim.x, victim.y)
			if s.missed {
				w.stampMissedApproach(i, s.sub, victim)
			}
			if !ok {
				route = nil
			}
			w.routes[i] = route
			e.Walk = WalkRefresh{Age: e.Walk.Age}
			if len(route) > 0 {
				end := route[len(route)-1]
				p.EndX, p.EndY = end.x, end.y
			}
		} else {
			w.routes[i] = []cell{{x: p.EndX, y: p.EndY}}
		}
		p.AimX, p.AimY = victim.x, victim.y
		p.Count = uint16(len(w.routes[i]))
		if len(w.routes[i]) == 0 {
			w.cancelPursuit(s, i, t.ID)
			return
		}
		p.Held, p.Victim, p.Passes = true, t.ID, 0
		moverBodies[w.game.movers].shareSearch(w, i)
	}
	w.walkTo(s, i, p.EndX, p.EndY)
	if e.X == p.EndX && e.Y == p.EndY && p.AimX == victim.x && p.AimY == victim.y {
		// The pass after this one sees a changed victim, which resets every
		// field here; a SAVE before it holds the counted pass and the search's
		// count and aim without the victim (AI-415, AI-885, AI-1251).
		passes := p.Passes + 1
		moverBodies[w.game.movers].closeSearch(w, i)
		*p = PursuitSearch{}
		e.Walk.Searches = passes
		return
	}

	route := w.routes[i]
	goal := cell{x: p.EndX, y: p.EndY}
	goalAt, aimsAtEnd := routeEndGoal(w.pathFinding(), route, cell{x: e.X, y: e.Y})
	if !aimsAtEnd {
		goal = route[goalAt]
	}
	var head cell
	check := w.rules.Listens(ruleClearPath) && !entry.cast && len(route) > 0 && p.AimX == victim.x && p.AimY == victim.y
	if check {
		head = route[0]
	}
	next, listed := w.walkNext(i)
	if !listed {
		next, listed = w.nearStep(s, i, goal, settleVictim)
		p.Passes++
	}
	if !listed {
		if check && w.offerClearPath(s, i, entry.target, head) {
			return
		}
		// A human participant's order takes the stall count and the whole-map
		// check instead of the cancel, so a passing ally cannot end it, and
		// forgets a route end that served nothing, so its next pass searches
		// in full toward where the victim now stands (DIV-2561).
		if w.HumanOwner(e.Owner) {
			if aimsAtEnd {
				*p = PursuitSearch{}
			}
			e.Stall++
			if e.Stall >= stallLimit {
				// A cast entry answers no attack refusal.
				refused := !entry.cast && w.pursuitRefused(s, i)
				if w.restAt(s, i) && refused {
					w.answerRefusedPursuit(i, searchNear)
				}
			}
			return
		}
		if aimsAtEnd {
			w.cancelPursuit(s, i, t.ID)
		}
		return
	}
	if w.advanceStep(s, i, next, heldFirstCall) == stepTaken {
		e.Walk = WalkRefresh{Age: e.Walk.Age}
	}
}

// cancelPursuit is the raised route-failure flag of pursuer i: the walk ends
// and the order machine answers the refusal (AI-ROUTE-045). The
// search record keeps the victim the search ran for, so the next pass at the
// same victim skips the victim-change block (DIV-2557); a refusal that never
// reached a search clears the record elsewhere.
func (w *World) cancelPursuit(s *routeScratch, i int, victim EntityID) {
	p := &w.entities[i].Pursuit
	p.Held, p.Victim = true, victim
	moverBodies[w.game.movers].shareSearch(w, i)
	if w.restAt(s, i) {
		w.answerRefusedPursuit(i, searchNear)
	}
}

// routeEndGoal is where a near search aims along a stored route from the cell
// from: the route end while at most p.StaticIsntNeeded cells remain
// (aimsAtEnd, index of the last cell), else the head when from lies more than
// p.DynamicByStaticLookup off it, else the cell at that index. It is the one
// builder of this rule for the pursuit and for a walk that applies it. The
// index never leaves the route, whatever the file says: an empty route aims
// at its end (index -1, as the shipped value does) and the look-ahead stops
// at the last cell.
func routeEndGoal(p PathFinding, route []cell, from cell) (index int, aimsAtEnd bool) {
	switch {
	case len(route) == 0 || int64(len(route)) <= int64(p.StaticIsntNeeded):
		return len(route) - 1, true
	case from.chebyshevTo(route[0]) > int64(p.DynamicByStaticLookup):
		return 0, false
	}
	return min(max(0, int(p.DynamicByStaticLookup)), len(route)-1), false
}
