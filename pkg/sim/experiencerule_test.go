package sim

import (
	"math"
	"slices"
	"testing"
)

func TestExperienceCausesForecastAndBudget(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		hero := cbFighter(1, 4, 4, 1, 0)
		hero.Owner, hero.TypeID, hero.XPSlot, hero.MainSkill, hero.GainsXP, hero.Mind = SelfSlot, HumanTypeID, 1, 1, true, 30
		hero.Reach, hero.AlwaysHits, hero.Defence = 1, false, 500
		enemy := cbFighter(2, 5, 4, 1, 0)
		enemy.Owner, enemy.TypeID, enemy.Reach, enemy.Defence, enemy.XPValue = 3, 70, 1, 500, 400
		enemy.AlwaysHits, enemy.Absorption, enemy.Resistance[0] = false, 2, 50
		var widths []int32
		var hash uint64
		for _, listen := range []bool{false, true} {
			w := cbWorld(t, 1, hero, enemy)
			setTestGame(w, second)
			w.SetMainHeroes([]EntityID{1})
			draws := &scriptedDraws{}
			w.rng.scripted = draws
			var finished []RuleEvent
			if listen {
				w.SetRules(w.Rules().WithDecision(RuleAttackFinished, RuleDecision{Calls: 128, Decide: func(e RuleEvent, over bool) int64 {
					if !over {
						finished = append(finished, e)
					}
					return 0
				}}))
			}
			w.resolveBlow(0, 1, nil)
			w.resolveBlow(1, 0, nil)
			w.entities[1].AlwaysHits = true
			w.resolveBlow(1, 0, nil)
			w.payExperience(0, 1, 4, true)
			if !listen {
				if w.ruleCalls != (RuleCalls{}) {
					t.Fatal("idle rule calls", w.ruleCalls)
				}
				widths, hash = slices.Clone(draws.widths), w.Hash()
				continue
			}
			if !slices.Equal(widths, draws.widths) || hash != w.Hash() || len(finished) != 3 {
				t.Fatal(draws.widths, finished)
			}
			for i, e := range finished {
				if e.Hit != (i == 2) || e.Felled || e.HitWorth != 11 || i < 2 && e.Damage != 0 || i == 2 && e.Damage != 10 {
					t.Fatal("blow", i, e)
				}
				if i == 0 && (e.Hero.ID != 1 || e.Enemy.ID != 2 || e.Value != 500 || e.Skill != 1 || len(e.Party) != 1) || i > 0 && (e.Hero.ID != 2 || e.Enemy.ID != 1 || e.Party != nil || e.Value != 0) {
					t.Fatal("pair", i, e)
				}
			}
			w.entities[1].XPValue = 100000
			w.resolveBlow(0, 1, nil)
			level := w.trainedSkill(0, 1)
			cap := w.rules.SkillXP(level+1) - w.rules.SkillXP(level)
			if finished[3].HitWorth != int64(cap) {
				t.Fatal("forecast cap", finished[3])
			}
			w.entities[0].Humanoid = true
			w.entities[1].Domain = DomainAir
			w.resolveBlow(1, 0, nil)
			if (finished[4].HitWorth == 0) != second {
				t.Fatal("flyer", finished[4])
			}
			w.entities[1].Domain, w.entities[1].AlwaysHits = DomainGround, false
			w.entities[1].ToHit, w.entities[0].Absorption = 1000, 100
			w.resolveBlow(1, 0, nil)
			if !finished[5].Hit || finished[5].Damage != 0 {
				t.Fatal("armour", finished[5])
			}
			w.entities[1].X = 12
			w.resolveBlow(0, 1, nil)
			if finished[6].Hit || finished[6].Damage != 0 {
				t.Fatal("reach", finished[6])
			}
			w.entities[1].X, w.entities[1].HP = 5, 1
			w.entities[0].AlwaysHits = true
			w.resolveBlow(0, 1, nil)
			if !finished[7].Hit || !finished[7].Felled || finished[7].Damage <= 0 {
				t.Fatal("fatal", finished[7])
			}
			w.ruleCalls[RuleAttackFinished] = 128
			w.resolveBlow(0, 1, nil)
			if len(finished) != 8 {
				t.Fatal("fact limit")
			}
			w.entities[1].HasKillCredit = false
			kills := 0
			w.SetRules(w.Rules().WithDecision(RuleKill, RuleDecision{Calls: 240, Decide: func(e RuleEvent, over bool) int64 {
				if over || !e.NoHero || e.Enemy.ID != 2 || e.Party != nil || e.Skill != 0 || e.Value != 0 {
					t.Fatal(e)
				}
				kills++
				return 0
			}}))
			w.awardKill(1)
			if kills != 1 {
				t.Fatal("uncredited death lost")
			}
		}
		{
			a := hero
			a.AttackCharge = 5
			a.HasAttackTarget, a.AttackTarget = true, 2
			a.ActorState = 3
			foe := enemy
			foe.Owner = asSide
			swing := asWorld(t, second, a, foe)
			swing.SetMainHeroes([]EntityID{1})
			swing.entities[0].Facing = swing.headingBetween(a, foe)
			starts, ends := 0, 0
			swing.SetRules(swing.Rules().WithDecision(RuleAttackStarted, RuleDecision{Calls: 64, Decide: func(e RuleEvent, over bool) int64 {
				if over || e.Hero.ID != 1 || e.Enemy.ID != 2 || e.Skill != 1 || len(e.Party) != 1 {
					t.Fatal(e)
				}
				starts++
				return 0
			}}).WithDecision(RuleAttackFinished, RuleDecision{Calls: 128, Decide: func(e RuleEvent, over bool) int64 { ends++; return 0 }}))
			swing.advanceAttack(0, nil)
			if starts != 1 || ends != 0 || swing.entities[0].AttackPhase != AttackCharging {
				t.Fatal("windup", starts, ends)
			}
			raw, err := swing.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			var cold World
			if err := cold.UnmarshalBinary(raw); err != nil {
				t.Fatal(err)
			}
			cold.SetRules(swing.Rules())
			cold.SetMainHeroes([]EntityID{1})
			for i := 0; i < 64 && ends == 0; i++ {
				cold.advanceAttack(0, nil)
			}
			if starts != 1 || ends != 1 {
				t.Fatal("restored swing", starts, ends)
			}
		}
		mage := awardHero(false, 24, 0, chosenLevels(2))
		w := cbWorld(t, 1, mage, awardVictim(3))
		setTestGame(w, second)
		w.spells = []SpellRule{{ID: 1, School: 2, ManaCost: 10}}
		w.attached = []ActiveEffect{{Caster: 1, HasCaster: true, Target: 2, Spell: 1}}
		var causes []string
		w.SetRules(w.Rules().WithDecision(RuleExperience, RuleDecision{Calls: 4, Decide: func(e RuleEvent, over bool) int64 {
			value := int64(105)
			if e.Cause == "book" {
				value = 0
			}
			if over || e.Skill != 2 || e.Hero.ID != 1 || e.Amount <= 0 || e.Value != value || (e.Cause == "book") != e.NoEnemy || !e.NoEnemy && e.Enemy.ID != 2 {
				t.Fatalf("bad event %+v", e)
			}
			causes = append(causes, e.Cause)
			return 0
		}}))
		w.awardBookCast(0, 1)
		w.awardSpellDamage(0, 1, w.spells[0], 10)
		w.awardPoisonTick(0, 1, 10)
		w.entities[1].KillCreditSource, w.entities[1].HasKillCredit, w.entities[1].KillCreditSpell = 1, true, 1
		w.entities[1].HP, w.entities[1].TypeID = -50, 70
		w.build.SessionMap = true
		w.SetBuildingVisits(true, nil)
		w.inn.InnQuests = []InnQuest{{Kind: innKill, State: innActive, Owner: SelfSlot, Subject: 2, Count: 1}}
		if !w.SetPurse(SelfSlot, 100) {
			t.Fatal("missing purse")
		}
		w.awardKill(1)
		w.drainInnKills()
		if w.Purse(SelfSlot) != 200 || w.PlayerTally(SelfSlot).Monsters != 1 || len(w.inn.InnQuests) != 1 || w.inn.InnQuests[0].State != innFinished {
			t.Fatal("zero experience changed kill", w.Purse(SelfSlot), w.PlayerTally(SelfSlot), w.inn.InnQuests)
		}
		if !slices.Equal(causes, []string{"book", "spell", "poison", "kill"}) || w.entities[0].SkillXP != mage.SkillXP {
			t.Fatal(causes, w.entities[0].SkillXP)
		}

		fighter := awardHero(true, 24, 1, chosenLevels(1))
		ally := fighter
		ally.ID, ally.X = 3, 2
		for _, tc := range []struct {
			name    string
			killer  Entity
			spell   int8
			skill   int32
			counted bool
		}{
			{"mage spell", mage, 1, 2, second},
			{"mage blow", mage, 0, 0, second},
			{"missing spell", mage, 2, 0, false},
			{"fighter spell", fighter, 1, 1, false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				w := cbWorld(t, 1, tc.killer, awardVictim(3), ally)
				setTestGame(w, second)
				w.SetMainHeroes([]EntityID{3, 1})
				w.spells = []SpellRule{{ID: 1, School: 2}}
				v := &w.entities[1]
				v.KillCreditSource, v.HasKillCredit, v.KillCreditSpell = 1, true, tc.spell
				skill := tc.skill
				if second && skill == 1 {
					skill = 0
				}
				pay, share := int64(52), int32(26)
				if skill == 0 {
					pay, share = 0, 52
				}
				var gains []RuleGain
				w.SetRules(w.Rules().WithDecision(RuleExperience, RuleDecision{Calls: 4, Decide: func(e RuleEvent, over bool) int64 {
					if over || e.Cause != "kill" || e.Skill != skill || e.Amount != pay || e.Worth != 52 || e.Value != 105 || e.SkillAtLimit {
						t.Fatalf("kill offer %+v", e)
					}
					gains = append(gains, e.Give(RuleRecipient{Party: true}, e.Worth, 0)...)
					return 0
				}}))
				w.processKillCredit(1)
				w.processKillCredit(1)
				n, held := w.entities[0].victimKinds.find(victimKind(*v))
				if held != tc.counted || held && n != 1 || w.ruleCalls[RuleExperience] != 2 {
					t.Fatal("calls and kind", w.ruleCalls, held, n)
				}
				want := tc.killer.SkillXP
				want[skill] += 2 * (52 - share)
				if w.entities[0].SkillXP != want || w.entities[2].SkillXP[1]-ally.SkillXP[1] != 2*share {
					t.Fatal("shares", w.entities[0].SkillXP, w.entities[2].SkillXP)
				}
				order := []uint32{1, 3, 1, 3}
				if skill == 0 {
					order = []uint32{3, 3}
				}
				if len(gains) != len(order) {
					t.Fatal("gains", gains)
				}
				for i, e := range gains {
					slot := int32(1)
					if order[i] == 1 {
						slot = skill
					}
					if e.Unit.ID != order[i] || e.Skill != slot || e.Amount != int64(share) {
						t.Fatalf("payment %d %+v", i, e)
					}
				}
			})
		}

		novice := awardHero(true, 24, 1, [skillSlots]int32{})
		w = cbWorld(t, 1, novice, awardVictim(3))
		setTestGame(w, second)
		var offered int64
		w.SetRules(w.Rules().WithDecision(RuleExperience, RuleDecision{Calls: 1, Decide: func(e RuleEvent, over bool) int64 {
			offered = e.Worth
			if e.Value != math.MaxInt32 {
				t.Fatal("whole value bound", e.Value)
			}
			e.Give(RuleRecipient{ID: e.Hero.ID}, e.Worth, 0)
			return 0
		}}))
		w.entities[1].XPValue = math.MaxInt32
		w.awardSkill(0, 0, math.MaxInt32, 1)
		if offered != math.MaxInt32 || w.entities[0].SkillXP[1] != 100 {
			t.Fatal("script limit and personal cap", offered, w.entities[0].SkillXP[1])
		}

		w = cbWorld(t, 1, novice, awardVictim(3), ally)
		setTestGame(w, second)
		w.SetMainHeroes([]EntityID{1, 3})
		w.SetRules(w.Rules().WithDecision(RuleExperience, RuleDecision{Calls: 1, Decide: func(e RuleEvent, over bool) int64 {
			if over || e.Amount != 100 || e.Worth != 210 {
				t.Fatalf("award cap %+v", e)
			}
			e.Give(RuleRecipient{Party: true}, e.Worth, 0)
			return 0
		}}))
		w.awardSkill(0, 0, 200, 1)
		if w.entities[0].SkillXP[1] != 100 || w.entities[2].SkillXP[1]-ally.SkillXP[1] != 105 {
			t.Fatal("individual caps", w.entities[0].SkillXP, w.entities[2].SkillXP)
		}

		w = cbWorld(t, 1, fighter, awardVictim(3), ally)
		setTestGame(w, second)
		w.SetMainHeroes([]EntityID{1, 3})
		v := &w.entities[1]
		v.KillCreditSource, v.HasKillCredit = 1, true
		w.SetRules(w.Rules().WithDecision(RuleExperience, RuleDecision{Calls: 4, Decide: func(e RuleEvent, over bool) int64 {
			if over || e.Amount != 0 || e.Skill != 1 || e.Worth != 52 || e.Value != 105 || !e.SkillAtLimit {
				t.Fatalf("capped offer %+v", e)
			}
			switch w.ruleCalls[RuleExperience] {
			case 1:
				e.Current()
			case 2:
				e.Give(RuleRecipient{ID: e.Hero.ID}, e.Worth, 0)
			case 3:
				e.Give(RuleRecipient{Party: true}, e.Worth, 0)
			}
			return 0
		}}))
		a := &w.entities[0]
		a.GainsXP = false
		w.processKillCredit(1)
		a.GainsXP, a.TypeID = true, 3
		w.processKillCredit(1)
		a.TypeID, w.unpaidOwners[3] = HumanTypeID, true
		w.processKillCredit(1)
		w.unpaidOwners[3], w.build.SessionNoSkillAward, w.build.GameType = false, true, GameDeathmatch
		w.processKillCredit(1)
		w.build.SessionNoSkillAward, w.build.GameType = false, GameCooperative
		if second {
			v.SuppressRewards = true
			w.processKillCredit(1)
			v.SuppressRewards = false
		}
		if w.ruleCalls[RuleExperience] != 0 {
			t.Fatal("ineligible award offered")
		}
		a.Skill[1], a.NativeTraining.Levels[1] = w.rules.SkillCap(), w.rules.SkillCap()
		a.SkillXP[1] = w.rules.SkillXP(a.Skill[1])
		before := a.SkillXP
		for i := 1; i <= 3; i++ {
			v.KindWord++
			w.processKillCredit(1)
			if a.SkillXP != before || w.ruleCalls[RuleExperience] != uint16(i) || (w.entities[2].SkillXP[1] != ally.SkillXP[1]) != (i == 3) {
				t.Fatal("pass, hero, party at cap", i, a.SkillXP, w.entities[2].SkillXP)
			}
		}
		if w.entities[2].SkillXP[1]-ally.SkillXP[1] != 52 {
			t.Fatal("capped killer reduced share")
		}

		secondary := fighter
		secondary.XPSlot = 2
		w = cbWorld(t, 1, secondary, awardVictim(3))
		setTestGame(w, second)
		w.countVictimKind(0, 1)
		w.countVictimKind(0, 1)
		w.SetRules(w.Rules().WithDecision(RuleExperience, RuleDecision{Calls: 1, Decide: func(e RuleEvent, over bool) int64 {
			offered = e.Value
			return 0
		}}))
		w.awardSkill(0, 0, 1, 1)
		if second && offered != 12 || !second && offered != 105 {
			t.Fatal("whole value after repeated victim and secondary skill modifiers", offered)
		}

		w = cbWorld(t, 1, novice, awardVictim(3))
		setTestGame(w, second)
		w.SetMainHeroes([]EntityID{1})
		w.SetRules(w.Rules().WithDecision(RuleExperience, RuleDecision{Calls: 64, Decide: func(e RuleEvent, over bool) int64 {
			if !over {
				gains := e.Give(RuleRecipient{ID: e.Hero.ID}, 1, 2)
				if len(gains) != 1 || gains[0].Skill != 2 || gains[0].Amount != 1 {
					t.Fatal("explicit skill", gains)
				}
			}
			return 0
		}}))
		candidate := w.sourceMutationCopy(0)
		candidate.ruleCalls[RuleExperience] = 63
		candidate.awardSkill(0, 0, 10, 1)
		if w.entities[0].SkillXP != novice.SkillXP || candidate.entities[0].SkillXP[2] != 1 {
			t.Fatal("payment escaped its world")
		}
		*w = candidate
		w.awardSkill(0, 0, 10, 1)
		if w.ruleCalls[RuleExperience] != 64 || w.entities[0].SkillXP[2] != 1 || w.entities[0].SkillXP[1] != 10 {
			t.Fatal("budget", w.ruleCalls, w.entities[0].SkillXP)
		}
		w.damageObservation = &damageObservation{}
		w.SetRules(w.Rules().WithDecision(RuleAttackStarted, RuleDecision{Calls: 64, Decide: func(e RuleEvent, over bool) int64 {
			if !over {
				*e.Texts = make([]RuleUnitText, 16)
			}
			return 0
		}}))
		for range 65 {
			w.tellFact(RuleAttackStarted, 0, 1, blowResult{}, killAward{})
		}
		if len(w.damageObservation.texts) != 128 || w.ruleCalls[RuleAttackStarted] != 64 {
			t.Fatal("step limits", w.ruleCalls, len(w.damageObservation.texts))
		}

		skipAward := RuleDecision{Calls: 64, Decide: func(RuleEvent, bool) int64 { return 0 }}
		for _, refusal := range []string{"ownerless", "dead killer", "unpaid owner", "session", "off map"} {
			v := awardVictim(3)
			v.HasKillCredit, v.KillCreditSource = true, 1
			w := cbWorld(t, 1, fighter, v, ally)
			setTestGame(w, second)
			w.SetMainHeroes([]EntityID{1, 3})
			switch refusal {
			case "ownerless":
				w.entities[1].Owner = 0
			case "dead killer":
				w.entities[0].HP = -1
			case "unpaid owner":
				w.unpaidOwners[3] = true
			case "session":
				w.build.SessionNoSkillAward, w.build.GameType = true, GameDeathmatch
			case "off map":
				w.entities[0].OffMap = true
			}
			w.SetRules(w.Rules().WithDecision(RuleExperience, skipAward).WithDecision(RuleKill, RuleDecision{Calls: 240, Decide: func(e RuleEvent, over bool) int64 {
				if over || e.NoHero != (refusal == "off map") || e.Value != 0 {
					t.Fatal(refusal, e)
				}
				if e.Give != nil && len(e.Give(RuleRecipient{Party: true}, 100, 1)) > 0 {
					t.Fatal("paid", refusal)
				}
				return 0
			}}))
			w.awardKill(1)
			if w.ruleCalls[RuleKill] != 1 || w.entities[0].SkillXP != fighter.SkillXP || w.entities[2].SkillXP != ally.SkillXP {
				t.Fatal("refusal", refusal)
			}
		}
		for _, value := range []int32{0, 3} {
			victim, fourth, killer := awardVictim(3), fighter, fighter
			victim.XPValue, victim.HasKillCredit, victim.KillCreditSource = value, true, 5
			fourth.ID, fourth.X, killer.ID, killer.X = 4, 3, 5, 4
			w = cbWorld(t, 1, fighter, victim, ally, fourth, killer)
			setTestGame(w, second)
			w.SetMainHeroes([]EntityID{4, 5, 3, 1})
			var gains []RuleGain
			w.SetRules(w.Rules().WithDecision(RuleExperience, skipAward).WithDecision(RuleKill, RuleDecision{Calls: 240, Decide: func(e RuleEvent, over bool) int64 {
				if over || e.Hero.ID != 5 || e.Enemy.ID != 2 || e.Value != int64(value) || e.Skill != 1 || len(e.Party) != 4 {
					t.Fatal(e)
				}
				gains = e.Give(RuleRecipient{Party: true}, max(1, e.Value), 0)
				return 0
			}}))
			w.awardKill(1)
			if len(gains) != int(max(1, value)) || w.ruleCalls[RuleExperience] != 1 {
				t.Fatal("recursive payment or wrong gains", gains, w.ruleCalls)
			}
			for i, id := range []EntityID{5, 1, 3, 4} {
				want := fighter.SkillXP
				if i < len(gains) {
					if e := gains[i]; e.Amount != 1 || e.Unit.ID != uint32(id) {
						t.Fatalf("party remainder %+v", e)
					}
					want[1]++
				}
				if cbAt(t, w, id).SkillXP != want {
					t.Fatalf("value %d hero %d want %v", value, id, want)
				}
			}
		}
	})
}
