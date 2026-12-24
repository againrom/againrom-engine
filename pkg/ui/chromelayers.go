package ui

import "image"

// chromeLayer is one part of the chrome in draw order: key is the digest of
// what the part draws, draw paints it (nil when it paints nothing now) and
// over reports the region it paints, empty when it paints nothing now; only a
// part drawn after the object window carries a region, to learn whether it
// lies over the canvas. The object window's part also carries the digest of
// its canvas picture alone and the window it draws, for a frame that redraws
// the canvas view alone.
type chromeLayer struct {
	key     uint64
	picture uint64
	draw    func(pic *image.RGBA)
	over    func() image.Rectangle
	window  *chromeWindow
	// rect is a window's own rectangle, which it fills: it may be drawn again
	// alone.
	rect image.Rectangle
}

// chromeWindow is the object window as its part draws it: its spec and its
// layout, which the canvas view alone is redrawn into.
type chromeWindow struct {
	spec   popupSpec
	layout popupLayout
}

// chromeParts prepares the chrome's parts in draw order from the data each
// one draws, so one set of builders serves both the digest and the drawing.
type chromeParts struct {
	e       *MapEditor
	d       chromeDigest
	layers  []chromeLayer
	windows []tipWindow
	object  int
}

func (p *chromeParts) add(key uint64, draw func(pic *image.RGBA), over func() image.Rectangle) {
	p.layers = append(p.layers, chromeLayer{key: key, draw: draw, over: over})
}

// nothing adds a part that draws nothing now: only its absence goes into the
// digest.
func (p *chromeParts) nothing() {
	p.add(p.d.sum(nil), nil, nil)
}

// fills notes that the part just added is a window filling r.
func (p *chromeParts) fills(r image.Rectangle) { p.layers[len(p.layers)-1].rect = r }

// bareSpec is s without its layout, which follows from the rest: a window
// built again to the same description draws the same.
func bareSpec(s popupSpec) popupSpec {
	s.laid = nil
	return s
}

// window adds popup s at its layout, as the chrome draws every window, and
// notes it for the tip's hit test.
func (p *chromeParts) window(s popupSpec) {
	l := layoutPopup(s, p.e.font, p.e.bodyFont())
	p.windows = append(p.windows, tipWindow{s, l})
	p.add(p.d.sum(bareSpec(s)), func(pic *image.RGBA) { p.e.drawPlacedWindow(pic, s, l) }, nil)
	p.fills(l.Rect)
}

