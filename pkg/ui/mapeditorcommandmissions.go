package ui

import (
	"againrom/pkg/herokind"
	"againrom/pkg/words"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// The mission tools read and change the open mod's missions, its campaign
// graph and its hand-outs as data, through W's own routes: a mission row's
// fields through the host's one row write (WriteModMission), the graph's
// place of a mission through its campaign.N place field, a town's and a
// hand-out's fields through the host's pick write (WriteModHandout), maps
// of a folder through the Maps page's Add maps, and Publish through W's
// button. The graph they give is the data the Graph page draws (modGraph).

// ModHandoutWriter is the optional host seam of the hand-out calls: the write of several fields of the town or hand-out of
// a Graph page pick as one edit, answering the pick the write leaves.
type ModHandoutWriter interface {
	WriteModHandout(pick string, fields []ModField) (string, *InspectionDocument, error)
}

// graphNodeKinds and graphPlaces are the names a read of the missions gives a node's
// kind and a hand-out's building.
var (
	graphNodeKinds = [...]string{GraphStart: "start", GraphMission: "mission", GraphTown: "town", GraphHandout: "handout", GraphFilm: "film"}
	graphPlaces    = [...]string{GraphInn: "inn", GraphShop: "shop", GraphSchool: "school"}
)

func modFieldsArg(help string) map[string]any {
	return map[string]any{"type": "array", "description": help, "minItems": 1,
		"items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"key", "value"}, "properties": map[string]any{
			"key": textArg("Field key, as read lists it"), "value": textArg("Value as typed; a choice by its label, or by its number when no label is that text")}}}
}

// linkClassArg and linkSexArg are the arguments that name the starting
// heroes a link holds for, in the words a mission row uses.
var (
	linkClassArg = opt("class", textArg("The link holds for a starting hero of this class only; none for both", herokind.Fighter, herokind.Mage))
	linkSexArg   = opt("sex", textArg("The link holds for a starting hero of this sex only; none for both", herokind.Male, herokind.Female))
)

// linkWords are those arguments of a call.
type linkWords struct{ Class, Sex string }

// heroes is whom the link holds for, 0 where the call names no hero.
func (l linkWords) heroes() (HeroAudience, error) {
	if l == (linkWords{}) {
		return 0, nil
	}
	set, err := herokind.Parse(l.Class, l.Sex)
	return HeroesOf(set), err
}

// The keys of W's package scope that import a file into the mod's assets:
// ModAssetImportKey followed by the folder under assets the file goes to,
// and ModAssetReplaceKey, the answer to the import's question.
const (
	ModAssetImportKey  = "import."
	ModAssetReplaceKey = "import-replace"
)

// InspectionModAssets names the folders under assets the import takes.
type InspectionModAssets interface {
	ModAssetKinds() []string
}

// modAsset is a call that imports a file.
type modAsset struct {
	Kind, Path string
	Confirmed  bool
}

func (e *MapEditor) decodeImportModAsset(raw json.RawMessage) (modAsset, error) {
	a, err := decodeArgs[modAsset](raw, mapKeys("?kind ?path ?confirmed"))
	switch {
	case err != nil:
		return a, err
	case a.Confirmed && (a.Kind != "" || a.Path != ""):
		return a, words.Refuse("editor.refusal.confirmed_answers_question_import")
	case a.Confirmed && !e.confirmedFor("asset", "", "", ""):
		return a, words.Refuse("editor.mod.noquestion")
	case !a.Confirmed && (strings.TrimSpace(a.Kind) == "" || strings.TrimSpace(a.Path) == ""):
		return a, words.Refuse("editor.refusal.give_kind_path_confirmed")
	}
	return a, nil
}

// commandImportModAsset imports the file through W's import route, the
// package's import key, or answers the question it asked.
func (e *MapEditor) commandImportModAsset(a modAsset) (editorChange, error) {
	f := mapField{Scope: "package", Key: ModAssetImportKey + strings.TrimSpace(a.Kind), Value: a.Path}
	if q, ok := e.modPending(); a.Confirmed && ok {
		f.Key, f.Value = q.key, "confirmed"
	}
	return e.modKeyNoted(f, "imported")
}

