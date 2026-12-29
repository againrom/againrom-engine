package ui

import (
	"image"
	"time"
)

// ScreenHandler is everything the application asks of a screen by its
// identity; a nil member is a question the screen has no part in.
//
//   - Name is the screen's name in scenarios and reports.
//   - Cursor is the cursor an arrival at the screen ends its surface transition
//     on. The four decoded ones are the menu's select (MENU-CURSOR-046) and the
//     default of generation, map and town (TOWN-372, Medium on which routine is
//     which surface). A screen with none runs no transition, and the previous
//     screen's cursor stays current.
//   - Step runs one tick of input and reports whether the program should exit;
//     App.step's deferred steps read the input as Step leaves it.
//   - OwnsTick runs Step ahead of the shared input steps (cover, focus,
//     cheats, Escape, function keys) and ends the tick there.
//   - Escape unwinds the screen by one step; without it Escape exits the program.
//   - Compose builds the screen's CPU frame, or reports that it has none.
//   - Draw paints the screen onto the application canvas.
//   - Page answers the list page the screen shows; nil when it shows none.
//   - List is the screen's list, and Rows its rows where it holds no list.
//   - PlainRows: the rows are UTF-8, encoded when drawn, not the font's bytes.
//   - Music answers the music the screen asks for and false to keep the list
//     beneath it; nil owns no scene.
//   - OverMenu reports whether the screen shows a window over the game menu.
//   - Panel is the window the screen shows where it has no list page or menu
//     page; whole says no menu frame closes round it.
type ScreenHandler struct {
	PlainRows bool

	Name     string
	Cursor   string
	Step     func(a *App, in *appInput, now time.Time) (exit bool)
	OwnsTick bool
	Escape   func(f *flow)
	Compose  func(a *App) (*image.RGBA, error)
	Draw     func(a *App)
	Page     func(f *flow) (pageView, bool)
	List     func(f *flow) *Picker
	Rows     func(a *App) []PickerRow
	Music    func(a *App) (next musicRequest, replace bool)
	OverMenu func(f *flow) bool
	Panel    func(f *flow) (panel image.Rectangle, whole bool)
	// Tune takes the music cue the screen holds, and MusicAreas are the areas
	// and hero its music follows.
	Tune       func(f *flow) (index int, ok bool)
	MusicAreas func(f *flow) musicAreaSource
	// Post puts a message on the screen's own message line, false for none.
	Post func(f *flow, message string) bool
	// Activate presses the control the harness names; nil chooses a row of
	// List.
	Activate func(a *App, target string) error
	// Tip is the hover target at p of the native frame, nil for none.
	Tip func(a *App, p image.Point) tooltipTarget
}

// screenHandlers is the registry, keyed by Screen.
var screenHandlers = map[Screen]ScreenHandler{}

