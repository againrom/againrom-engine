package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/render/terrain"
	"againrom/pkg/render/text"
	"againrom/pkg/ui"
)

// noMapEditor is an editor on the synthetic install with no map open.
func noMapEditor(t *testing.T) (*MapInspector, *ui.MapEditor) {
	t.Helper()
	f := newTestPlayFixture(t)
	f.x.tiles = &terrain.Tileset{}
	f.x.font = &text.Font{Selector: 1}
	withInstallTable(f.x)
	e := f.x.Editor()
	e.Layout(1920, 1080)
	return f.x, e
}

// W opens the start screen in an editor with no map, opens an unowned mod
// folder writable in place, and writes .editor-files.json on save.
func TestEditorOpensAModWithNoMapOpen(t *testing.T) {
	x, e := noMapEditor(t)
	if err := e.NextModPage(); err != nil {
		t.Fatal(err)
	}
	if !e.ModWindowOpen() {
		t.Fatalf("W opened no mod window: %q", e.PopupLines())
	}
	dir := snowFieldMod(t, nil)
	if _, err := x.modHost().SetWorkspaceField("package", "folder-open", dir); err != nil {
		t.Fatal(err)
	}
	if e.Document() != nil {
		t.Fatal("a mod with no mission opened a map")
	}
	if x.mod == nil || x.mod.dir != dir || x.table.ModTerrain() == nil {
		t.Fatalf("the mod is not the one the editor works in: %+v", x.mod)
	}
	// An unowned folder mod opens writable and gains .editor-files.json on save.
	if _, err := x.modHost().SetWorkspaceField("package", "title", "Snow Field Edited"); err != nil {
		t.Fatal(err)
	}
	if _, err := x.modHost().SetWorkspaceField("package", "save", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, editorPackageRecord)); err != nil {
		t.Fatalf("first save did not write %s: %v", editorPackageRecord, err)
	}
	lines := strings.Join(e.PopupLines(), "\n")
	if !strings.Contains(lines, x.word("editor.mod.id")) {
		t.Fatalf("W lacks mod fields:\n%s", lines)
	}
	_ = e.ChromeImage()
	// What edits a map's own data refuses with no map.
	if _, err := x.modHost().SetWorkspaceField("metadata", "name", "x"); err == nil || !strings.Contains(err.Error(), x.word("editor.mod.nomap")) {
		t.Fatalf("metadata edit with no map: %v", err)
	}
	if e.Document() != nil || !e.ModWindowOpen() {
		t.Fatal("Save opened a map or closed the window")
	}
	// A second mod opens in place of the first.
	other := writeEditorMod(t, t.TempDir(), "")
	if _, err := x.modHost().SetWorkspaceField("package", "folder-open", other); err != nil {
		t.Fatal(err)
	}
	if x.mod.dir != other || x.table.ModTerrain() != nil {
		t.Fatalf("the second mod did not replace the first: %+v", x.mod)
	}
}

// Opening a mod leaves its mission unselected until the author opens it.
func TestEditorOpensAMissionModWithNoMapOpen(t *testing.T) {
	x, e := noMapEditor(t)
	dir := writeEditorMod(t, t.TempDir(), editorModMissions)
	writeMissionMap(t, dir)
	if err := e.NextModPage(); err != nil {
		t.Fatal(err)
	}
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	if e.Document() != nil || x.mod == nil || x.mod.dir != dir || !e.ModWindowOpen() {
		t.Fatalf("document %v mod %+v window %v", e.Document() != nil, x.mod, e.ModWindowOpen())
	}
	host := x.modHost().(*mapInspectionEdits)
	if m := host.ModMaps(); m.Value != 0 || len(m.Choices) == 0 {
		t.Fatalf("map choice %+v", m)
	}
	source, hint := false, false
	for _, f := range host.WorkspaceFields("package") {
		if f.Column != 1 {
			continue
		}
		switch f.Key {
		case "source":
			source = f.Value == 0 && len(f.Choices) != 0
		case "choosemap":
			hint = f.ReadOnly && f.TextValue == x.word("editor.why.list")
		default:
			t.Fatalf("field %s without a map", f.Key)
		}
	}
	if !source || !hint {
		t.Fatalf("mission choice %v, hint %v", source, hint)
	}
	for _, key := range []string{"gold", "class", "after", "add"} {
		if _, err := host.SetWorkspaceField("package", key, "5"); err == nil || !strings.Contains(err.Error(), x.word("editor.mod.nomap")) {
			t.Fatalf("%s without a map: %v", key, err)
		}
	}
	if host.Dirty() || host.CanUndo() {
		t.Fatal("a refused mission field changed the mod")
	}
	if err := e.OpenModMap(1); err != nil || e.Document() == nil {
		t.Fatalf("explicit map: %v", err)
	}
	if m := e.Document().Edits.(*mapInspectionEdits).ModMaps(); m.Value != 1 {
		t.Fatalf("open map choice %+v", m)
	}
}
