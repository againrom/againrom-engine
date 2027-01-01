package sim

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

func harmOf(amount int64, by uint32) scriptHarm {
	return scriptHarm{Amount: amount, By: eventTarget{Recipient: RuleRecipient{ID: by}}, Sourced: by != 0}
}

func harmUnit(t *testing.T, act interface {
	DealDamage(eventTarget, scriptHarm) (int64, string, error)
}, id uint32, h scriptHarm) (int64, string) {
	t.Helper()
	taken, why, err := act.DealDamage(eventTarget{Recipient: RuleRecipient{ID: id}}, h)
	if err != nil {
		t.Fatal(err)
	}
	return taken, why
}

// A unit a script fells in whatever event, the one that acts or the one it acts
// on, falls in his own place of the walk and dies as the kill of the source. The
// scripts are asked about the harm once and told of nothing but the death. Two
// machines stay equal, and so does a World loaded right after the step.
func TestScriptsFellUnitsInEveryEvent(t *testing.T) {
	const amount = 3777
	type seen struct {
		id, by       uint32
		asked, kills int
	}
	eachGame(t, func(t *testing.T, second bool) {
		for _, tc := range actingScenes(second) {
			for _, kind := range tc.kinds {
				for _, self := range []bool{false, true} {
					name := fmt.Sprintf("%s, event %d, the one who acts: %t", tc.name, kind, self)
					play := func() (hashes []uint64, fell bool) {
						w, cmds := tc.world(t, second)
						rulesOf := func(w *World, s *seen) Rules {
							r := w.Rules()
							running := false
							for k := RuleTraining; k <= ruleMissionSecond; k++ {
								r = r.WithDecision(k, RuleDecision{Calls: 200, Decide: func(e RuleEvent, over bool) int64 {
									switch {
									case over:
										return 0
									case k == RuleBeforeDamage:
										if e.Cause == "script" {
											s.asked++
											if e.Damage != amount || e.Hero.ID != s.by || e.Enemy.ID != s.id {
												t.Fatalf("%s: asked about %+v", name, e)
											}
										}
										return 0
									case running:
										t.Fatalf("%s: event %d is told inside a function", name, k)
									case (k == RuleDamage || k == RuleSpellHit) && e.Damage >= amount:
										t.Fatalf("%s: event %d tells of the harm of a script", name, k)
									case k == RuleKill && s.id != 0 && e.Enemy.ID == s.id:
										s.kills++
										if tc.name == "fight" && (e.NoHero || e.Hero.ID != s.by) {
											t.Fatalf("%s: the kill is of %+v", name, e.Hero)
										}
									}
									if k != kind || s.id != 0 || e.Act == nil || k == ruleWeapon && e.WeaponPhase != "attack" ||
										tc.name == "fight" && !e.NoEnemy && e.Enemy.ID == 1 {
										return actingAnswer(k, e)
									}
									id, by, answer := e.Enemy.ID, e.Hero.ID, int64(0)
									if e.NoEnemy {
										id = 2
									}
									if len(e.Spells) != 0 {
										id = e.Spells[0].Targets[0].ID
										answer = int64(e.Spells[0].ID)<<32 | int64(id)
									}
									if self {
										id = by
									}
									stands := entityAt(t, w, EntityID(id)).HP > 0
									running = true
									if stands {
										s.id, s.by = id, by
									}
									taken, why := harmUnit(t, e.Act, id, harmOf(amount, by))
									if stands != (why == "") || stands != (taken == amount) {
										t.Fatalf("%s: unit %d loses %d, %q", name, id, taken, why)
									}
									if _, why := harmUnit(t, e.Act, id, harmOf(1, by)); why != "unit" {
										t.Fatalf("%s: a unit without health is hurt: %q", name, why)
									}
									running = false
									return max(answer, actingAnswer(k, e))
								}})
							}
							return r
						}
						var s seen
						w.SetRules(rulesOf(w, &s))
						var cold *World
						var loaded seen
						for step := 0; step < 900 && len(hashes) < 300; step++ {
							if kind == ruleMissionWon && step == 20 {
								w.won = 1
							}
							Step(w, cmds)
							cmds = nil
							if s.id == 0 {
								continue
							}
							if hashes = append(hashes, w.Hash()); cold != nil {
								Step(cold, nil)
								if cold.Hash() != w.Hash() {
									t.Fatalf("%s: the loaded World differs %d steps later", name, len(hashes))
								}
								continue
							}
							if len(hashes) > 1 {
								continue
							}
							// What is told behind the walk leaves the fall to the next step.
							if e := entityAt(t, w, EntityID(s.id)); e.HP > 0 || kind == RuleDamage && !e.HealthOnly() {
								t.Fatalf("%s: after the step he stands at %d, waiting %t", name, e.HP, e.HealthOnly())
							}
							if tc.name == "fight" {
								cold, loaded = mustUnmarshal(t, mustMarshal(t, w)), s
								cold.SetMainHeroes([]EntityID{1})
								cold.SetRules(rulesOf(cold, &loaded))
							}
						}
						if s.id != 0 && (s.asked != 1 || s.kills > 1 || tc.name == "fight" && s.kills != 1 || cold != nil && loaded != s) {
							t.Fatalf("%s: %+v, and after the load %+v", name, s, loaded)
						}
						return hashes, s.id != 0
					}
					one, fell := play()
					two, _ := play()
					if !slices.Equal(one, two) {
						t.Fatal(name, "two machines differ")
					}
					// The unit a kill is told of has no health to lose.
					if !fell && (self || kind != RuleKill) {
						t.Fatal(name, "nobody was hurt")
					}
				}
			}
		}
	})
}

