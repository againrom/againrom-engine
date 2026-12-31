package sim

import (
	"encoding/binary"
	"slices"
)

// A hold says that the player himself changed the hands of a hero with sets in
// this fight. It is the number of quiet steps in a row that end the fight, and
// heldBare says that he left the weapon hand empty.
const (
	quietSteps uint8 = 16
	heldBare   uint8 = 0x80

	handHoldFormVersion byte = 183
)

func validHold(h uint8) bool { return h != 0 && h&^heldBare-1 < quietSteps }

func (w *World) setHandHold(id EntityID, hold uint8) {
	if k, ok := w.handRow(id); ok && w.handSets[k].hold != hold {
		w.handSets = slices.Clone(w.handSets)
		w.handSets[k].hold = hold
	}
}

// holdHands begins the hold of unit id after an order of the player that did
// change a hand. A World whose mods choose no weapon holds nothing.
func (w *World) holdHands(id EntityID) {
	i := indexOfEntity(w.entities, id)
	if w.weaponTurn == nil || i < 0 {
		return
	}
	hold := quietSteps
	if bareHand(w.equipment[i][0]) {
		hold |= heldBare
	}
	w.setHandHold(id, hold)
}

// ageHandHolds counts the quiet steps of each hold and ends one whose weapon
// left the hand by no order to wear: lost, dropped or sold.
func (w *World) ageHandHolds(ruled bool) {
	for _, row := range w.handSets {
		if row.hold == 0 {
			continue
		}
		i, bare := indexOfEntity(w.entities, row.actor), row.hold&heldBare
		hold := bare | quietSteps
		switch {
		case !ruled || bare == 0 && bareHand(w.equipment[i][0]):
			hold = 0
		case w.quietStep(i):
			if hold = row.hold - 1; hold == bare {
				hold = 0
			}
		}
		w.setHandHold(row.actor, hold)
	}
}

// quietStep: unit i attacks nobody, no living enemy aims at him, and the sight
// of the weapon decision finds no enemy. The sight is asked last.
func (w *World) quietStep(i int) bool {
	e := &w.entities[i]
	if e.HasAttackTarget || e.HasPendingAttackTarget {
		return false
	}
	for k := range w.entities {
		t := &w.entities[k]
		aims := t.HasAttackTarget && t.AttackTargetKind == AttackTargetUnit && t.AttackTarget == e.ID ||
			t.HasPendingAttackTarget && t.PendingAttackTargetKind == AttackTargetUnit && t.PendingAttackTarget == e.ID
		if aims && t.Alive() && w.standingFoe(e.Owner, t) {
			return false
		}
	}
	if !e.InLife(LifeStanding) || e.OffMap {
		return true
	}
	enemy, _ := w.weaponSight(i, -1)
	return enemy < 0
}

// handHoldRows carries the holds; a World with none keeps the bytes it had.
var handHoldRows = formSection{
	version: handHoldFormVersion, what: "hand hold", size: 5,
	write: func(w *World, b []byte) []byte {
		for _, r := range w.handSets {
			if r.hold != 0 {
				b = append(binary.LittleEndian.AppendUint32(b, uint32(r.actor)), r.hold)
			}
		}
		return b
	},
	read: func(next *World, rows []byte) bool {
		next.handSets = slices.Clone(next.handSets)
		for ; len(rows) != 0; rows = rows[5:] {
			k, ok := next.handRow(EntityID(binary.LittleEndian.Uint32(rows)))
			if !ok || next.handSets[k].hold != 0 || !validHold(rows[4]) {
				return false
			}
			next.handSets[k].hold = rows[4]
		}
		return true
	},
}
