package mapload

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

func TestSpellRuleOfScenarioRowShapes(t *testing.T) {
	for _, arm := range []string{"", "damage", "heal"} {
		for _, area := range []bool{false, true} {
			row := data.Spell{ManaCost: 7, School: 3, MaxRange: 9, DamageMin: 2, DamageMax: 5,
				TargetsUnit: true, Area: area}
			if area {
				row.AreaDuration = 4
			}
			want := sim.SpellRule{ID: 12, ManaCost: 7, School: 3, MaxRange: 9, DamageMin: 2, DamageMax: 5,
				TargetsUnit: true, Area: area, AreaDuration: row.AreaDuration}
			switch arm {
			case "damage":
				row.Damaging, want.Damaging = true, true
			case "heal":
				row.Restorative, want.Restorative = true, true
			}
			if got := SpellRuleOf(12, row); got != want {
				t.Fatalf("arm %q area %v: got %+v want %+v", arm, area, got, want)
			}
		}
	}
}
