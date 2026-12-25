package sim

// castPhase is what an actor's book cast record is doing now.
type castPhase uint8

const (
	castNone castPhase = iota
	// castApproach walks a retained order into range (bookApproach).
	castApproach
	// castRefused holds a player's order whose way was refused (bookRefused).
	castRefused
	// castWaiting holds a retained order that waits for mana (bookPending).
	castWaiting
	castChargingUnpaid
	castChargingPaid
	// castRecovering is a retained record after its release: the recovery
	// count and the two boundary passes that end the cycle.
	castRecovering
)

// orderPhase is the one answer to "what is this actor's order doing now".
// The application of a cast happens inside the tick its wind-up reaches
// zero, so no tick ends in a releasing phase: a cast reads charging up to
// that tick and recovering after it.
type orderPhase uint8

const (
	orderPhaseNone orderPhase = iota
	orderPhaseStep
	orderPhaseQueued
	orderPhaseApproach
	orderPhaseWaiting
	orderPhaseChargingUnpaid
	orderPhaseChargingPaid
	orderPhaseRecovering
	orderPhaseScroll
	orderPhaseStriking
)

// orderState gathers every carrier of an actor's order in one value: the
// book cast record, the one-shot recovery CastWait, the scroll record, the
// player's cast row queued in PendingOrder, the step between two cells and
// the strike cycle. Every question about a cast in flight reads it.
type orderState struct {
	book   castPhase
	bookAt int
	// cell reports a book record aimed at a cell.
	cell     bool
	wait     bool
	scroll   uint8
	scrollAt int
	queued   bool
	step     bool
	strike   bool
}

const (
	scrollNone uint8 = iota
	scrollReserved
	scrollStarted
)

func (w *World) orderState(e *Entity) orderState {
	var s orderState
	if k, ok := w.bookCastIndex(e.ID); ok {
		s.bookAt, s.cell = k, w.bookCasts[k].AtCell
		switch c := w.bookCasts[k]; c.Phase {
		case bookApproach:
			s.book = castApproach
		case bookRefused:
			s.book = castRefused
		case bookPending:
			s.book = castWaiting
		case bookCharging:
			s.book = castChargingUnpaid
			if c.Paid {
				s.book = castChargingPaid
			}
		default:
			s.book = castRecovering
		}
	}
	s.wait = e.CastWait != 0
	if k, ok := w.scrollIndex(e.ID); ok {
		s.scroll, s.scrollAt = scrollReserved, k
		if w.scrollCasts[k].Started {
			s.scroll = scrollStarted
		}
	}
	s.queued = e.PendingOrder.IsCastRow()
	s.step = e.Transit != 0 || w.motionActive(e.ID)
	s.strike = !e.atLoadTurn()
	return s
}

func (w *World) orderStateAt(i int) orderState { return w.orderState(&w.entities[i]) }

// phase is the order's leading phase: the cast that owns the body first,
// then a scroll, a strike, a queued cast, a retained order and the step.
func (s orderState) phase() orderPhase {
	switch {
	case s.book == castChargingPaid:
		return orderPhaseChargingPaid
	case s.book == castChargingUnpaid:
		return orderPhaseChargingUnpaid
	case s.book == castRecovering || s.wait:
		return orderPhaseRecovering
	case s.scroll != scrollNone:
		return orderPhaseScroll
	case s.strike:
		return orderPhaseStriking
	case s.queued:
		return orderPhaseQueued
	case s.book == castApproach || s.book == castRefused:
		return orderPhaseApproach
	case s.book == castWaiting:
		return orderPhaseWaiting
	case s.step:
		return orderPhaseStep
	}
	return orderPhaseNone
}

