package sim

import (
	"encoding/binary"
	"fmt"
	"math"

	"againrom/pkg/intmath"
	"againrom/pkg/rules"
)

// AttackPhase is where an attacker stands in its attack cycle: charging
// toward a blow, casting toward a release, relaxing after either, or between
// all three and ready to begin.
//
// AttackReady is the ZERO VALUE deliberately, so an entity built without naming
// a phase is an entity that has not begun, and every world assembled before this
// field existed keeps the state it had.
//
// The six values are OURS. The thing being reconstructed numbers its own
// sub-phases 0, 5 and 7, and copying those numbers here would suggest a
// correspondence the rest of this record does not have — nothing else in an
// Entity is at the offset or the width its counterpart holds. What is
// reproduced is the SHAPE: a countdown, and a blow or a release reachable only
// from the charging or the casting one, at a count of exactly zero.
//
// AttackCasting IS NOT A FIFTH SUB-PHASE OF ANYTHING RECONSTRUCTED — it is
// this package's own second charging arm, for a wind-up that ends in a
// release rather than a blow.
//
// A byte outside the six is refused by the constructor and by the decoder
// alike, never folded onto one of them, which is the trade the routing mode and
// the movement domain already make: two values that behaved alike would map two
// byte forms onto one world.
type AttackPhase uint8

const (
	// AttackReady is an attacker that owes nothing and will load its charge at
	// its next turn. A fresh ready order loads immediately; the second boundary
	// reaches ready and returns, preserving the decoded two-turn seam.
	AttackReady AttackPhase = 0
	// AttackCharging is an attacker counting down to a blow. The blow is
	// resolved on the turn the count reaches zero and on no other.
	AttackCharging AttackPhase = 1
	// AttackRelaxing is an attacker counting down out of a blow or a release
	// it has already struck. Nothing is resolved when this count reaches zero:
	// the attacker enters the first scheduler boundary.
	AttackRelaxing AttackPhase = 2
	// AttackCasting is an attacker counting down to a RELEASE rather than a
	// blow: loaded exactly where AttackCharging is loaded, on the same charge
	// (chargeTicks) and bound by the same cycle rule (attackFault) — the only
	// difference is what advanceAttack does at a count of zero, which is
	// releaseWeaponSpell (spell.go) rather than resolveBlow.
	AttackCasting AttackPhase = 3
	// AttackBoundaryOne and AttackBoundaryTwo are the two actor turns between
	// completed recovery and the next retained-order wind-up.
	AttackBoundaryOne AttackPhase = 4
	AttackBoundaryTwo AttackPhase = 5
)

// defined reports whether p is one of the six phases this build knows. It is
// the single place that says which bytes are phases, so a construction and a
// decode cannot come to differ on it.
func (p AttackPhase) defined() bool {
	return p >= AttackReady && p <= AttackBoundaryTwo
}

// relaxJitter is the inclusive top of the draw added to recovery. The complete
// physical interval also carries ranged flight, the Humanoid penalty and two
// scheduler turns; weapon-diverted magic omits only ranged flight.
const relaxJitter = 3

// hitRollSpan and hitRollFloor are the to-hit roll's inclusive range, [-100,
// 100], as a span the draw covers and the value it is offset by. The two are
// written separately because the draw is over a count of outcomes and the offset
// is over their values, and folding them into one number would hide that the
// span is 201 wide and not 200.
const (
	hitRollSpan  = 200
	hitRollFloor = -100
)

// autoHitRoll is the roll at or above which a blow lands whatever the defence
// is. Its counterpart at the bottom of the range does NOT exist: the arm that
// would be an automatic miss assigns zero to a value already zero and changes
// nothing, so there is one band here and not two.
const autoHitRoll = 90

// clearAttack drops e's attack order and the cycle that only means something
// while it holds one.
//
// The three go together at every site rather than one at a time, because "an
// entity holding no victim holds a ready phase and a zero count" is then true by
// construction. It is not tidiness: both a phase and a count on an entity with
// no victim are states the byte form REFUSES, so a site that forgot one would
// build a world this package can marshal and then not read back.
func (e *Entity) clearAttack() {
	e.PendingOrder = PendingOrder{}
	e.clearPendingAttack()
	e.clearActiveAttack()
}

func (e *Entity) clearActiveAttack() {
	if e.clearingPath() {
		e.ClearPath = 0
	}
	if e.HasAttackTarget {
		e.clearTurn()
	}
	e.AttackTarget, e.HasAttackTarget = 0, false
	e.AttackTargetKind = AttackTargetUnit
	e.AcquirePursuit = false
	e.PursuitIdle = false
	e.Pursuit = PursuitSearch{}
	e.AttackPhase, e.AttackCountdown = AttackReady, 0
	e.clearHeldCast()
	e.FlightRun = FlightRun{}
}

// clearAttackBetweenCycles is what a writer of a pending order does to e's
// attack order: it replaces the order at once between cycles and leaves a
// loaded cycle with its victim. The original's setters and state arms write
// pending-order fields and no progress, and its order machine consumes nonzero
// attack progress before any pending order, so the new order runs once the
// cycle has ended (AI-ORDER-039, AI-RETREAT-272, HERO-CADENCE-112). A writer
// that stores a destination or a structure use beside the cycle is held by the
// movement pass and dropped by the attack pass when the cycle returns to ready
// (step.go). A writer of a state alone leaves the retained
// order for the arm of that state to decide on its next pass.
func (e *Entity) clearAttackBetweenCycles() {
	e.PendingOrder = PendingOrder{}
	e.clearPendingAttack()
	if e.AttackPhase == AttackReady {
		e.clearAttack()
	}
}

// retainCycleForState is clearAttackBetweenCycles for a writer that stores a
// state and no destination: a member holding a loaded cycle keeps its victim,
// and its own cell waits beside the cycle as the order that follows it. The
// original's setter stores pending order 0 and no progress, so once the cycle
// ends nothing loads another until the state's arm decides on a later pass
// (AI-CMD-054, AI-PATROL-018, AI-ORDER-039, HERO-CADENCE-112). Here the attack
// pass drops the retained victim when the cycle returns to ready, so no second
// cycle loads in the ticks before that pass.
func (w *World) retainCycleForState(i int) {
	e := &w.entities[i]
	e.clearAttackBetweenCycles()
	if e.HasAttackTarget && e.AttackPhase != AttackReady && !e.HasTarget && e.Transit == 0 && !w.usingStructure(e.ID) {
		e.TargetX, e.TargetY, e.HasTarget = e.X, e.Y, true
	}
}

// clearKillCredit is the null pointer shape a credit naming nothing takes, and
// it is clearAttack's counterpart: the two fields that make a reference, and
// only those.
//
// THE SPELL BYTE IS NOT TOUCHED, because the original's own clear arms erase
// the source pointer alone (the constructor's normalisation, world.go, states
// the same thing where it was the only caller).
//
// It exists so that the three places holding this meaning — the
// constructor, remove, and the decoder's refusal — cannot drift. They
// already had: remove carried the attack half of the pair and not this one,
// and a save taken after a credited killer's body decayed away was refused
// on load (owner).
func (e *Entity) clearKillCredit() {
	e.KillCreditSource, e.HasKillCredit = 0, false
}

