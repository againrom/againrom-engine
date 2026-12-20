package sim

import "testing"

// ownOps are the opcodes an op table runs with the game's own rows.
func ownOps(t scriptOpTable) (check, instant map[int32]bool) {
	check, instant = map[int32]bool{}, map[int32]bool{}
	for op, row := range t.check {
		if row.own {
			check[op] = true
		}
	}
	for op, row := range t.instant {
		if row.own {
			instant[op] = true
		}
	}
	return check, instant
}

// TestScriptOpRowsAreTheSecondGameOps pins the op set the second game's rows
// cover, which is the one dispatch's whole second-game route, that the first
// game holds instant 36 alone, and that every check op a machine supports has
// a row.
func TestScriptOpRowsAreTheSecondGameOps(t *testing.T) {
	ownCheck, ownInstant := ownOps(newGameProfile(ScriptROM2).scriptOps)
	checkOps := []int32{
		ScriptCheckPlayerStructures, ScriptCheckCellObject,
		ScriptCheckScenario, ScriptCheckObjective, ScriptCheckCellEffect,
		ScriptCheckUnitEffect, ScriptCheckCentered,
	}
	for _, op := range checkOps {
		if !ownCheck[op] {
			t.Errorf("check op %d has no second-game row", op)
		}
	}
	if len(ownCheck) != len(checkOps) {
		t.Errorf("check rows = %d, want %d", len(ownCheck), len(checkOps))
	}
	instantOps := []int32{
		ScriptInstantCounter, ScriptInstantMessage, ScriptInstantSetScenario,
		ScriptInstantObjective, ScriptInstantDiagnostic, ScriptInstantTakeItemFromMap,
		ScriptInstantClearGroupActivity, ScriptInstantLose, ScriptInstantMoveItem,
		ScriptInstantRelocateUnit, ScriptInstantOutpostCountdown,
	}
	for _, op := range instantOps {
		if !ownInstant[op] {
			t.Errorf("instant op %d has no second-game row", op)
		}
	}
	if len(ownInstant) != len(instantOps) {
		t.Errorf("instant rows = %d, want %d", len(ownInstant), len(instantOps))
	}
	firstCheck, firstInstant := ownOps(newGameProfile(ScriptROM1).scriptOps)
	if len(firstCheck) != 0 || len(firstInstant) != 1 || !firstInstant[ScriptInstantObjective] {
		t.Errorf("first game holds script rows: %d checks, %d instants; want instant 36 alone", len(firstCheck), len(firstInstant))
	}
	for op := int32(0); op < 0x10000; op++ {
		if (scriptMachine{extended: true}).supportsCheck(op) && sharedCheckOps[op] == nil {
			t.Errorf("supported check op %d has no shared arm", op)
		}
	}
}
