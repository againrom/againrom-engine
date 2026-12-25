package game

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// The settings of one map of the mod: the page of the chosen map is headed by
// its file, the missions that play it and the one question, when the game
// plays this map; the mission's own fields follow it.

const (
	mapPlayKey        = ui.ModMapPlayKey
	mapPlayAfterKey   = "playafter"
	mapPlayInsteadKey = "playinstead"
	mapAnotherKey     = "anothermission"
)

// The answers of the question.
const (
	mapPlayNot     = ui.ModMapNotPlayed
	mapPlayAfter   = 1
	mapPlayInstead = 2
	mapPlayFirst   = 3
	mapPlayGiven   = 4
)

// The groups of a map's settings in the page's order: the head, then what a
// mapmaker asks of a mission.
const (
	groupHead = iota
	groupReads
	groupWho
	groupWin
	groupRoad
	groupRest
)

var missionGroupWords = []string{"editor.mod.group.map", "editor.mod.group.read", "editor.mod.group.who",
	"editor.mod.group.win", "editor.mod.group.road", "editor.mod.group.rest"}

// missionGroup is the group of the mission's field key.
func missionGroup(key string) int {
	base, _, _ := strings.Cut(key, ".")
	switch base {
	case missionTitleKey, missionBriefKey:
		return groupReads
	case "landing", "guest", "class", "sex", "gold", "party", "adjust":
		return groupWho
	case "AutoGetMission", "links", "chapter", "report", "carry":
		return groupWin
	case "route_color":
		return groupRoad
	case "source", "add", "remove", ui.ModMapFileKey, ui.ModMapOpenKey, ui.ModMapMissionsKey, mapAnotherKey, mapPlayKey, mapPlayAfterKey, mapPlayInsteadKey, "playsay":
		return groupHead
	}
	return groupRest
}

// groupMissionFields heads the mission's fields of out, the ones of column 1,
// with their groups and puts them in the groups' order.
func (x *MapInspector) groupMissionFields(out []ui.InspectionField) {
	var at []int
	var fields []ui.InspectionField
	for i, f := range out {
		if f.Column == 1 {
			f.Group = x.word(missionGroupWords[missionGroup(f.Key)])
			at, fields = append(at, i), append(fields, f)
		}
	}
	slices.SortStableFunc(fields, func(a, b ui.InspectionField) int { return cmp.Compare(missionGroup(a.Key), missionGroup(b.Key)) })
	for k, i := range at {
		out[i] = fields[k]
	}
}

// shownID names mission m of the mod on the page and in the list: its key or
// its map file, and by its number a mission switched off, which has neither.
func shownID(m mod.Mission) string {
	if id := m.RowID(); id != "" || !m.Off {
		return id
	}
	return "off:" + strconv.Itoa(m.Number)
}

// namedMission is the mission of the game that the map at rel replaces by its
// file's name while no row of the mod names the map, 0 for none.
func (s *mapInspectionEdits) namedMission(rel string) int {
	n, ok := mod.MissionPlace{Map: rel}.NamedNumber()
	if dir := path.Dir(rel); !ok || dir != "." && dir != mod.MapsFolder {
		return 0
	}
	if held := s.inspector.missionAnswer(); held == nil || held(n) != nil {
		return 0
	}
	return n
}

// pageMap is the map whose settings the page shows: the row of project d
// that declares its shown mission, -1 for a map no row names, and the map's
// path in the mod. It is the map of the edits until another is chosen.
func (s *mapInspectionEdits) pageMap(d *editorModDocument) (int, string) {
	if d == nil {
		return -1, ""
	}
	for _, id := range []string{s.pageShown, s.pagePath} {
		if id == "" {
			continue
		}
		if i := slices.IndexFunc(d.Missions, func(m mod.Mission) bool { return shownID(m) == id }); i >= 0 {
			return i, d.Missions[i].Map
		}
		if rows := missionRowsOfMap(d.Missions, id); len(rows) > 0 {
			return rows[0], d.Missions[rows[0]].Map
		}
		if list, _ := s.mapList(d); mapEntryOf(list, id) >= 0 {
			return -1, id
		}
	}
	if d.chosen() != nil {
		return d.Selected, d.Missions[d.Selected].Map
	}
	return -1, d.Loose
}

