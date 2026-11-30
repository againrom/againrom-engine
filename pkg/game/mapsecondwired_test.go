package game

import (
	"bytes"
	"encoding/binary"
	"image"
	"strings"
	"testing"

	"againrom/pkg/ui"
)

// The Add palette of a second-game map offers a message; adding one writes a
// section named event<N> into the mission text file and the new send-event
// action names it, so both read back.
func TestSecondMapAddsAMessageThroughTheEventText(t *testing.T) {
	host, _ := secondEventTextHost(t, eventTextFixture)
	offered := false
	for _, k := range host.AddKinds() {
		offered = offered || k == ui.KindMessage
	}
	if !offered {
		t.Fatalf("the Add palette offers %v, not a message", host.AddKinds())
	}
	d, err := host.AddRecord(ui.InspectionNewRecord{Kind: ui.KindMessage})
	if err != nil || d == nil {
		t.Fatalf("add a message: %v", err)
	}
	text := string(host.workspace.Pages["main/text/mission10.txt"])
	if !strings.Contains(text, "#event1\r\n") || !strings.HasPrefix(text, "#briefing\r\nGo north.\r\n#event5") {
		t.Fatalf("mission text after the add: %q", text)
	}
	sc, err := host.model.Map()
	if err != nil {
		t.Fatal(err)
	}
	script, err := sc.Script()
	if err != nil {
		t.Fatal(err)
	}
	if n := len(script.Actions); n != 2 || script.Actions[1].Value[0] != 1 {
		t.Fatalf("actions after the add: %d, the new one names event %d", n, script.Actions[len(script.Actions)-1].Value[0])
	}
}

// The record window of a second-game map applies a field and a move as one
// edit that one undo reverts; a placement is refused before the drop; the
// save names what it did not write.
func TestSecondMapRecordWindowPlacementAndSaveSeams(t *testing.T) {
	d, err := secondTestInspector(t).inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	set, ok := ui.Seam[ui.InspectionObjectSet](host)
	if !ok {
		t.Fatal("the object-set seam is off")
	}
	if _, ok := ui.Seam[ui.InspectionSaveNote](host); !ok {
		t.Fatal("the save-note seam is off")
	}
	before := bytes.Clone(host.model.Bytes())
	if _, err := set.SetObject(ui.KindUnit, 0, []ui.InspectionFieldValue{{Key: "owner", Value: 2}}, &image.Point{X: 20, Y: 20}); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(before, host.model.Bytes()) {
		t.Fatal("the edit changed nothing")
	}
	if _, err := host.Undo(); err != nil || !bytes.Equal(before, host.model.Bytes()) {
		t.Fatalf("one undo did not restore the bytes: %v", err)
	}
	check, ok := ui.Seam[ui.InspectionCellCheck](host)
	if !ok {
		t.Fatal("the cell-check seam is off")
	}
	if err := check.CheckObjectCell(ui.KindStructure, 0, image.Pt(3, 3)); err == nil {
		t.Fatal("a structure on the edge is not refused before the drop")
	}
	if err := check.CheckObjectCell(ui.KindStructure, 0, image.Pt(20, 20)); err != nil {
		t.Fatalf("an inner cell is refused: %v", err)
	}
	preview, ok := ui.Seam[ui.InspectionPlacementPreview](host)
	if !ok {
		t.Fatal("the placement-preview seam is off")
	}
	shown, err := preview.PreviewPlacement(ui.InspectionNewRecord{Kind: ui.KindStructure, Cell: image.Pt(3, 3), HasCell: true,
		Values: []ui.InspectionFieldValue{{Key: "kind", Value: 34}}})
	if err == nil || shown != nil {
		t.Fatalf("the preview of an edge placement gives a map %v, error %v", shown != nil, err)
	}
	if !bytes.Equal(before, host.model.Bytes()) {
		t.Fatal("a preview changed the map")
	}
}

// A new second-game record takes more than one value: the extra ones are set
// as fields once the add call is done.
func TestSecondMapNewRecordTakesManyValues(t *testing.T) {
	d, err := secondTestInspector(t).inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	d, err = host.AddRecord(ui.InspectionNewRecord{Kind: ui.KindStructure, Cell: image.Pt(20, 20), HasCell: true,
		Values: []ui.InspectionFieldValue{{Key: "kind", Value: 34}, {Key: "owner", Value: 2}}})
	if err != nil {
		t.Fatal(err)
	}
	owner, ok := fieldOfKey(host.Fields(ui.KindStructure, d.AddedRecord.Index), "owner")
	if !ok || owner.Value != 2 {
		t.Fatalf("the new structure's owner field is %+v", owner)
	}
}

// A second-game record keeps its key across an edit of another record, on a
// map of either file version, where a key counted by position would shift.
func TestSecondMapRecordKeysHoldAcrossEdits(t *testing.T) {
	for _, version := range []uint32{1300, 1600} {
		raw := secondFixtureMap()
		binary.LittleEndian.PutUint32(raw[16:], version)
		d, err := secondTestInspector(t).inspect(raw, "second.alm")
		if err != nil {
			t.Fatalf("version %d: %v", version, err)
		}
		host := d.Edits.(*mapInspectionEdits)
		key := recordByKind(t, d, ui.KindUnit, 1).Key
		after, err := host.Delete(ui.KindUnit, 0)
		if err != nil {
			t.Fatalf("version %d: %v", version, err)
		}
		if got := recordByKind(t, after, ui.KindUnit, 0).Key; got != key {
			t.Fatalf("version %d: the unit's key moved from %d to %d", version, key, got)
		}
	}
}
