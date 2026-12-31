package ui

import (
	"image"
	"image/color"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/camera"
	"againrom/pkg/render/terrain"
)

// repeatedStrip is a dense picture made of a strip's own pixels, each a
// square of density by density.
type repeatedStrip struct {
	strip   *terrain.Strip
	density int
}

func (r repeatedStrip) Density() int { return r.density }

func (r repeatedStrip) Frame(i, density int, _ *[256]color.RGBA) *image.RGBA {
	cell := r.strip.SubCell(i)
	out := image.NewRGBA(image.Rect(0, 0, terrain.CellSize*density, terrain.CellSize*density))
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			out.SetRGBA(x, y, paletteRGBA(cell, x/density, y/density))
		}
	}
	return out
}

// denseViewer is a lit 24 by 24 cell map of two strips with burnt ground, a
// body, a sack and their shadows, its light tinted, seen at zoom z with
// Smoothing off. The strips stand in slots 0 and 4, those of the words'
// groups 0 and 1; pack gives the ones it names their own pixels as dense
// pictures.
func denseViewer(t *testing.T, z float64, altitude func(x int) uint8, density int, pack ...int) *Viewer {
	t.Helper()
	pal := make(color.Palette, 200)
	for i := range pal {
		pal[i] = color.RGBA{R: uint8(i * 37), G: uint8(i * 91), B: uint8(i*53 + 7), A: 255}
	}
	strip := func(seed, n int) *terrain.Strip {
		s := &terrain.Strip{}
		for k := range n {
			c := image.NewPaletted(image.Rect(0, 0, terrain.CellSize, terrain.CellSize), pal)
			for i := range c.Pix {
				c.Pix[i] = uint8((i*seed + i/32*11 + k*29) % len(pal))
			}
			s.SubCells = append(s.SubCells, c)
		}
		return s
	}
	ts := &terrain.Tileset{Dirt: strip(3, 4)}
	ts.Slots[0], ts.Slots[4] = strip(7, 2), strip(13, 2)
	for _, slot := range pack {
		if ts.Dense == nil {
			ts.Dense = make([]terrain.DensePicture, terrain.SlotCount)
		}
		ts.Dense[slot] = repeatedStrip{ts.Slots[slot], density}
	}
	words := make([]uint16, 24*24)
	for i := range words {
		words[i] = slotWord(i/24%2) + uint16(i%2)
	}
	g := grid(24, 24, words...)
	g.Altitudes = make([]uint8, len(words))
	for i := range g.Altitudes {
		g.Altitudes[i] = altitude(i % 24)
	}
	v, err := NewViewer("dense", g, ts)
	if err != nil {
		t.Fatal(err)
	}
	if len(pack) != 0 {
		v.SetPictureDensity(density)
	}
	layoutViewport(v, 640, 480)
	v.SetGraphicsOptions(GraphicsOptions{})
	v.sun.SkyTint = [3]uint8{90, 0, 200}
	v.SetScorchedCells([]uint16{11<<8 | 12, 12<<8 | 11})
	art := spriteLightUnitArt()
	v.SetEntities([]MapEntity{{ID: 1, Cell: image.Pt(12, 12), Art: art, Frame: art.Frames[0]}})
	v.SetSackFrames([]*terrain.StaticFrame{spriteLightFrame(9, 7)})
	v.SetSacks([]MapSack{{Cell: image.Pt(13, 11)}})
	v.cam.Zoom = z
	v.cam.CenterOn(v.cellWorldCentre(image.Pt(12, 12)))
	return v
}

// denseComposition is the map's composition of v on the CPU and its density.
func denseComposition(t *testing.T, v *Viewer) (pix *image.RGBA, density int) {
	t.Helper()
	unit, op, ok := v.smoothMapPlacement()
	if !ok || op.GeoM.Element(0, 0) != v.cam.Zoom/unit.Zoom {
		t.Fatalf("placement %v, scale %v at zoom %v of a composition at %v", ok, op.GeoM.Element(0, 0), v.cam.Zoom, unit.Zoom)
	}
	kinds := map[string]int{}
	v.underCamera(unit, func() {
		var draws []HeadlessArtDraw
		var err error
		if pix, draws, err = v.headlessMapLayers(); err != nil {
			t.Fatal(err)
		}
		for _, d := range draws {
			kinds[d.Kind]++
		}
	})
	if kinds["sprite"] != 2 || kinds["shadow"] != 2 {
		t.Fatalf("the frame draws %v, want a body, a sack and their shadows", kinds)
	}
	return pix, int(unit.Zoom)
}

func sameBlocks(t *testing.T, name string, got, want *image.RGBA, k int) {
	t.Helper()
	if got.Rect.Dx() != want.Rect.Dx()*k || got.Rect.Dy() != want.Rect.Dy()*k {
		t.Fatalf("%s: composition %v, want %d times %v", name, got.Rect, k, want.Rect)
	}
	for y := range got.Rect.Dy() {
		for x := range got.Rect.Dx() {
			if g, w := got.RGBAAt(x, y), want.RGBAAt(x/k, y/k); g != w {
				t.Fatalf("%s: pixel (%d,%d) is %v, want %v", name, x, y, g, w)
			}
		}
	}
}

