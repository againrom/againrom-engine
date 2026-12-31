package ui

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"againrom/pkg/render/camera"
)

// smoothMapApron is the margin in world pixels the map's composition keeps
// on every side of the view, so the Catmull-Rom taps at the view's edge read
// map content rather than the composition's clamped edge.
const smoothMapApron = 2

// smoothMapMaxSide bounds each side of the map's composition in pixels. A
// zoom far enough out to need more draws the map as with Smoothing off.
const smoothMapMaxSide = 4096

// smoothMapPlacement is the one rule of the smooth zoomed map (DIV-4876).
// At a drawn zoom other than 1, or unit zoom with Smoothing off or a density
// above 1, it answers the camera the map's world layers are composed under
// (zoom the density of mapDensity, its origin the view's floored to a whole
// world pixel less the apron, its size the view's at that zoom plus the
// apron) and the blit that places that composition on the map surface: Scale
// by the zoom over the density, then Translate by the origin's remainder at
// the zoom. ok is false where the map draws as before.
func (v *Viewer) smoothMapPlacement() (unit camera.Camera, op ebiten.DrawImageOptions, ok bool) {
	c := v.cam
	if c == nil || c.ViewW <= 0 || c.ViewH <= 0 {
		return unit, op, false
	}
	z := c.DrawnZoom()
	d := v.mapDensity()
	if d == 1 && v.editorView && !v.graphics.Smoothing {
		return unit, op, false
	}
	if z == 1 && d == 1 && (v.graphics.Smoothing || v.editorView) {
		return unit, op, false
	}
	w, h := smoothMapSize(c, z)
	if w > smoothMapMaxSide || h > smoothMapMaxSide {
		return unit, op, false
	}
	unit = *c
	unit.Zoom = float64(d)
	unit.X, unit.Y = math.Floor(c.X)-smoothMapApron, math.Floor(c.Y)-smoothMapApron
	unit.ViewW, unit.ViewH = w*d, h*d
	op.GeoM.Scale(z/float64(d), z/float64(d))
	op.GeoM.Translate((unit.X-c.X)*z, (unit.Y-c.Y)*z)
	return unit, op, true
}

// smoothMapSize is the world pixels a composition of c's view at zoom z spans.
func smoothMapSize(c *camera.Camera, z float64) (w, h int) {
	return int(math.Ceil(float64(c.ViewW)/z)) + 2*smoothMapApron + 1, int(math.Ceil(float64(c.ViewH)/z)) + 2*smoothMapApron + 1
}

// drawMap draws the map's world layers onto dst: at the camera's zoom, or,
// where smoothMapPlacement answers, once at its density into the retained
// composition, which drawFinalFrame then scales onto dst. The map editor's
// frame, which has Smoothing off, draws them through the kept pictures
// (drawKeptMap).
func (v *Viewer) drawMap(dst *ebiten.Image) {
	v.beginMapFrame()
	defer func() { v.denseReads.armed = false }()
	v.marksComposed = false
	v.mapKeep.overDrawn = false
	if !v.graphics.Smoothing || v.mapDensity() == 1 {
		dropLayerImage(&v.groundLayer)
	}
	if unit, op, ok := v.smoothMapPlacement(); ok && (!v.editorView || v.graphics.Smoothing) {
		v.drawSmoothMap(dst, unit, op)
		return
	}
	if v.editorView {
		v.drawKeptMap(dst)
		return
	}
	v.mapKeep.drop()
	v.mapDraws++
	v.drawMapLayers(dst)
}

// mapKeep is the map editor's kept pictures of its map surface, each the
// last one drawn with the digest of what it shows: the terrain, the map
// layer (the terrain and the art over it) and the map with the editor's
// own marks over it (over). A frame draws again only from the first
// picture whose digest changed. over is the editor's mark pass and overKey
// the digest of what it draws; the editor sets both before each frame, and
// overDrawn says the frame drew it.
type mapKeep struct {
	terrain, layer, marked keptPicture
	terrainKey             uint64
	cellsKey, artKey       uint64 // the digests without the camera, of cells and art
	lit                    uint64 // the unit the pointer lights (litUnit)
	drawing                bool
	tiles                  tileBatch
	cells                  cellPlan
	art                    artPlan
	over                   func(dst *ebiten.Image)
	overKey                uint64
	overDrawn              bool
	shown                  keptView
	spare                  *ebiten.Image   // the picture the next move is drawn on
	band                   image.Rectangle // the part of the view a move draws, empty for all of it
}

// keptPicture is one kept picture and the digest it was drawn under.
type keptPicture struct {
	img *ebiten.Image
	key uint64
}

// reuse draws the kept picture onto the cleared dst when it was drawn under
// key at dst's size.
func (k *keptPicture) reuse(dst *ebiten.Image, key uint64) bool {
	if k.img == nil || k.key != key || k.img.Bounds().Size() != dst.Bounds().Size() {
		return false
	}
	dst.DrawImage(k.img, nil)
	return true
}

