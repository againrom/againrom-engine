package ui

import (
	"bytes"
	"image"
	"reflect"
	"slices"
	"sync"
	"time"
	"unsafe"
)

// stripShown is all a strip of the window's edge is laid out from beside
// the faces and the book: the values its description depends on.
type stripShown struct {
	bounds     image.Rectangle
	text, help string
	tools      int
}

// windowReads is what one kept window is built from beside the faces. The
// zero value reads the whole of the editor's state.
type windowReads struct {
	list  string      // the kind of a list window
	strip *stripShown // a strip, which reads no state and no host
}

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
	// A list's kind, its picker, its standing but for its scroll and layer,
	// and the room it stands in.
	list         string
	model        *Picker
	place        popupStanding
	bounds, room image.Rectangle
	strip        stripShown // a strip's own values
}

// stateOutside are the editor's fields outside a window's state digest.
var stateOutside = map[string]bool{
	// Named by the stamp's source and faces.
	"doc": true, "docSeen": true, "mapShown": true, "docGen": true, "font": true, "body": true, "cardFont": true, "gameHost": true,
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
	"mapClicks": true, "mapDouble": true, "mapCtrl": true, "rightHeld": true,
	"pressDouble": true, "cursorShape": true, "dragFrom": true, "objectWheel": true, "listWheel": true,
	"placementKey": true, "placementDoc": true, "placementView": true, "placementErr": true,
	"dragCheckKey": true, "dragCheckDoc": true, "dragCheck": true,
	// Read in part by windowState.
	"brush": true, "tree": true, "openMaps": true, "mcp": true,
	// The other mode, waiting unseen.
	"treeApart": true, "treeOfMod": true, "mapKept": true, "modTopKept": true,
}

// listOutside are the fields a list's digest leaves out beside stateOutside.
var listOutside = map[string]bool{
	// The list's picker, named by the stamp; its rows are what a build answers.
	"model": true, "modelKey": true, "modelSync": true,
	// Read in part by windowState; the stamp names the list's own place.
	"places": true, "place": true, "relations": true, "selection": true,
	// A drag or a scroll of something else, which no list shows.
	"recordDrag": true, "mapResizeDrag": true, "cancelledDrag": true,
	"drag": true, "dragEdge": true, "dragCard": true, "carry": true,
	"objectTop": true, "graphHeld": true, "modNotesTop": true, "modNotesMore": true,
}

// stateFields are the indices of the editor's fields inside the digest. A
// field a struct gains is in it until stateOutside names it. listFields are
// a list's.
var stateFields = sync.OnceValue(func() [][]int { return fieldIndexes(nil) })
var listFields = sync.OnceValue(func() [][]int { return fieldIndexes(listOutside) })

