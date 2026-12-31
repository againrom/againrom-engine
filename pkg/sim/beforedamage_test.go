package sim

import (
	"math"
	"slices"
	"testing"
)

// The scripts are asked about each harm once, before it is dealt, and all that
// follows goes by their answer. One that answers nothing changes no World.
func TestHarmIsAskedBeforeItIsDealt(t *testing.T) {
	if RuleHarm(math.MaxInt64) != math.MaxInt32+1 {
		t.Fatal("the largest harm", RuleHarm(math.MaxInt64))
	}
	eachGame(t, func(t *testing.T, second bool) {
		rows := []SpellRule{
			{ID: 1, School: 1, DamageMin: 6, DamageMax: 6, TargetsUnit: true, Damaging: true},
			{ID: 2, School: 1, Area: true, DamageMin: 40, DamageMax: 40, TargetsUnit: true, Damaging: true},
			{ID: 8, School: 2, EffectKind: EffectHealth, EffectMode: EffectContinuous},
			{ID: 11, School: 5, DamageMin: 4, DamageMax: 4}}
		if second {
			rows[2].ID, rows[3].ID = 6, 26
			AssignSecondGameArms(rows)
		}
		bolt, blast, poison, drain := rows[0], rows[1], rows[2], rows[3]

		var asked, finished, trained []RuleEvent
		var lost, hits []int64
		awards, over := 0, 0
		note := func(to *[]RuleEvent) RuleDecision {
			return RuleDecision{Calls: 128, Decide: func(e RuleEvent, _ bool) int64 {
				*to = append(*to, e)
				return 0
			}}
		}
		listen := func(w *World, calls uint16, answer func(RuleEvent) int64) *World {
			r := w.Rules().WithDecision(RuleAttackFinished, note(&finished)).WithDecision(RuleTraining, note(&trained)).
				WithDecision(RuleExperience, RuleDecision{Calls: 64, Decide: func(RuleEvent, bool) int64 { awards++; return 0 }}).
				WithDecision(RuleDamage, RuleDecision{Calls: 240, Decide: func(e RuleEvent, _ bool) int64 { lost = append(lost, e.Damage); return 0 }}).
				WithDecision(RuleSpellHit, RuleDecision{Calls: 128, Decide: func(e RuleEvent, _ bool) int64 { hits = append(hits, e.Damage); return 0 }})
			if answer != nil {
				r = r.WithDecision(RuleBeforeDamage, RuleDecision{Calls: calls, Decide: func(e RuleEvent, limit bool) int64 {
					if limit {
						over++
						return 0
					}
					asked = append(asked, e)
					return answer(e)
				}})
			}
			w.SetRules(r)
			return w
		}
		build := func() *World {
			var levels [skillSlots]int32
			levels[1] = 20
			fighter, mage, victim := awardHero(true, 24, 1, levels), awardHero(false, 24, 0, levels), awardVictim(3)
			fighter.DamageBase, fighter.ToHit, fighter.SecondBase = 5, 1000, 4
			mage.ID, mage.Y, mage.HP = 4, 1, 50
			victim.HP, victim.MaxHP, victim.XPValue, victim.Absorption = 1000, 1000, 10000, 2
			victim.Protection[0], victim.Protection[1] = 50, 50
			w := spWorld(t, 1, rows, fighter, victim, mage)
			setTestGame(w, second)
			w.SetMainHeroes([]EntityID{1, 4})
			w.scripted.words = eventWords{}
			return w
		}
		inStep := func(w *World, run func()) {
			asked, finished, trained, lost, hits, awards, over = nil, nil, nil, nil, nil, 0, 0
			w.ruleCalls = RuleCalls{}
			w.scripted.inStep = true
			run()
			w.tellFacts()
			w.scripted.inStep, w.scripted.facts = false, stepFacts{}
		}
		attached := func(w *World, spell uint16, magnitude int32) {
			w.attached = []ActiveEffect{{Target: 2, Caster: 4, HasCaster: true, Spell: spell, Kind: EffectHealth,
				Mode: EffectContinuous, Magnitude: magnitude, Remaining: 8}}
		}

		for _, c := range []struct {
			name, cause string
			attacker    uint32
			// resisted: more was rolled than is dealt. reaches: on_spell_hit tells of it.
			resisted, reaches bool
			run               func(*World)
		}{
			{"a blow", "blow", 1, true, false, func(w *World) { w.resolveBlow(0, 1, nil) }},
			{"a bolt", "spell", 4, true, true, func(w *World) { w.ordinaryEffectPayload(2, 1, bolt, 30) }},
			{"a bolt of nobody", "spell", 0, true, true, func(w *World) { w.ordinaryEffectPayload(-1, 1, bolt, 30) }},
			{"Drain Life", "spell", 4, false, true, func(w *World) { w.ordinaryEffectPayload(2, 1, drain, 30) }},
			{"poison", "poison", 4, true, false, func(w *World) {
				attached(w, poison.ID, -8)
				w.applyPoisonAttachment(0, 1)
			}},
			{"an effect at once", "spell", 4, false, false, func(w *World) { w.applyPointEffect(2, 1, bolt, EffectHealth, -3, 0, 0) }},
			{"a pulse", "spell", 4, false, false, func(w *World) {
				attached(w, bolt.ID, -3)
				w.pulseAttached(0, 1)
				if w.attached[0].Magnitude != -3 {
					t.Error("the answer changed the later pulses", w.attached[0])
				}
			}},
		} {
			silent := listen(build(), 0, nil)
			inStep(silent, func() { c.run(silent) })
			natural := 1000 - int64(silent.entities[1].HP)
			pays := awards
			if natural <= 0 || pays == 0 && (c.cause == "blow" || c.name == "a bolt") {
				t.Fatal(c.name, "took", natural, "and paid", pays, "times by itself")
			}
			for _, answer := range []struct {
				says, want int64
			}{{0, natural}, {RuleHarm(7), 7}, {RuleHarm(0), 0}, {RuleHarm(-5), 0}, {RuleMissed, 0}} {
				w := listen(build(), 4096, func(RuleEvent) int64 { return answer.says })
				healer := w.entities[2]
				inStep(w, func() { c.run(w) })
				if len(asked) != 1 || over != 0 {
					t.Fatal(c.name, "was asked", len(asked), "times")
				}
				e := asked[0]
				if e.Damage != natural || e.Cause != c.cause || e.NoHero != (c.attacker == 0) || e.Hero.ID != c.attacker || e.Enemy.ID != 2 || e.Enemy.HP != 1000 ||
					(e.Spell == "") != (c.cause == "blow") || e.Rolled < e.Damage || c.resisted && e.Rolled == e.Damage {
					t.Fatalf("%s asked %+v, the game takes %d", c.name, e, natural)
				}
				got := 1000 - int64(w.entities[1].HP)
				if got != answer.want {
					t.Fatal(c.name, "answered", answer.says, "took", got, "want", answer.want)
				}
				var told []int64
				if got > 0 {
					told = []int64{got}
				}
				if !slices.Equal(lost, told) {
					t.Fatal(c.name, "answered", answer.says, "told losses", lost)
				}
				if c.reaches && !slices.Equal(hits, []int64{got}) {
					t.Fatal(c.name, "answered", answer.says, "told hits", hits)
				}
				if got > 0 && awards != pays || got == 0 && awards != 0 {
					t.Fatal(c.name, "answered", answer.says, "paid", awards, "times")
				}
				if c.name == "Drain Life" && int64(w.entities[2].HP) != min(int64(healer.HP)+got, int64(healer.MaxHP)) {
					t.Fatal("Drain Life took", got, "and gave", w.entities[2].HP-healer.HP)
				}
				if answer.says == 0 && (w.Hash() != silent.Hash() || w.RandomState() != silent.RandomState()) {
					t.Fatal(c.name, "a script that answers nothing changed the World")
				}
				if c.cause != "blow" {
					continue
				}
				missed := answer.says == RuleMissed
				if len(finished) != 1 || finished[0].Hit == missed || finished[0].Damage != got || !w.entities[1].HasKillCredit {
					t.Fatalf("answered %d the blow ended %+v", answer.says, finished)
				}
				if missed != (len(trained) == 1) || missed && (!trained[0].Miss || trained[0].Amount <= 0) {
					t.Fatalf("answered %d the blow trained %+v", answer.says, trained)
				}
				if missed {
					if worth := w.hitWorth(0, 1, trained[0].Amount, true); worth != 0 && finished[0].HitWorth != worth {
						t.Fatal("the miss was worth", finished[0].HitWorth, "want", worth)
					}
				}
			}
		}

		// A duration gives back what it took. Its renewal takes nothing anew.
		w := listen(build(), 4096, func(RuleEvent) int64 { return RuleHarm(7) })
		inStep(w, func() { w.attachEffect(2, 4, bolt, EffectHealth, -20, 30, EffectDuration) })
		if w.entities[1].HP != 993 || !w.removeAttachedAt(0) || w.entities[1].HP != 1000 {
			t.Fatal("a duration left the health at", w.entities[1].HP)
		}
		w = listen(build(), 4096, func(RuleEvent) int64 { return 0 })
		inStep(w, func() {
			for range 2 {
				w.attachEffect(2, 4, bolt, EffectHealth, -20, 30, EffectDuration)
			}
		})
		if len(asked) != 1 || asked[0].Damage != 20 || w.entities[1].HP != 980 {
			t.Fatal("a renewed duration asked", len(asked), "times, health", w.entities[1].HP)
		}

		// Harm the armour stops and the damage of an order are not asked. Past
		// the limit the game's own harm stands.
		w = listen(build(), 2, func(RuleEvent) int64 { return RuleMissed })
		w.entities[0].SecondBase, w.entities[1].Absorption = 0, 500
		inStep(w, func() { w.resolveBlow(0, 1, nil) })
		if len(asked) != 0 {
			t.Fatal("a stopped blow was asked", asked)
		}
		Step(w, []Command{Damage(2, 5)})
		if len(asked) != 0 || w.entities[1].HP >= 1000 {
			t.Fatal("an order was asked", asked, w.entities[1].HP)
		}
		before := w.entities[1].HP
		inStep(w, func() {
			for range 3 {
				w.ordinaryEffectPayload(2, 1, bolt, 30)
			}
		})
		if len(asked) != 2 || over != 1 || w.entities[1].HP >= before {
			t.Fatal("asked", len(asked), "over", over, "health", w.entities[1].HP)
		}

		// A weapon lands its spell on a wound alone, by the harm answered.
		// Without an answer both random modes keep every draw.
		fight := func(original bool) *World {
			caster := wpnCaster(1, 0, 0, bolt.ID, 30, 1, 0)
			caster.Owner, caster.MaxMana, caster.Mana, caster.DamageBase, caster.AlwaysHits = 1, 0, 0, 5, true
			victim := spEnt(2, 1, 0)
			victim.Owner, victim.HP, victim.MaxHP = 3, 100000, 100000
			w := spWorld(t, 1, rows, caster, victim)
			setTestGame(w, second)
			if original {
				w.SetRandom(originalMode, 77)
			}
			return w
		}
		heed := func(w *World, says int64) *World {
			w.SetRules(w.Rules().WithDecision(RuleBeforeDamage, RuleDecision{Calls: 4096, Decide: func(e RuleEvent, _ bool) int64 {
				asked = append(asked, e)
				return says
			}}))
			return w
		}
		for says, want := range map[int64][]string{0: {"blow", "spell"}, RuleHarm(1): {"blow", "spell"}, RuleHarm(0): {"blow"}, RuleMissed: {"blow"}} {
			w := heed(fight(false), says)
			inStep(w, func() { w.resolveBlow(0, 1, nil) })
			var causes []string
			for _, e := range asked {
				causes = append(causes, e.Cause)
			}
			if !slices.Equal(causes, want) {
				t.Fatal("answered", says, "the blow asked", causes)
			}
		}
		for _, original := range []bool{false, true} {
			plain, heard := fight(original), heed(fight(original), 0)
			asked = nil
			cmds := []Command{cbOrder(1, 2)}
			for range 200 {
				Step(plain, cmds)
				Step(heard, cmds)
				cmds = nil
				if plain.Hash() != heard.Hash() || plain.RandomState() != heard.RandomState() {
					t.Fatal("listening changed the World at tick", heard.Tick())
				}
				if heard.ruleCalls != (RuleCalls{}) {
					t.Fatal("a step left its calls", heard.ruleCalls)
				}
			}
			if len(asked) < 2 {
				t.Fatal("the fight asked", len(asked), "times")
			}
		}

		// An area over a crowd asks for every loss, a large unit for each cell.
		crowd := func() *World {
			var ents []Entity
			for i := range int32(399) {
				e := spEnt(EntityID(i+1), i%40*2, i/40*2)
				e.Owner, e.HP, e.MaxHP = 3, 100000, 100000
				if i%7 == 0 {
					e.TokenSize = 2
				}
				ents = append(ents, e)
			}
			w, err := NewSpelledWorld(1, Bounds{Width: 80, Height: 20}, ModeCanonical, nil, ents, nil, rows)
			if err != nil {
				t.Fatal(err)
			}
			setTestGame(w, second)
			w.scripted.words = eventWords{}
			return w
		}
		var cells []uint16
		for y := range int32(20) {
			for x := range int32(80) {
				cells = append(cells, cellKey(x, y))
			}
		}
		pass := func(w *World) {
			inStep(w, func() {
				w.applyAreaCells(cellEffect{Spell: blast.ID, Power: 30, Mode: areaModeBlast}, blast, cells)
			})
		}
		w = crowd()
		w.damageObservation = &damageObservation{}
		pass(w)
		losses := len(w.damageObservation.events)
		w = heed(crowd(), RuleMissed)
		pass(w)
		if losses <= 399 || len(asked) != losses {
			t.Fatal("the area hurt", losses, "times and asked", len(asked))
		}
		for _, e := range w.entities {
			if e.HP != 100000 {
				t.Fatal("unit", e.ID, "was hurt", e.HP)
			}
		}

		w = build()
		w.scripted.inStep = true
		if n := testing.AllocsPerRun(100, func() { w.dealt(2, 1, harm{lossSpell, bolt.ID, 9, 6}) }); n != 0 {
			t.Fatal("a loss without a listener allocates", n, "times")
		}
	})
}
