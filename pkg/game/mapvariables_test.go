package game

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// Numbers that are no cell survive a save and an open: the map and the
// dialogue file hold cells the game leaves alone, the file beside the map the
// numbers and the names. A map without such a number is saved byte for byte
// and gets no file.
func TestVariableNumbersSurviveASaveAndAnOpen(t *testing.T) {
	dir := t.TempDir()
	b := scriptAddMap(t)
	e, x, _ := scriptAddEditor(t, scriptAddLangs[0], b)
	s := formHost(e)
	plain := filepath.Join(dir, "plain.alm")
	if _, err := s.SaveAs(plain); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(plain); err != nil || !bytes.Equal(got, b) {
		t.Fatalf("an unedited save wrote other bytes: %v", err)
	}
	if _, err := os.Stat(mod.MapLabelFile(plain)); !os.IsNotExist(err) {
		t.Fatalf("an unedited save wrote a variables file: %v", err)
	}

	s.NameVariables(map[uint32]string{93: "Door", 6000: "Nobody"})
	if _, err := s.WriteTrigger(ui.WizardTrigger{Index: -1, Name: "Set", Once: 1,
		Pairs:   []ui.WizardPair{{Left: ui.WizardNode{ID: 1, Keep: true}, Right: ui.WizardNode{ID: 2, Keep: true}}},
		Actions: []ui.WizardNode{setVariableNode(93, 1), setVariableNode(5000, 2)}}); err != nil {
		t.Fatal(err)
	}
	s.NameVariables(nil)
	talk := twoNodeDialogue()
	talk.Nodes[0].Replies[0].Actions, talk.Nodes[0].Replies[1].Mark = nil, 7000
	if _, err := s.WriteDialogue("mill", talk); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "own.alm")
	if _, err := s.SaveAs(target); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	cells := map[uint32]bool{}
	for _, n := range wizScript(t, saved).Actions {
		if n.Opcode == 3 {
			cells[n.Value[0]] = true
		}
	}
	if len(cells) != 2 || !cells[99] || !cells[98] {
		t.Fatalf("the saved map sets cells %v, want 99 and 98", cells)
	}

	reopened := x.Editor()
	if err := reopened.Open(target); err != nil || reopened.Message() != "" {
		t.Fatalf("the reopened map: %v, note %q", err, reopened.Message())
	}
	re, sc := formHost(reopened), reopened.Document().Script
	if len(sc.Labels) != 1 || sc.Labels[93] != "Door" || sc.Cells[93] != 99 || sc.Cells[5000] != 98 {
		t.Fatalf("reopened names %v, cells %v", sc.Labels, sc.Cells)
	}
	if got, err := re.ReadDialogue("mill"); err != nil || got.Nodes[0].Replies[1].Mark != 7000 {
		t.Fatalf("the reopened once mark: %+v %v", got, err)
	}
	found := false
	for _, target := range sc.Targets[ui.ScriptVariableParameter] {
		found = found || target.Value == 93 && target.ChoiceText() == "93: Door"
	}
	if !found {
		t.Fatalf("the chooser lacks 93: Door: %+v", sc.Targets[ui.ScriptVariableParameter])
	}

	// A map made before with a variable on a cell the game writes opens as it
	// is, is named by the check, and one button's edit gives it a free cell.
	old, _, _ := scriptAddEditor(t, scriptAddLangs[0], tickRegisterMap(t, 93))
	host := formHost(old)
	re.inspector.rules = slices.DeleteFunc(slices.Clone(mapRules), func(r mapRule) bool { return r.ID != ui.RuleVariableCell })
	host.inspector.rules, host.reported = re.inspector.rules, nil
	for _, r := range re.Report() {
		t.Errorf("the check names %q", r.Text)
	}
	named := func() bool {
		for _, r := range host.Report() {
			if r.Rule == ui.RuleVariableCell && strings.Contains(r.Text, "variable 93 ") {
				return true
			}
		}
		return false
	}
	if !named() {
		t.Fatalf("the check does not name variable 93 in the game's own cell: %+v", host.Report())
	}
	if d, err := host.MoveVariables(); err != nil || d.Script.Cells[93] != 89 || named() {
		t.Fatalf("after the move: %v, cells %v", err, d.Script.Cells)
	}
	marked := "# dialogue head\n[[node]]\nid = 1\nen = \"Hi\" # note\n\n[[reply]]\nen = \"Once\"\nonce = true\nmark = 12 # keep\n"
	untouched := "# keep\n[[node]]\nid = 1\nen = \"Hi\"\n\n[[reply]]\nen = \"Always\"\n"
	moved, err := dialogueMarks(map[string][]byte{"a": []byte(marked), "b": []byte(untouched)}, func(cell uint32) uint32 {
		if cell == 12 {
			return 45
		}
		return cell
	})
	if err != nil || len(moved) != 1 || string(moved["a"]) != strings.Replace(marked, "mark = 12", "mark = 45", 1) {
		t.Fatalf("dialogueMarks: %v %q", err, moved)
	}
	onceMarkApart(t)
}

