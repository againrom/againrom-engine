package ui

import (
	"errors"
	"image"
	"image/color"
	"strings"
	"time"

	"againrom/pkg/render/frame"
	"againrom/pkg/render/text"
	"againrom/pkg/render/textfit"
	"againrom/pkg/words"
)

// SaveGame is the legacy automatic-save seam. Applications configuring only
// SetSaveSeams retain it; the runtime opts into SaveDialogSeams. The bool names
// the screen behind the menu, leaving persistence to the game package.
type SaveGame func(onMap bool) (name string, err error)

// SaveEntry holds the disk token and the label from its header. Detail, when
// set, is what a page's message line shows for the selected row instead of
// the label.
type SaveEntry struct {
	Name   string
	Label  string
	Detail string `json:",omitempty"`
}

// SaveList is what is on disk, newest first.
//
// IT ANSWERS A SLICE AND NOT A SLICE AND AN ERROR. A store that cannot be read
// is an empty list here, and the load window says so with its own header — a
// second failure channel would give this screen two ways to show nothing and
// nothing to distinguish them by.
type SaveList func() []SaveEntry

// LoadGame loads the named save into whatever is behind the seam and reports
// where the player lands: a map opener when the save was taken in a mission,
// or town when it was taken between missions.
//
// THREE RETURNS, ALL IN THIS PACKAGE'S OWN VOCABULARY. A MapOpener is the shape
// four doors here already accept, a bool is a bool, and an error is a sentence.
// Nothing that crosses names a world, a mission, a party or a town model.
//
// town IS AN EXPLICIT BOOL AND NOT A NIL OPENER. "The save was taken in the
// town" and "the save could not produce an opener" are two different answers
// and a caller that had to tell them apart by a nil would get it wrong once.
type LoadGame func(name string) (open MapOpener, town bool, err error)

// menuRows is the open surface's row list, with every disable already
// resolved.
//
// THE PREDICATES WERE ANSWERED AT OPEN TIME AND ARE NOT RE-ASKED HERE, which is
// openLoad's own rule and for its reason: they read the save store, and a row
// that changed under the player's hand between the frame he aimed at and the
// frame he clicked would be picked wrong once. What this rebuilds per call is
// the row VALUES, which are constants of the surface and the two flags.
//
// SAVE IS GATED ON A STORE EXISTING AND LOAD ON THE STORE HOLDING SOMETHING
// (spec AU-7). The original gates them on an undecoded mode word and on a
// directory search for `game*.sav`; the shape — a row refused before it is
// picked rather than a failure reported after — is the same.
func (f *flow) menuRows() []gameMenuRow {
	if rows := f.menuPageRow().rows; rows != nil {
		return rows(f)
	}
	return nil
}

// withModRows appends one row for each mod screen placed in the in-game menu.
// Without a mod screen the list is returned as it came.
func (f *flow) withModRows(rows []gameMenuRow) []gameMenuRow {
	for _, i := range f.modScreenIndexes(true) {
		action := gameMenuModScreen
		if f.modUI.screens[i].Kind.isAction() {
			// An action entry belongs to a mission that can be left for its
			// town; the town menu and any other mission have no such row.
			if f.modUI.screens[i].Kind == ModActionAbandon || f.menuSurface == gameMenuTown || !f.menuContext.LeaveToTown {
				continue
			}
			action = gameMenuModAction
		}
		label, width := f.fitMenuRowLabel(f.menuDisplayText(f.modUI.screens[i].MenuLabel))
		rows = append(rows, gameMenuRow{
			Label:   label,
			Action:  action,
			Enabled: true,
			Literal: true,
			Mod:     i + 1,
			Width:   width,
		})
	}
	return rows
}

// abandonRows is the end page's abandon entry; it acts at once.
func (f *flow) abandonRows() []gameMenuRow {
	var out []gameMenuRow
	if f.menuSurface == gameMenuTown || !f.menuContext.LeaveToTown {
		return nil
	}
	for _, i := range f.modScreenIndexes(true) {
		if f.modUI.screens[i].Kind != ModActionAbandon {
			continue
		}
		label, width := f.fitMenuRowLabel(f.menuDisplayText(f.modUI.screens[i].MenuLabel))
		out = append(out, gameMenuRow{Label: label, Action: gameMenuModActionConfirm, Enabled: true, Literal: true, Mod: i + 1, Width: width})
	}
	return out
}

