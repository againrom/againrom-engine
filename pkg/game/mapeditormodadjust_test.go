package game

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

func parseMissionsFile(t *testing.T, dir string) mod.MissionData {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, mod.MissionsFile))
	if err != nil {
		t.Fatal(err)
	}
	d, err := mod.ParseMissions("ambush", mod.MissionsFile, b, func(k string) (string, bool) { return k, true }, "en")
	if err != nil {
		t.Fatalf("parse %s: %v\n%s", mod.MissionsFile, err, b)
	}
	return d
}

func TestModPageEditsRowAdjustmentsAndUndoes(t *testing.T) {
	_, e := workspaceFixture(t)
	dir := writeEditorProjectFixture(t, e)
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	s := e.Document().Edits.(*mapInspectionEdits)
	addField := func(fields []ui.InspectionField, key string) (ui.InspectionField, bool) {
		for _, f := range fields {
			if f.Key == key {
				return f, true
			}
		}
		return ui.InspectionField{}, false
	}
	if f, ok := addField(s.WorkspaceFields("package"), "adjust.0.add"); !ok || !f.Action || f.Meaning == "" {
		t.Fatalf("adjust.0.add = %+v (ok=%t), want action with help", f, ok)
	}
	for _, edit := range [][2]string{
		{"adjust.0.add", ""},
		{"adjust.0.character", "npc23"},
		{"adjust.0.body", "+5"},
		{"adjust.0.blade", "45"},
		{"adjust.0.pack", "Hard Leather Mail"},
		{"adjust.0.wear", "Iron Short Sword"},
		{"adjust.0.add", ""},
		{"adjust.1.spirit", "-3"},
	} {
		if _, err := s.SetWorkspaceField("package", edit[0], edit[1]); err != nil {
			t.Fatalf("set %s=%q: %v", edit[0], edit[1], err)
		}
	}
	fields := s.WorkspaceFields("package")
	for _, want := range []struct {
		key, parent, text string
	}{
		{"adjust.0.character", "", ""},
		{"adjust.0.body", "adjust.0.", "+5"},
		{"adjust.0.blade", "adjust.0.", "45"},
		{"adjust.0.pack", "adjust.0.", "Hard Leather Mail"},
		{"adjust.0.wear", "adjust.0.", "Iron Short Sword"},
		{"adjust.0.remove", "adjust.0.", ""},
		{"adjust.1.spirit", "adjust.1.", "-3"},
	} {
		f, ok := addField(fields, want.key)
		if !ok || f.Parent != want.parent || f.Meaning == "" {
			t.Fatalf("field %s = %+v (ok=%t), want parent %q and help", want.key, f, ok, want.parent)
		}
		if want.text != "" && f.TextValue != want.text {
			t.Fatalf("field %s TextValue = %q, want %q", want.key, f.TextValue, want.text)
		}
	}
	for _, bad := range [][2]string{
		{"adjust.1.character", "npc23"},
		{"adjust.0.body", "0"},
		{"adjust.0.body", "101"},
		{"adjust.0.body", "+0"},
		{"adjust.0.body", "bad"},
		{"adjust.0.luck", "5"},
	} {
		if _, err := s.SetWorkspaceField("package", bad[0], bad[1]); err == nil {
			t.Fatalf("invalid edit %s=%q was accepted", bad[0], bad[1])
		}
	}
	copyDir := filepath.Join(t.TempDir(), "ambush")
	if _, err := s.saveWorkspacePackage(copyDir); err != nil {
		t.Fatal(err)
	}
	wantAdjust := []mod.Adjustment{
		{
			Character: "npc23",
			Stats:     [4]mod.AdjustValue{{On: true, Add: true, N: 5}},
			Skills:    [5]mod.AdjustValue{{On: true, N: 45}},
			RowGear:   mod.RowGear{Pack: []string{"Hard Leather Mail"}, Wear: []string{"Iron Short Sword"}},
		},
		{
			Character: mod.PartyHero,
			Stats:     [4]mod.AdjustValue{3: {On: true, Add: true, N: -3}},
		},
	}
	got := parseMissionsFile(t, copyDir)
	if !reflect.DeepEqual(got.Missions[0].Adjust, wantAdjust) {
		t.Fatalf("saved adjust = %+v, want %+v", got.Missions[0].Adjust, wantAdjust)
	}
	if _, err := s.SetWorkspaceField("package", "adjust.0.wear", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", "adjust.1.remove", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	got = parseMissionsFile(t, copyDir)
	if len(got.Missions[0].Adjust) != 1 || len(got.Missions[0].Adjust[0].Wear) != 0 {
		t.Fatalf("after clear+remove: %+v", got.Missions[0].Adjust)
	}
	if err := e.Key("undo"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	got = parseMissionsFile(t, copyDir)
	if len(got.Missions[0].Adjust) != 2 || got.Missions[0].Adjust[1].Character != mod.PartyHero || len(got.Missions[0].Adjust[0].Wear) != 0 {
		t.Fatalf("after one undo: %+v", got.Missions[0].Adjust)
	}
	if err := e.Key("undo"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.workspace.Package.Adjust, wantAdjust) {
		t.Fatalf("after second undo: %+v, want %+v", s.workspace.Package.Adjust, wantAdjust)
	}
}

func TestModPageAdjustRoutesThroughWriteMissionAndWindowKeys(t *testing.T) {
	_, e, s, _ := graphEditFixture(t, "")
	_, must := editorMCP(t, e)
	must("set_mod_field", map[string]any{"scope": "package", "key": "adjust.0.add", "value": ""})
	must("set_mod_field", map[string]any{"scope": "package", "key": "adjust.0.body", "value": "+5"})
	if _, err := s.WriteModMission(s.workspace.Project.Missions[s.workspace.Project.Selected].Key, []ui.ModField{
		{Key: "adjust.0.add", Value: ""},
		{Key: "adjust.1.mind", Value: "40"},
	}); err != nil {
		t.Fatal(err)
	}
	if len(s.workspace.Package.Adjust) != 2 || s.workspace.Package.Adjust[0].Character != mod.PartyHero {
		t.Fatalf("WriteModMission adjust = %+v", s.workspace.Package.Adjust)
	}
	other := s.workspace.Package.Adjust[1].Character
	if !e.FocusModField("adjust.0.body") {
		t.Fatal("FocusModField did not expand and focus adjust.0.body")
	}
	if err := e.Key("carddown"); err != nil {
		t.Fatal(err)
	}
	if s.workspace.Package.Adjust[0].Character != other || s.workspace.Package.Adjust[1].Character != mod.PartyHero {
		t.Fatalf("carddown did not reorder adjust blocks: %+v", s.workspace.Package.Adjust)
	}
	if err := e.Key("undo"); err != nil {
		t.Fatal(err)
	}
	if s.workspace.Package.Adjust[0].Character != mod.PartyHero {
		t.Fatalf("undo after carddown left %+v", s.workspace.Package.Adjust)
	}
	for _, lang := range []string{"english", "russian"} {
		book := words.For(lang)
		for _, id := range []string{
			"editor.mod.help.adjust.up", "editor.mod.help.adjust.down", "editor.mod.help.adjust.remove", "editor.mod.help.adjust.add",
		} {
			if text := book.Text(id); text == id || strings.TrimSpace(text) == "" {
				t.Errorf("%s missing word %q", lang, id)
			}
		}
	}
}
