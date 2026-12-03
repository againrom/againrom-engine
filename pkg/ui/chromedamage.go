package ui

import (
	"image"
	"reflect"
	"slices"

	"againrom/pkg/render/text"
	"againrom/pkg/render/textsmooth"
)

// chromeObject is what the last composition drew of an object window that
// shows a canvas, so a frame where only the canvas moved draws the view alone.
type chromeObject struct {
	valid     bool
	gen       uint64
	spec      popupSpec
	rect      image.Rectangle
	view, bar image.Rectangle
	legend    []image.Rectangle
	marks     []canvasMark
	tip       int
	pointer   image.Point
	pointerOK bool
	tipDrawn  bool
	encoder   int    // how many host text encoders were set
	calls     [2]int // the span of the recorded calls the canvas view drew
}

// noteObject notes the object window just drawn as the last composition's.
func (e *MapEditor) noteObject(s popupSpec) {
	e.chromeObj = chromeObject{}
	if s.Canvas == nil || len(e.tip.windows) == 0 {
		return
	}
	w := e.tip.windows[len(e.tip.windows)-1]
	spec := e.chromeSpecKey(s)
	e.chromeObj = chromeObject{valid: true, spec: spec, rect: w.layout.Rect, view: w.layout.Canvas, bar: w.layout.CanvasBar,
		legend: slices.Clone(w.layout.CanvasLegend), marks: slices.Clone(s.Canvas.Legend), tip: len(e.tip.windows) - 1,
		pointer: e.pointer, pointerOK: e.pointerOK, calls: canvasSpan, encoder: e.hostTextSets}
}

// SetChromeRegions lets the chrome be composed in the region that changed
// (the default) or, with false, always whole.
func (e *MapEditor) SetChromeRegions(on bool) { e.chromeWhole = !on }

// chromeCanvas draws the moved graph canvas into the settled chrome and
// settles the view's text alone. It answers false, the chrome untouched,
// when anything else may differ from the settled composition.
func (e *MapEditor) chromeCanvas() (pic, blit *image.RGBA, calls, kept []text.DrawCall, step chromeStep, ok bool) {
	c, o := &e.chromeSettled, &e.chromeObj
	if e.chromeWhole || !e.textSmoothingEnabled || e.dragFades() || c.pic == nil || !o.valid || o.gen != c.gen || o.tipDrawn ||
		c.pic.Rect != image.Rect(0, 0, e.window.X, e.window.Y) || !e.graphShown() || e.message != "" || e.chromeOverCanvas() {
		return
	}
	s, _, shown := e.objectSpec()
	if !shown || s.Canvas == nil {
		return
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	area := l.Canvas.Union(l.CanvasBar)
	over := func(p image.Point) bool {
		return !image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))}.Intersect(area).Empty()
	}
	if l.Canvas.Empty() || l.Rect != o.rect || l.Canvas != o.view || l.CanvasBar != o.bar || !slices.Equal(l.CanvasLegend, o.legend) ||
		!slices.Equal(s.Canvas.Legend, o.marks) || (e.pointerOK && !over(e.pointer)) || (o.pointerOK && !over(o.pointer)) {
		return
	}
	if !reflect.DeepEqual(e.chromeSpecKey(s), o.spec) || o.encoder != e.hostTextSets || o.tip >= len(e.tip.windows) {
		return
	}
	// The view's own text is the span the whole composition recorded; no
	// text drawn after it may reach the view.
	a, b := o.calls[0], o.calls[1]
	if a < 0 || b < a || b > len(c.calls) {
		return
	}
	for _, call := range c.calls[b:] {
		if r := textsmooth.Extent(call); !r.Intersect(l.Canvas).Empty() {
			return
		}
	}
	drawn := text.Record(func() {
		drawCanvasView(c.pic.SubImage(l.Canvas).(*image.RGBA), e.bodyFont(), s.Canvas, l, editorPopupInk, e.pointer, e.pointerOK, &e.buttonPress)
	})
	if !l.CanvasBar.Empty() {
		drawCanvasBar(c.pic.SubImage(l.CanvasBar).(*image.RGBA), nil, s.Canvas, l, e.pointer, e.pointerOK)
	}
	calls = make([]text.DrawCall, 0, len(c.calls)-(b-a)+len(drawn))
	calls = append(calls, c.calls[:a]...)
	calls = append(calls, drawn...)
	calls = append(calls, c.calls[b:]...)
	grown, hashes, grew := textsmooth.Grow(c.settled, calls, area)
	if !grew {
		e.dropSettled()
		return
	}
	settled, within := textsmooth.Resettle(c.settled, calls, hashes, c.pic, grown)
	copyRect(c.blit, c.pic, grown)
	textsmooth.Erase(c.blit, within)
	from := c.gen
	e.chromeGen++
	*c = chromeSettled{pic: c.pic, blit: c.blit, calls: calls, kept: text.MarkErased(settled.Kept()), settled: settled, gen: e.chromeGen}
	e.tip.windows[o.tip] = tipWindow{s, l}
	e.chromeCanvasFrames++
	o.calls = [2]int{a, a + len(drawn)}
	o.pointer, o.pointerOK, o.gen = e.pointer, e.pointerOK, c.gen
	return c.pic, c.blit, calls, c.kept, chromeStep{gen: c.gen, from: from, dirty: grown}, true
}

