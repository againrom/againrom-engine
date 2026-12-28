package ui

import (
	"againrom/pkg/pathdialog"
	"againrom/pkg/ui/widgetkit"
	"againrom/pkg/words"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
)

// The map editor window's keys. editorKeyRows is the one table: each row is a
// key, what it does and where the rail's help lists it. Key dispatches from
// it and the help lines are built from it, so a key the help names is a key
// the window acts on.

// helpScreen is one of the help the rail shows, chosen by the window's mode.
type helpScreen uint8

const (
	screenKeys        helpScreen = iota // no pick, panel or brush: the keys
	screenClone                         // a clone is armed
	screenDrop                          // the drop cell is armed
	screenGoal                          // a script arm's target is armed
	screenGoals                         // the script panel is open
	screenTerrain                       // the terrain brush
	screenHeight                        // the height brush
	screenObjects                       // the objects brush
	screenPassability                   // the passability brush
	screenBridge
	screenPlayers // the roster list
	screenPrompt
	screenMove
	screenPlace     // a palette's placing is armed
	screenSelection // several records are selected
	screenCount
)

// helpLine is a help line: the message id of its words, and the fewest open
// maps the live help needs before it shows (0: always).
type helpLine struct {
	Word        string
	minOpenMaps int
}

// helpEntry is a line of a help screen.
type helpEntry struct {
	screen helpScreen
	line   helpLine
}

// promptLive says when a key acts while a prompt is open.
type promptLive uint8

const (
	promptDeaf   promptLive = iota // never: the prompt takes only its own keys
	promptHears                    // always
	promptFields                   // while the prompt edits a record field
)

// keyRow is one key. A row with no key is an instruction for the pointer that
// only the help carries. A row with no help lines gives the reason it has none
// in unlisted.
type keyRow struct {
	unitTyping bool
	// typing rows act while any window's field holds the caret.
	typing   bool
	key      string
	label    string // the key as the help writes it
	live     promptLive
	act      func(e *MapEditor, key string) error
	help     []helpEntry
	unlisted string
}

const (
	unlistedSaveLine = "the bottom line names Ctrl+Z, Ctrl+Y and Ctrl+S"
	unlistedPrompt   = "the prompt names it"
	unlistedRail     = "the rail has a button for it"
	unlistedToolbar  = "the toolbar has a button for it"
	unlistedWindow   = "a window control, not a map edit"
	unlistedGroups   = "the 1..9 and Ctrl+1..9 help lines name it"
)

var (
	editorKeyRows   []keyRow
	editorKeyByName map[string]*keyRow
	editorHelp      [screenCount][]helpLine
)

// The help lines, each once.
var (
	lineMove          = helpLine{Word: "editor.keys.move"}
	lineFields        = helpLine{Word: "editor.keys.fields"}
	lineBrush         = helpLine{Word: "editor.keys.brush"}
	lineNew           = helpLine{Word: "editor.keys.new"}
	linePlayers       = helpLine{Word: "editor.keys.players"}
	lineMap           = helpLine{Word: "editor.keys.map"}
	lineMapTabs       = helpLine{Word: "editor.keys.maptabs", minOpenMaps: 2}
	lineMapTabsBack   = helpLine{Word: "editor.keys.maptabsback", minOpenMaps: 2}
	lineStructure     = helpLine{Word: "editor.keys.structure"}
	lineHelp          = helpLine{Word: "editor.keys.help"}
	lineSaveAs        = helpLine{Word: "editor.keys.saveas"}
	lineSaveMod       = helpLine{Word: "editor.keys.savemod"}
	lineArea          = helpLine{Word: "editor.keys.area"}
	linePassability   = helpLine{Word: "editor.keys.passability"}
	lineSelect        = helpLine{Word: "editor.keys.select"}
	lineSelectClick   = helpLine{Word: "editor.keys.selectclick"}
	lineCopy          = helpLine{Word: "editor.keys.copy"}
	linePrompt        = helpLine{Word: "editor.keys.prompt"}
	lineArms          = helpLine{Word: "editor.keys.arms"}
	lineRoster        = helpLine{Word: "editor.keys.roster"}
	lineRosterFields  = helpLine{Word: "editor.keys.rosterfields"}
	lineTarget        = helpLine{Word: "editor.keys.target"}
	lineTerrain       = helpLine{Word: "editor.keys.terrain"}
	lineHeight        = helpLine{Word: "editor.keys.height"}
	lineObjects       = helpLine{Word: "editor.keys.objects"}
	linePassBrush     = helpLine{Word: "editor.keys.passbrush"}
	lineBrushSize     = helpLine{Word: "editor.keys.brushsize"}
	lineCloneCell     = helpLine{Word: "editor.keys.clonecell"}
	lineDropCell      = helpLine{Word: "editor.keys.dropcell"}
	lineTargetCell    = helpLine{Word: "editor.keys.targetcell"}
	lineTargetCancel  = helpLine{Word: "editor.keys.targetcancel"}
	lineMoveCell      = helpLine{Word: "editor.keys.movecell"}
	linePlaceCell     = helpLine{Word: "editor.keys.placecell"}
	lineCancel        = helpLine{Word: "editor.keys.cancel"}
	lineRecords       = helpLine{Word: "editor.keys.records"}
	lineBack          = helpLine{Word: "editor.keys.back"}
	lineSelectionMove = helpLine{Word: "editor.keys.selectionmove"}
	lineSelectionEsc  = helpLine{Word: "editor.keys.selectionclear"}
	lineSelectBox     = helpLine{Word: "editor.keys.selectbox"}
	lineBoxMove       = helpLine{Word: "editor.keys.boxmove"}
	lineGroups        = helpLine{Word: "editor.keys.groups"}
	lineToGroup       = helpLine{Word: "editor.keys.togroup"}
	linePlace         = helpLine{Word: "editor.keys.place"}
	lineRandomTerrain = helpLine{Word: "editor.keys.randomterrain"}
	lineRandomHeights = helpLine{Word: "editor.keys.randomheights"}
	lineHeightLabels  = helpLine{Word: "editor.keys.heightlabels"}
	linePassView      = helpLine{Word: "editor.keys.passview"}
	linePlayerTint    = helpLine{Word: "editor.keys.playertint"}
	linePanels        = helpLine{Word: "editor.keys.panels"}
	linePanelFloat    = helpLine{Word: "editor.keys.panelfloat"}
)

