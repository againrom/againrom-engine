package sim

// Manual book commands retain logical progress (AI-356). Other action
// replacements keep DIV-1015; ordered unit-cast resume keeps DIV-1544.
func (w *World) manualCastRefusal(c Command) string {
	i := indexOfEntity(w.entities, c.Entity)
	if i < 0 {
		return "caster absent"
	}
	if w.entities[i].OffMap {
		return "caster off map"
	}
	if c.Kind != KindCast && c.Kind != KindCastAt {
		return "not a manual cast"
	}
	return w.castRefusal(manualRequestOf(i, c), false)
}

// manualRequestOf is the book command c of the caster at index i as a cast
// request: a unit cast names its target in X and its spell in Y.
func manualRequestOf(i int, c Command) castRequest {
	if c.Kind == KindCastAt {
		return castRequest{issuer: castManual, caster: i, spell: uint32(c.Spell), aim: castAim{x: c.X, y: c.Y, atCell: true}}
	}
	return castRequest{issuer: castManual, caster: i, spell: uint32(c.Y), aim: castAim{target: EntityID(uint32(c.X))}}
}

// manualCastRequest is manualRequestOf for the command's own caster, and
// false for an absent caster or a command that is no book cast.
func (w *World) manualCastRequest(c Command) (castRequest, bool) {
	i := indexOfEntity(w.entities, c.Entity)
	if i < 0 || c.Kind != KindCast && c.Kind != KindCastAt {
		return castRequest{}, false
	}
	return manualRequestOf(i, c), true
}

// manualCastOwned reports a cast that keeps the caster against the book
// command c: the manual row keeps a paid wind-up.
func (w *World) manualCastOwned(c Command) bool {
	r, ok := w.manualCastRequest(c)
	return ok && w.castOwned(r)
}

// Do not release an old book or scroll on the same tick that a valid manual
// replacement arrives. Commands still execute in their ordinary slice order.
func (w *World) manualActionInterruptions(cmds []Command) map[EntityID]bool {
	var interrupted map[EntityID]bool
	for _, c := range cmds {
		admitted := (c.Kind == KindCast || c.Kind == KindCastAt) && !w.manualCastOwned(c) && (w.manualCastRefusal(c) == "" && !w.manualCastContinues(c) || w.manualCastApproach(c))
		if c.Kind == KindUseStructure {
			i := indexOfEntity(w.entities, c.Entity)
			admitted = w.validStructureUse(i, StructureID(uint32(c.X))) && !w.castHolds(i, waitStructureUse)
			if admitted {
				if i >= 0 && w.orderState(&w.entities[i]).scrollPending() {
					// Refund admission can fail in source containers. Probe an
					// isolated candidate so a refused click keeps the old release.
					n := w.sourceMutationCopy(i)
					admitted = n.cancelScroll(i)
				}
			}
		}
		if admitted {
			if interrupted == nil {
				interrupted = make(map[EntityID]bool)
			}
			interrupted[c.Entity] = true
		}
	}
	return interrupted
}

func (w *World) beginManualCast(i int, c Command) bool {
	r := manualRequestOf(i, c)
	if w.manualCastRefusal(c) != "" {
		if !w.manualCastApproach(c) {
			return false
		}
		if w.manualCastOwned(c) {
			return w.castAfterWindUp(i, c)
		}
		if w.castStrikeWaits(r, "") {
			return w.castAfterStrike(i, c)
		}
		return w.beginCastApproach(i, c)
	}
	if w.manualCastContinues(c) {
		if w.entities[i].PendingOrder.IsCastRow() {
			w.entities[i].PendingOrder = PendingOrder{}
		}
		return true
	}
	if w.manualCastOwned(c) {
		return w.castAfterWindUp(i, c)
	}
	if !w.cancelScroll(i) {
		return false
	}
	// A step between two cells completes, a loaded one too (MOVE-199): the
	// cast waits for its end like one behind a strike, and the figure is
	// never moved to the cell centre.
	if w.castStrikeWaits(r, "") || w.entities[i].Transit != 0 || w.savedStepActive(c.Entity) {
		return w.castAfterStrike(i, c)
	}
	// At progress zero a unit cast retains the player's separate attack endpoint
	// for resume. Cell casts and stance-selected victims keep acquire-in-place.
	resumes := c.Kind == KindCast && w.holdsOrderedVictim(w.entities[i])
	w.clearActorCast(i)
	w.clearOrder(i)
	w.invalidateActorMotion(c.Entity, "manual cast supersedes original movement")
	e := &w.entities[i]
	e.PendingOrder = PendingOrder{}
	e.Retreat = RetreatContinuation{}
	if resumes {
		e.AttackPhase, e.AttackCountdown = AttackReady, 0
	} else {
		e.clearAttack()
	}
	e.clearTransit()
	e.clearStride()
	e.clearTurn()
	e.clearGroupSpeed()
	if !resumes {
		w.commandGroup([]int{i}, orderNone, cell{})
		w.acquireInPlace(i)
		w.syncSavedActorCommand(i)
		w.syncSavedPost(i)
	}
	return w.castOrder(i, c)
}

