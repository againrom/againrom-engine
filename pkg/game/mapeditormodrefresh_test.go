package game

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/internal/synth"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// A speaker added to a mod that had none writes data/speakers.toml and keeps
// the mod's status matching a fresh open of the folder.
func TestEditorOverviewListsTheSpeakerJustAdded(t *testing.T) {
	_, s, dir := modSpeakerEditor(t)
	pngFile := filepath.Join(t.TempDir(), "face.png")
	speakerPNG(t, pngFile, color.RGBA{R: 10, G: 200, B: 30, A: 255})
	if _, err := s.AddSpeaker(speakerLady, "Lady", pngFile); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	_, cold := speakerPickEditor(t)
	if err := cold.inspector.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	got, want := s.ModStatus(), cold.ModStatus()
	// The fresh editor's install lacks the mission's map, so only the open state and ID compare.
	if got.Open != want.Open || got.Packed != want.Packed || got.ID != want.ID {
		t.Errorf("status after add %+v, fresh open %+v", got, want)
	}
	if _, ok := s.workspace.Project.Files[mod.SpeakersFile]; !ok {
		t.Errorf("project lacks %s", mod.SpeakersFile)
	}
}

// Opening a mod over an open map, and closing it, drops the placed people's
// cached sheets: the cache is keyed by the map's records, and a mod that
// changes a person's row changes the sheet the same records draw with.
func TestEditorModContextDropsThePlacedArt(t *testing.T) {
	x, s := contextEditor(t)
	prime := func() {
		t.Helper()
		m, err := s.model.Map()
		if err != nil {
			t.Fatal(err)
		}
		x.placedArt(s.model, m.Units, 1)
		if x.placedArts == nil {
			t.Fatal("the placed art was not cached")
		}
	}
	prime()
	n := openInW(t, s, copyFixture(t, "archer-girl"))
	if x.placedArts != nil {
		t.Fatal("the cache of the previous context's sheets stayed after the mod opened")
	}
	prime()
	x.setEditorMod(nil)
	if x.placedArts != nil {
		t.Fatal("the cache of the mod context's sheets stayed after the mod closed")
	}
	_ = n
}

// The editor draws the sheet a mod replaces, drops the pictures it cut before
// and draws the install's sheet again once the mod is closed.
func TestEditorDrawsTheSheetsAModReplaces(t *testing.T) {
	const sheet = "graphics/units/monsters/orc/orc.256"
	x, s := contextEditor(t)
	number := func(name string, n int32) synth.RegNode { return synth.RegNode{Name: name, Kind: 2, Int: n} }
	registry := synth.UnitsReg([]string{`monsters\orc\orc`}, []synth.RegNode{number("ID", 1), number("File", 0),
		number("Index", 0), number("Width", 8), number("Height", 8), number("Dying", 1)})
	installed, replaced := denseTestSheet(t, 3, 8, 2, true), denseTestSheet(t, 23, 8, 2, true)
	x.archives.Containers.Overlay(UnitRegistry, func() ([]byte, error) { return registry, nil })
	x.archives.Containers.Overlay(sheet, func() ([]byte, error) { return installed, nil })
	var err error
	if x.units, err = LoadUnits(x.archives.Containers); err != nil {
		t.Fatal(err)
	}
	own := x.units.Classes[1].Frames[0]
	x.recordPictures = map[string]map[int64]*image.RGBA{"identity-grid": {1: image.NewRGBA(image.Rect(0, 0, 1, 1))}}
	openInW(t, s, densityModFolder(t, "redrawn", 1, map[string][]byte{sheet: replaced}))
	if reflect.DeepEqual(x.units.Classes[1].Frames[0], own) {
		t.Error("the editor draws the install's sheet under a mod that replaces it")
	}
	if got, err := x.picturesFrom().Containers.ReadFile(sheet); err != nil || !bytes.Equal(got, replaced) {
		t.Errorf("pictures are not read from the mod's files: %v", err)
	}
	if x.recordPictures["identity-grid"][1] != nil {
		t.Error("the grid's picture of the context before stayed")
	}
	x.setEditorMod(nil)
	if !reflect.DeepEqual(x.units.Classes[1].Frames[0], own) {
		t.Error("the mod's sheet stayed after the mod closed")
	}
}

