package sim

// A CAST REQUEST AND THE BUSY RULE IT MEETS. Every cast issuer builds a
// castRequest and asks this file what the caster's current action does to it:
// the answer is the issuer's row in castBusyRows, not a branch in the issuer.
// What a refused, queued or held request does next is the issuer's own order
// (a pending row, an armed approach, a pending scroll). Every action that is
// not a cast and waits for one asks castHolds. No row differs between the two
// games; the games' differences around a cast stay gameProfile fields
// (creatureAim).

// castIssuer names who asks for a cast.
type castIssuer uint8

const (
	// castManual is the player's book command, its pending row and the
	// read-only admission explanation the front end asks.
	castManual castIssuer = iota
	castScroll
	// castScript is the mission script's temporary caster: no actor casts.
	castScript
	// castCreature is a creature's class-slot draw in the engage pass.
	castCreature
	// castEngage is a computer mage's full-book draw in the engage pass.
	castEngage
	// castAuto is the escort heal's verdict. The automatic sweep and the
	// support cast ask castBeginRefusal, the same fresh guard, as they begin.
	castAuto
	// castRetained is a retained book order asked again at its approach or
	// its release.
	castRetained
	castIssuerCount
)

// castGate is the action guard a request's admission asks.
type castGate uint8

const (
	// gateNone asks none: the issuer ends the caster's action itself first.
	gateNone castGate = iota
	// gateFresh is actorActionBusy: a new spell may not begin.
	gateFresh
	// gateRetained is retainedCastBusy: the caster's own retained record is
	// not counted.
	gateRetained
)

// castOwned is what a cast that already owns the caster does to a request.
type castOwned uint8

const (
	// ownedPasses asks nothing: the admission's guard decides, or no actor
	// casts.
	ownedPasses castOwned = iota
	// ownedQueues lets the request wait as the caster's next order behind any
	// cast that owns the caster, its recovery included; the issuer holds the
	// waiting request in its own record.
	ownedQueues
	// ownedReplaces rewrites the retained order the cast in flight carries
	// with the request's spell; a request of no spell ends it (AI-376).
	ownedReplaces
	// ownedQueuesBehindPaid keeps a paid wind-up and lets the request wait as
	// the caster's next order; any other cast the issuer replaces itself
	// (AI-356, AI-354).
	ownedQueuesBehindPaid
)

// castStrike is what a loaded strike does to a request.
type castStrike uint8

const (
	// strikePasses asks nothing: the admission's guard refuses it.
	strikePasses castStrike = iota
	// strikeQueues lets the request wait as the next order while the old
	// strike is retained (retainsOldStrike).
	strikeQueues
	// strikeHolds keeps a cast that admission refused for the strike alone
	// armed until the strike ends (strikeHoldsCast).
	strikeHolds
)

// castReaim is how a replacing request aims the retained order.
type castReaim uint8

const (
	reaimNone castReaim = iota
	// reaimSlot aims by the drawn spell's arm (creatureAimOperands).
	reaimSlot
	// reaimVictim aims at the victim itself (victimAimOperands).
	reaimVictim
)

// castBusyRow is one issuer's busy policy.
type castBusyRow struct {
	gate castGate
	// manaWaits lets admission accept a cast the caster cannot yet pay for:
	// the order waits for the mana.
	manaWaits bool
	owned     castOwned
	// repeatRunsOn makes a request repeating the wind-up in progress no new
	// order: the wind-up runs on without a restart.
	repeatRunsOn bool
	strike       castStrike
	reaim        castReaim
}

// castBusyRows is every issuer's busy policy. The scroll and the script use
// no book admission, so their gate is none; a script cast has no caster and
// meets no busy rule.
var castBusyRows = [castIssuerCount]castBusyRow{
	castManual:   {gate: gateNone, owned: ownedQueuesBehindPaid, repeatRunsOn: true, strike: strikeQueues},
	castScroll:   {gate: gateNone, owned: ownedQueues, strike: strikeQueues},
	castScript:   {},
	castCreature: {gate: gateFresh, manaWaits: true, owned: ownedReplaces, strike: strikeHolds, reaim: reaimSlot},
	castEngage:   {gate: gateFresh, manaWaits: true, owned: ownedReplaces, strike: strikeHolds, reaim: reaimVictim},
	castAuto:     {gate: gateFresh},
	castRetained: {gate: gateRetained, strike: strikeHolds},
}

