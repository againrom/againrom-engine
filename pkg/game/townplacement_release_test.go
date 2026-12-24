package game

import (
	"os"
	"path/filepath"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
)

func townPlacementRoundTrip(t *testing.T, f *FrontEnd) ([]byte, *FrontEnd) {
	t.Helper()
	dir := t.TempDir()
	save, _, _ := f.SaveSeams(SaveStore{Dir: dir}, OriginalStore{}, nil)
	name, err := save(false)
	if err != nil {
		t.Fatal("ordinary town SAVE", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != name || filepath.Ext(name) != ".sav" {
		t.Fatal("ordinary town SAVE wrote", entries, err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	loaded := releaseFront(t)
	openLocalTownSAV(t, loaded, dir, name)
	return raw, loaded
}

func townPlacementCharacter(t *testing.T, raw []byte, name string) sav.Character {
	t.Helper()
	file, err := sav.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	party, err := file.Party()
	if err != nil {
		t.Fatal(err)
	}
	return rawCharacterNamed(t, party, name)
}

func TestReleaseTownSAVEWritesCurrentPlacementCell(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	_, source := groundCorpusFile(t, "2026-08-15/game0010.sav", "89cfca4c14e2b0bafd1fe28911badf246e213d83398874699947008739e8c5d4")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "source.sav"), source, 0o600); err != nil {
		t.Fatal(err)
	}
	f := releaseFront(t)
	openLocalTownSAV(t, f, dir, "source.sav")
	hero := f.Carried[0]
	var baseline *mapload.Saved
	for _, b := range f.originalCity.bindings {
		if b.partyID == hero.ID {
			baseline = b.baseline.Saved
		}
	}
	if baseline == nil {
		t.Fatal("hero has no bound source placement")
	}
	document := townPlacementCharacter(t, source, hero.Name)
	if hero.Saved == nil || hero.Saved.Cell != (mapload.Cell{}) {
		t.Fatalf("town LOAD did not clear the previous mission cell: %+v", hero.Saved)
	}
	base, unmutatedLoad := townPlacementRoundTrip(t, f)
	unmutated := townPlacementCharacter(t, base, hero.Name)
	// A kept actor's town Position stays the last mission cell (SAV-1393).
	if unmutated.Cell != document.Cell {
		t.Fatalf("unmutated SAVE cell %d,%d, document %d,%d", unmutated.Col(), unmutated.Row(), document.Col(), document.Row())
	}
	if got := trainingPartyMember(t, unmutatedLoad, hero.ID).Saved; got == nil || got.Cell != (mapload.Cell{}) {
		t.Fatalf("unmutated cold LOAD placement %+v, want (0,0)", got)
	}
	want := mapload.Cell{X: int32(document.Col()) + 4, Y: int32(document.Row()) + 8}
	packed := uint16(want.Y)<<8 | uint16(want.X)
	kept := f.Carried[0].Kept.Clone()
	kept.Position.Cell, kept.Position.PackedCell = packed, packed
	f.Carried[0].Kept = kept
	raw, loaded := townPlacementRoundTrip(t, f)
	written := townPlacementCharacter(t, raw, hero.Name)
	if int32(written.Col()) != want.X || int32(written.Row()) != want.Y {
		t.Fatalf("SAV cell %d,%d, current %+v, document %d,%d", written.Col(), written.Row(), want, document.Col(), document.Row())
	}
	if written.FineX != document.FineX || written.FineY != document.FineY {
		t.Fatal("fine position left the document's bytes", written.FineX, written.FineY)
	}
	member := trainingPartyMember(t, loaded, hero.ID)
	if got := member.Saved; got == nil || got.Cell != (mapload.Cell{}) || got.HP != baseline.HP || got.MaxHP != baseline.MaxHP {
		t.Fatalf("loaded pools %+v, current %+v", got, baseline)
	}
	if got := member.Kept; got == nil || got.Position.Cell != packed {
		t.Fatalf("loaded town state %+v, want the cell %+v", got, want)
	}
	t.Logf("%s: document cell %d,%d; the same cell written; moved current cell %d,%d written and loaded", hero.Name, document.Col(), document.Row(), want.X, want.Y)
}
