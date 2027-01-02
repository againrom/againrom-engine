package sim

import "againrom/pkg/intmath"

// WithdrawalDecision is one successful withdrawal arm observed at its exact
// phase-6 boundary. Before is the ordinary group, actor or player decision the
// tail received; After is the replacement the tail handed to movement. The
// observation is returned to its caller and never enters canonical world state.
type WithdrawalDecision struct {
	Before Entity
	After  Entity
}

type withdrawalObs struct {
	decisions []WithdrawalDecision
}

func (o *withdrawalObs) record(before, after Entity) {
	if o == nil {
		return
	}
	o.decisions = append(o.decisions, WithdrawalDecision{Before: before, After: after})
}

// patrolWithdrawal is the withdrawal step of the authored patrol at index i.
func (w *World) patrolWithdrawal(i int, obs *withdrawalObs) {
	if !w.rom2ActivityMask().actorActive(&w.entities[i]) || !w.nativePatrol(i) {
		return
	}
	w.withdrawalActor(i, obs)
	w.syncNativePatrol(i)
}

// withdrawArm is the arm of the withdrawal test an actor meets.
type withdrawArm uint8

const (
	withdrawNone withdrawArm = iota
	withdrawFlee
	withdrawBackOff
)

// withdrawalArm is the arm actor i's withdrawal tests select now and the
// hostile square that selected it. It reads and writes no state.
func (w *World) withdrawalArm(i int) (withdrawArm, []int) {
	e := w.entities[i]
	// HP > 0 is both the living-actor test used by the picker and what
	// keeps the zero constructor thresholds inert on a no-health-system
	// entity. Every placed actor with a health system is positive here.
	stone := w.stoneCursed(i)
	if !e.Living() || e.Owner == 0 || e.OffMap || stone && !w.game.fleesUnderStone {
		return withdrawNone, nil
	}
	if e.ActorState == actorStateRetreat && w.retreatProgressBusy(i) {
		return withdrawNone, nil
	}
	thresholds := e.RetreatThresholds()
	// ROM1 reads HP as a signed WORD here (`AI-WITHDRAW-026`); this
	// build compares canonical Entity.HP as int32. The shipped bounds and
	// the unrepresentable high-health edge are recorded by DIV-352.
	if thresholds.Flees(e.HP) {
		if hostile := w.withdrawalHostiles(i, w.fleeTestRadius(i)); len(hostile) != 0 {
			return withdrawFlee, hostile
		}
	}
	// The back-off test reads no curse either (R2-ENGINE-2969).
	if thresholds.BacksOff(e.HP) {
		if hostile := w.withdrawalHostiles(i, 2); len(hostile) != 0 {
			return withdrawBackOff, hostile
		}
	}
	return withdrawNone, nil
}

func (w *World) orderedTeleport(e Entity, target EntityID, spell uint16) bool {
	if !w.game.fleeTeleports || target == 0 || target == e.ID || !e.Living() || e.OffMap ||
		!w.computerControlledUnit(e) || spell != w.spellIDOfArm(teleportArm) {
		return false
	}
	ti := indexOfEntity(w.entities, target)
	return ti >= 0 && w.entities[ti].Living() && !w.entities[ti].OffMap
}

func (w *World) withdrawalActor(i int, obs *withdrawalObs) {
	e := w.entities[i]
	p := e.PendingOrder
	if p.Kind == PendingNone && !e.HasAttackTarget && !e.HasPendingAttackTarget && w.game.fleeTeleports && len(w.bookCasts) != 0 {
		if s := w.orderStateAt(i); s.approaching() || s.refused() {
			if c := w.bookCasts[s.bookAt]; c.Retained && !c.AtCell {
				p = pendingCast(c.command())
			}
		}
	}
	prepare := p.Kind == PendingActorCast && !p.Stored && w.orderedTeleport(e, p.Target, p.Spell)
	if prepare {
		w.notePreparedCast(bookCast{Caster: e.ID, Target: p.Target, Spell: p.Spell})
	}
	step, hostile := w.withdrawalArm(i)
	if step != withdrawNone && e.clearingPath() {
		w.entities[i].clearAttack()
	}
	if prepare && step != withdrawNone && !p.RowAdmitted {
		w.dropCastApproach(i)
		p.Stored = true
		w.entities[i].PendingOrder = p
	}
	switch step {
	case withdrawFlee:
		before := w.entities[i]
		// A petrified unit casts nothing: the walk is stored and held.
		if !w.stoneCursed(i) && w.teleportEscape(i, hostile, int64(e.ScanRange)+1, true) {
			obs.record(before, w.entities[i])
			return
		}
		if w.withdrawFrom(i, hostile) {
			w.answerRefusedFlee(i)
		}
		obs.record(before, w.entities[i])
	case withdrawBackOff:
		before := w.entities[i]
		// The back-off distance is the low byte of ScanRange - 1: a sight of 1
		// casts at the caster's own cell and a sight of 0 wraps to 255
		// (R2-ENGINE-2178).
		if !w.stoneCursed(i) && w.teleportEscape(i, hostile, int64(e.ScanRange-1), false) {
			obs.record(before, w.entities[i])
			return
		}
		if w.withdrawFromAny(i, hostile) {
			w.answerRefusedFlee(i)
		}
		obs.record(before, w.entities[i])
	}
}

