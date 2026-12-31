package game

import (
	"slices"
	"strconv"

	"againrom/pkg/mod"
	"againrom/pkg/town"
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
		if m.Off {
			continue
		}
		p := ui.ModMissionPlace{Key: m.Key, Map: m.Map, Kind: m.Kind, Number: m.Number, After: m.After, Title: m.Title,
			Landing: missionLanding(m), Guest: m.Guest, Chapter: m.Chapter, Gold: m.Gold, Class: m.Class, Sex: m.Sex}
		if m.AutoGetMission != nil {
			next := *m.AutoGetMission
			p.Successor = &next
		}
		for _, l := range m.Links {
			p.Links = append(p.Links, ui.ModHeroLink(l))
		}
		for _, g := range m.Party {
			p.Party = append(p.Party, ui.ModPartyMember{Character: g.Character, MainClass: g.MainClass, MainSex: g.MainSex, Hero: g.Hero, Level: g.Level})
		}
		for _, a := range m.Adjust {
			r := ui.ModAdjustment{Character: a.Character, MainClass: a.MainClass, MainSex: a.MainSex, Hero: a.Character == mod.PartyHero, Wear: slices.Clone(a.Wear), Pack: slices.Clone(a.Pack)}
			if r.Hero {
				r.Character = ""
			}
			for _, key := range adjustNumberKeys() {
				if v, _ := a.Number(key); v.On {
					r.Numbers = append(r.Numbers, ui.ModAdjustNumber{Key: key, Value: v.String()})
				}
			}
			p.Adjust = append(p.Adjust, r)
		}
		p.Passage, p.BriefingScreen, p.RoadFrom = m.Passage, m.BriefingScreen, m.RoadFrom
		if mp := m.MapPoint; mp != nil {
			at := modMapPoint(*mp)
			p.MapPoint = &at
		}
		out = append(out, p)
	}
	list, _ := s.mapList(d)
	for _, e := range list {
		if e.Role() == mod.MapUnused {
			out = append(out, ui.ModMissionPlace{Map: e.Path, Kind: ui.ModMissionDraft})
		}
	}
	return out
}

func (s *mapInspectionEdits) ModMissionFields(mission string) []ui.InspectionField {
	d := s.project0()
	if d == nil {
		return nil
	}
	at := missionRowNamed(d, mission)
	if at < 0 {
		return nil
	}
	w, project := *s.workspace, *d
	project.Selected, project.Loose = at, ""
	w.Project, w.Package = &project, modPackageSpec(d.Missions[at], w.Package)
	return s.editsOver(&w).missionFields(&w, &w.Package)
}

// PlaceModMission gives the open mod's mission named by key, or its draft
// map named by path, the kind and place of to as one edit.
func (s *mapInspectionEdits) PlaceModMission(mission string, to ui.ModMissionPlace) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	return s.changeWorkspace(func(w *editorWorkspaceState) error {
		trial := s.editsOver(w)
		return trial.placeModMission(w, mission, to)
	})
}

// editsOver is s working on the draft w: its campaign is read from w, not
// from the flow s keeps for the workspace before the edit.
func (s *mapInspectionEdits) editsOver(w *editorWorkspaceState) *mapInspectionEdits {
	trial := *s
	trial.workspace, trial.draftFlow, trial.pageShown = w, nil, ""
	return &trial
}

// placeModMission is the Maps page's own work on one mission: a draft
// becomes a mission through the map's make button, a row changes through
// the fields kind, number and after with the row chosen, and a row goes back
// to a draft through Remove. The chosen row stays chosen, a row keeps its
// key, and the game's mod reader checks the rows the edit leaves.
func (s *mapInspectionEdits) placeModMission(w *editorWorkspaceState, mission string, to ui.ModMissionPlace) error {
	return s.keepChosenRow(w, func(d *editorModDocument) error {
		at := missionRowNamed(d, mission)
		var err error
		switch {
		case at < 0:
			list, _ := s.mapList(d)
			i := mapEntryOf(list, mission)
			if i < 0 || list[i].Role() != mod.MapUnused {
				return wordErr("editor.mod.err.mapunknown", mission)
			}
			mission = list[i].Path
			if to.Kind == mod.MissionCampaign {
				err = s.placeInChain(w, 0, mission, to)
			} else {
				err = s.makeDraftMission(w, mission, to)
			}
		case to.Kind == ui.ModMissionDraft:
			return s.writeMissionRow(w, at, []ui.ModField{{Key: "remove", Value: "confirmed"}})
		case to.Kind == mod.MissionCampaign:
			err = s.placeInChain(w, d.Missions[at].Number, "", to)
		default:
			err = s.routeMission(w, at, to)
		}
		if err != nil || len(to.Fields) == 0 {
			return err
		}
		return s.writeMissionRow(w, missionRowNamed(d, mission), to.Fields)
	})
}

