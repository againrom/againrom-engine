package ui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"slices"
	"strings"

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

// SaveList is what is on disk, newest first; a store that cannot be read is an
// empty list, which the load window's header tells.
type SaveList func() []SaveEntry

// LoadGame loads the named save and reports where the player lands: a map
// opener when the save was taken in a mission, or town when it was taken
// between missions. A nil opener without town is a save that gives no map.
type LoadGame func(name string) (open MapOpener, town bool, err error)

// SaveFileReason is why a save file did not open.
type SaveFileReason uint8

const (
	SaveFileRefused SaveFileReason = iota
	SaveFileDamaged
	SaveFileOtherGame
	SaveFileNewer
	SaveFileGone
)

// saveFileWords is what the player reads for each reason.
var saveFileWords = [...]string{
	SaveFileRefused:   "load.failure.refused",
	SaveFileDamaged:   "load.failure.damaged",
	SaveFileOtherGame: "load.failure.other_game",
	SaveFileNewer:     "load.failure.newer",
	SaveFileGone:      "load.failure.gone",
}

// SaveFileError is a LOAD seam's refusal of the save in File. Its text is
// Err's, for the log; the player reads the words of Reason.
type SaveFileError struct {
	File   string
	Reason SaveFileReason
	Err    error
}

func (e *SaveFileError) Error() string { return e.Err.Error() }
func (e *SaveFileError) Unwrap() error { return e.Err }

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
	// The first open row (R2-ENGINE-6912).
	f.menuList.Select(max(0, slices.IndexFunc(f.menuList.Rows(), func(r PickerRow) bool { return r.Choosable })))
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

// chooseGameMenu acts on the selected row. Choose refuses a disabled one for
// Enter, the accelerator and a pointer release alike.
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
	case gameMenuShowRoundList:
		f.closeGameMenu()
		f.viewer.RequestRoundResult(f.viewer.score.List)
	case gameMenuOptionsCancel:
		f.closeGameMenu()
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
		f.closeGameMenu()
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
	case gameMenuDisconnect:
		if rows := f.menuRows(); selection >= 0 && selection < len(rows) {
			f.askDisconnect(rows[selection].Mark)
		}
	case gameMenuDisconnectConfirm:
		f.confirmDisconnect()
	case gameMenuDisconnectBack:
		f.dropDisconnect()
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
		if f.leaveSession(NoticeChangeMap) {
			return
		}
		f.setMenuUp(false)
		f.setScreen(ScreenPicker)
		f.leaveMap()
		f.clearMessage()
	case gameMenuVictory:
		f.finishContinuedMission()
	case gameMenuExitMain:
		if f.leaveSession(NoticeLeave) {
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
			f.menuContext.Exit.take(f.advance, NoticeLeave)
		}
		f.setMenuUp(false)
		if f.viewer.unstoredLine() != "" {
			f.leaveTo(func() { f.menuExit = true })
			return
		}
		f.menuExit = true
	default:
		if page, focus, ok := f.menuPageForAction(action); ok {
			f.rebuildGameMenu(page, focus)
		}
	}
}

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
// leaveSession takes the game menu's exit from a multiplayer session's map by
// action: the map screen's advance seam answers the page that opens. It
// reports whether the exit was taken so.
func (f *flow) leaveSession(action NoticeAction) bool {
	if f.advance == nil || f.menuBack != ScreenMap {
		return false
	}
	dest, msg, open, taken := f.menuContext.Exit.take(f.advance, action)
	if !taken {
		return false
	}
	f.closeGameMenu()
	f.goNoticeDest(dest, msg, open)
	return true
}

// It also ends a window or page opened from the menu: the menu closed before
// the window opened (MENU-368, R2-SESSION-227).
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
	// TownRootPanel is the rectangle the town root popup asks of the dialog
	// base, which snaps and centres it; zero keeps the first game's.
	TownRootPanel image.Rectangle
	// NativeMissionWindows places hosted windows on the mission's pixel lattice.
	NativeMissionWindows bool
	// MissionBackdrop overrides the popup wash; zero keeps the notice backdrop.
	MissionBackdrop color.RGBA
	Conduct         GameMenuConduct
}

// GameMenuConduct is where the menu's confirmation pages open their focus;
// EndQuestFocus counts while the page's first row is closed.
type GameMenuConduct struct {
	EndQuestFocus  int
	AbortGameFocus int
}

// sessionMenuConduct is a session map's menu conduct in either game, the
// second game's (DIV-6712).
var sessionMenuConduct = GameMenuConduct{EndQuestFocus: 1, AbortGameFocus: 2}

