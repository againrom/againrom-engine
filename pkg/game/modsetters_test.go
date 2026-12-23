package game

import "againrom/pkg/mod"

// The steps of modDataAppliers one at a time, for a test of one kind's step
// alone.

func (f *FrontEnd) SetModItems(d mod.ItemData) error {
	_, err := f.setModItems(d)
	return err
}

func (f *FrontEnd) SetModCharacters(d mod.CharacterData) error {
	_, err := f.setModCharacters(d)
	return err
}

func (f *FrontEnd) SetModCompanions(d mod.CompanionData) error {
	_, err := f.setModCompanions(d)
	return err
}

func (f *FrontEnd) SetModSpells(d mod.SpellData) error {
	_, err := f.setModSpells(d)
	return err
}

func (f *FrontEnd) SetModBodies(d mod.BodyData) error {
	_, _, err := f.setModBodies(d)
	return err
}

// SetModMissions runs the map rules at once, as SetModData does after the
// structures.
func (f *FrontEnd) SetModMissions(d mod.MissionData) ([]string, error) {
	answers, err := f.setModMissions(d, nil)
	if err != nil {
		return nil, err
	}
	mapWarnings, err := f.modMapWarnings(answers.merged)
	if err != nil {
		return nil, err
	}
	return append(append(answers.listing, mapWarnings...), answers.companions...).Lines(), nil
}