// A mod's ground pictures raise the density the map is composed at from 1.5
// window pixels for one of the map's, here at a zoom of 1.5. Pictures that repeat the original's pixels change nothing the
// eye can see: on flat ground every pixel of the frame at density 1 becomes a
// block, with a pack of every strip and with one that lacks a strip, and on a
// slope the frame is that of the original's pictures drawn at the density.
// Textures that do not fit the ledger lower the density in the next frame,
// until the zoom changes, and those of the higher density are gone. Textures
// another density left behind go first and do not lower it.
func TestMapIsComposedAtTheDensityOfAModsGround(t *testing.T) {
	flat := func(int) uint8 { return 0 }
	for _, tc := range []struct {
		zoom       float64
		pack, want int
	}{{1, 4, 1}, {1.4, 4, 1}, {1.5, 4, 2}, {2, 2, 2}, {2, 4, 2}, {3, 4, 4}, {4, 2, 2}, {4, 4, 4}} {
		plain, d := denseComposition(t, denseViewer(t, tc.zoom, flat, 1))
		if d != 1 {
			t.Fatalf("zoom %v without a pack is composed at %d", tc.zoom, d)
		}
		for _, slots := range [][]int{{0, 4}, {0}} {
			v := denseViewer(t, tc.zoom, flat, tc.pack, slots...)
			got, d := denseComposition(t, v)
			if d != tc.want || (len(v.denseCells) != 0) != (d > 1) {
				t.Fatalf("zoom %v, pack of %d: density %d with %d dense cells, want %d", tc.zoom, tc.pack, d, len(v.denseCells), tc.want)
			}
			for key := range v.denseCells {
				if !slices.Contains(slots, key.slot) {
					t.Fatalf("a dense cell %+v of a strip the pack lacks", key)
				}
			}
			sameBlocks(t, "flat", got, plain, d)
		}
	}
	// A rise of an odd number of pixels a cell puts no pixel's centre on the
	// edge of a texel.
	slope := func(x int) uint8 { return uint8(5 * x) }
	want, _ := denseComposition(t, denseViewer(t, 4, slope, 4, 0))
	for _, slots := range [][]int{{0, 4}, {4}} {
		got, _ := denseComposition(t, denseViewer(t, 4, slope, 4, slots...))
		sameBlocks(t, "slope", got, want, 1)
	}

	blit := blitSmoothMap
	t.Cleanup(func() { blitSmoothMap = blit })
	blitSmoothMap = func(_, _ *ebiten.Image, _ *ebiten.DrawImageOptions, _ frameFilter) {}
	v := denseViewer(t, 3.5, flat, 4, 0, 4)
	v.SetGraphicsOptions(GraphicsOptions{Smoothing: true})
	dst := ebiten.NewImage(v.cam.ViewW, v.cam.ViewH)
	frame := func(name string, limit int64, want int) {
		t.Helper()
		v.textures.limit = limit
		if v.drawMap(dst); v.mapDensity() != want {
			t.Fatalf("%s: density %d, want %d", name, v.mapDensity(), want)
		}
		for key := range v.denseCells {
			if key.density != want {
				t.Fatalf("%s: a texture of density %d stays at %d", name, key.density, want)
			}
		}
	}
	frame("the first frame", 0, 4)
	held := v.textures.bytes
	frame("pressure at 4", held-1, 2)
	v.cam.Zoom, v.textures.limit = 4, held
	if v.drawMap(dst); v.mapDensity() != 4 || v.textures.bytes <= held {
		t.Fatalf("after a zoom: density %d with %d bytes, want 4 and more than %d", v.mapDensity(), v.textures.bytes, held)
	}
	frame("textures of density 2 left behind", held, 4)
	frame("pressure at 4 again", held-1, 2)
	frame("pressure at 2", v.textures.bytes-1, 1)
	v.cam.Zoom = 3.5
	frame("another zoom", v.textures.limit, 4)
}

