package mapload

import (
	"fmt"
	"iter"
	"maps"
	"slices"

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

// ArmourHeadSlot is the number the armour table gives the head slot.
const ArmourHeadSlot = 6

// armourPiece is one armour of the item catalogue a wearer may put on.
type armourPiece struct {
	armor    data.Armor
	code     data.ItemCode
	material int
}

// armourPieces walks the armour catalogue and yields every piece the table
// builds and the wearer may wear: mage-ness decides which.
func armourPieces(t *Table, mage bool) iter.Seq[armourPiece] {
	return func(yield func(armourPiece) bool) {
		for row := range data.CatalogueRows(t.Armors, data.ArmorShopClass) {
			for shape, material := range data.BuiltPairs(t.Shapes, t.Materials) {
				code := row.Code(shape, material)
				a, err := data.ArmorFromCode(code, t.Shapes, t.Materials, t.Armors)
				if err != nil {
					continue
				}
				if ok, _ := data.AllowsItem(code, mage, t.Weapons, t.Shields, t.Armors); !ok {
					continue
				}
				if !yield(armourPiece{armor: a, code: code, material: material}) {
					return
				}
			}
		}
	}
}

// pieceCellName is the name an item cell spells for code.
func pieceCellName(t *Table, code data.ItemCode) string {
	return data.ComposedItemName(code, t.Shapes, t.Materials, t.Weapons, t.Shields, t.Armors)
}

// BestFighterMaterial is the material, among those the armour catalogue
// builds for a fighter, that scales protection the most; the lowest material
// when two tie.
func BestFighterMaterial(t *Table) (int, error) {
	if t == nil || t.Armors == nil || t.Shapes == nil || t.Materials == nil {
		return 0, fmt.Errorf("the armour table is incomplete")
	}
	best, rank := -1, 0.0
	for p := range armourPieces(t, false) {
		r := data.MaterialDefence(t.Materials, p.material)
		if best < 0 || r > rank || r == rank && p.material < best {
			best, rank = p.material, r
		}
	}
	if best < 0 {
		return 0, fmt.Errorf("no armour a fighter may wear")
	}
	return best, nil
}

// BestArmourCells are the armour cells of the best set of pieces for a
// wearer: for every armour slot the item table has, the piece with the most
// protection (defence and absorption) among the pieces of material (any piece
// when material is negative) that mage-ness allows, the piece of the lowest
// item code when two tie. The slot skip stays empty, as does a slot no
// allowed piece fills. The names come back in slot order, each followed by
// effects.
func BestArmourCells(t *Table, mage bool, material, skip int, effects string) ([]string, error) {
	if t == nil || t.Armors == nil || t.Shapes == nil || t.Materials == nil {
		return nil, fmt.Errorf("the armour table is incomplete")
	}
	type pick struct {
		score int32
		code  data.ItemCode
	}
	best := map[int32]pick{}
	for p := range armourPieces(t, mage) {
		if p.armor.Slot == int32(skip) || material >= 0 && p.material != material {
			continue
		}
		score := p.armor.Defence + p.armor.Absorption
		if at, held := best[p.armor.Slot]; !held || score > at.score || score == at.score && p.code < at.code {
			best[p.armor.Slot] = pick{score: score, code: p.code}
		}
	}
	var out []string
	for _, slot := range slices.Sorted(maps.Keys(best)) {
		out = append(out, pieceCellName(t, best[slot].code)+" "+effects)
	}
	return out, nil
}

// BestBladeName is the name of the blade weapon of material material that the
// item table builds for two hands, in the row and quality with the most
// damage. A ranged weapon or one that leaves a hand free is not one.
func BestBladeName(t *Table, material int) (string, error) {
	if t == nil || t.Weapons == nil || t.Shapes == nil || t.Materials == nil {
		return "", fmt.Errorf("the weapon table is incomplete")
	}
	var code data.ItemCode
	score := int32(-1)
	for row := range data.CatalogueRows(t.Weapons, data.WeaponShopClass) {
		for shape, m := range data.BuiltPairs(t.Shapes, t.Materials) {
			if m != material {
				continue
			}
			c := row.Code(shape, m)
			w, err := data.WeaponFromCode(c, t.Shapes, t.Materials, t.Weapons)
			if err != nil || w.Ranged() || w.AttackType != data.SkillBlade || WeaponAllowsShield(c, t) {
				continue
			}
			if d := w.DamageBase + w.DamageSpread; d > score {
				code, score = c, d
			}
		}
	}
	if score < 0 {
		return "", fmt.Errorf("no two-handed blade of material %d in the item table", material)
	}
	return pieceCellName(t, code), nil
}
