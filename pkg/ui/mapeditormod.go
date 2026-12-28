package ui

import (
	"errors"
	"fmt"
	"github.com/hajimehoshi/ebiten/v2"
	"image"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/pathdialog"
)

// modButtonRow is one button of W's bottom row.
type modButtonRow struct{ action, word string }

// modStartButtons is W's button row on the start screen (no mod open).
var modStartButtons = []modButtonRow{
	{action: "open", word: "editor.mod.openother"},
	{action: "close", word: "editor.mod.close"},
}

// modButtons is W's button row with a mod open, in order. Each acts on the
// window; a map's own actions stand on its page.
var modButtons = []modButtonRow{
	{action: "save", word: "editor.mod.save"},
	{action: "publish", word: "editor.mod.publish"},
	{action: "moveold", word: "editor.mod.moveold"},
	{action: "closemod", word: "editor.mod.closemod"},
}

// activeModButtons is W's button row for its current state.
func (e *MapEditor) activeModButtons() []modButtonRow {
	st := e.currentModStatus()
	if !st.Open {
		return modStartButtons
	}
	return modButtons
}

// modButtonIndex is the place of action's button in W's active button row.
func (e *MapEditor) modButtonIndex(action string) int {
	for n, b := range e.activeModButtons() {
		if b.action == action {
			return n
		}
	}
	return -1
}

// The start window's own size before the modder drags one: the editor's own
// room limits it. An open mod fills the work area instead.
const (
	// modNotesShown is the most lines the window's notes take.
	modNotesShown   = 4
	modWindowWidth  = 1500
	modWindowHeight = 900
	// modWindowFallback is the width of a room too small for the whole window.
	modWindowFallback = 1160
)

// modWindowSize is the mod window's size for a page of any rows: the work
// area of the Mod mode, else its own size or what the editor's room holds.
func (e *MapEditor) modWindowSize() image.Point {
	if e.modMode() {
		return e.mapArea().Size()
	}
	return image.Pt(min(modWindowWidth, e.window.X-16), min(modWindowHeight, e.popupRoom().Dy()-8))
}

func (e *MapEditor) FocusModField(key string) bool {
	if e.windowRules().scope == nil {
		return false
	}
	e.loadObject()
	if n := e.modButtonIndex(key); n >= 0 {
		e.obj.focus = len(e.obj.fields) + n
		return true
	}
	focus := func() bool {
		for i, f := range e.obj.fields {
			if f.Key == key && !f.ReadOnly {
				e.obj.detail = f.Parent
				e.objectSpec()
				e.focusObjectField(i)
				return true
			}
		}
		return false
	}
	if focus() {
		return true
	}
	page := e.modPage
	// Each page holds its own fields only: a field of the chosen map or of
	// the whole mod is focused on its page.
	for _, own := range []int{modPageFields, modPageAbout} {
		e.modPage = own
		e.dropObject()
		e.loadObject()
		if focus() {
			return true
		}
	}
	e.modPage = page
	e.dropObject()
	e.loadObject()
	return false
}

func (e *MapEditor) ModWindowOpen() bool { return e.windowRules().modal }

// InspectionModMaps is a host that lists the maps of its open mod: the
// package field "map", one choice per map with its role, the map these
// edits hold chosen. Setting that field to a choice opens its map.
type InspectionModMaps interface {
	ModMaps() InspectionField
}

// modMapList is the open mod's list of maps as the host gives it, which the
// Open window's group of the mod's maps reads.
func (e *MapEditor) modMapList() (InspectionField, bool) {
	host, ok := Seam[InspectionModMaps](e.modEdits())
	if !ok {
		return InspectionField{}, false
	}
	f := host.ModMaps()
	return f, len(f.Choices) > 0
}

// OpenModMap opens row n, from 1, of the mod's list of maps as a tab: the
// route of the list's Open button and of the Open window's group.
func (e *MapEditor) OpenModMap(n int) error {
	_, err := e.commandSetMapField(mapField{Scope: "package", Key: "map", Value: strconv.Itoa(n)})
	var other *OtherGameMap
	if errors.As(err, &other) {
		return e.Open(other.File)
	}
	return err
}

// InspectionMod is one mod the editor can open: its label in host text, and
// the path the open command takes, a mod folder, its mod.toml or a packed
// mod.
type InspectionMod struct{ Label, Path string }

// InspectionModList is a host that lists the mods the editor can open: the
// mods the mod window's start screen offers, read from the mods folder.
type InspectionModList interface {
	OpenMods() []InspectionMod
}

// catalogModList is the mods the Map window's Mods block shows, read from
// the host when the Map window opens and after a mod command changes the
// mods folder: the host reads the folder, not every frame.
type catalogModList struct {
	held bool
	rows []InspectionMod
}

// openMods are the mods the Map window's Mods block offers, none when the
// host lists none.
func (e *MapEditor) openMods() []InspectionMod {
	if !e.catalogMods.held {
		e.catalogMods = catalogModList{held: true}
		if host, ok := Seam[InspectionModList](e.modEdits()); ok {
			e.catalogMods.rows = host.OpenMods()
		}
	}
	return e.catalogMods.rows
}

// openModRow opens mod n of the Map window's Mods block as the mod window's
// Open action opens a row of its start screen.
func (e *MapEditor) openModRow(n int) {
	mods := e.openMods()
	if n < 0 || n >= len(mods) {
		return
	}
	_ = e.openMod(mods[n].Path)
}

// openMod opens the mod at path through the mod window's open command: the
// mod window stands first, so the command runs with no map open, then the
// folder-open route takes the path: unsaved changes of an open mod ask the
// leave question. A refusal shows in the message. A mod of the other game that
// needs an answer first asks it before anything is applied.
func (e *MapEditor) openMod(path string) error {
	e.catalogMods.held = false
	if _, asked, err := e.askGame(leaveStep{open: true, source: path, workspace: true}); asked || err != nil {
		if err != nil {
			e.message = e.refusalText(err)
		}
		return err
	}
	err := e.cancelsBefore(func() error {
		if !e.ModWindowOpen() {
			// The window that stands now closes: what it holds is applied first.
			if err := e.applyWindowDraft(); err != nil {
				return err
			}
			e.selectWindow(&modWindowRow)
			e.objectHidden = false
			e.dropObject()
			e.loadObject()
		}
		return e.modAction("folder-open", path)
	})
	if err != nil {
		e.message = err.Error()
	}
	return err
}

func (e *MapEditor) applyModField() error {
	o := &e.obj
	if o.focus < 0 || o.focus >= len(o.fields) {
		return nil
	}
	f := o.fields[o.focus]
	if f.Action {
		return nil
	}
	if o.buf[o.focus] == fieldInput(f) {
		return nil
	}
	e.modApplying = true
	defer func() { e.modApplying = false }()
	return e.modAction(f.Key, o.buf[o.focus])
}

// leaveModField applies the mod window's focused field before a press moves
// the focus, as Enter does, and reports whether the focus may move. A value
// the field refuses shows its refusal and keeps the focus.
func (e *MapEditor) leaveModField() bool {
	commit := e.windowRules().commitField
	return commit == nil || commit(e) == nil
}

