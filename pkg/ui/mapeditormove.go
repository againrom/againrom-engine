package ui

import (
	"fmt"
	"image"
	"math"
	"path/filepath"
	"time"

	"againrom/pkg/render/text"
)

func (e *MapEditor) editable() bool { return e.doc != nil && e.doc.Edits != nil }

// Dirty reports unsaved changes in the map shown, in the open window's typed
// values or in any other open map.
func (e *MapEditor) Dirty() bool {
	if e.editable() && (e.doc.Edits.Dirty() || e.windowDraft()) {
		return true
	}
	for _, m := range e.openMaps {
		if m.doc != e.doc && mapDirty(m.doc) {
			return true
		}
	}
	return false
}

// TextInput is shared by the native path field and deterministic input drives.
func (e *MapEditor) TextInput(s string) {
	e.insertText(s)
}

func (e *MapEditor) saveAs(path string) error {
	return e.saveWith(func() (string, error) { return e.doc.Edits.SaveAs(path) })
}

// saveWith runs one save and the steps after it; write is the save itself.
func (e *MapEditor) saveWith(write func() (string, error)) error {
	if e.deferSave(func() error { return e.saveWith(write) }) {
		return nil
	}
	then, errs := e.saveThen, e.saveErrors
	e.saveThen, e.saveErrors = nil, 0
	if !e.editable() {
		return nil
	}
	source, err := e.writeSave(write)
	if err != nil {
		if e.askScriptForm(err, func() {
			e.saveThen = then
			_ = e.saveWith(write)
		}) {
			return err
		}
		if r, ok := refusal(err); ok {
			if r.Ask {
				e.askSaveWithErrors(r, func() error {
					e.saveThen = then
					return e.saveWith(write)
				})
				return err
			}
			e.refuseSave(r)
			return err
		}
		e.keptError(err)
		return err
	}
	e.doc.Source = source
	e.fresh = freshTrigger{}
	if e.mcp.call != nil {
		e.mcp.saved = source
	}
	e.leave(leavePrompt)
	e.cancelRestore = nil
	e.message = ""
	e.afterSave()
	e.noteSave(errs)
	return e.leaveSaved(then)
}

// saveNotice is the status line's notice of a save: what stage it is at and,
// for the last two, the file written or the error, as the host gave them.
type saveNotice struct {
	state  saveStage
	detail string
	at     time.Time // when a written notice was set
}

// savedNoticeShown is how long the written notice stays on the status line.
const savedNoticeShown = 5 * time.Second

func (e *MapEditor) saveNow() time.Time {
	if e.saveClock != nil {
		return e.saveClock()
	}
	return time.Now()
}

type saveStage uint8

const (
	saveIdle saveStage = iota
	saveWriting
	saveWritten
	saveFailed
)

// saveNoticeLine is the notice as the status line shows it, in the font's
// encoding; empty when no save has a notice.
func (e *MapEditor) saveNoticeLine() string {
	switch n := e.saveStatus; n.state {
	case saveWriting:
		return e.word("editor.save.writing")
	case saveWritten:
		if cadence(savedNoticeShown).due(n.at, e.saveNow()) {
			return ""
		}
		return fmt.Sprintf(e.word("editor.save.written"), n.detail)
	case saveFailed:
		return fmt.Sprintf(e.word("editor.save.failed"), n.detail)
	}
	return ""
}

// writeSave runs the write of one save with its notices on the status line:
// "saving" before it, then the map written or why it was not.
func (e *MapEditor) writeSave(write func() (string, error)) (string, error) {
	e.saveStatus = saveNotice{state: saveWriting}
	source, err := write()
	switch r, refused := refusal(err); {
	case err == nil:
		e.saveStatus = saveNotice{saveWritten, filepath.Base(filepath.FromSlash(source)), e.saveNow()}
	case refused && r.Ask: // the question that follows is the notice
		e.saveStatus = saveNotice{}
	default:
		e.saveStatus = saveNotice{state: saveFailed, detail: err.Error()}
	}
	return source, err
}

