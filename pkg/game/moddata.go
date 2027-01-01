package game

import (
	"errors"
	"fmt"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/locale"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modui"
)

// ModDataReport is what applying the mods' data reports: the fields a later
// mod sets over an earlier one, the warnings of the rules that refuse
// nothing, and the lines the check prints on what was applied.
type ModDataReport struct {
	Overrides []string
	Warnings  []string
	warnings  mod.Warnings
	Applied   []string
	// missionWarnings, metWarnings and modMissions are the missions step's
	// answers, kept until the structures are applied: the map rules read the
	// mod's own structure rows, which apply after the missions.
	missionWarnings, metWarnings mod.Warnings
	bodyWarnings, offerWarnings  mod.Warnings
	modMissions                  mod.MissionData
	// factors are the changed factors, checked once the items are applied.
	factors []mod.FactorRow
	numbers mapNumbers
}

// modDataKind is how one declared kind of the mods' data reaches the front end.
type modDataKind struct {
	// seat hands the definition table what the mods declare, nothing included.
	seat func(f *FrontEnd, d mod.Data)
	// empty: set is left out.
	empty func(d mod.Data) bool
	// ready false: lacks refuses.
	ready func(f *FrontEnd) bool
	lacks error
	set   func(f *FrontEnd, d mod.Data, r *ModDataReport) error
	// check runs last, whether set ran or not.
	check func(f *FrontEnd, d mod.Data, r *ModDataReport) error
}

func (k modDataKind) apply(f *FrontEnd, d mod.Data, r *ModDataReport) error {
	if k.seat != nil && f.Table != nil {
		k.seat(f, d)
	}
	if k.set != nil && (k.empty == nil || !k.empty(d)) {
		if k.ready != nil && !k.ready(f) {
			return k.lacks
		}
		if err := k.set(f, d, r); err != nil {
			return err
		}
	}
	if k.check != nil {
		return k.check(f, d, r)
	}
	return nil
}

// layered is the set of a kind that answers the fields a later mod sets over
// an earlier one, which the report lists, refused or not.
func layered(set func(f *FrontEnd, d mod.Data) ([]mod.Override, error)) func(*FrontEnd, mod.Data, *ModDataReport) error {
	return func(f *FrontEnd, d mod.Data, r *ModDataReport) error {
		overrides, err := set(f, d)
		r.override(overrides)
		return err
	}
}

func classStep[R modClassRow, C any](kind modClassKind[R, C], target func(*mapNumbers) *map[int]keyStatement, owner func(R) string) modDataKind {
	return modDataKind{empty: func(d mod.Data) bool { return len(kind.declared(d)) == 0 }, set: func(f *FrontEnd, d mod.Data, r *ModDataReport) error {
		numbers := map[int]keyStatement{}
		*target(&r.numbers) = numbers
		first := keyOwners(kind.declared(d), owner, kind.key)
		overrides, err := setModClasses(f, d, kind, func(key string, id int) { numbers[id] = keyStatement{first[key], key} })
		r.override(overrides)
		return err
	}}
}

func hasTable(f *FrontEnd) bool    { return f.Table != nil }
func hasArchives(f *FrontEnd) bool { return f.Archives != nil && f.Archives.Containers != nil }

var noItemTables = mod.Refuse("editor.mod.why.items", errors.New("the install has no item tables for the mods to extend"))

