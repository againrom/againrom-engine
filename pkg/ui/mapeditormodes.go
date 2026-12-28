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
	"new": true, "open": true, "saveas": true, "savemod": true, "saveto": true, "recentmaps": true, "recentmods": true, "newmod": true, "openmod": true, "catalog": true, "testplay": true, "close": true,
	closeMapKey: true, "mcp": true, mcpConnectionKey: true, "help": true, "package": true, modeKey: true, "nextmap": true, "prevmap": true, "undo": true, "redo": true,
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
	// player is the owner the armed palette places for, as its list names it.
	player string
	sack   []int64
	cast   castPalette
}

// mapModeNow is the Map mode as it stands.
func (e *MapEditor) mapModeNow() *mapModeKept {
	k := &mapModeKept{windows: e.barWindowSet(), owner: e.barOwner, pick: e.pick, note: e.pickNote}
	if k.windows.armed() {
		k.player = e.placeOwnerName()
	}
	return k
}

// armed reports that s holds a brush or a palette's placing.
func (s *barWindowSet) armed() bool { return s.brush.mode != brushOff || s.placing != "" }

// inHand is the brush, or the palette with its choice and owner, the Mod mode
// keeps, for the map shown next; nil when it keeps none.
func (e *MapEditor) inHand() *mapModeKept {
	k := e.mapKept
	if k == nil || !k.windows.armed() {
		return nil
	}
	w := k.windows
	h := &mapModeKept{owner: k.owner, player: k.player, sack: e.place.sack, cast: e.place.cast}
	h.cast.doc = nil
	h.windows = barWindowSet{list: w.list, panel: w.panel, filter: w.filter, brush: w.brush, placing: w.placing,
		choice: w.choice, chosen: w.chosen, gridTop: w.gridTop, brushTop: w.brushTop, places: w.places}
	h.windows.brush.variantIcons = nil
	return h
}

// takeHand puts h in hand on the map now shown; what that map does not offer
// is dropped.
func (e *MapEditor) takeHand(h *mapModeKept) {
	if h == nil || !e.editable() {
		return
	}
	note := e.message
	e.place.sack, e.place.cast = h.sack, h.cast
	e.restoreBarList(h.windows)
	e.restoreBarWindows(h.windows)
	e.barOwner = h.owner
	if !e.brushOffered() {
		e.leave(leaveBrush)
	}
	e.placeOwnerNamed(h.player)
	e.message = note
}

// brushOffered reports that the shown map offers what the brush paints with.
func (e *MapEditor) brushOffered() bool {
	mode := e.brush.mode
	if mode == brushOff || e.brushHost() == nil {
		return mode == brushOff
	}
	was, rows := e.brush.kept[mode], 0
	was.set = was.set && was.sel == e.brush.sel[mode]
	switch list := e.shownBrush().list; {
	case e.forestOn():
		return len(e.brush.forest.ticks) == 0 || len(e.forestTicked()) > 0
	case list == brushListTerrain:
		rows = len(e.brushTerrains())
	case list == brushListObjects:
		rows = len(e.brushObjectRows())
	default:
		return true
	}
	now := e.brush.kept[mode]
	switch {
	case e.brush.sel[mode] < 0 || e.brush.sel[mode] >= rows:
		return false
	case !was.set:
		return true
	case was.own != (OwnPlace{}):
		return now.own.same(was.own)
	}
	return now.value == was.value
}

// backToModWindow shows the mod window after an act that may have shown
// another map: the Mod mode then keeps what is in hand there.
func (e *MapEditor) backToModWindow() {
	if e.doc != nil && !e.modMode() && e.inOpenMod() {
		if k := e.mapModeNow(); k.windows.armed() {
			x := leaveDrag | leavePick | leaveReport | leaveBrush | leavePanel | leaveRecords
			if k.windows.placing != "" {
				x |= leavePrompt
			}
			e.leave(x)
			e.mapKept = k
		}
	}
	e.selectWindow(&modWindowRow)
	e.objectHidden = false
}

// openModMode shows the mod window. An open mod keeps the page it was left on
// and keeps the Map mode for the way back; with no mod open the window is the
// start window over the map.
func (e *MapEditor) openModMode() {
	was := e.modMode()
	var kept *mapModeKept
	if e.doc != nil && !was {
		kept = e.mapModeNow()
	}
	if host, ok := Seam[InspectionModContents](e.modEdits()); ok && !was {
		host.ShowModThing(ModMissionsPage, "") // the open map's settings
	}
	e.leave(leaveDrag | leavePick | leaveReport)
	if e.modConfirm != "" {
		e.dismissModQuestion()
	}
	e.message = ""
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
	a, err := decodeArgs[struct{ Mode string }](raw, mapKeys("mode"))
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

// showMap shows open map n in the Map mode. Another map than the one the Mod
// mode left takes over what was in hand there.
func (e *MapEditor) showMap(n int) {
	if !e.modMode() {
		e.ShowOpenMap(n)
		return
	}
	if n == e.shownMap {
		_ = e.showMapMode()
		return
	}
	if top := e.objectTop; e.ShowOpenMap(n) {
		e.modTopKept = top
	}
}
