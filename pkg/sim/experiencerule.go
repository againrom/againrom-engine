package sim

import (
	"math"

	"againrom/pkg/rules"
)

func (w *World) decideExperience(c skillCredit, src int, cause string, gain, worth int64) bool {
	d := w.rules.Decision(rules.Experience)
	if w.ruleCalls[rules.Experience] >= d.Calls {
		d.Decide(rules.Event{Tick: w.tick}, true)
		return c.payable && w.paySkill(c, gain)
	}
	event := w.deed(c.actor, src, c, true, cause)
	event.Amount, event.Worth = gain, min(worth, math.MaxInt32)
	raised := false
	event.Current = func() []rules.Gain {
		if !c.payable {
			return nil
		}
		fresh, ok := w.skillCredit(c.actor, c.slot, src, true, true)
		if !ok || !fresh.payable {
			return nil
		}
		var paid []rules.Gain
		paid, raised = w.payShares([]skillCredit{fresh}, gain, true)
		return paid
	}
	w.askRule(rules.Experience, d, event, nil)
	return raised
}

func (w *World) targetWorth(c skillCredit, ti int) int64 {
	return min(w.skillWorth(c, int64(w.entities[ti].ExperienceValue()), ti), math.MaxInt32)
}

func (w *World) deed(ai, ti int, c skillCredit, offer bool, cause string) rules.Event {
	e := rules.Event{Cause: cause, Tick: w.tick, NoHero: ai < 0, NoEnemy: ti < 0, Skill: c.slot, SkillAtLimit: c.level >= w.rules.SkillCap()}
	if ti >= 0 {
		e.Enemy = ruleUnit(&w.entities[ti])
	}
	if ai < 0 {
		return e
	}
	e.Hero = ruleUnit(&w.entities[ai])
	e.Party = w.experienceParty(ai)
	if offer && ti >= 0 {
		e.Value = w.targetWorth(c, ti)
	}
	e.Give = func(to rules.Recipient, n int64, slot int32) []rules.Gain {
		return w.giveExperience(e, ai, ti, to, n, slot)
	}
	return e
}

func (w *World) GiveExperience(id EntityID, amount int64, slot int32) []rules.Gain {
	return w.giveExperience(rules.Event{}, -1, -1, rules.Recipient{ID: uint32(id)}, amount, slot)
}

func (w *World) giveExperience(e rules.Event, ai, ti int, to rules.Recipient, n int64, slot int32) []rules.Gain {
	if n <= 0 || n > math.MaxInt32 || slot < 0 || slot >= skillSlots {
		return nil
	}
	var receivers []skillCredit
	add := func(id uint32) {
		i := indexOfEntity(w.entities, EntityID(id))
		if i < 0 || !w.entities[i].Alive() || w.entities[i].OffMap {
			return
		}
		opponent := ti
		if i == ti {
			opponent = ai
		}
		if e.Cause == "blow" && opponent >= 0 && !w.computerControlledUnit(w.entities[opponent]) {
			return
		}
		named := slot
		if named == 0 {
			if i == ai {
				named = e.Skill
				if named == 0 {
					return
				}
			} else {
				named = w.ownSkill(i)
			}
		}
		if rec, ok := w.skillCredit(i, named, opponent, true, true); ok && rec.payable {
			receivers = append(receivers, rec)
		}
	}
	if to.Party {
		for _, u := range e.Party {
			add(u.ID)
		}
	} else {
		add(to.ID)
	}
	paid, _ := w.payShares(receivers, n, false)
	return paid
}

func (w *World) payShares(receivers []skillCredit, amount int64, ordinary bool) ([]rules.Gain, bool) {
	var gains []rules.Gain
	raised := false
	for i, c := range receivers {
		share := amount / int64(len(receivers))
		if int64(i) < amount%int64(len(receivers)) {
			share++
		}
		share = min(share, c.cap)
		if !ordinary && share <= 0 {
			continue
		}
		before := w.entities[c.actor].SkillXP[c.slot]
		raised = w.paySkill(c, share) || raised
		a := &w.entities[c.actor]
		if paid := int64(a.SkillXP[c.slot]) - int64(before); paid > 0 {
			gains = append(gains, rules.Gain{Unit: ruleUnit(a), Amount: paid, Skill: c.slot})
		}
	}
	return gains, raised
}

