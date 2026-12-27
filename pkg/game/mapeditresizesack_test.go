package game

import (
	"testing"

	"againrom/pkg/mapedit"
)

// The resize judges a sack's new cell as add_record does: the border arm
// closes the new map's ring to it in the first game; the second game's
// sack row takes any cell on the map.
func TestResizeAdmitsASackAsTheAddDoes(t *testing.T) {
	e := agentEditor(t)
	_, must := editorMCP(t, e)
	must("add", map[string]any{"at": "map", "width": 64, "height": 64})
	first := formHost(e)
	d, err := secondTestInspector(t).Open(NewMapSource("64x64"))
	if err != nil {
		t.Fatal(err)
	}
	second := d.Edits.(*mapInspectionEdits)
	for _, c := range []struct {
		m    *mapedit.Editor
		cell mapedit.Cell
		want bool
	}{{first.model, mapedit.Cell{X: 30, Y: 44}, false}, {first.model, mapedit.Cell{X: 30, Y: 39}, true}, {second.model, mapedit.Cell{X: 30, Y: 44}, true}} {
		if got := resizeAdmits(c.m, mapedit.ResizeItem{Kind: mapedit.KindLoot, To: c.cell}, 48, 48); got != c.want {
			t.Errorf("format %d: a sack at %v on a 48 x 48 map admits %v", c.m.Format(), c.cell, got)
		}
	}
}
