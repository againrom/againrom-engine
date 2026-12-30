package sim

import (
	"encoding/binary"
	"fmt"
	"reflect"
	"slices"
)

// MissionMotion is the movement of one actor: of Actor the turn, the step, the
// walk, the pursuit, the post, the group speed, the command Group and the
// stance, and the claim his walk keeps.
type MissionMotion struct {
	Actor ActorContinuation
	Claim walkClaim
}

// restoreMovement gives e the movement of v: the one reader of an engine
// document and of the rows beside a mission's records.
func (e *Entity) restoreMovement(v ActorContinuation) {
	e.HasTarget, e.TargetX, e.TargetY, e.Stall = v.HasTarget, v.TargetX, v.TargetY, v.Stall
	e.Transit, e.TransitTotal, e.Stride = v.Transit, v.TransitTotal, v.Stride
	e.GroupSpeed, e.Facing, e.DesiredFacing = v.GroupSpeed, v.Facing, v.DesiredFacing
	e.TurnRemaining, e.TurnTotal = v.TurnRemaining, v.TurnTotal
	e.TurnState = TurnState{}
	if v.TurnState != nil {
		e.TurnState = *v.TurnState
	}
	// A supplement without the search keeps the one the mover gave.
	if v.Pursuit != nil {
		e.Pursuit = *v.Pursuit
	}
	e.Walk = WalkRefresh{}
	if v.Walk != nil {
		e.Walk = *v.Walk
	}
	e.PostX, e.PostY, e.CommandGroup = v.PostX, v.PostY, v.CommandGroup
}

func (v ActorContinuation) routeCells() (route []cell) {
	for _, p := range v.Route {
		route = append(route, cell{p[0], p[1]})
	}
	return route
}

func movementFault(e Entity) error {
	for _, fault := range [...]func(Entity) error{transitFault, strideFault, turnFault} {
		if err := fault(e); err != nil {
			return err
		}
	}
	return nil
}

// searchFault bounds the pursuit and the walk's counts of e.
func (w *World) searchFault(e Entity) error {
	_, endIn := cellIndexIn(w.bounds, e.Pursuit.EndX, e.Pursuit.EndY)
	_, aimIn := cellIndexIn(w.bounds, e.Pursuit.AimX, e.Pursuit.AimY)
	if p := e.Pursuit; p.Held && (!endIn || !aimIn || p.Victim == e.ID || indexOfEntity(w.entities, p.Victim) < 0) || !p.Held && p != (PursuitSearch{}) {
		return fmt.Errorf("sim: invalid pursuit search record")
	}
	if e.Walk != (WalkRefresh{}) && !e.HasTarget {
		return fmt.Errorf("sim: walk refresh state requires a walk")
	}
	return nil
}

// stance is state where it is one of the two an actor stands under, else 0.
func stance(state uint32) uint8 {
	if state == uint32(actorStateGuard) || state == uint32(actorStateAcquire) {
		return uint8(state)
	}
	return 0
}

// motionOf is the movement of e. The step behind a standing actor is left
// out: only a walk reads it.
func motionOf(e Entity, route []cell, claim walkClaim) MissionMotion {
	v := ActorContinuation{Entity: e.ID, HasTarget: e.HasTarget, TargetX: e.TargetX, TargetY: e.TargetY, Stall: e.Stall,
		GroupSpeed: e.GroupSpeed, Facing: e.Facing, DesiredFacing: e.DesiredFacing, TurnRemaining: e.TurnRemaining, TurnTotal: e.TurnTotal,
		PostX: e.PostX, PostY: e.PostY, CommandGroup: e.CommandGroup, ActorState: stance(uint32(e.ActorState))}
	if e.Transit != 0 || e.walking() {
		v.Transit, v.TransitTotal, v.Stride = e.Transit, e.TransitTotal, e.Stride
	}
	if e.TurnState != (TurnState{}) {
		v.TurnState = &e.TurnState
	}
	if e.Pursuit.Held {
		v.Pursuit = &e.Pursuit
	}
	if e.Walk != (WalkRefresh{}) {
		v.Walk = &e.Walk
	}
	for _, c := range route {
		v.Route = append(v.Route, [2]int32{c.x, c.y})
	}
	return MissionMotion{Actor: v, Claim: claim}
}

