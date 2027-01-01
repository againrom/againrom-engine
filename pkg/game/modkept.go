package game

import (
	"bytes"
	"cmp"
	"encoding/json"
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
	Units  []keptUnit  `json:"units,omitempty"`
	// Buildings are those of the mission in progress whose class went.
	Buildings []keptBuilding `json:"buildings,omitempty"`
	// unread names what a LOAD could not read of the part, by mod and name.
	unread []modMarkItem
}

// UnmarshalJSON reads the part row by row and names one that does not read.
func (k *keptPart) UnmarshalJSON(b []byte) error {
	var lists map[string]json.RawMessage
	if json.Unmarshal(b, &lists) != nil {
		k.unread = append(k.unread, modMarkItem{})
		return nil
	}
	k.Things = keptRows(k, lists["things"], func(v keptThing) bool { return v.Count != 0 && v.Slot >= 0 && v.Slot <= sim.EquipSlots })
	k.Spells = keptRows(k, lists["spells"], func(v keptSpell) bool { return v.Spell != 0 && v.Spell < sim.SpellIDLimit })
	k.Values = keptRows(k, lists["values"], func(v keptValue) bool { return v.Mod != "" && v.Key != "" })
	k.Units = keptRows(k, lists["units"], func(v keptUnit) bool { return v.Mod != "" && v.Key != "" && v.Unit != nil })
	k.Buildings = keptRows(k, lists["buildings"], func(v keptBuilding) bool {
		return v.Mod != "" && v.Key != "" && v.Place.Structure.ID == v.Place.Source.ID
	})
	return nil
}

func keptRows[T any](k *keptPart, raw json.RawMessage, fits func(T) bool) (out []T) {
	var rows []json.RawMessage
	if len(raw) != 0 && json.Unmarshal(raw, &rows) != nil {
		k.unread = append(k.unread, modMarkItem{})
	}
	for _, row := range rows {
		var v T
		dec := json.NewDecoder(bytes.NewReader(row))
		dec.DisallowUnknownFields()
		if dec.Decode(&v) == nil && fits(v) {
			out = append(out, v)
			continue
		}
		var name struct{ Mod, Key string }
		_ = json.Unmarshal(row, &name)
		k.unread = append(k.unread, modMarkItem{Mod: name.Mod, Key: name.Key})
	}
	return out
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
	// actor is the unit of this LOAD that holds it, where Unit is of another.
	actor *sim.EntityID
}

// keptThing is one stack. Its item has the code and the definition row it had
// in the save it was taken from.
type keptThing struct {
	keptHolder
	modMarkItem
	// Word is the code the thing stands as while only its own material is put
	// away: the holder has the thing, and Item is empty.
	Word  uint16           `json:"word,omitempty"`
	Item  sim.ItemInstance `json:"item,omitzero"`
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
	return k == nil || len(k.Things)+len(k.Spells)+len(k.Values)+len(k.Units)+len(k.Buildings) == 0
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
	return &keptPart{Things: slices.Concat(k.Things, o.Things), Spells: slices.Concat(k.Spells, o.Spells), Values: slices.Concat(k.Values, o.Values),
		Units: slices.Concat(k.Units, o.Units), Buildings: slices.Concat(k.Buildings, o.Buildings)}
}

// ended is what outlives the mission in progress: what members of the party
// and waiting guests had.
func (k *keptPart) ended() *keptPart {
	if k.empty() {
		return nil
	}
	return (*keptPart)(nil).with(&keptPart{Things: k.thingsIn(0),
		Spells: slices.DeleteFunc(slices.Clone(k.Spells), func(v keptSpell) bool { return v.Member == "" && v.Guest == "" })})
}

// An older save names a holder by his party ID
func holderIs(p mapload.PartyMember, member string) bool {
	return member != "" && (p.ID == member || registryKey(p) == member)
}

