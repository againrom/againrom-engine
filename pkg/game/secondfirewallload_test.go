package game

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"againrom/pkg/sim"
)

// secondFireWallContent makes spell row 3 a wall of fire, two damage a pulse.
func secondFireWallContent() secondMissionContent {
	p := make([]int32, 19)
	p[1], p[2], p[4], p[5], p[6], p[7], p[8], p[9], p[11], p[16], p[17], p[18] = 1, 1, 2, 1, 20, 16, 4, 2, 10, 2, 2, 1
	return secondMissionContent{spells: map[int]dbEntry{3: {name: "wall_of_fire", params: p}}}
}

// A fire wall goes on after SAVE and LOAD, by the whole file and then by its
// records and leaves alone, as in the run without one:
// the same cells, countdown, costs and health on every tick to its end.
func TestSecondMissionFireWallGoesOnAfterLoad(t *testing.T) {
	hero := secondMissionFixtureHero()
	hero.spells, hero.bookSlots = []uint8{3}, 30
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), secondMissionFile(hero, secondMissionWholeStore(8, 1, 6)), 0o600); err != nil {
		t.Fatal(err)
	}
	live, _ := secondMissionLoadOf(t, secondFireWallContent(), dir, "game0001.sav")
	if err := os.Remove(filepath.Join(dir, "game0001.sav")); err != nil {
		t.Fatal(err)
	}
	caster := secondMissionActor(t, live.live.world)
	live.live.pending = append(live.live.pending, sim.CastAt(caster.ID, 3, sim.CellPoint{X: caster.X, Y: caster.Y}))
	for tick := 0; len(live.live.world.CellEffects()) == 0; tick++ {
		if tick == 256 {
			t.Fatal("the cast laid no wall")
		}
		live.live.tick()
	}
	reload := func(f *FrontEnd, bare bool) *FrontEnd {
		t.Helper()
		save, _, _ := f.SaveSeams(SaveStore{Dir: dir}, OriginalStore{}, nil)
		if _, err := save(true); err != nil {
			t.Fatal(err)
		}
		entries, err := secondSaveFiles(dir)
		if err != nil || len(entries) != 1 {
			t.Fatalf("the SAVE wrote %d files, %v", len(entries), err)
		}
		if path := filepath.Join(dir, entries[0].Name); bare {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, withoutEngineLeaf(t, raw), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		cold, _ := secondMissionLoadOf(t, secondFireWallContent(), dir, entries[0].Name)
		if err := os.Remove(filepath.Join(dir, entries[0].Name)); err != nil {
			t.Fatal(err)
		}
		return cold
	}
	for range 5 {
		live.live.tick()
	}
	cells := live.live.world.CellEffects()[0].Cells
	if len(cells) == 0 {
		t.Fatal("the wall holds no cell")
	}
	start := secondMissionActor(t, live.live.world).HP
	cold := reload(live, false)
	for tick := 0; ; tick++ {
		got, want := cold.live.world, live.live.world
		if !reflect.DeepEqual(got.CellEffects(), want.CellEffects()) {
			t.Fatalf("tick %d: the loaded walls %+v, the live %+v", tick, got.CellEffects(), want.CellEffects())
		}
		if g, l := secondMissionActor(t, got).HP, secondMissionActor(t, want).HP; g != l {
			t.Fatalf("tick %d: health %d after the LOAD, %d without it", tick, g, l)
		}
		for _, c := range cells {
			if g, l := got.RouteCost(c[0], c[1]), want.RouteCost(c[0], c[1]); g != l {
				t.Fatalf("tick %d: cell %v costs %d after the LOAD, %d without it", tick, c, g, l)
			}
		}
		if len(want.CellEffects()) == 0 {
			break
		}
		if tick == 400 {
			t.Fatal("the wall never ends")
		}
		if tick == 30 {
			cold = reload(cold, true)
		}
		cold.live.tick()
		live.live.tick()
	}
	if end := secondMissionActor(t, live.live.world).HP; end >= start {
		t.Fatalf("the wall struck nobody: health %d, then %d", start, end)
	}
}
