package sim

import "againrom/pkg/rules"

// drainTaken is what Drain Life takes from ti: rolled after the Astral word,
// held at health+10.
func (w *World) drainTaken(ci, ti int, rule SpellRule, power int32, roll drawBound) (amount, rolled int64) {
	base, spread := w.payloadPair(ci, rule, power)
	rolled = base + w.spellRow().fromOne(roll, spread)
	return w.drainHeld(ti, w.spellRow().drainAfter(rolled, w.entities[ti].Protection[4])), rolled
}

func (w *World) drainHeld(ti int, amount int64) int64 {
	return min(amount, int64(w.entities[ti].HP)+10)
}

// applyDrainLife is Drain Life's own arm. It caps the roll at victim health+10
// and sends that amount to the skill sink before either pool changes. It never
// enters the resisted direct-damage resolver (MAGIC-ITEMTRAIN-116). A roll
// that takes no health leaves before the blow hook, so it remembers no
// attacker and flips no relation (AI-826, R2-ENGINE-1892).
func (w *World) applyDrainLife(ci, ti int, rule SpellRule, power int32) {
	row := w.spellRow()
	amount, rolled := w.drainTaken(ci, ti, rule, power, w.uniform)
	if amount > 0 {
		amount, _ = w.dealt(ci, ti, harm{lossSpell, rule.ID, rolled, amount})
		amount = w.drainHeld(ti, amount)
	}
	// Draining oneself: no net loss and no fall (AI-826, R2-ENGINE-7937).
	if amount <= 0 || ci == ti {
		return
	}
	if row.drainTurns {
		w.flipOnBlow(ci, ti, blowDirect)
	}
	targetID := w.entities[ti].ID
	var casterID EntityID
	if ci >= 0 {
		casterID = w.entities[ci].ID
	}
	w.awardSpellDamage(ci, ti, rule, amount)
	if w.rules.Listens(rules.Experience) {
		ti = indexOfEntity(w.entities, targetID)
		if ti < 0 {
			return
		}
		// A script may have felled the target meanwhile.
		if amount = w.drainHeld(ti, amount); amount <= 0 {
			return
		}
		if ci >= 0 {
			ci = indexOfEntity(w.entities, casterID)
		}
	}
	before := w.entities[ti]
	w.entities[ti].setCurrentHealth(int32(int64(w.entities[ti].HP) - amount))
	w.noteLoss(ci, ti, &before, lossSpell, rule.ID)
	events := 0
	if w.damageObservation != nil {
		events = len(w.damageObservation.events)
	}
	w.reportHealthLoss(before, ti)
	if w.game.spellGame == rules.SpellGameSecond && w.damageObservation != nil &&
		len(w.damageObservation.events) > events {
		w.damageObservation.events[events].DrainLoss = true
	}
	w.clearFelled(ti)
	if ci >= 0 {
		row.creditDrain(w, ci, ti, rule)
	}
	if ci >= 0 {
		caster := &w.entities[ci]
		previous, living := caster.HP, caster.Living()
		hp := int64(previous) + amount
		if hp > int64(w.entities[ci].MaxHP) {
			hp = int64(w.entities[ci].MaxHP)
		}
		caster.setCurrentHealth(int32(hp))
		// Equipment can lift health above zero without clearing the fall.
		// The caster receives the update even when already at maximum health.
		if ci != ti && living && caster.Decay == DecayFallen && w.damageObservation != nil {
			w.damageObservation.events = append(w.damageObservation.events, DamageEvent{
				Target: caster.ID, BeforeHP: previous, AfterHP: caster.HP, FallenDrain: true,
			})
		}
	}
}
