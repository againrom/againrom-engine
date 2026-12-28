package ui

import "slices"

// The map editor window's modes are held in one value, editorMode. Its layers
// are the ones an author can have at once: the catalogue instead of the record
// list, a text prompt, an armed pick, a brush, and the report or script panel.
// This file is the only place that enters or leaves a layer; a test scans the
// package for an assignment anywhere else.

// pickKind is what the next click on the canvas picks.
type pickKind string

const (
	pickNone  pickKind = ""
	pickClone pickKind = "clone" // a cell to clone the selected record onto
	pickDrop  pickKind = "drop"  // the cell the party drops on
	pickGoal  pickKind = "goal"  // a unit or structure for the selected script arm
	pickMove  pickKind = "move"  // a cell to move the selected record to
	// pickPlace is a palette's placing: each click on the map places one.
	pickPlace pickKind = "place"
	// pickScriptCell is a cell for the open node popup's cell parameter.
	pickScriptCell pickKind = "scriptcell"
	// pickArea is the draw tool: the next drag on the map draws a new
	// trigger area.
	pickArea pickKind = "area"
	// pickParamUnit is a unit, structure or unit of a group on the map for
	// the armed trigger parameter field.
	pickParamUnit pickKind = "paramunit"
	// pickParamArea is a trigger area on the map for the armed trigger
	// parameter field.
	pickParamArea pickKind = "paramarea"
	// pickPaste is the paste brush: the copied records, and the terrain of
	// an area copy, follow the pointer translucent until a click pastes
	// them there.
	pickPaste    pickKind = "paste"
	pickTrapArea pickKind = "traparea"
)

// promptKind is the text prompt in the rail.
type promptKind uint8

const (
	promptNone  promptKind = iota
	promptOpen             // an ALM path to open
	promptSave             // a new ALM path for Save As
	promptField            // a value for the selected record's field
	promptItemRecipe
	promptRectangle
	promptWorkspace
	promptPlace // a palette's placing run; no window, no typed text
	// promptLeave asks what to do with unsaved changes before a step runs.
	promptLeave
	// promptNotice warns before test play and lets
	// the author continue past it.
	promptNotice
	// promptNewMode asks whether a new map is single-player or multiplayer.
	promptNewMode
	// promptAreaTrigger asks which trigger takes a box drawn on the map.
	promptAreaTrigger
	// promptAreaShared warns that an area drag changes a node other
	// triggers or pairs share, before it writes.
	promptAreaShared
	// promptToGroup asks which group the selection's units go to.
	promptToGroup
	// promptToOwner asks which player the records go to.
	promptToOwner
	// promptGroupWarn warns before an edit empties a group a trigger names.
	promptGroupWarn
	// promptScriptForm asks before the map's script changes form: before an
	// edit makes an original map extended, or a save folds it back.
	promptScriptForm
	// promptForestShare asks for the Forest brush's density in per cent.
	promptForestShare
	// promptRelief is the random heights window.
	promptRelief
	// promptTestParty asks who plays the map before a test play.
	promptTestParty
	// promptMapsFolder takes a path for a row of the mod window where the host
	// shows no file or folder window: scope is the row's key, "" the maps
	// folder's, and the message says what to type.
	promptMapsFolder
	// promptVariableLabel asks for the number and the name of a variable.
	promptVariableLabel
	// promptDelete asks before a player is deleted.
	promptDelete
	// promptModChoice asks which of a mod map button's choices its action
	// takes; pick holds the field and the action.
	promptModChoice
	// promptCopyLayers asks which layers Ctrl+C copies of a selection box;
	// from the Tools menu it keeps the choice and copies nothing.
	promptCopyLayers
	// promptPictureCrop cuts a picture of the wrong size down to the size
	// its kind takes; crop holds the picture, the frame and the action.
	promptPictureCrop
	// promptOpenAny takes the path of a map or a mod, the typed fallback of
	// the Map window's File... button.
	promptOpenAny
	// promptToMod is the window that adds the open map to a mod.
	promptToMod
	// promptModFolder takes the folder of a mod its list does not hold.
	promptModFolder
	// promptMakeMod asks before a mod is made of the open map.
	promptMakeMod
	// promptSaveResult shows what a save left out, why and where it lies.
	promptSaveResult
	// promptRecovery names a recovery copy an earlier run left.
	promptRecovery
	// promptDraft asks about typed values before their window closes.
	promptDraft
	promptTextReplace
	// promptGame asks which game a mod for several opens in, or a new map or mod is for.
	promptGame
	// promptGameFolder names a game whose folder the editor does not know, and
	// promptGamePath takes that folder typed.
	promptGameFolder
	promptGamePath
	// promptResizeCrop asks before a map resize removes what falls outside.
	promptResizeCrop
)