// CastWindUp is the admitted cast actor id is winding up and the steps passed
// since its admission. A cast that still waits for its caster's turn or step
// is not admitted, nor is one short of its cost. A cast paid at its admission
// stays admitted wherever its target goes.
func (w *World) CastWindUp(id EntityID) (start CastStart, elapsed int, ok bool) {
	ci := indexOfEntity(w.entities, id)
	if ci < 0 || !w.entities[ci].Alive() {
		return CastStart{}, 0, false
	}
	e := w.entities[ci]
	charge := castWindupTicks(e)
	if s := w.orderStateAt(ci); s.charging() {
		c := w.bookCasts[s.bookAt]
		f := c.flight()
		rule, known := w.bookSpell(e, uint32(f.Spell))
		if !known || !bookAdmitted(c, rule) || c.Remaining == charge && !c.Paid &&
			(w.stepHoldsCast(ci) || w.castHeldNextTick(ci, c)) {
			return CastStart{}, 0, false
		}
		return CastStart{Caster: id, Spell: f.Spell}, max(int(charge)-int(c.Remaining), 0), true
	}
	if k, reading := w.scrollIndex(id); reading && w.scrollCasts[k].Started {
		c := w.scrollCasts[k]
		spell, _, known := itemCastSpell(c.Item)
		if !known || c.Remaining == charge && (w.stepHoldsCast(ci) || w.turnHeldNextTick(ci)) {
			return CastStart{}, 0, false
		}
		return CastStart{Caster: id, Spell: spell}, max(int(charge)-int(c.Remaining), 0), true
	}
	if rule, casting := w.weaponSpell(e); casting && e.HasAttackTarget && e.AttackPhase == AttackCasting {
		return CastStart{Caster: id, Spell: rule.ID}, int(max(w.chargeTicks(e)-int64(e.AttackCountdown), 0)), true
	}
	return CastStart{}, 0, false
}

// approaching reports a retained book order walking into range.
func (s orderState) approaching() bool { return s.book == castApproach }

// castKind is the pending kind the order holds for its book record, from the
// arming of its approach on: CastOrderKind of its aim, or 0 without a record
// and after a refused way (AI-1296, R2-ENGINE-3687).
func (s orderState) castKind() uint8 {
	if s.book == castNone || s.book == castRefused {
		return 0
	}
	return CastOrderKind(s.cell)
}

// CastOrderKind is an order's pending kind for a cast: 8 at a unit, 9 at a
// cell (MAGIC-569, MAGIC-239).
func CastOrderKind(atCell bool) uint8 {
	if atCell {
		return 9
	}
	return 8
}

// PendingCastKind is the pending kind actor id's order holds for its book
// cast; a SAVE writes it at order +8. A walk ordered while the cast runs has
// stored its own kind 1 there (AI-1512).
func (w *World) PendingCastKind(id EntityID) uint8 {
	if i := indexOfEntity(w.entities, id); i >= 0 {
		s, e := w.orderStateAt(i), &w.entities[i]
		runs := s.charging() || s.book == castRecovering
		if runs && e.HasTarget && !e.HasAttackTarget && !e.HasEscortTarget {
			return 1
		}
		return s.castKind()
	}
	return 0
}

// recoveryWaiting reports the one-shot recovery interval left by a release.
func (s orderState) recoveryWaiting() bool { return s.wait }

// scrollBegun reports a scroll cast past its reservation: its wind-up runs.
func (s orderState) scrollBegun() bool { return s.scroll == scrollStarted }

// booked reports a book cast record whose pending kind stands or whose cast
// runs. A refused one holds neither, so a strike may run beside it.
func (s orderState) booked() bool { return s.book != castNone && s.book != castRefused }

// refused reports a player's cast order that waits for the next AI pass.
func (s orderState) refused() bool { return s.book == castRefused }

// charging reports a book cast winding up, paid or not.
func (s orderState) charging() bool {
	return s.book == castChargingUnpaid || s.book == castChargingPaid
}

// paidWindUp reports a book cast winding up after its cost was spent. Once
// the mana is spent the cast completes: no order cancels or restarts it.
func (s orderState) paidWindUp() bool { return s.book == castChargingPaid }

// scrollPending reports a scroll cast from its reservation to its release.
func (s orderState) scrollPending() bool { return s.scroll != scrollNone }

// castBusy reports a cast that owns the actor's next action: a queued cast
// row, a scroll, a one-shot recovery or a book record past its approach.
func (s orderState) castBusy() bool {
	return s.queued || s.scroll != scrollNone || s.wait || s.booked() && s.book != castApproach
}

// ownsBody reports a cast that holds the body in place: the wind-up, the
// recovery after the release and a started scroll. The original keeps a
// cast's progress through its recovery, and a move order waits for its exit
// (MAGIC-311, AI-491).
func (s orderState) ownsBody() bool {
	return s.charging() || s.book == castRecovering || s.wait || s.scrollBegun()
}

// waitByte is the byte a recovery wait is written as, and whether the wait
// is wrappedRecovery, which that byte holds as 0.
func waitByte(e Entity) (b uint8, wrapped bool) {
	return uint8(e.CastWait), e.CastWait == wrappedRecovery
}
