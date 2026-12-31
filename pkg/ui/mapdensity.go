package ui

import (
	"image"
	"math"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/terrain"
)

// The window's pixels for one world pixel from which the map is composed at
// density 2 and at density 4 (DIV-8011).
const (
	densityTwoFrom  = 1.5
	densityFourFrom = 3
)

// denseReadBound is a map frame's time for new dense pictures (DIV-8011).
const denseReadBound = 12 * time.Millisecond

// denseReads is that time in the frame beginMapFrame opens.
type denseReads struct {
	clock  func() time.Time // time.Now when nil
	spent  time.Duration
	armed  bool // the bound is in force
	opened bool // the viewer has had a map frame
}

func (r *denseReads) full() bool { return r.armed && r.spent >= denseReadBound }

func (r *denseReads) now() time.Time {
	if r.clock != nil {
		return r.clock()
	}
	return time.Now()
}

func (r *denseReads) count(start time.Time) { r.spent += r.now().Sub(start) }

// heldDense is a picture's held texture of either dense density, or nil.
func heldDense[K comparable](m *mapTextures, cache map[K]*mapTexture, at func(density int) K) (*ebiten.Image, int) {
	for _, d := range [2]int{2, 4} {
		if tex := cache[at(d)]; tex != nil {
			return m.use(tex), d
		}
	}
	return nil, 1
}

// SetPictureDensity states the highest density of the pictures mods brought
// for the map; a viewer that is not told draws the install's alone.
func (v *Viewer) SetPictureDensity(d int) { v.pictureDensity = d }

// DrawnMap is the density the map was last drawn at, and how many frames drew
// the map rather than a kept picture.
func (v *Viewer) DrawnMap() (density, draws int) { return v.drawnDensity, v.mapDraws }

// densityHold is the density the texture ledger's pressure left the map at,
// 0 for none, at one place: the zoom and the window's scale.
type densityHold struct {
	limit       int
	zoom, scale float64
}

// windowScale is the scale the frame is placed on the window at, 1 before
// the first layout.
func (v *Viewer) windowScale() float64 {
	if !v.place.Valid() {
		return 1
	}
	return v.place.Scale()
}

// mapDensity is how many pixels a side the map's composition has for one
// world pixel: 1, or 2 or 4 where the window shows a world pixel that large
// and a mod brought pictures for it (DIV-8011).
func (v *Viewer) mapDensity() int {
	d := v.pictureDensity
	if d <= 1 {
		return 1
	}
	z := v.cam.DrawnZoom()
	switch shown := z * v.windowScale(); {
	case shown < densityTwoFrom-1e-9:
		return 1
	case shown < densityFourFrom-1e-9:
		d = min(d, 2)
	}
	if v.densityHold.limit != 0 {
		d = min(d, v.densityHold.limit)
	}
	w, h := smoothMapSize(v.cam, z)
	for d > 1 && max(w, h)*d > smoothMapMaxSide {
		d /= 2
	}
	if d > 1 && denseShaders() == nil {
		return 1
	}
	return d
}

// composedDensity is mapDensity's answer while the map is composed under its
// camera, 1 anywhere else.
func (v *Viewer) composedDensity() int {
	if v.composedFrom.Zoom == 0 {
		return 1
	}
	return max(int(v.cam.Zoom), 1)
}

// beginMapFrame counts the frame and lets old textures go. When those left do
// not fit the ledger, the dense ones of another density go too. When that is
// not enough, the map takes the next lower density at once, until the zoom or
// the window's scale changes.
func (v *Viewer) beginMapFrame() {
	v.textures.frame++
	// The first frame and the editor's kept picture are drawn whole.
	r := &v.denseReads
	r.spent, r.armed, r.opened = 0, r.opened && !v.editorView, true
	pressed := v.textures.trim()
	if v.cam == nil || v.pictureDensity <= 1 {
		return
	}
	h := &v.densityHold
	if z, s := v.cam.DrawnZoom(), v.windowScale(); z != h.zoom || s != h.scale {
		*h = densityHold{zoom: z, scale: s}
	}
	if !pressed {
		return
	}
	if d := v.mapDensity(); v.dropOtherDensities(d) && d > 1 {
		h.limit = d / 2
		v.dropOtherDensities(d / 2)
	}
}

