package game

import (
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// currentBookSelectionRecord is the actor record of a row whose actor holds an
// admitted book selection, nil for a row without one.
func currentBookSelectionRecord(doc *sav.DocumentData, actions *currentActionData, row *sim.ActorContinuation) (*sav.DocumentRecordData, error) {
	if row.Current == nil || row.Current.AdmittedBookSpell == 0 {
		return nil, nil
	}
	var object archiveIndex
	for _, binding := range actions.Bindings {
		if binding.ID == row.Entity && !binding.Structure && !binding.Missing {
			object = binding.Object
			break
		}
	}
	if object == 0 || int(object) > len(doc.Objects) {
		return nil, fmt.Errorf("current book selection has no ordinary actor")
	}
	return &doc.Objects[object-1], nil
}

// finalizeCurrentBookSelection runs after the document's keys are complete:
// a selection whose Spell record had no key when the cast wire wrote U44
// takes the completed key. In the first game writeHandOverSpells writes U44
// last, over this key.
func finalizeCurrentBookSelection(doc *sav.DocumentData) error {
	actions, err := readCurrentActions(doc)
	if err != nil || actions == nil {
		return err
	}
	for i := range actions.Actions.Actors {
		row := &actions.Actions.Actors[i]
		record, err := currentBookSelectionRecord(doc, actions, row)
		if err != nil {
			return err
		}
		if record == nil {
			continue
		}
		if key, err := savedStructureValue(record, "U44"); err != nil {
			return err
		} else if key != 0 {
			continue
		}
		refs, _ := savedObjectRefs(record, "Spells")
		selected := row.Current.AdmittedBookSpell
		if int(selected) > len(refs) || refs[selected-1] == 0 || int(refs[selected-1]) > len(doc.Objects) {
			continue
		}
		key, err := savedStructureValue(&doc.Objects[refs[selected-1]-1], "This")
		if err != nil {
			return err
		}
		savedObjectSetValue(record, "U44", key)
	}
	return nil
}

func matchCurrentBookSelection(doc *sav.DocumentData, actions *currentActionData, table *mapload.Table) error {
	if recordRulesFor(tableEdition(table), missionRecord).handOver {
		return nil
	}
	for i := range actions.Actions.Actors {
		row := &actions.Actions.Actors[i]
		record, err := currentBookSelectionRecord(doc, actions, row)
		if err != nil {
			return err
		}
		if record == nil {
			continue
		}
		key, err := savedStructureValue(record, "U44")
		if err != nil {
			return err
		}
		refs, _ := savedObjectRefs(record, "Spells")
		selected := row.Current.AdmittedBookSpell
		if key == 0 && int(selected) > sim.BookIDs {
			// A selection past the book's slots has no Spell record to
			// match; the World admits it by its spell table.
			continue
		}
		if key != 0 && int(selected) <= len(refs) {
			ref := refs[selected-1]
			if ref != 0 && int(ref) <= len(doc.Objects) {
				value, err := savedStructureValue(&doc.Objects[ref-1], "This")
				if err != nil {
					return err
				}
				if value == key {
					continue
				}
			}
		}
		row.Current.AdmittedBookSpell = 0
		for slot, ref := range refs {
			if key == 0 || ref == 0 || int(ref) > len(doc.Objects) {
				continue
			}
			value, err := savedStructureValue(&doc.Objects[ref-1], "This")
			if err != nil {
				return err
			}
			if value == key {
				if row.Current.AdmittedBookSpell != 0 {
					return fmt.Errorf("ordinary book selection has ambiguous sparse slots")
				}
				row.Current.AdmittedBookSpell = uint16(slot + 1)
			}
		}
	}
	return nil
}

// handOverActor is an actor's last admitted Spell, those of its current casts,
// and whether a cast order waits or a scroll is in hand.
type handOverActor struct {
	admitted uint16
	casts    []uint16
	ordered  bool
}

// handOverActors are the rows of the actions leaf by record, nil without one.
func handOverActors(doc *sav.DocumentData) (map[archiveIndex]handOverActor, error) {
	a, err := readCurrentActions(doc)
	if err != nil || a == nil {
		return nil, err
	}
	rows := map[sim.EntityID]handOverActor{}
	for _, row := range slices.Concat(a.Held, a.Actions.Actors) {
		h := handOverActor{ordered: row.PendingOrder.IsCastRow() || row.PendingOrder.Kind == sim.PendingScroll}
		if row.Current != nil {
			h.admitted = row.Current.AdmittedBookSpell
		}
		if row.PendingOrder.IsCastRow() {
			h.casts = append(h.casts, row.PendingOrder.Spell)
		}
		rows[row.Entity] = h
	}
	for _, c := range a.Actions.Books {
		h := rows[c.Caster]
		h.casts = append(h.casts, c.Spell)
		rows[c.Caster] = h
	}
	for _, c := range a.Actions.Scrolls {
		h := rows[c.Caster]
		h.ordered = true
		rows[c.Caster] = h
	}
	out := map[archiveIndex]handOverActor{}
	for _, b := range a.Bindings {
		if row, ok := rows[b.ID]; ok && !b.Structure && !b.Missing {
			out[b.Object] = row
		}
	}
	return out, nil
}

// loadedHandOver is that row for a file without the leaf.
func loadedHandOver(doc *sav.DocumentData, r *sav.DocumentRecordData) (h handOverActor) {
	casting := func(name string) bool {
		b, err := savedMotionRaw(r, name, 4)
		return err == nil && (binary.LittleEndian.Uint32(b) == 0xd || binary.LittleEndian.Uint32(b) == 0xe)
	}
	if casting("U54") {
		key, _ := savedStructureValue(r, "U64")
		h.admitted = savedSpellSlot(doc, r, key)
	}
	item, _ := savedObjectRefs(r, "U68")
	h.ordered = casting("U50") || len(item) != 0 && item[0] != 0
	return h
}

// writeHandOverSpells is the last writer of U44: 0, but for a Spell a refused
// order left in the loaded record until the next cast order (SAV-1545). The
// Spell of its own cast an older build wrote there goes. An ended scroll or
// the same Spell ordered again leaves no trace, so then the left one stays.
func writeHandOverSpells(doc *sav.DocumentData, s *Snapshot) error {
	if !recordRulesFor(s.game.Edition(), missionRecord).handOver {
		return nil
	}
	now, err := handOverActors(doc)
	if err != nil {
		return err
	}
	type leftSpell struct {
		record *sav.DocumentRecordData
		key    uint32
		was    handOverActor
	}
	left := map[uint32]leftSpell{}
	loaded := s.SavedDocument.whole()
	if s.Mission != 0 && loaded != nil {
		rows, err := handOverActors(loaded)
		if err != nil {
			return err
		}
		for i := range loaded.Objects {
			r := &loaded.Objects[i]
			key, _ := savedStructureValue(r, "U44")
			if key == 0 {
				continue
			}
			was := rows[archiveIndex(i+1)]
			if rows == nil {
				was = loadedHandOver(loaded, r)
			} else if slices.ContainsFunc(append(was.casts, was.admitted), func(spell uint16) bool { return bookSpellKey(loaded, r, spell) == key }) {
				continue
			}
			if identity, _ := savedStructureValue(r, "Identity"); identity != 0 {
				left[identity] = leftSpell{r, key, was}
			}
		}
	}
	for i := range doc.Objects {
		r := &doc.Objects[i]
		held, err := savedStructureValue(r, "U44")
		if err != nil {
			continue
		}
		key, h := uint32(0), now[archiveIndex(i+1)]
		identity, _ := savedStructureValue(r, "Identity")
		if l, ok := left[identity]; ok && (!h.ordered || l.was.ordered) && (h.admitted == 0 || h.admitted == l.was.admitted) {
			key = bookSpellKey(doc, r, savedSpellSlot(loaded, l.record, l.key))
			if key == 0 && held == l.key {
				key = held // a dead record keeps its loaded word
			}
		}
		savedObjectSetValue(r, "U44", key)
	}
	return nil
}
