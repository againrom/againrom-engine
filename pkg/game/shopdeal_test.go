package game

import (
	"testing"

	"againrom/pkg/secondshop"
	"againrom/pkg/ui"
)

func TestMapShopPressKeepsItsOwnShelfPlace(t *testing.T) {
	shop := newSecondShop()
	shop.placed = true
	page := shopController{row: shopBinding{
		dealOf: func(*CampaignSession) *Shop { return &shop },
		racks:  func() [4]shopRack { return [4]shopRack{{stocked: true}} },
		goods:  unitDealGoods,
	}}
	item := magicUnit(70, 1, 40)
	shop.shelves[0] = []ShopItem{item, item}
	press := ui.ShopControl{Kind: ui.ShopControlShelfCell}
	held := page.ShopThing(press)
	if held == nil || !bankShopJoin(item, item) {
		t.Fatal("expected two stackable lots on the shelf")
	}
	shop.shelves[0][0].Count = 0
	if now, ok := page.ShopThingAt(press, held); ok {
		t.Errorf("a press on the sold-out place moved to %v", now)
	}
	shop.shelves[0][0].Count = 1
	for i := range 2 {
		taken, at, err := page.takeShelf(0, i, true)
		if err != nil {
			t.Fatal(err)
		}
		if err := page.putTable(ShopPlace{ShopItem: taken, fromAt: at + 1}); err != nil {
			t.Fatal(err)
		}
	}
	if got := shop.Table(); len(got) != 1 || got[0].ShopItem.Count != 2 {
		t.Fatalf("visible places %+v, want one stack of two", got)
	}
	table := shop.worldTable()
	if len(table) != 2 || table[0].At == table[1].At || table[0].Units.Count != 1 || table[1].Units.Count != 1 {
		t.Fatalf("the table lost the two shelf places: %+v", table)
	}
}

// TestShopDealOneCoreBothGames drives both games' shops through the one
// deal core: the same calls, with each game's rules as its data, give each
// game's buying and selling.
func TestShopDealOneCoreBothGames(t *testing.T) {
	first := NewShop(1000)
	for i := range ShopTablePlaces + 1 {
		first.shelves[ShelfWeapons] = append(first.shelves[ShelfWeapons], ShopItem{Code: 0x0101, Price: int32(10 + i), Count: 1})
	}
	for i := range ShopTablePlaces {
		if !first.TakeFromShelf(ShelfWeapons, i, 1) {
			t.Fatal("first game: a place under the bound refused")
		}
	}
	if first.TakeFromShelf(ShelfWeapons, ShopTablePlaces, 1) {
		t.Fatal("first game: a sixth place opened (places 5)")
	}
	if _, _, ok := first.Buy(first.BuyTotal() - 1); ok {
		t.Fatal("first game: a purse short of the whole basket bought (whole-basket guard)")
	}

	second := &Shop{policy: &bankShopProfile, records: shopRecordRows(secondshop.NewGameRecords), filled: 1}
	second.shelves[0] = secondShopItems(secondshop.Tables{}, []secondshop.Item{
		{Table: secondshop.Magic, Row: 70, Count: 1, Price: 40},
		{Table: secondshop.Magic, Row: 71, Count: 1, Price: 30},
		{Table: secondshop.Magic, Row: 72, Count: 1, Price: 20},
	})
	r := second.rules()
	for i := range 3 {
		if !second.takeFromShelf(r, 0, i, 1) {
			t.Fatalf("second game: take %d refused", i)
		}
		if second.takeFromShelf(r, 0, i, 1) {
			t.Fatalf("second game: emptied cell %d gave again", i)
		}
		if shown := second.shelf(r, 0); len(shown) != 3 || shown[i].Count != 0 {
			t.Fatalf("second game: shown %v, want cell %d empty in its place", shown, i)
		}
	}
	code := second.shelves[0][1].Code
	second.returnToShelf(0, second.table[1].ShopItem)
	if got := second.shelves[0]; len(got) != 3 || got[1].Code != code || got[1].Count != 1 || got[0].Count != 0 {
		t.Fatalf("second game: put back gave %v, want the item in its own cell", got)
	}
	second.table = append(second.table[:1], second.table[2:]...)
	if !second.takeFromShelf(r, 0, 1, 1) {
		t.Fatal("second game: the refilled cell gave nothing")
	}
	if len(second.shelves[0]) != 3 || second.shelves[0][0].Count != 0 {
		t.Fatalf("second game: emptied entries %v, want placeholders kept", second.shelves[0])
	}
	bought, spent, ok := second.shopDeal.buy(r, 75)
	if ok || len(bought) != 0 || spent != 0 || len(second.buying()) != 3 || len(second.shelves[0]) != 3 {
		t.Fatalf("second game: buy at 75 bought %v spent %d left %v, want the whole basket refused", bought, spent, second.buying())
	}
	second.table = nil
	if !second.putOnTable(r, magicUnit(74, 2, 0)) {
		t.Fatal("second game: offer refused")
	}
	paid, ok := second.shopDeal.sell(r)
	if ok || paid != 0 || len(second.table) != 1 {
		t.Fatalf("second game: unpriced sale paid %d table %v, want it left on the table", paid, second.table)
	}
	second.clearTable(r)
	second.dropEmptied(r)
	if len(second.shelves[0]) != 0 {
		t.Fatalf("second game: leave kept %v, want the emptied entries dropped", second.shelves[0])
	}
}

// magicUnit is n units of the second game's magic item row at price.
func magicUnit(row, n int, price int64) ShopItem {
	i, _ := secondShopItem(secondshop.Tables{}, secondshop.Item{Table: secondshop.Magic, Row: row, Count: int32(n), Price: int32(price)})
	return i
}
