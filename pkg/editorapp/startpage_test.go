package editorapp

import (
	"image"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"againrom/pkg/game"
	"againrom/pkg/ui"
)

// The editor started with nothing named opens empty; a
// mod's manifest or folder on the command line opens that mod at once, and a
// file of any other name is read as a map.
func TestEditorStartsEmptyOrOnThePathItIsGiven(t *testing.T) {
	t.Setenv("AGAINROM_ASSETS", "")
	base := resolvedTempDir(t)
	self := filepath.Join(installFolder(t, filepath.Join(base, "install")), "againrom.exe")
	folder := filepath.Join(base, "mods", "harbour")
	manifest := writeFile(t, filepath.Join(folder, "mod.toml"), "id = \"harbour\"\ntitle = \"Harbour night\"\nversion = \"1.0.0\"\napi = 1\napplies-to = [\"rom1\"]\n")
	inspector, window := newInspector, desktop
	t.Cleanup(func() { newInspector, desktop = inspector, window })
	newInspector = func(string) (*game.MapInspector, error) { return &game.MapInspector{}, nil }
	desktop.setIcon = func([]image.Image) {}
	start := func(args ...string) (shown *ui.MapEditor) {
		desktop.run = func(e *ui.MapEditor) error { shown = e; return nil }
		if err := runAs(self, args, io.Discard, io.Discard); err != nil {
			t.Fatal(err)
		}
		return shown
	}
	if e := start(); e.RecentListOpen() || len(e.PopupLines()) != 0 || e.Document() != nil {
		t.Fatal("nothing named: the editor opens a window")
	}
	for _, path := range []string{manifest, folder} {
		e := start(path)
		if e.RecentListOpen() || !e.ModWindowOpen() || e.Message() != "" {
			t.Fatalf("%s: page %v, mod window %v, message %q", path, e.RecentListOpen(), e.ModWindowOpen(), e.Message())
		}
		// The page names what is open: the mod itself, not its window alone.
		e.ShowRecentList(true)
		for e.RecentListReading() {
			time.Sleep(time.Millisecond)
		}
		if !strings.Contains(strings.Join(e.RecentListLines(), "\n"), "Harbour night") {
			t.Fatalf("%s: the mod is not open: %q", path, e.RecentListLines())
		}
	}
	if err := runAs(self, []string{"-map", writeFile(t, filepath.Join(base, "old.map"), "no map")}, io.Discard, io.Discard); err == nil {
		t.Fatal("a file of another ending is not read as a map")
	}
	if e := start(); e.RecentListOpen() || len(e.PopupLines()) != 0 || e.Document() != nil {
		t.Fatal("the next start opens a window")
	}
}
