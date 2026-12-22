package ui

import (
	"image"
	"slices"

	"againrom/pkg/render/text"
	"againrom/pkg/render/textsmooth"
)

// pointerAsk is one question a painter asked of the pointer, and the answer
// it drew: whether the pointer is in a rectangle, or what of finds there.
type pointerAsk struct {
	in      image.Rectangle
	of      func(image.Point) int
	none    int
	drawn   int
	drawnIn bool
}

// pointerAsks collects the questions while a part of the chrome is drawn. A
// part whose questions all have the answers it drew draws the same picture
// again, wherever the pointer went.
var pointerAsks struct {
	on   bool
	made []pointerAsk
}

// canvasAsks is the span of questions the last canvas view and its bar asked.
var canvasAsks = [2]int{-1, -1}

// pointerIn reports a shown pointer in r. A chrome painter asks the pointer
// through it or pointerFinds alone.
func pointerIn(p image.Point, ok bool, r image.Rectangle) bool {
	in := ok && p.In(r)
	if pointerAsks.on {
		pointerAsks.made = append(pointerAsks.made, pointerAsk{in: r, drawnIn: in})
	}
	return in
}

// pointerFinds is what of finds under a shown pointer, none without one.
func pointerFinds(p image.Point, ok bool, none int, of func(image.Point) int) int {
	at := none
	if ok {
		at = of(p)
	}
	if pointerAsks.on {
		pointerAsks.made = append(pointerAsks.made, pointerAsk{of: of, none: none, drawn: at})
	}
	return at
}

// askedBy draws and answers the questions its painters asked.
func askedBy(draw func()) []pointerAsk {
	was := pointerAsks
	pointerAsks.on, pointerAsks.made = true, nil
	draw()
	made := pointerAsks.made
	pointerAsks = was
	return made
}

func (a *pointerAsk) same(p image.Point, ok bool) bool {
	if a.of == nil {
		return (ok && p.In(a.in)) == a.drawnIn
	}
	at := a.none
	if ok {
		at = a.of(p)
	}
	return at == a.drawn
}

// chromePart is what the settled chrome holds of one layer: the digests it
// was drawn from, its questions of the pointer, and its spans of the text
// calls, the noted windows and the tip's windows.
type chromePart struct {
	key, picture uint64
	rect         image.Rectangle
	paints       image.Rectangle // everything the layer painted
	empty        bool
	asks         []pointerAsk
	canvas       [2]int // the canvas view's span of asks
	calls        [2]int
	windows      [2]int
	tips         [2]int
}

// chromeParted is the settled chrome by its layers, true of generation gen.
type chromeParted struct {
	gen   uint64
	state uint64
	parts []chromePart
}

// region is what the layer paints, whole for one that does not tell.
func (l *chromeLayer) region(window image.Point) image.Rectangle {
	switch {
	case !l.rect.Empty():
		return l.rect
	case l.draw == nil:
		return image.Rectangle{}
	case l.over != nil:
		return l.over()
	}
	return image.Rectangle{Max: window}
}

// drawParts draws the layers in order and answers what each drew.
func (e *MapEditor) drawParts(pic *image.RGBA, layers []chromeLayer) []chromePart {
	parts := make([]chromePart, len(layers))
	for i := range layers {
		l := &layers[i]
		p := &parts[i]
		p.key, p.picture, p.rect, p.paints = l.key, l.picture, l.rect, l.region(e.window)
		p.empty = p.paints.Empty()
		p.calls[0], p.windows[0], p.tips[0] = text.CapturedLen(), len(e.chromeWindows), len(e.tip.windows)
		if l.draw != nil {
			canvasAsks = [2]int{}
			p.asks = askedBy(func() { l.draw(pic) })
			p.canvas = canvasAsks
		}
		p.calls[1], p.windows[1], p.tips[1] = text.CapturedLen(), len(e.chromeWindows), len(e.tip.windows)
	}
	return parts
}

// chromeChanged are the layers that draw other than the settled chrome
// holds, by index, and whether only the object window's canvas picture is
// other. It answers false when the chrome's own state changed.
func (e *MapEditor) chromeChanged(layers []chromeLayer, state uint64) (changed []int, picture, ok bool) {
	k := &e.chromeParted
	if e.chromeSettled.pic == nil || k.gen != e.chromeSettled.gen || k.state != state || len(k.parts) != len(layers) {
		return nil, false, false
	}
	picture = true
	for i := range layers {
		l, p := &layers[i], &k.parts[i]
		lit := slices.ContainsFunc(p.asks, func(a pointerAsk) bool { return !a.same(e.pointer, e.pointerOK) })
		if l.key == p.key && l.picture == p.picture && !lit {
			continue
		}
		if p.empty && l.region(e.window).Empty() {
			// It drew nothing and draws nothing.
			p.key, p.picture = l.key, l.picture
			continue
		}
		changed = append(changed, i)
		picture = picture && l.key == p.key && !lit
	}
	return changed, picture, true
}

