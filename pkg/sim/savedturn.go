package sim

import "encoding/binary"

func pendingSavedMotionTurn(m SavedActorMotion) bool {
	return m.Mover[0] != m.Mover[1] || binary.LittleEndian.Uint32(m.Mover[0xa0:]) != 0
}

// Older native saves retain the old admission refusal verbatim. Reconsider
// only those two turn-specific refusals, on an executed body update; LOAD
// itself does not rewrite their saved state or hash. Other issues stay deferred.
func savedTurnQueued(m *SavedActorMotion) bool {
	if m == nil || !m.Current || m.Active || m.Position.FineX != 128 || m.Position.FineY != 128 || !pendingSavedMotionTurn(*m) || MoverHeadOf(m.Mover[:]).Rate == 0 {
		return false
	}
	switch m.Issue {
	case "", "centered original turn continuation is not executed", "original pending turn after crossing is not executed":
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
	if m.Issue != "" {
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
		e.TurnState = TurnState{Present: true, Drawn: drawn, DrawTarget: uint8((int(desired)+8)>>4) & 15,
			DrawRemaining: e.TurnTotal}
	}
	e.TurnState.Active, e.TurnState.Counter = flag != 0, m.Mover[0x9d]
	e.advanceDrawnTurn()
	if newDesired {
		e.startAction(w.tick, int64(m.Mover[0xa4]))
	}
	if flag == 0 {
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
	e.TurnState = TurnState{Present: true, Drawn: drawn, DrawTarget: drawn >> 4}
	w.markTurnStepped(e.ID)
}
