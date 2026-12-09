package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/ui"
)

// mapInModFolder is a mod folder with its mission map written, and an
// editor with no mod open.
func mapInModFolder(t *testing.T) (*mapInspectionEdits, string, string) {
	t.Helper()
	_, s, dir := modSpeakerEditorOn(t, t.TempDir(), "ambush", speakerBindMap(5))
	path := s.source
	s.inspector.setEditorMod(nil)
	return s, dir, path
}

// A map opened by its host path from inside a mod folder opens that mod: the
// speaker pick offers the binding, as when the mod is opened first.
func TestOpeningAMapOfAModFolderOpensTheMod(t *testing.T) {
	s, dir, path := mapInModFolder(t)
	x := s.inspector
	d, err := x.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if x.mod == nil || !sameSaveName(x.mod.dir, dir) || x.mod.packed {
		t.Fatalf("the open mod is %v, want %s", x.mod, dir)
	}
	n := d.Edits.(*mapInspectionEdits)
	if !n.InMod() || !n.speakerMissOffersRecord(ui.SpeakerMiss{Cause: ui.SpeakerNoFit}) {
		t.Fatal("the opened map is not the mod's or offers no speaker binding")
	}
}

// With the mod open already, opening its map reopens nothing.
func TestOpeningAMapOfTheOpenModReopensNothing(t *testing.T) {
	s, dir, path := mapInModFolder(t)
	x := s.inspector
	if err := x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	open := x.mod
	if _, err := x.Open(path); err != nil {
		t.Fatal(err)
	}
	if x.mod != open {
		t.Fatal("the open mod was opened again")
	}
}

// A map in no mod folder opens with no mod.
func TestOpeningAMapOutsideAnyModOpensNoMod(t *testing.T) {
	s, _, path := mapInModFolder(t)
	x := s.inspector
	loose := filepath.Join(t.TempDir(), "loose.alm")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(loose, b, 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := x.Open(loose)
	if err != nil {
		t.Fatal(err)
	}
	if x.mod != nil || d.Edits.(*mapInspectionEdits).InMod() {
		t.Fatal("a map outside any mod opened a mod")
	}
}

// A mod that does not open leaves the map open as it is, with a note naming
// the mod and the error.
func TestOpeningAMapOfAnUnreadableModNotesIt(t *testing.T) {
	s, dir, path := mapInModFolder(t)
	x := s.inspector
	if err := os.WriteFile(filepath.Join(dir, "mod.toml"), []byte("not = [valid"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := x.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if x.mod != nil || !strings.Contains(d.OpenNote, dir) {
		t.Fatalf("mod %v, note %q", x.mod, d.OpenNote)
	}
}
