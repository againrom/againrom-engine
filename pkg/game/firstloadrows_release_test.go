package game

import (
	"fmt"
	"path/filepath"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/ui"
)

// TestReleaseFirstLoadEmptyRowsSelectLastAndEmptyChoiceCloses drives the first
// game's Load window: a press on a row with no save behind it selects the last
// save, a double click loads that stored selection, and Load or a double click
// with an empty list closes the window (MENU-144, MISSION-067).
func TestReleaseFirstLoadEmptyRowsSelectLastAndEmptyChoiceCloses(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := releaseFront(t)
	f.SetDeterministicFrames(true)
	f.Options = OptionsStore{Path: filepath.Join(t.TempDir(), "options.txt")}
	rowY := func(i int) int { return 152 + i*19 + 5 }
	click := func(t *testing.T, app *ui.App, x, y int) {
		t.Helper()
		if err := app.HeadlessPointer("press", x, y); err != nil {
			t.Fatal(err)
		}
		if err := app.HeadlessPointer("release", x, y); err != nil {
			t.Fatal(err)
		}
	}

	rows := []ui.SaveEntry{{Name: "slot-00.sav", Label: "Saved 00"}, {Name: "slot-01.sav", Label: "Saved 01"}}
	app := f.App("first load empty rows")
	t.Cleanup(app.StopAudio)
	app.Layout(640, 480)
	var loaded []string
	app.SetSaveSeams(nil, func() []ui.SaveEntry { return rows }, func(name string) (ui.MapOpener, bool, error) {
		loaded = append(loaded, name)
		return nil, false, fmt.Errorf("stop after exact token")
	})
	if err := app.HeadlessKey("load"); err != nil {
		t.Fatal(err)
	}
	click(t, app, 140, rowY(5))
	if got := app.HeadlessListSelection(); got != len(rows)-1 {
		t.Fatalf("press on empty row selected %d, want the last save %d", got, len(rows)-1)
	}
	if len(loaded) != 0 {
		t.Fatalf("first press loaded %v", loaded)
	}
	click(t, app, 140, rowY(5))
	if len(loaded) != 1 || loaded[0] != rows[1].Name {
		t.Fatalf("double click on empty row loaded %v, want %q", loaded, rows[1].Name)
	}

	empty := f.App("first load empty list")
	t.Cleanup(empty.StopAudio)
	empty.Layout(640, 480)
	empty.SetSaveSeams(nil, func() []ui.SaveEntry { return nil }, nil)
	if err := empty.HeadlessKey("load"); err != nil {
		t.Fatal(err)
	}
	if got := empty.HeadlessListSelection(); got != -1 {
		t.Fatalf("empty list selected %d, want -1", got)
	}
	click(t, empty, 197, 380)
	if empty.Screen() != ui.ScreenMenu {
		t.Fatalf("Load with no selection left screen %v, want the menu", empty.Screen())
	}
	if err := empty.HeadlessKey("load"); err != nil {
		t.Fatal(err)
	}
	click(t, empty, 140, rowY(5))
	click(t, empty, 140, rowY(5))
	if empty.Screen() != ui.ScreenMenu {
		t.Fatalf("double click on an empty list left screen %v, want the menu", empty.Screen())
	}
}