func init() {
	screenHandlers[ScreenCutscene] = ScreenHandler{Name: "cutscene"}
	screenHandlers[ScreenCutsceneLibrary] = ScreenHandler{
		Name:     "cutscenes",
		Cursor:   "default",
		Step:     stepMediaScreen,
		OwnsTick: true,
		Compose:  func(a *App) (*image.RGBA, error) { return a.composeCutsceneLibrary(), nil },
		Draw:     drawMediaScreen,
		Music:    keepsMusic,
		Rows: func(a *App) []PickerRow {
			var titles []string
			for _, entry := range a.seenCutscenes() {
				titles = append(titles, entry.Title)
			}
			return choosableRows(titles)
		},
		Activate: (*App).headlessCutscene,
	}
	screenHandlers[ScreenCredits] = ScreenHandler{
		Name:     "credits",
		Cursor:   "default",
		Step:     stepMediaScreen,
		OwnsTick: true,
		Compose:  func(a *App) (*image.RGBA, error) { return a.composeCredits(), nil },
		Draw:     drawMediaScreen,
		Music:    playsMusic(MusicCredits),
	}
	screenHandlers[ScreenMap] = ScreenHandler{
		Name:   "map",
		Cursor: "default",
		Step:   (*App).stepMap,
		// Escape opens the mini-menu; its EXIT row leaves the mission.
		Escape: func(f *flow) { f.openGameMenu(ScreenMap) },
		Music:  playsMusic(MusicMission),
		Tune: func(f *flow) (int, bool) {
			if f.viewer == nil {
				return 0, false
			}
			return f.viewer.TakeMusicTune()
		},
		MusicAreas: func(f *flow) musicAreaSource {
			if f.viewer == nil {
				return musicAreaSource{}
			}
			return f.viewer.musicAreas
		},
		Post: func(f *flow, message string) bool {
			if f.viewer != nil {
				f.viewer.PostMessage(message, MessageWhite, 15*time.Second)
			}
			return f.viewer != nil
		},
		Activate: (*App).headlessActivateNotice,
	}
	screenHandlers[ScreenEnding] = ScreenHandler{
		Name:   "ending",
		Cursor: "default",
		Escape: (*flow).endingBack,
		Rows:   func(a *App) []PickerRow { return choosableRows(a.flow.endingButtons()) },

		PlainRows: true,
		Step: func(a *App, in *appInput, _ time.Time) bool {
			a.stepEnding(*in)
			return false
		},
		Compose: (*App).composeEndingScreen,
		Draw:    (*App).drawEnding,

		Activate: (*App).headlessEnding,
	}
	screenHandlers[ScreenMenu] = ScreenHandler{
		Name:   "menu",
		Cursor: "select",
		Step:   func(a *App, in *appInput, _ time.Time) bool { return a.stepMenu(*in) },
		Compose: func(a *App) (*image.RGBA, error) {
			pix := a.assets.Compose(a.sel.State())
			a.drawMenuLabel(pix)
			a.drawModMenuEntries(pix)
			a.composeMenuBox(pix)
			return pix, nil
		},
		Draw:  (*App).drawMenu,
		Tip:   (*App).menuEntryTip,
		Music: playsMusic(MusicMenu),

		Activate: (*App).headlessMenuButton,
	}
	screenHandlers[ScreenPicker] = ScreenHandler{
		Name: "picker",
		Escape: func(f *flow) {
			f.toMenu()
			f.clearMessage()
		},
		List: func(f *flow) *Picker { return f.picker },

		PlainRows: true,
		Step: func(a *App, in *appInput, _ time.Time) bool {
			a.stepPicker(*in)
			return false
		},
		Draw:  (*App).drawPicker,
		Tip:   (*App).pickerTooltip,
		Music: playsMusic(MusicCampaign),
	}
	screenHandlers[ScreenChargen] = ScreenHandler{
		Name:   "chargen",
		Music:  playsMusic(MusicChargen),
		Cursor: "default",
		// Generation returns to the screen it was armed from, a picker with
		// the player's place in it kept.
		Escape: func(f *flow) {
			f.setScreen(f.chargenBack)
			f.clearMessage()
		},
		Step: func(a *App, in *appInput, now time.Time) bool {
			a.stepChargen(*in, now)
			return false
		},
		Compose: (*App).composeChargenScreen,
		Draw:    (*App).drawChargen,
		Tip:     (*App).chargenTooltip,
	}
	screenHandlers[ScreenTown] = ScreenHandler{
		Name:   "town",
		Cursor: "default",
		Escape: (*flow).escapeTown,
		List:   func(f *flow) *Picker { return f.townList },
		Step: func(a *App, in *appInput, now time.Time) bool {
			a.holdMapUnderCover(*in, now)
			if a.flow.screen == ScreenTown && !a.stepTownMods(*in) {
				a.stepTownAt(*in, now)
			}
			return false
		},
		Compose: (*App).composeTownScreen,
		Draw:    (*App).drawTown,
		Music:   townMusic,
		Tune:    townTune,
		Tip:     (*App).townTooltip,

		Activate: (*App).headlessActivateTown,
	}
	screenHandlers[ScreenGameMenu] = ScreenHandler{
		Name:   "gamemenu",
		Escape: (*flow).closeGameMenu,
		List:   func(f *flow) *Picker { return f.menuList },
		Step: func(a *App, in *appInput, now time.Time) bool {
			a.holdMapUnderMenu(*in, now)
			return a.stepGameMenu(*in)
		},
		Compose:  (*App).composeTownScreen,
		Draw:     (*App).drawTown,
		Music:    keepsMusic,
		OverMenu: func(*flow) bool { return true },
		Tip:      (*App).settingsTooltip,
	}
	screenHandlers[ScreenLoad] = listPageHandler("load",
		func(a *App, in appInput, now time.Time) { a.flow.menuPlacement().underlay.hold(a, in, now) },
		func(f *flow) (pageView, bool) { return f.loadView(), true },
		func(f *flow) bool { return f.loadBack == ScreenGameMenu })
	screenHandlers[ScreenSave] = listPageHandler("save", (*App).holdMapUnderMenu, (*flow).saveView,
		func(f *flow) bool { return f.saveScreen != nil && f.saveScreen.page.overMenu() })
	screenHandlers[ScreenDocuments] = ScreenHandler{
		Name: "documents",
		// Escape is this build's own way out beside OK (DIV-304).
		Escape: (*flow).closeCover,
		Music:  keepsMusic,
		Panel:  func(*flow) (image.Rectangle, bool) { return docSheetRect, true },
		Step: func(a *App, in *appInput, now time.Time) bool {
			a.holdMapUnderCover(*in, now)
			a.stepDocuments(*in)
			return false
		},
		Compose: func(a *App) (*image.RGBA, error) { return composeDocumentsPanel(a.flow.docPanel), nil },
		Draw: func(a *App) {
			// The panel covers the whole canvas, so nothing under it is drawn and
			// there is no fill: composeDocumentsPanel returns a full 640x480 image
			// whose every pixel it wrote.
			a.hasMenu = false
			a.writeCanvas(composeDocumentsPanel(a.flow.docPanel))
		},
	}
}

