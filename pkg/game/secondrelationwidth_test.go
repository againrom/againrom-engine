package game

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// A second-game mission World holding a relation between Players 60 and 61
// SAVEs it into the file's 70x70 session matrix, and both the engine's LOAD
// and the LOAD of the file's records alone give the World that relation
// again. Fails while the World's matrix is 50 by 50.
func TestSecondMissionSaveKeepsTheRelationOfPlayersSixtyAndSixtyOne(t *testing.T) {
	c := secondSightMission()
	f, app, screen, _ := secondBagFrontOf(t, secondBagSample(), c)
	secondBagEnter(t, f, app, screen)
	const side = 70
	rel := f.live.world.Relations()
	cells := make([]byte, side*side)
	for a := range side {
		for b := range side {
			cells[a*side+b] = rel.Stored(uint32(a), uint32(b))
		}
	}
	cells[60*side+61], cells[61*side+60] = 1, 2
	session := sim.OriginalSession{TriggerLatches: make([]byte, 1000), Diplomacy: cells}
	if err := f.live.world.ImportOriginalSession(session); err != nil {
		t.Fatal(err)
	}
	want := func(name string, rel sim.Relations) {
		t.Helper()
		if a, b := rel.Byte(60, 61), rel.Byte(61, 60); a != 1 || b != 2 {
			t.Fatalf("%s: M[60][61] and M[61][60] are %#x and %#x, want 1 and 2", name, a, b)
		}
	}
	want("the World", f.live.world.Relations())
	raw := secondPageSave(t, f, app)
	checkSecondSessionSight(t, "SAVE", raw, f.live.world.Relations())

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	cold, _ := secondMissionLoadOf(t, c, dir, "game0001.sav")
	if cold.live == nil {
		t.Fatal("the file does not LOAD")
	}
	want("the engine's LOAD", cold.live.world.Relations())

	bareDoc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	bareDoc.State.ValueRecords = slices.DeleteFunc(slices.Clone(bareDoc.State.ValueRecords), func(r sav.CityStateRecordData) bool {
		return strings.EqualFold(r.Path, sav.NativeFormPath)
	})
	bare, err := sav.EncodeDocumentData(bareDoc)
	if err != nil {
		t.Fatal(err)
	}
	bareDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(bareDir, "game0001.sav"), bare, 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, _ := secondMissionLoadOf(t, c, bareDir, "game0001.sav")
	if loaded.live == nil {
		t.Fatal("the file's records alone do not LOAD")
	}
	want("the records' LOAD", loaded.live.world.Relations())
}
