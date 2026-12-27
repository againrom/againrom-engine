package sim

// standDown replaces pending intent and retains this engine's loaded cycle.
// Native old-victim retention is conditional on other active-field writers
// leaving it alone (AI-352, AI-354).
//
// The cycle keeps its victim, and the destination it waits behind is the
// member's own cell. That is the shape a writer of a pending order leaves
// behind a loaded cycle: the movement pass leaves the
// member standing, and the attack pass drops the victim and the destination
// when the cycle returns to ready, so no new cycle loads. The next evaluation
// takes what stands in reach again (AI-353).
//
// A member holding neither a victim nor a destination already holds 0, and
// nothing is written for it: clearing an order that is not there would still
// mark a loaded route continuation as superseded.
func (w *World) standDown(i int) {
	e := &w.entities[i]
	e.clearPendingAttack()
	if !e.HasAttackTarget && !e.HasTarget {
		return
	}
	if e.HasAttackTarget && e.AttackPhase != AttackReady {
		w.clearOrder(i)
		e.TargetX, e.TargetY, e.HasTarget = e.X, e.Y, true
		return
	}
	e.clearAttack()
	w.clearOrder(i)
}

// commandStandGround is the Stand Ground setter's write to each member beside
// the group order and the post: the pending order is 0, a pending turn is
// cancelled, and the member leaves the engage state a player's attack order
// gave it, so the group decision scores it again (AI-351, AI-352, AI-CMD-054).
func (w *World) commandStandGround(members []int) {
	for _, mi := range members {
		w.clearTurnUnlessCasting(mi)
		w.holdReplacesPendingRow(mi)
		w.standDown(mi)
		if e := &w.entities[mi]; e.ActorState == actorStateEngage {
			e.ActorState = actorStateGuard
		}
		w.syncSavedStandGround(mi)
	}
}

// memberHold sets the state and stop distance for a standing order.
// Retreat shares the reset of the pending order and the range byte.
type memberHold struct {
	state uint8
	stop  func(w *World, i int) uint8
}

var (
	// scriptStand is the script's Stand Ground: state 0xc, the member's
	// reach, the words at +0x38, +0x50 and +0x60 (AI-351, AI-370).
	scriptStand = memberHold{
		state: actorStateAcquire,
		stop:  func(w *World, i int) uint8 { return uint8(w.entities[i].Reach) },
	}
	// scriptDwell is Guard, a script's and a player's, and the second game's area defence:
	// order 0xb, the range byte, the words at +0x38, +0x50 and +0x60 (AI-831,
	// R2-ENGINE-2191).
	scriptDwell = memberHold{
		state: actorStateGuard,
		stop:  func(w *World, i int) uint8 { return uint8(w.attackRange(i)) },
	}
)

// latchGuardPost makes a guard's post the cell he stands on, or between two
// cells the one his step enters (AI-831, R2-ENGINE-2191).
func (w *World) latchGuardPost(i int) {
	w.latchPost(i)
	e := &w.entities[i]
	e.PostX, e.PostY = e.StepCell()
	if x, y, ok := w.LoadedStepEnd(e.ID); ok {
		e.PostX, e.PostY = int32(x), int32(y)
	}
	w.syncSavedPost(i)
}

// standScriptedMembers is a setter's stand for one group's members: it
// stands each where it is, ending a walk or pursuit and a patrol or escort, and
// keeps a loaded cycle as Hold does (AI-370). A fallen member's order alone
// takes the state: his own tick stores none in him (HERO-DYINGTICK-145).
func (w *World) standScriptedMembers(members []int, hold memberHold) {
	for _, mi := range members {
		w.holdReplacesPendingRow(mi)
		w.standDown(mi)
		e := &w.entities[mi]
		e.clearGroupSpeed()
		e.clearPatrol()
		w.clearEscort(mi)
		if e.Alive() {
			e.ActorState = hold.state
		}
		w.syncSavedHold(mi, hold)
		w.ensureSavedOrder(mi).State = uint32(hold.state)
		if hold.state == actorStateGuard {
			w.latchGuardPost(mi)
		}
	}
}

// syncSavedStandGround mirrors the Stand Ground setter's stores into the SAV
// order.
func (w *World) syncSavedStandGround(i int) {
	w.syncSavedHold(i, scriptStand)
}

// syncSavedHold mirrors a setter's stores into the SAV order: pending 0, the
// stop distance, the hold's zeroed words and mover +0x7c zero.
func (w *World) syncSavedHold(i int, hold memberHold) {
	o := w.ensureSavedOrder(i)
	o.FallenSlot, o.FallenTarget = 0, 0
	o.Raw[8], o.Raw[0x14], o.settled = 0, hold.stop(w, i), 0
	for _, at := range [...]int{0x38, 0x50, 0x60} {
		clear(o.Raw[at : at+4])
	}
	if m := w.motionFor(w.entities[i].ID); m != nil {
		clearPursuitVictim(&m.Mover)
	}
}

// holdReplacesPendingRow is the setter's pending order 0 for a row a running
// strike still holds back: a release, a pickup walk or its completion, or a
// queued manual cast that has not been installed. The strike keeps its body
// (AI-351, AI-352, AI-354, AI-371). An installed cast has written its own
// progress and action, which the setter does not touch, so it stays.
func (w *World) holdReplacesPendingRow(i int) {
	e := &w.entities[i]
	switch p := e.PendingOrder; {
	case p.Kind == PendingNone || p.Kind == PendingRelease || p.Kind == PendingPickup || p.Kind == PendingPickupComplete || p.Kind == PendingCollect:
		e.PendingOrder = PendingOrder{}
	case p.IsCastRow():
		if !p.RowAdmitted {
			e.PendingOrder = PendingOrder{}
		}
	}
}

// walkGoalHeldByEnemy reports whether player's unit i, ordered to walk to a
// cell, stands next to that cell while a living enemy holds it. Such a walk
// cannot finish, so the unit takes the stand a player gives by hand and strikes
// what is in reach.
func (w *World) walkGoalHeldByEnemy(i int) bool {
	e := &w.entities[i]
	if !w.HumanOwner(e.Owner) || !e.HasTarget || e.HasAttackTarget || e.PendingOrder.Kind != PendingNone {
		return false
	}
	if (cell{x: e.X, y: e.Y}).chebyshevTo(cell{x: e.TargetX, y: e.TargetY}) != 1 {
		return false
	}
	ground, air := w.cellLayerOccupants(e.TargetX, e.TargetY)
	for _, j := range append(ground, air...) {
		o := &w.entities[j]
		if j != i && o.Alive() && w.hostileTo(e, o) {
			return true
		}
	}
	return false
}

// keepsBlockedWalk reports whether player's unit i holds a plain walk that
// units close two or more cells short of its goal, in a game that keeps such
// a walk: the order stays and the unit strikes nobody (R2-ENGINE-7675).
func (w *World) keepsBlockedWalk(i int) bool {
	e := &w.entities[i]
	if !w.game.groupRoute.keepsBlockedWalk || !w.HumanOwner(e.Owner) || !e.HasTarget || e.HasAttackTarget ||
		e.PendingOrder.Kind != PendingNone ||
		cellOf(e).chebyshevTo(cell{x: e.TargetX, y: e.TargetY}) < 2 {
		return false
	}
	o, g := w.savedOrder(e.ID), w.savedGroupFor(e.ID)
	return o != nil && o.State == 1 && g != nil && g.AI[0x20] == orderMove
}