// placeInChain puts mission old, or the draft map rel when old is 0, into
// the campaign chain after mission to.After as the Graph page's place field
// does: the rows' AutoGetMission lead to.After's win to it and its win on to
// the mission to.After led to, for the starting heroes of to.Heroes (0 every
// hero). to.Number is the number the page's number field takes, 0 for the
// page's own choice.
func (s *mapInspectionEdits) placeInChain(w *editorWorkspaceState, old int, rel string, to ui.ModMissionPlace) error {
	number := ""
	if to.Number != 0 {
		number = strconv.Itoa(to.Number)
	}
	return s.placeMission(w, old, missionPlacement{op: "place", place: addMapForm{path: rel, afterMission: true, after: to.After, heroes: to.Heroes.Set()}, number: number})
}

// WriteModMission sets fields of the open mod's mission named by its key, or
// by the map only it names, in order, as one edit.
func (s *mapInspectionEdits) WriteModMission(mission string, fields []ui.ModField) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	return s.changeWorkspace(func(w *editorWorkspaceState) error {
		trial := s.editsOver(w)
		return trial.keepChosenRow(w, func(d *editorModDocument) error {
			at := missionRowNamed(d, mission)
			if at < 0 {
				list, _ := trial.mapList(d)
				if i := mapEntryOf(list, mission); i >= 0 && list[i].Role() == mod.MapUnused {
					return wordErr("editor.mod.err.mapdraft", list[i].Path, ui.MissionAddress(list[i].Path))
				}
				return wordErr("editor.mod.err.mapunknown", mission)
			}
			return trial.writeMissionRow(w, at, fields)
		})
	})
}

// keepChosenRow runs edit on w's mission rows and chooses again the row
// chosen before it; the game's mod reader checks the rows the edit leaves.
func (s *mapInspectionEdits) keepChosenRow(w *editorWorkspaceState, edit func(*editorModDocument) error) error {
	d := w.Project
	if d == nil {
		return wordErr("editor.mod.err.nomission")
	}
	// held is the map the edits hold: the chosen row's, or the map no row
	// names.
	chosen, held := "", d.Loose
	if d.Selected >= 0 && d.Selected < len(d.Missions) {
		chosen, held = d.Missions[d.Selected].RowID(), d.Missions[d.Selected].Map
	}
	rows := len(d.Missions)
	if err := edit(d); err != nil {
		return err
	}
	named := func(m mod.Mission) bool { return m.RowID() == chosen }
	if now := d.chosen(); chosen != "" && now != nil && now.Map == held && len(d.Missions) == rows && !slices.ContainsFunc(d.Missions, named) {
		chosen = now.RowID() // the edit gave the chosen row another key
	}
	w.chooseHeldRow(chosen, held)
	_, err := s.missionDraft(w)
	return err
}

// missionRowNamed is the index of the row of d that is on and has key
// mission or is off and named so by shownID, else of the one row of map
// mission; -1 when there is none.
func missionRowNamed(d *editorModDocument, mission string) int {
	at := slices.IndexFunc(d.Missions, func(m mod.Mission) bool {
		return !m.Off && m.Key == mission || m.Off && shownID(m) == mission
	})
	if at < 0 {
		if rows := missionRowsOfMap(d.Missions, mission); len(rows) == 1 {
			at = rows[0]
		}
	}
	return at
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
		return wordErr("editor.mod.err.mapunknown", rel)
	}
	return s.routeMission(w, at[len(at)-1], to)
}

// routeMission sets row at's kind, then the mission a guest follows and the
// number it replaces or runs as.
func (s *mapInspectionEdits) routeMission(w *editorWorkspaceState, at int, to ui.ModMissionPlace) error {
	var fields []ui.ModField
	if to.Kind != w.Project.Missions[at].Kind {
		fields = append(fields, ui.ModField{Key: "kind", Value: to.Kind})
	}
	if to.Kind == mod.MissionGuest {
		if to.Class != "" {
			fields = append(fields, ui.ModField{Key: "class", Value: to.Class})
		}
		if to.Sex != "" {
			fields = append(fields, ui.ModField{Key: "sex", Value: to.Sex})
		}
	}
	if to.After != 0 {
		fields = append(fields, ui.ModField{Key: "after", Value: strconv.Itoa(to.After)})
	}
	if to.Number != 0 {
		fields = append(fields, ui.ModField{Key: "number", Value: strconv.Itoa(to.Number)})
	}
	return s.writeMissionRow(w, at, fields)
}

