package ui

import (
	"fmt"
	"image"
	"slices"
)

type WorkspaceConfirmation struct{ Action, Message, Confirm string }

func (e *WorkspaceConfirmation) Error() string { return e.Message }

type WorkspaceLeave struct{ Folder string }

func (e *WorkspaceLeave) Error() string { return "save, discard or cancel before opening another mod" }

type InspectionWorkspace interface {
	WorkspaceFields(scope string) []InspectionField
	SetWorkspaceField(scope, key, value string) (*InspectionDocument, error)
}

// WorkspaceHolder is a host that states whether a scope's page has fields
// without building them: the mod window asks it for every page of its tab
// row on each frame. A host without it is asked for the fields.
type WorkspaceHolder interface {
	WorkspaceHolds(scope string) bool
}

// workspaceHolds reports that host gives scope at least one field.
func workspaceHolds(host InspectionWorkspace, scope string) bool {
	if h, ok := host.(WorkspaceHolder); ok {
		return h.WorkspaceHolds(scope)
	}
	return len(host.WorkspaceFields(scope)) > 0
}

// ModOverviewSection is one heading of the overview page of the mod W has
// open, with its lines. A Fold section shows its heading alone until a click
// or Enter on the heading unfolds it.
type ModOverviewSection struct {
	Heading string
	Lines   []string
	// Pages, where set, are the page line i opens on a press: a scope of
	// modScopePages, or ModMissionsPage; "" opens none.
	Pages []string
	Fold  bool
}

// ModMissionsPage names the Missions page as a page an overview line opens.
const ModMissionsPage = "missions"

// modPageNamed is W's page an overview line names, false for none.
func modPageNamed(name string) (int, bool) {
	if name == ModMissionsPage {
		return modPageFields, true
	}
	for _, p := range modScopePages {
		if p.scope == name && name != "" {
			return p.page, true
		}
	}
	return 0, false
}

// ModOverviewPage is that page: its sections, and whether W shows it first,
// for a mod no mission of which opens.
type ModOverviewPage struct {
	Sections []ModOverviewSection
	First    bool
}

// ModOverview is a document host that gives W the overview page of the mod
// open in it; a page with no section is none.
type ModOverview interface {
	ModOverview() ModOverviewPage
}

// ModWindowHost is what W works through with no map open: the mod's fields
// and overview, and the open of a mod. A map's own host answers the same.
type ModWindowHost interface {
	InspectionWorkspace
	ModOverview
}

// SetModHost gives the editor the host W works through with no map open.
func (e *MapEditor) SetModHost(host func() ModWindowHost) { e.modHost = host }

// modEdits is the host W works through: the open map's, else with no map
// the mod host's.
func (e *MapEditor) modEdits() any {
	if e.doc != nil {
		if _, ok := Seam[ModWindowHost](e.doc.Edits); ok || e.modHost == nil {
			return e.doc.Edits
		}
	}
	if e.modHost != nil {
		return e.modHost()
	}
	return nil
}

// modOverCatalog reports the mod window open over the map list, the state
// of W with no map open.
func (e *MapEditor) modOverCatalog() bool { return e.modWindow && e.catalog && e.doc == nil }

// modOverview is the overview page of the mod W has open, false with none.
func (e *MapEditor) modOverview() (ModOverviewPage, bool) {
	host, ok := Seam[ModOverview](e.modEdits())
	if !ok {
		return ModOverviewPage{}, false
	}
	p := host.ModOverview()
	return p, len(p.Sections) > 0
}

// W's pages, as modPage holds them.
const (
	modPageFields   = iota // the mod's fields and its missions
	modPageOverview        // what the mod holds and what the game says of it
	modPageGraph           // the campaign as a graph
	modPageTerrain         // the mod's tile groups and their strips
	modPageTexts           // the mod's text keys in each language
	modPageItems           // the item rows the mod adds, changes or switches off
	modPageFiles           // the install files the mod replaces
	modPageCharacters
	modPageSpells     // the mod's spell book and the spells' numbers
	modPageDialogues  // the dialogues of the open map
	modPageTowns      // the mod's towns and tavern offers
	modPageBodies     // the mod's body sheets and the bodies its weapons are drawn with
	modPageCompanions // the mod's companion join conditions
	modPageScreens    // the mod's menu screens and actions
	modPageSettings   // the mod's settings
	modPageSpeakers   // the mod's speaker records
	modPageGlobals    // the mod's global variables
)

