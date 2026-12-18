package ui

import "image"

// chromeLayer is one part of the chrome in draw order. Over reports the
// region it paints, empty when it paints nothing now; only a part drawn after
// the object window is asked, to learn whether it lies over the canvas.
type chromeLayer struct {
	draw func(pic *image.RGBA)
	over func() image.Rectangle
}

// chromeLayers is the chrome's parts in draw order, and the index of the
// object window's layer. With fade set the floating windows are left out.
func (e *MapEditor) chromeLayers(fade bool) (layers []chromeLayer, object int) {
	object = -1
	add := func(draw func(pic *image.RGBA), over func() image.Rectangle) {
		layers = append(layers, chromeLayer{draw, over})
	}
	add(e.drawTopBar, nil)
	add(e.drawMapTabs, nil)
	add(func(pic *image.RGBA) { e.drawToolbar(pic, false) }, nil)
	add(func(pic *image.RGBA) { e.drawWindow(pic, e.statusSpec()) }, nil)
	add(e.drawMapLabels, nil)
	add(e.drawPlayerLegend, nil)
	add(func(pic *image.RGBA) { e.drawSidePanels(pic, panelsDocked) }, nil)
	add(func(pic *image.RGBA) {
		if e.reportDocked() {
			if s, ok := e.listSpec(); ok {
				e.drawListWindow(pic, s)
			}
		}
	}, nil)
	add(e.drawSearchBar, nil)
	if !fade {
		layers, object = e.floatingLayers(layers)
	}
	add(func(pic *image.RGBA) {
		if b, ok := e.openMenuEntry(); ok {
			e.drawEditorDropdown(pic, e.font, e.menuDropdown(b, true))
		}
	}, func() image.Rectangle {
		if b, ok := e.openMenuEntry(); ok {
			return e.menuDropdown(b, true).Bounds(e.font)
		}
		return image.Rectangle{}
	})
	add(e.drawTip, e.wholeWhen(func() bool {
		k := e.tip.clock.key
		return k != "" && e.tip.clock.visible(k)
	}))
	add(e.buttonPress.finish, e.wholeWhen(func() bool { return e.buttonPress.latch.Holds() || e.buttonPress.capturing }))
	return layers, object
}

// floatingLayers appends the windows that float over the map in stacking
// order, and the index of the object window's layer among layers.
func (e *MapEditor) floatingLayers(layers []chromeLayer) ([]chromeLayer, int) {
	object := -1
	add := func(draw func(pic *image.RGBA), over func() image.Rectangle) {
		layers = append(layers, chromeLayer{draw, over})
	}
	add(func(pic *image.RGBA) { e.drawSidePanels(pic, panelsFloating) }, nil)
	add(func(pic *image.RGBA) { e.drawToolbar(pic, true) }, nil)
	// The MCP server connection window stands under the popups of the map.
	add(func(pic *image.RGBA) {
		if s, ok := e.serverSpec(); ok {
			e.drawWindow(pic, s)
		}
	}, nil)
	for _, id := range e.popupStack() {
		switch id {
		case popList:
			add(func(pic *image.RGBA) {
				if !e.reportDocked() {
					if s, ok := e.listSpec(); ok {
						e.drawListWindow(pic, s)
					}
				}
			}, func() image.Rectangle {
				if _, ok := e.listSpec(); ok && !e.reportDocked() {
					return image.Rectangle{Max: e.window}
				}
				return image.Rectangle{}
			})
		case popObject:
			object = len(layers)
			add(func(pic *image.RGBA) {
				if s, _, ok := e.objectSpec(); ok {
					e.drawWindow(pic, s)
					e.noteObject(s)
					e.drawObjectFigure(pic, s)
				}
			}, nil)
			add(func(pic *image.RGBA) {
				if s, _, ok := e.objectSpec(); ok {
					e.drawCarry(pic, s)
				}
			}, func() image.Rectangle {
				if e.carry != nil && e.carry.moved {
					return image.Rectangle{Max: e.window}
				}
				return image.Rectangle{}
			})
		case popPrompt:
			add(func(pic *image.RGBA) {
				if s, ok := e.promptSpec(); ok {
					e.drawWindow(pic, s)
				}
			}, func() image.Rectangle {
				if s, ok := e.promptSpec(); ok {
					return layoutPopup(s, e.font, e.bodyFont()).Rect
				}
				return image.Rectangle{}
			})
		}
	}
	add(e.drawRowDropdowns, func() image.Rectangle {
		var r image.Rectangle
		for _, d := range e.rowDropdowns() {
			r = r.Union(d.Bounds(e.bodyFont()))
		}
		return r
	})
	return layers, object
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

// chromeOverCanvas reports a part drawn after the object window that lies
// over area.
func (e *MapEditor) chromeOverCanvas(area image.Rectangle) bool {
	layers, object := e.chromeLayers(false)
	if object < 0 {
		return false
	}
	for _, l := range layers[object+1:] {
		if !l.over().Intersect(area).Empty() {
			return true
		}
	}
	return false
}