// modPick is what a promptModChoice holds: the one field whose choices are
// the button's, and the host key and value the chosen choice goes with.
type modPick struct {
	field      InspectionField
	key, value string
}

// editorPrompt is a prompt and the data it owns: the typed text, the field it
// cycles to and, for a palette's placing, its run.
type editorPrompt struct {
	preview      *Picker
	previewText  string
	previewWidth int

	workspace *workspaceRows
	kind      promptKind
	field     int
	path      string
	scope     string
	add       *addRun
	then      leaveStep // the step a promptLeave holds, or the new map a question of its making opens
	// notice is what a promptNotice continues to: test play
	// into the mod.
	notice noticeStep
	toMod  *toModPrompt // what a promptToMod holds
	saved  *saveNotice  // the save a promptSaveResult shows
	// area is what an area prompt holds: the drawn box or the held edit.
	area *areaPrompt
	// group is what a group prompt holds: the units and their group.
	group *groupPrompt
	// form is what the script form question holds.
	form *formPrompt
	// party is what the party window before a test play holds.
	party *testPartyPrompt
	// del is the record a promptDelete deletes.
	del RecordRef
	// game is what a question about a game holds.
	game *gameAsk
	// resize is what a promptResizeCrop holds.
	resize *resizeAsk
	// left is the copy a promptRecovery names.
	left *LeftWork
	// draft is the window a promptDraft asks about.
	draft *draftAsk
	// variable is what a promptVariableLabel holds.
	variable *variablePrompt
	// list is the open list of a field prompt's choice row, nil while it is
	// closed, and choices its entries; gridTop is the first row the field's
	// picture grid shows.
	list    *Picker
	choices *choiceList
	gridTop int
	// pick is what a promptModChoice holds.
	pick *modPick
	// layers is what a promptCopyLayers holds.
	layers *copyPrompt
	// relief is what the random heights window holds.
	relief *reliefPrompt
	// typed are the fields of a prompt that types several, or one with a rule
	// of its own.
	typed *typedFields
	// crop is what a promptPictureCrop holds.
	crop *cropPrompt
}

func (p editorPrompt) open() bool { return p.kind != promptNone }

func (p editorPrompt) modal() bool  { return p.open() && p.kind != promptPlace }
func (p editorPrompt) fields() bool { return promptTable[p.kind].fields }

// edits reports a prompt whose typed text is an edit of the map or the mod.
func (p editorPrompt) edits() bool { return p.kind == promptWorkspace || p.kind == promptField }

// types reports a prompt with a text the keyboard types.
func (p editorPrompt) types() bool {
	return p.typed != nil || p.modal() && promptTable[p.kind].spec == nil
}

// tabs reports a prompt whose rows Tab goes through.
func (p editorPrompt) tabs() bool {
	return p.fields() || p.typed != nil && p.typed.tabs()
}

