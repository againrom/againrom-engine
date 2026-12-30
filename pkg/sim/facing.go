package sim

import "fmt"

// facingStep is 32: one direction's worth of the facing byte, so the eight
// directions are 0, 32, 64 … 224.
//
// It is one number in one place, read by both directions of the conversion, so
// the rounding that maps a byte onto a direction and the store that maps a
// direction onto a byte cannot come to disagree about how wide a direction is.
const facingStep = 32

// facingRound is half a direction, the offset the decoded rounding adds before
// it divides: a byte within 16 of a direction rounds to it.
const facingRound = facingStep / 2

// directions is how many there are. It is a mask below rather than a modulus —
// the count is a power of two — which is what the decoded expression does.
const directions = 8

// stepOf is the cell delta each direction moves by: dx and dy, clockwise from
// north, every component in {-1, 0, +1} (MOVE-DIR-034). The engine builds its
// packed delta table from exactly these two rows.
//
// It is written out as the two rows the claim states and is NOT derived from
// anything this tree already holds, which is what lets the drawing tier's own
// long-shipped octant derivation be checked AGAINST it rather than assumed to
// agree with it.
var stepOf = [directions][2]int32{
	{0, -1},  // 0 north
	{+1, -1}, // 1 north-east
	{+1, 0},  // 2 east
	{+1, +1}, // 3 south-east
	{0, +1},  // 4 south
	{-1, +1}, // 5 south-west
	{-1, 0},  // 6 west
	{-1, -1}, // 7 north-west
}

// dirOfSigns is the inverse of stepOf over the SIGNS of a delta, indexed
// [signIndex(dy)][signIndex(dx)]: the direction whose own step has those two
// signs. The centre entry is noDirection — a delta of no length points nowhere,
// and it is the one cell of this table that is not a direction.
//
// It is a sign table and not a bearing: the magnitudes never enter, so a step
// of one cell and a cell three away on the same diagonal name the same
// direction.
var dirOfSigns = [3][3]int{
	{7, 0, 1},           // dy < 0, north:  NW, N, NE
	{6, noDirection, 2}, // dy == 0:         W,  —, E
	{5, 4, 3},           // dy > 0, south:  SW, S, SE
}

// noDirection is what a delta of no length names. It is out of [0,8) so that a
// caller which ignored the second return would index the table and be caught,
// rather than silently reading north.
const noDirection = -1

// FacingDir rounds any facing byte to one of eight movement headings.
// MOVE-RATE-029
func FacingDir(f uint8) int { return ((int(f) + facingRound) >> 5) & (directions - 1) }

// facingOfDir is the facing byte that names direction d: d << 5, the store the
// decoded facing derivation makes. It is the inverse of FacingDir on the eight
// directions, and it is written only with a d this file produced.
func facingOfDir(d int) uint8 { return uint8(d * facingStep) }

// facingToward is the facing the signs of the delta (dx, dy) name, and
// whether there is one: the step law's table (MOVE-115). A zero delta names
// none; stepHeading answers that vector itself.
func facingToward(dx, dy int32) (uint8, bool) {
	d := dirOfSigns[signIndex(dy)][signIndex(dx)]
	if d == noDirection {
		return 0, false
	}
	return facingOfDir(d), true
}

// signIndex maps a delta's sign onto its row or column of dirOfSigns: 0
// negative, 1 zero, 2 positive.
func signIndex(v int32) int {
	switch {
	case v < 0:
		return 0
	case v > 0:
		return 2
	default:
		return 1
	}
}

// Turning reports the one active shape of the canonical turn state.
func (e *Entity) Turning() bool { return e.TurnRemaining != 0 }

// DrawnFacing is the direction the client draws, a multiple of 16: the turn's
// own (ANIM-136), else the body's nearest (SAV-1797, R2-ENGINE-6384).
func (e Entity) DrawnFacing() uint8 {
	if e.TurnState.Present {
		return e.TurnState.Drawn & 0xf0
	}
	return (e.turnedFacing() + 8) & 0xf0
}

