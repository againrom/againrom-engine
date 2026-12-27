package ui

import (
	"againrom/pkg/words"
	"encoding/json"
	"fmt"
	"image"
	"math"
)

// The typed readers an agent needs beside the command table: a record by
// reference, the records in a cell range, the new records' kinds and steps,
// the brushes, the map report, the trigger wizard's items and the map's
// property fields. Each reads through the reader the window itself uses, and
// text in the font's encoding is given as UTF-8.

func editorReaders() []editorReader {
	return []editorReader{
		{name: "record", help: "Read one record by kind and index: its map record and every field with its key, value, choices and whether it is read-only; a field of more than 32 choices lists them only with verbose",
			args: []commandArg{req("kind", textArg("Record kind")), req("index", intArg("Record index")),
				opt("verbose", boolArg("List every field's choices; default false, a field of more than 32 choices is named under choices_omitted"))}, read: (*MapEditor).readRecord},
		{name: "records", help: "List the records whose footprint meets the cell range x0,y0..x1,y1, both corners included",
			args: []commandArg{req("x0", intArg("Left cell")), req("y0", intArg("Top cell")), req("x1", intArg("Right cell")), req("y1", intArg("Bottom cell"))}, read: (*MapEditor).readRecords},
		{name: "select_records", help: fmt.Sprintf("The records of the open map a rule selects, in the map's record order, as record and records read them; it changes nothing. The answer is count and records (at most %d listed): each record's kind and index and the values of the terms the rule names (player, group, label and name, cell, fields). apply_to_records takes the same rule", selectRecordsShown),
			args: []commandArg{req("rule", recordRuleArg())}, read: (*MapEditor).readSelectRecords},
		{name: "heights", help: fmt.Sprintf("The stored height of every cell of the range x0,y0..x1,y1, both corners included, at most %d cells: rows top to bottom, each left to right, the range, the lowest and highest height, and label_zero, the height the Layers menu's numbers show as 0", heightsMost),
			args: []commandArg{req("x0", intArg("Left cell")), req("y0", intArg("Top cell")), req("x1", intArg("Right cell")), req("y1", intArg("Bottom cell"))}, read: (*MapEditor).readHeights},
		{name: "add_steps", help: "Without kind, the kinds add_record adds; with kind, its steps in order with the host's choices and defaults, given the values so far",
			args: []commandArg{opt("kind", textArg("Record kind")), opt("x", intArg("Cell x")), opt("y", intArg("Cell y")),
				opt("values", map[string]any{"type": "object", "description": "Values so far, as add_record takes them", "additionalProperties": map[string]any{"type": []string{"integer", "string", "array"}}})},
			read: (*MapEditor).readAddSteps},
		{name: "brushes", help: "The paint planes, terrain classes with names and variant counts, object codes with names, and the largest radius", read: (*MapEditor).readBrushes},
		{name: "check", help: "The map report: every error and warning the map's check finds, with its record and cell", read: (*MapEditor).readCheck},
		{name: "trigger_items", help: "The trigger wizard's ready conditions and actions: item key, label, parameters with their kinds, defaults and, for a unit or group, the choices write_trigger takes (a unit also any hero of the band), and the comparison; without verbose the map's unit and group choices are listed once, under units and groups",
			args: []commandArg{opt("verbose", boolArg("List the choices at every unit and group parameter, each hero of the band included; default false"))}, read: (*MapEditor).readTriggerItems},
		{name: "try_trigger", help: "Run one trigger of the open map in memory, started as test play starts it; nothing is written. Gives its conditions' values, whether it fires, and what each action changed or why nothing",
			args: []commandArg{req("index", intArg("Trigger index")), opt("ticks", intArg(fmt.Sprintf("Ticks to run, 1..%d; default 1", MaxTrialTicks))),
				opt("hold", boolArg("Run the actions as if every condition held"))}, read: (*MapEditor).readTryTrigger},
		{name: "map_fields", help: "The map property fields of a group, as the Metadata (M) and Pages (X) prompts and the mod package window (W) show them",
			args: []commandArg{req("scope", textArg("Field group", "metadata", "pages", "package"))}, read: (*MapEditor).readMapFields},
		{name: "read", help: "Discover mod pages at mod, a page at mod/items, a row at mod/items/thing.sun or a record at Unit/0. Escape ~ and / as ~0 and ~1. Prefix tabs/N/ to read another map.",
			args: []commandArg{req("at", textArg("Address")), opt("verbose", boolArg("Include all choices, controls and verb schemas")), opt("controls", boolArg("Show the window fields and buttons")), opt("filter", textArg("Set the Files filter")),
				opt("values", map[string]any{"type": "object", "description": "Proposed row fields or Add step values"}), opt("new", boolArg("Describe Add for a record kind")), opt("x", intArg("Add cell x")), opt("y", intArg("Add cell y"))}, read: (*MapEditor).readAt},
		{name: "mod_missions", help: "The open mod's missions and campaign graph as data: missions are its rows in the order of the mod's missions file, each with key, map, kind (campaign, guest, replace, draft), number, after, successor (-1 none; absent keeps the install's), title, landing (0 guest companion, 1 party, 2 main party), guest, chapter, gold, party, adjust (each character a fresh start changes: character or hero, the numbers it sets or adds, wear, pack), passage (map, brief, none), briefing-screen (none, scroll) and map_point (object, record, or point with rect); graph is what the Graph page draws: nodes by index (node, kind, number, title, key, place, guest_after, column, row, marks, side, empty, destination, selected, pick, region), edges and routes (from, to, marked, heroes), and whether the mod's campaign was refused, unbuilt or unread; asks is a question W waits on",
			read: (*MapEditor).readModMissions},
		{name: "diff_mods", help: "The differences of two mod folders of the computer as data, b against a; it changes nothing and needs a mod open in W, whose pages read both. missions: keys added, removed and changed (kind, map, number, after, successor); links: the graph links \"KEY after N\" and \"KEY successor N\" added and removed; pages: per page of rows (as read names its rows) the row keys added and removed and the changed rows, each with its fields' values in a and b; files: paths added, removed and changed; texts: per language the strings keys added, removed and changed",
			args: []commandArg{req("a", textArg("A mod folder")), req("b", textArg("Another mod folder"))}, read: (*MapEditor).readDiffMods},
		{name: "goals", help: "The script's goals as the Goals (G) report lists them: goal index, arm, text, the record kind a target takes (pick), the script record and the target's cell", read: (*MapEditor).readGoals},
		{name: "messages", help: "Without page, the map's message pages and their text; with page, its parts in order (source, number, body, speaker) and the speakers a part takes",
			args: []commandArg{opt("page", intArg("Message page"))}, read: (*MapEditor).readMessages},
		{name: "unit_settings", help: "The unit settings window's preview: every field of a unit as it would read with the given number fields set; nothing is written",
			args: []commandArg{req("index", intArg("Unit index")), opt("fields", fieldsArg())}, read: (*MapEditor).readUnitSettings},
		{name: "dialogues", help: "The dialogue files of the open map's mod: each name, its node count and started_by, the triggers that start it, each with its index and its actions that start it; in folder dialogs, started_by the tavern rows naming it",
			args: []commandArg{dialogueFolderArg()}, read: (*MapEditor).readDialogues},
		{name: "read_dialogue", help: "One dialogue as write_dialogue takes it: nodes with id, name, text by language and hero variant (ru, ru_woman, ru_mage ...), speaker, next and voice; replies with text, next, once, mark, unavailable, when (condition pairs) and do (action numbers); and started_by",
			args: []commandArg{req("name", textArg("Dialogue name")), dialogueFolderArg()}, read: (*MapEditor).readDialogue},
		{name: "search", help: "The search field's (Ctrl+F) hits for text, as its list shows them: each hit's category, its row's label, and the record (kind and index) or the unit group (player, group, unit count) choosing the hit selects; text is matched within the names and texts the Objects tree lists, letter case aside",
			args: []commandArg{req("text", textArg("Search text"))}, read: (*MapEditor).readSearch},
	}
}