// modDataAppliers apply each kind of mod.DataKinds, by its name. Screens and
// settings reach no front end table: the window takes the screens
// (ui.App.SetModScreens) and the mods' run takes the settings.
var modDataAppliers = map[string]modDataKind{
	"factors": {
		empty: func(d mod.Data) bool { return d.Factors.Empty() },
		ready: func(f *FrontEnd) bool {
			return f.Table != nil && f.Table.Materials != nil && f.Table.Shapes != nil && f.Table.Weapons != nil
		},
		lacks: noItemTables,
		set: func(f *FrontEnd, d mod.Data, r *ModDataReport) error {
			rows, overrides, err := f.setModFactors(d.Factors)
			r.override(overrides)
			r.factors = rows
			return err
		},
	},
	"items": {
		seat: func(f *FrontEnd, d mod.Data) {
			f.Table.Mods.Documents = d.Documents
			selector := f.textSelector()
			f.Table.EncodeName = func(name string) string {
				if s, err := encodeSaveLabel(name, selector); err == nil {
					return s
				}
				return name // it is in the install's bytes, or has no form in them
			}
		},
		empty: func(d mod.Data) bool {
			return d.Items.Empty() && d.Documents.Empty() && len(d.Factors.AddedMaterials()) == 0
		},
		ready: func(f *FrontEnd) bool {
			t := f.Table
			return t != nil && t.Shapes != nil && t.Materials != nil && t.Armors != nil && t.Shields != nil && t.Weapons != nil
		},
		lacks: noItemTables,
		set: layered(func(f *FrontEnd, d mod.Data) ([]mod.Override, error) {
			return f.setModItems(d.Items, d.Factors.AddedMaterials()...)
		}),
		check: func(f *FrontEnd, _ mod.Data, r *ModDataReport) error { return f.settleFactors(r.factors) },
	},
	"characters": {
		empty: func(d mod.Data) bool { return d.Characters.Empty() },
		ready: func(f *FrontEnd) bool { return f.Table != nil && f.Table.Humans != nil },
		lacks: errors.New("the install has no definition rows for the mods to edit"),
		set:   layered(func(f *FrontEnd, d mod.Data) ([]mod.Override, error) { return f.setModCharacters(d.Characters) }),
	},
	"screens": {},
	"companions": {
		empty: func(d mod.Data) bool { return d.Companions.Empty() }, ready: hasTable, lacks: errModFrontEnd,
		set: layered(func(f *FrontEnd, d mod.Data) ([]mod.Override, error) { return f.setModCompanions(d.Companions) }),
	},
	"spells": {
		empty: func(d mod.Data) bool { return d.Spells.Empty() }, ready: hasTable, lacks: errModFrontEnd,
		set: layered(func(f *FrontEnd, d mod.Data) ([]mod.Override, error) { return f.setModSpells(d.Spells) }),
	},
	// The body sheets and the weapon bodies apply together: a weapon body
	// may name a sheet a mod supplies.
	"body sheets": {},
	"weapon bodies": {
		empty: func(d mod.Data) bool { return d.Bodies.Empty() },
		ready: func(f *FrontEnd) bool {
			return hasTable(f) && f.Table.Weapons != nil && hasArchives(f) && f.Units != nil
		},
		lacks: errModFrontEnd,
		set: func(f *FrontEnd, d mod.Data, r *ModDataReport) error {
			overrides, warnings, err := f.setModBodies(d.Bodies)
			r.override(overrides)
			r.bodyWarnings = append(r.bodyWarnings, warnings...)
			return err
		},
	},
	"globals": {seat: func(f *FrontEnd, d mod.Data) { f.Table.Mods.Globals = d.Globals }},
	// The registers' folders are items: the items above seat the registers
	// on the table and build the folders.
	"documents": {},
	"missions": {
		empty: func(d mod.Data) bool { return d.Missions.Empty() },
		ready: func(f *FrontEnd) bool { return hasTable(f) && hasArchives(f) },
		lacks: errors.New("the front end has no definition table or archives to carry the mods' missions"),
		set: func(f *FrontEnd, d mod.Data, r *ModDataReport) error {
			missions, warnings := f.mapsOfOwnContent(d)
			r.warnings = warnings
			answers, err := f.setModMissions(missions, d.Towns.HandedOut())
			r.override(answers.overrides)
			if err != nil {
				return err
			}
			r.missionWarnings = append(warnings, answers.listing...)
			r.metWarnings, r.modMissions = answers.companions, answers.merged
			return nil
		},
		check: func(f *FrontEnd, _ mod.Data, r *ModDataReport) error {
			r.Applied = append(r.Applied, tableMissions(f.Table).Replacements()...)
			return nil
		},
	},
	"towns": {
		empty: func(d mod.Data) bool { return d.Towns.Empty() }, ready: hasArchives,
		lacks: errors.New("the front end has no archives to carry the mods' towns"),
		set: func(f *FrontEnd, d mod.Data, r *ModDataReport) error {
			overrides, err := f.setModTowns(d.Towns, func(w error) { r.offerWarnings = append(r.offerWarnings, w) })
			r.override(overrides)
			if err != nil {
				return err
			}
			r.Applied = append(r.Applied, f.Campaign.Value().Towns.townLines()...)
			return nil
		},
		// The offer rows stand now, with a companion's talk among them.
		check: func(f *FrontEnd, d mod.Data, _ *ModDataReport) error {
			if d.Companions.Empty() {
				return nil
			}
			return f.checkInnJoins()
		},
	},
	"speakers": {
		empty: func(d mod.Data) bool { return d.Speakers.Empty() }, ready: hasTable,
		lacks: errors.New("the install has no speaker records for the mods to add to"),
		set:   layered(func(f *FrontEnd, d mod.Data) ([]mod.Override, error) { return f.setModSpeakers(d.Speakers) }),
		check: func(f *FrontEnd, d mod.Data, _ *ModDataReport) error {
			var catalog *data.NPCCatalog
			if f.Table != nil {
				catalog = f.Table.NPCCatalog
			}
			return checkRowSpeakers(d.Towns, catalog)
		},
	},
	"structures": classStep(structureClassKind, func(n *mapNumbers) *map[int]keyStatement { return &n.structures }, func(r mod.Structure) string { return r.Mod }),
	"dolls": {
		empty: func(d mod.Data) bool { return d.Dolls.Empty() }, ready: hasArchives,
		lacks: errors.New("the install has no figure folders for the mods' dolls"),
		set:   func(f *FrontEnd, d mod.Data, _ *ModDataReport) error { return f.setModDolls(d.Dolls) },
	},
	"objects":   classStep(objectClassKind, func(n *mapNumbers) *map[int]keyStatement { return &n.scenery }, func(r mod.Object) string { return r.Mod }),
	"creatures": classStep(creatureClassKind, func(n *mapNumbers) *map[int]keyStatement { return &n.units }, func(r mod.Creature) string { return r.Mod }),
	"terrain":   {set: func(f *FrontEnd, d mod.Data, _ *ModDataReport) error { return f.setModTerrain(d.Terrain) }},
	"settings":  {},
}

