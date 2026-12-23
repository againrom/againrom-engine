package game

import (
	"bytes"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/ui"
)

// TestReleaseFirstGameSaveListShowsInstalledWords: the first game's Save list
// takes its title, heading, Empty Slot, buttons and delete question from the
// install's own rows, and the page and its overwrite question draw with the
// install's font.
func TestReleaseFirstGameSaveListShowsInstalledWords(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := releaseFront(t)
	f.SetDeterministicFrames(true)
	dialogs := LoadTextTable(f.Archives.Containers, DialogsTextPath, f.textCode())
	archive, err := openInstallContainers(f.Archives, patchArchive)
	if err != nil {
		t.Fatal(err)
	}
	patch := LoadTextTable(archive, patchTextPath, f.textCode())
	row := func(table *TextTable, i int) string {
		t.Helper()
		s, ok := table.At(i)
		if !ok || s == "" {
			t.Fatalf("the install has no row %d", i)
		}
		return s
	}
	pages := firstSavePages(f)
	page, load := pages.Save, pages.LoadDelete
	for _, c := range []struct{ what, got, want string }{
		{"title", page.Texts[0].Text, row(dialogs, 29)},
		{"heading", page.Texts[1].Text, row(dialogs, 31)},
		{"Empty Slot", page.EmptySlot, fontText(row(dialogs, 28), f.textSelector())},
		{"Ok", page.Buttons[0].Caption, row(dialogs, 0)},
		{"Delete", page.Buttons[1].Caption, row(dialogs, 157)},
		{"Cancel", page.Buttons[2].Caption, row(dialogs, 1)},
		{"question", page.Confirm.Before + "|" + page.Confirm.After, row(patch, 50) + "|" + row(patch, 51)},
		{"Load question", load.Before + "|" + load.After, page.Confirm.Before + "|" + page.Confirm.After},
	} {
		if c.got != c.want {
			t.Errorf("%s: %q, want %q", c.what, c.got, c.want)
		}
	}

	store := SaveStore{Dir: t.TempDir()}
	app := f.App("first game Save list")
	t.Cleanup(app.StopAudio)
	app.Layout(1024, 768)
	f.ConfigureSaveSeams(app, store, OriginalStore{}, nil)
	if err := app.OpenMission(f.DirectNewGame(10)); err != nil {
		t.Fatal(err)
	}
	frame := func() []byte {
		t.Helper()
		pix, _, err := app.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartFrame})
		if err != nil {
			t.Fatal(err)
		}
		return pix.Pix
	}
	save := func() {
		t.Helper()
		openMissionGameMenu(t, app)
		if err := app.HeadlessGameMenuAction("save"); err != nil || app.Screen() != ui.ScreenSave {
			t.Fatal("Save list", app.Screen(), err)
		}
		if err := app.HeadlessSaveEdit("", "Camp", ui.SaveSAV); err != nil {
			t.Fatal(err)
		}
	}
	save()
	if err := app.HeadlessSaveAction("save"); err != nil {
		t.Fatal(err)
	}
	save()
	list := frame()
	if err := app.HeadlessSaveAction("save"); err != nil {
		t.Fatal(err)
	}
	if s, ok := app.HeadlessSaveState(); !ok || !s.Confirmation {
		t.Fatalf("the equal title did not ask: %+v", s)
	}
	if bytes.Equal(list, frame()) {
		t.Fatal("the overwrite question draws nothing")
	}
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	if s, ok := app.HeadlessSaveState(); !ok || s.Confirmation {
		t.Fatalf("Escape did not leave the question alone: %+v", s)
	}
}