// castAim is where a request casts: the target actor, or the cell of a cast
// at a cell. victim is the unit an engage draw is made against, from which a
// replacing draw aims the retained order.
type castAim struct {
	target EntityID
	x, y   int32
	atCell bool
	victim EntityID
	// anyState drops the test of the target's state (handCast).
	anyState bool
	// installed drops the tests of range and sight: the step that installed
	// the cast has passed them (AI-489, MAGIC-340, R2-ENGINE-926).
	installed bool
}

// castRequest is one issue of a cast. caster is the caster's entity index;
// paid marks a retained record whose cost was spent, which admission lets
// wait for no mana.
type castRequest struct {
	issuer castIssuer
	caster int
	spell  uint32
	aim    castAim
	paid   bool
	// sightUnasked keeps the range test and drops the sight test: a
	// player's book order walking into reach (approachRefusal).
	sightUnasked bool
}

func (r castRequest) row() castBusyRow { return castBusyRows[r.issuer] }

// retainedRequest is a retained book record asked again.
func retainedRequest(ci int, c bookCast) castRequest {
	return castRequest{issuer: castRetained, caster: ci, spell: uint32(c.Spell),
		aim: castAim{target: c.Target, x: c.X, y: c.Y, atCell: c.AtCell}, paid: c.Paid}
}

// castOwned reports that a cast already owning the caster keeps it against
// r, under r's row. A replacing row rewrites the retained order's operands
// first. A refused or queued request goes on as its issuer orders.
func (w *World) castOwned(r castRequest) bool {
	switch r.row().owned {
	case ownedQueues:
		return w.actorCastBusy(r.caster)
	case ownedReplaces:
		if !w.actorCastBusy(r.caster) {
			return false
		}
		w.replaceRetainedCast(r)
		return true
	case ownedQueuesBehindPaid:
		return w.orderStateAt(r.caster).paidWindUp()
	}
	return false
}

// castRepeats reports a request that repeats the cast still winding up: the
// same spell at the same unit or cell. It is no new order, so the wind-up
// runs on without a restart and a cast queued behind it is dropped.
func (w *World) castRepeats(r castRequest) bool {
	if !r.row().repeatRunsOn {
		return false
	}
	s := w.orderStateAt(r.caster)
	if !s.charging() {
		return false
	}
	b := w.bookCasts[s.bookAt]
	if r.aim.atCell {
		return b.AtCell && uint32(b.Spell) == r.spell && b.X == r.aim.x && b.Y == r.aim.y
	}
	return !b.AtCell && b.Target == r.aim.target && uint32(b.Spell) == r.spell
}

// castStrikeWaits reports that a loaded strike holds r under its row: a
// queuing row waits behind a retained old strike, a holding row keeps a cast
// that admission refused with refusal for the strike alone.
func (w *World) castStrikeWaits(r castRequest, refusal string) bool {
	switch r.row().strike {
	case strikeQueues:
		return w.retainsOldStrike(r.caster)
	case strikeHolds:
		return w.strikeHoldsCast(r.caster, refusal)
	}
	return false
}

// castRefusal is the admission verdict for r under its row's guard and mana
// rule, with or without the range and sight tests.
func (w *World) castRefusal(r castRequest, skipRange bool) string {
	row := r.row()
	return w.castAdmission(r.caster, r.spell, r.aim, row.manaWaits || r.paid, row.gate, skipRange, !r.sightUnasked)
}

// castBeginRefusal is what a wind-up's start asks of every issuer: the fresh
// guard, whatever the request asked, because by then the issuer has ended
// what its request replaces. A retained order's cost may wait.
func (w *World) castBeginRefusal(ci int, spell uint32, aim castAim, retained bool) string {
	return w.castAdmission(ci, spell, aim, retained, gateFresh, false, true)
}

