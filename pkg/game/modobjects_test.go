package game

import (
	"image"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// A fixture mod's object classes join the install's set above its top
// placement byte, list in the editor's Trees and Decor palettes, save and
// load in a map's object grid, and draw their one frame at the cell.
func TestModObjectClassIsListedPlacedAndDrawn(t *testing.T) {
	x := contextInspector(t)
	install := &terrain.StaticClass{Width: 1, Height: 1,
		Frame: &terrain.StaticFrame{Width: 1, Height: 1, Pixels: []terrain.StaticPixel{{Opaque: true}}}}
	x.statics = &terrain.StaticSet{}
	x.statics.Classes[1] = install
	dir := copyFixture(t, "pine-grove")
	if err := x.SetMod(dir); err != nil || x.mod.contextIssue != "" {
		t.Fatalf("open: %v %q", err, x.mod.contextIssue)
	}
	const pine, bench = 2, 3
	p := x.statics.Classes[pine]
	if p == nil || p.Name != "Pine" || !p.Tree || p.Width != 64 || p.Height != 96 ||
		p.CenterX != 32 || p.CenterY != 80 || p.FireObject != -1 || len(p.Frames) != 1 ||
		p.Index != 0 || p.Frame != p.Frames[0] || p.Frame.Width != 64 || p.Frame.Height != 96 {
		t.Fatalf("pine class %+v", p)
	}
	b := x.statics.Classes[bench]
	if b == nil || b.Name != "Bench" || b.Tree || b.Width != 32 || b.Height != 32 ||
		b.CenterX != 16 || b.CenterY != 16 || b.FireObject != -1 || len(b.Frames) != 1 ||
		b.Index != 0 || b.Frame != b.Frames[0] || b.Frame.Width != 32 || b.Frame.Height != 32 {
		t.Fatalf("bench class %+v", b)
	}
	if x.statics.Classes[4] != nil {
		t.Fatal("a class stands above the rows' two bytes")
	}
	if got := x.statics.Classes[1]; got == nil || got.Name != "" || got.Tree || got.Width != 1 ||
		got.Height != 1 || got.CenterX != 0 || got.CenterY != 0 || got.Frame == nil || got.Frame.Width != 1 {
		t.Fatalf("the install's class changed: %+v", got)
	}
	rows := x.objectRows
	if len(rows) == 0 || rows[0].Code != 0 {
		t.Fatalf("the clear row is not first: %+v", rows)
	}
	foundPine, foundBench := false, false
	for _, r := range rows {
		switch r.Code {
		case pine:
			foundPine = r.Name == "Pine" && r.Palette == ui.PaletteTrees
		case bench:
			foundBench = r.Name == "Bench" && r.Palette == ui.PaletteObjects
		}
	}
	if !foundPine || !foundBench {
		t.Fatalf("rows %+v", rows)
	}

	overlay := make([]uint8, 8*8)
	overlay[3*8+3] = pine
	raw := synth.ALM(synth.ALMOptions{Width: 8, Height: 8, Name: "grove", Overlay: overlay})
	saved, err := alm.SaveForm(raw)
	if err != nil {
		t.Fatal(err)
	}
	m, err := alm.Open(saved)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Overlay) != len(overlay) || m.Overlay[3*8+3] != pine {
		t.Fatalf("loaded overlay %v", m.Overlay)
	}
	grid := terrain.Grid{Width: m.Width, Height: m.Height, Overlay: m.Overlay}
	places, _, _ := terrain.StaticPlacements(grid, x.statics, nil, 0, terrain.AnimGateTiles)
	if len(places) != 1 {
		t.Fatalf("placements %+v", places)
	}
	at := places[0]
	if at.Cell != (image.Pt(3, 3)) || at.Frame != p.Frame || at.Class != p ||
		at.Anchor != (image.Pt(32, 80)) || at.TopLeft != (image.Pt(80, 32)) {
		t.Fatalf("placement %+v", at)
	}
}
