package sim

import "encoding/binary"

func pendingSavedMotionTurn(m SavedActorMotion) bool {
	return m.Mover[0] != m.Mover[1] || binary.LittleEndian.Uint32(m.Mover[0xa0:]) != 0
}

// The motion issues of an attack order given over a loaded turn: the unit ends
// that turn, and takes the step it turned for, before the attack turns it
// (SAV-2223).
const (
	attackAfterTurn        = "attack waits for the saved turn"
	attackAfterTurnAndStep = "attack waits for the saved turn and step"
)

func attackWaits(issue string) bool {
	return issue == attackAfterTurn || issue == attackAfterTurnAndStep
}

// Older native saves retain the old admission refusal verbatim. Reconsider
// only those two turn-specific refusals, on an executed body update; LOAD
// itself does not rewrite their saved state or hash. Other issues stay deferred.
func savedTurnQueued(m *SavedActorMotion) bool {
	if m == nil || !m.Current || m.Active || m.Position.FineX != 128 || m.Position.FineY != 128 || !pendingSavedMotionTurn(*m) || MoverHeadOf(m.Mover[:]).Rate == 0 {
		return false
	}
	switch m.Issue {
	case "", "centered original turn continuation is not executed", "original pending turn after crossing is not executed",
		attackAfterTurn, attackAfterTurnAndStep:
		return true
	}
	return false
}

// MOVE-TURN-044: the active flag is a DWORD, the counter/estimate are bytes,
// and the estimate uses the pre-step gap. It is never a countdown. The local
// leaf writes current facing, not a route. The first LOAD dispatch is the
// first sub-tick's actor walk (SESSION-223), which hands the unit to the
// native mover at the turn's end.
func (w *World) advanceSavedTurn(i int, m *SavedActorMotion) bool {
	if !savedTurnQueued(m) {
		return false
	}
	e := &w.entities[i]
	if m.Issue != "" && !attackWaits(m.Issue) {
		m.Issue = w.motionAdmissionIssue(*m, *e)
		if m.Issue != "" {
			return true
		}
	}
	turn := moverTurnOf(&m.Mover)
	active := turn.Active != 0
	if !active {
		turn.Counter = 0
	}
	drawn := e.DrawnFacing() & 0xf0
	head := MoverHeadOf(m.Mover[:])
	desired := head.Desired
	newDesired := e.DesiredFacing != desired
	freshMessage := !e.TurnState.Present || newDesired
	head.Facing, turn.Estimate = turnStep(head.Facing, desired, head.Rate, active)
	turn.Counter++
	flag := uint32(0)
	if head.Facing != head.Desired {
		flag = 1
	}
	turn.Active = flag
	EditMoverHead(m.Mover[:], func(h *MoverHead) { h.Facing = head.Facing })
	putMoverTurn(&m.Mover, turn)
	w.markTurnStepped(e.ID)
	e.Facing = m.Mover[0]
	e.RotationSpeed = int32(m.Mover[10])
	e.DesiredFacing, e.TurnRemaining = desired, m.Mover[0xa4]
	if freshMessage {
		e.TurnTotal = e.TurnRemaining
		e.holdDrawnFacing(drawn)
		if !active {
			e.TurnState.DrawTarget = uint8((int(desired)+8)>>4) & 15
			e.TurnState.DrawRemaining = e.TurnTotal
		}
	}
	e.TurnState.Active, e.TurnState.Counter = flag != 0, m.Mover[0x9d]
	e.advanceDrawnTurn()
	if newDesired {
		e.startAction(w.tick, int64(m.Mover[0xa4]))
	}
	if flag == 0 && attackWaits(m.Issue) {
		m.Current = false
	} else if flag == 0 {
		// A saved standing facing can carry an old route: its order says
		// whether the route is used (savedWalk).
		if o := w.savedOrder(e.ID); o != nil && o.RepairStage == 0 && o.Raw[9] == 0 {
			w.beginSavedRouteContinuation(i, m, true)
		}
	}
	// The movement loop continues after this return, so even a completed
	// turn cannot also take a position step on this body update.
	return true
}

func (e *Entity) holdDrawnFacing(drawn uint8) {
	e.TurnState = TurnState{Present: true, Drawn: drawn, DrawTarget: drawn >> 4}
}

// An order given over a loaded turn lets it take one more step, and the new
// turn starts from there (SAV-2219). The drawn figure stays where it was, so
// it only turns to the new side.
func (w *World) stepSupersededTurn(m *SavedActorMotion) {
	i := indexOfEntity(w.entities, m.Entity)
	if i < 0 || !savedTurnQueued(m) || !w.turnStepScope || w.turnAlreadyStepped(m.Entity) || w.stoneHeld(i) {
		return
	}
	e := &w.entities[i]
	if !e.Alive() || e.OffMap {
		return
	}
	drawn := e.DrawnFacing() & 0xf0
	head := MoverHeadOf(m.Mover[:])
	e.Facing, _ = turnStep(head.Facing, head.Desired, head.Rate, moverTurnOf(&m.Mover).Active != 0)
	e.RotationSpeed = int32(head.Rate)
	e.clearTurn()
	e.holdDrawnFacing(drawn)
	w.markTurnStepped(e.ID)
}

// holdAttackOverTurn keeps a queued loaded turn running under an attack order
// and, while the order still names the old walk, keeps that walk's next cell
// as the whole near list.
func (w *World) holdAttackOverTurn(m *SavedActorMotion) bool {
	i := indexOfEntity(w.entities, m.Entity)
	if i < 0 || !savedTurnQueued(m) {
		return false
	}
	if attackWaits(m.Issue) {
		return true
	}
	m.Issue = attackAfterTurn
	o := w.savedOrder(m.Entity)
	if o == nil || o.RepairStage != 0 || o.Raw[9] != 0 {
		return true
	}
	far, near, _, _, ok := w.savedWalk(i, m)
	if !ok {
		return true
	}
	here := cell{x: w.entities[i].X, y: w.entities[i].Y}
	for _, next := range append(near, far...) {
		if next != here {
			if here.chebyshevTo(next) == 1 {
				m.Issue = attackAfterTurnAndStep
				m.DynamicRoute = []uint16{cellKey(next.x, next.y)}
			}
			break
		}
	}
	return true
}

// stepUnderHeldAttack takes the old walk's next step once its turn has ended.
func (w *World) stepUnderHeldAttack(scratch *routeScratch, i int, next cell) {
	w.entities[i].clearTurn()
	w.advanceStep(scratch, i, next, false)
}
