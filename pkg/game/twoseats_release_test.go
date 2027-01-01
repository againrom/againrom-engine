package game

import (
	"fmt"
	"reflect"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// seatPair is one campaign mission played by two engines as one player, each holding one seat of the turn schedule.
type seatPair struct {
	f     [2]*FrontEnd
	app   [2]*ui.App
	turns int
}

// seatSchedules seats both engines; characters are the guest's by key.
func seatSchedules(t *testing.T, p *seatPair, guest ...string) {
	t.Helper()
	h := p.f[0].live.world.Hash()
	if other := p.f[1].live.world.Hash(); h != other {
		t.Fatalf("initial hashes differ: %#x vs %#x", h, other)
	}
	bus := NewLoopbackTransport([]uint32{hostSeat, guestSeat})
	for i, seat := range []uint32{hostSeat, guestSeat} {
		table := &seatTable{}
		for _, key := range guest {
			table.take(SeatChange{Character: key, Seat: guestSeat})
		}
		must(t, p.f[i].live.attachSeats(seat, table, bus.Endpoint(seat)))
		if got := p.f[i].live.world.Hash(); got != h {
			t.Fatalf("taking a seat changed the World of a campaign: %#x, was %#x", got, h)
		}
	}
}

func (p *seatPair) both(do func(mw *mapWorld)) {
	do(p.f[0].live)
	do(p.f[1].live)
}

func cell(t *testing.T, mw *mapWorld, id sim.EntityID) sim.Entity {
	t.Helper()
	e, ok := mw.entity(id)
	if !ok {
		t.Fatalf("entity %d missing", id)
	}
	return e
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (p *seatPair) place(t *testing.T, id sim.EntityID, x, y int32) {
	t.Helper()
	p.both(func(mw *mapWorld) { must(t, mw.world.HeadlessPlace(id, x, y)) })
}

func (p *seatPair) kill(t *testing.T, id sim.EntityID) {
	t.Helper()
	p.both(func(mw *mapWorld) { must(t, mw.world.HeadlessKill(id)) })
}

func (p *seatPair) noticeKind(i int) (ui.NoticeKind, bool) {
	_, kind, open := p.f[i].LiveNotice()
	return kind, open
}

// turn plays one turn on both engines through their real windows.
func (p *seatPair) turn(t *testing.T) bool {
	t.Helper()
	var start [2]uint64
	for i := range p.f {
		start[i] = p.f[i].live.world.Tick()
	}
	var done, ended [2]bool
	for step := 0; step < 400; step++ {
		live := false
		for i := range p.f {
			if done[i] {
				continue
			}
			live = true
			if kind, open := p.noticeKind(i); open {
				if kind != ui.NoticeDialogue {
					ended[i], done[i] = true, true
					continue
				}
				must(t, p.app[i].HeadlessActivate("notice"))
			}
			must(t, p.app[i].HeadlessStep())
			if p.f[i].live.world.Tick() > start[i] {
				done[i] = true
			}
		}
		if !live || done[0] && done[1] {
			break
		}
	}
	if !done[0] || !done[1] {
		t.Fatalf("turn %d: 400 steps advanced nothing (ticks %d, %d, ended %v)",
			p.turns, p.f[0].live.world.Tick(), p.f[1].live.world.Tick(), ended)
	}
	t0, t1 := p.f[0].live.world.Tick(), p.f[1].live.world.Tick()
	if ended[0] != ended[1] && t0 == t1 {
		t.Fatalf("turn %d: outcome notice open on one engine only at tick %d: %v", p.turns, t0, ended)
	}
	if t0 > start[0] && t1 > start[1] {
		if t0 != t1 || p.f[0].live.world.Hash() != p.f[1].live.world.Hash() {
			p.parted(t)
		}
		p.turns++
	}
	k0, o0 := p.noticeKind(0)
	k1, o1 := p.noticeKind(1)
	n0, n1 := o0 && k0 != ui.NoticeDialogue, o1 && k1 != ui.NoticeDialogue
	if n0 != n1 && t0 == t1 {
		t.Fatalf("turn %d: outcome notice open on one engine only (%v, %v) at tick %d", p.turns, n0, n1, t0)
	}
	return !(n0 && n1) && !ended[0] && !ended[1]
}

func (p *seatPair) parted(t *testing.T) {
	t.Helper()
	a, _ := p.f[0].live.world.MarshalBinary()
	b, _ := p.f[1].live.world.MarshalBinary()
	first, diff := -1, 0
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			if first < 0 {
				first = i
			}
			diff++
		}
	}
	if first < 0 && len(a) != len(b) {
		first = min(len(a), len(b))
	}
	if len(a) != len(b) {
		diff += max(len(a), len(b)) - min(len(a), len(b))
	}
	e0, e1 := p.f[0].live.world.Entities(), p.f[1].live.world.Entities()
	var shown []string
	for i := 0; i < len(e0) && i < len(e1) && len(shown) < 5; i++ {
		if !reflect.DeepEqual(e0[i], e1[i]) {
			shown = append(shown, fmt.Sprintf("index %d: %+v != %+v", i, e0[i], e1[i]))
		}
	}
	t.Fatalf("seats parted on turn %d at tick %d: hashes %#x and %#x, byte lengths %d and %d, first differing byte %d, %d differing bytes, entity differences %v",
		p.turns, p.f[0].live.world.Tick(), p.f[0].live.world.Hash(), p.f[1].live.world.Hash(),
		len(a), len(b), first, diff, shown)
}