// showMission makes mission row id, or the map at that path, the shown one.
func (s *mapInspectionEdits) showMission(id string) {
	s.pageShown, s.pagePath = id, ""
	if id == "" {
		return
	}
	if d, err := s.projectOrOpen(); err == nil {
		_, s.pagePath = s.pageMap(d)
	}
}

// overShown is these edits with the shown map's mission chosen, over a copy
// of the project; these edits themselves when it is chosen already.
func (s *mapInspectionEdits) overShown() *mapInspectionEdits {
	d := s.project0()
	if s.pageShown == "" || d == nil {
		return s
	}
	row, rel := s.pageMap(d)
	if row == d.Selected && (row >= 0 || rel == d.Loose) {
		return s
	}
	w := cloneWorkspace(s.workspace)
	t := *s
	t.workspace, t.pageShown, t.pagePath = w, "", ""
	w.Project.Selected, w.Project.Loose = row, ""
	m := mod.Mission{Kind: mod.MissionGuest}
	if row >= 0 {
		m = w.Project.Missions[row]
	} else {
		w.Project.Loose = rel
	}
	w.Package = modPackageSpec(m, w.Package)
	return &t
}

// missionName is mission n of project d as a sentence names it: its number
// and its title.
func (s *mapInspectionEdits) missionName(d *editorModDocument, n int) string {
	if title := s.missionTitle(d, n); title != "" {
		return fmt.Sprintf("%d, %s", n, title)
	}
	return strconv.Itoa(n)
}

// missionTitle is the title of mission n: the mod's, else the game's.
func (s *mapInspectionEdits) missionTitle(d *editorModDocument, n int) string {
	for _, m := range d.Missions {
		if m.Number == n && !m.Off && strings.TrimSpace(m.Title) != "" {
			return strings.TrimSpace(m.Title)
		}
	}
	title, _ := s.inspector.graphMission(n)
	return title
}

// mapHeadFields are the head of the chosen map's settings: its file with the
// button that opens it, the missions that play it, and when the game plays it.
func (s *mapInspectionEdits) mapHeadFields() []ui.InspectionField {
	x, d := s.inspector, s.workspace.Project
	if d == nil {
		return nil
	}
	row, rel := d.chosen(), d.ownMap()
	file := ui.InspectionField{Key: ui.ModMapFileKey, Label: x.word("editor.mod.map.file"), ReadOnly: true, Text: true, Column: 1,
		Covers: []string{"source", "kind", "after"}}
	line := func(text string) {
		file.TextValue, file.Lines = text, []ui.InspectionLine{{Text: file.Label + ": " + text}}
	}
	if row == nil && rel == "" {
		if s.model == nil {
			return nil // a mod of no map
		}
		line(path.Base(strings.ReplaceAll(s.source, "\\", "/")) + ", " + x.word("editor.mod.unregistered"))
		return []ui.InspectionField{file}
	}
	list, data := s.mapList(d)
	at, opens := mapEntryOf(list, rel), true
	switch {
	case rel == "":
		line(x.word("editor.mod.map.ofgame"))
	case at < 0 || len(list[at].Files) == 0:
		line(strings.TrimPrefix(rel, mod.MapsFolder+"/") + ", " + x.word("editor.mod.map.missing"))
		opens = false
	default:
		line(strings.TrimPrefix(list[at].Path, mod.MapsFolder+"/"))
	}
	out := []ui.InspectionField{file}
	if opens && (row == nil || !row.Off) {
		out = append(out, ui.InspectionField{Key: ui.ModMapOpenKey, Label: x.word("editor.graph.open"), Action: true, Of: ui.ModMapFileKey, Column: 1, Meaning: x.word("editor.mod.openmap.help")})
	}
	if row != nil && row.Off {
		return append(out, x.modLine("playsay", x.word("editor.mod.disabled")))
	}
	if rel != "" && row != nil {
		if rows := missionRowsOfMap(d.Missions, row.Map); len(rows) > 1 {
			f := ui.InspectionField{Key: ui.ModMapMissionsKey, Label: x.word("editor.mod.map.missions"), ReadOnly: true, Column: 1, Value: int64(d.Selected + 1)}
			for _, i := range rows {
				f.Choices = append(f.Choices, x.textChoice(int64(i+1), s.missionRowName(d, d.Missions[i])))
			}
			out = append(out, f)
		}
	}
	out = append(out, s.playFields(d, row, rel, data)...)
	if row != nil && at >= 0 && opens {
		out = append(out, ui.InspectionField{Key: mapAnotherKey, Label: x.word("editor.mod.map.another"), Action: true, Column: 1, Meaning: x.word("editor.mod.map.another.help")})
	}
	return out
}