func (e *MapEditor) modAction(key, value string) error {
	if strings.HasPrefix(key, "graph.") {
		return e.graphAction(key, value)
	}
	if key == ModMapOpenKey {
		return e.openShownMap()
	}
	if _, ok := e.workspace(); !ok {
		return nil
	}
	if e.pageRules().dialogues && (key == DialogueNewKey || strings.HasPrefix(key, DialogueOpenKey)) {
		return e.modSetField(ModDialoguesScope, key, value)
	}
	scope := "package"
	if e.graphEditing() && (key == "AutoGetMission" || slices.ContainsFunc(e.obj.fields, func(f InspectionField) bool { return f.Key == key })) {
		scope = e.modFieldScope()
	}
	if own := modPageScope(e.modPage); own != "" && (slices.ContainsFunc(e.obj.fields, func(f InspectionField) bool { return f.Key == key }) || slices.Contains(e.obj.tableKeys, key)) {
		scope = own
	}
	return e.modSetField(scope, key, value)
}

// modSetField sets key of scope to value through the window's one route and
// shows W again with its focus kept: the field route of W's fields, buttons
// and rows, and of set. A confirmation the host asks stands as W's
// question. A leave of unsaved changes asks the leave question.
// refreshModFields reads the open mod window's fields again, keeping its
// focus and detail; a closed window has nothing to read.
func (e *MapEditor) refreshModFields() {
	if e.windowRules().scope == nil {
		return
	}
	focus, detail := e.obj.focus, e.obj.detail
	e.dropObject()
	e.loadObject()
	e.obj.detail = detail
	e.obj.focus = min(focus, len(e.obj.fields)+e.modButtonCount()-1)
}

func (e *MapEditor) shownDialogue(scope, key string) int {
	if e.windowRules().action == nil || e.modFieldScope() != scope {
		return -1
	}
	return slices.IndexFunc(e.obj.fields, func(f InspectionField) bool {
		return f.Key == key && f.Action && f.Dialogue.Name != ""
	})
}

func (e *MapEditor) modSetField(scope, key, value string) error {
	if key == ModNewGameKey {
		return e.askNewGame(true)
	}
	if mission := e.modConfirmMission; mission != "" && e.modConfirm == key && value == "confirmed" {
		// The answer to a mission tool's question acts on that mission's row.
		_, err := e.modMissionEdit(func(host ModMissionPlacer) (*InspectionDocument, error) {
			return host.WriteModMission(mission, []ModField{{Key: key, Value: value}})
		}, mission)
		return err
	}
	if scope == "package" && (key == "folder-open" || key == "folder") {
		if _, asked, err := e.askGame(leaveStep{open: true, source: strings.TrimSpace(value), workspace: true}); asked || err != nil {
			return err
		}
	}
	if scope == "package" && key == "folder-open" && !e.modDiscarding {
		if err := e.applyWindowDraft(); err != nil {
			return err
		}
	}
	if scope == "package" && key == "folder-open" && !e.modDiscarding && e.unsaved() {
		e.askLeave(leaveStep{open: true, source: strings.TrimSpace(value), workspace: true})
		return nil
	}
	if name, ok := strings.CutPrefix(key, ModDetailKey); ok && e.windowRules().action != nil && e.pageRules().emptyWord != "" {
		e.obj.detail = name
		return nil
	}
	if scope == ModScriptsScope {
		if e.modPage != modPageScripts {
			e.showModPage(modPageScripts)
		}
		if key == "check" || key == "preview" {
			report, err := e.checkScripts(key == "preview")
			if err != nil {
				return err
			}
			e.obj.scripts, e.modNotesTop, e.modRefusal = report, 0, ""
			return nil
		}
	}
	if scope == ModDialoguesScope {
		switch name, open := strings.CutPrefix(key, DialogueOpenKey); {
		case key == DialogueNewKey:
			return e.NewDialogue()
		case open:
			return e.OpenDialogue(name)
		}
	}
	if i := e.shownDialogue(scope, key); i >= 0 {
		return e.openModDialogue(e.obj.fields[i].Dialogue)
	}
	focus, detail := e.obj.focus, e.obj.detail
	button := -1
	fieldKey := ""
	if focus >= len(e.obj.fields) {
		button = focus - len(e.obj.fields)
	} else if focus >= 0 {
		fieldKey = e.obj.fields[focus].Key
	}
	var missionKey string
	if e.graphShown() && (key == "place" || key == "number" || key == "remove") {
		page, _ := e.modGraph()
		for _, node := range page.Nodes {
			if node.Kind == GraphMission && node.Number == e.graphMission {
				missionKey = node.MissionKey
				break
			}
		}
	}
	before, was := modGroups(e.obj.fields), e.homeMod()
	_, err := e.commandSetMapField(mapField{Scope: scope, Key: key, Value: value})
	if scope == "package" && (key == "save" || key == "publish-save") && e.noteModSave(e.modEdits(), err) {
		defer e.showSaveResult()
	}
	switch key {
	case "folder", "folder-open", "closemod", "unpack", "unpack-replace":
		if _, fresh := NewModGame(value); err == nil && fresh {
			e.closeMaps() // the maps left are of the other game
		} else if err == nil {
			e.keepOneHome(was)
		}
	}
	if err == nil && missionKey != "" {
		e.graphMission = 0
		page, _ := e.modGraph()
		for _, node := range page.Nodes {
			if node.Kind == GraphMission && node.MissionKey == missionKey {
				e.graphMission = node.Number
				break
			}
		}
	}
	if err == nil && scope == GraphAddScope && (key == GraphAddOK || key == GraphAddCancel) {
		e.graphAdd = false
	}
	if err == nil && key == "AutoGetMission" {
		e.graphLink = false
	}
	if err != nil {
		var leave *WorkspaceLeave
		if errors.As(err, &leave) {
			e.askLeave(leaveStep{open: true, source: leave.Folder, workspace: true})
			return nil
		}
		var other *OtherGameMap
		if errors.As(err, &other) {
			return e.Open(other.File)
		}
		var crop *PictureCrop
		if errors.As(err, &crop) {
			e.askCrop(crop, key, value)
			return nil
		}
		var ask *WorkspaceConfirmation
		if errors.As(err, &ask) {
			e.askModQuestion(ask, "")
			if key == "folder" || key == "folder-open" || key == "unpack" {
				e.dropObject()
				e.loadObject()
			}
			e.obj.focus = len(e.obj.fields)
			return nil
		}
		// The refusal of one field stands in the window's notes, not in a
		// message that covers the window.
		e.obj.note = err.Error()
		e.modRefusal = e.obj.note
		if errors.As(err, new(*RecoveredSave)) {
			e.keptError(err) // a failed save stays until it is closed
		}
		return err
	}
	e.modConfirm = ""
	e.modStatus = ""
	e.modRefusal = ""
	e.message = ""
	e.backToModWindow()
	e.dropObject()
	e.loadObject()
	e.obj.detail = detail
	e.obj.focus = 0
	if button >= 0 {
		e.obj.focus = len(e.obj.fields) + min(button, e.modButtonCount()-1)
	} else {
		for i, f := range e.obj.fields {
			if f.Key == fieldKey && !f.ReadOnly {
				e.obj.focus = i
				break
			}
		}
	}
	switch key {
	case "folder", "folder-open", "newmod", "closemod", "unpack", "unpack-replace", "moveold", "remove":
		// A command that changes the mods folder: the Mods block reads it again.
		e.catalogMods.held = false
	}
	if key == "folder" || key == "folder-open" || key == "newmod" || key == "closemod" || key == "unpack" || key == "unpack-replace" {
		e.graphMission, e.graphLink, e.graphPicked, e.graphAdd = 0, false, false, false
		e.openModPage()
	}
	e.chooseNewThing(before)
	e.objectSpec()
	return nil
}

