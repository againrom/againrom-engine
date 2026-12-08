package game

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

var makeMapLangs = []struct{ book, taken, number string }{
	{"", "is already named by a mission of the mod", "is not a mission of this install's campaign"},
	{"ru", "уже названа миссией мода", "не миссия кампании этой установки"},
}

func makeMapEditor(t *testing.T, book string) (*testPlayFixture, *ui.MapEditor, *mapInspectionEdits, string) {
	t.Helper()
	f, e := workspaceFixture(t)
	f.x.archives.Base.Profile.Language = map[string]string{"": "english", "ru": "russian"}[book]
	e.SetWords(words.For(book))
	e.Layout(1280, 800)
	dir := modMapsMod(t, f.x, e, e.Document().SourceBytes)
	if err := modMapsOpen(t, e, 4); err != nil {
		t.Fatal(err)
	}
	spare := e.Document().Edits.(*mapInspectionEdits)
	delete(spare.workspace.Project.Files, openMapsFile(t, tree(t, dir), "gone.alm"))
	return f, e, spare, dir
}

func actionOf(t *testing.T, s *mapInspectionEdits, rel string) (ui.ModMapAction, bool) {
	t.Helper()
	actions, open := s.ModMapActions()
	if !open {
		t.Fatal("the Missions page lists no map actions")
	}
	for _, a := range actions {
		if name := strings.TrimPrefix(rel, mod.MapsFolder+"/"); strings.HasPrefix(a.Label, name+":") || strings.HasPrefix(a.Label, name+" ") {
			return a, true
		}
	}
	return ui.ModMapAction{}, false
}

func reopened(t *testing.T, f *testPlayFixture, dir string) mod.MissionData {
	t.Helper()
	d, _, err := mod.DescribeMissions(dir, "ambush", "en")
	if err != nil {
		t.Fatal("the saved mod does not describe:", err)
	}
	d, _, err = d.Listed(f.x.missionAnswer())
	if err != nil {
		t.Fatal("the saved mod's rows are refused:", err)
	}
	if err := f.x.checkMissionSet(d.Missions, draftView{}); err != nil {
		t.Fatal("the saved mod does not check clean:", err)
	}
	return d
}

func saveMod(t *testing.T, e *ui.MapEditor) {
	t.Helper()
	if err := pastNotice(e, "saveas"); err != nil {
		t.Fatal(err)
	}
}

func rowOf(d mod.MissionData, rel string) (mod.Mission, bool) {
	for _, m := range d.Missions {
		if m.Map == rel {
			return m, true
		}
	}
	return mod.Mission{}, false
}

func TestMakeMissionOfAnUnusedMapGuestAndReplace(t *testing.T) {
	for _, lang := range makeMapLangs {
		t.Run("lang="+lang.book, func(t *testing.T) {
			f, e, spare, dir := makeMapEditor(t, lang.book)
			a, ok := actionOf(t, spare, "maps/spare.alm")
			if !ok || len(a.Buttons) < 1 || a.Buttons[0].Key != "makemission" {
				t.Fatalf("no Make mission for the unused map: %+v", a)
			}
			if _, err := spare.SetWorkspaceField("package", "makemission", "maps/spare.alm"); err != nil {
				t.Fatal(err)
			}
			d := spare.workspace.Project
			row := d.Missions[len(d.Missions)-1]
			if row.Map != "maps/spare.alm" || row.Kind != mod.MissionGuest || row.Key != "spare" || !row.MainParty || len(row.Party) != 0 || d.Selected != len(d.Missions)-1 || d.Loose != "" {
				t.Fatalf("the guest row %+v, selected %d, loose %q", row, d.Selected, d.Loose)
			}
			if _, ok := actionOf(t, spare, "maps/spare.alm"); ok {
				t.Fatal("the unused entry stays after Make mission")
			}
			if err := e.Key("undo"); err != nil {
				t.Fatal(err)
			}
			if _, ok := actionOf(t, spare, "maps/spare.alm"); !ok || len(spare.workspace.Project.Missions) != len(d.Missions)-1 {
				t.Fatal("one Undo did not take the row away")
			}
			if err := e.Key("redo"); err != nil {
				t.Fatal(err)
			}
			saveMod(t, e)
			saved, ok := rowOf(reopened(t, f, dir), "maps/spare.alm")
			if !ok || saved.Kind != mod.MissionGuest || saved.Number != row.Number {
				t.Fatalf("the reopened row %+v", saved)
			}
		})
	}
}