// playFields are the question when the game plays the map at rel of row, nil
// for a map no row names: its answer, the mission the answer names and the line
// that says it out.
func (s *mapInspectionEdits) playFields(d *editorModDocument, row *mod.Mission, rel string, data mod.MissionData) []ui.InspectionField {
	x := s.inspector
	play := ui.InspectionField{Key: mapPlayKey, Label: x.word("editor.mod.play"), Meaning: x.word("editor.mod.play.help"), Column: 1,
		Choices: []ui.InspectionChoice{x.wordChoice(mapPlayAfter, "editor.mod.play.after"), x.wordChoice(mapPlayInstead, "editor.mod.play.instead"), x.wordChoice(mapPlayNot, "editor.mod.play.not")}}
	say := func(text string) ui.InspectionField {
		return ui.InspectionField{Key: "playsay", ReadOnly: true, Text: true, TextValue: text, Column: 1, Lines: []ui.InspectionLine{{Text: text}}}
	}
	numbers := x.replaceNumbers(data)
	if s.keepsByName(d, row, rel) {
		play.Shut = []int64{mapPlayNot}
		play.Choices[2] = x.wordChoice(mapPlayNot, "editor.mod.play.not.named")
	}
	byName := row != nil && row.ByFileName()
	if n := s.namedMission(rel); row == nil && n != 0 {
		row, byName = &mod.Mission{Kind: mod.MissionReplace, Number: n}, true
	}
	if row == nil {
		if len(numbers) == 0 {
			play.Shut = []int64{mapPlayInstead}
		}
		return []ui.InspectionField{play, say(x.word("editor.mod.play.not.say"))}
	}
	if row.Kind == mod.MissionReplace || row.ByFileName() {
		play.Value = mapPlayInstead
		f := ui.InspectionField{Key: mapPlayInsteadKey, Label: x.word("editor.mod.play.instead"), Meaning: x.word("editor.mod.play.instead.help"), Column: 1, Value: int64(row.Number), Covers: []string{"number"}}
		if !slices.Contains(numbers, row.Number) {
			numbers = append(numbers, row.Number)
		}
		slices.Sort(numbers)
		for _, n := range numbers {
			f.Choices = append(f.Choices, x.replaceChoice(n))
		}
		text := fmt.Sprintf(x.word("editor.mod.play.instead.say"), s.missionName(d, row.Number))
		if byName {
			text += " " + x.word("editor.mod.play.byname")
		}
		if row.ByFileName() {
			// The file's name is the declaration: the answer is a line.
			f.ReadOnly, f.Lines = true, []ui.InspectionLine{{Text: text}}
			return []ui.InspectionField{f}
		}
		return []ui.InspectionField{play, f, say(text)}
	}
	play.Value = mapPlayAfter
	f := ui.InspectionField{Key: mapPlayAfterKey, Label: x.word("editor.mod.play.after"), Meaning: x.word("editor.mod.play.after.help"), Column: 1}
	if row.Kind == mod.MissionGuest {
		f.Value = int64(row.After)
		for _, c := range missionAfterChoices(&specAt{fieldAt: fieldAt{s: s, x: x, project: d}, r: &s.workspace.Package}) {
			f.Choices = append(f.Choices, x.textChoice(c.Value, s.missionName(d, int(c.Value))))
		}
		return []ui.InspectionField{play, f, say(fmt.Sprintf(x.word("editor.mod.play.after.say"), s.missionName(d, row.After)))}
	}
	// A mission of the campaign stands where the arrows of the graph lead.
	var from, place ui.InspectionField
	for _, l := range s.missionLinkFields(row.Number, *row) {
		switch l.Key {
		case ui.GraphIncoming:
			from = l
		case "place":
			place = l
		}
	}
	came, first, given := fieldLabel(from), false, true
	page := s.CampaignGraph()
	for _, e := range page.Routes {
		if to := page.Nodes[e.To]; to.Kind == ui.GraphMission && to.Number == row.Number {
			switch p := page.Nodes[e.From]; {
			case p.Kind == ui.GraphStart, p.Kind == ui.GraphFilm && p.Number == 0:
				first = true
			case p.Kind == ui.GraphMission, p.Kind == ui.GraphFilm:
				came, given = s.missionName(d, p.Number), false
			case p.Kind == ui.GraphHandout && p.Place == ui.GraphInn && given:
				came = fmt.Sprintf(x.word("editor.graph.inn.named"), s.characterLabel(p.Number))
			}
		}
	}
	if len(from.Choices) == 1 && from.Choices[0].Value < 0 && row.Number == firstCampaignNumber(d) {
		first = true
	}
	if first {
		play.Value = mapPlayFirst
		play.Choices = append([]ui.InspectionChoice{x.wordChoice(mapPlayFirst, "editor.mod.play.first")}, play.Choices...)
		return []ui.InspectionField{play, say(x.word("editor.mod.play.first.say"))}
	}
	sayWord := "editor.mod.play.after.say"
	if given {
		play.Value, sayWord = mapPlayGiven, "editor.mod.play.given.say"
		play.Choices = append([]ui.InspectionChoice{x.wordChoice(mapPlayGiven, "editor.mod.play.given")}, play.Choices...)
		f.Label, f.Meaning = place.Label, ""
		if len(place.Choices) == 0 {
			return []ui.InspectionField{play, say(fmt.Sprintf(x.word(sayWord), came))}
		}
	}
	if len(place.Choices) > 0 {
		f.Value = place.Value
		for _, c := range place.Choices {
			if c.Value > 0 {
				c = x.textChoice(c.Value, s.missionName(d, int(c.Value)))
			}
			f.Choices = append(f.Choices, c)
		}
	} else {
		f.ReadOnly, f.Lines = true, []ui.InspectionLine{{Text: f.Label + ": " + came}}
	}
	return []ui.InspectionField{play, f, say(fmt.Sprintf(x.word(sayWord), came))}
}

