package game

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// The World map page's keys: the chosen mission, its passage, the button that
// takes its point away, and the map, whose value "choose N" chooses mission N,
// "move N X,Y" gives it a point (a click or a drag) and "clear N" takes it away.
const (
	worldMapMissionKey = "mission"
	worldMapPassageKey = "passage"
	worldMapKey        = "map"
	worldMapClearKey   = "clear"
)

// worldMapPassages are the passage choice's values in order: the game's
// default, then each value a row's passage takes.
var worldMapPassages = []string{"", mod.PassageMap, mod.PassageBrief, mod.PassageNone}

// typedPointSize is the click rectangle of a point an edit gives a town or
// a mission that had none.
var typedPointSize = image.Pt(40, 30)

// worldMapPointSize is the click rectangle of a point the World map page
// gives a mission, and worldMapSize the map's picture it stands inside.
var (
	worldMapPointSize = image.Pt(20, 20)
	worldMapSize      = image.Pt(640, 480)
)

// worldMapArt is the install's world map as the game loads it, read once.
func (x *MapInspector) worldMapArt() *worldMapAssets {
	if x.worldArt == nil {
		x.worldArt = loadWorldMapAssets(x.archives, nil)
	}
	return x.worldArt
}

// registryPlaces reports that the install's registry places mission n: the
// game keeps that point over a row's.
func (x *MapInspector) registryPlaces(n int) bool {
	_, _, state := x.worldMapArt().data.missionObject(n, -1)
	return state != missionAbsent
}

// worldMapTakesRows reports that the base's map description reads a mod's
// mission rows: its records come from the registry and a win travels. A base
// that places missions from its own catalog never reads a row's point or
// passage.
func (x *MapInspector) worldMapTakesRows() bool {
	d := x.worldMapArt().desc
	return d != nil && d.Records == "registry" && d.Page.WinTravel
}

// worldWon is every mission won: the page shows the passage along the line
// of wins the campaign plays.
func worldWon(int) bool { return true }

// worldMapMissions are the numbers of the missions the campaign graph shows,
// ascending, with their titles.
func (s *mapInspectionEdits) worldMapMissions() ([]int, map[int]string) {
	var out []int
	titles := map[int]string{}
	for _, n := range s.CampaignGraph().Nodes {
		if n.Kind == ui.GraphMission && !slices.Contains(out, n.Number) {
			out, titles[n.Number] = append(out, n.Number), n.Title
		}
	}
	slices.Sort(out)
	return out, titles
}

// worldMapHolds is whether the World map page shows: a mod's own page over
// a campaign the graph reads.
func (s *mapInspectionEdits) worldMapHolds() bool {
	if !s.modPageHolds() || s.workspace.Project == nil {
		return false
	}
	flow, _ := s.shownFlow()
	return flow != nil
}

