package game

import (
	"strings"
	"testing"

	"againrom/pkg/ui"
)

// TestCityBuyThenSellSurvivesSAVAndNextSale buys one merchant unit, sells one
// unit of a different carried item, saves and cold loads, then sells the
// bought item at its current price.
func TestCityBuyThenSellSurvivesSAVAndNextSale(t *testing.T) {
	const carried, bought = 0x0e0d, 0x0e0e
	const carriedPrice, boughtPrice = 5, 12
	const startGold = 3000
	f := cityOneItemFront(t, false)
	if got := cityMemberStacks(trainingPartyMember(t, f, "hero"), f.Table); len(got) != 1 || got[0].Code != carried || got[0].Count != 5 || got[0].Price != carriedPrice {
		t.Fatalf("fixture pack %+v", got)
	}
	screen := f.TownScreen().(*townScreen)
	f.Shop.shelves[ShelfMagic] = []ShopItem{{Code: bought, Price: boughtPrice, Count: 2, Kind: 1, WeightPresent: true}}
	screen.shopShelf = ShelfMagic
	if a := screen.shopFromShelf(0, false); strings.Contains(a.Msg, "cannot") {
		t.Fatal(a)
	}
	if a := screen.shopBuy(); strings.Contains(a.Msg, "cannot") || !strings.Contains(a.Msg, "bought") {
		t.Fatal(a)
	}
	afterBuy := startGold - boughtPrice
	if f.Town.Gold() != afterBuy {
		t.Fatalf("purse after buy %d, want %d", f.Town.Gold(), afterBuy)
	}
	if got := cityMemberStacks(trainingPartyMember(t, f, "hero"), f.Table); len(got) != 2 ||
		got[0].Code != carried || got[0].Count != 5 || got[0].Price != carriedPrice ||
		got[1].Code != bought || got[1].Count != 1 || got[1].Price != boughtPrice {
		t.Fatalf("pack after buy %+v", got)
	}

	// Sell one unit of the carried item, which has its own price.
	cityTakeToTable(t, f, 1)
	s := f.TownScreen().(*townScreen)
	carriedSale := (carriedPrice + 1) / 2
	a := s.ShopClick(ui.ShopControl{Kind: ui.ShopControlButton, Index: 2})
	if strings.Contains(a.Msg, "cannot") || !strings.Contains(a.Msg, "he pays 3;") {
		t.Fatal(a)
	}
	afterSale := afterBuy + carriedSale
	if f.Town.Gold() != afterSale || len(f.Shop.table) != 0 {
		t.Fatalf("after sale purse %d table %+v, want %d and empty", f.Town.Gold(), f.Shop.table, afterSale)
	}
	if got := cityMemberStacks(trainingPartyMember(t, f, "hero"), f.Table); len(got) != 2 ||
		got[0].Code != carried || got[0].Count != 4 || got[0].Price != carriedPrice ||
		got[1].Code != bought || got[1].Count != 1 || got[1].Price != boughtPrice {
		t.Fatalf("pack after sale %+v", got)
	}

	cityNativeReload(t, f)
	if f.Town.Gold() != afterSale || len(f.Shop.table) != 0 {
		t.Fatalf("reloaded purse %d table %+v, want %d and empty", f.Town.Gold(), f.Shop.table, afterSale)
	}
	if got := cityMemberStacks(trainingPartyMember(t, f, "hero"), f.Table); len(got) != 2 ||
		got[0].Code != carried || got[0].Count != 4 || got[0].Price != carriedPrice ||
		got[1].Code != bought || got[1].Count != 1 || got[1].Price != boughtPrice {
		t.Fatalf("reloaded pack %+v", got)
	}
	if binding := f.originalCity.saleBinding("hero"); binding != nil && len(binding.sales) != 0 {
		t.Fatalf("reloaded sale history %+v", binding.sales)
	}

	// Sell the bought item after the cold load at its current price.
	s = f.TownScreen().(*townScreen)
	s.room, s.shopMember = roomShop, 0
	if a := s.ShopClick(ui.ShopControl{Kind: ui.ShopControlPackCell, Index: s.packCell(1)}); strings.Contains(a.Msg, "cannot") {
		t.Fatal(a)
	}
	boughtSale := (boughtPrice + 1) / 2
	a = s.ShopClick(ui.ShopControl{Kind: ui.ShopControlButton, Index: 2})
	if strings.Contains(a.Msg, "cannot") || !strings.Contains(a.Msg, "he pays 6;") {
		t.Fatal(a)
	}
	if f.Town.Gold() != afterSale+boughtSale || len(f.Shop.table) != 0 {
		t.Fatalf("next sale purse %d table %+v, want %d and empty", f.Town.Gold(), f.Shop.table, afterSale+boughtSale)
	}
	if got := cityMemberStacks(trainingPartyMember(t, f, "hero"), f.Table); len(got) != 1 ||
		got[0].Code != carried || got[0].Count != 4 || got[0].Price != carriedPrice {
		t.Fatalf("pack after next sale %+v", got)
	}
}

