package sim

import "maps"

// holdSpell keeps the Spell an actor's last book cast left in its active cast
// (UNIT-373), 0 once an item's cast ended the hold. No tick reads it, so the
// byte form does not carry it. A staged World copy shares the map.
func (w *World) holdSpell(id EntityID, spell uint16) {
	if w.heldSpells[id] == spell {
		return
	}
	next := make(map[EntityID]uint16, len(w.heldSpells)+1)
	maps.Copy(next, w.heldSpells)
	if next[id] = spell; spell == 0 {
		delete(next, id)
	}
	w.heldSpells = next
}

// HeldSpells is each actor's held book Spell; it is read, not changed.
func (w *World) HeldSpells() map[EntityID]uint16 { return w.heldSpells }

// SetHeldSpells puts back what HeldSpells gave.
func (w *World) SetHeldSpells(v map[EntityID]uint16) { w.heldSpells = v }

func (w *World) remapHeldSpells(ids map[EntityID]EntityID) {
	held := w.heldSpells
	w.heldSpells = nil
	for id, spell := range held {
		if to, known := ids[id]; known {
			w.holdSpell(to, spell)
		}
	}
}
