package sim

import "againrom/pkg/intmath"

func (w *World) clearEscort(i int) {
	e := &w.entities[i]
	wasEscort := escortState(e.ActorState) || e.HasEscortTarget || e.EscortOrder != escortOrderNone || e.EscortTurnPending
	w.entities[i].clearEscort()
	if !wasEscort {
		return
	}
	if o := w.savedOrder(w.entities[i].ID); o != nil {
		o.State = uint32(w.entities[i].ActorState)
		o.authorNative()
		o.Raw[0x54], o.Raw[0x70] = 0, 0
	}
}

func (w *World) standDownTerminalEscort(i, ti int) bool {
	if ti < 0 || w.entities[ti].OrdinaryTargetable() {
		return false
	}
	w.clearEscort(i)
	w.entities[i].ActorState = actorStateAcquire
	w.latchPost(i)
	e := &w.entities[i]
	w.stopTargetOrder(i)
	w.savedAcquire(i, w.savedOrder(e.ID))
	return true
}

func (w *World) armDefend(i int) {
	if w.entities[i].OffMap || w.castHolds(i, waitCastAction) || w.stoneCursed(i) {
		return
	}
	ti, stop, dist, ok := w.escortSubject(i)
	if !ok {
		return
	}
	if w.standDownTerminalEscort(i, ti) {
		return
	}
	// A started step away is walked out.
	if e := w.entities[i]; e.HasTarget && !e.HasAttackTarget && e.EscortOrder == escortOrderNone {
		return
	}
	// The compare takes the stored byte, zero included; the fallback for zero
	// is the approach's stop distance alone (AI-911, AI-FOLLOWGAP-114,
	// R2-ENGINE-1184).
	if dist > int64(w.entities[i].EscortRange) {
		w.escortClose(i, ti)
		return
	}
	if w.escortHeal(i, ti) {
		return
	}
	w.coverEngage(i, ti)
	// A pursuit means the defender is busy this tick; an idled pick leaves
	// the order at 0, which falls to the crowding check (AI-FOLLOWTAB-113).
	if w.entities[i].HasAttackTarget && !w.idledPick(i) {
		return
	}
	if dist < escortCrowd {
		w.escortStepAway(i, ti, stop)
	}
}

func (w *World) armFollow(i int) {
	if w.entities[i].OffMap || w.castHolds(i, waitCastAction) || w.stoneCursed(i) {
		return
	}
	ti, stop, dist, ok := w.escortSubject(i)
	if !ok {
		return
	}
	if w.standDownTerminalEscort(i, ti) {
		return
	}
	if dist > stop {
		w.escortClose(i, ti)
		return
	}
	if dist >= escortCrowd {
		w.acquireStanding(i)
		return
	}
	w.escortStepAway(i, ti, stop)
}

const escortCrowd = 2

const (
	escortOrderNone uint8 = iota
	escortOrderClose
	escortOrderIdle
)

// escortHeal is the defend arm's Heal at the hurt charge. The original's fork
// reads no range and no position, and the order's approach walks the healer
// to a charge out of reach or sight (AI-1316, AI-965, AI-968).
func (w *World) escortHeal(i, ti int) bool {
	e, target := w.entities[i], w.entities[ti]
	if !e.Book.WirePresent(e.KnownSpells) || w.computerHealRefuses(e, target) {
		return false
	}
	floor := w.manaFloor(e)
	if floor == 0 && target.HP >= target.MaxHP || floor != 0 && (floor >= intmath.Add32(e.MaxMana, 3) || target.HP >= target.MaxHP>>1) {
		return false
	}
	heal := uint32(w.healSpell())
	rule, ok := w.bookSpell(e, heal)
	if !ok || !rule.Restorative || !manaWordCovers(e.Mana, rule.ManaCost) {
		return false
	}
	r := castRequest{issuer: castAuto, caster: i, spell: heal, aim: castAim{target: target.ID}}
	refusal := w.castRefusal(r, false)
	approaches := (isRangeRefusal(refusal) || isSightRefusal(refusal)) && w.castRefusal(r, true) == ""
	if refusal != "" && !approaches {
		return false
	}
	w.clearOrder(i)
	w.entities[i].clearAttackBetweenCycles()
	if !approaches {
		return w.beginBookCast(i, r.aim, heal, false)
	}
	if w.entities[i].HasAttackTarget {
		// A loaded strike ends first; the next pass asks again.
		return true
	}
	w.dropCastApproach(i)
	c := bookCast{Caster: e.ID, Target: target.ID, Spell: uint16(heal), X: target.X, Y: target.Y, Retained: true}
	return w.armCastApproach(i, &c, target.ID, false) && w.queueBookCast(c)
}

