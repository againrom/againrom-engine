package mapload

import (
	"slices"

	"againrom/pkg/data"
)

// Placements of a clothing layer against its anchor slot.
const (
	// LayerUnder is drawn just before the item worn in the anchor slot.
	LayerUnder int8 = -1
	// LayerOver is drawn just after it.
	LayerOver int8 = 1
)

// LayerItem returns the mod item a code names when that item is a clothing
// layer.
func LayerItem(t *Table, code uint16) (ModItem, bool) {
	if t == nil {
		return ModItem{}, false
	}
	return LayerItemIn(t.Mods.Items, code)
}

// LayerItemIn is LayerItem over a mod context's item list, the form a save's
// mod mark is checked against.
func LayerItemIn(items []ModItem, code uint16) (ModItem, bool) {
	if code == 0 {
		return ModItem{}, false
	}
	m, ok := ModItemOf(items, data.ItemCode(code))
	if !ok || m.Layer == 0 {
		return ModItem{}, false
	}
	return m, true
}

// MaterialItem is the entry of the material a mod adds under number own.
func MaterialItem(t *Table, own uint16) (ModItem, bool) {
	if t == nil || own == 0 {
		return ModItem{}, false
	}
	for _, m := range t.Mods.Items {
		if m.Own == own {
			return m, true
		}
	}
	return ModItem{}, false
}

// KeyedItems are the items mod id names key.
func KeyedItems(t *Table, id, key string) []ModItem {
	var out []ModItem
	if t != nil {
		for _, m := range t.Mods.Items {
			if m.Mod == id && m.Key == key {
				out = append(out, m)
			}
		}
	}
	return out
}

// OwnItem reports that a code names an item a mod adds.
func OwnItem(t *Table, code data.ItemCode) bool {
	if t == nil {
		return false
	}
	_, ok := ModItemOf(t.Mods.Items, code)
	return ok
}

// ModItemOf is the item of a mod a whole code names. One of a mod's own
// material stands on the item of its base pair: a mod's row gives its key and
// its stand-in, and a shipped pair stands in for itself.
func ModItemOf(items []ModItem, code data.ItemCode) (ModItem, bool) {
	at := -1
	if code.Word() != 0 {
		at = slices.IndexFunc(items, func(m ModItem) bool { return m.Code == code.Word() })
	}
	if at < 0 && code.Family().Equipment() {
		// Every tier and material of a row a mod adds has the row's key.
		at = slices.IndexFunc(items, func(m ModItem) bool {
			c := data.ItemCode(m.Code)
			return m.Code != 0 && !m.Treasure && c.B() == code.B() && c.D() == code.D()
		})
	}
	out := ModItem{Row: uint8(code.D()), StandInCode: code.Word(), StandInRow: uint8(code.D())}
	if at >= 0 {
		out = items[at]
		out.Code = code.Word()
	}
	if code.Own() == 0 {
		if at < 0 {
			return ModItem{}, false
		}
		return out, true
	}
	own := slices.IndexFunc(items, func(m ModItem) bool { return m.Code == 0 && m.Own == code.Own() })
	if own < 0 {
		return ModItem{}, false
	}
	out.Code, out.Own, out.Material, out.MaterialMod = code.Word(), code.Own(), items[own].Key, items[own].Mod
	return out, true
}

// RowItems are the items of the row a mod adds under key.
func RowItems(t *Table, key string) []ModItem {
	return slices.DeleteFunc(slices.Clone(t.Mods.Items), func(m ModItem) bool { return m.Key != key })
}

// Folder is the folder item of a mod's document register whose code is
// code, or, for code 0, whose mod and register are modID and register.
func Folder(t *Table, modID string, register int32, code uint16) (ModItem, bool) {
	if t == nil {
		return ModItem{}, false
	}
	for _, m := range t.Mods.Items {
		if m.Register != 0 && (code != 0 && m.Code == code || code == 0 && m.Mod == modID && m.Register == register) {
			return m, true
		}
	}
	return ModItem{}, false
}

// Treasure reports that a code names a treasure a mod adds: a sell-only
// carried item.
func Treasure(t *Table, code uint16) bool {
	if t == nil || code == 0 {
		return false
	}
	for _, m := range t.Mods.Items {
		if m.Code == code && m.Treasure {
			return true
		}
	}
	return false
}

// ActiveLayers returns the layers a member wears that his pack still backs: a
// worn layer is one unit of its code held in the pack, so a layer whose unit was
// sold, dropped or traded away is no longer worn. carried is the pack's item
// codes, one per unit.
func ActiveLayers(layers, carried []uint16) []uint16 {
	if len(layers) == 0 {
		return nil
	}
	held := make(map[uint16]int, len(carried))
	for _, code := range carried {
		held[code]++
	}
	out := make([]uint16, 0, len(layers))
	for _, code := range layers {
		if held[code] > 0 {
			held[code]--
			out = append(out, code)
		}
	}
	return out
}

// AddLayers adds the defence and absorption of worn layers to the loadout, by
// the same sum the twelve slots use.
func AddLayers(l *data.Loadout, layers []uint16, t *Table) {
	if len(layers) == 0 || t == nil || t.Shapes == nil || t.Materials == nil {
		return
	}
	codes := make([]data.ItemCode, len(layers))
	for i, c := range layers {
		codes[i] = data.ItemCode(c)
	}
	data.FoldLayers(&l.Mod, codes, t.Shapes, t.Materials, t.Shields, t.Armors)
}

// MemberLayers is the layers a party member wears, limited to those his pack
// backs.
func MemberLayers(p PartyMember, t *Table) []uint16 {
	if len(p.Layers) == 0 {
		return nil
	}
	items := MemberCarriedItems(p, t)
	carried := make([]uint16, len(items))
	for i, it := range items {
		carried[i] = it.Code
	}
	return ActiveLayers(p.Layers, carried)
}
