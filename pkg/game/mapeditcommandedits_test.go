package game

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"againrom/pkg/formats/alm"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// editorState is what an edit writes: the map's bytes and the workspace
// beside them, the message pages and the mod package.
func editorState(e *ui.MapEditor) []byte {
	src := e.Document().SourceBytes
	out := binary.AppendUvarint(nil, uint64(len(src)))
	out = append(out, src...)
	return append(out, e.Document().Edits.(*mapInspectionEdits).workspaceImage...)
}

// refArgs are refs as a tool's records argument names them.
func refArgs(refs ...ui.RecordRef) []any {
	out := make([]any, 0, len(refs))
	for _, r := range refs {
		out = append(out, map[string]any{"kind": r.Kind, "index": r.Index})
	}
	return out
}

// newestOf is the index of the last record of kind in e's document.
func newestOf(e *ui.MapEditor, kind string) int {
	n := -1
	for _, r := range e.Document().Records {
		if string(r.Kind) == kind {
			n = max(n, r.Index)
		}
	}
	return n
}

// The documented example session over the in-process MCP client: a selection
// move, a group, a shop stock, a message and a goal target, each one undo
// step, then save with path; the saved map and its message page reopen equal.
func TestMapEditorMCPExampleSessionSavesAndReopens(t *testing.T) {
	e, _ := openGoalMap(t, goalMap(t, true))
	_, must := editorMCP(t, e)
	start := editorState(e)
	must("read", map[string]any{"at": "map", "x": 18, "y": 14})
	var goals []struct {
		Goal int
		Pick string
	}
	if err := json.Unmarshal([]byte(must("find", map[string]any{"at": "goals"}).Content[0].Text), &goals); err != nil || len(goals) == 0 || goals[0].Pick != "Unit" {
		t.Fatalf("goals reads %+v: %v", goals, err)
	}
	steps := []commandCall{
		{"move", map[string]any{"at": "selection", "records": refArgs(ui.RecordRef{Kind: "Unit", Index: 2}, ui.RecordRef{Kind: "Unit", Index: 3}), "by": []int{0, 4}}},
		{"set", map[string]any{"at": "groups", "units": []int{2, 3}, "group": -1}},
		{"add", map[string]any{"at": "Stock", "unit": 0}},
		{"add", map[string]any{"at": "Message", "parts": []any{map[string]any{"body": "Hold the bridge"}, map[string]any{"body": "Then go north"}}}},
		{"set", map[string]any{"at": "goals/0", "target": "Unit/3"}},
	}
	var page float64
	for i, call := range steps {
		r := commandReport(t, must(call.name, call.args))
		if r["changed"] != true {
			t.Fatalf("%s reports %v", call.name, r)
		}
		if p, ok := r["page"].(float64); ok {
			page = p
		}
		if call.name == "move" && r["selected"] == nil {
			t.Fatalf("the move report names no selection: %v", r)
		}
		if i == 0 {
			before := editorState(e)
			off := commandReport(t, must("move", map[string]any{"at": "selection", "records": refArgs(ui.RecordRef{Kind: "Unit", Index: 2}), "by": []int{0, 40}}))
			if off["changed"] == true || off["refusals"] == nil || !bytes.Equal(editorState(e), before) {
				t.Fatalf("a move off the map was taken or not reported: %v", off)
			}
		}
	}
	if page < 1 {
		t.Fatal("the message reports no page")
	}
	var read struct {
		Page  int
		Parts []struct{ Source, Number int }
	}
	if err := json.Unmarshal([]byte(must("read", map[string]any{"at": fmt.Sprintf("messages/%v", int(page))}).Content[0].Text), &read); err != nil {
		t.Fatal(err)
	}
	if read.Page != int(page) || len(read.Parts) != 2 || read.Parts[0].Source < 0 {
		t.Fatalf("messages reads %+v", read)
	}
	path := filepath.Join(t.TempDir(), "session.alm")
	must("save", map[string]any{"path": path})
	// The save writes the map in the form the game loads it (alm.SaveForm):
	// this map has no player records, so its units are written as player 1's.
	saved, err := os.ReadFile(path)
	want, werr := alm.SaveForm(e.Document().SourceBytes)
	if err != nil || werr != nil || !bytes.Equal(saved, savedMap(t, want)) {
		t.Fatalf("the saved file is not the edited map in its save form: %v %v", err, werr)
	}
	again := (&MapInspector{tiles: &terrain.Tileset{}, rules: []mapRule{}}).Editor()
	if err := again.Open(path); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again.Document().SourceBytes, saved) {
		t.Fatal("the saved map does not reopen equal")
	}
	host := again.Document().Edits.(*mapInspectionEdits)
	parts := host.MessageParts(uint32(page))
	if len(parts) != 2 || parts[0].Body != "Hold the bridge" || parts[1].Body != "Then go north" {
		t.Fatalf("the reopened page holds %+v", parts)
	}
	for range steps {
		must("undo", map[string]any{})
	}
	if !bytes.Equal(editorState(e), start) {
		t.Fatal("five undos do not give the opened map back")
	}
}

