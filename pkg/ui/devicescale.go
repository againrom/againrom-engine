package ui

import (
	"image"
	"image/color"
	"math"

	"againrom/pkg/ui/widgetkit"

	"github.com/hajimehoshi/ebiten/v2"
)

// layoutUnit is the unit a surface lays its panels out in.
type layoutUnit uint8

const (
	// unitDevicePixels lays the surface out in the window's device pixels.
	unitDevicePixels layoutUnit = iota
	// unitPoints lays it out in whole points, presented at the device scale.
	unitPoints
)

// finalStage is how a surface's frame reaches the window.
type finalStage uint8

const (
	// stageWindow draws the frame on the window's own pixels.
	stageWindow finalStage = iota
	// stageScaledOnce draws the frame in points, then scales it to the device
	// pixels once through drawFinalFrame.
	stageScaledOnce
)

// pointerMap is how a device pixel of the pointer becomes a layout position.
type pointerMap uint8

const (
	// pointerDevice takes the device pixel as it is.
	pointerDevice pointerMap = iota
	// pointerToPoints takes the point the device pixel lies in.
	pointerToPoints
)

// displayRow is one surface's row: the unit its layout is in, its final
// stage, its pointer mapping and its scale filter. The presenter reads it.
type displayRow struct {
	unit    layoutUnit
	stage   finalStage
	pointer pointerMap
	// filter is the filter of a scaled final stage. Nil means the screen's
	// own policy (App.frameFilter) applies to its draws.
	filter func() frameFilter
	// ink fills the window under a scaled frame.
	ink color.Color
	// whole lays the surface out in whole device pixels per point: the
	// monitor's scale is rounded to a whole number, so a glyph is never
	// resampled by a fraction. The device pixels the whole factor leaves over
	// at the right and bottom edge show ink.
	whole bool
}

// wholeMinLayout is the smallest layout, in points, a whole factor leaves.
var wholeMinLayout = image.Pt(1920, 1080)

// wholeScale is the whole number of device pixels per point a surface that
// lays out in whole factors uses at device scale s in a window of dev device
// pixels: s rounded (half up), capped so the layout keeps at least
// wholeMinLayout points, and at least 1.
func wholeScale(s float64, dev image.Point) float64 {
	if !(s >= 1) || math.IsInf(s, 0) {
		return 1
	}
	k := math.Floor(s + 0.5)
	k = math.Min(k, float64(dev.X/wholeMinLayout.X))
	k = math.Min(k, float64(dev.Y/wholeMinLayout.Y))
	return math.Max(1, k)
}

// gamePresentation is the front end and a lone viewer: device pixels, drawn
// on the window itself, with the screens' own filters.
var gamePresentation = displayRow{unit: unitDevicePixels, stage: stageWindow, pointer: pointerDevice}

// editorPresentation is the map editor: panels drawn in points and scaled
// once to the device pixels with the smooth filter the owner directed.
var editorPresentation = displayRow{
	unit:    unitPoints,
	stage:   stageScaledOnce,
	pointer: pointerToPoints,
	filter:  func() frameFilter { return filterOf(false, false) },
	ink:     editorInk,
	whole:   true,
}

// layout is the one LayoutF: it sets the surface's device scale through
// setScale, lays the surface out in its unit and answers the device size.
func (p displayRow) layout(outsideW, outsideH float64, setScale func(float64), lay func(w, h int) (int, int)) (float64, float64) {
	w := widgetkit.WindowPixels(outsideW, outsideH, widgetkit.MonitorDeviceScale())
	if p.whole {
		w.Scale = wholeScale(w.Scale, w.Device)
		w.Points = image.Pt(max(1, int(float64(w.Device.X)/w.Scale)), max(1, int(float64(w.Device.Y)/w.Scale)))
	}
	setScale(w.Scale)
	if p.unit == unitPoints {
		lay(w.Points.X, w.Points.Y)
	} else {
		lay(w.Device.X, w.Device.Y)
	}
	return w.LayoutF()
}

// scaled reports whether the frame is scaled to the device pixels at device
// scale s. At scale 1, or with no scale yet, it draws on the window.
func (p displayRow) scaled(s float64) bool {
	return p.stage == stageScaledOnce && s > 0 && s != 1
}

// toLayout is the layout position of the device pixel (x, y) at device scale s.
func (p displayRow) toLayout(x, y int, s float64) (int, int) {
	if p.pointer == pointerToPoints {
		return widgetkit.PointOfDevice(x, y, s)
	}
	return x, y
}

