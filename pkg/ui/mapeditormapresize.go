package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"
)

// mapResizeGrabAt is the edge or corner of the map a press at frame point p
// would grab, zero where a press does something else. The press and the
// pointer's shape both ask it.
func (e *MapEditor) mapResizeGrabAt(p image.Point, rail int) mapResizeEdge {
	if e.recordDrag != nil || !e.free() || !e.editable() || e.blocksCanvas() || e.brushActive() {
		return 0
	}
	if _, ok := e.wholeMapHost(); !ok {
		return 0
	}
	if !e.onCanvas(p, rail, mapResizeGrab) || len(e.hitsAt(p)) > 0 {
		return 0
	}
	if _, ok := e.areaHandleAt(p); ok {
		return 0
	}
	if _, ok := e.boxPress(p, -1); ok {
		return 0
	}
	return e.mapResizeEdgeAt(p)
}

// mapResizeHover is mapResizeGrabAt under the window pointer.
func (e *MapEditor) mapResizeHover() mapResizeEdge {
	if e.doc == nil || e.modMode() {
		return 0
	}
	x, y := e.doc.Viewer.windowToFrame(e.pointer.X-e.mapArea().Min.X, e.pointer.Y)
	return e.mapResizeGrabAt(image.Pt(x, y), e.doc.Viewer.cam.ViewW)
}

// mapResizeRect is the dragged map's new border in the open map's cells: the
// sides the anchor keeps stay where they are.
func (e *MapEditor) mapResizeRect(d *mapResizeDrag) image.Rectangle {
	at := image.Pt((e.doc.Width-d.width)*d.anchor.X/2, (e.doc.Height-d.height)*d.anchor.Y/2)
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(d.width, d.height))}
}

// resizeAsk is a dragged resize waiting for the answer about what it removes;
// left is the line about the script nodes it leaves, empty for none.
type resizeAsk struct {
	req   MapResize
	notes []string
	left  string
}

// releaseMapResize makes the resize a drag asked for. One that cuts a side
// and leaves something outside asks first, naming what the cut would take; a
// cut the host cannot make is told and changes nothing.
func (e *MapEditor) releaseMapResize(r MapResize) {
	rep, asks, err := e.cutOf(r)
	if err != nil {
		e.message = err.Error()
		return
	}
	if asks {
		r.Crop = true
		q := &resizeAsk{req: r}
		if rep.Flagged > 0 {
			q.left = fmt.Sprintf(e.word("editor.cropask.nodes"), rep.Flagged, e.word("editor.tool.report"))
		}
		q.notes = e.resizeCropNotes(r, rep.Removed, q.left)
		e.leave(leaveDrag | leavePick)
		e.openPrompt(editorPrompt{kind: promptResizeCrop, resize: q})
		return
	}
	e.resizeInPlace(r)
}

// resizeInPlace resizes the map and moves the view with the cells, so that
// the ground stands still on screen and only the dragged sides move. It
// reports whether the map took the size.
func (e *MapEditor) resizeInPlace(r MapResize) bool {
	w, h := e.doc.Width, e.doc.Height
	// A corner of the sides that stay, and the cells it moves by.
	at := image.Pt(w*r.Anchor.X/2, h*r.Anchor.Y/2)
	off := image.Pt((r.Width-w)*r.Anchor.X/2, (r.Height-h)*r.Anchor.Y/2)
	x0, y0 := e.doc.Viewer.cellScreenCorner(at.X, at.Y)
	if _, err := e.commandResizeMap(r); err != nil {
		e.message = err.Error()
		return false
	}
	v := e.doc.Viewer
	x1, y1 := v.cellScreenCorner(at.X+off.X, at.Y+off.Y)
	z := v.cam.DrawnZoom()
	v.cam.Hold(v.cam.X+(x1-x0)/z, v.cam.Y+(y1-y0)/z)
	return true
}

