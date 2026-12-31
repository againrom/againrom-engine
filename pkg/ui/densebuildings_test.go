package ui

import (
	"image"
	"image/color"
	"math"
	"reflect"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/terrain"
)

// repeatedSheet is a dense picture made of a sheet's own frames, each pixel a
// square of density by density, and after them glow, partly clear; gone is one
// whose file cannot be read.
type repeatedSheet struct {
	frames  []*terrain.StaticFrame
	glow    *terrain.EffectFrame
	density int
	gone    bool
}

func (r *repeatedSheet) Density() int { return r.density }

func (r *repeatedSheet) Frame(i, density int, table *[256]color.RGBA) *image.RGBA {
	if r.gone {
		return nil
	}
	src := r.glow.RGBA()
	if i < len(r.frames) {
		f := *r.frames[i]
		if table != nil {
			f.Palette = *table
		}
		src = f.RGBA()
	}
	out := image.NewRGBA(image.Rect(0, 0, src.Rect.Dx()*density, src.Rect.Dy()*density))
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			out.SetRGBA(x, y, src.RGBAAt(x/density, y/density))
		}
	}
	return out
}

// spriteViewer is a lit flat map seen at zoom z. It holds a building of two by
// two frames, one with an edge; an object of two frames in turn; a sack; and
// five bodies of one frame: as it is, mirrored, in another owner's colours,
// petrified, and half-clear with its edge drawn always. A shot in its sheet's
// colours with an edge flies as it is and mirrored, one in the shared colours
// and a glow beside it, and the glow is a heal star too. ground and sprites are
// the densities of a pack that repeats the pictures of the one and of the
// others, 0 for none.
func spriteViewer(t *testing.T, z float64, options GraphicsOptions, ground, sprites int) *Viewer {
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
	for i := range 14 {
		f := spriteLightFrame(terrain.CellSize, terrain.CellSize)
		for k := range f.Pixels {
			if f.Pixels[k].Opaque {
				f.Pixels[k].Index += uint8(40 * i)
			}
		}
		frames = append(frames, f)
	}
	shot := func(f *terrain.StaticFrame) *terrain.EffectFrame {
		e := &terrain.EffectFrame{Width: f.Width, Height: f.Height}
		pic := f.RGBA()
		for i := range f.Pixels {
			c := pic.RGBAAt(i%f.Width, i/f.Width)
			e.Own = append(e.Own, c)
			if c.A != 0 {
				c = terrain.SpriteRGBA(c, [3]uint8{}, 0, false)
			}
			e.Pixels = append(e.Pixels, c)
		}
		return e
	}
	own, shared := shot(frames[11]), shot(frames[12])
	own.Boundary, shared.Own = frames[13], nil
	glow := &terrain.EffectFrame{Width: terrain.CellSize, Height: terrain.CellSize}
	for i := range glow.Width * glow.Height {
		a := uint8(i % 16 * 17)
		glow.Pixels = append(glow.Pixels, color.RGBA{R: a / 2, G: a / 3, B: a, A: a})
	}
	if sprites != 0 {
		sheet := &repeatedSheet{frames: frames, glow: glow, density: sprites}
		own.Dense = &terrain.DenseFrame{Picture: sheet, Index: 11}
		shared.Dense = &terrain.DenseFrame{Picture: sheet, Index: 12, Table: &frames[12].Palette}
		glow.Dense = &terrain.DenseFrame{Picture: sheet, Index: len(frames)}
		for i, f := range frames {
			f.Dense = &terrain.DenseFrame{Picture: sheet, Index: i}
		}
	}
	frames[2].Boundary = frames[4]
	body, edge := frames[5], frames[6]
	body.Boundary = edge
	theirs, theirEdge := *body, *edge
	for _, f := range []*terrain.StaticFrame{&theirs, &theirEdge} {
		for i, c := range f.Palette {
			f.Palette[i] = color.RGBA{R: c.B, G: c.R, B: c.G, A: c.A}
		}
		f.Dense = f.Dense.Recoloured(&f.Palette)
	}
	theirs.Boundary = &theirEdge
	stone, stoneEdge := *body, *edge
	stone.Grayscale, stoneEdge.Grayscale = true, true
	stone.Boundary = &stoneEdge
	objects := new(terrain.StaticSet)
	objects.Classes[1] = &terrain.StaticClass{Width: 64, Height: 64, CenterX: 32, CenterY: 60,
		Frame: frames[7], Frames: frames[7:9], Timeline: []int{0, 1}}
	set := new(terrain.StructureSet)
	set.Classes[1] = &terrain.StructureClass{TileWidth: 2, TileHeight: 1, FullHeight: 2, Frames: frames[:4]}

	words := make([]uint16, 24*24)
	for i := range words {
		words[i] = uint16(i % 2)
	}
	g := grid(24, 24, words...)
	g.Altitudes = make([]uint8, len(words))
	g.Overlay = make([]uint8, len(words))
	g.Overlay[12*24+11] = 1
	g.Structures = []terrain.StructureRecord{{ID: 1, X: 11 << 8, Y: 12 << 8, Key: 1}}
	v, err := NewViewerWithStatics("sprites", g, ts, objects, true, false, terrain.AnimGateAll, set, true)
	if err != nil {
		t.Fatal(err)
	}
	v.SetPictureDensity(max(ground, sprites))
	layoutViewport(v, 320, 240)
	v.SetGraphicsOptions(options)
	v.missionScreen.SharedSightSheet = true
	art := spriteLightUnitArt()
	v.SetEntities([]MapEntity{
		{ID: 1, Cell: image.Pt(11, 12), Art: art, Frame: body},
		{ID: 2, Cell: image.Pt(12, 12), Art: art, Frame: body, Mirror: true},
		{ID: 3, Cell: image.Pt(13, 12), Art: art, Frame: &theirs},
		{ID: 4, Cell: image.Pt(11, 13), Art: art, Frame: &stone, Stone: true},
		{ID: 5, Cell: image.Pt(12, 13), Art: art, Frame: body, Translucent: true, BoundaryAlways: true},
	})
	v.SetSackFrames(frames[9:10])
	v.SetSackBoundaries(frames[10:11])
	v.SetSacks([]MapSack{{Cell: image.Pt(12, 12)}})
	shots := &terrain.EffectSheet{Frames: []*terrain.EffectFrame{own, shared, glow}, Phases: 3, RotationPhases: 1,
		CenterX: terrain.CellSize / 2, CenterY: terrain.CellSize / 2}
	bolt := func(x, y, frame int, mirror bool) SpellBolt {
		at := image.Pt(x, y)
		return SpellBolt{Cell: at, To: at, Pos: at.Mul(ShotScale), Sheet: shots, Frame: frame, Mirror: mirror}
	}
	v.SetSpellBolts([]SpellBolt{bolt(11, 12, 0, false), bolt(12, 12, 0, true), bolt(12, 11, 1, false), bolt(11, 11, 2, false)})
	star := image.Pt(12, 12)
	v.SetHealSprites([]HealSprite{{Cell: star, Pos: star.Mul(ShotScale), Sheet: shots, Frame: 2}})
	v.cam.Zoom = z
	v.cam.CenterOn(12*terrain.CellSize, 12*terrain.CellSize)
	return v
}

