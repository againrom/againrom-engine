package mapload

import (
	"fmt"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/namefold"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// bindUnitNames gives the scripts of w the units of t as difficulty diff makes
// them.
func (t *Table) bindUnitNames(w *sim.World, diff Difficulty) {
	if t != nil {
		w.SetScriptWords(&scriptWords{table: t, diff: diff})
	}
}

// UnitRow is the row a script's name of a unit means, a creature before a
// person: a row name, or a type with its tier, 1 when none is given. Case does
// not matter. A name that makes a hero names no unit.
func UnitRow(t *Table, name rules.UnitName) (string, error) {
	row, _, err := unitRow(t, name)
	return row, err
}

// CreatureRow is the Units row a script's name of a creature means; a person is
// none.
func CreatureRow(t *Table, name rules.UnitName) (int, error) {
	_, row, err := unitRow(t, name)
	if err == nil && row == 0 {
		err = fmt.Errorf("%q is a person and no creature", name.Name)
	}
	return row, err
}

// unitRow is UnitRow with the row number, 0 for a person.
func unitRow(t *Table, name rules.UnitName) (string, int, error) {
	unknown := fmt.Errorf("no unit is called %q", name.Name)
	if t == nil || name.Name == "" || len(name.Name) > 4096 {
		return "", 0, unknown
	}
	word := foldUnitName(name.Name)
	kind, at, typed := "", 0, false
	if t.Units != nil {
		for row := 1; row < t.Units.Len(); row++ {
			if !name.Tiered && foldUnitName(t.Units.EntryName(row)) == word && makesUnit(t, row) {
				return t.Units.EntryName(row), row, nil
			}
		}
		for row := 1; row < t.Units.Len(); row++ {
			_, typ, tier := unitFamily(t, row)
			if foldUnitName(typ) != word && foldUnitName(t.Units.EntryName(row)) != word || !makesUnit(t, row) {
				continue
			}
			typed = true
			if tier == name.Tier || !name.Tiered && tier == 1 {
				kind, at = t.Units.EntryName(row), row
				break
			}
		}
	}
	if kind != "" {
		return kind, at, nil
	}
	if !typed && t.Humans != nil {
		for row := 1; row < t.Humans.Len(); row++ {
			person := t.Humans.EntryName(row)
			if _, hero := HeroPersonOf(person, t); hero || foldUnitName(person) != word {
				continue
			}
			if typed = true; !name.Tiered || name.Tier == 0 {
				return person, 0, nil
			}
		}
	}
	switch {
	case !typed:
		return "", 0, unknown
	case !name.Tiered:
		return "", 0, fmt.Errorf("the unit %q needs a tier", name.Name)
	}
	return "", 0, fmt.Errorf("the unit %q has no tier %d", name.Name, name.Tier)
}

func foldUnitName(name string) string {
	return strings.ReplaceAll(namefold.Archive(strings.TrimSpace(name)), " ", "_")
}

// makesUnit reports a Units row a unit is built from: a base row the others
// copy has no class.
func makesUnit(t *Table, row int) bool {
	name := t.Units.EntryName(row)
	if name == "" {
		return false
	}
	d, err := data.NewUnitDef(name, t.Units.EntryParams(row))
	return err == nil && d.TypeID != 0
}

// Creature keeps each unit it built: a script may ask for the same one often.
func (s *scriptWords) Creature(name rules.UnitName) (sim.SpellCreature, error) {
	if held, ok := s.asked.Load(name); ok {
		return held.(sim.SpellCreature), nil
	}
	row, at, err := unitRow(s.table, name)
	if err != nil {
		return sim.SpellCreature{}, err
	}
	// A mod's row is built by number: names may repeat.
	var key any = row
	_, modded := s.table.Mods.Creatures[at]
	if modded {
		key = at
	}
	if held, ok := s.creatures.Load(key); ok {
		s.asked.Store(name, held)
		return held.(sim.SpellCreature), nil
	}
	var c sim.SpellCreature
	if modded {
		c, err = CreatureOfRow(at, s.table, s.diff)
	} else {
		c, err = CheatCreature(row, false, s.table, s.diff)
	}
	if err != nil {
		return sim.SpellCreature{}, fmt.Errorf("the unit %q cannot be made: %w", name.Name, err)
	}
	s.creatures.Store(key, c)
	s.asked.Store(name, c)
	return c, nil
}

func (s *scriptWords) StructureSight(kind uint16) uint8 {
	return StructureScanRange(s.table, byte(kind))
}
