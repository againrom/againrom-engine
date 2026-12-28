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

// ModStatusLine is one warning line in W's status area; Page, where set,
// is the page a press on the line opens: a scope of modScopePages, or
// ModMissionsPage; "" opens none. Here says it is about the map whose
// settings show, or the mission it is played as.
type ModStatusLine struct {
	Text string
	Page string
	Here bool
}

// ModMissionsPage names the page of a map's settings: the mission the map is
// played as. ModAboutPage names the page of the whole mod's own fields.
const (
	ModMissionsPage = "missions"
	ModAboutPage    = "about"
)

// modPageNamed is W's page a status warning names, false for none.
func modPageNamed(name string) (int, bool) {
	switch name {
	case ModMissionsPage:
		return modPageFields, true
	case ModAboutPage:
		return modPageAbout, true
	}
	for _, p := range modScopePages {
		if p.scope == name && name != "" {
			return p.page, true
		}
	}
	return 0, false
}

// ModStatus is the state of the mod W works in: whether one is open, its id
// and packed flag, its refusal and packed lines ("the game will not load the
// mod"), and its check warnings that open their page.
type ModStatus struct {
	Open     bool
	ID       string
	Packed   bool
	Issues   []string
	Warnings []ModStatusLine
}

// ModStatusProvider is a document host that gives W the status of the mod
// open in it.
type ModStatusProvider interface {
	ModStatus() ModStatus
}

