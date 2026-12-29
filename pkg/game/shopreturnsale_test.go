package game

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// A sale skips a price of 0 alone, which stays on the table for the undo, and
// takes a negative price at trunc(q x P / 2 + 1/2), in both games (SHOP-161,
// R2-ENGINE-2339), below an empty purse too.
func TestSaleSkipsPriceZeroAndTakesANegativePrice(t *testing.T) {
	for name, policy := range map[string]*shopProfile{"first": &chapterShopProfile, "second": &bankShopProfile} {
		free := ShopItem{Code: 0x0e4d, Kind: 3, Price: 0, Count: 1}
		sword := ShopItem{Code: 0x0101, Kind: 2, Price: 50, Count: 1}
		cursed := ShopItem{Code: 0x0301, Kind: 1, Price: -9, Count: 2, Effects: []sim.ItemEffect{{Kind: 5, Operand: 1}}}

		s := NewShop(1000)
		s.policy = policy
		s.PutOnTable(free)
		if paid, ok := s.Sell(); ok || paid != 0 || len(s.Table()) != 1 {
			t.Errorf("%s: a table of price 0 alone sold for %d, %v, %d places left", name, paid, ok, len(s.Table()))
		}
		s.PutOnTable(sword)
		s.PutOnTable(cursed)
		if paid, ok := s.Sell(); !ok || paid != 25-8 || len(s.Table()) != 1 || s.Table()[0].ShopItem.Code != free.Code {
			t.Errorf("%s: sold for %d, %v, table %+v; want 17 and the price 0 item left", name, paid, ok, s.Table())
		}
		if back := s.ClearTable(); len(back) != 1 || back[0].Code != free.Code {
			t.Errorf("%s: the undo returned %+v, want the price 0 item", name, back)
		}

		s = NewShop(1000)
		s.policy = policy
		s.PutOnTable(cursed)
		// The purse can go below zero or above the limit for one
		// sale payout (DIV-7386).
		gold := 7
		if !s.sellBag(&gold) || gold != -1 {
			t.Errorf("%s: a purse of 7 became %d, want -1", name, gold)
		}
		gold = 2147483000
		sWrap := NewShop(1000)
		sWrap.policy = policy
		sWrap.PutOnTable(ShopItem{Code: 0x0101, Kind: 2, Price: 2000, Count: 1})
		if !sWrap.sellBag(&gold) || gold != 2147484000 {
			t.Errorf("%s: full purse = %d, want 2147484000", name, gold)
		}
		sMul := NewShop(1000)
		sMul.policy = policy
		sMul.PutOnTable(ShopItem{Code: 0x0101, Kind: 2, Price: 1500000000, Count: 2})
		if paid, ok := sMul.Sell(); !ok || paid != 1500000000 {
			t.Errorf("%s: the credit of a dear pair = %d, %v; want 1500000000, true", name, paid, ok)
		}
		sMul.PutOnTable(ShopItem{Code: 0x0101, Kind: 2, Price: 2147483647, Count: 5})
		if paid, ok := sMul.Sell(); !ok || paid != 2147483647 {
			t.Errorf("%s: the credit of a pile of the dearest = %d, %v; want 2147483647, true", name, paid, ok)
		}
	}
}