// modPageWords is each page's tab word and the help its title's (?) mark
// shows, what the page changes in the game, in the order of the pages.
var modPageWords = []struct{ tabWord, helpWord string }{
	{tabWord: "editor.mod.missions", helpWord: "editor.mod.missions.help"},
	{tabWord: "editor.mod.overview", helpWord: "editor.mod.overview.help"},
	{tabWord: "editor.graph.tab", helpWord: "editor.graph.help"},
	{tabWord: "editor.mod.terrain", helpWord: "editor.terrain.help"},
	{tabWord: "editor.mod.texts", helpWord: "editor.texts.help"},
	{tabWord: "editor.mod.items", helpWord: "editor.items.help"},
	{tabWord: "editor.mod.files", helpWord: "editor.files.help"},
	{tabWord: "editor.mod.characters", helpWord: "editor.characters.help"},
	{tabWord: "editor.mod.spells", helpWord: "editor.spells.help"},
	{tabWord: "editor.mod.dialogues", helpWord: "editor.dialogues.help"},
	{tabWord: "editor.mod.towns", helpWord: "editor.towns.help"},
	{tabWord: "editor.mod.bodies", helpWord: "editor.bodies.help"},
	{tabWord: "editor.mod.companions", helpWord: "editor.companions.help"},
	{tabWord: "editor.mod.screens", helpWord: "editor.screens.help"},
	{tabWord: "editor.mod.settings", helpWord: "editor.settings.help"},
	{tabWord: "editor.mod.speakers", helpWord: "editor.speakers.help"},
	{tabWord: "editor.mod.globals", helpWord: "editor.globals.help"},
}

// The workspace scopes of W's pages of a scope of their own.
const (
	// ModTerrainScope is the fields of the tile groups the open mod adds.
	ModTerrainScope = "terrain"
	// ModTextsScope is the fields of the open mod's text keys.
	ModTextsScope = "texts"
	// ModItemsScope is the fields of the open mod's item rows.
	ModItemsScope = "items"
	// ModFilesScope is the fields of the install files the open mod replaces.
	ModFilesScope = "installfiles"
	// ModCharactersScope holds the mod's character names and faces.
	ModCharactersScope = "characters"
	// ModSpellsScope is the mod's spell rows and its book.
	ModSpellsScope = "spells"
	// ModDialoguesScope is the open map's dialogues.
	ModDialoguesScope = "dialogues"
	// ModTownsScope is the mod's towns and tavern offers.
	ModTownsScope = "towns"
	// ModBodiesScope is the mod's body sheets and weapon bodies.
	ModBodiesScope = "bodies"
	// ModScreensScope is the mod's menu screens and actions.
	ModScreensScope = "screens"
	// ModSettingsScope is the mod's settings.
	ModSettingsScope = "settings"
	// ModSpeakersScope is the mod's speaker records.
	ModSpeakersScope = "speakers"
	// ModCompanionsScope is the mod's companion join conditions.
	ModCompanionsScope = "companions"
	// ModGlobalsScope is the mod's global variables.
	ModGlobalsScope = "globals"
)

// GlobalNewKey is the Globals page.s adder.
const GlobalNewKey = "newglobal"

// The keys of the Dialogues page's rows: a dialogue's summary and its Open
// button end in the dialogue's name.
const (
	DialogueInfoKey = "info."
	DialogueOpenKey = "open."
	DialogueNewKey  = "new"
)