// globalChoices are the globals of the open map's mod as write_trigger
// names them: number and name.
func (e *MapEditor) globalChoices() []map[string]any {
	out := []map[string]any{}
	if e.doc == nil || e.doc.Script == nil {
		return out
	}
	for _, t := range e.doc.Script.Targets[ScriptGlobalParameter] {
		if t.NewChoice == 0 {
			out = append(out, map[string]any{"value": t.Value, "name": e.mcpDisplay(t.Name)})
		}
	}
	return out
}

func (e *MapEditor) readGoals(raw json.RawMessage) (any, error) {
	if _, err := decodeArgs[struct{}](raw, nil); err != nil {
		return nil, err
	}
	s, ok := e.script()
	if !ok {
		return nil, words.Refuse("editor.refusal.map_has_no_script")
	}
	out := []map[string]any{}
	for i, g := range s.Goals() {
		row := map[string]any{"goal": i, "arm": g.Arm, "text": e.mcpDisplay(e.goalText(g)), "pick": g.Pick}
		if g.Kind != "" {
			row["record"] = RecordRef{Kind: g.Kind, Index: g.Index}
		}
		if g.HasCell {
			row["cell"] = []int{g.Cell.X, g.Cell.Y}
		}
		out = append(out, row)
	}
	return out, nil
}