// withdrawalHolds reports whether a withdrawal step would walk or cast actor i
// now: the back-off arm always does, the flee arm when a living hostile stands
// in the list the arm reads. With none, the flee takes the idle planner
// (R2-ENGINE-1442), which may heal.
func (w *World) withdrawalHolds(i int) bool {
	step, hostile := w.withdrawalArm(i)
	if step == withdrawNone {
		return false
	}
	if step == withdrawFlee && w.teleportReady(i) {
		hostile = w.withdrawalHostiles(i, w.fleeSearchRadius(i))
	}
	return step == withdrawBackOff || anyLiving(w, hostile)
}

// flightHoldsCast reports a player's cast order waiting on its caster's flight:
// the test would flee now, or a walk of a unit under a threshold still runs.
func (w *World) flightHoldsCast(i int, c bookCast) bool {
	e := w.entities[i]
	if !w.walksToCast(e) || !c.Retained || w.orderStateAt(i).approaching() {
		return false
	}
	if w.withdrawalHolds(i) {
		return true
	}
	if !e.HasTarget {
		return false
	}
	thresholds := e.RetreatThresholds()
	return thresholds.Flees(e.HP) || thresholds.BacksOff(e.HP)
}

func anyLiving(w *World, list []int) bool {
	for _, ci := range list {
		if w.entities[ci].Living() {
			return true
		}
	}
	return false
}

// teleportArm is the arm of the spell that relocates its caster.
var teleportArm = armWith(func(a spellArm) bool { return a.teleport })

// teleportReady reports a unit of a game whose flee casts Teleport that books
// the spell and has the mana for it. The unit's side does not matter: the
// flee body the explicit withdraw order reaches is the automatic flee's.
func (w *World) teleportReady(i int) bool {
	e := w.entities[i]
	if !w.game.fleeTeleports {
		return false
	}
	id := uint32(w.spellIDOfArm(teleportArm))
	rule, ok := w.bookSpell(e, id)
	return ok && rule.runsArm(teleportArm) && knowsSpell(e, id) && e.Mana >= int32(rule.ManaCost)
}

// teleportEscape is the second game's computer flee and back-off by spell: a
// unit with Teleport in its book and mana for it casts the spell at the cell
// reach cells from itself, away from the hostiles' mean point
// (R2-ENGINE-1418, R2-ENGINE-2178).
// It reports true when the unit holds the cast, begun now or already winding
// up; false leaves the unit to the three-cell walk. A flee needs a living
// hostile in the list; a back-off does not, and a reach of 0 casts at the
// unit's own cell. The landing cell the cast takes is Medium.
func (w *World) teleportEscape(i int, hostile []int, reach int64, needLiving bool) bool {
	e := w.entities[i]
	if !w.teleportReady(i) {
		return false
	}
	id := uint32(w.spellIDOfArm(teleportArm))
	if needLiving {
		// The flee lists hostiles within the block radius alone; with none
		// living the unit neither casts nor walks: it takes the idle planner,
		// which attacks the nearest hostile in range or stays. R2-ENGINE-3001.
		hostile = w.withdrawalHostiles(i, w.fleeSearchRadius(i))
		if !anyLiving(w, hostile) {
			w.idlePlanner(i)
			return true
		}
	}
	for _, c := range w.bookCasts {
		if c.Caster == e.ID && uint32(c.Spell) == id && c.Phase != bookApproach && c.Phase != bookRefused {
			return true
		}
	}
	tx, ty, ok := w.fleeCellAt(i, hostile, reach)
	if !ok {
		return false
	}
	kept, oldPending, dropped, hadDropped := w.escapeCastOrder(i, uint16(id), tx, ty)
	w.clearOrder(i)
	w.entities[i].clearAttackBetweenCycles()
	// A cast the cell admission refuses keeps the mana and leaves the caster
	// in place: the original issues it with no cell test (R2-ENGINE-1498).
	if w.castOrder(i, CastAt(e.ID, SpellID(id), CellPoint{X: tx, Y: ty})) {
		if kept.IsCastRow() {
			w.entities[i].PendingOrder = kept
		}
	} else {
		w.entities[i].PendingOrder = oldPending
		if hadDropped {
			w.queueBookCast(dropped)
		}
	}
	return true
}

