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

// cellCodec reads and writes a shortcut cell: the book slots of the table's
// spell game and the table's item records.
type cellCodec struct {
	spells []uint16
	items  *mapload.Table
}

// cellCodecOf is the codec of the profile's table t.
func cellCodecOf(t *mapload.Table) *cellCodec {
	return &cellCodec{spells: rules.SpellBookRows(mapload.SpellGameOf(t)), items: t}
}

// cell is the cell that holds binding b, or false when none does. A
// spell is its book slot; an item is the client's record of the pack's item,
// which the original finds again by its value (R2-ENGINE-3088).
// A missing item can keep the cell its character file carries.
func (k *cellCodec) cell(b ui.Shortcut, pack []sim.ItemInstance, held ...sav.SecondBuffer) (sav.SecondBuffer, bool) {
	if b.Item == "" {
		slot := bookSlotOf(b.Spell, k.spells)
		if slot < 0 {
			return sav.SecondBuffer{}, false
		}
		return sav.SecondBuffer{A: cellSpell, B: uint16(slot)}, true
	}
	at := slices.IndexFunc(pack, func(item sim.ItemInstance) bool { return itemCastKey(item) == b.Item })
	if at < 0 {
		if len(held) != 0 && held[0].A == cellItem {
			return held[0], true
		}
		return sav.SecondBuffer{}, false
	}
	return itemCell(pack[at], k.items)
}

// binding is the binding cell c holds, or false when it holds none this play
// can name: an item is the first of the pack whose cell equals c.
func (k *cellCodec) binding(c sav.SecondBuffer, pack []sim.ItemInstance) (ui.Shortcut, bool) {
	switch c.A {
	case cellSpell:
		if int(c.B) < len(k.spells) && k.spells[c.B] != 0 {
			return ui.Shortcut{Spell: uint32(k.spells[c.B])}, true
		}
	case cellItem:
		for _, item := range pack {
			if own, ok := itemCell(item, k.items); ok && own.B == c.B && slices.Equal(own.Data, c.Data) {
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

// characterCells is section C of a character's file with the keys bound now,
// nil where the stored section is neither empty nor the nine cells alone.
func characterCells(stored []byte, cells [9]sav.SecondBuffer) []byte {
	if old, ok := sav.SecondCells(stored); len(stored) != 0 && (!ok || len(sav.AppendSecondCells(nil, old)) != len(stored)) {
		return nil
	}
	return sav.AppendSecondCells(nil, cells)
}

// boundCells updates section C when a key is bound, while the pack
// still holds the item. The cell survives a later write without the item,
// including the write at death. Moving a binding frees its previous key.
func boundCells(cells [9]sav.SecondBuffer, keys ui.ShortcutSlots, pack []sim.ItemInstance, codec *cellCodec) [9]sav.SecondBuffer {
	for slot, bound := range keys {
		if bound != (ui.Shortcut{}) {
			cells[slot], _ = codec.cell(bound, pack, cells[slot])
		} else if read, held := codec.binding(cells[slot], pack); held && slices.Contains(keys[:], read) {
			cells[slot] = sav.SecondBuffer{}
		}
	}
	return cells
}

// bindCharacterKeys gives a session map the keys of its character's file
// (R2-SESSION-515); the game without cells keeps the program's.
func (f *FrontEnd) bindCharacterKeys(s *mapSession) {
	campaign := f.secondState()
	if !f.campaign().shortcutCells || campaign == nil {
		return
	}
	cells, _ := sav.SecondCells(s.character.cells)
	campaign.kept = campaign.kept.withCells(cells)
	f.takeShortcutCells(true, f.Table)
}

// shortcutPack is the second game's hero's pack, which its item bindings
// name: the live world's on a map, else the campaign's.
func (s *CampaignSession) shortcutPack(onMap bool, t *mapload.Table) []sim.ItemInstance {
	if onMap && s.live != nil && s.live.mission != nil {
		party, ids := s.live.mission.party, s.live.mission.ids
		if s.live.mission.session() {
			party, ids = s.live.localParty()
		}
		at := secondHeroIndex(party)
		if at < 0 || at >= len(ids) {
			return nil
		}
		stacks, _ := s.live.world.CarriedStacks(ids[at])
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
// no binding keeps the loaded cell no binding was read from.
func (c *currentSecondCampaign) recordCells(slots ui.ShortcutSlots, pack []sim.ItemInstance, codec *cellCodec) {
	if c == nil {
		return
	}
	cells := c.Kept.cells()
	for slot, bound := range slots {
		if bound != (ui.Shortcut{}) {
			cells[slot], _ = codec.cell(bound, pack)
		}
	}
	c.Kept = c.Kept.withCells(cells)
}

// recordShortcuts and takeShortcuts carry the bindings through the campaign
// tail's cells, where the campaign's save has them.
func (f *FrontEnd) recordShortcuts(s *Snapshot, onMap bool) {
	if f.campaign().shortcutCells {
		s.second.recordCells(s.QuickSpells, f.shortcutPack(onMap, f.Table), cellCodecOf(f.Table))
	}
}

func (f *FrontEnd) takeShortcuts(onMap bool) {
	if f.campaign().shortcutCells {
		f.takeShortcutCells(onMap, f.Table)
	}
}

// takeShortcutCells binds the keys of a loaded second-game file's cells. A
// binding our own record states stands before the cell's; a cell no binding is
// read from is kept.
func (s *CampaignSession) takeShortcutCells(onMap bool, t *mapload.Table) {
	s.readShortcutCells(onMap, t)
	if s.secondState() != nil && onMap && s.live != nil && s.live.mission != nil {
		s.live.mission.entryQuickSpells = s.quickSpells
	}
}

// recallShortcutCells reads the kept cells again on the map: a key press looks
// for its item in the pack of that moment (R2-ENGINE-3088), and a key bound
// since gives up its cell. A key read so was the loaded file's, so a return to
// the mission's entry keeps it.
func (s *CampaignSession) recallShortcutCells(t *mapload.Table) {
	before := s.quickSpells
	s.readShortcutCells(true, t)
	if s.live == nil || s.live.mission == nil {
		return
	}
	entry := &s.live.mission.entryQuickSpells
	for slot, now := range s.quickSpells {
		if before[slot] != now && entry[slot] == (ui.Shortcut{}) && !slices.Contains(entry[:], now) {
			entry[slot] = now
		}
	}
}

func (s *CampaignSession) readShortcutCells(onMap bool, t *mapload.Table) {
	campaign := s.secondState()
	session := onMap && s.live != nil && s.live.mission.session()
	if campaign == nil || campaign.kept == nil && !session {
		return
	}
	cells := campaign.kept.cells()
	pack, codec := s.shortcutPack(onMap, t), cellCodecOf(t)
	if session {
		cells = boundCells(cells, s.quickSpells, pack, codec)
	}
	for slot, bound := range s.quickSpells {
		if bound == (ui.Shortcut{}) {
			read, ok := codec.binding(cells[slot], pack)
			if !ok || slices.Contains(s.quickSpells[:], read) {
				continue
			}
			s.quickSpells[slot] = read
		}
		if !session {
			cells[slot] = sav.SecondBuffer{}
		}
	}
	campaign.kept = campaign.kept.withCells(cells).held()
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