// keep copies dst as the picture drawn under key.
func (k *keptPicture) keep(dst *ebiten.Image, key uint64) {
	kept := ensureLayerImage(&k.img, dst.Bounds().Size())
	if kept == nil {
		return
	}
	kept.Clear()
	kept.DrawImage(dst, nil)
	k.key = key
}

func (k *mapKeep) drop() {
	for _, p := range []*keptPicture{&k.terrain, &k.layer, &k.marked} {
		if p.img != nil {
			dropLayerImage(&p.img)
		}
		p.key = 0
	}
	if k.spare != nil {
		dropLayerImage(&k.spare)
	}
	k.shown = keptView{}
	k.tiles.drop()
	k.cells, k.art = cellPlan{}, artPlan{}
}

// drawKeptMap is drawMap in the map editor: the pointer and an idle frame
// draw the kept picture, a camera move or an edit draws again from the
// first layer whose digest changed. Without an over pass the map layer is
// the last picture. Above density 1 the map layer is composed whole as
// drawSmoothMap composes it: no plan, terrain picture or move.
func (v *Viewer) drawKeptMap(dst *ebiten.Image) {
	k := &v.mapKeep
	k.cellsKey, k.terrainKey = v.terrainFrameKey()
	k.artKey, k.lit = v.mapFrameKey(k.cellsKey), v.litUnit()
	layerKey := ((k.artKey^k.terrainKey)*digestPrime^k.lit)*digestPrime ^ 2
	d := v.mapDensity()
	if d > 1 {
		layerKey = (layerKey ^ uint64(d)) * digestPrime
	}
	markedKey := (layerKey^k.overKey)*digestPrime ^ 1
	if k.over != nil && k.marked.reuse(dst, markedKey) {
		v.mapReuses++
		k.overDrawn = true
		return
	}
	if d == 1 && v.moveKept(dst, layerKey, markedKey) {
		return
	}
	if k.layer.reuse(dst, layerKey) {
		if k.over == nil {
			v.mapReuses++
		}
	} else {
		v.mapDraws++
		if unit, op, ok := v.smoothMapPlacement(); ok && d > 1 {
			v.drawSmoothMap(dst, unit, op)
		} else {
			v.drawnDensity = 1
			k.drawing = true
			v.drawMapLayers(dst)
			k.drawing = false
		}
		k.layer.keep(dst, layerKey)
	}
	if k.over != nil {
		k.over(dst)
		k.overDrawn = true
		k.marked.keep(dst, markedKey)
	}
	// A composed picture is never moved.
	if k.shown = (keptView{}); d == 1 {
		k.shown = v.keptView()
	}
}

// drawTerrain is the map's ground: the displaced or the flat cells. In the
// map editor's kept map it draws the kept terrain picture when its digest
// holds and otherwise gathers the cells into one draw and keeps the result.
func (v *Viewer) drawTerrain(dst *ebiten.Image) {
	k := &v.mapKeep
	if !k.drawing {
		v.drawTerrainCells(dst)
		return
	}
	if k.terrain.reuse(dst, k.terrainKey) {
		return
	}
	v.terrainDraws++
	k.tiles.gather(dst)
	if !v.gatherCells() {
		v.drawTerrainCells(&k.tiles)
	}
	k.tiles.flush()
	k.terrain.keep(dst, k.terrainKey)
}

func (v *Viewer) drawTerrainCells(target triangleTarget) {
	if v.Mode() == ModeDisplaced {
		v.drawDisplaced(target)
	} else {
		v.drawFlat(target)
	}
}

// drawSmoothMap is drawMap's smooth branch. op is its own copy, so only this
// branch moves it to the heap for blitSmoothMap.
func (v *Viewer) drawSmoothMap(dst *ebiten.Image, unit camera.Camera, op ebiten.DrawImageOptions) {
	v.drawnDensity = max(int(unit.Zoom), 1)
	prev := v.smoothMap
	ensureLayerImage(&v.smoothMap, image.Pt(unit.ViewW, unit.ViewH))
	if v.smoothMap == prev {
		v.smoothMap.Clear()
	}
	v.underCamera(unit, func() {
		v.drawMapLayers(v.smoothMap)
		if !v.editorView {
			v.paintMapMarks(windowMarks{v, v.smoothMap, nil}, marksMap)
		}
	})
	v.marksComposed = !v.editorView
	if v.windowMap.deferred {
		v.windowMap.op, v.windowMap.composed = op, true
		return
	}
	blitSmoothMap(dst, v.smoothMap, &op, v.mapFilter())
}

