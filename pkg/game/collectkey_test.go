package game

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func collectKeyMission(t *testing.T, dx int32) (*FrontEnd, *ui.App, sim.Entity, int32, int32) {
	t.Helper()
	f, app, screen, _ := secondBagFront(t, nil)
	secondBagEnter(t, f, app, screen)
	w := f.live.world
	hero := w.EntityView()[0]
	for _, e := range w.EntityView() {
		if e.Owner == sim.SelfSlot && sim.InPersistBand(e.TypeID) {
			hero = e
			break
		}
	}
	if hero.ScanRange < 2 {
		t.Fatalf("fixture scan range %d, need at least 2", hero.ScanRange)
	}
	x, y := hero.X+dx, hero.Y
	w.SetPurse(sim.SelfSlot, 100)
	f.live.pending = append(f.live.pending, sim.DropGold(sim.SelfSlot, 17, sim.CellPoint{X: x, Y: y}))
	f.live.tick()
	if sacks := w.Sacks(); len(sacks) != 1 || sacks[0].X != x || sacks[0].Y != y {
		t.Fatalf("fixture drop at (%d,%d): %+v", x, y, sacks)
	}
	if err := app.HeadlessSelectEntity(uint32(hero.ID)); err != nil {
		t.Fatal(err)
	}
	return f, app, hero, x, y
}

func TestSecondGamePickupKeySeeksASackAwayFromTheHero(t *testing.T) {
	for _, dx := range []int32{0, 2} {
		f, app, hero, x, y := collectKeyMission(t, dx)
		w := f.live.world
		before := w.Purse(sim.SelfSlot)
		if err := app.HeadlessKey("p"); err != nil {
			t.Fatal(err)
		}
		for n := 0; n < 120 && len(w.Sacks()) != 0; n++ {
			f.live.tick()
		}
		after, _ := w.Entity(hero.ID)
		if len(w.Sacks()) != 0 || w.Purse(sim.SelfSlot) != before+17 || after.X != x || after.Y != y {
			t.Fatalf("P left %d sacks, purse %d -> %d, hero (%d,%d), want take at (%d,%d)", len(w.Sacks()), before, w.Purse(sim.SelfSlot), after.X, after.Y, x, y)
		}
	}
}

func TestSecondGameCollectWalkFinishesAfterOrdinarySAVLoad(t *testing.T) {
	f, app, hero, x, y := collectKeyMission(t, 2)
	if err := app.HeadlessKey("p"); err != nil {
		t.Fatal(err)
	}
	f.live.tick()
	before, _ := f.live.world.Entity(hero.ID)
	if before.PendingOrder.Kind != sim.PendingPickup || before.PendingOrder.X != x || before.PendingOrder.Y != y || len(f.live.world.Sacks()) != 1 {
		t.Fatalf("checkpoint has no pending take at (%d,%d): %+v", x, y, before)
	}
	raw := secondPageSave(t, f, app)
	checkSecondMissionFile(t, raw, 10)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	cold, _ := secondMissionLoadOf(t, secondMissionContent{side: 128}, dir, "game0001.sav")
	if cold.live == nil {
		t.Fatal("SAV did not restore a mission")
	}
	restored, ok := cold.live.world.Entity(hero.ID)
	if !ok || restored.PendingOrder.Kind != sim.PendingPickup || restored.PendingOrder.X != x || restored.PendingOrder.Y != y || len(cold.live.world.Sacks()) != 1 || cold.live.world.Purse(sim.SelfSlot) != 83 {
		t.Fatalf("SAV lost current pickup destination, sack or purse: %+v, %v", restored, ok)
	}
	for _, mw := range []*mapWorld{f.live, cold.live} {
		mw.stopped = false
		for n := 0; n < 120; n++ {
			mw.tick()
		}
		e, _ := mw.world.Entity(hero.ID)
		if len(mw.world.Sacks()) != 0 || mw.world.Purse(sim.SelfSlot) != 100 || e.X != x || e.Y != y || e.PendingOrder.Kind != sim.PendingNone {
			t.Fatalf("continued take at (%d,%d): %+v, sacks %v, purse %d", x, y, e, mw.world.Sacks(), mw.world.Purse(sim.SelfSlot))
		}
	}
}

