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

// ModHandoutWriter is the optional host seam of write_handout and
// write_town_offer: the write of several fields of the town or hand-out of
// a Graph page pick as one edit, answering the pick the write leaves.
type ModHandoutWriter interface {
	WriteModHandout(pick string, fields []ModField) (string, *InspectionDocument, error)
}

// graphNodeKinds and graphPlaces are the names mod_missions gives a node's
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

// modMissionCommands are the mission tools' rows of the command table.
func modMissionCommands() []editorCommand {
	mission := req("mission", textArg("Mission key, as mod_missions lists it, or the map path of a mission that has no other row"))
	return []editorCommand{
		windowCommand("write_mission", "Set fields of one mission row of the open mod as the Maps page does, in order, as one undo step: kind, number, after, key, guest, gold, class, sex, report, landing, the party's party.N.* fields (character, level) and the adjust's adjust.N.* fields (character, body, reaction, mind, spirit, blade, axe, bludgeon, pike, shooting: 45 sets, +10 or -10 adds, empty off), both tables' gear fields (weapon, shield and armour0 to armour7: an item code or name, 0 empty, -1 his own; armour: 1 sets all eight cells, 0 his own; wear and pack: item names split by commas) and buttons (party.0.add, adjust.0.add, N.up, N.down, N.remove), missiontitle.LANG and missionbriefing.LANG; passage (map, brief, none, empty: default), briefing-screen (scroll, none), road-from (a mission number, empty: default) and map-point (X,Y in map pixels or empty) as the World map page does; AutoGetMission (the successor) and a campaign or replacing row's route fields go the Graph page's mission route. A field the page does not offer, or a change the page or mod reader refuses, is refused in their words and changes nothing. mod_missions reads the rows; read mod/package lists a chosen row's fields",
			[]commandArg{mission, req("fields", modFieldsArg("Fields in the order they are set: each key and value"))},
			(*MapEditor).decodeWriteMission, (*MapEditor).commandWriteMission),
		windowCommand("move_mission", "Move one mission of the open mod as one edit: number renumbers it (a guest or added mission moves its chain and hand-outs with it, as the number field does), step moves its row up or down the Maps page's list, place puts an added mission at another place of the campaign graph as the Graph page's place field does, drafts too. Give exactly one",
			[]commandArg{mission, opt("number", intArg("The number it runs as or replaces")), opt("step", textArg("Row order on the Maps page", "up", "down")),
				opt("place", textArg("Graph place: a mission number it then follows, a place choice of read mod/campaign.N's place field, or a hand-out row's pick")),
				linkClassArg, linkSexArg},
			(*MapEditor).decodeMoveMission, (*MapEditor).commandMoveMission),
		windowCommand("renumber", "Give a mission or a global of the open mod a new number as one edit. kind mission writes the Maps page's number field of its row, as move_mission number does: a guest or added mission moves its chain and hand-outs with it and the graph shows it at the new number. kind global moves the Globals page's row (name, start value and notes stay), every script node of every map of the mod that names the global (checks and actions) and every hand-out row whose condition names it, as one undo step; the open map's nodes change in the editor and the other maps of the mod as drafts the next Save writes. A number another global holds or a map names is refused naming it, a number outside the globals' range is refused with the range, a node whose first slot is not a plain number (int, constant, X or Y) refuses the call naming its map, node and slot type, and a map open in another tab that names the global refuses the call. A game saved before the call loads the global at its default value, and the reply's note says so. dry (global only) lists the page row, each map with its node count and the hand-outs, and changes nothing",
			[]commandArg{req("kind", textArg("What is renumbered", "mission", "global")), req("from", intArg("The number it has, as mod_missions or the Globals page lists it")), req("to", intArg("The number it takes")),
				opt("dry", boolArg("kind global: list what would move and change nothing"))},
			(*MapEditor).decodeRenumber, (*MapEditor).commandRenumber),
		windowCommand("remove_mission", "Remove one mission row of the open mod as the Maps page's Remove does with the row chosen; its map stays in the mod as a draft. A question the page asks first (reconnect its successors) comes back as asks and nothing changes; the same call with confirmed answers it. confirmed with no question pending for this mission is refused",
			[]commandArg{mission, opt("confirmed", boolArg("Answer the question asks named for this mission"))},
			(*MapEditor).decodeRemoveMission, (*MapEditor).commandRemoveMission),
		windowCommand("link_missions", "Set the links of one mission of the open mod as one edit: after, the mission whose win starts a guest mission (the Maps page's after field), then successor, the mission its win leads to (the Graph page's successor field: 0 keeps the install's, -1 none). class and sex set the successor of those starting heroes only and leave the others' as they are; -1 then gives them the one the others keep. mod_missions shows the graph's new edges",
			[]commandArg{mission, opt("after", intArg("For a guest: the mission whose win starts it")), opt("successor", intArg("The mission its win leads to; 0 keeps the install's, -1 none")), linkClassArg, linkSexArg},
			(*MapEditor).decodeLinkMissions, (*MapEditor).commandLinkMissions),
		windowCommand("add_open_map_to_mod", "Add the open map of no mod to a mod, as File > Add to a mod does: the map with its texts is copied into the mod, the copy becomes the open map and the first file stays. Without mod it changes nothing and lists the mods with the file the copy would take",
			[]commandArg{opt("mod", textArg("A listed mod's name, or a mod folder"))},
			(*MapEditor).decodeAddOpenMapToMod, (*MapEditor).commandAddOpenMapToMod),
		windowCommand("make_mod_from_map", "Make a new mod of the open map of no mod, as File > Make a mod from this map does: a mod folder named for the map, holding a copy of it with its texts and one mission that plays it", nil,
			(*MapEditor).decodeNone, func(e *MapEditor, _ struct{}) (editorChange, error) { return e.commandMakeMod() }),
		windowCommand("add_maps_from_folder", "Add every map of a folder of the computer to the open mod as the Maps page's Add maps does, each with its pages and labels, as drafts no mission row names; the result's maps are their paths in the mod, which add_map_to_mod or place_mission make missions of",
			[]commandArg{req("folder", textArg("A folder of .alm or .almx maps"))},
			(*MapEditor).decodeAddMapsFromFolder, (*MapEditor).commandAddMapsFromFolder),
		windowCommand("copy_mod_maps", "Add maps of another mod to the open mod as one edit, through the Maps page's Add maps: each map with its pages, labels and dialogues, placed as Add maps places a map, and the speaker records it is bound to or its dialogues show, with their pictures. "+
			"A map that replaces mission N there, by its row or its file name, replaces N here; a guest mission's map becomes a guest mission here as Make mission makes one; any other map stays a draft that add_map_to_mod or place_mission make a mission of. "+
			"A number this mod already replaces, a speaker number this mod holds for another record and a map from_mod does not hold refuse the call in W's words, and nothing changes; a speaker picture the mod holds with other bytes is refused the same way, as the import asks, unless replace is true;the result's maps and missions are what it added",
			[]commandArg{req("from_mod", textArg("The other mod's folder or packed file on the computer")), req("to_mod", textArg("The id of the open mod, which takes the maps")),
				req("maps", map[string]any{"type": "array", "minItems": 1, "items": textArg("A mission key of from_mod, or a map path in it as mod_missions lists one"), "description": "The maps to copy"}), opt("replace", boolArg("Replace a picture file the mod holds with other bytes; default false, which refuses and changes nothing"))},
			(*MapEditor).decodeCopyModMaps, (*MapEditor).commandCopyModMaps),
		windowCommand("write_handout", "Set several fields of one hand-out of the campaign graph, or of a town's offers, as the Graph page's pick fields set them, in order, as one edit: building, npc, town, chapter, mission (for a tavern row also a mission row key), topic, kind, from, stages, won, global, globalcmp, globalvalue, talk, when and lasts (a tavern row's, as write_towns takes them), order, more, off or remove. pick is a node's pick from mod_missions; the result's pick is the hand-out the write leaves",
			[]commandArg{req("pick", textArg("A town or hand-out node's pick, as mod_missions lists it")), req("fields", modFieldsArg("Fields in the order they are set: each key and value"))},
			(*MapEditor).decodeWriteHandout, (*MapEditor).commandWriteHandout),
		windowCommand("write_town_offer", "Add a hand-out of a mission to a town of the campaign graph as the town node's add field of building does, then set its further fields, as one edit; the result's pick is the new hand-out",
			[]commandArg{req("town", intArg("The chapter of the town, as its node's number")), req("building", textArg("The building's add key without add., as read mod/handout lists it for the town")),
				req("mission", intArg("The mission it hands out")), opt("npc", intArg("For the tavern: the visitor that hands it out")), opt("fields", modFieldsArg("Further fields of the hand-out, as write_handout takes them"))},
			(*MapEditor).decodeWriteTownOffer, (*MapEditor).commandWriteTownOffer),
		windowCommand("publish_mod", "Publish the open mod as W's Publish button does: a packed copy in the publish folder. A question W asks first (save unsaved changes, replace a published file) comes back as asks; confirmed answers it. output sets the publish folder first",
			[]commandArg{opt("output", textArg("The publish folder; empty keeps the one W holds")), opt("confirmed", boolArg("Answer the question asks named"))},
			(*MapEditor).decodePublishMod, (*MapEditor).commandPublishMod),
		windowCommand("import_mod_asset", "Import a file of the computer into the open mod's assets as W's import does: a picture or text at assets/KIND/NAME, NAME the file's own name in lower case, held to the rule the game reads that kind by, as one edit and one undo step that the save writes. A file the kind's reader refuses is refused in its words and changes nothing. A file the mod holds under that name already asks first (import-replace in asks) and nothing changes; confirmed answers it",
			[]commandArg{opt("kind", textArg("The folder under assets the file goes to, as W's import takes it: items (a png), bodies (a png sheet), speakers (a png), towns (a town description txt or a picture), spells (an icon png or an effect sheet)")),
				opt("path", textArg("The file of the computer")), opt("confirmed", boolArg("Answer the question asks named; kind and path are not given with it"))},
			(*MapEditor).decodeImportModAsset, (*MapEditor).commandImportModAsset),
		windowCommand("move_old_files", "Carry the files the open mod's rows name on old paths to their places under the mod's tree, as W's Move old paths button does: the files are copied, the rows rewritten and the old files removed in the mod's folder at once, and the undo history ends there. Unsaved changes are refused in W's words; a place that holds another file is refused, naming both. The result's moved is W's note: how many files moved, or that none had to",
			nil, (*MapEditor).decodeMoveOldFiles, (*MapEditor).commandMoveOldFiles),
	}
}

