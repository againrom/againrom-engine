package game

import (
	"image/color"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// frameInk is the colour of the first opaque pixel of f.
func frameInk(t *testing.T, f *terrain.StaticFrame) color.RGBA {
	t.Helper()
	for _, p := range f.Pixels {
		if p.Opaque {
			return f.Palette[p.Index]
		}
	}
	t.Fatal("a frame with no opaque pixel")
	return color.RGBA{}
}

// A fixture mod's structure class joins the install's set and Buildings table
// above the install's ids, lists in the editor's Structures palette, is
// placed on a map that saves and loads, resolves its footprint and health, and
// draws its destroyed picture once the structure is ruined.
func TestModStructureClassIsPlacedAndDrawnDestroyed(t *testing.T) {
	x := contextInspector(t)
	x.structures = &terrain.StructureSet{}
	x.structures.Classes[1] = &terrain.StructureClass{ID: 1, Name: "Hut", TileWidth: 1, TileHeight: 1, FullHeight: 1}
	x.table.Buildings = append(dbCollection{{}, {name: "Hut", params: []int32{1, 1, 0, 50, 1, 1}}}, make(dbCollection, 63)...)
	dir := copyFixture(t, "stone-tower")
	if err := x.SetMod(dir); err != nil || x.mod.contextIssue != "" {
		t.Fatalf("open: %v %q", err, x.mod.contextIssue)
	}
	const id = 65
	class := x.structures.Classes[id]
	if class == nil || class.Name != "Stone tower" || class.TileWidth != 1 || class.FullHeight != 2 || len(class.Frames) != 4 || class.Indestructible {
		t.Fatalf("class %+v", class)
	}
	if x.structures.Classes[1] == nil || x.structures.Classes[1].Name != "Hut" {
		t.Fatal("the install's class changed")
	}
	if hp, ok := mapload.StructureMaxHealth(x.table, id); !ok || hp != 100 {
		t.Fatalf("health %d %v", hp, ok)
	}
	// Ids 66 to 77 are the world's own kinds: the next classes skip them.
	for i, want := range []int{id, 78, 79} {
		if c := x.structures.Classes[want]; c == nil || c.Name != []string{"Stone tower", "Stone wall", "Stone gate"}[i] {
			t.Fatalf("class %d: %+v", want, c)
		}
	}
	for k := id + 1; k < 78; k++ {
		if x.structures.Classes[k] != nil {
			t.Fatalf("class %d takes a behaviour id", k)
		}
	}
	plain := mapload.Structures(&alm.Map{Objects: []alm.Object{{X: 1 << 8, Y: 1 << 8, Kind: 78}, {X: 3 << 8, Y: 1 << 8, Kind: 79}, {X: 5 << 8, Y: 1 << 8, Kind: id}}}, x.table)
	for i, hp := range []uint16{40, 60, 100} {
		if s := plain[i]; s.UseAmount != 0 || s.Usable() || s.Field42 != hp || s.MaxHealth != hp {
			t.Fatalf("structure %d: %+v", i, s)
		}
	}
	palettes, unsettled := structurePalettes(x.structures, x.table, x.editorTables())
	if palettes[id] != ui.PaletteStructures || unsettled[id] != "" {
		t.Fatalf("palette %v %q", palettes[id], unsettled[id])
	}

	saved := synth.ALM(synth.ALMOptions{Width: 8, Height: 8, Name: "tower", Objects: []synth.ALMObject{{X: 3 << 8, Y: 3 << 8, Kind: id}}})
	if saved, err := alm.SaveForm(saved); err != nil {
		t.Fatal(err)
	} else if m, err := alm.Open(saved); err != nil || len(m.Objects) != 1 || m.Objects[0].Kind != id {
		t.Fatalf("loaded %+v %v", m, err)
	} else if fp, _ := mapload.Footprints(m, x.table); len(fp) != 1 || fp[0].Width != 1 || fp[0].Height != 1 || fp[0].Blocking != 1 {
		t.Fatalf("footprint %+v", fp)
	} else {
		grid := terrain.Grid{Width: 8, Height: 8, Structures: StructureRecords(m.Objects)}
		places, _, animated := terrain.StructurePlacements(grid, x.structures, nil, 0)
		if len(places) == 0 {
			t.Fatal("no placement")
		}
		whole := frameInk(t, places[0].Frame)
		ruined := terrain.AnimateStructureStates(nil, places, animated, 0, false, false, map[uint32]bool{places[0].StructureID: true})
		if frameInk(t, ruined[0].Frame) == whole || frameInk(t, ruined[0].Frame) != (color.RGBA{R: 90, G: 80, B: 70, A: 255}) {
			t.Fatalf("ruined ink %v, whole %v", frameInk(t, ruined[0].Frame), whole)
		}
	}
}