// collectRowMission is mission 10 with two heroes and four sacks on the first
// hero's row: three two cells apart, then one past his range from the third.
func collectRowMission(t *testing.T) (f *FrontEnd, app *ui.App, hero, other sim.Entity, cells []sim.CellPoint) {
	t.Helper()
	f, app, screen, _ := secondBagFront(t, nil)
	secondBagEnter(t, f, app, screen)
	w := f.live.world
	var heroes []sim.Entity
	for _, e := range w.EntityView() {
		if e.Owner == sim.SelfSlot && sim.InPersistBand(e.TypeID) {
			heroes = append(heroes, e)
		}
	}
	if len(heroes) < 2 || heroes[0].ScanRange < 2 {
		t.Fatalf("fixture heroes %+v, need two and a scan range of at least 2", heroes)
	}
	hero, other = heroes[0], heroes[1]
	r := int32(hero.ScanRange)
	dir := int32(1)
	if hero.X+7+r >= 128 {
		dir = -1
	}
	for _, dx := range []int32{2, 4, 6, 7 + r} {
		cells = append(cells, sim.CellPoint{X: hero.X + dir*dx, Y: hero.Y})
	}
	// A gold drop lands within two cells of the player's first actor, the
	// hero: he walks onto each cell, drops, and walks back.
	w.SetPurse(sim.SelfSlot, 100)
	for k, at := range append(cells, sim.CellPoint{X: hero.X, Y: hero.Y}) {
		walkCollectFixture(t, f.live, hero.ID, at)
		if k < len(cells) {
			f.live.pending = append(f.live.pending, sim.DropGold(sim.SelfSlot, uint32(10+k), at))
			f.live.tick()
		}
	}
	if len(w.Sacks()) != 4 {
		t.Fatalf("fixture drops at %v: %+v", cells, w.Sacks())
	}
	hero, _ = w.Entity(hero.ID)
	other, _ = w.Entity(other.ID)
	return f, app, hero, other, cells
}

// walkCollectFixture walks id onto at and lets it settle there.
func walkCollectFixture(t *testing.T, mw *mapWorld, id sim.EntityID, at sim.CellPoint) {
	t.Helper()
	mw.enqueue(uint32(id), int(at.X), int(at.Y))
	tickUntil(mw, 400, func() bool {
		e, _ := mw.world.Entity(id)
		return e.X == at.X && e.Y == at.Y && !e.HasTarget && mw.world.SackPickupArrived(id)
	})
	if e, _ := mw.world.Entity(id); e.X != at.X || e.Y != at.Y {
		t.Fatalf("fixture walk to %+v ended at (%d,%d)", at, e.X, e.Y)
	}
}

// pressCollect dispatches one collect press over members as the key does.
func pressCollect(mw *mapWorld, members ...sim.Entity) {
	for k, e := range members {
		mw.grab(uint32(e.ID), k, len(members)-1-k, ui.GrabCollect)
	}
}

// tickUntil ticks mw until done holds or n ticks have run.
func tickUntil(mw *mapWorld, n int, done func() bool) {
	for k := 0; k < n && !done(); k++ {
		mw.tick()
	}
}