func init() {
	keys := func(line helpLine) []helpEntry { return []helpEntry{{screenKeys, line}} }
	bridgeLine := helpLine{Word: "editor.keys.bridge"}
	brushes := []helpEntry{{screenTerrain, lineTerrain}, {screenHeight, lineHeight}, {screenObjects, lineObjects}, {screenPassability, linePassBrush}, {screenBridge, bridgeLine}}
	editorKeyRows = []keyRow{
		{key: "enter", label: "Enter", live: promptHears, act: (*MapEditor).keyEnter, help: []helpEntry{{screenGoals, lineTarget}, {screenPrompt, linePrompt}}},
		{label: "File", help: keys(helpLine{Word: "editor.keys.files"})},
		{label: "W", help: keys(helpLine{Word: "editor.keys.wmap"})},
		{label: "Click", help: keys(helpLine{Word: "editor.keys.maptab"})},
		{label: "Click", help: keys(helpLine{Word: "editor.keys.unitselect"})},
		{label: "Double", help: keys(helpLine{Word: "editor.keys.unitopen"})},
		{label: "Apply", help: keys(helpLine{Word: "editor.keys.unitviews"})},
		{label: "Ctrl", help: keys(helpLine{Word: "editor.keys.turn"})},
		{label: "Ctrl", help: keys(helpLine{Word: "editor.keys.turnback"})},
		{label: "Selected", help: keys(helpLine{Word: "editor.keys.turngroup"})},
		{label: "Ctrl+Z", help: keys(helpLine{Word: "editor.keys.turnundo"})},
		{key: "clone", label: "C", act: (*MapEditor).recordKey, help: keys(lineMove)},
		{key: "delete", label: "Del", act: (*MapEditor).recordKey, help: []helpEntry{{screenKeys, lineMove}, {screenPlayers, lineRoster}, {screenSelection, lineSelectionMove}}},
		{key: "field", label: "E", act: (*MapEditor).recordKey, help: []helpEntry{{screenKeys, lineFields}, {screenPlayers, lineRosterFields}}},
		{key: "sack", label: "S", act: (*MapEditor).recordKey, help: keys(lineFields)},
		{key: "report", label: "R", act: (*MapEditor).keyReport, help: keys(lineFields)},
		{key: "drop", label: "D", act: (*MapEditor).recordKey, help: keys(lineBrush)},
		{key: "goals", label: "G", act: (*MapEditor).recordKey, help: []helpEntry{{screenKeys, lineBrush}, {screenGoals, lineArms}}},
		// The size line leads each brush screen, so a status strip too narrow
		// for both drops it and keeps the brush's own line.
		{label: "Alt+wheel", help: []helpEntry{{screenTerrain, lineBrushSize}, {screenHeight, lineBrushSize}, {screenObjects, lineBrushSize}, {screenPassability, lineBrushSize}}},
		{key: "terrain", label: "T", act: (*MapEditor).brushKeyRow, help: []helpEntry{{screenKeys, lineBrush}, {screenTerrain, lineTerrain}}},
		{key: "height", label: "H", act: (*MapEditor).brushKeyRow, help: []helpEntry{{screenKeys, lineBrush}, {screenHeight, lineHeight}}},
		{key: "objects", label: "B", act: (*MapEditor).brushKeyRow, help: []helpEntry{{screenKeys, lineBrush}, {screenObjects, lineObjects}}},
		{key: "passability", label: "Q", act: (*MapEditor).brushKeyRow, help: []helpEntry{{screenKeys, linePassability}, {screenPassability, linePassBrush}}},
		{key: "bridge", act: (*MapEditor).brushKeyRow, unlisted: "Tools menu and toolbar"},
		{label: "Drag", help: []helpEntry{{screenBridge, bridgeLine}}},
		{key: "radiusdown", label: "[", act: (*MapEditor).brushKeyRow, help: brushes},
		{key: "radiusup", label: "]", act: (*MapEditor).brushKeyRow, help: brushes},
		{key: "new", label: "N", act: (*MapEditor).keyNew, help: keys(lineNew)},
		{key: "unit", label: "U", act: (*MapEditor).keyUnit, help: keys(lineNew)},
		{key: "structure", label: "J", act: (*MapEditor).keyRecords, help: keys(lineStructure)},
		{key: "stock", label: "K", act: (*MapEditor).keyRecords, help: keys(lineStructure)},
		{key: "recipe", label: "I", act: (*MapEditor).keyRecords, help: keys(lineStructure)},
		{key: "casts", label: "F3", act: func(e *MapEditor, _ string) error { e.showRecords(editorCellSpellsFilter); return nil }, help: keys(helpLine{Word: "editor.keys.casts"})},
		{key: "cellspells", act: func(e *MapEditor, _ string) error { e.showRecords(editorCellSpellsFilter); return nil }, unlisted: "palette entry"},
		{key: "traparea", act: (*MapEditor).keyTrapArea, unlisted: "Tools menu and cell spell palette"},
		{key: "variables", act: func(e *MapEditor, _ string) error { e.toggleVariables(); return nil }, unlisted: "Window menu"},
		{key: "mcp", act: (*MapEditor).keyMCP, unlisted: "Window menu"},
		{key: mcpConnectionKey, act: (*MapEditor).keyMCPConnection, unlisted: "Window menu"},
		{key: "players", label: "P", act: (*MapEditor).keyPlayers, help: []helpEntry{{screenKeys, linePlayers}, {screenPlayers, lineRoster}}},
		{key: "player", label: "A", act: (*MapEditor).keyAdd, help: []helpEntry{{screenPlayers, lineRoster}}},
		{key: "testplay", label: "F5", unitTyping: true, act: (*MapEditor).keyTestPlay, help: keys(linePlayers)},
		{key: "scripts", label: "F2", act: (*MapEditor).keyScripts, help: keys(lineHelp)},
		{key: "metadata", label: "M", act: (*MapEditor).keyWorkspace, help: keys(lineMap)},
		{key: "pages", label: "X", live: promptHears, act: (*MapEditor).keyWorkspace, help: keys(lineMap)},
		{key: "package", label: "W", act: (*MapEditor).keyMode, help: keys(lineMap)},
		{key: modeKey, label: "F7", typing: true, act: (*MapEditor).keyMode, unlisted: "the switch in the home row names it"},
		{key: "nextmap", label: "Ctrl+Tab", act: (*MapEditor).keyMapStep, help: keys(lineMapTabs)},
		{key: "prevmap", label: "Ctrl+Shift+Tab", act: (*MapEditor).keyMapStep, help: keys(lineMapTabsBack)},
		{key: "help", label: "F1", act: (*MapEditor).keyHelp, help: keys(lineHelp)},
		{key: "drawarea", label: "L", act: (*MapEditor).keyDrawArea, help: keys(lineArea)},
		{key: "newtrigger", label: "F4", act: (*MapEditor).menuKey, help: keys(helpLine{Word: "editor.keys.newtrigger"})},
		{key: "copytrigger", act: (*MapEditor).menuKey, unlisted: "Tools menu and the trigger window's Copy"},
		{key: copyLayersKey, act: func(e *MapEditor, _ string) error { e.openCopySettings(); return nil }, unlisted: "Tools menu"},
		{label: "click", help: []helpEntry{{screenClone, lineCloneCell}, {screenDrop, lineDropCell}, {screenGoal, lineTargetCell}, {screenMove, lineMoveCell}, {screenPlace, linePlaceCell}}},
		{label: "Drag", help: []helpEntry{{screenKeys, lineSelectBox}, {screenKeys, lineBoxMove}, {screenPlace, linePlace}}},
		{label: "1..9", help: []helpEntry{{screenKeys, lineGroups}, {screenSelection, lineGroups}}},
		{label: "Ctrl+1..9", help: []helpEntry{{screenKeys, lineToGroup}, {screenSelection, lineToGroup}}},
		{label: "Shift", help: []helpEntry{{screenKeys, lineSelect}, {screenKeys, lineSelectClick}}},
		{key: "copy", label: "Ctrl+C", act: (*MapEditor).keyCopy, help: []helpEntry{{screenKeys, lineCopy}, {screenSelection, lineCopy}}},
		{key: "paste", label: "Ctrl+V", act: (*MapEditor).selectionKey, help: []helpEntry{{screenKeys, lineCopy}, {screenSelection, lineCopy}}},
		{key: "randomterrain", label: "Ctrl+E", act: (*MapEditor).keyRandom, help: keys(lineRandomTerrain)},
		{key: "randomheights", label: "Ctrl+Shift+R", act: (*MapEditor).keyRandom, help: keys(lineRandomHeights)},
		{key: "passview", label: "Z", act: (*MapEditor).keyPassView, help: keys(linePassView)},
		{key: "heightlabels", label: "V", act: (*MapEditor).keyHeightLabels, help: keys(lineHeightLabels)},
		{key: "playertint", label: "Y", act: (*MapEditor).keyPlayerTint, help: keys(linePlayerTint)},
		{key: "escape", label: "Esc", live: promptHears, act: (*MapEditor).keyEscape, help: []helpEntry{{screenClone, lineCancel}, {screenDrop, lineCancel}, {screenGoal, lineTargetCancel}, {screenPlayers, lineRecords}, {screenPrompt, linePrompt}, {screenMove, lineCancel}, {screenPlace, lineBack}, {screenSelection, lineSelectionEsc}}},
		{key: "up", label: "Up", live: promptFields, act: (*MapEditor).keyStep, help: []helpEntry{{screenGoals, lineArms}, {screenPlayers, lineRosterFields}}},
		{key: "down", label: "Down", live: promptFields, act: (*MapEditor).keyStep, help: []helpEntry{{screenGoals, lineArms}, {screenPlayers, lineRosterFields}}},
		{key: "close", live: promptHears, act: (*MapEditor).keyClose, unlisted: unlistedWindow},
		{key: closeMapKey, label: "Ctrl+W", typing: true, act: (*MapEditor).keyCloseMap, unlisted: "File menu"},
		{key: "open", act: (*MapEditor).keyOpen, unlisted: unlistedRail},
		{key: "catalog", act: (*MapEditor).keyCatalog, unlisted: unlistedRail},
		{key: "saveas", label: "Ctrl+S", typing: true, act: (*MapEditor).keySaveAs, unlisted: unlistedSaveLine},
		{key: "saveto", label: "Ctrl+Shift+S", typing: true, act: (*MapEditor).menuKey, help: keys(lineSaveAs)},
		{key: "savemod", label: "Ctrl+Alt+S", typing: true, act: (*MapEditor).keySaveMod, help: keys(lineSaveMod)},
		{key: "undo", label: "Ctrl+Z", act: (*MapEditor).keyHistory, unlisted: unlistedSaveLine},
		{key: "redo", label: "Ctrl+Y / Ctrl+Shift+Z", act: (*MapEditor).keyHistory, unlisted: unlistedSaveLine},
		{key: "tab", label: "Tab", live: promptFields, act: (*MapEditor).recordKey, help: []helpEntry{{screenPrompt, linePrompt}}},
		{key: "backtab", label: "Shift+Tab", live: promptHears, act: (*MapEditor).keyModBacktab, unlisted: unlistedWindow},
		{key: "applyobject", live: promptFields, act: (*MapEditor).keyObjectApply, unlisted: unlistedWindow},
		{key: "newline", live: promptHears, act: (*MapEditor).keyNewline, unlisted: unlistedPrompt},
		{key: "clear", live: promptHears, act: (*MapEditor).keyClear, unlisted: unlistedPrompt},
		{key: "left", live: promptHears, act: (*MapEditor).keyText, unlisted: unlistedPrompt},
		{key: "right", live: promptHears, act: (*MapEditor).keyText, unlisted: unlistedPrompt},
		{key: "selectall", live: promptHears, act: (*MapEditor).keyText, unlisted: unlistedPrompt},
		{key: "textundo", live: promptHears, act: (*MapEditor).keyText, unlisted: unlistedPrompt},
		{key: "textredo", live: promptHears, act: (*MapEditor).keyText, unlisted: unlistedPrompt},
		{key: "cut", live: promptHears, act: (*MapEditor).keyText, unlisted: unlistedPrompt},
		{label: "Ctrl+C", help: []helpEntry{{screenPrompt, helpLine{Word: "editor.keys.text.clipboard"}}}},
		{label: "Ctrl+A", help: []helpEntry{{screenPrompt, helpLine{Word: "editor.keys.text.select"}}}},
		{label: "Ctrl+Z", help: []helpEntry{{screenPrompt, helpLine{Word: "editor.keys.text.undo"}}}},
		{label: "Ctrl+Left", help: []helpEntry{{screenPrompt, helpLine{Word: "editor.keys.text.words"}}}},
		{label: "Backspace", help: []helpEntry{{screenPrompt, helpLine{Word: "editor.keys.text.repeat"}}}},
		{label: "Popup", help: []helpEntry{{screenPrompt, helpLine{Word: "editor.keys.text.popup"}}}},
		{label: "Unfocus", help: []helpEntry{{screenPrompt, helpLine{Word: "editor.keys.text.unfocus"}}}},
		{key: "backspace", live: promptHears, act: (*MapEditor).keyBackspace, unlisted: unlistedPrompt},
		{key: "fit", label: "F", act: (*MapEditor).keyFit, unlisted: unlistedToolbar},
		{key: searchKey, label: "Ctrl+F", act: (*MapEditor).keySearch, unlisted: "the search field's hint names it"},
		{key: "triggers", act: (*MapEditor).keyScripts, unlisted: "the Scripts entry opens it"},
		{key: "pageup", live: promptFields, act: (*MapEditor).keyPage, unlisted: "the list line names PgUp and PgDn"},
		{key: "pagedown", live: promptFields, act: (*MapEditor).keyPage, unlisted: "the list line names PgUp and PgDn"},
		{key: "home", live: promptFields, act: (*MapEditor).keyPage, unlisted: "list travel"},
		{key: "end", live: promptFields, act: (*MapEditor).keyPage, unlisted: "list travel"},
		{label: "Dialog", help: keys(helpLine{Word: "editor.keys.dialogue"})},
		{label: "+", help: keys(helpLine{Word: "editor.keys.dialogue.add"})},
		{label: "x", help: keys(helpLine{Word: "editor.keys.dialogue.remove"})},
		{label: "Restore", help: keys(helpLine{Word: "editor.keys.dialogue.restore"})},
		{label: "Drag", help: keys(helpLine{Word: "editor.keys.dialogue.move"})},
		{label: "Alt+Up", help: keys(helpLine{Word: "editor.keys.dialogue.keys"})},
		{key: "cardup", live: promptHears, act: (*MapEditor).keyCard, unlisted: "the Alt+Up line names Alt+Up and Alt+Down"},
		{key: "carddown", live: promptHears, act: (*MapEditor).keyCard, unlisted: "the Alt+Up line names Alt+Up and Alt+Down"},
		{label: "Apply", help: keys(helpLine{Word: "editor.keys.dialogue.apply"})},
	}
	// Each side panel's row opens and closes it.
	for _, p := range sidePanels {
		editorKeyRows = append(editorKeyRows, keyRow{key: p.key, label: p.label, act: (*MapEditor).keyPanel, help: keys(linePanels)})
	}
	editorKeyRows = append(editorKeyRows, keyRow{label: "Double-click", help: keys(linePanelFloat)})
	// 1..9 choose a group and frame it; Ctrl+1..9 put the selection in it.
	for n := '1'; n <= '9'; n++ {
		editorKeyRows = append(editorKeyRows,
			keyRow{key: "group" + string(n), act: (*MapEditor).groupKey, unlisted: unlistedGroups},
			keyRow{key: "togroup" + string(n), act: (*MapEditor).groupKey, unlisted: unlistedGroups})
	}
	editorKeyByName = map[string]*keyRow{}
	for i := range editorKeyRows {
		r := &editorKeyRows[i]
		if r.key != "" {
			editorKeyByName[r.key] = r
		}
		for _, h := range r.help {
			if !containsLine(editorHelp[h.screen], h.line) {
				editorHelp[h.screen] = append(editorHelp[h.screen], h.line)
			}
		}
	}
}

