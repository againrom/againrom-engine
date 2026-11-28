package sim

import "testing"

// The aim table follows the apply: area ids take a cell, Drain Life the unit,
// Teleport a cell, Control Spirit nothing (R2-ENGINE-2004, R2-ENGINE-2005).
func TestSecondGameAimTableFollowsTheApplyShapes(t *testing.T) {
	if got := len(secondCreatureAims); got != 30 {
		t.Fatalf("table holds %d cells, want ids 0 to 29", got)
	}
	cellAim := func(a creatureAim) bool {
		return a == creatureAimVictimCell || a == creatureAimStepCell || a == creatureAimScanCell
	}
	area := map[int]bool{2: true, 3: true, 6: true, 7: true, 9: true, 14: true, 15: true, 17: true}
	for id := 1; id <= 29; id++ {
		a := secondCreatureAims[id]
		switch {
		case area[id]:
			if !cellAim(a) {
				t.Errorf("id %d is an area shape and aims %d, want a cell", id, a)
			}
		case id == 23:
			if a != creatureAimScanCell {
				t.Errorf("Teleport aims %d, want a cell", a)
			}
		case id == 22:
			if a != creatureAimNone {
				t.Errorf("Control Spirit aims %d, want nothing", a)
			}
		case cellAim(a):
			t.Errorf("id %d is a single-target or direct row and aims at a cell (%d)", id, a)
		}
	}
	if secondCreatureAims[26] != creatureAimVictim {
		t.Errorf("Drain Life aims %d, want the victim", secondCreatureAims[26])
	}
}
