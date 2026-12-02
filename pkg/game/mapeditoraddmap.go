package game

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// addMapForm is what the graph page's Add map form has picked: the map, how
// it appears, and the party that plays it. A pick the lists no longer hold
// falls back to their first entry when the fields are read.
type addMapForm struct {
	path string
	// afterMission says the mission follows mission after at once; else a
	// building of the town before main mission chapter hands it out: the
	// shop or school of table, or the tavern visitor npc.
	afterMission bool
	chapter      int
	table        town.OfferTable
	npc          int
	after        int
	// one says a single member plays it: the party's hero when member is
	// empty, else the character member.
	one    bool
	member string
}

// addMapGiver is one pick of "Handed out by": a building, with the tavern's
// visitor.
type addMapGiver struct {
	table town.OfferTable
	npc   int
	label string
}

// addMapLists are the lists the form's choices pick from.
type addMapLists struct {
	maps    []mod.MapEntry
	towns   []int
	givers  []addMapGiver
	anchors []int
	titles  map[int]string
	members []string
	named   map[string]string
}

// addMapLists reads the lists for the draft w: the mod's maps, the graph's
// towns and missions, the buildings of the form's town and the characters
// that can play alone.
func (s *mapInspectionEdits) addMapLists(w *editorWorkspaceState, f *addMapForm) (addMapLists, error) {
	x := s.inspector
	var l addMapLists
	list, _ := s.mapList(w.Project)
	for _, e := range list {
		role := e.Role()
		if (role == mod.MapUnused || role == mod.MapRows) && e.Ext == mod.MapExt &&
			strings.HasPrefix(namefold.ModTree(e.Path), mod.MapsFolder+"/") {
			l.maps = append(l.maps, e)
		}
	}
	l.titles = map[int]string{}
	reached, err := s.linkReached(w)
	if err != nil {
		return l, err
	}
	page := s.CampaignGraph()
	for _, n := range page.Nodes {
		switch {
		case n.Kind == ui.GraphTown && n.Pick != "":
			l.towns = append(l.towns, n.Number)
		case n.Kind == ui.GraphMission && reached[n.Number] && s.campaignAnchor(w, n.Number):
			l.anchors = append(l.anchors, n.Number)
			l.titles[n.Number] = n.Title
		}
	}
	slices.Sort(l.towns)
	slices.Sort(l.anchors)
	if f != nil && f.chapter == 0 && len(l.towns) > 0 {
		f.chapter = l.towns[0]
	}
	if f != nil && slices.Contains(l.towns, f.chapter) {
		givers, err := s.addMapGivers(w, f.chapter)
		if err != nil {
			return l, err
		}
		l.givers = givers
	}
	l.named = map[string]string{}
	for _, c := range s.modCharacters() {
		name := x.inspectionUTF8(c.Name)
		if name == "" {
			name = c.Key
		}
		for _, npc := range x.npcChoices(65535, nil) {
			if npc.Value == int64(c.NPC) {
				name = npc.Label
				break
			}
		}
		l.members = append(l.members, c.Key)
		l.named[c.Key] = name + " (" + c.Key + ")"
	}
	return l, nil
}

// linkReached are the missions of the draft w that the install's missions
// and the draft's links reach: a mission after which a new mission passes the
// campaign check. A mission only a town row hands out is not among them.
func (s *mapInspectionEdits) linkReached(w *editorWorkspaceState) (map[int]bool, error) {
	stock := s.inspector.installFlow()
	if stock == nil {
		return nil, errors.New(s.inspector.word("editor.graph.unbuilt"))
	}
	flow, err := s.draftOf(w)
	if err != nil {
		return nil, err
	}
	c := stock.campaign
	roots := slices.Concat(c.Main, c.Side, c.Offered)
	return mod.LinkReached(roots, flow.campaign.Auto, len(flow.campaign.Auto)), nil
}

