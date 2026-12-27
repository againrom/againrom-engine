package game

import (
	"bytes"
	"strings"
	"testing"
)

// resize_map is one undo step: a grow at the centre moves the unit and the
// new map's and the added drop zone by the offset it reports and one undo
// gives back the map's bytes; a dry shrink to 16 x 16, all ring, lists the
// unit and both drop zones outside and changes nothing; the shrink itself is
// refused naming them; with crop each is removed and listed with the trigger
// a drop zone's removal takes, and one undo gives the map back.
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

	r = commandReport(t, must("set", map[string]any{"at": "map", "width": 16, "height": 16, "dry": true}))
	if out, _ := r["outside"].([]any); r["dry"] != true || len(out) != 3 || !bytes.Equal(before, current()) {
		t.Fatalf("a dry shrink reports %v", r)
	}
	refused := tool("set", map[string]any{"at": "map", "width": 16, "height": 16})
	if !refused.IsError || !strings.Contains(refused.Content[0].Text, "Action") || !bytes.Equal(before, current()) {
		t.Fatalf("a shrink that leaves the drop zone outside answers error=%v %s", refused.IsError, refused.Content[0].Text)
	}
	if side := tool("set", map[string]any{"at": "map", "width": 300, "height": 16}); !side.IsError || !strings.Contains(side.Content[0].Text, "8 to 256") {
		t.Fatalf("a 300-cell side answers %s", side.Content[0].Text)
	}
	r = commandReport(t, must("set", map[string]any{"at": "map", "width": 16, "height": 16, "crop": true}))
	if gone, _ := r["removed"].([]any); len(gone) != 4 || gone[3].(map[string]any)["kind"] != "Trigger" {
		t.Fatalf("crop reports %v", r)
	}
	must("undo", map[string]any{})
	if !bytes.Equal(before, current()) {
		t.Fatal("one undo does not give back the map crop changed")
	}
}
