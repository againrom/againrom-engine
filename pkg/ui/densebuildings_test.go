package ui

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/terrain"
)

// repeatedSheet is a dense picture made of a sheet's own frames, each pixel a
// square of density by density; gone is one whose file cannot be read.
type repeatedSheet struct {
	frames  []*terrain.StaticFrame
	density int
	gone    bool
}

func (r *repeatedSheet) Density() int { return r.density }

func (r *repeatedSheet) Frame(i, density int) *image.RGBA {
	if r.gone {
		return nil
	}
	src := r.frames[i].RGBA()
	out := image.NewRGBA(image.Rect(0, 0, src.Rect.Dx()*density, src.Rect.Dy()*density))
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			out.SetRGBA(x, y, src.RGBAAt(x/density, y/density))
		}
	}
	return out
}

// buildingViewer is a lit flat map with a building of two by two frames, clear
// pixels in each and an edge frame on one, seen at zoom z. ground and
// building are the densities of a pack that repeats the pictures of the one
// and of the other, 0 for none.
func buildingViewer(t *testing.T, z float64, options GraphicsOptions, ground, building int) *Viewer {
	t.Helper()
	pal := make(color.Palette, 200)
	for i := range pal {
		pal[i] = color.RGBA{R: uint8(i * 37), G: uint8(i * 91), B: uint8(i*53 + 7), A: 255}
	}
	strip := &terrain.Strip{}
	for k := range 2 {
		c := image.NewPaletted(image.Rect(0, 0, terrain.CellSize, terrain.CellSize), pal)
		for i := range c.Pix {
			c.Pix[i] = uint8((i*7 + i/32*11 + k*29) % len(pal))
		}
		strip.SubCells = append(strip.SubCells, c)
	}
	ts := &terrain.Tileset{}
	ts.Slots[0] = strip
	if ground != 0 {
		ts.Dense = make([]terrain.DensePicture, terrain.SlotCount)
		ts.Dense[0] = repeatedStrip{strip, ground}
	}

	var frames []*terrain.StaticFrame
	for i := range 5 {
		f := spriteLightFrame(terrain.CellSize, terrain.CellSize)
		for k := range f.Pixels {
			if f.Pixels[k].Opaque {
				f.Pixels[k].Index += uint8(40 * i)
			}
		}
		frames = append(frames, f)
	}
	if building != 0 {
		sheet := &repeatedSheet{frames: frames, density: building}
		for i, f := range frames {
			f.Dense = &terrain.DenseFrame{Picture: sheet, Index: i}
		}
	}
	frames[2].Boundary = frames[4]
	set := new(terrain.StructureSet)
	set.Classes[1] = &terrain.StructureClass{TileWidth: 2, TileHeight: 1, FullHeight: 2, Frames: frames[:4]}

	words := make([]uint16, 24*24)
	for i := range words {
		words[i] = uint16(i % 2)
	}
	g := grid(24, 24, words...)
	g.Altitudes = make([]uint8, len(words))
	g.Structures = []terrain.StructureRecord{{ID: 1, X: 11 << 8, Y: 12 << 8, Key: 1}}
	v, err := NewViewerWithStatics("buildings", g, ts, nil, false, false, terrain.AnimGateTiles, set, true)
	if err != nil {
		t.Fatal(err)
	}
	layoutViewport(v, 320, 240)
	v.SetGraphicsOptions(options)
	v.cam.Zoom = z
	v.cam.CenterOn(12*terrain.CellSize, 12*terrain.CellSize)
	return v
}

// buildingComposition is the map's composition of v on the CPU, its density
// and the sprites it draws.
func buildingComposition(t *testing.T, v *Viewer) (pix *image.RGBA, density int, sprites []HeadlessArtDraw) {
	t.Helper()
	unit, _, ok := v.smoothMapPlacement()
	if !ok {
		t.Fatal("the map is not composed")
	}
	v.underCamera(unit, func() {
		var draws []HeadlessArtDraw
		var err error
		if pix, draws, err = v.headlessMapLayers(); err != nil {
			t.Fatal(err)
		}
		for _, d := range draws {
			if d.Kind == "sprite" {
				sprites = append(sprites, d)
			}
		}
	})
	return pix, int(unit.Zoom), sprites
}

