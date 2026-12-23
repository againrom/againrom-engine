package sim

import "encoding/binary"

// beyondBookFormVersion carries the instances of the spell ids past the
// entity record's book slots. A World whose books hold none writes no form,
// so every World before a second-game book keeps its bytes.
const beyondBookFormVersion byte = 140

// beyondBookRecordLen is one record: the entity index, then the instance of
// each spell id past the slots as range, Defensive and mana word.
const beyondBookRecordLen = 4 + 4*(BookIDs-BookWireSlots)

var beyondBookRows = entityFact{version: beyondBookFormVersion, what: "beyond-slot book", size: beyondBookRecordLen,
	held: func(w *World, i int) bool { return w.entities[i].Book.Beyond != [BookIDs - BookWireSlots]BookSpell{} },
	put: func(e *Entity, b []byte) []byte {
		for _, s := range e.Book.Beyond {
			b = binary.LittleEndian.AppendUint16(append(b, s.Range, s.Defensive), s.ManaCost)
		}
		return b
	},
	take: func(_ *World, e *Entity, row []byte) bool {
		for i := range e.Book.Beyond {
			s := row[4*i:]
			e.Book.Beyond[i] = BookSpell{s[0], s[1], binary.LittleEndian.Uint16(s[2:])}
		}
		return e.Book.Beyond != [BookIDs - BookWireSlots]BookSpell{} && e.Book.Validate(e.KnownSpells) == nil
	},
}.section()