func TestSecondGameCollectKeyOrdersOneHeroWhoCollectsUntilTheSearchFails(t *testing.T) {
	f, _, hero, other, cells := collectRowMission(t)
	w := f.live.world
	pressCollect(f.live, hero)
	if q := f.live.pending; len(q) != 1 || q[0].Entity != hero.ID || q[0].Kind != sim.KindPickUp || q[0].X != cells[0].X {
		t.Fatalf("P queued %+v, want one collect pickup for hero %d at %+v", q, hero.ID, cells[0])
	}
	before, _ := w.Entity(other.ID)
	tickUntil(f.live, 600, func() bool {
		e, _ := w.Entity(hero.ID)
		return len(w.Sacks()) == 1 && len(f.live.pending) == 0 && e.PendingOrder.Kind == sim.PendingNone && !e.HasTarget
	})
	for k := 0; k < 4; k++ {
		f.live.tick()
	}
	e, _ := w.Entity(hero.ID)
	sacks := w.Sacks()
	if len(sacks) != 1 || sacks[0].X != cells[3].X || w.Purse(sim.SelfSlot) != 100-46+33 || e.X != cells[2].X || e.Y != cells[2].Y || e.HasTarget || e.PendingOrder.Kind != sim.PendingNone {
		t.Fatalf("collect left sacks %v purse %d, hero %+v; want the three near sacks taken and the hero standing at %+v", sacks, w.Purse(sim.SelfSlot), e, cells[2])
	}
	after, _ := w.Entity(other.ID)
	if after.X != before.X || after.Y != before.Y || after.HasTarget || after.PendingOrder != before.PendingOrder || after.ActorState != before.ActorState {
		t.Fatalf("the other hero changed: %+v -> %+v", before, after)
	}
}

func TestSecondGameCollectKeySkipsMembersWithoutASack(t *testing.T) {
	f, _, hero, other, cells := collectRowMission(t)
	w := f.live.world
	keep, ro := cells[2], int32(other.ScanRange)
	if d := keep.X - other.X; d <= ro && -d <= ro && keep.Y-other.Y <= ro && other.Y-keep.Y <= ro {
		t.Fatalf("fixture: sack %+v is in the other hero %+v's reach", keep, other)
	}
	walkCollectFixture(t, f.live, hero.ID, keep)
	for _, c := range []sim.CellPoint{cells[0], cells[1], cells[3]} {
		if err := w.TakeSack(other.ID, c.X, c.Y); err != nil {
			t.Fatal(err)
		}
	}
	if e, _ := w.Entity(other.ID); e.X != other.X || e.Y != other.Y {
		t.Fatalf("fixture: the other hero moved to (%d,%d)", e.X, e.Y)
	}
	before := w.Hash()
	pressCollect(f.live, other, hero)
	if q := f.live.pending; len(q) != 1 || q[0].Entity != hero.ID || q[0].Kind != sim.KindPickUp || w.Hash() != before {
		t.Fatalf("the hero on the sack must collect alone, got %+v", q)
	}
	f.live.pending = f.live.pending[:0]
	pressCollect(f.live, hero)
	if q := f.live.pending; len(q) != 1 || q[0].Entity != hero.ID || q[0].X != keep.X || q[0].Y != keep.Y {
		t.Fatalf("P queued %+v, want the hero %d's pickup at %+v", q, hero.ID, keep)
	}
	f.live.pending = f.live.pending[:0]
	if err := w.TakeSack(other.ID, keep.X, keep.Y); err != nil {
		t.Fatal(err)
	}
	before = w.Hash()
	pressCollect(f.live, hero, other)
	if q := f.live.pending; len(q) != 0 || w.Hash() != before {
		t.Fatalf("empty group search interrupted existing orders: %+v", q)
	}
}

func TestSecondGameCollectKeySharesWorkAndIgnoresSelectionOrder(t *testing.T) {
	f, app, hero, other, cells := collectRowMission(t)
	w := f.live.world
	before := w.Hash()
	for _, group := range [][]sim.Entity{{{ID: 0xfffff}, hero, other}, {other, hero, other}} {
		f.live.pending = nil
		pressCollect(f.live, group...)
		q := f.live.pending
		if len(q) != 2 || q[0].Entity != hero.ID || q[1].Entity != other.ID || w.Hash() != before {
			t.Fatalf("group pickup queue %+v, want both heroes and no world mutation", q)
		}
		for k, c := range q {
			if c.Kind != sim.KindPickUp || c.X != cells[k].X || c.Y != cells[k].Y {
				t.Fatalf("order %d: %+v, want sack at %+v", k, c, cells[k])
			}
		}
	}
	f.live.tick()
	cold, _ := loadCollectSAV(t, secondPageSave(t, f, app))
	for _, mw := range []*mapWorld{f.live, cold.live} {
		mw.stopped = false
		for i := 0; i < 500; i++ {
			a, _ := mw.world.Entity(hero.ID)
			b, _ := mw.world.Entity(other.ID)
			p, q := a.PendingOrder, b.PendingOrder
			if p.Collect && q.Collect && p.X == q.X && p.Y == q.Y {
				t.Fatalf("tick %d: both heroes sent to (%d,%d)", i, p.X, p.Y)
			}
			mw.tick()
		}
		if sacks := mw.world.Sacks(); len(sacks) != 1 || sacks[0].X != cells[3].X || mw.world.Purse(sim.SelfSlot) != 87 {
			t.Fatalf("group left %+v, purse %d", sacks, mw.world.Purse(sim.SelfSlot))
		}
	}
}

