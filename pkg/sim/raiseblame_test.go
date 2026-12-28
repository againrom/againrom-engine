package sim

import "testing"

// A raise takes its corpse out of the unit list, or builds the ghost under the
// corpse's own id. Neither leaves a target, so no unit takes the blame.
func TestARaiseBlamesNobodyForTheConsumedCorpse(t *testing.T) {
	spirit := SpellRule{ID: 25, ManaCost: 2, TargetsUnit: true, MaxRange: 4}
	animate := secondRow(SpellRule{ID: 22, ManaCost: 2, TargetsUnit: true, MaxRange: 10})
	heal := hlHeal()
	heal.Defensive = true
	for _, tc := range []struct {
		name           string
		second, reused bool
		rule           SpellRule
	}{
		{name: "first game", rule: spirit},
		{name: "second game", second: true, rule: animate},
		{name: "second game, the corpse's own id reused", second: true, reused: true, rule: animate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			corpse := fallenBody(1, 4, 4, -15, 6)
			neutral := fallenBody(2, 6, 4, 0, 6)
			// A unit with no regeneration period takes no health from Heal.
			neutral.Owner, neutral.HealthRegenPeriod = 3, 1
			mage, healer := effectMage(3, 4, 6, 1<<22|1<<25), effectMage(4, 6, 6, 1<<6)
			mage.Owner, healer.Owner = 7, 7
			var w *World
			if tc.second {
				// Animate Dead takes a corpse of kind 2 to 4, not a fallen one.
				corpse = animateCorpse(1, DecayBones)
				neutral.X, neutral.Y = 18, 16
				mage.X, mage.Y, mage.Group, healer.X, healer.Y = 16, 18, 50, 18, 18
				w = secondWorld(t, 53, Bounds{Width: 40, Height: 40}, []SpellRule{tc.rule, heal}, corpse, neutral, mage, healer)
				zombie := NewActor(ActorDefinition{Class: 71, TypeID: 71, HP: 123, MaxHP: 123, Speed: 3, TokenSize: 1,
					NativeBasis: NativeActorBasis{}.WithBody(13), Reaction: 14, Mind: 15, Spirit: 16, ToHit: 17, Defence: 18}, ActorPlacement{})
				w.DeclareSpellCreatures([]SpellCreature{{Name: "F_Zombie.1", Actor: zombie}})
			} else {
				corpse.HP, corpse.Decay = -10, DecayBones
				w = hlGhostWorld(t, 30, []SpellRule{tc.rule, heal}, hlGhostTemplate(), corpse, neutral, mage, healer)
			}
			if tc.reused {
				w.joinReuseList(1, false)
			}
			if !w.ordinaryEffect(2, 0, tc.rule, 17) || len(w.entities) != 4 {
				t.Fatalf("the corpse was not raised: %+v", actorKinds(w))
			}
			if tc.reused && indexOfEntity(w.entities, 1) < 0 {
				t.Fatalf("the raise did not take the corpse id: %+v", actorKinds(w))
			}
			for _, e := range w.entities {
				if e.HasKillCredit || e.KillCreditSource != 0 || e.KillCreditSpell != 0 {
					t.Errorf("unit %d is blamed: source %d spell %d", e.ID, e.KillCreditSource, e.KillCreditSpell)
				}
			}
			rel := w.Relations()
			if rel.Hostile(3, 7) || rel.Hostile(7, 3) {
				t.Error("the raise changed the diplomacy between the neutral and the mage's player")
			}
			ni, hi := indexOfEntity(w.entities, 2), indexOfEntity(w.entities, 4)
			if !w.ordinaryEffect(hi, ni, heal, 0) || w.entities[ni].HP <= 0 {
				t.Errorf("the healer did not bring the neutral up: health %d", w.entities[ni].HP)
			}
		})
	}
}