// chargeZeroTicks is how long a charge byte of zero lasts in both games: the
// counter wraps, so a byte of zero runs 256 updates (AI-982, R2-ENGINE-1763).
const chargeZeroTicks int64 = 256

// chargeTicks is how long e's charge lasts: its own number, 256 for a zero,
// and ONE for a number below zero, which the byte form refuses.
func (w *World) chargeTicks(e Entity) int64 {
	return chargeCeiling(e)
}

// windUpTicks is the count a physical swing loads: the low byte of the charge
// plus the flight term, which waits 256 steps at 0 (AI-1540, R2-ENGINE-2918).
func (w *World) windUpTicks(e Entity, flight int64) int64 {
	if n := (w.chargeTicks(e) + flight) & 0xff; n != 0 {
		return n
	}
	return chargeZeroTicks
}

// chargeCeiling is the longest charge e can load: its own number, 256 for
// zero, and ONE below zero. attackFault bounds a stored countdown by it,
// since a decoded entity carries no game.
func chargeCeiling(e Entity) int64 {
	switch {
	case e.AttackCharge == 0:
		return chargeZeroTicks
	case e.AttackCharge < 0:
		return 1
	}
	return int64(e.AttackCharge)
}

// relaxTicks is how long e's relax lasts before the jitter is added: its own
// number, and zero where that number is negative. A relax of zero is an ordinary
// value — the blow's cost is then the charge and the jitter alone — so this floor
// is at zero where the charge's is at one.
func relaxTicks(e Entity) int64 {
	if e.AttackRelax < 0 {
		return 0
	}
	return int64(e.AttackRelax)
}

// rangedExtra is the weapon-flight term. It is part of a physical wind-up
// whenever the current strike distance exceeds one cell.
func (w *World) rangedExtra(a, t Entity) int64 {
	return rangedExtraDistance(strikeDistanceFrom(flightReachSource, w, a, t))
}

func rangedExtraDistance(distance int32) int64 {
	d := int64(distance)
	if d <= 1 {
		return 0
	}
	return (d*256 + 128) / 200
}

// maxRangedExtra is the longest flight term a countdown can carry: the strike
// distance may exceed the admitted edge distance by one (R2-ENGINE-1106), so
// Reach does not bound it, the range byte's top does. A cast has none.
func maxRangedExtra(p AttackPhase) int64 {
	if p == AttackCasting {
		return 0
	}
	return rangedExtraDistance(255 + 1)
}

// humanoidPenalty is the equipped-Humanoid recovery addend. Go integer
// division, like the original's signed IDIV, truncates toward zero.
func (w *World) humanoidPenalty(i int) int64 {
	e := w.entities[i]
	if !e.Humanoid || w.equipment[i][slotWeapon].Empty() {
		return 0
	}
	v := (int64(w.weightByCode(w.equipment[i][slotWeapon])) + 5*(30-int64(e.Reaction))) / 12
	if v < 0 {
		return 0
	}
	if v > 12 {
		return 12
	}
	return v
}

// attackFault names what is wrong with e's attack cycle, or nil when the cycle
// is one a tick can produce.
//
// The refused shapes are states this package cannot write: a phase
// this build does not define; a negative count owed, since the count is only ever
// loaded from a non-negative number and only ever falls to zero; and a count
// above what its own phase could have loaded, which is the argument transitFault
// already makes about a crossing — a charging OR a casting count is written
// strictly below the charge (0139 D-4: the two are loaded from the same number
// and bounded alike, so one arm answers for both), and a relaxing one at most
// the relax plus the jitter's own top.
//
// The bounds are taken in int64 because the relax and the jitter are added
// together, and the seven numbers are carried whole: an int32 sum would wrap at
// the top of the range and admit exactly the counts this refuses.
//
// The other shapes the contract names are NOT here, and the division is
// transitFault's. A phase, a count or a victim id on an entity holding no order,
// an order on a unit that is not alive, an order on itself and an order naming a
// unit the world does not hold are all the constructor's to NORMALISE and the
// decoder's to REFUSE — so the constructor cannot produce what the decoder will
// not read back. What is left here is what both sides refuse alike, and it is
// one function so the two cannot come to differ on it.
func attackFault(e Entity) error {
	switch {
	case e.AcquirePursuit && (!e.HasAttackTarget || e.AttackTargetKind != AttackTargetUnit):
		return fmt.Errorf("acquisition pursuit requires a unit victim")
	case e.PursuitIdle && (!e.HasAttackTarget || e.AttackTargetKind != AttackTargetUnit || e.AcquirePursuit):
		return fmt.Errorf("idle pursuit requires a unit victim and no acquisition")
	case e.AttackTargetKind > AttackTargetStructure:
		return fmt.Errorf("attack target kind %d is not defined", e.AttackTargetKind)
	case !e.AttackPhase.defined():
		return fmt.Errorf("attack phase is %d, which is not defined", uint8(e.AttackPhase))
	case e.AttackCountdown < 0:
		return fmt.Errorf("attack countdown is %d, which no tick can leave", e.AttackCountdown)
	case (e.AttackPhase == AttackCharging || e.AttackPhase == AttackCasting) &&
		int64(e.AttackCountdown) > chargeCeiling(e)+maxRangedExtra(e.AttackPhase):
		return fmt.Errorf("%d tick(s) owed on a charge of %d plus its ranged bound, which no tick can leave",
			e.AttackCountdown, chargeCeiling(e))
	// A recovery byte of 0 owes wrappedRecovery and counts down from it
	// (R2-ENGINE-3040).
	case e.AttackPhase == AttackRelaxing && int64(e.AttackCountdown) > relaxTicks(e)+relaxJitter+12 &&
		e.AttackCountdown > wrappedRecovery:
		return fmt.Errorf("%d tick(s) owed on a relax of %d, whose longest is %d",
			e.AttackCountdown, relaxTicks(e), relaxTicks(e)+relaxJitter+12)
	case (e.AttackPhase == AttackBoundaryOne || e.AttackPhase == AttackBoundaryTwo) && e.AttackCountdown != 0:
		return fmt.Errorf("attack boundary phase %d owes %d tick(s), want zero", e.AttackPhase, e.AttackCountdown)
	}
	return nil
}

// approach dispatches progress-zero pursuit: engage approaches, acquisition
// turns in place. A loaded cycle retains its facing and victim (AI-672).
func (w *World) approach(s *routeScratch, i int) int {
	if w.suppressAcquisition(i) {
		return -1
	}
	if w.entities[i].AttackTargetKind == AttackTargetStructure {
		w.approachStructure(s, i)
		return -1
	}
	ti := indexOfEntity(w.entities, w.entities[i].AttackTarget)
	if ti < 0 || !w.entities[i].swingBegun() && w.invisibleToActor(i, ti) {
		w.entities[i].clearActiveAttack()
		w.restAt(s, i)
		return -1
	}
	if w.entities[i].PursuitIdle || w.strikeWithheld(i) && !w.armsDamage(w.entities[i]) {
		return -1
	}
	latched := w.entities[i].AttackPhase != AttackReady
	// An armed approach closes to closedOn's own distance (MAGIC-239).
	if w.closedOn(i, ti) && !w.orderStateAt(i).approaching() {
		if !latched && !w.game.orders.turnsAtSwing {
			w.turnToActor(i, ti)
		}
		w.restAt(s, i)
		return -1
	}
	if latched {
		return -1
	}
	if w.entities[i].AcquirePursuit {
		w.turnToActor(i, ti)
		w.restAt(s, i)
		return -1
	}
	return ti
}

