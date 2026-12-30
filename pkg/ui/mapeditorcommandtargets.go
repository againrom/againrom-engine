package ui

import (
	"againrom/pkg/words"
	"cmp"
	"encoding/json"
	"image"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// The addresses that are no record and no page field, in one table: what each
// admits, the arguments it takes there and the command body it runs. A write
// dispatches from the table and a read lists its verbs from the same rows.

// verbMode is what a verb of an address needs and what its call answers.
type verbMode int

const (
	// editVerb needs an editable map and answers the change it made.
	editVerb verbMode = iota
	// windowVerb needs no map and answers the window's state.
	windowVerb
	// openVerb needs no open map and answers the change it made.
	openVerb
)

// verbRun runs a verb on the address whose key is key with the call's
// arguments.
type verbRun func(e *MapEditor, key string, m mapInput) (editorChange, error)

// addressVerb is one verb of an address. takes lists its arguments beside at
// in mapKeys' form, help is what a verbose read says of it, need reports that
// it works there now and so stands in a read's list. act is a verb the tool
// answers as its plain call does; a verb with neither run nor act is served by
// the general route of its command.
type addressVerb struct {
	mode  verbMode
	takes string
	help  string
	need  func(e *MapEditor, key string) bool
	run   verbRun
	act   func(e *MapEditor, key string) error
}

// modIsOpen and savesMod need an open mod; asksImport an import's question.
func modIsOpen(e *MapEditor, _ string) bool  { return e.currentModStatus().Open }
func noModOpen(e *MapEditor, _ string) bool  { return !e.currentModStatus().Open }
func showsPopup(e *MapEditor, _ string) bool { return len(e.windowFields()) > 0 }
func asksImport(e *MapEditor, _ string) bool { return e.confirmedFor("asset", "", "", "") }

func hasScript(e *MapEditor, _ string) bool { return e.doc != nil && e.doc.Script != nil }

// both is a need that asks a and b.
func both(a, b func(*MapEditor, string) bool) func(*MapEditor, string) bool {
	return func(e *MapEditor, key string) bool { return a(e, key) && b(e, key) }
}

// when is v that works only while need holds.
func when(need func(*MapEditor, string) bool, v addressVerb) addressVerb {
	v.need = need
	return v
}

func noTab(key string, open int) error {
	return words.Refuse("editor.refusal.no_tab", key, open)
}

// showsPage reports a page the mod window shows now.
func showsPage(e *MapEditor, key string) bool {
	names := e.modPageNames()
	if alias, ok := modPageAliases[key]; ok {
		key = cmp.Or(alias, key)
	}
	return modIsOpen(e, key) && slices.Contains(names, key)
}

// takesNoModMap reports an open map that copy puts into a mod.
func takesNoModMap(e *MapEditor, _ string) bool { return e.editable() && !e.currentModStatus().Open }

// found is a list find reads.
func found() addressVerb { return addressVerb{mode: windowVerb} }

// showTab shows the open map at place key of the tab bar.
func showTab(e *MapEditor, key string) error {
	if i, err := pathIndex(key); err != nil || i >= e.OpenMapCount() || i != e.ShownMap() && !e.ShowOpenMap(i) {
		return noTab(key, e.OpenMapCount())
	}
	return nil
}

// addressTarget is one row: a path, one ending "/" taking a key after it.
// page marks a row read through the mod window's page reader.
type addressTarget struct {
	at    string
	page  bool
	verbs map[string]addressVerb
}

// targetOf is the row of at: at itself, or the row ending "/" that takes at's
// last segment as its key.
func targetOf(at string) (addressTarget, string, bool) {
	rows := addressTargets()
	find := func(path string) int {
		return slices.IndexFunc(rows, func(t addressTarget) bool { return t.at == path })
	}
	if i := find(at); i >= 0 && !strings.HasSuffix(at, "/") {
		return rows[i], "", true
	}
	cut := strings.LastIndexByte(at, '/') + 1
	if i := find(at[:cut]); cut > 0 && cut < len(at) && i >= 0 {
		return rows[i], at[cut:], true
	}
	return addressTarget{}, "", false
}

// offMapRoots are the roots that stand beside the shown map.
var offMapRoots = []string{"tabs", "recent", "catalog", "popup", "mod"}

// mapTargets are the addresses of a map that are no record.
func mapTargets() []string {
	var out []string
	for _, t := range addressTargets() {
		root, _, _ := strings.Cut(t.at, "/")
		if !slices.Contains(offMapRoots, root) || strings.HasPrefix(t.at, "mod/talk") {
			out = append(out, t.at)
		}
	}
	return out
}

// addressRoots are the first segments an address can start with.
func addressRoots() []string {
	var out []string
	add := func(at string) {
		root, _, _ := strings.Cut(at, "/")
		if !slices.Contains(out, root) {
			out = append(out, root)
		}
	}
	for _, t := range addressTargets() {
		add(t.at)
	}
	for _, k := range slices.Sorted(maps.Keys(recordKinds)) {
		if recordRoot(k.String()) {
			add(k.String())
		}
	}
	return out
}

// body is the command of decode and apply as a verb's run.
func body[A any](decode func(*MapEditor, json.RawMessage) (A, error), apply func(*MapEditor, A) (editorChange, error)) verbRun {
	return func(e *MapEditor, _ string, m mapInput) (editorChange, error) {
		return runMap(m, func(raw json.RawMessage) (A, error) { return decode(e, raw) },
			func(a A) (editorChange, error) { return apply(e, a) })
	}
}

// keyed gives the address's key to next as the argument name, which the call
// itself cannot give.
func keyed(name string, value func(string) (any, error), next verbRun) verbRun {
	return func(e *MapEditor, key string, m mapInput) (editorChange, error) {
		if m[name] != nil {
			return editorChange{}, argumentError{words.Refuse("editor.refusal.unknown_argument", name)}
		}
		v, err := value(key)
		if err != nil {
			return editorChange{}, argumentError{err}
		}
		return next(e, key, m.put(name, v))
	}
}

// given puts a fixed argument of the address before next.
func given(name string, value any, next verbRun) verbRun {
	return keyed(name, func(string) (any, error) { return value, nil }, next)
}

func indexKey(key string) (any, error) { return pathIndex(key) }

func rawKey(key string) (any, error) { return key, nil }

// nameKey is the name an escaped last segment spells.
func nameKey(key string) (any, error) {
	name := unescapePath.Replace(key)
	if name == "" || escapeSegment(name) != key {
		return nil, words.Refuse("editor.refusal.unknown_address", key, escapeSegment(name))
	}
	return name, nil
}

// orderedFields puts fields given as an object into the ordered list the
// field commands decode.
func orderedFields(next verbRun) verbRun {
	return func(e *MapEditor, key string, m mapInput) (editorChange, error) {
		if m["fields"] != nil {
			fields, err := modValues(m["fields"])
			if err != nil {
				return editorChange{}, argumentError{err}
			}
			m.put("fields", fields)
		}
		return next(e, key, m)
	}
}

// selectionEdit moves or deletes records as a drag or Delete of a selection
// does: an area's objects, or the listed records.
func selectionEdit(verb string) verbRun {
	return func(e *MapEditor, _ string, m mapInput) (editorChange, error) {
		if err := m.selector("records", e.shownMap); err != nil {
			return editorChange{}, argumentError{err}
		}
		if verb == "remove" {
			return body((*MapEditor).decodeDeleteRecords, (*MapEditor).commandDeleteRecords)(e, "", m)
		}
		if err := m.unpack("by", "dx", "dy"); err != nil {
			return editorChange{}, argumentError{err}
		}
		if m["area"] != nil {
			return body((*MapEditor).decodeMoveArea, (*MapEditor).commandMoveArea)(e, "", m)
		}
		return body((*MapEditor).decodeMoveRecords, (*MapEditor).commandMoveRecords)(e, "", m)
	}
}

// talkVerb writes or deletes the dialogue the key names, under base.
func talkVerb(base, verb string) verbRun {
	return func(e *MapEditor, key string, m mapInput) (editorChange, error) {
		path := base + key
		if _, err := dialogueTarget(path, m); err != nil {
			return editorChange{}, argumentError{err}
		}
		if verb == "remove" {
			return body((*MapEditor).decodeDeleteDialogue, (*MapEditor).commandDeleteDialogue)(e, key, m)
		}
		ch, err := body((*MapEditor).decodeWriteDialogue, (*MapEditor).commandWriteDialogue)(e, key, m)
		if err == nil {
			if ch.detail == nil {
				ch.detail = map[string]any{}
			}
			ch.detail["at"] = path
		}
		return ch, err
	}
}

func addKind(e *MapEditor, kind string, m mapInput) (editorChange, error) {
	return given("kind", kind, body((*MapEditor).decodeAddRecord, (*MapEditor).commandAdd))(e, "", m)
}

func setMapFieldVerb(scope string) verbRun {
	return func(e *MapEditor, _ string, m mapInput) (editorChange, error) {
		fields, err := modValues(m["fields"])
		if err != nil || len(fields) != 1 {
			return editorChange{}, argumentError{words.Refuse("editor.refusal.one_map_field")}
		}
		delete(m, "fields")
		m.put("scope", scope).put("key", fields[0].Key).put("value", fields[0].Value)
		return body((*MapEditor).decodeMapField, (*MapEditor).commandSetMapField)(e, "", m)
	}
}

func showModeVerb(mode string) addressVerb {
	return addressVerb{mode: windowVerb, run: given("mode", mode, body((*MapEditor).decodeMode, (*MapEditor).commandMode))}
}

func showPageVerb(page string) addressVerb {
	return addressVerb{mode: windowVerb, help: "Show the page as its tab does; W opens when it is not shown",
		run: given("name", page, body((*MapEditor).decodeModPage, (*MapEditor).commandModPage))}
}

func showPageKeyVerb() addressVerb {
	v := showPageVerb("")
	v.run = keyed("name", rawKey, body((*MapEditor).decodeModPage, (*MapEditor).commandModPage))
	return v
}

// importedKinds lists the pages whose rows copy takes, with their kinds.
func importedKinds() string {
	var listed []string
	for _, p := range modRowPages {
		var kinds []string
		for _, c := range modRowCopies[p.Scope] {
			kinds = append(kinds, c.Kind)
		}
		if kinds != nil {
			listed = append(listed, p.Name()+" ("+strings.Join(kinds, ", ")+")")
		}
	}
	return strings.Join(listed, ", ")
}

func pageCopies(_ *MapEditor, page string) bool {
	return slices.ContainsFunc(modRowPages, func(p ModRowPage) bool { return p.Name() == page && len(modRowCopies[p.Scope]) > 0 })
}

// recentTargets are the rows of a recent list, kind "map" or
// "mod".
func recentTargets(at, kind string) addressTarget {
	return addressTarget{at: at, verbs: map[string]addressVerb{
		"open": {mode: openVerb, takes: "?discard ?game", help: "Open the entry as the recent list does; discard drops unsaved changes, game names the game a mod for both opens in",
			run: given("kind", kind, keyed("n", indexKey, body((*MapEditor).decodeRecent, (*MapEditor).commandOpenRecent)))},
		"remove": {mode: openVerb, help: "Take the entry off the list; its file stays. Answers both lists",
			run: given("kind", kind, keyed("n", indexKey, body((*MapEditor).decodeRecent, (*MapEditor).commandForgetRecent)))},
	}}
}

// talkTargets are a folder of dialogues and one dialogue of it.
func talkTargets(base string) []addressTarget {
	return []addressTarget{{at: base, verbs: map[string]addressVerb{"find": found()}}, {at: base + "/", verbs: map[string]addressVerb{
		"set": {takes: "nodes", run: talkVerb(base+"/", "set")}, "remove": {run: talkVerb(base+"/", "remove")}}}}
}

func addressTargets() []addressTarget {
	hasZones := func(e *MapEditor, _ string) bool { _, ok := e.dropZones(); return ok }
	mapField := func(scope string) addressTarget {
		return addressTarget{at: "map/" + scope, verbs: map[string]addressVerb{"set": {takes: "fields", run: setMapFieldVerb(scope)}}}
	}
	out := []addressTarget{
		{at: "map", verbs: map[string]addressVerb{
			"find":  {takes: "text"},
			"set":   {takes: resizeKeys, run: body((*MapEditor).decodeResizeMap, (*MapEditor).commandResizeMap)},
			"add":   {mode: openVerb, takes: newMapKeys, run: body((*MapEditor).decodeNewMap, func(e *MapEditor, o mapOpening) (editorChange, error) { return e.commandNewMap(o.source, o.discard) })},
			"copy":  {takes: copyKeys},
			"move":  {takes: "area by ?records", run: selectionEdit("move")},
			"paint": {takes: allVerbArgs},
			"open":  {mode: windowVerb, takes: "?x ?y", help: "With x,y scroll the cell into view and answer its window pixels; without show the Map mode", run: showModeVerb("map").run},
		}},
		mapField("metadata"), mapField("pages"), mapField("package"),
		{at: "records", verbs: map[string]addressVerb{"find": {takes: "?rule ?area"}, "set": {takes: selectorKeys + " fields ?dry"},
			"move": {takes: moveRecordKeys}, "remove": {takes: selectorKeys + " ?dry"}, "copy": {takes: copyKeys}}},
		{at: "selection", verbs: map[string]addressVerb{"move": {takes: "records by", run: selectionEdit("move")}, "remove": {takes: "records", run: selectionEdit("remove")}}},
		{at: "drop", verbs: map[string]addressVerb{"set": {takes: "x y", run: body((*MapEditor).decodeDropCell, (*MapEditor).commandSetDropCell),
			need: func(e *MapEditor, _ string) bool { _, zones := e.dropZones(); return !zones }}}},
		{at: "zones", verbs: map[string]addressVerb{"find": found(), "add": {takes: "x y", need: hasZones, run: body((*MapEditor).decodeAddDropZone, (*MapEditor).commandAddDropZone)}}},
		{at: "zones/", verbs: map[string]addressVerb{
			"move":   {takes: "x y", need: hasZones, run: keyed("zone", indexKey, body((*MapEditor).decodeMoveDropZone, (*MapEditor).commandMoveDropZone))},
			"remove": {need: hasZones, run: keyed("zone", indexKey, body((*MapEditor).decodeDeleteDropZone, (*MapEditor).commandDeleteDropZone))}}},
		{at: "groups", verbs: map[string]addressVerb{"set": {takes: groupKeys, run: body((*MapEditor).decodeSetUnitsGroup, (*MapEditor).commandSetUnitsGroup)}}},
		{at: "groups/", verbs: map[string]addressVerb{"open": {help: "Recall group 1 to 9 and frame it, as the number keys do",
			run: keyed("group", indexKey, body((*MapEditor).decodeSelectGroup, (*MapEditor).commandSelectGroup))}}},
		{at: "Stock", verbs: map[string]addressVerb{"add": {takes: relationsKeys, run: body((*MapEditor).decodeAddStock, (*MapEditor).commandAddStock)}}},
		{at: "box", verbs: map[string]addressVerb{"add": {takes: boxKeys, need: hasScript, run: body((*MapEditor).decodeAddBoxArea, (*MapEditor).commandAddBoxArea)}}},
		{at: "Trigger", verbs: map[string]addressVerb{"add": {takes: triggerKeys,
			need: both(hasScript, func(e *MapEditor, _ string) bool { _, ok := Seam[InspectionTriggerWizard](e.doc.Edits); return ok }),
			run: func(e *MapEditor, _ string, m mapInput) (editorChange, error) {
				if m["actions"] != nil || m["name"] != nil || m["conditions"] != nil {
					return body((*MapEditor).decodeWriteTrigger, (*MapEditor).commandWriteTriggerDialogue)(e, "", m)
				}
				return addKind(e, string(KindTrigger), m)
			}}}},
		{at: "goals", verbs: map[string]addressVerb{"find": found()}},
		{at: "goals/", verbs: map[string]addressVerb{"set": {takes: "target", run: aimGoal}}},
		{at: "variables", verbs: map[string]addressVerb{"move": {need: hasScript, run: body((*MapEditor).decodeMoveVariables, func(e *MapEditor, _ struct{}) (editorChange, error) { return e.commandMoveVariables() })}}},
		{at: "variables/", verbs: map[string]addressVerb{"set": {takes: "?to ?name", run: keyed("number", indexKey, body((*MapEditor).decodeNameVariable, (*MapEditor).commandNameVariable))}}},
		{at: "globals", verbs: map[string]addressVerb{"add": {need: both(hasScript, modIsOpen), run: body((*MapEditor).decodeAddGlobal, (*MapEditor).commandNewGlobal)}}},
		{at: "messages"},
		{at: "messages/", verbs: map[string]addressVerb{"set": {takes: "parts", run: func(e *MapEditor, key string, m mapInput) (editorChange, error) {
			if m["page"] != nil {
				return editorChange{}, argumentError{words.Refuse("editor.refusal.page_in_at")}
			}
			return keyed("page", indexKey, body((*MapEditor).decodeWriteMessage, (*MapEditor).commandWriteMessage))(e, key, m)
		}}}},
		{at: "layers"},
		{at: "layers/", verbs: map[string]addressVerb{"set": {takes: "on", run: keyed("layer", rawKey, body((*MapEditor).decodeSetLayer, (*MapEditor).commandSetLayer))}}},
		{at: "texts", verbs: map[string]addressVerb{"find": {takes: "text ?scope ?sources ?lang ?regex"}, "set": {takes: textsKeys, run: body((*MapEditor).decodeTextsInside, (*MapEditor).commandSetTextsInside),
			need: func(e *MapEditor, _ string) bool { _, ok := e.textsInsideHost(); return ok }}}},
		{at: "script", verbs: map[string]addressVerb{"set": {takes: "?extend", run: body((*MapEditor).decodeScriptForm, (*MapEditor).commandScriptForm),
			need: both(hasScript, func(e *MapEditor, _ string) bool { _, ok := Seam[InspectionScriptForm](e.doc.Edits); return ok })}}},
		{at: "brushes", verbs: map[string]addressVerb{"paint": {takes: allVerbArgs}}},
		{at: "heights", verbs: map[string]addressVerb{"paint": {takes: allVerbArgs}}},
	}
	out = append(out, talkTargets("dialogues")...)
	out = append(out, talkTargets("mod/talk")...)
	return append(out, windowTargets()...)
}

// aimGoal points the goal the key numbers at the record target names.
func aimGoal(e *MapEditor, key string, m mapInput) (editorChange, error) {
	var zero editorChange
	index, err := pathIndex(key)
	if err != nil {
		return zero, argumentError{err}
	}
	var target string
	if err := json.Unmarshal(m["target"], &target); err != nil {
		return zero, argumentError{words.Refuse("editor.refusal.goal_needs_target", "goals/"+key)}
	}
	ref, err := recordKey(strings.TrimPrefix(target, tabPrefix(e.shownMap)))
	if err != nil {
		return zero, argumentError{err}
	}
	for _, name := range []string{"goal", "kind", "index"} {
		if m[name] != nil {
			return zero, argumentError{words.Refuse("editor.refusal.unknown_argument", name)}
		}
	}
	delete(m, "target")
	m.put("goal", index).put("kind", ref.Kind).put("index", ref.Index)
	return body((*MapEditor).decodeSetGoalTarget, (*MapEditor).commandSetGoalTarget)(e, key, m)
}

// windowTargets are the rows beside the shown map: the open maps, the start
// page's lists, the catalogue, the shown popup and the mod window.
func windowTargets() []addressTarget {
	window := func(takes, help string, run verbRun) addressVerb {
		return addressVerb{mode: windowVerb, takes: takes, help: help, run: run}
	}
	mission := func(next verbRun) verbRun { return keyed("mission", nameKey, next) }
	return []addressTarget{
		{at: "tabs", verbs: map[string]addressVerb{"find": found()}},
		{at: "tabs/", verbs: map[string]addressVerb{"open": {mode: windowVerb, act: showTab, help: "Show the map as a click on its tab does; the map left keeps its view, selection, changes and history"}}},
		{at: "recent", verbs: map[string]addressVerb{"find": found()}},
		recentTargets("recent/maps/", "map"),
		recentTargets("recent/mods/", "mod"),
		{at: "catalog", verbs: map[string]addressVerb{"find": found()}},
		{at: "catalog/", verbs: map[string]addressVerb{"open": {mode: openVerb, takes: "?discard ?game", help: "Open the catalogue row as Enter on it does; discard drops unsaved changes, game names the game a mod for both opens in",
			run: keyed("name", nameKey, body((*MapEditor).decodeOpenCatalogMap, (*MapEditor).commandOpenCatalogMap))}}},
		{at: "popup", verbs: map[string]addressVerb{"set": when(showsPopup, window("fields",
			"Set one field of the shown popup as the person does: a choice by its number or label, a text or number typed over the field; W applies it as Enter does, other popups keep it until their apply button. key with button presses a button",
			setPopup))}},
		{at: "mod", page: true, verbs: map[string]addressVerb{
			"open": when(modIsOpen, showModeVerb("mod")),
			"save": {mode: windowVerb, need: modIsOpen, act: func(e *MapEditor, _ string) error { return e.Key("savemod") },
				help: "Save mod (Ctrl+Alt+S): the whole open mod, its pages, the open map and the other open maps with unsaved changes"},
			"add": when(noModOpen, window("?id ?title ?game ?open_map",
				"id and title create a mod as W's start page does, for game: the game shown without it, and required with nothing open. open_map true makes a mod of the open map of no mod, as File > Make a mod from this map does: a folder named for the map with a copy of it, its texts and one mission that plays it",
				addMod)),
			"copy": when(takesNoModMap, window("?to_mod",
				"Add the open map of no mod to a mod, as File > Add to a mod does: the map and its texts are copied in, the copy becomes the open map and the first file stays. Without to_mod nothing changes and the mods are listed with the file the copy would take",
				body((*MapEditor).decodeAddOpenMapToMod, (*MapEditor).commandAddOpenMapToMod))),
		}},
		{at: "mod/", page: true, verbs: map[string]addressVerb{
			"set":  {},
			"open": when(showsPage, showPageKeyVerb()),
			"copy": {mode: windowVerb, takes: "from_mod keys ?rename ?replace ?dry", need: both(pageCopies, modIsOpen),
				help: "Copy rows of this page of another mod's folder from_mod into the open mod as one edit and one undo step, each row written as set writes it: a new row by the page's add field, which makes its key here (the result's rows map each key of from_mod to its key here); a row every mod's page shows (a spell, a town) is written over the open mod's row of that key. " +
					"Pictures the rows name are imported; one under a name the open mod holds already refuses unless replace is true. Texts come in every language. A choice naming another row of the page follows that row's key when the call copies it, else names the open mod's row of the key rename gives, or of the same key. " +
					"rename: key of from_mod to its key here. A row the page refuses, or one with a line the page cannot write, refuses the whole call and nothing changes; dry lists what would be written. Pages and kinds of row copied: " + importedKinds(),
				run: keyed("page", rawKey, body((*MapEditor).decodeImportModRows, (*MapEditor).commandImportModRows))},
		}},
		{at: "mod/missions", verbs: map[string]addressVerb{
			"open": when(modIsOpen, showPageVerb("missions")),
			"add": when(modIsOpen, window("?path ?kind ?number ?folder ?after ?class ?sex",
				"path and kind add a map as W's Maps page does: path is a map the page offers (maps/name.alm) or a map file of the computer, which is copied in first; kind guest makes a guest mission (with after, class and sex can limit who plays it), replace a replacement of mission number, draft adds the map alone. folder alone adds every map of that folder as drafts",
				addMission)),
			"copy": when(modIsOpen, window("from_mod to_mod maps ?replace",
				"Add maps of the mod at from_mod to the open mod to_mod (its id) as one edit: each map (a mission key of from_mod or a map path in it) with its pages, labels, dialogues and speaker records with their pictures. A map that replaces mission N there replaces N here, a guest mission's map becomes a guest mission, any other stays a draft. A number this mod already replaces or a speaker number it holds for another record refuses and changes nothing; so does a picture held with other bytes, unless replace is true",
				body((*MapEditor).decodeCopyModMaps, (*MapEditor).commandCopyModMaps))),
			"check": {mode: windowVerb, takes: "?verbose", need: modIsOpen},
		}},
		{at: "mod/missions/", verbs: map[string]addressVerb{
			"check": {mode: windowVerb, takes: "?verbose", need: modIsOpen},
			"set": window("?fields ?kind ?number ?after ?successor ?class ?sex",
				"fields sets fields of the mission's row in order as one undo step, as the Maps page does: kind, number, after, key, guest, gold, class, sex, report, landing, party.N.* (character (-1 main hero), level), adjust.N.* (character (-1 main hero), another, "+adjustNumberHelp+"), both tables take "+mainHeroHelp+", both tables' gear fields (weapon, shield, armour0 to armour7: item code or name, 0 empty, -1 his own; armour: 1 sets all eight, 0 his own; wear and pack: names split by commas), buttons (party.0.add, adjust.0.add, N.up, N.down, N.remove), missiontitle.LANG, missionbriefing.LANG, passage (map, brief, none), briefing-screen (scroll, none), road-from (mission number), map-point (X,Y) and AutoGetMission. A party member set to the main hero takes no level, weapon, shield, armour, wear or pack. "+
					"kind changes the map's kind and place before any fields: draft takes the mission row away and keeps the map, guest is played after the win of mission after, replace replaces campaign mission number, campaign chains after mission after. With guest or campaign and after, class and sex limit the link to those starting heroes. "+
					"after and successor set links: the mission whose win starts a guest, the mission its win leads to (0 keeps the install's, -1 none); class and sex narrow successor to those starting heroes",
				setMission),
			"move": window("?number ?step ?place ?class ?sex",
				"Give exactly one of number (renumbers the mission; a guest or added mission moves its chain and hand-outs with it), step (up or down on the Maps page's list) or place (another place of the campaign graph: a mission number it then follows, a choice of read mod/campaign.N's place field, or a hand-out row's pick)",
				mission(body((*MapEditor).decodeMoveMission, (*MapEditor).commandMoveMission))),
			"remove": window("?confirmed",
				"Remove the mission row as the Maps page's Remove does; its map stays in the mod as a draft. A question the page asks first comes back as asks and nothing changes; the same call with confirmed answers it",
				mission(body((*MapEditor).decodeRemoveMission, (*MapEditor).commandRemoveMission))),
		}},
		{at: "mod/handout", page: true, verbs: map[string]addressVerb{
			"set": {},
			"add": when(modIsOpen, window("town building mission ?npc ?fields",
				"Add a hand-out of mission to the town (the chapter number of its node) as the node's add field of building does (building is that add key without add.), then set fields as set at the pick does; npc is the tavern visitor. The result's pick is the new hand-out",
				orderedFields(body((*MapEditor).decodeWriteTownOffer, (*MapEditor).commandWriteTownOffer)))),
		}},
		{at: "mod/handout/", verbs: map[string]addressVerb{"set": window("fields",
			"Set fields of the hand-out or town of this pick in order as one edit, as the Graph page's pick fields do: building, npc, town, chapter, mission (for a tavern row also a mission row key), topic, kind, from, stages, won, global, globalcmp, globalvalue, talk, when and lasts, order, more, off or remove. The result's pick is the hand-out the write leaves",
			keyed("pick", nameKey, orderedFields(body((*MapEditor).decodeWriteHandout, (*MapEditor).commandWriteHandout))))}},
		{at: "mod/assets", verbs: map[string]addressVerb{
			"add": when(asksImport, window("confirmed", "Answer the question an import asked: the file held under that name is replaced",
				body((*MapEditor).decodeImportModAsset, (*MapEditor).commandImportModAsset))),
			"move": when(modIsOpen, window("", "Carry the files the mod's rows name on old paths to their places under the mod's tree, as W's Move old paths button does: files are copied, rows rewritten and old files removed in the mod's folder at once, and the undo history ends. Unsaved changes are refused; a place holding another file is refused, naming both",
				body((*MapEditor).decodeMoveOldFiles, (*MapEditor).commandMoveOldFiles))),
		}},
		{at: "mod/assets/", verbs: map[string]addressVerb{"add": when(modIsOpen, window("?path ?confirmed",
			"Import the file path of the computer as assets/KIND/NAME, KIND one that read mod/assets lists, NAME the file's own name in lower case, held to the rule the game reads that kind by, as one edit and one undo step the save writes. A name the mod holds already asks first; confirmed answers it",
			importAsset))}},
		{at: "mod/package", page: true, verbs: map[string]addressVerb{
			"set": {},
			"save": when(modIsOpen, window("?output ?confirmed",
				"Publish the open mod as W's Publish button does: a packed copy in the publish folder, which output sets first. A question W asks first (save unsaved changes, replace a published file) comes back as asks; confirmed answers it",
				body((*MapEditor).decodePublishMod, (*MapEditor).commandPublishMod))),
		}},
		{at: "mod/diff"},
	}
}

// setPopup sets the one field fields names on the shown popup.
func setPopup(e *MapEditor, _ string, m mapInput) (editorChange, error) {
	fields, err := modValues(m["fields"])
	if err != nil || len(fields) != 1 || m["key"] != nil || m["value"] != nil {
		return editorChange{}, argumentError{words.Refuse("editor.refusal.window_field_one_value")}
	}
	delete(m, "fields")
	m.put("key", fields[0].Key).put("value", fields[0].Value)
	return body((*MapEditor).decodeSetPopupField, (*MapEditor).commandSetPopupField)(e, "", m)
}

// addMod creates a mod by its id and title, or makes one of the open map.
func addMod(e *MapEditor, _ string, m mapInput) (editorChange, error) {
	if m["open_map"] == nil {
		return body((*MapEditor).decodeNewMod, (*MapEditor).commandNewMod)(e, "", m)
	}
	var on bool
	if err := json.Unmarshal(m["open_map"], &on); err != nil || !on || len(m) != 1 {
		return editorChange{}, argumentError{words.Refuse("editor.refusal.unknown_argument", "open_map")}
	}
	return e.commandMakeMod()
}

func addMission(e *MapEditor, _ string, m mapInput) (editorChange, error) {
	if m["folder"] != nil {
		return body((*MapEditor).decodeAddMapsFromFolder, (*MapEditor).commandAddMapsFromFolder)(e, "", m)
	}
	return body((*MapEditor).decodeAddMapToMod, (*MapEditor).commandAddMapToMod)(e, "", m)
}

// setMission is a mission's kind and place, its links, or its row's fields.
func setMission(e *MapEditor, key string, m mapInput) (editorChange, error) {
	run := orderedFields(body((*MapEditor).decodeWriteMission, (*MapEditor).commandWriteMission))
	switch {
	case m["kind"] != nil:
		run = orderedFields(body((*MapEditor).decodePlaceMission, (*MapEditor).commandPlaceMission))
	case m["after"] != nil || m["successor"] != nil:
		run = body((*MapEditor).decodeLinkMissions, (*MapEditor).commandLinkMissions)
	}
	return keyed("mission", nameKey, run)(e, key, m)
}

// importAsset imports into the folder the key names; an answer to the
// import's question names no folder.
func importAsset(e *MapEditor, key string, m mapInput) (editorChange, error) {
	run := body((*MapEditor).decodeImportModAsset, (*MapEditor).commandImportModAsset)
	if m["confirmed"] == nil {
		run = keyed("kind", rawKey, run)
	}
	return run(e, key, m)
}

// recordRoot reports a record kind that addresses start with.
func recordRoot(path string) bool {
	k := RecordKind(path)
	row, ok := recordKinds[k]
	return ok && (row.listed || row.fielded || slices.Contains(addCommandKinds(), k))
}

// formAt are the verbs the table lists at path.
func (e *MapEditor) formAt(path string) verbForms {
	form := verbForms{}
	if recordRoot(path) {
		for verb, v := range e.formAt("records") {
			form[verb] = v
		}
		e.kindVerbs(RecordKind(path), form)
	}
	t, key, ok := targetOf(path)
	if !ok {
		return form
	}
	for verb, v := range t.verbs {
		if v.need == nil || v.need(e, key) {
			form[verb] = v.takes
		} else {
			delete(form, verb)
		}
	}
	return form
}

// kindVerbs drops from form what no record of kind k takes, and gives add its
// arguments where k's records are made.
func (e *MapEditor) kindVerbs(k RecordKind, form verbForms) {
	row := recordKinds[k]
	for verb, takes := range map[string]bool{
		"set": row.fielded, "move": e.takesSelection(k), "copy": e.takesSelection(k),
		"remove": row.editable || row.scripted || k == KindPlayer || k == KindScenery,
		"add":    false,
	} {
		if !takes {
			delete(form, verb)
		}
	}
	// The kinds the add window makes are the host's to offer; a script node
	// needs a script.
	made := slices.Contains(addCommandKinds(), k) && e.doc != nil && e.doc.Script != nil
	if stepped, ok := addKindOf(k); ok && len(stepped.Steps) > 0 {
		made = e.offersKind(k)
	}
	if made {
		form["add"] = "?values ?x ?y"
	}
}

// isTabAddress reports an open map's own address, tabs/N.
func isTabAddress(at string) bool {
	n, ok := strings.CutPrefix(at, "tabs/")
	return ok && !strings.Contains(n, "/")
}

// verbsAt are the verbs a read of at names; the height map reads by area.
func (e *MapEditor) verbsAt(at string) ([]string, error) {
	m := mapInput{}.put("at", at)
	if at == "heights" {
		m.put("area", []int{0, 0, 0, 0})
	}
	v, err := e.readAt(m.raw())
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out struct{ Verbs []string }
	err = json.Unmarshal(b, &out)
	return out.Verbs, err
}

// notTaken is the answer to verb at at that failed with why, or that no body
// runs when why is nil. Where at's read does not name verb it says what at
// takes, and after that the reason a command gave; else why stands.
func (e *MapEditor) notTaken(at, verb string, why error) error {
	verbs, err := e.verbsAt(at)
	if err != nil && why == nil {
		// A row that names nothing to read still takes its own verbs.
		if _, _, named := targetOf(at); named {
			verbs, err = e.formAt(at).verbs(), nil
		} else if isModAddress(at) {
			verbs, err = []string{"read", "set"}, nil
		}
	}
	switch {
	case err != nil && why == nil:
		return argumentError{err}
	case err != nil || slices.Contains(verbs, verb):
		return why
	}
	list := strings.Join(verbs, ", ")
	if why == nil {
		return argumentError{words.Refuse("editor.refusal.address_takes", at, list, verb)}
	}
	if bad, ok := why.(argumentError); ok {
		why = bad.error
	}
	return argumentError{words.Refuse("editor.refusal.address_takes_why", at, list, verb, why)}
}

// readsAsTarget reports a path the map target reader reads.
func readsAsTarget(path string) bool {
	if t, _, ok := targetOf(path); ok {
		return !t.page
	}
	return recordRoot(path)
}

// listAt is what find and read give at a list beside the map.
func (e *MapEditor) listAt(path string) (any, error) {
	switch path {
	case "tabs":
		type tab struct {
			At string `json:"at"`
			OpenMapRow
		}
		rows := []tab{}
		for i, r := range e.OpenMapRows() {
			rows = append(rows, tab{"tabs/" + strconv.Itoa(i), r})
		}
		return rows, nil
	case "recent":
		return e.recentReport().detail, nil
	}
	o, err := e.decodeOpenCatalogMap(json.RawMessage(`{}`))
	if err != nil {
		return nil, err
	}
	ch, err := e.commandOpenCatalogMap(o)
	if err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for _, name := range ch.detail["maps"].([]string) {
		rows = append(rows, map[string]any{"at": "catalog/" + escapeSegment(name), "name": name})
	}
	return rows, nil
}

// readBeside reads an address that stands beside the shown map into out;
// false means path is not one.
func (e *MapEditor) readBeside(path string, q addressRead, out map[string]any) (bool, error) {
	root, key, _ := strings.Cut(path, "/")
	rest := key[strings.LastIndexByte(key, '/')+1:]
	switch {
	case path == "tabs" || path == "recent" || path == "catalog":
		rows, err := e.listAt(path)
		out[path] = rows
		return true, err
	case root == "tabs":
		i, err := pathIndex(key)
		if err != nil || i >= e.OpenMapCount() {
			return true, noTab(key, e.OpenMapCount())
		}
		out["tab"], out["under"] = e.OpenMapRows()[i], path+"/ADDRESS reads and sets a record of that map"
	case root == "recent":
		list, _, _ := strings.Cut(key, "/")
		rows := e.recentReport().detail[list].([]map[string]any)
		n, err := pathIndex(rest)
		if err != nil || n < 1 || n > len(rows) {
			return true, words.Refuse("editor.refusal.no_recent", strings.TrimSuffix(list, "s"), n)
		}
		out["entry"] = rows[n-1]
	case root == "catalog":
		name := unescapePath.Replace(key)
		if e.catalogRow(name) < 0 {
			return true, words.Refuse("editor.refusal.no_catalog_map", name)
		}
		out["name"] = name
	case path == "popup":
		out["fields"], out["buttons"] = e.windowFields(), e.windowControls()
	case path == "mod/missions" || root == "mod" && strings.HasPrefix(key, "missions/"):
		return true, e.readMissionAt(path, out)
	case strings.HasPrefix(path, "mod/handout/"):
		pick := unescapePath.Replace(rest)
		page, _ := e.modGraph()
		i := slices.IndexFunc(page.Nodes, func(n CampaignGraphNode) bool { return n.Pick == pick })
		if i < 0 {
			return true, words.Refuse("editor.refusal.unknown_address", path, "mod/handout")
		}
		out["pick"], out["title"] = pick, e.mcpDisplay(page.Nodes[i].Title)
	case path == "mod/assets" || strings.HasPrefix(path, "mod/assets/"):
		kinds, found := []map[string]any{}, path == "mod/assets"
		if host, ok := Seam[InspectionModAssets](e.modEdits()); ok {
			for _, kind := range host.ModAssetKinds() {
				kinds = append(kinds, map[string]any{"at": "mod/assets/" + kind, "kind": kind})
				found = found || kind == rest
			}
		}
		if !found {
			return true, words.Refuse("editor.refusal.unknown_address", path, "mod/assets")
		}
		out["kinds"] = kinds
	case path == "mod/diff":
		if q.Values == nil {
			out["values"] = "a and b, two mod folders of the computer"
			return true, nil
		}
		v, err := e.readDiffMods(q.Values)
		if err != nil {
			return true, err
		}
		maps.Copy(out, v.(map[string]any))
	default:
		return false, nil
	}
	return true, nil
}

func MissionAddress(name string) string { return "mod/missions/" + escapeSegment(name) }

// readMissionAt reads the missions and the graph, or the one mission whose
// key or map the last segment names.
func (e *MapEditor) readMissionAt(path string, out map[string]any) error {
	v, err := e.readModMissions(json.RawMessage(`{}`))
	if err != nil {
		return err
	}
	all := v.(map[string]any)
	rows := all["missions"].([]map[string]any)
	var options []string
	for _, row := range rows {
		name, ok := row["key"].(string)
		if !ok {
			name = row["map"].(string)
		}
		row["at"] = MissionAddress(name)
		options = append(options, row["at"].(string))
	}
	if path == "mod/missions" {
		maps.Copy(out, all)
		return nil
	}
	name := unescapePath.Replace(strings.TrimPrefix(path, "mod/missions/"))
	for _, row := range rows {
		if row["key"] == name || row["map"] == name {
			out["mission"] = row
			return nil
		}
	}
	return nearAddress(path, options)
}

// pressed decodes key's button call into the press of a shown control.
func (e *MapEditor) pressed(raw json.RawMessage) (pressArgs, error) {
	a, err := decodeArgs[struct{ Button, Field, Value string }](raw, mapKeys("button ?field ?value"))
	return pressArgs{Key: a.Button, Field: a.Field, Value: a.Value}, err
}

// cellCall reports the x or y of a call, which makes open at map the scroll
// to a cell.
func cellCall(m mapInput) bool { return m["x"] != nil || m["y"] != nil }

// openCell scrolls the cell into view and answers its window pixels.
func (e *MapEditor) openCell(a editorToolArgs) error {
	if err := e.mcpCellCheck(a); err != nil {
		return err
	}
	cell := image.Pt(a.X, a.Y)
	e.ShowCell(cell)
	e.mcp.read = func(e *MapEditor, _ editorToolArgs) (any, error) {
		p := e.CellPoint(cell)
		return map[string]int{"x": p.X, "y": p.Y}, nil
	}
	return nil
}