// TestCityBuyThenClearLeavesPackUnchangedAcrossSAV buys one merchant unit,
// stages one unit of a carried item, clears the table before SAVE, and checks
// that a cold load leaves the pack as it was before the staged trade.
func TestCityBuyThenClearLeavesPackUnchangedAcrossSAV(t *testing.T) {
	const carried, bought = 0x0e0d, 0x0e0e
	const carriedPrice, boughtPrice = 5, 12
	const startGold = 3000
	f := cityOneItemFront(t, false)
	if got := cityMemberStacks(trainingPartyMember(t, f, "hero"), f.Table); len(got) != 1 || got[0].Code != carried || got[0].Count != 5 || got[0].Price != carriedPrice {
		t.Fatalf("fixture pack %+v", got)
	}
	screen := f.TownScreen().(*townScreen)
	f.Shop.shelves[ShelfMagic] = []ShopItem{{Code: bought, Price: boughtPrice, Count: 2, Kind: 1, WeightPresent: true}}
	screen.shopShelf = ShelfMagic
	if a := screen.shopFromShelf(0, false); strings.Contains(a.Msg, "cannot") {
		t.Fatal(a)
	}
	if a := screen.shopBuy(); strings.Contains(a.Msg, "cannot") || !strings.Contains(a.Msg, "bought") {
		t.Fatal(a)
	}
	afterBuy := startGold - boughtPrice
	if f.Town.Gold() != afterBuy {
		t.Fatalf("purse after buy %d, want %d", f.Town.Gold(), afterBuy)
	}
	if got := cityMemberStacks(trainingPartyMember(t, f, "hero"), f.Table); len(got) != 2 ||
		got[0].Code != carried || got[0].Count != 5 || got[0].Price != carriedPrice ||
		got[1].Code != bought || got[1].Count != 1 || got[1].Price != boughtPrice {
		t.Fatalf("pack after buy %+v", got)
	}

	cityTakeToTable(t, f, 1)
	s := f.TownScreen().(*townScreen)
	if len(f.Shop.table) != 1 || !f.Shop.table[0].Mine || f.Shop.table[0].ShopItem.Count != 1 {
		t.Fatalf("staged table %+v", f.Shop.table)
	}
	if a := s.ShopClick(ui.ShopControl{Kind: ui.ShopControlButton, Index: 0}); a.Msg != "the table is cleared" {
		t.Fatal(a)
	}
	if f.Town.Gold() != afterBuy || len(f.Shop.table) != 0 {
		t.Fatalf("cleared purse %d table %+v, want %d and empty", f.Town.Gold(), f.Shop.table, afterBuy)
	}
	if got := cityMemberStacks(trainingPartyMember(t, f, "hero"), f.Table); len(got) != 2 ||
		got[0].Code != carried || got[0].Count != 5 || got[0].Price != carriedPrice ||
		got[1].Code != bought || got[1].Count != 1 || got[1].Price != boughtPrice {
		t.Fatalf("pack after clear %+v", got)
	}

	cityNativeReload(t, f)
	if f.Town.Gold() != afterBuy || len(f.Shop.table) != 0 {
		t.Fatalf("reloaded purse %d table %+v, want %d and empty", f.Town.Gold(), f.Shop.table, afterBuy)
	}
	if got := cityMemberStacks(trainingPartyMember(t, f, "hero"), f.Table); len(got) != 2 ||
		got[0].Code != carried || got[0].Count != 5 || got[0].Price != carriedPrice ||
		got[1].Code != bought || got[1].Count != 1 || got[1].Price != boughtPrice {
		t.Fatalf("reloaded pack %+v", got)
	}
	if binding := f.originalCity.saleBinding("hero"); binding != nil && len(binding.sales) != 0 {
		t.Fatalf("reloaded sale history %+v", binding.sales)
	}
}
