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

type listScroll struct {
	page, grid, top, window int
}

// Scrolling changes the counter and geometry but preserves the host's rows.
type listKeep struct {
	win    keptWindow
	scroll listScroll
	base   popupSpec
	ok     bool
	source listSource // the source of the last list shown
}

func (e *MapEditor) listScroll() listScroll {
	v := listScroll{page: e.places[popList].page}
	if g := e.listKeep.base.Grid; g != nil && g.TopAt != nil {
		v.grid = *g.TopAt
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
		if g := e.docGeneration(); k.source.generation != 0 && k.source.generation != g {
			*k = listKeep{}
		} else if k.win.stamp.list != "" {
			*k = listKeep{source: k.source}
		}
		e.popupClosed(popList)
		return k.win.spec, false
	}
	reads := windowReads{list: kind}
	follow := func() {
		if k.scroll == e.listScroll() {
			return
		}
		s := e.listSpecBuilt(k.base, k.ok)
		if k.ok {
			s.lay(e.font, e.bodyFont())
		}
		k.win.spec = s
		e.windows.known, e.windows.listKnown = false, false
		k.win.stamp = e.windowStampHeld(reads)
		k.scroll = e.listScroll()
	}
	s, _, ok := e.keep(&k.win, reads, follow, func() (popupSpec, []int, bool) {
		if src := e.listStampSource(kind); src.generation == k.source.generation && src != k.source {
			e.place.doc, e.place.cast.doc, e.relations.doc = nil, nil, nil
			e.place.icons, e.brush.variantIcons, e.brush.forest.icons = nil, nil, nil
		}
		e.dropForeignSize(popList, e.windowKey(popList, ""))
		k.base, k.ok = e.listSpecBase()
		k.base.Acts.Close = func() { e.cancelPopup(popList) }
		e.windows.known, e.windows.listKnown = false, false
		return e.listSpecBuilt(k.base, k.ok), nil, k.ok
	})
	k.scroll = e.listScroll()
	k.source = k.win.stamp.listSource
	return s, ok
}

func (e *MapEditor) listSpecBuilt(s popupSpec, ok bool) popupSpec {
	if !ok {
		e.slackSpec(popList, &s)
		e.popupClosed(popList)
		return s
	}
	e.popupShown(popList)
	s = e.listViewport(s)
	if e.listDocked() {
		e.popupHidden(popList)
		return e.dockList(s)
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
	e.popupShown(popObject)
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
		if e.overOpenList(id, p) {
			return 0
		}
		return e.panelEdgeAt(id, p)
	}
	if !e.resizable(id) || e.overOpenList(id, p) {
		return 0
	}
	s, ok := e.movableSpec(id)
	if !ok || s.Docked {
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
// the resize cursor of the popup or map border a press would grab, or of the
// border held in a resize drag, else the default. It only sets a changed one.
func (e *MapEditor) windowCursor() {
	shape := ebiten.CursorShapeDefault
	switch {
	case e.drag != popNone && e.dragEdge != 0:
		shape = edgeCursorShape(e.dragEdge)
	case e.mapResizeDrag != nil:
		shape = edgeCursorShape(popupEdge(e.mapResizeDrag.edge))
	case e.drag == popNone && e.pointerOK && e.menu == "" && !e.down:
		defer e.holdWindows(true)()
		target := e.chromeHit(e.pointer)
		modal := e.prompt.modal() || e.message != ""
		if !modal || target == popPrompt {
			shape = edgeCursorShape(e.resizeEdgeAt(target, e.pointer))
		}
		if target == popNone {
			shape = edgeCursorShape(popupEdge(e.mapResizeHover()))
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
