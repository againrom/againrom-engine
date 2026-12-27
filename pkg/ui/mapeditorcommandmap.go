package ui

import (
	"againrom/pkg/words"
	"encoding/json"
	"image"
	"maps"
	"slices"
	"strconv"
	"strings"
)

func mapKeys(keys string) []commandArg {
	var args []commandArg
	for _, key := range lineWords(keys) {
		name, optional := strings.CutPrefix(key, "?")
		args = append(args, commandArg{name: name, required: !optional})
	}
	return args
}

func recordPath(r RecordRef) string { return r.Kind.String() + "/" + strconv.Itoa(r.Index) }

// tabPrefix starts the addresses of open map tab.
func tabPrefix(tab int) string { return "tabs/" + strconv.Itoa(tab) + "/" }

// tabOf is the open map at names, as tabPrefix writes it, or nothing.
func tabOf(at string) string {
	tail, ok := strings.CutPrefix(at, "tabs/")
	if !ok {
		return ""
	}
	tab, _, _ := strings.Cut(tail, "/")
	return "tabs/" + tab + "/"
}

// addressAnswer is an answer's value with the records it names as addresses
// and prefix, the open map asked for, before every address of that map; an
// address that names its open map keeps it.
func addressAnswer(value any, prefix string) any {
	full := func(at string) string {
		if strings.HasPrefix(at, "tabs/") {
			return at
		}
		return prefix + at
	}
	switch v := value.(type) {
	case RecordRef:
		return full(recordPath(v))
	case *RecordRef:
		if v != nil {
			return full(recordPath(*v))
		}
	case []RecordRef:
		out := make([]string, len(v))
		for i, r := range v {
			out[i] = full(recordPath(r))
		}
		return out
	case []map[string]any:
		if v == nil {
			return v
		}
		out := make([]map[string]any, len(v))
		for i, row := range v {
			out[i] = addressAnswer(row, prefix).(map[string]any)
		}
		return out
	case map[string]any:
		if v == nil {
			return v
		}
		out := make(map[string]any, len(v))
		for key, item := range v {
			switch at := item.(type) {
			case string:
				if key == "at" {
					item = full(at)
				}
			case []string:
				if key == "targets" {
					list := make([]string, len(at))
					for i, t := range at {
						list[i] = full(t)
					}
					item = list
				}
			default:
				item = addressAnswer(item, prefix)
			}
			out[key] = item
		}
		return out
	}
	return value
}

func isModAddress(path string) bool {
	return path == "mod" || strings.HasPrefix(path, "mod/") && path != "mod/talk" && !strings.HasPrefix(path, "mod/talk/")
}

type mapInput map[string]json.RawMessage

func (m mapInput) raw() json.RawMessage { b, _ := json.Marshal(m); return b }

func (m mapInput) put(key string, value any) mapInput {
	m[key], _ = json.Marshal(value)
	return m
}

func (m mapInput) unpack(key string, names ...string) error {
	var values []int
	if err := json.Unmarshal(m[key], &values); err != nil || len(values) != len(names) {
		return words.Refuse("editor.refusal.key_needs_integers", key, len(names))
	}
	delete(m, key)
	for i, k := range names {
		m.put(k, values[i])
	}
	return nil
}

func pathIndex(key string) (int, error) {
	i, err := strconv.Atoi(key)
	if err != nil || i < 0 || strconv.Itoa(i) != key {
		return 0, words.Refuse("editor.refusal.address_index", key)
	}
	return i, nil
}

func recordKey(path string) (RecordRef, error) {
	kind, key, _ := strings.Cut(path, "/")
	index, err := pathIndex(key)
	if _, ok := recordKinds[RecordKind(kind)]; !ok || err != nil {
		return RecordRef{}, words.Refuse("editor.refusal.address_kind_index", path)
	}
	return RecordRef{Kind: RecordKind(kind), Index: index}, nil
}

