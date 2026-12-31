package sim

import (
	"encoding/json"
	"fmt"
	"math/bits"

	"againrom/pkg/intmath"
	"againrom/pkg/rules"
)

// BookState distinguishes old table-backed native actors from a source book.
// No producer infers a first book from mana or from learned membership.
type BookState uint8

const (
	BookLegacy BookState = iota
	BookAbsent
	BookPresent
	// These native modes keep membership that has no ordinary Spell slot.
	// Their low slots retain ordinary present/absent semantics independently.
	BookNativePresent
	BookNativeAbsent
)

// BookSpell contains exactly the persistent instance parameters. Damage and
// duration are scratch derived at application, not serialized Spell fields.
type BookSpell struct {
	Range, Defensive uint8
	ManaCost         uint16
}

// BookIDs is the highest spell id a book holds an instance of: the widest
// game's spell count (pinned by a test; untyped so ids compare as uint16). A
// spell a mod brings past it is known by its bit alone, in a native mode, and
// casts by its table row.
// Ids 1..len(Slots) have a slot in the entity record; the ids past them live in
// Beyond and ride in their own section of the World form.
const BookIDs = BookWireSlots + 1

// BookWireSlots is the number of book slots the SAV format and the entity
// record hold; a test pins it to sav.BookSlots.
const BookWireSlots = rules.SpellBookMax

// bookIDMask is the known-spell bits of the ids a book holds.
const bookIDMask = uint32(1)<<(BookIDs+1) - 2

type Spellbook struct {
	State  BookState
	Slots  [BookWireSlots]BookSpell // index is spell ID minus one; KnownSpells owns membership
	Beyond [BookIDs - BookWireSlots]BookSpell
}

// Slot is the instance of spell id in the book, nil for an id no book holds.
// It is the one place that turns an id into book storage.
func (b *Spellbook) Slot(id uint16) *BookSpell {
	switch {
	case id >= 1 && int(id) <= len(b.Slots):
		return &b.Slots[id-1]
	case int(id) > len(b.Slots) && int(id) <= BookIDs:
		return &b.Beyond[int(id)-len(b.Slots)-1]
	}
	return nil
}

// BookSpellCount is the highest spell number a book of game g holds: the
// game's spell count, at most BookIDs.
func BookSpellCount(g rules.SpellGame) int {
	return min(len(rules.SpellProfile(g)), BookIDs)
}

// keepsSpell reports a spell number w knows: a number of a book, or a spell a
// mod brings into w's table. A nil w knows the numbers of a book.
func (w *World) keepsSpell(id uint32) bool {
	return id >= 1 && (id <= BookIDs || w != nil && id < SpellIDLimit && BroughtSpells(w.SpellGame(), w.spells)&(1<<id) != 0)
}

// Forget is b and known without the spells of gone, in the mode the spells
// left need.
func (b Spellbook) Forget(known, gone uint32) (Spellbook, uint32) {
	known &^= gone
	for id := uint16(1); id <= BookIDs; id++ {
		if gone&(1<<id) != 0 && b.State != BookLegacy {
			*b.Slot(id) = BookSpell{}
		}
	}
	if known&^bookIDMask == 0 {
		switch b.State {
		case BookNativePresent:
			b.State = BookPresent
		case BookNativeAbsent:
			b.State = BookAbsent
		}
	}
	return b, known
}

// bookSpellCount is the highest spell number a book of w holds an instance of:
// its game's, or that of a spell a mod brings into w's table.
func (w *World) bookSpellCount() int {
	n, brought := BookSpellCount(w.SpellGame()), BroughtSpells(w.SpellGame(), w.spells)
	return max(n, bits.Len32(brought&bookIDMask)-1)
}

func (b Spellbook) HasInstances() bool {
	return b.State == BookPresent || b.State == BookNativePresent
}

func (b Spellbook) WirePresent(known uint32) bool {
	return b.HasInstances() || b.State == BookLegacy && known != 0
}

func (b Spellbook) hasNativeSpells() bool {
	return b.State == BookNativePresent || b.State == BookNativeAbsent
}

