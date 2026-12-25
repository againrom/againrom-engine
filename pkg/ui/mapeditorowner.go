package ui

import (
	"fmt"
	"slices"
)

// ownerAsk opens the question which player records go to: the units and
// structures among refs, whoever owns each now.
func (e *MapEditor) ownerAsk(refs []RecordRef) {
	h, ok := e.addHost()
	if !ok {
		e.noteSelection(e.word("editor.selection.nohost"), nil)
		return
	}
	owned := slices.DeleteFunc(slices.Clone(refs), func(r RecordRef) bool { return !recordKinds[r.Kind].owned })
	if len(owned) == 0 {
		e.noteSelection(e.word("editor.owner.none"), nil)
		return
	}
	// The list stands on the player a new record of the first one's kind gets.
	offer, _ := e.addOffer(h, &addRun{kind: owned[0].Kind, steps: []addStep{addOwner}}, 0)
	p := &groupPrompt{units: owned}
	rows, at := make([]PickerRow, len(offer.Choices)), 0
	for k, c := range offer.Choices {
		rows[k] = PickerRow{Text: c.Label, Also: c.Also, Choosable: true}
		p.groups = append(p.groups, int(c.Value))
		if c.Value == offer.Value {
			at = k
		}
	}
	p.list = NewPicker(rows).SetWindow(min(groupListRows, max(1, len(rows))))
	p.list.Select(at)
	e.leave(leaveDrag | leavePick)
	e.openPrompt(editorPrompt{kind: promptToOwner, group: p})
}

// ownerSpec is the question as data.
func (e *MapEditor) ownerSpec() popupSpec {
	p := e.prompt.group
	buildings := 0
	for _, r := range p.units {
		if r.Kind == KindStructure {
			buildings++
		}
	}
	notes := []string{fmt.Sprintf(e.word("editor.owner.text"), buildings, len(p.units)-buildings)}
	if p.list.Len() == 0 {
		notes = []string{e.word("editor.owner.noplayers")}
	}
	return e.questionSpec(question{title: e.word("editor.owner.title"), list: p.list, listRows: min(groupListRows, max(1, p.list.Len())),
		notes: notes, state: true,
		buttons: []string{e.word("editor.button.ok"), e.word("editor.button.cancel")}, disabled: []bool{p.list.Len() == 0, false}})
}

// ownerChosen gives the records to the highlighted player as one edit and one
// undo step; a refusal changes nothing and says why. Breaking a group a
// trigger names asks first.
func (e *MapEditor) ownerChosen() {
	p := e.prompt.group
	k := p.list.Selection()
	if k < 0 || k >= len(p.groups) {
		return
	}
	owner, name := p.groups[k], p.list.Rows()[k].Text
	e.leave(leavePrompt)
	if warn := e.groupsGivenAway(p.units, owner); len(warn) > 0 {
		e.openPrompt(editorPrompt{kind: promptGroupWarn, group: &groupPrompt{units: p.units, player: owner, give: name, warn: warn}})
		return
	}
	e.giveTo(p.units, owner, name)
}

// groupsGivenAway are the groups a trigger names that giving units to owner
// breaks. A group of its owner's own is left with no unit; a group of the map
// goes along whole, and is broken when only a part of it goes.
func (e *MapEditor) groupsGivenAway(units []RecordRef, owner int) []groupWarning {
	at := e.recordIndex()
	moving := slices.DeleteFunc(slices.Clone(units), func(r RecordRef) bool {
		i, ok := at[r]
		return !ok || r.Kind != KindUnit || e.doc.Records[i].Player == owner
	})
	if e.groupScope().ownerMask != 0 {
		return e.groupEmptied(moving, -1)
	}
	goingAt := make(map[int]bool, len(moving))
	for _, r := range moving {
		goingAt[at[r]] = true
	}
	var out []groupWarning
	usersOf := e.groupUsersOf()
	for _, g := range e.groups() {
		goes := 0
		for _, id := range g.members {
			if goingAt[id] {
				goes++
			}
		}
		if goes == 0 || goes == len(g.members) {
			continue
		}
		if users := usersOf(g.group); len(users) > 0 {
			out = append(out, groupWarning{group: g.group, player: g.player, users: users})
		}
	}
	return out
}

// giveTo gives the records to player owner, whom the list calls name.
func (e *MapEditor) giveTo(units []RecordRef, owner int, name string) {
	value := int64(owner)
	if _, err := e.commandApplyToRecords(recordsApply{Refs: units, Fields: []fieldArgs{{Key: "owner", Value: &value}}}); err != nil {
		e.noteSelection(err.Error(), nil)
		return
	}
	e.noteSelection(fmt.Sprintf(e.word("editor.owner.given"), name, len(units)), nil)
}
