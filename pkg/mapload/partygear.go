package mapload

import (
	"fmt"
	"iter"
	"maps"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// WearPartyCells wears the checked row and packs displaced items with the
// named pack contents. An invalid cell refuses the whole grant.
func WearPartyCells(p *PartyMember, cells map[int]string, pack []string, t *Table, materialize func(*PartyMember)) error {
	row, added, err := checkCharacterCells(t, cells, true)
	if err != nil {
		return err
	}
	worn, displaced, weapon, _, _, err := row.wear(anyWearer, t)
	if err != nil {
		return err
	}
	equipped := MintedEquipment(*p, t)
	carried := MemberCarriedItems(*p, t)
	for slot := range sim.Worn(&worn) {
		if worn[slot].Empty() {
			continue
		}
		if _, _, spell := worn[slot].CastSpell(); spell {
			worn[slot] = SourceEquippedItem(worn[slot], t)
		}
		if !equipped[slot].Empty() {
			carried = append(carried, equipped[slot])
		}
		equipped[slot] = worn[slot]
	}
	carried = append(carried, displaced...)
	before, positions := clonePartyMember(*p), p.Positions
	for _, pos := range slices.Sorted(maps.Keys(added)) {
		if old := sim.Positioned(positions, added[pos].Slot); !old.Empty() {
			carried = append(carried, old)
		}
		positions = sim.WithPosition(positions, added[pos])
	}
	for _, cell := range pack {
		item, ok := ItemByModName(cell, t)
		if !ok {
			return fmt.Errorf("pack item %w", UnreadItem(cell, t))
		}
		carried = append(carried, item)
	}
	NormalizeShieldLoadout(&equipped, &carried, t)
	p.Positions = positions
	writePartyStock(p, equipped, carried)
	if weapon != nil {
		p.Weapon = weapon
		materialize(p)
	}
	if err := UpdatePartyLoad(before, p, t, true, true); err != nil {
		*p = before
		return err
	}
	return nil
}

// PartyItemCells sorts item names into the cells of a person's row for
// WearPartyCells: the first weapon to the weapon cell, the first shield to
// the shield cell, and each armour piece of a slot no earlier piece takes to
// the next armour cell. An item of an added place no earlier one takes gets a
// cell past the row's own. The names no cell takes are rest, in order, for the
// pack.
func PartyItemCells(names []string, t *Table) (cells map[int]string, rest []string) {
	cells = map[int]string{}
	armour, added, worn := data.HumanCellArmour, data.HumanCellCount, map[int]bool{}
	for _, name := range names {
		item, ok := readItem(name, t, shownLast, &name)
		if !ok {
			rest = append(rest, name)
			continue
		}
		code := CodeOf(item)
		cell := -1
		if m, ok := PositionFor(t, item.Code); ok {
			place := m.Position
			if !worn[place.Slot] {
				cell, worn[place.Slot] = added, true
				added++
			}
		} else if code.Family() == data.ItemWeapon {
			cell = data.HumanCellWeapon
		} else if code.Family() == data.ItemShield {
			cell = data.HumanCellShield
		} else if code.Family() == data.ItemArmour && armour < data.HumanCellCount {
			if slot, ok := data.EquipSlotFor(code); ok && !worn[slot] {
				cell, worn[slot] = armour, true
				armour++
			}
		}
		if _, taken := cells[cell]; cell < 0 || taken {
			rest = append(rest, name)
			continue
		}
		cells[cell] = name
	}
	return cells, rest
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
// has and the wearer may wear: mage-ness decides which.
func armourPieces(t *Table, mage bool) iter.Seq[armourPiece] {
	return func(yield func(armourPiece) bool) {
		for row := range data.CatalogueRows(t.Armors, data.ArmorShopClass) {
			for shape, material := range row.Pairs() {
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

// FullItemName is the name an item cell spells for code.
func FullItemName(t *Table, code data.ItemCode) string {
	if code.Family() == data.ItemCarried {
		return carriedRowName(t, code)
	}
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
	best := map[int]pick{}
	for p := range armourPieces(t, mage) {
		place, ok := EquipTarget(p.code, t)
		if !ok || place == skip || material >= 0 && p.material != material {
			continue
		}
		score := p.armor.Defence + p.armor.Absorption
		if at, held := best[place]; !held || score > at.score || score == at.score && p.code < at.code {
			best[place] = pick{score: score, code: p.code}
		}
	}
	var out []string
	for _, slot := range slices.Sorted(maps.Keys(best)) {
		out = append(out, FullItemName(t, best[slot].code)+" "+effects)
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
		for shape, m := range row.Pairs() {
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
	return FullItemName(t, code), nil
}
