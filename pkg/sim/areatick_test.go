package sim

import (
	"reflect"
	"testing"
)

func TestLoadedCloudCutAtAnyAgeTicksAsLive(t *testing.T) {
	rule := SpellRule{ID: 7, Area: true, Distribution: distributionDiamond, Radius: 2, AreaDuration: 3,
		DamageMin: 3, DamageMax: 9, Damaging: true, TargetsUnit: true}
	for _, age := range []int{0, 1, 15, 16, 17, 40} {
		live := hlWorld(t, 5, Relations{}, []SpellRule{rule}, spEnt(1, 8, 8), spEnt(2, 9, 8))
		if !live.landArea(rule, 0, 0, false, 8, 6, 8, 8, nil) {
			t.Fatal("landing refused")
		}
		for range age {
			live.stepWorldSpellEffects(nil)
		}
		if len(live.effects) != 1 {
			t.Fatal("cloud ended before the cut", age)
		}
		twin := savedTwin(t, live)
		saved := twin.savedSpellGraph.Nodes[0].Value.AE48
		for tick := 0; tick < 200; tick++ {
			if got := twin.savedSpellGraph.Nodes[0].Value.AE4C; got != live.effects[0].Remaining {
				t.Fatalf("age %d tick %d: counter %d != %d", age, tick, got, live.effects[0].Remaining)
			}
			if got := twin.savedSpellGraph.Nodes[0].Value.AE48; got[0] != 1 || got[1] != saved[1] || got[2] != saved[2] || got[3] != saved[3] {
				t.Fatalf("age %d tick %d: saved bytes moved: %v", age, tick, got)
			}
			live.stepWorldSpellEffects(nil)
			twin.stepWorldSpellEffects(nil)
			if !reflect.DeepEqual(live.Entities(), twin.Entities()) || live.RandomState() != twin.RandomState() {
				t.Fatalf("age %d tick %d: hits differ", age, tick)
			}
			ended := len(live.effects) == 0
			if ended != (twin.savedWorldEffects.Areas[0].Root < 0) {
				t.Fatalf("age %d tick %d: ends differ", age, tick)
			}
			if ended {
				break
			}
			if tick == 199 {
				t.Fatal("cloud never ended", age)
			}
		}
	}
}
