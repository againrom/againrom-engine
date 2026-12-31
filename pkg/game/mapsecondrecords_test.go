package game

import (
	"encoding/binary"
	"image"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

// A modder makes the stock of a selected second-game Shop, sets a category's
// quantity bound and reads it back from the saved bytes; a unit is refused,
// and the stock is the Shop's type-11b entry.
func TestSecondShopStockIsMadeEditedAndReadBackAfterSave(t *testing.T) {
	x := secondTestInspector(t)
	d, err := x.inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	if _, ok := ui.Seam[ui.InspectionStock](host); !ok {
		t.Fatal("the stock seam is off on the second game's row")
	}
	e := ui.NewMapEditor(nil, nil, func(string) (*ui.InspectionDocument, error) { return d, nil })
	e.Layout(1280, 800)
	if err := e.Open("second.alm"); err != nil {
		t.Fatal(err)
	}
	tool, must := editorMCP(t, e)
	toolError(t, tool("add", map[string]any{"at": "Stock", "unit": 0}))
	must("add", map[string]any{"at": "Stock", "structure": 0})
	d = e.Document()
	for _, r := range d.Records {
		if r.Kind == ui.KindSection && r.Section == 11 && strings.Contains(r.Warning, "Unknown section") {
			t.Fatal(r.Warning)
		}
	}
	stock := recordByKind(t, d, ui.KindShopStock, 0)
	if stock.Kind != ui.KindShopStock || !stock.Kind.Fielded() {
		t.Fatalf("the new stock is listed as %+v", stock)
	}
	if _, err := host.SetField(ui.KindShopStock, 0, "quantity1", 7); err != nil {
		t.Fatal(err)
	}
	saved, err := host.model.SaveBytes()
	if err != nil {
		t.Fatal(err)
	}
	back, err := x.inspect(saved, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	quantity, ok := fieldOfKey(back.Edits.(*mapInspectionEdits).Fields(ui.KindShopStock, 0), "quantity1")
	if !ok || quantity.Value != 7 {
		t.Fatalf("the saved stock reads back %+v", quantity)
	}
	if _, err := back.Edits.(*mapInspectionEdits).Delete(ui.KindShopStock, 0); err != nil {
		t.Fatalf("the stock entry is not deleted: %v", err)
	}
}

// secondRuleMap is the second-game fixture after patch, which gets the raw
// bytes and the offset of each record's payload.
func secondRuleMap(t *testing.T, patch func(b []byte, payload func(uint32) int)) *mapedit.Editor {
	t.Helper()
	b := secondFixtureMap()
	patch(b, secondPayloads(b))
	m, err := mapedit.New(b)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// secondPayloads answers the offset of each record's payload in b, where the
// type-0 payload is longer than its header says.
func secondPayloads(b []byte) func(uint32) int {
	offsets := map[uint32]int{}
	off := alm.FileHeaderSize
	for n := binary.LittleEndian.Uint32(b[12:]); n > 0 && off+alm.RecordHeaderSize <= len(b); n-- {
		id := binary.LittleEndian.Uint32(b[off+alm.RecordTypeID:])
		offsets[id] = off + alm.RecordHeaderSize
		off += alm.RecordHeaderSize + int(alm.PayloadExtent(alm.SecondFormat, id, binary.LittleEndian.Uint32(b[off+alm.RecordPayloadSize:])))
	}
	return func(id uint32) int { return offsets[id] }
}

// The map check reads the second game's outcome of each admitted rule: a unit
// of an unresolved owner and a stock entry of no Shop are warnings, a
// structure of an unresolved owner stays, a unit in the band is tested at the
// cell the game moves it to, and a structure in the band is a warning.
func TestSecondMapCheckAdmitsFiveRulesWithTheGamesOutcome(t *testing.T) {
	x := secondTestInspector(t)
	cell := func(c uint32) uint32 { return c<<8 | 0x80 }
	le := binary.LittleEndian
	for _, c := range []struct {
		name, rule, kind, note string
		patch                  func(b []byte, payload func(uint32) int)
	}{
		{"damaged sacks", "sack-unreadable", "", x.word("editor.check.sack.unreadable"),
			func(b []byte, p func(uint32) int) { le.PutUint32(b[p(0)+alm.MetaLootCount:], 2) }},
		{"a unit of an unresolved owner", "unit-owner", "Unit", "skips the unit and still loads the map",
			func(b []byte, p func(uint32) int) { le.PutUint32(b[p(6)+alm.SecondUnitSize+alm.SecondUnitOwner:], 9) }},
		{"a structure of an unresolved owner", "owner-slot", "Structure", "keeps the structure",
			func(b []byte, p func(uint32) int) { le.PutUint16(b[p(4)+alm.ObjectOwner:], 9) }},
		{"a unit in the band on a cell it cannot enter", "unit-terrain", "Unit", "moves it to cell 8,10",
			func(b []byte, p func(uint32) int) {
				le.PutUint32(b[p(6)+alm.UnitX:], cell(3))
				b[p(3)+10*32+8] = 1
				// The other unit leaves the Shop's closed cell, which refuses it.
				le.PutUint32(b[p(6)+alm.SecondUnitSize+alm.UnitX:], cell(20))
			}},
		{"a structure in the band", "structure-border", "Structure", "refuses it",
			func(b []byte, p func(uint32) int) { le.PutUint32(b[p(4)+alm.ObjectX:], cell(3)) }},
	} {
		rows := ofRule(findings(t, x, secondRuleMap(t, c.patch), "second.alm"), c.rule)
		if len(rows) != 1 || rows[0].Error || rows[0].Kind != ui.RecordKind(c.kind) || !strings.Contains(rows[0].Text, c.note) {
			t.Errorf("%s: %s findings %+v, want one warning on a %s saying %q", c.name, c.rule, rows, c.kind, c.note)
		}
	}
	// A stock entry bound to no Shop, and one that repeats a Shop's id.
	d, err := x.inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	if _, err := host.AddStock(ui.RecordRef{Kind: ui.KindStructure, Index: 0}); err != nil {
		t.Fatal(err)
	}
	b := host.model.Bytes()
	if rows := ofRule(findings(t, x, host.model, "second.alm"), "stock-link"); len(rows) != 0 {
		t.Fatalf("a Shop's own stock is reported: %+v", rows)
	}
	le.PutUint32(b[secondPayloads(b)(11):], 999)
	loose, err := mapedit.New(b)
	if err != nil {
		t.Fatal(err)
	}
	rows := ofRule(findings(t, x, loose, "second.alm"), "stock-link")
	if len(rows) != 1 || rows[0].Error || rows[0].Kind != ui.KindShopStock || !strings.Contains(rows[0].Text, "no Shop") {
		t.Fatalf("stock-link findings %+v, want one warning on the entry", rows)
	}
	// Seventeen player rows are one more than a map may hold: an error here too.
	b = secondFixtureMap()
	at := secondPayloads(b)(alm.TypeGroups)
	le.PutUint32(b[secondPayloads(b)(0)+alm.MetaGroupCount:], 17)
	le.PutUint32(b[at-alm.RecordHeaderSize+alm.RecordPayloadSize:], 17*alm.GroupSize)
	many, err := mapedit.New(slices.Insert(b, at+2*alm.GroupSize, make([]byte, 15*alm.GroupSize)...))
	if err != nil {
		t.Fatal(err)
	}
	if rows := ofRule(findings(t, x, many, "second.alm"), "player-count"); len(rows) != 1 || !rows[0].Error || rows[0].Kind != ui.KindPlayer || rows[0].Index != 16 {
		t.Fatalf("player-count findings %+v, want one error on the seventeenth player", rows)
	}
	// The other rules stay off and the report names them.
	skipped := ofRule(findings(t, x, loose, "second.alm"), ruleSkipped)
	if len(skipped) != 1 {
		t.Fatalf("skipped notes %+v", skipped)
	}
	if !strings.Contains(skipped[0].Text, "message-overlap") {
		t.Errorf("rule message-overlap is not named as off: %q", skipped[0].Text)
	}
	for _, id := range []string{"mod-message-text", "sack-unreadable", "sack-duplicate", "drop-cell", "script-reference", "structure-overlap", "owner-slot", "unit-owner", "unit-terrain", "structure-border", "stock-link", "victory", ruleExtendedName, "player-count"} {
		if strings.Contains(skipped[0].Text, id) {
			t.Errorf("rule %s is named as off: %q", id, skipped[0].Text)
		}
	}
}

// A new second-game unit is refused in the 8-cell band the game moves a unit
// out of, and accepted inside it.
func TestSecondUnitAddIsRefusedInTheBand(t *testing.T) {
	x := secondTestInspector(t)
	d, err := x.inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	identity := int64(-1)
	for _, c := range host.NewRecordStep(ui.InspectionNewRecord{Kind: ui.KindUnit}, "identity").Choices {
		if _, ok := x.identityOf(c.Value); ok && identity < 0 {
			identity = c.Value
		}
	}
	if identity < 0 {
		t.Fatal("the unit palette lists no identity")
	}
	add := func(cell image.Point) error {
		_, err := host.AddRecord(ui.InspectionNewRecord{Kind: ui.KindUnit, Cell: cell, HasCell: true,
			Values: []ui.InspectionFieldValue{{Key: "identity", Value: identity}}})
		return err
	}
	if err := add(image.Pt(3, 3)); err == nil || !strings.Contains(err.Error(), "border ring") {
		t.Fatalf("a unit added in the band: %v", err)
	}
	if err := add(image.Pt(20, 20)); err != nil {
		t.Fatalf("a unit added inside the band: %v", err)
	}
}