func (e *MapEditor) readMessages(raw json.RawMessage) (any, error) {
	a, err := decodeArgs[struct{ Page *int64 }](raw, editorCommandArgs("messages"))
	if err != nil {
		return nil, err
	}
	if !e.editable() || e.doc.Script == nil {
		return nil, words.Refuse("editor.refusal.map_has_no_message_pages")
	}
	host, ok := Seam[InspectionMessages](e.doc.Edits)
	if !ok {
		return nil, words.Refuse("editor.refusal.map_has_no_message_pages")
	}
	if a.Page == nil {
		out := []map[string]any{}
		for _, t := range e.doc.Script.Targets[ScriptMessageParameter] {
			if t.NewChoice == 0 {
				out = append(out, map[string]any{"page": t.Value, "text": e.mcpDisplay(t.Text)})
			}
		}
		return out, nil
	}
	var parts []InspectionMessagePart
	if *a.Page > 0 && *a.Page < int64(NewMessagePage) {
		parts = messageTags(host.MessageParts(uint32(*a.Page)))
	}
	if len(parts) == 0 {
		return nil, words.Refuse("editor.refusal.map_has_no_message_page", *a.Page)
	}
	rows := []map[string]any{}
	var speakers []InspectionChoice
	for _, p := range parts {
		rows = append(rows, map[string]any{"source": p.Source, "number": p.Number, "body": p.Body, "speaker": p.Speaker})
		if f := host.MessageFields(uint32(*a.Page), p.Source); speakers == nil && len(f) == 2 {
			speakers = e.plainChoices(f[1].Choices)
		}
	}
	return map[string]any{"page": *a.Page, "parts": rows, "speakers": speakers}, nil
}

func (e *MapEditor) readUnitSettings(raw json.RawMessage) (any, error) {
	a, err := decodeArgs[struct {
		Index  int
		Fields []fieldArgs
	}](raw, editorCommandArgs("unit_settings"))
	if err != nil {
		return nil, err
	}
	if !e.editable() {
		return nil, words.Refuse("editor.refusal.no_editable_map_open")
	}
	host, ok := Seam[InspectionUnitSettings](e.doc.Edits)
	if !ok {
		return nil, words.Refuse("editor.refusal.map_has_no_unit")
	}
	if _, err := e.recordOf(KindUnit, a.Index); err != nil {
		return nil, err
	}
	o, err := e.objectValues(KindUnit, a.Index, a.Fields)
	if err != nil {
		return nil, err
	}
	for i := range o.Values {
		if o.Values[i].Text {
			return nil, words.Refuse("editor.refusal.unit_settings_previews_number")
		}
		o.Values[i].Step = 1
	}
	_, fields, _, err := host.UnitSettings(a.Index, o.Values)
	if err != nil {
		return nil, err
	}
	states, _ := e.fieldStates(fields, true)
	return map[string]any{"unit": a.Index, "fields": states}, nil
}

// plainRecord is r with its text as UTF-8 and without its picture.
func (e *MapEditor) plainRecord(r InspectionRecord) InspectionRecord {
	r.Preview = nil
	r.Label = e.mcpDisplay(r.Label)
	r.Name = e.mcpDisplay(r.Name)
	r.Hover = e.mcpDisplay(r.Hover)
	r.Definition = e.mcpDisplay(r.Definition)
	r.Warning = e.mcpDisplay(r.Warning)
	r.Details = e.mcpLines(r.Details)
	r.Lines = append([]InspectionLine(nil), r.Lines...)
	for i := range r.Lines {
		r.Lines[i].Text = e.mcpDisplay(r.Lines[i].Text)
	}
	return r
}

