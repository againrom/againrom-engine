package ui

import (
	"againrom/pkg/words"
	"encoding/json"
	"image"
	"slices"
	"strconv"
	"strings"
)

// A record rule picks records of the open map by what the record read
// shows of them: a conjunction of terms, each over a value read already
// gives. find lists what a rule picks, and a batch edits them through the
// per-record commands.

// selectRecordsShown is the most records one find answer lists;
// count gives them all.
const selectRecordsShown = 1024

// recordRule is a rule as a call names it; a term left out matches every
// record.
type recordRule struct {
	Kinds  []RecordKind
	Player *int
	Group  *int
	Name   *string
	Area   []int
	Fields map[string]json.RawMessage
}

func recordRuleArg() map[string]any {
	return map[string]any{"type": "object", "additionalProperties": false,
		"description": "Terms a record must all meet; a term left out takes every record, and {} takes every record of the map",
		"properties": map[string]any{
			"kinds":  map[string]any{"type": "array", "items": textArg("Record kind"), "minItems": 1, "description": "Record kinds, any of them"},
			"player": intArg("Owner slot, as read gives a unit's or structure's player; only those kinds have one"),
			"group":  intArg("Unit group, as read gives a unit's group; 0 is a unit in no group"),
			"name":   textArg("Text the search field (Ctrl+F) finds the record by, letter case aside: the records search lists for it"),
			"area":   areaArg("Cells the record's footprint meets, x0,y0,x1,y1"),
			"fields": map[string]any{"type": "object", "description": "Field key to the value read gives for it: an integer, or a text that is the field's value or its choice's label",
				"additionalProperties": map[string]any{"type": []string{"integer", "string"}}},
		}}
}

// recordSelection is a rule ready to match: the area as cells, the field
// values as record shows them, and the records the search field finds for
// the name, by place in the document.
type recordSelection struct {
	rule   recordRule
	box    image.Rectangle
	fields map[string]string
	keys   []string
	named  map[int]bool
}

// selectionOf checks a rule against the open map.
func (e *MapEditor) selectionOf(r recordRule) (recordSelection, error) {
	s := recordSelection{rule: r, fields: map[string]string{}}
	if e.doc == nil {
		return s, words.Refuse("editor.refusal.no_map_open")
	}
	for term, empty := range map[string]bool{"kinds": r.Kinds != nil && len(r.Kinds) == 0, "fields": r.Fields != nil && len(r.Fields) == 0} {
		if empty {
			return s, words.Refuse("editor.refusal.rule_term_empty", term)
		}
	}
	for _, k := range r.Kinds {
		if _, ok := recordKinds[k]; !ok {
			return s, words.Refuse("editor.refusal.editor_has_no_record", k)
		}
	}
	if r.Area != nil {
		box, err := e.boxOf(r.Area)
		if err != nil {
			return s, err
		}
		s.box = box
	}
	if r.Name != nil {
		if strings.TrimSpace(*r.Name) == "" {
			return s, words.Refuse("editor.refusal.name_must_hold_text")
		}
		s.named = map[int]bool{}
		for _, m := range e.searchHitsOf(*r.Name) {
			if !m.row.group.set && m.row.record >= 0 {
				s.named[m.row.record] = true
			}
		}
	}
	for key, raw := range r.Fields {
		var n int64
		var text string
		switch {
		case json.Unmarshal(raw, &n) == nil:
			s.fields[key] = strconv.FormatInt(n, 10)
		case json.Unmarshal(raw, &text) == nil:
			s.fields[key] = text
		default:
			return s, words.Refuse("editor.refusal.field_takes_integer_text", key)
		}
		s.keys = append(s.keys, key)
	}
	slices.Sort(s.keys)
	return s, nil
}

// ruleRecords is the records s picks, in the document's order, each with
// the row find lists for it.
func (e *MapEditor) ruleRecords(s recordSelection) ([]RecordRef, []map[string]any) {
	var refs []RecordRef
	var rows []map[string]any
	for i, r := range e.doc.Records {
		row, ok := e.ruleRow(s, i, r)
		if ok {
			refs = append(refs, RecordRef{Kind: r.Kind, Index: r.Index})
			rows = append(rows, row)
		}
	}
	return refs, rows
}

// ruleRow matches record r, the i-th of the document, against s; the row
// names its kind and index and the values of the terms s holds.
func (e *MapEditor) ruleRow(s recordSelection, i int, r InspectionRecord) (map[string]any, bool) {
	rule := s.rule
	switch {
	case len(rule.Kinds) > 0 && !slices.Contains(rule.Kinds, r.Kind),
		rule.Player != nil && (!r.Kind.Owned() || r.Player != *rule.Player),
		rule.Group != nil && (r.Kind != KindUnit || r.Group != *rule.Group),
		rule.Name != nil && !s.named[i],
		rule.Area != nil && !recordMeets(r, s.box):
		return nil, false
	}
	row := map[string]any{"kind": r.Kind, "index": r.Index}
	if rule.Player != nil {
		row["player"] = r.Player
	}
	if rule.Group != nil {
		row["group"] = r.Group
	}
	if rule.Name != nil {
		row["label"] = e.mcpDisplay(r.Label)
		if r.Name != "" {
			row["name"] = e.mcpDisplay(r.Name)
		}
	}
	if rule.Area != nil {
		row["cell"] = []int{r.Cell.X, r.Cell.Y}
	}
	if len(s.keys) == 0 {
		return row, true
	}
	states, _ := e.fieldStates(e.recordReadFields(r), false)
	var named []windowFieldState
	for _, key := range s.keys {
		at := slices.IndexFunc(states, func(f windowFieldState) bool {
			return f.Key == key && (f.Value == s.fields[key] || f.Choice != "" && f.Choice == s.fields[key])
		})
		if at < 0 {
			return nil, false
		}
		f := states[at]
		f.Choices = nil
		named = append(named, f)
	}
	row["fields"] = named
	return row, true
}

func (e *MapEditor) readSelectRecords(raw json.RawMessage) (any, error) {
	a, err := decodeArgs[struct{ Rule recordRule }](raw, mapKeys("rule"))
	if err != nil {
		return nil, err
	}
	s, err := e.selectionOf(a.Rule)
	if err != nil {
		return nil, err
	}
	_, rows := e.ruleRecords(s)
	if rows == nil {
		rows = []map[string]any{}
	}
	return map[string]any{"count": len(rows), "records": rows[:min(len(rows), selectRecordsShown)]}, nil
}