// deferSave holds a save for the window's next frame, so the writing notice is
// drawn before a long write blocks the frame. It does nothing for a driver
// that calls Key directly: that save runs at once.
func (e *MapEditor) deferSave(run func() error) bool {
	if !e.deferSaves || !e.editable() {
		return false
	}
	then, errs := e.saveThen, e.saveErrors
	e.saveStatus = saveNotice{state: saveWriting}
	e.saveDeferred = func() error {
		e.saveThen, e.saveErrors = then, errs
		return run()
	}
	return true
}

// runDeferredSave runs the save deferSave held, and reports whether there was
// one and what it answered.
func (e *MapEditor) runDeferredSave() (bool, error) {
	run := e.saveDeferred
	if run == nil {
		return false, nil
	}
	e.saveDeferred, e.deferSaves = nil, false
	defer func() { e.deferSaves = true }()
	return true, run()
}

// refreshGroup rebuilds the open group popup's group from the current document,
// keyed by player and group number, and closes the popup when no member is left.
func (e *MapEditor) refreshGroup() {
	if !e.groupSel.set {
		return
	}
	for _, g := range e.groups() {
		if g.player == e.groupSel.player && g.group == e.groupSel.group {
			e.groupSel = g
			return
		}
	}
	e.groupSel = editorGroup{}
}

func (e *MapEditor) adoptEdit(next *InspectionDocument, err error) error {
	if err != nil {
		e.message = err.Error()
		return err
	}
	if next == nil {
		return nil // unavailable history or same-cell move
	}
	e.saveNote, e.saveStatus = "", saveNotice{}
	if e.terrainDiffers(next) {
		return e.adoptTerrainEdit(next, nil)
	}
	e.clearSelection()
	// A record edit does not change terrain. Retain the live viewer (camera,
	// GPU caches and render settings) and refresh entities, structures and sacks.
	old := e.doc.Viewer
	old.SetEntities(next.Viewer.entities)
	old.adoptPlacements(next.Viewer)
	next.Viewer = old
	var key uint64
	if e.selected >= 0 && e.selected < len(e.doc.Records) {
		key = e.doc.Records[e.selected].Key
	}
	e.doc = next
	e.cancelRestore = nil
	e.listRestore = nil
	e.refreshBarReport()
	e.selected = e.linkedRecord(RecordRef{}, key)
	e.refreshGroup()
	e.message = ""
	return nil
}

type editorRecordDrag struct {
	kind          RecordKind
	record, index int
	press         image.Point
	grab, cell    image.Point
	origin        image.Point // the record's cell at the press
	moved         bool
	// group is set when the record is one of several selected: the drag
	// moves them all by the record's offset.
	group bool
	// box is set when the press fell inside the selection box: the drag
	// moves the group with the objects under the box.
	box bool
	// area is the trigger area handle the drag carries; nil for a record.
	area *areaHandle
	// drop is the drop zone, plus one, the drag moves; 0 for none.
	drop int
}

func (e *MapEditor) cancelRecordDrag() {
	if e.recordDrag != nil {
		e.recordDrag = nil
		e.cancelledDrag = e.down
	}
	if e.doc != nil {
		e.doc.Viewer.dragging = false
	}
}

func (e *MapEditor) hitsAt(p image.Point) []int {
	cx, cy, ok := e.doc.Viewer.groundCellAt(float64(p.X), float64(p.Y))
	if !ok {
		return nil
	}
	var hits []int
	for i, r := range e.doc.Records {
		if r.Spatial && image.Pt(cx, cy).In(image.Rectangle{Min: r.Cell, Max: r.Cell.Add(r.Size)}) {
			hits = append(hits, i)
		}
	}
	return hits
}