func (p *seatPair) play(t *testing.T, n int) bool {
	t.Helper()
	for i := 0; i < n; i++ {
		if !p.turn(t) {
			return false
		}
	}
	return true
}

func (p *seatPair) until(t *testing.T, n int, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < n && !ok(); i++ {
		if !p.play(t, 1) {
			break
		}
	}
	if !ok() {
		t.Fatalf("%s not reached in %d turns at tick %d", what, n, p.f[0].live.world.Tick())
	}
}

func (p *seatPair) untilEnd(t *testing.T, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		if !p.play(t, 1) {
			return
		}
	}
	t.Fatalf("mission still running after %d turns at tick %d", n, p.f[0].live.world.Tick())
}

func openSeatPair(t *testing.T, open func(t *testing.T) (*FrontEnd, *ui.App), guest ...string) *seatPair {
	t.Helper()
	var p seatPair
	for i := range p.f {
		p.f[i], p.app[i] = open(t)
	}
	seatSchedules(t, &p, guest...)
	return &p
}

// seatMission opens campaign mission the way openCampaignMission does, keeping the app.
func seatMission(mission int) func(t *testing.T) (*FrontEnd, *ui.App) {
	return func(t *testing.T) (*FrontEnd, *ui.App) {
		t.Helper()
		f := releaseFront(t)
		f.SetDeterministicFrames(true)
		prepareAcceptedCampaignMission(t, f, mission)
		a := f.App("seat mission")
		must(t, a.OpenMission(f.MissionOpenerWith(mission, f.NextParty())))
		return f, a
	}
}

func seatBetrayal(t *testing.T) (*seatPair, *betrayal130) {
	t.Helper()
	var x *betrayal130
	p := openSeatPair(t, func(t *testing.T) (*FrontEnd, *ui.App) {
		x = startBetrayal130(t, false)
		return x.f, x.app
	}, companionKey(22))
	return p, x
}

