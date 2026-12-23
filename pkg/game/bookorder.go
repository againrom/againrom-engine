package game

import (
	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
)

// The book slots of a save: one order per game, from its profile
// (R2-ENGINE-766), for every read and write of a slot.

// gameBookRows is the spell at each book slot of game g.
func gameBookRows(g base.Game) []uint16 {
	return data.SpellPresentationNamed(g.Edition().Spells).BookRows
}

// bookRows are the rows the record's slots count in: its game's, or the first
// game's for an engine save that wrote that order for both games.
func (s *currentSessionData) bookRows() []uint16 {
	if s.BookOrder == 0 {
		return originalBookIDs
	}
	return gameBookRows(s.Game)
}

// savedSession is the session record of an engine save, nil for any other.
func savedSession(state sav.DocumentStateData) *currentSessionData {
	raw, present, err := sav.NativeActions(state)
	if err != nil || !present {
		return nil
	}
	a, err := decodeCurrentActions(raw)
	if err != nil {
		return nil
	}
	return a.Session
}

// savedBookRows are the rows the slots of a saved state count in: an engine
// save's by its record, else own.
func savedBookRows(own []uint16, state sav.DocumentStateData) []uint16 {
	if s := savedSession(state); s != nil {
		return s.bookRows()
	}
	return own
}

// inGameBookOrder is leaves with Pressed counted in the session game's order,
// for a town file of an engine save that counted it in the first game's.
func inGameBookOrder(leaves []sav.CityStateRecordData, s *currentSessionData) []sav.CityStateRecordData {
	if s == nil || s.BookOrder != 0 {
		return leaves
	}
	rows := gameBookRows(s.Game)
	return withLeaf(leaves, "/SpellBook/Pressed", func(slot int32) int32 {
		spell, err := pressedSpellID(originalBookIDs, slot)
		if err != nil {
			return slot
		}
		if spell == 0 && s.View != nil {
			spell = s.View.PressedSpell
		}
		return int32(bookSlotOf(spell, rows))
	})
}
