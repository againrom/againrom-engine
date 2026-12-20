package game

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Save As onto the map's own file overwrites it as Save does.
func TestSaveAsOntoTheMapsOwnFileOverwritesIt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mods", "m")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "map.alm")
	if err := os.WriteFile(source, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := inPlaceEdits(t, source)
	if p, ok := s.OwnFile(); !ok || p != source {
		t.Fatalf("OwnFile %q %v", p, ok)
	}
	if err := s.model.SetUnitField(0, "hp", 100); err != nil {
		t.Fatal(err)
	}
	if !s.Dirty() {
		t.Fatal("the edit did not make the map dirty")
	}
	got, err := s.SaveAs(source)
	if err != nil || got != source {
		t.Fatalf("Save As %q %v", got, err)
	}
	if b, err := os.ReadFile(source); err != nil || !bytes.Equal(b, mustSaveBytes(t, s)) {
		t.Fatalf("written map: %v", err)
	}
	if b, err := os.ReadFile(source); err != nil || string(b) == "old" {
		t.Fatalf("Save As left the own file unchanged: %v", err)
	}
	if s.Dirty() {
		t.Fatal("dirty after Save As")
	}
}
