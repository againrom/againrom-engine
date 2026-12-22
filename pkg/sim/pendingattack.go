package sim

import (
	"encoding/binary"
	"fmt"
	"maps"
)

// An actor holds two victims (UNIT-625, R2-ENGINE-5580). The queued one is the order's, word
// ord+0x0c: PendingAttackTarget behind a running strike, else AttackTarget.
// The active one is the running strike's, word actor+0x5c: AttackTarget from
// the charge load to the end of recovery, else the last one struck. No tick
// reads the last one struck, so the byte form does not carry it.
type StruckVictim struct {
	Target EntityID
	Kind   AttackTargetKind
}

// noteStruck keeps the victim the strike actor id now loads is aimed at. The
// map is replaced, not changed: a staged World copy shares it.
func (w *World) noteStruck(id EntityID, v StruckVictim) {
	if held, ok := w.struck[id]; ok && held == v {
		return
	}
	next := make(map[EntityID]StruckVictim, len(w.struck)+1)
	maps.Copy(next, w.struck)
	next[id] = v
	w.struck = next
}

// StruckVictims is each actor's last struck victim; it is read, not changed.
func (w *World) StruckVictims() map[EntityID]StruckVictim { return w.struck }

// SetStruckVictims puts back what StruckVictims gave.
func (w *World) SetStruckVictims(v map[EntityID]StruckVictim) { w.struck = v }

// ActiveVictim is the victim word actor+0x5c names, while the World holds it.
func (w *World) ActiveVictim(e Entity) (EntityID, AttackTargetKind, bool) {
	if e.HasAttackTarget && !w.BetweenStrikes(e) {
		return e.AttackTarget, e.AttackTargetKind, true
	}
	v, ok := w.struck[e.ID]
	if !ok || !w.KeepsQueuedVictim() ||
		v.Kind == AttackTargetUnit && indexOfEntity(w.entities, v.Target) < 0 ||
		v.Kind == AttackTargetStructure && indexOfStructure(w.structures, StructureID(v.Target)) < 0 {
		return 0, AttackTargetUnit, false
	}
	return v.Target, v.Kind, true
}

// BetweenStrikes reports that e's order holds a victim no strike runs on: it
// stands at progress 0. A retreat keeps its own progress (AI-365).
func (w *World) BetweenStrikes(e Entity) bool {
	return w.KeepsQueuedVictim() && e.HasAttackTarget && e.AttackPhase == AttackReady && !(e.Retreat.Known && e.Retreat.Progress == 1)
}

// KeepsQueuedVictim reports whether a LOAD and a SAVE of this World's game
// read the two victim words by UNIT-625 and R2-ENGINE-5580.
func (w *World) KeepsQueuedVictim() bool {
	return w.game.orders.queuedVictim == queuedVictimCopied
}

type queuedVictimRule uint8

const (
	// queuedVictimReordered queues an explicit order alone; no game's profile
	// names it.
	queuedVictimReordered queuedVictimRule = iota
	// queuedVictimCopied queues the choice of every writer behind a running
	// strike; LOAD and SAVE hold both words.
	queuedVictimCopied
)

// queuedVictimTransfers make the queued victim the active one between two
// strikes.
var queuedVictimTransfers = [...]func(w *World, i int, victim EntityID, kind AttackTargetKind){
	queuedVictimReordered: (*World).reorderQueuedVictim,
	queuedVictimCopied:    (*World).copyQueuedVictim,
}

func (w *World) reorderQueuedVictim(i int, victim EntityID, kind AttackTargetKind) {
	w.orderAttack(i, victim, kind)
}

// copyQueuedVictim is no new order, except to an engaged actor or at a
// structure: it draws no creature cast, and the pending order stays what it
// was (UNIT-625).
func (w *World) copyQueuedVictim(i int, victim EntityID, kind AttackTargetKind) {
	e := &w.entities[i]
	if (e.ActorState == actorStateEngage || kind == AttackTargetStructure) && !w.orderStateAt(i).approaching() {
		w.orderAttack(i, victim, kind)
		return
	}
	row := e.PendingAttackRow
	if !w.castHolds(i, waitCastAction) && w.attachAttack(i, victim, kind, false) {
		w.setOrderRow(i, row)
	}
}

// QueuedRow is the pending order byte ord+0x08 of a queued victim: 5 walks to
// it, 6 turns to it, 0 idles. An active victim holds it as AcquirePursuit and
// PursuitIdle.
type QueuedRow uint8

const (
	QueuedWalks QueuedRow = iota
	QueuedTurns
	QueuedIdles
)

// orderVictim is the order's own victim, word ord+0x0c (UNIT-625,
// R2-ENGINE-5580).
func (w *World) orderVictim(e Entity) (EntityID, AttackTargetKind, bool) {
	if w.KeepsQueuedVictim() {
		return e.RequestedAttackTarget()
	}
	return e.AttackTarget, e.AttackTargetKind, e.HasAttackTarget
}