// selector checks the rule or the records of a call at path; an address of
// records may name tab, the open map they are on.
func (m mapInput) selector(path string, tab int) error {
	kind := RecordKind(path)
	if path != "records" {
		if _, ok := recordKinds[kind]; !ok {
			return words.Refuse("editor.refusal.address_unknown_kind", path)
		}
	}
	if m["rule"] != nil && m["records"] != nil {
		return words.Refuse("editor.refusal.rule_or_records")
	}
	if m["rule"] != nil && path != "records" {
		var rule mapInput
		if err := json.Unmarshal(m["rule"], &rule); err != nil {
			return err
		}
		if rule["kinds"] != nil {
			return words.Refuse("editor.refusal.kinds_at_records")
		}
		rule.put("kinds", []RecordKind{kind})
		m["rule"] = rule.raw()
	}
	if m["records"] != nil {
		var list []json.RawMessage
		if err := json.Unmarshal(m["records"], &list); err != nil {
			return err
		}
		refs := make([]RecordRef, len(list))
		for i, item := range list {
			var pathKey string
			var err error
			if json.Unmarshal(item, &pathKey) == nil {
				refs[i], err = recordKey(strings.TrimPrefix(pathKey, tabPrefix(tab)))
			} else {
				refs[i], err = decodeArgs[RecordRef](item, mapKeys("kind index"))
			}
			if err != nil {
				return err
			}
			if path != "records" && refs[i].Kind != kind {
				return words.Refuse("editor.refusal.record_must_be_kind", i, kind)
			}
		}
		m.put("records", refs)
	}
	return nil
}

func dialogueTarget(path string, m mapInput) (bool, error) {
	for _, base := range []string{"dialogues/", "mod/talk/"} {
		if key, ok := strings.CutPrefix(path, base); ok {
			name := unescapePath.Replace(key)
			if name == "" || escapeSegment(name) != key || m["name"] != nil {
				return false, words.Refuse("editor.refusal.dialogue_name_in_at")
			}
			m.put("name", name)
			if base == "mod/talk/" {
				m.put("folder", "dialogs")
			}
			return true, nil
		}
	}
	return false, nil
}

func mapCommand(name, help string, args []commandArg) editorCommand {
	return editorCommand{name: name, help: help, args: args, run: func(e *MapEditor, raw json.RawMessage) (editorChange, error) {
		m, err := decodeArgs[mapInput](raw, args)
		if err != nil {
			return editorChange{}, argumentError{err}
		}
		if name == "paint" {
			var whole bool
			if v := m["whole"]; v != nil {
				if err := json.Unmarshal(v, &whole); err != nil {
					return editorChange{}, argumentError{err}
				}
				delete(m, "whole")
			}
			if whole {
				return runMap(m, e.decodeRandomize, e.commandRandomize)
			}
			return runMap(m, e.decodePaint, e.commandPaint)
		}
		var path string
		if err := json.Unmarshal(m["at"], &path); err != nil {
			return editorChange{}, argumentError{err}
		}
		delete(m, "at")
		return e.writeAt(name, path, m)
	}}
}

func runMap[A any](m mapInput, decode func(json.RawMessage) (A, error), apply func(A) (editorChange, error)) (editorChange, error) {
	a, err := decode(m.raw())
	if err != nil {
		return editorChange{}, argumentError{err}
	}
	return apply(a)
}

// addressTakes are the verbs of the addresses under a name that is no record
// kind.
var addressTakes = map[string]string{"zones": "move, remove", "goals": "set", "variables": "set", "layers": "set", "messages": "set",
	"map": "set", "dialogues": "set, remove", "mod": "set, remove"}