// selectAt is a map press at p: a record under it is selected, the next of
// several under it on a second press, a unit's window opening in its summary
// mode. Bare ground clears the selection, inside a trigger area too: only
// the area's label selects the trigger.
func (e *MapEditor) selectAt(p image.Point) {
	hits := e.hitsAt(p)
	if len(hits) == 0 {
		if !e.draftMayLeave() {
			return
		}
		e.selected = -1
		e.clearSelection()
		return
	}
	chosen := hits[0]
	for i, id := range hits {
		if id == e.selected {
			chosen = hits[(i+1)%len(hits)]
			break
		}
	}
	if e.Select(chosen, false) {
		e.unitSummaryOpen = e.doc.Records[e.selected].Kind == KindUnit
	}
}

// dragFades reports that a map drag has moved: the floating windows are
// faded and take no pointer until the release or cancel.
func (e *MapEditor) dragFades() bool {
	return e.recordDrag != nil && e.recordDrag.moved
}

// chromeFaded is the floating windows over the map drawn on their own
// transparent picture at editorDragFadeAlpha, frame, body and text alike; nil
// when no moved drag is on. The windows show no hover. Their text stays plain
// pixels: the calls it records are not kept, so the smoothed overlay does not
// draw it at full opacity.
func (e *MapEditor) chromeFaded() *image.RGBA {
	if !e.dragFades() {
		return nil
	}
	layer := image.NewRGBA(image.Rect(0, 0, e.window.X, e.window.Y))
	ok := e.pointerOK
	e.pointerOK = false
	text.Record(func() { e.drawFloating(layer) })
	e.pointerOK = ok
	scale := float64(editorDragFadeAlpha)
	k := uint32(scale * 256)
	for i := range layer.Pix {
		layer.Pix[i] = uint8(uint32(layer.Pix[i]) * k >> 8)
	}
	return layer
}

// Capture records before Viewer.step: otherwise the same primary drag pans the
// ground. One release commits one history entry; previews never touch bytes.
func (e *MapEditor) dragRecord(in Input, p image.Point, rail int) bool {
	if e.cancelledDrag {
		e.down = in.PrimaryDown
		if !in.PrimaryDown {
			e.cancelledDrag = false
		}
		return true
	}
	inside := e.onCanvas(p, rail, 0)
	if e.recordDrag == nil && !e.down && in.PrimaryDown && inside && e.editable() {
		if d, ok := e.dropPress(p); ok {
			e.recordDrag = d
			e.doc.Viewer.dragging = false
		}
	}
	if e.recordDrag == nil && !e.down && in.PrimaryDown && inside && e.editable() {
		if h, ok := e.areaPress(p); ok {
			e.recordDrag = &editorRecordDrag{record: -1, index: -1, press: p, area: h}
			e.doc.Viewer.dragging = false
		}
	}
	if e.recordDrag == nil && !e.down && in.PrimaryDown && inside && e.editable() && e.free() {
		hit := -1
		for _, i := range e.hitsAt(p) {
			if e.doc.Records[i].FixedCell {
				continue
			}
			rank := e.doc.Records[i].Kind.DragRank()
			if rank == 0 || hit >= 0 && hit == e.selected {
				continue // the selected record wins
			}
			if hit < 0 || i == e.selected || rank < e.doc.Records[hit].Kind.DragRank() {
				hit = i
			}
		}
		d, ok := e.boxPress(p, hit)
		if !ok && hit < 0 {
			hit = e.sceneryHit(p)
		}
		if ok {
			e.recordDrag = d
			e.doc.Viewer.dragging = false
		} else if hit >= 0 {
			r := e.doc.Records[hit]
			x, y, _ := e.doc.Viewer.groundCellAt(float64(p.X), float64(p.Y))
			e.recordDrag = &editorRecordDrag{kind: r.Kind, record: hit, index: r.Index, press: p, grab: image.Pt(x, y).Sub(r.Cell), cell: r.Cell, origin: r.Cell,
				group: e.selectionShown() && e.inSelection(hit)}
			e.doc.Viewer.dragging = false
		}
	}
	d := e.recordDrag
	if d == nil {
		return false
	}
	if d.area != nil {
		return e.dragArea(d, in, p, inside)
	}
	if d.drop > 0 {
		return e.dragDrop(d, in, p, inside)
	}
	e.down = in.PrimaryDown
	x, y, ok := e.doc.Viewer.groundCellAt(float64(p.X), float64(p.Y))
	cell := image.Pt(x, y).Sub(d.grab)
	if !inside || !ok || !cell.In(image.Rect(0, 0, e.doc.Width, e.doc.Height)) {
		e.cancelRecordDrag()
		return true
	}
	if d.box {
		cell = d.origin.Add(e.boxOffset(cell.Sub(d.origin)))
	}
	if math.Abs(float64(p.X-d.press.X)) > 4 || math.Abs(float64(p.Y-d.press.Y)) > 4 {
		if !d.moved && !d.group && !d.box {
			record, ok := e.draftBeforeRecord(d.record)
			if !ok {
				e.cancelRecordDrag()
				return true
			}
			if d.record = record; e.selected != record {
				e.Select(record, false)
			}
		}
		d.moved = true
	}
	d.cell = cell
	if !in.PrimaryDown {
		e.recordDrag = nil
		if d.moved && d.box {
			_ = e.moveArea(cell.Sub(d.origin))
		} else if d.moved && d.group {
			_ = e.moveSelection(cell.Sub(d.origin))
		} else if d.moved {
			ch, err := e.commandMove(recordAt{Ref: RecordRef{Kind: d.kind, Index: d.index}, Cell: cell})
			if err != nil {
				e.message = err.Error()
			} else if ch.doc != nil && d.kind == KindScenery {
				e.selectScenery(cell)
			}
		} else {
			e.selectAt(p)
		}
	}
	return true
}