// fitMenuRowLabel clips a label in the install's code page to a row of the
// widest panel, marking the cut, and answers the label and its width.
func (f *flow) fitMenuRowLabel(label string) (string, int) {
	pl := f.menuGeometryProfile()
	panel := pl.widen(gameMenuPanelRect(f.menuPanelSurface(), pl), frame.W)
	room := gameMenuRowRect(panel, 0).Dx() - gameMenuTextX
	if f.menuFont == nil {
		count := func(s string) int { return len(s) }
		label = textfit.Spec{Measure: count, Unit: textfit.Byte, Side: textfit.End}.Fit(label, room/pickerAdvance)
		return label, len(label) * pickerAdvance
	}
	label = menuFit(f.menuFont).Fit(label, room)
	w, _ := f.menuFont.Measure(label)
	return label, w
}

// menuFit is how the game menu fits text in the install's code page: one byte
// one glyph, measured by the menu font, cut at the end.
func menuFit(font *text.Font) textfit.Spec {
	measure := func(s string) int {
		w, _ := font.Measure(s)
		return w
	}
	return textfit.Spec{Measure: measure, Unit: textfit.Byte, Side: textfit.End}
}

// menuEncoder is the install's rune encoder, or the ASCII one.
func (f *flow) menuEncoder() func(rune) (byte, bool) {
	if f.encodeMenuKey == nil {
		return defaultMenuKeyEncode
	}
	return f.encodeMenuKey
}

func (f *flow) menuDisplayText(s string) string {
	encode := f.menuEncoder()
	var b strings.Builder
	for _, r := range s {
		c, ok := encode(r)
		if !ok {
			c = '?'
		}
		b.WriteByte(c)
	}
	return b.String()
}

func (f *flow) readMenuSound() (enabled bool, volume int, available bool) {
	if f.menuSound == nil {
		return false, 0, false
	}
	return f.menuSound()
}

// canLoadSave answers whether LOAD has a row. It asks the front end's
// existence check when there is one and builds the list only otherwise.
func (f *flow) canLoadSave() bool {
	if f.saveList == nil {
		return false
	}
	if f.pages.loadable != nil {
		return f.pages.loadable()
	}
	return len(f.saveList()) > 0
}

func (f *flow) refreshGameMenuGates() {
	f.menuCanSave = f.saveGame != nil || f.saveDialogSeams.Prepare != nil
	f.menuCanLoad = f.canLoadSave()
	_, _, f.menuCanSound = f.readMenuSound()
}

func (f *flow) rebuildGameMenu(page gameMenuPage, selection int) {
	if f.menuPage != page {
		f.settingsHold = settingsHold{}
		f.dropMenuPage()
		f.menuPage = page
		if open := f.menuPageRow().open; open != nil {
			open(f)
		}
	}
	row := f.menuPageRow()
	if row.refresh != nil {
		row.refresh(f)
	}
	rows := f.menuRows()
	f.menuList = NewPicker(gameMenuPickerRows(rows))
	f.menuList.SetWindow(row.listWindow.size(len(rows)))
	if row.focus == menuFocusLast {
		selection = len(rows) - 1
	}
	f.menuList.Select(selection)
	f.clearMessage()
}