func (e *MapEditor) writeAt(verb, path string, m mapInput) (editorChange, error) {
	var zero editorChange
	root, key, indexed := strings.Cut(path, "/")
	takes := addressTakes[root]
	if isModAddress(path) {
		takes = "set"
	}
	if indexed && takes != "" && !slices.Contains(strings.Split(takes, ", "), verb) {
		return zero, argumentError{words.Refuse("editor.refusal.address_takes", path, takes, verb)}
	}
	if verb == "set" && (isModAddress(path) || root == "tabs") {
		m.put("at", path)
		return runMap(m, e.decodeSetAt, e.commandSetAt)
	}
	if verb == "set" || verb == "remove" {
		if talk, err := dialogueTarget(path, m); err != nil {
			return zero, argumentError{err}
		} else if talk {
			if verb == "remove" {
				return runMap(m, e.decodeDeleteDialogue, e.commandDeleteDialogue)
			}
			ch, err := runMap(m, e.decodeWriteDialogue, e.commandWriteDialogue)
			if err == nil {
				if ch.detail == nil {
					ch.detail = map[string]any{}
				}
				ch.detail["at"] = path
			}
			return ch, err
		}
	}
	if verb == "add" {
		switch path {
		case "map":
			return runMap(m, e.decodeNewMap, func(o mapOpening) (editorChange, error) { return e.commandNewMap(o.source, o.discard) })
		case "zones":
			return runMap(m, e.decodeAddDropZone, e.commandAddDropZone)
		case "Stock":
			return runMap(m, e.decodeAddStock, e.commandAddStock)
		case "box":
			return runMap(m, e.decodeAddBoxArea, e.commandAddBoxArea)
		case "globals":
			return runMap(m, e.decodeAddGlobal, e.commandNewGlobal)
		case "Trigger":
			if m["actions"] != nil || m["name"] != nil || m["conditions"] != nil {
				return runMap(m, e.decodeWriteTrigger, e.commandWriteTriggerDialogue)
			}
		}
		if !indexed {
			m.put("kind", path)
			return runMap(m, e.decodeAddRecord, e.commandAdd)
		}
	}
	if verb == "set" {
		switch path {
		case "map":
			return runMap(m, e.decodeResizeMap, e.commandResizeMap)
		case "drop":
			return runMap(m, e.decodeDropCell, e.commandSetDropCell)
		case "groups":
			return runMap(m, e.decodeSetUnitsGroup, e.commandSetUnitsGroup)
		case "texts":
			return runMap(m, e.decodeTextsInside, e.commandSetTextsInside)
		case "script":
			return runMap(m, e.decodeScriptForm, e.commandScriptForm)
		case "map/metadata", "map/pages", "map/package":
			fields, err := modValues(m["fields"])
			if err != nil || len(fields) != 1 {
				return zero, argumentError{words.Refuse("editor.refusal.one_map_field")}
			}
			delete(m, "fields")
			m.put("scope", key)
			m.put("key", fields[0].Key)
			m.put("value", fields[0].Value)
			return runMap(m, e.decodeMapField, e.commandSetMapField)
		}
		if indexed && root == "layers" {
			m.put("layer", key)
			return runMap(m, e.decodeSetLayer, e.commandSetLayer)
		}
	}
	if verb == "move" && path == "variables" {
		return runMap(m, e.decodeMoveVariables, func(struct{}) (editorChange, error) { return e.commandMoveVariables() })
	}
	if indexed {
		index, err := pathIndex(key)
		if err != nil {
			return zero, argumentError{err}
		}
		switch root {
		case "zones":
			m.put("zone", index)
			if verb == "move" {
				return runMap(m, e.decodeMoveDropZone, e.commandMoveDropZone)
			}
			if verb == "remove" {
				return runMap(m, e.decodeDeleteDropZone, e.commandDeleteDropZone)
			}
		case "Trigger":
			if verb == "copy" {
				m.put("index", index)
				return runMap(m, e.decodeCopyTrigger, e.commandCopyTrigger)
			}
			if verb == "set" && m["fields"] == nil {
				m.put("index", index)
				return runMap(m, e.decodeWriteTrigger, e.commandWriteTriggerDialogue)
			}
		case "messages", "Action":
			if verb == "set" && m["parts"] != nil {
				if root == "messages" {
					if m["page"] != nil {
						return zero, argumentError{words.Refuse("editor.refusal.page_in_at")}
					}
					m.put("page", index)
				} else {
					m.put("action", index)
				}
				return runMap(m, e.decodeWriteMessage, e.commandWriteMessage)
			}
		case "variables":
			if verb == "set" {
				m.put("number", index)
				return runMap(m, e.decodeNameVariable, e.commandNameVariable)
			}
		case "goals":
			if verb == "set" {
				var target string
				if err := json.Unmarshal(m["target"], &target); err != nil {
					return zero, argumentError{words.Refuse("editor.refusal.goal_needs_target", path)}
				}
				ref, err := recordKey(strings.TrimPrefix(target, tabPrefix(e.shownMap)))
				if err != nil {
					return zero, argumentError{err}
				}
				delete(m, "target")
				m.put("goal", index)
				m.put("kind", ref.Kind)
				m.put("index", ref.Index)
				return runMap(m, e.decodeSetGoalTarget, e.commandSetGoalTarget)
			}
		}
		if verb == "set" {
			m.put("at", path)
			return runMap(m, e.decodeSetAt, e.commandSetAt)
		}
		if _, ok := recordKinds[RecordKind(root)]; !ok {
			return zero, argumentError{words.Refuse("editor.refusal.unknown_map_address", path)}
		}
		m.put("kind", root)
		m.put("index", index)
		switch verb {
		case "add":
			return runMap(m, e.decodeAddItemRecipe, e.commandAddItemRecipe)
		case "move":
			return runMap(m, e.decodeMoveRecord, e.commandMove)
		case "copy":
			return runMap(m, e.decodeCloneRecord, e.commandClone)
		case "remove":
			return runMap(m, e.decodeDeleteRecord, e.commandDelete)
		}
	}
	if path == "selection" || path == "map" && verb == "move" && m["area"] != nil {
		if err := m.selector("records", e.shownMap); err != nil {
			return zero, argumentError{err}
		}
		if verb == "remove" {
			return runMap(m, e.decodeDeleteRecords, e.commandDeleteRecords)
		}
		if verb != "move" {
			return zero, argumentError{words.Refuse("editor.refusal.selection_verbs")}
		}
		if err := m.unpack("by", "dx", "dy"); err != nil {
			return zero, argumentError{err}
		}
		if m["area"] != nil {
			return runMap(m, e.decodeMoveArea, e.commandMoveArea)
		}
		return runMap(m, e.decodeMoveRecords, e.commandMoveRecords)
	}
	if path == "map" && verb == "copy" {
		path = "records"
	}
	tab := e.shownMap
	if m["from"] != nil {
		if err := json.Unmarshal(m["from"], &tab); err != nil {
			return zero, argumentError{err}
		}
	}
	if err := m.selector(path, tab); err != nil {
		return zero, argumentError{err}
	}
	if m["area"] != nil && path != "records" {
		return zero, argumentError{words.Refuse("editor.refusal.area_at_map")}
	}
	switch verb {
	case "copy":
		if m["from"] != nil {
			return runMap(m, e.decodeCopyBetweenMaps, e.commandCopyBetweenMaps)
		}
		if m["rule"] != nil {
			rule, err := decodeArgs[recordRule](m["rule"], mapKeys("?kinds ?group ?player ?name ?area ?fields"))
			if err != nil {
				return zero, argumentError{err}
			}
			refs, _, err := e.copyRefs(mapsCopy{Rule: &rule})
			if err != nil {
				return zero, argumentError{err}
			}
			delete(m, "rule")
			m.put("records", refs)
		}
		if m["to"] != nil {
			m["map"] = m["to"]
			delete(m, "to")
			return runMap(m, e.decodePasteIntoMap, e.commandPasteIntoMap)
		}
		return runMap(m, e.decodeCopyRecords, e.commandPaste)
	case "move":
		if m["by"] != nil {
			m["move"] = m["by"]
			delete(m, "by")
		}
	case "remove":
		m.put("delete", true)
	}
	return runMap(m, e.decodeApplyToRecords, e.commandApplyToRecords)
}