// menuConduct is the open menu's conduct: the session one on a session map,
// else the game's own.
func (f *flow) menuConduct() GameMenuConduct {
	if f.menuContext.Session() {
		return sessionMenuConduct
	}
	return f.pages.menu.Conduct
}

// SetGameMenuProfile adopts the game's game-menu data.
func (a *App) SetGameMenuProfile(p GameMenuProfile) { a.flow.pages.menu = p }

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

// openLoad shows the LOAD GAME window over the screen that armed it. The list is
// read once: one rebuilt each frame would move the selection.
func (f *flow) openLoad(back Screen) { f.openListPage(back, loadListRole()) }

// openCharacters shows the list page's character role over the menu; creates
// makes its connection boxes answer Create or Join Game with Create.
func (f *flow) openCharacters(creates bool) {
	f.loadUI.connect.creates = creates
	f.showHeroFigure()
	f.openListPage(ScreenMenu, characterListRole())
}

// openListPage shows the list page in role over back: the role's rows and
// message line, with the previous page's pointer, question and removal
// cleared. It is the one builder of the page's list: the Load, Characters,
// Maps and Save roles all open and list again through it.
func (f *flow) openListPage(back Screen, role *listRole) {
	f.setScreen(role.shownOn)
	v, _ := f.openPage()
	v.ui.role = role
	v, _ = f.openPage()
	if relisted := v.page.rules().relisted; relisted != nil {
		relisted(v.ui)
	}
	v.ui.confirm, v.ui.remove = false, nil
	v.ui.mismatch, v.ui.closed = nil, nil
	v.ui.connect.stage, v.ui.renaming = connectClosed, false
	v.ui.sheet = characterSheetCache{}
	v.edit.prepared, v.edit.removePath = nil, ""
	v.ui.place = pointerPlace{}
	if !role.named {
		v.takeFocus(saveListControl)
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
	// A listing may keep the line that stands.
	if l.message != f.msg {
		f.sayEngine(l.message)
	}
}

// closeLoad returns to the screen that opened the load window.
func (f *flow) closeLoad() { f.leaveLoad("", false) }

// leaveLoad closes the page and gives the open role's answer the chosen
// entry and ok once the screen behind is back.
func (f *flow) leaveLoad(chosen string, ok bool) {
	v, open := f.openPage()
	if !open {
		v = f.loadView()
	}
	role := v.role()
	f.leaveLoadScreen(v)
	if role.answer != nil {
		role.answer(f, chosen, ok)
	}
}

// leaveLoadScreen returns to the screen that opened the load window. The game
// menu closes with a window it opened (MENU-368, R2-SESSION-227).
func (f *flow) leaveLoadScreen(v pageView) {
	v.ui.resetPointer()
	v.ui.choice.stopFeed()
	v.ui.role = nil
	back := f.loadBack
	if back == ScreenGameMenu {
		held := f.screen == ScreenSave || f.menuPlacement().underlay.shows(f.screen) == ScreenMap
		f.closeGameMenu()
		if f.menuBack == ScreenMap && !held {
			// The page did not drive the map: the pacing clock restarts, so
			// the time it was open is not repaid (MENU-368).
			f.syncCadence(true)
		}
		return
	}
	f.setScreen(back)
	f.clearMessage()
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
		v, open := f.openPage()
		if !open {
			return
		}
		if empty := v.page.rules().emptyChoice; empty != nil {
			empty(f, v)
		} else if f.failureLoad() {
			f.cancelPage(v)
		}
		return
	}
	if f.loadGame == nil || i < 0 || i >= len(f.saves) {
		return
	}
	name := f.saves[i].Name
	f.requestLoad(loadRow{say: (*flow).sayEngine, name: name}, func() (MapOpener, bool, error) { return f.loadGame(name) })
}

// loadRow is one load trigger as data: how it says a line of engine text, what
// a failure line opens with before the save's name, and the words of a finished
// load, none for a trigger that says only what the mods changed.
type loadRow struct {
	say                      func(f *flow, engine string)
	lead, name, done, modded string
	fallback                 func() string
}

// refused writes err to the log and returns the name the failure line opens
// with: the file the seam states, else the row's own name.
func (r loadRow) refused(f *flow, err error) string {
	name := r.name
	var file *SaveFileError
	if errors.As(err, &file) {
		name = file.File
	}
	if r.lead != "" {
		name = strings.TrimSuffix(r.lead+": "+name, ": ")
	}
	f.loadUI.refusal = err.Error()
	fmt.Fprintf(os.Stderr, "load: %s: %v\n", name, err)
	return name
}