// windowMap carries the map's composition from drawMap to Viewer.Draw.
// deferred asks drawMap to leave the map surface of the canvas empty and
// answer the composition's placement on that surface in op; composed says it
// did.
type windowMap struct {
	deferred, composed bool
	op                 ebiten.DrawImageOptions
}

// mapFilter is the filter of the map's composition: the pixel filter with
// the game's Smoothing option off, the Catmull-Rom kernel otherwise. The map
// editor has no Smoothing option.
func (v *Viewer) mapFilter() frameFilter {
	return filterOf(!v.graphics.Smoothing, true)
}

// canvasFilter keeps interface text evenly scaled when Smoothing is off.
func (v *Viewer) canvasFilter() frameFilter {
	return filterOf(!v.graphics.Smoothing, false)
}

// playerZoom is the zoom the player set, also while the map is composed
// under another camera.
func (v *Viewer) playerZoom() float64 {
	return v.playerCamera().Zoom
}

func (v *Viewer) playerCamera() *camera.Camera {
	if v.composedFrom.Zoom != 0 {
		return &v.composedFrom
	}
	return v.cam
}

// canvasRemapsMap reports a frame whose dialogue backdrop or frame shadows
// rewrite the canvas pixels under them. The map must then be on the canvas,
// so Draw does not place it on the window apart.
func (v *Viewer) canvasRemapsMap() bool {
	if _, shows, _ := v.DialogueBackdropPlan(); shows > 0 {
		return true
	}
	return v.noticeOpen && v.font != nil && v.noticeLayout().shadowsOnScene()
}

// blitMapToWindow scales the map's composition onto the window once, by the
// zoom over the density times the window scale, under the canvas that Draw
// places after it. op is the composition's placement on the canvas's map
// surface. The apron
// that lands outside the placed frame is painted over in black.
func (v *Viewer) blitMapToWindow(screen *ebiten.Image, op ebiten.DrawImageOptions) {
	s := v.place.Scale()
	ox, oy := v.place.Origin()
	op.GeoM.Scale(s, s)
	op.GeoM.Translate(ox, oy)
	blitSmoothMap(screen, v.smoothMap, &op, v.mapFilter())
	b := screen.Bounds()
	w, h := float32(b.Dx()), float32(b.Dy())
	right, bottom := float32(ox+s*float64(v.frameW)), float32(oy+s*float64(v.frameH))
	black := color.RGBA{A: 0xff}
	if ox > 0 {
		vector.DrawFilledRect(screen, 0, 0, float32(ox), h, black, false)
	}
	if oy > 0 {
		vector.DrawFilledRect(screen, 0, 0, w, float32(oy), black, false)
	}
	if right < w {
		vector.DrawFilledRect(screen, right, 0, w-right, h, black, false)
	}
	if bottom < h {
		vector.DrawFilledRect(screen, 0, bottom, w, h-bottom, black, false)
	}
}

// pinnedHover is a hover decision held for the duration of underCamera.
type pinnedHover struct {
	ref InspectionSubject
	ok  bool
	set bool
}

// underCamera runs draw with the viewer's camera set to c and restores the
// camera afterwards, also when draw panics. The pointer is in screen pixels of
// the real camera, so the hover is decided under it first and draw reads that.
func (v *Viewer) underCamera(c camera.Camera, draw func()) {
	saved := *v.cam
	ref, ok := v.hoverInspection()
	v.pinnedHover = pinnedHover{ref: ref, ok: ok, set: true}
	v.composedFrom = saved
	defer func() { *v.cam = saved; v.pinnedHover = pinnedHover{}; v.composedFrom = camera.Camera{} }()
	*v.cam = c
	draw()
}

// drawMapLayers is the map's world: terrain, then the art band (shadows,
// structures, units, sacks, projectiles, spell art), then, on the mission
// screen, the Heal/Drain shower and the fog. The map editor draws the first
// two only.
func (v *Viewer) drawMapLayers(dst *ebiten.Image) {
	v.drawTerrain(dst)
	// drawArt owns the complete retained-overlay/shadow/projectile/body order
	// (ANIM-047). Its existing static-object depth merge stays inside the body
	// pass; all of this content remains below diagnostic glyphs and shroud.
	if !v.mapKeep.drawing || !v.gatherArt(dst) {
		v.drawArt(dst)
	}
	if v.editorView {
		return
	}
	// The separate Heal/Drain shower retains its existing pass.
	v.drawHealArt(dst)
	v.drawShroud(dst)
}

// blitSmoothMap places the map's composition on the map surface through the
// final-frame scaler's Catmull-Rom kernel; the builder's own fallback runs
// when the shader is unavailable. It is a variable so a test can record the
// placement drawMap requests; production never replaces it.
var blitSmoothMap = func(dst, src *ebiten.Image, op *ebiten.DrawImageOptions, filter frameFilter) {
	drawFinalFrame(dst, src, op, &smoothMapSharpBuf, filter)
}
