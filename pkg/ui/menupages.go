package ui

import (
	"fmt"
	"image"
	"slices"
)

// menuListWindow is how rebuildGameMenu sizes the menu picker's window.
type menuListWindow uint8

const (
	// menuWindowFixed caps the picker at seven rows.
	menuWindowFixed menuListWindow = iota
	// menuWindowAll shows every row of the page, with at least seven slots.
	menuWindowAll
)

func (w menuListWindow) size(rows int) int {
	if w == menuWindowAll && rows > 7 {
		return rows
	}
	return 7
}

// menuPageFocus is the row rebuildGameMenu selects on a page.
type menuPageFocus uint8

const (
	// menuFocusCaller selects the row the caller asked for.
	menuFocusCaller menuPageFocus = iota
	// menuFocusLast selects the page's last row.
	menuFocusLast
)

// menuPanelKind is the panel surface a plain menu page draws on.
type menuPanelKind uint8

const (
	// menuPanelCurrent draws on the surface the menu opened over.
	menuPanelCurrent menuPanelKind = iota
	// menuPanelTown draws the compact town-sized panel.
	menuPanelTown
)

// menuPageView is how a game-menu page draws and takes input.
type menuPageView struct {
	picture func(*App) *image.RGBA
	step    func(*App, appInput) bool
}

// openMenuView is the open page's own window where its row has one, its
// settings page while that is wired, else the menu's list.
func (f *flow) openMenuView() menuPageView {
	if v := f.menuPageRow().view; v.picture != nil {
		return v
	}
	if p, ok := f.settingsPage(); ok {
		return menuPageView{
			picture: func(a *App) *image.RGBA { return a.settingsPicture(p) },
			step:    func(a *App, in appInput) bool { return a.stepSettingsPage(p, in) },
		}
	}
	return menuPageView{picture: (*App).menuListPicture, step: (*App).stepMenuList}
}

// menuPageRow is one game-menu page as data: its opening action, rows,
// draft open/keep/drop lifecycle, list window, initial focus, panel surface,
// panel of its own window, optional settings page and optional view of its own.
type menuPageRow struct {
	root       bool
	modEntries bool // shows mod entries, so a new set reopens the root
	openAction gameMenuAction
	openFocus  func(*flow) int
	rows       func(*flow) []gameMenuRow
	open       func(*flow)
	refresh    func(*flow)
	poll       func(*flow) // before each frame's input
	keep       func(*flow, int) bool
	drop       func(*flow)
	listWindow menuListWindow
	focus      menuPageFocus
	panel      menuPanelKind
	window     func(*flow) image.Rectangle
	settings   func(*flow) settingsPage
	view       menuPageView
}

// gameMenuPages is the one table of game-menu pages. Shared open, apply,
// close, draw and input paths read the active page's row instead of branching
// on menuPage. Built in init because row functions reach menuPlacement, which
// reads the table.
var gameMenuPages []menuPageRow

func init() {
	gameMenuPages = []menuPageRow{
		gameMenuRoot: {
			root:       true,
			modEntries: true,
			rows:       (*flow).rootMenuRows,
			refresh:    (*flow).refreshGameMenuGates,
			listWindow: menuWindowAll,
		},
		gameMenuGameOptionsPage: {
			openAction: gameMenuGameOptions,
			rows:       (*flow).gameOptionsRows,
			open:       (*flow).openGameOptions,
			keep:       (*flow).keepGameOptions,
			drop:       (*flow).dropGameOptions,
			listWindow: menuWindowAll,
			settings:   gameOptionsPage,
		},
		gameMenuSoundOptionsPage: {
			openAction: gameMenuSoundOptions,
			rows:       (*flow).soundMenuRows,
			open:       (*flow).openSoundOptions,
			keep:       (*flow).keepSoundOptions,
			drop:       (*flow).dropSoundOptions,
			listWindow: menuWindowAll,
			settings:   soundOptionsPage,
		},
		gameMenuQuestObjectivesPage: {
			openAction: gameMenuQuestObjectives,
			rows:       (*flow).questRows,
			open:       (*flow).resetQuestObjectives,
			drop:       (*flow).resetQuestObjectives,
			focus:      menuFocusLast,
			window:     func(f *flow) image.Rectangle { return f.questLayout().Panel },
			view:       menuPageView{picture: (*App).questPicture, step: (*App).stepQuestObjectivesPage},
		},
		gameMenuDiplomacyPage: {
			openAction: gameMenuDiplomacy,
			rows:       (*flow).diplomacyRows,
			open:       (*flow).enterDiplomacy,
			keep:       (*flow).keepDiplomacyPage,
			drop:       (*flow).dropDiplomacy,
			poll:       (*flow).pollDiplomacy,
			listWindow: menuWindowAll,
			settings:   diplomacyPage,
		},
		gameMenuEndQuestConfirmation: {
			openAction: gameMenuEndQuest,
			openFocus:  (*flow).endQuestFocus,
			rows:       (*flow).endQuestRows,
			panel:      menuPanelTown,
		},
		gameMenuAbortGameConfirmation: {
			openAction: gameMenuAbortGame,
			openFocus:  func(f *flow) int { return f.menuConduct().AbortGameFocus },
			rows:       (*flow).abortGameRows,
			panel:      menuPanelTown,
		},
		gameMenuModActionConfirmation: {
			rows:       (*flow).modActionConfirmRows,
			panel:      menuPanelTown,
			modEntries: true,
		},
		gameMenuKeysPage: {
			openAction: gameMenuKeys,
			rows:       (*flow).keysPageRows,
			listWindow: menuWindowAll,
			settings:   keysPage,
		},
		gameMenuRoundPage: {
			rows:       (*flow).roundPageRows,
			drop:       (*flow).dropRoundPage,
			listWindow: menuWindowAll,
			settings:   roundPage,
		},
		gameMenuDisconnectConfirmation: {
			rows:  (*flow).disconnectRows,
			drop:  func(f *flow) { f.disconnecting = disconnectQuestion{} },
			panel: menuPanelTown,
		},
	}
}

