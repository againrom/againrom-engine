package ui

import (
	"bytes"
	"image"
	"reflect"
	"slices"
	"sync"
	"time"
	"unsafe"

	"againrom/pkg/words"
)

// windowStamp names everything a window's description is built from: the
// source every list and window reads, the faces, and a digest of the
// editor's own state. Two equal stamps describe one window.
type windowStamp struct {
	listSource
	title, body, card *editorFace
	state             uint64
	// due is that the pause a typed unit draft waits for has passed.
	due    bool
	resize bool
	// fresh sets apart the stamps of a host that names no source: such a
	// window is kept only while the stamp is held.
	fresh uint64
}

// stateOutside are the editor's fields outside a window's state digest.
var stateOutside = map[string]bool{
	// Named by the stamp's source and faces.
	"doc": true, "docSeen": true, "mapShown": true, "docGen": true, "font": true, "body": true, "cardFont": true,
	// The keeps and the pictures drawn from the windows.
	"hitKeep": true, "listKeep": true, "windows": true, "strips": true, "framePictures": true, "fills": true,
	"worldMapScaled": true, "worldMapStepAt": true, "pointsFrame": true, "windowText": true, "keptMarks": true,
	"textOverlay": true, "textLayers": true, "textCaptured": true, "textKept": true, "graphKept": true,
	"graphBuilds": true, "wrapKept": true, "barRects": true, "edges": true, "chromeWindows": true, "chromeSettled": true, "chromeParted": true, "labels": true, "labelArts": true,
	"chromePool": true, "chromeGen": true, "chromeStep": true, "chromeScratch": true, "chromeUploadedGen": true,
	"chromeUploadedTo": true, "chromeObj": true, "chromeCanvasFrames": true, "chromePartFrames": true,
	"chromeComposes": true, "chromeImage": true, "canvasMoved": true, "graphAt": true, "graphFrom": true, "passInk": true, "deferSaves": true,
	// The pointer and the press, which the painter reads.
	"pointer": true, "pointerOK": true, "hoverCell": true, "hoverOK": true, "buttonPress": true, "tip": true,
	"scroll": true, "press": true, "down": true, "moved": true, "uiDown": true, "clicks": true,
	"pressDouble": true, "cursorShape": true, "dragFrom": true, "objectWheel": true, "listWheel": true,
	"placementKey": true, "placementDoc": true, "placementView": true, "placementErr": true,
	"dragCheckKey": true, "dragCheckDoc": true, "dragCheck": true,
	// Read in part by windowState.
	"brush": true, "tree": true, "openMaps": true, "mcp": true,
}

// stateFields are the indices of the editor's fields inside the digest. A
// field a struct gains is in it until stateOutside names it.
var stateFields = sync.OnceValue(func() [][]int {
	var out [][]int
	for _, f := range reflect.VisibleFields(reflect.TypeFor[MapEditor]()) {
		if f.Anonymous || stateOutside[f.Name] {
			continue
		}
		if f.Type != reflect.TypeFor[objectEdit]() {
			out = append(out, f.Index)
			continue
		}
		// The shown fields, a page's thousands of values, are compared with
		// the ones last seen (fieldsKeep).
		for i := range f.Type.NumField() {
			if f.Type.Field(i).Name != "fields" {
				out = append(out, append(slices.Clone(f.Index), i))
			}
		}
	}
	return out
})

// fieldsKeep numbers the shown fields: a new number when one is written,
// added or replaced. It keeps a copy to compare with, so the text a field
// named stays alive and no other text takes its address. The host fills a
// field's maps as rows show; nothing else is written inside a field.
type fieldsKeep struct {
	held []InspectionField
	maps int
	gen  uint64
}

func (k *fieldsKeep) generation(fields []InspectionField) uint64 {
	maps := 0
	for i := range fields {
		f := &fields[i]
		maps += len(f.Icons) + len(f.IconNotes) + len(f.Variations) + len(f.Marks) + len(f.Captions) + len(f.Langs) + len(f.ChoiceRows)
	}
	if maps != k.maps || !bytes.Equal(fieldMemory(k.held), fieldMemory(fields)) {
		k.held, k.maps = slices.Clone(fields), maps
		k.gen++
	}
	return k.gen
}

func fieldMemory(f []InspectionField) []byte {
	if len(f) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&f[0])), len(f)*int(unsafe.Sizeof(f[0])))
}

// windowState is the digest of the editor's own state a window shows.
func (e *MapEditor) windowState() uint64 {
	d := chromeDigest{key: digestSeed, state: true}
	v := reflect.ValueOf(e).Elem()
	for _, i := range stateFields() {
		d.value(v.FieldByIndex(i), 0)
	}
	d.mix(e.windows.fields.generation(e.obj.fields))
	b := e.brush
	b.hover, b.hovered, b.stroke, b.set = image.Point{}, false, nil, nil
	d.value(reflect.ValueOf(&b).Elem(), 0)
	t := &e.tree
	d.value(reflect.ValueOf(&t.closed).Elem(), 0)
	d.str(t.search)
	d.str(t.followed)
	d.str(t.last)
	d.flag(t.typing)
	d.flag(t.entry)
	d.mix(uint64(t.sync))
	d.mix(uint64(t.window))
	if m := t.model; m != nil {
		d.mix(uint64(m.top))
		d.mix(uint64(m.sel))
		d.mix(uint64(m.window))
	}
	for _, m := range e.openMaps {
		d.mix(ptrKey(m))
		d.mix(ptrKey(m.doc))
		if m.doc != nil {
			d.str(m.doc.Source)
		}
	}
	d.str(e.mcp.last)
	d.str(e.mcp.connection)
	d.flag(e.mcp.gone)
	if e.dragCard != 0 {
		d.value(reflect.ValueOf(e.pointer), 0)
	}
	return d.key
}

