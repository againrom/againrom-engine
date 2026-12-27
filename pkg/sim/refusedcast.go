package sim

// walkingCast reports a player's own cast order c of actor i. The original
// holds it in command state 13 or 14, which a refused way leaves standing; a
// creature's drawn cast and a defender's heal stand in another state.
func (w *World) walkingCast(i int, c bookCast) bool {
	e := w.entities[i]
	if c.Retained && !c.AtCell && (c.Phase == bookRefused || !e.HasAttackTarget) && w.orderedTeleport(e, c.Target, c.Spell) {
		return true
	}
	// Beside a refused order a victim is the caster's pick, not a pursuit.
	return c.Retained && !w.computerControlledUnit(e) && !w.escortHeals(e, c) &&
		(c.Phase == bookRefused || !w.castApproachPursues(e))
}

// handCast reports a player's cast at a unit in force, which asks nothing of
// its target's life or place: the caster walks to the target's last cell and
// casts there once (MAGIC-949, AI-1599).
func (w *World) handCast(i int, c bookCast) bool {
	return i >= 0 && !c.Complete && (w.walkingCast(i, c) || c.Phase == bookCharging && w.walksToCast(w.entities[i]))
}

// strikesTorn reports a spell that still acts where a torn-down body lies: an
// area on its cell, or a shot whose damage the body takes (damageTornBody).
func strikesTorn(rule SpellRule) bool {
	arm := spellArmOf(rule.arm())
	return rule.Area || rule.Damaging && rule.Delivery == 2 && !arm.drain && !arm.prismatic
}

// refuseCastApproach answers a refused way of a player's armed cast in both
// games: the pending kind becomes 0, the order stays, and the caster picks a
// victim within its reach (AI-1296, R2-ENGINE-3687). It reports whether actor
// i held such a cast.
func (w *World) refuseCastApproach(i int) bool {
	s := w.orderStateAt(i)
	if !s.approaching() || !w.walkingCast(i, w.bookCasts[s.bookAt]) {
		return false
	}
	if w.bookCasts[s.bookAt].Repeats && w.walksToCast(w.entities[i]) {
		// The group pass's Heal keeps its Group, whose next pass asks again.
		w.dropCastApproach(i)
		w.answerRefusedRoute(i, refusedWalk)
		return true
	}
	w.bookCasts[s.bookAt].Phase = bookRefused
	if g := w.savedGroupFor(w.entities[i].ID); g == nil || g.AI[0x20] != orderNone {
		// The approach walked in a Move Group; the original's caster stands in
		// one of order 0, whose pass asks for the cast again.
		w.standCaster(i, w.bookCasts[s.bookAt])
	}
	w.answerRefusedRoute(i, refusedWalk)
	return true
}

// castStands reports a player's armed cast with no walk: the retry found its
// target in range, and the cast starts at the next step.
func (w *World) castStands(i int) bool {
	s := w.orderStateAt(i)
	return s.approaching() && !w.entities[i].HasTarget && w.walkingCast(i, w.bookCasts[s.bookAt])
}

// walkEndedShort reports that the walk of a player's armed cast is over with
// no other order in its place.
func (w *World) walkEndedShort(i int, c bookCast) bool {
	e := &w.entities[i]
	return w.walkingCast(i, c) && !e.HasTarget && !e.HasAttackTarget && e.Transit == 0 && !w.refusedCastEnded(i, c)
}

// refusedCastEnded reports that a player's cast order may not be asked for
// again: its target is gone, or another order took the caster. The walk of a
// flight is no order.
func (w *World) refusedCastEnded(i int, c bookCast) bool {
	e := &w.entities[i]
	if !w.walkingCast(i, c) || !c.AtCell && indexOfEntity(w.entities, c.Target) < 0 {
		return true
	}
	g := w.savedGroupFor(e.ID)
	return g == nil || g.AI[0x20] != orderNone && g.AI[0x20] != orderMove ||
		e.HasTarget && !w.flightHoldsCast(i, c) || w.holdsOrderedVictim(*e) || w.holdsOrderedStructure(*e) ||
		e.PendingOrder.Kind != PendingNone || w.usingStructure(e.ID)
}

// retryRefusedCast is the arm of command states 13 and 14 in the pass over a
// Group of order 0, once in 16 ticks: it stores the pending kind of a refused
// cast again (AI-1296, MAGIC-253, R2-ENGINE-3687, R2-ENGINE-2590). The range
// test comes before the approach: in range the cast waits for its start and no
// way is searched (MAGIC-239, R2-ENGINE-543). A strike the caster picked
// meanwhile ends first. It reports whether the arm answers for actor i.
func (w *World) retryRefusedCast(i int) bool {
	s := w.orderStateAt(i)
	if !s.approaching() && !s.refused() || !w.walkingCast(i, w.bookCasts[s.bookAt]) {
		return false
	}
	c := &w.bookCasts[s.bookAt]
	if s.approaching() || w.refusedCastEnded(i, *c) {
		return s.approaching()
	}
	e := &w.entities[i]
	if !e.atLoadTurn() || e.Transit != 0 {
		order := Cast(e.ID, c.Target, SpellID(c.Spell))
		if c.AtCell {
			order = CastAt(e.ID, SpellID(c.Spell), CellPoint{X: c.X, Y: c.Y})
		}
		w.dropCastApproach(i)
		e.clearPendingAttack()
		e.PendingOrder = pendingCast(order)
		return true
	}
	if !c.AtCell {
		t := &w.entities[indexOfEntity(w.entities, c.Target)]
		c.X, c.Y = t.X, t.Y
	}
	e.clearAttack()
	w.clearOrder(i)
	c.Phase = bookApproach
	switch refusal := w.approachRefusal(i, *c); {
	case w.approachWalksOn(i, refusal):
		w.walkToCell(i, c.X, c.Y, false)
	case isManaRefusal(refusal):
		w.holdForMana(i, c)
	}
	w.syncSavedDestination(i)
	return true
}

func (w *World) spellReleasesAt(target Entity, rule SpellRule) bool {
	return w.spellActsOn(target, rule) || strikesTorn(rule)
}