// cropKindWords are the word ids of the kinds a cut names.
var cropKindWords = map[RecordKind]string{
	KindUnit: "editor.bar.units", KindStructure: "editor.bar.structures",
	KindSack: "editor.bar.sacks", KindStock: "editor.cropask.kind.stock",
	KindAction: "editor.scripts.actions", KindCondition: "editor.scripts.conditions",
	KindTrigger: "editor.scripts.triggers", KindPlayer: "editor.bar.players",
	KindEnchantment: "editor.cast.palette", KindShopStock: "editor.cropask.kind.shopstock",
	KindInnOffer: "editor.cropask.kind.innoffer", "MusicArea": "editor.cropask.kind.musicarea",
	KindScenery: "editor.cropask.kind.scenery",
}

// cropNamed is how many records of one kind a cut names.
const cropNamed = 3

// cropName is a record as the editor names it: a script node by its script
// list row, a player or structure by its title, a spell or trap by its label,
// a unit by its name, a record with no name by its owner, else by its cell.
func (e *MapEditor) cropName(g MapResizeRecord, at map[RecordRef]int) string {
	if i, ok := at[RecordRef{g.Kind, g.Index}]; ok {
		r := e.doc.Records[i]
		switch {
		case r.Kind == KindTrigger || r.Kind == KindCondition || r.Kind == KindAction:
			return e.scriptRowText(i, 0)
		case r.Kind == KindPlayer || r.Kind == KindStructure && r.ScriptID > 0:
			return e.recordTitle(r)
		case r.Kind == KindEnchantment && !r.Spatial && g.From == image.Point{}:
			// An item recipe stands at cell 0,0; its label is not a word.
			return fmt.Sprintf(e.word("editor.cropask.recipe"), g.Index+1)
		case r.Kind == KindEnchantment && r.Label != "":
			return r.Label
		case r.Name != "":
			first, _, _ := strings.Cut(r.Name, "\n")
			return first
		case r.HostID != 0:
			host := KindStructure
			if r.Kind == KindStock {
				host = KindUnit
			}
			for _, o := range e.doc.Records {
				switch {
				case o.Kind != host || o.ScriptID != r.HostID:
				case host == KindStructure:
					return e.recordTitle(o)
				case o.Name != "":
					first, _, _ := strings.Cut(o.Name, "\n")
					return first
				}
			}
		}
	}
	if g.Cellless {
		return fmt.Sprintf(e.word("editor.cropask.record"), g.Index+1)
	}
	return fmt.Sprintf(e.word("editor.cropask.cell"), g.From.X, g.From.Y)
}

// resizeCropNotes are a line per kind of the records a cut removes, with its
// count and first names, and the line left about the nodes it leaves.
func (e *MapEditor) resizeCropNotes(r MapResize, gone []MapResizeRecord, left string) []string {
	at := e.recordIndex()
	var kinds []RecordKind
	count, names := map[RecordKind]int{}, map[RecordKind][]string{}
	for _, g := range gone {
		if !slices.Contains(kinds, g.Kind) {
			kinds = append(kinds, g.Kind)
		}
		count[g.Kind]++
		if count[g.Kind] > cropNamed {
			continue
		}
		names[g.Kind] = append(names[g.Kind], e.cropName(g, at))
	}
	head := e.word("editor.cropask.head")
	if len(gone) == 0 {
		head = e.word("editor.cropask.size")
	}
	notes := []string{fmt.Sprintf(head, r.Width, r.Height)}
	for _, k := range kinds {
		list := strings.Join(names[k], ", ")
		if more := count[k] - len(names[k]); more > 0 {
			list = fmt.Sprintf(e.word("editor.cropask.more"), list, more)
		}
		notes = append(notes, fmt.Sprintf(e.word("editor.cropask.line"), e.word(cropKindWords[k]), count[k], list))
	}
	if left != "" {
		notes = append(notes, left)
	}
	return append(notes, e.word("editor.cropask.undo"))
}

func (e *MapEditor) resizeCropSpec() popupSpec {
	return e.questionSpec(question{title: e.word("editor.cropask.title"), notes: e.prompt.resize.notes,
		buttons: []string{e.word("editor.cropask.go"), e.word("editor.button.cancel")}})
}

// resizeCropGo cuts the map the question asked about and tells of the script
// nodes it left.
func (e *MapEditor) resizeCropGo() {
	q := e.prompt.resize
	e.leave(leavePrompt)
	if e.resizeInPlace(q.req) && q.left != "" {
		e.message = q.left
	}
}
