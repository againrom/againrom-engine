package game

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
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

// modStructureFront is a front end over a fresh map holding two objects of one
// mod class, with the class added by setModClasses as the launch adds it.
func modStructureFront(t *testing.T, row mod.Structure) (*FrontEnd, uint32) {
	t.Helper()
	table := actorRegistryTable()
	table.Buildings = dbCollection{{}, {name: "Fixture", params: []int32{1, 1, 0, 100, 1, 1}}}
	ids, err := modClassIDs(firstFreeStructureID(&terrain.StructureSet{}, table.Buildings), 1, "structures", true)
	if err != nil {
		t.Fatal(err)
	}
	kind := uint32(ids[0])
	objects := []synth.ALMObject{
		{X: 6 << 8, Y: 6 << 8, Kind: kind},
		{X: 8 << 8, Y: 6 << 8, Kind: kind},
	}
	path := filepath.Join(t.TempDir(), ScenarioArchive)
	archive := synth.Archive([]synth.File{
		{Path: "10.alm", Data: synth.ALM(synth.ALMOptions{Width: 40, Height: 40, Objects: objects})},
		{Path: "npc.reg", Data: synth.NPCReg(nil)},
	})
	if err := os.WriteFile(path, archive, 0o600); err != nil {
		t.Fatal(err)
	}
	fs, err := vfs.Open([]string{path}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f := &FrontEnd{InstallResources: InstallResources{
		Archives:   &Archives{Containers: fs},
		Tiles:      &terrain.Tileset{},
		Table:      table,
		Structures: &terrain.StructureSet{},
		Campaign:   resolved(Campaign{Main: []int{10}, Offered: []int{10}, Chapters: map[int]Chapter{10: {Mission: 10}}}, nil),
	}}
	f.SetDeterministicFrames(true)
	if _, err := setModClasses(f, mod.Data{Structures: mod.StructureData{Structures: []mod.Structure{row}}}, structureClassKind); err != nil {
		t.Fatal(err)
	}
	return f, kind
}

// A placed mod class keeps its Kind, health, maximum health and its whole and
// destroyed pictures through a SAV round trip.
func TestModStructureClassSurvivesSAVRoundTrip(t *testing.T) {
	picInk := color.RGBA{R: 10, G: 120, B: 200, A: 255}
	ruinInk := color.RGBA{R: 90, G: 80, B: 70, A: 255}
	infoInk := color.RGBA{R: 220, G: 150, B: 40, A: 255}
	row := mod.NewStructure("modtower", "Mod tower", "assets/structures/modtower.png", 1, 1)
	row.FullHeight = 2
	row.SetField("full_height")
	row.Health = 90
	row.SetField("health")
	row.PictureBytes = assetPNG(t, 32, 64, picInk)
	row.Destroyed = "assets/structures/modtower-ruin.png"
	row.DestroyedBytes = assetPNG(t, 32, 64, ruinInk)
	row.SetField("destroyed")
	row.InfoPicture = "assets/structures/modtower-info.png"
	row.InfoPicBytes = assetPNG(t, 64, 48, infoInk)
	row.SetField("info_picture")

	f, kind := modStructureFront(t, row)
	class := f.Structures.Classes[kind]
	if class == nil || len(class.Frames) != 4 {
		t.Fatalf("class %d: %+v", kind, class)
	}
	for i, want := range []color.RGBA{picInk, picInk, ruinInk, ruinInk} {
		if ink := frameInk(t, class.Frames[i]); !near(ink, want) {
			t.Fatalf("class frame %d draws %v, want %v", i, ink, want)
		}
	}

	app := f.App("mod structures")
	store := SaveStore{Dir: t.TempDir()}
	save, list, load := f.SaveSeams(store, OriginalStore{Dir: t.TempDir()}, nil)
	app.SetSaveSeams(save, list, load)
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	if f.live == nil || f.live.world == nil {
		t.Fatal("the mission opened no live world")
	}
	before := f.live.world.Structures()
	if len(before) != 2 || before[0].Kind != uint16(kind) || before[1].Kind != uint16(kind) ||
		before[0].Field42 != 90 || before[0].MaxHealth != 90 || before[1].Field42 != 90 || before[1].MaxHealth != 90 {
		t.Fatalf("opened structures %+v", before)
	}
	if err := f.live.world.ImportOriginalStructureHealth([]sim.OriginalStructureHealth{
		{ID: before[0].ID, Health: 40, MaxHealth: 90},
		{ID: before[1].ID, Health: 0, MaxHealth: 90},
	}); err != nil {
		t.Fatal(err)
	}
	want := f.live.world.Structures()
	if want[0].Field42 != 40 || want[1].Field42 != 0 {
		t.Fatalf("damaged structures %+v", want)
	}
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessGameMenuAction("save"); err != nil {
		t.Fatal(err)
	}
	entries, err := store.List()
	if err != nil || len(entries) != 1 {
		t.Fatalf("SAVE %+v %v: %s", entries, err, app.HeadlessMessage())
	}
	name := entries[0].Name

	cold, coldKind := modStructureFront(t, row)
	if coldKind != kind {
		t.Fatalf("the cold front assigns class %d, the first %d", coldKind, kind)
	}
	coldApp := cold.App("cold mod structures")
	cs, cl, cr := cold.SaveSeams(store, OriginalStore{}, nil)
	coldApp.SetSaveSeams(cs, cl, cr)
	groundAppLoad(t, coldApp, cl, name)
	if cold.live == nil || cold.live.world == nil {
		t.Fatal("the cold front loaded no live world")
	}
	got := cold.live.world.Structures()
	if len(got) != len(want) {
		t.Fatalf("loaded structures %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].ID != want[i].ID || got[i].Kind != want[i].Kind || got[i].Field42 != want[i].Field42 || got[i].MaxHealth != want[i].MaxHealth {
			t.Errorf("structure %d loaded as %+v, want %+v", i, got[i], want[i])
		}
	}

	coldClass := cold.Structures.Classes[kind]
	if coldClass == nil || len(coldClass.Frames) != 4 {
		t.Fatalf("the loaded class %d: %+v", kind, coldClass)
	}
	for i := range class.Frames {
		if !near(frameInk(t, coldClass.Frames[i]), frameInk(t, class.Frames[i])) {
			t.Errorf("loaded class frame %d draws %v, want %v", i, frameInk(t, coldClass.Frames[i]), frameInk(t, class.Frames[i]))
		}
	}
	m := cold.live.mission.state.Map
	if m == nil {
		t.Fatal("the loaded mission holds no map")
	}
	records := StructureRecords(m.Objects)
	grid := terrain.Grid{Width: m.Width, Height: m.Height, Structures: records}
	places, _, animated := terrain.StructurePlacements(grid, cold.Structures, nil, 0)
	if len(places) != 4 {
		t.Fatalf("the loaded map places %d strips, want 4", len(places))
	}
	ruinedID := records[1].ID
	for _, p := range places {
		if ink := frameInk(t, p.Frame); !near(ink, picInk) {
			t.Errorf("whole placement %d at %v draws %v, want %v", p.StructureID, p.Cell, ink, picInk)
		}
	}
	ruined := terrain.AnimateStructureStates(nil, places, animated, 0, false, false, map[uint32]bool{ruinedID: true})
	for _, p := range ruined {
		wantInk := picInk
		if p.StructureID == ruinedID {
			wantInk = ruinInk
		}
		if ink := frameInk(t, p.Frame); !near(ink, wantInk) {
			t.Errorf("ruined placement %d at %v draws %v, want %v", p.StructureID, p.Cell, ink, wantInk)
		}
	}
}

func TestModStructureWithoutInfoPictureShowsItsOwnSprite(t *testing.T) {
	ink := color.RGBA{R: 200, G: 30, B: 30, A: 255}
	c, err := modStructureClass(300, mod.Structure{Key: "own", Width: 2, Height: 2, FullHeight: 2, PictureBytes: assetPNG(t, 64, 64, ink)}, "Own")
	if err != nil {
		t.Fatal(err)
	}
	p := c.Portrait
	if p == nil || p.Bounds().Dx() != 160 || p.Bounds().Dy() != 240 {
		t.Fatalf("portrait = %v, want a 160x240 picture", p)
	}
	if got := p.RGBAAt(80, 120); got != ink {
		t.Fatalf("centre pixel %v, want the sprite ink %v", got, ink)
	}
	if got := p.RGBAAt(2, 2); got.A != 0 {
		t.Fatalf("corner %v, want see-through", got)
	}
}
