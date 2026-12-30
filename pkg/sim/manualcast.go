package sim

// Manual book commands retain logical progress (AI-356). Other action
// replacements keep DIV-1015.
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

type manualCastStep uint8

const (
	castStepRefused manualCastStep = iota
	castStepApproaches
	castStepContinues
	castStepOwned
	castStepScrollNotDropped
	castStepStrikeWaits
	castStepBegins
)

// manualCastPolicy states how a manual-cast entry walks its gates: the setter
// drops a queued scroll and sends an approach cast through the same queue path,
// while execution enters an approach directly and may receive an installed row.
type manualCastPolicy struct {
	installed        bool
	dropQueuedScroll bool
	approachNow      bool
}

func (w *World) manualCastStepOf(i int, c Command, p manualCastPolicy) (manualCastStep, castRequest) {
	asked := manualRequestOf(i, c)
	asked.aim.standing = p.approachNow
	r, refusal := asked, "caster off map"
	if p.installed {
		r = w.castRowRequest(i, c)
		r.aim.installed = true
		refusal = w.castRefusal(r, false)
		if isManaRefusal(refusal) && w.walksToCast(w.entities[i]) {
			return castStepApproaches, r
		}
	} else if !w.entities[i].OffMap {
		refusal = w.castRefusal(r, false)
	}
	if refusal != "" {
		if !w.castParks(asked) {
			return castStepRefused, r
		}
		if p.approachNow {
			if w.manualCastOwned(c) {
				return castStepOwned, r
			}
			if w.castStrikeWaits(r, "") {
				return castStepStrikeWaits, r
			}
			return castStepApproaches, r
		}
	}
	if p.dropQueuedScroll && !w.dropQueuedScroll(i) {
		return castStepScrollNotDropped, r
	}
	if w.manualCastContinues(c) {
		return castStepContinues, r
	}
	if w.manualCastOwned(c) {
		return castStepOwned, r
	}
	if !w.cancelScroll(i) {
		return castStepScrollNotDropped, r
	}
	// A step between two cells completes, a loaded one too (MOVE-199): the
	// cast waits for its end like one behind a strike, and the figure is
	// never moved to the cell centre.
	if w.castStrikeWaits(r, "") || w.entities[i].Transit != 0 || w.savedStepActive(c.Entity) {
		return castStepStrikeWaits, r
	}
	return castStepBegins, r
}

// orderManualCast is the setter of the book cast command c: it ends the walk
// and the attack between two strikes, and stores the cast behind the strike,
// step or paid cast that runs. The group pass reads it (storeOrder), and
// takePendingOrder installs it in the unit's own step and begins it in the next.
func (w *World) orderManualCast(i int, c Command) bool {
	if c.Kind == KindCast {
		if at, ok := w.heldCorpseCell(EntityID(uint32(c.X)), int64(c.Y)); ok {
			c = CastAt(c.Entity, SpellID(c.Y), at)
		}
	}
	step, _ := w.manualCastStepOf(i, c, manualCastPolicy{dropQueuedScroll: true})
	switch step {
	case castStepRefused, castStepScrollNotDropped:
		return false
	case castStepContinues:
		if w.entities[i].PendingOrder.IsCastRow() {
			w.entities[i].PendingOrder = PendingOrder{}
		}
		return true
	case castStepOwned:
		w.castAfterWindUp(i, c)
	case castStepStrikeWaits:
		w.castAfterStrike(i, c)
	case castStepBegins:
		e := &w.entities[i]
		w.invalidateActorMotion(c.Entity, "manual cast supersedes original movement")
		e.Retreat = RetreatContinuation{}
		e.clearAttack()
		e.clearStride()
		e.clearTurn()
		e.clearGroupSpeed()
		w.castAfterStrike(i, c)
	default:
		return false
	}
	w.storeOrder(i, c)
	return true
}

// castRowRequest is the pending book cast c of unit i asked again. A player's
// order asks no more of its target's state (handCast).
func (w *World) castRowRequest(i int, c Command) castRequest {
	r := manualRequestOf(i, c)
	r.aim.anyState, r.aim.standing = w.walksToCast(w.entities[i]), true
	return r
}

// castRowReaches reports the pending book cast c of unit i in the range of its
// spell: the unit's step then installs it, else it begins the approach
// (AI-489, MAGIC-340, R2-ENGINE-543).
func (w *World) castRowReaches(i int, c Command) bool {
	r := w.castRowRequest(i, c)
	r.sightUnasked = true
	return !isRangeRefusal(w.castRefusal(r, false))
}