// A merchant's item of a negative price is bought, and worn off the shelf and
// off the table, with the town's item graph as without it, beside an ordinary
// item in one basket (SHOP-BUY-009). An item of no units is refused.
func TestMerchantItemOfANegativePriceSellsWithAndWithoutTheGraph(t *testing.T) {
	for _, graph := range []bool{false, true} {
		room := func() (*FrontEnd, *townScreen) {
			f, screen := shopRoom(t, nil)
			f.Carried[0].ID = "hero"
			f.Shop = NewShop(1000)
			f.Shop.shelves[ShelfWeapons] = []ShopItem{{Code: 0x0101, Kind: 2, Price: -9, Count: 2}, {Code: 0x0102, Kind: 2, Price: 50, Count: 1}}
			if graph {
				cityShopSetTestPack(t, f, 0, sim.StackItem(sim.ItemInstance{Code: 0x0301, Kind: 1, Price: 5}, 1))
				cityShopGraph(t, f)
			}
			screen.shopShelf, screen.shopChosen = ShelfWeapons, 0
			for k, rack := range screen.rack() {
				if rack.stocked && rack.shelf == ShelfWeapons {
					screen.shopChosen = k
				}
			}
			return f, screen
		}
		f, screen := room()
		gold, held := f.Town.Gold(), len(screen.shopPackStacks())
		screen.shopFromShelf(0, true)
		screen.shopFromShelf(1, true)
		if len(f.Shop.Table()) != 2 || f.Shop.BuyTotal() != 32 {
			t.Fatalf("graph=%v: table %+v", graph, f.Shop.Table())
		}
		if a := screen.shopBuy(); len(f.Shop.Table()) != 0 || f.Town.Gold() != gold-32 || len(screen.shopPackStacks()) != held+2 {
			t.Errorf("graph=%v: the buy answered %q, left %d places, gold %d", graph, a.Msg, len(f.Shop.Table()), f.Town.Gold())
		}
		for _, table := range []bool{false, true} {
			f, screen := room()
			if table {
				screen.shopFromShelf(0, false)
				screen.shopEquipFromTable(0)
			} else {
				screen.shopEquipFromShelf(0)
			}
			if worn := *screen.shopWornSlots(0); f.Town.Gold() != gold+9 || worn[0] != 0x0101 {
				t.Errorf("graph=%v table=%v: gold %d worn %#x, want %d and the item", graph, table, f.Town.Gold(), worn[0], gold+9)
			}
		}
	}
	r := NewShop(1000).rules()
	for _, count := range []int32{0, -1} {
		if r.sells(ShopItem{Code: 0x0101, Price: 5, Count: count}, int64(max(count, 1)), 100) || r.sells(ShopItem{Code: 0x0101, Price: 5, Count: count}, int64(count), 100) {
			t.Errorf("an item of %d units is sold", count)
		}
	}
}

// The first game's table refuses the Quest Documents, which stay in the pack
// beside an item it sells, with the town's item graph as without it. The
// second game's sale has no such item.
func TestQuestDocumentsStayOutOfTheSale(t *testing.T) {
	for _, graph := range []bool{false, true} {
		f, screen := shopRoom(t, nil)
		f.Carried[0].ID = "hero"
		f.Shop = NewShop(1000)
		doc := sim.ItemInstance{Code: uint16(data.QuestDocumentCode), Price: -1}
		cityShopSetTestPack(t, f, 0, sim.StackItem(doc, 1), sim.StackItem(sim.ItemInstance{Code: 0x0101, Kind: 2, Price: 50}, 1))
		if graph {
			cityShopGraph(t, f)
		}
		gold := f.Town.Gold()
		screen.shopFromPack(0, true)
		if table := f.Shop.Table(); len(table) != 0 {
			t.Errorf("graph=%v: the unpriced document reached the table: %+v", graph, table)
		}
		screen.shopSell()
		if len(f.Shop.Table()) != 0 || f.Town.Gold() != gold {
			t.Errorf("graph=%v: a sale of the documents alone left %+v, gold %d", graph, f.Shop.Table(), f.Town.Gold())
		}
		screen.shopFromPack(1, true)
		screen.shopSell()
		left := f.Shop.Table()
		if len(left) != 0 || f.Town.Gold() != gold+25 {
			t.Errorf("graph=%v: the sale left %+v, gold %d, want the priced item sold for %d", graph, left, f.Town.Gold(), gold+25)
		}
		screen.shopClear()
		if pack := screen.shopPackStacks(); len(pack) != 1 || pack[0].Code != doc.Code || pack[0].Price != -1 {
			t.Errorf("graph=%v: the pack holds %+v, want the documents", graph, pack)
		}
	}
	s := NewShop(1000)
	s.policy = &bankShopProfile
	s.PutOnTable(ShopItem{Code: data.QuestDocumentCode, Price: -9, Count: 1})
	if s.SellPayout() != -4 {
		t.Errorf("second game: the payout is %d, want -4", s.SellPayout())
	}
}

