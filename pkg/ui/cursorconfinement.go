package ui

import (
	"image"
	"math"

	"againrom/pkg/ui/cursorclip"

	"github.com/hajimehoshi/ebiten/v2"
)

type cursorConfinement struct {
	enabled, clipped bool
	native           cursorclip.System
	read             func() (image.Rectangle, bool)
	clip             func(*image.Rectangle) bool
	// part is the part of a client of size layout the pointer keeps to.
	part   image.Rectangle
	layout image.Point
}

// SetCursorInWindow keeps the pointer inside the focused game window.
func (a *App) SetCursorInWindow(on bool) { a.pointerClip.enabled = on }

// CursorInWindow reports the launch choice, independent of window focus.
func (a *App) CursorInWindow() bool { return a.pointerClip.enabled }

// heldMapView is the map view a held left press keeps the pointer in, in
// layout pixels: above an open book or pack, until the release, a box over the
// map or a change of the view (MENU-542, R2-ENGINE-6030).
func (v *Viewer) heldMapView() image.Rectangle {
	if !v.held || !v.dragging || v.popupOpen() || v.pressView != image.Pt(v.cam.ViewW, v.cam.ViewH) {
		v.pressView = image.Point{}
	}
	if v.pressView == (image.Point{}) || !v.place.Valid() {
		return image.Rectangle{}
	}
	ox, oy := v.place.Origin()
	s := v.place.Scale()
	return image.Rect(int(math.Ceil(ox)), int(math.Ceil(oy)),
		int(ox+s*float64(v.pressView.X)), int(oy+s*float64(v.pressView.Y)))
}

// keepPointer names the part of the window the pointer keeps to this update.
func (a *App) keepPointer() {
	a.pointerClip.part, a.pointerClip.layout = image.Rectangle{}, image.Pt(a.winW, a.winH)
	if v := a.flow.viewer; v != nil && a.flow.screen == ScreenMap && a.cutscene == nil {
		a.pointerClip.part = v.heldMapView()
	}
}

// within is the kept part of the client rectangle r, r itself for none.
func (c *cursorConfinement) within(r image.Rectangle) image.Rectangle {
	if c.part.Empty() || c.layout.X <= 0 || c.layout.Y <= 0 {
		return r
	}
	at := func(p image.Point) image.Point {
		if cursorclip.YUp {
			p.Y = c.layout.Y - p.Y
		}
		return r.Min.Add(image.Pt(p.X*r.Dx()/c.layout.X, p.Y*r.Dy()/c.layout.Y))
	}
	return image.Rectangle{Min: at(c.part.Min), Max: at(c.part.Max)}.Canon().Intersect(r)
}

func (c *cursorConfinement) apply() {
	c.native.Start(ebiten.RunOnMainThread)
	if !c.enabled && c.part.Empty() {
		c.release()
		return
	}
	if c.read == nil {
		c.read = c.native.Rectangle
	}
	if c.clip == nil {
		c.clip = c.native.Clip
	}
	r, focused := c.read()
	if !focused || r.Empty() {
		c.release()
		return
	}
	if r = c.within(r); c.clip(&r) {
		c.clipped = true
	} else {
		c.release()
	}
}

func (c *cursorConfinement) release() {
	if c.clipped && c.clip(nil) {
		c.clipped = false
	}
}