// modGroups is the things of a list page in order: its fields' groups.
func modGroups(fields []InspectionField) []string {
	var groups []string
	for _, f := range fields {
		if f.Group != "" && !slices.Contains(groups, f.Group) {
			groups = append(groups, f.Group)
		}
	}
	return groups
}

// chooseNewThing makes the thing an action just added the chosen one, shows
// it in the list and focuses its first field to type in. before is the
// page's things before the action.
func (e *MapEditor) chooseNewThing(before []string) {
	if e.pageRules().emptyWord == "" {
		return
	}
	after := modGroups(e.obj.fields)
	if len(after) <= len(before) {
		return
	}
	at := len(after) - 1
	for i := range before {
		if before[i] != after[i] {
			at = i
			break
		}
	}
	if e.modChosen == nil {
		e.modChosen = map[int]int{}
	}
	e.modChosen[e.modPage], e.modReveal = at, true
	for i, f := range e.obj.fields {
		if f.Group == after[at] && !f.Action && !f.ReadOnly {
			e.obj.focus = i
			return
		}
	}
}

// askModQuestion makes the confirmation the host asks W's question; mission
// names the mission row the question of a mission tool is about.
func (e *MapEditor) askModQuestion(ask *WorkspaceConfirmation, mission string) {
	e.modConfirmRows, e.modConfirmScope = nil, ""
	e.modConfirm = ask.Action
	e.modConfirmLabel = ask.Confirm
	e.modStatus = ask.Message
	e.modConfirmMission = mission
}

// modSaveState is the one line W's notes hold: a pending confirmation's
// question while its buttons stand, else the save state the host reports,
// else "not saved yet" while the host holds unsaved changes.
func (e *MapEditor) modSaveState() string {
	if e.modConfirm != "" {
		return e.modStatus
	}
	if status, ok := Seam[interface{ SaveNote() string }](e.modEdits()); ok {
		if note := status.SaveNote(); note != "" {
			return note
		}
	}
	if host, ok := e.modEdits().(interface{ Dirty() bool }); ok && host.Dirty() {
		return e.plainWord("editor.mod.unsaved")
	}
	return ""
}

func (e *MapEditor) dismissModQuestion() {
	if e.modConfirm == ModAssetReplaceKey {
		_, _ = e.setMapField(mapField{Scope: "package", Key: e.modConfirm})
	}
	e.modConfirm, e.modStatus = "", ""
	e.modConfirmRows, e.modConfirmScope, e.modConfirmMission = nil, "", ""
}

func (e *MapEditor) modButton(n int) error {
	if e.modConfirm != "" {
		if n == 0 {
			return e.modAction(e.modConfirm, "confirmed")
		} else {
			e.dismissModQuestion()
			e.obj.focus = 0
		}
		return nil
	}
	buttons := e.activeModButtons()
	if n < 0 || n >= len(buttons) {
		return nil
	}
	key := buttons[n].action
	if key == "moveold" && e.modDirty() {
		return nil
	}
	if ask := modPathRows[key]; ask != nil {
		// A typed field edit is applied first, as the other buttons do, so the
		// route asks about unsaved changes with it; a field that asks a path
		// holds a path, not a mod edit, and stays as typed.
		if f, ok := e.modFocusField(); ok && modPathRows[f.Key] == nil {
			if err := e.applyModField(); err != nil {
				return err
			}
		}
		e.askPathQuestion(ask(e))
		return nil
	}
	switch key {
	case "close":
		if err := e.applyModField(); err != nil {
			return err
		}
		e.closeObject()
		return nil
	default:
		if err := e.applyModField(); err != nil {
			return err
		}
		return e.modAction(key, "")
	}
}

// modPathRows are the path questions of W's rows by the field, button or row
// button key; the Publish folder field itself asks none: its row's Choose
// button does. They are set at init: a question leads back to a row's press.
var modPathRows map[string]func(*MapEditor) pathQuestion

func init() {
	modPathRows = map[string]func(*MapEditor) pathQuestion{
		"folder":                 func(e *MapEditor) pathQuestion { return e.modOpenQuestion("folder") },
		"open":                   func(e *MapEditor) pathQuestion { return e.modOpenQuestion("folder") },
		"addmaps":                (*MapEditor).mapsFolderQuestion,
		"folder" + modChoose:     func(e *MapEditor) pathQuestion { return e.modFolderQuestion("folder") },
		"output" + modChoose:     func(e *MapEditor) pathQuestion { return e.modFolderQuestion("output") },
		"start.path" + modChoose: func(e *MapEditor) pathQuestion { return e.modFolderQuestion("start.path") },
		// The second-game folder's Choose button asks the system folder window;
		// a host without one types the field.
		"second-game" + modChoose: func(e *MapEditor) pathQuestion { return e.modFolderQuestion("second-game") },
	}
}

// modChoose ends the key of a folder row's Choose button.
const modChoose = ".pick"

// modChosenOnly reports W's field i chosen, not typed: its row carries a
// Choose that asks the system folder window, and the host has that window.
// A host without one types the field.
func (e *MapEditor) modChosenOnly(i int) bool {
	if e.windowRules().action == nil || !e.hasPathDialog() || i < 0 || i >= len(e.obj.fields) {
		return false
	}
	key := e.obj.fields[i].Key
	return slices.ContainsFunc(e.obj.fields, func(f InspectionField) bool { return f.Action && f.Of == key && f.Key == key+modChoose })
}

// modFolderQuestion asks the system folder window for W's folder field:
// from the folder it holds, else the maps folder; the field's route takes
// the answer, and a system without the window asks the typed prompt.
func (e *MapEditor) modFolderQuestion(field string) pathQuestion {
	title, start := "", ""
	for _, f := range e.obj.fields {
		if f.Key == field {
			title = f.Label
			if folder := strings.TrimSpace(f.TextValue); filepath.IsAbs(folder) {
				start = filepath.Clean(folder)
			}
		}
	}
	return pathQuestion{
		Question: pathdialog.Question{Kind: pathdialog.ChooseFolder, Title: title},
		start: func() string {
			if start != "" {
				return start
			}
			return e.mapsStart()
		},
		chosen:   func(path string) { _ = e.modAction(field, path) },
		fallback: func(err error) { e.modOpenTyped(field, err) },
	}
}

// modOpenQuestion asks for a mod.toml or mod-<id>.res, from the folder of an
// absolute path in field, else the maps folder; field's route takes the answer.
func (e *MapEditor) modOpenQuestion(field string) pathQuestion {
	return pathQuestion{
		Question: pathdialog.Question{
			Kind:    pathdialog.OpenFile,
			Title:   e.plainWord("editor.mod.openmod"),
			Filters: []pathdialog.Filter{{Name: e.plainWord("editor.mod.openfilter"), Extensions: []string{"toml", "res"}}},
		},
		start: func() string {
			start := e.mapsStart()
			var fields []InspectionField
			if host, ok := Seam[InspectionWorkspace](e.modEdits()); ok {
				fields = host.WorkspaceFields("package")
			}
			for _, f := range fields {
				if folder := strings.TrimSpace(fieldInput(f)); f.Key == field && filepath.IsAbs(folder) {
					start = filepath.Dir(filepath.Clean(folder))
				}
			}
			return start
		},
		chosen:   func(path string) { _ = e.modAction(field, path) },
		fallback: func(err error) { e.modOpenTyped(field, err) },
	}
}

