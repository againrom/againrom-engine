package game

import (
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/ui"
)

// The cells of a save are written and read with the book slots of the table's
// spell game, so a profile with another spell game gets its own slots.
func TestShortcutCellsFollowTheTablesSpellGame(t *testing.T) {
	for _, g := range []base.Game{base.GameROM1, base.GameROM2} {
		table := readUnder(g, &mapload.Table{})
		codec, rows := cellCodecOf(table), rules.SpellBookRows(mapload.SpellGameOf(table))
		for slot, spell := range rows {
			if spell == 0 {
				continue
			}
			bound := ui.Shortcut{Spell: uint32(spell)}
			cell, ok := codec.cell(bound, nil)
			if !ok || int(cell.B) != bookSlotOf(bound.Spell, rows) {
				t.Errorf("%s slot %d: cell %+v %t", g, slot, cell, ok)
			}
			if read, ok := codec.binding(cell, nil); !ok || read != bound {
				t.Errorf("%s slot %d: read %+v %t", g, slot, read, ok)
			}
		}
	}
}