// pursuitRefused reports whether a route from attacker i to its unit victim is
// refused under the bodies standing now: one search over the whole map that
// may settle for the cell nearest the victim, refused when it finds nothing or
// when the cell it settles on is still out of the attacker's reach. A jam that
// a route round it outlasts, or that has cleared, is not a refusal. Only an
// attacker that could idle is searched.
func (w *World) pursuitRefused(s *routeScratch, i int) bool {
	e := w.entities[i]
	if !e.HasAttackTarget || e.AttackTargetKind != AttackTargetUnit || e.AcquirePursuit || e.AttackPhase != AttackReady {
		return false
	}
	ti := indexOfEntity(w.entities, e.AttackTarget)
	if ti < 0 {
		return false
	}
	t := w.entities[ti]
	route, ok := w.searchRoute(s, i, unitRelation, noWindow, w.farBudgetFor(i), settleOrdered, t.X, t.Y)
	if !ok {
		return true
	}
	if len(route) > 0 {
		end := route[len(route)-1]
		e.X, e.Y = end.x, end.y
	}
	return !inReach(e, t)
}

// edgeInReach reports whether body t is within actor a's reach by the edge gap
// of the two at their current positions, the measure of the approach stop, the
// caster's stand test and the weapon cast (AI-PURSUE-040, AI-1539,
// R2-ENGINE-5462).
func (w *World) edgeInReach(a, t Entity) bool { return w.targetEdgeDistance(a, t) <= a.Reach }

// attackerRefusable reports whether actor i holds the pursuit a refused route
// can end: an order on a unit victim between attack cycles that is not itself
// an acquisition turn.
func (w *World) attackerRefusable(i int) bool {
	e := w.entities[i]
	return e.HasAttackTarget && e.AttackTargetKind == AttackTargetUnit && !e.AcquirePursuit && e.AttackPhase == AttackReady
}

// answerRefusedPursuit sends a between-cycle unit pursuit to the shared
// re-pick answer. Other failures retain their walk-state dispatch.
// AI-ROUTE-045, AI-327, R2-ENGINE-1019.
func (w *World) answerRefusedPursuit(i int, by routeSearch) {
	// The tail stores pending kind 0 before it reacquires (AI-1163,
	// MAGIC-239). A player's cast keeps its order state; a cast the engage
	// drew ends, and the next pass draws again.
	if w.refuseCastApproach(i) {
		return
	}
	w.dropCastApproach(i)
	if !w.attackerRefusable(i) {
		w.answerRefusedWalk(i, by)
		return
	}
	w.answerRefusedRoute(i, refusedPursuit)
}

// routeSearch names the search that refused a route. The far search is the
// original's static search, and the stalled near search its near search
// (AI-658, AI-659). A static refusal carries the step claim the walker held
// as the search ran, which the stand-down's member reset reads (AI-1112).
type routeSearch struct {
	static bool
	step   stepClaim
}

var (
	searchNear   = routeSearch{}
	searchStatic = routeSearch{static: true}
)

// holding is search r with the walker's step claim.
func (r routeSearch) holding(step stepClaim) routeSearch {
	r.step = step
	return r
}

// answerRefusedWalk dispatches a no-victim route failure through the shared
// walk-state answer. AI-649, AI-365, R2-ENGINE-1108.
func (w *World) answerRefusedWalk(i int, by routeSearch) {
	e := &w.entities[i]
	if e.HasAttackTarget || e.OffMap {
		return
	}
	if by.static {
		w.claimRoute(i, cellOf(e))
	}
	if e.PendingOrder.Kind != PendingPickup {
		switch w.refusedWalkArm(i) {
		case walkArmStandDown:
			w.stopWalkOrder(i, false)
			w.releaseWalkClaim(i, by.step)
			return
		case walkArmNone:
			return
		case walkArmPatrol:
			w.patrolRefusedTail(i)
			return
		}
	}
	if e.ActorState == actorStateRetreat && e.PendingOrder.Kind == PendingNone {
		w.ensureRetreatContinuation(i)
		e.Retreat.Failure = true
		w.retreatFailureTail(i)
		return
	}
	w.answerRefusedRoute(i, refusedWalk)
}

// walkArm is the executor tail's arm for a refused walk with no victim.
type walkArm uint8

const (
	walkArmNone walkArm = iota
	walkArmStandDown
	walkArmPick
	walkArmPatrol
)

// refusedWalkArm is the arm of actor i's refused walk; an order waiting behind
// it answers for itself.
func (w *World) refusedWalkArm(i int) walkArm {
	if w.entities[i].PendingOrder.Kind != PendingNone {
		return walkArmNone
	}
	return w.refusedRouteArm(i)
}

// refusedRouteArm reads the command state the executor tail reads for a route
// that came back empty: 1 stands down, 0xa turns the patrol, 0x18 stores the
// second game's primary byte alone, which nothing here reads, and any other
// state picks again, the Retreat state 0x16 too (AI-ROUTE-045, AI-649,
// AI-929, R2-ENGINE-872, R2-ENGINE-2530).
func (w *World) refusedRouteArm(i int) walkArm {
	e := w.entities[i]
	state := uint32(e.ActorState)
	if o := w.savedOrder(e.ID); o != nil && state != uint32(actorStateRetreat) && state != uint32(actorStatePatrol) {
		state = o.State
	}
	switch state {
	case uint32(actorStateRetreat):
		return walkArmPick
	case uint32(actorStatePatrol):
		return walkArmPatrol
	case 0x18:
		return walkArmNone
	}
	if state == 1 || w.walksAtStateOne(i) {
		return walkArmStandDown
	}
	return walkArmPick
}

// walksAtStateOne reports whether actor i walks at command state 1: an order
// loaded at state 1, or a member of a Move or Swarm 2 Group, which the setter
// puts at state 1 (AI-648), that no refusal has stood down since.
func (w *World) walksAtStateOne(i int) bool {
	o := w.savedOrder(w.entities[i].ID)
	if o != nil && o.State == 1 {
		return true
	}
	if o != nil && w.savedGroups.stoodDownWalk(o) {
		return false
	}
	g := w.savedGroupFor(w.entities[i].ID)
	return g != nil && (g.AI[0x20] == orderMove || g.AI[0x20] == orderSwarm2)
}

// stopWalkOrder ends a walk in the standing order at the unit's own cell, its
// post, and optionally latches it (AI-MOVE-023, AI-658, R2-ENGINE-5463).
func (w *World) stopWalkOrder(i int, latch bool) {
	e := &w.entities[i]
	if latch {
		w.clearOrder(i)
	}
	o := w.ensureSavedOrder(i)
	e.ActorState = actorStateAcquire
	w.latchPost(i)
	o.State = uint32(actorStateAcquire)
	binary.LittleEndian.PutUint16(o.Raw[:], uint16(e.X)|uint16(e.Y)<<8)
	o.Raw[8] = 0
	o.Raw[0x14] = uint8(e.Reach)
	binary.LittleEndian.PutUint32(o.Raw[0x50:], 0)
	binary.LittleEndian.PutUint32(o.Raw[0x60:], 0)
	if latch {
		binary.LittleEndian.PutUint32(o.Raw[0x50:], 1)
	}
	o.stoodDown = true
}

