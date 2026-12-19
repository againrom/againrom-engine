package game

import (
	"bytes"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

// Moving a sub-objective writes the mod's page text and the map's action
// numbers; one Undo takes both back and one Redo puts both again.
func TestMapAndWorkspaceEditUndoAndRedoAsOneStep(t *testing.T) {
	_, e := workspaceFixture(t)
	s := e.Document().Edits.(*mapInspectionEdits)
	st := s.row().messages
	set := func(n int, key, value string) {
		t.Helper()
		if _, err := s.SetWorkspaceField("pages", "page", st.objectivePage(n)); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetWorkspaceField("pages", key, value); err != nil {
			t.Fatal(err)
		}
	}
	set(1, "body", "Find the sack.")
	set(2, "body", "Reach the elder.")
	for k := 1; k <= 2; k++ {
		open := ui.WizardNode{Opcode: scriptprofile.ObjectiveOp, Types: [10]uint32{mapload.ScriptInt, mapload.ScriptInt}, Values: [10]uint32{uint32(k), 1}}
		if _, err := s.WriteTrigger(ui.WizardTrigger{Index: -1, Name: "T", Pairs: []ui.WizardPair{{Left: wizardOne, Right: wizardOne}}, Actions: []ui.WizardNode{open}}); err != nil {
			t.Fatal(err)
		}
	}
	mapBefore, modBefore, steps := s.model.Bytes(), workspaceBytes(s.workspace), len(s.undoWorkspace)
	set(2, "order", "1")
	mapAfter, modAfter := s.model.Bytes(), workspaceBytes(s.workspace)
	if bytes.Equal(mapBefore, mapAfter) || bytes.Equal(modBefore, modAfter) || len(s.undoWorkspace) != steps+1 {
		t.Fatalf("the move changed map %v, mod %v, steps %d to %d", !bytes.Equal(mapBefore, mapAfter), !bytes.Equal(modBefore, modAfter), steps, len(s.undoWorkspace))
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(s.model.Bytes(), mapBefore) || !bytes.Equal(workspaceBytes(s.workspace), modBefore) {
		t.Fatal("one Undo did not restore both the map and the mod")
	}
	if _, err := s.Redo(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(s.model.Bytes(), mapAfter) || !bytes.Equal(workspaceBytes(s.workspace), modAfter) {
		t.Fatal("one Redo did not reapply both the map and the mod")
	}
}
