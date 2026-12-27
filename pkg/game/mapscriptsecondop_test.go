package game

import (
	"errors"
	"fmt"
	"image"
	"math"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

// secondNewNodes is the host of the fixture second-game map with one new
// check (65538, a number 0) and one new action (2, a number 1).
func secondNewNodes(t *testing.T) *mapInspectionEdits {
	t.Helper()
	host := secondAuthorHost(t)
	for _, kind := range []ui.RecordKind{ui.KindCondition, ui.KindAction} {
		if _, err := host.AddRecord(ui.InspectionNewRecord{Kind: kind}); err != nil {
			t.Fatalf("a new %v: %v", kind, err)
		}
	}
	return host
}

// A second-game node's operation changes as the trigger window sends it:
// the label, the slot types, the values, the operation last. Check 21 takes
// a type-9 identity of a type-4 object of the map (R2-ENGINE-1725); action
// 24 takes the vector 5, 6, 4, 1, 1: the caster's cell, the unit, the spell
// and the power (R2-ENGINE-1742). Both decode back as written, keep their id
// and zero in word +0x48 and the texts (R2-ENGINE-1728).
func TestSecondMapNodeOperationChangesToCheckAndActionOfTheClaims(t *testing.T) {
	host := secondNewNodes(t)
	check := []ui.InspectionFieldValue{{Key: "type0", Value: 9}, {Key: "value0", Value: 1}, {Key: "opcode", Value: 21}}
	if _, err := host.SetFields(ui.KindCondition, 0, check); err != nil {
		t.Fatalf("check 65538 to check 21: %v", err)
	}
	cast := []ui.InspectionFieldValue{{Key: "name", Text: true, TextValue: "Curse"},
		{Key: "type0", Value: 5}, {Key: "type1", Value: 6}, {Key: "type2", Value: 4}, {Key: "type3", Value: 1}, {Key: "type4", Value: 1},
		{Key: "value0", Value: 3}, {Key: "value1", Value: 4}, {Key: "value2", Value: 10001}, {Key: "value3", Value: 6}, {Key: "value4", Value: 100},
		{Key: "opcode", Value: 24}}
	if _, err := host.SetFields(ui.KindAction, 0, cast); err != nil {
		t.Fatalf("action 2 to action 24: %v", err)
	}
	sc, m := secondAuthorScript(t, host)
	c, a := sc.Conditions[0], sc.Actions[0]
	if c.Opcode != 21 || c.ID != 1 || c.Type != [10]uint32{9} || c.Value != [10]uint32{1} {
		t.Fatalf("the check reads %+v", c)
	}
	if a.Opcode != 24 || a.ID != 1 || a.Label != "Curse" || a.Type != [10]uint32{5, 6, 4, 1, 1} || a.Value != [10]uint32{3, 4, 10001, 6, 100} {
		t.Fatalf("the action reads %+v", a)
	}
	secondNewNodeZeroes(t, m, mapedit.KindCondition, 0)
	secondNewNodeZeroes(t, m, mapedit.KindAction, 0)

	before := string(host.model.Bytes())
	for _, c := range []struct {
		name   string
		kind   ui.RecordKind
		values []ui.InspectionFieldValue
	}{
		{"an object identity the map does not hold", ui.KindCondition, []ui.InspectionFieldValue{{Key: "value0", Value: 65535}}},
		{"a type vector that is not the signature", ui.KindAction, []ui.InspectionFieldValue{{Key: "type2", Value: 1}, {Key: "value2", Value: 7}, {Key: "opcode", Value: 21}}},
		{"a slot of a new type with no value", ui.KindCondition, []ui.InspectionFieldValue{{Key: "type0", Value: 4}, {Key: "opcode", Value: 5}}},
		{"an operation the table does not hold", ui.KindAction, []ui.InspectionFieldValue{{Key: "opcode", Value: 7}}},
	} {
		if _, err := host.SetFields(c.kind, 0, c.values); err == nil {
			t.Errorf("%s is written", c.name)
		}
	}
	if string(host.model.Bytes()) != before {
		t.Fatal("a refused operation change moved the map")
	}
}

// A second-game node does not change to an operation whose slots the table
// does not state, check 27 or check 65538: the change is refused in the
// second game's words and the map stays as it was. A node of such an
// operation left as it is still takes its label.
func TestSecondMapNodeOperationRefusesAnOperationWithNoStatedSlots(t *testing.T) {
	host := secondNewNodes(t)
	if _, err := host.SetFields(ui.KindCondition, 0, []ui.InspectionFieldValue{{Key: "type0", Value: 9}, {Key: "value0", Value: 1}, {Key: "opcode", Value: 21}}); err != nil {
		t.Fatalf("check 65538 to check 21: %v", err)
	}
	before := string(host.model.Bytes())
	for _, opcode := range []int64{27, 0x10002} {
		_, err := host.SetFields(ui.KindCondition, 0, []ui.InspectionFieldValue{{Key: "opcode", Value: opcode}})
		if want := fmt.Sprintf(host.inspector.word("editor.map.secondunstated"), opcode); err == nil || err.Error() != want {
			t.Errorf("check 21 to %d: %v, want %q", opcode, err, want)
		}
	}
	if string(host.model.Bytes()) != before {
		t.Fatal("a refused operation change moved the map")
	}
	fresh := secondNewNodes(t)
	if _, err := fresh.SetFields(ui.KindCondition, 0, []ui.InspectionFieldValue{{Key: "name", Text: true, TextValue: "Limit"}}); err != nil {
		t.Fatalf("the label of a check 65538: %v", err)
	}
	if sc, _ := secondAuthorScript(t, fresh); sc.Conditions[0].Opcode != 0x10002 || sc.Conditions[0].Label != "Limit" || sc.Conditions[0].Type != [10]uint32{1} {
		t.Fatalf("the check reads %+v", sc.Conditions[0])
	}
}

// A variable of action 3, action 8 or check 19 takes any number from 0 in the
// wizard and the trigger window: one past the second game's 1000 cells is
// written into a cell the game leaves alone, one below 0 is refused and the
// map stays as it was.
func TestSecondMapWizardGivesAVariableOfAnyNumberACell(t *testing.T) {
	host := secondNewNodes(t)
	limit := ui.WizardNode{Opcode: 0x10002, Types: [10]uint32{1}, Values: [10]uint32{0}}
	object := ui.WizardPair{Left: ui.WizardNode{Opcode: 21, Types: [10]uint32{9}, Values: [10]uint32{1}}, Right: limit, Cmp: 5}
	set := func(opcode, register uint32) ui.WizardNode {
		if opcode == 8 {
			return ui.WizardNode{Opcode: 8, Types: [10]uint32{1}, Values: [10]uint32{register}}
		}
		return ui.WizardNode{Opcode: opcode, Types: [10]uint32{1, 1}, Values: [10]uint32{register, 7}}
	}
	register := func(value uint32) ui.WizardPair {
		return ui.WizardPair{Left: ui.WizardNode{Opcode: 19, Types: [10]uint32{1}, Values: [10]uint32{value}}, Right: limit, Cmp: 5}
	}
	before := string(host.model.Bytes())
	minus3 := uint32(0xFFFFFFFD)
	_, err := host.WriteTrigger(ui.WizardTrigger{Index: -1, Name: "Register", Once: 1, Pairs: []ui.WizardPair{object}, Actions: []ui.WizardNode{set(3, minus3)}})
	if want := fmt.Sprintf(host.inspector.word("editor.variables.badnumber"), math.MaxInt32); err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("variable -3: %v, want %q", err, want)
	}
	if string(host.model.Bytes()) != before {
		t.Fatal("a refused number moved the map")
	}
	for i, c := range []struct {
		name string
		pair ui.WizardPair
		act  ui.WizardNode
	}{
		{"action 3 variable 5000", object, set(3, 5000)},
		{"action 8 variable 1000", object, set(8, 1000)},
		{"check 19 variable 4000", register(4000), set(3, 20)},
		{"variable 999", register(999), set(8, 999)},
	} {
		if _, err := host.WriteTrigger(ui.WizardTrigger{Index: -1, Name: "Register", Once: 1, Pairs: []ui.WizardPair{c.pair}, Actions: []ui.WizardNode{c.act}}); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if i == 0 {
			if _, err := host.SetFields(ui.KindAction, 0, []ui.InspectionFieldValue{{Key: "type1", Value: 1}, {Key: "value0", Value: 5000}, {Key: "value1", Value: 7}, {Key: "opcode", Value: 3}}); err != nil {
				t.Fatalf("the trigger window's action 3 variable 5000: %v", err)
			}
		}
	}
	_, cells := host.numbers().shown()
	for _, n := range []uint32{5000, 1000, 4000, 999} {
		if cell, ok := cells[n]; !ok || cell >= 900 {
			t.Errorf("variable %d stands in cell %d (%v)", n, cell, ok)
		}
	}
}