// modFocusField is W's field that holds the focus; false on a button.
func (e *MapEditor) modFocusField() (InspectionField, bool) {
	if o := &e.obj; o.focus >= 0 && o.focus < len(o.fields) {
		return o.fields[o.focus], true
	}
	return InspectionField{}, false
}

// modPathShown is the path question of W's focused field as shown, which a
// press or Enter asks; nil for a typed path or a field that asks none.
func (e *MapEditor) modPathShown() func(*MapEditor) pathQuestion {
	o := &e.obj
	if e.windowRules().action == nil || e.prompt.open() || o.focus < 0 || o.focus >= len(o.fields) || o.focus >= len(o.buf) {
		return nil
	}
	if f := o.fields[o.focus]; !f.ReadOnly && o.buf[o.focus] == fieldInput(f) {
		if ask := modPathRows[f.Key]; ask != nil || len(f.Pick) == 0 {
			return ask
		}
		return func(e *MapEditor) pathQuestion { return e.modPickQuestion(f) }
	}
	return nil
}

// modPickQuestion asks for a host file of one of f's Pick extensions, from
// the maps folder; f's route takes the answer, else the path typed there.
func (e *MapEditor) modPickQuestion(f InspectionField) pathQuestion {
	return pathQuestion{
		Question: pathdialog.Question{
			Kind:    pathdialog.OpenFile,
			Title:   f.Label,
			Filters: []pathdialog.Filter{{Name: "*." + strings.Join(f.Pick, ", *."), Extensions: f.Pick}},
		},
		start:    e.mapsStart,
		chosen:   func(path string) { _ = e.modAction(f.Key, path) },
		fallback: func(err error) { e.modOpenTyped(f.Key, err) },
	}
}

// modOpenTyped is the typed path prompt for W's field where the system has
// no file window: the field's value typed there, the instruction inside the
// prompt; err is why the host showed no window, nil when it has none.
func (e *MapEditor) modOpenTyped(field string, err error) {
	e.FocusModField(field)
	note := e.plainWord("editor.mod.nodialog")
	if err != nil && !errors.Is(err, pathdialog.ErrUnavailable) {
		note = fmt.Sprintf(e.plainWord("editor.mod.typepath"), err)
	}
	e.openPrompt(editorPrompt{kind: promptMapsFolder, scope: field})
	e.message = note
}

func (e *MapEditor) modKey(key string) (bool, error) {
	o := &e.obj
	if e.modConfirm != "" {
		switch key {
		case "package", modeKey:
			return true, e.keyMode(key)
		case "tab", "backtab":
			o.focus = len(o.fields) + (o.focus-len(o.fields)+1)%2
		case "enter":
			return true, e.modButton(max(0, min(1, o.focus-len(o.fields))))
		case "escape":
			return true, e.modButton(1)
		}
		return true, nil
	}
	if e.pageRules().graph && e.graphKey(key) {
		return true, nil
	}
	if e.scrollWorldMapCard(worldMapList.KeyStep(key == "up", key == "down")) {
		return true, nil
	}
	if r := e.pageRules(); !r.missions && !r.about && modPageScope(e.modPage) == "" && !e.graphEditing() && (key == "tab" || key == "backtab") {
		n, step := e.modButtonCount(), 1
		if key == "backtab" {
			step = n - 1
		}
		o.focus = len(o.fields) + (max(0, o.focus-len(o.fields))+step)%n
		return true, nil
	}
	switch key {
	case "nextmap", "prevmap":
		return true, e.keyMapStep(key)
	case "close":
		if e.doc == nil {
			// The question counts what is typed; a refused value is no work.
			_ = e.applyModField()
			e.closeObject()
		} else if err := e.showMapMode(); err != nil {
			return true, err
		}
		return true, e.keyClose(key)
	case "package", modeKey:
		return true, e.keyMode(key)
	case "savemod":
		return true, e.keySaveMod(key)
	case "saveas":
		if n := e.modButtonIndex("save"); n >= 0 {
			return true, e.modButton(n)
		}
		return true, nil
	case "testplay":
		// The map whose settings show is the one played.
		show := e.showMapMode
		if e.shownMapOpens() {
			show = e.openShownMap
		}
		if err := show(); err != nil || e.modMode() {
			return true, err
		}
		return true, e.keyTestPlay(key)
	case "undo", "redo":
		if e.modRefusal = ""; e.historyOnMap(key == "redo") {
			return true, e.keyHistory(key)
		}
		err := e.keyHistory(key)
		e.selectWindow(&modWindowRow)
		e.objectHidden = false
		e.obj.doc = nil
		e.loadObject()
		e.objectSpec()
		return true, err
	case "tab":
		if err := e.applyModField(); err != nil {
			return true, err
		}
		e.objectSpec()
		if o.focus >= len(o.fields) {
			o.focus++
			if o.focus >= len(o.fields)+e.modButtonCount() {
				o.focus = e.nextObjectField(-1)
			}
		} else {
			next := e.nextObjectField(o.focus)
			if next <= o.focus {
				o.focus = len(o.fields)
			} else {
				e.focusObjectField(next)
			}
		}
		return true, nil
	case "backtab":
		if err := e.applyModField(); err != nil {
			return true, err
		}
		e.objectSpec()
		var visible []int
		for i := range o.fields {
			if e.fieldRow(i) >= 0 {
				visible = append(visible, i)
			}
		}
		for i := 0; i < e.modButtonCount(); i++ {
			visible = append(visible, len(o.fields)+i)
		}
		at := 0
		for i, n := range visible {
			if n == o.focus {
				at = i
				break
			}
		}
		o.focus = visible[(at+len(visible)-1)%len(visible)]
		if o.focus < len(o.fields) {
			e.focusObjectField(o.focus)
		}
		return true, nil
	case "enter":
		if o.focus >= len(o.fields) {
			return true, e.modButton(o.focus - len(o.fields))
		}
		if o.focus < 0 && !e.treeTyping() && e.shownMapOpens() {
			return true, e.openShownMap()
		}
		if e.dropdownOpen() && o.choice != nil {
			e.chooseObjectChoice(o.choice.Selection())
			return true, nil
		}
		if o.focus >= 0 && o.focus < len(o.fields) && e.multilineField(o.focus) {
			e.TextInput("\n")
			return true, nil
		}
		// A button with Pick asks for its file below, as a file field does.
		if o.focus >= 0 && o.focus < len(o.fields) && o.fields[o.focus].Action && len(o.fields[o.focus].Pick) == 0 {
			if o.fields[o.focus].Off != "" {
				return true, nil
			}
			return true, e.modAction(o.fields[o.focus].Key, "")
		}
		if ask := e.modPathShown(); ask != nil {
			e.askPathQuestion(ask(e))
			return true, nil
		}
		if f, ok := e.modFocusField(); ok && modPathRows[f.Key] != nil {
			return true, e.modAction(f.Key, o.buf[o.focus])
		}
		if o.focus >= 0 && o.focus < len(o.fields) && len(o.fields[o.focus].Choices) > 0 && o.buf[o.focus] == fieldInput(o.fields[o.focus]) {
			e.objectRowPress(popupRowControl, e.fieldRow(o.focus))
			return true, nil
		}
		return true, e.applyModField()
	case "escape":
		if e.treeTyping() {
			e.tree.search, e.tree.typing = "", false
			return true, nil
		}
		if e.dropdownOpen() {
			o.open = -1
			return true, nil
		}
		if e.worldMapPlaying() {
			return true, e.modAction(WorldMapPlayKey, WorldMapPlayStop)
		}
		if o.focus >= 0 && o.focus < len(o.fields) && o.buf[o.focus] != fieldInput(o.fields[o.focus]) {
			o.buf[o.focus] = fieldInput(o.fields[o.focus])
			return true, nil
		}
		return true, e.showMapMode()
	case "cardup", "carddown":
		action := "up"
		if key == "carddown" {
			action = "down"
		}
		if o.focus >= 0 && o.focus < len(o.fields) {
			f := o.fields[o.focus]
			if ModMissionRowTable(f.Key) != "" {
				parts := strings.Split(f.Key, ".")
				if len(parts) >= 3 && parts[2] != "add" {
					action = parts[0] + "." + parts[1] + "." + action
				}
			}
		}
		return true, e.modAction(action, "")
	}
	// A button of the window holds the keyboard; so does the window with no
	// map under it, but for the keys the Mod mode hears. With no field or
	// button focused the key is the map's.
	if o.focus >= len(o.fields) || o.focus < 0 && e.doc == nil {
		return !modModeKeys[key], nil
	}
	return false, nil
}