// closedOn reports whether attacker i has walked close enough to victim ti
// to stop and act: approach's own stop test and no other caller's.
//
// An armed attack spell is closed on the same reach test its release's
// target choice uses, withinCastReach at reachChoice, against attackRange:
// the mage walks until the target is within the spell's cast reach, not
// until the nearest body cell is at the edge distance. A carried
// weapon spell and a striker are closed on at withinAttackRange, the
// distance the attack is admitted at, seen or not (R2-ENGINE-1136,
// R2-ENGINE-1139). The mage also asks the sight his choice asks: he walks on
// to a victim he picked himself until his side sees it (DIV-7279).
func (w *World) closedOn(i, ti int) bool {
	a, t := w.entities[i], w.entities[ti]
	if _, ok := w.attackSpell(a); ok {
		var sight autoChoiceSight
		return w.withinCastReach(&a, &t, w.attackRange(i), reachChoice) && w.autoChoiceSees(i, ti, &sight)
	}
	return w.withinAttackRange(i, ti)
}

// restsOnCell reports whether a saved order's actor may park on its cell.
func (w *World) restsOnCell(e Entity) bool {
	return !w.game.orders.parksAtRest || e.Transit == 0 && !w.motionActive(e.ID)
}

// withinAttackRange is the attack admission of a blow and of a spell weapon:
// the edge distance of the two bodies at their current positions is at most
// the attack range (R2-ENGINE-1106, R2-ENGINE-397). A spell weapon's cast
// begins at the strike's phase 5 (R2-ENGINE-543); its release asks no distance.
func (w *World) withinAttackRange(i, ti int) bool {
	return int64(w.targetEdgeDistance(w.entities[i], w.entities[ti])) <= w.attackRange(i)
}

// walkTo gives entity i a destination and takes it out of its layer's plane if
// gaining one is what took it out.
//
// It is restAt's inverse for a mover the plane counts only at rest.
func (w *World) walkTo(s *routeScratch, i int, x, y int32) {
	before := counted(&w.entities[i])
	w.cancelTurnForTargetChange(i, x, y)
	e := &w.entities[i]
	e.TargetX, e.TargetY, e.HasTarget = x, y, true
	if !before || counted(&w.entities[i]) {
		return
	}
	s.syncBody(w, i)
}

// minHP is the least health an entity can carry, and the floor a blow's
// subtraction saturates at.
//
// Health is otherwise NEVER clamped — how far below zero a unit has gone is a
// fact that survives — and this is not a clamp on the life state but on the
// representation: the seven numbers are carried whole, so a damage base near the
// top of the range on a unit near the bottom of it is a subtraction int32 cannot
// hold, and wrapping it would turn a killing blow into a resurrection.
const minHP int32 = -2147483648

// swingBegun: until its recovery ends it asks no sight (R2-ENGINE-5800).
func (e *Entity) swingBegun() bool {
	return e.AttackPhase == AttackCharging || e.AttackPhase == AttackCasting || e.AttackPhase == AttackRelaxing
}

