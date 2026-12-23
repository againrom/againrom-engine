package game

import (
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// bookSpellAt is the Spell object in book slot spell of an actor's record, nil
// for a slot the book does not fill.
func bookSpellAt(doc *sav.DocumentData, actor *sav.DocumentRecordData, spell uint16) *sav.DocumentRecordData {
	refs, _ := savedObjectRefs(actor, "Spells")
	if spell == 0 || int(spell) > len(refs) || refs[spell-1] == 0 || int(refs[spell-1]) > len(doc.Objects) {
		return nil
	}
	return &doc.Objects[refs[spell-1]-1]
}

// bookSpellKey is the key of the Spell object in book slot spell, or 0.
func bookSpellKey(doc *sav.DocumentData, actor *sav.DocumentRecordData, spell uint16) uint32 {
	r := bookSpellAt(doc, actor, spell)
	if r == nil {
		return 0
	}
	key, _ := savedStructureValue(r, "This")
	return key
}

// savedSpellSlot is the book slot whose Spell object has the key, or 0.
func savedSpellSlot(doc *sav.DocumentData, actor *sav.DocumentRecordData, key uint32) uint16 {
	refs, _ := savedObjectRefs(actor, "Spells")
	for slot := uint16(1); key != 0 && int(slot) <= len(refs); slot++ {
		if r := bookSpellAt(doc, actor, slot); r != nil {
			if this, err := savedStructureValue(r, "This"); err == nil && this == key {
				return slot
			}
		}
	}
	return 0
}

// importHeldSpells reads the book Spell each saved actor holds in U64.
func importHeldSpells(w *sim.World, state *SnapshotSAVDocument) {
	var held map[sim.EntityID]uint16
	for _, b := range state.Actors {
		if b.Retired || b.ObjectIndex == 0 || int(b.ObjectIndex) > len(state.Document.Objects) {
			continue
		}
		r := &state.Document.Objects[b.ObjectIndex-1]
		key, _ := savedStructureValue(r, "U64")
		if slot := savedSpellSlot(state.Document, r, key); slot != 0 {
			if held == nil {
				held = map[sim.EntityID]uint16{}
			}
			held[b.EntityID] = slot
		}
	}
	w.SetHeldSpells(held)
}

// writeHeldSpells writes the held Spell of each actor whose U64 no current
// cast fills, after sealCastSources has set the actors with no cast idle.
func writeHeldSpells(doc *sav.DocumentData, held map[sim.EntityID]uint16) error {
	if len(held) == 0 {
		return nil
	}
	a, err := readCurrentActions(doc)
	if err != nil || a == nil {
		return err
	}
	for _, row := range a.Bindings {
		if row.Structure || row.Missing || row.Object == 0 || int(row.Object) > len(doc.Objects) || held[row.ID] == 0 {
			continue
		}
		r := &doc.Objects[row.Object-1]
		key, err := savedStructureValue(r, "U64")
		item, _ := savedObjectRefs(r, "U68")
		if err != nil || key != 0 || len(item) != 0 && item[0] != 0 {
			continue
		}
		savedObjectSetValue(r, "U64", bookSpellKey(doc, r, held[row.ID]))
	}
	return nil
}