func (b Spellbook) Validate(known uint32) error {
	if b.State > BookNativeAbsent {
		return fmt.Errorf("invalid spellbook state %d", b.State)
	}
	if b.State == BookLegacy {
		if b.Slots != ([BookWireSlots]BookSpell{}) || b.Beyond != ([BookIDs - BookWireSlots]BookSpell{}) {
			return fmt.Errorf("legacy spellbook has instance parameters")
		}
		return nil
	}
	if b.hasNativeSpells() != (known & ^bookIDMask != 0) || !b.HasInstances() && known&bookIDMask != 0 {
		return fmt.Errorf("invalid source spellbook membership %#x", known)
	}
	for id := uint16(1); id <= BookIDs; id++ {
		if known&(uint32(1)<<id) == 0 && *b.Slot(id) != (BookSpell{}) {
			return fmt.Errorf("unlearned spell %d has parameters", id)
		}
	}
	return nil
}

// BookRuleFor resolves only a book source. The table remains immutable and
// item/weapon/script callers continue to use it directly.
func BookRuleFor(e Entity, rule SpellRule) (SpellRule, bool) {
	if !knowsSpell(e, uint32(rule.ID)) {
		return SpellRule{}, false
	}
	slot := e.Book.Slot(rule.ID)
	if e.Book.State == BookLegacy || e.Book.hasNativeSpells() && slot == nil {
		return rule, true
	}
	if !e.Book.HasInstances() || slot == nil {
		return SpellRule{}, false
	}
	// A spell past the entity record's slots that holds no parameters is a
	// book that predates them: it keeps the table row's values.
	if int(rule.ID) > len(e.Book.Slots) && *slot == (BookSpell{}) {
		return rule, true
	}
	s := *slot
	rule.MaxRange, rule.ManaCost = s.Range, int32(int16(s.ManaCost))
	rule.Defensive = s.Defensive != 0
	rule.bookInstance = true
	return rule, true
}

func (w *World) bookSpell(e Entity, id uint32) (SpellRule, bool) {
	rule, ok := w.findSpell(id)
	if !ok {
		return SpellRule{}, false
	}
	return BookRuleFor(e, rule)
}

func bookAffords(e Entity, rule SpellRule) bool {
	if !skillMage(e) {
		return true
	}
	if rule.bookInstance {
		return manaWordCovers(e.Mana, rule.ManaCost)
	}
	return rule.ManaCost <= e.Mana
}

func debitBook(e *Entity, rule SpellRule) {
	if !skillMage(*e) {
		return
	}
	if rule.bookInstance {
		e.setCurrentMana(intmath.Add32(e.Mana, -rule.ManaCost))
	} else {
		e.setCurrentMana(e.Mana - rule.ManaCost)
	}
}

// LearnBookSpell is the no-book / already-known gate of teachSpell.
func LearnBookSpell(e *Entity, id uint16, table []SpellRule) {
	if !e.Book.HasInstances() || !knowsSpell(*e, uint32(id)) {
		storeBookSpell(e, id, table)
	}
}

// storeBookSpell puts a new Spell with constructor defaults into the slot, over
// the one there (MAGIC-BOOK-002, R2-ENGINE-300).
func storeBookSpell(e *Entity, id uint16, table []SpellRule) {
	slot := e.Book.Slot(id)
	if e.Book.State == BookLegacy || e.Book.hasNativeSpells() && slot == nil {
		if id < 32 {
			e.KnownSpells |= uint32(1) << id
		}
		return
	}
	if !e.Book.HasInstances() {
		return
	}
	for _, rule := range table {
		if rule.ID == id && slot == nil && rule.namesArm() && rule.School != 0 {
			// A brought spell past the slots: known by its bit alone.
			e.Book.State = BookNativePresent
			e.KnownSpells |= uint32(1) << id
			return
		}
		if rule.ID == id && slot != nil {
			*slot = bookInstanceOf(rule)
			e.KnownSpells |= uint32(1) << id
			return
		}
	}
}

// bookInstanceOf is the instance a book takes of rule when its spell is learned.
func bookInstanceOf(rule SpellRule) BookSpell {
	s := BookSpell{Range: rule.MaxRange, ManaCost: uint16(rule.ManaCost)}
	if rule.Defensive {
		s.Defensive = 1
	}
	return s
}

// bringsPastRecord reports a first-game row a mod brings. A town's save keeps
// such a spell by its number alone, so its book instance is made again from the
// row at the next refresh.
func (r SpellRule) bringsPastRecord() bool {
	return r.namesArm() && !r.runsSecondGameArm() && rules.SpellBrought(rules.SpellGameFirst, int(r.ID))
}