// castAdmission is the one admission body of a book cast at a unit or a cell.
// skipRange drops the range and sight tests, for the caller that asks whether
// a walk would admit the cast; askSight false drops the sight test alone. The
// order, the read-only explanation and the wind-up's start all ask it, so they
// cannot disagree about one cast.
func (w *World) castAdmission(ci int, spell uint32, aim castAim, allowInsufficient bool, gate castGate, skipRange, askSight bool) string {
	caster := w.entities[ci]
	skipRange = skipRange || aim.installed
	rule, power, refusal := w.bookCastRow(caster, spell, aim.atCell)
	if refusal != "" {
		return refusal
	}
	reach := spellRangeOf(w.rules, rule, power, rangeCast)
	if aim.atCell {
		if _, inside := cellIndexIn(w.bounds, aim.x, aim.y); !inside {
			return "cell outside the map"
		}
		if !skipRange && cellOf(&caster).chebyshevTo(cell{x: aim.x, y: aim.y}) > reach {
			return refusalCellOutOfRange
		}
	} else {
		vi := indexOfEntity(w.entities, aim.target)
		if vi < 0 {
			return "target absent"
		}
		target := w.entities[vi]
		if !rule.Restorative && !aim.anyState && !w.spellOrderable(target, rule) {
			return "target state refuses spell"
		}
		if aim.target == caster.ID && rule.Damaging && !rule.SelfCast {
			return "damaging self target"
		}
		// A target the computer mage's Group sees is refused for range alone, so
		// out of range the mage walks into range with the cast armed (AI-760).
		if !skipRange && askSight && castSightBodies[w.game.castSight].unseen(w, ci, vi) {
			return refusalTargetNotVisible
		}
		if !skipRange && !w.withinCastReach(&caster, &target, reach, reachOrder) {
			return refusalTargetOutOfRange
		}
	}
	// An order's own admission asks no stone: the unit reads it when the stone
	// ends (AI-513). Both guards of a cast that begins ask it.
	if w.castActionBusy(ci, gate) {
		return refusalCasterBusy
	}
	if !allowInsufficient && !bookAffords(caster, rule) {
		return refusalNoMana
	}
	return ""
}

// bookCastRow is the row a book cast of spell runs and its power, or why this
// caster has none for a cast at a unit or, with atCell, at a cell. Admission
// and both releases ask it.
func (w *World) bookCastRow(caster Entity, spell uint32, atCell bool) (rule SpellRule, power int32, refusal string) {
	if !caster.Alive() {
		return rule, 0, "caster not alive"
	}
	if !bookCaster(caster) {
		return rule, 0, "caster has no mana pool"
	}
	if !knowsSpell(caster, spell) {
		return rule, 0, "spell not known"
	}
	rule, ok := w.bookSpell(caster, spell)
	if !ok {
		return rule, 0, "spell row absent"
	}
	arm := spellArmOf(rule.arm())
	switch {
	case atCell && !rule.Area && !arm.pointTarget && !arm.controlSpirit:
		return rule, 0, "spell does not target a cell"
	case !spellApplicable(rule):
		return rule, 0, "spell has no applicable arm"
	case !atCell && !castsAtActor(rule):
		return rule, 0, "spell does not target a unit"
	}
	var level int32
	if rule.School < skillSlots {
		level = caster.Skill[rule.School]
	}
	return rule, spellPowerUnder(w.rules, rule, level, caster.Mind), ""
}

// castActionBusy is the action guard gate names, asked by admission.
func (w *World) castActionBusy(ci int, gate castGate) bool {
	switch gate {
	case gateFresh:
		return w.actorActionBusy(ci)
	case gateRetained:
		return w.retainedCastBusy(ci)
	}
	return false
}

// castWait names what an action that is not a cast waits for.
type castWait uint8

const (
	// waitCastAction is actorCastBusy: escort, guard arm, player defend,
	// retreat and its executor progress, pickup completion, saved groups,
	// the script's attack, the step's attack and escort gates, target orders
	// and the AI's attack order wait while a cast owns the actor.
	waitCastAction castWait = iota
	// waitRetreatProgress is the retreat continuation's cast progress: with
	// a pending row a recovery or a started scroll, otherwise actorCastBusy,
	// and any book record.
	waitRetreatProgress
	// waitStrikeAdvance stands the attack advance down: a book record other
	// than an approach beside a loaded strike (AI-356), or a recovery.
	waitStrikeAdvance
	// waitIdleHeal keeps the idle heal away: a recovery or any book record.
	waitIdleHeal
	// waitStructureUse keeps a paid wind-up through a structure use.
	waitStructureUse
)

