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
// drag), "move town N X,Y" moves a town of the mod, "clear N" takes it away
// and "press X,Y" presses the running preview.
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
		x.worldArt = loadWorldMapAssets(x.picturesFrom(), nil)
	}
	return x.worldArt
}

// showsPassages reports that the base's map shows the way into a mission as
// its row states it. A base with its own catalog of places lets the party
// choose where to go; it reads a mission's point and no passage of it.
func (x *MapInspector) showsPassages() bool {
	return x.worldMapArt().desc.leadsIntoMissions()
}

// gamePlaces reports that the game itself, without a mod, has a place for
// mission n.
func (b worldMapEntryBuilder) gamePlaces(n int) bool {
	b = worldMapEntryBuilder{assets: b.assets, rows: &mod.MissionData{}}
	return b.record(b.listEntry(n)).Enabled
}

// listEntry is mission n as the map's own list of places enters it: the
// registry's, or the catalog's record.
func (b worldMapEntryBuilder) listEntry(n int) worldMapEntry {
	if b.assets != nil && b.assets.desc != nil && b.assets.desc.Records == "catalog" {
		return worldMapEntry{place: secondMission(n), point: "catalog"}
	}
	return worldMapEntry{place: partyPlace{id: n}, point: "registry"}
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
	_, _, own := s.workspace.Project.data().Missions.PointOf(chosen)
	if own {
		label, hint := x.word("editor.worldmap.clear"), x.word("editor.worldmap.clear.hint")
		if b.gamePlaces(chosen) {
			label, hint = x.word("editor.worldmap.clear.game"), x.word("editor.worldmap.clear.game.hint")
		}
		out = append(out, ui.InspectionField{Key: worldMapClearKey, Label: label, Meaning: hint, Action: true})
	}
	if others := s.pointModsBeside(chosen); len(others) > 0 {
		word := "editor.worldmap.other"
		if own {
			word = "editor.worldmap.both"
		}
		out = append(out, x.pageLine(ui.NoteInfo, "other", "", fmt.Sprintf(x.word(word), chosen, strings.Join(others, ", "))))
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
	out = append(out, s.townsOffRoad(b)...)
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

// townsOffRoad are the notes of the mod's towns off the painted roads.
func (s *mapInspectionEdits) townsOffRoad(b worldMapEntryBuilder) []ui.InspectionField {
	x, book := s.inspector, s.townsBook()
	if book == nil {
		return nil
	}
	graph := b.assets.mode(0).graph
	if graph == nil {
		return nil
	}
	nameOf := s.townNamer(s.workspace.Project)
	var out []ui.InspectionField
	for _, id := range townIDs(book, s.workspace.Project) {
		_, now, rec, inGame := townValues(book, s.workspace.Project, id)
		if inGame || rec == nil || rec.Off {
			continue
		}
		m := b.record(worldMapEntry{place: partyPlace{placeTown, id}, town: now})
		if !m.Enabled {
			continue
		}
		if d := m.Anchor.Sub(graph.nearestNode(m.Anchor)); d.X*d.X+d.Y*d.Y > 20*20 {
			out = append(out, x.pageLine(ui.NoteInfo, "offroad."+strconv.Itoa(id), "", fmt.Sprintf(x.word("editor.worldmap.town.offroad"), nameOf(now))))
		}
	}
	return out
}

// pointModsBeside are the mods loaded with the open one that give mission n a
// world-map point too.
func (s *mapInspectionEdits) pointModsBeside(n int) []string {
	m := s.inspector.mod
	if m == nil || m.loaded == nil {
		return nil
	}
	return slices.DeleteFunc(m.loaded.Missions.PointMods(n), func(id string) bool { return id == m.id })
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
	if !s.inspector.showsPassages() {
		return s.chosenRoad(flow, page, b, n)
	}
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
	if len(routes) == 0 {
		return worldMapTrip{passage: passage{to: n, walker: missionWalker(flow.missions, n)}, line: s.inspector.word("editor.worldmap.road.noway")}
	}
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

// chosenRoad is the road to mission n on a map whose player chooses where to
// go: from the first place the campaign graph leads to n from, else from the
// mission whose ordinary departure adds n. The graph draws no arrow for a
// departure, and its gates do not matter to the picture.
func (s *mapInspectionEdits) chosenRoad(flow *campaignFlow, page ui.CampaignGraphPage, b worldMapEntryBuilder, n int) worldMapTrip {
	x := s.inspector
	t := worldMapTrip{passage: passage{to: n, kind: passageMap, walker: missionWalker(flow.missions, n)}, line: x.word("editor.worldmap.road.free")}
	if !b.record(b.listEntry(n)).Enabled {
		t.line = x.word("editor.worldmap.road.nopoint")
		return t
	}
	won := func(m int) bool {
		t.from, t.passage.won = b.listEntry(m), m
		t.line = fmt.Sprintf(x.word("editor.worldmap.road.map"), m, m)
		return b.record(t.from).Enabled
	}
	for _, e := range page.Routes {
		if min(e.From, e.To) < 0 || max(e.From, e.To) >= len(page.Nodes) || page.Nodes[e.To].Kind != ui.GraphMission || page.Nodes[e.To].Number != n {
			continue
		}
		at := page.Nodes[e.From]
		if at.Kind == ui.GraphHandout {
			// A town's building hands the mission out: the town is left.
			i := slices.IndexFunc(page.Nodes, func(p ui.CampaignGraphNode) bool { return p.Kind == ui.GraphTown && slices.Contains(p.Region, e.From) })
			if i < 0 {
				continue
			}
			at = page.Nodes[i]
		}
		switch at.Kind {
		case ui.GraphMission:
			t.play = won(at.Number)
		case ui.GraphTown:
			t.from, t.passage.won, t.line = s.townRecord(at.Number), 0, x.word("editor.worldmap.road.town")
			t.play = b.record(t.from).Enabled
		}
		if t.play {
			return t
		}
	}
	for _, d := range secondDepartures {
		if slices.ContainsFunc(d.exits, func(e secondDepartureExit) bool { return e.target == secondMission(n) }) {
			if t.play = won(d.from); t.play {
				return t
			}
		}
	}
	t.from, t.passage.won, t.line = worldMapEntry{}, 0, x.word("editor.worldmap.road.free")
	return t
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
func (s *mapInspectionEdits) partyTownRecord() worldMapEntry { return s.townRecord(chapterTown) }

// townRecord is the record of town id as the open mod makes it.
func (s *mapInspectionEdits) townRecord(id int) worldMapEntry {
	e := chapterTownEntry
	if book := s.townsBook(); book != nil && s.workspace != nil && s.workspace.Project != nil {
		_, e, _, _ = townValues(book, s.workspace.Project, id)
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
		records[i] = b.listEntry(n)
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
// each town: a town of the mod takes a drag, a town of the game none. A
// mission's tip names the others that stand on its point.
func (s *mapInspectionEdits) worldMapMarks(b worldMapEntryBuilder, numbers []int, chosen int, titles map[int]string) []ui.WorldMapMark {
	x := s.inspector
	var out []ui.WorldMapMark
	for _, n := range numbers {
		m := b.record(b.listEntry(n))
		k := ui.WorldMapMark{Number: n, Label: strconv.Itoa(n), At: m.Anchor, Placed: m.Enabled, Chosen: n == chosen,
			Tip: fmt.Sprintf(x.word("editor.worldmap.mark.tip"), n)}
		if k.Chosen {
			k.Name = titles[n]
		}
		if titles[n] != "" {
			k.Tip = titles[n] + ". " + k.Tip
		}
		out = append(out, k)
	}
	for i := range out {
		var here []string
		for j, k := range out {
			if j != i && k.Placed && out[i].Placed && k.At == out[i].At {
				here = append(here, strconv.Itoa(k.Number))
			}
		}
		if len(here) > 0 {
			out[i].Tip += " " + fmt.Sprintf(x.word("editor.worldmap.mark.shared"), strings.Join(here, ", "))
		}
	}
	book := s.townsBook()
	if book == nil {
		return out
	}
	nameOf := s.townNamer(s.workspace.Project)
	for _, id := range townIDs(book, s.workspace.Project) {
		_, now, rec, inGame := townValues(book, s.workspace.Project, id)
		if m := b.record(worldMapEntry{place: partyPlace{placeTown, id}, town: now}); m.Enabled {
			name := nameOf(now)
			k := ui.WorldMapMark{Town: id, Label: name, Tip: name, At: m.Anchor, Placed: true, Fixed: true}
			if !inGame && rec != nil && !rec.Off {
				k.Tip, k.Fixed = fmt.Sprintf(x.word("editor.worldmap.town.tip"), name), false
			}
			out = append(out, k)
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
	townNumber := ""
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
			if number == "town" {
				var point string
				townNumber, point, _ = strings.Cut(strings.TrimSpace(at), " ")
				field, v = "town-point", strings.TrimSpace(point)
				if v == "" {
					return nil, wordErr("editor.worldmap.err.point", value)
				}
			} else {
				var err error
				if n, err = strconv.Atoi(number); err != nil {
					return nil, wordErr("editor.worldmap.err.move", value)
				}
				field, v = "map-point", strings.TrimSpace(at)
				if v == "" {
					return nil, wordErr("editor.worldmap.err.point", value)
				}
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
		if field == "town-point" {
			if err := s.setTownPoint(w, townNumber, v); err != nil {
				return err
			}
		} else if field == "map-point" {
			if _, _, held := w.Project.data().Missions.PointOf(n); !held && !slices.Contains(numbers, n) {
				return wordErr("editor.worldmap.err.mission", strconv.Itoa(n))
			}
			if err := s.setMissionPoint(w, n, v); err != nil {
				return err
			}
		} else {
			at, err := s.campaignRow(w, n)
			if err != nil {
				return err
			}
			if err := s.setRowPlace(w, at, field, v); err != nil {
				return err
			}
		}
		_, err := s.missionDraft(w)
		return err
	})
}

// setMissionPoint gives mission n the point "X,Y" of the map, or takes away
// the point the mod gives it when value is empty. The mission's row holds it
// when it states a map-point already or adds the mission; else a
// [[mission-point]] table does, so a mission of the game gets no row for it.
func (s *mapInspectionEdits) setMissionPoint(w *editorWorkspaceState, n int, value string) error {
	d := w.Project
	table := slices.IndexFunc(d.Points, func(p mod.MissionPoint) bool { return p.Number == n })
	row := slices.IndexFunc(d.Missions, func(m mod.Mission) bool { return m.Number == n && !m.Off && m.MapPoint != nil })
	if value == "" {
		if table >= 0 {
			d.Points = slices.Delete(d.Points, table, table+1)
		}
		if row >= 0 {
			d.Missions[row].MapPoint = nil
		}
		return nil
	}
	if row < 0 && table < 0 {
		row = s.addedRow(w, n)
	}
	var now town.MapPoint
	switch {
	case table >= 0:
		now = d.Points[table].MapPoint
	case row >= 0 && d.Missions[row].MapPoint != nil:
		now = *d.Missions[row].MapPoint
	}
	moved, err := movedWorldPoint(now, value)
	if err != nil {
		return err
	}
	switch {
	case table >= 0:
		d.Points[table].MapPoint = moved
	case row >= 0:
		d.Missions[row].MapPoint = &moved
	default:
		d.Points = append(d.Points, mod.MissionPoint{Mod: w.Package.ID, File: mod.MissionsFile, Number: n, MapPoint: moved})
	}
	return nil
}

// movedWorldPoint is now moved to the point "X,Y" of value, kept on the map.
func movedWorldPoint(now town.MapPoint, value string) (town.MapPoint, error) {
	xs, ys, _ := strings.Cut(value, ",")
	px, errX := strconv.Atoi(strings.TrimSpace(xs))
	py, errY := strconv.Atoi(strings.TrimSpace(ys))
	if errX != nil || errY != nil {
		return town.MapPoint{}, wordErr("editor.worldmap.err.point", value)
	}
	// The point is clamped so its click rectangle lies inside the map's
	// picture (ComposeWorldMap), which the reader needs.
	size := worldMapPointSize
	if _, r, ok := now.Stated(); ok {
		size = r.Size()
	}
	low := size.Div(2)
	high := worldMapSize.Sub(size).Add(low)
	return now.MovedTo(image.Pt(min(max(px, low.X), max(low.X, high.X)), min(max(py, low.Y), max(low.Y, high.Y))), size), nil
}

// setTownPoint moves the mod's town number to the point "X,Y" of value.
func (s *mapInspectionEdits) setTownPoint(w *editorWorkspaceState, number, value string) error {
	n, err := strconv.Atoi(number)
	if err != nil {
		return wordErr("editor.worldmap.err.town", number)
	}
	i := slices.IndexFunc(w.Project.TownRecords, func(r mod.TownRecord) bool { return r.Entry.ID == n && !r.Off })
	if i < 0 {
		return wordErr("editor.worldmap.err.town", number)
	}
	book := s.townsBook()
	if book == nil {
		return wordErr("editor.worldmap.err.town", number)
	}
	if _, inGame := book.catalog.Town(n); inGame {
		return wordErr("editor.worldmap.err.town", number)
	}
	moved, err := movedWorldPoint(w.Project.TownRecords[i].Entry.MapPoint, value)
	if err != nil {
		return err
	}
	w.Project.TownRecords[i].Entry.MapPoint = moved
	if !slices.ContainsFunc(w.Project.TownRecords[i].Fields, func(f mod.PatchField) bool { return f.Name == "map-point" }) {
		w.Project.TownRecords[i].Fields = append(slices.Clone(w.Project.TownRecords[i].Fields), mod.PatchField{Name: "map-point"})
	}
	return nil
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

// setRowPlace sets row at's passage, where its road starts, its briefing
// screen, or its mission's point (setMissionPoint); a mission's field write
// goes through it.
func (s *mapInspectionEdits) setRowPlace(w *editorWorkspaceState, at int, key, value string) error {
	if key == "map-point" {
		return s.setMissionPoint(w, w.Project.Missions[at].Number, value)
	}
	m, err := s.makeRow(w, at)
	if err != nil {
		return err
	}
	if !s.inspector.showsPassages() {
		return wordErr("editor.worldmap.err.catalog")
	}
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
	}
	return wordErr("editor.mod.err.nomission")
}
