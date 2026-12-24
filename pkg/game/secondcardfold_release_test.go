package game

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// A cold LOAD keeps the counts of one look on their own Units rows, and the
// look's card folds them into one sum (DIV-4990).
func TestReleaseSecondGameEnemyCardOldSaveCountsFoldOnLoad(t *testing.T) {
	f, app := secondMissionSettledAt(t, 20)
	w := f.live.world
	units := f.Table.Units
	typeID, face, _ := data.UnitKeyPair(units.EntryParams(179))
	if t2, f2, _ := data.UnitKeyPair(units.EntryParams(180)); t2 != typeID || f2 != face {
		t.Fatalf("rows 179 and 180 are not one look: %d/%d and %d/%d", typeID, face, t2, f2)
	}
	first := data.FindUnit(units, typeID, face)
	if first <= 0 || first >= 179 {
		t.Fatalf("first row of type %d face %d is %d, want an earlier row", typeID, face, first)
	}
	w.SetSavedDiaries([]sim.SavedDiary{{Owner: sim.SavedDiaryOwner{Player: true}, Length: w.DiaryRows(),
		Entries: []sim.SavedDiaryEntry{{Index: 179, Count: 3, Remaining: 1021}, {Index: 180, Count: 2, Remaining: 1022}}}})
	out := t.TempDir()
	secondMissionNamedSave(t, f, app, out, "old")
	cold, _ := secondMissionColdAt(t, out, secondSaveFile(t, out, "old"), 20)
	cw := cold.live.world
	if a, b, c := enemyCardCount(cw, 179), enemyCardCount(cw, 180), enemyCardCount(cw, first); a != 3 || b != 2 || c != 0 {
		t.Fatalf("cold LOAD counts %d, %d and %d on rows 179, 180 and %d, want 3, 2 and 0", a, b, c, first)
	}
	// Mission 31 places creatures of the look.
	far := secondGameFront(t)
	if err := far.App("one look").OpenMission(far.DirectNewGame(31)); err != nil {
		t.Fatal(err)
	}
	far.live.world.SetSavedDiaries(cw.SavedDiaries())
	read := 0
	for row, list := range secondCardLooks(far, far.live)[[2]int32{typeID, face}] {
		for _, id := range list {
			read++
			if l := far.live.world.KnowledgeLevel(mustEntity(t, far.live, id)); l != 2 {
				t.Fatalf("loaded counts: row %d entity %d level %d, want 2 for five kills of the look", row, id, l)
			}
		}
	}
	if read == 0 {
		t.Fatalf("mission 31 holds no creature of type %d face %d", typeID, face)
	}
}
