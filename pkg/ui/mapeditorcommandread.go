package ui

import (
	"againrom/pkg/words"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"
	"strings"
)

// The typed readers an agent needs beside the command table: a record by
// reference, the records in a cell range, the new records' kinds and steps,
// the brushes, the map report, the trigger wizard's items and the map's
// property fields. Each reads through the reader the window itself uses, and
// text in the font's encoding is given as UTF-8.

func editorReaders() []editorReader {
	return []editorReader{
		{name: "check", help: "Read the map report, try Trigger/N in memory, check the script drafts at mod/scripts, or check where each win leads each starting hero at mod/missions or mod/missions/KEY. No files change.",
			args: []commandArg{opt("at", textArg("Trigger/N, mod/scripts, mod/missions or mod/missions/KEY")), opt("verbose", boolArg("List all mission routes and findings")), opt("ticks", intArg(fmt.Sprintf("Ticks to run, 1..%d; default 1", MaxTrialTicks))),
				opt("hold", boolArg("Run the actions as if every condition held"))}, read: (*MapEditor).readCheckAt},
		{name: "find", help: "Find records by kind, rule or area. Search map records or mod texts. List entries by type.", args: append([]commandArg{req("at", textArg("Kind, records, map, texts, goals, zones, dialogues, mod/talk, tabs, recent or catalog")), opt("rule", recordRuleArg()), opt("area", areaArg("Record footprints")), opt("text", textArg("Search text"))}, textOptions()...), read: (*MapEditor).findAt},
		{name: "read", help: "Read an address: a record, a kind, map and what stands under it, mod and its pages, mod/missions, mod/diff with values a and b, tabs, recent, catalog or popup; state lists the roots. Verbose adds choices and each verb's arguments. Escape ~ and / as ~0 and ~1; prefix tabs/N/ to read another map.",
			args: []commandArg{req("at", textArg("Address")), opt("verbose", boolArg("Include all choices, controls and verb schemas")), opt("controls", boolArg("Show the window fields and buttons")), opt("filter", textArg("Set the Files filter")),
				opt("area", areaArg("Height rectangle")), opt("preview", addressFieldsArg()), opt("values", map[string]any{"type": "object", "description": "Proposed row fields or Add step values"}), opt("new", boolArg("Describe Add for a record kind")), opt("x", intArg("Add cell x")), opt("y", intArg("Add cell y"))}, read: (*MapEditor).readAt},
	}
}

// readCheckAt reads a map, a trigger trial or the mod's mission routes.
func (e *MapEditor) readCheckAt(raw json.RawMessage) (any, error) {
	m, err := decodeArgs[mapInput](raw, editorCommandArgs("check"))
	if err != nil {
		return nil, err
	}
	if m["at"] == nil {
		return e.readCheck(raw)
	}
	var at string
	if err := json.Unmarshal(m["at"], &at); err != nil {
		return nil, err
	}
	if at == "mod/"+ModScriptsScope {
		if len(m) != 1 {
			return nil, e.notTaken(at, "check", nil)
		}
		if err := e.checkModInput(); err != nil {
			return nil, err
		}
		return e.checkScripts(false)
	}
	if target, _, ok := targetOf(at); ok && (target.at == "mod/missions" || target.at == "mod/missions/") {
		q, err := decodeArgs[addressRead](raw, mapKeys("at ?verbose"))
		if err != nil {
			return nil, err
		}
		return e.checkMissionAt(q)
	}
	ref, err := recordKey(strings.TrimPrefix(at, tabPrefix(e.shownMap)))
	if err != nil || ref.Kind != KindTrigger {
		return nil, e.notTaken(at, "check", nil)
	}
	delete(m, "at")
	return e.readTryTrigger(m.put("index", ref.Index).raw())
}

