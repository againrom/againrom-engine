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
// facing, whether the caster's facing byte equals the heading on its turn's
// last step.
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
			facing = append(facing, e.Turning() && e.Facing == w.headingBetween(e, w.entities[1]))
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
// faces the target. The admission that subtracts it runs once the facing gate
// passes (MAGIC-340, MOVE-107, R2-ENGINE-544, R2-ENGINE-926): on the turn's
// last step, the tick before the countdown starts (MAGIC-TELEPORT-370), and
// not on any earlier tick. Both games run it alike.
func TestACastPaysWhenItsCasterFacesTheTarget(t *testing.T) {
	for _, second := range []bool{false, true} {
		castPaysFacingItsTarget(t, second)
	}
}

func castPaysFacingItsTarget(t *testing.T, second bool) {
	t.Helper()
	w := turningPaymentWorld(t, second)
	cost := hlArrow().ManaCost
	falls, facing, at := manaDebitTicks(t, w, []Command{Cast(1, 2, 1)})
	if len(falls) != 1 || falls[0] != cost {
		t.Fatalf("second %v: mana fell by %v, want once by %d", second, falls, cost)
	}
	if !facing[0] || at[0] == 0 {
		t.Fatalf("second %v: paid on step %d facing %v, want after the order, facing the target", second, at[0], facing[0])
	}
	w = turningPaymentWorld(t, second)
	full := w.entities[0].Mana
	orderAndBegin(w, []Command{Cast(1, 2, 1)})
	if w.entities[0].Mana != full {
		t.Fatalf("second %v: moving target: paid at order, mana %d want %d", second, w.entities[0].Mana, full)
	}
	for range 4 {
		StepObserved(w, nil)
	}
	w.entities[1].X, w.entities[1].Y = 10, 8
	wantHeading := w.headingBetween(w.entities[0], w.entities[1])
	falls, facing, at = manaDebitTicks(t, w, nil)
	if len(falls) != 1 || falls[0] != cost || !facing[0] {
		t.Fatalf("second %v: moving target: falls %v facing %v at %v, want one debit of %d on heading %d", second, falls, facing, at, cost, wantHeading)
	}
	if w.entities[0].Facing != wantHeading {
		t.Fatalf("second %v: moving target: facing %d, want %d", second, w.entities[0].Facing, wantHeading)
	}

	w = turningPaymentWorld(t, second)
	w.entities[0].RotationSpeed = 21
	w.entities[0].Facing, w.entities[0].DesiredFacing = 1, 1
	orderAndBegin(w, []Command{Cast(1, 2, 1)})
	StepObserved(w, nil)
	w.entities[1].X, w.entities[1].Y = 10, 8
	wantHeading = w.headingBetween(w.entities[0], w.entities[1])
	before := w.entities[0].Mana
	StepObserved(w, nil)
	if e := w.entities[0]; before-e.Mana != cost || e.Facing != wantHeading || e.DrawnFacing() != wantHeading {
		t.Fatalf("second %v: mid-turn match: mana %d->%d facing %d drawn %d, want debit %d and heading %d", second,
			before, e.Mana, e.Facing, e.DrawnFacing(), cost, wantHeading)
	}
	if k, ok := w.bookCastIndex(1); !ok || !w.bookCasts[k].Paid || w.bookCasts[k].Remaining != castWindupTicks(w.entities[0]) {
		t.Fatalf("second %v: mid-turn match: cast %+v, want paid with full wind-up held on facing tick", second, w.bookCasts)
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
			t.Fatalf("second %v: mid-turn match: second debit %d->%d", second, manaBefore, w.entities[0].Mana)
		}
		if released {
			break
		}
	}
	if e := w.entities[0]; !released || e.Facing != wantHeading || e.DrawnFacing() != wantHeading {
		t.Fatalf("second %v: mid-turn match release: released %v facing %d drawn %d, want heading %d", second,
			released, e.Facing, e.DrawnFacing(), wantHeading)
	}
}

