package game

import (
	"slices"
	"testing"

	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// Two engines play one map while the host's hero is in a Shop: the map runs on
// under the page, the other hero walks and strikes, the purchase reaches both
// worlds, and they are equal after every turn, the leave's too.
func TestNetworkMapRunsOnWhileAHeroTradesInAShop(t *testing.T) {
	const stocked = 0x0e00 | 70
	s := newRulesSession(t, visitCases()[1], [2]string{"", ""})
	host, join := s.f[0], s.f[1]
	turns := func(n int) {
		t.Helper()
		for range n {
			to := max(host.live.world.Tick(), join.live.world.Tick()) + LockstepTurnTicks
			s.play(t, [2]uint64{to, to})
			host.live.refreshPlayerPages()
			s.sameWorld(t, "a turn")
		}
	}
	until := func(what string, done func() bool) {
		t.Helper()
		for range 1000 {
			if done() {
				return
			}
			turns(1)
		}
		t.Fatalf("no %s", what)
	}
	turns(1)
	slot := host.live.localSlot
	buyer, other := netPlayHero(t, host.live, slot).ID, netPlayHero(t, join.live, join.live.localSlot).ID
	for _, f := range s.f {
		if !f.live.world.CheatAddGold(slot, 1000) {
			t.Fatal("the purse fixture was refused")
		}
	}
	host.live.useStructure(uint32(buyer), uint32(host.live.world.Structures()[0].ID))
	until("entry", func() bool { return returnHeroEntity(t, join, buyer).OffMap })
	page := host.townUI
	s.step(t, "Shop page", page.MissionShopOpen)

	from := [2]uint64{host.live.world.Tick(), join.live.world.Tick()}
	s.step(t, "ticks under the page", func() bool {
		return host.live.world.Tick() >= from[0]+2*LockstepTurnTicks && join.live.world.Tick() >= from[1]+2*LockstepTurnTicks
	})
	if s.app[0].Screen() != ui.ScreenTown || !page.MissionShopOpen() {
		t.Fatalf("the page went while the map ran: screen %v", s.app[0].Screen())
	}
	turns(1)

	stood := returnHeroEntity(t, host, other)
	join.live.pending = append(join.live.pending, sim.MoveTo(other, sim.CellPoint{X: 64, Y: 64}))
	placesStock(page, ShopItem{Code: stocked, Price: 83, Count: 4})
	purse := host.live.world.Purse(slot)
	page.click(ui.ShopControlShelfCell, 0)
	page.click(ui.ShopControlButton, 1)
	paid := uint32(page.sess.Town.gold)
	if paid >= purse || host.live.world.Purse(slot) != purse {
		t.Fatalf("the page holds %d of %d gold before the turn, the world %d", paid, purse, host.live.world.Purse(slot))
	}
	until("walk of the other hero", func() bool {
		e := returnHeroEntity(t, host, other)
		return e.X != stood.X || e.Y != stood.Y
	})
	turns(4)
	for i, f := range s.f {
		if pack, _ := missionShopPack(f, buyer); f.live.world.Purse(slot) != paid || !slices.Contains(pack, uint16(stocked)) || !returnHeroEntity(t, f, buyer).OffMap {
			t.Fatalf("engine %d: purse %d, want %d; pack %x; off the map %v", i, f.live.world.Purse(slot), paid, pack, returnHeroEntity(t, f, buyer).OffMap)
		}
	}

	sessionKey(t, s.app[0], "escape")
	if s.app[0].Screen() != ui.ScreenMap || page.MissionShopOpen() {
		t.Fatalf("Escape left screen %v, page open %v", s.app[0].Screen(), page.MissionShopOpen())
	}
	until("leave", func() bool { return !returnHeroEntity(t, join, buyer).OffMap })
	join.live.pending = append(join.live.pending, sim.Attack(other, buyer))
	turns(20)
}

// On a session's map played alone the page follows the running world: gold
// that comes meanwhile stays after the page closes, a mission message waits
// for the close, and the mission's outcome closes the page and shows.
func TestSessionPageFollowsTheRunningWorldAndClosesForTheOutcome(t *testing.T) {
	for _, c := range visitCases() {
		t.Run(c.name, func(t *testing.T) {
			frames := func(v visit, n int) {
				t.Helper()
				for range n {
					if err := v.app.HeadlessStep(); err != nil {
						t.Fatal(err)
					}
				}
			}
			v := visitEnter(t, c)
			mw, s := v.f.live, v.f.townUI
			owner, tick := s.visit.owner, mw.world.Tick()
			want := mw.world.Purse(owner) + 500
			if !mw.world.CheatAddGold(owner, 500) {
				t.Fatal("the gold was refused")
			}
			mw.mission.pendingMessages = []int32{7}
			frames(v, 3)
			if mw.world.Tick() == tick || !s.MissionShopOpen() || uint32(s.sess.Town.gold) != want {
				t.Fatalf("tick %d of %d, page open %v with %d gold, want %d", mw.world.Tick(), tick, s.MissionShopOpen(), s.sess.Town.gold, want)
			}
			if _, _, open := v.f.LiveNotice(); open || len(mw.mission.pendingMessages) != 1 {
				t.Fatalf("notice open %v under the page, messages %v", open, mw.mission.pendingMessages)
			}
			sessionKey(t, v.app, "escape")
			frames(v, 3)
			if len(mw.mission.pendingMessages) != 0 {
				t.Fatalf("the message still waits after the page: %v", mw.mission.pendingMessages)
			}
			if v.app.HeadlessNoticeOpen() {
				sessionKey(t, v.app, "enter")
			}
			v.leave(t)
			if got := mw.world.Purse(owner); got != want {
				t.Fatalf("the page's close left %d gold, want %d", got, want)
			}

			v = visitEnter(t, c)
			v.f.live.recordMissionOutcome(sim.OutcomeWon, lossCause{})
			frames(v, 2)
			if v.f.townUI.MissionShopOpen() || v.app.Screen() != ui.ScreenMap || !v.app.HeadlessNoticeOpen() {
				t.Fatalf("after the outcome: page open %v, screen %v, notice %v", v.f.townUI.MissionShopOpen(), v.app.Screen(), v.app.HeadlessNoticeOpen())
			}
		})
	}
}