// worldMapFields are W's World map page: the chosen mission, its party, its
// passage and the road the game draws to it, then the map with a mark at
// each mission's and town's point.
func (s *mapInspectionEdits) worldMapFields() []ui.InspectionField {
	x := s.inspector
	if !s.modPageHolds() || s.workspace.Project == nil {
		return nil
	}
	flow, _ := s.shownFlow()
	if flow == nil {
		return nil
	}
	numbers, titles := s.worldMapMissions()
	if len(numbers) == 0 {
		return nil
	}
	if !x.worldMapTakesRows() {
		return []ui.InspectionField{x.pageLine(ui.NoteHint, "catalog", "", x.word("editor.worldmap.catalog"))}
	}
	chosen := s.chosenWorldMission(numbers)
	a := x.worldMapArt()
	b := worldMapEntryBuilder{assets: a, rows: &flow.missions}
	pick := ui.InspectionField{Key: worldMapMissionKey, Label: x.word("editor.worldmap.mission"), Meaning: x.word("editor.worldmap.mission.hint"), Value: int64(chosen)}
	marks := s.worldMapMarks(b, numbers, chosen, titles)
	for _, n := range numbers {
		label := strings.TrimSpace(fmt.Sprintf("%d %s", n, titles[n]))
		if slices.ContainsFunc(marks, func(m ui.WorldMapMark) bool { return m.Number == n && !m.Placed }) {
			label += " (" + x.word("editor.worldmap.choice.none") + ")"
		}
		pick.Choices = append(pick.Choices, x.textChoice(int64(n), label))
	}
	out := []ui.InspectionField{pick}
	if x.registryPlaces(chosen) {
		out = append(out, x.pageLine(ui.NoteInfo, "fixed", "", fmt.Sprintf(x.word("editor.worldmap.fixed"), chosen)))
	} else if slices.ContainsFunc(marks, func(m ui.WorldMapMark) bool { return m.Number == chosen && m.Placed }) {
		out = append(out, ui.InspectionField{Key: worldMapClearKey, Label: x.word("editor.worldmap.clear"), Meaning: x.word("editor.worldmap.clear.hint"), Action: true})
	}
	walker := missionWalker(flow.missions, chosen)
	if walker == mod.PartyMain {
		walker = x.word("editor.worldmap.party.main")
	}
	out = append(out, x.pageLine(ui.NoteInfo, "party", "", fmt.Sprintf(x.word("editor.worldmap.party"), walker)))
	declared := ""
	if row := newMissionIdentity(chosen, nil, flow.missions).row(); row != nil {
		declared = row.Passage
	}
	passage := ui.InspectionField{Key: worldMapPassageKey, Label: x.word("editor.worldmap.passage"), Meaning: x.word("editor.worldmap.passage.hint"),
		Value:   int64(max(0, slices.Index(worldMapPassages, declared))),
		Choices: x.wordChoices("editor.worldmap.passage.default", "editor.worldmap.passage.map", "editor.worldmap.passage.brief", "editor.worldmap.passage.none")}
	trip := s.worldMapRoad(flow, b, chosen)
	// A mission no win opens has no passage to choose: the page states how it
	// opens, once. A mission a win opens shows its choice, then what it gives.
	if trip.won {
		out = append(out, passage)
	}
	out = append(out, x.pageLine(ui.NoteInfo, "road", "", trip.line))
	play := ui.InspectionField{Key: ui.WorldMapPlayKey, Label: x.word("editor.worldmap.play"), Meaning: x.word("editor.worldmap.play.hint"), Action: true}
	if !trip.play {
		play.Off = trip.line
	}
	out = append(out, play)
	var none []string
	for _, m := range marks {
		if m.Number > 0 && !m.Placed {
			none = append(none, strconv.Itoa(m.Number))
		}
	}
	if len(none) > 0 {
		out = append(out, x.pageLine(ui.NoteWarning, "nopoint", "", fmt.Sprintf(x.word("editor.worldmap.nopoint"), strings.Join(none, ", "))))
	}
	// The map's value reads each mark's point, "-" for none.
	var points []string
	for _, m := range marks {
		at := "-"
		if m.Placed {
			at = fmt.Sprintf("%d,%d", m.At.X, m.At.Y)
		}
		name := m.Label
		if m.Number > 0 {
			name = strconv.Itoa(m.Number)
		}
		points = append(points, name+" "+at)
	}
	view := s.worldMapView(b, numbers, chosen, trip)
	out = append(out, ui.InspectionField{Key: worldMapKey, Label: x.word("editor.worldmap.map"), Meaning: x.word("editor.worldmap.map.hint"),
		Text: true, TextValue: strings.Join(points, "; "), WorldMap: &ui.InspectionWorldMap{Picture: ui.ComposeWorldMap(view), Marks: marks, Playing: s.worldPlay != nil}})
	return out
}

// worldMapTrip is what the game shows when mission n is reached on the world
// map: play says the preview has something to play; from is the origin
// record the party stands at; cross is the destination Cross alone at n's
// point, no party walking (the game's crossOnly); line is the page's line of
// it, the button's reason when play is false; won says a win opens n.
type worldMapTrip struct {
	play, cross, won bool
	from             worldMapEntry
	line             string
}