// ModWindowHost is what W works through with no map open: the mod's fields
// and status, and the open of a mod. A map's own host answers the same.
type ModWindowHost interface {
	InspectionWorkspace
	ModStatusProvider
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
func (e *MapEditor) modOverCatalog() bool {
	return e.windowRules().rows != nil && e.catalog && e.doc == nil
}

// modStatus is the status of the mod W works in; a host that does not
// implement ModStatusProvider is treated as an open mod.
func (e *MapEditor) currentModStatus() ModStatus {
	if host, ok := Seam[ModStatusProvider](e.modEdits()); ok {
		return host.ModStatus()
	}
	return ModStatus{Open: true}
}

// W's pages, as modPage holds them.
const (
	modPageFields  = iota // the start screen (no mod open) or the chosen map's settings
	modPageGraph          // the campaign as a graph
	modPageTerrain        // the mod's tile groups and their strips
	modPageItems          // the item rows the mod adds, changes or switches off
	modPageFiles          // the install files the mod replaces
	modPageCharacters
	modPageAdjustments // the mission starts' character adjustments
	modPageSpells      // the mod's spell book and the spells' numbers
	modPageDialogues   // the dialogues of the open map
	modPageTowns       // the mod's towns and tavern offers
	modPageBodies      // the mod's body sheets and the bodies its weapons are drawn with
	modPageCompanions  // the mod's companion join conditions
	modPageScreens     // the mod's menu screens and actions
	modPageSettings    // the mod's settings
	modPageSpeakers    // the mod's speaker records
	modPageGlobals     // the mod's global variables
	modPageWorldMap    // the missions' points and passages on the world map
	modPageDocuments   // the mod's document registers and their entries
	modPageDolls       // the mod's paper dolls
	modPageStructures  // the mod's structure classes
	modPageObjects     // the mod's map object classes
	modPageCreatures   // the mod's creatures
	modPageAbout       // the whole mod's own fields
	modPagePositions
	modPageScripts
)

type modPageRule struct {
	name, tabWord, helpWord, emptyWord string
	missions, graph, dialogues, about  bool
	firstColumn                        int
}

func pageRule(n int) modPageRule {
	if n < 0 || n >= len(modPageWords) {
		return modPageRule{}
	}
	return modPageWords[n]
}

func (e *MapEditor) pageRules() modPageRule { return pageRule(e.modPage) }

// ModPageName is the name of the mod page whose fields are scope's, empty
// for none.
func ModPageName(scope string) string {
	if n, ok := modPageNamed(scope); ok {
		return pageRule(n).name
	}
	return ""
}

// modPageWords is each page's name, which addresses and state use, its tab
// word and the help its title's (?) mark shows, what the page changes in the
// game, in the order of the pages.
var modPageWords = []modPageRule{
	{name: "missions", tabWord: "editor.modlist.maps", helpWord: "editor.mod.missions.help", missions: true},
	{name: "graph", tabWord: "editor.graph.tab", helpWord: "editor.graph.help", graph: true},
	{name: "terrain", tabWord: "editor.mod.terrain", helpWord: "editor.terrain.help", emptyWord: "editor.terrain.empty"},
	{name: "items", tabWord: "editor.mod.items", helpWord: "editor.items.help", emptyWord: "editor.items.empty"},
	{name: "files", tabWord: "editor.mod.files", helpWord: "editor.files.help"},
	{name: "characters", tabWord: "editor.mod.characters", helpWord: "editor.characters.help", emptyWord: "editor.characters.empty"},
	{name: "adjustments", tabWord: "editor.mod.adjustments", helpWord: "editor.adjustments.help", emptyWord: "editor.adjustments.empty"},
	{name: "spells", tabWord: "editor.mod.spells", helpWord: "editor.spells.help"},
	{name: "dialogues", tabWord: "editor.mod.dialogues", helpWord: "editor.dialogues.help", dialogues: true},
	{name: "towns", tabWord: "editor.mod.towns", helpWord: "editor.towns.help", emptyWord: "editor.towns.empty", firstColumn: 22},
	{name: "bodies", tabWord: "editor.mod.bodies", helpWord: "editor.bodies.help", emptyWord: "editor.bodies.empty"},
	{name: "companions", tabWord: "editor.mod.companions", helpWord: "editor.companions.help", emptyWord: "editor.companions.empty"},
	{name: "screens", tabWord: "editor.mod.screens", helpWord: "editor.screens.help", emptyWord: "editor.screens.empty"},
	{name: "settings", tabWord: "editor.mod.settings", helpWord: "editor.settings.help", emptyWord: "editor.settings.empty"},
	{name: "speakers", tabWord: "editor.mod.speakers", helpWord: "editor.speakers.help", emptyWord: "editor.speakers.empty"},
	{name: "globals", tabWord: "editor.mod.globals", helpWord: "editor.globals.help", emptyWord: "editor.globals.empty"},
	{name: "worldmap", tabWord: "editor.worldmap.tab", helpWord: "editor.worldmap.help"},
	{name: "documents", tabWord: "editor.mod.documents", helpWord: "editor.documents.help", emptyWord: "editor.documents.empty"},
	{name: "dolls", tabWord: "editor.mod.dolls", helpWord: "editor.dolls.help", emptyWord: "editor.dolls.empty"},
	{name: "structures", tabWord: "editor.mod.structures", helpWord: "editor.structures.help", emptyWord: "editor.structures.empty"},
	{name: "objects", tabWord: "editor.bar.objects", helpWord: "editor.objects.help", emptyWord: "editor.objects.empty"},
	{name: "creatures", tabWord: "editor.mod.creatures", helpWord: "editor.creatures.help", emptyWord: "editor.creatures.empty"},
	{name: ModAboutPage, tabWord: "editor.mod.about", helpWord: "editor.mod.about.help", about: true},
	{name: "positions", tabWord: "editor.mod.positions", helpWord: "editor.positions.help", emptyWord: "editor.positions.empty"},
	{name: ModScriptsScope, tabWord: "editor.mod.scripts", helpWord: "editor.mod.scripts.help", emptyWord: "editor.mod.scripts.empty", firstColumn: 24},
}

// The workspace scopes of W's pages of a scope of their own.
const (
	// ModTerrainScope is the fields of the tile groups the open mod adds.
	ModTerrainScope = "terrain"
	// ModItemsScope is the fields of the open mod's item rows.
	ModItemsScope     = "items"
	ModPositionsScope = "positions"
	ModScriptsScope   = "scripts"
	// ModFilesScope is the fields of the install files the open mod replaces.
	ModFilesScope = "installfiles"
	// ModCharactersScope holds the mod's character names and faces.
	ModCharactersScope = "characters"
	// ModAdjustmentsScope is the characters the mod's missions change at a fresh start.
	ModAdjustmentsScope = "adjustments"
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
	// ModWorldMapScope is the missions' points and passages on the world map.
	ModWorldMapScope = "worldmap"
	// ModDocumentsScope is the mod's document registers and their entries.
	ModDocumentsScope = "documents"
	// ModDollsScope is the mod's paper dolls.
	ModDollsScope = "dolls"
	// ModStructuresScope is the mod's structure classes.
	ModStructuresScope = "structures"
	// ModCreaturesScope is the mod's creatures.
	ModCreaturesScope = "creatures"
	// ModObjectsScope is the mod's map object classes.
	ModObjectsScope = "objects"
)

// DocumentNewKey is the Documents page's adder of a register.
const DocumentNewKey = "newregister"

// ModDetailKey heads the key of a button that opens a view of the chosen
// thing of a list page (InspectionField.Detail); the window holds the view,
// the host is not asked. The key with no name shows the thing's own view.
const ModDetailKey = "detail:"

// GlobalNewKey is the Globals page.s adder.
const GlobalNewKey = "newglobal"

// The keys of the Dialogues page's rows: a dialogue's summary and its Open
// button end in the dialogue's name.
const (
	DialogueInfoKey = "info."
	DialogueOpenKey = "open."
	DialogueNewKey  = "new"
	DialogueNoneKey = "none"
)

// modScopePages is W's pages that hold the workspace fields of a scope of
// their own, in tab order; a page is shown while the host gives its fields.
var modScopePages = []struct {
	page  int
	scope string
}{{modPageWorldMap, ModWorldMapScope}, {modPageTerrain, ModTerrainScope}, {modPageCharacters, ModCharactersScope}, {modPageAdjustments, ModAdjustmentsScope}, {modPageItems, ModItemsScope}, {modPagePositions, ModPositionsScope}, {modPageSpells, ModSpellsScope}, {modPageDialogues, ModDialoguesScope}, {modPageTowns, ModTownsScope}, {modPageBodies, ModBodiesScope}, {modPageCompanions, ModCompanionsScope}, {modPageScreens, ModScreensScope}, {modPageSettings, ModSettingsScope}, {modPageSpeakers, ModSpeakersScope}, {modPageCreatures, ModCreaturesScope}, {modPageStructures, ModStructuresScope}, {modPageObjects, ModObjectsScope}, {modPageGlobals, ModGlobalsScope}, {modPageDocuments, ModDocumentsScope}, {modPageDolls, ModDollsScope}, {modPageFiles, ModFilesScope}, {modPageScripts, ModScriptsScope}}

// modHeldPages are the pages of modScopePages kept out of W: no tab or key
// reaches them.
var modHeldPages = []int{modPageFiles, modPageCompanions}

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

// modPages is W's pages in tab order: the start screen alone with no mod
// open, else the whole mod's fields, the maps, the campaign graph when the host draws one,
// then each page of modScopePages the host gives fields for.
func (e *MapEditor) modPages() []int {
	pages := []int{modPageFields}
	if !e.currentModStatus().Open {
		return pages
	}
	pages = []int{modPageAbout, modPageFields}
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
	unsaved := map[string]bool{}
	if h, ok := Seam[InspectionHome](e.modEdits()); ok {
		for _, p := range h.UnsavedParts() {
			unsaved[p.Page] = true
		}
	}
	for i, page := range pages {
		tabs[i] = e.word(modPageWords[page].tabWord)
		if unsaved[modPageWords[page].name] {
			tabs[i] += " *"
		}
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
		e.dismissModQuestion()
	}
	if n < len(pages) && e.applyModField() == nil {
		e.showModPage(pages[n])
	}
	return true
}

// showModPage shows W's page n: its rows and its graph from the top, the
// keyboard on its first control.
func (e *MapEditor) showModPage(n int) {
	reload := n != e.modPage || pageRule(n).graph || modPageScope(n) != ""
	if !pageRule(n).graph {
		e.graphLink = false
	}
	e.modPage, e.objectTop, e.modGridTop, e.modFieldsTop, e.graphAt = n, 0, 0, 0, image.Point{}
	e.modRefusal, e.modReveal = "", true
	e.obj.focus = 0
	if reload {
		e.dropObject()
		e.loadObject()
	}
	if r := pageRule(n); !r.missions && !r.about && modPageScope(n) == "" {
		e.obj.focus = len(e.obj.fields)
	}
}

// openModPage shows the page W opens a mod on: its maps' settings (or the
// start screen when no mod is open), the mod's own fields when it has no map.
func (e *MapEditor) openModPage() {
	e.modPage = modPageFields
	if host, ok := Seam[InspectionModContents](e.modEdits()); ok && e.currentModStatus().Open && len(host.ModContents()[ModMissionsPage]) == 0 {
		e.modPage = modPageAbout
	}
	e.dropObject()
	e.loadObject()
	e.obj.focus = -1
}

func (e *MapEditor) workspace() (InspectionWorkspace, bool) {
	if e.windowRules().scope != nil {
		host, ok := Seam[InspectionWorkspace](e.modEdits())
		return host, ok
	}
	if !e.editable() {
		return nil, false
	}
	host, ok := Seam[InspectionWorkspace](e.doc.Edits)
	return host, ok
}

type workspaceRows struct {
	source listSource
	fields []InspectionField
}

func (e *MapEditor) openWorkspacePrompt(host InspectionWorkspace, scope string, fields []InspectionField, n int) {
	rows := &workspaceRows{source: e.listSource(host, false), fields: fields}
	e.openPrompt(editorPrompt{kind: promptWorkspace, scope: scope, field: n, path: fieldInput(fields[n]), workspace: rows})
}

func (e *MapEditor) keyWorkspace(key string) error {
	host, ok := e.workspace()
	noMap := e.doc == nil && key == "package"
	if key == "package" {
		host, ok = Seam[InspectionWorkspace](e.modEdits())
	}
	if key == "package" && ok && e.doc != nil {
		e.leave(leaveCatalog)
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
	if e.applyWindowDraft() != nil {
		return nil // the window stays with the reason
	}
	if key == "package" {
		e.openModMode()
		return nil
	}
	e.leave(leaveDrag | leavePick | leaveReport)
	e.openWorkspacePrompt(host, key, fields, 0)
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
	e.openWorkspacePrompt(host, "pages", fields, 1)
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
	if e.multilinePrompt() || e.objectTyping() && e.multilineField(e.obj.focus) {
		e.TextInput("\n")
	}
	return nil
}

func (e *MapEditor) keyClear(string) error {
	if e.prompt.open() || (e.messagePage != 0 || e.windowRules().commitField != nil) && e.objectTyping() {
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