// Each typed tool refuses bad arguments with isError over a real host, and
// the refusal writes nothing: the map, the workspace and the history stay.
func TestMapEditorCommandEditsRefuseBadArguments(t *testing.T) {
	unit := func(i int) map[string]any { return map[string]any{"kind": "Unit", "index": i} }
	part := []any{map[string]any{"body": "x"}}
	type call struct {
		name string
		args map[string]any
	}
	for _, f := range []struct {
		name  string
		open  func(t *testing.T) *ui.MapEditor
		calls []call
	}{
		{"selection", func(t *testing.T) *ui.MapEditor { return groupEditor(t, groupMap(t, 2)) }, []call{
			{"move", map[string]any{"at": "selection", "records": []any{}, "by": []int{1, 0}}},
			{"move", map[string]any{"at": "selection", "records": []any{unit(0), unit(0)}, "by": []int{1, 0}}},
			{"move", map[string]any{"at": "selection", "records": []any{unit(9)}, "by": []int{1, 0}}},
			{"move", map[string]any{"at": "selection", "records": []any{unit(0)}, "by": []int{1}}},
			{"move", map[string]any{"at": "selection", "records": []any{unit(0)}, "typo": 1, "by": []int{1, 0}}},
			{"remove", map[string]any{"at": "selection", "records": []any{}}},
			{"remove", map[string]any{"at": "selection", "records": []any{map[string]any{"kind": "Player", "index": 0}}}},
			{"copy", map[string]any{"at": "records", "x": 1, "y": 1}},
			{"copy", map[string]any{"at": "records", "records": []any{unit(0)}, "area": []int{1, 1, 2, 2}, "x": 1, "y": 1}},
			{"copy", map[string]any{"at": "records", "area": []int{5, 5, 2, 2}, "x": 1, "y": 1}},
			{"copy", map[string]any{"at": "records", "area": []int{0, 0, 50, 50}, "x": 1, "y": 1}},
			{"copy", map[string]any{"at": "records", "records": []any{unit(0)}, "x": 99, "y": 1}},
			{"move", map[string]any{"at": "map", "area": []int{10, 10, 15, 15}, "by": []int{30, 0}}},
			{"move", map[string]any{"at": "map", "area": []int{11, 11, 13, 13}, "records": []any{map[string]any{"kind": "Structure", "index": 0}}, "by": []int{1, 0}}},
			{"move", map[string]any{"at": "map", "area": []int{10, 10, 15}, "by": []int{1, 0}}},
			{"set", map[string]any{"at": "groups", "units": []int{}, "group": 3}},
			{"set", map[string]any{"at": "groups", "units": []int{0, 0}, "group": 3}},
			{"set", map[string]any{"at": "groups", "units": []int{9}, "group": 3}},
			{"set", map[string]any{"at": "groups", "units": []int{0}, "group": -2}},
			{"set", map[string]any{"at": "groups", "units": []int{0, 1}, "group": 3}},
			{"add", map[string]any{"at": "Stock"}},
			{"add", map[string]any{"at": "Stock", "unit": 0, "structure": 0}},
			{"add", map[string]any{"at": "Stock", "structure": 9}},
			{"add", map[string]any{"at": "Stock", "unit": 9}},
			{"add", map[string]any{"at": "Unit/0", "item": 1}},
			{"add", map[string]any{"at": "Sack/9", "item": 1}},
			{"set", map[string]any{"at": "goals/0", "target": "Unit/0"}},
			{"read", map[string]any{"at": "Unit/9", "preview": map[string]any{}}},
		}},
		{"message", func(t *testing.T) *ui.MapEditor { e, _ := messagePopupFixture(t, 77); return e }, []call{
			{"set", map[string]any{"at": "messages", "parts": part}},
			{"set", map[string]any{"at": "messages/5", "parts": part}},
			{"set", map[string]any{"at": "Action/9", "parts": part}},
			{"set", map[string]any{"at": "Action/0", "parts": []any{}}},
			{"set", map[string]any{"at": "Action/0", "parts": []any{map[string]any{"source": 3, "body": "x"}}}},
			{"set", map[string]any{"at": "Action/0", "parts": []any{map[string]any{"body": "x", "speaker": 9999}}}},
			{"set", map[string]any{"at": "Action/0", "parts": []any{map[string]any{"text": "x"}}}},
			{"add", map[string]any{"at": "Message", "parts": []any{}}},
			{"add", map[string]any{"at": "Message"}},
			{"add", map[string]any{"at": "Action", "parts": part}},
			{"read", map[string]any{"at": "messages/5"}},
		}},
		{"area", func(t *testing.T) *ui.MapEditor { e, _ := openGoalMap(t, areaEditMap(t, true)); return e }, []call{
			{"add", map[string]any{"at": "box", "area": []int{6, 33, 2, 30}}},
			{"add", map[string]any{"at": "box", "area": []int{2, 30, 6, 99}}},
			{"add", map[string]any{"at": "box", "area": []int{2, 30, 6, 33}, "trigger": 99}},
			{"add", map[string]any{"at": "box", "area": []int{2, 30, 6, 33}, "trigger": -2}},
		}},
		{"goal", func(t *testing.T) *ui.MapEditor { e, _ := openGoalMap(t, goalMap(t, true)); return e }, []call{
			{"set", map[string]any{"at": "goals/99", "target": "Unit/0"}},
			{"set", map[string]any{"at": "goals/0", "target": "Structure/0"}},
			{"set", map[string]any{"at": "goals/0", "target": "Unit/99"}},
			{"set", map[string]any{"at": "goals/0", "target": "Sack/0"}},
		}},
		{"forest", func(t *testing.T) *ui.MapEditor { e, _ := forestEditor(t, forestMap(t)); return e }, []call{
			{"paint", map[string]any{"plane": "objects", "cells": [][]int{{20, 12}}, "forest": map[string]any{"kinds": []int{}}}},
			{"paint", map[string]any{"plane": "objects", "cells": [][]int{{20, 12}}, "forest": map[string]any{"kinds": []int{999}}}},
			{"paint", map[string]any{"plane": "objects", "cells": [][]int{{20, 12}}, "forest": map[string]any{"kinds": []int{forestCodes[0], forestCodes[0]}}}},
			{"paint", map[string]any{"plane": "objects", "cells": [][]int{{20, 12}}, "forest": map[string]any{"kinds": []int{forestCodes[0]}, "share": 0}}},
			{"paint", map[string]any{"plane": "objects", "cells": [][]int{{20, 12}}, "forest": map[string]any{"kinds": []int{forestCodes[0]}, "share": 101}}},
			{"paint", map[string]any{"plane": "objects", "value": 3, "cells": [][]int{{20, 12}}, "forest": map[string]any{"kinds": []int{forestCodes[0]}}}},
			{"paint", map[string]any{"plane": "terrain", "value": 1, "cells": [][]int{{20, 12}}, "forest": map[string]any{"kinds": []int{forestCodes[0]}}}},
		}},
		{"package", func(t *testing.T) *ui.MapEditor { _, e := workspaceFixture(t); return e }, []call{
			{"set", map[string]any{"at": "map/package", "fields": map[string]any{"folder": "x"}}},
			{"set", map[string]any{"at": "map/package", "fields": map[string]any{"source": "1"}}},
			{"set", map[string]any{"at": "map/package", "fields": map[string]any{"output": "x"}}},
			{"set", map[string]any{"at": "map/package", "fields": map[string]any{"nosuch": "x"}}},
			{"set", map[string]any{"at": "map/mod", "fields": map[string]any{"gold": "1"}}},
		}},
	} {
		t.Run(f.name, func(t *testing.T) {
			e := f.open(t)
			tool, _ := editorMCP(t, e)
			before, undo := editorState(e), e.Document().Edits.CanUndo()
			for _, c := range f.calls {
				r := tool(c.name, c.args)
				if !r.IsError || len(r.Content) == 0 {
					t.Errorf("%s %v accepted: %+v", c.name, c.args, r.Content)
				} else {
					t.Logf("%s: %s", c.name, r.Content[0].Text)
				}
				if !bytes.Equal(editorState(e), before) || e.Document().Edits.CanUndo() != undo {
					t.Fatalf("%s %v changed the map, the workspace or the history", c.name, c.args)
				}
			}
		})
	}
}

