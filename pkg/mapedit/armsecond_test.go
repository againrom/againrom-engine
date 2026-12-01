package mapedit_test

import (
	"testing"

	"againrom/pkg/mapedit"
)

// A second-game arm is the shipped shape with the second game's operands: the
// win action 4 adds to the win counter and the lose action 5 stores a reason
// above 0 (R2-ENGINE-1729); check 5 reads 0 once the unit's state is 16
// (R2-ENGINE-1315, R2-ENGINE-627). Each arm is one edit that reads back from
// the saved bytes, and an arm the table has no row for writes nothing.
func TestSecondGameArmsAreWrittenAsOneEditEach(t *testing.T) {
	e, _ := secondOpen(t, secondPlacedMap())
	if err := e.AddArm(mapedit.ArmWinUnit, 7); err != nil {
		t.Fatalf("win arm: %v", err)
	}
	if err := e.AddArm(mapedit.ArmLoseUnit, 9); err != nil {
		t.Fatalf("lose arm: %v", err)
	}
	before := string(e.Bytes())
	for _, kind := range []mapedit.ArmKind{mapedit.ArmWinGroup, mapedit.ArmWinStructure} {
		if err := e.AddArm(kind, 3); err == nil {
			t.Errorf("arm %d is written on a second-game map", kind)
		}
	}
	if string(e.Bytes()) != before {
		t.Fatal("a refused arm moved the map")
	}
	sc, err := secondReload(t, e).Script()
	if err != nil {
		t.Fatal(err)
	}
	win, lose := sc.Actions[len(sc.Actions)-2], sc.Actions[len(sc.Actions)-1]
	if win.Opcode != 4 || win.Type != [10]uint32{} || lose.Opcode != 5 || lose.Type[0] != 1 || lose.Value[0] != 5 || lose.Type[1] != 0 {
		t.Fatalf("actions %+v %+v", win, lose)
	}
	n := len(sc.Conditions)
	for i, c := range []struct{ target, action uint32 }{{7, win.ID}, {9, lose.ID}} {
		check, limit := sc.Conditions[n-4+2*i], sc.Conditions[n-3+2*i]
		tr := sc.Triggers[len(sc.Triggers)-2+i]
		if check.Opcode != 5 || check.Type[0] != 4 || check.Value[0] != c.target || limit.Opcode != 0x10002 || limit.Type[0] != 1 || limit.Value[0] != 0 {
			t.Errorf("arm %d check %+v constant %+v", i, check, limit)
		}
		if tr.Left[0] != check.ID || tr.Right[0] != limit.ID || tr.Cmp[0] != 0 || tr.Acts[0] != c.action || tr.Once != 1 {
			t.Errorf("arm %d trigger %+v", i, tr)
		}
	}
	if !e.HasArm(mapedit.ArmWinUnit) || e.HasArm(mapedit.ArmWinGroup) {
		t.Error("HasArm does not state the second game's two rows")
	}
}