// MissionMotions are the movements of the living actors of w whose records,
// rows, give a LOAD another, or name another order than the stance. A walk
// always is among them: whether LOAD goes on with the recorded one depends on
// the order of the actor's Group. An actor who still moves by the record of a
// loaded save has none.
func (w *World) MissionMotions(rows []RecordedWalk) (out []MissionMotion) {
	for _, r := range rows {
		i := indexOfEntity(w.entities, r.Motion.Entity)
		if i < 0 || !w.entities[i].Alive() && !w.entities[i].HealthOnly() {
			continue
		}
		e := w.entities[i]
		if loaded := w.motionFor(e.ID); loaded != nil && loaded.Current {
			continue
		}
		if m := motionOf(e, w.routes[i], w.walkClaimOf(e.ID)); e.HasTarget || !reflect.DeepEqual(m, w.recordedMotion(e, r)) {
			out = append(out, m)
		}
	}
	return out
}

// recordedMotion is the movement ImportRecordedWalks gives actor e from r.
func (w *World) recordedMotion(e Entity, r RecordedWalk) MissionMotion {
	at, state := unpackCell(r.Motion.Position.Cell), stance(r.Order)
	post := unpackCell(binary.LittleEndian.Uint16(r.Command[:]))
	if post == (cell{}) && state == 0 {
		post = at
	}
	if stance(uint32(e.ActorState)) == 0 {
		state = 0
	}
	head := MoverHeadOf(r.Motion.Mover[:])
	e.X, e.Y = at.x, at.y
	e.restoreMovement(ActorContinuation{Facing: head.Facing, DesiredFacing: head.Facing, PostX: post.x, PostY: post.y})
	e.Pursuit = PursuitSearch{}
	var route []cell
	var claim walkClaim
	if w.resumeRecordedStep(&e, &r.Motion) {
		claim = readWalkClaim(&r.Motion.Mover)
		if !r.Collects {
			attacks := w.resumeRecordedPursuit(&e, &r)
			if (attacks || r.Command[8] == 1) && (r.MoveLatch == 0 || !e.ComputerMove(w)) {
				o := SavedActorOrder{Entity: e.ID}
				copy(o.Raw[:], r.Command[:])
				route, _ = w.continueRecordedRoute(&e, &r.Motion, &o)
			}
		}
	}
	e.resumeRecordedTurn(&r.Motion, r.Own)
	m := motionOf(e, route, claim)
	m.Actor.ActorState = state
	return m
}

// restoreMissionMotion gives an actor the movement m.
func (w *World) restoreMissionMotion(m MissionMotion) error {
	v, route := m.Actor, m.Actor.routeCells()
	i := indexOfEntity(w.entities, v.Entity)
	if i < 0 {
		return fmt.Errorf("sim: moving actor %d is absent", v.Entity)
	}
	if n := len(route); n != 0 && (!v.HasTarget || route[n-1] != cell{x: v.TargetX, y: v.TargetY}) {
		return fmt.Errorf("sim: the route of actor %d does not end at its goal", v.Entity)
	}
	for _, c := range append([]cell{{x: v.TargetX, y: v.TargetY}}, route...) {
		if _, ok := w.cellIndex(c.x, c.y); !ok {
			return fmt.Errorf("sim: the walk of actor %d leaves the map", v.Entity)
		}
	}
	e := &w.entities[i]
	e.Pursuit = PursuitSearch{}
	e.restoreMovement(v)
	if v.ActorState != 0 && stance(uint32(e.ActorState)) != 0 {
		e.ActorState = stance(uint32(v.ActorState))
	}
	w.routes[i] = route
	w.movers = slices.DeleteFunc(slices.Clone(w.movers), func(r moverRecord) bool { return r.Entity == e.ID })
	w.setWalkClaim(e.ID, m.Claim)
	if err := movementFault(*e); err != nil {
		return err
	}
	return w.searchFault(*e)
}
