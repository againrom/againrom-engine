package game

import "againrom/pkg/mod"

// One row of modDataAppliers at a time, for a test of one kind alone.
func (f *FrontEnd) setModKind(name string, d mod.Data) (r ModDataReport, err error) {
	err = modDataAppliers[name].apply(f, d, &r)
	return r, err
}

func (f *FrontEnd) SetModItems(d mod.ItemData) error {
	all := mod.Data{Items: d}
	if f.Table != nil {
		all.Documents = f.Table.Mods.Documents
	}
	_, err := f.setModKind("items", all)
	return err
}

func (f *FrontEnd) SetModCharacters(d mod.CharacterData) error {
	_, err := f.setModKind("characters", mod.Data{Characters: d})
	return err
}

func (f *FrontEnd) SetModCompanions(d mod.CompanionData) error {
	_, err := f.setModKind("companions", mod.Data{Companions: d})
	return err
}

func (f *FrontEnd) SetModSpells(d mod.SpellData) error {
	_, err := f.setModKind("spells", mod.Data{Spells: d})
	return err
}

func (f *FrontEnd) SetModBodies(d mod.BodyData) error {
	_, err := f.setModKind("weapon bodies", mod.Data{Bodies: d})
	return err
}

func (f *FrontEnd) SetModTowns(d mod.TownData) ([]string, error) {
	r, err := f.setModKind("towns", mod.Data{Towns: d})
	return r.Overrides, err
}

// SetModMissions runs the map rules at once, as SetModData does after the
// structures.
func (f *FrontEnd) SetModMissions(d mod.MissionData) ([]string, error) {
	r, err := f.setModKind("missions", mod.Data{Missions: d})
	if err != nil {
		return nil, err
	}
	mapWarnings, err := f.modMapWarnings(r.modMissions)
	if err != nil {
		return nil, err
	}
	return append(append(r.missionWarnings, mapWarnings...), r.metWarnings...).Lines(), nil
}
