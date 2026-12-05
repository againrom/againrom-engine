package mapedit_test

import (
	"testing"

	"againrom/pkg/mapedit"
)

// A second-game arm is the shipped shape with the second game's operands: the
// win action 4 adds to the win counter and the lose action 5 stores a reason
// above 0 (R2-ENGINE-1729); check 5 reads 0 once the unit's state is 16
// (R2-ENGINE-1315, R2-ENGINE-627). Each arm is one edit that reads back from
// the saved bytes. The structure arm measures check 21 against 0
// (R2-ENGINE-2656).
func TestSecondGameArmsAreWrittenAsOneEditEach(t *testing.T) {
	e, _ := secondOpen(t, secondPlacedMap())
	if err := e.AddArm(mapedit.ArmWinUnit, 7); err != nil {
		t.Fatalf("win arm: %v", err)
	}
	if err := e.AddArm(mapedit.ArmLoseUnit, 9); err != nil {
		t.Fatalf("lose arm: %v", err)
	}
	if err := e.AddArm(mapedit.ArmWinStructure, 3); err != nil {
		t.Fatalf("structure arm: %v", err)
	}
	sc, err := secondReload(t, e).Script()
	if err != nil {
		t.Fatal(err)
	}
	win, lose, structure := sc.Actions[len(sc.Actions)-3], sc.Actions[len(sc.Actions)-2], sc.Actions[len(sc.Actions)-1]
	if win.Opcode != 4 || win.Type != [10]uint32{} || lose.Opcode != 5 || lose.Type[0] != 1 || lose.Value[0] != 5 || lose.Type[1] != 0 ||
		structure.Opcode != 4 || structure.Type != [10]uint32{} {
		t.Fatalf("actions %+v %+v %+v", win, lose, structure)
	}
	n := len(sc.Conditions)
	for i, c := range []struct{ check, target, action, compare uint32 }{{5, 7, win.ID, 0}, {5, 9, lose.ID, 0}, {21, 3, structure.ID, 5}} {
		check, limit := sc.Conditions[n-6+2*i], sc.Conditions[n-5+2*i]
		tr := sc.Triggers[len(sc.Triggers)-3+i]
		if check.Opcode != c.check || check.Value[0] != c.target || limit.Opcode != 0x10002 || limit.Type[0] != 1 || limit.Value[0] != 0 {
			t.Errorf("arm %d check %+v constant %+v", i, check, limit)
		}
		if tr.Left[0] != check.ID || tr.Right[0] != limit.ID || tr.Cmp[0] != c.compare || tr.Acts[0] != c.action || tr.Once != 1 {
			t.Errorf("arm %d trigger %+v", i, tr)
		}
	}
	if !e.HasArm(mapedit.ArmWinUnit) || !e.HasArm(mapedit.ArmWinGroup) || !e.HasArm(mapedit.ArmWinStructure) {
		t.Error("HasArm does not state the second game's rows")
	}
}
