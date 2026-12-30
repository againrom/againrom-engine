package sim

import (
	"encoding/binary"
	"slices"
)

// RecordedWalk is the movement a second-game Unit record holds: the position,
// the mover block and both route lists of Motion, the order code, the first 16
// bytes of its command, the patrol ring, and the actors the pursuit key +0x7c
// and the command's target +0x0c name. Collects marks the collect
// order, Sack its cell. Own marks a record of a SAVE that states beside its
// records what they cannot hold.
type RecordedWalk struct {
	Motion               SavedActorMotion
	Order                uint32
	Command              [16]byte
	Passes               byte
	MoveLatch            uint32
	Ring                 []uint16
	Victim, Target       EntityID
	HasVictim, HasTarget bool
	Sack                 CellPoint
	Collects, Own        bool
}

// ImportRecordedWalks gives each actor the order, the step, the walk and the
// pursuit its record holds, as the original's LOAD takes the block and both
// lists with no counter reset (R2-ENGINE-3080). A row the World cannot go on
// with leaves its actor standing.
func (w *World) ImportRecordedWalks(rows []RecordedWalk) {
	for _, r := range rows {
		i := indexOfEntity(w.entities, r.Motion.Entity)
		if i >= 0 && w.motionFor(r.Motion.Entity) == nil {
			w.adoptRecordedOrder(i, r)
			w.importRecordedWalk(i, r)
			w.entities[i].resumeRecordedTurn(&r.Motion, r.Own)
			if r.Command[9] == 1 && r.Motion.ActorAction == 3 {
				o := w.savedOrder(r.Motion.Entity)
				if g := w.savedGroupFor(r.Motion.Entity); o == nil && g != nil && w.buildsMissingOrders(g) {
					o = w.constructMissingOrder(i)
				}
				if o != nil {
					o.Raw[0x15] = r.Passes
				}
			}
		}
	}
}

// goal is the walk goal +0x0a of r's command; ok is false for none and for a
// cell off the map.
func (r RecordedWalk) goal(w *World) (packed uint16, ok bool) {
	packed = binary.LittleEndian.Uint16(r.Command[10:])
	at := unpackCell(packed)
	_, inside := w.cellIndex(at.x, at.y)
	return packed, packed != 0 && inside
}

// recordedOrder is the order of member i of an order-none Group, built when
// the actor holds none; nil when no member order decides for him.
func (w *World) recordedOrder(i int) *SavedActorOrder {
	g := w.savedGroupFor(w.entities[i].ID)
	if e := w.entities[i]; g == nil || !e.Alive() || e.OffMap || w.savedRoute(g) != 0 || !w.buildsMissingOrders(g) {
		return nil
	}
	return w.constructMissingOrder(i)
}

// adoptRecordedOrder gives actor i the order code r holds, where the selector
// runs it (R2-ENGINE-1923): the walk with its goal, guard, acquire and the
// patrol with its post, cursor, latch and ring (R2-ENGINE-1624). The attack
// order is importRecordedWalk's. Under another code the actor takes the stance
// setter's order when his Group first decides.
func (w *World) adoptRecordedOrder(i int, r RecordedWalk) {
	e := &w.entities[i]
	goal, walks := r.goal(w)
	if walks && e.ComputerMove(w) {
		if held := w.constructMissingOrder(i); held != nil {
			held.setDestination(goal)
			binary.LittleEndian.PutUint32(held.Raw[0x50:], r.MoveLatch)
			if r.MoveLatch != 0 {
				held.State, held.stoodDown = uint32(actorStateAcquire), true
				e.ActorState = actorStateAcquire
			}
		}
		return
	}
	switch {
	case r.Order == 1 && walks:
	case r.Order == uint32(actorStatePatrol) && len(r.Ring) != 0:
	case (r.Order == uint32(actorStateGuard) || r.Order == uint32(actorStateAcquire)) && r.Order != w.constructedState(*e):
	default:
		return
	}
	held := w.recordedOrder(i)
	if held == nil {
		return
	}
	held.State, held.Authored = r.Order, false
	copy(held.Raw[:2], r.Command[:2])
	switch r.Order {
	case 1:
		held.setDestination(goal)
		held.Raw[8] = 1
		return
	case uint32(actorStatePatrol):
		held.Patrol = slices.Clone(r.Ring)
		copy(held.Raw[:8], r.Command[:8])
		if walks && r.Command[8] == 1 {
			held.setDestination(goal)
			held.Raw[8] = 1
		}
	}
	e.ActorState = uint8(r.Order)
}

