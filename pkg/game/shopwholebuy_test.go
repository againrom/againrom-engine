package game

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/ui"
)

func TestShopPurchaseWithNegativePricesKeepsTheWholeDeal(t *testing.T) {
	f, s := shopRoom(t, nil)
	f.Town.gold = 25
	f.Shop.shelves[ShelfWeapons] = []ShopItem{
		{Code: 0x0101, Price: 10, Count: 1},
		{Code: 0x0102, Price: 40, Count: 1},
		{Code: 0x0103, Price: -30, Count: 1},
	}
	for i := range 3 {
		if !f.Shop.TakeFromShelf(ShelfWeapons, i, 1) {
			t.Fatal("could not stage the purchase")
		}
	}
	before := f.Shop.Table()
	if f.Shop.BuyTotal() != 20 {
		t.Fatal("expected a total within the purse")
	}
	click(s, ui.ShopControlButton, 1)
	if !s.refusedDeal || f.Town.Gold() != 25 || len(s.shopPackStacks()) != 0 || !reflect.DeepEqual(f.Shop.Table(), before) {
		t.Fatalf("bought part of the basket: gold %d, table %+v", f.Town.Gold(), f.Shop.Table())
	}

	f, s = shopRoom(t, nil)
	f.Town.gold = math.MaxInt32 - 1
	f.Shop.shelves[ShelfWeapons] = []ShopItem{{Code: 0x0101, Kind: 2, Price: -1500000000, Count: 2}}
	if !f.Shop.TakeFromShelf(ShelfWeapons, 0, 2) {
		t.Fatal("could not stage the credit")
	}
	if got := s.ShopScreen().Total; got != math.MaxInt32-1+3000000000 {
		t.Fatalf("projected purse = %d", got)
	}
	click(s, ui.ShopControlButton, 1)
	if f.Town.Gold() != math.MaxInt32-1+3000000000 || len(f.Shop.Table()) != 0 {
		t.Fatalf("purse = %d, table %+v", f.Town.Gold(), f.Shop.Table())
	}
}

func TestShopBuyRefusesWholeBasket(t *testing.T) {
	for _, row := range []struct {
		name string
		shop *Shop
		next int // the second lot's cell: the bank keeps an emptied one (R2-ENGINE-5740)
	}{
		{"chapter", NewShop(1000), 1}, {"bank", func() *Shop { s := newSecondShop(); s.filled = 1; return &s }(), 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := row.shop
			s.shelves[0] = []ShopItem{magicUnit(70, 1, 20), magicUnit(71, 1, 40)}
			if !s.TakeFromShelf(0, 0, 1) {
				t.Fatal("first place")
			}
			if !s.TakeFromShelf(0, row.next, 1) {
				t.Fatal("second place")
			}
			before := cloneShopMutation(s)
			items, spent, ok := s.Buy(30)
			if ok || spent != 0 || len(items) != 0 || !reflect.DeepEqual(before, cloneShopMutation(s)) {
				t.Fatalf("short purse changed the basket: items %v spent %d accepted %v", items, spent, ok)
			}
		})
	}
	c := secondShopSample()
	c.shop.shelves[0] = []ShopItem{magicUnit(70, 1, 20), magicUnit(71, 1, 40)}
	s := secondShopPage(c, 30)
	s.shopShelf = 0
	s.shopFromShelf(0, false)
	s.shopFromShelf(1, false)
	if c.shop.BuyTotal() != 60 {
		t.Fatal("fixture did not stage the two lots", c.shop.Table())
	}
	before, bag := cloneShopMutation(&c.shop), slices.Clone(*c.heroBag())
	s.ShopClick(ui.ShopControl{Kind: ui.ShopControlButton, Index: 1})
	if s.sess.Town.gold != 30 || !reflect.DeepEqual(before, cloneShopMutation(&c.shop)) || !reflect.DeepEqual(bag, *c.heroBag()) {
		t.Fatal("live refusal changed gold, shelves, bag or pending places")
	}
}
