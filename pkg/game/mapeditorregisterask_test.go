package game

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/base"
	"againrom/pkg/mapedit"
	"againrom/pkg/render/text"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// registerMap is an original map whose variable 50 sits on the register the
// next check takes, with 50 checks in the script; trigger "T" tests checks
// 1 and 2.
func registerMap(t *testing.T) []byte {
	t.Helper()
	conditions := make([]scriptNode, 50)
	for i := range conditions {
		conditions[i] = scriptNode{label: "Constant", opcode: 0x10002, id: uint32(i + 1), tags: []uint32{kInt}, values: []uint32{uint32(i % 2)}}
	}
	actions := []scriptNode{
		{label: "set", opcode: 3, id: 1, tags: []uint32{kInt, kInt}, values: []uint32{50, 1}},
		{label: "win", opcode: 4, id: 2},
	}
	return synth.ALM(synth.ALMOptions{Width: 40, Height: 40, Type7Payload: goalScript(actions, conditions,
		[]goalTrigger{{name: "T", left: 1, right: 2, actions: []uint32{1}}})})
}

// A condition list that grows over a variable's cell moves the variable to a
// free one: the trigger's action and a dialogue's once mark follow it in the
// same edit, the numbers stay, and one undo brings both back.
func TestAConditionThatTakesAVariablesCellMovesTheVariable(t *testing.T) {
	const once = 51 // the once mark, on the cell after the variable's
	newCheck := func(of uint32) ui.WizardNode {
		return ui.WizardNode{Opcode: 19, Types: [10]uint32{1}, Values: [10]uint32{of}}
	}
	for _, c := range []struct {
		name string
		edit func(s *mapInspectionEdits) (*ui.InspectionDocument, error)
	}{
		{"trigger copy", func(s *mapInspectionEdits) (*ui.InspectionDocument, error) { return s.CopyTrigger(0) }},
		{"trigger wizard", func(s *mapInspectionEdits) (*ui.InspectionDocument, error) {
			return s.WriteTrigger(ui.WizardTrigger{Index: 0, Pairs: []ui.WizardPair{{Left: ui.WizardNode{ID: 1, Keep: true}, Right: ui.WizardNode{ID: 2, Keep: true}}, {Left: newCheck(3), Right: newCheck(4)}}, Actions: []ui.WizardNode{{ID: 1, Keep: true}}})
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, _ := openGoalMap(t, registerMap(t))
			s := formHost(e)
			talk := twoNodeDialogue()
			talk.Nodes[0].Replies[0].Actions = nil
			talk.Nodes[0].Replies[1].Mark = once
			if _, err := s.WriteDialogue("mill", talk); err != nil {
				t.Fatal(err)
			}
			before, file := bytes.Clone(s.model.Bytes()), string(s.workspace.Dialogues["mill"])
			d, err := c.edit(s)
			if err != nil {
				t.Fatal(err)
			}
			cells := func(what string, moved bool) {
				t.Helper()
				sc := wizScript(t, s.model.Bytes())
				cell := wizNode(t, sc.Actions, 1).Value[0]
				read, err := s.ReadDialogue("mill")
				if err != nil || read.Nodes[0].Replies[1].Mark != once {
					t.Fatalf("%s: the once mark reads %+v, %v", what, read, err)
				}
				mark := s.numbers().cell(once)
				if held := string(s.workspace.Dialogues["mill"]); (held != file) != moved || !strings.Contains(held, strconv.Itoa(int(mark))) {
					t.Fatalf("%s: the dialogue file holds, for cell %d, %s", what, mark, held)
				}
				if (cell != 50) != moved || moved && (cell < uint32(len(sc.Conditions)) || mark < uint32(len(sc.Conditions))) {
					t.Fatalf("%s: variable 50 in cell %d, the mark in cell %d of %d conditions", what, cell, mark, len(sc.Conditions))
				}
			}
			cells("after the edit", true)
			if d.Script.Actions[0].Values[0] != 50 || d.Script.Cells[50] == 50 {
				t.Fatalf("the action shows variable %d, the cells %v", d.Script.Actions[0].Values[0], d.Script.Cells)
			}
			if _, err := s.Undo(); err != nil || !bytes.Equal(s.model.Bytes(), before) {
				t.Fatalf("one undo leaves other map bytes: %v", err)
			}
			cells("after one undo", false)
		})
	}
}

// isFormNeeded reports whether err is the question to extend the map.
func isFormNeeded(err error) bool {
	var need *ui.ScriptFormNeeded
	return errors.As(err, &need)
}

// A lifted limit asks with the game's own words, not the library's; the
// bare limit is worded in mapeditorhostwords_test.go.
func TestFormQuestionCarriesOnlyTheGamesOwnWords(t *testing.T) {
	e, _ := openGoalMap(t, registerMap(t))
	m := formHost(e).model
	limit := &mapedit.ScriptLimitError{Limit: mapedit.LimitPairs, Max: 3, Got: 4}
	var need *ui.ScriptFormNeeded
	if !errors.As(formNeeded(m, lifted(limit, "own words"), formHost(e).inspector.word), &need) || need.Why != "own words" {
		t.Fatalf("a lifted limit asks with %+v", need)
	}
}

// A Russian editor's trigger-count question carries the refusal in Russian.
func TestFormQuestionForTheTriggerCountIsInTheEditorsLanguage(t *testing.T) {
	for _, c := range []struct {
		profile base.Profile
		sel     int
	}{{base.Profile{Language: "english"}, 0}, {base.Profile{Language: "russian"}, text.SelectorConverting}} {
		x := heroLabelInspector(t, c.profile, c.sel)
		e := openHeroLabelMap(t, x, formMap(t, 1000))
		_, err := formHost(e).AddScript(ui.KindTrigger)
		var need *ui.ScriptFormNeeded
		want := fmt.Sprintf(words.For(c.profile.Language).Text("editor.script.triggersfull"), 1000)
		if !errors.As(err, &need) || need.Why != want {
			t.Fatalf("%s: the question reads %v, want %q", c.profile.Language, err, want)
		}
	}
}

// A Russian editor's question for a condition past the 93 check registers
// before the pass count carries the refusal in Russian, an English one in English.
func TestFormQuestionForTheChecksIsInTheEditorsLanguage(t *testing.T) {
	conditions := make([]scriptNode, 100)
	for i := range conditions {
		conditions[i] = scriptNode{label: "Constant", opcode: 0x10002, id: uint32(i + 1), tags: []uint32{kInt}, values: []uint32{uint32(i % 2)}}
	}
	actions := []scriptNode{{label: "win", opcode: 4, id: 1}}
	full := synth.ALM(synth.ALMOptions{Width: 40, Height: 40, Type7Payload: goalScript(actions, conditions,
		[]goalTrigger{{name: "T", left: 1, right: 2, actions: []uint32{1}}})})
	for _, c := range []struct {
		profile base.Profile
		sel     int
	}{{base.Profile{Language: "english"}, 0}, {base.Profile{Language: "russian"}, text.SelectorConverting}} {
		x := heroLabelInspector(t, c.profile, c.sel)
		e := openHeroLabelMap(t, x, full)
		_, err := formHost(e).AddScript(ui.KindCondition)
		var need *ui.ScriptFormNeeded
		want := fmt.Sprintf(words.For(c.profile.Language).Text("editor.wizard.checksfull"), 93)
		if !errors.As(err, &need) || need.Why != want {
			t.Fatalf("%s: the question reads %v, want %q", c.profile.Language, err, want)
		}
	}
}