// worldMapRoad is the trip the game takes into n: the passage from the
// mission whose win opens n (passageOf), else, for a mission a town offers,
// the party's walk from the town's point (the opening position of the map
// the town's scroll picks from, worldMapHome); the campaign's first mission
// has no origin. A mission with no point has nothing to play; a passage that
// opens n at once or shows its text alone draws neither road nor mark.
func (s *mapInspectionEdits) worldMapRoad(flow *campaignFlow, b worldMapEntryBuilder, n int) worldMapTrip {
	x := s.inspector
	if !b.placePoint(partyPlace{placeMission, n}).Enabled {
		return worldMapTrip{line: x.word("editor.worldmap.road.nopoint")}
	}
	won, ok := openedBy(flow.missions, flow.campaign, worldWon, n)
	if !ok {
		if s.campaignStartsWith(n) {
			return worldMapTrip{line: x.word("editor.worldmap.road.start")}
		}
		home := s.partyTownRecord()
		if b.record(home).Enabled {
			return worldMapTrip{play: true, from: home, line: x.word("editor.worldmap.road.town")}
		}
		return worldMapTrip{play: true, cross: true, line: x.word("editor.worldmap.road.town")}
	}
	point := func(p partyPlace) bool { return b.placePoint(p).Enabled }
	locations := deriveLocations(flow.missions, func(m int) bool { return worldWon(m) && m != n }, func(m int) bool { return b.missionPoint(m).Enabled })
	p := passageOf(flow.missions, flow.campaign, worldWon, won, n, point, locations)
	primary := partyPlace{}
	if len(p.origins) > 0 {
		primary = p.origins[0]
	}
	switch {
	case p.kind == passageNone:
		return worldMapTrip{won: true, line: fmt.Sprintf(x.word("editor.worldmap.road.none"), won)}
	case p.kind == passageBrief:
		return worldMapTrip{won: true, line: fmt.Sprintf(x.word("editor.worldmap.road.brief"), won)}
	case p.crossOnly:
		return worldMapTrip{play: true, cross: true, won: true, line: fmt.Sprintf(x.word("editor.worldmap.road.cross"), won)}
	case len(p.origins) == 0 || !point(primary):
		return worldMapTrip{play: true, cross: true, won: true, line: fmt.Sprintf(x.word("editor.worldmap.road.stands"), won)}
	}
	return worldMapTrip{play: true, won: true, from: worldMapEntry{place: primary, point: "registry"},
		line: fmt.Sprintf(x.word("editor.worldmap.road.map"), won, primary.id)}
}

// partyTownRecord is the record of the party's town as the open mod makes
// it: where the map's opening position stands.
func (s *mapInspectionEdits) partyTownRecord() worldMapEntry {
	e := chapterTownEntry
	if book := s.townsBook(); book != nil && s.workspace != nil && s.workspace.Project != nil {
		_, e, _, _ = townValues(book, s.workspace.Project, chapterTown)
	}
	return worldMapEntry{place: partyPlace{placeTown, e.ID}, town: e}
}

// campaignStartsWith reports that the graph's start node leads straight to
// mission n.
func (s *mapInspectionEdits) campaignStartsWith(n int) bool {
	page := s.CampaignGraph()
	for _, e := range page.Routes {
		if e.From < 0 || e.From >= len(page.Nodes) || e.To < 0 || e.To >= len(page.Nodes) {
			continue
		}
		if to := page.Nodes[e.To]; page.Nodes[e.From].Kind == ui.GraphStart && to.Kind == ui.GraphMission && to.Number == n {
			return true
		}
	}
	return false
}

// worldMapView is the map as the game composes it, with the road of the trip
// to chosen when it has one (startTravel); while a path preview runs, the
// preview's own state, at the frame it has reached.
func (s *mapInspectionEdits) worldMapView(b worldMapEntryBuilder, numbers []int, chosen int, trip worldMapTrip) ui.WorldMapView {
	road := trip.play && !trip.cross
	st := s.worldPlay
	if st == nil {
		st = worldMapPreview(b, numbers, chosen, trip, road)
	}
	v := st.view(worldMapViewInput{})
	v.HideScrolls = true
	if s.worldPlay == nil {
		v.RouteShown = len(v.Route)
	}
	if !road {
		// No party walks: its flag stands off the map.
		v.Position = image.Pt(-worldMapNoPoint.X, -worldMapNoPoint.Y)
	}
	return v
}