// escapeCastOrder is the ordered cast of a computer mage as its escape leaves
// it: Teleport in place of its spell (R2-ENGINE-6290). old and dropped put the
// order back when the escape does not begin.
func (w *World) escapeCastOrder(i int, spell uint16, tx, ty int32) (kept, old PendingOrder, dropped bookCast, hadDropped bool) {
	e := &w.entities[i]
	old = e.PendingOrder
	if !w.computerControlledUnit(*e) {
		return PendingOrder{}, PendingOrder{}, bookCast{}, false
	}
	if old.IsCastRow() {
		kept = PendingOrder{Kind: old.Kind, Target: old.Target, Spell: spell, Stored: true}
		if kept.Kind == PendingCellCast {
			kept.Target, kept.X, kept.Y = 0, tx, ty
		}
		e.PendingOrder = PendingOrder{}
		return kept, old, bookCast{}, false
	}
	if old.Kind == PendingNone && !e.HasAttackTarget && !e.HasPendingAttackTarget {
		if k, ok := w.bookCastIndex(e.ID); ok {
			if c := w.bookCasts[k]; (c.Phase == bookApproach || c.Phase == bookRefused) && c.Retained {
				dropped, hadDropped = c, true
				w.bookCasts = append(w.bookCasts[:k], w.bookCasts[k+1:]...)
				kept = PendingOrder{Kind: PendingActorCast, Target: c.Target, Spell: spell, Stored: true}
				if c.AtCell {
					kept = PendingOrder{Kind: PendingCellCast, Spell: spell, X: tx, Y: ty, Stored: true}
				}
			}
		}
	}
	return kept, old, dropped, hadDropped
}

// idlePlanner is the idle planner's attack step: actor i takes an in-place
// attack order on the nearest hostile it sees within its attack range,
// turning without a step, or plans nothing. It is the standing acquisition.
// R2-ENGINE-3001, R2-ENGINE-501, R2-ENGINE-1018.
func (w *World) idlePlanner(i int) {
	// A human's unit under Retreat or Wimpy reaches the same flee body but
	// keeps the ordinary orders: the planner is the computer's own.
	if w.computerControlledUnit(w.entities[i]) {
		w.acquireStanding(i)
	}
}

// answerRefusedFlee ends a withdrawal move whose far search found no route by
// the command state's arm: an unlatched Move stands down, a patrol turns to its
// next point, any other unit picks again within reach (AI-ROUTE-045, AI-327,
// AI-929, R2-ENGINE-872, R2-ENGINE-2530).
func (w *World) answerRefusedFlee(i int) {
	if !w.fleeRefused(i) {
		return
	}
	answer := w.refusedRouteArm(i)
	w.clearOrder(i)
	if w.entities[i].AttackPhase != AttackReady {
		return
	}
	switch {
	case answer == walkArmPatrol:
		w.patrolRefusedTail(i)
	case answer == walkArmStandDown && !w.walkLatched(i):
		w.stopWalkOrder(i, false)
	case answer != walkArmNone:
		w.reacquireWithinReach(i)
	}
}

// walkLatched reports the saved order's command latch (AI-658).
func (w *World) walkLatched(i int) bool {
	o := w.savedOrder(w.entities[i].ID)
	return o != nil && (o.Raw[0x50]|o.Raw[0x51]|o.Raw[0x52]|o.Raw[0x53]) != 0
}

// shortOfMove reports a member of a Move Group short of its order's cell and
// not latched: the arm sends it on and never reaches the heal (AI-519, AI-1294).
func (w *World) shortOfMove(i int) bool {
	e := &w.entities[i]
	g, o := w.savedGroupFor(e.ID), w.savedOrder(e.ID)
	if g == nil || o == nil || w.savedRoute(g) != orderMove || w.walkLatched(i) {
		return false
	}
	to := o.walkCell()
	return to != (cell{}) && cellOf(e) != to
}

// fleeRefused reports whether the far search that serves actor i's destination
// comes back with no route to walk, by the same search the movement pass runs.
func (w *World) fleeRefused(i int) bool {
	e := w.entities[i]
	return w.fleeRefusedAt(i, e.TargetX, e.TargetY)
}

