package sim

import "fmt"

const (
	PendingNone uint8 = iota
	PendingRelease
	PendingPickup
	PendingPickupComplete
	PendingActorCast
	PendingCellCast
	PendingScroll
	// PendingCollect is the collect order between two takes: the taker stands
	// until the group pass searches again (stepSackPickup), X and Y the cell
	// of its last sack (R2-ENGINE-3745).
	PendingCollect
)

type PendingOrder struct {
	Kind        uint8
	RowAdmitted bool
	Target      EntityID
	Spell       uint16
	X, Y        int32
	// Stored is the pending kind 0 of a setter: the group pass has not read the
	// order. An attack and the use of a building hold it with no Kind.
	Stored bool `json:",omitempty"`
	// Collect marks a pickup the collect key gave: after the take the taker
	// holds PendingCollect. DIV-4884.
	Collect bool `json:",omitempty"`
	// Slot is the pack place an older save's map pickup holds for an actor
	// with no load record; the actor's PackIndex holds it now.
	Slot    uint16 `json:",omitempty"`
	Slotted bool   `json:",omitempty"`
}

// IsCastRow reports a queued manual cast, at an actor or at a cell.
func (p PendingOrder) IsCastRow() bool {
	return p.Kind == PendingActorCast || p.Kind == PendingCellCast
}

func (e *Entity) strikeAhead() bool {
	return e.HasAttackTarget && (e.AttackPhase == AttackCharging || e.AttackPhase == AttackCasting)
}

func (w *World) retainsOldStrike(i int) bool {
	e := &w.entities[i]
	if !e.HasAttackTarget {
		return false
	}
	o := w.savedOrder(e.ID)
	known := e.Retreat.Known || o != nil && o.Raw[9] != 0
	// A release marker or pickup completion held beside a recovering cycle does
	// not retain it for a cast or scroll: those replace the cycle and the marker.
	held := e.PendingOrder.Kind == PendingRelease || e.PendingOrder.Kind == PendingPickupComplete
	return e.strikeAhead() || e.PendingOrder.Kind != PendingNone && !held || known && w.pendingLogicalProgress(i) != 0
}

// atLoadTurn reports the turn a retained order is read and its next wind-up
// loads: ready, or the second boundary turn once the recovery has ended. A
// pickup, release marker or pickup completion waits behind the cycle and ends
// it on the second boundary turn, which is still a cycle turn for them; a
// cast or scroll replaces the cycle in recovery and reads that turn as ready.
// This is the one ready-start test.
func (e *Entity) atLoadTurn() bool {
	if e.AttackCountdown != 0 {
		return false
	}
	if e.AttackPhase == AttackBoundaryTwo {
		switch e.PendingOrder.Kind {
		case PendingPickup, PendingRelease, PendingPickupComplete:
			return false
		}
		return true
	}
	return e.AttackPhase == AttackReady
}

// cycleLoaded reports a victim with a cycle in any phase but ready: the charge
// or release still ahead, the recovery, or the two boundary turns after it.
func (e *Entity) cycleLoaded() bool {
	return e.HasAttackTarget && e.AttackPhase != AttackReady
}

// holdsCycleFor reports whether a request of kind keeps the loaded cycle beside
// its pending record. The release marker and the pickup completion wait through
// recovery and both boundary turns, since the order machine consumes nonzero
// progress before it reads a pending order. A cast or scroll waits only while
// the application is ahead; in recovery it replaces the cycle (DIV-1015).
func (e *Entity) holdsCycleFor(kind uint8) bool {
	if kind == PendingRelease || kind == PendingPickupComplete {
		return e.cycleLoaded()
	}
	return e.strikeAhead()
}

func (e *Entity) releaseBetweenCycles(kind uint8) {
	e.clearPendingAttack()
	if e.holdsCycleFor(kind) || e.Retreat.Known {
		e.PendingOrder = PendingOrder{Kind: kind}
		return
	}
	e.clearAttack()
}

func (w *World) pendingLogicalProgress(i int) uint8 {
	return w.progressAdmission(i).progress
}

func (w *World) ActorOrderProgress(id EntityID) uint8 {
	if i := indexOfEntity(w.entities, id); i >= 0 {
		p := w.entities[i].PendingOrder
		if p.RowAdmitted && (p.IsCastRow() || p.Kind == PendingScroll) {
			return 2
		}
		if p.RowAdmitted && p.Kind == PendingPickup && (w.entities[i].Transit != 0 || w.motionActive(id)) {
			return 3
		}
		return w.pendingLogicalProgress(i)
	}
	return 0
}

func (w *World) pendingOrderReady(i int) bool {
	return w.pendingLogicalProgress(i) == 0
}

