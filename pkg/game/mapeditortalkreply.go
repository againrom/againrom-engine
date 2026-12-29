package game

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// talkReplyRow is the reply of a town talk t in the form its editor works
// on: its conditions as an offer row's when list, which the Towns page's
// condition fields edit, and its changes to globals.
func talkReplyRow(t ui.DialogueTalkReply) (town.OfferRow, []mod.DialogueGlobal, error) {
	var row town.OfferRow
	r, err := mod.ReadReplyLists(t.When, t.Set)
	if err != nil {
		return row, nil, err
	}
	var when []town.OfferCondition
	for _, c := range r.When {
		when = append(when, c.OfferCondition())
	}
	row.State(town.FormWhen, when...)
	return row, r.Set, nil
}

// TalkReplyFields are the fields of a town talk's reply: whether it takes the
// mission of the talk's row, each condition by the Towns page's fields under
// when.N, each change to a global under set.N, and the choices that add one.
func (f modTalkFolder) TalkReplyFields(t ui.DialogueTalkReply) []ui.InspectionField {
	s, x := f.s, f.s.inspector
	take := ui.InspectionField{Key: "take", Label: x.word("editor.talkreply.take"), Meaning: x.word("editor.talkreply.take.help"),
		Choices: []ui.InspectionChoice{x.wordChoice(0, "editor.dialogue.once.no"), x.wordChoice(1, "editor.dialogue.once.yes")}}
	if t.Take {
		take.Value = 1
	}
	out := []ui.InspectionField{take}
	row, set, err := talkReplyRow(t)
	if err != nil || s.workspace == nil || s.workspace.Project == nil {
		return out
	}
	when, conditions := s.offerRecord(s.workspace, row, town.OfferKey{}, nil), offerWhenRow()
	when.open(&conditions, "")
	out = append(out, conditions.show(when)...)
	out = append(out, ui.InspectionField{Key: "addwhen", Label: x.word("editor.towns.when.add"), Meaning: x.word("editor.talkreply.when.help"),
		Choices: append([]ui.InspectionChoice{x.wordChoice(0, "editor.towns.when.add.choose")}, s.conditionKindChoices()...)})
	declared := x.modGlobalList(s.workspace)
	globals := func(id int32) []ui.InspectionChoice {
		var list []ui.InspectionChoice
		for _, g := range declared {
			list = append(list, x.textChoice(int64(g.ID), g.Name))
		}
		if id != 0 && !slices.ContainsFunc(declared, func(g mod.Global) bool { return g.ID == id }) {
			list = append(list, x.textChoice(int64(id), fmt.Sprintf(x.word("editor.handout.global.missing"), id)))
		}
		return list
	}
	for i, g := range set {
		prefix := "set." + strconv.Itoa(i+1) + "."
		how := int64(0)
		if g.Add {
			how = 1
		}
		value := workspaceText(prefix+"value", x.word("editor.handout.global.value"), strconv.Itoa(int(g.Value)))
		out = append(out,
			ui.InspectionField{Key: prefix + "global", Label: fmt.Sprintf(x.word("editor.talkreply.set.global"), i+1), Meaning: x.word("editor.talkreply.set.help"),
				Value: int64(g.ID), Choices: globals(g.ID)},
			ui.InspectionField{Key: prefix + "how", Label: x.word("editor.talkreply.set.how"), Value: how,
				Choices: x.wordChoices("editor.talkreply.set.how.set", "editor.talkreply.set.how.add")},
			value,
			ui.InspectionField{Key: prefix + ui.TalkReplyRemove, Action: true, Column: 1})
	}
	return append(out, ui.InspectionField{Key: "addset", Label: x.word("editor.talkreply.set.add"), Meaning: x.word("editor.talkreply.set.help"),
		Choices: append([]ui.InspectionChoice{x.wordChoice(0, "editor.talkreply.set.add.choose")}, globals(0)...)})
}

// SetTalkReply is the reply t of a town talk with field key of
// TalkReplyFields set to value.
func (f modTalkFolder) SetTalkReply(t ui.DialogueTalkReply, key, value string) (_ ui.DialogueTalkReply, said error) {
	s := f.s
	defer s.worded(&said)
	value = strings.TrimSpace(value)
	row, set, err := talkReplyRow(t)
	if err != nil {
		return t, err
	}
	number := func(low int) (int, error) {
		n, err := strconv.ParseInt(value, 10, 32)
		if err != nil || int(n) < low {
			return 0, wordErr("editor.handout.global.err.number")
		}
		return int(n), nil
	}
	group, rest, _ := strings.Cut(key, ".")
	switch group {
	case "take":
		t.Take = value == "1"
		return t, nil
	case "addwhen":
		if value == "" || value == "0" {
			return t, nil
		}
		c, err := s.newCondition(s.workspace, row, value)
		if err != nil {
			return t, err
		}
		row.State(town.FormWhen, append(row.Stated(town.FormWhen), c)...)
	case "when":
		if row, err = s.editHandout(s.workspace, row, town.OfferKey{}, nil, "when."+rest, value); err != nil {
			return t, err
		}
	case "addset":
		id, err := number(0)
		if err != nil || id == 0 {
			return t, err
		}
		set = append(set, mod.DialogueGlobal{ID: int32(id)})
	case "set":
		at, field, _ := strings.Cut(rest, ".")
		i, err := strconv.Atoi(at)
		if err != nil || i < 1 || i > len(set) {
			return t, wordErr("editor.towns.err.gone")
		}
		g := &set[i-1]
		switch field {
		case ui.TalkReplyRemove:
			set = slices.Delete(set, i-1, i)
		case "global":
			n, err := number(mod.FirstGlobal)
			if err != nil {
				return t, err
			}
			g.ID = int32(n)
		case "how":
			g.Add = value == "1"
		case "value":
			n, err := number(-1 << 31)
			if err != nil {
				return t, err
			}
			g.Value = int32(n)
		default:
			return t, wordErr("editor.towns.err.gone")
		}
	default:
		return t, wordErr("editor.towns.err.gone")
	}
	r := mod.DialogueReply{Take: t.Take, Set: set}
	for _, c := range row.Stated(town.FormWhen) {
		c.Form = ""
		r.When = append(r.When, mod.DialogueCondition{Offer: c})
	}
	next := talkReplyData(r)
	// The file's reader refuses a list too long for it, in its words.
	if _, _, err := talkReplyRow(next); err != nil {
		return t, err
	}
	return next, nil
}