func (e *MapEditor) findAt(raw json.RawMessage) (any, error) {
	m, err := decodeArgs[mapInput](raw, editorCommandArgs("find"))
	if err != nil {
		return nil, err
	}
	var at string
	if err := json.Unmarshal(m["at"], &at); err != nil {
		return nil, err
	}
	delete(m, "at")
	view, path, err := e.addressView(at)
	if err != nil {
		return nil, err
	}
	if view != nil {
		e = view
	}
	v, err := e.findIn(path, m)
	if err != nil {
		return nil, err
	}
	return addressAnswer(v, tabOf(at)), nil
}

func (e *MapEditor) findIn(path string, m mapInput) (any, error) {
	switch path {
	case "map":
		if m["text"] != nil || len(m) == 0 {
			return e.readSearch(m.raw())
		}
		path = "records"
	case "goals":
		return e.readGoals(m.raw())
	case "zones":
		if len(m) != 0 || e.doc == nil {
			return nil, words.Refuse("editor.refusal.zones_no_filters")
		}
		rows := []map[string]any{}
		for i, p := range pointPairs(e.doc.Drops) {
			rows = append(rows, map[string]any{"at": path + "/" + strconv.Itoa(i), "cell": p})
		}
		return rows, nil
	case "dialogues", "mod/talk":
		if path == "mod/talk" {
			m.put("folder", "dialogs")
		}
		v, err := e.readDialogues(m.raw())
		if err == nil {
			for _, row := range v.(map[string]any)["dialogues"].([]map[string]any) {
				row["at"] = path + "/" + escapeSegment(row["name"].(string))
			}
		}
		return v, err
	}
	if m["rule"] == nil {
		m.put("rule", mapInput{})
	}
	if err := m.selector(path, e.shownMap); err != nil {
		return nil, err
	}
	if area := m["area"]; area != nil {
		var rule mapInput
		if err := json.Unmarshal(m["rule"], &rule); err != nil {
			return nil, err
		}
		if rule["area"] != nil {
			return nil, words.Refuse("editor.refusal.area_twice")
		}
		rule["area"] = area
		m["rule"] = rule.raw()
		delete(m, "area")
	}
	v, err := e.readSelectRecords(m.raw())
	if err != nil {
		return nil, err
	}
	for _, row := range v.(map[string]any)["records"].([]map[string]any) {
		row["at"] = recordPath(RecordRef{Kind: row["kind"].(RecordKind), Index: row["index"].(int)})
	}
	return v, nil
}

