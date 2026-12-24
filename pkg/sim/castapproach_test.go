package sim

import "testing"

// approachWorld holds the player's mage at (1,8) and a hostile fighter at
// (12,8), eleven cells off: beyond the arrow's and the ball's reach and
// inside the mage's sight.
func approachWorld(t *testing.T, more ...Entity) *World {
	t.Helper()
	return approachWorldSeeing(t, sightRings, more...)
}

func approachWorldSeeing(t *testing.T, scan uint8, more ...Entity) *World {
	t.Helper()
	caster := spMage(1, 1, 8, 30, 100, 100, 1<<1|1<<2|1<<26)
	caster.Owner, caster.Speed, caster.AttackCharge, caster.AttackRelax = SelfSlot, 30, 8, 4
	caster.ScanRange = scan
	enemy := spEnt(2, 12, 8)
	enemy.Owner, enemy.HP, enemy.MaxHP = 2, 500, 500
	ball := SpellRule{ID: 2, ManaCost: 5, School: 1, MaxRange: 5, Area: true, Distribution: 2, Radius: 1,
		Damaging: true, DamageMin: 10, DamageMax: 10}
	port := SpellRule{ID: 26, ManaCost: 7, School: 5, MaxRange: 5, Defensive: true}
	return hlWorld(t, 7, acEnemies(t), []SpellRule{hlArrow(), ball, port}, append([]Entity{caster, enemy}, more...)...)
}

// armApproach issues cmd and requires an armed approach that has paid nothing.
func armApproach(t *testing.T, w *World, cmd Command) {
	t.Helper()
	events := StepObserved(w, []Command{cmd})
	w.readStoredOrders()
	events = append(events, StepObserved(w, nil)...)
	k, ok := w.bookCastIndex(1)
	if len(events) != 0 || !ok || w.bookCasts[k].Phase != bookApproach || spAt(t, w, 1).Mana != 100 {
		t.Fatalf("the cast out of reach armed no approach: events %v, casts %+v", events, w.bookCasts)
	}
	if !spAt(t, w, 1).HasTarget {
		t.Fatal("the armed caster holds no walk")
	}
}

// runCast steps w until caster 1 releases a cast, at most n ticks.
func runCast(w *World, n int) (CastEvent, bool) {
	for range n {
		for _, ev := range StepObserved(w, nil) {
			if ev.Caster == 1 {
				return ev, true
			}
		}
	}
	return CastEvent{}, false
}

func TestAPlayerCastAtAUnitOutOfReachWalksAndCasts(t *testing.T) {
	w := approachWorld(t)
	if r := w.BookSpellRefusal(1, 2, 1); r != refusalTargetOutOfRange {
		t.Fatalf("fixture: refusal %q, want %q", r, refusalTargetOutOfRange)
	}
	armApproach(t, w, Cast(1, 2, 1))
	ev, ok := runCast(w, 300)
	c := spAt(t, w, 1)
	if !ok || ev.Target != 2 || ev.AtCell {
		t.Fatalf("the approached cast never landed on its unit: %+v", ev)
	}
	if c.X <= 1 || c.Mana != 97 || spAt(t, w, 2).HP >= 500 {
		t.Fatalf("caster at %d mana %d, target health %d: no walk, no payment or no hit", c.X, c.Mana, spAt(t, w, 2).HP)
	}
	if c.HasTarget || c.HasAttackTarget {
		t.Fatal("the caster did not stand after the cast")
	}
}