// dropOtherDensities lets the dense textures go that a composition at density
// d does not draw, and reports that the ledger is still above its limit. A
// picture of a lower density of its own is drawn at that.
func (v *Viewer) dropOtherDensities(d int) (pressed bool) {
	for key, tex := range v.denseCells {
		if pic := v.set.DenseSlot(key.slot); pic == nil || key.density != min(d, pic.Density()) {
			v.textures.drop(tex)
		}
	}
	for key, tex := range v.denseSprites {
		if key.density != min(d, key.frame.Picture.Density()) {
			v.textures.drop(tex)
		}
	}
	return v.textures.trim()
}

// denseGroundShader draws a ground cell stored without light: the tint added
// to each channel as terrain.TintChannel adds it, then the corner colours.
const denseGroundShader = `//kage:unit pixels
package main

var Tint vec3

func Fragment(dst vec4, src vec2, colour vec4) vec4 {
	c := imageSrc0At(src)
	lit := min(floor(c.rgb*255.0+0.5)+Tint, vec3(255.0)) / 255.0
	return vec4(lit*colour.rgb, c.a*colour.a)
}`

// densePictureShader draws a picture of the install's size where a world
// pixel is a block of Block by Block pixels. With Block set every pixel of a
// block takes the texel under the block's centre; custom is the source's
// change over a destination column (x, y) and row (z, w). With Block 0 the
// picture is drawn bilinear, its edge texels repeated past its frame.
const densePictureShader = `//kage:unit pixels
package main

var Block float

func texel(at vec2) vec4 {
	lo := imageSrc0Origin() + vec2(0.5)
	return imageSrc0UnsafeAt(clamp(at, lo, imageSrc0Origin()+imageSrc0Size()-vec2(0.5)))
}

func Fragment(dst vec4, src vec2, colour vec4, custom vec4) vec4 {
	if Block > 0.0 {
		p := dst.xy - imageDstOrigin()
		d := (floor(p/Block)+vec2(0.5))*Block - p
		return imageSrc0At(src+custom.xy*d.x+custom.zw*d.y) * colour
	}
	a := floor(src-vec2(0.5)) + vec2(0.5)
	f := src - a
	top := mix(texel(a), texel(a+vec2(1.0, 0.0)), f.x)
	bottom := mix(texel(a+vec2(0.0, 1.0)), texel(a+vec2(1.0, 1.0)), f.x)
	return mix(top, bottom, f.y) * colour
}`

// denseSpriteShader draws a sprite's frame stored without light as
// terrain.SpriteRGBA lights it: custom holds the tint and the gain in eighths,
// the same at every corner, so sprites of any row stay in one batch. A gain
// below 0 is a petrified body's, whose grey is the sum of the channels times
// the gain cut once by 24; the half keeps a whole quotient whole however the
// card divides. The texture is premultiplied, so a channel stays under the
// alpha: a clear pixel gives nothing, and a partly clear one, drawn without
// light, is itself.
const denseSpriteShader = `//kage:unit pixels
package main

func Fragment(dst vec4, src vec2, colour vec4, custom vec4) vec4 {
	c := imageSrc0At(src)
	light := floor(custom + 0.5)
	rgb := floor(c.rgb*255.0 + 0.5)
	lit := floor((rgb + light.xyz) * light.w / 8.0)
	if light.w < 0.0 {
		lit = vec3(floor((0.5 - (rgb.r+rgb.g+rgb.b)*light.w) / 24.0))
	}
	return vec4(min(lit, vec3(255.0)*c.a)/255.0, c.a) * colour
}`

type densePrograms struct{ ground, picture, sprite *ebiten.Shader }

// denseShaders are the shaders of a composition above density 1, nil when the
// graphics card does not take them all.
var denseShaders = sync.OnceValue(func() *densePrograms {
	ground, err := ebiten.NewShader([]byte(denseGroundShader))
	if err != nil {
		return nil
	}
	picture, err := ebiten.NewShader([]byte(densePictureShader))
	if err != nil {
		return nil
	}
	sprite, err := ebiten.NewShader([]byte(denseSpriteShader))
	if err != nil {
		return nil
	}
	return &densePrograms{ground, picture, sprite}
})

// blockUniforms are densePictureShader's uniforms by block side.
var blockUniforms = map[int]map[string]any{0: {"Block": float32(0)}, 2: {"Block": float32(2)}, 4: {"Block": float32(4)}}

