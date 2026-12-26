package game

import (
	"errors"
	"fmt"

	"againrom/pkg/data"
	"againrom/pkg/mod"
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
	bodyWarnings                 mod.Warnings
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

func classStep[R, C any](kind modClassKind[R, C], source func(mod.Data, *mapNumbers) ([]R, map[int]keyStatement), owner func(R) string) modDataKind {
	return modDataKind{empty: kind.empty, set: func(f *FrontEnd, d mod.Data, r *ModDataReport) error {
		var record []func(string, int)
		if source != nil {
			rows, numbers := source(d, &r.numbers)
			first := keyOwners(rows, owner, kind.key)
			record = append(record, func(key string, id int) { numbers[id] = keyStatement{first[key], key} })
		}
		overrides, err := setModClasses(f, d, kind, record...)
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
		set:   layered(func(f *FrontEnd, d mod.Data) ([]mod.Override, error) { return f.setModTowns(d.Towns) }),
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
	"structures": classStep(structureClassKind, func(d mod.Data, n *mapNumbers) ([]mod.Structure, map[int]keyStatement) {
		n.structures = map[int]keyStatement{}
		return d.Structures.Structures, n.structures
	}, func(r mod.Structure) string { return r.Mod }),
	"dolls": {
		empty: func(d mod.Data) bool { return d.Dolls.Empty() }, ready: hasArchives,
		lacks: errors.New("the install has no figure folders for the mods' dolls"),
		set:   func(f *FrontEnd, d mod.Data, _ *ModDataReport) error { return f.setModDolls(d.Dolls) },
	},
	"objects": classStep(objectClassKind, nil, nil),
	"creatures": classStep(creatureClassKind, func(d mod.Data, n *mapNumbers) ([]mod.Creature, map[int]keyStatement) {
		n.units = map[int]keyStatement{}
		return d.Creatures.Creatures, n.units
	}, func(r mod.Creature) string { return r.Mod }),
	"terrain":  {set: func(f *FrontEnd, d mod.Data, _ *ModDataReport) error { return f.setModTerrain(d.Terrain) }},
	"settings": {},
}

func (r *ModDataReport) override(list []mod.Override) {
	for _, o := range list {
		r.Overrides = append(r.Overrides, o.String())
	}
}

// SetModData applies what the mods' data files declare, each kind of
// mod.DataKinds in its order, after SetMods and before any game is opened.
// Every refusal names the mod, the file and the line. On a refusal the
// report holds what the kinds applied before it reported.
func (f *FrontEnd) SetModData(d mod.Data) (r ModDataReport, err error) {
	defer func() { r.Warnings = r.warnings.Lines() }()
	for _, k := range mod.DataKinds() {
		kind, ok := modDataAppliers[k.Name]
		if !ok {
			return r, fmt.Errorf("the game has no apply step for the mods' %s", k.Name)
		}
		if err := kind.apply(f, d, &r); err != nil {
			return r, err
		}
	}
	if f.Table != nil {
		r.numbers.itemsOf(f.Table)
	}
	// The missions apply before the structures; the map rules read the
	// mod's structure rows and run once those are applied.
	mapWarnings, err := f.modMapWarnings(r.modMissions)
	if err != nil {
		return r, err
	}
	r.warnings = append(append(append(r.missionWarnings, mapWarnings...), r.metWarnings...), r.bodyWarnings...)
	r.warnings = append(r.warnings, endlessTalks(r.modMissions, d.Towns.Dialogues)...)
	r.warnings = append(r.warnings, longAnimations(d)...)
	r.warnings = append(r.warnings, unevenAnimations(f.Archives, d)...)
	if f.modCampaign() {
		id, file, _ := modSource(f.Archives, ScenarioRegistry)
		r.warnings = append(r.warnings, f.Campaign.Value().movedSideWarnings(mod.Source{Mod: id, File: file})...)
	}
	return r, nil
}
