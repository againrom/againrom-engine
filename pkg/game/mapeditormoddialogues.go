package game

import (
	"errors"
	"fmt"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// dialoguesHold is whether the mod window's Dialogues page shows: a map is
// open in a mod's project.
func (s *mapInspectionEdits) dialoguesHold() bool {
	return s.model != nil && s.modPageHolds()
}

// dialoguesPage is the Dialogues page row, shown only while a map is open.
func dialoguesPage(r workspaceScope) workspaceScope {
	r.holds = (*mapInspectionEdits).dialoguesHold
	return r
}

// dialoguesFields is the Dialogues page: one row for each dialogue of the
// open map with its nodes and the triggers that start it and an Open button,
// then the New dialogue button.
func (s *mapInspectionEdits) dialoguesFields() []ui.InspectionField {
	if !s.dialoguesHold() {
		return nil
	}
	x := s.inspector
	var out []ui.InspectionField
	held := s.dialogueHeld()
	refs := s.references(s.workspace)
	for _, name := range s.DialogueNames() {
		nodes, first := 0, ""
		rel := mod.MissionPlace{Map: s.ownMap()}.Dialogs() + "/" + name + ".toml"
		if f, err := refs.read(rel, held[name], true).parseDialogue(); err == nil {
			nodes = len(f.Nodes)
			if nodes > 0 && f.Nodes[0].Speaks {
				first = " " + fmt.Sprintf(x.word("editor.dialogues.speaker"), f.Nodes[0].Speaker)
			}
		}
		users := s.DialogueUsers(name)
		used := x.word("editor.dialogues.unused")
		if len(users) > 0 {
			names := make([]string, len(users))
			for i, u := range users {
				names[i] = u.Trigger
			}
			used = fmt.Sprintf(x.word("editor.dialogues.users"), strings.Join(names, ", "))
		}
		out = append(out,
			ui.InspectionField{Key: ui.DialogueInfoKey + name, Label: name, Text: true, ReadOnly: true, Group: x.word("editor.mod.dialogues"),
				TextValue: fmt.Sprintf(x.word("editor.dialogues.summary"), nodes, used) + first},
			ui.InspectionField{Key: ui.DialogueOpenKey + name, Label: x.word("editor.dialogues.open"), Action: true, Column: 1, Of: ui.DialogueInfoKey + name})
	}
	if len(out) == 0 {
		out = append(out, ui.InspectionField{Key: ui.DialogueNoneKey, Text: true, ReadOnly: true, TextValue: x.word("editor.dialogues.none")})
	}
	return append(out, ui.InspectionField{Key: ui.DialogueNewKey, Label: x.word("editor.dialogues.new"), Action: true})
}

// dialoguesGate refuses a save while a dialogue file breaks a check or an
// interactive action starts a dialogue that has no file.
func (s *mapInspectionEdits) dialoguesGate() error {
	x := s.inspector
	for _, name := range s.DialogueNames() {
		d, err := s.ReadDialogue(name)
		if err != nil {
			return wordErr("editor.dialogue.err.save", name, err.Error())
		}
		for _, i := range s.DialogueIssues(d) {
			return wordErr("editor.dialogue.err.save", name, ui.IssueText(x.word, i))
		}
	}
	if s.model == nil {
		return nil
	}
	for _, f := range s.Report() {
		if f.Rule == ruleDialogueFile {
			if f.Kind == ui.KindAction {
				if _, sc, err := wizardScript(s.model); err == nil && f.Index >= 0 && f.Index < len(sc.Actions) {
					return wordErr("editor.dialogue.err.nofile", sc.Actions[f.Index].Label)
				}
			}
			return errors.New(f.Text)
		}
	}
	return nil
}

// setDialoguesField takes no value: the page's buttons open the dialogue
// window, which the editor itself shows.
func (s *mapInspectionEdits) setDialoguesField(string, string) (*ui.InspectionDocument, error) {
	return nil, nil
}