// pendingCast is the pending row of the book cast command c.
func pendingCast(c Command) PendingOrder {
	if c.Kind == KindCastAt {
		return PendingOrder{Kind: PendingCellCast, Spell: c.Spell, X: c.X, Y: c.Y}
	}
	return PendingOrder{Kind: PendingActorCast, Target: EntityID(uint32(c.X)), Spell: uint16(c.Y)}
}

// castAfterStrike keeps a manual cast as the caster's next order while a
// strike or a step between two cells ends; the pending row runs the click again
// then (takePendingOrders), in reach or as an approach.
func (w *World) castAfterStrike(i int, c Command) bool {
	e := &w.entities[i]
	resumes := c.Kind == KindCast && w.holdsOrderedVictim(*e)
	w.clearActorCast(i)
	w.clearOrder(i)
	e.clearPendingAttack()
	e.PendingOrder = pendingCast(c)
	e.PendingOrder.RowAdmitted = w.pendingLogicalProgress(i) == 0
	if e.PendingOrder.RowAdmitted {
		e.AdmittedBookSpell = e.PendingOrder.Spell
	}
	if !resumes {
		w.commandGroup([]int{i}, orderNone, cell{})
		w.acquireInPlace(i)
		w.syncSavedActorCommand(i)
		w.syncSavedPost(i)
	}
	return true
}

// castOrder starts the cast an order names once no step and no strike stands
// before it: the turn, the wind-up, the release and the recovery follow. A
// player's cast and the automatic cast both start here.
func (w *World) castOrder(i int, c Command) bool {
	if c.Kind == KindCastAt {
		return w.beginBookSpellAt(i, c.X, c.Y, uint32(c.Spell))
	}
	return w.beginBookSpellOnce(i, EntityID(uint32(c.X)), uint32(c.Y))
}

// castAfterWindUp keeps a manual cast as the caster's next order while a paid
// wind-up runs (AI-356, AI-354). The pending row runs after the release
// (takePendingOrders).
func (w *World) castAfterWindUp(i int, c Command) bool {
	w.entities[i].PendingOrder = pendingCast(c)
	return true
}

// manualCastContinues reports a click that repeats the cast still winding up
// (castRepeats).
func (w *World) manualCastContinues(c Command) bool {
	r, ok := w.manualCastRequest(c)
	return ok && w.castRepeats(r)
}

// manualCastApproach reports a player's book cast refused for reach or mana
// alone, or at an invisible unit that a unit of its player detects and the
// caster does not (castSight). The original's setter parks it, its executor
// walks the caster into reach and its admission tests no sight (MAGIC-340,
// MAGIC-239, MAGIC-348); here the order walks and casts once the spell's range
// covers the target (approachRefusal).
func (w *World) manualCastApproach(c Command) bool {
	i := indexOfEntity(w.entities, c.Entity)
	if i < 0 || w.computerControlledUnit(w.entities[i]) {
		return false
	}
	refusal := w.manualCastRefusal(c)
	r := manualRequestOf(i, c)
	waits := w.walksToCast(w.entities[i])
	parked := isRangeRefusal(refusal) || waits && isManaRefusal(refusal)
	if c.Kind == KindCast {
		parked = parked || isSightRefusal(refusal) && w.ownerSees(w.entities[i].Owner, EntityID(uint32(c.X)))
	}
	rest := w.castRefusal(r, true)
	return parked && (rest == "" || waits && isManaRefusal(rest))
}

