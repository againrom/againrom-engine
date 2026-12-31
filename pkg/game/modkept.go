package game

import (
	"fmt"
	"maps"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// keptPart is what a save holds of mods that are off beside the campaign's own
// stores: things and spells taken from their holders, and the one-mission
// memory of the mission in progress. No screen and no World reads it. It is
// replaced whole and never edited in place, as the stores are.
type keptPart struct {
	Things []keptThing `json:"things,omitempty"`
	Spells []keptSpell `json:"spells,omitempty"`
	Values []keptValue `json:"values,omitempty"`
}

// keptHolder is who or what held a kept thing. The unit and the cell mean
// something in their own mission alone. Unit 0 is a unit: nil is none.
type keptHolder struct {
	Member string `json:"member,omitempty"`
	// Guest is the mod mission whose won link the holder waits in.
	Guest   string        `json:"guest,omitempty"`
	Mission int           `json:"mission,omitempty"`
	Unit    *sim.EntityID `json:"unit,omitempty"`
	Ground  *[2]int32     `json:"ground,omitempty"`
	// Mods are the mods that were off when it was taken, where the save does
	// not say which of them it belongs to.
	Mods []string `json:"mods,omitempty"`
	who  string
}

// keptThing is one stack. Its item has the code and the definition row it had
// in the save it was taken from.
type keptThing struct {
	keptHolder
	modMarkItem
	Item  sim.ItemInstance `json:"item"`
	Count uint32           `json:"count"`
	// Slot is the body slot, or Place the key of the added wear position.
	Slot   int    `json:"slot,omitempty"`
	Place  string `json:"place,omitempty"`
	Marked bool   `json:"marked,omitempty"`
	// Spell is the brought spell a book or a scroll of the base game holds.
	Spell uint16 `json:"spell,omitempty"`
	at    int    // its place in the pack it was taken from
}

type keptSpell struct {
	keptHolder
	Spell uint16 `json:"spell"`
	Known bool   `json:"known,omitempty"`
	Auto  bool   `json:"auto,omitempty"`
}

type keptValue struct {
	keptHolder
	Mod string `json:"mod"`
	mod.SettingRecord
}

func (k *keptPart) empty() bool {
	return k == nil || len(k.Things)+len(k.Spells)+len(k.Values) == 0
}

func (k *keptPart) with(o *keptPart) *keptPart {
	switch {
	case o.empty() && k.empty():
		return nil
	case o.empty():
		return k
	case k.empty():
		return o
	}
	return &keptPart{Things: slices.Concat(k.Things, o.Things), Spells: slices.Concat(k.Spells, o.Spells), Values: slices.Concat(k.Values, o.Values)}
}

func newKeptThing(h keptHolder, m modMarkItem, it sim.ItemInstance, count uint32, slot int, place string) keptThing {
	m.Object = 0
	it = it.Clone()
	it.ObjectID, it.NativeRecord, it.Code, it.Own = 0, nil, m.Code, m.Own
	if it.SourceEquipment.Class != 0 {
		it.SourceEquipment.DefinitionRow = m.Row
	}
	return keptThing{keptHolder: h, modMarkItem: m, Item: it, Count: max(1, count), Slot: slot, Place: place, Marked: it.InnMarked()}
}

// keptUnion is the things of a, and those of b that a does not hold for the same
// holder: one thing stands both in a hero's record and among the objects.
func keptUnion(a, b []keptThing) []keptThing {
	out, free := slices.Clone(a), slices.Clone(a)
	for _, v := range b {
		same := func(o keptThing) bool {
			return o.who == v.who && o.Mod == v.Mod && o.Key == v.Key && o.Code == v.Code && o.Own == v.Own
		}
		if i := slices.IndexFunc(free, same); i >= 0 {
			free = slices.Delete(free, i, i+1)
			continue
		}
		out = append(out, v)
	}
	return out
}

// inPartyOrder orders things by their members as party stands, each member's
// worn things before his pack and the pack from its first thing. Things of
// others follow in the order they had.
func inPartyOrder(things []keptThing, party []mapload.PartyMember) {
	key := func(v keptThing) [4]int {
		i := slices.IndexFunc(party, func(p mapload.PartyMember) bool { return v.Member != "" && p.ID == v.Member })
		switch {
		case i < 0:
			return [4]int{len(party)}
		case v.Slot != 0:
			return [4]int{i, 0, v.Slot}
		case v.Place != "":
			return [4]int{i, 1}
		}
		return [4]int{i, 2, 0, v.at}
	}
	slices.SortStableFunc(things, func(a, b keptThing) int {
		x, y := key(a), key(b)
		return slices.Compare(x[:], y[:])
	})
}

func (v keptThing) row(fate ui.ModFate) ui.ModMismatchRow {
	r := ui.ModMismatchRow{Kind: ui.ModMismatchItemPack, Fate: fate, Mod: v.Mod, What: v.label()}
	switch {
	case v.Spell != 0:
		r.Kind = ui.ModMismatchSpell
	case v.Ground != nil:
		r.Kind = ui.ModMismatchGround
	case v.Slot != 0 || v.Place != "":
		r.Kind = ui.ModMismatchItemWorn
	}
	return r
}

func (m modMarkItem) label() string {
	if m.Key != "" {
		return m.Key
	}
	return fmt.Sprintf("%#04x", m.Code)
}

func (v keptThing) found(items []mapload.ModItem) (mapload.ModItem, bool) {
	if v.Key == "" && v.Own == 0 {
		m, ok := mapload.ModItemOf(items, data.ItemCode(v.Code))
		return m, ok && (v.Mod == "" || m.Mod == v.Mod)
	}
	return v.now(items)
}

// modPresence is which mods a save names and which of them are on at its LOAD.
type modPresence struct {
	saw, on map[string]bool
	items   []mapload.ModItem
}

func presenceOf(saw []mod.EntryRecord, active mod.Set, items []mapload.ModItem) modPresence {
	m := modPresence{saw: map[string]bool{}, on: map[string]bool{}, items: items}
	for _, e := range saw {
		m.saw[e.ID] = true
	}
	for _, e := range active.Mods {
		m.on[e.ID] = true
	}
	return m
}

func (m modPresence) off(id string) bool { return m.on != nil && id != "" && !m.on[id] }

// back reports a mod that is on and was off when the save was written.
func (m modPresence) back(id string) bool { return m.on[id] && !m.saw[id] }

func (m modPresence) absent() (ids []string) {
	for id := range m.saw {
		if m.off(id) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

func (m modPresence) waits(id string, mods []string) bool {
	return m.off(id) || slices.ContainsFunc(mods, m.off)
}

func (loss *modTownLoss) state(id string) {
	switch m := loss.mods; {
	case m.saw[id] && m.off(id):
		loss.add(ui.ModMismatchRow{Kind: ui.ModMismatchState, Fate: ui.ModFateKept, Mod: id})
	case m.back(id):
		loss.add(ui.ModMismatchRow{Kind: ui.ModMismatchState, Fate: ui.ModFateReturned, Mod: id})
	}
}

// admitted is the store a LOAD goes on with: a mod that is off keeps its list
// untouched, and one that is on keeps the entries it declares now. lost names
// each other one.
func admitted[S ~map[string][]T, T any](s S, loss *modTownLoss, declared func(id string, v T) bool, lost func(v T) ui.ModMismatchRow) S {
	var out S
	for _, id := range slices.Sorted(maps.Keys(s)) {
		list := s[id]
		if loss.mods.on[id] {
			list = slices.DeleteFunc(slices.Clone(list), func(v T) bool {
				if declared(id, v) {
					return false
				}
				row := lost(v)
				row.Mod = id
				loss.add(row)
				return true
			})
		}
		if len(list) == 0 {
			continue
		}
		loss.state(id)
		if out == nil {
			out = S{}
		}
		out[id] = list
	}
	return out
}

type keptAt struct {
	who    string
	actor  sim.EntityID
	ground *[2]int32
	worn   bool
}

// keptHands is the town's or the mission's own way to give a kept thing or
// spell to its holder, or to the first hero where the holder is gone.
type keptHands interface {
	at(h keptHolder) keptAt
	thing(v keptThing, item sim.ItemStack, slot int) (keptAt, bool)
	spell(v keptSpell) (keptAt, bool)
	tell(at keptAt, row ui.ModMismatchRow)
}

// giveBack gives each thing and spell its mod holds again to hands and answers
// what still waits. One the mod no longer declares is named and dropped.
func (k *keptPart) giveBack(t *mapload.Table, mods modPresence, hands keptHands) *keptPart {
	if k.empty() {
		return nil
	}
	gone, game := goneSpells(t), mapload.SpellGameOf(t)
	left := &keptPart{Values: k.Values}
	name := func(row *ui.ModMismatchRow, id uint16) {
		if id != 0 {
			spell, _ := rules.GameSpellOf(game, int(id))
			row.What = spell.Name
		}
	}
	for _, v := range k.Things {
		m, ok := v.found(mods.items)
		if v.Spell != 0 {
			ok = gone&(1<<v.Spell) == 0
		}
		if !ok {
			if mods.waits(v.Mod, v.Mods) {
				left.Things = append(left.Things, v)
				continue
			}
			row := v.row(ui.ModFateExpired)
			name(&row, v.Spell)
			hands.tell(hands.at(v.keptHolder), row)
			continue
		}
		it, slot := v.Item.WithInnMarked(v.Marked), v.Slot
		if v.Spell == 0 {
			recodeItem(&it, m.ItemCode())
		}
		if v.Place != "" {
			slot = 0
			if m.Position.Key == v.Place {
				slot = m.Position.Slot
			}
		}
		at, ok := hands.thing(v, sim.StackItem(it, v.Count), slot)
		if !ok {
			left.Things = append(left.Things, v)
			continue
		}
		row := v.row(ui.ModFateReturned)
		if row.Kind == ui.ModMismatchItemWorn && !at.worn || row.Kind == ui.ModMismatchGround && at.ground == nil {
			row.Kind = ui.ModMismatchItemPack
		}
		name(&row, v.Spell)
		hands.tell(at, row)
	}
	for _, v := range k.Spells {
		row := ui.ModMismatchRow{Kind: ui.ModMismatchSpell, Fate: ui.ModFateReturned}
		name(&row, v.Spell)
		if gone&(1<<v.Spell) != 0 {
			if mods.waits("", v.Mods) {
				left.Spells = append(left.Spells, v)
				continue
			}
			row.Fate = ui.ModFateExpired
			hands.tell(hands.at(v.keptHolder), row)
		} else if at, ok := hands.spell(v); ok {
			hands.tell(at, row)
		} else {
			left.Spells = append(left.Spells, v)
		}
	}
	if left.empty() {
		return nil
	}
	return left
}