// denseCellKey names a ground cell of a dense strip at one density, without
// light.
type denseCellKey struct {
	slot, sub int
	dirt      uint8 // as cacheKey's
	density   int
}

// denseCell is the dense texture of the cell (col, row) under word for a
// composition at density d and its own density; nil when no mod brought one.
// Past the read bound it is a held one of either density, or nil.
func (v *Viewer) denseCell(word uint16, col, row, d int) (*ebiten.Image, int) {
	src, _, cell := v.cellTexture(word, col, row)
	pic := v.set.DenseSlot(cell.slot)
	if src == nil || pic == nil {
		return nil, 1
	}
	key := denseCellKey{slot: cell.slot, sub: cell.sub, dirt: cell.dirt, density: min(d, pic.Density())}
	if tex := v.denseCells[key]; tex != nil {
		return v.textures.use(tex), key.density
	}
	if v.denseReads.full() {
		return heldDense(&v.textures, v.denseCells, func(d int) denseCellKey { key.density = d; return key })
	}
	defer v.denseReads.count(v.denseReads.now())
	pixels := v.denseCellPixels(key)
	if pixels == nil {
		return nil, 1
	}
	return uploadMapTexture(&v.textures, &v.denseCells, key, pixels), key.density
}

// denseCellPixels is key's picture under the install's dirt, each dirt pixel
// a block of density by density, inside the border of a ground texture; nil
// when the picture cannot be read.
func (v *Viewer) denseCellPixels(key denseCellKey) *image.RGBA {
	pic := v.set.DenseSlot(key.slot).Frame(key.sub, key.density, nil)
	if pic == nil {
		return nil
	}
	if key.dirt != 0 {
		dirt := v.set.Dirt.SubCell(int(key.dirt) - 1)
		for y := range pic.Rect.Dy() {
			for x := range pic.Rect.Dx() {
				at := dirt.Rect.Min.Add(image.Pt(x, y).Div(key.density))
				if dirt.ColorIndexAt(at.X, at.Y) != terrain.DirtTransparentIndex {
					pic.SetRGBA(x, y, paletteRGBA(dirt, at.X, at.Y))
				}
			}
		}
	}
	return paddedCellPixels(pic)
}

// denseGround draws the ground cells of one drawTiles call that a mod's
// dense strips hold.
type denseGround struct {
	density int
	target  shaderTarget
	op      ebiten.DrawTrianglesShaderOptions
}

// denseGround answers nil where the map is composed at density 1 or target
// takes no shader.
func (v *Viewer) denseGround(target triangleTarget) *denseGround {
	d := v.composedDensity()
	if d == 1 {
		return nil
	}
	shaded, ok := target.(shaderTarget)
	if !ok {
		return nil
	}
	tint := v.lightTint()
	g := &denseGround{density: d, target: shaded}
	g.op.Uniforms = map[string]any{"Tint": []float32{float32(tint[0]), float32(tint[1]), float32(tint[2])}}
	return g
}

// draw draws the cell (tx, ty) over verts, whose source is a cell of the
// install's size, and reports whether a dense picture was there.
func (g *denseGround) draw(v *Viewer, tx, ty int, verts [4]ebiten.Vertex) bool {
	img, density := v.denseCell(v.tileWord(tx, ty), tx, ty, g.density)
	if img == nil {
		return false
	}
	for i := range verts {
		verts[i].SrcX *= float32(density)
		verts[i].SrcY *= float32(density)
	}
	verts = terrainTextureVertices(verts)
	g.op.Images[0] = img
	g.target.DrawTrianglesShader(verts[:], quadIndices[:], denseShaders().ground, &g.op)
	return true
}

// groundLayerMargin is how many world pixels the ground layer reaches past
// each side of the composition, so that no smoothed sample reads off it.
const groundLayerMargin = 1

// groundLayerTarget is a recorder that draws the ground layer on the CPU.
type groundLayerTarget interface {
	drawGroundLayer(img *ebiten.Image, draw func(triangleTarget))
}

