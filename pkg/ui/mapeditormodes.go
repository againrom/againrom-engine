package ui

import (
	"encoding/json"

	"againrom/pkg/words"
)

// The two modes of the editor. The Map mode is the map with its palettes; the
// Mod mode fills the work area with the open mod: the list of all it holds at
// the left, its pages at the right. One state tells them apart, the window
// the object popup shows, so every way to the mod window is a way into the
// Mod mode.

// modeKey is the switch's second key, heard while a field holds the caret too.
const modeKey = "mode"

// modMode reports that the Mod mode shows: the window of an open mod, or a
// dialogue opened from it.
func (e *MapEditor) modMode() bool {
	if e.modWindowSelected() {
		return !e.objectHidden && e.inOpenMod()
	}
	return e.dialog != nil && e.dialog.fromMod && !e.objectHidden && e.inOpenMod()
}

// inOpenMod reports that a mod is open for what the window works in now.
func (e *MapEditor) inOpenMod() bool {
	host := e.modEdits()
	if h, ok := Seam[InspectionMapSet](host); ok && h.InMod() {
		return true
	}
	return host != nil && e.currentModStatus().Open
}

// modModeKeys are the keys and the menu rows that act in the Mod mode beside
// the mod window's own: the rest act on the map, which waits unseen.
var modModeKeys = map[string]bool{
	"new": true, "open": true, "saveas": true, "savemod": true, "saveto": true, startPageKey: true, "catalog": true, "testplay": true, "close": true,
	"mcp": true, "help": true, "package": true, modeKey: true, "nextmap": true, "prevmap": true, "undo": true, "redo": true,
	"objectspanel": true, "reportpanel": true, textsInsideKey: true,
}

// modeHears is the one check of the mode: whether the key of row acts now. In
// the Mod mode the map is out of sight, so only the keys of modModeKeys act,
// and those of text and of a list while either has the keyboard.
func (e *MapEditor) modeHears(row *keyRow) bool {
	if !e.modMode() || modModeKeys[row.key] {
		return true
	}
	switch row.key {
	case "pages":
		return e.prompt.open()
	case "up", "down", "pageup", "pagedown", "home", "end":
		return e.prompt.open() || e.objectTyping() || e.dropdownOpen() || e.report.open
	}
	return row.live != promptDeaf
}

// InspectionStepSide is implemented by edits whose undo holds the changes of
// the map and of the mod in one order.
type InspectionStepSide interface {
	// StepOnMap reports that the next undo, or redo, changes the open map.
	StepOnMap(redo bool) bool
}

// historyOnMap reports that the Mod mode shows and the next undo or redo is
// one of the map, which waits out of sight.
func (e *MapEditor) historyOnMap(redo bool) bool {
	if e.doc == nil || !e.modMode() {
		return false
	}
	h, ok := Seam[InspectionStepSide](e.modEdits())
	return ok && h.StepOnMap(redo)
}

// mapModeKept is the Map mode as the Mod mode found it: its windows with the
// armed thing, the bar entry they belong to and an armed click. The camera,
// the selection and the history are the map's own and stay where they are.
type mapModeKept struct {
	windows barWindowSet
	owner   string
	pick    pickKind
	note    string
}

// openModMode shows the mod window. An open mod keeps the page it was left on
// and keeps the Map mode for the way back; with no mod open the window is the
// start window over the map.
func (e *MapEditor) openModMode() {
	was := e.modMode()
	var kept *mapModeKept
	if e.doc != nil && !was {
		kept = &mapModeKept{windows: e.barWindowSet(), owner: e.barOwner, pick: e.pick, note: e.pickNote}
	}
	e.leave(leaveDrag | leavePick | leaveReport)
	e.message, e.modConfirm = "", ""
	e.selectWindow(&modWindowRow)
	e.objectHidden = false
	if !e.modMode() {
		e.modPage = modPageFields
	} else if !was {
		e.mapKept = kept
		e.leave(leavePrompt | leaveBrush | leavePanel | leaveRecords)
		e.objectTop = e.modTopKept
	}
	e.dropObject()
	e.loadObject()
	e.objectSpec()
	e.obj.focus = -1
}

// showMapMode leaves the Mod mode, or closes the start window: what is typed
// is applied first, and a value its field refuses keeps the window. The map
// stands as the Mod mode found it.
func (e *MapEditor) showMapMode() error {
	if err := e.applyWindowDraft(); err != nil {
		return err
	}
	if e.modMode() {
		e.modTopKept = e.objectTop
	}
	e.closeObject()
	kept := e.mapKept
	e.mapKept = nil
	e.relayout()
	if kept == nil || e.doc == nil {
		return nil
	}
	e.restoreBarList(kept.windows)
	e.restoreBarWindows(kept.windows)
	e.barOwner = kept.owner
	if e.pick == pickNone && kept.pick != pickNone && kept.pick != pickPlace {
		e.armPick(kept.pick)
		e.pickNote = kept.note
	}
	return nil
}

// showMode is the switch's one route: the Mod mode for mod, else the Map
// mode. On a map of no mod it leads to the window that gives the map one.
func (e *MapEditor) showMode(mod bool) error {
	switch {
	case mod == e.modMode():
		return nil
	case mod:
		if _, ok := e.toModHost(); ok && !e.inOpenMod() {
			return e.askToMod("")
		}
		return e.keyWorkspace("package")
	}
	return e.showMapMode()
}

// keyMode is W and F7: the other mode, or the start window closed.
func (e *MapEditor) keyMode(string) error {
	if e.modWindowSelected() && !e.objectHidden {
		return e.showMapMode()
	}
	return e.showMode(!e.modMode())
}

// modeName is the mode a tool reads: "mod", "map", or "" with nothing open.
func (e *MapEditor) modeName() string {
	switch {
	case e.modMode():
		return "mod"
	case e.doc != nil:
		return "map"
	}
	return ""
}

func (e *MapEditor) decodeMode(raw json.RawMessage) (string, error) {
	a, err := decodeArgs[struct{ Mode string }](raw, editorCommandArgs("editor_mode"))
	return a.Mode, err
}

func (e *MapEditor) commandMode(name string) (editorChange, error) {
	if name != "map" && name != "mod" {
		return editorChange{}, words.Refuse("editor.refusal.mode", name)
	}
	if name == "mod" && !e.inOpenMod() {
		return editorChange{}, words.Refuse("editor.refusal.mode.nomod")
	}
	if name == "map" && e.doc == nil {
		return editorChange{}, words.Refuse("editor.refusal.mode.nomap")
	}
	e.message = ""
	if err := e.showMode(name == "mod"); err != nil {
		return editorChange{}, err
	}
	if now := e.modeName(); now != name {
		why := e.message
		if why == "" {
			why = e.obj.note
		}
		return editorChange{}, words.Refuse("editor.refusal.mode.stays", now, e.mcpDisplay(why))
	}
	return editorChange{detail: map[string]any{"mode": name}}, nil
}

// showMap shows open map n in the Map mode.
func (e *MapEditor) showMap(n int) {
	if e.modMode() && e.showMapMode() != nil {
		return
	}
	e.ShowOpenMap(n)
}
