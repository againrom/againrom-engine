package mapload

import (
	"fmt"
	"iter"
	"maps"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// addedCell is the item cell pos of a person's row names, by the rule of that
// cell, and the added place a mod gives it; ok is false for an item of the
// twelve slots. A cell past the row's own holds only such items.
func addedCell(pos int, name string, t *Table) (place mod.WearPosition, item sim.ItemInstance, ok bool) {
	if name == "" || pos == data.HumanCellWeapon {
		return place, item, false
	}
	err := fmt.Errorf("no shield")
	if pos == data.HumanCellShield || pos >= data.HumanCellCount {
		_, item, err = resolveShieldCell(name, t)
	}
	if err != nil && pos != data.HumanCellShield {
		_, item, err = resolveArmorCell(name, t)
	}
	if err != nil {
		return place, item, false
	}
	m, ok := PositionFor(t, item.Code)
	return m.Position, item, ok
}

// WearRowPositions puts on party member p the items of his row's cells that go
// to added places; a placed person's dress leaves them out. What his class may
// not wear, and a second item of a place, go to his pack.
func WearRowPositions(p *PartyMember, cells []string, t *Table) {
	for pos, name := range cells[:min(len(cells), data.HumanCellCount)] {
		place, item, ok := addedCell(pos, name, t)
		if !ok {
			continue
		}
		if !personWearer(p.Mage).wears(item, t) || !sim.Positioned(p.Positions, place.Slot).Empty() {
			p.Carried, p.CarriedItems = append(p.Carried, item.Code), append(p.CarriedItems, item)
			continue
		}
		p.Positions = sim.WithPosition(p.Positions, sim.Position{Key: place.Key, Slot: place.Slot, Item: item})
	}
}

// WearPartyCells puts on member p the items the cells name, as a person's
// row puts its cells on him (wearRowItems): each cell resolves through the
// item constructor to the slot its code names, and a shield the weapon leaves
// no hand for goes to the pack.
// A displaced item goes to the pack, and each pack cell is one more item. The weapon he holds (latched by materialize), his
// numbers and load follow. An unresolvable cell refuses the grant whole. A
// worn weapon takes its Spell as an equip builds it, and what he wore keeps
// the form he would be minted in (MintedEquipment).
func WearPartyCells(p *PartyMember, cells map[int]string, pack []string, t *Table, materialize func(*PartyMember)) error {
	if err := CheckCharacterCells(t, cells); err != nil {
		return err
	}
	names := make([]string, data.HumanCellCount)
	added := map[int]sim.Position{}
	for pos, name := range cells {
		place, item, ok := addedCell(pos, name, t)
		switch {
		case ok:
			added[pos] = sim.Position{Key: place.Key, Slot: place.Slot, Item: item}
		case pos < 0 || pos >= len(names):
			return fmt.Errorf("no equipment cell %d", pos)
		default:
			names[pos] = name
		}
	}
	worn, displaced, weapon, err := wearRowItems(names, anyWearer, t)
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
		item, ok := CheatItem(cell, t)
		if !ok {
			return fmt.Errorf("pack item %q is no item of the item tables", cell)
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
		cell := -1
		if place, _, ok := addedCell(added, name, t); ok {
			if !worn[place.Slot] {
				cell, worn[place.Slot] = added, true
				added++
			}
		} else if _, _, err := resolveWeaponCell(name, t); err == nil {
			cell = data.HumanCellWeapon
		} else if _, _, err := resolveShieldCell(name, t); err == nil {
			cell = data.HumanCellShield
		} else if a, _, err := resolveArmorCell(name, t); err == nil && armour < data.HumanCellCount {
			if slot, ok := data.EquipSlotFor(a.Code); ok && !worn[slot] {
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
	return pieceCellName(t, code), nil
}
