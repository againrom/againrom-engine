package game

import (
	"slices"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A drag inside the second game's shop pack takes the stack out and inserts
// it where it is dropped, one unit of a larger stack staying (R2-ENGINE-2338): over the bag for the hero, and for
// a companion over the units the shop shows, beside one it does not show. No
// unit is lost and the town's item graph follows the pack.
func TestSecondShopPackDragMovesTheShownStacks(t *testing.T) {
	units := []sim.ItemInstance{secondStackStaff, secondStackStaff, secondStackAxe, secondStackRing, secondStackRing}
	s, c := secondDollShop(t, units...)
	table := s.in.Table
	// A code of no part is no item of the shop's tables.
	hidden := sim.ItemInstance{Code: 0x0002, Kind: 1, Price: 30, Effects: []sim.ItemEffect{{Kind: 41, Operand: 5 | 2<<16}, {Kind: 7}}}
	pack := []sim.ItemInstance{hidden}
	for _, u := range units {
		pack = append(pack, secondshop.MissionUnit(u, secondMissionItem(table)))
	}
	companion, ok := memberWithPack(s.sess.Carried[1], pack, table, true)
	if !ok {
		t.Fatal("the fixture's companion takes no pack")
	}
	s.sess.Carried[1] = companion
	p, err := newCityObjectProjection(nil, s.sess.Carried, table)
	if err != nil {
		t.Fatal(err)
	}
	s.sess.Town.cityObjects = p.graph

	staff, axe, ring := [2]uint32{0x0102, 2}, [2]uint32{0x0101, 1}, [2]uint32{0x0e50, 2}
	drag := func(source, target int, whole bool) {
		t.Helper()
		if a := s.ShopDrag(ui.ShopControl{Kind: ui.ShopControlPackCell, Index: s.packCell(source), Shift: whole},
			ui.ShopControl{Kind: ui.ShopControlPackCell, Index: s.packCell(target)}); a.Msg != "" {
			t.Fatalf("drag %d to %d answered %q", source, target, a.Msg)
		}
	}
	moves := func(who string) {
		t.Helper()
		for _, m := range []struct {
			source, target int
			whole          bool
			want           [][2]uint32
		}{
			{0, 2, false, [][2]uint32{staff, axe, ring}},
			{0, 2, true, [][2]uint32{axe, ring, staff}},
			{2, 0, true, [][2]uint32{staff, axe, ring}},
			{1, 2, false, [][2]uint32{staff, ring, axe}},
		} {
			drag(m.source, m.target, m.whole)
			if got := secondStackCounts(s); !slices.Equal(got, m.want) {
				t.Fatalf("%s: drag %d to %d shows %v, want %v", who, m.source, m.target, got, m.want)
			}
		}
	}
	moves("the hero")
	if len(*c.heroBag()) != len(units) {
		t.Fatalf("the bag holds %d units", len(*c.heroBag()))
	}
	s.click(ui.ShopControlPickerNext, 0)
	if s.shopMemberIndex() != 1 {
		t.Fatalf("the picker shows member %d", s.shopMemberIndex())
	}
	moves("the companion")
	held := mapload.MemberCarriedItems(s.sess.Carried[1], table)
	if len(held) != len(pack) || held[0].Code != hidden.Code || len(held[0].Effects) != 2 {
		t.Fatalf("the companion's pack holds %v", bagLabels(held))
	}
	root, err := cityMutationParty(s.sess.Town.cityObjects, s.sess.Carried[1].ID)
	if err != nil || len(root.Pack) != len(cityMemberStacks(s.sess.Carried[1], table)) || slices.Contains(root.Pack, 0) {
		t.Errorf("the town's item graph holds %v, %v for the moved pack", root, err)
	}
}