// ofPoints is n points in the row's layout pixels at device scale s.
func (p displayRow) ofPoints(n int, s float64) int {
	if p.unit == unitDevicePixels && s > 0 && !math.IsInf(s, 0) {
		return max(1, int(math.Round(float64(n)*s)))
	}
	return n
}

// present is the one final stage: draw paints the frame on the window when
// the row is not scaled at s, else on *frame, size layout pixels, which is
// scaled once to the device pixels through drawFinalFrame.
func (p displayRow) present(screen *ebiten.Image, s float64, size image.Point, frame, sharp **ebiten.Image, draw func(*ebiten.Image)) {
	if !p.scaled(s) {
		draw(screen)
		return
	}
	r := image.Rectangle{Max: size}
	if r.Empty() {
		return
	}
	ensureLayerImage(frame, r.Size())
	draw(*frame)
	screen.Fill(p.ink)
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(s, s)
	drawFinalFrame(screen, *frame, &op, sharp, p.filter())
}

// LayoutF lays the front end out in the window's device pixels; every screen
// then places its frame in them through its own placement.
func (a *App) LayoutF(outsideW, outsideH float64) (float64, float64) {
	return gamePresentation.layout(outsideW, outsideH, func(s float64) { a.deviceScale = s }, a.Layout)
}

// LayoutF lays a viewer run on its own out in the window's device pixels.
func (v *Viewer) LayoutF(outsideW, outsideH float64) (float64, float64) {
	return gamePresentation.layout(outsideW, outsideH, func(s float64) { v.deviceScale = s }, v.Layout)
}

// edgeMargin is the edge-scroll strip in the layout's pixels: EdgeMargin
// points times the device scale. It is the one reader of EdgeMargin.
func (v *Viewer) edgeMargin() int {
	return gamePresentation.ofPoints(EdgeMargin, v.deviceScale)
}

// inEdgeMargin reports a position in the strip of a window of size win.
func (v *Viewer) inEdgeMargin(x, y int, win image.Point) bool {
	m := v.edgeMargin()
	return x < m || y < m || x >= win.X-m || y >= win.Y-m
}

// LayoutF lays the map editor out in whole points, the unit its panels and
// font are drawn in, and keeps the device scale Draw presents them by.
func (e *MapEditor) LayoutF(outsideW, outsideH float64) (float64, float64) {
	return editorPresentation.layout(outsideW, outsideH, func(s float64) { e.deviceScale = s }, e.Layout)
}

func (l *frameLog) LayoutF(w, h float64) (float64, float64) {
	if f, ok := l.inner().(ebiten.LayoutFer); ok {
		return f.LayoutF(w, h)
	}
	iw, ih := l.inner().Layout(int(w), int(h))
	return float64(iw), float64(ih)
}

// editorPointsSharpBuf is the method B intermediate of the editor's frame.
var editorPointsSharpBuf *ebiten.Image

// Draw draws the editor in points and presents it on the window's device
// pixels through the final-frame scaler, once. At a device scale of 1 the
// editor draws on the window itself.
func (e *MapEditor) Draw(screen *ebiten.Image) {
	editorPresentation.present(screen, e.deviceScale, e.window, &e.pointsFrame, &editorPointsSharpBuf, e.drawPoints)
	if t := &e.labelArts; len(t.window) > 0 && editorPresentation.scaled(e.deviceScale) {
		t.overlay.draw(screen, t.window, e.deviceScale, 0, 0)
	}
	if len(e.windowText) > 0 && editorPresentation.scaled(e.deviceScale) {
		e.textOverlay.draw(screen, e.windowText, e.deviceScale, 0, 0)
	}
}

// engineEditorInput is the engine's input reader. It is a variable so a test
// can feed a device pixel; production never replaces it.
var engineEditorInput = readEditorInput

// readNative is the editor's one input door: the test seam's input as given,
// or the engine's with the pointer mapped by the editor's row.
func (e *MapEditor) readNative() editorNativeInput {
	if e.nativeInput != nil {
		return e.nativeInput()
	}
	in := engineEditorInput()
	in.canvas.CursorX, in.canvas.CursorY = editorPresentation.toLayout(in.canvas.CursorX, in.canvas.CursorY, e.deviceScale)
	return in
}
