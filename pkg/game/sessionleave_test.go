package game

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"againrom/pkg/formats/a2c"
	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// leaveFixture is a session of three engines on one map with a Church (kind
// 66) beside player 3's first unit, a sack and a fallen unit of his.
func leaveFixture(t *testing.T) (mws [3]*mapWorld) {
	t.Helper()
	humans := []uint32{sim.SelfSlot, 2, 3}
	bus := NewLoopbackTransport(humans)
	for i, slot := range humans {
		mws[i] = leaveWorld(t, humans)
		if err := mws[i].attachLockstep(slot, bus.Endpoint(slot)); err != nil {
			t.Fatal(err)
		}
	}
	return mws
}

func leaveWorld(t *testing.T, humans []uint32) *mapWorld {
	t.Helper()
	m := lockstepFixtureMap()
	m.Units = append(m.Units, alm.Unit{Owner: 3, X: 0x0a80, Y: 0x0a80, ClassID: 3}, alm.Unit{Owner: 3, X: 0x0e80, Y: 0x0a80, ClassID: 7},
		alm.Unit{Owner: 3, X: 0x1280, Y: 0x0a80, ClassID: 7})
	mw := lockstepFixtureWorld(t, m, humans)
	mw.world.DeclareStructures([]sim.Structure{{ID: 1, Kind: 66, Col: 11, Row: 11, Width: 1, Height: 1, MaxHealth: 100, Field42: 100, Attach: 1}})
	if !mw.world.CheatAddGold(3, 90) {
		t.Fatal("setup refused the purse")
	}
	sim.Step(mw.world, []sim.Command{sim.Kill(6), sim.DropGold(3, 40, sim.CellPoint{X: 14, Y: 12})})
	if len(mw.world.Sacks()) != 1 || unitsOf(mw.world, 3) != 3 {
		t.Fatalf("the fixture holds %d sacks and %d units of player 3", len(mw.world.Sacks()), unitsOf(mw.world, 3))
	}
	return mw
}

func unitsOf(w *sim.World, slot uint32) int {
	return len(slices.DeleteFunc(w.Entities(), func(e sim.Entity) bool { return e.Owner != slot }))
}