// castHolds is the one busy query an action that is not a cast asks: whether
// actor i's cast holds the action why names. Each action keeps its own
// surrounding condition (OffMap, stoneCursed, Transit, the attack phase).
func (w *World) castHolds(i int, why castWait) bool {
	switch why {
	case waitRetreatProgress:
		s := w.orderStateAt(i)
		busy := s.wait || s.scroll == scrollStarted
		if w.entities[i].PendingOrder.Kind == PendingNone {
			busy = w.actorCastBusy(i)
		}
		return busy || s.booked()
	case waitStrikeAdvance:
		s := w.orderStateAt(i)
		return s.booked() && !(s.approaching() && s.strike) || s.wait
	case waitIdleHeal:
		s := w.orderStateAt(i)
		return s.wait || s.booked() || s.refused()
	case waitStructureUse:
		return w.orderStateAt(i).paidWindUp()
	}
	return w.actorCastBusy(i)
}

// actorCastBusy reports whether a book cast owns this actor right now: its
// wind-up record still stands, or its decoded recovery interval has not run
// out. It is the narrow half of the story's action guard.
//
// TWO PREDICATES AND NOT ONE. actorActionBusy (spell.go) asks "may a spell
// begin", and answers no for a loaded attack cycle as well; this one asks "does
// a spell already own the actor", and is what the AI's own retarget consults.
// The player's attack order does not (attachAttack). Collapsing the two is what
// made a fighting unit refuse a retarget click. A loaded attack blocks ordinary
// spell admission; a valid manual book command stores pending operands until
// physical progress ends (AI-356).
//
// Movement consults neither. A movement order from the player, from a script or
// from the AI is always taken; the mover pauses for the wind-up and the
// recovery (orderState.ownsBody) and may walk through a retained retry. A
// destination attached meanwhile advances after the recovery ends.
func (w *World) actorCastBusy(i int) bool { return w.orderStateAt(i).castBusy() }

// actorActionBusy is the CAST admission guard: it answers "may a new spell
// begin on this actor now", and nothing else. A spell may not begin while a
// physical or weapon attack cycle is loaded, and may not begin while a book
// cast owns the actor. That is the non-overlap the contract asks for between a
// armed autocast, idle Heal, AI cast, weapon-spell attack and physical attack.
// Manual book commands validate their target, then cancel the old action
// before reaching this ordinary admission path (DIV-1015).
//
// IT IS NOT A MOVEMENT GUARD AND IT IS NOT AN ATTACK-ORDER GUARD. A movement
// order ends whatever fight the unit was in and is never refused; an attack
// order competes with another attack order under orderAttack's own rule,
// which resets the cycle on a different victim. Applying this predicate to
// either of those made a fighting or approaching unit ignore a right-click,
// which neither contract.md nor spec.md sanctions.
//
// The approach half is deliberately absent too. HasAttackTarget with a
// destination is a walk, not an interval: non-overlap between the attack cycle
// and a cast is already total, because the attack advance and the mover both
// stand down for an actor that carries a cast (step.go), and this predicate
// refuses a cast for an actor whose cycle is loaded.
func (w *World) actorActionBusy(i int) bool {
	if w.motionActive(w.entities[i].ID) {
		return true
	}
	if w.stoneCursed(i) {
		return true
	}
	e := w.entities[i]
	// HasAttackTarget is the durable instruction, not by itself an active
	// interval. At Ready/0 the preceding strike has recovered and another
	// attack or spell may win fresh admission before the next wind-up loads.
	if !e.atLoadTurn() {
		return true
	}
	return w.actorCastBusy(i)
}

// retainedCastBusy is actorActionBusy with the caller's own retained book
// record excluded. It keeps physical/weapon actions and an older direct-cast
// recovery mutually exclusive with retry admission.
func (w *World) retainedCastBusy(i int) bool {
	if w.motionActive(w.entities[i].ID) {
		return true
	}
	if w.stoneHeld(i) {
		return true
	}
	e := w.entities[i]
	return !e.atLoadTurn() || w.orderState(&e).recoveryWaiting()
}

// strikeHoldsCast reports a computer caster busy only with its loaded strike:
// its drawn cast waits for the strike's end (AI-554, MAGIC-239, AI-356).
func (w *World) strikeHoldsCast(i int, refusal string) bool {
	e := w.entities[i]
	return refusal == refusalCasterBusy && w.computerControlledUnit(e) &&
		!w.motionActive(e.ID) && !w.stoneCursed(i) && !w.actorCastBusy(i) &&
		!e.atLoadTurn()
}

