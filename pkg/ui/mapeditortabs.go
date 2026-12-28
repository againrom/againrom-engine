package ui

import (
	"fmt"
	"image"
	"path/filepath"
	"strings"

	"againrom/pkg/namefold"
	"againrom/pkg/render/textfit"
)

// The open maps of one mod. The window shows one map and keeps the others
// open: each with its document, its view, its selection, its list and its
// brush. A strip of tabs under the top bar names them while two or more are
// open. With one map open the window is as it was: no strip.

// maxOpenMaps is the most maps open at once: each holds its terrain picture
// and its history.
const maxOpenMaps = 8

// InspectionMapSet is implemented by edits whose host keeps several maps of
// one mod open. The mod's project is one; Shown carries it to the map shown.
type InspectionMapSet interface {
	// InMod reports that a mod is open, so another map opens beside this one.
	InMod() bool
	// OtherMod reports that the map file source lies in a mod other than the
	// open one, so opening it leaves the open mod and its maps.
	OtherMod(source string) bool
	// MissionNumber is the number of the mod's mission the map is; 0: none.
	MissionNumber() int
	// MapDirty reports the map's own unsaved changes.
	MapDirty() bool
	// MapSource is the path the map is saved at: a save of the mod into
	// another folder moves every open map there.
	MapSource() string
	// Shown tells the host these edits are the ones shown: open is the edits
	// of every open map, left the edits shown before, nil for none.
	Shown(left InspectionEdits, open []InspectionEdits) error
}

// MapOpen is a host's answer to opening a map one of the open maps already
// is: Edits is that map's.
type MapOpen struct{ Edits InspectionEdits }

func (e *MapOpen) Error() string { return "the map is already open" }

// openMap is one open map the window does not show now, as it was left.
type openMap struct {
	doc       *InspectionDocument
	selected  int
	refs      []RecordRef
	box       image.Rectangle
	filter    int
	listShown bool
	mode      keptMode
}

// mapSet is the shown map's host of the open maps, while a mod is open.
func (e *MapEditor) mapSet() (InspectionMapSet, bool) {
	if !e.editable() {
		return nil, false
	}
	h, ok := Seam[InspectionMapSet](e.doc.Edits)
	return h, ok && h.InMod()
}

// openDocs is the open maps' documents in tab order.
func (e *MapEditor) openDocs() []*InspectionDocument {
	if len(e.openMaps) == 0 {
		if e.doc == nil {
			return nil
		}
		return []*InspectionDocument{e.doc}
	}
	docs := make([]*InspectionDocument, len(e.openMaps))
	for i, m := range e.openMaps {
		docs[i] = m.doc
	}
	docs[e.shownMap] = e.doc
	return docs
}

// OpenMapCount is the number of maps the window has open.
func (e *MapEditor) OpenMapCount() int { return len(e.openDocs()) }

// ShownMap is the place of the map shown among the open maps.
func (e *MapEditor) ShownMap() int { return e.shownMap }

// OpenMapRow is one open map as a driver reads it: Caption is its tab's, with
// the star of unsaved changes.
type OpenMapRow struct {
	Caption string `json:"caption"`
	Path    string `json:"path"`
	Mission int    `json:"mission"`
	Dirty   bool   `json:"dirty"`
	Shown   bool   `json:"shown"`
}

// followMapSources makes each open map that is not shown name the path its
// host saves it at, so a map the mod's save moved keeps its one tab.
func (e *MapEditor) followMapSources() {
	for _, d := range e.openDocs() {
		if h, ok := Seam[InspectionMapSet](d.Edits); ok && d != e.doc && h.MapSource() != "" {
			d.Source = h.MapSource()
		}
	}
}

// OpenMapRows is the open maps in tab order.
func (e *MapEditor) OpenMapRows() []OpenMapRow {
	e.followMapSources()
	var rows []OpenMapRow
	for _, d := range e.openDocs() {
		r := OpenMapRow{Caption: e.mcpDisplay(e.mapTabCaption(d)), Path: d.Source, Dirty: mapDirty(d), Shown: d == e.doc}
		if h, ok := Seam[InspectionMapSet](d.Edits); ok {
			r.Mission = h.MissionNumber()
		}
		rows = append(rows, r)
	}
	return rows
}

// MapView is the view of the map shown: the world point at the window's
// top left and the zoom.
func (e *MapEditor) MapView() (x, y, zoom float64) {
	if e.doc == nil || e.doc.Viewer == nil {
		return 0, 0, 0
	}
	c := e.doc.Viewer.cam
	return c.X, c.Y, c.DrawnZoom()
}

