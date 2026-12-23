package game

import (
	"bytes"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

// A variable typed with a number a condition's cell has takes another cell, so
// the condition's Delete leaves the variable as it is.
func TestScriptsListDeleteLeavesAVariableOfTheSameNumber(t *testing.T) {
	e, _ := openGoalMap(t, synth.ALM(synth.ALMOptions{Width: 32, Height: 32, Type7Payload: make([]byte, 12)}))
	scriptWindowAdd(t, e, "Condition")
	scriptWindowAdd(t, e, "Action")
	scriptWindowSet(t, e, "Action", 0, "value0", "0")
	scriptWindowSet(t, e, "Action", 0, "opcode", "3")
	_ = e.Key("scripts")
	closePalette(e)
	r, ok := treeMemberRect(e, "scripts", 0)
	trigClick(t, e, r, ok, "variable row")
	if e.Selected() >= -1 || len(e.PopupLines()) == 0 {
		t.Fatal("variable row did not open its read-only popup")
	}
	before := append([]byte(nil), e.Document().SourceBytes...)
	_ = e.Key("delete")
	if !bytes.Equal(before, e.Document().SourceBytes) {
		t.Fatal("read-only variable popup changed the map")
	}
	e.Select(recordOf(e.Document(), "Condition", 0), false)
	cell := e.Document().Script.Cells[0]
	if err := e.Key("delete"); err != nil || cell == 0 {
		t.Fatalf("Delete of the condition with variable 0 in cell %d: %v", cell, err)
	}
	if sc := e.Document().Script; len(sc.Conditions) != 0 || sc.Actions[0].VariableRegister != 0 || sc.Cells[0] != cell {
		t.Fatalf("after Delete: %d conditions, variable %d, cells %v", len(sc.Conditions), sc.Actions[0].VariableRegister, sc.Cells)
	}
}

func TestScriptsListHostVariableRegisters(t *testing.T) {
	for _, opcode := range []uint32{3, 8, 19} {
		for _, tag := range []uint32{0, 1, 5, 6, 7} {
			n := alm.ScriptNode{ID: 10, Opcode: opcode, Type: [10]uint32{4, tag}, Value: [10]uint32{77, 67}}
			sc := alm.Script{Actions: []alm.ScriptNode{n}}
			if opcode == 19 {
				sc = alm.Script{Conditions: []alm.ScriptNode{n}}
			}
			d := &ui.InspectionDocument{}
			inspectScript(d, &alm.Map{}, sc, scriptprofile.For(scriptprofile.OpsFirst, sc.Extended), func(s string) string { return s }, alm.PlayerNameText)
			nodes := d.Script.Actions
			if opcode == 19 {
				nodes = d.Script.Conditions
			}
			want := uint32(67)
			if tag == 0 {
				want = 0
			}
			if !nodes[0].AddressesVariable || nodes[0].VariableRegister != want {
				t.Fatalf("opcode=%d tag=%d: %+v, want register %d", opcode, tag, nodes[0], want)
			}
		}
	}
}