// turnedFacing is how far a turn without a client run has come.
func (e Entity) turnedFacing() uint8 {
	if !e.Turning() || e.TurnTotal == 0 || e.TurnRemaining > e.TurnTotal {
		return e.Facing
	}
	arc := facingArc(e.Facing, e.DesiredFacing)
	if arc == 0 {
		return e.Facing
	}
	total := int32(e.TurnTotal)
	elapsed := total - int32(e.TurnRemaining)
	if elapsed <= 0 {
		return e.Facing
	}
	progressed := arc * elapsed / total
	clockwise := int32(uint8(e.DesiredFacing - e.Facing))
	counter := int32(uint8(e.Facing - e.DesiredFacing))
	if counter < clockwise {
		return uint8(int32(e.Facing) - progressed)
	}
	return uint8(int32(e.Facing) + progressed)
}

// clearTurn makes the current facing the inactive desired facing. It is used
// when an action is replaced and when an actor is felled; neither case is a
// completed turn and so neither writes the old desired direction into Facing.
func (e *Entity) clearTurn() {
	e.DesiredFacing = e.Facing
	e.TurnRemaining = 0
	e.TurnTotal = 0
	if !e.Alive() {
		e.TurnState = TurnState{}
	}
}

// facingArc is the unsigned shortest arc between two facing bytes. The tie at
// half a circle is 128 in either direction, so only its magnitude is needed by
// the decoded duration law.
func facingArc(from, to uint8) int32 {
	clockwise := int32(uint8(to - from))
	counter := int32(uint8(from - to))
	if counter < clockwise {
		return counter
	}
	return clockwise
}

// requestFacing starts or preserves the turn needed to face desired. Its
// result says the action must wait. A non-positive rate is the compatibility
// arm: it writes the direction immediately and creates no turn interval.
//
// Reissuing the target preserves progress. A new target steps from the current
// body byte and replaces the client run from its drawn sixteenth.
func (e *Entity) requestFacing(desired uint8, deferStep ...bool) bool {
	if e.Turning() && e.DesiredFacing == desired {
		return true
	}
	arc := facingArc(e.Facing, desired)
	if arc == 0 {
		e.TurnState.Active = false
		e.clearTurn()
		if e.TurnState.Present && e.TurnState.DrawTarget != uint8((int(desired)+8)>>4)&15 {
			e.replaceDrawnTurn()
		}
		return false
	}
	if e.RotationSpeed <= 0 {
		e.Facing = desired
		e.TurnState.Active = false
		e.clearTurn()
		return false
	}
	drawn := e.DrawnFacing() >> 4
	active := e.TurnState.Active || e.Turning()
	e.DesiredFacing = desired
	next, count := turnStep(e.Facing, desired, uint8(e.RotationSpeed), active)
	deferred := len(deferStep) != 0 && deferStep[0]
	if !deferred {
		e.Facing = next
	}
	e.TurnRemaining = count
	e.TurnTotal = e.TurnRemaining
	counter := e.TurnState.Counter
	if !active {
		counter = 0
	}
	if !deferred {
		counter++
	}
	e.TurnState = TurnState{Present: true, Active: e.Facing != desired, Counter: counter,
		Drawn: drawn << 4, DrawTarget: uint8((int(desired)+8)>>4) & 15, DrawRemaining: e.TurnTotal}
	if !deferred {
		e.advanceDrawnTurn()
	}
	return true
}

