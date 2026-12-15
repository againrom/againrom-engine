package game

import (
	"testing"

	"againrom/pkg/formats/a2c"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// A hero who joined a session with a shield on the doll carries its saved
// object. Dropped on the table and worn again, the shield leaves the table;
// dropped again, moved into the pack and out of the Shop, it is one shield,
// as the hero joined with.
func TestSessionShopJoinedItemRoundTripsThroughTheTable(t *testing.T) {
	c := visitCases()[1]
	worn := make([]a2c.Item, a2c.WornRecords)
	worn[1] = a2c.Item{Word: eqShieldCode, Count: 1}
	c.record = func(t *testing.T) []byte { return installFile(t, sessionCases()[1], worn, nil) }
	v := visitEnter(t, c)
	s, w := v.f.townUI, v.f.live.world
	if d, ok := s.composedTown(); ok {
		s.composed.art[d.Town+"/shop"] = &townRoomArt{scene: &town.Art{}}
	}
	shields := func() (n int) {
		held, _ := w.EquippedItems(v.hero)
		pack, _ := w.CarriedItems(v.hero)
		for _, it := range append(held[:], pack...) {
			if it.Code == eqShieldCode {
				n++
			}
		}
		return n
	}
	doll := ui.ShopControl{Kind: ui.ShopControlDoll, Index: 1}
	cell := ui.ShopControl{Kind: ui.ShopControlTableCell}
	drag := func(from, to ui.ShopControl) {
		s.row.settle(func() ui.TownAction { return s.shopDrag(from, to) })
	}
	if shields() != 1 || s.shopWornSnapshot()[1].ObjectID == 0 {
		t.Fatalf("the hero joined with %d shields, the doll's has object %d", shields(), s.shopWornSnapshot()[1].ObjectID)
	}
	drag(doll, cell)
	drag(cell, doll)
	if table := s.deal().Table(); len(table) != 0 || s.shopWornSnapshot()[1].Code != eqShieldCode {
		t.Fatalf("worn from the table: %d places left, doll %+v", len(table), s.shopWornSnapshot()[1])
	}
	drag(doll, cell)
	drag(cell, ui.ShopControl{Kind: ui.ShopControlPackCell, Index: s.packCell(0)})
	if table := s.deal().Table(); len(table) != 0 {
		t.Fatalf("%d places left on the table", len(table))
	}
	v.leave(t)
	if n := shields(); n != 1 {
		t.Fatalf("after the Shop the hero holds %d shields, want 1", n)
	}
}
