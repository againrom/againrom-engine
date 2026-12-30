package game

import (
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
)

// A trigger whose condition is "the main hero is a mage" sets variable 120
// for a mage's party and leaves it 0 for a fighter's, and for a party with no
// starting hero.
func TestHeroClassConditionHoldsForTheStartingHerosClass(t *testing.T) {
	conditions := []scriptNode{
		{label: "Mage", opcode: scriptprofile.HeroClassOp, id: 1, values: []uint32{1}, tags: []uint32{1}},
		{label: "One", opcode: 0x10002, id: 2, values: []uint32{1}, tags: []uint32{1}},
	}
	actions := []scriptNode{
		{label: "Drop location", opcode: dropActionOpcode, id: 99, values: []uint32{16, 16}, tags: []uint32{5, 6}},
		{label: "Set120", opcode: 3, id: 1, values: []uint32{120, 1}, tags: []uint32{1, 1}},
	}
	triggers := []alm.ScriptTrigger{{Name: "Mage", Once: 1, Group: []uint32{0}, Left: []uint32{1}, Right: []uint32{2}, Cmp: []uint32{0}, Acts: []uint32{1}}}
	m, err := alm.AppendScriptRecord(synth.ALM(synth.ALMOptions{Width: 40, Height: 40, Units: extendedUnits, Type7Payload: scriptPayload(actions, conditions)}),
		alm.ScriptRecord{Variables: 150, Triggers: triggers})
	if err != nil {
		t.Fatal(err)
	}
	unmarked := heroParty(herokind.MaleMage)
	unmarked[0].StartingHero = false
	for _, c := range []struct {
		name  string
		party []mapload.PartyMember
		want  int32
	}{
		{"female mage", heroParty(herokind.FemaleMage), 1},
		{"male fighter", heroParty(herokind.MaleFighter), 0},
		{"no starting hero", unmarked, 0},
	} {
		f := extendedScriptFront(t, m)
		if err := f.App("hero class").OpenMission(f.MissionOpenerWith(10, c.party)); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		for range 40 {
			f.live.tick()
		}
		if got := f.live.world.ScriptRegister(120); got != c.want {
			t.Fatalf("%s: variable 120 is %d, want %d", c.name, got, c.want)
		}
	}
}

func TestStartingHeroSexInBothGames(t *testing.T) {
	checks := []sim.ScriptCheck{
		{Op: scriptprofile.HeroSexOp, Register: 0, Args: [10]int32{0}},
		{Op: scriptprofile.HeroSexOp, Register: 1, Args: [10]int32{1}},
		{Op: scriptprofile.HeroSexOp, Register: 2, Args: [10]int32{2}},
	}
	for _, dialect := range []sim.ScriptDialect{sim.ScriptROM1, sim.ScriptROM2} {
		script, err := sim.NewExtendedScript(dialect, 100, checks, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			hero sim.StartingHero
			want [3]int32
		}{
			{sim.StartingHero{Held: true, Kind: herokind.MaleFighter}, [3]int32{1, 0, 0}},
			{sim.StartingHero{Held: true, Kind: herokind.MaleMage}, [3]int32{1, 0, 0}},
			{sim.StartingHero{Held: true, Kind: herokind.FemaleFighter}, [3]int32{0, 1, 0}},
			{sim.StartingHero{Held: true, Kind: herokind.FemaleMage}, [3]int32{0, 1, 0}},
			{},
		} {
			w, err := sim.NewScriptedWorld(7, sim.Bounds{Width: 16, Height: 16}, sim.ModeCanonical, nil, nil, script)
			if err != nil {
				t.Fatal(err)
			}
			w.SetStartingHero(tc.hero)
			var tr sim.ScriptTrace
			for range 40 {
				tr = sim.StepTraced(w, nil)
				if len(tr.Checks) > 0 {
					break
				}
			}
			if len(tr.Checks) != len(checks) {
				t.Fatalf("%v: %d checks", dialect, len(tr.Checks))
			}
			for i, check := range tr.Checks {
				if !check.Wrote || check.Value != tc.want[i] {
					t.Errorf("%v hero %+v sex %d: %+v, want %d", dialect, tc.hero, i, check, tc.want[i])
				}
			}
		}
	}
}