// modScopePages is W's pages that hold the workspace fields of a scope of
// their own, in tab order; a page is shown while the host gives its fields.
var modScopePages = []struct {
	page  int
	scope string
}{{modPageTerrain, ModTerrainScope}, {modPageTexts, ModTextsScope}, {modPageCharacters, ModCharactersScope}, {modPageItems, ModItemsScope}, {modPageSpells, ModSpellsScope}, {modPageDialogues, ModDialoguesScope}, {modPageTowns, ModTownsScope}, {modPageBodies, ModBodiesScope}, {modPageCompanions, ModCompanionsScope}, {modPageScreens, ModScreensScope}, {modPageSettings, ModSettingsScope}, {modPageSpeakers, ModSpeakersScope}, {modPageGlobals, ModGlobalsScope}, {modPageFiles, ModFilesScope}}

// modHeldPages are the pages of modScopePages kept out of W: no tab or key
// reaches them.
var modHeldPages = []int{modPageFiles}

// modPageScope is the workspace scope of W's page n, "" for a page that
// holds no fields of a scope of its own.
func modPageScope(n int) string {
	for _, p := range modScopePages {
		if p.page == n {
			return p.scope
		}
	}
	return ""
}

// modPages is W's pages in tab order: the mod's fields, the overview when
// the host gives one, the campaign graph when the host draws one, then each
// page of modScopePages the host gives fields for.
func (e *MapEditor) modPages() []int {
	pages := []int{modPageFields}
	if _, ok := e.modOverview(); ok {
		pages = append(pages, modPageOverview)
	}
	if _, ok := e.modGraph(); ok {
		pages = append(pages, modPageGraph)
	}
	if host, ok := e.workspace(); ok {
		for _, p := range modScopePages {
			if !slices.Contains(modHeldPages, p.page) && workspaceHolds(host, p.scope) {
				pages = append(pages, p.page)
			}
		}
	}
	return pages
}

// modTabs is W's tab captions and the tab of the page shown, none for a
// window of one page. A page the host no longer gives falls back to the
// mod's fields.
func (e *MapEditor) modTabs() ([]string, int) {
	pages := e.modPages()
	if !slices.Contains(pages, e.modPage) {
		e.modPage = modPageFields
	}
	if len(pages) < 2 {
		return nil, 0
	}
	tabs := make([]string, len(pages))
	for i, page := range pages {
		tabs[i] = e.word(modPageWords[page].tabWord)
	}
	return tabs, slices.Index(pages, e.modPage)
}

// turnModPage shows W's page of tab n; a negative n shows the page after
// the one shown, the first after the last. It reports false for a window
// of one page, and stays on the fields page while its field refuses.
func (e *MapEditor) turnModPage(n int) bool {
	pages := e.modPages()
	if len(pages) < 2 {
		return false
	}
	if n < 0 {
		n = (slices.Index(pages, e.modPage) + 1) % len(pages)
	}
	if e.modConfirm != "" {
		e.modConfirm, e.modStatus = "", ""
	}
	if n < len(pages) && (e.modPage == modPageOverview || e.applyModField() == nil) {
		e.showModPage(pages[n])
	}
	return true
}

// showModPage shows W's page n: its rows and its graph from the top, the
// keyboard on its first control.
func (e *MapEditor) showModPage(n int) {
	// The graph page and the pages of modScopePages hold fields of their
	// own scope.
	reload := e.modPage == modPageGraph || n == modPageGraph || modPageScope(e.modPage) != "" || modPageScope(n) != ""
	if n != modPageGraph {
		e.graphLink = false
	}
	e.modPage, e.objectTop, e.modGridTop, e.graphAt = n, 0, 0, image.Point{}
	e.modUnfolded = nil
	e.obj.focus = 0
	if reload {
		e.dropObject()
		e.loadObject()
	}
	if n != modPageFields && modPageScope(n) == "" {
		e.obj.focus = len(e.obj.fields)
	}
}

// openModPage shows the page W opens a mod on: the overview when the host
// says so, else the mod's fields.
func (e *MapEditor) openModPage() {
	if p, ok := e.modOverview(); ok && p.First {
		e.showModPage(modPageOverview)
	} else {
		e.modPage = modPageFields
	}
	e.obj.focus = -1
}

func (e *MapEditor) workspace() (InspectionWorkspace, bool) {
	if e.modWindow {
		host, ok := Seam[InspectionWorkspace](e.modEdits())
		return host, ok
	}
	if !e.editable() {
		return nil, false
	}
	host, ok := Seam[InspectionWorkspace](e.doc.Edits)
	return host, ok
}

