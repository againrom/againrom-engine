package sim

import (
	"slices"
	"testing"
)

func castAnswer(spell uint16, target uint32) int64 { return int64(spell)<<32 | int64(target) }

func TestCastRuleSharesAutomaticChoices(t *testing.T) {
	for _, tc := range []struct {
		armed  uint16
		pick   uint32
		want   uint16
		target EntityID
		calls  int
	}{
		{0, 3, 2, 3, 1},
		{0, 2, 18, 1, 1},
		{0, 1, 18, 1, 1},
		{2, 2, 2, 3, 0},
	} {
		w := safeAreaWorld(t, true)
		w.entities[0].AutoSpells = AutoSpellsOf(tc.armed)
		w.entities[1].X = 6
		w.spells[0].Radius = 2
		w.SetMainHeroes([]EntityID{1})
		w.SetAutoCast(SelfSlot, AutoCastMinimum|AutoCastOwn)
		calls := 0
		w.SetRules(w.Rules().WithDecision(ruleCasting, RuleDecision{Calls: 1, Decide: func(e RuleEvent, over bool) int64 {
			calls++
			if over || e.Hero.ID != 1 || len(e.Spells) != 2 || e.Spells[0].ID != 2 || !e.Spells[0].Attack ||
				e.Spells[0].Cost != 3 || e.Spells[1].ID != 18 || e.Spells[1].Attack {
				t.Fatalf("choices %+v", e)
			}
			if ts := e.Spells[0].Targets; len(ts) != 1 || ts[0].ID != 3 {
				t.Fatalf("targets %+v", ts)
			}
			return castAnswer(2, tc.pick)
		}}))
		for !tickClocks[w.game.tickClock].scriptPassStep(w) {
			w.tick++
		}
		w.walk.mage, w.walk.mageTurn = w.castingMage()
		w.stepAutoCast(0, false, nil)
		if calls != tc.calls || len(w.bookCasts) != 1 || w.bookCasts[0].Spell != tc.want || w.bookCasts[0].Target != tc.target ||
			w.entities[0].AutoSpells.Only() != tc.armed || w.entities[0].Mana != 500 {
			t.Fatalf("%+v: calls %d, casts %+v mana %d", tc, calls, w.bookCasts, w.entities[0].Mana)
		}
	}
	eachGame(t, func(t *testing.T, second bool) {
		mage := acCaster(1, 8, 8, 8, 1<<1|1<<18, 0)
		mage.Owner, mage.Skill[1] = SelfSlot, 13
		other := mage
		other.ID, other.Y = 2, 9
		ents := []Entity{mage, other}
		for id := EntityID(3); id <= 24; id++ {
			enemy := spEnt(id, 4+int32(id-3)%8, 5+int32(id-3)/8)
			enemy.Owner = 2
			ents = append(ents, enemy)
		}
		expensive := acbShield()
		expensive.ManaCost = 9
		w := hlWorld(t, 2, acEnemies(t), []SpellRule{expensive, hlArrow()}, ents...)
		setTestGame(w, second)
		w.SetMainHeroes([]EntityID{2, 1})
		w.SetRules(w.Rules().WithDecision(ruleCasting, RuleDecision{Calls: 1, Decide: func(RuleEvent, bool) int64 { return 0 }}))
		for tick, want := range []EntityID{1, 2, 1} {
			w.tick = uint64(tick)
			if id, ok := w.castingMage(); !ok || id != want {
				t.Fatalf("tick %d, mage %d", tick, id)
			}
		}
		spells := w.castOptions(0)
		if len(spells) != 1 || spells[0].Level != 13 || spells[0].School != 1 || len(spells[0].Targets) != 20 ||
			spells[0].Targets[0].ID != 22 || spells[0].Targets[1].ID != 23 {
			t.Fatalf("ranked choices %+v", spells)
		}
		w.walk.castBudget = &castBudget{left: 1}
		if partial := w.castOptions(0); len(partial) != 0 || w.walk.castBudget.left >= 0 {
			t.Fatalf("oversized scan yielded %+v", partial)
		}
		w.walk.castBudget = nil
		m := &w.entities[0]
		m.HasAttackTarget, m.AttackTarget, m.AttackTargetKind, m.ActorState = true, 3, AttackTargetUnit, actorStateEngage
		if spells = w.castOptions(0); len(spells) != 1 || len(spells[0].Targets) != 1 || spells[0].Targets[0].ID != 3 {
			t.Fatalf("ordered target %+v", spells)
		}
	})
}

