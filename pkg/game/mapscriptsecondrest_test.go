package game

import (
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

func TestSecondMapRemainingScriptOperationsAreNamedAndEdit(t *testing.T) {
	for _, c := range []struct {
		condition bool
		ids       []uint32
	}{{true, []uint32{3, 12, 20, 22}}, {false, []uint32{1, 7, 11, 14, 15, 26, 27}}} {
		for _, id := range c.ids {
			if !mapload.ScriptOperationDecoded(scriptprofile.OpsSecond, c.condition, id) {
				t.Errorf("condition %v operation %d is not decoded", c.condition, id)
			}
		}
	}
	host := secondNewNodes(t)
	word := func(condition bool, id uint32) string {
		row, ok := scriptprofile.OpRow(scriptprofile.OpsSecond, condition, id)
		if !ok {
			t.Fatalf("condition %v operation %d has no row", condition, id)
		}
		return host.inspector.word(row.Word)
	}
	for _, c := range []struct {
		condition bool
		id        uint32
	}{{false, 9}, {true, 11}, {true, 13}} {
		if w := word(c.condition, c.id); !strings.Contains(w, "Does nothing") {
			t.Errorf("condition %v operation %d is labelled %q", c.condition, c.id, w)
		}
	}
	// Action 11's effect on the first unit's bag is unread; the effects of
	// actions 7, 14 and 15 are read (R2-ENGINE-2657).
	for id, unread := range map[uint32]bool{7: false, 11: true, 14: false, 15: false} {
		row, _ := scriptprofile.OpRow(scriptprofile.OpsSecond, false, id)
		if w := word(false, id); row.EffectUnread != unread || id == 11 && !strings.Contains(w, "not read") || id != 11 && strings.Contains(w, "not read") {
			t.Errorf("action %d is labelled %q, effect unread %v, want %v", id, w, row.EffectUnread, unread)
		}
	}

	if _, err := host.SetFields(ui.KindCondition, 0, []ui.InspectionFieldValue{{Key: "type0", Value: 3}, {Key: "value0", Value: 1}, {Key: "opcode", Value: 20}}); err != nil {
		t.Fatalf("check 65538 to check 20: %v", err)
	}
	if _, err := host.SetFields(ui.KindAction, 0, []ui.InspectionFieldValue{{Key: "type0", Value: 0}, {Key: "opcode", Value: 1}}); err != nil {
		t.Fatalf("action 2 to action 1: %v", err)
	}
	saved := append([]byte(nil), host.model.Bytes()...)
	sc, _ := secondAuthorScript(t, host)
	if c := sc.Conditions[0]; c.Opcode != 20 || c.Type != [10]uint32{3} || c.Value != [10]uint32{1} {
		t.Fatalf("the check reads %+v", c)
	}
	if a := sc.Actions[0]; a.Opcode != 1 || a.Type != [10]uint32{} {
		t.Fatalf("the action reads %+v", a)
	}
	again := secondAuthorHostOf(t, saved)
	if string(again.model.Bytes()) != string(saved) {
		t.Fatal("the reloaded map differs from the saved one")
	}
	reloaded, _ := secondAuthorScript(t, again)
	if reloaded.Conditions[0] != sc.Conditions[0] || reloaded.Actions[0] != sc.Actions[0] {
		t.Fatalf("the reloaded nodes read %+v, %+v", reloaded.Conditions[0], reloaded.Actions[0])
	}

	if _, err := again.SetFields(ui.KindCondition, 0, []ui.InspectionFieldValue{{Key: "type0", Value: 4}, {Key: "value0", Value: 1}}); err == nil {
		t.Error("a slot type outside the signature was written")
	}

	row, ok := scriptprofile.OpRow(scriptprofile.OpsFirst, false, 12)
	if !ok || row.Name != "Create item" || !row.Decoded || row.EffectUnread {
		t.Errorf("the first game's action 12 is %+v", row)
	}
	if r, _ := scriptprofile.OpRow(scriptprofile.OpsFirst, false, 9); r.Name != "No-op arm" || r.Word != "editor.action.op9" {
		t.Errorf("the first game's action 9 is %+v", r)
	}
}

func secondAuthorHostOf(t *testing.T, b []byte) *mapInspectionEdits {
	t.Helper()
	d, err := secondTestInspector(t).inspect(b, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	return d.Edits.(*mapInspectionEdits)
}