// keepsByName reports that the map at rel goes on replacing a mission of the
// game when row, nil for none, no longer plays it: no other row names the
// map, and its file's name is that mission's number.
func (s *mapInspectionEdits) keepsByName(d *editorModDocument, row *mod.Mission, rel string) bool {
	rows := missionRowsOfMap(d.Missions, rel)
	return (len(rows) == 0 || row != nil && len(rows) == 1) && s.namedMission(rel) != 0
}

// firstCampaignNumber is the lowest number of the mod's campaign missions.
func firstCampaignNumber(d *editorModDocument) int {
	low := 0
	for _, m := range d.Missions {
		if !m.Off && m.Campaign() && (low == 0 || m.Number < low) {
			low = m.Number
		}
	}
	return low
}

// setShownMap takes key of the page of the shown map: the keys of its head,
// and a field of a mission whose map is not the one the edits hold. It
// reports false for a key the package's own route takes.
func (s *mapInspectionEdits) setShownMap(key, value string) (*ui.InspectionDocument, bool, error) {
	d := s.project0()
	if d == nil || s.inspector.mod == nil {
		return nil, false, nil
	}
	at, rel := s.pageMap(d)
	var row *mod.Mission
	if at >= 0 {
		row = &d.Missions[at]
	}
	write := func(fields ...ui.ModField) (*ui.InspectionDocument, bool, error) {
		next, err := s.WriteModMission(shownID(*row), fields)
		return next, true, err
	}
	made := func(value string) (*ui.InspectionDocument, bool, error) {
		next, err := s.changeWorkspace(func(w *editorWorkspaceState) error { return s.makeMission(w, value) })
		return next, true, err
	}
	switch key {
	case ui.ModMapOpenKey:
		if row != nil {
			next, err := s.openModMap(at+1, "")
			return next, true, err
		}
		next, err := s.openMapEntry(mapEntryOf(s.modMaps(), rel) + 1)
		return next, true, err
	case ui.ModMapMissionsKey:
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > len(d.Missions) {
			return nil, true, wordErr("editor.mod.err.outside")
		}
		s.showMission(shownID(d.Missions[n-1]))
		return nil, true, nil
	case mapAnotherKey:
		if row == nil {
			return nil, true, wordErr("editor.mod.err.nomission")
		}
		next, err := s.anotherMission(rel)
		return next, true, err
	case mapPlayKey:
		return s.setMapPlay(row, rel, value, write, made)
	case mapPlayAfterKey:
		if row == nil || row.Kind == mod.MissionGuest {
			if row == nil {
				return nil, true, wordErr("editor.mod.err.nomission")
			}
			return write(ui.ModField{Key: "after", Value: value})
		}
		next, err := s.changePlace(row.Number, "place", value)
		return next, true, err
	case mapPlayInsteadKey:
		if row == nil {
			return made(value + "|" + rel)
		}
		return write(ui.ModField{Key: "number", Value: value})
	}
	if s.pageShown == "" || !missionFieldKey(key) && key != "up" && key != "down" && key != "remove" {
		return nil, false, nil
	}
	if row == nil {
		return nil, true, wordErr("editor.mod.err.nomission")
	}
	if at == d.Selected && s.model != nil {
		if key != "key" {
			return nil, false, nil
		}
		next, err := s.changeWorkspace(func(w *editorWorkspaceState) error { return s.editPackageField(w, key, value) })
		if now := s.project0().chosen(); err == nil && now != nil {
			s.pageShown = now.RowID()
		}
		return next, true, err
	}
	next, _, err := write(ui.ModField{Key: key, Value: value})
	if err == nil && key == "key" {
		s.pageShown = value
	}
	return next, true, err
}