// advanceAttack advances one attack cycle, with at most one blow or release.
// Ready loads the wind-up; its first tick is paid at the next update. At zero,
// a blow rechecks weaponSpell and releases an eligible staff spell immediately
// (HERO-196, R2-ENGINE-1262), keeping the distance term already paid (HERO-197).
// The weapon worn then decides: a staff put on meanwhile casts its spell, none
// leaves a blow (ANIM-789). Recovery then crosses both scheduler boundaries.
func (w *World) advanceAttack(i int, obs *castObs) {
	e := &w.entities[i]

	// A victim absent from the entity list or, between two swings, taken off the
	// map or invisible to this actor drops the order. A begun strike at a victim
	// the script took off the map or at a Building that fell runs to its blow and
	// through its recovery (AI-464, R2-ENGINE-6175, HERO-198). One past -10 does
	// not drop it (standDownFromBodies).
	structure := e.AttackTargetKind == AttackTargetStructure
	ti := -1
	var position Entity
	var closed bool
	var flight int64
	var victimOwner uint32
	valid := false
	if structure {
		if s, ok := w.struckStructure(*e); ok {
			position, closed, valid = structurePosition(s), InStructureReach(*e, s), true
			victimOwner = s.Owner
			flight = rangedExtraDistance(structureStrikeDistance(*e, s))
		}
	} else {
		ti = indexOfEntity(w.entities, e.AttackTarget)
		if w.weaponTurn != nil && ti >= 0 && e.atLoadTurn() && !e.HasPendingAttackTarget {
			standing := !e.HasTarget && e.Transit == 0 && !e.Turning() && !w.motionActive(e.ID)
			if e.PursuitIdle || standing && w.closedOn(i, ti) || w.targetVetoed(i, ti) {
				if w.weaponForAttack(i, ti, true) {
					return
				}
				if e = &w.entities[i]; w.removedNow(e.ID) || w.scripted.felled > 0 && !e.Alive() {
					return
				}
			}
		}
		if ti >= 0 && (!w.entities[ti].OffMap || e.swingBegun()) && (e.swingBegun() || !w.invisibleToActor(i, ti) && !w.targetVetoed(i, ti)) {
			position, closed, valid = w.entities[ti], w.closedOn(i, ti), true
			victimOwner = position.Owner
			flight = w.rangedExtra(*e, position)
		}
	}
	if victimOwner == 0 {
		// The swing start leaves at an ownerless victim before it adds the
		// distance term (MAGIC-842, R2-ENGINE-2919).
		flight = 0
	}
	if !valid {
		e.clearActiveAttack()
		if structure {
			// Transit skips approach, so that pass cannot clear its destination.
			// Drop this attack's pursuit too; clearOrder leaves the crossing's
			// already-committed position and remaining transit payment intact.
			w.clearOrder(i)
		}
		return
	}
	if !structure && !w.entities[ti].OffMap && (e.AttackPhase == AttackReady || e.AttackPhase == AttackBoundaryTwo || e.AttackPhase == AttackCasting) {
		if rule, casting := w.weaponSpell(*e); casting && w.unsafeUnorderedArea(i, ti, rule) {
			e.AttackPhase, e.AttackCountdown = AttackReady, 0
			if target, safe := w.autoCastTargetWithin(i, rule, int64(e.Reach), e.WeaponSpellLevel); safe {
				if e.HasPendingAttackTarget && e.PendingAttackTargetKind == AttackTargetUnit && e.PendingAttackTarget == target {
					e.clearPendingAttack()
				}
				e.AttackTarget = target
			} else if obs != nil && closed && e.Transit == 0 && !w.motionActive(e.ID) {
				obs.recordAreaWait(e.ID)
			}
			return
		}
	}

	// HERO-CROSSHOLD-146: action state 1 is "moving", and a tick spent there
	// cancels the attack cycle's own phase back to AttackReady rather than
	// freezing whatever phase was loaded — the shared state-1 dispatch
	// unconditionally stores the sub-phase to its ready value on the way in,
	// before ever reaching a blow, a release or a boundary turn. A crossing
	// tick is that state (e.Transit != 0 live, w.motionActive for one resumed
	// from a SAV), and so is a SAV's centred idle turn not yet executed
	// (savedTurnQueued, folded into w.motionActive). The countdown is left
	// exactly as it stood: the next charge overwrites it before anything
	// reads it back.
	//
	// A live turn is NOT on this list. approach turns an attacker only at
	// AttackReady, where the facing test is the act-state's own entry
	// (AI-FACE-066), so a turn withholds the charge load below and never
	// cancels a cycle already latched (AI-ORDER-039, HERO-CADENCE-112).
	if e.Transit != 0 || w.motionActive(e.ID) {
		e.AttackPhase = AttackReady
		return
	}

	if e.AttackPhase != AttackReady {
		w.countStrikePass(e.ID)
	}
	// Only progress zero runs the facing gate; the loaded cycle keeps its pair.
	if e.AttackPhase == AttackBoundaryOne {
		e.AttackPhase = AttackBoundaryTwo
		return
	}
	if e.AttackPhase == AttackBoundaryTwo {
		// The second boundary turn is also the turn the next wind-up loads on,
		// so the cycle period stays charge + relax + jitter + 2 updates. A move
		// or a use held behind the cycle ends it here instead.
		e.AttackPhase = AttackReady
		if e.HasTarget || w.usingStructure(e.ID) || e.PendingOrder.Kind != PendingNone {
			return
		}
		if _, stands := w.attackStructure(*e); structure && !stands {
			e.clearActiveAttack()
			w.clearOrder(i)
			return
		}
	}
	if e.AttackPhase == AttackReady {
		if w.suppressAcquisition(i) {
			return
		}
		if e.HasTarget || !closed || e.Turning() || e.PursuitIdle || w.strikeWithheld(i) {
			return
		}
		if structure {
			if s, ok := w.attackStructure(*e); ok && w.turnToStructure(i, s) {
				return
			}
		} else {
			aligned := e.Facing == w.headingBetween(*e, position)
			if w.turnToActor(i, ti) || w.game.orders.turnsAtSwing && !aligned {
				return
			}
		}
		e.clearHeldCast()
		weaponRule, weaponSpellEligible := w.weaponSpell(*e)
		e.startAction(w.tick, w.swingStampRun(*e, weaponSpellEligible))
		if e.Owner != 0 && victimOwner != 0 {
			// The swing start at an owned unit or structure ends the
			// attacker's invisibility on the next update, before the blow and
			// its reach test (AI-998, MAGIC-842, R2-ENGINE-2211,
			// R2-ENGINE-3769).
			w.endHidingNextUpdate(e.ID)
		}
		w.noteStruck(e.ID, StruckVictim{Target: e.AttackTarget, Kind: e.AttackTargetKind})
		if weaponSpellEligible {
			e.AttackPhase = AttackCasting
			w.holdSpell(e.ID, 0)
			e.AttackCountdown = int32(w.chargeTicks(*e))
			obs.recordCastStart(CastStart{Caster: e.ID, Spell: weaponRule.ID})
		} else {
			e.AttackPhase = AttackCharging
			e.AttackCountdown = int32(w.windUpTicks(*e, flight))
		}
		w.beginStrikePasses(e.ID)
		if weaponSpellEligible && !structure && laidAtInstall(weaponRule) {
			w.releaseWeaponSpell(i, ti, weaponRule, obs)
		} else if !weaponSpellEligible && !structure && w.rules.Listens(rules.AttackStarted) {
			w.tellFact(rules.AttackStarted, i, ti, blowResult{}, killAward{})
		}
		// The load turn pays no decrement; the first one comes with the next
		// update (AI-982, R2-ENGINE-2193).
		return
	}
	if e.AttackCountdown > 0 {
		e.AttackCountdown--
	}
	if e.AttackCountdown > 0 {
		return
	}

	if e.AttackPhase != AttackCharging && e.AttackPhase != AttackCasting {
		if e.AttackPhase == AttackRelaxing {
			e.AttackPhase = AttackBoundaryOne
		} else {
			e.AttackPhase = AttackReady
		}
		return
	}

	rule, casting := w.weaponSpell(*e)
	attackerID := w.entities[i].ID
	switch {
	case casting && structure:
		w.releaseStructureSpell(i, rule, obs)
	case casting && laidAtInstall(rule) && e.HeldCastSpell != rule.ID:
	case casting:
		w.releaseWeaponSpell(i, ti, rule, obs)
	case structure:
		w.resolveStructureBlow(i)
	default:
		w.resolveBlow(i, ti, obs)
	}
	i = indexOfEntity(w.entities, attackerID)
	if i < 0 {
		return
	}
	e = &w.entities[i]
	e.clearHeldCast()
	// An attack the release itself ended consumes no recovery jitter.
	if !e.HasAttackTarget {
		return
	}
	// The relax and the jitter are added in int64 and narrowed once, because the
	// relax is carried whole: an int32 sum would wrap at the top of the range
	// into a negative count the byte form refuses.
	source := originBlow
	if casting {
		source = originStaff
	}
	recovery := int32(w.castRecoveryTicks(i, source, rule))
	// A weapon-area application may include its source. clearFelled has already
	// removed the action at the damage site; the unconditional recovery draw is
	// still consumed, but no phase or countdown is restored on a dead actor.
	if !e.Alive() {
		w.clearFelled(i)
		return
	}
	e.AttackPhase = AttackRelaxing
	e.AttackCountdown = recovery
	if e.AttackCountdown == 0 {
		e.AttackPhase = AttackBoundaryOne
	}
}

// beginStrikePasses is the install of a strike: its order's byte +0x15, the
// passes since, starts at 0 (AI-1512).
func (w *World) beginStrikePasses(id EntityID) {
	if o := w.savedOrder(id); o != nil {
		o.Raw[0x15] = 0
	}
}

// countStrikePass adds one pass of a loaded strike to its order's byte +0x15,
// which wraps (AI-1512).
func (w *World) countStrikePass(id EntityID) {
	if o := w.savedOrder(id); o != nil {
		o.Raw[0x15]++
	}
}