func (e *MapEditor) keyWorkspace(key string) error {
	host, ok := e.workspace()
	noMap := e.doc == nil && key == "package"
	if key == "package" {
		host, ok = Seam[InspectionWorkspace](e.modEdits())
	}
	if !ok || e.catalog && !noMap {
		e.message = e.plainWord("editor.workspace.openfirst")
		return nil
	}
	fields := host.WorkspaceFields(key)
	if len(fields) == 0 {
		e.message = e.plainWord("editor.workspace.nofields")
		return nil
	}
	e.leave(leaveDrag | leavePick | leaveReport)
	if key == "package" {
		e.message = ""
		e.modWindow = true
		e.modConfirm = ""
		e.objectHidden = false
		e.modPage = modPageFields
		e.dropObject()
		e.loadObject()
		e.objectSpec()
		e.openModPage()
		return nil
	}
	e.openPrompt(editorPrompt{kind: promptWorkspace, scope: key, path: fieldInput(fields[0])})
	return nil
}

// openPage opens the pages prompt on the page called name, at its text.
func (e *MapEditor) openPage(name string) {
	if _, err := e.commandSetMapField(mapField{Scope: "pages", Key: "page", Value: name}); err != nil {
		e.message = err.Error()
		return
	}
	host, ok := e.workspace()
	if !ok {
		return
	}
	fields := host.WorkspaceFields("pages")
	if len(fields) < 2 {
		return
	}
	e.leave(leaveDrag | leavePick | leaveReport)
	e.openPrompt(editorPrompt{kind: promptWorkspace, scope: "pages", field: 1, path: fieldInput(fields[1])})
}

func (e *MapEditor) setWorkspaceField(value string) error {
	_, ok := e.workspace()
	fields := e.promptFields()
	if !ok || e.prompt.field >= len(fields) {
		return fmt.Errorf("workspace field is unavailable")
	}
	if _, err := e.commandSetMapField(mapField{Scope: e.prompt.scope, Key: fields[e.prompt.field].Key, Value: value}); err != nil {
		e.message = err.Error()
		return err
	}
	if e.prompt.scope == "pages" && fields[e.prompt.field].Key == "page" {
		fields = e.promptFields()
		if len(fields) > 1 {
			e.prompt.field, e.prompt.path = 1, fieldInput(fields[1])
			e.input = editorInputState{}
			return nil
		}
	}
	e.leave(leavePrompt)
	e.cancelRestore = nil
	return nil
}

func (e *MapEditor) multilinePrompt() bool {
	if e.prompt.kind != promptWorkspace {
		return false
	}
	fields := e.promptFields()
	return e.prompt.field < len(fields) && (fields[e.prompt.field].Key == "body" || e.prompt.scope == "metadata" && fields[e.prompt.field].Key == "description")
}

func (e *MapEditor) keyNewline(string) error {
	if e.multilinePrompt() || e.objectTyping() && e.messageTextField(e.obj.focus) {
		e.TextInput("\n")
	}
	return nil
}

func (e *MapEditor) keyClear(string) error {
	if e.prompt.open() || (e.messagePage != 0 || e.modWindow) && e.objectTyping() {
		if m, _ := e.inputModel(); m != nil {
			m.SelectAll()
			m.Replace("")
			e.input.edited()
			*e.input.target = m.Text
		}
	}
	return nil
}

func (e *MapEditor) keyHelp(string) error {
	title := e.word("editor.keys.title")
	if e.report.open && e.report.note == title {
		e.leave(leaveReport)
		return nil
	}
	var rows []InspectionFinding
	seen := map[string]bool{}
	for _, line := range e.allHelpLines() {
		if seen[line] {
			continue
		}
		seen[line] = true
		rows = append(rows, InspectionFinding{Rule: keyListRule, Text: line})
	}
	rows = append(rows, InspectionFinding{Rule: keyListRule, Text: e.saveHelp()})
	e.leave(leaveDrag | leavePick)
	e.openReport(rows, title, nil)
	return nil
}
