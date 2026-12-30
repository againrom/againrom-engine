package game

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
)

// adjustmentsRows is the Character adjustments page: each adjustment of the
// mod's missions, by its mission key and place, written whole.
var adjustmentsRows = pageRows{files: heldFiles(), records: []pageRecords{adjustmentRecords()}}

// adjustmentRecords are the rows of the Maps page's adjust table taken by
// the mission's key. A row can add another adjustment of its character.
func adjustmentRecords() *recordKind[mod.Adjustment] {
	k := adjustTable.records("editor.adjustments.character")
	k.rows = slices.DeleteFunc(k.rows, func(f fieldRow[mod.Adjustment]) bool {
		return slices.Contains([]string{"up", "down", "remove"}, f.key)
	})
	adjustments := func(w *editorWorkspaceState, d *editorModDocument, i int) *[]mod.Adjustment {
		if w != nil && w.Project == d && d.Selected == i {
			return &w.Package.Adjust
		}
		return &d.Missions[i].Adjust
	}
	k.parts, k.gone = 2, func(string) error { return wordErr("editor.mod.err.noadjust") }
	k.ids = func(s *mapInspectionEdits, _ mod.Data) []string {
		project, err := s.projectOrOpen()
		if err != nil || project == nil {
			return nil
		}
		var ids []string
		for index, m := range project.Missions {
			if m.Off || m.Key == "" {
				continue
			}
			for i := range *adjustments(s.workspace, project, index) {
				ids = append(ids, m.Key+"."+strconv.Itoa(i))
			}
		}
		return ids
	}
	// The selected mission's adjustments live in its package spec, which the
	// workspace sync writes back into the project.
	k.list = func(at *fieldAt) *[]mod.Adjustment {
		i := at.adjustedMission()
		if i < 0 {
			return nil
		}
		w := at.k.w
		if w == nil {
			w = at.s.workspace
		}
		return adjustments(w, at.project, i)
	}
	k.head = func(at *recordAt[mod.Adjustment]) string {
		return fmt.Sprintf(at.x.word("editor.adjustments.head"), at.s.missionLabel(at.project, at.project.Missions[at.adjustedMission()].Number), at.s.adjustmentCharacter(at.r.Character)+at.x.mainHeroSuffix(at.r.MainClass, at.r.MainSex))
	}
	return k
}

// adjustedMission is the place of the mission the record's id names, -1 for
// none.
func (at *fieldAt) adjustedMission() int {
	key, _, _ := strings.Cut(at.id, ".")
	return slices.IndexFunc(at.project.Missions, func(m mod.Mission) bool { return !m.Off && m.Key == key })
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
			return c.Name
		}
	}
	return key
}