// composeGroundLayer draws the cells each visits as the map composed at
// density 1 draws them, over the composition's world rectangle and the margin,
// and returns that picture. Cells smoothed one by one from their own textures
// step at their borders; this picture blends there as inside a cell.
func (v *Viewer) composeGroundLayer(target triangleTarget, displaced bool, each func(func(tx, ty int)), density int) *ebiten.Image {
	saved := *v.cam
	defer func() { *v.cam = saved }()
	v.cam.Zoom = 1
	v.cam.X, v.cam.Y = saved.X-groundLayerMargin, saved.Y-groundLayerMargin
	v.cam.ViewW, v.cam.ViewH = saved.ViewW/density+2*groundLayerMargin, saved.ViewH/density+2*groundLayerMargin
	prev := v.groundLayer
	img := ensureLayerImage(&v.groundLayer, image.Pt(v.cam.ViewW, v.cam.ViewH))
	draw := func(t triangleTarget) { v.drawTiles(t, displaced, each, 1) }
	if r, ok := target.(groundLayerTarget); ok {
		r.drawGroundLayer(img, draw)
		return img
	}
	if img == prev {
		img.Clear()
	}
	draw(img)
	return img
}

// groundLayerVertices is the quad verts of a composition at density, reading
// the ground layer under its own place.
func groundLayerVertices(verts [4]ebiten.Vertex, density int, alpha float32) [4]ebiten.Vertex {
	for i := range verts {
		w := &verts[i]
		w.SrcX = w.DstX/float32(density) + groundLayerMargin
		w.SrcY = w.DstY/float32(density) + groundLayerMargin
		w.ColorR, w.ColorG, w.ColorB, w.ColorA = alpha, alpha, alpha, alpha
	}
	return verts
}

// denseSpriteKey names a frame of a dense picture at one density, in the
// colours of its table and without light. Copies of one frame share it.
type denseSpriteKey struct {
	frame   terrain.DenseFrame
	density int
}

// pixels are the frame's, nil when the picture cannot be read.
func (k denseSpriteKey) pixels() *image.RGBA {
	return k.frame.Picture.Frame(k.frame.Index, k.density, k.frame.Table)
}

// denseSprite is the texture of f for a composition at density d and its own
// density, nil when the picture cannot be read. Past the read bound it is a
// held one of either density, or nil.
func (v *Viewer) denseSprite(f *terrain.DenseFrame, d int) (*ebiten.Image, int) {
	key := denseSpriteKey{frame: *f, density: min(d, f.Picture.Density())}
	if tex := v.denseSprites[key]; tex != nil {
		return v.textures.use(tex), key.density
	}
	if v.denseReads.full() {
		return heldDense(&v.textures, v.denseSprites, func(d int) denseSpriteKey { key.density = d; return key })
	}
	defer v.denseReads.count(v.denseReads.now())
	pixels := key.pixels()
	if pixels == nil {
		return nil, 1
	}
	return uploadMapTexture(&v.textures, &v.denseSprites, key, pixels), key.density
}

// denseSpriteTarget is a recorder that draws a dense sprite on the CPU.
type denseSpriteTarget interface {
	drawDenseSprite(s staticScreenRect, img *ebiten.Image, verts [4]ebiten.Vertex, op *ebiten.DrawImageOptions)
}

// drawDenseSprite draws the dense picture of s where op puts its frame, lit at
// row, and reports whether there was one to draw. An effect of a .256 sheet is
// at row 0 with the tint EffectFrame.Tinted gives it.
func (v *Viewer) drawDenseSprite(target imageTarget, s staticScreenRect, row int, op *ebiten.DrawImageOptions) bool {
	d := v.composedDensity()
	if d == 1 {
		return false
	}
	var dense *terrain.DenseFrame
	tint, grey := v.lightTint(), false
	if s.Effect == nil {
		dense, grey = s.Frame.Dense, s.Frame.Grayscale
	} else if dense = s.Effect.Dense; dense != nil {
		if s.Effect.Own != nil {
			row = 0
		} else if dense.Table != nil {
			row, tint = 0, [3]uint8{}
		}
	}
	if dense == nil {
		return false
	}
	shaded, onCard := target.(shaderTarget)
	recorder, recorded := target.(denseSpriteTarget)
	if !onCard && !recorded {
		return false
	}
	img, density := v.denseSprite(dense, d)
	if img == nil {
		return false
	}
	verts := denseSpriteVertices(img.Bounds().Size(), density, op, row, tint, grey)
	if !onCard {
		recorder.drawDenseSprite(s, img, verts, op)
		return true
	}
	o := ebiten.DrawTrianglesShaderOptions{Blend: op.Blend, Images: [4]*ebiten.Image{img}}
	shaded.DrawTrianglesShader(verts[:], pictureIndices[:], denseShaders().sprite, &o)
	return true
}