func containsLine(list []helpLine, l helpLine) bool {
	for _, x := range list {
		if x == l {
			return true
		}
	}
	return false
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// EditorHelpLines is every help line the editor can show, in English, whatever
// maps are open.
func EditorHelpLines() []string { return EditorHelpLinesIn("") }

// EditorHelpLinesIn is every help line the editor can show, in UTF-8, in the
// words of the install language lang, whatever maps are open.
func EditorHelpLinesIn(lang string) []string {
	var out []string
	for _, lines := range editorHelp {
		out = append(out, helpWords(words.For(lang).Text, lines, math.MaxInt)...)
	}
	return out
}

// helpWords is the words of the lines that show with openMaps maps open, read
// through text.
func helpWords(text func(string) string, lines []helpLine, openMaps int) []string {
	var out []string
	for _, l := range lines {
		if openMaps >= l.minOpenMaps {
			out = append(out, text(l.Word))
		}
	}
	return out
}

// allHelpLines is every help line that shows now, in the window's words, each
// once: the F1 list.
func (e *MapEditor) allHelpLines() []string {
	var out []string
	for _, lines := range editorHelp {
		for _, line := range helpWords(e.word, lines, len(e.openMaps)) {
			if !containsString(out, line) {
				out = append(out, line)
			}
		}
	}
	return out
}

// pickScreens is the help screen of each armed pick.
var pickScreens = map[pickKind]helpScreen{pickClone: screenClone, pickDrop: screenDrop, pickGoal: screenGoal, pickMove: screenMove, pickPlace: screenPlace}

// helpScreen is the help for the window's mode: an active brush, the armed
// pick, the script panel, or the keys.
func (e *MapEditor) helpScreen() helpScreen {
	if e.prompt.kind == promptPlace {
		return screenPlace
	}
	if e.prompt.open() {
		return screenPrompt
	}
	if e.brushActive() {
		return brushModes[e.brush.mode].help
	}
	if s, ok := pickScreens[e.pick]; ok {
		return s
	}
	if e.selectionShown() {
		return screenSelection
	}
	if len(e.report.goals) > 0 {
		return screenGoals
	}
	if e.listView() {
		return recordWindows[e.filter].helps
	}
	return screenKeys
}

func (e *MapEditor) helpLines() []string {
	if e.helpScreen() != screenKeys {
		return helpWords(e.word, editorHelp[e.helpScreen()], len(e.openMaps))
	}
	var out []helpLine
	for _, key := range []string{"new", "players", "metadata", "help"} {
		for _, h := range editorKeyByName[key].help {
			if h.screen == screenKeys && !containsLine(out, h.line) {
				out = append(out, h.line)
			}
		}
	}
	return helpWords(e.word, out, len(e.openMaps))
}

// Key and Pointer are the same input doors used by Update and headless proof.
// A key with no row, or one the open prompt does not hear, does nothing.
func (e *MapEditor) Key(key string) error {
	if l := activeFrameLog; l != nil {
		defer l.begin("key " + key)()
	}
	defer e.dropLostPick()
	if e.pathDialog.pending != nil {
		return nil
	}
	if e.textKey(key) {
		return nil
	}
	if handle := e.windowRules().key; handle != nil && !e.prompt.open() {
		if handled, err := handle(e, key); handled {
			return err
		}
	}
	row := editorKeyByName[key]
	if row == nil || !e.modeHears(row) {
		return nil
	}
	if !e.keyRowHeard(row) {
		return nil
	}
	switch key {
	case "open", "saveas", "saveto", "savemod", "new", "unit", "structure", "sack", "player", "recipe", "metadata", "pages", "package", "field", "close", "testplay", closeMapKey:
		if !e.prompt.open() {
			e.rememberCancel()
		}
	}
	wasPrompt := e.prompt.open()
	restore, document := e.cancelRestore, e.doc
	err := row.act(e, key)
	// The window of a save tells what is done: closing it takes nothing back.
	if e.prompt.open() && e.prompt.kind != promptSaveResult && e.doc == document && restore != nil {
		e.cancelRestore = restore
	}
	if !wasPrompt && !e.prompt.open() && e.pathDialog.pending == nil {
		e.cancelRestore = nil
	}
	return err
}

func (e *MapEditor) keyClose(string) error {
	if e.prompt.kind == promptLeave {
		if e.prompt.then != (leaveStep{}) {
			// The question was about another step: the close asks about
			// every other map with unsaved changes.
			e.queueLeave()
			e.leaveQueue = slices.DeleteFunc(e.leaveQueue, func(d *InspectionDocument) bool { return d == e.doc })
		}
		return e.runLeave(leaveStep{})
	}
	if e.prompt.kind == promptDraft {
		e.draftStay() // the text the question holds is applied as an open prompt's is
	}
	if e.promptDraft() && e.applyWindowDraft() != nil {
		return nil // the question would take the prompt's place
	}
	if e.unsaved() {
		e.askLeave(leaveStep{})
		return nil
	}
	return ebiten.Termination
}

// keyEscape cancels the foremost gesture, popup or mode.
func (e *MapEditor) keyEscape(string) error {
	switch {
	case e.brush.set != nil:
		e.brush.endStroke()
	case e.mapResizeDrag != nil:
		e.leave(leaveDrag)
	case e.recordDrag != nil:
		e.leave(leaveDrag)
	case e.prompt.kind == promptPlace:
		e.leave(leavePick | leavePrompt)
	case e.pick != pickNone:
		e.leave(leavePick)
		e.message = ""
	case e.prompt.open():
		// An open list closes first.
		if d, ok := e.promptDropdown(); ok && d.Open {
			e.promptList().acts.Off()
		} else {
			e.closeWindow()
		}
	case e.searchTyping():
		e.searchLeave(true)
	case e.menu != "":
		e.menu = ""
	case e.dropdownOpen():
		e.obj.open = -1
	case e.obj.messageGrid != 0:
		e.obj.messageGrid = 0
	case e.objectTyping():
		e.closeWindow()
	case e.treeTyping():
		e.tree.search, e.tree.typing = "", false
	case e.serverShown() && !e.catalog && e.message == "" && !e.serverCovered():
		e.closeServer()
	case e.report.open && !e.serverShown() && e.message == "":
		e.cancelPopup(popList)
	case e.message != "":
		e.message = ""
	case e.catalog:
		e.cancelPopup(popList)
	case e.brush.mode != brushOff:
		e.cancelPopup(popList)
	case e.selectionShown():
		e.clearSelection()
	case e.groupSel.set && !e.objectHidden || e.selected != -1 && !e.objectHidden && !e.selectedInRow():
		e.closeWindow()
	case e.listShown:
		e.cancelPopup(popList)
	case e.panel:
		e.cancelPopup(popList)
	}
	return nil
}

func (e *MapEditor) keyOpen(string) error {
	e.askPath(pathdialog.OpenFile)
	return nil
}

func (e *MapEditor) keyCatalog(string) error {
	if e.catalog && !e.recentShown && !e.modMode() {
		e.leave(leaveDrag | leaveReport | leaveCatalog)
		e.message = ""
		return nil
	}
	return e.showCatalog()
}

// showCatalog shows the list of maps, which stands in the Map mode.
func (e *MapEditor) showCatalog() error {
	if e.modMode() {
		if err := e.showMapMode(); err != nil {
			return err
		}
	}
	e.leave(leaveDrag | leaveReport)
	e.enterCatalog()
	e.message = ""
	return nil
}

func (e *MapEditor) keyEnter(string) error {
	if e.searchTyping() {
		if m := e.searchModel(); m != nil {
			e.chooseHit(m.Selection())
		} else {
			e.searchLeave(false)
		}
		return nil
	}
	if e.treeTyping() {
		e.tree.typing = false
		return nil
	}
	// Enter in an open drop-down of the unit window, of a grouped list or of
	// the message and dialogue window takes the highlighted choice and closes
	// the list; it applies nothing else.
	if (e.nativeUnitWindow() || e.messagePage != 0 || len(e.obj.choices.field.Groups) > 0) && e.dropdownOpen() && e.obj.choice != nil && !e.prompt.open() {
		e.chooseObjectChoice(e.obj.choice.Selection())
		return nil
	}
	if e.nativeUnitWindow() && e.objectTyping() {
		if len(e.obj.fields[e.obj.focus].Choices) > 0 {
			e.objectRowPress(popupRowControl, e.fieldRow(e.obj.focus))
		} else {
			e.unitSettingsFor(true)
			e.obj.focus = -1
			e.applyUnitDraft()
		}
		return nil
	}
	if e.objectTyping() {
		if e.multilineField(e.obj.focus) {
			e.TextInput("\n")
			return nil
		}
		e.applyObject()
		return nil
	}
	if e.catalog && !e.prompt.open() {
		e.catalogOpen()
		return nil
	}
	if accept := promptTable[e.prompt.kind].accept; accept != nil {
		return accept(e)
	}
	if len(e.report.goals) > 0 {
		e.armGoal()
	} else if e.report.open {
		e.selectFinding(e.report.sel)
	}
	return nil
}

func (e *MapEditor) keyObjectApply(string) error {
	if !e.prompt.open() && !e.objectHidden && e.doc != nil {
		e.loadObject()
		if e.nativeUnitWindow() {
			e.applyObject()
		}
	}
	return nil
}

func (e *MapEditor) keyReport(string) error {
	e.reportKey()
	return nil
}

func (e *MapEditor) brushKeyRow(key string) error {
	e.brushKey(key)
	return nil
}

// keyStep moves the brush palette's row, else the report's selected finding.
func (e *MapEditor) keyStep(key string) error {
	delta := editorList.KeyStep(key == "up", key != "up")
	if e.prompt.open() {
		if step := promptTable[e.prompt.kind].step; step != nil {
			step(e, delta)
		}
		return nil
	}
	if e.searchTyping() {
		dropdownStep(e.searchModel(), delta)
		return nil
	}
	if e.objectTyping() {
		if e.dropdownOpen() {
			e.obj.choice.MoveChoice(delta)
			e.chooseObjectChoiceKeep()
		} else {
			e.objectStep(delta)
		}
		return nil
	}
	if e.catalog {
		e.catalogStep(delta)
		return nil
	}
	if e.brushKey(key) {
		return nil
	}
	if arrows := recordWindows[e.filter].arrows; e.listView() && arrows != nil {
		arrows(e, delta)
		return nil
	}
	e.reportStep(delta)
	return nil
}

func (e *MapEditor) keySaveAs(string) error {
	return e.saveFromDraft(e.saveShown)
}

// saveFromDraft runs save after the open window's draft is in the map.
func (e *MapEditor) saveFromDraft(save func() error) error {
	back := e.draftBeforeSave()
	err := save()
	if run := e.saveDeferred; run != nil {
		e.saveDeferred = func() error {
			err := run()
			back()
			return err
		}
		return err
	}
	back()
	return err
}

// saveShown saves the map shown with its texts: in its mod, over its own
// file, or, a map of no mod with no file yet, to a path it asks for. With no
// map open it saves the mod.
func (e *MapEditor) saveShown() error {
	if m, ok := e.modSave(); ok {
		return e.saveWith(func() (string, error) {
			e.leave(leaveDrag | leavePick | leavePrompt)
			return m.SaveMapInMod()
		})
	}
	if !e.editable() {
		return e.saveModAlone()
	}
	if p, ok := Seam[InspectionInPlace](e.doc.Edits); ok {
		if path, own := p.OwnFile(); own {
			return e.saveWith(func() (string, error) {
				e.foldFor(path)
				return p.SaveInPlace()
			})
		}
	}
	e.askPath(pathdialog.SaveFile)
	return nil
}

func (e *MapEditor) keyNew(string) error {
	if e.modMode() {
		if err := e.showMapMode(); err != nil {
			return err
		}
	}
	e.leave(leaveDrag | leaveReport | leavePick)
	e.openPrompt(editorPrompt{kind: promptRectangle, path: "80x80"})
	return nil
}

// keyUnit opens the Units palette.
func (e *MapEditor) keyUnit(string) error {
	if !e.catalog {
		e.showRecords(1)
	}
	return nil
}

// keyHistory is undo and redo: each is one history entry.
func (e *MapEditor) keyHistory(key string) error {
	if e.historyOnMap(key == "redo") {
		e.modRefusal = e.word("editor.mode.undo.onmap")
		return nil
	}
	if _, err := e.commandHistory(key == "redo"); err != nil {
		e.message = err.Error()
		return err
	}
	return nil
}

func (e *MapEditor) keyBackspace(string) error {
	if !e.prompt.open() && !e.objectHidden && e.searchableObjectChoices() && e.dropdownOpen() {
		state := widgetkit.EditText(TextInputState{Text: e.obj.search}, TextInputKeys{Backspace: true}, TextInputRules{AppendOnly: true})
		if state.Text != e.obj.search {
			e.obj.search = state.Text
			e.obj.choice.Find(e.obj.search, e.editorSearchText)
		}
		return nil
	}
	e.textKey("backspace")
	return nil
}

// menuKey performs the command row key names through menuAct, the path its
// menu row takes.
func (e *MapEditor) menuKey(key string) error {
	e.menuAct(key)
	return nil
}

func (e *MapEditor) keyFit(string) error {
	e.Fit()
	return nil
}

// promptPages is how far a paging key moves a question's choice: a page of its
// drop-down, or past either end, where the choice stops.
var promptPages = map[string]int{"pageup": -10, "pagedown": 10, "home": -math.MaxInt32, "end": math.MaxInt32}

// keyPage pages the list popup: the map picker's highlight, else the list's
// cursor. An open question holds the keys as it holds Up and Down: they move
// its own choice and never the list behind it.
func (e *MapEditor) keyPage(key string) error {
	if e.prompt.open() {
		if step := promptTable[e.prompt.kind].step; step != nil {
			step(e, promptPages[key])
		}
		return nil
	}
	m := e.model
	if e.paletteShown() && !e.paletteListsRecords() {
		m = nil // no palette but Scenario's has a list
	}
	if e.dropdownOpen() {
		m = e.obj.choice
	}
	if m == nil {
		return nil
	}
	switch key {
	case "pageup":
		listKey(m, false, false, true, false)
	case "pagedown":
		listKey(m, false, false, false, true)
	case "home":
		m.Select(0)
	case "end":
		m.Select(m.Len() - 1)
	}
	if e.catalog && !e.recentShown && m.Len() > 0 && !m.Rows()[m.Selection()].Choosable {
		if key == "end" || key == "pagedown" {
			e.catalogStep(-1)
		} else {
			e.catalogStep(1)
		}
	}
	return nil
}

// selectedInRow: the selected record has no window of its own to close.
func (e *MapEditor) selectedInRow() bool {
	return e.doc != nil && e.selected >= 0 && e.selected < len(e.doc.Records) && e.rowEdited(e.doc.Records[e.selected].Kind)
}