// A player leaves by the Church or by the menu, and every
// engine takes his units off the map at one tick, 14 to 29 ticks after the
// mark; the others play on with equal worlds. Without a session the same
// command and the same Church do nothing.
func TestOnePlayerLeavesAndTheOthersPlayOn(t *testing.T) {
	for _, cause := range []string{"church", "menu"} {
		mws := leaveFixture(t)
		left := [3]uint64{}
		for turn := range 40 {
			for i, mw := range mws {
				if mw.lockstep.end != SessionPlaying {
					continue
				}
				if turn == 3 && i == 2 {
					if cause == "menu" {
						mw.leaveLockstep()
						continue
					}
					mw.useStructure(4, 1)
				}
				lockstepLeaveTurn(t, mw, turn)
				if left[i] == 0 && mw.world.PlayerLeft(3) {
					left[i] = mw.world.Tick()
				}
			}
		}
		if cause == "church" && (left[2] == 0 || mws[2].lockstep.end != SessionOut) {
			t.Fatalf("church: player 3 left at %d with end %d, want his session over", left[2], mws[2].lockstep.end)
		}
		for i, mw := range mws[:2] {
			if left[i] == 0 || left[i] != left[0] || mw.lockstep.end != SessionPlaying {
				t.Fatalf("%s: engine %d took player 3 out at %d (engine 0 at %d), end %d", cause, i, left[i], left[0], mw.lockstep.end)
			}
			if n := unitsOf(mw.world, 3); n != 0 || unitsOf(mw.world, 2) == 0 || len(mw.world.Sacks()) != 1 {
				t.Fatalf("%s: engine %d keeps %d units of player 3, %d of player 2 and %d sacks", cause, i, n, unitsOf(mw.world, 2), len(mw.world.Sacks()))
			}
			if got := mw.world.HumanOwners(); !slices.Equal(got, []uint32{sim.SelfSlot, 2}) {
				t.Fatalf("%s: engine %d lists players %v", cause, i, got)
			}
			if mw.lockstep.hashes.verifiedTurns < 4 {
				t.Fatalf("%s: engine %d verified %d boundaries", cause, i, mw.lockstep.hashes.verifiedTurns)
			}
		}
		if a, b := mws[0].world.Hash(), mws[1].world.Hash(); a != b {
			t.Fatalf("%s: worlds differ after the leave: %#x and %#x", cause, a, b)
		}
	}

	// Without a session the Church takes nobody.
	solo := leaveWorld(t, []uint32{sim.SelfSlot, 2, 3}).world
	sim.Step(solo, []sim.Command{sim.UseStructure(4, 1)})
	for range 160 {
		sim.Step(solo, nil)
	}
	if e, ok := solo.Entity(4); !ok || max(e.X-11, 11-e.X, e.Y-11, 11-e.Y) > 1 || solo.PlayerLeft(3) {
		t.Fatalf("a Church outside a session: unit %+v (%v), player 3 out %v", e, ok, solo.PlayerLeft(3))
	}

	// Over TCP a lost link and the menu's leave let the host play on alone.
	for _, lost := range []bool{true, false} {
		host, joined, _, t2 := lockstepFixtureNetPair(t)
		if lost {
			_ = t2.Close()
		} else {
			joined.leaveLockstep()
		}
		for turn := range 12 {
			lockstepTurnWithin(t, host, turn)
		}
		if host.lockstep.end != SessionPlaying || !host.lockstep.alone() ||
			host.world.PlayerLeft(2) == lost || (unitsOf(host.world, 2) != 0) != lost {
			t.Fatalf("host after the other's leave (lost link %v): end %d, %d units of player 2", lost, host.lockstep.end, unitsOf(host.world, 2))
		}
	}

	for phase := range uint64(16) {
		w := lockstepFixtureWorld(t, lockstepFixtureMap(), []uint32{sim.SelfSlot, 2}).world
		if _, first := w.SessionClock(); !first {
			t.Fatal("the fixture does not run on the first game's clock")
		}
		for w.Tick() < 32+phase {
			sim.Step(w, nil)
		}
		sim.Step(w, []sim.Command{sim.LeaveSession(2, 0)}) // no session: nothing
		for range 40 {
			sim.Step(w, nil)
		}
		if w.PlayerLeft(2) {
			t.Fatal("a player left a map that is no network session")
		}
		w.SetNetworkSession(true)
		for w.Tick()%16 != phase {
			sim.Step(w, nil)
		}
		leaveAtTheClaimedTick(t, w, 2)
	}
}