func TestSecondGameCollectStopsAtAMoveOrder(t *testing.T) {
	f, _, hero, _, cells := collectRowMission(t)
	w := f.live.world
	pressCollect(f.live, hero)
	tickUntil(f.live, 300, func() bool {
		e, _ := w.Entity(hero.ID)
		return len(w.Sacks()) == 3 && e.PendingOrder.Collect && e.PendingOrder.X == cells[1].X
	})
	if e, _ := w.Entity(hero.ID); !e.PendingOrder.Collect || e.PendingOrder.X != cells[1].X {
		t.Fatalf("no second collect walk after the first take: %+v", e.PendingOrder)
	}
	f.live.enqueue(uint32(hero.ID), int(hero.X), int(hero.Y+2))
	for k := 0; k < 300; k++ {
		f.live.tick()
	}
	e, _ := w.Entity(hero.ID)
	if len(w.Sacks()) != 3 || e.X != hero.X || e.Y != hero.Y+2 || e.PendingOrder.Kind != sim.PendingNone {
		t.Fatalf("move after the first take: sacks %v hero %+v, want sacks from %+v kept", w.Sacks(), e, cells[1])
	}
}

// loadCollectSAV writes raw as a mission file and loads it into a new front end.
func loadCollectSAV(t *testing.T, raw []byte) (*FrontEnd, *ui.App) {
	t.Helper()
	checkSecondMissionFile(t, raw, 10)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	f, app := secondMissionLoadOf(t, secondMissionContent{side: 128}, dir, "game0001.sav")
	if f.live == nil {
		t.Fatal("SAV did not restore a mission")
	}
	f.live.stopped = false
	return f, app
}

// Both runs start from one loaded file: a LOAD adds a runtime-id form. After
// a take its orphan list differs after LOAD as for a plain pickup, so that
// case compares actors, sacks and purse instead of the hash.
func TestSecondGameCollectContinuesAfterSAVLoad(t *testing.T) {
	f, app, hero, _, cells := collectRowMission(t)
	start := secondPageSave(t, f, app)
	for _, afterTake := range []bool{false, true} {
		var runs [2]*mapWorld
		for k := range runs {
			g, gapp := loadCollectSAV(t, start)
			w := g.live.world
			pressCollect(g.live, hero)
			first := w.Tick() + 3
			tickUntil(g.live, 300, func() bool {
				e, _ := w.Entity(hero.ID)
				if !afterTake {
					return w.Tick() >= first
				}
				return len(w.Sacks()) == 3 && e.PendingOrder.Collect && e.PendingOrder.X == cells[1].X
			})
			if e, _ := w.Entity(hero.ID); !e.PendingOrder.Collect || len(g.live.pending) != 0 {
				t.Fatalf("checkpoint is not mid-collect: %+v queue %+v", e.PendingOrder, g.live.pending)
			}
			runs[k] = g.live
			if k == 1 {
				saved := w.Hash()
				raw := secondPageSave(t, g, gapp)
				if w.Hash() != saved || runs[0].world.Hash() != saved {
					t.Fatal("SAVE changed the World, or the two runs differ before it")
				}
				cold, _ := loadCollectSAV(t, raw)
				if e, _ := cold.live.world.Entity(hero.ID); !e.PendingOrder.Collect {
					t.Fatalf("LOAD: hero %+v", e.PendingOrder)
				}
				if !afterTake {
					assertMissionWorldEqual(t, w, cold.live.world, "LOAD")
				}
				runs[k] = cold.live
			}
		}
		for k := 0; k < 600; k++ {
			runs[0].tick()
			runs[1].tick()
			a, b := runs[0].world, runs[1].world
			if !afterTake {
				assertMissionWorldEqual(t, a, b, fmt.Sprintf("tick %d after LOAD", k))
			}
			if !reflect.DeepEqual(a.EntityView(), b.EntityView()) || !reflect.DeepEqual(a.Sacks(), b.Sacks()) || a.Purse(sim.SelfSlot) != b.Purse(sim.SelfSlot) {
				t.Fatalf("after take %v, tick %d after LOAD: the loaded run left the unsaved one", afterTake, k)
			}
		}
		e, _ := runs[1].world.Entity(hero.ID)
		if sacks := runs[1].world.Sacks(); len(sacks) != 1 || e.X != cells[2].X || e.PendingOrder.Kind != sim.PendingNone {
			t.Fatalf("loaded collect: sacks %v hero %+v", sacks, e)
		}
	}
}