// A script's harm passes the armour and meets the protection its kind names.
// The mods may change it, one who cannot die keeps his floor, and a death is the
// kill of the source, else of who struck last. A refusal changes nothing. Each
// death of a chain is told once, when the one before has ended.
func TestTheHarmOfAScript(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		const person = asSide + 1
		ents := []Entity{asFighter(1, SelfSlot, 20, 20), asFoe(2, 21, 20), asFoe(3, 22, 20), asFoe(4, 23, 20), asFoe(5, 24, 20), asFoe(6, 50, 50), asFighter(7, person, 21, 21)}
		ents[0].TypeID, ents[1].TypeID = 1, 1
		ents[1].Absorption, ents[1].Protection[0], ents[1].Resistance[0] = 9, 50, 50
		ents[2].HP, ents[2].Undying = 5, true
		w := asWorld(t, second, ents...)
		w.humanSlots[person] = humanSlotHuman
		w.entities[3].OffMap, w.entities[4].HP = true, 0
		before := w.Hash()
		refused := func(act interface {
			DealDamage(eventTarget, scriptHarm) (int64, string, error)
		}, id uint32, h scriptHarm) {
			t.Helper()
			if taken, why := harmUnit(t, act, id, h); taken != 0 || why != "unit" || w.Hash() != before {
				t.Fatalf("unit %d, harm %+v: %d, %q, want a refusal and nothing changed", id, h, taken, why)
			}
		}
		press := eventAct{w: w, event: &RuleEvent{Units: &ScriptUnits{w: w, player: SelfSlot, viewer: SelfSlot}}, player: SelfSlot}
		inEvent(t, w, func(e RuleEvent) {
			for _, id := range []uint32{4, 5, 99} {
				refused(e.Act, id, harmOf(10, 1))
			}
		})
		// In a press: another person's unit, one he does not see, a source not his.
		refused(press, 7, harmOf(10, 0))
		refused(press, 6, harmOf(10, 0))
		refused(press, 2, harmOf(10, 3))
		if taken, why := harmUnit(t, press, 2, harmOf(10, 1)); taken != 10 || why != "" {
			t.Fatal("a press on an enemy beside the hero", taken, why)
		}

		credit := func(id uint32, by EntityID) {
			t.Helper()
			if e := entityAt(t, w, EntityID(id)); e.HasKillCredit != (by != 0) || by != 0 && (e.KillCreditSource != by || e.KillCreditSpell != 0) {
				t.Fatalf("unit %d is credited to %d (%t, spell %d), want %d", id, e.KillCreditSource, e.HasKillCredit, e.KillCreditSpell, by)
			}
		}
		inEvent(t, w, func(e RuleEvent) {
			for _, c := range []struct {
				kind eventField
				want int64
			}{{eventField{}, 10}, {eventField{Kind: "skill", Slot: 1, Mage: true}, 5}, {eventField{Kind: "skill", Slot: 1}, 5}, {eventField{Kind: "skill", Slot: 2}, 10}} {
				h := harmOf(10, 0)
				h.Kind = c.kind
				if taken, _ := harmUnit(t, e.Act, 2, h); taken != c.want {
					t.Fatalf("harm of kind %+v takes %d, want %d", c.kind, taken, c.want)
				}
			}
			// Nobody's harm leaves the one who struck before.
			credit(2, 1)
			for _, want := range []int64{math.MaxInt16, 6, 0} {
				if taken, why := harmUnit(t, e.Act, 3, harmOf(math.MaxInt16, 1)); taken != want || why != "" {
					t.Fatalf("one who cannot die loses %d, %q, want %d", taken, why, want)
				}
			}
			if e := entityAt(t, w, 3); e.HP != undyingHealthFloor || !e.Alive() || e.HealthOnly() {
				t.Fatalf("one who cannot die stands at %d, waiting %t", e.HP, e.HealthOnly())
			}
		})

		var asked []RuleEvent
		answer := RuleMissed
		w.SetRules(w.Rules().WithDecision(RuleBeforeDamage, RuleDecision{Calls: 9, Decide: func(e RuleEvent, _ bool) int64 {
			asked = append(asked, e)
			return answer
		}}))
		inEvent(t, w, func(e RuleEvent) {
			if taken, why := harmUnit(t, e.Act, 6, harmOf(10, 1)); taken != 0 || why != "" {
				t.Fatal("a miss takes", taken, why)
			}
			credit(6, 0)
			answer = RuleHarm(3)
			if taken, _ := harmUnit(t, e.Act, 6, harmOf(10, 1)); taken != 3 {
				t.Fatal("the answer 3 takes", taken)
			}
			credit(6, 1)
			if len(asked) != 2 || asked[1].Cause != "script" || asked[1].Damage != 10 || asked[1].Rolled != 10 || asked[1].NoHero || asked[1].Hero.ID != 1 || asked[1].Spell != "" {
				t.Fatalf("asked %+v", asked)
			}
			// One removed in this step is no target, and as a source he is nobody.
			if why, err := e.Act.RemoveUnit(eventTarget{Recipient: RuleRecipient{ID: 2}}); why != "" || err != nil {
				t.Fatal(why, err)
			}
			if _, why := harmUnit(t, e.Act, 2, harmOf(10, 1)); why != "unit" {
				t.Fatal("a removed unit is hurt", why)
			}
			if taken, _ := harmUnit(t, e.Act, 6, harmOf(10, 2)); taken != 3 {
				t.Fatal("a removed source takes", taken)
			}
			credit(6, 0)
			if near, err := e.Units.UnitsNear(unitsAsk{Reach: 255}); err != nil || !slices.Contains(near, 6) {
				t.Fatal("units", near, err)
			}
			answer = 0
			harmUnit(t, e.Act, 6, harmOf(5000, 1))
			if near, err := e.Units.UnitsNear(unitsAsk{Reach: 255}); err != nil || slices.Contains(near, 6) {
				t.Fatal("a list of units still holds a felled one", near, err)
			}
		})

		const last = 65
		chain := []Entity{asFighter(1, SelfSlot, 2, 2)}
		chain[0].TypeID = 1
		for id := int32(2); id <= last; id++ {
			foe := asFoe(EntityID(id), 30+(id-2)%8*3, 30+(id-2)/8*3)
			foe.DyingTime = 1
			chain = append(chain, foe)
		}
		w = asWorld(t, second, chain...)
		var told []uint32
		running := false
		w.SetRules(w.Rules().WithDecision(RuleKill, RuleDecision{Calls: 240, Decide: func(e RuleEvent, over bool) int64 {
			if over || running || e.NoHero || e.Hero.ID != 1 {
				t.Fatalf("after %d deaths: over %t, inside another %t, %+v", len(told), over, running, e.Hero)
			}
			running = true
			told = append(told, e.Enemy.ID)
			if e.Enemy.ID < last {
				if taken, why := harmUnit(t, e.Act, e.Enemy.ID+1, harmOf(5000, 1)); taken != 5000 || why != "" {
					t.Fatal("the next of the chain", e.Enemy.ID+1, taken, why)
				}
			}
			running = false
			return 0
		}}))
		inEvent(t, w, func(e RuleEvent) { harmUnit(t, e.Act, 2, harmOf(5000, 1)) })
		for step := 0; step < 4000 && len(told) < last-1; step++ {
			Step(w, nil)
		}
		for i, id := range told {
			if id != uint32(i+2) {
				t.Fatal("the deaths came as", told)
			}
		}
		if len(told) != last-1 {
			t.Fatal("deaths of the chain", len(told))
		}
	})
}