func (r *ModDataReport) override(list []mod.Override) {
	for _, o := range list {
		r.Overrides = append(r.Overrides, o.String())
	}
}

// SetModData applies what the mods' data files declare, each kind of
// mod.DataKinds in its order, after SetMods and before any game is opened.
// views are the pages the mods' scripts register, judged with the data.
// Every refusal names the mod, the file and the line. On a refusal the
// report holds what the kinds applied before it reported.
func (f *FrontEnd) SetModData(d mod.Data, views ...modui.Entry) (r ModDataReport, err error) {
	defer func() { r.Warnings = r.warnings.Lines() }()
	if f.Table != nil {
		// Items and creatures name the spells they cast, so a brought spell
		// stands in the table before the first kind is read.
		f.Table.Spells = f.Table.BringSpells(d.Spells).Spells
		d.Spells.Rows = slices.Clone(d.Spells.Rows)
		for i, row := range d.Spells.Rows {
			if row.Word != "" {
				d.Spells.Rows[i].Name.Val = row.Word
			}
		}
	}
	for _, k := range mod.DataKinds() {
		kind, ok := modDataAppliers[k.Name]
		if !ok {
			return r, fmt.Errorf("the game has no apply step for the mods' %s", k.Name)
		}
		if err := kind.apply(f, d, &r); err != nil {
			return r, err
		}
	}
	// A hire may be a creature, which the mods bring after the towns.
	if err := f.bindOwnHires(); err != nil {
		return r, err
	}
	if f.Table != nil {
		r.numbers.itemsOf(f.Table)
		l, _ := locale.ByBaseSuffix(f.Archives.BaseID())
		f.Table.Mods.UnitNames = classNames(r.numbers.units, f.Table.Mods.Creatures, classWords(d.Creatures.Creatures, l.Code,
			func(c mod.Creature) (mod.RowHead, string, string) { return c.RowHead, c.Key, c.Name }))
		f.Table.Mods.BuildingNames = classNames(r.numbers.structures, nil, classWords(d.Structures.Structures, l.Code,
			func(s mod.Structure) (mod.RowHead, string, string) { return s.RowHead, s.Key, s.Name }))
	}
	// The missions apply before the structures; the map rules read the
	// mod's structure rows and run once those are applied.
	mapWarnings, err := f.modMapWarnings(r.modMissions)
	if err != nil {
		return r, err
	}
	r.warnings = append(append(append(r.missionWarnings, mapWarnings...), r.metWarnings...), r.bodyWarnings...)
	r.warnings = append(r.warnings, r.offerWarnings...)
	r.warnings = append(r.warnings, f.addedTownWarnings(d.Towns, views)...)
	unfinished, err := f.checkCampaignEnds(d.Towns)
	if err != nil {
		return r, err
	}
	r.warnings = append(r.warnings, unfinished...)
	r.warnings = append(r.warnings, itemNameWarnings(f.Table, d)...)
	r.warnings = append(r.warnings, thingPairWarnings(f.Table, d.Items)...)
	r.warnings = append(r.warnings, f.idleWarnings(d, r.modMissions, views)...)
	r.warnings = append(r.warnings, endlessTalks(r.modMissions, d.Towns.Dialogues)...)
	r.warnings = append(r.warnings, longAnimations(d)...)
	r.warnings = append(r.warnings, unevenAnimations(f.Archives, d)...)
	if f.modCampaign() {
		id, file, _ := modSource(f.Archives, ScenarioRegistry)
		r.warnings = append(r.warnings, f.Campaign.Value().movedSideWarnings(mod.Source{Mod: id, File: file})...)
	}
	return r, nil
}

