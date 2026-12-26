package sim

import (
	"fmt"
	"slices"
)

// OriginalActorAction is an admission batch, not another persisted graph.
// The ordinary actor programme owns its run deadline, attack phase/countdown,
// target and surviving kill attribution. EntityID references have already
// passed the document's exact key map at the game boundary.
type OriginalActorAction struct {
	Entity                 EntityID
	HasTarget              bool
	Target                 EntityID
	Phase                  AttackPhase
	Countdown              int32
	PendingAttackTarget    EntityID
	HasPendingAttackTarget bool
	// TargetKind and PendingAttackTargetKind tell a unit from a structure, which
	// stands in the same words (UNIT-649).
	TargetKind, PendingAttackTargetKind AttackTargetKind
	// Struck is the active victim word actor+0x5c names between strikes, and
	// Stands an order of pending 6, which turns to its victim and does not
	// walk (UNIT-625).
	Struck       EntityID
	StruckKind   AttackTargetKind
	HasStruck    bool
	Stands       bool
	HasCredit    bool
	Credit       EntityID
	CreditSpell  int8
	ActorState   uint8
	PostX, PostY int32
	// CastWait is a book cast's remaining recovery (MAGIC-CADENCE-126), in
	// steps (RecoverySteps).
	CastWait uint16
	// Stored is an attack order of pending kind 0, and Pickup a pick-up order
	// for the sack at its cell: the group pass reads both (AI-356, AI-458).
	Stored, Pickup   bool
	PickupX, PickupY int32
}

func (w *World) ImportOriginalActorActions(actions []OriginalActorAction) error {
	at, err := joinActors(w, "actor actions", actions, func(a OriginalActorAction) EntityID { return a.Entity })
	if err != nil {
		return err
	}
	staged := *w
	staged.entities = append([]Entity(nil), w.entities...)
	for k, a := range actions {
		i := at[k]
		e := &staged.entities[i]
		state := a.ActorState
		if escortState(state) {
			// A raw escort state becomes native state only with its repaired
			// target. Unresolved source orders stay pending in SavedGroups.
			o := staged.savedOrder(a.Entity)
			if (!e.Alive() && !e.HealthOnly()) || o == nil || o.State != uint32(state) || !o.EscortBound || !savedEscortBindingValid(*o, staged.entities, staged.originalDead) {
				state = 0
			} else {
				e.EscortTarget, e.HasEscortTarget, e.EscortRange = o.EscortTarget, true, o.Raw[0x70]
				switch o.Raw[8] {
				case 4:
					e.EscortOrder = escortOrderClose
				case 0xb:
					e.EscortOrder = escortOrderIdle
				}
				e.EscortTurnPending = o.Raw[0x54] != 0
			}
		}
		if state == actorStateSupport && !staged.supportState(uint32(state)) {
			// Only the second game has L's order; elsewhere the raw state
			// stays unforwarded, as before it was named.
			state = 0
		}
		if !e.Alive() && !e.HealthOnly() && livingOnlyState(state) {
			// A body holds no order a living actor holds: the state is
			// residue, dropped as the World constructor drops it.
			state = 0
		}
		if state != 0 {
			e.ActorState, e.PostX, e.PostY = state, a.PostX, a.PostY
		}
		if a.HasTarget {
			// HERO-DYINGTICK-145: a pursuer whose blow lands while it is still
			// charging keeps that order frozen through its own dying window,
			// because the per-tick dying branch never reaches the order
			// machine that would otherwise clear it. A restored batch is
			// therefore admitted for a still-dying entity on the same terms as
			// a living one; only a torn-down or otherwise absent entity is
			// refused here.
			unit := a.TargetKind == AttackTargetUnit
			if unit && (a.Target == a.Entity || indexOfEntity(staged.entities, a.Target) < 0) || !unit && indexOfStructure(staged.structures, StructureID(a.Target)) < 0 ||
				!e.Alive() && !e.Dying() && !e.HealthOnly() {
				return fmt.Errorf("sim: actor %d has invalid restored attack target", a.Entity)
			}
			e.AttackTarget, e.HasAttackTarget, e.AttackTargetKind = a.Target, true, a.TargetKind
			e.AcquirePursuit = unit && a.Stands && !a.HasPendingAttackTarget
			e.AttackPhase, e.AttackCountdown = a.Phase, a.Countdown
			if _, release := staged.weaponSpell(*e); a.Phase == AttackCasting && !release {
				e.AttackPhase = AttackCharging
			}
			if err := attackFault(*e); err != nil {
				return fmt.Errorf("sim: actor %d restored attack: %w", a.Entity, err)
			}
		}
		if e.Alive() || e.HealthOnly() {
			e.CastWait = max(e.CastWait, a.CastWait)
		}
		if a.HasCredit {
			if indexOfEntity(staged.entities, a.Credit) < 0 {
				return fmt.Errorf("sim: actor %d has invalid restored credit", a.Entity)
			}
			e.KillCreditSource, e.HasKillCredit = a.Credit, true
		}
		if a.HasPendingAttackTarget && a.PendingAttackTargetKind == AttackTargetStructure {
			at := indexOfStructure(staged.structures, StructureID(a.PendingAttackTarget))
			a.HasPendingAttackTarget = at >= 0 && staged.structures[at].physicalTarget()
		}
		if at := indexOfEntity(staged.entities, a.PendingAttackTarget); a.HasPendingAttackTarget && a.PendingAttackTargetKind == AttackTargetUnit && at >= 0 && !staged.entities[at].OrdinaryTargetable() {
			// The order's word keeps the number of a victim that fell behind
			// the strike (AI-636, SAV-1867); the World queues no body.
			a.HasPendingAttackTarget = false
		}
		if a.HasPendingAttackTarget && !staged.usingStructure(a.Entity) {
			// The pending order is an attack, so no walk is pending beside it.
			if e.HasTarget {
				staged.routes = slices.Clone(staged.routes)
				staged.routes[i] = nil
				e.clearTarget()
			}
			e.PendingAttackTarget, e.PendingAttackTargetKind, e.HasPendingAttackTarget = a.PendingAttackTarget, a.PendingAttackTargetKind, true
			if a.Stands && a.PendingAttackTargetKind == AttackTargetUnit {
				e.PendingAttackRow = QueuedTurns
			}
		}
		if a.Stored && e.HasAttackTarget {
			e.PendingOrder.Stored = true
		}
		if _, inside := staged.cellIndex(a.PickupX, a.PickupY); a.Pickup && inside && e.Alive() {
			e.PendingOrder = PendingOrder{Kind: PendingPickup, X: a.PickupX, Y: a.PickupY, Stored: true}
		}
		if a.HasStruck {
			staged.noteStruck(a.Entity, StruckVictim{Target: a.Struck, Kind: a.StruckKind})
		}
		e.KillCreditSpell = a.CreditSpell
	}
	if err := staged.pendingAttackFault(); err != nil {
		return err
	}
	w.entities, w.struck, w.routes = staged.entities, staged.struck, staged.routes
	w.normaliseSavedTargetOrders()
	return nil
}