func (e *MapEditor) plainChoices(choices []InspectionChoice) []InspectionChoice {
	out := append([]InspectionChoice(nil), choices...)
	for j := range out {
		out[j].Label = e.mcpDisplay(out[j].Label)
	}
	return out
}

// recordChoicesShown is the most choices a field lists in a record read
// without verbose.
const recordChoicesShown = 32

func (e *MapEditor) readRecord(raw json.RawMessage) (any, error) {
	a, err := decodeArgs[struct {
		Kind    RecordKind
		Index   int
		Verbose bool
	}](raw, editorCommandArgs("record"))
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	_, err = e.recordForm(RecordRef{Kind: a.Kind, Index: a.Index}, a.Verbose || !ownResult("record"), out)
	return out, err
}

func (e *MapEditor) recordForm(ref RecordRef, verbose bool, out map[string]any) (InspectionRecord, error) {
	r, err := e.recordOf(ref.Kind, ref.Index)
	if err != nil {
		return r, err
	}
	states, omitted := e.fieldStates(e.recordReadFields(r), verbose)
	for i := range states {
		f := &states[i]
		f.Writable = f.Writable && f.Kind != "action" && !e.catalog
	}
	out["record"], out["fields"] = e.plainRecord(r), states
	if len(omitted) > 0 {
		out["choices_omitted"] = omitted
	}
	return r, nil
}

// heightsMost is the most cells one heights read gives.
const heightsMost = 4096

// readHeights is the stored height of every cell of a range, as the map's
// bytes hold it, row by row.
func (e *MapEditor) readHeights(raw json.RawMessage) (any, error) {
	a, err := decodeArgs[struct{ X0, Y0, X1, Y1 int }](raw, editorCommandArgs("heights"))
	if err != nil {
		return nil, err
	}
	if e.doc == nil {
		return nil, words.Refuse("editor.refusal.no_map_open")
	}
	if a.X1 < a.X0 || a.Y1 < a.Y0 {
		return nil, words.Refuse("editor.refusal.range_needs_x_x")
	}
	if _, err := e.cellOn(a.X0, a.Y0); err != nil {
		return nil, err
	}
	if _, err := e.cellOn(a.X1, a.Y1); err != nil {
		return nil, err
	}
	if n := (a.X1 - a.X0 + 1) * (a.Y1 - a.Y0 + 1); n > heightsMost {
		return nil, words.Refuse("editor.refusal.range_holds_cells_heights", n, heightsMost)
	}
	alt := storedMap(e.doc).Altitudes
	rows := make([][]int, 0, a.Y1-a.Y0+1)
	low, high := math.MaxInt, math.MinInt
	for y := a.Y0; y <= a.Y1; y++ {
		row := make([]int, 0, a.X1-a.X0+1)
		for x := a.X0; x <= a.X1; x++ {
			h := 0
			if i := y*e.doc.Width + x; i < len(alt) {
				h = int(alt[i])
			}
			row = append(row, h)
			low, high = min(low, h), max(high, h)
		}
		rows = append(rows, row)
	}
	return map[string]any{"range": []int{a.X0, a.Y0, a.X1, a.Y1}, "rows": rows, "min": low, "max": high, "label_zero": e.heightZero()}, nil
}

func (e *MapEditor) readRecords(raw json.RawMessage) (any, error) {
	a, err := decodeArgs[struct{ X0, Y0, X1, Y1 int }](raw, editorCommandArgs("records"))
	if err != nil {
		return nil, err
	}
	if e.doc == nil {
		return nil, words.Refuse("editor.refusal.no_map_open")
	}
	box := image.Rect(a.X0, a.Y0, a.X1+1, a.Y1+1)
	if a.X1 < a.X0 || a.Y1 < a.Y0 {
		return nil, words.Refuse("editor.refusal.range_needs_x_x")
	}
	out := []InspectionRecord{}
	for _, r := range e.doc.Records {
		if recordMeets(r, box) {
			out = append(out, e.plainRecord(r))
		}
	}
	return out, nil
}

// recordMeets reports a record whose footprint meets box, as records reads
// a cell range.
func recordMeets(r InspectionRecord, box image.Rectangle) bool {
	return r.Spatial && r.footprint().Overlaps(box)
}

