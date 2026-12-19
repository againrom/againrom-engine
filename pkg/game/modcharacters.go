package game

import (
	"errors"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
)

// SetModCharacters applies the character edits the mods make to the definition
// rows of the people the game builds, and records the names the panels show.
// It runs once, after SetMods and before any game is opened.
//
// An edit names definition rows (a row, or every tier of a family) and changes
// the class and figure columns of those rows, sets the statistics and the
// weapon and shield cells a unit template gives, takes equipment off their
// cells, and gives them a display name. Everything that builds a person from a
// row reads the edited row, so a tavern candidate, a hired squad, a saved party
// and a mission's placement of the row agree. A refusal names the mod, the file
// and the line.
func (f *FrontEnd) SetModCharacters(chars mod.CharacterData) error {
	_, err := f.setModCharacters(chars)
	return err
}

// setModCharacters applies target operations in load order and answers
// overrides in the merged catalog a guest party draws from.
func (f *FrontEnd) setModCharacters(chars mod.CharacterData) ([]mod.Override, error) {
	if chars.Empty() {
		return nil, nil
	}
	t := f.Table
	if t == nil || t.Humans == nil {
		return nil, errors.New("the install has no definition rows for the mods to edit")
	}
	base := t.Humans
	rows, catalog, overrides, err := mod.MergeCharacters(chars, installCharacters(t))
	if err != nil {
		return nil, err
	}
	for _, c := range catalog {
		if c.NPC != 0 {
			continue
		}
		if len(characterRows(base, c.Row)) == 0 {
			return nil, itemFileError(c.Mod, c.File, c.RowLine, "no definition row is named %q, nor is %q a family of tier rows", c.Row, c.Row)
		}
		if c.Name != "" {
			if _, err := encodeSaveLabel(c.Name, f.textSelector()); err != nil {
				return nil, itemFileError(c.Mod, c.File, c.NameLine, "the name %q cannot be drawn by this install: %v", c.Name, err)
			}
		}
	}
	edits := map[int]data.RowEdit{}
	creatureEdits := map[int]data.RowEdit{}
	gear := map[mapload.GearTarget]mod.RowGear{}
	var named []mapload.ModCharacter
	for _, c := range rows {
		rows := characterRows(base, c.Target)
		if len(rows) == 0 && t.Units != nil {
			if err := f.setCreatureTemplate(c, creatureEdits, gear); err != nil {
				return nil, err
			}
			continue
		}
		if len(rows) == 0 {
			return nil, itemFileError(c.Mod, c.File, c.Line, "no definition row is named %q, nor is %q a family of tier rows", c.Target, c.Target)
		}
		var names []string
		for _, i := range rows {
			name := base.EntryName(i)
			names = append(names, name)
			edit := edits[i]
			if edit.Params == nil {
				edit.Params = map[int]int32{}
			}
			if edit.Cells == nil {
				edit.Cells = map[int]string{}
			}
			if len(base.EntryParams(i)) < data.HumanSlotsRequired {
				return nil, itemFileError(c.Mod, c.File, c.Line, "the row %q carries no class and figure columns to edit", name)
			}
			if c.Kind != "" {
				like, ok := characterKindRow(base, c.Kind, name)
				if !ok {
					return nil, itemFileError(c.Mod, c.File, c.KindLine, "no definition row is named %q, nor %q followed by the tier of %q", c.Kind, c.Kind, name)
				}
				p := base.EntryParams(like)
				if len(p) < data.HumanSlotsRequired {
					return nil, itemFileError(c.Mod, c.File, c.KindLine, "the row %q carries no class and figure columns to take", base.EntryName(like))
				}
				for _, slot := range []int{data.HumanSlotTypeID, data.HumanSlotFace, data.HumanSlotGender} {
					edit.Params[slot] = p[slot]
				}
			}
			if c.Face != 0 {
				edit.Params[data.HumanSlotFace] = c.Face
			}
			for slot, v := range c.Stats {
				if v != 0 {
					edit.Params[slot] = v
				}
			}
			if c.Weapon != nil {
				edit.Cells[data.HumanCellWeapon] = *c.Weapon
			}
			if c.Shield != nil {
				edit.Cells[data.HumanCellShield] = *c.Shield
			}
			if c.Armour != nil {
				for cell := data.HumanCellArmour; cell < data.HumanCellCount; cell++ {
					edit.Cells[cell] = ""
					if k := cell - data.HumanCellArmour; k < len(c.Armour) {
						edit.Cells[cell] = c.Armour[k]
					}
				}
			}
			if len(c.Pack) != 0 {
				g := gear[mapload.GearTarget{Row: i}]
				g.Pack = slices.Clone(c.Pack)
				gear[mapload.GearTarget{Row: i}] = g
			}
			for _, g := range c.Strip {
				switch g {
				case mod.StripWeapon:
					edit.Cells[data.HumanCellWeapon] = ""
				case mod.StripShield:
					edit.Cells[data.HumanCellShield] = ""
				case mod.StripArmour:
					for cell := data.HumanCellArmour; cell < data.HumanCellCount; cell++ {
						edit.Cells[cell] = ""
					}
				}
			}
			edits[i] = edit
		}
		if c.Name != "" {
			// A panel draws the install's own byte alphabet, not UTF-8.
			shown, err := encodeSaveLabel(c.Name, f.textSelector())
			if err != nil {
				return nil, itemFileError(c.Mod, c.File, c.NameLine, "the name %q cannot be drawn by this install: %v", c.Name, err)
			}
			named = append(named, mapload.ModCharacter{Mod: c.Mod, Rows: names, Name: shown})
		}
	}
	edited := data.NewEditedRows(base, edits)
	t.Humans = edited
	f.Humans = edited
	if len(creatureEdits) != 0 {
		t.Units = data.NewEditedRows(t.Units, creatureEdits)
	}
	t.Mods.Gear = gear
	t.Mods.Characters = append(t.Mods.Characters[:0:0], named...)
	t.Mods.Catalog = catalog
	return overrides, nil
}