// verbForms are the verbs an address admits and the arguments each takes
// there, in mapKeys' form; allVerbArgs is every argument of the verb.
type verbForms map[string]string

const allVerbArgs = "*"

const (
	newMapKeys     = "width height ?altitude ?multiplayer ?discard"
	resizeKeys     = "width height ?anchor ?crop ?dry"
	triggerKeys    = "name ?once ?conditions actions"
	relationsKeys  = "?unit ?structure"
	boxKeys        = "area ?trigger"
	textsKeys      = "on ?extend"
	groupKeys      = "units group"
	selectorKeys   = "?rule ?records"
	copyKeys       = selectorKeys + " ?area ?x ?y ?from ?to ?offset ?triggers ?dry"
	moveRecordKeys = selectorKeys + " by ?dry"
)

// mapTargets are the addresses of a map that are no record; one ending in a
// slash takes an index or a name.
func mapTargets() []string {
	return []string{"map", "map/metadata", "map/pages", "map/package", "records", "drop", "zones", "zones/", "groups", "Stock", "box",
		"Trigger", "goals", "goals/", "variables", "variables/", "globals", "messages", "messages/", "dialogues", "dialogues/", "mod/talk", "mod/talk/",
		"layers", "layers/", "texts", "script", "brushes", "heights"}
}

func isMapTarget(path string) bool {
	return slices.ContainsFunc(mapTargets(), func(t string) bool {
		return t == path || strings.HasSuffix(t, "/") && strings.HasPrefix(path, t)
	})
}

// indexedRow is the i-th row of a list read, i the last segment of path.
func indexedRow[T any](path string, rows []T) (T, error) {
	var zero T
	_, key, _ := strings.Cut(path, "/")
	i, err := pathIndex(key)
	if err != nil {
		return zero, err
	}
	if i >= len(rows) {
		return zero, words.Refuse("editor.refusal.address_past_end", path, len(rows))
	}
	return rows[i], nil
}

func (e *MapEditor) layerRows() []map[string]any {
	rows := []map[string]any{}
	for _, key := range layerSwitchKeys() {
		if on, closed, ok := e.ToolbarState(key); ok {
			rows = append(rows, map[string]any{"at": "layers/" + key, "on": on, "enabled": !closed})
		}
	}
	return rows
}

