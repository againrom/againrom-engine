package ui

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"againrom/pkg/render/backdrop"
	"againrom/pkg/render/terrain"
	"github.com/hajimehoshi/ebiten/v2"
)

func TestShroudPreservesStructureArtAboveTheTerrainMesh(t *testing.T) {
	g := grid(16, 16)
	g.Structures = []terrain.StructureRecord{{Key: 1}}
	frame := staticsFrame(32, 32, 1)
	frame.Palette[1] = color.RGBA{R: 192, G: 64, B: 32, A: 255}
	set := &terrain.StructureSet{}
	set.Classes[1] = &terrain.StructureClass{TileWidth: 1, TileHeight: 1, FullHeight: 2, Frames: []*terrain.StaticFrame{frame, frame}}
	v := newStructureViewer(t, g, set, true)
	v.SetUnshaded(true)
	v.cam.X, v.cam.Y, v.cam.Zoom, v.cam.ViewW, v.cam.ViewH = 0, -32, 1, 32, 96
	plane := make([]byte, 16*16)
	for i := range plane {
		plane[i] = FogVisible
	}
	v.SetFog(plane, 16, 16)
	if v.FogRevealed() {
		t.Fatal("fixture bypasses the shroud")
	}
	draws, err := v.HeadlessArtDraws()
	if err != nil {
		t.Fatal(err)
	}
	var source color.RGBA
	for _, d := range draws {
		if d.Kind != "sprite" || d.Frame != frame {
			continue
		}
		x, y := d.Geometry.Apply(0, 0)
		if x == 0 && y == 0 {
			source = d.Pixels.RGBAAt(1, 1)
		}
	}
	if source.A != 255 || source.R == 0 {
		t.Fatalf("structure supplied no opaque colored art at the view top: %v", source)
	}
	mask, err := v.HeadlessShroudMask()
	if err != nil {
		t.Fatal(err)
	}
	output := image.NewRGBA(mask.Bounds())
	output.SetRGBA(1, 1, source)
	draw.Draw(output, output.Bounds(), mask, mask.Bounds().Min, draw.Over)
	if got := output.RGBAAt(1, 1); got != source {
		t.Fatalf("all-visible fog cuts structure art above the mesh: final %v, source %v, shroud %v", got, source, mask.RGBAAt(1, 1))
	}
}

func TestShroudStillHidesUnseenTerrain(t *testing.T) {
	v, err := NewViewer("shroud", grid(16, 16), &terrain.Tileset{})
	if err != nil {
		t.Fatal(err)
	}
	v.cam.X, v.cam.Y, v.cam.Zoom, v.cam.ViewW, v.cam.ViewH = 0, 0, 1, 32, 32
	v.SetFog(make([]byte, 16*16), 16, 16)
	mask, err := v.HeadlessShroudMask()
	if err != nil {
		t.Fatal(err)
	}
	if got := mask.RGBAAt(16, 16); got != (color.RGBA{A: 255}) {
		t.Fatalf("unseen terrain shroud = %v, want opaque black", got)
	}
	v.SetFogReveal(true)
	mask, err = v.HeadlessShroudMask()
	if err != nil {
		t.Fatal(err)
	}
	if got := mask.RGBAAt(16, 16); got != (color.RGBA{}) {
		t.Fatalf("reveal still draws shroud %v", got)
	}
}

// TestShroudPassDrawsTheSpanRampThroughTheTable: a frontier cell with
// corners visible, explored, unseen and visible (levels 0, 8, 16, 0) is
// shrouded pixel by pixel on the integer span ramp, and each level keeps
// (16-L)/16 of the packed channels (TERR-FOG-037, TERR-FOG-083,
// TERR-FOG-084, DIV-515).
func TestShroudPassDrawsTheSpanRampThroughTheTable(t *testing.T) {
	if _, err := ebiten.NewShader([]byte(shroudShader)); err != nil {
		t.Fatalf("shroud shader: %v", err)
	}
	v, err := NewViewer("shroud ramp", grid(16, 16), &terrain.Tileset{})
	if err != nil {
		t.Fatal(err)
	}
	v.cam.X, v.cam.Y, v.cam.Zoom, v.cam.ViewW, v.cam.ViewH = 0, 0, 1, 96, 96
	plane := make([]byte, 16*16)
	for i := range plane {
		plane[i] = FogVisible
	}
	plane[1*16+2], plane[2*16+1] = FogExplored, FogUnseen
	v.SetFog(plane, 16, 16)
	mask, err := v.HeadlessShroudMask()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 32; i++ {
		for j := 0; j < 32; j++ {
			top, bottom := 128*i, 8192-256*i
			level := (top + 256 + j*((bottom-top)/32)) >> 9
			if got, want := mask.RGBAAt(32+i, 32+j).A, uint8((level*255+8)/16); got != want {
				t.Fatalf("pixel (%d,%d) of the frontier cell: alpha %d, want level %d as %d", i, j, got, level, want)
			}
		}
	}
	if got := mask.RGBAAt(80, 80).A; got != 0 {
		t.Fatalf("an all-visible cell is shrouded: alpha %d", got)
	}
	v.SetMissionScreen(MissionScreen{ShroudEdge: ShroudEdgeGradient})
	v.cam.X, v.cam.Y, v.cam.Zoom, v.cam.ViewW, v.cam.ViewH = 0, 0, 1, 96, 96
	if mask, err = v.HeadlessShroudMask(); err != nil {
		t.Fatal(err)
	}
	if got := mask.RGBAAt(32, 63).A; got != 247 {
		t.Fatalf("second game: the gradient's bottom-left pixel has alpha %d, want 31/32 of the unseen corner, 247", got)
	}
	for _, c := range []struct {
		level int
		in    color.RGBA
		want  color.RGBA
	}{
		{8, color.RGBA{248, 252, 248, 255}, color.RGBA{123, 125, 123, 255}},
		{16, color.RGBA{248, 252, 248, 255}, color.RGBA{0, 0, 0, 255}},
		{4, color.RGBA{128, 64, 32, 255}, color.RGBA{98, 48, 24, 255}},
	} {
		p := int(c.in.R)>>3<<11 | int(c.in.G)>>2<<5 | int(c.in.B)>>3
		at := image.Pt((c.level-1)%4*256+p%256, (c.level-1)/4*256+p/256)
		if got := shroudTable(backdrop.RGB565, backdrop.Full).RGBAAt(at.X, at.Y); got != c.want {
			t.Errorf("table row %d of %v = %v, want %v", c.level, c.in, got, c.want)
		}
		reduced, err := backdrop.NewLevel(backdrop.RGB565, backdrop.Reduced, uint8(c.level))
		if err != nil {
			t.Fatal(err)
		}
		if got, want := shroudTable(backdrop.RGB565, backdrop.Reduced).RGBAAt(at.X, at.Y), reduced.Color(c.in); got != want {
			t.Errorf("reduced table row %d of %v = %v, want %v", c.level, c.in, got, want)
		}
	}
}