// A variable below the second game's 1000 registers is free; the first
// game's 100 do not hold it.
func TestVariableFreeReadsTheGivenProfile(t *testing.T) {
	sc := alm.Script{Extended: true}
	if !variableFree(sc, scriptprofile.Extended, nil, 90) {
		t.Fatal("counter reserved without an increment")
	}
	sc.Actions = []alm.ScriptNode{{Opcode: 1}}
	for cell, free := range map[uint32]bool{90: false, 91: true, 92: true, 93: false} {
		if variableFree(sc, scriptprofile.Extended, nil, cell) != free {
			t.Errorf("cell %d: want free %v", cell, free)
		}
	}
	if !variableFree(alm.Script{}, scriptprofile.Second, nil, 500) {
		t.Fatal("the second profile refuses cell 500")
	}
	if variableFree(alm.Script{}, scriptprofile.First, nil, 500) {
		t.Fatal("the first profile gives cell 500")
	}
}

// A box area on a second-format map takes the second format's register file:
// 100 checks fill the first game's file and the area still fits.
func TestSecondMapBoxAreaTakesTheSecondFormatRegisters(t *testing.T) {
	host := secondAuthorHost(t)
	for range 100 {
		if _, err := host.AddRecord(ui.InspectionNewRecord{Kind: ui.KindCondition}); err != nil {
			t.Fatalf("a new check: %v", err)
		}
	}
	if _, err := host.AddBoxArea(image.Rect(0, 0, 2, 2), -1); err != nil {
		t.Fatalf("a box area past the first game's 100 registers: %v", err)
	}
}

// A new check past the second game's 999 result registers before the pass
// count is refused in words naming 999, not the first game's 93, and asks to
// extend the script, whose record lifts the limit.
func TestSecondMapChecksFullNamesTheSecondGameLimit(t *testing.T) {
	host := secondAuthorHost(t)
	m, err := mapedit.New(host.model.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for i := range 1000 {
		rec, err := mapedit.NewScriptNode("", 0x10002, uint32(i+1), mapedit.ScriptParam{Type: 1})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := m.Place(mapedit.KindCondition, rec); err != nil {
			t.Fatal(err)
		}
	}
	d, err := secondTestInspector(t).inspect(m.Bytes(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	full := d.Edits.(*mapInspectionEdits)
	_, err = full.AddRecord(ui.InspectionNewRecord{Kind: ui.KindCondition})
	var need *ui.ScriptFormNeeded
	if want := fmt.Sprintf(full.inspector.word("editor.wizard.checksfull"), 999); !errors.As(err, &need) || need.Why != want {
		t.Fatalf("the 1001st check: %v, want %q", err, want)
	}
}
