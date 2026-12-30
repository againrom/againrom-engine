package game

import (
	"cmp"
	"slices"
	"strings"

	"againrom/pkg/mapload"
	"againrom/pkg/modui"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// modGear is the last gear a mod page read: the hero's figure and slots are
// composed again only when his gear changes.
type modGear struct {
	id     sim.EntityID
	tick   uint64
	worn   [sim.EquipSlots]sim.ItemInstance
	layers []sim.Position
	doll   int32
	stacks []sim.ItemStack
	gold   int64
	figure ui.InventorySubject
	held   *modui.Gear
	// text turns a text of the game's font into UTF-8, for a script.
	text func(string) string
}

// heroGear is what the player sees of party member k: his figure, his worn
// things and pack as the inventory shows them, and the spells of his book.
func (mw *mapWorld) heroGear(e sim.Entity, k int) *modui.Gear {
	c := &mw.modGear
	if c.held != nil && c.id == e.ID && c.tick == mw.world.Tick() {
		return c.held
	}
	subject := mw.gearSubject(e, k)
	next := &modui.Gear{Figure: subject.Figure, Items: c.gearItems(subject), Book: mw.gearBook(e)}
	if flat := mw.unitPicture(e.ID, e.Class); flat != nil {
		next.Figure = flat
	}
	if c.held == nil || c.id != e.ID || c.held.Figure != next.Figure || !slices.EqualFunc(c.held.Items, next.Items, sameCell) ||
		!slices.EqualFunc(c.held.Book, next.Book, sameCell) {
		c.held = next
	}
	c.id, c.tick = e.ID, mw.world.Tick()
	return c.held
}

func sameCell(a, b modui.Cell) bool {
	return a.Name == b.Name && a.Icon == b.Icon && a.ID == b.ID && a.Slot == b.Slot && a.Pack == b.Pack && a.Count == b.Count &&
		a.Purse == b.Purse && a.Balance == b.Balance && slices.Equal(a.Info, b.Info)
}

// gearSubject is the inventory's own subject when the hero is it, else the one
// a change of the leading unit would compose, held until his gear changes.
func (mw *mapWorld) gearSubject(e sim.Entity, k int) ui.InventorySubject {
	if mw.invSubjectSet && sim.EntityID(mw.invSubject.ID) == e.ID {
		return mw.invSubject
	}
	c := &mw.modGear
	member := mw.mission.party[k]
	worn, _ := mw.world.EquippedItems(e.ID)
	stacks, _ := mw.world.CarriedStacks(e.ID)
	layers, doll, gold := mw.activeLayers(e.ID), mw.missionDoll(e.ID), mw.previewPurse()
	if c.figure.ID != uint32(e.ID) || !itemEquipmentStateEqual(worn, c.worn) || !itemStacksEqual(stacks, c.stacks) ||
		!sim.SamePositions(layers, c.layers) || doll != c.doll || gold != c.gold {
		history := member.WeaponMaterialized || mw.weaponFallbackSpent(mapload.EquipmentOf(worn))
		subject, _ := mw.gearSubjectOf(member, e.ID, history)
		if len(layers) > 0 {
			eq := mapload.EquipmentOf(worn)
			if subject.WeaponFallback {
				eq.SetCode(1, mapload.MemberWeapon(member, mw.invParty.table).Code)
			}
			fig := withMissionDoll(drawnFigure(mw.world, e.ID, memberFigureID(member)), doll)
			mw.layerSubject(&subject, mapload.WithFaces(eq, worn, mw.invParty.table), layers, fig)
		}
		c.figure, c.worn, c.stacks, c.layers, c.doll, c.gold = subject, worn, stacks, layers, doll, gold
	}
	return c.figure
}

func (g *modGear) namedCell(c modui.Cell) modui.Cell {
	c.Name = g.gameText(cmp.Or(c.Info...))
	return c
}

func (g *modGear) cardLines(cell *modui.Cell, info func() []string) []string {
	var lines []string
	if cell != nil {
		lines = cell.Info
	} else {
		lines = info()
	}
	if len(lines) < 2 {
		return nil
	}
	out := make([]string, len(lines)-1)
	for i, line := range lines[1:] {
		out[i] = g.gameText(strings.TrimPrefix(line, "#"))
	}
	return out
}

// gearItems is the worn slots in their order, then the pack in its order.
func (g *modGear) gearItems(s ui.InventorySubject) []modui.Cell {
	var out []modui.Cell
	add := func(c modui.Cell) {
		if c.Icon == nil && len(c.Info) == 0 {
			return
		}
		out = append(out, g.namedCell(c))
	}
	for i, info := range s.SlotInfo {
		add(modui.Cell{Slot: i + 1, Icon: s.Slots[i], Info: info})
	}
	for _, c := range s.Extra {
		add(modui.Cell{Slot: c.Slot, Icon: c.Icon, Info: c.Info})
	}
	for i, pic := range s.Pack {
		c := modui.Cell{Icon: pic, Pack: i + 1}
		if i < len(s.PackInfo) {
			c.Info = s.PackInfo[i]
		}
		if i < len(s.PackCount) {
			c.Count = s.PackCount[i]
		}
		if i < len(s.PackPurse) && s.PackPurse[i] {
			c.Pack, c.Purse, c.Balance = 0, true, s.Balance
		}
		add(c)
	}
	return out
}

// gearBook is the spells the hero knows, in the book's order.
func (mw *mapWorld) gearBook(e sim.Entity) []modui.Cell {
	rows := mw.bookRows
	if rows == nil {
		rows = mw.spells().BookRows
	}
	book, _ := selectedSpellbook(mw.world.SpellGame(), mw.world.Rules(), []sim.Entity{e}, mw.world.Spells(), mw.spellNames, mw.view.Words(), mw.spellIcon, rows)
	return mw.modGear.bookCells(book)
}

func (g *modGear) bookCells(book []ui.SpellEntry) []modui.Cell {
	var out []modui.Cell
	for _, s := range book {
		if s.ID != 0 && !s.Unavailable {
			out = append(out, modui.Cell{ID: int(s.ID), Name: g.gameText(s.Name), Info: s.Info, Icon: s.Icon})
		}
	}
	return out
}

// gameText is a text of the game's font as UTF-8, for a script.
func (g *modGear) gameText(s string) string {
	if g.text == nil {
		return s
	}
	return g.text(s)
}

// noteDroppedSettings says that an order of a live setting did not apply: the
// step drops one whose sender may no longer give it.
func (mw *mapWorld) noteDroppedSettings(cmds []sim.Command) {
	for _, c := range cmds {
		if c.Kind != sim.KindModSetting && c.Kind != sim.KindHeroSetting || c.Player != mw.localSlot || mw.view == nil {
			continue
		}
		fields := mw.world.Rules().LiveFields()
		if c.X >= 0 && int(c.X) < len(fields) && !fields[c.X].State && !mw.world.MaySetLive(c) && mw.world.LiveValue(c.Entity, c.X) != c.Y {
			mw.view.PostEngineMessage(mw.view.Words().Engine.Text("mods.refused"), ui.MessageWhite, sessionNoticeLife)
			mw.view.NoteSettingDropped()
			return
		}
	}
}
