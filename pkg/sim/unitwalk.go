package sim

import "slices"

// unitPart names one part of a unit's own step.
type unitPart uint8

const (
	unitEffects unitPart = iota
	// unitFall is the whole rest of the step of a unit that is not alive.
	unitFall
	unitPickup
	unitPendingOrder
	unitTurn
	unitBookCast
	unitScrollCast
	unitAutoCast
	unitReadyOrder
	unitMovement
	unitStrike
	unitRecovery
)

// unitOrder is one unit's step in both games: its effects, its health test,
// its order with the movement, its blow or cast (AI-1658, R2-ENGINE-6233).
var unitOrder = []unitPart{
	unitEffects, unitFall,
	unitPickup, unitPendingOrder, unitTurn, unitBookCast, unitScrollCast, unitAutoCast, unitReadyOrder,
	unitMovement, unitStrike, unitRecovery,
}

// unitRun is what the parts of one unit's step hand to each other.
type unitRun struct {
	id EntityID
	// pickedUp: the pickup ended here, its completion row waits a step.
	// held: a cast begun in this step does not advance in it.
	// released: a cast ended here, so its recovery stands.
	// still: a retreat or a held cell keeps the unit from its strike.
	pickedUp, held, released, still, done bool
}

// unitWalk is the World's transient note of a running walk: the unit whose step
// runs and the units linked to the list since it began.
type unitWalk struct {
	on         bool
	unit       EntityID
	linked     []EntityID
	collectors []EntityID
	orderAt    map[EntityID]int
	mage       EntityID
	mageTurn   bool
	castBudget *castBudget
	// waits says a unit felled now falls in its own step, though the walk has
	// not begun.
	waits bool
	// joined takes the route plane again after a unit joined during the walk.
	joined func()
}

// fallWaits reports a unit another one felled, whose fall is its own step's
// (AI-1658, R2-ENGINE-6233).
func (w *World) fallWaits(i int) bool {
	e := &w.entities[i]
	return e.Decay == DecayNone && (w.walk.waits || w.walk.on && w.walk.unit != e.ID) && w.inWalk(e.ID)
}

// walkUnits runs every unit of the world list whole before the next, in the
// order of the list. A unit another one links acts behind the rest, or in the
// next step when the linking unit was the last (MOVE-470, R2-ENGINE-6230).
func (w *World) walkUnits(r *stepRun) []EntityID {
	w.settleAbsent(r.obs)
	w.settleWeaponKills(r.obs)
	w.pruneStructureUses()
	w.syncFootprints()
	scratch := tickRouteScratch(w)
	defer releaseRouteScratch(scratch)
	run := slices.Clone(w.actorTraversalIDs())
	w.walk = unitWalk{on: true, joined: func() { scratch.occupy(w) }}
	w.walk.mage, w.walk.mageTurn = w.castingMage()
	defer func() { w.walk = unitWalk{} }()
	if g := w.savedGroups; len(g.Orders) > 0 {
		w.walk.orderAt = make(map[EntityID]int, len(g.Orders))
		for i := range g.Orders {
			w.walk.orderAt[g.Orders[i].Entity] = i
		}
	}
	for n := 0; n < len(run); n++ {
		w.walk.unit = run[n]
		last := !slices.ContainsFunc(run[n+1:], w.inWalk)
		w.stepUnit(run[n], scratch, r)
		linked := w.walk.linked
		if len(linked) == 0 {
			continue
		}
		// A reused id leaves the place its dead body held.
		run = append(run[:n+1], slices.DeleteFunc(run[n+1:], func(id EntityID) bool { return slices.Contains(linked, id) })...)
		if !last {
			run = append(run, linked...)
		}
		w.walk.linked = nil
	}
	return w.walk.collectors
}

// inWalk reports a unit the original still lists: a torn-down body has left
// for the dead list.
func (w *World) inWalk(id EntityID) bool {
	i := indexOfEntity(w.entities, id)
	return i >= 0 && !w.entities[i].OffMap && !terminalRegistryActor(&w.entities[i])
}

// stepUnit runs one unit's step whole.
func (w *World) stepUnit(id EntityID, scratch *routeScratch, r *stepRun) {
	u := unitRun{id: id, held: r.held[id]}
	for _, p := range unitOrder {
		i := indexOfEntity(w.entities, id)
		if u.done || i < 0 || w.entities[i].OffMap {
			break
		}
		w.keepRoom()
		w.runUnitPart(p, i, &u, scratch, r)
	}
	if i := indexOfEntity(w.entities, id); i >= 0 {
		scratch.stale = !scratch.syncUnit(w, i) || scratch.stale
		w.syncFootprint(i)
	}
}

func (r *stepRun) ordered(id EntityID) bool {
	return r.claimed[id] || slices.ContainsFunc(r.cmds, func(c Command) bool { return c.Entity == id })
}

