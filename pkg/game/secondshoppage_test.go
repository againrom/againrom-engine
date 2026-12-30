package game

import (
	"encoding/json"
	"fmt"
	"image"
	"os"
	"slices"
	"testing"

	"againrom/pkg/render/text"
	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// secondShopPage is c's shop page with gold in the purse, shown.
func secondShopPage(c *secondCampaign, gold int) *townScreen {
	s := &townScreen{shopController: shopController{sess: &CampaignSession{Town: &Town{second: c, gold: gold}}, in: &InstallResources{}}}
	s.bindShop(s.bankShopRow())
	s.shop.shown = nil
	return s
}

func (s *townScreen) click(k ui.ShopControlKind, i int) ui.TownAction {
	return s.ShopClick(ui.ShopControl{Kind: k, Index: i})
}

// TestSecondShopPurchaseStopsAtTheBagBound refuses, before any gold moves,
// a purchase that would put the hero's bag with his offered units past what
// the SAVE producer writes; the campaign still saves.
func TestSecondShopPurchaseStopsAtTheBagBound(t *testing.T) {
	c := secondShopSample()
	*c.heroBag(), _ = secondShopTestTables.Units(secondshop.Item{Table: secondshop.Magic, Row: 70, Count: maxSecondBagUnits - 1, Price: 83})
	s := secondShopPage(c, 1000)
	offer(s, 1)
	s.click(ui.ShopControlShelfPick, 0)
	s.click(ui.ShopControlShelfCell, 0)
	s.click(ui.ShopControlButton, 1)
	if s.sess.Town.gold != 1000-125 || len(*c.heroBag()) != maxSecondBagUnits-1 || len(c.shop.selling()) != 1 {
		t.Fatalf("a purchase up to the bound: gold %d bag %d selling %v", s.sess.Town.gold, len(*c.heroBag()), c.shop.selling())
	}
	s.click(ui.ShopControlShelfCell, 0)
	s.click(ui.ShopControlButton, 1)
	if s.sess.Town.gold != 1000-125 || len(*c.heroBag()) != maxSecondBagUnits-1 || len(c.shop.buying()) != 1 {
		t.Fatalf("a purchase past the bound: gold %d bag %d buying %v", s.sess.Town.gold, len(*c.heroBag()), c.shop.buying())
	}
	if err := captureSecondCampaign(c).validate(); err != nil {
		t.Fatalf("SAVE refused after a refused purchase: %v", err)
	}
	s.click(ui.ShopControlButton, 0)
	if len(*c.heroBag()) != maxSecondBagUnits {
		t.Fatalf("undo: bag %d", len(*c.heroBag()))
	}
	if err := captureSecondCampaign(c).validate(); err != nil {
		t.Fatalf("SAVE refused a full bag: %v", err)
	}
	doll, full := secondDollShop(t, slices.Repeat([]sim.ItemInstance{secondDollAxe}, maxSecondBagUnits)...)
	offer(doll, doll.packCell(0))
	doll.ShopDrag(ui.ShopControl{Kind: ui.ShopControlDoll, Index: 1}, secondDollPack(doll, 0))
	if doll.sess.Carried[0].Worn[1] != secondDollTarge || len(*full.heroBag()) != maxSecondBagUnits-1 {
		t.Fatal("taking off the shield used the place reserved for Undo")
	}
	doll.click(ui.ShopControlButton, 0)
	if len(*full.heroBag()) != maxSecondBagUnits {
		t.Fatalf("after Undo with the shield still worn, bag holds %d units", len(*full.heroBag()))
	}
}

// TestSecondShopOlderLargeStackLoads loads an older document whose one hero
// stack holds more units than its list's entry bound, and refuses one past
// the bag's bound.
func TestSecondShopOlderLargeStackLoads(t *testing.T) {
	doc := func(n int) []byte {
		raw, _ := json.Marshal(map[string]any{"Bank": make([]int32, 1024), "Current": currentSecondLocation{1, 10},
			"Available": []currentSecondLocation{{1, 10}}, "Shop": map[string]any{"Records": secondshop.NewGameRecords,
				"Hero": []secondHeroItem{{Kind: secondshop.Magic, Row: 70, Quantity: n, Price: 83}}}})
		return raw
	}
	var older currentSecondCampaign
	if err := json.Unmarshal(doc(maxSecondShopItems+1), &older); err != nil {
		t.Fatalf("an older stack of %d units is refused: %v", maxSecondShopItems+1, err)
	}
	c := older.restore()
	c.adoptLegacyHero(secondShopTestTables)
	if len(*c.heroBag()) != maxSecondShopItems+1 {
		t.Fatalf("bag %d units", len(*c.heroBag()))
	}
	raw, err := json.Marshal(captureSecondCampaign(c))
	if err == nil {
		err = json.Unmarshal(raw, new(currentSecondCampaign))
	}
	if err != nil {
		t.Fatalf("the loaded bag does not save: %v", err)
	}
	if err := json.Unmarshal(doc(maxSecondBagUnits+1), new(currentSecondCampaign)); err == nil {
		t.Fatal("an older stack past the bag's bound loads")
	}
}

// TestSecondShopPageKeepsUnstackableLotsApart stages two equal enchanted
// items and two units of one book through the page: each merchant's lot is
// its own table place. A short purse refuses both; an affordable pair of
// books is one stack of two in the bag view, and the two offered books join
// one place (DIV-1473).
func TestSecondShopPageKeepsUnstackableLotsApart(t *testing.T) {
	armour := secondshop.Item{Table: secondshop.Armor, Row: 3, Class: 1, Material: 2, Effects: []sim.ItemEffect{{Kind: 15, Operand: 4}}, Count: 1, Price: 901}
	c := secondShopSample()
	*c.heroBag() = nil
	c.shop.shelves[0] = secondShopItems(secondShopTestTables, []secondshop.Item{armour, armour})
	s := secondShopPage(c, 901)
	s.click(ui.ShopControlShelfPick, 0)
	s.click(ui.ShopControlShelfCell, 0)
	s.click(ui.ShopControlShelfCell, 1) // cell 0 stays, empty (R2-ENGINE-5740)
	if len(c.shop.Table()) != 2 {
		t.Fatalf("two enchanted items staged as %d places", len(c.shop.Table()))
	}
	s.click(ui.ShopControlButton, 1)
	if s.sess.Town.gold != 901 || len(*c.heroBag()) != 0 || secondShopUnits(c) != 2 {
		t.Fatalf("enchanted whole refusal: gold %d bag %d pending %d", s.sess.Town.gold, len(*c.heroBag()), secondShopUnits(c))
	}

	c = secondShopSample()
	*c.heroBag() = nil
	s = secondShopPage(c, 1000)
	s.click(ui.ShopControlShelfPick, 3)
	s.click(ui.ShopControlShelfCell, 0)
	s.click(ui.ShopControlShelfCell, 0)
	if len(c.shop.Table()) != 2 {
		t.Fatalf("two units of a book staged as %d places", len(c.shop.Table()))
	}
	s.click(ui.ShopControlButton, 1)
	if s.sess.Town.gold != 1000 || len(*c.heroBag()) != 0 || secondShopUnits(c) != 2 {
		t.Fatalf("book whole refusal: gold %d bag %d pending %d", s.sess.Town.gold, len(*c.heroBag()), secondShopUnits(c))
	}
	s.sess.Town.gold = 2000
	s.click(ui.ShopControlButton, 1)
	v := s.ShopScreen()
	if len(*c.heroBag()) != 2 || v.Pack[1].Count != 2 || v.Pack[2].Count != 0 {
		t.Fatalf("two books in the bag view: bag %d cells %d %d", len(*c.heroBag()), v.Pack[1].Count, v.Pack[2].Count)
	}
	offer(s, 1)
	offer(s, 1)
	if got := c.shop.selling(); len(got) != 1 || got[0].Count != 2 {
		t.Fatalf("two offered books: %v", got)
	}
}

// TestSecondShopPageTableHoldsFive fills the second game's five places:
// a sixth distinct lot is refused, a joining unit admitted, the wheel turns
// nothing, return and undo free places. The first game's holds five too.
func TestSecondShopPageTableHoldsFive(t *testing.T) {
	c := secondShopSample()
	c.shop.shelves[0] = []ShopItem{magicUnit(69, 2, 10)}
	for row := 70; row < 74; row++ {
		c.shop.shelves[0] = append(c.shop.shelves[0], magicUnit(row, 1, int64(row-59)))
	}
	*c.heroBag() = nil
	for row := 80; row < 83; row++ {
		units, _ := secondShopTestTables.Units(secondshop.Item{Table: secondshop.Magic, Row: row, Count: 1, Price: 20})
		*c.heroBag() = append(*c.heroBag(), units...)
	}
	s := secondShopPage(c, 1000)
	s.click(ui.ShopControlShelfPick, 0)
	s.click(ui.ShopControlShelfCell, 0)
	offer(s, s.packCell(0))
	offer(s, s.packCell(0))
	// A taken lot leaves its cell empty (R2-ENGINE-5740).
	s.click(ui.ShopControlShelfCell, 1)
	s.click(ui.ShopControlShelfCell, 2)
	if got := c.shop.Table(); len(got) != ShopTablePlaces || len(*c.heroBag()) != 1 {
		t.Fatalf("five mixed lots: table %d places, bag %d", len(got), len(*c.heroBag()))
	}
	s.click(ui.ShopControlShelfCell, 3)
	offer(s, s.packCell(0))
	if got := c.shop.Table(); len(got) != ShopTablePlaces || c.shop.shelves[0][3].Count != 1 || len(*c.heroBag()) != 1 {
		t.Fatalf("a sixth distinct lot: table %d places, shelf entry %d, bag %d", len(got), c.shop.shelves[0][3].Count, len(*c.heroBag()))
	}
	// The offers over the rim stand behind it (R2-ENGINE-6419).
	s.click(ui.ShopControlShelfCell, 0)
	if got := c.shop.Table(); len(got) != ShopTablePlaces || got[0].ShopItem.Count != 2 || c.shop.shelves[0][0].Count != 0 {
		t.Fatalf("a joining unit at capacity: table %d places, its pile %d units", len(got), got[0].ShopItem.Count)
	}
	c.shop.shelves[1] = []ShopItem{magicUnit(69, 1, 10)}
	s.click(ui.ShopControlShelfPick, 1)
	s.click(ui.ShopControlShelfCell, 0)
	if got := c.shop.Table(); len(got) != ShopTablePlaces || got[0].ShopItem.Count != 3 || shelfUnits(&c.shop, 1) != 0 {
		t.Fatalf("matching potion from another shelf at capacity: %+v", got)
	}
	s.click(ui.ShopControlShelfPick, 0)
	v := s.ShopScreen()
	at := v.Layout.TableCellRect(0).Min.Add(image.Pt(40, 40))
	if got := v.Layout.WheelAt(at); got != ui.ShopWheelNone {
		t.Fatalf("the wheel over the second game's table turns region %d", got)
	}
	for _, turn := range []int{+1, -1, +5} {
		s.ShopScroll(ui.ShopWheelTable, turn)
		if v = s.ShopScreen(); v.TableOffset != 0 {
			t.Fatalf("a turn of %d moved the strip to %d", turn, v.TableOffset)
		}
	}
	table := c.shop.Table()
	for i, cell := range v.Table {
		if !cell.Occupied() || int32(cell.Count) != table[i].ShopItem.Count {
			t.Fatalf("cell %d shows %d units, place %d holds %d", i, cell.Count, i, table[i].ShopItem.Count)
		}
	}
	mine := slices.IndexFunc(table, func(p ShopPlace) bool { return p.Mine })
	s.click(ui.ShopControlTableCell, mine)
	if got := c.shop.Table(); len(got) != ShopTablePlaces-1 || len(*c.heroBag()) != 2 {
		t.Fatalf("a returned place: table %d places, bag %d", len(got), len(*c.heroBag()))
	}
	offer(s, s.packCell(0))
	if got := c.shop.Table(); len(got) != ShopTablePlaces || len(*c.heroBag()) != 1 {
		t.Fatalf("the lot after a return: table %d places, bag %d", len(got), len(*c.heroBag()))
	}
	s.click(ui.ShopControlButton, 0)
	units := func(row int) (n int32) {
		for _, list := range c.shop.stock() {
			for _, it := range list {
				if it.Table == secondshop.Magic && it.Row == row {
					n += it.Count
				}
			}
		}
		return n
	}
	if len(c.shop.Table()) != 0 || len(*c.heroBag()) != 3 || units(69) != 3 || shelfUnits(&c.shop, 1) != 1 || units(70) != 1 || units(71) != 1 {
		t.Fatalf("undo: table %d, bag %d, stock units %d %d %d", len(c.shop.Table()), len(*c.heroBag()), units(69), units(70), units(71))
	}
	// The undo returned each unit to the shelf it came off (R2-ENGINE-2340).
	s.click(ui.ShopControlShelfCell, len(c.shop.Shelf(0))-2)
	s.click(ui.ShopControlButton, 1)
	if len(c.shop.Table()) != 0 || s.sess.Town.gold != 1000-13 || len(*c.heroBag()) != 4 || c.shop.shelves[0][3].Count != 0 {
		t.Fatalf("the lot after undo, bought: table %d gold %d bag %d", len(c.shop.Table()), s.sess.Town.gold, len(*c.heroBag()))
	}

	f, first := shopRoom(t, nil)
	shelf := shopRoomShelves[roomWeapons].shelf
	f.Shop.shelves[shelf] = nil
	for i := range ShopTablePlaces + 1 {
		f.Shop.shelves[shelf] = append(f.Shop.shelves[shelf], ShopItem{Code: 0x0101, Price: int32(10 + i), Count: 1})
	}
	click(first, ui.ShopControlShelfPick, roomWeapons)
	for i := range ShopTablePlaces + 1 {
		click(first, ui.ShopControlShelfCell, i)
	}
	first.ShopScroll(ui.ShopWheelTable, +1)
	if v := first.ShopScreen(); len(f.Shop.Table()) != ShopTablePlaces || shelfUnits(f.Shop, shelf) != 1 || !v.Shelf[0].Emptied || v.TableOffset != 0 || ui.ShopWheelAt(at) != ui.ShopWheelNone {
		t.Fatalf("first game: table %d, shelf %d, strip from %d", len(f.Shop.Table()), len(f.Shop.Shelf(shelf)), v.TableOffset)
	}
}

// TestSecondShopPageGoldFollowsTheBag draws the gold after the bag's items
// and a merchant's item on the table on the shelf's back, under the room's
// shop rules: a bought item takes the first cell ahead of the gold, a click
// on the gold offers nothing, and an item offered for sale keeps the bag's
// back.
func TestSecondShopPageGoldFollowsTheBag(t *testing.T) {
	c := secondShopSample()
	*c.heroBag() = nil
	s := secondShopPage(c, 1000)
	s.shop.page = func() *town.ShopSpec {
		return &town.ShopSpec{MoneyLast: true, MoneySigned: true, TableShelfBack: true}
	}
	if v := s.ShopScreen(); !v.Pack[0].Money || !v.Pack[0].MoneySigned || v.Pack[1].Occupied() {
		t.Fatalf("empty bag: pack %+v", v.Pack[:2])
	}
	s.click(ui.ShopControlShelfPick, 0)
	s.click(ui.ShopControlShelfCell, 0)
	if v := s.ShopScreen(); v.Table[0].Back != ui.ShopBackAffordable {
		t.Fatalf("an item to buy draws back %d, want the shelf's %d", v.Table[0].Back, ui.ShopBackAffordable)
	}
	s.click(ui.ShopControlButton, 1)
	v := s.ShopScreen()
	if v.Pack[0].Money || !v.Pack[0].Occupied() || !v.Pack[1].Money || v.Pack[1].Count != 1000-125 {
		t.Fatalf("after a buy: pack %+v", v.Pack[:2])
	}
	offer(s, 1)
	if len(c.shop.Table()) != 0 {
		t.Fatalf("a click on the gold offered %v", c.shop.Table())
	}
	offer(s, 0)
	v = s.ShopScreen()
	if len(c.shop.selling()) != 1 || v.Table[0].Back != ui.ShopBackItem || !v.Pack[0].Money {
		t.Fatalf("offer: selling %v table back %d pack %+v", c.shop.selling(), v.Table[0].Back, v.Pack[0])
	}
	s.shop.page = nil
	if v := s.ShopScreen(); !v.Pack[0].Money {
		t.Fatalf("without the rules the gold is not first: %+v", v.Pack[0])
	}
}

func TestShopGoldReturnsToDisplayOnly(t *testing.T) {
	for _, gold := range []int{1000, 100, 0, -8} {
		c := secondShopSample()
		*c.heroBag() = nil
		s := secondShopPage(c, gold)
		s.shop.page = func() *town.ShopSpec { return &town.ShopSpec{MoneyLast: true, MoneySigned: true} }
		cell := ui.ShopControl{Kind: ui.ShopControlPackCell}
		s.ShopLift(cell, true)
		s.ShopDrag(cell, ui.ShopControl{Kind: ui.ShopControlTableCell})
		s.ShopLift(cell, false)
		want := int64(gold + min(gold, 1))
		if v := s.ShopScreen(); v.Purse != want || v.Pack[0].Balance != want || len(c.shop.Table()) != 0 {
			t.Fatalf("return at %d: purse %d cell %d table %v", gold, v.Purse, v.Pack[0].Balance, c.shop.Table())
		}
		cell.Shift = true
		s.ShopLift(cell, true)
		s.ShopLift(cell, false)
		if v := s.ShopScreen(); v.Purse != 2*want || s.sess.Town.Gold() != gold {
			t.Fatalf("whole purse at %d: shown %d funds %d", gold, v.Purse, s.sess.Town.Gold())
		}
		s.ShopClick(ui.ShopControl{Kind: ui.ShopControlPackCell})
		if v := s.ShopScreen(); v.Purse != 2*want+min(2*want, 1) || s.sess.Town.Gold() != gold {
			t.Fatalf("double click at %d: shown %d funds %d", gold, v.Purse, s.sess.Town.Gold())
		}
		if gold > 0 {
			s.click(ui.ShopControlShelfPick, 0)
			s.click(ui.ShopControlShelfCell, 0)
			s.click(ui.ShopControlButton, 1)
			if gold == 100 {
				if s.sess.Town.Gold() != gold || len(c.shop.buying()) != 1 {
					t.Fatal("display credit bought an unaffordable item")
				}
			} else if v := s.ShopScreen(); v.Purse != 875 || s.sess.Town.Gold() != 875 {
				t.Fatalf("purchase: shown %d funds %d", v.Purse, s.sess.Town.Gold())
			}
		}
	}
}

// TestSecondShopPlaqueAnchorsCheckTheCaptionPositions draws the second
// game's four shop command captions from each town's profile offsets and
// checks the draw anchors against R2-ENGINE-4640: labels at P+(554,34),
// (553,84), (553,133), (554,179) and values at P+(554,52), (553,99),
// (553,148), (554,197) below the page origin.
func TestSecondShopPlaqueAnchorsCheckTheCaptionPositions(t *testing.T) {
	font := &text.Font{Glyphs: make([]text.Glyph, 224)}
	for i := range font.Glyphs {
		font.Glyphs[i] = text.Glyph{Width: 5, Height: 16, Advance: 5}
	}
	labels := [4]string{"Undo", "Buy", "Sell", "Exit"}
	wantLabels := [4]image.Point{{554, 34}, {553, 84}, {553, 133}, {554, 179}}
	wantValues := [4]image.Point{{554, 52}, {553, 99}, {553, 148}, {554, 197}}
	for id := 1; id <= 3; id++ {
		d := secondTownDescription(id)
		if d.RoomButtons == nil || !d.RoomButtons.BuyDebit {
			t.Fatalf("town %d: set BuyDebit to show a pending purchase below zero", id)
		}
		r := d.Room("shop")
		l := ui.FirstShopLayout()
		l.Character, l.Book = false, false
		for i := range l.LabelOffset {
			l.LabelOffset[i] = r.Shop.LabelOffset[i].Pt()
			l.ValueOffset[i] = r.Shop.ValueOffset[i].Pt()
		}
		l.CentreCaptions = r.Shop.CentreCaptions
		v := ui.ShopScreenView{Font: font, Layout: &l, BuyDebit: d.RoomButtons.BuyDebit, Purse: 1000, Buy: 1000, Sell: 1000, Total: 1000,
			Words: ui.Words{ShopUndo: labels[0], ShopBuy: labels[1], ShopSell: labels[2], ShopExit: labels[3]},
			Live:  [4]bool{true, true, true, true}}
		calls := text.Record(func() { ui.ComposeShopScreen(v, image.Point{}, false, nil, false) })
		for i, r := range l.Button {
			rows := map[int][]text.DrawCall{}
			for _, call := range calls {
				if !call.Flat && image.Pt(call.X, call.Y).In(r) {
					rows[call.Y] = append(rows[call.Y], call)
				}
			}
			if len(rows) != 2 {
				t.Fatalf("town %d button %d: %d caption rows, want 2: %v", id, i, len(rows), rows)
			}
			var tops []int
			for y := range rows {
				tops = append(tops, y)
			}
			slices.Sort(tops)
			for row, want := range []image.Point{wantLabels[i], wantValues[i]} {
				caption := labels[i]
				if row == 1 {
					caption = "1,000"
					if i == 1 {
						caption = "-1,000"
						if rows[tops[row]][0].Glyph != font.GlyphFor('-') {
							t.Errorf("town %d: draw the minus before the pending buy amount", id)
						}
					}
				}
				w, _ := font.Measure(caption)
				line := rows[tops[row]]
				x := line[0].X
				for _, call := range line[1:] {
					x = min(x, call.X)
				}
				got := image.Pt(x+w/2, tops[row]+font.Height()/2)
				if got != want {
					t.Errorf("town %d button %d row %d: anchor %v, want %v", id, i, row, got, want)
				}
			}
		}
	}
}

// TestReleaseSecondShopPlaqueAnchorsOnTheInstall draws towns 2 and 3's shop pages
// from the root AGAINROM_ASSETS names and skips without it, and checks the
// command plaques at the anchors of R2-ENGINE-2672 and R2-ENGINE-4640 for
// values of both widths, and a pressed plaque one pixel lower.
func TestReleaseSecondShopPlaqueAnchorsOnTheInstall(t *testing.T) {
	root := os.Getenv("AGAINROM_ASSETS")
	if root == "" {
		t.Skip("no AGAINROM_ASSETS: the second game's shop pages need a lawful install")
	}
	t.Setenv("AGAINROM_ASSETS", root)
	wantLabels := [4]image.Point{{554, 34}, {553, 84}, {553, 133}, {554, 179}}
	wantValues := [4]image.Point{{554, 52}, {553, 99}, {553, 148}, {554, 197}}
	for _, id := range []int{2, 3} {
		t.Run(fmt.Sprintf("town %d", id), func(t *testing.T) {
			f, app, s, _ := secondShopLaterTown(t, id)
			secondShopEnter(t, f, app, s)
			v := s.ShopScreen()
			font := v.Font
			if v.ButtonStyle != nil && v.ButtonStyle.Font != nil {
				font = v.ButtonStyle.Font
			}
			if font == nil || font.Height() == 0 {
				t.Fatal("the shop page has no command font")
			}
			names := [4]string{v.Words.ShopUndo, v.Words.ShopBuy, v.Words.ShopSell, v.Words.ShopExit}
			purse, buy, sell, total := v.Purse, v.Buy, v.Sell, v.Total
			for _, shown := range [][4]int64{{0, 0, 0, 0}, {1000, -3, 997, 10}, {100, 15, 1000, 997}} {
				v.Purse, v.Sell, v.Total = shown[0], shown[2], shown[3]
				v.Buy = shown[1]
				if v.BuyDebit {
					v.Buy = -shown[1]
				}
				for i := range v.Layout.Button {
					caption := [2]string{names[i], ui.GroupDigits(int64(shown[i]))}
					want := [2]image.Point{wantLabels[i], wantValues[i]}
					for pressed := range 2 {
						if pressed == 1 && !v.Live[i] {
							continue
						}
						hover, hasHover := image.Point{}, pressed == 1
						if hasHover {
							r := v.Layout.Button[i]
							hover = r.Min.Add(r.Max).Div(2)
							v.Press = ui.ShopControl{Kind: ui.ShopControlButton, Index: i}
						} else {
							v.Press = ui.ShopControl{}
						}
						calls := text.Record(func() { ui.ComposeShopScreen(v, hover, hasHover, nil, false) })
						r := v.Layout.Button[i]
						rows := map[int][]text.DrawCall{}
						for _, call := range calls {
							if !call.Flat && image.Pt(call.X, call.Y).In(r) {
								rows[call.Y] = append(rows[call.Y], call)
							}
						}
						if len(rows) != 2 {
							t.Fatalf("town %d button %d pressed %t: %d caption rows, want 2: %v", id, i, pressed == 1, len(rows), rows)
						}
						var tops []int
						for y := range rows {
							tops = append(tops, y)
						}
						slices.Sort(tops)
						for row := range 2 {
							if pressed == 1 {
								want[row].Y++
							}
							w, _ := font.Measure(caption[row])
							line := rows[tops[row]]
							x := line[0].X
							for _, call := range line[1:] {
								x = min(x, call.X)
							}
							got := image.Pt(x+w/2, tops[row]+font.Height()/2)
							if got != want[row] {
								t.Errorf("town %d button %d pressed %t row %d (%q): anchor %v, want %v", id, i, pressed == 1, row, caption[row], got, want[row])
							}
						}
					}
				}
			}
			v.Purse, v.Buy, v.Sell, v.Total = purse, buy, sell, total
		})
	}
}

// TestSecondShopRoomsCarryTheOriginalsArt checks the shop rooms' data: the
// pack strip, its arrows, the gold picture and backinv.bmp in every town;
// the caption offsets of R2-ENGINE-4640 in every town and its category
// layers, the subtree each category's region matches on the catalogue shots.
func TestSecondShopRoomsCarryTheOriginalsArt(t *testing.T) {
	labelOffset := [4]town.Point{{0, 6}, {0, 4}, {0, 6}, {0, 6}}
	valueOffset := [4]town.Point{{0, 1}, {0, -1}, {0, 1}, {0, 1}}
	for id := 1; id <= 3; id++ {
		r := secondTownDescription(id).Room("shop")
		if r == nil || r.Shop == nil || !r.Shop.MoneyLast || !r.Shop.MoneySigned || !r.Shop.TableShelfBack {
			t.Fatalf("town %d: shop rules %+v", id, r)
		}
		if r.Shop.LabelOffset != labelOffset || r.Shop.ValueOffset != valueOffset {
			t.Errorf("town %d label offsets %v value offsets %v, want %v and %v",
				id, r.Shop.LabelOffset, r.Shop.ValueOffset, labelOffset, valueOffset)
		}
		if !r.Shop.CentreCaptions {
			t.Errorf("town %d shop captions are not centred", id)
		}
		for _, claim := range []string{"R2-ENGINE-2672", "R2-ENGINE-1385", "R2-ENGINE-4640"} {
			if !slices.Contains(r.Shop.Cite, claim) {
				t.Errorf("town %d shop rules do not cite %s", id, claim)
			}
		}
		keys := map[string]string{}
		for _, a := range r.Art {
			keys[a.Name] = a.Key
		}
		for name, key := range map[string]string{"pack": "graphics/interface/invframe.bmp", "pack-arrow": "graphics/interface/invarrow%d.bmp",
			"coin": "graphics/interface/money/money.16a", "back/1": "graphics/interface/backinv.bmp"} {
			if keys[name] != key {
				t.Errorf("town %d: %s is %q, want %q", id, name, keys[name], key)
			}
		}
	}
	if rom1Shop := ROM1TownDescription().Room("shop"); rom1Shop.Shop.MoneySigned || rom1Shop.Shop.CentreCaptions {
		t.Errorf("first game shop marks MoneySigned %t or CentreCaptions %t",
			rom1Shop.Shop.MoneySigned, rom1Shop.Shop.CentreCaptions)
	}
	r := secondTownDescription(1).Room("shop")
	keys := map[string]string{}
	for _, a := range r.Scene.Art {
		keys[a.Name] = a.Key
	}
	at := map[string]town.Point{}
	for _, l := range r.Scene.Layers {
		at[l.Actor] = l.At
	}
	for i, want := range []struct {
		actor, key string
		at         town.Point
	}{{"rack-armour", "04", town.Point{353, 108}}, {"rack-weapons", "03", town.Point{197, 108}},
		{"rack-magic", "02", town.Point{313, 20}}, {"rack-books", "01", town.Point{201, 20}}} {
		if k := keys[fmt.Sprintf("rack/%d", i)]; k != "graphics/interface/shopanim/"+want.key+"/%d.bmp" || at[want.actor] != want.at {
			t.Errorf("category %d: art %q at %v, want subtree %s at %v", i, k, at[want.actor], want.key, want.at)
		}
	}
}