func (e *MapEditor) decodeMoveOldFiles(raw json.RawMessage) (struct{}, error) {
	return decodeArgs[struct{}](raw, nil)
}

// commandMoveOldFiles presses W's Move old paths button through W's field
// route.
func (e *MapEditor) commandMoveOldFiles(struct{}) (editorChange, error) {
	return e.modKeyNoted(mapField{Scope: "package", Key: "moveold"}, "moved")
}

func (e *MapEditor) readModMissions(raw json.RawMessage) (any, error) {
	if _, err := decodeArgs[struct{}](raw, nil); err != nil {
		return nil, err
	}
	if !e.currentModStatus().Open {
		return nil, words.Refuse("editor.refusal.no_mod_open_new")
	}
	host, ok := Seam[ModMissionPlacer](e.modEdits())
	if !ok {
		return nil, errNoEditHost
	}
	rows := []map[string]any{}
	for _, p := range host.ModMissionPlaces() {
		rows = append(rows, e.modMissionRow(p, true))
	}
	out := map[string]any{"missions": rows}
	points := []map[string]any{}
	for _, p := range host.ModMissionPoints() {
		points = append(points, map[string]any{"number": p.Number, "map_point": p.MapPoint.data()})
	}
	if len(points) > 0 {
		out["mission_points"] = points
	}
	if page, ok := e.modGraph(); ok {
		out["graph"] = e.graphData(page)
	}
	if _, ok := e.modPending(); ok {
		out["asks"] = e.modAsks("")
	}
	return out, nil
}

// graphData is the Graph page's graph as data: its nodes by index with their
// kind, number, title, key, place, grid cell, marks and pick, its edges and
// the routes a town's area shows without a line.
func (e *MapEditor) graphData(page CampaignGraphPage) map[string]any {
	nodes := []map[string]any{}
	for i, n := range page.Nodes {
		node := map[string]any{"node": i, "kind": graphNodeKinds[n.Kind], "number": n.Number, "column": n.Column, "row": n.Row}
		if n.Title != "" {
			node["title"] = e.mcpDisplay(n.Title)
		}
		if n.MissionKey != "" {
			node["key"] = n.MissionKey
		}
		if n.Kind == GraphHandout {
			node["place"] = graphPlaces[n.Place]
		}
		switch {
		case n.Pick != "":
			node["at"] = "mod/handout/" + escapeSegment(n.Pick)
		case n.Kind == GraphMission && n.Number > 0:
			node["at"] = "mod/campaign." + strconv.Itoa(n.Number)
		}
		if n.GuestAfter != 0 {
			node["guest_after"] = n.GuestAfter
		}
		var marks []string
		for _, m := range e.graphMarks(n) {
			marks = append(marks, m.key)
		}
		if marks != nil {
			node["marks"] = marks
		}
		for k, on := range map[string]bool{"side": n.Side, "empty": n.Empty, "destination": n.Destination, "selected": n.Selected} {
			if on {
				node[k] = true
			}
		}
		if n.Pick != "" {
			node["pick"] = n.Pick
		}
		if len(n.Region) > 0 {
			node["region"] = n.Region
		}
		nodes = append(nodes, node)
	}
	edges := func(list []CampaignGraphEdge) []map[string]any {
		out := []map[string]any{}
		for _, g := range list {
			edge := map[string]any{"from": g.From, "to": g.To}
			if g.Marked {
				edge["marked"] = true
			}
			if g.Heroes != 0 {
				edge["heroes"] = e.mcpDisplay(e.graphHeroes(g.Heroes))
			}
			out = append(out, edge)
		}
		return out
	}
	out := map[string]any{"nodes": nodes, "edges": edges(page.Edges), "routes": edges(page.Routes), "mod": page.Mod}
	for k, on := range map[string]bool{"refused": page.Refused, "unbuilt": page.Unbuilt, "unread": page.Unread} {
		if on {
			out[k] = true
		}
	}
	return out
}

