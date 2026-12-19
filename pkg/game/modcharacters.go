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
	edits := map[bool]map[int]data.RowEdit{false: {}, true: {}}
	gear := map[mapload.GearTarget]mod.RowGear{}
	var named []mapload.ModCharacter
	for _, c := range rows {
		tg, base, idx := templateTargetOf(t, c.Target)
		if len(idx) == 0 {
			return nil, itemFileError(c.Mod, c.File, c.Line, "no definition row is named %q, nor is %q a family of tier rows", c.Target, c.Target)
		}
		if templateKeysOf(c)&^tg.takes != 0 {
			return nil, itemFileError(c.Mod, c.File, c.Line, tg.refusal, c.Target)
		}
		var names []string
		for _, i := range idx {
			names = append(names, base.EntryName(i))
			at := mapload.GearTarget{Creature: tg.creature, Row: i}
			edit, g := edits[tg.creature][i], gear[at]
			if err := applyUnitTemplate(c, tg, base, i, &edit, &g); err != nil {
				return nil, err
			}
			edits[tg.creature][i] = edit
			if g.Weapon != nil || g.Shield != nil || g.Armour != nil || len(g.Pack) != 0 || len(g.Wear) != 0 {
				gear[at] = g
			}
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
	for _, tg := range templateTargets {
		if len(edits[tg.creature]) != 0 {
			tg.install(f, t, data.NewEditedRows(tg.rows(t), edits[tg.creature]))
		}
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

// templateKeys are the keys of a [[character]] edit a unit kind may refuse.
type templateKeys uint8

const (
	keyName templateKeys = 1 << iota
	keyKind
	keyFace
	keyStrip
)

// templateKeysOf are the refusable keys the edit c sets.
func templateKeysOf(c mod.CharacterRow) templateKeys {
	var k templateKeys
	if c.NameKey != "" {
		k |= keyName
	}
	if c.Kind != "" {
		k |= keyKind
	}
	if c.Face != 0 {
		k |= keyFace
	}
	if len(c.Strip) != 0 {
		k |= keyStrip
	}
	return k
}

// templateTarget is one unit kind's row of the unit template: the table of its
// definition rows, where its weapon, shield and armour go (the row's cells, or
// the gear map), and which refusable keys it takes.
type templateTarget struct {
	creature bool
	// changeOnly: the Characters page offers the rows of this kind to change, not to copy.
	changeOnly bool
	rows       func(t *mapload.Table) data.Collection
	install    func(f *FrontEnd, t *mapload.Table, edited *data.EditedRows)
	minParams  int
	inCells    bool
	takes      templateKeys
	refusal    string
	// seed is the editor's start of a change of a row of this kind.
	seed func(r *mod.CharacterRow, name string, params []int32) error
}

var humanTemplate = templateTarget{
	rows:      func(t *mapload.Table) data.Collection { return t.Humans },
	install:   func(f *FrontEnd, t *mapload.Table, e *data.EditedRows) { t.Humans, f.Humans = e, e },
	minParams: data.HumanSlotsRequired,
	inCells:   true,
	takes:     keyName | keyKind | keyFace | keyStrip,
	seed: func(r *mod.CharacterRow, name string, params []int32) error {
		def, err := data.NewHumanDef(name, params)
		if err != nil {
			return err
		}
		r.Face = max(1, min(mod.MaxFace, def.Face))
		return nil
	},
}

var creatureTemplate = templateTarget{
	creature:   true,
	changeOnly: true,
	rows:       func(t *mapload.Table) data.Collection { return t.Units },
	install:    func(_ *FrontEnd, t *mapload.Table, e *data.EditedRows) { t.Units = e },
	refusal:    "%q is a creature row; it takes the unit template keys (body, reaction, mind, spirit, weapon, shield, armour, pack, gold) only",
	seed: func(r *mod.CharacterRow, name string, params []int32) error {
		def, err := data.NewUnitDef(name, params)
		if err != nil {
			return err
		}
		r.Stats[0] = max(1, min(mod.AdjustMost, def.Body))
		return nil
	},
}

// templateTargets are the unit kinds in the order a target name is looked up.
var templateTargets = []templateTarget{humanTemplate, creatureTemplate}

// templateKindTarget is the template row of a placed unit's kind.
var templateKindTarget = map[mapload.UnitKind]templateTarget{
	mapload.UnitPerson:   humanTemplate,
	mapload.UnitNamed:    humanTemplate,
	mapload.UnitCreature: creatureTemplate,
}

// templateTargetOf is the first unit kind whose definition rows the target
// names, with those rows.
func templateTargetOf(t *mapload.Table, target string) (templateTarget, data.Collection, []int) {
	for _, tg := range templateTargets {
		if base := tg.rows(t); base != nil {
			if rows := characterRows(base, target); len(rows) != 0 {
				return tg, base, rows
			}
		}
	}
	return templateTarget{}, nil, nil
}

// applyUnitTemplate is the one builder of a unit template: the edit c applied
// to row of base, into the row's edit and its gear. A key the kind takes goes
// where the target row says.
func applyUnitTemplate(c mod.CharacterRow, tg templateTarget, base data.Collection, row int, edit *data.RowEdit, g *mod.RowGear) error {
	name := base.EntryName(row)
	if edit.Params == nil {
		edit.Params = map[int]int32{}
	}
	if tg.inCells && edit.Cells == nil {
		edit.Cells = map[int]string{}
	}
	if len(base.EntryParams(row)) < tg.minParams {
		return itemFileError(c.Mod, c.File, c.Line, "the row %q carries no class and figure columns to edit", name)
	}
	if c.Kind != "" {
		like, ok := characterKindRow(base, c.Kind, name)
		if !ok {
			return itemFileError(c.Mod, c.File, c.KindLine, "no definition row is named %q, nor %q followed by the tier of %q", c.Kind, c.Kind, name)
		}
		p := base.EntryParams(like)
		if len(p) < data.HumanSlotsRequired {
			return itemFileError(c.Mod, c.File, c.KindLine, "the row %q carries no class and figure columns to take", base.EntryName(like))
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
		if tg.inCells {
			edit.Cells[data.HumanCellWeapon] = *c.Weapon
		} else {
			g.Weapon = c.Weapon
		}
	}
	if c.Shield != nil {
		if tg.inCells {
			edit.Cells[data.HumanCellShield] = *c.Shield
		} else {
			g.Shield = c.Shield
		}
	}
	if c.Armour != nil {
		if !tg.inCells {
			g.Armour = slices.Clone(c.Armour)
		}
		for cell := data.HumanCellArmour; tg.inCells && cell < data.HumanCellCount; cell++ {
			edit.Cells[cell] = ""
			if k := cell - data.HumanCellArmour; k < len(c.Armour) {
				edit.Cells[cell] = c.Armour[k]
			}
		}
	}
	if len(c.Pack) != 0 {
		g.Pack = slices.Clone(c.Pack)
	}
	for _, s := range c.Strip {
		switch s {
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
	return nil
}