// movesObjects reports a host that moves and deletes a map object, a Scenery
// record, as its area move moves the object plane.
func (e *MapEditor) movesObjects() bool {
	_, ok := Seam[InspectionAreaCopy](e.doc.Edits)
	return ok
}

// sceneryHit is the map object under p when the host moves objects, else -1.
// A press drags it only when no record a drag moves is on its cell, and the
// group selection never takes it.
func (e *MapEditor) sceneryHit(p image.Point) int {
	if !e.movesObjects() {
		return -1
	}
	for _, i := range e.hitsAt(p) {
		if e.doc.Records[i].Kind == KindScenery {
			return i
		}
	}
	return -1
}

// selectedScenery is the index of the selected map object when the host
// deletes objects, else -1.
func (e *MapEditor) selectedScenery() int {
	if !e.movesObjects() || e.catalog || e.selected < 0 || e.selected >= len(e.doc.Records) || e.doc.Records[e.selected].Kind != KindScenery {
		return -1
	}
	return e.doc.Records[e.selected].Index
}

// selectScenery selects the map object on cell: a Scenery record's index
// names its cell, so a moved object is found again by the cell it went to.
func (e *MapEditor) selectScenery(cell image.Point) {
	for i, r := range e.doc.Records {
		if r.Kind == KindScenery && r.Cell == cell {
			e.Select(i, false)
			return
		}
	}
}

// adoptPlacements takes the structure and sack layers of a viewer built over
// the edited map, keeping this viewer's camera, caches and settings.
func (v *Viewer) adoptPlacements(n *Viewer) {
	v.grid.Structures = n.grid.Structures
	v.structuresFlat, v.structuresDisplaced, v.structureCounts = n.structuresFlat, n.structuresDisplaced, n.structureCounts
	v.structureAnimFlat, v.structureAnimDisplaced = n.structureAnimFlat, n.structureAnimDisplaced
	v.structureInfo, v.planeOrder = n.structureInfo, n.planeOrder
	v.sacks = n.sacks
}