// takePendingOrder reads unit i's pending row.
func (w *World) takePendingOrder(i int) {
	e := &w.entities[i]
	p := e.PendingOrder
	if p.Stored {
		return
	}
	// A pickup's sack is not tested here: one taken before arrival still
	// ends in the pickup's completion (AI-645).
	if p.Kind == PendingPickup && !p.RowAdmitted && w.pendingOrderReady(i) {
		e.PendingOrder.RowAdmitted = true
	}
	if p.Kind == PendingNone || p.Kind == PendingPickup || p.Kind == PendingScroll || p.Kind == PendingCollect || !e.Alive() || e.OffMap || !w.pendingOrderReady(i) {
		return
	}
	// Stone holds the row, and the unit reads it when the stone ends (AI-513).
	if p.IsCastRow() && (w.orderState(e).charging() || w.admission(i).waits(executeCastStart)) {
		return
	}
	cast := Cast(e.ID, p.Target, SpellID(p.Spell))
	if p.Kind == PendingCellCast {
		cast = CastAt(e.ID, SpellID(p.Spell), CellPoint{X: p.X, Y: p.Y})
	}
	if p.IsCastRow() && !p.RowAdmitted && w.castRowReaches(i, cast) {
		e.PendingOrder.RowAdmitted = true
		e.AdmittedBookSpell = p.Spell
		return
	}
	if (p.RowAdmitted || p.IsCastRow()) && w.admission(i).waits(executePending) {
		return
	}
	if p.Kind != PendingActorCast || !w.holdsOrderedVictim(*e) {
		e.clearActiveAttack()
	} else {
		e.AttackPhase, e.AttackCountdown = AttackReady, 0
	}
	e.PendingOrder = PendingOrder{}
	e.Retreat = RetreatContinuation{}
	if p.IsCastRow() {
		w.beginManualCast(i, cast, p.RowAdmitted)
	}
}

// dropWaitingCast ends the book cast unit i was ordered and has not installed:
// the order given after it takes its place (AI-356, R2-ENGINE-541).
func (w *World) dropWaitingCast(i int) {
	if e := &w.entities[i]; e.PendingOrder.IsCastRow() && !e.PendingOrder.RowAdmitted {
		e.PendingOrder = PendingOrder{}
	}
}

func (w *World) settleIdleOrderProgress(i int) {
	e := &w.entities[i]
	if e.Retreat.Known || !e.atLoadTurn() {
		return
	}
	if o := w.savedOrder(e.ID); o != nil && o.Raw[9] == 1 {
		o.Raw[9] = 0
	}
}

func (w *World) observePendingOrderCompletion(i int) {
	e := &w.entities[i]
	if e.PendingOrder.Kind == PendingNone || e.Retreat.Known || e.AttackPhase != AttackBoundaryOne {
		return
	}
	if o := w.savedOrder(e.ID); o != nil && o.Raw[9] == 1 {
		o.Raw[9] = 0
	}
}

func (w *World) pendingOrderFault() error {
	for _, e := range w.entities {
		p := e.PendingOrder
		if p.Kind == PendingNone {
			if p != (PendingOrder{Stored: p.Stored}) {
				return fmt.Errorf("sim: absent pending order carries operands")
			}
			continue
		}
		if p.Kind > PendingCollect || (p.Kind == PendingCollect || p.Stored) && p.RowAdmitted || p.Collect && p.Kind != PendingPickup || !e.Alive() && !e.Dying() && !e.HealthOnly() || e.HasPendingAttackTarget {
			return fmt.Errorf("sim: pending order conflicts with actor state")
		}
		progress := w.pendingLogicalProgress(indexOfEntity(w.entities, e.ID))
		pickupMoving := p.Kind == PendingPickup && progress == 3 && (e.Transit != 0 || w.motionActive(e.ID))
		if p.RowAdmitted && (p.Kind == PendingRelease || progress != 0 && !pickupMoving) {
			return fmt.Errorf("sim: admitted pending row conflicts with retained progress")
		}
		if p.Kind != PendingPickup && (p.Slotted || p.Slot != 0) || p.Slot != 0 && !p.Slotted {
			return fmt.Errorf("sim: pending order carries a slot")
		}
		// A manual cast queued behind a paid wind-up stands beside it, and beside
		// the recovery of its release tick, until takePendingOrder runs it.
		castRow := p.IsCastRow()
		s := w.orderState(&e)
		if p.Kind != PendingScroll && (s.wait && !(castRow && !s.booked()) || s.scrollPending()) {
			return fmt.Errorf("sim: pending order conflicts with admitted cast")
		}
		if s.booked() && !(castRow && !p.RowAdmitted && s.paidWindUp()) {
			return fmt.Errorf("sim: pending order conflicts with book cast")
		}
		switch p.Kind {
		case PendingRelease, PendingPickupComplete, PendingScroll:
			if p.Target != 0 || p.Spell != 0 || p.X != 0 || p.Y != 0 {
				return fmt.Errorf("sim: pending order carries unused operands")
			}
		case PendingPickup, PendingCollect:
			if p.Target != 0 || p.Spell != 0 {
				return fmt.Errorf("sim: pickup order carries cast operands")
			}
			fallthrough
		case PendingCellCast:
			if p.Target != 0 || p.X < 0 || p.Y < 0 || p.X >= w.bounds.Width || p.Y >= w.bounds.Height {
				return fmt.Errorf("sim: pending order cell is invalid")
			}
		case PendingActorCast:
			if p.X != 0 || p.Y != 0 {
				return fmt.Errorf("sim: actor cast carries cell operands")
			}
		}
		if p.IsCastRow() && p.Spell == 0 {
			return fmt.Errorf("sim: pending cast has no spell")
		}
		if p.Kind == PendingPickupComplete && e.ActorState != actorStatePickupComplete {
			return fmt.Errorf("sim: pickup completion has no completion state")
		}
		if p.Kind == PendingPickupComplete {
			if err := pickupCompletionGroupsFault([]Entity{e}, w.groups, w.savedGroups); err != nil {
				return err
			}
		}
		if p.Kind == PendingScroll {
			if !s.scrollPending() || s.scrollBegun() {
				return fmt.Errorf("sim: pending scroll has no waiting pointer")
			}
		}
	}
	return nil
}