// escortHeals reports that cast c of actor e is escortHeal's own: Heal at the
// charge it defends. Its approach and its start leave the defend order
// standing (AI-1259, AI-1316).
func (w *World) escortHeals(e Entity, c bookCast) bool {
	return e.ActorState == actorStateDefend && e.HasEscortTarget && !c.AtCell &&
		c.Target == e.EscortTarget && c.Spell == w.healSpell()
}

// AI-ORDER-039, AI-TURN-104, AI-RETAL-056, AI-395, AI-417
func (w *World) stepEscortOrder(s *routeScratch, i int) bool {
	e := &w.entities[i]
	if !escortState(e.ActorState) || !e.HasEscortTarget {
		return w.lookAround(i)
	}
	switch e.EscortOrder {
	case escortOrderClose:
		ti, stop, _, ok := w.escortSubject(i)
		if !ok {
			return false
		}
		target := w.entities[ti]
		if int64(w.targetEdgeDistance(*e, target)) <= stop {
			if !w.restAt(s, i) {
				return true
			}
			e.EscortOrder = escortOrderClose
			w.turnToActor(i, ti)
			return true
		}
		if !e.HasTarget || e.TargetX != target.X || e.TargetY != target.Y {
			w.routes[i] = nil
			w.walkTo(s, i, target.X, target.Y)
		}
	case escortOrderIdle:
		w.stepIdleTurn(i)
		return true
	}
	return false
}

// lookAround steps the idle turn of a computer's unit whose order stands at
// 0xb with no victim; true means the step was taken (AI-TURN-104, AI-395,
// AI-715, R2-ENGINE-1630, R2-ENGINE-4991).
func (w *World) lookAround(i int) bool {
	e := &w.entities[i]
	if o := w.savedOrder(e.ID); o != nil && o.Raw[8] == 0xb &&
		w.computerControlledUnit(*e) && !e.HasAttackTarget &&
		e.PendingOrder.Kind == PendingNone && w.pendingLogicalProgress(i) == 0 {
		w.stepIdleTurn(i)
		return true
	}
	return false
}

func (w *World) escortSubject(i int) (ti int, stop, dist int64, ok bool) {
	e := w.entities[i]
	ti = indexOfEntity(w.entities, e.EscortTarget)
	if !e.HasEscortTarget || ti < 0 || ti == i {
		return -1, 0, 0, false
	}
	stop = int64(e.EscortRange)
	if stop == 0 {
		stop = int64(e.ScanRange)
	}
	return ti, stop, cellOf(&e).chebyshevTo(cellOf(&w.entities[ti])), true
}

func (w *World) escortClose(i, ti int) {
	w.cancelTurnForTargetChange(i, w.entities[ti].X, w.entities[ti].Y)
	w.clearOrder(i)
	e := &w.entities[i]
	e.clearAttackBetweenCycles()
	e.clearGroupSpeed()
	e.TargetX, e.TargetY = w.entities[ti].X, w.entities[ti].Y
	e.HasTarget = true
	e.EscortOrder = escortOrderClose
}

func (w *World) coverEngage(i, ti int) {
	// The block about the defended unit lists what stands in its ground slots:
	// a wide unit by any cell, a flier by none (AI-DEFEND-111, AI-1622,
	// R2-ENGINE-1188, R2-ENGINE-1530, R2-ENGINE-2003).
	subject := w.entities[ti]
	group := w.groupLivingMembers(subject.Owner, effectiveGroup(&subject))
	cands, _ := w.foeCandidates(foeSweep{
		owner: subject.Owner,
		skip:  func(ci int, _ *Entity) bool { return ci == i || ci == ti },
		keep: func(ci int, _ *Entity) bool {
			return w.perceives(perception{purpose: perceiveGroup, members: group, target: ci, detect: detectEdge})
		},
	})
	cands = w.areaListOrder(ti, cands, w.fleeSearchRadius(ti), true)
	if len(cands) == 0 || w.engageRefused(i, false) {
		w.acquireStanding(i)
		return
	}
	at := w.chooseTarget(i, cands, orderNone, targetCover)
	if at < 0 {
		w.acquireStanding(i)
		return
	}
	w.orderAttack(i, w.entities[at].ID)
}