// A cast whose caster turns first asks for its mana on the tick the facing
// gate passes, not at the order. Short of the cost it pays nothing, starts no
// countdown and is asked again (MAGIC-340, R2-ENGINE-543): it goes on once the
// mana suffices, or ends after the game's last retry.
func TestATurningCastShortOfManaEndsAtTheThirdPass(t *testing.T) {
	for _, second := range []bool{false, true} {
		for _, paid := range []bool{false, true} {
			w := turningPaymentWorld(t, second)
			orderAndBegin(w, []Command{Cast(1, 2, 1)})
			if k, ok := w.bookCastIndex(1); !ok || w.bookCasts[k].Paid || !w.entities[0].Turning() {
				t.Fatalf("second %v: order holds %+v, turning %v", second, w.bookCasts, w.entities[0].Turning())
			}
			w.entities[0].Mana, w.entities[0].ManaRegenPeriod = 1, 0
			faced, asked := -1, 0
			for k := 0; k < 60; k++ {
				StepObserved(w, nil)
				at, ok := w.bookCastIndex(1)
				if !ok {
					break
				}
				if w.bookCasts[at].Paid || w.entities[0].Mana != 1 {
					t.Fatalf("second %v step %d: casts %+v mana %d, want an unpaid cast", second, k, w.bookCasts, w.entities[0].Mana)
				}
				if w.bookCasts[at].Phase == bookPending {
					if asked++; faced < 0 {
						faced = k
					}
				}
				if paid && asked == 2 {
					w.entities[0].Mana = 50
					break
				}
			}
			if e := w.entities[0]; faced < 0 || e.Facing != w.headingBetween(e, w.entities[1]) {
				t.Fatalf("second %v: the short caster faces %d and never asked again", second, e.Facing)
			}
			if paid {
				if falls, _ := manaDebits(t, w, nil); len(falls) != 1 || falls[0] != hlArrow().ManaCost {
					t.Fatalf("second %v: mana fell by %v, want once by %d", second, falls, hlArrow().ManaCost)
				}
				continue
			}
			want := 4
			if second {
				want = 3
			}
			if _, ok := w.bookCastIndex(1); ok || asked != want {
				t.Fatalf("second %v: order stood %d steps after the turn, want %d", second, asked, want)
			}
		}

		w := turningPaymentWorld(t, second)
		heading := w.headingBetween(w.entities[0], w.entities[1])
		w.entities[0].Facing, w.entities[0].DesiredFacing = heading, heading
		full := w.entities[0].Mana
		w.savedMotion = &savedActorMotionState{Motions: []SavedActorMotion{{Entity: 1, Current: true, Active: true}}}
		w.bookCasts = []bookCast{{
			Caster: 1, Target: 2, Spell: 1, X: w.entities[1].X, Y: w.entities[1].Y,
			Phase: bookCharging, Remaining: castWindupTicks(w.entities[0]), Retained: true,
		}}
		if !w.faceCastAim(0, w.bookCasts[0].flight()) || !w.castHeldNextTick(0, w.bookCasts[0]) {
			t.Fatalf("second %v: a loaded step does not hold the cast", second)
		}
		stepBooks(w, nil)
		if len(w.bookCasts) != 1 || w.bookCasts[0].Phase != bookCharging || w.bookCasts[0].Paid || w.entities[0].Mana != full {
			t.Fatalf("second %v: loaded step: casts %+v mana %d, want held unpaid charging", second, w.bookCasts, w.entities[0].Mana)
		}
	}
}

// A second-game SAVE taken while the caster still turns loads and the cast
// pays once, when the turn ends; a SAVE an older engine took after paying at
// the order loads and pays nothing more.
func TestASecondGameCastSavedDuringItsTurnPaysOnce(t *testing.T) {
	for _, paidAtOrder := range []bool{false, true} {
		w := scriptedTurningPaymentWorld(t)
		cost := hlArrow().ManaCost
		orderAndBegin(w, []Command{Cast(1, 2, 1)})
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

func TestShortBookOrderStopsBeforeTheThirdTry(t *testing.T) {
	w := scriptedTurningPaymentWorld(t)
	w.entities[0].Mana, w.entities[0].ManaRegenPeriod = 1, 0
	stepAndRead(w, Cast(1, 2, 1))
	Step(w, nil)
	if !w.entities[0].PendingOrder.RowAdmitted || len(w.bookCasts) != 0 {
		t.Fatalf("setup: order %+v casts %+v", w.entities[0].PendingOrder, w.bookCasts)
	}
	Step(w, nil)
	if len(w.bookCasts) != 1 || w.bookCasts[0].Progress != 1 || !w.bookCasts[0].Complete {
		t.Fatalf("first refusal: %+v", w.bookCasts)
	}
	back := worldRoundTripForTest(t, w)
	if err := back.RestoreActions(actionCopy(t, w.Actions()), nil); err != nil {
		t.Fatal(err)
	}
	legacy := worldRoundTripForTest(t, w)
	legacy.bookCasts[0].Progress = 3
	legacy = worldRoundTripForTest(t, legacy)
	Step(legacy, nil)
	if len(legacy.bookCasts) != 0 {
		t.Fatal("old third refusal still pending")
	}
	for _, peer := range []*World{w, back} {
		Step(peer, nil)
		if len(peer.bookCasts) != 1 || peer.bookCasts[0].Progress != 2 {
			t.Fatalf("second refusal: %+v", peer.bookCasts)
		}
		peer.entities[0].Mana = 50
		Step(peer, nil)
		if len(peer.bookCasts) != 0 || peer.entities[0].Mana != 50 {
			t.Fatalf("third pass: %+v mana %d", peer.bookCasts, peer.entities[0].Mana)
		}
	}
	if w.Hash() != back.Hash() {
		t.Fatal("restore changed continuation")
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
			stepBooks(w, obs)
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