func TestPassingCastRuleKeepsDrawsAndHash(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) { passingCastRule(t, second) })
	// A series that has nothing to do leaves the cast to the rule: Shield, then
	// Protection from Fire, by each game's numbers.
	t.Run("series", func(t *testing.T) {
		eachGame(t, func(t *testing.T, second bool) {
			if second {
				passingCastRule(t, second, 27, 4)
			} else {
				passingCastRule(t, second, 18, 5)
			}
		})
	})
}

func passingCastRule(t *testing.T, second bool, series ...uint16) {
	{
		newWorld := func() (*World, *scriptedDraws) {
			w := safeAreaWorld(t, true)
			setTestGame(w, second)
			w.SetMainHeroes([]EntityID{1})
			w.entities[0].AutoSpells = AutoSpellsOf(series...)
			if series != nil {
				shield, protection := acbShield(), acbProtection()
				shield.ID, protection.ID = series[0], series[1]
				w.spells = append(w.spells[:1], shield, protection)
				if second {
					AssignSecondGameArms(w.spells)
				}
				w.entities[0].KnownSpells = 1<<2 | acsMask(series...)
			}
			w.spells[0].DamageMax = 26
			rng := &scriptedDraws{}
			w.rng.scripted = rng
			return w, rng
		}
		a, x := newWorld()
		b, y := newWorld()
		calls := 0
		b.SetRules(b.Rules().WithDecision(ruleCasting, RuleDecision{Calls: 1, Decide: func(e RuleEvent, over bool) int64 {
			if over || len(e.Spells) == 0 {
				t.Fatal("extra or empty cast call")
			}
			for _, id := range series {
				if _, stands := effectIndex(b.attached, 1, id); !stands {
					t.Fatalf("asked at tick %d before the series had cast spell %d", b.tick, id)
				}
			}
			calls++
			return 0
		}}))
		// The order at tick 8 ends the series' first wind-up; its two casts land
		// by tick 55.
		for tick := range 96 {
			var cmds []Command
			if tick == 8 {
				cmds = []Command{Cast(1, 3, 2)}
			}
			Step(a, cmds)
			Step(b, cmds)
			if a.Hash() != b.Hash() || !slices.Equal(x.widths, y.widths) {
				t.Fatalf("pass changed the world or draws at tick %d", tick)
			}
		}
		if calls == 0 {
			t.Fatal("pass was never asked")
		}
		b.entities[0].KnownSpells = 0
		before := calls
		if b.castByRule(0) || calls != before {
			t.Fatal("empty book reached the rule")
		}
	}
}

func TestCastRuleSparesFriendsAndHealsFirst(t *testing.T) {
	last := func(calls *int) RuleDecision {
		return RuleDecision{Calls: 1, Decide: func(e RuleEvent, _ bool) (answer int64) {
			*calls++
			for _, s := range e.Spells {
				if s.Attack {
					answer = castAnswer(s.ID, s.Targets[0].ID)
				}
			}
			return answer
		}, Reject: func(_ RuleEvent, reason string) { t.Error(reason) }}
	}
	ally := spEnt(4, 9, 7)
	ally.Owner = 3
	for _, tc := range []struct {
		name    string
		victim  int32
		friends []Entity
		want    uint16
	}{
		{"open", 9, nil, 2},
		{"ally beside the victim", 9, []Entity{ally}, 1},
		{"mage beside the victim", 5, nil, 1},
	} {
		w := safeAreaWorld(t, false, tc.friends...)
		w.relations.Set(SelfSlot, 3, relationLocked)
		w.spells = append([]SpellRule{hlArrow()}, w.spells...)
		w.SetMainHeroes([]EntityID{1})
		w.entities[1].X = tc.victim
		m := &w.entities[0]
		m.KnownSpells, m.AutoSpells, m.ActorState = 1<<1|1<<2, AutoSpells{}, actorStateEngage
		m.HasAttackTarget, m.AttackTarget, m.AttackTargetKind = true, 2, AttackTargetUnit
		for id := EntityID(10); id < 1810; id++ {
			far := spEnt(id, 100, 100)
			far.Owner = 2
			w.entities = append(w.entities, far)
		}
		calls := 0
		w.SetRules(w.Rules().WithDecision(ruleCasting, last(&calls)))
		w.walk.mage, w.walk.mageTurn = w.castingMage()
		w.stepAutoCast(0, false, nil)
		if calls != 1 || len(w.bookCasts) != 1 || w.bookCasts[0].Spell != tc.want || w.bookCasts[0].Target != 2 || w.entities[0].AttackTarget != 2 {
			t.Errorf("%s: calls %d, casts %+v, want spell %d", tc.name, calls, w.bookCasts, tc.want)
		}
	}

	heal := hlHeal()
	heal.ID = 24
	newWorld := func() *World {
		mage, friend, enemy := acCaster(1, 4, 8, 50, 1<<1|1<<24, 0), spEnt(2, 5, 8), spEnt(3, 9, 8)
		mage.Owner, friend.Owner, enemy.Owner = SelfSlot, SelfSlot, 2
		friend.HP, friend.HealthRegenPeriod = 95, 100
		w := hlWorld(t, 3, acEnemies(t), []SpellRule{secondRow(hlArrow()), secondRow(heal)}, mage, friend, enemy)
		setTestGame(w, true)
		w.SetMainHeroes([]EntityID{1})
		w.SetAutoCast(SelfSlot, AutoCastMinimum|AutoCastOwn)
		return w
	}
	a, b, calls := newWorld(), newWorld(), 0
	b.SetRules(b.Rules().WithDecision(ruleCasting, last(&calls)))
	var spells []uint16
	for range 200 {
		plain, ruled := StepObserved(a, nil), StepObserved(b, nil)
		if len(spells) == 0 && (calls != 0 || len(plain) != len(ruled) || a.Hash() != b.Hash()) {
			t.Fatalf("the rule came before the heal: calls %d, casts %+v", calls, ruled)
		}
		for _, cast := range ruled {
			if cast.Caster == 1 {
				spells = append(spells, cast.Spell)
			}
		}
	}
	if len(spells) < 2 || spells[0] != 24 || spells[1] != 1 {
		t.Fatalf("spells %v, want the heal and then the attack", spells)
	}
}