// ModMissionPoints are the [[mission-point]] tables of the open mod.
func (s *mapInspectionEdits) ModMissionPoints() []ui.ModMissionPoint {
	d := s.project0()
	if d == nil {
		return nil
	}
	var out []ui.ModMissionPoint
	for _, p := range d.Points {
		out = append(out, ui.ModMissionPoint{Number: p.Number, MapPoint: modMapPoint(p.MapPoint)})
	}
	return out
}

func modMapPoint(mp town.MapPoint) ui.ModMapPoint {
	return ui.ModMapPoint{Object: mp.Object, Record: mp.Record, Point: slices.Clone(mp.Point), Rect: slices.Clone(mp.Rect)}
}

// writeMissionRow sets fields of row at in order with the row chosen, each
// as the window sends it: the successor, and a campaign or replacing row's
// route fields, through the Graph page's mission fields (editCampaignField);
// Move up, Move down and Remove through the Maps page's controls; the
// passage, its briefing screen and the map point as the World map page writes
// them; the rest through its fields. A field the Maps page does not offer
// the row, or shows as a line, is refused. Each field's edit reaches the row
// before the next.
func (s *mapInspectionEdits) writeMissionRow(w *editorWorkspaceState, at int, fields []ui.ModField) error {
	d := w.Project
	// The held dialogues belong to the open map, whose row is not the one
	// chosen here: the sync writes the row alone and leaves its folder be.
	held := w.Dialogues
	w.Dialogues = nil
	defer func() { w.Dialogues = held }()
	for i, f := range fields {
		if at < 0 || at >= len(d.Missions) {
			return wordErr("editor.mod.err.nomission")
		}
		d.Selected, d.Loose = at, ""
		w.Package = modPackageSpec(d.Missions[at], w.Package)
		row := d.Missions[at]
		var err error
		switch control := f.Key == "up" || f.Key == "down" || f.Key == "remove"; {
		case f.Key == "AutoGetMission", row.Campaign() && campaignFieldKey(f.Key):
			err = s.editCampaignField(w, row.Number, f.Key, f.Value)
		case control:
			err = s.editModControl(w, f.Key, f.Value)
		case f.Key == "passage" || f.Key == "briefing-screen" || f.Key == "road-from" || f.Key == "map-point":
			err = s.setRowPlace(w, at, f.Key, f.Value)
		default:
			if err = s.offeredMissionField(w, f.Key); err != nil {
				break
			}
			err = s.editPackageField(w, f.Key, f.Value)
		}
		if err != nil {
			return err
		}
		s.syncModDocument(w, w.Pages, w.Variables, false)
		if f.Key == "remove" && i < len(fields)-1 {
			return wordErr("editor.mod.err.nomission")
		}
		at = d.Selected
	}
	return nil
}

// offeredMissionField refuses key unless the Maps page offers it to the
// chosen row as one of the mission's own fields that takes a value.
func (s *mapInspectionEdits) offeredMissionField(w *editorWorkspaceState, key string) error {
	for _, f := range s.editsOver(w).missionFields(w, &w.Package) {
		if f.Key != key || f.Action && !rowTableKey(key) {
			continue
		}
		if f.ReadOnly {
			if err := s.fileMissionFixed(w); err != nil {
				return err
			}
			return wordErr("editor.mod.err.fieldline", f.Label)
		}
		return nil
	}
	return wordErr("editor.mod.err.packagefield", key)
}

// chooseHeldRow chooses again the row of id that held map held before the edit.
// A row the edit took away leaves the first other row of held chosen, or held
// as the map no row names; a map no row named that the edit made a mission is
// chosen as that row, as Make mission chooses it.
func (w *editorWorkspaceState) chooseHeldRow(id, held string) {
	d := w.Project
	d.Selected, d.Loose = -1, held
	at := slices.IndexFunc(d.Missions, func(m mod.Mission) bool { return !m.Off && id != "" && m.RowID() == id })
	if at < 0 && held != "" {
		if rows := missionRowsOfMap(d.Missions, held); len(rows) == 1 || id != "" && len(rows) > 0 {
			at = rows[0]
		}
	}
	if at >= 0 {
		d.Selected, d.Loose = at, ""
		w.Package = modPackageSpec(d.Missions[at], w.Package)
	}
}
