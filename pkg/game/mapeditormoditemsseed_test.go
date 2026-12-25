package game

import (
	"slices"
	"strconv"
	"testing"

	"againrom/pkg/mod"
)

// The items page no longer offers to add a row of a game item (the four
// pickers are gone); these tests still start from such rows, so the draft
// holds them through the writer the page's own edits use.
const (
	itemsNewArmour   = "new.armour"
	itemsNewWeapon   = "new.weapon"
	itemsNewChange   = "new.change"
	itemsNewMaterial = "new.material"
)

var seedItemKeys = []string{itemsNewArmour, itemsNewWeapon, itemsNewChange, itemsNewMaterial}

// seedItem adds the record key names for the install item value picks.
func seedItem(t *testing.T, s *mapInspectionEdits, key, value string) {
	t.Helper()
	x := s.inspector
	install := x.installItems()
	if _, err := strconv.Atoi(value); err != nil {
		if i := slices.IndexFunc(install, func(it installItem) bool { return it.name == value }); i >= 0 {
			value = strconv.Itoa(i + 1)
		}
	}
	_, err := s.editKind(func(k kindFiles) error {
		return itemsRows.edits(k, nil, func(held *mod.Data) error {
			d, sets := &held.Items, held.Strings
			switch key {
			case "new.armour", "new.weapon":
				keep := armourBase
				if key == "new.weapon" {
					keep = weaponBase
				}
				it, _, ok := pickedItem(value, install, keep, nil)
				if !ok {
					return wordErr("editor.items.err.gone", key)
				}
				prefix := "armour"
				if it.table == "weapon" {
					prefix = "weapon"
				}
				id := mod.RecordKey(prefix, func(k string) bool { return d.Find(mod.ItemArmour, k) >= 0 || d.Find(mod.ItemWeapon, k) >= 0 })
				nameKey := makeTextKey(sets, "item."+id)
				for _, l := range textLanguages() {
					sets[l][nameKey] = string([]rune(it.shown)[:min(40, len([]rune(it.shown)))])
				}
				if it.table == "weapon" {
					d.Rows = append(d.Rows, mod.ItemRow{Kind: mod.ItemWeapon, Key: id, NameKey: nameKey, Base: it.name})
				} else {
					d.Rows = append(d.Rows, mod.ItemRow{Key: id, NameKey: nameKey, Slot: itemSlotName(it.class), SlotNo: it.class, StandIn: it.name, Suit: mod.SuitAny})
				}
				r := d.Rows[len(d.Rows)-1]
				s.chooseItemBase(r.Kind.Table()+":"+r.Key, 0)
			case "new.change":
				_, name, ok := pickedItem(value, install, anyItem, nil)
				if !ok {
					return wordErr("editor.items.err.gone", key)
				}
				d.Changes = append(d.Changes, x.newItemChange(name))
			default:
				it, name, ok := pickedItem(value, install, anyItem, materialRows(*d))
				if !ok {
					return wordErr("editor.items.err.gone", key)
				}
				if i := d.Find(mod.ItemArmour, name); i >= 0 {
					it = ownArmourItem(d.Rows[i], install)
				}
				d.Rows = append(d.Rows, newItemMaterial(x.contextBase().table, it, name, 0, false))
			}
			return nil
		})
	})
	if err != nil {
		t.Fatalf("%s = %q: %v", key, value, err)
	}
}

func isSeedItemKey(key string) bool { return slices.Contains(seedItemKeys, key) }
