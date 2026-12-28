package game

import (
	"bytes"
	"encoding/binary"
	"image"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// The panel shows the mode, start and sides with their notes; bit 0x10 joins
// no side (R2-ENGINE-2651, R2-ENGINE-2650, R2-ENGINE-2652).
func TestSecondMapPanelShowsModeStartAndSides(t *testing.T) {
	relations := func(toOne, toZero uint16) *mapInspectionEdits {
		t.Helper()
		b := secondFixtureMap()
		at := secondPayloads(b)
		le := binary.LittleEndian
		le.PutUint32(b[at(0)+0x84:], 4)
		le.PutUint16(b[at(5)+alm.GroupRelations+2:], toOne)
		le.PutUint16(b[at(5)+alm.GroupSize+alm.GroupRelations:], toZero)
		d, err := secondTestInspector(t).inspect(b, "second.alm")
		if err != nil {
			t.Fatal(err)
		}
		return d.Edits.(*mapInspectionEdits)
	}
	host := relations(18, 2)
	f := host.MapFacts()
	if f.NoMode || f.NoStart || f.NoSides || f.Mode != 4 {
		t.Errorf("mode and start lines %+v, want both shown with mode 4", f)
	}
	// The mode is a choice, and writing it changes dword 0x84 alone.
	before := host.model.Bytes()
	if !slices.ContainsFunc(host.metadataFields(), func(f ui.InspectionField) bool { return f.Key == ui.ModeFieldKey && len(f.Choices) == 2 }) {
		t.Error("the mode is not a field of the map")
	}
	if _, err := host.setMapMetadata(ui.ModeFieldKey, "1"); err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(before[secondPayloads(before)(0)+0x84:], 1)
	if after := host.model.Bytes(); !bytes.Equal(before, after) || host.MapFacts().Mode != 1 {
		t.Error("the mode choice wrote other bytes than dword 0x84")
	}
	if !strings.Contains(f.ModeNote, "Above 1") || !strings.Contains(f.StartNote, "action 65538") || !strings.Contains(f.SidesNote, "0x10") {
		t.Errorf("notes %q, %q, %q", f.ModeNote, f.StartNote, f.SidesNote)
	}
	if f.Sides != 1 {
		t.Errorf("two players that both carry bit 2 are %d sides, want 1", f.Sides)
	}
	if f := relations(16, 2).MapFacts(); f.Sides != 2 {
		t.Errorf("vision without an alliance is %d sides, want 2", f.Sides)
	}
	if f := relations(18, 16).MapFacts(); f.Sides != 2 {
		t.Errorf("an alliance one way is %d sides, want 2", f.Sides)
	}
}

// A first-game panel has no notes and joins sides on the word 2 alone.
func TestFirstMapPanelHasNoSecondGameNotes(t *testing.T) {
	e, _ := openGoalMap(t, armlessMap(t))
	f := e.Document().Edits.(*mapInspectionEdits).MapFacts()
	if f.ModeNote != "" || f.StartNote != "" || f.SidesNote != "" {
		t.Errorf("first-game panel facts %+v", f)
	}
	g := func(rel ...uint16) alm.Group {
		var x alm.Group
		copy(x.Relation[:], rel)
		return x
	}
	row := editRows[alm.FirstFormat]
	if got := mapSides([]alm.Group{g(2, 18), g(18, 2)}, row.allyKeep, row.allyIs); got != 2 {
		t.Errorf("first-game word 18 joins a side: %d sides, want 2", got)
	}
}

// The drop tool is offered and the report names a map with no start
// (R2-ENGINE-2650).
func TestSecondMapOffersTheDropZonesAndReportsNoStart(t *testing.T) {
	x := secondTestInspector(t)
	host := secondArcHost(t)
	if _, ok := ui.Seam[ui.InspectionDropZones](host); !ok {
		t.Fatal("the drop tool is not offered on a second-game map")
	}
	rows := ofRule(findings(t, x, host.model, "second.alm"), ui.RuleDropCell)
	if len(rows) != 1 || rows[0].Error || !strings.Contains(rows[0].Text, "no start point") || !strings.Contains(rows[0].Text, "action 65538") {
		t.Fatalf("drop-cell findings %+v, want one warning with the list's source", rows)
	}
	drop := image.Pt(12, 14)
	if _, err := host.AddDropZone(drop); err != nil {
		t.Fatal(err)
	}
	cells := mapload.DropCells(hostMap(t, host))
	if len(cells) != 1 || cells[0] != (mapload.Cell{X: 12, Y: 14}) {
		t.Fatalf("drop cells %v, want the added one", cells)
	}
	if f := host.MapFacts(); len(f.Drops) != 1 || f.Drops[0] != drop {
		t.Errorf("panel drops %v", f.Drops)
	}
	if goals := host.DropGoals(); len(goals) != 1 || goals[0].Cell != drop {
		t.Errorf("drop rows %+v", goals)
	}
	if rows := ofRule(findings(t, x, host.model, "second.alm"), ui.RuleDropCell); len(rows) != 0 {
		t.Errorf("mission start admits the hero on the open shop cell %v, got findings %+v", drop, rows)
	}
	if _, err := host.AddDropZone(image.Pt(0, 9)); err == nil {
		t.Error("a drop cell with a zero coordinate is accepted: the placement then draws the random cell")
	}
}

func hostMap(t *testing.T, host *mapInspectionEdits) *alm.Map {
	t.Helper()
	m, err := host.model.Map()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// Two sacks on one cell are reported with the stage's condition
// (R2-ENGINE-2655).
func TestSecondMapReportsTwoSacksOnOneCell(t *testing.T) {
	x := secondTestInspector(t)
	host := secondArcHost(t)
	if rows := ofRule(findings(t, x, host.model, "second.alm"), "sack-duplicate"); len(rows) != 0 {
		t.Fatalf("one sack is reported: %+v", rows)
	}
	px, py, err := host.model.Position(mapedit.KindLoot, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := host.model.CloneRecord(mapedit.KindLoot, 0, px, py); err != nil {
		t.Fatal(err)
	}
	rows := ofRule(findings(t, x, host.model, "second.alm"), "sack-duplicate")
	if len(rows) != 1 || rows[0].Error || rows[0].Kind != ui.KindSack || !strings.Contains(rows[0].Text, "merges them into one") ||
		!strings.Contains(rows[0].Text, "mode word is 1 or less") {
		t.Fatalf("sack-duplicate findings %+v, want one warning with the stage's condition", rows)
	}
}

// A structure win arm needs word +0x42 above 0 after the load: a Shop kind
// keeps it at word 0x0c 0, a Building-arm kind does not (R2-ENGINE-2656).
func TestSecondMapWinArmOnAStructure(t *testing.T) {
	x := secondTestInspector(t)
	buildings := x.table.Buildings.(dbCollection)
	wide := make(dbCollection, 100)
	copy(wide, buildings)
	wide[0x5d] = dbEntry{name: "Shop 93", params: []int32{3, 3, 4, 500, 447, 511}}
	x.table.Buildings = wide
	b := secondFixtureMap()
	at := secondPayloads(b)
	le := binary.LittleEndian
	st := at(4)
	le.PutUint32(b[st+alm.ObjectKind:], 0x5d)
	le.PutUint16(b[st+alm.ObjectPlacement:], 0)
	d, err := x.inspect(b, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	win := goalIndex(t, host.Goals(), "Win", "structure")
	if _, err := host.SetGoalTarget(win, ui.KindStructure, 0); err != nil {
		t.Fatalf("a Shop kind with word 0x0c at 0 keeps its health, and the arm is refused: %v", err)
	}
	sc, _ := secondArcScript(t, host)
	var armed bool
	for _, n := range sc.Conditions {
		armed = armed || n.Opcode == 21 && n.Type[0] == 9 && n.Value[0] == 1
	}
	if !armed {
		t.Fatalf("no check 21 on structure 1: %+v", sc.Conditions)
	}
	// A Building-arm kind with word 0x0c at 0 starts with word +0x42 at 0.
	le.PutUint32(b[st+alm.ObjectKind:], 5)
	d, err = x.inspect(b, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host = d.Edits.(*mapInspectionEdits)
	win = goalIndex(t, host.Goals(), "Win", "structure")
	if _, err := host.SetGoalTarget(win, ui.KindStructure, 0); err == nil || !strings.Contains(err.Error(), "no health") {
		t.Fatalf("a Building-arm kind with word 0x0c at 0 is armed: %v", err)
	}
	le.PutUint16(b[st+alm.ObjectPlacement:], 7)
	d, err = x.inspect(b, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host = d.Edits.(*mapInspectionEdits)
	if _, err := host.SetGoalTarget(goalIndex(t, host.Goals(), "Win", "structure"), ui.KindStructure, 0); err != nil {
		t.Fatalf("a Building-arm kind with a nonzero word 0x0c is refused: %v", err)
	}
}

// A second-game map with no unit takes a new one; its words 0x0a and 0x20 are
// 0 and read back so after a save (R2-ENGINE-2653, Medium).
func TestSecondMapWithNoUnitTakesANewUnitWithZeroWords(t *testing.T) {
	x, host := secondHostWithRows(t)
	for host.model.Count(mapedit.KindUnit) > 0 {
		if err := host.model.Delete(mapedit.KindUnit, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := host.AddUnitIdentity(image.Pt(20, 20), secondIdentityOf(t, x, host, "Goblin_Axe")); err != nil {
		t.Fatalf("a map with no unit refused a new one: %v", err)
	}
	saved, err := host.model.SaveBytes()
	if err != nil {
		t.Fatal(err)
	}
	d, err := x.inspect(saved, "saved.alm")
	if err != nil {
		t.Fatal(err)
	}
	reloaded := d.Edits.(*mapInspectionEdits).model
	if n := reloaded.Count(mapedit.KindUnit); n != 1 {
		t.Fatalf("the saved map holds %d units, want 1", n)
	}
	for key, want := range map[string]int64{"field0a": 0, "field20": 0, "definition": 602, "field08": 9} {
		if got, err := reloaded.FieldValue(mapedit.KindUnit, 0, key); err != nil || got != want {
			t.Errorf("reloaded %s = %d, %v; want %d", key, got, err, want)
		}
	}
}
