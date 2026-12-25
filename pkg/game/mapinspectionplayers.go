package game

import (
	"fmt"

	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

func (s *mapInspectionEdits) AddPlayer() (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	return s.change(func(m *mapedit.Editor) (bool, error) {
		rec, err := m.NewPlayerRecord()
		if err != nil {
			return false, err
		}
		at, err := m.Place(mapedit.KindPlayer, rec)
		if err == nil {
			err = m.SetTextField(mapedit.KindPlayer, at, "name", fmt.Sprintf(s.inspector.word("editor.player.newname"), at+1))
		}
		return err == nil, err
	})
}

func (s *mapInspectionEdits) SetTextField(kind ui.RecordKind, index int, key, value string) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	k, err := editKind(kind)
	if err != nil {
		return nil, err
	}
	return s.change(func(m *mapedit.Editor) (bool, error) {
		if named, ok := placedNameOf(k, key); ok {
			return s.setPlacedName(m, named, index, value)
		}
		return setTextFieldOn(m, k, index, key, value)
	})
}

// setTextFieldOn sets one text field on the model m.
func setTextFieldOn(m *mapedit.Editor, k mapedit.Kind, index int, key, value string) (bool, error) {
	old, err := m.TextFieldValue(k, index, key)
	if err != nil || old == value {
		return false, err
	}
	err = m.SetTextField(k, index, key, value)
	return err == nil, err
}

// playerNote is the reason line of a player's read-only words.
func (x *MapInspector) playerNote() ui.InspectionField {
	return ui.InspectionField{Key: "note", ReadOnly: true, Lines: []ui.InspectionLine{
		{Text: x.word("editor.player.note.head"), Role: "heading"}, {Text: x.word("editor.player.note.text")}}}
}

func inspectionPlayer(model *mapedit.Editor, index int, name string) ui.InspectionRecord {
	r := ui.InspectionRecord{Kind: ui.KindPlayer, Section: 5, Index: index, Label: fmt.Sprintf("%d: %s", index+1, name)}
	fields, err := model.Fields(mapedit.KindPlayer, index)
	if err != nil {
		r.Warning = err.Error()
		return r
	}
	for _, f := range fields {
		if f.Text != nil {
			continue
		}
		v, err := model.FieldValue(mapedit.KindPlayer, index, f.Key)
		if err != nil {
			r.Warning = err.Error()
			continue
		}
		r.Details = append(r.Details, fmt.Sprintf("%s: %d", f.Label, v))
	}
	return r
}