func TestMakeMissionReplacesACampaignNumberTheInstallHolds(t *testing.T) {
	for _, lang := range makeMapLangs {
		t.Run("lang="+lang.book, func(t *testing.T) {
			f, e, spare, dir := makeMapEditor(t, lang.book)
			raw := spare.model.Bytes()
			for _, name := range []string{"scenario/30.alm", "scenario/40.alm", "scenario/50.alm"} {
				f.x.archives.Containers.Overlay(name, func() ([]byte, error) { return raw, nil })
			}
			f.x.missionHeld = nil
			const n = 30
			a, _ := actionOf(t, spare, "maps/spare.alm")
			if len(a.Buttons) != 2 || a.Buttons[1].Key != "makemission" || a.Buttons[1].Pick == nil || a.Buttons[1].Caption != f.x.word("editor.mod.makereplace") {
				t.Fatalf("the unused map offers %+v", a.Buttons)
			}
			if a.Label != fmt.Sprintf(f.x.word("editor.mod.mapact.unused"), "spare.alm") {
				t.Fatalf("the unused map reads %q", a.Label)
			}
			for _, b := range a.Buttons {
				if b.Tip == "" {
					t.Fatalf("button %q has no tip", b.Caption)
				}
			}
			// The choice lists every free number, in order, and holds this one.
			_, data := spare.mapList(spare.workspace.Project)
			free := f.x.replaceNumbers(data)
			var listed []int64
			for _, c := range a.Buttons[1].Pick.Choices {
				listed = append(listed, c.Value)
			}
			if len(free) < 2 || len(listed) != len(free) || !slices.Contains(free, n) {
				t.Fatalf("the choice lists %v, the free numbers are %v", listed, free)
			}
			for i, v := range free {
				if listed[i] != int64(v) || !strings.HasPrefix(a.Buttons[1].Pick.Choices[i].Label, strconv.Itoa(v)) {
					t.Fatalf("choice %d is %+v, want number %d", i, a.Buttons[1].Pick.Choices[i], v)
				}
			}
			// The chosen number goes before the path, as the old button's value did.
			if _, err := spare.SetWorkspaceField("package", "makemission", strconv.Itoa(n)+"|"+a.Buttons[1].Value); err != nil {
				t.Fatal(err)
			}
			saveMod(t, e)
			saved, ok := rowOf(reopened(t, f, dir), "maps/spare.alm")
			if !ok || saved.Kind != mod.MissionReplace || saved.Number != n {
				t.Fatalf("the reopened row %+v", saved)
			}
		})
	}
}

func TestMakeRowNamesTheMapThatReplacesByFileName(t *testing.T) {
	f, e, spare, dir := makeMapEditor(t, "")
	a, ok := actionOf(t, spare, "20.alm")
	if !ok || len(a.Buttons) != 1 || a.Buttons[0].Key != "makerow" {
		t.Fatalf("the by-name map offers %+v", a)
	}
	if a.Label != fmt.Sprintf(f.x.word("editor.mod.mapact.byname"), "20.alm", 20) || a.Buttons[0].Caption != fmt.Sprintf(f.x.word("editor.mod.makerow"), 20) || a.Buttons[0].Tip == "" {
		t.Fatalf("the by-name map reads %q with %+v", a.Label, a.Buttons[0])
	}
	if _, err := spare.SetWorkspaceField("package", "makerow", a.Buttons[0].Value); err != nil {
		t.Fatal(err)
	}
	if _, ok := actionOf(t, spare, "20.alm"); ok {
		t.Fatal("the by-name entry stays after Make row")
	}
	saveMod(t, e)
	saved, ok := rowOf(reopened(t, f, dir), "20.alm")
	if !ok || saved.Kind != mod.MissionReplace || saved.Number != 20 || saved.ByFileName() {
		t.Fatalf("the reopened row %+v", saved)
	}
}

