package game

import (
	"testing"

	"againrom/pkg/secondshop"
	"againrom/pkg/ui"
)

// A bag book in the second game's shop carries a use key, so a double click
// reads it on the doll as it does a potion, instead of the single click
// moving it to the table; the read teaches the mage the spell.
func TestSecondShopBagBookIsUsedByDoubleClick(t *testing.T) {
	u, _ := secondshop.Tables{}.Instance(secondshop.Item{Table: secondshop.Book, Spell: 5, Price: 1000})
	s, _ := secondDollShop(t, u)
	s.sess.Carried[0].Mage = true
	if v := s.ShopScreen(); v.Pack[s.packCell(0)].UseItemKey == "" {
		t.Fatal("the bag book has no use key, so a double click only stages it on the table")
	}
	s.ShopDrag(secondDollPack(s, 0), ui.ShopControl{Kind: ui.ShopControlDoll})
	if s.sess.Carried[0].KnownSpells != 1<<5 {
		t.Fatalf("known %#x, want spell 5", s.sess.Carried[0].KnownSpells)
	}
}