func (k *keptPart) keyed(party []mapload.PartyMember) *keptPart {
	key := func(h *keptHolder) {
		for _, p := range party {
			if h.Guest == "" && h.Member != "" && p.ID == h.Member {
				h.Member = registryKey(p)
				return
			}
		}
	}
	for i := range k.Things {
		key(&k.Things[i].keptHolder)
	}
	for i := range k.Spells {
		key(&k.Spells[i].keptHolder)
	}
	return k
}

func (k *keptPart) of(who func(member string) bool) *keptPart {
	if k.empty() {
		return nil
	}
	return &keptPart{
		Things: slices.DeleteFunc(slices.Clone(k.Things), func(v keptThing) bool { return !who(v.Member) }),
		Spells: slices.DeleteFunc(slices.Clone(k.Spells), func(v keptSpell) bool { return !who(v.Member) })}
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

// itemMarkOf names it by the mods that bring it; false for a thing of the game,
// which has its number alone.
func itemMarkOf(items []mapload.ModItem, it sim.ItemInstance) (modMarkItem, bool) {
	m, ok := mapload.ModItemOf(items, mapload.CodeOf(it))
	if !ok {
		return modMarkItem{Code: it.Code, Row: uint8(data.ItemCode(it.Code).D())}, false
	}
	return modMarkItem{Code: m.Code, Mod: m.Mod, Key: m.Key, Own: m.Own, MaterialMod: m.MaterialMod, Material: m.Material, Row: uint8(m.ItemCode().D())}, true
}

// bareThing is the row of a thing m that stands with its holder as the item of
// its base, while the mod of its own material is off.
func bareThing(h keptHolder, m modMarkItem, mods modPresence, count uint32, slot int, place string) (keptThing, bool) {
	now, held := m.now(mods.items)
	if !held || m.Own == 0 || !mods.off(m.MaterialMod) || ownMaterialNow(mods.items, m.MaterialMod, m.Material).Own != 0 {
		return keptThing{}, false
	}
	m.Object = 0
	return keptThing{keptHolder: h, modMarkItem: m, Word: now.Code, Count: max(1, count), Slot: slot, Place: place}, true
}

// materialRow is the one line of a material, whoever holds the things of it.
func (v keptThing) materialRow(fate ui.ModFate) ui.ModMismatchRow {
	return ui.ModMismatchRow{Kind: ui.ModMismatchMaterial, Fate: fate, Mod: v.MaterialMod, What: v.Material}
}

// remadeItem is it of the own material next names, as it stands in all else. A
// thing that states no numbers has those of its base.
func remadeItem(it sim.ItemInstance, next data.ItemCode, t *mapload.Table) sim.ItemInstance {
	it = mapload.SourceConstructedItem(it, t)
	recodeItem(&it, next)
	return it
}

// keptUnion is the things of a, and those of b that a does not hold for the same
// holder: one thing stands both in a hero's record and among the objects.
func keptUnion(a, b []keptThing) []keptThing {
	out, free := slices.Clone(a), slices.Clone(a)
	for _, v := range b {
		same := func(o keptThing) bool {
			return o.who == v.who && o.Mod == v.Mod && o.Key == v.Key && o.Code == v.Code && o.Own == v.Own && o.Word == v.Word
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
		i := slices.IndexFunc(party, func(p mapload.PartyMember) bool { return holderIs(p, v.Member) })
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

// waits is the row of a thing that found no room.
func (v keptThing) waits(hands keptHands) ui.ModMismatchRow {
	return ui.ModMismatchRow{Kind: ui.ModMismatchWaits, Mod: v.Mod, What: v.shown(hands)}
}

// shown is the label, or the name a thing of the game has in it.
func (v keptThing) shown(hands keptHands) string {
	if v.ofTheGame() {
		return cmp.Or(hands.itemName(data.ItemCode(v.Code)), v.label())
	}
	return v.label()
}

func (m modMarkItem) label() string {
	if m.Key != "" {
		return m.Key
	}
	return fmt.Sprintf("%#04x", m.Code)
}

// ofTheGame reports a thing no mod brings, which waits for room alone.
func (v keptThing) ofTheGame() bool { return v.Mod == "" && v.Key == "" && v.Own == 0 && v.Spell == 0 }

func (v keptThing) found(items []mapload.ModItem) (mapload.ModItem, bool) {
	if v.Key == "" && v.Own == 0 {
		m, ok := mapload.ModItemOf(items, data.ItemCode(v.Code))
		if !ok && v.ofTheGame() {
			return mapload.ModItem{Code: v.Code, Row: v.Row}, true
		}
		return m, ok && (v.Mod == "" || m.Mod == v.Mod)
	}
	return v.now(items)
}

// modPresence is which mods a save names and which of them are on at its LOAD.
type modPresence struct {
	saw, on map[string]bool
	items   []mapload.ModItem
	unread  bool // the save's mark could not be read, so saw is empty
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
	// material makes anew what is left of v's things, which stand as word;
	// away is a holder who is not here.
	material(v keptThing, word uint16, next data.ItemCode, slot int) (given, away bool)
	spell(v keptSpell) (keptAt, bool)
	tell(at keptAt, row ui.ModMismatchRow)
	itemName(code data.ItemCode) string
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
	waits := func(v keptThing) ui.ModMismatchRow {
		row := v.waits(hands)
		name(&row, v.Spell)
		return row
	}
	slotNow := func(v keptThing, m mapload.ModItem) int {
		switch {
		case v.Place == "":
			return v.Slot
		case m.Position.Key == v.Place:
			return m.Position.Slot
		}
		return 0
	}
	for _, v := range k.Things {
		if v.Word != 0 {
			continue
		}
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
		it, slot := v.Item.WithInnMarked(v.Marked), slotNow(v, m)
		if v.Spell == 0 {
			recodeItem(&it, m.ItemCode())
		}
		at, ok := hands.thing(v, sim.StackItem(it, v.Count), slot)
		if !ok {
			hands.tell(at, waits(v))
			left.Things = append(left.Things, v)
			continue
		}
		row := v.row(ui.ModFateReturned)
		row.What = v.shown(hands)
		if row.Kind == ui.ModMismatchItemWorn && !at.worn || row.Kind == ui.ModMismatchGround && at.ground == nil {
			row.Kind = ui.ModMismatchItemPack
		}
		name(&row, v.Spell)
		hands.tell(at, row)
		// The material is still off: keep a reminder for when it comes back.
		if v.Own != 0 && m.Own == 0 && v.Spell == 0 {
			if r, ok := bareThing(v.keptHolder, v.modMarkItem, mods, v.Count, v.Slot, v.Place); ok {
				left.Things = append(left.Things, r)
				hands.tell(keptAt{}, r.materialRow(ui.ModFateKept))
			} else {
				hands.tell(keptAt{}, v.materialRow(ui.ModFateLost))
			}
		}
	}
	// A thing just returned may be of one of the materials.
	for _, v := range k.Things {
		if v.Word == 0 {
			continue
		}
		m, held := v.now(mods.items)
		word := v.Word
		if v.Key != "" {
			base, _ := modItemByKey(mods.items, v.Mod, v.Key, v.Word)
			word = base.Code
		}
		switch {
		case mods.off(v.MaterialMod) || !held && mods.waits(v.Mod, v.Mods):
			left.Things = append(left.Things, v)
		case !held:
		case ownMaterialNow(mods.items, v.MaterialMod, v.Material).Own == 0:
			hands.tell(keptAt{}, v.materialRow(ui.ModFateLost))
		default:
			given, away := hands.material(v, word, m.ItemCode(), slotNow(v, m))
			if given {
				hands.tell(keptAt{}, v.materialRow(ui.ModFateReturned))
			} else if away {
				left.Things = append(left.Things, v)
			}
		}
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