// fleeRefusedAt is fleeRefused for a destination the actor has not been given
// yet. A search that settles on the mover's own cell comes back empty and is
// refused; a request for the cell of a centred mover is not refused.
func (w *World) fleeRefusedAt(i int, tx, ty int32) bool {
	e := w.entities[i]
	if e.X == tx && e.Y == ty {
		// A request for the own cell starts no search: a centred mover returns
		// first, one between cells finishes its step (AI-1510, MOVE-424,
		// R2-ENGINE-3685).
		return false
	}
	s := tickRouteScratch(w)
	defer releaseRouteScratch(s)
	route, ok := w.searchRoute(s, i, terrainRelation, noWindow, w.farBudgetFor(i), settleOrdered, tx, ty)
	return !ok || len(route) == 0
}

// fleeTestRadius is the ring count of the flee test, the Wimpy test and the
// explicit Retreat search alike: the radius plus the profile's extra rings (10
// in the second game, R2-ENGINE-1440).
func (w *World) fleeTestRadius(i int) int64 { return w.fleeSearchRadius(i) + w.game.fleeSightExtra }

// fleeSearchRadius is the search radius of the withdrawal tests, the post's
// block and the Teleport arm's list: mover byte +0x08 (AI-690, R2-ENGINE-1438,
// R2-ENGINE-1440), held by an imported Mover or by the World's record, the
// constructor's 5 otherwise (AI-692).
func (w *World) fleeSearchRadius(i int) int64 {
	e := &w.entities[i]
	if m := w.motionFor(e.ID); m != nil {
		return int64(m.Mover[8])
	}
	if r := w.moverFor(e.ID); r != nil {
		return int64(r.Radius)
	}
	return int64(ConstructorSearchRadius)
}

// withdrawalHostiles collects the square block centred on actor i's anchor
// cell, the top-left cell of its footprint (AI-696), in entity order, and
// applies map presence, directional diplomacy and invisibility. It does not
// read sight, reach or route occupancy: the decoded collection is spatial and
// the route search belongs to the ordinary move that follows. Corpses are
// retained here; withdrawFrom owns the later positive-HP gate.
//
// In the first game the square lists the ground slot of each cell: a ground
// or ghost hostile once per footprint cell inside it, a flyer never (AI-697,
// AI-698). The second game lists the same way (R2-ENGINE-2871).
func (w *World) withdrawalHostiles(i int, radius int64) []int {
	self := w.entities[i]
	centre := cellOf(&self)
	hostiles, _ := w.foeCandidates(foeSweep{
		owner: self.Owner,
		skip:  func(ci int, _ *Entity) bool { return ci == i },
		keep:  func(ci int, _ *Entity) bool { return !w.withdrawalHidden(i, ci) },
	})
	var out []int
	for _, ci := range hostiles {
		out = w.withdrawListAppend(out, ci, centre, radius)
	}
	return out
}

// withdrawListAppend appends hostile ci once per footprint cell inside the
// square; a flyer is never listed. Both games list this way (AI-697,
// R2-ENGINE-2871).
func (w *World) withdrawListAppend(out []int, ci int, centre cell, radius int64) []int {
	w.eachGroundBodyCell(centre, ci, radius, func(cell) { out = append(out, ci) })
	return out
}

// eachGroundBodyCell yields each cell of actor ci's footprint inside the
// square about centre that he really entered (UNIT-740); a flier stands in no
// ground slot (AI-697).
func (w *World) eachGroundBodyCell(centre cell, ci int, radius int64, yield func(cell)) {
	c := &w.entities[ci]
	if c.Domain == DomainAir {
		return
	}
	eachFootprintCell(c.TokenSize, c.X, c.Y, edgeKeepAll, func(cx, cy int32) bool {
		if at := (cell{x: cx, y: cy}); centre.chebyshevTo(at) <= radius && w.enteredCell(ci, cx, cy) {
			yield(at)
		}
		return true
	})
}

// withdrawFrom replaces actor i's prior decision with an ordinary move three
// cells away from the mean position of the entire filtered list, provided at
// least one entry has positive HP (AI-RETREAT-273/274, amended AI-WITHDRAW-028).
// A corpse-only list uses ordinary acquisition instead. The
// arithmetic is signed 8.8 integer arithmetic: zero axes become +1, the larger
// axis receives the full three-cell displacement, the minor axis is truncated
// toward zero, and the resulting cell is clamped to the playable rectangle.
//
// Positions are the movers' fine positions (fleeCell).
//
// It reports whether it wrote the flee move; acquisition writes none.
func (w *World) withdrawFrom(i int, hostile []int) bool {
	for _, ci := range hostile {
		if w.entities[ci].Living() {
			return w.withdrawFromAny(i, hostile)
		}
	}
	w.acquireStanding(i)
	return false
}