// resolveBlow is the ONE routine that resolves a hit, and it has one call site.
//
// In order, and the order is the contract:
//
//  1. the blow is REFUSED BEFORE ANYTHING IS DRAWN when the victim is out of
//     reach or has no health system. Both are tests on state the caller already
//     holds, so putting them here costs nothing and keeps the draw count a
//     function of the two units' cells and health;
//  2. the damage is base + U[0, spread], or under Bless or Curse its top or
//     base (blowValue);
//  3. the roll is U[-100, 100], and the physical pair LANDS when the attacker
//     always hits, when to-hit plus the roll beats the victim's defence, or when
//     the roll alone is at or above the auto-hit band. There is no band at the
//     other end: the arm that would be one assigns zero to a value already zero;
//  4. a miss contributes no primary damage. The second physical component
//     proceeds independently; the third retains its hit-or-empty-primary gate;
//  5. an ordinary landed blow is reduced by the victim's ABSORPTION, flat;
//     an always-hit blow skips that reduction, and either arm floors the
//     physical component at zero;
//  6. XPSlot 1..5 selects the victim's Blade..Shooting resistance byte. The
//     component is multiplied by (100-resistance)/100 with the published
//     +0.75 truncation; slot 0 reads the byte at +0xce itself, byte 16 of the
//     defence block, and zero there takes nothing off. A negative
//     result remains in the total (HERO-CLAMP-030);
//  7. a present second physical pair draws and is reduced by signed Water
//     protection, then clamped at zero. One secondary triple admitted by step 4 draws its
//     spread, selects one Fire-through-Astral protection and adds the reduced
//     component only on a hit by to-hit plus the roll or an empty pair
//     (R2-ENGINE-1148);
//  8. and what is left, if it is positive, is asked of the scripts (dealt),
//     comes off the victim's health, pays the attacker experience and fires
//     the fighter's weapon-spell rider (R3-B3, MAGIC-ITEM-007).
//
// THE DRAWS ARE ONE ORDER IN BOTH GAMES: Bless, Curse, the spread, the roll,
// the second pair, the triple (HERO-205, R2-ENGINE-1149). No part whose spread
// is zero draws (MAGIC-284, R2-ENGINE-1152), and a triple draws only when it is
// added. The roll is drawn on every blow, a miss included; a miss never skips a
// present second pair's draw.
//
// EVERY SUM AND COMPARISON IS IN int64: a to-hit near the top of int32 that
// wrapped would turn a certain hit into a certain miss.
//
// THE ITEM-EFFECT SECONDARY COMPONENT USES THE ORIGINAL THIRD-COMPONENT GATE
// in both games (MAGIC-455, R2-ENGINE-1148): to-hit plus the roll above the
// defence admits it, and an EMPTY physical base/spread pair admits it even
// when that pair's roll missed. The auto-hit flag and a roll of 90 or more
// land only the physical part. A nonempty pair that misses suppresses the
// main and third components, not the second. The
// third uses its base/spread pair and one Fire-through-Astral selector; a later kind 44..48
// effect has already replaced the whole triple during recompute. Ranged weapon
// types 11/12 now enter that same canonical triple and their General accuracy
// is folded before the entity reaches this resolver. What remains absent is
// the flight time a blow at a distance takes before it lands.
//
// obs is for the rider alone.
func (w *World) resolveBlow(ai, ti int, obs *castObs) {
	if w.removedNow(w.entities[ai].ID) || w.removedNow(w.entities[ti].ID) {
		return
	}
	if !w.rules.Listens(rules.AttackFinished) {
		w.applyBlow(ai, ti, obs)
		return
	}
	attacker, target := w.entities[ai].ID, w.entities[ti].ID
	alive := w.entities[ti].Alive()
	result := w.applyBlow(ai, ti, obs)
	result.alive = alive
	w.tellFact(rules.AttackFinished, indexOfEntity(w.entities, attacker), indexOfEntity(w.entities, target), result, killAward{})
}

type blowResult struct {
	alive, hit, attempted bool
	rolled, damage        int64
}

func (w *World) applyBlow(ai, ti int, obs *castObs) (result blowResult) {
	a, t := &w.entities[ai], &w.entities[ti]
	attackerID, victimID := a.ID, t.ID
	if !w.blowInReach(*a, *t) || !t.hasHealth() && !(w.game.blow.unguardedMaxBlows && (t.MaxHP < 0 || t.MaxHP == 0 && t.InLife(LifeStanding))) {
		return
	}
	if w.game.blow.flyerRefusal && w.refusesFlyerBlow(ai, *t) {
		return
	}
	if !w.reachesUnit(t) {
		if !a.clearingAlly() {
			w.flipOnResolvedBlow(ai, ti)
			w.resolveDamageAttribution(ai, ti, w.blowKind(ai))
		}
		w.reportPhysicalBlow(*t, ti)
		return
	}

	practice := w.rules.Listens(rules.Training) && a.InLife(LifeStanding) && t.InLife(LifeStanding)
	dmg := w.blowValue(*a)
	result.rolled, result.attempted = dmg, true
	roll := int64(w.uniform(hitRollSpan)) + hitRollFloor
	rollHit := int64(a.ToHit)+roll > int64(t.Defence)
	physicalHit := a.AlwaysHits || rollHit || roll >= autoHitRoll
	physicalEmpty := a.DamageBase == 0 && a.DamageSpread == 0
	secondary := a.SecondaryDamage
	secondaryPresent := secondary.Base != 0 || secondary.Spread != 0
	secondPresent := a.SecondBase != 0 || a.SecondSpread != 0
	primaryAdmitted := physicalHit || physicalEmpty && secondaryPresent
	secondaryAdded := rollHit || physicalEmpty
	if !primaryAdmitted && !secondPresent {
		if !a.clearingAlly() {
			w.flipOnResolvedBlow(ai, ti)
		}
		w.missBlow(ai, ti, dmg, practice, obs)
		return
	}
	if !a.clearingAlly() {
		w.flipOnResolvedBlow(ai, ti)
	}

	dmg, rolled := resolvedBlowDamage(a, t, dmg, primaryAdmitted, secondaryAdded, w.uniform)
	dmg, missed := w.dealt(ai, ti, harm{lossBlow, 0, rolled, dmg})
	if missed {
		w.missBlow(ai, ti, result.rolled, practice, obs)
		return
	}
	result.hit = true
	if dmg <= 0 {
		if !a.clearingAlly() {
			w.resolveDamageAttribution(ai, ti, w.blowKind(ai))
		}
		w.reportPhysicalBlow(*t, ti)
		w.weaponRiderApply(ai, ti, blowStopped, obs)
		return
	}
	aliveBeforeBlow := paidBeforeBlow(*t)
	before := *t
	t.loseHealth(dmg)
	lost := int64(before.HP) - int64(t.HP)
	result.damage = lost
	w.noteLoss(ai, ti, &before, lossBlow, 0)
	w.reportPhysicalBlow(before, ti)
	w.clearFelled(ti)
	// The physical resolver writes attribution before an item rider can replace
	// it. Fighter sources store zero; the point/area spell envelope then stores
	// its actual id when that rider applies.
	if !a.clearingAlly() {
		w.resolveDamageAttribution(ai, ti, w.blowKind(ai))
	}
	landing := blowWounded
	if !w.entities[ti].Living() {
		landing = blowOnBody
		if before.Living() {
			landing = blowKilled
		}
	}
	if !w.entities[ti].OrdinaryTargetable() {
		// A rider row that fires without a living hit answers the blow
		// whatever it left the target at; no other row does, and the blow
		// pays no experience (MAGIC-475).
		w.weaponRiderApply(ai, ti, landing, obs)
		return
	}

	// The item spell runs before physical experience. Ordinary ids require a
	// positive physical result and a still-positive victim; weaponSpellAnswers
	// names the rows that answer other blows.
	w.weaponRiderApply(ai, ti, landing, obs)
	// The physical award is reconsidered after the rider. A spell that drives
	// the victim to -10 or below suppresses it even though the physical result
	// itself was positive.
	ai, ti = indexOfEntity(w.entities, attackerID), indexOfEntity(w.entities, victimID)
	if ai < 0 || ti < 0 {
		return
	}
	if !w.entities[ti].InLife(LifeBones) {
		w.payExperience(ai, ti, dmg, aliveBeforeBlow)
	}
	if practice && landing == blowWounded {
		if w.rules.Listens(rules.Experience) {
			ai, ti = indexOfEntity(w.entities, attackerID), indexOfEntity(w.entities, victimID)
		}
		w.trainBlow(ti, ai, "wound", lost)
	}
	return result
}

