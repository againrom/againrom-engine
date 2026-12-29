package sim

import (
	"againrom/pkg/rules"

	"againrom/pkg/shopstock"
)

// bookForm is how one game's item names the spell its book teaches. A form
// with an effect kind is an item of kind whose one effect of that kind names
// the spell. A form with a part also reads an item ID of that part with the
// row bit set and no material bits, the spell in the row's other bits: the ID
// this engine once gave a second-game shop book, which its saves still hold.
// slotted teaches only a spell the reader's book has a slot for.
type bookForm struct {
	kind, effect uint8
	part, row    uint16
	slotted      bool
	// consumeKnown is the server use arm's known-spell consumption; the
	// first game's R0935 deletes the book and teaches nothing.
	consumeKnown bool
}

// A book is an item of kind 5 with one teach effect 42 in both games
// (R2-ENGINE-5199). The second game's is read by the first game's rule on
// owner direction and teaches only a spell the book holds, 1..29.
var bookForms = [...]bookForm{
	rules.SpellGameFirst:  {kind: 5, effect: ItemEffectTeach, consumeKnown: true},
	rules.SpellGameSecond: {kind: 5, effect: ItemEffectTeach, part: 14, row: 0x80, slotted: true},
}

func bookFormOf(game rules.SpellGame) (bookForm, bool) {
	if int(game) >= len(bookForms) {
		return bookForm{}, false
	}
	return bookForms[game], true
}

// IsBook reports whether the item is a book of game's form, readable or not.
func (i ItemInstance) IsBook(game rules.SpellGame) bool {
	f, ok := bookFormOf(game)
	if !ok {
		return false
	}
	return i.Kind == f.kind || f.names(i.Code)
}

// names reports an item ID that names its book's spell itself.
func (f bookForm) names(code uint16) bool {
	return f.part != 0 && code>>8&0xf == f.part && code&f.row != 0 && code>>12 == 0
}

// BookSpell returns the one spell a readable book of game's form teaches. A
// book naming no spell, more than one, or one outside the known-spell mask is
// not a readable one-spell book.
func (i ItemInstance) BookSpell(game rules.SpellGame) (uint16, bool) {
	if !i.IsBook(game) {
		return 0, false
	}
	f, _ := bookFormOf(game)
	if f.names(i.Code) {
		spell := i.Code & (f.row - 1)
		return spell, spell != 0 && spell < 32
	}
	var spell uint16
	found := false
	for _, e := range i.Effects {
		if e.Kind != f.effect {
			continue
		}
		if found || e.Operand == 0 || e.Operand >= 32 {
			return 0, false
		}
		spell, found = shopstock.OperandLow(e.Operand), true
	}
	return spell, found
}

// bookTeaches reports whether a book of game's form may teach spell.
func bookTeaches(game rules.SpellGame, spell uint16) bool {
	f, ok := bookFormOf(game)
	return ok && (!f.slotted || spell >= 1 && int(spell) <= BookIDs)
}