func TestLostLineExpiresAtTheFirstPassAfterThreeHundredFullTicks(t *testing.T) {
	host, _, _, line := lockstepFixtureNetPair(t)
	_ = line.Close()
	var marked uint64
	for turn := 0; !host.world.PlayerLeaving(2); turn++ {
		marked = host.world.Tick()
		if turn > 10 {
			t.Fatal("the lost player was never marked")
		}
		lockstepTurnWithin(t, host, turn)
	}
	w := host.world
	at := marked + 300*16 + 28 - marked%16
	if marked%16 == 15 {
		at += 16
	}
	for w.Tick() < at {
		sim.Step(w, nil)
	}
	if w.PlayerLeft(2) || unitsOf(w, 2) == 0 {
		t.Fatal("the player left early")
	}
	sim.Step(w, nil)
	if !w.PlayerLeft(2) || unitsOf(w, 2) != 0 {
		t.Fatal("the next pass kept the player")
	}

	for _, c := range sessionEndCases() {
		for _, late := range []bool{false, true} {
			t.Run(c.name, func(t *testing.T) {
				s := newRulesSession(t, c, [2]string{})
				s.turns(t, 3)
				host, guest := s.f[0].live, s.f[1].live
				slot := guest.localSlot
				id := netPlayHero(t, guest, slot).ID
				for _, mw := range []*mapWorld{host, guest} {
					if !mw.world.CheatAddItem(id, sim.StackItem(sim.PlainItem(eqSwordCode), 2)) {
						t.Fatal("the swords were refused")
					}
				}
				stacks, _ := guest.world.CarriedStacks(id)
				sword := slices.IndexFunc(stacks, func(item sim.ItemStack) bool { return item.Code == eqSwordCode })
				guest.pending = append(guest.pending, sim.Equip(id, sim.ItemSlot(sword), 1))
				s.turns(t, 2*LockstepCommandDelay+2)
				w := host.world
				if worn, _ := w.EquippedItems(id); worn[0].Code != eqSwordCode {
					t.Fatal("no sword on the hero")
				}
				want := 1
				carried, _ := w.Carried(id)
				for _, code := range carried {
					if code == eqSwordCode {
						want++
					}
				}
				if want < 2 {
					t.Fatal("no second sword in the pack")
				}
				s.loseGuest(t)
				if !w.CheatAddGold(slot, 71) {
					t.Fatal("the purse was refused")
				}
				gold := w.Purse(slot)
				hero := fellAbsentHero(t, host, slot)
				if late {
					for range 301*16 + 32 {
						if w.PlayerLeft(slot) {
							break
						}
						sim.Step(w, nil)
					}
				}
				if w.PlayerLeft(slot) != late {
					t.Fatalf("late %v, removed %v", late, w.PlayerLeft(slot))
				}
				s.joinRunning(t, "the player of the fallen hero")
				joined := s.f[1].live
				if !late {
					if body, waiting := joined.waitingHero(); !waiting || body != id {
						t.Fatalf("the fallen hero %d was replaced by %d, waiting %v", id, body, waiting)
					}
					sessionKey(t, s.app[1], "space")
				}
				s.turns(t, 20)
				for _, mw := range []*mapWorld{host, joined} {
					now := netPlayHero(t, mw, slot)
					w := mw.world
					pack, _ := w.Carried(now.ID)
					worn, _ := w.EquippedItems(now.ID)
					if slices.Contains(pack, uint16(eqSwordCode)) || worn[0].Code == eqSwordCode || w.Purse(slot) != gold {
						t.Fatalf("late %v: pack %v, weapon %d, purse %d, want %d", late, pack, worn[0].Code, w.Purse(slot), gold)
					}
					swords := 0
					for _, sack := range w.Sacks() {
						if sack.X == hero.X && sack.Y == hero.Y {
							for _, code := range sack.Items {
								if code == eqSwordCode {
									swords++
								}
							}
							if sack.Gold != 0 {
								t.Fatalf("the sack also holds %d gold", sack.Gold)
							}
						}
					}
					if swords != want {
						t.Fatalf("late %v: the sack holds %d swords, want %d", late, swords, want)
					}
				}
			})
		}
	}
}

func fellAbsentHero(t *testing.T, host *mapWorld, slot uint32) sim.Entity {
	t.Helper()
	hero := netPlayHero(t, host, slot)
	host.pending = append(host.pending, sim.Damage(hero.ID, hero.HP+3))
	for turn := 0; ; turn++ {
		if e, ok := host.world.Entity(hero.ID); ok && e.CorpseRemoved() {
			return hero
		}
		if turn >= 100 {
			t.Fatal("the absent hero never dropped his things")
		}
		lockstepTurnWithin(t, host, turn)
	}
}

func TestReturningGuestKeepsThePurseAfterTheLastOrder(t *testing.T) {
	for _, c := range sessionEndCases() {
		t.Run(c.name, func(t *testing.T) {
			s := newRulesSession(t, c, [2]string{})
			s.turns(t, 3)
			host, guest := s.f[0].live, s.f[1].live
			slot := guest.localSlot
			hero := netPlayHero(t, guest, slot)
			before := guest.world.Purse(slot)
			ground := func() uint64 {
				var gold uint64
				for _, sack := range host.world.Sacks() {
					if sack.X == hero.X && sack.Y == hero.Y {
						gold += uint64(sack.Gold)
					}
				}
				return gold
			}
			const amount = 37
			wantGround := ground() + amount
			guest.enqueueGoldDrop(ui.GoldDrop{Amount: amount, AtSubject: true})
			lockstepTurnWithin(t, guest, 0)
			s.loseGuest(t)
			if before < amount || host.world.Purse(slot) != before-amount || guest.world.Purse(slot) != before {
				t.Fatalf("drop before disconnect: initial %d, host %d, guest %d", before, host.world.Purse(slot), guest.world.Purse(slot))
			}
			host.disconnect(slot)
			for turn := 0; !host.world.PlayerLeft(slot); turn++ {
				if turn > 40 {
					t.Fatal("the lost guest still has his seat")
				}
				lockstepTurnWithin(t, host, turn)
			}
			s.joinRunning(t, "the owner of the sack")
			s.turns(t, 3)
			if got := host.world.Purse(slot); got != before-amount || ground() != wantGround {
				t.Fatalf("gold after reentry: purse %d, ground %d, want %d and %d", got, ground(), before-amount, wantGround)
			}
		})
	}
}