func (w *World) acquireStanding(i int) {
	if p := w.entities[i].PendingOrder.Kind; p != PendingNone && p != PendingRelease {
		return
	}
	live, dead := w.actorCandidates(i)
	if len(live) == 0 {
		live, dead = dead, nil
	}
	at, pool, key := -1, live, targetIdleDistance
	for at < 0 && len(pool) > 0 {
		at = w.chooseTarget(i, pool, orderStandGround, key)
		pool, dead, key = dead, nil, targetIdleReserve
	}
	if at < 0 {
		w.clearOrder(i)
		w.entities[i].releaseBetweenCycles(PendingRelease)
		if escortState(w.entities[i].ActorState) && w.computerControlledUnit(w.entities[i]) {
			w.entities[i].EscortOrder = escortOrderIdle
		}
		return
	}
	if w.engageRefused(i, true) {
		// The acquisition pursuit arm leaves a suppressed acquirer this way
		// (AI-PURSUE-040).
		w.idlePick(i, w.entities[at].ID)
		return
	}
	w.orderAcquire(i, w.entities[at].ID)
}

// idlePick writes victim as actor i's target and idles the order: ord+0x0c
// holds the pick and ord+0x08 is 0, so nothing walks, turns or strikes until
// another order is written (AI-GUARD-007, AI-542).
func (w *World) idlePick(i int, victim EntityID) {
	w.orderAttack(i, victim)
	e := &w.entities[i]
	if w.orderRow(*e) == QueuedTurns || w.orderStateAt(i).approaching() || !w.setOrderRow(i, QueuedIdles) {
		return
	}
	if o := w.savedOrder(e.ID); o != nil {
		o.Raw[8] = 0
		o.Raw[0x14] = uint8(w.attackRange(i))
		w.syncCurrentActorOrder(i)
	}
}

// idledPick reports that actor i's victim is a refused acquisition's, beside
// an idle order (idlePick).
func (w *World) idledPick(i int) bool {
	e := w.entities[i]
	return e.HasAttackTarget && w.orderRow(e) == QueuedIdles && w.engageRefused(i, true)
}

// actorCandidates is a standing unit's target scan: its own sight plus the
// occupants of its remembered attacker cell, which this scan ages by one
// (AI-983, R2-ENGINE-2190). It adds the cell's units; it never walks there.
// The candidates stand in the order of the on-map actor list, whose later one
// takes an equal place (AI-1490, AI-ACQUIRE-002; R2-ENGINE-7491 for the second game).
// An invisible unit is dropped before the choice unless a groupmate detects it
// (AI-553, AI-1177).
func (w *World) actorCandidates(i int) ([]int, []int) {
	decider := w.entities[i]
	stamp := w.membersSight([]int{i}, true)
	return w.foeCandidates(foeSweep{
		owner:     decider.Owner,
		traversal: true,
		keep: func(ci int, c *Entity) bool {
			return w.sightShows(stamp, cellOf(c)) && (!w.invisible(ci) || !w.withdrawalHidden(i, ci))
		},
		dead: func(_ int, c *Entity) bool {
			return c.InLife(LifeDecaying) || !c.Living()
		},
	})
}

func (w *World) escortStepAway(i, ti int, stop int64) {
	e, t := w.entities[i], w.entities[ti]
	defends := e.ActorState == actorStateDefend
	if defends {
		stop = int64(e.EscortRange)
	}
	px, py := w.escortStepPoint(e, t, stop)
	targetX := clampPlayable(px>>8, int64(w.bounds.Width))
	targetY := clampPlayable(py>>8, int64(w.bounds.Height))
	w.cancelTurnForTargetChange(i, targetX, targetY)
	w.clearOrder(i)
	self := &w.entities[i]
	self.clearAttackBetweenCycles()
	self.clearGroupSpeed()
	self.TargetX = targetX
	self.TargetY = targetY
	self.HasTarget = true
	if defends {
		self.EscortOrder = escortOrderNone
	}
}

// escortStepPoint is the point a defender or a follower steps away to: its own
// raw position moved by its range away from its charge (AI-FOLLOWGAP-114,
// AI-FOLLOWRANGE-115, AI-911, R2-ENGINE-1184, R2-ENGINE-1929, R2-ENGINE-4153).
func (w *World) escortStepPoint(e, t Entity, stop int64) (int64, int64) {
	x, y := w.fleePoint(e)
	dx, dy := x-int64(t.X)*subCell, y-int64(t.Y)*subCell
	if dx == 0 {
		dx = 1
	}
	if dy == 0 {
		dy = 1
	}
	major := stop * subCell
	if intmath.Abs(dx) >= intmath.Abs(dy) {
		return x + sign64(dx)*major, y + sign64(dx)*major*dy/dx
	}
	return x + sign64(dy)*major*dx/dy, y + sign64(dy)*major
}

func clampPlayable(v, dim int64) int32 {
	if hi := dim - 9; v > hi {
		v = hi
	}
	if v < 8 {
		v = 8
	}
	return int32(v)
}

func sign64(v int64) int64 {
	if v < 0 {
		return -1
	}
	return 1
}
