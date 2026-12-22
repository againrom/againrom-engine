package ui

import "github.com/hajimehoshi/ebiten/v2"

// editorMarkPart is which of the editor's marks a pass draws: all of them in
// their order, those the kept map picture holds, or those that follow the
// pointer (the cells under it while placing, the brush outline).
type editorMarkPart uint8

const (
	editorMarksAll editorMarkPart = iota
	editorMarksKept
	editorMarksPointer
)

// keepMarks hands the map's kept pictures the pass that draws the marks the
// pointer does not move, and the digest of what that pass draws. While a
// drag moves a mark (a record, an area, the map's edge, the selection box)
// the marks are drawn whole every frame and the kept picture holds none.
func (e *MapEditor) keepMarks(v *Viewer) {
	k := &v.mapKeep
	// Every edit shows the map in a new viewer: the kept pictures go with it,
	// and their digests say what of them still holds.
	if was := e.mapShown; was != v {
		if was != nil {
			k.drop()
			*k, was.mapKeep = was.mapKeep, mapKeep{}
		}
		e.mapShown = v
	}
	if e.recordDrag != nil || e.areaDrag() != nil || e.mapResizeDrag != nil || e.selection.marquee != nil {
		k.over, k.overKey = nil, 0
		return
	}
	if e.keptMarks == nil {
		e.keptMarks = func(dst *ebiten.Image) { e.drawMarks(dst, editorMarksKept) }
	}
	k.over, k.overKey = e.keptMarks, e.marksKey()
}

// marksKey is the digest of what the kept marks draw over a map whose own
// digest holds: the document, the switches of the view, the selection, the
// report's flags and cross, the drop tool, the trigger whose areas stand out,
// the wizard's areas and the passability and border fills.
func (e *MapEditor) marksKey() uint64 {
	var wizard []editorLine
	if e.wizardOpen() != nil {
		wizard = e.wizardAreaLines()
	}
	var d chromeDigest
	return d.sum(e.docGeneration(), e.view, e.selected, e.selection.refs, e.selection.box, e.groupSel,
		e.report.flagged, e.reportCrosses(), e.pick, e.dropSel, e.dropToolOn(), e.DropToolRadius(),
		e.selectedTrigger(), e.editable(), e.objectHidden, wizard, e.focusedReference,
		e.passabilityShown(), e.borderShown())
}

// docGeneration is a number that changes whenever the editor shows another
// document: an edit, an undo or redo, a load and a switch of the open map
// each hand it a new one, and a write into the open one calls docWritten.
// It holds the document it last saw, so no other document can take that
// one's place unseen.
func (e *MapEditor) docGeneration() uint64 {
	if e.doc != e.docSeen {
		e.docSeen = e.doc
		e.docGen++
	}
	return e.docGen
}

// docWritten renews docGeneration after a write into the open document.
func (e *MapEditor) docWritten() { e.docGen = e.docGeneration() + 1 }