func TestAPlayerCastAtACellOutOfReachWalksAndCasts(t *testing.T) {
	w := approachWorld(t)
	at := CellPoint{X: 12, Y: 8}
	if r := w.BookSpellCellRefusal(1, at.X, at.Y, 2); r != refusalCellOutOfRange {
		t.Fatalf("fixture: refusal %q, want %q", r, refusalCellOutOfRange)
	}
	armApproach(t, w, CastAt(1, 2, at))
	ev, ok := runCast(w, 300)
	if !ok || !ev.AtCell || ev.ToX != at.X || ev.ToY != at.Y {
		t.Fatalf("the approached cast never landed on its cell: %+v", ev)
	}
	if c := spAt(t, w, 1); c.X <= 1 || c.Mana != 95 {
		t.Fatalf("caster at %d mana %d: no walk or no payment", c.X, c.Mana)
	}
}

func TestATeleportOutOfReachStillWalksAndTeleports(t *testing.T) {
	w := approachWorld(t)
	at := CellPoint{X: 13, Y: 3}
	armApproach(t, w, CastAt(1, 26, at))
	if _, ok := runCast(w, 300); !ok {
		t.Fatal("the approached Teleport never cast")
	}
	for range 40 {
		Step(w, nil)
	}
	if c := spAt(t, w, 1); c.X != at.X || c.Y != at.Y {
		t.Fatalf("the caster stands at (%d,%d), want the Teleport cell", c.X, c.Y)
	}
}

func TestAnotherOrderReplacesTheCastApproach(t *testing.T) {
	for _, tc := range []struct {
		name  string
		order Command
	}{
		{"move", MoveTo(1, CellPoint{X: 1, Y: 14})},
		{"stand", GroupStance(1, int32(OrderStandGround), 0)},
		{"attack the same unit", Attack(1, 2)},
		{"another cast in reach", Cast(1, 1, 26)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := approachWorld(t)
			armApproach(t, w, Cast(1, 2, 1))
			Step(w, nil)
			Step(w, []Command{tc.order})
			if k, ok := w.bookCastIndex(1); ok && w.bookCasts[k].Spell == 1 {
				t.Fatalf("the cast approach survived the %s order: %+v", tc.name, w.bookCasts[k])
			}
			for range 300 {
				for _, ev := range StepObserved(w, nil) {
					if ev.Caster == 1 && ev.Spell == 1 {
						t.Fatalf("the replaced cast landed after the %s order", tc.name)
					}
				}
			}
		})
	}
}

// A cast order goes on to the body of a target that dies on the way, and is
// paid there (MAGIC-541).
func TestATargetThatDiesIsCastAtAsABody(t *testing.T) {
	w := approachWorld(t)
	armApproach(t, w, Cast(1, 2, 1))
	Step(w, nil)
	Step(w, []Command{TerminalKill(2)})
	for range 300 {
		Step(w, nil)
	}
	if _, ok := w.bookCastIndex(1); ok {
		t.Fatal("the cast never ended")
	}
	if c := spAt(t, w, 1); c.HasTarget || c.Mana >= 100 {
		t.Fatalf("the caster walks on or never paid: %+v", c.Mana)
	}
}

func TestACastInReachStartsAfterItsInstallingStep(t *testing.T) {
	w := approachWorld(t)
	w.entities[indexOfEntity(w.entities, 2)].X = 4
	orderAndBegin(w, []Command{Cast(1, 2, 1)})
	k, ok := w.bookCastIndex(1)
	if !ok || w.bookCasts[k].Phase != bookCharging || spAt(t, w, 1).X != 1 || spAt(t, w, 1).HasTarget {
		t.Fatalf("a cast in reach did not charge in place after its installing step: %+v", w.bookCasts)
	}
}