// openGameMenu raises the in-game menu OVER the screen it was called from.
//
// IT IS THE ONE PLACE f.screen BECOMES ScreenGameMenu, showTown's own rule and
// for its reason: every method on that arm may then assume the list is not nil
// once the screen is showing.
//
// THE SCREEN BEHIND IT IS REMEMBERED AND NOT ASSUMED (0143 plan D-5). It opens
// from two screens and a constant would send the player somewhere he was not.
// Since 0158 that memory decides two more things: which of the two surfaces is
// built, and what is drawn behind the panel.
//
// THE VIEWER IS TOLD. Raising the viewer's own popup answer is the whole of
// how this menu stops the world, pins the camera, holds the ambient clock
// and darkens the map — one flag, four readers, and no condition beside
// any of them.
func (f *flow) openGameMenu(back Screen) {
	f.menuSurface = gameMenuMission
	if back == ScreenTown {
		f.menuSurface = gameMenuTown
	}
	f.menuContext = GameMenuContext{Campaign: f.menuSurface == gameMenuMission}
	if f.menuSurface == gameMenuMission && f.viewer != nil {
		f.menuContext = f.viewer.readGameMenuContext()
	}
	f.menuBack = back
	f.rebuildGameMenu(gameMenuRoot, 0)
	f.setScreen(ScreenGameMenu)
	f.setMenuUp(true)
}

// setMenuUp raises or lowers the viewer's half of the popup answer. It is safe
// on a front-end holding no viewer, which is every town session and every test
// that never opened a map.
func (f *flow) setMenuUp(up bool) {
	if f.viewer != nil {
		f.viewer.menuUp = up
		f.viewer.menuBackdrop = f.pages.menu.placement().wash
	}
}

// chooseGameMenu acts on the selected row.
//
// A DISABLED ROW NEVER REACHES THE SWITCH: Choose refuses an unchoosable
// row, which is the one gate for Enter, for the accelerator and for a
// pointer release alike.
//
// END QUEST AND ABORT GAME DO NOT LEAVE HERE. They raise their decoded,
// different confirmation pages; only a destination row runs an exit.
// Cancellation therefore changes no session state and returns through the same
// root rebuild as every nested page.
func (f *flow) chooseGameMenu() {
	if f.screen != ScreenGameMenu || f.menuList == nil {
		return
	}
	rows := f.menuRows()
	i, ok := f.menuList.Choose()
	if !ok || i < 0 || i >= len(rows) {
		return
	}
	f.applyGameMenuAction(rows[i].Action)
}