// worldMapPreview is the game's world map state standing at the trip's
// origin, travelling to chosen when travel: the road, or for a trip with no
// origin the destination Cross alone (crossOnly, as beginWorldMapTravel sets
// it). The one state the road's picture and the path preview both read.
func worldMapPreview(b worldMapEntryBuilder, numbers []int, chosen int, trip worldMapTrip, travel bool) *worldMapState {
	records := make([]worldMapEntry, len(numbers))
	for i, n := range numbers {
		records[i] = worldMapEntry{place: partyPlace{id: n}, point: "registry"}
	}
	from := trip.from
	if trip.cross {
		from = worldMapEntry{point: "registry"}
	}
	st := b.open(from, records)
	st.crossOnly = trip.cross
	if travel {
		st.startTravel(slices.Index(numbers, chosen))
	}
	return st
}

// toggleWorldPath starts the path preview of the chosen mission's road, or
// ends the one that runs.
func (s *mapInspectionEdits) toggleWorldPath() error {
	if s.worldPlay != nil {
		s.worldPlay = nil
		return nil
	}
	flow, _ := s.shownFlow()
	numbers, _ := s.worldMapMissions()
	if flow == nil || len(numbers) == 0 {
		return wordErr("editor.mod.err.nomission")
	}
	chosen := s.chosenWorldMission(numbers)
	b := worldMapEntryBuilder{assets: s.inspector.worldMapArt(), rows: &flow.missions}
	trip := s.worldMapRoad(flow, b, chosen)
	if !trip.play {
		return errors.New(trip.line)
	}
	s.worldPlay = worldMapPreview(b, numbers, chosen, trip, true)
	return nil
}

// stepWorldPath advances the path preview one paint, as the game's map does
// (tick); the preview ends where the game's travel arrives.
func (s *mapInspectionEdits) stepWorldPath(paints int) {
	for range max(paints, 1) {
		if s.worldPlay != nil && s.worldPlay.tick() {
			s.worldPlay = nil
		}
	}
}

// worldMapMarks are each mission at the point the game reads for it, then
// each town; a mission the registry places takes no drag.
func (s *mapInspectionEdits) worldMapMarks(b worldMapEntryBuilder, numbers []int, chosen int, titles map[int]string) []ui.WorldMapMark {
	x := s.inspector
	var out []ui.WorldMapMark
	for _, n := range numbers {
		m := b.missionPoint(n)
		k := ui.WorldMapMark{Number: n, Label: strconv.Itoa(n), At: m.Anchor, Placed: m.Enabled, Chosen: n == chosen,
			Tip: fmt.Sprintf(x.word("editor.worldmap.mark.tip"), n)}
		if k.Chosen {
			k.Name = titles[n]
		}
		if x.registryPlaces(n) {
			k.Fixed, k.Tip = true, fmt.Sprintf(x.word("editor.worldmap.mark.fixed"), n)
		}
		if titles[n] != "" {
			k.Tip = titles[n] + ". " + k.Tip
		}
		out = append(out, k)
	}
	book := s.townsBook()
	if book == nil {
		return out
	}
	for _, id := range townIDs(book, s.workspace.Project) {
		_, now, _, _ := townValues(book, s.workspace.Project, id)
		if m := b.record(worldMapEntry{place: partyPlace{placeTown, id}, town: now}); m.Enabled {
			name := x.townShown(now)
			out = append(out, ui.WorldMapMark{Label: name, Tip: name, At: m.Anchor, Placed: true, Fixed: true})
		}
	}
	return out
}