func (w *World) importRecordedWalk(i int, r RecordedWalk) {
	e, m := &w.entities[i], r.Motion
	at := unpackCell(m.Position.Cell)
	if e.HasTarget || e.HasAttackTarget || e.Transit != 0 || e.X != at.x || e.Y != at.y {
		return
	}
	if !e.Alive() && e.Decay == DecayFallen && !e.OffMap {
		if s := recordedFelledStride(at, &m.Mover); s.Present {
			e.Stride = s
		}
		return
	}
	if !w.resumeRecordedStep(e, &m) {
		return
	}
	w.setWalkClaim(e.ID, readWalkClaim(&m.Mover))
	if r.Collects {
		// The next group pass searches from the taker's cell again.
		_, inside := w.cellIndex(r.Sack.X, r.Sack.Y)
		if _, collector := w.collectTaker(e.ID); collector && inside && e.PendingOrder.Kind == PendingNone {
			e.PendingOrder = PendingOrder{Kind: PendingCollect, X: r.Sack.X, Y: r.Sack.Y}
		}
		return
	}
	ordered := r.Order == uint32(actorStateEngage)
	attacks := w.resumeRecordedPursuit(e, &r)
	if attacks && !w.attachAttack(i, r.Target, AttackTargetUnit, false) {
		e.Pursuit = PursuitSearch{}
		return
	}
	if attacks && ordered {
		// The order keeps its target until it ends (AI-CMD-054).
		held := w.recordedOrder(i)
		e.ActorState = actorStateEngage
		if held != nil {
			held.State, held.Patrol = uint32(actorStateEngage), nil
			held.authorNative()
			held.Raw[8], held.Raw[0x14] = 5, uint8(e.Reach)
		}
	}
	if r.MoveLatch != 0 && e.ComputerMove(w) {
		return
	}
	if !attacks && r.Command[8] != 1 {
		return
	}
	// A Move Group sends its member on to the goal +0x0a of his own order.
	if asked, ok := r.goal(w); !attacks && ok {
		held := w.savedOrder(e.ID)
		if g := w.savedGroupFor(e.ID); held == nil && g != nil && w.buildsMissingOrders(g) {
			held = w.constructMissingOrder(i)
		}
		if held != nil {
			held.setDestination(asked)
			held.Raw[8] = r.Command[8]
		}
	}
	o := SavedActorOrder{Entity: e.ID}
	copy(o.Raw[:], r.Command[:])
	if route, ok := w.continueRecordedRoute(e, &m, &o); ok {
		w.routes[i] = route
	}
}

// resumeRecordedStep puts e in the step m holds, if any; false for a movement
// the World does not go on with.
func (w *World) resumeRecordedStep(e *Entity, m *SavedActorMotion) bool {
	lists := SavedActorMotion{Position: m.Position, StaticRoute: m.StaticRoute, DynamicRoute: m.DynamicRoute}
	lists.Position.FineX, lists.Position.FineY = 128, 128
	if w.motionAdmissionIssue(lists, *e) != "" {
		return false
	}
	if m.Position.centred() {
		return true
	}
	s, total, elapsed, ok := m.recordedStride()
	if ok {
		e.Stride, e.Transit, e.TransitTotal = s, total-elapsed, total
	}
	return ok
}

// resumeRecordedPursuit reports that r attacks a unit, and gives e the search
// for it. The attack order holds its target between two pursuits too, when
// the prepared byte is 0.
func (w *World) resumeRecordedPursuit(e *Entity, r *RecordedWalk) bool {
	attacks := (r.Command[8] == 5 || r.Order == uint32(actorStateEngage) && r.Command[8] == 0) && r.HasTarget && r.Target != e.ID
	if attacks && r.HasVictim && r.Victim == r.Target {
		if p, ok := w.recordedPursuit(&r.Motion.Mover, r.Victim); ok {
			e.Pursuit = p
		}
	}
	return attacks
}

// continueRecordedRoute sets e on the walk m holds for order o, from the cell
// its step enters, and gives the route; false for no walk.
func (w *World) continueRecordedRoute(e *Entity, m *SavedActorMotion, o *SavedActorOrder) ([]cell, bool) {
	x, y := e.StepCell()
	here := cell{x: x, y: y}
	route, near, goal, anew, ok := w.savedWalkFrom(e, here, m, o)
	if !ok {
		return nil, false
	}
	e.HasTarget, e.TargetX, e.TargetY = true, goal.x, goal.y
	moverBodies[w.game.movers].loadWalk(e, &m.Mover)
	if anew {
		e.Walk = WalkRefresh{Age: e.Walk.Age}
	}
	if e.Transit == 0 && len(near) > 0 && here.chebyshevTo(near[0]) == 1 {
		e.Walk.list(near[0])
	}
	return route, true
}

