package game

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/data"
	"againrom/pkg/itemvalue"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func TestRunningMapKeepsNamesInTheGameAlphabet(t *testing.T) {
	m := runningMap{
		Party: []mapload.PartyMember{
			{Name: "\xc8\xe2\xe0\xed", Weapon: &data.Weapon{Name: "\xcc\xe5\xf7"}},
			{Name: "Andr\xe9"},
		},
		IDs: []sim.EntityID{7, 42},
	}
	m.Party[0].Positions = []sim.Position{{Key: "cloak", Slot: 16, Item: sim.PlainItem(eqMaceCode)}}
	b, err := m.pack()
	if err != nil {
		t.Fatal(err)
	}
	got, err := unpackRunningMap(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Party) != len(m.Party) || len(got.IDs) != len(m.IDs) {
		t.Fatal("the guest received an incomplete party")
	}
	for i, p := range got.Party {
		if got.IDs[i] != m.IDs[i] || p.Name != m.Party[i].Name || !sim.SamePositions(p.Positions, m.Party[i].Positions) {
			t.Errorf("guest sees %d %q, want %d %q", got.IDs[i], p.Name, m.IDs[i], m.Party[i].Name)
		}
	}
	if w := got.Party[0].Weapon; w == nil || w.Name != m.Party[0].Weapon.Name {
		t.Errorf("weapon on the guest map: %v", w)
	}
}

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
			r := livePractice(t)
			made := c.front
			c.front = func(t *testing.T) *FrontEnd {
				f := made(t)
				if k == 1 {
					buildings := make(dbCollection, 67)
					buildings[66] = dbEntry{name: "church", params: []int32{2, 2, 0, 100, 0xF, 0xF}}
					f.Table.Buildings = buildings
				}
				if err := f.SetMods(r.Rules, r.Set, false); err != nil {
					t.Fatal(err)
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
			host.pending = append(host.pending, sim.SetHeroSetting(host.localSlot, hero.ID, 0, 30))
			victim, err := host.world.CheatSummon(sim.Entity{Owner: 3, HP: 30000, MaxHP: 30000, Reach: 1, DyingTime: 8, XPValue: 4},
				nil, [sim.EquipSlots]sim.ItemInstance{}, hero.X+1, hero.Y)
			if err != nil {
				t.Fatal(err)
			}
			// The host's sword bears the mark a LOAD leaves on a plain piece.
			loaded := sim.ItemInstance{Code: eqSwordCode, LoadedWord: itemvalue.Bytes(0).WithCodeless()}
			if !host.world.CheatAddItem(hero.ID, sim.ItemStack{ItemInstance: loaded, Count: 1}) {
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
				startOwn := netPlayHero(t, joined, joined.localSlot)
				wantOwn := int32(0)
				if round == 1 {
					wantOwn = 45
				}
				for i, f := range s.f {
					if got := f.live.world.LiveValue(startOwn.ID, 0); got != wantOwn {
						t.Fatalf("round %d: peer %d's hero setting is %d, want %d", round, i, got, wantOwn)
					}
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
				name := host.cheatDisplayPlayerName(joined.localSlot)
				if name != "Stored" {
					t.Fatalf("round %d: the host reads the player's name %q", round, name)
				}
				for _, line := range host.view.MessageLines() {
					words := host.view.Words().Engine
					if round == 0 || line.Text != words.Text("session.net.lost") && line.Text != fmt.Sprintf(words.Text("session.net.returned"), name) {
						t.Fatalf("round %d: unexpected line %q", round, line.Text)
					}
				}
				joined.enqueue(uint32(own.ID), int(own.X)+3, int(own.Y))
				joined.pending = append(joined.pending, sim.SetHeroSetting(joined.localSlot, own.ID, 0, 45))
				s.play(t, [2]uint64{tick + 80, tick + 80})
				s.sameWorld(t, "the player's order")
				for i, f := range s.f {
					rows := f.live.world.LiveSettings()
					if len(rows) != 2 {
						t.Fatalf("round %d: peer %d holds %+v, want the host's row and the player's", round, i, rows)
					}
					want := map[sim.EntityID]int32{hero.ID: 30, own.ID: 45}
					for _, row := range rows {
						if row.Field != 0 || row.Actor != hero.ID && row.Actor != own.ID || want[row.Actor] != row.Value {
							t.Fatalf("round %d: peer %d holds %+v, want the host %d at 30 and the player %d at 45", round, i, rows, hero.ID, own.ID)
						}
						delete(want, row.Actor)
					}
					if len(want) != 0 {
						t.Fatalf("round %d: peer %d misses %v in %+v", round, i, want, rows)
					}
				}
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
	s.f[1].Options.Path = filepath.Join(t.TempDir(), "options.txt")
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
	refused("another build", (&netGame{f: s.f[1], self: SessionStart{Build: "other" + netProtocol}}).unlike(SessionStart{Build: build + netProtocol}))
	s.f[1].runtime.build = build
	host := s.f[0].live
	at := host.world.Tick()
	s.step(t, "the host plays on", func() bool { return host.world.Tick() > at+20 })
	if host.lockstep.end != SessionPlaying || len(host.world.HumanOwners()) != 1 {
		t.Fatalf("the host's session ended %d with players %v", host.lockstep.end, host.world.HumanOwners())
	}

	// Who never says that he has the map gives the door back after a time; the
	// same wait bounds the silence of the real player who comes in, so it stays
	// long enough for him on a loaded machine, and the host runs many turns in
	// it.
	wait := netGuestWait
	netGuestWait = 300 * time.Millisecond
	defer func() { netGuestWait = wait }()
	slot := sessionSeats()[1]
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
		if name == "Stored" {
			f := s.f[1]
			g, err := f.newNetGame(sessionFile{store: CharacterStore{Dir: filepath.Dir(s.dir[1])}, row: f.files().characters, name: c.file}, false)
			if err != nil {
				t.Fatal(err)
			}
			st.Identity, st.Character = g.self.Identity, g.self.Character
		}
		st.Name = name
		if err := line.Send(TurnPacket{Player: slot, Start: &st}); err != nil {
			t.Fatal(err)
		}
		return line, st
	}
	computer, _ := knock("Self")
	s.step(t, "the map player's name refused", func() bool { return computer.takePeerEnd(0, slot) == SessionNameTaken })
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

func (s *rulesSession) loseGuest(t *testing.T) {
	t.Helper()
	host, guest := s.f[0].live, s.f[1].live
	_ = guest.lockstep.transport.Close()
	s.step(t, "the broken line", func() bool {
		if s.app[1].HeadlessNoticeOpen() {
			sessionKey(t, s.app[1], "enter")
		}
		_, open := s.app[1].HeadlessConnection()
		return open && host.world.PlayerDisconnected(guest.localSlot)
	})
}

func TestReturningGuestKeepsGainsFromAnotherHost(t *testing.T) {
	for _, c := range sessionEndCases() {
		t.Run(c.name, func(t *testing.T) {
			guestVisitsAnotherHost(t, c, false, false)
		})
	}
}

func TestReturningGuestKeepsGainsAfterALostLine(t *testing.T) {
	for _, c := range sessionEndCases() {
		t.Run(c.name+"/standing", func(t *testing.T) {
			guestVisitsAnotherHost(t, c, true, false)
		})
		t.Run(c.name+"/fallen", func(t *testing.T) {
			guestVisitsAnotherHost(t, c, true, true)
		})
	}
}

func guestVisitsAnotherHost(t *testing.T, c sessionCase, cut, fallen bool) {
	t.Helper()
	front := c.front
	c.front = func(t *testing.T) *FrontEnd {
		f := front(t)
		f.SetRandomLaunch(11, true, false)
		return f
	}
	a := newRulesSession(t, c, [2]string{})
	a.turns(t, 3)
	b := openRulesSession(t, c, [2]string{})
	guest, app := a.f[1], a.app[1]
	slot := guest.live.localSlot
	readStart := func() SessionStart {
		t.Helper()
		row := guest.files().characters
		list, _, err := listCharacters(a.dir[1], row)
		if err != nil || len(list) != 1 {
			t.Fatalf("guest files %v, %v", list, err)
		}
		game, err := guest.newNetGame(sessionFile{store: CharacterStore{Dir: filepath.Dir(a.dir[1])}, row: row, name: list[0].File}, false)
		if err != nil {
			t.Fatal(err)
		}
		return game.self
	}
	leave := func(s *rulesSession) SessionStart {
		t.Helper()
		host := s.f[0].live
		sessionExit(t, guest, app)
		s.step(t, "guest leaves", func() bool {
			return host.world.PlayerLeft(slot) && !slices.Contains(host.lockstep.players, slot)
		})
		return readStart()
	}
	enter := func(s *rulesSession) {
		t.Helper()
		app.OpenCharacters()
		sessionKey(t, app, "enter", "enter")
		box, _ := app.HeadlessConnection()
		for range len(box.Field) {
			if err := app.HeadlessType("", true); err != nil {
				t.Fatal(err)
			}
		}
		if err := app.HeadlessType(s.address, false); err != nil {
			t.Fatal(err)
		}
		sessionKey(t, app, "enter")
		s.joinRunning(t, "guest enters "+s.address)
		tick := max(s.f[0].live.world.Tick(), guest.live.world.Tick())
		s.play(t, [2]uint64{tick, tick})
		s.sameWorld(t, "entry")
		s.turns(t, 3)
	}
	var first SessionStart
	var old sim.Entity
	if cut {
		a.loseGuest(t)
		first = readStart()
		host := a.f[0].live
		old = netPlayHero(t, host, slot)
		if err := host.world.HeadlessPlace(old.ID, 64, 64); err != nil {
			t.Fatal(err)
		}
		old = netPlayHero(t, host, slot)
		if fallen {
			fellAbsentHero(t, host, slot)
		} else {
			ally := sim.Entity{Owner: slot, HP: 100, MaxHP: 100, Reach: 1, DyingTime: 8}
			if _, err := host.world.CheatSummon(ally, nil, [sim.EquipSlots]sim.ItemInstance{}, old.X+1, old.Y); err != nil {
				t.Fatal(err)
			}
		}
		host.mission.returnCells = map[uint32]mapload.Cell{slot: {X: 26, Y: 26}}
		if !host.world.CheatAddGold(slot, 71) {
			t.Fatal("the absent guest could not gain gold")
		}
	} else {
		first = leave(a)
	}
	if err := b.app[0].HeadlessConnectionAnswer(2); err != nil {
		t.Fatal(err)
	}
	b.step(t, "second host alone", func() bool { return b.f[0].live != nil })
	b.f[1], b.app[1] = guest, app
	enter(b)
	gold := guest.live.world.Purse(slot) + 1000
	for _, f := range b.f {
		w := f.live.world
		id := netPlayHero(t, f.live, slot).ID
		if !w.CheatAddGold(slot, 1000) || !w.CheatAddItem(id, sim.StackItem(sim.PlainItem(eqSwordCode), 1)) ||
			len(w.GiveExperience(id, 40, data.SkillBlade)) == 0 {
			t.Fatal("the guest did not gain gold, a sword and experience")
		}
	}
	b.turns(t, 3)
	xp := netPlayHero(t, guest.live, slot).SkillXP[data.SkillBlade]
	second := leave(b)
	if first.Identity != second.Identity || first.LastHost == 0 || second.LastHost == 0 || first.LastHost == second.LastHost {
		t.Fatalf("guest and host after A %d/%d, after B %d/%d", first.Identity, first.LastHost, second.Identity, second.LastHost)
	}
	if cut && !a.f[0].live.world.PlayerDisconnected(slot) {
		t.Fatal("the guest lost his place before returning to A")
	}
	enter(a)
	for _, f := range a.f {
		hero := netPlayHero(t, f.live, slot)
		if cut {
			w := f.live.world
			if _, present := w.Entity(old.ID); present || unitsOf(w, slot) != 1 || w.PlayerLeaving(slot) {
				t.Fatalf("old hero %d present %v, units %d, leaving %v", old.ID, present, unitsOf(w, slot), w.PlayerLeaving(slot))
			}
			if !fallen && (hero.X != old.X || hero.Y != old.Y) {
				t.Fatalf("returned at %d,%d, want %d,%d", hero.X, hero.Y, old.X, old.Y)
			}
			if _, kept := f.live.mission.returnCells[slot]; kept {
				t.Fatal("the replacement kept the old shop cell")
			}
		}
		pack, _ := f.live.world.Carried(hero.ID)
		if f.live.world.Purse(slot) != gold || hero.SkillXP[data.SkillBlade] != xp || !slices.Contains(pack, uint16(eqSwordCode)) {
			t.Fatalf("back at A: gold %d, experience %v, pack %v, want %d, %d and a sword", f.live.world.Purse(slot), hero.SkillXP, pack, gold, xp)
		}
	}
	last := leave(a)
	ch, err := guest.decodeCharacter(guest.files().characters, last.Character)
	if err != nil {
		t.Fatal(err)
	}
	if last.Identity != first.Identity || last.LastHost != first.LastHost || ch.purse != int64(gold) || ch.skillXP[data.SkillBlade] != xp || ch.items == nil ||
		!slices.ContainsFunc(ch.items.carried, func(i sim.ItemStack) bool { return i.Code == eqSwordCode && i.Count > 0 }) {
		t.Fatalf("file after A: host %d, gold %d, experience %v, items %+v", last.LastHost, ch.purse, ch.skillXP, ch.items)
	}

	if cut {
		return
	}
	line, err := joinNet(b.address, netJoinWait)
	if err != nil {
		t.Fatal(err)
	}
	defer line.Close()
	if err := line.Send(TurnPacket{Player: slot, Start: &first}); err != nil {
		t.Fatal(err)
	}
	host := b.f[0].live
	b.step(t, "the unchanged file B received from A", func() bool {
		for _, p := range line.takeStarts() {
			held := NetMapFile{Name: p.Start.Map, Sum: p.Start.MapSum, Choice: p.Start.Choice, Held: true}
			if err := line.Send(TurnPacket{Player: slot, File: &held}); err != nil {
				t.Fatal(err)
			}
		}
		return !host.world.PlayerLeft(slot)
	})
	if got := host.world.Purse(slot); got != gold {
		t.Fatalf("B replaced the removal record with the unchanged file: gold %d, want %d", got, gold)
	}
}

func TestBrokenLineReturnsTheStandingParty(t *testing.T) {
	for _, readyFirst := range []bool{false, true} {
		c := runeCase([2]sim.CellPoint{{X: 16, Y: 16}, {X: 34, Y: 16}})
		made := c.front
		c.front = func(t *testing.T) *FrontEnd {
			f := made(t)
			f.Font = resolved(missionFont(), nil) // the notice of the lost line
			return f
		}
		s := newRulesSession(t, c, [2]string{"[Settings]\r\nGameType=TEAMPLAY\r\n", ""})
		host := s.f[0].live
		if readyFirst {
			host.chatCommand("#ready")
			s.turns(t, 8)
		}
		if !host.world.AwaitsReady() {
			t.Fatal("the runes did not wait for both players")
		}
		s.loseGuest(t)
		if !readyFirst {
			host.chatCommand("#ready")
			for turn := range 8 {
				lockstepTurnWithin(t, host, turn)
			}
		}
		if host.world.AwaitsReady() {
			t.Fatalf("the runes waited for the lost player, host ready first %v", readyFirst)
		}
	}
	for _, c := range visitCases() {
		t.Run(c.name, func(t *testing.T) {
			made := c.front
			c.front = func(t *testing.T) *FrontEnd {
				f := made(t)
				f.Options.Path = filepath.Join(t.TempDir(), "options.txt")
				return f
			}
			s := newRulesSession(t, c, [2]string{})
			s.turns(t, 3)
			host, guest := s.f[0].live, s.f[1].live
			slot := guest.localSlot
			id := netPlayHero(t, guest, slot).ID
			f := s.f[1]
			row := f.files().characters
			file := sessionFile{store: CharacterStore{Dir: filepath.Dir(s.dir[1])}, row: row, name: c.file}
			first, err := f.newNetGame(file, false)
			if err != nil {
				t.Fatal(err)
			}
			d := sim.RaisedDialogue{Event: 5000, Raised: uint32(host.world.Tick()), Who: slot}
			for _, mw := range []*mapWorld{host, guest} {
				form, err := mw.world.MarshalBinary()
				if err != nil {
					t.Fatal(err)
				}
				m := runningMap{world: form, Words: mw.world.SessionWords(), Hash: mw.world.Hash(),
					Party: mw.mission.party, IDs: mw.mission.ids}
				m.Words.Dialogues = []sim.RaisedDialogue{d}
				if err := m.restore(mw.world, mw.mission.table); err != nil {
					t.Fatal(err)
				}
			}
			guest.useStructure(uint32(id), uint32(guest.world.Structures()[0].ID))
			for turns := 0; !netPlayHero(t, host, slot).OffMap; turns++ {
				if turns > 1000 {
					t.Fatal("the hero never reached the shop")
				}
				s.turns(t, 1)
			}
			s.step(t, "the guest in the shop", s.f[1].townUI.MissionShopOpen)
			s.loseGuest(t)
			if now, ok := host.world.RaisedDialogue(d.Event, d.Raised); !ok || now.Who != 0 || now.Taken != 0 {
				t.Fatalf("the lost player still owns the question: %+v", now)
			}
			here := netPlayHero(t, host, slot)
			if !host.lockstep.alone() || here.ID != id || here.OffMap {
				t.Fatalf("the missing guest left %+v", here)
			}
			count := func(key string, args ...any) int {
				line := fmt.Sprintf(host.view.Words().Engine.Text(key), args...)
				n := 0
				for _, l := range host.view.MessageLines() {
					if l.Text == line {
						n++
					}
				}
				return n
			}
			if count("session.net.lost") != 1 {
				t.Fatalf("loss lines %v", host.view.MessageLines())
			}

			list, _, err := listCharacters(s.dir[1], row)
			if err != nil || len(list) != 1 {
				t.Fatalf("guest character files %v, %v", list, err)
			}
			file.name = list[0].File
			g, err := f.newNetGame(file, false)
			if err != nil {
				t.Fatal(err)
			}
			if first.self.Identity == 0 || first.self.Identity != g.self.Identity {
				t.Fatal("the character changed identity on disk")
			}
			legacy := file
			legacy.identities = map[string]string{}
			var reader FrontEnd
			reader.netIdentity(legacy, g.self.Character, g.self.Identity, g.self.LastHost)
			for key, value := range legacy.identities {
				legacy.identities[key] = value[:strings.LastIndexByte(value, ' ')]
			}
			if id, last := reader.netIdentity(legacy, g.self.Character, 0, 0); id != g.self.Identity || last != 0 {
				t.Fatalf("old profile gave guest %d and host %d", id, last)
			}
			for _, want := range []SessionEnd{SessionFull, SessionRefused} {
				line, err := joinNet(s.address, netJoinWait)
				if err != nil {
					t.Fatal(err)
				}
				start := g.self
				start.Identity ^= 1
				if want == SessionFull {
					start.Name = "Another"
				}
				if err := line.Send(TurnPacket{Player: slot, Start: &start}); err != nil {
					t.Fatal(err)
				}
				s.step(t, "another character at the door", func() bool {
					return line.takePeerEnd(0, slot) == want
				})
				_ = line.Close()
			}
			ally, err := host.world.CheatSummon(sim.Entity{Owner: slot, HP: 100, MaxHP: 100, Reach: 1, DyingTime: 8},
				nil, [sim.EquipSlots]sim.ItemInstance{}, here.X+1, here.Y)
			if err != nil {
				t.Fatal(err)
			}
			if !host.world.CheatAddGold(slot, 71) {
				t.Fatal("the purse was refused")
			}
			gold := host.world.Purse(slot)
			level := f.Maps[0].Word74
			if f.files().multiplayerMaps.mapLevel(4) != 0 {
				f.Maps[0].Word74 = 4
				if _, err := f.newMapSession(file, c.mapAt); err == nil {
					t.Fatal("the map must refuse this character on a fresh entry")
				}
			}
			s.joinRunning(t, "the same character")
			if count("session.net.returned", host.cheatDisplayPlayerName(slot)) != 1 {
				t.Fatalf("return lines %v", host.view.MessageLines())
			}
			s.turns(t, 20)
			for _, f := range s.f {
				w := f.live.world
				hero := netPlayHero(t, f.live, slot)
				if now, ok := w.RaisedDialogue(d.Event, d.Raised); !ok || now.Who != 0 || now.Taken != 0 {
					t.Fatalf("the question changed hands on return: %+v", now)
				}
				other, ok := w.Entity(ally)
				if w.PlayerLeaving(slot) || hero.ID != id || hero.X != here.X || hero.Y != here.Y ||
					!ok || other.Owner != slot || unitsOf(w, slot) != 2 || w.Purse(slot) != gold {
					t.Fatalf("on return: hero %+v, ally %+v, gold %d", hero, other, w.Purse(slot))
				}
			}
			s.loseGuest(t)
			f.Maps[0].Word74 = level
			if !host.world.CheatAddGold(slot, 71) {
				t.Fatal("the absent guest could not gain gold")
			}
			gold = host.world.Purse(slot)
			if !host.removable(slot) {
				t.Fatal("the host cannot dismiss the lost player")
			}
			host.disconnect(slot)
			for turn := 0; !host.world.PlayerLeft(slot); turn++ {
				if turn > 32 {
					t.Fatal("dismissal kept the lost player's extension")
				}
				lockstepTurnWithin(t, host, turn)
			}
			s.joinRunning(t, "the guest after removal")
			s.turns(t, 3)
			if got := f.live.world.Purse(slot); got != gold {
				t.Fatalf("purse after removal %d, want %d", got, gold)
			}
		})
	}
}
