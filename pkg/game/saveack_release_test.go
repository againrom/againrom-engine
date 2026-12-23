package game

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/formats/sav"
	"againrom/pkg/ui"
)

func TestReleaseSaveShowsTheScreenBehindTheMenu(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	for _, context := range []string{"town", "mission"} {
		t.Run(context, func(t *testing.T) {
			f := releaseFront(t)
			f.Options = OptionsStore{}
			f.SetDeterministicFrames(true)
			app := f.App("SAVE acknowledgement")
			t.Cleanup(app.StopAudio)
			app.Layout(1280, 960)
			out := t.TempDir()
			store := SaveStore{Dir: out}
			if context == "town" {
				path := os.Getenv("AGAINROM_CITY_SAV")
				if path == "" {
					t.Skip("AGAINROM_CITY_SAV is not set: the town needs an existing SAV")
				}
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				input := t.TempDir()
				if err := os.WriteFile(filepath.Join(input, "game0000.sav"), raw, 0600); err != nil {
					t.Fatal(err)
				}
				app.SetSaveSeams(f.SaveSeams(store, OriginalStore{Dir: input}, nil))
				if err := app.HeadlessKey("load"); err != nil {
					t.Fatal(err)
				}
				if err := app.HeadlessActivate("@first"); err != nil || app.Screen() != ui.ScreenTown {
					t.Fatal("App LOAD did not reach the existing town", err, app.Screen())
				}
			} else if err := app.OpenMission(f.MissionOpener(10)); err != nil {
				t.Fatal(err)
			}
			f.ConfigureSaveSeams(app, store, OriginalStore{}, nil)
			for i := 0; app.HeadlessNoticeOpen() && i < 32; i++ {
				if err := app.HeadlessActivate("notice"); err != nil {
					t.Fatal(err)
				}
			}
			want := app.Screen()
			if err := app.HeadlessKey("escape"); err != nil || app.Screen() != ui.ScreenGameMenu {
				t.Fatal("Esc did not open the game menu", err, app.Screen())
			}
			if err := app.HeadlessGameMenuAction("save"); err != nil || app.Screen() != ui.ScreenSave {
				t.Fatal("SAVE did not open its ordinary dialog", err, app.Screen())
			}
			if err := app.HeadlessSaveEdit(out, "Readable checkpoint", ui.SaveSAV); err != nil {
				t.Fatal(err)
			}
			if err := app.HeadlessSaveAction("save"); err != nil || app.Screen() != want {
				t.Fatal("SAVE did not return to the screen behind the menu", err, app.Screen(), app.HeadlessMessage())
			}
			raw, err := os.ReadFile(filepath.Join(out, savedAs(t, store, "Readable checkpoint")))
			if err != nil || !bytes.HasPrefix(raw, []byte("Asg&")) {
				t.Fatal("ordinary SAVE produced no SAV", err)
			}
			doc, err := sav.DecodeDocumentData(raw)
			if err != nil || (doc.World != nil) != (context == "mission") {
				t.Fatal("SAV changed the saved context", err)
			}
			t.Logf("%s: SAV bytes=%d", context, len(raw))
		})
	}
}