type missionWrite struct {
	Mission string
	Fields  []ModField
}

// rowControls are the Maps page's row buttons, which other calls press and a
// write of a mission's fields does not take.
var rowControls = map[string]string{"up": "move", "down": "move", "remove": "remove", "add": "add at mod/missions", "source": "open at tabs/N"}

func (e *MapEditor) decodeWriteMission(raw json.RawMessage) (missionWrite, error) {
	a, err := decodeArgs[missionWrite](raw, mapKeys("mission fields"))
	if err != nil {
		return a, err
	}
	return a, missionFieldKeys(a.Fields)
}

func missionFieldKeys(fields []ModField) error {
	for _, f := range fields {
		if tool, ok := rowControls[f.Key]; ok {
			return words.Refuse("editor.refusal.button_mission_list_field", f.Key, tool)
		}
	}
	return nil
}

func (e *MapEditor) commandWriteMission(a missionWrite) (editorChange, error) {
	return e.writeMission(a.Mission, a.Fields)
}

// writeMission writes fields of mission through the host's one row write.
func (e *MapEditor) writeMission(mission string, fields []ModField) (editorChange, error) {
	return e.modMissionEdit(func(host ModMissionPlacer) (*InspectionDocument, error) {
		return host.WriteModMission(mission, fields)
	}, mission)
}

type missionMove struct {
	Mission string
	Number  int
	Step    string
	Place   string
	linkWords
}

func (e *MapEditor) decodeMoveMission(raw json.RawMessage) (missionMove, error) {
	a, err := decodeArgs[missionMove](raw, mapKeys("mission ?number ?step ?place ?class ?sex"))
	if err != nil {
		return a, err
	}
	given := 0
	for _, on := range []bool{a.Number != 0, a.Step != "", a.Place != ""} {
		if on {
			given++
		}
	}
	if given != 1 {
		return a, words.Refuse("editor.refusal.give_exactly_one_number")
	}
	if a.Number < 0 {
		return a, words.Refuse("editor.refusal.number_mission_number")
	}
	heroes, err := a.heroes()
	// A choice of the place field below 0 is a town or a line of its own.
	if n, bad := strconv.Atoi(a.Place); err == nil && heroes != 0 && (bad != nil || n <= 0) {
		err = words.Refuse("editor.refusal.heroes_take_mission_place")
	}
	return a, err
}

func (e *MapEditor) commandMoveMission(a missionMove) (editorChange, error) {
	switch {
	case a.Number != 0:
		return e.writeMission(a.Mission, []ModField{{Key: "number", Value: strconv.Itoa(a.Number)}})
	case a.Step != "":
		return e.writeMission(a.Mission, []ModField{{Key: a.Step}})
	}
	n, err := e.modMissionNumber(a.Mission)
	if after, aerr := strconv.Atoi(a.Place); err != nil && aerr == nil && after > 0 && e.modDraftMap(a.Mission) {
		// A draft map placed after a mission becomes a campaign mission
		// there, as a change to kind campaign makes it.
		return e.commandPlaceMission(missionPlaceArgs{Mission: a.Mission, Kind: ModMissionCampaign, After: after, linkWords: a.linkWords})
	}
	if err != nil {
		return editorChange{}, err
	}
	heroes, err := a.heroes()
	if err != nil {
		return editorChange{}, err
	}
	return e.commandSetModField(mapField{Scope: "campaign." + strconv.Itoa(n), Key: "place", Value: LinkValue(heroes, a.Place)})
}

// modMissionNumber is the number of the open mod's mission of key mission.
func (e *MapEditor) modMissionNumber(mission string) (int, error) {
	if host, ok := Seam[ModMissionPlacer](e.modEdits()); ok {
		places := host.ModMissionPlaces()
		if i := slices.IndexFunc(places, func(p ModMissionPlace) bool { return p.Key == mission && p.Number != 0 }); i >= 0 {
			return places[i].Number, nil
		}
	}
	return 0, words.Refuse("editor.refusal.open_mod_has_no_mission_mod", mission)
}

