package mapload

import (
	"againrom/pkg/sim"
	"slices"

	"againrom/pkg/data"
)

func PositionFor(t *Table, code uint16) (ModItem, bool) {
	if t == nil {
		return ModItem{}, false
	}
	m, ok := ModItemOf(t.Mods.Items, data.ItemCode(code))
	if !ok || m.Position.Key == "" {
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

func AddPositions(l *data.Loadout, positions []sim.Position, t *Table) {
	if len(positions) == 0 || t == nil || t.Shapes == nil || t.Materials == nil {
		return
	}
	var codes []data.ItemCode
	var empty [sim.EquipSlots]sim.ItemInstance
	for _, item := range sim.Worn(&empty, positions...) {
		if !item.Empty() {
			codes = append(codes, CodeOf(item))
		}
	}
	data.FoldLayers(&l.Mod, codes, t.Shapes, t.Materials, t.Shields, t.Armors)
}