// installCharacters is layer 0 of the character catalog: the npc.reg records
// of the table's one NPC catalog.
func installCharacters(t *mapload.Table) []mod.Character {
	var npcs []int32
	for _, e := range t.NPCCatalog.Records() {
		if e.Mod == "" {
			npcs = append(npcs, e.ID)
		}
	}
	return mod.InstallCharacters(npcs)
}

// characterCatalog is the character catalog the session runs under: the
// mods' merged catalog when a mod's characters file made one, else the
// install's npc.reg records; nil with no table.
func characterCatalog(t *mapload.Table) []mod.Character {
	if t == nil {
		return nil
	}
	if t.Mods.Catalog != nil {
		return t.Mods.Catalog
	}
	return installCharacters(t)
}

// catalogCharacter is the character key names in the catalog the session
// runs under.
func catalogCharacter(t *mapload.Table, key string) (mod.Character, bool) {
	for _, c := range characterCatalog(t) {
		if c.Key == key {
			return c, true
		}
	}
	return mod.Character{}, false
}

// characterRows are the rows a target names: the row of that name, else every
// row named the target followed by "_" and a tier number.
func characterRows(c data.Collection, target string) []int {
	var exact, family []int
	for i := 1; i < c.Len(); i++ {
		name := c.EntryName(i)
		switch {
		case name == target:
			exact = append(exact, i)
		case strings.HasPrefix(name, target+"_") && allDigits(name[len(target)+1:]):
			family = append(family, i)
		}
	}
	if len(exact) != 0 {
		return exact
	}
	return family
}

// characterKindRow is the row a kind names for the row `of`: the row of that
// name, else the kind followed by the tier number `of` ends with, else the first
// row named the kind followed by digits.
func characterKindRow(c data.Collection, kind, of string) (int, bool) {
	first, tiered := 0, 0
	tier := ""
	if at := strings.LastIndexByte(of, '_'); at >= 0 && allDigits(of[at+1:]) {
		tier = of[at+1:]
	}
	for i := 1; i < c.Len(); i++ {
		name := c.EntryName(i)
		switch {
		case name == kind:
			return i, true
		case tier != "" && name == kind+tier && tiered == 0:
			tiered = i
		case strings.HasPrefix(name, kind) && allDigits(name[len(kind):]) && len(name) > len(kind) && first == 0:
			first = i
		}
	}
	if tiered != 0 {
		return tiered, true
	}
	return first, first != 0
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// modCharacterName is the display name a mod gives the person built from the
// definition row of that name.
func (in *InstallResources) modCharacterName(row string) (string, bool) {
	if in == nil || in.Table == nil {
		return "", false
	}
	return in.Table.Mods.CharacterName(row)
}

// setCreatureTemplate applies the unit template of a [[character]] edit whose
// target names Units rows: the statistics edit the rows' parameters, and the
// weapon, shield, armour and bag go to gear, which the creature's definition
// reads. A creature row takes no name, kind, face or strip.
func (f *FrontEnd) setCreatureTemplate(c mod.CharacterRow, edits map[int]data.RowEdit, gear map[mapload.GearTarget]mod.RowGear) error {
	rows := characterRows(f.Table.Units, c.Target)
	if len(rows) == 0 {
		return itemFileError(c.Mod, c.File, c.Line, "no definition row is named %q, nor is %q a family of tier rows", c.Target, c.Target)
	}
	if c.NameKey != "" || c.Kind != "" || c.Face != 0 || len(c.Strip) != 0 {
		return itemFileError(c.Mod, c.File, c.Line, "%q is a creature row; it takes the unit template keys (body, reaction, mind, spirit, weapon, shield, armour, pack, gold) only", c.Target)
	}
	for _, i := range rows {
		edit := edits[i]
		if edit.Params == nil {
			edit.Params = map[int]int32{}
		}
		for slot, v := range c.Stats {
			if v != 0 {
				edit.Params[slot] = v
			}
		}
		edits[i] = edit
		g := gear[mapload.GearTarget{Creature: true, Row: i}]
		if c.Weapon != nil {
			g.Weapon = c.Weapon
		}
		if c.Shield != nil {
			g.Shield = c.Shield
		}
		if c.Armour != nil {
			g.Armour = slices.Clone(c.Armour)
		}
		if len(c.Pack) != 0 {
			g.Pack = slices.Clone(c.Pack)
		}
		gear[mapload.GearTarget{Creature: true, Row: i}] = g
	}
	return nil
}