func (f *flow) menuPageRow() menuPageRow {
	if f.menuPage >= 0 && int(f.menuPage) < len(gameMenuPages) {
		return gameMenuPages[f.menuPage]
	}
	return gameMenuPages[gameMenuRoot]
}

func (f *flow) dropMenuPage() {
	if drop := f.menuPageRow().drop; drop != nil {
		drop(f)
	}
}

func (f *flow) menuPageForAction(action gameMenuAction) (gameMenuPage, int, bool) {
	if action == 0 {
		return 0, 0, false
	}
	for i, row := range gameMenuPages {
		if row.openAction == action {
			focus := 0
			if row.openFocus != nil {
				focus = row.openFocus(f)
			}
			return gameMenuPage(i), focus, true
		}
	}
	return 0, 0, false
}

func (f *flow) rootMenuRows() []gameMenuRow {
	state := gameMenuRowState{
		campaign:       f.menuContext.Campaign,
		canSave:        f.menuCanSave,
		canLoad:        f.menuCanLoad,
		canSound:       f.menuCanSound,
		townSaveClosed: !f.savePoint(saveMenuRow).open(),
		session:        f.menuContext.Session(),
		arena:          f.viewer != nil && f.viewer.score.List.Title != "",
	}
	rows := gameMenuRootRows(f.pages.menu.rowsAt(f.menuSurface), f.words, state)
	for i := range rows {
		if rows[i].Action == gameMenuKeys {
			rows[i].Label = f.menuText(rows[i].Label)
		}
	}
	return f.withModRows(rows)
}

func (f *flow) soundMenuRows() []gameMenuRow {
	if f.soundOptions.Read != nil {
		return f.soundOptionRows()
	}
	enabled, volume, available := f.readMenuSound()
	if !available {
		return []gameMenuRow{literalMenuRow("SOUND DEVICE UNAVAILABLE"), pageReturnRow()}
	}
	state := "OFF"
	if enabled {
		state = "ON"
	}
	return []gameMenuRow{
		{Label: "~SOUND: " + state, Fallback: 'S', Action: gameMenuToggleSound, Enabled: f.setMenuSound != nil},
		{Label: fmt.Sprintf("VOLUME ~DOWN: %d", volume), Fallback: 'D', Action: gameMenuVolumeDown, Enabled: f.setMenuSound != nil && volume > 0},
		{Label: fmt.Sprintf("VOLUME ~UP: %d", volume), Fallback: 'U', Action: gameMenuVolumeUp, Enabled: f.setMenuSound != nil && volume < 100},
		{Label: "~TEST SOUND", Fallback: 'T', Action: gameMenuTestSound, Enabled: true},
		pageReturnRow(),
	}
}

