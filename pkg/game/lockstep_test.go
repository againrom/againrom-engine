package game

import (
	"slices"
	"testing"
	"time"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func lockstepFixtureMap() *alm.Map {
	m := worldFixtureMap()
	m.Groups = make([]alm.Group, 3)
	m.Units = []alm.Unit{
		{Owner: sim.SelfSlot, X: 0x1580, Y: 0x1700, ClassID: 3}, // entity 0: (21, 23)
		{Owner: sim.SelfSlot, X: 0x1900, Y: 0x1480, ClassID: 7}, // entity 1: (25, 20)
		{Owner: 2, X: 0x16ff, Y: 0x1bc0, ClassID: 21},           // entity 2: (22, 27)
		{Owner: 2, X: 0x1f40, Y: 0x1840, ClassID: 34},           // entity 3: (31, 24)
	}
	return m
}

func lockstepFixtureWorld(t *testing.T, m *alm.Map, humans []uint32) *mapWorld {
	t.Helper()
	w, err := mapload.FromALMWith(m, nil, openDifficulty)
	if err != nil {
		t.Fatalf("FromALMWith: %v", err)
	}
	players := []sim.SavedGroupPlayer{
		{ID: 1, Slot: sim.SelfSlot},
		{ID: 2, Slot: 2},
		{ID: 3, Slot: 3},
	}
	rows := []sim.PlayerParticipant{
		{PlayerID: 1, Value: 1},
		{PlayerID: 2, Value: 1},
		{PlayerID: 3, Value: 1},
	}
	for i, p := range players {
		if slices.Contains(humans, p.Slot) {
			rows[i].Value = 0
		}
	}
	if err := w.RestoreCurrentPlayers(players, rows, true); err != nil {
		t.Fatalf("RestoreCurrentPlayers: %v", err)
	}
	return newMapWorld(w, nil, nil, worldFixtureViewer(t, m))
}

func lockstepFixturePair(t *testing.T) (mw1, mw2 *mapWorld, bus *LoopbackTransport) {
	t.Helper()
	m := lockstepFixtureMap()
	humans := []uint32{sim.SelfSlot, 2}
	mw1 = lockstepFixtureWorld(t, m, humans)
	mw2 = lockstepFixtureWorld(t, m, humans)
	if mw1.world.Hash() != mw2.world.Hash() {
		t.Fatalf("initial hashes differ: %#x vs %#x", mw1.world.Hash(), mw2.world.Hash())
	}
	if got := mw1.world.HumanOwners(); !slices.Equal(got, humans) {
		t.Fatalf("HumanOwners = %v, want %v", got, humans)
	}
	bus = NewLoopbackTransport(humans)
	if err := mw1.attachLockstep(sim.SelfSlot, bus.Endpoint(sim.SelfSlot)); err != nil {
		t.Fatalf("attachLockstep player 1: %v", err)
	}
	if err := mw2.attachLockstep(2, bus.Endpoint(2)); err != nil {
		t.Fatalf("attachLockstep player 2: %v", err)
	}
	return mw1, mw2, bus
}

func TestLockstepTwoLoopbackPlayersStayHashEqual(t *testing.T) {
	mw1, mw2, bus := lockstepFixturePair(t)
	if mw1.localSlot != sim.SelfSlot || mw2.localSlot != 2 || mw2.view.LocalOwner() != 2 {
		t.Fatalf("local slots = (%d, %d), viewer2 = %d", mw1.localSlot, mw2.localSlot, mw2.view.LocalOwner())
	}

	tickPeriod := time.Duration(mw1.clock.Period()) * time.Microsecond
	turnPeriod := LockstepTurnTicks * tickPeriod
	t1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t2 := t1

	// Baseline calls advance nothing.
	if ticks, _ := mw1.paceTo(t1); ticks != 0 {
		t.Fatalf("baseline mw1 ran %d ticks, want 0", ticks)
	}
	if ticks, _ := mw2.paceTo(t2); ticks != 0 {
		t.Fatalf("baseline mw2 ran %d ticks, want 0", ticks)
	}

	// Sub-turn wall-clock elapsed runs 0 ticks.
	t1 = t1.Add(tickPeriod)
	if ticks, _ := mw1.paceTo(t1); ticks != 0 || mw1.world.Tick() != 0 {
		t.Fatalf("sub-turn pace ran %d ticks (world tick %d), want 0", ticks, mw1.world.Tick())
	}

	// Both players issue commands during turn 0 (stamped for turn 2).
	mw1.enqueue(0, 30, 23)
	mw2.enqueue(2, 30, 27)

	// Huge wall-clock jumps still run at most one 4-tick turn per ready turn,
	// never wall-clock catch-up ticks, and commands do not apply during turns 0 or 1.
	t1 = t1.Add(10 * turnPeriod)
	if ticks, _ := mw1.paceTo(t1); ticks != LockstepTurnTicks || mw1.world.Tick() != 4 {
		t.Fatalf("turn 0 ran %d ticks (world tick %d), want %d", ticks, mw1.world.Tick(), LockstepTurnTicks)
	}
	if e, ok := mw1.world.Entity(0); !ok || e.HasTarget {
		t.Fatalf("turn 0 command applied early on turn 0: %+v", e)
	}

	t1 = t1.Add(10 * turnPeriod)
	if ticks, _ := mw1.paceTo(t1); ticks != LockstepTurnTicks || mw1.world.Tick() != 8 {
		t.Fatalf("turn 1 ran %d ticks (world tick %d), want %d", ticks, mw1.world.Tick(), LockstepTurnTicks)
	}
	if e, ok := mw1.world.Entity(0); !ok || e.HasTarget {
		t.Fatalf("turn 0 command applied early on turn 1: %+v", e)
	}

	// Turn 2 must stall on mw1 until mw2 sends its turn-2 packet (when mw2 finishes turn 0).
	t1 = t1.Add(10 * turnPeriod)
	if ticks, _ := mw1.paceTo(t1); ticks != 0 || mw1.world.Tick() != 8 {
		t.Fatalf("turn 2 started without player 2 packet: ran %d ticks (world tick %d)", ticks, mw1.world.Tick())
	}

	// mw2 runs turn 0 and sends its turn-2 packet; mw1 can now run turn 2 immediately.
	t2 = t2.Add(turnPeriod)
	if ticks, _ := mw2.paceTo(t2); ticks != LockstepTurnTicks || mw2.world.Tick() != 4 {
		t.Fatalf("mw2 turn 0 ran %d ticks (world tick %d)", ticks, mw2.world.Tick())
	}
	t1 = t1.Add(time.Millisecond)
	if ticks, applied := mw1.paceTo(t1); ticks != LockstepTurnTicks || applied != 2 || mw1.world.Tick() != 12 {
		t.Fatalf("mw1 turn 2: ticks=%d applied=%d worldTick=%d, want 4/2/12", ticks, applied, mw1.world.Tick())
	}

	// Catch mw2 up through turns 1 and 2; hashes and both players' distinct group targets must match.
	for step := 0; step < 2; step++ {
		t2 = t2.Add(turnPeriod)
		if ticks, _ := mw2.paceTo(t2); ticks != LockstepTurnTicks {
			t.Fatalf("mw2 catch-up step %d ran %d ticks, want %d", step, ticks, LockstepTurnTicks)
		}
	}
	if mw1.world.Tick() != 12 || mw2.world.Tick() != 12 {
		t.Fatalf("ticks after turn 2 = (%d, %d), want (12, 12)", mw1.world.Tick(), mw2.world.Tick())
	}
	if mw1.world.Hash() != mw2.world.Hash() {
		t.Fatalf("hash mismatch after turn 2: %#x vs %#x", mw1.world.Hash(), mw2.world.Hash())
	}
	for _, mw := range []*mapWorld{mw1, mw2} {
		e0, ok0 := mw.world.Entity(0)
		e2, ok2 := mw.world.Entity(2)
		if !ok0 || e0.Owner != sim.SelfSlot || !e0.HasTarget || e0.TargetX != 30 || e0.TargetY != 23 {
			t.Fatalf("entity 0 = (ok=%v owner=%d target=%v %d,%d), want owner 1 target (30,23)", ok0, e0.Owner, e0.HasTarget, e0.TargetX, e0.TargetY)
		}
		if !ok2 || e2.Owner != 2 || !e2.HasTarget || e2.TargetX != 30 || e2.TargetY != 27 {
			t.Fatalf("entity 2 = (ok=%v owner=%d target=%v %d,%d), want owner 2 target (30,27)", ok2, e2.Owner, e2.HasTarget, e2.TargetX, e2.TargetY)
		}
	}

	// Drive to 40 total turns (160 world ticks, 5 K=8 hash boundaries) with varied
	// commands, empty turns, and alternating peer step orders.
	const totalTurns = 40
	for turn := 3; turn < totalTurns; turn++ {
		switch turn {
		case 4:
			mw1.enqueue(1, 28, 22)
			mw2.enqueue(3, 28, 26)
		case 9:
			mw1.stance(1, ui.StanceGuard)
			mw2.march(3, true, 34, 26)
		case 14:
			mw1.enqueueFormation(2)
			mw2.enqueueRetreat(1)
		case 20:
			mw1.strike(0, 2)
			mw2.enqueue(2, 25, 29)
		case 28:
			mw1.enqueue(0, 24, 24)
			mw2.stance(2, ui.StanceStandGround)
		}
		t1 = t1.Add(turnPeriod)
		t2 = t2.Add(turnPeriod)
		if turn%2 == 0 {
			if ticks, _ := mw1.paceTo(t1); ticks != LockstepTurnTicks {
				t.Fatalf("turn %d mw1 ran %d ticks", turn, ticks)
			}
			if ticks, _ := mw2.paceTo(t2); ticks != LockstepTurnTicks {
				t.Fatalf("turn %d mw2 ran %d ticks", turn, ticks)
			}
		} else {
			if ticks, _ := mw2.paceTo(t2); ticks != LockstepTurnTicks {
				t.Fatalf("turn %d mw2 ran %d ticks", turn, ticks)
			}
			if ticks, _ := mw1.paceTo(t1); ticks != LockstepTurnTicks {
				t.Fatalf("turn %d mw1 ran %d ticks", turn, ticks)
			}
		}
		if mw1.world.Hash() != mw2.world.Hash() {
			t.Fatalf("turn %d hash diverged: %#x vs %#x", turn, mw1.world.Hash(), mw2.world.Hash())
		}
	}

	wantTicks := uint64(totalTurns * LockstepTurnTicks)
	if mw1.world.Tick() != wantTicks || mw2.world.Tick() != wantTicks {
		t.Fatalf("final ticks = (%d, %d), want %d", mw1.world.Tick(), mw2.world.Tick(), wantTicks)
	}
	if got := bus.VerifiedBoundaries(); got != totalTurns/LockstepHashInterval {
		t.Fatalf("VerifiedBoundaries = %d, want %d", got, totalTurns/LockstepHashInterval)
	}
	if m, bad := bus.Mismatch(); bad {
		t.Fatalf("unexpected loopback hash mismatch: %+v", m)
	}
	if e0, _ := mw1.world.Entity(0); e0.X == 21 && e0.Y == 23 {
		t.Fatalf("entity 0 never moved from its starting cell")
	}
	if e2, _ := mw2.world.Entity(2); e2.X == 22 && e2.Y == 27 {
		t.Fatalf("entity 2 never moved from its starting cell")
	}

	// One-player loopback arrives immediately, while single-player without
	// lockstep stays on the immediate 1-tick paceTo path.
	m := lockstepFixtureMap()
	soloLoop := lockstepFixtureWorld(t, m, []uint32{sim.SelfSlot})
	soloBus := NewLoopbackTransport([]uint32{sim.SelfSlot})
	if err := soloLoop.attachLockstep(sim.SelfSlot, soloBus.Endpoint(sim.SelfSlot)); err != nil {
		t.Fatalf("solo attachLockstep: %v", err)
	}
	if ticks, _ := soloLoop.tryLockstepTurn(); ticks != LockstepTurnTicks {
		t.Fatalf("solo loopback turn ran %d ticks, want %d", ticks, LockstepTurnTicks)
	}

	sp := lockstepFixtureWorld(t, m, []uint32{sim.SelfSlot})
	spNow := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	sp.paceTo(spNow)
	sp.enqueue(0, 30, 23)
	if ticks, applied := sp.paceTo(spNow.Add(tickPeriod)); ticks != 1 || applied != 1 || sp.world.Tick() != 1 {
		t.Fatalf("single-player paceTo changed: ticks=%d applied=%d worldTick=%d, want 1/1/1", ticks, applied, sp.world.Tick())
	}
	if e0, _ := sp.world.Entity(0); !e0.HasTarget || e0.TargetX != 30 || e0.TargetY != 23 {
		t.Fatalf("single-player order did not apply immediately: %+v", e0)
	}
}

func lockstepAdvancePair(t *testing.T, mw1, mw2 *mapWorld, turns int) {
	t.Helper()
	for turn := 0; turn < turns; turn++ {
		if ticks, _ := mw1.tryLockstepTurn(); ticks != LockstepTurnTicks {
			t.Fatalf("turn %d mw1 ran %d ticks, want %d", turn, ticks, LockstepTurnTicks)
		}
		if ticks, _ := mw2.tryLockstepTurn(); ticks != LockstepTurnTicks {
			t.Fatalf("turn %d mw2 ran %d ticks, want %d", turn, ticks, LockstepTurnTicks)
		}
	}
}

func lockstepSeedPurse(t *testing.T, w *sim.World) {
	t.Helper()
	if !w.CheatAddGold(sim.SelfSlot, 100) {
		t.Fatal("setup refused the player's purse")
	}
}

func TestLockstepPagesKeepPerPlayerStateAndRefuseTheSecondBuy(t *testing.T) {
	mw1, mw2, _ := lockstepFixturePair(t)
	for _, mw := range []*mapWorld{mw1, mw2} {
		lockstepSeedPurse(t, mw.world)
	}

	p1 := mw1.pageFor(sim.SelfSlot)
	p2 := mw1.pageFor(2)
	if p1 == p2 {
		t.Fatal("two human slots share one page state")
	}
	p1.visit = &missionShopVisit{live: mw1, hero: 0, owner: sim.SelfSlot, given: 0}
	p2.visit = &missionShopVisit{live: mw1, hero: 2, owner: 2, given: 1, giveUp: true}
	p1.shop.customer, p1.shop.waiting, p1.shop.class = 0, true, sim.VisitShop
	p2.shop.customer, p2.shop.waiting, p2.shop.class = 2, true, sim.VisitInn
	if mw1.shop.class != sim.VisitShop || p1.visit == p2.visit || mw2.pageFor(2) != &mw2.playerPage {
		t.Fatalf("local page = %d/%v, pages distinct = %v", mw1.shop.class, p1.visit != nil, p1 == p2)
	}

	bought := []sim.ItemStack{sim.StackItem(sim.PlainItem(0x0e03), 1)}
	if !mw1.tradeCarried(0, nil, bought, 70) || !mw2.tradeCarried(0, nil, bought, 70) {
		t.Fatal("a loopback player's shop deal was not queued")
	}
	lockstepAdvancePair(t, mw1, mw2, 3)

	if mw1.world.Hash() != mw2.world.Hash() {
		t.Fatalf("hash diverged after the two page deals: %#x vs %#x", mw1.world.Hash(), mw2.world.Hash())
	}
	for _, mw := range []*mapWorld{mw1, mw2} {
		stacks, _ := mw.world.CarriedStacks(0)
		if mw.world.Purse(sim.SelfSlot) != 70 || len(stacks) != 1 || stacks[0].Code != 0x0e03 || stacks[0].Count != 1 {
			t.Fatalf("after the two buys: purse %d stacks %+v, want 70 and one item", mw.world.Purse(sim.SelfSlot), stacks)
		}
		if mw.pageFor(mw.localSlot).pagePending != 0 {
			t.Fatalf("page pending = %d after the deals settled", mw.pageFor(mw.localSlot).pagePending)
		}
	}
}

func TestLockstepStaleGestureIsRefusedWithoutDuplicatingOrLosingGold(t *testing.T) {
	mw1, mw2, _ := lockstepFixturePair(t)
	for _, mw := range []*mapWorld{mw1, mw2} {
		lockstepSeedPurse(t, mw.world)
	}
	mw2.pending = append(mw2.pending, sim.DropGold(sim.SelfSlot, 50, sim.CellPoint{X: 25, Y: 23}))
	lockstepAdvancePair(t, mw1, mw2, 1)

	bought := []sim.ItemStack{sim.StackItem(sim.PlainItem(0x0e03), 1)}
	if !mw1.tradeCarried(0, nil, bought, 70) {
		t.Fatal("the stale shop deal was not queued")
	}
	lockstepAdvancePair(t, mw1, mw2, 3)

	if mw1.world.Hash() != mw2.world.Hash() {
		t.Fatalf("hash diverged after the stale gesture: %#x vs %#x", mw1.world.Hash(), mw2.world.Hash())
	}
	for _, mw := range []*mapWorld{mw1, mw2} {
		stacks, _ := mw.world.CarriedStacks(0)
		if mw.world.Purse(sim.SelfSlot) != 50 || len(stacks) != 0 {
			t.Fatalf("after the stale deal: purse %d stacks %+v, want 50 and no item", mw.world.Purse(sim.SelfSlot), stacks)
		}
	}
	if mw1.pageFor(mw1.localSlot).pagePending != 0 {
		t.Fatalf("stale page pending = %d, want 0", mw1.pageFor(mw1.localSlot).pagePending)
	}
}

func TestLockstepReportsFirstDivergedTurn(t *testing.T) {
	mw1, mw2, bus := lockstepFixturePair(t)

	stepBoth := func(turn int) {
		t.Helper()
		if ticks, _ := mw1.tryLockstepTurn(); ticks != LockstepTurnTicks {
			t.Fatalf("turn %d mw1 ran %d ticks, want %d", turn, ticks, LockstepTurnTicks)
		}
		if ticks, _ := mw2.tryLockstepTurn(); ticks != LockstepTurnTicks {
			t.Fatalf("turn %d mw2 ran %d ticks, want %d", turn, ticks, LockstepTurnTicks)
		}
	}

	// Turns 0..7 agree at turn boundary 8.
	mw1.enqueue(0, 29, 23)
	mw2.enqueue(2, 29, 27)
	for turn := 0; turn < LockstepHashInterval; turn++ {
		stepBoth(turn)
	}
	if got := bus.VerifiedBoundaries(); got != 1 {
		t.Fatalf("VerifiedBoundaries after turn 8 = %d, want 1", got)
	}
	if m, bad := bus.Mismatch(); bad {
		t.Fatalf("unexpected mismatch at turn 8: %+v", m)
	}

	// Run turns 8 and 9 cleanly, then deliberately diverge mw2's world at turn 10.
	stepBoth(8)
	stepBoth(9)
	sim.Step(mw2.world, []sim.Command{sim.MoveTo(2, sim.CellPoint{X: 35, Y: 35})})
	if mw1.world.Hash() == mw2.world.Hash() {
		t.Fatal("fixture: deliberate tamper did not diverge world hashes")
	}

	// Turns 10..14 lie before the next K=8 boundary (16): no mismatch reported yet.
	for turn := 10; turn < 2*LockstepHashInterval-1; turn++ {
		stepBoth(turn)
		if m, bad := bus.Mismatch(); bad {
			t.Fatalf("mismatch reported early at turn %d: %+v", turn, m)
		}
	}

	// Completing turn 15 reaches turn boundary 16: loopback reports the mismatch at turn 16.
	stepBoth(2*LockstepHashInterval - 1)
	m, bad := bus.Mismatch()
	if !bad {
		t.Fatal("expected hash mismatch at turn boundary 16, got none")
	}
	wantTurn := uint64(2 * LockstepHashInterval)
	if m.Turn != wantTurn || m.PlayerA != sim.SelfSlot || m.PlayerB != 2 || m.HashA == m.HashB {
		t.Fatalf("mismatch = %+v, want Turn=%d PlayerA=1 PlayerB=2 differing hashes", m, wantTurn)
	}
	if m.HashA != mw1.world.Hash() || m.HashB != mw2.world.Hash() {
		t.Fatalf("mismatch hashes (%#x, %#x) != live world hashes (%#x, %#x)",
			m.HashA, m.HashB, mw1.world.Hash(), mw2.world.Hash())
	}

	// Running past turn boundary 24 keeps reporting the first diverged turn (16).
	for turn := 2 * LockstepHashInterval; turn < 3*LockstepHashInterval; turn++ {
		stepBoth(turn)
	}
	m2, bad := bus.Mismatch()
	if !bad || m2 != m {
		t.Fatalf("after turn 24 mismatch = (%+v, %v), want first mismatch %+v", m2, bad, m)
	}
}
