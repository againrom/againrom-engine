package game

import (
	"testing"
	"time"

	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// joinRunning has the second player press Join and plays until he is taken in.
func (s *rulesSession) joinRunning(t *testing.T, what string) {
	t.Helper()
	was, said := s.f[1].live, s.app[1].HeadlessMessage()
	if err := s.app[1].HeadlessConnectionAnswer(1); err != nil {
		t.Fatal(err)
	}
	s.step(t, what, func() bool {
		if line := s.app[1].HeadlessMessage(); s.f[1].live == was && line != "" && line != said {
			t.Fatalf("%s: the joining player reads %q", what, line)
		}
		mw := s.f[1].live
		return mw != nil && mw != was && mw.lockstep != nil && !mw.lockstep.follows()
	})
}

// A player enters a map that is being played, loses the link, leaves by the
// menu or by the Church, and enters again each time, while the host fights on.
// Both worlds are equal after every turn, and he has one hero, his own
// (R2-ENGINE-5992).
func TestAPlayerEntersAndReentersARunningMap(t *testing.T) {
	for k, c := range visitCasesOf(66) {
		t.Run(c.name, func(t *testing.T) {
			made := c.front
			c.front = func(t *testing.T) *FrontEnd {
				f := made(t)
				if k == 1 {
					buildings := make(dbCollection, 67)
					buildings[66] = dbEntry{name: "church", params: []int32{2, 2, 0, 100, 0xF, 0xF}}
					f.Table.Buildings = buildings
				}
				return f
			}
			s := openRulesSession(t, c, [2]string{})
			if err := s.app[0].HeadlessConnectionAnswer(2); err != nil {
				t.Fatal(err)
			}
			s.step(t, "the host alone", func() bool { return s.f[0].live != nil && s.f[0].live.world.Tick() > 20 })
			host := s.f[0].live
			host.world.SetSmoothRegen(true)
			hero := netPlayHero(t, host, host.localSlot)
			victim, err := host.world.CheatSummon(sim.Entity{Owner: 3, HP: 30000, MaxHP: 30000, Reach: 1, DyingTime: 8, XPValue: 4},
				nil, [sim.EquipSlots]sim.ItemInstance{}, hero.X+1, hero.Y)
			if err != nil {
				t.Fatal(err)
			}
			if !host.world.CheatAddItem(hero.ID, sim.ItemStack{ItemInstance: sim.ItemInstance{Code: eqSwordCode}, Count: 1}) {
				t.Fatal("the sword was refused")
			}
			carried, _ := host.world.CarriedItems(hero.ID)
			host.enqueueEquip(len(carried) - 1)
			s.step(t, "the sword", func() bool { return netPlayHero(t, host, host.localSlot).DamageBase != 0 })
			host.strike(uint32(hero.ID), uint32(victim))
			// fought has the host's hero wound the victim further.
			health := func() int32 { e, _ := host.world.Entity(victim); return int32(e.HP) }
			was := health()
			fought := func(when string) {
				t.Helper()
				if now := health(); now >= was {
					t.Fatalf("the host's hero struck no blow %s: health %d after %d", when, now, was)
				}
				was = health()
			}

			lose := func(*testing.T, *FrontEnd, *ui.App) { _ = s.f[1].live.lockstep.transport.Close() }
			church := func(t *testing.T, f *FrontEnd, _ *ui.App) {
				mw := f.live
				for _, w := range []*sim.World{host.world, mw.world} {
					if !w.CheatAddGold(mw.localSlot, 100) {
						t.Fatal("setup refused the purse")
					}
				}
				mw.useStructure(uint32(netPlayHero(t, mw, mw.localSlot).ID), uint32(mw.world.Structures()[0].ID))
				for !host.world.PlayerLeft(mw.localSlot) { // a long walk, with no clock
					if host.tryLockstepTurn(); mw.lockstep.end == SessionPlaying {
						mw.tryLockstepTurn()
					}
					if host.world.Tick() > 8000 {
						t.Fatal("the Church never took the player out")
					}
				}
			}
			leaves := []func(*testing.T, *FrontEnd, *ui.App){lose, sessionChangeMap, church}[:2+k]
			for round := 0; ; round++ {
				s.joinRunning(t, "the entry")
				joined := s.f[1].live
				if s.f[0].live != host || joined.world.Tick() < 20 {
					t.Fatalf("round %d: the host's map was not kept, or the player is at tick %d", round, joined.world.Tick())
				}
				tick := max(host.world.Tick(), joined.world.Tick())
				for end := tick + 200; tick < end; tick += LockstepTurnTicks {
					s.play(t, [2]uint64{tick, tick})
					s.sameWorld(t, "a turn")
				}
				fought("beside the player")
				own := netPlayHero(t, joined, joined.localSlot)
				swords := 0
				for _, e := range host.world.Entities() {
					items, _ := host.world.CarriedStacks(e.ID)
					for _, i := range items {
						if e.Owner == own.Owner && i.Code == eqSwordCode {
							swords += int(i.Count)
						}
					}
				}
				if want := min(round, 1); swords != want {
					t.Fatalf("round %d: the player has his sword %d times, want %d", round, swords, want)
				}
				for i, f := range s.f {
					if !f.live.world.SessionWords().SmoothRegen {
						t.Fatalf("round %d: peer %d lost the host's smooth regeneration", round, i)
					}
					if round == 0 && !f.live.world.CheatAddItem(own.ID, sim.ItemStack{ItemInstance: sim.ItemInstance{Code: eqSwordCode}, Count: 1}) {
						t.Fatal("the sword was refused")
					}
				}
				if other := netPlayHero(t, host, joined.localSlot); other.ID != own.ID || unitsOf(host.world, joined.localSlot) != 1 {
					t.Fatalf("round %d: the host has %d units of the player, hero %d for %d", round, unitsOf(host.world, joined.localSlot), other.ID, own.ID)
				}
				if name, lines := host.cheatDisplayPlayerName(joined.localSlot), host.view.MessageLines(); name != "Stored" || len(lines) != 0 {
					t.Fatalf("round %d: the host reads the player's name %q and the lines %v", round, name, lines)
				}
				joined.enqueue(uint32(own.ID), int(own.X)+3, int(own.Y))
				s.play(t, [2]uint64{tick + 80, tick + 80})
				s.sameWorld(t, "the player's order")
				if at := netPlayHero(t, host, joined.localSlot); at.X == own.X && at.Y == own.Y {
					t.Fatalf("round %d: the player's hero did not move on the host's map", round)
				}
				for i, f := range s.f {
					if l := f.live.lockstep; l.end != SessionPlaying || l.hashes.mismatch != nil {
						t.Fatalf("round %d: peer %d's session ended %d, mismatch %v", round, i, l.end, l.hashes.mismatch)
					}
				}
				if round == len(leaves) {
					break
				}
				leaves[round](t, s.f[1], s.app[1])
				s.step(t, "his window", func() bool {
					if s.app[1].HeadlessNoticeOpen() {
						sessionKey(t, s.app[1], "enter")
					}
					_, open := s.app[1].HeadlessConnection()
					return open
				})
				// He presses Join at once, with his old hero still on the map.
			}
		})
	}
}

// A player of another build is refused in words while the map runs, and the
// host plays on; so is one who comes to a game with no free place. No one keeps
// the door, and a change of the map leaves nobody behind.
func TestARunningMapRefusesAnotherBuildAndAThirdPlayer(t *testing.T) {
	c := sessionEndCases()[1]
	s := openRulesSession(t, c, [2]string{})
	if err := s.app[0].HeadlessConnectionAnswer(2); err != nil {
		t.Fatal(err)
	}
	s.step(t, "the host alone", func() bool { return s.f[0].live != nil })
	refused := func(what, want string) {
		t.Helper()
		if err := s.app[1].HeadlessConnectionAnswer(1); err != nil {
			t.Fatal(err)
		}
		s.step(t, what, func() bool { return s.app[1].HeadlessMessage() == want })
		if box, open := s.app[1].HeadlessConnection(); !open || len(box.Players) != 0 || s.f[1].live != nil {
			t.Fatalf("%s: the refused player has box %+v (%v)", what, box, open)
		}
	}
	build := s.f[1].runtime.build
	s.f[1].runtime.build = "other"
	refused("another build", (&netGame{f: s.f[1], self: SessionStart{Build: "other"}}).unlike(SessionStart{Build: build}))
	s.f[1].runtime.build = build
	host := s.f[0].live
	at := host.world.Tick()
	s.step(t, "the host plays on", func() bool { return host.world.Tick() > at+20 })
	if host.lockstep.end != SessionPlaying || len(host.world.HumanOwners()) != 1 {
		t.Fatalf("the host's session ended %d with players %v", host.lockstep.end, host.world.HumanOwners())
	}

	// Who never says that he has the map gives the door back after a time.
	wait := netGuestWait
	netGuestWait = time.Second
	defer func() { netGuestWait = wait }()
	_, slot := s.f[0].netSeatSlots()
	knock := func(name string) (*netTransport, SessionStart) {
		t.Helper()
		line, err := joinNet(s.address, netJoinWait)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = line.Close() })
		var st SessionStart
		s.step(t, name+" at the door", func() bool {
			starts := line.takeStarts()
			if len(starts) != 0 {
				st = *starts[0].Start
			}
			return len(starts) != 0
		})
		st.Name = name
		if err := line.Send(TurnPacket{Player: slot, Start: &st}); err != nil {
			t.Fatal(err)
		}
		return line, st
	}
	silent, _ := knock("Silent")
	refused("no free place", s.f[1].Words.Engine.Text("connect.full"))
	s.step(t, "the door given back", func() bool { return silent.Err() != nil })

	// With the seat taken a third player is turned away, and one of the seated
	// player's name waits until the seat is free.
	s.joinRunning(t, "the second player")
	third, _ := knock("Third")
	s.step(t, "the third turned away", func() bool { return third.takePeerEnd(0, slot) == SessionFull })
	again, st := knock("Stored")
	_ = again.Send(TurnPacket{Player: slot, File: &NetMapFile{Name: st.Map, Sum: st.MapSum, Held: true}})
	at = host.world.Tick()
	s.step(t, "the wait at the door", func() bool { return host.world.Tick() > at+20 })
	if end := again.takePeerEnd(0, slot); end != SessionPlaying || again.Err() != nil || len(again.takeFiles()) != 0 {
		t.Fatalf("the player at the door has the end %d (%v)", end, again.Err())
	}
	sessionChangeMap(t, s.f[1], s.app[1])
	s.step(t, "his entry", func() bool { return len(again.takeFiles()) != 0 })
	if n := unitsOf(host.world, slot); n != 1 {
		t.Fatalf("the player has %d units", n)
	}
	_ = again.Close()

	// The host changes the map while the World is on its way to the player:
	// both play the next one.
	if err := s.app[1].HeadlessConnectionAnswer(1); err != nil {
		t.Fatal(err)
	}
	was, old := s.f[1].live, host.lockstep.transport
	for deadline := time.Now().Add(20 * time.Second); host.lockstep.transport == old; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the player was not let in again")
		}
		for _, app := range []*ui.App{s.app[1], s.app[0]} {
			if err := app.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if s.f[1].live != was || host.lockstep.entering != slot || host.lockstep.enterTurn != 0 {
		t.Fatal("setup: the World is not on its way")
	}
	sessionChangeMap(t, s.f[0], s.app[0])
	s.step(t, "the host's choice", func() bool { choice, open := s.app[0].HeadlessMapChoice(); return open && choice.Ready })
	sessionKey(t, s.app[0], "enter")
	s.step(t, "the next map", func() bool {
		// With the World whole he sees the old map a moment before he follows.
		next, his := s.f[0].live, s.f[1].live
		return next != host && his != nil && his != was && his.lockstep.gen == next.lockstep.gen
	})
	tick := max(s.f[0].live.world.Tick(), s.f[1].live.world.Tick()) + 40
	s.play(t, [2]uint64{tick, tick})
	s.sameWorld(t, "the next map")
}
