package sim

import (
	"slices"
	"testing"
)

func TestTrainingSharesTheBlowAndItsDraws(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		hero := cbFighter(1, 4, 4, 1, 0)
		hero.Owner, hero.TypeID, hero.XPSlot, hero.MainSkill, hero.GainsXP, hero.Mind = SelfSlot, HumanTypeID, 1, 1, true, 30
		hero.Reach, hero.AlwaysHits, hero.Defence = 1, false, 500
		enemy := cbFighter(2, 5, 4, 1, 0)
		enemy.Owner, enemy.TypeID, enemy.Reach, enemy.Defence, enemy.XPValue = 3, 70, 1, 500, 400
		var draws []int32
		var ordinary uint64
		for _, tc := range []struct {
			p    int64
			want int32
		}{{-1, 0}, {0, 0}, {50, 12}, {100, 26}} {
			w := cbWorld(t, 1, hero, enemy)
			setTestGame(w, second)
			w.SetMainHeroes([]EntityID{hero.ID})
			rng := &scriptedDraws{}
			w.rng.scripted = rng
			var events []RuleEvent
			var gains []int32
			var paid []string
			if tc.p >= 0 {
				w.SetRules(w.Rules().WithDecision(RuleExperience, RuleDecision{Calls: 64, Decide: func(e RuleEvent, over bool) int64 {
					if over || e.Amount != int64(tc.want) {
						t.Fatalf("training award %+v", e)
					}
					if gains := e.Current(); len(gains) != 1 || gains[0].Amount != e.Amount {
						t.Fatal(gains)
					}
					paid = append(paid, e.Cause)
					return 0
				}}))
				w.SetRules(w.Rules().WithDecision(RuleTraining, RuleDecision{Calls: 32, Decide: func(e RuleEvent, over bool) int64 {
					if over {
						t.Fatal("unexpected limit")
					}
					events = append(events, e)
					return tc.p
				}, Trace: func(_ RuleEvent, _ int64, gain int32) {
					gains = append(gains, gain)
				}}))
			}
			w.resolveBlow(0, 1, nil)
			if xp := cbAt(t, w, 1).SkillXP[1]; xp != tc.want {
				t.Fatalf("miss %d%%: %d", tc.p, xp)
			}
			w.resolveBlow(1, 0, nil)
			got := cbAt(t, w, 1)
			if got.HP != 90 || got.SkillXP[1] != 2*tc.want {
				t.Fatalf("wound %d%%: HP %d XP %d", tc.p, got.HP, got.SkillXP[1])
			}
			if tc.p < 0 {
				draws = rng.widths
				ordinary = w.Hash()
				continue
			}
			if !slices.Equal(draws, rng.widths) || tc.p == 0 && ordinary != w.Hash() {
				t.Fatalf("%d%% changed draws or ordinary play", tc.p)
			}
			if len(events) != 2 || !events[0].Miss || events[1].Miss || events[0].Amount != 10 || events[1].Amount != 10 || events[1].Hero.HP != 90 || events[1].Enemy.ID != 2 {
				t.Fatalf("events %+v", events)
			}
			if tc.p == 0 && len(paid) != 0 || tc.p > 0 && !slices.Equal(paid, []string{"miss", "wound"}) {
				t.Fatal("training awards", paid)
			}
			if tc.p > 0 {
				w.entities[0].GainsXP = false
				w.trainBlow(0, 1, "miss", 10)
				if !slices.Equal(gains, []int32{tc.want, tc.want, 0}) {
					t.Fatalf("trace includes a refused award: %v", gains)
				}
			}
		}

		enemy.AlwaysHits = false
		enemy.SecondBase = 7
		w := cbWorld(t, 1, hero, enemy)
		setTestGame(w, second)
		w.SetMainHeroes([]EntityID{1})
		w.rng.scripted = &scriptedDraws{}
		calls := 0
		d := RuleDecision{Calls: 32, Decide: func(e RuleEvent, _ bool) int64 {
			calls++
			if e.Miss || e.Amount != 7 {
				t.Fatalf("second component: %+v", e)
			}
			return 0
		}}
		w.SetRules(w.Rules().WithDecision(RuleTraining, d))
		w.resolveBlow(1, 0, nil)
		if calls != 1 {
			t.Fatalf("secondary wound: %d calls", calls)
		}
		w.SetMainHeroes(nil)
		w.resolveBlow(1, 0, nil)
		if calls != 1 {
			t.Fatal("trained a non-party unit")
		}

		caster := wpnCaster(2, 5, 4, 1, 30, 1, 0)
		caster.Owner, caster.TypeID, caster.Mana, caster.MaxMana, caster.AlwaysHits, caster.DamageBase = 3, 70, 0, 0, true, 5
		hero.HP = 6
		makeWorld := spWorld
		if second {
			makeWorld = spSecondWorld
		}
		w = makeWorld(t, 1, []SpellRule{wpnRule(6, 6, 5)}, hero, caster)
		w.SetMainHeroes([]EntityID{1})
		w.SetRules(w.Rules().WithDecision(RuleTraining, d))
		w.resolveBlow(1, 0, nil)
		if cbAt(t, w, 1).HP > 0 || calls != 1 {
			t.Fatal("lethal rider must suppress training")
		}
	})
}