// modDraftMap reports that rel is a map of the open mod no mission row names.
func (e *MapEditor) modDraftMap(rel string) bool {
	host, ok := Seam[ModMissionPlacer](e.modEdits())
	return ok && slices.ContainsFunc(host.ModMissionPlaces(), func(p ModMissionPlace) bool { return p.Kind == ModMissionDraft && p.Map == rel })
}

// renumbering is a renumber call.
type renumbering struct {
	Kind     string
	From, To int
	Dry      bool
}

func (e *MapEditor) decodeRenumber(raw json.RawMessage) (renumbering, error) {
	a, err := decodeArgs[renumbering](raw, editorCommandArgs("renumber"))
	switch {
	case err != nil:
		return a, err
	case a.Kind != "mission" && a.Kind != "global":
		return a, words.Refuse("editor.refusal.kind_mission_global")
	case a.Kind == "mission" && a.Dry:
		return a, words.Refuse("editor.refusal.dry_lists_what_renumber")
	case a.Kind == "mission" && (a.From <= 0 || a.To <= 0):
		return a, words.Refuse("editor.refusal.from_mission_numbers")
	case a.From == a.To:
		return a, words.Refuse("editor.refusal.from_same_number")
	}
	return a, nil
}

// ModGlobalRenumber is the optional host seam of renumber kind global.
type ModGlobalRenumber interface {
	RenumberModGlobal(from, to int, dry bool) (GlobalMove, *InspectionDocument, error)
}

// GlobalMove is what renumber kind global moves: the global's name, the
// maps whose nodes name it and the hand-outs whose condition names it.
type GlobalMove struct {
	Name   string
	Maps   []GlobalMoveMap
	Offers []string
}

// GlobalMoveMap is one map file of a GlobalMove.
type GlobalMoveMap struct {
	Map   string
	Nodes int
	Open  bool
}

// commandRenumber writes the number field of the mission row numbered from,
// as a move to that number does; a number held by two rows names both.
func (e *MapEditor) commandRenumber(a renumbering) (editorChange, error) {
	if a.Kind == "global" {
		return e.renumberGlobal(a)
	}
	host, ok := Seam[ModMissionPlacer](e.modEdits())
	if !ok {
		return editorChange{}, errNoEditHost
	}
	var keys []string
	for _, p := range host.ModMissionPlaces() {
		if p.Number == a.From && p.Key != "" && !slices.Contains(keys, p.Key) {
			keys = append(keys, p.Key)
		}
	}
	switch len(keys) {
	case 0:
		return editorChange{}, words.Refuse("editor.refusal.open_mod_has_no_mission_number", a.From)
	case 1:
	default:
		return editorChange{}, words.Refuse("editor.refusal.missions_hold_number_move", strings.Join(keys, ", "), a.From)
	}
	ch, err := e.writeMission(keys[0], []ModField{{Key: "number", Value: strconv.Itoa(a.To)}})
	if err != nil {
		return ch, err
	}
	if ch.detail == nil {
		ch.detail = map[string]any{}
	}
	ch.detail["mission"], ch.detail["from"], ch.detail["to"] = keys[0], a.From, a.To
	return ch, nil
}

// renumberGlobal is the host's global move behind the mission edits' gate.
func (e *MapEditor) renumberGlobal(a renumbering) (editorChange, error) {
	var move GlobalMove
	ch, err := e.modMissionEdit(func(host ModMissionPlacer) (*InspectionDocument, error) {
		r, ok := Seam[ModGlobalRenumber](host)
		if !ok {
			return nil, errNoEditHost
		}
		var next *InspectionDocument
		var err error
		move, next, err = r.RenumberModGlobal(a.From, a.To, a.Dry)
		return next, err
	}, "")
	if err != nil {
		return ch, err
	}
	maps := make([]map[string]any, 0, len(move.Maps))
	for _, m := range move.Maps {
		maps = append(maps, map[string]any{"map": m.Map, "nodes": m.Nodes, "open": m.Open})
	}
	offers := make([]string, 0, len(move.Offers))
	for _, o := range move.Offers {
		offers = append(offers, e.mcpDisplay(o))
	}
	ch.detail = map[string]any{"kind": "global", "from": a.From, "to": a.To, "dry": a.Dry,
		"row": map[string]any{"name": e.mcpDisplay(move.Name), "id": a.From}, "maps": maps, "offers": offers,
		"note": e.mcpDisplay(e.plainWord("editor.globals.note.oldsave"))}
	return ch, nil
}

