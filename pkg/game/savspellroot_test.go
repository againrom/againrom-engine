package game

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// secondLastingCloud is a cloud that outlives the test.
func secondLastingCloud() secondSavedFlight {
	var damage [24]byte
	damage[19], damage[21] = 1, 1
	return secondSavedFlight{lasting: true, spell: 3, remaining: 400, damage: damage}
}

// secondSpellRootFile is a mission file whose world holds two lasting clouds
// and no transport: loaded, they stay bound to the World as area drivers.
func secondSpellRootFile() []byte {
	shot := sim.SavedProjectile{ID: 16, X: 6272, Y: 10624, Picture: 40, Dir: 4, Phase: 1, LastAction: 1, Action: 1,
		ActionDir: 4, ActionTarget: 1, ActionX: 6272, ActionY: 10624, ActionPhase: 3}
	return labelledContainer(sav.SecondGame.Magic, "mission",
		secondSavedPartyOf(10, 44, []secondOriginalHero{secondSpellRootHero()}, true, 0, nil, secondLastingCloud(), secondLastingCloud()),
		append(secondMissionWholeStore(8, 1, 6, shot), secondSavedTail(0, [2]uint32{10, placeMission})...))
}

func secondSpellRootHero() secondOriginalHero {
	hero := secondMissionFixtureHero()
	hero.spells, hero.bookSlots = []uint8{2}, 30
	return hero
}

func secondSpellRootContent() secondMissionContent {
	p := make([]int32, 19)
	p[1], p[2], p[4], p[5], p[6], p[7], p[8], p[9], p[16], p[17], p[18] = 5, 1, 1, 2, 20, 16, 3, 1, 5, 5, 1
	reg := synth.ProjectilesReg(1, []synth.RegNode{{Name: "ID", Kind: 2, Int: 40}, {Name: "Phases", Kind: 2, Int: 8}})
	path := strings.TrimPrefix(ProjectileRegistry, graphicsPrefix)
	return secondMissionContent{spells: map[int]dbEntry{2: {name: "fireball", params: p}}, graphics: []synth.File{{Path: path, Data: reg}}}
}

// A mission that saves with a spell in flight, loaded and run beside clouds
// the original file held, saves again after its own LOAD: the loaded
// delivery is the World's, so its ordinary records leave the retained
// document, and the clouds the original file held stay the only roots.
func TestSecondMissionSavesAgainAfterALoadHoldingACastInFlight(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), secondSpellRootFile(), 0o600); err != nil {
		t.Fatal(err)
	}
	f, _ := secondMissionLoadOf(t, secondSpellRootContent(), dir, "game0001.sav")
	w := f.live.world
	if len(w.SavedSpellEffects()) != 2 || w.SavedSpellGraph() != nil || w.SavedWorldEffectDrivers() == nil {
		t.Fatalf("the LOAD holds %d clouds, graph %v: want two bound to area drivers", len(w.SavedSpellEffects()), w.SavedSpellGraph() != nil)
	}
	caster := secondMissionActor(t, w)
	f.live.pending = append(f.live.pending, sim.CastAt(caster.ID, 2, sim.CellPoint{X: 14, Y: 21}))
	for range 40 {
		f.live.tick()
		if len(f.live.world.NativeSpellDeliverySaveStates()) != 0 {
			break
		}
	}
	if len(f.live.world.NativeSpellDeliverySaveStates()) != 1 {
		t.Fatal("the cast never left the caster")
	}
	// The file the World was loaded from is not a row of the LOAD list.
	if err := os.Remove(filepath.Join(dir, "game0001.sav")); err != nil {
		t.Fatal(err)
	}
	save, _, _ := f.SaveSeams(SaveStore{Dir: dir}, OriginalStore{}, nil)
	cold := f
	for step := range 3 {
		if _, err := save(true); err != nil {
			t.Fatalf("SAVE %d: %v", step+1, err)
		}
		entries, err := secondSaveFiles(dir)
		if err != nil || len(entries) != 1 {
			t.Fatalf("SAVE %d wrote %d new files, %v", step+1, len(entries), err)
		}
		cold, _ = secondMissionLoadOf(t, secondSpellRootContent(), dir, entries[0].Name)
		if err := os.Remove(filepath.Join(dir, entries[0].Name)); err != nil {
			t.Fatal(err)
		}
		if got, want := cold.live.world.SavedSpellEffects(), w.SavedSpellEffects(); len(got) != len(want) || len(cold.live.world.NativeSpellDeliverySaveStates()) != 1 {
			t.Fatalf("LOAD %d holds %d clouds and %d deliveries, want %d and 1", step+1, len(got), len(cold.live.world.NativeSpellDeliverySaveStates()), len(want))
		}
		save, _, _ = cold.SaveSeams(SaveStore{Dir: dir}, OriginalStore{}, nil)
	}
	for range 4 {
		f.live.tick()
		cold.live.tick()
	}
	got, want := cold.live.world, f.live.world
	if !reflect.DeepEqual(got.NativeSpellDeliverySaveStates(), want.NativeSpellDeliverySaveStates()) || len(got.SavedSpellEffects()) != len(want.SavedSpellEffects()) ||
		secondMissionActor(t, got).HP != secondMissionActor(t, want).HP {
		t.Fatalf("the last LOAD runs to %d clouds, %d deliveries, the live World to %d and %d", len(got.SavedSpellEffects()), len(got.NativeSpellDeliverySaveStates()), len(want.SavedSpellEffects()), len(want.NativeSpellDeliverySaveStates()))
	}
}
