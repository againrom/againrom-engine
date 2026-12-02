package ui

import (
	"fmt"
	"strings"
	"testing"
)

// ownerGroupsEditor is the groups probe by owner where player 2 holds group 1
// too (unit 3), as player 1 does (units 0 and 1).
func ownerGroupsEditor(t *testing.T, bothHold bool) (*MapEditor, *groupsProbe) {
	t.Helper()
	e, p := groupsEditor(t)
	p.byOwner = true
	if bothHold {
		p.units[3].group = 1
	}
	if err := e.Open("map0"); err != nil {
		t.Fatal(err)
	}
	return e, p
}

// Ctrl+number puts a unit in its own owner's group, whether or not another
// owner holds the number.
func TestMapEditorOwnerGroupCtrlNumberPutsTheUnitInItsOwnersGroup(t *testing.T) {
	for _, both := range []bool{false, true} {
		e, p := ownerGroupsEditor(t, both)
		e.setSelection([]RecordRef{{"Unit", 4}})
		_ = e.Key("togroup1")
		if got := strings.Join(p.calls.lines, "|"); got != "SetUnitsGroup [{Unit 4}] 1" {
			t.Fatalf("player 2 holds group 1 = %v: Ctrl+1 wrote %q, note %q", both, got, e.selection.note)
		}
		if strings.Contains(e.selection.note, "skipped") {
			t.Fatalf("player 2 holds group 1 = %v: the note %q skips a unit of its own owner", both, e.selection.note)
		}
	}
}

// The number key selects the first owner's group, then the next owner's.
func TestMapEditorOwnerGroupNumberKeyCyclesTheOwners(t *testing.T) {
	e, _ := ownerGroupsEditor(t, true)
	var seen []string
	for range 3 {
		_ = e.Key("group1")
		seen = append(seen, fmt.Sprint(e.GroupMembers()))
	}
	if got := strings.Join(seen, " "); got != "[0 1] [3] [0 1]" {
		t.Fatalf("three presses of 1 chose %s, want player 1's group, player 2's, player 1's", got)
	}
	e, _ = groupsEditor(t)
	_ = e.Key("group1")
	_ = e.Key("group1")
	if got := fmt.Sprint(e.GroupMembers()); got != "[0 1]" {
		t.Fatalf("a first-game map: 1 twice chose %s", got)
	}
}

// The selection window counts a group by owner and number.
func TestMapEditorOwnerGroupSelectionWindowNamesBothOwnersGroups(t *testing.T) {
	e, _ := ownerGroupsEditor(t, true)
	e.setSelection([]RecordRef{{"Unit", 0}, {"Unit", 3}})
	s, ok := e.selectionSpec()
	if !ok {
		t.Fatal("no selection window")
	}
	if text := fmt.Sprintf("%+v", s); !strings.Contains(text, "1 (P1), 1 (P2)") {
		t.Fatalf("the selection window reads %s", text)
	}
}
