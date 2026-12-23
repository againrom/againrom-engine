package game

import (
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
}

// modDataApply applies one declared kind of the mods' data to the front end.
type modDataApply func(f *FrontEnd, d mod.Data, r *ModDataReport) error

// layeredStep is the apply step of a kind whose set answers the fields a later
// mod sets over an earlier one, which the report lists, refused or not.
func layeredStep(set func(f *FrontEnd, d mod.Data) ([]mod.Override, error)) modDataApply {
	return func(f *FrontEnd, d mod.Data, r *ModDataReport) error {
		overrides, err := set(f, d)
		r.override(overrides)
		return err
	}
}

// classStep is the apply step of a kind of class rows.
func classStep[R, C any](kind modClassKind[R, C]) modDataApply {
	return layeredStep(func(f *FrontEnd, d mod.Data) ([]mod.Override, error) { return setModClasses(f, d, kind) })
}

// noStep is the step of a kind that reaches no front end table of its own.
func noStep(*FrontEnd, mod.Data, *ModDataReport) error { return nil }

// modDataAppliers apply each kind of mod.DataKinds, by its name. Screens and
// settings reach no front end table: the window takes the screens
// (ui.App.SetModScreens) and the mods' run takes the settings.
var modDataAppliers = map[string]modDataApply{
	"items": layeredStep(func(f *FrontEnd, d mod.Data) ([]mod.Override, error) {
		if f.Table != nil {
			f.Table.Mods.Documents = d.Documents
		}
		return f.setModItems(d.Items)
	}),
	"characters": layeredStep(func(f *FrontEnd, d mod.Data) ([]mod.Override, error) { return f.setModCharacters(d.Characters) }),
	"screens":    noStep,
	"companions": layeredStep(func(f *FrontEnd, d mod.Data) ([]mod.Override, error) { return f.setModCompanions(d.Companions) }),
	"spells":     layeredStep(func(f *FrontEnd, d mod.Data) ([]mod.Override, error) { return f.setModSpells(d.Spells) }),
	// The body sheets and the weapon bodies apply together: a weapon body
	// may name a sheet a mod supplies.
	"body sheets": noStep,
	"weapon bodies": func(f *FrontEnd, d mod.Data, r *ModDataReport) error {
		overrides, warnings, err := f.setModBodies(d.Bodies)
		r.override(overrides)
		r.bodyWarnings = append(r.bodyWarnings, warnings...)
		return err
	},
	"globals": func(f *FrontEnd, d mod.Data, _ *ModDataReport) error {
		if f.Table != nil {
			f.Table.Mods.Globals = d.Globals
		}
		return nil
	},
	// The registers' folders are items: the items above seat the registers
	// on the table and build the folders.
	"documents": noStep,
	"missions": func(f *FrontEnd, d mod.Data, r *ModDataReport) error {
		answers, err := f.setModMissions(d.Missions, d.Towns.HandedOut())
		r.override(answers.overrides)
		if err != nil {
			return err
		}
		r.missionWarnings, r.metWarnings, r.modMissions = answers.listing, answers.companions, answers.merged
		r.Applied = append(r.Applied, tableMissions(f.Table).Replacements()...)
		return nil
	},
	"towns": func(f *FrontEnd, d mod.Data, r *ModDataReport) error {
		overrides, err := f.SetModTowns(d.Towns)
		r.Overrides = append(r.Overrides, overrides...)
		return err
	},
	"speakers": layeredStep(func(f *FrontEnd, d mod.Data) ([]mod.Override, error) {
		overrides, err := f.setModSpeakers(d.Speakers)
		if err != nil {
			return overrides, err
		}
		var catalog *data.NPCCatalog
		if f.Table != nil {
			catalog = f.Table.NPCCatalog
		}
		return overrides, checkRowSpeakers(d.Towns, catalog)
	}),
	"structures": classStep(structureClassKind),
	"dolls":      func(f *FrontEnd, d mod.Data, _ *ModDataReport) error { return f.setModDolls(d.Dolls) },
	"objects":    classStep(objectClassKind),
	"creatures":  classStep(creatureClassKind),
	"terrain":    func(f *FrontEnd, d mod.Data, _ *ModDataReport) error { return f.setModTerrain(d.Terrain) },
	"settings":   noStep,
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
func (f *FrontEnd) SetModData(d mod.Data) (ModDataReport, error) {
	var r ModDataReport
	for _, k := range mod.DataKinds() {
		apply, ok := modDataAppliers[k.Name]
		if !ok {
			return r, fmt.Errorf("the game has no apply step for the mods' %s", k.Name)
		}
		if err := apply(f, d, &r); err != nil {
			return r, err
		}
	}
	// The missions apply before the structures; the map rules read the
	// mod's structure rows and run once those are applied.
	mapWarnings, err := f.modMapWarnings(r.modMissions)
	if err != nil {
		return r, err
	}
	r.warnings = append(append(append(r.missionWarnings, mapWarnings...), r.metWarnings...), r.bodyWarnings...)
	if f.modCampaign() {
		id, file, _ := modSource(f.Archives, ScenarioRegistry)
		r.warnings = append(r.warnings, f.Campaign.Value().movedSideWarnings(mod.Source{Mod: id, File: file})...)
	}
	r.Warnings = r.warnings.Lines()
	return r, nil
}