type missionRemove struct {
	Mission   string
	Confirmed bool
}

func (e *MapEditor) decodeRemoveMission(raw json.RawMessage) (missionRemove, error) {
	a, err := decodeArgs[missionRemove](raw, mapKeys("mission ?confirmed"))
	if err != nil {
		return a, err
	}
	if a.Confirmed && !e.confirmedFor("mission", "", "", a.Mission) {
		return a, words.Refuse("editor.mod.noquestion")
	}
	return a, nil
}

func (e *MapEditor) commandRemoveMission(a missionRemove) (editorChange, error) {
	value := ""
	if a.Confirmed {
		value = "confirmed"
	}
	return e.writeMission(a.Mission, []ModField{{Key: "remove", Value: value}})
}

type missionLinks struct {
	Mission   string
	After     *int
	Successor *int
	linkWords
}

func (e *MapEditor) decodeLinkMissions(raw json.RawMessage) (missionLinks, error) {
	a, err := decodeArgs[missionLinks](raw, mapKeys("mission ?after ?successor ?class ?sex"))
	if err == nil && a.After == nil && a.Successor == nil {
		err = words.Refuse("editor.refusal.give_after_successor_both")
	}
	if err == nil {
		var heroes HeroAudience
		if heroes, err = a.heroes(); err == nil && heroes != 0 && a.Successor == nil {
			err = words.Refuse("editor.refusal.heroes_take_successor")
		}
	}
	return a, err
}

func (e *MapEditor) commandLinkMissions(a missionLinks) (editorChange, error) {
	var fields []ModField
	if a.After != nil {
		fields = append(fields, ModField{Key: "after", Value: strconv.Itoa(*a.After)})
	}
	if a.Successor != nil {
		heroes, err := a.heroes()
		if err != nil {
			return editorChange{}, err
		}
		fields = append(fields, ModField{Key: "AutoGetMission", Value: LinkValue(heroes, strconv.Itoa(*a.Successor))})
	}
	return e.writeMission(a.Mission, fields)
}

func (e *MapEditor) decodeAddOpenMapToMod(raw json.RawMessage) (string, error) {
	a, err := decodeArgs[struct {
		Mod string `json:"to_mod"`
	}](raw, mapKeys("?to_mod"))
	return a.Mod, err
}

func (e *MapEditor) decodeNone(raw json.RawMessage) (struct{}, error) {
	return decodeArgs[struct{}](raw, nil)
}

func (e *MapEditor) decodeAddMapsFromFolder(raw json.RawMessage) (string, error) {
	a, err := decodeArgs[struct{ Folder string }](raw, mapKeys("folder"))
	if err == nil && strings.TrimSpace(a.Folder) == "" {
		err = words.Refuse("editor.refusal.folder_names_folder_maps")
	}
	return a.Folder, err
}

// commandAddMapsFromFolder adds the maps of folder as the Maps page's
// Add maps does and names the maps it added.
func (e *MapEditor) commandAddMapsFromFolder(folder string) (editorChange, error) {
	if err := e.openModWindow(); err != nil {
		return editorChange{}, err
	}
	if !e.currentModStatus().Open {
		return editorChange{}, words.Refuse("editor.refusal.no_mod_open_new")
	}
	if !e.pageRules().missions {
		e.turnModPage(slices.Index(e.modPages(), modPageFields))
	}
	before, known := e.doc, e.modMapPaths()
	if err := e.modAction("addmaps", folder); err != nil {
		return editorChange{}, err
	}
	added := slices.DeleteFunc(e.modMapPaths(), func(p string) bool { return slices.Contains(known, p) })
	if added == nil {
		added = []string{}
	}
	return editorChange{doc: changedDoc(before, e.doc), detail: map[string]any{"maps": added}}, nil
}