func TestSecondGameCollectWithAnEmptySearchStopsTheMember(t *testing.T) {
	f, app, screen, _ := secondBagFront(t, nil)
	secondBagEnter(t, f, app, screen)
	hero := f.live.world.EntityView()[0]
	if err := app.HeadlessSelectEntity(uint32(hero.ID)); err != nil {
		t.Fatal(err)
	}
	f.live.enqueue(uint32(hero.ID), int(hero.X+2), int(hero.Y))
	f.live.tick()
	if e, _ := f.live.world.Entity(hero.ID); !e.HasTarget {
		t.Fatalf("fixture: the hero does not walk: %+v", e)
	}
	f.live.grab(uint32(hero.ID), 0, 0, ui.GrabCollect)
	queue := f.live.pending
	if len(queue) != 1 || queue[0].Kind != sim.KindGroupStance || queue[0].X != sim.OrderStandGround {
		t.Fatalf("an empty collect press queued %+v, want Stand Ground", queue)
	}
	f.live.tick()
	if e, _ := f.live.world.Entity(hero.ID); e.HasTarget {
		t.Fatalf("an empty collect left the walk on: %+v", e)
	}
}

func TestCollectGivesTheSackToTheHeroStandingOnIt(t *testing.T) {
	f, _, hero, other, cells := collectRowMission(t)
	w := f.live.world
	walkCollectFixture(t, f.live, hero.ID, cells[0])
	for _, at := range cells[1:] {
		if err := w.TakeSack(other.ID, at.X, at.Y); err != nil {
			t.Fatal(err)
		}
	}
	pressCollect(f.live, other, hero)
	q := f.live.pending
	if len(q) != 1 || q[0].Kind != sim.KindPickUp || q[0].Entity != hero.ID || q[0].X != cells[0].X || q[0].Y != cells[0].Y {
		t.Fatalf("standing hero %d, neighbour %d, queue %+v", hero.ID, other.ID, q)
	}
	tickUntil(f.live, 100, func() bool { return len(w.Sacks()) == 0 })
	if e, _ := w.Entity(other.ID); len(w.Sacks()) != 0 || e.X != other.X || e.Y != other.Y || e.HasTarget {
		t.Fatalf("sacks %v, neighbour at (%d,%d), moving %v", w.Sacks(), e.X, e.Y, e.HasTarget)
	}
}

