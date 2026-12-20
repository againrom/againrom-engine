package terrain_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image/color"
	"testing"

	"againrom/pkg/render/terrain"
)

// compositeDigest is one render's geometry and every pixel as one hex digest:
// the image rectangle, the placeholder count, the vertical origin and each
// pixel in row-major order.
func compositeDigest(r *terrain.Render) string {
	h := sha256.New()
	b := r.Image.Bounds()
	fmt.Fprintf(h, "%v %d %d;", b, r.Placeholders, r.OriginY)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := r.Image.RGBAAt(x, y)
			fmt.Fprintf(h, "%d,%d,%d,%d;", c.R, c.G, c.B, c.A)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// overlayFrameDigest is the frame pixel each overlay spell draws over a grid
// of counters and cells, as one hex digest. Every frame of a fixture sheet
// carries its own colour, so the digest pins the frame the law selects.
func overlayFrameDigest() string {
	h := sha256.New()
	for _, s := range []struct {
		spell, phases int
	}{
		{terrain.WallFireSpell, 11},
		{terrain.WallFireSpell, 0},
		{7, 4}, {8, 4}, {19, 4},
	} {
		frames := make([]*terrain.EffectFrame, s.phases)
		for i := range frames {
			frames[i] = &terrain.EffectFrame{Width: 1, Height: 1,
				Pixels: []color.RGBA{{R: uint8(s.spell), G: uint8(i), B: 1, A: 0xff}}}
		}
		sheet := &terrain.EffectSheet{Frames: frames, Phases: s.phases}
		for counter := 0; counter < 40; counter++ {
			for _, cell := range [][2]int{{0, 0}, {1, 2}, {5, 5}, {7, 3}, {9, 4}} {
				frame, ok := terrain.OverlayFrame(s.spell, sheet.Phases, counter, cell[0], cell[1])
				if !ok {
					fmt.Fprintf(h, "%d,%d,%d,%d:refused;", s.spell, counter, cell[0], cell[1])
					continue
				}
				f := sheet.Frame(frame)
				if f == nil {
					fmt.Fprintf(h, "%d,%d,%d,%d:absent;", s.spell, counter, cell[0], cell[1])
					continue
				}
				c := f.RGBA().RGBAAt(0, 0)
				fmt.Fprintf(h, "%d,%d,%d,%d:%d,%d,%d,%d;", s.spell, counter, cell[0], cell[1], c.R, c.G, c.B, c.A)
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// TestTheTerrainCompositorAndOverlayFramesKeepTheirPixels pins the pixels of
// the render paths this change touches: the four entry points of the one
// terrain compositor, with the mesh and the light as values, and the frame
// each overlay spell draws under its row. No pixel of either may move.
func TestTheTerrainCompositorAndOverlayFramesKeepTheirPixels(t *testing.T) {
	t.Parallel()

	ts := terrain.LoadTileset(compositeSource())
	const W, H = 4, 3
	tiles := make([]uint16, W*H)
	for i := range tiles {
		tiles[i] = tileWord(0, 0, i%4)
	}
	tiles[2] |= terrain.ImpassableBit
	tiles[5] = tileWord(8, 0, 1)
	tiles[9] = tileWord(1, 0, 0)
	g := terrain.Grid{Width: W, Height: H, Tiles: tiles}
	heights := make([]uint8, W*H)
	for i := range heights {
		heights[i] = uint8(i * 8)
	}

	wantComposite := map[string]string{
		"Composite":             "69fde9ea78bd7fcdbfd63be036c3cd17742014d7930b159a1a000653e43d67db",
		"CompositeLit":          "cd8cb4183da20741d64f4c656f7bf2914ff6f982ebc2b7bf5b56c1ec78a38c36",
		"CompositeProjected":    "7f689645b381fbc876d3aec0db21bb87360257b7a5ff39f0032363beb3cea96d",
		"CompositeProjectedLit": "21c014d0bb7129ee71a64b57c45180d199760c77c50ccbe98742a31a44aab77b",
	}
	for _, e := range projAllEntries() {
		r, err := e.compose(ts, g, heights, terrain.DefaultDaytime, 1)
		if err != nil {
			t.Fatalf("%s: %v", e.name, err)
		}
		if got := compositeDigest(r); got != wantComposite[e.name] {
			t.Errorf("%s pixels digest %s, want %s", e.name, got, wantComposite[e.name])
		}
	}

	const wantOverlay = "639a371b1ed04fbd12b7a55d7a25de6366be0a3897eb86d67f8fbbf2eb58d22f"
	if got := overlayFrameDigest(); got != wantOverlay {
		t.Errorf("overlay frame pixels digest %s, want %s", got, wantOverlay)
	}
}