// The undo and the drag back file a merchant's item by its type in the first
// game (SHOP-162, SHOP-164) and on the shelf it came off in the second
// (R2-ENGINE-2340).
func TestUndoneMerchantItemsShelf(t *testing.T) {
	item := ShopItem{Code: 0x0101, Kind: 2, Price: 50, Count: 1, Effects: []sim.ItemEffect{{Kind: 41, Operand: 1 | 2<<16}}}
	from := ShelfWeapons
	for name, want := range map[string]struct {
		policy *shopProfile
		shelf  ShopShelf
	}{"first": {&chapterShopProfile, ShelfMagic}, "second": {&bankShopProfile, ShelfWeapons}} {
		s := NewShop(1000)
		s.policy = want.policy
		if got := s.rules().home(ShopPlace{ShopItem: item, From: from}); got != want.shelf {
			t.Errorf("%s: home shelf %d, want %d", name, got, want.shelf)
		}
	}
	for _, graph := range []bool{false, true} {
		for _, undo := range []bool{false, true} {
			f, screen := shopRoom(t, nil)
			f.Carried[0].ID = "hero"
			f.Shop = NewShop(1000)
			f.Shop.shelves[from] = []ShopItem{item}
			if graph {
				cityShopSetTestPack(t, f, 0, sim.StackItem(sim.ItemInstance{Code: 0x0102, Kind: 2, Price: 5}, 1))
				cityShopGraph(t, f)
			}
			screen.shopShelf = from
			screen.shopFromShelf(0, true)
			if len(f.Shop.Table()) != 1 {
				t.Fatal("the item did not reach the table")
			}
			if undo {
				screen.shopClear()
			} else {
				screen.shopOffTable(0, true)
			}
			if len(f.Shop.Shelf(from)) != 1 || shelfUnits(f.Shop, from) != 0 || len(f.Shop.Shelf(ShelfMagic)) != 1 {
				t.Errorf("graph=%v undo=%v: shelves %v and magic %v, want the magic shelf", graph, undo, f.Shop.Shelf(from), f.Shop.Shelf(ShelfMagic))
			}
		}
	}
}

func TestMerchantPlaceKeepsCountsByShelf(t *testing.T) {
	first := NewShop(1000)
	r := first.rules()
	r.join = func(a, b ShopItem) bool { return a.Code == b.Code }
	for _, shelf := range []ShopShelf{ShelfWeapons, ShelfArmour, ShelfWeapons} {
		first.addPlace(r, ShopPlace{ShopItem: magicUnit(69, 1, 10), From: shelf})
	}
	if len(first.table) != 2 || first.table[0].ShopItem.Count != 2 || first.table[1].From != ShelfArmour {
		t.Fatalf("first game shelf places %+v", first.table)
	}
	for _, finish := range []string{"undo", "exit", "buy", "return", "fallback", "split"} {
		t.Run(finish, func(t *testing.T) {
			c := secondShopSample()
			*c.heroBag() = nil
			c.shop.shelves[0] = []ShopItem{magicUnit(69, 2, 10)}
			c.shop.shelves[1] = []ShopItem{magicUnit(69, 3, 10)}
			s := secondShopPage(c, 49)
			for _, shelf := range []ShopShelf{0, 1, 0} {
				s.shopShelf = shelf
				s.shopFromShelf(0, shelf == 1)
			}
			check := func(total, a, b, pack, gold int) {
				t.Helper()
				table := c.shop.Table()
				if total == 0 && len(table) != 0 || total != 0 && (len(table) != 1 || int(table[0].ShopItem.Count) != total) ||
					shelfUnits(&c.shop, 0) != a || shelfUnits(&c.shop, 1) != b || len(*c.heroBag()) != pack || s.sess.Town.Gold() != gold {
					t.Fatalf("table %+v, shelves %d and %d, pack %d, gold %d", table, shelfUnits(&c.shop, 0), shelfUnits(&c.shop, 1), len(*c.heroBag()), s.sess.Town.Gold())
				}
			}
			check(5, 0, 0, 0, 49)
			s.shopBuy()
			check(5, 0, 0, 0, 49)
			switch finish {
			case "buy":
				s.shopOffTable(0, false)
				check(4, 1, 0, 0, 49)
				s.shopBuy()
				check(0, 1, 0, 4, 9)
				return
			case "undo":
				s.shopClear()
			case "exit":
				s.leaveSecondShop()
			case "return":
				s.shopOffTable(0, true)
			case "fallback":
				c.shop.undo(c.heroBag())
			case "split":
				s.shopOffTable(0, false)
				s.shopOffTable(0, false)
				check(3, 2, 0, 0, 49)
				if c.shop.table[0].From != 1 {
					t.Fatalf("remaining shelf %d, want 1", c.shop.table[0].From)
				}
				s.shopClear()
			}
			check(0, 2, 3, 0, 49)
		})
	}
}