func (f *flow) endQuestRows() []gameMenuRow {
	if f.menuContext.CampaignVictory {
		rows := []gameMenuRow{{Label: f.words.MenuVictory, Fallback: 'V', Action: gameMenuVictory, Enabled: f.menuContext.VictoryAvailable}}
		rows = append(rows, f.abandonRows()...)
		return append(rows,
			gameMenuRow{Label: f.words.MenuExitMain, Fallback: 'E', Action: gameMenuExitMain, Enabled: true},
			gameMenuRow{Label: f.words.MenuExitWindows, Fallback: 'W', Action: gameMenuExitWindows, Enabled: true},
			gameMenuRow{Label: f.words.MenuReturn, Fallback: 'R', Action: gameMenuPageReturn, Enabled: true})
	}
	rows := []gameMenuRow{{Label: f.words.MenuChangeMap, Fallback: 'C', Action: gameMenuConfirmEndQuest, Enabled: true}}
	rows = append(rows, f.abandonRows()...)
	return append(rows,
		gameMenuRow{Label: f.words.MenuExitMain, Fallback: 'E', Action: gameMenuExitMain, Enabled: true},
		gameMenuRow{Label: f.words.MenuExitWindows, Fallback: 'W', Action: gameMenuExitWindows, Enabled: true},
		gameMenuRow{Label: f.words.MenuReturn, Fallback: 'R', Action: gameMenuPageReturn, Enabled: true})
}

// endQuestFocus is the row the End Quest page opens on: the first one, Victory
// or the change of the map, while it is open (R2-ENGINE-6912).
func (f *flow) endQuestFocus() int {
	if f.endQuestRows()[0].Enabled {
		return 0
	}
	return f.menuConduct().EndQuestFocus
}

func (f *flow) abortGameRows() []gameMenuRow {
	return []gameMenuRow{
		{Label: f.words.MenuExitMain, Fallback: 'E', Action: gameMenuExitMain, Enabled: true},
		{Label: f.words.MenuExitWindows, Fallback: 'W', Action: gameMenuExitWindows, Enabled: true},
		{Label: f.words.MenuReturn, Fallback: 'R', Action: gameMenuPageReturn, Enabled: true},
	}
}

func (f *flow) modActionConfirmRows() []gameMenuRow {
	i := f.modUI.pending - 1
	if i < 0 || i >= len(f.modUI.screens) {
		return []gameMenuRow{{Label: f.words.MenuReturn, Fallback: 'R', Action: gameMenuPageReturn, Enabled: true}}
	}
	label, width := f.fitMenuRowLabel(f.menuDisplayText(f.modUI.screens[i].Title))
	return []gameMenuRow{
		{Label: label, Action: gameMenuModActionConfirm, Enabled: true, Literal: true, Mod: i + 1, Width: width},
		{Label: f.words.MenuReturn, Fallback: 'R', Action: gameMenuPageReturn, Enabled: true},
	}
}

func (f *flow) openGameOptions() {
	if f.gameOptions.Read != nil {
		f.gameOptions.draft = f.newGameOptionsDraft()
	}
}

func (f *flow) keepGameOptions(selection int) bool {
	if f.gameOptions.draft == nil {
		return true
	}
	if err := f.commitGameOptions(); err != nil {
		f.rebuildGameMenu(f.menuPage, selection)
		f.sayEngine(f.gameOptionsFailure(err))
		return false
	}
	return true
}

func (f *flow) dropGameOptions() { f.gameOptions.draft = nil }

func (f *flow) openSoundOptions() {
	f.initSoundTracks()
	if f.soundOptions.ReadAcknowledgments != nil {
		f.soundOptions.acknowledgments = f.soundOptions.ReadAcknowledgments()
	}
}

func (f *flow) keepSoundOptions(_ int) bool {
	if f.soundOptions.ReadAcknowledgments != nil &&
		f.soundOptions.WriteAcknowledgments != nil &&
		f.soundOptions.acknowledgments != f.soundOptions.ReadAcknowledgments() {
		if err := f.soundOptions.WriteAcknowledgments(f.soundOptions.acknowledgments); err != nil {
			f.sayInstallThenEngine(f.soundOptions.Words.NotSaved, err.Error())
			return false
		}
	}
	return true
}

func (f *flow) dropSoundOptions() {
	f.soundOptions.list = nil
	f.soundOptions.acknowledgments = false
}

func (f *flow) openDiplomacy() {
	f.diplomacy = diplomacyWindow{relations: slices.Clone(f.menuContext.Relations)}
}

func (f *flow) keepDiplomacyPage(_ int) bool {
	f.keepDiplomacy()
	return true
}

func (f *flow) dropDiplomacy() { f.diplomacy = diplomacyWindow{} }

func (f *flow) resetQuestObjectives() {
	f.questTop, f.questPress, f.questBar = 0, windowRun{}, scrollBarInput{}
}

func (a *App) stepQuestObjectivesPage(in appInput) bool {
	a.stepQuestObjectives(in)
	return false
}
