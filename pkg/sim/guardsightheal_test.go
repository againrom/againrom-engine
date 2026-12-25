package sim

import (
	"slices"
	"testing"
)

// The guard block, the standing scan, the player mage's Heal, a strike begun at
// a unit taken off the map and a second timed potion.
func TestGuardSightHealStrikeAndPotionFollowTheOriginal(t *testing.T) {
	rel := engRel(t, [3]uint32{1, 2, 1}, [3]uint32{2, 1, 1})

	guard := engFighter(1, 1, 20, 20)
	flier := engFighter(2, 2, 21, 20)
	flier.Domain = DomainAir
	wide := engFighter(3, 2, 14, 20)
	wide.TokenSize = 2
	ground := engFighter(4, 2, 24, 20)
	w := engWorld(t, rel, guard, flier, wide, ground)
	if got := w.postCandidates(0, cell{x: 20, y: 20}); !slices.Equal(got, []int{3, 2}) {
		t.Errorf("post block = %v, want the ground unit, then the wide one", got)
	}

	near := engFighter(2, 2, 21, 20)
	w = engWorld(t, rel, engFighter(1, 1, 20, 20), near, engFighter(3, 2, 22, 20))
	w.attached = append(w.attached, ActiveEffect{Target: 2, Spell: w.hidingSpell(), Remaining: 100})
	if live, _ := w.actorCandidates(0); !slices.Equal(live, []int{2}) {
		t.Errorf("standing scan = %v, want the visible enemy alone", live)
	}
	w.entities[0].SeeInvisible = 3
	if live, _ := w.actorCandidates(0); !slices.Equal(live, []int{1, 2}) {
		t.Errorf("standing scan with a detector = %v, want both", live)
	}

	for _, second := range []bool{false, true} {
		hurt := engFighter(2, 1, 21, 20)
		hurt.Domain, hurt.HP, hurt.HealthRegenPeriod = DomainAir, 5, 100
		w = engWorld(t, rel, engFighter(1, 1, 20, 20), hurt)
		if second {
			w.game = newGameProfile(ScriptROM2)
		}
		if id, ok := w.listedHealPatient(0, SpellRule{}, 5); ok != second {
			t.Errorf("second=%v: Heal patient %d %v", second, id, ok)
		}

		first := testPotion(ItemEffect{Kind: 8, Mode: 1, Operand: 250 | 1920<<16})
		next := testPotion(ItemEffect{Kind: 8, Mode: 1, Operand: 100 | 960<<16})
		w = bookWorld(t, Entity{ID: 7, HP: 10, MaxHP: 100}, first, next)
		if second {
			w.game = newGameProfile(ScriptROM2)
		}
		if !w.usePotion(0, 0) || !w.usePotion(0, 0) {
			t.Fatal("potion refused")
		}
		want := ActiveEffect{Magnitude: 100, Remaining: 960}
		if second {
			want = ActiveEffect{Magnitude: 250, Remaining: 1920}
		}
		if got := w.ActiveEffects(); len(got) != 1 || got[0].Magnitude != want.Magnitude || got[0].Remaining != want.Remaining {
			t.Errorf("second=%v: potions = %+v", second, got)
		}
	}

	victim := engFighter(2, 2, 21, 20)
	victim.DamageBase = 0
	w = engWorld(t, rel, engFighter(1, 1, 20, 20), victim)
	Step(w, []Command{Attack(1, 2)})
	for n := 0; n < 64 && w.entities[0].AttackPhase != AttackCharging; n++ {
		Step(w, nil)
	}
	if w.entities[0].AttackPhase != AttackCharging || w.entities[1].HP != 20 {
		t.Fatalf("no strike begun: %+v", w.entities[0])
	}
	w.takeOffMap(1)
	for n := 0; n < 600; n++ {
		Step(w, nil)
	}
	if got := w.entities[1]; got.HP != 17 || !got.OffMap {
		t.Errorf("victim hp=%d offmap=%v, want one blow landed off the map", got.HP, got.OffMap)
	}
	if w.entities[0].HasAttackTarget {
		t.Errorf("the attacker still holds its victim")
	}
}
