package game

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// adjustmentsRows is the Character adjustments page as rows: each adjustment
// of the mod's missions, by its mission key and place, written whole.
var adjustmentsRows = pageRows{
	kinds: []pageKind{{name: "adjust", parts: 2, ids: func(s *mapInspectionEdits, _ mod.Data) []string {
		project, err := s.projectOrOpen()
		if err != nil || project == nil {
			return nil
		}
		var ids []string
		for _, m := range project.Missions {
			if m.Off || m.Key == "" {
				continue
			}
			for i := range m.Adjust {
				ids = append(ids, m.Key+"."+strconv.Itoa(i))
			}
		}
		return ids
	}}},
	draft: (*mapInspectionEdits).adjustmentsDraft,
	files: heldFiles(),
}

// adjustmentCharacter is the shown name of the character an adjustment names:
// the main hero's word, a catalog character's name, else its key.
func (s *mapInspectionEdits) adjustmentCharacter(key string) string {
	x := s.inspector
	if key == mod.PartyHero {
		return x.word("editor.testparty.hero")
	}
	for _, c := range s.modCharacters() {
		if c.Key == key && c.Name != "" {
			return x.inspectionUTF8(c.Name)
		}
	}
	return key
}

// adjustmentsFields is W's Character adjustments page: each mission's
// adjust table, the Missions page's table (rowTableFields) taken by the
// mission's key, without the buttons that add, remove or move a row.
func (s *mapInspectionEdits) adjustmentsFields() []ui.InspectionField {
	x := s.inspector
	if !s.modPageHolds() {
		return nil
	}
	project, err := s.projectOrOpen()
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	name, t, _ := missionRowTableOf("adjust.0.character")
	word := "editor.adjustments.character"
	t.label = word
	var out []ui.InspectionField
	for _, m := range project.Missions {
		if m.Off || m.Key == "" {
			continue
		}
		table := name + "." + m.Key
		for _, f := range s.rowTableFields(table, t, &editorPackageSpec{Adjust: m.Adjust}) {
			row, _, _ := strings.Cut(strings.TrimPrefix(f.Key, table+"."), ".")
			at, err := strconv.Atoi(row)
			if err != nil || f.Action {
				continue
			}
			f.Group = fmt.Sprintf(x.word("editor.adjustments.head"), s.missionLabel(project, m.Number), s.adjustmentCharacter(m.Adjust[at].Character))
			out = append(out, f)
		}
	}
	return out
}

// setAdjustmentsField makes one edit of the Character adjustments page a
// draft step.
func (s *mapInspectionEdits) setAdjustmentsField(key, value string) (*ui.InspectionDocument, error) {
	return s.modPageEdit(key, value, func(key, value string) (*ui.InspectionDocument, error) {
		return s.editKind(func(k kindFiles) error { return s.adjustmentsDraft(k, key, value) })
	})
}

// adjustmentsDraft is the Character adjustments page's edit of key to value
// in the draft step k.
func (s *mapInspectionEdits) adjustmentsDraft(k kindFiles, key, value string) error {
	return s.editAdjustmentField(k.w, key, value)
}

// editAdjustmentField edits the adjustment the page's key names in the
// workspace w through the Missions page's table edit (editRowTable): the selected mission's adjustment lives in its package spec,
// which the workspace sync writes back into the project.
func (s *mapInspectionEdits) editAdjustmentField(w *editorWorkspaceState, key, value string) error {
	x := s.inspector
	kind, id, field, ok := modRowIDs(key, 2)
	mission, place, cut := strings.Cut(id, ".")
	index, err := strconv.Atoi(place)
	if !ok || kind != "adjust" || field == "" || !cut || err != nil || index < 0 || w == nil || w.Project == nil {
		return errors.New(x.word("editor.mod.err.noadjust"))
	}
	for i := range w.Project.Missions {
		m := &w.Project.Missions[i]
		if m.Off || m.Key != mission {
			continue
		}
		list := m.Adjust
		if w.Project.Selected == i {
			list = w.Package.Adjust
		}
		if index >= len(list) {
			return errors.New(x.word("editor.mod.err.noadjust"))
		}
		p := &editorPackageSpec{Adjust: list}
		if err := s.editRowTable(p, "adjust."+place+"."+field, value); err != nil {
			return err
		}
		if w.Project.Selected == i {
			w.Package.Adjust = p.Adjust
		} else {
			m.Adjust = p.Adjust
		}
		return nil
	}
	return errors.New(x.word("editor.mod.err.noadjust"))
}