func TestMapActionsRefuseInTheEditorsWordsAndLeaveNoDraft(t *testing.T) {
	for _, lang := range makeMapLangs {
		t.Run("lang="+lang.book, func(t *testing.T) {
			_, _, spare, _ := makeMapEditor(t, lang.book)
			before, steps := spare.workspaceImage, len(spare.undoWorkspace)
			for _, c := range []struct{ key, value, want string }{
				{"makemission", spare.modMaps()[0].Path, lang.taken},
				{"makemission", "999|maps/spare.alm", lang.number},
				{"makerow", "maps/spare.alm", ""},
				{"makemission", "maps/none.alm", ""},
				{"addmaps", filepath.Join(t.TempDir(), "absent"), ""},
				{"addmaps", t.TempDir(), ""},
			} {
				_, err := spare.SetWorkspaceField("package", c.key, c.value)
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Fatalf("%s %q: %v", c.key, c.value, err)
				}
			}
			if string(spare.workspaceImage) != string(before) || len(spare.undoWorkspace) != steps {
				t.Fatal("a refusal left a draft or a history step")
			}
		})
	}
}

func TestAddMapCopiesTheOpenMapUnderItsOwnStem(t *testing.T) {
	_, e, spare, _ := makeMapEditor(t, "")
	if _, err := spare.SetWorkspaceField("package", "addmap", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := spare.SetWorkspaceField("package", "addmap", ""); err != nil {
		t.Fatal(err)
	}
	d := spare.workspace.Project
	if d.Files["maps/spare-2.alm"] == nil {
		t.Fatalf("the copy is not at its own stem: %v", slices.Sorted(mapKeys(d.Files)))
	}
	second := "maps/spare-3.alm"
	if d.Files[second] == nil {
		t.Fatalf("the second copy takes no -3: %v", slices.Sorted(mapKeys(d.Files)))
	}
	if _, ok := actionOf(t, spare, second); !ok {
		t.Fatal("the copy is not an unused entry")
	}
	if err := e.Key("undo"); err != nil || spare.workspace.Project.Files[second] != nil {
		t.Fatal("one Undo did not take the second copy away:", err)
	}
}

func TestAddMapsFromFolderAddsSevenMapsInOneUndoStep(t *testing.T) {
	f, e, spare, dir := makeMapEditor(t, "")
	raw := spare.model.Bytes()
	folder := t.TempDir()
	for _, stem := range []string{"alpha", "beta", "gamma", "delta", "eps", "zeta", "eta"} {
		for name, body := range map[string][]byte{stem + ".alm": raw, stem + ".text/en/title.txt": []byte("Title " + stem), stem + ".variables": []byte{}} {
			p := filepath.Join(folder, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, body, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	steps := len(spare.undoWorkspace)
	if _, err := spare.SetWorkspaceField("package", "addmaps", folder); err != nil {
		t.Fatal(err)
	}
	if len(spare.undoWorkspace) != steps+1 {
		t.Fatalf("the folder took %d steps", len(spare.undoWorkspace)-steps)
	}
	d := spare.workspace.Project
	for _, stem := range []string{"alpha", "beta", "gamma", "delta", "eps", "zeta", "eta"} {
		for _, rel := range []string{"maps/" + stem + ".alm", "maps/" + stem + ".text/en/title.txt"} {
			if d.Files[rel] == nil {
				t.Fatalf("%s is not a draft", rel)
			}
		}
		if _, ok := d.Files["maps/"+stem+".variables"]; !ok {
			t.Fatalf("%s has no labels draft", stem)
		}
		if _, ok := actionOf(t, spare, "maps/"+stem+".alm"); !ok {
			t.Fatalf("%s is not an unused entry", stem)
		}
	}
	if err := e.Key("undo"); err != nil || spare.workspace.Project.Files["maps/alpha.alm"] != nil || spare.workspace.Project.Files["maps/eta.text/en/title.txt"] != nil {
		t.Fatal("one Undo did not take the folder away:", err)
	}
	if err := e.Key("redo"); err != nil {
		t.Fatal(err)
	}
	saveMod(t, e)
	got := tree(t, dir)
	for _, rel := range []string{"maps/alpha.alm", "maps/eta.text/en/title.txt", "maps/zeta.variables"} {
		if _, ok := got[rel]; !ok {
			t.Fatalf("the save did not write %s", rel)
		}
	}
	list := mod.MapList(slices.Sorted(mapKeys(stringBytes(got))), "ambush", reopened(t, f, dir))
	unused := 0
	for _, m := range list {
		if m.Role() == mod.MapUnused {
			unused++
		}
	}
	if unused != 8 {
		t.Fatalf("the reopened mod has %d unused maps, want 8", unused)
	}
}

func stringBytes(m map[string]string) map[string][]byte {
	out := map[string][]byte{}
	for k, v := range m {
		out[k] = []byte(v)
	}
	return out
}

func TestTestPlayOfAnUnusedMapStartsItWithTheModActive(t *testing.T) {
	f, _, spare, _ := makeMapEditor(t, "")
	rows := len(spare.workspace.Project.Missions)
	if !spare.testPlayTakesParty() {
		t.Fatal("the party window does not open for an unused map")
	}
	if _, err := spare.TestPlay(); err != nil {
		t.Fatal("test play of an unused map:", err)
	}
	if len(f.started) != 1 {
		t.Fatalf("the game started %d times", len(f.started))
	}
	if got := len(spare.workspace.Project.Missions); got != rows || spare.workspace.Project.Selected != -1 {
		t.Fatalf("test play changed the project: %d rows of %d, selected %d", got, rows, spare.workspace.Project.Selected)
	}
	args := strings.Join(f.started[0], " ")
	if !strings.Contains(args, "ambush") {
		t.Fatalf("the game starts without the mod: %s", args)
	}
}

func hasReplacing(d mod.MissionData, n int) bool {
	_, ok := d.Replacing(n)
	return ok
}

func TestMakeMissionAsGuestWithoutAGuestSlotRefusesInEditorWords(t *testing.T) {
	for _, book := range []string{"", "ru"} {
		t.Run("lang="+book, func(t *testing.T) {
			f, _, s, _ := makeMapEditor(t, book)
			reg := synth.Reg(kindRoot, []synth.RegNode{
				{Name: "Mission10", Kind: kindDir, Children: []synth.RegNode{{Name: "AutoGetMission", Kind: kindInt, Int: 20}}},
				{Name: "Mission20", Kind: kindDir, Children: []synth.RegNode{{Name: "Mercenaries", Kind: kindInt, Int: 1}}},
				{Name: "Mission30", Kind: kindDir, Children: []synth.RegNode{{Name: "InnMission", Kind: kindInt, Int: 30}}},
			})
			f.x.archives.Containers.Overlay(ScenarioRegistry, func() ([]byte, error) { return reg, nil })
			before := bytes.Clone(s.workspaceImage)
			_, err := s.SetWorkspaceField("package", "makemission", "maps/spare.alm")
			if err == nil || err.Error() != s.inspector.word("editor.mod.err.noguest") {
				t.Fatalf("Make mission without a guest slot: %v", err)
			}
			if book == "ru" && !strings.ContainsAny(err.Error(), "абвгдеёжзийклмнопрстуфхцчшщыьэюя") {
				t.Fatalf("the RU editor refuses in English: %v", err)
			}
			if !bytes.Equal(before, s.workspaceImage) {
				t.Fatal("the refusal left a draft")
			}
		})
	}
}

func TestAddFolderOfMapsSkipsDotFilesInAPagesFolder(t *testing.T) {
	for _, book := range []string{"", "ru"} {
		t.Run("lang="+book, func(t *testing.T) {
			_, _, s, _ := makeMapEditor(t, book)
			raw := s.model.Bytes()
			folder := t.TempDir()
			for name, b := range map[string][]byte{"x.alm": raw, "x.text/en/.DS_Store": []byte("junk"), "x.text/en/title.txt": []byte("T")} {
				p := filepath.Join(folder, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, b, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.SetWorkspaceField("package", "addmaps", folder); err != nil {
				t.Fatal("a dot file refused the folder:", err)
			}
			for k := range s.workspace.Project.Files {
				if strings.Contains(k, ".DS_Store") {
					t.Fatalf("the dot file entered the mod as %s", k)
				}
			}
			if !slices.ContainsFunc(slices.Collect(mapKeys(s.workspace.Project.Files)), func(k string) bool { return strings.HasSuffix(k, "title.txt") }) {
				t.Fatal("the map's own page file was not taken")
			}
		})
	}
}

func addAlphaFolder(t *testing.T, spare *mapInspectionEdits) {
	t.Helper()
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "alpha.alm"), spare.model.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := spare.SetWorkspaceField("package", "addmaps", folder); err != nil {
		t.Fatal(err)
	}
}

func TestTestPlayPlaysTheUnsavedDraftOfAddedMaps(t *testing.T) {
	for _, lang := range makeMapLangs {
		t.Run("lang="+lang.book, func(t *testing.T) {
			f, _, spare, dir := makeMapEditor(t, lang.book)
			addAlphaFolder(t, spare)
			if _, err := spare.SetWorkspaceField("package", "makemission", "maps/alpha.alm"); err != nil {
				t.Fatal(err)
			}
			modBefore, profileBefore := tree(t, dir), tree(t, f.profile)
			if _, err := spare.TestPlay(); err != nil {
				t.Fatal("test play of the unsaved draft:", err)
			}
			if len(f.started) != 1 {
				t.Fatalf("the game started %d times", len(f.started))
			}
			if !reflect.DeepEqual(modBefore, tree(t, dir)) {
				t.Fatal("test play wrote the mod folder")
			}
			if _, ok := tree(t, dir)["maps/alpha.alm"]; ok {
				t.Fatal("the draft's map reached the mod folder")
			}
			after := tree(t, f.profile)
			for name := range after {
				if _, ok := profileBefore[name]; !ok && !strings.HasPrefix(name, "testplay/") {
					t.Fatal("test play wrote the profile outside its mods folder:", name)
				}
			}
			for name, body := range profileBefore {
				if after[name] != body {
					t.Fatal("test play changed the profile file", name)
				}
			}
			if after["testplay/ambush/maps/alpha.alm"] == "" {
				t.Fatal("the test mod does not carry the draft's map")
			}
		})
	}
}

func TestTestPlayRefusesARowWhoseMapTheDraftLacksInEditorWords(t *testing.T) {
	for _, lang := range makeMapLangs {
		t.Run("lang="+lang.book, func(t *testing.T) {
			f, _, spare, _ := makeMapEditor(t, lang.book)
			addAlphaFolder(t, spare)
			if _, err := spare.SetWorkspaceField("package", "makemission", "maps/alpha.alm"); err != nil {
				t.Fatal(err)
			}
			delete(spare.workspace.Project.Files, "maps/alpha.alm")
			_, err := spare.TestPlay()
			want := map[string]string{"": "the mod holds no file of this map", "ru": "в моде нет файла этой карты"}[lang.book]
			if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "no such file") || len(f.started) != 0 {
				t.Fatalf("a row whose map the draft lacks: %v, started %d", err, len(f.started))
			}
		})
	}
}
