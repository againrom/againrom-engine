package mapload_test

import (
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
)

// A row named Hero builds the person of the Man row its tail names, in the hero
// mode and with nothing worn; a table without that row keeps the row itself
// (UNIT-313).
func TestAHeroRowBuildsItsManRowWithoutEquipment(t *testing.T) {
	row := func(name string, typeID int32) defEntry {
		return defEntry{name: name, params: composedHumanRow(typeID, 1, 0), strings: []string{"Sword"}}
	}
	table := &mapload.Table{
		Units: defCollection{{}},
		Humans: defCollection{{}, row("Hero_Guard.2", 7), row("Hero_Man_Lord", 8), row("Hero_Lost", 9),
			row("Man_Guard", 3), row("Man_Lord", 3), row("Heir", 10)},
		Shapes: identityScale(), Materials: identityScale(), Weapons: swordAndBow(),
	}
	for _, tc := range []struct {
		class int16
		name  string
		hero  bool
	}{{7, "Man_Guard", true}, {8, "Man_Lord", true}, {9, "Hero_Lost", true}, {10, "Heir", false}} {
		u := alm.Unit{Owner: 1, X: 0x0c80, Y: 0x0c80, ClassID: tc.class}
		if r := mapload.Resolve(u, table); r.BuiltAsHero(u, table) != tc.hero {
			t.Errorf("class %d: hero mode is %v", tc.class, !tc.hero)
		}
		w, roster, err := mapload.FromALMRoster(&alm.Map{Width: 40, Height: 40, Units: []alm.Unit{u}}, table, mapload.DifficultyNormal)
		if err != nil {
			t.Fatal(err)
		}
		if roster[0].Name != tc.name {
			t.Errorf("class %d is built from %q, want %q", tc.class, roster[0].Name, tc.name)
		}
		worn, _ := w.EquippedItems(0)
		armed := false
		for _, item := range worn {
			armed = armed || !item.Empty()
		}
		if armed == tc.hero {
			t.Errorf("%s: armed is %v", tc.name, armed)
		}
	}
}
