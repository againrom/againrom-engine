package game

import (
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// Script number 0 is no target of the table, so a unit numbered 0 is named by
// no trigger: the copy between maps carries the trigger that compares unit a
// with it, and lists nothing as left behind.
func TestCopyBetweenMapsFollowsTheTargetTable(t *testing.T) {
	c := newCopyMapsOf(t, copyMapsMapWith(t, 0))
	report := commandReport(t, c.must("copy_between_maps", map[string]any{"from": 0, "to": 1, "area": []int{9, 9, 13, 11}, "offset": []int{5, 5}, "triggers": true}))
	_, sc := c.copiedMap(t)
	if len(sc.Triggers) != 7 || sc.Triggers[6].Name != "Both" {
		t.Fatalf("the target holds %d triggers, the last %q", len(sc.Triggers), sc.Triggers[len(sc.Triggers)-1].Name)
	}
	if left, _ := report["left"].([]any); len(left) != 0 {
		t.Fatalf("triggers left %v, though number 0 names no record", left)
	}
}

// The records a trigger names are the targets its parameters use.
func TestScriptNamedRecordsAreTheTableUses(t *testing.T) {
	c := newCopyMapsOf(t, copyMapsMapWith(t, 0))
	table, err := c.source.inspector.inspectModel(c.source.model, c.source.source, c.source.workspace)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []int{1, 2, 0, 1} {
		if got := scriptNamedRecords(table, i); len(got) != want {
			t.Fatalf("trigger %d names %v, want %d records", i, got, want)
		}
	}
}

// A trigger runs the reply nodes of each dialogue its actions start, and of
// each dialogue those replies start; the table lists the trigger for them.
func TestTriggerNodeIDsFollowDialogueReplies(t *testing.T) {
	talk := func(id uint32, name string) alm.ScriptNode {
		n := alm.ScriptNode{ID: id, Opcode: 2, Label: name}
		n.Type[0], n.Type[1] = mapload.ScriptInt, mapload.ScriptInt
		n.Value[0], n.Value[1] = 5, 1
		return n
	}
	sc := alm.Script{
		Actions:    []alm.ScriptNode{talk(1, "first"), {ID: 2, Opcode: 3}, talk(3, "second"), {ID: 4, Opcode: 3}, {ID: 5, Opcode: 3}},
		Conditions: []alm.ScriptNode{{ID: 7, Opcode: 5}},
		Triggers:   []alm.ScriptTrigger{{Name: "t", Acts: []uint32{1}}},
	}
	read := func(name string) (ui.DialogueData, error) {
		reply := ui.DialogueReplyData{}
		switch name {
		case "first":
			reply.Pairs = []ui.WizardPair{{Left: ui.WizardNode{ID: 7}}}
			reply.Actions = []ui.WizardNode{{ID: 2}, {ID: 3}}
		case "second":
			reply.Actions = []ui.WizardNode{{ID: 4}, {ID: 1}}
		default:
			return ui.DialogueData{}, wordErr("editor.dialogue.err.missing", name)
		}
		return ui.DialogueData{Nodes: []ui.DialogueNodeData{{Replies: []ui.DialogueReplyData{reply}}}}, nil
	}
	conds, acts := triggerNodeIDs(sc, sc.Triggers[0], false, read)
	var got []uint32
	for id := range acts {
		got = append(got, id)
	}
	slices.Sort(got)
	if !slices.Equal(got, []uint32{1, 2, 3, 4}) || !conds[7] || len(conds) != 1 {
		t.Fatalf("the trigger runs actions %v and conditions %v", got, conds)
	}
}
