package game

import (
	"image"
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

func secondHost(t *testing.T) (*MapInspector, *mapInspectionEdits) {
	t.Helper()
	x := secondTestInspector(t)
	d, err := x.inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	return x, d.Edits.(*mapInspectionEdits)
}

// The second game's Add unit asks the owner among the roster's slots, asks the
// group, and writes the owner the player gave.
func TestSecondUnitAddAsksTheOwnerAndWritesIt(t *testing.T) {
	x, host := secondHost(t)
	identity := int64(-1)
	for _, c := range host.NewRecordStep(ui.InspectionNewRecord{Kind: ui.KindUnit}, "identity").Choices {
		if _, ok := x.identityOf(c.Value); ok && identity < 0 {
			identity = c.Value
		}
	}
	if identity < 0 {
		t.Fatal("the unit palette lists no identity")
	}
	r := ui.InspectionNewRecord{Kind: ui.KindUnit, Values: []ui.InspectionFieldValue{{Key: "identity", Value: identity}}}
	step := host.NewRecordStep(r, "owner")
	if step.Absent || len(step.Choices) != 2 {
		t.Fatalf("the owner step is %+v, want a choice of the two roster slots", step)
	}
	if host.NewRecordStep(r, "group").Absent {
		t.Fatal("the group step is off for a second-game unit")
	}
	r.Cell, r.HasCell = image.Pt(20, 20), true
	r.Values = append(r.Values, ui.InspectionFieldValue{Key: "owner", Value: 9})
	if err := host.CheckNewRecord(r, "owner"); err == nil {
		t.Fatal("an owner outside the roster was accepted")
	}
	// The template's default owner is slot 2; the chosen slot 1 differs.
	r.Values[1].Value = 1
	before := host.model.Count(mapedit.KindUnit)
	if _, err := host.AddRecord(r); err != nil {
		t.Fatal(err)
	}
	if got := host.model.Count(mapedit.KindUnit); got != before+1 {
		t.Fatalf("units %d, want %d", got, before+1)
	}
	if owner, err := host.model.FieldValue(mapedit.KindUnit, before, "owner"); err != nil || owner != 1 {
		t.Fatalf("the new unit's owner is %d, %v; want 1", owner, err)
	}
}

// The second game's unit window shows the bag with its recipe rows, adds an item
// to a unit that has no sack, edits, duplicates and removes it, and the saved map holds
// the sack record and the link from the unit.
func TestSecondUnitWindowEditsTheSackAndTheSavedMapHoldsIt(t *testing.T) {
	_, host := secondHost(t)
	const unit = 0
	keys := func() []string {
		var out []string
		for _, f := range host.Fields(ui.KindUnit, unit) {
			out = append(out, f.Key)
		}
		return out
	}
	if !slices.Contains(keys(), "carryadd") {
		t.Fatalf("the unit window has no bag row: %v", keys())
	}
	if _, err := host.SetFields(ui.KindUnit, unit, []ui.InspectionFieldValue{{Key: "carryadd", Value: 0x0102}}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(keys(), "carry1") || !slices.Contains(keys(), "carryrecipe1") {
		t.Fatalf("the bag shows %v after the add", keys())
	}
	if _, err := host.SetFields(ui.KindUnit, unit, []ui.InspectionFieldValue{{Key: "carryadd", Value: 0x0104}}); err != nil {
		t.Fatal(err)
	}
	if _, err := host.SetFields(ui.KindUnit, unit, []ui.InspectionFieldValue{{Key: "carry1", Value: 0x0104}, {Key: "carry2", Value: 0}}); err != nil {
		t.Fatal(err)
	}
	if _, err := host.SetFields(ui.KindUnit, unit, []ui.InspectionFieldValue{{Key: "carry1", Value: -1}}); err != nil {
		t.Fatal(err)
	}
	if _, err := host.SetFields(ui.KindUnit, unit, []ui.InspectionFieldValue{{Key: "carry2", Value: 0}}); err != nil {
		t.Fatal(err)
	}
	saved, err := host.model.SaveBytes()
	if err != nil {
		t.Fatal(err)
	}
	e, err := mapedit.New(saved)
	if err != nil {
		t.Fatal(err)
	}
	view, err := e.Map()
	if err != nil {
		t.Fatal(err)
	}
	loot, err := view.Loot()
	if err != nil {
		t.Fatal(err)
	}
	stock, err := e.UnitStock(unit)
	if err != nil || stock != 1 || len(loot.Records) != 2 {
		t.Fatalf("the saved map holds %d sacks and the unit's is %d, %v; want 2 and 1", len(loot.Records), stock, err)
	}
	rec := loot.Records[stock]
	if rec.Owner != uint32(view.Units[unit].UnitID) || len(rec.Elements) != 1 || rec.Elements[0].ItemCode() != 0x0104 {
		t.Fatalf("the unit's sack holds owner %d and %d items, first %#x", rec.Owner, len(rec.Elements), rec.Elements[0].ItemCode())
	}
}

func TestSecondAreaMoveKeepsTreesAcrossTheEdgeRing(t *testing.T) {
	_, host, _ := secondBrushHost(t)
	before := host.model.Bytes()
	box := image.Rect(8, 12, 10, 14)
	if _, err := host.MoveArea(nil, box, image.Pt(-1, 0)); err == nil {
		t.Fatal("moving trees into the edge ring was accepted")
	}
	if _, err := host.MoveArea(nil, box.Add(image.Pt(-1, 0)), image.Pt(1, 0)); err == nil {
		t.Fatal("moving trees out of the edge ring was accepted")
	}
	if !slices.Equal(host.model.Bytes(), before) || host.CanUndo() {
		t.Fatal("a refused move changed the map or its history")
	}
}

// The second game offers the area copy, and its paste writes no height or
// object byte into the edge ring and carries the object bytes it holds.
func TestSecondAreaCopyPastesBesideTheEdgeRing(t *testing.T) {
	_, host := secondHost(t)
	if !host.Offers(reflect.TypeFor[ui.InspectionAreaCopy]()) {
		t.Fatal("the second game's row has no area copy seam")
	}
	if _, err := host.model.PastePatch(mapedit.Patch{W: 4, H: 4, Tiles: make([]uint16, 16), Heights: slices.Repeat([]byte{7}, 16)}, mapedit.Cell{X: 12, Y: 12}); err != nil {
		t.Fatal(err)
	}
	clip, _, err := host.CopyArea(nil, image.Rect(12, 12, 16, 16))
	if err != nil {
		t.Fatal(err)
	}
	edit, err := host.PasteRecords(clip, image.Pt(6, 12))
	if err != nil {
		t.Fatal(err)
	}
	if edit.Doc == nil {
		t.Fatal("the paste changed nothing")
	}
	// A move of the area carries its records and leaves the object plane as it stood.
	before, err := host.model.CopyPatch(0, 0, 32, 32)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := host.MoveArea([]ui.RecordRef{{Kind: ui.KindUnit, Index: 1}}, image.Rect(12, 12, 16, 16), image.Pt(2, 0)); err != nil {
		t.Fatal(err)
	}
	if x, _, err := host.model.Position(mapedit.KindUnit, 1); err != nil || x>>8 != 16 {
		t.Fatalf("the moved unit stands at cell x=%d, %v; want 16", x>>8, err)
	}
	after, err := host.model.CopyPatch(0, 0, 32, 32)
	if err != nil || !slices.Equal(after.Objects, before.Objects) || !slices.Equal(after.Heights, before.Heights) {
		t.Fatalf("the area move changed the object or height plane: %v", err)
	}
	// The ring is x 0..7 and 24..31 on this 32-cell map.
	got, err := host.model.CopyPatch(4, 12, 8, 4)
	if err != nil {
		t.Fatal(err)
	}
	for i, h := range got.Heights {
		x := 4 + i%8
		if x < 8 && h != 0 || x >= 8 && x < 10 && h != 7 {
			t.Fatalf("cell x=%d holds height %d after the paste", x, h)
		}
	}

	// The area copy, move and delete also take a cell spell record: the row's
	// moves list holds it, as the first game's placed kinds do there.
	raw, _ := secondCellRecordsMap()
	x := secondTestInspector(t)
	d, err := x.inspect(raw, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	spells := d.Edits.(*mapInspectionEdits)
	if !spells.SelectionTakes(ui.KindEnchantment) {
		t.Fatal("the second game's selection refuses a cell spell record")
	}
	spellClip, _, err := spells.CopyArea([]ui.RecordRef{{Kind: ui.KindEnchantment, Index: 0}}, image.Rect(8, 8, 12, 12))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := spells.PasteRecords(spellClip, image.Pt(20, 20)); err != nil {
		t.Fatal(err)
	}
	if got := spells.model.Count(mapedit.KindEnchantment); got != 5 {
		t.Fatalf("the pasted map holds %d cell spell records, want 5", got)
	}
	if x, err := spells.model.FieldValue(mapedit.KindEnchantment, 4, "triggerx"); err != nil || x != 22 {
		t.Fatalf("the pasted trap is at x %d, %v; want 22", x, err)
	}
	if _, err := spells.MoveRecords([]ui.RecordRef{{Kind: ui.KindEnchantment, Index: 0}}, image.Pt(1, 0)); err != nil {
		t.Fatal(err)
	}
	if x, err := spells.model.FieldValue(mapedit.KindEnchantment, 0, "triggerx"); err != nil || x != 11 {
		t.Fatalf("the moved trap is at x %d, %v; want 11", x, err)
	}
	if _, err := spells.DeleteRecords([]ui.RecordRef{{Kind: ui.KindEnchantment, Index: 4}}); err != nil {
		t.Fatal(err)
	}
	if got := spells.model.Count(mapedit.KindEnchantment); got != 4 {
		t.Fatalf("after the delete the map holds %d cell spell records, want 4", got)
	}
}
