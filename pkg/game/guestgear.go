package game

import (
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
)

// bestGearRules is what the best-gear switch of a test party gives. A fighter
// wears the pieces of the material that scales protection the most, with the
// most protection in every armour slot but the head, and holds the two-handed
// blade of that material with the most damage. Both are read from the item
// tables, not named. A mage wears the allowed piece with the most protection
// of any material in every armour slot, and holds the first of Staffs, the
// spell names of the spell table; the others go to his pack. Every worn
// piece and the fighter's weapon carry Effects. The staffs are the game's own
// starting staff, cast at Power.
var bestGearRules = struct {
	Effects string
	Power   int
	Staffs  []string
}{
	Effects: "{body=3}",
	Power:   100, Staffs: []string{"Prismatic Spray", "Stone Curse"},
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
		names, aerr := mapload.BestArmourCells(table, true, -1, 0, bestGearRules.Effects)
		if aerr != nil {
			return nil, nil, aerr
		}
		if len(names) == 0 {
			return nil, nil, fmt.Errorf("no armour a mage may wear")
		}
		return cells, pack, put(names)
	}
	material, merr := mapload.BestFighterMaterial(table)
	if merr != nil {
		return nil, nil, merr
	}
	weapon, werr := mapload.BestBladeName(table, material)
	if werr != nil {
		return nil, nil, werr
	}
	cells[data.HumanCellWeapon] = weapon + " " + bestGearRules.Effects
	names, aerr := mapload.BestArmourCells(table, false, material, mapload.ArmourHeadSlot, bestGearRules.Effects)
	if aerr != nil {
		return nil, nil, aerr
	}
	if len(names) == 0 {
		return nil, nil, fmt.Errorf("no armour of material %d", material)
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
	return mapload.WearPartyCells(p, cells, pack, table, materializeStartingWeapon)
}

// guestKitRowName is the name of the Humans row whose cells are the kit
// value of a character built from the row named built: his own row for own
// outside the four families a hero is created from, else the row of that
// stage of his family.
func guestKitRowName(built, value string) (string, bool) {
	family := built
	if at := strings.LastIndexByte(built, '_'); at > 0 && allDigits(built[at+1:]) {
		family = built[:at]
	}
	if !slices.Contains(data.ChargenBaseNames(), family) {
		if value == mod.GuestGearOwn {
			return built, true
		}
		return "", false
	}
	switch value {
	case mod.GuestGearStarting:
		return family, true
	case mod.GuestGearMonastery:
		return family + "_2", true
	case mod.GuestGearPrisoner:
		return family + "_3", true
	}
	return "", false
}

// guestKit is the ten equipment cells of the Humans row that is the kit
// value of the character s builds beside ref; false when the install holds
// no such row or one of its cells names no item. A cell the row leaves empty
// is empty in the kit.
func guestKit(t *mapload.Table, s mapload.CharacterSpec, ref []mapload.PartyMember, value string) (map[int]string, bool) {
	row, _, ok := mapload.CharacterRow(t, s, ref, false)
	if !ok {
		return nil, false
	}
	name, ok := guestKitRowName(t.Humans.EntryName(row), value)
	if !ok {
		return nil, false
	}
	kit := data.FindHumanByName(t.Humans, name)
	if kit == data.NotFound {
		return nil, false
	}
	cells := map[int]string{}
	for i, c := range t.Humans.EntryStrings(kit) {
		if i < data.HumanCellCount {
			cells[i] = c
		}
	}
	if mapload.CheckCharacterCells(t, cells) != nil {
		return nil, false
	}
	return cells, true
}

// guestKits is the mask of the kit values, bit n for the nth of
// mod.GuestGears, that character g beside ref has in the install.
func (in townInstall) guestKits(g mod.GuestMember, town int, ref []mapload.PartyMember) (kits uint8) {
	c, ok := catalogCharacter(in.table, g.Character)
	if !ok {
		return 0
	}
	s, err := guestSpec(in.table, c, g, nil, town)
	if err != nil {
		return 0
	}
	for n, v := range mod.GuestGears {
		if !guestGearIsKit(v) {
			continue
		}
		if _, ok := guestKit(in.table, s, ref, v); ok {
			kits |= 1 << (n + 1)
		}
	}
	return kits
}
