package game

import (
	"image"
	"os"
	"strings"
	"testing"

	"againrom/pkg/modui"
	"againrom/pkg/ui"
)

// lookTown is the install's first town at 640x480, in either game.
func lookTown(t *testing.T) *ui.App {
	t.Helper()
	root := os.Getenv("AGAINROM_ASSETS")
	if root == "" {
		t.Skip("no AGAINROM_ASSETS: release integration needs a lawful install")
	}
	f := releaseFront(t)
	f.SetDeterministicFrames(true)
	if strings.HasPrefix(BaseID(InspectInstall(root)), "rom2") {
		// NEW GAME of the second game opens its first town.
		app := f.App("mod looks")
		app.Layout(640, 480)
		if err := app.HeadlessActivate("new game"); err != nil || app.Screen() != ui.ScreenTown {
			t.Fatal("new game", err, app.Screen())
		}
		return app
	}
	reachabilityWalkArrive(t, f, "Hero")
	app := f.App("mod looks")
	app.Layout(640, 480)
	app.SetTown(f.TownScreen())
	app.SetSaveSeams(nil, func() []ui.SaveEntry { return []ui.SaveEntry{{Name: "town", Label: "town"}} }, func(string) (ui.MapOpener, bool, error) { return nil, true, nil })
	if err := app.HeadlessKey("load"); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessActivate("town"); err != nil || app.Screen() != ui.ScreenTown {
		t.Fatal("open the town screen", err, app.Screen())
	}
	return app
}

// A command and a plate button of a mod's room that are off are drawn darker
// than the same buttons on, in both games.
func TestReleaseAModButtonThatIsOffIsDimmer(t *testing.T) {
	app := lookTown(t)
	off := ""
	at := image.Pt(290, 40)
	entry := modui.Entry{Mod: "trainer", Name: "room", Place: "town", Caption: "Trainer", At: &at,
		Fill: func(modui.View) (modui.Row, error) {
			return modui.Row{Kind: "room", Children: []modui.Row{
				{Kind: "panel", Rect: image.Rect(16, 10, 448, 220), Children: []modui.Row{
					{Kind: "heading", Label: "Ёлка: всё ещё ждёт"},
					{Kind: "button", ID: "plate", Label: "Всё или ничего", Style: "plate", Off: off},
				}},
				{Kind: "button", ID: "seal", Label: "Ещё печать", Line: "300", Off: off},
			}}, nil
		}}
	if err := app.SetModScreens(nil, entry); err != nil {
		t.Fatal(err)
	}
	shot := func(name, why string) *image.RGBA {
		off = why
		if err := app.HeadlessActivate("mod:trainer/room"); err != nil {
			t.Fatal(err)
		}
		pix := modFrame(t, app)
		writeModShot(t, name, pix)
		if err := app.HeadlessKey("escape"); err != nil {
			t.Fatal(err)
		}
		return pix
	}
	on, dim := shot("room-on", ""), shot("room-off", "Sold")
	for what, region := range map[string]image.Rectangle{"plate": image.Rect(16, 40, 448, 220), "command": image.Rect(464, 0, 640, 240)} {
		darker := 0
		for y := region.Min.Y; y < region.Max.Y; y++ {
			for x := region.Min.X; x < region.Max.X; x++ {
				a, b := on.RGBAAt(x, y), dim.RGBAAt(x, y)
				if int(b.R)+int(b.G)+int(b.B) < int(a.R)+int(a.G)+int(a.B) {
					darker++
				}
			}
		}
		if darker < 2000 {
			t.Errorf("%s button off: %d pixels darker than on", what, darker)
		}
	}
}