func (w *World) runUnitPart(p unitPart, i int, u *unitRun, scratch *routeScratch, r *stepRun) {
	switch p {
	case unitEffects:
		w.stepAttachedEffects(u.id)
	case unitFall:
		if w.entities[i].Alive() {
			return
		}
		u.done = true
		e := &w.entities[i]
		if e.clearingPath() {
			w.endClearPath(i)
		}
		stage, torn, open := e.Decay, terminalRegistryActor(e), e.OrdinaryTargetable()
		w.fallUnit(i, r.obs)
		// A new stage, the teardown or a removal can move what the plane counts
		// of others; the body's own cells are synced behind its step.
		j := indexOfEntity(w.entities, u.id)
		if j < 0 || w.entities[j].Decay != stage || terminalRegistryActor(&w.entities[j]) != torn || w.entities[j].OrdinaryTargetable() != open {
			scratch.stale = true
		}
	case unitPickup:
		u.pickedUp = w.stepSackPickup(i, scratch, r.obs)
	case unitPendingOrder:
		if u.pickedUp {
			return
		}
		// A cast begun from the queue counts its wind-up from the next step, as
		// one begun by a command does (R2-ENGINE-1262, MAGIC-CASTTICK-030).
		if !w.entities[i].PendingOrder.IsCastRow() {
			w.takePendingOrder(i)
			return
		}
		before := slices.Clone(w.bookCasts)
		w.takePendingOrder(i)
		u.held = u.held || w.castsBegunSince(before)[u.id]
	case unitTurn:
		// An active turn takes the unit's one advance of the step before its
		// cast winds up.
		w.advanceTurn(i)
	case unitBookCast:
		if order := w.orderState(&w.entities[i]); order.booked() && !u.held {
			scratch.stale = true
			u.released = w.stepBookCast(u.id, r.obs)
		}
	case unitScrollCast:
		if !u.held && w.stepScrollCasts(u.id, r.obs) {
			scratch.stale, u.released = true, true
		}
	case unitAutoCast:
		// An explicit attack or cast owns the unit and keeps every automatic
		// candidate away without cost (autoCastMoment).
		w.stepAutoCast(i, u.released || r.claimed[u.id], r.obs)
	case unitReadyOrder:
		if !u.pickedUp {
			w.stepPickupCompletion(i)
		}
		u.still = w.stepRetreat(i)
		w.takePendingAttack(i)
	case unitMovement:
		scratch.settle(w, i)
		arriving := w.rules.Listens(ruleWalkCasting) && w.finishingStep(i)
		u.still = w.walkUnit(scratch, i, u.still) || u.still
		if arriving && !u.released && !r.ordered(u.id) && w.walkCastMoment(i) {
			w.castByRule(i, ruleWalkCasting)
		}
	case unitStrike:
		e := &w.entities[i]
		// Check the pair before any wait can hold the strike.
		if e.clearingPath() && !w.keepClearPath(scratch, i) {
			w.endClearPath(i)
			w.takePendingAttack(i)
			return
		}
		lands := e.swingBegun() && e.AttackCountdown <= 1
		w.strikeUnit(i, u.still, r.obs)
		scratch.stale = scratch.stale || lands
		w.settleWeaponKills(r.obs)
	case unitRecovery:
		// Recovery ages after every action of the unit: a count that ends here
		// admits a fresh action in the next step.
		if !u.released {
			w.ageCastRecovery(i)
		}
	}
}

// fallUnit is the step of a unit that is not alive: what it still held of an
// order ends, a health word a script left falls, and its body goes on.
func (w *World) fallUnit(i int, obs *castObs) {
	id := w.entities[i].ID
	w.stepSackPickup(i, nil, obs)
	w.stepBookCast(id, obs)
	w.stepScrollCasts(id, obs)
	w.stepRetreat(i)
	w.settleIdleOrderProgress(i)
	w.fallScriptHealth(i)
	// A dying unit's order stays frozen (HERO-DYINGTICK-145); the end of its
	// countdown ends it.
	if e := &w.entities[i]; e.HasAttackTarget && !e.Dying() {
		e.clearAttack()
	}
	w.stepFallenBody(i)
}

// stepFallenBody counts body i's fall down and tears it down at the end. The
// kill pays and counts behind the teardown, at the victim's own place in the
// walk (AI-1658, R2-ENGINE-6233).
func (w *World) stepFallenBody(i int) {
	row := &decayPassRows[w.game.decayWalk]
	if !row.Takes(&w.entities[i]) {
		return
	}
	id, torn := w.entities[i].ID, terminalRegistryActor(&w.entities[i])
	out := w.decayEntity(row, i, decayClock{})
	if out.Expire {
		x := unitLeave{way: corpseExpiry, id: id}
		x.apply(w, leaveActor)
	}
	if !torn && w.entities[i].CorpseDecayed {
		w.awardKill(i)
	}
	if out.Gone {
		w.remove([]EntityID{id}, &unitLeave{way: recordDecayed})
	}
}

// settleWeaponKills casts the spell of each weapon whose blow just killed: the
// body is torn down and paid for first.
func (w *World) settleWeaponKills(obs *castObs) {
	if len(w.burst.kills) != 0 {
		w.raiseWeaponKills(w.fellWeaponKills(obs), obs)
	}
}

// settleAbsent steps what the walk does not reach: the pickup and the scroll of
// each unit off the map, the body of one not alive, and a scroll whose caster
// is gone.
func (w *World) settleAbsent(obs *castObs) {
	var fallen []EntityID
	for i := range w.entities {
		if w.entities[i].OffMap {
			if w.entities[i].clearingPath() {
				w.endClearPath(i)
			}
			w.stepSackPickup(i, nil, obs)
			w.stepScrollCasts(w.entities[i].ID, obs)
			if e := &w.entities[i]; !e.Alive() && !terminalRegistryActor(e) {
				fallen = append(fallen, e.ID)
			}
		}
	}
	for _, id := range fallen {
		if i := indexOfEntity(w.entities, id); i >= 0 {
			w.fallUnit(i, obs)
		}
	}
	if len(w.scrollCasts) != 0 {
		x := unitLeave{way: absentWalk}
		x.apply(w, leaveStart)
	}
}
