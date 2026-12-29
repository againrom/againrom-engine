package game

import (
	"encoding/binary"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/intmath"
	"againrom/pkg/itemvalue"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// The values our records state for a second-game save: the kill count, the
// hero's row, class and face, and an item's class, material and capacity.
func TestSecondGameRecordsStateTheirOwnValues(t *testing.T) {
	// A stored key word is a zero; a new town's Player stores zero with the key.
	player := sav.DocumentRecordData{Class: "Player", Values: []sav.DocumentValueData{
		{Name: "F48", Value: sav.UnkeyedZero}, {Name: "F4C"}, {Name: "F54"}}}
	if tally, err := savedPlayerTally(&player); err != nil || tally.Monsters != 0 {
		t.Fatalf("kills = %d, %v, want 0", tally.Monsters, err)
	}
	fixed, _ := nativeCityPlayerState(7)
	if got := binary.LittleEndian.Uint32(fixed[27:31]); got != sav.UnkeyedZero {
		t.Fatalf("new town F48 stored as %#x, want the key", got)
	}

	// A mage hero whose record names another row.
	humans := dbCollection{{}, companionHumansRow("ManMage_Staff", 1, 1), companionHumansRow("Start_MF", 2, 32), companionHumansRow("Start_MM", 3, 15)}
	table := readUnder(base.GameROM2, &mapload.Table{Humans: humans})
	hero := restoredMember(sav.Character{Class: "Human", Hero: true, DefRow: 1, TypeWord: 0x23, Face: 15}, data.BodyList{}, table, &RestoredParty{})
	if !hero.Mage || hero.FigureFace != 15 || hero.DefinitionRow != 3 {
		t.Fatalf("hero mage=%t face=%d row=%d, want a mage, face 15, row 3", hero.Mage, hero.FigureFace, hero.DefinitionRow)
	}
	if row := mapload.PartyHumanRow(hero, hero, table); row != 3 {
		t.Fatalf("written hero row %d, want 3", row)
	}

	partyRows := dbCollection{{}, companionHumansRow("Fighter_Hero", 10220, 7), companionHumansRow("NPC14_1", 1, 3)}
	second := readUnder(base.GameROM2, &mapload.Table{Humans: partyRows})
	first := readUnder(base.GameROM1, &mapload.Table{Humans: partyRows})
	for _, tc := range []struct {
		name       string
		table      *mapload.Table
		hero, hire bool
		typ        uint16
		female     bool
	}{
		{"companion", second, false, false, 0x22, true},
		{"hero", second, true, false, 0x24, true},
		{"hire", second, false, true, 0x22, true},
		{"first game hero", first, true, false, 0x22, false},
	} {
		c := sav.Character{Class: "Human", Hero: tc.hero, DefRow: 1, TypeWord: tc.typ, Basis: &sav.ActorBasis{Class: "Human"}}
		c.Basis.Human.TypeID, c.Basis.Human.Fighter = tc.typ, tc.typ == 0x22
		if tc.hire {
			c.DefRow, c.Name = 2, "NPC14_1"
		} else if !tc.hero {
			c.DisplayBacking = 22
		}
		m := restoredMember(c, data.BodyList{}, tc.table, &RestoredParty{})
		if m.Profile.Female != tc.female || m.Hired() != tc.hire {
			t.Errorf("%s: female=%v hired=%v, want %v %v", tc.name, m.Profile.Female, m.Hired(), tc.female, tc.hire)
		}
	}

	code := data.ComposeItemCode(2, 3, 1, 1)
	doc := sav.DocumentData{Objects: []sav.DocumentRecordData{{Class: "Armor", Values: []sav.DocumentValueData{
		{Name: "F40", Value: uint32(code)}, {Name: "T0C", Value: 1}, {Name: "F45"}, {Name: "F46"}, {Name: "F48"}}}}}
	items := &mapload.Table{Shapes: resumeRepairScale{rows: 8, index: -1}, Materials: resumeRepairScale{rows: 16, index: -1}}
	repairEquipmentRecords(&doc, items)
	want := map[string]uint32{"F45": uint32(code.C()), "F46": uint32(data.BaseMaterial(code.A())),
		"F48": uint32(intmath.Word(mapload.NewItemCapacity(code, items)))}
	for name, value := range want {
		if got, err := savedStructureValue(&doc.Objects[0], name); err != nil || got != value {
			t.Errorf("%s = %d, %v, want %d", name, got, err, value)
		}
	}
	if want["F45"] == 0 || want["F46"] == 0 {
		t.Fatalf("fixture item states no class or material: %v", want)
	}
}

// What an older SAVE of ours holds stays the player's: a wrong type word on a
// generated hero's own row, kills counted on top of the key, and an item's own
// stated record.
func TestOlderSaveValuesAreNotOverruled(t *testing.T) {
	humans := dbCollection{{}, companionHumansRow("PC_Fergard", 1, 3), companionHumansRow("PC_Reniesta", 2, 1)}
	table := &mapload.Table{Humans: humans}
	// The male fighter's word on the female mage's row.
	old := sav.Character{Class: "Human", Hero: true, DefRow: 2, TypeWord: 0x21, Face: 1}
	if dir, typed := savedHeroFigure(old, table); typed {
		t.Fatalf("type word of another hero's row believed: %s", dir)
	}
	old.TypeWord = 0x24
	if dir, typed := savedHeroFigure(old, table); !typed || dir != data.FigureDirFor(true, true) {
		t.Fatalf("own type word = %q %t", dir, typed)
	}

	if got := killCount(sav.UnkeyedZero + 125); got != 125 {
		t.Fatalf("kills counted on the key = %d, want 125", got)
	}

	// An item that states its record keeps it: the World holds the row to it.
	code := data.ComposeItemCode(2, 3, 1, 1)
	items := &mapload.Table{Shapes: resumeRepairScale{rows: 8, index: -1}, Materials: resumeRepairScale{rows: 16, index: -1}}
	value := sim.StackItem(sim.ItemInstance{Code: code.Word()}, 1)
	value.SourceEquipment.Class, value.WeightPresent = sim.SourceArmor, true
	value.NativeRecord = &sim.NativeItemRecord{Class: sim.SourceArmor}
	row, _, _, err := (&generatedDocumentBuilder{table: items}).constructedItem(value.Instance(), 1, 0)
	if err != nil || row.F45 != 0 || row.F46 != 0 || row.F48 != 0 {
		t.Fatalf("stated record became %d %d %d, %v", row.F45, row.F46, row.F48, err)
	}

	// A record the LOAD filled is still the one anchored for an item stating
	// none; an operand other than the code's is an edit.
	saved := sim.NativeItemRecord{Class: sim.SourceArmor}
	doc := &sav.DocumentData{}
	anchor := nativeItemAbsenceAnchor(doc, saved, 0)
	held := currentOwnedObject{NativeRecordAnchor: &anchor}
	item := sim.SavedItemObject{Value: value}
	filled := saved
	filled.F45, filled.F46, filled.F48 = uint8(code.C()), uint8(data.BaseMaterial(code.A())), 7
	if !anchoredAbsent(doc, item, filled, held) {
		t.Fatal("a filled record gives the item a record of its own")
	}
	filled.F46++
	if anchoredAbsent(doc, item, filled, held) {
		t.Fatal("an edited record is taken for the anchored one")
	}
}

func TestOnlyAnOlderEngineSaveStatesItemOperands(t *testing.T) {
	code := data.ComposeItemCode(2, 3, 1, 1)
	items := &mapload.Table{Shapes: resumeRepairScale{rows: 8, index: -1}, Materials: resumeRepairScale{rows: 16, index: -1}}
	doc := &sav.DocumentData{}
	if _, table, err := stateOlderItemRows(doc, items); err != nil || table != nil {
		t.Fatalf("a file with no engine state is stated: %v", err)
	}
	row := sim.SavedItemObject{Value: sim.StackItem(sim.ItemInstance{Code: code.Word()}, 1)}
	row.Value.SourceEquipment.Class = sim.SourceArmor
	if err := writeCurrentActions(doc, &currentActionData{Version: 1, Objects: []currentActionObject{{Item: &row}}}); err != nil {
		t.Fatal(err)
	}
	if stated, table, err := stateOlderItemRows(doc, items); err != nil || !stated || table == nil {
		t.Fatalf("an older SAVE is not stated: %t %v", stated, err)
	}
	a, err := readCurrentActions(doc)
	if err != nil || len(a.Objects) != 1 || a.Objects[0].Item.F46 != uint8(data.BaseMaterial(code.A())) {
		t.Fatalf("the kept item row is not stated: %v", err)
	}
	doc.Objects = []sav.DocumentRecordData{{Class: "Armor", Values: []sav.DocumentValueData{
		{Name: "F40", Value: uint32(code)}, {Name: "F45"}, {Name: "F46"}, {Name: "F48"}}}}
	if err := markKeptItemOperands(doc, items); err != nil {
		t.Fatal(err)
	}
	if _, table, err := stateOlderItemRows(doc, items); err != nil || table != nil {
		t.Fatalf("the World's own zeros would be stated: %v", err)
	}
}

// A file's zero item operands are saved back and the thing still stacks.
func TestFileZeroOperandsAreWrittenBack(t *testing.T) {
	code := data.ComposeItemCode(2, 3, 1, 1)
	items := &mapload.Table{Shapes: resumeRepairScale{rows: 8, index: -1}, Materials: resumeRepairScale{rows: 16, index: -1}}
	builder := &generatedDocumentBuilder{table: items}
	piece := sav.Piece{Class: "Armor", Code: code.Word(), Row: 1, Weight: 1, Loaded: itemvalue.Bytes(0).WithCodeless()}
	held := originalItemInstance(piece, nil)
	piece.Loaded = 0
	fresh := originalItemInstance(piece, nil)

	loaded, capacity := held.LoadedWord.Halves()
	if word, ok := itemvalue.Join(loaded, capacity); !ok || word != held.LoadedWord {
		t.Fatalf("the World's byte form loses the mark: %x %x", loaded, capacity)
	}
	for _, c := range []struct {
		item sim.ItemInstance
		zero bool
	}{{held, true}, {fresh, false}} {
		row, _, _, err := builder.constructedItem(c.item, 1, 0)
		if err != nil || (row.F45 == 0 && row.F46 == 0 && row.F48 == 0) != c.zero {
			t.Fatalf("codeless %t: record states %d %d %d, %v", c.zero, row.F45, row.F46, row.F48, err)
		}
	}
	if cells := sim.FoldItems([]sim.ItemInstance{held, fresh}); len(cells) != 1 || cells[0].Count != 2 {
		t.Fatalf("equal things lie in %d cells", len(cells))
	}
}
