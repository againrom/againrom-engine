package game

import (
	"image"
	"os"
	"strings"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/ui"
)

func requirePointerCaptionAssets(t *testing.T) {
	t.Helper()
	if os.Getenv("AGAINROM_ASSETS") == "" {
		t.Skip("set AGAINROM_ASSETS to read the installed captions")
	}
}

type pointerCaption struct {
	at   image.Point
	line int
}

func checkPointerCaptions(t *testing.T, app *ui.App, screen string, table *TextTable, rows ...pointerCaption) {
	t.Helper()
	for _, r := range rows {
		var want string
		if r.line >= 0 {
			text, ok := table.At(r.line)
			if !ok || text == "" {
				t.Fatalf("%s: check installed line %d, no text", screen, r.line)
			}
			want = strings.ReplaceAll(text, "~~", "~")
		}
		if err := app.HeadlessPointer("hover", r.at.X, r.at.Y); err != nil {
			t.Fatal(err)
		}
		for range 60 {
			if err := app.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		}
		got := strings.Join(app.HeadlessTooltipLines(), "#")
		if r.line < 0 && got != "" {
			t.Errorf("%s at %v shows %q, keep this area silent", screen, r.at, got)
			continue
		}
		if got != want {
			t.Errorf("%s at %v shows %q, restore line %d %q", screen, r.at, got, r.line, want)
		}
	}
}

func gameOptionPointerCaptions() []pointerCaption {
	return []pointerCaption{
		{image.Pt(150, 88), 51},
		{image.Pt(110, 116), 54},
		{image.Pt(110, 140), 52},
		{image.Pt(330, 60), 56},
		{image.Pt(330, 88), 78},
		{image.Pt(330, 116), 156},
		{image.Pt(330, 168), 164},
		{image.Pt(120, 284), 59},
		{image.Pt(120, 256), -1},
		{image.Pt(330, 284), 64},
	}
}

func TestReleasePointerCaptions(t *testing.T) {
	requirePointerCaptionAssets(t)
	t.Run("ROM1", func(t *testing.T) {
		firstgame.SkipOnSecondGame(t)
		f := releaseFront(t)
		f.Options = OptionsStore{}
		f.SetTipsOff(true)
		reachabilityWalkArrive(t, f, "Visitor")
		f.Town.announceMission(f.Town.currentMain())
		app, s := exteriorApp(t, f)
		main := LoadTextTable(f.Archives.Containers, MainTextPath, f.textCode())
		checkPointerCaptions(t, app, "square", main,
			pointerCaption{squareMaskPoint(t, f, 128), 236},
			pointerCaption{squareMaskPoint(t, f, 144), 233},
			pointerCaption{squareMaskPoint(t, f, 160), 237},
			pointerCaption{squareMaskPoint(t, f, 176), 235},
			pointerCaption{squareMaskPoint(t, f, 192), 234})
		enterTownRoom(t, app, s, "TAVERN", roomTavern)
		s.CloseTip()
		checkPointerCaptions(t, app, "tavern", main, pointerCaption{image.Pt(490, 457), 52}, pointerCaption{image.Pt(612, 457), 53})
		roomTipLeave(t, app, s)
		enterTownRoom(t, app, s, "SCHOOL", roomSchool)
		s.CloseTip()
		checkPointerCaptions(t, app, "school", main, pointerCaption{image.Pt(490, 457), 52}, pointerCaption{image.Pt(612, 457), 53},
			pointerCaption{image.Pt(240, 212), 171}, pointerCaption{image.Pt(240, 234), 172},
			pointerCaption{image.Pt(554, 94), -1}, pointerCaption{image.Pt(554, 140), -1})
		roomTipLeave(t, app, s)
		enterTownRoom(t, app, s, "SHOP", roomShop)
		s.CloseTip()
		checkPointerCaptions(t, app, "shop", main,
			pointerCaption{image.Pt(315, 180), 61}, pointerCaption{image.Pt(410, 190), 62},
			pointerCaption{image.Pt(220, 190), 63}, pointerCaption{image.Pt(350, 60), 64}, pointerCaption{image.Pt(280, 90), 65})
		roomTipLeave(t, app, s)
		if err := app.HeadlessActivate("GATES"); err != nil || !s.AtWorldMap() {
			t.Fatalf("open the world map through the gate: %v", err)
		}
		sites := LoadTextTable(f.Archives.Containers, SitesTextPath, f.textCode())
		var places []pointerCaption
		data := f.worldMapAssets().data
		if data == nil {
			t.Fatal("load the world map registry for site rectangles")
		}
		for i, o := range data.Objects {
			if !o.Valid || markerPictureNamed(o.Picture) {
				continue
			}
			name, ok := sites.At(i)
			if !ok || name == "" {
				continue
			}
			if len(places) > 0 {
				first, _ := sites.At(places[0].line)
				if name == first {
					continue
				}
			}
			places = append(places, pointerCaption{o.Region.Min.Add(o.Region.Size().Div(2)), i})
			if len(places) == 2 {
				break
			}
		}
		if len(places) != 2 {
			t.Fatal("supply two distinct named sites without mission markers")
		}
		checkPointerCaptions(t, app, "world map", sites, places...)
	})
	t.Run("ROM1 options", func(t *testing.T) {
		firstgame.SkipOnSecondGame(t)
		f := releaseFront(t)
		app := autoCastLevelMission(t, f)
		openMissionGameMenu(t, app)
		if err := app.HeadlessGameMenuAction("game-options"); err != nil {
			t.Fatal(err)
		}
		archive, err := openInstallContainers(f.Archives, patchArchive)
		if err != nil {
			t.Fatal(err)
		}
		patch := LoadTextTable(archive, patchTextPath, f.textCode())
		checkPointerCaptions(t, app, "graphics options", patch, pointerCaption{image.Pt(110, 164), 52}, pointerCaption{image.Pt(110, 188), 53}, pointerCaption{image.Pt(110, 212), 54})
		dialogs := LoadTextTable(f.Archives.Containers, DialogsTextPath, f.textCode())
		checkPointerCaptions(t, app, "game options", dialogs, gameOptionPointerCaptions()...)
	})
}

