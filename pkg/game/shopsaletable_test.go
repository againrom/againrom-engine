package game

import (
	"testing"

	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// A session player's carried axe put on the sale table and dragged from there
// onto the doll is worn and leaves the table. The unit it displaces stays one
// unit through the wear and the sale, and the sale moves no gold.
func TestSessionShopSaleTableItemWornKeepsEveryUnit(t *testing.T) {
	const axe = 0x0101
	f, app, _, hero, _ := returnSession(t, visitCases()[1])
	f.Table.Weapons = secondDollTable().Weapons
	if f.townUI == nil {
		f.townUI = f.TownScreen().(*townScreen)
		app.SetTown(f.townUI)
	}
	w := f.live.world
	if !w.CheatAddItem(hero, sim.ItemStack{ItemInstance: sim.ItemInstance{Code: axe, Kind: 2, Price: 40}, Count: 1}) {
		t.Fatal("the hero refused the axe")
	}
	f.live.useStructure(uint32(hero), uint32(w.Structures()[0].ID))
	for range 4000 {
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
		if returnHeroEntity(t, f, hero).OffMap {
			break
		}
	}
	s := f.townUI
	if d, ok := s.composedTown(); ok {
		s.composed.art[d.Town+"/shop"] = &townRoomArt{scene: &town.Art{}}
	}
	units := func() uint32 {
		stacks, _ := w.CarriedStacks(hero)
		n := uint32(0)
		for _, st := range stacks {
			n += st.Count
		}
		if worn, _ := w.Equipped(hero); worn[0] != 0 {
			n++
		}
		return n
	}
	total, gold := units(), s.sess.Town.Gold()
	pack := secondShopPagePoint(t, app, "pack", secondDollReleasePack(t, app, s, axe).Index)
	secondShopDrag(t, app, pack, secondShopPagePoint(t, app, "table", 0))
	if len(s.deal().Table()) != 1 {
		t.Fatalf("staged: table %v", s.deal().Table())
	}
	secondShopDrag(t, app, secondShopPagePoint(t, app, "table", 0), secondShopPagePoint(t, app, "doll_box", 0))
	if worn, _ := w.Equipped(hero); len(s.deal().Table()) != 0 || worn[0] != axe || units() != total {
		t.Fatalf("after the wear: table %v, worn %04x, units %d want %d", s.deal().Table(), worn[0], units(), total)
	}
	stacks, _ := w.CarriedStacks(hero)
	for _, st := range stacks {
		if _, shown := s.visit.rule.viewOf(s.in.Table, st.Instance()); !shown {
			t.Fatalf("the taken-off unit %04x is hidden from the page", st.Code)
		}
	}
	if len(s.shopPackItems()) != len(stacks) {
		t.Fatalf("page pack %x, world stacks %d", s.shopPackItems(), len(stacks))
	}
	s.ShopClick(ui.ShopControl{Kind: ui.ShopControlButton, Index: 2})
	if units() != total || s.sess.Town.Gold() != gold || len(s.deal().Table()) != 0 {
		t.Fatalf("after the sale: units %d want %d, gold %d want %d, table %v", units(), total, s.sess.Town.Gold(), gold, s.deal().Table())
	}
}