// setMapPlay answers when the game plays the shown map: a map no row names
// becomes a mission as Make mission makes it, a mission changes its kind, and
// one not played is removed as Remove removes it, asked first.
func (s *mapInspectionEdits) setMapPlay(row *mod.Mission, rel, value string, write func(...ui.ModField) (*ui.InspectionDocument, bool, error), made func(string) (*ui.InspectionDocument, bool, error)) (*ui.InspectionDocument, bool, error) {
	x, d := s.inspector, s.project0()
	instead := func() (int, error) {
		_, data := s.mapList(d)
		numbers := x.replaceNumbers(data)
		if len(numbers) == 0 {
			return 0, wordErr("editor.mod.err.replacenumber", 0)
		}
		if n, err := strconv.Atoi(strings.TrimSuffix(path.Base(rel), path.Ext(rel))); err == nil && slices.Contains(numbers, n) {
			return n, nil
		}
		return numbers[0], nil
	}
	answer, err := strconv.Atoi(value)
	if value == "confirmed" {
		answer, err = mapPlayNot, nil
	}
	if err != nil {
		return nil, true, wordErr("editor.mod.err.packagefield", mapPlayKey)
	}
	if answer == mapPlayNot && s.keepsByName(d, row, rel) {
		return nil, true, wordErr("editor.mod.play.err.named", path.Base(rel), s.namedMission(rel))
	}
	if row == nil {
		switch answer {
		case mapPlayAfter:
			return made(rel)
		case mapPlayInstead:
			if s.namedMission(rel) != 0 {
				return nil, true, nil // its file's name is that answer
			}
			n, err := instead()
			if err != nil {
				return nil, true, err
			}
			return made(strconv.Itoa(n) + "|" + rel)
		}
		return nil, true, nil
	}
	switch answer {
	case mapPlayNot:
		confirmed := ""
		if value == "confirmed" {
			confirmed = value
		}
		next, _, err := write(ui.ModField{Key: "remove", Value: confirmed})
		var ask *ui.WorkspaceConfirmation
		if errors.As(err, &ask) {
			ask.Action = mapPlayKey
		} else if err == nil {
			s.pageShown, s.pagePath = rel, rel
		}
		return next, true, err
	case mapPlayAfter:
		switch row.Kind {
		case mod.MissionReplace:
			next, err := s.setMissionKind(row.RowID(), mod.MissionGuest, 0)
			return next, true, err
		case mod.MissionCampaign:
			if s.addedRow(s.workspace, row.Number) < 0 {
				return nil, true, wordErr("editor.mod.play.err.first")
			}
			places, err := s.missionPlaces(row.Number)
			if err != nil {
				return nil, true, err
			}
			if i := slices.IndexFunc(places, func(p missionPlaceChoice) bool { return p.form.afterMission }); i >= 0 && s.overShown().playAnswer() != mapPlayAfter {
				next, err := s.changePlace(row.Number, "place", strconv.Itoa(places[i].value))
				return next, true, err
			}
		}
	case mapPlayInstead:
		if row.Kind == mod.MissionReplace {
			break
		}
		n, err := instead()
		if err != nil {
			return nil, true, err
		}
		next, err := s.setMissionKind(row.RowID(), mod.MissionReplace, n)
		return next, true, err
	}
	return nil, true, nil
}

