package sim

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
)

// AutoSpells is what a unit casts by itself: nothing, one attacking spell or a
// series of support spells in the order the player marked them (DIV-7968). The
// numbers stand from the first element on and zeros follow them. An array, so
// that a copy of an Entity shares nothing and == compares it.
type AutoSpells [SpellIDLimit]uint8

// AutoSpellsOf lists ids in order, once, past zero. A lone id is kept;
// a list drops a non-spell.
func AutoSpellsOf(ids ...uint16) (s AutoSpells) {
	if len(ids) == 1 && ids[0] <= math.MaxUint8 {
		return AutoSpells{uint8(ids[0])}
	}
	for _, id := range ids {
		s = s.with(id)
	}
	return s
}

func (s AutoSpells) with(id uint16) AutoSpells {
	if id == 0 || id >= SpellIDLimit {
		return s
	}
	for i, have := range s {
		if uint16(have) == id {
			break
		}
		if have == 0 {
			s[i] = uint8(id)
			break
		}
	}
	return s
}

// Without is s with id taken out and the rest in its order.
func (s AutoSpells) Without(id uint16) AutoSpells {
	i := s.index(id)
	if i < 0 {
		return s
	}
	copy(s[i:], s[i+1:])
	s[len(s)-1] = 0
	return s
}

func (s AutoSpells) index(id uint16) int {
	if id == 0 {
		return -1
	}
	return slices.IndexFunc(s[:], func(have uint8) bool { return uint16(have) == id })
}

func (s AutoSpells) Has(id uint16) bool { return s.index(id) >= 0 }

func (s AutoSpells) Empty() bool { return s[0] == 0 }

// Series reports two spells or more.
func (s AutoSpells) Series() bool { return s[0] != 0 && s[1] != 0 }

// First is the spell a series asks first, the one a record with one place
// keeps; zero for none.
func (s AutoSpells) First() uint16 { return uint16(s[0]) }

// Only is the spell of a list of one, and zero of any other.
func (s AutoSpells) Only() uint16 {
	if s.Series() {
		return 0
	}
	return s.First()
}

// Place is the turn of id in a series, from 1, and zero for a spell that
// stands alone or not at all.
func (s AutoSpells) Place(id uint16) int {
	if !s.Series() {
		return 0
	}
	return s.index(id) + 1
}

// IDs lists the spells in their order.
func (s AutoSpells) IDs() (ids []uint16) {
	for _, id := range s {
		if id == 0 {
			break
		}
		ids = append(ids, uint16(id))
	}
	return ids
}

// MarshalJSON writes a number for none or one spell, the form of the saves
// that hold one, and a list for a series.
func (s AutoSpells) MarshalJSON() ([]byte, error) {
	if s.Series() {
		return json.Marshal(s.IDs())
	}
	return json.Marshal(s.Only())
}

func (s *AutoSpells) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || b[0] != '[' {
		var id uint16
		err := json.Unmarshal(b, &id)
		*s = AutoSpellsOf(id)
		return err
	}
	var ids []uint16
	if err := json.Unmarshal(b, &ids); err != nil {
		return err
	}
	*s = AutoSpells{}
	for i, id := range ids {
		next := s.with(id)
		if next == *s {
			return fmt.Errorf("automatic spells: spell %d at place %d is repeated or out of range", id, i+1)
		}
		*s = next
	}
	return nil
}

// AutoSpellsAfter is what e casts by itself once the orders are carried out.
// The order's arm and the front end's view of a waiting order both ask it.
func (w *World) AutoSpellsAfter(e Entity, orders ...Command) AutoSpells {
	if e.AutoSpells.Series() {
		e.AutoSpells = w.settledAutoSpells(e)
	}
	for _, c := range orders {
		if c.Kind != KindAutocast || c.Entity != e.ID {
			continue
		}
		id := uint16(0)
		if c.X > 0 && c.X < SpellIDLimit {
			id = uint16(c.X)
		}
		switch {
		case c.Y == autocastLeave:
			e.AutoSpells = e.AutoSpells.Without(id)
		case c.Y == autocastJoin && !w.attacksWith(e, id):
			if e.AutoSpells = e.AutoSpells.with(id); e.AutoSpells.Series() {
				e.AutoSpells = w.settledAutoSpells(e)
			}
		default:
			e.AutoSpells = AutoSpellsOf(id)
		}
	}
	return e.AutoSpells
}

func (w *World) attacksWith(e Entity, id uint16) bool {
	rule, ok := w.bookSpell(e, uint32(id))
	return ok && attacksFoes(rule)
}

// settledAutoSpells is e's list without what he never casts by himself. An
// older save can hold Teleport; a file or a change of mods can make a series
// of spells that are not all support, and support then stays before attack.
func (w *World) settledAutoSpells(e Entity) AutoSpells {
	if !e.AutoSpells.Series() {
		if rule, ok := w.findSpell(uint32(e.AutoSpells.First())); ok && !autoCastable(rule) {
			return AutoSpells{}
		}
		return e.AutoSpells
	}
	var support, attack AutoSpells
	for _, id := range e.AutoSpells {
		rule, ok := SpellRule{}, false
		if id != 0 {
			rule, ok = w.bookSpell(e, uint32(id))
		}
		switch {
		case !ok || !CastsUnbidden(rule):
		case !attacksFoes(rule):
			support = support.with(uint16(id))
		case attack.Empty():
			attack = AutoSpellsOf(uint16(id))
		}
	}
	if !support.Empty() {
		return support
	}
	return attack
}

// markedSpells lists the rows of e's automatic spells in their order.
func (w *World) markedSpells(e Entity) (rows []SpellRule) {
	for _, id := range e.AutoSpells {
		if id == 0 {
			break
		}
		if rule, ok := w.bookSpell(e, uint32(id)); ok && autoCastable(rule) {
			rows = append(rows, rule)
		}
	}
	return rows
}

// autoSeriesFormVersion carries the series; an entity's record holds one spell.
const autoSeriesFormVersion byte = 181

var autoSeriesRows = entityFact{version: autoSeriesFormVersion, what: "automatic series", size: entityIndexLen + SpellIDLimit,
	held: func(w *World, i int) bool { return w.entities[i].AutoSpells.Series() },
	put:  func(e *Entity, b []byte) []byte { return append(b, e.AutoSpells[:]...) },
	take: func(_ *World, e *Entity, row []byte) bool {
		if !e.AutoSpells.Empty() {
			return false
		}
		list := AutoSpells(row)
		for _, id := range list {
			e.AutoSpells = e.AutoSpells.with(uint16(id))
		}
		return e.AutoSpells == list && list.Series()
	},
}.section()