func (e *MapEditor) variableRows() []map[string]any {
	rows := []map[string]any{}
	for _, v := range e.scriptVariables() {
		rows = append(rows, map[string]any{"at": "variables/" + strconv.FormatUint(uint64(v.register), 10), "number": v.register, "name": e.mcpDisplay(v.label)})
	}
	return rows
}

func (e *MapEditor) groupRows() []map[string]any {
	rows := []map[string]any{}
	for _, g := range e.groups() {
		units := make([]int, len(g.members))
		for i, n := range g.members {
			units[i] = e.doc.Records[n].Index
		}
		rows = append(rows, map[string]any{"player": g.player, "group": g.group, "units": units})
	}
	return rows
}

// readMapTarget reads an address of mapTargets into out and gives the verbs
// it admits.
func (e *MapEditor) readMapTarget(path string, q addressRead, out map[string]any) (verbForms, error) {
	if q.Controls || q.Filter != nil || q.Values != nil || q.Preview != nil || q.Area != nil && path != "heights" || (q.X != nil || q.Y != nil) && path != "map" {
		return nil, words.Refuse("editor.refusal.read_options", path)
	}
	m := mapInput{}
	root, key, _ := strings.Cut(path, "/")
	if e.doc == nil && root != "mod" {
		return nil, words.Refuse("editor.refusal.no_map_open")
	}
	var v any
	var err error
	form := verbForms{}
	switch path {
	case "map":
		a := editorToolArgs{Verbose: q.Verbose}
		if (q.X == nil) != (q.Y == nil) {
			return nil, words.Refuse("editor.refusal.cell_x_y")
		}
		if q.X != nil {
			a.X, a.Y = *q.X, *q.Y
		}
		if v, err = e.mcpMap(a); err != nil {
			return nil, err
		}
		if q.X == nil {
			delete(v.(map[string]any), "cell")
		}
		if q.X == nil || q.Verbose {
			out["targets"] = mapTargets()
		}
		form = verbForms{"find": "text", "add": newMapKeys, "set": resizeKeys, "copy": copyKeys, "move": "area by ?records", "paint": allVerbArgs}
	case "heights":
		if err := m.put("area", q.Area).unpack("area", "x0", "y0", "x1", "y1"); err != nil {
			return nil, err
		}
		v, err = e.readHeights(m.raw())
		form["paint"] = allVerbArgs
	case "brushes":
		v, err = e.readBrushes(m.raw())
		form["paint"] = allVerbArgs
	case "records":
		v, err = e.readAddSteps(m.raw())
		form = verbForms{"find": "?rule ?area", "set": selectorKeys + " fields ?dry", "move": moveRecordKeys, "remove": selectorKeys + " ?dry", "copy": copyKeys}
	case "Trigger":
		v, err = e.readTriggerItems(m.put("verbose", q.Verbose).raw())
		if _, ok := Seam[InspectionTriggerWizard](e.doc.Edits); ok {
			form["add"] = triggerKeys
		}
	case "map/metadata", "map/pages", "map/package":
		out["fields"], err = e.readMapFields(m.put("scope", key).raw())
		form["set"] = "fields"
	case "drop":
		out["cells"] = pointPairs(e.doc.Drops)
		if _, zones := e.dropZones(); !zones {
			form["set"] = "x y"
		}
	case "zones":
		out["zones"], err = e.findAt(m.put("at", path).raw())
		if _, ok := e.dropZones(); ok {
			form["add"] = "x y"
		}
	case "goals":
		out["goals"], err = e.readGoals(m.raw())
	case "dialogues", "mod/talk":
		v, err = e.findAt(m.put("at", path).raw())
		out["create"] = "set nodes at " + path + "/NAME, NAME of a-z, 0-9 and _"
	case "messages":
		out["messages"], err = e.readMessages(m.raw())
	case "layers":
		out["layers"] = e.layerRows()
	case "variables":
		out["variables"] = e.variableRows()
		form["move"] = ""
	case "groups":
		out["groups"] = e.groupRows()
		form["set"] = groupKeys
	case "globals":
		out["globals"] = e.globalChoices()
		form["add"] = ""
	case "Stock":
		form["add"] = relationsKeys
	case "box":
		form["add"] = boxKeys
	case "texts":
		out["on"] = e.textsInsideOn()
		if _, ok := e.textsInsideHost(); ok {
			form["set"] = textsKeys
		}
	case "script":
		out["extended"] = e.doc.Script != nil && e.doc.Script.Extended
		if _, ok := Seam[InspectionScriptForm](e.doc.Edits); ok {
			form["set"] = "?extend"
		}
	default:
		switch root {
		case "zones":
			var p image.Point
			if p, err = indexedRow(path, e.doc.Drops); err != nil {
				return nil, err
			}
			out["cell"] = []int{p.X, p.Y}
			if _, ok := e.dropZones(); ok {
				form = verbForms{"move": "x y", "remove": ""}
			}
		case "goals":
			rows, err := e.readGoals(m.raw())
			if err != nil {
				return nil, err
			}
			row, err := indexedRow(path, rows.([]map[string]any))
			if err != nil {
				return nil, err
			}
			v = maps.Clone(row)
			delete(v.(map[string]any), "at")
			if row["pick"] != RecordKind("") {
				form["set"] = "target"
			}
		case "layers", "variables":
			rows := e.layerRows()
			form["set"] = "on"
			if root == "variables" {
				rows = e.variableRows()
				form["set"] = "?to ?name"
			}
			i := slices.IndexFunc(rows, func(row map[string]any) bool { return row["at"] == path })
			if i < 0 {
				return nil, words.Refuse("editor.refusal.address_read_list", path, root)
			}
			v = maps.Clone(rows[i])
			delete(v.(map[string]any), "at")
		case "messages":
			i, err := pathIndex(key)
			if err != nil {
				return nil, err
			}
			if v, err = e.readMessages(m.put("page", i).raw()); err != nil {
				return nil, err
			}
			form["set"] = "parts"
		default:
			ok, err := dialogueTarget(path, m)
			if !ok || err != nil {
				return nil, words.Refuse("editor.refusal.dialogue_address", path)
			}
			if v, err = e.readDialogue(m.raw()); err != nil {
				return nil, err
			}
			form = verbForms{"set": "nodes", "remove": ""}
		}
	}
	if err != nil {
		return nil, err
	}
	if rows, ok := v.(map[string]any); ok {
		maps.Copy(out, rows)
	}
	return form, nil
}