// replaceRetainedCast is what a draw does to the retained cast order of a
// caster whose cast is pending. The cast in flight is the actor's own and
// runs on (AI-1093); a draw that selects no spell replaces the retained order
// with the ordinary engage, so no further cast follows, and a draw that
// selects a spell replaces the retained operands that the next cast takes,
// aimed by the request's row, in the wind-up too. In a recovery that holds no
// order, a drawn spell becomes the order the recovery's end reads (AI-762).
func (w *World) replaceRetainedCast(r castRequest) {
	i, id := r.caster, r.spell
	k, ok := w.bookCastIndex(w.entities[i].ID)
	if !ok {
		w.orderAfterRecovery(r)
		return
	}
	if !w.bookCasts[k].Retained {
		return
	}
	c := &w.bookCasts[k]
	if id == 0 {
		switch c.Phase {
		case bookCharging:
			c.Retained = false
		case bookRelaxing:
			w.entities[i].CastWait = c.relaxSteps()
			w.bookCasts = append(w.bookCasts[:k], w.bookCasts[k+1:]...)
		default:
			w.bookCasts = append(w.bookCasts[:k], w.bookCasts[k+1:]...)
		}
		return
	}
	target, x, y, atCell, ok := w.redrawnOperands(r)
	if !ok {
		return
	}
	c.holdFlight()
	c.Spell, c.Target, c.X, c.Y, c.AtCell = uint16(id), target, x, y, atCell
	c.settleFlight()
	// The actor's selected spell follows the order, as LOAD restores it.
	w.entities[i].AdmittedBookSpell = uint16(id)
}

// redrawnOperands aims a drawn spell by the request's row, and reports
// whether the caster knows the spell and the aim found its operands.
func (w *World) redrawnOperands(r castRequest) (EntityID, int32, int32, bool, bool) {
	if !knowsSpell(w.entities[r.caster], r.spell) {
		return 0, 0, 0, false, false
	}
	aim := w.victimAimOperands
	if r.row().reaim == reaimSlot {
		aim = w.creatureAimOperands
	}
	return aim(r.caster, r.aim.victim, r.spell)
}

// orderAfterRecovery is a drawn spell in a recovery that holds no order: the
// draw writes a retained order the executor reads at the first pass after
// the recovery (AI-762, AI-1093), so the recovery's remainder becomes that
// order's recovery. The engagement pass runs before this tick's ageing, so
// the remainder is one tick shorter, as the wait would be.
func (w *World) orderAfterRecovery(r castRequest) {
	i := r.caster
	e := &w.entities[i]
	if r.spell == 0 || !w.orderStateAt(i).recoveryWaiting() {
		return
	}
	target, x, y, atCell, ok := w.redrawnOperands(r)
	if !ok {
		return
	}
	c := bookCast{Caster: e.ID, Target: target, Spell: uint16(r.spell), X: x, Y: y, AtCell: atCell,
		Retained: true, Complete: true, Phase: bookRelaxing, Remaining: uint8(e.CastWait - 1)}
	if c.Remaining == 0 {
		c.Phase = bookBoundaryOne
	}
	if !w.queueBookCast(c) {
		return
	}
	w.entities[i].CastWait = 0
	w.entities[i].AdmittedBookSpell = uint16(r.spell)
}

// endRetainedCast is an order written over actor i's retained cast order, as
// the withdrawal's move and the idle order are (AI-763): the order ends as a
// draw of no spell ends it.
func (w *World) endRetainedCast(i int) { w.replaceRetainedCast(castRequest{caster: i}) }

// The refusals a caller turns into a walk, a wait or a hold: the two of
// range, the sight refusal a walking caster walks on through, the busy
// refusal a strike may hold and the mana refusal an order may wait on. Only
// this file compares them, through the predicates below.
const (
	refusalTargetOutOfRange = "target out of range"
	refusalCellOutOfRange   = "cell out of range"
	refusalTargetNotVisible = "target not currently visible"
	refusalCasterBusy       = "caster action busy"
	refusalNoMana           = "insufficient mana"
)

func isRangeRefusal(refusal string) bool {
	return refusal == refusalTargetOutOfRange || refusal == refusalCellOutOfRange
}

func isSightRefusal(refusal string) bool { return refusal == refusalTargetNotVisible }

func isBusyRefusal(refusal string) bool { return refusal == refusalCasterBusy }

func isManaRefusal(refusal string) bool { return refusal == refusalNoMana }