// fleeCell is the cell the decoded arithmetic sends actor i to from the whole
// filtered list, or false for an empty list. It reads and writes no state.
// In the first game the actor is read at its raw position record, cell*256
// plus the sub-cell byte per axis, with no footprint centre: 0x80 standing on
// a cell, and the paid part of the accepted stride between cells (MOVE-174).
// The hostiles are read the same way, at their anchor points (AI-698), and the
// second game reads both the same way (R2-ENGINE-2878).
func (w *World) fleeCell(i int, hostile []int) (tx, ty int32, ok bool) {
	return w.fleeCellAt(i, hostile, 3)
}

// fleeCellAt is fleeCell with the displacement of cells cells in place of the
// walk's three.
func (w *World) fleeCellAt(i int, hostile []int, cells int64) (tx, ty int32, ok bool) {
	var sx, sy int64
	for _, ci := range hostile {
		fx, fy := w.fleePoint(w.entities[ci])
		sx += fx
		sy += fy
	}
	count := int64(len(hostile))
	if count == 0 {
		return 0, 0, false
	}

	mx, my := sx/count, sy/count
	px, py := w.fleePoint(w.entities[i])
	dx, dy := px-mx, py-my
	if dx == 0 {
		dx = 1
	}
	if dy == 0 {
		dy = 1
	}
	stride := cells * subCell
	if intmath.Abs(dx) >= intmath.Abs(dy) {
		px += sign64(dx) * stride
		py += stride * dy / intmath.Abs(dx)
	} else {
		py += sign64(dy) * stride
		px += stride * dx / intmath.Abs(dy)
	}
	return clampPlayable(px>>8, int64(w.bounds.Width)), clampPlayable(py>>8, int64(w.bounds.Height)), true
}

// fleePoint is where the flee pick reads e: its raw position record, with no
// footprint centre, in both games (MOVE-174, R2-ENGINE-2878).
func (w *World) fleePoint(e Entity) (int64, int64) {
	x, y := w.savedProjectileTargetPoint(e)
	return int64(x), int64(y)
}

// moverFinePoint is e's centre on the 8.8 grid. A mover of side n stores its
// footprint's top-left cell and a sub-cell offset, and the centre the range,
// edge-gap, bearing and picker B readers take is that corner plus (n-1)*128
// per axis (MOVE-087, MOVE-175, MOVE-230). The corner is the retained current motion of a loaded actor, the
// accepted stride's paid steps for an actor between cells, and the cell centre
// (0x80 on both axes) for one standing on a cell.
func (w *World) moverFinePoint(e Entity) (int64, int64) {
	x, y := w.savedProjectileTargetPoint(e)
	half := (int64(footprintSide(e.TokenSize)) - 1) * 128
	return int64(x) + half, int64(y) + half
}

// The fixed-radius automatic arm has no positive-HP gate. Both helpers sum
// the whole list. DIV-575 bounds the custom dense-list divisor and cell model.
// It reports whether it wrote the flee move.
func (w *World) withdrawFromAny(i int, hostile []int) bool {
	tx, ty, ok := w.fleeCell(i, hostile)
	if !ok {
		w.acquireStanding(i)
		return false
	}
	w.cancelTurnForTargetChange(i, tx, ty)
	w.clearOrder(i)
	e := &w.entities[i]
	// The helpers write only an ordinary pending move; they touch neither the
	// attack target nor the cycle's progress (AI-WITHDRAW-028, AI-RETREAT-274).
	e.clearAttackBetweenCycles()
	e.clearGroupSpeed()
	e.TargetX = tx
	e.TargetY = ty
	e.HasTarget = true
	// The flight writes a pending move over the order record and leaves the
	// command state, so a player's cast order stands and a drawn one, which
	// the record alone holds, ends (AI-487, AI-521, AI-763, R2-ENGINE-1419).
	if !w.walksToCast(*e) {
		w.endRetainedCast(i)
	}
	return true
}

// withdrawalHidden reports a hostile the withdrawal list drops for being
// invisible: it is kept while a living member of the unit's Group detects it,
// with no terrain sight asked (AI-815, R2-ENGINE-1879).
func (w *World) withdrawalHidden(i, target int) bool {
	self := &w.entities[i]
	members := w.groupLivingMembers(self.Owner, effectiveGroup(self))
	return !w.perceives(perception{purpose: perceiveGroup, members: members, target: target, detect: detectEdge})
}
