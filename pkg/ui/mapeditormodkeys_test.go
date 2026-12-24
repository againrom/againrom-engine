package ui

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// editorPress is one frame of e with keys down and the pointer at p.
func editorPress(t *testing.T, e *MapEditor, p image.Point, primary bool, keys ...ebiten.Key) {
	t.Helper()
	down := map[ebiten.Key]bool{}
	for _, k := range keys {
		down[k] = true
	}
	pressed := func(k ebiten.Key) bool { return down[k] }
	e.nativeInput = func() editorNativeInput {
		return editorNativeInput{pressed: pressed, justPressed: pressed, keysDown: len(keys) > 0,
			canvas: Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: primary, PanLeft: down[ebiten.KeyArrowLeft]}}
	}
	if err := e.Update(); err != nil {
		t.Fatal(err)
	}
}

// The switch, W and F7 cover the map with the mod and bring the map back as
// it was: its camera, the armed brush, the selection and its undo. The mod
// comes back on the page it was left on, and no key of the map acts unseen,
// an undo of the map included. The list of maps shows in the Map mode.
func TestModeSwitchKeepsTheMapAndTheModPage(t *testing.T) {
	e := modesWordsEditor(t, "workspace", "ru", image.Pt(1280, 900))
	e.doc.Edits.(*modesWorkspace).graph = modesGraph()
	e.Layout(1280, 900)
	away := image.Pt(4, 4)
	press := func(entry int) {
		t.Helper()
		for _, c := range e.homeRowLayout().Bar.Cells {
			if c.Index == entry {
				modesClick(e, center(c.Rect))
				return
			}
		}
		t.Fatalf("the row has no entry %d", entry)
	}
	e.Select(0, false)
	editorPress(t, e, away, false, ebiten.KeyT)
	c := e.doc.Viewer.Camera()
	c.Zoom, c.X, c.Y = 2, 400, 400
	c.Clamp()
	brush, x, y, zoom, selected, area := e.brush.mode, c.X, c.Y, c.Zoom, e.selected, e.mapArea()
	if brush == brushOff || selected != 0 {
		t.Fatalf("the map stands with brush %v and record %d", brush, selected)
	}
	kept := func(way string) {
		t.Helper()
		e.Layout(1280, 900)
		if e.modMode() || e.brush.mode != brush || c.X != x || c.Y != y || c.Zoom != zoom || e.selected != selected || e.mapArea() != area {
			t.Fatalf("%s: mode %v brush %v camera %g,%g x%g record %d area %v", way, e.modMode(), e.brush.mode, c.X, c.Y, c.Zoom, e.selected, e.mapArea())
		}
	}
	press(homeModMode)
	if !e.modMode() || e.toolbarRect().Dy() != 0 {
		t.Fatalf("the switch left the Map mode, toolbar %v", e.toolbarRect())
	}
	if pop, _ := e.PopupRect(); pop != e.mapArea() {
		t.Fatalf("the mod stands at %v of the work area %v", pop, e.mapArea())
	}
	for _, b := range e.barEntries() {
		if !b.menu && !b.disabled {
			t.Errorf("the bar entry %s is live in the Mod mode", b.key)
		}
	}
	host := e.doc.Edits.(*modesWorkspace)
	host.dirty, host.stepOnMap = true, true
	calls := len(host.calls.lines)
	for _, key := range []ebiten.Key{ebiten.KeyArrowLeft, ebiten.KeyArrowDown, ebiten.KeyH, ebiten.KeyDelete, ebiten.KeyF, ebiten.KeyX} {
		editorPress(t, e, away, false, key)
	}
	editorPress(t, e, away, false, ebiten.KeyControl, ebiten.KeyZ)
	if len(host.calls.lines) != calls || e.modRefusal == "" || e.prompt.open() {
		t.Fatalf("a map key acted unseen: %v, note %q", host.calls.lines[calls:], e.modRefusal)
	}
	host.dirty, host.stepOnMap = false, false
	e.tree.search, e.tree.typing = "river", true
	editorPress(t, e, away, false, ebiten.KeyEscape)
	if e.tree.search != "" || e.treeTyping() {
		t.Fatalf("Escape left the search %q", e.tree.search)
	}
	if !e.modMode() {
		t.Fatal("a map key left the Mod mode")
	}
	if page, ok := e.modPageOf("graph"); !ok {
		t.Fatal("the mod has no graph page")
	} else {
		e.showModPage(page)
	}
	press(homeMapMode)
	kept("the switch")
	editorPress(t, e, away, false, ebiten.KeyW)
	if !e.modMode() || e.modPage != modPageGraph {
		t.Fatalf("W: the Mod mode %v on page %d", e.modMode(), e.modPage)
	}
	editorPress(t, e, away, false, ebiten.KeyW)
	kept("W")
	editorPress(t, e, away, false, ebiten.KeyF7)
	if !e.modMode() {
		t.Fatal("F7 left the Map mode")
	}
	editorPress(t, e, away, false, ebiten.KeyF7)
	kept("F7")
	press(homeModMode)
	e.dialog = &dialogSource{name: "talk", fromMod: true}
	e.selectWindow(&objectWindowRow)
	editorPress(t, e, away, false, ebiten.KeyW)
	kept("W in a dialogue of the mod")
	press(homeModMode)
	if _ = e.Key("catalog"); e.modMode() || e.listKind() != "catalog" {
		t.Fatalf("the list of maps: mode %v, list %q", e.modMode(), e.listKind())
	}
	_ = e.Key("escape")
	kept("the list of maps")
	press(homeModMode)
	e.menuAct(startPageKey)
	if e.modMode() || e.listKind() != "start" {
		t.Fatalf("the start page: mode %v, list %q", e.modMode(), e.listKind())
	}
	press(homeModMode)
	if !e.modMode() || e.startShown {
		t.Fatalf("the switch over the start page: mode %v, page %v", e.modMode(), e.startShown)
	}
	press(homeMapMode)
	kept("the start page")
	host.dirty = true
	press(homeModMode)
	press(homeMapMode)
	kept("the switch back")
	if _ = e.Key("undo"); host.calls.lines[len(host.calls.lines)-1] != "Undo" {
		t.Fatalf("undo after the switch: calls %v", host.calls.lines)
	}
}

