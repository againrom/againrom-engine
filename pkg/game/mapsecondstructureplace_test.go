package game

import (
	"bytes"
	"encoding/binary"
	"image"
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

func TestSecondMapPaletteBuildsAPlainStructureFromTheRoster(t *testing.T) {
	x := secondTestInspector(t)
	d, err := x.Open(NewMapSource("48x40"))
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	for _, kind := range []int64{7, 0x22} {
		if _, err := host.AddStructure(image.Pt(10, 10), kind); err == nil {
			t.Fatalf("kind %d was placed", kind)
		}
	}
	if v, _ := host.model.Map(); len(v.Objects) != 0 {
		t.Fatalf("a refused kind left %d structures", len(v.Objects))
	}
	if _, err := host.AddStructure(image.Pt(10, 10), 5); err != nil {
		t.Fatal(err)
	}
	v, err := host.model.Map()
	if err != nil || len(v.Objects) != 1 {
		t.Fatalf("structures %d, %v", len(v.Objects), err)
	}
	rec, err := host.model.Record(mapedit.KindStructure, 0)
	if err != nil {
		t.Fatal(err)
	}
	if uint8(v.Objects[0].Kind) != 5 || v.Objects[0].Field0C != 100 ||
		binary.LittleEndian.Uint16(rec[alm.ObjectOwner:]) != 2 || binary.LittleEndian.Uint16(rec[alm.ObjectIdentity:]) < 1 {
		t.Fatalf("record %+v", v.Objects[0])
	}
	rows := findings(t, x, host.model, "new.alm")
	for _, rule := range []string{"structure-kind", "structure-overlap"} {
		if got := ofRule(rows, rule); len(got) != 0 {
			t.Fatalf("%s findings %+v", rule, got)
		}
	}
	target, err := host.SaveAs(filepath.Join(t.TempDir(), "new.alm"))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	again, err := x.inspect(saved, "new.alm")
	if err != nil {
		t.Fatal(err)
	}
	h2 := again.Edits.(*mapInspectionEdits)
	if h2.model.Format() != alm.SecondFormat {
		t.Fatal("reloaded format")
	}
	rec2, err := h2.model.Record(mapedit.KindStructure, 0)
	if err != nil || !bytes.Equal(rec, rec2) {
		t.Fatalf("reloaded %x, %v; want %x", rec2, err, rec)
	}
	if len(ofRule(findings(t, x, h2.model, "new.alm"), "structure-kind")) != 0 {
		t.Fatal("reloaded map has structure-kind findings")
	}

	// A building the map already holds with field0c 0 is the palette's
	// template: the copy takes field0c 100, the source keeps 0, and a bare
	// CloneRecord of the source keeps 0.
	raw := secondFixtureMap()
	fx := secondTestInspector(t)
	fd, err := fx.inspect(raw, "copy.alm")
	if err != nil {
		t.Fatal(err)
	}
	fh := fd.Edits.(*mapInspectionEdits)
	for _, set := range []struct {
		key   string
		value int64
	}{{"kind", 5}, {"field0c", 0}} {
		if _, err := fh.SetField(ui.KindStructure, 0, set.key, set.value); err != nil {
			t.Fatalf("set %s=%d: %v", set.key, set.value, err)
		}
	}
	before := fh.model.Bytes()
	if _, err := fh.AddStructure(image.Pt(20, 10), 5); err != nil {
		t.Fatal(err)
	}
	fv, err := fh.model.Map()
	if err != nil || len(fv.Objects) != 3 || fv.Objects[0].Field0C != 0 || fv.Objects[2].Field0C != 100 {
		t.Fatalf("field0c of the source and the copied building: %+v (%v)", fv, err)
	}
	if _, err := fh.Undo(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, fh.model.Bytes()) {
		t.Fatal("one Undo did not take back the copied building and its field0c")
	}
	if _, err := fh.Redo(); err != nil {
		t.Fatal(err)
	}
	if _, err := fh.model.CloneRecord(mapedit.KindStructure, 0, 20<<8|128, 20<<8|128); err != nil {
		t.Fatal(err)
	}
	fv, err = fh.model.Map()
	if err != nil || len(fv.Objects) != 4 || fv.Objects[0].Field0C != 0 || fv.Objects[3].Field0C != 0 {
		t.Fatalf("field0c after CloneRecord of the source: %+v (%v)", fv, err)
	}

	step := host.NewRecordStep(ui.InspectionNewRecord{Kind: ui.KindStructure, Values: []ui.InspectionFieldValue{{Key: "kind", Value: 5}}}, "placement")
	if step.Absent || step.Value != mapedit.FreshStructureWord {
		t.Fatalf("second-game placement step = %+v, want value %d", step, mapedit.FreshStructureWord)
	}
	ruined := ui.InspectionNewRecord{
		Kind:    ui.KindStructure,
		Cell:    image.Pt(20, 10),
		HasCell: true,
		Values: []ui.InspectionFieldValue{
			{Key: "kind", Value: 5},
			{Key: "owner", Value: 2},
			{Key: "placement", Value: 0},
		},
	}
	if err := host.CheckNewRecord(ruined, "placement"); err != nil {
		t.Fatalf("CheckNewRecord ruined structure: %v", err)
	}
	beforeRuined := host.model.Bytes()
	if _, err := host.AddRecord(ruined); err != nil {
		t.Fatalf("AddRecord ruined structure: %v", err)
	}
	v, err = host.model.Map()
	if err != nil || len(v.Objects) != 2 || v.Objects[1].Field0C != 0 {
		t.Fatalf("ruined structure field0c: %+v (%v)", v, err)
	}
	if _, err := host.Undo(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beforeRuined, host.model.Bytes()) {
		t.Fatal("one Undo did not restore the bytes after placing a ruined structure")
	}
}
