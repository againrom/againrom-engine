package sim

import (
	"fmt"
	"slices"

	"againrom/pkg/rules"
)

// OriginalActorSpellbook changes only the persisted book and membership.
// The importer resolves identity without refreshing source parameters.
// The profile admits legacy creature-book repair (DIV-1729).
type OriginalActorSpellbook struct {
	ID          EntityID
	KnownSpells uint32
	Book        Spellbook
	// CreatureSpells replaces the actor's slots when HasCreatureSpells. An
	// all-zero source over an actor constructed with class slots keeps the
	// class value: no original record of such a class holds a zero block.
	CreatureSpells    [CreatureSpellSlots]CreatureSpell
	HasCreatureSpells bool
	// Gone are spells of absent mods. LOAD takes them from every book once the
	// World stands, so the book is judged without them.
	Gone uint32
}

// spellsPastBook reports that known names a spell past the book's slots and
// that each such spell is a row of the world's spell table: a spell a mod
// brings under a number no book slot has, or one of gone.
func (w *World) spellsPastBook(known, gone uint32) bool {
	if known&1 != 0 {
		return false
	}
	found := false
	for id := BookIDs + 1; id < SpellIDLimit; id++ {
		if known&(1<<id) == 0 {
			continue
		}
		if gone&(1<<id) == 0 && !w.admitsSpellID(id) {
			return false
		}
		found = true
	}
	return found
}

// admitsSpellID reports whether id can stand as the spell of an actor's book,
// its admitted book selection or an effect it carries: 0 (none), a slot of the
// book, or a spell past the slots that is a row of the world's spell table.
func (w *World) admitsSpellID(id int) bool {
	if id >= 0 && id <= len(Spellbook{}.Slots) {
		return true
	}
	return id > 0 && id < SpellIDLimit && slices.ContainsFunc(w.spells, func(r SpellRule) bool { return int(r.ID) == id })
}

// SpellIDLimit bounds every spell id: an actor's known spells are a 32-bit
// mask. A reader of a saved id checks only this bound and leaves the World to
// decide a spell past the book's slots by its table.
const SpellIDLimit = rules.SpellNumberLimit

func (w *World) ImportOriginalActorSpellbooks(books []OriginalActorSpellbook) error {
	at, err := joinActors(w, "original actor spellbooks", books, func(b OriginalActorSpellbook) EntityID { return b.ID })
	if err != nil {
		return err
	}
	for i, book := range books {
		if !w.entities[at[i]].livingOrDying() && !w.originalCorpseEntity(book.ID) {
			return fmt.Errorf("original actor spellbooks: entity %d is not living, dying or a loaded corpse", book.ID)
		}
		switch book.Book.State {
		case BookAbsent, BookPresent:
		case BookNativeAbsent, BookNativePresent:
			if !w.spellsPastBook(book.KnownSpells, book.Gone) {
				return fmt.Errorf("original actor spellbooks: entity %d has a native book mode without a table spell past the book", book.ID)
			}
		default:
			return fmt.Errorf("original actor spellbooks: entity %d has no source presence", book.ID)
		}
		if book.KnownSpells&^book.Gone&bookIDMask>>(w.bookSpellCount()+1) != 0 {
			return fmt.Errorf("original actor spellbooks: entity %d knows a spell past its game's book", book.ID)
		}
		if err := book.Book.Validate(book.KnownSpells); err != nil {
			return fmt.Errorf("original actor spellbooks: entity %d: %w", book.ID, err)
		}
	}
	for i, book := range books {
		e := &w.entities[at[i]]
		if !w.game.fillsEmptyCreatureBook || book.KnownSpells != 0 || e.Humanoid || e.KnownSpells == 0 || !e.Book.HasInstances() {
			e.KnownSpells, e.Book = book.KnownSpells, book.Book
		}
		if book.HasCreatureSpells && (book.CreatureSpells != [CreatureSpellSlots]CreatureSpell{} || !e.hasCreatureSpells()) {
			e.CreatureSpells = book.CreatureSpells
		}
	}
	return nil
}