// sameMapSource reports that two sources name one map.
func sameMapSource(a, b string) bool {
	if a == b {
		return true
	}
	if ParseMapSource(a).Kind != SourceHost || ParseMapSource(b).Kind != SourceHost {
		return false
	}
	return namefold.HostEqual(filepath.Clean(filepath.FromSlash(a)), filepath.Clean(filepath.FromSlash(b)))
}

// openMapOf is the open map of source, -1 when it is not open.
func (e *MapEditor) openMapOf(source string) int {
	if len(e.openMaps) < 2 {
		return -1
	}
	e.followMapSources()
	for i, d := range e.openDocs() {
		if sameMapSource(d.Source, source) {
			return i
		}
	}
	return -1
}

// nameOpenMaps tells the host which map is shown, among which, after left.
func (e *MapEditor) nameOpenMaps(left *InspectionDocument) {
	if !e.editable() {
		return
	}
	h, ok := Seam[InspectionMapSet](e.doc.Edits)
	if !ok {
		return
	}
	var open []InspectionEdits
	for _, d := range e.openDocs() {
		if d.Edits != nil {
			open = append(open, d.Edits)
		}
	}
	var from InspectionEdits
	if left != nil {
		from = left.Edits
	}
	if err := h.Shown(from, open); err != nil {
		e.message = err.Error()
		return
	}
	if host, ok := Seam[ModTexts](e.doc.Edits); ok && len(e.openMaps) > 0 {
		if next, err := host.TextRefresh(); err != nil {
			e.message = err.Error()
		} else if next != nil {
			e.openMaps[e.shownMap].doc = next
			e.doc = next
		}
	}
}

// addOpenMap opens next beside the open maps and shows it. At the limit it
// refuses and says so.
func (e *MapEditor) addOpenMap(next *InspectionDocument) error {
	return e.appendMap(next, e.doc)
}

func (e *MapEditor) appendMap(next, left *InspectionDocument) error {
	if len(e.openDocs()) >= maxOpenMaps {
		e.nameOpenMaps(nil)
		e.message = fmt.Sprintf(e.plainWord("editor.tabs.limit"), maxOpenMaps)
		return fmt.Errorf("%s", fmt.Sprintf(e.plainWord("editor.tabs.limit"), maxOpenMaps))
	}
	if len(e.openMaps) == 0 {
		e.openMaps, e.shownMap = []*openMap{{}}, 0
	}
	e.keepOpenMap()
	e.openMaps = append(e.openMaps, &openMap{})
	e.shownMap = len(e.openMaps) - 1
	e.showDoc(next, nil)
	e.nameOpenMaps(left)
	return nil
}

// keepOpenMap keeps the shown map as the window leaves it.
func (e *MapEditor) keepOpenMap() {
	e.brush.endStroke()
	m := e.openMaps[e.shownMap]
	m.doc, m.selected, m.filter, m.listShown = e.doc, e.selected, e.filter, e.listShown
	m.refs = append([]RecordRef(nil), e.selection.refs...)
	m.box = e.selection.box
	m.mode = e.keepMode()
	if k := e.mapKept; k != nil { // the Mod mode took them off the window
		m.filter, m.listShown, m.mode.brush = k.windows.filter, k.windows.list, k.windows.brush
	}
}

// ShowOpenMap shows open map n as it was left; the map shown stays open.
func (e *MapEditor) ShowOpenMap(n int) bool {
	if n < 0 || n >= len(e.openMaps) || n == e.shownMap {
		return n == e.shownMap && n < len(e.openMaps)
	}
	if e.applyWindowDraft() != nil {
		return false
	}
	left := e.doc
	e.keepOpenMap()
	e.shownMap = n
	m := e.openMaps[n]
	// The host carries the mod's project before the window reads the map.
	e.doc = m.doc
	e.nameOpenMaps(left)
	e.showDoc(m.doc, m)
	return true
}

// keyMapStep shows the next open map of the mod, or with prevmap the one
// before, and wraps at the ends. With W open the window stays, on the map
// now shown. One open map has no other to show.
func (e *MapEditor) keyMapStep(key string) error {
	n := len(e.openMaps)
	if n < 2 || e.prompt.modal() {
		return nil
	}
	step, window := 1, e.windowRules()
	if key == "prevmap" {
		step = n - 1
	}
	if window.keepOnSwitch {
		if err := window.commitField(e); err != nil {
			return err
		}
	}
	if e.ShowOpenMap((e.shownMap+step)%n) && window.keepOnSwitch {
		e.backToModWindow()
		e.obj.doc = nil
		e.loadObject()
		e.objectSpec()
	}
	return nil
}