// editorMode is every layer the window can be in.
type editorMode struct {
	// dialog is the dialogue file the dialog window shows, nil when it shows
	// message pages or is shut.
	dialog     *dialogSource
	windowRow  *objectWindowRules // the selected window row; nil is the object window
	modPage    int                // W's page shown, one of the modPage constants
	modGridTop int                // the first row of the mod page's grid that shows
	// msgGridTop is the first row of the message popup's speaker grid.
	msgGridTop int
	// modStripTop is the first cell each picture strip shows, by field key.
	modStripTop map[string]int
	// modStatusLinks maps a status note line index to the W page a press on
	// that line opens.
	modStatusLinks map[int]int
	// modChosen is the thing each list page shows, by page, its place among
	// the page's things; modListRow maps the shown list's rows to theirs.
	modChosen, modListRow map[int]int
	// modFieldsTop is the first line a list page's right column shows, and
	// modListLine the line of the chosen row in the list's column. modReveal
	// asks the next layout to scroll the list to that line, and modRefusal
	// is the one line W shows for the field its last edit refused.
	modFieldsTop, modListLine int
	modFieldsKey              [2]int // the page and chosen thing modFieldsTop belongs to
	modReveal                 bool
	modRefusal                string
	modConfirm                string
	modConfirmRows            []ModPageRow
	modConfirmScope           string
	modConfirmLabel           string
	modConfirmMission         string // the mission row a pending question of the mission tools is about
	modStatus                 string
	modDiscarding             bool // the leave question's discard is opening the folder
	// modApplying is set while the mod window's focused field is applied:
	// its text is no draft then.
	modApplying bool
	// draftApplying is set while applyWindowDraft writes: the record it makes
	// is selected by the same code that applies a draft first.
	draftApplying bool
	catalog       bool
	recentShown   bool // the recent list stands in the catalogue's place
	prompt        editorPrompt
	pick          pickKind
	pickNote      string // what the last click of the armed pick found
	pickWhy       string // why that click found no speaker, whole, for the message popup
	brush         brushState
	report        reportState
	panel         bool // the Map panel stands in the list popup under any list
}

// keptMode is the part of the mode an open map keeps while another map is
// shown: its brush.
type keptMode struct{ brush brushState }

// keepMode is the mode the shown map is left in.
func (e *MapEditor) keepMode() keptMode { return keptMode{brush: e.brush} }

// returnMode puts back the mode an open map was left in.
func (e *MapEditor) returnMode(m keptMode) {
	e.brush = m.brush
	e.brush.endStroke()
}

// free reports that no layer takes the canvas: the catalogue, a prompt and an
// armed pick each do. The mod window floats over the map as the object
// window does and takes only what falls on it.
func (m *editorMode) free() bool {
	return !m.catalog && !m.prompt.open() && m.pick == pickNone
}

// listView reports that the record list is what the rail shows.
func (m *editorMode) listView() bool { return !m.catalog && !m.report.open }

// exits names the layers one change of mode leaves.
type exits uint16

const (
	leaveDrag    exits = 1 << iota // a record drag in progress
	leavePick                      // an armed pick
	leavePrompt                    // the prompt, with its text and cell
	leaveReport                    // the report or script panel
	leaveCatalog                   // the catalogue
	leaveBrush                     // the brush mode and its stroke
	leavePanel                     // the Map panel
	leaveObject
	leaveRecords
)

// leave clears what the named layers own, the list's fractional wheel
// included where the layer owns the list.
func (e *MapEditor) leave(x exits) {
	if x&leaveDrag != 0 {
		e.cancelRecordDrag()
		e.cancelMapResizeDrag()
	}
	if x&leavePick != 0 {
		e.pick, e.pickNote, e.pickWhy = pickNone, "", ""
	}
	if x&leavePrompt != 0 {
		e.prompt = editorPrompt{}
		e.cancelRestore = nil
	}
	if x&leaveReport != 0 {
		e.closeReport()
	}
	if x&leaveCatalog != 0 {
		e.catalog, e.recentShown = false, false
		e.resetList(0)
	}
	if x&leaveBrush != 0 {
		e.brush.mode = brushOff
		e.brush.endStroke()
	}
	if x&leavePanel != 0 {
		e.panel = false
	}
	if x&leaveObject != 0 {
		e.obj.doc = nil
		e.closeObject()
	}
	if x&leaveRecords != 0 {
		e.listShown, e.filter = false, 0
	}
}

func (e *MapEditor) barWindow() string {
	if run, ok := e.addRunning(); ok && run.brush {
		return "objects"
	}
	if bar := e.shownList().bar; bar != nil {
		return bar(e)
	}
	return ""
}

func (e *MapEditor) reportBar() string {
	if e.panel {
		return "panel"
	}
	if c, ok := categoryOf(e.filter); ok && e.listShown {
		return c.key
	}
	return e.barOwner
}