// recordReadFields are the fields record reads of r: the host's fields on
// an editable map and, for a record scripts name, its script id.
func (e *MapEditor) recordReadFields(r InspectionRecord) []InspectionField {
	var fields []InspectionField
	if e.editable() {
		fields = e.doc.Edits.Fields(r.Kind, r.Index)
	}
	if r.Kind.Addressed() {
		fields = append(fields, InspectionField{Key: "script_id", Label: "Script ID", Value: int64(r.ScriptID), ReadOnly: true})
	}
	return fields
}

type addStepRead struct {
	Key      string             `json:"key"`
	Label    string             `json:"label"`
	Control  string             `json:"control"`
	Optional bool               `json:"optional"`
	Asked    bool               `json:"asked"`
	Choices  []InspectionChoice `json:"choices"`
	Default  any                `json:"default,omitempty"`
	Refused  string             `json:"refused,omitempty"`
}

var addControlNames = map[addControl]string{addChoice: "choice", addNumber: "number", addName: "text", addCell: "cell", addMany: "many"}

func (e *MapEditor) readAddSteps(raw json.RawMessage) (any, error) {
	a, err := decodeArgs[struct {
		Kind   RecordKind
		X, Y   *int
		Values map[string]json.RawMessage
	}](raw, editorCommandArgs("add_steps"))
	if err != nil {
		return nil, err
	}
	if a.Kind == "" {
		kinds := []map[string]string{}
		for _, k := range addCommandKinds() {
			if !e.offersKind(k) {
				continue
			}
			row, _ := addKindOf(k)
			kinds = append(kinds, map[string]string{"kind": k.String(), "label": e.mcpDisplay(e.word(row.Word))})
		}
		return map[string]any{"kinds": kinds}, nil
	}
	if a.Kind == KindMessage {
		return map[string]any{"kind": a.Kind, "steps": []addStepRead{}, "parts": "a Message has no steps: add_record takes its parts, as write_message does"}, nil
	}
	var steps []addStepRead
	at := map[string]int{}
	_, err = e.newRecordOf(a.Kind, a.X, a.Y, a.Values, func(st addStep, offer InspectionNewStep, skipped bool, refused error) {
		s := addStepRead{Key: st.Key, Label: e.mcpDisplay(e.word(st.Word)), Control: addControlNames[st.Control], Optional: st.Optional, Asked: !skipped, Choices: e.plainChoices(offer.Choices)}
		switch st.Control {
		case addName:
			s.Default = offer.Text
		case addChoice, addNumber:
			s.Default = offer.Value
		}
		if refused != nil {
			s.Refused = e.mcpDisplay(e.refusalText(refused))
		}
		if i, ok := at[st.Key]; ok {
			if s.Refused == "" {
				s.Refused = steps[i].Refused
			}
			steps[i] = s
			return
		}
		at[st.Key] = len(steps)
		steps = append(steps, s)
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"kind": a.Kind, "steps": steps}, nil
}

func (e *MapEditor) readBrushes(raw json.RawMessage) (any, error) {
	if _, err := decodeArgs[struct{}](raw, nil); err != nil {
		return nil, err
	}
	host := e.brushHost()
	if host == nil {
		return nil, words.Refuse("editor.refusal.map_has_no_brushes")
	}
	fill, _ := Seam[InspectionBrushFill](e.doc.Edits)
	terrains := []map[string]any{}
	for _, t := range host.BrushTerrains() {
		variants := 1
		if fill != nil {
			variants = fill.BrushVariants(t.Class)
		}
		terrains = append(terrains, map[string]any{"class": t.Class, "name": e.mcpDisplay(t.Name), "variants": variants})
	}
	objects := []map[string]any{}
	for _, o := range host.BrushObjects() {
		objects = append(objects, map[string]any{"code": o.Code, "name": e.mcpDisplay(o.Name)})
	}
	return map[string]any{"planes": []string{"terrain", "height", "objects", "passability"}, "terrains": terrains, "objects": objects,
		"max_radius": host.BrushMaxRadius(), "max_height_change": brushMaxStrength}, nil
}

func (e *MapEditor) readCheck(raw json.RawMessage) (any, error) {
	if _, err := decodeArgs[struct{}](raw, nil); err != nil {
		return nil, err
	}
	c, ok := e.checker()
	if !ok {
		return nil, words.Refuse("editor.refusal.map_has_no_check")
	}
	out := []map[string]any{}
	for _, f := range c.Report() {
		out = append(out, e.findingRow(f))
	}
	return out, nil
}

// findingRow is one finding of the map's check as check and an edit's
// warnings list it.
func (e *MapEditor) findingRow(f InspectionFinding) map[string]any {
	row := map[string]any{"error": f.Error, "rule": f.Rule, "text": e.mcpDisplay(f.Text)}
	if f.Kind != "" {
		row["record"] = RecordRef{Kind: f.Kind, Index: f.Index}
	}
	if f.HasCell {
		row["cell"] = []int{f.Cell.X, f.Cell.Y}
	}
	return row
}

var wizParamNames = map[wizParamKind]string{wpUnit: "unit", wpPlayer: "player", wpGroup: "group", wpNumber: "number", wpCell: "cell", wpBox: "area", wpMessage: "message", wpCommand: "command", wpRelation: "relation", wpVariable: "variable", wpItem: "item", wpStructure: "structure", wpSpell: "spell", wpProperty: "property", wpSource: "source", wpDialogue: "dialogue", wpGlobal: "global", wpDoll: "doll", wpHeroClass: "heroclass", wpRegister: "register", wpEntry: "entry"}

func (e *MapEditor) readTriggerItems(raw json.RawMessage) (any, error) {
	a, err := decodeArgs[struct{ Verbose bool }](raw, editorCommandArgs("trigger_items"))
	if err != nil {
		return nil, err
	}
	if e.doc == nil {
		return nil, words.Refuse("editor.refusal.no_map_open")
	}
	verbose := a.Verbose || !ownResult("trigger_items")
	choices := func(p wizParam) []InspectionChoice {
		out := []InspectionChoice{}
		for _, c := range e.plainChoices(e.wizardTargets(p)) {
			if verbose || p.kind != wpUnit || c.Value < 10001 {
				out = append(out, c)
			}
		}
		return out
	}
	list := func(condition bool) []map[string]any {
		out := []map[string]any{}
		for i, it := range e.wizItems(condition) {
			defaults := e.wizardDefaults(condition, i)
			params := []map[string]any{}
			for k, p := range it.params {
				param := map[string]any{"kind": wizParamNames[p.kind], "label": e.mcpDisplay(e.word(p.labelWord)), "default": defaults[k+1]}
				switch {
				case (p.kind == wpUnit || p.kind == wpGroup) && verbose:
					param["choices"] = choices(p)
				case p.kind == wpUnit:
					param["choices"] = "units"
				case p.kind == wpGroup:
					param["choices"] = "groups"
				}
				if p.kind == wpUnit {
					param["hero_band"] = "10001..11000"
				}
				switch p.kind {
				case wpCommand:
					var orders []InspectionChoice
					for _, c := range e.itemCommands(it) {
						orders = append(orders, InspectionChoice{Value: int64(c), Label: e.mcpDisplay(e.commandName(c))})
					}
					param["choices"] = orders
				case wpGlobal:
					param["choices"] = e.globalChoices()
				case wpHeroClass:
					param["choices"] = e.plainChoices(e.heroClassChoices())
				case wpDialogue:
					param["takes"] = "a dialogue file's name, as text; dialogues lists the mod's"
				}
				params = append(params, param)
			}
			row := map[string]any{"item": wizItemKey(it), "label": e.mcpDisplay(e.word(it.labelWord)), "params": params}
			if condition && it.chooseCmp {
				row["comparison"] = "chosen, 0..5"
			} else if condition {
				row["comparison"] = it.cmp
			}
			if it.onePerTrigger {
				row["one_per_trigger"] = true
			}
			out = append(out, row)
		}
		return out
	}
	out := map[string]any{"conditions": list(true), "actions": list(false)}
	if !verbose {
		out["units"], out["groups"] = choices(pUnit), choices(pGroup)
	}
	return out, nil
}

func (e *MapEditor) readMapFields(raw json.RawMessage) (any, error) {
	a, err := decodeArgs[struct{ Scope string }](raw, editorCommandArgs("map_fields"))
	if err != nil {
		return nil, err
	}
	if a.Scope != "metadata" && a.Scope != "pages" && a.Scope != "package" {
		return nil, words.Refuse("editor.refusal.scope_must_metadata_pages")
	}
	host, ok := e.workspace()
	if !ok {
		return nil, words.Refuse("editor.refusal.map_has_no_property")
	}
	states, _ := e.fieldStates(host.WorkspaceFields(a.Scope), true)
	return states, nil
}
