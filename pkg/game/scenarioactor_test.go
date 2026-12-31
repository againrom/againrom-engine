package game

import (
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/sim"
)

// Census row "scenario fixture": an authored unit states its cell, owner,
// group, the two health values, damage, sight, the auto-hit mark, the mana
// pair, Mind, book, autocast and turn budget; every other definition field is
// zero. A field the constructor dropped reads back zero here.
func TestScenarioFixtureActorCarriesItsCensusFields(t *testing.T) {
	spec := HeadlessWorldSpec{Width: 12, Height: 12, Units: []HeadlessUnitSpec{{
		Ref: "p0", X: 3, Y: 4, Owner: 5, Group: 6, HP: 70, MaxHP: 90, Damage: 8, ScanRange: 7, AlwaysHits: true,
		Mana: 11, MaxMana: 13, Mind: 17, KnownSpells: []uint32{2, 4}, Autocast: sim.AutoSpellsOf(4), RotationSpeed: 19,
	}}}
	w, err := spec.Build()
	if err != nil {
		t.Fatal(err)
	}
	got, _ := w.World.Entity(0)
	want := sim.ActorDefinition{HP: 70, MaxHP: 90, DamageBase: 8, ScanRange: 7, AlwaysHits: true,
		Mana: 11, MaxMana: 13, Mind: 17, KnownSpells: 1<<2 | 1<<4, AutoSpells: sim.AutoSpellsOf(4), RotationSpeed: 19,
		Reach: 1}
	at := sim.ActorPlacement{X: 3, Y: 4, Owner: 5, Group: 6}
	g := reflect.ValueOf(got)
	for _, in := range []reflect.Value{reflect.ValueOf(want), reflect.ValueOf(at)} {
		for i := 0; i < in.NumField(); i++ {
			name := in.Type().Field(i).Name
			if f := g.FieldByName(name); !reflect.DeepEqual(f.Interface(), in.Field(i).Interface()) {
				t.Errorf("%s = %+v, want %+v", name, f.Interface(), in.Field(i).Interface())
			}
		}
	}
}

// A scenario's mission starts with the companions the second campaign has
// joined by then: 22 from stage 30 on, 23 after mission 40. The first game's
// party is the hero alone on every map.
func TestScenarioPartyHoldsTheCompanionsJoinedByItsMission(t *testing.T) {
	defs := &Definitions{Table: identityTable()}
	for mission, want := range map[int][]int{21: {21}, 30: {21, 22}, 40: {21, 22}, 50: {21, 22, 23}, 110: {21, 22, 23}} {
		if got := carriedIdentities(MissionPartyAt(defs, false, mission), defs.Table); !slices.Equal(got, want) {
			t.Errorf("mission %d starts with identities %v, want %v", mission, got, want)
		}
	}
	// With no mod the campaign's own comings stand as its edition lists them.
	if got := newTownInstall(defs.Table, defs.Bodies, Campaign{}, nil).joins(); !slices.Equal(got, defs.Table.Edition.JoinRows()) {
		t.Errorf("the companion catalog without a mod is %+v", got)
	}
	defs.Table.Edition = nil
	if n := len(MissionPartyAt(defs, false, 50)); n != 1 {
		t.Errorf("the first game's mission 50 starts with %d members, want the hero alone", n)
	}
}
