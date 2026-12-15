package sim

import (
	"reflect"
	"testing"
)

func TestBuildRulesSurviveADecodeAsOneValue(t *testing.T) {
	rules := BuildRules{
		HeroBodyRaise:       true,
		DeathSackCap:        1024,
		StraightCone:        StraightCone{2: {-1, -1, 0, 1, 2}},
		OutpostSpread:       true,
		InnEnchantOvershoot: true,
		Scan:                &Scanning{ScanShift: 3},
	}
	fresh := heroRaiseWorld(t, 0x21, -500, true)
	fresh.SetBuildRules(rules)
	form := mustMarshal(t, fresh)

	loaded := heroRaiseWorld(t, 0x21, -500, true)
	if err := loaded.UnmarshalBinary(form); err != nil {
		t.Fatal(err)
	}
	loaded.SetBuildRules(BuildRules{})
	loaded.CopyCarriedInputs(fresh)
	if got := loaded.BuildRules(); !reflect.DeepEqual(got, rules) {
		t.Fatalf("carried rules %+v, want %+v", got, rules)
	}
	if loaded.Hash() != fresh.Hash() {
		t.Fatal("the rules moved the hash")
	}
}