func TestReleaseCollectKeyRetrievesDroppedGold(t *testing.T) {
	app, mw, id := releaseMissionInputApp(t)
	t.Cleanup(app.StopAudio)
	for i := 0; i < 16 && app.HeadlessNoticeOpen(); i++ {
		if err := app.HeadlessKey("enter"); err != nil {
			t.Fatal(err)
		}
	}
	e := releaseEntity(t, mw, id)
	w := mw.world
	before := len(w.Sacks())
	if !w.SetPurse(e.Owner, 100) {
		t.Fatal("cannot set purse")
	}
	at := sim.CellPoint{X: e.X + 1, Y: e.Y}
	mw.pending = append(mw.pending, sim.DropGold(e.Owner, 17, at))
	mw.tick()
	if len(w.Sacks()) != before+1 || w.Purse(e.Owner) != 83 {
		t.Fatalf("drop at %v left %d sacks and %d gold", at, len(w.Sacks()), w.Purse(e.Owner))
	}
	if err := app.HeadlessSelectEntity(uint32(id)); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessKey("p"); err != nil {
		t.Fatal(err)
	}
	tickUntil(mw, 160, func() bool { return w.Purse(e.Owner) == 100 })
	if len(w.Sacks()) != before || w.Purse(e.Owner) != 100 {
		t.Fatalf("collect at %v left %d sacks and %d gold", at, len(w.Sacks()), w.Purse(e.Owner))
	}
}

func TestCollectContinuationRespectsInFlightOrders(t *testing.T) {
	f, _, hero, other, cells := collectRowMission(t)
	mw := f.live
	walkCollectFixture(t, mw, hero.ID, sim.CellPoint{X: (cells[0].X + cells[1].X) / 2, Y: hero.Y})
	players := []uint32{sim.SelfSlot, sim.SelfSlot + 1}
	bus := NewLoopbackTransport(players)
	s, err := newTurnSchedule(players[0], players, bus.Endpoint(players[0]))
	if err != nil {
		t.Fatal(err)
	}
	mw.bindLockstep(s)
	s.unsent.Commands = []sim.Command{sim.CollectPickUp(other.ID, cells[0])}
	pressCollect(mw, hero)
	if len(mw.pending) != 1 || mw.pending[0].Kind != sim.KindPickUp || mw.pending[0].X != cells[1].X {
		t.Fatalf("the press ignored the other collector: %+v", mw.pending)
	}
	first := mw.pending[0]
	mw.pending = nil
	s.unsent.Commands = []sim.Command{sim.MoveTo(hero.ID, cells[2])}
	mw.observePickups(sim.StepReported(mw.world, []sim.Command{first}).SackPickups)
	for range 200 {
		mw.observePickups(sim.StepReported(mw.world, nil).SackPickups)
	}
	if len(mw.pending) != 0 || len(s.unsent.Commands) != 1 || s.unsent.Commands[0].Kind != sim.KindMoveTo || mw.world.SackCount() >= 4 {
		t.Fatalf("a pending move was overwritten or collection stalled: %+v, %+v", mw.pending, s.unsent.Commands)
	}
}

