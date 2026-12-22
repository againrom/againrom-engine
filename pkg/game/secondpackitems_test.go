package game

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The second game's mission strip lets no drag lift a Crown or the
// Documents, nor a Treasure in a network game. Quest Documents open the
// documents panel and stay in the pack; the first game's code does not
// (R2-ENGINE-5377, R2-ENGINE-5670).
func TestSecondQuestItemsStayInTheStripAndDocumentsOpenThePanel(t *testing.T) {
	f, app, screen, _ := secondBagFront(t, []sim.ItemInstance{secondBagWeapon, {Code: 0x0e4d, Price: -1}})
	rows := make(dbCollection, 0x5d)
	rows[0x4d].name, rows[0x4f].name, rows[0x53].name, rows[0x5c].name = "Quest Documents", "Quest Crown1", "Quest Treasure", "Quest RuneA"
	f.Table.MagicItems = rows
	for _, tc := range []struct {
		code           data.ItemCode
		alone, network bool
	}{{0x0e4d, true, true}, {0x0e4f, true, true}, {0x0e53, false, true}, {0x0e5c, false, false}, {0x0ecd, false, false}, {data.ItemCode(secondBagWeapon.Code), false, false}} {
		if a, n := secondPackFixed(f.Table, tc.code, false), secondPackFixed(f.Table, tc.code, true); a != tc.alone || n != tc.network {
			t.Errorf("%#04x fixed %v alone and %v in a network game, want %v and %v", tc.code, a, n, tc.alone, tc.network)
		}
	}
	secondBagEnter(t, f, app, screen)
	mw := f.live
	stacks, _ := mw.world.CarriedStacks(mw.mission.ids[0])
	documents := -1
	for i, st := range stacks {
		if st.Code == 0x0e4d {
			documents = i
		}
		if mw.invSubject.PackFixed[i] != (st.Code == 0x0e4d) {
			t.Errorf("pack element %#04x fixed: %v", st.Code, mw.invSubject.PackFixed[i])
		}
	}
	if documents < 0 {
		t.Fatalf("the mission pack %v holds no documents", stacks)
	}
	mw.enqueueEquip(documents)
	if !mw.view.CoverRaised(ui.CoverDocuments) || len(mw.pending) != 0 {
		t.Fatalf("documents panel raised %v, commands %+v", mw.view.CoverRaised(ui.CoverDocuments), mw.pending)
	}
	if secondOpensDocuments(0x0e5c) || secondOpensDocuments(data.QuestDocumentCode) {
		t.Fatal("another code opens the second game's documents")
	}
}

// A double click on a bag potion in the second game's shop uses it up
// (R2-ENGINE-5672, DIV-1691); a scroll stays in the bag.
func TestSecondShopBagPotionIsUsedUp(t *testing.T) {
	potion, _ := secondshop.Tables{}.Instance(secondshop.Item{Table: secondshop.Magic, Row: 1, Price: 20})
	scroll, _ := secondshop.Tables{}.Instance(secondshop.Item{Table: secondshop.Magic, Row: 2, Price: 20})
	s, c := secondDollShop(t, potion, scroll)
	s.in.Table.MagicItems = dbCollection{{}, {name: "Potion of Healing", params: []int32{20}, strings: []string{"health=30"}}, {name: "Scroll of Fire Arrow", params: []int32{20}, strings: []string{"castspell=Fire Arrow:10"}}}
	gold := s.sess.Town.gold
	s.ShopClick(secondDollPack(s, 1))
	s.ShopClick(secondDollPack(s, 0))
	if bag := *c.heroBag(); len(bag) != 1 || bag[0].Code != scroll.Code || s.sess.Town.gold != gold {
		t.Fatalf("bag %+v, gold %d of %d", bag, s.sess.Town.gold, gold)
	}
}
