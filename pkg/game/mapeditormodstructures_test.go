package game

import (
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"strings"
	"testing"

	"againrom/internal/synth"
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
	ids, err := modStructureClassIDs(firstFreeStructureID(base.structures, base.table.Buildings), len(rows))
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