func TestPartyLootPeersCollectOnce(t *testing.T) {
	for _, c := range visitCases() {
		t.Run(c.name, func(t *testing.T) {
			s := openRulesSession(t, c, [2]string{})
			if err := s.app[0].HeadlessConnectionAnswer(2); err != nil {
				t.Fatal(err)
			}
			s.step(t, "host alone", func() bool { return s.f[0].live != nil && s.f[0].live.world.Tick() > 20 })
			host := s.f[0].live
			hero := netPlayHero(t, host, host.localSlot)
			before := host.world.SackCount()
			if !host.world.CheatAddGold(host.localSlot, 24) {
				t.Fatal("cannot fund the drops")
			}
			for y := hero.Y - 2; y <= hero.Y+2; y++ {
				for x := hero.X - 2; x <= hero.X+2; x++ {
					if x != hero.X || y != hero.Y {
						host.pending = append(host.pending, sim.DropGold(host.localSlot, 1, sim.CellPoint{X: x, Y: y}))
					}
				}
			}
			s.step(t, "drop gold", func() bool { return host.world.SackCount() > before })
			dropped := host.world.SackCount()
			pressCollect(host, hero)
			s.step(t, "collecting", func() bool { return host.world.SackCount() < dropped })
			s.joinRunning(t, "entry during collection")
			s.turns(t, 2)
			if host.world.SackCount() <= before {
				t.Fatal("no collection at disconnect")
			}
			s.loseGuest(t)
			s.joinRunning(t, "reentry")
			start := host.world.SackCount()
			s.turns(t, 25)
			if start > before && host.world.SackCount() >= start {
				t.Fatalf("collection stopped after reentry with %d sacks", start)
			}
		})
	}
	t.Run("four peers contest a sack", func(t *testing.T) {
		slots := []uint32{1, 2, 3, 4}
		wire := NewLoopbackTransport(slots)
		var peers []*mapWorld
		party := []sim.Entity{
			{ID: 7, Owner: 1, TypeID: sim.HumanTypeID, Humanoid: true, X: 21, Y: 23, HP: 100, MaxHP: 100, ScanRange: 6},
			{ID: 8, Owner: 2, TypeID: sim.HumanTypeID, Humanoid: true, X: 27, Y: 23, HP: 100, MaxHP: 100, ScanRange: 6},
		}
		for _, slot := range slots {
			w, err := sim.NewSpelledWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH}, sim.ModeCanonical, nil, party, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, player := range slots {
				w.SeatHuman(player)
			}
			if err := w.ReplaceGroundSacks([]sim.Sack{{X: 24, Y: 23, Gold: 1}, {X: 24, Y: 27, Gold: 2}}); err != nil {
				t.Fatal(err)
			}
			mw := newMapWorld(w, nil, nil, worldFixtureViewer(t, worldFixtureMap()))
			s, err := newTurnSchedule(slot, slots, wire.Endpoint(slot))
			if err != nil {
				t.Fatal(err)
			}
			mw.bindLockstep(s)
			peers = append(peers, mw)
		}
		for i, hero := range party {
			pressCollect(peers[i], hero)
			if q := peers[i].pending; len(q) != 1 || q[0].X != 24 || q[0].Y != 23 {
				t.Fatalf("contest: %v", q)
			}
		}
		for turn := range 100 {
			for k := range peers {
				mw := peers[(k+turn)%len(peers)]
				if turn == 3 && k == len(peers)-1 {
					lead := peers[turn%len(peers)]
					if lead.world.Tick() != mw.world.Tick()+LockstepTurnTicks {
						t.Fatal("expected a peer one turn behind")
					}
				}
				if ticks, _ := mw.tryLockstepTurn(); ticks != LockstepTurnTicks {
					t.Fatalf("turn %d slot %d ran %d ticks", turn, mw.localSlot, ticks)
				}
			}
			for _, mw := range peers {
				if mw.world.Hash() != peers[0].world.Hash() || turn > 5 && len(mw.ordersNotCarried()) != 0 {
					t.Fatalf("turn %d slot %d diverged or sent extra orders", turn, mw.localSlot)
				}
			}
		}
		if w := peers[0].world; w.SackCount() != 0 || w.Purse(1)+w.Purse(2) != 3 {
			t.Fatalf("sacks %v purses %d %d", w.Sacks(), w.Purse(1), w.Purse(2))
		}
	})
	a, _, hero, other, _ := collectRowMission(t)
	b, _, _, _, _ := collectRowMission(t)
	players := []uint32{sim.SelfSlot, sim.SelfSlot + 1}
	bus := NewLoopbackTransport(players)
	for i, mw := range []*mapWorld{a.live, b.live} {
		s, err := newTurnSchedule(players[i], players, bus.Endpoint(players[i]))
		if err != nil {
			t.Fatal(err)
		}
		mw.bindLockstep(s)
	}
	pressCollect(a.live, hero, other)
	for i := 0; i < 100; i++ {
		lockstepAdvancePair(t, a.live, b.live, 1)
		if a.live.world.Hash() != b.live.world.Hash() || len(b.live.ordersNotCarried()) != 0 {
			t.Fatalf("turn %d: different peer state or remote continuation", i)
		}
	}
	if w := a.live.world; w.Purse(sim.SelfSlot) != 87 || w.SackCount() != 1 {
		t.Fatalf("sacks %d, purse %d", w.SackCount(), w.Purse(sim.SelfSlot))
	}
}