// playAnswer is the answer the chosen map's page shows.
func (s *mapInspectionEdits) playAnswer() int64 {
	for _, f := range s.mapHeadFields() {
		if f.Key == mapPlayKey {
			return f.Value
		}
	}
	return mapPlayNot
}

// setMissionKind makes mission id of the mod one of kind, a guest or a
// replacement of number, as one change. A campaign mission of the mod's own
// number leaves the campaign first: what led to it leads on past it, as its
// removal does.
func (s *mapInspectionEdits) setMissionKind(id, kind string, number int) (*ui.InspectionDocument, error) {
	return s.changeWorkspace(func(w *editorWorkspaceState) error {
		t := s.editsOver(w)
		return t.keepChosenRow(w, func(d *editorModDocument) error {
			at := missionRowNamed(d, id)
			if at < 0 {
				return wordErr("editor.mod.err.nomission")
			}
			if row := d.Missions[at]; row.Kind == mod.MissionCampaign {
				if t.addedRow(w, row.Number) == at {
					if err := t.placeMission(w, row.Number, missionPlacement{op: "remove"}); err != nil {
						return err
					}
					row.Number, row.AutoGetMission, row.Links, row.After = number, nil, nil, 0
					d.Missions = append(d.Missions, row)
					at = len(d.Missions) - 1
				}
				d.Missions[at].Kind = kind
				return nil
			}
			if err := t.writeMissionRow(w, at, []ui.ModField{{Key: "kind", Value: kind}}); err != nil {
				return err
			}
			row := &d.Missions[d.Selected]
			if kind == mod.MissionReplace {
				row.Number = number
				return nil
			}
			// A number is one mission's, and a win leads a hero to one guest.
			taken := func(m mod.Mission) bool {
				return !m.Off && m.RowID() != row.RowID() && (m.Number == row.Number || m.Kind == mod.MissionGuest && m.After == row.After && m.Heroes().Overlaps(row.Heroes()))
			}
			if row.After == 0 || slices.ContainsFunc(d.Missions, taken) {
				others := *d
				others.Missions = slices.Delete(slices.Clone(d.Missions), d.Selected, d.Selected+1)
				guest, err := s.guestRow(&others, w.Package.ID)
				if err != nil {
					return err
				}
				row.Number, row.After = guest.Number, guest.After
			}
			return nil
		})
	})
}

// anotherMission adds one more mission that plays the map at rel, after the
// others, and shows it. A map that replaces a mission by its file's name
// first gets the row that says so, which a second row would else end.
func (s *mapInspectionEdits) anotherMission(rel string) (*ui.InspectionDocument, error) {
	key := ""
	next, err := s.changeWorkspace(func(w *editorWorkspaceState) error {
		d := w.Project
		for _, at := range missionRowsOfMap(d.Missions, rel) {
			if s.makeRow(w, at); d.Missions[at].ByFileName() {
				return wordErr("editor.mod.err.filemission", rel)
			}
		}
		list, data := s.mapList(d)
		e, err := s.mapOf(list, rel)
		if err != nil {
			return err
		}
		guest, err := s.guestRow(d, w.Package.ID)
		if err != nil {
			return err
		}
		e.Rows, e.ByName = nil, false
		row, err := mod.MakeMission(w.Package.ID, data, e, guest, mod.ReplaceTarget{}, s.inspector.pageLanguage(), s.inspector.missionAnswer())
		if err != nil {
			return s.inspector.mapRefusal(err, e.Path, 0)
		}
		d.Missions = append(d.Missions, row)
		key = row.RowID()
		return nil
	})
	if err == nil && key != "" {
		s.showMission(key)
	}
	return next, err
}

// missionRowName is mission m as a list names it: its number and its title.
func (s *mapInspectionEdits) missionRowName(d *editorModDocument, m mod.Mission) string {
	title := strings.TrimSpace(m.Title)
	if title == "" && !m.Off {
		title = s.missionTitle(d, m.Number)
	}
	if title == "" {
		return strconv.Itoa(m.Number)
	}
	return fmt.Sprintf("%d. %s", m.Number, title)
}

