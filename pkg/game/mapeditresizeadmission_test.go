package game

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

// resizeCounts is the record count of every kind a crop can remove.
func resizeCounts(m *mapedit.Editor) map[ui.RecordKind]int {
	out := map[ui.RecordKind]int{}
	for k, name := range resizeKinds {
		out[name] = m.Count(k)
	}
	return out
}

// removedByKind counts a resize report's removed rows by kind, a unit's
// stock as a sack.
func removedByKind(t *testing.T, r map[string]any) map[ui.RecordKind]int {
	t.Helper()
	out := map[ui.RecordKind]int{}
	rows, _ := r["removed"].([]any)
	for _, row := range rows {
		k := ui.RecordKind(row.(map[string]any)["kind"].(string))
		if k == ui.KindStock {
			k = ui.KindSack
		}
		out[k]++
	}
	return out
}

// A first-game shrink that puts a unit, a structure or a drop zone on the new
// ring is refused naming each; crop removes and names every record it takes.
func TestResizeMapRefusesWhatTheAddRefusesOnTheNewRing(t *testing.T) {
	e := agentEditor(t)
	tool, must := editorMCP(t, e)
	must("add", map[string]any{"at": "map", "width": 64, "height": 64})
	must("add", map[string]any{"at": "Unit", "x": 42, "y": 42, "values": map[string]any{"identity": 1}})
	must("add", map[string]any{"at": "Structure", "x": 40, "y": 20, "values": map[string]any{"kind": 5}})
	must("add", map[string]any{"at": "zones", "x": 44, "y": 30})
	refused := tool("set", map[string]any{"at": "map", "width": 48, "height": 48})
	if !refused.IsError {
		t.Fatalf("a shrink that puts records on the ring answers %s", refused.Content[0].Text)
	}
	for _, name := range []string{"unit 0 (42,42)", "structure 0 (40,20)", "(44,30)"} {
		if !strings.Contains(refused.Content[0].Text, name) {
			t.Fatalf("the refusal %q does not name %s", refused.Content[0].Text, name)
		}
	}
	host := formHost(e)
	before := resizeCounts(host.model)
	r := commandReport(t, must("set", map[string]any{"at": "map", "width": 48, "height": 48, "crop": true}))
	after, gone := resizeCounts(host.model), removedByKind(t, r)
	for k, n := range before {
		if n-after[k] != gone[k] {
			t.Errorf("crop takes %d of kind %s and names %d: %v", n-after[k], k, gone[k], r["removed"])
		}
	}
	m, err := host.model.Map()
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Units) != 0 || len(m.Objects) != 0 {
		t.Fatalf("after crop the map holds %d units and %d structures; removed %v", len(m.Units), len(m.Objects), r["removed"])
	}
}

// A second-game shrink that puts a structure at the new edge is refused
// naming it; crop removes and names it.
func TestResizeMapRefusesASecondGameStructureAtTheNewEdge(t *testing.T) {
	d, err := secondTestInspector(t).inspect(secondFixtureMap(), "records.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	next, err := host.AddRecord(ui.InspectionNewRecord{Kind: ui.KindStructure, Cell: image.Pt(20, 20), HasCell: true,
		Values: []ui.InspectionFieldValue{{Key: "kind", Value: 34}, {Key: "owner", Value: 2}}})
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("structure %d (20,20)", next.AddedRecord.Index)
	if _, _, err := host.ResizeMap(ui.MapResize{Width: 28, Height: 28}); err == nil || !strings.Contains(err.Error(), name) {
		t.Fatalf("a shrink that puts the structure at the edge answers %v", err)
	}
	structures := host.model.Count(mapedit.KindStructure)
	rep, _, err := host.ResizeMap(ui.MapResize{Width: 28, Height: 28, Crop: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(host.resizeNames(rep.Removed), name) || host.model.Count(mapedit.KindStructure) >= structures {
		t.Fatalf("crop removes %s", host.resizeNames(rep.Removed))
	}
}

// A crop through a trap area keeps the inside traps, still one set, and
// names exactly the records it removed.
func TestResizeMapCropKeepsTheInsideTrapsOfATrapSet(t *testing.T) {
	e := agentEditor(t)
	_, must := editorMCP(t, e)
	must("add", map[string]any{"at": "map", "width": 32, "height": 32})
	must("add", map[string]any{"at": "Enchantment", "area": []int{18, 10, 21, 10}, "values": map[string]any{"spell": 13, "power": 40}})
	host := formHost(e)
	before := resizeCounts(host.model)
	r := commandReport(t, must("set", map[string]any{"at": "map", "width": 20, "height": 32, "crop": true}))
	after, gone := resizeCounts(host.model), removedByKind(t, r)
	for k, n := range before {
		if n-after[k] != gone[k] {
			t.Errorf("crop takes %d of kind %s and names %d: %v", n-after[k], k, gone[k], r["removed"])
		}
	}
	if n := host.model.Count(mapedit.KindEnchantment); n != 2 || gone[ui.KindEnchantment] != 2 || len(host.model.SpellSet(0)) != 2 {
		t.Fatalf("crop leaves %d traps in a set of %d and names %v", n, len(host.model.SpellSet(0)), r["removed"])
	}
}
