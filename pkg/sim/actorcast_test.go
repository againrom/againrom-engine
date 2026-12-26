package sim

import (
	"bytes"
	"testing"
)

func TestRedrawnOrderKeepsPaidSprayThroughLoad(t *testing.T) {
	runBothSpellGames(t, func(t *testing.T, second bool) {
		id := uint16(14)
		if second {
			id = 11
		}
		spray := SpellRule{ID: id, School: 3, ManaCost: 10, MaxRange: 8, DamageMin: 5, DamageMax: 5, TargetsUnit: true, Damaging: true, Delivery: 2, EffectSpeed: 200}
		mage := spMage(1, 4, 4, 30, 50, 50, 1<<id|1<<1)
		mage.Owner, mage.Facing, mage.DesiredFacing = 2, 64, 64
		mage.GainsXP, mage.TypeID = true, HumanTypeID
		foe := spEnt(2, 6, 4)
		foe.Owner = 3
		w := spellPowerGameWorld(t, second, 23, []SpellRule{hlArrow(), spray}, engRel(t, [3]uint32{2, 3, relationHostile}), nil, mage, foe)
		r := castRequest{issuer: castEngage, caster: 0, spell: uint32(id), aim: castAim{target: 2, victim: 2}}
		if !w.startEngageCast(r) || w.entities[0].Mana != 40 || w.entities[0].SkillXP[3] == 0 || len(w.deliveries) != 1 {
			t.Fatal("expected one paid ray at admission")
		}
		r.spell = 1
		if !w.castOwned(r) || w.bookCasts[0].Spell != 1 || w.bookCasts[0].flight().Spell != id {
			t.Fatal("the next order did not change under the spray")
		}
		for _, world := range []*World{w, cloneWorld(t, w)} {
			xp := world.entities[0].SkillXP
			released := false
			for range castPeriod {
				released = world.stepBookCast(1, nil)
			}
			if e := world.entities[0]; !released || e.Mana != 40 || e.SkillXP != xp || len(world.deliveries) != 1 {
				t.Fatalf("release %v, mana %d, experience %v, rays %d", released, e.Mana, e.SkillXP, len(world.deliveries))
			}
		}
	})
}

// castOf is the first cast event of caster id in one observed tick.
func castOf(events []CastEvent, id EntityID) (CastEvent, bool) {
	for _, e := range events {
		if e.Caster == id {
			return e, true
		}
	}
	return CastEvent{}, false
}

// With a saved motion present, the action word stays on the form of the cast
// in flight while a draw turns its order into a cell cast.
func TestTheActionWordStaysOnTheFormOfTheCastInFlight(t *testing.T) {
	book, known := creatureBookOf(map[uint32]uint8{1: 7, 2: 7})
	w := creatureWorld(t, creatureAimRules(), creatureCertainSlot(1), known, book)
	engRun(w, 1)
	w.savedMotion = &savedActorMotionState{Motions: []SavedActorMotion{{Entity: 1, Current: true}}}
	w.syncCurrentActionCarriers()
	if got := w.motionFor(1).ActorAction; got != 0xd {
		t.Fatalf("action %#x before the draw, want 0xd", got)
	}
	w.entities[w.indexOf(1)].CreatureSpells = creatureCertainSlot(2)
	w.orderAttack(w.indexOf(1), 2)
	if k, _ := w.bookCastIndex(1); !w.bookCasts[k].AtCell || !w.bookCasts[k].HoldsFlight {
		t.Fatal("the draw did not turn the order into a held cell cast")
	}
	w.syncCurrentActionCarriers()
	if got := w.motionFor(1).ActorAction; got != 0xd {
		t.Errorf("action %#x after the draw, want 0xd of the cast in flight", got)
	}
}