func castWithSetting(w *World, choose func(RuleEvent) int64) {
	fields := slices.Grow(w.Rules().LiveFields(), 1)[:1]
	fields[0].Mod, fields[0].Key = "rotation", "last"
	fields[0].Hero, fields[0].RuleOnly, fields[0].Max = true, true, 31
	r := w.Rules().WithLiveFields(fields, "rotation")
	w.SetRules(r.WithDecision(ruleCasting, RuleDecision{Calls: 1, Decide: func(e RuleEvent, _ bool) int64 {
		e.Change.Set, e.Change.Field, e.Change.Value = true, 0, 1
		return choose(e)
	}}))
}

func stageRuleLabel(e RuleEvent) {
	if e.Texts == nil {
		return
	}
	lines := slices.Grow(*e.Texts, 1)[:1]
	lines[0].Target, lines[0].Text.Words = e.Hero.ID, "ready"
	*e.Texts = lines
}

func TestCastRuleRejectsUnlistedChange(t *testing.T) {
	for _, tc := range []struct {
		name   string
		answer int64
		start  bool
		want   int32
		after  func(*World)
		reject string
	}{
		{"unlisted target", castAnswer(2, 999), false, 0, nil, "expected a listed spell and target"},
		{"unavailable lead", castAnswer(2, 3) | 1<<48, false, 0, nil, "expected an offered lead"},
		{"listed", castAnswer(2, 3), true, 1, nil, ""},
		{"pass", 0, false, 1, nil, ""},
		{"forecast limit", castAnswer(2, 3) | 1<<48, false, 0, func(w *World) {
			w.effects = []cellEffect{{Spell: 2, Cells: make([]uint16, castVisits+1)}}
		}, "cast visit limit"},
		{"short of mana at start", castAnswer(2, 3), false, 0, func(w *World) { w.entities[0].Mana = 0 }, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := safeAreaWorld(t, true)
			w.SetMainHeroes([]EntityID{1})
			w.entities[0].AutoSpells = AutoSpells{}
			w.damageObservation = &damageObservation{}
			castWithSetting(w, func(e RuleEvent) int64 {
				stageRuleLabel(e)
				if tc.after != nil {
					tc.after(w)
				}
				return tc.answer
			})
			var rejected string
			d := w.Rules().Decision(ruleCasting)
			d.Reject = func(_ RuleEvent, reason string) { rejected = reason }
			w.SetRules(w.Rules().WithDecision(ruleCasting, d))
			started := w.castByRule(0)
			if got := w.damageObservation.texts; len(got) != int(tc.want) {
				t.Fatalf("cast labels %+v, want %d", got, tc.want)
			}
			if started != tc.start || w.LiveValue(1, 0) != tc.want || rejected != tc.reject {
				t.Fatalf("cast started %v, last %d, want %d, rejection %q", started, w.LiveValue(1, 0), tc.want, rejected)
			}
		})
	}
}
