package ui

import (
	"encoding/json"
	"fmt"
	"image"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/editormcp"
)

func TestEditorCommandToolsComeFromTheTable(t *testing.T) {
	byName := map[string]editorTool{}
	for _, r := range editorTools() {
		if _, twice := byName[r.Name]; twice {
			t.Fatalf("tool %s listed twice", r.Name)
		}
		byName[r.Name] = r
	}
	check := func(name, help string, args []commandArg) {
		t.Helper()
		r, ok := byName[name]
		if !ok || r.typed == nil || r.Description != help || !reflect.DeepEqual(r.InputSchema, commandSchema(args)) {
			t.Fatalf("tool %s is not its table row", name)
		}
		props := r.InputSchema["properties"].(map[string]any)
		if len(props) != len(args) || r.InputSchema["additionalProperties"] != false {
			t.Fatalf("tool %s schema %v", name, r.InputSchema)
		}
		for _, a := range args {
			if props[a.name] == nil {
				t.Fatalf("tool %s lacks argument %s", name, a.name)
			}
		}
	}
	for _, p := range modRowPages {
		for _, prefix := range []string{"read_", "write_"} {
			if _, exists := byName[prefix+p.Name()]; exists {
				t.Fatal("retired page command", prefix+p.Name())
			}
		}
	}
	general := []string{"add", "check", "copy", "find", "frame", "key", "move", "open", "paint", "pointer", "read", "remove", "renumber", "replace_text", "save", "set", "state", "test_play", "undo"}
	if names := slices.Sorted(maps.Keys(byName)); !slices.Equal(names, general) {
		t.Fatalf("tools %v", names)
	}
	e := newMapEditorFixture(t)
	server := e.EnableMCP(0)
	defer e.CloseMCP()
	for _, name := range []string{"read_items", "write_files", "mod_fields", "set_mod_field", "map", "new_map", "add_record", "set_field", "set_fields", "set_object", "move_record", "clone_record", "delete_record", "set_drop_cell", "add_drop_zone", "move_drop_zone", "delete_drop_zone", "write_trigger", "copy_trigger", "move_records", "delete_records", "apply_to_records", "copy_records", "paste_into_map", "copy_between_maps", "move_area", "set_units_group", "add_stock", "add_item_recipe", "write_message", "add_box_area", "set_goal_target", "set_map_field", "randomize", "resize_map", "add_global", "name_variable", "move_variables", "set_texts_inside", "set_layer", "fold_script", "write_dialogue", "delete_dialogue", "record", "records", "select_records", "heights", "add_steps", "brushes", "trigger_items", "map_fields", "goals", "messages", "unit_settings", "dialogues", "read_dialogue", "search",
		"actions", "text", "cell", "open_maps", "show_map", "save_mod", "save_as", "open_recent", "forget_recent", "open_catalog_map", "select_group", "redo", "new_mod", "add_map_to_mod", "place_mission", "press", "set_popup_field", "mod_page", "editor_mode", "try_trigger", "mod_missions", "diff_mods", "import_mod_rows", "write_mission", "move_mission", "remove_mission", "link_missions", "add_open_map_to_mod", "make_mod_from_map", "add_maps_from_folder", "copy_mod_maps", "write_handout", "write_town_offer", "publish_mod", "import_mod_asset", "move_old_files"} {
		if _, ok := byName[name]; ok {
			t.Fatal(name)
		}
		request := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":{}}}`, name)
		response, _ := server.Handle(t.Context(), []byte(request), editormcp.LegacyVersion)
		if !strings.Contains(string(response), "Unknown tool") {
			t.Fatalf("%s: %s", name, response)
		}
	}
	for _, c := range editorCommandRows() {
		check(c.name, c.help, c.args)
	}
	for _, r := range editorReaders() {
		check(r.name, r.help, r.args)
	}
}

// unit_settings answers the unit settings window's preview of draft values
// and writes nothing; a text value and a missing unit are refused.
func TestEditorUnitSettingsToolPreviewsWithoutWriting(t *testing.T) {
	e, host := popupEditor(t)
	_ = e.Open("popups")
	e.doc.Edits = &settingsPreviewProbe{popupHost: host, readOnly: true}
	p := newMCPPipe(t, e)
	raw := string(e.doc.SourceBytes)
	var out struct {
		Unit   int
		Fields []struct{ Value string }
	}
	if err := json.Unmarshal([]byte(p.tool(t, "read", map[string]any{"at": "Unit/0", "preview": []any{map[string]any{"key": "a", "value": 42}}}).Content[0].Text), &out); err != nil {
		t.Fatal(err)
	}
	if out.Unit != 0 || len(out.Fields) == 0 || out.Fields[len(out.Fields)-1].Value != "Carrier 42" {
		t.Fatalf("unit_settings answers %+v", out)
	}
	for _, bad := range []map[string]any{{"at": "Unit/99", "preview": map[string]any{}}, {"at": "Unit/0", "preview": []any{map[string]any{"key": "a", "value": "x"}}}} {
		b := p.request(t, "tools/call", map[string]any{"name": "read", "arguments": bad})
		var r editormcp.Result
		if json.Unmarshal(b, &r) != nil || !r.IsError {
			t.Fatalf("unit_settings %v accepted: %s", bad, b)
		}
	}
	if string(e.doc.SourceBytes) != raw || len(host.calls) != 0 || e.Dirty() {
		t.Fatal("unit_settings wrote the map")
	}
}