// chromeOverCanvas reports a part drawn after the object window that may
// lie over its canvas.
func (e *MapEditor) chromeOverCanvas() bool {
	if _, open := e.openMenuEntry(); open {
		return true
	}
	for _, open := range []func() (dropdown, bool){e.openDropdown, e.promptDropdown, e.placeOwnerDropdown} {
		if d, ok := open(); ok && d.Open {
			return true
		}
	}
	if e.carry != nil && e.carry.moved || e.buttonPress.latch.Holds() || e.buttonPress.capturing {
		return true
	}
	if k := e.tip.clock.key; k != "" && e.tip.clock.visible(k) {
		return true
	}
	if stack := e.popupStack(); stack[1] != popObject {
		if _, ok := e.listSpec(); ok {
			return true
		}
	}
	return false
}

// ChromeWitness is the last drawn chrome and its text, as the window shows it.
type ChromeWitness struct {
	Pic, Blit, Text *image.RGBA
	Kept            []text.DrawCall
	// Canvas counts the frames the graph canvas alone was drawn, Part the frames
	// settled in a region.
	Canvas, Part int
}

// ChromeWitness copies what the last drawn frame holds of the chrome.
func (e *MapEditor) ChromeWitness() ChromeWitness {
	c := &e.chromeSettled
	var w ChromeWitness
	clone := func(p *image.RGBA) *image.RGBA {
		if p == nil {
			return nil
		}
		q := *p
		q.Pix = slices.Clone(p.Pix)
		return &q
	}
	w.Pic, w.Blit, w.Text = clone(c.pic), clone(c.blit), clone(e.textOverlay.buf)
	w.Kept = slices.Clone(c.kept)
	w.Canvas, w.Part = e.chromeCanvasFrames, e.chromePartFrames
	return w
}

// canvasSpan is the span of recorded calls the last canvas view drew.
var canvasSpan = [2]int{-1, -1}

// specKeep holds the object and list specs within one composition, which no
// event can interrupt, so each is built once.
type specKeep struct {
	on, set bool
	s       popupSpec
	links   []int
	ok      bool
	list    popupSpec
	listOK  bool
	listSet bool
}

// chromeSpecKey is s without its canvas and the edit fields' encoders (a
// function never equals another): what two compositions must share.
func (e *MapEditor) chromeSpecKey(s popupSpec) popupSpec {
	s.Canvas = nil
	s.Rows = slices.Clone(s.Rows)
	for i := range s.Rows {
		if v := s.Rows[i].Edit; v != nil {
			c := *v
			c.encode = nil
			s.Rows[i].Edit = &c
		}
	}
	return s
}
