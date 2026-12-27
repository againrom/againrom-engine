package game

import (
	"fmt"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// A current book owns S08/S09/S0A/S0C (MAGIC-SPELL-001). A shared Spell
// object can be reused only when every incoming edge asks for that same value.
// In particular an independently changed book must not rewrite a weapon Spell.
func projectCurrentBookGraph(b *generatedDocumentBuilder, state *SnapshotSAVDocument, world *sim.World, ordinaryRange bool) error {
	b.doc.Objects = slices.Clone(b.doc.Objects)
	entities := map[sim.EntityID]sim.Entity{}
	for _, e := range world.Entities() {
		entities[e.ID] = e
	}
	// An actor that died in play and left the field keeps his book in his body
	// (SAV-DEADLOAD-125); a body the file gave dead keeps its record's.
	departed := departedActors(world)
	for _, d := range world.OriginalDeadActors() {
		delete(departed, d.ID)
	}
	incoming := savedDocumentIncoming(&b.doc)
	type request struct {
		actor int
		slot  int
		old   archiveIndex
		value sim.SourceItemSpell
	}
	var requests []request
	uses := map[archiveIndex][]sim.SourceItemSpell{}
	roots := map[sim.EntityID][sim.BookWireSlots]sim.SavedObjectID{}
	indices := map[sim.SavedObjectID]archiveIndex{}
	if registry := world.SavedObjects(); registry != nil {
		for _, root := range registry.BookRoots {
			roots[root.Entity] = root.Slots
		}
		if state.Objects != nil {
			indices = savedObjectIndices(state.Objects)
		}
	}
	for _, a := range state.Actors {
		e, ok := entities[a.EntityID]
		if a.Retired {
			body, held := departed[a.EntityID]
			if !held || a.ObjectIndex == 0 {
				continue
			}
			e, ok = sim.Entity(*body.Body), true
		}
		if !ok {
			return fmt.Errorf("current book actor %d is absent", a.EntityID)
		}
		if e.Book.State == sim.BookLegacy {
			flags, err := savedStructureValue(&b.doc.Objects[a.ObjectIndex-1], "U4C")
			if err != nil {
				return err
			}
			// The original gives an actor its book and the mage bit together
			// (HERO-277) and tests the book to tell a caster: a fighter's
			// record has none, unless a loaded file gave him one.
			present := e.Book.WirePresent(e.KnownSpells) || e.ActorLoad.Source.HasSpellbook || flags&2 != 0
			e.Book.State = sim.BookAbsent
			if present {
				e.Book.State = sim.BookPresent
			}
			// The legacy mask keeps the ids the game's book holds: the
			// second game's book holds a 29th spell past the record's
			// first 28 slots.
			e.KnownSpells &= uint32(1)<<(sim.BookSpellCount(world.SpellGame())+1) - 2 | sim.BroughtSpells(world.SpellGame(), world.Spells())
			// A brought spell past the book's numbers takes a native mode.
			if e.KnownSpells>>(sim.BookIDs+1) != 0 {
				if e.Book, e.KnownSpells, err = sim.RestoreBookMode(e.Book, e.KnownSpells, sim.BookLegacy, nil, 0); err != nil {
					return err
				}
			}
			for _, rule := range world.Spells() {
				if slot := e.Book.Slot(rule.ID); slot != nil && e.KnownSpells&(1<<rule.ID) != 0 {
					slot.ManaCost = uint16(rule.ManaCost)
					if rule.Defensive {
						slot.Defensive = 1
					}
				}
			}
			if !ordinaryRange || world.Rules().HasSpellFormulas() {
				sim.RefreshBook(world.Rules(), &e, world.Spells())
			} else {
				sim.RefreshOriginalBook(&e, world.Spells())
			}
		}
		if err := e.Book.Validate(e.KnownSpells); err != nil {
			return err
		}
		r := &b.doc.Objects[a.ObjectIndex-1]
		var old []archiveIndex
		for _, refs := range r.RefSlots {
			if refs.Name == "Spells" {
				old = refs.Objects
			}
		}
		for _, ref := range old {
			if ref != 0 {
				incoming[ref]--
			}
		}
		savedObjectSetValue(r, "HasSpellbook", 0)
		r.RefSlots = slices.DeleteFunc(slices.Clone(r.RefSlots), func(v sav.DocumentRefsData) bool { return v.Name == "Spells" })
		r.Counts = slices.DeleteFunc(slices.Clone(r.Counts), func(v sav.DocumentCountData) bool { return v.Name == "Spells" })
		if !e.Book.HasInstances() {
			r.Values = slices.DeleteFunc(slices.Clone(r.Values), func(v sav.DocumentValueData) bool { return v.Name == "SpellsHeader" })
			continue
		}
		savedObjectSetValue(r, "HasSpellbook", 1)
		if _, err := savedStructureValue(r, "SpellsHeader"); err != nil {
			// No native field owns this opaque constructor word. Use the same
			// initial record as the existing fresh actor/book producer.
			initial := mustNewRecord(r.Class, "HasSpellbook")
			header, err := savedStructureValue(&initial, "SpellsHeader")
			if err != nil {
				return err
			}
			savedObjectSetValue(r, "SpellsHeader", header)
		}
		var slots []archiveIndex
		for slot := range sim.BookIDs {
			value := *e.Book.Slot(uint16(slot + 1))
			if e.KnownSpells&(1<<uint(slot+1)) == 0 {
				continue
			}
			for len(slots) <= slot {
				slots = append(slots, 0)
			}
			previous := archiveIndex(0)
			if slot < len(old) {
				previous = old[slot]
			}
			if id := roots[a.EntityID]; slot < len(id) && id[slot] != 0 {
				previous = indices[id[slot]]
				if previous == 0 {
					return fmt.Errorf("current book root has no ordinary Spell binding")
				}
			}
			v := sim.SourceItemSpell{Present: true, ID: uint8(slot + 1), Range: value.Range, Defensive: value.Defensive, ManaCost: value.ManaCost}
			if previous != 0 {
				if int(previous) > len(b.doc.Objects) || b.doc.Objects[previous-1].Class != "Spell" {
					return fmt.Errorf("book slot has invalid Spell binding")
				}
				uses[previous] = append(uses[previous], v)
			}
			requests = append(requests, request{int(a.ObjectIndex) - 1, slot, previous, v})
		}
		savedObjectSetRefs(r, "Spells", slots, true)
		mustSetCount(r, "Spells", uint32(len(slots)+1))
	}
	for _, q := range requests {
		index := q.old
		unchanged := false
		if index != 0 {
			previous, err := savedSpellRecord(&b.doc.Objects[index-1])
			if err != nil {
				return err
			}
			unchanged = previous.Value == q.value
		}
		exclusive := index != 0 && incoming[index] == 0
		for _, other := range uses[index] {
			exclusive = exclusive && other == q.value
		}
		if unchanged {
			// Other owners already reference these exact current operands.
		} else if exclusive {
			this, err := savedStructureValue(&b.doc.Objects[index-1], "This")
			if err != nil {
				return err
			}
			b.doc.Objects[index-1] = savedCurrentSpellRecord(sim.SavedSpellObject{Value: q.value, This: this})
		} else {
			var err error
			index, err = b.spell(q.value)
			if err != nil {
				return err
			}
		}
		r := &b.doc.Objects[q.actor]
		for i := range r.RefSlots {
			if r.RefSlots[i].Name == "Spells" {
				r.RefSlots[i].Objects[q.slot] = index
			}
		}
	}
	return nil
}