// applyGameMenuAction is shared by validated menu rows and the original
// function-key routes. Keyboard context gates are not menu-row availability:
// F3 may open an empty Load list even when the root's Load row is disabled.
func (f *flow) applyGameMenuAction(action gameMenuAction) {
	selection := 0
	if f.menuList != nil {
		selection = f.menuList.Selection()
	}
	if o, ok := actionOption(action); ok {
		if f.gameOptions.draft != nil {
			f.cycleDraftOption(o)
			f.rebuildGameMenu(gameMenuGameOptionsPage, selection)
		} else {
			f.cycleGameOption(o)
		}
		return
	}
	switch action {
	case gameMenuReturn:
		f.closeGameMenu()
	case gameMenuOptionsCancel:
		f.leaveMenuWindow(0)
	case gameMenuTimedAutosave:
		if d := f.gameOptions.draft; d != nil {
			d.autosave.Enabled = !d.autosave.Enabled
		}
		f.rebuildGameMenu(gameMenuGameOptionsPage, selection)
	case gameMenuAutosaveMinutes:
		if d := f.gameOptions.draft; d != nil {
			d.autosave.Minutes = min(d.autosave.Minutes+1, MaxAutosaveMinutes)
		}
		f.rebuildGameMenu(gameMenuGameOptionsPage, selection)
	case gameMenuPageReturn:
		if keep := f.menuPageRow().keep; keep != nil && !keep(f, selection) {
			return
		}
		f.leaveMenuWindow(0)
	case gameMenuAcknowledgments:
		f.soundOptions.acknowledgments = !f.soundOptions.acknowledgments
		f.rebuildGameMenu(gameMenuSoundOptionsPage, selection)
	case gameMenuMusicTracks, gameMenuMusicRandom, gameMenuMusicPlay, gameMenuMusicStop:
		f.chooseMusicOption(action)
	case gameMenuSave:
		if !f.savePoint(saveMenuAction).open() {
			return
		}
		if f.saveDialogSeams.Prepare != nil {
			f.openSaveDialog()
			return
		}
		if f.saveGame == nil {
			f.sayEngine(f.word("save.nowhere"))
			return
		}
		f.requestSave(saveRowMenu, func() (string, error) {
			_, err := f.saveGame(f.menuBack == ScreenMap)
			return "", err
		})
	case gameMenuModScreen:
		if rows := f.menuRows(); selection >= 0 && selection < len(rows) && rows[selection].Mod > 0 {
			f.openModScreen(rows[selection].Mod-1, ScreenGameMenu, selection)
		}
	case gameMenuModAction:
		if rows := f.menuRows(); selection >= 0 && selection < len(rows) && rows[selection].Mod > 0 {
			f.modUI.pending = rows[selection].Mod
			f.rebuildGameMenu(gameMenuModActionConfirmation, 1)
		}
	case gameMenuModActionConfirm:
		if rows := f.menuRows(); selection >= 0 && selection < len(rows) && rows[selection].Mod > 0 {
			f.runModAction(rows[selection].Mod - 1)
		}
	case gameMenuLoad:
		f.setMenuUp(false)
		f.openLoad(ScreenGameMenu)
	case gameMenuDiplomacyMark:
		if rows := f.menuRows(); selection >= 0 && selection < len(rows) {
			f.toggleDiplomacyMark(rows[selection].Mark)
		}
		f.rebuildGameMenu(gameMenuDiplomacyPage, selection)
	case gameMenuToggleTips:
		if f.gameOptions.draft != nil {
			f.toggleDraftTips()
			f.rebuildGameMenu(gameMenuGameOptionsPage, selection)
		} else if f.menuTips != nil && f.setMenuTips != nil {
			f.setMenuTips(!f.menuTips())
			f.rebuildGameMenu(gameMenuGameOptionsPage, selection)
		}
	case gameMenuSpeedDown, gameMenuSpeedUp:
		delta := -1
		if action == gameMenuSpeedUp {
			delta = 1
		}
		if f.gameOptions.draft != nil {
			f.setDraftSpeed(f.gameOptions.draft.speed + delta)
		} else {
			f.stepMenuSpeed(delta)
		}
		f.rebuildGameMenu(gameMenuGameOptionsPage, selection)
	case gameMenuTooltipDelay:
		if f.gameOptions.draft != nil {
			f.cycleDraftTooltipDelay()
			f.rebuildGameMenu(gameMenuGameOptionsPage, selection)
			return
		}
		err := f.cycleTooltipDelay()
		f.rebuildGameMenu(gameMenuGameOptionsPage, selection)
		if err != nil {
			f.sayInstallThenEngine(f.menuWord("tooltip.not_saved"), err.Error())
		}
	case gameMenuMusicVolume, gameMenuEffectsVolume, gameMenuSpeechVolume:
		if channel, ok := soundActionChannel(action); ok && f.soundOptions.Read != nil {
			f.setSoundOption(channel, f.soundOptions.Read()[channel]+5)
		}
	case gameMenuToggleSound, gameMenuVolumeDown, gameMenuVolumeUp:
		enabled, volume, available := f.readMenuSound()
		if !available || f.setMenuSound == nil {
			return
		}
		switch action {
		case gameMenuToggleSound:
			enabled = !enabled
		case gameMenuVolumeDown:
			volume -= 25
		case gameMenuVolumeUp:
			volume += 25
		}
		if volume < 0 {
			volume = 0
		}
		if volume > 100 {
			volume = 100
		}
		err := f.setMenuSound(enabled, volume)
		f.rebuildGameMenu(gameMenuSoundOptionsPage, selection)
		if err != nil {
			f.sayInstallThenEngine(f.menuWord("sound.not_saved"), err.Error())
			if f.soundOptions.Read != nil {
				f.sayInstallThenEngine(f.soundOptions.Words.NotSaved, err.Error())
			}
		}
	case gameMenuTestSound:
		// Playback is the action itself and therefore stays in App, the tier
		// that owns the optional audio device. The production wrapper emits
		// UISoundOptionsTest when this accepted action is dispatched.
	case gameMenuConfirmEndQuest:
		if f.changeSessionMap(true) {
			return
		}
		if f.leaveSession() {
			return
		}
		f.setMenuUp(false)
		f.setScreen(ScreenPicker)
		f.leaveMap()
		f.clearMessage()
	case gameMenuVictory:
		f.finishContinuedMission()
	case gameMenuExitMain:
		if f.leaveSession() {
			return
		}
		f.setMenuUp(false)
		if f.viewer != nil {
			f.viewer.StopAmbient()
		}
		f.toMenu()
		f.clearMessage()
	case gameMenuExitWindows:
		if f.advance != nil && f.menuBack == ScreenMap {
			f.menuContext.Exit.take(f.advance)
		}
		f.setMenuUp(false)
		f.menuExit = true
	default:
		if page, focus, ok := f.menuPageForAction(action); ok {
			f.rebuildGameMenu(page, focus)
		}
	}
}