// chromeLayers is the chrome's parts in draw order, and the index of the
// object window's layer among them. With fade set the floating windows are
// left out; with labels set the labels on the map are drawn too, which a
// frame draws as pictures of their own.
func (e *MapEditor) chromeLayers(fade, labels bool) (layers []chromeLayer, object int) {
	p := chromeParts{e: e, object: -1}
	d := &p.d
	// The top bar.
	bar := e.topBarLayout()
	entries := e.topBarEntries(bar)
	for i, b := range entries {
		bar.Bar.Cells[i].On, bar.Bar.Cells[i].Disabled = b.on, b.disabled
	}
	p.add(d.sum(bar, entries), func(pic *image.RGBA) { e.drawBar(pic, bar) }, nil)
	p.fills(bar.Rect)
	// The state of the open work, in the top bar's free room.
	if r := e.saveStateRect(bar); !r.Empty() {
		if line, ink := e.saveStateLine(r.Dx()); line != "" {
			p.add(d.sum(r, line, ink), func(pic *image.RGBA) { e.drawSaveState(pic, r, line, ink) }, nil)
			p.fills(r)
		} else {
			p.nothing()
		}
	} else {
		p.nothing()
	}
	// The strip of the open maps.
	t, tabs := e.mapTabStrip()
	if len(tabs.rects) == 0 {
		p.nothing()
	} else {
		rect := e.mapTabsRect()
		part, i := popupMiss, 0
		if e.pointerOK {
			part, i = tabs.hit(e.pointer)
		}
		p.add(d.sum(t, tabs, part, i), func(pic *image.RGBA) {
			drawFrame(pic, stripFrame(rect, edgeBottomBit))
			t.draw(pic, e.font, tabs, &e.buttonPress, part, i)
		}, nil)
		p.fills(rect)
	}
	// The docked toolbar.
	if l, ok := e.toolbarShown(false); ok {
		p.add(d.sum(l), func(pic *image.RGBA) { e.drawBar(pic, l) }, nil)
		p.fills(l.Rect)
	} else {
		p.nothing()
	}
	// The status strip.
	p.window(e.statusSpec())
	// The map labels.
	if labels := e.chromeLabelRows(labels); len(labels) > 0 {
		p.add(d.sum(labels), func(pic *image.RGBA) { e.drawMapLabelsOf(pic, labels) }, func() image.Rectangle {
			var r image.Rectangle
			for _, l := range labels {
				r = r.Union(l.rect)
			}
			return r
		})
	} else {
		p.nothing()
	}
	// The player legend.
	if s, ok := e.legendSpec(); ok {
		p.window(s)
	} else {
		p.nothing()
	}
	// The docked side panels.
	if !e.panelFloats(panelLeft) {
		if s, ok := e.stripSpec(panelLeft); ok {
			p.window(s)
		} else if s, ok := e.treeSpec(); ok {
			p.window(s)
		} else {
			p.nothing()
		}
	} else {
		p.nothing()
	}
	if s, ok := e.stripSpec(panelBottom); ok {
		p.window(s)
	} else if s, ok := e.reportHintSpec(); ok {
		p.window(s)
	} else {
		p.nothing()
	}
	// The docked report's list.
	if e.listDocked() {
		if s, ok := e.listSpec(); ok {
			l := layoutPopup(s, e.font, e.bodyFont())
			p.windows = append(p.windows, tipWindow{s, l})
			p.add(d.sum(bareSpec(s), e.report.goals, e.listKind()), func(pic *image.RGBA) {
				e.drawPlacedWindow(pic, s, l)
				e.drawGoalLinks(pic, s)
			}, nil)
			p.fills(l.Rect)
		} else {
			p.nothing()
		}
	} else {
		p.nothing()
	}
	// The search bar.
	if e.searchRowShown() {
		l := e.searchLayout()
		if len(l.Bar.Cells) > 0 {
			row := e.searchRow()
			l.Bar.Cells[0].Edit = &row
			rect := l.Rect
			p.add(d.sum(l), func(pic *image.RGBA) {
				e.noteWindow(rect)
				e.drawBar(pic, l)
			}, nil)
			p.fills(rect)
		} else {
			p.nothing()
		}
	} else {
		p.nothing()
	}
	if !fade {
		e.floatingLayers(&p)
	}
	// The confirmation of a save, over every window.
	if s, ok := e.saveConfirmSpec(); ok {
		l := layoutPopup(s, e.font, e.bodyFont())
		p.add(d.sum(bareSpec(s)), func(pic *image.RGBA) { e.drawPlacedWindow(pic, s, l) },
			func() image.Rectangle { return l.Rect })
		p.fills(l.Rect)
	} else {
		p.nothing()
	}
	// The open menu's drop-down list.
	if b, ok := e.openMenuEntry(); ok {
		dd := e.menuDropdown(b, true)
		p.add(d.sum(dd), func(pic *image.RGBA) { e.drawEditorDropdown(pic, e.font, dd) },
			func() image.Rectangle { return dd.Bounds(e.font) })
	} else {
		p.nothing()
	}
	// The tip: it reads the windows this composition draws, and the button
	// press: it draws a button no widget drew yet.
	whole := e.wholeWhen(func() bool {
		k := e.tip.clock.key
		return k != "" && e.tip.clock.visible(k)
	})
	e.tip.windows = append(e.tip.windows[:0], p.windows...)
	if tip, ok := e.shownTip(); ok {
		p.add(d.sum(tip, e.tip.top, e.tip.topKey), func(pic *image.RGBA) {
			e.chromeObj.tipDrawn = true
			drawPopupTip(pic, e.bodyFont(), tip, editorPopupInk)
		}, func() image.Rectangle { return image.Rectangle{Max: e.window} })
		p.fills(tip.Rect)
	} else {
		p.nothing()
		p.layers[len(p.layers)-1].over = whole
	}
	p.add(d.sum(nil), e.buttonPress.finish, e.wholeWhen(func() bool {
		return e.buttonPress.latch.Holds() || e.buttonPress.capturing
	}))
	return p.layers, p.object
}