// Where a mod brought sharper pictures but none of the ground, the ground of
// the composition is that of density 1 scaled once: with Smoothing on two
// plain cells blend across their border as inside a cell, on flat ground and
// on a slope, out to the composition's rim.
func TestPlainGroundBlendsAcrossCellBordersAboveDensityOne(t *testing.T) {
	for name, altitude := range map[string]func(int) uint8{
		"flat":  func(int) uint8 { return 0 },
		"slope": func(x int) uint8 { return uint8(5 * x) },
	} {
		v := denseViewer(t, 2, altitude, 1)
		v.SetPictureDensity(2)
		v.SetGraphicsOptions(GraphicsOptions{Smoothing: true})
		v.SetEntities(nil)
		v.SetSacks(nil)
		unit, _, ok := v.smoothMapPlacement()
		if !ok || unit.Zoom != 2 {
			t.Fatalf("%s: placement %v at %v, want a composition at 2", name, ok, unit.Zoom)
		}
		ground := unit
		ground.Zoom, ground.X, ground.Y = 1, unit.X-1, unit.Y-1
		ground.ViewW, ground.ViewH = unit.ViewW/2+2, unit.ViewH/2+2
		compose := func(c camera.Camera) (pix *image.RGBA) {
			v.underCamera(c, func() {
				var err error
				if pix, _, err = v.headlessMapLayers(); err != nil {
					t.Fatal(err)
				}
			})
			return pix
		}
		got, plain := compose(unit), compose(ground)
		for y := range got.Rect.Dy() {
			for x := range got.Rect.Dx() {
				s := samplePicture(plain, (float64(x)+0.5)/2+1, (float64(y)+0.5)/2+1, ebiten.FilterLinear)
				g := got.RGBAAt(x, y)
				for i, c := range [3]uint8{g.R, g.G, g.B} {
					if math.Abs(float64(c)-s[i]) > 1 {
						t.Fatalf("%s: pixel (%d,%d) is %v, want %v", name, x, y, g, s)
					}
				}
			}
		}
	}
}

// A map frame after the first reads new dense pictures for a bounded time, the
// other density standing in after a zoom step. A picture costs 5 ms here.
func TestMapFrameReadsNewDensePicturesForABoundedTime(t *testing.T) {
	blit := blitSmoothMap
	t.Cleanup(func() { blitSmoothMap = blit })
	blitSmoothMap = func(_, _ *ebiten.Image, _ *ebiten.DrawImageOptions, _ frameFilter) {}
	v := denseViewer(t, 3.5, func(int) uint8 { return 0 }, 4, 0, 4)
	var now time.Time
	v.denseReads.clock = func() time.Time { now = now.Add(5 * time.Millisecond); return now }
	// A far corner of two more strips, eight pictures the first view lacks.
	for _, slot := range []int{8, 12} {
		s := &terrain.Strip{}
		s.SubCells = append(append(s.SubCells, v.set.Slots[0].SubCells...), v.set.Slots[4].SubCells...)
		v.set.Slots[slot], v.set.Dense[slot] = s, repeatedStrip{s, 4}
	}
	for y := range 8 {
		for x := range 8 {
			v.grid.Tiles[y*24+x] = slotWord(2+y%2) + uint16(x%4)
		}
	}
	dst := ebiten.NewImage(v.cam.ViewW, v.cam.ViewH)
	far := func(density int) (n int) {
		for key := range v.denseCells {
			if key.slot >= 8 && key.density == density {
				n++
			}
		}
		return n
	}
	v.drawMap(dst)
	first := len(v.denseCells)
	if first <= 3 || far(4) != 0 {
		t.Fatalf("the first frame read %d pictures, %d of the far corner: want every one of its view", first, far(4))
	}
	v.cam.CenterOn(v.cellWorldCentre(image.Pt(3, 3)))
	for _, want := range []int{3, 6, 8, 8} {
		if v.drawMap(dst); far(4) != want || len(v.denseCells) != first+want {
			t.Fatalf("after the jump: %d far and %d held, want %d and %d", far(4), len(v.denseCells), want, first+want)
		}
	}

	v.cam.Zoom = 2
	v.cam.CenterOn(v.cellWorldCentre(image.Pt(3, 3)))
	held := len(v.denseCells)
	v.drawMap(dst)
	if got := len(v.denseCells) - held; got != 3 {
		t.Fatalf("the frame after the zoom step read %d pictures, want 3", got)
	}
	stoodIn := 0
	for key, tex := range v.denseCells {
		twin := key
		twin.density = 2
		if key.slot >= 8 && key.density == 4 && v.denseCells[twin] == nil {
			if tex.frame != v.textures.frame {
				t.Fatalf("%+v was not drawn while its density 2 is unread", key)
			}
			stoodIn++
		}
	}
	if stoodIn == 0 {
		t.Fatal("no picture of density 4 stood in")
	}
	for range 40 {
		v.drawMap(dst)
	}
	if far(2) != 8 {
		t.Fatalf("%d far pictures of density 2, want all 8", far(2))
	}

	// A sprite reads by the same bound, only inside a map frame.
	sheet := repeatedStrip{v.set.Slots[0], 4}
	dense := &terrain.DenseFrame{Picture: sheet}
	v.denseReads.armed, v.denseReads.spent = true, denseReadBound
	if img, _ := v.denseSprite(dense, 4); img != nil {
		t.Fatal("a sprite was read past the bound")
	}
	v.denseReads.armed = false
	want, _ := v.denseSprite(dense, 4)
	v.denseReads.armed = true
	if img, density := v.denseSprite(dense, 2); want == nil || img != want || density != 4 {
		t.Fatalf("past the bound a sprite is drawn at %d, want its texture of density 4", density)
	}
	v.denseReads.armed = false
	v.drawMap(dst)
	if v.denseReads.armed {
		t.Fatal("the bound stays in force after the frame")
	}
}
