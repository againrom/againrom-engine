package game

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/secondshop"
	"againrom/pkg/ui"
)

// TestSecondShopDropStandsBeforeThePlaceUnderThePointer pins R2-ENGINE-6419:
// a thing dropped on the table joins an equal place, else stands before the
// place under the pointer, and past the end last; a double click appends.
func TestSecondShopDropStandsBeforeThePlaceUnderThePointer(t *testing.T) {
	c := secondShopSample()
	magic := (*c.heroBag())[0]
	book, _ := secondShopTestTables.Units(secondshop.Item{Table: secondshop.Book, Spell: 5, Count: 1, Price: 1000})
	*c.heroBag() = append(*c.heroBag(), book...)
	sc := &townScreen{shopController: shopController{sess: &CampaignSession{Town: &Town{second: c, gold: 300}}, in: &InstallResources{}}}
	sc.bindShop(sc.bankShopRow())
	sc.shop.shown = nil
	drop := func(kind ui.ShopControlKind, from, to int) {
		sc.ShopDrag(ui.ShopControl{Kind: kind, Index: from}, ui.ShopControl{Kind: ui.ShopControlTableCell, Index: to})
	}
	sc.ShopClick(ui.ShopControl{Kind: ui.ShopControlShelfPick, Index: 0})
	drop(ui.ShopControlShelfCell, 0, 3) // past the end of an empty table
	drop(ui.ShopControlPackCell, 1, 0)  // before the armour
	drop(ui.ShopControlPackCell, 1, 1)  // over the armour, joins the first
	table := c.shop.Table()
	if len(table) != 2 || !table[0].Mine || table[0].ShopItem.Code != data.ItemCode(magic.Code) || table[0].ShopItem.Count != 2 || table[1].Mine {
		t.Fatalf("table = %+v, want two own units before the merchant's armour", table)
	}
	drop(ui.ShopControlPackCell, 2, 1) // the book, before the armour
	if table = c.shop.Table(); len(table) != 3 || !table[1].Mine || table[1].ShopItem.Code != data.ItemCode(book[0].Code) || table[2].Mine {
		t.Fatalf("table = %+v, want the book between the two", table)
	}
}

// TestSecondShopPageTradesThroughTheOneController drives the second game's
// shop through the one page's controls: a rack, a shelf cell, the quantity
// convention, a buy, a pack cell, a sale and the undo button. The deal,
// gold and the hero's bag move by the second game's rules.
func TestSecondShopPageTradesThroughTheOneController(t *testing.T) {
	c := secondShopSample()
	sess := &CampaignSession{Town: &Town{second: c, gold: 300}}
	sc := &townScreen{shopController: shopController{sess: sess, in: &InstallResources{}}}
	sc.bindShop(sc.bankShopRow())
	sc.shop.shown = nil
	click := func(k ui.ShopControlKind, i int, shift bool) {
		sc.ShopClick(ui.ShopControl{Kind: k, Index: i, Shift: shift})
	}
	click(ui.ShopControlShelfPick, 0, false)
	click(ui.ShopControlShelfCell, 0, false)
	if got := c.shop.buying(); len(got) != 1 || got[0].Count != 1 || c.shop.shelves[0][0].Count != 2 {
		t.Fatalf("one unit: buying %v shelf %v", got, c.shop.shelves[0])
	}
	click(ui.ShopControlShelfCell, 0, true)
	if got := c.shop.buying(); len(got) != 1 || got[0].Count != 3 {
		t.Fatalf("whole lot: buying %v", got)
	}
	click(ui.ShopControlButton, 1, false)
	if sess.Town.gold != 300 || len(c.shop.buying()) != 1 || len(*c.heroBag()) != 4 {
		t.Fatalf("unaffordable buy: gold %d buying %v bag %d", sess.Town.gold, c.shop.buying(), len(*c.heroBag()))
	}
	click(ui.ShopControlButton, 0, false)
	if len(c.shop.Table()) != 0 || c.shop.shelves[0][0].Count != 3 {
		t.Fatalf("undo: table %v shelf %v", c.shop.Table(), c.shop.shelves[0])
	}
	click(ui.ShopControlShelfCell, 0, false)
	click(ui.ShopControlShelfCell, 0, false)
	click(ui.ShopControlButton, 1, false)
	if sess.Town.gold != 300-2*125 || len(c.shop.Table()) != 0 || len(*c.heroBag()) != 4+2 {
		t.Fatalf("buy: gold %d table %v bag %d", sess.Town.gold, c.shop.Table(), len(*c.heroBag()))
	}
	v := sc.ShopScreen()
	if v.Layout == nil || v.Layout.Character || v.Layout.Book || len(v.Pack[1].Text) == 0 || !v.Pack[0].Money {
		t.Fatalf("view: layout %v pack %+v", v.Layout, v.Pack[:2])
	}
	offer(sc, 1)
	if got := c.shop.selling(); len(got) != 1 || got[0].Count != 1 || got[0].Price != 83 {
		t.Fatalf("offer: selling %v", got)
	}
	gold := sess.Town.gold
	click(ui.ShopControlButton, 2, false)
	if sess.Town.gold != gold+42 || len(c.shop.Table()) != 0 || len(*c.heroBag()) != 5 {
		t.Fatalf("sale: gold %d (from %d) table %v bag %d", sess.Town.gold, gold, c.shop.Table(), len(*c.heroBag()))
	}
}
