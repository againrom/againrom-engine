package game

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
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

type dialogueUsage struct {
	files  map[string]*mod.Dialogue
	byName map[string][]ui.DialogueUser
	// others is byName without the replies of the dialogue they start.
	others      map[string][]ui.DialogueUser
	unread      error
	unreadFiles []string
	script      error
}

func (s *mapInspectionEdits) dialogueStarters() dialogueUsage {
	var uses dialogueUsage
	if s.model == nil {
		return uses
	}
	held := s.dialogueHeld()
	refs := s.references(s.workspace)
	uses.files = map[string]*mod.Dialogue{}
	for _, name := range s.DialogueNames() {
		file := refs.clipDialogue(held, name)
		d, err := file.parseDialogue()
		if err != nil {
			uses.unreadFiles = append(uses.unreadFiles, file.rel)
			if uses.unread == nil {
				uses.unread = unreadRef(file.rel, err)
			}
			continue
		}
		uses.files[name] = d
	}
	_, sc, err := wizardScript(s.model)
	if err != nil {
		uses.script = unreadRef(s.source, err)
		uses.unread = uses.script
		return uses
	}
	starts := map[uint32]string{}
	for _, a := range sc.Actions {
		if a.InteractiveMessage() {
			starts[a.ID] = a.Label
		}
	}
	if len(starts) == 0 {
		return uses
	}
	uses.byName, uses.others = map[string][]ui.DialogueUser{}, map[string][]ui.DialogueUser{}
	scriptNodeUsers(sc, uses.files, func(place scriptPlace, _ []uint32, acts []uint32) {
		group := map[string][]uint32{}
		for _, id := range acts {
			if name, ok := starts[id]; ok && !slices.Contains(group[name], id) {
				group[name] = append(group[name], id)
			}
		}
		for name, ids := range group {
			var label string
			if place.Trigger < 0 {
				label = fmt.Sprintf(s.inspector.word("editor.dialogues.reply"), place.File, place.Node, place.Reply)
			} else {
				label = sc.Triggers[place.Trigger].Name
				if label == "" {
					label = "#" + strconv.Itoa(place.Trigger+1)
				}
			}
			user := ui.DialogueUser{Trigger: label, Index: place.Trigger, Actions: ids}
			uses.byName[name] = append(uses.byName[name], user)
			if place.Trigger >= 0 || place.File != name {
				uses.others[name] = append(uses.others[name], user)
			}
		}
	})
	return uses
}

func (s *mapInspectionEdits) dialoguesFields() []ui.InspectionField {
	if !s.dialoguesHold() {
		return nil
	}
	x := s.inspector
	var out []ui.InspectionField
	uses := s.dialogueStarters()
	for _, name := range s.DialogueNames() {
		nodes, first := 0, ""
		if f := uses.files[name]; f != nil {
			nodes = len(f.Nodes)
			if nodes > 0 && f.Nodes[0].Speaks {
				first = " " + fmt.Sprintf(x.word("editor.dialogues.speaker"), f.Nodes[0].Speaker)
			}
		}
		users := uses.byName[name]
		used := x.word("editor.dialogues.unused")
		if uses.unread != nil {
			used = x.inLanguage(uses.unread).Error()
		} else if len(users) > 0 {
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
