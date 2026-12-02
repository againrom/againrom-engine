package game

import (
	"image/color"
	"path/filepath"
	"testing"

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
