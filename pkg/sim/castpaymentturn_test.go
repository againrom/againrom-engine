package sim

import "testing"

// turningPaymentWorld is castFacingWorld with the mage a player's and its
// Fire Arrow a projectile, a row that pays before its release.
func turningPaymentWorld(t *testing.T, second bool) *World {
	t.Helper()
	w := castFacingWorld(t, second)
	w.entities[0].Owner, w.entities[1].Owner = SelfSlot, 2
	for k := range w.spells {
		if w.spells[k].ID == 1 {
			w.spells[k].Delivery, w.spells[k].EffectSpeed = 2, 200
		}
	}
	return w
}

// scriptedTurningPaymentWorld is turningPaymentWorld's second game built with
// a second-game script, so its byte form carries the game.
func scriptedTurningPaymentWorld(t *testing.T) *World {
	t.Helper()
	mage := spMage(1, 8, 8, 30, 100, 100, 1<<1)
	mage.Owner, mage.Speed, mage.AttackCharge, mage.AttackRelax = SelfSlot, 30, 8, 4
	mage.RotationSpeed, mage.Facing, mage.DesiredFacing = 4, 0, 0
	victim := spEnt(2, 8, 10)
	victim.Owner, victim.HP, victim.MaxHP = 2, 500, 500
	rel := engRel(t, [3]uint32{1, 2, relationHostile}, [3]uint32{2, 1, relationHostile})
	arrow := hlArrow()
	arrow.Delivery, arrow.EffectSpeed = 2, 200
	s, err := newScript(ScriptROM2, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewStockedSpelledWorld(7, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{}, []Entity{mage, victim}, s, rel, nil, nil, []SpellRule{arrow})
	if err != nil {
		t.Fatal(err)
	}
	if !playsSecondGame(w) {
		t.Fatal("not a second-game World")
	}
	return w
}

// manaDebits steps w until its caster releases the Fire Arrow and returns
// each fall of the caster's mana and whether the caster faced its target on
// the tick of that fall. first is the step that carries the order, if any.
func manaDebits(t *testing.T, w *World, first []Command) (falls []int32, facing []bool) {
	t.Helper()
	falls, facing, _ = manaDebitTicks(t, w, first)
	return falls, facing
}

// manaDebitTicks is manaDebits with the step index of each fall and, as
// facing, whether the caster's facing byte equals the heading with its turn
// ended (second game) or on its turn's last step (first game).
func manaDebitTicks(t *testing.T, w *World, first []Command) (falls []int32, facing []bool, at []int) {
	t.Helper()
	cmds := first
	for k := range 120 {
		before := w.entities[0].Mana
		events := StepObserved(w, cmds)
		cmds = nil
		e := w.entities[0]
		if e.Mana < before {
			falls = append(falls, before-e.Mana)
			facing = append(facing, e.Turning() != playsSecondGame(w) && e.Facing == w.headingBetween(e, w.entities[1]))
			at = append(at, k)
		}
		for _, ev := range events {
			if ev.Caster == 1 && ev.Spell == 1 {
				return falls, facing, at
			}
		}
	}
	t.Fatal("no Fire Arrow released in 120 ticks")
	return nil, nil, nil
}

// A cast at a unit behind its caster pays its mana once, when the caster
// faces the target. In the second game the cast routine that subtracts the
// cost (R2-ENGINE-544) runs after the cast initializer (R2-ENGINE-543),
// which the order reaches only once the facing equals the heading
// (R2-ENGINE-926). In the first game the admission that subtracts it runs
// once the facing gate passes (MAGIC-340, MOVE-107): on the turn's last
// step, the tick before the countdown starts (MAGIC-TELEPORT-370), and not
// on any earlier tick.
func TestASecondGameCastPaysWhenItsCasterFacesTheTarget(t *testing.T) {
	secondPaidAt := -1
	for _, second := range []bool{false, true} {
		w := turningPaymentWorld(t, second)
		cost := hlArrow().ManaCost
		falls, facing, at := manaDebitTicks(t, w, []Command{Cast(1, 2, 1)})
		if len(falls) != 1 || falls[0] != cost {
			t.Fatalf("second %v: mana fell by %v, want once by %d", second, falls, cost)
		}
		if !facing[0] || at[0] == 0 {
			t.Fatalf("second %v: paid on step %d facing %v, want after the order, facing the target", second, at[0], facing[0])
		}
		if second {
			secondPaidAt = at[0]
		}
	}
	w := turningPaymentWorld(t, false)
	cost := hlArrow().ManaCost
	full := w.entities[0].Mana
	StepObserved(w, []Command{Cast(1, 2, 1)})
	if w.entities[0].Mana != full {
		t.Fatalf("moving target: paid at order, mana %d want %d", w.entities[0].Mana, full)
	}
	for range 4 {
		StepObserved(w, nil)
	}
	w.entities[1].X, w.entities[1].Y = 10, 8
	wantHeading := w.headingBetween(w.entities[0], w.entities[1])
	falls, facing, at := manaDebitTicks(t, w, nil)
	if len(falls) != 1 || falls[0] != cost || !facing[0] {
		t.Fatalf("moving target: falls %v facing %v at %v, want one debit of %d on heading %d", falls, facing, at, cost, wantHeading)
	}
	if w.entities[0].Facing != wantHeading {
		t.Fatalf("moving target: facing %d, want %d", w.entities[0].Facing, wantHeading)
	}

	w = turningPaymentWorld(t, false)
	w.entities[0].RotationSpeed = 21
	w.entities[0].Facing, w.entities[0].DesiredFacing = 1, 1
	StepObserved(w, []Command{Cast(1, 2, 1)})
	StepObserved(w, nil)
	w.entities[1].X, w.entities[1].Y = 10, 8
	wantHeading = w.headingBetween(w.entities[0], w.entities[1])
	before := w.entities[0].Mana
	StepObserved(w, nil)
	if e := w.entities[0]; before-e.Mana != cost || e.Facing != wantHeading || e.DrawnFacing() != wantHeading {
		t.Fatalf("mid-turn match: mana %d->%d facing %d drawn %d, want debit %d and heading %d",
			before, e.Mana, e.Facing, e.DrawnFacing(), cost, wantHeading)
	}
	if k, ok := w.bookCastIndex(1); !ok || !w.bookCasts[k].Paid || w.bookCasts[k].Remaining != castWindupTicks(w.entities[0]) {
		t.Fatalf("mid-turn match: cast %+v, want paid with full wind-up held on facing tick", w.bookCasts)
	}
	released := false
	for range 20 {
		manaBefore := w.entities[0].Mana
		for _, ev := range StepObserved(w, nil) {
			if ev.Caster == 1 && ev.Spell == 1 {
				released = true
			}
		}
		if w.entities[0].Mana != manaBefore {
			t.Fatalf("mid-turn match: second debit %d->%d", manaBefore, w.entities[0].Mana)
		}
		if released {
			break
		}
	}
	if e := w.entities[0]; !released || e.Facing != wantHeading || e.DrawnFacing() != wantHeading {
		t.Fatalf("mid-turn match release: released %v facing %d drawn %d, want heading %d",
			released, e.Facing, e.DrawnFacing(), wantHeading)
	}

	w = turningPaymentWorld(t, true)
	if !playsSecondGame(w) {
		t.Fatal("fixture: not a second-game World")
	}
	initialHeading := w.headingBetween(w.entities[0], w.entities[1])
	full = w.entities[0].Mana
	StepObserved(w, []Command{Cast(1, 2, 1)})
	if w.entities[0].Mana != full {
		t.Fatalf("second-game moving target: paid at order, mana %d want %d", w.entities[0].Mana, full)
	}
	for range 4 {
		StepObserved(w, nil)
	}
	w.entities[1].X, w.entities[1].Y = 10, 8
	liveHeading := w.headingBetween(w.entities[0], w.entities[1])
	if liveHeading == initialHeading {
		t.Fatalf("fixture: moved target kept initial heading %d", initialHeading)
	}
	var secondFalls []int32
	paidStep, paidFacing, paidTurning := -1, uint8(0), false
	released = false
	for k := 5; k < 120; k++ {
		manaBefore := w.entities[0].Mana
		events := StepObserved(w, nil)
		e := w.entities[0]
		if e.Mana < manaBefore {
			secondFalls = append(secondFalls, manaBefore-e.Mana)
			paidStep, paidFacing, paidTurning = k, e.Facing, e.Turning()
		}
		for _, ev := range events {
			if ev.Caster == 1 && ev.Spell == 1 {
				released = true
				break
			}
		}
		if released {
			break
		}
	}
	if !released || len(secondFalls) != 1 || secondFalls[0] != cost {
		t.Fatalf("second-game moving target: released %v falls %v, want once by %d", released, secondFalls, cost)
	}
	if paidStep != secondPaidAt || paidTurning || paidFacing != initialHeading {
		t.Fatalf("second-game moving target: paid at step %d turning %v facing %d, want step %d turning false facing %d",
			paidStep, paidTurning, paidFacing, secondPaidAt, initialHeading)
	}
	if w.entities[0].Facing != initialHeading {
		t.Fatalf("second-game moving target: release facing %d, want initial %d (not live %d)",
			w.entities[0].Facing, initialHeading, liveHeading)
	}
}

// A first-game cast whose caster turns first is refused for mana on the tick
// the facing gate passes, not at the order (MAGIC-340): a caster that loses
// its mana during the turn pays nothing, and the one-shot cast ends without
// a release.
func TestAFirstGameTurningCastIsRefusedForManaWhenItFaces(t *testing.T) {
	for _, move := range []bool{false, true} {
		w := turningPaymentWorld(t, false)
		StepObserved(w, []Command{Cast(1, 2, 1)})
		if k, ok := w.bookCastIndex(1); !ok || w.bookCasts[k].Paid || !w.entities[0].Turning() {
			t.Fatalf("move %v: order holds %+v, turning %v", move, w.bookCasts, w.entities[0].Turning())
		}
		w.entities[0].Mana = 1
		if move {
			for range 4 {
				StepObserved(w, nil)
			}
			w.entities[1].X, w.entities[1].Y = 10, 8
		}
		refusedAt := -1
		for k := range 60 {
			for _, ev := range StepObserved(w, nil) {
				if ev.Caster == 1 && ev.Spell == 1 {
					t.Fatalf("move %v step %d: a Fire Arrow was released without its mana", move, k)
				}
			}
			if w.entities[0].Mana < 1 {
				t.Fatalf("move %v step %d: mana %d, want no payment from 1", move, k, w.entities[0].Mana)
			}
			heading := w.headingBetween(w.entities[0], w.entities[1])
			_, ok := w.bookCastIndex(1)
			if w.entities[0].Facing != heading && !ok {
				t.Fatalf("move %v step %d: cast ended at facing %d before heading %d", move, k, w.entities[0].Facing, heading)
			}
			if w.entities[0].Facing == heading && refusedAt < 0 {
				if ok {
					t.Fatalf("move %v step %d: cast still stands on heading %d", move, k, heading)
				}
				refusedAt = k
			}
		}
		if refusedAt < 0 {
			t.Fatalf("move %v: facing never reached heading %d", move, w.headingBetween(w.entities[0], w.entities[1]))
		}
	}

	w := turningPaymentWorld(t, false)
	heading := w.headingBetween(w.entities[0], w.entities[1])
	w.entities[0].Facing, w.entities[0].DesiredFacing = heading, heading
	full := w.entities[0].Mana
	w.savedMotion = &savedActorMotionState{Motions: []SavedActorMotion{{Entity: 1, Current: true, Active: true}}}
	w.bookCasts = []bookCast{{
		Caster: 1, Target: 2, Spell: 1, X: w.entities[1].X, Y: w.entities[1].Y,
		Phase: bookCharging, Remaining: castWindupTicks(w.entities[0]), Retained: true,
	}}
	if !w.faceCastAim(0, w.bookCasts[0].flight()) || !w.castHeldNextTick(0, w.bookCasts[0]) {
		t.Fatalf("loaded step: faceCastAim=%v castHeldNextTick=%v, want both true",
			w.faceCastAim(0, w.bookCasts[0].flight()), w.castHeldNextTick(0, w.bookCasts[0]))
	}
	w.stepBookCasts(nil, nil)
	if len(w.bookCasts) != 1 || w.bookCasts[0].Phase != bookCharging || w.bookCasts[0].Paid || w.entities[0].Mana != full {
		t.Fatalf("loaded step: casts %+v mana %d, want held unpaid charging without refusal", w.bookCasts, w.entities[0].Mana)
	}
	w.savedMotion = nil
	w.entities[0].Mana = 1
	w.stepBookCasts(nil, nil)
	if len(w.bookCasts) != 1 || w.bookCasts[0].Phase != bookPending || w.entities[0].Mana != 1 {
		t.Fatalf("after loaded step: casts %+v mana %d, want pending after admission mana refusal", w.bookCasts, w.entities[0].Mana)
	}
}

// A second-game SAVE taken while the caster still turns loads and the cast
// pays once, when the turn ends; a SAVE an older engine took after paying at
// the order loads and pays nothing more.
func TestASecondGameCastSavedDuringItsTurnPaysOnce(t *testing.T) {
	for _, paidAtOrder := range []bool{false, true} {
		w := scriptedTurningPaymentWorld(t)
		cost := hlArrow().ManaCost
		StepObserved(w, []Command{Cast(1, 2, 1)})
		k, ok := w.bookCastIndex(1)
		if !ok || w.bookCasts[k].Phase != bookCharging || !w.entities[0].Turning() {
			t.Fatalf("fixture: the order holds %+v, turning %v", w.bookCasts, w.entities[0].Turning())
		}
		full := w.entities[0].Mana
		if paidAtOrder {
			rule, _ := w.bookSpell(w.entities[0], 1)
			debitBook(&w.entities[0], rule)
			w.bookCasts[k].Paid = true
		}
		back := worldRoundTripForTest(t, w)
		if !playsSecondGame(back) {
			t.Fatal("fixture: the loaded World does not run the second game")
		}
		falls, _ := manaDebits(t, back, nil)
		want := []int32{cost}
		if paidAtOrder {
			want = nil
		}
		if len(falls) != len(want) || len(want) == 1 && falls[0] != cost {
			t.Fatalf("paid at order %v: mana fell by %v after the LOAD from %d, want %v", paidAtOrder, falls, full, want)
		}
	}
}

// Every paid cast reports its start once: with a target that walks while
// the caster turns, and with a loaded step the wind-up waits for.
func TestACastReportsItsStartOnce(t *testing.T) {
	for _, second := range []bool{false, true} {
		for at := range int32(81) {
			for _, to := range []CellPoint{{X: 2, Y: 2}, {X: 14, Y: 2}, {X: 2, Y: 14}, {X: 14, Y: 14}, {X: 8, Y: 2}, {X: 14, Y: 8}} {
				from := CellPoint{X: 4 + at%9, Y: 4 + at/9}
				if from == (CellPoint{X: 8, Y: 8}) {
					continue
				}
				w := turningPaymentWorld(t, second)
				w.entities[1].X, w.entities[1].Y, w.entities[1].Speed = from.X, from.Y, 30
				cmds := []Command{MoveTo(2, to), Cast(1, 2, 1)}
				starts, released := 0, false
				for k := 0; k < 80 && !released; k++ {
					r := StepReported(w, cmds)
					cmds = nil
					starts += len(r.CastStarts)
					released = len(r.Casts) != 0
				}
				if !released || starts != 1 {
					t.Fatalf("second %v, target from %v to %v: released %v with %d starts, want 1", second, from, to, released, starts)
				}
			}
		}

		w := turningPaymentWorld(t, second)
		heading := w.headingBetween(w.entities[0], w.entities[1])
		w.entities[0].Facing, w.entities[0].DesiredFacing = heading, heading
		w.savedMotion = &savedActorMotionState{Motions: []SavedActorMotion{{Entity: 1, Current: true, Active: true}}}
		w.bookCasts = []bookCast{{Caster: 1, Target: 2, Spell: 1, X: 8, Y: 10,
			Phase: bookCharging, Remaining: castWindupTicks(w.entities[0]), Retained: true}}
		obs := &castObs{}
		w.castObservation = obs
		for k := range 5 {
			obs.held = nil
			w.stepBookCasts(obs, nil)
			if k == 2 {
				w.savedMotion = nil
			}
			w.presentAdmittedCasts()
			if k < 2 && len(obs.castStarts) != 0 {
				t.Fatalf("second %v: a start inside the loaded step", second)
			}
		}
		if len(obs.castStarts) != 1 {
			t.Fatalf("second %v: %d starts after the loaded step, want 1", second, len(obs.castStarts))
		}
	}
}
