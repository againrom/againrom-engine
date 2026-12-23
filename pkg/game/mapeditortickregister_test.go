package game

import (
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mapedit"
)

// tickRegisterMap reads the variables 94 to 99, so the highest free variable
// is the one the script pass counts in, and holds an action that sets variable set.
func tickRegisterMap(t *testing.T, set uint32) []byte {
	t.Helper()
	var conditions []scriptNode
	for i := 0; i < 6; i++ {
		conditions = append(conditions, scriptNode{label: "read", opcode: 19, id: uint32(i + 1), values: []uint32{uint32(94 + i)}, tags: []uint32{kInt}})
	}
	conditions = append(conditions, scriptNode{label: "zero", opcode: 0x10002, id: 7, values: []uint32{0}, tags: []uint32{kInt}})
	actions := []scriptNode{
		{label: "set", opcode: 3, id: 1, values: []uint32{set, 1}, tags: []uint32{kInt, kInt}},
		{label: "win", opcode: 4, id: 2},
	}
	o := synth.ALMOptions{Width: 40, Height: 40, Type7Payload: goalScript(actions, conditions, []goalTrigger{
		{name: "Read", left: 1, right: 7, actions: []uint32{2}},
	})}
	return built(t, o, nil, nil).Bytes()
}

// Variable 93 counts the script passes, so a variable set there reads back as
// the pass count and not the value set. The editor never offers it as the new
// variable and refuses an action that sets it.
func TestScriptTickRegisterIsNotAVariableToSet(t *testing.T) {
	b := tickRegisterMap(t, 50)
	for _, l := range scriptAddLangs {
		e, _, _ := scriptAddEditor(t, l, b)
		if got := variableTarget(t, e); got != 89 {
			t.Errorf("%s: the new variable is %d, want 89", l.name, got)
		}
	}
	m, err := mapedit.New(tickRegisterMap(t, 93))
	if err != nil {
		t.Fatal(err)
	}
	if err := scriptVariableAllowed(m, numbersOf(m, nil), mapedit.KindAction, 0); err == nil {
		t.Error("an action setting variable 93 was allowed")
	}
	if err := scriptVariableAllowed(m, numbersOf(m, nil), mapedit.KindCondition, 5); err != nil {
		t.Errorf("a condition reading variable 99 was refused: %v", err)
	}
}
