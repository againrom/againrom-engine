package game

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/internal/witness"
	"againrom/pkg/formats/alm"
	"againrom/pkg/launch"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// structuresPage is the Structures page open on a copy of the stone-tower
// fixture mod, whose install keeps a structure registry and a Buildings table
// above its own class.
func structuresPage(t *testing.T) (*MapInspector, *mapInspectionEdits, string) {
	t.Helper()
	x, s := contextEditor(t)
	x.structures = &terrain.StructureSet{}
	x.structures.Classes[1] = &terrain.StructureClass{ID: 1, Name: "Hut", TileWidth: 1, TileHeight: 1, FullHeight: 1}
	x.table.Buildings = append(dbCollection{{}, {name: "Hut", params: []int32{1, 1, 0, 50, 1, 1}}}, make(dbCollection, 63)...)
	dir := copyFixture(t, "stone-tower")
	return x, openInW(t, s, dir), dir
}

// structuresDraft is the draft of data/structures.toml these edits hold.
func structuresDraft(t *testing.T, s *mapInspectionEdits) mod.StructureData {
	t.Helper()
	d, err := mod.ParseStructures("stone-tower", mod.StructuresFile, s.workspace.Project.Files[mod.StructuresFile])
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func objectsDraft(t *testing.T, s *mapInspectionEdits) []mod.Object {
	t.Helper()
	d, err := mod.ParseObjects("stone-tower", mod.ObjectsFile, s.workspace.Project.Files[mod.ObjectsFile])
	if err != nil {
		t.Fatal(err)
	}
	return d.Objects
}

// The Structures page adds a class from a PNG, renames and edits it, gives,
// checks and clears its pictures, refuses a picture of another cell size and a
// number outside its range, and removes the class; a class an open-mod map
// places is removed only after the question is answered.
func TestStructuresPageEditsAClass(t *testing.T) {
	x, s, _ := structuresPage(t)
	add := pageField(t, s, ui.ModStructuresScope, structuresAddKey)
	if len(add.Pick) != 1 || add.Pick[0] != "png" || add.Label == "" || add.Meaning == "" {
		t.Fatalf("the add field: %+v", add)
	}
	for i, key := range []string{"tower", "wall", "gate"} {
		if f := pageField(t, s, ui.ModStructuresScope, fmt.Sprintf("structure.%d.key", i)); f.TextValue != key {
			t.Fatalf("row %d key %q, want %q", i, f.TextValue, key)
		}
	}
	wide, _ := assetFile(t, "wide.png", assetPNG(t, 33, 64, color.RGBA{R: 200, A: 255}))
	pageRefused(t, s, ui.ModStructuresScope, structuresAddKey, wide, "33x64")
	pageRefused(t, s, ui.ModStructuresScope, structuresAddKey, "", "")
	if got := len(structuresDraft(t, s).Structures); got != 3 {
		t.Fatalf("a refused add left %d rows", got)
	}

	pic := color.RGBA{R: 60, G: 120, B: 180, A: 255}
	source, data := assetFile(t, "watchtower.png", assetPNG(t, 32, 64, pic))
	pageStep(t, s, ui.ModStructuresScope, structuresAddKey, source)
	rows := structuresDraft(t, s).Structures
	if len(rows) != 4 {
		t.Fatalf("the add left %d rows", len(rows))
	}
	const pictureRel = "assets/structures/watchtower.png"
	r := rows[3]
	if r.Key != "watchtower" || r.Name != x.word("editor.structures.add.name") || r.Width != 1 || r.Height != 2 || r.FullHeight != 2 || r.Health != 100 || r.Picture != pictureRel || !bytes.Equal(s.workspace.Project.Files[pictureRel], data) {
		t.Fatalf("the added row: %+v", r)
	}
	if f := pageField(t, s, ui.ModStructuresScope, "structure.3.name"); f.TextValue != x.word("editor.structures.add.name") {
		t.Fatalf("the new name field: %+v", f)
	}

	pageStep(t, s, ui.ModStructuresScope, "structure.3.name", "Watch tower")
	pageStep(t, s, ui.ModStructuresScope, "structure.3.height", "1")
	pageStep(t, s, ui.ModStructuresScope, "structure.3.health", "250")
	pageStep(t, s, ui.ModStructuresScope, "structure.3.hover", "0")
	pageRefused(t, s, ui.ModStructuresScope, "structure.3.height", "3", "not a number from 1 to 2")
	pageRefused(t, s, ui.ModStructuresScope, "structure.3.health", "30001", "not a number from 0 to 30000")
	if f := pageField(t, s, ui.ModStructuresScope, "structure.3.height"); f.TextValue != "1" {
		t.Fatalf("the refused height changed the field: %+v", f)
	}

	ruinInk := color.RGBA{R: 200, G: 70, B: 40, A: 255}
	ruinSource, ruinData := assetFile(t, "ruin.png", assetPNG(t, 32, 64, ruinInk))
	pageStep(t, s, ui.ModStructuresScope, "structure.3.destroyed", ruinSource)
	infoInk := color.RGBA{R: 30, G: 200, B: 90, A: 255}
	infoSource, infoData := assetFile(t, "info.png", assetPNG(t, 64, 48, infoInk))
	pageStep(t, s, ui.ModStructuresScope, "structure.3.info", infoSource)
	const ruinRel, infoRel = "assets/structures/watchtower-ruin.png", "assets/structures/watchtower-info.png"
	r = structuresDraft(t, s).Structures[3]
	if r.Name != "Watch tower" || r.Height != 1 || r.FullHeight != 2 || r.Health != 250 || !r.NoHover || r.Destroyed != ruinRel || r.InfoPicture != infoRel {
		t.Fatalf("the edited row: %+v", r)
	}
	if !bytes.Equal(s.workspace.Project.Files[ruinRel], ruinData) || !bytes.Equal(s.workspace.Project.Files[infoRel], infoData) {
		t.Fatal("the project lacks a draft picture")
	}
	if f := pageField(t, s, ui.ModStructuresScope, "structure.3.destroyed.file"); f.TextValue != ruinRel {
		t.Fatalf("the destroyed field: %+v", f)
	}
	if f := pageField(t, s, ui.ModStructuresScope, "structure.3.info.file"); f.TextValue != infoRel {
		t.Fatalf("the info field: %+v", f)
	}
	short, _ := assetFile(t, "short.png", assetPNG(t, 32, 32, ruinInk))
	pageRefused(t, s, ui.ModStructuresScope, "structure.3.destroyed", short, "32x32")

	pageStep(t, s, ui.ModStructuresScope, "structure.3.info", "")
	r = structuresDraft(t, s).Structures[3]
	if r.InfoPicture != "" {
		t.Fatalf("the cleared info picture: %+v", r)
	}
	if f := pageField(t, s, ui.ModStructuresScope, "structure.3.info.file"); f.TextValue != "" {
		t.Fatalf("the cleared info field: %+v", f)
	}
	if b, held := s.workspace.Project.Files[infoRel]; held && b != nil {
		t.Fatalf("the cleared info picture stayed as %d bytes", len(b))
	}

	pageStep(t, s, ui.ModStructuresScope, "structure.3.remove", "")
	rows = structuresDraft(t, s).Structures
	if len(rows) != 3 || rows[0].Key != "tower" || rows[1].Key != "wall" || rows[2].Key != "gate" {
		t.Fatalf("after removing the added class: %+v", rows)
	}
	for _, rel := range []string{pictureRel, ruinRel} {
		if b, held := s.workspace.Project.Files[rel]; held && b != nil {
			t.Fatalf("the removed class left %s as %d bytes", rel, len(b))
		}
	}

	base := x.contextBase()
	ids, err := modClassIDs(firstFreeStructureID(base.structures, base.table.Buildings), len(rows), "structures", true)
	if err != nil {
		t.Fatal(err)
	}
	const mapRel = "maps/castle.alm"
	_, mapBytes := assetFile(t, "castle.alm", synth.ALM(synth.ALMOptions{Width: 8, Height: 8,
		Objects: []synth.ALMObject{{X: 3 << 8, Y: 3 << 8, Kind: uint32(ids[0])}}}))
	s.workspace.Project.Files[mapRel] = mapBytes
	before := workspaceBytes(s.workspace)
	steps := len(s.undoWorkspace)
	_, err = s.SetWorkspaceField(ui.ModStructuresScope, "structure.0.remove", "")
	var ask *ui.WorkspaceConfirmation
	if !errors.As(err, &ask) || ask.Action != modAssetReplaceKey || !strings.Contains(ask.Message, "Stone tower (tower)") ||
		!strings.Contains(ask.Message, mapRel) || ask.Confirm != x.word("editor.structures.removego") {
		t.Fatalf("removing a placed class answered %v", err)
	}
	if len(s.undoWorkspace) != steps || !bytes.Equal(before, workspaceBytes(s.workspace)) {
		t.Fatal("the question changed the draft")
	}
	if got := structuresDraft(t, s).Structures; len(got) != 3 || got[0].Key != "tower" {
		t.Fatalf("the question removed a class: %+v", got)
	}
	pageStep(t, s, ui.ModStructuresScope, modAssetReplaceKey, "confirmed")
	rows = structuresDraft(t, s).Structures
	if len(rows) != 2 || rows[0].Key != "wall" || rows[1].Key != "gate" {
		t.Fatalf("after the confirmed removal: %+v", rows)
	}
	if f := pageField(t, s, ui.ModStructuresScope, "structure.0.key"); f.TextValue != "wall" {
		t.Fatalf("the first row after the removal: %+v", f)
	}
}

// The other game's fixture structure class: a 2x1 rectangle of FullHeight 2
// with a sheet of twice its grid, the base block and then the ruin block.
const (
	otherStructureID     = 4
	otherStructureName   = "Windmill"
	otherStructureFrames = 4
	otherStructureHealth = 640
)

// otherStructurePalette is the fixture sheet's palette: index frame+1 is
// frame's colour.
func otherStructurePalette() []color.RGBA {
	palette := make([]color.RGBA, 3*otherStructureFrames+1)
	for i := 1; i < len(palette); i++ {
		palette[i] = color.RGBA{R: uint8(24 * i), G: uint8(64 + 8*i), B: uint8(200 - 16*i), A: 0xff}
	}
	return palette
}

// The main page takes the starter's install of the other game into the
// mod's second-game; the Structures page then offers the other game's class,
// importing it writes a data/structures.toml row and its pictures under
// assets/structures; with that install's folder gone the offer is absent and
// the written row still loads.
func TestStructuresPageImportsTheOtherGamesClass(t *testing.T) {
	x, s, dir := structuresPage(t)
	x.statics = &terrain.StaticSet{}
	root := otherGameRoot(t, 1, color.RGBA{R: 0x80, B: 0x80, A: 0xff})
	x.testPlay.Installs = func() []string { return []string{root} }
	offered := func(s *mapInspectionEdits) bool {
		return slices.ContainsFunc(s.WorkspaceFields(ui.ModStructuresScope), func(f ui.InspectionField) bool { return f.Key == structureImportKey })
	}
	if offered(s) {
		t.Fatal("the page offers an import before the manifest names a second game")
	}
	pick := pageField(t, s, "package", secondGamePickKey)
	if !pick.Action || pick.Label != x.word("editor.mod.second-game.pick") {
		t.Fatalf("the main page's pick field %+v", pick)
	}
	pageStep(t, s, "package", secondGamePickKey, "")
	if got := s.workspace.Package.Manifest.SecondGame; got != root {
		t.Fatalf("the pick wrote %q, want %q", got, root)
	}
	offer := pageField(t, s, ui.ModStructuresScope, structureImportKey)
	if offer.Label == "" || offer.Meaning == "" || len(offer.Choices) != 1 ||
		offer.Choices[0].Value != otherStructureID || !strings.Contains(offer.Choices[0].Label, otherStructureName) {
		t.Fatalf("the import field %+v", offer)
	}
	pageStep(t, s, ui.ModStructuresScope, structureImportKey, strconv.FormatInt(offer.Choices[0].Value, 10))
	rows := structuresDraft(t, s).Structures
	if len(rows) != 4 {
		t.Fatalf("the import left %d rows", len(rows))
	}
	const key = "windmill"
	r := rows[3]
	if r.Key != key || r.Name != otherStructureName || r.Width != 2 || r.Height != 1 || r.FullHeight != 2 || r.Health != otherStructureHealth ||
		r.Picture != "assets/structures/"+key+".png" || r.Destroyed != "assets/structures/"+key+"-ruin.png" {
		t.Fatalf("the imported row %+v", r)
	}
	object := pageField(t, s, ui.ModObjectsScope, objectImportKey)
	if len(object.Choices) != 1 || !strings.Contains(object.Choices[0].Label, "Oak") {
		t.Fatalf("the object import field %+v", object)
	}
	pageStep(t, s, ui.ModObjectsScope, objectImportKey, strconv.FormatInt(object.Choices[0].Value, 10))
	if objs := objectsDraft(t, s); len(objs) != 1 || objs[0].Key != "oak" || objs[0].Name != "Oak" || objs[0].Picture != "assets/objects/oak.png" || len(s.workspace.Project.Files[objs[0].Picture]) == 0 {
		t.Fatalf("the imported object rows %+v", objs)
	}
	files, palette := s.workspace.Project.Files, otherStructurePalette()
	for _, p := range []struct {
		rel    string
		offset int
	}{{r.Picture, 0}, {r.Destroyed, 2 * otherStructureFrames}} {
		img, err := witness.Decode(bytes.NewReader(files[p.rel]))
		if err != nil {
			t.Fatalf("%s: %v", p.rel, err)
		}
		if got := img.Bounds().Size(); got != image.Pt(2*terrain.CellSize, 2*terrain.CellSize) {
			t.Fatalf("%s is %v, want 64x64", p.rel, got)
		}
		for row := 0; row < 2; row++ {
			for col := 0; col < 2; col++ {
				want := palette[p.offset+row*2+col+1]
				if got := color.RGBAModel.Convert(img.At(col*terrain.CellSize+16, row*terrain.CellSize+16)); got != color.Color(want) {
					t.Fatalf("%s cell %d,%d is %v, want %v", p.rel, col, row, got, want)
				}
			}
		}
	}

	if _, err := s.SetWorkspaceField("package", "save", ""); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	_, fresh := contextEditor(t)
	reopened := openInW(t, fresh, dir)
	if offered(reopened) {
		t.Fatal("the page offers an import with the other game's folder gone")
	}
	rows = structuresDraft(t, reopened).Structures
	if len(rows) != 4 || rows[3].Key != key || rows[3].Name != otherStructureName || rows[3].Picture != r.Picture {
		t.Fatalf("after the folder is gone the rows are %+v", rows)
	}
}

var otherStructureInfoInk = color.RGBA{R: 200, G: 150, B: 40, A: 255}

// An imported class brings its info picture, a row without one gets it at the
// next placement or import, and a row the page cleared stays without; the page's
// import uses the row a placement made.
func TestOtherGameClassBringsItsInfoPicture(t *testing.T) {
	x, s, _ := structuresPage(t)
	x.statics = &terrain.StaticSet{}
	root := otherGameRoot(t, 1, color.RGBA{R: 0x80, B: 0x80, A: 0xff}, otherStructureInfoInk)
	x.testPlay.Installs = func() []string { return []string{root} }
	pageStep(t, s, "package", secondGamePickKey, "")
	place := func(cell image.Point) {
		t.Helper()
		if _, err := s.AddRecord(ui.InspectionNewRecord{Kind: ui.KindStructure, HasCell: true, Cell: cell,
			Values: []ui.InspectionFieldValue{{Key: "kind", Value: otherStructureKind.value(otherStructureID)}, {Key: "owner", Value: 1}}}); err != nil {
			t.Fatal(err)
		}
	}
	const rel = "assets/structures/windmill-info.png"
	last := func() mod.Structure {
		rows := structuresDraft(t, s).Structures
		return rows[len(rows)-1]
	}
	place(image.Pt(21, 17))
	img, err := witness.Decode(bytes.NewReader(s.workspace.Project.Files[rel]))
	if err != nil || last().InfoPicture != rel || img.Bounds().Size() != image.Pt(40, 60) ||
		color.RGBAModel.Convert(img.At(5, 5)) != color.Color(otherStructureInfoInk) {
		t.Fatalf("the placed row %+v, picture %v", last(), err)
	}
	held, ok := s.heldModFile(mod.StructuresFile)
	if !ok {
		t.Fatal("no structures draft")
	}
	s.workspace.Project.Files[held] = bytes.Replace(s.workspace.Project.Files[held], []byte(`info_picture = "`+rel+`"`), nil, 1)
	if r := last(); r.InfoPicture != "" {
		t.Fatalf("the earlier row %+v", r)
	}
	place(image.Pt(25, 17))
	if r := last(); r.InfoPicture != rel {
		t.Fatalf("after the next placement %+v", r)
	}
	n := len(structuresDraft(t, s).Structures) - 1
	pageStep(t, s, ui.ModStructuresScope, fmt.Sprintf("structure.%d.info", n), "")
	place(image.Pt(29, 17))
	pageKept(t, s, ui.ModStructuresScope, structureImportKey, strconv.Itoa(otherStructureID))
	rows := structuresDraft(t, s).Structures
	if len(rows) != n+1 || rows[n].InfoPicture != "" {
		t.Fatalf("after a cleared picture %+v", rows[n:])
	}
	if ownStructurePortrait(&terrain.StructureClass{Picture: sharedStructurePicture, Portrait: image.NewRGBA(image.Rect(0, 0, 1, 1))}) != nil {
		t.Fatal("the shared placeholder counts as the class's own picture")
	}
}

// otherStructureTable is the stand-in world archive: a definition table whose
// Buildings row of the fixture class has the health otherStructureHealth.
func otherStructureTable() []byte {
	var d synth.DataBin
	rows := make([]synth.DataBinRow, otherStructureID)
	for i := range rows {
		rows[i] = synth.DataBinRow{Name: "Row", Params: []int32{0, 0, 0, 0, 0, 0, 0, 0}}
	}
	rows[otherStructureID-1].Params = []int32{2, 1, 0, otherStructureHealth, 3, 3, 0, 0}
	d.Rows[synth.DataBinBuildings] = rows
	// The item-name table is what tells the second game's archives apart.
	return synth.Archive([]synth.File{{Path: "data/data.bin", Data: d.Bytes()},
		{Path: "data/itemname.bin", Data: []byte{1}}, {Path: "data/itemname.pkt", Data: make([]byte, 9)}})
}

// A class taken from the other game keeps the values the modder did not set,
// and a ruin picture the modder adds to a class that has none is built into
// the class with its ruin frames.
func TestOtherGameClassTakesAModdersRuin(t *testing.T) {
	x, s, _ := structuresPage(t)
	x.statics = &terrain.StaticSet{}
	root := otherGameRoot(t, 1, color.RGBA{R: 0x80, B: 0x80, A: 0xff})
	x.testPlay.Installs = func() []string { return []string{root} }
	pageStep(t, s, "package", secondGamePickKey, "")
	pageStep(t, s, ui.ModStructuresScope, structureImportKey, strconv.Itoa(otherStructureID))
	pageStep(t, s, ui.ModStructuresScope, "structure.3.destroyed", "")
	if f := pageField(t, s, ui.ModStructuresScope, "structure.3.destroyed"); f.Label != x.word("editor.structures.destroyed.add") {
		t.Fatalf("the empty ruin slot is labelled %q", f.Label)
	}
	ruinSource, _ := assetFile(t, "ruin.png", assetPNG(t, 64, 64, color.RGBA{R: 200, G: 70, B: 40, A: 255}))
	pageStep(t, s, ui.ModStructuresScope, "structure.3.destroyed", ruinSource)
	r := structuresDraft(t, s).Structures[3]
	if r.Origin != otherOrigin(otherStructureID) || r.Health != otherStructureHealth || r.Destroyed != "assets/structures/windmill-ruin.png" {
		t.Fatalf("the row %+v", r)
	}
	r.PictureBytes, r.DestroyedBytes = s.workspace.Project.Files[r.Picture], s.workspace.Project.Files[r.Destroyed]
	c, err := modStructureClass(300, r, r.Name)
	if err != nil || len(c.Frames) != 8 {
		t.Fatalf("the class has %d frames, err %v; want 4 cells of the picture and 4 of the ruin", len(c.Frames), err)
	}
}

// A class's picture and ruin stand as one pair of cards; a missing ruin is an
// empty card that imports, a given one a card that replaces.
func TestStructuresPageShowsPictureAndRuinAsOnePair(t *testing.T) {
	x, s, _ := structuresPage(t)
	source, _ := assetFile(t, "watchtower.png", assetPNG(t, 32, 64, color.RGBA{R: 60, G: 120, B: 180, A: 255}))
	pageStep(t, s, ui.ModStructuresScope, structuresAddKey, source)
	card := pageField(t, s, ui.ModStructuresScope, "structure.3.card")
	if len(card.Slots) != 2 || card.Slots[0].Picture == nil || card.Slots[1].Picture != nil || card.Slots[1].Key != "structure.3.destroyed" || card.Slots[1].Empty != x.word("editor.structures.destroyed.empty") || card.Slots[1].Action != "" {
		t.Fatalf("the pair without a ruin: %+v", card.Slots)
	}
	if pick := pageField(t, s, ui.ModStructuresScope, card.Slots[1].Key); len(pick.Pick) != 1 || pick.Pick[0] != "png" {
		t.Fatalf("the empty slot imports through %+v", pick)
	}
	ruin, _ := assetFile(t, "ruin.png", assetPNG(t, 32, 64, color.RGBA{R: 200, G: 70, B: 40, A: 255}))
	pageStep(t, s, ui.ModStructuresScope, "structure.3.destroyed", ruin)
	card = pageField(t, s, ui.ModStructuresScope, "structure.3.card")
	if card.Slots[1].Picture == nil || card.Slots[1].Action != x.word("editor.structures.replace") || card.Slots[0].Action != x.word("editor.structures.replace") {
		t.Fatalf("the pair with a ruin: %+v", card.Slots)
	}
}

func TestRemovingRequirementKeepsTheProjectsBuilding(t *testing.T) {
	x, _, tower := structuresPage(t)
	parent := filepath.Dir(tower)
	project := filepath.Join(parent, "valley")
	writeModText(t, project, mod.ManifestName, "id = 'valley'\ntitle = 'Valley'\nversion = '1'\napplies-to = ['rom1']\nrequires = ['stone-tower']\n")
	writeModText(t, project, mod.StructuresFile, "[[structure]]\nkey = 'arch'\nname = 'Arch'\npicture = 'assets/structures/arch.png'\nwidth = 1\nheight = 1\n")
	writeFileAll(t, filepath.Join(project, "assets", "structures", "arch.png"), assetPNG(t, 32, 32, color.RGBA{R: 80, A: 255}))
	x.testPlay.ModsFolder = parent
	x.testPlay.StarterMods = func(string) launch.StarterMods {
		return launch.StarterMods{GameMods: launch.GameMods{On: []string{"stone-tower", "valley"}}}
	}
	base := x.contextBase()
	ids, err := modClassIDs(firstFreeStructureID(base.structures, base.table.Buildings), 4, "structures", true)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(project, "maps", "pass.alm")
	raw := synth.ALM(synth.ALMOptions{Width: 40, Height: 40, Objects: []synth.ALMObject{{X: 16 << 8, Y: 16 << 8, Kind: uint32(ids[3])}}})
	writeFileAll(t, file, raw)
	d, err := x.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	s := d.Edits.(*mapInspectionEdits)
	arch := keyStatement{"valley", "arch"}
	if x.mod.report.numbers.structures[ids[3]] != arch {
		t.Fatal("the arch must follow the three required buildings")
	}
	if _, err := s.SetWorkspaceField("package", "requires", ""); err != nil {
		t.Fatal(err)
	}
	m, err := s.model.View()
	if err != nil || len(m.Objects) != 1 || int(m.Objects[0].Kind) != ids[0] || x.mod.report.numbers.structures[ids[0]] != arch {
		t.Fatalf("the arch did not move to the first free number: %v", err)
	}
	if _, err := s.Undo(); err != nil || !bytes.Equal(s.model.Bytes(), raw) || !slices.Equal(s.workspace.Package.Manifest.Requires, []string{"stone-tower"}) {
		t.Fatalf("undo did not restore the map and its requirement: %v", err)
	}
}

func TestMapPackChoiceKeepsTheBuildingAcrossLoadOrders(t *testing.T) {
	x, _, tower := structuresPage(t)
	parent := filepath.Dir(tower)
	earlier := filepath.Join(parent, "arches")
	writeModText(t, earlier, mod.ManifestName, "id = 'arches'\ntitle = 'Arches'\nversion = '1'\napplies-to = ['rom1']\n")
	writeModText(t, earlier, mod.StructuresFile, "[[structure]]\nkey = 'arch'\nname = 'Arch'\npicture = 'assets/structures/arch.png'\nwidth = 1\nheight = 1\n")
	writeFileAll(t, filepath.Join(earlier, "assets", "structures", "arch.png"), assetPNG(t, 32, 32, color.RGBA{R: 80, A: 255}))
	project := filepath.Join(parent, "valley")
	writeModText(t, project, mod.ManifestName, "id = 'valley'\ntitle = 'Valley'\nversion = '1'\napplies-to = ['rom1']\n")
	x.testPlay.ModsFolder = parent
	x.testPlay.StarterMods = func(string) launch.StarterMods {
		return launch.StarterMods{GameMods: launch.GameMods{On: []string{"arches", "stone-tower", "valley"}}}
	}
	base := x.contextBase()
	ids, err := modClassIDs(firstFreeStructureID(base.structures, base.table.Buildings), 4, "structures", true)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(project, "maps", "pass.alm")
	raw := synth.ALM(synth.ALMOptions{Width: 40, Height: 40, Objects: []synth.ALMObject{{X: 16 << 8, Y: 16 << 8, Kind: uint32(ids[1])}}})
	writeFileAll(t, file, raw)
	d, err := x.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	s := d.Edits.(*mapInspectionEdits)
	if !strings.Contains(d.OpenNote, "stone-tower") || strings.Contains(d.OpenNote, "arches") ||
		!slices.ContainsFunc(s.WorkspaceFields("package"), func(f ui.InspectionField) bool {
			return f.Action && f.Key == addMapPacksKey && f.Of == "requires"
		}) {
		t.Fatalf("no choice of the source of the tower: %q", d.OpenNote)
	}
	if _, err := s.SetWorkspaceField("package", addMapPacksKey, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveInPlace(); err != nil {
		t.Fatal(err)
	}
	if len(mod.Load(project).Manifest.Requires) != 0 || x.mod.report.numbers.structures[ids[0]] != (keyStatement{"stone-tower", "tower"}) {
		t.Fatal("saving the map wrote the manifest or lost its draft classes")
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	if e := mod.Load(project); e.Err != nil || !slices.Equal(e.Manifest.Requires, []string{"stone-tower"}) {
		t.Fatalf("saved requirements %v: %v", e.Manifest.Requires, e.Err)
	}
	written, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	m, err := alm.Open(written)
	if err != nil || len(m.Objects) != 1 || int(m.Objects[0].Kind) != ids[0] {
		t.Fatalf("tower did not take its number without arches: %v", err)
	}
	if _, err := s.Undo(); err != nil || len(s.workspace.Package.Manifest.Requires) != 0 || !bytes.Equal(s.model.Bytes(), raw) {
		t.Fatalf("undo did not restore both numbers and requirements: %v", err)
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, raw) || len(mod.Load(project).Manifest.Requires) != 0 {
		t.Fatalf("second save lost the undone state: %v", err)
	}
}
