package game

import (
	"testing"

	"againrom/pkg/secondshop"
)

// A double click on a bag book in the second game's shop reads it straight
// from the bag; the read teaches the mage the spell.
func TestSecondShopBagBookIsUsedByDoubleClick(t *testing.T) {
	u, _ := secondshop.Tables{}.Instance(secondshop.Item{Table: secondshop.Book, Spell: 5, Price: 1000})
	s, _ := secondDollShop(t, u)
	s.sess.Carried[0].Mage = true
	s.ShopClick(secondDollPack(s, 0))
	if s.sess.Carried[0].KnownSpells != 1<<5 {
		t.Fatalf("known %#x, want spell 5", s.sess.Carried[0].KnownSpells)
	}
}
