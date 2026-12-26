package game

import (
	"bytes"
	"os"
	"path/filepath"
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

func TestMapUndoPastSaveKeepsTheFileAndDropsTransactionLogs(t *testing.T) {
	_, e := workspaceFixture(t)
	s := e.Document().Edits.(*mapInspectionEdits)
	start := s.model.Bytes()
	edit := func(name string) {
		t.Helper()
		if _, err := s.SetWorkspaceField("metadata", "name", name); err != nil {
			t.Fatal(err)
		}
	}
	edit("Hill")
	edit("Valley")
	s.undoWorkspace[0].own = undoMemory + 1
	edit("Lake")
	if s.undoDropped != 1 || len(s.undoWorkspace) != 2 || s.model.CanUndo() {
		t.Fatal("the model kept a second history or the workspace lost a recent step")
	}
	for _, h := range s.undoWorkspace {
		if h.model.CanUndo() || h.model.CanRedo() {
			t.Fatal("transaction log held by a resting map")
		}
	}
	previous := s.undoWorkspace[1].model.Bytes()
	target, err := s.SaveAs(filepath.Join(t.TempDir(), "lake.alm"))
	if err != nil {
		t.Fatal(err)
	}
	saved := s.model.Bytes()
	if _, err := s.Undo(); err != nil || !s.MapDirty() || s.MapSource() != target ||
		!bytes.Equal(s.saved, saved) || !bytes.Equal(s.model.Bytes(), previous) {
		t.Fatalf("undo past Save As at %q: %v", s.MapSource(), err)
	}
	if at, err := s.SaveInPlace(); err != nil || at != target || s.MapDirty() {
		t.Fatalf("second save at %q: %v", at, err)
	}
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, mustSaveBytes(t, s)) {
		t.Fatalf("the second save lost the undone state: %v", err)
	}
	if _, err := s.Redo(); err != nil || !s.MapDirty() || !bytes.Equal(s.model.Bytes(), saved) || bytes.Equal(saved, start) {
		t.Fatalf("redo past the second save: %v", err)
	}
}