// ProjectRecordedWalk is the movement a second-game record of actor e holds,
// over m, the one its record holds now: the position, the step, the walk and
// the pursuit, and the two route lists, the nearest cell first. The static
// list is the route left, the local one the step in progress. It is false
// for an actor whose record keeps the movement a LOAD read.
//
// A walk stores +0x6c = 1, the goal +0x74, the route's last cell +0x76 and no
// arrival +0x90, a step its first cell +0x70 (R2-ENGINE-883, R2-ENGINE-1761,
// R2-ENGINE-1966); an approach the victim +0x7c, the count +0x8a and the
// goal's cell +0x8c (R2-ENGINE-1962).
func (w *World) ProjectRecordedWalk(e Entity, m SavedActorMotion, key func(EntityID) uint32, known func(uint32) bool) (SavedActorMotion, bool) {
	i := indexOfEntity(w.entities, e.ID)
	if old := w.motionFor(e.ID); i < 0 || old != nil && old.Current || e.OffMap {
		return m, false
	}
	if !e.Alive() {
		return w.recordedFelledStep(e, m)
	}
	if e.Transit != 0 || e.HasTarget || e.Turning() {
		moving, err := w.ProjectActorMotion(e, m, nil, false)
		if err != nil {
			return m, false
		}
		m = moving
	}
	putStepCost(&m.Mover, w.stepCostWord(e, w.moverCell(e)))
	m.StaticRoute, m.DynamicRoute = nil, nil
	walk := w.pursuitWalkOf(e)
	walk.claimed = false
	storeMoverPursuit(e, walk, &m.Mover, key, known)
	if x, y := e.StepCell(); e.stepping() {
		from, _ := savCell(e.Stride.FromX, e.Stride.FromY)
		putMoverTarget(&m.Mover, from)
		if held, ok := e.heldCell(); ok {
			claim, _ := savCell(held.x, held.y)
			putStepClaim(&m.Mover, claim)
		}
		step, _ := savCell(x, y)
		m.DynamicRoute = append(m.DynamicRoute, step)
	} else if at, ok := e.listedStep(); ok {
		// The turn before a step has stored where it starts (R2-ENGINE-1966).
		from, _ := savCell(e.X, e.Y)
		putMoverTarget(&m.Mover, from)
		step, _ := savCell(at.x, at.y)
		m.DynamicRoute = append(m.DynamicRoute, step)
	}
	if !e.HasTarget {
		return m, true
	}
	for _, c := range w.routes[i] {
		if at, ok := savCell(c.x, c.y); ok {
			m.StaticRoute = append(m.StaticRoute, at)
		}
	}
	if !walk.searched {
		putPointApproach(&m.Mover)
		putWalkClaim(&m.Mover, w.recordedClaim(i, e, m.StaticRoute))
	}
	return m, true
}

// recordedClaim is the claim words of actor e's walk: the ones its order
// keeps, else its target and the last cell of the route left.
func (w *World) recordedClaim(i int, e Entity, route []uint16) walkClaim {
	if c := w.walkClaimOf(e.ID); w.claimsWalk(i) && c != (walkClaim{}) {
		return c
	}
	goal, _ := savCell(e.TargetX, e.TargetY)
	c := walkClaim{Target: goal, Claim: goal}
	if len(route) != 0 {
		c.Claim = route[len(route)-1]
	}
	return c
}

// recordedStride is the crossing m's own operands state and its total and
// elapsed counts, when they satisfy the native rated step.
func (m SavedActorMotion) recordedStride() (s NativeStride, total, elapsed uint16, ok bool) {
	s, total, elapsed, ok = m.strideOperands()
	if !ok {
		return s, 0, 0, false
	}
	at := unpackCell(m.Position.Cell)
	step := stepOf[s.Direction]
	// The position is the origin before the crossing and the next cell after
	// it (R2-ENGINE-1760), so one of the two places holds the fine point.
	for _, back := range [2]int32{0, 1} {
		t := s
		t.FromX, t.FromY = at.x-back*step[0], at.y-back*step[1]
		t.ToX, t.ToY = t.FromX+step[0], t.FromY+step[1]
		if m.strideHolds(t, at, total, elapsed) {
			return t, total, elapsed, true
		}
	}
	return NativeStride{}, 0, 0, false
}
