package ui

import (
	"image"
	"slices"

	"againrom/pkg/words"

	"github.com/hajimehoshi/ebiten/v2"
)

// Resizable editor windows. The editor has three movable popup places: the
// list, the object popup and the prompt, and a floating side panel's window
// stands in the same store. Each is built by layoutPopup from a
// popupSpec, and a size dragged on a border is the spec's Size, so the one
// builder lays every window out from its current size: fields stretch,
// lists and scrolled rows fit the height, wrapped text re-wraps to the width.
// A window keeps its size while it stays open and returns to its natural
// size when it closes.

// popupResizeEnabled is the builder's resize switch; a test turns it off as
// the loss control for the resize proofs.
var popupResizeEnabled = true

// resizable reports whether popup id is one of the three resizable places.
func (e *MapEditor) resizable(id editorPopupID) bool {
	floating := id == popTree && e.panelFloats(panelLeft)
	return popupResizeEnabled && (id == popList || id == popObject || id == popPrompt || floating)
}

// InspectionListSource returns a comparable stamp for the map, workspace and panel findings.
type InspectionListSource interface {
	ListStamp(panel bool) any
}

type listSource struct {
	generation uint64
	source     string
	stamp      any
	book       words.Book
	encoder    int
}

func (e *MapEditor) listSource(host any, panel bool) listSource {
	k := listSource{generation: e.docGeneration(), book: e.editorBook(), encoder: e.hostTextSets}
	if e.doc != nil {
		k.source = e.doc.Source
	}
	if h, ok := Seam[InspectionListSource](host); ok {
		k.stamp = h.ListStamp(panel)
	}
	return k
}

type listSpecKey struct {
	listSource
	title, body      *editorFace
	kind             string
	filter, selected int
	model            *Picker
	place            popupStanding
	bounds, room     image.Rectangle
	state            uint64
	resize           bool
}

type listScroll struct {
	page, grid, top, window int
}

// Scrolling changes the counter and geometry but preserves the host's rows.
type listKeep struct {
	key        listSpecKey
	scroll     listScroll
	base, spec popupSpec
	ok         bool
	groups     []groupsAct
	links      []mapLine
}

func (e *MapEditor) listKey(kind string) listSpecKey {
	var host any
	if kind == "catalog" {
		host = e.modEdits()
	} else if e.doc != nil {
		host = e.doc.Edits
	}
	k := listSpecKey{listSource: e.listSource(host, kind == "panel"), title: e.font, body: e.bodyFont(),
		kind: kind, filter: e.filter, selected: e.selected, model: e.model, place: e.places[popList],
		bounds: e.popupBounds(), room: e.mapArea(), resize: popupResizeEnabled}
	k.place.page, k.place.layer = 0, 0
	var d chromeDigest
	switch kind {
	case "panel":
		if p, ok := e.mapPanel(); ok && k.stamp == nil {
			k.state = d.sum(p.MapFacts(), e.panelFindings())
		}
	case "catalog":
		k.state = d.sum(e.maps, e.catalogMods)
	case "report":
		k.state = d.sum(e.report, e.panels.reportRows, e.reportDocked(), e.panelFloats(panelBottom), e.places[popReport])
	case "brush", "records":
		b, f, p := &e.brush, &e.brush.forest, &e.place
		var extra uint64
		switch {
		case kind == "brush":
			extra = d.sum(b.sel, b.radius, b.radiusSet, b.shape, b.fill, b.fillSet, b.pools, b.mask,
				b.heightMode, b.strength, f.on, f.trees, f.ticks, f.share)
		case e.groupsShown():
			extra = d.sum(e.selection.refs, e.selection.note, e.selection.refusals)
		case e.filter == editorPlayersFilter:
			focus, typed := e.playerTyping()
			extra = d.sum(focus, typed, e.obj.note, e.input.model, e.relations.doc == e.doc)
		}
		var placing uint64
		if r, ok := e.addRunning(); ok {
			placing = d.sum(r.kind, r.texts, r.note, r.brush)
		}
		k.state = d.sum(extra, placing, b.mode, e.pick, e.groupSel.set, p.block, p.ruined, p.doc == e.doc, p.kind, p.cast.doc == e.doc,
			p.owners[k.source], p.sack, p.cast.values, p.cast.source, p.cast.constructor, e.kept)
	}
	return k
}