// spriteComposition is the map's composition of v on the CPU with its heal
// stars, its density and the sprites and effects it draws.
func spriteComposition(t *testing.T, v *Viewer) (pix *image.RGBA, density int, sprites []HeadlessArtDraw) {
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
		stars := headlessArtTarget{v: v}
		v.drawHealArt(&stars)
		if stars.err != nil {
			t.Fatal(stars.err)
		}
		for _, d := range stars.draws {
			compositeHeadlessArt(pix, d)
		}
		for _, d := range append(draws, stars.draws...) {
			if d.Kind == "sprite" || d.Kind == "stone" || d.Kind == "effect" {
				sprites = append(sprites, d)
			}
		}
	})
	return pix, int(unit.Zoom), sprites
}

// A mod's sharper buildings, bodies, objects, sacks and shots raise the
// density the map is composed at, with sharper ground beside them or alone. A sheet that
// repeats the original's pixels gives the original's frame, each pixel a
// block, at every row of light and tint: mirrored, in another owner's colours,
// grey, half-clear and with its edge too. A shot takes the tint in its sheet's
// colours alone, and a glow keeps its coverage. The light makes no textures: one
// stands for each frame in each colours. What the pointer hits and what is
// marked as selected do not change. A sheet that cannot be read leaves the
// original's picture.
func TestSpritesAreDrawnAtTheDensityOfAModsSheets(t *testing.T) {
	type light struct {
		ambient uint8
		tint    [3]uint8
		row     int
	}
	lights := []light{{4, [3]uint8{90, 0, 200}, 1}, {34, [3]uint8{0, 60, 255}, 8}, {60, [3]uint8{}, 15}}
	bare, edged := GraphicsOptions{}, GraphicsOptions{Smoothing: true, HideShadows: true}
	for _, tc := range []struct {
		zoom            float64
		options         GraphicsOptions
		ground, sprites int
		want            int
	}{
		{1, bare, 4, 4, 1},
		{2, bare, 2, 2, 2}, {2, bare, 0, 4, 2}, {4, bare, 4, 4, 4}, {4, bare, 0, 4, 4}, {4, bare, 0, 2, 2}, {4, bare, 4, 2, 4},
		{2, edged, 2, 2, 2}, {4, edged, 4, 4, 4},
	} {
		plain := spriteViewer(t, tc.zoom, tc.options, 0, 0)
		v := spriteViewer(t, tc.zoom, tc.options, tc.ground, tc.sprites)
		draws, textures := 19, 14
		if tc.options.Smoothing {
			draws, textures = 25, 17
		}
		for _, l := range lights {
			for _, w := range []*Viewer{plain, v} {
				w.sun.Ambient, w.sun.SkyTint = l.ambient, l.tint
			}
			want, one, _ := spriteComposition(t, plain)
			got, d, sprites := spriteComposition(t, v)
			if one != 1 || d != tc.want || len(sprites) != draws {
				t.Fatalf("%+v: density %d with %d sprites, want %d with %d", tc, d, len(sprites), tc.want, draws)
			}
			for _, s := range sprites {
				shot := s.Effect != nil || s.Frame == v.spellBolts[0].Sheet.Frames[0].Boundary
				if side := terrain.CellSize * min(d, tc.sprites); s.Shading != l.row && !shot || s.Pixels.Rect.Dx() != side {
					t.Fatalf("%+v: a frame %v at row %d, want %d pixels at row %d", tc, s.Pixels.Rect, s.Shading, side, l.row)
				}
			}
			sameBlocks(t, "sprites", got, want, d)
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
			v.anim.AdvanceOne()
			v.underCamera(unit, func() { v.drawArt(dst) })
		}
		if small := len(v.staticImages) + len(v.stoneImages) + len(v.effectImages); len(v.denseSprites) != textures || small != 0 {
			t.Fatalf("%+v: under ten lights %d textures and %d of the original's size, want %d and 0", tc, len(v.denseSprites), small, textures)
		}
		hits := map[InspectionSubject]bool{}
		for i := range 320 * 240 / 16 {
			x, y := i%80*4, i/80*4
			was, _ := plain.hoverAt(x, y)
			if is, _ := v.hoverAt(x, y); is != was {
				t.Fatalf("%+v: the pointer at (%d,%d) hits %v, want %v", tc, x, y, is, was)
			}
			hits[was] = true
		}
		plain.SelectAlone(2)
		v.SelectAlone(2)
		if was := plain.selectionScreenRects(); len(hits) < 3 || len(was) == 0 || !reflect.DeepEqual(v.selectionScreenRects(), was) {
			t.Fatalf("%+v: hits %v, the selection's mark %v, want %v", tc, hits, v.selectionScreenRects(), was)
		}
	}

	plain, v := spriteViewer(t, 2, bare, 0, 0), spriteViewer(t, 2, bare, 0, 2)
	v.structureSet.Classes[1].Frames[0].Dense.Picture.(*repeatedSheet).gone = true
	want, _, _ := spriteComposition(t, plain)
	got, d, _ := spriteComposition(t, v)
	if d != 2 || len(v.denseSprites) != 0 {
		t.Fatalf("a sheet that is gone: density %d, %d sharper textures", d, len(v.denseSprites))
	}
	sameBlocks(t, "gone", got, want, d)

	for _, tint := range [][3]uint8{{}, {1, 128, 255}, {90, 0, 200}} {
		for row := range terrain.SpriteRowCount {
			corners := denseSpriteVertices(image.Pt(64, 64), 2, &ebiten.DrawImageOptions{}, row, tint, false)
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
	for row := range terrain.SpriteRowCount {
		gain := denseSpriteVertices(image.Pt(64, 64), 2, &ebiten.DrawImageOptions{}, row, [3]uint8{1, 128, 255}, true)[0].Custom3
		for sum := range 3*255 + 1 {
			c := color.RGBA{R: uint8(min(sum, 255)), G: uint8(min(max(sum-255, 0), 255)), B: uint8(max(sum-510, 0)), A: 255}
			// denseSpriteShader's rule for a grey frame; a quotient a little
			// off, as a card may give it, is cut to the same grey.
			for _, off := range []float32{-0.01, 0, 0.01} {
				grey := uint8(min(math.Floor(float64((0.5-float32(sum)*gain)/24+off)), 255))
				if want := terrain.SpriteRGBA(c, [3]uint8{}, row, true); gain >= 0 || want != (color.RGBA{R: grey, G: grey, B: grey, A: 255}) {
					t.Fatalf("%v at row %d is grey %d with a gain of %v, want %v", c, row, grey, gain, want)
				}
			}
		}
	}
	if c := denseSpriteVertices(image.Pt(64, 64), 2, &ebiten.DrawImageOptions{}, spriteUnlit, [3]uint8{9, 9, 9}, false)[0]; c.Custom0 != 0 || c.Custom3 != 8 {
		t.Fatalf("the unlit row carries tint %v and gain %v", c.Custom0, c.Custom3)
	}
}