// chromeRedraw draws the changed windows alone over the settled chrome and
// settles each in its own region. It answers false, with nothing drawn, when
// a changed layer is no window that stood there before, or when a later
// layer lies over it; and false with the settled chrome dropped when its
// text cannot be settled there.
func (e *MapEditor) chromeRedraw(layers []chromeLayer, changed []int) (chromeStep, bool) {
	c, k := &e.chromeSettled, &e.chromeParted
	if e.chromeWhole || c.pic.Rect != image.Rect(0, 0, e.window.X, e.window.Y) {
		return chromeStep{}, false
	}
	for _, i := range changed {
		l, p := &layers[i], &k.parts[i]
		if l.draw == nil || l.rect.Empty() || l.rect != p.rect || !l.rect.In(c.pic.Rect) || p.calls[1] > len(c.calls) ||
			p.windows[1] > len(e.chromeWindows) || p.tips[1] > len(e.tip.windows) {
			return chromeStep{}, false
		}
		for j := i + 1; j < len(layers); j++ {
			if layers[j].region(e.window).Overlaps(l.rect) {
				return chromeStep{}, false
			}
		}
	}
	step := chromeStep{from: c.gen}
	before := e.chromeTake(c.pic.Rect)
	defer e.chromeRelease(before)
	for _, i := range changed {
		l, p := &layers[i], &k.parts[i]
		copyRect(before, c.pic, l.rect)
		// The layer notes its windows where the whole composition did.
		windows, tips := e.chromeWindows, e.tip.windows
		e.chromeWindows, e.tip.windows = slices.Clone(windows[:p.windows[0]]), slices.Clone(tips[:p.tips[0]])
		var part []chromePart
		drawn := text.RecordStream(func() { part = e.drawParts(c.pic, layers[i:i+1]) })
		noted := e.chromeWindows[p.windows[0]:]
		fits := len(noted) == p.windows[1]-p.windows[0] && len(e.tip.windows) == p.tips[1]
		for n := range noted {
			noted[n].Text += p.calls[0]
		}
		e.chromeWindows, e.tip.windows = windows, tips
		if !fits {
			e.dropSettled()
			return chromeStep{}, false
		}
		copy(e.chromeWindows[p.windows[0]:], noted)
		region := diffRect(before.SubImage(l.rect).(*image.RGBA), c.pic.SubImage(l.rect).(*image.RGBA))
		span := p.calls
		p.key, p.picture, p.asks, p.canvas = l.key, l.picture, part[0].asks, part[0].canvas
		object := e.chromeObj
		if l.window != nil {
			// The splice moves the canvas's span only when another layer drew it.
			e.chromeObj.valid = false
			object.calls = [2]int{object.calls[0] + span[0], object.calls[1] + span[0]}
		}
		dirty, ok := e.chromeSplice(i, span, drawn, region)
		if l.window != nil {
			e.chromeObj = object
		}
		if !ok {
			return chromeStep{}, false
		}
		step.dirty = step.dirty.Union(dirty)
	}
	if step.dirty.Empty() {
		// Every window drew what it had drawn.
		e.chromeObj.gen = c.gen
		return chromeStep{gen: c.gen}, true
	}
	if len(changed) > 1 {
		step.dirty = textsmooth.Whole(c.calls, step.dirty)
	}
	e.chromePartFrames++
	e.chromeAdvance(&step)
	return step, true
}