func (e *MapEditor) listScroll() listScroll {
	v := listScroll{page: e.places[popList].page}
	if s := e.listKeep.base; s.Grid != nil {
		if top := e.listGridTop(); top != nil {
			v.grid = *top
		}
	}
	if m := e.listKeep.base.List; m != nil {
		v.top, v.window = m.top, m.window
	}
	return v
}

func (e *MapEditor) listSpec() (popupSpec, bool) {
	k := &e.listKeep
	kind := e.listKind()
	if kind == "" {
		if g := e.docGeneration(); k.key.generation != 0 && k.key.generation != g {
			*k = listKeep{}
		} else if k.key.kind != "" {
			*k = listKeep{key: listSpecKey{listSource: k.key.listSource}}
		}
		e.popupClosed(popList)
		return k.spec, false
	}
	key := e.listKey(kind)
	if key == k.key {
		if k.scroll == e.listScroll() {
			return k.spec, k.ok
		}
	} else {
		if key.generation == k.key.generation && key.listSource != k.key.listSource {
			e.place.doc, e.place.cast.doc, e.relations.doc = nil, nil, nil
			e.place.icons, e.brush.variantIcons, e.brush.forest.icons = nil, nil, nil
		}
		e.dropForeignSize(popList, e.windowKey(popList, ""))
		k.groups, k.links = nil, nil
		k.base, k.ok = e.listSpecBase()
	}
	e.windows.known = false
	s := e.listSpecBuilt(k.base, k.ok)
	if k.ok {
		s.lay(e.font, e.bodyFont())
	}
	k.spec, k.key, k.scroll = s, e.listKey(kind), e.listScroll()
	return s, k.ok
}

func (e *MapEditor) listSpecBuilt(s popupSpec, ok bool) popupSpec {
	if !ok {
		e.slackSpec(popList, &s)
		e.popupClosed(popList)
		return s
	}
	s = e.listViewport(s)
	if e.reportDocked() {
		e.popupHidden(popList)
		return e.dockReport(s)
	}
	e.adoptKept(popList, &s)
	e.placeSpec(popList, &s)
	if e.places[popList].size == (image.Point{}) {
		e.keepInRoom(popList, &s)
		return s
	}
	if s.List != nil {
		if n := layoutPopup(s, e.font, e.bodyFont()).ListRows; n != s.ListRows {
			e.fitListRows(n)
			s = e.listViewport(e.listKeep.base)
			e.placeSpec(popList, &s)
		}
	}
	return s
}

// objectSpec is the selected record's popup as data, at the size it was
// dragged to, and the reference each link row opens.
func (e *MapEditor) objectSpec() (popupSpec, []int, bool) {
	return e.keptSpec(popObject, e.objectSpecBuilt)
}

func (e *MapEditor) objectSpecBuilt() (popupSpec, []int, bool) {
	s, links, ok := e.objectSpecBase()
	e.slackSpec(popObject, &s)
	if !ok {
		e.popupClosed(popObject)
		return s, links, false
	}
	if e.dropForeignSize(popObject, s.Title) {
		s, links, ok = e.objectSpecBase()
		e.slackSpec(popObject, &s)
	}
	if e.places[popObject].size == (image.Point{}) && s.Size == (image.Point{}) {
		e.keepInRoom(popObject, &s)
		return e.objectInputRows(s), links, true
	}
	e.placeSpec(popObject, &s)
	if s.MaxRows > 0 {
		s.MaxRows = layoutPopup(s, e.font, e.bodyFont()).RowsFit
		e.objectTop = max(0, min(e.objectTop, popupRowCount(specWindow(s))-s.MaxRows))
		s.Top = e.objectTop
	}
	e.keepInRoom(popObject, &s)
	return e.objectInputRows(s), links, true
}

// promptSpec is the prompt and the message as one popup, at the size and the
// place it was dragged to.
func (e *MapEditor) promptSpec() (popupSpec, bool) {
	s, _, ok := e.keptSpec(popPrompt, func() (popupSpec, []int, bool) {
		s, ok := e.promptSpecBuilt()
		return s, nil, ok
	})
	return s, ok
}

func (e *MapEditor) promptSpecBuilt() (popupSpec, bool) {
	e.dropForeignSize(popPrompt, e.windowKey(popPrompt, ""))
	s, ok := e.promptSpecBase()
	if !ok {
		e.popupClosed(popPrompt)
		return s, false
	}
	return e.addInputRows(e.sizedPrompt(s)), true
}