// A hit during the wind-up rewrites the retained order, and the cast in
// flight still releases on the operands the actor took at the install
// (AI-376, AI-1093). The next install casts the rewritten order.
func TestAHitDuringTheWindUpRewritesTheOrderAndTheCastInFlightRunsOn(t *testing.T) {
	book, known := creatureBookOf(map[uint32]uint8{1: 7, 2: 7})
	w := creatureWorld(t, creatureAimRules(), creatureCertainSlot(1), known, book)
	engRun(w, 1)
	k, ok := w.bookCastIndex(1)
	if !ok || w.bookCasts[k].Phase != bookCharging || w.bookCasts[k].Spell != 1 {
		t.Fatal("no Arrow winding up")
	}
	w.entities[w.indexOf(1)].CreatureSpells = creatureCertainSlot(2)
	w.orderAttack(w.indexOf(1), 2)
	k, _ = w.bookCastIndex(1)
	c := w.bookCasts[k]
	if c.Phase != bookCharging || c.Spell != 2 || !c.AtCell || !c.Retained {
		t.Fatalf("the hit left the order %+v, want spell 2 at a cell, retained, in the wind-up", c)
	}
	if !c.HoldsFlight || c.Flight != (ActorCast{Target: 2, Spell: 1, X: c.Flight.X, Y: c.Flight.Y}) {
		t.Fatalf("the cast in flight is %+v (held %v), want the Arrow at unit 2", c.Flight, c.HoldsFlight)
	}
	form := hlBytes(t, w)
	var back World
	if err := back.UnmarshalBinary(form); err != nil {
		t.Fatalf("UnmarshalBinary: %v", err)
	}
	if !bytes.Equal(hlBytes(t, &back), form) {
		t.Fatal("the byte form did not keep the cast in flight")
	}
	if k, ok := back.bookCastIndex(1); !ok || back.bookCasts[k] != c {
		t.Fatalf("decoded record %+v, want %+v", back.bookCasts[k], c)
	}
	var first, second CastEvent
	for tick := 0; tick < 600 && second.Caster == 0; tick++ {
		if e, ok := castOf(StepObserved(w, nil), 1); ok {
			if first.Caster == 0 {
				first = e
				k, _ := w.bookCastIndex(1)
				if r := w.bookCasts[k]; r.Phase != bookRelaxing || r.Spell != 2 || !r.HoldsFlight {
					t.Fatalf("after the release the record is %+v, want the order's recovery holding the released cast", r)
				}
				continue
			}
			second = e
		}
	}
	if first.Spell != 1 || first.Target != 2 || first.AtCell {
		t.Errorf("the cast in flight released %+v, want the Arrow at unit 2", first)
	}
	if second.Spell != 2 || !second.AtCell {
		t.Errorf("the next cast was %+v, want the rewritten order's spell 2 at a cell", second)
	}
	if k, ok := w.bookCastIndex(1); ok && w.bookCasts[k].HoldsFlight {
		t.Error("the install kept the old cast in flight")
	}
}

// A hit during a recovery that holds no order writes the retained order the
// executor reads after the recovery (AI-762, AI-764); it is not dropped.
func TestAHitDuringAOneShotRecoveryIsCastAfterTheRecovery(t *testing.T) {
	book, known := creatureBookOf(map[uint32]uint8{1: 7})
	w := creatureWorld(t, []SpellRule{hlArrow()}, creatureCertain, known, book)
	w.entities[w.indexOf(1)].AttackRelax = 4 // the recovery outlasts one step whatever is drawn
	engRun(w, 1)
	for range 400 {
		Step(w, nil)
		if k, ok := w.bookCastIndex(1); ok && w.bookCasts[k].Phase == bookRelaxing {
			break
		}
	}
	w.entities[w.indexOf(1)].CreatureSpells = [CreatureSpellSlots]CreatureSpell{{ID: 1}}
	w.orderAttack(w.indexOf(1), 2)
	wait := creatureEntity(w).CastWait
	if _, ok := w.bookCastIndex(1); ok || wait < 2 {
		t.Fatalf("the miss left no one-shot recovery (wait %d)", wait)
	}
	w.entities[w.indexOf(1)].CreatureSpells = creatureCertain
	w.orderAttack(w.indexOf(1), 2)
	k, ok := w.bookCastIndex(1)
	if !ok {
		t.Fatal("the hit during the one-shot recovery was dropped")
	}
	c := w.bookCasts[k]
	if c.Phase != bookRelaxing || c.Remaining != uint8(wait-1) || !c.Retained || !c.Complete || c.Spell != 1 || c.Target != 2 {
		t.Fatalf("the drawn order is %+v, want a retained Arrow at unit 2 waiting %d recovery ticks", c, wait-1)
	}
	if got := creatureEntity(w).CastWait; got != 0 {
		t.Errorf("the recovery is held twice: the wait still counts %d", got)
	}
	for tick := 1; tick <= 400; tick++ {
		e, ok := castOf(StepObserved(w, nil), 1)
		if !ok {
			continue
		}
		if tick < int(wait) {
			t.Fatalf("the drawn cast released at tick %d, inside the %d-tick recovery", tick, wait)
		}
		if e.Spell != 1 || e.Target != 2 {
			t.Fatalf("the drawn cast released %+v, want the Arrow at unit 2", e)
		}
		return
	}
	t.Fatal("the drawn cast never released")
}

// A cast at a cell holds no target actor, whatever the order names, and the
// cell keeps its full width. An order at a unit keeps its target.
func TestOrderCastAtCellRuleAndWidth(t *testing.T) {
	got := OrderCast(7, 300, -2, 5, true)
	if want := (ActorCast{X: 300, Y: -2, Spell: 5, AtCell: true}); got != want {
		t.Fatalf("at a cell: %+v, want %+v", got, want)
	}
	got = OrderCast(7, 300, 2, 5, false)
	if want := (ActorCast{Target: 7, X: 300, Y: 2, Spell: 5}); got != want {
		t.Fatalf("at a unit: %+v, want %+v", got, want)
	}
}

// The cast in flight of a cast at a cell that holds no flight is the same
// cast a held one gives: no target actor, the byte cell untouched.
func TestFlightOfCellCastWithoutHeldFlightHoldsNoTarget(t *testing.T) {
	c := bookCast{Caster: 1, Target: 9, Spell: 3, X: 200, Y: 17, AtCell: true}
	free := c.flight()
	c.holdFlight()
	if !c.HoldsFlight {
		t.Fatal("no flight held")
	}
	if free != c.flight() || free.Target != 0 || free.X != 200 || free.Y != 17 {
		t.Fatalf("free %+v, held %+v", free, c.flight())
	}
}