// requestLoad is every load trigger: it opens the save, lets a town load under
// changed mods open the Load page's mod window, prepares the load and lets a
// load refused for the mods open that window. Without a window the row says
// the result.
func (f *flow) requestLoad(row loadRow, load func() (MapOpener, bool, error)) {
	f.loadUI.refusal = ""
	open, town, err := load()
	notice, err := loadNoticeOf(err)
	var fallback string
	if err == nil && row.fallback != nil {
		if name := row.fallback(); name != "" {
			fallback = fmt.Sprintf(f.word("quick.load_fallback"), name)
			row.done = fallback
			row.modded = fallback + ". " + row.modded
		}
	}
	if err == nil && f.openLoadNotice(notice, open, town, fallback) {
		return
	}
	if err == nil {
		err = f.loadPrepared(open, town)
	}
	name := ""
	if err != nil {
		name = row.refused(f, err)
	}
	switch {
	case f.openLoadRefusal(err):
	case err != nil:
		row.say(f, loadFailure(f.words.Engine, name, err))
	case notice != nil:
		lead := row.modded
		if notice.Reason == ModMismatchPacked || notice.Reason == ModMismatchBodies {
			lead = ""
			if row.done != "" {
				lead = row.done + ": "
			}
		}
		row.say(f, lead+f.modMismatchWindow(*notice).modMismatchText())
	case row.done != "":
		row.say(f, row.done)
	}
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
	saveRowMenu = saveRow{done: func(f *flow, message string) {
		f.rebuildGameMenu(f.menuPage, f.menuList.Selection()) // the first save opens the Load row
		f.sayInstall(message)
	}}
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

// postLine puts an install-encoded message on the shown screen's own message
// line, or on the town line where the screen has none.
func (f *flow) postLine(message string) {
	if post := screenHandlers[f.screen].Post; post == nil || !post(f, message) {
		f.sayInstall(message)
	}
}

// openLoadNotice opens the Load page, as the Load key does, with the mod window
// over a completed load that has something to tell; the town or the map opens
// when it closes. False leaves the load to its caller: no notice, or no
// installed font.
func (f *flow) openLoadNotice(notice *ModMismatch, open MapOpener, town bool, fallback string) bool {
	if notice == nil || f.menuFont == nil {
		return false
	}
	f.openLoadPage()
	f.loadUI.resetPointer()
	f.loadUI.mismatch, f.loadUI.closed = f.modMismatchWindow(*notice), func() {
		if err := f.loadPrepared(open, town); err != nil {
			f.sayEngine(err.Error())
		} else if fallback != "" {
			f.postLine(f.menuText(fallback))
		}
	}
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
	f.loadUI.mismatch, f.loadUI.refusal = f.modMismatchWindow(m), err.Error()
	return true
}

func (f *flow) loadPrepared(open MapOpener, town bool) error {
	f.kept.next = false
	// Prepare the replacement before releasing the old map. An opener can
	// refuse after the file was read; cancellation must still have a complete
	// old session, including a terminal failure panel, to return to.
	if town {
		if f.town == nil {
			return words.Refuse("load.err.notown")
		}
		f.kept.messages = messageList{}
		f.leaveMap()
		f.showTown("")
		f.loadUI.completed++
		f.resetTimedAutosave()
		return nil
	}
	if open == nil {
		return words.Refuse("load.err.nogame")
	}
	previous := f.kept.messages
	f.kept.messages = messageList{}
	if err := f.enterOpened(open); err != nil {
		f.kept.messages = previous
		return err
	}
	f.loadUI.completed++
	return nil
}

// loadFailure is what a load's message line says when a save will not open:
// WHICH save, or which key asked, then why in the engine's words (1032 return 1).
// A refusal without words of its own is told by its reason alone.
//
// The name is the row the player just chose: a player who pressed the wrong
// row sees which. The draw clips the line to pickerCols and marks the cut.
func loadFailure(book words.Book, name string, err error) string {
	if _, ok := err.(*words.Refusal); ok {
		return name + ": " + words.Said(book, err)
	}
	if _, ok := modMismatchOf(err); ok {
		return name + ": " + book.Text("load.mods.title")
	}
	reason := SaveFileRefused
	var file *SaveFileError
	if errors.As(err, &file) {
		reason = file.Reason
	}
	return name + ": " + book.Text(saveFileWords[reason])
}