func TestEditorCommandToolsRefuseBadArgumentsAndKeepTheMap(t *testing.T) {
	e := newMapEditorFixture(t)
	e.Layout(800, 600)
	probe := &mcpWitness{editorMoveProbe: editorMoveProbe{doc: e.doc, index: -1}, before: e.doc}
	e.doc.Edits = probe
	p := newMCPPipe(t, e)
	doc := e.doc
	unit := func(extra map[string]any) map[string]any {
		a := map[string]any{"at": "Unit/3", "x": 10, "y": 30}
		for k, v := range extra {
			if v == "drop" {
				delete(a, k)
			} else {
				a[k] = v
			}
		}
		return a
	}
	for _, tc := range []struct {
		name string
		args any
	}{
		{"move", map[string]any{}}, {"move", unit(map[string]any{"y": "drop"})}, {"move", unit(map[string]any{"typo": 1})},
		{"move", unit(map[string]any{"x": nil})}, {"move", unit(map[string]any{"x": "one"})}, {"move", unit(map[string]any{"x": 50})},
		{"move", unit(map[string]any{"at": "Unit/99"})}, {"paint", map[string]any{"plane": "lava", "cells": [][]int{{1, 1}}}},
		{"add", map[string]any{"at": "map", "width": 0, "height": 32}}, {"undo", map[string]any{"steps": 1}}, {"paint", map[string]any{"plane": "terrain", "seed": 1, "whole": true}},
		{"set", map[string]any{"at": "map/package", "fields": map[string]any{"folder": "x"}}}, {"read", map[string]any{"at": "Unit/99"}},
		{"move", map[string]any{"at": "selection", "records": []any{}, "by": []int{1, 0}}}, {"set", map[string]any{"at": "groups", "units": []int{3}, "group": -2}},
		{"set", map[string]any{"at": "messages", "parts": []any{map[string]any{"body": "x"}}}}, {"add", map[string]any{"at": "box", "area": []int{3, 3, 1, 1}}},
	} {
		var result editormcp.Result
		b := p.request(t, "tools/call", map[string]any{"name": tc.name, "arguments": tc.args})
		if json.Unmarshal(b, &result) != nil || !result.IsError {
			t.Fatalf("%s %v accepted: %s", tc.name, tc.args, b)
		}
		if e.doc != doc || probe.index != -1 || e.Dirty() {
			t.Fatalf("%s %v changed the map", tc.name, tc.args)
		}
	}
	var report struct {
		Changed bool   `json:"changed"`
		Record  string `json:"record"`
		Dirty   bool   `json:"dirty"`
	}
	if err := json.Unmarshal([]byte(p.tool(t, "move", unit(nil)).Content[0].Text), &report); err != nil {
		t.Fatal(err)
	}
	if !report.Changed || report.Record != "Unit/3" || !report.Dirty {
		t.Fatalf("move report %+v", report)
	}
	if probe.index != 3 || e.Document().Records[3].Cell != image.Pt(10, 30) {
		t.Fatal("move_record did not move the unit")
	}
	e.pathFallback(0, nil)
	var result editormcp.Result
	b := p.request(t, "tools/call", map[string]any{"name": "move", "arguments": unit(map[string]any{"x": 11})})
	if json.Unmarshal(b, &result) != nil || !result.IsError || !strings.Contains(string(b), "prompt") || e.Document().Records[3].Cell != image.Pt(10, 30) {
		t.Fatalf("a command ran through the open path prompt: %s", b)
	}
}

// walkHost offers one cast kind and no range, so the walk leaves those
// optional steps out, and keeps each record it is asked to add.
type walkHost struct {
	*modesFull
	added []InspectionNewRecord
}

func (h *walkHost) NewRecordStep(r InspectionNewRecord, key string) InspectionNewStep {
	switch key {
	case "castkind":
		return InspectionNewStep{Choices: []InspectionChoice{{Value: 4, Label: "Only"}}, Value: 4}
	case "range":
		return InspectionNewStep{Absent: true}
	case "link", "power":
		return InspectionNewStep{Value: 3}
	}
	return h.modesFull.NewRecordStep(r, key)
}

func (h *walkHost) AddRecord(r InspectionNewRecord) (*InspectionDocument, error) {
	h.added = append(h.added, r)
	return h.modesFull.AddRecord(r)
}

func newWalkEditor(t *testing.T) (*MapEditor, *walkHost) {
	t.Helper()
	e, _ := newModesEditor(t, "full")
	host := &walkHost{modesFull: e.doc.Edits.(*modesFull)}
	host.self, e.doc.Edits = host, host
	return e, host
}

func TestEditorAddRecordAndAddStepsUseTheRecordBuilder(t *testing.T) {
	e, host := newWalkEditor(t)
	pipe := newMCPPipe(t, e)
	steps := pipe.tool(t, "read", map[string]any{"at": "Sack", "new": true})
	if steps.IsError || !strings.Contains(fmt.Sprint(steps), "item") {
		t.Fatalf("add_steps: %+v", steps)
	}
	res := pipe.tool(t, "add", map[string]any{"at": "Sack", "x": 25, "y": 20, "values": map[string]any{"item": []int{2, 1}}})
	want := InspectionNewRecord{Kind: KindSack, HasCell: true, Cell: image.Pt(25, 20),
		Values: []InspectionFieldValue{{Key: "item", Value: 2}, {Key: "item", Value: 1}}}
	if res.IsError || len(host.added) != 1 || !reflect.DeepEqual(host.added[0], want) {
		t.Fatalf("add_record: %+v, wrote %+v", res, host.added)
	}
}