// setWorldMapField chooses the page's mission, or writes the chosen
// mission's passage or a mission's point as one edit.
func (s *mapInspectionEdits) setWorldMapField(key, value string) (*ui.InspectionDocument, error) {
	numbers, _ := s.worldMapMissions()
	n, field, v := s.chosenWorldMission(numbers), "", strings.TrimSpace(value)
	switch key {
	case ui.WorldMapPlayKey:
		return nil, s.toggleWorldPath()
	case ui.WorldMapStepKey:
		paints, _ := strconv.Atoi(v)
		s.stepWorldPath(paints)
		return nil, nil
	}
	// Any other edit or choice ends a preview of the old road.
	s.worldPlay = nil
	switch key {
	case worldMapMissionKey:
		return nil, s.chooseWorldMission(v)
	case worldMapPassageKey:
		field = "passage"
		if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(worldMapPassages) {
			v = worldMapPassages[i]
		}
	case worldMapClearKey:
		field, v = "map-point", ""
	case worldMapKey:
		word, rest, _ := strings.Cut(v, " ")
		number, at, _ := strings.Cut(strings.TrimSpace(rest), " ")
		switch word {
		case "choose":
			return nil, s.chooseWorldMission(number)
		case "clear":
			var err error
			if n, err = strconv.Atoi(number); err != nil {
				return nil, wordErr("editor.worldmap.err.move", value)
			}
			field, v = "map-point", ""
		case "move":
			var err error
			if n, err = strconv.Atoi(number); err != nil {
				return nil, wordErr("editor.worldmap.err.move", value)
			}
			field, v = "map-point", strings.TrimSpace(at)
			if v == "" {
				return nil, wordErr("editor.worldmap.err.point", value)
			}
		default:
			return nil, wordErr("editor.worldmap.err.move", value)
		}
	default:
		return nil, wordErr("editor.towns.err.gone")
	}
	if err := s.campaignLocked(); err != nil {
		return nil, err
	}
	return s.changeWorkspace(func(w *editorWorkspaceState) error {
		at, err := s.campaignRow(w, n)
		if err != nil {
			return err
		}
		if err := s.setRowPlace(w, at, field, v); err != nil {
			return err
		}
		_, err = s.missionDraft(w)
		return err
	})
}

// chosenWorldMission is the page's chosen mission among numbers: the first
// when none is chosen or the chosen one is no longer shown (after an undo).
func (s *mapInspectionEdits) chosenWorldMission(numbers []int) int {
	if slices.Contains(numbers, s.worldMission) || len(numbers) == 0 {
		return s.worldMission
	}
	return numbers[0]
}

// chooseWorldMission makes mission number the page's chosen mission; it is
// no edit.
func (s *mapInspectionEdits) chooseWorldMission(number string) error {
	n, err := strconv.Atoi(strings.TrimSpace(number))
	numbers, _ := s.worldMapMissions()
	if err != nil || !slices.Contains(numbers, n) {
		return wordErr("editor.worldmap.err.mission", number)
	}
	s.worldMission = n
	return nil
}

// setRowPlace sets row at's passage, or its map point "X,Y" in the towns'
// form (MovedTo), empty taking it away; write_mission writes through it.
func (s *mapInspectionEdits) setRowPlace(w *editorWorkspaceState, at int, key, value string) error {
	x := s.inspector
	if !x.worldMapTakesRows() {
		return wordErr("editor.worldmap.err.catalog")
	}
	m := &w.Project.Missions[at]
	switch key {
	case "passage":
		if value != "" && !slices.Contains(mod.Passages, value) {
			return wordErr("editor.worldmap.err.passage", value)
		}
		m.Passage = value
		return nil
	case "briefing-screen":
		if value != "" && !slices.Contains(mod.BriefingScreens, value) {
			return wordErr("editor.worldmap.err.briefing_screen", value)
		}
		m.BriefingScreen = value
		return nil
	case "map-point":
		if value == "" {
			m.MapPoint = nil
			return nil
		}
		if x.registryPlaces(m.Number) {
			return wordErr("editor.worldmap.mark.fixed", m.Number)
		}
		xs, ys, _ := strings.Cut(value, ",")
		px, errX := strconv.Atoi(strings.TrimSpace(xs))
		py, errY := strconv.Atoi(strings.TrimSpace(ys))
		if errX != nil || errY != nil {
			return wordErr("editor.worldmap.err.point", value)
		}
		var now town.MapPoint
		if m.MapPoint != nil {
			now = *m.MapPoint
		}
		// The point is clamped so its click rectangle lies inside the map's
		// picture (ComposeWorldMap), which the reader needs.
		size := worldMapPointSize
		if _, r, ok := now.Stated(); ok {
			size = r.Size()
		}
		low := size.Div(2)
		high := worldMapSize.Sub(size).Add(low)
		at := image.Pt(min(max(px, low.X), max(low.X, high.X)), min(max(py, low.Y), max(low.Y, high.Y)))
		moved := now.MovedTo(at, size)
		m.MapPoint = &moved
		return nil
	}
	return wordErr("editor.mod.err.nomission")
}