func TestACastApproachSavesAndLoads(t *testing.T) {
	w := approachWorld(t)
	armApproach(t, w, Cast(1, 2, 1))
	for range 3 {
		Step(w, nil)
	}
	back := worldRoundTripForTest(t, w)
	if back.Hash() != w.Hash() {
		t.Fatal("a reload changed the digest of a cast approach")
	}
	landed := false
	for tick := range 300 {
		a, b := StepObserved(w, nil), StepObserved(back, nil)
		if w.Hash() != back.Hash() || len(a) != len(b) {
			t.Fatalf("the reloaded approach diverged at tick %d", tick)
		}
		for _, ev := range b {
			landed = landed || ev.Caster == 1
		}
	}
	if !landed {
		t.Fatal("the reloaded approach never cast")
	}

	// The step that reaches the target installs the cast and is idle. The next
	// one begins it, though the target left the range meanwhile and a save and
	// a load stood between the two (AI-489, MAGIC-340, R2-ENGINE-926).
	for _, order := range []Command{Cast(1, 2, 1), UseScroll(1, 0, 2)} {
		w := approachWorld(t)
		item := ItemInstance{Code: 0xe10, Kind: 4, Price: 50, Effects: []ItemEffect{{Kind: 41, Operand: 1 | 60<<16}}}
		w.carried[0] = []ItemStack{StackItem(item, 1)}
		Step(w, []Command{order})
		for n := 0; n < 300 && !w.entities[0].PendingOrder.RowAdmitted; n++ {
			Step(w, nil)
		}
		if e := w.entities[0]; !e.PendingOrder.RowAdmitted || e.X == 1 || e.HasTarget {
			t.Fatalf("order %d: no installing step after a walk: %+v", order.Kind, e)
		}
		w.moveActorCell(1, 15, 8)
		w.syncFootprint(1)
		back := worldRoundTripForTest(t, w)
		back.RestoreOneShotPlayerCasts()
		for name, v := range map[string]*World{"live": w, "loaded": back} {
			Step(v, nil)
			begun := len(v.bookCasts) == 1 && v.bookCasts[0].Phase == bookCharging ||
				len(v.scrollCasts) == 1 && v.scrollCasts[0].Started
			if !begun || v.entities[0].HasTarget {
				t.Errorf("order %d, %s: the installed cast did not begin: %+v", order.Kind, name, v.entities[0])
			}
		}
		if w.Hash() != back.Hash() {
			t.Errorf("order %d: the load changed the installed cast", order.Kind)
		}
	}
}

// engageMageWorld holds a computer mage at (2,8) with a hostile fighter next
// to it and a second one far off.
func engageMageWorld(t *testing.T, known uint32, mana int32, spells ...SpellRule) *World {
	t.Helper()
	mage := spMage(1, 2, 8, 30, 100, mana, known)
	mage.Owner, mage.Speed, mage.AttackCharge, mage.AttackRelax = 2, 30, 8, 4
	near := spEnt(2, 3, 8)
	near.Owner = 1
	far := spEnt(3, 13, 8)
	far.Owner = 1
	return hlWorld(t, 7, acEnemies(t), spells, mage, near, far)
}

func TestAComputerMageCastsAtItsEngageVictim(t *testing.T) {
	for _, victim := range []EntityID{2, 3} {
		w := engageMageWorld(t, 1<<1, 100, hlArrow())
		if !w.orderAttack(0, victim) {
			t.Fatalf("victim %d: the engage refused", victim)
		}
		k, ok := w.bookCastIndex(1)
		if !ok || w.bookCasts[k].Target != victim || w.bookCasts[k].Spell != 1 {
			t.Fatalf("victim %d: the mage's cast is %+v, want spell 1 at the victim", victim, w.bookCasts)
		}
		want := bookCharging
		if victim == 3 {
			want = bookApproach
		}
		if w.bookCasts[k].Phase != want {
			t.Fatalf("victim %d: cast phase %d, want %d", victim, w.bookCasts[k].Phase, want)
		}
	}
}

