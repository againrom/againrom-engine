package game

import (
	"errors"
	"image"
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// lanternBook is the second game's book with the town "lantern" of the mod
// "isles": town id at the point at, open after mission 10.
func lanternBook(id int, at image.Point) *townBook {
	b, cat := *secondBook(), *secondBook().catalog
	e, _ := cat.Town(kaargTown)
	e.ID, e.Key, e.OpensAfter = id, "lantern", 10
	e.MapPoint = town.MapPoint{Point: []int{at.X, at.Y}, Rect: []int{at.X - 20, at.Y - 20, 40, 40}}
	cat.Towns = append(slices.Clone(cat.Towns), e)
	b.catalog, b.added = &cat, map[int]string{id: "isles"}
	return &b
}

// movedTowns are the rows of a completed LOAD that name a town the party is no
// longer in.
func movedTowns(t *testing.T, err error) (out []ui.ModMismatchRow) {
	t.Helper()
	var notice *ui.ModLoadNotice
	if err != nil && !errors.As(err, &notice) {
		t.Fatal(err)
	}
	if notice != nil {
		for _, row := range notice.Changes.Rows {
			if row.Kind == ui.ModMismatchTownMoved {
				out = append(out, row)
			}
		}
	}
	return out
}

// A town of a mod is never in the place list of a file: the list and its
// ordinal hold the game's places alone, and the party's town has its nearest
// open one there. A LOAD puts the party in the mod's town by mod and key, else
// in that one with a line that says so, whichever leaves the file has lost. A
// mission entered from the town returns there, or to its stand-in, and a
// companion who stood in the town stands with the party (DIV-8069).
func TestSecondSaveInAModsTown(t *testing.T) {
	lantern, druids := secondTown(4), image.Pt(190, 230)
	for _, c := range []struct {
		name      string
		current   partyPlace
		available []partyPlace
		at        image.Point
		places    []uint32
		ordinal   uint32
	}{
		{"a mission of a mod before the town", secondTown(2), []partyPlace{{1, 25}, {2, 2}}, druids, []uint32{2}, 0},
		{"a mission of a mod is played", secondMission(25), []partyPlace{{2, 2}, {1, 25}, {1, 30}}, druids, []uint32{2, 30}, 0},
		{"a mission of a mod is the only place", secondMission(25), []partyPlace{{1, 25}}, druids, []uint32{2}, 0},
		{"the stand-in is in the list", lantern, []partyPlace{{1, 30}, {2, 2}, {2, 3}}, druids, []uint32{30, 2, 3}, 2},
		{"the stand-in is not in the list", lantern, []partyPlace{{1, 30}}, druids, []uint32{30, 2}, 1},
		{"no place but the mod's town", lantern, nil, druids, []uint32{2}, 0},
		{"the nearer town is not open", lantern, []partyPlace{{2, 2}}, druids, []uint32{2}, 0},
		{"two towns as near", lantern, []partyPlace{{2, 3}, {2, 2}}, image.Pt(282, 265), []uint32{3, 2}, 1},
	} {
		s := newSecondCampaign()
		s.current, s.available, s.bank[896+10] = c.current, c.available, 1
		s.bindRows(lanternBook(4, c.at))
		saved := captureSecondCampaign(s)
		if err := saved.validate(); err != nil {
			t.Errorf("%s: the record is refused: %v", c.name, err)
		}
		tail, err := secondCampaignTail(Snapshot{second: saved})
		if err != nil {
			t.Fatal(err)
		}
		var places []uint32
		for _, l := range tail.Locations {
			places = append(places, l.ID)
		}
		if !slices.Equal(places, c.places) || tail.Current != c.ordinal {
			t.Errorf("%s: the file lists %v with the current %d, want %v and %d", c.name, places, tail.Current, c.places, c.ordinal)
		}
		if (saved.ModTown != nil) != (c.current == lantern) || !slices.Equal(s.destinations(), append(slices.Clone(c.available), lantern)) {
			t.Errorf("%s: the record names %+v, the map opens %v", c.name, saved.ModTown, s.destinations())
		}
	}

	front := func(book *townBook) *FrontEnd {
		f, _, _ := secondCampaignFixtureFiles(t, false, synth.File{Path: "text/globalmap.txt", Data: []byte("#town2\r\nKaarg\r\n#town3\r\nDruids.\r\n#end\r\n")})
		f.Table = secondDollTable()
		if book != nil {
			f.Table.Mods.Set = mod.Set{Mods: []mod.SetEntry{{ID: "isles", Version: "1", Digest: "e"}}}
			f.Table.Mods.Missions.Missions = []mod.Mission{{Mod: "isles", Key: "fires", Kind: mod.MissionGuest, Number: 25, After: 20, MainParty: true}}
			f.Campaign = resolved(Campaign{Towns: book}, nil)
		}
		return f
	}
	f := front(lanternBook(4, druids))
	f.Carried = []mapload.PartyMember{{ID: "hero", Name: "Aldor", PlayerCharacter: true, StartingHero: true}}
	c := newSecondCampaign()
	all := []partyPlace{{1, 25}, {2, 2}, {2, 3}, {1, 30}}
	c.current, c.available, c.bank[768], c.bank[896+10] = lantern, slices.Clone(all), 30, 1
	c.bindRows(f.Campaign.Value().Towns)
	f.Town.second, f.Town.gold = c, 500
	f.Town.locations = characterLocations{{"npc:22", lantern}, {"npc:23", secondTown(9)}, {"npc:24", secondTown(1)}}
	f.Town.settleCityGroups(f.Carried)
	raw := exportTown(t, f)
	if ext := saveExtOf(raw); ext != ".savx" {
		t.Errorf("a save in a mod's town is %s, want .savx", ext)
	}
	load := func(name string, raw []byte, book *townBook, at partyPlace, available []partyPlace, rows ...ui.ModMismatchRow) *FrontEnd {
		t.Helper()
		g := front(book)
		_, town, err := g.RestoreOriginal(raw)
		if !town {
			t.Fatalf("%s: no town LOAD: %v", name, err)
		}
		if got := movedTowns(t, err); !slices.Equal(got, rows) {
			t.Errorf("%s: the window says %+v, want %+v", name, got, rows)
		}
		if s := g.Town.second; s.current != at || s.room != secondTownSquare || !slices.Equal(s.available, available) {
			t.Errorf("%s: the party stands at %v in room %d of %v, want %v of %v", name, s.current, s.room, s.available, at, available)
		}
		return g
	}
	gone := ui.ModMismatchRow{Kind: ui.ModMismatchTownMoved, What: "lantern", Current: "Druids"}
	form, actions := sav.NativeFormPath, sav.NativeActionsPath
	for name, paths := range map[string][]string{"the copy, then the rows": {form, actions}, "the rows, then the copy": {actions, form}} {
		file, rows := raw, true
		for i := 0; ; i++ {
			if rows {
				for _, g := range []*FrontEnd{
					load(name+", the mod on", file, lanternBook(4, druids), lantern, all),
					load(name+", the mod on, the town has another number", file, lanternBook(7, druids), secondTown(7), all),
					load(name+", the mod off", file, nil, secondTown(3), all[1:], gone),
				} {
					want := characterLocations{{"npc:22", g.Town.second.current}, {"npc:23", secondTown(3)}, {"npc:24", secondTown(1)}}
					if !slices.Equal(g.Town.locations, want) {
						t.Errorf("%s: the characters stand at %v, want %v", name, g.Town.locations, want)
					}
				}
			} else {
				load(name+", by the tail, the mod on", file, lanternBook(4, druids), secondTown(3), all[1:])
				load(name+", by the tail, the mod off", file, nil, secondTown(3), all[1:])
			}
			if i == len(paths) {
				break
			}
			file, rows = withoutTownLeaf(t, file, paths[i]), rows && paths[i] != actions
		}
	}
	// A leaf that lost the name of the town.
	doc, err := sav.DecodeDocumentData(withoutTownLeaf(t, raw, form))
	if err != nil {
		t.Fatal(err)
	}
	a, err := readCurrentActions(&doc)
	if err != nil || a == nil || a.Town == nil {
		t.Fatal("the file has no town rows", err)
	}
	if m := a.Town.ModTown; m == nil || *m != (currentModTown{Mod: "isles", Key: "lantern", Near: 3}) {
		t.Fatalf("the file names the town %+v", m)
	}
	a.Town.ModTown = nil
	if err := writeTownRows(&doc, a); err != nil {
		t.Fatal(err)
	}
	nameless, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	load("no name of the town", nameless, lanternBook(4, druids), secondTown(2), all,
		ui.ModMismatchRow{Kind: ui.ModMismatchTownMoved, What: "4", Current: "Kaarg"})
	// The next save without the mod holds nothing of the town, and with the mod
	// on again the party stays where it is.
	later := load("the mod off", raw, nil, secondTown(3), all[1:], gone)
	if captureSecondCampaign(later.Town.second).offCatalog() {
		t.Error("a save after the LOAD without the mod still exceeds SAV")
	}
	load("the mod on again", exportTown(t, later), lanternBook(4, druids), secondTown(3), all[1:])

	with := func(f *FrontEnd, book *townBook) {
		camp := f.Campaign.Value()
		camp.Towns = book
		f.Campaign = resolved(camp, nil)
	}
	played, app, screen, n := abandonBaseTown(t, true)
	secondBagEnter(t, played, app, screen)
	with(played, lanternBook(4, druids))
	s := played.Town.second
	s.bindRows(played.Campaign.Value().Towns)
	s.entryTown, s.available = lantern, append(s.available, secondTown(2), secondTown(3))
	mission := skillExport(t, played, true, "entered from a mod's town")
	// The records alone state a mission of a mod behind one of the game.
	behind := newSecondCampaign()
	behind.current, behind.available = secondMission(25), []partyPlace{{1, 30}, {1, 25}}
	if doc, err = sav.DecodeDocumentData(withoutEngineDocument(t, mission)); err != nil {
		t.Fatal(err)
	}
	doc.Head.Mission = 25
	if doc.SecondTail, err = secondCampaignTail(Snapshot{second: captureSecondCampaign(behind)}); err != nil {
		t.Fatal(err)
	}
	alone, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	sf, err := sav.Open(alone)
	if err != nil {
		t.Fatal(err)
	}
	if session, err := secondFileSession(sf); err != nil || session.Second.Current != (currentSecondLocation{1, 25}) || !slices.Equal(session.Second.Available, []currentSecondLocation{{1, 30}, {1, 25}}) {
		t.Errorf("the records open mission 25 behind mission 30 with %v", err)
	}
	gone.Current = "3"
	for name, file := range map[string][]byte{"the whole file": mission, "the records": withoutEngineLeaf(t, mission)} {
		for _, to := range []struct {
			book *townBook
			home partyPlace
			rows []ui.ModMismatchRow
		}{{lanternBook(7, druids), secondTown(7), nil}, {nil, secondTown(3), []ui.ModMismatchRow{gone}}} {
			g, b, _, _ := abandonBaseTown(t, true)
			if to.book != nil {
				with(g, to.book)
			}
			open, town, err := g.RestoreOriginal(file)
			if town || open == nil {
				t.Fatalf("%s: mission LOAD: town %t, %v", name, town, err)
			}
			if got := movedTowns(t, err); !slices.Equal(got, to.rows) {
				t.Errorf("%s: the window says %+v, want %+v", name, got, to.rows)
			}
			if err := b.OpenMission(open); err != nil {
				t.Fatal(err)
			}
			if dest, line, _ := g.continuity(n, g.live.mission.state, g.live.advanceNotice)(ui.NoticeAbandon); dest != ui.NoticeToTown {
				t.Fatalf("%s: leaving the mission: %v, %q", name, dest, line)
			}
			if s := g.Town.second; s.current != to.home || s.has(to.home) != (to.book == nil) {
				t.Errorf("%s: the party returns to %v of %v, want %v", name, s.current, s.available, to.home)
			}
		}
	}
}
