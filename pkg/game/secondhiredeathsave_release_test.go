package game

import (
	"slices"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// TestReleaseSecondDeadUnitHireSavesAndLoads kills a marching second-game
// campaign unit hire until his body leaves the world, then SAVEs and LOADs the
// mission. The hire stays in the party as a fallen hire, and an older SAV that
// wrote his record as Human loads as a Unit. A hire a script takes off the map
// leaves no body and is fallen the same way.
func TestReleaseSecondDeadUnitHireSavesAndLoads(t *testing.T) {
	t.Run("killed", func(t *testing.T) { releaseLostUnitHire(t, false) })
	t.Run("removed by a script", func(t *testing.T) { releaseLostUnitHire(t, true) })
}

func releaseLostUnitHire(t *testing.T, removed bool) {
	t.Helper()
	f := secondGameFront(t)
	f.Options = OptionsStore{}
	app := f.App("second dead unit hire")
	app.Layout(1024, 768)
	c := newSecondCampaign()
	c.bank[769] = 1
	c.bank[768] = 10
	c.bank[511+3] = 1
	c.bank[531+3] = 1
	c.available = append(c.available, partyPlace{kind: placeMission, id: 42})
	if f.Town == nil {
		f.Town = NewTown(Campaign{})
	}
	f.Town.second = c
	f.Carried = MissionParty(f.StartWeapon.Value(), f.Bodies, f.Table)
	screen := f.TownScreen().(*townScreen)
	app.SetTown(screen)
	screen.leaveTown()
	if err := app.OpenMission(f.MissionOpener(42)); err != nil || f.live == nil {
		t.Fatalf("mission 42: %v %s", err, app.HeadlessMessage())
	}

	var (
		hireID sim.EntityID
		m      mapload.PartyMember
		at     = -1
	)
	for _, e := range f.live.world.Entities() {
		member := f.live.missionPartyMember(e.ID)
		if member == nil || member.ID != "hire:3" {
			continue
		}
		if !member.UnitMember() {
			t.Fatal("hire:3 is not a unit member")
		}
		hireID, m = e.ID, *member
		at = slices.Index(f.live.mission.ids, e.ID)
		break
	}
	if at < 0 {
		t.Fatal("mission 42 has no hire:3 actor")
	}
	var hero mapload.PartyMember
	for _, p := range f.live.mission.party {
		if p.StartingHero {
			hero = p
			break
		}
	}
	if !hero.StartingHero {
		t.Fatal("mission 42 has no starting hero")
	}

	ruled := f.live.world.Rules()
	if removed {
		f.live.world.SetRules(ruled.WithDecision(rules.MissionSecond, rules.Decision{Calls: 1, Decide: func(e rules.Event, _ bool) int64 {
			if refused, err := e.Act.RemoveUnit(rules.Target{Recipient: rules.Recipient{ID: uint32(hireID)}}); refused != "" || err != nil {
				t.Fatal("the hire is refused", refused, err)
			}
			return 0
		}}))
	} else if err := f.live.world.HeadlessKill(hireID); err != nil {
		t.Fatal(err)
	}
	for step := 0; ; step++ {
		if _, present := f.live.world.Entity(hireID); !present {
			break
		}
		if step >= 200000 {
			t.Fatal("hire:3 body did not leave the world")
		}
		sim.Step(f.live.world, nil)
	}
	f.live.world.SetRules(ruled)

	s, label, err := f.Snapshot(true)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(s, label)
	if err != nil {
		t.Fatal(err)
	}

	cold := secondGameFront(t)
	cold.Options = OptionsStore{}
	open, town, err := cold.RestoreOriginal(raw)
	if err != nil || town {
		t.Fatalf("LOAD town=%t: %v", town, err)
	}
	if err := cold.App("second dead unit hire LOAD").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	if at >= len(cold.live.mission.party) || at >= len(cold.live.mission.ids) {
		t.Fatalf("LOAD party lost index %d: party=%d ids=%d", at, len(cold.live.mission.party), len(cold.live.mission.ids))
	}
	if got := cold.live.mission.party[at]; got.ID != "hire:3" || !got.UnitMember() {
		t.Fatalf("LOAD party[%d] = %q unit=%t, want hire:3 unit", at, got.ID, got.UnitMember())
	}
	if cold.live.mission.ids[at] != hireID {
		t.Fatalf("LOAD id[%d] = %d, want %d", at, cold.live.mission.ids[at], hireID)
	}
	if _, present := cold.live.world.Entity(hireID); present {
		t.Fatalf("LOAD kept dead hire actor %d", hireID)
	}
	if men := bankHires.count(cold.live.mission.party, cold.live.mission.ids, cold.live.world); men[3].fallen != 1 {
		t.Fatalf("LOAD counts hires %v, want hire 3 fallen", men)
	}

	rec, err := captureCurrentPartyTemplate(hireID, m, hero, f.Table)
	if err != nil {
		t.Fatal(err)
	}
	state, err := rec.templateState(f.Table)
	if err != nil {
		t.Fatal(err)
	}
	rec.ordinary.Character.Class = "Human"
	out, err := rec.restoreFromState(state, f.Table)
	if err != nil {
		t.Fatalf("old Human record: %v", err)
	}
	if !out.UnitMember() || out.DefinitionRow != m.DefinitionRow {
		t.Fatalf("old Human record restored unit=%t row=%d, want true and %d", out.UnitMember(), out.DefinitionRow, m.DefinitionRow)
	}
}