// A mod of density 2 with one sharper sheet and none replaced: the editor's map
// is composed at density 2 at zoom 2 with the mod's sheet, its picture is kept,
// and neither holds after the mod closes. The project holds no byte of the
// sheet, which is larger than a file of a mod's data may be, until Remove; Undo
// after a save gives the file back.
func TestEditorDrawsTheSharperSheetsOfAMod(t *testing.T) {
	const sheet = "graphics/units/monsters/orc/orc.256"
	const frames = 6000
	f, e := workspaceFixture(t)
	x := f.x
	withInstallTable(x)
	number := func(name string, n int32) synth.RegNode { return synth.RegNode{Name: name, Kind: 2, Int: n} }
	registry := synth.UnitsReg([]string{`monsters\orc\orc`}, []synth.RegNode{number("ID", 1), number("File", 0),
		number("Index", 0), number("Width", 8), number("Height", 8), number("Dying", 1)})
	installed := denseTestSheet(t, 3, 8, frames, true)
	x.archives.Containers.Overlay(UnitRegistry, func() ([]byte, error) { return registry, nil })
	x.archives.Containers.Overlay(sheet, func() ([]byte, error) { return installed, nil })
	var err error
	if x.units, err = LoadUnits(x.archives.Containers); err != nil {
		t.Fatal(err)
	}
	screen := ebiten.NewImage(1280, 800)
	draw := func() (density, draws int) {
		t.Helper()
		e.Layout(1280, 800)
		if e.Document() == nil {
			t.Fatalf("no map is shown: mod open %t, window %t, %q", x.mod != nil, e.ModWindowOpen(), e.Message())
		}
		e.Document().Viewer.Camera().SetZoom(2)
		e.Draw(screen)
		return e.Document().Viewer.DrawnMap()
	}
	tool, must := editorMCP(t, e)
	h := modHarness{x: x, e: e, tool: tool, must: must}
	sharp := denseTestSheet(t, 23, 16, frames, true)
	if len(sharp) <= mod.MaxFileBytes {
		t.Fatalf("the sheet holds %d bytes only", len(sharp))
	}
	dir := densityModFolder(t, "sharper", 2, map[string][]byte{sheet: sharp})
	writeFileAll(t, filepath.Join(dir, "maps", "own.alm"), e.Document().SourceBytes)
	h.set(t, "package", "folder", dir)
	openFirstModMap(t, e)
	for n := 0; n < 3 && e.ModWindowOpen(); n++ {
		if err := e.Key("escape"); err != nil {
			t.Fatal(err)
		}
	}
	if x.mod == nil {
		t.Fatal("the mod did not open")
	}
	density, draws := draw()
	if density != 2 {
		t.Errorf("the map is composed at density %d, want 2", density)
	}
	if x.units.Classes[1].Frames[0].Dense == nil {
		t.Error("the sheet's frame carries no dense picture of the mod")
	}
	if _, again := draw(); again != draws {
		t.Errorf("an idle frame drew the map again: %d draws, then %d", draws, again)
	}
	file, onDisk := "files/common/"+sheet, filepath.Join(dir, "files", "common", filepath.FromSlash(sheet))
	project := func() map[string][]byte { return h.edits().workspace.Project.Files }
	listed := func() bool { _, ok := filesField(h.edits(), dropKey(file)); return ok }
	if _, held := project()[file]; held || !listed() {
		t.Errorf("the project holds the sheet: %t; the files page lists it: %t", held, listed())
	}
	h.set(t, ui.ModFilesScope, dropKey(file), "")
	if listed() {
		t.Error("the removed sheet is still listed")
	}
	h.set(t, "package", "save", "")
	if _, err := os.Stat(onDisk); !os.IsNotExist(err) {
		t.Errorf("the save left the removed sheet: %v", err)
	}
	if _, err := h.edits().Undo(); err != nil {
		t.Fatal(err)
	}
	if !listed() {
		t.Error("Undo did not list the sheet again")
	}
	h.set(t, "package", "save", "")
	if b, err := os.ReadFile(onDisk); err != nil || !bytes.Equal(b, sharp) {
		t.Errorf("Undo and a save gave %d bytes back of %d: %v", len(b), len(sharp), err)
	}
	h.set(t, "package", "closemod", "")
	for n := 0; n < 3 && e.ModWindowOpen(); n++ {
		_ = e.Key("escape")
	}
	if e.Document() == nil {
		if err := e.Key("new"); err != nil {
			t.Fatal(err)
		}
		_ = e.Key("clear")
		e.TextInput("40x56")
		for range 2 {
			if err := e.Key("enter"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if density, _ := draw(); density != 1 {
		t.Errorf("the map is composed at density %d after the mod closed", density)
	}
	if x.mod != nil || x.units.Classes[1].Frames[0].Dense != nil {
		t.Error("the mod's sheet stayed after the mod closed")
	}
}
