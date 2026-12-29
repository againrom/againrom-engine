package game

import (
	"bytes"
	"image"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

// resize_map is one undo step: a grow at the centre moves the unit and the
// new map's and the added drop zone by the offset it reports and one undo
// gives back the map's bytes; a dry shrink to 16 x 16, all ring, lists the
// unit and both drop zones outside and changes nothing; the shrink itself is
// refused naming them; with crop each is removed and listed with the trigger
// a drop zone's removal takes, and one undo gives the map back. A condition a
// trigger names stays through a crop, named by the report and the map check,
// and gets its cell back with the ground.
func TestResizeMapCommandIsOneUndoStep(t *testing.T) {
	e := agentEditor(t)
	tool, must := editorMCP(t, e)
	must("add", map[string]any{"at": "map", "width": 32, "height": 32})
	must("add", map[string]any{"at": "Unit", "x": 12, "y": 12, "values": map[string]any{"identity": 1}})
	must("add", map[string]any{"at": "zones", "x": 20, "y": 18})
	current := modelBytes(e)
	before := bytes.Clone(current())

	r := commandReport(t, must("set", map[string]any{"at": "map", "width": 40, "height": 48, "anchor": "center"}))
	if d := e.Document(); d.Width != 40 || d.Height != 48 {
		t.Fatalf("resize_map gives %d x %d", d.Width, d.Height)
	}
	if off, ok := r["offset"].([]any); !ok || off[0] != 4.0 || off[1] != 8.0 || len(r["moved"].([]any)) != 3 {
		t.Fatalf("resize_map reports %v", r)
	}
	must("undo", map[string]any{})
	if !bytes.Equal(before, current()) {
		t.Fatal("one undo does not give back the map resize_map changed")
	}

	formHost(e).inspector.objectRows = []ui.BrushObject{{Code: 0}, {Code: 7, Name: "Stone"}}
	must("paint", map[string]any{"plane": "objects", "value": 7, "cells": [][]int{{29, 12}, {30, 12}, {31, 12}}})
	before = bytes.Clone(current())
	checkScenery := func(report map[string]any, key string, others, count int) {
		t.Helper()
		rows, _ := report[key].([]any)
		if len(rows) != others+1 {
			t.Fatalf("%s lists %v", key, rows)
		}
		row, _ := rows[others].(map[string]any)
		if len(row) != 2 || row["kind"] != "Scenery" || row["count"] != float64(count) {
			t.Fatalf("%s scenery row is %v", key, row)
		}
	}
	only := tool("set", map[string]any{"at": "map", "width": 30, "height": 32})
	if text := only.Content[0].Text; !only.IsError || !strings.Contains(text, "trees and other scenery (2); crop removes them") || strings.Contains(text, "scenery cell") {
		t.Fatalf("cutting only scenery answers %q", text)
	}
	r = commandReport(t, must("set", map[string]any{"at": "map", "width": 16, "height": 16, "dry": true}))
	checkScenery(r, "outside", 3, 3)
	message, _ := r["message"].(string)
	if r["dry"] != true || !strings.Contains(message, "action ") || !strings.Contains(message, "trees and other scenery (3)") ||
		strings.Contains(message, "scenery cell") || !bytes.Equal(before, current()) {
		t.Fatalf("a dry shrink reports %v", r)
	}
	refused := tool("set", map[string]any{"at": "map", "width": 16, "height": 16})
	if !refused.IsError || !strings.Contains(refused.Content[0].Text, message) || !bytes.Equal(before, current()) {
		t.Fatalf("a shrink that leaves the drop zone outside answers error=%v %s", refused.IsError, refused.Content[0].Text)
	}
	if side := tool("set", map[string]any{"at": "map", "width": 300, "height": 16}); !side.IsError || !strings.Contains(side.Content[0].Text, "8 to 256") {
		t.Fatalf("a 300-cell side answers %s", side.Content[0].Text)
	}
	r = commandReport(t, must("set", map[string]any{"at": "map", "width": 16, "height": 16, "crop": true}))
	checkScenery(r, "removed", 4, 3)
	if gone := r["removed"].([]any); gone[3].(map[string]any)["kind"] != "Trigger" {
		t.Fatalf("crop reports %v", r)
	}
	must("undo", map[string]any{})
	if !bytes.Equal(before, current()) {
		t.Fatal("one undo does not give back the map crop changed")
	}

	hero, err := strconv.Atoi(heroDefault(t, must))
	if err != nil {
		t.Fatal(err)
	}
	must("add", map[string]any{"at": "Trigger", "name": "Near", "conditions": []any{map[string]any{"item": "c.heroarea", "params": []any{hero, []int{9, 9, 20, 20}}}}, "actions": []any{map[string]any{"item": "a.win"}}})
	before = bytes.Clone(current())
	dry, _, err := formHost(e).ResizeMap(ui.MapResize{Width: 22, Height: 32, Anchor: image.Pt(2, 1), Crop: true, Dry: true})
	if err != nil || len(dry.Stays) != 1 || dry.Stays[0].Kind != ui.KindCondition || dry.Flagged != 1 || !bytes.Equal(before, current()) {
		t.Fatalf("a dry crop of the area's left side answers %+v (%v)", dry, err)
	}
	r = commandReport(t, must("set", map[string]any{"at": "map", "width": 22, "height": 32, "anchor": "right", "crop": true}))
	if stays, _ := r["stays"].([]any); len(stays) != 1 || stays[0].(map[string]any)["kind"] != "Condition" {
		t.Fatalf("crop reports %v", r)
	}
	left := func() int64 {
		v, err := formHost(e).model.FieldValue(mapedit.KindCondition, dry.Stays[0].Index, "value1")
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if rows := ofRule(formHost(e).Report(), "script-cell"); left() != -1 || len(rows) != 1 || rows[0].Error || rows[0].Cell != image.Pt(-1, 9) {
		t.Fatalf("the area starts at column %d, the check says %+v", left(), rows)
	}
	must("set", map[string]any{"at": "map", "width": 32, "height": 32, "anchor": "right"})
	if rows := ofRule(formHost(e).Report(), "script-cell"); left() != 9 || len(rows) != 0 {
		t.Fatalf("after the pull back the area starts at column %d, the check says %+v", left(), rows)
	}
	must("undo", map[string]any{})
	must("undo", map[string]any{})
	if !bytes.Equal(before, current()) {
		t.Fatal("two undos do not give back the map with the area")
	}
}