// DIV-140
func (f *flow) chooseGameMenuAccelerator(r rune, before ...func(gameMenuAction)) bool {
	if f.screen != ScreenGameMenu || f.menuList == nil {
		return false
	}
	encode := f.menuEncoder()
	sel := f.menuSelector()
	b, ok := encode(r)
	if !ok {
		return false
	}
	c := gameMenuLower(b, sel)
	for i, row := range f.menuRows() {
		accelerator, marked := row.accelerator(sel)
		if !marked || accelerator != c {
			continue
		}
		f.menuList.Select(i)
		if row.Enabled && len(before) > 0 && before[0] != nil {
			before[0](row.Action)
		}
		f.chooseGameMenu()
		return true
	}
	return false
}

// menuSelector is the language selector the open menu's own font carries, 0
// (identity) when no font was set — the debug-font path and every
// hand-assembled test flow.
func (f *flow) menuSelector() int {
	if f.menuFont == nil {
		return 0
	}
	return f.menuFont.Selector
}

// defaultMenuKeyEncode is the ASCII-only encoder chooseGameMenuAccelerator
// falls back to when no install seam was wired (cmd/mapview, every
// hand-assembled test flow) — the same behaviour this package had before
// 1014 for every rune it could reach at all.
func defaultMenuKeyEncode(r rune) (byte, bool) {
	if r < 0x20 || r > 0x7e {
		return 0, false
	}
	return byte(r), true
}

// closeGameMenu returns to the screen the menu was opened from. It is the
// return row and it is Escape on this screen, one statement for both.
// leaveSession takes the game menu's exit from a multiplayer session's map:
// the map screen's advance seam ends the session and answers the character
// list. It reports whether the exit was taken so.
func (f *flow) leaveSession() bool {
	if f.advance == nil || f.menuBack != ScreenMap {
		return false
	}
	dest, msg, open, taken := f.menuContext.Exit.take(f.advance)
	if !taken {
		return false
	}
	f.closeGameMenu()
	f.goNoticeDest(dest, msg, open)
	return true
}

func (f *flow) closeGameMenu() {
	f.dropMenuPage()
	f.setMenuUp(false)
	f.setScreen(f.menuBack)
	f.menuPage = gameMenuRoot
	f.menuList = nil
	f.menuContext = GameMenuContext{}
	f.clearMessage()
}

// GameMenuProfile is one game's game-menu data. The zero value is the first
// game's behaviour.
type GameMenuProfile struct {
	Rows GameMenuRows
	// TownRootPanel is the town root popup's panel; zero keeps the decoded one.
	TownRootPanel image.Rectangle
	// NativeMissionWindows places hosted windows on the mission's pixel lattice.
	NativeMissionWindows bool
	// MissionBackdrop overrides the popup wash; zero keeps the notice backdrop.
	MissionBackdrop color.RGBA
	// ShadowInPanel keeps the menu window's frame shadow in the panel's own
	// picture, toned where the picture is empty; otherwise the shadow remaps
	// the scene under the panel (MENU-ART-014, DIV-2725).
	ShadowInPanel bool
	// WindowsCloseMenu makes the last button of a window opened from the menu
	// (and Escape on it) close the window and the menu, back to the screen
	// behind; otherwise it returns to the menu's root.
	WindowsCloseMenu bool
	// EndQuestFocus and AbortGameFocus are the row each confirmation page
	// opens with focus on.
	EndQuestFocus  int
	AbortGameFocus int
	// DiplomacyColumns are the Diplomacy Settings window's columns in order,
	// one under each header word after the first; nil is the first game's.
	DiplomacyColumns []DiplomacyColumn
	// DiplomacyBars is how many player bars that window shows; zero is the
	// first game's seven.
	DiplomacyBars int
	// Session is a multiplayer session's conduct, one row for either game;
	// nil keeps the fields above.
	Session *GameMenuConduct
}