// modYieldKeys gives the keyboard to the map at a press on it: the mod
// window's focus and open drop-down are put down. A value typed and not yet
// entered keeps the focus, so nothing typed is lost or read as a map key.
func (e *MapEditor) modYieldKeys() {
	o := &e.obj
	if e.windowRules().key == nil || e.prompt.open() || e.modConfirm != "" || o.doc != e.doc || o.record != e.windowRules().record {
		return
	}
	if o.focus >= 0 && o.focus < len(o.fields) && o.focus < len(o.buf) && o.buf[o.focus] != fieldInput(o.fields[o.focus]) {
		return
	}
	o.focus, o.open = -1, -1
}

func (e *MapEditor) keyModBacktab(string) error { return nil }

func (e *MapEditor) modNativeKeys(in editorNativeInput) (bool, error) {
	if e.windowRules().key == nil || e.prompt.open() {
		return false, nil
	}
	if in.justPressed(ebiten.KeyTab) {
		key := "tab"
		if in.pressed(ebiten.KeyShift) {
			key = "backtab"
		}
		return true, e.Key(key)
	}
	if in.pressed(ebiten.KeyAlt) {
		if in.justPressed(ebiten.KeyArrowUp) {
			return true, e.Key("cardup")
		}
		if in.justPressed(ebiten.KeyArrowDown) {
			return true, e.Key("carddown")
		}
	}
	if !in.pressed(ebiten.KeyControl) {
		return false, nil
	}
	if in.justPressed(ebiten.KeyS) {
		return true, e.Key(editorSaveKey(in))
	}
	// Ctrl+O opens another mod through the file dialog.
	if in.justPressed(ebiten.KeyO) {
		if e.pathDialog.pending == nil && e.modConfirm == "" {
			if f, ok := e.modFocusField(); ok && modPathRows[f.Key] == nil {
				if err := e.applyModField(); err != nil {
					return true, err
				}
			}
			e.askPathQuestion(e.modOpenQuestion("folder"))
			return true, nil
		}
		return true, nil
	}
	pending := false
	o := &e.obj
	if o.focus >= 0 && o.focus < len(o.fields) {
		pending = o.buf[o.focus] != fieldInput(o.fields[o.focus])
	}
	if !pending {
		if in.justPressed(ebiten.KeyZ) {
			key := "undo"
			if in.pressed(ebiten.KeyShift) {
				key = "redo"
			}
			return true, e.Key(key)
		}
		if in.justPressed(ebiten.KeyY) {
			return true, e.Key("redo")
		}
	}
	return false, nil
}

