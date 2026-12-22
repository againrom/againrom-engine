package game

import (
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// The session Shop tick raises each stock's pending refill at every
// whole-tick multiple of 180 on the world pass, and the pending refill runs
// at once unless the Shop's page is open or waiting; the leave runs it
// (R2-ENGINE-4238).
func TestSessionShopRefillsOnTheTimerUnlessThePageIsOpen(t *testing.T) {
	w, err := sim.NewWorld(1, sim.Bounds{Width: 8, Height: 8}, sim.ModeCanonical, nil, []sim.Entity{{ID: 1, HP: 9, MaxHP: 9}})
	if err != nil {
		t.Fatal(err)
	}
	refills := map[int]int{}
	policy := &shopProfile{fill: func(s *Shop, _ *mapload.Table, _ shopDrawSource) (out [shopShelfCount][]ShopItem) {
		refills[s.location]++
		return
	}}
	mw := &mapWorld{world: w, mission: &missionNotices{}}
	mw.mission.buildings.visits = true
	mw.shop.stocks = map[sim.StructureID]*Shop{3: {policy: policy, location: 1}, 4: {policy: policy, location: 2}}
	tick := func(to uint64) {
		for w.Tick() < to {
			sim.Step(w, nil)
			mw.tickShops()
		}
	}
	tick(12)
	if len(refills) != 0 {
		t.Fatalf("a refill ran before the world pass: %v", refills)
	}
	mw.shop.open, mw.shop.structure = true, 3
	tick(13)
	if refills[1] != 0 || refills[2] != 1 || mw.shop.pending[3] != 1 || mw.shop.pending[4] != 0 {
		t.Fatalf("refills %v, pending %v: want only the unattended Shop refilled and the open one pending", refills, mw.shop.pending)
	}
	mw.shop.open = false
	mw.refillShops(0)
	if refills[1] != 1 || mw.shop.pending[3] != 0 {
		t.Fatalf("the leave left the pending refill: %v, pending %v", refills, mw.shop.pending)
	}
	tick(16*180 + 12)
	if refills[1] != 1 || refills[2] != 1 {
		t.Fatalf("a refill ran off the period: %v", refills)
	}
	tick(16*180 + 13)
	if refills[1] != 2 || refills[2] != 2 {
		t.Fatalf("the next period's world pass left the stocks: %v", refills)
	}
}