// resumeRecordedTurn restores the heading and active counter without taking
// a step or starting a new action clock (R2-ENGINE-927, R2-ENGINE-3080). In a
// record of the engine's own the counter of a turn that is over states that
// the actor has turned.
func (e *Entity) resumeRecordedTurn(m *SavedActorMotion, own bool) {
	turn := moverTurnOf(&m.Mover)
	head := MoverHeadOf(m.Mover[:])
	if own && turn.Active == 0 && turn.Estimate == 0 && turn.Counter != 0 &&
		e.Alive() && e.Facing == head.Facing && head.Facing == head.Desired {
		drawn := uint8((int(e.Facing)+8)>>4) & 15
		e.TurnState = TurnState{Present: true, Counter: turn.Counter, Drawn: drawn << 4, DrawTarget: drawn}
		return
	}
	if head.Rate == 0 || e.Facing != head.Facing ||
		!e.Alive() || e.OffMap || e.Transit != 0 || !m.Position.centred() {
		return
	}
	if turn.Active == 0 {
		if turn.Estimate != 1 || turn.Counter == 0 || head.Facing != head.Desired {
			return
		}
		e.holdDrawnFacing(e.Facing)
		e.TurnState.Counter = turn.Counter
		e.TurnRemaining, e.TurnTotal = 1, 1
		return
	}
	if head.Facing == head.Desired {
		return
	}
	e.RotationSpeed = int32(head.Rate)
	e.TurnState.Active, e.TurnState.Counter = true, turn.Counter
	e.requestFacing(head.Desired, true)
	if turn.Estimate > 0 && turn.Estimate <= 128 {
		e.TurnRemaining, e.TurnTotal = turn.Estimate, turn.Estimate
		e.TurnState.DrawRemaining = turn.Estimate
	}
}

// turnTicks is how long e, a copy, turns to h before a cast winds up.
func turnTicks(e Entity, h heading) int32 {
	if !e.requestFacing(uint8(h)) {
		return 0
	}
	return int32(e.TurnRemaining)
}

// turnTo starts or preserves the turn to h, a byte one of the heading laws
// produced (heading.go). A turn does not destroy the stored route
// (MOVE-TURN-044 corrects MOVE-TURN-031). Its result says the act must wait.
func (w *World) turnTo(i int, h heading) bool { return w.startTurn(i, uint8(h)) }

// startTurn is the one start of a turn, for an order's heading and for the
// byte an idle look draws. A loaded unit's saved mover ends here: it would
// keep the old direction, and the next SAVE would store it.
func (w *World) startTurn(i int, desired uint8) bool {
	if w.motionActive(w.entities[i].ID) {
		return true
	}
	if desired != w.entities[i].Facing {
		w.invalidateActorMotion(w.entities[i].ID, "native turn supersedes original mover")
	}
	oldRemaining, oldDesired := w.entities[i].TurnRemaining, w.entities[i].DesiredFacing
	already := w.turnAlreadyStepped(w.entities[i].ID)
	wait := w.entities[i].requestFacing(desired, already)
	if wait && !already {
		w.markTurnStepped(w.entities[i].ID)
	}
	if wait && (oldRemaining == 0 || oldDesired != desired) {
		w.entities[i].startAction(w.tick, int64(w.entities[i].TurnRemaining))
	}
	return wait
}

func (w *World) stepIdleTurn(i int) {
	e := &w.entities[i]
	if e.Turning() {
		return
	}
	pending := e.EscortTurnPending
	if o := w.savedOrder(e.ID); o != nil {
		pending = pending || o.Raw[0x54] != 0
	}
	if !pending && w.rng.raw() >= 0xcd {
		return
	}
	e.EscortTurnPending = false
	if o := w.savedOrder(e.ID); o != nil {
		o.Raw[0x54] = 0
	}
	w.startTurn(i, e.Facing+0x21+uint8(w.rng.aiRange(190)))
}

// cancelTurnForTargetChange ends movement-owned progress when a destination is
// actually replaced. Reissuing the same destination preserves it and only ends
// a blocked-cell wait. A pending
// book cast owns its admitted facing even when a move is attached during the
// wind-up, so that one action is the explicit exception.
func (w *World) cancelTurnForTargetChange(i int, x, y int32) {
	e := &w.entities[i]
	if e.HasTarget && e.TargetX == x && e.TargetY == y {
		e.Walk.Waited = false
		return
	}
	e.Walk = WalkRefresh{Age: e.Walk.Age}
	w.clearTurnUnlessCasting(i)
}