func (e *MapEditor) windowStampNow() windowStamp {
	var host any
	if e.doc != nil {
		host = e.doc.Edits
	}
	if _, ok := Seam[ModWindowHost](host); !ok && e.modHost != nil && e.windowRules().scope != nil {
		host = e.modHost()
	}
	s := windowStamp{listSource: e.listSource(host, false), title: e.font, body: e.bodyFont(), card: e.cardFont,
		state: e.windowState(), due: e.unitDraftDue(time.Now()), resize: popupResizeEnabled}
	if s.stamp == nil {
		e.windows.fresh++
		s.fresh = e.windows.fresh
	}
	return s
}

// keptWindow is a window's description as built last, laid out.
type keptWindow struct {
	stamp windowStamp
	held  bool
	spec  popupSpec
	links []int
	ok    bool
}

// windowKeep holds the windows' descriptions between questions, by their row
// of the placement store, and the stamp of the state while no input can
// change it.
type windowKeep struct {
	still  bool // nothing changes the state now, so one stamp answers
	known  bool
	stamp  windowStamp
	fresh  uint64
	fields fieldsKeep
	kept   [popCount]keptWindow
	builds int // the descriptions built, for the tests that count them
}

// holdWindows asks for the state once until the returned function runs. A
// build in between drops the held stamp, as it may write the state.
func (e *MapEditor) holdWindows(on bool) func() {
	k := &e.windows
	was := k.still
	if on && !was {
		k.still, k.known = true, false
	}
	return func() { k.still, k.known = was, k.known && was }
}

func (e *MapEditor) windowStampHeld() windowStamp {
	k := &e.windows
	if k.still && k.known {
		return k.stamp
	}
	k.stamp, k.known = e.windowStampNow(), true
	return k.stamp
}

// keptSpec is the description of window id: the one kept while the stamp it
// was built under holds, else build's, laid out. A build settles what the
// window reads (its scroll, its rows' fields), so the stamp is taken again
// after it.
func (e *MapEditor) keptSpec(id editorPopupID, build func() (popupSpec, []int, bool)) (popupSpec, []int, bool) {
	k := &e.windows.kept[id]
	if k.held && k.stamp == e.windowStampHeld() {
		k.follow(e.graphAt)
		return k.spec, k.links, k.ok
	}
	s, links, ok := build()
	if ok {
		e.windows.builds++
		s.lay(e.font, e.bodyFont())
	}
	e.windows.known = false
	*k = keptWindow{stamp: e.windowStampHeld(), held: true, spec: s, links: links, ok: ok}
	return s, links, ok
}

// follow stands the kept window's scrolling canvas at sheet point at: its
// view alone is laid out again.
func (k *keptWindow) follow(at image.Point) {
	c := k.spec.Canvas
	if c == nil || !c.Scrolls || c.At == at || k.spec.laid == nil {
		return
	}
	was := k.spec.laid
	l := &laidWindow{title: was.title, body: was.body, layout: was.layout}
	window := *was.layout.Window
	fit := window.Canvas.scrolledTo(at)
	window.Canvas = fit
	l.layout.Window = &window
	l.layout.showCanvas(fit)
	k.spec.Canvas = c.scrolledTo(at)
	k.spec.laid = l
	l.spec = k.spec
}

// The strips kept: the top bar, the docked toolbar, the status strip, the
// search bar and the minimised side panels.
const (
	stripTop = iota
	stripToolbar
	stripStatus
	stripSearch
	stripPanels
)

// stripKey names all a strip of the window's edge is laid out from.
type stripKey struct {
	bounds     image.Rectangle
	text, help string
	font, body *editorFace
	book       words.Book
	encoder    int
	tools      int
}

// keptStrip is a strip's description and layout, held by the value of what
// it shows.
type keptStrip struct {
	key  stripKey
	spec popupSpec
}

// stripSpecOf is strip k's description as last built, or build's when what it
// shows changed.
func (e *MapEditor) stripSpecOf(k *keptStrip, bounds image.Rectangle, text, help string, build func() popupSpec) popupSpec {
	key := stripKey{bounds: bounds, text: text, help: help, font: e.font, body: e.bodyFont(), book: e.editorBook(),
		encoder: e.hostTextSets, tools: len(toolButtons)}
	if k.spec.laid == nil || k.key != key {
		s := build()
		s.lay(e.font, e.bodyFont())
		*k = keptStrip{key: key, spec: s}
	}
	return k.spec
}

// barLayoutOf is a bar strip's kept layout with cells of its own: the frame
// writes their states.
func barLayoutOf(s popupSpec) popupLayout {
	l := s.laid.layout
	l.Bar.Cells = slices.Clone(l.Bar.Cells)
	return l
}