// RefreshBook is the derive's existing-book walk. Only cached range is a
// persistent output: mana/Defensive retain their saved instance values.
func RefreshBook(r Rules, e *Entity, table []SpellRule) {
	if !e.Book.HasInstances() {
		return
	}
	for _, rule := range table {
		slot := e.Book.Slot(rule.ID)
		if slot == nil || !knowsSpell(*e, uint32(rule.ID)) {
			continue
		}
		var level int32
		if rule.School < skillSlots {
			level = e.Skill[rule.School]
		}
		if rule.bringsPastRecord() && *slot == (BookSpell{}) {
			*slot = bookInstanceOf(rule)
		}
		slot.Range = uint8(spellRangeOf(r, rule, spellPowerUnder(r, rule, level, e.Mind), rangeCast))
	}
}

// RefreshOriginalBook projects the signed original range producer from ordinary
// level and Mind words. It keeps mana and Defensive instance operands.
func RefreshOriginalBook(e *Entity, table []SpellRule) {
	if !e.Book.HasInstances() {
		return
	}
	for _, rule := range table {
		slot := e.Book.Slot(rule.ID)
		if slot == nil || !knowsSpell(*e, uint32(rule.ID)) {
			continue
		}
		var level int32
		if rule.School < skillSlots {
			level = e.Skill[rule.School]
		}
		slot.Range = originalSpellRange(rule, level, e.Mind)
	}
}

func originalSpellRange(rule SpellRule, level, mind int32) uint8 {
	level, mind = int32(int16(level)), min(mind, 1<<15-1)
	if rule.School > 0 && rule.School < skillSlots {
		level = min(100, level)
	}
	power := min(int32(100), max(int32(0), level+mind-30))
	return uint8(spellRangeOf(Rules{}, rule, power, rangeCast))
}

// RefreshPlayerBooks runs the book walk on every actor the player owns, as the
// resume after LOAD does before the first cast (MAGIC-420): a slot keeps the
// range its SAV stored only until then. It reports how many books it walked.
func (w *World) RefreshPlayerBooks(player uint32) int {
	walked := 0
	for i := range w.entities {
		if w.entities[i].Owner != player {
			continue
		}
		if e := &w.entities[i]; e.Humanoid && e.ActorLoad.Source.Class == 0 && rated(*e) {
			e.setHumanTurnRate(aloneSpeed(*e))
		}
		if !w.entities[i].Book.HasInstances() {
			continue
		}
		RefreshBook(w.rules, &w.entities[i], w.spells)
		w.refreshSavedBookRoots(i)
		walked++
	}
	return walked
}

// RenewBook gives each spell of e's book the cost and the reach its row of
// table has, where RefreshBook keeps the cost the book holds.
func RenewBook(r Rules, e *Entity, table []SpellRule) {
	if !e.Book.HasInstances() {
		return
	}
	for _, rule := range table {
		if slot := e.Book.Slot(rule.ID); slot != nil && knowsSpell(*e, uint32(rule.ID)) {
			*slot = bookInstanceOf(rule)
		}
	}
	RefreshBook(r, e, table)
}

// AwaitLoadedBooks begins a LOAD under other mods than the save's: the spells of
// the books in it may differ from what these mods make of them, until
// RenewLoadedBooks.
func (w *World) AwaitLoadedBooks() { w.oldBooks = true }

// RenewLoadedBooks renews every book of a World loaded under other mods than
// its save's.
func (w *World) RenewLoadedBooks() {
	w.oldBooks = false
	for i := range w.entities {
		RenewBook(w.rules, &w.entities[i], w.spells)
		w.refreshSavedBookRoots(i)
	}
}

func (w *World) refreshAppliedBook(ci int, id uint32) {
	if !w.entities[ci].Book.HasInstances() {
		return
	}
	if rule, ok := w.findSpell(id); ok && id >= 1 && int(id) <= w.bookSpellCount() {
		RefreshBook(w.rules, &w.entities[ci], []SpellRule{rule})
		w.refreshSavedBookRoots(ci)
	}
}

// MarshalJSON writes the beyond-slot spells only when one is held, so a book
// of the first 28 spells keeps the form its records have always had.
func (b Spellbook) MarshalJSON() ([]byte, error) {
	out := struct {
		State  BookState
		Slots  [BookWireSlots]BookSpell
		Beyond *[BookIDs - BookWireSlots]BookSpell `json:",omitempty"`
	}{State: b.State, Slots: b.Slots}
	if b.Beyond != ([BookIDs - BookWireSlots]BookSpell{}) {
		out.Beyond = &b.Beyond
	}
	return json.Marshal(out)
}