// A mod's sharper buildings raise the density the map is composed at, with
// sharper ground beside them or alone. A sheet that repeats the original's
// pixels gives the original's frame, each pixel a block, at every row of
// light and tint, its half-clear edge too. The light makes no textures: one
// stands for each frame. A sheet that cannot be read leaves the original's
// picture.
func TestBuildingsAreDrawnAtTheDensityOfAModsSheets(t *testing.T) {
	type light struct {
		ambient uint8
		tint    [3]uint8
		row     int
	}
	lights := []light{{4, [3]uint8{90, 0, 200}, 1}, {34, [3]uint8{0, 60, 255}, 8}, {60, [3]uint8{}, 15}}
	bare, edged := GraphicsOptions{}, GraphicsOptions{Smoothing: true, HideShadows: true}
	for _, tc := range []struct {
		zoom             float64
		options          GraphicsOptions
		ground, building int
		want             int
	}{
		{1, bare, 4, 4, 1},
		{2, bare, 2, 2, 2}, {2, bare, 0, 4, 2}, {4, bare, 4, 4, 4}, {4, bare, 0, 4, 4}, {4, bare, 0, 2, 2}, {4, bare, 4, 2, 4},
		{2, edged, 2, 2, 2}, {4, edged, 4, 4, 4},
	} {
		plain := buildingViewer(t, tc.zoom, tc.options, 0, 0)
		v := buildingViewer(t, tc.zoom, tc.options, tc.ground, tc.building)
		frames := 4
		if tc.options.Smoothing {
			frames = 5
		}
		for _, l := range lights {
			for _, w := range []*Viewer{plain, v} {
				w.sun.Ambient, w.sun.SkyTint = l.ambient, l.tint
			}
			want, one, _ := buildingComposition(t, plain)
			got, d, sprites := buildingComposition(t, v)
			if one != 1 || d != tc.want || len(sprites) != frames {
				t.Fatalf("%+v: density %d with %d sprites, want %d with %d", tc, d, len(sprites), tc.want, frames)
			}
			for _, s := range sprites {
				if side := terrain.CellSize * min(d, tc.building); s.Shading != l.row || s.Pixels.Rect.Dx() != side {
					t.Fatalf("%+v: a frame %v at row %d, want %d pixels at row %d", tc, s.Pixels.Rect, s.Shading, side, l.row)
				}
			}
			sameBlocks(t, "building", got, want, d)
		}
		if tc.want == 1 {
			if len(v.denseSprites) != 0 {
				t.Fatalf("%+v: %d sharper textures at density 1", tc, len(v.denseSprites))
			}
			continue
		}
		unit, _, _ := v.smoothMapPlacement()
		dst := ebiten.NewImage(unit.ViewW, unit.ViewH)
		for i := range 10 {
			v.sun.Ambient, v.sun.SkyTint = uint8(6*i), [3]uint8{uint8(20 * i)}
			v.underCamera(unit, func() { v.drawArt(dst) })
		}
		if len(v.denseSprites) != frames || len(v.staticImages) != 0 {
			t.Fatalf("%+v: under ten lights %d textures and %d of the original's size, want %d and 0", tc, len(v.denseSprites), len(v.staticImages), frames)
		}
	}

	plain, v := buildingViewer(t, 2, bare, 0, 0), buildingViewer(t, 2, bare, 0, 2)
	v.structureSet.Classes[1].Frames[0].Dense.Picture.(*repeatedSheet).gone = true
	want, _, _ := buildingComposition(t, plain)
	got, d, _ := buildingComposition(t, v)
	if d != 2 || len(v.denseSprites) != 0 {
		t.Fatalf("a sheet that is gone: density %d, %d sharper textures", d, len(v.denseSprites))
	}
	sameBlocks(t, "gone", got, want, d)

	for _, tint := range [][3]uint8{{}, {1, 128, 255}, {90, 0, 200}} {
		for row := range terrain.SpriteRowCount {
			corners := denseSpriteVertices(image.Pt(64, 64), 2, &ebiten.DrawImageOptions{}, row, tint)
			for _, c := range corners[1:] {
				if c.Custom0 != corners[0].Custom0 || c.Custom1 != corners[0].Custom1 || c.Custom2 != corners[0].Custom2 || c.Custom3 != corners[0].Custom3 {
					t.Fatalf("row %d: the corners carry two lights", row)
				}
			}
			for ch := range 256 {
				// denseSpriteShader's rule for one channel.
				rule := func(tint float32) uint8 {
					return uint8(min(math.Floor(float64((float32(ch)+tint)*corners[0].Custom3/8)), 255))
				}
				got := color.RGBA{R: rule(corners[0].Custom0), G: rule(corners[0].Custom1), B: rule(corners[0].Custom2), A: 255}
				if want := terrain.SpriteRGBA(color.RGBA{R: uint8(ch), G: uint8(ch), B: uint8(ch), A: 255}, tint, row, false); got != want {
					t.Fatalf("channel %d at row %d under %v is %v, want %v", ch, row, tint, got, want)
				}
			}
		}
	}
	if c := denseSpriteVertices(image.Pt(64, 64), 2, &ebiten.DrawImageOptions{}, spriteUnlit, [3]uint8{9, 9, 9})[0]; c.Custom0 != 0 || c.Custom3 != 8 {
		t.Fatalf("the unlit row carries tint %v and gain %v", c.Custom0, c.Custom3)
	}
}
