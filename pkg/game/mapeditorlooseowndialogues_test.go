package game

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// looseOwnDialogueMod writes a mod with no missions file whose loose maps 10
// and 90 each keep a dialogue folder of their own. It answers the folder, the
// dialogue files of map 90 by name and the editor with the mod's copy open.
func looseOwnDialogueMod(t *testing.T, openCopy bool) (*testPlayFixture, *ui.MapEditor, string, map[string]string) {
	t.Helper()
	f, e := workspaceFixture(t)
	e.Layout(1280, 800)
	dir := writeEditorMod(t, t.TempDir(), "")
	base := readGlobalsMill(t, "maps/mill.dialogs/mill.toml")
	files := map[string]string{
		"10.dialogs/dialogue.toml":  string(base) + "\n# map 10\n",
		"90.dialogs/dialogue.toml":  string(base) + "\n# map 90 first\n",
		"90.dialogs/dialogue2.toml": string(base) + "\n# map 90 second\n",
	}
	for rel, body := range files {
		writeFileAll(t, filepath.Join(dir, filepath.FromSlash(rel)), []byte(body))
	}
	writeFileAll(t, filepath.Join(dir, "main.star"), []byte("def init(game, settings):\n    pass\n"))
	for _, name := range []string{"10.almx", "90.almx"} {
		if err := os.WriteFile(filepath.Join(dir, name), millMap(t), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if openCopy {
		own := filepath.Join(t.TempDir(), filepath.Base(dir))
		for _, folder := range []string{dir, own} {
			if err := workspaceField(e, "package", 0, folder); err != nil {
				t.Fatal(err)
			}
		}
	}
	own90 := map[string]string{"dialogue": files["90.dialogs/dialogue.toml"], "dialogue2": files["90.dialogs/dialogue2.toml"]}
	return f, e, dir, own90
}

// looseOwnDialogueCheck fails unless the workspace of s holds exactly map
// 90's dialogue files.
func looseOwnDialogueCheck(t *testing.T, s *mapInspectionEdits, own90 map[string]string) {
	t.Helper()
	held := map[string]string{}
	for name, b := range s.workspace.dialogueFiles() {
		held[name] = string(b)
	}
	if !maps.Equal(held, own90) {
		t.Fatalf("the open map holds dialogues %v, want map 90's %v", held, own90)
	}
}

// Test play of a map of a mod carries that map's own dialogue files, whichever
// map the editor held before it, and each dialogue name of the map's folder
// resolves in the test mod.
func TestTestPlayOfALooseMapCarriesItsOwnDialogues(t *testing.T) {
	t.Run("map list of the mod", func(t *testing.T) {
		f, e, _, own90 := looseOwnDialogueMod(t, true)
		for _, n := range []int{1, 2} {
			if err := modMapsOpen(t, e, n); err != nil {
				t.Fatal(err)
			}
		}
		s := formHost(e)
		if d := s.workspace.Project; d.Selected != -1 || d.Loose != "90.almx" {
			t.Fatalf("the open map is %d %q", d.Selected, d.Loose)
		}
		looseOwnDialogueCheck(t, s, own90)
		if _, err := s.TestPlay(); err != nil || len(f.started) != 1 {
			t.Fatalf("the test play did not start: %v (started %d)", err, len(f.started))
		}
		got := tree(t, filepath.Join(f.profile, "testplay", "ambush"))
		for name, body := range own90 {
			if got["90.dialogs/"+name+".toml"] != body {
				t.Errorf("the test mod lacks map 90's dialogue %s", name)
			}
		}
	})
	t.Run("map file opened", func(t *testing.T) {
		f, e, dir, own90 := looseOwnDialogueMod(t, false)
		for _, name := range []string{"10.almx", "90.almx"} {
			if err := e.Open(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
		s := formHost(e)
		looseOwnDialogueCheck(t, s, own90)
		line, err := s.TestPlay()
		if err != nil || len(f.started) != 1 {
			t.Fatalf("the test play did not start: %v (started %d)", err, len(f.started))
		}
		// The guest slot stays the internal key; the editor's line and the
		// campaign's text name the map's own number.
		testDir := filepath.Join(f.profile, "testplay", "testplay")
		guest, err := s.inspector.testPlayGuestMission()
		if err != nil || guest.Number == 90 {
			t.Fatalf("the guest slot is %d (%v)", guest.Number, err)
		}
		if !strings.Contains(line, "mission 90") || strings.Contains(line, fmt.Sprint("mission ", guest.Number)) {
			t.Errorf("the test play line %q does not name mission 90", line)
		}
		src, _, err := mod.ReadInside(testDir, mod.MissionsFile)
		if err != nil {
			t.Fatal(err)
		}
		data, err := mod.ParseMissions(TestPlayModID, mod.MissionsFile, src, nil, "en")
		if err != nil || len(data.Missions) != 1 {
			t.Fatalf("the test mod declares %d missions: %v", len(data.Missions), err)
		}
		if row := data.Missions[0]; row.Number != guest.Number {
			t.Fatalf("the test mod plays mission %d, not the guest slot %d", row.Number, guest.Number)
		}
		campaign, err := s.inspector.loadCampaign()
		if err != nil {
			t.Fatal(err)
		}
		if c, err := campaign.withModMissions(data); err != nil || c.shown(guest.Number) != 90 || c.shown(guest.Number+1) != guest.Number+1 {
			t.Fatalf("the campaign shows the guest slot %d as %d (%v)", guest.Number, c.shown(guest.Number), err)
		}
		var row mod.Mission
		row.Map = "maps/m90.alm"
		if err := row.ReadFiles(testDir); err != nil {
			t.Fatal(err)
		}
		for name, body := range own90 {
			if string(row.DialogueFiles[name]) != body {
				t.Errorf("dialogue %s does not resolve to map 90's in the test mod: %v", name, strings.Join(slicesKeys(tree(t, testDir)), " "))
			}
		}
	})
}

func slicesKeys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
