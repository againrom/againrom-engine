package game

import (
	"image"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/ui"
)

// A town save of the installed second game with a mission of a mod in front of
// the party's town states the town in its records: the place list holds the
// game's places alone, and the records open with the mod and without any leaf,
// as the original reads them. The LOAD window names the town that stands in for
// a mod's by its name on the world map.
func TestReleaseSecondTownTailHoldsThePlacesOfTheGame(t *testing.T) {
	mods := townLeafMods(t)
	f := townLeafFront(t, mods)
	app := f.App("town tail")
	app.Layout(1024, 768)
	if err := app.HeadlessActivate("new game"); err != nil || app.Screen() != ui.ScreenTown {
		t.Fatal("new game", err, app.Screen())
	}
	c := f.Town.second
	all := []partyPlace{{1, 15}, {2, 2}, {1, 30}}
	c.current, c.available, c.room, c.bank[768] = secondTown(2), slices.Clone(all), secondTownSquare, 30
	raw := exportTown(t, f)
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	tail := doc.SecondTail
	if tail == nil || len(tail.Locations) != 2 || tail.Locations[0].ID != 2 || tail.Locations[1].ID != 30 || tail.Current != 0 {
		t.Fatalf("the tail of the file is %+v, want town 2 and mission 30 with the first as the current", tail)
	}
	if len(townLeaf(t, raw, sav.NativeSessionPath)) == 0 {
		t.Fatal("the records do not state the town: the file has only the engine's own document")
	}
	same := townLeafLoad(t, townLeafFront(t, mods), withoutTownLeaf(t, raw, sav.NativeFormPath))
	if s := same.Town.second; s.current != secondTown(2) || !slices.Equal(s.available, all) {
		t.Errorf("the records with the mod open at %v of %v, want town 2 of %v", s.current, s.available, all)
	}
	bare := townLeafLoad(t, secondGameFront(t), withoutEngineDocument(t, raw))
	if s := bare.Town.second; s.current != secondTown(2) || !slices.Equal(s.available, all[1:]) {
		t.Errorf("the records alone open at %v of %v, want town 2 of %v", s.current, s.available, all[1:])
	}

	camp := f.Campaign.Value()
	camp.Towns = lanternBook(4, image.Pt(190, 230))
	f.Campaign = resolved(camp, nil)
	c.bindRows(camp.Towns)
	c.current, c.available = secondTown(4), []partyPlace{{2, 2}, {2, 3}}
	g := secondGameFront(t)
	_, town, err := g.RestoreOriginal(exportTown(t, f))
	if !town {
		t.Fatal("LOAD without the mod", err)
	}
	name, _ := g.worldMapAssets().worldMapRecordText(&g.InstallResources, "2", 3)
	want := ui.ModMismatchRow{Kind: ui.ModMismatchTownMoved, What: "lantern", Current: strings.TrimRight(strings.TrimSpace(asciiLabel([]byte(name), g.textSelector())), ".")}
	if rows := movedTowns(t, err); want.Current == "" || !slices.Equal(rows, []ui.ModMismatchRow{want}) || g.Town.second.current != secondTown(3) {
		t.Errorf("without the mod the party stands at %v and the window says %+v, want %+v", g.Town.second.current, rows, want)
	}
}