// setKeys is keys as a verb's arguments: one alone is required.
func setKeys(keys []string) string {
	if len(keys) < 2 {
		return strings.Join(keys, "")
	}
	return "?" + strings.Join(keys, " ?")
}

func pointPairs(points []image.Point) [][]int {
	out := [][]int{}
	for _, p := range points {
		out = append(out, []int{p.X, p.Y})
	}
	return out
}

// schemas are the argument schemas of form's verbs, read's own beside them.
func (form verbForms) schemas(read []string) map[string]any {
	out := map[string]any{}
	for verb, keys := range form {
		args := editorCommandArgs(verb)
		if keys != allVerbArgs {
			takes := mapKeys("at " + keys)
			args = slices.DeleteFunc(args, func(a commandArg) bool { return !commandTakes(takes, a.name) })
			for i, a := range args {
				args[i].required = slices.ContainsFunc(takes, func(t commandArg) bool { return t.name == a.name && t.required })
			}
		}
		out[verb] = commandSchema(args)
	}
	args := slices.DeleteFunc(editorCommandArgs("read"), func(a commandArg) bool { return !slices.Contains(read, a.name) })
	out["read"] = commandSchema(args)
	return out
}

// verbs are read and form's verbs in the order the manual lists them.
func (form verbForms) verbs() []string {
	out := []string{"read"}
	for _, verb := range []string{"find", "set", "add", "copy", "move", "remove", "paint"} {
		if _, ok := form[verb]; ok {
			out = append(out, verb)
		}
	}
	return out
}