// GameMenuConduct is how the menu's windows close and where its
// confirmation pages open their focus.
type GameMenuConduct struct {
	WindowsCloseMenu bool
	EndQuestFocus    int
	AbortGameFocus   int
}

// menuConduct is the open menu's conduct: the session row on a session map,
// else the game's own fields.
func (f *flow) menuConduct() GameMenuConduct {
	p := f.pages.menu
	if p.Session != nil && f.menuContext.Session() {
		return *p.Session
	}
	return GameMenuConduct{WindowsCloseMenu: p.WindowsCloseMenu, EndQuestFocus: p.EndQuestFocus, AbortGameFocus: p.AbortGameFocus}
}

// SetGameMenuProfile adopts the game's game-menu data.
func (a *App) SetGameMenuProfile(p GameMenuProfile) { a.flow.pages.menu = p }

// leaveMenuWindow ends a window or page opened from the menu by the game's
// profile: the whole menu closes, or the root shows again.
func (f *flow) leaveMenuWindow(selection int) {
	if f.menuConduct().WindowsCloseMenu {
		f.closeGameMenu()
		return
	}
	f.rebuildGameMenu(gameMenuRoot, selection)
}

func (f *flow) menuPanelSurface() gameMenuSurface {
	if f.menuPageRow().panel == menuPanelTown {
		return gameMenuTown
	}
	return f.menuSurface
}

func (f *flow) takeMenuExit() bool {
	exit := f.menuExit
	f.menuExit = false
	return exit
}

// openLoad shows the LOAD GAME window over the screen that armed it.
//
// THE LIST IS READ HERE AND NOT PER FRAME. A save written while the window is
// open is a state this story does not produce — the only writer is the mini-menu
// behind it — and a list rebuilt every frame would move the selection under the
// player's hand.
func (f *flow) openLoad(back Screen) { f.openListPage(back, loadListRole()) }

// openCharacters shows the list page's character role over the menu.
func (f *flow) openCharacters() { f.openListPage(ScreenMenu, characterListRole()) }

// openListPage shows the list page in role over back: the role's rows and
// message line, with the previous page's pointer, question and removal
// cleared. It is the one builder of the page's list: the Load, Characters,
// Maps and Save roles all open and list again through it.
func (f *flow) openListPage(back Screen, role *listRole) {
	f.setScreen(role.shownOn)
	v, _ := f.openPage()
	v.ui.role = role
	v, _ = f.openPage()
	if !v.page.preserveListPointer {
		v.ui.resetPointer()
	}
	v.ui.confirm, v.ui.remove = false, nil
	v.ui.mismatch, v.ui.mismatchTown = nil, false
	v.ui.connect.stage = connectClosed
	v.ui.sheet = characterSheetCache{}
	v.edit.prepared, v.edit.removePath = nil, ""
	if !role.named {
		v.edit.listFocus = true
	}
	l := role.list(f, v)
	rows := v.page.Rows
	if rows <= 0 {
		rows = loadVisibleRows
	}
	*v.slots.saves = l.saves
	*v.slots.list = NewPicker(l.rows).SetWindow(rows)
	v.edit.lead = l.lead
	f.loadBack = back
	f.menuPlacement().underlay.raise(f)
	f.sayInstall(l.message)
}

// closeLoad returns to the screen that opened the load window.
func (f *flow) closeLoad() { f.leaveLoad("", false) }

