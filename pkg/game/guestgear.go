package game

import (
	"fmt"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
)

// bestGearRules is what the best-gear switch of a test party gives, as the
// names the item and spell tables hold. A fighter wears the pieces of
// FighterMaterial with the most protection in every armour slot but the head
// (the slot of the pieces named with HeadRow) and holds the weapon
// FighterWeapon of that material in its best quality. A mage wears the allowed piece with the
// most protection of any material in every armour slot, and holds the first
// of Staffs; the others go to his pack. Every worn piece and the fighter's
// weapon carry Effects. The staffs are the game's own starting staff, cast
// at Power.
var bestGearRules = struct {
	FighterMaterial, FighterWeapon, HeadRow, Effects string
	Power                                            int
	Staffs                                           []string
}{
	FighterMaterial: "Crystal", FighterWeapon: "Two Handed Sword", HeadRow: "Helm", Effects: "{body=3}",
	Power: 100, Staffs: []string{"Prismatic Spray", "Stone Curse"},
}

// bestGearCells are the equipment cells, and the pack's cells, of the best
// gear for a member who is a mage or not. A member who is not a mage gets the
// fighter's set, whatever else his class is. An error says which item or
// spell the item tables of this install lack.
func bestGearCells(table *mapload.Table, mage bool) (cells map[int]string, pack []string, err error) {
	if table == nil || table.Armors == nil {
		return nil, nil, fmt.Errorf("the item tables are not read")
	}
	cells = map[int]string{}
	armour := data.HumanCellArmour
	put := func(names []string) error {
		if armour+len(names) > data.HumanCellCount {
			return fmt.Errorf("the best set has %d pieces; a row holds %d", len(names), data.HumanCellCount-data.HumanCellArmour)
		}
		for _, n := range names {
			cells[armour] = n
			armour++
		}
		return nil
	}
	if mage {
		staff, _, _, perr := mapload.ParseItemCell(mageStaffName(true), table)
		if perr != nil {
			return nil, nil, perr
		}
		for i, spell := range bestGearRules.Staffs {
			cell := fmt.Sprintf("%s {castSpell=%s:%d}", staff, strings.ReplaceAll(spell, " ", "_"), bestGearRules.Power)
			if _, ok := mapload.CheatItem(cell, table); !ok {
				return nil, nil, fmt.Errorf("no staff casts %q", spell)
			}
			if i == 0 {
				cells[data.HumanCellWeapon] = cell
			} else {
				pack = append(pack, cell)
			}
		}
		names, aerr := mapload.BestArmourCells(table, true, "", "", bestGearRules.Effects)
		if aerr != nil {
			return nil, nil, aerr
		}
		if len(names) == 0 {
			return nil, nil, fmt.Errorf("no armour a mage may wear")
		}
		return cells, pack, put(names)
	}
	weapon, werr := mapload.BestWeaponName(table, bestGearRules.FighterWeapon, bestGearRules.FighterMaterial)
	if werr != nil {
		return nil, nil, werr
	}
	cells[data.HumanCellWeapon] = weapon + " " + bestGearRules.Effects
	names, aerr := mapload.BestArmourCells(table, false, bestGearRules.FighterMaterial, bestGearRules.HeadRow, bestGearRules.Effects)
	if aerr != nil {
		return nil, nil, aerr
	}
	if len(names) == 0 {
		return nil, nil, fmt.Errorf("no armour of material %q", bestGearRules.FighterMaterial)
	}
	return cells, pack, put(names)
}

// bestGearOffered reports whether the item tables of table can give the best
// gear to a member who is a mage or not.
func bestGearOffered(table *mapload.Table, mage bool) bool {
	cells, _, err := bestGearCells(table, mage)
	return err == nil && mapload.CheckCharacterCells(table, cells) == nil
}

// grantBestGear dresses member p in the best gear for his class through the
// one wear of a person's cells.
func grantBestGear(p *mapload.PartyMember, table *mapload.Table) error {
	cells, pack, err := bestGearCells(table, p.Mage)
	if err != nil {
		return err
	}
	return mapload.WearPartyCells(p, cells, pack, table)
}
