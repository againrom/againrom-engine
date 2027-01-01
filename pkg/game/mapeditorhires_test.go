package game

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// The Hires list of the Towns page adds a row of a hire, edits its keys and
// takes each step back, and the file it saves reads as the edits; a value the
// game refuses changes nothing. On a hire of the game the fields of a mod's own
// hire are hidden, and a later row of an own hire does not say who he is.
func TestTheHiresListEditsTheRowsOfAHire(t *testing.T) {
	root := t.TempDir()
	writeInnMod(t, root, "inn", "# Inn rows.\n")
	dir := filepath.Join(root, "inn")
	s := innEditor(t, dir)
	steps := []*editorWorkspaceState{}
	set := func(key, value string) {
		t.Helper()
		steps = append(steps, s.workspace)
		setTowns(t, s, key, value)
	}
	has := func(prefix string) map[string]bool {
		out := map[string]bool{}
		for _, f := range s.WorkspaceFields(ui.ModTownsScope) {
			if key, ok := strings.CutPrefix(f.Key, prefix); ok {
				out[key] = true
			}
		}
		return out
	}
	set("add.hire", "3")
	set("hire.3.price", "100")
	set("hire.3.full", "")
	set("hire.3.from", "40")
	pageRefused(t, s, ui.ModTownsScope, "hire.3+40.price", "150%", "no price of its own")
	set("add.hire", "3")
	rows := hireRows(s.workspace.Project)
	if len(rows) != 2 || rows[0].Row.From != 40 || rows[1].Row.From <= 40 || rows[1].Row.Terms != rows[0].Row.Terms {
		t.Fatalf("the rows are %+v", rows)
	}
	if got := townsField(t, s, "hire.3+40.price"); got.TextValue != "100" {
		t.Fatalf("the price shows %q", got.TextValue)
	}
	for _, key := range mod.OfferKeys(town.HireTable) {
		if want := slices.Contains(gameHireKeys, key); key != mod.OffField && has("hire.3+40.")[key] != want {
			t.Errorf("a hire of the game has the field %s: %v", key, !want)
		}
	}
	for i := len(steps) - 1; i >= 0; i-- {
		if _, err := s.Undo(); err != nil || !bytes.Equal(workspaceBytes(s.workspace), workspaceBytes(steps[i])) {
			t.Fatalf("step %d is not taken back: %v", i, err)
		}
		if _, err := s.Redo(); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Undo(); err != nil {
			t.Fatal(err)
		}
	}
	for range steps {
		if _, err := s.Redo(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	_, saved, err := mod.ParseTowns("inn", mod.TownsFile, []byte(tree(t, dir)[mod.TownsFile]))
	if err != nil || len(saved) != 2 || !saved[0].Row.Equal(rows[0].Row) || !saved[1].Row.Equal(rows[1].Row) {
		t.Fatalf("the saved rows are %+v, %v", saved, err)
	}
	setTowns(t, s, "hire.3+40.drop", "")
	if rows = hireRows(s.workspace.Project); len(rows) != 1 {
		t.Fatalf("after the removal the rows are %+v", rows)
	}

	n := s.freeHireNumber(s.workspace)
	if !mapload.OwnHire(n) || n != modNumberStart("inn", mapload.FirstOwnHire, mapload.LastOwnHire) {
		t.Fatalf("the free number is %d", n)
	}
	first := town.OfferRow{Hire: n, Who: town.HireWho{Character: "guard"}, Accept: town.TalkDialogue{Name: "comes"}}
	later := town.OfferRow{Hire: n, From: 60, Talk: town.TalkDialogue{Name: "life"}}
	s.workspace.Project.Towns = append(s.workspace.Project.Towns, mod.OfferRecordOf(town.HireTable, first, false), mod.OfferRecordOf(town.HireTable, later, false))
	if s.freeHireNumber(s.workspace) == n {
		t.Fatalf("the number %d is offered twice", n)
	}
	own, next := has(townsOfferName(town.HireTable.Key(first))), has(townsOfferName(town.HireTable.Key(later)))
	for _, key := range mod.OfferKeys(town.HireTable) {
		if key != mod.OffField && (!own[key] || next[key] == slices.Contains(firstHireKeys, key)) {
			t.Errorf("the field %s: first row %v, later row %v", key, own[key], next[key])
		}
	}
}
