package sim

import (
	"fmt"
	"slices"
	"testing"
)

// Each loss of health by a blow, a spell or poison reaches the scripts once, in
// order, behind the acts of the units, and nothing else does.
func TestEachLossOfHealthIsToldOnce(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		bolt := wpnRule(6, 6, 5)
		bolt.School = 1
		rows := []SpellRule{bolt,
			{ID: 3, School: 1, Area: true, DamageMin: 4, DamageMax: 4, TargetsUnit: true, Damaging: true},
			{ID: 8, School: 2, EffectKind: EffectHealth, EffectMode: EffectContinuous},
			{ID: 11, School: 5, DamageMin: 4, DamageMax: 4}}
		if second {
			rows[2].ID, rows[3].ID = 6, 26
			AssignSecondGameArms(rows)
		}
		bolt, wall, poison, drain := rows[0], rows[1], rows[2], rows[3]

		var told []string
		over := 0
		listen := func(w *World, act func(RuleEvent)) {
			w.SetRules(w.Rules().WithDecision(RuleDamage, RuleDecision{Calls: 240, Decide: func(e RuleEvent, limit bool) int64 {
				if limit {
					over++
					return 0
				}
				attacker := e.Hero.ID
				if e.NoHero {
					attacker = 0
				}
				told = append(told, fmt.Sprintf("%d %d %s %q %d skill %d felled %t", attacker, e.Enemy.ID, e.Cause, e.Spell, e.Damage, e.Skill, e.Felled))
				if act != nil {
					act(e)
				}
				return 0
			}}))
		}
		build := func() *World {
			var levels [skillSlots]int32
			levels[1] = 20
			fighter, mage, victim, other := awardHero(true, 24, 1, levels), awardHero(false, 24, 0, levels), awardVictim(3), awardVictim(3)
			fighter.DamageBase, fighter.AlwaysHits = 5, true
			mage.ID, mage.Y, mage.HP = 4, 1, 50
			other.ID, other.X, other.TokenSize = 3, 2, 2
			victim.HP, victim.MaxHP, other.HP, other.MaxHP = 1000, 1000, 1000, 1000
			w := spWorld(t, 1, rows, fighter, victim, other, mage)
			setTestGame(w, second)
			w.SetMainHeroes([]EntityID{1, 4})
			w.scripted.words = eventWords{}
			listen(w, nil)
			return w
		}
		inStep := func(w *World, run func()) {
			told, over = nil, 0
			w.ruleCalls = RuleCalls{}
			w.scripted.inStep = true
			run()
			if len(told) != 0 {
				t.Error("told before the units had acted", told)
			}
			w.tellFacts()
			w.scripted.inStep = false
			if len(w.scripted.facts.list) != 0 || w.scripted.facts.lossesOver {
				t.Error("a note is left", w.scripted.facts)
			}
		}

		w := build()
		var want []string
		lost := int32(0)
		inStep(w, func() {
			for _, c := range []struct {
				attacker EntityID
				cause    string
				spell    uint16
				skill    int
				run      func()
			}{
				{1, "blow", 0, 1, func() { w.applyBlow(0, 1, nil) }},
				{4, "spell", bolt.ID, 1, func() { w.applySpellDamage(3, 1, bolt, 30) }},
				{4, "spell", bolt.ID, 0, func() { w.applyPointEffect(3, 1, bolt, EffectHealth, -3, 0, 0) }},
				{4, "poison", poison.ID, 2, func() {
					w.attached = []ActiveEffect{{Target: 2, Caster: 4, HasCaster: true, Spell: poison.ID, Kind: EffectHealth,
						Mode: EffectContinuous, Magnitude: -4, Remaining: 8}}
					w.applyPoisonAttachment(0, 1)
				}},
				{4, "spell", drain.ID, 5, func() { w.applyDrainLife(3, 1, drain, 30) }},
				{0, "spell", bolt.ID, 0, func() { w.applySpellDamage(-1, 1, bolt, 30) }},
			} {
				before := w.entities[1].HP
				c.run()
				lost = before - w.entities[1].HP
				if lost <= 0 {
					t.Fatalf("%s %d took no health", c.cause, c.spell)
				}
				word := ""
				if c.spell != 0 {
					word = w.spellWord(int(c.spell))
				}
				want = append(want, fmt.Sprintf("%d 2 %s %q %d skill %d felled false", c.attacker, c.cause, word, lost, c.skill))
			}
		})
		if !slices.Equal(told, want) || over != 0 {
			t.Fatalf("told %q, want %q", told, want)
		}

		// The last bolt fells the unit, the next one wounds the body. An empty
		// spell and an empty blow take nothing.
		empty := bolt
		empty.DamageMin, empty.DamageMax = 0, 0
		w.entities[1].HP = lost - 1
		inStep(w, func() {
			w.applySpellDamage(-1, 1, bolt, 30)
			w.applySpellDamage(-1, 1, bolt, 30)
			w.applySpellDamage(-1, 2, empty, 30)
			w.entities[0].DamageBase = 0
			w.applyBlow(0, 2, nil)
		})
		word := w.spellWord(int(bolt.ID))
		if want := []string{fmt.Sprintf("0 2 spell %q %d skill 0 felled true", word, lost), fmt.Sprintf("0 2 spell %q %d skill 0 felled false", word, lost)}; !slices.Equal(told, want) {
			t.Fatalf("told %q, want %q", told, want)
		}

		// One his own poison fells is still its attacker in that loss.
		w = build()
		w.entities[1].HP = 3
		w.attached = []ActiveEffect{{Target: 2, Caster: 2, HasCaster: true, Spell: poison.ID, Kind: EffectHealth,
			Mode: EffectContinuous, Magnitude: -4, Remaining: 8}}
		inStep(w, func() { w.applyPoisonAttachment(0, 1) })
		if want := []string{fmt.Sprintf("2 2 poison %q 4 skill 0 felled true", w.spellWord(int(poison.ID)))}; !slices.Equal(told, want) {
			t.Fatalf("told %q, want %q", told, want)
		}

		// An area tells each unit of each pass, a large one for each cell.
		w = build()
		inStep(w, func() {
			for range 2 {
				w.applyAreaCells(cellEffect{Spell: wall.ID, Power: 30, Mode: areaModeCloud, Caster: 4, HasCaster: true}, wall, []uint16{cellKey(1, 0), cellKey(2, 0), cellKey(3, 0)})
			}
		})
		var hurt []string
		for _, s := range told {
			hurt = append(hurt, s[:len("4 2 spell")])
		}
		if want := []string{"4 2 spell", "4 3 spell", "4 3 spell", "4 2 spell", "4 3 spell", "4 3 spell"}; !slices.Equal(hurt, want) {
			t.Fatalf("the area told %q, want %q", told, want)
		}

		// What a script takes starts no event.
		w = build()
		listen(w, func(e RuleEvent) {
			if _, ok := e.Act.Modify(eventTarget{Recipient: RuleRecipient{ID: e.Enemy.ID}}, eventField{Kind: "hp"}, -1); !ok {
				t.Error("the script did not wound")
			}
		})
		inStep(w, func() { w.applySpellDamage(-1, 1, bolt, 30) })
		if hp := w.entities[1].HP; len(told) != 1 || hp != 1000-lost-1 {
			t.Fatal("the wound of a script", told, hp)
		}

		// Nor does the damage of an order.
		w = build()
		told = nil
		Step(w, []Command{Damage(2, 5)})
		if len(told) != 0 || w.entities[1].HP >= 1000 {
			t.Fatal("an order told", told, w.entities[1].HP)
		}

		// Past the limit losses are left out and named once.
		w = build()
		w.entities[1].HP, w.entities[1].MaxHP = 1000000, 1000000
		inStep(w, func() {
			for range 300 {
				w.applySpellDamage(-1, 1, bolt, 30)
				if n := len(w.scripted.facts.list); n > 240 {
					t.Fatal("the list holds", n)
				}
			}
		})
		if len(told) != 240 || over != 1 {
			t.Fatal("told", len(told), "over", over)
		}

		// A weapon with a spell is two losses. Listening changes no World.
		fight := func() *World {
			caster := wpnCaster(1, 0, 0, bolt.ID, 30, 1, 0)
			caster.Owner, caster.MaxMana, caster.Mana, caster.DamageBase, caster.AlwaysHits = 1, 0, 0, 5, true
			victim := spEnt(2, 1, 0)
			victim.Owner, victim.HP, victim.MaxHP = 3, 1000, 1000
			w := spWorld(t, 1, rows, caster, victim)
			setTestGame(w, second)
			return w
		}
		plain, heard := fight(), fight()
		listen(heard, nil)
		told = nil
		cmds := []Command{cbOrder(1, 2)}
		for range 200 {
			Step(plain, cmds)
			Step(heard, cmds)
			cmds = nil
			if plain.Hash() != heard.Hash() {
				t.Fatal("listening changed the World at tick", heard.Tick())
			}
			if len(heard.scripted.facts.list) != 0 {
				t.Fatal("a step left notes")
			}
		}
		if len(told) < 2 || told[0][:len("1 2 blow")] != "1 2 blow" || told[1][:len("1 2 spell")] != "1 2 spell" {
			t.Fatalf("a blow with a weapon spell told %q", told)
		}
	})
}