// leaveLoad closes the page and gives the open role's answer the chosen
// entry and ok once the screen behind is back. A role that reports shows the
// chosen text on the menu's message line.
func (f *flow) leaveLoad(chosen string, ok bool) {
	v, open := f.openPage()
	if !open {
		v = f.loadView()
	}
	role := v.role()
	message := ""
	if role.reports {
		message = chosen
	}
	f.leaveLoadScreen(v, message)
	if role.answer != nil {
		role.answer(f, chosen, ok)
	}
}

// leaveLoadScreen returns to the screen that opened the load window. A
// GameMenu return is more than a screen assignment: the load window
// deliberately lowered the viewer's popup flag, and the root's availability
// may have changed while the list was visible. Restore both before
// ScreenGameMenu can be driven again so its first visible frame holds, rather
// than repays, the elapsed map and ambient-animation span.
func (f *flow) leaveLoadScreen(v pageView, message string) {
	keepsRow := v.role().keepsMenuRow
	v.ui.resetPointer()
	v.ui.role = nil
	back := f.loadBack
	if back == ScreenGameMenu && f.menuConduct().WindowsCloseMenu {
		f.closeGameMenu()
		return
	}
	if back == ScreenGameMenu {
		selection := 0
		if keepsRow && f.menuList != nil {
			selection = f.menuList.Selection()
		}
		f.rebuildGameMenu(gameMenuRoot, selection)
		f.setMenuUp(true)
	}
	f.setScreen(back)
	f.sayInstall(message)
}

// chooseLoad is Ok on the open list page: the open role's accept.
func (f *flow) chooseLoad() {
	if f.screen != ScreenLoad || f.loadList == nil {
		return
	}
	if accept := f.loadUI.openRole().accept; accept != nil {
		accept(f)
	}
}

// loadChosen loads the selected save.
//
// A REFUSAL LEAVES THE PLAYER ON THE LIST with the reason on the message line
// and the row STILL CHOOSABLE — unlike the map list, which marks a row that
// would not load. A file that failed to read says nothing about the next one,
// and a mark here would outlive nothing: the list is rebuilt every time the
// window opens.
func (f *flow) loadChosen() {
	i, ok := f.loadList.Choose()
	if !ok {
		return
	}
	if f.loadGame == nil || i < 0 || i >= len(f.saves) {
		return
	}
	name := f.saves[i].Name
	notice, handled, err := f.loadRequest(func() (MapOpener, bool, error) { return f.loadGame(name) })
	if handled {
		return
	}
	if err == nil && notice != nil {
		f.sayEngine(f.modMismatchWindow(*notice).modMismatchText())
	}
	if err != nil {
		f.sayEngine(loadFailure(f.words.Engine, name, err))
	}
}

// loadRequest is the one load: it opens the save, lets a town load under
// changed mods open the Load page's mod window, prepares the load and lets a
// load refused for the mods open that window. handled reports that a window
// took the result; otherwise the notice and the error are the caller's to say.
func (f *flow) loadRequest(load func() (MapOpener, bool, error)) (notice *ModMismatch, handled bool, err error) {
	open, town, err := load()
	notice, err = loadNoticeOf(err)
	if err == nil && f.openLoadNotice(notice, town) {
		return notice, true, nil
	}
	if err == nil {
		err = f.loadPrepared(open, town)
	}
	return notice, f.openLoadRefusal(err), err
}

// saveRow is one save trigger as data: where its acknowledgement goes, none
// for a save that answers only when it fails, and the engine word that opens
// its failure line on the message line, none to say the error alone on the
// page.
type saveRow struct {
	done   func(f *flow, message string)
	failed func(*flow) string
}

// The rows are set in init because the save page's row closes the page,
// whose path reaches the save page's commit, which reads the row.
var saveRowMenu, saveRowPage, saveRowQuick, saveRowTimed saveRow

func init() {
	saveRowMenu = saveRow{done: (*flow).sayInstall}
	saveRowPage = saveRow{done: func(f *flow, message string) { f.leaveLoad(message, true) }}
	saveRowQuick = saveRow{done: (*flow).postLine, failed: func(f *flow) string { return f.menuWord("quick.save_failed") }}
	saveRowTimed = saveRow{failed: func(f *flow) string { return f.menuWord("autosave.timed_failed") }}
}