// clearTurnUnlessCasting is the write above without its test, for the one
// caller that must take the same decision at a moment when the three fields
// the test reads have already been overwritten (armPatrol, 1141). A cast owns
// the actor's facing and is the one thing that keeps a turn.
func (w *World) clearTurnUnlessCasting(i int) {
	e := &w.entities[i]
	if !w.orderState(e).booked() {
		e.clearTurn()
	}
}

// advanceTurn takes unit i's one rate step. The per-update guard
// shares this budget with later producers. Stone Curse, off-map presence and
// a sleeping Group (turnSleeps) freeze both the mover and the client run.
func (w *World) advanceTurn(i int) {
	e := &w.entities[i]
	if !e.Alive() || e.OffMap || w.stoneHeld(i) || w.motionActive(e.ID) {
		return
	}
	if !e.Turning() {
		e.advanceDrawnTurn()
		return
	}
	if w.turnAlreadyStepped(e.ID) || w.turnSleeps(i) {
		return
	}
	if e.Facing == e.DesiredFacing {
		e.TurnState.Active = false
		e.advanceDrawnTurn()
		e.clearTurn()
		return
	}
	if !e.TurnState.Present {
		drawn := e.DrawnFacing() & 0xf0
		counter := e.TurnTotal - e.TurnRemaining
		_, count := turnStep(e.Facing, e.DesiredFacing, uint8(e.RotationSpeed), true)
		e.TurnTotal = count
		e.TurnState = TurnState{Present: true, Active: true, Counter: counter,
			Drawn: drawn, DrawTarget: uint8((int(e.DesiredFacing)+8)>>4) & 15,
			DrawRemaining: count}
	}
	e.Facing, e.TurnRemaining = turnStep(e.Facing, e.DesiredFacing, uint8(e.RotationSpeed), e.TurnState.Active)
	w.markTurnStepped(e.ID)
	e.TurnState.Active = e.Facing != e.DesiredFacing
	e.TurnState.Counter++
	e.advanceDrawnTurn()
}

// turnSleeps reports a turn in place that waits for its Group: a standing unit
// with no walk, victim or cast is refused at zero progress before its prepared
// order runs, so it keeps its angle until the Group is active again
// (R2-ENGINE-5906, AI-364).
func (w *World) turnSleeps(i int) bool {
	e := &w.entities[i]
	return !e.HasTarget && !e.HasAttackTarget && e.Transit == 0 && e.atLoadTurn() &&
		!w.orderState(e).ownsBody() && w.groupSleeps(i)
}

// turnFault bounds persisted turn operands. Both facing bytes remain total
// over all 256 values, including targets retained from original saves.
func turnFault(e Entity) error {
	if !e.TurnState.Present && e.TurnState != (TurnState{}) || e.TurnState.DrawTarget > 15 || e.TurnState.DrawRemaining > 128 {
		return fmt.Errorf("invalid turn message state")
	}
	if !e.Turning() {
		if e.DesiredFacing != e.Facing {
			return fmt.Errorf("inactive turn desires facing %d while current facing is %d", e.DesiredFacing, e.Facing)
		}
		if e.TurnTotal != 0 {
			return fmt.Errorf("inactive turn retains total duration %d", e.TurnTotal)
		}
		return nil
	}
	if !e.Alive() && !e.HealthOnly() {
		return fmt.Errorf("non-living entity holds %d turn tick(s)", e.TurnRemaining)
	}
	if e.RotationSpeed <= 0 {
		return fmt.Errorf("entity with rotation speed %d holds an active turn", e.RotationSpeed)
	}
	if e.TurnRemaining > 128 {
		return fmt.Errorf("active turn holds impossible remainder %d", e.TurnRemaining)
	}
	if e.TurnTotal == 0 || e.TurnTotal > 128 {
		return fmt.Errorf("active turn holds remainder %d outside total duration %d", e.TurnRemaining, e.TurnTotal)
	}
	if e.DesiredFacing == e.Facing && e.TurnRemaining != 1 {
		return fmt.Errorf("active turn holds equal facings for %d/%d ticks", e.TurnRemaining, e.TurnTotal)
	}
	return nil
}