func TestReleaseSecondPointerCaptions(t *testing.T) {
	requirePointerCaptionAssets(t)
	t.Run("ROM2 options", func(t *testing.T) {
		app := autoCastLevelMission(t, secondGameFront(t))
		app.Layout(640, 480)
		openMissionGameMenu(t, app)
		if err := app.HeadlessGameMenuAction("game-options"); err != nil {
			t.Fatal(err)
		}
		rows := gameOptionPointerCaptions()
		for i := range rows {
			rows[i].line = -1
		}
		checkPointerCaptions(t, app, "game options", nil, rows...)
		if got := app.GameOptionWords().Hints[ui.GameOptionAutoHealing]; got != "" {
			t.Errorf("absent AutoHealing group has hint %q", got)
		}
	})
	f, app, s, _ := secondTownOne(t)
	s.CloseTip()
	// The first pointer event only sets the starting position.
	if err := app.HeadlessPointer("hover", 5, 5); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	main := LoadTextTable(f.Archives.Containers, MainTextPath, f.textCode())
	checkPointerCaptions(t, app, "square", main,
		pointerCaption{image.Pt(150, 370), 236}, pointerCaption{image.Pt(280, 300), 233},
		pointerCaption{image.Pt(205, 170), 237}, pointerCaption{image.Pt(375, 330), 235}, pointerCaption{image.Pt(505, 340), 234})
	if err := app.HeadlessActivate("TAVERN"); err != nil {
		t.Fatal(err)
	}
	s.CloseTip()
	checkPointerCaptions(t, app, "inn", main, pointerCaption{image.Pt(554, 90), -1})
	shopTap(t, app, image.Pt(622, 253), "press", "release")
	checkPointerCaptions(t, app, "inn hero", main, pointerCaption{image.Pt(520, 286), 155}, pointerCaption{image.Pt(520, 296), 156})
	if err := app.HeadlessActivate("EXIT"); err != nil {
		t.Fatal(err)
	}
	secondShopEnter(t, f, app, s)
	checkPointerCaptions(t, app, "pack", main, pointerCaption{image.Pt(240, 393), 58}, pointerCaption{image.Pt(16, 410), 54}, pointerCaption{image.Pt(450, 410), 55})
}
