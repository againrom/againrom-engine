package sim

import (
	"slices"
	"strings"
	"testing"
)

func castAnswer(spell uint16, target uint32) int64 { return int64(spell)<<32 | int64(target) }

func TestWalkCastStopsOncePerStep(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		heal := hlHeal()
		heal.ManaCost, heal.DamageMin, heal.DamageMax = 2, 10, 11
		const healGain = 15 + 1
		if second {
			heal.ID = 24
		}
		spells := []SpellRule{hlArrow(), heal}
		if second {
			AssignSecondGameArms(spells)
		}
		world := func(pair bool) *World {
			mage := acCaster(1, 3, 4, 50, 1<<1|1<<heal.ID, 0)
			mage.Owner, mage.Speed, mage.MaxHP = SelfSlot, 16, 1000
			mage.Skill[heal.School] = 15
			mage.HealthRegenPeriod, mage.HealthRegeneration = 100, -100
			mage.AttackCharge, mage.AttackRelax = 5, 3
			party := []Entity{mage}
			if pair {
				mage.ID, mage.Y = 2, 8
				party = append(party, mage)
			}
			foe := spEnt(3, 6, 6)
			foe.Owner = 2
			w := hlWorld(t, 7, acEnemies(t), spells, append(party, foe)...)
			setTestGame(w, second)
			w.SetMainHeroes([]EntityID{1, 2}[:len(party)])
			w.SetAutoCast(SelfSlot, AutoCastMinimum|AutoCastOwn)
			return w
		}
		listen := func(w *World, choose func(RuleEvent) int64) {
			w.SetRules(w.Rules().WithDecision(ruleWalkCasting, RuleDecision{Calls: 8, Decide: func(e RuleEvent, over bool) int64 {
				if over || e.Attacks != nil || len(e.Spells) != 1 || e.Spells[0].Attack ||
					e.Spells[0].ID != heal.ID || len(e.Spells[0].Targets) != 1 || e.Spells[0].Targets[0].ID != e.Hero.ID {
					t.Fatalf("unexpected walk choices for %d: %+v", e.Hero.ID, e.Spells)
				}
				return choose(e)
			}}))
		}
		w := world(true)
		var calls [2][]uint64
		var previous [2]uint16
		listen(w, func(e RuleEvent) int64 {
			i := e.Hero.ID - 1
			m := w.entities[i]
			if previous[i] != 1 || m.Transit != 0 || !m.HasTarget || m.TargetX != 7 || m.TargetY != m.Y ||
				m.X != 4+int32(len(calls[i])) || m.X >= m.TargetX {
				t.Fatalf("hero %d called at %d,%d in transit %d -> %d, target %d,%d", m.ID, m.X, m.Y, previous[i], m.Transit, m.TargetX, m.TargetY)
			}
			calls[i] = append(calls[i], e.Tick)
			return castAnswer(heal.ID, e.Hero.ID)
		})
		cmds := []Command{acMove(1, 7, 4), acMove(2, 7, 8)}
		var healedOnWay [2]bool
		for range 600 {
			for i := range previous {
				previous[i] = w.entities[i].Transit
			}
			Step(w, cmds)
			cmds = nil
			done := true
			for i := range previous {
				m := w.entities[i]
				if m.X == 7 && !m.HasTarget && m.Transit == 0 {
					continue
				}
				done = false
				if w.orderStateAt(i).ownsBody() && (m.Transit != 0 || !m.HasTarget || m.TargetX != 7 || m.TargetY != m.Y) {
					t.Fatalf("cast lost the walk of %d", m.ID)
				}
				if m.X < 7 && m.HP > 100 {
					healedOnWay[i] = true
				}
			}
			if done {
				break
			}
		}
		for i := range previous {
			m := w.entities[i]
			if m.X != 7 || m.Y != 4+4*int32(i) || m.HasTarget || m.Transit != 0 || !healedOnWay[i] ||
				m.HP != 100+3*healGain || len(calls[i]) != 3 || calls[i][0] != calls[0][0] {
				t.Fatalf("hero %d at %d,%d HP %d, healed on the way %t, calls %v", m.ID, m.X, m.Y, m.HP, healedOnWay[i], calls)
			}
		}

		redirect := world(false)
		listen(redirect, func(e RuleEvent) int64 { return castAnswer(heal.ID, e.Hero.ID) })
		move := []Command{acMove(1, 7, 4)}
		changed, healed := false, false
		for range 600 {
			Step(redirect, move)
			move = nil
			m := redirect.entities[0]
			if !changed {
				if _, _, charging := redirect.CastWindUp(1); charging {
					move = []Command{acMove(1, 4, 8)}
					changed = true
				}
				continue
			}
			if !healed {
				if m.X != 4 || m.Y != 4 || m.Transit != 0 {
					t.Fatal("new move interrupted the cast")
				}
				healed = m.HP == 100+healGain
			}
			if !m.HasTarget && m.Transit == 0 {
				break
			}
		}
		if m := redirect.entities[0]; !healed || m.X != 4 || m.Y != 8 || m.HasTarget || m.Transit != 0 {
			t.Fatalf("new move ended at %d,%d, healed %t", m.X, m.Y, healed)
		}

		for _, answer := range []int64{0, castAnswer(1, 3)} {
			a, b := world(false), world(false)
			x, y := &scriptedDraws{}, &scriptedDraws{}
			a.rng.scripted, b.rng.scripted = x, y
			asked := 0
			listen(b, func(RuleEvent) int64 { asked++; return answer })
			move := []Command{acMove(1, 7, 4)}
			for range 200 {
				Step(a, move)
				Step(b, move)
				move = nil
				if a.Hash() != b.Hash() || !slices.Equal(x.widths, y.widths) {
					t.Fatalf("answer %d changed the world or draws at %d", answer, a.Tick())
				}
			}
			if asked != 3 {
				t.Fatalf("answer %d, calls %d", answer, asked)
			}
		}

		for _, state := range []string{"attack", "pickup", "collect", "retreat", "support", "escort", "computer", "new move", "assigned", "idle", "reserve"} {
			w := world(false)
			Step(w, []Command{acMove(1, 7, 4)})
			for w.entities[0].Transit != 1 && w.Tick() < 100 {
				Step(w, nil)
			}
			m := &w.entities[0]
			if m.Transit != 1 {
				t.Fatal("no crossing")
			}
			asked := false
			listen(w, func(RuleEvent) int64 { asked = true; return 0 })
			switch state {
			case "attack":
				m.HasAttackTarget, m.AttackTarget, m.AttackTargetKind = true, 3, AttackTargetUnit
			case "pickup":
				m.PendingOrder.Kind = PendingPickup
			case "collect":
				m.PendingOrder.Kind = PendingCollect
			case "retreat":
				m.ActorState = actorStateRetreat
			case "support":
				m.ActorState = actorStateSupport
			case "escort":
				m.ActorState, m.HasEscortTarget, m.EscortTarget = actorStateFollow, true, 3
			case "computer":
				m.Owner = 2
			case "assigned":
				m.AutoSpells = AutoSpellsOf(heal.ID)
				m.Mana = heal.ManaCost
				w.SetAutoCast(SelfSlot, 0)
			case "idle", "reserve":
				w.SetAutoCast(SelfSlot, 0)
				if state == "reserve" {
					m.Mana = heal.ManaCost
				}
			}
			if state == "new move" {
				Step(w, []Command{acMove(1, 8, 4)})
			} else {
				scratch := tickRouteScratch(w)
				w.runUnitPart(unitMovement, 0, &unitRun{id: 1}, scratch, &stepRun{})
				releaseRouteScratch(scratch)
			}
			if w.entities[0].Transit != 0 || asked != (state == "assigned" || state == "idle") {
				t.Fatalf("%s: transit %d, called %t", state, w.entities[0].Transit, asked)
			}
		}
	})
}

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
		spells := w.castOptions(0, ruleCasting)
		if len(spells) != 1 || spells[0].Level != 13 || spells[0].School != 1 || len(spells[0].Targets) != 20 ||
			spells[0].Targets[0].ID != 22 || spells[0].Targets[1].ID != 23 {
			t.Fatalf("ranked choices %+v", spells)
		}
		w.walk.castBudget = &castBudget{left: 1}
		if partial := w.castOptions(0, ruleCasting); len(partial) != 0 || w.walk.castBudget.left >= 0 {
			t.Fatalf("oversized scan yielded %+v", partial)
		}
		w.walk.castBudget = nil
		m := &w.entities[0]
		m.HasAttackTarget, m.AttackTarget, m.AttackTargetKind, m.ActorState = true, 3, AttackTargetUnit, actorStateEngage
		if spells = w.castOptions(0, ruleCasting); len(spells) != 1 || len(spells[0].Targets) != 1 || spells[0].Targets[0].ID != 3 {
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
		if b.castByRule(0, ruleCasting) || calls != before {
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
		{"unlisted target after a mod that passed", castAnswer(2, 999), false, 1, nil, "expected a listed spell and target"},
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
				if strings.HasSuffix(tc.name, "passed") {
					passed := *e.Change
					e.Change.Set, e.Change.Next = false, &passed
				}
				if tc.after != nil {
					tc.after(w)
				}
				return tc.answer
			})
			var rejected string
			d := w.Rules().Decision(ruleCasting)
			d.Reject = func(_ RuleEvent, reason string) { rejected = reason }
			w.SetRules(w.Rules().WithDecision(ruleCasting, d))
			started := w.castByRule(0, ruleCasting)
			labels := int(tc.want)
			if tc.reject != "" {
				labels = 0
			}
			if got := w.damageObservation.texts; len(got) != labels {
				t.Fatalf("cast labels %+v, want %d", got, labels)
			}
			if started != tc.start || w.LiveValue(1, 0) != tc.want || rejected != tc.reject {
				t.Fatalf("cast started %v, last %d, want %d, rejection %q", started, w.LiveValue(1, 0), tc.want, rejected)
			}
		})
	}
}