// campaignAnchor reports that a campaign row can be made for mission n, so
// the mission can lead on to another at once.
func (s *mapInspectionEdits) campaignAnchor(w *editorWorkspaceState, n int) bool {
	for _, m := range w.Project.Missions {
		if m.Number == n {
			return !m.Off && m.Campaign()
		}
	}
	flow := s.inspector.installFlow()
	return flow != nil && flow.campaign.holds(n)
}

// addMapGivers are the buildings of the town before main mission chapter
// that can hand a mission out: each building of the profile's tables, and
// the tavern's visitors no other row of that chapter holds.
func (s *mapInspectionEdits) addMapGivers(w *editorWorkspaceState, chapter int) ([]addMapGiver, error) {
	x := s.inspector
	rows, _, err := s.handoutRows(w)
	if err != nil {
		return nil, err
	}
	var out []addMapGiver
	for _, table := range x.editorTables().handoutBuildings {
		if table.Place() != "" {
			out = append(out, addMapGiver{table: table, label: x.word("editor.handout.building." + string(table))})
			continue
		}
		for _, npc := range x.npcChoices(65535, nil) {
			spoken := slices.ContainsFunc(rows, func(r town.OfferRow) bool {
				return r.Place == "" && r.NPC == int(npc.Value) && (r.Chapter() == chapter || r.From > 0 && r.From <= chapter)
			})
			if !spoken && npc.Value > 0 {
				out = append(out, addMapGiver{table: table, npc: int(npc.Value),
					label: x.word("editor.handout.building."+string(table)) + ": " + npc.Label})
			}
		}
	}
	return out, nil
}

// addMapPicks are the form's picks for the open draft: made at first
// use and held until the form closes.
func (s *mapInspectionEdits) addMapPicks() *addMapForm {
	if s.addMap == nil {
		s.addMap = &addMapForm{}
	}
	return s.addMap
}

// settle makes every pick of f one of the lists' entries.
func (f *addMapForm) settle(l addMapLists) {
	if !slices.ContainsFunc(l.maps, func(e mod.MapEntry) bool { return e.Path == f.path }) {
		f.path = ""
		if i := slices.IndexFunc(l.maps, func(e mod.MapEntry) bool { return e.Role() == mod.MapUnused }); i >= 0 {
			f.path = l.maps[i].Path
		} else if len(l.maps) > 0 {
			f.path = l.maps[0].Path
		}
	}
	if !slices.Contains(l.towns, f.chapter) && len(l.towns) > 0 {
		f.chapter = l.towns[0]
	}
	if !slices.ContainsFunc(l.givers, func(g addMapGiver) bool { return g.table == f.table && g.npc == f.npc }) && len(l.givers) > 0 {
		f.table, f.npc = l.givers[0].table, l.givers[0].npc
	}
	if !slices.Contains(l.anchors, f.after) && len(l.anchors) > 0 {
		f.after = l.anchors[0]
	}
	if f.member != "" && !slices.Contains(l.members, f.member) {
		f.member = ""
	}
}