// fieldIndexes are the fields neither stateOutside nor extra names. A name in
// extra that is no field panics.
func fieldIndexes(extra map[string]bool) [][]int {
	var out [][]int
	names := map[string]bool{}
	for _, f := range reflect.VisibleFields(reflect.TypeFor[MapEditor]()) {
		names[f.Name] = true
		if f.Anonymous || stateOutside[f.Name] || extra[f.Name] {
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
	for name := range extra {
		if !names[name] {
			panic("editor exclusion names no field: " + name)
		}
	}
	return out
}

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
		maps += len(f.Icons) + len(f.IconNotes) + len(f.SpeakerNotes) + len(f.Variations) + len(f.Marks) + len(f.Captions) + len(f.Langs) + len(f.ChoiceRows)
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

// windowState is the digest of the editor's own state a window shows. A list
// leaves out where it is scrolled to, which its keep follows, and the pictures
// its cells fill in as they show.
func (e *MapEditor) windowState(list bool) uint64 {
	d := chromeDigest{key: digestSeed, state: true}
	v := reflect.ValueOf(e).Elem()
	fields := stateFields()
	if list {
		fields = listFields()
	}
	for _, i := range fields {
		d.value(v.FieldByIndex(i), 0)
	}
	if list {
		report, place, relations, selection := e.places[popReport], e.place, e.relations, e.selection
		place.top, place.brushTop, place.icons, place.ownOf = 0, 0, nil, nil
		relations.top = 0
		selection.marquee = nil
		d.value(reflect.ValueOf(&report).Elem(), 0)
		d.value(reflect.ValueOf(&place).Elem(), 0)
		d.value(reflect.ValueOf(&relations).Elem(), 0)
		d.value(reflect.ValueOf(&selection).Elem(), 0)
	}
	d.mix(e.windows.fields.generation(e.obj.fields))
	b := e.brush
	b.hover, b.hovered, b.stroke, b.set = image.Point{}, false, nil, nil
	if list {
		b.forest.top, b.variantTop = 0, 0
		b.forest.icons, b.variantIcons = nil, nil
	}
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
	if !list && e.dragCard != 0 {
		d.value(reflect.ValueOf(e.pointer), 0)
	}
	return d.key
}

// listStampSource is the host source a list of kind reads.
func (e *MapEditor) listStampSource(kind string) listSource {
	var host any
	if kind == "catalog" || kind == "recent" {
		host = e.modEdits()
	} else if e.doc != nil {
		host = e.doc.Edits
	}
	return e.listSource(host, kind == "panel")
}

// windowStampNow is the one maker of a window's stamp. A list is kept while
// its host names no source too; the Map panel then digests what it shows.
func (e *MapEditor) windowStampNow(r windowReads) windowStamp {
	if r.strip != nil {
		return windowStamp{listSource: listSource{book: e.editorBook(), encoder: e.hostTextSets},
			title: e.font, body: e.bodyFont(), strip: *r.strip}
	}
	if r.list != "" {
		src := e.listStampSource(r.list)
		s := windowStamp{listSource: src, title: e.font, body: e.bodyFont(), list: r.list,
			model: e.model, bounds: e.popupBounds(), room: e.mapArea(), resize: popupResizeEnabled}
		s.place = e.places[popList]
		s.place.page, s.place.layer = 0, 0
		s.state = e.windowState(true)
		if r.list == "panel" && src.stamp == nil {
			if p, ok := e.mapPanel(); ok {
				var d chromeDigest
				s.state = d.sum(s.state, p.MapFacts(), e.panelFindings())
			}
		}
		return s
	}
	var host any
	if e.doc != nil {
		host = e.doc.Edits
	}
	if _, ok := Seam[ModWindowHost](host); !ok && e.modHost != nil && e.windowRules().scope != nil {
		host = e.modHost()
	}
	s := windowStamp{listSource: e.listSource(host, false), title: e.font, body: e.bodyFont(), card: e.cardFont,
		state: e.windowState(false), due: e.unitDraftDue(time.Now()), resize: popupResizeEnabled}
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
	still     bool // nothing changes the state now, so one stamp answers
	known     bool
	stamp     windowStamp
	listKnown bool
	listStamp windowStamp
	fresh     uint64
	fields    fieldsKeep
	kept      [popCount]keptWindow
	builds    int // the descriptions built, for the tests that count them
}

// holdWindows asks for the state once until the returned function runs. A
// build in between drops the held stamps, as it may write the state.
func (e *MapEditor) holdWindows(on bool) func() {
	k := &e.windows
	was := k.still
	if on && !was {
		k.still, k.known, k.listKnown = true, false, false
	}
	return func() { k.still, k.known, k.listKnown = was, k.known && was, k.listKnown && was }
}

// windowStampHeld is the stamp of windows reading r, held while the state
// cannot change. A strip is never held: it reads no state and no host.
func (e *MapEditor) windowStampHeld(r windowReads) windowStamp {
	if r.strip != nil {
		return e.windowStampNow(r)
	}
	k := &e.windows
	if r.list != "" {
		if k.still && k.listKnown {
			return k.listStamp
		}
		k.listStamp, k.listKnown = e.windowStampNow(r), true
		return k.listStamp
	}
	if k.still && k.known {
		return k.stamp
	}
	k.stamp, k.known = e.windowStampNow(r), true
	return k.stamp
}

// keep is the one keep of a window's description: the one in k, brought to its
// scroll by follow, while the stamp it was built under holds, else build's,
// laid out. A build settles what the window reads (its scroll, its rows'
// fields), so the stamp is taken again after it; a strip's writes nothing.
func (e *MapEditor) keep(k *keptWindow, r windowReads, follow func(), build func() (popupSpec, []int, bool)) (popupSpec, []int, bool) {
	if k.held && k.stamp == e.windowStampHeld(r) {
		follow()
		return k.spec, k.links, k.ok
	}
	s, links, ok := build()
	if ok {
		s.lay(e.font, e.bodyFont())
	}
	if r.strip == nil {
		e.windows.known, e.windows.listKnown = false, false
	}
	*k = keptWindow{stamp: e.windowStampHeld(r), held: true, spec: s, links: links, ok: ok}
	return s, links, ok
}

// keptSpec is the kept description of window id.
func (e *MapEditor) keptSpec(id editorPopupID, build func() (popupSpec, []int, bool)) (popupSpec, []int, bool) {
	k := &e.windows.kept[id]
	return e.keep(k, windowReads{}, func() { k.follow(e.graphAt) }, func() (popupSpec, []int, bool) {
		s, links, ok := build()
		if ok {
			e.windows.builds++
		}
		return s, links, ok
	})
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
// search bar, the home row and the minimised side panels.
const (
	stripTop = iota
	stripToolbar
	stripStatus
	stripSearch
	stripHome
	stripPanels
)

// stripSpecOf is strip k's description as last built, or build's when what it
// shows changed.
func (e *MapEditor) stripSpecOf(k *keptWindow, bounds image.Rectangle, text, help string, build func() popupSpec) popupSpec {
	r := windowReads{strip: &stripShown{bounds: bounds, text: text, help: help, tools: len(toolButtons)}}
	s, _, _ := e.keep(k, r, func() {}, func() (popupSpec, []int, bool) {
		return build(), nil, true
	})
	return s
}

// barLayoutOf is a bar strip's kept layout with cells of its own: the frame
// writes their states.
func barLayoutOf(s popupSpec) popupLayout {
	l := s.laid.layout
	l.Bar.Cells = slices.Clone(l.Bar.Cells)
	return l
}