// missBlow ends a blow that missed, behind the hit hook. A miss reaches the
// attacker store like any swing (AI-641). primary is its primary roll.
func (w *World) missBlow(ai, ti int, primary int64, practice bool, obs *castObs) {
	a, t := &w.entities[ai], &w.entities[ti]
	attackerID, victimID := a.ID, t.ID
	if !a.clearingAlly() {
		w.resolveDamageAttribution(ai, ti, w.blowKind(ai))
	}
	w.reportPhysicalBlow(*t, ti)
	w.weaponRiderApply(ai, ti, blowMissed, obs)
	if practice {
		w.trainBlow(indexOfEntity(w.entities, attackerID), indexOfEntity(w.entities, victimID), "miss", primary)
	}
}

// resolvedBlowDamage is what a blow with the primary roll dmg takes from t, and
// all it rolled before armour and every resistance.
func resolvedBlowDamage(a, t *Entity, dmg int64, primaryAdmitted, secondaryAdded bool, roll drawBound) (taken, rolled int64) {
	secondary := a.SecondaryDamage
	secondaryPresent := secondary.Base != 0 || secondary.Spread != 0
	secondPresent := a.SecondBase != 0 || a.SecondSpread != 0
	if !primaryAdmitted {
		dmg = 0
	} else {
		rolled = max(dmg, 0)
		if !a.AlwaysHits && dmg > 0 {
			dmg -= int64(t.Absorption)
		}
		if dmg < 0 {
			dmg = 0
		}
		if dmg > 0 {
			if a.XPSlot == 0 {
				value := uint8(0)
				if t.ActorLoad.Source.Class != 0 {
					value = t.ActorLoad.Source.Defence[16]
				} else if t.NativeBasis.DefenceByteKnown(16) {
					value = t.NativeBasis.Defence[16]
				}
				dmg = resistPhysicalDamage(dmg, value)
			} else if slot := int(a.XPSlot) - 1; slot >= 0 && slot < len(t.Resistance) {
				dmg = resistPhysicalDamage(dmg, t.Resistance[slot])
			}
		}
	}
	if secondPresent {
		component := int64(a.SecondBase) + spreadUnder(roll, int64(a.SecondSpread))
		rolled += max(component, 0)
		// target+0xc6 is signed Water protection, not the third selector.
		// Do not pre-clamp it: a negative word amplifies this component.
		component = (component*(100-int64(t.Protection[1])) + 75) / 100
		if component > 0 {
			dmg += component
		}
	}
	if secondaryPresent && primaryAdmitted && secondaryAdded {
		component := int64(secondary.Base) + spreadUnder(roll, int64(secondary.Spread))
		rolled += max(component, 0)
		// The protection word is signed and unbounded: a negative one raises
		// the component, and only the result is clamped (HERO-CLAMP-030,
		// R2-ENGINE-1830).
		component = (component*(100-int64(t.Protection[secondary.Selector])) + 75) / 100
		if component > 0 {
			dmg += component
		}
	}
	return dmg, rolled
}

func ruleUnit(e *Entity) rules.Unit {
	return rules.Unit{ID: uint32(e.ID), HP: e.HP, MaxHP: e.MaxHP, Mana: e.Mana}
}

func (w *World) trainingPair(hi, ei int) bool {
	if hi < 0 || ei < 0 {
		return false
	}
	h, enemy := &w.entities[hi], &w.entities[ei]
	if w.removedNow(h.ID) || w.removedNow(enemy.ID) {
		return false
	}
	return h.InLife(LifeStanding) && enemy.InLife(LifeStanding) && enemy.MaxHP > 0 &&
		w.liveMainHero(h) && h.XPSlot != 0 && int(h.XPSlot) < len(h.SkillXP) && !skillMage(*h) &&
		w.computerControlledUnit(*enemy) && w.hostileTo(h, enemy)
}

func (w *World) trainBlow(hi, ei int, cause string, amount int64) {
	if amount <= 0 || !w.trainingPair(hi, ei) {
		return
	}
	h, enemy := &w.entities[hi], &w.entities[ei]
	miss := cause == "miss"
	event := rules.Event{By: new(int), Tick: w.tick, Hero: ruleUnit(h), Enemy: ruleUnit(enemy), Miss: miss, Amount: amount}
	d := w.rules.Decision(rules.Training)
	p := w.askRule(rules.Training, d, event, nil)
	if p <= 0 || p > 100 {
		return
	}
	slot := h.XPSlot
	before := h.SkillXP[slot]
	raw := xpRaw(enemy.ExperienceValue(), amount, enemy.MaxHP)
	if bonus := raw/100*p + raw%100*p/100; bonus > 0 {
		w.awardExperience(hi, 0, bonus, ei, cause, true)
	}
	if d.Trace != nil {
		d.Trace(event, p, w.entities[hi].SkillXP[slot]-before)
	}
}

// blowRule is a game's gates in resolveBlow (firstGameBlow,
// secondGameBlow).
type blowRule struct {
	// unguardedMaxBlows: a blow lands on a target whose maximum health is
	// zero or below. Below zero it pays the award of the unguarded division
	// (R2-ENGINE-2913), at zero none (R2-ENGINE-3035).
	unguardedMaxBlows bool
	// flyerRefusal: a Human or Humanoid attacker that is not a mage and
	// whose attack type is not 5 strikes no flyer (R2-ENGINE-1605,
	// R2-ENGINE-3747; refusesFlyerBlow).
	flyerRefusal bool
	// sparesOffMap: an act begun at a unit that left the map does nothing.
	sparesOffMap bool
}

// reachesUnit reports whether a begun blow, spell, flight or area reaches unit
// t. One in a Shop or an Inn, or removed by a script, is off the map: the first
// game's act still lands (AI-464, MAGIC-540, MAGIC-949), the second game's
// does not (R2-ENGINE-6175). None reaches a unit a mod removed in this step.
func (w *World) reachesUnit(t *Entity) bool {
	return !t.OffMap || !w.game.blow.sparesOffMap && !w.removedNow(t.ID)
}

// flyerBlowAttackType is the attack type that spares a Human or Humanoid
// attacker the flyer refusal: the bow, crossbow and thrower class
// (R2-ENGINE-1605).
const flyerBlowAttackType = 5

// refusesFlyerBlow reports whether the second game's unit strike refuses a
// blow by attacker ai on t. The Russian program tests virtual +0x30 (the
// Humanoid flag), the mage bit of +0x4c (isMage), the attack type of the
// attacker's block and the target's movement type 3 (DomainAir). The attack
// type is the equipped weapon's definition column; an empty weapon slot reads
// as a type other than 5, and a weapon whose definition is not bound is not
// refused, as its type is unknown (R2-ENGINE-1605: the writers of the
// attacker's type byte are unread, Medium).
func (w *World) refusesFlyerBlow(ai int, t Entity) bool {
	return refusesFlyerWeapon(w.entities[ai], t, w.equipment[ai][slotWeapon])
}