// floatingLayers appends the windows that float over the map in stacking
// order, and sets object to the index of the object window's layer.
func (e *MapEditor) floatingLayers(p *chromeParts) {
	d := &p.d
	// The floating side panels.
	if e.panelFloats(panelLeft) {
		if s, ok := e.stripSpec(panelLeft); ok {
			p.window(s)
		} else if s, ok := e.treeSpec(); ok {
			p.window(s)
		} else {
			p.nothing()
		}
	} else {
		p.nothing()
	}
	// The floating toolbar: its bar is the whole window.
	var bare popupSpec
	if l, ok := e.toolbarShown(true); ok {
		p.windows = append(p.windows, tipWindow{bare, l})
		p.add(d.sum(l), func(pic *image.RGBA) { e.drawPlacedWindow(pic, bare, l) }, nil)
		p.fills(l.Rect)
	} else {
		p.nothing()
	}
	// The MCP server connection window stands under the popups of the map.
	if s, ok := e.serverSpec(); ok {
		p.window(s)
	} else {
		p.nothing()
	}
	for _, id := range e.popupStack() {
		switch id {
		case popList:
			s, ok := e.listSpec()
			if !ok || e.listDocked() {
				p.nothing()
				p.layers[len(p.layers)-1].over = func() image.Rectangle { return image.Rectangle{} }
				continue
			}
			l := layoutPopup(s, e.font, e.bodyFont())
			p.windows = append(p.windows, tipWindow{s, l})
			p.add(d.sum(bareSpec(s), e.report.goals, e.listKind()), func(pic *image.RGBA) {
				e.drawPlacedWindow(pic, s, l)
				e.drawGoalLinks(pic, s)
			}, func() image.Rectangle {
				if _, ok := e.listSpec(); ok && !e.listDocked() {
					return image.Rectangle{Max: e.window}
				}
				return image.Rectangle{}
			})
			p.fills(l.Rect)
		case popObject:
			p.object = len(p.layers)
			s, _, ok := e.objectSpec()
			if !ok {
				p.nothing()
				p.add(d.sum(nil), nil, nil)
				continue
			}
			l := layoutPopup(s, e.font, e.bodyFont())
			p.windows = append(p.windows, tipWindow{s, l})
			key, picture := d.sumCanvas(bareSpec(s), e.obj.unit, e.unitFigureSize(), e.windowRules().scope != nil, e.selected, ptrKey(e.doc))
			p.layers = append(p.layers, chromeLayer{key: key, picture: picture, window: &chromeWindow{spec: s, layout: l}, rect: l.Rect})
			p.layers[len(p.layers)-1].draw = func(pic *image.RGBA) {
				e.drawPlacedWindow(pic, s, l)
				e.noteObject(s)
				e.drawObjectFigure(pic, s)
			}
			carryKey, _ := d.sumCanvas(bareSpec(s), e.carry)
			p.add(carryKey, func(pic *image.RGBA) { e.drawCarry(pic, s) },
				func() image.Rectangle {
					if e.carry != nil && e.carry.moved {
						return image.Rectangle{Max: e.window}
					}
					return image.Rectangle{}
				})
		case popPrompt:
			s, ok := e.promptSpec()
			if !ok {
				p.nothing()
				p.layers[len(p.layers)-1].over = func() image.Rectangle { return image.Rectangle{} }
				continue
			}
			l := layoutPopup(s, e.font, e.bodyFont())
			p.windows = append(p.windows, tipWindow{s, l})
			p.add(d.sum(bareSpec(s)), func(pic *image.RGBA) { e.drawPlacedWindow(pic, s, l) },
				func() image.Rectangle { return l.Rect })
			p.fills(l.Rect)
		}
	}
	// The open drop-down lists of the choice rows.
	downs := e.rowDropdowns()
	for i := range downs {
		downs[i].Press = &e.buttonPress
	}
	p.add(d.sum(downs), func(pic *image.RGBA) {
		for _, dd := range downs {
			e.drawEditorDropdown(pic, e.bodyFont(), dd)
		}
	}, func() image.Rectangle {
		var r image.Rectangle
		for _, dd := range downs {
			r = r.Union(dd.Bounds(e.bodyFont()))
		}
		return r
	})
}

// wholeWhen is a layer's region: the whole window while on, else none.
func (e *MapEditor) wholeWhen(on func() bool) func() image.Rectangle {
	return func() image.Rectangle {
		if on() {
			return image.Rectangle{Max: e.window}
		}
		return image.Rectangle{}
	}
}

// rowDropdowns are the open lists of the choice rows, in draw order.
func (e *MapEditor) rowDropdowns() []dropdown {
	var open []dropdown
	for _, from := range []func() (dropdown, bool){e.openDropdown, e.promptDropdown, e.placeOwnerDropdown} {
		if d, ok := from(); ok && d.Open {
			open = append(open, d)
		}
	}
	return open
}

// chromeOverCanvas reports a part the layers hold after the object window
// that lies over area.
func (e *MapEditor) chromeOverCanvas(area image.Rectangle) bool {
	layers, object := e.chromeLayers(false, false)
	return chromeOverLayers(layers, object, area)
}

func chromeOverLayers(layers []chromeLayer, object int, area image.Rectangle) bool {
	if object < 0 {
		return false
	}
	for _, l := range layers[object+1:] {
		if l.over == nil {
			continue
		}
		if !l.over().Intersect(area).Empty() {
			return true
		}
	}
	return false
}
