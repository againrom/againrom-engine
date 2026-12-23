//go:build release

package game

import (
	"testing"

	"againrom/pkg/base"
)

// The open install's tables are its game's: the row count of each is logged
// for the root under test.
func TestReleaseEditorTablesFollowTheInstall(t *testing.T) {
	x := installedInspector(t)
	got := x.editorTables()
	t.Logf("game %v: objectKinds %d, handoutBuildings %d",
		x.installGame(), len(got.objectKinds), len(got.handoutBuildings))
	if x.installGame() == base.GameROM2 {
		if len(got.objectKinds) != len(secondPlainKinds()) || len(got.handoutBuildings) != 1 {
			t.Errorf("second-game install tables %+v", got)
		}
		return
	}
	if len(got.objectKinds) != 1 || len(got.handoutBuildings) != 3 {
		t.Errorf("first-game install tables %+v", got)
	}
}