func (e *MapEditor) modSpec() (popupSpec, []int, bool) {
	e.loadObject()
	o := &e.obj
	o.rowActs, o.modKeys, o.listRows = map[int][]string{}, map[int][]string{}, map[int]ModField{}
	s := popupSpec{Title: e.word("editor.mod.window"), At: e.keptCorner(popObject), Bounds: e.popupBounds(), Columns: 2, NoteInk: editorPaper, LabelWidth: 80}
	var links []int
	if s.Tabs, s.ActiveTab = e.modTabs(); len(s.Tabs) > 0 {
		s.TabSwitch = true
	}
	size := e.modWindowSize()
	s.Width = e.popupWide(popObject, min(modWindowFallback, e.window.X-16))
	docked := e.modMode()
	if docked {
		dockSpec(&s, e.mapArea(), 0)
		s.Width, s.NoClose = size.X, true
	} else if size.X == modWindowWidth && size.Y == modWindowHeight {
		// A room that holds the whole window gives every page this one size;
		// a smaller room fits each page to what it holds.
		e.presetSize(popObject, &s, size)
	}
	status := e.currentModStatus()
	w := e.modWindowRules()
	page := e.pageRules()
	if page.graph {
		graph, _ := e.modGraph()
		e.modGraphRows(&s, &links, graph)
	} else {
		e.modMapColumns(size.X)
		e.objectFieldRows(&s, &links)
		for _, f := range o.fields {
			if f.Grid {
				s.Grid = e.modGrid(f, s.Width)
				s.GridInColumn = f.GridInColumn
			}
			if f.Book != nil {
				s.Canvas, s.Drops = e.modBook(f.Book, s.Width)
			}
			if f.WorldMap != nil {
				// The first pass shows the map as wide as the popup; the last
				// fits it to the view the layout leaves it.
				wide := s.Width - 2*popupPad
				s.Canvas, s.Drops = e.modWorldMap(f.WorldMap, e.modWorldMapRoom(wide, worldMapSize), false)
			}
		}
	}
	if report := o.scripts; report != nil && report.picture != nil {
		pic := *report.picture
		size := pic.Bounds().Size()
		pic.Rect = pic.Rect.Add(image.Pt(max(1, (s.Width-2*popupPad-size.X)/2), 1).Sub(pic.Rect.Min))
		s.Canvas = &popupCanvas{Above: true, Picture: &pic, Sheet: image.Pt(s.Width-2*popupPad, size.Y+2), Height: size.Y + 2}
		for i := range s.Rows {
			if s.Rows[i].Kind == popupMultiline {
				s.Rows[i].Lines = 5
			}
		}
	}
	if s.Canvas != nil && s.Canvas.Beside {
		// The map stands at full size in the first column, the page's rows in
		// the second.
		for k := range s.Rows {
			s.Rows[k].Column = 1
		}
		s.Columns = 2
	}
	// A page whose rows all stand in the first column is one column wide,
	// its label column as wide as its labels need (Fit).
	if !page.graph && !slices.ContainsFunc(s.Rows, func(r popupRow) bool { return r.Column > 0 }) {
		s.Columns, s.Fit = 1, true
	}
	if !page.graph {
		spaceRows(s.Rows)
	} else {
		spaceStackedButtons(s.Rows)
	}
	s.Buttons = nil
	for _, b := range w.buttons(e) {
		s.Buttons = append(s.Buttons, e.word(b.word))
	}
	s.Disabled = nil
	if n := e.modButtonIndex("moveold"); n >= 0 && e.modConfirm == "" && e.modDirty() {
		// The move changes the mod's folder and carries no unsaved edit: the
		// note above the buttons says the edits are not saved.
		s.Disabled = make([]bool, len(s.Buttons))
		s.Disabled[n] = true
	}
	if e.modConfirm != "" {
		s.Buttons = []string{e.word("editor.mod.confirm"), e.word("editor.button.cancel")}
		if e.modConfirmLabel != "" {
			s.Buttons[0] = e.modConfirmLabel
		}
	}
	if n := o.focus - len(o.fields); n >= 0 && n < len(s.Buttons) {
		s.ButtonFocus = &n
	}
	// The title's (?) says what the page changes in the game, then its keys;
	// the notes hold only what the modder must see now.
	keys := e.plainWord("editor.mod.keys")
	if page.graph {
		keys = e.plainWord("editor.graph.keys")
	}
	helpWord := page.helpWord
	if !status.Open {
		helpWord = "editor.mod.start.help"
	}
	s.TitleHelp = (e.plainWord(helpWord) + "\n" + keys)
	e.modStatusLinks = map[int]int{}
	// The page's own notes block (the page's note fields) stands first in
	// s.Notes; the window's notes block follows it.
	var foot popupSpec
	foot.Width = s.Width
	width := s.Width - 2*popupPad
	if o.scripts != nil {
		e.scriptNotes(&foot, width, status.ID)
	}
	if e.modRefusal != "" {
		e.addNote(&foot, NoteWarning, "", e.modRefusal, width)
	}
	if note := e.modSaveState(); note != "" {
		e.addNote(&foot, NoteInfo, "", note, width)
	}
	// A map's page holds what is about the map and what keeps the mod from
	// loading; the rest is one line that leads to the mod's own page.
	rest := 0
	if status.Open {
		for _, issue := range status.Issues {
			e.addNote(&foot, NoteWarning, "", issue, width)
		}
		if e.modConfirm == "" {
			// A warning that repeats is shown once, with its count.
			counts := map[ModStatusLine]int{}
			for _, warn := range status.Warnings {
				counts[warn]++
			}
			seen := map[ModStatusLine]bool{}
			for _, warn := range status.Warnings {
				if seen[warn] {
					continue
				}
				seen[warn] = true
				if page.missions && !warn.Here {
					rest++
					continue
				}
				text := warn.Text
				if n := counts[warn]; n > 1 {
					text += fmt.Sprintf(" x%d", n)
				}
				first := len(foot.Notes)
				e.addNote(&foot, NoteWarning, "", text, width)
				if page, ok := modPageNamed(warn.Page); ok {
					for at := first; at < len(foot.Notes); at++ {
						e.modStatusLinks[at] = page
					}
				}
			}
		}
	}
	if page.graph || page.about {
		for _, line := range status.Missions {
			if line.Level == "route" {
				e.addNote(&foot, NoteInfo, "", line.Text, width)
			}
		}
	}
	entries := 0
	for _, m := range foot.NoteMeta {
		if !m.Cont {
			entries++
		}
	}
	notes := w.notes
	*notes.last = 0
	lines := notes.lines
	if page.about {
		lines = max(lines, size.Y/(fontHeight(e.bodyFont(), 15)+popupRowExtra)/4)
	}
	if len(foot.Notes) > lines {
		// Reserve the last line for the range of visible records.
		total, room := len(foot.Notes), lines-1
		var starts []int
		for i, m := range foot.NoteMeta {
			if !m.Cont {
				starts = append(starts, i)
			}
		}
		starts = append(starts, total)
		last := len(starts) - 2
		*notes.last = last
		for *notes.last > 0 && total-starts[*notes.last-1] <= room {
			*notes.last--
		}
		*notes.top = max(0, min(*notes.top, *notes.last))
		from, to := starts[*notes.top], starts[*notes.top+1]
		shown := *notes.top + 1
		for shown <= last && starts[shown+1]-from <= room {
			to = starts[shown+1]
			shown++
		}
		links := map[int]int{}
		for at, page := range e.modStatusLinks {
			if at >= from && at < to {
				links[at-from] = page
			}
		}
		e.modStatusLinks = links
		foot.Notes = append(slices.Clone(foot.Notes[from:to]),
			fmt.Sprintf(e.word("editor.mod.notes.more"), *notes.top+1, shown, entries))
		foot.NoteMeta = append(slices.Clone(foot.NoteMeta[from:to]), noteMeta{Kind: NoteInfo, Tag: e.noteTag(NoteInfo)})
	}
	head := e.plainWord("editor.notes.head")
	if page.missions && status.Open {
		head = e.plainWord("editor.notes.map")
	}
	if rest > 0 {
		at := len(foot.Notes)
		e.addNote(&foot, NoteInfo, "", fmt.Sprintf(e.plainWord("editor.notes.rest"), rest), width)
		for ; at < len(foot.Notes); at++ {
			e.modStatusLinks[at] = modPageAbout
		}
	}
	if len(foot.Notes) > 0 {
		foot.NoteMeta[0].Head = fmt.Sprintf(head, entries)
	}
	// The page's block comes first, the window's after it; a link's line is
	// counted from the top of the notes.
	for len(s.NoteMeta) < len(s.Notes) {
		s.NoteMeta = append(s.NoteMeta, noteMeta{})
	}
	if off := len(s.Notes); off > 0 {
		links := map[int]int{}
		for at, page := range e.modStatusLinks {
			links[at+off] = page
		}
		e.modStatusLinks = links
	}
	s.Notes, s.NoteMeta = append(s.Notes, foot.Notes...), append(s.NoteMeta, foot.NoteMeta...)
	pitch := fontHeight(e.bodyFont(), 15) + popupRowExtra
	s.MaxRows = max(3, (size.Y-fontHeight(e.font, 15)-uiNotes{Lines: s.Notes, Meta: s.NoteMeta}.height(pitch)-60)/pitch)
	// The layout pass takes rows away until a wrapped button row fits the
	// editor window, measured from the bounds' top wherever the window stands.
	listed := s.ColumnBar
	want, count := e.objectTop, popupBarCount(specWindow(s))
	s.Top = max(0, min(want, count-s.MaxRows))
	if listed {
		s.ColumnTops = []int{s.Top, 0}
	}
	s.MaxRows = e.rowsFit(s)
	if listed {
		if e.modReveal && e.modListLine >= 0 {
			// A new or chosen row shows: scroll the list to it.
			if fixed := s.ColumnFixed[0]; e.modListLine >= fixed {
				if e.modListLine-want < fixed {
					want = e.modListLine - fixed
				} else if e.modListLine-want >= s.MaxRows {
					want = e.modListLine - s.MaxRows + 1
				}
			}
		}
		e.modReveal = false
		key := [2]int{e.modPage, e.modChosen[e.modPage]}
		if key != e.modFieldsKey {
			e.modFieldsKey, e.modFieldsTop = key, 0
		}
		e.modFieldsTop = max(0, min(e.modFieldsTop, fieldsLines(s)-s.MaxRows))
	}
	e.objectTop = max(0, min(want, count-s.MaxRows))
	s.Top = e.objectTop
	if listed {
		s.ColumnTops = []int{e.objectTop, e.modFieldsTop}
	}
	// The graph page's fields stand in the right column and scroll apart
	// from the graph in the first: their last row is reached by the wheel
	// over them and by the column's bar.
	if page.graph {
		e.modFieldsTop = max(0, min(e.modFieldsTop, fieldsLines(s)-s.MaxRows))
		s.ColumnTops = []int{e.modFieldsTop, e.modFieldsTop}
	}
	if f, ok := e.modWorldMapField(); ok && s.Canvas != nil && s.Canvas.Beside {
		// The map is as wide as the view the layout gives the canvas, its
		// whole height on the sheet; the view's own bar and the wheel scroll
		// what the page has no height for.
		l := layoutPopup(s, e.font, e.bodyFont())
		orig := worldMapSize
		if f.WorldMap.Picture != nil {
			orig = f.WorldMap.Picture.Bounds().Size()
		}
		room := e.modWorldMapFit(s, f, l.Canvas.Dx(), orig)
		if room.X > 0 && room.Y > 0 {
			s.Canvas, s.Drops = e.modWorldMap(f.WorldMap, room, true)
		}
	}
	s.Acts = e.modActs()
	if !docked {
		e.keepInRoom(popObject, &s)
	}
	return s, links, true
}

