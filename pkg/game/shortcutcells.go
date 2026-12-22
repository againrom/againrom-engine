package game

import (
	"math"
	"slices"

	"againrom/pkg/formats/itemrec"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The kinds of a second-game shortcut cell, one cell a key F4..F12
// (R2-SESSION-662; that kind 2 is an item is Medium).
const (
	cellSpell = 1
	cellItem  = 2
)

// shortcutCell is the cell that holds binding b, or false when none does. A
// spell is its book slot; an item is the client's record of the pack's item,
// which the original finds again by its value (R2-ENGINE-3088).
func shortcutCell(b ui.Shortcut, pack []sim.ItemInstance, t *mapload.Table) (sav.SecondBuffer, bool) {
	if b.Item == "" {
		slot := bookSlotOf(b.Spell, rules.SpellBookRows(rules.SpellGameSecond))
		if slot < 0 {
			return sav.SecondBuffer{}, false
		}
		return sav.SecondBuffer{A: cellSpell, B: uint16(slot)}, true
	}
	at := slices.IndexFunc(pack, func(item sim.ItemInstance) bool { return itemCastKey(item) == b.Item })
	if at < 0 {
		return sav.SecondBuffer{}, false
	}
	return itemCell(pack[at], t)
}

// cellShortcut is the binding cell c holds, or false when it holds none this
// play can name: an item is the first of the pack whose cell equals c.
func cellShortcut(c sav.SecondBuffer, pack []sim.ItemInstance, t *mapload.Table) (ui.Shortcut, bool) {
	switch c.A {
	case cellSpell:
		rows := rules.SpellBookRows(rules.SpellGameSecond)
		if int(c.B) < len(rows) && rows[c.B] != 0 {
			return ui.Shortcut{Spell: uint32(rows[c.B])}, true
		}
	case cellItem:
		for _, item := range pack {
			if own, ok := itemCell(item, t); ok && own.B == c.B && slices.Equal(own.Data, c.Data) {
				return ui.Shortcut{Item: itemCastKey(item)}, true
			}
		}
	}
	return ui.Shortcut{}, false
}

// itemCell is the client's record of an item: its word and tag stream. An
// item without effects, a potion and a scroll come with the installed tags
// alone, any other with its price and effect pairs (R2-ENGINE-5315,
// R2-ENGINE-5317).
func itemCell(item sim.ItemInstance, t *mapload.Table) (sav.SecondBuffer, bool) {
	if t == nil {
		return sav.SecondBuffer{}, false
	}
	record, ok := t.ItemRecords[item.Code]
	if !ok {
		return sav.SecondBuffer{}, false
	}
	stream := []byte(record.Attributes)
	if len(item.Effects) != 0 && item.Kind != 3 && item.Kind != 4 {
		pairs, _ := itemrec.Pairs(recordEffects(item.Effects))
		if len(pairs) > itemrec.MaxPairs {
			return sav.SecondBuffer{}, false
		}
		stream = itemrec.Stream([]byte(record.Attributes), uint32(item.Price), pairs)
	}
	return sav.SecondBuffer{A: cellItem, B: item.Code, Data: stream}, len(stream) <= math.MaxUint8
}

// shortcutPack is the second game's hero's pack, which its item bindings
// name: the live world's on a map, else the campaign's.
func (s *CampaignSession) shortcutPack(onMap bool, t *mapload.Table) []sim.ItemInstance {
	if onMap && s.live != nil && s.live.mission != nil {
		at := secondHeroIndex(s.live.mission.party)
		if at < 0 || at >= len(s.live.mission.ids) {
			return nil
		}
		stacks, _ := s.live.world.CarriedStacks(s.live.mission.ids[at])
		var pack []sim.ItemInstance
		for _, stack := range stacks {
			pack = append(pack, stack.Instance())
		}
		return pack
	}
	if campaign := s.secondState(); campaign != nil && len(campaign.party) != 0 {
		return mapload.MemberCarriedItems(campaign.party[secondHeroIndex(campaign.party)], t)
	}
	return nil
}

func (s *CampaignSession) secondState() *secondCampaign {
	if s.Town == nil {
		return nil
	}
	return s.Town.second
}

// recordCells puts the bindings into the nine cells a SAVE writes. A key with
// no binding keeps the loaded cell no binding was read from (DIV-4306).
func (c *currentSecondCampaign) recordCells(slots ui.ShortcutSlots, pack []sim.ItemInstance, t *mapload.Table) {
	if c == nil {
		return
	}
	cells := c.Kept.cells()
	for slot, bound := range slots {
		if bound != (ui.Shortcut{}) {
			cells[slot], _ = shortcutCell(bound, pack, t)
		}
	}
	c.Kept = c.Kept.withCells(cells)
}

// takeShortcutCells binds the keys of a loaded second-game file's cells. A
// binding our own record states stands before the cell's; a cell no binding is
// read from is kept.
func (s *CampaignSession) takeShortcutCells(onMap bool, t *mapload.Table) {
	campaign := s.secondState()
	if campaign == nil || campaign.kept == nil {
		return
	}
	cells := campaign.kept.cells()
	pack := s.shortcutPack(onMap, t)
	for slot, bound := range s.quickSpells {
		if bound == (ui.Shortcut{}) {
			read, ok := cellShortcut(cells[slot], pack, t)
			if !ok || slices.Contains(s.quickSpells[:], read) {
				continue
			}
			s.quickSpells[slot] = read
		}
		cells[slot] = sav.SecondBuffer{}
	}
	campaign.kept = campaign.kept.withCells(cells).held()
	if onMap && s.live != nil && s.live.mission != nil {
		s.live.mission.entryQuickSpells = s.quickSpells
	}
}

func (k *secondTailKept) cells() (cells [9]sav.SecondBuffer) {
	if k != nil {
		copy(cells[:], k.Cells)
	}
	return cells
}

// withCells is the kept tail with these client cells.
func (k *secondTailKept) withCells(cells [9]sav.SecondBuffer) *secondTailKept {
	held := heldSecondCells(cells)
	if k == nil && held == nil {
		return nil
	}
	out := k.clone()
	if out == nil {
		out = &secondTailKept{Pairs: slices.Clone(secondNewPairs)}
	}
	out.Cells = held
	return out
}

// cellHoldsSpell reports that slot's cell holds the spell bound there, so the
// session record does not repeat it. An item's record names it whole.
func (c *currentSecondCampaign) cellHoldsSpell(slot int, bound ui.Shortcut) bool {
	return c != nil && bound.Spell != 0 && c.Kept.cells()[slot].A == cellSpell
}
