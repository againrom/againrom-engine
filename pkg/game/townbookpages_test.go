package game

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// townBookSpells gives table every spell of game g's profile, castable.
func townBookSpells(table *mapload.Table, g rules.SpellGame) {
	params := make([]int32, 19)
	params[1], params[2], params[4], params[6] = 3, 1, 1, 7
	rows := dbCollection{{}}
	for _, p := range rules.SpellProfile(g) {
		rows = append(rows, dbEntry{name: strings.ReplaceAll(p.Name, "_", " "), params: params})
	}
	table.Spells = rows
}

// townBookPoint is the centre of cell i of the open town book in view v.
func townBookPoint(v ui.ShopScreenView, i int) image.Point {
	at := image.Pt(0, 303)
	if v.Layout != nil {
		at = at.Add(v.Layout.BookOffset)
	}
	return at.Add(image.Pt(6+i%12*38+18, 6+i/12*38+18))
}

// townBookTurns opens the town book of a 28-position mod book with spell id
// at position 28: the message line names page 1 of 2, a press on the book
// turns to page 2, whose fourth cell is position 28 with id's tip, and the
// next press returns to page 1; closing and opening shows page 1.
func townBookTurns(t *testing.T, s *townScreen, id uint16) {
	t.Helper()
	page := func(n int) string { return fmt.Sprintf(s.in.Words.Engine.Text("town.book.page"), n, 2) }
	if act := s.ShopClick(ui.ShopControl{Kind: ui.ShopControlBook}); act.Msg != page(1) {
		t.Fatalf("opening the book said %q, want %q", act.Msg, page(1))
	}
	v := s.ShopScreen()
	if !v.Book || len(v.Spells) != 28 || v.BookPage != 0 || v.Spells[27].ID != uint32(id) {
		t.Fatalf("open book %v, %d positions, page %d, position 28 %+v", v.Book, len(v.Spells), v.BookPage, v.Spells[len(v.Spells)-1])
	}
	if act := s.ShopClick(ui.ShopControl{Kind: ui.ShopControlSpell, Index: -1}); act.Msg != page(2) {
		t.Fatalf("the press on the book said %q, want %q", act.Msg, page(2))
	}
	v = s.ShopScreen()
	if v.BookPage != 1 {
		t.Fatalf("after the press the book shows page %d, want 2", v.BookPage+1)
	}
	want := v.Spells[27].Name
	if len(v.Spells[27].Info) > 0 {
		want = v.Spells[27].Info[0]
	}
	if lines, ok := ui.ShopHoverLines(v, townBookPoint(v, 3)); !ok || want == "" || lines[0] != want {
		t.Fatalf("page 2's fourth cell tips %v %v, want position 28's %q", lines, ok, want)
	}
	if act := s.ShopClick(ui.ShopControl{Kind: ui.ShopControlSpell, Index: 27}); act.Msg != page(1) || s.ShopScreen().BookPage != 0 {
		t.Fatalf("the second press said %q on page %d, want page 1", act.Msg, s.ShopScreen().BookPage+1)
	}
	s.ShopClick(ui.ShopControl{Kind: ui.ShopControlSpell})
	if act := s.ShopClick(ui.ShopControl{Kind: ui.ShopControlBook}); act.Msg != "" || s.ShopScreen().Book {
		t.Fatalf("closing the book said %q", act.Msg)
	}
	s.ShopClick(ui.ShopControl{Kind: ui.ShopControlBook})
	if v = s.ShopScreen(); v.BookPage != 0 {
		t.Fatalf("the book opened again on page %d", v.BookPage+1)
	}
}

// In the first game's shop the town book of a 28-position mod book shows
// positions 25 to 28 on its second page; the game's own 24-position book
// opens with nothing said and a press on it keeps its one page.
func TestTheFirstTownBookOfAModBookOf28PositionsTurnsToPositions25To28(t *testing.T) {
	const id = 6
	f, s := shopRoom(t, nil)
	townBookSpells(f.Table, rules.SpellGameFirst)
	f.Carried[0].KnownSpells = 1 << id
	if act := s.ShopClick(ui.ShopControl{Kind: ui.ShopControlBook}); act.Msg != "" {
		t.Fatalf("the game's own book said %q on opening", act.Msg)
	}
	if act := s.ShopClick(ui.ShopControl{Kind: ui.ShopControlSpell}); act.Msg != "" || s.ShopScreen().BookPage != 0 || len(s.ShopScreen().Spells) != 24 {
		t.Fatalf("a press on the game's own book said %q, page %d, %d positions", act.Msg, s.ShopScreen().BookPage+1, len(s.ShopScreen().Spells))
	}
	s.ShopClick(ui.ShopControl{Kind: ui.ShopControlBook})
	wideBookTable(t, rules.SpellGameFirst, id)(f)
	townBookTurns(t, s, id)
}

// In the second game's composed shop, whose pane moves the book 2 pixels
// down, the same pages hold.
func TestTheSecondTownBookOfAModBookOf28PositionsTurnsToPositions25To28(t *testing.T) {
	const id = 24
	f, _, s := secondCampaignFixtureFiles(t, false)
	f.Table = secondDollTable()
	townBookSpells(f.Table, rules.SpellGameSecond)
	f.Carried = []mapload.PartyMember{{ID: "hero", Name: "Aldor", PlayerCharacter: true, StartingHero: true, KnownSpells: 1 << id}}
	c := secondShopSample()
	c.current, c.available, c.room = partyPlace{2, 1}, []partyPlace{{2, 1}}, secondTownShop
	f.Town.second, f.Town.gold = c, 500
	s.bindShop(s.bankShopRow())
	s.shop.shown = nil
	s.composed = newTownSceneState(nil)
	d, ok := s.composedTown()
	if !ok {
		t.Fatal("no composed town")
	}
	s.composed.art[d.Town+"/shop"] = &townRoomArt{scene: &town.Art{}}
	wideBookTable(t, rules.SpellGameSecond, id)(f)
	if v := s.ShopScreen(); v.Layout == nil || !v.Layout.Book || v.Layout.BookOffset != image.Pt(0, 2) {
		t.Fatalf("the second shop's layout %+v has no book 2 pixels down", v.Layout)
	}
	townBookTurns(t, s, id)
}