// orderRow is the pending order of the victim orderVictim names.
func (w *World) orderRow(e Entity) QueuedRow {
	switch {
	case e.HasPendingAttackTarget && w.KeepsQueuedVictim():
		return e.PendingAttackRow
	case e.AcquirePursuit:
		return QueuedTurns
	case e.PursuitIdle:
		return QueuedIdles
	}
	return QueuedWalks
}

// setOrderRow writes the row beside the victim it describes, and reports
// whether that is a unit: a structure is always walked to.
func (w *World) setOrderRow(i int, row QueuedRow) bool {
	e := &w.entities[i]
	if _, kind, ok := w.orderVictim(*e); !ok || kind != AttackTargetUnit {
		return false
	}
	if e.HasPendingAttackTarget && w.KeepsQueuedVictim() {
		e.PendingAttackRow = row
	} else {
		e.AcquirePursuit, e.PursuitIdle = row == QueuedTurns, row == QueuedIdles
	}
	return true
}

// QueuedVictimWord is the word ord+0x0c for an actor whose requested victim
// has this key. Behind a running strike a word that names no targetable
// object keeps its number (SAV-1867): no read route clears it (AI-636).
func (w *World) QueuedVictimWord(e Entity, o SavedActorOrder, requested uint32) uint32 {
	held := binary.LittleEndian.Uint32(o.Raw[0xc:])
	if !w.KeepsQueuedVictim() || held == 0 || held == requested || e.HasPendingAttackTarget || !e.cycleLoaded() {
		return requested
	}
	for i := range w.entities {
		if t := &w.entities[i]; t.SourceBinding.Identity == held && t.OrdinaryTargetable() {
			return requested
		}
	}
	for _, s := range w.savedStructures {
		if s.SourceKey == held {
			return requested
		}
	}
	return held
}

func (e *Entity) clearPendingAttack() {
	e.PendingAttackTarget, e.PendingAttackTargetKind, e.HasPendingAttackTarget = 0, AttackTargetUnit, false
	e.PendingAttackRow = QueuedWalks
}

func (e Entity) RequestedAttackTarget() (EntityID, AttackTargetKind, bool) {
	if e.HasPendingAttackTarget {
		return e.PendingAttackTarget, e.PendingAttackTargetKind, true
	}
	return e.AttackTarget, e.AttackTargetKind, e.HasAttackTarget
}

func (w *World) pendingAttackValid(i int) bool {
	e := w.entities[i]
	if e.PendingAttackTargetKind == AttackTargetStructure {
		at := indexOfStructure(w.structures, StructureID(e.PendingAttackTarget))
		return at >= 0 && w.structures[at].physicalTarget()
	}
	at := indexOfEntity(w.entities, e.PendingAttackTarget)
	return at >= 0 && at != i && w.entities[at].OrdinaryTargetable() && !w.entities[at].OffMap && !w.invisibleToActor(i, at) && !w.targetVetoed(i, at)
}

func (w *World) takePendingAttacks() {
	for i := range w.entities {
		e := &w.entities[i]
		if !e.HasPendingAttackTarget || !e.Alive() || e.OffMap {
			continue
		}
		if !w.pendingAttackValid(i) {
			e.clearPendingAttack()
			continue
		}
		if !e.atLoadTurn() {
			continue
		}
		queuedVictimTransfers[w.game.orders.queuedVictim](w, i, e.PendingAttackTarget, e.PendingAttackTargetKind)
	}
}

func (w *World) pendingAttackFault() error {
	for i, e := range w.entities {
		if e.PendingAttackRow > QueuedIdles || e.PendingAttackRow != QueuedWalks && (!e.HasPendingAttackTarget || e.PendingAttackTargetKind != AttackTargetUnit) {
			return fmt.Errorf("sim: a pending attack's order requires a unit victim")
		}
		if !e.HasPendingAttackTarget {
			if e.PendingAttackTarget != 0 || e.PendingAttackTargetKind != AttackTargetUnit {
				return fmt.Errorf("sim: absent pending attack carries operands")
			}
			continue
		}
		if e.PendingAttackTargetKind > AttackTargetStructure || !e.Alive() && !e.Dying() && !e.HealthOnly() || e.HasTarget || e.TargetX != 0 || e.TargetY != 0 || e.Stall != 0 || len(w.routes[i]) != 0 || w.usingStructure(e.ID) {
			return fmt.Errorf("sim: pending attack conflicts with actor or movement state")
		}
		if e.HasAttackTarget && e.AttackTarget == e.PendingAttackTarget && e.AttackTargetKind == e.PendingAttackTargetKind {
			return fmt.Errorf("sim: pending attack repeats its active victim")
		}
		if e.PendingAttackTargetKind == AttackTargetUnit {
			at := indexOfEntity(w.entities, e.PendingAttackTarget)
			if at < 0 || at == i || !w.entities[at].OrdinaryTargetable() {
				return fmt.Errorf("sim: pending attack names an invalid actor")
			}
		} else {
			at := indexOfStructure(w.structures, StructureID(e.PendingAttackTarget))
			if at < 0 || !w.structures[at].physicalTarget() {
				return fmt.Errorf("sim: pending attack names an invalid structure")
			}
		}
	}
	return nil
}
