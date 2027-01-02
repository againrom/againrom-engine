package game

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

func TestEditorKeepsAMapAddedToTheMod(t *testing.T) {
	added := func(t *testing.T) (*ui.MapEditor, string) {
		t.Helper()
		_, e := workspaceFixture(t)
		e.Layout(1920, 1080)
		own := openMapsMod(t, e, 2)
		src := filepath.Join(t.TempDir(), "extra.alm")
		writeTestPlayInput(t, src, e.Document().SourceBytes)
		if err := modMapsOpen(t, e, 1); err != nil {
			t.Fatal(err)
		}
		s := e.Document().Edits.(*mapInspectionEdits)
		for _, f := range [][2]string{{"addmaps", src}, {"makemission", "maps/extra.alm"}} {
			if _, err := s.SetWorkspaceField("package", f[0], f[1]); err != nil {
				t.Fatal(err)
			}
		}
		n := 0
		for i, c := range modMapsField(t, e).Choices {
			if strings.Contains(c.Label, "extra.alm") {
				n = i + 1
			}
		}
		if err := modMapsOpen(t, e, n); err != nil {
			t.Fatal(err)
		}
		if e.ModWindowOpen() {
			_ = e.Key("escape")
		}
		if got := openMapsState(e); got != "21 [23*]" {
			t.Errorf("the added map's tab: %s", got)
		}
		return e, own
	}
	host := func(e *ui.MapEditor) *mapInspectionEdits { return e.Document().Edits.(*mapInspectionEdits) }
	drafted := func(e *ui.MapEditor) bool { return host(e).project0().Files["maps/extra.alm"] != nil }
	written := func(t *testing.T, own string) (bool, bool) {
		t.Helper()
		files := tree(t, own)
		_, held := files["maps/extra.alm"]
		return held, strings.Contains(files["data/missions.toml"], "extra.alm")
	}

	t.Run("switch, save the map, save the mod", func(t *testing.T) {
		e, own := added(t)
		openMapsTab(t, e, 0)
		if got := openMapsState(e); got != "[21] 23*" || !drafted(e) {
			t.Fatalf("after the switch: %s, drafted %v", got, drafted(e))
		}
		if err := e.Key("saveas"); err != nil {
			t.Fatal(err)
		}
		if held, row := written(t, own); held || row {
			t.Fatalf("a save of the other map alone wrote the added map %v, its row %v", held, row)
		}
		saveMod(t, e)
		if held, row := written(t, own); !held || !row || mod.Load(own).Err != nil {
			t.Fatalf("the save of the mod: map %v, row %v, %v", held, row, mod.Load(own).Err)
		}
	})

	t.Run("edit and undo to the added state", func(t *testing.T) {
		e, own := added(t)
		if err := workspaceField(e, "metadata", 0, "Edited"); err != nil {
			t.Fatal(err)
		}
		if err := e.Key("undo"); err != nil {
			t.Fatal(err)
		}
		openMapsTab(t, e, 0)
		if !drafted(e) {
			t.Fatal("the undone map left the project")
		}
		saveMod(t, e)
		if held, row := written(t, own); !held || !row {
			t.Fatalf("the save of the mod: map %v, row %v", held, row)
		}
	})

	t.Run("close without saving, then save the mod", func(t *testing.T) {
		e, own := added(t)
		before := tree(t, own)
		e.CloseOpenMap()
		if !slices.Contains(e.OpenWindows(), "prompt") {
			t.Fatal("closing the added map asked nothing")
		}
		openMapsAnswer(t, e, 1)
		s := host(e)
		_, err := s.SaveIntoMod()
		if err == nil || !strings.Contains(err.Error(), "maps/extra.alm") {
			t.Fatalf("the save of a row with no map answered %v", err)
		}
		if diff := addedMapDiff(before, tree(t, own)); len(diff) != 0 {
			t.Fatalf("the refused save wrote %q", diff)
		}
	})

	t.Run("close and save", func(t *testing.T) {
		e, own := added(t)
		e.CloseOpenMap()
		if !slices.Contains(e.OpenWindows(), "prompt") {
			t.Fatal("closing the added map asked nothing")
		}
		openMapsAnswer(t, e, 0)
		saveMod(t, e)
		if held, row := written(t, own); !held || !row {
			t.Fatalf("the save at the close: map %v, row %v", held, row)
		}
	})

	t.Run("quit", func(t *testing.T) {
		e, _ := added(t)
		openMapsTab(t, e, 0)
		if err := e.Key("close"); err != nil || !slices.Contains(e.OpenWindows(), "prompt") {
			t.Fatalf("the quit with the added map unsaved: %v %v", err, e.OpenWindows())
		}
	})

	t.Run("open another mod", func(t *testing.T) {
		e, own := added(t)
		before, x := tree(t, own), host(e).inspector
		other := writeEditorMod(t, t.TempDir(), "[[mission]]\nkey='o1'\nnumber=31\nmap='map1.alm'\nafter=30\nparty=[{character='npc22'}]\n")
		writeTestPlayInput(t, filepath.Join(other, "map1.alm"), e.Document().SourceBytes)
		if err := workspaceField(e, "package", 0, other); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(e.OpenWindows(), "prompt") {
			t.Fatal("opening another mod asked nothing")
		}
		for range 4 {
			if slices.Contains(e.OpenWindows(), "prompt") {
				openMapsAnswer(t, e, 1)
			}
		}
		if x.mod == nil || !sameSaveName(x.mod.dir, other) {
			t.Fatalf("the other mod did not open: %v %q", e.OpenWindows(), e.PromptNotes())
		}
		if diff := addedMapDiff(before, tree(t, own)); len(diff) != 0 {
			t.Fatalf("the discarded work was written: %q", diff)
		}
	})
}

func addedMapDiff(a, b map[string]string) (out []string) {
	for n, v := range a {
		if w, ok := b[n]; !ok || v != w {
			out = append(out, n)
		}
	}
	for n := range b {
		if _, ok := a[n]; !ok {
			out = append(out, n)
		}
	}
	return out
}
