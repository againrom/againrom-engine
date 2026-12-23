package game

import (
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/base"
)

// Every mission start of either game replaces the one restart save and leaves
// the player's numbered saves as they were.
func TestMissionStartAutosaveReplacesOneSlotInBothGames(t *testing.T) {
	for _, game := range []base.Game{base.GameROM1, base.GameROM2} {
		if filesOf(game).missionAutosaveLabel == nil {
			t.Fatalf("%s: no mission-start label", game)
		}
		dir := t.TempDir()
		own := filepath.Join(dir, "game0000.sav")
		if err := os.WriteFile(own, []byte("own"), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, raw := range []string{"first", "second"} {
			if err := writeRestartSlot(missionStartSlot, SaveStore{Dir: dir}, OriginalStore{Dir: t.TempDir()}, []byte(raw)); err != nil {
				t.Fatalf("%s: %v", game, err)
			}
			if got, err := os.ReadFile(filepath.Join(dir, "game9999.sav")); err != nil || string(got) != raw {
				t.Fatalf("%s: restart save %q, %v; want %q", game, got, err, raw)
			}
		}
		if got, err := os.ReadFile(own); err != nil || string(got) != "own" {
			t.Fatalf("%s: the player's save is %q, %v", game, got, err)
		}
		if files, _ := filepath.Glob(filepath.Join(dir, "*.sav")); len(files) != 2 {
			t.Fatalf("%s: saves %v, want the player's and the restart save", game, files)
		}
	}
}
