package sim

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Each unit an application of a spell reaches is told once, behind the health
// that application took, in one list with every loss of the step.
func TestEachReachedUnitIsToldOnce(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		rows := []SpellRule{
			{ID: 1, School: 1, DamageMin: 6, DamageMax: 6, TargetsUnit: true, Damaging: true},
			{ID: 2, School: 1, Area: true, DamageMin: 4, DamageMax: 4, TargetsUnit: true, Damaging: true},
			{ID: 3, School: 1, Area: true, DamageMin: 4, DamageMax: 4, TargetsUnit: true, Damaging: true},
			{ID: 6, School: 2, DamageMin: 10, DamageMax: 10, TargetsUnit: true, Restorative: true},
			{ID: 8, School: 2, Area: true, SpellDuration: 5, EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -4},
			{ID: 11, School: 5, DamageMin: 4, DamageMax: 4},
			{ID: 23, School: 3, TargetsUnit: true, SpellDuration: 5},
			{ID: 24, School: 3, TargetsUnit: true, SpellDuration: 5, EffectKind: EffectSpeed, EffectMode: EffectDuration},
			{ID: 27, School: 5, TargetsUnit: true, SpellDuration: 5}}
		if second {
			for i, id := range []uint16{1, 2, 3, 24, 6, 26, 20, 21, 28} {
				rows[i].ID = id
			}
			AssignSecondGameArms(rows)
		}
		bolt, blast, wall, heal, poison, drain, bless, haste, curse := rows[0], rows[1], rows[2], rows[3], rows[4], rows[5], rows[6], rows[7], rows[8]

		var told []string
		lossesOver, hitsOver := 0, 0
		word := func(s string) string {
			if s == "" {
				return "None"
			}
			return s
		}
		line := func(e RuleEvent, format string, rest ...any) {
			attacker := e.Hero.ID
			if e.NoHero {
				attacker = 0
			}
			told = append(told, fmt.Sprintf("%d %d ", attacker, e.Enemy.ID)+fmt.Sprintf(format, rest...))
		}
		listen := func(w *World, act func(RuleEvent)) {
			w.SetRules(w.Rules().WithDecision(RuleDamage, RuleDecision{Calls: 240, Decide: func(e RuleEvent, limit bool) int64 {
				if limit {
					lossesOver++
				} else {
					line(e, "loss %s %d", e.Cause, e.Damage)
				}
				return 0
			}}).WithDecision(RuleSpellHit, RuleDecision{Calls: 128, Decide: func(e RuleEvent, limit bool) int64 {
				if limit {
					hitsOver++
					return 0
				}
				line(e, "hit %s effect %s skill %d damage %d healed %d", word(e.Spell), word(e.Effect), e.Skill, e.Damage, e.Healed)
				if act != nil {
					act(e)
				}
				return 0
			}}))
		}
		build := func(rows []SpellRule) *World {
			var levels [skillSlots]int32
			levels[1] = 20
			fighter, mage, foe, large := awardHero(true, 24, 1, levels), awardHero(false, 24, 0, levels), awardVictim(3), awardVictim(3)
			fighter.HP, fighter.Speed, fighter.HealthRegenPeriod, foe.HealthRegenPeriod = 95, 10, 100, 100
			mage.ID, mage.Y, mage.HP = 4, 1, 50
			large.ID, large.X, large.TokenSize = 3, 2, 2
			foe.HP, foe.MaxHP, large.HP, large.MaxHP = 1000, 2000, 1000, 2000
			var s *Script
			if second {
				s = secondGameScript(t, nil, nil, nil)
			}
			w, err := NewStockedSpelledWorld(1, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{}, []Entity{fighter, foe, large, mage}, s,
				engRel(t, [3]uint32{3, SelfSlot, 1}, [3]uint32{SelfSlot, 3, 1}), nil, nil, rows)
			if err != nil {
				t.Fatal(err)
			}
			w.SetMainHeroes([]EntityID{1, 4})
			w.scripted.words = eventWords{}
			listen(w, nil)
			return w
		}
		inStep := func(w *World, run func()) {
			told, lossesOver, hitsOver = nil, 0, 0
			w.ruleCalls = RuleCalls{}
			w.scripted.inStep = true
			run()
			if len(told) != 0 {
				t.Error("told before the units had acted", told)
			}
			w.tellFacts()
			w.scripted.inStep = false
		}

		// One application after another: 3 is the mage's place, 0 his fighter's.
		w := build(rows)
		var want []string
		inStep(w, func() {
			for _, c := range []struct {
				name     string
				caster   int
				target   int
				rule     SpellRule
				skill    int
				lies     bool
				unheard  bool
				unharmed bool
			}{
				{"a point attack", 3, 1, bolt, 1, false, false, false},
				{"a heal", 3, 0, heal, 2, false, false, false},
				{"a heal at full health", 3, 0, heal, 2, false, false, true},
				{"a heal kept from an enemy", 3, 1, heal, 0, false, true, true},
				{"an effect", 3, 0, haste, 3, true, false, true},
				{"the effect again", 3, 0, haste, 3, true, false, true},
				{"a blessing", 3, 0, bless, 3, true, false, true},
				{"a curse that ends it", 3, 0, curse, 5, false, false, true},
				{"a drain", 3, 1, drain, 5, false, false, false},
				{"a spell of nobody", -1, 1, bolt, 0, false, false, false},
			} {
				before := w.entities[c.target].HP
				if !w.ordinaryEffectPayload(c.caster, c.target, c.rule, 30) {
					t.Fatal(c.name, "did not land")
				}
				lost := before - w.entities[c.target].HP
				if (lost == 0) != c.unharmed {
					t.Fatal(c.name, "took", lost)
				}
				if c.unheard {
					continue
				}
				attacker, effect := EntityID(0), "None"
				if c.caster >= 0 {
					attacker = w.entities[c.caster].ID
				}
				if c.lies {
					effect = w.spellWord(int(c.rule.ID))
				}
				pair := fmt.Sprintf("%d %d ", attacker, w.entities[c.target].ID)
				if lost > 0 {
					want = append(want, pair+fmt.Sprintf("loss spell %d", lost))
				}
				want = append(want, pair+fmt.Sprintf("hit %s effect %s skill %d damage %d healed %d", w.spellWord(int(c.rule.ID)), effect, c.skill, max(lost, 0), max(-lost, 0)))
			}
		})
		if !slices.Equal(told, want) || lossesOver+hitsOver != 0 {
			t.Fatalf("told\n%s\nwant\n%s", strings.Join(told, "\n"), strings.Join(want, "\n"))
		}

		// A healer can be paid: no enemy stands between him and his patient, even
		// when his player's relation to himself has turned hostile.
		for _, self := range []byte{0, 1} {
			w = build(rows)
			w.relations.Set(SelfSlot, SelfSlot, self)
			rule := heal
			rule.HealHostile = self != 0
			paid := 0
			listen(w, func(e RuleEvent) {
				for _, g := range e.Give(RuleRecipient{ID: 4}, 5, 0) {
					if paid++; g.Amount != 5 || g.Skill != 2 {
						t.Error("the healer was paid", g)
					}
				}
			})
			inStep(w, func() { w.ordinaryEffectPayload(3, 0, rule, 30) })
			if paid != 1 || len(told) != 1 || !strings.Contains(told[0], " skill 2 damage 0 healed 5") {
				t.Fatal("self relation", self, "told", told, "and paid the healer", paid, "times")
			}
		}

		// The losses of a pass stand before its hits, and a large unit under two
		// of the cells is one hit with the sum.
		pass := func(w *World, rule SpellRule, mode uint8) (hits []string) {
			t.Helper()
			inStep(w, func() {
				w.applyAreaCells(cellEffect{Spell: rule.ID, Power: 30, Mode: mode, Caster: 4, HasCaster: true}, rule, []uint16{cellKey(1, 0), cellKey(2, 0), cellKey(3, 0)})
			})
			for _, s := range told {
				if strings.Contains(s, " hit ") {
					hits = append(hits, s)
				} else if len(hits) != 0 {
					t.Fatal("a loss behind a hit of its pass", told)
				}
			}
			return hits
		}
		w = build(rows)
		before := []int32{w.entities[1].HP, w.entities[2].HP}
		got := pass(w, blast, areaModeBlast)
		want = nil
		for i, hp := range before {
			lost := hp - w.entities[i+1].HP
			if lost <= 0 {
				t.Fatal("the blast took nothing")
			}
			want = append(want, fmt.Sprintf("4 %d hit %s effect None skill 1 damage %d healed 0", i+2, w.spellWord(int(blast.ID)), lost))
		}
		if !slices.Equal(got, want) || len(told) != 5 {
			t.Fatalf("a blast told %q, want the hits %q", told, want)
		}

		// A wall is losses alone. A cloud is a hit when it lays its poison, not
		// when it renews it, and the later pulses are losses.
		w = build(rows)
		if got := pass(w, wall, areaModeCloud); len(got) != 0 || len(told) != 3 {
			t.Fatal("a wall told", told)
		}
		got = pass(w, poison, areaModeCloud)
		for i := range got {
			got[i], _, _ = strings.Cut(got[i], " damage")
		}
		name := w.spellWord(int(poison.ID))
		want = []string{fmt.Sprintf("4 2 hit %s effect %s skill 2", name, name), fmt.Sprintf("4 3 hit %s effect %s skill 2", name, name)}
		if !slices.Equal(got, want) {
			t.Fatalf("the cloud told %q, want the hits %q", told, want)
		}
		if got := pass(w, poison, areaModeCloud); len(got) != 0 {
			t.Fatal("the renewed poison told", got)
		}
		inStep(w, func() { w.applyPoisonAttachment(0, 1) })
		if len(told) != 1 || !strings.HasPrefix(told[0], "4 2 loss poison") {
			t.Fatal("a pulse told", told)
		}

		// A spell that moves, makes or raises a unit, or strikes a building,
		// does its work and is told to nobody.
		for _, c := range []struct {
			name  string
			skip  bool
			world func() *World
			run   func(*World) bool
			done  func(*World) bool
		}{
			{"Teleport", false, func() *World {
				rule := SpellRule{ID: 26, School: 5, ManaCost: 20, MaxRange: 16, TargetsUnit: true}
				if second {
					rule.ID = 23
					rule = secondRow(rule)
				}
				beacon := spEnt(2, 8, 8)
				beacon.Owner, beacon.Domain = 3, DomainAir
				w := hlWorld(t, 1, Relations{}, []SpellRule{rule}, effectMage(1, 2, 2, 1<<rule.ID), beacon)
				setTestGame(w, second)
				return w
			}, nil, func(w *World) bool { return w.entities[0].X == 8 && w.entities[0].Y == 8 }},
			// The first game has no Summon.
			{"Summon", !second, func() *World { return summonWorld(t, 1, 0, spEnt(2, 20, 20)) }, nil,
				func(w *World) bool { return len(w.entities) == 3 }},
			{"Control Spirit", false, func() *World {
				if second {
					return animateWorld(t, animateCorpse(2, 3))
				}
				caster, corpse := effectMage(1, 1, 1, 1<<25), spEnt(2, 2, 2)
				caster.Owner, corpse.HP, corpse.Decay = 7, -10, DecayBones
				return hlGhostWorld(t, 33, []SpellRule{csRule()}, hlGhostTemplate(), caster, corpse)
			}, nil, func(w *World) bool { return len(w.entities) == 2 && w.entities[1].ID != 2 }},
			{"a building", false, func() *World {
				w := structureAreaWorld(t, []Structure{{ID: 1, Col: 10, Row: 10, Width: 1, Height: 1, Attach: 1, Field42: 1000, MaxHealth: 1000}})
				setTestGame(w, second)
				return w
			}, func(w *World) bool {
				strike := SpellRule{ID: 1, School: 1, Damaging: true, DamageMin: 45, DamageMax: 90}
				w.applySpellDelivery(spellDelivery{Target: 1, TargetKind: AttackTargetStructure, Rule: strike, Power: 12}, nil)
				one, wide := w.structures[0].Field42, blast
				wide.DamageMin, wide.DamageMax = 45, 90
				w.applyAreaCells(cellEffect{Spell: blast.ID, Power: 12, Mode: areaModeBlast}, wide, []uint16{cellKey(10, 10)})
				return one < 1000 && w.structures[0].Field42 < one
			}, func(*World) bool { return true }},
		} {
			if c.skip {
				continue
			}
			w := c.world()
			listen(w, nil)
			inStep(w, func() {
				if c.run == nil {
					c.run = func(w *World) bool { return w.ordinaryEffectPayload(0, 1, w.spells[0], 30) }
				}
				if !c.run(w) || !c.done(w) {
					t.Fatal(c.name, "did not do its work")
				}
				if f := w.scripted.facts; len(f.list) != 0 || f.hits != 0 || f.losses != 0 || f.running.on || f.area != 0 {
					t.Fatal(c.name, "left", f)
				}
			})
			if len(told) != 0 {
				t.Fatal(c.name, "told", told)
			}
		}

		// Each kind has a limit of its own.
		w = build(rows)
		w.entities[1].HP, w.entities[1].MaxHP = 1000000, 1000000
		for _, c := range []struct {
			name                     string
			losses, hits, over, pass int
			run                      func()
		}{
			{"losses", 240, 0, 1, 0, func() { w.applySpellDamage(-1, 1, bolt, 30) }},
			{"hits", 0, 128, 0, 1, func() { w.ordinaryEffectPayload(3, 0, haste, 30) }},
			{"both", 240, 128, 1, 1, func() { w.ordinaryEffectPayload(-1, 1, bolt, 30) }},
		} {
			inStep(w, func() {
				for range 300 {
					c.run()
				}
			})
			hits := strings.Count(strings.Join(told, "\n"), " hit ")
			if len(told)-hits != c.losses || hits != c.hits || lossesOver != c.over || hitsOver != c.pass {
				t.Fatal(c.name, "told", len(told)-hits, hits, "over", lossesOver, hitsOver)
			}
		}

		// Spells in flight reach the same units after the World's own save.
		flying := slices.Clone(rows)
		for i := range flying {
			flying[i].Delivery, flying[i].EffectSpeed = 2, 20
		}
		w = build(flying)
		if !w.queuePointDelivery(3, 1, flying[0], 30) || !w.queuePointDelivery(3, 0, flying[7], 30) {
			t.Fatal("no spell took off")
		}
		raw, err := w.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		cold := new(World)
		if err := cold.UnmarshalBinary(raw); err != nil {
			t.Fatal(err)
		}
		cold.SetMainHeroes([]EntityID{1, 4})
		cold.scripted.words = eventWords{}
		listen(cold, nil)
		var heard [2][]string
		for i, w := range []*World{w, cold} {
			told = nil
			for range 60 {
				Step(w, nil)
			}
			heard[i] = told
		}
		if len(heard[0]) != 3 || !slices.Equal(heard[0], heard[1]) || w.Hash() != cold.Hash() {
			t.Fatalf("live told %q, the loaded World %q", heard[0], heard[1])
		}

		// A weapon with a spell: its blow, the harm of the spell, the hit.
		// Listening changes no World.
		fight := func() *World {
			caster := wpnCaster(1, 0, 0, bolt.ID, 30, 1, 0)
			caster.Owner, caster.MaxMana, caster.Mana, caster.DamageBase, caster.AlwaysHits = 1, 0, 0, 5, true
			victim := spEnt(2, 1, 0)
			victim.Owner, victim.HP, victim.MaxHP = 3, 1000, 1000
			w := spWorld(t, 1, rows, caster, victim)
			setTestGame(w, second)
			return w
		}
		plain, listened := fight(), fight()
		listen(listened, nil)
		told = nil
		cmds := []Command{cbOrder(1, 2)}
		for range 200 {
			Step(plain, cmds)
			Step(listened, cmds)
			cmds = nil
			if plain.Hash() != listened.Hash() {
				t.Fatal("listening changed the World at tick", listened.Tick())
			}
			if f := listened.scripted.facts; len(f.list) != 0 || f.running.on || f.area != 0 {
				t.Fatal("a step left", f)
			}
		}
		if len(told) < 3 || !strings.HasPrefix(told[0], "1 2 loss blow") || !strings.HasPrefix(told[1], "1 2 loss spell") || !strings.HasPrefix(told[2], "1 2 hit") {
			t.Fatalf("a blow with a weapon spell told %q", told)
		}
	})
}
