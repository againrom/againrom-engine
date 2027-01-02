package game

import (
	"fmt"
	"slices"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// The second game's mission 72, the installed map: a hero who walks from the
// start to within reach of the tower at (22,111) receives its spell 10. The map
// holds 27 towers' records, which the world holds as 27 casters.
func TestReleaseSecondMissionTowersCastAtTheParty(t *testing.T) {
	f := secondGameFront(t)
	defs, err := LoadDefinitionsOf(f.Archives.Containers, f.Archives.Base.Profile)
	if err != nil {
		t.Fatal(err)
	}
	party := MissionPartyAs(false, defs.StartWeapon, defs.Bodies, defs.Table)
	ms, err := StartMission(f.Archives.Containers, 72, defs.Table, mapload.DifficultyNormal, party)
	if err != nil {
		t.Fatal(err)
	}
	w := ms.World
	if got := len(w.BuildingCasters()); got != 27 {
		t.Fatalf("mission 72 holds %d casters, want 27", got)
	}
	hero := ms.Start.IDs[0]
	sim.Step(w, []sim.Command{sim.MoveTo(hero, sim.CellPoint{X: 23, Y: 109})})
	for range 400 {
		sim.Step(w, nil)
		for _, c := range w.ScriptCasts() {
			if c.FromX == 22 && c.FromY == 111 && c.Spell == 10 && c.Target == hero {
				return
			}
		}
	}
	t.Fatal("the tower at (22,111) did not cast at the hero within 400 ticks")
}

// towerCasts are the casts of mw's structures in n ticks; the party stays alive.
func towerCasts(t *testing.T, mw *mapWorld, n int) (out []string) {
	t.Helper()
	w := mw.world
	for range n {
		for _, id := range mw.mission.ids {
			if err := w.HeadlessHeal(id); err != nil {
				t.Fatal(err)
			}
		}
		sim.Step(w, nil)
		for _, c := range w.ScriptCasts() {
			if slices.ContainsFunc(w.BuildingCasters(), func(b sim.BuildingCaster) bool {
				return int32(b.X) == c.FromX && int32(b.Y) == c.FromY && uint16(b.Spell) == c.Spell
			}) {
				out = append(out, fmt.Sprintf("tick %d (%d,%d) spell %d power %d at %d", w.Tick(), c.FromX, c.FromY, c.Spell, c.Power, c.Target))
			}
		}
	}
	return out
}

// The first game's mission 140, the installed map: the towers that cast Fire
// Ball at the hero before a SAVE make the same casts on the same ticks after its
// LOAD, and a tower that fell before the SAVE makes none (DIV-8078).
func TestReleaseCastingTowersGoOnAfterLOAD(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := openCampaignMission(t, 140)
	w, hero := f.live.world, f.live.mission.ids[0]
	all := w.BuildingCasters()
	if len(all) != 13 {
		t.Fatalf("mission 140 holds %d casters, want 13", len(all))
	}
	if err := w.HeadlessPlace(hero, 156, 136); err != nil {
		t.Fatal(err)
	}
	if got := towerCasts(t, f.live, 32); len(got) == 0 {
		t.Fatal("no tower casts at a hero beside it before the SAVE")
	}
	standing := slices.DeleteFunc(all, func(b sim.BuildingCaster) bool { return b.X == 161 && b.Y == 128 })
	w.DeclareBuildingCasters(standing)
	raw := skillExport(t, f, true, "towers")
	if ext := saveExtOf(raw); ext != ".sav" {
		t.Fatalf("the casters make the save a %s", ext)
	}
	cold, _ := coldMission(t, raw)
	if got := cold.live.world.BuildingCasters(); !slices.Equal(got, standing) {
		t.Fatalf("casters after the LOAD %+v, want %+v", got, standing)
	}
	want, got := towerCasts(t, f.live, 64), towerCasts(t, cold.live, 64)
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Fatalf("casts after the LOAD %q, without it %q", got, want)
	}
}
