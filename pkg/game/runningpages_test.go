package game

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/town"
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
		s.turns(t, n)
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
	placesStock(page, ShopItem{Code: stocked, Price: 83, Count: 4}, join.live.world)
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
// that comes meanwhile stays after the page closes, a queued mission message
// waits for the close, one that comes shows above the page, and the mission's
// outcome closes the page and shows.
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
			// A second hero of the player, whose page is not shown, is sent out.
			const second = sim.EntityID(77)
			queued := slices.Clone(mw.pending)
			mw.shop.inside = append([]sim.EntityID{second}, mw.shop.inside...)
			mw.settleVisits()
			if !slices.Equal(mw.shop.inside, []sim.EntityID{v.hero}) || !reflect.DeepEqual(mw.pending, append(queued, sim.LeaveBuilding(second))) {
				t.Fatalf("inside %v with commands %v, want the hero of the open page alone", mw.shop.inside, mw.pending)
			}
			mw.pending = queued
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
			mw.mission.number = 10
			event := eventTextSource.at(mw.mission.number, 8)
			mw.mission.src = mapSource{event.path: []byte("<part=1>\r\nWolves!\r\n<part=2>\r\nRun!\r\n")}
			mw.acceptMissionMessages([]int32{8, 9}, mw.mission.messagePolicy().source)
			for _, page := range []string{"Wolves!", "Run!"} {
				d, open := mw.view.ShownDialogue()
				if _, shown := s.TownDialogue(); !open || !shown || !strings.Contains(d.Text, page) || !strings.Contains(s.view().Page.Text, page) {
					t.Fatalf("the page shows no %q above itself: open %v, text %q", page, open, d.Text)
				}
				frames(v, 2)
				sessionKey(t, v.app, "enter")
			}
			if _, _, open := v.f.LiveNotice(); open || !s.MissionShopOpen() || !slices.Equal(mw.mission.pendingMessages, []int32{7, 9}) {
				t.Fatalf("after the message: notice %v, page %v, messages %v", open, s.MissionShopOpen(), mw.mission.pendingMessages)
			}
			sessionKey(t, v.app, "escape")
			frames(v, 3)
			// The second game shows its default text for each event with no
			// file, the first game nothing (R2-ENGINE-3532).
			defaults := 0
			for ; defaults < 3 && v.app.HeadlessNoticeOpen(); defaults++ {
				sessionKey(t, v.app, "enter")
				frames(v, 3)
			}
			if want := map[bool]int{true: 2}[mw.mission.files().missingEventDialogue]; defaults != want || len(mw.mission.pendingMessages) != 0 {
				t.Fatalf("after the page %d default texts, want %d, and %v still wait", defaults, want, mw.mission.pendingMessages)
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

// turns runs n common turns of both engines, whose worlds are equal after each.
func (s *rulesSession) turns(t *testing.T, n int) {
	t.Helper()
	for range n {
		to := max(s.f[0].live.world.Tick(), s.f[1].live.world.Tick()) + LockstepTurnTicks
		s.play(t, [2]uint64{to, to})
		for _, f := range s.f {
			f.live.refreshPlayerPages()
		}
		s.sameWorld(t, "a turn")
	}
}

func TestNetworkShopLayerFollowsBothHeroesThroughRefresh(t *testing.T) {
	s := newRulesSession(t, visitCases()[1], [2]string{})
	s.turns(t, 1)
	var heroes [2]sim.EntityID
	for i, f := range s.f {
		heroes[i] = netPlayHero(t, f.live, f.live.localSlot).ID
	}
	for _, f := range s.f {
		layer := mapload.ModItem{Code: eqMaceCode, Position: mod.WearPosition{Key: "cloak", Slot: 16}}
		f.Table.Mods.Items = []mapload.ModItem{layer}
		f.live.mission.table.Mods.Items = f.Table.Mods.Items
		for _, id := range heroes {
			if !f.live.world.CheatAddItem(id, sim.StackItem(sim.ItemInstance{Code: layer.Code, Kind: 2, Price: 40}, 1)) {
				t.Fatal("the hero refused the layer")
			}
		}
	}
	s.enterShops(t, heroes)
	for _, f := range s.f {
		if d, ok := f.townUI.composedTown(); ok {
			f.townUI.composed.art[d.Town+"/shop"] = &townRoomArt{scene: &town.Art{}}
		}
	}
	for _, want := range []bool{true, false} {
		for i, f := range s.f {
			page := f.townUI
			at := slices.Index(placesPackCodes(page), eqMaceCode)
			if want && at < 0 {
				t.Fatalf("page %d has no layer", i)
			}
			page.row.settle(func() ui.TownAction {
				if !want {
					return page.shopUnequipDoll(16)
				}
				return page.shopEquipFromPack(page.packCell(at))
			})
			f.live.refreshPlayerPages()
			if (sim.Positioned(page.sess.Carried[page.shopMemberIndex()].Positions, 16).Code == eqMaceCode) != want || (f.live.world.WornAt(heroes[i], 16).Code == eqMaceCode) == want {
				t.Fatalf("page %d lost the gesture or changed the hero before the turn", i)
			}
		}
		s.turns(t, 4)
		for i, f := range s.f {
			page := f.townUI
			if (sim.Positioned(page.sess.Carried[page.shopMemberIndex()].Positions, 16).Code == eqMaceCode) != want {
				t.Fatalf("page %d lost the layer change after settlement", i)
			}
			for _, id := range heroes {
				if (f.live.world.WornAt(id, 16).Code == eqMaceCode) != want {
					t.Fatalf("peer %d hero %d: worn want %v", i, id, want)
				}
			}
		}
	}
}

// Nothing one player opens stops a map two engines play: under his pause key,
// the menu, its settings page and a dialogue the turns go on, the other hero
// walks and strikes, and the worlds stay equal.
func TestNetworkMapRunsOnWhateverOnePlayerOpens(t *testing.T) {
	s := newRulesSession(t, visitCases()[1], [2]string{"", ""})
	host, join := s.f[0], s.f[1]
	s.turns(t, 1)
	hero, other := netPlayHero(t, host.live, host.live.localSlot).ID, netPlayHero(t, join.live, join.live.localSlot).ID
	stood := returnHeroEntity(t, host, other)
	join.live.pending = append(join.live.pending, sim.MoveTo(other, sim.CellPoint{X: 64, Y: 64}))
	runs := func(what string, up func() bool) {
		t.Helper()
		from := [2]uint64{host.live.world.Tick(), join.live.world.Tick()}
		s.step(t, "ticks under "+what, func() bool {
			return host.live.world.Tick() >= from[0]+2*LockstepTurnTicks && join.live.world.Tick() >= from[1]+2*LockstepTurnTicks
		})
		if !up() {
			t.Fatalf("%s went while the map ran: screen %v", what, s.app[0].Screen())
		}
	}
	sessionKey(t, s.app[0], "0")
	runs("the pause key", func() bool { return !host.live.view.PlayerPaused() })
	for _, page := range sessionPages {
		if !slices.Contains([]string{"game menu", "options", "dialogue"}, page.name) {
			continue
		}
		page.open(t, host, s.app[0])
		runs(page.name, func() bool { return page.up(host, s.app[0]) })
		if sessionMenuUp(host, s.app[0]) {
			sessionKey(t, s.app[0], "escape")
		}
	}
	for n := 0; ; n++ {
		if e := returnHeroEntity(t, host, other); e.X != stood.X || e.Y != stood.Y {
			break
		}
		if n == 1000 {
			t.Fatal("the other hero never walked")
		}
		s.turns(t, 1)
	}
	join.live.pending = append(join.live.pending, sim.Attack(other, hero))
	s.turns(t, 20)
	if !host.live.view.NoticeOpen() {
		t.Fatal("the dialogue closed without its player")
	}
}

func (s *rulesSession) enterShops(t *testing.T, hero [2]sim.EntityID) {
	t.Helper()
	for i, f := range s.f {
		f.live.useStructure(uint32(hero[i]), uint32(f.live.world.Structures()[0].ID))
	}
	for n := 0; !returnHeroEntity(t, s.f[0], hero[0]).OffMap || !returnHeroEntity(t, s.f[0], hero[1]).OffMap; n++ {
		if n == 1000 {
			t.Fatal("the heroes never entered")
		}
		s.turns(t, 1)
	}
	s.step(t, "Shop pages", func() bool { return s.f[0].townUI.MissionShopOpen() && s.f[1].townUI.MissionShopOpen() })
	s.turns(t, 1)
}

// Two heroes stand in one Shop. What one lays on his table leaves the shelf of
// both and comes back when he takes it off or leaves. Both buy the one unit in
// the same turn: one gets it and pays; the other's deal is refused whole, and
// the unit is gone from both open pages. Another program or mod set is refused
// before the map.
func TestNetworkShopSellsItsOneUnitToOneOfTwoHeroes(t *testing.T) {
	const stocked = 0x0e00 | 70
	s := newRulesSession(t, visitCases()[1], [2]string{"", ""})
	s.turns(t, 1)
	var hero [2]sim.EntityID
	var slot [2]uint32
	for i, f := range s.f {
		slot[i] = f.live.localSlot
		hero[i] = netPlayHero(t, f.live, slot[i]).ID
	}
	for _, f := range s.f {
		if !f.live.world.CheatAddGold(slot[0], 1000) || !f.live.world.CheatAddGold(slot[1], 1000) {
			t.Fatal("the purse fixture was refused")
		}
	}
	s.enterShops(t, hero)

	// A ware in the hand stays that ware when the shelf changes under it, and is
	// dropped when it is gone.
	hand := s.f[1].townUI
	if d, ok := hand.composedTown(); ok {
		hand.composed.art[d.Town+"/shop"] = &townRoomArt{scene: &town.Art{}}
	}
	onShelves := func(want int32) {
		t.Helper()
		s.turns(t, 4)
		for i, f := range s.f {
			stock, _ := f.live.world.ShopStock(f.townUI.visit.building.Structure)
			var world, page int32
			for k := range stock.Shelves {
				for _, c := range stock.Shelves[k] {
					world += int32(c.Count)
				}
				for _, c := range f.townUI.deal().Shelf(ShopShelf(k)) {
					page += c.Count
				}
			}
			if world != want || page != want {
				t.Fatalf("engine %d: %d units on the shelves, %d on the page, want %d", i, world, page, want)
			}
		}
	}
	ware, other := ShopItem{Code: stocked, Price: 83, Count: 1}, ShopItem{Code: stocked, Price: 82, Count: 1}
	for _, tc := range []struct {
		name  string
		after []ShopItem
		want  []int32
	}{{"moved", []ShopItem{other, ware}, []int32{ware.Price}}, {"gone", []ShopItem{other}, nil}} {
		placesStock(hand, ware, s.f[0].live.world)
		point := func(action, kind string) {
			t.Helper()
			at := secondShopPagePoint(t, s.app[1], kind, 0)
			if err := s.app[1].HeadlessPointer(action, at.X, at.Y); err != nil {
				t.Fatal(action, err)
			}
		}
		point("press", "shelf")
		stockPage(hand, [shopShelfCount][]ShopItem{tc.after}, s.f[0].live.world)
		point("move", "table")
		point("release", "table")
		var got []int32
		for _, p := range hand.deal().Table() {
			got = append(got, p.ShopItem.Price)
		}
		if !slices.Equal(got, tc.want) {
			t.Fatalf("%s: the table holds wares of %v gold, want %v", tc.name, got, tc.want)
		}
		onShelves(1)
		if len(tc.want) != 0 {
			hand.ShopClick(ui.ShopControl{Kind: ui.ShopControlTableCell})
			onShelves(2)
		}
	}

	count := func(f *FrontEnd, i int) (n int) {
		pack, _ := missionShopPack(f, hero[i])
		for _, code := range pack {
			if code == stocked {
				n++
			}
		}
		return n
	}
	var had [2]int
	var purse [2]uint32
	for i, f := range s.f {
		placesStock(f.townUI, ShopItem{Code: stocked, Price: 83, Count: 1}, s.f[1-i].live.world)
		had[i], purse[i] = count(f, i), f.live.world.Purse(slot[i])
	}
	for i, f := range s.f {
		missionShopBuy(f.townUI)
		if uint32(f.townUI.sess.Town.gold) >= purse[i] {
			t.Fatalf("engine %d: the page did not take the unit", i)
		}
	}
	s.turns(t, 4)
	sold := 0
	for i, f := range s.f {
		got, left := count(f, i)-had[i], f.live.world.Purse(slot[i])
		if got == 1 && left < purse[i] {
			sold++
		} else if got != 0 || left != purse[i] {
			t.Fatalf("hero %d got %d units for %d gold", i, got, int(purse[i])-int(left))
		}
		if gold := uint32(f.townUI.sess.Town.gold); gold != left || !f.townUI.MissionShopOpen() {
			t.Fatalf("hero %d: the page shows %d gold, the world holds %d", i, gold, left)
		}
		stock, _ := f.live.world.ShopStock(f.townUI.visit.building.Structure)
		for k := range stock.Shelves {
			shown := slices.ContainsFunc(f.townUI.deal().Shelf(ShopShelf(k)), func(i ShopItem) bool { return !sim.EmptyShopPlace(i.Count) })
			if k == 0 && (len(stock.Shelves[k]) != 1 || !sim.EmptyShopPlace(stock.Shelves[k][0].Count)) || k != 0 && len(stock.Shelves[k]) != 0 || shown {
				t.Fatalf("engine %d: shelf %d holds %+v, want one empty place on shelf 0 and nothing sold left", i, k, stock.Shelves[k])
			}
		}
	}
	g := &netGame{f: s.f[0], self: SessionStart{Build: "1", Mods: "a"}}
	for _, tc := range []struct {
		peer SessionStart
		want string
	}{{SessionStart{Build: "1", Mods: "a"}, ""}, {SessionStart{Mods: "a"}, "?"}, {SessionStart{Build: "1"}, g.f.Words.Engine.Text("connect.othermods")}} {
		if line := g.unlike(tc.peer); (line == "") != (tc.want == "") || !strings.Contains(line, tc.want) {
			t.Fatalf("a peer of %+v gets %q", tc.peer, line)
		}
	}
	if sold != 1 {
		t.Fatalf("%d heroes bought the one unit", sold)
	}
	placesStock(hand, ware, s.f[0].live.world)
	hand.ShopClick(ui.ShopControl{Kind: ui.ShopControlShelfCell})
	onShelves(0)
	hand.CloseMissionShop()
	s.turns(t, 4)
	stock, _ := s.f[0].live.world.ShopStock(s.f[0].townUI.visit.building.Structure)
	if left := s.f[0].townUI.deal().worldShelves(); len(stock.Tables) != 0 || len(left[0]) != 1 || left[0][0].Count != 1 {
		t.Fatalf("after his leave the other sees %v, tables %v", left[0], stock.Tables)
	}
}

// Two customers in a second-game map Shop look at the same shelf: when one
// buys the last unit of place 0, place 0 stays empty on both screens without
// shifting place 1, clicking the empty place buys nothing, and a concurrent
// request on the same place refuses rather than taking another item.
func TestSecondGameMapShopKeepsSoldOutPlaceEmptyForTwoCustomers(t *testing.T) {
	const firstCode, secondCode = 0x0e00 | 70, 0x0e00 | 71
	s := newRulesSession(t, visitCases()[1], [2]string{"", ""})
	s.turns(t, 1)
	var hero [2]sim.EntityID
	var slot [2]uint32
	for i, f := range s.f {
		slot[i] = f.live.localSlot
		hero[i] = netPlayHero(t, f.live, slot[i]).ID
	}
	for _, f := range s.f {
		if !f.live.world.CheatAddGold(slot[0], 1000) || !f.live.world.CheatAddGold(slot[1], 1000) {
			t.Fatal("the purse fixture was refused")
		}
	}
	s.enterShops(t, hero)

	firstItem := ShopItem{Code: firstCode, Price: 50, Count: 1}
	secondItem := ShopItem{Code: secondCode, Price: 90, Count: 1}
	for i, f := range s.f {
		stockPage(f.townUI, [shopShelfCount][]ShopItem{{firstItem, secondItem}}, s.f[1-i].live.world)
		f.townUI.click(ui.ShopControlShelfPick, 0)
	}
	s.turns(t, 1)

	// Customer 0 buys place 0 (firstItem); place 0 stays empty on both screens
	// and secondItem stays at place 1.
	missionShopBuy(s.f[0].townUI)
	s.turns(t, 4)

	for i, f := range s.f {
		stock, ok := f.live.world.ShopStock(f.townUI.visit.building.Structure)
		if !ok || len(stock.Shelves[0]) != 2 || !sim.EmptyShopPlace(stock.Shelves[0][0].Count) || stock.Shelves[0][1].Code != secondCode || stock.Shelves[0][1].Count != 1 {
			t.Fatalf("engine %d: world shelf 0 = %+v, want [empty first, second(1)]", i, stock.Shelves[0])
		}
		v := f.townUI.ShopScreen()
		shown := f.townUI.deal().Shelf(0)
		if !v.Shelf[0].Emptied || v.Shelf[0].Occupied() || !v.Shelf[1].Occupied() || len(shown) != 2 || !sim.EmptyShopPlace(shown[0].Count) || shown[1].Code != secondCode || shown[1].Count != 1 {
			t.Fatalf("engine %d: screen shelf = [%+v, %+v], shown = %+v, want empty place 0 and secondItem at place 1", i, v.Shelf[0], v.Shelf[1], shown)
		}
	}

	// Clicking the empty place 0 on customer 1's screen buys nothing.
	packBefore, purseBefore := missionShopPack(s.f[1], hero[1])
	missionShopBuy(s.f[1].townUI)
	s.turns(t, 4)
	if packAfter, purseAfter := missionShopPack(s.f[1], hero[1]); !slices.Equal(packAfter, packBefore) || purseAfter != purseBefore || len(s.f[1].townUI.deal().Table()) != 0 {
		t.Fatalf("click on empty place bought something: pack %x -> %x, purse %d -> %d, table %+v", packBefore, packAfter, purseBefore, purseAfter, s.f[1].townUI.deal().Table())
	}

	// Save/load of the World keeps the empty place on shelf 0.
	raw, err := s.f[0].live.world.MarshalBinary()
	if err != nil {
		t.Fatalf("marshal world: %v", err)
	}
	var cold sim.World
	if err := cold.UnmarshalBinary(raw); err != nil {
		t.Fatalf("unmarshal world: %v", err)
	}
	if loaded, ok := cold.ShopStock(s.f[0].townUI.visit.building.Structure); !ok || len(loaded.Shelves[0]) != 2 || !sim.EmptyShopPlace(loaded.Shelves[0][0].Count) || loaded.Shelves[0][1].Count != 1 {
		t.Fatalf("loaded shelf 0 = %+v, want [empty first, second(1)]", loaded.Shelves[0])
	}

	// Customer 0 leaves and enters again: his list has no empty place, its one
	// place names secondItem, and customer 1 keeps both of his.
	s.f[0].townUI.CloseMissionShop()
	s.f[0].live.settleVisits()
	s.turns(t, 4)
	s.f[0].live.useStructure(uint32(hero[0]), uint32(s.f[0].live.world.Structures()[0].ID))
	for n := 0; !returnHeroEntity(t, s.f[0], hero[0]).OffMap; n++ {
		if n == 1000 {
			t.Fatal("customer 0 never entered again")
		}
		s.turns(t, 1)
	}
	s.step(t, "the Shop page again", s.f[0].townUI.MissionShopOpen)
	s.turns(t, 1)
	if page := s.f[0].townUI; !page.shownRoom() {
		page.shop.shown = nil
	}
	s.f[0].townUI.openStockedShopShelf()
	building := s.f[0].townUI.visit.building.Structure
	mine, _, _ := s.f[0].live.world.ShopStockFor(building, slot[0])
	theirs, _, _ := s.f[0].live.world.ShopStockFor(building, slot[1])
	if shown := s.f[0].townUI.deal().Shelf(0); len(mine.Shelves[0]) != 1 || len(theirs.Shelves[0]) != 2 || len(shown) != 1 || shown[0].Code != secondCode {
		t.Fatalf("after entry again: lists %+v and %+v, shown %+v", mine.Shelves[0], theirs.Shelves[0], shown)
	}
	before := s.f[0].live.world.Purse(slot[0])
	missionShopBuy(s.f[0].townUI)
	s.turns(t, 4)
	for i, f := range s.f {
		stock, _ := f.live.world.ShopStock(building)
		if paid := before - f.live.world.Purse(slot[0]); paid != uint32(secondItem.Price) || len(stock.Shelves[0]) != 2 || !sim.EmptyShopPlace(stock.Shelves[0][1].Count) {
			t.Fatalf("engine %d: the buy by his own place paid %d, shelf 0 = %+v", i, paid, stock.Shelves[0])
		}
	}

	// Two customers concurrently requesting place 0 of two identical books:
	// only one gets place 0; place 1 is untouched.
	book := ShopItem{Code: 0x0e81, Kind: 5, Price: 40, Count: 1}
	for i, f := range s.f {
		stockPage(f.townUI, [shopShelfCount][]ShopItem{{book, book}}, s.f[1-i].live.world)
		f.townUI.click(ui.ShopControlShelfPick, 0)
	}
	s.turns(t, 1)
	var purse [2]uint32
	for i, f := range s.f {
		purse[i] = f.live.world.Purse(slot[i])
		missionShopBuy(f.townUI)
	}
	s.turns(t, 4)
	bought := 0
	for i, f := range s.f {
		if f.live.world.Purse(slot[i]) < purse[i] {
			bought++
		}
		stock, _ := f.live.world.ShopStock(f.townUI.visit.building.Structure)
		if len(stock.Shelves[0]) != 2 || !sim.EmptyShopPlace(stock.Shelves[0][0].Count) || stock.Shelves[0][1].Count != 1 {
			t.Fatalf("engine %d: concurrent buy left shelf 0 = %+v, want [empty, book(1)]", i, stock.Shelves[0])
		}
	}
	if bought != 1 {
		t.Fatalf("%d customers bought place 0, want 1", bought)
	}
}