// While a field of the mod window holds the keyboard, a letter is the
// field's: W types, no brush arms and the map does not scroll. F7 still
// switches the mode.
func TestModWindowKeepsFieldKeysFromTheMap(t *testing.T) {
	e, _ := newModesEditor(t, "workspace")
	if err := e.Key("package"); err != nil || !e.modMode() {
		t.Fatalf("W: %v, open %v", err, e.ModWindowOpen())
	}
	s, _, _ := e.modSpec()
	for _, rr := range layoutPopup(s, e.font, e.bodyFont()).Rows {
		if field, ok := e.obj.rowField[rr.Index]; ok && e.obj.fields[field].Key == "title" {
			modesClick(e, center(rr.Control))
			break
		}
	}
	if !e.objectTyping() || e.obj.fields[e.obj.focus].Key != "title" {
		t.Fatal("the title field does not hold the keyboard")
	}
	c, p := e.doc.Viewer.Camera(), image.Pt(4, 4)
	x := c.X
	for _, key := range []ebiten.Key{ebiten.KeyArrowLeft, ebiten.KeyT, ebiten.KeyW} {
		editorPress(t, e, p, false, key)
	}
	if c.X != x || e.brush.mode != brushOff || !e.objectTyping() || !e.modMode() {
		t.Fatalf("a focused field's keys left it: camera %g from %g, brush %v, Mod mode %v", c.X, x, e.brush.mode, e.modMode())
	}
	editorPress(t, e, p, false, ebiten.KeyF7)
	if e.modMode() {
		t.Fatal("F7 while typing stayed in the Mod mode")
	}
}