// showOpenEdits shows the open map whose edits are edits.
func (e *MapEditor) showOpenEdits(edits InspectionEdits) bool {
	for i, d := range e.openDocs() {
		if d.Edits == edits {
			return e.ShowOpenMap(i)
		}
	}
	return false
}

// closeMapKey is File's row that closes the map shown.
const closeMapKey = "closemap"

// CloseOpenMap closes the map shown and shows its neighbour. With unsaved
// changes of its own it asks first. The last open map closes to the start
// page, or to the mod window while a mod is open.
func (e *MapEditor) CloseOpenMap() {
	e.closeOpenMapAt(e.shownMap)
}

// keyCloseMap is File > Close map and Ctrl+W.
func (e *MapEditor) keyCloseMap(string) error {
	e.CloseOpenMap()
	return nil
}

func (e *MapEditor) closeOpenMapAt(n int) {
	docs := e.openDocs()
	if e.doc == nil || n < 0 || n >= len(docs) {
		return
	}
	if e.docDirty(docs[n]) {
		if n != e.shownMap && !e.ShowOpenMap(n) {
			return
		}
		e.askLeave(leaveStep{closeMap: true})
		return
	}
	e.dropOpenMapAt(n)
}

// mapHasMod reports that a mod is open for the map shown.
func (e *MapEditor) mapHasMod() bool {
	if e.homeMod() != "" {
		return true
	}
	if !e.editable() {
		return false
	}
	if h, ok := Seam[InspectionMapSet](e.doc.Edits); ok && h.InMod() {
		return true
	}
	if h, ok := Seam[ModStatusProvider](e.doc.Edits); ok {
		return h.ModStatus().Open
	}
	return false
}

func (e *MapEditor) dropOpenMapAt(n int) {
	docs := e.openDocs()
	if n < 0 || n >= len(docs) {
		return
	}
	if len(docs) == 1 {
		left, mod := docs[0], e.mapHasMod()
		if mod && e.modHost != nil {
			if host, ok := Seam[InspectionMapSet](e.modHost()); ok {
				if err := host.Shown(left.Edits, nil); err != nil {
					e.message = err.Error()
					return
				}
			}
		}
		e.closeMaps()
		if mod {
			e.openModMode()
		} else {
			e.ShowStartPage()
		}
		if v := left.Viewer; v != nil {
			releaseFrameCanvas(&v.canvas)
		}
		return
	}
	if len(e.openMaps) < 2 {
		return
	}
	left := docs[n]
	if n == e.shownMap {
		e.brush.endStroke()
	}
	e.openMaps = append(e.openMaps[:n], e.openMaps[n+1:]...)
	switch {
	case n == e.shownMap:
		e.shownMap = min(e.shownMap, len(e.openMaps)-1)
		m := e.openMaps[e.shownMap]
		e.doc = m.doc
		e.nameOpenMaps(left)
		e.showDoc(m.doc, m)
	default:
		if n < e.shownMap {
			e.shownMap--
		}
		e.nameOpenMaps(nil)
	}
	if v := left.Viewer; v != nil {
		releaseFrameCanvas(&v.canvas)
	}
}

// mergeOpenMaps closes every other open map of the shown map's file: a host
// step that put another open map's file into the shown map leaves one tab
// of it, the one shown.
func (e *MapEditor) mergeOpenMaps() {
	if len(e.openMaps) < 2 || e.doc == nil {
		return
	}
	changed := false
	for i := len(e.openMaps) - 1; i >= 0; i-- {
		if i != e.shownMap && sameMapSource(e.openMaps[i].doc.Source, e.doc.Source) {
			e.openMaps = append(e.openMaps[:i], e.openMaps[i+1:]...)
			if i < e.shownMap {
				e.shownMap--
			}
			changed = true
		}
	}
	if changed {
		e.nameOpenMaps(nil)
	}
}

// mapDirty reports the unsaved changes of open map document d: its own, or
// with a host that does not tell them apart every change its edits hold.
func mapDirty(d *InspectionDocument) bool {
	if d == nil || d.Edits == nil {
		return false
	}
	if h, ok := Seam[InspectionMapSet](d.Edits); ok && h.InMod() {
		return h.MapDirty()
	}
	return d.Edits.Dirty()
}

// docDirty is mapDirty with the typed values of the window open over the map
// shown.
func (e *MapEditor) docDirty(d *InspectionDocument) bool {
	return mapDirty(d) || d == e.doc && e.windowDraft()
}

