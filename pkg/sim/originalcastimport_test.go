package sim

import "testing"

// A charge an original document holds with a weapon borrow is a release for
// a mage and stays a blow for a fighter, whose weapon spell is a rider.
func TestOriginalWeaponCastChargeIsAReleaseOnlyForAMage(t *testing.T) {
	for _, tc := range []struct {
		name string
		mana int32
		want AttackPhase
	}{{"mage", 10, AttackCasting}, {"fighter", 0, AttackCharging}} {
		t.Run(tc.name, func(t *testing.T) {
			w := pursuitEscapeWorld(t)
			w.spells = []SpellRule{{ID: 20, TargetsUnit: true, MaxRange: 10}}
			w.entities[0].WeaponSpell, w.entities[0].MaxMana, w.entities[0].Mana = 20, tc.mana, tc.mana
			if err := w.ImportOriginalActorActions([]OriginalActorAction{{Entity: 1, HasTarget: true, Target: 2, Phase: AttackCasting}}); err != nil {
				t.Fatal(err)
			}
			if got := w.entities[0].AttackPhase; got != tc.want {
				t.Fatalf("imported phase %d, want %d", got, tc.want)
			}
		})
	}
}

// A book cast's recovery countdown is the caster's CastWait (MAGIC-CADENCE-126).
func TestOriginalBookRecoveryImportsItsCountdown(t *testing.T) {
	w := pursuitEscapeWorld(t)
	if err := w.ImportOriginalActorActions([]OriginalActorAction{{Entity: 1, CastWait: 9}}); err != nil {
		t.Fatal(err)
	}
	if got := w.entities[0].CastWait; got != 9 {
		t.Fatalf("CastWait %d, want 9", got)
	}
}

// A book cast ordered and not begun starts after LOAD from its order: it
// winds up in full (SAV-1807, SAV-1880).
func TestOriginalOrderedBookCastStartsInFull(t *testing.T) {
	for _, c := range []OriginalBookCast{
		{Entity: 1, Target: 2, Spell: 1, Ordered: true},
		{Entity: 1, Spell: 2, X: 9, Y: 5, AtCell: true, Ordered: true},
	} {
		book, known := creatureBookOf(map[uint32]uint8{1: 7, 2: 7})
		w := creatureWorld(t, creatureAimRules(), [CreatureSpellSlots]CreatureSpell{}, known, book)
		w.entities[0].Mana, w.entities[0].MaxMana = 50, 50
		if n := w.ImportOriginalBookCasts([]OriginalBookCast{c}); n != 1 {
			t.Fatalf("%+v: admitted %d casts, want 1", c, n)
		}
		var held bookCast
		for tick := 1; tick <= 40 && held.Phase != bookCharging; tick++ {
			Step(w, nil)
			if at, casting := w.bookCastIndex(1); casting {
				held = w.bookCasts[at]
			}
		}
		if held.Phase != bookCharging || held.Spell != c.Spell || held.Remaining+1 < castWindupTicks(w.entities[0]) {
			t.Fatalf("%+v: cast %+v: want the ordered cast's wind-up in full", c, held)
		}
	}
}

// A computer mage whose saved order repeats a cast at a cell casts there again
// and again, across a save of ours too (SAV-1786).
func TestOriginalRepeatedCellCastGoesOn(t *testing.T) {
	book, known := creatureBookOf(map[uint32]uint8{2: 7})
	w := creatureWorld(t, creatureAimRules(), [CreatureSpellSlots]CreatureSpell{}, known, book)
	w.entities[0].Mana, w.entities[0].MaxMana = 50, 50
	// No enemy stands in sight: the order alone keeps the mage casting.
	if err := w.HeadlessPlace(2, 40, 40); err != nil {
		t.Fatal(err)
	}
	order := OriginalBookCast{Entity: 1, Spell: 2, X: 9, Y: 5, AtCell: true, Ordered: true, Retained: true}
	if n := w.ImportOriginalBookCasts([]OriginalBookCast{order}); n != 1 {
		t.Fatalf("admitted %d casts, want 1", n)
	}
	back := creatureWorld(t, creatureAimRules(), [CreatureSpellSlots]CreatureSpell{}, known, book)
	if err := back.UnmarshalBinary(mustMarshal(t, w)); err != nil {
		t.Fatal(err)
	}
	starts, charging := 0, false
	for tick := 1; tick <= 200 && starts < 2; tick++ {
		Step(back, nil)
		at, casting := back.bookCastIndex(1)
		if !casting {
			t.Fatalf("tick %d: the order ended after %d casts", tick, starts)
		}
		now := back.bookCasts[at].Phase == bookCharging
		if now && !charging {
			starts++
		}
		charging = now
	}
	if starts < 2 {
		t.Fatalf("%d casts in 200 ticks, want the order repeated", starts)
	}
}

// A book wind-up an original document holds counts on to its release at its
// unit or cell and is not charged again (SAV-1807).
func TestOriginalBookWindUpReleasesOnItsCountdown(t *testing.T) {
	for _, c := range []OriginalBookCast{
		{Entity: 1, Target: 2, Spell: 1, Countdown: 3},
		{Entity: 1, Spell: 2, X: 9, Y: 5, AtCell: true, Countdown: 3},
	} {
		book, known := creatureBookOf(map[uint32]uint8{1: 7, 2: 7})
		w := creatureWorld(t, creatureAimRules(), [CreatureSpellSlots]CreatureSpell{}, known, book)
		w.entities[0].Mana, w.entities[0].MaxMana = 50, 50
		if n := w.ImportOriginalBookCasts([]OriginalBookCast{c}); n != 1 {
			t.Fatalf("%+v: admitted %d casts, want 1", c, n)
		}
		for tick := 1; tick <= 3; tick++ {
			if _, casting := w.bookCastIndex(1); !casting {
				t.Fatalf("%+v: the cast ended before tick %d", c, tick)
			}
			Step(w, nil)
		}
		if _, casting := w.bookCastIndex(1); casting || w.entities[0].CastWait == 0 {
			t.Fatalf("%+v: no release on tick 3, wait %d", c, w.entities[0].CastWait)
		}
		if w.entities[0].Mana != 50 {
			t.Fatalf("%+v: the release left mana %d, want 50", c, w.entities[0].Mana)
		}
	}
}