// modGrid is the grid field f of a page as the one grid of picture cells:
// each choice in order, named by its tip, its Variations its hover
// pictures, its rows fitted and scrolled as every grid popup's are.
func (e *MapEditor) modGrid(f InspectionField, width int) *popupGrid {
	g := &popupGrid{Side: gridCellSide, Top: e.modGridTop, LeastRows: 1}
	if len(f.Captions) > 0 {
		g.CaptionH = fontHeight(e.bodyFont(), 15)
	}
	indices := map[int64]int{}
	for n, c := range f.Choices {
		indices[c.Value] = n
		cell := popupGridCell{Icon: f.Icons[c.Value], Tip: c.Label, TipPictures: f.Variations[c.Value], Pressed: c.Value == f.Value,
			Ticked: slices.Contains(f.Ticked, c.Value), Inert: slices.Contains(f.Shut, c.Value), Caption: f.Captions[c.Value]}
		if (f.Small || len(f.ColHeads) > 0) && cell.Icon == nil {
			cell.Label = f.Marks[c.Value]
		}
		g.Cells = append(g.Cells, cell)
	}
	if len(f.ColHeads) > 0 {
		// A matrix: its columns are the heads, each as wide as its widest
		// word, its rows headed in a column as wide as the widest row head.
		g.Cols, g.ColHeads, g.RowHeads, g.HeadFlat = len(f.ColHeads), f.ColHeads, f.RowHeads, true
		if body := e.bodyFont(); body != nil {
			line := fontHeight(body, 15) + popupRowExtra
			g.HeadW, g.HeadH = 8, line
			for _, h := range f.RowHeads {
				g.HeadW = max(g.HeadW, body.Advance(h)+8)
			}
			for _, h := range f.ColHeads {
				for _, word := range lineWords(h) {
					g.Side = min(max(g.Side, body.Advance(word)+8), 2*gridCellSide)
				}
				if len(headLines(body, h, g.side()-4)) > 1 {
					g.HeadH = 2 * line
				}
			}
		}
		return g
	}
	if body := e.bodyFont(); body != nil && g.CaptionH > 0 {
		// A caption stands whole under its picture: the cell widens to the
		// longest word of any, up to a cap, and a longer caption wraps.
		for _, c := range g.Cells {
			for _, word := range lineWords(c.Caption) {
				g.Side = min(max(g.Side, body.Advance(word)+8), 2*gridCellSide)
			}
		}
		g.CaptionH = 2 * fontHeight(body, 15)
	}
	for _, group := range f.Groups {
		row := popupGridGroup{Block: group.Block, Head: group.Head}
		for _, v := range group.Values {
			if n, ok := indices[v]; ok {
				row.Cells = append(row.Cells, n)
			}
		}
		if len(row.Cells) > 0 {
			g.Groups = append(g.Groups, row)
		}
	}
	return g
}

// ModMapButton is one button of a map's entry: caption, host key and value,
// the tip that says what it does, and, for a button that asks first, the
// field whose choices it offers: the chosen value goes before Value and a
// bar, as "N|Value".
type ModMapButton struct {
	Caption, Key, Value, Tip string
	Pick                     *InspectionField
}

// ModMapAction is a map of the open mod that a mission can be made of.
type ModMapAction struct {
	Label   string
	Buttons []ModMapButton
}

// InspectionModMapActions is a host that lists those maps; false when no mod
// project is open.
type InspectionModMapActions interface {
	ModMapActions() ([]ModMapAction, bool)
}

// modListRows lays a page of things: left, the page's adders (its fields of
// no group) and the list of its things, one row each, none where the
// page's grid lists them; right, the chosen thing's name line with its
// actions as buttons, then its fields.
func (e *MapEditor) modListRows(s *popupSpec, links *[]int, fieldRows func(int, string, bool) int) {
	o := &e.obj
	s.Columns = 2
	if width := e.pageRules().firstColumn; width > 0 {
		// A few towns need a narrow list; the talks table takes the rest.
		s.FirstColumn = width
	}
	column := func(at, c int) {
		for k := at; k < len(s.Rows); k++ {
			s.Rows[k].Column = c
		}
	}
	groups := modGroups(o.fields)
	grid, held := false, false
	for i, f := range o.fields {
		grid = grid || f.Grid
		// A grid whose cells carry captions draws the mod's own things, so
		// the page is not empty even when no thing's fields are chosen.
		held = held || (f.Grid && len(f.Captions) > 0)
		if f.Group == "" && f.Detail == "" {
			at := len(s.Rows)
			fieldRows(i, "", false)
			column(at, 0)
		}
	}
	if e.modChosen == nil {
		e.modChosen = map[int]int{}
	}
	chosen := max(0, min(e.modChosen[e.modPage], len(groups)-1))
	e.modListRow = map[int]int{}
	e.modListLine = -1
	if !grid && len(groups) > 0 {
		// The adders and the heading stay while the list under them scrolls.
		s.ColumnFixed, s.ColumnBar = []int{len(s.Rows) + 1, 1}, true
		s.Rows, *links = append(s.Rows, popupRow{Kind: popupHeading, Label: e.word(modPageWords[e.modPage].tabWord)}), append(*links, 0)
		for k, g := range groups {
			if k == chosen {
				e.modListLine = len(s.Rows)
			}
			e.modListRow[len(s.Rows)] = k
			label := g
			s.Rows, *links = append(s.Rows, popupRow{Kind: popupText, Label: label, Tip: label, Focus: k == chosen, List: true}), append(*links, 0)
		}
	}
	if len(groups) == 0 {
		at := len(s.Rows)
		if word := e.pageRules().emptyWord; word != "" && !held {
			for _, part := range e.modLines(e.plainWord(word), s.Width/2-40) {
				s.Rows, *links = append(s.Rows, popupRow{Kind: popupText, Label: part}), append(*links, 0)
			}
		}
		column(at, 1)
		return
	}
	g := groups[chosen]
	// The view is the chosen detail while a field of the thing shows in it,
	// else the thing's own.
	view := o.detail
	if !slices.ContainsFunc(o.fields, func(f InspectionField) bool { return f.Group == g && f.Detail == view }) {
		view = ""
	}
	head := popupRow{Kind: popupText, Label: g, Tip: g, Column: 1}
	var keys []string
	for _, f := range o.fields {
		if f.Group == g && f.Detail == view && f.Action && f.Of == "" && !f.Inline {
			head.Buttons, keys = append(head.Buttons, f.Label), append(keys, f.Key)
		}
	}
	o.rowActs[len(s.Rows)], o.modKeys[len(s.Rows)] = make([]string, len(keys)), keys
	s.Rows, *links = append(s.Rows, head), append(*links, 0)
	for i, f := range o.fields {
		if f.Group == g && f.Detail == view && (!f.Action || f.Inline && f.Of == "") {
			at := len(s.Rows)
			fieldRows(i, "", false)
			column(at, 1)
		}
	}
}