// leaveAtTheClaimedTick marks slot at tick phase p and wants his removal 28 - p
// ticks later, 29 from phase 15 (R2-ENGINE-3083).
func leaveAtTheClaimedTick(t *testing.T, w *sim.World, slot uint32) {
	t.Helper()
	phase := w.Tick() % 16
	want := 28 - phase
	if phase == 15 {
		want = 29
	}
	sim.Step(w, []sim.Command{sim.LeaveSession(slot, 0)})
	var ticks uint64
	for ; !w.PlayerLeft(slot) && ticks < 40; ticks++ {
		sim.Step(w, nil)
	}
	if ticks != want {
		t.Errorf("phase %d: player %d left %d ticks after the mark, want %d", phase, slot, ticks, want)
	}
}

// lockstepLeaveTurn runs mw's next turn, a turn the local leave cuts short
// included.
func lockstepLeaveTurn(t *testing.T, mw *mapWorld, turn int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if ticks, _ := mw.tryLockstepTurn(); ticks != 0 {
			return
		}
	}
	t.Fatalf("turn %d of slot %d never became ready", turn, mw.localSlot)
}

// The joined player's hero uses the Church: his character is written, his game
// shows Create or Join Game with no line, and the host's map goes on and turns
// to the rotation's next map for him alone. When the host uses it, the joined
// player is told that he left and comes to the same window. A hero who falls on
// the tick of the removal has his fall written, once.
func TestTheChurchTakesOnePlayerToTheSessionWindow(t *testing.T) {
	c := visitCasesOf(66)[1]
	made := c.front
	c.front = func(t *testing.T) *FrontEnd {
		f := made(t)
		buildings := make(dbCollection, 67)
		buildings[66] = dbEntry{name: "church", params: []int32{2, 2, 0, 100, 0xF, 0xF}}
		f.Table.Buildings = buildings
		return f
	}
	enter := func() *rulesSession {
		return newRulesSession(t, c, [2]string{"[Maps]\r\nDuel.alm=0.04\r\nduel.alm\r\n", ""})
	}
	money := func(s *rulesSession, i int, want uint32, when string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(s.dir[i], "10.a2c"))
		if err != nil {
			t.Fatal(err)
		}
		if c, err := a2c.Read(b); err != nil || c.E.Money != want {
			t.Errorf("%s: peer %d's file holds money %d (%v), want %d", when, i, c.E.Money, err, want)
		}
	}
	give := func(s *rulesSession, i int, gold uint32) {
		t.Helper()
		for _, f := range s.f {
			if !f.live.world.CheatAddGold(s.f[i].live.localSlot, gold) {
				t.Fatal("setup refused the purse")
			}
		}
	}
	church := func(mw *mapWorld) {
		mw.useStructure(uint32(netPlayHero(t, mw, mw.localSlot).ID), uint32(mw.world.Structures()[0].ID))
	}
	// out runs turns until peer i is off his map.
	out := func(s *rulesSession, i int) {
		t.Helper()
		mw := s.f[i].live
		for deadline := time.Now().Add(20 * time.Second); mw.lockstep.end == SessionPlaying; {
			if time.Now().After(deadline) {
				t.Fatalf("peer %d still plays at tick %d", i, mw.world.Tick())
			}
			for _, f := range s.f {
				f.live.tryLockstepTurn()
			}
		}
		if mw.lockstep.end != SessionOut {
			t.Fatalf("peer %d's session ended %d, want SessionOut", i, mw.lockstep.end)
		}
	}
	window := func(s *rulesSession, i int) {
		t.Helper()
		box, open := s.app[i].HeadlessConnection()
		if !open || !s.app[i].CharacterList() || len(box.Heads) != 2 || len(box.Players) != 0 {
			t.Fatalf("peer %d shows %v with box %+v (%v), want Create or Join Game", i, s.app[i].Screen(), box, open)
		}
	}

	s := enter()
	host, joined := s.f[0].live, s.f[1].live
	give(s, 1, 100)
	church(joined)
	out(s, 1)
	s.step(t, "session window", func() bool { return s.app[1].Screen() != ui.ScreenMap })
	window(s, 1)
	if line := s.app[1].HeadlessMessage(); line != "" {
		t.Errorf("the player who left reads %q", line)
	}
	money(s, 1, 877, "the Church")
	for host.lockstep.end == SessionPlaying {
		if ticks, _ := host.tryLockstepTurn(); ticks == 0 {
			time.Sleep(time.Millisecond)
		}
		if host.world.Tick() > 3000 {
			t.Fatal("the host's map never came to its time")
		}
	}
	if host.lockstep.end != SessionChangeMap || unitsOf(host.world, joined.localSlot) != 0 || host.view.NoticeOpen() || len(host.view.MessageLines()) != 0 {
		t.Fatalf("host: end %d, %d units of the player who left, lines %v", host.lockstep.end, unitsOf(host.world, joined.localSlot), host.view.MessageLines())
	}
	s.step(t, "the host's next map", func() bool { return s.f[0].live != nil && s.f[0].live != host })
	if s.app[0].Screen() != ui.ScreenMap {
		t.Fatalf("the host shows %v after the map's time: %s", s.app[0].Screen(), s.app[0].HeadlessMessage())
	}
	// The Church takes the lone host out of that map too.
	alone := s.f[0].live
	if !alone.world.CheatAddGold(alone.localSlot, 50) {
		t.Fatal("setup refused the lone host's purse")
	}
	church(alone)
	for !alone.world.PlayerLeft(alone.localSlot) {
		if alone.tick(); alone.world.Tick() > 3000 {
			t.Fatal("the Church never took the lone host out")
		}
	}
	s.step(t, "the lone host's window", func() bool { return s.app[0].Screen() != ui.ScreenMap })
	window(s, 0)
	money(s, 0, 827, "the lone host's Church")

	// The second game's clock gives the same ticks.
	w := host.world
	w.SetLeaveWriter(nil)
	for w.Tick()%16 != 15 {
		sim.Step(w, nil)
	}
	if _, first := w.SessionClock(); first {
		t.Fatal("the session runs on the first game's clock")
	}
	leaveAtTheClaimedTick(t, w, host.localSlot)

	s = enter()
	joined = s.f[1].live
	church(s.f[0].live)
	out(s, 0)
	s.step(t, "the host's leave", func() bool { return s.app[0].Screen() != ui.ScreenMap && s.app[1].HeadlessNoticeOpen() })
	window(s, 0)
	if joined.lockstep.end != SessionLeft {
		t.Fatalf("joined player's session ended %d, want SessionLeft", joined.lockstep.end)
	}
	sessionKey(t, s.app[1], "enter")
	window(s, 1)
	if line, want := s.app[1].HeadlessMessage(), s.f[1].Words.Engine.Text("session.net.left"); line != want {
		t.Errorf("the joined player reads %q, want %q", line, want)
	}

	// An arena round ends by its time at the pass of tick 972 and fells every
	// hero. A removal at the same pass writes the fall; one a pass later finds
	// it written and writes nothing more.
	for _, at := range []struct{ ask, out uint64 }{{944, 973}, {960, 989}} {
		s = newRulesSession(t, c, [2]string{"[Settings]\r\nGameType=ARENA\r\nArenaTimeLimit=1\r\n", ""})
		give(s, 1, 100)
		s.play(t, [2]uint64{at.ask, at.ask})
		joined = s.f[1].live
		hero := netPlayHero(t, joined, joined.localSlot).ID
		joined.pending = append(joined.pending, sim.LeaveSession(joined.localSlot, 0))
		if at.out > 973 {
			s.play(t, [2]uint64{981, 981}) // the pass that tears the fallen heroes down
			if e, ok := joined.world.Entity(hero); !ok || e.Alive() {
				t.Fatalf("the round left the hero %+v (%v)", e, ok)
			}
			give(s, 1, 50)
		}
		out(s, 1)
		if tick := joined.world.Tick(); tick != at.out || len(unitsAlive(joined.world)) != 0 {
			t.Fatalf("the joined player left at %d with units %v alive, want %d and the round over", tick, unitsAlive(joined.world), at.out)
		}
		money(s, 1, 877, "a fall and a removal")
	}
}

// unitsAlive are the living units of w's human players.
func unitsAlive(w *sim.World) []sim.EntityID {
	var ids []sim.EntityID
	for _, e := range w.Entities() {
		if w.HumanOwner(e.Owner) && e.Alive() {
			ids = append(ids, e.ID)
		}
	}
	return ids
}