func TestAComputerMageWithAnEmptyListCastsIdTwentyEight(t *testing.T) {
	slow := hlArrow()
	slow.ID, slow.ManaCost = 28, 40
	for _, holds := range []bool{true, false} {
		known := uint32(1 << 1)
		if holds {
			known |= 1 << 28
		}
		w := engageMageWorld(t, known, 0, hlArrow(), slow)
		w.orderAttack(0, 2)
		k, ok := w.bookCastIndex(1)
		switch {
		case holds && (!ok || w.bookCasts[k].Spell != 28 || w.bookCasts[k].Target != 2 || w.bookCasts[k].Phase != bookPending):
			t.Fatalf("a book holding id 28 with nothing affordable: casts %+v, want id 28 waiting for mana", w.bookCasts)
		case !holds && (ok || !w.entities[0].HasAttackTarget || w.entities[0].AttackTarget != 2):
			t.Fatalf("a book without id 28 and nothing affordable: casts %+v, want the ordinary engage", w.bookCasts)
		}
	}
}

// The yield first runs a nested planner level on the same victim: its Mind
// draw, nesting again below 30, else its book draw; the hand-back's attack
// order stands over it (AI-1094, R2-ENGINE-3585).
func TestAHighMindMageHandsThreeInTenEngagesBack(t *testing.T) {
	handed, cast, nested := 0, 0, 0
	for seed := uint64(1); seed <= 200; seed++ {
		w := engageMageWorld(t, 1<<1, 100, hlArrow())
		w.entities[0].Mind = 60
		w.rng = rng{state: seed}
		w.orderAttack(0, 2)
		_, tookCast := w.bookCastIndex(1)
		want := rng{state: seed}
		if yields := want.aiRange(100) < 30; yields == tookCast || !tookCast && !w.entities[0].HasAttackTarget {
			t.Fatalf("seed %d: yields %t, cast %t, attack %t", seed, yields, tookCast, w.entities[0].HasAttackTarget)
		}
		if tookCast {
			cast++
			continue
		}
		handed++
		for want.aiRange(100) < 30 {
			nested++
		}
		want.aiRange(1)
		if w.rng != want {
			t.Fatalf("seed %d: the draws end at %+v, want %+v", seed, w.rng, want)
		}
	}
	if handed == 0 || cast == 0 || handed+cast != 200 || handed > 90 || nested == 0 {
		t.Fatalf("over 200 seeds %d engages were handed back (%d nested yields) and %d cast", handed, nested, cast)
	}
}

// A caster seeing 3 cells walks to the arrow's range of 7 and casts there,
// unseen: the order and the approach ask the range alone, in both games
// (MAGIC-340, MAGIC-REACH-178, R2-ENGINE-1136).
func TestACastAtAnUnseenUnitStopsAtTheSpellsRange(t *testing.T) {
	for _, second := range []bool{false, true} {
		w := approachWorldSeeing(t, 3)
		if second {
			w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
		}
		if r := w.BookSpellRefusal(1, 2, 1); r != refusalTargetOutOfRange {
			t.Fatalf("second %v: refusal %q, want %q", second, r, refusalTargetOutOfRange)
		}
		events := stepRead(w, []Command{Cast(1, 2, 1)})
		if _, armed := w.bookCastIndex(1); len(events) != 0 || !armed || !spAt(t, w, 1).HasTarget {
			t.Fatalf("second %v: armed %v walking %v", second, armed, spAt(t, w, 1).HasTarget)
		}
		ev, ok := runCast(w, 300)
		if !ok || ev.Target != 2 || spAt(t, w, 2).HP >= 500 {
			t.Fatalf("second %v: the cast at an unseen unit never landed: %+v", second, ev)
		}
		if c, e := spAt(t, w, 1), spAt(t, w, 2); edgeDistance(&c, &e) != 7 {
			t.Fatalf("the caster cast from (%d,%d), %d cells off; want the arrow's range 7", c.X, c.Y, edgeDistance(&c, &e))
		}
	}
}