// ModChainKey is the read-only field of the chosen mission's campaign chain:
// its text, the line that heads Move up and Move down, and a Value of 1 while
// the mission can move up and down the mod's file.
const ModChainKey = "chain"

// modChainRow is the line of the chain field f with Move up and Move down on
// it; none while the mission cannot move.
func (e *MapEditor) modChainRow(s *popupSpec, links *[]int, f InspectionField) {
	if f.Value != 1 {
		return
	}
	line := ""
	if len(f.Lines) > 0 {
		line = f.Lines[0].Text
	}
	keys := []string{"up", "down"}
	row := popupRow{Kind: popupText, Label: line, Tip: line, Buttons: []string{e.word("editor.mod.up"), e.word("editor.mod.down")}}
	e.obj.rowActs[len(s.Rows)], e.obj.modKeys[len(s.Rows)] = make([]string, len(keys)), keys
	s.Rows, *links = append(s.Rows, row), append(*links, 0)
}

// modRowButtons puts on row n, the row of W's field key, the Action fields
// that name key as their row (Of): each a button that runs its own key. A
// row that carries a button of its own takes none.
func (e *MapEditor) modRowButtons(row *popupRow, n int, key string) {
	o := &e.obj
	if len(row.Buttons) > 0 || o.rowActs == nil || o.modKeys == nil {
		return
	}
	for _, f := range o.fields {
		if f.Action && f.Of == key {
			row.Buttons, row.ButtonTips = append(row.Buttons, f.Label), append(row.ButtonTips, f.Meaning)
			o.rowActs[n], o.modKeys[n] = append(o.rowActs[n], f.TextValue), append(o.modKeys[n], f.Key)
		}
	}
}

// mapsFolderQuestion asks for a folder of maps to add; the fallback is the
// typed maps folder line.
func (e *MapEditor) mapsFolderQuestion() pathQuestion {
	return pathQuestion{
		Question: pathdialog.Question{Kind: pathdialog.ChooseFolder, Title: e.plainWord("editor.mod.addmaps.title")},
		start:    e.mapsStart,
		chosen:   func(path string) { _ = e.modAction("addmaps", path) },
		fallback: func(err error) {
			e.openPrompt(editorPrompt{kind: promptMapsFolder})
			if err != nil && !errors.Is(err, pathdialog.ErrUnavailable) {
				e.message = fmt.Sprintf(e.plainWord("editor.mod.addmaps.typepath"), err)
			} else {
				e.message = e.plainWord("editor.mod.addmaps.nodialog")
			}
		},
	}
}

// modActs are the presses of the mod window. While a question waits only its
// buttons, the tabs, the stretch and the cross answer.
func (e *MapEditor) modActs() popupActs {
	field := func(c popupPress) {
		if e.applyModField() == nil {
			e.objectRowPress(c.part, c.n)
		}
	}
	canvas := func(c popupPress) {
		if e.pageRules().graph {
			e.graphPress(c.part, c.n, c.at)
		}
		if f, ok := e.modWorldMapField(); ok && c.part == popupCanvasBox {
			e.modCarryClick(c.s, c.part, c.n)
		} else if ok {
			e.worldMapClick(c.s, c.l, f, c.at)
		}
	}
	return popupActs{
		Close: func() {
			if e.applyModField() == nil {
				e.closeObject()
			}
		},
		Tab:    func(n int) { e.turnModPage(n) },
		Button: func(n int) { _ = e.modButton(n) },
		First: func(c popupPress) bool {
			switch c.part {
			case popupClose, popupButton, popupTab:
				return false
			}
			return e.modConfirm != "" || e.carryPress(c.s, c.part, c.n, c.at)
		},
		Parts: popupParts{
			popupNote: func(c popupPress) {
				if page, ok := e.modStatusLinks[c.n]; ok {
					if page == modPageScripts && e.obj.scripts != nil {
						e.scriptLocation()
						return
					}
					if k := slices.Index(e.modPages(), page); k >= 0 {
						e.turnModPage(k)
					}
				}
			},
			popupGridPart: func(c popupPress) { e.modGridPress(c.n) },
			popupRowSlot: func(c popupPress) {
				if row, k := c.n/popupSlotMax, c.n%popupSlotMax; row < len(c.s.Rows) && k < len(c.s.Rows[row].Slots) {
					e.modSlotPick(c.s.Rows[row].Slots[k].Key)
				}
			},
			// A row of the page's table runs the action its key names.
			popupListRow: func(c popupPress) {
				top, count := c.s.List.Visible()
				if e.applyModField() == nil && c.n < count && top+c.n < len(e.obj.tableKeys) {
					_ = e.modAction(e.obj.tableKeys[top+c.n], "")
				}
			},
			popupCanvasBox: canvas, popupCanvasGround: canvas,
			popupRowControl: field, popupRowControl2: field,
			popupRowLine: func(c popupPress) {
				if e.applyModField() != nil {
					return
				}
				if field, ok := e.obj.listRows[c.n]; ok {
					_ = e.modAction(field.Key, field.Value)
					return
				}
				if k, ok := e.modListRow[c.n]; ok && e.pageRules().emptyWord != "" {
					e.modChosen[e.modPage], e.obj.detail = k, ""
					return
				}
				e.objectRowPress(c.part, c.n)
			},
			popupRowButton: func(c popupPress) {
				if e.applyModField() == nil {
					e.modRowButton(c)
				}
			},
		},
	}
}

func (e *MapEditor) modRowButton(c popupPress) {
	w, row, k := e.windowRules(), c.n, c.button
	if c.s.Rows[row].Kind == popupStrip {
		e.stripPress(c.l, row, k)
		return
	}
	if i, found := e.obj.rowField[row]; found {
		key := e.obj.fields[i].Key
		if detail, ok := w.characterDetail(key); k == 1 && ok {
			_ = w.action(e, detail+"remove", "")
			return
		}
	}
	actions := e.obj.rowActs[row]
	if k >= len(actions) {
		e.objectRowPress(c.part, row)
		return
	}
	key := w.source
	if keys := e.obj.modKeys[row]; k < len(keys) && keys[k] != "" {
		key = keys[k]
	}
	if ask := modPathRows[key]; ask != nil && actions[k] == "" {
		e.askPathQuestion(ask(e))
		return
	}
	// A button whose field names host file kinds asks for the file first, as
	// the field's own press does.
	if i := slices.IndexFunc(e.obj.fields, func(f InspectionField) bool { return f.Key == key && f.Action && len(f.Pick) > 0 }); i >= 0 && actions[k] == "" {
		e.askPathQuestion(e.modPickQuestion(e.obj.fields[i]))
		return
	}
	_ = e.modAction(key, actions[k])
}

func (e *MapEditor) modButtonCount() int {
	if e.modConfirm != "" {
		return 2
	}
	return len(e.activeModButtons())
}
