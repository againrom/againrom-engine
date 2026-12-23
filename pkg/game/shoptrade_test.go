package game

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// shopTradeCell is one cell the page shows, without the object it stands for.
type shopTradeCell struct {
	Code    uint16
	Kind    int
	Price   int32
	Count   int32
	Effects string
}

// shopTradeSight is what a player sees of a deal.
type shopTradeSight struct {
	Shelves [shopShelfCount][]shopTradeCell
	Pack    []shopTradeCell
	Table   []shopTradeCell
	Purse   int
}

func shopTradeSeen(s *townScreen) shopTradeSight {
	cell := func(item ShopItem) shopTradeCell {
		v := item.Instance()
		return shopTradeCell{v.Code, int(v.Kind), v.Price, item.Count, fmt.Sprint(v.Effects)}
	}
	seen := shopTradeSight{Purse: s.sess.Town.Gold()}
	for k := range seen.Shelves {
		for _, item := range s.deal().Shelf(ShopShelf(k)) {
			seen.Shelves[k] = append(seen.Shelves[k], cell(item))
		}
	}
	for _, stack := range s.shopPackStacks() {
		seen.Pack = append(seen.Pack, cell(shopItemFromInstance(stack.Instance(), int32(stack.Count))))
	}
	for _, place := range s.deal().Table() {
		seen.Table = append(seen.Table, cell(place.ShopItem))
	}
	return seen
}

// One deal runs in every town of both games: a new campaign's and one an
// original's SAV opened. Standing in the shop writes the SAV unchanged; the
// undo files the goods back, and the SAVE after a purchase, a sale and an undo
// opens on the same pack, counter and purse. No SAV holds the stock (DIV-3045).
func TestShopDealLoadsBackTheSameInEveryTown(t *testing.T) {
	firstLoad := func(f *FrontEnd, raw []byte) *FrontEnd {
		next := &FrontEnd{InstallResources: f.InstallResources}
		if _, town, err := next.RestoreOriginal(raw); err != nil || !town {
			t.Fatal("cold town LOAD", town, err)
		}
		return next
	}
	secondLoad := func(_ *FrontEnd, raw []byte) *FrontEnd { return coldSecondTown(t, raw) }
	for _, town := range []struct {
		name string
		room int
		open func() *FrontEnd
		load func(*FrontEnd, []byte) *FrontEnd
	}{
		{"first game, new campaign", roomArmour, func() *FrontEnd {
			f, _ := shopRoom(t, nil)
			f.Town.open = true
			hero := &f.Carried[0]
			hero.ID, hero.Name, hero.StartingHero, hero.PlayerCharacter, hero.Profile.Fighter = "hero", "Hero", true, true, true
			hero.Hero = data.NewHero(data.Spread{Body: 25, Reaction: 25, Mind: 25, Spirit: 25}, 1)
			return f
		}, firstLoad},
		{"first game, an original's SAV", roomMagic, func() *FrontEnd {
			raw, front := cityProjectionSource(t)
			f := cityProjectionLoad(t, raw, front)
			shopSaveCapacity(f)
			f.Shop.shelves[ShelfMagic] = []ShopItem{{Code: 0x0e01, Kind: 1, Price: 11, Count: 3, Weight: 1, WeightPresent: true}}
			return f
		}, firstLoad},
		{"second game, new campaign", 0, func() *FrontEnd {
			f, _, _ := secondCampaignFixtureFiles(t, false)
			f.Table = secondDollTable()
			f.Carried = []mapload.PartyMember{{ID: "hero", Name: "Aldor", PlayerCharacter: true, StartingHero: true}}
			c := secondShopSample()
			c.current, c.available, c.room = partyPlace{2, 1}, []partyPlace{{2, 1}, {1, 10}}, secondTownSquare
			c.bank[768] = 10
			f.Town.second, f.Town.gold = c, 500
			return f
		}, secondLoad},
		{"second game, an original's SAV", 0, func() *FrontEnd {
			f := coldSecondTown(t, withoutEngineDocument(t, secondTownSave(t)))
			f.Town.second.shop = secondShopSample().shop
			return f
		}, secondLoad},
	} {
		t.Run(town.name, func(t *testing.T) {
			f := town.open()
			save := func() []byte {
				t.Helper()
				defer recordOnSquare(f)()
				raw, err := exportTownRecord(f)
				if err != nil {
					t.Fatal(err)
				}
				return raw
			}
			enter := func(f *FrontEnd) *townScreen {
				s := f.TownScreen().(*townScreen)
				if s.room = roomShop; f.Town.second != nil {
					// The fixture has no art to show the room with.
					f.Town.second.room = secondTownShop
					s.bindShop(s.bankShopRow())
					s.shop.shown = nil
				}
				return s
			}
			untouched := save()
			s := enter(f)
			for button := range 3 {
				click(s, ui.ShopControlButton, button)
			}
			click(s, ui.ShopControlShelfPick, town.room)
			if raw := save(); !bytes.Equal(raw, untouched) {
				t.Fatalf("standing in the shop wrote %d SAV bytes unlike the %d before", len(raw), len(untouched))
			}

			purse := s.sess.Town.Gold()
			click(s, ui.ShopControlShelfCell, 0)
			click(s, ui.ShopControlButton, 1)
			bought := s.sess.Town.Gold()
			if bought >= purse || len(s.deal().Table()) != 0 {
				t.Fatalf("the purchase left the purse %d of %d and the counter %+v", bought, purse, s.deal().Table())
			}
			offer(s, s.packCell(0))
			click(s, ui.ShopControlButton, 2)
			if s.sess.Town.Gold() <= bought || len(s.deal().Table()) != 0 {
				t.Fatalf("the sale left the purse %d of %d and the counter %+v", s.sess.Town.Gold(), bought, s.deal().Table())
			}
			before := shopTradeSeen(s)
			click(s, ui.ShopControlShelfCell, 0)
			if len(before.Pack) != 0 {
				offer(s, s.packCell(0))
			}
			if n := len(s.deal().Table()); n == 0 || len(before.Pack) != 0 && n != 2 {
				t.Fatalf("the counter holds %d places", n)
			}
			click(s, ui.ShopControlButton, 0)
			undone := shopTradeSeen(s)
			if !reflect.DeepEqual(undone.Shelves, before.Shelves) || undone.Purse != before.Purse || len(undone.Table) != 0 {
				t.Fatalf("the undo left %+v, want %+v", undone, before)
			}
			seen := shopTradeSeen(enter(town.load(f, save())))
			if seen.Shelves = undone.Shelves; !reflect.DeepEqual(seen, undone) {
				t.Fatalf("the LOAD shows\n%+v, want\n%+v", seen, undone)
			}
		})
	}
}

