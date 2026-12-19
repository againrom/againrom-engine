package game

import (
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/base"
)

// Each game's row names its mission-start slot, and the one writer puts the
// save there: the second game's at its fixed slot, the first game's at the
// smallest unused numbered slot.
func TestMissionStartAutosaveWritesTheRowSlotInBothGames(t *testing.T) {
	for _, tc := range []struct {
		game base.Game
		slot string
		file string
	}{
		{base.GameROM1, nextFreeSlot, "game0000.sav"},
		{base.GameROM2, "game9999", "game9999.sav"},
	} {
		row := filesOf(tc.game)
		if row.missionAutosaveSlot != tc.slot || row.missionAutosaveLabel == nil {
			t.Fatalf("%s: row slot %q, want %q with a label", tc.game, row.missionAutosaveSlot, tc.slot)
		}
		dir := t.TempDir()
		err := writeMissionStartSlot(SaveStore{Dir: dir}, OriginalStore{Dir: t.TempDir()}, row.missionAutosaveSlot, []byte("raw"))
		if err != nil {
			t.Fatalf("%s: %v", tc.game, err)
		}
		if _, err := os.Stat(filepath.Join(dir, tc.file)); err != nil {
			t.Fatalf("%s: %v", tc.game, err)
		}
	}
}