func (e *MapEditor) checkMissionAt(q addressRead) (any, error) {
	selected := map[string]any{}
	if err := e.readMissionAt(q.At, selected); err != nil {
		return nil, err
	}
	n := 0
	if row, ok := selected["mission"].(map[string]any); ok {
		n, _ = row["number"].(int)
		if n == 0 {
			return nil, words.Refuse("editor.mod.chain.draft")
		}
	}
	status := e.currentModStatus()
	if len(status.Missions) == 0 && len(status.Issues) != 0 {
		return nil, errors.New(strings.Join(status.Issues, "\n"))
	}
	out := map[string]any{"at": q.At}
	lines := []map[string]any{}
	errors, warnings, routes := 0, 0, 0
	for _, line := range status.Missions {
		if n != 0 && line.Number != n && line.Related != n {
			continue
		}
		switch line.Level {
		case "error":
			errors++
		case "warning":
			warnings++
		default:
			routes++
		}
		if q.Verbose {
			lines = append(lines, map[string]any{"mission": line.Number, "level": line.Level, "text": line.Text})
		}
	}
	out["routes"], out["errors"], out["warnings"] = routes, errors, warnings
	if q.Verbose {
		out["lines"] = lines
	}
	return out, nil
}

// globalChoices are the globals of the open map's mod as add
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
		row := map[string]any{"at": fmt.Sprintf("goals/%d", i), "goal": i, "arm": g.Arm, "text": e.mcpDisplay(e.goalText(g)), "pick": g.Pick}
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
	a, err := decodeArgs[struct{ Page *int64 }](raw, mapKeys("?page"))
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
				out = append(out, map[string]any{"at": fmt.Sprintf("messages/%d", t.Value), "page": t.Value, "text": e.mcpDisplay(t.Text)})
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
		Fields json.RawMessage
	}](raw, mapKeys("index ?fields"))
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
	values, err := e.recordValues(RecordRef{Kind: KindUnit, Index: a.Index}, a.Fields)
	if err != nil {
		return nil, err
	}
	o, err := e.objectValues(KindUnit, a.Index, values)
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
	a, err := decodeArgs[struct{ X0, Y0, X1, Y1 int }](raw, mapKeys("x0 y0 x1 y1"))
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

// recordMeets reports a record whose footprint meets box, as a rule's area
// picks it.
func recordMeets(r InspectionRecord, box image.Rectangle) bool {
	return r.Spatial && r.footprint().Overlaps(box)
}

// recordReadFields are the fields read gives of r: the host's fields on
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
	}](raw, mapKeys("?kind ?x ?y ?values"))
	if err != nil {
		return nil, err
	}
	if a.Kind == "" {
		kinds := []map[string]any{}
		for _, k := range addCommandKinds() {
			if !e.offersKind(k) {
				continue
			}
			row, _ := addKindOf(k)
			kinds = append(kinds, map[string]any{"at": k.String(), "kind": k.String(), "label": e.mcpDisplay(e.word(row.Word))})
		}
		return map[string]any{"kinds": kinds}, nil
	}
	if a.Kind == KindMessage {
		return map[string]any{"kind": a.Kind, "steps": []addStepRead{}, "parts": "a Message has no steps: add takes its parts"}, nil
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
	return map[string]any{"planes": []string{"terrain", "height", "objects", "passability", "bridge"}, "terrains": terrains, "objects": objects,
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

var wizParamNames = map[wizParamKind]string{wpUnit: "unit", wpPlayer: "player", wpGroup: "group", wpNumber: "number", wpCell: "cell", wpBox: "area", wpMessage: "message", wpCommand: "command", wpRelation: "relation", wpVariable: "variable", wpItem: "item", wpStructure: "structure", wpSpell: "spell", wpProperty: "property", wpSource: "source", wpDialogue: "dialogue", wpGlobal: "global", wpDoll: "doll", wpHeroClass: "heroclass", wpHeroSex: "herosex", wpRegister: "register", wpEntry: "entry"}

func (e *MapEditor) readTriggerItems(raw json.RawMessage) (any, error) {
	a, err := decodeArgs[struct{ Verbose bool }](raw, mapKeys("?verbose"))
	if err != nil {
		return nil, err
	}
	if e.doc == nil {
		return nil, words.Refuse("editor.refusal.no_map_open")
	}
	if e.doc.Script == nil {
		return map[string]any{"conditions": []any{}, "actions": []any{}}, nil
	}
	verbose := a.Verbose || !ownResult("read")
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
				case wpHeroClass, wpHeroSex:
					param["choices"] = e.plainChoices(e.heroCheckChoices(p.kind == wpHeroSex))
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
	a, err := decodeArgs[struct{ Scope string }](raw, mapKeys("scope"))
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
	for i, f := range states {
		if f.Kind == "action" || a.Scope == "package" && packageWindowOnly[f.Key] {
			states[i].Writable = false
		}
	}
	return states, nil
}
