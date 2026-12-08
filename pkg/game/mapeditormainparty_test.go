package game

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/ui"
)

// missionPageField is the Missions page's field key of the chosen row.
func missionPageField(t *testing.T, s *mapInspectionEdits, key string) (ui.InspectionField, bool) {
	t.Helper()
	for _, f := range s.WorkspaceFields("package") {
		if f.Key == key {
			return f, true
		}
	}
	return ui.InspectionField{}, false
}

// The Missions page offers a row played after a win the main party beside
// one companion and shows it: the landing reads main party, the companion
// and purse are lines and no join line stands. Choosing a companion and the
// main party again saves party = "main", which the game's mod reader loads.
func TestEditorAfterAWinRowOffersAndShowsTheMainParty(t *testing.T) {
	f, e := workspaceFixture(t)
	decl := "[[mission]]\nkey = 'first'\nnumber = 25\nmap = 'maps/first.alm'\nafter = 20\nparty = 'main'\n"
	dir := writeEditorMod(t, t.TempDir(), decl)
	writeTestPlayInput(t, filepath.Join(dir, "maps", "first.alm"), e.Document().SourceBytes)
	s := selectProject(t, f, e, dir, "maps/first.alm")
	shows := func(when string) {
		t.Helper()
		landing, _ := missionPageField(t, s, "landing")
		if landing.Value != 2 || !slices.ContainsFunc(landing.Choices, func(c ui.InspectionChoice) bool { return c.Value == 0 }) {
			t.Fatalf("%s: landing %+v", when, landing)
		}
		for _, key := range []string{"guest", "gold"} {
			if f, ok := missionPageField(t, s, key); ok && !f.ReadOnly {
				t.Fatalf("%s: %s is editable beside the main party", when, key)
			}
		}
		if _, ok := missionPageField(t, s, "carry"); ok {
			t.Fatalf("%s: the main party shows a join line", when)
		}
	}
	shows("opened")
	if _, err := s.SetWorkspaceField("package", "landing", "0"); err != nil {
		t.Fatal(err)
	}
	if landing, _ := missionPageField(t, s, "landing"); landing.Value != 0 || s.workspace.Package.MainParty || s.workspace.Package.Guest == 0 {
		t.Fatalf("the companion landing reads %+v", s.workspace.Package)
	}
	if _, err := s.SetWorkspaceField("package", "landing", "2"); err != nil {
		t.Fatal(err)
	}
	shows("chosen again")
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	table, err := os.ReadFile(filepath.Join(dir, "data", "missions.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(table, []byte(`party = 'main'`)) && !bytes.Contains(table, []byte(`party = "main"`)) || bytes.Contains(table, []byte("guest")) || bytes.Contains(table, []byte("chapter")) {
		t.Fatalf("saved table:\n%s", table)
	}
	if m := loadWorkspaceMod(t, f.root, dir, 0); !m.MainParty || m.Kind != mod.MissionGuest || m.After != 20 {
		t.Fatalf("the mod reader reads %+v", m)
	}
}

// write_mission sets the main party on a row placed after a win, mod_missions
// shows it, a move of the row with place_mission keeps it, and the saved mod
// loads with it.
func TestWriteMissionSetsTheMainPartyAfterAWin(t *testing.T) {
	_, e, _, dir := graphEditFixture(t, "")
	_, must := editorMCP(t, e)
	must("place_mission", map[string]any{"mission": "maps/detour.alm", "kind": "guest", "after": 20})
	must("write_mission", map[string]any{"mission": "detour", "fields": []any{map[string]any{"key": "landing", "value": "2"}}})
	if row := readRow(t, modMissionsRead(t, must), "detour"); row["landing"] != float64(2) || row["kind"] != "guest" || row["after"] != float64(20) {
		t.Fatalf("the row reads %v", row)
	}
	must("place_mission", map[string]any{"mission": "detour", "kind": "guest", "after": 20, "number": 26})
	if row := readRow(t, modMissionsRead(t, must), "detour"); row["landing"] != float64(2) || row["number"] != float64(26) {
		t.Fatalf("the moved row reads %v", row)
	}
	_ = e.Key("escape")
	saveMod(t, e)
	entries, err := mod.Resolve(filepath.Dir(dir), []string{filepath.Base(dir)})
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	res, err := modrt.Load(entries, "rom1-en", nil, modrt.Options{})
	if err != nil {
		t.Fatalf("the saved mod is refused: %v", err)
	}
	if row, ok := rowOf(res.Missions, "maps/detour.alm"); !ok || !row.MainParty || row.Kind != mod.MissionGuest || row.After != 20 || row.Number != 26 {
		t.Fatalf("the mod reader reads %+v", row)
	}
}
