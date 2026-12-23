package sim

import "testing"

// In the second game Stone Curse lets a step, a strike and a cast already
// begun run to their end and holds the unit from then on (R2-ENGINE-399,
// R2-ENGINE-542); the first game holds all three where they stand.
func TestStoneCurseWaitsForTheBegunActionInTheSecondGameAlone(t *testing.T) {
	t.Parallel()

	for _, second := range []bool{false, true} {
		mover := effectMage(1, 2, 2, 1<<1)
		mover.HasTarget, mover.TargetX, mover.TargetY = true, 8, 2
		mover.Speed, mover.Transit, mover.TransitTotal = 4, 2, 3
		striker := effectMage(2, 4, 4, 1<<1)
		striker.Reach, striker.DamageBase, striker.AlwaysHits, striker.AttackCharge = 1, 9, true, 2
		striker.HasAttackTarget, striker.AttackTarget = true, 3
		striker.AttackPhase, striker.AttackCountdown = AttackCharging, 2
		victim := effectMage(3, 5, 4, 0)
		caster := effectMage(4, 7, 7, 1<<1)
		caster.AttackCharge = 8
		rule := SpellRule{ID: 1, ManaCost: 2, MaxRange: 10, TargetsUnit: true, Damaging: true, DamageMin: 3, DamageMax: 3}
		ents := []Entity{mover, striker, victim, caster}
		bounds := Bounds{Width: 16, Height: 16}
		var w *World
		if second {
			w = secondWorld(t, 0x399, bounds, []SpellRule{rule}, ents...)
		} else {
			var err error
			if w, err = NewSpelledWorld(0x399, bounds, ModeCanonical, nil, ents, nil, []SpellRule{rule}); err != nil {
				t.Fatal(err)
			}
		}
		w.bookCasts = []bookCast{{Caster: 4, Target: 3, Spell: 1, X: 5, Y: 4, Remaining: 2, Phase: bookCharging, Paid: true}}
		for _, id := range []EntityID{1, 2, 4} {
			w.attached = append(w.attached, ActiveEffect{Target: id, Spell: w.stoneCurseSpell(), Kind: EffectAbsorption, Mode: EffectDuration, Remaining: 200})
		}
		hp := w.entities[2].HP
		for range 60 {
			Step(w, nil)
		}
		m, s := w.entities[0], w.entities[1]
		lost := hp - w.entities[2].HP
		if !second {
			if m.Transit != 2 || s.AttackCountdown != 2 || lost != 0 || len(w.bookCasts) != 1 || w.bookCasts[0].Remaining != 2 {
				t.Errorf("first game: transit %d, countdown %d, lost %d, casts %+v; want everything held", m.Transit, s.AttackCountdown, lost, w.bookCasts)
			}
			continue
		}
		if m.Transit != 0 || m.X != 2 {
			t.Errorf("mover at %d,%d owing %d ticks; want the step ended and no other", m.X, m.Y, m.Transit)
		}
		if !s.atLoadTurn() || lost != 9+3 {
			t.Errorf("striker phase %d, victim lost %d; want one blow and one spell, then nothing", s.AttackPhase, lost)
		}
		for _, c := range w.bookCasts {
			if c.Phase == bookCharging || c.Phase == bookRelaxing {
				t.Errorf("a cast still runs: %+v", c)
			}
		}
		for _, id := range []EntityID{1, 2, 4} {
			if !w.StoneHolds(id) {
				t.Errorf("unit %d is not held after its action ended", id)
			}
		}
	}
}
