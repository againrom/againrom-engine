package game

import (
	"fmt"
	"slices"
	"strconv"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// ModMissionPlaces are the open mod's maps as missions, in row order: each
// row's key, map, kind, number and the mission a guest follows, then each map
// no row names as a draft.
func (s *mapInspectionEdits) ModMissionPlaces() []ui.ModMissionPlace {
	d := s.project0()
	if d == nil || s.inspector.mod == nil {
		return nil
	}
	var out []ui.ModMissionPlace
	for _, m := range d.Missions {
		if !m.Off {
			out = append(out, ui.ModMissionPlace{Key: m.Key, Map: m.Map, Kind: m.Kind, Number: m.Number, After: m.After})
		}
	}
	list, _ := s.mapList(d)
	for _, e := range list {
		if e.Role() == mod.MapUnused {
			out = append(out, ui.ModMissionPlace{Map: e.Path, Kind: ui.ModMissionDraft})
		}
	}
	return out
}

// PlaceModMission gives the open mod's mission named by key, or its draft
// map named by path, the kind and place of to as one edit.
func (s *mapInspectionEdits) PlaceModMission(mission string, to ui.ModMissionPlace) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	if err := s.inspector.modReadOnly(); err != nil {
		return nil, err
	}
	return s.changeWorkspace(func(w *editorWorkspaceState) error {
		trial := *s
		trial.workspace = w
		return trial.placeModMission(w, mission, to)
	})
}

// placeModMission is the Missions page's own work on one mission: a draft
// becomes a mission through the map's make button, a row changes through
// the fields kind, number and after with the row chosen, and a row goes back
// to a draft through Remove. The chosen row stays chosen, a row keeps its
// key, and the game's mod reader checks the rows the edit leaves.
func (s *mapInspectionEdits) placeModMission(w *editorWorkspaceState, mission string, to ui.ModMissionPlace) error {
	x, d := s.inspector, w.Project
	if d == nil {
		return fmt.Errorf(x.word("editor.mod.err.mapunknown"), mission)
	}
	// held is the map the edits hold: the chosen row's, or the map no row
	// names.
	chosen, held := "", d.Loose
	if d.Selected >= 0 && d.Selected < len(d.Missions) {
		chosen, held = d.Missions[d.Selected].RowID(), d.Missions[d.Selected].Map
	}
	at := slices.IndexFunc(d.Missions, func(m mod.Mission) bool { return !m.Off && m.Key == mission })
	if at < 0 {
		if rows := missionRowsOfMap(d.Missions, mission); len(rows) == 1 {
			at = rows[0]
		}
	}
	var err error
	switch {
	case at < 0:
		list, _ := s.mapList(d)
		i := mapEntryOf(list, mission)
		if i < 0 || list[i].Role() != mod.MapUnused {
			return fmt.Errorf(x.word("editor.mod.err.mapunknown"), mission)
		}
		err = s.makeDraftMission(w, list[i].Path, to)
	case to.Kind == ui.ModMissionDraft:
		d.Selected, d.Loose = at, ""
		w.Package = modPackageSpec(d.Missions[at], w.Package)
		err = s.editModControl(w, "remove", "confirmed")
	default:
		err = s.routeMission(w, at, to)
	}
	if err != nil {
		return err
	}
	w.chooseHeldRow(chosen, held)
	_, err = s.missionDraft(w)
	return err
}

// missionRowsOfMap are the indices of the rows of map rel, a file or a path
// with {lang}, that are on.
func missionRowsOfMap(rows []mod.Mission, rel string) []int {
	var out []int
	for i, m := range rows {
		if !m.Off && m.Map != "" && (m.Map == rel || m.DeclaredMap() == rel) {
			out = append(out, i)
		}
	}
	return out
}

// makeDraftMission makes draft map rel the mission to names through the
// map's make button, then sets a guest's place as the row's fields do.
func (s *mapInspectionEdits) makeDraftMission(w *editorWorkspaceState, rel string, to ui.ModMissionPlace) error {
	switch to.Kind {
	case ui.ModMissionDraft:
		return nil
	case mod.MissionReplace:
		return s.makeMission(w, strconv.Itoa(to.Number)+"|"+rel)
	}
	if err := s.makeMission(w, rel); err != nil {
		return err
	}
	at := missionRowsOfMap(w.Project.Missions, rel)
	if len(at) == 0 {
		return fmt.Errorf(s.inspector.word("editor.mod.err.mapunknown"), rel)
	}
	return s.routeMission(w, at[len(at)-1], ui.ModMissionPlace{Kind: mod.MissionGuest, After: to.After, Number: to.Number})
}

// routeMission sets row at's kind, then the number it replaces or runs as
// and the mission a guest follows, through the Missions page's fields with
// the row chosen; each field's edit reaches the row before the next.
func (s *mapInspectionEdits) routeMission(w *editorWorkspaceState, at int, to ui.ModMissionPlace) error {
	d := w.Project
	d.Selected, d.Loose = at, ""
	w.Package = modPackageSpec(d.Missions[at], w.Package)
	var fields [][2]string
	if to.Kind != d.Missions[at].Kind {
		fields = append(fields, [2]string{"kind", to.Kind})
	}
	if to.After != 0 {
		fields = append(fields, [2]string{"after", strconv.Itoa(to.After)})
	}
	if to.Number != 0 {
		fields = append(fields, [2]string{"number", strconv.Itoa(to.Number)})
	}
	// The held dialogues belong to the open map, whose row is not the one
	// chosen here: the sync writes the row alone and leaves its folder be.
	held := w.Dialogues
	w.Dialogues = nil
	defer func() { w.Dialogues = held }()
	for _, f := range fields {
		if err := s.editPackageField(w, f[0], f[1]); err != nil {
			return err
		}
		s.syncModDocument(w, w.Pages, w.Labels, false)
	}
	return nil
}

// chooseHeldRow chooses again the row of id that held map held before the edit.
// A row the edit took away leaves held as the map no row names, and a map no
// row named that the edit made a mission is chosen as that row, as Make
// mission chooses it.
func (w *editorWorkspaceState) chooseHeldRow(id, held string) {
	d := w.Project
	d.Selected, d.Loose = -1, held
	at := slices.IndexFunc(d.Missions, func(m mod.Mission) bool { return !m.Off && id != "" && m.RowID() == id })
	if id == "" && held != "" {
		if rows := missionRowsOfMap(d.Missions, held); len(rows) == 1 {
			at = rows[0]
		}
	}
	if at >= 0 {
		d.Selected, d.Loose = at, ""
		w.Package = modPackageSpec(d.Missions[at], w.Package)
	}
}
