package game

import (
	"bytes"
	"encoding/binary"
	"image"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

func TestSecondMapDeletesATriggerAndKeepsItsNodes(t *testing.T) {
	host := secondAuthorHost(t)
	for _, kind := range []ui.RecordKind{ui.KindTrigger, ui.KindAction, ui.KindCondition} {
		if _, err := host.AddRecord(ui.InspectionNewRecord{Kind: kind}); err != nil {
			t.Fatal(err)
		}
	}
	before := bytes.Clone(host.model.Bytes())
	if _, err := host.Delete(ui.KindTrigger, 0); err != nil {
		t.Fatalf("a deleted trigger: %v", err)
	}
	sc, _ := secondAuthorScript(t, host)
	if len(sc.Triggers) != 0 || len(sc.Actions) != 1 || len(sc.Conditions) != 1 {
		t.Fatalf("after the delete: %d triggers, %d actions, %d checks", len(sc.Triggers), len(sc.Actions), len(sc.Conditions))
	}
	after := host.model.Bytes()
	if got := binary.LittleEndian.Uint32(after[2*alm.RecordHeaderSize+0x28:]); got != 2 {
		t.Fatalf("the type-0 word +0x28 is %d, want 2", got)
	}
	if _, err := alm.OpenFormat(after, alm.SecondFormat); err != nil {
		t.Fatalf("the map does not reload: %v", err)
	}
	if _, err := host.Undo(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(host.model.Bytes(), before) {
		t.Fatal("undo did not restore the bytes")
	}
}

func TestSecondMapMovesCellRecords(t *testing.T) {
	raw, _ := secondCellRecordsMap()
	d, err := secondTestInspector(t).inspect(raw, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	for i, cell := range map[int]image.Point{0: {14, 15}, 1: {16, 17}} {
		if _, err := host.Move(ui.KindEnchantment, i, cell); err != nil {
			t.Fatalf("move of record %d: %v", i, err)
		}
		got := secondCellRecordFields(host, i)
		if got["triggerx"] != int64(cell.X) || got["triggery"] != int64(cell.Y) {
			t.Fatalf("record %d reads %v after the move to %v", i, got, cell)
		}
	}
	before := bytes.Clone(host.model.Bytes())
	_, err = host.Move(ui.KindEnchantment, 2, image.Pt(20, 20))
	if err == nil || !strings.Contains(err.Error(), `no enchantment field "triggerx"`) {
		t.Fatalf("a building caster moved or refused with another line: %v", err)
	}
	if !bytes.Equal(host.model.Bytes(), before) {
		t.Fatal("a refused move changed the bytes")
	}
}

func TestSecondMapReportsAnExtendedRecordUnderAlmName(t *testing.T) {
	b, err := alm.AppendScriptRecord(secondFixtureMap(), alm.ScriptRecord{Variables: 1}, alm.SecondFormat)
	if err != nil {
		t.Fatal(err)
	}
	x := secondTestInspector(t)
	model, err := mapedit.New(b)
	if err != nil {
		t.Fatal(err)
	}
	found := func(name string) bool {
		for _, r := range x.reportNamed(model, "second", name, nil, nil, nil) {
			if r.Rule == ruleExtendedName {
				return true
			}
			if r.Rule == ruleSkipped && r.Text != "" && bytes.Contains([]byte(r.Text), []byte(ruleExtendedName)) {
				t.Fatalf("the rule was skipped: %s", r.Text)
			}
		}
		return false
	}
	if !found("m.alm") || found("m.almx") {
		t.Fatal("extended-name: want a finding under .alm and none under .almx")
	}
}
