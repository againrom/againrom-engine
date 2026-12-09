package game

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// renumber moves a guest mission to a new number through the Missions
// page's number field: the row and the graph read the new number, as one
// undo step. A number another mission holds is refused and changes nothing,
// as is a global the mod does not declare.
func TestRenumberMovesAMissionAndRefusesATakenNumber(t *testing.T) {
	_, e, s, _ := graphEditFixture(t, "")
	tool, must := editorMCP(t, e)
	must("place_mission", map[string]any{"mission": "maps/detour.alm", "kind": "guest", "after": 20})
	start := modMissionsRead(t, must)
	from, _ := readRow(t, start, "detour")["number"].(float64)
	first, _ := readRow(t, start, "first")["number"].(float64)
	steps := len(s.undoWorkspace)
	report := commandReport(t, must("renumber", map[string]any{"kind": "mission", "from": from, "to": 25}))
	moved := modMissionsRead(t, must)
	if report["mission"] != "detour" || readRow(t, moved, "detour")["number"] != float64(25) || len(s.undoWorkspace) != steps+1 {
		t.Fatalf("renumber answers %v and leaves %v in %d steps", report, readRow(t, moved, "detour"), len(s.undoWorkspace)-steps)
	}
	if n, ok := graphMissionOf(s, "detour"); !ok || n.Number != 25 || slices.Equal(readGraphLines(t, start), readGraphLines(t, moved)) {
		t.Fatalf("the graph keeps the old number: %+v", n)
	}
	before := workspaceBytes(s.workspace)
	for _, args := range []map[string]any{
		{"kind": "mission", "from": 25, "to": first},
		{"kind": "mission", "from": 77, "to": 78},
		{"kind": "global", "from": 1001, "to": 1002},
	} {
		msg := toolError(t, tool("renumber", args))
		if msg == "" || !bytes.Equal(before, workspaceBytes(s.workspace)) || len(s.undoWorkspace) != steps+1 {
			t.Fatalf("renumber %v is refused with %q and changes the mod", args, msg)
		}
		if args["from"] == 77 && !strings.Contains(msg, "no mission number 77") {
			t.Fatalf("renumber of a number no mission holds is refused with %q", msg)
		}
	}
}