// installApproachedCast is the idle step of a player's book cast that has
// walked into reach: its record becomes the admitted row of a cast ordered in
// reach, and the next step begins it wherever the target went (AI-489,
// MAGIC-310, R2-ENGINE-543).
func (w *World) installApproachedCast(i, book int) {
	c := w.bookCasts[book]
	w.bookCasts = append(w.bookCasts[:book], w.bookCasts[book+1:]...)
	e := &w.entities[i]
	if e.PendingOrder = pendingCast(c.command()); w.pendingOrderReady(i) {
		e.PendingOrder.RowAdmitted, e.AdmittedBookSpell = true, c.Spell
	}
	w.standCaster(i, c)
}

// command is the player's order a book cast record holds.
func (c bookCast) command() Command {
	if c.AtCell {
		return CastAt(c.Caster, SpellID(c.Spell), CellPoint{X: c.X, Y: c.Y})
	}
	return Cast(c.Caster, c.Target, SpellID(c.Spell))
}

// beginManualCast begins the book cast c names once the unit has read it: the
// wind-up in reach, else the approach. An installed cast begins its wind-up
// without a second test of reach, and only its mana can still hold it.
func (w *World) beginManualCast(i int, c Command, installed bool) bool {
	step, r := w.manualCastStepOf(i, c, manualCastPolicy{installed: installed, approachNow: true})
	switch step {
	case castStepRefused, castStepScrollNotDropped:
		return false
	case castStepApproaches:
		return w.beginCastApproach(i, c, false)
	case castStepContinues:
		if w.entities[i].PendingOrder.IsCastRow() {
			w.entities[i].PendingOrder = PendingOrder{}
		}
		return true
	case castStepOwned:
		return w.castAfterWindUp(i, c)
	case castStepStrikeWaits:
		return w.castAfterStrike(i, c)
	case castStepBegins:
		// The cast ends every order before it, an attack too: the unit stands, and
		// its group pass picks the nearest enemy in reach (AI-1853, R2-ENGINE-5935).
		w.clearActorCast(i)
		w.clearOrder(i)
		w.invalidateActorMotion(c.Entity, "manual cast supersedes original movement")
		e := &w.entities[i]
		e.PendingOrder = PendingOrder{}
		e.Retreat = RetreatContinuation{}
		e.clearAttack()
		e.clearTransit()
		e.clearStride()
		e.clearTurn()
		e.clearGroupSpeed()
		w.commandGroup([]int{i}, orderNone, cell{})
		w.acquireInPlace(i)
		w.syncSavedActorCommand(i)
		w.syncSavedPost(i)
		return w.beginBookCast(i, r.aim, r.spell, false)
	}
	return false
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
// then (takePendingOrder), in reach or as an approach.
func (w *World) castAfterStrike(i int, c Command) bool {
	e := &w.entities[i]
	w.clearActorCast(i)
	w.clearOrder(i)
	e.clearPendingAttack()
	e.PendingOrder = pendingCast(c)
	w.commandGroup([]int{i}, orderNone, cell{})
	w.acquireInPlace(i)
	w.syncSavedActorCommand(i)
	w.syncSavedPost(i)
	return true
}

// castOrder starts the cast an order names once no step and no strike stands
// before it: the turn, the wind-up, the release and the recovery follow. A
// player's cast and the automatic cast both start here.
func (w *World) castOrder(i int, c Command) bool {
	r := manualRequestOf(i, c)
	return w.beginBookCast(i, r.aim, r.spell, false)
}

// castAfterWindUp keeps a manual cast as the caster's next order while a paid
// wind-up runs (AI-356, AI-354). The pending row runs after the release
// (takePendingOrder).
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
	r, ok := w.manualCastRequest(c)
	return ok && w.castParks(r)
}

func (w *World) castParks(r castRequest) bool {
	i := r.caster
	if w.entities[i].OffMap {
		return false
	}
	if w.computerControlledUnit(w.entities[i]) {
		r.sightUnasked = true
		return !r.aim.atCell && w.orderedTeleport(w.entities[i], r.aim.target, uint16(r.spell)) &&
			isRangeRefusal(w.castRefusal(r, false))
	}
	refusal := w.castRefusal(r, false)
	waits := w.walksToCast(w.entities[i])
	parked := isRangeRefusal(refusal) || waits && isManaRefusal(refusal)
	if !r.aim.atCell {
		parked = parked || isSightRefusal(refusal) && w.ownerSees(w.entities[i].Owner, r.aim.target)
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
// arms the cast; stepBookCast starts it when the target is in reach. repeats
// marks the Heal of the group pass, whose caster keeps his Group (AI-1259).
func (w *World) beginCastApproach(i int, c Command, repeats bool) bool {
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
	rec.Repeats = repeats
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
// ask for its mana again (MAGIC-541, R2-ENGINE-7860). The group
// pass's Heal leaves the caster its Group and asks on (AI-1259).
func (w *World) waitForMana(i int, c *bookCast) {
	if c.Repeats {
		w.clearOrder(i)
	} else {
		w.standCaster(i, *c)
	}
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
	if !w.castApproachPursues(e) || w.walkingCast(i, c) {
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