// listedMap is one map of the mod's list as its rows make it: the thing, the
// map's path and the mission rows it stands for.
type listedMap struct {
	thing ui.ModThing
	path  string
	rows  []int
}

// listedMaps are the mod's maps with their missions, as the campaign goes,
// then the maps no mission plays by name. A mission whose map is no file of
// the mod stands among them by itself.
func (s *mapInspectionEdits) listedMaps(d *editorModDocument) []listedMap {
	x := s.inspector
	list, _ := s.mapList(d)
	place := map[int]int{}
	if s.workspace != nil {
		for _, n := range s.CampaignGraph().Nodes {
			if n.Kind == ui.GraphMission {
				place[n.Number] = n.Row<<16 + n.Column
			}
		}
	}
	rank := func(i int) int {
		if p, ok := place[d.Missions[i].Number]; ok && !d.Missions[i].Off {
			return p
		}
		return math.MaxInt32
	}
	rows := make([][]int, len(list))
	var out []listedMap
	for i, m := range d.Missions {
		if at := mapEntryOf(list, m.Map); at >= 0 && !m.Off {
			rows[at] = append(rows[at], i)
			continue
		}
		label := s.missionRowName(d, m)
		switch {
		case m.Off:
			label += ", " + x.word("editor.mod.map.off")
		case m.Map == "":
			label += ", " + x.word("editor.mod.map.ofgame")
		default:
			label += ", " + x.word("editor.mod.map.missing")
		}
		out = append(out, listedMap{thing: ui.ModThing{Key: shownID(m), Label: label}, path: m.Map, rows: []int{i}})
	}
	for at, e := range list {
		file := strings.TrimPrefix(e.Path, mod.MapsFolder+"/")
		h := listedMap{thing: ui.ModThing{Key: e.Path, Label: file + ", " + x.word("editor.mod.map.nomission")}, path: e.Path, rows: rows[at]}
		if n := s.namedMission(e.Path); n != 0 && len(h.rows) == 0 {
			h.thing.Label = s.missionRowName(d, mod.Mission{Number: n}) + " (" + file + ")"
		}
		if len(h.rows) > 0 {
			slices.SortStableFunc(h.rows, func(a, b int) int { return cmp.Compare(rank(a), rank(b)) })
			var names []string
			for _, i := range h.rows {
				names = append(names, s.missionRowName(d, d.Missions[i]))
			}
			h.thing.Key, h.thing.Label = d.Missions[h.rows[0]].RowID(), strings.Join(names, ", ")+" ("+file+")"
		}
		if len(e.Files) == 0 {
			h.thing.Label += ", " + x.word("editor.mod.map.missing")
		}
		out = append(out, h)
	}
	slices.SortStableFunc(out, func(a, b listedMap) int {
		if len(a.rows) == 0 || len(b.rows) == 0 {
			return cmp.Or(cmp.Compare(min(1, len(b.rows)), min(1, len(a.rows))), cmp.Compare(namefold.ModTree(a.path), namefold.ModTree(b.path)))
		}
		return cmp.Or(cmp.Compare(rank(a.rows[0]), rank(b.rows[0])), cmp.Compare(a.rows[0], b.rows[0]))
	})
	return out
}

// mapThings are the mod's maps in the list: an open map is changed by its own
// unsaved work, another by its files' drafts, each by its missions' rows. The
// shown one is marked.
func (s *mapInspectionEdits) mapThings(d *editorModDocument, held []listedMap, parts []ui.UnsavedPart) []ui.ModThing {
	row, rel := s.pageMap(d)
	out := make([]ui.ModThing, 0, len(held))
	for _, h := range held {
		t := h.thing
		t.Changed = t.Changed || h.path != "" && slices.Contains(parts, ui.UnsavedPart{Name: path.Base(h.path)})
		t.Shown = row >= 0 && slices.Contains(h.rows, row) || row < 0 && rel != "" && len(h.rows) == 0 && h.path == rel
		for _, o := range s.openEdits() {
			if own := o.ownMap(); o.model != nil && own != "" && namefold.ModTree(own) == namefold.ModTree(h.path) {
				t.Open, t.Changed = true, t.Changed || o.MapDirty()
			}
		}
		out = append(out, t)
	}
	return out
}