func (e *MapEditor) ownerBar() string {
	if e.barOwner != "" && (!e.objectHidden && (e.selected != -1 || e.groupSel.set || e.messagePage != 0) || e.selectionWindow() || e.prompt.kind == promptPlace) {
		return e.barOwner
	}
	if !e.objectHidden && e.selectedTrigger() >= 0 {
		return "scripts"
	}
	return ""
}

// closeBarWindow closes the shown bar entry's windows, what is typed in them
// applied first; false when a window keeps it, and nothing closes.
func (e *MapEditor) closeBarWindow() bool {
	key := e.barWindow()
	if key == "" {
		return true
	}
	if !e.draftMayLeave() {
		return false
	}
	if key = e.barWindow(); key == "" {
		return true
	}
	if e.barSets == nil {
		e.barSets = map[string]barWindowSet{}
	}
	e.barSets[key] = e.barWindowSet()
	e.closeList()
	e.leave(leaveDrag | leavePick | leavePrompt | leaveReport | leaveCatalog | leaveBrush | leavePanel | leaveObject | leaveRecords)
	e.listRestore = nil
	e.barOwner = ""
	e.message = ""
	return true
}

func (e *MapEditor) releaseBarWindow() {
	if e.barWindow() == "" {
		e.barOwner = ""
	}
}

func (e *MapEditor) restoreMode(mode editorMode) { e.editorMode = mode }

func (e *MapEditor) restoreBarBrush(brush brushState) { e.brush = brush }

// restoreBarList shows the list or the Map panel of s again.
func (e *MapEditor) restoreBarList(s barWindowSet) {
	e.listShown, e.filter, e.panel = s.list, s.filter, s.panel
}

func (e *MapEditor) barReportCopy() reportState {
	r := e.report
	r.goals = slices.Clone(r.goals)
	r.rows = slices.Clone(r.rows)
	r.copies = slices.Clone(r.copies)
	return r
}

// openPanel shows the Map panel in the list popup.
func (e *MapEditor) openPanel() {
	if e.barWindow() != "panel" && !e.closeBarWindow() {
		return
	}
	e.barOwner = "panel"
	delete(e.barSets, "panel")
	e.rememberListCancel("panel")
	e.leave(leaveCatalog | leaveReport | leaveBrush)
	e.panel = true
	e.listShown, e.filter = false, 0
}

// resetList puts the list popup back at its first row and drops the wheel's
// remainder.
func (e *MapEditor) resetList(int) {
	e.model, e.modelKey, e.listWheel = nil, "", 0
}

// modWindowSelected reports that the object popup is the mod window.
func (e *MapEditor) modWindowSelected() bool { return e.windowRow == &modWindowRow }

// enterCatalog shows the catalogue at its first row, and reads the mods the
// Mods block lists and the maps of the other games again.
func (e *MapEditor) enterCatalog() {
	e.rememberListCancel("catalog")
	e.catalog, e.recentShown = true, false
	e.catalogMods.held = false
	e.readOtherMaps()
	e.resetList(0)
}

// enterRecent shows the recent list as a face of the catalogue layer, so what
// the catalogue bars it bars. With no map open nothing stands under it.
func (e *MapEditor) enterRecent() {
	if e.listRestore = nil; e.doc != nil && !e.catalog {
		e.rememberListCancel("recent")
	}
	e.catalog, e.recentShown = true, true
	e.resetList(0)
}

// armPick arms the next canvas click to pick kind.
func (e *MapEditor) armPick(kind pickKind) {
	e.pick, e.message, e.pickNote, e.pickWhy = kind, "", "", ""
}

// keepPick keeps kind armed after a pick that does not end it, the message
// the pick left standing.
func (e *MapEditor) keepPick(kind pickKind) { e.pick = kind }

// openPrompt replaces the prompt.
func (e *MapEditor) openPrompt(p editorPrompt) {
	if p.kind != promptPlace {
		e.rememberCancel()
	}
	if typed := promptTable[p.kind].typed; p.typed == nil && typed != nil {
		p.typed = typed(e)
	}
	e.input = editorInputState{}
	e.prompt, e.message = p, ""
	if p.kind != promptPlace {
		e.popupOpened(popPrompt)
	}
}