// requestSave is every save trigger: it runs save and answers in the row's
// words, the acknowledgement followed by the notice save returns.
func (f *flow) requestSave(row saveRow, save func() (notice string, err error)) error {
	notice, err := save()
	if err != nil {
		f.saveFailed(row, err)
		return err
	}
	if row.done != nil {
		message := f.saveAcknowledgement()
		if notice != "" {
			message += " " + notice
		}
		row.done(f, message)
	}
	return nil
}

// saveAcknowledgement is the word a finished save answers with: the
// installed one, else the authored one.
func (f *flow) saveAcknowledgement() string {
	if f.words.SaveAcknowledgement != "" {
		return f.words.SaveAcknowledgement
	}
	return AuthoredWords().SaveAcknowledgement
}

// saveFailed says a save's failure in the row's words.
func (f *flow) saveFailed(row saveRow, err error) {
	if row.failed == nil {
		f.sayEngine(err.Error())
		return
	}
	f.postLine(row.failed(f) + ": " + f.menuText(words.Said(f.words.Engine, err)))
}

// postLine puts an install-encoded message on the map's message line, or on
// the town line off the map.
func (f *flow) postLine(message string) {
	if f.screen == ScreenMap && f.viewer != nil {
		f.viewer.PostMessage(message, MessageWhite, 15*time.Second)
	} else {
		f.sayInstall(message)
	}
}

// openLoadNotice opens the Load page, as the Load key does, with the mod window
// over a town load completed under changed mods; the town opens when it closes.
// False leaves the load to its caller: no notice, a map, or no installed font.
func (f *flow) openLoadNotice(notice *ModMismatch, town bool) bool {
	if notice == nil || !town || f.menuFont == nil {
		return false
	}
	f.openLoadPage()
	f.loadUI.resetPointer()
	f.loadUI.mismatch, f.loadUI.mismatchTown = f.modMismatchWindow(*notice), true
	return true
}

// openLoadPage shows the Load page, as the Load key does, when another screen
// is up.
func (f *flow) openLoadPage() {
	if f.screen != ScreenLoad {
		f.openGameMenu(f.screen)
		f.applyGameMenuAction(gameMenuLoad)
	}
}

// openLoadRefusal opens the Load page's mod window over a load refused for the
// mods, listing every difference. False leaves the failure to its caller: the
// error is not a refusal over the mods, or the build has no installed font.
func (f *flow) openLoadRefusal(err error) bool {
	m, ok := modMismatchOf(err)
	if !ok || f.menuFont == nil {
		return false
	}
	f.openLoadPage()
	f.loadUI.resetPointer()
	f.loadUI.mismatch = f.modMismatchWindow(m)
	return true
}

func (f *flow) loadPrepared(open MapOpener, town bool) error {
	f.kept.next = false
	// Prepare the replacement before releasing the old map. An opener can
	// refuse after the file was read; cancellation must still have a complete
	// old session, including a terminal failure panel, to return to.
	if town {
		if f.town == nil {
			return errors.New(f.word("load.err.notown"))
		}
		f.leaveMap()
		f.showTown("")
		f.loadUI.completed++
		f.resetTimedAutosave()
		return nil
	}
	if open == nil {
		return errors.New(f.word("load.err.nogame"))
	}
	if err := f.enterOpened(open); err != nil {
		return err
	}
	f.loadUI.completed++
	return nil
}

// loadFailure is what the load window's message line says when a save will
// not open: WHICH save, then why (1032 return 1).
//
// The name is the row the player just chose. It was absent before, and the
// reason alone is not enough on a list of thirty rows named by date: a player
// who pressed the wrong row reads a sentence about a save and cannot tell which
// one it is about. The line is clipped to pickerCols by the draw, which now
// marks the cut.
func loadFailure(book words.Book, name string, err error) string {
	reason := err.Error()
	switch reason {
	case "sim: malformed flight release run span", "sim: invalid flight release run":
		reason = book.Text("load.failure.flight")
	}
	return name + ": " + reason
}