// The keys of W's package scope that import a file into the mod's assets:
// ModAssetImportKey followed by the folder under assets the file goes to,
// and ModAssetReplaceKey, the answer to the import's question.
const (
	ModAssetImportKey  = "import."
	ModAssetReplaceKey = "import-replace"
)

// modAsset is an import_mod_asset call.
type modAsset struct {
	Kind, Path string
	Confirmed  bool
}

func (e *MapEditor) decodeImportModAsset(raw json.RawMessage) (modAsset, error) {
	a, err := decodeArgs[modAsset](raw, editorCommandArgs("import_mod_asset"))
	switch {
	case err != nil:
		return a, err
	case a.Confirmed && (a.Kind != "" || a.Path != ""):
		return a, words.Refuse("editor.refusal.confirmed_answers_question_import")
	case a.Confirmed && !e.confirmedFor("import_mod_asset", "", "", ""):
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

// rowControls are the Maps page's row buttons, which move_mission and
// remove_mission press and write_mission does not take.
var rowControls = map[string]string{"up": "move_mission", "down": "move_mission", "remove": "remove_mission", "add": "add_map_to_mod", "source": "show_map"}

func (e *MapEditor) decodeWriteMission(raw json.RawMessage) (missionWrite, error) {
	a, err := decodeArgs[missionWrite](raw, editorCommandArgs("write_mission"))
	if err != nil {
		return a, err
	}
	for _, f := range a.Fields {
		if tool, ok := rowControls[f.Key]; ok {
			return a, words.Refuse("editor.refusal.button_mission_list_field", f.Key, tool)
		}
	}
	return a, nil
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
	a, err := decodeArgs[missionMove](raw, editorCommandArgs("move_mission"))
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
		// there, as place_mission kind campaign makes it.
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
// as move_mission number does; a number held by two rows names both.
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
	a, err := decodeArgs[missionRemove](raw, editorCommandArgs("remove_mission"))
	if err != nil {
		return a, err
	}
	if a.Confirmed && !e.confirmedFor("remove_mission", "", "", a.Mission) {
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
	a, err := decodeArgs[missionLinks](raw, editorCommandArgs("link_missions"))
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
	a, err := decodeArgs[struct{ Mod string }](raw, editorCommandArgs("add_open_map_to_mod"))
	return a.Mod, err
}

func (e *MapEditor) decodeNone(raw json.RawMessage) (struct{}, error) {
	return decodeArgs[struct{}](raw, nil)
}

func (e *MapEditor) decodeAddMapsFromFolder(raw json.RawMessage) (string, error) {
	a, err := decodeArgs[struct{ Folder string }](raw, editorCommandArgs("add_maps_from_folder"))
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

// modMapsCopy is copy_mod_maps' values.
type modMapsCopy struct {
	FromMod, ToMod string
	Maps           []string
	Replace        bool
}

func (e *MapEditor) decodeCopyModMaps(raw json.RawMessage) (modMapsCopy, error) {
	var a modMapsCopy
	top, err := decodeArgs[map[string]json.RawMessage](raw, editorCommandArgs("copy_mod_maps"))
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
	return editorChange{doc: changedDoc(before, e.doc), detail: map[string]any{"maps": added, "missions": missions}}, nil
}

type handoutWrite struct {
	Pick   string
	Fields []ModField
}

func (e *MapEditor) decodeWriteHandout(raw json.RawMessage) (handoutWrite, error) {
	a, err := decodeArgs[handoutWrite](raw, editorCommandArgs("write_handout"))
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
	a, err := decodeArgs[townOffer](raw, editorCommandArgs("write_town_offer"))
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
	a, err := decodeArgs[modPublish](raw, editorCommandArgs("publish_mod"))
	if err != nil {
		return a, err
	}
	if a.Confirmed && !e.confirmedFor("publish_mod", "", "", "") {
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
		if status, ok := Seam[interface{ SaveNote() string }](e.modEdits()); ok {
			ch.detail[note] = e.mcpDisplay(status.SaveNote())
		}
	}
	return ch, nil
}
