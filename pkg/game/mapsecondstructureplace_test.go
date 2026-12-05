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
	if uint8(v.Objects[0].Kind) != 5 || v.Objects[0].Field0C != 0 ||
		binary.LittleEndian.Uint16(rec[alm.ObjectOwner:]) != 1 || binary.LittleEndian.Uint16(rec[alm.ObjectIdentity:]) < 1 {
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
}