func (s *mapInspectionEdits) addMapFields() []ui.InspectionField {
	x := s.inspector
	if s.prepareWorkspace() != nil || s.workspace.Project == nil || s.campaignLocked() != nil {
		return nil
	}
	f := s.addMapPicks()
	l, err := s.addMapLists(s.workspace, f)
	if err != nil {
		return []ui.InspectionField{x.pageLine("error", "", err.Error())}
	}
	f.settle(l)
	choice := func(key, label string, value int, labels []string) ui.InspectionField {
		out := ui.InspectionField{Key: key, Label: x.word(label), Value: int64(value)}
		for i, name := range labels {
			out.Choices = append(out.Choices, ui.InspectionChoice{Value: int64(i), Label: x.inspectionUTF8(name)})
		}
		return out
	}
	yes, no := x.word("editor.graph.addmap.yes"), x.word("editor.graph.addmap.no")
	var out []ui.InspectionField
	var names []string
	for _, e := range l.maps {
		name := strings.TrimPrefix(e.Path, mod.MapsFolder+"/")
		if e.Role() == mod.MapRows {
			name += " (" + strings.Join(x.mapRoles(e), ", ") + ")"
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		out = append(out, x.pageLine("nomaps", "", x.word("editor.graph.addmap.nomaps")))
	} else {
		out = append(out, choice("map", "editor.graph.addmap.map", slices.IndexFunc(l.maps, func(e mod.MapEntry) bool { return e.Path == f.path }), names))
	}
	out = append(out, choice("how", "editor.graph.addmap.how", map[bool]int{false: 0, true: 1}[f.afterMission],
		[]string{x.word("editor.graph.addmap.how.town"), x.word("editor.graph.addmap.how.mission")}))
	if f.afterMission {
		var labels []string
		for _, n := range l.anchors {
			label := fmt.Sprintf(x.word("editor.graph.mission"), n)
			if title := l.titles[n]; title != "" {
				label += ": " + title
			}
			labels = append(labels, label)
		}
		out = append(out, choice("after", "editor.graph.addmap.after", slices.Index(l.anchors, f.after), labels))
	} else {
		var labels []string
		for _, n := range l.towns {
			labels = append(labels, fmt.Sprintf(x.word("editor.graph.town"), n))
		}
		out = append(out, choice("town", "editor.graph.addmap.town", slices.Index(l.towns, f.chapter), labels))
		labels = labels[:0]
		for _, g := range l.givers {
			labels = append(labels, g.label)
		}
		out = append(out, choice("giver", "editor.graph.addmap.giver",
			slices.IndexFunc(l.givers, func(g addMapGiver) bool { return g.table == f.table && g.npc == f.npc }), labels))
	}
	out = append(out, choice("whole", "editor.graph.addmap.whole", map[bool]int{false: 0, true: 1}[f.one], []string{yes, no}))
	if f.one {
		labels := []string{x.word("editor.graph.addmap.hero")}
		for _, key := range l.members {
			labels = append(labels, l.named[key])
		}
		out = append(out, choice("member", "editor.graph.addmap.member", slices.Index(l.members, f.member)+1, labels))
	}
	for _, action := range []string{ui.GraphAddOK, ui.GraphAddCancel} {
		out = append(out, ui.InspectionField{Key: action, Label: x.word("editor.graph.addmap." + action), Action: true})
	}
	for i := range out {
		if !out[i].ReadOnly {
			out[i].Meaning = x.word("editor.graph.addmap." + out[i].Key + ".hint")
		}
	}
	return out
}

func (s *mapInspectionEdits) setAddMapField(key, value string) (*ui.InspectionDocument, error) {
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	if err := s.campaignLocked(); err != nil {
		return nil, err
	}
	switch key {
	case ui.GraphAddOpen, ui.GraphAddCancel:
		s.addMap = nil
		return nil, nil
	}
	f := s.addMapPicks()
	l, err := s.addMapLists(s.workspace, f)
	if err != nil {
		return nil, err
	}
	f.settle(l)
	if key == ui.GraphAddOK {
		doc, err := s.changeWorkspace(func(w *editorWorkspaceState) error { return s.addMapRows(w, *f) })
		if err == nil {
			s.addMap = nil
		}
		return doc, err
	}
	i, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || i < 0 {
		return nil, fmt.Errorf(s.inspector.word("editor.handout.err.number"), s.inspector.word("editor.graph.addmap."+key))
	}
	at := func(n int) error {
		if i >= n {
			return fmt.Errorf(s.inspector.word("editor.graph.addmap.err.pick"), s.inspector.word("editor.graph.addmap."+key))
		}
		return nil
	}
	switch key {
	case "map":
		if err = at(len(l.maps)); err == nil {
			f.path = l.maps[i].Path
		}
	case "how":
		f.afterMission = i == 1
	case "town":
		if err = at(len(l.towns)); err == nil {
			f.chapter = l.towns[i]
			if givers, e := s.addMapGivers(s.workspace, f.chapter); e == nil && len(givers) > 0 {
				f.table, f.npc = givers[0].table, givers[0].npc
			}
		}
	case "giver":
		if err = at(len(l.givers)); err == nil {
			f.table, f.npc = l.givers[i].table, l.givers[i].npc
		}
	case "after":
		if err = at(len(l.anchors)); err == nil {
			f.after = l.anchors[i]
		}
	case "whole":
		f.one = i == 1
	case "member":
		if err = at(len(l.members) + 1); err == nil {
			f.member = ""
			if i > 0 {
				f.member = l.members[i-1]
			}
		}
	default:
		err = fmt.Errorf(s.inspector.word("editor.mod.err.packagefield"), key)
	}
	return nil, err
}

// addMapRows writes the form f into the draft w: the mission row of its map
// and, for a town, the offer row of the building that hands it out, or, for
// a mission, the link that leads from that mission to it. The draft is
// admitted as a whole, so a refusal leaves nothing written.
func (s *mapInspectionEdits) addMapRows(w *editorWorkspaceState, f addMapForm) error {
	x, d := s.inspector, w.Project
	l, err := s.addMapLists(w, nil)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(l.maps, func(e mod.MapEntry) bool { return e.Path == f.path })
	if i < 0 {
		return errors.New(x.word("editor.graph.addmap.nomaps"))
	}
	e := l.maps[i]
	flow, err := s.draftOf(w)
	if err != nil {
		return err
	}
	from := f.chapter
	if f.afterMission {
		from = f.after
	}
	n, err := s.freeMissionNumber(w, flow.campaign, from)
	if err != nil {
		return err
	}
	row := mod.MakeCampaign(w.Package.ID, mod.MissionData{Missions: d.Missions}, e, n, x.pageLanguage())
	switch {
	case !f.one:
	case f.member == "":
		row.MainParty, row.Party = false, []mod.GuestMember{{Hero: true}}
	default:
		row.MainParty, row.Party = false, []mod.GuestMember{{Character: f.member}}
	}
	if f.afterMission {
		at, err := s.campaignRow(w, f.after)
		if err != nil {
			return err
		}
		if next := flow.campaign.after(f.after, f.after, false).successor; next != 0 {
			row.AutoGetMission = &next
		}
		d.Missions[at].AutoGetMission = &n
	} else if err := s.handOut(w, f, n); err != nil {
		return err
	}
	d.Missions = append(d.Missions, row)
	if d.Selected >= 0 && d.Selected < len(d.Missions) {
		w.Package = modPackageSpec(d.Missions[d.Selected], w.Package)
	}
	_, err = s.missionDraft(w)
	return err
}

// handOut writes the offer row by which the building of f hands mission n
// out in the town of f's chapter, with the talk text a tavern visitor
// speaks.
func (s *mapInspectionEdits) handOut(w *editorWorkspaceState, f addMapForm, n int) error {
	rows, _, err := s.handoutRows(w)
	if err != nil {
		return err
	}
	value := strconv.Itoa(n)
	if f.table.Place() == "" {
		value = strconv.Itoa(f.npc) + " " + value
	}
	next, err := s.newHandout(rows, f.chapter, "add."+string(f.table), value)
	if err != nil {
		return err
	}
	if _, err := s.putHandout(w, rows, town.OfferKey{Table: s.townsBook().offerTable()}, false, false, next, "add."+string(f.table)); err != nil {
		return err
	}
	if f.table.Place() == "" {
		return s.ensureTalk(w, next)
	}
	return nil
}

// freeMissionNumber is the first number above from that no mission of the
// campaign c or of the draft w holds, that no install map is named for, and
// that is no main mission's.
func (s *mapInspectionEdits) freeMissionNumber(w *editorWorkspaceState, c Campaign, from int) (int, error) {
	src := s.inspector.archives.Containers
	for n := from + 1; n <= 65535; n++ {
		if n%mainMissionStride == 0 || c.holds(n) || slices.ContainsFunc(w.Project.Missions, func(m mod.Mission) bool { return m.Number == n }) {
			continue
		}
		if address, _ := MissionMap(n); address != "" {
			if _, err := src.ReadFile(address); err == nil {
				continue
			}
		}
		return n, nil
	}
	return 0, errors.New(s.inspector.word("editor.graph.addmap.err.nonumber"))
}
