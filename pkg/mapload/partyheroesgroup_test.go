package mapload_test

import (
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
)

// The party value rides the group slot as data: a binding that resolved a
// party carries it, one that did not (a map whose player capacity exceeds one,
// no party) carries no group, as an unresolved hero-band value carries no unit.
// A Player's group value is carried with no party: it names a player, not the
// party, and its range stays clear of authored groups and of Main Heroes.
func TestPlayerGroupValueIsCarriedWithoutAParty(t *testing.T) {
	if scriptprofile.PlayerGroupValue(1) != 0xffffff01 || scriptprofile.PlayerGroupValue(69) != 0xffffff45 {
		t.Fatalf("the range is %#x..%#x", scriptprofile.PlayerGroupValue(1), scriptprofile.PlayerGroupValue(69))
	}
	for _, v := range []uint32{0, 7, 9999, scriptprofile.PlayerGroupBase, scriptprofile.PlayerGroupValue(70), scriptprofile.PartyHeroesGroup} {
		if _, ok := scriptprofile.Second.PlayerGroupOf(v); ok {
			t.Errorf("%#x reads as a player's group", v)
		}
	}
	src := alm.Script{Conditions: []alm.ScriptNode{node("count", 1, 1, par(2, scriptprofile.PlayerGroupValue(2)))}}
	for name, build := range map[string]func(alm.Script, mapload.ScriptRefs) (*sim.Script, mapload.ScriptReport, error){
		"first game":  mapload.FirstGameScript.CompileFrom,
		"second game": mapload.SecondGameScript.CompileFrom,
	} {
		s, _, err := build(src, mapload.ScriptRefs{})
		if err != nil {
			t.Fatal(name, err)
		}
		if c := s.Checks(); len(c) != 1 || !c[0].HasGroup || c[0].Group != 0xffffff02 {
			t.Errorf("%s: the check reads %+v", name, c)
		}
	}
}

func TestPartyHeroesGroupCompilesOnlyWhereTheBindingResolvedAParty(t *testing.T) {
	if scriptprofile.PartyHeroesGroup != 4294967294 {
		t.Fatalf("the party group value is %d, the value the story and the sim tests state is 4294967294", scriptprofile.PartyHeroesGroup)
	}
	src := alm.Script{Conditions: []alm.ScriptNode{
		node("count", 1, 1, par(2, scriptprofile.PartyHeroesGroup)),
		node("count other", 1, 2, par(2, 7)),
	}}
	for name, build := range map[string]func(alm.Script, mapload.ScriptRefs) (*sim.Script, mapload.ScriptReport, error){
		"first game":  mapload.FirstGameScript.CompileFrom,
		"second game": mapload.SecondGameScript.CompileFrom,
	} {
		t.Run(name, func(t *testing.T) {
			s, _, err := build(src, mapload.ScriptRefs{PartyHeroes: true})
			if err != nil {
				t.Fatal(err)
			}
			c := s.Checks()
			if len(c) != 2 || !c[0].HasGroup || c[0].Group != scriptprofile.PartyHeroesGroup || !c[1].HasGroup || c[1].Group != 7 {
				t.Fatalf("with a party the checks read %+v", c)
			}
			s, _, err = build(src, mapload.ScriptRefs{})
			if err != nil {
				t.Fatal(err)
			}
			c = s.Checks()
			if c[0].HasGroup || !c[1].HasGroup || c[1].Group != 7 {
				t.Fatalf("without a party the checks read %+v", c)
			}
		})
	}
}
