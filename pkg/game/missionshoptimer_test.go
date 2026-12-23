package game

import (
	"testing"

	"againrom/pkg/sim"
)

// The session Shop tick adds one waiting refill to every stock at each
// whole-tick multiple of 180 on the world pass. It runs at once when nobody is
// inside; the goods of a Shop with a customer stay until he leaves
// (R2-ENGINE-4238).
func TestSessionShopRefillsOnTheTimerUnlessThePageIsOpen(t *testing.T) {
	w, err := sim.NewWorld(1, sim.Bounds{Width: 8, Height: 8}, sim.ModeCanonical, nil, []sim.Entity{{ID: 1, HP: 9, MaxHP: 9}})
	if err != nil {
		t.Fatal(err)
	}
	// This map has no placed Shop to draw for, so the refills stay counted.
	mw := &mapWorld{world: w, mission: &missionNotices{}}
	mw.mission.buildings.visits = true
	w.StockShop(3, [sim.ShopShelves][]sim.ItemStack{})
	for _, at := range []struct {
		tick uint64
		want uint32
	}{{12, 0}, {13, 1}, {16*180 + 12, 1}, {16*180 + 13, 2}} {
		for w.Tick() < at.tick {
			sim.Step(w, nil)
			mw.tickShops()
		}
		if s, _ := w.ShopStock(3); s.Refill != at.want {
			t.Fatalf("tick %d: %d refills wait, want %d", at.tick, s.Refill, at.want)
		}
	}

	for _, c := range visitCases() {
		v := visitEnter(t, c)
		mw := v.f.live
		id := v.f.townUI.visit.building.Structure
		stockPage(v.f.townUI, [shopShelfCount][]ShopItem{{{Code: 0x0e03, Price: 4321, Count: 2}}})
		mark := func() bool {
			s, _ := mw.world.ShopStock(id)
			return len(s.Shelves[0]) == 1 && s.Shelves[0][0].Price == 4321
		}
		mw.world.AgeShops()
		for range 8 {
			if err := v.app.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		}
		if s, _ := mw.world.ShopStock(id); s.Refill != 1 || !mark() {
			t.Fatalf("%s: under the page %d refills wait over %+v, want the goods kept", c.name, s.Refill, s.Shelves)
		}
		v.leave(t)
		if s, _ := mw.world.ShopStock(id); s.Refill != 0 || mark() {
			t.Fatalf("%s: after the leave %d refills wait over %+v, want new goods", c.name, s.Refill, s.Shelves)
		}
	}
}
