package game

import (
	"bytes"
	"strings"
	"testing"

	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

func TestScriptKindFollowsTheVocabulary(t *testing.T) {
	var types [10]uint32
	for i := range types {
		types[i] = 1
	}
	first := scriptKindIn(scriptprofile.For(scriptprofile.OpsFirst, false), false, 21, types, 4)
	second := scriptKindIn(scriptprofile.For(scriptprofile.OpsSecond, false), false, 21, types, 4)
	if first != ui.ScriptSpellParameter || second != types[4] {
		t.Fatalf("spell slot kinds: first %d second %d", first, second)
	}
	p := scriptprofile.For(scriptprofile.OpsSecond, false)
	if scriptKindIn(p, false, 2, [10]uint32{1}, 0) != ui.ScriptMessageParameter {
		t.Fatal("the event vocabulary does not name the text slot")
	}
}

func TestOrderSlotIsTheFirstGroupSlot(t *testing.T) {
	for _, ops := range []scriptprofile.Ops{scriptprofile.OpsFirst, scriptprofile.OpsSecond} {
		row, ok := scriptprofile.GroupRow(ops)
		if !ok {
			continue
		}
		types := [10]uint32{1, 5, 2, 2}
		if slot, found := row.OrderSlot(types); !found || slot != 2 {
			t.Errorf("ops %v: slot %d found %v", ops, slot, found)
		}
		p := scriptprofile.For(ops, false)
		if !scriptGroupOrderSlot(p, false, row.ID, types, 2) || scriptGroupOrderSlot(p, false, row.ID, types, 3) || scriptGroupOrderSlot(p, true, row.ID, types, 2) {
			t.Errorf("ops %v: order slot read differs", ops)
		}
	}
}

func TestSelectionDeleteAsksTheRowGate(t *testing.T) {
	e, _ := openGoalMap(t, formMap(t, 2))
	s := formHost(e)
	format := s.model.Format()
	saved := editRows[format]
	narrow := *saved
	narrow.deletes = kindSet{ui.KindAction: true}
	editRows[format] = &narrow
	defer func() { editRows[format] = saved }()
	before := bytes.Clone(s.model.Bytes())
	if _, err := s.Delete(ui.KindUnit, 0); err == nil {
		t.Fatal("the single delete passed the gate")
	}
	if err := s.deleteGate(ui.KindUnit); err == nil {
		t.Fatal("the gate passed a kind outside the row")
	}
	out, err := s.DeleteRecords([]ui.RecordRef{{Kind: ui.KindUnit, Index: 0}})
	if err != nil {
		t.Fatal(err)
	}
	word := s.inspector.word(narrow.refusal)
	if len(out.Refusals) != 1 || !strings.Contains(out.Refusals[0], word) || !bytes.Equal(before, s.model.Bytes()) {
		t.Fatalf("selection delete did not refuse at the gate: %+v", out)
	}
}

func TestDraftGlobalIsDeclaredBeforeSave(t *testing.T) {
	e, x, _ := globalsMillEditor(t, "")
	if err := modMapsOpen(t, e, 1); err != nil {
		t.Fatal(err)
	}
	s := formHost(e)
	saved := len(x.modGlobalList(nil))
	setGlobal(t, s, ui.GlobalNewKey, "")
	got := x.modGlobalList(s.workspace)
	if len(got) != saved+1 || len(x.modGlobalList(nil)) != saved {
		t.Fatalf("draft globals %d, folder globals %d, before %d", len(got), len(x.modGlobalList(nil)), saved)
	}
	added := got[len(got)-1]
	entry := s.currentPages().Entry
	if g := x.modMapGlobals(entry, s.workspace); g == nil || !g.declared.Declares(x.mod.id, added.ID) {
		t.Fatal("the map check does not declare the draft global")
	}
	if g := x.modMapGlobals(entry, nil); g != nil && g.declared.Declares(x.mod.id, added.ID) {
		t.Fatal("the folder's globals hold an unsaved global")
	}
}

func TestEditorCampaignIsTheProfilesOnASecondGameInstall(t *testing.T) {
	x := secondTestInspector(t)
	if _, err := LoadCampaign(x.archives.Containers); err == nil {
		t.Skip("the fixture archive reads as a first-game registry")
	}
	c, err := x.loadCampaign()
	if err != nil || len(c.Main) != 0 {
		t.Fatalf("profile campaign: %+v %v", c, err)
	}
	_, got := x.testPlayGuestMission()
	_, direct := LoadCampaign(x.archives.Containers)
	if got != nil && direct != nil && got.Error() == direct.Error() {
		t.Fatalf("test play read the first game's registry: %v", got)
	}
}