func TestReleaseTwoSeatsPlayOneCampaignMission(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	t.Run("companion leaves and the mission is won", func(t *testing.T) {
		p, x := seatBetrayal(t)
		p.f[0].live.switchInventorySubject(uint32(x.hero))
		p.f[1].live.switchInventorySubject(uint32(x.companion))
		h := cell(t, p.f[0].live, x.hero)
		c := cell(t, p.f[0].live, x.companion)
		p.f[0].live.enqueue(uint32(x.hero), int(h.X)+4, int(h.Y))
		p.f[1].live.enqueue(uint32(x.companion), int(h.X), int(h.Y))
		if !p.play(t, 24) {
			t.Fatal("mission ended before the opening orders ran")
		}
		for i := range p.f {
			if eh := cell(t, p.f[i].live, x.hero); eh.X == h.X && eh.Y == h.Y {
				t.Fatalf("engine %d hero is still at its start cell (%d,%d)", i, h.X, h.Y)
			}
			if ec := cell(t, p.f[i].live, x.companion); ec.X == c.X && ec.Y == c.Y {
				t.Fatalf("engine %d companion is still at its start cell (%d,%d)", i, c.X, c.Y)
			}
		}
		v := cell(t, p.f[0].live, x.veglud)
		p.place(t, x.companion, v.X+1, v.Y)
		if !p.play(t, 24) {
			t.Fatal("mission ended before the authored transfer")
		}
		for i := range p.f {
			if e := cell(t, p.f[i].live, x.companion); e.Owner != 8 {
				t.Fatalf("engine %d companion owner %d, want 8", i, e.Owner)
			}
		}
		p.kill(t, x.breeder)
		if !p.play(t, 8) {
			t.Fatal("mission ended after the breeder died")
		}
		back := cell(t, p.f[0].live, x.hero)
		v = cell(t, p.f[0].live, x.veglud)
		p.place(t, x.hero, v.X-1, v.Y-1)
		p.until(t, 32, "betrayal state 5", func() bool {
			return p.f[0].live.world.ScriptRegister(50) == 5 && p.f[1].live.world.ScriptRegister(50) == 5
		})
		p.place(t, x.hero, back.X, back.Y)
		p.until(t, 32, "hostility of 8 to 1", func() bool {
			return p.f[0].live.world.Relations().Hostile(8, 1) && p.f[1].live.world.Relations().Hostile(8, 1)
		})
		p.both(func(mw *mapWorld) {
			_, err := mw.world.HeadlessKillPlayer(8)
			must(t, err)
		})
		p.untilEnd(t, 100)
		for i := range p.f {
			if got := p.f[i].live.world.Outcome(); got != sim.OutcomeWon {
				t.Fatalf("engine %d world outcome %d, want won", i, got)
			}
			if kind, open := p.noticeKind(i); !open || kind != ui.NoticeSuccess {
				t.Fatalf("engine %d notice %v/%d, want success", i, open, kind)
			}
		}
		t.Logf("turns compared: %d", p.turns)
	})
	t.Run("the hero's death loses", func(t *testing.T) {
		p, x := seatBetrayal(t)
		if !p.play(t, 12) {
			t.Fatal("mission ended before the hero was killed")
		}
		c := cell(t, p.f[1].live, x.companion)
		p.f[1].live.enqueue(uint32(x.companion), int(c.X), int(c.Y)+4)
		p.kill(t, x.hero)
		p.untilEnd(t, 32)
		for i := range p.f {
			if got := p.f[i].live.mission.outcome; got != sim.OutcomeLost {
				t.Fatalf("engine %d mission outcome %d, want lost", i, got)
			}
			if kind, open := p.noticeKind(i); !open || kind != ui.NoticeFailure {
				t.Fatalf("engine %d notice %v/%d, want failure", i, open, kind)
			}
		}
		t.Logf("turns compared: %d", p.turns)
	})
	t.Run("units join and fight", func(t *testing.T) {
		p := openSeatPair(t, seatMission(70))
		mw := p.f[0].live
		hero := mapload.PartyEntity(mw.mission.state.Map, 0)
		refs := mapload.ScriptUnits(mw.mission.state.Map, mw.mission.party)
		p.place(t, hero, 38, 108)
		p.play(t, 12)
		for _, u := range []uint16{47, 48} {
			mw.giveSeat(SeatChange{Entity: refs[u], Seat: guestSeat})
		}
		p.play(t, 4)
		for _, u := range []uint16{47, 48, 129} {
			id, ok := refs[u]
			if !ok {
				t.Fatalf("script unit %d is not in mission 70", u)
			}
			for i := range p.f {
				if e := cell(t, p.f[i].live, id); e.Owner != sim.SelfSlot {
					t.Fatalf("engine %d script unit %d owner %d, want %d", i, u, e.Owner, sim.SelfSlot)
				}
			}
		}
		monk, ok := refs[135]
		if !ok {
			t.Fatal("script unit 135 is not in mission 70")
		}
		for i := range p.f {
			for id, want := range map[sim.EntityID]uint32{hero: hostSeat, refs[47]: guestSeat, refs[48]: guestSeat, refs[129]: hostSeat} {
				if got := p.f[i].live.seatOf(id); got != want {
					t.Fatalf("engine %d holds unit %d for seat %d, want %d", i, id, got, want)
				}
			}
		}
		p.place(t, monk, 43, 83)
		r47 := cell(t, p.f[1].live, refs[47])
		p.f[1].live.enqueue(uint32(refs[47]), int(r47.X)+2, int(r47.Y))
		p.f[1].live.strike(uint32(refs[48]), uint32(monk))
		p.f[0].live.strike(uint32(hero), uint32(monk))
		p.play(t, 150)
		living := 0
		for _, e := range p.f[0].live.world.Entities() {
			if e.Living() {
				living++
			}
		}
		t.Logf("turns compared: %d, ticks %d, living entities %d", p.turns, p.f[0].live.world.Tick(), living)
	})
	t.Run("a seat orders its own units alone", func(t *testing.T) {
		p, x := seatBetrayal(t)
		p.f[0].live.switchInventorySubject(uint32(x.hero))
		p.f[1].live.switchInventorySubject(uint32(x.companion))
		p.play(t, 4)
		mw := p.f[0].live
		h, c := cell(t, mw, x.hero), cell(t, mw, x.companion)
		worn := func(id sim.EntityID) (n int) {
			w, _ := mw.world.EquippedItems(id)
			for _, it := range w {
				if !it.Empty() {
					n++
				}
			}
			return n
		}
		order := func(engine int, cmds ...sim.Command) {
			for _, c := range cmds {
				p.f[engine].live.pending = append(p.f[engine].live.pending, c)
			}
		}
		heroWorn, companionWorn := worn(x.hero), worn(x.companion)
		if heroWorn == 0 || companionWorn < 3 {
			t.Fatalf("the party wears %d and %d things", heroWorn, companionWorn)
		}
		order(0, sim.Unequip(x.companion, 1), sim.GroupMoveTo(x.companion, sim.CellPoint{X: h.X, Y: h.Y}, 1))
		order(1, sim.Unequip(x.hero, 1), sim.GroupMoveTo(x.hero, sim.CellPoint{X: c.X, Y: c.Y}, 1), sim.CastAt(x.hero, 1, sim.CellPoint{X: c.X, Y: c.Y}))
		p.play(t, 8)
		if eh, ec := cell(t, mw, x.hero), cell(t, mw, x.companion); eh.X != h.X || eh.Y != h.Y || ec.X != c.X || ec.Y != c.Y {
			t.Fatalf("an order of the other seat moved a unit: hero (%d,%d), companion (%d,%d)", eh.X, eh.Y, ec.X, ec.Y)
		}
		if worn(x.hero) != heroWorn || worn(x.companion) != companionWorn {
			t.Fatal("an order of the other seat undressed a unit")
		}

		// A cheat writes one machine's World: two seats have none.
		purse := mw.world.Balance(sim.SelfSlot)
		for i := range p.f {
			p.f[i].live.cheats.privilege[sim.SelfSlot] = 255
			p.f[i].live.chatCommand("#create 1000 Gold")
			if p.f[i].live.cheatsUnlocked() || p.f[i].live.world.Balance(sim.SelfSlot) != purse {
				t.Fatalf("engine %d cheats", i)
			}
		}

		// The host's window shows the hero, the guest's the companion.
		pack, _ := mw.world.CarriedStacks(x.companion)
		order(1, sim.Unequip(x.companion, 1))
		p.play(t, 4)
		if got := worn(x.companion); got != companionWorn-1 {
			t.Fatalf("the companion wears %d things, want %d", got, companionWorn-1)
		}
		order(1, sim.Equip(x.companion, sim.ItemSlot(len(pack)), 1))
		p.play(t, 4)
		if got := worn(x.companion); got != companionWorn {
			t.Fatalf("the companion wears %d things, want %d", got, companionWorn)
		}
		order(1, sim.DropWorn(x.companion, 7, sim.CellPoint{X: c.X, Y: c.Y}))
		p.play(t, 4)
		if got := worn(x.companion); got != companionWorn-1 {
			t.Fatalf("the companion wears %d things, want %d", got, companionWorn-1)
		}

		// A final death takes his things with no order naming him.
		p.kill(t, x.companion)
		p.play(t, 20)
		if got := worn(x.companion); got != 0 {
			t.Fatalf("the dead companion wears %d things", got)
		}
		t.Logf("turns compared: %d", p.turns)
	})
	t.Run("a loaded mission goes on, a seat saves it and leaves", func(t *testing.T) {
		first, app := seatMission(70)(t)
		must(t, first.live.world.HeadlessPlace(first.live.mission.ids[0], 38, 108))
		for first.live.world.Tick() < 48 {
			if _, _, open := first.LiveNotice(); open {
				must(t, app.HeadlessActivate("notice"))
			}
			must(t, app.HeadlessStep())
		}
		raw := baseDumpSAV(t, first, true)
		p := openSeatPair(t, func(t *testing.T) (*FrontEnd, *ui.App) {
			f := releaseFront(t)
			f.SetDeterministicFrames(true)
			open, town, err := f.RestoreOriginal(raw)
			if err != nil || town {
				t.Fatal("LOAD", town, err)
			}
			a := f.App("loaded seat mission")
			must(t, a.OpenMission(open))
			return f, a
		})
		p.play(t, 8)
		mw := p.f[0].live
		var joined []sim.EntityID
		for _, e := range mw.world.Entities() {
			if e.Owner == sim.SelfSlot && mw.missionPartyMember(e.ID) == nil {
				joined = append(joined, e.ID)
				p.f[0].live.enqueue(uint32(e.ID), int(e.X)+3, int(e.Y))
			}
		}
		if len(joined) == 0 {
			t.Fatal("no joined unit came back with the LOAD")
		}
		p.play(t, 20)
		must(t, p.f[1].captureSave(captureCommitted, true, func(Snapshot, string) error { return nil }))
		if p.f[1].live.world.Hash() != mw.world.Hash() {
			t.Fatal("a SAVE changed the live World of its seat")
		}
		lent := joined[0]
		mw.giveSeat(SeatChange{Entity: lent, Seat: guestSeat})
		p.play(t, 20)
		if got := mw.seatOf(lent); got != guestSeat {
			t.Fatalf("the unit given to the guest is held by seat %d", got)
		}
		units := len(mw.world.Entities())

		// The guest goes: his unit stays and takes the host's orders.
		p.f[1].live.lockstep.finish(SessionLeft)
		stood, ordered := cell(t, mw, lent), false
		for i, to := 0, mw.world.Tick()+120; mw.world.Tick() < to; i++ {
			if !ordered && mw.seatOf(lent) == hostSeat {
				ordered = true
				mw.enqueue(uint32(lent), int(stood.X)-3, int(stood.Y))
			}
			if i == 4000 {
				t.Fatal("the host's turns stand after the guest's leave")
			}
			if _, kind, open := p.f[0].LiveNotice(); open {
				if kind != ui.NoticeDialogue {
					t.Fatal("the guest's leave ended the host's mission")
				}
				must(t, p.app[0].HeadlessActivate("notice"))
			}
			must(t, p.app[0].HeadlessStep())
			if mw.lockstep.end != SessionPlaying {
				t.Fatal("the guest's leave ended the host's turns")
			}
		}
		if got := len(mw.world.Entities()); got != units {
			t.Fatalf("%d units after the guest's leave, want %d", got, units)
		}
		if e := cell(t, mw, lent); e.Owner != sim.SelfSlot || mw.seatOf(lent) != hostSeat || e.X == stood.X && e.Y == stood.Y {
			t.Fatalf("the guest's unit is player %d's at (%d,%d), held by seat %d", e.Owner, e.X, e.Y, mw.seatOf(lent))
		}
		t.Logf("turns compared: %d", p.turns)
	})
}
