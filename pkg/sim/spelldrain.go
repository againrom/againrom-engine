package sim

// applyDrainLife is Drain Life's own arm. It caps the roll at victim health+10
// and sends that amount to the skill sink before either pool changes. It never
// enters the resisted direct-damage resolver (MAGIC-ITEMTRAIN-116). A roll
// that takes no health leaves before the blow hook, so it remembers no
// attacker and flips no relation (AI-826, R2-ENGINE-1892).
func (w *World) applyDrainLife(ci, ti int, rule SpellRule, power int32) {
	base, spread := w.spellRow().damageUnder(w.rules, rule, power)
	drain := w.spellRow().drain
	amount := min(drain.amount(w, ti, base, spread), int64(w.entities[ti].HP)+10)
	if amount <= 0 {
		return
	}
	w.flipOnBlow(ci, ti, blowDirect)
	w.awardSpellDamage(ci, ti, rule, amount)
	before := w.entities[ti]
	w.entities[ti].setCurrentHealth(int32(int64(w.entities[ti].HP) - amount))
	w.reportHealthLoss(before, ti)
	w.clearFelled(ti)
	if ci >= 0 {
		drain.credit(w, ci, ti, rule)
	}
	if ci >= 0 {
		hp := int64(w.entities[ci].HP) + amount
		if hp > int64(w.entities[ci].MaxHP) {
			hp = int64(w.entities[ci].MaxHP)
		}
		w.entities[ci].setCurrentHealth(int32(hp))
	}
}