// The selection, group, stock, recipe, message, box area, goal, forest and
// mod package routes of the window and the typed command each holds give the
// same map and workspace from the same map, the same undo steps back to
// where they started, and the same redo.
func TestMapEditorCommandEditsMatchTheWindowRoutes(t *testing.T) {
	group := func(players int) func(t *testing.T, _ string) *ui.MapEditor {
		return func(t *testing.T, _ string) *ui.MapEditor { return groupEditor(t, groupMap(t, players)) }
	}
	box := func(t *testing.T, _ string) *ui.MapEditor {
		e, _ := openGoalMap(t, boxMoveMap(t))
		e.Fit()
		return e
	}
	records := func(t *testing.T, _ string) *ui.MapEditor { _, e := openRecords(t); return e }
	unit := func(t *testing.T, _ string) *ui.MapEditor {
		_, e := openRecords(t)
		recordAddInput(t, e, "unit", image.Pt(11, 11), 40)
		return e
	}
	message := func(t *testing.T, _ string) *ui.MapEditor { e, _ := messagePopupFixture(t, 77); return e }
	newPage := func(t *testing.T, e *ui.MapEditor) {
		messageField(t, e, 2)
		r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlDropdownRow, N: 0})
		messageClick(t, e, r, ok)
		messageField(t, e, 0)
		e.TextInput("First")
		_ = e.Key("newline")
		e.TextInput("Second")
		messageButton(t, e, 0)
	}
	written := func(t *testing.T, _ string) *ui.MapEditor {
		e, _ := messagePopupFixture(t, 77)
		newPage(t, e)
		messageButton(t, e, 2)
		return e
	}
	areas := func(t *testing.T, _ string) *ui.MapEditor { e, _ := openGoalMap(t, areaEditMap(t, true)); return e }
	goals := func(t *testing.T, _ string) *ui.MapEditor {
		e, _ := openGoalMap(t, goalMap(t, true))
		e.Layout(1600, 900)
		return e
	}
	forest := func(t *testing.T, _ string) *ui.MapEditor {
		forestSeed(t, 3)
		d, _ := newForestDriver(t, forestMap(t))
		return d.e
	}
	pack := func(t *testing.T, dir string) *ui.MapEditor {
		_, e := workspaceFixture(t)
		if err := workspaceField(e, "package", 0, filepath.Join(dir, "authored-map")); err != nil {
			t.Fatal(err)
		}
		// A new row plays the main party; a companion's row takes gold.
		if _, err := e.Document().Edits.(*mapInspectionEdits).SetWorkspaceField("package", "landing", "0"); err != nil {
			t.Fatal(err)
		}
		_ = e.Key("escape")
		return e
	}
	fixed := func(calls ...commandCall) func(*ui.MapEditor) []commandCall {
		return func(*ui.MapEditor) []commandCall { return calls }
	}
	cases := []struct {
		name   string
		open   func(t *testing.T, dir string) *ui.MapEditor
		window func(t *testing.T, e *ui.MapEditor)
		calls  func(m *ui.MapEditor) []commandCall
	}{
		{"move_records", group(2), func(t *testing.T, e *ui.MapEditor) {
			selectArea(e, image.Pt(11, 11), image.Pt(21, 21))
			dragCell(e, image.Pt(12, 12), image.Pt(15, 14))
		}, fixed(commandCall{"move", map[string]any{"at": "selection", "records": refArgs(groupRefs...), "by": []int{3, 2}}})},
		{"delete_records", group(2), func(t *testing.T, e *ui.MapEditor) {
			selectArea(e, image.Pt(11, 11), image.Pt(21, 21))
			if err := e.Key("delete"); err != nil {
				t.Fatal(err)
			}
		}, fixed(commandCall{"remove", map[string]any{"at": "selection", "records": refArgs(groupRefs...)}})},
		{"copy_records", group(2), func(t *testing.T, e *ui.MapEditor) {
			selectArea(e, image.Pt(11, 11), image.Pt(21, 21))
			if err := e.Key("copy"); err != nil {
				t.Fatal(err)
			}
			pasteAt(t, e, image.Pt(9, 22))
		}, fixed(commandCall{"copy", map[string]any{"at": "records", "records": refArgs(groupRefs...), "x": 9, "y": 22}})},
		{"copy_records area", box, func(t *testing.T, e *ui.MapEditor) {
			dragCell(e, image.Pt(10, 10), image.Pt(15, 15))
			if err := e.Key("copy"); err != nil {
				t.Fatal(err)
			}
			if err := e.Key("enter"); err != nil {
				t.Fatal(err)
			}
			pasteAt(t, e, image.Pt(20, 20))
		}, fixed(commandCall{"copy", map[string]any{"at": "records", "area": []int{10, 10, 15, 15}, "x": 20, "y": 20}})},
		{"move_area", box, func(t *testing.T, e *ui.MapEditor) {
			dragCell(e, image.Pt(10, 10), image.Pt(15, 15))
			dragCell(e, image.Pt(11, 11), image.Pt(21, 14))
		}, fixed(commandCall{"move", map[string]any{"at": "map", "area": []int{10, 10, 15, 15}, "by": []int{10, 3}}})},
		{"set_units_group", group(1), func(t *testing.T, e *ui.MapEditor) {
			selectArea(e, image.Pt(11, 11), image.Pt(21, 21))
			if err := e.Key("togroup7"); err != nil {
				t.Fatal(err)
			}
		}, fixed(commandCall{"set", map[string]any{"at": "groups", "units": []int{0, 1}, "group": 7}})},
		{"add_stock", unit, func(t *testing.T, e *ui.MapEditor) {
			if err := e.Key("stock"); err != nil {
				t.Fatal(err)
			}
		}, func(m *ui.MapEditor) []commandCall {
			return []commandCall{{"add", map[string]any{"at": "Stock", "unit": newestOf(m, "Unit")}}}
		}},
		{"add_item_recipe", records, func(t *testing.T, e *ui.MapEditor) {
			e.Select(recordIndex(t, e, "Stock", 0), true)
			_ = e.Key("recipe")
			e.TextInput("1")
			if err := e.Key("enter"); err != nil {
				t.Fatal(err)
			}
		}, fixed(commandCall{"add", map[string]any{"at": "Stock/0", "item": 1}})},
		{"write_message new page", message, newPage, fixed(commandCall{"set", map[string]any{"at": "Action/0", "parts": []any{map[string]any{"body": "First\nSecond"}}}})},
		{"write_message page", written, func(t *testing.T, e *ui.MapEditor) {
			opened := false
			for i, line := range e.PopupLines() {
				if len(line) >= 11 && line[:11] == "Open Dialog" {
					r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlPopupRow, N: i})
					messageClick(t, e, r, ok)
					opened = true
					break
				}
			}
			if !opened {
				t.Fatalf("no Open Dialog link: %q", e.PopupLines())
			}
			messageField(t, e, 0)
			_ = e.Key("clear")
			e.TextInput("Rewritten")
			messageButton(t, e, 0)
		}, fixed(commandCall{"set", map[string]any{"at": "messages/1", "parts": []any{map[string]any{"source": 0, "body": "Rewritten"}}}})},
		{"add_box_area new trigger", areas, func(t *testing.T, e *ui.MapEditor) {
			areaDraw(t, e, image.Pt(6, 33), image.Pt(2, 30))
			_ = e.Key("enter")
		}, fixed(commandCall{"add", map[string]any{"at": "box", "area": []int{2, 30, 6, 33}}})},
		{"add_box_area trigger", areas, func(t *testing.T, e *ui.MapEditor) {
			areaDraw(t, e, image.Pt(2, 30), image.Pt(3, 31))
			_ = e.Key("down")
			_ = e.Key("down")
			_ = e.Key("enter")
		}, fixed(commandCall{"add", map[string]any{"at": "box", "area": []int{2, 30, 3, 31}, "trigger": 1}})},
		{"set_goal_target", goals, func(t *testing.T, e *ui.MapEditor) {
			_ = e.Key("goals")
			_ = e.Key("enter")
			e.ShowCell(image.Pt(21, 14))
			clickCell(e, image.Pt(21, 14))
		}, fixed(commandCall{"set", map[string]any{"at": "goals/0", "target": "Unit/3"}})},
		{"paint forest", forest, func(t *testing.T, e *ui.MapEditor) {
			d := &forestDriver{t: t, e: e, c: &editorClicker{t: t, now: time.Unix(1, 0)}, now: time.Unix(1, 0)}
			d.forest(2, 2)
			d.button(3, 2, "Dense")
			d.stroke(false, image.Pt(24, 16))
		}, fixed(commandCall{"paint", map[string]any{"plane": "objects", "radius": 2, "shape": "square", "cells": [][]int{{24, 16}},
			"forest": map[string]any{"kinds": []int{forestCodes[0], forestCodes[1]}, "share": 50}}})},
		{"paint forest thin", forest, func(t *testing.T, e *ui.MapEditor) {
			d := &forestDriver{t: t, e: e, c: &editorClicker{t: t, now: time.Unix(1, 0)}, now: time.Unix(1, 0)}
			d.forest(1, 16)
			d.button(3, 2, "Dense")
			d.stroke(true, image.Pt(20, 12))
		}, fixed(commandCall{"paint", map[string]any{"plane": "objects", "radius": 16, "shape": "square", "cells": [][]int{{20, 12}},
			"forest": map[string]any{"kinds": []int{forestCodes[0]}, "share": 50, "thin": true}}})},
		{"set_map_field package", pack, func(t *testing.T, e *ui.MapEditor) {
			if err := workspaceField(e, "package", 8, "73"); err != nil {
				t.Fatal(err)
			}
		}, fixed(commandCall{"set", map[string]any{"at": "map/package", "fields": map[string]any{"gold": "73"}}})},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			w := c.open(t, dir)
			start := editorState(w)
			c.window(t, w)
			got := editorState(w)
			if bytes.Equal(got, start) {
				t.Fatalf("the window route changed nothing: %q", w.Message())
			}
			m := c.open(t, dir)
			if !bytes.Equal(editorState(m), start) {
				t.Fatal("the two openings differ")
			}
			_, must := editorMCP(t, m)
			for _, call := range c.calls(m) {
				if r := commandReport(t, must(call.name, call.args)); r["changed"] != true || r["dirty"] != true {
					t.Fatalf("%s reports %v", call.name, r)
				}
			}
			if !bytes.Equal(editorState(m), got) {
				same := bytes.Equal(m.Document().SourceBytes, w.Document().SourceBytes)
				t.Fatalf("the command and the window route wrote different states (map bytes equal: %v): %s", same, tileDiff(t, w.Document().SourceBytes, m.Document().SourceBytes))
			}
			steps := 0
			for ; !bytes.Equal(editorState(w), start); steps++ {
				if steps == 8 || !w.Document().Edits.CanUndo() {
					t.Fatal("window undo does not reach the start")
				}
				_ = w.Key("undo")
				must("undo", map[string]any{})
				if !bytes.Equal(editorState(m), editorState(w)) {
					t.Fatalf("undo step %d differs", steps+1)
				}
			}
			for range steps {
				_ = w.Key("redo")
				must("undo", map[string]any{"redo": true})
				if !bytes.Equal(editorState(m), editorState(w)) {
					t.Fatal("redo differs")
				}
			}
			if !bytes.Equal(editorState(m), got) {
				t.Fatal("redo did not give the edit back")
			}
		})
	}
}