func (w *World) experienceParty(ai int) []rules.Unit {
	a := &w.entities[ai]
	if !a.GainsXP || !InPersistBand(a.TypeID) || !w.liveMainHero(a) || a.OffMap {
		return nil
	}
	return w.partyOf(ai)
}

// partyOf lists the living permanent heroes on the map of the player of
// entity ai: that hero first, the others by ascending id.
func (w *World) partyOf(ai int) []rules.Unit {
	a := &w.entities[ai]
	out := []rules.Unit{ruleUnit(a)}
	for _, id := range w.liveMainHeroes() {
		i := indexOfEntity(w.entities, id)
		e := &w.entities[i]
		if i != ai && e.Owner == a.Owner && !e.OffMap {
			out = append(out, ruleUnit(e))
		}
	}
	return out
}

func (w *World) ownSkill(i int) int32 {
	e := &w.entities[i]
	if !skillMage(*e) {
		return int32(e.XPSlot)
	}
	named := e.MainSkill
	if named <= 0 || named >= skillSlots {
		named = 1
		for s := int32(2); s < skillSlots; s++ {
			if w.trainedSkill(i, s) > w.trainedSkill(i, named) {
				named = s
			}
		}
	}
	return named
}

func (w *World) tellFact(kind rules.EventKind, ai, ti int, blow blowResult, credit killAward) {
	if ai >= 0 && w.removedNow(w.entities[ai].ID) || ti >= 0 && w.removedNow(w.entities[ti].ID) {
		return
	}
	d := w.rules.Decision(kind)
	if w.ruleCalls[kind] >= d.Calls {
		d.Decide(rules.Event{Tick: w.tick}, true)
		return
	}
	var c skillCredit
	var offer bool
	eligible := w.deedCounts(ai, ti)
	if eligible {
		if kind == rules.Kill {
			c = credit.skill
		} else {
			c, offer = w.skillCredit(ai, 0, ti, true, false)
		}
	}
	cause := "blow"
	if kind == rules.Kill {
		cause = "kill"
	}
	e := w.deed(ai, ti, c, offer, cause)
	if kind == rules.Kill && eligible {
		e.Value = credit.value
	}
	if !eligible {
		e.Give = func(rules.Recipient, int64, int32) []rules.Gain { return nil }
	}
	if kind == rules.AttackFinished {
		e.Hit, e.Damage, e.Felled = blow.hit, blow.damage, blow.alive && (ti < 0 || !w.entities[ti].Alive())
		if blow.attempted && ai >= 0 && ti >= 0 {
			if !blow.hit {
				e.HitWorth = w.hitWorth(ai, ti, blow.rolled, true)
			}
			if e.HitWorth == 0 {
				e.HitWorth = w.hitWorth(ti, ai, 0, false)
			}
		}
	}
	w.askRule(kind, d, e, nil)
}

// deedCounts reports that a deed of unit ai on unit ti may train and pay.
func (w *World) deedCounts(ai, ti int) bool {
	return ti >= 0 && w.entities[ti].Owner != 0 && w.deedActs(ai)
}

func (w *World) deedActs(ai int) bool {
	return ai >= 0 && w.entities[ai].Alive() && !w.entities[ai].OffMap
}

func (w *World) hitWorth(hi, ei int, amount int64, rolled bool) int64 {
	if !w.trainingPair(hi, ei) {
		return 0
	}
	h, enemy := &w.entities[hi], &w.entities[ei]
	c, ok := w.skillCredit(hi, 0, ei, true, false)
	if !ok || !c.payable || w.game.blow.flyerRefusal && w.refusesFlyerBlow(hi, *enemy) {
		return 0
	}
	if !rolled {
		base, spread := w.blowRange(*h)
		amount = base + spreadUnder(middleDraw, spread)
	}
	if dmg, _ := resolvedBlowDamage(h, enemy, amount, true, true, middleDraw); dmg > 0 {
		return min(w.skillWorth(c, xpRaw(enemy.ExperienceValue(), dmg, enemy.MaxHP), ei), c.cap)
	}
	return 0
}