// queueLeave lists the open maps the unsaved-changes question asks about
// before the window or the mod is left: each map with changes of its own,
// the shown one first; with none, the shown map for the mod's changes.
func (e *MapEditor) queueLeave() {
	e.leaveQueue, e.leaveDeclined = nil, nil
	docs := e.openDocs()
	if e.doc != nil && e.docDirty(e.doc) {
		e.leaveQueue = append(e.leaveQueue, e.doc)
	}
	for _, d := range docs {
		if d != e.doc && mapDirty(d) {
			e.leaveQueue = append(e.leaveQueue, d)
		}
	}
	if len(e.leaveQueue) == 0 && e.doc != nil {
		e.leaveQueue = append(e.leaveQueue, e.doc)
	}
}

// askNextLeave shows the next map the question asks about and asks; it
// reports false when every map was asked about.
func (e *MapEditor) askNextLeave(step leaveStep) bool {
	for len(e.leaveQueue) > 0 {
		d := e.leaveQueue[0]
		e.leaveQueue = e.leaveQueue[1:]
		if !e.docDirty(d) && (d != e.doc || !e.modDirty()) {
			continue // the save before this question wrote it
		}
		if d != e.doc && !e.showOpenEdits(d.Edits) {
			continue
		}
		e.leave(leaveDrag | leavePick)
		e.openPrompt(editorPrompt{kind: promptLeave, then: step})
		return true
	}
	return false
}

// mapTabCaption is the tab caption of open map document d: its mission
// number, its name, and a star while it has unsaved changes.
func (e *MapEditor) mapTabCaption(d *InspectionDocument) string {
	name := d.Name
	if strings.TrimSpace(name) == "" {
		name = e.leaveName(d.Source)
	}
	if h, ok := Seam[InspectionMapSet](d.Edits); ok {
		if n := h.MissionNumber(); n > 0 {
			name = fmt.Sprintf("%d. %s", n, name)
		}
	}
	if e.docDirty(d) {
		name += " *"
	}
	return name
}

// mapTabs is the strip of the open maps, false with fewer than two.
func (e *MapEditor) mapTabs() (tabStrip, bool) {
	if len(e.openMaps) < 2 {
		return tabStrip{}, false
	}
	t := tabStrip{Active: e.shownMap, Switch: true, Closable: true}
	for _, d := range e.openDocs() {
		t.Captions = append(t.Captions, e.mapTabCaption(d))
	}
	return t, true
}

const mapTabPad = 3

// mapTabsRect is the strip's row under the top bar; no height with fewer
// than two maps open.
func (e *MapEditor) mapTabsRect() image.Rectangle {
	top, high := e.barHeight(), 0
	if len(e.openMaps) >= 2 {
		high = e.barRowHeight() + 2*mapTabPad
	}
	return image.Rect(0, top, e.window.X, top+high)
}

func (e *MapEditor) mapTabStrip() (tabStrip, tabLayout) {
	t, _ := e.mapTabs()
	fit := textfit.Spec{Measure: editorMeasure(e.font), Unit: textfit.Rune}
	l := t.layout(e.mapTabsRect().Inset(mapTabPad), fit)
	if len(l.rects) > 0 {
		l.closeTip = e.word("editor.tabs.close")
		for i, word := range tabPageWords {
			l.pageTips[i] = e.word(word)
		}
	}
	return t, l
}

func (e *MapEditor) controlMapTabRect(n int, closes bool) (image.Rectangle, bool) {
	_, l := e.mapTabStrip()
	i := n - l.first
	if i < 0 || i >= len(l.rects) {
		return image.Rectangle{}, false
	}
	if closes {
		return l.closes[i], true
	}
	return l.rects[i], true
}

func (e *MapEditor) drawMapTabs(pic *image.RGBA) {
	t, l := e.mapTabStrip()
	if len(l.rects) == 0 {
		return
	}
	drawFrame(pic, stripFrame(e.mapTabsRect(), edgeBottomBit))
	part, i := popupMiss, 0
	if e.pointerOK {
		part, i = l.hit(e.pointer)
	}
	t.draw(pic, e.font, l, &e.buttonPress, part, i)
}

func (e *MapEditor) mapTabsLayout() popupLayout {
	_, l := e.mapTabStrip()
	return popupLayout{Rect: e.mapTabsRect(), TabControls: &l}
}

func (e *MapEditor) mapTabsActs() popupActs {
	return popupActs{Parts: popupParts{
		popupClose:   func(c popupPress) { e.closeOpenMapAt(c.l.TabControls.first + c.n) },
		popupTab:     func(c popupPress) { e.showMap(c.l.TabControls.first + c.n) },
		popupTabPage: func(c popupPress) { e.showMap(c.l.TabControls.pageTarget(c.n)) },
	}}
}