// A move that takes some records into the border ring moves none and lists
// the refused ones.
func TestMapEditorMoveRecordsPastTheEdgeReportsRefusals(t *testing.T) {
	e := groupEditor(t, groupMap(t, 2))
	_, must := editorMCP(t, e)
	before, undo := editorState(e), e.Document().Edits.CanUndo()
	r := commandReport(t, must("move", map[string]any{"at": "selection", "records": refArgs(groupRefs...), "by": []int{-7, 0}}))
	refusals, _ := r["refusals"].([]any)
	if r["changed"] == true || r["note"] != "Moved 0 of 4" || len(refusals) != 3 {
		t.Fatalf("the refused set move reports %v", r)
	}
	if !bytes.Equal(editorState(e), before) || e.Document().Edits.CanUndo() != undo {
		t.Fatal("a refused set move changed the map or the history")
	}
	r = commandReport(t, must("move", map[string]any{"at": "selection", "records": refArgs(groupRefs[0]), "by": []int{0, -40}}))
	if r["changed"] == true || len(r["refusals"].([]any)) != 1 {
		t.Fatalf("the move of one record off the map reports %v", r)
	}
	if !bytes.Equal(editorState(e), before) || e.Document().Edits.CanUndo() != undo {
		t.Fatal("a move off the map changed the map or the history")
	}
}