// onceMarkApart brings a variable to a once reply's number on each route: a
// reply made in the Dialog window with every number offered, the number typed
// for a new variable, and a trigger of another map. The two never share a
// cell.
func onceMarkApart(t *testing.T) {
	t.Helper()
	e, s := dialogueHost(t)
	if _, err := s.ExtendScript(); err != nil {
		t.Fatal(err)
	}
	startDialogueRow(t, e)
	dlgType(t, e, ui.DialogueLineText, "Will you help?")
	dlgAddLine(t, e, "Thank you.")
	dlgSelect(t, e, 1)
	dlgChoose(t, e, "d.after", "Reply choice")
	dlgType(t, e, "d.rt", "Yes.")
	dlgChoose(t, e, "d.ronce", "Yes")
	dlgAdd(t, e, true)
	dlgChoose(t, e, "a0.item", "Set a variable")
	dlgChoose(t, e, "a0.p0", "New variable")
	acceptNewVariable(t, e, "Reward")
	dlgType(t, e, "a0.p1", "5")
	dlgApply(t, e)
	d, err := s.ReadDialogue(s.DialogueNames()[0])
	if err != nil {
		t.Fatal(err)
	}
	mark, numbers := uint32(d.Nodes[0].Replies[0].Mark), s.numbers()
	set := wizNode(t, wizScript(t, s.model.Bytes()).Actions, d.Nodes[0].Replies[0].Actions[0].ID)
	if v := numbers.number(set.Value[0]); numbers.kept[v].Label != "Reward" || set.Value[0] == numbers.cell(mark) {
		t.Fatalf("Reward is variable %d in cell %d, the once mark %d in cell %d", v, set.Value[0], mark, numbers.cell(mark))
	}
	dlgCancel(t, e)
	_ = e.Key("escape")

	wizNewTrigger(t, e, "Typed")
	wizPress(t, e, "+action", 0)
	trigChoose(t, e, wizField(t, e, "a0.item"), "Set a variable")
	trigChoose(t, e, wizField(t, e, "a0.p0"), "New variable")
	_ = e.Key("tab")
	for range 4 {
		_ = e.Key("backspace")
	}
	e.TextInput(strconv.Itoa(int(mark)))
	_ = e.Key("enter")
	taken := fmt.Sprintf(s.inspector.word("editor.variables.numbertaken"), mark)
	if !slices.Contains(e.OpenWindows(), "prompt") || e.Message() != taken {
		t.Fatalf("a new variable takes the once mark's number %d: %q, note %q", mark, e.OpenWindows(), e.Message())
	}
	if _, err := s.LabelVariable(mark, mark, "Door"); err == nil || err.Error() != taken {
		t.Fatalf("the variable table takes the once mark's number: %v", err)
	}

	other, _ := openGoalMap(t, registerMap(t))
	from := formHost(other)
	if _, err := from.LabelVariable(50, 50, "Door"); err != nil {
		t.Fatal(err)
	}
	_, to := dialogueHost(t)
	talk := twoNodeDialogue()
	talk.Nodes[0].Replies[1].Mark = 50
	if _, err := to.WriteDialogue("mill", talk); err != nil {
		t.Fatal(err)
	}
	file, vars := string(to.workspace.Dialogues["mill"]), numbersOf(from.model, from.workspace)
	doc, _, err := to.copyTrigger(0, &triggerSource{host: from, model: numberedModel(from.model, vars), vars: vars,
		rename: func(bool, *alm.ScriptNode) error { return nil }})
	if err != nil {
		t.Fatal(err)
	}
	if held := string(to.workspace.Dialogues["mill"]); held != file || !strings.Contains(held, "50") || doc.Script.Labels[50] != "Door" || doc.Script.Cells[50] == 50 {
		t.Fatalf("the pasted variable 50 is %q in cell %d, the reply's file\n%s", doc.Script.Labels[50], doc.Script.Cells[50], held)
	}
}

func TestCopiedOnceRepliesKeepTheirOwnMarks(t *testing.T) {
	e, _ := openGoalMap(t, registerMap(t))
	s := formHost(e)
	if _, err := s.LabelVariable(98, 98, "Kept"); err != nil {
		t.Fatal(err)
	}
	next, ok := s.numbers().fresh(nil)
	if !ok || next == 98 || !s.numbers().has(98) {
		t.Fatalf("the next new variable is %d, %v; 98 is in use: %v", next, ok, s.numbers().has(98))
	}
	set := setVariableNode(next, 1)
	sc := alm.Script{Actions: []alm.ScriptNode{{ID: 1, Opcode: set.Opcode, Type: set.Types, Value: set.Values}}}
	d := ui.DialogueData{Nodes: []ui.DialogueNodeData{{Replies: []ui.DialogueReplyData{
		{Once: true, Mark: 98}, {Once: true, Mark: int(next)},
	}}}}
	c := &dialogueCopier{s: s, marks: map[int]int{}, given: map[uint32]bool{}}
	c.ownMarks(sc, d)
	if r := d.Nodes[0].Replies; r[0].Mark == r[1].Mark || r[1].Mark != int(next) {
		t.Fatalf("the copied replies have the marks %d and %d, the script's variable is %d", r[0].Mark, r[1].Mark, next)
	}
}
