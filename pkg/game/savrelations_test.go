package game

import (
	"testing"

	"againrom/pkg/sim"
)

func TestSaveKeepsTheRelationRowAndColumnZeroOfALoadedMatrix(t *testing.T) {
	f, _ := documentSnapshotFixture(t)
	ms := f.live.mission.state
	const side = 50
	cells := make([]byte, side*side)
	for i := 0; i < side; i++ {
		cells[i] = byte(0x10 + i)
		cells[i*side] = byte(0x60 + i)
	}
	cells[3*side+4], cells[4*side+3] = 1, 2
	session := sim.OriginalSession{TriggerLatches: make([]byte, 1000), Diplomacy: cells}
	if err := ms.World.ImportOriginalSession(session); err != nil {
		t.Fatal(err)
	}
	state, err := snapshotSavedDocument(ms)
	if err != nil {
		t.Fatal(err)
	}
	got := state.Document.World.Session.Diplomacy
	for from := 0; from < side; from++ {
		for to := 0; to < side; to++ {
			if got[from][to] != cells[from*side+to] {
				t.Fatalf("saved diplomacy[%d][%d] = %#x, loaded %#x", from, to, got[from][to], cells[from*side+to])
			}
		}
	}
}