// swapPrompt puts prompt p in the front with its message and no field in
// use, and keeps the popup's cancel point: the question about typed values
// over their window, and that window again after it.
func (e *MapEditor) swapPrompt(p editorPrompt, message string) {
	e.prompt, e.message, e.input = p, message, editorInputState{}
	e.popupOpened(popPrompt)
}

// restorePrompt shows prompt p again with why its text was refused, when it
// types an edit and no other prompt stands.
func (e *MapEditor) restorePrompt(p editorPrompt, why string) {
	if p.edits() && !e.prompt.open() {
		e.prompt, e.message = p, why
	}
}

// dropPrompt closes the prompt and keeps the popup's cancel point, for a step
// that hands the popup on to another answer.
func (e *MapEditor) dropPrompt() { e.prompt = editorPrompt{} }

// toggleBrush switches the brush mode on, or off when it already is mode.
func (e *MapEditor) toggleBrush(mode brushMode) {
	if !e.catalog {
		if e.brush.mode == mode {
			e.listRestore = nil
		} else {
			e.rememberListCancel("brush")
		}
	}
	e.leave(leaveDrag | leaveReport | leavePick | leavePrompt)
	e.message = ""
	e.brush.endStroke()
	if e.brush.mode == mode {
		mode = brushOff
	}
	e.brush.mode = mode
}

// openReport shows rows under a note, leaving the record list's offset to be
// restored when the panel closes. goals is set while the rows are the script
// panel's arms.
func (e *MapEditor) openReport(rows []InspectionFinding, note string, goals []InspectionGoal) {
	e.closeServer()
	e.barOwner = e.barWindow()
	e.rememberListCancel("report")
	e.report.open, e.report.rows, e.report.note, e.report.sel = true, rows, note, 0
	e.report.goals = goals
	e.report.corner = false
	e.report.outcome, e.report.hint, e.report.copies = "", "", nil
	e.report.fromSave = false
	e.report.flagged = map[RecordRef]bool{}
	for _, f := range rows {
		if f.Kind != "" {
			e.report.flagged[RecordRef{Kind: f.Kind, Index: f.Index}] = true
		}
	}
	e.leave(leaveCatalog)
	if e.panels.state[panelBottom].Restored {
		e.relayout()
	}
}

// closeReport closes the report the list popup shows: the MCP server
// connection window stands in its own corner until closeServer closes it.
func (e *MapEditor) closeReport() {
	if !e.report.open || e.report.corner {
		return
	}
	e.report = reportState{}
	e.resetList(0)
	e.releaseBarWindow()
	if e.panels.state[panelBottom].Restored {
		e.relayout()
	}
}

// openServerReport shows the MCP server connection window: its rows, the
// title of the connection panel and the value Ctrl+C copies from each row.
// The Map window stays as it stands in the middle of the editor window, and
// the connection window first opens in the top right corner.
func (e *MapEditor) openServerReport(rows []InspectionFinding, note string, copies []string) {
	e.report = reportState{open: true, corner: true, rows: rows, note: note, copies: copies, hint: e.word("editor.report.copyhint")}
	e.popupOpened(popServer)
}

// closeServer closes the MCP server connection window; the connection line
// stays in the status strip.
func (e *MapEditor) closeServer() {
	if !e.serverShown() {
		return
	}
	e.report = reportState{}
	e.popupClosed(popServer)
}

// blocksCanvas reports that the map takes no pointer: the catalogue or a
// prompt covers it. A palette's placing leaves the map to the click.
func (m *editorMode) blocksCanvas() bool {
	return m.catalog || m.prompt.modal()
}

// addPicking reports that a palette's placing waits for clicks on the map.
func (m *editorMode) addPicking() bool { return m.prompt.kind == promptPlace && m.pick == pickPlace }

func (e *MapEditor) objectBlocked() bool {
	return e.catalog && !e.modOverCatalog() || e.objectHidden || e.pick != pickNone && !e.addPicking()
}