// A worn item without a price of its own is offered at its row's price and
// sells, in a town that already holds its objects as in a new one. An offer a
// full table refuses closes the spell book over the table. The drag in the
// shop on a map moves the shown pack.
func TestShopFigureFullTableAndPackDragGoOneWay(t *testing.T) {
	for _, objects := range []bool{false, true} {
		f, s := shopRoom(t, nil)
		const slot = 7
		boots := sim.PlainItem(uint16(f.Shop.Shelf(ShelfArmour)[0].Code))
		f.Carried[0].ID = "hero"
		f.Carried[0].Carry.EquippedItems[slot-1], f.Carried[0].Carry.Equipped[slot-1] = boots, boots.Code
		if objects {
			cityShopGraph(t, f)
		}
		purse := f.Town.Gold()
		s.ShopDrag(ui.ShopControl{Kind: ui.ShopControlDoll, Index: slot - 1}, ui.ShopControl{Kind: ui.ShopControlTableCell})
		if table := f.Shop.Table(); len(table) != 1 || table[0].ShopItem.Price != s.shopItemValue(boots) || table[0].ShopItem.Price == 0 {
			t.Fatalf("the figure's item lies on the table as %+v, want the price %d", table, s.shopItemValue(boots))
		}
		click(s, ui.ShopControlButton, 2)
		if f.Town.Gold() <= purse || len(f.Shop.Table()) != 0 {
			t.Fatalf("the sale left the purse %d of %d and the table %+v", f.Town.Gold(), purse, f.Shop.Table())
		}

		fillTable(t, f, s)
		click(s, ui.ShopControlShelfPick, roomMagic)
		before := shopTradeSeen(s)
		s.shopBook = true
		click(s, ui.ShopControlShelfCell, 0)
		if seen := shopTradeSeen(s); len(seen.Table) != ShopTablePlaces || !reflect.DeepEqual(seen, before) || s.shopBook {
			t.Fatalf("a full table left %+v and the book open %v, was %+v", seen, s.shopBook, before)
		}
	}

	f := missionShopFront(t, 35)
	missionShopOpened(t, f)
	s := f.townUI
	before := shopTradeSeen(s).Pack
	s.ShopDrag(ui.ShopControl{Kind: ui.ShopControlPackCell, Index: s.packCell(1)}, ui.ShopControl{Kind: ui.ShopControlPackCell, Index: s.packCell(0)})
	after := shopTradeSeen(s).Pack
	if len(before) != 2 || len(after) != 2 || after[0] != before[1] || after[1] != before[0] {
		t.Fatalf("the drag left the shown pack %+v, was %+v", after, before)
	}
}