// walksToCast reports a caster whose retained book cast is its human player's
// own order, not a creature's (MAGIC-340).
func (w *World) walksToCast(e Entity) bool {
	return w.HumanOwner(e.Owner) && !w.computerControlledUnit(e) && !e.hasCreatureSpells()
}

// ownerSees reports whether a living unit of owner sees the entity id.
func (w *World) ownerSees(owner uint32, id EntityID) bool {
	side := w.observersOf(owner, func(_ int, e *Entity) bool { return e.Owner == owner })
	return w.perceives(perception{purpose: perceiveCast, set: &side, target: indexOfEntity(w.entities, id)})
}

// beginCastApproach replaces the caster's order with a walk into reach and
// arms the cast; stepBookCasts starts it when the target is in reach.
func (w *World) beginCastApproach(i int, c Command) bool {
	if !w.cancelScroll(i) || w.castStrikeWaits(manualRequestOf(i, c), "") || w.stoneCursed(i) {
		return false
	}
	// clearOrder lets a loaded step finish as the walk does (MOVE-199,
	// R2-ENGINE-926).
	w.clearActorCast(i)
	w.clearOrder(i)
	e := &w.entities[i]
	e.Retreat = RetreatContinuation{}
	e.clearAttack()
	e.clearTurn()
	rec := bookCast{Caster: e.ID, Spell: c.Spell, X: c.X, Y: c.Y, AtCell: true, Retained: true}
	if c.Kind == KindCast {
		t := w.entities[indexOfEntity(w.entities, EntityID(uint32(c.X)))]
		rec = bookCast{Caster: e.ID, Target: t.ID, Spell: uint16(c.Y), X: t.X, Y: t.Y, Retained: true}
	}
	if isManaRefusal(w.approachRefusal(i, rec)) {
		w.waitForMana(i, &rec)
	} else if !w.armCastApproach(i, &rec, rec.Target, false) {
		return false
	}
	if !w.queueBookCast(rec) {
		return false
	}
	w.entities[i].AdmittedBookSpell = rec.Spell
	w.syncSavedActorCommand(i)
	w.syncSavedPost(i)
	return true
}

// waitForMana stands a player's caster in reach of its aim and lets the cast
// ask for its mana again on three passes (MAGIC-340, MAGIC-541).
func (w *World) waitForMana(i int, c *bookCast) {
	w.standCaster(i, *c)
	w.holdForMana(i, c)
}

// holdForMana is waitForMana for a caster that already stands.
func (w *World) holdForMana(i int, c *bookCast) {
	c.Phase, c.Remaining, c.Progress, c.Complete = bookPending, 0, 0, true
	w.turnToCastAim(i, c.Target, c.AtCell, c.X, c.Y)
}

// approachHeld reports that the order which armed an approach still stands: a
// pursuing caster's attack on its victim, or a walking caster's walk.
func (w *World) approachHeld(i int, c bookCast) bool {
	e := w.entities[i]
	if !w.castApproachPursues(e) {
		return !e.HasAttackTarget && e.HasTarget
	}
	_, kind, ok := w.orderVictim(e)
	if !ok {
		return c.AtCell && e.HasTarget && e.TargetX == c.X && e.TargetY == c.Y
	}
	return kind == AttackTargetUnit
}

// approachWalksOn reports a refusal an armed approach walks on through: reach,
// and for a walking caster the target's sight. The original's executor gate
// tests facing and reach and its admission no sight (MAGIC-340, MAGIC-348).
func (w *World) approachWalksOn(i int, refusal string) bool {
	return isRangeRefusal(refusal) || isSightRefusal(refusal) && !w.castApproachPursues(w.entities[i])
}

// standCaster ends the walk of the caster of c and leaves it standing in
// place, as the cast install stands the member (MAGIC-340). A defender
// healing its charge goes on defending it.
func (w *World) standCaster(i int, c bookCast) {
	w.clearOrder(i)
	if w.escortHeals(w.entities[i], c) {
		return
	}
	w.commandGroup([]int{i}, orderNone, cell{})
	w.acquireInPlace(i)
	w.syncSavedActorCommand(i)
	w.syncSavedPost(i)
}
