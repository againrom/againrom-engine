package game

import (
	"bytes"
	"image"
	"image/color"
	"path/filepath"
	"reflect"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mod"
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
