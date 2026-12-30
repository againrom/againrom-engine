package game

import (
	"errors"
	"fmt"
	"image"
	"maps"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/herokind"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// The World map page's keys: the chosen mission, its passage, its briefing
// screen, the button that takes its point away, and the map, whose value
// "choose N" chooses mission N, "move N X,Y" gives it a point (a click or a
// drag), "clear N" takes it away and "press X,Y" presses the running preview.
const (
	worldMapMissionKey  = "mission"
	worldMapPassageKey  = "passage"
	worldMapBriefingKey = "briefing-screen"
	worldMapRoadKey     = "road-from"
	worldMapKey         = "map"
	worldMapClearKey    = "clear"
)

// worldMapPassages are the passage choice's values in order: the game's
// default, then each value a row's passage takes. worldMapBriefings are the
// briefing choice's: no scroll, then the scroll.
var (
	worldMapPassages  = []string{"", mod.PassageMap, mod.PassageBrief, mod.PassageNone}
	worldMapBriefings = []string{"", mod.BriefingScroll}
)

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
// mission rows on this page: its records come from the registry and a win
// travels. A base with its own catalog reads a row's point for an added
// mission alone and never its passage; the page offers neither.
func (x *MapInspector) worldMapTakesRows() bool {
	d := x.worldMapArt().desc
	return d != nil && d.Records == "registry" && d.Page.WinTravel
}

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
// passage with its briefing scroll and the road the game draws to it, then the map with a mark at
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
	b := s.worldMapEntries(flow)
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
	trip := s.worldMapRoad(flow, b, chosen)
	walker := trip.passage.walker
	if walker == mod.PartyMain {
		walker = x.word("editor.worldmap.party.main")
	}
	out = append(out, x.pageLine(ui.NoteInfo, "party", "", fmt.Sprintf(x.word("editor.worldmap.party"), walker)))
	if trip.chosen {
		out = append(out, x.passageFields(b, chosen, numbers, marks, trip)...)
	}
	out = append(out, x.pageLine(ui.NoteInfo, "road", "", trip.line))
	play := ui.InspectionField{Key: ui.WorldMapPlayKey, Label: x.word("editor.worldmap.play"), Meaning: x.word("editor.worldmap.play.hint"), Action: true}
	switch {
	case s.worldPlay != nil && s.worldPlay.scroll:
		play.Label = x.word("editor.worldmap.play.start")
	case !trip.play:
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
	_, scrollable := ui.WorldMapCardScroll(view, 0)
	if s.worldPlay != nil {
		// The preview is the game's picture: no label of the page covers it.
		marks = nil
	}
	out = append(out, ui.InspectionField{Key: worldMapKey, Label: x.word("editor.worldmap.map"), Meaning: x.word("editor.worldmap.map.hint"),
		Text: true, TextValue: strings.Join(points, "; "), WorldMap: &ui.InspectionWorldMap{
			Picture: ui.ComposeWorldMap(view), Marks: marks, Playing: s.worldPlay != nil, Scrollable: scrollable}})
	return out
}

// worldMapEntries is the record builder of the campaign flow: the install's
// map, flow's rows, the texts flow's fork serves and the open mod's town.
func (s *mapInspectionEdits) worldMapEntries(flow *campaignFlow) worldMapEntryBuilder {
	x, in := s.inspector, flow.in
	if in == nil {
		in = &InstallResources{Archives: x.archives, Table: x.table}
	}
	return worldMapEntryBuilder{assets: x.worldMapArt(), in: in, rows: &flow.missions, party: s.partyTownRecord().town}
}

// passageFields are the choices of how mission n opens: its passage, where
// its road starts (any other placed mission of numbers; a new game's road
// starts at the party's town) and the briefing scroll before it, with a
// warning when the scroll has no text to hold. The one builder of them.
func (x *MapInspector) passageFields(b worldMapEntryBuilder, n int, numbers []int, marks []ui.WorldMapMark, trip worldMapTrip) []ui.InspectionField {
	row := mod.Mission{}
	if r := b.missionRow(n); r != nil {
		row = *r
	}
	passage := ui.InspectionField{Key: worldMapPassageKey, Label: x.word("editor.worldmap.passage"), Meaning: x.word("editor.worldmap.passage.hint"),
		Value:   int64(max(0, slices.Index(worldMapPassages, row.Passage))),
		Choices: x.wordChoices("editor.worldmap.passage.default", "editor.worldmap.passage.map", "editor.worldmap.passage.brief", "editor.worldmap.passage.none")}
	if trip.start {
		passage.Label, passage.Meaning = x.word("editor.worldmap.passage.start"), x.word("editor.worldmap.passage.start.hint")
		passage.Choices = x.wordChoices("editor.worldmap.passage.start.default", "editor.worldmap.passage.start.map", "editor.worldmap.passage.brief", "editor.worldmap.passage.none")
		if row.Passage != mod.PassageBrief {
			// A new game shows no black text screen: only a row that names it
			// lists it.
			passage.Choices = slices.Delete(passage.Choices, 2, 3)
		}
	}
	briefing := ui.InspectionField{Key: worldMapBriefingKey, Label: x.word("editor.worldmap.briefing"), Meaning: x.word("editor.worldmap.briefing.hint"),
		Value:   int64(max(0, slices.Index(worldMapBriefings, row.BriefingScreen))),
		Choices: x.wordChoices("editor.worldmap.briefing.none", "editor.worldmap.briefing.scroll")}
	if row.Passage == mod.PassageBrief {
		off := x.word("editor.worldmap.briefing.off")
		return []ui.InspectionField{passage, {Key: worldMapBriefingKey, Label: briefing.Label, ReadOnly: true, Text: true, TextValue: off,
			Lines: []ui.InspectionLine{{Text: off}}}}
	}
	out := []ui.InspectionField{passage}
	if !trip.start && (row.Passage == "" || row.Passage == mod.PassageMap) {
		road := ui.InspectionField{Key: worldMapRoadKey, Label: x.word("editor.worldmap.roadfrom"), Meaning: x.word("editor.worldmap.roadfrom.hint"),
			Value: int64(row.RoadFrom), Choices: []ui.InspectionChoice{x.textChoice(0, x.word("editor.worldmap.roadfrom.default"))}}
		for _, m := range numbers {
			placed := slices.ContainsFunc(marks, func(k ui.WorldMapMark) bool { return k.Number == m && k.Placed })
			if m != n && placed || m == row.RoadFrom {
				road.Choices = append(road.Choices, x.textChoice(int64(m), strconv.Itoa(m)))
			}
		}
		out = append(out, road)
	}
	out = append(out, briefing)
	if row.BriefingScreen == mod.BriefingScroll && !b.briefingHeld(n) {
		out = append(out, x.pageLine(ui.NoteWarning, "nobriefing", "", fmt.Sprintf(x.word("editor.worldmap.briefing.empty"), n)))
	}
	return out
}

// briefingHeld reports that mission n has a world-map briefing: its row's, or
// the text file's.
func (b worldMapEntryBuilder) briefingHeld(n int) bool {
	if row := b.missionRow(n); row != nil && strings.TrimSpace(row.Brief) != "" {
		return true
	}
	return b.in != nil && b.in.Archives != nil && b.in.Archives.Containers != nil &&
		installText(b.in.Archives.Containers, missionBriefMapSource.at(n), TextCode{}).present()
}

// worldMapTrip is what the game shows when mission n is reached on the world
// map: play says the preview has something to play; passage is the game's
// decision it plays; from is the origin record the party stands at; cross is
// the destination Cross alone at n's point, no party walking (the game's
// crossOnly); line is the page's line of it, the button's reason when play is
// false; chosen says n's row chooses its passage, and start that a new game
// opens n.
type worldMapTrip struct {
	rows                       *mod.MissionData
	play, cross, chosen, start bool
	passage                    passage
	from                       worldMapEntry
	line                       string
}

type worldMapPath struct {
	heroPlay
	page     ui.CampaignGraphPage
	missions mod.MissionData
	reach    map[int]ui.HeroAudience
}

func (path worldMapPath) canWin(n int) bool {
	// A mission standing alone on the graph has no incoming restriction.
	return path.reach[n] == 0 || path.reach[n]&path.heroes != 0
}

// The graph keeps each destination's heroes even where an arrow has no
// label. Preview the first distinct trip in hero picture order.
func (s *mapInspectionEdits) worldMapRoad(flow *campaignFlow, b worldMapEntryBuilder, n int) worldMapTrip {
	page := s.CampaignGraph()
	reach := map[int]ui.HeroAudience{}
	splitGuests := false
	for _, node := range page.Nodes {
		if node.Kind == ui.GraphMission {
			reach[node.Number] = node.ReachedBy
			if node.GuestAfter != 0 && node.ReachedBy != ui.EveryHero {
				splitGuests = true
			}
		}
	}
	type route struct {
		trip   worldMapTrip
		heroes ui.HeroAudience
	}
	var routes []route
	for _, m := range flow.missions.Missions {
		if slices.ContainsFunc(m.Party, func(g mod.GuestMember) bool { return g.Heroes() != herokind.Every }) {
			splitGuests = true
			break
		}
	}
	for _, play := range heroPlays(flow.campaign, splitGuests) {
		rows := flow.missions
		if splitGuests {
			rows = rows.ForHero(play.kind)
		}
		path := worldMapPath{play, page, rows, reach}
		if !path.canWin(n) {
			continue
		}
		t := s.worldMapTripFor(path, b, n)
		t.rows = &path.missions
		if t.passage.walker == "" {
			t.passage.walker = missionWalker(path.missions, n)
		}
		i := slices.IndexFunc(routes, func(r route) bool {
			p, q := r.trip.passage, t.passage
			return p.won == q.won && p.walker == q.walker && p.kind == q.kind && p.crossOnly == q.crossOnly && p.scroll == q.scroll &&
				(p.kind != passageMap || p.crossOnly || slices.Equal(p.origins, q.origins))
		})
		if i < 0 {
			routes = append(routes, route{t, play.heroes})
		} else {
			routes[i].heroes |= play.heroes
		}
	}
	// At least one of the graph's plays reaches n. The passage controls
	// apply to a win even if the first hero gets the mission in town.
	first := routes[0].trip
	if len(routes) == 1 {
		return first
	}
	word := s.inspector.word
	placed := b.missionPoint(n).Enabled
	differentParties := slices.ContainsFunc(routes, func(other route) bool { return other.trip.passage.walker != first.passage.walker })
	var lines []string
	for _, r := range routes {
		first.chosen = first.chosen || r.trip.chosen
		line := r.trip.line
		if !placed && !r.trip.passage.scroll {
			source := word("editor.mod.play.given")
			if r.trip.chosen {
				source = fmt.Sprintf("%s %d", word("editor.mod.play.after"), r.trip.passage.won)
			}
			line = source + ". " + line
		}
		if differentParties {
			line = fmt.Sprintf(word("editor.worldmap.party"), r.trip.passage.walker) + " " + line
		}
		lines = append(lines, ui.HeroNames(r.heroes, word)+": "+line)
	}
	first.line = strings.Join(lines, " ")
	return first
}

func (s *mapInspectionEdits) worldMapTripFor(path worldMapPath, b worldMapEntryBuilder, n int) worldMapTrip {
	x := s.inspector
	point := func(p partyPlace) bool { return b.placePoint(p).Enabled }
	placed := point(partyPlace{placeMission, n})
	home := s.partyTownRecord()
	won, ok := openedBy(path.missions, path.c, path.canWin, n)
	start := !ok && campaignStartsWith(path.page, n)
	if !ok && !start {
		if !placed {
			return worldMapTrip{line: x.word("editor.worldmap.road.nopoint")}
		}
		walks := b.record(home).Enabled
		return worldMapTrip{play: true, cross: !walks, passage: passage{to: n, kind: passageMap, crossOnly: !walks}, from: home, line: x.word("editor.worldmap.road.town")}
	}
	var wins []int
	if !start {
		wins = path.winsBefore(n)
	}
	locations := playedLocations(path.missions, wins, func(m int) bool { return b.missionPoint(m).Enabled })
	p := passageOf(path.missions, path.c, func(m int) bool { return slices.Contains(wins, m) }, won, n, point, locations)
	p.scroll = p.scroll && p.kind != passageBrief
	t := worldMapTrip{chosen: true, start: start, play: p.kind == passageMap || p.scroll}
	line := func(word string, args ...any) string {
		if start {
			return x.word("editor.worldmap.start." + word)
		}
		return fmt.Sprintf(x.word("editor.worldmap.road."+word), append([]any{won}, args...)...)
	}
	switch {
	case !placed && !p.scroll:
		t.line = x.word("editor.worldmap.road.nopoint")
	case p.kind == passageNone && p.scroll:
		t.line = line("only")
	case p.kind == passageNone:
		t.line = line("none")
	case p.kind == passageBrief:
		t.line = line("brief")
	case p.crossOnly:
		t.line = line("cross")
	default:
		// A split party has a road from each origin: the picture starts one at
		// every origin with a point, the first of them as the party's.
		p.origins = slices.DeleteFunc(slices.Clone(p.origins), func(o partyPlace) bool { return !point(o) })
		switch len(p.origins) {
		case 0:
			p.crossOnly, t.line = true, line("stands")
		case 1:
			t.line = line("map", p.origins[0].id)
		default:
			ids := make([]string, len(p.origins))
			for i, o := range p.origins {
				ids[i] = strconv.Itoa(o.id)
			}
			t.line = line("split", strings.Join(ids, ", "))
		}
		if len(p.origins) > 0 {
			t.from = worldMapEntry{place: p.origins[0], point: "registry"}
		}
	}
	if start {
		t.from = home
	}
	if p.scroll && p.kind != passageNone {
		t.line += " " + x.word("editor.worldmap.road.scroll")
	}
	t.passage, t.cross = p, p.kind == passageMap && p.crossOnly
	return t
}

// winsBefore are the missions the page takes for won when mission n opens, in
// play order: those whose arrows on the campaign graph lead to n and to which
// none leads back from it, ascending, then the ones that open each other up
// to n (openedBy).
func (path worldMapPath) winsBefore(n int) []int {
	page := path.page
	reached := func(ahead bool) map[int]bool {
		out, seen, queue := map[int]bool{}, make([]bool, len(page.Nodes)), []int(nil)
		for i, node := range page.Nodes {
			if node.Kind == ui.GraphMission && node.Number == n {
				queue = append(queue, i)
			}
		}
		for len(queue) > 0 {
			at := queue[0]
			queue = queue[1:]
			for _, e := range page.Routes {
				if e.Heroes != 0 && e.Heroes&path.heroes == 0 {
					continue
				}
				from, to := e.From, e.To
				if !ahead {
					from, to = to, from
				}
				if from != at || to < 0 || to >= len(seen) || seen[to] {
					continue
				}
				if node := page.Nodes[to]; node.Kind == ui.GraphMission {
					if !path.canWin(node.Number) {
						continue
					}
					out[node.Number] = true
				}
				seen[to], queue = true, append(queue, to)
			}
		}
		return out
	}
	var line []int
	for x := n; ; {
		prev, ok := openedBy(path.missions, path.c, path.canWin, x)
		if !ok || prev == n || slices.Contains(line, prev) {
			break
		}
		line, x = append(line, prev), prev
	}
	slices.Reverse(line)
	ahead := reached(true)
	before := slices.DeleteFunc(slices.Sorted(maps.Keys(reached(false))), func(m int) bool {
		return m == n || ahead[m] || slices.Contains(line, m)
	})
	return append(before, line...)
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
func campaignStartsWith(page ui.CampaignGraphPage, n int) bool {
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
	st := s.worldPlay
	if st == nil {
		trip.passage.scroll = false
		st = worldMapPreview(b, numbers, chosen, trip, trip.play && !trip.cross && trip.passage.kind == passageMap)
	}
	v := st.view(s.inspector.worldMapViewInput(st))
	v.HideScrolls = st.briefed == 0
	if s.worldPlay == nil {
		// Every road is drawn whole, a longer one past the first one's end too.
		v.RouteShown = st.routePoints()
	}
	return v
}

// worldMapViewInput is the fonts and words the game draws its world map with.
func (x *MapInspector) worldMapViewInput(st *worldMapState) worldMapViewInput {
	in := worldMapViewInput{font: x.body, detail: x.cardFont, task: st.frame, preview: true}
	if in.font == nil {
		in.font = x.font
	}
	if x.panelWords != nil {
		in.words = *x.panelWords
	}
	return in
}

// worldMapPreview is the game's world map state standing at the trip's
// origin, readied for the trip's passage as beginWorldMapTravel readies it:
// the briefing scroll holds it, else travel starts it. The one state the
// road's picture and the path preview both read.
func worldMapPreview(b worldMapEntryBuilder, numbers []int, chosen int, trip worldMapTrip, travel bool) *worldMapState {
	if trip.passage.scroll {
		// The page stands the chosen mission's scroll alone.
		numbers = []int{chosen}
	}
	records := make([]worldMapEntry, len(numbers))
	for i, n := range numbers {
		records[i] = worldMapEntry{place: partyPlace{id: n}, point: "registry"}
		if n == chosen && trip.passage.scroll {
			records[i].text, records[i].admission = "mission-files", "mission"
		}
	}
	from := trip.from
	if trip.cross && !trip.start {
		from = worldMapEntry{point: "registry"}
	}
	if trip.rows != nil {
		b.rows = trip.rows
	}
	st := b.open(from, records)
	if trip.start {
		st.homeTown = trip.from.town
	}
	i := slices.Index(numbers, chosen)
	if !st.holdPassage(b, trip.passage, i) && travel {
		st.startTravel(i)
	}
	return st
}

// continueWorldPath starts travel or ends the preview at immediate entry.
func (s *mapInspectionEdits) continueWorldPath() {
	if i, travel, ok := s.worldPlay.endScroll(); !ok || !travel || !s.worldPlay.startTravel(i) {
		s.worldPlay = nil
	}
}

// hoverWorldPath is the pointer on a briefed preview's map: the scroll under
// it unrolls as in the game.
func (s *mapInspectionEdits) hoverWorldPath(p image.Point) {
	if st := s.worldPlay; st != nil && st.briefed > 0 {
		st.hover(func() ui.WorldMapView { return st.view(s.inspector.worldMapViewInput(st)) }, p)
	}
}

// pressWorldPath is a press on the preview's map as the game takes it: the
// briefing waits for its card, and a press during travel skips it.
func (s *mapInspectionEdits) pressWorldPath(p image.Point) {
	st := s.worldPlay
	if st == nil {
		return
	}
	if !st.scroll {
		st.skipTravel()
	} else if briefingCardAt(st.view(s.inspector.worldMapViewInput(st)), p) {
		s.continueWorldPath()
	}
}

// toggleWorldPath starts the path preview of the chosen mission's road; while
// one runs it presses the briefing scroll or stops the preview.
func (s *mapInspectionEdits) toggleWorldPath() error {
	if s.worldPlay != nil {
		if s.worldPlay.scroll {
			s.continueWorldPath()
		} else {
			s.worldPlay = nil
		}
		return nil
	}
	flow, _ := s.shownFlow()
	numbers, _ := s.worldMapMissions()
	if flow == nil || len(numbers) == 0 {
		return wordErr("editor.mod.err.nomission")
	}
	chosen := s.chosenWorldMission(numbers)
	b := s.worldMapEntries(flow)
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
// mission's passage, its briefing screen or a mission's point as one edit.
func (s *mapInspectionEdits) setWorldMapField(key, value string) (*ui.InspectionDocument, error) {
	numbers, _ := s.worldMapMissions()
	n, field, v := s.chosenWorldMission(numbers), "", strings.TrimSpace(value)
	if step, ok := strings.CutPrefix(v, "scroll "); ok && key == worldMapKey {
		if st := s.worldPlay; st != nil && st.briefed > 0 {
			if delta, err := strconv.Atoi(step); err == nil && (delta == -1 || delta == 1) {
				st.moveCard(func() ui.WorldMapView { return st.view(s.inspector.worldMapViewInput(st)) }, delta)
			}
		}
		return nil, nil
	}
	if at, ok := strings.CutPrefix(v, "press "); ok && key == worldMapKey {
		var p image.Point
		if _, err := fmt.Sscanf(at, "%d,%d", &p.X, &p.Y); err != nil {
			return nil, wordErr("editor.worldmap.err.point", at)
		}
		s.pressWorldPath(p)
		return nil, nil
	}
	if at, ok := strings.CutPrefix(v, "hover "); ok && key == worldMapKey {
		var p image.Point
		if _, err := fmt.Sscanf(at, "%d,%d", &p.X, &p.Y); err != nil {
			return nil, wordErr("editor.worldmap.err.point", at)
		}
		s.hoverWorldPath(p)
		return nil, nil
	}
	switch key {
	case ui.WorldMapPlayKey:
		if v == ui.WorldMapPlayStop {
			s.worldPlay = nil
			return nil, nil
		}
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
	case worldMapRoadKey:
		field = "road-from"
	case worldMapBriefingKey:
		field = "briefing-screen"
		if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(worldMapBriefings) {
			v = worldMapBriefings[i]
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

// setRowPlace sets row at's passage, its briefing screen, or its map point "X,Y" in the towns'
// form (MovedTo), empty taking it away; a mission's field write goes through it.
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
	case "road-from":
		from := 0
		if value != "" && value != "0" {
			numbers, _ := s.worldMapMissions()
			n, err := strconv.Atoi(value)
			if err != nil || n == m.Number || !slices.Contains(numbers, n) {
				return wordErr("editor.worldmap.err.roadfrom", value)
			}
			from = n
		}
		m.RoadFrom = from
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