// A hand cast at a unit that left the map goes on to his last cell (MAGIC-949).
func TestATargetTakenOffTheMapIsCastAtWhereItLastStood(t *testing.T) {
	w := approachWorld(t)
	armApproach(t, w, Cast(1, 2, 1))
	Step(w, nil)
	if !w.takeOffMap(indexOfEntity(w.entities, 2)) {
		t.Fatal("fixture: the target did not leave the map")
	}
	if ev, ok := runCast(w, 300); !ok || ev.Target != 2 {
		t.Fatalf("the cast at a target off the map never came: %+v", ev)
	}
	for range 40 {
		Step(w, nil)
	}
	if _, ok := w.bookCastIndex(1); ok {
		t.Fatal("the order outlived its cast")
	}
	if c := spAt(t, w, 1); c.X <= 1 || c.HasTarget || c.Mana >= 100 {
		t.Fatalf("at %d, walking %v, mana %d: want him near the last cell, standing, paid", c.X, c.HasTarget, c.Mana)
	}
}

func TestADistantCastClickedDuringAStrikeIsKeptAndLands(t *testing.T) {
	for _, atCell := range []bool{false, true} {
		struck := spEnt(3, 2, 8)
		struck.Owner, struck.HP, struck.MaxHP = 2, 500, 500
		w := approachWorld(t, struck)
		if !w.attachAttack(0, 3, AttackTargetUnit, false) {
			t.Fatal("fixture: no strike")
		}
		w.entities[0].AttackPhase, w.entities[0].AttackCountdown = AttackCharging, 3
		cmd := Cast(1, 2, 1)
		if atCell {
			cmd = CastAt(1, 2, CellPoint{X: 12, Y: 8})
		}
		Step(w, []Command{cmd})
		if _, book := w.bookCastIndex(1); !book && !w.entities[0].PendingOrder.IsCastRow() {
			t.Fatalf("cell %v: the distant cast clicked during a strike was dropped", atCell)
		}
		ev, ok := runCast(w, 400)
		if !ok || ev.AtCell != atCell || !atCell && ev.Target != 2 || atCell && (ev.ToX != 12 || ev.ToY != 8) {
			t.Fatalf("cell %v: the kept cast never landed on its target: %+v %v", atCell, ev, ok)
		}
	}
}

func TestAPlayerCreatureWalksItsDistantBookCast(t *testing.T) {
	for _, cmd := range []Command{Cast(1, 2, 1), CastAt(1, 2, CellPoint{X: 12, Y: 8})} {
		w := approachWorld(t)
		w.entities[0].CreatureSpells = creatureCertainSlot(1)
		armApproach(t, w, cmd)
		ev, ok := runCast(w, 300)
		if !ok || ev.AtCell != (cmd.Kind == KindCastAt) || spAt(t, w, 1).X <= 1 {
			t.Fatalf("kind %v: the creature's distant book cast never walked and landed: %+v", cmd.Kind, ev)
		}
	}
}

func TestAFarMageWithIdTwentyEightWaitsForManaInReach(t *testing.T) {
	slow := hlArrow()
	slow.ID, slow.ManaCost = 28, 40
	w := engageMageWorld(t, 1<<28, 0, slow)
	w.entities[indexOfEntity(w.entities, 2)].Owner = 2
	w.orderAttack(0, 3)
	for tick := 1; tick <= 300; tick++ {
		w.entities[0].Mana = 0
		Step(w, nil)
		if _, ok := w.bookCastIndex(1); !ok {
			t.Fatalf("tick %d: the id-28 order was lost at (%d,%d)", tick, w.entities[0].X, w.entities[0].Y)
		}
	}
	k, _ := w.bookCastIndex(1)
	if w.bookCasts[k].Phase != bookPending || w.entities[0].X <= 2 {
		t.Fatalf("the mage at %d holds phase %d, want a walk and the order waiting for mana", w.entities[0].X, w.bookCasts[k].Phase)
	}
	w.entities[0].Mana = 100
	if ev, ok := runCast(w, 100); !ok || ev.Target != 3 || ev.Spell != 28 {
		t.Fatalf("the waiting id-28 order never cast once the mana came: %+v", ev)
	}
}
