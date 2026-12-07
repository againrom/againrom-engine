package game

import (
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// startsDialogue is an action that starts the dialogue label.
func startsDialogue(label string) ui.WizardNode {
	return ui.WizardNode{Opcode: 2, Label: label, Types: [10]uint32{mapload.ScriptInt, mapload.ScriptInt}, Values: [10]uint32{0, 1}}
}

// dialogueTrigger writes dialogue "mill" and a trigger whose actions start
// the dialogues in starts, then returns the host.
func dialogueTrigger(t *testing.T, starts ...string) *mapInspectionEdits {
	t.Helper()
	_, s := dialogueHost(t)
	if _, err := s.ExtendScript(); err != nil {
		t.Fatal(err)
	}
	plan := ui.WizardTrigger{Index: -1, Name: "Talk", Pairs: []ui.WizardPair{{Left: wizardOne, Right: wizardOne}}}
	for _, name := range starts {
		plan.Actions = append(plan.Actions, startsDialogue(name))
	}
	owner := ui.InspectionMessageOwner{Kind: ui.KindTrigger, Index: -1, Trigger: &plan, Action: 0}
	if _, err := s.WriteDialogueFor(owner, "mill", twoNodeDialogue()); err != nil {
		t.Fatal(err)
	}
	return s
}

// startedBy is the dialogue name each action of trigger i starts.
func startedBy(t *testing.T, s *mapInspectionEdits, i int) []string {
	t.Helper()
	sc := wizScript(t, s.model.Bytes())
	var out []string
	for _, id := range sc.Triggers[i].Acts {
		out = append(out, wizNode(t, sc.Actions, id).Label)
	}
	return out
}

func TestTriggerCopyGivesItsOwnCopyOfACustomDialogue(t *testing.T) {
	s := dialogueTrigger(t, "mill")
	if _, err := s.CopyTrigger(0); err != nil {
		t.Fatal(err)
	}
	if got := startedBy(t, s, 1); !reflect.DeepEqual(got, []string{"mill_2"}) {
		t.Fatalf("the copy starts %v", got)
	}
	if got := startedBy(t, s, 0); !reflect.DeepEqual(got, []string{"mill"}) {
		t.Fatalf("the original starts %v", got)
	}
	first, err := s.ReadDialogue("mill")
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.ReadDialogue("mill_2")
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatalf("the copy differs: %v\n%+v\n%+v", err, first, second)
	}
	second.Nodes[0].Text["en"] = "Changed"
	if _, err := s.WriteDialogue("mill_2", second); err != nil {
		t.Fatal(err)
	}
	if again, _ := s.ReadDialogue("mill"); !reflect.DeepEqual(first, again) {
		t.Fatalf("editing the copy changed the original: %+v", again)
	}
	if names := s.DialogueNames(); !slices.Equal(names, []string{"mill", "mill_2"}) {
		t.Fatalf("dialogues %v", names)
	}
}

func TestTriggerCopyIsOneUndo(t *testing.T) {
	s := dialogueTrigger(t, "mill")
	if _, err := s.CopyTrigger(0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if names := s.DialogueNames(); !slices.Equal(names, []string{"mill"}) || len(wizScript(t, s.model.Bytes()).Triggers) != 1 {
		t.Fatalf("one undo left %v", names)
	}
}

func TestTriggerCopyCopiesADialogueStartedTwiceOnce(t *testing.T) {
	s := dialogueTrigger(t, "mill", "mill")
	if _, err := s.CopyTrigger(0); err != nil {
		t.Fatal(err)
	}
	if got := startedBy(t, s, 1); !reflect.DeepEqual(got, []string{"mill_2", "mill_2"}) {
		t.Fatalf("the copy starts %v", got)
	}
	if names := s.DialogueNames(); !slices.Equal(names, []string{"mill", "mill_2"}) {
		t.Fatalf("dialogues %v", names)
	}
}

func TestTriggerCopyKeepsABuiltInDialogueShared(t *testing.T) {
	s := dialogueTrigger(t, "mill", "inn")
	if _, err := s.CopyTrigger(0); err != nil {
		t.Fatal(err)
	}
	if got := startedBy(t, s, 1); !reflect.DeepEqual(got, []string{"mill_2", "inn"}) {
		t.Fatalf("the copy starts %v", got)
	}
}

func TestTriggerCopyFollowsAReplyThatStartsAnotherDialogue(t *testing.T) {
	s := dialogueTrigger(t, "mill")
	inner := ui.DialogueData{Nodes: []ui.DialogueNodeData{{ID: 1, Text: map[string]string{"en": "Inner"}}}}
	if _, err := s.WriteDialogue("inner", inner); err != nil {
		t.Fatal(err)
	}
	d, _ := s.ReadDialogue("mill")
	d.Nodes[1].Replies = []ui.DialogueReplyData{{Text: map[string]string{"en": "More"}, Actions: []ui.WizardNode{startsDialogue("inner")}}}
	if _, err := s.WriteDialogue("mill", d); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CopyTrigger(0); err != nil {
		t.Fatal(err)
	}
	if names := s.DialogueNames(); !slices.Equal(names, []string{"inner", "inner_2", "mill", "mill_2"}) {
		t.Fatalf("dialogues %v", names)
	}
	copied, _ := s.ReadDialogue("mill_2")
	sc := wizScript(t, s.model.Bytes())
	id := copied.Nodes[1].Replies[0].Actions[0].ID
	if n := wizNode(t, sc.Actions, id); n.Label != "inner_2" {
		t.Fatalf("the copy's reply starts %q", n.Label)
	}
	orig, _ := s.ReadDialogue("mill")
	if n := wizNode(t, sc.Actions, orig.Nodes[1].Replies[0].Actions[0].ID); n.Label != "inner" {
		t.Fatalf("the original's reply starts %q", n.Label)
	}
}

func TestTriggerCopyDialoguesSaveAndLoad(t *testing.T) {
	s := dialogueTrigger(t, "mill")
	if _, err := s.CopyTrigger(0); err != nil {
		t.Fatal(err)
	}
	if err := s.dialoguesGate(); err != nil {
		t.Fatal(err)
	}
	var starts []alm.ScriptNode
	for _, a := range wizScript(t, s.model.Bytes()).Actions {
		if a.InteractiveMessage(false) {
			starts = append(starts, a)
		}
	}
	if len(starts) != 2 || starts[0].Label == starts[1].Label {
		t.Fatalf("interactive actions %+v", starts)
	}
	files := s.dialogueHeld()
	if len(files) != 2 || files["mill"] == nil || files["mill_2"] == nil {
		t.Fatalf("the map saves %d dialogue files", len(files))
	}
	for name, b := range files {
		if _, err := mod.ParseDialogue(name+".toml", b); err != nil {
			t.Fatalf("%s does not load: %v", name, err)
		}
	}
}
