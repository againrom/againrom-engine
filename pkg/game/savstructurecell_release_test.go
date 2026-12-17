package game

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A second-game mission LOADed from the engine's own file and run on must SAVE
// again (a quick save after a quick load) and load back with its structures.
func TestReleaseSecondMissionSaveLoadSaveStructures(t *testing.T) {
	if filepath.Base(os.Getenv("AGAINROM_ASSETS")) != "rom2-ru" {
		t.Skip("set AGAINROM_ASSETS to the Russian second game")
	}
	f, app, _ := secondIglezJoins(t)
	secondLaterChoose(t, app, "EXIT", "GATES")
	secondLaterEnter(t, f, app, 30)
	before := slices.Clone(f.live.world.Structures())
	raw := secondPageSave(t, f, app)
	for round := 0; round < 2; round++ {
		cold := secondGameFront(t)
		cold.Campaign, cold.Table = f.Campaign, f.Table
		open, town, err := cold.RestoreOriginal(raw)
		if err == nil && !town {
			err = cold.App("reload").OpenMission(open)
		}
		if err != nil || town {
			t.Fatal("LOAD", town, err)
		}
		want := slices.Clone(cold.live.world.Structures())
		if !slices.Equal(before, want) {
			t.Fatalf("round %d: the loaded structures differ from the saved ones", round)
		}
		for range 30 {
			cold.live.tick()
		}
		if !slices.Equal(want, cold.live.world.Structures()) {
			t.Fatal("the structures changed while the loaded mission ran")
		}
		before = slices.Clone(cold.live.world.Structures())
		raw = secondPageSave(t, cold, cold.App("reload"))
	}
}