// denseSpriteVertices is a picture of size, density of its pixels a side for
// one of the frame op places, as denseSpriteShader reads it at row under
// tint. The gain of a row is its distance from terrain.SpriteRowCount in
// eighths; the unlit row is a gain of one without tint. A grey frame has the
// gain below 0 and no tint.
func denseSpriteVertices(size image.Point, density int, op *ebiten.DrawImageOptions, row int, tint [3]uint8, grey bool) [4]ebiten.Vertex {
	gain := terrain.SpriteRowCount - row
	if row == spriteUnlit {
		gain, tint = terrain.SpriteRowCount/2, [3]uint8{}
	}
	if grey {
		gain, tint = -gain, [3]uint8{}
	}
	var out [4]ebiten.Vertex
	for i, p := range [4]image.Point{{}, {X: size.X}, {Y: size.Y}, size} {
		x, y := op.GeoM.Apply(float64(p.X)/float64(density), float64(p.Y)/float64(density))
		out[i] = ebiten.Vertex{DstX: float32(x), DstY: float32(y), SrcX: float32(p.X), SrcY: float32(p.Y),
			ColorR: op.ColorScale.R(), ColorG: op.ColorScale.G(), ColorB: op.ColorScale.B(), ColorA: op.ColorScale.A(),
			Custom0: float32(tint[0]), Custom1: float32(tint[1]), Custom2: float32(tint[2]), Custom3: float32(gain)}
	}
	return out
}

// pictureIndices are the two triangles of a picture's corners in reading
// order.
var pictureIndices = [6]uint16{0, 1, 2, 1, 3, 2}

// drawMapPicture draws a picture of the install's size on the map. Above
// density 1 it is drawn smooth with the Smoothing option on, and with it off
// every world pixel is one block, also under a shadow's shear.
func (v *Viewer) drawMapPicture(target imageTarget, img *ebiten.Image, op *ebiten.DrawImageOptions) {
	d := v.composedDensity()
	if d == 1 || !v.graphics.Smoothing && op.GeoM.Element(0, 1) == 0 {
		target.DrawImage(img, op)
		return
	}
	block := d
	if v.graphics.Smoothing {
		block, op.Filter = 0, ebiten.FilterLinear
	}
	shaded, ok := target.(shaderTarget)
	if !ok {
		target.DrawImage(img, op)
		return
	}
	verts := densePictureVertices(img.Bounds().Size(), op, float64(block))
	o := ebiten.DrawTrianglesShaderOptions{Blend: op.Blend, Uniforms: blockUniforms[block], Images: [4]*ebiten.Image{img}}
	shaded.DrawTrianglesShader(verts[:], pictureIndices[:], denseShaders().picture, &o)
}

// densePictureVertices is a picture of size as densePictureShader reads it
// under op: wider by the reach of a block's centre, so every block whose
// centre the picture covers is covered whole.
func densePictureVertices(size image.Point, op *ebiten.DrawImageOptions, block float64) [4]ebiten.Vertex {
	inv := op.GeoM
	inv.Invert()
	xx, yx, xy, yy := inv.Element(0, 0), inv.Element(1, 0), inv.Element(0, 1), inv.Element(1, 1)
	mx, my := (math.Abs(xx)+math.Abs(xy))*block/2, (math.Abs(yx)+math.Abs(yy))*block/2
	w, h := float64(size.X), float64(size.Y)
	var out [4]ebiten.Vertex
	for i, p := range [4][2]float64{{-mx, -my}, {w + mx, -my}, {-mx, h + my}, {w + mx, h + my}} {
		x, y := op.GeoM.Apply(p[0], p[1])
		out[i] = ebiten.Vertex{DstX: float32(x), DstY: float32(y), SrcX: float32(p[0]), SrcY: float32(p[1]),
			ColorR: op.ColorScale.R(), ColorG: op.ColorScale.G(), ColorB: op.ColorScale.B(), ColorA: op.ColorScale.A(),
			Custom0: float32(xx), Custom1: float32(yx), Custom2: float32(xy), Custom3: float32(yy)}
	}
	return out
}
