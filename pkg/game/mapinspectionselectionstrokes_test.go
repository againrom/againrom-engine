package game

import (
	"image"
	"testing"

	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

// Deleting selected traps takes their own strokes and no other.
func TestSelectionDeleteTakesOnlyTheSelectedStrokes(t *testing.T) {
	raw, _ := secondCellRecordsMap()
	x := secondTestInspector(t)
	d, err := x.inspect(raw, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	first := host.model.Count(mapedit.KindEnchantment)
	for _, box := range []image.Rectangle{image.Rect(8, 22, 10, 24), image.Rect(20, 22, 22, 24)} {
		r := trapAreaRequest(box)
		r.Values[1].Value = 5
		if _, err := host.AddRecord(r); err != nil {
			t.Fatal(err)
		}
	}
	for _, picked := range [][]int{{0, 1, 2, 3}, {1}} {
		refs := make([]ui.RecordRef, len(picked))
		for i, n := range picked {
			refs[i] = ui.RecordRef{Kind: ui.KindEnchantment, Index: first + n}
		}
		out, err := host.DeleteRecords(refs)
		if err != nil {
			t.Fatal(err)
		}
		if got := host.model.Count(mapedit.KindEnchantment); got != first+4 || len(out.Refusals) != 0 {
			t.Fatalf("picked %v: %d records stay, want %d; refusals %v", picked, got, first+4, out.Refusals)
		}
		if want := selectionNote(x.word("editor.selection.deleted"), 4, 4, nil); out.Note != want {
			t.Fatalf("picked %v: note %q, want %q", picked, out.Note, want)
		}
		if got, err := host.model.FieldValue(mapedit.KindEnchantment, first, "triggerx"); err != nil || got != 20 {
			t.Fatalf("picked %v: the other stroke starts at x %d, %v", picked, got, err)
		}
		if _, err := host.Undo(); err != nil {
			t.Fatal(err)
		}
	}
}