func refusesFlyerWeapon(a, t Entity, weapon ItemInstance) bool {
	if !a.Humanoid || isMage(a) || t.Domain != DomainAir {
		return false
	}
	if weapon.Empty() {
		return true
	}
	d := weapon.SourceEquipment.Definition
	return d.Present && d.AttackType != flyerBlowAttackType
}

var firstGameBlow = blowRule{}

var secondGameBlow = blowRule{unguardedMaxBlows: true, flyerRefusal: true, sparesOffMap: true}

func (w *World) blowRange(a Entity) (int64, int64) {
	base, spread := int64(a.DamageBase), int64(a.DamageSpread)
	if _, ok := w.attachedMagnitude(a.ID, w.blessingSpell()); ok && a.Humanoid && w.sessionBlessRules() {
		base, spread = base*4, spread*4
	}
	return base, spread
}

// blowValue is the physical pair's value and makes its draws. Bless that takes
// effect gives base plus spread, Curse the base; the spread draws only when
// neither did (HERO-205, HERO-DAMAGE-022, R2-ENGINE-1149). Bless in a session
// scales the pair before either chance draw (R2-ENGINE-4263).
func (w *World) blowValue(a Entity) int64 {
	base, spread := w.blowRange(a)
	blessed, cursed := w.blessCurseDraws(a)
	switch {
	case blessed:
		return base + spread
	case cursed:
		return base
	}
	return base + w.spreadDraw(spread)
}

// blessCurseDraws makes the chance draws of attacker a's own Bless and Curse
// and reports which took effect. Curse draws even when Bless wins
// (R2-ENGINE-1149); the first game holds no actor under both
// (MAGIC-ATTACH-016). An attacker with no owner draws neither (HERO-205).
func (w *World) blessCurseDraws(a Entity) (blessed, cursed bool) {
	if a.Owner == 0 {
		return false, false
	}
	if w.blowMarksRead == nil {
		w.blowMarksRead = map[EntityID]struct{}{}
	}
	w.blowMarksRead[a.ID] = struct{}{}
	if chance, ok := w.attachedMagnitude(a.ID, w.blessingSpell()); ok {
		blessed = w.uniform(100) < chance
	}
	if chance, ok := w.attachedMagnitude(a.ID, w.cursingSpell()); ok {
		cursed = w.uniform(100) < chance
	}
	return blessed, cursed
}

// spreadDraw is a damage part's draw in 0..spread; a spread of 0 makes none
// (MAGIC-284, R2-ENGINE-1152).
func (w *World) spreadDraw(spread int64) int64 { return spreadUnder(w.uniform, spread) }

// drawBound answers one bounded draw: the World's stream, or a forecast's middle.
type drawBound func(n int32) int32

func middleDraw(n int32) int32 { return n / 2 }

func spreadUnder(roll drawBound, spread int64) int64 {
	if spread == 0 {
		return 0
	}
	return int64(roll(intmath.Clamp32(spread)))
}

// resistPhysicalDamage is HERO-DAMAGE-022's
//
//	ftol(damage * (100-resistance) / 100 + 0.75)
//
// after the pre-resistance zero clamp. Keeping the expression in signed
// integer arithmetic makes every byte, including values above 100, exact:
// Go's signed division truncates toward zero as ftol does, and int64 covers
// every reachable signed-int32-field combination times the complete uint8
// range.
func resistPhysicalDamage(damage int64, resistance uint8) int64 {
	return (damage*(100-int64(resistance)) + 75) / 100
}

const (
	xpHalving   = 2
	xpBlowBonus = 1

	// HERO-209
	xpMindSlope   = 4
	xpMindOffset  = 30
	xpMindDivisor = 120
)

// xpRaw is trunc(value x removed / (2 x maxHP) + 1), the original's division
// with no guard on the maximum. A negative maximum is the second game's
// (resolveBlow refuses it in the first), where the quotient is below zero and
// the sum is at most 1 (R2-ENGINE-2913).
func xpRaw(xpValue int32, removed int64, maxHP int32) int64 {
	removed = min(removed, math.MaxInt32)
	if maxHP < 0 {
		d := xpHalving * int64(maxHP)
		return (int64(xpValue)*removed + xpBlowBonus*d) / d
	}
	return int64(xpValue)*removed/(xpHalving*int64(maxHP)) + xpBlowBonus
}

func xpGain(raw int64, mind int32) int64 {
	return raw * (xpMindSlope*int64(mind) + xpMindOffset) / xpMindDivisor
}

// paidBeforeBlow reports whether a blow's victim, as it stood before the blow,
// can pay its award: above zero health (HERO-KILL-027, HERO-XPKILL-203,
// R2-ENGINE-480).
func paidBeforeBlow(t Entity) bool { return t.InLife(LifeStanding) }

// payExperience pays a blow that removed health from a victim that could pay
// before it (paidBeforeBlow).
func (w *World) payExperience(ai, ti int, removed int64, aliveBefore bool) {
	t := &w.entities[ti]
	switch {
	case removed <= 0 || t.MaxHP == 0:
		return
	case !aliveBefore:
		return
	case !w.computerControlledUnit(*t):
		// Only a computer player's victim pays (MAGIC-ITEMTRAIN-116,
		// HERO-XPKILL-203, R2-ENGINE-480).
		return
	}
	// A negative award is paid too: it lowers the skill (MAGIC-ITEMTRAIN-116,
	// R2-ENGINE-3035), except of a victim whose kind the attacker holds: the
	// unsigned cut can turn it into the level's cap (R2-ENGINE-3276).
	if raw := xpRaw(t.ExperienceValue(), removed, t.MaxHP); raw != 0 {
		w.awardSkill(ai, 0, raw, ti)
	}
}

// inReach is the reach test of two bodies at rest on their cells.
func inReach(a, t Entity) bool { return edgeDistance(&a, &t) <= a.Reach }

// blowInReach is the blow's own reach test. Both bodies are measured at the
// fine point of their position record, so a unit between tiles counts where its
// last step left it, and the blow lands when the reach is at least the
// distance (AI-997, R2-ENGINE-2210).
func (w *World) blowInReach(a, t Entity) bool {
	return strikeDistanceFrom(blowReachSource, w, a, t) <= int32(a.Reach)
}

// endHeldCycleForWalk ends a loaded cycle on its last boundary tick for an
// actor whose held destination is the only pending order, so the walk's first
// call falls on that tick, two ticks after recovery reaches zero (AI-375). The
// attack pass would end the same cycle later in the tick and drop the same
// record. It reports whether the cycle ended.
func (w *World) endHeldCycleForWalk(i int) bool {
	e := &w.entities[i]
	if e.AttackPhase != AttackBoundaryTwo || !e.HasAttackTarget || !e.HasTarget ||
		e.PendingOrder.Kind != PendingNone || w.usingStructure(e.ID) || w.orderState(e).recoveryWaiting() {
		return false
	}
	e.clearActiveAttack()
	w.observeRetreatCompletion(i)
	return true
}
