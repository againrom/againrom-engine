package game

import (
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// An object added on the Objects page stands in the editor's list and paints
// before the save, the save writes its row and picture, and the removal of a
// placed object asks first and takes both out of the mod.
func TestObjectsPageWritesAnObjectTheBrushPlaces(t *testing.T) {
	x, s, dir := structuresPage(t)
	x.statics = &terrain.StaticSet{}
	x.statics.Classes[1] = &terrain.StaticClass{Name: "Oak"}
	x.objectRows = objectBrushRows(nil, x.statics)
	source, _ := assetFile(t, "Old-Pine.png", assetPNG(t, 40, 70, color.RGBA{G: 120, A: 255}))
	wide, _ := assetFile(t, "wide.png", assetPNG(t, 257, 10, color.RGBA{A: 255}))
	pageRefused(t, s, ui.ModObjectsScope, objectsAddKey, wide, "257x10")
	pageStep(t, s, ui.ModObjectsScope, objectsAddKey, source)
	pageStep(t, s, ui.ModObjectsScope, "object.0.name", "Old pine")
	pageStep(t, s, ui.ModObjectsScope, "object.0.tree", "1")

	i := slices.IndexFunc(s.BrushObjects(), func(r ui.BrushObject) bool { return r.Code == 2 })
	if i < 0 || s.BrushObjects()[i].Name != "Old pine" || s.BrushObjects()[i].Palette != ui.PaletteTrees {
		t.Fatalf("the object list: %+v", s.BrushObjects())
	}
	unpainted := s.model.Clone()
	if _, err := s.Paint(ui.BrushStroke{Plane: ui.BrushPlaneObjects, Value: 2, Cells: []image.Point{{X: 20, Y: 20}}}); err != nil {
		t.Fatal(err)
	}
	// The mod names no mission for the open map, so the save takes the mod
	// alone; the painted map becomes one of the mod's maps below.
	painted := s.model.Bytes()
	s.model = unpainted
	if _, err := s.SetWorkspaceField("package", "save", ""); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(mod.ObjectsFile)))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := mod.ReadObjects("stone-tower", dir, mod.ObjectsFile, text, nil)
	if err != nil || len(rows.Objects) != 1 {
		t.Fatalf("the written file %s: %v", text, err)
	}
	if o := rows.Objects[0]; o.Key != "old_pine" || o.Name != "Old pine" || !o.Tree || o.Picture != "assets/objects/old_pine.png" {
		t.Fatalf("the written row %+v", o)
	}

	s.workspace.Project.Files["maps/grove.alm"] = painted
	var ask *ui.WorkspaceConfirmation
	if _, err := s.SetWorkspaceField(ui.ModObjectsScope, "object.0.remove", ""); !errors.As(err, &ask) {
		t.Fatalf("removing a placed object answered %v", err)
	}
	pageStep(t, s, ui.ModObjectsScope, modAssetReplaceKey, "confirmed")
	if b := s.workspace.Project.Files[rows.Objects[0].Picture]; b != nil || len(s.BrushObjects()) != 1 {
		t.Fatalf("after the removal: a picture of %d bytes, list %+v", len(b), s.BrushObjects())
	}
}