// modMapsCopy is the values of a copy of maps.
type modMapsCopy struct {
	FromMod, ToMod string
	Maps           []string
	Replace        bool
}

func (e *MapEditor) decodeCopyModMaps(raw json.RawMessage) (modMapsCopy, error) {
	var a modMapsCopy
	top, err := decodeArgs[map[string]json.RawMessage](raw, mapKeys("from_mod to_mod maps ?replace"))
	if err != nil {
		return a, err
	}
	for _, f := range []struct {
		key string
		to  any
	}{{"from_mod", &a.FromMod}, {"to_mod", &a.ToMod}, {"maps", &a.Maps}, {"replace", &a.Replace}} {
		if top[f.key] == nil {
			continue
		}
		if err := json.Unmarshal(top[f.key], f.to); err != nil {
			return a, words.Refuse("editor.refusal.argument", f.key, err)
		}
	}
	if strings.TrimSpace(a.FromMod) == "" || strings.Contains(a.FromMod, "|") {
		return a, words.Refuse("editor.refusal.from_mod_names_mod_folder_packed")
	}
	for _, m := range a.Maps {
		if strings.TrimSpace(m) == "" || strings.Contains(m, "|") {
			return a, words.Refuse("editor.refusal.maps_holds_which_names", m)
		}
	}
	return a, nil
}

// commandCopyModMaps adds the maps of another mod as the Maps page's Add
// maps does with that mod's maps as its list, and names what it added.
func (e *MapEditor) commandCopyModMaps(c modMapsCopy) (editorChange, error) {
	if err := e.openModWindow(); err != nil {
		return editorChange{}, err
	}
	status := e.currentModStatus()
	if !status.Open {
		return editorChange{}, words.Refuse("editor.refusal.no_mod_open_new")
	}
	if c.ToMod != status.ID {
		return editorChange{}, words.Refuse("editor.refusal.mod_but_open_mod", c.ToMod, status.ID)
	}
	host, ok := Seam[ModMissionPlacer](e.modEdits())
	if !ok {
		return editorChange{}, errNoEditHost
	}
	if !e.pageRules().missions {
		e.turnModPage(slices.Index(e.modPages(), modPageFields))
	}
	keys := map[string]bool{}
	for _, p := range host.ModMissionPlaces() {
		keys[p.Key] = true
	}
	before, known := e.doc, e.modMapPaths()
	key := "copymaps"
	if c.Replace {
		key += "-replace"
	}
	if err := e.modAction(key, strings.Join(append([]string{c.FromMod}, c.Maps...), "|")); err != nil {
		return editorChange{}, err
	}
	if q, asks := e.modPending(); asks && q.key == ModAssetReplaceKey {
		return editorChange{}, words.Refuse("editor.refusal.copy_mod_maps_changed", e.mcpDisplay(q.text))
	}
	added := slices.DeleteFunc(e.modMapPaths(), func(p string) bool { return slices.Contains(known, p) })
	if added == nil {
		added = []string{}
	}
	missions := []map[string]any{}
	for _, p := range host.ModMissionPlaces() {
		if !keys[p.Key] {
			missions = append(missions, e.modMissionRow(p, false))
		}
	}
	detail := map[string]any{"maps": added, "missions": missions}
	return editorChange{doc: changedDoc(before, e.doc), detail: detail}, nil
}

type handoutWrite struct {
	Pick   string
	Fields []ModField
}

func (e *MapEditor) decodeWriteHandout(raw json.RawMessage) (handoutWrite, error) {
	a, err := decodeArgs[handoutWrite](raw, mapKeys("pick fields"))
	if err == nil && slices.ContainsFunc(a.Fields, func(f ModField) bool { return f.Key == "select" }) {
		err = words.Refuse("editor.refusal.select_picks_node")
	}
	return a, err
}