// chromeRegion composes the settled chrome again in the rectangle the changed
// layers paint or painted: the layers that reach into it are drawn again, in
// order, and the others keep what they drew. object is the object window's
// layer. It answers false when the chrome must be composed whole: a held
// button is drawn over every layer.
func (e *MapEditor) chromeRegion(layers []chromeLayer, changed []int, object int) (chromeStep, bool) {
	c, k := &e.chromeSettled, &e.chromeParted
	window := image.Rectangle{Max: e.window}
	if e.chromeWhole || c.pic.Rect != window || len(c.settled.Hashes) != len(c.calls) || !layers[len(layers)-1].region(e.window).Empty() {
		return chromeStep{}, false
	}
	var area image.Rectangle
	for _, i := range changed {
		area = area.Union(k.parts[i].paints).Union(layers[i].region(e.window))
	}
	area = area.Intersect(window)
	pic := e.chromeTake(window)
	defer e.chromeRelease(pic)
	clearRect(pic, area)
	parts := make([]chromePart, len(layers))
	windows, tips, was := e.chromeWindows, e.tip.windows, e.chromeObj
	e.chromeWindows, e.tip.windows, e.chromeObj = nil, nil, chromeObject{}
	calls, hashes := make([]text.DrawCall, 0, len(c.calls)), make([]uint64, 0, len(c.calls))
	for i := range layers {
		from := [3]int{len(calls), len(e.chromeWindows), len(e.tip.windows)}
		if p := &k.parts[i]; !slices.Contains(changed, i) && p.paints.Intersect(area).Empty() {
			parts[i] = *p
			calls, hashes = append(calls, c.calls[p.calls[0]:p.calls[1]]...), append(hashes, c.settled.Hashes[p.calls[0]:p.calls[1]]...)
			for _, w := range windows[p.windows[0]:p.windows[1]] {
				w.Text += from[0] - p.calls[0]
				e.chromeWindows = append(e.chromeWindows, w)
			}
			n := from[2] + p.tips[1] - p.tips[0]
			if n > len(tips) {
				break
			}
			e.tip.windows = append(e.tip.windows, tips[from[2]:n]...)
			if i == object && was.valid {
				e.chromeObj = was
				e.chromeObj.tip += from[2] - p.tips[0]
				e.chromeObj.calls = [2]int{was.calls[0] + from[0] - p.calls[0], was.calls[1] + from[0] - p.calls[0]}
			}
		} else {
			var part []chromePart
			drawn := text.RecordStream(func() { part = e.drawParts(pic, layers[i:i+1]) })
			parts[i] = part[0]
			calls, hashes = append(calls, drawn...), append(hashes, textsmooth.Hashes(drawn)...)
			for n := from[1]; n < len(e.chromeWindows); n++ {
				e.chromeWindows[n].Text += from[0]
			}
			if i == object {
				e.chromeObj.calls = [2]int{e.chromeObj.calls[0] + from[0], e.chromeObj.calls[1] + from[0]}
			}
		}
		p := &parts[i]
		p.calls, p.windows, p.tips = [2]int{from[0], len(calls)}, [2]int{from[1], len(e.chromeWindows)}, [2]int{from[2], len(e.tip.windows)}
	}
	if tip := &layers[len(layers)-2]; tip.draw != nil {
		e.chromeObj.tipDrawn = true
	}
	if len(e.tip.windows) != len(tips) {
		e.tip.windows = tips
		e.dropSettled()
		return chromeStep{}, false
	}
	region := diffRect(c.pic.SubImage(area).(*image.RGBA), pic.SubImage(area).(*image.RGBA))
	grown, ok := textsmooth.GrowHashed(c.settled, calls, hashes, region)
	if !ok {
		e.dropSettled()
		return chromeStep{}, false
	}
	k.parts = parts
	if grown.Empty() && len(calls) == len(c.calls) {
		e.chromeObj.gen = c.gen
		return chromeStep{gen: c.gen}, true
	}
	copyRect(c.pic, pic, region)
	settled, within := textsmooth.Resettle(c.settled, calls, hashes, c.pic, grown)
	copyRect(c.blit, c.pic, grown)
	textsmooth.Erase(c.blit, within)
	c.settled, c.calls, c.kept = settled, calls, text.MarkErased(settled.Kept())
	step := chromeStep{from: c.gen, dirty: grown}
	e.chromePartFrames++
	e.chromeAdvance(&step)
	return step, true
}

// chromeAdvance numbers the settled chrome anew after a part of it changed.
func (e *MapEditor) chromeAdvance(step *chromeStep) {
	e.chromeGen++
	e.chromeSettled.gen, e.chromeParted.gen, e.chromeObj.gen = e.chromeGen, e.chromeGen, e.chromeGen
	step.gen = e.chromeGen
}

// chromeSplice puts drawn in the place of the settled chrome's text calls
// span, which layer drew, and settles the text again in region alone. When
// it cannot, it drops the settled chrome and answers false.
func (e *MapEditor) chromeSplice(layer int, span [2]int, drawn []text.DrawCall, region image.Rectangle) (image.Rectangle, bool) {
	c, k := &e.chromeSettled, &e.chromeParted
	calls := slices.Concat(c.calls[:span[0]], drawn, c.calls[span[1]:])
	var hashes []uint64
	if h := c.settled.Hashes; len(h) == len(c.calls) {
		hashes = slices.Concat(h[:span[0]], textsmooth.Hashes(drawn), h[span[1]:])
	} else {
		hashes = textsmooth.Hashes(calls)
	}
	grown, ok := textsmooth.GrowHashed(c.settled, calls, hashes, region)
	if !ok {
		e.dropSettled()
		return image.Rectangle{}, false
	}
	by := len(drawn) - (span[1] - span[0])
	if grown.Empty() && by == 0 {
		return grown, true
	}
	settled, within := textsmooth.Resettle(c.settled, calls, hashes, c.pic, grown)
	copyRect(c.blit, c.pic, grown)
	textsmooth.Erase(c.blit, within)
	c.settled, c.calls, c.kept = settled, calls, text.MarkErased(settled.Kept())
	// The calls after the span moved by what it grew.
	k.parts[layer].calls[1] += by
	for i := layer + 1; i < len(k.parts); i++ {
		k.parts[i].calls[0] += by
		k.parts[i].calls[1] += by
	}
	for i := k.parts[layer].windows[1]; i < len(e.chromeWindows); i++ {
		e.chromeWindows[i].Text += by
	}
	if o := &e.chromeObj; o.valid && o.calls[0] >= span[1] {
		o.calls[0] += by
		o.calls[1] += by
	}
	return grown, true
}
