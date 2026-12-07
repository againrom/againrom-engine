package mapload

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"againrom/pkg/data"
)

// WearPartyCells puts on member p the items the cells name, as a person's
// row puts its cells on him (wearRowItems): the weapon cell and the armour
// cells resolve through the item constructor, each item goes to the slot its
// code names, and a shield the weapon leaves no hand for goes to the pack.
// Whatever an item displaces goes to the pack, and each pack cell is one more
// item constructed there. The weapon the member holds, his derived numbers
// and his load follow the worn set. An unresolvable cell refuses the whole
// grant and leaves p as it was.
func WearPartyCells(p *PartyMember, cells map[int]string, pack []string, t *Table) error {
	if err := CheckCharacterCells(t, cells); err != nil {
		return err
	}
	names := make([]string, data.HumanCellCount)
	for pos, name := range cells {
		if pos < 0 || pos >= len(names) {
			return fmt.Errorf("no equipment cell %d", pos)
		}
		names[pos] = name
	}
	worn, displaced, weapon, err := wearRowItems(names, t)
	if err != nil {
		return err
	}
	equipped := MemberItemEquipment(*p, t)
	carried := MemberCarriedItems(*p, t)
	for slot := range worn {
		if worn[slot].Empty() {
			continue
		}
		if !equipped[slot].Empty() {
			carried = append(carried, equipped[slot])
		}
		equipped[slot] = worn[slot]
	}
	carried = append(carried, displaced...)
	for _, cell := range pack {
		item, ok := CheatItem(cell, t)
		if !ok {
			return fmt.Errorf("pack item %q is no item of the item tables", cell)
		}
		carried = append(carried, item)
	}
	NormalizeShieldLoadout(&equipped, &carried, t)
	before := clonePartyMember(*p)
	writePartyStock(p, equipped, carried)
	if weapon != nil {
		p.Weapon, p.WeaponMaterialized = weapon, true
	}
	if err := UpdatePartyLoad(before, p, t, true, true); err != nil {
		*p = before
		return err
	}
	return nil
}

// armorSlotParam is the Armors row parameter that holds the slot a piece
// is worn in.
const armorSlotParam = 4

// BestArmourCells are the armour cells of the best set of pieces for a
// wearer: for every armour slot the item table has, the piece with the most
// protection (defence and absorption) among the pieces whose name holds the
// word material (any piece when material is empty) that mage-ness allows, the
// piece of the lowest item code when two tie. A slot that holds a piece
// named with the last word of noSlot, or that no allowed piece fills, stays
// empty. The names come back in slot order, each followed by effects.
func BestArmourCells(t *Table, mage bool, material, noSlot, effects string) ([]string, error) {
	if t == nil || t.Armors == nil || t.Shapes == nil || t.Materials == nil {
		return nil, fmt.Errorf("the armour table is incomplete")
	}
	type piece struct {
		name  string
		score int32
		code  data.ItemCode
	}
	best := map[int32]piece{}
	skipped := map[int32]bool{}
	for row := 1; row < t.Armors.Len(); row++ {
		params := t.Armors.EntryParams(row)
		if len(params) <= armorSlotParam {
			continue
		}
		slot := int(params[armorSlotParam])
		for shape := range t.Shapes.Len() {
			for m := range t.Materials.Len() {
				code := data.ComposeItemCode(m, slot, shape, row)
				a, err := data.ArmorFromCode(code, t.Shapes, t.Materials, t.Armors)
				if err != nil {
					continue
				}
				name := a.Name
				if noSlot != "" && strings.HasSuffix(name, " "+noSlot) {
					skipped[a.Slot] = true
				}
				if material != "" && !strings.Contains(" "+name+" ", " "+material+" ") {
					continue
				}
				if ok, _ := data.AllowsItem(code, mage, t.Weapons, t.Shields, t.Armors); !ok {
					continue
				}
				score := a.Defence + a.Absorption
				if at, held := best[a.Slot]; !held || score > at.score || score == at.score && code < at.code {
					best[a.Slot] = piece{name: name, score: score, code: code}
				}
			}
		}
	}
	var out []string
	for _, slot := range slices.Sorted(maps.Keys(best)) {
		if !skipped[slot] {
			out = append(out, best[slot].name+" "+effects)
		}
	}
	return out, nil
}

// BestWeaponName is the name of the weapon of the row whose name ends in row,
// of the material material, in the quality with the most damage the item
// table has.
func BestWeaponName(t *Table, row, material string) (string, error) {
	if t == nil || t.Weapons == nil || t.Shapes == nil || t.Materials == nil {
		return "", fmt.Errorf("the weapon table is incomplete")
	}
	name, score := "", int32(-1)
	for r := 1; r < t.Weapons.Len(); r++ {
		for shape := range t.Shapes.Len() {
			for m := range t.Materials.Len() {
				code := data.ComposeItemCode(m, 1, shape, r)
				w, err := data.WeaponFromCode(code, t.Shapes, t.Materials, t.Weapons)
				if err != nil {
					continue
				}
				title := w.Name
				if !strings.HasSuffix(title, " "+material+" "+row) || w.DamageBase+w.DamageSpread <= score {
					continue
				}
				name, score = title, w.DamageBase+w.DamageSpread
			}
		}
	}
	if name == "" {
		return "", fmt.Errorf("no weapon %q of material %q in the item table", row, material)
	}
	return name, nil
}