// listPageHandler is a list page screen: what the screen holds under the
// page, and the page it shows. Every list page screen steps, composes and
// draws through the page's one builder.
func listPageHandler(name string, hold func(a *App, in appInput, now time.Time), page func(f *flow) (pageView, bool), overMenu func(f *flow) bool) ScreenHandler {
	return ScreenHandler{
		Name:     name,
		Tip:      (*App).pageTooltip,
		Escape:   (*flow).escapePage,
		Music:    keepsMusic,
		OverMenu: overMenu,
		Step: func(a *App, in *appInput, now time.Time) bool {
			hold(a, *in, now)
			if v, ok := page(a.flow); ok {
				a.stepPage(v, *in)
			}
			return a.flow.takeMenuExit()
		},
		Compose: (*App).composeListPage,
		Draw:    (*App).drawList,
		Page:    page,
		List: func(f *flow) *Picker {
			v, _ := page(f)
			return v.list
		},
		PlainRows: true,
	}
}

// choosableRows are list rows that can each be chosen.
func choosableRows(texts []string) []PickerRow {
	var rows []PickerRow
	for _, text := range texts {
		rows = append(rows, PickerRow{Text: text, Choosable: true})
	}
	return rows
}

// stepMediaScreen steps the cutscene library or the credits.
func stepMediaScreen(a *App, in *appInput, now time.Time) bool {
	a.stepMedia(*in, now)
	return false
}

// drawMediaScreen paints the cutscene library or the credits from their CPU
// frame.
func drawMediaScreen(a *App) {
	a.hasMenu = false
	pix, _ := a.composeScreen()
	a.writeCanvas(pix)
}