func (e *MapEditor) commandWriteHandout(a handoutWrite) (editorChange, error) {
	return e.writeHandout(a.Pick, a.Fields)
}

// writeHandout writes fields of the town or hand-out of pick through the
// host's pick write and holds the pick it leaves selected.
func (e *MapEditor) writeHandout(pick string, fields []ModField) (editorChange, error) {
	if err := e.openModWindow(); err != nil {
		return editorChange{}, err
	}
	if !e.currentModStatus().Open {
		return editorChange{}, words.Refuse("editor.refusal.no_mod_open_new")
	}
	host, ok := Seam[ModHandoutWriter](e.modEdits())
	if !ok {
		return editorChange{}, errNoEditHost
	}
	before := e.doc
	left, next, err := host.WriteModHandout(pick, fields)
	if err != nil {
		return editorChange{}, err
	}
	e.modConfirm, e.modStatus = "", ""
	if next != nil && e.doc != nil {
		_ = e.adoptEdit(next, nil)
	}
	e.dropObject()
	e.loadObject()
	e.objectSpec()
	return editorChange{doc: changedDoc(before, e.doc), detail: map[string]any{"pick": left}}, nil
}

type townOffer struct {
	Town     int
	Building string
	Mission  int
	NPC      *int
	Fields   []ModField
}

func (e *MapEditor) decodeWriteTownOffer(raw json.RawMessage) (townOffer, error) {
	a, err := decodeArgs[townOffer](raw, mapKeys("town building mission ?npc ?fields"))
	if err == nil && (strings.TrimSpace(a.Building) == "" || strings.Contains(a.Building, " ")) {
		err = words.Refuse("editor.refusal.building_building_add_key")
	}
	return a, err
}

func (e *MapEditor) commandWriteTownOffer(a townOffer) (editorChange, error) {
	value := strconv.Itoa(a.Mission)
	if a.NPC != nil {
		value = strconv.Itoa(*a.NPC) + " " + value
	}
	fields := append([]ModField{{Key: "add." + strings.TrimPrefix(a.Building, "add."), Value: value}}, a.Fields...)
	return e.writeHandout("town "+strconv.Itoa(a.Town), fields)
}

type modPublish struct {
	Output    string
	Confirmed bool
}

func (e *MapEditor) decodePublishMod(raw json.RawMessage) (modPublish, error) {
	a, err := decodeArgs[modPublish](raw, mapKeys("?output ?confirmed"))
	if err != nil {
		return a, err
	}
	if a.Confirmed && !e.confirmedFor("publish", "", "", "") {
		return a, words.Refuse("editor.mod.noquestion")
	}
	if a.Confirmed && a.Output != "" {
		return a, words.Refuse("editor.refusal.confirmed_answers_question_folder")
	}
	return a, nil
}

// commandPublishMod presses W's Publish, or answers the question it asked,
// through W's field route, after setting the publish folder when output
// names one.
func (e *MapEditor) commandPublishMod(a modPublish) (editorChange, error) {
	f := mapField{Scope: "package", Key: "publish"}
	if q, ok := e.modPending(); a.Confirmed && ok {
		f.Key, f.Value = q.key, "confirmed"
	}
	if a.Output != "" {
		if _, err := e.commandSetModField(mapField{Scope: "package", Key: "output", Value: a.Output}); err != nil {
			return editorChange{}, err
		}
	}
	return e.modKeyNoted(f, "published")
}

// modKeyNoted sets f through W's field route, the press of one of its
// keys, and answers W's save note as the result's note, unless W asks a
// question.
func (e *MapEditor) modKeyNoted(f mapField, note string) (editorChange, error) {
	ch, err := e.commandSetModField(f)
	if err != nil {
		return ch, err
	}
	if _, asks := ch.detail["asks"]; !asks {
		if status, ok := Seam[InspectionSaveNote](e.modEdits()); ok {
			ch.detail[note] = e.mcpDisplay(status.SaveNote())
		}
	}
	return ch, nil
}