// sizedPrompt is a prompt-place spec at the size and the place it was dragged
// to. The window, its hit tests and its drop-downs all take the spec through
// here, so a press lands on the layout that is drawn.
func (e *MapEditor) sizedPrompt(s popupSpec) popupSpec {
	e.placeSpec(popPrompt, &s)
	return s
}

// PopupRect returns the front popup's rectangle.
func (e *MapEditor) PopupRect() (image.Rectangle, bool) {
	l, ok := e.frontPopupLayout()
	return l.Rect, ok
}

func (e *MapEditor) frontPopupLayout() (popupLayout, bool) {
	stack := e.popupStack()
	for _, id := range slices.Backward(stack[:]) {
		if l, ok := e.popupLayoutOf(id); ok {
			return l, true
		}
	}
	return popupLayout{}, false
}

func (e *MapEditor) popupLayoutOf(id editorPopupID) (popupLayout, bool) {
	s, ok := e.movableSpec(id)
	if !ok {
		return popupLayout{}, false
	}
	return layoutPopup(s, e.font, e.bodyFont()), true
}

// resizeEdgeAt is the border of popup id a press at p would grab, none when
// the popup is not resizable there.
func (e *MapEditor) resizeEdgeAt(id editorPopupID, p image.Point) popupEdge {
	if _, ok := e.panelOf(id); ok {
		if id == popObject && e.openDropdownHit(p) {
			return 0
		}
		return e.panelEdgeAt(id, p)
	}
	if !e.resizable(id) || id == popObject && e.openDropdownHit(p) || id == popPrompt && e.promptDropdownHit(p) || id == popList && e.placeOwnerDropdownHit(p) {
		return 0
	}
	s, ok := e.movableSpec(id)
	if !ok {
		return 0
	}
	return layoutPopup(s, e.font, e.bodyFont()).edgeAt(p)
}

// resizePress starts a resize drag when p lies on a border of popup id.
func (e *MapEditor) resizePress(id editorPopupID, p image.Point) bool {
	edge := e.resizeEdgeAt(id, p)
	if edge == 0 {
		return false
	}
	e.drag, e.dragFrom, e.dragEdge = id, p, edge
	return true
}

// setEditorCursorShape sets the window's pointer shape; a test replaces it.
var setEditorCursorShape = ebiten.SetCursorShape

// edgeCursorShape is the system resize cursor of a border: sideways for a
// side, up and down for the top or bottom, diagonal for a corner.
func edgeCursorShape(edge popupEdge) ebiten.CursorShapeType {
	horizontal := edge&(edgeLeft|edgeRight) != 0
	vertical := edge&(edgeTop|edgeBottom) != 0
	switch {
	case horizontal && vertical:
		if (edge&edgeLeft != 0) == (edge&edgeTop != 0) {
			return ebiten.CursorShapeNWSEResize
		}
		return ebiten.CursorShapeNESWResize
	case horizontal:
		return ebiten.CursorShapeEWResize
	case vertical:
		return ebiten.CursorShapeNSResize
	}
	return ebiten.CursorShapeDefault
}

// windowCursor is the one place the editor sets its window's pointer shape:
// the resize cursor of the popup border a press would grab, or of the border
// held in a resize drag, else the default. It only sets a shape that changed.
func (e *MapEditor) windowCursor() {
	shape := ebiten.CursorShapeDefault
	switch {
	case e.drag != popNone && e.dragEdge != 0:
		shape = edgeCursorShape(e.dragEdge)
	case e.drag == popNone && e.pointerOK && e.menu == "" && !e.down:
		defer e.holdWindows(true)()
		target := e.chromeHit(e.pointer)
		modal := e.prompt.modal() || e.message != ""
		if !modal || target == popPrompt {
			shape = edgeCursorShape(e.resizeEdgeAt(target, e.pointer))
		}
	}
	if shape != e.cursorShape {
		e.cursorShape = shape
		setEditorCursorShape(shape)
	}
}

// resizePopup moves the held border by d: a panel's inner border, or a floating
// popup's border through the store.
func (e *MapEditor) resizePopup(d image.Point) {
	if i, ok := e.panelOf(e.drag); ok {
		e.resizePanel(i, d)
		return
	}
	e.resizeFloating(d)
}

// sizedRows is how many rows the object window's clamp of its first row
// counts as shown: the default count, or one for a window the player sized,
// whose size path clamps the first row to the rows it fits.
func (e *MapEditor) sizedRows(shown int) int {
	if shown > 0 && e.places[popObject].size != (image.Point{}) {
		return 1
	}
	return shown
}