func itemNameWarnings(t *mapload.Table, d mod.Data) (warnings mod.Warnings) {
	type key struct{ mod, file, name string }
	seen := map[key]bool{}
	check := func(id, file string, line int, names []string) {
		for _, name := range names {
			k := key{id, file, name}
			if seen[k] {
				continue
			}
			seen[k] = true
			now, ok := mapload.ItemByModName(name, t)
			if !ok {
				continue
			}
			old, ok := mapload.CheatItem(name, t)
			if !ok || mapload.CodeOf(old) == mapload.CodeOf(now) {
				continue
			}
			before := mapload.FullItemName(t, mapload.CodeOf(old))
			after := mapload.FullItemName(t, mapload.CodeOf(now))
			log := itemFileError(id, file, line, "%q used to give %q and now gives %q. Write the full name of the one you want.", name, before, after)
			warnings = append(warnings, mod.Refuse("editor.mod.warn.itemshape", log, id, file, line, name, before, after))
		}
	}
	for _, m := range d.Missions.Missions {
		for _, p := range m.Party {
			check(m.Mod, m.File, m.PartyLine, p.Pack)
		}
		for _, a := range m.Adjust {
			check(m.Mod, m.File, m.AdjustLine, a.Pack)
		}
	}
	for _, c := range d.Characters.Rows {
		line := c.PackLine
		if line == 0 {
			line = c.Line
		}
		check(c.Mod, c.File, line, c.Pack)
	}
	for _, r := range d.Towns.Offers {
		line := mod.RowHead{Line: r.Line, Fields: r.Fields}.FieldLine("things")
		check(r.Mod, r.File, line, r.Row.Things)
	}
	return warnings
}
